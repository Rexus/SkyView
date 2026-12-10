package views

import (
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
)

func TestInterfaceSVGUsesItsNativeKindAndPortEnds(t *testing.T) {
	const source = `package Design {
    port def Signal;
    part sender { port api : Signal; }
    part receiver { port api : ~Signal; }
    interface wire connect sender.api to receiver.api;
}`
	const sender, receiver, wire = "Design::sender", "Design::receiver", "Design::wire"
	view := View{ID: "interface", Title: "Interface", Owner: ".", Subject: "Design", Presentation: true, Width: 620, Height: 270,
		Nodes: []Node{{Element: sender, X: 40, Y: 80, Width: 200, Height: 140}, {Element: receiver, X: 380, Y: 80, Width: 200, Height: 140}},
		Edges: []Edge{{Element: wire, From: sender, To: receiver, Points: [][2]float64{{240, 150}, {380, 150}}, Label: [2]float64{310, 120}}}}
	scene, err := BuildScene(source, view)
	if err != nil {
		t.Fatal(err)
	}
	edge := scene.Edges[0]
	if edge.ElementID != wire || !edge.SourcePort || !edge.TargetPort || !strings.Contains(edge.Label, "«interface» wire") ||
		!strings.Contains(edge.SVG, `data-kind="interface"`) {
		t.Fatalf("missing native interface projection: %+v", edge)
	}
}

func TestAuthoredNamedSuccessionUsesActionFlowProjection(t *testing.T) {
	const source = `package Design {
		metadata def Reviewed;
		action def Plan {
			action prepare;
			action review;
			comment /* Flow diagram note. */
			comment planNote about review /* Reviewed flow. */
			metadata mark : Reviewed about review;
		}
	}`
	const owner = "Design::Plan"
	edited, model, id, err := sysml.AddRelationship(source, sysml.Parse(source), sysml.RelationshipDeclaration{
		Kind: "succession", Parent: owner, SourceID: owner + "::prepare", TargetID: owner + "::review",
	})
	if err != nil {
		t.Fatal(err)
	}
	view, err := NewActionFlow(model, owner)
	if err != nil || len(view.Edges) != 1 || view.Edges[0].Element != id {
		t.Fatalf("the authored relationship did not drive Action flow: %+v %v", view, err)
	}
	scene, err := BuildModelScene(edited, view, model)
	if err != nil || !strings.Contains(scene.SVG, `data-kind="succession"`) {
		t.Fatalf("the published action flow did not render the native succession: %v", err)
	}
}
