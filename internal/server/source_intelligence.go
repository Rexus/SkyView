package server

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
)

type savedSourceReceipt struct {
	fileRevision string
	generation   uint64
}

// Keep a saved index response inside the server's HTTP write deadline. The
// project owns the ongoing native work if a browser has to ask again.
const savedSourceIndexResponseWait = 90 * time.Second

func (s *Server) handleSourceIndex(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Content *string `json:"content"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	name := r.PathValue("name")
	generation := s.indexGeneration.Load()
	started := time.Now()
	files, err := s.nativeSnapshot(name, nil)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	fileRevision := revisionOf(files[name])
	saved := true
	var savedSnapshot [32]byte
	if req.Content != nil && *req.Content != files[name] {
		saved = *req.Content == editorLineEndings.Replace(files[name])
		if !saved {
			savedSnapshot = sourceIndexSnapshot(files)
		}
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
		lookup := time.Now()
		wait, cancel := context.WithDeadline(r.Context(), started.Add(savedSourceIndexResponseWait))
		defer cancel()
		payload, err := s.savedProjectSource(wait, key, files, nil, false)
		if errors.Is(err, context.DeadlineExceeded) && wait.Err() != nil && r.Context().Err() == nil {
			err = standards.ErrBusy
		}
		addSourceIndexTiming(w, "snapshot", lookup.Sub(started))
		addSourceIndexTiming(w, "index", time.Since(lookup))
		respondSourceIndex(w, r.Context(), key, payload, err, true, &savedSourceReceipt{
			fileRevision: fileRevision,
			generation:   generation,
		})
		return
	}
	if !saved {
		draft := files[name]
		normalizeEditorSources(files)
		files[name] = draft
	}
	key := sourceIndexKey{project: s, runner: runner, file: name, snapshot: sourceIndexSnapshot(files)}
	if saved {
		savedSnapshot = key.snapshot
	}
	payload, err, verify := loadSourceIndex(r.Context(), key, saved, func(ctx context.Context) (standards.SourceIndex, error) {
		index, err := s.indexEditorDraft(ctx, key, files, saved)
		if err == nil {
			err = s.checkSourceIndexSnapshot(ctx, savedSnapshot, false)
		}
		if err == nil {
			if current, problem := s.projectRunner(); problem != nil || current != runner {
				err = errSourceIndexChanged
			}
		}
		return index, err
	})
	if err == nil && generation != s.indexGeneration.Load() {
		err = errSourceIndexChanged
	}
	respondSourceIndex(w, r.Context(), key, payload, err, verify, nil)
}

func (s *Server) indexEditorDraft(ctx context.Context, key sourceIndexKey, files map[string]string, saved bool) (standards.SourceIndex, error) {
	if !saved {
		if prior := previousSourceGraph(key); prior != nil {
			graph, err := s.updateSourceGraph(ctx, key, files, prior, false)
			if err == nil {
				return graph.editorIndex(key.file)
			}
			if !sourceGraphBudgetExceeded(ctx, err) {
				return standards.SourceIndex{}, err
			}
		}
	}
	index, err := key.runner.IndexSource(ctx, files, key.file)
	if !errors.Is(err, standards.ErrBusy) {
		s.indexRuns.Add(1)
	}
	return index, err
}

func writeSourceIndex(w http.ResponseWriter, ctx context.Context, key sourceIndexKey, saved bool, load func(context.Context) (standards.SourceIndex, error)) {
	payload, err, verify := loadSourceIndex(ctx, key, saved, load)
	respondSourceIndex(w, ctx, key, payload, err, verify, nil)
}

func loadSourceIndex(ctx context.Context, key sourceIndexKey, saved bool, load func(context.Context) (standards.SourceIndex, error)) ([]byte, error, bool) {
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
	return payload, err, verify
}

func addSourceIndexTiming(w http.ResponseWriter, phase string, elapsed time.Duration) {
	timing := fmt.Sprintf("%s;dur=%.3f", phase, elapsed.Seconds()*1000)
	if previous := w.Header().Get("Server-Timing"); previous != "" {
		timing = previous + ", " + timing
	}
	w.Header().Set("Server-Timing", timing)
}

func respondSourceIndex(w http.ResponseWriter, ctx context.Context, key sourceIndexKey, payload []byte, err error, verify bool, saved *savedSourceReceipt) {
	if err == nil {
		err = ctx.Err()
	}
	if err == nil && saved != nil && saved.generation != key.project.indexGeneration.Load() {
		err = errSourceIndexChanged
	}
	if err != nil {
		if ctx.Err() == nil {
			writeSourceIndexError(w, err)
		}
		return
	}
	if verify {
		started := time.Now()
		identity := key.runner.Identity()
		addSourceIndexTiming(w, "standards", time.Since(started))
		if identity.State != "verified" {
			writeError(w, http.StatusServiceUnavailable, identity.Error, nil)
			return
		}
		if saved != nil {
			if saved.generation != key.project.indexGeneration.Load() {
				writeSourceIndexError(w, errSourceIndexChanged)
				return
			}
			w.Header().Set("SkyView-Source-Revision", saved.fileRevision)
			w.Header().Set("SkyView-Project-Source-Revision", hex.EncodeToString(key.snapshot[:]))
			w.Header().Set("SkyView-Source-Standards", identity.LockSHA256)
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	_, _ = w.Write(payload)
}

func writeSourceIndexError(w http.ResponseWriter, err error) {
	if errors.Is(err, standards.ErrBusy) || errors.Is(err, context.Canceled) || errors.Is(err, errSourceIndexChanged) {
		w.Header().Set("Retry-After", "1")
		writeError(w, http.StatusTooManyRequests, "The project index is being updated. Try again shortly.", nil)
		return
	}
	if errors.Is(err, context.DeadlineExceeded) {
		writeError(w, http.StatusServiceUnavailable, indexFailure(standards.SourceIndexNative, err).Message, nil)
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

func (s *Server) handleReadProjectSource(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	base, kerML := strings.CutSuffix(name, ".kerml")
	if !projects.ModelPath(name) && !(kerML && projects.ModelPath(base+".sysml")) {
		writeError(w, http.StatusBadRequest, "Invalid project model source path", nil)
		return
	}
	data, err := s.readProjectFile(name, maxFileSize)
	if err != nil {
		writeError(w, http.StatusNotFound, "Model source is unavailable", nil)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"content": string(data)})
}
