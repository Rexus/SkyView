package sysml

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestExpressionProjectionRetainsOptionalAndSequenceOperands(t *testing.T) {
	contents, err := os.ReadFile("testdata/ExpressionProjection.sysml")
	if err != nil {
		t.Fatal(err)
	}
	source := string(contents)
	model := Parse(source)
	requireClean(t, model)
	if model.Content != source {
		t.Fatal("projection changed the native source")
	}
	const assembly = "ExpressionProjection::Assembly::"
	const sample = "ExpressionProjection::sample::"
	for _, test := range []struct {
		value string
		refs  []string
	}{
		{"('unit-a', 'unit-b')", []string{sample + "unit-a", sample + "unit-b"}},
		{"if candidate === null ? null else candidate", []string{assembly + "candidate", assembly + "candidate"}},
		{"if candidate === null ? false else (candidate !== empty and candidate !== ())",
			[]string{assembly + "candidate", assembly + "candidate", assembly + "empty", assembly + "candidate"}},
		{"'null' === null", []string{assembly + "null"}},
		{"(if active ? 1 else 2, (3, 4,), 5,)", []string{assembly + "active"}},
	} {
		t.Run(test.value, func(t *testing.T) {
			index := slices.IndexFunc(model.Elements, func(element *Element) bool { return element.Value == test.value })
			if index == -1 {
				t.Fatalf("value did not project: %s", test.value)
			}
			span := model.Elements[index].Spans.Value
			if raw := source[span.Start:span.End]; raw != test.value {
				t.Fatalf("value span = %q, want %q", raw, test.value)
			}
			var refs []string
			for _, ref := range model.References {
				if ref.Span.Start >= span.Start && ref.Span.End <= span.End {
					refs = append(refs, ref.ElementID)
				}
			}
			if !slices.Equal(refs, test.refs) {
				t.Errorf("operand links = %v, want %v", refs, test.refs)
			}
		})
	}
}

func TestExpressionProjectionRejectsMalformedTupleAndOptionalComparison(t *testing.T) {
	for _, test := range []struct{ value, message string }{
		{"(1,, 2)", "Expected an expression operand"},
		{"if candidate === ? false else true", "Expected an expression operand"},
		{"if candidate === null ? false", "Expected 'else'"},
	} {
		t.Run(test.value, func(t *testing.T) {
			source := `package ExpressionProjection {
    part def Device;
    part choice : Device {
        ref part candidate : Device[0..1];
        attribute broken : ScalarValues::Boolean = ` + test.value + `;
        attribute intact : ScalarValues::Boolean = true;
    }
}`
			model := Parse(source)
			if len(model.Diagnostics) != 1 || model.Diagnostics[0].Severity != SeverityError ||
				model.Diagnostics[0].ElementID != "ExpressionProjection::choice::broken" ||
				!strings.Contains(model.Diagnostics[0].Message, test.message) {
				t.Fatalf("expected a localized syntax error, got %+v", model.Diagnostics)
			}
			if model.Content != source || model.Element("ExpressionProjection::choice::intact") == nil {
				t.Fatal("syntax recovery changed source or consumed the next declaration")
			}
		})
	}
}
