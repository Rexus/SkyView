package sysml

import (
	"fmt"
	"sort"
	"strings"
)

var modifierWords = map[string]bool{
	"ref": true, "in": true, "out": true, "inout": true, "abstract": true,
	"private": true, "public": true, "protected": true, "readonly": true,
	"derived": true, "end": true, "individual": true, "snapshot": true,
	"timeslice": true, "nonunique": true, "ordered": true, "constant": true,
}

var scalarTypes = map[string]bool{
	"String": true, "Integer": true, "Boolean": true, "Real": true,
	"Natural": true, "Complex": true, "Rational": true, "Number": true,
	"Anything": true, "Positive": true, "Negative": true,
	"UnlimitedNatural": true, "ScalarValues": true,
}

type parser struct {
	src            string
	toks           []Token
	pos            int
	model          *Model
	idCounts       map[string]int
	previous       map[string]endpoint
	imports        []scopedImport
	aliasTargets   []scopedAliasTarget
	aliasLookup    bool
	rootMembers    map[string][]*Element
	documents      map[string]*parser
	linkedElements map[*Element]bool
}

// Parse parses a SysML v2 textual file. It is intentionally tolerant so that
// partially broken models can still be inspected and repaired in the UI.
func Parse(src string) *Model {
	p := parseSyntax(src, map[string]int{})
	p.resolveTypes()
	p.semantic()
	return p.model
}

func parseSyntax(src string, ids map[string]int) *parser {
	p := &parser{
		src:            src,
		toks:           Lex(src),
		idCounts:       ids,
		previous:       map[string]endpoint{},
		linkedElements: map[*Element]bool{},
		model: &Model{
			RootID:      "root",
			RootName:    "root",
			Elements:    []*Element{},
			ByID:        map[string]*Element{},
			Diagnostics: []Diagnostic{},
			Content:     src,
		},
	}
	root := &Element{
		ID:    "root",
		Name:  "root",
		Kind:  "root",
		IsDef: true,
		QName: "",
		Line:  1,
		Col:   1,
		Spans: Spans{BodyOpen: -1, BodyClose: -1},
	}
	p.add(root)
	for _, t := range p.toks {
		if t.Error != "" {
			p.diag(SeverityError, t.Error, t, "")
		}
	}
	p.parseMembers(root.ID, false)
	return p
}

func (p *parser) cur() Token { return p.toks[p.pos] }

func (p *parser) peek(n int) Token {
	i := p.pos + n
	if i >= len(p.toks) {
		return p.toks[len(p.toks)-1]
	}
	return p.toks[i]
}

func (p *parser) next() Token {
	t := p.toks[p.pos]
	if p.pos < len(p.toks)-1 {
		p.pos++
	}
	return t
}

func (p *parser) accept(text string) bool {
	if !p.cur().Quoted && p.cur().Text == text {
		p.next()
		return true
	}
	return false
}

func (p *parser) acceptKind(kind TokenKind, text string) bool {
	t := p.cur()
	if t.Kind == kind && t.Text == text {
		p.next()
		return true
	}
	return false
}

func (p *parser) isIdent(text string) bool {
	t := p.cur()
	return t.Kind == TokIdent && !t.Quoted && t.Text == text
}

func (p *parser) add(e *Element) *Element {
	base := e.ID
	if n := p.idCounts[base]; n > 0 {
		e.ID = fmt.Sprintf("%s#%d", base, n+1)
	}
	p.idCounts[base]++
	p.model.Elements = append(p.model.Elements, e)
	p.model.ByID[e.ID] = e
	if e.ParentID != "" {
		if parent := p.model.ByID[e.ParentID]; parent != nil {
			parent.Children = append(parent.Children, e.ID)
		}
	}
	return e
}

func (p *parser) parseMembers(parentID string, expectBrace bool) {
	for {
		t := p.cur()
		if t.Kind == TokEOF {
			if expectBrace {
				p.diag(SeverityError, "Unclosed '{' — expected '}'", t, parentID)
			}
			return
		}
		if t.Kind == TokPunct && t.Text == "}" {
			if expectBrace {
				p.next()
				return
			}
			p.diag(SeverityError, "Unexpected '}'", t, parentID)
			p.next()
			continue
		}
		if t.Kind == TokPunct && t.Text == ";" {
			p.next()
			continue
		}
		if t.Kind == TokComment {
			p.next()
			continue
		}
		if t.Kind == TokIdent && (t.Text == "import" || t.Text == "private" || t.Text == "public" || t.Text == "protected") {
			// Imports may be preceded by visibility modifiers.
			if t.Text == "import" || p.peek(1).Text == "import" {
				p.parseImport(parentID)
				continue
			}
		}
		iterStart := p.pos
		firstElement := len(p.model.Elements)
		p.parseDeclaration(parentID)
		p.rememberPrevious(parentID, firstElement)
		if p.pos == iterStart {
			// Defensive: never spin on an unknown token.
			p.next()
		}
	}
}

func (p *parser) parseDoc(parentID string, start Token) {
	doc := p.next()
	annotation := DocumentationAnnotation{ShortName: p.shortName()}
	next := p.peek(1)
	nextIsLocale := next.Kind == TokIdent && !next.Quoted && next.Text == "locale"
	// Look ahead so a missing documentation body does not consume the next declaration.
	if p.cur().Kind == TokIdent && !p.isIdent("locale") &&
		(isComment(next) || nextIsLocale || next.Kind == TokEOF ||
			p.cur().Line == doc.Line && next.Line > doc.Line ||
			next.Kind == TokPunct && (next.Text == "}" || next.Text == ";")) {
		annotation.Name = p.next().Text
	}
	if p.isIdent("locale") {
		locale := p.next()
		if p.cur().Kind != TokString {
			p.diag(SeverityError, "Expected a quoted locale in documentation", p.cur(), parentID)
			if p.cur().Kind == TokIdent && p.cur().Line == locale.Line && p.peek(1).Line > locale.Line {
				p.next()
			}
			return
		}
		annotation.Locale = strings.Trim(p.next().Text, `"`)
	}
	t := p.cur()
	if !isComment(t) {
		p.diag(SeverityError, "Documentation is missing its block comment body", t, parentID)
		return
	}
	p.next()
	if len(t.Text) < 4 || !strings.HasSuffix(t.Text, "*/") {
		p.diag(SeverityError, "Unclosed documentation block comment", t, parentID)
		return
	}
	annotation.Text = DocText(t.Text)
	annotation.Comment = Span{Start: t.Start, End: t.End}
	annotation.Declaration = Span{Start: start.Start, End: t.End}

	owner := p.model.ByID[parentID]
	owner.Documentation = append(owner.Documentation, annotation)
	// The native inspector and existing structured edits use the first owned annotation.
	if len(owner.Documentation) == 1 {
		owner.Doc = annotation.Text
		owner.Spans.Doc = annotation.Comment
		owner.Spans.DocDecl = annotation.Declaration
	}
}

func (p *parser) parseImport(parentID string) {
	start := p.pos
	for {
		t := p.cur()
		if t.Kind == TokEOF || t.Text == ";" || t.Text == "}" {
			break
		}
		p.next()
	}
	end := p.pos
	if end > start {
		raw := strings.TrimSpace(p.src[p.toks[start].Start:p.toks[end-1].End])
		p.model.Imports = append(p.model.Imports, raw)
		p.recordImport(parentID, p.toks[start:end])
	}
	if p.cur().Text == ";" {
		p.next()
	}
}

func (p *parser) skipDeclaration() {
	depth := 0
	for {
		t := p.cur()
		if t.Kind == TokEOF {
			return
		}
		switch t.Text {
		case "{":
			depth++
		case "}":
			if depth == 0 {
				return
			}
			depth--
			if depth == 0 {
				p.next()
				return
			}
		case ";":
			if depth == 0 {
				p.next()
				return
			}
		}
		p.next()
	}
}

func (p *parser) parseDeclaration(parentID string) {
	startTok := p.cur()
	before := p.pos

	// Consume leading modifiers such as `ref`, `in`, `abstract`, `private`.
	direction := ""
	for p.cur().Kind == TokIdent && modifierWords[p.cur().Text] {
		w := p.next().Text
		if w == "in" || w == "out" || w == "inout" || w == "ref" {
			direction = w
		}
	}

	if p.derivationAnnotation(derivationMetadata) {
		p.parseDerivation(parentID, startTok)
		return
	}

	if p.cur().Kind != TokIdent {
		// Unknown token; report once and skip it.
		p.diag(SeverityWarning, fmt.Sprintf("Unexpected token %q", p.cur().Text), p.cur(), parentID)
		if p.pos == before {
			p.next()
		}
		return
	}

	keyword := p.cur().Text
	if parent := p.model.ByID[parentID]; parent != nil && parent.Kind == "calc" &&
		(direction == "in" || direction == "out" || direction == "inout") &&
		(p.peek(1).Text == ":" || p.peek(1).Text == "=" || p.peek(1).Text == ";") {
		p.parseNamed(parentID, startTok, "reference", direction)
		return
	}
	switch keyword {
	case "doc":
		p.parseDoc(parentID, startTok)
		return
	case "comment":
		p.parseCommentAnnotation(parentID, startTok)
		return
	case "metadata":
		p.next()
		if p.isIdent("def") || p.namedMetadataUsage() {
			p.parseNamed(parentID, startTok, keyword, direction)
			return
		}
		p.unsupported(startTok, "anonymous metadata is retained in source without a graphical identity")
		p.skipDeclaration()
		return
	case "first", "then":
		p.parseOrdering(parentID, startTok)
		return
	case "succession":
		p.next()
		p.parseSuccession(parentID, startTok)
		return
	case "message":
		p.next()
		p.parseMessage(parentID, startTok)
		return
	case "verify":
		p.next()
		p.parseVerify(parentID, startTok)
		return
	case "require", "assume", "assert":
		p.next()
		negated := keyword == "assert" && p.accept("not")
		if !p.accept("constraint") {
			if keyword == "assert" {
				p.unsupported(startTok, "assertions referencing an existing constraint are not projected")
				p.skipDeclaration()
				return
			}
			p.unsupported(startTok, "only inline constraint usages are projected")
			p.diag(SeverityWarning, "Expected a supported inline constraint", p.cur(), parentID)
			p.skipDeclaration()
			return
		}
		index := len(p.model.Elements)
		p.parseNamed(parentID, startTok, "constraint", direction)
		p.model.Elements[index].ConstraintRole = keyword
		p.model.Elements[index].Negated = negated
		return
	case "event":
		p.next()
		if !p.accept("occurrence") {
			p.diag(SeverityError, "Expected 'occurrence' after 'event'", p.cur(), parentID)
			p.skipDeclaration()
			return
		}
		p.parseNamed(parentID, startTok, "event occurrence", direction)
		return
	case "import":
		p.parseImport(parentID)
		return
	case "package":
		p.next() // package
		p.parsePackage(parentID, startTok)
		return
	case "binding", "bind":
		p.parseBinding(parentID, startTok)
		return
	case "connection", "connect":
		if keyword == "connection" {
			p.next()
		}
		p.parseDirectedUsage(parentID, startTok, "connection", "connect")
		return
	case "interface":
		p.next()
		for i := p.pos; i < len(p.toks); i++ {
			token := p.toks[i]
			if token.Kind == TokEOF || !token.Quoted && (token.Text == ";" || token.Text == "{" || token.Text == "}") {
				break
			}
			if token.Kind == TokIdent && !token.Quoted && token.Text == "connect" {
				p.parseDirectedUsage(parentID, startTok, "interface", "connect")
				return
			}
		}
		p.parseNamed(parentID, startTok, "interface", direction)
		return
	case "allocation", "allocate":
		if keyword == "allocation" {
			p.next()
			if p.isIdent("def") {
				p.parseNamed(parentID, startTok, "allocation", direction)
				return
			}
		}
		p.parseDirectedUsage(parentID, startTok, "allocation", "allocate")
		return
	case "satisfy":
		p.next() // satisfy
		p.parseSatisfy(parentID, startTok, false)
		return
	case "not":
		if next := p.peek(1); next.Kind == TokIdent && !next.Quoted && next.Text == "satisfy" {
			p.next() // not
			p.next() // satisfy
			p.parseSatisfy(parentID, startTok, true)
			return
		}
	case "flow":
		p.next()
		p.parseFlow(parentID, startTok)
		return
	case "dependency":
		p.next()
		p.parseDependency(parentID, startTok)
		return
	case "expose", "filter", "render", "frame":
		if owner := p.model.ByID[parentID]; owner != nil &&
			(owner.Kind == "view" || owner.Kind == "viewpoint" || owner.Kind == "concern") {
			p.unsupported(startTok, "native viewpoint conditions and rendering are not evaluated by SkyView")
			p.skipDeclaration()
			return
		}
	case "alias":
		p.unsupported(startTok, "not yet projected by SkyView")
		p.next()
		p.recordAliasTarget(parentID)
		p.skipDeclaration()
		return
	case "rendering":
		p.unsupported(startTok, "not yet projected by SkyView")
		p.next()
		p.accept("def")
		p.recordUnprojectedName(parentID)
		p.skipDeclaration()
		return
	}

	p.next() // the declaration keyword
	if (keyword == "use" || keyword == "verification" || keyword == "analysis") && p.isIdent("case") {
		p.next()
		keyword += " case"
	}
	p.parseNamed(parentID, startTok, keyword, direction)
}

func (p *parser) parsePackage(parentID string, startTok Token) {
	shortName := p.shortName()
	name := ""
	nameSpan := Span{}
	if p.cur().Kind == TokIdent {
		t := p.next()
		name = t.Text
		nameSpan = Span{Start: t.Start, End: t.End}
	} else {
		p.diag(SeverityError, "Expected a package name", p.cur(), parentID)
	}

	e := &Element{
		ID:        "",
		Name:      name,
		Kind:      "package",
		ShortName: shortName,
		IsDef:     true,
		ParentID:  parentID,
		Line:      startTok.Line,
		Col:       startTok.Col,
		Spans: Spans{
			Name:      nameSpan,
			BodyOpen:  -1,
			BodyClose: -1,
		},
	}
	e.QName = qnameOf(p.model.ByID[parentID], name)
	e.ID = e.QName
	p.add(e)

	if p.cur().Text == "{" {
		e.Spans.BodyOpen = p.cur().Start
		p.next()
		p.parseMembers(e.ID, true)
		if p.toks[p.pos-1].Text == "}" {
			e.Spans.BodyClose = p.toks[p.pos-1].Start
		}
		e.Spans.Decl = Span{Start: startTok.Start, End: p.toks[p.pos-1].End}
	} else if p.cur().Text == ";" {
		t := p.next()
		e.Spans.Decl = Span{Start: startTok.Start, End: t.End}
	} else {
		p.diag(SeverityWarning, "Expected '{' or ';' after package name", p.cur(), e.ID)
		e.Spans.Decl = Span{Start: startTok.Start, End: p.toks[p.pos-1].End}
	}
}

func (p *parser) parseNamed(parentID string, startTok Token, kind, direction string) {
	isDef := false
	if p.isIdent("def") {
		p.next()
		isDef = true
	}
	shortName, shortNameSpan := p.readShortName()

	name := ""
	nameSpan := Span{}
	if p.cur().Kind == TokIdent && !p.isIdent("ordered") && !p.isIdent("nonunique") {
		t := p.next()
		name = t.Text
		nameSpan = Span{Start: t.Start, End: t.End}
	}

	e := &Element{
		ID:        "",
		Name:      name,
		Kind:      kind,
		ShortName: shortName,
		IsDef:     isDef,
		ParentID:  parentID,
		Line:      startTok.Line,
		Col:       startTok.Col,
		Direction: direction,
		Spans: Spans{
			Name:      nameSpan,
			ShortName: shortNameSpan,
			BodyOpen:  -1,
			BodyClose: -1,
		},
	}
	e.QName = qnameOf(p.model.ByID[parentID], name)
	if name == "" {
		e.QName = qnameOf(p.model.ByID[parentID], fmt.Sprintf("_%s_%d_%d", kind, startTok.Line, startTok.Col))
		e.Name = ""
	}
	e.ID = e.QName
	p.add(e)

	// Type, specialisation, multiplicity, value and body in a forgiving order.
	if kind == "metadata" && !isDef {
		e.Annotation = &SourceAnnotation{}
	}
	for {
		t := p.cur()
		if t.Kind == TokEOF {
			break
		}
		switch {
		case t.Text == ":":
			p.next()
			prefix := p.cur()
			conjugated := e.Kind == "port" && p.acceptKind(TokPunct, "~")
			typ, span := p.readPath()
			if conjugated && typ != "" {
				typ = "~" + typ
				span.Start = prefix.Start
			}
			e.Type = typ
			e.Spans.Type = span
			if typ == "" {
				p.diag(SeverityError, "Expected a type after ':'", p.cur(), e.ID)
			}
		case e.Annotation != nil && p.isIdent("about"):
			p.annotationTargets(e.Annotation)
		case isDef && t.Text == ":>" || t.Kind == TokIdent && (t.Text == "specializes" || t.Text == "specialises"):
			p.next()
			p.readSpecializations(e)
		case t.Text == ":>>" || (t.Kind == TokIdent && t.Text == "redefines"):
			p.next()
			e.Redefines, e.RedefinitionSpan = p.readPath()
		case t.Text == ":>" || t.Kind == TokIdent && (t.Text == "subsets" || t.Text == "references" || t.Text == "crosses"):
			p.next()
			_, _ = p.readPath()
		case t.Kind == TokPunct && t.Text == "[":
			p.parseMultiplicity(e)
		case p.isIdent("ordered"):
			p.next()
			e.Ordered = true
			e.Spans.Ordered = Span{Start: t.Start, End: t.End}
		case p.isIdent("nonunique"):
			p.next()
			e.Nonunique = true
			e.Spans.Nonunique = Span{Start: t.Start, End: t.End}
		case t.Text == "=":
			p.next()
			value, span := p.readValue()
			e.Value = value
			e.Spans.Value = span
		case t.Text == "{":
			e.Spans.BodyOpen = t.Start
			p.next()
			if kind == "constraint" {
				p.parseConstraintBody(e)
			} else {
				p.parseMembers(e.ID, true)
			}
			if p.pos > 0 && p.toks[p.pos-1].Text == "}" {
				e.Spans.BodyClose = p.toks[p.pos-1].Start
			}
		case t.Text == ";":
			end := p.next().End
			e.Spans.Decl = Span{Start: startTok.Start, End: end}
			return
		case t.Text == "}":
			// Missing semicolon before a closing brace.
			e.Spans.Decl = Span{Start: startTok.Start, End: p.toks[p.pos-1].End}
			return
		default:
			// Unknown suffix: preserve source and expose the projection gap.
			p.unsupported(t, "declaration suffix not yet projected")
			p.diag(SeverityWarning, fmt.Sprintf("Skipping unexpected %q in declaration", t.Text), t, e.ID)
			p.skipDeclaration()
			e.Spans.Decl = Span{Start: startTok.Start, End: p.toks[p.pos-1].End}
			return
		}
		if p.pos > 0 && e.Spans.BodyClose >= 0 && p.toks[p.pos-1].Text == "}" {
			e.Spans.Decl = Span{Start: startTok.Start, End: p.toks[p.pos-1].End}
			return
		}
	}
	if e.Spans.Decl.End == 0 {
		e.Spans.Decl = Span{Start: startTok.Start, End: p.toks[p.pos-1].End}
	}
}

func (p *parser) readSpecializations(e *Element) {
	for {
		name, span := p.readPath()
		if name == "" {
			p.diag(SeverityError, "Expected a type after 'specializes'", p.cur(), e.ID)
			return
		}
		if len(e.specializations) == 0 {
			e.Specializes = name
			e.Spans.Specializes = span
		} else {
			e.Specializes += ", " + name
			e.Spans.Specializes.End = span.End
		}
		e.specializations = append(e.specializations, specialization{name, span})
		if !p.acceptKind(TokPunct, ",") {
			return
		}
	}
}

func (p *parser) readPath() (string, Span) {
	if p.cur().Kind != TokIdent {
		return "", Span{}
	}
	start := p.cur().Start
	var b strings.Builder
	b.WriteString(p.next().Text)
	end := p.toks[p.pos-1].End
	for p.cur().Kind == TokPunct && (p.cur().Text == "::" || p.cur().Text == ".") {
		b.WriteString(p.next().Text)
		if p.cur().Kind != TokIdent {
			p.diag(SeverityError, "Expected a name after path separator", p.cur(), "")
			break
		}
		b.WriteString(p.next().Text)
		end = p.toks[p.pos-1].End
	}
	return b.String(), Span{Start: start, End: end}
}

func (p *parser) readValue() (string, Span) {
	start := p.cur().Start
	end := start
	depth := 0
	for {
		t := p.cur()
		if t.Kind == TokEOF {
			break
		}
		if depth == 0 && (t.Text == ";" || t.Text == "{" || t.Text == "}") {
			break
		}
		switch t.Text {
		case "(", "[", "{":
			depth++
		case ")", "]":
			if depth > 0 {
				depth--
			}
		case "}":
			if depth > 0 {
				depth--
			}
		}
		end = t.End
		p.next()
	}
	raw := strings.TrimSpace(p.src[start:end])
	return raw, Span{Start: start, End: end}
}

func (p *parser) parseDirectedUsage(parentID string, startTok Token, kind, verb string) {
	shortName := p.shortName()
	name := ""
	nameSpan := Span{}
	if p.cur().Kind == TokIdent && !p.isIdent(verb) {
		t := p.next()
		name = t.Text
		nameSpan = Span{Start: t.Start, End: t.End}
	}
	var typ string
	var typeSpan Span
	if (kind == "allocation" || kind == "interface") && p.accept(":") {
		typ, typeSpan = p.readPath()
	}
	if !p.isIdent(verb) {
		if kind == "allocation" {
			p.unsupported(startTok, "only binary allocate/to usages are projected as relationships")
		} else {
			p.diag(SeverityError, "Expected 'connect' in connection", p.cur(), parentID)
		}
		p.skipDeclaration()
		return
	}
	p.next()
	if t := p.cur(); t.Kind == TokPunct && t.Text == "(" {
		p.unsupported(startTok, "parenthesized "+kind+" ends are not projected")
		p.skipDeclaration()
		return
	}
	source := ""
	sourceSpan := Span{}
	for {
		t := p.cur()
		if t.Kind == TokEOF || !t.Quoted && (t.Text == ";" || t.Text == "{" || t.Text == "}" || t.Kind == TokIdent && t.Text == "to") {
			break
		}
		if sourceSpan.Start == 0 && sourceSpan.End == 0 {
			sourceSpan.Start = t.Start
		}
		sourceSpan.End = t.End
		source += t.Text
		p.next()
	}
	if !p.isIdent("to") {
		p.diag(SeverityError, "Expected 'to' in "+kind, p.cur(), parentID)
		p.skipDeclaration()
		return
	}
	p.next()
	target := ""
	targetSpan := Span{}
	for {
		t := p.cur()
		if t.Kind == TokEOF || !t.Quoted && (t.Text == ";" || t.Text == "{" || t.Text == "}") {
			break
		}
		if targetSpan.Start == 0 && targetSpan.End == 0 {
			targetSpan.Start = t.Start
		}
		targetSpan.End = t.End
		target += t.Text
		p.next()
	}
	if kind == "allocation" {
		source, sourceSpan = p.allocatedFeature(sourceSpan)
		target, targetSpan = p.allocatedFeature(targetSpan)
	}

	e := &Element{
		ID:         "",
		Name:       name,
		Kind:       kind,
		ShortName:  shortName,
		ParentID:   parentID,
		Line:       startTok.Line,
		Col:        startTok.Col,
		Type:       typ,
		Source:     source,
		Target:     target,
		SourceSpan: sourceSpan,
		TargetSpan: targetSpan,
		Spans:      Spans{Name: nameSpan, Type: typeSpan, BodyOpen: -1, BodyClose: -1},
	}
	if name == "" {
		if kind == "allocation" {
			e.Name = p.anonymousRelationshipName(p.model.ByID[parentID], kind, source, target)
		} else {
			e.Name = fmt.Sprintf("%s_%d_%d", kind, startTok.Line, startTok.Col)
		}
	}
	e.QName = qnameOf(p.model.ByID[parentID], e.Name)
	e.ID = e.QName
	p.add(e)

	if p.cur().Text == "{" {
		e.Spans.BodyOpen = p.cur().Start
		p.next()
		p.parseMembers(e.ID, true)
		if p.toks[p.pos-1].Text == "}" {
			e.Spans.BodyClose = p.toks[p.pos-1].Start
		}
		e.Spans.Decl = Span{Start: startTok.Start, End: p.toks[p.pos-1].End}
	} else if p.cur().Text == ";" {
		end := p.next().End
		e.Spans.Decl = Span{Start: startTok.Start, End: end}
	} else {
		e.Spans.Decl = Span{Start: startTok.Start, End: p.toks[p.pos-1].End}
	}
	if source == "" || target == "" {
		p.diag(SeverityError, "The "+kind+" is missing a source or target", startTok, e.ID)
	}
}

func (p *parser) parseSatisfy(parentID string, startTok Token, negated bool) {
	requirement := ""
	requirementSpan := Span{}
	for {
		t := p.cur()
		if t.Kind == TokEOF || !t.Quoted && (t.Text == ";" || t.Text == "{" || t.Text == "}" || (t.Kind == TokIdent && t.Text == "by")) {
			break
		}
		if requirementSpan.Start == 0 && requirementSpan.End == 0 {
			requirementSpan.Start = t.Start
		}
		requirementSpan.End = t.End
		requirement += t.Text
		p.next()
	}
	if !p.isIdent("by") {
		p.diag(SeverityError, "Expected 'by' in satisfy", p.cur(), parentID)
		p.skipDeclaration()
		return
	}
	p.next()
	satisfier := ""
	satisfierSpan := Span{}
	for {
		t := p.cur()
		if t.Kind == TokEOF || !t.Quoted && (t.Text == ";" || t.Text == "{" || t.Text == "}") {
			break
		}
		if satisfierSpan.Start == 0 && satisfierSpan.End == 0 {
			satisfierSpan.Start = t.Start
		}
		satisfierSpan.End = t.End
		satisfier += t.Text
		p.next()
	}

	e := &Element{
		ID:              "",
		Name:            fmt.Sprintf("satisfy_%d_%d", startTok.Line, startTok.Col),
		Kind:            "satisfy",
		Negated:         negated,
		ParentID:        parentID,
		Line:            startTok.Line,
		Col:             startTok.Col,
		Requirement:     requirement,
		Satisfier:       satisfier,
		RequirementSpan: requirementSpan,
		SatisfierSpan:   satisfierSpan,
		Spans:           Spans{BodyOpen: -1, BodyClose: -1},
	}
	e.QName = qnameOf(p.model.ByID[parentID], e.Name)
	e.ID = e.QName
	p.add(e)

	if p.cur().Text == "{" {
		e.Spans.BodyOpen = p.cur().Start
		p.next()
		p.parseMembers(e.ID, true)
		if p.toks[p.pos-1].Text == "}" {
			e.Spans.BodyClose = p.toks[p.pos-1].Start
		}
		e.Spans.Decl = Span{Start: startTok.Start, End: p.toks[p.pos-1].End}
	} else if p.cur().Text == ";" {
		end := p.next().End
		e.Spans.Decl = Span{Start: startTok.Start, End: end}
	} else {
		e.Spans.Decl = Span{Start: startTok.Start, End: p.toks[p.pos-1].End}
	}
}

func qnameOf(parent *Element, name string) string {
	if parent == nil || parent.QName == "" {
		return name
	}
	if name == "" {
		return parent.QName
	}
	return parent.QName + "::" + name
}

// Resolve types before projecting relationships. Link a declaration's bases on
// demand when a qualified name traverses it, regardless of source order.
func (p *parser) linkElementTypes(e *Element) {
	if p.linkedElements == nil || p.linkedElements[e] {
		return
	}
	p.linkedElements[e] = true
	if declaring := p.documents[e.File]; declaring != nil {
		p = declaring
	}
	if e.Type != "" {
		e.TypeID = p.resolveType(e, strings.TrimPrefix(e.Type, "~"), e.Spans.Type)
	}
	if len(e.specializations) > 1 {
		e.SpecializesIDs = make([]string, len(e.specializations))
	}
	for i, spec := range e.specializations {
		id := p.resolveType(e, spec.name, spec.span)
		if i == 0 {
			e.SpecializesID = id
		}
		if len(e.SpecializesIDs) != 0 {
			e.SpecializesIDs[i] = id
		}
	}
	if e.Redefines != "" {
		scope := p.model.ByID[e.ParentID]
		if target := p.resolvePath(scope, p.pathTokens(e.RedefinitionSpan, e.Redefines), true, e, true).element; target != nil {
			e.RedefinedID = target.ID
		}
	}
}

func (p *parser) resolveTypes() {
	for _, e := range p.model.Elements {
		p.linkElementTypes(e)
		if e.Type != "" && e.TypeID == "" {
			p.diagRange(SeverityWarning, fmt.Sprintf("Unresolved type '%s'", e.Type), e.Spans.Type, e.ID)
		}
		for i, spec := range e.specializations {
			id := e.SpecializesID
			if len(e.SpecializesIDs) != 0 {
				id = e.SpecializesIDs[i]
			}
			if id == "" {
				p.diagRange(SeverityWarning, fmt.Sprintf("Unresolved specialisation '%s'", spec.name), spec.span, e.ID)
			}
		}
	}
}

// semantic resolves relationships and records non-fatal diagnostics.
func (p *parser) semantic() {
	m := p.model
	for _, e := range m.Elements {
		p.resolveAnnotation(e)
		switch e.Kind {
		case "derivation":
			p.resolveDerivation(e)
		case "connection", "interface", "flow", "binding":
			if e.Kind == "interface" && (e.IsDef || e.Source == "" && e.Target == "") {
				continue
			}
			scope := m.ByID[e.ParentID]
			src, srcTop := p.resolveFeature(scope, e.Source, e.SourceSpan)
			dst, dstTop := p.resolveFeature(scope, e.Target, e.TargetSpan)
			if src == nil {
				p.diagRange(SeverityWarning, fmt.Sprintf("Unresolved %s source '%s'", e.Kind, e.Source), e.SourceSpan, e.ID)
			} else {
				e.SourceID = src.ID
				if srcTop != nil {
					e.SourceNodeID = srcTop.ID
				} else {
					e.SourceNodeID = src.ID
				}
			}
			if dst == nil {
				p.diagRange(SeverityWarning, fmt.Sprintf("Unresolved %s target '%s'", e.Kind, e.Target), e.TargetSpan, e.ID)
			} else {
				e.TargetID = dst.ID
				if dstTop != nil {
					e.TargetNodeID = dstTop.ID
				} else {
					e.TargetNodeID = dst.ID
				}
			}
			if e.Kind == "flow" {
				e.SourcePortID, e.TargetPortID = p.flowPort(scope, e.SourceSpan), p.flowPort(scope, e.TargetSpan)
			}
			// SysML connections may terminate at parts as well as ports.
		case "dependency":
			scope := m.ByID[e.ParentID]
			e.SourceID, e.SourceNodeID = p.dependencyEndpoint(e, scope, e.Source, e.SourceSpan, "source")
			e.TargetID, e.TargetNodeID = p.dependencyEndpoint(e, scope, e.Target, e.TargetSpan, "target")
		case "allocation":
			if !e.IsDef {
				scope := m.ByID[e.ParentID]
				e.SourceID, e.SourceNodeID, e.SourceOccurrenceID = p.allocationEndpoint(e, scope, e.Source, e.SourceSpan, "source")
				e.TargetID, e.TargetNodeID, e.TargetOccurrenceID = p.allocationEndpoint(e, scope, e.Target, e.TargetSpan, "target")
			}
		case "satisfy":
			scope := m.ByID[e.ParentID]
			req, reqNode := p.resolveFeature(scope, e.Requirement, e.RequirementSpan)
			sat, satNode := p.resolveFeature(scope, e.Satisfier, e.SatisfierSpan)
			if req == nil {
				p.diagRange(SeverityWarning, fmt.Sprintf("Unresolved requirement '%s'", e.Requirement), e.RequirementSpan, e.ID)
			} else {
				e.RequirementID = req.ID
				e.TargetID = req.ID
				if reqNode != nil {
					e.TargetNodeID = reqNode.ID
				}
			}
			if sat == nil {
				p.diagRange(SeverityWarning, fmt.Sprintf("Unresolved satisfier '%s'", e.Satisfier), e.SatisfierSpan, e.ID)
			} else {
				e.SatisfierID = sat.ID
				e.SourceID = sat.ID
				if satNode != nil {
					e.SourceNodeID = satNode.ID
				}
			}
		}
		if e.Kind == "connection" || e.Kind == "dependency" {
			p.recordDiagramEndpoints(e)
		}
	}

	p.resolveBehavior()
	p.collectReferences()

	// Resolve requirement documentation through usage types.
	for _, e := range m.Elements {
		e.DocResolved = e.Doc
		if e.Kind == "requirement" && !e.IsDef && e.TypeID != "" && len(e.Documentation) == 0 {
			if def := m.ByID[e.TypeID]; def != nil && def.Doc != "" {
				e.DocResolved = def.Doc
			}
		}
	}

	// Duplicate names inside the same container.
	seen := map[string][]*Element{}
	for _, e := range m.Elements {
		if e.Kind == "root" || e.Name == "" || e.Kind == "satisfy" {
			continue
		}
		key := e.ParentID + "\x00" + e.Name
		seen[key] = append(seen[key], e)
	}
	for _, group := range seen {
		if len(group) > 1 {
			for _, e := range group[1:] {
				p.diagRange(SeverityWarning, fmt.Sprintf("Duplicate name '%s' in the same container", e.Name), e.Spans.Name, e.ID)
			}
		}
	}

	sort.SliceStable(m.Diagnostics, func(i, j int) bool {
		if m.Diagnostics[i].Line != m.Diagnostics[j].Line {
			return m.Diagnostics[i].Line < m.Diagnostics[j].Line
		}
		return m.Diagnostics[i].Column < m.Diagnostics[j].Column
	})
}

func lineCol(src string, offset int) (int, int) {
	if offset < 0 {
		offset = 0
	}
	if offset > len(src) {
		offset = len(src)
	}
	line, col := 1, 1
	for i := 0; i < offset; i++ {
		if src[i] == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}
	return line, col
}
