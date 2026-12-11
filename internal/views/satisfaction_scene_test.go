package views

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
)

func TestModelNodesIncludeResolvedCrossFileRelationshipEndpoints(t *testing.T) {
	const active = "Assembly.sysml"
	files := map[string]string{
		active: `package Assembly {
			part controller;
			satisfy Needs::ready by controller;
			verification check { objective { verify Needs::tested; } }
			allocate controller to Needs::equipment;
			satisfy Needs::missing by controller;
		}`,
		"Needs.sysml": "package Needs { requirement ready; requirement tested; part equipment; requirement unrelated; }",
	}
	model := sysml.ParseProject(active, files[active], files)
	glyphs := ModelNodes(model, DefaultPalette())
	for _, id := range []string{"Assembly::controller", "Assembly::check", "Needs::ready", "Needs::tested", "Needs::equipment"} {
		element, err := model.Select(id)
		if err != nil {
			t.Fatal(err)
		}
		node, ok := glyphs[element.ID]
		if !ok || node.ElementID != element.ID || node.Width <= 0 || node.Height <= 0 ||
			!strings.Contains(node.SVG, "<title>"+id+"</title>") {
			t.Errorf("missing native glyph for %s: %+v", id, node)
		}
	}
	unrelated, err := model.Select("Needs::unrelated")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := glyphs[unrelated.ID]; ok {
		t.Fatal("an unrelated external requirement was added to the diagram")
	}
	if _, ok := glyphs[""]; ok {
		t.Fatal("an unresolved endpoint was added to the diagram")
	}
}

func TestGraphicalRelationshipCaseAndSatisfactionSceneAndSVG(t *testing.T) {
	for _, test := range []struct{ kind, declaration, label string }{
		{"satisfy", "part system; requirement ready; satisfy ready by system;", "«satisfy»"},
		{"verify", "requirement ready; verification system { objective { verify ready; } }", "«verify»"},
	} {
		t.Run(test.kind, func(t *testing.T) {
			verifyRequirementRelationshipScene(t, "package Design { "+test.declaration+" }", test.kind, test.label)
		})
	}
}

func verifyRequirementRelationshipScene(t *testing.T, source, kind, label string) {
	t.Helper()
	const system, ready = "Design::system", "Design::ready"
	model := sysml.Parse(source)
	var relationship string
	for _, element := range model.Elements {
		if element.Kind == kind {
			relationship = element.ID
		}
	}
	view := View{ID: "design", Title: "Design", Owner: ".", Subject: "Design", Presentation: true, Width: 620, Height: 260,
		Nodes: []Node{
			{Element: system, X: 40, Y: 80, Width: 200, Height: 100},
			{Element: ready, X: 380, Y: 80, Width: 200, Height: 100},
		},
		Edges: []Edge{{Element: relationship, From: system, To: ready, Points: [][2]float64{{240, 130}, {380, 130}}, Label: [2]float64{310, 120}}},
	}
	scene, err := BuildModelScene(source, view, model)
	if err != nil {
		t.Fatal(err)
	}
	edge := scene.Edges[0]
	if edge.ElementID != relationship || edge.From != system || edge.To != ready || edge.Label != label ||
		!strings.Contains(edge.SVG, `data-kind="`+kind+`"`) {
		t.Fatalf("saved %s relationship lost scope, kind or direction: %+v", kind, edge)
	}
	exported, err := RenderModel(source, view, model)
	if err != nil || !bytes.Equal(exported, []byte(scene.SVG)) {
		t.Fatalf("SVG export differs from the saved scene: %v", err)
	}
	view.Edges[0].From, view.Edges[0].To = ready, system
	if _, err := BuildModelScene(source, view, model); err == nil || !strings.Contains(err.Error(), "endpoints differ") {
		t.Fatalf("the saved view accepted a reversed %s relationship: %v", kind, err)
	}
}
