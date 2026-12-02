package standards

import (
	"context"
	"os"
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
		"enum", "constraint", "calc", "use case", "analysis", "verification", "occurrence"} {
		cases = append(cases, struct {
			owner string
			req   sysml.ElementDeclaration
		}{"Example", sysml.ElementDeclaration{Kind: kind, IsDef: true}})
		if kind != "enum" {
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

	got, err := NewRunner(DefaultHome(), "java").Check(context.Background(), map[string]string{"Example.sysml": source})
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != "passed" {
		t.Fatalf("native validator rejected generated declarations:\n%s\n%+v", source, got.Diagnostics)
	}
}
