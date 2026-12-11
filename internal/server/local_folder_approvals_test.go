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

	"github.com/Rexus/SkyView/internal/projects"
)

func TestLocalFolderApprovalsRefreshAndPersist(t *testing.T) {
	workspace, otherWorkspace := t.TempDir(), t.TempDir()
	configured, external, unauthorized := t.TempDir(), t.TempDir(), t.TempDir()
	if !projects.NativeFolderApprovals {
		if err := New(workspace).EnableLocalFolderApprovals(); err == nil {
			t.Fatal("container build enabled native approvals")
		}
		if _, err := projects.AuthorizeLocalFolder(workspace, "external", external); err == nil {
			t.Fatal("container build wrote a native approval")
		}
		return
	}
	if err := projects.WriteFile(external, "models/Plant.sysml", []byte("package Plant;"), 0o600, 0o700); err != nil {
		t.Fatal(err)
	}
	start := func(workspace string, approved, configuredRoots bool) http.Handler {
		t.Helper()
		s := New(workspace)
		if configuredRoots {
			if err := s.ConfigureProjectRoot("mount", configured); err != nil {
				t.Fatal(err)
			}
		}
		if approved {
			if err := s.EnableLocalFolderApprovals(); err != nil {
				t.Fatal(err)
			}
		}
		if err := s.LoadLocalFolders(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			for _, root := range s.localRoots {
				root.Root.Close()
			}
			if s.localStateRoot != nil {
				s.localStateRoot.Close()
			}
		})
		return s.Handler()
	}
	call := func(h http.Handler, method, route string, body any, status int) *httptest.ResponseRecorder {
		t.Helper()
		return projectCall(t, h, method, "http://localhost"+route, body, status)
	}
	list := func(h http.Handler) string {
		return call(h, "GET", "/api/local-folders", nil, 200).Body.String()
	}
	app := start(workspace, true, true)
	empty := start(otherWorkspace, true, false)
	if !strings.Contains(list(empty), `"roots":[]`) ||
		!strings.Contains(call(empty, "GET", "/api/projects", nil, 200).Body.String(), `"localFolders":true`) {
		t.Fatal("an approval-enabled workspace must show the picker before its first grant")
	}
	request := httptest.NewRequest("GET", "http://localhost/api/local-folders", nil)
	request.RemoteAddr = "192.0.2.1:9876"
	w := httptest.NewRecorder()
	empty.ServeHTTP(w, request)
	if w.Code != http.StatusForbidden {
		t.Fatal("loopback restrictions must apply before the first approval")
	}
	call(app, "POST", "/api/local-folders", map[string]string{"directory": external}, 404)
	call(app, "POST", "/api/projects/local", localFolderRecord{Root: "external", Path: external}, 400)
	for id, path := range map[string]string{"external": external, "mount": external} {
		if _, err := projects.AuthorizeLocalFolder(workspace, id, path); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := projects.AuthorizeLocalFolder(workspace, "external", unauthorized); err == nil {
		t.Fatal("a second approval replaced an existing name")
	}
	locations := list(app)
	if !strings.Contains(locations, `"localApprovals":true`) ||
		!strings.Contains(locations, `"roots":["external","mount"]`) ||
		!strings.Contains(locations, "conflicts with an existing location") ||
		strings.Contains(locations, external) {
		t.Fatalf("unexpected root refresh: %s", locations)
	}
	if strings.Contains(list(empty), `"external"`) {
		t.Fatal("an approval crossed into another workspace")
	}
	call(app, "GET", "/api/local-folders?root=mount&path="+url.QueryEscape(external), nil, 400)
	call(app, "GET", "/api/local-folders?root=external&path="+url.QueryEscape(unauthorized), nil, 400)
	call(app, "GET", "/api/local-folders?root=external&path=.skyview", nil, 400)
	call(app, "GET", "/api/local-folders?root=external&path=models", nil, 200)
	if err := os.Symlink(unauthorized, filepath.Join(external, "unapproved")); err == nil {
		call(app, "GET", "/api/local-folders?root=external&path=unapproved", nil, 404)
		if _, err := projects.AuthorizeLocalFolder(workspace, "unapproved", filepath.Join(external, "unapproved")); err == nil {
			t.Fatal("a symlink was accepted as an approval root")
		}
	}
	if _, err := projects.AuthorizeLocalFolder(workspace, "private", filepath.Join(workspace, ".skyview")); err == nil {
		t.Fatal("private app state was accepted as a project root")
	}
	if _, err := projects.AuthorizeLocalFolder(workspace, "parent", filepath.Dir(workspace)); err == nil {
		t.Fatal("a folder containing private app state was accepted")
	}
	opened := call(app, "POST", "/api/projects/local", localFolderRecord{Root: "external", Path: "."}, 201)
	var info projects.Info
	if err := json.Unmarshal(opened.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	api := "/api/projects/" + info.ID
	endpoint := api + "/files/" + url.PathEscape("models/Plant.sysml")
	const edited = "package Plant { part station; }"
	call(app, "PUT", endpoint, map[string]string{"content": edited}, 200)
	if raw, err := os.ReadFile(filepath.Join(external, "models", "Plant.sysml")); err != nil || string(raw) != edited {
		t.Fatalf("source was not edited in the approved directory: %v", err)
	}
	call(app, "GET", api+"/artifact?path=.skyview/local-folder-approvals/external.json", nil, 404)
	restarted := start(workspace, true, true)
	call(restarted, "GET", endpoint, nil, 200)
	off := start(workspace, false, false)
	call(off, "GET", "/api/local-folders", nil, 404)
	call(off, "GET", endpoint, nil, 404)
}
