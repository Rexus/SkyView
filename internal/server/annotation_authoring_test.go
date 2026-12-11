package server

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeAnnotationMutationChecksRevisionAndOwnership(t *testing.T) {
	root := t.TempDir()
	const file = "System.sysml"
	const source = "package System { part device; metadata def Reviewed; }\n"
	for name, content := range map[string]string{
		file: source, "External.sysml": "package External { part other; }",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
	}
	s := New(root)
	h := s.Handler()
	annotation := func(method, revision, request string, status int) FileResponse {
		t.Helper()
		r := httptest.NewRequest(method, "/api/files/"+file+"/element", strings.NewReader(request))
		if revision != "" {
			r.Header.Set("If-Match", revision)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s annotation: got %d want %d: %s", method, w.Code, status, w.Body)
		}
		var response FileResponse
		if status == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
		}
		return response
	}
	initial := revisionOf(source)
	const create = `{"parent":"System","kind":"comment","about":"System::device","commentText":"Maintenance note"}`
	annotation("POST", "", create, 409)
	annotation("POST", initial, `{"parent":"System","kind":"comment","about":"External::other"}`, 422)
	comment := annotation("POST", initial, create, 200)
	if comment.AddedElementID != "System::myComment1" || !strings.Contains(comment.Content, "comment myComment1 about device /* Maintenance note */") {
		t.Fatalf("unexpected comment response: %+v", comment)
	}
	const update = `{"id":"System::myComment1","commentText":"Reviewed again"}`
	annotation("PATCH", initial, update, 409)
	annotation("PATCH", comment.Revision, `{"id":"External::other","commentText":"Forbidden"}`, 404)
	annotation("PATCH", comment.Revision, `{"id":"System::myComment1","commentText":"unsafe */"}`, 422)
	if stored, err := s.readFile(file); err != nil || stored != comment.Content {
		t.Fatalf("a refused edit modified source: %q, %v", stored, err)
	}
	edited := annotation("PATCH", comment.Revision, update, 200)
	if edited.Content != strings.Replace(comment.Content, "Maintenance note", "Reviewed again", 1) {
		t.Fatalf("editing the comment rewrote more than its body: %s", edited.Content)
	}
	marker := annotation("POST", edited.Revision, `{"parent":"System","kind":"metadata","type":"Reviewed","about":"System::device"}`, 200)
	if marker.AddedElementID != "System::myMetadata1" || !strings.Contains(marker.Content, "metadata myMetadata1 : Reviewed about device;") {
		t.Fatalf("metadata type or target was lost: %+v", marker)
	}
	annotation("PATCH", marker.Revision, `{"id":"System::myMetadata1","type":""}`, 422)
	annotation("PATCH", marker.Revision, `{"id":"System::myMetadata1","type":"System::device"}`, 422)
	annotation("PATCH", "", `{"id":"System::myMetadata1","name":"staleEdit"}`, 409)
	if history, err := s.listHistory(file); err != nil || len(history) != 3 {
		t.Fatalf("annotation rejections changed history: %v, %v", history, err)
	}
}
