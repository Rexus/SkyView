package sysml

import (
	"strings"
	"testing"
)

const derivationFixture = `package Design {
    requirement systemGoal;
    requirement 'module goal';
    requirement refinedGoal;
    requirement def Goal;
    part component { requirement nestedGoal; }
}`

func TestAuthorRetargetAndRenameDerivation(t *testing.T) {
	const file = "Design.sysml"
	request := RelationshipDeclaration{Kind: "derivation", Parent: "Design", SourceID: "Design::systemGoal", TargetID: "Design::module goal"}
	before := ParseProject(file, derivationFixture, map[string]string{file: derivationFixture})
	edited, after, id, err := AddRelationship(derivationFixture, before, request)
	if err != nil {
		t.Fatal(err)
	}
	relation := after.Element(id)
	if relation == nil || relation.Kind != "derivation" || relation.Type != derivationType || relation.File != file ||
		relation.SourceID != request.SourceID || relation.TargetID != request.TargetID ||
		!strings.Contains(edited, "end #RequirementDerivation::OriginalRequirementMetadata ::> systemGoal;") ||
		!strings.Contains(edited, "end #RequirementDerivation::DerivedRequirementMetadata ::> 'module goal';") {
		t.Fatalf("incorrect derivation: %+v\n%s", relation, edited)
	}
	if _, _, _, err := AddRelationship(edited, after, request); err == nil {
		t.Fatal("duplicate derivation was accepted")
	}
	updated, reloaded, err := RetargetRelationship(edited, after, RelationshipRetarget{
		ID: id, SourceID: request.SourceID, TargetID: "Design::refinedGoal",
	})
	if err != nil || updated != strings.Replace(edited, "::> 'module goal';", "::> refinedGoal;", 1) ||
		reloaded.Element(id).TargetID != "Design::refinedGoal" {
		t.Fatalf("retarget did not preserve the role and declaration: %v\n%s", err, updated)
	}
	renamed, err := RenameElement(updated, reloaded, request.SourceID, "originalGoal")
	if err != nil || !strings.Contains(renamed, "::> originalGoal;") || !strings.Contains(renamed, "requirement originalGoal;") {
		t.Fatalf("rename did not follow the original requirement identity: %v\n%s", err, renamed)
	}
}

func TestDerivationRefusesIneligibleRolesAndShadowedStandard(t *testing.T) {
	const file = "Design.sysml"
	request := RelationshipDeclaration{Kind: "derivation", Parent: "Design", SourceID: "Design::systemGoal", TargetID: "Design::module goal"}
	for _, target := range []string{"Design::Goal", "Design::component::nestedGoal", request.SourceID} {
		request.TargetID = target
		if updated, _, _, err := AddRelationship(derivationFixture, Parse(derivationFixture), request); err == nil || updated != "" {
			t.Errorf("unsafe derivation to %s was accepted: %v", target, err)
		}
	}
	request.TargetID = "Design::module goal"
	for _, shadow := range []string{"package RequirementDerivation;", "package Local; alias RequirementDerivation for Local;"} {
		before := ParseProject(file, derivationFixture, map[string]string{file: derivationFixture, "External.sysml": shadow})
		if updated, _, _, err := AddRelationship(derivationFixture, before, request); err == nil || updated != "" {
			t.Errorf("shadowed library namespace was accepted: %v", err)
		}
	}
}

func TestDerivationProjectionKeepsRolesAndRefusesExtraEnds(t *testing.T) {
	const src = `package Design {
    requirement systemGoal;
    requirement moduleGoal;
    #RequirementDerivation::DerivationMetadata connection step {
        end #RequirementDerivation::DerivedRequirementMetadata ::> moduleGoal;
        end #RequirementDerivation::OriginalRequirementMetadata ::> systemGoal;
    }
}`
	if edge := Parse(src).Element("Design::step"); edge == nil || edge.SourceID != "Design::systemGoal" || edge.TargetID != "Design::moduleGoal" {
		t.Fatalf("connection projected by order rather than role: %+v", edge)
	}
	extended := strings.Replace(src, "    }", "        end #RequirementDerivation::DerivedRequirementMetadata ::> moduleGoal;\n    }", 1)
	if model := Parse(extended); model.Element("Design::step") != nil || len(model.Unsupported) != 1 {
		t.Fatalf("unsupported n-ary derivation was drawn as a binary edge: %+v", model.Unsupported)
	}
}
