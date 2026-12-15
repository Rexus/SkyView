package views

import "github.com/Rexus/SkyView/internal/sysml"

const (
	CoverageRepresented = "represented"
	CoverageOmitted     = "omitted"
	CoverageExcluded    = "excluded"
)

// CoverageKind shares the renderer's selection boundary. Port and attribute
// declarations are represented by their rendered rows or port markers.
func CoverageKind(element *sysml.Element) (kind string, supported bool) {
	if !element.IsDef {
		switch element.Kind {
		case "dependency", "binding", "connection", "interface", "flow", "allocation", "satisfy", "verify", "derivation", "message", "succession":
			return "relationship", true
		case "first":
			return "relationship", false
		}
	}
	return "element", nativePresentationNode(element) || element.Kind == "attribute" || element.Kind == "port"
}

// Coverage resolves a published view's selections without routing, laying out
// or modifying the view. Invalid saved selections cannot prove coverage.
func (v View) Coverage(model *sysml.Model, interested map[string]bool) (map[string]string, bool) {
	if v.Validate(model) != nil {
		return nil, false
	}
	result := map[string]string{}
	mark := func(id, status string) {
		if interested[id] && (result[id] == "" || status == CoverageRepresented) {
			result[id] = status
		}
	}
	for _, selection := range v.Nodes {
		element, _ := v.resolveNode(model, selection.Element)
		mark(coveredDeclaration(element), CoverageRepresented)

		modes := resolveCompartments(v.Compartments, selection.Compartments)
		hasRelevantRows := false
		for mode, kind := range []string{"attribute", "port"} {
			for _, member := range model.EffectiveMembers(element, kind) {
				if modes[mode] == "hide" {
					mark(member.ID, CoverageExcluded)
				} else if interested[member.ID] {
					hasRelevantRows = true
				}
			}
		}
		if hasRelevantRows {
			savedNativeNodeWithCoverage(model, element, v, selection, func(id string) {
				mark(id, CoverageRepresented)
			})
		}
	}
	for _, edge := range v.Edges {
		relation, _ := model.Select(edge.Element)
		mark(coveredDeclaration(relation), CoverageRepresented)
	}
	complete := true
	for _, edge := range v.OmittedEdges {
		relation, relationErr := model.Select(edge.Element)
		from, fromErr := v.resolveNode(model, edge.From)
		to, toErr := v.resolveNode(model, edge.To)
		if relationErr != nil || fromErr != nil || toErr != nil {
			complete = false
			continue
		}
		if !relationshipMatches(relation, from.ID, to.ID) {
			complete = false
			continue
		}
		mark(coveredDeclaration(relation), CoverageOmitted)
	}
	return result, complete
}

func coveredDeclaration(element *sysml.Element) string {
	if element.DeclarationID != "" {
		return element.DeclarationID
	}
	return element.ID
}
