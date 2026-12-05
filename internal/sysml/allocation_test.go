package sysml

import (
	"slices"
	"strings"
	"testing"
)

func TestAllocationReportsUnresolvedEndsAndKeepsParallelIdentities(t *testing.T) {
	const source = `package Placement {
		part def Host { part service; }
		part node : Host;
		part rack;
		part ambiguous;
		part ambiguous;
		allocate node.service to rack;
		allocate node.service to rack;
		allocation missing allocate node.absent to rack;
		allocation uncertain allocate ambiguous to rack;
	}`
	model := Parse(source)
	var ids []string
	for _, e := range model.Elements {
		if e.Kind == "allocation" && e.Spans.Name.Start == e.Spans.Name.End {
			if e.SourceOccurrenceID == "" || e.SourceID != "Placement::Host::service" || e.TargetID != "Placement::rack" {
				t.Fatalf("anonymous allocation lost resolved ends: %+v", e)
			}
			ids = append(ids, e.ID)
		}
	}
	if len(ids) != 2 || ids[0] == ids[1] {
		t.Fatalf("parallel allocation identities: %v", ids)
	}
	reformatted := Parse(strings.ReplaceAll(source, "node.service", "node . service"))
	for _, id := range ids {
		if e := reformatted.Element(id); e == nil {
			t.Fatalf("formatting changed anonymous allocation identity %q", id)
		}
	}
	for name, finding := range map[string]string{"missing": "Unresolved allocation source", "uncertain": "Ambiguous allocation source"} {
		e := model.Element("Placement::" + name)
		if e == nil || e.SourceID != "" || e.SourceOccurrenceID != "" || e.TargetID != "Placement::rack" {
			t.Fatalf("invalid allocation produced an invented end: %+v", e)
		}
		if !slices.ContainsFunc(model.Diagnostics, func(d Diagnostic) bool {
			return d.ElementID == e.ID && strings.Contains(d.Message, finding)
		}) {
			t.Fatalf("missing diagnostic for %s", name)
		}
	}
}
