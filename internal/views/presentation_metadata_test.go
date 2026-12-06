package views

import (
	"encoding/json"
	"encoding/xml"
	"strings"
	"testing"
)

func TestSavedPresentationMetadataRetainsNativeDrawing(t *testing.T) {
	const labelText = "Brief <tag> & symbol"
	const caption = "Design handoff"
	fixture := presentationFixture()
	view := fixture.Views[0]
	view.Styles = fixture.Styles
	view.Nodes[0].Compartments = Compartments{"ports": json.RawMessage(`"hide"`)}
	baseline, err := BuildScene(presentationSource, view)
	if err != nil {
		t.Fatal(err)
	}
	view.Nodes[0].Shape = "cylinder"
	view.Nodes[0].Labels = []Label{
		{Text: labelText, X: 24, Y: 75},
		{Text: "Review", X: 30, Y: 90, Size: 17},
	}
	view.Nodes[1].Shape = "rectangle"
	view.Nodes[2].Shape = "hexagon"
	view.Edges[0].Caption = caption

	scene, err := BuildScene(presentationSource, view)
	if err != nil {
		t.Fatal(err)
	}
	node := func(key string) SceneNode {
		t.Helper()
		for _, candidate := range scene.Nodes {
			if candidate.Key == key {
				return candidate
			}
		}
		t.Fatalf("missing scene node %q", key)
		return SceneNode{}
	}
	a := node("A")
	if a.ElementID == "" || !strings.Contains(a.SVG, `<rect class="diagram-card-outline"`) || strings.Contains(a.SVG, "<tag>") {
		t.Fatal("presentation label or imported cylinder displaced native notation")
	}
	assertPresentationLabel(t, a.SVG, labelText, "24", "75", "12")
	assertPresentationLabel(t, a.SVG, "Review", "30", "90", "17")
	for _, key := range []string{"B", "DATA"} {
		if glyph := node(key).SVG; !strings.Contains(glyph, `<rect class="diagram-card-outline"`) {
			t.Errorf("effective rectangle card was lost for %s", key)
		}
	}
	for _, fragment := range []string{"<desc", "cylinder", "hexagon"} {
		if !strings.Contains(scene.SVG, fragment) {
			t.Errorf("SVG failed to explain the unsupported shape, missing %q", fragment)
		}
	}
	warnings := strings.Join(scene.Diagnostics, "\n")
	if len(scene.Diagnostics) != 2 || !strings.Contains(warnings, `nodes["A"].shape`) ||
		!strings.Contains(warnings, "cylinder") || !strings.Contains(warnings, `nodes["DATA"].shape`) ||
		!strings.Contains(warnings, "hexagon") {
		t.Errorf("unexpected field diagnostics for imported shapes: %v", scene.Diagnostics)
	}
	if len(baseline.Edges) != 1 || len(scene.Edges) != 1 {
		t.Fatal("presentation metadata changed the visible relationship count")
	}
	before, after := baseline.Edges[0], scene.Edges[0]
	if after.ElementID == "" || after.ElementID != before.ElementID || after.From != before.From || after.To != before.To ||
		!strings.Contains(after.Label, before.Label) || !strings.Contains(after.Label, caption) ||
		!strings.Contains(after.SVG, `data-kind="flow"`) || !strings.Contains(after.SVG, "url(#flow)") {
		t.Fatalf("presentation caption lost the native flow, marker, or hidden-port context: %+v", after)
	}
}

func assertPresentationLabel(t *testing.T, glyph, wantText, x, y, size string) {
	t.Helper()
	decoder := xml.NewDecoder(strings.NewReader(glyph))
	for {
		token, err := decoder.Token()
		if err != nil {
			t.Fatalf("missing valid SVG presentation label %q: %v", wantText, err)
		}
		start, ok := token.(xml.StartElement)
		if !ok || start.Name.Local != "text" {
			continue
		}
		attributes := map[string]string{}
		for _, attr := range start.Attr {
			attributes[attr.Name.Local] = attr.Value
		}
		if attributes["class"] != "diagram-presentation-label" {
			continue
		}
		var gotText string
		if err := decoder.DecodeElement(&gotText, &start); err != nil {
			t.Fatalf("invalid SVG presentation label: %v", err)
		}
		if gotText == wantText {
			if attributes["x"] != x || attributes["y"] != y || attributes["font-size"] != size {
				t.Fatalf("label %q lost its box-relative position or size: %+v", wantText, attributes)
			}
			return
		}
	}
}

func TestSavedPresentationMetadataValidatesFieldValues(t *testing.T) {
	cases := []struct {
		name, field string
		edit        func(*View)
	}{
		{"unknown shape", "shape", func(v *View) { v.Nodes[0].Shape = "triangle" }},
		{"label outside box", "labels[0].x", func(v *View) {
			v.Nodes[0].Labels = []Label{{Text: "Outside", X: v.Nodes[0].Width + 1, Y: 20}}
		}},
		{"label has no drawable area", "labels[0].y", func(v *View) {
			v.Nodes[0].Labels = []Label{{Text: "Below its font baseline", X: 40, Y: 0}}
		}},
		{"invalid font size", "labels[0].size", func(v *View) {
			v.Nodes[0].Labels = []Label{{Text: "Too large", X: 40, Y: 25, Size: 41}}
		}},
		{"invalid label characters", "labels[0].text", func(v *View) {
			v.Nodes[0].Labels = []Label{{Text: "Control\u0001", X: 40, Y: 25}}
		}},
		{"long caption", "caption", func(v *View) { v.Edges[0].Caption = strings.Repeat("x", 201) }},
		{"invalid caption characters", "caption", func(v *View) { v.Edges[0].Caption = "Control\u0001" }},
		{"whitespace-only caption", "caption", func(v *View) { v.Edges[0].Caption = "   " }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fixture := presentationFixture()
			view := fixture.Views[0]
			view.Styles = fixture.Styles
			tc.edit(&view)
			if _, err := BuildScene(presentationSource, view); err == nil || !strings.Contains(err.Error(), tc.field) {
				t.Fatalf("want a diagnostic for %s, got %v", tc.field, err)
			}
		})
	}
}
