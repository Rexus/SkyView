package views

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
)

func TestInheritedDependencyScenePreservesUsageEndpoints(t *testing.T) {
	files := map[string]string{}
	for _, file := range []string{"Definitions.sysml", "Example.sysml"} {
		source, err := os.ReadFile("../sysml/testdata/qualified-references/" + file)
		if err != nil {
			t.Fatal(err)
		}
		files[file] = string(source)
	}
	source := files["Example.sysml"]
	model := sysml.ParseProject("Example.sysml", source, files)
	const left, right = "Example::left", "Example::right"
	const dependency = "Example::inheritedUse"
	view := View{ID: "example", Title: "Example", Owner: ".", Subject: "Example", Presentation: true, Width: 620, Height: 260,
		Nodes: []Node{
			{Element: left, X: 40, Y: 80, Width: 200, Height: 100},
			{Element: right, X: 380, Y: 80, Width: 200, Height: 100},
		},
		Edges: []Edge{{Element: dependency, From: left, To: right, Points: [][2]float64{{240, 130}, {380, 130}}, Label: [2]float64{310, 120}}},
	}
	scene, err := BuildModelScene(source, view, model)
	if err != nil {
		t.Fatal(err)
	}
	edge := scene.Edges[0]
	if edge.ElementID != dependency || edge.From != left || edge.To != right ||
		!strings.Contains(edge.SVG, `data-kind="dependency"`) || !strings.Contains(edge.SVG, "--dependency-end:url(#dependency)") {
		t.Fatalf("relationship lost context or direction: %+v", edge)
	}
	exported, err := RenderModel(source, view, model)
	if err != nil || !bytes.Equal(exported, []byte(scene.SVG)) {
		t.Fatalf("SVG export differs from the interactive scene: %v", err)
	}
	view.Edges[0].From, view.Edges[0].To = right, left
	if _, err := BuildModelScene(source, view, model); err == nil || !strings.Contains(err.Error(), "endpoints differ") {
		t.Fatalf("saved view accepted reversed contextual endpoints: %v", err)
	}
}

func TestInheritedConnectionPreservesLegacyDeclarationAndPort(t *testing.T) {
	const source = `package Demo {
    port def Link;
    part def Adapter { port p : Link; }
    part def Base { part <'N'> nic : Adapter; }
    part def Prepared specializes Base {
        ref part <'V'> network : Adapter;
        connection <'C'> attach connect nic.p to network.p;
    }
}
`
	const path = "Demo.sysml"
	parse := func(text string) *sysml.Model {
		return sysml.ParseProject(path, text, map[string]string{path: text})
	}
	selectElement := func(t *testing.T, model *sysml.Model, key string) *sysml.Element {
		t.Helper()
		element, err := model.Select(key)
		if err != nil {
			t.Fatal(err)
		}
		return element
	}
	view := func(relationship, from, to string) View {
		return View{ID: "test", Title: "test", Owner: ".", Subject: "Demo", Presentation: true, Width: 710, Height: 280,
			Nodes: []Node{{Element: from, X: 20, Y: 50, Width: 170, Height: 150}, {Element: to, X: 510, Y: 50, Width: 170, Height: 150}},
			Edges: []Edge{{Element: relationship, From: from, To: to, Points: [][2]float64{{190, 125}, {510, 125}}, Label: [2]float64{350, 100}}},
		}
	}
	assertNamedPorts := func(t *testing.T, text string, model *sysml.Model, layout View) {
		t.Helper()
		scene, err := BuildModelScene(text, layout, model)
		if err != nil {
			t.Fatal(err)
		}
		edge := scene.Edges[0]
		original := layout.Edges[0]
		if edge.From != original.From || edge.To != original.To || edge.Label != "attach" || edge.Unrouted || len(edge.Points) < 2 {
			t.Fatalf("connector did not render its named endpoints: %+v", edge)
		}
		for i, point := range [2][2]float64{edge.Points[0], edge.Points[len(edge.Points)-1]} {
			node := scene.Nodes[i]
			x := node.X
			if i == 0 {
				x += node.Width
			}
			if !slices.ContainsFunc(node.Ports, func(port ScenePort) bool {
				return port.ID == "Demo::Adapter::p" && point == [2]float64{x, node.Y + port.Y}
			}) {
				t.Fatalf("connector terminal %v does not meet the native port on %s", point, node.Key)
			}
		}
	}
	assertRefused := func(t *testing.T, text string, model *sysml.Model, layout View) {
		t.Helper()
		if _, err := BuildModelScene(text, layout, model); err == nil || !strings.Contains(err.Error(), "endpoints differ") {
			t.Fatalf("incorrect connector endpoints were not refused: %v", err)
		}
	}
	for _, spelling := range []string{"nic.p", "Base::nic.p"} {
		t.Run(spelling, func(t *testing.T) {
			text := strings.Replace(source, "connect nic.p to", "connect "+spelling+" to", 1)
			model := parse(text)
			assertNamedPorts(t, text, model, view("C", "N", "V"))
			assertRefused(t, text, model, view("C", "V", "N"))
			if spelling == "nic.p" {
				nic := selectElement(t, model, "Demo::Prepared::nic")
				relation := selectElement(t, model, "C")
				if !slices.Equal(relation.SourceDiagramIDs, []string{nic.ID, nic.DeclarationID}) {
					t.Fatalf("expected the occurrence to remain preferred over its declaration: %v", relation.SourceDiagramIDs)
				}
				assertNamedPorts(t, text, model, view("C", nic.ID, "V"))
			}
		})
	}
	t.Run("rebound relationship retains only its selected usage", func(t *testing.T) {
		text := strings.TrimSuffix(source, "}\n") + "    part primary : Prepared;\n    part secondary : Prepared;\n}\n"
		model := parse(text)
		relation := selectElement(t, model, "Demo::primary::attach")
		primary := selectElement(t, model, "Demo::primary::nic")
		secondary := selectElement(t, model, "Demo::secondary::nic")
		network := selectElement(t, model, "Demo::primary::network")
		if primary.DeclarationID == "" || primary.DeclarationID != secondary.DeclarationID || relation.SourceDiagramPortAlias != "" {
			t.Fatalf("occurrence control lost the shared declaration or acquired a declaration port alias: %+v", relation)
		}
		assertNamedPorts(t, text, model, view(relation.ID, primary.ID, network.ID))
		assertRefused(t, text, model, view(relation.ID, "N", network.ID))
		assertRefused(t, text, model, view(relation.ID, secondary.ID, network.ID))
	})
}

func TestInteractiveSceneAndExportShareDrawing(t *testing.T) {
	c := presentationFixture()
	raw, _ := json.Marshal(c)
	p, _ := Parse(raw)
	v := p.Views[0]
	scene, err := BuildScene(presentationSource, v)
	if err != nil {
		t.Fatal(err)
	}
	exported, err := Render(presentationSource, v)
	if err != nil || !bytes.Equal(exported, []byte(scene.SVG)) {
		t.Fatal("interactive/export disagreement", err)
	}
	if !bytes.Contains(exported, []byte(RelationshipCSS())) || !strings.Contains(scene.Edges[0].SVG, "relationship-line") {
		t.Fatal("export does not use the shared relationship stylesheet")
	}
	_, groups, err := drawingGroups(exported)
	if err != nil {
		t.Fatal(err)
	}
	m := sysml.Parse(presentationSource)
	if len(scene.Nodes) != 5 || len(scene.Edges) != 1 {
		t.Fatal("missing interactive objects")
	}
	for _, n := range scene.Nodes {
		kind := "model:"
		if n.Annotation {
			kind = "boundary:"
			if n.ElementID != "" {
				t.Fatal("annotation acquired native identity")
			}
		} else {
			e, _ := m.Select(n.Key)
			if e.ID != n.ElementID {
				t.Fatal("wrong native identity")
			}
		}
		if !strings.Contains(n.SVG, groups[kind+n.Key]) {
			t.Fatal("glyph differs from export")
		}
	}
	if !strings.Contains(scene.Edges[0].SVG, `data-kind="flow"`) {
		t.Fatal("lost native relation kind")
	}
	if len(scene.Nodes[2].Ports) != 1 {
		t.Fatal("native port handles missing")
	}
}
func TestDetailedNativeNodeIsSharedWithSavedView(t *testing.T) {
	defaults := DetailedNodes(presentationSource)
	m := sysml.Parse(presentationSource)
	a, _ := m.Select("A")
	glyph := defaults[a.ID]
	if len(glyph.Ports) != 1 || !strings.Contains(glyph.SVG, "io : Transfer") {
		t.Fatal("missing native compartment")
	}
	c := Config{Version: 2, Styles: map[string]Style{"legacy": {Fill: "#ff0000"}}, Views: []View{{
		ID: "comparison", Title: "Comparison", Owner: ".", Subject: "A", Width: 500, Height: 300, Presentation: true,
		Nodes: []Node{{Element: "A", X: 30, Y: 40, Width: glyph.Width, Height: glyph.Height, Style: "legacy"}},
	}}}

	raw, _ := json.Marshal(c)
	p, _ := Parse(raw)
	scene, err := BuildScene(presentationSource, p.Views[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(scene.SVG, glyph.SVG) {
		t.Fatal("saved view used another native node template")
	}
	if strings.Contains(scene.SVG, "#ff0000") {
		t.Fatal("legacy view style bypassed the native palette")
	}
	if strings.Contains(glyph.SVG, "<script>") {
		t.Fatal("unsafe glyph")
	}
}
func TestSceneRejectsReversedRelationship(t *testing.T) {
	c := presentationFixture()
	raw, _ := json.Marshal(c)
	p, _ := Parse(raw)
	p.Views[0].Edges[0].From = "B"
	if _, err := BuildScene(presentationSource, p.Views[0]); err == nil {
		t.Fatal("scene bypassed source relationship validation")
	}
}

func TestSavedConnectionsMeetTheNativePort(t *testing.T) {
	source := strings.Replace(presentationSource, "port io : Transfer;", "port io : Transfer; port feedback : Transfer;", 1)
	source = strings.Replace(source, "flow <'FLOW'>", "connection wiring connect a.feedback to b.io; flow <'FLOW'>", 1)
	config := presentationFixture()
	v := config.Views[0]
	v.Styles = config.Styles
	v.Edges[0].Element = "System::system::wiring"
	v.Nodes[0].Height = 130 // The second labelled port needs its own row.
	original := v.Edges[0].Points[0]
	scene, err := BuildScene(source, v)
	if err != nil {
		t.Fatal(err)
	}
	edge := scene.Edges[0]
	if edge.Label != "wiring" || !strings.Contains(edge.SVG, `data-kind="connection"`) || strings.Contains(edge.SVG, `marker-end=`) {
		t.Fatalf("ordinary connection drew as a flow: %s", edge.SVG)
	}
	var sourcePort, targetPort float64
	for _, node := range scene.Nodes {
		for _, port := range node.Ports {
			if node.Key == "A" && port.Name == "feedback" {
				sourcePort = node.Y + port.Y
			}
			if node.Key == "B" && port.Name == "io" {
				targetPort = node.Y + port.Y
			}
		}
	}
	first, last := edge.Points[0], edge.Points[len(edge.Points)-1]
	if first != [2]float64{270, sourcePort} || last != [2]float64{430, targetPort} || first == original {
		t.Fatalf("wrong native port anchors: %v to %v, expected %g to %g", first, last, sourcePort, targetPort)
	}
	for i := 1; i < len(edge.Points); i++ {
		a, b := edge.Points[i-1], edge.Points[i]
		if a[0] != b[0] && a[1] != b[1] {
			t.Fatalf("non-orthogonal port path: %v", edge.Points)
		}
	}
	if v.Edges[0].Points[0] != original {
		t.Fatal("rendering changed the stored layout")
	}
	exported, err := Render(source, v)
	if err != nil || string(exported) != scene.SVG {
		t.Fatal("browser and exported routes differ", err)
	}
}

func TestSavedSharedPortUsesNativeRowsForTheFan(t *testing.T) {
	source := strings.Replace(presentationSource, "part def Component", `part def Sender {
		port upper : Transfer;
		port middle : Transfer;
		port lower : Transfer;
	}
	part def Component`, 1)
	source = strings.Replace(source, "a : Component", "a : Sender", 1)
	source = strings.Replace(source, "flow <'FLOW'> transfer from a.io.value to b.io.value;", `connection high connect a.upper to b.io;
		connection mid connect a.middle to b.io;
		connection low connect a.lower to b.io;`, 1)
	config := presentationFixture()
	view := config.Views[0]
	view.Styles = config.Styles
	view.Nodes = view.Nodes[:2]
	view.Nodes[0].Height = 170
	parse := sysml.Parse(source)
	portRow := func(node Node, name string) float64 {
		t.Helper()
		element, err := parse.Select(node.Element)
		if err != nil {
			t.Fatal(err)
		}
		for _, port := range savedNativeNode(parse, element, view, node).Ports {
			if port.Name == name {
				return node.Y + port.Y
			}
		}
		t.Fatalf("missing visible port %s.%s", node.Element, name)
		return 0
	}
	targetY := portRow(view.Nodes[0], "lower")
	view.Nodes[1].Y += targetY - portRow(view.Nodes[1], "io")
	// Simulate the older generic routes which needed a correction at each card.
	view.Edges = nil
	for i, name := range []string{"high", "mid", "low"} {
		y := targetY - float64(5+i*8)
		view.Edges = append(view.Edges, Edge{Element: "System::system::" + name, From: "A", To: "B",
			Points: [][2]float64{{270, y}, {355, y}, {355, y + 4}, {430, y + 4}}, Label: [2]float64{360, y - 20}})
	}
	before, _ := json.Marshal(view.Edges)
	scene, err := BuildScene(source, view)
	if err != nil {
		t.Fatal(err)
	}
	for i, port := range []string{"upper", "middle", "lower"} {
		edge := scene.Edges[i]
		fromY := portRow(view.Nodes[0], port)
		want := [][2]float64{{270, fromY}, {430, targetY}}
		if fromY != targetY {
			want = [][2]float64{{270, fromY}, {394, fromY}, {422, targetY}, {430, targetY}}
		}
		if !slices.Equal(edge.Points, want) || len(edge.EditPoints) < 2 {
			t.Fatalf("%s route: %v, wanted %v, editing path %v", port, edge.Points, want, edge.EditPoints)
		}
		for i, b := range edge.EditPoints[1:] {
			a := edge.EditPoints[i]
			if a[0] != b[0] && a[1] != b[1] {
				t.Fatalf("editing path must stay orthogonal: %v", edge.EditPoints)
			}
		}
	}
	after, _ := json.Marshal(view.Edges)
	exported, err := Render(source, view)
	if err != nil || string(exported) != scene.SVG || !bytes.Equal(before, after) {
		t.Fatalf("fanning changed stored routes or rendered differently in SVG: %v", err)
	}
	view.Edges[0].RouteMoved = true
	manual, err := BuildScene(source, view)
	if err != nil || manual.Edges[0].EditPoints != nil || slices.Equal(manual.Edges[0].Points, scene.Edges[0].Points) {
		t.Fatalf("fan changed a manually routed connector: %v", err)
	}
}

func TestSavedDistinctPortsKeepTheirSeparateBendLanes(t *testing.T) {
	source := strings.Replace(presentationSource, "port io : Transfer;", "port io : Transfer; port feedback : Transfer;", 1)
	source = strings.Replace(source, "flow <'FLOW'> transfer from a.io.value to b.io.value;", `connection send connect a.io to b.io;
		connection reply connect a.feedback to b.feedback;`, 1)
	view := View{ID: "design", Title: "Design", Owner: "subsystem", Subject: "SYS", Presentation: true, Width: 600, Height: 500,
		Nodes: []Node{{Element: "A", X: 150, Y: 90, Width: 200, Height: 140}, {Element: "B", X: 150, Y: 300, Width: 200, Height: 140}},
		Edges: []Edge{
			{Element: "System::system::send", From: "A", To: "B", Points: [][2]float64{{350, 205}, {372, 205}, {372, 410}, {350, 410}}, Label: [2]float64{365, 235}},
			{Element: "System::system::reply", From: "A", To: "B", Points: [][2]float64{{350, 219}, {390, 219}, {390, 424}, {350, 424}}, Label: [2]float64{410, 260}},
		},
	}
	scene, err := BuildScene(source, view)
	if err != nil {
		t.Fatal(err)
	}
	for i, edge := range scene.Edges {
		a, b := scene.Nodes[0], scene.Nodes[1]
		x := view.Edges[i].Points[1][0]
		start, finish := a.Y+a.Ports[i].Y, b.Y+b.Ports[i].Y
		want := [][2]float64{{350, start}, {x, start}, {x, finish}, {350, finish}}
		if !slices.Equal(want, edge.Points) || !strings.Contains(edge.SVG, fmt.Sprintf("%g,%g %g,%g ", x, start, x, finish)) {
			t.Fatalf("lane lost at the native ports: %v, wanted %v", edge.Points, want)
		}
	}

	// Older views can save two independent ports only a couple of units
	// apart. Reserve the manual connector before repairing the automatic one.
	view.Edges[1].RouteMoved = true
	for i := 1; i < 3; i++ {
		view.Edges[0].Points[i][0] = 388
	}
	stored := slices.Clone(view.Edges[0].Points)
	manualView := view
	manualView.Edges = view.Edges[1:]
	manualOnly, err := BuildScene(source, manualView)
	if err != nil {
		t.Fatal(err)
	}
	overlapping, err := BuildScene(source, view)
	if err != nil {
		t.Fatal(err)
	}
	first, manual := overlapping.Edges[0], overlapping.Edges[1]
	occupied := reserveSavedTrack(manual.Points, nil, true, true)
	if first.Unrouted || len(first.Points) != 4 ||
		savedRouteCrowding(first.Points, occupied, true, true) != (routeCrowding{}) ||
		!clearSavedRoute(first.Points, savedObstacles(view, viewParentIndex(view), first), first) ||
		first.Points[0][1] != scene.Edges[0].Points[0][1] ||
		first.Points[len(first.Points)-1][1] != scene.Edges[0].Points[3][1] {
		t.Fatalf("ports should have separate clear lanes with just two bends: %v and %v", first.Points, manual.Points)
	}
	if !slices.Equal(manual.Points, manualOnly.Edges[0].Points) ||
		!slices.Equal(view.Edges[0].Points, stored) {
		t.Fatalf("repair changed the manual trunk or the stored edge: %v and %v", manual.Points, view.Edges[0].Points)
	}
}

func TestSavedAutomaticDetourStraightensWithoutMovingLockedOrManualRoutes(t *testing.T) {
	source := strings.Replace(presentationSource, "flow <'FLOW'> transfer from a.io.value to b.io.value;", "dependency <'FLOW'> trace from a to b;", 1)
	config := presentationFixture()
	view := config.Views[0]
	view.Styles = config.Styles
	edge := &view.Edges[0]
	stored := [][2]float64{{270, 180}, {290, 180}, {290, 150}, {410, 150}, {410, 180}, {430, 180}}
	edge.Points = stored
	for _, mode := range []string{"automatic", "locked", "manual"} {
		view.Boundaries[0].Layout = &Arrangement{PositionLocked: mode == "locked"}
		edge.RouteMoved = mode == "manual"
		scene, err := BuildScene(source, view)
		if err != nil {
			t.Fatal(err)
		}
		want := stored
		if mode == "automatic" {
			want = [][2]float64{stored[0], stored[len(stored)-1]}
		}
		if !slices.Equal(scene.Edges[0].Points, want) {
			t.Fatalf("%s route: %v, want %v", mode, scene.Edges[0].Points, want)
		}
		svg, err := Render(source, view)
		if err != nil || string(svg) != scene.SVG {
			t.Fatalf("%s preview and export differ: %v", mode, err)
		}
	}
}

func TestSceneAndSVGAcceptSignedCanvasPastTenThousand(t *testing.T) {
	cfg := presentationFixture()
	v := &cfg.Views[0]
	dx, dy := float64(-18000), float64(-15000)
	v.Origin = &[2]float64{dx, dy}
	v.Width += -dx
	v.Height += -dy
	for i := range v.Nodes {
		v.Nodes[i].X += dx
		v.Nodes[i].Y += dy
	}
	for i := range v.Boundaries {
		v.Boundaries[i].X += dx
		v.Boundaries[i].Y += dy
	}
	for i := range v.Edges {
		e := &v.Edges[i]
		e.Label[0] += dx
		e.Label[1] += dy
		for j := range e.Points {
			e.Points[j][0] += dx
			e.Points[j][1] += dy
		}
	}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	reopened, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	scene, err := BuildScene(presentationSource, reopened.Views[0])
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(scene.SVG, `viewBox="-18000 -15000 18800 15500"`) {
		t.Fatal("SVG bounds do not match the signed coordinate space")
	}
	for _, node := range scene.Nodes {
		if node.X >= 0 || node.Y >= 0 {
			t.Fatalf("expected signed positions, got %g, %g", node.X, node.Y)
		}
	}
}

func TestMovedConnectorLabelRoundTripsAndUsesTheRenderedPath(t *testing.T) {
	cfg := presentationFixture()
	cfg.Views[0].Edges[0].LabelMoved = true
	cfg.Views[0].Edges[0].Label = [2]float64{350, 225}
	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	v := parsed.Views[0]
	if !v.Edges[0].LabelMoved {
		t.Fatal("layout lost the manual label flag")
	}
	scene, err := BuildScene(presentationSource, v)
	if err != nil {
		t.Fatal(err)
	}
	leader := scene.Edges[0].LabelLeader
	// The native flow attaches to the two port symbols. The label leader
	// follows the rendered flow rather than the stored y=180 center line.
	if leader == nil || (*leader)[0] != [2]float64{350, 214} ||
		!strings.Contains(scene.Edges[0].SVG, `class="relationship-label-leader"`) {
		t.Fatalf("label did not lead back to the rendered connector: %v", leader)
	}
	svg, err := Render(presentationSource, v)
	if err != nil || string(svg) != scene.SVG {
		t.Fatal("SVG and preview use different drawings", err)
	}
}

func TestSavedDependencyArrowApproachesTheCardPerpendicularly(t *testing.T) {
	source := strings.Replace(presentationSource, "flow <'FLOW'> transfer from a.io.value to b.io.value;", "dependency <'FLOW'> trace from a to b;", 1)
	config := presentationFixture()
	view := config.Views[0]
	view.Styles = config.Styles
	edge := &view.Edges[0]
	edge.Points = [][2]float64{{270, 180}, {430, 180}, {430, 265}}
	scene, err := BuildScene(source, view)
	if err != nil {
		t.Fatal(err)
	}
	points := scene.Edges[0].Points
	if points[len(points)-1] != [2]float64{430, 265} || points[len(points)-2] != [2]float64{418, 265} {
		t.Fatalf("expected the marker to enter from the left: %v", points)
	}
	if edge.Points[len(edge.Points)-2] != [2]float64{430, 180} {
		t.Fatal("rendering changed the stored layout")
	}
	export, err := Render(source, view)
	if err != nil || string(export) != scene.SVG {
		t.Fatalf("browser and export differ: %v", err)
	}
}

func TestSavedConnectorRepairsBlockedPortRoute(t *testing.T) {
	source := strings.Replace(presentationSource, "  flow", "  part <'C'> blocker : Component;\n  flow", 1)
	config := presentationFixture()
	view := config.Views[0]
	view.Styles = config.Styles
	view.Nodes = append(view.Nodes, Node{Element: "C", Parent: "zone", X: 305, Y: 150, Width: 85, Height: 130})
	view.Edges[0].LabelMoved = true
	view.Edges[0].Label = [2]float64{350, 225}
	before := slices.Clone(view.Edges[0].Points)
	scene, err := BuildScene(source, view)
	if err != nil {
		t.Fatal(err)
	}
	edge := scene.Edges[0]
	obstacles := savedObstacles(view, viewParentIndex(view), edge)
	if edge.Unrouted || len(edge.Points) != 6 || !clearSavedRoute(edge.Points, obstacles, edge) {
		t.Fatalf("expected a short orthogonal detour around the blocker: %v", edge.Points)
	}
	if !slices.Equal(view.Edges[0].Points, before) {
		t.Fatal("repair changed the stored connector route")
	}
	middle := connectorMidpoint(edge.Points)
	if edge.LabelPosition != [2]float64{middle[0], middle[1] + 45} || edge.LabelLeader == nil {
		t.Fatalf("label lost its offset during route repair: %v", edge.LabelPosition)
	}
	export, err := Render(source, view)
	if err != nil || string(export) != scene.SVG {
		t.Fatalf("browser and exported routes differ: %v", err)
	}
}
