package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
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
	files, err := s.nativeSnapshot(name, nil)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	saved := true
	if req.Content != nil && *req.Content != files[name] {
		saved = *req.Content == editorLineEndings.Replace(files[name])
		files[name] = *req.Content
		if err = standards.ValidateSnapshot(files); err != nil {
			writeError(w, http.StatusBadRequest, err.Error(), nil)
			return
		}
	}
	runner, err := s.projectRunner()
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error(), nil)
		return
	}
	if saved && !strings.ContainsRune(files[name], '\r') {
		normalizeEditorSources(files)
		key := sourceIndexKey{project: s, runner: runner, file: name, snapshot: sourceIndexSnapshot(files)}
		payload, err := s.savedProjectSource(r.Context(), key, files, nil, false)
		respondSourceIndex(w, r.Context(), key, payload, err, true)
		return
	}
	key := sourceIndexKey{project: s, runner: runner, file: name, snapshot: sourceIndexSnapshot(files)}
	writeSourceIndex(w, r.Context(), key, saved, func(ctx context.Context) (standards.SourceIndex, error) {
		return runner.IndexSource(ctx, files, name)
	})
}

func writeSourceIndex(w http.ResponseWriter, ctx context.Context, key sourceIndexKey, saved bool, load func(context.Context) (standards.SourceIndex, error)) {
	encode := func(ctx context.Context) ([]byte, error) {
		index, err := load(ctx)
		if err != nil {
			return nil, err
		}
		return json.Marshal(index)
	}
	var payload []byte
	var err error
	verify := saved
	if saved {
		payload, err = editorIndexes.buildSaved(ctx, key, encode)
	} else if payload = editorIndexes.lookup(key); payload == nil {
		payload, err = encode(ctx)
		if err == nil {
			editorIndexes.remember(key, payload, false)
		}
	} else {
		verify = true
	}
	respondSourceIndex(w, ctx, key, payload, err, verify)
}

func respondSourceIndex(w http.ResponseWriter, ctx context.Context, key sourceIndexKey, payload []byte, err error, verify bool) {
	if err != nil {
		if ctx.Err() == nil {
			writeSourceIndexError(w, err)
		}
		return
	}
	if verify {
		identity := key.runner.Identity()
		if identity.State != "verified" {
			writeError(w, http.StatusServiceUnavailable, identity.Error, nil)
			return
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(payload)
}

func writeSourceIndexError(w http.ResponseWriter, err error) {
	if errors.Is(err, standards.ErrBusy) || errors.Is(err, context.Canceled) {
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusTooManyRequests, "The project index is being updated. Try again shortly.", nil)
		return
	}
	writeError(w, http.StatusServiceUnavailable, err.Error(), nil)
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
	name := r.URL.Query().Get("file")
	writeSourceIndex(w, r.Context(), sourceIndexKey{runner: runner, file: name}, true, func(ctx context.Context) (standards.SourceIndex, error) {
		return runner.IndexLibrarySource(ctx, name)
	})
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
	data, err := s.readProjectFile(name, maxFileSize)
	if err != nil {
		writeError(w, http.StatusNotFound, "KerML source is unavailable", nil)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"content": string(data)})
}
