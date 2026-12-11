package views

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
)

const retargetModel = `package Plant {
    part rig {
        part sender;
        part receiver;
        part spare;
        dependency transfer from sender to receiver;
    }
}`

func TestRetargetPresentedRelationshipPreservesManualPathAndLabel(t *testing.T) {
	const from, to, target = "Plant::rig::sender", "Plant::rig::receiver", "Plant::rig::spare"
	const id = "Plant::rig::transfer"
	view := View{ID: "transfer", Title: "Transfer", Subject: "Plant::rig", Owner: ".", Presentation: true, Width: 900, Height: 580,
		Nodes: []Node{
			{Element: from, X: 40, Y: 120, Width: 200, Height: 100},
			{Element: to, X: 560, Y: 100, Width: 200, Height: 120},
			{Element: target, X: 480, Y: 320, Width: 200, Height: 120},
		},
		Edges: []Edge{{Element: id, From: from, To: to, Points: []routePoint{{240, 150}, {340, 150}, {340, 180}, {560, 180}},
			Label: routePoint{405, 159}, LabelMoved: true, RouteMoved: true, Caption: "Transfer run"}},
	}
	old := view.Edges[0]
	before := sysml.Parse(retargetModel)
	after := sysml.Parse(strings.Replace(retargetModel, "to receiver;", "to spare;", 1))
	next, changed, err := RetargetPresentedRelationship(view, before, after, id)
	if err != nil || !changed {
		t.Fatalf("manual route retarget: %v", err)
	}
	edge := next.Edges[0]
	if edge.Element != old.Element || edge.From != from || edge.To != target || edge.Caption != old.Caption ||
		!edge.RouteMoved || !edge.LabelMoved || !reflect.DeepEqual(view.Nodes, next.Nodes) ||
		!reflect.DeepEqual(view.Edges[0], old) || !reflect.DeepEqual(edge.Points[:2], old.Points[:2]) ||
		!onBoundary(edge.Points[len(edge.Points)-1], view.Nodes[2]) {
		t.Fatalf("retarget lost route settings, endpoints or stable vertices: %+v", edge)
	}
	relative := func(edge Edge) routePoint {
		mid := connectorMidpoint(edge.Points)
		return routePoint{edge.Label[0] - mid[0], edge.Label[1] - mid[1]}
	}
	if relative(old) != relative(edge) {
		t.Fatalf("label offset changed: %v → %v", relative(old), relative(edge))
	}
}

func TestRetargetPresentedRelationshipRoutesAroundOldBoxAndProtectsLayout(t *testing.T) {
	const from, to, target = "Plant::rig::sender", "Plant::rig::receiver", "Plant::rig::spare"
	const id = "Plant::rig::transfer"
	view := View{ID: "transfer", Title: "Transfer", Subject: "Plant::rig", Owner: ".", Presentation: true, Width: 940, Height: 500,
		Nodes: []Node{
			{Element: from, X: 60, Y: 160, Width: 200, Height: 120},
			{Element: to, X: 360, Y: 160, Width: 200, Height: 120},
			{Element: target, X: 650, Y: 160, Width: 200, Height: 120},
		},
		Edges: []Edge{{Element: id, From: from, To: to, Points: []routePoint{{260, 220}, {360, 220}}, Label: routePoint{310, 208}}},
	}
	before := sysml.Parse(retargetModel)
	after := sysml.Parse(strings.Replace(retargetModel, "to receiver;", "to spare;", 1))
	next, changed, err := RetargetPresentedRelationship(view, before, after, id)
	if err != nil || !changed {
		t.Fatalf("automatic route retarget: %v", err)
	}
	if len(next.Edges[0].Points) <= 2 || next.Edges[0].To != target {
		t.Fatalf("the old receiver blocks a direct route: %+v", next.Edges[0])
	}
	legacy := view
	legacy.Presentation = false
	if _, changed, err := RetargetPresentedRelationship(legacy, before, after, id); err != nil || !changed {
		t.Fatalf("compatible legacy rectangular layout could not be updated: %v", err)
	}
	view.Edges[0].RouteMoved = true
	if _, changed, err := RetargetPresentedRelationship(view, before, after, id); changed || err == nil ||
		!strings.Contains(err.Error(), "manual connector route") {
		t.Fatalf("expected a refusal to discard the manual route: %v", err)
	}
	missing := view
	missing.Nodes = view.Nodes[:2]
	if _, changed, err := RetargetPresentedRelationship(missing, before, after, id); changed || err == nil ||
		!strings.Contains(err.Error(), "add the existing element \"Plant::rig::spare\"") {
		t.Fatalf("expected an actionable missing-box refusal: %v", err)
	}
	omitted := view
	omitted.OmittedEdges, omitted.Edges = omitted.Edges, nil
	if next, changed, err := RetargetPresentedRelationship(omitted, before, after, id); err != nil || changed ||
		!reflect.DeepEqual(next, omitted) {
		t.Fatalf("omitted connector did not stay omitted: %v", err)
	}
}

func TestSameBoxRetargetProtectsVisibleLockedPortAttachment(t *testing.T) {
	const from, to = "Plant::rig::sender", "Plant::rig::receiver"
	const id = "Plant::rig::link"
	const source = `package Plant {
    part rig {
        part sender { port signal; port alternate; }
        part receiver { port signal; }
        connection link connect sender.signal to receiver.signal;
    }
}`
	view := View{ID: "transfer", Title: "Transfer", Subject: "Plant::rig", Owner: ".", Presentation: true, Width: 900, Height: 580,
		Boundaries: []Boundary{{ID: "group", Label: "Transfer boundary", X: 15, Y: 15, Width: 850, Height: 530,
			Layout: &Arrangement{Locked: true}}},
		Nodes: []Node{
			{Element: from, Parent: "group", X: 40, Y: 120, Width: 220, Height: 180},
			{Element: to, Parent: "group", X: 550, Y: 120, Width: 220, Height: 180},
		},
		Edges: []Edge{{Element: id, From: from, To: to, Points: []routePoint{{260, 200}, {550, 200}}, Label: routePoint{400, 180}}},
	}
	before := sysml.Parse(source)
	after := sysml.Parse(strings.Replace(source, "connect sender.signal", "connect sender.alternate", 1))
	if err := view.Validate(before); err != nil {
		t.Fatal(err)
	}
	if _, changed, err := RetargetPresentedRelationship(view, before, after, id); changed || err == nil ||
		!strings.Contains(err.Error(), "unlock the group") {
		t.Fatalf("a visible attachment in a locked group was allowed to move: %v", err)
	}
	view.Boundaries[0].Layout = nil
	if next, changed, err := RetargetPresentedRelationship(view, before, after, id); err != nil || changed ||
		!reflect.DeepEqual(next, view) {
		t.Fatalf("same-box retarget changed the stored connector route: %v", err)
	}
}

func TestRetargetDrawingProtectsLockedNeighborAtSharedPort(t *testing.T) {
	const from, inside = "Plant::rig::hub", "Plant::rig::inside"
	const remote, oldTarget = "Plant::rig::remote", "Plant::rig::previous"
	const lockedID, changedID = "Plant::rig::lockedLink", "Plant::rig::outsideLink"
	const source = `package Plant {
    part rig {
        part hub { port signal; }
        part inside { port signal; }
        part remote { port signal; }
        part previous { port signal; }
        connection lockedLink connect hub.signal to inside.signal;
        connection outsideLink connect remote.signal to previous.signal;
    }
}`
	before := sysml.Parse(source)
	after := sysml.Parse(strings.Replace(source, "to previous.signal;", "to hub.signal;", 1))
	view := View{ID: "ports", Title: "Protected ports", Subject: "Plant::rig", Owner: ".", Presentation: true, Width: 1250, Height: 580,
		Boundaries: []Boundary{{ID: "group", Label: "Locked wiring", X: 15, Y: 40, Width: 620, Height: 290,
			Layout: &Arrangement{Locked: true}}},
		Nodes: []Node{
			{Element: from, Parent: "group", X: 60, Y: 80, Width: 200, Height: 180},
			{Element: inside, Parent: "group", X: 380, Y: 105, Width: 200, Height: 170},
			{Element: remote, X: 680, Y: 370, Width: 200, Height: 160},
			{Element: oldTarget, X: 970, Y: 370, Width: 200, Height: 160},
		},
	}
	portY := func(id string) float64 {
		t.Helper()
		box, found := retargetBox(view, before, id)
		y, visible := retargetPort(box, id+"::signal")
		if !found || !visible {
			t.Fatalf("fixture did not expose port %s", id)
		}
		return y
	}
	yHub, yInside, yRemote, yPrevious := portY(from), portY(inside), portY(remote), portY(oldTarget)
	view.Edges = []Edge{
		{Element: lockedID, From: from, To: inside,
			Points: []routePoint{{260, yHub}, {320, yHub}, {320, yInside}, {380, yInside}}, Label: routePoint{320, yHub - 6}},
		{Element: changedID, From: remote, To: oldTarget,
			Points: []routePoint{{880, yRemote}, {970, yPrevious}}, Label: routePoint{925, yRemote - 6}},
	}
	edited := view
	edited.Edges = append([]Edge(nil), view.Edges...)
	edited.Edges[1].To = from
	edited.Edges[1].Points = []routePoint{{680, yRemote}, {305, yRemote}, {305, yHub}, {260, yHub}}
	edited.Edges[1].Label = routePoint{450, yRemote - 6}
	_, rendered, err := drawPresentation("", edited, after, nil)
	if err != nil || len(rendered) != 2 || rendered[1].Unrouted || len(rendered[0].EditPoints) == 0 {
		t.Fatalf("fixture did not change the locked neighbor at a shared port: %v", err)
	}
	if err = validateRetargetedDrawing(view, edited, 1, before, after); err == nil ||
		!strings.Contains(err.Error(), "would move protected connector") {
		t.Fatalf("retarget was allowed to move the locked neighbor: %v", err)
	}
}
