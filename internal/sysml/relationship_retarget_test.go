package sysml

import (
	"strings"
	"testing"
)

func TestRetargetRelationshipReplacesOnlyEndpointReference(t *testing.T) {
	const source = `package Example {
    part left;
    part right;
    part 'New target';
    dependency link from left to right { doc /* Keep this body. */ }
    dependency existing from right to 'New target';
}`
	before := Parse(source)
	request := RelationshipRetarget{ID: "Example::link", SourceID: "Example::left", TargetID: "Example::New target"}
	edited, after, err := RetargetRelationship(source, before, request)
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(source, "from left to right", "from left to 'New target'", 1)
	if edited != want || after.Element(request.ID).TargetID != request.TargetID {
		t.Fatalf("endpoint edit changed surrounding declaration bytes or identity: %q", edited)
	}
	if again, _, err := RetargetRelationship(edited, after, request); err != nil || again != edited {
		t.Fatalf("unchanged selection should keep exact source: %q, %v", again, err)
	}
	request.SourceID = "Example::right"
	if next, _, err := RetargetRelationship(edited, after, request); err == nil || next != "" {
		t.Fatalf("duplicate edit was accepted: %q, %v", next, err)
	}
}

func TestRetargetPortConnectionKeepsPortOccurrenceIdentity(t *testing.T) {
	const source = `package Example {
    part def Unit { port primary; port standby; }
    part rig {
        part sender : Unit;
        part receiver : Unit;
        connection link connect sender.primary to receiver.primary { doc /* Keep this. */ }
    }
}`
	before := Parse(source)
	const owner = "Example::rig"
	request := RelationshipRetarget{ID: owner + "::link",
		From: &PortEndpoint{NodeID: owner + "::sender", PortID: "Example::Unit::primary"},
		To:   &PortEndpoint{NodeID: owner + "::receiver", PortID: "Example::Unit::standby"},
	}
	edited, after, err := RetargetRelationship(source, before, request)
	if err != nil {
		t.Fatal(err)
	}
	from, to := relationPorts(after.Element(request.ID))
	if edited != strings.Replace(source, "to receiver.primary", "to receiver.standby", 1) ||
		from != *request.From || to != *request.To {
		t.Fatalf("retargeting changed usage identity or surrounding source: %q", edited)
	}
	request.To = &PortEndpoint{NodeID: owner + "::receiver", PortID: "Example::Unit"}
	if next, _, err := RetargetRelationship(edited, after, request); err == nil || next != "" {
		t.Fatalf("an endpoint selected as a port resolved to a part definition: %q, %v", next, err)
	}
}

func TestRetargetVerificationKeepsItsOwnerAndObjective(t *testing.T) {
	const source = `package Example {
    requirement firstReq;
    requirement secondReq;
    verification checks {
        objective { verify firstReq; doc /* Keep objective. */ }
    }
    verification other { objective { } }
}`
	before := Parse(source)
	var id string
	for _, element := range before.Elements {
		if element.Kind == "verify" {
			id = element.ID
		}
	}
	request := RelationshipRetarget{ID: id, SourceID: "Example::checks", TargetID: "Example::secondReq"}
	edited, after, err := RetargetRelationship(source, before, request)
	if err != nil {
		t.Fatal(err)
	}
	if edited != strings.Replace(source, "verify firstReq", "verify Example::secondReq", 1) ||
		after.Element(id).RequirementID != request.TargetID || after.Element(id).SourceID != request.SourceID {
		t.Fatalf("verification changed its case or objective: %q", edited)
	}
	request.SourceID = "Example::other"
	if next, _, err := RetargetRelationship(edited, after, request); err == nil || next != "" {
		t.Fatalf("verification was moved to a different case: %q, %v", next, err)
	}
}

func TestRetargetRelationshipRejectsAnonymousIdentityChanges(t *testing.T) {
	const source = `package Example {
    attribute left : ScalarValues::Integer;
    attribute right : ScalarValues::Integer;
    attribute alternative : ScalarValues::Integer;
    bind left = right;
}`
	model := Parse(source)
	var id string
	for _, element := range model.Elements {
		if element.Kind == "binding" {
			id = element.ID
		}
	}
	request := RelationshipRetarget{ID: id, SourceID: "Example::left", TargetID: "Example::alternative"}
	if next, _, err := RetargetRelationship(source, model, request); err == nil || !strings.Contains(err.Error(), "identity") || next != "" {
		t.Fatalf("anonymous reference could change without its saved identity: %q, %v", next, err)
	}
}

func TestRetargetSatisfactionPreservesCrossFileSourceAndLocalIdentity(t *testing.T) {
	const file = "Model.sysml"
	const source = "package Design { part system; satisfy Obligations::open by system; }"
	const obligations = "package Obligations { requirement open; requirement 'lock checked'; private requirement hidden; }"
	before := ParseProject(file, source, map[string]string{file: source, "Obligations.sysml": obligations})
	var id string
	for _, element := range before.Elements {
		if element.Kind == "satisfy" {
			id = element.ID
		}
	}
	request := RelationshipRetarget{ID: id, SourceID: "Design::system", TargetID: "Obligations::lock checked"}
	edited, after, err := RetargetRelationship(source, before, request)
	if err != nil {
		t.Fatal(err)
	}
	if edited != strings.Replace(source, "Obligations::open", "Obligations::'lock checked'", 1) ||
		after.Element(id).RequirementID != request.TargetID || after.files["Obligations.sysml"] != obligations {
		t.Fatalf("satisfaction retarget lost source, target or identity: %q", edited)
	}
	request.TargetID = "Obligations::hidden"
	if next, _, err := RetargetRelationship(edited, after, request); err == nil || next != "" {
		t.Fatalf("retarget accepted a private sibling declaration: %q, %v", next, err)
	}
}
