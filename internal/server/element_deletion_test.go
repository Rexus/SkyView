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
