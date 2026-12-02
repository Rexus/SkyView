package server

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGraphicalAuthoringUsesNativeScopeAndRevision(t *testing.T) {
	root := t.TempDir()
	const file = "Authoring.sysml"
	const source = "// Keep this line.\npackage Plant {\n    part def myPartDef1 { part myPart1; }\n    alias myPart2 for myPartDef1;\n    part myPart3;\n    part subject : myPartDef1 {\n        part myPart3;\n    }\n}\n"
	if err := os.WriteFile(filepath.Join(root, file), []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	h := New(root).Handler()
	const url = "/api/files/" + file
	add := func(revision, request string, status int) FileResponse {
		t.Helper()
		r := httptest.NewRequest("POST", url+"/element", strings.NewReader(request))
		r.Header.Set("If-Match", revision)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("create: %d, want %d: %s", w.Code, status, w.Body)
		}
		var result FileResponse
		if status == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
				t.Fatal(err)
			}
		}
		return result
	}
	proposal := projectCall(t, h, "POST", url+"/element-name", map[string]any{
		"content": source, "kind": "part", "offset": strings.Index(source, "        part myPart3"),
	}, 200)
	if !strings.Contains(proposal.Body.String(), "myPart2") {
		t.Fatalf("snippet missing the first free name in subject: %s", proposal.Body)
	}
	const unfinished = "package Plant {\n    part myPart1;\n    "
	proposal = projectCall(t, h, "POST", url+"/element-name", map[string]any{
		"content": unfinished, "kind": "part", "offset": len(unfinished),
	}, 200)
	if !strings.Contains(proposal.Body.String(), "myPart2") {
		t.Fatalf("snippet lost the owner of the unfinished declaration: %s", proposal.Body)
	}
	created := add(revisionOf(source), `{"parent":"Plant","kind":"part","withDefinition":true}`, 200)
	if created.AddedElementID != "Plant::myPart1" || !strings.Contains(created.Content, "part myPart1 : myPartDef2;") ||
		!strings.Contains(created.Content, "alias myPart2 for myPartDef1;") || !strings.HasPrefix(created.Content, "// Keep this line.\n") {
		t.Fatalf("unexpected generated content: %q, %s", created.AddedElementID, created.Content)
	}
	add(revisionOf(source), `{"parent":"Plant","kind":"part"}`, 409)
	add(created.Revision, `{"parent":"Plant","kind":"part","name":"myPart2"}`, 422)
	add(created.Revision, `{"parent":"Plant","kind":"part","name":"myPart3","withDefinition":true}`, 422)
	add(created.Revision, `{"parent":"Plant","kind":"part","name":"first"}`, 422)
	add(created.Revision, `{"parent":"Plant","kind":"allocation"}`, 422)
	again := add(created.Revision, `{"parent":"Plant","kind":"part"}`, 200)
	if again.AddedElementID != "Plant::myPart4" || strings.Contains(again.Content, "part def myPartDef3") {
		t.Fatalf("plain creation should reuse only the first free usage name: %s", again.Content)
	}
	projectCall(t, h, "PUT", url, map[string]string{"content": created.Content}, 200)
	reused := add(created.Revision, `{"parent":"Plant","kind":"part"}`, 200)
	if reused.AddedElementID != again.AddedElementID {
		t.Fatalf("undo did not release the name: %s", reused.AddedElementID)
	}
	projectCall(t, h, "PATCH", url+"/element", map[string]string{"id": reused.AddedElementID, "name": "myPart2"}, 422)
	rename := projectCall(t, h, "PATCH", url+"/element", map[string]string{"id": reused.AddedElementID, "name": "controller"}, 200)
	var renamed FileResponse
	if err := json.Unmarshal(rename.Body.Bytes(), &renamed); err != nil {
		t.Fatal(err)
	}
	if reused := add(renamed.Revision, `{"parent":"Plant","kind":"part"}`, 200); reused.AddedElementID != again.AddedElementID {
		t.Fatalf("rename did not release the name: %s", reused.AddedElementID)
	}
}
