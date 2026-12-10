package sysml

import (
	"strings"
	"testing"
)

const relationshipFixture = `package Example {
    package Obligations { requirement 'by'; }
    part system {
        part left;
        part right;
        attribute planned : ScalarValues::Integer;
        attribute measured : ScalarValues::Integer;
        attribute label : ScalarValues::String;
    }
}`

func TestAddRelationshipPreservesNativeKindsAndEndpoints(t *testing.T) {
	const owner = "Example::system"
	before := Parse(relationshipFixture)
	for _, test := range []struct{ kind, source, target, declaration string }{
		{"connection", owner + "::left", owner + "::right", "connection myConnection1 connect left to right;"},
		{"dependency", owner + "::left", owner + "::right", "dependency myDependency1 from left to right;"},
		{"allocation", owner + "::left", owner + "::right", "allocation myAllocation1 allocate left to right;"},
		{"binding", owner + "::planned", owner + "::measured", "binding myBinding1 bind planned = measured;"},
		{"satisfy", owner + "::left", "Example::Obligations::by", "satisfy Example::Obligations::'by' by left;"},
	} {
		t.Run(test.kind, func(t *testing.T) {
			request := RelationshipDeclaration{Kind: test.kind, Parent: owner, SourceID: test.source, TargetID: test.target}
			edited, model, id, err := AddRelationship(relationshipFixture, before, request)
			if err != nil {
				t.Fatal(err)
			}
			relation := model.Element(id)
			if relation == nil || relation.ParentID != owner || relation.Kind != test.kind ||
				relation.SourceID != test.source || relation.TargetID != test.target || !strings.Contains(edited, test.declaration) {
				t.Fatalf("relationship %s lost native identity or source:\n%+v\n%s", id, relation, edited)
			}
			if test.kind == "satisfy" && (relation.RequirementID != test.target || relation.SatisfierID != test.source) {
				t.Fatalf("satisfaction lost role information: %+v", relation)
			}
			if next, _, _, err := AddRelationship(edited, model, request); err == nil || next != "" {
				t.Fatalf("duplicate produced source: %q, %v", next, err)
			}
		})
	}
}

func TestAddRelationshipRejectsWrongRolesAndOwners(t *testing.T) {
	const owner = "Example::system"
	before := Parse(relationshipFixture)
	for _, test := range []RelationshipDeclaration{
		{Kind: "binding", Parent: owner, SourceID: owner + "::planned", TargetID: owner + "::label"},
		{Kind: "satisfy", Parent: owner, SourceID: owner + "::left", TargetID: owner + "::right"},
		{Kind: "satisfy", Parent: owner, SourceID: "Example::Obligations::by", TargetID: owner + "::left"},
		{Kind: "connection", Parent: "Example", SourceID: owner + "::left", TargetID: owner + "::right"},
		{Kind: "interface", Parent: owner, SourceID: owner + "::left", TargetID: owner + "::right"},
		{Kind: "allocation", Parent: owner, SourceID: owner + "::left", TargetID: owner + "::left"},
		{Kind: "dependency", Parent: owner, SourceID: owner + "::left", TargetID: "missing"},
	} {
		if edited, _, id, err := AddRelationship(relationshipFixture, before, test); err == nil || edited != "" || id != "" {
			t.Errorf("unexpected writable result for %+v: %q %q %v", test, edited, id, err)
		}
	}
}

func TestAddRelationshipPreservesQuotedCrossFileNamesAndRefusesPrivateEndpoints(t *testing.T) {
	const file = "Model.sysml"
	const owner = "Example"
	source := "package Example { part system; }"
	before := ParseProject(file, source, map[string]string{
		file:                 source,
		"Requirements.sysml": "package 'Door requirements' { requirement 'lock ready'; private requirement hidden; }",
	})
	request := RelationshipDeclaration{Kind: "satisfy", Parent: owner, SourceID: "Example::system", TargetID: "Door requirements::lock ready"}
	edited, after, id, err := AddRelationship(source, before, request)
	if err != nil || after.Element(id) == nil || !strings.Contains(edited, "satisfy 'Door requirements'::'lock ready' by system;") {
		t.Fatalf("qualified visible assertion was not authored: %v\n%s", err, edited)
	}
	request.TargetID = "Door requirements::hidden"
	if edited, _, id, err := AddRelationship(source, before, request); err == nil || edited != "" || id != "" {
		t.Fatalf("unexpected result for a private cross-file target: %q, %q, %v", edited, id, err)
	}
}

func TestAddVerificationRelationshipWritesOnlyInExistingObjective(t *testing.T) {
	const source = `package Example {
    requirement ready;
    verification check {
        objective { doc /* Existing objective. */ }
    }
    verification missingObjective;
}`
	before := Parse(source)
	request := RelationshipDeclaration{Kind: "verify", Parent: "Example", SourceID: "Example::check", TargetID: "Example::ready"}
	edited, after, id, err := AddRelationship(source, before, request)
	if err != nil {
		t.Fatal(err)
	}
	link := after.Element(id)
	if link == nil {
		t.Fatal("requested verification was not returned")
	}
	objective := after.Element(link.ParentID)
	if objective == nil || objective.Kind != "objective" || objective.ParentID != request.SourceID ||
		link.SourceID != request.SourceID || link.TargetID != request.TargetID ||
		!strings.Contains(edited, "verify Example::ready;") || !strings.Contains(edited, "Existing objective.") {
		t.Fatalf("verification did not preserve the objective and precise roles: %+v\n%s", link, edited)
	}
	if next, _, _, err := AddRelationship(edited, after, request); err == nil || next != "" {
		t.Fatalf("duplicate produced source: %q, %v", next, err)
	}
	request.SourceID = "Example::missingObjective"
	if next, _, _, err := AddRelationship(source, before, request); err == nil || next != "" {
		t.Fatalf("missing objective produced source: %q, %v", next, err)
	}
}
