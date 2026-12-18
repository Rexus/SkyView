package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/cgi"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Rexus/SkyView/internal/projects"
)

func TestStandaloneGitHTTPSWorkspace(t *testing.T) {
	git := setupGitTest(t)
	root, seed := t.TempDir(), t.TempDir()
	initGitFixture(t, git, seed)
	runGitFixture(t, git, root, "clone", "--bare", seed, "plant.git")
	bare := filepath.Join(root, "plant.git")
	runGitFixture(t, git, bare, "config", "http.receivepack", "true")
	const user, password = "fixture-user", "fixture-password"
	cgiHandler := &cgi.Handler{Path: git, Args: []string{"http-backend"}, Dir: root,
		Env: []string{"GIT_PROJECT_ROOT=" + root, "GIT_HTTP_EXPORT_ALL=1", "REMOTE_USER=" + user}}
	remote := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if gotUser, gotPassword, _ := r.BasicAuth(); gotUser != user || gotPassword != password {
			w.Header().Set("WWW-Authenticate", `Basic realm="Git fixture"`)
			http.Error(w, "authentication required", http.StatusUnauthorized)
			return
		}
		cgiHandler.ServeHTTP(w, r)
	}))
	defer remote.Close()
	app := New(t.TempDir())
	api := app.Handler()
	clone := "http://localhost/api/projects/git/clone"
	request := gitCloneRequest{Name: "Plant clone", Repository: remote.URL + "/plant.git", Ref: "main", Directory: "models"}
	w := projectCall(t, api, "POST", clone, request, 409)
	if !strings.Contains(w.Body.String(), "certificate verification") || len(listGitProjects(t, app)) != 0 {
		t.Fatal("untrusted CA did not block cloning without publishing a project")
	}
	certPath := filepath.Join(t.TempDir(), "git-fixture.pem")
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: remote.Certificate().Raw})
	writeGitFixture(t, certPath, pemBytes)
	t.Setenv("SKYVIEW_GIT_CA_FILE", certPath)
	w = projectCall(t, api, "POST", clone, request, 409)
	if !strings.Contains(w.Body.String(), "HTTPS authentication failed") || len(listGitProjects(t, app)) != 0 {
		t.Fatal("missing credentials did not block cloning without publishing a project")
	}
	if _, err := exec.CommandContext(t.Context(), git, "credential-cache", "exit").CombinedOutput(); err != nil {
		t.Fatalf("credential-cache is required for the controlled HTTPS acceptance check: %v", err)
	}
	t.Setenv("SKYVIEW_GIT_CREDENTIAL_HELPER", "cache")
	origin, err := url.Parse(remote.URL)
	if err != nil {
		t.Fatal(err)
	}
	approve := exec.CommandContext(t.Context(), git, "-c", "credential.helper=cache", "-c", "credential.useHttpPath=true", "credential", "approve")
	approve.Stdin = strings.NewReader("protocol=https\nhost=" + origin.Host + "\npath=plant.git\nusername=" + user + "\npassword=" + password + "\n\n")
	if output, err := approve.CombinedOutput(); err != nil {
		t.Fatalf("populate disposable credential cache: %v (%s)", err, output)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = exec.CommandContext(ctx, git, "credential-cache", "exit").Run()
	})
	w = projectCall(t, api, "POST", clone, request, 201)
	var info projects.Info
	if err := json.Unmarshal(w.Body.Bytes(), &info); err != nil || info.Origin.Kind != gitCloneOrigin || info.Origin.Directory != "models" {
		t.Fatalf("unexpected clone receipt: %v %s", err, w.Body)
	}
	if strings.Contains(w.Body.String(), password) || strings.Contains(w.Body.String(), user) {
		t.Fatal("clone receipt exposed authentication data")
	}
	base := "http://localhost/api/projects/" + info.ID
	checkout := filepath.Join(app.projectRoot(), info.ID, filepath.FromSlash(cloneCheckout))
	runGitFixture(t, git, checkout, "config", "user.name", "Synthetic Engineer")
	runGitFixture(t, git, checkout, "config", "user.email", "fixture@example.invalid")
	state := projectGitState(t, api, base, gitActionRequest{}, http.StatusOK)
	if !state.Writable || !state.FetchAvailable || state.Repository != request.Repository || state.ModelRoot != "models" || state.StatusScope != "model" ||
		state.Status == nil || state.Status.Branch != "main" || state.Status.Upstream != "origin/main" {
		t.Fatalf("unexpected initial Git state: %+v (%+v)", state, state.Status)
	}
	model := filepath.Join(checkout, "models", "System.sysml")
	writeGitFixture(t, model, []byte("package LocalChange;\n"))
	writeGitFixture(t, filepath.Join(checkout, "README.md"), []byte("Unstaged documentation change\n"))
	state = projectGitState(t, api, base, gitActionRequest{Action: "stage-model"}, 200)
	if state.Status.Staged != 1 || state.Status.Modified != 0 || state.StatusScope != "model" {
		t.Fatalf("staging escaped its model scope: %+v", state.Status)
	}
	state = projectGitState(t, api, base, gitActionRequest{Action: "commit", Message: "Update plant model"}, 200)
	if state.Status.Ahead == nil || *state.Status.Ahead != 1 || state.Status.Staged != 0 || state.Status.Modified != 0 {
		t.Fatalf("commit included unstaged files or lost branch status: %+v", state.Status)
	}
	if got := strings.TrimSpace(runGitFixture(t, git, checkout, "status", "--short", "--", "README.md")); got != "M README.md" {
		t.Fatalf("commit or stage changed out-of-scope documentation: %q", got)
	}
	mainRevision := state.Status.Revision
	projectGitState(t, api, base, gitActionRequest{Action: "push"}, 200)
	if got := strings.TrimSpace(runGitFixture(t, git, bare, "rev-parse", "refs/heads/main")); got != mainRevision {
		t.Fatal("push did not update the disposable remote")
	}
	w = projectCall(t, api, "POST", base+"/git/actions", gitActionRequest{Action: "pull"}, 409)
	if !strings.Contains(w.Body.String(), "local changes") {
		t.Fatal("pull did not refuse a dirty working tree")
	}
	runGitFixture(t, git, checkout, "restore", "--", "README.md")

	runGitFixture(t, git, seed, "pull", "--ff-only", bare, "main")
	writeGitFixture(t, filepath.Join(seed, "models", "System.sysml"), []byte("package RemoteChange;\n"))
	runGitFixture(t, git, seed, "add", "models/System.sysml")
	runGitFixture(t, git, seed, "commit", "-m", "Remote model change")
	runGitFixture(t, git, seed, "push", bare, "main")
	state = projectGitState(t, api, base, gitActionRequest{Action: "fetch"}, 200)
	if state.Status.Behind == nil || *state.Status.Behind != 1 {
		t.Fatalf("fetch did not update ahead/behind: %+v", state.Status)
	}
	projectGitState(t, api, base, gitActionRequest{Action: "pull"}, 200)
	if got, err := os.ReadFile(model); err != nil || string(got) != "package RemoteChange;\n" {
		t.Fatalf("fast-forward did not update authoritative model: %s (%v)", got, err)
	}

	runGitFixture(t, git, seed, "branch", "topic")
	runGitFixture(t, git, seed, "push", bare, "topic")
	projectGitState(t, api, base, gitActionRequest{Action: "fetch"}, 200)
	state = projectGitState(t, api, base, gitActionRequest{Action: "switch", Branch: "origin/topic"}, 200)
	if state.Status.Branch != "topic" || state.Status.Upstream != "origin/topic" {
		t.Fatalf("remote branch selection did not create its tracked local branch: %+v", state.Status)
	}
	runGitFixture(t, git, checkout, "checkout", "-b", "local-design")
	state = projectGitState(t, api, base, gitActionRequest{}, 200)
	if !state.CanPublish {
		t.Fatalf("new local branch could not be published: %+v", state)
	}
	state = projectGitState(t, api, base, gitActionRequest{Action: "publish"}, 200)
	if state.Status.Upstream != "origin/local-design" || state.CanPublish {
		t.Fatalf("first push did not record upstream: %+v", state.Status)
	}
	projectGitState(t, api, base, gitActionRequest{Action: "switch", Branch: "main"}, 200)

	writeGitFixture(t, model, []byte("package DivergedLocal;\n"))
	projectGitState(t, api, base, gitActionRequest{Action: "stage-model"}, 200)
	state = projectGitState(t, api, base, gitActionRequest{Action: "commit", Message: "Local branch change"}, 200)
	localRevision := state.Status.Revision
	writeGitFixture(t, filepath.Join(seed, "models", "System.sysml"), []byte("package DivergedRemote;\n"))
	runGitFixture(t, git, seed, "add", "models/System.sysml")
	runGitFixture(t, git, seed, "commit", "-m", "Independent remote branch change")
	runGitFixture(t, git, seed, "push", bare, "main")
	w = projectCall(t, api, "POST", base+"/git/actions", gitActionRequest{Action: "push"}, 409)
	if !strings.Contains(w.Body.String(), "remote rejected") {
		t.Fatalf("push rejection did not report external recovery: %s", w.Body)
	}
	w = projectCall(t, api, "POST", base+"/git/actions", gitActionRequest{Action: "pull"}, 409)
	if !strings.Contains(w.Body.String(), "diverg") {
		t.Fatalf("divergent pull did not report recovery: %s", w.Body)
	}
	state = projectGitState(t, api, base, gitActionRequest{}, 200)
	got, err := os.ReadFile(model)
	if err != nil || string(got) != "package DivergedLocal;\n" || state.Status.Revision != localRevision ||
		state.Status.Ahead == nil || *state.Status.Ahead != 1 || state.Status.Behind == nil || *state.Status.Behind != 1 {
		t.Fatalf("failed synchronization changed checkout state: %s (%v), %+v", got, err, state.Status)
	}
	reopened := New(app.workspace)
	state = projectGitState(t, reopened.Handler(), base, gitActionRequest{}, 200)
	if state.Status.Revision != localRevision || state.ModelRoot != "models" || reopened.workspace != app.workspace {
		t.Fatalf("clone identity or model root was not retained: %+v", state)
	}
	w = projectCall(t, reopened.Handler(), "GET", base+"/export", nil, 200)
	bundle, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range bundle.File {
		if !projects.Included(file.Name) || strings.Contains(file.Name, cloneCheckout) {
			t.Fatalf("managed clone exported private checkout metadata: %s", file.Name)
		}
	}
	imported := projectUpload(t, reopened.Handler(), w.Body.Bytes(), "Exported plant snapshot", 201)
	if imported.Origin.Kind != "git" || imported.ID == info.ID {
		t.Fatal("clone export did not reopen as an ordinary independent snapshot")
	}
	projectCall(t, reopened.Handler(), "GET", "http://localhost/api/projects/"+imported.ID+"/git-status", nil, 404)
}

func setupGitTest(t *testing.T) string {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, "config"))
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, "cache"))
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("SKYVIEW_GIT_CA_FILE", "")
	t.Setenv("SKYVIEW_GIT_CREDENTIAL_HELPER", "")
	return git
}

func initGitFixture(t *testing.T, git, seed string) {
	t.Helper()
	runGitFixture(t, git, seed, "init", "-b", "main")
	if err := os.Mkdir(filepath.Join(seed, "models"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeGitFixture(t, filepath.Join(seed, "models", "System.sysml"), []byte("package Plant;\n"))
	writeGitFixture(t, filepath.Join(seed, "README.md"), []byte("Plant repository\n"))
	runGitFixture(t, git, seed, "add", "--", ".")
	runGitFixture(t, git, seed, "commit", "-m", "Initial")
}

func runGitFixture(t *testing.T, git, directory string, args ...string) string {
	t.Helper()
	args = append([]string{"-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid",
		"-c", "commit.gpgsign=false", "-c", "core.hooksPath=" + os.DevNull}, args...)
	cmd := exec.CommandContext(t.Context(), git, args...)
	cmd.Dir = directory
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v: %s", args, err, output)
	}
	return string(output)
}

func writeGitFixture(t *testing.T, file string, contents []byte) {
	t.Helper()
	if err := os.WriteFile(file, contents, 0o600); err != nil {
		t.Fatal(err)
	}
}

func projectGitState(t *testing.T, api http.Handler, base string, request gitActionRequest, code int) gitProjectState {
	t.Helper()
	method, endpoint := "GET", base+"/git-status"
	var body any
	if request.Action != "" {
		method, endpoint, body = "POST", base+"/git/actions", request
	}
	w := projectCall(t, api, method, endpoint, body, code)
	var state gitProjectState
	if err := json.Unmarshal(w.Body.Bytes(), &state); err != nil {
		t.Fatalf("invalid Git state: %v (%s)", err, w.Body)
	}
	return state
}

func listGitProjects(t *testing.T, s *Server) []projects.Info {
	t.Helper()
	list, err := projects.List(s.projectRoot())
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestStandaloneGitRejectsCheckoutCommands(t *testing.T) {
	git := setupGitTest(t)
	root := t.TempDir()
	initGitFixture(t, git, root)
	app := New(t.TempDir())
	if err := app.ConfigureProject("plant", root); err != nil {
		t.Fatal(err)
	}
	const base = "http://localhost/api/projects/local-plant"
	api := app.Handler()
	runGitFixture(t, git, root, "config", "credential.helper", "!exit 15")
	state := projectGitState(t, api, base, gitActionRequest{}, 200)
	if state.Writable || state.WriteBlocked == "" {
		t.Fatal("checkout-defined helper did not disable writing")
	}
	projectCall(t, api, "POST", base+"/git/actions", gitActionRequest{Action: "fetch"}, 409)
	for _, invalid := range []string{"file:///tmp/remote", "ext::false", "https://secret@plant.invalid/project.git",
		"https://plant.invalid/project.git?token=secret", "ssh://user:secret@plant.invalid/project.git"} {
		projectCall(t, api, "POST", "http://localhost/api/projects/git/clone", gitCloneRequest{Name: "Invalid", Repository: invalid}, 400)
	}
	hosted := app.handler("multi-user", "fixture")
	projectCall(t, hosted, "POST", base+"/git/actions", gitActionRequest{Action: "fetch"}, 404)
	projectCall(t, hosted, "POST", "http://localhost/api/projects/git/clone", gitCloneRequest{}, 404)
	crossOrigin := httptest.NewRequest("POST", base+"/git/actions", strings.NewReader(`{"action":"stage-model"}`))
	crossOrigin.RemoteAddr = "127.0.0.1:1234"
	crossOrigin.Header.Set("Origin", "https://unrelated.invalid")
	w := httptest.NewRecorder()
	api.ServeHTTP(w, crossOrigin)
	if w.Code != http.StatusForbidden {
		t.Fatalf("cross-origin Git write returned %d (%s)", w.Code, w.Body)
	}
}
