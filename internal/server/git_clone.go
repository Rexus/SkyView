package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/Rexus/SkyView/internal/projects"
)

type gitCloneRequest struct {
	Name        string `json:"name"`
	Repository  string `json:"repository"`
	Ref         string `json:"ref"`
	Directory   string `json:"directory"`
	WorkspaceID string `json:"workspaceId"`
}

func (s *Server) handleGitClone(w http.ResponseWriter, r *http.Request) {
	var request gitCloneRequest
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, 400, err.Error(), nil)
		return
	}
	request.Name = strings.TrimSpace(request.Name)
	request.Repository = strings.TrimSpace(request.Repository)
	request.Ref = strings.TrimSpace(request.Ref)
	request.Directory = strings.TrimSpace(request.Directory)
	if request.Directory == "" {
		request.Directory = "."
	}
	remote, err := parseGitRemote(request.Repository)
	if err != nil {
		writeError(w, 400, err.Error(), nil)
		return
	}
	if request.Name == "" || len(request.Name) > 120 || request.Ref != "" && !validGitBranch(request.Ref) ||
		request.Directory != "." && !validGitModelRoot(request.Directory) {
		writeError(w, 400, "Provide a project name, an optional Git branch, and a model root relative to the checkout.", nil)
		return
	}
	git, err := exec.LookPath("git")
	if err != nil {
		writeError(w, 503, "Install Git on the SkyView server before cloning.", nil)
		return
	}
	s.catalogMu.Lock()
	valid := s.checkWorkspace(w, request.WorkspaceID)
	s.catalogMu.Unlock()
	if !valid {
		return
	}
	select {
	case gitActionSlot <- struct{}{}:
		defer func() { <-gitActionSlot }()
	default:
		writeError(w, 429, "Another Git action is in progress. Try again shortly.", nil)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	if err := os.MkdirAll(s.projectRoot(), 0o755); err != nil {
		writeError(w, 500, "Could not prepare the managed clone workspace.", nil)
		return
	}
	catalog, err := os.OpenRoot(s.projectRoot())
	if err != nil {
		writeError(w, 500, "Could not open the managed clone workspace.", nil)
		return
	}
	defer catalog.Close()
	suffix := strings.ToLower(rand.Text())
	stage, id := ".clone-"+suffix, "project-"+suffix
	if err := catalog.MkdirAll(stage+"/.skyview", 0o700); err != nil {
		writeError(w, 500, "Could not prepare checkout staging.", nil)
		return
	}
	defer catalog.RemoveAll(stage)
	manifest, err := buildGitClone(ctx, git, catalog, stage, request, remote)
	if err != nil {
		writeError(w, 409, err.Error(), nil)
		return
	}

	s.catalogMu.Lock()
	defer s.catalogMu.Unlock()
	if !s.checkWorkspace(w, request.WorkspaceID) {
		return
	}
	if _, err := catalog.Lstat(id); !os.IsNotExist(err) {
		writeError(w, 409, "That project identifier is already in use.", nil)
		return
	}
	if err := catalog.Rename(stage, id); err != nil {
		writeError(w, 500, "Could not publish the managed clone.", nil)
		return
	}
	s.wakeSourceIndex()
	writeJSON(w, 201, projects.Info{ID: id, Manifest: manifest})
}

func buildGitClone(ctx context.Context, git string, catalog *os.Root, stage string, request gitCloneRequest, remote gitRemote) (projects.Manifest, error) {
	runner := gitCommand{binary: git, directory: filepath.Join(catalog.Name(), stage)}
	args := []string{"clone", "--no-recurse-submodules", "--no-tags", "--no-local", "--template=", "--origin=origin"}
	if request.Ref != "" {
		args = append(args, "--branch", request.Ref)
	}
	args = append(args, "--", remote.url, cloneCheckout)
	var empty projects.Manifest
	if err := runGitCommand(ctx, runner, true, "Git could not clone the repository. Check the URL, branch and network access.", args...); err != nil {
		return empty, err
	}
	staging := projects.Directory{Path: runner.directory, Root: catalog, Child: stage}
	modelDirectory := cloneCheckout
	if request.Directory != "." {
		modelDirectory += "/" + request.Directory
	}
	model, err := staging.OpenDirectory(modelDirectory)
	if err != nil {
		return empty, fmt.Errorf("the selected branch does not have that model root")
	}
	defer model.Close()
	if err := ensureCloneModel(ctx, model); err != nil {
		return empty, err
	}
	managed := filepath.Join(staging.Path, filepath.FromSlash(cloneCheckout))
	checkout, err := findGitCheckout(projects.Directory{Path: model.Name()}, managed)
	if err != nil || checkout == nil {
		return empty, fmt.Errorf("Git did not produce a usable checkout")
	}
	status, err := checkout.readStatus(ctx, git)
	if err != nil || !validGitBranch(status.Branch) || status.Revision == "" {
		return empty, fmt.Errorf("choose a named branch containing a SysML model")
	}
	manifest := projects.Manifest{Version: 1, Name: request.Name, WorkspaceID: request.WorkspaceID,
		Origin: projects.Origin{Kind: gitCloneOrigin, Repository: remote.display, Ref: status.Branch, Commit: status.Revision, Directory: request.Directory}}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err == nil {
		err = staging.WriteFile(projects.ManifestName, append(data, '\n'), 0o600, 0o700)
	}
	if err == nil {
		err = staging.WriteFile(cloneMarker, []byte("skyview git clone\n"), 0o600, 0o700)
	}
	if err != nil {
		return empty, fmt.Errorf("could not save the managed clone registration")
	}
	return manifest, nil
}

func ensureCloneModel(ctx context.Context, model *os.Root) error {
	found := false
	err := fs.WalkDir(model.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if name != "." && (strings.HasPrefix(entry.Name(), ".") || entry.Name() == "node_modules") {
				return fs.SkipDir
			}
			return nil
		}
		if entry.Type().IsRegular() && projects.ModelPath(name) {
			found = true
			return fs.SkipAll
		}
		return nil
	})
	if err != nil || !found {
		return fmt.Errorf("the selected model root does not contain a readable SysML file")
	}
	return nil
}
