package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/views"
)

func TestNativeProjectRename(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires the installed pinned SysML checker")
	}
	s := newServer(t.TempDir(), standards.NewRunner(standards.DefaultHome(), "java"))
	const main = "package Main {\r\n    private import Parts::Controller;\r\n    doc /* Controller 🛰 */\r\n    part controller : Controller;\r\n}\r\n"
	const parts = `package Parts { part def Controller; part def Existing; }`
	const other = `package Other { part def Controller; part other : Controller; }`
	for name, source := range map[string]string{"Main.sysml": main, "Parts.sysml": parts, "Other.sysml": other} {
		if err := s.writeFile(name, source); err != nil {
			t.Fatal(err)
		}
	}
	viewPath, err := s.viewsPath("Parts.sysml")
	if err != nil {
		t.Fatal(err)
	}
	const view = `{"version":2,"views":[{"id":"controller","title":"Controller","owner":".","subject":"Parts::Controller","presentation":true,"width":320,"height":190,"nodes":[{"element":"Parts::Controller","x":40,"y":35,"width":200,"height":80}]}]}`
	if err := os.WriteFile(viewPath, []byte(view), 0644); err != nil {
		t.Fatal(err)
	}
	const endpoint = "/api/projects/workspace/files/Main.sysml/"
	handler := s.Handler()
	request := func(path, body string, status int) []byte {
		t.Helper()
		r := httptest.NewRequest(http.MethodPost, endpoint+path, strings.NewReader(body))
		r.Header.Set("If-Match", revisionOf(main))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != status {
			t.Fatalf("%s returned %d: %s", path, w.Code, w.Body.String())
		}
		return w.Body.Bytes()
	}
	request("rename-preview", `{"line":4,"column":24,"name":"Existing"}`, http.StatusUnprocessableEntity)
	var preview sourceRename
	if err := json.Unmarshal(request("rename-preview", `{"line":4,"column":24,"name":"PolicyController"}`, http.StatusOK), &preview); err != nil {
		t.Fatal(err)
	}
	if len(preview.Changes) != 3 {
		t.Fatalf("unexpected edits: %+v", preview.Changes)
	}
	if saved, _ := s.readFile("Parts.sysml"); saved != parts {
		t.Fatal("preview wrote a file")
	}
	if err := s.writeFile("Other.sysml", other+"\n"); err != nil {
		t.Fatal(err)
	}
	request("rename", `{"token":"`+preview.Token+`"}`, http.StatusConflict)
	if saved, _ := s.readFile("Parts.sysml"); saved != parts {
		t.Fatal("stale preview wrote a file")
	}
	if err := s.writeFile("Other.sysml", other); err != nil {
		t.Fatal(err)
	}
	request("rename", `{"token":"`+preview.Token+`"}`, http.StatusOK)
	if saved, _ := s.readFile("Main.sysml"); saved != strings.ReplaceAll(strings.Replace(main, "Parts::Controller", "Parts::PolicyController", 1), ": Controller;", ": PolicyController;") {
		t.Fatalf("reference edits did not preserve CRLF or comments: %q", saved)
	}
	if saved, _ := s.readFile("Parts.sysml"); saved != strings.Replace(parts, "Controller", "PolicyController", 1) {
		t.Fatalf("declaration was not renamed: %s", saved)
	}
	if saved, _ := s.readFile("Other.sysml"); saved != other {
		t.Fatalf("different symbol with the same name was renamed: %s", saved)
	}
	raw, err := os.ReadFile(viewPath)
	if err != nil {
		t.Fatal(err)
	}
	config, err := views.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	viewAfter := config.Views[0]
	if viewAfter.Subject != "Parts::PolicyController" || viewAfter.Nodes[0].Element != viewAfter.Subject || viewAfter.Nodes[0].X != 40 {
		t.Fatalf("saved view did not keep its selection and geometry: %+v", viewAfter)
	}
	revisions, err := s.listHistory("Parts.sysml")
	if err != nil || len(revisions) == 0 {
		t.Fatalf("missing source history: %v", err)
	}
	request("rename", `{"token":"`+preview.Token+`"}`, http.StatusConflict)
}

func TestRenameRejectsReboundReference(t *testing.T) {
	const file = "Model.sysml"
	project := &standards.SourceLocation{File: file}
	before := standards.SourceIndex{Symbols: []standards.SourceSymbol{{ID: 1, Name: "One", Location: project}, {ID: 2, Name: "Other", Location: project}}, Sites: []standards.SourceSite{
		{File: file, From: 0, To: 3, Symbol: 1, Declaration: true}, {File: file, From: 4, To: 9, Symbol: 2, Declaration: true},
		{File: file, From: 10, To: 13, Symbol: 1},
	}}
	plan, err := planSourceRename(map[string]string{file: "One Other One"}, before, file, 0, "NewName")
	if err != nil {
		t.Fatal(err)
	}
	after := standards.SourceIndex{Symbols: []standards.SourceSymbol{{ID: 11, QualifiedName: "NewName"}, {ID: 22, QualifiedName: "Other"}}, Sites: []standards.SourceSite{
		{File: file, From: 0, To: 7, Symbol: 11, Declaration: true}, {File: file, From: 8, To: 13, Symbol: 22, Declaration: true},
		{File: file, From: 14, To: 21, Symbol: 22},
	}}
	if err := plan.verifyReferences(before, after); err == nil {
		t.Fatal("rename accepted a rebound reference")
	}
	after.Sites[2].Symbol = 11
	if err := plan.verifyReferences(before, after); err != nil {
		t.Fatal(err)
	}
}
