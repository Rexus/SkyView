package sysml

import "fmt"

func messageOwner(m *Model, owner *Element) bool {
	return owner != nil && m.Owns(owner.ID) && !owner.Implicit && (owner.Kind == "part" || owner.Kind == "occurrence")
}

func messagePayload(src string, m *Model, owner *Element, id string) *Element {
	item := m.Element(id)
	if !relationshipEndpoint(item, owner) || item.Kind != "item" || !item.IsDef ||
		!relationshipVisibleFrom(src, m, owner, item) {
		return nil
	}
	return item
}

func messageEvent(src string, m *Model, owner *Element, id string) (PortEndpoint, string) {
	event := m.Element(id)
	if !relationshipEndpoint(event, owner) || event.Kind != "event occurrence" || event.IsDef || !m.Owns(event.ID) ||
		!relationshipVisibleFrom(src, m, owner, event) {
		return PortEndpoint{}, ""
	}
	part := m.Element(event.ParentID)
	if !relationshipEndpoint(part, owner) || part.Kind != "part" || part.IsDef || part.ParentID != owner.ID ||
		!m.Owns(part.ID) || !relationshipVisibleFrom(src, m, owner, part) {
		return PortEndpoint{}, ""
	}
	return PortEndpoint{NodeID: part.ID, PortID: event.ID}, relationshipReference(src, m, owner, event, false)
}

func messageDuplicate(m *Model, owner *Element, from, to PortEndpoint, payloadID, editing string) bool {
	for _, element := range m.Children(owner.ID) {
		if element.Kind == "message" && element.ID != editing && element.TypeID == payloadID {
			currentFrom, currentTo := relationPorts(element)
			if from == currentFrom && to == currentTo {
				return true
			}
		}
	}
	return false
}

func addNativeMessage(src string, before *Model, request RelationshipDeclaration) (string, *Model, string, error) {
	owner := before.Element(request.Parent)
	if !messageOwner(before, owner) {
		return "", before, "", fmt.Errorf("select an editable part or occurrence as the message scope")
	}
	payload := messagePayload(src, before, owner, request.PayloadID)
	if payload == nil {
		return "", before, "", fmt.Errorf("select a visible item definition as the message payload")
	}
	from, sourceRef := messageEvent(src, before, owner, request.SourceID)
	to, targetRef := messageEvent(src, before, owner, request.TargetID)
	if sourceRef == "" || targetRef == "" || from.NodeID == to.NodeID {
		return "", before, "", fmt.Errorf("select explicit events on two different sibling parts")
	}
	if messageDuplicate(before, owner, from, to, payload.ID, "") {
		return "", before, "", fmt.Errorf("these events already have a message with this payload")
	}
	typeRef := relationshipReference(src, before, owner, payload, true)
	if typeRef == "" {
		return "", before, "", fmt.Errorf("the payload definition cannot be referenced from the message scope")
	}
	name := nextRelationshipName(before, owner, "message")
	edited, after, id, err := appendCoreRelationship(src, before, owner, name, "message", from, to,
		"message "+name+" of "+typeRef+" from "+sourceRef+" to "+targetRef+";")
	if err != nil {
		return "", after, "", err
	}
	if after.Element(id).TypeID != payload.ID {
		return "", after, "", fmt.Errorf("the selected item definition did not resolve as the message payload")
	}
	return edited, after, id, nil
}

func retargetNativeMessage(src string, before *Model, relation, owner *Element, sourceID, targetID string) (string, *Model, error) {
	if !messageOwner(before, owner) || relation.Spans.Name.End <= relation.Spans.Name.Start ||
		relation.Spans.Type.End <= relation.Spans.Type.Start || relation.Spans.BodyOpen >= 0 ||
		messagePayload(src, before, owner, relation.TypeID) == nil {
		return "", before, fmt.Errorf("edit messages with a body, an unnamed declaration, or a non-item payload in Code")
	}
	oldFrom, oldTo := relationPorts(relation)
	for _, old := range []PortEndpoint{oldFrom, oldTo} {
		if endpoint, ref := messageEvent(src, before, owner, old.PortID); ref == "" || endpoint != old {
			return "", before, fmt.Errorf("edit this message's contextual events in Code")
		}
	}
	from, sourceRef := messageEvent(src, before, owner, sourceID)
	to, targetRef := messageEvent(src, before, owner, targetID)
	if sourceRef == "" || targetRef == "" || from.NodeID == to.NodeID {
		return "", before, fmt.Errorf("select explicit events on two different sibling parts")
	}
	if messageDuplicate(before, owner, from, to, relation.TypeID, relation.ID) {
		return "", before, fmt.Errorf("these events already have a message with this payload")
	}
	return retargetReferences(src, before, relation, from, to, sourceRef, targetRef)
}
