package standards

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
)

func TestNativeGraphicalMessageDeclaration(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires installed pinned native checker")
	}
	const owner = "Messages::Scenario"
	source := `package Messages {
    item def Command;
    occurrence Scenario {
        part sender { event occurrence sent; }
        part receiver { event occurrence arrived; }
    }
}`
	edited, _, _, err := sysml.AddRelationship(source, sysml.Parse(source), sysml.RelationshipDeclaration{
		Kind: "message", Parent: owner, PayloadID: "Messages::Command",
		SourceID: owner + "::sender::sent", TargetID: owner + "::receiver::arrived",
	})
	if err != nil {
		t.Fatal(err)
	}
	runner := NewRunner(DefaultHome(), "java")
	checked, err := runner.Check(context.Background(), map[string]string{"Messages.sysml": edited})
	if err != nil || checked.Status != "passed" {
		t.Fatalf("native validation: %v, %+v\n%s", err, checked.Diagnostics, edited)
	}
	invalid := strings.Replace(edited, "from sender.sent", "from sender.unavailableEvent", 1)
	checked, err = runner.Check(context.Background(), map[string]string{"Messages.sysml": invalid})
	if err != nil || checked.Status != "failed" {
		t.Fatalf("unresolved sender event was not rejected by native validation: %v, %+v", err, checked.Diagnostics)
	}
}
