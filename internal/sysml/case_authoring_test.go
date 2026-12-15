package sysml

import (
	"strings"
	"testing"
)

const caseAuthoringFixture = `package Example {
    part def RoomVentilation;
    part def Occupant;
    part def DifferentSystem;
    part roomVentilation : RoomVentilation;
    part secondInstallation : RoomVentilation;
    part differentInstallation : DifferentSystem;
    part untyped;
    requirement def MinimumAirflow;
    requirement airflowTarget : MinimumAirflow;

    use case requestFreshAir {
        doc /* Keep the use case documentation. */
    }
    use case unbound;
    verification checkAirflow {
        doc /* Keep the verification documentation. */
    }
}
`

func TestAuthorCaseMembersResolveSelectedNativeDeclarations(t *testing.T) {
	const useCase = "Example::requestFreshAir"
	const verification = "Example::checkAirflow"
	const requirement = "Example::airflowTarget"
	source, model := caseAuthoringFixture, Parse(caseAuthoringFixture)
	write := func(owner string, request ElementDeclaration) *Element {
		t.Helper()
		edited, after, id, err := CreateElement(source, model, owner, request)
		if err != nil {
			t.Fatalf("author %s: %v", request.Kind, err)
		}
		source, model = edited, after
		member := after.Element(id)
		if member == nil || member.ParentID != owner || member.Kind != request.Kind || member.IsDef {
			t.Fatalf("unexpected %s after authoring: %+v", request.Kind, member)
		}
		return member
	}
	actor := write(useCase, ElementDeclaration{Kind: "actor", Name: "occupant", TargetID: "Example::Occupant"})
	if actor.ID != useCase+"::occupant" || actor.TypeID != "Example::Occupant" {
		t.Fatalf("actor definition did not resolve: %+v", actor)
	}
	subject := write(useCase, ElementDeclaration{Kind: "subject", Name: "installation", TargetID: "Example::roomVentilation"})
	if subject.ID != useCase+"::installation" || subject.TypeID != "Example::RoomVentilation" || subject.ValueID != "Example::roomVentilation" {
		t.Fatalf("subject type or binding did not resolve: %+v", subject)
	}
	if first := model.Children(useCase)[0]; first.ID != subject.ID || !strings.Contains(source, "Keep the use case documentation.") {
		t.Fatal("adding a subject after an actor did not preserve documentation and first-parameter ordering")
	}
	retargeted := write(useCase, ElementDeclaration{Kind: "subject", TargetID: "Example::secondInstallation"})
	if retargeted.ID != subject.ID || retargeted.TypeID != subject.TypeID || retargeted.ValueID != "Example::secondInstallation" ||
		len(model.Children(useCase)) != 2 {
		t.Fatalf("subject retarget changed role identity or duplicated the declaration: %+v", retargeted)
	}
	untyped := write("Example::unbound", ElementDeclaration{Kind: "subject", TargetID: "Example::untyped"})
	if untyped.Name != "system" || untyped.ValueID != "Example::untyped" || untyped.Type != "" {
		t.Fatalf("untyped part did not use the default subject declaration: %+v", untyped)
	}
	objective := write(verification, ElementDeclaration{Kind: "objective", TargetID: requirement})
	links := model.Children(objective.ID)
	if len(links) != 1 || links[0].Kind != "verify" || links[0].SourceID != verification || links[0].RequirementID != requirement ||
		links[0].TargetID != requirement || !strings.Contains(source, "Keep the verification documentation.") {
		t.Fatalf("verification objective lost its owning case or requirement: %+v", links)
	}
	for _, d := range model.Diagnostics {
		if d.Severity == SeverityError {
			t.Errorf("unexpected projection error %q", d.Message)
		}
	}
}

func TestCaseSubjectEditPreservesCommentsAndExistingBody(t *testing.T) {
	const owner = "Example::scenario"
	const target = "Example::other"
	for _, original := range []string{"", " = /* binding note */ first /* after binding */"} {
		source := `package Example {
    part def Assembly;
    part first : Assembly;
    part other : Assembly;
    use case scenario {
        subject assembly : Assembly` + original + ` { doc /* Preserve body. */ }
        // Keep this comment.
    }
}
`
		updated, after, id, err := CreateElement(source, Parse(source), owner, ElementDeclaration{Kind: "subject", TargetID: target})
		if err != nil {
			t.Fatalf("replace %q: %v", original, err)
		}
		member := after.Element(id)
		if member == nil || member.ID != owner+"::assembly" || member.ValueID != target || member.Doc != "Preserve body." ||
			!strings.Contains(updated, "// Keep this comment.") ||
			original != "" && !strings.Contains(updated, "/* binding note */ Example::other /* after binding */") {
			t.Fatalf("existing subject or comments changed: %+v\n%s", member, updated)
		}
		again, _, repeatedID, err := CreateElement(updated, after, owner, ElementDeclaration{Kind: "subject", TargetID: target})
		if err != nil || again != updated || repeatedID != id {
			t.Fatalf("repeating the same binding must be a no-op, got %v\n%s", err, again)
		}
	}
}

func TestCaseMemberAuthoringRefusesUnsafeSelections(t *testing.T) {
	const useCase = "Example::requestFreshAir"
	const verification = "Example::checkAirflow"
	for _, tc := range []struct {
		name, owner, source string
		declaration         ElementDeclaration
	}{
		{"actor usage in place of its definition", useCase, caseAuthoringFixture,
			ElementDeclaration{Kind: "actor", Name: "occupant", TargetID: "Example::roomVentilation"}},
		{"wrong actor owner", verification, caseAuthoringFixture,
			ElementDeclaration{Kind: "actor", Name: "occupant", TargetID: "Example::Occupant"}},
		{"subject definition in place of a usage", useCase, caseAuthoringFixture,
			ElementDeclaration{Kind: "subject", TargetID: "Example::RoomVentilation"}},
		{"unavailable project target", useCase, caseAuthoringFixture,
			ElementDeclaration{Kind: "subject", TargetID: "External::hidden"}},
		{"raw actor type override", useCase, caseAuthoringFixture,
			ElementDeclaration{Kind: "actor", Name: "occupant", Type: "Other", TargetID: "Example::Occupant"}},
		{"objective target is a definition", verification, caseAuthoringFixture,
			ElementDeclaration{Kind: "objective", TargetID: "Example::MinimumAirflow"}},
		{"second objective", verification, strings.Replace(caseAuthoringFixture, "doc /* Keep the verification", "objective {};\n        doc /* Keep the verification", 1),
			ElementDeclaration{Kind: "objective", TargetID: "Example::airflowTarget"}},
		{"existing typed subject cannot silently change type", useCase, strings.Replace(caseAuthoringFixture, "doc /* Keep the use case", "subject system : RoomVentilation;\n        doc /* Keep the use case", 1),
			ElementDeclaration{Kind: "subject", TargetID: "Example::differentInstallation"}},
		{"existing computed binding cannot be overwritten", useCase, strings.Replace(caseAuthoringFixture, "doc /* Keep the use case", "subject system = if true ? roomVentilation else secondInstallation;\n        doc /* Keep the use case", 1),
			ElementDeclaration{Kind: "subject", TargetID: "Example::secondInstallation"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if out, _, id, err := CreateElement(tc.source, Parse(tc.source), tc.owner, tc.declaration); err == nil || out != "" || id != "" {
				t.Fatalf("unsafe edit was not refused: %v\n%s", err, out)
			}
		})
	}
}

func TestCaseMemberUsesVisibleProjectTypesWithoutEditingSiblingOwners(t *testing.T) {
	const active = "Case.sysml"
	const source = "package Cases { use case plan; }"
	const sibling = `package Definitions {
    part def Operator;
    private part def PrivateOperator;
    use case elsewhere;
}`
	model := ParseProject(active, source, map[string]string{active: source, "Definitions.sysml": sibling})
	request := ElementDeclaration{Kind: "actor", Name: "operator", TargetID: "Definitions::Operator"}
	_, after, id, err := CreateElement(source, model, "Cases::plan", request)
	if err != nil || after.Element(id) == nil || after.Element(id).TypeID != request.TargetID {
		t.Fatalf("visible sibling type did not resolve: %v", err)
	}
	if out, _, _, err := CreateElement(source, model, "Definitions::elsewhere", request); err == nil || out != "" {
		t.Fatal("accepted an edit to a case owned by a different file")
	}
	request.TargetID = "Definitions::PrivateOperator"
	if out, _, _, err := CreateElement(source, model, "Cases::plan", request); err == nil || out != "" {
		t.Fatal("accepted an actor typed by a private declaration from another package")
	}
}
