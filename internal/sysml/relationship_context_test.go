package sysml

import (
	"os"
	"slices"
	"strings"
	"testing"
)

func TestContextualAmbiguityRefusesDependencyEndpoint(t *testing.T) {
	source, err := os.ReadFile("testdata/contextual-relationships-negative/Model.sysml")
	if err != nil {
		t.Fatal(err)
	}
	m := Parse(string(source))
	if element, err := m.Select("occurrence:InvalidContext::host#duplicate"); err == nil || element != nil ||
		!strings.Contains(err.Error(), "ambiguous member") {
		t.Fatalf("expected ambiguous inherited member control: %+v, %v", element, err)
	}
	relation := m.Element("InvalidContext::ambiguous")
	if relation == nil || relation.SourceID != "" || len(relation.SourceDiagramIDs) != 0 || relation.TargetID != "InvalidContext::receiver" {
		t.Fatalf("ambiguous inheritance produced a dependency source: %+v", relation)
	}
	if !slices.ContainsFunc(m.Diagnostics, func(diag Diagnostic) bool {
		return diag.ElementID == relation.ID && strings.Contains(diag.Message, "Ambiguous dependency source")
	}) {
		t.Fatalf("expected dependency diagnostic: %+v", m.Diagnostics)
	}
}

func TestContextualSpecializationsRetainReferencesToBothDefinitions(t *testing.T) {
	definitions, err := os.ReadFile("testdata/contextual-relationships/Definitions.sysml")
	if err != nil {
		t.Fatal(err)
	}
	m := Parse(string(definitions))
	if len(m.Diagnostics) != 0 || len(m.Unsupported) != 0 {
		t.Fatalf("projection reported findings: %+v, %+v", m.Diagnostics, m.Unsupported)
	}
	for spelling, target := range map[string]string{"Computing": "ContextTypes::Computing", "Networked": "ContextTypes::Networked"} {
		if !slices.ContainsFunc(m.References, func(ref Reference) bool {
			return ref.ElementID == target && m.Content[ref.Span.Start:ref.Span.End] == spelling
		}) {
			t.Fatalf("missing reference from the specialization list to %s", target)
		}
	}
}
