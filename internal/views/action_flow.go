package views

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/sysml"
)

const ActionFlowProjection = "action-flow"

type actionChain struct {
	nodes []*sysml.Element
	edges []*sysml.Element
}

func actionMarker(scope *sysml.Element, id string) *sysml.Element {
	switch id {
	case "builtin:" + scope.ID + "::start":
		return &sysml.Element{ID: id, QName: id, Kind: "action-start", Name: "Start", ParentID: scope.ID}
	case "builtin:" + scope.ID + "::done":
		return &sysml.Element{ID: id, QName: id, Kind: "action-done", Name: "Done", ParentID: scope.ID}
	}
	return nil
}

// Use only resolved native successions. Start and done are diagram glyphs for
// the corresponding model references. They are never added to the native model.
func linearActionChain(m *sysml.Model, scope *sysml.Element) (actionChain, error) {
	if scope.Kind != "action" || !m.Owns(scope.ID) {
		return actionChain{}, fmt.Errorf("choose an action defined in this file")
	}
	if scope.Spans.Decl.End < 0 || scope.Spans.Decl.End > len(m.Content) {
		return actionChain{}, fmt.Errorf("action scope has no current source location")
	}
	end := m.Content[:scope.Spans.Decl.End]
	endLine := 1 + strings.Count(end, "\n")
	endColumn := len(end) - strings.LastIndex(end, "\n")
	inScope := func(line, column int) bool {
		return (line > scope.Line || line == scope.Line && column >= scope.Col) &&
			(line < endLine || line == endLine && column < endColumn)
	}
	for _, unsupported := range m.Unsupported {
		if inScope(unsupported.Line, unsupported.Column) {
			return actionChain{}, fmt.Errorf("Action flow cannot display %s at line %d: %s", unsupported.Keyword, unsupported.Line, unsupported.Reason)
		}
	}
	for _, diagnostic := range m.Diagnostics {
		if diagnostic.Severity == sysml.SeverityError && inScope(diagnostic.Line, diagnostic.Column) {
			return actionChain{}, fmt.Errorf("Action flow has a source error at line %d: %s", diagnostic.Line, diagnostic.Message)
		}
	}
	nodes := map[string]*sysml.Element{}
	var relations []*sysml.Element
	for _, member := range m.Children(scope.ID) {
		switch member.Kind {
		case "action":
			if member.IsDef {
				continue
			}
			if member.Name == "" || slices.ContainsFunc(m.Children(member.ID), func(e *sysml.Element) bool {
				return e.Kind == "action" || e.Kind == "first" || e.Kind == "succession"
			}) {
				return actionChain{}, fmt.Errorf("Action flow supports named actions without nested behavior at line %d", member.Line)
			}
			nodes[member.ID] = member
		case "succession":
			if member.Spans.BodyOpen >= 0 {
				return actionChain{}, fmt.Errorf("Action flow does not support a succession body at line %d", member.Line)
			}
			relations = append(relations, member)
		case "first", "attribute", "reference", "constraint", "item", "port", "comment", "metadata":
			// These declarations do not add an execution step or relationship.
		default:
			return actionChain{}, fmt.Errorf("Action flow does not support %s at line %d", member.Kind, member.Line)
		}
	}
	if len(nodes) == 0 || len(relations) == 0 {
		return actionChain{}, fmt.Errorf("this action has no explicit sequence of named actions")
	}
	if len(nodes) > 198 || len(relations) > 199 {
		return actionChain{}, fmt.Errorf("Action flow exceeds the saved layout size limit")
	}
	next := map[string]*sysml.Element{}
	incoming := map[string]bool{}
	for _, relation := range relations {
		for _, id := range []string{relation.SourceID, relation.TargetID} {
			if nodes[id] != nil {
				continue
			}
			if marker := actionMarker(scope, id); marker != nil {
				nodes[id] = marker
				continue
			}
			return actionChain{}, fmt.Errorf("unresolved or unsupported succession endpoint at line %d", relation.Line)
		}
		if next[relation.SourceID] != nil || incoming[relation.TargetID] {
			return actionChain{}, fmt.Errorf("Action flow supports one linear sequence; branching or merging at line %d", relation.Line)
		}
		if nodes[relation.SourceID].Kind == "action-done" || nodes[relation.TargetID].Kind == "action-start" {
			return actionChain{}, fmt.Errorf("invalid start or done direction at line %d", relation.Line)
		}
		next[relation.SourceID], incoming[relation.TargetID] = relation, true
	}
	var start string
	for id := range nodes {
		if !incoming[id] {
			if start != "" {
				return actionChain{}, fmt.Errorf("Action flow contains disconnected actions")
			}
			start = id
		}
	}
	chain := actionChain{}
	for id := start; id != ""; {
		chain.nodes = append(chain.nodes, nodes[id])
		relation := next[id]
		if relation == nil {
			break
		}
		chain.edges = append(chain.edges, relation)
		id = relation.TargetID
	}
	if len(chain.nodes) != len(nodes) {
		return actionChain{}, fmt.Errorf("Action flow contains a cycle or disconnected actions")
	}
	return chain, nil
}

// NewActionFlow lays out the chain in semantic order. Saved views use the
// same layout, preview and export machinery as other shared presentations.
func NewActionFlow(m *sysml.Model, subject string) (View, error) {
	scope, err := m.Select(subject)
	if err != nil {
		return View{}, err
	}
	chain, err := linearActionChain(m, scope)
	if err != nil {
		return View{}, err
	}
	v := View{ID: "action-flow-preview", Subject: scope.QName, Title: scope.Name + " | Action flow", Owner: ".",
		Presentation: true, Projection: ActionFlowProjection, Width: 304, Layout: &Arrangement{Pattern: "vertical", Gap: 56}}
	y := 40.0
	for _, element := range chain.nodes {
		width, height := 224.0, 94.0
		if element.Kind != "action" {
			width, height = 28, 28
		}
		v.Nodes = append(v.Nodes, Node{Element: element.QName, X: (v.Width - width) / 2, Y: y, Width: width, Height: height})
		y += height + 56
	}
	for i, relation := range chain.edges {
		from, to := v.Nodes[i], v.Nodes[i+1]
		start, end := from.Y+from.Height, to.Y
		x := v.Width / 2
		v.Edges = append(v.Edges, Edge{Element: relation.QName, From: from.Element, To: to.Element,
			Points: [][2]float64{{x, start}, {x, end}}, Label: [2]float64{x + 38, (start + end) / 2}})
	}
	v.Height = y - 16
	return v, nil
}

func (v View) resolveNode(m *sysml.Model, key string) (*sysml.Element, error) {
	if v.Projection == ActionFlowProjection && strings.HasPrefix(key, "builtin:") {
		scope, err := m.Select(v.Subject)
		if err != nil {
			return nil, err
		}
		if marker := actionMarker(scope, key); marker != nil {
			return marker, nil
		}
	}
	return m.Select(key)
}

func (v View) validateActionFlow(m *sysml.Model) error {
	scope, err := m.Select(v.Subject)
	if err != nil {
		return err
	}
	chain, err := linearActionChain(m, scope)
	if err != nil {
		return err
	}
	if len(v.Nodes) != len(chain.nodes) || len(v.Edges) != len(chain.edges) {
		return fmt.Errorf("Action flow layout no longer matches the source; create a view from the current action")
	}
	for _, n := range v.Nodes {
		if !slices.ContainsFunc(chain.nodes, func(e *sysml.Element) bool { return e.QName == n.Element }) {
			return fmt.Errorf("stale Action flow element %q", n.Element)
		}
	}
	for _, edge := range v.Edges {
		if !slices.ContainsFunc(chain.edges, func(e *sysml.Element) bool { return e.QName == edge.Element }) {
			return fmt.Errorf("stale Action flow succession %q", edge.Element)
		}
	}
	return nil
}
