package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

func TestRelationshipEndpointEditRevisesSavedSelectionsTogether(t *testing.T) {
	const file, other = "Plant.sysml", "Review.sysml"
	const transmitter, receiver, spare = "Plant::rig::transmitter", "Plant::rig::receiver", "Plant::rig::spare"
	const id = "Plant::rig::link"
	const source = `package Plant {
    part rig {
        part transmitter {
            port alternate;
            port signal;
        }
        part receiver { port signal; }
        part spare { port signal; }
        connection link connect transmitter.signal to receiver.signal;
    }
}`
	root := t.TempDir()
	s := New(root)
	s.recursive = true
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(file, []byte(source))
	const otherSource = "package Review;"
	write(other, []byte(otherSource))
	view := views.View{
		ID: "review", Title: "Plant layout", Owner: ".", Subject: "Plant::rig",
		Presentation: true, Width: 900, Height: 500,
		Nodes: []views.Node{
			{Element: transmitter, X: 60, Y: 80, Width: 220, Height: 160},
			{Element: receiver, X: 370, Y: 80, Width: 220, Height: 160},
			{Element: spare, X: 640, Y: 80, Width: 220, Height: 160},
		},
		Edges: []views.Edge{{
			Element: id, From: transmitter, To: receiver, Caption: "Review wiring",
			Points: [][2]float64{{280, 160}, {370, 160}}, Label: [2]float64{320, 140}, LabelMoved: true,
		}},
	}
	encode := func(items ...views.View) []byte {
		t.Helper()
		data, err := json.Marshal(views.Config{Version: 2, Views: items})
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	base := encode(view)
	write(sharedViewFileName(file), base)
	review := view
	review.ID, review.Title = "secondary", "Secondary layout"
	review.Nodes, review.Edges = append([]views.Node(nil), view.Nodes...), append([]views.Edge(nil), view.Edges...)
	review.Nodes[2].Element = "file:Plant.sysml#" + spare
	review.Edges[0].Element = "file:Plant.sysml#" + id
	omitted := review
	omitted.ID, omitted.Title = "omitted", "Omitted layout"
	omitted.OmittedEdges, omitted.Edges = omitted.Edges, nil
	secondBase := encode(review, omitted)
	write(sharedViewFileName(other), secondBase)
	handler := s.Handler()
	patch := func(revision, from, to string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := sysml.RelationshipRetarget{ID: id,
			From: &sysml.PortEndpoint{NodeID: transmitter, PortID: transmitter + "::" + from},
			To:   &sysml.PortEndpoint{NodeID: to, PortID: to + "::signal"},
		}
		body, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodPatch, "/api/files/"+file+"/relationship", bytes.NewReader(body))
		request.Header.Set("If-Match", revision)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != want {
			t.Fatalf("retarget %d rather than %d: %s", response.Code, want, response.Body)
		}
		return response
	}
	assertBytes := func(name string, prior []byte) {
		t.Helper()
		raw, err := s.readViews(name)
		if err != nil || !bytes.Equal(raw, prior) {
			t.Fatalf("unexpected layout change in %s: %v\n%s", name, err, raw)
		}
	}
	assertSource := func(name, prior string) {
		t.Helper()
		raw, err := s.readFile(name)
		if err != nil || raw != prior {
			t.Fatalf("unexpected source change in %s: %v\n%s", name, err, raw)
		}
	}

	var same FileResponse
	if err := json.Unmarshal(patch(revisionOf(source), "alternate", receiver, http.StatusOK).Body.Bytes(), &same); err != nil {
		t.Fatal(err)
	}
	assertBytes(file, base)
	assertBytes(other, secondBase)

	draft, err := json.Marshal(viewDraft{Base: revisionOf(string(secondBase)), Config: secondBase})
	if err != nil {
		t.Fatal(err)
	}
	draftPath, err := s.viewDraftPath(other)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.writeWorkspaceFile(draftPath, draft); err != nil {
		t.Fatal(err)
	}
	if response := patch(same.Revision, "alternate", spare, http.StatusUnprocessableEntity); !strings.Contains(response.Body.String(), "draft") {
		t.Fatalf("expected the affected draft to be reported: %s", response.Body)
	}
	assertBytes(file, base)
	assertBytes(other, secondBase)
	assertSource(file, same.Content)
	if err := s.removeWorkspacePath(draftPath, false); err != nil {
		t.Fatal(err)
	}

	missing := review
	missing.Nodes = missing.Nodes[:2]
	missingBase := encode(missing, omitted)
	write(sharedViewFileName(other), missingBase)
	if response := patch(same.Revision, "alternate", spare, http.StatusUnprocessableEntity); !strings.Contains(response.Body.String(), other) || !strings.Contains(response.Body.String(), review.Title) {
		t.Fatalf("expected the specific saved layout and file: %s", response.Body)
	}
	assertBytes(file, base)
	assertBytes(other, missingBase)
	assertSource(file, same.Content)

	write(sharedViewFileName(other), secondBase)
	var changed FileResponse
	if err := json.Unmarshal(patch(same.Revision, "alternate", spare, http.StatusOK).Body.Bytes(), &changed); err != nil {
		t.Fatal(err)
	}
	if changed.ProjectEditToken == "" || !reflect.DeepEqual(changed.AffectedViewFiles, []string{file, other}) {
		t.Fatalf("retarget did not return a scoped project edit receipt: %+v", changed.AffectedViewFiles)
	}
	want := strings.Replace(same.Content, "to receiver.signal;", "to spare.signal;", 1)
	assertSource(file, want)
	assertSource(other, otherSource)
	sources := map[string]string{file: want, other: otherSource}
	afterLayouts := map[string][]byte{}
	for filename, key := range map[string]string{file: spare, other: review.Nodes[2].Element} {
		raw, err := s.readViews(filename)
		if err != nil {
			t.Fatal(err)
		}
		afterLayouts[filename] = raw
		config, err := views.Parse(raw)
		if err != nil {
			t.Fatal(err)
		}
		edge := config.Views[0].Edges[0]
		if edge.To != key || edge.From != transmitter || edge.Caption != view.Edges[0].Caption || !edge.LabelMoved {
			t.Fatalf("%s lost stable relationship layout settings: %+v", filename, edge)
		}
		model := sysml.ParseProject(filename, sources[filename], sources)
		scene, err := views.BuildModelScene(sources[filename], config.Views[0], model)
		if err != nil || scene.Edges[0].Unrouted {
			t.Fatalf("retargeted diagram %s did not render: %v", filename, err)
		}
		if filename == other && !reflect.DeepEqual(config.Views[1].OmittedEdges, omitted.OmittedEdges) {
			t.Fatal("omitted connector was changed by another view's displayed edit")
		}
	}
	replay := func(direction string, want int) {
		t.Helper()
		body, err := json.Marshal(map[string]string{"token": changed.ProjectEditToken, "direction": direction})
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(http.MethodPost, "/api/files/"+file+"/project-edit/replay", bytes.NewReader(body))
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, request)
		if response.Code != want {
			t.Fatalf("%s retarget returned %d rather than %d: %s", direction, response.Code, want, response.Body)
		}
	}
	concurrent := append(bytes.Clone(afterLayouts[other]), ' ')
	write(sharedViewFileName(other), concurrent)
	replay("undo", http.StatusConflict)
	assertSource(file, want)
	assertBytes(file, afterLayouts[file])
	assertBytes(other, concurrent)
	write(sharedViewFileName(other), afterLayouts[other])
	replay("undo", http.StatusOK)
	assertSource(file, same.Content)
	assertBytes(file, base)
	assertBytes(other, secondBase)
	replay("redo", http.StatusOK)
	assertSource(file, want)
	assertBytes(file, afterLayouts[file])
	assertBytes(other, afterLayouts[other])
}
