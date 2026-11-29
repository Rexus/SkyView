package views

import (
	"math"
	"slices"
)

type sharedPort struct {
	node, port string
	anchor     [2]float64
}

type portBranch struct {
	edge   int
	peer   [2]float64
	target bool
}

// A simple facing route can be redrawn using the actual port rows. Routes
// containing detours retain their stored geometry.
func collectPortBranches(groups map[sharedPort][]portBranch, index int, edge Edge, points [][2]float64, sourceID, targetID string, glyphs map[string]SceneNode) {
	a, b := points[0], points[len(points)-1]
	if math.Abs(b[0]-a[0]) < 32 {
		return
	}
	from, to := glyphs[edge.From], glyphs[edge.To]
	if a[0] < b[0] && (a[0] != from.X+from.Width || b[0] != to.X) ||
		a[0] > b[0] && (a[0] != from.X || b[0] != to.X+to.Width) {
		return
	}
	vertical := 0
	for i, end := range edge.Points[1:] {
		start := edge.Points[i]
		if (end[0]-start[0])*(b[0]-a[0]) < 0 {
			return
		}
		if end[1] != start[1] {
			vertical++
		}
	}
	if vertical > 1 {
		return
	}
	source, target := sharedPort{edge.From, sourceID, a}, sharedPort{edge.To, targetID, b}
	groups[source] = append(groups[source], portBranch{edge: index, peer: b})
	groups[target] = append(groups[target], portBranch{edge: index, peer: a, target: true})
}

func fanSavedPorts(edges []SceneEdge, view View, parents map[string]string, groups map[sharedPort][]portBranch) {
	membership := make([]int, len(edges))
	for _, branches := range groups {
		if len(branches) < 2 {
			continue
		}
		for _, branch := range branches {
			membership[branch.edge]++
		}
	}
	for port, branches := range groups {
		if len(branches) < 2 {
			continue
		}
		x, y := port.anchor[0], port.anchor[1]
		reach := 28.0
		for _, branch := range branches {
			reach = min(reach, math.Abs(branch.peer[0]-x)/2-8)
		}
		for _, branch := range branches {
			edge := &edges[branch.edge]
			// A route with shared ports at both ends may have independent
			// approach lanes. Keep both intact.
			if membership[branch.edge] != 1 || math.Abs(branch.peer[1]-y) > 48 ||
				!portCorridorClear(view.Nodes, parents, edge.From, edge.To, port.anchor, branch.peer) {
				continue
			}
			direction := math.Copysign(1, branch.peer[0]-x)
			points := [][2]float64{port.anchor, branch.peer}
			editPoints := slices.Clone(points)
			if branch.peer[1] != y {
				junction := [2]float64{x + direction*8, y}
				tip := [2]float64{junction[0] + direction*reach, branch.peer[1]}
				points = [][2]float64{port.anchor, junction, tip, branch.peer}
				editPoints = [][2]float64{port.anchor, {tip[0], y}, tip, branch.peer}
			}
			if branch.target {
				slices.Reverse(points)
				slices.Reverse(editPoints)
			}
			if !slices.Equal(points, edge.Points) {
				edge.EditPoints, edge.Points = editPoints, points
			}
		}
	}
}

func viewParentIndex(view View) map[string]string {
	parents := make(map[string]string, len(view.Nodes)+len(view.Boundaries))
	for _, node := range view.Nodes {
		parents[node.Element] = node.Parent
	}
	for _, boundary := range view.Boundaries {
		parents[boundary.ID] = boundary.Parent
	}
	return parents
}

func portCorridorClear(nodes []Node, parents map[string]string, from, to string, a, b [2]float64) bool {
	ignored := map[string]bool{}
	for _, endpoint := range []string{from, to} {
		for key := endpoint; key != "" && !ignored[key]; key = parents[key] {
			ignored[key] = true
		}
	}
	left, right := min(a[0], b[0]), max(a[0], b[0])
	top, bottom := min(a[1], b[1]), max(a[1], b[1])
	for _, node := range nodes {
		if !ignored[node.Element] && node.X-7 < right && node.X+node.Width+7 > left &&
			node.Y-7 < bottom && node.Y+node.Height+7 > top {
			return false
		}
	}
	return true
}
