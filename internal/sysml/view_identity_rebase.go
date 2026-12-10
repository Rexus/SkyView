package sysml

import (
	"fmt"
	"net/url"
	"strings"
)

// RebaseViewIdentity carries a saved selection through a verified source edit.
// The caller translates authored declarations by their source anchors. Each
// inherited path segment must still select its corresponding declaration.
func RebaseViewIdentity(before, after *Model, key string, translate func(*Element) *Element) (string, error) {
	old, err := before.Select(key)
	if err != nil {
		return "", err
	}
	if old.DeclarationID == "" {
		next := translate(old)
		if next == nil {
			return "", fmt.Errorf("could not match declaration for %q after the rename", key)
		}
		for _, candidate := range []string{key, next.QName, next.ViewKey()} {
			if strings.HasPrefix(key, fileSelector) && !strings.HasPrefix(candidate, fileSelector) {
				continue
			}
			if e, err := after.Select(candidate); err == nil && e.ID == next.ID {
				return candidate, nil
			}
		}
		return "", fmt.Errorf("could not preserve declaration selector %q", key)
	}
	encoded := strings.TrimPrefix(old.ID, occurrenceSelector)
	base, chain, ok := strings.Cut(encoded, "#")
	anchorKey, err := url.PathUnescape(base)
	if !ok || err != nil {
		return "", fmt.Errorf("invalid canonical occurrence for %q", key)
	}
	oldAnchor, err := before.Select(anchorKey)
	if err != nil {
		return "", err
	}
	newAnchor := translate(oldAnchor)
	if newAnchor == nil {
		return "", fmt.Errorf("could not match occurrence owner for %q after the rename", key)
	}
	oldParser, newParser := parser{model: before}, parser{model: after}
	oldOwner, newOwner := oldAnchor, newAnchor
	var names []string
	for _, escaped := range strings.Split(chain, "/") {
		name, decodeErr := url.PathUnescape(escaped)
		if decodeErr != nil || name == "" {
			return "", fmt.Errorf("invalid occurrence member for %q", key)
		}
		oldMember := oldParser.member(oldOwner, name, nil, map[*Element]bool{}).element
		if oldMember == nil {
			return "", fmt.Errorf("unresolved occurrence member for %q", key)
		}
		newMember := translate(oldMember)
		if newMember == nil {
			return "", fmt.Errorf("could not match occurrence member for %q after the rename", key)
		}
		resolve := func(name string) *Element {
			return newParser.member(newOwner, name, nil, map[*Element]bool{}).element
		}
		if resolve(name) != newMember {
			name = newParser.redefinedName(newMember)
			if name == "" || resolve(name) != newMember {
				return "", fmt.Errorf("renaming would change the occurrence selection %q", key)
			}
		}
		names = append(names, name)
		oldOwner, newOwner = oldMember, newMember
	}
	next, err := newParser.viewPath(newAnchor, names)
	if err != nil || next.DeclarationID != newOwner.ID {
		return "", fmt.Errorf("renaming would change the occurrence identity %q", key)
	}
	if unchanged, err := after.Select(key); err == nil && unchanged.ID == next.ID {
		return key, nil
	}
	return next.ID, nil
}
