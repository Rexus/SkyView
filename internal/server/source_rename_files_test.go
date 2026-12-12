package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

func TestProjectRenameRebasesUneditedViewAndReplaysAllFiles(t *testing.T) {
	s := newServer(t.TempDir(), nil)
	const origin = "Types.sysml"
	const dashboard = "Dashboard.sysml"
	const oldID = "Types::Component::member"
	const newID = "Types::Component::New part"
	const types = `package Types {
    doc /* Satellite 🛰 */
    part def Component {
        part member;
        part spare;
        dependency route from member to spare;
    }
}`
	const main = `package Main { part rig { part controller : Types::Component; } }`
	const dash = `package Dashboard;`
	files := map[string]string{origin: types, "Main.sysml": main, dashboard: dash}
	for name, content := range files {
		if err := s.writeFile(name, content); err != nil {
			t.Fatal(err)
		}
	}
	project := sysml.ParseProject(dashboard, dash, files)
	anchor, err := project.Select("Main::rig::controller")
	if err != nil {
		t.Fatal(err)
	}
	var oldOccurrence string
	for _, entry := range project.ViewMembers(anchor) {
		if entry.Name == "member" {
			oldOccurrence = entry.ID
		}
	}
	if !strings.HasPrefix(oldOccurrence, "occurrence:") {
		t.Fatalf("missing occurrence: %q", oldOccurrence)
	}
	const fileKey = "file:Types.sysml#" + oldID
	config := views.Config{Version: 2, Views: []views.View{{ID: "details", Title: "Details", Owner: ".",
		Subject: "Main::rig", Presentation: true, Width: 990, Height: 520,
		Nodes: []views.Node{
			{Element: anchor.ViewKey(), X: 30, Y: 30, Width: 480, Height: 410},
			{Element: oldOccurrence, Parent: anchor.ViewKey(), X: 90, Y: 175, Width: 185, Height: 115},
			{Element: fileKey, X: 610, Y: 50, Width: 200, Height: 110},
		},
		OmittedEdges: []views.Edge{{Element: "Types::Component::route", From: fileKey, To: "Types::Component::spare"}},
	}}}
	if err := config.Views[0].Validate(project); err != nil {
		t.Fatal(err)
	}
	rawView, _ := json.Marshal(config)
	viewPath, err := s.viewsPath(dashboard)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.writeWorkspaceFile(viewPath, rawView); err != nil {
		t.Fatal(err)
	}
	rawLayout := []byte(`{"version":3,"notes":{"n":{"targetId":"Types::Component::member","text":"keep me","x":10}},"arrangements":{"Types::Component::member":{"pattern":"grid"}},"scopes":{"Types::Component":{"containment":{"Types::Component::member":{"x":22,"y":44}}}}}`)
	if err := s.writeLayout(origin, rawLayout); err != nil {
		t.Fatal(err)
	}
	draftPath, err := s.viewDraftPath(dashboard)
	if err != nil {
		t.Fatal(err)
	}
	draft, _ := json.Marshal(viewDraft{Base: revisionOf(string(rawView)), Config: rawView})
	writeDraft := func() {
		t.Helper()
		if err := s.writeWorkspaceFile(draftPath, draft); err != nil {
			t.Fatal(err)
		}
	}
	removeDraft := func() {
		t.Helper()
		if err := s.removeWorkspacePath(draftPath, false); err != nil {
			t.Fatal(err)
		}
	}
	newSource := strings.ReplaceAll(types, "member", "'New part'")
	candidate := map[string]string{origin: newSource, "Main.sysml": main, dashboard: dash}
	editAt := func(pos int, declaration bool) renameSite {
		from := len(utf16.Encode([]rune(types[:pos])))
		return renameSite{SourceSite: standards.SourceSite{File: origin, Declaration: declaration, From: from, To: from + len("member")},
			Before: "member", After: "'New part'"}
	}
	prepare := func() (*sourceRename, error) {
		plan := &sourceRename{
			file: origin, snapshot: standards.SnapshotHash(files), changed: map[string]string{origin: newSource},
			edits: map[string][]renameSite{origin: {editAt(strings.Index(types, "member"), true), editAt(strings.LastIndex(types, "member"), false)}},
		}
		err := s.prepareRenamedFiles(files, candidate, plan)
		return plan, err
	}
	writeDraft()
	if _, err := prepare(); err == nil || !strings.Contains(err.Error(), "diagram draft") {
		t.Fatalf("affected active draft should block the rename: %v", err)
	}
	removeDraft()
	plan, err := prepare()
	if err != nil {
		t.Fatal(err)
	}
	if plan.oldElementID != oldID || plan.newElementID != newID {
		t.Fatalf("projected rename identity=%q -> %q", plan.oldElementID, plan.newElementID)
	}
	writeDraft()
	if err := s.replaceRenameFiles(plan.renameFiles, false); err == nil {
		t.Fatal("an autosave introduced after preview did not block the rename")
	}
	removeDraft()
	if got, _ := s.readFile(origin); got != types {
		t.Fatal("refusal changed project source")
	}
	if err := s.replaceRenameFiles(plan.renameFiles, false); err != nil {
		t.Fatal(err)
	}
	receipt := s.rememberRename(plan)
	viewAfter, err := s.readViews(dashboard)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := views.Parse(viewAfter)
	if err != nil {
		t.Fatal(err)
	}
	v := saved.Views[0]
	if v.Nodes[1].Element != strings.Replace(oldOccurrence, "#member", "#New%20part", 1) ||
		v.Nodes[2].Element != "file:Types.sysml#"+newID || v.OmittedEdges[0].From != v.Nodes[2].Element ||
		v.Nodes[1].X != 90 || v.Nodes[1].Parent != anchor.ViewKey() {
		t.Fatalf("cross-file view lost its identity or placement: %+v", v)
	}
	layoutAfter, err := s.readLayout(origin)
	if err != nil || bytes.Contains(layoutAfter, []byte(oldID)) || bytes.Count(layoutAfter, []byte(newID)) != 3 {
		t.Fatalf("Model layout identity did not follow rename: %s (%v)", layoutAfter, err)
	}
	if actual, _ := s.readFile(dashboard); actual != dash {
		t.Fatal("view-only file source changed")
	}

	handler := s.Handler()
	requestReplay := func(direction string, status int) FileResponse {
		t.Helper()
		body, _ := json.Marshal(map[string]string{"token": receipt.token, "direction": direction})
		r := httptest.NewRequest(http.MethodPost, "/api/projects/workspace/files/"+origin+"/rename-replay", bytes.NewReader(body))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s: status=%d, wanted=%d: %s", direction, w.Code, status, w.Body)
		}
		var response FileResponse
		if status == http.StatusOK {
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
		}
		return response
	}
	if err := s.writeFile("Main.sysml", main+"\n"); err != nil {
		t.Fatal(err)
	}
	requestReplay("undo", http.StatusConflict)
	if err := s.writeFile("Main.sysml", main); err != nil {
		t.Fatal(err)
	}
	if err := s.writeLayout(origin, append(bytes.Clone(layoutAfter), '\n')); err != nil {
		t.Fatal(err)
	}
	requestReplay("undo", http.StatusConflict)
	if err := s.writeLayout(origin, layoutAfter); err != nil {
		t.Fatal(err)
	}
	reversed := requestReplay("undo", http.StatusOK)
	undoneView, _ := s.readViews(dashboard)
	undoneLayout, _ := s.readLayout(origin)
	if reversed.Content != types || reversed.RenamedElementID != oldID ||
		!bytes.Equal(undoneView, rawView) || !bytes.Equal(undoneLayout, rawLayout) {
		t.Fatal("undo did not restore exact source and presentation bytes")
	}
	requestReplay("undo", http.StatusConflict)
	redone := requestReplay("redo", http.StatusOK)
	redoneView, _ := s.readViews(dashboard)
	redoneLayout, _ := s.readLayout(origin)
	if redone.Content != newSource || redone.RenamedElementID != newID ||
		!bytes.Equal(redoneView, viewAfter) || !bytes.Equal(redoneLayout, layoutAfter) {
		t.Fatal("redo did not restore exact source and presentation bytes")
	}
}

func TestProjectRenameRebasesSavedActionFlowMarkers(t *testing.T) {
	const file = "Process.sysml"
	const original = `package Process {
    action def Sequence {
        action step;
        first start then step;
        first step then done;
    }
}`
	const renamed = "Inspection"
	candidate := strings.Replace(original, "Sequence", renamed, 1)
	files := map[string]string{file: original}
	before := sysml.ParseProject(file, original, files)
	after := sysml.ParseProject(file, candidate, map[string]string{file: candidate})
	v, err := views.NewActionFlow(before, "Process::Sequence")
	if err != nil {
		t.Fatal(err)
	}
	v.Nodes[1].X += 5
	raw, _ := json.Marshal(views.Config{Version: 2, Views: []views.View{v}})
	start := strings.Index(original, "Sequence")
	translate := renameDeclarations(before, after, files, map[string][]renameSite{
		file: {{SourceSite: standards.SourceSite{From: start, To: start + len("Sequence")}, After: renamed}},
	})
	output, err := rebaseViewConfig(raw, func(views.View) (*sysml.Model, *sysml.Model) { return before, after },
		func(key string) (string, error) { return sysml.RebaseViewIdentity(before, after, key, translate) })
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := views.Parse(output)
	if err != nil {
		t.Fatal(err)
	}
	updated := cfg.Views[0]
	if err := updated.Validate(after); err != nil {
		t.Fatal(err)
	}
	if updated.Subject != "Process::Inspection" || updated.Nodes[0].Element != "builtin:Process::Inspection::start" ||
		updated.Nodes[2].Element != "builtin:Process::Inspection::done" || updated.Nodes[1].X != v.Nodes[1].X {
		t.Fatalf("Action flow marker or saved geometry was lost: %+v", updated)
	}
}

func TestProjectRenameRollsBackPartialWritesAndHistory(t *testing.T) {
	first, second := []byte("first"), []byte("second")
	disk := map[string][]byte{"first": first, "second": second}
	injected := errors.New("injected write failure")
	writes := []renameWrite{
		{path: "snapshot", after: first},
		{path: "first", before: first, after: []byte("updated first")},
		{path: "second", before: second, after: []byte("updated second")},
	}
	err := commitRenameWrites(writes,
		func(path string, _ int64) ([]byte, error) { return disk[path], nil },
		func(path string, _, data []byte) error {
			if path == "second" {
				return injected
			}
			if data == nil {
				delete(disk, path)
			} else {
				disk[path] = data
			}
			return nil
		})
	if !errors.Is(err, injected) || len(disk) != 2 ||
		!bytes.Equal(disk["first"], first) || !bytes.Equal(disk["second"], second) {
		t.Fatalf("failed transaction did not roll back prior writes: %v, %q", err, disk)
	}
}
