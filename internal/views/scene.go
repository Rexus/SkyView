package views

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"time"

	"github.com/Rexus/SkyView/internal/sysml"
)

// Scene is the interactive decomposition of the canonical drawing. Geometry is
// view-owned; ElementID and port identities come from the single native projector.
type Scene struct {
	SVG               string                    `json:"svg"`
	Resources         string                    `json:"resources"`
	Nodes             []SceneNode               `json:"nodes"`
	Edges             []SceneEdge               `json:"edges"`
	Omitted           map[string]string         `json:"omitted,omitempty"`
	OmittedContextual map[string]*sysml.Element `json:"omittedContextual,omitempty"`
	Diagnostics       []string                  `json:"diagnostics,omitempty"`
}
type ScenePort struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	Type string  `json:"type"`
	Y    float64 `json:"y"`
}
type SceneNode struct {
	Key           string      `json:"key"`
	Label         string      `json:"label,omitempty"`
	ElementID     string      `json:"elementId,omitempty"`
	DeclarationID string      `json:"declarationId,omitempty"`
	Parent        string      `json:"parent,omitempty"`
	Annotation    bool        `json:"annotation,omitempty"`
	X             float64     `json:"x"`
	Y             float64     `json:"y"`
	Width         float64     `json:"width"`
	Height        float64     `json:"height"`
	MinWidth      float64     `json:"minWidth,omitempty"`
	MinHeight     float64     `json:"minHeight,omitempty"`
	PortMinHeight float64     `json:"portMinHeight,omitempty"`
	DefaultWidth  float64     `json:"defaultWidth,omitempty"`
	DefaultHeight float64     `json:"defaultHeight,omitempty"`
	SVG           string      `json:"svg"`
	Ports         []ScenePort `json:"ports"`

	clippedPortRows int
}
type SceneEdge struct {
	Key            string         `json:"key"`
	ElementID      string         `json:"elementId"`
	DeclarationID  string         `json:"declarationId,omitempty"`
	From           string         `json:"from"`
	To             string         `json:"to"`
	SourcePort     bool           `json:"sourcePort,omitempty"`
	TargetPort     bool           `json:"targetPort,omitempty"`
	Points         [][2]float64   `json:"points"`
	EditPoints     [][2]float64   `json:"editPoints,omitempty"`
	AuthoredPoints [][2]float64   `json:"authoredPoints,omitempty"`
	RouteIssue     string         `json:"routeIssue,omitempty"`
	Gaps           [][2]float64   `json:"gaps,omitempty"`
	Unrouted       bool           `json:"unrouted,omitempty"`
	Label          string         `json:"label"`
	LabelPosition  [2]float64     `json:"labelPosition"`
	LabelLeader    *[2][2]float64 `json:"labelLeader,omitempty"`
	SVG            string         `json:"svg"`
}

func (edge SceneEdge) routeDiagnostic() string {
	if edge.RouteIssue == "" {
		return ""
	}
	if edge.Unrouted {
		return fmt.Sprintf("Connector %q %s. The saved route is preserved. No clear preview is available.", edge.Key, edge.RouteIssue)
	}
	return fmt.Sprintf("Connector %q %s. The preview shows a clear detour. The saved route is preserved.", edge.Key, edge.RouteIssue)
}

// BuildScene uses Render's exact drawing primitives. The browser does not parse
// an SVG into a model or implement a competing node/relationship renderer.
func BuildScene(source string, v View) (*Scene, error) {
	return BuildModelScene(source, v, sysml.Parse(source))
}

func BuildModelScene(source string, v View, m *sysml.Model) (*Scene, error) {
	return buildModelScene(source, v, m, nil)
}

// TimedModelScene separately measures routing within ordinary scene generation.
func TimedModelScene(source string, v View, m *sysml.Model) (*Scene, time.Duration, error) {
	var routing time.Duration
	scene, err := buildModelScene(source, v, m, &routing)
	return scene, routing, err
}

func buildModelScene(source string, v View, m *sysml.Model, routing *time.Duration) (*Scene, error) {
	drawing, edges, err := drawPresentation(source, v, m, routing)
	if err != nil {
		return nil, err
	}
	resources, groups, err := drawingGroups(drawing)
	if err != nil {
		return nil, err
	}
	scene := &Scene{SVG: string(drawing), Resources: resources, Nodes: []SceneNode{}, Edges: edges, Diagnostics: v.PresentationDiagnostics()}
	for _, b := range v.Boundaries {
		scene.Nodes = append(scene.Nodes, SceneNode{Key: b.ID, Parent: b.Parent, Annotation: true, X: b.X, Y: b.Y, Width: b.Width, Height: b.Height, SVG: standaloneGlyph(resources, groups["boundary:"+b.ID], b.X, b.Y, b.Width, b.Height), Ports: []ScenePort{}})
	}
	for _, n := range v.Nodes {
		e, _ := v.resolveNode(m, n.Element)
		node := savedNativeNode(m, e, v, n)
		node.Key, node.Label, node.DeclarationID, node.Parent = n.Element, e.Name, e.DeclarationID, n.Parent
		node.X, node.Y = n.X, n.Y
		node.SVG = standaloneGlyph(resources, groups["model:"+n.Element], n.X, n.Y, n.Width, n.Height)
		scene.Nodes = append(scene.Nodes, node)
		if node.clippedPortRows > 0 {
			scene.Diagnostics = append(scene.Diagnostics, fmt.Sprintf(
				"Some ports on %q need more room. Increase the card height or make room above its child boxes.", n.Element))
		}
	}
	for i := range scene.Edges {
		scene.Edges[i].SVG = groups["relation:"+scene.Edges[i].Key]
		if message := scene.Edges[i].routeDiagnostic(); message != "" {
			scene.Diagnostics = append(scene.Diagnostics, message)
		}
	}
	if len(v.OmittedEdges) > 0 {
		scene.Omitted = map[string]string{}
		for _, edge := range v.OmittedEdges {
			if relation, err := m.Select(edge.Element); err == nil {
				scene.Omitted[relation.ID] = edge.Element
				if relation.DeclarationID != "" {
					if scene.OmittedContextual == nil {
						scene.OmittedContextual = map[string]*sysml.Element{}
					}
					scene.OmittedContextual[relation.ID] = relation
				}
			}
		}
	}
	return scene, nil
}
func standaloneGlyph(resources, body string, x, y, w, h float64) string {
	return fmt.Sprintf(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="%g %g %g %g" width="%g" height="%g">%s%s</svg>`, x, y, w, h, w, h, resources, body)
}

// Split top-level groups only. Nested labels/shapes stay byte-for-byte identical
// to export, including escaped text, inherited styles and marker definitions.
func drawingGroups(svg []byte) (string, map[string]string, error) {
	d := xml.NewDecoder(bytes.NewReader(svg))
	groups := map[string]string{}
	resources := ""
	depth := 0
	start := int64(0)
	key := ""
	resource := false
	for {
		before := d.InputOffset()
		token, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", nil, err
		}
		switch t := token.(type) {
		case xml.StartElement:
			depth++
			if depth == 2 {
				start = before
				key = ""
				resource = t.Name.Local == "style" || t.Name.Local == "defs"
				for _, a := range t.Attr {
					switch a.Name.Local {
					case "data-model":
						key = "model:" + a.Value
					case "data-boundary":
						key = "boundary:" + a.Value
					case "data-relation":
						key = "relation:" + a.Value
					}
				}
			}
		case xml.EndElement:
			if depth == 2 {
				raw := string(svg[start:d.InputOffset()])
				if key != "" {
					groups[key] = raw
				}
				if resource {
					resources += raw
				}
			}
			depth--
		}
	}
	return resources, groups, nil
}
