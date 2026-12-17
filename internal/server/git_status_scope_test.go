package server

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/projects"
)

func TestLocalGitStatusScopesDisplayAndKeepsFullPreflight(t *testing.T) {
	git := setupGitTest(t)
	root := t.TempDir()
	const model = "architecture/model[set]"
	const source = model + "/System.sysml"
	const outside = "architecture/models/Other.sysml"
	write := func(name, contents string) {
		t.Helper()
		if err := projects.WriteFile(root, name, []byte(contents), 0o644, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) string {
		t.Helper()
		return runGitFixture(t, git, root, args...)
	}
	run("init", "-b", "main")
	write(source, "package Selected;\n")
	write(outside, "package Other;\n")
	run("add", "--", ".")
	run("commit", "-m", "Initial")
	run("branch", "topic")
	revision := strings.TrimSpace(run("rev-parse", "HEAD"))
	run("config", "remote.origin.url", "https://example.invalid/team/project.git")
	run("config", "remote.origin.fetch", "+refs/heads/*:refs/remotes/origin/*")
	run("config", "branch.main.remote", "origin")
	run("config", "branch.main.merge", "refs/heads/main")
	run("update-ref", "refs/remotes/origin/main", "HEAD")
	write(source, "package SelectedChanged;\n")
	write(outside, "package OtherChanged;\n")
	write(model+"/New.sysml", "package New;\n")
	write("Outside.txt", "untracked outside the model\n")
	run("add", "--", outside)

	app := New(t.TempDir())
	if err := app.ConfigureProjectRoot("engineering", root); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		app.localRoots["engineering"].Root.Close()
		app.localStateRoot.Close()
	})
	if err := app.LoadLocalFolders(); err != nil {
		t.Fatal(err)
	}
	api := app.Handler()
	registered := projectCall(t, api, "POST", "http://localhost/api/projects/local",
		localFolderRecord{Root: "engineering", Path: model}, 201)
	var project projects.Info
	if err := json.Unmarshal(registered.Body.Bytes(), &project); err != nil {
		t.Fatal(err)
	}
	base := "http://localhost/api/projects/" + project.ID
	state := projectGitState(t, api, base, gitActionRequest{}, 200)
	if state.ModelRoot != model || state.StatusScope != "model" || state.Status == nil ||
		state.Status.Branch != "main" || state.Status.Revision != revision || state.Status.Upstream != "origin/main" ||
		state.Status.Ahead == nil || *state.Status.Ahead != 0 || state.Status.Behind == nil || *state.Status.Behind != 0 ||
		state.Status.Staged != 0 || state.Status.Modified != 1 || state.Status.Untracked != 1 {
		t.Fatalf("scope lost model changes or branch information: %+v (%+v)", state, state.Status)
	}
	state = projectGitState(t, api, base, gitActionRequest{Action: "stage-model"}, 200)
	if state.StatusScope != "model" || state.Status == nil || state.Status.Staged != 2 || state.Status.Modified != 0 || state.Status.Untracked != 0 {
		t.Fatalf("post-action status ignored model scope: %+v (%+v)", state, state.Status)
	}
	blocked := projectCall(t, api, "POST", base+"/git/actions", gitActionRequest{Action: "commit", Message: "Only selected model"}, 409)
	if !strings.Contains(blocked.Body.String(), "outside the selected model root") {
		t.Fatalf("commit did not report the staged outside path: %s", blocked.Body)
	}

	run("restore", "--source=HEAD", "--staged", "--worktree", "--", ":(top,literal)"+model)
	run("restore", "--staged", "--", outside)
	state = projectGitState(t, api, base, gitActionRequest{}, 200)
	if state.StatusScope != "model" || state.Status == nil || state.Status.Staged+state.Status.Modified+state.Status.Untracked+state.Status.Conflicts != 0 {
		t.Fatalf("outside edits made the selected model appear dirty: %+v (%+v)", state, state.Status)
	}
	for _, request := range []gitActionRequest{{Action: "switch", Branch: "topic"}, {Action: "pull"}} {
		blocked = projectCall(t, api, "POST", base+"/git/actions", request, 409)
		if !strings.Contains(blocked.Body.String(), "local changes") {
			t.Fatalf("%s did not refuse outside changes: %s", request.Action, blocked.Body)
		}
	}
}
