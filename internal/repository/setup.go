package repository

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/projects"
)

type SetupOptions struct {
	Template    string
	RootPackage string
	Name        string
	Adopt       bool
	Apply       bool
}

type SetupReport struct {
	Version int         `json:"version"`
	Mode    string      `json:"mode"`
	Applied bool        `json:"applied"`
	Files   []SetupFile `json:"files"`
}

type SetupFile struct {
	Path           string `json:"path"`
	Action         string `json:"action"`
	TemplateSHA256 string `json:"templateSHA256"`
}

// SetUp prepares a repository in an explicit local checkout. Apply only publishes
// new files. A failed publication may be retried without replacing prior files.
func SetUp(projectDir string, options SetupOptions) (*SetupReport, error) {
	files, mode, err := setupFiles(options)
	if err != nil {
		return nil, err
	}
	absolute, err := filepath.Abs(projectDir)
	if err != nil {
		return nil, err
	}
	leaf := filepath.Base(absolute)
	if !projects.Relative(leaf) {
		return nil, fmt.Errorf("select a project directory below an existing parent directory")
	}
	parentPath, err := filepath.EvalSymlinks(filepath.Dir(absolute))
	if err != nil {
		return nil, err
	}
	for _, selection := range []string{absolute, filepath.Join(parentPath, leaf)} {
		for _, part := range strings.Split(filepath.ToSlash(selection), "/") {
			if strings.EqualFold(part, ".git") {
				return nil, fmt.Errorf("select a project directory outside Git metadata")
			}
		}
	}
	parent, err := os.OpenRoot(parentPath)
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	if err := checkSpelling(parent.FS(), leaf); err != nil {
		return nil, err
	}
	selection := projects.Directory{Root: parent, Child: leaf}
	root, err := selection.Open()
	if err != nil && (!errors.Is(err, os.ErrNotExist) || options.Adopt) {
		return nil, err
	}
	if root != nil {
		defer root.Close()
	} else if options.Apply {
		if err := parent.Mkdir(leaf, 0o755); err != nil {
			return nil, err
		}
		root, err = selection.Open()
		if err != nil {
			return nil, err
		}
		defer root.Close()
	}
	directory := projects.Directory{Root: root, Child: "."}
	if root != nil && !options.Adopt {
		if err := checkFreshProject(root.FS(), files); err != nil {
			return nil, err
		}
	}
	report := &SetupReport{Version: 1, Mode: mode}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		data := files[name]
		action := "create"
		if root != nil {
			action, err = plannedAction(directory, root.FS(), name, data, options.Adopt)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
		}
		report.Files = append(report.Files, SetupFile{Path: name, Action: action, TemplateSHA256: fmt.Sprintf("%x", sha256.Sum256(data))})
	}
	if options.Apply {
		selected, err := root.Stat(".")
		if err != nil {
			return report, err
		}
		var manifest *SetupFile
		for i := range report.Files {
			file := &report.Files[i]
			if file.Path == projects.ManifestName {
				manifest = file
				continue
			}
			if err := publishSetupFile(directory, file, files[file.Path]); err != nil {
				return report, err
			}
		}
		for _, file := range report.Files {
			if file.Path == projects.ManifestName {
				continue
			}
			action, err := plannedAction(directory, root.FS(), file.Path, files[file.Path], options.Adopt)
			if err != nil {
				return report, fmt.Errorf("verify %s: %w", file.Path, err)
			}
			if action == "create" || file.Action == "created" && action != "unchanged" {
				return report, fmt.Errorf("project file %s changed during repository setup", file.Path)
			}
		}
		// A new project becomes discoverable once its other files have been published.
		if manifest != nil {
			if err := publishSetupFile(directory, manifest, files[manifest.Path]); err != nil {
				return report, err
			}
		}
		current, err := parent.Lstat(leaf)
		if err != nil || !os.SameFile(selected, current) {
			return report, fmt.Errorf("selected project directory changed during repository setup")
		}
		report.Applied = true
	}
	return report, nil
}

func publishSetupFile(directory projects.Directory, file *SetupFile, data []byte) error {
	if file.Action != "create" {
		return nil
	}
	if err := directory.CreateFile(file.Path, data, 0o644, 0o755); err != nil {
		return fmt.Errorf("create %s: %w", file.Path, err)
	}
	file.Action = "created"
	return nil
}

func setupFiles(options SetupOptions) (map[string][]byte, string, error) {
	if options.Adopt {
		if options.Template != "" || options.RootPackage != "" || options.Name != "" {
			return nil, "", fmt.Errorf("adoption preserves the existing model and metadata: omit -template, -root-package and -name")
		}
		return guides(), "adopt", nil
	}
	if options.Template == "" {
		options.Template = "blank"
	}
	if options.RootPackage == "" {
		options.RootPackage = "System"
	}
	name := strings.TrimSpace(options.Name)
	if name == "" {
		name = options.RootPackage
	}
	if len(name) > 120 {
		return nil, "", fmt.Errorf("project name must be 1–120 characters")
	}
	files, view, err := NewProject(options.Template, options.RootPackage)
	if err != nil {
		return nil, "", err
	}
	metadata, err := json.MarshalIndent(projects.Manifest{Version: 1, Name: name, Origin: projects.Origin{Kind: "new"}, DefaultView: view}, "", "  ")
	if err != nil {
		return nil, "", err
	}
	files[projects.ManifestName] = append(metadata, '\n')
	return files, "new", nil
}

func checkFreshProject(root fs.FS, files map[string][]byte) error {
	directories := map[string]bool{".": true}
	for name := range files {
		for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
			directories[dir] = true
		}
	}
	return fs.WalkDir(root, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == ".git" {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() && directories[name] {
			return nil
		}
		if _, present := files[name]; present && entry.Type().IsRegular() {
			return nil
		}
		return fmt.Errorf("existing project path %q: use -adopt to add repository folders", name)
	})
}

func plannedAction(dir projects.Directory, root fs.FS, name string, data []byte, adopt bool) (string, error) {
	info, err := dir.Stat(name)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	if err := checkSpelling(root, name); err != nil {
		return "", err
	}
	if info == nil {
		return "create", nil
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("expected a regular file")
	}
	if info.Size() == int64(len(data)) {
		existing, err := dir.ReadFile(name, int64(len(data)))
		if err != nil {
			return "", err
		}
		if bytes.Equal(existing, data) {
			return "unchanged", nil
		}
	}
	if adopt {
		return "preserve", nil
	}
	return "", fmt.Errorf("existing content differs: use -adopt to add repository folders")
}

func checkSpelling(root fs.FS, name string) error {
	directory := "."
	for _, part := range strings.Split(name, "/") {
		entries, err := fs.ReadDir(root, directory)
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if entry.Name() != part && strings.EqualFold(entry.Name(), part) {
				return fmt.Errorf("project path %q conflicts with %q", name, path.Join(directory, entry.Name()))
			}
		}
		directory = path.Join(directory, part)
	}
	return nil
}
