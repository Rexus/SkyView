package views

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestSavedCrossingGapsAreStrictlyInterior(t *testing.T) {
	horizontal := SceneEdge{Points: []routePoint{{0, 50}, {50, 50}, {100, 50}}}
	for _, tt := range []struct {
		name     string
		other    SceneEdge
		crossing bool
	}{
		{"orthogonal crossing at a collinear point", SceneEdge{Points: []routePoint{{50, 100}, {50, 0}}}, true},
		{"parallel overlap", SceneEdge{Points: []routePoint{{20, 50}, {80, 50}}}, false},
		{"disjoint", SceneEdge{Points: []routePoint{{150, 0}, {150, 100}}}, false},
		{"near endpoint", SceneEdge{Points: []routePoint{{50, 45}, {50, 100}}}, false},
		{"shared bend", SceneEdge{Points: []routePoint{{20, 50}, {50, 50}, {50, 100}}}, false},
		{"diagonal", SceneEdge{Points: []routePoint{{0, 0}, {100, 100}}}, false},
		{"unrouted", SceneEdge{Unrouted: true, Points: []routePoint{{50, 0}, {50, 100}}}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			edges := []SceneEdge{horizontal, tt.other}
			markCrossingGaps(edges)
			if tt.crossing && !slices.Equal(edges[0].Gaps, []routePoint{{50, 50}}) ||
				!tt.crossing && len(edges[0].Gaps) != 0 || len(edges[1].Gaps) != 0 {
				t.Fatalf("unexpected gap geometry: %v and %v", edges[0].Gaps, edges[1].Gaps)
			}
		})
	}
	edges := []SceneEdge{horizontal, {Points: []routePoint{{55, 0}, {55, 100}}},
		{Points: []routePoint{{50, 0}, {50, 100}}}, {Points: []routePoint{{50, 10}, {50, 90}}}}
	markCrossingGaps(edges)
	if want := []routePoint{{50, 50}, {55, 50}}; !slices.Equal(edges[0].Gaps, want) {
		t.Fatalf("distinct crossings must both render, without duplicating a mask for the same point: %v", edges[0].Gaps)
	}
	self := []SceneEdge{{Points: []routePoint{{0, 50}, {100, 50}, {100, 0}, {50, 0}, {50, 100}}}}
	markCrossingGaps(self)
	if len(self[0].Gaps) != 0 {
		t.Fatalf("a connector must not mask itself: %v", self[0].Gaps)
	}
}

func TestSavedCrossingPreservesNativeSceneAndSVG(t *testing.T) {
	const source = `package Crossings {
		part west;
		part east;
		part north;
		part south;
		dependency across from west to east;
		dependency down from north to south;
	}`
	const west, east, north, south = "Crossings::west", "Crossings::east", "Crossings::north", "Crossings::south"
	const across, down = "Crossings::across", "Crossings::down"
	view := View{ID: "crossings", Title: "Independent routes", Owner: ".", Subject: "Crossings", Presentation: true, Width: 840, Height: 640,
		Nodes: []Node{
			{Element: west, X: 40, Y: 280, Width: 160, Height: 100},
			{Element: east, X: 650, Y: 280, Width: 160, Height: 100},
			{Element: north, X: 340, Y: 80, Width: 160, Height: 100},
			{Element: south, X: 340, Y: 480, Width: 160, Height: 100},
		},
		Edges: []Edge{
			{Element: across, From: west, To: east, Points: []routePoint{{200, 330}, {420, 330}, {650, 330}}, Label: routePoint{310, 320}, RouteMoved: true},
			{Element: down, From: north, To: south, Points: []routePoint{{420, 180}, {420, 480}}, Label: routePoint{450, 230}, RouteMoved: true},
		},
	}
	before, _ := json.Marshal(view)
	scene, err := BuildScene(source, view)
	if err != nil {
		t.Fatal(err)
	}
	if len(scene.Edges) != len(view.Edges) {
		t.Fatalf("expected both native edges in the scene, got %d", len(scene.Edges))
	}
	for i, edge := range scene.Edges {
		stored := view.Edges[i]
		if edge.ElementID != stored.Element || edge.From != stored.From || edge.To != stored.To ||
			!slices.Equal(edge.Points, stored.Points) || len(edge.EditPoints) != 0 || edge.Unrouted {
			t.Fatalf("a crossing changed the identity or route: %+v", edge)
		}
	}
	horizontal, vertical := scene.Edges[0], scene.Edges[1]
	if want := []routePoint{{420, 330}}; !slices.Equal(horizontal.Gaps, want) || len(vertical.Gaps) != 0 {
		t.Fatalf("only the horizontal connector should have a gap: %v and %v", horizontal.Gaps, vertical.Gaps)
	}
	if !strings.Contains(horizontal.SVG, `<circle cx="420" cy="330" r="4.5" fill="black"/>`) ||
		!strings.Contains(horizontal.SVG, `mask="url(#relationship-crossings-0)"`) || strings.Contains(vertical.SVG, "<mask") {
		t.Fatalf("SVG and scene disagree about the transparent crossing gap: %s\n%s", horizontal.SVG, vertical.SVG)
	}
	exported, err := Render(source, view)
	if err != nil || string(exported) != scene.SVG {
		t.Fatalf("preview and export differ: %v", err)
	}
	if after, _ := json.Marshal(view); string(after) != string(before) {
		t.Fatal("renderer changed the saved view")
	}
}
