package server

import (
	"maps"

	"github.com/Rexus/SkyView/internal/sysml"
	"github.com/Rexus/SkyView/internal/views"
)

func (s *Server) relationshipViewRetargeter(name, out, id string, files map[string]string, before, after *sysml.Model) func(string, views.View) (views.View, bool, error) {
	type projection struct{ before, after *sysml.Model }
	scoped := map[string]projection{}
	return func(owner string, view views.View) (views.View, bool, error) {
		if owner == name || s.recursive && view.Projection != views.ActionFlowProjection {
			return views.RetargetPresentedRelationship(view, before, after, id)
		}
		if !s.recursive {
			return view, false, nil
		}
		// Action flow renders the linear chain in the diagram's owning model.
		// Only reparse that scope when the stored view references this relation.
		relation := before.Element(id)
		for _, edge := range view.Edges {
			selected, err := before.Select(edge.Element)
			if err != nil || selected.ID != id {
				continue
			}
			models, found := scoped[owner]
			if !found {
				candidate := maps.Clone(files)
				candidate[name] = out
				models = projection{
					sysml.ParseProject(owner, files[owner], files),
					sysml.ParseProject(owner, files[owner], candidate),
				}
				scoped[owner] = models
			}
			if scopedRelation, err := models.before.Select(relation.ViewKey()); err == nil {
				return views.RetargetPresentedRelationship(view, models.before, models.after, scopedRelation.ID)
			}
		}
		return view, false, nil
	}
}
