package server

import (
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"strings"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
)

func (s *Server) nativeSnapshot(name string, draft *string) (map[string]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.nativeSnapshotLocked(name, draft)
}

// The caller holds the project lock for reading or writing. Each snapshot
// owns its map, including any draft substituted for the saved content.
func (s *Server) nativeSnapshotLocked(name string, draft *string) (map[string]string, error) {
	// Resolve the active source through the same project boundary as all editing routes.
	if name != "" {
		if _, err := s.readFile(name); err != nil {
			return nil, err
		}
	}
	var files map[string]string
	if s.example != nil {
		files = map[string]string{}
		err := fs.WalkDir(s.example, ".", func(path string, entry fs.DirEntry, err error) error {
			if err != nil || entry.IsDir() || (!strings.HasSuffix(path, ".sysml") && !strings.HasSuffix(path, ".kerml")) {
				return err
			}
			data, err := s.readProjectFile(path, maxFileSize)
			if err == nil {
				files[path] = string(data)
			}
			return err
		})
		if err != nil {
			return nil, err
		}
	} else if s.recursive {
		var err error
		files, err = standards.CollectDirectory(s.projectDirectory())
		if err != nil {
			return nil, err
		}
	} else {
		files = map[string]string{}
		root, err := s.projectDirectory().Open()
		if err != nil {
			return nil, err
		}
		defer root.Close()
		directory := projects.Directory{Root: root, Child: "."}
		entries, err := fs.ReadDir(root.FS(), ".")
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			if entry.IsDir() || (!strings.HasSuffix(entry.Name(), ".sysml") && !strings.HasSuffix(entry.Name(), ".kerml")) {
				continue
			}
			if entry.Type()&os.ModeSymlink != 0 {
				return nil, fmt.Errorf("source symlinks are not supported")
			}
			data, err := directory.ReadFile(entry.Name(), maxFileSize)
			if err != nil {
				return nil, err
			}
			files[entry.Name()] = string(data)
			if err = standards.ValidateSnapshot(files); err != nil {
				return nil, err
			}
		}
	}
	if draft != nil {
		files[name] = *draft
	}
	return files, standards.ValidateSnapshot(files)
}
func (s *Server) handleValidateNative(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Content *string `json:"content"`
	}
	if r.ContentLength != 0 {
		if err := decodeJSON(r, &req); err != nil {
			writeError(w, 400, err.Error(), nil)
			return
		}
	}
	files, err := s.nativeSnapshot(r.PathValue("name"), req.Content)
	if err != nil {
		writeError(w, 400, err.Error(), nil)
		return
	}
	runner, err := s.projectRunner()
	if err != nil {
		writeError(w, 503, err.Error(), nil)
		return
	}
	result, _ := runner.Check(r.Context(), files)
	// Availability is part of this typed result, never an empty successful lint response.
	writeJSON(w, 200, result)
}
