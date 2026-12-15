package server

import (
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/Rexus/SkyView/examples"
	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/views"
)

func bundledProjects() []projects.Info {
	list := examples.List()
	for i := range list {
		list[i].ID = "example-" + list[i].ID
		list[i].WorkspaceID = examplesWorkspace
		list[i].ReadOnly = true
	}
	return list
}

func bundledProject(id string) (projects.Info, bool) {
	if strings.HasPrefix(id, "example-") {
		for _, item := range bundledProjects() {
			if item.ID == id {
				return item, true
			}
		}
	}
	return projects.Info{}, false
}

// These POSTs read a snapshot without publishing the request.
func exampleReadOperation(route string) bool {
	switch route {
	case "/files/{name}/validate", "/files/{name}/validate-native", "/files/{name}/calculate", "/files/{name}/source-index", "/source-index/retry", "/files/{name}/views/preview", "/files/{name}/diagram/action-flow":
		return true
	}
	return false
}

func (s *Server) walkProject(visit fs.WalkDirFunc) error {
	if s.example != nil {
		return fs.WalkDir(s.example, ".", visit)
	}
	dir, err := s.projectDirectory().Open()
	if err != nil {
		return err
	}
	defer dir.Close()
	return fs.WalkDir(dir.FS(), ".", visit)
}

func (s *Server) openProjectFile(name string) (fs.File, error) {
	if s.example != nil {
		return s.example.Open(name)
	}
	return s.projectDirectory().OpenRegularFile(name)
}

func (s *Server) readProjectFile(name string, limit int64) ([]byte, error) {
	file, err := s.openProjectFile(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("not a regular file within the read limit")
	}
	return readLimited(file, limit)
}

func visibleProjectPath(name string) bool {
	if !projects.Relative(name) || !projects.Included(name) {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if strings.EqualFold(part, ".skyview") {
			return false
		}
	}
	return true
}

// The ordinary project map hides dotfiles. Reuse its observed directory
// listing only when it covers all those entries. Show hidden files, explicit
// refreshes and incomplete observations still walk the project directly.
func (s *Server) visitProjectTree(observed bool, add func(string, bool)) error {
	if observed {
		inventory, status := s.observedInventory()
		s.scheduleSourceIndexInventory(true)
		if status == "ready" && !inventory.treeIncomplete {
			for _, name := range inventory.directories {
				if name != "." {
					add(name, true)
				}
			}
			for _, file := range inventory.Files {
				add(file.Name, false)
			}
			return nil
		}
	}
	return s.walkProject(func(name string, item fs.DirEntry, walkErr error) error {
		if walkErr != nil || name == "." {
			return walkErr
		}
		if !visibleProjectPath(name) || !s.recursive && item.IsDir() || observed && strings.HasPrefix(item.Name(), ".") {
			if item.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if item.IsDir() || item.Type().IsRegular() {
			add(name, item.IsDir())
		}
		return nil
	})
}

func (s *Server) handleProjectTree(w http.ResponseWriter, r *http.Request) {
	project, _, err := s.project(r.PathValue("project"))
	if err != nil {
		writeError(w, 404, err.Error(), nil)
		return
	}
	type entry struct {
		Name    string `json:"name"`
		Kind    string `json:"kind"`
		SkyView bool   `json:"skyview,omitempty"`
	}
	tree := []entry{}
	skyviewFiles := map[string]bool{
		projects.ManifestName: true, projects.LegacyManifestName: true,
		projects.MethodologyFile: true,
		views.PaletteName:        true, views.LegacyPaletteName: true,
	}
	err = project.visitProjectTree(r.URL.Query().Get("observed") == "1", func(name string, directory bool) {
		switch {
		case directory:
			tree = append(tree, entry{Name: name, Kind: "directory"})
		case projects.ModelPath(name):
			tree = append(tree, entry{Name: name, Kind: "model"})
			skyviewFiles[sharedViewFileName(name)] = true
			skyviewFiles[legacyViewFileName(name)] = true
		case project.recursive:
			tree = append(tree, entry{Name: name, Kind: "file"})
		}
	})
	if err != nil {
		writeError(w, 500, err.Error(), nil)
		return
	}
	for i := range tree {
		tree[i].SkyView = tree[i].Kind == "file" && skyviewFiles[tree[i].Name]
	}
	writeJSON(w, 200, map[string]any{"entries": tree})
}

func (s *Server) handleProjectArtifact(w http.ResponseWriter, r *http.Request) {
	project, _, err := s.project(r.PathValue("project"))
	if err != nil {
		writeError(w, 404, err.Error(), nil)
		return
	}
	name := r.URL.Query().Get("path")
	if !project.recursive || !visibleProjectPath(name) {
		writeError(w, 404, "Project file is unavailable", nil)
		return
	}
	project.mu.Lock()
	data, err := project.readProjectFile(name, maxFileSize)
	project.mu.Unlock()
	if err != nil {
		writeError(w, 404, "Project file is unavailable or exceeds the read limit", nil)
		return
	}
	if r.URL.Query().Get("download") == "1" {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": path.Base(name)}))
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Write(data)
		return
	}
	if !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
		writeError(w, 415, "This file is binary. Use Download from its file menu.", nil)
		return
	}
	writeJSON(w, 200, map[string]string{"content": string(data)})
}
