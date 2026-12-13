package views

import (
	"cmp"
	"fmt"
	"io"
	"slices"
	"sort"
)

// Match the automatic Model diagram: break the horizontal leg away from
// bends and ends, and keep the perpendicular leg continuous.
const crossingRadius = 4.5

type crossingLeg struct {
	at, start, end float64
	edge           int
}

func markCrossingGaps(edges []SceneEdge) {
	const clearance = 2 * crossingRadius
	var horizontal, vertical []crossingLeg
	for index, edge := range edges {
		if edge.Unrouted || len(edge.Points) < 2 {
			continue
		}
		// Collinear editor points are not bends. Leave the route itself intact.
		points := compactSavedRoute(edge.Points)
		for i := 1; i < len(points); i++ {
			a, b := points[i-1], points[i]
			if left, right := min(a[0], b[0])+clearance, max(a[0], b[0])-clearance; a[1] == b[1] && left < right {
				horizontal = append(horizontal, crossingLeg{a[1], left, right, index})
			}
			if top, bottom := min(a[1], b[1])+clearance, max(a[1], b[1])-clearance; a[0] == b[0] && top < bottom {
				vertical = append(vertical, crossingLeg{a[0], top, bottom, index})
			}
		}
	}
	slices.SortFunc(vertical, func(a, b crossingLeg) int { return cmp.Compare(a.at, b.at) })
	for _, h := range horizontal {
		start := sort.Search(len(vertical), func(i int) bool { return vertical[i].at > h.start })
		last := h.start
		for _, v := range vertical[start:] {
			if v.at >= h.end {
				break
			}
			if h.edge != v.edge && h.at > v.start && h.at < v.end && v.at > last {
				edges[h.edge].Gaps = append(edges[h.edge].Gaps, routePoint{v.at, h.at})
				last = v.at
			}
		}
	}
}

func writeCrossingMask(w io.Writer, id string, edge SceneEdge) {
	const padding = 22
	left, top, right, bottom := edge.Points[0][0], edge.Points[0][1], edge.Points[0][0], edge.Points[0][1]
	for _, p := range edge.Points[1:] {
		left, top, right, bottom = min(left, p[0]), min(top, p[1]), max(right, p[0]), max(bottom, p[1])
	}
	x, y, width, height := left-padding, top-padding, right-left+2*padding, bottom-top+2*padding
	fmt.Fprintf(w, `<defs><mask id="%s" maskUnits="userSpaceOnUse" x="%g" y="%g" width="%g" height="%g">`, id, x, y, width, height)
	fmt.Fprintf(w, `<rect x="%g" y="%g" width="%g" height="%g" fill="white"/>`, x, y, width, height)
	for _, p := range edge.Gaps {
		fmt.Fprintf(w, `<circle cx="%g" cy="%g" r="%g" fill="black"/>`, p[0], p[1], crossingRadius)
	}
	fmt.Fprintln(w, `</mask></defs>`)
}
