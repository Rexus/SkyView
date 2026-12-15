package sysml

import "fmt"

// IsCaseMemberKind identifies the declaration edits that use a selected native ID.
func IsCaseMemberKind(kind string) bool {
	return kind == "actor" || kind == "subject" || kind == "objective"
}

func authorCaseMember(src string, before *Model, owner *Element, req ElementDeclaration) (string, *Model, string, error) {
	wantOwner := "use case"
	if req.Kind == "objective" {
		wantOwner = "verification"
	}
	if !before.Owns(owner.ID) || owner.IsDef || owner.Implicit || owner.DeclarationID != "" ||
		owner.Spans.Name.End <= owner.Spans.Name.Start || authoredKind(owner.Kind) != wantOwner {
		return "", before, "", fmt.Errorf("select a writable %s usage in this file", wantOwner)
	}
	if req.IsDef || req.WithDefinition || req.Type != "" || req.Value != "" || req.Doc != "" || req.About != "" || req.CommentText != "" {
		return "", before, "", fmt.Errorf("choose a declaration by identity for this case member")
	}
	target := before.Element(req.TargetID)
	if !relationshipEndpoint(target, owner) || target.DeclarationID != "" || !relationshipVisibleFrom(src, before, owner, target) {
		return "", before, "", fmt.Errorf("select a named declaration visible from this case")
	}
	reference := relationshipReference(src, before, owner, target, true)
	if reference == "" {
		return "", before, "", fmt.Errorf("the selected declaration cannot be referenced from this case")
	}
	switch req.Kind {
	case "actor":
		if target.Kind != "part" || !target.IsDef || !validSimpleName(req.Name) || ownerNames(before, owner)[req.Name] {
			return "", before, "", fmt.Errorf("enter a unique actor name and select a visible part definition")
		}
		text := "actor " + req.Name + " : " + reference + ";"
		return addCaseMember(src, before, owner, text, func(after *Model) *Element {
			actor := DeclaredChild(after, owner.ID, req.Name)
			if actor != nil && actor.Kind == "actor" && !actor.IsDef && actor.TypeID == target.ID {
				return actor
			}
			return nil
		})
	case "subject":
		if target.Kind != "part" || target.IsDef {
			return "", before, "", fmt.Errorf("choose an existing part usage for the subject")
		}
		return bindCaseSubject(src, before, owner, target, req.Name, reference)
	default:
		if target.Kind != "requirement" || target.IsDef || req.Name != "" {
			return "", before, "", fmt.Errorf("select a requirement usage for the verification objective")
		}
		if _, err := soleCaseMember(before, owner, "objective", false); err != nil {
			return "", before, "", err
		}
		return addCaseMember(src, before, owner, "objective { verify "+reference+"; }", func(after *Model) *Element {
			for _, objective := range after.Children(owner.ID) {
				if objective.Kind != "objective" || objective.IsDef {
					continue
				}
				for _, link := range after.Children(objective.ID) {
					if link.Kind == "verify" && link.SourceID == owner.ID && link.RequirementID == target.ID {
						return objective
					}
				}
			}
			return nil
		})
	}
}

// A subject or objective can be inherited. Preserve those definitions and make
// an explicit graphical edit only when the local case is unambiguous.
func soleCaseMember(model *Model, owner *Element, kind string, allowExisting bool) (*Element, error) {
	var found *Element
	pending := []*Element{owner}
	seen := map[string]bool{}
	for len(pending) > 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if current == nil || seen[current.ID] {
			continue
		}
		seen[current.ID] = true
		for _, child := range model.Children(current.ID) {
			if child.Kind != kind {
				continue
			}
			if !allowExisting || found != nil || current != owner || child.Implicit || child.IsDef {
				return nil, fmt.Errorf("the case already has an inherited or authored %s; use Code for this edit", kind)
			}
			found = child
		}
		for id := range current.inheritedIDs() {
			pending = append(pending, model.Element(id))
		}
	}
	return found, nil
}

func bindCaseSubject(src string, before *Model, owner, target *Element, name, reference string) (string, *Model, string, error) {
	subject, err := soleCaseMember(before, owner, "subject", true)
	if err != nil {
		return "", before, "", err
	}
	var edited string
	var typeID string
	if subject != nil {
		if subject.Name == "" || name != "" && name != subject.Name {
			return "", before, "", fmt.Errorf("keep the existing subject name or edit it in Code")
		}
		name, typeID = subject.Name, subject.TypeID
		if subject.Type != "" && (typeID == "" || typeID != target.TypeID) {
			return "", before, "", fmt.Errorf("choose a part usage of the existing subject type or edit the type in Code")
		}
		if subject.ValueID == target.ID {
			return src, before, subject.ID, nil
		}
		edited, err = updateSubjectBinding(src, subject, reference)
	} else {
		if name == "" {
			name = "system"
		}
		if !validSimpleName(name) || ownerNames(before, owner)[name] {
			return "", before, "", fmt.Errorf("enter a unique subject name")
		}
		text := "subject " + name
		if target.Type != "" {
			typ := before.Element(target.TypeID)
			if typ == nil || typ.Kind != "part" || !typ.IsDef || !relationshipVisibleFrom(src, before, owner, typ) {
				return "", before, "", fmt.Errorf("the selected part has no visible part definition for its subject type")
			}
			typeReference := relationshipReference(src, before, owner, typ, true)
			if typeReference == "" {
				return "", before, "", fmt.Errorf("the subject type cannot be referenced from this case")
			}
			text, typeID = text+" : "+typeReference, typ.ID
		}
		edited, err = insertFirstCaseSubject(src, owner, text+" = "+reference+";")
	}
	if err != nil {
		return "", before, "", err
	}
	return validateCaseMember(before, edited, func(after *Model) *Element {
		member := DeclaredChild(after, owner.ID, name)
		if member != nil && member.Kind == "subject" && !member.IsDef && member.TypeID == typeID && member.ValueID == target.ID {
			return member
		}
		return nil
	})
}

func insertFirstCaseSubject(src string, owner *Element, text string) (string, error) {
	indent := lineIndentAt(src, owner.Spans.Decl.Start)
	childIndent := indent + "    "
	if owner.Spans.BodyOpen < 0 || owner.Spans.BodyClose < 0 {
		return insertChild(src, owner, text, indent, childIndent)
	}
	start := owner.Spans.BodyOpen + 1
	text = "\n" + childIndent + text
	if start == owner.Spans.BodyClose {
		text += "\n" + indent
	} else if src[start] != '\n' && src[start] != '\r' {
		text += "\n" + childIndent
	}
	return ApplyEdits(src, []Edit{{Start: start, End: start, Text: text}})
}

func updateSubjectBinding(src string, subject *Element, reference string) (string, error) {
	if subject.Value != "" {
		span := subject.Spans.Value
		tokens := Lex(src[span.Start:span.End])
		tokens = tokens[:len(tokens)-1]
		for len(tokens) > 0 && tokens[0].Kind == TokComment {
			tokens = tokens[1:]
		}
		for len(tokens) > 0 && tokens[len(tokens)-1].Kind == TokComment {
			tokens = tokens[:len(tokens)-1]
		}
		if len(tokens)%2 == 0 {
			return "", fmt.Errorf("edit the complex subject binding in Code")
		}
		for i, token := range tokens {
			if i%2 == 0 && token.Kind == TokIdent || i%2 != 0 && token.Kind == TokPunct && (token.Text == "." || token.Text == "::") {
				continue
			}
			return "", fmt.Errorf("edit the complex subject binding in Code")
		}
		return ApplyEdits(src, []Edit{{Start: span.Start + tokens[0].Start, End: span.Start + tokens[len(tokens)-1].End, Text: reference}})
	}
	end := subject.Spans.BodyOpen
	if end < 0 {
		end = subject.Spans.Decl.End - 1
		if end < subject.Spans.Name.End || src[end] != ';' {
			return "", fmt.Errorf("edit the subject binding in Code")
		}
	}
	start, insert := subject.Spans.Name.End, subject.Spans.Name.End
	for _, token := range Lex(src[start:end]) {
		if token.Kind != TokComment && token.Kind != TokEOF {
			insert = start + token.End
		}
	}
	return ApplyEdits(src, []Edit{{Start: insert, End: insert, Text: " = " + reference}})
}

func addCaseMember(src string, before *Model, owner *Element, text string, resolved func(*Model) *Element) (string, *Model, string, error) {
	indent := lineIndentAt(src, owner.Spans.Decl.Start)
	edited, err := insertChild(src, owner, text, indent, indent+"    ")
	if err != nil {
		return "", before, "", err
	}
	return validateCaseMember(before, edited, resolved)
}

func validateCaseMember(before *Model, edited string, resolved func(*Model) *Element) (string, *Model, string, error) {
	after, err := ValidateEdit(before, edited)
	if err != nil {
		return "", after, "", err
	}
	member := resolved(after)
	if member == nil {
		return "", after, "", fmt.Errorf("the case member does not resolve to the selected declaration")
	}
	return edited, after, member.ID, nil
}
