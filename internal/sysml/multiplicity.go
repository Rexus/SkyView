package sysml

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

func (p *parser) parseMultiplicity(e *Element) {
	open := p.next()
	start, end := p.cur().Start, p.cur().Start
	for t := p.cur(); t.Kind != TokEOF; t = p.cur() {
		if t.Kind == TokPunct && (t.Text == "]" || t.Text == ";" || t.Text == "{" || t.Text == "}") {
			break
		}
		end = p.next().End
	}
	e.Multiplicity = p.src[start:end]
	e.Spans.Multiplicity = Span{Start: start, End: end}
	if p.cur().Kind != TokPunct || p.cur().Text != "]" {
		p.diag(SeverityError, "Expected ']' after multiplicity", p.cur(), e.ID)
		return
	}
	e.multiplicityDecl = Span{Start: open.Start, End: p.next().End}
	if start == end {
		p.diagRange(SeverityError, "Expected a multiplicity bound", e.Spans.Multiplicity, e.ID)
	}
}

var graphicalBounds = regexp.MustCompile(`^([0-9]+)(?:[ \t]*\.\.[ \t]*([0-9]+|\*))?$`)

func validGraphicalBounds(value string) bool {
	if value == "*" {
		return true
	}
	bounds := graphicalBounds.FindStringSubmatch(value)
	if bounds == nil {
		return false
	}
	if bounds[2] == "" || bounds[2] == "*" {
		return true
	}
	lower, upper := strings.TrimLeft(bounds[1], "0"), strings.TrimLeft(bounds[2], "0")
	return len(lower) < len(upper) || len(lower) == len(upper) && lower <= upper
}

// SetMultiplicity edits plain bounds while retaining all neighboring feature syntax.
// Symbolic and annotated bounds remain editable in Code.
func SetMultiplicity(src string, m *Model, id, value string) (string, error) {
	e := m.Element(id)
	if e == nil || !m.Owns(id) || !structuralKind(e.Kind) || e.IsDef || e.Implicit ||
		e.Spans.Name.End <= e.Spans.Name.Start {
		return "", fmt.Errorf("multiplicity can be edited on named part, item, attribute and port usages")
	}
	value = strings.TrimSpace(value)
	clause := e.multiplicityDecl
	if clause.End > clause.Start && value == strings.TrimSpace(e.Multiplicity) {
		return src, nil
	}
	if value != "" && !validGraphicalBounds(value) {
		return "", fmt.Errorf("multiplicity needs a nonnegative number, * or an ordered range such as 0..*")
	}
	if clause.End > clause.Start {
		if !validGraphicalBounds(strings.TrimSpace(src[clause.Start+1 : clause.End-1])) {
			return "", fmt.Errorf("edit symbolic or annotated multiplicity in Code")
		}
		if value != "" {
			bounds := e.Spans.Multiplicity
			return ApplyEdits(src, []Edit{{Start: bounds.Start, End: bounds.End, Text: value}})
		}
		start := clause.Start
		for start > e.Spans.Decl.Start && (src[start-1] == ' ' || src[start-1] == '\t') {
			start--
		}
		return ApplyEdits(src, []Edit{{Start: start, End: clause.End}})
	}
	if e.Spans.Multiplicity.Start != 0 {
		return "", fmt.Errorf("complete the existing multiplicity in Code before editing it")
	}
	if value == "" {
		return src, nil
	}
	insert := max(e.Spans.Name.End, e.Spans.Type.End, e.RedefinitionSpan.End)
	return ApplyEdits(src, []Edit{{Start: insert, End: insert, Text: " [" + value + "]"}})
}

// Multiplicity expressions are preserved as authored. Register feature bounds
// independently so qualified lower and upper bounds remain navigable.
func (p *parser) referenceMultiplicityBounds(scope *Element, e *Element) {
	span := e.Spans.Multiplicity
	if span.End <= span.Start {
		return
	}
	tokens := slices.DeleteFunc(p.pathTokens(span, ""), func(t Token) bool { return t.Kind == TokComment })
	for i, token := range tokens {
		if token.Kind == TokPunct && token.Text == ".." {
			p.referenceTokens(scope, tokens[:i], span.Start, e, false)
			tokens = tokens[i+1:]
			break
		}
	}
	p.referenceTokens(scope, tokens, span.Start, e, false)
}
