package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/projects"
)

func TestLocalFolderInPlaceAndPersistentRegistration(t *testing.T) {
	workspace, approved, sibling := t.TempDir(), t.TempDir(), t.TempDir()
	switch runtime.GOOS {
	case "windows":
		t.Setenv("USERPROFILE", approved)
	default:
		t.Setenv("HOME", approved)
	}
	const file = "models/Main.sysml"
	const original = "package Main { part cart; }"
	if err := projects.WriteFile(approved, "Cart/"+file, []byte(original), 0o644, 0o755); err != nil {
		t.Fatal(err)
	}
	start := func() http.Handler {
		s := New(workspace)
		if err := s.ConfigureProjectRoot("engineering", "~"); err != nil {
			t.Fatal(err)
		}
		if err := s.ConfigureProjectRoot("cart", filepath.Join(approved, "Cart")); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			s.localRoots["engineering"].Root.Close()
			s.localRoots["cart"].Root.Close()
			s.localStateRoot.Close()
		})
		if err := s.LoadLocalFolders(); err != nil {
			t.Fatal(err)
		}
		return s.Handler()
	}
	a := start()
	call := func(h http.Handler, method, route string, body any, status int) *httptest.ResponseRecorder {
		return projectCall(t, h, method, "http://localhost"+route, body, status)
	}
	roots := call(a, "GET", "/api/local-folders", nil, 200)
	if !strings.Contains(roots.Body.String(), `"engineering"`) {
		t.Fatal("operator-approved root was not listed")
	}
	listing := call(a, "GET", "/api/local-folders?root=engineering", nil, 200)
	if !strings.Contains(listing.Body.String(), `"Cart"`) {
		t.Fatal("expected the authorized folder")
	}
	call(a, "GET", "/api/local-folders?root=engineering&path="+url.QueryEscape(sibling), nil, 400)
	call(a, "POST", "/api/projects/local", localFolderRecord{Root: "engineering", Path: ".."}, 400)
	if err := os.Symlink(sibling, filepath.Join(approved, "outside")); err == nil {
		call(a, "POST", "/api/projects/local", localFolderRecord{Root: "engineering", Path: "outside"}, 404)
	}
	for _, connection := range []struct{ peer, host, origin string }{
		{peer: "192.0.2.1:1234", host: "localhost"},
		{peer: "127.0.0.1:1234", host: "localhost", origin: "https://unrelated.example"},
		{peer: "127.0.0.1:1234", host: "unrelated.example"},
	} {
		request := httptest.NewRequest("GET", "http://"+connection.host+"/api/local-folders", nil)
		request.RemoteAddr = connection.peer
		request.Header.Set("Origin", connection.origin)
		response := httptest.NewRecorder()
		a.ServeHTTP(response, request)
		if response.Code != 403 {
			t.Fatalf("the local catalog admitted request %+v", connection)
		}
	}
	call(a, "POST", "/api/projects/local", localFolderRecord{Root: "engineering", Path: "Cart"}, 201)
	call(a, "POST", "/api/projects/local", localFolderRecord{Root: "engineering", Path: "~/Cart"}, 200)
	registration := call(a, "POST", "/api/projects/local", localFolderRecord{Root: "engineering", Path: filepath.Join(approved, "Cart")}, 200)
	var info projects.Info
	if err := json.Unmarshal(registration.Body.Bytes(), &info); err != nil || info.Name != "Cart" {
		t.Fatalf("invalid project registration: %+v, %v", info, err)
	}
	api := "/api/projects/" + info.ID
	alias := call(a, "POST", "/api/projects/local", localFolderRecord{Root: "cart", Path: ".", Name: "Duplicate"}, 200)
	if !strings.Contains(alias.Body.String(), `"id":"`+info.ID+`"`) || strings.Contains(alias.Body.String(), `"Duplicate"`) {
		t.Fatal("an alternate approved root registered or renamed the same project")
	}
	call(a, "POST", "/api/projects/local", localFolderRecord{Root: "cart", Path: "models"}, 201)
	call(a, "PATCH", api, map[string]string{"name": "Cart engineering"}, 200)
	endpoint := api + "/files/" + url.PathEscape(file)
	const changed = "package Main { part changed; }"
	call(a, "PUT", endpoint, map[string]string{"content": changed}, 200)
	if data, err := os.ReadFile(filepath.Join(approved, "Cart", filepath.FromSlash(file))); err != nil || string(data) != changed {
		t.Fatalf("saving did not update the original source: %s (%v)", data, err)
	}
	if _, err := os.Stat(filepath.Join(approved, "Cart", ".skyview", "history")); !os.IsNotExist(err) {
		t.Fatal("private history was written into the checkout")
	}
	restarted := start()
	history := call(restarted, "GET", endpoint+"/history", nil, 200)
	var saved struct{ Revisions []Revision }
	if err := json.Unmarshal(history.Body.Bytes(), &saved); err != nil || len(saved.Revisions) == 0 {
		t.Fatalf("expected saved source history before unregistering: %s (%v)", history.Body, err)
	}
	call(restarted, "GET", endpoint, nil, 200)
	head := call(restarted, "HEAD", endpoint, nil, 200)
	if head.Body.Len() != 0 || head.Header().Get("SkyView-Source-Revision") != revisionOf(changed) {
		t.Fatal("the file revision probe should identify the saved source without returning its projection")
	}
	const external = "package Main { part external; }"
	if err := projects.WriteFile(approved, "Cart/"+file, []byte(external), 0o644, 0o755); err != nil {
		t.Fatal(err)
	}
	if probe := call(restarted, "HEAD", endpoint, nil, 200); probe.Header().Get("SkyView-Source-Revision") != revisionOf(external) {
		t.Fatal("the file revision probe missed the external edit")
	}
	if err := projects.WriteFile(approved, "Cart/models/External.sysml", []byte("package External;"), 0o644, 0o755); err != nil {
		t.Fatal(err)
	}
	if tree := call(restarted, "GET", api+"/tree", nil, 200); !strings.Contains(tree.Body.String(), "External.sysml") {
		t.Fatal("external file was missing from the registered folder")
	}
	call(restarted, "DELETE", api, nil, 200)
	unregistered := start()
	call(unregistered, "GET", endpoint, nil, 404)
	if _, err := os.Stat(filepath.Join(approved, "Cart", filepath.FromSlash(file))); err != nil {
		t.Fatal("removing a registration deleted its source")
	}
	reopened := call(unregistered, "POST", "/api/projects/local", localFolderRecord{Root: "cart", Path: "."}, 201)
	if !strings.Contains(reopened.Body.String(), `"id":"`+info.ID+`"`) || !strings.Contains(reopened.Body.String(), `"Cart engineering"`) {
		t.Fatal("reopening a folder did not restore its project identity and name")
	}
	reopenedHistory := call(start(), "GET", endpoint+"/history", nil, 200)
	if reopenedHistory.Body.String() != history.Body.String() {
		t.Fatal("the reopened project lost its saved history")
	}
}

func TestLocalGitStatusReadsStagedAndUntrackedFiles(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	root, workspace := t.TempDir(), t.TempDir()
	run := func(args ...string) {
		cmd := exec.CommandContext(t.Context(), git, args...)
		cmd.Dir = root
		if data, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v: %s", args, err, data)
		}
	}
	run("init", "-b", "design")
	for _, name := range []string{"Main.sysml", "Notes.md"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("package Main;"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("add", "--", "Main.sysml")
	s := New(workspace)
	if err := s.ConfigureProject("cart", root); err != nil {
		t.Fatal(err)
	}
	const endpoint = "http://localhost/api/projects/local-cart/git-status"
	w := projectCall(t, s.Handler(), "GET", endpoint, nil, 200)
	var result struct{ Status localGitStatus }
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Status.Branch != "design" || result.Status.Staged != 1 || result.Status.Untracked != 1 {
		t.Fatalf("unexpected Git status %+v (%v): %s", result, err, w.Body)
	}
	run("-c", "user.name=Test", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false",
		"-c", "core.hooksPath="+os.DevNull, "commit", "-m", "Initial")
	run("update-ref", "refs/remotes/origin/design", "HEAD")
	run("config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
	run("config", "branch.design.remote", "origin")
	run("config", "branch.design.merge", "refs/heads/design")
	run("pack-refs", "--all")
	if err := os.WriteFile(filepath.Join(root, "Main.sysml"), []byte("package Updated;"), 0o644); err != nil {
		t.Fatal(err)
	}
	indexPath := filepath.Join(root, ".git", "index")
	indexBefore, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	w = projectCall(t, s.Handler(), "GET", endpoint, nil, 200)
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil || result.Status.Revision == "" ||
		result.Status.Upstream != "origin/design" || result.Status.Ahead == nil || *result.Status.Ahead != 0 ||
		result.Status.Behind == nil || *result.Status.Behind != 0 || result.Status.Modified != 1 ||
		result.Status.Staged != 0 || result.Status.Untracked != 1 {
		t.Fatalf("unexpected Git status %+v (%v): %s", result, err, w.Body)
	}
	if indexAfter, err := os.ReadFile(indexPath); err != nil || string(indexAfter) != string(indexBefore) {
		t.Fatalf("Git status changed the checkout index: %v", err)
	}

	run("config", "filter.example.required", "true")
	projectCall(t, s.Handler(), "GET", endpoint, nil, 503)
}
