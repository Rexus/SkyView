package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Rexus/SkyView/internal/standards"
)

type moveFilePreview struct {
	Token            string   `json:"token"`
	SourceFile       string   `json:"sourceFile"`
	File             string   `json:"file"`
	OldQualifiedName string   `json:"oldQualifiedName"`
	NewQualifiedName string   `json:"newQualifiedName"`
	MovedElementID   string   `json:"movedElementId"`
	ReferenceCount   int      `json:"referenceCount"`
	AffectedFiles    []string `json:"affectedFiles"`
	AffectedViews    []string `json:"affectedViews"`
	edit             *projectEdit
	newFile          bool
	newPackage       string
	expires          time.Time
}

type moveFileRefusal struct {
	message     string
	diagnostics []standards.Diagnostic
}

func (e *moveFileRefusal) Error() string { return e.message }

func (s *Server) requireMoveFileWorkspace(w http.ResponseWriter) bool {
	if s.example != nil {
		writeError(w, http.StatusForbidden, "This example is read-only. Duplicate it to make changes.", nil)
		return false
	}
	if !s.recursive {
		writeError(w, http.StatusUnprocessableEntity, "Open the model in a project to move declarations between files.", nil)
		return false
	}
	dir, err := s.projectDirectory().Open()
	if err != nil {
		writeError(w, http.StatusConflict, "The project folder could not be opened.", nil)
		return false
	}
	defer dir.Close()
	if localFolderReadOnly(dir) {
		writeError(w, http.StatusForbidden, "The project is on a read-only mount.", nil)
		return false
	}
	return true
}

func (s *Server) handleMoveFilePreview(w http.ResponseWriter, r *http.Request) {
	if !s.requireMoveFileWorkspace(w) {
		return
	}
	var request struct {
		ID          string              `json:"id"`
		Destination moveFileDestination `json:"destination"`
	}
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	name := r.PathValue("name")
	files, err := s.nativeSnapshot(name, nil)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	if r.Header.Get("If-Match") != revisionOf(files[name]) {
		writeError(w, http.StatusConflict, "The saved source changed. Reopen it before previewing the move.", nil)
		return
	}
	if err := s.checkMoveFileDestination(name, request.Destination, files); err != nil {
		writeError(w, http.StatusConflict, err.Error(), nil)
		return
	}
	if err := s.checkMoveFileNaming(request.Destination); err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	runner, err := s.projectRunner()
	if err != nil {
		writeRenameCheckError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	source, err := s.planMovedFileSource(ctx, runner, files, name, request.ID, request.Destination)
	if err != nil {
		if r.Context().Err() != nil {
			return
		}
		if ctx.Err() == context.DeadlineExceeded {
			writeRenameCheckError(w, standards.ErrBusy)
			return
		}
		var refused *moveFileRefusal
		if errors.As(err, &refused) {
			writeError(w, http.StatusUnprocessableEntity, refused.Error(), refused.diagnostics)
		} else {
			writeRenameCheckError(w, err)
		}
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if ctx.Err() != nil {
		writeRenameCheckError(w, standards.ErrBusy)
		return
	}
	current, err := s.nativeSnapshotLocked(name, nil)
	if err != nil || standards.SnapshotHash(current) != standards.SnapshotHash(files) {
		writeError(w, http.StatusConflict, "Project source changed during the preview. Reload it before moving the declaration.", nil)
		return
	}
	if err := s.checkMoveFileDestination(name, request.Destination, current); err != nil {
		writeError(w, http.StatusConflict, err.Error(), nil)
		return
	}
	if err := s.checkMoveFileNaming(request.Destination); err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	preview, err := s.prepareMoveFile(name, files, source, runner, request.Destination.NewFile)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error(), nil)
		return
	}
	preview.Token = randomSuffix(24)
	preview.newPackage = request.Destination.Package
	preview.expires = time.Now().Add(10 * time.Minute)
	s.moveFilePreview = preview
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, preview)
}

func (s *Server) handleMoveFileApply(w http.ResponseWriter, r *http.Request) {
	if !s.requireMoveFileWorkspace(w) {
		return
	}
	var request struct{ Token string }
	if err := decodeJSON(r, &request); err != nil {
		writeError(w, http.StatusBadRequest, err.Error(), nil)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	name := r.PathValue("name")
	preview := s.moveFilePreview
	if preview == nil || request.Token == "" || request.Token != preview.Token || preview.SourceFile != name || time.Now().After(preview.expires) {
		writeError(w, http.StatusConflict, "This move preview expired. Preview the move again.", nil)
		return
	}
	if r.Header.Get("If-Match") != revisionOf(preview.edit.source[name]) {
		writeError(w, http.StatusConflict, "The saved source changed. Reopen it before applying the move.", nil)
		return
	}
	destination := moveFileDestination{File: preview.File, NewFile: preview.newFile, Package: preview.newPackage}
	if err := s.checkMoveFileDestination(name, destination, preview.edit.source); err != nil {
		writeError(w, http.StatusConflict, err.Error(), nil)
		return
	}
	if err := s.checkMoveFileNaming(destination); err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	if err := s.applyProjectEdit(w, preview.edit); err != nil {
		writeError(w, http.StatusConflict, fmt.Sprintf("Could not apply Move to file: %v", err), nil)
		return
	}
	s.moveFilePreview = nil
}
