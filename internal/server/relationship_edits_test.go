package server

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGraphicalRelationshipRejectsStaleAndIncompatibleEndpoints(t *testing.T) {
	root := t.TempDir()
	const file = "Model.sysml"
	const source = "package Design {\n    part left;\n    part right;\n    requirement ready;\n}\n"
	if err := os.WriteFile(filepath.Join(root, file), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	s := New(root)
	h := s.Handler()
	mutate := func(revision, payload string, status int) FileResponse {
		t.Helper()
		r := httptest.NewRequest("POST", "/api/files/"+file+"/relationship", strings.NewReader(payload))
		r.Header.Set("If-Match", revision)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("relationship status %d, want %d: %s", w.Code, status, w.Body)
		}
		var result FileResponse
		if status == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	const requirement = `{"kind":"satisfy","parent":"Design","sourceId":"Design::left","targetId":"Design::ready"}`
	mutate("stale", requirement, 409)
	mutate(revisionOf(source), `{"kind":"satisfy","parent":"Design","sourceId":"Design::left","targetId":"Design::right"}`, 422)
	if got, err := s.readFile(file); err != nil || got != source {
		t.Fatalf("rejected requests modified the source: %q, %v", got, err)
	}
	if history, err := s.listHistory(file); err != nil || len(history) != 0 {
		t.Fatalf("rejected requests modified history: %v, %v", history, err)
	}
	created := mutate(revisionOf(source), requirement, 200)
	if created.AddedElementID == "" || !strings.Contains(created.Content, "satisfy ready by left;") {
		t.Fatalf("missing satisfaction relationship: %+v", created)
	}
	mutate(created.Revision, requirement, 422)
	if got, err := s.readFile(file); err != nil || got != created.Content {
		t.Fatalf("failed duplicate changed saved source: %q, %v", got, err)
	}
}

func TestGraphicalRelationshipRetargetPreservesIdentityAndRejectsStaleRevision(t *testing.T) {
	root := t.TempDir()
	const file = "Model.sysml"
	const source = "package Design {\n    part left;\n    part right;\n    part spare;\n    dependency wire from left to right { doc /* Keep. */ }\n}\n"
	if err := os.WriteFile(filepath.Join(root, file), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	s := New(root)
	h := s.Handler()
	patch := func(revision, payload string, status int) FileResponse {
		t.Helper()
		r := httptest.NewRequest("PATCH", "/api/files/"+file+"/relationship", strings.NewReader(payload))
		r.Header.Set("If-Match", revision)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("relationship status %d, want %d: %s", w.Code, status, w.Body)
		}
		var result FileResponse
		if status == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	const target = `{"id":"Design::wire","sourceId":"Design::left","targetId":"Design::spare"}`
	patch("stale", target, 409)
	patch(revisionOf(source), `{"id":"Design::wire","sourceId":"Design::left","targetId":"Design::left"}`, 422)
	if saved, err := s.readFile(file); err != nil || saved != source {
		t.Fatalf("rejected endpoint change altered source: %q, %v", saved, err)
	}
	result := patch(revisionOf(source), target, 200)
	want := strings.Replace(source, "from left to right", "from left to spare", 1)
	if result.Content != want {
		t.Fatalf("the patch changed unrelated source or failed to retarget: %s", result.Content)
	}
	matches := false
	for _, element := range result.Model.Elements {
		matches = matches || element.ID == "Design::wire" && element.TargetID == "Design::spare"
	}
	if !matches {
		t.Fatal("the response lost the existing relationship identity or contained a stale endpoint")
	}
	if same := patch(result.Revision, target, 200); same.Revision != result.Revision {
		t.Fatal("an unchanged endpoint selection wrote a new revision")
	}
	if history, err := s.listHistory(file); err != nil || len(history) != 1 {
		t.Fatalf("only the completed edit should have a history entry: %v, %v", history, err)
	}
}
