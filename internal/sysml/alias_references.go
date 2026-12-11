package sysml

import "slices"

// Alias memberships remain in source. Their target names still participate in
// reference checks even though the memberships are not projected as elements.
type scopedAliasTarget struct {
	parentID string
	path     []Token
	absolute bool
}

func (p *parser) recordAliasTarget(parentID string) {
	p.skipAliasComments()
	p.recordUnprojectedName(parentID)
	p.skipAliasComments()
	if !p.accept("for") {
		return
	}
	p.skipAliasComments()
	absolute := p.accept("$")
	if absolute {
		p.skipAliasComments()
		if !p.accept("::") {
			return
		}
		p.skipAliasComments()
	}
	var path []Token
	for p.cur().Kind == TokIdent && p.cur().Error == "" {
		path = append(path, p.next())
		p.skipAliasComments()
		if p.cur().Kind != TokPunct || p.cur().Text != "::" {
			break
		}
		path = append(path, p.next())
		p.skipAliasComments()
	}
	if len(path)%2 == 1 && p.cur().Kind == TokPunct && (p.cur().Text == ";" || p.cur().Text == "{") {
		p.aliasTargets = append(p.aliasTargets, scopedAliasTarget{parentID, path, absolute})
	}
}

func (p *parser) skipAliasComments() {
	for p.cur().Kind == TokComment {
		p.next()
	}
}

func (p *parser) recordUnprojectedName(parentID string) {
	short := p.shortName()
	p.skipAliasComments()
	if p.model.unprojectedNames == nil {
		p.model.unprojectedNames = make(map[string][]string)
	}
	if short != "" {
		p.model.unprojectedNames[parentID] = append(p.model.unprojectedNames[parentID], short)
	}
	if p.cur().Kind == TokIdent && !p.isIdent("for") && !p.isIdent("about") {
		p.model.unprojectedNames[parentID] = append(p.model.unprojectedNames[parentID], p.next().Text)
	}
}

func (p *parser) collectAliasReferences() {
	lookup := *p
	lookup.aliasLookup = true
	for _, target := range p.aliasTargets {
		scope := p.model.ByID[target.parentID]
		if target.absolute {
			scope = p.model.Elements[0]
		}
		p.referenceTokensUsing(target.path, 0, func(tokens []Token) *Element {
			return lookup.resolvePath(scope, tokens, true, nil, !target.absolute).element
		})
	}
}

// Opaque names may shadow declarations that the projection can see. Decline
// that binding rather than treating an outer declaration as the alias target.
func (p *parser) opaqueMember(owner *Element, name string) bool {
	if owner.Kind == "root" && p.documents != nil {
		for _, document := range p.documents {
			if slices.Contains(document.model.unprojectedNames[owner.ID], name) {
				return true
			}
		}
		return false
	}
	document := p.documents[owner.File]
	if document == nil {
		document = p
	}
	return slices.Contains(document.model.unprojectedNames[owner.ID], name)
}
