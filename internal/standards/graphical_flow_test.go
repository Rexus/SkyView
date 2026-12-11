package standards

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
)

func TestNativeGraphicalTypedFlows(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires installed pinned native checker")
	}
	const owner = "Flows::rig"
	source := `package Flows {
    item def Reading;
    port def Channel { out item sample : Reading; }
    part def Sender { port channel : Channel; }
    part def Receiver { port channel : ~Channel; }
    part rig {
        part sender : Sender;
        part receiver : Receiver;
        action publish { out item sample : Reading; }
        action acquire { in item sample : Reading; }
    }
}`
	model := sysml.Parse(source)
	candidates, err := sysml.FlowEndpoints(source, model, owner)
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]string{}
	for _, endpoint := range candidates {
		ids[endpoint.Path] = endpoint.ID
	}
	for _, endpoints := range [][2]string{{"sender.channel.sample", "receiver.channel.sample"}, {"publish.sample", "acquire.sample"}} {
		source, model, _, err = sysml.AddRelationship(source, model, sysml.RelationshipDeclaration{
			Kind: "flow", Parent: owner, SourceID: ids[endpoints[0]], TargetID: ids[endpoints[1]], PayloadID: "Flows::Reading",
		})
		if err != nil {
			t.Fatalf("authoring %q: %v (%+v)", endpoints, err, candidates)
		}
	}
	runner := NewRunner(DefaultHome(), "java")
	checked, err := runner.Check(context.Background(), map[string]string{"Flows.sysml": source})
	if err != nil || checked.Status != "passed" {
		t.Fatalf("native validation: %v, %+v\n%s", err, checked.Diagnostics, source)
	}
	invalid := strings.Replace(source, "from sender.channel.sample", "from sender.channel.missing", 1)
	checked, err = runner.Check(context.Background(), map[string]string{"Flows.sysml": invalid})
	if err != nil || checked.Status != "failed" {
		t.Fatalf("unresolved payload item was not rejected by native validation: %v, %+v", err, checked.Diagnostics)
	}
}
