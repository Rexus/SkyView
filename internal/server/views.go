package server

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

func sharedViewFileName(name string) string {
	preferred, _ := views.SidecarNames(name)
	return preferred
}

func legacyViewFileName(name string) string {
	_, legacy := views.SidecarNames(name)
	return legacy
}

func (s *Server) viewsPath(name string) (string, error) {
	if _, err := s.filePath(name); err != nil {
		return "", fmt.Errorf("invalid model file name")
	}
	sidecar, err := s.projectDirectory().MetadataPath(sharedViewFileName(name), legacyViewFileName(name))
	if err != nil {
		return "", err
	}
	return s.projectDirectory().Resolve(sidecar)
}
func (s *Server) readViews(name string) ([]byte, error) {
	if _, err := s.filePath(name); err != nil {
		return nil, err
	}
	b, err := s.readProjectFile(sharedViewFileName(name), maxLayoutSize)
	if os.IsNotExist(err) {
		return s.readProjectFile(legacyViewFileName(name), maxLayoutSize)
	}
	return b, err
}
func (s *Server) handleViews(w http.ResponseWriter, r *http.Request) {
	s.mu.RLock()
	b, err := s.readViews(r.PathValue("name"))
	s.mu.RUnlock()
	w.Header().Set("Cache-Control", "no-store")
	if err != nil {
		writeError(w, 404, "no shared views for this model", nil)
		return
	}
	tag := revisionOf(string(b))
	w.Header().Set("ETag", tag)
	if r.Header.Get("If-None-Match") == tag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(b)
}
func (s *Server) handleActionFlow(w http.ResponseWriter, r *http.Request) {
	var draft struct {
		Content *string `json:"content"`
	}
	if r.Method == http.MethodPost {
		w.Header().Set("Cache-Control", "no-store")
		if err := decodeJSON(r, &draft); err != nil {
			writeError(w, 400, err.Error(), nil)
			return
		}
		if draft.Content == nil {
			writeError(w, 400, "draft Action flow requires content", nil)
			return
		}
		release := waitForDraftProjection(r.Context())
		if release == nil {
			return
		}
		defer release()
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	name := r.PathValue("name")
	source, err := s.readFile(name)
	if err != nil {
		writeError(w, 404, "model file not found", nil)
		return
	}
	if r.Header.Get("If-Match") != revisionOf(source) {
		writeError(w, 409, "model changed; reload before opening Action flow", nil)
		return
	}
	var model *sysml.Model
	if draft.Content == nil {
		model = s.projectModelAtRevision(name, source, r.Header.Get(projectionRevisionHeader))
	} else {
		if r.Context().Err() != nil {
			return
		}
		parse, status, err := s.draftProjectProjection(name, source)
		if err != nil {
			writeError(w, status, err.Error(), nil)
			return
		}
		if r.Context().Err() != nil {
			return
		}
		model = parse(*draft.Content)
		if r.Context().Err() != nil {
			return
		}
		if hasProjectionErrors(model) {
			writeError(w, 422, "correct the source draft before previewing the diagram", nil)
			return
		}
	}
	view, err := views.NewActionFlow(model, r.URL.Query().Get("scope"))
	if err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, view)
}

func (s *Server) handlePutViews(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	b, err := io.ReadAll(io.LimitReader(r.Body, maxLayoutSize+1))
	if err != nil || len(b) > maxLayoutSize {
		writeError(w, 400, "invalid or oversized view configuration", nil)
		return
	}
	c, err := views.Parse(b)
	if err != nil {
		writeError(w, 400, err.Error(), nil)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p, err := s.viewsPath(name)
	if err != nil {
		writeError(w, 400, err.Error(), nil)
		return
	}
	source, err := s.readFile(name)
	if err != nil {
		writeError(w, 404, err.Error(), nil)
		return
	}
	// Conditional publication prevents attaching a selection to a changed source.
	if r.Header.Get("If-Match") != revisionOf(source) {
		writeError(w, 409, "model changed; read it again before publishing views", nil)
		return
	}
	if r.Header.Get("If-None-Match") == "*" {
		sidecar, err := s.workspaceName(p)
		if err != nil {
			writeError(w, 500, err.Error(), nil)
			return
		}
		if _, readErr := s.projectDirectory().Stat(sidecar); !os.IsNotExist(readErr) {
			writeError(w, 409, "view changed; reload before saving", nil)
			return
		}
	}
	if expected := r.Header.Get("If-View-Match"); expected != "" {
		old, readErr := s.readWorkspaceFile(p, maxLayoutSize)
		if readErr != nil || expected != revisionOf(string(old)) {
			writeError(w, 409, "view changed; reload before saving", nil)
			return
		}
	}
	model := s.projectModel(name, source)
	for _, v := range c.Views {
		if err = v.Validate(model); err != nil {
			writeError(w, 422, err.Error(), nil)
			return
		}
	}
	if err = s.writeWorkspaceFile(p, b); err != nil {
		writeError(w, 500, err.Error(), nil)
		return
	}
	s.savedViewChanges.Add(1)
	s.clearPublishedViewDraft(name, r.Header.Get("If-View-Match"), b)
	w.Header().Set("ETag", revisionOf(string(b)))
	writeJSON(w, 200, map[string]bool{"ok": true})
}
func (s *Server) handleViewSVG(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	s.mu.RLock()
	defer s.mu.RUnlock()
	source, err := s.readFile(name)
	if err != nil {
		writeError(w, 404, err.Error(), nil)
		return
	}
	b, err := s.readViews(name)
	if err != nil {
		writeError(w, 404, "no shared views for this model", nil)
		return
	}
	c, err := views.Parse(b)
	if err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	v, err := c.Find(r.PathValue("view"))
	if err != nil {
		writeError(w, 404, err.Error(), nil)
		return
	}
	palette, _, err := s.readPalette()
	if err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	v.Palette = palette
	svg, err := views.RenderModel(source, v, s.projectModel(name, source))
	if err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(svg)
}

// Preview validates against the exact source revision without publishing layout.
func (s *Server) handlePreviewView(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("draft") == "1" {
		w.Header().Set("Cache-Control", "no-store")
	}
	b, draft, err := readViewPreview(r)
	if err != nil {
		writeError(w, 400, "invalid view configuration", nil)
		return
	}
	config, err := views.Parse(b)
	if err != nil {
		writeError(w, 400, err.Error(), nil)
		return
	}
	if draft != nil {
		release := waitForDraftProjection(r.Context())
		if release == nil {
			return
		}
		defer release()
	}
	started := time.Now()
	s.mu.RLock()
	defer s.mu.RUnlock()
	lockWait := time.Since(started)
	source, err := s.readFile(r.PathValue("name"))
	if err != nil {
		writeError(w, 404, err.Error(), nil)
		return
	}
	if r.Header.Get("If-Match") != revisionOf(source) {
		writeError(w, 409, "model changed; reload before previewing", nil)
		return
	}
	view, err := config.Find(r.URL.Query().Get("view"))
	if err != nil {
		writeError(w, 404, err.Error(), nil)
		return
	}
	palette, err := s.diagramPreviewPalette(r)
	if err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	view.Palette = palette
	started = time.Now()
	var model *sysml.Model
	var revision string
	if draft == nil {
		model, revision = s.projectProjectionAtRevision(r.PathValue("name"), source, r.Header.Get(projectionRevisionHeader))
	} else {
		if r.Context().Err() != nil {
			return
		}
		var status int
		model, view, status, err = s.projectDraftView(r.Context(), r.PathValue("name"), source, *draft, view)
		if r.Context().Err() != nil {
			return
		}
		if err != nil {
			writeError(w, status, err.Error(), nil)
			return
		}
		source = *draft
	}
	projectionTime := time.Since(started)
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Query().Get("format") == "scene" {
		tag := s.navigationTag(r.PathValue("name"), revision, view.ID, b, &palette)
		if tag != "" && tag == r.Header.Get(sceneRevisionHeader) {
			w.Header().Set(sceneRevisionHeader, tag)
			w.Header().Set("Server-Timing", fmt.Sprintf("lock;dur=%.6f, projection;dur=%.6f, scene;desc=\"reused\"",
				lockWait.Seconds()*1000, projectionTime.Seconds()*1000))
			w.WriteHeader(http.StatusNoContent)
			return
		}
		started = time.Now()
		scene, routing, sceneErr := views.TimedModelScene(source, view, model)
		if sceneErr != nil {
			writeError(w, 422, sceneErr.Error(), nil)
			return
		}
		if tag != "" {
			w.Header().Set(sceneRevisionHeader, tag)
		}
		w.Header().Set("Server-Timing", fmt.Sprintf("lock;dur=%.6f, projection;dur=%.6f, scene;dur=%.6f, routing;dur=%.6f",
			lockWait.Seconds()*1000, projectionTime.Seconds()*1000, time.Since(started).Seconds()*1000, routing.Seconds()*1000))
		writeJSON(w, 200, scene)
		return
	}
	svg, err := views.RenderModel(source, view, model)
	if err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.Write(svg)
}

// Interactive node glyphs use the same backend and source revision as file edits.
func (s *Server) handleDiagramNodes(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	s.mu.RLock()
	defer s.mu.RUnlock()
	lockWait := time.Since(started)
	source, err := s.readFile(r.PathValue("name"))
	if err != nil {
		writeError(w, 404, err.Error(), nil)
		return
	}
	if r.Header.Get("If-Match") != revisionOf(source) {
		writeError(w, 409, "model changed; reload diagram", nil)
		return
	}
	palette, err := s.diagramPreviewPalette(r)
	if err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	started = time.Now()
	model := s.projectModelAtRevision(r.PathValue("name"), source, r.Header.Get(projectionRevisionHeader))
	w.Header().Set("Server-Timing", fmt.Sprintf("lock;dur=%.6f, projection;dur=%.6f",
		lockWait.Seconds()*1000, time.Since(started).Seconds()*1000))
	writeJSON(w, 200, views.ModelNodes(model, palette))
}
