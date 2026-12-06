package sysml

import "slices"

func (p *parser) parseMultiplicity(e *Element) {
	p.next() // '['
	start, end := p.cur().Start, p.cur().Start
	for t := p.cur(); t.Kind != TokEOF; t = p.cur() {
		if t.Kind == TokPunct && (t.Text == "]" || t.Text == ";" || t.Text == "{" || t.Text == "}") {
			break
		}
		end = p.next().End
	}
	e.Multiplicity = p.src[start:end]
	e.Spans.Multiplicity = Span{Start: start, End: end}
	if !p.accept("]") {
		p.diag(SeverityError, "Expected ']' after multiplicity", p.cur(), e.ID)
	} else if start == end {
		p.diagRange(SeverityError, "Expected a multiplicity bound", e.Spans.Multiplicity, e.ID)
	}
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
