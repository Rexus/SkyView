package sysml

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
)

// FlowEndpoint identifies a particular use of a directed item. The same
// declaration can be reached through more than one port or part usage.
type FlowEndpoint struct {
	ID             string `json:"id"`
	Path           string `json:"path"`
	NodeID         string `json:"nodeId"`
	PayloadID      string `json:"payloadId"`
	PayloadName    string `json:"payloadName"`
	Direction      string `json:"direction"`
	itemID, portID string
}

func flowOwner(m *Model, id string) *Element {
	owner := m.Element(id)
	if owner == nil || !m.Owns(id) || owner.Implicit {
		return nil
	}
	switch owner.Kind {
	case "root", "package", "part", "action":
		return owner
	}
	return nil
}

// FlowEndpoints returns exactly the local usage paths offered by the editor.
// Port conjugation changes the effective direction, never the item's identity.
func FlowEndpoints(src string, m *Model, ownerID string) ([]FlowEndpoint, error) {
	owner := flowOwner(m, ownerID)
	if owner == nil {
		return nil, fmt.Errorf("select a writable owner for the flow")
	}
	out := make([]FlowEndpoint, 0)
	for _, node := range m.Children(owner.ID) {
		if !m.Owns(node.ID) || node.IsDef || node.Implicit || node.Name == "" || node.Spans.Name.End <= node.Spans.Name.Start ||
			(node.Kind != "part" && node.Kind != "action") || !relationshipVisibleFrom(src, m, owner, node) {
			continue
		}
		out = appendFlowItems(out, src, m, owner, node, nil)
		for _, port := range m.EffectiveMembers(node, "port") {
			if !port.IsDef && !port.Implicit && port.Name != "" && relationshipVisibleFrom(src, m, owner, port) {
				out = appendFlowItems(out, src, m, owner, node, port)
			}
		}
	}
	slices.SortFunc(out, func(a, b FlowEndpoint) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}

func appendFlowItems(out []FlowEndpoint, src string, m *Model, owner, node, port *Element) []FlowEndpoint {
	container := node
	prefix := relationshipReference(src, m, owner, node, false)
	key := url.PathEscape(node.ID) + "#"
	portID := ""
	conjugated := port != nil && strings.HasPrefix(port.Type, "~")
	if port != nil {
		container, portID = port, port.ID
		prefix += "." + connectionName(relationshipSource(src, m, port), port)
		key += url.PathEscape(port.Name) + "/"
	}
	p := parser{model: m}
	for _, item := range m.EffectiveMembers(container, "item") {
		direction := item.Direction
		if item.IsDef || item.Implicit || item.Name == "" || (direction != "in" && direction != "out" && direction != "inout") {
			continue
		}
		payload := m.Element(item.TypeID)
		if payload == nil || !payload.IsDef || payload.Kind != "item" ||
			!relationshipVisibleFrom(src, m, owner, item) || !relationshipVisibleFrom(src, m, owner, payload) {
			continue
		}
		if conjugated {
			if direction == "in" {
				direction = "out"
			} else if direction == "out" {
				direction = "in"
			}
		}
		path := prefix + "." + connectionName(relationshipSource(src, m, item), item)
		resolved, anchor := p.resolveFeature(owner, path, Span{})
		if resolved == nil || resolved.ID != item.ID || anchor == nil || anchor.ID != node.ID {
			continue
		}
		out = append(out, FlowEndpoint{ID: key + url.PathEscape(item.Name), Path: path, NodeID: node.ID,
			PayloadID: payload.ID, PayloadName: payload.QName, Direction: direction, itemID: item.ID, portID: portID})
	}
	return out
}

type typedFlowTransfer struct {
	source, target FlowEndpoint
	payload        string
}

func resolvedFlowChoice(src string, m *Model, owner *Element, sourceID, targetID, payloadID, except string) (typedFlowTransfer, error) {
	var transfer typedFlowTransfer
	if owner == nil {
		return transfer, fmt.Errorf("select a writable owner for the flow")
	}
	candidates, err := FlowEndpoints(src, m, owner.ID)
	if err != nil {
		return transfer, err
	}
	for _, option := range candidates {
		if option.ID == sourceID {
			transfer.source = option
		}
		if option.ID == targetID {
			transfer.target = option
		}
	}
	from, to := transfer.source, transfer.target
	if from.ID == "" || to.ID == "" || from.NodeID == to.NodeID {
		return transfer, fmt.Errorf("choose directed items on two distinct usages in this scope")
	}
	if from.Direction == "in" || to.Direction == "out" {
		return transfer, fmt.Errorf("choose an output item as source and an input item as target")
	}
	if payloadID == "" || from.PayloadID != payloadID || to.PayloadID != payloadID {
		return transfer, fmt.Errorf("the selected endpoints must share the selected item definition")
	}
	for _, e := range m.Children(owner.ID) {
		if e.ID != except && e.Kind == "flow" && transfer.matchesPaths(src, e) {
			return transfer, fmt.Errorf("this flow already exists between the selected endpoints")
		}
	}
	transfer.payload = relationshipReference(src, m, owner, m.Element(payloadID), true)
	if transfer.payload == "" {
		return transfer, fmt.Errorf("the payload cannot be referenced from the flow owner")
	}
	return transfer, nil
}

func (t typedFlowTransfer) matchesPaths(src string, e *Element) bool {
	return t.source.matches(src, e.SourceSpan, e.SourceID, e.SourceNodeID, e.SourcePortID) &&
		t.target.matches(src, e.TargetSpan, e.TargetID, e.TargetNodeID, e.TargetPortID)
}

func (option FlowEndpoint) matches(src string, span Span, item, node, port string) bool {
	if item != option.itemID || node != option.NodeID || port != option.portID ||
		span.Start < 0 || span.End <= span.Start || span.End > len(src) {
		return false
	}
	raw, expected := Lex(src[span.Start:span.End]), Lex(option.Path)
	if len(raw) < len(expected) {
		return false
	}
	// A fully qualified spelling can have a namespace prefix. Match the item
	// path's lexical segments to distinguish two ports typed by the same definition.
	return slices.EqualFunc(raw[len(raw)-len(expected):], expected, func(a, b Token) bool {
		return a.Kind == b.Kind && a.Text == b.Text
	})
}

// SelectedFlowEndpoints locates the input and output choices for a typed flow
// without relying on the lossy display strings of quoted identifiers.
func SelectedFlowEndpoints(src string, relation *Element, endpoints []FlowEndpoint) (string, string) {
	if relation == nil || relation.Kind != "flow" {
		return "", ""
	}
	var sourceID, targetID string
	for _, endpoint := range endpoints {
		if endpoint.matches(src, relation.SourceSpan, relation.SourceID, relation.SourceNodeID, relation.SourcePortID) {
			sourceID = endpoint.ID
		}
		if endpoint.matches(src, relation.TargetSpan, relation.TargetID, relation.TargetNodeID, relation.TargetPortID) {
			targetID = endpoint.ID
		}
	}
	return sourceID, targetID
}

func addTypedFlow(src string, before *Model, request RelationshipDeclaration) (string, *Model, string, error) {
	owner := flowOwner(before, request.Parent)
	transfer, err := resolvedFlowChoice(src, before, owner, request.SourceID, request.TargetID, request.PayloadID, "")
	if err != nil {
		return "", before, "", err
	}
	name := nextRelationshipName(before, owner, "flow")
	statement := fmt.Sprintf("flow %s of %s from %s to %s;", name, transfer.payload, transfer.source.Path, transfer.target.Path)
	indent := lineIndentAt(src, owner.Spans.Decl.Start)
	childIndent := indent + "    "
	if owner.Kind == "root" {
		childIndent = ""
	}
	edited, err := insertChild(src, owner, statement, indent, childIndent)
	if err != nil {
		return "", before, "", err
	}
	after, err := ValidateEdit(before, edited)
	if err != nil {
		return "", after, "", err
	}
	e := after.Element(qnameOf(owner, name))
	if e == nil || e.Kind != "flow" || e.TypeID != request.PayloadID || !transfer.matchesPaths(edited, e) {
		return "", after, "", fmt.Errorf("the selected payload and flow endpoints did not resolve from this owner")
	}
	return edited, after, e.ID, nil
}

// EditTypedFlowEndpoints changes only the two source ranges. A typed flow's
// payload definition, name, owning declaration and other text remain the same.
func EditTypedFlowEndpoints(src string, before *Model, relation *Element, sourceID, targetID string) (string, *Model, error) {
	if relation == nil || relation.Kind != "flow" || !before.Owns(relation.ID) || relation.IsDef || relation.Implicit ||
		relation.TypeID == "" || relation.Spans.Type.End <= relation.Spans.Type.Start ||
		relation.SourceSpan.End <= relation.SourceSpan.Start || relation.TargetSpan.End <= relation.TargetSpan.Start {
		return "", before, fmt.Errorf("choose a writable typed streaming flow with explicit endpoints")
	}
	transfer, err := resolvedFlowChoice(src, before, flowOwner(before, relation.ParentID), sourceID, targetID, relation.TypeID, relation.ID)
	if err != nil {
		return "", before, err
	}
	var edits []Edit
	endpoints := []struct {
		choice           FlowEndpoint
		span             Span
		item, node, port string
	}{
		{transfer.source, relation.SourceSpan, relation.SourceID, relation.SourceNodeID, relation.SourcePortID},
		{transfer.target, relation.TargetSpan, relation.TargetID, relation.TargetNodeID, relation.TargetPortID},
	}
	for _, endpoint := range endpoints {
		span := endpoint.span
		if endpoint.choice.matches(src, span, endpoint.item, endpoint.node, endpoint.port) {
			continue
		}
		if span.Start < relation.Spans.Decl.Start || span.End > relation.Spans.Decl.End ||
			span.Start < 0 || span.End > len(src) || span.End <= span.Start ||
			strings.ContainsAny(src[span.Start:span.End], "\r\n") || !validConnectionPath(src[span.Start:span.End]) {
			return "", before, fmt.Errorf("edit this non-simple flow reference in Code to preserve its syntax")
		}
		edits = append(edits, Edit{Start: span.Start, End: span.End, Text: endpoint.choice.Path})
	}
	if len(edits) == 0 {
		return src, before, nil
	}
	edited, err := ApplyEdits(src, edits)
	if err != nil {
		return "", before, err
	}
	after, err := ValidateEdit(before, edited)
	if err != nil {
		return "", after, err
	}
	e := after.Element(relation.ID)
	if e == nil || e.Kind != "flow" || e.ParentID != relation.ParentID || e.TypeID != relation.TypeID || !transfer.matchesPaths(edited, e) {
		return "", after, fmt.Errorf("the edited flow did not retain its payload and resolve the selected endpoints")
	}
	return edited, after, nil
}
