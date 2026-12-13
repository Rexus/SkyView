package projects

import (
	"fmt"
	"regexp"
	"strings"
)

const (
	NamingPackages    = "packages"
	NamingDefinitions = "definitions"
	NamingUsages      = "usages"
	NamingFiles       = "files"
	NamingDirectories = "directories"
)

// NamingRule is a project convention for explicitly supported authoring actions.
// Native source remains editable and is checked separately by the native validator.
type NamingRule struct {
	Style       string `json:"style"`
	Enforcement string `json:"enforcement"`
}

func (r NamingRule) validate(category string) error {
	switch category {
	case NamingPackages, NamingDefinitions, NamingUsages, NamingFiles, NamingDirectories:
	default:
		return fmt.Errorf("unknown naming category %q", category)
	}
	switch r.Style {
	case "pascal-case", "camel-case", "snake-case", "preserve":
	case "kebab-case":
		if category != NamingFiles && category != NamingDirectories {
			return fmt.Errorf("kebab-case is only available for filenames and directories")
		}
	default:
		return fmt.Errorf("invalid naming style for %s", category)
	}
	if r.Enforcement != "advisory" && r.Enforcement != "enforced" {
		return fmt.Errorf("naming enforcement for %s must be advisory or enforced", category)
	}
	return nil
}

func (s MethodologySettings) NamingStyle(category, fallback string) string {
	if rule, ok := s.Naming[category]; ok {
		return rule.Style
	}
	return fallback
}

func (s MethodologySettings) CheckGuidedName(category, name string) error {
	rule := s.Naming[category]
	if rule.Enforcement == "enforced" && FormatNaming(name, rule.Style) != name {
		return fmt.Errorf("project naming for %s requires %s: %q", category, rule.Style, name)
	}
	return nil
}

var (
	namingAcronymBoundary = regexp.MustCompile(`([A-Z])([A-Z][a-z])`)
	namingMixedBoundary   = regexp.MustCompile(`([a-z0-9])([A-Z])`)
)

// FormatNaming derives a proposed spelling. An unchanged name is never rewritten
// on disk. Callers use the result only to populate or check an explicit edit.
func FormatNaming(name, style string) string {
	if style == "preserve" || style == "" {
		return name
	}
	words := strings.FieldsFunc(name, func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
	})
	parts := make([]string, 0, len(words))
	for _, word := range words {
		word = namingAcronymBoundary.ReplaceAllString(word, "${1} ${2}")
		word = namingMixedBoundary.ReplaceAllString(word, "${1} ${2}")
		parts = append(parts, strings.Fields(strings.ToLower(word))...)
	}
	if style == "kebab-case" {
		return strings.Join(parts, "-")
	}
	if style == "snake-case" {
		return strings.Join(parts, "_")
	}
	for i, word := range parts {
		if i > 0 || style == "pascal-case" {
			parts[i] = strings.ToUpper(word[:1]) + word[1:]
		}
	}
	return strings.Join(parts, "")
}
