package sysml

import (
	"strings"
	"testing"
)

func TestAddAndRetargetPortInterfacePreservesTypedPortOccurrences(t *testing.T) {
	const source = `package Example {
    port def Signal;
    part def Publisher { port api : Signal; }
    part def Subscriber { port api : ~Signal; }
    part rig {
        part sender : Publisher;
        part receiver : Subscriber;
        part spare : Subscriber;
        part wrong : Publisher;
    }
}`
	const scope = "Example::rig"
	from := PortEndpoint{NodeID: scope + "::sender", PortID: "Example::Publisher::api"}
	to := PortEndpoint{NodeID: scope + "::receiver", PortID: "Example::Subscriber::api"}
	request := RelationshipDeclaration{Kind: "interface", Parent: scope, From: &from, To: &to}
	edited, model, id, err := AddRelationship(source, Parse(source), request)
	if err != nil {
		t.Fatal(err)
	}
	link := model.Element(id)
	gotFrom, gotTo := relationPorts(link)
	if link.Kind != "interface" || gotFrom != from || gotTo != to ||
		!strings.Contains(edited, "interface myInterface1 connect sender.api to receiver.api;") {
		t.Fatalf("interface was generated or projected as a different element: %+v\n%s", link, edited)
	}
	request.From, request.To = &to, &from
	if next, _, _, err := AddRelationship(edited, model, request); err == nil || next != "" {
		t.Fatalf("reversed duplicate interface was accepted: %s %v", next, err)
	}
	wrong := PortEndpoint{NodeID: scope + "::wrong", PortID: "Example::Publisher::api"}
	request.From, request.To = &from, &wrong
	if next, _, _, err := AddRelationship(edited, model, request); err == nil || next != "" {
		t.Fatalf("same-conjugation interface was accepted: %s %v", next, err)
	}
	spare := PortEndpoint{NodeID: scope + "::spare", PortID: "Example::Subscriber::api"}
	retargeted, after, err := RetargetRelationship(edited, model, RelationshipRetarget{ID: id, From: &from, To: &spare})
	if err != nil || after.Element(id) == nil || after.Element(id).TargetNodeID != spare.NodeID ||
		retargeted != strings.Replace(edited, "to receiver.api", "to spare.api", 1) {
		t.Fatalf("interface retarget lost the original relationship identity or source: %s %v", retargeted, err)
	}
}

func TestAddLinearSuccessionRejectsBranchesMergesAndCycles(t *testing.T) {
	const source = `package Example {
    action def Coordinate { action prepare; action inspect; action archive; }
}`
	const scope = "Example::Coordinate"
	create := func(source, from, to string, model *Model) (string, *Model, string, error) {
		return AddRelationship(source, model, RelationshipDeclaration{
			Kind: "succession", Parent: scope, SourceID: scope + "::" + from, TargetID: scope + "::" + to,
		})
	}
	step, model, id, err := create(source, "prepare", "inspect", Parse(source))
	if err != nil || model.Element(id) == nil || !strings.Contains(step, "succession mySuccession1 first prepare then inspect;") {
		t.Fatalf("missing named native succession: %s %v", step, err)
	}
	for _, pair := range [][2]string{{"prepare", "archive"}, {"archive", "inspect"}, {"inspect", "prepare"}} {
		if next, _, _, err := create(step, pair[0], pair[1], model); err == nil || next != "" {
			t.Errorf("unexpected writable action sequence %v: %s %v", pair, next, err)
		}
	}
	if next, nextModel, nextID, err := create(step, "inspect", "archive", model); err != nil || nextModel.Element(nextID) == nil ||
		!strings.Contains(next, "succession mySuccession2 first inspect then archive;") {
		t.Fatalf("linear continuation was not offered: %s %v", next, err)
	}
}
