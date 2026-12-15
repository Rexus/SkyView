package sysml

import (
	"strconv"
	"strings"
)

// Preserve the result expression and its byte span separately from leading
// native annotations for inspection and reference-aware source edits.
func (p *parser) parseConstraintBody(e *Element) {
annotations:
	for {
		switch {
		case p.isIdent("doc"):
			p.parseDoc(e.ID, p.cur())
		case p.isIdent("comment"):
			p.parseDeclaration(e.ID)
		case p.cur().Kind == TokComment:
			p.next()
		case p.parseConstraintRepresentation(e):
		default:
			break annotations
		}
	}
	start, end := p.cur().Start, p.cur().Start
	depth := 0
body:
	for t := p.cur(); t.Kind != TokEOF; t = p.cur() {
		if t.Kind == TokPunct {
			switch t.Text {
			case "{":
				depth++
			case "}":
				if depth == 0 {
					break body
				}
				depth--
			}
		}
		end = p.next().End
	}
	e.Expression = strings.TrimSpace(p.src[start:end])
	e.Spans.Expression = Span{start, end}
	if e.Expression == "" && len(e.TextualRepresentations) == 0 && e.Doc != "" && e.Spans.DocDecl.Start > e.Spans.BodyOpen &&
		e.Type == "" && e.Specializes == "" && e.Redefines == "" && e.Value == "" {
		start := e.Spans.DocDecl.Start
		p.diagRange(SeverityInfo, "This constraint contains documentation without an explicit Boolean expression",
			Span{start, start + len("doc")}, e.ID)
	}
	if !p.accept("}") {
		p.diag(SeverityError, "Unclosed constraint body", p.cur(), e.ID)
	}
}

func (p *parser) parseConstraintRepresentation(e *Element) bool {
	// SysML 2.0 §8.2.2.4.3 permits an optional rep identification before language.
	start := p.cur().Start
	position := 0
	if p.isIdent("rep") {
		position++
		if p.peek(position).Kind == TokPunct && p.peek(position).Text == "<" {
			if p.peek(position+1).Kind != TokIdent || p.peek(position+2).Text != ">" {
				return false
			}
			position += 3
		}
		if name := p.peek(position); name.Kind == TokIdent && (name.Quoted || name.Text != "language") {
			position++
		}
	}
	keyword, language, body := p.peek(position), p.peek(position+1), p.peek(position+2)
	if keyword.Kind != TokIdent || keyword.Quoted || keyword.Text != "language" ||
		language.Kind != TokString || language.Error != "" || !isComment(body) || len(body.Text) < 4 || !strings.HasSuffix(body.Text, "*/") {
		return false
	}
	label, err := strconv.Unquote(language.Text)
	if err != nil {
		label = strings.Trim(language.Text, `"`)
	}
	e.TextualRepresentations = append(e.TextualRepresentations, TextualRepresentation{
		Language: label, Text: constraintRepresentationText(body.Text[2 : len(body.Text)-2]),
		Source: p.src[start:body.End], Declaration: Span{Start: start, End: body.End},
	})
	p.pos += position + 3
	return true
}

func constraintRepresentationText(body string) string {
	lines := strings.Split(trimDocLines(body), "\n")
	if len(lines) == 1 {
		return strings.TrimSpace(lines[0])
	}
	// The first line can start next to the opening delimiter. Normalize the
	// common continuation indentation without consuming bullet markers.
	first := 0
	if !strings.HasPrefix(body, "\n") && !strings.HasPrefix(body, "\r\n") &&
		strings.TrimSpace(strings.SplitN(body, "\n", 2)[0]) != "" {
		lines[0] = strings.TrimLeft(lines[0], " \t")
		first = 1
	}
	indent := commonDocIndent(lines[first:])
	for i := first; i < len(lines); i++ {
		lines[i] = strings.TrimPrefix(lines[i], indent)
	}
	lines[len(lines)-1] = strings.TrimRight(lines[len(lines)-1], " \t")
	return strings.Join(lines, "\n")
}

// This expression parser covers literals, feature references, empty values,
// parenthesized sequences, unary not/signs, arithmetic, comparisons, Boolean
// and conditional operators, and a finite set of SI quantity forms.
// It checks shape and references, but does not execute or prove a constraint.
type expressionParser struct {
	p           *parser
	e           *Element
	scope       *Element
	tokens      []Token
	pos, offset int
	failed      bool
}

func (p *parser) checkExpression(e *Element, span Span) {
	if span.End <= span.Start {
		return
	}
	x := &expressionParser{p: p, e: e, scope: e, offset: span.Start}
	for _, t := range Lex(p.src[span.Start:span.End]) {
		if t.Kind != TokComment {
			x.tokens = append(x.tokens, t)
		}
	}
	category := x.expression(0)
	if x.cur().Kind != TokEOF && !x.failed {
		x.unsupported("Expression form is not yet supported")
	}
	if e.Kind == "constraint" && category != "Boolean" && category != "Unknown" && !x.failed {
		x.problem("Constraint expression must be Boolean")
	}
}

func (x *expressionParser) cur() Token { return x.tokens[x.pos] }
func (x *expressionParser) next() Token {
	t := x.cur()
	if x.pos < len(x.tokens)-1 {
		x.pos++
	}
	return t
}
func (x *expressionParser) accept(s string) bool {
	if !x.cur().Quoted && x.cur().Text == s {
		x.next()
		return true
	}
	return false
}
func (x *expressionParser) problem(message string) {
	severity := SeverityWarning
	if strings.HasPrefix(message, "Expected ") || message == "Invalid numeric literal" {
		severity = SeverityError
	}
	x.p.diagAt(severity, message, x.offset+x.cur().Start, x.e.ID)
	x.failed = true
}
func (x *expressionParser) unsupported(message string) {
	t := x.cur()
	t.Line, t.Col = lineCol(x.p.src, x.offset+t.Start)
	x.p.unsupported(t, message)
	x.problem(message)
}

func precedence(op string) int {
	switch op {
	case "or", "xor", "|":
		return 1
	case "and", "&":
		return 2
	case "==", "!=", "===", "!==":
		return 3
	case "<", "<=", ">", ">=":
		return 4
	case "+", "-":
		return 5
	case "*", "/", "%":
		return 6
	}
	return -1
}

func (x *expressionParser) expression(min int) string {
	// The conditional test has the lowest precedence. Parentheses make a
	// conditional available as an operand of a stronger operator.
	if min == 0 && x.accept("if") {
		return x.conditional()
	}
	left := x.primary()
	for !x.failed && !x.cur().Quoted && precedence(x.cur().Text) >= min {
		op := x.next().Text
		right := x.expression(precedence(op) + 1)
		switch op {
		case "or", "xor", "and", "|", "&":
			if (left != "Boolean" && left != "Unknown") || (right != "Boolean" && right != "Unknown") {
				x.problem("Boolean operator requires Boolean operands")
			}
			left = "Boolean"
		case "==", "!=", "<", "<=", ">", ">=":
			genericQuantity := (left == "Quantity" || right == "Quantity") &&
				left != "Boolean" && right != "Boolean" && left != "String" && right != "String"
			if left != right && left != "Unknown" && right != "Unknown" && !genericQuantity {
				x.problem("Incompatible comparison operands")
			}
			left = "Boolean"
		case "===", "!==":
			// The native identity operators accept any two optional values.
			left = "Boolean"
		default:
			if left == "Boolean" || right == "Boolean" || left == "String" || right == "String" {
				x.problem("Arithmetic operator requires numeric operands")
			}
		}
	}
	return left
}

func (x *expressionParser) conditional() string {
	condition := x.expression(0)
	if !x.expectConditionalDelimiter("?", "Expected '?' after the conditional test") {
		return "Unknown"
	}
	if condition != "Boolean" && condition != "Unknown" {
		x.problem("Conditional test requires a Boolean condition")
		return "Unknown"
	}
	x.next()
	whenTrue := x.expression(0)
	if !x.expectConditionalDelimiter("else", "Expected 'else' after the conditional branch") {
		return "Unknown"
	}
	x.next()
	whenFalse := x.expression(0)
	if x.failed {
		return "Unknown"
	}
	if x.cur().Kind != TokEOF && x.conditionalBoundary() == "" {
		x.unsupported("Expression form is not yet supported in a conditional operand")
		return "Unknown"
	}
	if whenTrue == whenFalse {
		return whenTrue
	}
	return "Unknown"
}

func (x *expressionParser) expectConditionalDelimiter(delimiter, expected string) bool {
	if x.failed {
		return false
	}
	boundary := x.conditionalBoundary()
	if boundary == delimiter {
		return true
	}
	if boundary != "" || x.cur().Kind == TokEOF {
		x.problem(expected)
	} else {
		x.unsupported("Expression form is not yet supported in a conditional operand")
	}
	return false
}

func (x *expressionParser) conditionalBoundary() string {
	t := x.cur()
	if !t.Quoted {
		switch t.Text {
		case ")", ",", "else":
			return t.Text
		case "?":
			// The projection lexer emits the unsupported null-coalescing operator
			// as two adjacent question marks. Neither starts a conditional branch.
			if !strings.HasPrefix(x.p.src[x.offset+t.Start:], "??") {
				return t.Text
			}
		}
	}
	return ""
}

func (x *expressionParser) primary() string {
	t := x.cur()
	if x.accept("not") || x.accept("!") {
		kind := x.expression(7)
		if kind != "Boolean" && kind != "Unknown" {
			x.problem("'not' requires a Boolean operand")
		}
		return "Boolean"
	}
	if x.accept("+") || x.accept("-") {
		kind := x.expression(7)
		if kind == "Boolean" || kind == "String" {
			x.problem("Unary sign requires a numeric operand")
		}
		return kind
	}
	if x.accept("null") {
		return "Unknown"
	}
	if x.accept("(") {
		return x.parenthesized()
	}
	if t.Kind == TokNumber {
		x.next()
		if _, err := strconv.ParseFloat(t.Text, 64); err != nil {
			x.problem("Invalid numeric literal")
		}
		if x.accept("[") {
			var unit strings.Builder
			for x.cur().Kind != TokEOF && x.cur().Text != "]" {
				unit.WriteString(x.next().Text)
			}
			if !x.accept("]") {
				x.problem("Expected ']' after quantity unit")
			}
			kind, ok := quantityUnits[unit.String()]
			if !ok {
				x.unsupported("Unresolved or unsupported unit " + strconv.Quote(unit.String()))
				return "Unknown"
			}
			return kind
		}
		return "Number"
	}
	if t.Kind == TokString {
		x.next()
		return "String"
	}
	if x.accept("true") || x.accept("false") {
		return "Boolean"
	}
	if t.Kind == TokIdent {
		if !t.Quoted && t.Text == "if" {
			x.unsupported("An unparenthesized conditional operand is not projected")
			return "Unknown"
		}
		if !t.Quoted && (precedence(t.Text) >= 0 || t.Text == "else") {
			x.problem("Expected an expression operand")
			x.next()
			return "Unknown"
		}
		path, span := x.path()
		x.p.referencePath(x.scope, span, nil, false)
		ref, _ := x.p.resolveFeature(x.scope, path, span)
		if ref == nil {
			x.p.diagAt(SeverityWarning, "Unresolved expression reference "+strconv.Quote(path), span.Start, x.e.ID)
			return "Unknown"
		}
		return expressionType(ref.TypeID)
	}
	x.problem("Expected an expression operand")
	x.next()
	return "Unknown"
}

func (x *expressionParser) parenthesized() string {
	if x.accept(")") {
		return "Unknown"
	}
	kind := x.expression(0)
	for !x.failed && x.accept(",") {
		// A sequence keeps its operand references, but has no single scalar type here.
		kind = "Unknown"
		if x.accept(")") {
			return kind
		}
		x.expression(0)
	}
	if !x.failed && !x.accept(")") {
		x.problem("Expected ')' in expression")
	}
	return kind
}

func (x *expressionParser) path() (string, Span) {
	start := x.cur().Start
	if x.cur().Kind != TokIdent {
		x.problem("Expected a name in expression")
		return "", Span{}
	}
	path := x.next().Text
	end := x.tokens[x.pos-1].End
	for x.cur().Text == "::" || x.cur().Text == "." {
		path += x.next().Text
		if x.cur().Kind != TokIdent {
			x.problem("Expected a name after path separator")
			break
		}
		path += x.next().Text
		end = x.tokens[x.pos-1].End
	}
	return path, Span{x.offset + start, x.offset + end}
}

func expressionType(id string) string {
	if !strings.HasPrefix(id, "builtin:") {
		return "Unknown"
	}
	path := strings.TrimPrefix(id, "builtin:")
	if kind, ok := quantityTypes[path]; ok {
		return kind
	}
	name := path
	if last := strings.LastIndex(path, "::"); last >= 0 {
		name = path[last+2:]
	}
	switch name {
	case "Boolean", "String":
		return name
	case "Integer", "Real", "Natural", "Rational", "Number", "Positive", "Negative", "UnlimitedNatural":
		return "Number"
	}
	return "Unknown"
}
