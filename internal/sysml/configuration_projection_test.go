package sysml

import (
	"strings"
	"testing"
)

func TestConfigurationRetainsSymbolicMultiplicityAndAssertions(t *testing.T) {
	const source = `package ProjectionProbe {
    part def CountConfiguration {
        attribute hostCount : ScalarValues::Integer;
        attribute counts : ScalarValues::Integer[hostCount] ordered nonunique;
        assert constraint <'COUNT-BOUND'> { hostCount >= 1 }
        assert constraint <'SECOND-BOUND'> { hostCount >= 1 }
    }
}`
	model := Parse(source)
	if len(model.Diagnostics) != 0 || len(model.Unsupported) != 0 {
		t.Fatalf("valid configuration should project cleanly: %+v %+v", model.Diagnostics, model.Unsupported)
	}
	const prefix = "ProjectionProbe::CountConfiguration"
	counts := model.Element(prefix + "::counts")
	if counts == nil || counts.Multiplicity != "hostCount" || !counts.Ordered || !counts.Nonunique {
		t.Fatalf("multiplicity or modifiers lost: %+v", counts)
	}
	for span, want := range map[Span]string{
		counts.Spans.Multiplicity: "hostCount",
		counts.Spans.Ordered:      "ordered",
		counts.Spans.Nonunique:    "nonunique",
	} {
		if got := source[span.Start:span.End]; got != want {
			t.Errorf("source span = %q, want %q", got, want)
		}
	}
	refsAt := map[Span]string{}
	for _, ref := range model.References {
		refsAt[ref.Span] = ref.ElementID
	}
	if got := refsAt[counts.Spans.Multiplicity]; got != prefix+"::hostCount" {
		t.Errorf("multiplicity bound resolves to %q", got)
	}
	assertions := map[string]*Element{}
	for _, entry := range model.Children(prefix) {
		if entry.Kind == "constraint" {
			assertions[entry.ShortName] = entry
		}
	}
	if len(assertions) != 2 || model.Element(prefix+"::constraint") != nil {
		t.Fatalf("expected two assertions with distinct identities: %+v", assertions)
	}
	for _, shortName := range []string{"COUNT-BOUND", "SECOND-BOUND"} {
		assertion := assertions[shortName]
		if assertion == nil || assertion.Name != "" || assertion.ConstraintRole != "assert" || assertion.Expression != "hostCount >= 1" {
			t.Fatalf("assertion %s lost meaning: %+v", shortName, assertion)
		}
		spans := assertion.Spans
		decl := "assert constraint <'" + shortName + "'> { hostCount >= 1 }"
		if source[spans.Decl.Start:spans.Decl.End] != decl || source[spans.ShortName.Start:spans.ShortName.End] != "'"+shortName+"'" ||
			source[spans.Expression.Start:spans.Expression.End] != assertion.Expression {
			t.Errorf("assertion %s lost source spans: %+v", shortName, spans)
		}
		use := Span{Start: spans.Expression.Start, End: spans.Expression.Start + len("hostCount")}
		if got := refsAt[use]; got != prefix+"::hostCount" {
			t.Errorf("assertion %s bound resolves to %q", shortName, got)
		}
	}
	if assertions["COUNT-BOUND"].ID == assertions["SECOND-BOUND"].ID || model.Content != source {
		t.Fatal("assertions share identity or source was rewritten")
	}
}

func TestConfigurationProjectsMultiplicityVariantsAndNegation(t *testing.T) {
	const source = `package ProjectionProbe {
    part def CountConfiguration {
        attribute 'max count' : ScalarValues::Integer;
        attribute range[0..'max count'] nonunique ordered : ScalarValues::Integer;
        attribute samples : ScalarValues::Integer ordered;
        assert not constraint <'INVALID'> 'Invalid count' { 'max count' < 1 }
    }
}`
	model := Parse(source)
	if len(model.Diagnostics) != 0 || len(model.Unsupported) != 0 {
		t.Fatalf("valid declaration variants should project cleanly: %+v %+v", model.Diagnostics, model.Unsupported)
	}
	const prefix = "ProjectionProbe::CountConfiguration::"
	rangeElement := model.Element(prefix + "range")
	if rangeElement == nil || rangeElement.Multiplicity != "0..'max count'" || !rangeElement.Nonunique || !rangeElement.Ordered {
		t.Fatalf("range not preserved: %+v", rangeElement)
	}
	ref := Span{Start: rangeElement.Spans.Multiplicity.Start + len("0.."), End: rangeElement.Spans.Multiplicity.End}
	var found bool
	for _, candidate := range model.References {
		if candidate.Span == ref && candidate.ElementID == prefix+"max count" {
			found = true
		}
	}
	if !found {
		t.Errorf("quoted upper bound did not resolve: %+v", model.References)
	}
	samples := model.Element(prefix + "samples")
	if samples == nil || !samples.Ordered || samples.Nonunique || samples.Multiplicity != "" {
		t.Errorf("standalone ordered not preserved: %+v", samples)
	}
	invalid := model.Element(prefix + "Invalid count")
	if invalid == nil || invalid.ConstraintRole != "assert" || !invalid.Negated || invalid.ShortName != "INVALID" {
		t.Errorf("assertion negation or identification lost: %+v", invalid)
	}
}

func TestConfigurationProjectionRecoversFromUnclosedMultiplicity(t *testing.T) {
	const source = `part def Bad {
    attribute hostCount : ScalarValues::Integer;
    attribute counts : ScalarValues::Integer[hostCount;
    assert constraint <'NEXT'> { hostCount >= 1 }
}`
	model := Parse(source)
	if len(model.Diagnostics) != 1 || model.Diagnostics[0].Severity != SeverityError ||
		!strings.Contains(model.Diagnostics[0].Message, "Expected ']'") {
		t.Fatalf("unclosed multiplicity not diagnosed: %+v", model.Diagnostics)
	}
	children := model.Children("Bad")
	if len(children) != 3 || children[2].ShortName != "NEXT" || children[2].Expression != "hostCount >= 1" {
		t.Fatalf("unclosed multiplicity swallowed the next member: %+v", children)
	}
}

func TestConfigurationProjectionPreservesUnsupportedNestedExpression(t *testing.T) {
	const source = `part def Readings {
    attribute readings : ScalarValues::Integer[*];
    assert constraint <'NONNEGATIVE'> { readings->forAll { in reading; reading >= 0 } }
    attribute lastReading : ScalarValues::Integer;
}`
	model := Parse(source)
	children := model.Children("Readings")
	if len(children) != 3 || children[2].Name != "lastReading" {
		t.Fatalf("nested constraint expression changed member ownership: %+v", children)
	}
	assertion := children[1]
	want := "readings->forAll { in reading; reading >= 0 }"
	if assertion.Expression != want || source[assertion.Spans.Expression.Start:assertion.Spans.Expression.End] != want {
		t.Errorf("lost nested expression: %+v", assertion)
	}
	if len(model.Unsupported) != 1 || !strings.Contains(model.Unsupported[0].Reason, "Expression form") {
		t.Errorf("expected an explicit projection limitation: %+v", model.Unsupported)
	}
}

func TestConditionalOperandsPreserveSourceAndReferences(t *testing.T) {
	const value = "running and (if 'if' ? backupReady else fallbackReady)"
	const source = `package ConditionalProjection {
    part def Station {
        attribute running : ScalarValues::Boolean;
        attribute 'if' : ScalarValues::Boolean;
        attribute backupReady : ScalarValues::Boolean;
        attribute fallbackReady : ScalarValues::Boolean;
        attribute allowed : ScalarValues::Boolean = ` + value + `;
        assert constraint <'NESTED'> { if running and backupReady ? (if 'if' ? true else false) else fallbackReady }
    }
}`
	model := Parse(source)
	requireClean(t, model)
	const prefix = "ConditionalProjection::Station::"
	allowed := model.Element(prefix + "allowed")
	if allowed == nil || allowed.Value != value || source[allowed.Spans.Value.Start:allowed.Spans.Value.End] != value {
		t.Fatalf("conditional value or source span changed: %+v", allowed)
	}
	refsAt := map[string]string{}
	for _, ref := range model.References {
		if ref.Span.Start >= allowed.Spans.Value.Start && ref.Span.End <= allowed.Spans.Value.End {
			refsAt[source[ref.Span.Start:ref.Span.End]] = ref.ElementID
		}
	}
	if len(refsAt) != 4 {
		t.Fatalf("conditional keywords or operand references projected incorrectly: %+v", refsAt)
	}
	for _, name := range []string{"running", "'if'", "backupReady", "fallbackReady"} {
		if want := prefix + strings.Trim(name, "'"); refsAt[name] != want {
			t.Errorf("reference %q = %q, want %q", name, refsAt[name], want)
		}
	}
	if model.Content != source {
		t.Fatal("conditional projection rewrote source")
	}
}

func TestConditionalOperandsDiagnoseAccurately(t *testing.T) {
	for _, tc := range []struct {
		name, value, severity, message string
		unsupported                    bool
	}{
		{"missing delimiter", "true and (if flag else false)", SeverityError, "Expected '?'", false},
		{"missing else", "true and (if flag ? false)", SeverityError, "Expected 'else'", false},
		{"non-Boolean test", "true and (if 1 ? true else false)", SeverityWarning, "requires a Boolean condition", false},
		{"unprojected test operator", "true and (if 2 ** 3 > 0 ? true else false)", SeverityWarning, "not yet supported", true},
		{"unprojected else operator", "true and (if flag ? true else false implies true)", SeverityWarning, "not yet supported", true},
		{"null coalescing", "true and (if flag ?? false ? true else false)", SeverityWarning, "not yet supported", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const prefix = "ConditionalProjection::Station::"
			source := `package ConditionalProjection {
    part def Station {
        attribute flag : ScalarValues::Boolean;
        attribute allowed : ScalarValues::Boolean = ` + tc.value + `;
        attribute untouched : ScalarValues::Integer;
    }
}`
			model := Parse(source)
			if len(model.Diagnostics) != 1 || model.Diagnostics[0].Severity != tc.severity ||
				model.Diagnostics[0].ElementID != prefix+"allowed" || !strings.Contains(model.Diagnostics[0].Message, tc.message) {
				t.Fatalf("conditional diagnosed incorrectly: %+v", model.Diagnostics)
			}
			if (len(model.Unsupported) != 0) != tc.unsupported || len(model.Unsupported) > 1 {
				t.Errorf("conditional projection support diagnosed incorrectly: %+v", model.Unsupported)
			}
			if model.Content != source || model.Element(prefix+"untouched") == nil {
				t.Error("conditional projection changed source or consumed the next declaration")
			}
		})
	}
}
