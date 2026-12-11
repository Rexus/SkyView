package sysml

import (
	"fmt"
	"strings"
)

// PartMove relocates one exact authored declaration in the same source file.
// A caller must still check native bindings and rebase affected saved views.
type PartMove struct {
	Edits          []Edit
	Declaration    Span
	NewDeclaration Span
	Insertion      int
	sourceSize     int
}

// PlanPartMove moves a named part usage into an authored sibling or out to
// its current part owner's parent. Only the destination can gain a new body.
func PlanPartMove(src string, m *Model, id, ownerID string) (PartMove, error) {
	if m == nil || m.Content != src {
		return PartMove{}, fmt.Errorf("reopen the model before moving a part")
	}
	part, owner := m.Element(id), m.Element(ownerID)
	if !ordinaryPartUsage(src, m, part) {
		return PartMove{}, fmt.Errorf("select an authored, named part usage without reference subsetting or redefinition")
	}
	oldOwner := m.Element(part.ParentID)
	if !partMoveOwner(src, m, oldOwner) || !partMoveOwner(src, m, owner) {
		return PartMove{}, fmt.Errorf("both owners must be authored packages, parts, or the root of this file")
	}
	if part == owner || m.ContainsSelection(part, owner) {
		return PartMove{}, fmt.Errorf("a part cannot be moved into itself or a descendant")
	}
	if oldOwner == owner {
		return PartMove{}, fmt.Errorf("the part already belongs to this owner")
	}
	nesting := owner.ParentID == oldOwner.ID && ordinaryPartUsage(src, m, owner)
	lifting := oldOwner.Kind == "part" && oldOwner.ParentID == owner.ID
	if !nesting && !lifting {
		return PartMove{}, fmt.Errorf("select a sibling part or move out to the enclosing owner")
	}
	names := ownerNames(m, owner)
	if names[part.Name] || part.ShortName != "" && names[part.ShortName] {
		return PartMove{}, fmt.Errorf("the destination already owns or inherits a name used by %q", part.Name)
	}

	decl := part.Spans.Decl
	cutStart, cutEnd := expandLineRange(src, decl.Start, decl.End)
	if cutEnd == decl.End || cutStart > 0 && src[cutStart-1] != '\n' {
		// A shared line may contain an adjacent statement or a standalone comment.
		cutStart, cutEnd = decl.Start, decl.End
	}
	insert, prefix, suffix := partMoveInsert(src, m, owner)
	insert.Text = prefix + src[decl.Start:decl.End] + suffix
	if cutStart < insert.End && insert.Start < cutEnd {
		return PartMove{}, fmt.Errorf("the selected declaration overlaps its destination body")
	}
	start := insert.Start + len(prefix)
	if cutEnd <= insert.Start {
		start -= cutEnd - cutStart
	}
	return PartMove{
		Edits: []Edit{{Start: cutStart, End: cutEnd}, insert}, Declaration: decl,
		NewDeclaration: Span{Start: start, End: start + decl.End - decl.Start},
		Insertion:      insert.Start, sourceSize: len(src),
	}, nil
}

func partMoveOwner(src string, m *Model, e *Element) bool {
	if e != nil && e.Kind == "root" && e.ID == m.RootID {
		return true
	}
	if !partMoveAuthored(src, m, e) {
		return false
	}
	return e.Kind == "package" || e.Kind == "part" && (e.IsDef || ordinaryPartUsage(src, m, e))
}

func partMoveAuthored(src string, m *Model, e *Element) bool {
	if e == nil || !m.Owns(e.ID) || e.Implicit || e.DeclarationID != "" || e.Name == "" {
		return false
	}
	decl, name := e.Spans.Decl, e.Spans.Name
	if decl.Start < 0 || name.Start < decl.Start || name.Start >= name.End || name.End >= decl.End || decl.End > len(src) {
		return false
	}
	if e.Spans.BodyOpen < 0 {
		return e.Spans.BodyClose < 0 && src[decl.End-1] == ';'
	}
	return e.Spans.BodyOpen >= name.End && e.Spans.BodyOpen < e.Spans.BodyClose && e.Spans.BodyClose == decl.End-1 &&
		src[e.Spans.BodyOpen] == '{' && src[e.Spans.BodyClose] == '}'
}

func ordinaryPartUsage(src string, m *Model, e *Element) bool {
	if !partMoveAuthored(src, m, e) || e.Kind != "part" || e.IsDef || e.Direction != "" || e.Redefines != "" || e.Specializes != "" {
		return false
	}
	decl, name := e.Spans.Decl, e.Spans.Name
	// The projection does not retain every usage modifier or specialization.
	prefix := Lex(src[decl.Start:name.Start])
	for prefix[0].Kind == TokIdent && !prefix[0].Quoted &&
		(prefix[0].Text == "private" || prefix[0].Text == "protected" || prefix[0].Text == "public") {
		prefix = prefix[1:]
	}
	if prefix[0].Text != "part" || prefix[0].Quoted {
		return false
	}
	if len(prefix) != 2 && (len(prefix) != 5 || prefix[1].Kind != TokPunct || prefix[1].Text != "<" ||
		prefix[2].Start+decl.Start != e.Spans.ShortName.Start || prefix[2].End+decl.Start != e.Spans.ShortName.End ||
		prefix[3].Kind != TokPunct || prefix[3].Text != ">") {
		return false
	}
	end := decl.End
	if e.Spans.BodyOpen >= 0 {
		end = e.Spans.BodyOpen
	}
	for _, token := range Lex(src[name.End:end]) {
		if token.Quoted {
			continue
		}
		switch token.Text {
		case ":>", ":>>", "::>", "subsets", "redefines", "references", "crosses", "specializes", "specialises", "=", ":=", "default":
			return false
		}
	}
	return true
}

func partMoveInsert(src string, m *Model, owner *Element) (Edit, string, string) {
	newline := "\n"
	if first := strings.IndexByte(src, '\n'); first > 0 && src[first-1] == '\r' {
		newline = "\r\n"
	}
	if owner.Kind == "root" {
		prefix := ""
		if !strings.HasSuffix(src, "\n") {
			prefix = newline
		}
		return Edit{Start: len(src), End: len(src)}, prefix, newline
	}
	indent := lineIndentAt(src, owner.Spans.Decl.Start)
	childIndent := indent + "    "
	if parent := m.Element(owner.ParentID); parent != nil && parent.Kind != "root" {
		if unit, ok := strings.CutPrefix(indent, lineIndentAt(src, parent.Spans.Decl.Start)); ok && unit != "" {
			childIndent = indent + unit
		}
	}
	for _, child := range m.Children(owner.ID) {
		start := child.Spans.Decl.Start
		if start <= owner.Spans.BodyOpen || child.Implicit {
			continue
		}
		line := strings.LastIndex(src[:start], "\n") + 1
		if whitespace := src[line:start]; len(whitespace) > len(indent) && strings.HasPrefix(whitespace, indent) &&
			strings.Trim(whitespace, " \t") == "" {
			childIndent = whitespace
			break
		}
	}
	if close := owner.Spans.BodyClose; close >= 0 {
		line := strings.LastIndex(src[:close], "\n") + 1
		if line > owner.Spans.BodyOpen && strings.Trim(src[line:close], " \t") == "" {
			return Edit{Start: line, End: line}, childIndent, newline
		}
		return Edit{Start: close, End: close}, newline + childIndent, newline + indent
	}
	end := owner.Spans.Decl.End
	return Edit{Start: end - 1, End: end}, " {" + newline + childIndent, newline + indent + "}"
}

// Offset maps an original byte anchor to its position after the move. An
// anchor inside the declaration follows the moved bytes, including descendants.
func (p PartMove) Offset(old int) (int, bool) {
	if old >= p.Declaration.Start && old < p.Declaration.End {
		return p.NewDeclaration.Start + old - p.Declaration.Start, true
	}
	return p.outsideOffset(old, false)
}

// Translate maps a nonempty half-open token range. Ranges cutting across a
// source edit do not map to a contiguous slice in the updated source.
func (p PartMove) Translate(span Span) (Span, bool) {
	if span.Start >= span.End {
		return Span{}, false
	}
	if span.Start >= p.Declaration.Start && span.End <= p.Declaration.End {
		delta := p.NewDeclaration.Start - p.Declaration.Start
		return Span{Start: span.Start + delta, End: span.End + delta}, true
	}
	for _, edit := range p.Edits {
		if span.Start < edit.End && span.End > edit.Start {
			return Span{}, false
		}
	}
	start, startOK := p.outsideOffset(span.Start, false)
	end, endOK := p.outsideOffset(span.End, true)
	return Span{Start: start, End: end}, startOK && endOK
}

func (p PartMove) outsideOffset(old int, end bool) (int, bool) {
	if old < 0 || old > p.sourceSize {
		return 0, false
	}
	next := old
	for _, edit := range p.Edits {
		if old < edit.Start || end && old == edit.Start {
			continue
		}
		if old < edit.End {
			return 0, false
		}
		next += len(edit.Text) - (edit.End - edit.Start)
	}
	return next, true
}
