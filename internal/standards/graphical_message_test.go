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
        part sender;
        part receiver;
    }
}`
	model := sysml.Parse(source)
	var events [2]string
	for index, participant := range []string{"sender", "receiver"} {
		var err error
		source, model, events[index], err = sysml.CreateElement(source, model, owner+"::"+participant,
			sysml.ElementDeclaration{Kind: "event occurrence"})
		if err != nil {
			t.Fatal(err)
		}
	}
	edited, _, _, err := sysml.AddRelationship(source, model, sysml.RelationshipDeclaration{
		Kind: "message", Parent: owner, PayloadID: "Messages::Command",
		SourceID: events[0], TargetID: events[1],
	})
	if err != nil {
		t.Fatal(err)
	}
	runner := NewRunner(DefaultHome(), "java")
	checked, err := runner.Check(context.Background(), map[string]string{"Messages.sysml": edited})
	if err != nil || checked.Status != "passed" {
		t.Fatalf("native validation: %v, %+v\n%s", err, checked.Diagnostics, edited)
	}
	invalid := strings.Replace(edited, "from sender.myEvent1", "from sender.unavailableEvent", 1)
	if invalid == edited {
		t.Fatal("negative control did not remove the generated sender event reference")
	}
	checked, err = runner.Check(context.Background(), map[string]string{"Messages.sysml": invalid})
	if err != nil || checked.Status != "failed" {
		t.Fatalf("unresolved sender event was not rejected by native validation: %v, %+v", err, checked.Diagnostics)
	}
}
