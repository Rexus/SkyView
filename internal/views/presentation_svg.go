package views

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"html"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/Rexus/SkyView/internal/sysml"
)

//go:embed relationship.css
var relationshipCSS string

//go:embed diagram.css
var diagramCSS string

// RelationshipCSS includes the paper/ink tokens shared by exports and the canvas.
func RelationshipCSS() string { return diagramCSS + "\n" + relationshipCSS }

func drawPresentation(source string, v View, m *sysml.Model, routing *time.Duration) ([]byte, []SceneEdge, error) {
	if err := v.Validate(m); err != nil {
		return nil, nil, err
	}
	config, _ := json.Marshal(struct {
		View    View
		Styles  map[string]Style
		Palette map[string]string `json:"palette,omitempty"`
	}{v, v.Styles, v.Palette.Colours})
	var b bytes.Buffer
	x, y := v.origin()
	diagnostics := v.PresentationDiagnostics()
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" data-theme="light" viewBox="%g %g %g %g" role="img" aria-labelledby="title" data-view-id="%s"`, x, y, v.Width, v.Height, html.EscapeString(v.ID))
	if len(diagnostics) > 0 {
		b.WriteString(` aria-describedby="presentation-diagnostics"`)
	}
	fmt.Fprintf(&b, ">\n<title id=\"title\">%s</title>\n", html.EscapeString(v.Title))
	if len(diagnostics) > 0 {
		fmt.Fprintf(&b, "<desc id=\"presentation-diagnostics\">%s</desc>\n", html.EscapeString(strings.Join(diagnostics, "\n")))
	}
	fmt.Fprintf(&b, "<metadata>renderer=skyview-svg-12; source-sha256=%x; view-sha256=%x</metadata>\n", sha256.Sum256([]byte(source)), sha256.Sum256(config))
	b.WriteString("<style>" + RelationshipCSS() + "</style>\n")
	fmt.Fprintf(&b, "<rect x=\"%g\" y=\"%g\" width=\"%g\" height=\"%g\" fill=\"var(--canvas-surface, #fcfcf9)\"/>\n", x, y, v.Width, v.Height)
	b.WriteString(`<defs class="diagram-relationship">
<marker id="flow" markerWidth="8" markerHeight="8" refX="7" refY="4" orient="auto"><path class="relationship-arrow" d="M0 0 L8 4 L0 8 Z"/></marker>
<marker id="dependency" markerWidth="8" markerHeight="8" refX="7" refY="4" orient="auto"><path class="relationship-open-arrow" d="M1 1 L7 4 L1 7"/></marker>
</defs>` + "\n")
	frameStyle := Style{Fill: "none", Stroke: "var(--scope-border, #7a8887)", Color: "var(--relationship-label, #617178)", Dash: "7 4"}
	// Paint containers before descendants, then connectors over their backgrounds.
	glyphs := make(map[string]SceneNode, len(v.Nodes))
	cardKeys := make(map[string]string, len(v.Nodes))
	var drawChildren func(string)
	drawChildren = func(parent string) {
		for _, f := range v.Boundaries {
			if f.Parent != parent {
				continue
			}
			s := frameStyle
			fmt.Fprintf(&b, "<g data-boundary=\"%s\" data-boundary-kind=\"%s\" data-parent=\"%s\"><title>Layout annotation: %s</title>\n", html.EscapeString(f.ID), html.EscapeString(f.Kind), html.EscapeString(f.Parent), html.EscapeString(f.Label))
			fmt.Fprintf(&b, "<rect x=\"%g\" y=\"%g\" width=\"%g\" height=\"%g\" fill=\"%s\" stroke=\"%s\" stroke-dasharray=\"%s\"/>\n", f.X, f.Y, f.Width, f.Height, s.Fill, s.Stroke, s.Dash)
			fmt.Fprintf(&b, "<text x=\"%g\" y=\"%g\" font-family=\"Arial,sans-serif\" text-anchor=\"middle\" font-size=\"15\" fill=\"%s\">%s</text></g>\n", f.X+f.Width/2, f.Y+23, s.Color, html.EscapeString(f.Label))
			drawChildren(f.ID)
		}
		for _, n := range v.Nodes {
			if n.Parent != parent {
				continue
			}
			e, _ := v.resolveNode(m, n.Element)
			fmt.Fprintf(&b, "<g data-model=\"%s\" data-parent=\"%s\"><title>%s</title>\n", html.EscapeString(n.Element), html.EscapeString(n.Parent), html.EscapeString(e.QName))
			glyph := savedNativeNode(m, e, v, n)
			glyph.X, glyph.Y = n.X, n.Y
			glyphs[n.Element] = glyph
			cardKeys[glyph.ElementID] = n.Element
			fmt.Fprintf(&b, "<g transform=\"translate(%g %g)\">%s", n.X, n.Y, glyph.SVG)
			drawPresentationLabels(&b, n)
			b.WriteString("</g></g>\n")
			drawChildren(n.Element)
		}
	}
	drawChildren("")
	routeStart := time.Now()
	edges := make([]SceneEdge, 0, len(v.Edges))
	relationships := make([]*sysml.Element, 0, len(v.Edges))
	attachedPorts := make([][2]bool, 0, len(v.Edges))
	portGroups := map[sharedPort][]portBranch{}
	parents := viewParentIndex(v)
	for _, authored := range v.Edges {
		edge := authored
		e, _ := m.Select(edge.Element)
		points := slices.Clone(edge.Points)
		var fromVisible, toVisible bool
		sourceAttachment, targetAttachment := relationshipAttachments(e)
		source, target := m.Element(sourceAttachment), m.Element(targetAttachment)
		sourceIsPort, targetIsPort := source != nil && source.Kind == "port", target != nil && target.Kind == "port"
		label := e.Name
		if e.Kind == "connection" && e.Spans.Name.Start == e.Spans.Name.End {
			label = e.ShortName
		}
		if e.Kind == "allocation" {
			if e.Spans.Name.Start == e.Spans.Name.End {
				label = e.ShortName
			}
			label = strings.TrimSpace("«allocate» " + label)
		}
		if e.Kind == "binding" {
			if label == "" {
				label = e.ShortName
			}
			label = strings.TrimSpace("«bind» " + label)
		}
		if e.Kind == "interface" {
			if e.Spans.Name.Start == e.Spans.Name.End {
				label = e.ShortName
			}
			label = strings.TrimSpace("«interface» " + label)
		}
		if e.Kind == "satisfy" {
			label = "«satisfy»"
			if e.Negated {
				label = "«not satisfy»"
			}
		}
		if e.Kind == "verify" {
			label = "«verify»"
		}
		if e.Kind == "derivation" {
			label = "«derivation» " + e.Name
		}
		if e.Kind == "message" {
			if e.Spans.Name.Start == e.Spans.Name.End {
				label = e.ShortName
			}
			label = strings.TrimSpace("«message» "+label) + " of " + e.Type
		}
		if e.Kind == "flow" && e.Type != "" {
			label = strings.TrimSpace("«flow» "+label) + " of " + e.Type
		}
		if sourceIsPort || targetIsPort || e.Kind == "binding" || e.Kind == "connection" || e.Kind == "interface" || e.Kind == "flow" {
			edge.From = visibleEndpointCard(edge.From, glyphs[edge.From].ElementID, e.SourceDiagramIDs, cardKeys)
			edge.To = visibleEndpointCard(edge.To, glyphs[edge.To].ElementID, e.TargetDiagramIDs, cardKeys)
			projected := edge.From != authored.From || edge.To != authored.To
			clear := func(a, b [2]float64) bool {
				return !edge.RouteMoved && portCorridorClear(v.Nodes, parents, edge.From, edge.To, a, b)
			}
			if attachesDiagramPort(glyphs[edge.From].ElementID, e.SourceDiagramIDs, e.SourceDiagramPortAlias) {
				if projected {
					_, fromVisible = retargetPort(glyphs[edge.From], sourceAttachment)
				} else {
					points, fromVisible = attachPort(points, glyphs[edge.From], sourceAttachment, x, x+v.Width, clear)
				}
			}
			slices.Reverse(points)
			if attachesDiagramPort(glyphs[edge.To].ElementID, e.TargetDiagramIDs, e.TargetDiagramPortAlias) {
				if projected {
					_, toVisible = retargetPort(glyphs[edge.To], targetAttachment)
				} else {
					points, toVisible = attachPort(points, glyphs[edge.To], targetAttachment, x, x+v.Width, clear)
				}
			}
			slices.Reverse(points)
			var suppressedPorts []string
			if !fromVisible && sourceIsPort {
				suppressedPorts = append(suppressedPorts, e.Source)
			}
			if !toVisible && targetIsPort {
				suppressedPorts = append(suppressedPorts, e.Target)
			}
			if label != "" {
				suppressedPorts = append([]string{label}, suppressedPorts...)
			}
			label = strings.Join(suppressedPorts, " · ")
		}
		if edge.From == authored.From && edge.To == authored.To {
			points = attachApproach(points, glyphs[edge.From], v)
			slices.Reverse(points)
			points = attachApproach(points, glyphs[edge.To], v)
			slices.Reverse(points)
			if fromVisible && toVisible && !edge.RouteMoved {
				collectPortBranches(portGroups, len(edges), edge, points, sourceAttachment, targetAttachment, glyphs)
			}
		}
		edges = append(edges, SceneEdge{
			Key: edge.Element, ElementID: e.ID, DeclarationID: e.DeclarationID, From: edge.From, To: edge.To, Points: points, Label: label,
			SourcePort: sourceIsPort || fromVisible, TargetPort: targetIsPort || toVisible,
		})
		relationships = append(relationships, e)
		attachedPorts = append(attachedPorts, [2]bool{fromVisible, toVisible})
	}
	fanSavedPorts(edges, v, parents, portGroups)
	type routeState struct {
		obstacles              []routeObstacle
		source, target         SceneNode
		sourcePort, targetPort bool
		clear, preserve        bool
		projected              bool
	}
	locked := map[string]bool{}
	for _, node := range v.Nodes {
		locked[node.Element] = node.Layout != nil && (node.Layout.Locked || node.Layout.PositionLocked)
	}
	for _, boundary := range v.Boundaries {
		locked[boundary.ID] = boundary.Layout != nil && (boundary.Layout.Locked || boundary.Layout.PositionLocked)
	}
	routes := make([]routeState, len(edges))
	var occupied []routeLeg
	for i, edge := range v.Edges {
		scene := &edges[i]
		from, to := glyphs[scene.From], glyphs[scene.To]
		route := &routes[i]
		route.source, route.target = from, to
		route.sourcePort, route.targetPort = attachedPorts[i][0], attachedPorts[i][1]
		route.obstacles = savedObstacles(v, parents, *scene)
		route.projected = scene.From != edge.From || scene.To != edge.To
		if route.projected {
			scene.Points = projectSavedTerminals(v, edge, *scene, relationships[i], from, to, route.obstacles, route.sourcePort, route.targetPort)
		}
		portClear := savedAttachmentClearsPorts(scene.Points[0], from, route.sourcePort) &&
			savedAttachmentClearsPorts(scene.Points[len(scene.Points)-1], to, route.targetPort)
		route.clear = portClear && clearSavedRoute(scene.Points, route.obstacles, *scene)
		if route.projected {
			route.clear = retargetRouteClear(v, *scene, scene.Points, from, to, route.sourcePort, route.targetPort, route.obstacles)
		}
		route.preserve = edge.RouteMoved || inLockedInterior(parents, locked, edge.From, edge.To) ||
			inLockedInterior(parents, locked, scene.From, scene.To)
		if route.clear && route.preserve {
			occupied = reserveSavedTrack(scene.Points, occupied, route.sourcePort, route.targetPort)
		}
		if route.preserve && !route.clear {
			scene.AuthoredPoints = slices.Clone(edge.Points)
			scene.RouteIssue = "no longer clears the cards along its saved route"
			if !portClear {
				scene.RouteIssue = "overlaps a visible port at a border attachment"
			}
		}
	}
	for i := range v.Edges {
		scene := &edges[i]
		route := routes[i]
		if route.clear && route.preserve {
			continue
		}
		points := scene.Points
		crowding := savedRouteCrowding(points, occupied, route.sourcePort, route.targetPort)
		if route.clear && len(points) > 2 && scene.EditPoints == nil && scene.From != scene.To {
			a, z := points[0], points[len(points)-1]
			direct := []routePoint{a, z}
			from, to := route.source, route.target
			if savedDeparture(a, z, from.X, from.Y, from.X+from.Width, from.Y+from.Height) &&
				savedDeparture(z, a, to.X, to.Y, to.X+to.Width, to.Y+to.Height) &&
				clearSavedRoute(direct, route.obstacles, *scene) {
				directCrowding := savedRouteCrowding(direct, occupied, route.sourcePort, route.targetPort)
				comparison := directCrowding.compare(crowding)
				if comparison < 0 || comparison == 0 && savedRouteCost(direct, occupied) < savedRouteCost(points, occupied) {
					scene.Points, scene.EditPoints, points = direct, direct, direct
					crowding = directCrowding
				}
			}
		}
		extraBends := route.clear && len(points) > 4 && scene.EditPoints == nil && scene.From != scene.To
		if !route.clear || crowding != (routeCrowding{}) || extraBends {
			// A clear route with extra bends can be shortened on the same ports.
			// A blocked or crowded route can also choose another side.
			keepAttachments := extraBends && crowding == (routeCrowding{})
			repaired := repairSavedRoute(v, *scene, route.obstacles, route.source, route.target, route.sourcePort, route.targetPort, occupied, keepAttachments)
			comparison := savedRouteCrowding(repaired, occupied, route.sourcePort, route.targetPort).compare(crowding)
			if len(repaired) >= 2 && (!route.clear || comparison < 0 ||
				extraBends && comparison == 0 && savedRouteCost(repaired, occupied) < savedRouteCost(points, occupied)) {
				scene.Points, scene.EditPoints, points = repaired, repaired, repaired
			} else if !route.clear {
				scene.Points, scene.EditPoints, scene.Unrouted = [][2]float64{}, nil, true
				continue
			}
		}
		occupied = reserveSavedTrack(points, occupied, route.sourcePort, route.targetPort)
	}
	markCrossingGaps(edges)
	if routing != nil {
		*routing = time.Since(routeStart)
	}
	for i, edge := range v.Edges {
		scene := &edges[i]
		e := relationships[i]
		caption := strings.TrimSpace(edge.Caption)
		title := e.QName
		if caption != "" {
			title += " · " + caption
		}
		diagnostic := scene.routeDiagnostic()
		issueAttr, description := "", ""
		if diagnostic != "" {
			issueAttr = ` data-route-conflict="true"`
			description = "<desc>" + html.EscapeString(diagnostic) + "</desc>"
		}
		if scene.Unrouted {
			fmt.Fprintf(&b, "<g data-relation=\"%s\" data-kind=\"%s\" data-unrouted=\"true\"%s><title>%s: no clear connector route</title>%s</g>\n",
				html.EscapeString(edge.Element), e.Kind, issueAttr, html.EscapeString(title), description)
			continue
		}
		if diagnostic != "" {
			title += " · " + diagnostic
		}
		label, points := scene.Label, scene.Points
		scene.LabelPosition = edge.Label
		if edge.LabelMoved || routes[i].projected {
			before, after := connectorMidpoint(edge.Points), connectorMidpoint(points)
			scene.LabelPosition[0] += after[0] - before[0]
			scene.LabelPosition[1] += after[1] - before[1]
		}
		if caption != "" {
			if label != "" {
				label += " · "
			}
			visible := fitPresentationText(caption, v.Width-4-presentationTextWidth(label))
			if visible == "" {
				return nil, nil, fmt.Errorf("edges[%q].caption: widen the view to fit the caption beside the native relationship label", edge.Element)
			}
			label += visible
			scene.Label = label
			halfWidth := (presentationTextWidth(label) + 4) / 2
			scene.LabelPosition[0] = max(x+halfWidth, min(x+v.Width-halfWidth, scene.LabelPosition[0]))
			scene.LabelPosition[1] = max(y+11, min(y+v.Height-3, scene.LabelPosition[1]))
		}
		if (edge.LabelMoved || scene.EditPoints != nil || caption != "" && scene.LabelPosition != edge.Label) && label != "" {
			scene.LabelLeader = connectorLabelLeader(points, scene.LabelPosition, label)
		}
		fmt.Fprintf(&b, "<g class=\"diagram-relationship\" style=\"--flow-end:url(#flow);--dependency-end:url(#dependency)\" data-relation=\"%s\" data-kind=\"%s\" data-from=\"%s\" data-to=\"%s\"%s><title>%s</title>%s", html.EscapeString(edge.Element), e.Kind, html.EscapeString(scene.From), html.EscapeString(scene.To), issueAttr, html.EscapeString(title), description)
		mask := ""
		if len(scene.Gaps) > 0 {
			mask = fmt.Sprintf("relationship-crossings-%d", i)
			writeCrossingMask(&b, mask, *scene)
		}
		b.WriteString(`<polyline class="relationship-line" points="`)
		for _, p := range points {
			fmt.Fprintf(&b, "%g,%g ", p[0], p[1])
		}
		b.WriteByte('"')
		if mask != "" {
			fmt.Fprintf(&b, ` mask="url(#%s)"`, mask)
		}
		b.WriteString("/>\n")
		if leader := scene.LabelLeader; leader != nil {
			fmt.Fprintf(&b, "<path class=\"relationship-label-leader\" d=\"M%g %g L%g %g\"/>\n",
				leader[0][0], leader[0][1], leader[1][0], leader[1][1])
		}
		fmt.Fprintf(&b, "<text x=\"%g\" y=\"%g\" class=\"relationship-label\">%s</text></g>\n", scene.LabelPosition[0], scene.LabelPosition[1], html.EscapeString(label))
	}
	b.WriteString("</svg>\n")
	return b.Bytes(), edges, nil
}

func inLockedInterior(parents map[string]string, locked map[string]bool, from, to string) bool {
	fromParents := map[string]bool{}
	for key := parents[from]; key != ""; key = parents[key] {
		if locked[key] {
			fromParents[key] = true
		}
	}
	for key := parents[to]; key != ""; key = parents[key] {
		if fromParents[key] {
			return true
		}
	}
	return false
}

func connectorLabelLeader(points [][2]float64, position [2]float64, label string) *[2][2]float64 {
	width := 12 + presentationTextWidth(label)
	center := [2]float64{position[0], position[1] - 3.5}
	best := math.Inf(1)
	var dx, dy float64
	for i, end := range points[1:] {
		start := points[i]
		x, y := end[0]-start[0], end[1]-start[1]
		length := x*x + y*y
		if length == 0 {
			continue
		}
		t := max(0, min(1, ((center[0]-start[0])*x+(center[1]-start[1])*y)/length))
		u, v := start[0]+x*t-center[0], start[1]+y*t-center[1]
		if distance := math.Hypot(u, v); distance < best {
			best, dx, dy = distance, u, v
		}
	}
	scale := max(math.Abs(dx)/(width/2), math.Abs(dy)/8.5)
	if scale <= 1 {
		return nil
	}
	return &[2][2]float64{{center[0] + dx, center[1] + dy}, {center[0] + dx/scale, center[1] + dy/scale}}
}

// Saved routes govern placement, but only the native endpoint determines the
// port. Keep the stored bends and join them from the actual boundary symbol.
func relationshipAttachments(e *sysml.Element) (source, target string) {
	source, target = e.SourceID, e.TargetID
	if e.SourcePortID != "" {
		source = e.SourcePortID
	}
	if e.TargetPortID != "" {
		target = e.TargetPortID
	}
	return source, target
}

func attachesDiagramPort(nodeID string, diagramIDs []string, portAlias string) bool {
	return len(diagramIDs) == 0 || nodeID == diagramIDs[0] || portAlias != "" && nodeID == portAlias
}

// Native endpoint IDs run from the exact occurrence out through its owners.
func visibleEndpointCard(key, nodeID string, diagramIDs []string, cardKeys map[string]string) string {
	selected := slices.Index(diagramIDs, nodeID)
	if selected >= 0 {
		for _, id := range diagramIDs[:selected] {
			if card := cardKeys[id]; card != "" {
				return card
			}
		}
	}
	return key
}

// Keep the saved bends when they can reach the displayed terminals. Otherwise
// seed automatic routing from valid terminal positions without modifying the view.
func projectSavedTerminals(view View, edge Edge, scene SceneEdge, relation *sysml.Element, from, to SceneNode, obstacles []routeObstacle, fromPort, toPort bool) []routePoint {
	sourceID, targetID := relationshipAttachments(relation)
	sourceY, _ := retargetPort(from, sourceID)
	targetY, _ := retargetPort(to, targetID)
	adjustFrom := scene.From != edge.From || fromPort
	adjustTo := scene.To != edge.To || toPort
	points := slices.Clone(edge.Points)
	if (!adjustFrom || reattachTerminal(points, from, sourceY, fromPort)) &&
		(!adjustTo || reattachTerminalReversed(points, to, targetY, toPort)) {
		points = compactSavedRoute(points)
		if retargetRouteClear(view, scene, points, from, to, fromPort, toPort, obstacles) {
			return points
		}
	}
	start, end := edge.Points[0], edge.Points[len(edge.Points)-1]
	if adjustFrom {
		start = retargetAnchor(from, to, sourceY, fromPort)
	}
	if adjustTo {
		end = retargetAnchor(to, from, targetY, toPort)
	}
	return []routePoint{start, end}
}

func attachPort(points [][2]float64, node SceneNode, portID string, leftBound, rightBound float64, clear func(a, b [2]float64) bool) ([][2]float64, bool) {
	for _, port := range node.Ports {
		if port.ID != portID {
			continue
		}
		original := points[0]
		left := node.X
		right := node.X + node.Width
		x, stub := left, max(leftBound, left-8)
		if original[0] > (left+right)/2 || original[0] == (left+right)/2 && points[1][0] >= original[0] {
			x, stub = right, min(rightBound, right+8)
		}
		anchor := [2]float64{x, node.Y + port.Y}
		if anchor == original {
			return points, true
		}
		next := points[1]
		outward := next[1] == original[1] && (stub < x && next[0] <= stub || stub > x && next[0] >= stub)
		// Keep a route's established lane instead of putting every port
		// correction on the same short vertical track beside the card.
		if outward && original[0] == x && len(points) > 2 && points[2][0] == next[0] &&
			clear([2]float64{x, original[1]}, [2]float64{next[0], anchor[1]}) {
			points[0], points[1] = anchor, [2]float64{next[0], anchor[1]}
			return slices.Compact(points), true
		}
		join := [2]float64{stub, original[1]}
		first := [][2]float64{anchor, {stub, anchor[1]}, join}
		if outward {
			points = points[1:]
		}
		return slices.Compact(append(first, points...)), true
	}
	return points, false
}

// A route imported from an older layout may run down the border of the target.
// Shift the last approach outside the card so its marker points into the card.
func attachApproach(points [][2]float64, node SceneNode, view View) [][2]float64 {
	if len(points) < 2 {
		return points
	}
	a, b := points[0], points[1]
	x, y := view.origin()
	left, right := node.X, node.X+node.Width
	top, bottom := node.Y, node.Y+node.Height
	on := func(a, b float64) bool { return math.Abs(a-b) < .01 }
	var offset [2]float64
	switch {
	case on(a[0], left) && on(a[0], b[0]) && !on(a[1], b[1]):
		offset[0] = -min(12, a[0]-x)
	case on(a[0], right) && on(a[0], b[0]) && !on(a[1], b[1]):
		offset[0] = min(12, x+view.Width-a[0])
	case on(a[1], top) && on(a[1], b[1]) && !on(a[0], b[0]):
		offset[1] = -min(12, a[1]-y)
	case on(a[1], bottom) && on(a[1], b[1]) && !on(a[0], b[0]):
		offset[1] = min(12, y+view.Height-a[1])
	default:
		return points
	}
	if offset == [2]float64{} {
		return points
	}
	stub := [2]float64{a[0] + offset[0], a[1] + offset[1]}
	join := [2]float64{b[0] + offset[0], b[1] + offset[1]}
	// When the old path already leaves the edge at the bend, start the
	// parallel portion there instead of doubling back across that bend.
	if len(points) > 2 {
		c := points[2]
		if offset[0] != 0 && on(c[1], join[1]) && (c[0]-join[0])*offset[0] >= 0 ||
			offset[1] != 0 && on(c[0], join[0]) && (c[1]-join[1])*offset[1] >= 0 {
			return slices.Compact(append([][2]float64{a, stub, join}, points[2:]...))
		}
	}
	return slices.Compact(append([][2]float64{a, stub, join}, points[1:]...))
}
