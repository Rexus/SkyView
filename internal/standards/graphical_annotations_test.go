package standards

import (
	"context"
	"os"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
)

func TestNativeGraphicalAnnotations(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires installed pinned native checker")
	}
	source := "package Annotations { part def Ordinary; part device : Ordinary; }\n"
	model := sysml.Parse(source)
	const owner = "Annotations"
	const device = owner + "::device"
	for _, step := range []sysml.ElementDeclaration{
		{Kind: "comment", CommentText: "Explicit maintenance note.", About: device},
		{Kind: "metadata", IsDef: true, Name: "MaintenanceMarker"},
		{Kind: "metadata", Type: "MaintenanceMarker", About: device},
	} {
		var id string
		var err error
		source, model, id, err = sysml.CreateElement(source, model, owner, step)
		if err != nil {
			t.Fatalf("create %+v: %v", step, err)
		}
		if step.About != "" {
			targets := model.Element(id).Annotation.Targets
			if len(targets) != 1 || targets[0].ID != device {
				t.Fatalf("annotation targets did not resolve: %+v", targets)
			}
		}
	}
	source, err := sysml.SetDoc(source, model, device, "Owner documentation")
	if err != nil {
		t.Fatal(err)
	}
	runner := NewRunner(DefaultHome(), "java")
	report, err := runner.Check(context.Background(), map[string]string{"Annotations.sysml": source})
	if err != nil || report.Status != "passed" {
		t.Fatalf("official checker rejected graphical annotations: %v\n%s\n%+v", err, source, report.Diagnostics)
	}
	const invalid = "package Wrong { part def Ordinary; part device : Ordinary; metadata invalid : Ordinary about device; }"
	report, err = runner.Check(context.Background(), map[string]string{"Wrong.sysml": invalid})
	if err != nil || report.Status != "failed" {
		t.Fatalf("official checker did not reject an ordinary part as a metadata type: %v, %+v", err, report.Diagnostics)
	}
}
