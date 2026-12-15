package views

import (
	"bytes"
	"encoding/json"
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
