package sysml

import (
	"strings"
	"testing"
)

const flowModel = `package Flows {
    item def Reading;
    item def OtherReading;
    port def Channel { out item sample : Reading; }
    part def Sender {
        port channel : Channel;
        port backup : Channel;
    }
    part def Receiver { port channel : ~Channel; }
    part rig {
        part sender : Sender;
        part receiver : Receiver;
        part spare : Receiver;
        action mismatched { in item sample : OtherReading; }
    }
}`

func TestTypedFlowUsesResolvedDirectionalOccurrences(t *testing.T) {
	const owner = "Flows::rig"
	model := Parse(flowModel)
	candidates, err := FlowEndpoints(flowModel, model, owner)
	if err != nil {
		t.Fatal(err)
	}
	byPath := map[string]FlowEndpoint{}
	for _, endpoint := range candidates {
		byPath[endpoint.Path] = endpoint
	}
	from, to, spare := byPath["sender.channel.sample"], byPath["receiver.channel.sample"], byPath["spare.channel.sample"]
	backup, mismatch := byPath["sender.backup.sample"], byPath["mismatched.sample"]
	if from.Direction != "out" || to.Direction != "in" || spare.Direction != "in" ||
		from.itemID != to.itemID || from.portID == to.portID || from.ID == backup.ID || mismatch.PayloadID != "Flows::OtherReading" {
		t.Fatalf("unexpected directed item occurrences: %+v", candidates)
	}
	add := RelationshipDeclaration{Kind: "flow", Parent: owner, SourceID: from.ID, TargetID: to.ID, PayloadID: "Flows::Reading"}
	edited, after, id, err := AddRelationship(flowModel, model, add)
	if err != nil {
		t.Fatal(err)
	}
	element := after.Element(id)
	if element == nil || element.TypeID != "Flows::Reading" ||
		element.SourceNodeID != "Flows::rig::sender" || element.TargetNodeID != "Flows::rig::receiver" ||
		element.SourcePortID != "Flows::Sender::channel" || element.TargetPortID != "Flows::Receiver::channel" ||
		element.Source != "sender.channel.sample" || element.Target != "receiver.channel.sample" ||
		!strings.Contains(edited, "of Flows::Reading from sender.channel.sample to receiver.channel.sample;") {
		t.Fatalf("flow declaration or resolved attachments lost: %+v\n%s", element, edited)
	}
	invalid := []RelationshipDeclaration{
		{Kind: "flow", Parent: owner, SourceID: to.ID, TargetID: from.ID, PayloadID: add.PayloadID},
		{Kind: "flow", Parent: owner, SourceID: from.ID, TargetID: mismatch.ID, PayloadID: add.PayloadID},
		{Kind: "flow", Parent: owner, SourceID: from.ID, TargetID: to.ID, PayloadID: "Flows::OtherReading"},
		{Kind: "flow", Parent: "Flows", SourceID: from.ID, TargetID: to.ID, PayloadID: add.PayloadID},
		add,
	}
	for _, request := range invalid {
		if got, _, _, err := AddRelationship(edited, after, request); err == nil || got != "" {
			t.Fatalf("unresolved, duplicate or incompatible endpoints accepted: %+v", request)
		}
	}
	alternate := add
	alternate.SourceID = backup.ID
	if _, _, _, err := AddRelationship(edited, after, alternate); err != nil {
		t.Fatalf("different port for the same inherited item should be independent: %v", err)
	}
	linkedFrom, linkedTo := SelectedFlowEndpoints(edited, element, candidates)
	if linkedFrom != from.ID || linkedTo != to.ID {
		t.Fatalf("wrong edit prefill: %q, %q", linkedFrom, linkedTo)
	}
	withSpacing := strings.Replace(edited, "from sender.channel.sample", "from sender . channel . sample", 1)
	spacedModel := Parse(withSpacing)
	updated, changed, err := EditTypedFlowEndpoints(withSpacing, spacedModel, spacedModel.Element(id), from.ID, spare.ID)
	want := strings.Replace(withSpacing, "to receiver.channel.sample;", "to spare.channel.sample;", 1)
	if err != nil || updated != want || changed.Element(id).TypeID != "Flows::Reading" {
		t.Fatalf("endpoint edit failed or changed text outside the target: %v\nwant:\n%s\ngot:\n%s", err, want, updated)
	}
}
