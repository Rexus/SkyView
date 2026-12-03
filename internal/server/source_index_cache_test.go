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
	if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil ||
		response.SourceIndex != (projectIndexProgress{State: "queued", Total: 3}) {
		t.Fatalf("unexpected project indexing status: %s (%v)", w.Body, err)
	}
}

func TestEmptyProjectDoesNotReportIndexingError(t *testing.T) {
	s := newServer(t.TempDir(), nil)
	preparation, pending := s.prepareSourceIndex(t.Context(), sourceIndexPreparation{})
	if pending || !preparation.ready || preparation.key.project != s {
		t.Fatal("empty project did not complete its background pass")
	}
	if progress := s.indexProgress.Load(); progress == nil ||
		*progress != (projectIndexProgress{State: "ready"}) {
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
	s.cancelObsoleteSourceIndexes(after)
	if !errors.Is(stale.Err(), context.Canceled) || current.Err() != nil || len(s.indexJobs) != 1 {
		t.Fatal("the active snapshot did not survive obsolete job cancellation")
	}
	s.invalidateSourceIndex()
	if !errors.Is(current.Err(), context.Canceled) || len(s.indexJobs) != 0 {
		t.Fatal("a committed edit left an obsolete job running")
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
		{newServer(t.TempDir(), project.native), key.runner, key.file, key.snapshot},
		{project, standards.NewRunner(t.TempDir(), "java"), key.file, key.snapshot},
		{project, key.runner, "Types.sysml", key.snapshot},
		{project, key.runner, key.file, sourceIndexSnapshot(map[string]string{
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
