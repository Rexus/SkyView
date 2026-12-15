package views

import (
	"fmt"
	"slices"

	"github.com/Rexus/SkyView/internal/sysml"
)

// RetargetPresentedRelationship revises an exposed connector after a native edit.
// An omitted connector retains its last displayed geometry as presentation history.
func RetargetPresentedRelationship(view View, before, after *sysml.Model, id string) (View, bool, error) {
	type contextualChange struct {
		index        int
		old, updated *sysml.Element
		from, to     string
	}
	var contextual []contextualChange
	index := -1
	for i, edge := range view.Edges {
		relation, err := before.Select(edge.Element)
		if err != nil {
			continue
		}
		if relation.DeclarationID == id {
			updated, relationErr := after.Select(edge.Element)
			from, fromErr := view.resolveNode(after, edge.From)
			to, toErr := view.resolveNode(after, edge.To)
			if relationErr != nil || fromErr != nil || toErr != nil || updated.DeclarationID != id || !relationshipMatches(updated, from.ID, to.ID) {
				return view, false, fmt.Errorf("the inherited connector %q would lose its saved endpoints; omit it before changing the declaration", edge.Element)
			}
			contextual = append(contextual, contextualChange{i, relation, updated, from.ID, to.ID})
		}
		if relation.ID == id {
			index = i
		}
	}
	next, changed := view, false
	if index >= 0 {
		var err error
		next, changed, err = retargetDeclaredRelationship(view, index, before, after, id)
		if err != nil {
			return view, false, err
		}
	}
	for _, edge := range contextual {
		if err := validateRetargetedAttachments(view, next, edge.index, before, after, edge.old, edge.updated, edge.from, edge.to); err != nil {
			return view, false, err
		}
	}
	return next, changed, nil
}

func retargetDeclaredRelationship(view View, index int, before, after *sysml.Model, id string) (View, bool, error) {
	oldRelation, newRelation := before.Element(id), after.Element(id)
	if oldRelation == nil || newRelation == nil {
		return view, false, fmt.Errorf("the edited relationship could not be matched to the saved model")
	}
	from, to := relationshipEndpoints(newRelation)
	oldFrom, oldTo := relationshipEndpoints(oldRelation)
	if from == oldFrom && to == oldTo {
		return view, false, validateRetargetedAttachments(view, view, index, before, after, oldRelation, newRelation, from, to)
	}
	if view.Projection == ActionFlowProjection {
		return view, false, fmt.Errorf("recreate this layout or omit the displayed connector before changing its endpoint boxes")
	}
	if err := view.Validate(before); err != nil {
		return view, false, fmt.Errorf("repair the existing layout before changing its connector: %w", err)
	}
	if from == to {
		return view, false, fmt.Errorf("both endpoints would use the same box; omit this connector first")
	}
	old := view.Edges[index]
	source, foundSource := retargetBox(view, after, from)
	target, foundTarget := retargetBox(view, after, to)
	if !foundSource || !foundTarget {
		missing := from
		if foundSource {
			missing = to
		}
		if element := after.Element(missing); element != nil {
			missing = element.QName
		}
		return view, false, fmt.Errorf("add the existing element %q to the view, or omit its connector, then save the view before changing endpoints", missing)
	}

	parents := viewParentIndex(view)
	locked := retargetLockedGroups(view)
	if inLockedInterior(parents, locked, old.From, old.To) || inLockedInterior(parents, locked, source.Key, target.Key) {
		return view, false, fmt.Errorf("unlock the group before changing its connector")
	}

	sceneEdge := SceneEdge{Key: old.Element, ElementID: id, From: source.Key, To: target.Key}
	obstacles := savedObstacles(view, parents, sceneEdge)
	sourceID, targetID := relationshipAttachments(newRelation)
	sourcePort, sourceVisible := retargetPort(source, sourceID)
	targetPort, targetVisible := retargetPort(target, targetID)
	changeSource, changeTarget := oldFrom != from, oldTo != to
	points := slices.Clone(old.Points)
	preserve := (!changeSource || reattachTerminal(points, source, sourcePort, sourceVisible)) &&
		(!changeTarget || reattachTerminalReversed(points, target, targetPort, targetVisible))
	points = slices.Compact(points)
	if !preserve || !retargetRouteClear(view, sceneEdge, points, source, target, sourceVisible, targetVisible, obstacles) {
		if old.RouteMoved {
			return view, false, fmt.Errorf("reset the manual connector route or omit the connector before changing its endpoint boxes")
		}
		start, end := old.Points[0], old.Points[len(old.Points)-1]
		if changeSource {
			start = retargetAnchor(source, target, sourcePort, sourceVisible)
		}
		if changeTarget {
			end = retargetAnchor(target, source, targetPort, targetVisible)
		}
		var occupied []routeLeg
		for i, edge := range view.Edges {
			if i != index {
				occupied = reserveSavedTrack(edge.Points, occupied, false, false)
			}
		}
		sceneEdge.Points = []routePoint{start, end}
		points = repairSavedRoute(view, sceneEdge, obstacles, source, target, sourceVisible, targetVisible, occupied, false)
		if !retargetRouteClear(view, sceneEdge, points, source, target, sourceVisible, targetVisible, obstacles) {
			return view, false, fmt.Errorf("move the boxes to leave room for the connector or omit it before changing endpoints")
		}
	}

	edited := view
	edited.Edges = slices.Clone(view.Edges)
	next := &edited.Edges[index]
	next.From, next.To, next.Points = source.Key, target.Key, points
	previousCenter, center := connectorMidpoint(old.Points), connectorMidpoint(points)
	next.Label = routePoint{old.Label[0] + center[0] - previousCenter[0], old.Label[1] + center[1] - previousCenter[1]}
	if !within(next.Label, view) {
		if old.LabelMoved {
			return view, false, fmt.Errorf("reset the connector label or enlarge the view to keep its offset")
		}
		next.Label = center
	}
	if err := validateRetargetedDrawing(view, edited, index, before, after); err != nil {
		return view, false, err
	}
	return edited, true, nil
}

func validateRetargetedAttachments(previous, view View, index int, before, after *sysml.Model, old, updated *sysml.Element, from, to string) error {
	if err := view.Validate(after); err != nil {
		return fmt.Errorf("the updated relationship does not fit the existing saved layout: %w", err)
	}
	source, target := relationshipAttachments(old)
	newSource, newTarget := relationshipAttachments(updated)
	if !retargetChangesPort(view, before, after, from, source, newSource) &&
		!retargetChangesPort(view, before, after, to, target, newTarget) {
		return nil
	}
	edge := view.Edges[index]
	if inLockedInterior(viewParentIndex(view), retargetLockedGroups(view), edge.From, edge.To) {
		return fmt.Errorf("unlock the group before changing its connector attachment")
	}
	return validateRetargetedDrawing(previous, view, index, before, after)
}

func retargetChangesPort(view View, before, after *sysml.Model, nodeID, old, updated string) bool {
	if old == updated {
		return false
	}
	from, _ := retargetBox(view, before, nodeID)
	to, _ := retargetBox(view, after, nodeID)
	_, oldVisible := retargetPort(from, old)
	_, newVisible := retargetPort(to, updated)
	return oldVisible || newVisible
}

func retargetLockedGroups(view View) map[string]bool {
	locked := make(map[string]bool)
	for _, node := range view.Nodes {
		locked[node.Element] = node.Layout != nil && (node.Layout.Locked || node.Layout.PositionLocked)
	}
	for _, boundary := range view.Boundaries {
		locked[boundary.ID] = boundary.Layout != nil && (boundary.Layout.Locked || boundary.Layout.PositionLocked)
	}
	return locked
}

func validateRetargetedDrawing(previous, edited View, index int, before, after *sysml.Model) error {
	_, rendered, err := drawPresentation("", edited, after, nil)
	if err != nil {
		return fmt.Errorf("the updated connector could not be rendered: %w", err)
	}
	changed := rendered[index]
	if changed.Unrouted || edited.Edges[index].RouteMoved && len(changed.EditPoints) > 0 {
		return fmt.Errorf("the updated route cannot be drawn without changing its layout; reset the route or omit the connector")
	}
	if len(edited.Edges) == 1 {
		return nil
	}
	_, original, err := drawPresentation("", previous, before, nil)
	if err != nil {
		return fmt.Errorf("repair the existing layout before changing its connector: %w", err)
	}
	parents, locked := viewParentIndex(previous), retargetLockedGroups(previous)
	for i, edge := range previous.Edges {
		if i == index || original[i].Unrouted {
			continue
		}
		if rendered[i].Unrouted {
			return fmt.Errorf("the new endpoint would leave connector %q without a clear route", edge.Element)
		}
		if !slices.Equal(original[i].Points, rendered[i].Points) &&
			(edge.RouteMoved || inLockedInterior(parents, locked, edge.From, edge.To)) {
			return fmt.Errorf("the new endpoint would move protected connector %q; unlock or reset its route first", edge.Element)
		}
	}
	return nil
}

func retargetBox(view View, model *sysml.Model, id string) (SceneNode, bool) {
	for _, node := range view.Nodes {
		element, err := view.resolveNode(model, node.Element)
		if err != nil || element.ID != id {
			continue
		}
		box := savedNativeNode(model, element, view, node)
		box.Key, box.X, box.Y = node.Element, node.X, node.Y
		return box, true
	}
	return SceneNode{}, false
}

func retargetPort(box SceneNode, id string) (float64, bool) {
	index := slices.IndexFunc(box.Ports, func(port ScenePort) bool { return port.ID == id })
	if index < 0 {
		return 0, false
	}
	return box.Y + box.Ports[index].Y, true
}

func retargetAnchor(box, peer SceneNode, port float64, fixed bool) routePoint {
	x, y := box.X, box.Y+box.Height/2
	if peer.X+peer.Width/2 > x+box.Width/2 {
		x += box.Width
	}
	if fixed {
		y = port
	}
	return routePoint{x, y}
}

func reattachTerminal(points []routePoint, box SceneNode, port float64, fixed bool) bool {
	old, bend := points[0], points[1]
	axis := 0
	start, length := box.X, box.Width
	followStart, followLength := box.Y, box.Height
	if old[0] == bend[0] && old[1] != bend[1] {
		axis = 1
		start, length, followStart, followLength = box.Y, box.Height, box.X, box.Width
	} else if old[1] != bend[1] || old == bend {
		return false
	}
	if fixed && axis == 1 {
		return false
	}
	cross := 1 - axis
	point := old
	point[axis] = start
	if bend[axis] > old[axis] {
		point[axis] += length
	}
	if point[cross] <= followStart || point[cross] >= followStart+followLength {
		point[cross] = followStart + followLength/2
	}
	if fixed {
		point[cross] = port
	}
	if point[cross] != bend[cross] {
		if len(points) < 3 || points[2][axis] != bend[axis] {
			return false
		}
		points[1][cross] = point[cross]
	}
	points[0] = point
	return true
}

func reattachTerminalReversed(points []routePoint, box SceneNode, port float64, fixed bool) bool {
	slices.Reverse(points)
	ok := reattachTerminal(points, box, port, fixed)
	slices.Reverse(points)
	return ok
}

func retargetRouteClear(view View, edge SceneEdge, points []routePoint, source, target SceneNode, sourcePort, targetPort bool, obstacles []routeObstacle) bool {
	limit := 20
	if view.Presentation {
		limit = 40
	}
	if len(points) < 2 || len(points) > limit ||
		!savedAttachmentClearsPorts(points[0], source, sourcePort) ||
		!savedAttachmentClearsPorts(points[len(points)-1], target, targetPort) ||
		!savedDeparture(points[0], points[1], source.X, source.Y, source.X+source.Width, source.Y+source.Height) ||
		!savedDeparture(points[len(points)-1], points[len(points)-2], target.X, target.Y, target.X+target.Width, target.Y+target.Height) {
		return false
	}
	for i, point := range points {
		if !within(point, view) || i > 0 && point[0] != points[i-1][0] && point[1] != points[i-1][1] {
			return false
		}
	}
	return clearSavedRoute(points, obstacles, edge)
}
