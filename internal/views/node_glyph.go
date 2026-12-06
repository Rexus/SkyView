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
		if strings.Contains("|root|port|attribute|binding|connection|flow|satisfy|dependency|message|succession|first|verify|constraint|entry|", "|"+e.Kind+"|") || e.Kind == "allocation" && !e.IsDef {
			continue
		}
		result[e.ID] = nativeNode(m, e, palette, 224, 0, 0)
	}
	for _, relation := range m.Elements {
		if relation.Kind != "allocation" || relation.IsDef {
			continue
		}
		for _, id := range []string{relation.SourceID, relation.TargetID, relation.SourceOccurrenceID, relation.TargetOccurrenceID} {
			if _, drawn := result[id]; drawn {
				continue
			}
			e := m.Occurrences[id]
			if e == nil {
				e = m.Element(id)
			}
			if e != nil {
				result[id] = nativeNode(m, e, palette, 224, 0, 0)
			}
		}
	}
	return result
}
func nativeNode(m *sysml.Model, e *sysml.Element, palette Palette, width, height, textHeight float64) SceneNode {
	top := 12.0
	if textHeight > 0 && textHeight < 48 {
		top = 2
	}
	y := top
	keyword := languageKeyword(e)
	style := palette.keywordStyle(keyword)
	ink := style.Color
	var headerBottom float64
	var body strings.Builder
	ports := []ScenePort{}
	text := func(value string, size float64, maxLines int) bool {
		available := max(4, int((width-24)/(size*.57)))
		lines := wrap(value, available)
		written := false
		for i, line := range lines {
			if i >= maxLines || (textHeight > 0 && y+size+2 > textHeight) {
				break
			}
			runes := []rune(line)
			if len(runes) > available || (i == maxLines-1 && i < len(lines)-1) {
				line = string(runes[:min(len(runes), available-1)]) + "…"
			}
			fmt.Fprintf(&body, `<text x="12" y="%g" font-size="%g" style="font-family:Arial,sans-serif;text-anchor:start;fill:%s;stroke:none">%s</text>`, y+size, size, ink, html.EscapeString(line))
			y += size + 4
			written = true
		}
		return written
	}

	section := func(label string) bool {
		if textHeight > 0 && y+28 > textHeight {
			return false
		}
		if headerBottom == 0 {
			headerBottom = y + 1
			ink = diagramInk
		}
		fmt.Fprintf(&body, `<path d="M1 %g H%g" stroke="var(--diagram-rule, #cbd3cf)"/>`, y+1, width-1)
		y += 5
		return text(label, 10, 1)
	}
	if e.Direction == "ref" && !e.IsDef {
		keyword = "ref " + keyword
	}
	text("«"+keyword+"»", 10, 1)
	text(e.Name, 13, 2)
	if declaration := typeWithMultiplicity(e); declaration != "" {
		if e.Type != "" {
			declaration = ": " + declaration
		}
		text(declaration, 11, 2)
	}
	identityBottom := y + 1
	attrs, members := m.EffectiveMembers(e, "attribute"), m.EffectiveMembers(e, "port")
	if len(attrs) > 0 && section("attributes") {
		for i, attr := range attrs {
			if i == 4 {
				text(fmt.Sprintf("+%d more", len(attrs)-i), 10, 1)
				break
			}
			value := memberDeclaration(attr)
			if attr.Value != "" {
				value += " = " + attr.Value
			}
			lines := 1
			if attr.Multiplicity != "" || attr.Ordered || attr.Nonunique {
				lines = 3
			}
			if !text(value, 10, lines) {
				break
			}
		}
	}
	portCompartment := len(members) > 0 && section("ports")
	for i, member := range members {
		anchor := y + 7
		if !portCompartment || !text(memberDeclaration(member), 10, 1) {
			anchor = 5 + (height-10)*float64(i+1)/float64(len(members)+1)
		}
		ports = append(ports, ScenePort{ID: member.ID, Name: member.Name, Type: member.Type, Y: anchor})
	}
	doc := e.DocResolved
	if doc == "" {
		doc = e.Doc
	}
	if doc != "" && section("doc") {
		text(doc, 10, 2)
	}
	// A saved container can reserve everything below the identity for child cards.
	if headerBottom == 0 && textHeight > 0 && textHeight < height {
		headerBottom = min(identityBottom, textHeight)
	}
	if height <= 0 {
		height = y + 10
	}
	for i, port := range ports {
		portStyle := palette.keywordStyle(languageKeyword(members[i]))
		for _, x := range []float64{1, width - 6} {
			fmt.Fprintf(&body, `<rect class="diagram-card-port" x="%g" y="%g" width="5" height="5" rx="1" fill="%s" stroke="%s"/>`,
				x, port.Y-2.5, portStyle.Fill, portStyle.Stroke)
		}
	}
	var drawing strings.Builder
	fmt.Fprintf(&drawing, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %g %g" width="%g" height="%g"><title>%s</title>`,
		width, height, width, height, html.EscapeString(e.QName))
	drawNativeCard(&drawing, width, height, headerBottom, style)
	drawing.WriteString(body.String())
	drawing.WriteString("</svg>")
	const minWidth = 112.0
	linesAtMinWidth := func(value string, size float64) float64 {
		return float64(min(2, len(wrap(value, int((minWidth-24)/(size*.57))))))
	}
	// Reserve room for the wrapped identity, a readable first row per
	// compartment and spaced anchors. The renderer still clips overflow in legacy cards.
	minHeight := 12 + 14 + 17*linesAtMinWidth(e.Name, 13) + 5
	if declaration := typeWithMultiplicity(e); declaration != "" {
		if e.Type != "" {
			declaration = ": " + declaration
		}
		minHeight += 15 * linesAtMinWidth(declaration, 11)
	}
	if len(attrs) > 0 {
		minHeight += 33
	}
	if len(members) > 0 {
		minHeight += max(33, 19+14*float64(len(members)))
	}
	if doc != "" {
		minHeight += 33
	}
	return SceneNode{Key: e.QName, ElementID: e.ID, Width: width, Height: height, MinWidth: minWidth, MinHeight: minHeight, SVG: drawing.String(), Ports: ports}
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
	textHeight := node.Height
	for _, child := range view.Nodes {
		if child.Parent == node.Element {
			textHeight = min(textHeight, max(1, child.Y-node.Y-4))
		}
	}
	for _, child := range view.Boundaries {
		if child.Parent == node.Element {
			textHeight = min(textHeight, max(1, child.Y-node.Y-4))
		}
	}
	return nativeNode(m, element, view.Palette, node.Width, node.Height, textHeight)
}
