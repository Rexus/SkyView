package server

import (
	"fmt"
	"net/http"

	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

type elementDeletionImpact struct {
	OwnedDeclarations int      `json:"ownedDeclarations"`
	Blockers          []string `json:"blockers"`
}

func (s *Server) handleElementDeletionImpact(w http.ResponseWriter, r *http.Request) {
	s.deleteModelElement(w, r, true)
}

func (s *Server) handleDeleteElement(w http.ResponseWriter, r *http.Request) {
	s.deleteModelElement(w, r, false)
}

func (s *Server) deleteModelElement(w http.ResponseWriter, r *http.Request, preview bool) {
	name, id := r.PathValue("name"), r.URL.Query().Get("id")
	if id == "" {
		writeError(w, http.StatusBadRequest, "element id is required", nil)
		return
	}
	if s.example != nil {
		writeError(w, http.StatusForbidden, "This example is read-only. Duplicate it to make changes.", nil)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	source, err := s.readFile(name)
	if err != nil {
		writeError(w, http.StatusNotFound, err.Error(), nil)
		return
	}
	if expected := r.Header.Get("If-Match"); (preview || expected != "") && expected != revisionOf(source) {
		writeError(w, http.StatusConflict, "Source changed. Reopen the model before deleting an element.", nil)
		return
	}
	model := s.projectModel(name, source)
	target := model.Element(id)
	if target == nil || !model.Owns(id) {
		writeError(w, http.StatusUnprocessableEntity, "Select a declaration owned by this model file.", nil)
		return
	}
	if s.recursive && target.Kind != "root" && target.File != name {
		writeError(w, http.StatusUnprocessableEntity, "Could not load the project sources needed to check deletion.", nil)
		return
	}
	candidate, err := sysml.DeleteElement(source, model, id)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), model.Diagnostics)
		return
	}
	impact := s.elementDeletionImpact(name, model, target)
	if preview {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, impact)
		return
	}
	if len(impact.Blockers) != 0 {
		writeError(w, http.StatusUnprocessableEntity, impact.Blockers[0], nil)
		return
	}
	checked, err := sysml.ValidateEdit(model, candidate)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), checked.Diagnostics)
		return
	}
	current, err := s.readFile(name)
	if err != nil || current != source {
		writeError(w, http.StatusConflict, "Source changed during the deletion check. Reopen the model.", nil)
		return
	}
	if err := s.writeFile(name, candidate); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, s.makeFileResponse(name, candidate))
}

func (s *Server) elementDeletionImpact(name string, model *sysml.Model, target *sysml.Element) elementDeletionImpact {
	impact := elementDeletionImpact{Blockers: []string{}}
	removed := map[string]bool{target.ID: true}
	for _, element := range model.Elements {
		if !element.Implicit && element.ID != target.ID && model.ContainsSelection(target, element) {
			removed[element.ID] = true
			impact.OwnedDeclarations++
		}
	}
	inside := target.Spans.Decl
	localReferences := 0
	for _, ref := range model.References {
		if ref.Span.Start >= inside.Start && ref.Span.End <= inside.End {
			continue
		}
		if removed[ref.ElementID] || model.Occurrences[ref.ElementID] != nil && removed[model.Occurrences[ref.ElementID].DeclarationID] {
			localReferences++
		}
	}
	if localReferences != 0 {
		impact.Blockers = append(impact.Blockers, fmt.Sprintf("Update the %d inbound references in %s before deleting this declaration.", localReferences, name))
	}
	for _, file := range model.SiblingReferenceFiles(target.ID) {
		impact.Blockers = append(impact.Blockers, fmt.Sprintf("Update references in %s before deleting this declaration.", file))
	}
	selections := make(map[string]bool)
	selected := func(key string) bool {
		if key == "" {
			return false
		}
		if found, ok := selections[key]; ok {
			return found
		}
		element, err := model.Select(key)
		found := err == nil && (removed[element.ID] || removed[element.DeclarationID])
		selections[key] = found
		return found
	}
	problems := s.visitStoredProjectViews(name, func(file, label string, view views.View) {
		if viewSelectsDeletedElement(view, selected) {
			impact.Blockers = append(impact.Blockers, fmt.Sprintf("Remove the selection from %s %q in %s first.", label, view.Title, file))
		}
	})
	impact.Blockers = append(impact.Blockers, problems...)
	return impact
}

func viewSelectsDeletedElement(view views.View, selected func(string) bool) bool {
	if selected(view.Subject) {
		return true
	}
	for _, node := range view.Nodes {
		if selected(node.Element) || selected(node.Parent) {
			return true
		}
	}
	for _, edge := range view.Edges {
		if selected(edge.Element) || selected(edge.From) || selected(edge.To) {
			return true
		}
	}
	for _, boundary := range view.Boundaries {
		if selected(boundary.Parent) {
			return true
		}
	}
	return false
}
