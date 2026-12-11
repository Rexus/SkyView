package server

import (
	"net/http"

	"github.com/Rexus/SkyView/internal/sysml"
)

func (s *Server) handleAddRelationship(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	var req sysml.RelationshipDeclaration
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
	if r.Header.Get("If-Match") != revisionOf(src) {
		writeError(w, http.StatusConflict, "source changed; reopen the model before adding a relationship", nil)
		return
	}
	before := s.projectModel(name, src)
	out, model, id, err := sysml.AddRelationship(src, before, req)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), model.Diagnostics)
		return
	}
	if err := s.writeFile(name, out); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	response := s.makeFileResponse(name, out)
	response.AddedElementID = id
	writeJSON(w, http.StatusOK, response)
}

func (s *Server) handleRetargetRelationship(w http.ResponseWriter, r *http.Request) {
	if s.example != nil {
		writeError(w, http.StatusForbidden, "This example is read-only. Duplicate it to make changes.", nil)
		return
	}
	name := r.PathValue("name")
	var req sysml.RelationshipRetarget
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
	if r.Header.Get("If-Match") != revisionOf(src) {
		writeError(w, http.StatusConflict, "source changed; reopen the model before editing relationship endpoints", nil)
		return
	}
	files, err := s.nativeSnapshotLocked(name, nil)
	if err != nil || files[name] != src {
		writeError(w, http.StatusConflict, "could not verify the current project sources before editing relationship endpoints", nil)
		return
	}
	before := sysml.Parse(src)
	if s.recursive {
		before = sysml.ParseProject(name, src, files)
	}
	if relationship := before.Element(req.ID); s.recursive && relationship != nil && relationship.File != name {
		writeError(w, http.StatusUnprocessableEntity, "could not verify the relationship's owning project file", nil)
		return
	}
	out, model, err := sysml.RetargetRelationship(src, before, req)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), model.Diagnostics)
		return
	}
	if out == src {
		writeJSON(w, http.StatusOK, s.makeFileResponse(name, src))
		return
	}
	plan, err := s.prepareProjectEdit(name, files, out, s.relationshipViewRetargeter(name, out, req.ID, files, before, model))
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), nil)
		return
	}
	if err := s.applyProjectEdit(w, plan); err != nil {
		writeError(w, http.StatusConflict, err.Error(), nil)
	}
}
