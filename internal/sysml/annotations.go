package sysml

import (
	"fmt"
	"strings"
)

// SourceAnnotation describes a named native annotating element. Documentation
// annotations are kept separately on the element they document.
type SourceAnnotation struct {
	Text    string             `json:"text,omitempty"`
	Locale  string             `json:"locale,omitempty"`
	Targets []AnnotationTarget `json:"targets,omitempty"`
	content Span
}

type AnnotationTarget struct {
	Reference string `json:"reference"`
	ID        string `json:"id,omitempty"`
	span      Span
}

func (p *parser) annotationTargets(annotation *SourceAnnotation) {
	if !p.accept("about") {
		return
	}
	for {
		_, span := p.readPath()
		if span.Start >= span.End {
			p.diag(SeverityError, "Expected an annotated element after 'about' or ','", p.cur(), "")
			break
		}
		annotation.Targets = append(annotation.Targets, AnnotationTarget{
			Reference: p.src[span.Start:span.End], span: span,
		})
		if !p.accept(",") {
			break
		}
	}
}

func (p *parser) parseCommentAnnotation(parentID string, start Token) {
	p.next()
	short, shortSpan := p.readShortName()
	var name Token
	if p.cur().Kind == TokIdent && !p.isIdent("about") && !p.isIdent("locale") &&
		(p.cur().Quoted || validSimpleName(p.cur().Text)) {
		name = p.next()
	}
	annotation := &SourceAnnotation{}
	p.annotationTargets(annotation)
	if p.accept("locale") {
		if p.cur().Kind != TokString {
			p.diag(SeverityError, "Expected a quoted locale in comment", p.cur(), parentID)
			return
		}
		annotation.Locale = strings.Trim(p.next().Text, `"`)
	}
	body := p.cur()
	if !isComment(body) || len(body.Text) < 4 || !strings.HasSuffix(body.Text, "*/") {
		p.diag(SeverityError, "Comment is missing its closed block comment body", body, parentID)
		return
	}
	p.next()
	if name.Text == "" {
		// An unnamed comment has no graphical identity and does not affect execution.
		return
	}
	annotation.Text = DocText(body.Text)
	annotation.content = Span{Start: body.Start, End: body.End}
	id := qnameOf(p.model.ByID[parentID], name.Text)
	p.add(&Element{
		ID: id, QName: id, Name: name.Text, ShortName: short, Kind: "comment",
		ParentID: parentID, Line: start.Line, Col: start.Col, Annotation: annotation,
		Spans: Spans{
			Decl: Span{Start: start.Start, End: body.End}, Name: Span{Start: name.Start, End: name.End},
			ShortName: shortSpan, BodyOpen: -1, BodyClose: -1,
		},
	})
}

func (p *parser) namedMetadataUsage() bool {
	offset := 0
	if p.cur().Text == "<" && !p.cur().Quoted {
		offset = 3 // short-name brackets and the short name
	}
	return p.peek(offset).Kind == TokIdent && p.peek(offset+1).Text == ":" && !p.peek(offset+1).Quoted
}

func (p *parser) resolveAnnotation(e *Element) {
	annotation := e.Annotation
	if annotation == nil {
		return
	}
	owner := p.model.Element(e.ParentID)
	if len(annotation.Targets) == 0 && owner != nil && owner.Kind != "root" {
		annotation.Targets = []AnnotationTarget{{Reference: owner.QName, ID: owner.ID}}
	}
	for i := range annotation.Targets {
		target := &annotation.Targets[i]
		if target.span.Start == target.span.End {
			continue
		}
		if resolved := p.resolvePath(owner, p.pathTokens(target.span, ""), true, e, true).element; resolved != nil {
			target.ID = resolved.ID
		} else {
			p.diagRange(SeverityWarning, fmt.Sprintf("Unresolved annotation target '%s'", target.Reference), target.span, e.ID)
		}
	}
}

func insertSourceAnnotation(src string, m *Model, owner *Element, req ElementDeclaration) (string, error) {
	if !validSimpleName(req.Name) || ownerNames(m, owner)[req.Name] {
		return "", fmt.Errorf("choose a unique SysML annotation name")
	}
	var about string
	if req.About != "" {
		target := m.Element(req.About)
		if target == nil || !m.Owns(target.ID) || target.ParentID != owner.ID || target.Implicit ||
			target.Spans.Name.End <= target.Spans.Name.Start {
			return "", fmt.Errorf("select a named, owned annotation target in the same model container")
		}
		about = " about " + src[target.Spans.Name.Start:target.Spans.Name.End]
	}
	indent := lineIndentAt(src, owner.Spans.Decl.Start)
	childIndent := indent + "    "
	if owner.Kind == "root" {
		childIndent = ""
	}
	kind := authoredKind(req.Kind)
	if kind == "comment" {
		if req.IsDef || req.Type != "" || req.Value != "" || req.Doc != "" {
			return "", fmt.Errorf("a comment has a text body and optional annotated element")
		}
		body := trimDocLines(req.CommentText)
		if strings.Contains(body, "*/") {
			return "", fmt.Errorf("comment text may not contain '*/'")
		}
		return insertChild(src, owner, "comment "+req.Name+about+" "+formatDocComment(body, childIndent), indent, childIndent)
	}
	typ := strings.TrimSpace(req.Type)
	if !validType("metadata", typ) || req.Doc != "" || req.Value != "" {
		return "", fmt.Errorf("choose a named metadata definition for this annotation")
	}
	return insertChild(src, owner, "metadata "+req.Name+" : "+typ+about+";", indent, childIndent)
}

func checkMetadataMarker(m *Model, element *Element) error {
	definition := m.Element(element.TypeID)
	if definition == nil || definition.Kind != "metadata" || !definition.IsDef ||
		definition.Specializes != "" || len(m.Children(definition.ID)) != 0 || len(m.unprojectedNames[definition.ID]) != 0 {
		return fmt.Errorf("choose a marker metadata definition without additional features or specializations")
	}
	return nil
}

// SetCommentText changes only the block body, preserving name, locale and targets.
func SetCommentText(src string, m *Model, id, text string) (string, error) {
	element := m.Element(id)
	if element == nil || !m.Owns(id) || element.Implicit || element.Kind != "comment" || element.Annotation == nil {
		return "", fmt.Errorf("choose a named comment in the current SysML file")
	}
	body := element.Annotation.content
	text = trimDocLines(text)
	if strings.Contains(text, "*/") {
		return "", fmt.Errorf("comment text may not contain '*/'")
	}
	if body.Start >= body.End {
		return "", fmt.Errorf("the comment body could not be located")
	}
	if text == element.Annotation.Text {
		return src, nil
	}
	indent := lineIndentAt(src, element.Spans.Decl.Start)
	return ApplyEdits(src, []Edit{{Start: body.Start, End: body.End, Text: formatDocComment(text, indent)}})
}
