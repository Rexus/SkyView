package views

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/Rexus/SkyView/internal/sysml"
)

// Compartments keeps unfamiliar keys as data so a view can be edited without
// discarding presentation settings from a newer renderer.
type Compartments map[string]json.RawMessage

const (
	attributesCompartment = iota
	portsCompartment
	documentationCompartment
)

var compartmentNames = [...]string{"attributes", "ports", "documentation"}

type compartmentModes [len(compartmentNames)]string

func validateCompartments(settings Compartments, owner string) error {
	for _, key := range compartmentNames {
		if value, ok := settings[key]; ok {
			var mode string
			if json.Unmarshal(value, &mode) != nil || mode != "auto" && mode != "show" && mode != "hide" {
				return fmt.Errorf("%s compartments.%s must be auto, show, or hide", owner, key)
			}
		}
	}
	return nil
}

func resolveCompartments(defaults, overrides Compartments) compartmentModes {
	var modes compartmentModes
	for i, key := range compartmentNames {
		value, ok := overrides[key]
		if !ok {
			value = defaults[key]
		}
		// Missing values and both legacy detail flag values use the same
		// size-dependent native drawing that existing views already used.
		if value != nil {
			_ = json.Unmarshal(value, &modes[i])
		}
	}
	return modes
}

const (
	minNativeCardWidth       = 112.0
	glyphBodyTop             = 12.0
	compartmentHeadingHeight = 19.0
)

type glyphRow struct {
	text  string
	size  float64
	lines int
}

func (row glyphRow) available(width float64) int {
	return max(4, int((width-24)/(row.size*.57)))
}

func rowsHeight(rows []glyphRow, width float64) float64 {
	height := 0.0
	for _, row := range rows {
		height += float64(min(row.lines, len(wrap(row.text, row.available(width))))) * (row.size + 4)
	}
	return height
}

func identityRows(e *sysml.Element) []glyphRow {
	keyword := languageKeyword(e)
	if e.Direction == "ref" && !e.IsDef {
		keyword = "ref " + keyword
	}
	rows := []glyphRow{{"«" + keyword + "»", 10, 1}, {e.Name, 13, 2}}
	if declaration := typeWithMultiplicity(e); declaration != "" {
		if e.Type != "" {
			declaration = ": " + declaration
		}
		rows = append(rows, glyphRow{declaration, 11, 2})
	}
	return rows
}

type nativeCompartments [len(compartmentNames)][]glyphRow
type nativeCompartmentMembers [len(compartmentNames)][]*sysml.Element

func compartmentRows(m *sysml.Model, e *sysml.Element, modes compartmentModes) (nativeCompartments, nativeCompartmentMembers) {
	var rows nativeCompartments
	var members nativeCompartmentMembers
	if modes[attributesCompartment] != "hide" {
		attrs := m.EffectiveMembers(e, "attribute")
		for i, attr := range attrs {
			if i == 4 {
				rows[attributesCompartment] = append(rows[attributesCompartment], glyphRow{fmt.Sprintf("+%d more", len(attrs)-i), 10, 1})
				break
			}
			value := memberDeclaration(attr)
			if attr.Value != "" {
				value += " = " + attr.Value
			}
			lines := 1
			if attr.Multiplicity != "" || attr.Ordered || attr.Nonunique {
				lines = 3
			}
			rows[attributesCompartment] = append(rows[attributesCompartment], glyphRow{value, 10, lines})
			members[attributesCompartment] = append(members[attributesCompartment], attr)
		}
	}
	if modes[portsCompartment] != "hide" {
		members[portsCompartment] = m.EffectiveMembers(e, "port")
		for _, member := range members[portsCompartment] {
			rows[portsCompartment] = append(rows[portsCompartment], glyphRow{memberDeclaration(member), 10, 1})
		}
	}
	if modes[documentationCompartment] != "hide" {
		doc := e.DocResolved
		if doc == "" {
			doc = e.Doc
		}
		if e.Kind == "comment" && e.Annotation != nil {
			doc = e.Annotation.Text
		}
		if doc != "" {
			rows[documentationCompartment] = []glyphRow{{doc, 10, 2}}
		}
	}
	return rows, members
}

func (rows nativeCompartments) requiredHeight(index int, width float64, modes compartmentModes) float64 {
	if modes[index] == "show" && len(rows[index]) > 0 {
		return compartmentHeadingHeight + rowsHeight(rows[index], width)
	}
	return 0
}

func (v View) validateCompartmentSpace(m *sysml.Model, e *sysml.Element, n Node) error {
	modes := resolveCompartments(v.Compartments, n.Compartments)
	if !slices.Contains(modes[:], "show") {
		return nil
	}
	rows, _ := compartmentRows(m, e, modes)
	height := savedTextHeight(v, n)
	needed := glyphBodyTop + rowsHeight(identityRows(e), n.Width)
	for index, key := range compartmentNames {
		required := rows.requiredHeight(index, n.Width, modes)
		if required == 0 {
			continue
		}
		needed += required
		if n.Width < minNativeCardWidth || height < needed {
			space := "Resize this card or choose Auto."
			if height < n.Height && height < needed {
				space = "Make room above the child boxes or choose Auto."
			}
			return fmt.Errorf("node %q compartments.%s needs at least %g layout units of width and %g of text height. %s",
				n.Element, key, minNativeCardWidth, needed, space)
		}
	}
	return nil
}

func (v View) validateCompartmentSettings() error {
	if len(v.Compartments) > 0 {
		if err := validateCompartments(v.Compartments, fmt.Sprintf("view %q", v.ID)); err != nil {
			return err
		}
	}
	for _, n := range v.Nodes {
		if len(n.Compartments) > 0 {
			if err := validateCompartments(n.Compartments, fmt.Sprintf("node %q", n.Element)); err != nil {
				return err
			}
		}
	}
	return nil
}
