package server

import (
	"net/http"
	"os"
	"strings"

	"github.com/Rexus/SkyView/internal/projects"
)

func (s *Server) handleSourceIndex(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Content *string `json:"content"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	name := r.PathValue("name")
	files, err := s.nativeSnapshot(name, req.Content)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	if s.native == nil {
		writeError(w, http.StatusServiceUnavailable, "Native checker is not configured", nil)
		return
	}
	index, err := s.native.IndexSource(r.Context(), files, name)
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error(), nil)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, index)
}

func (s *Server) handleReadLibrarySource(w http.ResponseWriter, r *http.Request) {
	if s.native == nil {
		writeError(w, http.StatusServiceUnavailable, "Native checker is not configured", nil)
		return
	}
	content, err := s.native.ReadLibrarySource(r.URL.Query().Get("file"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "The requested source is unavailable in the verified library", nil)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"content": content})
}

func (s *Server) handleReadProjectKerML(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	base, ok := strings.CutSuffix(name, ".kerml")
	if !ok || !projects.ModelPath(base+".sysml") {
		writeError(w, http.StatusBadRequest, "Invalid project KerML source path", nil)
		return
	}
	path, err := projects.Resolve(s.workspace, name)
	if err != nil {
		writeError(w, http.StatusNotFound, "KerML source is unavailable", nil)
		return
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		writeError(w, http.StatusBadRequest, "KerML source is not a regular file", nil)
		return
	}
	file, err := os.Open(path)
	if err != nil {
		writeError(w, http.StatusNotFound, "KerML source is unavailable", nil)
		return
	}
	defer file.Close()
	data, err := readLimited(file, maxFileSize)
	if err != nil {
		writeError(w, http.StatusBadRequest, "KerML source exceeds the read limit", nil)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"content": string(data)})
}
