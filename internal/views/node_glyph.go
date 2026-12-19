package views

import (
	"fmt"
	"html"
	"strings"

	"github.com/Rexus/SkyView/internal/sysml"
)

const diagramPaper = "var(--diagram-paper, #ffffff)"
const diagramInk = "var(--diagram-ink, #27383f)"

// Both diagram modes use the same glyph. A saved box supplies dimensions,
// which limit how many native compartment rows fit without scaling the text.
func DetailedNodes(source string) map[string]SceneNode {
	return DetailedNodesWithPalette(source, DefaultPalette())
}

func DetailedNodesWithPalette(source string, palette Palette) map[string]SceneNode {
	return ModelNodes(sysml.Parse(source), palette)
}

func ModelNodes(m *sysml.Model, palette Palette) map[string]SceneNode {
	result := map[string]SceneNode{}
	for _, e := range m.Elements {
		if strings.Contains("|root|port|attribute|binding|connection|flow|satisfy|dependency|message|succession|first|verify|constraint|entry|", "|"+e.Kind+"|") ||
			(e.Kind == "allocation" || e.Kind == "interface") && !e.IsDef {
			continue
		}
		result[e.ID] = nativeNode(m, e, palette, defaultNativeCardWidth, 0, 0, compartmentModes{}, nil)
	}
	for _, relation := range m.Elements {
		if relation.IsDef {
			continue
		}
		var endpoints []string
		switch relation.Kind {
		case "allocation":
			endpoints = []string{relation.SourceID, relation.TargetID, relation.SourceOccurrenceID, relation.TargetOccurrenceID}
		case "satisfy", "verify":
			source, target := relationshipEndpoints(relation)
			endpoints = []string{source, target}
		default:
			continue
		}
		for _, id := range endpoints {
			if _, drawn := result[id]; drawn {
				continue
			}
			e := m.Occurrences[id]
			if e == nil {
				e = m.Element(id)
			}
			if e != nil {
				result[id] = nativeNode(m, e, palette, defaultNativeCardWidth, 0, 0, compartmentModes{}, nil)
			}
		}
	}
	return result
}
func nativeNode(m *sysml.Model, e *sysml.Element, palette Palette, width, height, textHeight float64, modes compartmentModes, represented func(string)) SceneNode {
	top := glyphBodyTop
	if textHeight > 0 && textHeight < 48 {
		top = 2
	}
	y := top
	style := palette.keywordStyle(languageKeyword(e))
	ink := style.Color
	var headerBottom float64
	var body strings.Builder
	ports := []ScenePort{}
	textLimit := textHeight
	text := func(row glyphRow, port string) bool {
		available := row.available(width)
		lines := wrap(row.text, available)
		written := false
		attributes := ""
		if port != "" {
			attributes = fmt.Sprintf(` data-diagram-port="%s"`, html.EscapeString(port))
		}
		for i, line := range lines {
			if i >= row.lines || (textLimit > 0 && y+row.size+2 > textLimit) {
				break
			}
			runes := []rune(line)
			if len(runes) > available || (i == row.lines-1 && i < len(lines)-1) {
				line = string(runes[:min(len(runes), available-1)]) + "…"
			}
			fmt.Fprintf(&body, `<text x="12" y="%g" font-size="%g" style="font-family:Arial,sans-serif;text-anchor:start;fill:%s;stroke:none"%s>%s</text>`, y+row.size, row.size, ink, attributes, html.EscapeString(line))
			y += row.size + 4
			written = true
		}
		return written
	}

	section := func(label string) bool {
		if textLimit > 0 && y+28 > textLimit {
			return false
		}
		if headerBottom == 0 {
			headerBottom = y + 1
			ink = diagramInk
		}
		fmt.Fprintf(&body, `<path d="M1 %g H%g" stroke="var(--diagram-rule, #cbd3cf)"/>`, y+1, width-1)
		y += 5
		return text(glyphRow{label, 10, 1}, "")
	}
	identity := identityRows(e)
	for _, row := range identity {
		text(row, "")
	}
	identityBottom := y + 1
	rows, members := compartmentRows(m, e, modes)
	portMembers := members[portsCompartment]
	reservedHeight := func(index int, width float64) float64 {
		if index == portsCompartment && len(portMembers) > 0 {
			return compartmentHeadingHeight + rowsHeight(rows[index], width)
		}
		return rows.requiredHeight(index, width, modes)
	}
	var reservations [len(compartmentNames)]float64
	reserved := 0.0
	for index := range rows {
		reservations[index] = reservedHeight(index, width)
		reserved += reservations[index]
	}
	// An old box can be too short for both its Auto ports and explicitly shown text.
	// Keep room for the explicit sections, then fit as many port rows as can be labelled.
	if textHeight > 0 && modes[portsCompartment] != "show" {
		explicit := reserved - reservations[portsCompartment]
		reservations[portsCompartment] = min(reservations[portsCompartment], max(0, textHeight-y-explicit))
		reserved = explicit + reservations[portsCompartment]
	}
	headings := [...]string{"attributes", "ports", "doc"}
	if e.Kind == "comment" {
		headings[documentationCompartment] = "comment text"
	}
	for index, group := range rows {
		if len(group) == 0 {
			continue
		}
		reserved -= reservations[index]
		textLimit = textHeight
		if reserved > 0 && textHeight > 0 {
			// A line accepted by text() advances two units beyond its ink.
			// Prefer port rows and later explicitly shown sections over optional rows.
			textLimit = max(1, textHeight-reserved-2)
		}
		heading := section(headings[index])
		for i, row := range group {
			if index == portsCompartment {
				member := portMembers[i]
				anchor := y + 7
				if !heading || !text(row, member.ID) {
					break
				}
				ports = append(ports, ScenePort{ID: member.ID, Name: member.Name, Type: member.Type, Y: anchor})
				if represented != nil {
					represented(member.ID)
				}
			} else if !heading || !text(row, "") {
				break
			} else if represented != nil && i < len(members[index]) {
				represented(members[index][i].ID)
			}
		}
	}
	// A saved container can reserve everything below the identity for child cards.
	if headerBottom == 0 && textHeight > 0 && textHeight < height {
		headerBottom = min(identityBottom, textHeight)
	}
	if height <= 0 {
		height = y + 10
	}
	for i, port := range ports {
		portStyle := palette.keywordStyle(languageKeyword(portMembers[i]))
		for _, x := range []float64{1, width - 6} {
			fmt.Fprintf(&body, `<rect class="diagram-card-port" data-diagram-port="%s" x="%g" y="%g" width="5" height="5" rx="1" fill="%s" stroke="%s"/>`,
				html.EscapeString(port.ID), x, port.Y-2.5, portStyle.Fill, portStyle.Stroke)
		}
	}
	var drawing strings.Builder
	fmt.Fprintf(&drawing, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %g %g" width="%g" height="%g"><title>%s</title>`,
		width, height, width, height, html.EscapeString(e.QName))
	drawNativeCard(&drawing, width, height, headerBottom, style)
	drawing.WriteString(body.String())
	drawing.WriteString("</svg>")
	// Legacy boxes may already be smaller than the general content minimum.
	// Port rows also have a floor that applies to any new height.
	minHeight := glyphBodyTop + rowsHeight(identity, minNativeCardWidth) + 5
	for index, group := range rows {
		if len(group) == 0 {
			continue
		}
		required := rows.requiredHeight(index, minNativeCardWidth, modes)
		if required == 0 {
			required = 33
			required = max(required, reservedHeight(index, minNativeCardWidth))
		}
		minHeight += required
	}
	minWidth := minNativeCardWidth
	if textHeight > 0 && textHeight < height {
		minWidth = rows.widthForHeading(identity, width, textHeight, modes)
	}
	var portMinHeight float64
	if len(portMembers) > 0 {
		minimumWidth := min(width, minWidth)
		portMinHeight = glyphBodyTop + rowsHeight(identity, minimumWidth) + 5
		for index := range rows {
			portMinHeight += reservedHeight(index, minimumWidth)
		}
	}
	return SceneNode{
		Key: e.QName, ElementID: e.ID, Width: width, Height: height, MinWidth: minWidth, MinHeight: minHeight,
		PortMinHeight: portMinHeight, clippedPortRows: len(portMembers) - len(ports),
		DefaultWidth: defaultNativeCardWidth, DefaultHeight: rows.naturalHeight(identity), SVG: drawing.String(), Ports: ports,
	}
}

func typeWithMultiplicity(e *sysml.Element) string {
	value := e.Type
	if e.Multiplicity != "" {
		value += "[" + e.Multiplicity + "]"
	}
	if e.Ordered {
		value += " ordered"
	}
	if e.Nonunique {
		value += " nonunique"
	}
	return strings.TrimSpace(value)
}

func memberDeclaration(e *sysml.Element) string {
	declaration := typeWithMultiplicity(e)
	if e.Type != "" {
		return e.Name + " : " + declaration
	}
	return strings.TrimSpace(e.Name + " " + declaration)
}

func drawNativeCard(drawing *strings.Builder, width, height, headerBottom float64, style Style) {
	w, h := max(0, width-1.5), max(0, height-1.5)
	if headerBottom == 0 {
		fmt.Fprintf(drawing, `<rect class="diagram-card-outline" x=".75" y=".75" width="%g" height="%g" rx="3" fill="%s" stroke="%s" stroke-width="1.2"/>`, w, h, style.Fill, style.Stroke)
		return
	}
	fmt.Fprintf(drawing, `<rect class="diagram-card-paper" x=".75" y=".75" width="%g" height="%g" rx="3" fill="%s"/>`, w, h, diagramPaper)
	bottom := max(0, min(h, headerBottom-.75))
	radius := min(3, w/2, h/2, bottom)
	// Match the top corners of the outline while the bottom of the header meets the compartment.
	fmt.Fprintf(drawing, `<path class="diagram-card-header" transform="translate(.75 .75)" d="M0 %g V%g A%g %g 0 0 1 %g 0 H%g A%g %g 0 0 1 %g %g V%g Z" fill="%s"/>`,
		bottom, radius, radius, radius, radius, w-radius, radius, radius, w, radius, bottom, style.Fill)
	fmt.Fprintf(drawing, `<rect class="diagram-card-outline" x=".75" y=".75" width="%g" height="%g" rx="3" fill="none" stroke="%s" stroke-width="1.2"/>`, w, h, style.Stroke)
}

// Saved containment reserves the space below the first child for the child.
// This keeps parent text out of imported compact layouts without scaling it.
func savedNativeNode(m *sysml.Model, element *sysml.Element, view View, node Node) SceneNode {
	return savedNativeNodeWithCoverage(m, element, view, node, nil)
}

func savedNativeNodeWithCoverage(m *sysml.Model, element *sysml.Element, view View, node Node, represented func(string)) SceneNode {
	if element.Kind == "action-start" || element.Kind == "action-done" {
		x, y := node.Width/2, node.Height/2
		radius := min(x, y) - 2
		var glyph strings.Builder
		if element.Kind == "action-done" {
			fmt.Fprintf(&glyph, `<circle cx="%g" cy="%g" r="%g" fill="none" stroke="%s" stroke-width="2"/>`, x, y, max(1, radius), diagramInk)
			radius *= 0.62
		}
		fmt.Fprintf(&glyph, `<circle cx="%g" cy="%g" r="%g" fill="%s"/>`, x, y, max(1, radius), diagramInk)
		return SceneNode{ElementID: element.ID, Width: node.Width, Height: node.Height, MinWidth: 18, MinHeight: 18, SVG: glyph.String(), Ports: []ScenePort{}}
	}
	return nativeNode(m, element, view.Palette, node.Width, node.Height, savedTextHeight(view, node),
		resolveCompartments(view.Compartments, node.Compartments), represented)
}

func savedTextHeight(view View, node Node) float64 {
	height := node.Height
	for _, child := range view.Nodes {
		if child.Parent == node.Element {
			height = min(height, max(1, child.Y-node.Y-4))
		}
	}
	for _, child := range view.Boundaries {
		if child.Parent == node.Element {
			height = min(height, max(1, child.Y-node.Y-4))
		}
	}
	return height
}
