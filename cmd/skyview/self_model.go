package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Rexus/SkyView/internal/projects"
)

func openArchitectureCheckout(explicit string) (*os.Root, error) {
	checkout, err := architectureCheckoutPath(explicit)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(checkout)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	marker, err := root.Lstat(".git")
	if err != nil || (!marker.IsDir() && !marker.Mode().IsRegular()) {
		return nil, fmt.Errorf("%s is not a Git checkout", checkout)
	}
	directory := projects.Directory{Root: root, Child: "."}
	module, err := directory.ReadFile("go.mod", 64<<10)
	line, _, _ := strings.Cut(string(module), "\n")
	if err != nil || strings.TrimSpace(line) != "module github.com/Rexus/SkyView" {
		return nil, fmt.Errorf("%s is not a SkyView checkout", checkout)
	}
	architecture, err := directory.OpenDirectory("architecture")
	if err != nil {
		return nil, fmt.Errorf("open architecture directory in %s: %w", checkout, err)
	}
	return architecture, nil
}

func architectureCheckoutPath(explicit string) (string, error) {
	if explicit != "" {
		absolute, err := filepath.Abs(explicit)
		if err != nil {
			return "", err
		}
		if filepath.Base(absolute) != "architecture" {
			return "", fmt.Errorf("-self-model-path must name a SkyView checkout's architecture directory")
		}
		return filepath.EvalSymlinks(filepath.Dir(absolute))
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for dir := cwd; ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); !os.IsNotExist(err) {
			return dir, err
		}
		if filepath.Dir(dir) == dir {
			return "", fmt.Errorf("start from a SkyView Git checkout or specify -self-model-path")
		}
	}
}

func separateArchitectureWorkspace(workspace, architecture string) error {
	absolute, err := filepath.Abs(workspace)
	if err != nil {
		return err
	}
	// Resolve existing ancestors even if the workspace itself is new.
	for dir := absolute; ; dir = filepath.Dir(dir) {
		parent, err := filepath.EvalSymlinks(dir)
		if err == nil {
			suffix, err := filepath.Rel(dir, absolute)
			if err != nil {
				return err
			}
			relative, err := filepath.Rel(architecture, filepath.Join(parent, suffix))
			if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
				return fmt.Errorf("-workspace must be outside the architecture project")
			}
			return nil
		}
		if !os.IsNotExist(err) || filepath.Dir(dir) == dir {
			return err
		}
	}
}
