package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/cli"
	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/views"
)

func TestSavedViewGeometryRoundTrip(t *testing.T) {
	const file = "model/Geometry.sysml"
	const source = `package Geometry {
    port def Signal;
    part def Assembly {
        part transmitter {
            doc /* Sends a signal to the receiver. */
            port output : Signal;
        }
        part receiver { port input : Signal; }
        connection link connect transmitter.output to receiver.input;
    }
}`
	const left, right = "Geometry::Assembly::transmitter", "Geometry::Assembly::receiver"
	const relation, frame, legacy = "Geometry::Assembly::link", "equipment", "legacy-classification"
	view := views.View{
		ID: "assembly", Title: "Assembly", Owner: ".", Subject: "Geometry::Assembly", Presentation: true,
		Width: 1200, Height: 900,
		Boundaries: []views.Boundary{
			{ID: frame, Label: "Equipment", Kind: "group", X: 40, Y: 40, Width: 1080, Height: 370},
			{ID: legacy, Label: "Imported classification", Kind: "legacy-rack", X: 65, Y: 570, Width: 300, Height: 160},
		},
		Nodes: []views.Node{
			{Element: left, Parent: frame, X: 80, Y: 100, Width: 240, Height: 160},
			{Element: right, Parent: frame, X: 790, Y: 100, Width: 240, Height: 160},
		},
		Edges: []views.Edge{{Element: relation, From: left, To: right, Points: [][2]float64{{320, 185}, {790, 185}}, Label: [2]float64{680, 172}}},
	}
	config := func() []byte {
		t.Helper()
		data, err := json.Marshal(views.Config{Version: 2, Views: []views.View{view}})
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	workspace := t.TempDir()
	s := New(workspace)
	project, err := projects.Create(s.projectRoot(), projects.Manifest{Name: "Geometry fixture"}, map[string][]byte{file: []byte(source)})
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/projects/" + project.ID
	viewPath := base + "/files/" + url.PathEscape(file) + "/views"
	api := s.Handler()
	request := func(method, path string, body []byte, viewRevision string) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, bytes.NewReader(body))
		r.Header.Set("If-Match", revisionOf(source))
		if viewRevision != "" {
			r.Header.Set("If-View-Match", viewRevision)
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("%s %s: got %d: %s", method, path, w.Code, w.Body)
		}
		return w
	}
	previewPath := viewPath + "/preview?view=assembly&format=scene"
	preview := func(data []byte) views.Scene {
		t.Helper()
		var scene views.Scene
		if err := json.Unmarshal(request(http.MethodPost, previewPath, data, "").Body.Bytes(), &scene); err != nil {
			t.Fatal(err)
		}
		return scene
	}
	initial := config()
	baseline := preview(initial)
	stored := request(http.MethodPut, viewPath, initial, "")
	view.Nodes[0].Width, view.Nodes[0].Height = 600, 220
	view.Edges[0].Points[0][0] = 680
	resized := config()
	scene := preview(resized)
	find := func(scene views.Scene, key string) views.SceneNode {
		t.Helper()
		index := slices.IndexFunc(scene.Nodes, func(node views.SceneNode) bool { return node.Key == key })
		if index < 0 {
			t.Fatalf("missing scene node %s", key)
		}
		return scene.Nodes[index]
	}
	before := find(baseline, left)
	sender, receiver := find(scene, left), find(scene, right)
	if sender.Width != 600 || sender.Height != 220 || sender.X != before.X || sender.Y != before.Y ||
		sender.ElementID == "" || sender.ElementID != before.ElementID || sender.Parent != frame {
		t.Fatalf("resized card lost its geometry, ownership or native identity: %+v", sender)
	}
	if original := find(baseline, right); receiver.X != original.X || receiver.Y != original.Y ||
		receiver.Width != original.Width || receiver.Height != original.Height || receiver.ElementID != original.ElementID {
		t.Fatalf("resizing changed the untouched sibling: %+v", receiver)
	}
	if len(sender.Ports) != 1 || sender.Ports[0].Name != "output" || len(receiver.Ports) != 1 || receiver.Ports[0].Name != "input" {
		t.Fatalf("native ports were lost: %v, %v", sender.Ports, receiver.Ports)
	}
	if len(scene.Edges) != 1 || len(baseline.Edges) != 1 {
		t.Fatalf("expected one native connection before and after the edit, got %d and %d", len(baseline.Edges), len(scene.Edges))
	}
	edge := scene.Edges[0]
	if edge.From != left || edge.To != right || edge.ElementID == "" || edge.ElementID != baseline.Edges[0].ElementID || edge.Unrouted || len(edge.Points) < 2 {
		t.Fatalf("resizing changed or disconnected the native relationship: %+v", edge)
	}
	start, end := edge.Points[0], edge.Points[len(edge.Points)-1]
	if start != [2]float64{sender.X + sender.Width, sender.Y + sender.Ports[0].Y} ||
		end != [2]float64{receiver.X, receiver.Y + receiver.Ports[0].Y} {
		t.Fatalf("resized connection misses the original ports: %v to %v", start, end)
	}
	if saved := request(http.MethodGet, viewPath, nil, "").Body.Bytes(); !bytes.Equal(saved, initial) {
		t.Fatal("resized preview overwrote the published view before Save views")
	}
	resizedRevision := request(http.MethodPut, viewPath, resized, stored.Header().Get("ETag")).Header().Get("ETag")
	svg := []byte(scene.SVG)
	for _, glyph := range []string{`data-model="Geometry::Assembly::transmitter"`, `width="598.5" height="218.5"`, "Sends a signal to the receiver."} {
		if !strings.Contains(scene.SVG, glyph) {
			t.Fatalf("SVG lost the resized card, dimensions or native compartment: missing %q", glyph)
		}
	}
	if strings.Contains(scene.SVG, "resize-handle") {
		t.Fatal("SVG exposed viewport resize controls")
	}
	assertSaved := func(h http.Handler, projectID string, expectedConfig, expectedSVG []byte) {
		t.Helper()
		modelPath := "/api/projects/" + projectID + "/files/" + url.PathEscape(file)
		if saved := projectCall(t, h, http.MethodGet, modelPath+"/views", nil, 200).Body.Bytes(); !bytes.Equal(saved, expectedConfig) {
			t.Fatal("saved view did not reopen with the exact edited layout")
		}
		if export := projectCall(t, h, http.MethodGet, modelPath+"/views/assembly", nil, 200).Body.Bytes(); !bytes.Equal(export, expectedSVG) {
			t.Fatal("SVG exported from the saved view differs from the preview")
		}
		if contents := projectCall(t, h, http.MethodGet, modelPath+"/download", nil, 200).Body.String(); contents != source {
			t.Fatal("presentation edit changed native source bytes")
		}
	}
	assertSaved(New(workspace).Handler(), project.ID, resized, svg)

	// An explicitly moved frame carries its children and the interior relationship with it.
	const dx, dy = 30, 60
	view.Boundaries[0].X += dx
	view.Boundaries[0].Y += dy
	view.Boundaries[0].Kind = "tier"
	for index := range view.Nodes {
		view.Nodes[index].X += dx
		view.Nodes[index].Y += dy
	}
	for index := range view.Edges[0].Points {
		view.Edges[0].Points[index][0] += dx
		view.Edges[0].Points[index][1] += dy
	}
	view.Edges[0].Label[0] += dx
	view.Edges[0].Label[1] += dy
	view.Width, view.Height = 1800, 1120
	moved := config()
	final := preview(moved)
	for _, key := range []string{frame, left, right} {
		original, shifted := find(scene, key), find(final, key)
		if shifted.X != original.X+dx || shifted.Y != original.Y+dy || shifted.Width != original.Width || shifted.Height != original.Height ||
			shifted.Parent != original.Parent || shifted.ElementID != original.ElementID {
			t.Fatalf("moving the frame lost the relative geometry or identity of %s", key)
		}
	}
	original, untouched := find(scene, legacy), find(final, legacy)
	if untouched.X != original.X || untouched.Y != original.Y || untouched.SVG != original.SVG {
		t.Fatal("editing the view changed the unrelated imported boundary")
	}
	if len(final.Edges) != 1 || final.Edges[0].ElementID != edge.ElementID || final.Edges[0].Unrouted || len(final.Edges[0].Points) < 2 {
		t.Fatal("moving the frame changed or disconnected its native relationship")
	}
	line := final.Edges[0].Points
	if line[0] != [2]float64{start[0] + dx, start[1] + dy} || line[len(line)-1] != [2]float64{end[0] + dx, end[1] + dy} {
		t.Fatalf("moving the frame detached its ports: %v", line)
	}
	if !strings.Contains(scene.SVG, `viewBox="0 0 1200 900"`) || !strings.Contains(final.SVG, `viewBox="0 0 1800 1120"`) ||
		!strings.Contains(final.SVG, `data-boundary="equipment" data-boundary-kind="tier"`) ||
		!strings.Contains(final.SVG, `data-boundary="legacy-classification" data-boundary-kind="legacy-rack"`) {
		t.Fatal("SVG did not preserve the edited canvas and boundary kinds")
	}
	request(http.MethodPut, viewPath, moved, resizedRevision)
	finalSVG := []byte(final.SVG)
	assertSaved(New(workspace).Handler(), project.ID, moved, finalSVG)
	archive := projectCall(t, api, http.MethodGet, base+"/export", nil, 200).Body.Bytes()
	imported := New(t.TempDir())
	importAPI := imported.Handler()
	copy := projectUpload(t, importAPI, archive, "Imported geometry fixture", 201)
	assertSaved(importAPI, copy.ID, moved, finalSVG)
	output := filepath.Join(t.TempDir(), "assembly.svg")
	var messages bytes.Buffer
	args := []string{"render", "-project-dir", filepath.Join(imported.projectRoot(), copy.ID), "-in", file, "-view", "assembly", "-out", output}
	if status := cli.Run(args, &messages, &messages); status != 0 {
		t.Fatalf("offline render failed: %s", messages.String())
	}
	if offline, err := os.ReadFile(output); err != nil || !bytes.Equal(offline, finalSVG) {
		t.Fatalf("offline SVG differs from the imported saved view: %v", err)
	}
}
