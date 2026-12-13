package standards

import (
	"os"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
)

func TestNativeRequirementConstraintPreview(t *testing.T) {
	bytes, err := os.ReadFile("testdata/RequirementConstraintPreview.sysml")
	if err != nil {
		t.Fatal(err)
	}
	source := string(bytes)
	model := sysml.Parse(source)
	var required, assumption, formal, empty, requirement *sysml.Element
	for _, element := range model.Elements {
		switch element.Name {
		case "operatingProcedure":
			required = element
		case "staffing":
			assumption = element
		case "formalCheck":
			formal = element
		case "noBody":
			empty = element
		case "SafeOperation":
			requirement = element
		}
	}
	if required == nil || assumption == nil || formal == nil || empty == nil || requirement == nil {
		t.Fatalf("no requirement or constraint projection: %+v", model.Diagnostics)
	}
	for _, want := range []struct {
		element  *sysml.Element
		role     string
		language string
		prefix   string
	}{
		{required, "require", "English", `language "English" /*`},
		{assumption, "assume", "en", `rep <'REP-1'> operatingNote language "en" /*`},
	} {
		if want.element.ConstraintRole != want.role || len(want.element.TextualRepresentations) != 1 ||
			want.element.Expression != "" || want.element.Doc != "" {
			t.Fatalf("annotation was conflated with expression or documentation: %+v", want.element)
		}
		representation := want.element.TextualRepresentations[0]
		if representation.Language != want.language || !strings.HasPrefix(representation.Source, want.prefix) ||
			!strings.HasSuffix(representation.Source, "*/") ||
			source[representation.Declaration.Start:representation.Declaration.End] != representation.Source {
			t.Fatalf("source or language changed: %+v", representation)
		}
	}
	text := required.TextualRepresentations[0].Text
	if !strings.HasPrefix(text, "The rig shall") || !strings.Contains(text, "\n\nRecord every inspection") ||
		!strings.Contains(text, "\n* Confirm") || !strings.Contains(text, "\n  * Record") || strings.Contains(text, "ordinary comment") {
		t.Fatalf("prose lost authored text or formatting: %q", text)
	}
	if formal.Expression != "true and not false" || len(formal.TextualRepresentations) > 0 || empty.Expression != "" ||
		len(empty.TextualRepresentations) > 0 || requirement.Doc != "**Design rationale:** Keep verification records separate." {
		t.Fatalf("formal, empty or documentation projection changed: %+v %+v %+v", formal, empty, requirement)
	}
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		return
	}
	runner := NewRunner(DefaultHome(), "java")
	const file = "RequirementConstraintPreview.sysml"
	report, err := runner.Check(t.Context(), map[string]string{file: source})
	if err != nil || report.Status != "passed" {
		t.Fatalf("pinned Pilot did not accept the constraint fixture: %v, %+v", err, report.Diagnostics)
	}
	bad := strings.Replace(source, `language "English"`, `language English`, 1)
	report, err = runner.Check(t.Context(), map[string]string{file: bad})
	if err != nil || report.Status != "failed" {
		t.Fatalf("pinned Pilot did not reject an unquoted language tag: %v, %+v", err, report.Diagnostics)
	}
}
