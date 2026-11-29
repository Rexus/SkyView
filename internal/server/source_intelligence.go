package server

import (
	"errors"
	"net/http"
	"os"
	"strings"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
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
	runner, err := s.projectRunner()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error(), nil)
		return
	}
	index, err := runner.IndexSource(r.Context(), files, name)
	writeSourceIndex(w, index, err)
}

func writeSourceIndex(w http.ResponseWriter, index standards.SourceIndex, err error) {
	if err != nil {
		if errors.Is(err, standards.ErrBusy) {
			w.Header().Set("Retry-After", "1")
			writeError(w, http.StatusTooManyRequests, err.Error(), nil)
			return
		}
		writeError(w, http.StatusServiceUnavailable, err.Error(), nil)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, index)
}

func (s *Server) handleLibraryCatalog(w http.ResponseWriter, r *http.Request) {
	runner, problem := s.projectRunner()
	release := standards.Pinned()
	if runner != nil {
		release = runner.Release()
	} else if pin, _ := s.readStandardsPin(); pin.Release != "" {
		release = standards.Release{Version: pin.Release}
	}
	result := struct {
		Release             string           `json:"release"`
		Specification       string           `json:"specification"`
		SpecificationStatus string           `json:"specificationStatus"`
		Commit              string           `json:"commit"`
		Bundle              standards.Bundle `json:"bundle"`
		Files               []string         `json:"files"`
		Error               string           `json:"error,omitempty"`
	}{release.Version, release.Specification, release.Status, release.ReleaseCommit, release.Bundle(), []string{}, ""}
	if problem != nil {
		result.Error = problem.Error()
	} else if files, err := runner.LibraryFiles(); err != nil {
		result.Error = err.Error()
	} else {
		result.Files = files
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleLibrarySourceIndex(w http.ResponseWriter, r *http.Request) {
	runner, err := s.projectRunner()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error(), nil)
		return
	}
	index, err := runner.IndexLibrarySource(r.Context(), r.URL.Query().Get("file"))
	writeSourceIndex(w, index, err)
}

func (s *Server) handleReadLibrarySource(w http.ResponseWriter, r *http.Request) {
	runner, err := s.projectRunner()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error(), nil)
		return
	}
	content, err := runner.ReadLibrarySource(r.URL.Query().Get("file"))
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
