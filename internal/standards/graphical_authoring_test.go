package standards

import (
	"context"
	"os"
	"slices"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
)

func TestNativeGraphicalDeclarations(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires installed pinned native checker")
	}
	source := "package Example {\n    private import ScalarValues::*;\n    part def System;\n    part def Device;\n}\n"
	model := sysml.Parse(source)
	cases := []struct {
		owner string
		req   sysml.ElementDeclaration
	}{
		{"Example", sysml.ElementDeclaration{Kind: "package"}},
		{"Example", sysml.ElementDeclaration{Kind: "part"}},
		{"Example", sysml.ElementDeclaration{Kind: "part", Type: "Device"}},
		{"Example", sysml.ElementDeclaration{Kind: "part", IsDef: true}},
		{"Example::System", sysml.ElementDeclaration{Kind: "part", WithDefinition: true}},
		{"Example::System", sysml.ElementDeclaration{Kind: "port"}},
		{"Example::System", sysml.ElementDeclaration{Kind: "attribute", Type: "Integer", Value: "2", Doc: "Sample count"}},
	}
	for _, kind := range []string{"port", "attribute", "requirement", "action", "state", "item",
		"enum", "interface", "constraint", "calc", "use case", "analysis", "verification", "occurrence", "concern", "view", "viewpoint"} {
		cases = append(cases, struct {
			owner string
			req   sysml.ElementDeclaration
		}{"Example", sysml.ElementDeclaration{Kind: kind, IsDef: true}})
		if kind != "enum" && kind != "interface" {
			cases = append(cases, struct {
				owner string
				req   sysml.ElementDeclaration
			}{"Example", sysml.ElementDeclaration{Kind: kind}})
		}
	}
	for _, c := range cases {
		var id string
		var err error
		source, model, id, err = sysml.CreateElement(source, model, c.owner, c.req)
		if err != nil {
			t.Fatalf("create %+v in %s: %v", c.req, c.owner, err)
		}
		if element := sysml.Parse(source).Element(id); element == nil || element.ParentID != c.owner {
			t.Fatalf("round trip lost %s in %s", id, c.owner)
		}
	}
	for _, c := range []struct{ owner, kind, name string }{
		{"Example::System", "action", "startupSequence"},
		{"Example::System::startupSequence", "action", "prepare"},
		{"Example::System", "state", "operating"},
		{"Example::System::operating", "state", "idle"},
		{"Example::System", "requirement", "operatingRequirement"},
		{"Example::System::operatingRequirement", "requirement", "nestedRequirement"},
	} {
		var err error
		source, model, _, err = sysml.CreateElement(source, model, c.owner, sysml.ElementDeclaration{Kind: c.kind, Name: c.name})
		if err != nil {
			t.Fatalf("create %s in %s: %v", c.kind, c.owner, err)
		}
	}
	for _, owner := range []string{
		"Example::System::startupSequence", "Example::System::operating", "Example::System::operatingRequirement",
		"Example::myUseCaseDef1", "Example::myAnalysisDef1", "Example::myVerificationDef1", "Example::myCalcDef1",
	} {
		for _, definition := range []bool{false, true} {
			req := sysml.ElementDeclaration{Kind: "attribute", IsDef: definition}
			if !definition {
				req.Type = "Integer"
			}
			var id string
			var err error
			source, model, id, err = sysml.CreateElement(source, model, owner, req)
			if err != nil {
				t.Fatalf("create data feature in %s: %v", owner, err)
			}
			if e := model.Element(id); e == nil || e.ParentID != owner || e.IsDef != definition {
				t.Fatalf("wrong data feature projection in %s: %+v", owner, e)
			}
		}
	}
	for _, c := range []struct{ owner, kind, name string }{
		{"Example::myPortDef1", "part", "incompatibleOwner"},
		{"Example", "interface", "noEnds"},
		{"Example::myCalcDef1", "action", "notAControlAction"},
	} {
		if _, _, _, err := sysml.CreateElement(source, model, c.owner, sysml.ElementDeclaration{Kind: c.kind, Name: c.name}); err == nil {
			t.Fatalf("accepted unsupported %s in %s", c.kind, c.owner)
		}
	}
	source, model, input, err := sysml.CreateElement(source, model, "Example::Device",
		sysml.ElementDeclaration{Kind: "port", Name: "inlet", Type: "~myPortDef1"})
	if err != nil || model.Element(input).TypeID != "Example::myPortDef1" {
		t.Fatalf("conjugated port type round trip: %v", err)
	}
	source, model, _, err = sysml.CreateElement(source, model, "Example::System", sysml.ElementDeclaration{Kind: "part", Name: "leftDevice", Type: "Example::Device"})
	if err != nil {
		t.Fatal(err)
	}
	source, model, _, err = sysml.CreateElement(source, model, "Example::System", sysml.ElementDeclaration{Kind: "part", Name: "rightDevice", Type: "Device"})
	if err != nil {
		t.Fatal(err)
	}
	source, model, port, err := sysml.CreateElement(source, model, "Example::Device", sysml.ElementDeclaration{Kind: "port"})
	if err != nil {
		t.Fatal(err)
	}
	source, model, connection, err := sysml.AddPortConnection(source, model,
		sysml.PortEndpoint{NodeID: "Example::System::leftDevice", PortID: port},
		sysml.PortEndpoint{NodeID: "Example::System::rightDevice", PortID: port})
	if err != nil || model.Element(connection) == nil {
		t.Fatalf("connection round trip: %v", err)
	}
	source, err = sysml.AddSatisfy(source, model, "Example::System", "myRequirement1", "leftDevice")
	if err != nil {
		t.Fatal(err)
	}
	model = sysml.Parse(source)
	for _, step := range []struct{ kind, name, existing string }{
		{"requirement", "linkedRequirement", "Example::System::leftDevice"},
		{"part", "linkedPart", "Example::System::linkedRequirement"},
	} {
		var added string
		source, model, added, err = sysml.CreateElement(source, model, "Example::System",
			sysml.ElementDeclaration{Kind: step.kind, Name: step.name})
		if err != nil {
			t.Fatal(err)
		}
		source, model, _, err = sysml.AddCreatedSatisfaction(source, model, "Example::System", added, step.existing)
		if err != nil {
			t.Fatal(err)
		}
	}

	got, err := NewRunner(DefaultHome(), "java").Check(context.Background(), map[string]string{"Example.sysml": source})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "passed" {
		t.Fatalf("native validator rejected generated declarations:\n%s\n%+v", source, got.Diagnostics)
	}
}

func TestNativeStructuralOwnerAndMultiplicityEdits(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires installed pinned native checker")
	}
	const file = "Structure.sysml"
	source := `package Structure {
    port def Signal;
    part def Rack;
    part rig : Rack {
        part device : Definitions::Device;
        item packet : Definitions::Device;
        attribute counts : ScalarValues::Integer ordered nonunique;
    }
}`
	files := map[string]string{
		file:                source,
		"Definitions.sysml": "package Definitions { part def Device; }",
	}
	model := sysml.ParseProject(file, source, files)
	for _, step := range []struct{ id, bounds string }{
		{"Structure::rig::device", "*"},
		{"Structure::rig::packet", "2"},
		{"Structure::rig::counts", "0..5"},
	} {
		next, err := sysml.SetMultiplicity(source, model, step.id, step.bounds)
		if err != nil {
			t.Fatal(err)
		}
		model, err = sysml.ValidateEdit(model, next)
		if err != nil {
			t.Fatal(err)
		}
		source = next
	}
	source, _, _, err := sysml.CreateElement(source, model, "Structure::Signal",
		sysml.ElementDeclaration{Kind: "attribute", Name: "reading", Type: "ScalarValues::Integer"})
	if err != nil {
		t.Fatal(err)
	}
	files[file] = source
	runner := NewRunner(DefaultHome(), "java")
	checked, err := runner.Check(context.Background(), files)
	if err != nil || checked.Status != "passed" {
		t.Fatalf("native validator rejected structural edits: %v, %+v", err, checked.Diagnostics)
	}

	files[file] = `package Structure {
    port def Signal { part impossible : Definitions::Device; }
    port signal {
        item alsoImpossible : Definitions::Device;
    }
}`
	checked, err = runner.Check(context.Background(), files)
	if err != nil || checked.Status != "failed" {
		t.Fatalf("native control did not reject composite members inside ports: %v, %+v", err, checked.Diagnostics)
	}
	for _, code := range []string{"validatePortDefinitionOwnedUsagesNotComposite", "validatePortUsageNestedUsagesNotComposite"} {
		if !slices.ContainsFunc(checked.Diagnostics, func(finding Diagnostic) bool {
			return finding.Code == code && finding.Severity == "error"
		}) {
			t.Errorf("missing native owner rule %s: %+v", code, checked.Diagnostics)
		}
	}
}
