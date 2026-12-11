package sysml

// parseFlow projects binary streaming flows, retaining their exact endpoint
// and optional payload type spans for structured edits.
func (p *parser) parseFlow(parent string, start Token) {
	short := p.shortName()
	name, nameSpan := "", Span{}
	if p.cur().Kind == TokIdent && !p.isIdent("from") && !p.isIdent("of") &&
		(!p.peek(1).Quoted && (p.peek(1).Text == "from" || p.peek(1).Text == "of")) {
		t := p.next()
		name, nameSpan = t.Text, Span{t.Start, t.End}
	}
	payload, payloadSpan := "", Span{}
	if p.accept("of") {
		payload, payloadSpan = p.readPath()
		if p.accept(":") {
			payload, payloadSpan = p.readPath()
		}
		if payload == "" || !p.isIdent("from") {
			p.unsupported(start, "only a simple typed flow payload is projected")
			p.skipDeclaration()
			return
		}
	}
	from := p.accept("from")
	source, sourceSpan := p.readPath()
	if source == "" || !p.accept("to") {
		if from {
			p.diag(SeverityError, "Expected 'from <source> to <target>' in flow", p.cur(), parent)
		} else {
			p.unsupported(start, "only binary streaming flows are projected")
		}
		p.skipDeclaration()
		return
	}
	target, targetSpan := p.readPath()
	if target == "" {
		p.diag(SeverityError, "Expected a target in flow", p.cur(), parent)
		p.skipDeclaration()
		return
	}
	if name == "" {
		name = short
	}
	if name == "" {
		name = "flow"
	}
	e := p.behaviorElement(parent, start, "flow", name, nameSpan)
	e.ShortName = short
	e.Type = payload
	e.Spans.Type = payloadSpan
	e.Source = source
	e.SourceSpan = sourceSpan
	e.Target = target
	e.TargetSpan = targetSpan
	p.finishBehavior(e)
}

// For a flow through port.item, keep both the semantic item endpoint and the
// port used to draw its attachment on the containing part.
func (p *parser) flowPort(scope *Element, span Span) string {
	tokens := p.pathTokens(span, "")
	for i := 3; i < len(tokens); i += 2 {
		if match := p.resolvePath(scope, tokens[:i], false, nil, true); match.element != nil && match.element.Kind == "port" {
			return match.element.ID
		}
	}
	return ""
}
