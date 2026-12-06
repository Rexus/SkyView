package server

import (
	"bytes"
	"encoding/json"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/cli"
	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/views"
)

func TestSavedPresentationMetadataRoundTrip(t *testing.T) {
	const file = "model/Presentation.sysml"
	const source = `package Presentation {
    port def Signal;
    part def Assembly {
        part sender { port output : Signal; }
        part receiver { port input : Signal; }
        connection audit connect sender.output to receiver.input;
    }
}`
	const sender = "Presentation::Assembly::sender"
	const receiver = "Presentation::Assembly::receiver"
	const relationship = "Presentation::Assembly::audit"
	const label = "Review <script>sample</script> & confirm"
	const caption = "Operating phase <1> & verify"

	view := views.View{
		ID: "assembly", Title: "Assembly", Owner: ".", Subject: "Presentation::Assembly", Presentation: true,
		Width: 900, Height: 370,
		Nodes: []views.Node{
			{Element: sender, X: 40, Y: 80, Width: 280, Height: 190,
				Compartments: views.Compartments{"ports": json.RawMessage(`"hide"`)}},
			{Element: receiver, X: 550, Y: 80, Width: 280, Height: 190},
		},
		Edges: []views.Edge{{Element: relationship, From: sender, To: receiver,
			Points: [][2]float64{{320, 150}, {550, 150}}, Label: [2]float64{440, 130}}},
	}
	encoded := func() []byte {
		t.Helper()
		raw, err := json.Marshal(views.Config{Version: 2, Views: []views.View{view}})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}

	workspace := t.TempDir()
	instance := New(workspace)
	project, err := projects.Create(instance.projectRoot(), projects.Manifest{Name: "Presentation metadata fixture"},
		map[string][]byte{file: []byte(source)})
	if err != nil {
		t.Fatal(err)
	}
	api := instance.Handler()
	projectURL := "/api/projects/" + project.ID
	viewURL := projectURL + "/files/" + url.PathEscape(file) + "/views"
	viewCall := func(method, path string, body []byte, layoutRevision string, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, bytes.NewReader(body))
		req.Header.Set("If-Match", revisionOf(source))
		req.Header.Set("If-View-Match", layoutRevision)
		res := httptest.NewRecorder()
		api.ServeHTTP(res, req)
		if res.Code != status {
			t.Fatalf("%s %s: %d, want %d: %s", method, path, res.Code, status, res.Body)
		}
		return res
	}
	preview := func(data []byte) views.Scene {
		t.Helper()
		var scene views.Scene
		res := viewCall(http.MethodPost, viewURL+"/preview?view=assembly&format=scene", data, "", http.StatusOK)
		if err := json.Unmarshal(res.Body.Bytes(), &scene); err != nil {
			t.Fatal(err)
		}
		return scene
	}

	initial := encoded()
	baseline := preview(initial)
	firstSave := viewCall(http.MethodPut, viewURL, initial, "", http.StatusOK)
	view.Nodes[0].Labels = []views.Label{{Text: label, X: 24, Y: 130}}
	view.Nodes[0].Shape = "cylinder"
	view.Nodes[1].Shape = "hexagon"
	view.Edges[0].Caption = caption
	edited := encoded()
	result := preview(edited)
	if len(result.Nodes) != 2 || len(baseline.Nodes) != 2 || len(result.Edges) != 1 || len(baseline.Edges) != 1 {
		t.Fatal("metadata edit changed the visible objects")
	}
	card := result.Nodes[0]
	if card.Key != sender || card.ElementID != baseline.Nodes[0].ElementID || len(card.Ports) != 0 ||
		!strings.Contains(card.SVG, `<rect class="diagram-card-outline"`) || !strings.Contains(card.SVG, `class="diagram-presentation-label"`) ||
		!strings.Contains(card.SVG, "Review &lt;script&gt;sample&lt;/script&gt; &amp; confirm") ||
		strings.Contains(card.SVG, "<script>") {
		t.Fatal("presentation label did not render as escaped text on the native card")
	}
	edge := result.Edges[0]
	if edge.Key != relationship || edge.ElementID != baseline.Edges[0].ElementID ||
		edge.From != sender || edge.To != receiver || edge.Unrouted || len(edge.Points) < 2 ||
		!strings.Contains(edge.Label, "audit") || !strings.Contains(edge.Label, "sender.output") ||
		!strings.Contains(edge.Label, caption) || !strings.Contains(edge.SVG, `data-kind="connection"`) ||
		!strings.Contains(edge.SVG, "Operating phase &lt;1&gt; &amp; verify") {
		t.Fatalf("caption replaced the native connection or its hidden port notation: %+v", edge)
	}
	if len(result.Diagnostics) != 2 || !strings.Contains(result.SVG, `<desc id="presentation-diagnostics">`) {
		t.Fatalf("preview and SVG must explain the two unavailable shapes: %v", result.Diagnostics)
	}
	for _, diagnostic := range result.Diagnostics {
		if !strings.Contains(result.SVG, html.EscapeString(diagnostic)) {
			t.Errorf("SVG is missing the preview diagnostic %q", diagnostic)
		}
	}
	if stored := viewCall(http.MethodGet, viewURL, nil, "", http.StatusOK).Body.Bytes(); !bytes.Equal(stored, initial) {
		t.Fatal("metadata preview modified the published view")
	}
	saved := viewCall(http.MethodPut, viewURL, edited, firstSave.Header().Get("ETag"), http.StatusOK)
	view.Nodes[0].Labels[0].Y = view.Nodes[0].Height + 1
	invalid := encoded()
	for method, path := range map[string]string{
		http.MethodPost: viewURL + "/preview?view=assembly&format=scene",
		http.MethodPut:  viewURL,
	} {
		res := viewCall(method, path, invalid, saved.Header().Get("ETag"), http.StatusUnprocessableEntity)
		var message struct {
			Error string `json:"error"`
		}
		field := `nodes["` + sender + `"].labels[0].y`
		if err := json.Unmarshal(res.Body.Bytes(), &message); err != nil || !strings.Contains(message.Error, field) {
			t.Errorf("%s did not explain the invalid label position: %s", method, res.Body)
		}
	}

	assertSaved := func(h http.Handler, projectID string) {
		t.Helper()
		modelURL := "/api/projects/" + projectID + "/files/" + url.PathEscape(file)
		if got := projectCall(t, h, http.MethodGet, modelURL+"/views", nil, http.StatusOK).Body.Bytes(); !bytes.Equal(got, edited) {
			t.Fatal("saved layout did not retain the imported shapes, label, and caption")
		}
		if got := projectCall(t, h, http.MethodGet, modelURL+"/views/assembly", nil, http.StatusOK).Body.String(); got != result.SVG {
			t.Fatal("saved SVG differs from the preview")
		}
		if got := projectCall(t, h, http.MethodGet, modelURL+"/download", nil, http.StatusOK).Body.String(); got != source {
			t.Fatal("presentation metadata edit changed native source bytes")
		}
	}
	assertSaved(New(workspace).Handler(), project.ID)
	archive := projectCall(t, api, http.MethodGet, projectURL+"/export", nil, http.StatusOK).Body.Bytes()
	imported := New(t.TempDir())
	importedAPI := imported.Handler()
	copied := projectUpload(t, importedAPI, archive, "Imported presentation fixture", http.StatusCreated)
	assertSaved(importedAPI, copied.ID)
	output := filepath.Join(t.TempDir(), "assembly.svg")
	var messages, warnings bytes.Buffer
	args := []string{"render", "-project-dir", filepath.Join(imported.projectRoot(), copied.ID), "-in", file, "-view", "assembly", "-out", output}
	if status := cli.Run(args, &messages, &warnings); status != 0 {
		t.Fatalf("offline render failed: %s\n%s", messages.String(), warnings.String())
	}
	if offline, err := os.ReadFile(output); err != nil || string(offline) != result.SVG {
		t.Fatalf("offline SVG differs from the imported saved view: %v", err)
	}
	for _, diagnostic := range result.Diagnostics {
		if !strings.Contains(warnings.String(), diagnostic) {
			t.Errorf("offline render did not report %q", diagnostic)
		}
	}
}
