package server

import (
	"net/http"
)

type viewMember struct {
	ID            string `json:"id"`
	Key           string `json:"key"`
	Name          string `json:"name"`
	Kind          string `json:"kind"`
	File          string `json:"file,omitempty"`
	DeclarationID string `json:"declarationId,omitempty"`
}

func (s *Server) handleViewMembers(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	name := r.PathValue("name")
	source, err := s.readFile(name)
	if err != nil {
		writeError(w, 404, "model file not found", nil)
		return
	}
	if r.Header.Get("If-Match") != revisionOf(source) {
		writeError(w, 409, "model changed; reload before browsing view elements", nil)
		return
	}
	model := s.projectModel(name, source)
	parent, err := model.Select(r.URL.Query().Get("parent"))
	if err != nil {
		writeError(w, 422, err.Error(), nil)
		return
	}
	members := []viewMember{}
	for _, e := range model.ViewMembers(parent) {
		switch e.Kind {
		case "part", "item", "package", "requirement":
			if !e.Implicit {
				members = append(members, viewMember{e.ID, e.ViewKey(), e.QName, e.Kind, e.File, e.DeclarationID})
			}
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, members)
}
