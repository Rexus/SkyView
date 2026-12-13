package projects

import (
	"crypto/rand"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
)

// Directory retains the boundary of an approved root when opening a project below it.
type Directory struct {
	Path  string
	Root  *os.Root
	Child string
}

func (d Directory) Open() (*os.Root, error) {
	if d.Root == nil {
		return os.OpenRoot(d.Path)
	}
	if d.Child == "." {
		return d.Root.OpenRoot(".")
	}
	info, err := statPath(d.Root, d.Child)
	if err != nil {
		return nil, err
	}
	opened, err := d.Root.OpenRoot(d.Child)
	if err != nil {
		return nil, err
	}
	current, err := opened.Stat(".")
	if err != nil || !os.SameFile(info, current) {
		opened.Close()
		return nil, fmt.Errorf("project folder changed while opening it")
	}
	return opened, nil
}

// OpenDirectory opens a directory relative to an existing project root.
func OpenDirectory(root, name string) (*os.Root, error) {
	return (Directory{Path: root}).OpenDirectory(name)
}

func (d Directory) OpenDirectory(name string) (*os.Root, error) {
	dir, err := d.Open()
	if err != nil || name == "." {
		return dir, err
	}
	defer dir.Close()
	if _, err := statPath(dir, name); err != nil {
		return nil, err
	}
	return dir.OpenRoot(name)
}

// Stat checks a relative path without following symbolic links.
func Stat(root, name string) (os.FileInfo, error) {
	return (Directory{Path: root}).Stat(name)
}

func (d Directory) Stat(name string) (os.FileInfo, error) {
	dir, err := d.Open()
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	return statPath(dir, name)
}

// CheckNewPath refuses exact or case-only collisions, including in ancestors.
// The optional rule applies only to directories the operation would create.
func (d Directory) CheckNewPath(name string, checkNewDirectory func(string) error) error {
	if !Relative(name) {
		return fmt.Errorf("invalid project-relative path %q", name)
	}
	root, err := d.Open()
	if err != nil {
		return err
	}
	defer root.Close()
	parts := strings.Split(name, "/")
	parent := "."
	for i, part := range parts {
		entries, err := fs.ReadDir(root.FS(), parent)
		if err != nil {
			return err
		}
		exact := false
		for _, entry := range entries {
			if !strings.EqualFold(entry.Name(), part) {
				continue
			}
			if entry.Name() != part || i == len(parts)-1 || !entry.IsDir() {
				return fmt.Errorf("%w: project path %q conflicts with %q", os.ErrExist, name, path.Join(parent, entry.Name()))
			}
			exact = true
		}
		if !exact {
			if checkNewDirectory != nil {
				for _, folder := range parts[i : len(parts)-1] {
					if err := checkNewDirectory(folder); err != nil {
						return err
					}
				}
			}
			return nil
		}
		parent = path.Join(parent, part)
	}
	return nil
}

// MetadataPath keeps an existing file at its real path. New files use the
// preferred path, and lookup errors never fall back to a different file.
func MetadataPath(root, preferred, legacy string) (string, error) {
	return (Directory{Path: root}).MetadataPath(preferred, legacy)
}

func (d Directory) MetadataPath(preferred, legacy string) (string, error) {
	if _, err := d.Stat(preferred); !os.IsNotExist(err) {
		return preferred, err
	}
	if _, err := d.Stat(legacy); !os.IsNotExist(err) {
		return legacy, err
	}
	return preferred, nil
}

// ReadFile reads a regular project file with a byte limit.
func ReadFile(root, name string, limit int64) ([]byte, error) {
	return (Directory{Path: root}).ReadFile(name, limit)
}

func (d Directory) ReadFile(name string, limit int64) ([]byte, error) {
	file, err := d.OpenRegularFile(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err == nil && int64(len(data)) > limit {
		return nil, fmt.Errorf("project file exceeds its read limit")
	}
	return data, err
}

// WriteFile atomically replaces a regular file. The temporary file and the
// publication share a directory handle, even if a path changes concurrently.
func WriteFile(root, name string, data []byte, mode, directoryMode os.FileMode) error {
	return (Directory{Path: root}).WriteFile(name, data, mode, directoryMode)
}

func (d Directory) WriteFile(name string, data []byte, mode, directoryMode os.FileMode) error {
	return d.publishFile(name, data, mode, directoryMode, false)
}

// CreateFile publishes a complete file without replacing a concurrent creation.
func (d Directory) CreateFile(name string, data []byte, mode, directoryMode os.FileMode) error {
	return d.publishFile(name, data, mode, directoryMode, true)
}

func (d Directory) publishFile(name string, data []byte, mode, directoryMode os.FileMode, exclusive bool) error {
	dir, err := d.Open()
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := checkWritablePath(dir, name); err != nil {
		return err
	}
	parent, leaf := path.Split(name)
	if parent != "" {
		parent = path.Dir(name)
		if err := dir.MkdirAll(parent, directoryMode); err != nil {
			return err
		}
		dir, err = dir.OpenRoot(parent)
		if err != nil {
			return err
		}
		defer dir.Close()
	}
	tmp := ".skyview-" + rand.Text()
	file, err := dir.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	defer dir.Remove(tmp)
	_, writeErr := file.Write(data)
	if writeErr == nil {
		writeErr = file.Chmod(mode)
	}
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	if err := checkWritablePath(dir, leaf); err != nil {
		return err
	}
	if exclusive {
		return dir.Link(tmp, leaf)
	}
	return dir.Rename(tmp, leaf)
}

func checkWritablePath(dir *os.Root, name string) error {
	info, err := statPath(dir, name)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("not a regular project file")
	}
	return nil
}

// RemoveFile removes a checked project path. Tree removal is used for history.
func RemoveFile(root, name string, tree bool) error {
	return (Directory{Path: root}).RemoveFile(name, tree)
}

func (d Directory) RemoveFile(name string, tree bool) error {
	dir, err := d.Open()
	if err != nil {
		return err
	}
	defer dir.Close()
	if _, err := statPath(dir, name); err != nil {
		return err
	}
	if tree {
		return dir.RemoveAll(name)
	}
	return dir.Remove(name)
}
