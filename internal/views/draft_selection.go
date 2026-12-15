package views

import (
	"slices"

	"github.com/Rexus/SkyView/internal/sysml"
)

// WithDraftSelections drops selections of declarations removed from the active
// file. Coordinates and native keys of surviving selections stay as authored.
func (v View) WithDraftSelections(saved, draft *sysml.Model) View {
	if err := v.Validate(saved); err != nil {
		return v
	}
	removed := func(key string) bool {
		element, err := saved.Select(key)
		if err != nil || element.DeclarationID != "" || element.Name == "" || !saved.Owns(element.ID) {
			return false
		}
		if _, err := draft.Select(key); err == nil {
			return false
		}
		return !slices.ContainsFunc(draft.Elements, func(candidate *sysml.Element) bool {
			return candidate.QName == element.QName && candidate.File == element.File
		})
	}
	removedParents := map[string]string{}
	nodes := make([]Node, 0, len(v.Nodes))
	for _, node := range v.Nodes {
		if removed(node.Element) {
			removedParents[node.Element] = node.Parent
		} else {
			nodes = append(nodes, node)
		}
	}
	newParent := func(key string) string {
		for {
			parent, deleted := removedParents[key]
			if !deleted {
				return key
			}
			key = parent
		}
	}
	for i := range nodes {
		nodes[i].Parent = newParent(nodes[i].Parent)
	}
	boundaries := slices.Clone(v.Boundaries)
	for i := range boundaries {
		boundaries[i].Parent = newParent(boundaries[i].Parent)
	}
	keepEdges := func(edges []Edge) []Edge {
		return slices.DeleteFunc(slices.Clone(edges), func(edge Edge) bool {
			_, fromRemoved := removedParents[edge.From]
			_, toRemoved := removedParents[edge.To]
			return fromRemoved || toRemoved || removed(edge.Element)
		})
	}
	v.Nodes, v.Boundaries = nodes, boundaries
	v.Edges, v.OmittedEdges = keepEdges(v.Edges), keepEdges(v.OmittedEdges)
	// An empty draft can still render the saved frame after its last card was
	// removed. Saved compact views themselves still require a nonempty selection.
	if len(removedParents) > 0 && len(nodes) == 0 {
		v.Presentation = true
	}
	return v
}
