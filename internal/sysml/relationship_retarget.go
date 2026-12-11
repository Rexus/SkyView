package sysml

import (
	"fmt"
	"strings"
)

// RelationshipRetarget identifies an existing declaration and its replacement
// endpoint identities. Port connections also need their usage context.
type RelationshipRetarget struct {
	ID       string        `json:"id"`
	SourceID string        `json:"sourceId"`
	TargetID string        `json:"targetId"`
	From     *PortEndpoint `json:"from,omitempty"`
	To       *PortEndpoint `json:"to,omitempty"`
}

func RetargetRelationship(src string, before *Model, request RelationshipRetarget) (string, *Model, error) {
	relation := before.Element(request.ID)
	if relation == nil || !before.Owns(request.ID) || relation.IsDef || relation.Implicit ||
		relation.SourceID == "" || relation.TargetID == "" {
		return "", before, fmt.Errorf("select a resolved relationship owned by this model file")
	}
	owner := before.Element(relation.ParentID)
	if owner == nil || owner.Implicit || !before.Owns(owner.ID) {
		return "", before, fmt.Errorf("the native relationship owner is not editable")
	}
	if request.From != nil || request.To != nil {
		if (relation.Kind != "connection" && relation.Kind != "interface") || request.From == nil || request.To == nil || request.SourceID != "" || request.TargetID != "" {
			return "", before, fmt.Errorf("select both part-and-port endpoints of a port connection")
		}
		return retargetPortConnection(src, before, relation, owner, *request.From, *request.To)
	}
	if relation.Kind == "flow" {
		return EditTypedFlowEndpoints(src, before, relation, request.SourceID, request.TargetID)
	}
	if relation.Kind == "message" {
		return retargetNativeMessage(src, before, relation, owner, request.SourceID, request.TargetID)
	}
	if relation.Kind == "derivation" {
		return retargetNativeDerivation(src, before, relation, owner, request.SourceID, request.TargetID)
	}
	if relation.Kind == "verify" {
		return retargetVerification(src, before, relation, owner, request.SourceID, request.TargetID)
	}
	if relation.SourceOccurrenceID != "" || relation.TargetOccurrenceID != "" ||
		relation.SourceNodeID != "" && relation.SourceNodeID != relation.SourceID ||
		relation.TargetNodeID != "" && relation.TargetNodeID != relation.TargetID {
		return "", before, fmt.Errorf("edit this relationship's contextual endpoints in Code")
	}
	from, to := before.Element(request.SourceID), before.Element(request.TargetID)
	if relation.Kind == "succession" {
		if relation.Spans.Name.End <= relation.Spans.Name.Start || relation.Spans.BodyOpen >= 0 {
			return "", before, fmt.Errorf("edit implicit or guarded successions in Code")
		}
		if err := validateLinearSuccession(src, before, owner, from, to, relation.ID); err != nil {
			return "", before, err
		}
		sourceRef, targetRef := relationshipReference(src, before, owner, from, false), relationshipReference(src, before, owner, to, false)
		return retargetReferences(src, before, relation, PortEndpoint{from.ID, from.ID}, PortEndpoint{to.ID, to.ID}, sourceRef, targetRef)
	}
	if !relationshipEndpoint(from, owner) || !relationshipEndpoint(to, owner) || from.ID == to.ID {
		return "", before, fmt.Errorf("select two different named endpoint declarations")
	}
	if err := relationshipRoles(relation.Kind, owner, from, to); err != nil {
		return "", before, err
	}
	if (relation.Kind == "binding" || relation.Kind == "connection") && (!before.Owns(from.ID) || !before.Owns(to.ID)) {
		return "", before, fmt.Errorf("select endpoints in the same model file as this %s", relation.Kind)
	}
	if !relationshipVisibleFrom(src, before, owner, from) || !relationshipVisibleFrom(src, before, owner, to) {
		return "", before, fmt.Errorf("a selected endpoint is private or protected outside this scope")
	}
	source, target := PortEndpoint{from.ID, from.ID}, PortEndpoint{to.ID, to.ID}
	if hasRetargetDuplicate(before, relation, source, target) {
		return "", before, fmt.Errorf("this %s already exists between the selected endpoints", relation.Kind)
	}
	qualified := relation.Kind == "dependency"
	sourceRef := relationshipReference(src, before, owner, from, qualified)
	targetRef := relationshipReference(src, before, owner, to, qualified)
	return retargetReferences(src, before, relation, source, target, sourceRef, targetRef)
}

func relationPorts(relation *Element) (from, to PortEndpoint) {
	from = PortEndpoint{relation.SourceNodeID, relation.SourceID}
	to = PortEndpoint{relation.TargetNodeID, relation.TargetID}
	if from.NodeID == "" {
		from.NodeID = from.PortID
	}
	if to.NodeID == "" {
		to.NodeID = to.PortID
	}
	return from, to
}

func hasRetargetDuplicate(m *Model, relation *Element, source, target PortEndpoint) bool {
	for _, other := range m.Children(relation.ParentID) {
		if other.ID == relation.ID || other.Kind != relation.Kind || other.IsDef || other.Negated != relation.Negated {
			continue
		}
		from, to := relationPorts(other)
		if from == source && to == target || (relation.Kind == "binding" || relation.Kind == "connection" || relation.Kind == "interface") &&
			from == target && to == source {
			return true
		}
	}
	return false
}

func retargetPortConnection(src string, before *Model, relation, owner *Element, from, to PortEndpoint) (string, *Model, error) {
	oldFrom, oldTo := relationPorts(relation)
	oldSource, oldTarget := before.Element(oldFrom.PortID), before.Element(oldTo.PortID)
	if oldSource == nil || oldTarget == nil || oldSource.Kind != "port" || oldTarget.Kind != "port" ||
		oldFrom.NodeID == oldFrom.PortID || oldTo.NodeID == oldTo.PortID || from == to {
		return "", before, fmt.Errorf("select two different ports on sibling part usages")
	}
	if relation.Kind == "interface" && relation.Type != "" {
		return "", before, fmt.Errorf("edit interfaces with an explicit specialized definition in Code")
	}
	sourceRef, targetRef := relationshipPortReference(src, before, owner, from), relationshipPortReference(src, before, owner, to)
	if relation.Kind == "interface" {
		var err error
		sourceRef, targetRef, err = interfacePortReferences(src, before, owner, from, to)
		if err != nil {
			return "", before, err
		}
	}
	if sourceRef == "" || targetRef == "" {
		return "", before, fmt.Errorf("select visible ports on part usages in the same native owner")
	}
	if hasRetargetDuplicate(before, relation, from, to) {
		return "", before, fmt.Errorf("these ports already have a %s", relation.Kind)
	}
	return retargetReferences(src, before, relation, from, to, sourceRef, targetRef)
}

func relationshipPortReference(src string, before *Model, owner *Element, endpoint PortEndpoint) string {
	node, port := before.Element(endpoint.NodeID), before.Element(endpoint.PortID)
	if node == nil || !before.Owns(node.ID) || node.Implicit || node.Kind != "part" || node.IsDef || node.ParentID != owner.ID ||
		port == nil || port.Implicit || port.Kind != "port" || port.IsDef ||
		!relationshipVisibleFrom(src, before, owner, port) {
		return ""
	}
	return connectionName(src, node) + "." + connectionName(relationshipSource(src, before, port), port)
}

func retargetVerification(src string, before *Model, relation, owner *Element, sourceID, targetID string) (string, *Model, error) {
	verification, requirement := before.Element(sourceID), before.Element(targetID)
	if verification == nil || verification.IsDef || !before.Owns(sourceID) || sourceID != relation.SourceID ||
		owner.Kind != "objective" || owner.ParentID != sourceID ||
		(verification.Kind != "verification" && verification.Kind != "verification case") ||
		!relationshipEndpoint(requirement, owner) || requirement.Kind != "requirement" || requirement.IsDef ||
		!relationshipVisibleFrom(src, before, owner, requirement) {
		return "", before, fmt.Errorf("keep the owning verification case and select a visible requirement usage")
	}
	from, to := PortEndpoint{sourceID, sourceID}, PortEndpoint{targetID, targetID}
	if hasRetargetDuplicate(before, relation, from, to) {
		return "", before, fmt.Errorf("the case already verifies this requirement")
	}
	targetRef := relationshipReference(src, before, owner, requirement, false)
	return retargetReferences(src, before, relation, from, to, "", targetRef)
}

func retargetReferences(src string, before *Model, relation *Element, from, to PortEndpoint, sourceRef, targetRef string) (string, *Model, error) {
	oldFrom, oldTo := relationPorts(relation)
	var edits []Edit
	appendReference := func(span Span, text string) bool {
		if span.Start < relation.Spans.Decl.Start || span.End > relation.Spans.Decl.End ||
			span.Start < 0 || span.End > len(src) || span.End <= span.Start ||
			strings.ContainsAny(src[span.Start:span.End], "\r\n") || !validConnectionPath(src[span.Start:span.End]) || !validConnectionPath(text) {
			return false
		}
		edits = append(edits, Edit{span.Start, span.End, text})
		return true
	}
	sourceSpan, targetSpan := relation.SourceSpan, relation.TargetSpan
	if relation.Kind == "satisfy" || relation.Kind == "verify" {
		sourceSpan, targetSpan = relation.SatisfierSpan, relation.RequirementSpan
	}
	if from != oldFrom && !appendReference(sourceSpan, sourceRef) || to != oldTo && !appendReference(targetSpan, targetRef) {
		return "", before, fmt.Errorf("edit this non-simple relationship reference in Code to preserve its syntax")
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
	updated := after.Element(relation.ID)
	if updated == nil || updated.ParentID != relation.ParentID || updated.Kind != relation.Kind ||
		updated.TypeID != relation.TypeID || updated.Negated != relation.Negated {
		return "", after, fmt.Errorf("the edit would change the relationship identity or type; edit it in Code")
	}
	gotFrom, gotTo := relationPorts(updated)
	if gotFrom != from || gotTo != to || updated.SourceOccurrenceID != "" || updated.TargetOccurrenceID != "" {
		return "", after, fmt.Errorf("the selected endpoints do not resolve in the relationship's native context")
	}
	return edited, after, nil
}
