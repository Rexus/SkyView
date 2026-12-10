package server

import (
	"net/http"

	"github.com/Rexus/SkyView/internal/sysml"
)

func (s *Server) handleFlowEndpoints(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	s.mu.Lock()
	defer s.mu.Unlock()
	source, err := s.readFile(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error(), nil)
		return
	}
	if r.Header.Get("If-Match") != revisionOf(source) {
		writeError(w, http.StatusConflict, "source changed; reopen the model before choosing flow endpoints", nil)
		return
	}
	model := s.projectModel(name, source)
	parent := r.URL.Query().Get("parent")
	endpoints, err := sysml.FlowEndpoints(source, model, parent)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), nil)
		return
	}
	result := struct {
		Endpoints []sysml.FlowEndpoint `json:"endpoints"`
		SourceID  string               `json:"sourceId,omitempty"`
		TargetID  string               `json:"targetId,omitempty"`
		PayloadID string               `json:"payloadId,omitempty"`
	}{Endpoints: endpoints}
	if id := r.URL.Query().Get("relationship"); id != "" {
		rel := model.Element(id)
		if rel == nil || !model.Owns(id) || rel.Kind != "flow" || rel.ParentID != parent || rel.TypeID == "" {
			writeError(w, http.StatusUnprocessableEntity, "select a typed flow owned by this scope", nil)
			return
		}
		result.SourceID, result.TargetID = sysml.SelectedFlowEndpoints(source, rel, endpoints)
		result.PayloadID = rel.TypeID
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, result)
}
