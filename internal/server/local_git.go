package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

var gitStatusSlots = make(chan struct{}, 2)

type localGitStatus struct {
	Branch    string `json:"branch"`
	Revision  string `json:"revision,omitempty"`
	Upstream  string `json:"upstream,omitempty"`
	Ahead     *int   `json:"ahead,omitempty"`
	Behind    *int   `json:"behind,omitempty"`
	Staged    int    `json:"staged"`
	Modified  int    `json:"modified"`
	Untracked int    `json:"untracked"`
	Conflicts int    `json:"conflicts"`
}

func (s *Server) handleLocalGitStatus(w http.ResponseWriter, r *http.Request) {
	if !localRequest(r) {
		writeError(w, 403, "Open this standalone SkyView instance from its local address", nil)
		return
	}
	project, info, err := s.project(r.PathValue("project"))
	if err != nil || (info.Origin.Kind != "local" && info.Origin.Kind != "local-folder") {
		writeError(w, 404, "Git status is available for local checkouts", nil)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	directory := project.projectDirectory()
	metadata, err := directory.Stat(".git")
	if err != nil || !metadata.IsDir() {
		writeJSON(w, 200, map[string]any{"status": nil})
		return
	}
	// Only the selected checkout root is passed to Git, never a request path or portable import.
	resolved, err := filepath.EvalSymlinks(directory.Path)
	if err != nil || resolved != directory.Path {
		writeError(w, 409, "The local folder changed. Reopen it before checking Git status.", nil)
		return
	}
	select {
	case gitStatusSlots <- struct{}{}:
		defer func() { <-gitStatusSlots }()
	default:
		writeError(w, 429, "Git status is busy; try again shortly", nil)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	status, err := readLocalGitStatus(ctx, directory.Path)
	if err != nil {
		writeError(w, 503, err.Error(), nil)
		return
	}
	writeJSON(w, 200, map[string]any{"status": status})
}

func readLocalGitStatus(ctx context.Context, directory string) (localGitStatus, error) {
	git, err := exec.LookPath("git")
	if err != nil {
		return localGitStatus{}, fmt.Errorf("Install Git on the SkyView server to see repository status")
	}
	// Status can run external clean filters. In that case the terminal's own Git
	// workflow remains authoritative, and SkyView does not launch the filters.
	filters, err := boundedGitRead(ctx, git, directory, "config", "--includes", "--name-only", "--get-regexp", `^filter\.`)
	if err == nil && len(filters) != 0 {
		return localGitStatus{}, fmt.Errorf("This repository uses Git filters. Run git status in its terminal.")
	}
	var exited *exec.ExitError
	if err != nil && (!errors.As(err, &exited) || exited.ExitCode() != 1) {
		return localGitStatus{}, fmt.Errorf("Git could not read this checkout")
	}
	data, err := boundedGitRead(ctx, git, directory, "status", "--porcelain=v2", "--branch", "--ahead-behind", "--no-renames", "--ignore-submodules=all", "-z")
	if err != nil {
		return localGitStatus{}, fmt.Errorf("Git could not read this checkout. Run git status in its terminal for details.")
	}
	return parseLocalGitStatus(string(data)), nil
}

func boundedGitRead(ctx context.Context, git, directory string, args ...string) ([]byte, error) {
	settings := []string{"--no-optional-locks", "-c", "core.fsmonitor=false", "-c", "core.hooksPath=" + os.DevNull,
		"--git-dir=" + filepath.Join(directory, ".git"), "--work-tree=" + directory}
	cmd := exec.CommandContext(ctx, git, append(settings, args...)...)
	cmd.Dir = directory
	for _, entry := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(entry), "GIT_") {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	cmd.Env = append(cmd.Env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+os.DevNull,
		"GIT_TERMINAL_PROMPT=0", "GIT_NO_LAZY_FETCH=1", "GIT_ALLOW_PROTOCOL=")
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
		case strings.HasPrefix(entry, "1 ") && len(entry) >= 4:
			if entry[2] != '.' {
				status.Staged++
			}
			if entry[3] != '.' {
				status.Modified++
			}
		}
	}
	return status
}
