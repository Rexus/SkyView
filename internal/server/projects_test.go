package server

import (
	"bytes"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/examples"
	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/views"
)

func projectCall(t *testing.T, h http.Handler, method, path string, body any, status int) *httptest.ResponseRecorder {
	t.Helper()
	var input io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		input = bytes.NewReader(data)
	}
	r := httptest.NewRequest(method, path, input)
	if r.Host == "localhost" {
		r.RemoteAddr = "127.0.0.1:1234"
	}
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("%s %s: %d, want %d: %s", method, path, w.Code, status, w.Body)
	}
	return w
}
func projectUpload(t *testing.T, h http.Handler, data []byte, name string, status int) projects.Info {
	t.Helper()
	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	file, err := form.CreateFormFile("file", "project.zip")
	if err != nil {
		t.Fatal(err)
	}
	file.Write(data)
	form.WriteField("name", name)
	form.WriteField("directory", ".")
	form.Close()
	r := httptest.NewRequest("POST", "/api/projects/upload", &body)
	r.Header.Set("Content-Type", form.FormDataContentType())
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("upload: %d, want %d: %s", w.Code, status, w.Body)
	}
	var info projects.Info
	if status == 201 {
		if err := json.Unmarshal(w.Body.Bytes(), &info); err != nil {
			t.Fatal(err)
		}
	}
	return info
}

func TestExistingProjectMetadataStaysAtItsOriginalPath(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	project := filepath.Join(s.projectRoot(), "legacy")
	if err := os.MkdirAll(project, 0o755); err != nil {
		t.Fatal(err)
	}
	const model = "models/Plant.sysml"
	const source = "package Plant { part cart; }\n"
	for name, content := range map[string]string{
		projects.LegacyManifestName: `{"version":1,"name":"Old Plant","origin":{"kind":"new"}}`,
		views.LegacyPaletteName:     `{"version":1,"colours":{}}`,
		legacyViewFileName(model):   `{"version":2,"views":[]}`,
		model:                       source,
	} {
		if err := projects.WriteFile(project, name, []byte(content), 0o644, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	api := s.Handler()
	const base = "/api/projects/legacy"
	projectCall(t, api, "PATCH", base, map[string]string{"name": "Renamed Plant"}, 200)
	palette := projectCall(t, api, "GET", base+"/palette", nil, 200)
	var current struct{ Revision string }
	if err := json.Unmarshal(palette.Body.Bytes(), &current); err != nil {
		t.Fatal(err)
	}
	put := func(path, body, revision, viewsRevision string, status int) {
		t.Helper()
		r := httptest.NewRequest("PUT", path, strings.NewReader(body))
		r.Header.Set("If-Match", revision)
		if viewsRevision == "*" {
			r.Header.Set("If-None-Match", viewsRevision)
		} else if viewsRevision != "" {
			r.Header.Set("If-View-Match", viewsRevision)
		}
		w := httptest.NewRecorder()
		api.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s: %d, want %d: %s", path, w.Code, status, w.Body)
		}
	}
	put(base+"/palette", `{"version":1,"colours":{"part":"#d4e9f7"}}`, current.Revision, "", 200)
	viewPath := base + "/files/" + url.PathEscape(model) + "/views"
	etag := projectCall(t, api, "GET", viewPath, nil, 200).Header().Get("ETag")
	const updatedViews = `{"version":2,"views":[{"id":"overall","title":"Overall","owner":".","subject":"Plant","width":400,"height":250,"presentation":true,"nodes":[{"element":"Plant::cart","x":40,"y":50,"width":200,"height":110}],"edges":[]}]}`
	put(viewPath, updatedViews, revisionOf(source), "*", 409)
	put(viewPath, updatedViews, revisionOf(source), etag, 200)
	for name, expected := range map[string]string{
		projects.LegacyManifestName: "Renamed Plant",
		views.LegacyPaletteName:     "#d4e9f7",
		legacyViewFileName(model):   updatedViews,
	} {
		content, err := projects.ReadFile(project, name, 16<<10)
		if err != nil || !bytes.Contains(content, []byte(expected)) {
			t.Errorf("update failed at the original path %s: %v", name, err)
		}
	}
	for _, name := range []string{projects.ManifestName, views.PaletteName, sharedViewFileName(model)} {
		if _, err := projects.Stat(project, name); !os.IsNotExist(err) {
			t.Errorf("unexpected replacement at %s: %v", name, err)
		}
	}
}

func TestPracticeProjectCheckpoints(t *testing.T) {
	h := New(t.TempDir()).Handler()
	for _, invalid := range []map[string]any{
		{"practice": "unknown"},
		{"practice": "../architecture"},
		{"practice": "requirements", "example": "starter"},
		{"practice": "architecture", "template": "blank"},
		{"practice": "detailed-design", "repositoryTemplate": true},
		{"practice": "architecture", "rootPackage": "Other"},
	} {
		invalid["name"] = "Practice"
		projectCall(t, h, "POST", "/api/projects", invalid, 400)
	}
	for _, fixture := range []struct {
		id      string
		present []string
		absent  []string
	}{
		{"requirements", []string{"part roomVentilation : RoomVentilation;", "part fan;"},
			[]string{"requirement def", "use case requestFreshAir"}},
		{"context", []string{"A room ventilation system supplies fresh air", "part def RoomVentilation", "part fan;",
			"part roomVentilation : RoomVentilation;", "part def Occupant;", "requirement def MinimumAirflow", "requirement def MaximumSoundLevel"},
			[]string{"use case ", "subject installation", "actor occupant"}},
		{"architecture", []string{"requirement def MinimumAirflow", "requirement def MaximumSoundLevel",
			"subject installation : RoomVentilation = roomVentilation;", "actor occupant : Occupant;"},
			[]string{"part controller", "requirement airflowTarget", "satisfy airflowTarget"}},
		{"detailed-design", []string{"part controller;", "requirement airflowTarget : MinimumAirflow;",
			"satisfy airflowTarget by roomVentilation;", "port def ControlCommandPort", "inout item command : FanCommand;"},
			[]string{"port commandIn", "port commandOut", "connection fanCommand"}},
		{"verification", []string{"use case requestFreshAir", "port commandIn : ControlCommandPort;", "port commandOut : ControlCommandPort;",
			"connection fanCommand connect controller.commandOut to fan.commandIn;", "requirement airflowTarget : MinimumAirflow;",
			"satisfy airflowTarget by roomVentilation;"}, []string{"verification case ", "objective", "verify airflowTarget"}},
	} {
		t.Run(fixture.id, func(t *testing.T) {
			testPracticeProjectCheckpoint(t, h, fixture.id, fixture.present, fixture.absent)
		})
	}
}

func testPracticeProjectCheckpoint(t *testing.T, h http.Handler, checkpoint string, present, absent []string) {
	t.Helper()
	newPractice := func() projects.Info {
		t.Helper()
		w := projectCall(t, h, "POST", "/api/projects", map[string]string{
			"name": "Ventilation practice", "practice": checkpoint,
		}, 201)
		var project projects.Info
		if err := json.Unmarshal(w.Body.Bytes(), &project); err != nil {
			t.Fatal(err)
		}
		return project
	}
	first, second := newPractice(), newPractice()
	if first.ID == second.ID || first.Origin.Kind != "new" || second.Origin.Kind != "new" {
		t.Fatalf("expected independent managed practice projects, got %+v and %+v", first, second)
	}
	firstFiles := "/api/projects/" + first.ID + "/files"
	var listing struct{ Files []FileInfo }
	if err := json.Unmarshal(projectCall(t, h, "GET", firstFiles, nil, 200).Body.Bytes(), &listing); err != nil {
		t.Fatal(err)
	}
	if len(listing.Files) != 1 || listing.Files[0].Name != "System.sysml" {
		t.Fatalf("practice should contain only System.sysml, got %+v", listing.Files)
	}
	firstPath, secondPath := firstFiles+"/System.sysml", "/api/projects/"+second.ID+"/files/System.sysml"
	initial := projectCall(t, h, "GET", firstPath+"/download", nil, 200).Body.String()
	if strings.Contains(initial, "\r") {
		t.Fatal("checkpoint should have consistent LF line endings")
	}
	for _, fragment := range present {
		if !strings.Contains(initial, fragment) {
			t.Errorf("checkpoint missing %q", fragment)
		}
	}
	for _, fragment := range absent {
		if strings.Contains(initial, fragment) {
			t.Errorf("checkpoint already contains learner task %q", fragment)
		}
	}
	projectCall(t, h, "PUT", firstPath, map[string]string{"content": "package Changed;"}, 200)
	if got := projectCall(t, h, "GET", secondPath+"/download", nil, 200).Body.String(); got != initial {
		t.Fatalf("editing the first practice project changed the second: %s", got)
	}
}

// PW-01/PW-02: exercise real routes, encoded nested paths, persistence and project isolation.
func TestProjectLifecycle(t *testing.T) {
	root := t.TempDir()
	s := New(root)
	h := s.Handler()
	const model = "models/Plant.sysml"
	const source = "// keep CRLF\r\npackage Plant { part cart; }\r\n"
	const changed = "package Plant { part cart; part controller; }"
	original := map[string][]byte{
		projects.LegacyManifestName:   []byte(`{"version":1,"name":"Plant","origin":{"kind":"upload"}}`),
		model:                         []byte(source),
		"models/Plant.views.json":     []byte(`{"version":1,"views":[]}`),
		views.LegacyPaletteName:       []byte(`{"version":1,"colours":{}}`),
		"assets/reference.views.json": []byte(`{"labels":[]}`),
		"assets/raw.bin":              {0, 128, 255},
		"assets/__pycache__/note.txt": []byte("Support file"),
		".github/checks.yml":          []byte("example: false"),
	}
	data, err := projects.Pack(original)
	if err != nil {
		t.Fatal(err)
	}
	a := projectUpload(t, h, data, "Plant A", 201)
	b := projectUpload(t, h, data, "Plant B", 201)
	baseA := "/api/projects/" + a.ID + "/files/" + url.PathEscape(model)
	baseB := "/api/projects/" + b.ID + "/files/" + url.PathEscape(model)
	list := projectCall(t, h, "GET", "/api/projects/"+a.ID+"/files", nil, 200)
	if !strings.Contains(list.Body.String(), model) {
		t.Fatal("nested model not listed")
	}
	projectA := "/api/projects/" + a.ID
	tree := projectCall(t, h, "GET", projectA+"/tree", nil, 200)
	if !bytes.Contains(tree.Body.Bytes(), []byte(`"name":"assets/raw.bin","kind":"file"`)) {
		t.Fatalf("project tree lost a supporting file: %s", tree.Body.Bytes())
	}
	for _, name := range []string{projects.ManifestName, views.LegacyPaletteName, "models/Plant.views.json"} {
		if !strings.Contains(tree.Body.String(), `{"name":"`+name+`","kind":"file","skyview":true}`) {
			t.Errorf("missing SkyView file marker for %s", name)
		}
	}
	if !strings.Contains(tree.Body.String(), `{"name":"assets/reference.views.json","kind":"file"}`) {
		t.Fatal("unrelated views.json file was classified as a SkyView file")
	}
	for _, path := range []string{"assets/__pycache__/note.txt", ".github/checks.yml"} {
		if !strings.Contains(tree.Body.String(), `{"name":"`+path+`","kind":"file"}`) {
			t.Errorf("missing regular file at %s", path)
		}
		projectCall(t, h, "GET", projectA+"/artifact?path="+url.QueryEscape(path), nil, 200)
	}
	projectCall(t, h, "GET", projectA+"/palette", nil, 200)
	artifact := projectA + "/artifact?path=" + url.QueryEscape("assets/raw.bin")
	projectCall(t, h, "GET", artifact, nil, 415)
	raw := projectCall(t, h, "GET", artifact+"&download=1", nil, 200)
	if !bytes.Equal(raw.Body.Bytes(), original["assets/raw.bin"]) || !strings.HasPrefix(raw.Header().Get("Content-Disposition"), "attachment;") {
		t.Fatal("supporting file download changed bytes or omitted the attachment header")
	}
	projectCall(t, h, "PUT", baseA, map[string]string{"content": changed}, 200)
	layout := map[string]any{"nodes": map[string]any{"cart": map[string]int{"x": 12, "y": 34}}}
	projectCall(t, h, "PUT", baseA+"/layout", layout, 200)
	history := projectCall(t, h, "GET", baseA+"/history", nil, 200)
	if !strings.Contains(history.Body.String(), ".sysml") {
		t.Fatal("history not saved")
	}
	got := projectCall(t, h, "GET", baseB+"/download", nil, 200).Body.String()
	if got != source {
		t.Fatal("editing A changed B")
	}
	if projectCall(t, h, "GET", baseB+"/layout", nil, 200).Body.String() != "{}" {
		t.Fatal("layout leaked")
	}
	projectCall(t, h, "GET", baseA+"/views", nil, 200)
	exported := projectCall(t, h, "GET", "/api/projects/"+a.ID+"/export", nil, 200).Body.Bytes()
	c := projectUpload(t, h, exported, "", 201)
	baseC := "/api/projects/" + c.ID + "/files/" + url.PathEscape(model)
	if projectCall(t, h, "GET", baseC+"/download", nil, 200).Body.String() != changed {
		t.Fatal("export lost edits")
	}
	files, err := projects.Unpack(exported, ".")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(files["assets/raw.bin"], original["assets/raw.bin"]) || !bytes.Equal(files["models/Plant.views.json"], original["models/Plant.views.json"]) {
		t.Fatal("export changed assets/views")
	}
	if files[projects.LegacyManifestName] != nil || files[projects.ManifestName] == nil ||
		!bytes.Equal(files[views.LegacyPaletteName], original[views.LegacyPaletteName]) ||
		!bytes.Equal(files[".github/checks.yml"], original[".github/checks.yml"]) {
		t.Fatal("export failed to retain hidden and legacy project contents")
	}
	if len(files[".skyview/layouts/models/Plant.layout.json"]) == 0 {
		t.Fatal("layout missing from export")
	}
	for path := range files {
		if strings.Contains(path, ".skyview/history/") {
			t.Fatal("private revision history exported")
		}
	}
	projectCall(t, h, "POST", "/api/projects/"+a.ID+"/files", map[string]string{"name": "another/New.sysml"}, 201)
	projectCall(t, h, "POST", "/api/projects/"+a.ID+"/files", map[string]string{"name": "../escape.sysml"}, 400)
	projectCall(t, h, "GET", "/api/projects/"+a.ID+"/files/"+url.PathEscape("../"+b.ID+"/"+model), nil, 404)
	projectCall(t, h, "DELETE", baseA, nil, 200)
	if projectCall(t, h, "GET", baseB+"/download", nil, 200).Body.String() != source {
		t.Fatal("deleting A changed B")
	}
	// A restart retains all projects, and the old file API remains available.
	h = New(root).Handler()
	projectCall(t, h, "GET", baseC+"/download", nil, 200)
	projectCall(t, h, "GET", "/api/files/example-model.sysml/download", nil, 200)
	projectUpload(t, h, []byte("broken zip"), "broken", 400)
	entries, err := projects.List(filepath.Join(root, "projects"))
	if err != nil || len(entries) != 3 {
		t.Fatalf("unexpected published projects: %v %v", entries, err)
	}
}
func TestGitSnapshotAdvisorySurvivesCatalogReload(t *testing.T) {
	root := t.TempDir()
	app := New(root)
	warning := projects.GitIgnoreWarning{
		Kind: "saved-views", Path: "models/.Plant.views.json", RuleFile: ".gitignore", Count: 1,
	}
	response := httptest.NewRecorder()
	app.publishProject(response, projects.Manifest{
		Name: "Git snapshot", Origin: projects.Origin{Kind: "git"}, GitIgnoreWarnings: []projects.GitIgnoreWarning{warning},
	}, map[string][]byte{"Plant.sysml": []byte("package Plant;")})
	var created projects.Info
	if response.Code != 201 || json.Unmarshal(response.Body.Bytes(), &created) != nil ||
		len(created.GitIgnoreWarnings) != 1 || created.GitIgnoreWarnings[0] != warning {
		t.Fatalf("expected the new snapshot advisory: %s", response.Body)
	}
	api := New(root).Handler()
	var catalog struct {
		Projects []projects.Info `json:"projects"`
	}
	listed := projectCall(t, api, "GET", "/api/projects", nil, 200)
	if err := json.Unmarshal(listed.Body.Bytes(), &catalog); err != nil {
		t.Fatal(err)
	}
	for _, entry := range catalog.Projects {
		if entry.ID == created.ID && len(entry.GitIgnoreWarnings) == 1 && entry.GitIgnoreWarnings[0] == warning {
			exported := projectCall(t, api, "GET", "/api/projects/"+created.ID+"/export", nil, 200)
			files, err := projects.Unpack(exported.Body.Bytes(), ".")
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Contains(files[projects.ManifestName], []byte(`"gitIgnoreWarnings"`)) {
				t.Fatal("portable manifest contains a Git Snapshot advisory")
			}
			copy := projectUpload(t, api, exported.Body.Bytes(), "ZIP copy", 201)
			if len(copy.GitIgnoreWarnings) != 0 {
				t.Fatalf("ZIP copy inherited a Git Snapshot advisory: %+v", copy.GitIgnoreWarnings)
			}
			return
		}
	}
	t.Fatal("snapshot advisory was not in the refreshed project catalog")
}

func TestBundledExamplesAreIndependent(t *testing.T) {
	s := New(t.TempDir())
	h := s.Handler()
	for _, example := range examples.List() {
		w := projectCall(t, h, "POST", "/api/projects", map[string]string{"name": example.Name, "example": example.ID}, 201)
		var info projects.Info
		json.Unmarshal(w.Body.Bytes(), &info)
		child, _, err := s.project(info.ID)
		if err != nil {
			t.Fatal(err)
		}
		before, err := examples.Files(example.ID)
		if err != nil {
			t.Fatal(err)
		}
		for name, content := range before {
			if projects.ModelPath(name) {
				if got, err := child.readFile(name); err != nil || got != string(content) {
					t.Fatal("example copy changed")
				}
				if err := child.writeFile(name, "package Edited;"); err != nil {
					t.Fatal(err)
				}
				after, _ := examples.Files(example.ID)
				if !bytes.Equal(after[name], content) {
					t.Fatal("template mutated")
				}
			}
		}
	}
}

func TestBundledWorkspaceTreeAndCopy(t *testing.T) {
	root := t.TempDir()
	t.Setenv("SKYVIEW_SYSML_HOME", filepath.Join(root, "uninstalled-toolchain"))
	api := New(root).Handler()
	const bundled = "/api/projects/example-inverted-pendulum"
	const system = "models/InvertedPendulum.sysml"
	const control = "models/control/PendulumControl.sysml"
	const script = "simulation/dynamics.py"
	identity := projectCall(t, api, "GET", bundled+"/standards", nil, 200).Body.String()
	if !strings.Contains(identity, `"state":"unavailable"`) || !strings.Contains(identity, "skyview standards-setup") {
		t.Fatalf("missing a first-run recovery action: %s", identity)
	}
	modelURL := bundled + "/files/" + url.PathEscape(system)
	var listing struct {
		DefaultView *projects.DefaultView `json:"defaultView"`
	}
	response := projectCall(t, api, "GET", bundled+"/files", nil, 200)
	if err := json.Unmarshal(response.Body.Bytes(), &listing); err != nil ||
		listing.DefaultView == nil || *listing.DefaultView != (projects.DefaultView{File: system, ID: "system-overall"}) {
		t.Fatalf("expected the bundled system overview as the default: %s", response.Body.Bytes())
	}
	tree := projectCall(t, api, "GET", bundled+"/tree", nil, 200).Body.Bytes()
	for _, path := range []string{system, control, script, "models/control", "simulation"} {
		if !bytes.Contains(tree, []byte(`"name":"`+path+`"`)) {
			t.Errorf("tree missing %s: %s", path, tree)
		}
	}
	artifact := projectCall(t, api, "GET", bundled+"/artifact?path="+url.QueryEscape(script), nil, 200)
	if !bytes.Contains(artifact.Body.Bytes(), []byte("class CartPole")) {
		t.Fatal("simulation code did not open")
	}
	projectCall(t, api, "GET", bundled+"/artifact?path=../skyview.project.json", nil, 404)
	projectCall(t, api, "GET", bundled+"/artifact?path=.skyview/workspaces.json", nil, 404)
	projectCall(t, api, "GET", modelURL+"/views/"+listing.DefaultView.ID, nil, 200)
	controlURL := bundled + "/files/" + url.PathEscape(control)
	drawing := projectCall(t, api, "GET", controlURL+"/views/control-loop", nil, 200)
	if bytes.Count(drawing.Body.Bytes(), []byte(`data-kind="connection"`)) != 7 {
		t.Fatal("control diagram lost a native connection")
	}
	t.Run("vertical control connections clear cards without detours", func(t *testing.T) {
		var file FileResponse
		source := projectCall(t, api, "GET", controlURL, nil, 200)
		if err := json.Unmarshal(source.Body.Bytes(), &file); err != nil {
			t.Fatal(err)
		}
		config := projectCall(t, api, "GET", controlURL+"/views", nil, 200)
		preview := func(data []byte) views.Scene {
			request := httptest.NewRequest("POST", controlURL+"/views/preview?format=scene&view=control-loop", bytes.NewReader(data))
			request.Header.Set("If-Match", file.Revision)
			response := httptest.NewRecorder()
			api.ServeHTTP(response, request)
			if response.Code != 200 {
				t.Fatalf("scene preview failed: %s", response.Body)
			}
			var scene views.Scene
			if err := json.Unmarshal(response.Body.Bytes(), &scene); err != nil {
				t.Fatal(err)
			}
			return scene
		}
		scene := preview(config.Body.Bytes())
		if len(scene.Edges) != 7 {
			t.Fatalf("expected all seven control connections, got %d", len(scene.Edges))
		}
		for _, edge := range scene.Edges {
			if edge.Unrouted || len(edge.Points) < 2 {
				t.Errorf("control connection %s is no longer drawable", edge.Key)
			}
		}
		nodes := map[string]views.SceneNode{}
		for _, node := range scene.Nodes {
			nodes[node.Key] = node
		}
		for _, route := range []struct {
			relation string
			ports    [2]string
			right    bool
		}{
			{"externalForce", [2]string{"force", "disturbance"}, true},
			{"trueState", [2]string{"motion", "motion"}, true},
			{"feedback", [2]string{"estimate", "estimate"}, false},
		} {
			relation := route.relation
			found := false
			for _, edge := range scene.Edges {
				if edge.Key != "PendulumControl::ControlLoop::"+relation {
					continue
				}
				found = true
				path := edge.Points
				from, to := nodes[edge.From], nodes[edge.To]
				if len(path) != 4 || path[0][1] != path[1][1] || path[1][0] != path[2][0] ||
					path[2][1] != path[3][1] || (path[2][1]-path[1][1])*(to.Y-from.Y) <= 0 {
					t.Fatalf("%s needs just two bends and one vertical leg: %v", relation, path)
				}
				for i, node := range []views.SceneNode{from, to} {
					anchor := path[3*i]
					portX, side := node.X, -1.0
					if route.right {
						portX, side = node.X+node.Width, 1
					}
					atPort := false
					for _, port := range node.Ports {
						atPort = atPort || port.Name == route.ports[i] && anchor == [2]float64{portX, node.Y + port.Y}
					}
					if !atPort || side*(path[1][0]-portX) < 12 {
						t.Errorf("%s misses %s or its 12-pixel clearance: %v", relation, route.ports[i], path)
					}
				}
			}
			if !found {
				t.Errorf("missing connection %s", relation)
			}
		}

		// Reopen the same view with extra jogs in its saved automatic routes.
		// It should recover without changing the model, port sides, or view file.
		var legacy views.Config
		if err := json.Unmarshal(config.Body.Bytes(), &legacy); err != nil {
			t.Fatal(err)
		}
		repairs := map[string][][2]float64{}
		for i, edge := range legacy.Views[0].Edges {
			if !strings.HasSuffix(edge.Element, "::externalForce") && !strings.HasSuffix(edge.Element, "::trueState") {
				continue
			}
			a, b, c, d := edge.Points[0], edge.Points[1], edge.Points[2], edge.Points[3]
			mid := (b[1] + c[1]) / 2
			legacy.Views[0].Edges[i].Points = [][2]float64{
				a, b, {b[0], mid}, {b[0] + 20, mid}, {b[0] + 20, mid + 20}, {b[0], mid + 20}, c, d,
			}
			for _, original := range scene.Edges {
				if original.Key == edge.Element {
					repairs[edge.Element] = original.Points
				}
			}
		}
		data, err := json.Marshal(legacy)
		if err != nil {
			t.Fatal(err)
		}
		for _, edge := range preview(data).Edges {
			if original, ok := repairs[edge.Key]; ok {
				if edge.Unrouted || len(edge.Points) != 4 ||
					edge.Points[0] != original[0] || edge.Points[3] != original[3] {
					t.Errorf("%s should lose all extra bends and retain both ports: %v", edge.Key, edge.Points)
				}
			}
		}
	})
	projectCall(t, api, "DELETE", "/api/workspaces/examples", nil, 403)
	projectCall(t, api, "DELETE", bundled, nil, 403)
	projectCall(t, api, "PUT", modelURL, map[string]string{"content": "package Changed;"}, 403)
	projectCall(t, api, "PUT", modelURL+"/views", map[string]string{}, 403)
	projectCall(t, api, "PUT", bundled+"/palette", map[string]string{}, 403)
	projectCall(t, api, "POST", "/api/projects", map[string]string{"name": "Rejected", "workspaceId": "examples"}, 403)
	var received FileResponse
	before := projectCall(t, api, "GET", modelURL, nil, 200).Body.Bytes()
	if err := json.Unmarshal(before, &received); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, element := range received.Model.External {
		found = found || element.ID == "PendulumControl::ControlLoop" && element.File == control
	}
	if !found {
		t.Fatal("system has no link to the owning control file")
	}
	zip := projectCall(t, api, "GET", bundled+"/export", nil, 200).Body.Bytes()
	files, err := projects.Unpack(zip, ".")
	if err != nil || files[script] == nil || files[control] == nil {
		t.Fatalf("example export lost project files: %v", err)
	}
	destination := projectCall(t, api, "POST", "/api/workspaces", map[string]string{"name": "Lab"}, 201)
	var lab workspaceInfo
	if err := json.Unmarshal(destination.Body.Bytes(), &lab); err != nil {
		t.Fatal(err)
	}
	var copy projects.Info
	result := projectCall(t, api, "POST", "/api/projects", map[string]string{
		"name": "My pendulum", "example": "inverted-pendulum", "workspaceId": lab.ID,
	}, 201)
	if err := json.Unmarshal(result.Body.Bytes(), &copy); err != nil || copy.ReadOnly || copy.WorkspaceID != lab.ID {
		t.Fatalf("invalid example copy: %s %v", result.Body.Bytes(), err)
	}
	copyURL := "/api/projects/" + copy.ID + "/files/" + url.PathEscape(system)
	copyControlURL := "/api/projects/" + copy.ID + "/files/" + url.PathEscape(control)
	projectCall(t, api, "PATCH", copyControlURL+"/element", map[string]string{
		"id": "PendulumControl::ControlLoop", "name": "RenamedLoop",
	}, 422)
	projectCall(t, api, "GET", copyControlURL+"/views/control-loop", nil, 200)
	projectCall(t, api, "PUT", copyURL, map[string]string{"content": "package MyPendulum;"}, 200)
	api = New(root).Handler()
	projectCall(t, api, "GET", copyURL, nil, 200)
	if after := projectCall(t, api, "GET", modelURL, nil, 200).Body.Bytes(); !bytes.Equal(after, before) {
		t.Fatal("editing the copy changed the built-in example")
	}
	projectCall(t, api, "DELETE", "/api/projects/"+copy.ID, nil, 200)
}
func TestProjectArtifactReadConfinement(t *testing.T) {
	root, sibling := t.TempDir(), t.TempDir()
	notes := filepath.Join(root, "notes")
	if err := os.Mkdir(notes, 0755); err != nil {
		t.Fatal(err)
	}
	const contents = "Project design notes"
	if err := os.WriteFile(filepath.Join(notes, "design.txt"), []byte(contents), 0644); err != nil {
		t.Fatal(err)
	}
	s := New(t.TempDir())
	if err := s.ConfigureProject("cart", root); err != nil {
		t.Fatal(err)
	}
	api := s.Handler()
	artifact := func(name string) string { return "/api/projects/local-cart/artifact?path=" + url.QueryEscape(name) }
	preview := projectCall(t, api, "GET", artifact("notes/design.txt"), nil, 200)
	var document struct{ Content string }
	if err := json.Unmarshal(preview.Body.Bytes(), &document); err != nil || document.Content != contents {
		t.Fatalf("artifact preview = %q, %v", document.Content, err)
	}
	if download := projectCall(t, api, "GET", artifact("notes/design.txt")+"&download=1", nil, 200); download.Body.String() != contents {
		t.Fatalf("artifact download = %q", download.Body.Bytes())
	}
	projectCall(t, api, "GET", artifact("notes"), nil, 404)
	projectCall(t, api, "GET", artifact("missing.txt"), nil, 404)
	t.Run("rejects symlinks", func(t *testing.T) {
		if err := os.WriteFile(filepath.Join(sibling, "sibling.txt"), []byte("Sibling project"), 0644); err != nil {
			t.Fatal(err)
		}
		for _, link := range []struct{ file, target, request string }{
			{"alias.txt", filepath.Join(notes, "design.txt"), "alias.txt"},
			{"notes-alias", notes, "notes-alias/design.txt"},
			{"sibling-alias", sibling, "sibling-alias/sibling.txt"},
		} {
			if err := os.Symlink(link.target, filepath.Join(root, link.file)); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			projectCall(t, api, "GET", artifact(link.request), nil, 404)
			projectCall(t, api, "GET", artifact(link.request)+"&download=1", nil, 404)
		}
	})
}

func TestLocalFolderAndStateConfinement(t *testing.T) {
	local, outside := t.TempDir(), t.TempDir()
	s := New(t.TempDir())
	if err := os.WriteFile(filepath.Join(local, "P.sysml"), []byte("package P;"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.ConfigureProject("cart", local); err != nil {
		t.Fatal(err)
	}
	child, _, err := s.project("local-cart")
	if err != nil {
		t.Fatal(err)
	}
	projectCall(t, s.Handler(), "GET", "/api/projects/local-cart/files/P.sysml", nil, 200)
	if err := os.Symlink(outside, filepath.Join(local, ".skyview")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if err := child.writeLayout("P.sysml", []byte("{}")); err == nil {
		t.Fatal("layout escaped")
	}
	if _, err := child.readLayout("P.sysml"); err == nil {
		t.Fatal("layout read escaped")
	}
	if err := child.writeFile("P.sysml", "package Changed;"); err == nil {
		t.Fatal("history escaped")
	}
	if _, err := child.listHistory("P.sysml"); err == nil {
		t.Fatal("history list escaped")
	}
	if _, err := child.readRevision("P.sysml", "revision.sysml"); err == nil {
		t.Fatal("history read escaped")
	}
	if err := child.deleteFile("P.sysml"); err == nil {
		t.Fatal("delete accepted unconfined state")
	}
	entries, err := os.ReadDir(outside)
	if err != nil || len(entries) != 0 {
		t.Fatal("outside folder modified")
	}
	if err := os.Symlink(filepath.Join(outside, "P.sysml"), filepath.Join(local, "Q.sysml")); err != nil {
		t.Fatal(err)
	}
	if _, err := child.readFile("Q.sysml"); err == nil {
		t.Fatal("model link followed")
	}
}

func TestNestedHistoryIsolation(t *testing.T) {
	s := &Server{workspace: t.TempDir(), recursive: true}
	for _, name := range []string{"A.sysml", "A/B.sysml"} {
		if err := s.writeFile(name, "package Original;"); err != nil {
			t.Fatal(err)
		}
		if err := s.writeFile(name, "package Edited;"); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.deleteFile("A.sysml"); err != nil {
		t.Fatal(err)
	}
	history, err := s.listHistory("A/B.sysml")
	if err != nil || len(history) != 1 {
		t.Fatalf("deleting a parent-named model removed another model's history: %v %v", history, err)
	}
	source, err := s.readRevision("A/B.sysml", history[0].ID)
	if err != nil || source != "package Original;" {
		t.Fatal("nested history changed")
	}
}
