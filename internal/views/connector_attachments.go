package views

import (
	"math"
	"slices"
)

// Keep a border attachment and its marker clear of native port glyphs. This
// is the same separation the automatic Model diagram reserves at a card.
const savedAttachmentGap = 22

func savedAttachmentClearsPorts(point routePoint, node SceneNode, fixed bool) bool {
	across := min(math.Abs(point[0]-node.X), math.Abs(point[0]-node.X-node.Width))
	if fixed || across >= savedAttachmentGap {
		return true
	}
	return !slices.ContainsFunc(node.Ports, func(port ScenePort) bool {
		along := point[1] - (node.Y + port.Y)
		// Near a corner a top or bottom approach can also crowd a port glyph.
		return across*across+along*along < savedAttachmentGap*savedAttachmentGap-1e-8
	})
}

func savedAttachmentRows(node SceneNode, preferred float64) []float64 {
	inset := min(12, node.Height/2)
	low, high := node.Y+inset, node.Y+node.Height-inset
	y := max(low, min(high, preferred))
	if savedAttachmentClearsPorts(routePoint{node.X, y}, node, false) {
		return []float64{y}
	}
	rows := make([]float64, len(node.Ports))
	for i, port := range node.Ports {
		rows[i] = node.Y + port.Y
	}
	slices.Sort(rows)
	upper, lower := y, y
	for i, row := range rows {
		if math.Abs(lower-row) < savedAttachmentGap {
			lower = row + savedAttachmentGap
		}
		rowAbove := rows[len(rows)-1-i]
		if math.Abs(upper-rowAbove) < savedAttachmentGap {
			upper = rowAbove - savedAttachmentGap
		}
	}
	var choices []float64
	if upper >= low {
		choices = append(choices, upper)
	}
	if lower <= high {
		choices = append(choices, lower)
	}
	return choices
}

type savedAttachment struct{ point, stub routePoint }

func savedAttachments(point routePoint, node SceneNode, fixed bool) []savedAttachment {
	left, right, top, bottom := node.X, node.X+node.Width, node.Y, node.Y+node.Height
	cx, cy := (left+right)/2, (top+bottom)/2
	var choices []savedAttachment
	add := func(p routePoint, side int) {
		q := p
		q[side/2] += [2]float64{-savedConnectorStub, savedConnectorStub}[side%2]
		candidate := savedAttachment{p, q}
		if !slices.Contains(choices, candidate) {
			choices = append(choices, candidate)
		}
	}
	switch {
	case point[0] == left && savedAttachmentClearsPorts(point, node, fixed):
		add(point, 0)
	case point[0] == right && savedAttachmentClearsPorts(point, node, fixed):
		add(point, 1)
	case point[1] == top && !fixed:
		add(point, 2)
	case point[1] == bottom && !fixed:
		add(point, 3)
	}
	if fixed {
		add(routePoint{left, point[1]}, 0)
		add(routePoint{right, point[1]}, 1)
		return choices
	}
	for _, row := range savedAttachmentRows(node, cy) {
		add(routePoint{left, row}, 0)
		add(routePoint{right, row}, 1)
	}
	if !savedAttachmentClearsPorts(point, node, false) {
		for _, row := range savedAttachmentRows(node, point[1]) {
			add(routePoint{left, row}, 0)
			add(routePoint{right, row}, 1)
		}
	}
	add(routePoint{cx, top}, 2)
	add(routePoint{cx, bottom}, 3)
	return choices
}
