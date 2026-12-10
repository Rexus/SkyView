package sysml

import (
	"fmt"
	"slices"
	"strings"
)

func addPortInterface(src string, before *Model, request RelationshipDeclaration) (string, *Model, string, error) {
	owner := before.Element(request.Parent)
	if owner == nil || owner.Implicit || !before.Owns(owner.ID) || !slices.Contains([]string{"root", "package", "part"}, owner.Kind) ||
		request.From == nil || request.To == nil || request.SourceID != "" || request.TargetID != "" || request.PayloadID != "" {
		return "", before, "", fmt.Errorf("select an interface owner and two sibling part-port endpoints")
	}
	from, to := *request.From, *request.To
	source, target, err := interfacePortReferences(src, before, owner, from, to)
	if err != nil {
		return "", before, "", err
	}
	proposal := &Element{Kind: "interface", ParentID: owner.ID}
	if hasRetargetDuplicate(before, proposal, from, to) {
		return "", before, "", fmt.Errorf("these ports already have an interface")
	}
	name := nextRelationshipName(before, owner, "interface")
	return appendCoreRelationship(src, before, owner, name, "interface", from, to,
		"interface "+name+" connect "+source+" to "+target+";")
}

func interfacePortReferences(src string, model *Model, owner *Element, from, to PortEndpoint) (string, string, error) {
	if from.NodeID == to.NodeID {
		return "", "", fmt.Errorf("select ports on two different sibling parts")
	}
	sourceRef := relationshipPortReference(src, model, owner, from)
	targetRef := relationshipPortReference(src, model, owner, to)
	if sourceRef == "" || targetRef == "" {
		return "", "", fmt.Errorf("select visible ports on part usages in the same native owner")
	}
	source, target := model.Element(from.PortID), model.Element(to.PortID)
	typ := model.Element(source.TypeID)
	if typ == nil || typ.Kind != "port" || !typ.IsDef || source.TypeID != target.TypeID ||
		strings.HasPrefix(strings.TrimSpace(source.Type), "~") == strings.HasPrefix(strings.TrimSpace(target.Type), "~") {
		return "", "", fmt.Errorf("choose a port and a conjugated port with the same resolved port definition")
	}
	return sourceRef, targetRef, nil
}

func addLinearSuccession(src string, before *Model, request RelationshipDeclaration) (string, *Model, string, error) {
	owner := before.Element(request.Parent)
	from, to := before.Element(request.SourceID), before.Element(request.TargetID)
	if request.PayloadID != "" {
		return "", before, "", fmt.Errorf("a linear succession does not have a flow payload")
	}
	if err := validateLinearSuccession(src, before, owner, from, to, ""); err != nil {
		return "", before, "", err
	}
	name := nextRelationshipName(before, owner, "succession")
	source, target := relationshipReference(src, before, owner, from, false), relationshipReference(src, before, owner, to, false)
	return appendCoreRelationship(src, before, owner, name, "succession", PortEndpoint{from.ID, from.ID}, PortEndpoint{to.ID, to.ID},
		"succession "+name+" first "+source+" then "+target+";")
}

func validateLinearSuccession(src string, model *Model, owner, from, to *Element, editing string) error {
	if owner == nil || owner.Kind != "action" || owner.Implicit || !model.Owns(owner.ID) ||
		!relationshipEndpoint(from, owner) || !relationshipEndpoint(to, owner) || from.ID == to.ID {
		return fmt.Errorf("select two different named action usages in one editable action")
	}
	if owner.Spans.Decl.End <= owner.Spans.Decl.Start || owner.Spans.Decl.End > len(src) {
		return fmt.Errorf("the action does not have a writable source range")
	}
	end := src[:owner.Spans.Decl.End]
	endLine, endColumn := 1+strings.Count(end, "\n"), len(end)-strings.LastIndexByte(end, '\n')
	for _, unsupported := range model.Unsupported {
		if (unsupported.Line > owner.Line || unsupported.Line == owner.Line && unsupported.Column >= owner.Col) &&
			(unsupported.Line < endLine || unsupported.Line == endLine && unsupported.Column < endColumn) {
			return fmt.Errorf("edit the unsupported %s behavior in Code", unsupported.Keyword)
		}
	}
	for _, endpoint := range []*Element{from, to} {
		if endpoint.ParentID != owner.ID || endpoint.Kind != "action" || endpoint.IsDef || !model.Owns(endpoint.ID) ||
			!relationshipVisibleFrom(src, model, owner, endpoint) {
			return fmt.Errorf("a linear succession can connect only sibling action usages")
		}
		for _, child := range model.Children(endpoint.ID) {
			if child.Kind == "action" || child.Kind == "succession" || child.Kind == "first" {
				return fmt.Errorf("choose action usages without nested execution steps")
			}
		}
	}
	next, previous := map[string]string{from.ID: to.ID}, map[string]string{to.ID: from.ID}
	for _, existing := range model.Children(owner.ID) {
		switch existing.Kind {
		case "action", "first", "attribute", "reference", "constraint", "item", "port", "comment", "metadata":
			continue
		case "succession":
			if existing.ID == editing {
				continue
			}
		default:
			return fmt.Errorf("edit this action's %s behavior in Code to preserve its semantics", existing.Kind)
		}
		fromID, toID := existing.SourceID, existing.TargetID
		if existing.Spans.BodyOpen >= 0 || fromID == "" || toID == "" {
			return fmt.Errorf("edit guarded or unresolved successions in Code")
		}
		if next[fromID] != "" || previous[toID] != "" {
			return fmt.Errorf("the proposed succession would create a branch, merge or duplicate")
		}
		next[fromID], previous[toID] = toID, fromID
	}
	checked := map[string]bool{}
	for start := range next {
		seen := map[string]bool{}
		for node := start; node != "" && !checked[node]; node = next[node] {
			if seen[node] {
				return fmt.Errorf("the action sequence would contain a cycle")
			}
			seen[node] = true
		}
		for node := range seen {
			checked[node] = true
		}
	}
	return nil
}

func appendCoreRelationship(src string, before *Model, owner *Element, name, kind string, from, to PortEndpoint, declaration string) (string, *Model, string, error) {
	indent := lineIndentAt(src, owner.Spans.Decl.Start)
	childIndent := indent + "    "
	if owner.Kind == "root" {
		childIndent = ""
	}
	edited, err := insertChild(src, owner, declaration, indent, childIndent)
	if err != nil {
		return "", before, "", err
	}
	after, err := ValidateEdit(before, edited)
	if err != nil {
		return "", after, "", err
	}
	relation := DeclaredChild(after, owner.ID, name)
	if relation == nil || relation.Kind != kind || relation.IsDef {
		return "", after, "", fmt.Errorf("could not resolve the authored %s", kind)
	}
	gotFrom, gotTo := relationPorts(relation)
	if gotFrom != from || gotTo != to {
		return "", after, "", fmt.Errorf("the selected %s endpoints did not resolve", kind)
	}
	return edited, after, relation.ID, nil
}
