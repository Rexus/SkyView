package sysml

import (
	"strings"
	"testing"
)

func TestDocumentationMarkdownSurvivesSourceEdits(t *testing.T) {
	source := "package Demo {\n    part example;\n}"
	doc := strings.Join([]string{
		"# Flight controls", "",
		"* First item with **emphasis**  ", "    * Nested item", "",
		"```text", "  preserve code indentation", "```",
	}, "\n")
	edited, err := SetDoc(source, Parse(source), "Demo::example", doc)
	if err != nil {
		t.Fatal(err)
	}
	model := Parse(edited)
	element := model.Element("Demo::example")
	if element == nil || element.Doc != doc {
		t.Fatalf("Markdown changed after save: %#v", element)
	}
	if _, err := SetDoc(edited, model, element.ID, "cannot include */ as literal SysML doc"); err == nil {
		t.Fatal("accepted a block-comment terminator")
	}
	indented := "    first line of code\n      second line"
	edited, err = SetDoc(edited, model, element.ID, indented)
	if err != nil || Parse(edited).Element(element.ID).Doc != indented {
		t.Fatalf("indented code changed after save: %v", err)
	}
}

func TestDocumentationLegacyAndAuthoredFormatting(t *testing.T) {
	for _, tt := range []struct{ source, want string }{
		{"/*\n     * Previously saved prose\n     * Next paragraph\n    */", "Previously saved prose\nNext paragraph"},
		{"/*\n        * A Markdown list\n          * A nested list\n    */", "* A Markdown list\n  * A nested list"},
		{"/* **Inline**\r\n        continuation", "**Inline**\ncontinuation"},
	} {
		if got := DocText(tt.source); got != tt.want {
			t.Errorf("DocText(%q) = %q, want %q", tt.source, got, tt.want)
		}
	}
}

func TestNamedDocumentationAndTextOnlyConstraint(t *testing.T) {
	const source = "package Review { requirement evidence {\n" +
		"  doc <'REV'> SatisfactionReview locale \"en\" /* Review notes. */\n" +
		"  require constraint { doc /* Clients shall verify artifacts before use. */ }\n" +
		"} }"
	model := Parse(source)
	requirement := model.Element("Review::evidence")
	if requirement == nil || requirement.Doc != "Review notes." || len(requirement.Children) != 1 {
		t.Fatalf("incorrect requirement projection: %+v", requirement)
	}
	constraint := model.Element(requirement.Children[0])
	if constraint == nil || constraint.Kind != "constraint" || constraint.Doc == "" || constraint.Expression != "" {
		t.Fatalf("incorrect constraint projection: %+v", constraint)
	}
	if len(model.Diagnostics) != 1 || model.Diagnostics[0].Severity != SeverityInfo ||
		model.Diagnostics[0].ElementID != constraint.ID || model.Diagnostics[0].Hint == "" {
		t.Fatalf("expected a single actionable note: %+v", model.Diagnostics)
	}
	if d := model.Diagnostics[0]; d.Range == nil || source[d.Range.Start:d.Range.End] != "doc" {
		t.Fatalf("incorrect note range: %+v", d)
	}
	edited, err := SetDoc(source, model, requirement.ID, "Updated review.")
	if err != nil || !strings.Contains(edited, "doc <'REV'> SatisfactionReview locale \"en\"") ||
		Parse(edited).Element(requirement.ID).Doc != "Updated review." {
		t.Fatalf("editing did not preserve documentation identity and locale: %v\n%s", err, edited)
	}
}
