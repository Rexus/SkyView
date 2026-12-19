package views

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
)

func TestSavedConnectionAttachesToVisibleNestedOccurrences(t *testing.T) {
	const source = `package Wiring {
    port def Link;
    part def Terminal { port socket : Link; }
    part rig {
        part cabinetA {
            part bankA { part jack : Terminal; }
            part spare : Terminal;
        }
        part cabinetB {
            part bankB { part jack : Terminal; }
        }
        connection jumper connect cabinetA.bankA.jack.socket to cabinetB.bankB.jack.socket;
    }
}`
	const (
		left       = "Wiring::rig::cabinetA"
		right      = "Wiring::rig::cabinetB"
		leftBank   = left + "::bankA"
		rightBank  = right + "::bankB"
		leftJack   = leftBank + "::jack"
		rightJack  = rightBank + "::jack"
		spare      = left + "::spare"
		relationID = "Wiring::rig::jumper"
		portID     = "Wiring::Terminal::socket"
	)
	model := sysml.Parse(source)
	view := View{ID: "nested", Title: "Nested wiring", Owner: ".", Subject: "Wiring::rig", Presentation: true, Width: 980, Height: 460,
		Nodes: []Node{
			{Element: left, X: 40, Y: 45, Width: 320, Height: 350},
			{Element: leftBank, Parent: left, X: 62, Y: 110, Width: 266, Height: 160},
			{Element: leftJack, Parent: leftBank, X: 82, Y: 158, Width: 220, Height: 107},
			{Element: spare, Parent: left, X: 58, Y: 283, Width: 205, Height: 105},
			{Element: right, X: 600, Y: 45, Width: 320, Height: 350},
			{Element: rightBank, Parent: right, X: 655, Y: 110, Width: 243, Height: 160},
			{Element: rightJack, Parent: rightBank, X: 680, Y: 158, Width: 175, Height: 107},
		},
		Edges: []Edge{{Element: relationID, From: left, To: right, Points: [][2]float64{{360, 237}, {600, 237}}, Label: [2]float64{480, 217}}},
	}
	checkScene := func(t *testing.T, view View) *Scene {
		t.Helper()
		before, err := json.Marshal(view)
		if err != nil {
			t.Fatal(err)
		}
		scene, err := BuildModelScene(source, view, model)
		if err != nil {
			t.Fatal(err)
		}
		export, err := RenderModel(source, view, model)
		if err != nil || !bytes.Equal(export, []byte(scene.SVG)) {
			t.Fatalf("saved connector scene and SVG export differ: %v", err)
		}
		after, err := json.Marshal(view)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatalf("rendering changed the authored container attachment: %v", err)
		}
		if len(scene.Edges) != 1 {
			t.Fatalf("expected one native connector, got %+v", scene.Edges)
		}
		edge := scene.Edges[0]
		if edge.ElementID != relationID || !edge.SourcePort || !edge.TargetPort || edge.Unrouted || len(edge.Points) < 2 {
			t.Fatalf("saved connector lost its native port endpoints: %+v", edge)
		}
		return scene
	}
	assertPort := func(t *testing.T, scene *Scene, key string, point [2]float64, rightSide bool) {
		t.Helper()
		n := slices.IndexFunc(scene.Nodes, func(node SceneNode) bool { return node.Key == key })
		if n < 0 {
			t.Fatalf("visible endpoint card %q not found", key)
		}
		node := scene.Nodes[n]
		x := node.X
		if rightSide {
			x += node.Width
		}
		if !slices.ContainsFunc(node.Ports, func(port ScenePort) bool {
			return port.ID == portID && point == [2]float64{x, node.Y + port.Y}
		}) {
			t.Fatalf("connector point %v misses the socket row on %q: %+v", point, key, node.Ports)
		}
	}
	t.Run("ports on the deepest exact occurrences", func(t *testing.T) {
		scene := checkScene(t, view)
		edge := scene.Edges[0]
		if edge.From != leftJack || edge.To != rightJack || edge.Label != "jumper" {
			t.Fatalf("expected only the two exact jack occurrences, got %+v", edge)
		}
		if !strings.Contains(edge.SVG, `data-kind="connection" data-from="`+leftJack+`" data-to="`+rightJack+`"`) {
			t.Fatalf("export did not describe the effective nested attachments: %s", edge.SVG)
		}
		assertPort(t, scene, leftJack, edge.Points[0], true)
		assertPort(t, scene, rightJack, edge.Points[len(edge.Points)-1], false)
	})
	t.Run("nearest visible ancestor after omitting a port card", func(t *testing.T) {
		view := view
		view.Nodes = slices.DeleteFunc(slices.Clone(view.Nodes), func(node Node) bool { return node.Element == leftJack })
		scene := checkScene(t, view)
		edge := scene.Edges[0]
		if edge.From != leftBank || edge.To != rightJack || !strings.Contains(edge.Label, "cabinetA.bankA.jack.socket") {
			t.Fatalf("omitted occurrence should fall back to its visible bank and keep the port name: %+v", edge)
		}
		if !onPresentationBoundary(edge.Points[0], view.Nodes[1]) {
			t.Fatalf("connector point %v misses the visible bank boundary", edge.Points[0])
		}
		assertPort(t, scene, rightJack, edge.Points[len(edge.Points)-1], false)
	})
}
