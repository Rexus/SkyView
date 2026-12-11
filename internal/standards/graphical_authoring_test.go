package standards

import (
	"context"
	"os"
	"slices"
	"strings"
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
	usageKinds := []string{"part", "port", "attribute", "requirement", "action", "state", "item",
		"constraint", "calc", "use case", "analysis", "verification", "occurrence", "concern", "view", "viewpoint"}
	for _, kind := range usageKinds[1:] {
		cases = append(cases, struct {
			owner string
			req   sysml.ElementDeclaration
		}{"Example", sysml.ElementDeclaration{Kind: kind, IsDef: true}})
		cases = append(cases, struct {
			owner string
			req   sysml.ElementDeclaration
		}{"Example", sysml.ElementDeclaration{Kind: kind}})
	}
	for _, kind := range []string{"enum", "interface"} {
		cases = append(cases, struct {
			owner string
			req   sysml.ElementDeclaration
		}{"Example", sysml.ElementDeclaration{Kind: kind, IsDef: true}})
	}
	projected := make(map[string]string, len(cases))
	definitions := make(map[string]string, len(usageKinds))
	nativeKinds := map[string]string{
		"part": "Part", "item": "Item", "attribute": "Attribute", "port": "Port",
		"enum": "Enumeration", "interface": "Interface", "requirement": "Requirement",
		"action": "Action", "state": "State", "constraint": "Constraint", "calc": "Calculation",
		"use case": "UseCase", "analysis": "AnalysisCase", "verification": "VerificationCase",
		"occurrence": "Occurrence", "concern": "Concern", "view": "View", "viewpoint": "Viewpoint",
	}
	for _, c := range cases {
		var id string
		var err error
		source, model, id, err = sysml.CreateElement(source, model, c.owner, c.req)
		if err != nil {
			t.Fatalf("create %+v in %s: %v", c.req, c.owner, err)
		}
		definition := c.req.IsDef || c.req.Kind == "package"
		if element := sysml.Parse(source).Element(id); element == nil || element.ParentID != c.owner ||
			element.Kind != c.req.Kind || element.IsDef != definition {
			t.Fatalf("round trip changed the kind, declaration form or owner of %s: %+v", id, element)
		}
		switch {
		case c.req.Kind == "package":
			projected[id] = "Package"
		case definition:
			projected[id] = nativeKinds[c.req.Kind] + "Definition"
			definitions[c.req.Kind] = id
		default:
			projected[id] = nativeKinds[c.req.Kind] + "Usage"
		}
	}
	typedUses := make(map[string]string, len(usageKinds))
	for _, kind := range usageKinds {
		definition := definitions[kind]
		if definition == "" {
			t.Fatalf("no test definition for %s", kind)
		}
		request := sysml.ElementDeclaration{Kind: kind, Type: definition}
		var id string
		var err error
		source, model, id, err = sysml.CreateElement(source, model, "Example", request)
		if err != nil {
			t.Fatalf("create typed %s: %v", kind, err)
		}
		if added := sysml.Parse(source).Element(id); added == nil || added.Kind != kind || added.IsDef ||
			added.ParentID != "Example" || added.TypeID != definition {
			t.Fatalf("wrong typed %s after source round trip: %+v", kind, added)
		}
		projected[id] = nativeKinds[kind] + "Usage"
		typedUses[id] = definition

		request.Type = definitions["port"]
		if kind == "port" {
			request.Type = definitions["part"]
		}
		if _, _, _, err := sysml.CreateElement(source, model, "Example", request); err == nil || !strings.Contains(err.Error(), "incompatible") {
			t.Errorf("expected incompatible type refusal for %s with type %s, got %v", kind, request.Type, err)
		}
		request.Type = definition
		if _, _, _, err := sysml.CreateElement(source, model, definitions["attribute"], request); err == nil || !strings.Contains(err.Error(), "supported native container") {
			t.Errorf("expected illegal owner refusal for %s in an attribute definition, got %v", kind, err)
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

	const file = "Example.sysml"
	got, index, err := NewRunner(DefaultHome(), "java").CheckSource(context.Background(), map[string]string{file: source}, file)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "passed" {
		t.Fatalf("native validator rejected generated declarations:\n%s\n%+v", source, got.Diagnostics)
	}
	for name, kind := range projected {
		position := slices.IndexFunc(index.Symbols, func(symbol SourceSymbol) bool {
			return symbol.QualifiedName == name && symbol.Kind == kind && symbol.Location != nil &&
				!symbol.Location.Library && symbol.Location.File == file
		})
		if position < 0 {
			t.Errorf("native checker did not find %s as a %s in %s", name, kind, file)
			continue
		}
		if definition := typedUses[name]; definition != "" && !slices.Contains(index.Symbols[position].Types, definition) {
			t.Errorf("native checker did not resolve %s to its authored definition %s: %v", name, definition, index.Symbols[position].Types)
		}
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
