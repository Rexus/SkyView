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

	"github.com/Rexus/SkyView/internal/cli"
	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

func TestContextualSavedRelationshipsRoundTrip(t *testing.T) {
	const active = "System.sysml"
	files, err := standards.Collect("../sysml/testdata/contextual-relationships")
	if err != nil {
		t.Fatal(err)
	}
	config := contextualViewFixture()
	linked := sysml.ParseProject(active, files[active], files)
	for _, view := range config.Views {
		scene, err := views.BuildModelScene(files[active], view, linked)
		if err != nil {
			t.Fatalf("model scene for %s: %v", view.ID, err)
		}
		for i, edge := range scene.Edges {
			expected := view.Edges[i]
			if edge.Unrouted || len(edge.Points) < 2 || edge.From != expected.From || edge.To != expected.To ||
				!strings.Contains(edge.SVG, `data-from="`+expected.From+`" data-to="`+expected.To+`"`) {
				t.Fatalf("%s did not draw the selected endpoints: %+v", view.ID, edge)
			}
		}
	}
	s := New(t.TempDir())
	rawFiles := make(map[string][]byte, len(files))
	for name, content := range files {
		rawFiles[name] = []byte(content)
	}
	info, err := projects.Create(s.projectRoot(), projects.Manifest{Name: "Context fixture"}, rawFiles)
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/projects/" + info.ID
	modelURL := base + "/files/" + active
	handler := s.Handler()
	call := func(method, path string, body []byte, code int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, path, bytes.NewReader(body))
		r.Header.Set("If-Match", revisionOf(files[active]))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, code, w.Body)
		}
		return w.Body.Bytes()
	}
	memberNames := func(anchor string) map[string]string {
		t.Helper()
		var members []viewMember
		data := call(http.MethodGet, modelURL+"/view-members?parent="+url.QueryEscape(anchor), nil, 200)
		if err := json.Unmarshal(data, &members); err != nil {
			t.Fatal(err)
		}
		result := map[string]string{}
		for _, member := range members {
			result[member.Name] = member.DeclarationID
		}
		return result
	}
	for _, anchor := range []string{"hostA", "hostB"} {
		want := map[string]string{
			"ContextUse::" + anchor + "::processor": "ContextTypes::Computing::processor",
			"ContextUse::" + anchor + "::adapter":   "ContextTypes::Networked::adapter",
			"ContextUse::" + anchor + "::system":    "ContextTypes::Host::system",
			"ContextUse::" + anchor + "::disk":      "ContextTypes::Host::disk",
		}
		if got := memberNames("ContextUse::" + anchor); !reflect.DeepEqual(got, want) {
			t.Fatalf("members of %s: got %v, want %v", anchor, got, want)
		}
	}
	encode := func(config views.Config) []byte {
		t.Helper()
		data, err := json.Marshal(config)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	encoded := encode(config)
	preview := modelURL + "/views/preview?format=scene&view="
	var detailed, nested views.Scene
	for id, scene := range map[string]*views.Scene{"detailed": &detailed, "nested": &nested} {
		if err := json.Unmarshal(call(http.MethodPost, preview+id, encoded, 200), scene); err != nil {
			t.Fatal(err)
		}
	}
	if len(detailed.Edges) != 4 || detailed.Edges[0].ElementID == detailed.Edges[1].ElementID ||
		detailed.Edges[0].DeclarationID != "ContextTypes::Host::wire" || detailed.Edges[1].DeclarationID != detailed.Edges[0].DeclarationID ||
		detailed.Edges[0].From != "occurrence:A#system" || detailed.Edges[1].To != "occurrence:B#disk" ||
		detailed.Edges[2].From != "occurrence:A#disk" || detailed.Edges[2].To != "occurrence:TPL#disk" ||
		detailed.Edges[3].From != "occurrence:A#system/agent" || detailed.Edges[3].To != "occurrence:TPL#image/software" {
		t.Fatalf("contextual scene selected the wrong edge identities or endpoints: %+v", detailed.Edges)
	}
	if len(nested.Edges) != 1 || nested.Edges[0].From != "LEAF" || !nested.Edges[0].SourcePort ||
		strings.Contains(nested.Edges[0].Label, "shell.leaf.endpoint") {
		t.Fatalf("native nested port is not attached to its selected leaf: %+v", nested.Edges)
	}
	omitted := contextualViewFixture()
	omitted.Views[0].OmittedEdges, omitted.Views[0].Edges = omitted.Views[0].Edges[:1], omitted.Views[0].Edges[1:]
	var omission views.Scene
	if err := json.Unmarshal(call(http.MethodPost, preview+"detailed", encode(omitted), 200), &omission); err != nil {
		t.Fatal(err)
	}
	omittedID := detailed.Edges[0].ElementID
	restored := omission.OmittedContextual[omittedID]
	if omission.Omitted[omittedID] != "occurrence:A#wire" || restored == nil || restored.ID != omittedID ||
		restored.DeclarationID != detailed.Edges[0].DeclarationID || len(omission.Edges) != 3 {
		t.Fatalf("omitted inherited connector lost its identity: %+v", omission.OmittedContextual)
	}
	for name, change := range map[string]func(*views.Edge){
		"wrong context": func(edge *views.Edge) { edge.To = "occurrence:B#disk" },
		"reversed":      func(edge *views.Edge) { edge.From, edge.To = edge.To, edge.From },
	} {
		t.Run(name, func(t *testing.T) {
			invalid := contextualViewFixture()
			change(&invalid.Views[0].Edges[0])
			if result := call(http.MethodPost, preview+"detailed", encode(invalid), 422); !bytes.Contains(result, []byte("endpoints differ")) {
				t.Fatalf("wrong validation result: %s", result)
			}
		})
	}
	call(http.MethodPut, modelURL+"/views", encoded, 200)
	const definition = "Definitions.sysml"
	retarget, err := json.Marshal(sysml.RelationshipRetarget{ID: "ContextTypes::Host::wire",
		From: &sysml.PortEndpoint{NodeID: "ContextTypes::Host::disk", PortID: "ContextTypes::Host::disk::inbound"},
		To:   &sysml.PortEndpoint{NodeID: "ContextTypes::Host::system", PortID: "ContextTypes::Host::system::outbound"},
	})
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPatch, base+"/files/"+definition+"/relationship", bytes.NewReader(retarget))
	request.Header.Set("If-Match", revisionOf(files[definition]))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	var rejected struct {
		Error string `json:"error"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &rejected); err != nil {
		t.Fatalf("decode retarget rejection: %v", err)
	}
	if response.Code != http.StatusUnprocessableEntity || !strings.Contains(rejected.Error, "inherited connector") ||
		!strings.Contains(rejected.Error, "view \"detailed\"") {
		t.Fatalf("retarget should identify the inherited edge and its saved view without writing: %d %s", response.Code, response.Body)
	}
	if file := call(http.MethodGet, base+"/files/"+definition+"/download", nil, 200); string(file) != files[definition] {
		t.Fatal("refused retarget modified the connector declaration")
	}
	if saved := call(http.MethodGet, modelURL+"/views", nil, 200); !bytes.Equal(saved, encoded) {
		t.Fatal("refused retarget modified the saved layout")
	}
	archive := projectCall(t, handler, http.MethodGet, base+"/export", nil, 200).Body.Bytes()
	reopened := projectUpload(t, handler, archive, "Reopened context fixture", 201)
	reopenedFiles := "/api/projects/" + reopened.ID + "/files/"
	for name, content := range files {
		if actual := projectCall(t, handler, http.MethodGet, reopenedFiles+name+"/download", nil, 200).Body.String(); actual != content {
			t.Fatalf("source changed in the ZIP round trip for %s", name)
		}
	}
	for _, view := range config.Views {
		svg := call(http.MethodGet, modelURL+"/views/"+view.ID, nil, 200)
		if saved := call(http.MethodGet, reopenedFiles+active+"/views/"+view.ID, nil, 200); !bytes.Equal(saved, svg) {
			t.Fatalf("reopened SVG differs for %s", view.ID)
		}
		out := filepath.Join(t.TempDir(), view.ID+".svg")
		var messages bytes.Buffer
		args := []string{"render", "-project-dir", filepath.Join(s.projectRoot(), info.ID), "-in", active, "-view", view.ID, "-out", out}
		if status := cli.Run(args, &messages, &messages); status != 0 {
			t.Fatalf("project render %s: %s", view.ID, messages.String())
		}
		if offline, err := os.ReadFile(out); err != nil || !bytes.Equal(svg, offline) {
			t.Fatalf("CLI and API export differ for %s: %v", view.ID, err)
		}
	}
}

func contextualViewFixture() views.Config {
	node := func(element, parent string, x, y, width, height float64) views.Node {
		return views.Node{Element: element, Parent: parent, X: x, Y: y, Width: width, Height: height}
	}
	edge := func(element, from, to string, points ...[2]float64) views.Edge {
		return views.Edge{Element: element, From: from, To: to, Points: points, Label: points[0]}
	}
	makeView := func(name string, nodes []views.Node, edges ...views.Edge) views.View {
		return views.View{ID: name, Title: name, Owner: ".", Subject: "ContextUse", Presentation: true, Width: 1200, Height: 730, Nodes: nodes, Edges: edges}
	}
	const a, b, template = "occurrence:A#", "occurrence:B#", "occurrence:TPL#"
	first := edge(a+"wire", a+"system", a+"disk", [2]float64{250, 150}, [2]float64{300, 150})
	second := edge(b+"wire", b+"system", b+"disk", [2]float64{250, 480}, [2]float64{300, 480})
	copyDisk := edge("COPY", a+"disk", template+"disk", [2]float64{480, 170}, [2]float64{710, 170})
	install := edge("INSTALL", a+"system/agent", template+"image/software",
		[2]float64{225, 228}, [2]float64{260, 228}, [2]float64{260, 283}, [2]float64{885, 283}, [2]float64{885, 228}, [2]float64{940, 228})
	detailed := makeView("detailed", []views.Node{
		node("A", "", 25, 30, 485, 300), node(a+"system", "A", 52, 98, 198, 180), node(a+"system/agent", a+"system", 70, 170, 155, 94),
		node(a+"disk", "A", 300, 122, 180, 118), node("B", "", 25, 360, 485, 300), node(b+"system", "B", 52, 428, 198, 180),
		node(b+"disk", "B", 300, 452, 180, 118), node("TPL", "", 670, 30, 486, 300), node(template+"disk", "TPL", 710, 122, 158, 118),
		node(template+"image", "TPL", 912, 98, 213, 180), node(template+"image/software", template+"image", 940, 170, 170, 94),
	}, first, second, copyDisk, install)
	nested := makeView("nested", []views.Node{node("LEAF", "", 40, 90, 200, 125), node("RECEIVER", "", 430, 90, 200, 125)},
		edge("WIRE", "LEAF", "RECEIVER", [2]float64{240, 145}, [2]float64{430, 145}))
	overview := makeView("overview", []views.Node{
		node("A", "", 40, 40, 200, 125), node("TPL", "", 430, 40, 200, 125),
		node("SHELL", "", 40, 295, 200, 125), node("RECEIVER", "", 430, 295, 200, 125),
	}, edge("COPY", "A", "TPL", [2]float64{240, 85}, [2]float64{430, 85}),
		edge("INSTALL", "A", "TPL", [2]float64{240, 135}, [2]float64{430, 135}),
		edge("WIRE", "SHELL", "RECEIVER", [2]float64{240, 345}, [2]float64{430, 345}))
	return views.Config{Version: 2, Views: []views.View{detailed, nested, overview}}
}
