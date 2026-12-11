package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

func TestElementDeletionChecksSourceAndSavedViewReferences(t *testing.T) {
	root := t.TempDir()
	const file = "Plant.sysml"
	const source = `package Plant {
    part def Sensor;
    part def Shared;
    part sensor : Sensor;
    part unused { attribute setting; }
}`
	const sibling = "package Remote { part reader : Plant::Shared; }"
	write := func(name, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(file, source)
	write("Remote.sysml", sibling)
	const view = `{"version":2,"views":[{"id":"plant","title":"Plant layout","owner":".","subject":"Plant","presentation":true,"width":400,"height":250,"nodes":[{"element":"Plant::unused","x":20,"y":20,"width":180,"height":120}],"edges":[]}]}`
	write(sharedViewFileName(file), view)
	app := New(root)
	app.recursive = true
	handler := app.Handler()
	route := "/api/files/" + file + "/element"
	request := func(method, suffix, id, revision string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, route+suffix+"?id="+url.QueryEscape(id), nil)
		r.Header.Set("If-Match", revision)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d, want %d: %s", method, id, w.Code, want, w.Body)
		}
		return w
	}
	revision := revisionOf(source)
	tests := []struct {
		id      string
		blocker string
		owned   int
	}{
		{"Plant::Sensor", "inbound references in Plant.sysml", 0},
		{"Plant::Shared", "references in Remote.sysml", 0},
		{"Plant::unused", "Plant layout", 1},
	}
	for _, test := range tests {
		t.Run(test.id, func(t *testing.T) {
			preview := request(http.MethodGet, "/delete-impact", test.id, revision, http.StatusOK)
			var impact elementDeletionImpact
			if err := json.Unmarshal(preview.Body.Bytes(), &impact); err != nil {
				t.Fatal(err)
			}
			if impact.OwnedDeclarations != test.owned || len(impact.Blockers) != 1 || !strings.Contains(impact.Blockers[0], test.blocker) {
				t.Fatalf("unexpected impact: %+v", impact)
			}
			request(http.MethodDelete, "", test.id, revision, http.StatusUnprocessableEntity)
		})
	}
	request(http.MethodGet, "/delete-impact", "Plant::unused", "old", http.StatusConflict)
	request(http.MethodGet, "/delete-impact", "Remote::reader", revision, http.StatusUnprocessableEntity)
	unchanged, err := app.readFile(file)
	if err != nil || unchanged != source {
		t.Fatalf("refused deletions modified source: %s, %v", unchanged, err)
	}
	newView := strings.Replace(view, "Plant::unused", "Plant::sensor", 1)
	write(sharedViewFileName(file), newView)
	request(http.MethodGet, "/delete-impact", "Plant::unused", revision, http.StatusOK)
	result := request(http.MethodDelete, "", "Plant::unused", revision, http.StatusOK)
	var current FileResponse
	if err := json.Unmarshal(result.Body.Bytes(), &current); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(current.Content, "unused") || !strings.Contains(current.Content, "part sensor : Sensor;") {
		t.Fatalf("delete removed the wrong source: %s", current.Content)
	}
	if saved, err := app.readViews(file); err != nil || string(saved) != newView {
		t.Fatalf("delete changed presentation: %s, %v", saved, err)
	}
	if got, err := app.readFile("Remote.sysml"); err != nil || got != sibling {
		t.Fatalf("delete changed sibling source: %s, %v", got, err)
	}
}

func TestElementDeletionChecksUnprojectedReferences(t *testing.T) {
	const file, consumer = "Plant.sysml", "Client.kerml"
	const source = `package Plant {
    attribute setting : ScalarValues::Integer = 2;
    attribute spare : ScalarValues::Integer = 3;
}`
	const client = `package Client {
    feature result : ScalarValues::Integer = Plant::setting;
    feature spare : ScalarValues::Integer = 4;
    feature usesLocal : ScalarValues::Integer = spare;
}`
	const edited = `package Plant {
    attribute setting : ScalarValues::Integer = 2;
}`
	files := map[string]string{file: source, consumer: client}
	model := sysml.ParseProject(file, source, files)
	if model.SiblingUses("Plant::setting") {
		t.Fatal("this fixture must exercise a reference omitted by the projection")
	}

	run := func(t *testing.T, runner *standards.Runner, withNative bool) {
		root := t.TempDir()
		for name, content := range files {
			if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
		}
		s := newServer(root, runner)
		s.recursive = true
		handler := s.Handler()
		const route = "/api/files/" + file
		request := func(method, suffix, body string, status int, result any) {
			t.Helper()
			req := httptest.NewRequest(method, route+suffix, strings.NewReader(body))
			req.Header.Set("If-Match", revisionOf(source))
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, req)
			if w.Code != status {
				t.Fatalf("%s %s: got %d, want %d: %s", method, suffix, w.Code, status, w.Body)
			}
			if result != nil {
				if err := json.Unmarshal(w.Body.Bytes(), result); err != nil {
					t.Fatal(err)
				}
			}
		}
		assertSources := func(plant string) {
			t.Helper()
			for name, want := range map[string]string{file: plant, consumer: client} {
				if got, err := os.ReadFile(filepath.Join(root, name)); err != nil || string(got) != want {
					t.Fatalf("unexpected source in %s: %s (%v)", name, got, err)
				}
			}
		}

		setting := "?id=" + url.QueryEscape("Plant::setting")
		if !withNative {
			request(http.MethodGet, "/element/delete-impact"+setting, "", http.StatusServiceUnavailable, nil)
			request(http.MethodDelete, "/element"+setting, "", http.StatusServiceUnavailable, nil)
			assertSources(source)
			return
		}
		var preview elementDeletionImpact
		request(http.MethodGet, "/element/delete-impact"+setting, "", http.StatusOK, &preview)
		if len(preview.Blockers) != 1 || !strings.Contains(preview.Blockers[0], "native reference at "+consumer+":") {
			t.Fatalf("native initializer reference missing from preview: %+v", preview)
		}
		request(http.MethodDelete, "/element"+setting, "", http.StatusUnprocessableEntity, nil)
		assertSources(source)

		spare := "?id=" + url.QueryEscape("Plant::spare")
		request(http.MethodGet, "/element/delete-impact"+spare, "", http.StatusOK, &preview)
		if len(preview.Blockers) != 0 {
			t.Fatalf("unrelated namesake blocked deletion: %+v", preview)
		}
		var result FileResponse
		request(http.MethodDelete, "/element"+spare, "", http.StatusOK, &result)
		if result.ProjectEditToken == "" {
			t.Fatal("expected guarded deletion replay token")
		}
		assertSources(edited)
		for _, step := range []struct{ direction, content string }{{"undo", source}, {"redo", edited}} {
			body, err := json.Marshal(map[string]string{"token": result.ProjectEditToken, "direction": step.direction})
			if err != nil {
				t.Fatal(err)
			}
			request(http.MethodPost, "/project-edit/replay", string(body), http.StatusOK, nil)
			assertSources(step.content)
		}
	}
	t.Run("without the checker", func(t *testing.T) {
		run(t, standards.NewRunner(t.TempDir(), "java"), false)
	})
	t.Run("pinned Pilot", func(t *testing.T) {
		if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
			t.Skip("requires installed pinned native checker")
		}
		run(t, standards.NewRunner(standards.DefaultHome(), "java"), true)
	})
}

func TestRelationshipDeletionChecksUnprojectedKerMLAlias(t *testing.T) {
	const file, consumer = "Plant.sysml", "Client.kerml"
	const declaration = "    dependency wire from sender to receiver;\n"
	const source = `package Plant {
    part sender;
    part receiver;
` + declaration + `}
package Other {
    part sender;
    part receiver;
` + declaration + `}
`
	const client = `package Client {
    alias shortcut for Plant::wire;
}`
	const sidecar = `{"version":2,"views":[{"id":"other","title":"Other layout","owner":".","subject":"Other","presentation":true,"width":450,"height":250,
"nodes":[{"element":"Other::sender","x":20,"y":20,"width":180,"height":120},{"element":"Other::receiver","x":230,"y":20,"width":180,"height":120}],"edges":[],
"omittedEdges":[{"element":"Other::wire","from":"Other::sender","to":"Other::receiver","points":[[200,75],[230,75]],"label":[215,60]}]}]}`
	files := map[string]string{file: source, consumer: client}
	model := sysml.ParseProject(file, source, files)
	if model.SiblingUses("Plant::wire") {
		t.Fatal("this fixture must exercise an alias omitted by the projection")
	}
	var runner *standards.Runner
	withNative := os.Getenv("SKYVIEW_NATIVE_TESTS") == "1"
	if withNative {
		runner = standards.NewRunner(standards.DefaultHome(), "java")
	}
	root := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, sharedViewFileName(file)), []byte(sidecar), 0600); err != nil {
		t.Fatal(err)
	}
	s := newServer(root, runner)
	s.recursive = true
	handler := s.Handler()
	request := func(method, suffix, id string, status int, result any) {
		t.Helper()
		req := httptest.NewRequest(method, "/api/files/"+file+"/element"+suffix+"?id="+url.QueryEscape(id), nil)
		req.Header.Set("If-Match", revisionOf(source))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, req)
		if w.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, id, w.Code, status, w.Body)
		}
		if result != nil {
			if err := json.Unmarshal(w.Body.Bytes(), result); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !withNative {
		request(http.MethodGet, "/delete-impact", "Plant::wire", http.StatusServiceUnavailable, nil)
		request(http.MethodDelete, "", "Plant::wire", http.StatusServiceUnavailable, nil)
		if unchanged, err := s.readFile(file); err != nil || unchanged != source {
			t.Fatalf("refused deletion modified the source: %s, %v", unchanged, err)
		}
		return
	}
	var blocked elementDeletionImpact
	request(http.MethodGet, "/delete-impact", "Plant::wire", http.StatusOK, &blocked)
	if len(blocked.Blockers) != 1 || !strings.Contains(blocked.Blockers[0], "native reference at "+consumer+":") {
		t.Fatalf("native alias missing from preview: %+v", blocked)
	}
	request(http.MethodDelete, "", "Plant::wire", http.StatusUnprocessableEntity, nil)
	if unchanged, err := s.readFile(file); err != nil || unchanged != source {
		t.Fatalf("refused deletion modified the source: %s, %v", unchanged, err)
	}
	var impact elementDeletionImpact
	request(http.MethodGet, "/delete-impact", "Other::wire", http.StatusOK, &impact)
	if len(impact.Blockers) != 0 || impact.OmittedEntries != 1 {
		t.Fatalf("unrelated relationship should delete with its omission: %+v", impact)
	}
	var result FileResponse
	request(http.MethodDelete, "", "Other::wire", http.StatusOK, &result)
	if want := source[:strings.LastIndex(source, declaration)] + "}\n"; result.Content != want || result.ProjectEditToken == "" {
		t.Fatalf("wrong source or missing replay token: %+v", result)
	}
	if unchanged, err := os.ReadFile(filepath.Join(root, consumer)); err != nil || string(unchanged) != client {
		t.Fatalf("deleting the unrelated namesake changed the alias: %s, %v", unchanged, err)
	}
	saved, err := s.readViews(file)
	if err != nil {
		t.Fatal(err)
	}
	config, err := views.Parse(saved)
	if err != nil || len(config.Views) != 1 || len(config.Views[0].OmittedEdges) != 0 {
		t.Fatalf("expected cleanup of the deleted relationship's omission: %v, %s", err, saved)
	}
}
