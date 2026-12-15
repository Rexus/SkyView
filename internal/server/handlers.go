package server

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path"
	"strings"
	"time"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

// FileResponse is the complete document state returned to the client.
type FileResponse struct {
	Name                string                      `json:"name"`
	Content             string                      `json:"content"`
	Model               *sysml.Model                `json:"model"`
	Diagnostics         []sysml.Diagnostic          `json:"diagnostics"`
	Revision            string                      `json:"revision"`
	DiagramNodes        *map[string]views.SceneNode `json:"diagramNodes,omitempty"`
	ProjectionRevision  string                      `json:"projectionRevision,omitempty"`
	AddedElementID      string                      `json:"addedElementId,omitempty"`
	AddedRelationshipID string                      `json:"addedRelationshipId,omitempty"`
	RenameUndoToken     string                      `json:"renameUndoToken,omitempty"`
	RenamedElementID    string                      `json:"renamedElementId,omitempty"`
	ProjectEditToken    string                      `json:"projectEditToken,omitempty"`
	AffectedViewFiles   []string                    `json:"affectedViewFiles,omitempty"`
	MovedElementID      string                      `json:"movedElementId,omitempty"`
}

func (s *Server) makeFileResponse(name, content string) FileResponse {
	return s.makeFileResponseAtRevision(name, content, "")
}

func (s *Server) makeFileResponseAtRevision(name, content, revision string) FileResponse {
	m, projectionRevision := s.projectProjectionAtRevision(name, content, revision)
	return projectedFileResponse(name, content, m, projectionRevision)
}

func projectedFileResponse(name, content string, model *sysml.Model, projectionRevision string) FileResponse {
	return FileResponse{
		Name:               name,
		Content:            content,
		Model:              model,
		Diagnostics:        model.Diagnostics,
		Revision:           revisionOf(content),
		ProjectionRevision: projectionRevision,
	}
}

func (s *Server) handleListFiles(w http.ResponseWriter, r *http.Request) {
	started := time.Now()
	var files []FileInfo
	observed := false
	if r.URL.Query().Get("observed") == "1" {
		var status string
		files, status = s.observedModelFiles()
		s.scheduleSourceIndexInventory(true)
		observed = status == "ready"
		w.Header().Add("Server-Timing", fmt.Sprintf(`inventory;desc="%s"`, status))
		if s.indexInventoryBusy.Load() || s.indexInventoryQueued.Load() {
			w.Header().Add("Server-Timing", `inventory-refresh;desc="pending"`)
		}
	}
	source := "observed"
	if !observed {
		source = "fresh"
		var err error
		files, err = s.listFiles()
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), nil)
			return
		}
	}
	if len(files) > 0 {
		s.prioritizeColdSourceIndex()
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Add("Server-Timing", fmt.Sprintf(`files;dur=%.6f;desc="%s"`, time.Since(started).Seconds()*1000, source))
	response := map[string]any{"files": files}
	if revision := s.indexSource.Load(); revision != nil {
		response["sourceRevision"] = *revision
	}
	if projection := s.indexProjection.Load(); projection != nil {
		response["projectionRevision"] = projection.revision
	}
	if progress := s.indexProgress.Load(); progress != nil {
		status := *progress
		status.addElapsed(time.Now())
		status.NativeRuns = s.indexRuns.Load()
		status.IndexedFiles = s.indexFiles.Load()
		status.WatchEvents = s.indexWatchEvents.Load()
		status.Watching = s.indexWatchActive.Load()
		if inventory := s.indexInventory.Load(); inventory != nil {
			status.InventoryState = inventory.State
			status.InventoryCount = len(inventory.Files)
		}
		response["sourceIndex"] = status
	} else if s.indexWake != nil && len(files) > 0 {
		response["sourceIndex"] = projectIndexProgress{State: "queued", Phase: standards.SourceIndexQueue}
	}
	if s.defaultView != nil {
		response["defaultView"] = s.defaultView
	}
	writeJSON(w, http.StatusOK, response)
}

type createFileRequest struct {
	Name    string  `json:"name"`
	Content *string `json:"content"`
}

func (s *Server) handleCreateFile(w http.ResponseWriter, r *http.Request) {
	var req createFileRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	if !validFileName(req.Name) {
		writeError(w, http.StatusBadRequest, "invalid model path; use a project-relative path ending in .sysml", nil)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	_, pathErr := s.filePath(req.Name)
	if pathErr != nil {
		writeError(w, http.StatusBadRequest, pathErr.Error(), nil)
		return
	}
	settings, err := s.authoringNaming()
	if err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	if err := settings.CheckGuidedName(projects.NamingFiles, strings.TrimSuffix(path.Base(req.Name), ".sysml")); err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	directory := s.projectDirectory()
	if err := directory.CheckNewPath(req.Name, func(segment string) error {
		return settings.CheckGuidedName(projects.NamingDirectories, segment)
	}); err != nil {
		status := http.StatusUnprocessableEntity
		if errors.Is(err, os.ErrExist) {
			status = http.StatusConflict
		}
		writeError(w, status, err.Error(), nil)
		return
	}
	content := authoredStarterModel(req.Name, settings)
	if req.Content != nil {
		content = *req.Content
	}
	if len(content) > maxFileSize {
		writeError(w, 400, "file content exceeds the model limit", nil)
		return
	}
	if err := directory.CreateFile(req.Name, []byte(content), 0o644, 0o755); err != nil {
		status := http.StatusInternalServerError
		if errors.Is(err, os.ErrExist) {
			status = http.StatusConflict
		}
		writeError(w, status, err.Error(), nil)
		return
	}
	s.invalidateSourceIndex()
	writeJSON(w, http.StatusCreated, s.makeFileResponse(req.Name, content))
}

// Release the project lock before serializing a potentially large document.
func (s *Server) readNavigationFile(w http.ResponseWriter, r *http.Request) (FileResponse, error) {
	started := time.Now()
	s.mu.RLock()
	defer s.mu.RUnlock()
	lockWait := time.Since(started)
	name := r.PathValue("name")
	content, err := s.readFile(name)
	if err != nil {
		return FileResponse{}, err
	}
	if r.Method == http.MethodHead {
		return FileResponse{Revision: revisionOf(content)}, nil
	}
	started = time.Now()
	response := s.makeFileResponseAtRevision(name, content, r.Header.Get(projectionRevisionHeader))
	w.Header().Set("Server-Timing", fmt.Sprintf("lock;dur=%.6f, projection;dur=%.6f",
		lockWait.Seconds()*1000, time.Since(started).Seconds()*1000))
	return response, nil
}

func (s *Server) handleGetFile(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	response, err := s.readNavigationFile(w, r)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error(), nil)
		return
	}
	if r.Method == http.MethodHead {
		w.Header().Set("SkyView-Source-Revision", response.Revision)
		w.WriteHeader(http.StatusOK)
		return
	}
	if tag := s.navigationTag(response.Name, response.ProjectionRevision, "", nil, nil); tag != "" {
		w.Header().Set("ETag", tag)
		if r.Header.Get("If-None-Match") == tag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	writeJSON(w, http.StatusOK, response)
}

type saveFileRequest struct {
	Content string `json:"content"`
}

func (s *Server) handleSaveFile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var req saveFileRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	if len(req.Content) > maxFileSize {
		writeError(w, http.StatusRequestEntityTooLarge, "file is too large", nil)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.readFile(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error(), nil)
		return
	}
	if expected := r.Header.Get("If-Match"); expected != "" && expected != revisionOf(current) {
		writeError(w, http.StatusConflict, "The saved source changed. Reopen it before saving.", nil)
		return
	}
	if err := s.writeFile(name, req.Content); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, s.makeFileResponse(name, req.Content))
}

func (s *Server) handleDeleteFile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	s.mu.Lock()
	defer s.mu.Unlock()
	if expected := r.Header.Get("If-Match"); expected != "" {
		current, err := s.readFile(name)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error(), nil)
			return
		}
		if expected != revisionOf(current) {
			writeError(w, http.StatusConflict, "The saved source changed. Reopen the model before deleting it.", nil)
			return
		}
	}
	if err := s.deleteFile(name); err != nil {
		writeError(w, http.StatusNotFound, err.Error(), nil)
		return
	}
	s.invalidateSourceIndex()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDownloadFile(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	s.mu.Lock()
	content, err := s.readFile(name)
	s.mu.Unlock()
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error(), nil)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", name))
	_, _ = w.Write([]byte(content))
}

func (s *Server) handleValidate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Content             *string `json:"content"`
		IncludeModel        bool    `json:"includeModel"`
		IncludeDiagramNodes bool    `json:"includeDiagramNodes"`
	}
	var requestErr error
	if r.ContentLength != 0 {
		requestErr = decodeJSON(r, &req)
	}
	if requestErr == nil && req.IncludeModel {
		w.Header().Set("Cache-Control", "no-store")
	}
	if requestErr == nil && req.IncludeDiagramNodes && req.IncludeModel && req.Content != nil {
		release := waitForDraftProjection(r.Context())
		if release == nil {
			return
		}
		defer release()
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if r.Context().Err() != nil {
		return
	}
	name := r.PathValue("name")
	content, err := s.readFile(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error(), nil)
		return
	}
	if requestErr != nil {
		writeError(w, http.StatusBadRequest, requestErr.Error(), nil)
		return
	}
	if req.IncludeDiagramNodes && (!req.IncludeModel || req.Content == nil) {
		writeError(w, http.StatusBadRequest, "draft diagram nodes require content and includeModel", nil)
		return
	}
	if req.IncludeModel && r.Header.Get("If-Match") != revisionOf(content) {
		writeError(w, http.StatusConflict, "The saved source changed. Reopen it before reviewing this draft.", nil)
		return
	}
	if r.Context().Err() != nil {
		return
	}
	started := time.Now()
	var resp FileResponse
	if req.IncludeDiagramNodes {
		parse, status, err := s.draftProjectProjection(name, content)
		if err != nil {
			writeError(w, status, err.Error(), nil)
			return
		}
		if r.Context().Err() != nil {
			return
		}
		resp = projectedFileResponse(name, *req.Content, parse(*req.Content), "")
	} else {
		if req.Content != nil {
			content = *req.Content
		}
		resp = s.makeFileResponse(name, content)
	}
	w.Header().Set("Server-Timing", fmt.Sprintf("model;dur=%.6f", time.Since(started).Seconds()*1000))
	if req.IncludeModel {
		if r.Context().Err() != nil {
			return
		}
		if req.IncludeDiagramNodes && !hasProjectionErrors(resp.Model) {
			palette, err := s.diagramPreviewPalette(r)
			if err != nil {
				writeError(w, http.StatusUnprocessableEntity, err.Error(), nil)
				return
			}
			nodes := views.ModelNodes(resp.Model, palette)
			resp.DiagramNodes = &nodes
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"diagnostics": resp.Diagnostics,
		"revision":    resp.Revision,
	})
}

func (s *Server) handleAddElement(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var req struct {
		Parent   string `json:"parent"`
		LinkTo   string `json:"linkTo"`
		LinkKind string `json:"linkKind"`
		sysml.ElementDeclaration
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	kind := strings.TrimSpace(req.Kind)
	caseMember := sysml.IsCaseMemberKind(kind)
	if caseMember && (req.LinkTo != "" || req.LinkKind != "") {
		writeError(w, http.StatusUnprocessableEntity, "case member edits take one selected declaration", nil)
		return
	}
	if req.LinkKind != "" && req.LinkTo == "" {
		writeError(w, http.StatusUnprocessableEntity, "select an existing element for the requested link", nil)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	src, err := s.readFile(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error(), nil)
		return
	}
	if expected := r.Header.Get("If-Match"); (expected != "" || req.LinkTo != "" || caseMember || kind == "comment" ||
		kind == "metadata" || req.About != "") && expected != revisionOf(src) {
		writeError(w, http.StatusConflict, "source changed; reopen the model before adding an element", nil)
		return
	}
	m := s.projectModel(name, src)
	if req.Parent != "" && !m.Owns(req.Parent) {
		writeError(w, 422, "Select an element in this model file", nil)
		return
	}
	settings, err := s.authoringNaming()
	if err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	if chosen := strings.TrimSpace(req.Name); chosen != "" {
		if err := settings.CheckGuidedName(declarationNamingCategory(kind, req.IsDef), chosen); err != nil {
			writeError(w, 422, err.Error(), nil)
			return
		}
	}
	out, outModel, added, err := sysml.CreateElementWithNaming(src, m, req.Parent, req.ElementDeclaration, declarationNameStyle(settings))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), outModel.Diagnostics)
		return
	}
	var relation string
	if req.LinkTo != "" {
		out, outModel, relation, err = sysml.AddCreatedRelationship(out, outModel, req.Parent, added, req.LinkTo, req.LinkKind)
		if err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error(), outModel.Diagnostics)
			return
		}
	}
	if kind == "objective" {
		for _, child := range outModel.Children(added) {
			if child.Kind == "verify" && child.RequirementID == req.TargetID {
				relation = child.ID
				break
			}
		}
	}
	if out != src {
		if err := s.writeFile(name, out); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), nil)
			return
		}
	}
	response := s.makeFileResponse(name, out)
	response.AddedElementID = added
	response.AddedRelationshipID = relation
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleElementName(w http.ResponseWriter, r *http.Request) {
	file := r.PathValue("name")
	var req struct {
		Content string `json:"content"`
		Offset  int    `json:"offset"`
		Kind    string `json:"kind"`
		IsDef   bool   `json:"isDef"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	if req.Offset < 0 || req.Offset > len(req.Content) {
		writeError(w, http.StatusBadRequest, "invalid source position", nil)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.readFile(file); err != nil {
		writeError(w, http.StatusNotFound, err.Error(), nil)
		return
	}
	model := s.projectModel(file, req.Content)
	settings, err := s.authoringNaming()
	if err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	name, err := sysml.StyledElementName(model, sysml.DeclarationOwner(model, req.Offset), req.Kind, req.IsDef, declarationNameStyle(settings))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"name": name})
}

type patchElementRequest struct {
	ID           string  `json:"id"`
	Name         *string `json:"name"`
	Type         *string `json:"type"`
	Doc          *string `json:"doc"`
	CommentText  *string `json:"commentText"`
	Value        *string `json:"value"`
	Multiplicity *string `json:"multiplicity"`
}

func (s *Server) handlePatchElement(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var req patchElementRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	if req.ID == "" {
		writeError(w, http.StatusBadRequest, "element id is required", nil)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	src, err := s.readFile(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error(), nil)
		return
	}
	if expected := r.Header.Get("If-Match"); (expected != "" || req.CommentText != nil) && expected != revisionOf(src) {
		writeError(w, http.StatusConflict, "source changed; reopen the model before editing an element", nil)
		return
	}
	original := src
	m := s.projectModel(name, src)
	e := m.Element(req.ID)
	if !m.Owns(req.ID) {
		writeError(w, http.StatusNotFound, "element not found", nil)
		return
	}
	if (e.Kind == "comment" || e.Kind == "metadata") && r.Header.Get("If-Match") == "" {
		writeError(w, http.StatusConflict, "source revision is required before editing an annotation", nil)
		return
	}
	if req.Name != nil && *req.Name != e.Name && m.SiblingUses(req.ID) {
		writeError(w, 422, "Use Rename symbol in Code to update references in other project files.", nil)
		return
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) != e.Name {
		if err := s.checkAuthoringName(declarationNamingCategory(e.Kind, e.IsDef), strings.TrimSpace(*req.Name)); err != nil {
			writeError(w, 422, err.Error(), nil)
			return
		}
	}

	apply := func(fn func(string, *sysml.Model) (string, error)) error {
		out, err := fn(src, m)
		if err != nil {
			return err
		}
		next, err := sysml.ValidateEdit(m, out)
		if err != nil {
			return err
		}
		src, m = out, next
		return nil
	}

	// Apply non-identity edits first: renaming changes the element id, so it
	// must come last.
	if req.Type != nil && *req.Type != src[e.Spans.Type.Start:e.Spans.Type.End] {
		if err := apply(func(s string, mm *sysml.Model) (string, error) {
			return sysml.SetType(s, mm, req.ID, *req.Type)
		}); err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error(), m.Diagnostics)
			return
		}
		if err := sysml.CheckAuthoringType(m, req.ID); err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error(), m.Diagnostics)
			return
		}
	}
	if req.Multiplicity != nil {
		if err := apply(func(s string, mm *sysml.Model) (string, error) {
			return sysml.SetMultiplicity(s, mm, req.ID, *req.Multiplicity)
		}); err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error(), m.Diagnostics)
			return
		}
	}
	if req.Doc != nil && *req.Doc != e.Doc {
		if err := apply(func(s string, mm *sysml.Model) (string, error) {
			return sysml.SetDoc(s, mm, req.ID, *req.Doc)
		}); err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error(), m.Diagnostics)
			return
		}
	}
	if req.CommentText != nil {
		if err := apply(func(s string, mm *sysml.Model) (string, error) {
			return sysml.SetCommentText(s, mm, req.ID, *req.CommentText)
		}); err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error(), m.Diagnostics)
			return
		}
	}
	if req.Value != nil && *req.Value != e.Value {
		if err := apply(func(s string, mm *sysml.Model) (string, error) {
			return sysml.SetValue(s, mm, req.ID, *req.Value)
		}); err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error(), m.Diagnostics)
			return
		}
	}
	if req.Name != nil && *req.Name != e.Name {
		if err := apply(func(s string, mm *sysml.Model) (string, error) {
			return sysml.RenameElement(s, mm, req.ID, *req.Name)
		}); err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error(), m.Diagnostics)
			return
		}
	}
	if src != original {
		if err := s.writeFile(name, src); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), nil)
			return
		}
	}
	writeJSON(w, http.StatusOK, s.makeFileResponse(name, src))
}

type addConnectionRequest struct {
	Parent string              `json:"parent"`
	Name   string              `json:"name"`
	Source string              `json:"source"`
	Target string              `json:"target"`
	From   *sysml.PortEndpoint `json:"from"`
	To     *sysml.PortEndpoint `json:"to"`
}

func (s *Server) handleAddConnection(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var req addConnectionRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	src, err := s.readFile(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error(), nil)
		return
	}
	visual := req.From != nil || req.To != nil
	if visual && (req.From == nil || req.To == nil) {
		writeError(w, http.StatusBadRequest, "both port endpoints are required", nil)
		return
	}
	expected := r.Header.Get("If-Match")
	if (visual || expected != "") && expected != revisionOf(src) {
		writeError(w, http.StatusConflict, "source changed; reopen the model before connecting its ports", nil)
		return
	}
	m := s.projectModel(name, src)
	if req.Parent != "" && !m.Owns(req.Parent) || visual && (!m.Owns(req.From.NodeID) || !m.Owns(req.To.NodeID)) {
		writeError(w, 422, "Select connection endpoints in this model file", nil)
		return
	}
	var out string
	var outModel *sysml.Model
	var added string
	if visual {
		out, outModel, added, err = sysml.AddPortConnection(src, m, *req.From, *req.To)
	} else {
		req.Name = strings.TrimSpace(req.Name)
		if req.Name == "" {
			req.Name, err = sysml.NextElementName(m, m.Element(req.Parent), "connection", false)
			if err != nil {
				writeError(w, http.StatusUnprocessableEntity, err.Error(), nil)
				return
			}
		}
		out, err = sysml.AddConnection(src, m, req.Parent, req.Name, req.Source, req.Target)
		outModel = m
		if err == nil {
			outModel, err = sysml.ValidateEdit(m, out)
			element := sysml.DeclaredChild(outModel, req.Parent, req.Name)
			if err == nil && (element == nil || element.SourceID == "" || element.TargetID == "") {
				err = fmt.Errorf("both connection endpoints must resolve in the selected container")
			}
			if element != nil {
				added = element.ID
			}
		}
	}
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), outModel.Diagnostics)
		return
	}
	if err := s.writeFile(name, out); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	response := s.makeFileResponse(name, out)
	response.AddedElementID = added
	writeJSON(w, http.StatusOK, response)
}

type addSatisfyRequest struct {
	Parent      string `json:"parent"`
	Requirement string `json:"requirement"`
	Satisfier   string `json:"satisfier"`
}

func (s *Server) handleAddSatisfy(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var req addSatisfyRequest
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	src, err := s.readFile(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error(), nil)
		return
	}
	if expected := r.Header.Get("If-Match"); expected != "" && expected != revisionOf(src) {
		writeError(w, http.StatusConflict, "source changed; reopen the model before adding a satisfaction link", nil)
		return
	}
	m := s.projectModel(name, src)
	if req.Parent != "" && !m.Owns(req.Parent) {
		writeError(w, 422, "Select an element in this model file", nil)
		return
	}
	out, err := sysml.AddSatisfy(src, m, req.Parent, req.Requirement, req.Satisfier)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), m.Diagnostics)
		return
	}
	outModel, err := sysml.ValidateEdit(m, out)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), outModel.Diagnostics)
		return
	}
	if err := s.writeFile(name, out); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, s.makeFileResponse(name, out))
}

func (s *Server) handleGetLayout(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, err := s.filePath(name); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	b, err := s.readLayout(name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
}

func (s *Server) handlePutLayout(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, err := s.filePath(name); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	body, err := readLimited(r.Body, maxLayoutSize)
	if err != nil {
		writeError(w, http.StatusRequestEntityTooLarge, err.Error(), nil)
		return
	}
	if !json.Valid(body) {
		writeError(w, http.StatusBadRequest, "layout must be valid JSON", nil)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	current, err := s.readLayout(name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	var previous map[string]json.RawMessage
	// An explicit layout replacement can repair old malformed geometry.
	_ = json.Unmarshal(current, &previous)
	choices := previous["arrangements"]
	var next map[string]json.RawMessage
	_ = json.Unmarshal(body, &next)
	if next == nil && choices != nil {
		writeError(w, http.StatusBadRequest, "layout must be an object to keep model arrangements", nil)
		return
	}
	if _, includesChoices := next["arrangements"]; choices != nil || includesChoices {
		// The scoped PATCH owns arrangements, so a stale geometry write cannot replace them.
		if choices != nil {
			next["arrangements"] = choices
		} else {
			delete(next, "arrangements")
		}
		body, err = json.Marshal(next)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error(), nil)
			return
		}
	}
	if err := s.writeLayout(name, body); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleHistory(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if _, err := s.filePath(name); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	revs, err := s.listHistory(name)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"revisions": revs})
}

func (s *Server) handleRestore(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var req struct {
		Revision string `json:"revision"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := s.readFile(name); err != nil {
		writeError(w, http.StatusNotFound, err.Error(), nil)
		return
	}
	content, err := s.readRevision(name, req.Revision)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error(), nil)
		return
	}
	if err := s.writeFile(name, content); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, s.makeFileResponse(name, content))
}

func starterModel(fileName string) string {
	return authoredStarterModel(fileName, projects.DefaultMethodology())
}

func authoredStarterModel(fileName string, settings projects.MethodologySettings) string {
	name := starterPackage(fileName, settings)
	style := declarationNameStyle(settings)
	definition, usage := style("part", true, "System"), style("part", false, "system")
	if usage == definition {
		usage = style("part", false, "systemInstance")
	}
	return fmt.Sprintf(`package %s {
    private import ScalarValues::*;

    doc /* A new SysML v2 model. Use the grid, diagram and requirements views to
           shape the system, or edit the source directly. */

    part def %s {
        doc /* The top-level system. */
    }

    part %s : %s;
}
`, name, definition, usage, definition)
}

func decodeJSON(r *http.Request, v any) error {
	body, err := readLimited(r.Body, maxFileSize)
	if err != nil {
		return err
	}
	if len(strings.TrimSpace(string(body))) == 0 {
		return fmt.Errorf("empty request body")
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	return nil
}
