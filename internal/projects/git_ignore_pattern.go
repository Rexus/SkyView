package projects

import (
	"fmt"
	"regexp"
	"regexp/syntax"
	"strings"
)

func trimGitIgnoreLine(line string) string {
	line = strings.TrimSuffix(line, "\r")
	for strings.HasSuffix(line, " ") {
		escapes := 0
		for i := len(line) - 2; i >= 0 && line[i] == '\\'; i-- {
			escapes++
		}
		if escapes%2 != 0 {
			break
		}
		line = line[:len(line)-1]
	}
	return line
}

func parseGitIgnoreRule(line string) (gitIgnoreRule, bool) {
	line, negated := strings.CutPrefix(line, "!")
	// Unrecognized syntax must not hide a possible exception to another rule.
	if line == "" || len(line) > 1024 || strings.Contains(line, `\/`) || strings.ContainsRune(line, '\x00') {
		return gitIgnoreRule{}, false
	}
	line, directoryOnly := strings.CutSuffix(line, "/")
	line, anchored := strings.CutPrefix(line, "/")
	anchored = anchored || strings.ContainsRune(line, '/')
	if line == "" {
		// A lone slash excludes no paths.
		return gitIgnoreRule{pattern: regexp.MustCompile(`\A\z`), anchored: true}, true
	}
	var expression strings.Builder
	expression.WriteString(`\A`)
	for i := 0; i < len(line); i++ {
		switch line[i] {
		case '*':
			end := i + 1
			for end < len(line) && line[end] == '*' {
				end++
			}
			wholeSegment := (i == 0 || line[i-1] == '/') && (end == len(line) || line[end] == '/')
			if wholeSegment && end-i > 2 {
				return gitIgnoreRule{}, false
			}
			switch {
			case !wholeSegment || end-i == 1:
				expression.WriteString(`[^/]*`)
			case end == len(line):
				expression.WriteString(`.*`)
			default:
				expression.WriteString(`(?:[^/]+/)*`)
				end++
			}
			i = end - 1
		case '?':
			expression.WriteString(`[^/]`)
		case '[':
			class, end, known := gitIgnoreClass(line[i+1:])
			if !known {
				return gitIgnoreRule{}, false
			}
			expression.WriteString(class)
			i += end
		case '\\':
			if i+1 == len(line) {
				return gitIgnoreRule{}, false
			}
			i++
			writeGitIgnoreLiteral(&expression, line[i])
		default:
			writeGitIgnoreLiteral(&expression, line[i])
		}
	}
	expression.WriteString(`\z`)
	pattern, err := regexp.Compile(expression.String())
	return gitIgnoreRule{pattern: pattern, anchored: anchored, directoryOnly: directoryOnly, negated: negated}, err == nil
}

func writeGitIgnoreLiteral(expression *strings.Builder, value byte) {
	expression.WriteString(regexp.QuoteMeta(string(rune(value))))
}

// Match Git's byte-wise glob behavior even for Unicode file names.
func gitIgnoreByteString(value string) string {
	for i := 0; i < len(value); i++ {
		if value[i] >= 128 {
			var mapped strings.Builder
			mapped.WriteString(value[:i])
			for j := i; j < len(value); j++ {
				mapped.WriteRune(rune(value[j]))
			}
			return mapped.String()
		}
	}
	return value
}

func gitIgnoreClass(rest string) (string, int, bool) {
	var expression strings.Builder
	expression.WriteByte('[')
	start := 0
	if len(rest) > 0 && (rest[0] == '!' || rest[0] == '^') {
		expression.WriteByte('^')
		start = 1
	}
	for i := start; i < len(rest); i++ {
		switch {
		case rest[i] == ']' && i > start:
			expression.WriteByte(']')
			class, err := syntax.Parse(expression.String(), syntax.Perl)
			if err != nil {
				return "", 0, false
			}
			pattern, known := gitIgnoreClassWithoutSlash(class)
			return pattern, i + 1, known
		case rest[i] == '\\':
			i++
			if i == len(rest) {
				return "", 0, false
			}
			fmt.Fprintf(&expression, `\x%02x`, rest[i])
		case rest[i] == '-':
			expression.WriteByte('-')
		case strings.HasPrefix(rest[i:], "[:"):
			end := strings.Index(rest[i+2:], ":]")
			if end < 0 {
				return "", 0, false
			}
			if strings.HasPrefix(rest[i+2:], "^") || rest[i+2:i+2+end] == "ascii" || rest[i+2:i+2+end] == "word" {
				return "", 0, false
			}
			end += i + 4
			expression.WriteString(rest[i:end])
			i = end - 1
		default:
			fmt.Fprintf(&expression, `\x%02x`, rest[i])
		}
	}
	return "", 0, false
}

func gitIgnoreClassWithoutSlash(class *syntax.Regexp) (string, bool) {
	var ranges []rune
	switch class.Op {
	case syntax.OpCharClass:
		ranges = class.Rune
	case syntax.OpLiteral:
		ranges = []rune{class.Rune[0], class.Rune[0]}
	case syntax.OpAnyChar:
		ranges = []rune{0, 255}
	case syntax.OpAnyCharNotNL:
		ranges = []rune{0, '\n' - 1, '\n' + 1, 255}
	case syntax.OpNoMatch:
		// Repository paths cannot contain NUL.
		return `\x00`, true
	default:
		return "", false
	}
	var expression strings.Builder
	expression.WriteByte('[')
	writeRange := func(first, last rune) {
		if first <= last {
			fmt.Fprintf(&expression, `\x%02x`, first)
			if last > first {
				fmt.Fprintf(&expression, `-\x%02x`, last)
			}
		}
	}
	for i := 0; i < len(ranges); i += 2 {
		writeRange(ranges[i], min(ranges[i+1], '/'-1))
		writeRange(max(ranges[i], '/'+1), min(ranges[i+1], 255))
	}
	if expression.Len() == 1 {
		return `\x00`, true
	}
	expression.WriteByte(']')
	return expression.String(), true
}
