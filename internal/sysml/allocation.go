package sysml

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

func (p *parser) allocatedFeature(span Span) (string, Span) {
	tokens := p.pathTokens(span, "")
	for _, token := range tokens {
		if token.Kind == TokPunct && token.Text == "::>" {
			span.Start += token.End
			break
		}
	}
	return strings.TrimSpace(p.src[span.Start:span.End]), span
}

func (p *parser) anonymousAllocationName(owner *Element, source, target string) string {
	hash := sha256.New()
	for _, path := range []string{source, target} {
		for _, token := range Lex(path) {
			fmt.Fprintf(hash, "%d:%t:%q\n", token.Kind, token.Quoted, token.Text)
		}
	}
	base := fmt.Sprintf("_allocation_%x", hash.Sum(nil)[:8])
	name := base
	for i := 2; p.model.Element(qnameOf(owner, name)) != nil && p.model.Element(qnameOf(owner, name)).ParentID == owner.ID; i++ {
		name = fmt.Sprintf("%s_%d", base, i)
	}
	return name
}

func (p *parser) allocationEndpoint(relation, scope *Element, path string, span Span, role string) (declaration, node, occurrence string) {
	tokens := p.pathTokens(span, path)
	match := p.resolvePath(scope, tokens, false, nil, true)
	if match.element == nil {
		reason := "Unresolved"
		if match.ambiguous {
			reason = "Ambiguous"
		}
		p.diagRange(SeverityWarning, fmt.Sprintf("%s allocation %s %q", reason, role, path), span, relation.ID)
		return "", "", ""
	}
	if match.context == nil {
		return match.element.ID, match.element.ID, ""
	}
	anchor := p.lexicalMember(scope, tokens[0].Text, nil, true).element
	names := make([]string, 0, len(tokens)/2)
	for i := 2; i < len(tokens); i += 2 {
		names = append(names, tokens[i].Text)
	}
	selected, err := p.viewPath(anchor, names)
	if err != nil || selected.DeclarationID == "" {
		p.diagRange(SeverityWarning, fmt.Sprintf("Unresolved allocation %s occurrence %q", role, path), span, relation.ID)
		return "", "", ""
	}
	if p.model.Occurrences == nil {
		p.model.Occurrences = map[string]*Element{}
	}
	p.model.Occurrences[selected.ID] = selected
	return selected.DeclarationID, selected.viewAncestors[0], selected.ID
}
