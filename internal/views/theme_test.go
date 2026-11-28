package views

import (
	"regexp"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/sysml"
)

func TestDefaultKeywordSwatchesUseSemanticColours(t *testing.T) {
	want := map[string]string{
		"part": "#e2edf0", "part def": "#e2edf0", "action": "#f1e3e3",
		"port": "#d1f6fe", "requirement": "#e8e4f3", "attribute": "#e9f3d9", "calc": "#cff2ee",
	}
	for _, swatch := range DefaultPalette().Keywords() {
		if expected, ok := want[swatch.Keyword]; ok {
			if swatch.Fill != expected || swatch.Default != expected {
				t.Errorf("%s fill = %s, default = %s, want %s", swatch.Keyword, swatch.Fill, swatch.Default, expected)
			}
			delete(want, swatch.Keyword)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing keyword swatches: %v", want)
	}
}

func TestPaperThemeAndProjectOverridesShareNativeDrawing(t *testing.T) {
	model := sysml.Parse(presentationSource)
	element, _ := model.Select("A")
	item, _ := model.Select("DATA")
	for _, fill := range []string{"", "#101010", "#ffffff"} {
		t.Run("fill="+fill, func(t *testing.T) {
			palette := DefaultPalette()
			if fill != "" {
				palette.Colours[languageKeyword(element)] = fill
				palette.Colours["port"] = "#85e4ea"
			}
			glyphs := DetailedNodesWithPalette(presentationSource, palette)
			config := presentationFixture()
			view := config.Views[0]
			view.Styles = config.Styles
			view.Palette = palette
			scene, err := BuildScene(presentationSource, view)
			if err != nil {
				t.Fatal(err)
			}
			var saved, compact SceneNode
			for _, node := range scene.Nodes {
				if node.ElementID == element.ID {
					saved = node
				}
				if node.ElementID == item.ID {
					compact = node
				}
			}
			if !strings.Contains(scene.SVG, diagramCSS) || !strings.Contains(saved.SVG, diagramCSS) {
				t.Fatal("standalone exports and saved glyphs must carry both paper themes")
			}
			style := palette.keywordStyle(languageKeyword(element))
			for _, svg := range []string{glyphs[element.ID].SVG, saved.SVG} {
				assertCardFill(t, svg, "header", style.Fill)
				assertCardFill(t, svg, "paper", diagramPaper)
				assertCardFill(t, svg, "port", palette.keywordStyle("port").Fill)
				if !strings.Contains(svg, "fill:"+style.Color) || !strings.Contains(svg, "fill:"+diagramInk) {
					t.Fatal("heading and compartment text need contrast against their own fills")
				}
			}
			for _, svg := range []string{glyphs[item.ID].SVG, compact.SVG} {
				assertCardFill(t, svg, "outline", palette.keywordStyle("item").Fill)
				if strings.Contains(svg, `class="diagram-card-header"`) {
					t.Fatal("a compact card has only one tinted surface")
				}
			}
		})
	}
}

func assertCardFill(t *testing.T, svg, surface, expected string) {
	t.Helper()
	fill := regexp.MustCompile(`class="diagram-card-` + surface + `"[^>]* fill="([^"]+)"`).FindStringSubmatch(svg)
	if len(fill) != 2 || fill[1] != expected {
		t.Errorf("%s fill: got %v, want %s", surface, fill, expected)
	}
}
