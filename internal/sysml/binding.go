package sysml

func (p *parser) parseBinding(parent string, start Token) {
	var short, name string
	var nameSpan, shortSpan Span
	if p.accept("binding") {
		short, shortSpan = p.readShortName()
		if p.cur().Kind == TokIdent && !p.isIdent("bind") {
			t := p.next()
			name, nameSpan = t.Text, Span{Start: t.Start, End: t.End}
		}
	}
	if !p.accept("bind") {
		p.unsupported(start, "only binary bind/= usages are projected as relationships")
		p.skipDeclaration()
		return
	}
	source, sourceSpan := p.bindingEnd(parent)
	if source == "" {
		p.skipDeclaration()
		return
	}
	if !p.accept("=") {
		p.diag(SeverityError, "Expected '=' in binding", p.cur(), parent)
		p.skipDeclaration()
		return
	}
	target, targetSpan := p.bindingEnd(parent)
	if target == "" {
		p.skipDeclaration()
		return
	}
	if name == "" {
		name = short
	}
	owner := p.model.ByID[parent]
	key := name
	if key == "" {
		key = p.anonymousRelationshipName(owner, "binding", source, target)
	}
	id := qnameOf(owner, key)
	e := &Element{ID: id, QName: id, Kind: "binding", Name: name, ShortName: short, ParentID: parent,
		Source: source, Target: target, SourceSpan: sourceSpan, TargetSpan: targetSpan,
		Line: start.Line, Col: start.Col, Spans: Spans{
			Decl: Span{Start: start.Start}, Name: nameSpan, ShortName: shortSpan, BodyOpen: -1, BodyClose: -1,
		}}
	p.add(e)
	p.finishBehavior(e)
}

func (p *parser) bindingEnd(parent string) (string, Span) {
	path, span := p.readPath()
	if path == "" {
		p.diag(SeverityError, "Expected a reference in binding", p.cur(), parent)
		return "", Span{}
	}
	if p.toks[p.pos-1].End != span.End {
		// readPath already diagnosed the trailing separator.
		return "", Span{}
	}
	return p.src[span.Start:span.End], span
}
