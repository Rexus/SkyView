// Package projects owns portable project directories and snapshot imports.
package projects

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Relative accepts portable slash-separated paths, never a machine-local path.
func Relative(name string) bool {
	if !utf8.ValidString(name) || name == "" || len(name) > 1024 || strings.ContainsAny(name, "\\:\x00") || path.Clean(name) != name || strings.HasPrefix(name, "/") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if part == "." || part == ".." || part == "" || strings.TrimRight(part, " .") != part {
			return false
		}
		stem := strings.ToUpper(strings.SplitN(part, ".", 2)[0])
		if stem == "CON" || stem == "PRN" || stem == "AUX" || stem == "NUL" ||
			(len(stem) == 4 && (strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT")) && stem[3] >= '1' && stem[3] <= '9') {
			return false
		}
		for _, r := range part {
			if unicode.IsControl(r) || strings.ContainsRune(`<>"|?*`, r) {
				return false
			}
		}
	}
	return true
}

// Resolve returns a path for callers that may create it. Validate existing
// components inside the trusted root and allow missing files and directories.
func Resolve(root, name string) (string, error) {
	return (Directory{Path: root}).Resolve(name)
}

func (d Directory) Resolve(name string) (string, error) {
	if !Relative(name) {
		return "", fmt.Errorf("invalid project-relative path %q", name)
	}
	dir, err := d.Open()
	if err == nil {
		defer dir.Close()
		_, err = statPath(dir, name)
	}
	if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	return filepath.Join(d.Path, filepath.FromSlash(name)), nil
}

// OpenRegularFile keeps the filesystem lookup within root. Existing symlinks
// in the requested path are rejected, even when they point within the project.
func OpenRegularFile(root, name string) (*os.File, error) {
	return (Directory{Path: root}).OpenRegularFile(name)
}

func (d Directory) OpenRegularFile(name string) (*os.File, error) {
	if !Relative(name) {
		return nil, fmt.Errorf("invalid project-relative path %q", name)
	}
	dir, err := d.Open()
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	info, err := statPath(dir, name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular project file")
	}
	file, err := dir.Open(name)
	if err != nil {
		return nil, err
	}
	opened, err := file.Stat()
	if err != nil || !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		file.Close()
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("project file changed while opening it")
	}
	return file, nil
}

func statPath(dir *os.Root, name string) (os.FileInfo, error) {
	if !Relative(name) {
		return nil, fmt.Errorf("invalid project-relative path %q", name)
	}
	var info os.FileInfo
	var current string
	for _, part := range strings.Split(name, "/") {
		current = path.Join(current, part)
		var err error
		info, err = dir.Lstat(current)
		if err != nil {
			return nil, err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("symbolic links are not supported in project paths")
		}
	}
	return info, nil
}

func ModelPath(name string) bool {
	if !Relative(name) || !strings.HasSuffix(name, ".sysml") {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if strings.HasPrefix(part, ".") {
			return false
		}
	}
	return true
}

func Included(name string) bool {
	if rest, ok := strings.CutPrefix(strings.ToLower(name), "generated/"); ok {
		top, _, _ := strings.Cut(rest, "/")
		if top == ".skyview-aac-lock" || strings.HasPrefix(top, ".skyview-aac-") {
			return false
		}
	}
	for _, part := range strings.Split(name, "/") {
		if strings.EqualFold(part, ".git") {
			return false
		}
	}
	return !strings.HasPrefix(strings.ToLower(name), ".skyview/") || strings.HasPrefix(name, ".skyview/layouts/")
}

// Record every parent spelling as well as the leaf: A/x and a/y must not
// silently merge when the same project is opened on Windows.
func recordPath(spellings map[string]string, name string) error {
	parts := strings.Split(name, "/")
	for i := range parts {
		prefix := strings.Join(parts[:i+1], "/")
		key := strings.ToLower(prefix)
		if previous, ok := spellings[key]; ok && previous != prefix {
			return fmt.Errorf("case-colliding project paths %q and %q", previous, prefix)
		}
		spellings[key] = prefix
	}
	return nil
}
