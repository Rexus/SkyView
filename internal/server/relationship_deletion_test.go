package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

func TestRelationshipDeletionRemovesCrossFileOmissionsAndReplays(t *testing.T) {
	const file, dashboard = "Plant.sysml", "Dashboard.sysml"
	const owner = "Plant::rig"
	const sender, receiver, spare = owner + "::sender", owner + "::receiver", owner + "::spare"
	const relationship = owner + "::wire"
	const source = `package Plant {
    part rig {
        part sender;
        part receiver;
        part spare;
        dependency wire from sender to receiver;
        dependency backup from sender to spare;
        dependency visible from receiver to spare;
    }
}
`
	const dashboardSource = "package Dashboard;\n"
	root := t.TempDir()
	s := newServer(root, nil)
	s.recursive = true
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(file, []byte(source))
	write(dashboard, []byte(dashboardSource))
	view := views.View{ID: "plant", Title: "Plant layout", Owner: ".", Subject: owner,
		Presentation: true, Width: 850, Height: 400,
		Nodes: []views.Node{
			{Element: sender, X: 40, Y: 80, Width: 200, Height: 140},
			{Element: receiver, X: 310, Y: 80, Width: 200, Height: 140},
			{Element: spare, X: 580, Y: 80, Width: 200, Height: 140},
		},
		Edges: []views.Edge{{
			Element: owner + "::visible", From: receiver, To: spare,
			Points: [][2]float64{{510, 140}, {580, 140}}, Label: [2]float64{545, 126},
		}},
		OmittedEdges: []views.Edge{
			{Element: "file:Plant.sysml#" + relationship, From: sender, To: receiver,
				Points: [][2]float64{{240, 150}, {310, 150}}, Label: [2]float64{275, 136}, LabelMoved: true},
			{Element: owner + "::backup", From: sender, To: spare, Caption: "Keep",
				Points: [][2]float64{{240, 200}, {580, 200}}, Label: [2]float64{410, 188}},
			{Element: owner + "::olderOmission", From: receiver, To: spare},
		},
	}
	currentModel := sysml.ParseProject(file, source, map[string]string{file: source, dashboard: dashboardSource})
	if err := view.Validate(currentModel); err != nil {
		t.Fatal(err)
	}
	original, err := json.MarshalIndent(views.Config{Version: 2, Views: []views.View{view}}, "", "    ")
	if err != nil {
		t.Fatal(err)
	}
	write(legacyViewFileName(dashboard), original)
	snapshot := func() (string, []byte) {
		t.Helper()
		got, err := s.readFile(file)
		if err != nil {
			t.Fatal(err)
		}
		sidecar, err := s.readViews(dashboard)
		if err != nil {
			t.Fatal(err)
		}
		return got, sidecar
	}
	assertState := func(expectSource string, expectView []byte) {
		t.Helper()
		gotSource, gotView := snapshot()
		if gotSource != expectSource || !bytes.Equal(gotView, expectView) {
			t.Fatalf("unexpected source or sidecar state:\n%s\n%s", gotSource, gotView)
		}
	}

	handler := s.Handler()
	route := "/api/projects/workspace/files/" + file
	query := "?id=" + url.QueryEscape(relationship)
	request := func(method, suffix, revision string, body any, status int, result any) {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(method, route+suffix, bytes.NewReader(raw))
		req.Header.Set("If-Match", revision)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, suffix, res.Code, status, res.Body)
		}
		if result != nil {
			if err := json.Unmarshal(res.Body.Bytes(), result); err != nil {
				t.Fatal(err)
			}
		}
	}
	rev := revisionOf(source)
	var preview elementDeletionImpact
	request(http.MethodGet, "/element/delete-impact"+query, rev, nil, http.StatusOK, &preview)
	if preview.OmittedEntries != 1 || len(preview.Blockers) != 0 {
		t.Fatalf("preview should report one saved omission: %+v", preview)
	}
	assertState(source, original)

	// A current autosave based on the saved view must not disappear as a side
	// effect of changing the view's base revision during the deletion.
	draftView := view
	draftView.Title = "Unrelated unsaved title"
	draftView.OmittedEdges = view.OmittedEdges[1:]
	draftConfig, _ := json.Marshal(views.Config{Version: 2, Views: []views.View{draftView}})
	draft, _ := json.Marshal(viewDraft{Base: revisionOf(string(original)), Config: draftConfig})
	draftPath, err := s.viewDraftPath(dashboard)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.writeWorkspaceFile(draftPath, draft); err != nil {
		t.Fatal(err)
	}
	request(http.MethodGet, "/element/delete-impact"+query, rev, nil, http.StatusOK, &preview)
	if len(preview.Blockers) == 0 || !strings.Contains(strings.ToLower(preview.Blockers[0]), "draft") {
		t.Fatalf("preview should explain the affected current draft: %+v", preview)
	}
	request(http.MethodDelete, "/element"+query, rev, nil, http.StatusUnprocessableEntity, nil)
	assertState(source, original)
	if unchanged, err := s.readWorkspaceFile(draftPath, maxLayoutSize+128); err != nil || !bytes.Equal(unchanged, draft) {
		t.Fatalf("a refused deletion disturbed the autosave: %v", err)
	}
	if err := s.removeWorkspacePath(draftPath, false); err != nil {
		t.Fatal(err)
	}

	var deleted struct {
		Content          string
		ProjectEditToken string
	}
	request(http.MethodDelete, "/element"+query, "stale", nil, http.StatusConflict, nil)
	request(http.MethodDelete, "/element"+query, rev, nil, http.StatusOK, &deleted)
	if deleted.ProjectEditToken == "" {
		t.Fatal("relationship deletion did not return a reversible edit")
	}
	expectedSource := strings.Replace(source, "        dependency wire from sender to receiver;\n", "", 1)
	if deleted.Content != expectedSource {
		t.Fatalf("relationship deletion changed unrelated source:\n%s", deleted.Content)
	}
	_, updated := snapshot()
	config, err := views.Parse(updated)
	if err != nil {
		t.Fatal(err)
	}
	actual := config.Views[0]
	if !reflect.DeepEqual(actual.OmittedEdges, view.OmittedEdges[1:]) ||
		!reflect.DeepEqual(actual.Edges, view.Edges) || !reflect.DeepEqual(actual.Nodes, view.Nodes) {
		t.Fatalf("relationship deletion changed unrelated layout: %+v", actual)
	}
	undo := map[string]string{"token": deleted.ProjectEditToken, "direction": "undo"}
	redo := map[string]string{"token": deleted.ProjectEditToken, "direction": "redo"}
	const replay = "/project-edit/replay"
	write(dashboard, []byte(dashboardSource+"// external source edit\n"))
	request(http.MethodPost, replay, "", undo, http.StatusConflict, nil)
	assertState(expectedSource, updated)
	write(dashboard, []byte(dashboardSource))
	changedLayout := append(bytes.Clone(updated), '\n')
	write(legacyViewFileName(dashboard), changedLayout)
	request(http.MethodPost, replay, "", undo, http.StatusConflict, nil)
	assertState(expectedSource, changedLayout)
	write(legacyViewFileName(dashboard), updated)
	request(http.MethodPost, replay, "", undo, http.StatusOK, nil)
	assertState(source, original)
	request(http.MethodPost, replay, "", redo, http.StatusOK, nil)
	assertState(expectedSource, updated)
}
