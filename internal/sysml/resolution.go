package sysml

import "strings"

type scopedImport struct {
	parent, path string
	tokens       []Token
	wildcard     bool
}

func (p *parser) recordImport(parent string, toks []Token) {
	i := 0
	for i < len(toks) && toks[i].Text != "import" {
		i++
	}
	if i == len(toks) {
		return
	}
	toks = toks[i+1:]
	var b strings.Builder
	for _, t := range toks {
		b.WriteString(t.Text)
	}
	path := b.String()
	wildcard := len(toks) > 2 && toks[len(toks)-1].Kind == TokPunct && toks[len(toks)-1].Text == "*" &&
		toks[len(toks)-2].Text == "::"
	if wildcard {
		path = strings.TrimSuffix(path, "::*")
		toks = toks[:len(toks)-2]
	}
	p.imports = append(p.imports, scopedImport{parent, path, toks, wildcard})
}

type memberMatch struct {
	element   *Element
	ambiguous bool
}

func (m memberMatch) found() bool {
	return m.element != nil || m.ambiguous
}

func (m memberMatch) merge(next memberMatch) memberMatch {
	if m.ambiguous || next.ambiguous || m.element != nil && next.element != nil && m.element != next.element {
		return memberMatch{ambiguous: true}
	}
	if next.element != nil {
		return next
	}
	return m
}

func (p *parser) directMember(owner *Element, name string, omit *Element) memberMatch {
	if p.aliasLookup && p.opaqueMember(owner, name) {
		return memberMatch{ambiguous: true}
	}
	if owner.Kind == "root" && p.rootMembers != nil {
		var found memberMatch
		for _, child := range p.rootMembers[name] {
			if child != omit {
				found = found.merge(memberMatch{element: child})
			}
		}
		if p.aliasLookup {
			for _, document := range p.documents {
				for _, id := range document.model.Elements[0].Children {
					if child := p.model.ByID[id]; child != nil && child != omit && child.ShortName == name {
						found = found.merge(memberMatch{element: child})
					}
				}
			}
		}
		return found
	}
	var found memberMatch
	for _, id := range owner.Children {
		child := p.model.ByID[id]
		if child == nil || child == omit {
			continue
		}
		if child.Name == name || p.aliasLookup && child.ShortName == name || child.Name == "" && child.Redefines != "" && p.redefinedName(child) == name {
			found = found.merge(memberMatch{element: child})
		}
	}
	return found
}

func (p *parser) redefinedName(e *Element) string {
	seen := map[*Element]bool{}
	for e != nil && !seen[e] {
		if e.Name != "" {
			return e.Name
		}
		seen[e] = true
		p.linkElementTypes(e)
		e = p.model.ByID[e.RedefinedID]
	}
	return ""
}

func (p *parser) member(owner *Element, name string, omit *Element, visited map[*Element]bool) memberMatch {
	if owner == nil || visited[owner] {
		return memberMatch{}
	}
	visited[owner] = true
	if direct := p.directMember(owner, name, omit); direct.found() {
		return direct
	}
	p.linkElementTypes(owner)
	var found memberMatch
	for id := range owner.inheritedIDs() {
		found = found.merge(p.member(p.model.ByID[id], name, omit, visited))
		if found.ambiguous {
			break
		}
	}
	return found
}

func (p *parser) lexicalMember(owner *Element, name string, omit *Element, followImports bool) memberMatch {
	for ; owner != nil; owner = p.model.ByID[owner.ParentID] {
		if owner.Kind == "root" {
			owner = p.model.Elements[0]
		}
		if match := p.member(owner, name, omit, map[*Element]bool{}); match.found() {
			return match
		}
		if !followImports {
			continue
		}
		var found memberMatch
		for _, imp := range p.imports {
			if imp.parent != owner.ID || len(imp.tokens) == 0 ||
				!imp.wildcard && imp.tokens[len(imp.tokens)-1].Text != name {
				continue
			}
			// Import names are scoped where they are declared. Avoid recursively
			// reapplying imports while resolving the namespace named by an import.
			imported := p.resolvePath(owner, imp.tokens, true, omit, false)
			if imported.ambiguous {
				return memberMatch{ambiguous: true}
			}
			if imported.element == nil {
				continue
			}
			match := memberMatch{element: imported.element}
			if imp.wildcard {
				match = p.member(imported.element, name, omit, map[*Element]bool{})
			}
			found = found.merge(match)
		}
		if found.found() {
			return found
		}
	}
	return memberMatch{}
}

type pathMatch struct {
	memberMatch
	anchor  *Element
	context *Element
	bound   bool
}

// The first segment establishes the lexical binding. Subsequent segments can
// traverse that member's declarations and bases only, even when lookup fails.
func (p *parser) resolvePath(scope *Element, tokens []Token, qualifiedOnly bool, omit *Element, followImports bool) pathMatch {
	if len(tokens) == 0 || len(tokens)%2 == 0 || tokens[0].Kind != TokIdent {
		return pathMatch{}
	}
	for i := 1; i < len(tokens); i += 2 {
		sep := tokens[i]
		if sep.Kind != TokPunct || sep.Text != "::" && (qualifiedOnly || sep.Text != ".") || tokens[i+1].Kind != TokIdent {
			return pathMatch{}
		}
	}
	result := pathMatch{memberMatch: p.lexicalMember(scope, tokens[0].Text, omit, followImports)}
	result.bound = result.found()
	var dotted bool
	for i := 1; i < len(tokens) && result.element != nil; i += 2 {
		parent := result.element
		if !dotted && tokens[i].Text == "." {
			result.anchor = parent
			dotted = true
		}
		result.memberMatch = p.member(parent, tokens[i+1].Text, omit, map[*Element]bool{})
		if result.context == nil && result.element != nil && result.element.ParentID != parent.ID {
			result.context = parent
		}
	}
	if result.anchor == nil {
		result.anchor = result.element
	}
	return result
}

func (p *parser) pathTokens(span Span, fallback string) []Token {
	raw := fallback
	if span.End > span.Start {
		raw = p.src[span.Start:span.End]
	}
	lexed := Lex(raw)
	tokens := lexed[:0]
	for _, token := range lexed[:len(lexed)-1] {
		if token.Kind != TokComment {
			tokens = append(tokens, token)
		}
	}
	if len(tokens) > 0 && tokens[0].Kind == TokPunct && tokens[0].Text == "~" {
		tokens = tokens[1:]
	}
	return tokens
}

// The lightweight projection recognizes a finite library subset. Full library
// semantics remain the responsibility of a native SysML validator.
func libraryType(path string) bool {
	if strings.HasPrefix(path, "ScalarValues::") {
		return scalarTypes[strings.TrimPrefix(path, "ScalarValues::")]
	}
	_, ok := quantityTypes[path]
	return ok
}

func (p *parser) resolveType(e *Element, path string, span Span) string {
	match := p.resolvePath(p.model.ByID[e.ParentID], p.pathTokens(span, path), true, e, true)
	if match.element != nil {
		return match.element.ID
	}
	if match.bound {
		return ""
	}
	if libraryType(path) || scalarTypes[path] {
		return "builtin:" + path
	}
	for scope := e; scope != nil; scope = p.model.ByID[scope.ParentID] {
		for _, imp := range p.imports {
			if imp.parent != scope.ID {
				continue
			}
			candidate := imp.path
			if imp.wildcard {
				candidate += "::" + path
			} else if len(imp.tokens) == 0 || imp.tokens[len(imp.tokens)-1].Text != path {
				continue
			}
			if libraryType(candidate) {
				return "builtin:" + candidate
			}
		}
	}
	return ""
}

func (p *parser) resolveFeature(scope *Element, path string, span Span) (*Element, *Element) {
	match := p.resolvePath(scope, p.pathTokens(span, path), false, nil, true)
	if match.anchor == match.element && match.context != nil {
		return match.element, match.context
	}
	return match.element, match.anchor
}

func (p *parser) dependencyEndpoint(e, scope *Element, path string, span Span, role string) (string, string) {
	match := p.resolvePath(scope, p.pathTokens(span, path), true, nil, true)
	if match.element == nil {
		problem := "Unresolved"
		if match.ambiguous {
			problem = "Ambiguous"
		}
		p.diagRange(SeverityWarning, problem+" dependency "+role+" '"+path+"'", span, e.ID)
		return "", ""
	}
	if match.context == nil {
		return match.element.ID, ""
	}
	// Retain the native declaration ID for references. Draw the relationship
	// on the usage through which the inherited member was qualified.
	for node := match.context; node != nil && node != scope && node.Kind != "root"; node = p.model.ByID[node.ParentID] {
		if node.ParentID == scope.ID {
			return match.element.ID, node.ID
		}
	}
	return match.element.ID, match.context.ID
}

func (p *parser) collectReferences() {
	for _, e := range p.model.Elements {
		scope := p.model.ByID[e.ParentID]
		p.referenceMultiplicityBounds(scope, e)
		for _, span := range []Span{e.RedefinitionSpan, e.Spans.Type} {
			p.referencePath(scope, span, e, true)
		}
		for _, spec := range e.specializations {
			p.referencePath(scope, spec.span, e, true)
		}
		if e.Kind == "derivation" && e.TypeID == "" {
			continue
		}
		for _, span := range []Span{e.SourceSpan, e.TargetSpan, e.RequirementSpan, e.SatisfierSpan} {
			p.referencePath(scope, span, nil, e.Kind == "dependency")
		}
		if e.Annotation != nil {
			for _, target := range e.Annotation.Targets {
				p.referencePath(scope, target.span, e, true)
			}
		}
	}
	p.collectAliasReferences()
}

func (p *parser) referencePath(scope *Element, span Span, omit *Element, qualifiedOnly bool) {
	if span.End <= span.Start {
		return
	}
	p.referenceTokens(scope, p.pathTokens(span, ""), span.Start, omit, qualifiedOnly)
}

func (p *parser) referenceTokens(scope *Element, tokens []Token, offset int, omit *Element, qualifiedOnly bool) {
	p.referenceTokensUsing(tokens, offset, func(prefix []Token) *Element {
		return p.resolvePath(scope, prefix, qualifiedOnly, omit, true).element
	})
}

func (p *parser) referenceTokensUsing(tokens []Token, offset int, resolve func([]Token) *Element) {
	for i, t := range tokens {
		if t.Kind != TokIdent {
			continue
		}
		if ref := resolve(tokens[:i+1]); ref != nil {
			p.model.References = append(p.model.References, Reference{Span{offset + t.Start, offset + t.End}, ref.ID})
		}
	}
}
