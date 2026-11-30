package server

import (
	"fmt"
	"io/fs"
	"mime"
	"net/http"
	"os"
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
	case "/files/{name}/validate", "/files/{name}/validate-native", "/files/{name}/calculate", "/files/{name}/source-index", "/files/{name}/views/preview":
		return true
	}
	return false
}

func (s *Server) projectFS() fs.FS {
	if s.example != nil {
		return s.example
	}
	return os.DirFS(s.workspace)
}

func (s *Server) openProjectFile(name string) (fs.File, error) {
	if s.example != nil {
		return s.example.Open(name)
	}
	full, err := projects.Resolve(s.workspace, name)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(full)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("not a regular project file")
	}
	return os.Open(full)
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
		switch part {
		case ".skyview", "node_modules", "__pycache__":
			return false
		}
	}
	return true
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
	skyviewFiles := map[string]bool{projects.ManifestName: true, views.PaletteName: true}
	err = fs.WalkDir(project.projectFS(), ".", func(name string, item fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if name == "." {
			return nil
		}
		if !visibleProjectPath(name) || (!project.recursive && item.IsDir()) {
			if item.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		switch {
		case item.IsDir():
			tree = append(tree, entry{Name: name, Kind: "directory"})
		case item.Type().IsRegular() && projects.ModelPath(name):
			tree = append(tree, entry{Name: name, Kind: "model"})
			skyviewFiles[sharedViewFileName(name)] = true
		case project.recursive && item.Type().IsRegular():
			tree = append(tree, entry{Name: name, Kind: "file"})
		}
		return nil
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
	data, err := project.readProjectFile(name, maxFileSize)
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
