package server

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

type localGitStatus struct {
	Branch            string             `json:"branch"`
	Revision          string             `json:"revision,omitempty"`
	Upstream          string             `json:"upstream,omitempty"`
	Ahead             *int               `json:"ahead,omitempty"`
	Behind            *int               `json:"behind,omitempty"`
	Staged            int                `json:"staged"`
	Modified          int                `json:"modified"`
	Untracked         int                `json:"untracked"`
	Conflicts         int                `json:"conflicts"`
	IgnoredModelFiles []ignoredModelFile `json:"ignoredModelFiles,omitempty"`
	branches          []string
	remotes           []string
	staged            []string
	changed           []string
}

func readGitMetadataStatus(ctx context.Context, git string, checkout *gitCheckout, metadata, common *os.Root, modelStatus bool) (localGitStatus, error) {
	snapshot, err := os.MkdirTemp("", "skyview-git-")
	if err != nil {
		return localGitStatus{}, fmt.Errorf("Git status could not create temporary storage")
	}
	defer os.RemoveAll(snapshot)
	if err := prepareGitStatus(ctx, git, metadata, common, snapshot); err != nil {
		return localGitStatus{}, err
	}

	for _, name := range []string{"objects/info/alternates", "objects/info/http-alternates"} {
		if _, err := checkout.common.Stat(name); !os.IsNotExist(err) {
			return localGitStatus{}, fmt.Errorf("Git status does not follow alternate object stores")
		}
	}
	objects, err := checkout.common.Stat("objects")
	if err != nil || !objects.IsDir() {
		return localGitStatus{}, fmt.Errorf("Git objects could not be opened")
	}
	// Git reads the copied metadata even when running from the selected model
	// directory. A fixed pathspec then limits status to that directory.
	args := []string{"--no-optional-locks", "-c", "core.fsmonitor=false",
		"-c", "core.hooksPath=" + os.DevNull, "-c", "core.attributesFile=" + os.DevNull, "-c", "core.excludesFile=" + os.DevNull,
		"status", "--porcelain=v2", "--branch", "--ahead-behind", "--no-renames", "--ignore-submodules=all", "--untracked-files=all", "-z"}
	statusDir := snapshot
	var modelDir *os.Root
	if modelStatus && checkout.modelRoot != "." {
		modelDir, err = checkout.tree.OpenDirectory(checkout.modelRoot)
		if err != nil {
			return localGitStatus{}, errGitStatusChanged
		}
		defer modelDir.Close()
		statusDir = modelDir.Name()
		args = append(args, "--", ".")
	}
	cmd := exec.CommandContext(ctx, git, args...)
	env := []string{
		"GIT_DIR=" + snapshot,
		"GIT_WORK_TREE=" + checkout.tree.Path,
		"GIT_OBJECT_DIRECTORY=" + filepath.Join(checkout.common.Path, "objects"),
	}
	data, err := boundedGitRead(cmd, statusDir, env)
	if err != nil {
		return localGitStatus{}, fmt.Errorf("Git could not read this checkout. Run git status in its terminal for details.")
	}
	if modelDir != nil {
		scanned, scanErr := modelDir.Stat(".")
		current, currentErr := checkout.tree.Stat(checkout.modelRoot)
		if scanErr != nil || currentErr != nil || !os.SameFile(scanned, current) {
			return localGitStatus{}, errGitStatusChanged
		}
	}
	status := parseLocalGitStatus(string(data))
	cmd = exec.CommandContext(ctx, git, "for-each-ref", "--format=%(refname)%00%(symref)", "refs/heads", "refs/remotes")
	refs, err := boundedGitRead(cmd, snapshot, env)
	if err != nil {
		return localGitStatus{}, fmt.Errorf("Git could not read local branches")
	}
	for row := range strings.SplitSeq(string(refs), "\n") {
		ref, symbolic, _ := strings.Cut(row, "\x00")
		if symbolic != "" {
			continue
		}
		if branch, found := strings.CutPrefix(ref, "refs/heads/"); found && validGitBranch(branch) {
			status.branches = append(status.branches, branch)
		}
		if branch, found := strings.CutPrefix(ref, "refs/remotes/"); found && validGitBranch(branch) {
			status.remotes = append(status.remotes, branch)
		}
	}
	if status.Revision == "" && validGitBranch(status.Branch) {
		status.branches = append(status.branches, status.Branch)
	}
	status.IgnoredModelFiles = readIgnoredModelFiles(ctx, git, checkout, env)
	return status, nil
}

func boundedGitRead(cmd *exec.Cmd, directory string, env []string) ([]byte, error) {
	cmd.Dir = directory
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(entry), "GIT_") {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_ATTR_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=")
	cmd.Env = append(cmd.Env, env...)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	const limit = 1 << 20
	data, err := io.ReadAll(io.LimitReader(pipe, limit+1))
	if err != nil || len(data) > limit {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, fmt.Errorf("Git status exceeded its read limit")
	}
	if err := cmd.Wait(); err != nil {
		return nil, err
	}
	return data, nil
}

func parseLocalGitStatus(data string) localGitStatus {
	var status localGitStatus
	for entry := range strings.SplitSeq(data, "\x00") {
		switch {
		case strings.HasPrefix(entry, "# branch.head "):
			status.Branch = strings.TrimPrefix(entry, "# branch.head ")
		case strings.HasPrefix(entry, "# branch.oid ") && !strings.HasSuffix(entry, "(initial)"):
			status.Revision = strings.TrimPrefix(entry, "# branch.oid ")
		case strings.HasPrefix(entry, "# branch.upstream "):
			status.Upstream = strings.TrimPrefix(entry, "# branch.upstream ")
		case strings.HasPrefix(entry, "# branch.ab "):
			parts := strings.Fields(strings.TrimPrefix(entry, "# branch.ab "))
			if len(parts) == 2 {
				ahead, a := strconv.Atoi(strings.TrimPrefix(parts[0], "+"))
				behind, b := strconv.Atoi(strings.TrimPrefix(parts[1], "-"))
				if a == nil && b == nil {
					status.Ahead, status.Behind = &ahead, &behind
				}
			}
		case strings.HasPrefix(entry, "u "):
			status.Conflicts++
		case strings.HasPrefix(entry, "? "):
			status.Untracked++
			status.changed = append(status.changed, entry[2:])
		case strings.HasPrefix(entry, "1 ") && len(entry) >= 4:
			fields := strings.SplitN(entry, " ", 9)
			if len(fields) != 9 {
				continue
			}
			if entry[2] != '.' {
				status.Staged++
				status.staged = append(status.staged, fields[8])
			}
			if entry[3] != '.' {
				status.Modified++
				status.changed = append(status.changed, fields[8])
			}
		}
	}
	return status
}
