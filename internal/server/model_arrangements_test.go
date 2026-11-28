package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestModelArrangementsSurviveLayoutWritesAndReopening(t *testing.T) {
	workspace := t.TempDir()
	s := New(workspace)
	const name = "Model.sysml"
	const source = "package Model { part first { part x; } part second { part y; } }"
	if err := s.writeFile(name, source); err != nil {
		t.Fatal(err)
	}
	const endpoint = "/api/projects/workspace/files/Model.sysml/layout"
	request := func(handler http.Handler, method, body string, status int) []byte {
		t.Helper()
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(method, endpoint, strings.NewReader(body)))
		if response.Code != status {
			t.Fatalf("%s returned %d: %s", method, response.Code, response.Body.String())
		}
		return response.Body.Bytes()
	}
	handler := s.Handler()
	request(handler, "PUT", `{"version":3,"notes":{"n":{"text":"keep this note"}}}`, http.StatusOK)
	request(handler, "PATCH", `{"scope":"Model::first","arrangement":{"pattern":"flow","direction":"BT"}}`, http.StatusNoContent)
	request(handler, "PATCH", `{"scope":"Model::second","arrangement":{"pattern":"grid"}}`, http.StatusNoContent)
	request(handler, "PATCH", `{"scope":"Model::first","arrangement":{"pattern":"flow","direction":"invalid"}}`, http.StatusBadRequest)
	// A geometry write may arrive from a tab that hasn't received the latest arrangements.
	request(handler, "PUT", `{"version":3,"scopes":{"Model::first":{"containment":{"x":{"x":10,"y":20}}}},"notes":{"n":{"text":"keep this note"}}}`, http.StatusOK)

	var saved struct {
		Arrangements map[string]modelArrangement      `json:"arrangements"`
		Notes        map[string]struct{ Text string } `json:"notes"`
		Scopes       map[string]json.RawMessage       `json:"scopes"`
	}
	if err := json.Unmarshal(request(New(workspace).Handler(), "GET", "", http.StatusOK), &saved); err != nil {
		t.Fatal(err)
	}
	if saved.Arrangements["Model::first"] != (modelArrangement{Pattern: "flow", Direction: "BT"}) ||
		saved.Arrangements["Model::second"] != (modelArrangement{Pattern: "grid"}) {
		t.Fatalf("scope arrangements were lost: %+v", saved.Arrangements)
	}
	if saved.Notes["n"].Text != "keep this note" || len(saved.Scopes["Model::first"]) == 0 {
		t.Fatal("geometry or notes were lost")
	}
	if content, err := s.readFile(name); err != nil || content != source {
		t.Fatal("the model file changed")
	}
	view, err := s.viewsPath(name)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(view); !os.IsNotExist(err) {
		t.Fatalf("unexpected view file: %v", err)
	}
}
