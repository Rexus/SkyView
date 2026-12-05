package views

import (
	"strings"

	"github.com/Rexus/SkyView/internal/sysml"
)

// Render uses the same native card drawing as the interactive diagram.
func Render(source string, view View) ([]byte, error) {
	return RenderModel(source, view, sysml.Parse(source))
}

func RenderModel(source string, view View, model *sysml.Model) ([]byte, error) {
	drawing, _, err := drawPresentation(source, view, model, nil)
	return drawing, err
}

func wrap(s string, width int) []string {
	var out []string
	line := ""
	for _, word := range strings.Fields(s) {
		if len([]rune(line+" "+word)) > width && line != "" {
			out = append(out, line)
			line = ""
		}
		if line != "" {
			line += " "
		}
		line += word
	}
	return append(out, line)
}
