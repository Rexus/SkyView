package views

import (
	"encoding/json"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
)

func TestSavedBorderAttachmentClearsVisiblePorts(t *testing.T) {
	source := strings.Replace(presentationSource, "flow <'FLOW'> transfer from a.io.value to b.io.value;", `dependency <'TRACE'> trace from a to b;
  connection wire connect a.io to b.io;`, 1)
	config := presentationFixture()
	view := config.Views[0]
	view.Styles = config.Styles
	view.Boundaries[0].Layout.Locked = false
	model := sysml.Parse(source)
	from, fromOK := retargetBox(view, model, "System::system::a")
	to, toOK := retargetBox(view, model, "System::system::b")
	if !fromOK || !toOK || len(from.Ports) != 1 || len(to.Ports) != 1 {
		t.Fatal("the fixture must render an inherited port on each card")
	}
	start, end := routePoint{from.X + from.Width, from.Y + from.Ports[0].Y}, routePoint{to.X, to.Y + to.Ports[0].Y}
	middle := (start[0] + end[0]) / 2
	points := compactSavedRoute([]routePoint{start, {middle, start[1]}, {middle, end[1]}, end})
	view.Edges = []Edge{
		{Element: "TRACE", From: "A", To: "B", Points: points, Label: routePoint{350, 155}},
		{Element: "System::system::wire", From: "A", To: "B", Points: points, Label: routePoint{350, 200}},
	}
	before, err := json.Marshal(view)
	if err != nil {
		t.Fatal(err)
	}
	scene, err := BuildModelScene(source, view, model)
	if err != nil {
		t.Fatal(err)
	}
	border, port := scene.Edges[0], scene.Edges[1]
	if border.Unrouted || len(border.Points) < 2 || border.SourcePort || border.TargetPort {
		t.Fatalf("border relationship lost its attachment: %+v", border)
	}
	for _, terminal := range []struct {
		end  routePoint
		card SceneNode
	}{
		{border.Points[0], from}, {border.Points[len(border.Points)-1], to},
	} {
		for _, x := range []float64{terminal.card.X, terminal.card.X + terminal.card.Width} {
			port := routePoint{x, terminal.card.Y + terminal.card.Ports[0].Y}
			if math.Hypot(terminal.end[0]-port[0], terminal.end[1]-port[1]) < savedAttachmentGap {
				t.Errorf("border attachment=%v crowds visible port=%v", terminal.end, port)
			}
		}
	}
	if port.Unrouted || len(port.Points) < 2 || !port.SourcePort || !port.TargetPort ||
		port.Points[0] != start || port.Points[len(port.Points)-1] != end {
		t.Fatalf("native port relationship lost its port row: %+v", port)
	}
	if !strings.Contains(border.SVG, `data-kind="dependency" data-from="A" data-to="B"`) ||
		border.ElementID != "System::system::trace" || port.ElementID != "System::system::wire" {
		t.Fatalf("saved relationship identity or direction changed: %+v, %+v", border, port)
	}
	exported, err := Render(source, view)
	if err != nil || string(exported) != scene.SVG {
		t.Fatalf("saved preview and export differ: %v", err)
	}
	after, err := json.Marshal(view)
	if err != nil || string(after) != string(before) {
		t.Fatalf("the display repair changed saved data: %v", err)
	}

	view.Edges[0].RouteMoved = true
	manual, err := BuildModelScene(source, view, model)
	if err != nil {
		t.Fatal(err)
	}
	if edge := manual.Edges[0]; edge.Unrouted || len(manual.Diagnostics) != 1 ||
		!strings.Contains(manual.Diagnostics[0], "overlaps a visible port") || !slices.Equal(edge.AuthoredPoints, points) ||
		!strings.Contains(edge.SVG, `data-route-conflict="true"`) {
		t.Fatalf("manual port collision is not reported: %+v, %v", edge, manual.Diagnostics)
	}

	// Hidden native ports still supply the semantic identity. With no visible
	// glyph the border can use the authored position again.
	view.Compartments = Compartments{"ports": json.RawMessage(`"hide"`)}
	hidden, err := BuildModelScene(source, view, model)
	if err != nil {
		t.Fatal(err)
	}
	border, port = hidden.Edges[0], hidden.Edges[1]
	if border.Unrouted || border.RouteIssue != "" || !slices.Equal(border.Points, points) ||
		!port.SourcePort || !port.TargetPort || !strings.Contains(port.Label, "a.io") ||
		!strings.Contains(port.Label, "b.io") ||
		strings.Contains(hidden.SVG, `data-diagram-port="`) {
		t.Fatalf("hiding the glyph lost the border geometry or port meaning: %+v, %+v", border, port)
	}
}

func TestSavedProtectedConnectorReportsObstruction(t *testing.T) {
	source := strings.Replace(presentationSource, "  flow", "  part <'C'> blocker : Component;\n  flow", 1)
	source = strings.Replace(source, "flow <'FLOW'> transfer from a.io.value to b.io.value;",
		"dependency <'FLOW'> trace from a to b;", 1)
	for _, mode := range []string{"automatic", "manual", "locked", "unrouted"} {
		t.Run(mode, func(t *testing.T) {
			config := presentationFixture()
			view := config.Views[0]
			view.Styles = config.Styles
			view.Compartments = Compartments{"ports": json.RawMessage(`"hide"`)}
			view.Boundaries[0].Layout.Locked = mode == "locked"
			view.Edges[0].RouteMoved = mode == "manual" || mode == "unrouted"
			blocker := Node{Element: "C", Parent: "zone", X: 305, Y: 150, Width: 85, Height: 130}
			if mode == "unrouted" {
				blocker.Parent, blocker.Y, blocker.Height = "", 0, view.Height
				view.Boundaries = nil
				view.Nodes[0].Parent, view.Nodes[1].Parent = "", ""
			}
			view.Nodes = append(view.Nodes, blocker)
			stored := slices.Clone(view.Edges[0].Points)
			scene, err := BuildScene(source, view)
			if err != nil {
				t.Fatal(err)
			}
			edge := scene.Edges[0]
			if edge.Unrouted != (mode == "unrouted") ||
				!edge.Unrouted && !clearSavedRoute(edge.Points, savedObstacles(view, viewParentIndex(view), edge), edge) {
				t.Fatalf("invalid display route: %+v", edge)
			}
			if mode == "automatic" {
				if len(scene.Diagnostics) != 0 || edge.RouteIssue != "" || len(edge.AuthoredPoints) != 0 {
					t.Fatalf("automatic repair reported a protected route conflict: %+v", edge)
				}
			} else if edge.RouteIssue != "no longer clears the cards along its saved route" ||
				!slices.Equal(stored, edge.AuthoredPoints) || len(scene.Diagnostics) != 1 ||
				!strings.Contains(scene.Diagnostics[0], "The saved route is preserved.") ||
				!strings.Contains(edge.SVG, `data-route-conflict="true"`) ||
				!strings.Contains(edge.SVG, "<desc>") {
				t.Fatalf("protected route conflict missing from scene or SVG: %+v, %v", edge, scene.Diagnostics)
			}
			if !slices.Equal(stored, view.Edges[0].Points) {
				t.Fatal("preview edited the authored route")
			}
			svg, err := Render(source, view)
			if err != nil || string(svg) != scene.SVG {
				t.Fatalf("saved preview and export differ: %v", err)
			}
		})
	}
}
