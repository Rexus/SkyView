package sysml

import "slices"

type contextMember struct {
	name, id string
}

// recordDiagramEndpoints retains the existing diagram anchor and the more
// specific selections reached along the model path. SourceID and TargetID
// continue to point to the authoritative declarations for source navigation.
func (p *parser) recordDiagramEndpoints(relation *Element) {
	scope := p.model.Element(relation.ParentID)
	relation.SourceDiagramIDs, relation.sourceContext, relation.SourceDiagramPortAlias = p.diagramEndpoint(scope, relation.SourceSpan, relation.SourceID, relation.SourceNodeID)
	relation.TargetDiagramIDs, relation.targetContext, relation.TargetDiagramPortAlias = p.diagramEndpoint(scope, relation.TargetSpan, relation.TargetID, relation.TargetNodeID)
}

func (p *parser) diagramEndpoint(scope *Element, span Span, declaration, legacyNode string) (nodes []string, context []contextMember, portAlias string) {
	if declaration == "" {
		return nil, nil, ""
	}
	tokens := p.pathTokens(span, "")
	if len(tokens) == 0 {
		return nil, nil, ""
	}
	anchor := p.lexicalMember(scope, tokens[0].Text, nil, true).element
	if anchor == nil {
		return nil, nil, ""
	}
	relative := p.member(scope, tokens[0].Text, nil, map[*Element]bool{}).element == anchor
	var names []string
	var legacyInheritedNode string
	if relative && scope.Kind != "root" && anchor.ParentID != scope.ID {
		// The initial member is already inherited in the declaring scope.
		if scope.IsDef && anchor.ID == legacyNode && diagramContainer(anchor) {
			legacyInheritedNode = anchor.ID
		}
		names = append(names, tokens[0].Text)
		anchor = scope
	} else {
		if relative {
			context = append(context, contextMember{tokens[0].Text, anchor.ID})
		}
		if diagramContainer(anchor) || anchor.ID == declaration && diagramMember(anchor) {
			nodes = append(nodes, anchor.ID)
		}
	}
	for i := 2; i < len(tokens); i += 2 {
		names = append(names, tokens[i].Text)
	}
	index := 0
	final, err := p.walkViewPath(anchor, names, func(element *Element, id string) bool {
		if relative {
			context = append(context, contextMember{names[index], element.ID})
		}
		index++
		if diagramContainer(element) || index == len(names) && diagramMember(element) {
			nodes = append(nodes, id)
		}
		return true
	})
	if err != nil || effectiveDeclaration(final) != declaration {
		return nil, nil, ""
	}
	slices.Reverse(nodes)
	if len(nodes) == 1 {
		if nodes[0] == legacyNode {
			nodes = nil
		} else if legacyInheritedNode != "" {
			// A definition's single nearest inherited member may already be shown
			// by its declaration in a saved view. Keep the contextual choice first.
			nodes = append(nodes, legacyInheritedNode)
			if final.Kind == "port" {
				portAlias = legacyInheritedNode
			}
		}
	}
	return nodes, context, portAlias
}

func diagramContainer(element *Element) bool {
	return !element.IsDef && (element.Kind == "part" || element.Kind == "item")
}

func diagramMember(element *Element) bool {
	switch element.Kind {
	case "port", "attribute", "root":
		return false
	default:
		return true
	}
}

func effectiveDeclaration(element *Element) string {
	if element.DeclarationID != "" {
		return element.DeclarationID
	}
	return element.ID
}

// An inherited relationship keeps its own contextual identity. Rebind its
// relative ends within that same occurrence path. External references keep
// their original projection and never acquire the selected occurrence's owner.
func (p *parser) bindViewRelationship(rel, anchor *Element, names []string) *Element {
	if rel.DeclarationID == "" || len(names) == 0 {
		return rel
	}
	owner := names[:len(names)-1]
	if len(rel.sourceContext) != 0 {
		rel.SourceID, rel.SourceNodeID, rel.SourceDiagramIDs = p.contextualDiagramEndpoint(anchor, owner, rel.sourceContext)
		rel.SourceDiagramPortAlias = ""
	}
	if len(rel.targetContext) != 0 {
		rel.TargetID, rel.TargetNodeID, rel.TargetDiagramIDs = p.contextualDiagramEndpoint(anchor, owner, rel.targetContext)
		rel.TargetDiagramPortAlias = ""
	}
	return rel
}

func (p *parser) contextualDiagramEndpoint(anchor *Element, owner []string, members []contextMember) (declaration, node string, options []string) {
	names := slices.Clone(owner)
	for _, member := range members {
		names = append(names, member.name)
	}
	step := 0
	end, err := p.walkViewPath(anchor, names, func(element *Element, id string) bool {
		i := step - len(owner)
		step++
		if i < 0 {
			return true
		}
		if !p.sameOrRedefinedMember(element, members[i].id) {
			return false
		}
		if diagramContainer(element) || i == len(members)-1 && diagramMember(element) {
			options = append(options, id)
		}
		return true
	})
	if err != nil || len(options) == 0 {
		return "", "", nil
	}
	slices.Reverse(options)
	return effectiveDeclaration(end), options[0], options
}

func (p *parser) sameOrRedefinedMember(element *Element, declaration string) bool {
	if element.ID == declaration {
		return true
	}
	visited := map[string]bool{}
	for element != nil && !visited[element.ID] {
		if element.ID == declaration {
			return true
		}
		visited[element.ID] = true
		element = p.model.Element(element.RedefinedID)
	}
	return false
}
