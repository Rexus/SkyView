package server

import (
	"context"
	"errors"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/views"
)

func runGitAction(ctx context.Context, runner gitCommand, state gitProjectState, settings checkoutGitConfig, request gitActionRequest) error {
	status := state.Status
	if status.Conflicts != 0 && request.Action != "fetch" {
		return errors.New("Resolve the checkout conflicts in its terminal before making this change.")
	}
	switch request.Action {
	case "stage-model":
		return stageModelGitChanges(ctx, runner, status)
	case "commit":
		return commitGitChanges(ctx, runner, status, request.Message)
	case "switch":
		if err := cleanGitWorktree(status); err != nil {
			return err
		}
		return switchGitBranch(ctx, runner, status, request.Branch)
	}
	remote, ok := settings.remoteFor(status.Branch)
	if !ok || settings.remotes[remote].url == "" {
		return errors.New("Configure a supported HTTPS or SSH remote in the checkout terminal, then refresh Git status.")
	}
	if request.Action == "fetch" {
		return fetchGitBranches(ctx, runner, remote, "*")
	}
	if !validGitBranch(status.Branch) || status.Revision == "" {
		return errors.New("Choose a local Git branch with a commit before synchronizing.")
	}
	target := settings.target[status.Branch]
	if request.Action == "publish" {
		if !state.CanPublish {
			return errors.New("This branch already has an upstream. Use Push to update it.")
		}
		return pushGitBranch(ctx, runner, remote, status.Branch, "refs/heads/"+status.Branch, true)
	}
	short, ok := strings.CutPrefix(target, "refs/heads/")
	if !ok || !validGitBranch(short) || settings.upstream[status.Branch] != remote {
		return errors.New("Configure a branch upstream in the checkout terminal, or use Publish branch for a new remote branch.")
	}
	if request.Action == "push" {
		return pushGitBranch(ctx, runner, remote, status.Branch, target, false)
	}
	if err := cleanGitWorktree(status); err != nil {
		return err
	}
	if err := fetchGitBranches(ctx, runner, remote, short); err != nil {
		return err
	}
	ref := "refs/remotes/" + remote + "/" + short
	if err := checkGitModelTarget(ctx, runner, ref); err != nil {
		return err
	}
	return runGitCommand(ctx, runner, "Cannot fast-forward this branch. Review its upstream and resolve divergence in the checkout terminal.",
		gitOperation{kind: gitMerge, ref: ref})
}

func commitGitChanges(ctx context.Context, runner gitCommand, status *localGitStatus, message string) error {
	message = strings.TrimSpace(message)
	if message == "" || len(message) > 4000 || strings.ContainsRune(message, '\x00') {
		return errors.New("Enter a commit message of 1–4000 bytes.")
	}
	if status.Staged == 0 {
		return errors.New("Stage the model changes or select files in the checkout terminal before committing.")
	}
	for _, name := range status.staged {
		if _, ok := selectedGitModelFile(runner.checkout.modelRoot, name); !ok {
			return errors.New("The index includes changes outside the selected model root. Review and commit them in the checkout terminal.")
		}
	}
	runner.stdin = message + "\n"
	return runGitCommand(ctx, runner, "Git could not commit the staged changes. Check the index and identity in the checkout terminal.",
		gitOperation{kind: gitCommit})
}

func stageModelGitChanges(ctx context.Context, runner gitCommand, status *localGitStatus) error {
	var paths []string
	for _, name := range status.changed {
		model, ok := selectedGitModelFile(runner.checkout.modelRoot, name)
		if ok && stageableGitModelFile(model) {
			info, err := runner.checkout.tree.Stat(name)
			if errors.Is(err, os.ErrNotExist) || (err == nil && info.Mode().IsRegular()) {
				paths = append(paths, name)
			}
		}
	}
	if len(paths) == 0 {
		return errors.New("No unstaged model or saved view changes were found in this model root.")
	}
	runner.stdin = strings.Join(paths, "\x00") + "\x00"
	return runGitCommand(ctx, runner, "Git could not stage these model changes. Check the checkout terminal.",
		gitOperation{kind: gitStageModels})
}

func selectedGitModelFile(modelRoot, name string) (string, bool) {
	if !projects.Relative(name) {
		return "", false
	}
	if modelRoot != "." {
		return strings.CutPrefix(name, modelRoot+"/")
	}
	return name, true
}

func stageableGitModelFile(name string) bool {
	if !projects.Included(name) {
		return false
	}
	switch path.Base(name) {
	case projects.ManifestName, projects.LegacyManifestName, projects.MethodologyFile, views.PaletteName, views.LegacyPaletteName:
		return true
	}
	return strings.HasSuffix(name, ".sysml") || strings.HasSuffix(name, ".kerml") ||
		strings.HasSuffix(name, ".views.json") || strings.HasPrefix(name, ".skyview/layouts/")
}

func switchGitBranch(ctx context.Context, runner gitCommand, status *localGitStatus, branch string) error {
	if !validGitBranch(branch) {
		return errors.New("Choose an existing Git branch.")
	}
	if status.Branch == branch {
		return nil
	}
	const failure = "Git could not switch branches. Check whether the branch is already open in another worktree."
	if slices.Contains(status.branches, branch) {
		if err := checkGitModelTarget(ctx, runner, "refs/heads/"+branch); err != nil {
			return err
		}
		return runGitCommand(ctx, runner, failure, gitOperation{kind: gitCheckoutLocal, branch: branch})
	}
	_, short, ok := strings.Cut(branch, "/")
	if !ok || !validGitBranch(short) || !slices.Contains(status.remotes, branch) || slices.Contains(status.branches, short) {
		return errors.New("Choose an existing local branch or a remote branch with a new local name.")
	}
	ref := "refs/remotes/" + branch
	if err := checkGitModelTarget(ctx, runner, ref); err != nil {
		return err
	}
	return runGitCommand(ctx, runner, failure, gitOperation{kind: gitCheckoutRemote, branch: short, ref: ref})
}

func cleanGitWorktree(status *localGitStatus) error {
	if status.Staged+status.Modified+status.Untracked+status.Conflicts != 0 {
		return errors.New("This checkout has local changes. Commit them or set them aside in its terminal before pulling or switching branches.")
	}
	return nil
}

func checkGitModelTarget(ctx context.Context, runner gitCommand, ref string) error {
	modelRoot := runner.checkout.modelRoot
	if modelRoot == "." {
		return nil
	}
	objectType, _, err := runner.run(ctx, gitOperation{kind: gitInspectTree, ref: ref, modelRoot: modelRoot})
	if err != nil || strings.TrimSpace(string(objectType)) != "tree" {
		return errors.New("The destination does not contain this model root. Open its model folder separately, or choose another branch.")
	}
	return nil
}

func fetchGitBranches(ctx context.Context, runner gitCommand, remote, branch string) error {
	return runGitCommand(ctx, runner, "Git could not reach the remote. Check the repository URL, connection and credentials.",
		gitOperation{kind: gitFetch, remote: remote, branch: branch})
}

func pushGitBranch(ctx context.Context, runner gitCommand, remote, branch, target string, publish bool) error {
	return runGitCommand(ctx, runner, "Git could not push this branch. Check credentials, branch protection and the remote checkout status.",
		gitOperation{kind: gitPush, remote: remote, branch: branch, ref: target, publish: publish})
}

func runGitCommand(ctx context.Context, runner gitCommand, message string, operation gitOperation) error {
	if _, stderr, err := runner.run(ctx, operation); err != nil {
		// Git can include a remote URL, credentials or sensitive paths in its output.
		// Classify a limited set of failures without forwarding subprocess text.
		if strings.HasPrefix(err.Error(), "SKYVIEW_GIT_") || strings.HasPrefix(err.Error(), "unsupported SKYVIEW_GIT_") ||
			strings.HasPrefix(err.Error(), "Git configuration changed") {
			return err
		}
		return gitOperationError(ctx, stderr, message)
	}
	return nil
}
