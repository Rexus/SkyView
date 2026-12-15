package sysml

import (
	"fmt"
	"iter"
	"net/url"
	"slices"
	"strings"
)

const fileSelector = "file:"
const occurrenceSelector = "occurrence:"

// ViewKey identifies a declaration by its owning file when the projection has
// project context. Occurrences already carry the full path of their usage.
func (e *Element) ViewKey() string {
	if e.DeclarationID != "" {
		return e.ID
	}
	if e.File != "" {
		return fileSelector + url.PathEscape(e.File) + "#" + e.QName
	}
	return e.QName
}

func (m *Model) declarations() iter.Seq[*Element] {
	return func(yield func(*Element) bool) {
		for _, group := range [][]*Element{m.Elements, m.External} {
			for _, e := range group {
				if e.Kind != "root" && !yield(e) {
					return
				}
			}
		}
	}
}

// Select resolves native declarations and view-local inherited occurrences.
// File names qualify a declaration within the existing snapshot only.
func (m *Model) Select(key string) (*Element, error) {
	if key == "" {
		return nil, fmt.Errorf("empty model identity")
	}
	p := parser{model: m}
	if encoded, ok := strings.CutPrefix(key, occurrenceSelector); ok {
		base, chain, valid := strings.Cut(encoded, "#")
		anchorKey, err := url.PathUnescape(base)
		if !valid || err != nil || strings.HasPrefix(anchorKey, occurrenceSelector) {
			return nil, fmt.Errorf("invalid occurrence identity %q", key)
		}
		anchor, err := m.selectDeclaration(anchorKey)
		if err != nil {
			return nil, err
		}
		names := strings.Split(chain, "/")
		for i, name := range names {
			names[i], err = url.PathUnescape(name)
			if err != nil || names[i] == "" {
				return nil, fmt.Errorf("invalid occurrence identity %q", key)
			}
		}
		element, err := p.viewPath(anchor, names)
		if err != nil {
			return nil, err
		}
		if element.DeclarationID == "" {
			return nil, fmt.Errorf("occurrence identity %q no longer refers to an inherited member", key)
		}
		return p.bindViewRelationship(element, anchor, names), nil
	}
	element, err := m.selectDeclaration(key)
	if element != nil || err != nil {
		return element, err
	}
	// A native qualified name can also reach an inherited member through a
	// specific usage. Preserve that path alongside the declaration.
	tokens := p.pathTokens(Span{}, key)
	if len(tokens) >= 3 && len(tokens)%2 == 1 && tokens[0].Kind == TokIdent {
		names := make([]string, 0, len(tokens)/2)
		for i := 1; i < len(tokens); i += 2 {
			if tokens[i].Kind != TokPunct || tokens[i].Text != "::" && tokens[i].Text != "." || tokens[i+1].Kind != TokIdent {
				return nil, fmt.Errorf("model identity %q not found", key)
			}
			names = append(names, tokens[i+1].Text)
		}
		var roots memberMatch
		for e := range m.declarations() {
			if e.ParentID == "root" && e.Name == tokens[0].Text {
				roots = roots.merge(memberMatch{element: e})
			}
		}
		if roots.ambiguous {
			return nil, fmt.Errorf("ambiguous model identity %q", key)
		}
		if roots.element != nil {
			element, err := p.viewPath(roots.element, names)
			if err != nil {
				return nil, err
			}
			return p.bindViewRelationship(element, roots.element, names), nil
		}
	}
	return nil, fmt.Errorf("model identity %q not found", key)
}

func (m *Model) selectDeclaration(key string) (*Element, error) {
	file, name, qualified := "", key, false
	if raw, ok := strings.CutPrefix(key, fileSelector); ok {
		var encoded string
		encoded, name, qualified = strings.Cut(raw, "#")
		var err error
		file, err = url.PathUnescape(encoded)
		if err != nil || !qualified || file == "" || name == "" {
			return nil, fmt.Errorf("invalid file-qualified model identity %q", key)
		}
	}
	var match memberMatch
	for e := range m.declarations() {
		if qualified && e.File == file && e.QName == name || !qualified && (e.QName == name || e.ShortName == name) {
			match = match.merge(memberMatch{element: e})
		}
	}
	if match.ambiguous {
		return nil, fmt.Errorf("ambiguous model identity %q", key)
	}
	if match.element == nil && qualified {
		return nil, fmt.Errorf("model identity %q not found in the project", key)
	}
	return match.element, nil
}

func occurrenceKey(anchor *Element, memberNames []string) string {
	escaped := make([]string, len(memberNames))
	for i, name := range memberNames {
		escaped[i] = url.PathEscape(name)
	}
	return occurrenceSelector + url.PathEscape(anchor.ViewKey()) + "#" + strings.Join(escaped, "/")
}

func (p *parser) viewPath(anchor *Element, names []string) (*Element, error) {
	return p.walkViewPath(anchor, names, nil)
}

func (p *parser) walkViewPath(anchor *Element, names []string, visit func(*Element, string) bool) (*Element, error) {
	if anchor == nil {
		return nil, fmt.Errorf("occurrence anchor is missing from the project")
	}
	current, owner := anchor, anchor
	var contextNames, ancestors []string
	for _, name := range names {
		match := p.member(current, name, nil, map[*Element]bool{})
		if match.ambiguous {
			return nil, fmt.Errorf("ambiguous member %q of %s", name, current.QName)
		}
		if match.element == nil {
			return nil, fmt.Errorf("member %q not found in %s", name, current.QName)
		}
		current = match.element
		id := current.ID
		if len(contextNames) == 0 && current.ParentID == owner.ID {
			owner = current
		} else {
			parent := owner.ID
			if len(contextNames) != 0 {
				parent = occurrenceKey(owner, contextNames)
			}
			ancestors = append(ancestors, parent)
			contextNames = append(contextNames, name)
			if visit != nil {
				id = occurrenceKey(owner, contextNames)
			}
		}
		if visit != nil && !visit(current, id) {
			return nil, fmt.Errorf("member %q does not match its relationship declaration", name)
		}
	}
	if len(contextNames) == 0 {
		return current, nil
	}
	result := *current
	result.ID = occurrenceKey(owner, contextNames)
	result.DeclarationID = current.ID
	result.ParentID = ancestors[len(ancestors)-1]
	result.viewAncestors = ancestors
	result.Name = contextNames[len(contextNames)-1]
	result.QName = owner.QName + "::" + strings.Join(contextNames, "::")
	return &result, nil
}

// ContainsSelection checks declaration ownership or the explicit occurrence
// path. An inherited declaration's original owner is not its view container.
func (m *Model) ContainsSelection(parent, child *Element) bool {
	if slices.Contains(child.viewAncestors, parent.ID) {
		return true
	}
	for e := m.Element(child.ParentID); e != nil; e = m.Element(e.ParentID) {
		if e.ID == parent.ID {
			return true
		}
	}
	if len(child.viewAncestors) > 1 {
		for e := m.Element(child.viewAncestors[0]); e != nil; e = m.Element(e.ParentID) {
			if e.ID == parent.ID {
				return true
			}
		}
	}
	return false
}

// ViewMembers lists unambiguous effective members of a selected occurrence.
// Resolve each candidate with the same direct/redefined/inherited precedence as
// source references, and do not add contextual elements to the source model.
func (m *Model) ViewMembers(parent *Element) []*Element {
	p := parser{model: m}
	owner := parent
	if parent.DeclarationID != "" {
		owner = m.Element(parent.DeclarationID)
	}
	names := p.memberNames(owner)
	slices.Sort(names)
	result := make([]*Element, 0, len(names))
	for _, name := range names {
		var element *Element
		var err error
		if parent.DeclarationID == "" {
			element, err = p.viewPath(parent, []string{name})
		} else {
			element, err = m.Select(parent.ID + "/" + url.PathEscape(name))
		}
		if err == nil {
			result = append(result, element)
		}
	}
	return result
}

func (p *parser) memberNames(owner *Element) []string {
	var names []string
	seen := map[string]bool{}
	visited := map[string]bool{}
	var collect func(*Element)
	collect = func(e *Element) {
		if e == nil || visited[e.ID] {
			return
		}
		visited[e.ID] = true
		for _, child := range p.model.Children(e.ID) {
			if name := p.redefinedName(child); name != "" && !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
		for base := range e.inheritedIDs() {
			collect(p.model.Element(base))
		}
	}
	collect(owner)
	return names
}

// EffectiveMembers keeps declaration IDs for native port attachment and exposes
// the effective name when an anonymous redefinition supplies the feature.
func (m *Model) EffectiveMembers(owner *Element, kind string) []*Element {
	if owner.DeclarationID != "" {
		owner = m.Element(owner.DeclarationID)
	}
	p := parser{model: m}
	var result []*Element
	for _, name := range p.memberNames(owner) {
		match := p.member(owner, name, nil, map[*Element]bool{})
		if match.element == nil || match.element.Kind != kind {
			continue
		}
		element := match.element
		if element.Name != name {
			effective := *element
			effective.Name = name
			element = &effective
		}
		result = append(result, element)
	}
	return result
}
