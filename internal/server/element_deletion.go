package server

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"time"

	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

type elementDeletionImpact struct {
	OwnedDeclarations int      `json:"ownedDeclarations"`
	Blockers          []string `json:"blockers"`
	OmittedEntries    int      `json:"omittedEntries,omitempty"`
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
	files, err := s.nativeSnapshotLocked(name, nil)
	if err != nil || files[name] != source {
		writeError(w, http.StatusConflict, "Project sources changed or could not be read before checking deletion.", nil)
		return
	}
	project := sysml.ParseProject(name, source, files)
	model := project
	if !s.recursive {
		model = sysml.Parse(source)
	}
	target := model.Element(id)
	if target == nil || !model.Owns(id) {
		writeError(w, http.StatusUnprocessableEntity, "Select a declaration owned by this model file.", nil)
		return
	}
	if s.recursive && target.Kind != "root" && target.File != name {
		writeError(w, http.StatusUnprocessableEntity, "Could not load the project sources needed to check deletion.", nil)
		return
	}
	deletion, err := sysml.PlanElementDeletion(source, model, id)
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), model.Diagnostics)
		return
	}
	candidate, err := sysml.ApplyEdits(source, []sysml.Edit{deletion})
	if err != nil {
		writeError(w, http.StatusUnprocessableEntity, err.Error(), model.Diagnostics)
		return
	}
	if model != project {
		match := slices.IndexFunc(project.Elements, func(element *sysml.Element) bool {
			return element.File == name && element.Kind == target.Kind && element.Spans.Decl == target.Spans.Decl
		})
		if match < 0 {
			writeError(w, http.StatusUnprocessableEntity, "The selected declaration could not be matched to the project source.", nil)
			return
		}
		model, target = project, project.Elements[match]
	}
	impact := s.elementDeletionImpact(name, model, target)
	var runner *standards.Runner
	if len(impact.Blockers) == 0 && needsNativeDeletionCheck(name, files, model, target, deletion) {
		runner, err = s.projectRunner()
		if err != nil {
			writeRenameCheckError(w, err)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
		s.mu.Unlock()
		blocker, err := s.checkNativeDeletion(ctx, runner, name, files, candidate, deletion)
		s.mu.Lock()
		if ctx.Err() == context.DeadlineExceeded {
			err = standards.ErrBusy
		}
		cancel()
		if r.Context().Err() != nil {
			return
		}
		if err != nil {
			writeRenameCheckError(w, err)
			return
		}
		current, err := s.nativeSnapshotLocked(name, nil)
		if err != nil || standards.SnapshotHash(current) != standards.SnapshotHash(files) {
			writeError(w, http.StatusConflict, "Project sources changed during the deletion check. Reopen the model.", nil)
			return
		}
		currentRunner, err := s.projectRunner()
		if err != nil || currentRunner != runner {
			writeError(w, http.StatusConflict, "The project standards bundle changed during the deletion check.", nil)
			return
		}
		impact = s.elementDeletionImpact(name, model, target)
		if blocker != "" {
			impact.Blockers = append(impact.Blockers, blocker)
		}
	}
	var plan *projectEdit
	if len(impact.Blockers) == 0 {
		switch {
		case !target.IsDef && target.IsRelationship():
			plan, impact.OmittedEntries, err = s.prepareRelationshipDeletion(name, files, candidate, model, target)
			if err != nil {
				impact.Blockers = append(impact.Blockers, err.Error())
			}
		case !preview && runner != nil:
			plan, err = s.prepareProjectEdit(name, files, candidate, func(_ string, view views.View) (views.View, bool, error) {
				return view, false, nil
			})
			if err != nil {
				writeError(w, http.StatusConflict, err.Error(), nil)
				return
			}
		}
		if plan != nil {
			plan.runner = runner
		}
	}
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
	current, err := s.nativeSnapshotLocked(name, nil)
	if err != nil || standards.SnapshotHash(current) != standards.SnapshotHash(files) {
		writeError(w, http.StatusConflict, "Project sources changed during the deletion check. Reopen the model.", nil)
		return
	}
	if plan != nil {
		if err := s.applyProjectEdit(w, plan); err != nil {
			writeError(w, http.StatusConflict, err.Error(), nil)
		}
		return
	}
	if err := s.writeFile(name, candidate); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error(), nil)
		return
	}
	writeJSON(w, http.StatusOK, s.makeFileResponse(name, candidate))
}

// A saved omission is only removed when its model selector resolves to the
// relationship being deleted. Its endpoint selectors identify other elements.
func (s *Server) prepareRelationshipDeletion(name string, files map[string]string, candidate string, model *sysml.Model, target *sysml.Element) (*projectEdit, int, error) {
	omitted := 0
	selectors := map[string]bool{"": false}
	selectsRelationship := func(key string) bool {
		if selected, seen := selectors[key]; seen {
			return selected
		}
		element, err := model.Select(key)
		selected := err == nil && (element.ID == target.ID || element.DeclarationID == target.ID)
		selectors[key] = selected
		return selected
	}
	plan, err := s.prepareProjectEdit(name, files, candidate, func(_ string, v views.View) (views.View, bool, error) {
		if viewSelectsDeletedElement(v, selectsRelationship) {
			return v, false, fmt.Errorf("Remove the displayed relationship from this view before deleting it.")
		}
		if !slices.ContainsFunc(v.OmittedEdges, func(edge views.Edge) bool { return selectsRelationship(edge.Element) }) {
			return v, false, nil
		}
		before := len(v.OmittedEdges)
		v.OmittedEdges = slices.DeleteFunc(slices.Clone(v.OmittedEdges), func(edge views.Edge) bool {
			return selectsRelationship(edge.Element)
		})
		omitted += before - len(v.OmittedEdges)
		return v, true, nil
	})
	if err != nil {
		return nil, 0, err
	}
	return plan, omitted, nil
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
