package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/cli"
	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

func TestProjectProjectionPreservesNativeMeaningAcrossViews(t *testing.T) {
	const file = "Projection.sysml"
	const source = `package ProjectionReview {
    part def Configuration {
        attribute count : ScalarValues::Integer;
        attribute series : ScalarValues::Integer[count] ordered nonunique;
        assert constraint <'POSITIVE'> { count >= 1 }
        doc /* Configuration documentation */
    }
    part def Producer {
        ref part configuration : Configuration;
        doc /* Producer documentation */
    }
    part def Consumer {
        ref part configuration : Configuration;
        doc /* Consumer documentation */
    }
    part def System {
        part producer : Producer;
        part consumer : Consumer;
        bind producer.configuration = consumer.configuration;
        dependency 'Configuration dependency' from consumer to producer;
    }
}
`
	s := New(t.TempDir())
	project, err := projects.Create(s.projectRoot(), projects.Manifest{Name: "Projection review"}, map[string][]byte{file: []byte(source)})
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/projects/" + project.ID
	modelURL := base + "/files/" + file
	h := s.Handler()
	request := func(method, path, revision string, body []byte, want int) []byte {
		t.Helper()
		r := httptest.NewRequest(method, path, bytes.NewReader(body))
		r.Header.Set("If-Match", revision)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, want, w.Body)
		}
		return w.Body.Bytes()
	}
	var response FileResponse
	if err := json.Unmarshal(request(http.MethodGet, modelURL, "", nil, 200), &response); err != nil {
		t.Fatal(err)
	}
	if response.Content != source || len(response.Diagnostics) != 0 || len(response.Model.Unsupported) != 0 {
		t.Fatalf("projection changed the source or lost syntax: %v, %v", response.Diagnostics, response.Model.Unsupported)
	}
	byName := map[string]*sysml.Element{}
	var binding, assertion *sysml.Element
	for _, element := range response.Model.Elements {
		byName[element.QName] = element
		if element.Kind == "binding" {
			binding = element
		}
		if element.ConstraintRole == "assert" {
			assertion = element
		}
	}
	if binding == nil || binding.Source != "producer.configuration" || binding.Target != "consumer.configuration" ||
		binding.SourceID != "ProjectionReview::Producer::configuration" || binding.TargetID != "ProjectionReview::Consumer::configuration" {
		t.Fatalf("incorrect projected binding: %+v", binding)
	}
	if assertion == nil || assertion.ShortName != "POSITIVE" || assertion.Expression != "count >= 1" {
		t.Fatalf("incorrect projected assertion: %+v", assertion)
	}
	series := byName["ProjectionReview::Configuration::series"]
	if series == nil || series.Multiplicity != "count" || !series.Ordered || !series.Nonunique {
		t.Fatalf("incorrect projected multiplicity: %+v", series)
	}
	const fill = "#d4e9f7"
	request(http.MethodPut, base+"/palette", "default", []byte(`{"version":1,"colours":{"part":"#d4e9f7"}}`), 200)
	var automatic map[string]views.SceneNode
	if err := json.Unmarshal(request(http.MethodGet, modelURL+"/diagram/nodes", response.Revision, nil, 200), &automatic); err != nil {
		t.Fatal(err)
	}
	if _, ok := automatic[binding.ID]; ok {
		t.Fatal("binding was drawn as a declaration")
	}
	assertGlyph := func(node views.SceneNode, expected ...string) {
		t.Helper()
		for _, part := range expected {
			if !strings.Contains(node.SVG, part) {
				t.Fatalf("glyph %s does not contain %q", node.ElementID, part)
			}
		}
	}
	assertGlyph(automatic["ProjectionReview::Configuration"], "[count]", "ordered nonunique", "Configuration documentation")
	assertGlyph(automatic["ProjectionReview::Producer"], "Producer documentation")
	assertGlyph(automatic["ProjectionReview::Consumer"], "Consumer documentation")
	const left, right = "ProjectionReview::System::producer", "ProjectionReview::System::consumer"
	const dependency = "ProjectionReview::System::Configuration dependency"
	view := views.View{ID: "overview", Title: "Projection review", Owner: ".", Subject: "ProjectionReview", Presentation: true, Width: 900, Height: 480,
		Nodes: []views.Node{
			{Element: left, X: 30, Y: 40, Width: 180, Height: 110},
			{Element: right, X: 380, Y: 40, Width: 180, Height: 110},
			{Element: "ProjectionReview::Configuration", X: 30, Y: 200, Width: 440, Height: 200},
			{Element: "ProjectionReview::Producer", X: 500, Y: 200, Width: 205, Height: 95},
			{Element: "ProjectionReview::Consumer", X: 500, Y: 305, Width: 205, Height: 95},
		}, Edges: []views.Edge{
			{Element: binding.QName, From: left, To: right, Points: [][2]float64{{210, 80}, {380, 80}}, Label: [2]float64{290, 70}},
			{Element: dependency, From: right, To: left, Points: [][2]float64{{380, 114}, {210, 114}}, Label: [2]float64{290, 106}},
		}}
	encode := func(v views.View) []byte {
		t.Helper()
		data, err := json.Marshal(views.Config{Version: 2, Views: []views.View{v}})
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	previewURL := modelURL + "/views/preview?format=scene&view=overview"
	var scene views.Scene
	if err := json.Unmarshal(request(http.MethodPost, previewURL, response.Revision, encode(view), 200), &scene); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{`data-kind="binding"`, `data-kind="dependency"`, "«bind»", "[count] ordered nonunique", fill} {
		if !strings.Contains(scene.SVG, expected) {
			t.Fatalf("preview omitted %q", expected)
		}
	}
	if len(scene.Nodes) != 5 || len(scene.Edges) != 2 || scene.Nodes[0].X != 30 || scene.Edges[1].From != right {
		t.Fatalf("unexpected view geometry or relationship direction: %d nodes, %d edges", len(scene.Nodes), len(scene.Edges))
	}
	bad := view
	bad.Edges = append([]views.Edge(nil), view.Edges...)
	bad.Edges[1].To = right
	if got := request(http.MethodPost, previewURL, response.Revision, encode(bad), 422); !bytes.Contains(got, []byte("endpoints differ")) {
		t.Fatalf("preview did not reject the changed dependency endpoint: %s", got)
	}
	request(http.MethodPut, modelURL+"/views", response.Revision, encode(view), 200)
	svg := request(http.MethodGet, modelURL+"/views/overview", "", nil, 200)
	if string(svg) != scene.SVG {
		t.Fatal("saved preview and export differ")
	}
	dest := filepath.Join(t.TempDir(), "overview.svg")
	var log bytes.Buffer
	args := []string{"render", "-project-dir", filepath.Join(s.projectRoot(), project.ID), "-in", file, "-view", "overview", "-out", dest}
	if cli.Run(args, &log, &log) != 0 {
		t.Fatalf("offline export failed: %s", log.String())
	}
	if offline, err := os.ReadFile(dest); err != nil || !bytes.Equal(offline, svg) {
		t.Fatalf("offline export differs from the saved SVG: %v", err)
	}
	archive := request(http.MethodGet, base+"/export", "", nil, 200)
	exported, err := projects.Unpack(archive, ".")
	if err != nil || string(exported[file]) != source || !bytes.Contains(exported[views.PaletteName], []byte(fill)) {
		t.Fatalf("project export changed source or palette: %v", err)
	}
}
