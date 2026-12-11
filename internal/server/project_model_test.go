package server

import (
	"os"
	"path/filepath"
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
		after.Element("Reader::reader").TypeID != "" || len(project.projections.entries) != 1 {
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
