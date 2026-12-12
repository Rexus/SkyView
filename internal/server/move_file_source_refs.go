package server

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/sysml"
)

type moveFilePositions struct {
	move     sysml.FileMove
	rewrites map[string][]partMoveRewrite
}

func (p moveFilePositions) anchor(old partMoveAnchor) (partMoveAnchor, bool, bool) {
	file, span, ok := p.move.Translate(old.file, old.span)
	if !ok {
		return partMoveAnchor{}, false, false
	}
	return translateMoveReference(partMoveAnchor{file, span, old.decl}, p.rewrites[file])
}

func (p moveFilePositions) declarationMap(before, after partMoveIndex) map[int]int {
	mapped := make(map[int]int, len(before.declarations))
	for id, declaration := range before.declarations {
		if translated, _, ok := p.anchor(declaration); ok {
			mapped[id] = after.sites[translated]
		}
	}
	return mapped
}

func (p moveFilePositions) rewrite(files map[string]string) error {
	for file, rewrites := range p.rewrites {
		edits := make([]sysml.Edit, 0, len(rewrites))
		for _, rewrite := range rewrites {
			edits = append(edits, rewrite.edit)
		}
		updated, err := sysml.ApplyEdits(files[file], edits)
		if err != nil {
			return fmt.Errorf("cannot safely update references in %s: %w", file, err)
		}
		files[file] = updated
	}
	return nil
}

func (p moveFilePositions) verify(before, after partMoveIndex, moved, owner int, ownerName, newName string,
	newPackage bool) error {
	mapped := p.declarationMap(before, after)
	oldName := before.symbols[moved].QualifiedName
	if mapped[moved] == 0 || after.symbols[mapped[moved]].QualifiedName != newName {
		return fmt.Errorf("the native checker could not match the moved declaration at its intended destination")
	}
	wantDeclarations := len(before.declarations)
	if newPackage {
		wantDeclarations++
		for id, declaration := range after.declarations {
			if declaration.file == p.move.To && after.symbols[id].Kind == "Package" && after.symbols[id].QualifiedName == ownerName {
				owner = id
				break
			}
		}
	} else if owner != 0 {
		owner = mapped[owner]
	}
	if owner == 0 && ownerName != "" || owner != 0 && after.symbols[owner].QualifiedName != ownerName || !after.partBelongsTo(mapped[moved], owner) {
		return fmt.Errorf("the native checker could not confirm the intended owner of the moved declaration")
	}
	if len(after.declarations) != wantDeclarations {
		return fmt.Errorf("the move would add or remove a declaration beyond the requested change")
	}
	seen := make(map[int]bool, len(before.declarations))
	for id, declaration := range before.declarations {
		old, next := before.symbols[id], after.symbols[mapped[id]]
		name := old.QualifiedName
		inside := declaration.file == p.move.From && declaration.span.Start >= p.move.Declaration.Start && declaration.span.End <= p.move.Declaration.End
		if inside {
			name = remapMovedQualifiedName(name, oldName, newName)
		}
		if mapped[id] == 0 || seen[mapped[id]] || old.Kind != next.Kind || name != next.QualifiedName {
			return fmt.Errorf("the move would lose or change an authored declaration in %s", declaration.file)
		}
		seen[mapped[id]] = true
		oldTypes := make([]string, len(old.Types))
		for i, oldType := range old.Types {
			oldTypes[i] = remapMovedQualifiedName(oldType, oldName, newName)
		}
		if !slices.Equal(slices.Sorted(slices.Values(oldTypes)), slices.Sorted(slices.Values(next.Types))) {
			return fmt.Errorf("the move would change the type of %s", old.QualifiedName)
		}
	}
	for _, site := range before.references {
		anchor, qualifier, ok := p.anchor(site.anchor)
		if ok && (qualifier || samePartMoveBinding(site.native.Symbol, after.sites[anchor], before, after, mapped)) {
			continue
		}
		return fmt.Errorf("moving this declaration would change a reference at %s:%d:%d", site.anchor.file, site.native.Line, site.native.Column)
	}
	return nil
}

func remapMovedQualifiedName(name, oldName, newName string) string {
	if name == oldName || strings.HasPrefix(name, oldName+"::") {
		return newName + name[len(oldName):]
	}
	return name
}

func (p *moveFileSourcePlan) translate(file string, span sysml.Span) (string, sysml.Span, bool) {
	anchor, qualifier, ok := p.positions.anchor(partMoveAnchor{file: file, span: span})
	return anchor.file, anchor.span, ok && !qualifier
}

func (p *moveFileSourcePlan) offset(file string, offset int) (string, int, bool) {
	name, span, ok := p.translate(file, sysml.Span{Start: offset, End: offset})
	return name, span.Start, ok
}

func (p *moveFileSourcePlan) projectMovedDeclarations(before *sysml.Model, part *sysml.Element) error {
	after := sysml.ParseProject(p.destination, p.candidate[p.destination], p.candidate)
	type projection struct {
		start int
		kind  string
		isDef bool
	}
	projected := make(map[projection]*sysml.Element)
	for _, next := range after.Elements {
		if !next.Implicit && next.Spans.Decl.End > next.Spans.Decl.Start {
			projected[projection{next.Spans.Decl.Start, next.Kind, next.IsDef}] = next
		}
	}
	for _, old := range before.Elements {
		decl := old.Spans.Decl
		if old.Implicit || decl.End <= decl.Start || decl.Start < part.Spans.Decl.Start || decl.End > part.Spans.Decl.End {
			continue
		}
		file, start, ok := p.offset(p.positions.move.From, decl.Start)
		if !ok || file != p.destination {
			continue
		}
		if next := projected[projection{start, old.Kind, old.IsDef}]; next != nil {
			if old.ID == part.ID && old.Name == next.Name {
				p.newElementID = next.ID
			}
		}
	}
	if p.newElementID == "" {
		return fmt.Errorf("the moved declaration could not be located in the destination model")
	}
	return nil
}
