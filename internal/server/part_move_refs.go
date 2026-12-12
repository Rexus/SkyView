package server

import (
	"fmt"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/internal/sysml"
)

type partMoveAnchor struct {
	file string
	span sysml.Span
	decl bool
}

type partMoveSite struct {
	anchor partMoveAnchor
	native standards.SourceSite
}

type partMoveIndex struct {
	sites        map[partMoveAnchor]int
	declarations map[int]partMoveAnchor
	references   []partMoveSite
	symbols      map[int]standards.SourceSymbol
}

func (index partMoveIndex) owner(file string, element *sysml.Element) (int, bool) {
	if element != nil && element.Kind == "root" {
		return 0, true
	}
	if element == nil {
		return 0, false
	}
	id := index.sites[partMoveAnchor{file, element.Spans.Name, true}]
	return id, id != 0 && index.symbols[id].QualifiedName != ""
}

func (index partMoveIndex) partBelongsTo(part, owner int) bool {
	name := index.symbols[part].QualifiedName
	start, ok := partMoveQualifiedName(name)
	if !ok {
		return false
	}
	if start == 0 {
		return owner == 0
	}
	prefix := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(name[:start]), "::"))
	return owner != 0 && prefix == index.symbols[owner].QualifiedName
}

func indexPartMove(files map[string]string, native standards.SourceIndex) (partMoveIndex, error) {
	if native.ReferencesIncomplete {
		return partMoveIndex{}, fmt.Errorf("The project reference index reached its limit.")
	}
	result := partMoveIndex{
		sites: make(map[partMoveAnchor]int), declarations: make(map[int]partMoveAnchor),
		symbols: make(map[int]standards.SourceSymbol, len(native.Symbols)),
	}
	for _, symbol := range native.Symbols {
		result.symbols[symbol.ID] = symbol
	}
	offsets := make(map[string]map[int]int)
	for _, site := range native.Sites {
		if offsets[site.File] == nil {
			offsets[site.File] = make(map[int]int)
		}
		offsets[site.File][site.From] = -1
		offsets[site.File][site.To] = -1
	}
	for name, positions := range offsets {
		source, ok := files[name]
		if !ok {
			return partMoveIndex{}, fmt.Errorf("The checker indexed a file outside the project.")
		}
		position := 0
		for offset, char := range source {
			if _, needed := positions[position]; needed {
				positions[position] = offset
			}
			position++
			if char > 0xffff {
				position++
			}
		}
		positions[position] = len(source)
	}
	for _, site := range native.Sites {
		positions := offsets[site.File]
		from, to := positions[site.From], positions[site.To]
		if from < 0 || to <= from {
			return partMoveIndex{}, fmt.Errorf("The checker returned an invalid reference range in %s.", site.File)
		}
		anchor := partMoveAnchor{site.File, sysml.Span{Start: from, End: to}, site.Declaration}
		if prior := result.sites[anchor]; prior != 0 && site.Symbol != 0 && prior != site.Symbol {
			return partMoveIndex{}, fmt.Errorf("The checker returned competing bindings at %s:%d:%d.", site.File, site.Line, site.Column)
		}
		if site.Symbol == 0 {
			continue
		}
		result.sites[anchor] = site.Symbol
		if site.Declaration {
			result.declarations[site.Symbol] = anchor
		} else {
			result.references = append(result.references, partMoveSite{anchor, site})
		}
	}
	return result, nil
}

type partMovePositions struct {
	file     string
	move     sysml.PartMove
	rewrites map[string][]partMoveRewrite
}

type partMoveRewrite struct {
	edit sysml.Edit
	// leaf identifies the old terminal token in the relocated text. All
	// preceding tokens in a rewritten qualified name are lookup qualifiers.
	leaf      sysml.Span
	newLeafAt int
}

func (p partMovePositions) offset(file string, old int) (int, bool) {
	if old < 0 {
		return 0, false
	}
	if file == p.file {
		var ok bool
		if old, ok = p.move.Offset(old); !ok {
			return 0, false
		}
	}
	delta := 0
	for _, rewrite := range p.rewrites[file] {
		switch {
		case old <= rewrite.edit.Start:
			return old + delta, true
		case old < rewrite.edit.End:
			return 0, false
		default:
			delta += len(rewrite.edit.Text) - (rewrite.edit.End - rewrite.edit.Start)
		}
	}
	return old + delta, true
}

// A rewritten lookup can replace namespace tokens. Its terminal reference
// must still bind to the exact declaration matched by source identity.
func (p partMovePositions) anchor(old partMoveAnchor) (next partMoveAnchor, qualifier, ok bool) {
	next = old
	if old.file == p.file {
		span, ok := p.move.Translate(old.span)
		if !ok {
			return next, false, false
		}
		next.span = span
	}
	return translateMoveReference(next, p.rewrites[old.file])
}

func translateMoveReference(next partMoveAnchor, rewrites []partMoveRewrite) (partMoveAnchor, bool, bool) {
	span, delta := next.span, 0
	for _, rewrite := range rewrites {
		edit := rewrite.edit
		if span.Start >= edit.End {
			delta += len(edit.Text) - (edit.End - edit.Start)
			continue
		}
		if span.End <= edit.Start {
			break
		}
		if next.decl || span.Start < edit.Start || span.End > edit.End {
			return next, false, false
		}
		if span != rewrite.leaf {
			return next, true, true
		}
		next.span = sysml.Span{Start: edit.Start + delta + rewrite.newLeafAt, End: edit.Start + delta + len(edit.Text)}
		return next, false, true
	}
	next.span = sysml.Span{Start: span.Start + delta, End: span.End + delta}
	return next, false, true
}

func (p partMovePositions) declarationMap(before, after partMoveIndex) map[int]int {
	mapped := make(map[int]int, len(before.declarations))
	for id, declaration := range before.declarations {
		next, _, ok := p.anchor(declaration)
		if ok {
			mapped[id] = after.sites[next]
		}
	}
	return mapped
}

func (p partMovePositions) verify(before, after partMoveIndex, moved, owner int) error {
	mapped := p.declarationMap(before, after)
	if mapped[moved] == 0 || after.symbols[mapped[moved]].Kind != "PartUsage" ||
		owner != 0 && mapped[owner] == 0 || !after.partBelongsTo(mapped[moved], mapped[owner]) {
		return fmt.Errorf("The native checker could not match the moved part to its original declaration under the selected owner.")
	}
	for id, declaration := range before.declarations {
		if mapped[id] == 0 || before.symbols[id].Kind != after.symbols[mapped[id]].Kind {
			return fmt.Errorf("The move would lose an authored declaration in %s.", declaration.file)
		}
	}
	for _, site := range before.references {
		anchor, qualifier, ok := p.anchor(site.anchor)
		if ok && (qualifier || samePartMoveBinding(site.native.Symbol, after.sites[anchor], before, after, mapped)) {
			continue
		}
		return fmt.Errorf("Moving this part would change a reference at %s:%d:%d. Update that reference before moving the part.",
			site.anchor.file, site.native.Line, site.native.Column)
	}
	return nil
}

func samePartMoveBinding(old, target int, before, after partMoveIndex, mapped map[int]int) bool {
	if target == 0 {
		return false
	}
	if _, authored := before.declarations[old]; authored {
		return target == mapped[old]
	}
	return samePartMoveSymbol(before.symbols[old], after.symbols[target])
}

func (p partMovePositions) planRewrites(files map[string]string, before, after partMoveIndex) map[string][]partMoveRewrite {
	return planMoveReferenceRewrites(files, before, after, p.declarationMap(before, after), p.anchor)
}

func planMoveReferenceRewrites(files map[string]string, before, after partMoveIndex, mapped map[int]int,
	translate func(partMoveAnchor) (partMoveAnchor, bool, bool)) map[string][]partMoveRewrite {
	rewrites := make(map[string][]partMoveRewrite)
	tokens := make(map[string][]sysml.Token)
	candidates := make(map[partMoveAnchor]partMoveSite, len(before.references))
	for _, reference := range before.references {
		candidates[reference.anchor] = reference
	}
	seen := make(map[partMoveAnchor]bool)
	for _, site := range before.references {
		name := site.anchor.file
		if site.native.Alias || !strings.HasSuffix(name, ".sysml") {
			continue
		}
		anchor, _, ok := translate(site.anchor)
		if !ok || samePartMoveBinding(site.native.Symbol, after.sites[anchor], before, after, mapped) {
			continue
		}
		if tokens[name] == nil {
			tokens[name] = sysml.Lex(files[name])
		}
		path, terminal, ok := partMoveQualifiedPath(tokens[name], site.anchor.span)
		if !ok {
			continue
		}
		key := partMoveAnchor{name, path, false}
		if seen[key] {
			continue
		}
		seen[key] = true
		leaf, found := candidates[partMoveAnchor{name, terminal, false}]
		if !found || leaf.native.Alias {
			continue
		}
		beforeSymbol := before.symbols[leaf.native.Symbol]
		symbol := beforeSymbol
		if _, authored := before.declarations[leaf.native.Symbol]; authored {
			symbol = after.symbols[mapped[leaf.native.Symbol]]
		}
		leafAt, ok := partMoveQualifiedName(symbol.QualifiedName)
		if !ok || files[name][path.Start:path.End] == symbol.QualifiedName {
			continue
		}
		newPath, _, pathOK := translate(key)
		newLeaf, _, leafOK := translate(leaf.anchor)
		if !pathOK || !leafOK || newPath.file != newLeaf.file {
			continue
		}
		rewrites[newPath.file] = append(rewrites[newPath.file], partMoveRewrite{
			edit: sysml.Edit{Start: newPath.span.Start, End: newPath.span.End, Text: symbol.QualifiedName},
			leaf: newLeaf.span, newLeafAt: leafAt,
		})
	}
	for _, edits := range rewrites {
		slices.SortFunc(edits, func(a, b partMoveRewrite) int { return a.edit.Start - b.edit.Start })
	}
	return rewrites
}

func partMoveQualifiedPath(tokens []sysml.Token, span sysml.Span) (path, leaf sysml.Span, ok bool) {
	index, found := slices.BinarySearchFunc(tokens, span.Start, func(token sysml.Token, start int) int { return token.Start - start })
	if !found || tokens[index].Kind != sysml.TokIdent || tokens[index].End != span.End {
		return path, leaf, false
	}
	first, last := index, index
	for first >= 2 && tokens[first-1].Text == "::" && tokens[first-2].Kind == sysml.TokIdent {
		first -= 2
	}
	for last+2 < len(tokens) && tokens[last+1].Text == "::" && tokens[last+2].Kind == sysml.TokIdent {
		last += 2
	}
	// A member after a dot is resolved on its receiver. Replacing it by a
	// namespace reference could silently discard the receiver's identity.
	if first > 0 && (tokens[first-1].Text == "." || tokens[first-1].Text == "::") {
		return path, leaf, false
	}
	return sysml.Span{Start: tokens[first].Start, End: tokens[last].End},
		sysml.Span{Start: tokens[last].Start, End: tokens[last].End}, true
}

func partMoveQualifiedName(name string) (int, bool) {
	tokens := sysml.Lex(name)
	if len(tokens) < 2 || len(tokens)%2 != 0 || tokens[0].Start != 0 {
		return 0, false
	}
	for index, token := range tokens[:len(tokens)-1] {
		if index%2 == 0 {
			if token.Kind != sysml.TokIdent || token.Error != "" {
				return 0, false
			}
		} else if token.Kind != sysml.TokPunct || token.Text != "::" {
			return 0, false
		}
	}
	leaf := tokens[len(tokens)-2]
	return leaf.Start, leaf.End == len(name)
}
