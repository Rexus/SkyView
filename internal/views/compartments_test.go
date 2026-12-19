package views

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"strings"
	"testing"
)

const savedCompartmentSource = `package Visibility {
    part def System {
        part device {
            doc /* Explicit instructions. */
            attribute primary : ScalarValues::Integer;
            attribute secondary : ScalarValues::Integer;
            attribute tertiary : ScalarValues::Integer;
            attribute quaternary : ScalarValues::Integer;
            part nested {
                doc /* Nested inspection notes. */
            }
        }
        part empty;
    }
}`

func savedCompartmentFixture(useView, useCard string, width, height int, nested bool) []byte {
	child := ""
	if nested {
		child = `,{"element":"Visibility::System::device::nested","x":60,"y":112,"width":112,"height":48,"parent":"Visibility::System::device"}`
	}
	return []byte(fmt.Sprintf(`{"version":2,"views":[
  {"id":"visibility","title":"Visibility","owner":".","subject":"Visibility::System","width":800,"height":500,"presentation":true%s,
   "nodes":[{"element":"Visibility::System::device","x":30,"y":50,"width":%d,"height":%d,"detail":true%s}%s,
            {"element":"Visibility::System::empty","x":400,"y":50,"width":90,"height":55,"detail":false}],
   "edges":[]}]}`, useView, width, height, useCard, child))
}

func renderSavedCompartmentFixture(raw []byte) (SceneNode, error) {
	config, err := Parse(raw)
	if err != nil {
		return SceneNode{}, err
	}
	scene, err := BuildScene(savedCompartmentSource, config.Views[0])
	if err != nil {
		return SceneNode{}, err
	}
	return scene.Nodes[0], nil
}

func TestSavedCompartmentShowReservesSpaceAgainstAutomaticRows(t *testing.T) {
	const doc = "Explicit instructions."
	auto, err := renderSavedCompartmentFixture(savedCompartmentFixture("", "", 230, 129, false))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(auto.SVG, "primary") || strings.Contains(auto.SVG, doc) {
		t.Fatal("legacy automatic rendering did not use the available rows for attributes")
	}
	explicit, err := renderSavedCompartmentFixture(savedCompartmentFixture("", `,"compartments":{"documentation":"show"}`, 230, 129, false))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(explicit.SVG, doc) || explicit.Width != auto.Width || explicit.Height != auto.Height {
		t.Fatal("automatic rows hid explicit documentation or altered the card geometry")
	}
}

func TestSavedCompactCardKeepsPortsAlignedWithTheirLabels(t *testing.T) {
	const source = `package Wiring {
    port def Signal;
    part rig {
        part hub {
            attribute primary : ScalarValues::Integer;
            attribute secondary : ScalarValues::Integer;
            attribute tertiary : ScalarValues::Integer;
            port signalA : Signal;
            port signalB : Signal;
            port signalC : Signal;
            port signalD : Signal;
            port signalE : Signal;
            port signalF : Signal;
            port signalG : Signal;
        }
        part receiver { port input : Signal; }
        connection wire connect hub.signalG to receiver.input;
    }
}`
	const hub, receiver = "Wiring::rig::hub", "Wiring::rig::receiver"
	const compactHeight = 88
	view := View{ID: "wiring", Title: "Wiring", Owner: ".", Subject: "Wiring::rig", Width: 700, Height: 420, Presentation: true,
		Nodes: []Node{{Element: hub, X: 40, Y: 40, Width: 160, Height: compactHeight},
			{Element: receiver, X: 440, Y: 40, Width: 160, Height: 120}},
		Edges: []Edge{{Element: "Wiring::rig::wire", From: hub, To: receiver,
			Points: [][2]float64{{200, 74}, {440, 74}}, Label: [2]float64{320, 70}}},
	}
	assertRows := func(card SceneNode) {
		t.Helper()
		var glyph struct {
			Labels []struct {
				ID       string  `xml:"data-diagram-port,attr"`
				Baseline float64 `xml:"y,attr"`
				FontSize float64 `xml:"font-size,attr"`
				Text     string  `xml:",chardata"`
			} `xml:"g>g>svg>text"`
			Markers []struct {
				ID     string  `xml:"data-diagram-port,attr"`
				Y      float64 `xml:"y,attr"`
				Height float64 `xml:"height,attr"`
			} `xml:"g>g>svg>rect"`
		}
		if err := xml.Unmarshal([]byte(card.SVG), &glyph); err != nil {
			t.Fatal(err)
		}
		if labels := strings.Count(card.SVG, `data-diagram-port=`); labels != 3*len(card.Ports) {
			t.Errorf("drawing needs exactly one label and two markers per visible port, got %d references for %d ports", labels, len(card.Ports))
		}
		for i, port := range card.Ports {
			if port.Y < 5 || port.Y+5 > card.Height || i > 0 && port.Y-card.Ports[i-1].Y < 12 {
				t.Errorf("adjacent port rows need clearance inside the card: %+v", card.Ports)
			}
			labels, markers := 0, 0
			for _, label := range glyph.Labels {
				if label.ID == port.ID {
					labels++
					if !strings.HasPrefix(label.Text, port.Name+" : ") || port.Y < label.Baseline-label.FontSize || port.Y > label.Baseline {
						t.Errorf("port %s at y=%g misses its label row %+v", port.Name, port.Y, label)
					}
				}
			}
			for _, marker := range glyph.Markers {
				if marker.ID == port.ID {
					markers++
					if marker.Y+marker.Height/2 != port.Y {
						t.Errorf("port %s at y=%g misses its marker %+v", port.Name, port.Y, marker)
					}
				}
			}
			if labels != 1 || markers != 2 {
				t.Errorf("port %s needs one text label and two side markers, got %d and %d", port.Name, labels, markers)
			}
		}
	}
	compact, err := BuildScene(source, view)
	if err != nil {
		t.Fatal(err)
	}
	card := compact.Nodes[0]
	if card.Height != compactHeight || view.Nodes[0].Height != compactHeight || len(card.Ports) == 0 || len(card.Ports) >= 7 {
		t.Fatalf("legacy geometry should keep only the visible port rows: height=%g ports=%+v", card.Height, card.Ports)
	}
	assertRows(card)
	if !strings.Contains(strings.Join(compact.Diagnostics, "\n"), "ports on") {
		t.Fatal("an undersized saved card should explain why some port rows are missing")
	}
	if edge := compact.Edges[0]; !edge.SourcePort || !strings.Contains(edge.Label, "hub.signalG") {
		t.Fatalf("the clipped port lost its native connector endpoint: %+v", edge)
	}
	if card.PortMinHeight <= compactHeight {
		t.Fatalf("seven ports need a higher resize limit than %d, got %g", compactHeight, card.PortMinHeight)
	}
	explicit := view
	explicit.Nodes = append([]Node(nil), view.Nodes...)
	explicit.Nodes[0].Height = 110
	explicit.Nodes[0].Compartments = Compartments{"attributes": json.RawMessage(`"show"`)}
	shown, err := BuildScene(source, explicit)
	if err != nil || !strings.Contains(shown.Nodes[0].SVG, "tertiary") {
		t.Fatalf("compact Auto ports should preserve explicitly shown attributes: %v", err)
	}
	view.Nodes[0].Height = card.PortMinHeight
	scene, err := BuildScene(source, view)
	if err != nil {
		t.Fatal(err)
	}
	card = scene.Nodes[0]
	if len(card.Ports) != 7 {
		t.Fatalf("the minimum height must fit all seven port rows, got %+v at height %g", card.Ports, card.Height)
	}
	if strings.Contains(strings.Join(scene.Diagnostics, "\n"), "ports on") {
		t.Fatal("a card with all port rows should clear its sizing diagnostic")
	}
	assertRows(card)
	edge := scene.Edges[0]
	last := card.Ports[len(card.Ports)-1]
	if last.Name != "signalG" || edge.Unrouted || len(edge.Points) < 2 || edge.Points[0] != [2]float64{card.X + card.Width, card.Y + last.Y} {
		t.Fatalf("the connector did not start at the last port row: port %+v, edge %+v", last, edge)
	}
	exported, err := Render(source, view)
	if err != nil || string(exported) != scene.SVG {
		t.Fatalf("the saved scene and exported port drawing differ: %v", err)
	}

	view.Nodes[0].Height = compactHeight
	view.Nodes[0].Compartments = Compartments{"ports": json.RawMessage(`"hide"`)}
	hidden, err := BuildScene(source, view)
	if err != nil {
		t.Fatal(err)
	}
	if card := hidden.Nodes[0]; card.Height != compactHeight || card.PortMinHeight != 0 || len(card.Ports) != 0 || strings.Contains(card.SVG, `data-diagram-port=`) {
		t.Fatalf("an explicitly hidden port compartment changed compact card geometry: height=%g ports=%+v", card.Height, card.Ports)
	}
	if edge := hidden.Edges[0]; !edge.SourcePort || !strings.Contains(edge.Label, "hub.signalG") {
		t.Fatalf("the hidden port lost its native connector endpoint: %+v", edge)
	}
}

func TestSavedCompartmentValidationNamesTheOption(t *testing.T) {
	const requireDoc = `,"compartments":{"documentation":"show"}`
	cases := []struct {
		name, view, node, field string
		width, height           int
		nested                  bool
	}{
		{"unknown view mode", `,"compartments":{"attributes":"always"}`, "", "compartments.attributes", 230, 225, false},
		{"non-string node mode", "", `,"compartments":{"ports":false}`, "compartments.ports", 230, 225, false},
		{"too narrow", "", requireDoc, "compartments.documentation", 85, 200, false},
		{"too short", "", requireDoc, "compartments.documentation", 230, 60, false},
		{"nested child takes header space", "", requireDoc, "compartments.documentation", 230, 225, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := renderSavedCompartmentFixture(savedCompartmentFixture(tc.view, tc.node, tc.width, tc.height, tc.nested))
			if err == nil || !strings.Contains(err.Error(), tc.field) {
				t.Fatalf("want error for %s, got %v", tc.field, err)
			}
		})
	}
}

func TestSavedCardReportsDefaultSizeAndProtectedHeadingWidth(t *testing.T) {
	const key = "Visibility::System::device"
	config, err := Parse(savedCompartmentFixture("", `,"compartments":{"documentation":"show"}`, 230, 225, true))
	if err != nil {
		t.Fatal(err)
	}
	view := config.Views[0]
	// At the old width, the explicit documentation fits on one line above
	// the child. Narrowing enough to wrap it would exceed the reserved space.
	view.Nodes[1].Y = 132
	scene, err := BuildScene(savedCompartmentSource, view)
	if err != nil {
		t.Fatal(err)
	}
	card := scene.Nodes[0]
	automatic := DetailedNodes(savedCompartmentSource)[key]
	if card.DefaultWidth != automatic.Width || card.DefaultHeight != automatic.Height {
		t.Fatalf("reset dimensions %g×%g differ from natural card %g×%g",
			card.DefaultWidth, card.DefaultHeight, automatic.Width, automatic.Height)
	}
	if card.MinWidth <= minNativeCardWidth || card.MinWidth > card.Width {
		t.Fatalf("nested heading did not constrain width: %+v", card)
	}
	view.Nodes[0].Width = card.MinWidth
	if _, err := BuildScene(savedCompartmentSource, view); err != nil {
		t.Fatalf("reported minimum width should fit: %v", err)
	}
	view.Nodes[0].Width--
	if _, err := BuildScene(savedCompartmentSource, view); err == nil || !strings.Contains(err.Error(), "compartments.documentation") {
		t.Fatalf("narrower width should clip the explicit heading: %v", err)
	}
}

func TestSavedCompartmentMetadataPreservesLegacyDetail(t *testing.T) {
	const options = `,"compartments":{"ports":"show","future":{"mode":"later"}}`
	const node = `,"compartments":{"attributes":"hide","documentation":"auto","future":42}`
	config, err := Parse(savedCompartmentFixture(options, node, 230, 225, false))
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{
		`"detail":true`, `"detail":false`, `"future":{"mode":"later"}`, `"future":42`,
		`"ports":"show"`, `"attributes":"hide"`, `"documentation":"auto"`,
	} {
		if !bytes.Contains(data, []byte(value)) {
			t.Errorf("view lost metadata %s during JSON round trip", value)
		}
	}
	if _, err := BuildScene(savedCompartmentSource, config.Views[0]); err != nil {
		t.Fatalf("future options or a required but empty port compartment blocked rendering: %v", err)
	}

	legacy, err := Parse([]byte(`{"version":1,"views":[
        {"id":"legacy","title":"Legacy","owner":".","subject":"Visibility::System","width":800,"height":500,
         "nodes":[{"element":"Visibility::System::empty","x":400,"y":50,"width":90,"height":55,"detail":false}],"edges":[]}]}`))
	if err != nil {
		t.Fatalf("the version 1 automatic detail flag stopped loading: %v", err)
	}
	data, err = json.Marshal(legacy)
	if err != nil || !bytes.Contains(data, []byte(`"detail":false`)) {
		t.Fatalf("the version 1 automatic detail flag did not round trip: %v", err)
	}
}
