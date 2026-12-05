package views

import (
	"bytes"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
)

func TestActionFlowUsesModeledOrderAndSharedDrawing(t *testing.T) {
	raw, err := os.ReadFile("testdata/action-flow/SequentialActions.sysml")
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	m := sysml.Parse(source)
	if len(m.Diagnostics) != 0 {
		t.Fatalf("unexpected projection findings: %+v", m.Diagnostics)
	}
	for _, scope := range []string{"ExplicitOrder", "InlineOrder"} {
		t.Run(scope, func(t *testing.T) {
			subject := "SequentialActions::" + scope
			view, err := NewActionFlow(m, subject)
			if err != nil {
				t.Fatal(err)
			}
			scene, err := BuildModelScene(source, view, m)
			if err != nil {
				t.Fatal(err)
			}
			names := make([]string, 0, len(scene.Nodes))
			for _, node := range scene.Nodes {
				names = append(names, node.Label)
			}
			if !slices.Equal(names, []string{"Start", "inspect", "archive", "Done"}) {
				t.Fatal("actions were ordered by declaration instead of succession", names)
			}
			if len(scene.Edges) != 3 {
				t.Fatal("incomplete view")
			}
			for i, edge := range scene.Edges {
				native := m.Element(edge.ElementID)
				if native == nil || native.Spans.Decl.End <= native.Spans.Decl.Start || !strings.Contains(edge.SVG, `data-kind="succession"`) ||
					edge.From != scene.Nodes[i].Key || edge.To != scene.Nodes[i+1].Key {
					t.Fatalf("lost source location or edge direction: %+v", edge)
				}
			}
			if strings.Count(scene.Nodes[0].SVG, "<circle") != 1 || strings.Count(scene.Nodes[3].SVG, "<circle") != 2 {
				t.Fatal("missing native succession or start/done glyphs")
			}
			export, err := Render(source, view)
			if err != nil || !bytes.Equal(export, []byte(scene.SVG)) {
				t.Fatalf("saved view and offline SVG differ: %v", err)
			}
			view.Edges[1].From, view.Edges[1].To = view.Edges[1].To, view.Edges[1].From
			if err := view.Validate(m); err == nil || !strings.Contains(err.Error(), "endpoints differ") {
				t.Fatalf("reversed succession was accepted: %v", err)
			}
		})
	}
	if _, err := NewActionFlow(m, "SequentialActions::Unordered"); err == nil {
		t.Fatal("invented a sequence for unordered declarations")
	}
	view, err := NewActionFlow(m, "SequentialActions::ExplicitOrder")
	if err != nil {
		t.Fatal(err)
	}
	stale := sysml.Parse(strings.Replace(source, "succession finish", "succession closeOut", 1))
	if err := view.Validate(stale); err == nil || !strings.Contains(err.Error(), "stale Action flow succession") {
		t.Fatalf("a stale source identity was accepted: %v", err)
	}
}

func TestActionFlowRejectsBrokenAndNonlinearSequences(t *testing.T) {
	for _, tc := range []struct{ name, source, message string }{
		{"missing", "action a; first start then missing;", "unresolved"},
		{"ambiguous", "action a; action a; first start then a;", "unresolved"},
		{"branch", "action a; action b; first start then a; first start then b;", "branching"},
		{"loop", "action a; action b; first a then b; first b then a;", "cycle"},
		{"unsupported", "action a; action b; first a then b; decide choice;", "support"},
		{"nested", "action a { action inner; } action b; first a then b;", "nested"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			model := sysml.Parse("package P { action def Sequence { " + tc.source + " } }")
			_, err := NewActionFlow(model, "P::Sequence")
			if err == nil || !strings.Contains(err.Error(), tc.message) {
				t.Fatalf("expected %q diagnosis, got %v", tc.message, err)
			}
		})
	}
}

func TestActionFlowOmitsUnmodeledMarkers(t *testing.T) {
	const source = "package P { action def Sequence { action a; action b; first a then b; } }"
	view, err := NewActionFlow(sysml.Parse(source), "P::Sequence")
	if err != nil {
		t.Fatal(err)
	}
	if len(view.Nodes) != 2 || len(view.Edges) != 1 || strings.HasPrefix(view.Nodes[0].Element, "builtin:") {
		t.Fatal("added an endpoint absent from the source")
	}
}
