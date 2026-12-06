package views

import (
	"fmt"
	"html"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	defaultPresentationLabelSize = 12
	presentationLabelPadding     = 2
)

// PresentationDiagnostics describes preserved metadata with no matching notation.
func (v View) PresentationDiagnostics() []string {
	var diagnostics []string
	for _, node := range v.Nodes {
		if node.Shape == "cylinder" || node.Shape == "hexagon" {
			diagnostics = append(diagnostics, fmt.Sprintf("nodes[%q].shape: imported %q is preserved. The diagram uses its native outline.", node.Element, node.Shape))
		}
	}
	return diagnostics
}

func validateNodePresentation(node Node) error {
	switch node.Shape {
	case "", "rectangle", "cylinder", "hexagon":
	default:
		return fmt.Errorf("nodes[%q].shape: unsupported shape %q", node.Element, node.Shape)
	}
	if len(node.Labels) > 12 {
		return fmt.Errorf("nodes[%q].labels: at most 12 labels are allowed", node.Element)
	}
	for i, label := range node.Labels {
		field := fmt.Sprintf("nodes[%q].labels[%d]", node.Element, i)
		if !validPresentationText(label.Text, 500) {
			return fmt.Errorf("%s.text: enter nonempty, single-line text up to 500 bytes", field)
		}
		if !finite(label.Size) || label.Size < 0 || label.Size > 40 {
			return fmt.Errorf("%s.size: use a size from 0 to 40 (0 uses the default)", field)
		}
		if !finite(label.X) || label.X < 0 || label.X > node.Width || label.visibleText(node.Width) == "" {
			return fmt.Errorf("%s.x: move the label left or widen the card to fit its text", field)
		}
		if !finite(label.Y) || label.Y < label.fontSize() || label.Y > node.Height-presentationLabelPadding {
			return fmt.Errorf("%s.y: place the label baseline between %g and %g on the card", field, label.fontSize(), node.Height-presentationLabelPadding)
		}
	}
	return nil
}

func validateEdgeCaption(edge Edge) error {
	if edge.Caption != "" && !validPresentationText(edge.Caption, 200) {
		return fmt.Errorf("edges[%q].caption: enter single-line text up to 200 bytes or leave it empty", edge.Element)
	}
	return nil
}

func validPresentationText(text string, limit int) bool {
	return len(text) <= limit && utf8.ValidString(text) && strings.TrimSpace(text) != "" &&
		!strings.ContainsFunc(text, func(r rune) bool {
			return unicode.IsControl(r) || unicode.Is(unicode.Bidi_Control, r) || r == '\uFFFE' || r == '\uFFFF' || r == '\u2028' || r == '\u2029'
		})
}

func (label Label) fontSize() float64 {
	if label.Size == 0 {
		return defaultPresentationLabelSize
	}
	return label.Size
}

func (label Label) visibleText(width float64) string {
	text := strings.TrimSpace(label.Text)
	return fitPresentationText(text, (width-label.X-presentationLabelPadding)*11/label.fontSize())
}

// Keep at least one original glyph even when there is no room for an ellipsis.
func fitPresentationText(text string, width float64) string {
	if presentationTextWidth(text) <= width {
		return text
	}
	end, withEllipsis := 0, 0
	for offset, r := range text {
		width -= presentationRuneWidth(r)
		if width < 0 {
			break
		}
		end = offset + utf8.RuneLen(r)
		if width >= presentationRuneWidth('…') {
			withEllipsis = end
		}
	}
	if withEllipsis > 0 {
		return text[:withEllipsis] + "…"
	}
	return text[:end]
}

func presentationTextWidth(text string) float64 {
	width := 0.0
	for _, r := range text {
		width += presentationRuneWidth(r)
	}
	return width
}

// Widths conservatively estimate common glyph advances at the connector font size.
func presentationRuneWidth(r rune) float64 {
	switch {
	case strings.ContainsRune(" .,:;!'ilI1", r):
		return 4
	case strings.ContainsRune("MW@%&mw", r):
		return 11
	case r >= 'A' && r <= 'Z' || r >= '0' && r <= '9':
		return 9
	case r >= '!' && r <= '~':
		return 7
	default:
		return 14
	}
}

func drawPresentationLabels(out io.Writer, node Node) {
	if len(node.Labels) == 0 {
		return
	}
	// A nested viewport bounds wider glyphs even when font metrics vary by platform.
	fmt.Fprintf(out, `<svg width="%g" height="%g" style="overflow:hidden" pointer-events="none">`, node.Width, node.Height)
	for _, label := range node.Labels {
		text := label.visibleText(node.Width)
		fmt.Fprintf(out, `<text class="diagram-presentation-label" x="%g" y="%g" font-size="%g">`, label.X, label.Y, label.fontSize())
		if text != strings.TrimSpace(label.Text) {
			fmt.Fprintf(out, "<title>%s</title>", html.EscapeString(label.Text))
		}
		fmt.Fprint(out, html.EscapeString(text), "</text>")
	}
	fmt.Fprint(out, "</svg>")
}
