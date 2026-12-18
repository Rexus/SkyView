package server

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/projects"
)

const localCatalog = ".skyview/local-folders.json"
const maxLocalFolders = 128
const maxLocalCatalogBytes = 2 << 20

type localFolderRecord struct {
	Root      string `json:"root"`
	Path      string `json:"path"`
	Name      string `json:"name"`
	Workspace string `json:"workspace"`
	Removed   bool   `json:"removed,omitempty"`
}

// ConfigureProjectRoot authorizes one operator-selected directory in standalone mode.
func (s *Server) ConfigureProjectRoot(name, directory string) error {
	if !projects.ValidID(name) || s.localRoots[name].Root != nil || len(s.localRoots) >= maxLocalFolders {
		return fmt.Errorf("invalid or duplicate project root name")
	}
	directory, err := projects.ExpandHomePath(directory)
	if err != nil {
		return err
	}
	directory, err = filepath.Abs(directory)
	if err != nil {
		return err
	}
	directory, err = filepath.EvalSymlinks(directory)
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	if s.localStateRoot == nil {
		s.localStateRoot, err = os.OpenRoot(s.workspace)
		if err != nil {
			root.Close()
			return err
		}
	}
	if s.localRoots == nil {
		s.localRoots = make(map[string]projects.Directory)
	}
	s.localRoots[name] = projects.Directory{Path: directory, Root: root, Child: "."}
	return nil
}

func (s *Server) LoadLocalFolders() error {
	if !s.localApprovals && len(s.localRoots) == 0 {
		return nil
	}
	s.localRecords = make(map[string]localFolderRecord)
	data, err := projects.ReadFile(s.workspace, localCatalog, maxLocalCatalogBytes)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, &s.localRecords); err != nil || s.activeLocalRegistrations() > maxLocalFolders {
		return fmt.Errorf("invalid saved local-folder catalog")
	}
	if s.localRecords == nil {
		s.localRecords = make(map[string]localFolderRecord)
	}
	s.restoreLocalFolderRegistrations()
	return nil
}

func (s *Server) restoreLocalFolderRegistrations() {
	for id, record := range s.localRecords {
		if _, active := s.localProjects[id]; active || record.Removed {
			continue
		}
		folder, err := s.selectedFolder(record.Root, record.Path)
		if err != nil || localFolderID(folder.Path) != id {
			continue
		}
		s.localProjects[id] = localProject{root: folder.Path, info: localProjectInfo(id, record.Name, record.Workspace, "local-folder"), folder: &folder}
	}
}

func (s *Server) activeLocalRegistrations() int {
	count := 0
	for _, record := range s.localRecords {
		if !record.Removed {
			count++
		}
	}
	return count
}

func localProjectInfo(id, name, workspace, kind string) projects.Info {
	return projects.Info{ID: id, Manifest: projects.Manifest{
		Version: 1, Name: name, WorkspaceID: workspace, Origin: projects.Origin{Kind: kind},
	}}
}

func (s *Server) selectedFolder(rootName, input string) (projects.Directory, error) {
	root, ok := s.localRoots[rootName]
	if !ok || len(input) > 1024 {
		return projects.Directory{}, fmt.Errorf("choose a folder inside an approved root")
	}
	input = strings.TrimSpace(input)
	name, err := projects.ExpandHomePath(input)
	if err != nil || strings.HasPrefix(name, "~") {
		return projects.Directory{}, fmt.Errorf("could not resolve the server home directory")
	}
	// Clean both Windows and slash-separated input without accepting a relative escape.
	if filepath.IsAbs(name) {
		name, err = filepath.Rel(root.Path, name)
		if err != nil {
			return projects.Directory{}, fmt.Errorf("choose a folder inside the selected root")
		}
	} else if name == "" {
		name = "."
	}
	name = filepath.ToSlash(filepath.Clean(name))
	if name != "." && !projects.Relative(name) {
		return projects.Directory{}, fmt.Errorf("choose a folder inside the selected root")
	}
	for _, segment := range strings.Split(name, "/") {
		if name != "." && (strings.HasPrefix(segment, ".") || segment == "node_modules") {
			return projects.Directory{}, fmt.Errorf("choose a visible project folder")
		}
	}
	return projects.Directory{Path: filepath.Join(root.Path, filepath.FromSlash(name)), Root: root.Root, Child: name}, nil
}

func (s *Server) handleLocalFolders(w http.ResponseWriter, r *http.Request) {
	s.catalogMu.Lock()
	defer s.catalogMu.Unlock()
	if !s.localApprovals && len(s.localRoots) == 0 {
		writeError(w, 404, "No approved local folder roots are configured", nil)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	rootName := r.URL.Query().Get("root")
	if rootName == "" {
		warnings, err := s.refreshLocalFolderApprovals()
		if err != nil {
			writeError(w, 500, "Could not read the private local folder approvals", nil)
			return
		}
		roots := make([]string, 0, len(s.localRoots))
		for name := range s.localRoots {
			roots = append(roots, name)
		}
		slices.Sort(roots)
		writeJSON(w, 200, map[string]any{"roots": roots, "localApprovals": s.localApprovals, "approvalWarnings": warnings})
		return
	}
	folder, err := s.selectedFolder(rootName, r.URL.Query().Get("path"))
	if err != nil {
		writeError(w, 400, err.Error(), nil)
		return
	}
	dir, err := folder.Open()
	if err != nil {
		writeError(w, 404, "The folder is unavailable or cannot be opened", nil)
		return
	}
	defer dir.Close()
	entries, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		writeError(w, 404, "The folder cannot be listed", nil)
		return
	}
	folders := []string{}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() && projects.Relative(name) && !strings.HasPrefix(name, ".") && name != "node_modules" {
			folders = append(folders, path.Join(folder.Child, name))
		}
	}
	writeJSON(w, 200, struct {
		Path     string   `json:"path"`
		Folders  []string `json:"folders"`
		ReadOnly bool     `json:"readOnly,omitempty"`
	}{folder.Child, folders, localFolderReadOnly(dir)})
}

func (s *Server) handleOpenLocalFolder(w http.ResponseWriter, r *http.Request) {
	s.catalogMu.Lock()
	defer s.catalogMu.Unlock()
	if !s.localApprovals && len(s.localRoots) == 0 {
		writeError(w, 404, "No approved local folder roots are configured", nil)
		return
	}
	var record localFolderRecord
	if err := decodeJSON(r, &record); err != nil {
		writeError(w, 400, err.Error(), nil)
		return
	}
	folder, err := s.selectedFolder(record.Root, record.Path)
	if err != nil {
		writeError(w, 400, err.Error(), nil)
		return
	}
	identity, err := openedFolderIdentity(folder)
	if err != nil {
		writeError(w, 404, "The folder is unavailable or cannot be opened", nil)
		return
	}
	if existing, found := s.existingLocalFolder(folder, identity); found {
		writeJSON(w, 200, existing.info)
		return
	}
	if !s.checkWorkspace(w, record.Workspace) {
		return
	}
	id, previous, registeredFolder := s.previousLocalFolder(folder, identity)
	if _, active := s.localProjects[id]; active {
		writeError(w, 409, "This local project ID is already in use for a different directory", nil)
		return
	}
	if _, recorded := s.localRecords[id]; (!recorded || previous.Removed) && s.activeLocalRegistrations() >= maxLocalFolders {
		writeError(w, 400, "The local folder catalog is full", nil)
		return
	}
	if registeredFolder.Path != folder.Path {
		record.Root = previous.Root
	}
	record.Path = registeredFolder.Child
	record.Removed = false
	record.Name = strings.TrimSpace(record.Name)
	if record.Name == "" {
		record.Name = previous.Name
	}
	if record.Name == "" {
		record.Name = filepath.Base(folder.Path)
	}
	if len(record.Name) > 120 {
		writeError(w, 400, "Project name must be at most 120 characters", nil)
		return
	}
	if err := s.storeLocalFolder(id, record); err != nil {
		writeError(w, 500, "Could not save the local project registration", nil)
		return
	}
	info := localProjectInfo(id, record.Name, record.Workspace, "local-folder")
	s.localProjects[id] = localProject{root: registeredFolder.Path, info: info, folder: &registeredFolder}
	s.wakeSourceIndex()
	writeJSON(w, 201, info)
}

// The caller holds catalogMu. Removing a registration leaves the folder and saved work intact.
func (s *Server) storeLocalFolder(id string, record localFolderRecord) error {
	if s.localRecords == nil {
		s.localRecords = make(map[string]localFolderRecord)
	}
	old, exists := s.localRecords[id]
	if !record.Removed {
		state := s.localProjectState(id)
		if err := state.Root.MkdirAll(state.Child, 0o700); err != nil {
			return err
		}
		opened, err := state.Open()
		if err != nil {
			return err
		}
		opened.Close()
	}
	s.localRecords[id] = record
	data, err := json.Marshal(s.localRecords)
	if err == nil && len(data) > maxLocalCatalogBytes {
		err = fmt.Errorf("local folder catalog exceeds its storage limit")
	}
	if err == nil {
		err = projects.WriteFile(s.workspace, localCatalog, data, 0o600, 0o700)
	}
	if err != nil {
		if exists {
			s.localRecords[id] = old
		} else {
			delete(s.localRecords, id)
		}
	}
	return err
}

func (s *Server) localProjectState(id string) *projects.Directory {
	child := ".skyview/local-projects/" + id
	return &projects.Directory{Path: filepath.Join(s.workspace, filepath.FromSlash(child)), Root: s.localStateRoot, Child: child}
}

func (s *Server) updateLocalFolder(w http.ResponseWriter, id string, record localFolderRecord, settings projectSettings, remove bool) {
	if settings.Name != nil {
		record.Name = strings.TrimSpace(*settings.Name)
		if record.Name == "" || len(record.Name) > 120 {
			writeError(w, 400, "Project name must contain 1–120 characters", nil)
			return
		}
	}
	if settings.WorkspaceID != nil {
		if !s.checkWorkspace(w, *settings.WorkspaceID) {
			return
		}
		record.Workspace = *settings.WorkspaceID
	}
	record.Removed = remove
	if err := s.storeLocalFolder(id, record); err != nil {
		writeError(w, 500, "Could not save the local project registration", nil)
		return
	}
	if remove {
		delete(s.localProjects, id)
		if project := s.projectServers[id]; project != nil {
			project.retireSourceIndexInventory()
			project.gitStatus.retire()
		}
		delete(s.projectServers, id)
		s.wakeSourceIndex()
		writeJSON(w, 200, map[string]bool{"ok": true})
		return
	}
	current := s.localProjects[id]
	current.info = localProjectInfo(id, record.Name, record.Workspace, "local-folder")
	s.localProjects[id] = current
	writeJSON(w, 200, current.info)
}

func localRequest(r *http.Request) bool {
	peer, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil || !net.ParseIP(peer).IsLoopback() {
		return false
	}
	return loopbackHost(r.Host) && sameOriginBrowserRequest(r)
}

func loopbackHost(host string) bool {
	if withoutPort, _, err := net.SplitHostPort(host); err == nil {
		host = withoutPort
	}
	host = strings.Trim(host, "[]")
	return strings.EqualFold(host, "localhost") || net.ParseIP(host).IsLoopback()
}

func sameOriginBrowserRequest(r *http.Request) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" && site != "none" {
		return false
	}
	if origin := r.Header.Get("Origin"); origin != "" {
		scheme := "http://"
		if r.TLS != nil {
			scheme = "https://"
		}
		return origin == scheme+r.Host
	}
	return true
}

// Standalone resolves its public name to loopback even when a container listens
// on all interfaces inside its private network.
func protectStandaloneBrowser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Context().Value(http.LocalAddrContextKey) != nil && !loopbackHost(r.Host) {
			writeError(w, 403, "Open this standalone SkyView instance from its local address", nil)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") && !sameOriginBrowserRequest(r) {
			writeError(w, 403, "cross-origin request", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !localRequest(r) {
			writeError(w, 403, "Open this standalone SkyView instance from its local address", nil)
			return
		}
		next.ServeHTTP(w, r)
	})
}
