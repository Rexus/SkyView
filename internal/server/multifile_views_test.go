package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/cli"
	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/views"
)

func TestMultiFilePlacementViewRoundTrip(t *testing.T) {
	const active = "model/Placement.sysml"
	files, err := standards.Collect("../sysml/testdata/saved-view-placement")
	if err != nil {
		t.Fatal(err)
	}
	s := New(t.TempDir())
	rawFiles := make(map[string][]byte, len(files))
	for name, content := range files {
		rawFiles[name] = []byte(content)
	}
	info, err := projects.Create(s.projectRoot(), projects.Manifest{Name: "Placement fixture"}, rawFiles)
	if err != nil {
		t.Fatal(err)
	}
	base := "/api/projects/" + info.ID
	modelURL := base + "/files/" + url.PathEscape(active)
	handler := s.Handler()
	call := func(method, path string, body []byte, code int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, path, bytes.NewReader(body))
		r.Header.Set("If-Match", revisionOf(files[active]))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, code, w.Body)
		}
		return w
	}
	member := func(usage string) viewMember {
		t.Helper()
		endpoint := modelURL + "/view-members?parent=" + url.QueryEscape("Placement::"+usage)
		var members []viewMember
		if err := json.Unmarshal(call(http.MethodGet, endpoint, nil, 200).Body.Bytes(), &members); err != nil || len(members) != 1 {
			t.Fatalf("effective members of %s: %v, %v", usage, members, err)
		}
		return members[0]
	}
	first, second := member("clusterA"), member("clusterB")
	if first.ID == second.ID || first.DeclarationID != second.DeclarationID || first.File != "model/types/Equipment.sysml" {
		t.Fatalf("incorrect occurrence identity or provenance: %+v %+v", first, second)
	}
	const target = "file:model%2Ftypes%2FInventory.sysml#Inventory::rack"
	selected := views.View{ID: "placement", Title: "Placement", Owner: ".", Subject: "Placement", Presentation: true, Width: 760, Height: 400,
		Nodes: []views.Node{
			{Element: first.Key, X: 30, Y: 45, Width: 180, Height: 125},
			{Element: second.Key, X: 30, Y: 225, Width: 180, Height: 125},
			{Element: target, X: 520, Y: 110, Width: 180, Height: 125},
		}, Edges: []views.Edge{
			{Element: "Placement::primary", From: first.Key, To: target, Points: [][2]float64{{210, 85}, {345, 85}, {345, 160}, {520, 160}}, Label: [2]float64{275, 73}},
			{Element: "Placement::secondary", From: second.Key, To: target, Points: [][2]float64{{210, 270}, {390, 270}, {390, 194}, {520, 194}}, Label: [2]float64{290, 255}},
			{Element: "Placement::redundant", From: first.Key, To: target, Points: [][2]float64{{210, 115}, {320, 115}, {320, 145}, {520, 145}}, Label: [2]float64{260, 104}},
		}}
	config := func(v views.View) []byte {
		t.Helper()
		raw, err := json.Marshal(views.Config{Version: 2, Views: []views.View{v}})
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	preview := modelURL + "/views/preview?view=placement"
	svg := call(http.MethodPost, preview, config(selected), 200).Body.Bytes()
	drawn := bytes.Count(svg, []byte(`data-kind="allocation" data-from=`))
	labels := bytes.Count(svg, []byte("«allocate»"))
	ports := bytes.Count(svg, []byte("telemetry : Telemetry"))
	if drawn != 3 || labels != 3 || ports != 2 {
		t.Fatalf("want three allocation edges and two inherited port glyphs, got %d edges, %d labels and %d ports", drawn, labels, ports)
	}
	call(http.MethodPut, modelURL+"/views", config(selected), 200)
	if saved := call(http.MethodGet, modelURL+"/views/placement", nil, 200).Body.Bytes(); !bytes.Equal(saved, svg) {
		t.Fatal("preview and saved SVG differ")
	}
	out := filepath.Join(t.TempDir(), "placement.svg")
	var messages bytes.Buffer
	args := []string{"render", "-project-dir", filepath.Join(s.projectRoot(), info.ID), "-in", active, "-view", "placement", "-out", out}
	if status := cli.Run(args, &messages, &messages); status != 0 {
		t.Fatalf("project render failed: %s", messages.String())
	}
	if offline, err := os.ReadFile(out); err != nil || !bytes.Equal(svg, offline) {
		t.Fatalf("CLI and API export differ: %v", err)
	}
	if status := cli.Run(append(args, "-check"), &messages, &messages); status != 0 {
		t.Fatalf("deterministic render check failed: %s", messages.String())
	}
	sibling := filepath.Join(s.projectRoot(), info.ID, "model", "types", "Equipment.sysml")
	messages.Reset()
	overwrite := append([]string(nil), args...)
	overwrite[len(overwrite)-1] = sibling
	if status := cli.Run(overwrite, &messages, &messages); status == 0 ||
		!strings.Contains(messages.String(), "output must not replace its inputs") {
		t.Fatalf("render could replace a sibling input: %s", messages.String())
	}
	bad := selected
	bad.Edges = append([]views.Edge(nil), selected.Edges...)
	bad.Edges[0].From = second.Key
	if !strings.Contains(call(http.MethodPost, preview, config(bad), 422).Body.String(), "endpoints differ") {
		t.Fatal("accepted allocation from wrong contextual occurrence")
	}
	omitted := selected
	omitted.Edges, omitted.OmittedEdges = selected.Edges[1:], selected.Edges[:1]
	call(http.MethodPut, modelURL+"/views", config(omitted), 200)
	archive := projectCall(t, handler, "GET", base+"/export", nil, 200).Body.Bytes()
	reopened := projectUpload(t, handler, archive, "Reopened placement fixture", 201)
	reopenedBase := "/api/projects/" + reopened.ID + "/files/"
	for name, content := range files {
		if actual := projectCall(t, handler, "GET", reopenedBase+url.PathEscape(name)+"/download", nil, 200).Body.String(); actual != content {
			t.Fatalf("source changed in the ZIP round trip for %s", name)
		}
	}
	reopenedModel := reopenedBase + url.PathEscape(active)
	if stored := projectCall(t, handler, "GET", reopenedModel+"/views", nil, 200).Body.Bytes(); !bytes.Equal(stored, config(omitted)) {
		t.Fatal("reopening lost the omitted relationship or its original geometry")
	}
	after := projectCall(t, handler, "GET", reopenedModel+"/views/placement", nil, 200).Body.Bytes()
	if bytes.Contains(after, []byte(`data-relation="Placement::primary"`)) || bytes.Count(after, []byte(`data-kind="allocation" data-from=`)) != 2 {
		t.Fatal("omitted allocation reappeared after reopening")
	}
}
