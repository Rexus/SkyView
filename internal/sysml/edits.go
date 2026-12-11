package sysml

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Edit replaces bytes [Start, End) with Text.
type Edit struct {
	Start int
	End   int
	Text  string
}

var identRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// KerML names can be basic or single-quoted. A type edit replaces one qualified reference.
const typeName = `(?:[A-Za-z_][A-Za-z0-9_]*|'(?:[^'\\\p{C}]|\\['"bftn\\])*')`

var typeRe = regexp.MustCompile(`^` + typeName + `(?:[ \t]*::[ \t]*` + typeName + `)*$`)
var pathRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*(::[A-Za-z_][A-Za-z0-9_]*)?(\.[A-Za-z_][A-Za-z0-9_]*)*$`)

func validType(kind, name string) bool {
	if kind == "port" {
		name = strings.TrimSpace(strings.TrimPrefix(name, "~"))
	}
	if !typeRe.MatchString(name) {
		return false
	}
	for _, token := range Lex(name) {
		if token.Kind == TokIdent && (token.Quoted && token.Text == "" || !token.Quoted && !validSimpleName(token.Text)) {
			return false
		}
	}
	return true
}

// ApplyEdits applies non-overlapping edits to src.
func ApplyEdits(src string, edits []Edit) (string, error) {
	if len(edits) == 0 {
		return src, nil
	}
	sort.Slice(edits, func(i, j int) bool { return edits[i].Start < edits[j].Start })
	prevEnd := 0
	for _, e := range edits {
		if e.Start < 0 || e.End < e.Start || e.End > len(src) {
			return "", fmt.Errorf("invalid edit range [%d,%d)", e.Start, e.End)
		}
		if e.Start < prevEnd {
			return "", fmt.Errorf("overlapping edits at byte %d", e.Start)
		}
		prevEnd = e.End
	}
	var b strings.Builder
	last := 0
	for _, e := range edits {
		b.WriteString(src[last:e.Start])
		b.WriteString(e.Text)
		last = e.End
	}
	b.WriteString(src[last:])
	return b.String(), nil
}

// RenameElement changes an element's name and updates obvious references.
func RenameElement(src string, m *Model, id, newName string) (string, error) {
	e := m.Element(id)
	if e == nil {
		return "", fmt.Errorf("element not found")
	}
	if e.Kind == "root" {
		return "", fmt.Errorf("the root cannot be renamed")
	}
	if !validSimpleName(newName) {
		return "", fmt.Errorf("invalid SysML identifier %q", newName)
	}
	if e.Spans.Name.Start == e.Spans.Name.End {
		return "", fmt.Errorf("element has no name in the source")
	}
	if owner := m.Element(e.ParentID); newName != e.Name && owner != nil && ownerNames(m, owner)[newName] {
		return "", fmt.Errorf("%q is already used in this scope", newName)
	}
	edits := []Edit{{Start: e.Spans.Name.Start, End: e.Spans.Name.End, Text: newName}}
	seen := map[Span]bool{e.Spans.Name: true}
	for _, ref := range m.References {
		if ref.ElementID == e.ID && !seen[ref.Span] {
			edits = append(edits, Edit{Start: ref.Span.Start, End: ref.Span.End, Text: newName})
			seen[ref.Span] = true
		}
	}
	return ApplyEdits(src, edits)
}

// SetType sets or removes an element's type.
func SetType(src string, m *Model, id, typ string) (string, error) {
	e := m.Element(id)
	if e == nil {
		return "", fmt.Errorf("element not found")
	}
	if isRelationship(e) || e.Kind == "root" || e.Kind == "package" || e.Kind == "entry" || e.Kind == "comment" ||
		e.Kind == "constraint" && (e.Name == "" || e.ConstraintRole != "") {
		return "", fmt.Errorf("cannot set a type on a %s", e.Kind)
	}
	if e.IsDef {
		return "", fmt.Errorf("type applies to usages. Edit definition specialization in Code")
	}
	typ = strings.TrimSpace(typ)
	if e.Kind == "metadata" {
		if e.Spans.BodyOpen >= 0 {
			return "", fmt.Errorf("edit the type of metadata with a body in Code")
		}
		if typ == "" {
			return "", fmt.Errorf("a metadata annotation requires a metadata type")
		}
	}
	if typ != "" && !validType(e.Kind, typ) {
		return "", fmt.Errorf("invalid type %q", typ)
	}
	if typ == "" {
		if e.Spans.Type.Start < e.Spans.Type.End {
			// Remove the colon too, when present.
			start := e.Spans.Type.Start
			for start > 0 && (src[start-1] == ' ' || src[start-1] == '\t') {
				start--
			}
			if start > 0 && src[start-1] == ':' {
				start--
			}
			return ApplyEdits(src, []Edit{{Start: start, End: e.Spans.Type.End, Text: ""}})
		}
		return src, nil
	}
	if e.Spans.Type.Start < e.Spans.Type.End {
		return ApplyEdits(src, []Edit{{Start: e.Spans.Type.Start, End: e.Spans.Type.End, Text: typ}})
	}
	insert := e.Spans.Name.End
	if insert == 0 {
		return "", fmt.Errorf("element has no name anchor")
	}
	return ApplyEdits(src, []Edit{{Start: insert, End: insert, Text: " : " + typ}})
}

// SetValue sets or removes a feature value (attributes, constants, ...).
func SetValue(src string, m *Model, id, value string) (string, error) {
	e := m.Element(id)
	if e == nil {
		return "", fmt.Errorf("element not found")
	}
	if isRelationship(e) || e.Kind == "root" || e.Kind == "package" || e.Kind == "constraint" || e.Kind == "entry" ||
		e.Kind == "comment" || e.Kind == "metadata" {
		return "", fmt.Errorf("cannot set a value on a %s", e.Kind)
	}
	value = strings.TrimSpace(value)
	if strings.ContainsAny(value, "\n;") || strings.Contains(value, "*/") {
		return "", fmt.Errorf("value may not contain newlines, semicolons or comment terminators")
	}
	if value == "" {
		if e.Spans.Value.Start < e.Spans.Value.End {
			start := e.Spans.Value.Start
			for start > 0 && (src[start-1] == ' ' || src[start-1] == '\t') {
				start--
			}
			if start > 0 && src[start-1] == '=' {
				start--
			}
			return ApplyEdits(src, []Edit{{Start: start, End: e.Spans.Value.End, Text: ""}})
		}
		return src, nil
	}
	if e.Spans.Value.Start < e.Spans.Value.End {
		return ApplyEdits(src, []Edit{{Start: e.Spans.Value.Start, End: e.Spans.Value.End, Text: value}})
	}
	insert := max(e.Spans.Name.End, e.Spans.Type.End, e.RedefinitionSpan.End, e.multiplicityDecl.End, e.Spans.Ordered.End, e.Spans.Nonunique.End)
	if insert == 0 {
		return "", fmt.Errorf("element has no anchor")
	}
	return ApplyEdits(src, []Edit{{Start: insert, End: insert, Text: " = " + value}})
}

// SetDoc sets or removes the first owned documentation annotation.
func SetDoc(src string, m *Model, id, doc string) (string, error) {
	e := m.Element(id)
	if e == nil {
		return "", fmt.Errorf("element not found")
	}
	if e.Implicit || e.Kind == "first" || e.Kind == "succession" || e.Kind == "verify" || e.Kind == "derivation" || e.Kind == "entry" || e.Kind == "dependency" {
		return "", fmt.Errorf("edit this behavior declaration in source")
	}
	if e.Kind == "comment" || e.Kind == "metadata" && !e.IsDef {
		return "", fmt.Errorf("edit the comment body or metadata annotation instead")
	}
	doc = trimDocLines(doc)
	if strings.Contains(doc, "*/") {
		return "", fmt.Errorf("documentation may not contain '*/'")
	}
	if doc == "" {
		if e.Spans.DocDecl.Start < e.Spans.DocDecl.End {
			start, end := e.Spans.DocDecl.Start, e.Spans.DocDecl.End
			start, end = expandLineRange(src, start, end)
			return ApplyEdits(src, []Edit{{Start: start, End: end, Text: ""}})
		}
		return src, nil
	}
	if e.Spans.Doc.Start < e.Spans.Doc.End {
		indent := lineIndentAt(src, e.Spans.DocDecl.Start)
		return ApplyEdits(src, []Edit{{Start: e.Spans.Doc.Start, End: e.Spans.Doc.End, Text: formatDocComment(doc, indent)}})
	}
	indent := lineIndentAt(src, e.Spans.Decl.Start)
	if e.Spans.BodyOpen >= 0 {
		childIndent := indent + "    "
		text := "\n" + childIndent + "doc " + formatDocComment(doc, childIndent)
		return ApplyEdits(src, []Edit{{Start: e.Spans.BodyOpen + 1, End: e.Spans.BodyOpen + 1, Text: text}})
	}
	// Convert a bodiless declaration into one with a doc body.
	if e.Spans.Decl.End > 0 && e.Spans.Decl.End <= len(src) && src[e.Spans.Decl.End-1] == ';' {
		childIndent := indent + "    "
		text := " {\n" + childIndent + "doc " + formatDocComment(doc, childIndent) + "\n" + indent + "}"
		return ApplyEdits(src, []Edit{{Start: e.Spans.Decl.End - 1, End: e.Spans.Decl.End, Text: text}})
	}
	return "", fmt.Errorf("cannot add documentation to this element")
}

func formatDocComment(doc, indent string) string {
	if !strings.Contains(doc, "\n") && strings.TrimSpace(doc) == doc {
		return "/* " + doc + " */"
	}
	lines := strings.Split(doc, "\n")
	var b strings.Builder
	b.WriteString("/*\n")
	for _, ln := range lines {
		b.WriteString(indent)
		b.WriteString("    ")
		b.WriteString(ln)
		b.WriteString("\n")
	}
	b.WriteString(indent)
	b.WriteString("*/")
	return b.String()
}

// DeleteElement removes an element (including its body and children).
func DeleteElement(src string, m *Model, id string) (string, error) {
	edit, err := PlanElementDeletion(src, m, id)
	if err != nil {
		return "", err
	}
	return ApplyEdits(src, []Edit{edit})
}

// PlanElementDeletion identifies the exact range removed by DeleteElement.
func PlanElementDeletion(src string, m *Model, id string) (Edit, error) {
	e := m.Element(id)
	if e == nil {
		return Edit{}, fmt.Errorf("element not found")
	}
	if e.Implicit {
		return Edit{}, fmt.Errorf("implicit succession belongs to its following declaration; edit it in source")
	}
	if e.Kind == "root" {
		return Edit{}, fmt.Errorf("the root cannot be deleted")
	}
	start, end := expandLineRange(src, e.Spans.Decl.Start, e.Spans.Decl.End)
	return Edit{Start: start, End: end}, nil
}

// AddElement inserts a new declaration into a container.
func AddElement(src string, m *Model, parentID, kind string, isDef bool, name, typ, doc, value string) (string, error) {
	parent := m.Element(parentID)
	if parent == nil {
		return "", fmt.Errorf("parent container not found")
	}
	kind = strings.TrimSpace(kind)
	if kind == "" {
		return "", fmt.Errorf("element kind is required")
	}
	if !identRe.MatchString(kind) && kind != "use case" && kind != "analysis case" && kind != "verification case" && kind != "event occurrence" {
		return "", fmt.Errorf("invalid element kind %q", kind)
	}
	if kind == "event occurrence" && (!canCreateDeclaration(parent, kind, isDef) || strings.TrimSpace(typ) != "" || strings.TrimSpace(value) != "") {
		return "", fmt.Errorf("add a simple event occurrence to a part usage; edit event types and values in Code")
	}
	if kind == "connection" || kind == "satisfy" {
		return "", fmt.Errorf("use the connection or satisfy endpoints for %s", kind)
	}
	if name == "" {
		return "", fmt.Errorf("name is required")
	}
	if !validSimpleName(name) {
		return "", fmt.Errorf("invalid SysML identifier %q", name)
	}
	if ownerNames(m, parent)[name] {
		return "", fmt.Errorf("%q is already used in this scope", name)
	}
	typ = strings.TrimSpace(typ)
	if typ != "" && !validType(kind, typ) {
		return "", fmt.Errorf("invalid type %q", typ)
	}
	doc = trimDocLines(doc)
	if strings.Contains(doc, "*/") {
		return "", fmt.Errorf("documentation may not contain '*/'")
	}
	value = strings.TrimSpace(value)
	if strings.ContainsAny(value, "\n;") {
		return "", fmt.Errorf("value may not contain newlines or semicolons")
	}

	parentIndent := lineIndentAt(src, parent.Spans.Decl.Start)
	childIndent := parentIndent + "    "
	if parent.Kind == "root" {
		parentIndent = ""
		childIndent = ""
	}

	var b strings.Builder
	if kind == "package" {
		b.WriteString("package " + name)
	} else if isDef {
		b.WriteString(kind + " def " + name)
		if kind == "interface" {
			b.WriteString(" specializes Interfaces::BinaryInterface")
		}
	} else {
		b.WriteString(kind + " " + name)
		if typ != "" {
			b.WriteString(" : " + typ)
		}
		if value != "" {
			b.WriteString(" = " + value)
		}
	}
	if kind == "package" || kind == "interface" && isDef || doc != "" {
		b.WriteString(" {")
		bodyIndent := childIndent + "    "
		if doc != "" {
			b.WriteString("\n" + bodyIndent + "doc " + formatDocComment(doc, bodyIndent))
		}
		if kind == "interface" && isDef {
			b.WriteString("\n" + bodyIndent + "end port firstPort redefines Interfaces::BinaryInterface::source;")
			b.WriteString("\n" + bodyIndent + "end port secondPort redefines Interfaces::BinaryInterface::target;")
		}
		b.WriteString("\n" + childIndent + "}")
	} else {
		b.WriteString(";")
	}
	return insertChild(src, parent, b.String(), parentIndent, childIndent)
}

// AddConnection inserts an interconnection into a container.
func AddConnection(src string, m *Model, parentID, name, source, target string) (string, error) {
	parent := m.Element(parentID)
	if parent == nil {
		return "", fmt.Errorf("parent container not found")
	}
	name = strings.TrimSpace(name)
	source = strings.TrimSpace(source)
	target = strings.TrimSpace(target)
	if name == "" {
		name, _ = NextElementName(m, parent, "connection", false)
	}
	if !validSimpleName(name) {
		return "", fmt.Errorf("invalid connection name %q", name)
	}
	if ownerNames(m, parent)[name] {
		return "", fmt.Errorf("%q is already used in this scope", name)
	}
	if !validConnectionPath(source) || !validConnectionPath(target) {
		return "", fmt.Errorf("invalid connection endpoint path")
	}
	parentIndent := lineIndentAt(src, parent.Spans.Decl.Start)
	childIndent := parentIndent + "    "
	if parent.Kind == "root" {
		parentIndent = ""
		childIndent = ""
	}
	text := "connection " + name + " connect " + source + " to " + target + ";"
	return insertChild(src, parent, text, parentIndent, childIndent)
}

// AddSatisfy inserts a satisfy link into a container.
func AddSatisfy(src string, m *Model, parentID, requirement, satisfier string) (string, error) {
	parent := m.Element(parentID)
	if parent == nil {
		return "", fmt.Errorf("parent container not found")
	}
	requirement = strings.TrimSpace(requirement)
	satisfier = strings.TrimSpace(satisfier)
	if !pathRe.MatchString(requirement) || !pathRe.MatchString(satisfier) {
		return "", fmt.Errorf("invalid satisfy path")
	}
	parentIndent := lineIndentAt(src, parent.Spans.Decl.Start)
	childIndent := parentIndent + "    "
	if parent.Kind == "root" {
		parentIndent = ""
		childIndent = ""
	}
	text := "satisfy " + requirement + " by " + satisfier + ";"
	return insertChild(src, parent, text, parentIndent, childIndent)
}

func insertChild(src string, parent *Element, text, parentIndent, childIndent string) (string, error) {
	if parent.Kind == "constraint" || isRelationship(parent) || parent.Kind == "entry" {
		return "", fmt.Errorf("cannot insert a declaration into this element; edit it in source")
	}
	if parent.Kind == "root" {
		prefix := ""
		if len(src) > 0 && !strings.HasSuffix(src, "\n") {
			prefix = "\n"
		}
		return ApplyEdits(src, []Edit{{Start: len(src), End: len(src), Text: prefix + "\n" + text + "\n"}})
	}
	if parent.Spans.BodyClose >= 0 {
		insert := parent.Spans.BodyClose
		// If the body already has content, append after the last non-space
		// character so the existing closing indentation is preserved.
		j := insert
		for j > parent.Spans.BodyOpen+1 && isSpace(src[j-1]) {
			j--
		}
		if j > parent.Spans.BodyOpen+1 {
			return ApplyEdits(src, []Edit{{Start: j, End: j, Text: "\n" + childIndent + text}})
		}
		return ApplyEdits(src, []Edit{{Start: insert, End: insert, Text: "\n" + childIndent + text + "\n" + parentIndent}})
	}
	// Bodiless container: turn the trailing semicolon into a body.
	if parent.Spans.Decl.End > 0 && parent.Spans.Decl.End <= len(src) && src[parent.Spans.Decl.End-1] == ';' {
		insert := parent.Spans.Decl.End - 1
		replacement := " {\n" + childIndent + text + "\n" + parentIndent + "}"
		return ApplyEdits(src, []Edit{{Start: insert, End: parent.Spans.Decl.End, Text: replacement}})
	}
	return "", fmt.Errorf("cannot insert into this container")
}

func isSpace(b byte) bool {
	return b == ' ' || b == '\t' || b == '\n' || b == '\r'
}

func lineIndentAt(src string, offset int) string {
	if offset > len(src) {
		offset = len(src)
	}
	lineStart := strings.LastIndex(src[:offset], "\n") + 1
	i := lineStart
	for i < len(src) && (src[i] == ' ' || src[i] == '\t') {
		i++
	}
	return src[lineStart:i]
}

func expandLineRange(src string, start, end int) (int, int) {
	lineStart := strings.LastIndex(src[:start], "\n") + 1
	if strings.TrimSpace(src[lineStart:start]) == "" {
		start = lineStart
	}
	lineEnd := end
	for lineEnd < len(src) && src[lineEnd] != '\n' {
		lineEnd++
	}
	if lineEnd < len(src) && strings.TrimSpace(src[end:lineEnd]) == "" {
		end = lineEnd + 1
	}
	return start, end
}

// ValidateEdit parses edited content and rejects new syntax errors.
func ValidateEdit(before *Model, afterSrc string) (*Model, error) {
	var after *Model
	if before.files != nil {
		after = ParseProject(before.file, afterSrc, before.files)
	} else {
		after = Parse(afterSrc)
	}
	beforeErrors, afterErrors := 0, 0
	for _, d := range before.Diagnostics {
		if d.Severity == SeverityError {
			beforeErrors++
		}
	}
	for _, d := range after.Diagnostics {
		if d.Severity == SeverityError {
			afterErrors++
		}
	}
	if afterErrors > beforeErrors {
		for _, d := range after.Diagnostics {
			if d.Severity == SeverityError {
				return after, fmt.Errorf("edit would introduce a syntax error at line %d: %s", d.Line, d.Message)
			}
		}
	}
	return after, nil
}
