package sysml

import (
	"strings"
	"testing"
)

const messageFixture = `package Signals {
    item def Command;
    item def Reply;
    attribute def Wrong;
    occurrence Scenario {
        part sender { event occurrence sent; }
        part receiver { event occurrence arrived; event occurrence queued; }
    }
}`

func TestAuthorMessageEventUsesNativeOwnerAndFirstFreeName(t *testing.T) {
	const owner = "Signals::Scenario::sender"
	source := strings.Replace(messageFixture, "event occurrence sent;", "event occurrence myEvent1;", 1)
	before := Parse(source)
	request := ElementDeclaration{Kind: "event occurrence"}
	edited, after, id, err := CreateElement(source, before, owner, request)
	if err != nil {
		t.Fatal(err)
	}
	event := after.Element(id)
	if !strings.Contains(edited, "event occurrence myEvent2;") || event == nil ||
		event.Kind != "event occurrence" || event.ParentID != owner || event.IsDef {
		t.Fatalf("generated declaration did not preserve the owned event usage: %+v\n%s", event, edited)
	}
	if next, _, _, err := CreateElement(source, before, "Signals", request); err == nil || next != "" {
		t.Fatalf("a package accepted this bounded part event command: %v", err)
	}
	request.IsDef = true
	if next, _, _, err := CreateElement(source, before, owner, request); err == nil || next != "" {
		t.Fatalf("an event definition was authored: %v", err)
	}
	request.IsDef, request.Type = false, "Signals::Command"
	if next, _, _, err := CreateElement(source, before, owner, request); err == nil || next != "" {
		t.Fatalf("the simple event command accepted an explicit type: %v", err)
	}
}

func TestAuthorAndRetargetNativeMessage(t *testing.T) {
	const owner = "Signals::Scenario"
	request := RelationshipDeclaration{Kind: "message", Parent: owner, PayloadID: "Signals::Command",
		SourceID: owner + "::sender::sent", TargetID: owner + "::receiver::arrived"}
	edited, after, id, err := AddRelationship(messageFixture, Parse(messageFixture), request)
	if err != nil {
		t.Fatal(err)
	}
	relation := after.Element(id)
	if relation == nil || relation.ParentID != owner || relation.Kind != "message" || relation.TypeID != request.PayloadID ||
		relation.SourceID != request.SourceID || relation.TargetID != request.TargetID ||
		relation.SourceNodeID != owner+"::sender" || relation.TargetNodeID != owner+"::receiver" ||
		!strings.Contains(edited, "message myMessage1 of Signals::Command from sender.sent to receiver.arrived;") {
		t.Fatalf("message lost the declared payload or event roles: %+v\n%s", relation, edited)
	}
	if next, _, _, err := AddRelationship(edited, after, request); err == nil || next != "" {
		t.Fatalf("duplicate message returned %q, %v", next, err)
	}
	updated, reloaded, err := RetargetRelationship(edited, after, RelationshipRetarget{
		ID: id, SourceID: request.SourceID, TargetID: owner + "::receiver::queued",
	})
	if err != nil || updated != strings.Replace(edited, "to receiver.arrived;", "to receiver.queued;", 1) {
		t.Fatalf("retarget changed more than the receiver reference: %v\n%s", err, updated)
	}
	retargeted := reloaded.Element(id)
	if retargeted == nil || retargeted.TypeID != relation.TypeID || retargeted.SourceID != relation.SourceID ||
		retargeted.TargetNodeID != relation.TargetNodeID || retargeted.TargetID != owner+"::receiver::queued" {
		t.Fatalf("retarget lost message or participant identity: %+v", retargeted)
	}
	request.SourceID, request.TargetID = request.TargetID, request.SourceID
	if _, _, _, err := AddRelationship(edited, after, request); err != nil {
		t.Fatalf("opposite direction was treated as duplicate: %v", err)
	}
}

func TestNativeMessageAuthoringRefusesWrongRoleAndPayload(t *testing.T) {
	const owner = "Signals::Scenario"
	before := Parse(messageFixture)
	for _, test := range []struct{ source, target, payload, failure string }{
		{owner + "::sender", owner + "::receiver::arrived", "Signals::Command", "explicit events"},
		{owner + "::receiver::queued", owner + "::receiver::arrived", "Signals::Command", "different sibling parts"},
		{owner + "::sender::sent", owner + "::receiver::arrived", "Signals::Wrong", "item definition"},
	} {
		request := RelationshipDeclaration{Kind: "message", Parent: owner, SourceID: test.source, TargetID: test.target, PayloadID: test.payload}
		if edited, _, id, err := AddRelationship(messageFixture, before, request); err == nil ||
			!strings.Contains(err.Error(), test.failure) || edited != "" || id != "" {
			t.Errorf("unsafe message returned %q, %q, %v", edited, id, err)
		}
	}
}

func TestNativeMessageAuthoringUsesVisibleCrossFilePayload(t *testing.T) {
	const file = "Model.sysml"
	const owner = "Signals::Scenario"
	const source = `package Signals {
    occurrence Scenario {
        part sender { event occurrence sent; }
        part receiver { event occurrence arrived; }
    }
}`
	before := ParseProject(file, source, map[string]string{
		file:             source,
		"Payloads.sysml": "package 'External items' { item def 'open command'; private item def 'private command'; }",
	})
	request := RelationshipDeclaration{Kind: "message", Parent: owner, PayloadID: "External items::open command",
		SourceID: owner + "::sender::sent", TargetID: owner + "::receiver::arrived"}
	edited, after, id, err := AddRelationship(source, before, request)
	if err != nil || after.Element(id) == nil || after.Element(id).TypeID != request.PayloadID ||
		!strings.Contains(edited, "of 'External items'::'open command' from sender.sent to receiver.arrived;") {
		t.Fatalf("visible qualified payload returned %q, %q, %v", edited, id, err)
	}
	request.PayloadID = "External items::private command"
	if edited, _, id, err := AddRelationship(source, before, request); err == nil || edited != "" || id != "" {
		t.Fatalf("private payload returned %q, %q, %v", edited, id, err)
	}
}
