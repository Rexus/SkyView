package server

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Rexus/SkyView/internal/projects"
)

const (
	maxFileSize    = 16 << 20 // 16 MiB
	maxLayoutSize  = 4 << 20  // 4 MiB
	maxHistoryKeep = 80
)

func (s *Server) projectDirectory() projects.Directory {
	if s.localFolder != nil {
		return *s.localFolder
	}
	return projects.Directory{Path: s.workspace}
}

func (s *Server) workspaceDirectory(name string) projects.Directory {
	if s.localState != nil && (strings.HasPrefix(name, ".skyview/history/") ||
		strings.HasPrefix(name, ".skyview/view-drafts/") || strings.HasPrefix(name, ".skyview/cache/")) {
		return *s.localState
	}
	return s.projectDirectory()
}

// ensureWorkspace creates the workspace and seeds the sample model if it is
// empty.
func (s *Server) ensureWorkspace() error {
	root, err := openOperatorWorkspace(s.workspace)
	if err != nil {
		return err
	}
	defer root.Close()
	return seedWorkspace(root)
}

func openOperatorWorkspace(path string) (*os.Root, error) {
	root, err := os.OpenRoot(path)
	if !os.IsNotExist(err) || path == "" {
		return root, err
	}
	path = filepath.Clean(path)
	parentPath := filepath.Dir(path)
	if parentPath == path {
		return root, err
	}
	parent, err := openOperatorWorkspace(parentPath)
	if err != nil {
		return nil, err
	}
	defer parent.Close()
	name := filepath.Base(path)
	if err := parent.Mkdir(name, 0o755); err != nil && !os.IsExist(err) {
		return nil, err
	}
	return (projects.Directory{Root: parent, Child: name}).Open()
}

func seedWorkspace(root *os.Root) error {
	if err := root.MkdirAll(".skyview/history", 0o755); err != nil {
		return err
	}
	if err := root.MkdirAll(".skyview/layouts", 0o755); err != nil {
		return err
	}
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return err
	}
	hasModel := false
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sysml") {
			hasModel = true
			break
		}
	}
	if !hasModel && len(sampleModel) > 0 {
		file, err := root.OpenFile("example-model.sysml", os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			return nil
		}
		if err != nil {
			return err
		}
		_, writeErr := file.Write(sampleModel)
		return errors.Join(writeErr, file.Close())
	}
	return nil
}

// FileInfo is a workspace file summary.
type FileInfo struct {
	Name     string    `json:"name"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

func (s *Server) listFiles() ([]FileInfo, error) {
	files := []FileInfo{}
	err := s.walkProject(func(rel string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if rel == "." {
			return nil
		}
		if entry.IsDir() {
			if !s.recursive || strings.HasPrefix(entry.Name(), ".") || entry.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if !projects.ModelPath(rel) || !entry.Type().IsRegular() {
			return nil
		}
		if _, err := s.filePath(rel); err != nil {
			return err
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		files = append(files, FileInfo{Name: rel, Size: info.Size(), Modified: info.ModTime()})
		return nil
	})
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return files, err
}

func validFileName(name string) bool { return projects.ModelPath(name) }

func (s *Server) filePath(name string) (string, error) {
	if !validFileName(name) || (!s.recursive && strings.Contains(name, "/")) {
		return "", fmt.Errorf("invalid model path; use a project-relative .sysml path")
	}
	if s.example != nil {
		return name, nil
	}
	return s.projectDirectory().Resolve(name)
}

func (s *Server) readFile(name string) (string, error) {
	_, err := s.filePath(name)
	if err != nil {
		return "", err
	}
	b, err := s.readProjectFile(name, maxFileSize)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("file %q not found", name)
		}
		return "", err
	}
	return string(b), nil
}

// writeFile atomically replaces a file, keeping a revision snapshot of the
// previous content.
func (s *Server) writeFile(name, content string) error {
	if len(content) > maxFileSize {
		return fmt.Errorf("file is too large (max %d MiB)", maxFileSize>>20)
	}
	if _, err := s.filePath(name); err != nil {
		return err
	}
	old, err := s.readProjectFile(name, maxFileSize)
	if err == nil {
		if err := s.snapshot(name, string(old)); err != nil {
			return err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := s.projectDirectory().WriteFile(name, []byte(content), 0o644, 0o755); err != nil {
		return err
	}
	s.invalidateSourceIndex()
	return nil
}

func (s *Server) workspaceName(full string) (string, error) {
	rel, err := filepath.Rel(s.workspace, full)
	return filepath.ToSlash(rel), err
}

func (s *Server) readWorkspaceFile(full string, limit int64) ([]byte, error) {
	name, err := s.workspaceName(full)
	if err != nil {
		return nil, err
	}
	return s.workspaceDirectory(name).ReadFile(name, limit)
}

func (s *Server) writeWorkspaceFile(full string, data []byte) error {
	name, err := s.workspaceName(full)
	if err != nil {
		return err
	}
	return s.workspaceDirectory(name).WriteFile(name, data, 0o644, 0o755)
}

func (s *Server) removeWorkspacePath(full string, tree bool) error {
	name, err := s.workspaceName(full)
	if err != nil {
		return err
	}
	return s.workspaceDirectory(name).RemoveFile(name, tree)
}

func (s *Server) historyDir(name string) string {
	if s.recursive {
		// A fixed per-path key prevents deleting A.sysml history from also deleting
		// the history of A/B.sysml. Legacy flat workspaces retain their old layout.
		key := fmt.Sprintf("%x", sha256.Sum256([]byte(name)))
		return filepath.Join(s.workspace, ".skyview", "history", key)
	}
	return filepath.Join(s.workspace, ".skyview", "history", strings.TrimSuffix(name, ".sysml"))
}

func (s *Server) snapshot(name, content string) error {
	history := s.historyDir(name)
	if err := s.writeWorkspaceFile(filepath.Join(history, newHistoryRevision()), []byte(content)); err != nil {
		return err
	}
	dir, err := s.openWorkspaceDirectory(history)
	if err != nil {
		return err
	}
	defer dir.Close()
	return pruneHistory(dir, maxHistoryKeep)
}

func newHistoryRevision() string {
	ts := time.Now().UTC().Format("20060102T150405.000000000")
	return ts + "-" + randomSuffix(3) + ".sysml"
}

func (s *Server) openWorkspaceDirectory(full string) (*os.Root, error) {
	name, err := s.workspaceName(full)
	if err != nil {
		return nil, err
	}
	return s.workspaceDirectory(name).OpenDirectory(name)
}

func pruneHistory(dir *os.Root, keep int) error {
	entries, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return err
	}
	var names []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".sysml") {
			names = append(names, e.Name())
		}
	}
	if len(names) <= keep {
		return nil
	}
	sort.Strings(names)
	for _, n := range names[:len(names)-keep] {
		_ = dir.Remove(n)
	}
	return nil
}

func randomSuffix(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Revision is a saved snapshot.
type Revision struct {
	ID      string    `json:"id"`
	Size    int64     `json:"size"`
	SavedAt time.Time `json:"savedAt"`
}

func (s *Server) listHistory(name string) ([]Revision, error) {
	if s.example != nil {
		return []Revision{}, nil
	}
	dir, err := s.openWorkspaceDirectory(s.historyDir(name))
	if errors.Is(err, os.ErrNotExist) {
		return []Revision{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	entries, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return nil, err
	}
	revs := make([]Revision, 0, len(entries))
	for _, e := range entries {
		if !e.Type().IsRegular() || !strings.HasSuffix(e.Name(), ".sysml") {
			continue
		}
		info, err := dir.Lstat(e.Name())
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		revs = append(revs, Revision{ID: e.Name(), Size: info.Size(), SavedAt: info.ModTime()})
	}
	sort.Slice(revs, func(i, j int) bool { return revs[i].SavedAt.After(revs[j].SavedAt) })
	return revs, nil
}

func (s *Server) readRevision(name, id string) (string, error) {
	if id == "" || id != filepath.Base(id) || strings.ContainsAny(id, `/\`) || !strings.HasSuffix(id, ".sysml") {
		return "", fmt.Errorf("invalid revision")
	}
	b, err := s.readWorkspaceFile(filepath.Join(s.historyDir(name), id), maxFileSize)
	if err != nil {
		return "", fmt.Errorf("revision not found")
	}
	return string(b), nil
}

func (s *Server) layoutPath(name string) string {
	return filepath.Join(s.workspace, ".skyview", "layouts", strings.TrimSuffix(name, ".sysml")+".layout.json")
}

func (s *Server) readLayout(name string) ([]byte, error) {
	if s.example != nil {
		return []byte("{}"), nil
	}
	b, err := s.readWorkspaceFile(s.layoutPath(name), maxLayoutSize)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []byte("{}"), nil
		}
		return nil, err
	}
	return b, nil
}

func (s *Server) writeLayout(name string, body []byte) error {
	if len(body) > maxLayoutSize {
		return fmt.Errorf("layout is too large")
	}
	return s.writeWorkspaceFile(s.layoutPath(name), body)
}

func (s *Server) deleteFile(name string) error {
	path, err := s.filePath(name)
	if err != nil {
		return err
	}
	layout, err := s.statePath(s.layoutPath(name))
	if err != nil {
		return err
	}
	history, err := s.statePath(s.historyDir(name))
	if err != nil {
		return err
	}
	viewPath, err := s.viewsPath(name)
	if err != nil {
		return err
	}
	viewDraft, err := s.viewDraftPath(name)
	if err != nil {
		return err
	}
	if err := s.removeWorkspacePath(path, false); err != nil {
		return err
	}
	_ = s.removeWorkspacePath(layout, false)
	_ = s.removeWorkspacePath(viewPath, false)
	_ = s.removeWorkspacePath(viewDraft, false)
	_ = s.removeWorkspacePath(history, true)
	return nil
}

func readLimited(r io.Reader, limit int64) ([]byte, error) {
	lr := io.LimitReader(r, limit+1)
	b, err := io.ReadAll(lr)
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("request body is too large")
	}
	return b, nil
}

// statePath applies the same project boundary to layouts and revisions as models.
func (s *Server) statePath(full string) (string, error) {
	rel, err := filepath.Rel(s.workspace, full)
	if err != nil {
		return "", err
	}
	// Retain the logical project path. File operations resolve private state separately.
	if _, err := s.workspaceDirectory(filepath.ToSlash(rel)).Resolve(filepath.ToSlash(rel)); err != nil {
		return "", err
	}
	return full, nil
}
