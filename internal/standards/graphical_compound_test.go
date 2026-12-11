package standards

import (
	"context"
	"os"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
)

func TestNativeGraphicalCompoundRelationships(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires installed pinned native checker")
	}
	const owner = "Compound"
	source := `package Compound {
    action assemble;
    requirement originalGoal;
    part def System;
    verification check {
        subject unit : System;
        objective { doc /* Verify the system. */ }
    }
}`
	model := sysml.Parse(source)
	for _, step := range []struct{ link, kind, existing string }{
		{"allocation", "part", "assemble"},
		{"derivation", "requirement", "originalGoal"},
		{"verify", "requirement", "check"},
	} {
		staged, projected, added, err := sysml.CreateElement(source, model, owner, sysml.ElementDeclaration{Kind: step.kind})
		if err != nil {
			t.Fatalf("create %s: %v", step.kind, err)
		}
		var relationID string
		source, model, relationID, err = sysml.AddCreatedRelationship(staged, projected, owner, added, owner+"::"+step.existing, step.link)
		if err != nil {
			t.Fatalf("create and link %s: %v", step.link, err)
		}
		relation := model.Element(relationID)
		if relation == nil || relation.Kind != step.link || relation.SourceID != owner+"::"+step.existing || relation.TargetID != added {
			t.Fatalf("invalid created %s: %+v", step.link, relation)
		}
	}
	runner := NewRunner(DefaultHome(), "java")
	checked, err := runner.Check(context.Background(), map[string]string{"Compound.sysml": source})
	if err != nil || checked.Status != "passed" {
		t.Fatalf("native validation: %v, %+v\n%s", err, checked.Diagnostics, source)
	}
}
