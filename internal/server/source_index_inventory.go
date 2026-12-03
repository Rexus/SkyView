package server

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/Rexus/SkyView/internal/projects"
)

type sourceIndexFile struct {
	Name     string    `json:"name"`
	Kind     string    `json:"kind"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
}

type sourceIndexInventory struct {
	State       string            `json:"state"`
	Files       []sourceIndexFile `json:"files"`
	directories []string
}

var errSourceInventoryLimit = errors.New("project inventory limit reached")

func (s *Server) scanSourceIndexInventory(ctx context.Context) sourceIndexInventory {
	inventory := sourceIndexInventory{State: "ready", Files: []sourceIndexFile{}, directories: []string{"."}}
	visited := 0
	err := s.walkProject(func(name string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		visited++
		if visited > 4*projects.MaxEntries {
			return errSourceInventoryLimit
		}
		if !visibleProjectPath(name) || strings.HasPrefix(entry.Name(), ".") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if entry.IsDir() {
			switch strings.ToLower(entry.Name()) {
			case "node_modules", "bin", "__pycache__":
				return fs.SkipDir
			}
			if !s.recursive {
				return fs.SkipDir
			}
			inventory.directories = append(inventory.directories, name)
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		kind := "supporting"
		switch path.Ext(name) {
		case ".sysml", ".kerml":
			kind = "model"
		case ".pem", ".key", ".pfx", ".p12", ".kdbx":
			return nil
		}
		if len(inventory.Files) >= projects.MaxEntries {
			return errSourceInventoryLimit
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		inventory.Files = append(inventory.Files, sourceIndexFile{name, kind, info.Size(), info.ModTime()})
		return nil
	})
	switch {
	case errors.Is(err, errSourceInventoryLimit):
		inventory.State = "limited"
	case err != nil:
		inventory = sourceIndexInventory{State: "unavailable", Files: []sourceIndexFile{}}
	}
	return inventory
}

func (s *Server) handleSourceIndexInventory(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if inventory := s.indexInventory.Load(); inventory != nil {
		writeJSON(w, http.StatusOK, inventory)
		return
	}
	writeJSON(w, http.StatusOK, sourceIndexInventory{State: "queued", Files: []sourceIndexFile{}})
}
