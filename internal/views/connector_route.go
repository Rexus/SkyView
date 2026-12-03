package views

import (
	"cmp"
	"container/heap"
	"math"
	"slices"
)

const savedConnectorClearance = 7
const savedConnectorStub = 12
const savedConnectorBendCost = 26
const savedConnectorLaneGap = 14

type routePoint = [2]float64
type routeLeg [2]routePoint

type routeCrowding struct{ overlap, near float64 }

func (score routeCrowding) compare(other routeCrowding) int {
	if order := cmp.Compare(score.overlap, other.overlap); order != 0 {
		return order
	}
	return cmp.Compare(score.near, other.near)
}

type routeObstacle struct {
	node                     Node
	left, top, right, bottom float64
}

func (box routeObstacle) intersects(a, b routePoint, inset float64) bool {
	low, high := 0.0, 1.0
	for axis, limits := range [2][2]float64{{box.left - inset, box.right + inset}, {box.top - inset, box.bottom + inset}} {
		delta := b[axis] - a[axis]
		if delta == 0 {
			if a[axis] <= limits[0] || a[axis] >= limits[1] {
				return false
			}
			continue
		}
		x, y := (limits[0]-a[axis])/delta, (limits[1]-a[axis])/delta
		low, high = max(low, min(x, y)), min(high, max(x, y))
	}
	return low < high
}

func savedObstacles(view View, parents map[string]string, edge SceneEdge) []routeObstacle {
	ancestors := map[string]bool{}
	for _, end := range []string{edge.From, edge.To} {
		for key := parents[end]; key != "" && !ancestors[key]; key = parents[key] {
			ancestors[key] = true
		}
	}
	obstacles := make([]routeObstacle, 0, len(view.Nodes))
	for _, n := range view.Nodes {
		if !ancestors[n.Element] {
			obstacles = append(obstacles, routeObstacle{n, n.X, n.Y, n.X + n.Width, n.Y + n.Height})
		}
	}
	return obstacles
}

func savedDeparture(p, q routePoint, left, top, right, bottom float64) bool {
	x, y := p[0], p[1]
	if y == q[1] && y >= top && y <= bottom {
		if x == left && q[0] < x || x == right && q[0] > x {
			return true
		}
	}
	return x == q[0] && x >= left && x <= right &&
		(y == top && q[1] < y || y == bottom && q[1] > y)
}

func clearSavedRoute(points []routePoint, obstacles []routeObstacle, edge SceneEdge) bool {
	if len(points) < 2 {
		return false
	}
	for i, b := range points[1:] {
		a := points[i]
		for _, box := range obstacles {
			inset := float64(savedConnectorClearance)
			if i == 0 && box.node.Element == edge.From && savedDeparture(a, b, box.left, box.top, box.right, box.bottom) ||
				i == len(points)-2 && box.node.Element == edge.To && savedDeparture(b, a, box.left, box.top, box.right, box.bottom) {
				inset = 0
			}
			if box.intersects(a, b, inset) {
				return false
			}
		}
	}
	return true
}

func compactSavedRoute(points []routePoint) []routePoint {
	out := make([]routePoint, 0, len(points))
	for _, p := range points {
		for len(out) >= 2 {
			a, b := out[len(out)-2], out[len(out)-1]
			if !(a[0] == b[0] && b[0] == p[0] || a[1] == b[1] && b[1] == p[1]) {
				break
			}
			out = out[:len(out)-1]
		}
		if len(out) == 0 || out[len(out)-1] != p {
			out = append(out, p)
		}
	}
	return out
}

func savedTrackCost(a, b routePoint, occupied []routeLeg) float64 {
	cost := routeDistance(a, b)
	axis := 0
	if a[0] == b[0] {
		axis = 1
	}
	across := 1 - axis
	inside := func(v, from, to float64) bool { return v > min(from, to) && v < max(from, to) }
	for _, leg := range occupied {
		c, d := leg[0], leg[1]
		switch {
		case a[across] == b[across] && c[across] == d[across]:
			penalty := savedParallelCrowding(a, b, c, d, axis)
			cost += penalty * 8
			if penalty > 0 && a[across] == c[across] {
				cost += 180
			}
		case c[axis] == d[axis] && inside(c[axis], a[axis], b[axis]) && inside(a[across], c[across], d[across]):
			cost += 105
		}
	}
	return cost
}

func savedRouteCost(points []routePoint, occupied []routeLeg) float64 {
	points = compactSavedRoute(points)
	var cost float64
	for i, b := range points[1:] {
		cost += savedTrackCost(points[i], b, occupied)
		if i > 0 {
			cost += savedConnectorBendCost
		}
	}
	return cost
}

func savedParallelCrowding(a, b, c, d routePoint, axis int) float64 {
	separation := math.Abs(a[1-axis] - c[1-axis])
	if separation >= savedConnectorLaneGap {
		return 0
	}
	overlap := max(0, min(max(a[axis], b[axis]), max(c[axis], d[axis]))-max(min(a[axis], b[axis]), min(c[axis], d[axis])))
	return overlap * (1 - separation/savedConnectorLaneGap)
}

func savedRouteCrowding(points []routePoint, occupied []routeLeg, sourcePort, targetPort bool) routeCrowding {
	var score routeCrowding
	if len(occupied) == 0 {
		return score
	}
	for _, leg := range reserveSavedTrack(points, nil, sourcePort, targetPort) {
		a, b := leg[0], leg[1]
		axis := 0
		if a[0] == b[0] {
			axis = 1
		}
		across := 1 - axis
		for _, other := range occupied {
			c, d := other[0], other[1]
			if c[across] != d[across] {
				continue
			}
			penalty := savedParallelCrowding(a, b, c, d, axis)
			if a[across] == c[across] {
				score.overlap += penalty
			} else {
				score.near += penalty
			}
		}
	}
	return score
}

func reserveSavedTrack(points []routePoint, occupied []routeLeg, sourcePort, targetPort bool) []routeLeg {
	if len(points) < 2 {
		return occupied
	}
	for i, b := range points[1:] {
		a := points[i]
		if a[1] == b[1] {
			// A short native port junction may be shared by its branches.
			if i == 0 && sourcePort {
				a[0] += math.Copysign(min(8, math.Abs(b[0]-a[0])), b[0]-a[0])
			}
			if i == len(points)-2 && targetPort {
				b[0] += math.Copysign(min(8, math.Abs(a[0]-b[0])), a[0]-b[0])
			}
		}
		if a != b && (a[0] == b[0] || a[1] == b[1]) {
			occupied = append(occupied, routeLeg{a, b})
		}
	}
	return occupied
}

type savedAttachment struct{ point, stub routePoint }

func savedAttachments(point routePoint, node SceneNode, fixed bool) []savedAttachment {
	left, right, top, bottom := node.X, node.X+node.Width, node.Y, node.Y+node.Height
	cx, cy := (left+right)/2, (top+bottom)/2
	makeAttachment := func(p routePoint, side int) savedAttachment {
		q := p
		q[side/2] += []float64{-savedConnectorStub, savedConnectorStub}[side%2]
		return savedAttachment{p, q}
	}
	var choices []savedAttachment
	switch {
	case point[0] == left:
		choices = append(choices, makeAttachment(point, 0))
	case point[0] == right:
		choices = append(choices, makeAttachment(point, 1))
	case point[1] == top:
		choices = append(choices, makeAttachment(point, 2))
	case point[1] == bottom:
		choices = append(choices, makeAttachment(point, 3))
	}
	outer := []savedAttachment{makeAttachment(routePoint{left, cy}, 0), makeAttachment(routePoint{right, cy}, 1),
		makeAttachment(routePoint{cx, top}, 2), makeAttachment(routePoint{cx, bottom}, 3)}
	if fixed {
		outer = []savedAttachment{makeAttachment(routePoint{left, point[1]}, 0), makeAttachment(routePoint{right, point[1]}, 1)}
	}
	for _, end := range outer {
		if !slices.Contains(choices, end) {
			choices = append(choices, end)
		}
	}
	return choices
}

func repairSavedRoute(view View, edge SceneEdge, obstacles []routeObstacle, from, to SceneNode, sourcePort, targetPort bool, occupied []routeLeg, keepAttachments bool) []routePoint {
	x, y := view.origin()
	right, bottom := x+view.Width, y+view.Height
	within := func(p routePoint) bool { return x <= p[0] && p[0] <= right && y <= p[1] && p[1] <= bottom }
	trackClear := func(a, b routePoint) bool {
		return !slices.ContainsFunc(obstacles, func(box routeObstacle) bool { return box.intersects(a, b, savedConnectorClearance) })
	}
	var best []routePoint
	bestCost := math.Inf(1)
	bestCrowding := routeCrowding{math.Inf(1), math.Inf(1)}
	starts := savedAttachments(edge.Points[0], from, sourcePort)
	ends := savedAttachments(edge.Points[len(edge.Points)-1], to, targetPort)
	if keepAttachments {
		starts, ends = starts[:1], ends[:1]
	}
	for _, start := range starts {
		for _, end := range ends {
			consider := func(points []routePoint) {
				points = compactSavedRoute(points)
				if len(points) < 2 || len(points) > 40 ||
					!savedDeparture(start.point, points[1], from.X, from.Y, from.X+from.Width, from.Y+from.Height) ||
					!savedDeparture(end.point, points[len(points)-2], to.X, to.Y, to.X+to.Width, to.Y+to.Height) ||
					!clearSavedRoute(points, obstacles, edge) {
					return
				}
				crowding := savedRouteCrowding(points, occupied, sourcePort, targetPort)
				comparison := crowding.compare(bestCrowding)
				if comparison > 0 {
					return
				}
				cost := savedRouteCost(points, occupied)
				if comparison < 0 || cost < bestCost {
					best, bestCost, bestCrowding = points, cost, crowding
				}
			}
			if start.point[0] == end.point[0] || start.point[1] == end.point[1] {
				consider([]routePoint{start.point, end.point})
			}
			a, b := start.stub, end.stub
			if !within(a) || !within(b) || bestCrowding == (routeCrowding{}) && routeDistance(start.point, end.point) > bestCost {
				continue
			}
			xs, ys := []float64{x, right, a[0], b[0]}, []float64{y, bottom, a[1], b[1]}
			for _, box := range obstacles {
				xs = append(xs, max(x, box.left-savedConnectorClearance), min(right, box.right+savedConnectorClearance))
				ys = append(ys, max(y, box.top-savedConnectorClearance), min(bottom, box.bottom+savedConnectorClearance))
			}
			for _, leg := range occupied {
				c, d := leg[0], leg[1]
				if c[0] == d[0] && max(c[1], d[1]) >= min(a[1], b[1]) && min(c[1], d[1]) <= max(a[1], b[1]) {
					xs = append(xs, c[0]-savedConnectorLaneGap, c[0]+savedConnectorLaneGap)
				}
				if c[1] == d[1] && max(c[0], d[0]) >= min(a[0], b[0]) && min(c[0], d[0]) <= max(a[0], b[0]) {
					ys = append(ys, c[1]-savedConnectorLaneGap, c[1]+savedConnectorLaneGap)
				}
			}
			for _, track := range xs {
				if track >= x && track <= right {
					consider([]routePoint{start.point, a, {track, a[1]}, {track, b[1]}, b, end.point})
				}
			}
			for _, track := range ys {
				if track >= y && track <= bottom {
					consider([]routePoint{start.point, a, {a[0], track}, {b[0], track}, b, end.point})
				}
			}
			if bestCrowding != (routeCrowding{}) || routeDistance(start.point, end.point)+2*savedConnectorBendCost < bestCost {
				xs = slices.DeleteFunc(xs, func(v float64) bool { return v < x || v > right })
				ys = slices.DeleteFunc(ys, func(v float64) bool { return v < y || v > bottom })
				if route := findSavedTrack(a, b, xs, ys, trackClear, occupied); len(route) > 0 {
					consider(append(append([]routePoint{start.point}, route...), end.point))
				}
			}
		}
	}
	return best
}

func routeDistance(a, b routePoint) float64 { return math.Abs(a[0]-b[0]) + math.Abs(a[1]-b[1]) }

func connectorMidpoint(points []routePoint) routePoint {
	if len(points) == 0 {
		return routePoint{}
	}
	var total float64
	for i, b := range points[1:] {
		a := points[i]
		total += math.Hypot(b[0]-a[0], b[1]-a[1])
	}
	remaining := total / 2
	for i, b := range points[1:] {
		a := points[i]
		dx, dy := b[0]-a[0], b[1]-a[1]
		length := math.Hypot(dx, dy)
		if length > 0 && remaining <= length {
			t := remaining / length
			return routePoint{a[0] + dx*t, a[1] + dy*t}
		}
		remaining -= length
	}
	return points[0]
}

type trackEntry struct {
	state int
	cost  float64
}
type trackQueue []trackEntry

func (q trackQueue) Len() int           { return len(q) }
func (q trackQueue) Less(i, j int) bool { return q[i].cost < q[j].cost }
func (q trackQueue) Swap(i, j int)      { q[i], q[j] = q[j], q[i] }
func (q *trackQueue) Push(v any)        { *q = append(*q, v.(trackEntry)) }
func (q *trackQueue) Pop() any {
	last := len(*q) - 1
	value := (*q)[last]
	*q = (*q)[:last]
	return value
}

// Visibility tracks connect adjacent clear points. Arrival direction is part
// of the search state so collinear steps don't incur a bend penalty.
func findSavedTrack(start, end routePoint, xs, ys []float64, clear func(routePoint, routePoint) bool, occupied []routeLeg) []routePoint {
	slices.Sort(xs)
	slices.Sort(ys)
	xs, ys = slices.Compact(xs), slices.Compact(ys)
	w, h := len(xs), len(ys)
	if w*h > 4000 {
		return nil
	}
	pointIndex := func(p routePoint) int {
		x, _ := slices.BinarySearch(xs, p[0])
		y, _ := slices.BinarySearch(ys, p[1])
		return y*w + x
	}
	point := func(i int) routePoint { return routePoint{xs[i%w], ys[i/w]} }
	first, last := pointIndex(start), pointIndex(end)
	costs := make([]float64, 2*w*h)
	previous := make([]int, len(costs))
	for i := range costs {
		costs[i] = math.Inf(1)
		previous[i] = -1
	}
	q := &trackQueue{{2 * first, 0}, {2*first + 1, 0}}
	costs[2*first], costs[2*first+1] = 0, 0
	for q.Len() > 0 {
		entry := heap.Pop(q).(trackEntry)
		if entry.cost != costs[entry.state] {
			continue
		}
		i, direction := entry.state/2, entry.state%2
		if i == last {
			var points []routePoint
			for s := entry.state; s >= 0; s = previous[s] {
				points = append(points, point(s/2))
			}
			slices.Reverse(points)
			return compactSavedRoute(points)
		}
		x, y := i%w, i/w
		for _, next := range []struct{ x, y, axis int }{{x - 1, y, 0}, {x + 1, y, 0}, {x, y - 1, 1}, {x, y + 1, 1}} {
			if next.x < 0 || next.x >= w || next.y < 0 || next.y >= h {
				continue
			}
			j := next.y*w + next.x
			a, b := point(i), point(j)
			if !clear(a, b) {
				continue
			}
			s := 2*j + next.axis
			cost := entry.cost + savedTrackCost(a, b, occupied)
			if direction != next.axis {
				cost += savedConnectorBendCost
			}
			if cost < costs[s] {
				costs[s], previous[s] = cost, entry.state
				heap.Push(q, trackEntry{s, cost})
			}
		}
	}
	return nil
}
