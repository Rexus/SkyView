package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSavedProjectProjectionsReuseRecentFilesAndRecheckSiblingBytes(t *testing.T) {
	const main = "Reader.sysml"
	const peer = "Payload.sysml"
	const graph = "package Reader { part reader : Shared::Reading; }"
	const payload = "package Shared { part def Reading; }"
	const changedPayload = "package Shared { part def Pending; }"
	if len(payload) != len(changedPayload) {
		t.Fatal("the test must preserve file size")
	}
	newProject := func() *Server {
		t.Helper()
		s := newServer(t.TempDir(), nil)
		s.recursive = true
		for name, source := range map[string]string{
			main: graph, peer: payload, "Other.sysml": "package Other;", "Extra.sysml": "package Extra;",
		} {
			if err := os.WriteFile(filepath.Join(s.workspace, name), []byte(source), 0600); err != nil {
				t.Fatal(err)
			}
		}
		return s
	}
	project := newProject()
	project.mu.Lock()
	defer project.mu.Unlock()
	first := project.projectModel(main, graph)
	second := project.projectModel(peer, payload)
	linked := project.projections.linked
	if got := project.projectModel(main, graph); got != first {
		t.Fatal("A–B–A reparsed the unchanged projection")
	}
	if got := first.Element("Reader::reader"); got == nil || got.TypeID != "Shared::Reading" {
		t.Fatalf("initial sibling type did not resolve: %+v", got)
	}
	draft := project.projectModel(main, "package Draft;")
	if draft.Element("Draft") == nil || project.projectModel(main, graph) != first {
		t.Fatal("draft projection replaced the saved cache entry")
	}
	project.projectModel("Other.sysml", "package Other;")
	project.projectModel("Extra.sysml", "package Extra;")
	if len(project.projections.entries) != maxSavedProjections || project.projectModel(peer, payload) == second {
		t.Fatal("the least recently used saved projection was not evicted")
	}
	if project.projections.linked != linked || project.projectModel(peer, payload).Element("Shared::Reading") != second.Element("Shared::Reading") {
		t.Fatal("opening four saved files relinked an unchanged project")
	}
	separate := newProject()
	separate.mu.Lock()
	defer separate.mu.Unlock()
	if separate.projectModel(main, graph) == first {
		t.Fatal("separate projects shared a projection despite isolated snapshots")
	}
	before := project.projectModel(main, graph)
	path := filepath.Join(project.workspace, peer)
	stat, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(changedPayload), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, stat.ModTime(), stat.ModTime()); err != nil {
		t.Fatal(err)
	}
	after := project.projectModel(main, graph)
	if after == before || after.Element("Shared::Pending") == nil || after.Element("Shared::Reading") != nil ||
		after.Element("Reader::reader").TypeID != "" || project.projections.linked == linked || len(project.projections.entries) != 1 {
		t.Fatal("an external same-size, same-timestamp sibling edit did not replace the cached projection")
	}
	if peerModel := separate.projectModel(main, graph); peerModel.Element("Reader::reader").TypeID != "Shared::Reading" {
		t.Fatal("invalidating one project affected its sibling project")
	}
	if err := os.Remove(filepath.Join(project.workspace, main)); err != nil {
		t.Fatal(err)
	}
	if missing := project.projectModel(main, graph); missing == after {
		t.Fatal("an absent source reused the old saved projection")
	}
}

func TestFileNavigationUsesAnOpenProjectionWhilePlainReadsCheckDisk(t *testing.T) {
	const active, sibling = "Reader.sysml", "Shared.sysml"
	s := newServer(t.TempDir(), nil)
	s.recursive = true
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(s.workspace, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func(revision string) FileResponse {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/files/"+active, nil)
		req.SetPathValue("name", active)
		if revision != "" {
			req.Header.Set(projectionRevisionHeader, revision)
		}
		response := httptest.NewRecorder()
		s.handleGetFile(response, req)
		if response.Code != http.StatusOK {
			t.Fatalf("file read failed: %d %s", response.Code, response.Body)
		}
		var file FileResponse
		if err := json.Unmarshal(response.Body.Bytes(), &file); err != nil {
			t.Fatal(err)
		}
		return file
	}
	write(active, "package Reader { part reader : Shared::Reading; }")
	write(sibling, "package Shared { part def Reading; }")
	s.prepareSourceIndex(t.Context(), sourceIndexPreparation{})
	opened := read("")
	if opened.ProjectionRevision == "" {
		t.Fatal("file response has no saved projection revision")
	}
	write(sibling, "package Shared { part def Pending; }")
	if warm := read(opened.ProjectionRevision); warm.ProjectionRevision != opened.ProjectionRevision {
		t.Fatal("navigation did not reuse the opened projection")
	}
	fresh := read("")
	if fresh.Revision != opened.Revision || fresh.ProjectionRevision == opened.ProjectionRevision || fresh.ProjectionRevision == "" {
		t.Fatal("plain file read missed the changed sibling or changed the active revision")
	}
	if warm := read(opened.ProjectionRevision); warm.ProjectionRevision != fresh.ProjectionRevision {
		t.Fatal("superseded navigation did not fall back to the current source")
	}
}

func TestDiagramProjectionCanReuseTheOpenSnapshotUntilItIsSuperseded(t *testing.T) {
	const active, sibling = "Reader.sysml", "Shared.sysml"
	const source = "package Reader { part reader : Shared::Reading; }"
	s := newServer(t.TempDir(), nil)
	s.recursive = true
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(s.workspace, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(active, source)
	write(sibling, "package Shared { part def Reading; }")
	s.prepareSourceIndex(t.Context(), sourceIndexPreparation{})
	s.mu.Lock()
	defer s.mu.Unlock()
	opened, revision := s.projectProjection(active, source)
	if revision == "" || opened.Element("Shared::Reading") == nil {
		t.Fatal("file read did not publish its saved projection")
	}
	write(sibling, "package Shared { part def Pending; }")
	if got := s.projectModelAtRevision(active, source, revision); got != opened {
		t.Fatal("explicitly opening a diagram relinked the file snapshot already held by the browser")
	}
	s.invalidateSourceIndex()
	fresh := s.projectModelAtRevision(active, source, revision)
	if fresh == opened || fresh.Element("Shared::Reading") != nil || fresh.Element("Shared::Pending") == nil {
		t.Fatal("the old revision was reused after the server observed a source change")
	}
	if got := s.projectModelAtRevision(active, "package NewDraft;", s.projections.observation.revision); got.Element("NewDraft") == nil {
		t.Fatal("the old projection was used for different active source bytes")
	}
}

func TestProjectionObservationTracksSiblingBytesWithoutInvalidatingNativeLineEndings(t *testing.T) {
	const active, sibling = "Reader.sysml", "Shared.sysml"
	const source = "package Reader { part reader : Shared::Reading; }"
	const peer = "package Shared {\n    part def Reading;\n}"
	s := newServer(t.TempDir(), nil)
	s.recursive = true
	s.indexWake = make(chan struct{}, 1)
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(s.workspace, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	listing := func() (native, exact string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/files", nil)
		response := httptest.NewRecorder()
		s.handleListFiles(response, req)
		var revisions struct {
			SourceRevision     string `json:"sourceRevision"`
			ProjectionRevision string `json:"projectionRevision"`
		}
		if err := json.Unmarshal(response.Body.Bytes(), &revisions); err != nil || response.Code != http.StatusOK {
			t.Fatalf("file listing failed: %d %s", response.Code, response.Body)
		}
		return revisions.SourceRevision, revisions.ProjectionRevision
	}
	write(active, source)
	write(sibling, peer)
	s.prepareSourceIndex(t.Context(), sourceIndexPreparation{})
	baselineNative, baselineExact := listing()
	if baselineNative == "" || baselineExact != baselineNative {
		t.Fatal("LF-only sources did not report matching normalized and exact snapshots")
	}
	s.mu.Lock()
	opened, revision := s.projectProjection(active, source)
	s.mu.Unlock()
	if revision != baselineExact || opened.Element("Shared::Reading").Spans.Name.Start != strings.Index(peer, "Reading") {
		t.Fatal("the opened projection does not match the observed exact source")
	}
	generation, event := s.indexGeneration.Load(), s.indexSourceEvents.Load()
	jobContext, cancelJob := context.WithCancel(t.Context())
	defer cancelJob()
	key := sourceIndexKey{snapshot: sourceIndexSnapshot(map[string]string{active: source, sibling: peer})}
	s.indexJobs = map[sourceIndexKey]*projectSourceIndexJob{key: {cancel: cancelJob}}
	crlf := strings.ReplaceAll(peer, "\n", "\r\n")
	write(sibling, crlf)
	s.noticeWatchedSourceChange(true)
	if s.indexGeneration.Load() != generation || jobContext.Err() != nil ||
		s.storeObservedSourceRevision(generation, event, &baselineNative, &projectionObservation{revision: baselineExact}, 2, false) {
		t.Fatal("a line-ending change canceled native work or accepted a pre-event observation")
	}
	if native, exact := listing(); native != baselineNative || exact == baselineExact || exact == "" {
		t.Fatal("the watched observation did not immediately publish the new exact revision")
	}
	s.mu.Lock()
	fresh, current := s.projectProjectionAtRevision(active, source, revision)
	s.mu.Unlock()
	if fresh == opened || current == revision || fresh.Element("Shared::Reading").Spans.Name.Start != strings.Index(crlf, "Reading") {
		t.Fatal("the old revision reused stale sibling byte offsets")
	}
	s.prepareSourceIndex(t.Context(), sourceIndexPreparation{})
	if native, exact := listing(); native != baselineNative || exact != current {
		t.Fatal("fresh native and lexical observations were not published separately")
	}
	// An unwatched rewrite should also become visible during the periodic scan.
	write(sibling, peer)
	s.prepareSourceIndex(t.Context(), sourceIndexPreparation{})
	if native, exact := listing(); native != baselineNative || exact != baselineExact {
		t.Fatal("polling did not detect the exact-source change without a watcher event")
	}
}

func TestWatchedSourceChangePublishesProjectionBeforeNativePreparation(t *testing.T) {
	const file = "Model.sysml"
	const before, after = "package First;", "package Other;"
	s := newServer(t.TempDir(), nil)
	s.recursive = true
	s.indexWake = make(chan struct{}, 1)
	path := filepath.Join(s.workspace, file)
	if err := os.WriteFile(path, []byte(before), 0600); err != nil {
		t.Fatal(err)
	}
	s.prepareSourceIndex(t.Context(), sourceIndexPreparation{})
	previous := s.indexSource.Load()
	if previous == nil || s.indexProjection.Load() == nil {
		t.Fatal("the initial source was not observed")
	}
	key := sourceIndexKey{snapshot: sourceIndexSnapshot(map[string]string{file: before})}
	jobContext, cancelJob := context.WithCancel(t.Context())
	defer cancelJob()
	s.indexJobs = map[sourceIndexKey]*projectSourceIndexJob{key: {cancel: cancelJob}}
	s.setIndexProgress("ready", 1, 1)
	if err := os.WriteFile(path, []byte(after), 0600); err != nil {
		t.Fatal(err)
	}
	s.noticeWatchedSourceChange(true)
	if normal, exact := s.indexSource.Load(), s.indexProjection.Load(); normal == nil || exact == nil || *normal != exact.revision || *normal == *previous {
		t.Fatal("the observed source revision did not advance before native indexing")
	}
	if progress := s.indexProgress.Load(); progress == nil || progress.State != "stale" || progress.Total != 1 ||
		jobContext.Err() != context.Canceled || len(s.indexJobs) != 0 || s.indexRuns.Load() != 0 {
		t.Fatal("the semantic edit did not leave native work pending and cancel obsolete work")
	}
	if err := os.Truncate(path, 17<<20); err != nil {
		t.Fatal(err)
	}
	s.noticeWatchedSourceChange(true)
	if s.indexSource.Load() != nil || s.indexProjection.Load() != nil {
		t.Fatal("a rejected source read retained a reusable revision")
	}
}
