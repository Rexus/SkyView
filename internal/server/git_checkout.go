package server

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/Rexus/SkyView/internal/projects"
)

const (
	gitCloneOrigin = "git-clone"
	cloneCheckout  = ".skyview/checkout"
	cloneMarker    = ".skyview/git-clone"
)

type gitCheckout struct {
	tree      projects.Directory
	metadata  projects.Directory
	common    projects.Directory
	modelRoot string
}

func managedGitProject(root, modelRoot string) (projects.Directory, error) {
	stub := projects.Directory{Path: root}
	marker, err := stub.ReadFile(cloneMarker, 32)
	if err != nil || string(marker) != "skyview git clone\n" {
		return projects.Directory{}, fmt.Errorf("unavailable managed Git checkout")
	}
	if modelRoot != "" && modelRoot != "." && !validGitModelRoot(modelRoot) {
		return projects.Directory{}, fmt.Errorf("invalid clone model root")
	}
	folder := path.Join(cloneCheckout, modelRoot)
	dir, err := stub.OpenDirectory(folder)
	if err != nil {
		return projects.Directory{}, err
	}
	dir.Close()
	return projects.Directory{Path: filepath.Join(root, filepath.FromSlash(folder))}, nil
}

func validGitModelRoot(directory string) bool {
	if !projects.Relative(directory) {
		return false
	}
	for segment := range strings.SplitSeq(directory, "/") {
		if strings.HasPrefix(segment, ".") || segment == "node_modules" {
			return false
		}
	}
	return true
}

// Find the checkout above a model root only inside its approved location.
func findGitCheckout(directory projects.Directory, managed string) (*gitCheckout, error) {
	boundary := directory
	if managed != "" {
		boundary = projects.Directory{Path: managed, Child: "."}
	} else if directory.Root != nil {
		boundary = projects.Directory{Path: directory.Root.Name(), Root: directory.Root, Child: "."}
	}
	relative, err := filepath.Rel(boundary.Path, directory.Path)
	if err != nil || !insideGitBoundary(relative) {
		return nil, fmt.Errorf("the model root is outside its approved checkout location")
	}
	relative = filepath.ToSlash(relative)
	for location := relative; ; location = path.Dir(location) {
		tree := gitDirectoryAt(boundary, location)
		info, err := tree.Stat(".git")
		if err == nil {
			root, err := filepath.Rel(tree.Path, directory.Path)
			if err != nil || !insideGitBoundary(root) {
				return nil, fmt.Errorf("the model root is outside its checkout")
			}
			return checkoutMetadata(boundary, tree, filepath.ToSlash(root), info)
		}
		if !errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("Git metadata could not be opened safely")
		}
		if location == "." {
			return nil, nil
		}
	}
}

func gitDirectoryAt(boundary projects.Directory, name string) projects.Directory {
	return projects.Directory{
		Path: filepath.Join(boundary.Path, filepath.FromSlash(name)),
		Root: boundary.Root, Child: name,
	}
}

func insideGitBoundary(relative string) bool {
	return relative == "." || (relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) &&
		!filepath.IsAbs(relative) && projects.Relative(filepath.ToSlash(relative)))
}

func checkoutMetadata(boundary, tree projects.Directory, modelRoot string, info os.FileInfo) (*gitCheckout, error) {
	actual, err := filepath.EvalSymlinks(tree.Path)
	if err != nil || actual != tree.Path {
		return nil, fmt.Errorf("the checkout moved; reopen the project to use Git")
	}
	relative, err := filepath.Rel(boundary.Path, filepath.Join(tree.Path, ".git"))
	if err != nil || !insideGitBoundary(relative) {
		return nil, fmt.Errorf("Git metadata is outside the approved location")
	}
	if boundary.Root == nil {
		boundary = projects.Directory{Path: boundary.Path}
	}
	metadata := gitDirectoryAt(boundary, filepath.ToSlash(relative))
	common := metadata
	if !info.IsDir() {
		raw, err := tree.ReadFile(".git", 8<<10)
		pointer, found := strings.CutPrefix(strings.TrimSpace(string(raw)), "gitdir: ")
		if err != nil || !found {
			return nil, fmt.Errorf("this checkout does not have supported Git metadata")
		}
		metadata, err = gitMetadataTarget(boundary, tree.Path, pointer)
		if err != nil {
			return nil, err
		}
		raw, err = metadata.ReadFile("commondir", 8<<10)
		if err != nil {
			return nil, fmt.Errorf("only standard linked Git worktrees are supported")
		}
		common, err = gitMetadataTarget(boundary, metadata.Path, strings.TrimSpace(string(raw)))
		if err != nil {
			return nil, err
		}
		worktrees, err := filepath.Rel(filepath.Join(common.Path, "worktrees"), metadata.Path)
		if err != nil || worktrees == "." || !insideGitBoundary(worktrees) || strings.ContainsRune(worktrees, filepath.Separator) {
			return nil, fmt.Errorf("the linked Git worktree metadata is not in its common checkout")
		}
	}
	return &gitCheckout{tree: tree, metadata: metadata, common: common, modelRoot: modelRoot}, nil
}

func gitMetadataTarget(boundary projects.Directory, base, pointer string) (projects.Directory, error) {
	if pointer == "" || strings.ContainsAny(pointer, "\x00\r\n") {
		return projects.Directory{}, fmt.Errorf("invalid Git worktree metadata")
	}
	if !filepath.IsAbs(pointer) {
		pointer = filepath.Join(base, pointer)
	}
	relative, err := filepath.Rel(boundary.Path, pointer)
	if err != nil || !insideGitBoundary(relative) || relative == "." {
		return projects.Directory{}, fmt.Errorf("approve the common Git location to use this linked worktree")
	}
	directory := gitDirectoryAt(boundary, filepath.ToSlash(relative))
	resolved, err := filepath.EvalSymlinks(directory.Path)
	if err != nil || resolved != directory.Path {
		return projects.Directory{}, fmt.Errorf("Git worktree metadata could not be opened safely")
	}
	handle, err := directory.Open()
	if err != nil {
		return projects.Directory{}, fmt.Errorf("Git worktree metadata could not be opened")
	}
	handle.Close()
	return directory, nil
}

func (checkout *gitCheckout) readStatus(ctx context.Context, git string, modelStatus bool) (localGitStatus, error) {
	tree, err := checkout.metadata.Open()
	if err != nil {
		return localGitStatus{}, fmt.Errorf("Git metadata could not be opened")
	}
	defer tree.Close()
	common, err := checkout.common.Open()
	if err != nil {
		return localGitStatus{}, fmt.Errorf("Git common metadata could not be opened")
	}
	defer common.Close()
	return readGitMetadataStatus(ctx, git, checkout, tree, common, modelStatus)
}
