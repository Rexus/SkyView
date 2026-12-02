package projects

import (
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"path"
)

// OpenDirectory opens a directory relative to an existing project root.
func OpenDirectory(root, name string) (*os.Root, error) {
	dir, err := os.OpenRoot(root)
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
	dir, err := os.OpenRoot(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	return statPath(dir, name)
}

// MetadataPath keeps an existing file at its real path. New files use the
// preferred path, and lookup errors never fall back to a different file.
func MetadataPath(root, preferred, legacy string) (string, error) {
	if _, err := Stat(root, preferred); !os.IsNotExist(err) {
		return preferred, err
	}
	if _, err := Stat(root, legacy); !os.IsNotExist(err) {
		return legacy, err
	}
	return preferred, nil
}

// ReadFile reads a regular project file with a byte limit.
func ReadFile(root, name string, limit int64) ([]byte, error) {
	file, err := OpenRegularFile(root, name)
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
	dir, err := os.OpenRoot(root)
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
	dir, err := os.OpenRoot(root)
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
