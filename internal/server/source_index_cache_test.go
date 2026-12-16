package server

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Rexus/SkyView/internal/standards"
)

func TestProjectIndexRetryQueuesOneBackgroundPass(t *testing.T) {
	s := newServer(t.TempDir(), nil)
	s.indexWake = make(chan struct{}, 1)
	s.setIndexProgress("unavailable", 1, 3)
	handler := s.Handler()
	projectCall(t, handler, http.MethodPost, "/api/projects/workspace/source-index/retry", nil, http.StatusAccepted)
	select {
	case <-s.indexWake:
	default:
		t.Fatal("retry did not wake the background worker")
	}
	projectCall(t, handler, http.MethodPost, "/api/projects/workspace/source-index/retry", nil, http.StatusAccepted)
	select {
	case <-s.indexWake:
		t.Fatal("the queued retry was duplicated")
	default:
	}
	w := projectCall(t, handler, http.MethodGet, "/api/projects/workspace/files", nil, http.StatusOK)
	var response struct {
		SourceIndex projectIndexProgress `json:"sourceIndex"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || response.SourceIndex.State != "queued" ||
		response.SourceIndex.Completed != 0 || response.SourceIndex.Total != 3 {
		t.Fatalf("unexpected project indexing status: %s (%v)", w.Body, err)
	}
}

func TestBundledExampleIndexStartsWhenOpened(t *testing.T) {
	s := newServer(t.TempDir(), nil)
	s.indexWake = make(chan struct{}, 1)
	handler := s.Handler()
	projectCall(t, handler, http.MethodGet, "/api/projects", nil, http.StatusOK)
	if got := s.sourceIndexProjects(); !slices.Equal(got, []string{"workspace"}) {
		t.Fatalf("unopened examples entered the background index: %v", got)
	}
	if len(s.indexWake) != 0 {
		t.Fatal("listing the catalog woke the background index")
	}
	opened := bundledProjects()[0].ID
	path := "/api/projects/" + opened + "/files"
	projectCall(t, handler, http.MethodGet, path, nil, http.StatusOK)
	select {
	case <-s.indexWake:
	default:
		t.Fatal("opening the bundled example did not wake the background index")
	}
	if got := s.sourceIndexProjects(); !slices.Equal(got, []string{"workspace", opened}) {
		t.Fatalf("opening one example should schedule only that example, got %v", got)
	}
	projectCall(t, handler, http.MethodGet, path, nil, http.StatusOK)
	if len(s.indexWake) != 0 {
		t.Fatal("reading the already opened example woke the background index again")
	}
}

func TestSourceIndexWorkerInterleavesPriorityAndOrdinaryProjects(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	wake := make(chan struct{}, 1)
	priority := &sourceIndexPriority{}
	first := newServer(t.TempDir(), nil)
	ordinary := newServer(t.TempDir(), nil)
	edited := newServer(t.TempDir(), nil)
	opened := newServer(t.TempDir(), nil)
	apps := []*Server{first, ordinary, edited, opened}
	for _, app := range apps {
		app.indexWake, app.indexPriority = wake, priority
	}

	type preparation struct {
		project    *Server
		generation uint64
	}
	started := make(chan preparation)
	advance := make(chan struct{})
	done := make(chan struct{})
	prepare := func(project *Server, ctx context.Context, last sourceIndexPreparation) (sourceIndexPreparation, bool) {
		generation := project.indexGeneration.Load()
		if last.ready && last.current(project) {
			return last, false
		}
		select {
		case started <- preparation{project, generation}:
		case <-ctx.Done():
			return last, false
		}
		select {
		case <-advance:
		case <-ctx.Done():
		}
		return sourceIndexPreparation{generation: generation, event: project.indexSourceEvents.Load(), ready: true}, false
	}
	go func() {
		defer close(done)
		runSourceIndexing(ctx, wake, apps, nil, priority, prepare)
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("source index worker did not stop")
		}
	})
	want := func(project *Server, generation uint64) {
		t.Helper()
		select {
		case got := <-started:
			if got.project != project || got.generation != generation {
				t.Fatalf("prepared %s generation %d, want %s generation %d", got.project.workspace, got.generation, project.workspace, generation)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("source index worker did not prepare the expected project")
		}
	}
	next := func() {
		t.Helper()
		select {
		case advance <- struct{}{}:
		case <-time.After(5 * time.Second):
			t.Fatal("source index worker did not advance")
		}
	}

	want(first, 0)
	edited.invalidateSourceIndex()
	edited.invalidateSourceIndex()
	opened.prioritizeColdSourceIndex()
	opened.prioritizeColdSourceIndex()
	next()
	want(edited, 2)
	next()
	want(ordinary, 0)
	next()
	want(opened, 0)
	next()
	if priority.pending() {
		t.Fatal("duplicate edits or open requests remained in the priority queue")
	}
}

func TestSavedProjectIndexTimeoutRequiresFreshRetry(t *testing.T) {
	root := t.TempDir()
	const name, source = "Main.sysml", "package Main;"
	if err := os.WriteFile(filepath.Join(root, name), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	s := newServer(root, standards.NewRunner(t.TempDir(), "java"))
	s.indexWake = make(chan struct{}, 1)
	s.setIndexProgress("preparing", 0, 1)
	key := sourceIndexKey{project: s, runner: s.native, snapshot: sourceIndexSnapshot(map[string]string{name: source})}
	ctx := t.Context()
	builds := 0
	first, err := s.runSourceIndexJob(ctx, key, func(ctx context.Context, job *projectSourceIndexJob) {
		builds++
		standards.ReportSourceIndexPhase(ctx, standards.SourceIndexNative, 120*time.Second)
		job.err = fmt.Errorf("native checker timed out: %w", context.DeadlineExceeded)
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("got %v, want the native deadline failure", err)
	}
	last, pending := s.prepareSourceIndex(ctx, sourceIndexPreparation{})
	unavailable := s.indexProgress.Load()
	if pending || !last.timedOut || unavailable.State != "unavailable" ||
		unavailable.Phase != standards.SourceIndexNative || unavailable.NativeBudgetMS != 120_000 ||
		unavailable.Failure == nil || unavailable.Failure.Code != "timeout" {
		t.Fatalf("background preparation did not retain the interactive attempt's native timeout: %+v", unavailable)
	}
	s.indexInventoryDirty.Store(true)
	last, pending = s.prepareSourceIndex(ctx, last)
	if pending || !last.timedOut || s.indexProgress.Load() != unavailable {
		t.Fatal("an unrelated inventory refresh restarted a timed-out project")
	}
	lastJob, err := s.runSourceIndexJob(ctx, key, func(ctx context.Context, job *projectSourceIndexJob) {
		builds++
	})
	if lastJob != first || !errors.Is(err, context.DeadlineExceeded) || builds != 1 {
		t.Fatal("navigation did not share the failed attempt")
	}

	// This can be the status visible just before the background waiter has
	// published its terminal result. Retry still has to clear the failed job.
	s.setIndexProgress("preparing", 0, 1)
	projectCall(t, s.Handler(), http.MethodPost, "/api/projects/workspace/source-index/retry", nil, http.StatusAccepted)
	select {
	case <-s.indexWake:
	default:
		t.Fatal("retry did not wake the background worker after a timeout")
	}
	second, err := s.runSourceIndexJob(ctx, key, func(ctx context.Context, job *projectSourceIndexJob) {
		builds++
		job.err = ctx.Err()
	})
	if err != nil || second == first || second.generation == first.generation || builds != 2 {
		t.Fatalf("retry did not start one fresh attempt: %v", err)
	}
	if len(s.indexJobs) != 0 {
		t.Fatal("the successful retry left an orphaned job")
	}
	if src, err := os.ReadFile(filepath.Join(root, name)); err != nil || string(src) != source {
		t.Fatalf("indexing modified the model source: %q, %v", src, err)
	}
}

func TestBackgroundIndexWaitYieldsWithoutCancellingTheGraph(t *testing.T) {
	root := t.TempDir()
	const name, source = "Main.sysml", "package Main;"
	if err := os.WriteFile(filepath.Join(root, name), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	s := newServer(root, standards.NewRunner(t.TempDir(), "java"))
	s.native.Timeout = 10 * time.Millisecond
	key := sourceIndexKey{project: s, runner: s.native, snapshot: sourceIndexSnapshot(map[string]string{name: source})}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	job := &projectSourceIndexJob{done: make(chan struct{}), cancel: cancel}
	s.indexJobs = map[sourceIndexKey]*projectSourceIndexJob{key: job}
	last, pending := s.prepareSourceIndex(t.Context(), sourceIndexPreparation{})
	if !pending || last.timedOut || s.indexJobs[key] != job || ctx.Err() != nil {
		t.Fatal("the background waiter did not leave the same live graph available for the next sweep")
	}
}

func TestSavedProjectIndexRetriesBusyResultAndSupersedesTimedOutSnapshot(t *testing.T) {
	s := newServer(t.TempDir(), nil)
	key := sourceIndexKey{project: s, snapshot: sourceIndexSnapshot(map[string]string{"Main.sysml": "package Before;"})}
	ctx := t.Context()
	busy, err := s.runSourceIndexJob(ctx, key, func(_ context.Context, job *projectSourceIndexJob) {
		job.err = standards.ErrBusy
	})
	if !errors.Is(err, standards.ErrBusy) {
		t.Fatalf("got %v, want the busy result", err)
	}
	timedOut, err := s.runSourceIndexJob(ctx, key, func(_ context.Context, job *projectSourceIndexJob) {
		job.err = context.DeadlineExceeded
	})
	if timedOut == busy || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("a busy result stopped later work")
	}
	updated := key
	updated.snapshot = sourceIndexSnapshot(map[string]string{"Main.sysml": "package After;"})
	s.cancelObsoleteSourceIndexes(updated, s.indexGeneration.Load())
	if len(s.indexJobs) != 0 {
		t.Fatal("updated inputs retained the old snapshot's timeout")
	}
	if _, err := s.runSourceIndexJob(ctx, updated, func(context.Context, *projectSourceIndexJob) {}); err != nil {
		t.Fatalf("updated snapshot could not start: %v", err)
	}
}

func TestSavedProjectIndexSharesOmittedFileFallbackTimeout(t *testing.T) {
	s := newServer(t.TempDir(), standards.NewRunner(t.TempDir(), "java"))
	const name = "Main.sysml"
	files := map[string]string{name: "package Main;"}
	key := sourceIndexKey{project: s, runner: s.native, file: name, snapshot: sourceIndexSnapshot(files)}
	// Emulate a completed batch that could not fit this file in its output.
	batchDone := make(chan struct{})
	close(batchDone)
	s.indexJobs = map[sourceIndexKey]*projectSourceIndexJob{key: {done: batchDone, cancel: func() {}}}
	single := key
	single.singleFile = true
	_, err := s.runSourceIndexJob(t.Context(), single, func(_ context.Context, job *projectSourceIndexJob) {
		job.err = context.DeadlineExceeded
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("fallback fixture returned %v", err)
	}
	for _, background := range []bool{false, true} {
		if _, err := s.savedProjectBatch(t.Context(), key, files, nil, background); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("background=%t did not share the fallback failure: %v", background, err)
		}
		// The successful batch is removed from the job map in production.
		delete(s.indexJobs, key)
	}
	if s.indexRuns.Load() != 0 {
		t.Fatal("an omitted file's timeout started an extra native run")
	}
}

func TestReadyProjectIndexCanBeRechecked(t *testing.T) {
	s := newServer(t.TempDir(), nil)
	s.indexWake = make(chan struct{}, 1)
	before, _ := s.prepareSourceIndex(t.Context(), sourceIndexPreparation{})
	projectCall(t, s.Handler(), http.MethodPost, "/api/projects/workspace/source-index/retry", nil, http.StatusAccepted)
	if got := s.indexProgress.Load().State; got != "queued" {
		t.Fatalf("got %s, want queued", got)
	}
	after, _ := s.prepareSourceIndex(t.Context(), before)
	if !after.ready || after.generation == before.generation {
		t.Fatal("recheck reused the previous completion state")
	}
}

func TestSourceIndexInventoryKeepsMetadataAndExcludesPrivateInputs(t *testing.T) {
	root := t.TempDir()
	project := newServer(root, standards.NewRunner(t.TempDir(), "java"))
	project.recursive = true
	for name, source := range map[string]string{
		"model/A.sysml": "package A;", "model/Types.kerml": "package Types;",
		"README.md": "documentation", "assets/image.bin": "asset",
		".env": "password", ".skyview/cache/secret": "cache", ".git/config": "configuration",
		"node_modules/model.sysml": "package Dependency;", "bin/generated.sysml": "package Generated;",
		"private.key": "secret",
	} {
		file := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(source), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	project.updateSourceIndexInventory(t.Context(), project.indexGeneration.Load(), nil)
	response := projectCall(t, project.Handler(), http.MethodGet, "/api/projects/workspace/source-index/inventory", nil, http.StatusOK)
	var inventory sourceIndexInventory
	if err := json.Unmarshal(response.Body.Bytes(), &inventory); err != nil || inventory.State != "ready" || len(inventory.Files) != 4 {
		t.Fatalf("unexpected inventory: %s (%v)", response.Body, err)
	}
	for _, entry := range inventory.Files {
		model := entry.Name == "model/A.sysml" || entry.Name == "model/Types.kerml"
		if (entry.Kind == "model") != model || entry.Size <= 0 || entry.Modified.IsZero() {
			t.Fatalf("wrong metadata for %s", entry.Name)
		}
	}
}

func TestIndexCompletionDetectsChangedDependency(t *testing.T) {
	root := t.TempDir()
	project := newServer(root, nil)
	name := filepath.Join(root, "Types.kerml")
	const before = "package Types;\r\n"
	if err := os.WriteFile(name, []byte(before), 0o600); err != nil {
		t.Fatal(err)
	}
	initial := sourceIndexSnapshot(map[string]string{"Types.kerml": "package Types;\n"})
	if err := project.checkSourceIndexSnapshot(t.Context(), initial, true); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte("package Other;"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := project.checkSourceIndexSnapshot(t.Context(), initial, true); !errors.Is(err, errSourceIndexChanged) {
		t.Fatalf("changed dependency would publish a stale result: %v", err)
	}
}

func TestEmptyProjectDoesNotReportIndexingError(t *testing.T) {
	s := newServer(t.TempDir(), nil)
	preparation, pending := s.prepareSourceIndex(t.Context(), sourceIndexPreparation{})
	if pending || !preparation.ready || preparation.key.project != s {
		t.Fatal("empty project did not complete its background pass")
	}
	if progress := s.indexProgress.Load(); progress == nil || progress.State != "ready" ||
		progress.Completed != 0 || progress.Total != 0 || progress.Failure != nil {
		t.Fatalf("unexpected empty project state: %+v", progress)
	}
}

func TestProjectIndexCancelsObsoleteSnapshot(t *testing.T) {
	s := newServer(t.TempDir(), nil)
	before := sourceIndexKey{snapshot: sourceIndexSnapshot(map[string]string{"Main.sysml": "package Before;"})}
	after := sourceIndexKey{snapshot: sourceIndexSnapshot(map[string]string{"Main.sysml": "package After;"})}
	stale, cancelStale := context.WithCancel(t.Context())
	defer cancelStale()
	current, cancelCurrent := context.WithCancel(t.Context())
	defer cancelCurrent()
	s.indexJobs = map[sourceIndexKey]*projectSourceIndexJob{
		before: {cancel: cancelStale},
		after:  {cancel: cancelCurrent},
	}
	s.cancelObsoleteSourceIndexes(after, s.indexGeneration.Load())
	if !errors.Is(stale.Err(), context.Canceled) || current.Err() != nil || len(s.indexJobs) != 1 {
		t.Fatal("the active snapshot did not survive obsolete job cancellation")
	}
	beforeEdit := s.indexGeneration.Load()
	s.invalidateSourceIndex()
	if !errors.Is(current.Err(), context.Canceled) || len(s.indexJobs) != 0 {
		t.Fatal("a committed edit left an obsolete job running")
	}
	revision := "older-input"
	if s.storeObservedSourceRevision(beforeEdit, s.indexSourceEvents.Load(), &revision, &projectionObservation{revision: revision}, 1, false) ||
		s.indexSource.Load() != nil || s.indexProjection.Load() != nil ||
		s.cancelObsoleteSourceIndexes(before, beforeEdit) {
		t.Fatal("obsolete preparation was allowed to update the current source identity or jobs")
	}
}

func TestFileListReportsExternalSourceRevision(t *testing.T) {
	root := t.TempDir()
	s := newServer(root, standards.NewRunner(t.TempDir(), "java"))
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	observed := func() string {
		t.Helper()
		s.prepareSourceIndex(t.Context(), sourceIndexPreparation{})
		resp := httptest.NewRecorder()
		s.handleListFiles(resp, httptest.NewRequest(http.MethodGet, "/api/files", nil))
		var listing struct {
			Files          []FileInfo `json:"files"`
			SourceRevision string     `json:"sourceRevision"`
		}
		if err := json.Unmarshal(resp.Body.Bytes(), &listing); err != nil || len(listing.Files) != 1 || listing.SourceRevision == "" {
			t.Fatalf("missing source revision for the open file: %s (%v)", resp.Body, err)
		}
		return listing.SourceRevision
	}

	write("Active.sysml", "package Active { private import Types::*; }")
	initial := observed()
	write("Types.kerml", "package Types;")
	added := observed()
	write("Types.kerml", "package Other;")
	edited := observed()
	if err := os.Rename(filepath.Join(root, "Types.kerml"), filepath.Join(root, "Renamed.kerml")); err != nil {
		t.Fatal(err)
	}
	renamed := observed()
	if err := os.Remove(filepath.Join(root, "Renamed.kerml")); err != nil {
		t.Fatal(err)
	}
	if initial == added || added == edited || edited == renamed || initial != observed() {
		t.Fatal("Code would reuse stale references after an external dependency changed")
	}
}

func TestEditorIndexCacheScopesAndVerifiesHits(t *testing.T) {
	project := newServer(t.TempDir(), standards.NewRunner(t.TempDir(), "java"))
	key := sourceIndexKey{project: project, runner: project.native, file: "Active.sysml",
		snapshot: sourceIndexSnapshot(map[string]string{"Active.sysml": "package Active;", "Types.sysml": "package Types;"})}
	var cache sourceIndexCache
	cache.remember(key, []byte("index"), false)
	for _, other := range []sourceIndexKey{
		{project: newServer(t.TempDir(), project.native), runner: key.runner, file: key.file, snapshot: key.snapshot},
		{project: project, runner: standards.NewRunner(t.TempDir(), "java"), file: key.file, snapshot: key.snapshot},
		{project: project, runner: key.runner, file: "Types.sysml", snapshot: key.snapshot},
		{project: project, runner: key.runner, file: key.file, snapshot: key.snapshot, nativeEdit: true},
		{project: project, runner: key.runner, file: key.file, snapshot: sourceIndexSnapshot(map[string]string{
			"Active.sysml": "package Active;", "Types.sysml": "package Renamed;",
		})},
	} {
		if cache.lookup(other) != nil {
			t.Fatal("index was reused with different inputs")
		}
	}
	if got := string(cache.lookup(key)); got != "index" {
		t.Fatalf("exact index lookup returned %q", got)
	}

	project.storeSavedSourceIndex(key.persistedPath(), []byte(`{"symbols":[],"sites":[],"scopes":[]}`))
	response := httptest.NewRecorder()
	ranNative := false
	writeSourceIndex(response, t.Context(), key, true, func(context.Context) (standards.SourceIndex, error) {
		ranNative = true
		return standards.SourceIndex{}, errors.New("unexpected native run")
	})
	if ranNative {
		t.Fatal("a cached index should never run a second native process")
	}
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("cached output bypassed native toolchain verification: %s", response.Body)
	}
}

func TestProjectSourceIndexPersistsOnlySavedSnapshots(t *testing.T) {
	root, home := t.TempDir(), t.TempDir()
	project := newServer(root, standards.NewRunner(home, "java"))
	sources := map[string]string{"Active.sysml": "package Active;", "Types.sysml": "package Types;"}
	key := sourceIndexKey{project: project, runner: project.native, file: "Active.sysml", snapshot: sourceIndexSnapshot(sources)}
	payload := []byte(`{"symbols":[],"sites":[],"scopes":[]}`)
	var first sourceIndexCache
	first.remember(key, payload, false)
	if _, err := os.Stat(key.persistedPath()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("draft indexing must not write project data: %v", err)
	}
	ctx := t.Context()
	unexpected := func(context.Context) ([]byte, error) { return nil, errors.New("index was unnecessarily rebuilt") }
	if got, err := first.buildSaved(ctx, key, unexpected); err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("saving an indexed draft should persist the same bytes: %s, %v", got, err)
	}

	restarted := newServer(root, standards.NewRunner(home, "java"))
	key.project, key.runner = restarted, restarted.native
	var fresh sourceIndexCache
	if got, err := fresh.buildSaved(ctx, key, unexpected); err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("opening the same project after restart should reuse its saved index: %s, %v", got, err)
	}
	sources["Types.sysml"] = "package Changed;"
	different := key
	different.snapshot = sourceIndexSnapshot(sources)
	if _, err := fresh.buildSaved(ctx, different, unexpected); err == nil {
		t.Fatal("changing a companion file should rebuild the index")
	}
	different = key
	different.project = newServer(t.TempDir(), restarted.native)
	if _, err := fresh.buildSaved(ctx, different, unexpected); err == nil {
		t.Fatal("another project should not see the cached index")
	}
	if err := os.WriteFile(key.persistedPath(), []byte(`{"index":[]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var recovered sourceIndexCache
	if got, err := recovered.buildSaved(ctx, key, func(context.Context) ([]byte, error) { return payload, nil }); err != nil || !bytes.Equal(got, payload) {
		t.Fatalf("invalid cache data should be rebuilt: %s, %v", got, err)
	}
	if got := key.project.readSavedSourceIndex(key.persistedPath()); !bytes.Equal(got, payload) {
		t.Fatalf("the rebuilt index was not persisted: %s", got)
	}
}

func TestProjectSourceIndexDiskLimit(t *testing.T) {
	dir := t.TempDir()
	for i := range sourceIndexDiskEntries + 2 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%064x.json", i)), []byte("data"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	keep := fmt.Sprintf("%064x.json", 0)
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	trimSavedSourceIndexes(root, keep)
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != sourceIndexDiskEntries {
		t.Fatalf("cache retained %d entries: %v", len(entries), err)
	}
	if _, err := os.Stat(filepath.Join(dir, keep)); err != nil {
		t.Fatalf("the freshly stored entry was evicted: %v", err)
	}
}

func TestEditorIndexKeepsActiveReferencesWithinProjectLimits(t *testing.T) {
	const active = "ZConsumer.sysml"
	early := standards.SourceFragment{Index: standards.SourceIndex{Sites: make([]standards.SourceSite, 20000)}}
	target := standards.SourceSymbol{ID: 1, QualifiedName: "Types::External", Location: &standards.SourceLocation{File: "Types.sysml", Line: 3}}
	consumer := standards.SourceFragment{
		Index: standards.SourceIndex{Symbols: []standards.SourceSymbol{target}, Sites: []standards.SourceSite{{File: active, Symbol: 1}}},
		Keys:  []string{"external"},
	}
	graph := projectSourceGraph{files: map[string]sourceGraphFile{"AEarlier.sysml": {Fragment: early}, active: {Fragment: consumer}}}
	index, err := graph.editorIndex(active)
	if err != nil {
		t.Fatal(err)
	}
	if !index.ReferencesIncomplete || len(index.Sites) != 20000 || index.Sites[0].File != active ||
		index.Sites[0].Symbol != 1 || index.Symbols[0].Location.File != "Types.sysml" {
		t.Fatal("an earlier file displaced the active file's exact cross-file reference")
	}
}

func TestSavedIndexReusesSharedGraphAcrossFilesAndRevisions(t *testing.T) {
	project := newServer(t.TempDir(), standards.NewRunner(t.TempDir(), "java"))
	first := sourceIndexKey{project: project, runner: project.native, file: "First.sysml"}
	second := first
	second.file = "Second.sysml"
	second.snapshot = sourceIndexSnapshot(map[string]string{"Second.sysml": "package Second;"})
	index := standards.SourceIndex{
		Symbols: []standards.SourceSymbol{{ID: 1, Name: "Shared", Documentation: strings.Repeat("Documentation ", 200)}},
		Sites:   []standards.SourceSite{}, Scopes: []standards.SourceScope{{From: 1, To: 2}},
	}
	firstPayload, err := json.Marshal(index)
	if err != nil {
		t.Fatal(err)
	}
	index.Scopes[0].To = 8
	secondPayload, err := json.Marshal(index)
	if err != nil {
		t.Fatal(err)
	}
	project.storeSavedSourceIndex(first.persistedPath(), firstPayload)
	project.storeSavedSourceIndex(second.persistedPath(), secondPayload)
	var firstRecord, secondRecord savedSourceIndex
	if err := json.Unmarshal(project.readPackedSourceIndex(first.persistedPath()), &firstRecord); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(project.readPackedSourceIndex(second.persistedPath()), &secondRecord); err != nil {
		t.Fatal(err)
	}
	if firstRecord.Symbols == "" || firstRecord.Symbols != secondRecord.Symbols || firstRecord.Sites != secondRecord.Sites {
		t.Fatal("unchanged graph data was not shared")
	}
	if !bytes.Equal(project.readSavedSourceIndex(first.persistedPath()), firstPayload) ||
		!bytes.Equal(project.readSavedSourceIndex(second.persistedPath()), secondPayload) {
		t.Fatal("shared graph changed a file's indexed scopes")
	}
	chunk := filepath.Join(filepath.Dir(first.persistedPath()), firstRecord.Symbols+".chunk.gz")
	if err := os.WriteFile(chunk, []byte("corrupt cache"), 0o600); err != nil {
		t.Fatal(err)
	}
	if project.readSavedSourceIndex(first.persistedPath()) != nil {
		t.Fatal("corrupt shared graph was reported as current")
	}
	project.storeSavedSourceIndex(second.persistedPath(), secondPayload)
	if !bytes.Equal(project.readSavedSourceIndex(first.persistedPath()), firstPayload) {
		t.Fatal("rebuilding an index did not repair its shared graph")
	}
}

func TestBundledSourceIndexUsesAccountCache(t *testing.T) {
	runner := standards.NewRunner(t.TempDir(), "java")
	first := newServer(t.TempDir(), runner)
	second := newServer(t.TempDir(), runner)
	exampleID := bundledProjects()[0].ID
	example, _, err := first.project(exampleID)
	if err != nil {
		t.Fatal(err)
	}
	sameExample, _, err := second.project(exampleID)
	if err != nil {
		t.Fatal(err)
	}
	key := sourceIndexKey{project: example, runner: runner, file: "Example.sysml"}
	payload := []byte(`{"symbols":[],"sites":[],"scopes":[]}`)
	var cache sourceIndexCache
	cache.publishSaved(key, payload)
	var restarted sourceIndexCache
	if got := restarted.savedPayload(key); !bytes.Equal(got, payload) {
		t.Fatalf("bundled source index did not survive memory eviction: %s", got)
	}
	key.project = sameExample
	if got := restarted.savedPayload(key); got != nil {
		t.Fatal("the bundled index was reused across account caches")
	}
}

func TestSavedIndexSurvivesNavigationAndSharesOneRun(t *testing.T) {
	var cache sourceIndexCache
	key := sourceIndexKey{file: "Active.sysml", snapshot: sourceIndexSnapshot(map[string]string{"Active.sysml": "package Active;"})}
	started := make(chan struct{})
	ready := make(chan struct{})
	load := func(ctx context.Context) ([]byte, error) {
		select {
		case <-started:
			return nil, errors.New("started a duplicate native run")
		default:
			close(started)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-ready:
			return []byte("official index"), nil
		}
	}
	bounded, stop := context.WithTimeout(t.Context(), 3*time.Second)
	defer stop()
	first, leave := context.WithCancel(bounded)
	defer leave()
	cancelled := make(chan error, 1)
	go func() { _, err := cache.buildSaved(first, key, load); cancelled <- err }()
	select {
	case <-started:
	case <-bounded.Done():
		t.Fatal("index did not start")
	}
	leave()
	if err := <-cancelled; !errors.Is(err, context.Canceled) {
		t.Fatalf("closing Code returned %v", err)
	}
	loadAgain := func(context.Context) ([]byte, error) {
		return nil, errors.New("started a duplicate native run")
	}
	close(ready)
	data, err := cache.buildSaved(bounded, key, loadAgain)
	if err != nil || string(data) != "official index" {
		t.Fatalf("reopening Code should get the first run: %q, %v", data, err)
	}
}
