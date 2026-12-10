package standards

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
)

func TestNativeGraphicalRelationshipDeclarations(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires installed pinned native checker")
	}
	const owner = "Example::System"
	source := `package Example {
    requirement ready;
    port def Signal;
    part def System {
        part left { port api : Signal; }
        part right { port api : ~Signal; }
        attribute planned : ScalarValues::Integer;
        attribute measured : ScalarValues::Integer;
    }
    verification check {
        subject unit : System;
        objective { doc /* Check the system. */ }
    }
    action def Process {
        action initialize;
        action complete;
    }
}`
	model := sysml.Parse(source)
	for _, declaration := range []sysml.RelationshipDeclaration{
		{Kind: "connection", Parent: owner, SourceID: owner + "::left", TargetID: owner + "::right"},
		{Kind: "interface", Parent: owner, From: &sysml.PortEndpoint{NodeID: owner + "::left", PortID: owner + "::left::api"},
			To: &sysml.PortEndpoint{NodeID: owner + "::right", PortID: owner + "::right::api"}},
		{Kind: "dependency", Parent: owner, SourceID: owner + "::left", TargetID: owner + "::right"},
		{Kind: "allocation", Parent: owner, SourceID: owner + "::left", TargetID: owner + "::right"},
		{Kind: "binding", Parent: owner, SourceID: owner + "::planned", TargetID: owner + "::measured"},
		{Kind: "satisfy", Parent: owner, SourceID: owner + "::left", TargetID: "Example::ready"},
		{Kind: "verify", Parent: "Example", SourceID: "Example::check", TargetID: "Example::ready"},
		{Kind: "succession", Parent: "Example::Process", SourceID: "Example::Process::initialize", TargetID: "Example::Process::complete"},
	} {
		var err error
		source, model, _, err = sysml.AddRelationship(source, model, declaration)
		if err != nil {
			t.Fatalf("authoring %s: %v", declaration.Kind, err)
		}
	}
	runner := NewRunner(DefaultHome(), "java")
	checked, err := runner.Check(context.Background(), map[string]string{"Example.sysml": source})
	if err != nil || checked.Status != "passed" {
		t.Fatalf("native validation: %v, %+v\n%s", err, checked.Diagnostics, source)
	}
	invalid := strings.Replace(source, "by left;", "by missing;", 1)
	checked, err = runner.Check(context.Background(), map[string]string{"Example.sysml": invalid})
	if err != nil || checked.Status != "failed" {
		t.Fatalf("missing satisfaction endpoint was not rejected: %v, %+v", err, checked.Diagnostics)
	}
}
