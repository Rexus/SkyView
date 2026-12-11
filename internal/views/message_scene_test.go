package views

import (
	"bytes"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
)

func TestGraphicalMessageSavedSceneAndSVG(t *testing.T) {
	const owner = "Design::scenario"
	const sender, receiver, relationship = owner + "::sender", owner + "::receiver", owner + "::command"
	const source = `package Design {
    item def Signal;
    occurrence scenario {
        part sender { event occurrence sent; }
        part receiver { event occurrence arrived; event occurrence queued; }
        message command of Signal from sender.sent to receiver.arrived;
    }
}`
	model := sysml.Parse(source)
	view := View{ID: "messages", Title: "Messages", Owner: ".", Subject: owner, Presentation: true, Width: 620, Height: 260,
		Nodes: []Node{
			{Element: sender, X: 40, Y: 80, Width: 200, Height: 100},
			{Element: receiver, X: 380, Y: 80, Width: 200, Height: 100},
		},
		Edges: []Edge{{Element: relationship, From: sender, To: receiver, Points: [][2]float64{{240, 130}, {380, 130}},
			Label: [2]float64{310, 120}}},
	}
	scene, err := BuildModelScene(source, view, model)
	if err != nil {
		t.Fatalf("failed to build saved message scene: %v", err)
	}
	if len(scene.Edges) != 1 {
		t.Fatalf("expected one saved message edge, got %d", len(scene.Edges))
	}
	edge := scene.Edges[0]
	if edge.ElementID != relationship || edge.From != sender || edge.To != receiver ||
		edge.Label != "«message» command of Signal" || !strings.Contains(edge.SVG, `data-kind="message"`) {
		t.Fatalf("saved message lost semantics or direction: %+v", edge)
	}
	exported, err := RenderModel(source, view, model)
	if err != nil || !bytes.Equal(exported, []byte(scene.SVG)) {
		t.Fatalf("SVG export differs from the saved scene: %v", err)
	}
	retargeted, after, err := sysml.RetargetRelationship(source, model, sysml.RelationshipRetarget{
		ID: relationship, SourceID: sender + "::sent", TargetID: receiver + "::queued",
	})
	if err != nil {
		t.Fatal(err)
	}
	if updated, err := BuildModelScene(retargeted, view, after); err != nil || len(updated.Edges) != 1 || updated.Edges[0].SVG != edge.SVG {
		t.Fatalf("retarget within the displayed participant changed the saved edge: %v", err)
	}
	view.Edges[0].From, view.Edges[0].To = receiver, sender
	if _, err := BuildModelScene(source, view, model); err == nil || !strings.Contains(err.Error(), "endpoints differ") {
		t.Fatalf("saved view accepted reversed endpoints: %v", err)
	}
}
