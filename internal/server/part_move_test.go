package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/views"
)

func TestPartMoveRejectsStaleSourceAndCircularOwnership(t *testing.T) {
	const file, source = "Kit.sysml", "package Kit { part probe { part adapter; } part frame; }"
	s := New(t.TempDir())
	if err := s.writeFile(file, source); err != nil {
		t.Fatal(err)
	}
	handler := s.Handler()
	request := func(revision, parent string, status int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodPatch, "/api/files/"+file+"/part-owner",
			strings.NewReader(`{"id":"Kit::probe","parentId":"`+parent+`"}`))
		req.Header.Set("If-Match", revision)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != status {
			t.Fatalf("got %d, want %d: %s", res.Code, status, res.Body)
		}
		if saved, err := s.readFile(file); err != nil || saved != source {
			t.Fatalf("refused move changed source: %q, %v", saved, err)
		}
	}
	request(revisionOf("stale"), "Kit::frame", http.StatusConflict)
	request(revisionOf(source), "Kit::probe::adapter", http.StatusUnprocessableEntity)
}

func TestNativePartMovePreservesBindingsAndSavedViews(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires the installed pinned SysML checker")
	}
	const file, sibling = "Kit.sysml", "Review.sysml"
	const source = `package Kit {
    part def Sensor;
    part rig {
        part housing { part def Sensor; }
        part probe : Sensor {
            doc /* Preserve probe 🛰. */
        }
    }
}
`
	const review = "package Review { dependency observation from Kit::rig::probe to Kit::rig::housing; }\n"
	const layout = `{"Version":2,"Views":[{"id":"rig","title":"Review","owner":".","subject":"Kit::rig","presentation":true,"width":470,"height":300,"nodes":[{"element":"Kit::rig::probe","x":40,"y":50,"width":184,"height":100}],"edges":[]}]}`
	root := t.TempDir()
	runner := standards.NewRunner(standards.DefaultHome(), "java")
	s := newServer(root, runner)
	s.recursive = true
	for name, content := range map[string]string{file: source, sibling: review, sharedViewFileName(sibling): layout} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	handler := s.Handler()
	request := func(method, path, body, revision string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/api/files/"+path, strings.NewReader(body))
		req.Header.Set("If-Match", revision)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, res.Code, want, res.Body)
		}
		return res.Body.String()
	}
	assertFile := func(name, want string) {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(root, name))
		if err != nil || string(raw) != want {
			t.Fatalf("unexpected contents of %s: %s (%v)", name, raw, err)
		}
	}
	parseEdit := func(raw string) FileResponse {
		t.Helper()
		var result FileResponse
		if err := json.Unmarshal([]byte(raw), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	move := parseEdit(request(http.MethodPatch, file+"/part-owner",
		`{"id":"Kit::rig::probe","parentId":"Kit::rig::housing"}`, revisionOf(source), http.StatusOK))
	const movedID = "Kit::rig::housing::probe"
	if move.MovedElementID != movedID || move.ProjectEditToken == "" ||
		len(move.AffectedViewFiles) != 1 || move.AffectedViewFiles[0] != sibling {
		t.Fatalf("invalid move receipt: %s %s %v", move.MovedElementID, move.ProjectEditToken, move.AffectedViewFiles)
	}
	if !strings.Contains(move.Content, "part probe : Kit::Sensor") || !strings.Contains(move.Content, "doc /* Preserve probe 🛰. */") {
		t.Fatalf("moved declaration lost its original type binding or text:\n%s", move.Content)
	}
	nestedReview := strings.Replace(review, "Kit::rig::probe", movedID, 1)
	assertFile(sibling, nestedReview)
	nestedLayout := request(http.MethodGet, sibling+"/views", "", "", http.StatusOK)
	config, err := views.Parse([]byte(nestedLayout))
	if err != nil || len(config.Views) != 1 || len(config.Views[0].Nodes) != 1 {
		t.Fatalf("saved view could not be read: %s (%v)", nestedLayout, err)
	}
	node := config.Views[0].Nodes[0]
	if node.Element != movedID || node.X != 40 || node.Y != 50 {
		t.Fatalf("saved selection or placement lost: %+v", node)
	}
	replay := func(direction string) FileResponse {
		return parseEdit(request(http.MethodPost, file+"/project-edit/replay",
			`{"token":"`+move.ProjectEditToken+`","direction":"`+direction+`"}`, "", http.StatusOK))
	}
	if undo := replay("undo"); undo.Content != source || undo.MovedElementID != "Kit::rig::probe" {
		t.Fatalf("undo did not restore the declaration and its original selection: %q %q", undo.Content, undo.MovedElementID)
	}
	assertFile(sibling, review)
	assertFile(sharedViewFileName(sibling), layout)
	if redo := replay("redo"); redo.Content != move.Content || redo.MovedElementID != movedID {
		t.Fatalf("redo did not restore the move and selection: %q %q", redo.Content, redo.MovedElementID)
	}
	assertFile(sibling, nestedReview)
	assertFile(sharedViewFileName(sibling), nestedLayout)

	reopened := newServer(root, runner)
	reopened.recursive = true
	handler = reopened.Handler()
	view := request(http.MethodGet, sibling+"/views/rig", "", "", http.StatusOK)
	if !strings.Contains(view, movedID) {
		t.Fatalf("reopened SVG lost the moved identity:\n%s", view)
	}
}
