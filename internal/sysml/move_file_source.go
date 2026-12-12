package sysml

import "fmt"

// FileMove carries an exact authored declaration to a different source file.
// Native declaration and reference checks are required before applying it.
type FileMove struct {
	From, To            string
	Source, Destination string
	Declaration         Span
	NewDeclaration      Span
	cut, insert         Edit
}

// FileMoveEligible identifies the package-level parts supported by Move to file.
func FileMoveEligible(m *Model, id string) bool {
	part := m.Element(id)
	return m != nil && part != nil && part.Kind == "part" && partMoveAuthored(m.Content, m, part) &&
		(part.IsDef || ordinaryPartUsage(m.Content, m, part)) && FileMoveOwner(m, part.ParentID)
}

// FileMoveOwner accepts authored package scopes and the file root. Moving a
// part across containing definitions can change its composition semantics.
func FileMoveOwner(m *Model, id string) bool {
	if m == nil {
		return false
	}
	owner := m.Element(id)
	return owner != nil && (owner.Kind == "root" && owner.ID == m.RootID ||
		owner.Kind == "package" && partMoveAuthored(m.Content, m, owner))
}

// PlanFileMove removes a named part from one file and inserts its complete
// declaration into an existing package, a file root, or a new package.
func PlanFileMove(from, to string, source, destination *Model, id, ownerID, packageName string) (FileMove, error) {
	if from == to || !FileMoveEligible(source, id) {
		return FileMove{}, fmt.Errorf("select a named, authored part usage or definition in a file root or package and move it to a different file")
	}
	part := source.Element(id)
	decl := part.Spans.Decl
	cutStart, cutEnd := expandLineRange(source.Content, decl.Start, decl.End)
	if cutEnd == decl.End || cutStart > 0 && source.Content[cutStart-1] != '\n' {
		cutStart, cutEnd = decl.Start, decl.End
	}
	cut := Edit{Start: cutStart, End: cutEnd}
	content, err := ApplyEdits(source.Content, []Edit{cut})
	if err != nil {
		return FileMove{}, err
	}
	insert, prefix, suffix := Edit{}, "", "\n"
	var target string
	if destination == nil {
		if ownerID != "" {
			return FileMove{}, fmt.Errorf("a new file cannot use an owner from another file")
		}
		if packageName != "" {
			tokens := Lex(packageName)
			if len(tokens) != 2 || tokens[0].Kind != TokIdent || !validType("part", packageName) {
				return FileMove{}, fmt.Errorf("enter one legal SysML package name")
			}
			prefix, suffix = "package "+packageName+" {\n    ", "\n}\n"
		}
	} else {
		if ownerID == "" {
			ownerID = destination.RootID
		}
		if packageName != "" || !FileMoveOwner(destination, ownerID) {
			return FileMove{}, fmt.Errorf("choose a package or the root of the destination file")
		}
		owner := destination.Element(ownerID)
		names := ownerNames(destination, owner)
		// A project-level root sees declarations in sibling files. The native
		// check handles global uniqueness without treating the move itself as a collision.
		if owner.Kind != "root" && (names[part.Name] || part.ShortName != "" && names[part.ShortName]) {
			return FileMove{}, fmt.Errorf("the destination already owns a name used by %q", part.Name)
		}
		target = destination.Content
		insert, prefix, suffix = partMoveInsert(target, destination, owner)
	}
	insert.Text = prefix + source.Content[decl.Start:decl.End] + suffix
	target, err = ApplyEdits(target, []Edit{insert})
	if err != nil {
		return FileMove{}, err
	}
	start := insert.Start + len(prefix)
	return FileMove{
		From: from, To: to, Source: content, Destination: target, Declaration: decl,
		NewDeclaration: Span{Start: start, End: start + decl.End - decl.Start}, cut: cut, insert: insert,
	}, nil
}

// Translate maps a span to its authored post-move location. A declaration's
// descendants follow its bytes. Other ranges shift only around the two edits.
func (m FileMove) Translate(file string, span Span) (string, Span, bool) {
	if span.Start < 0 || span.End < span.Start {
		return "", Span{}, false
	}
	if file == m.From && span.Start >= m.Declaration.Start && span.Start < m.Declaration.End && span.End <= m.Declaration.End {
		delta := m.NewDeclaration.Start - m.Declaration.Start
		return m.To, Span{Start: span.Start + delta, End: span.End + delta}, true
	}
	var edit Edit
	switch file {
	case m.From:
		edit = m.cut
	case m.To:
		edit = m.insert
	default:
		return file, span, true
	}
	if span.Start >= edit.End {
		delta := len(edit.Text) - (edit.End - edit.Start)
		return file, Span{Start: span.Start + delta, End: span.End + delta}, true
	}
	if span.End <= edit.Start {
		return file, span, true
	}
	return "", Span{}, false
}
