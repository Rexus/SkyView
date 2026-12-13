package repository

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Rexus/SkyView/internal/projects"
)

type ROSContractFinding struct {
	File         string `json:"file"`
	Interface    string `json:"interface,omitempty"`
	ModelElement string `json:"modelElement,omitempty"`
	Rule         string `json:"rule"`
	Message      string `json:"message"`
}

// VerifyROSContracts compares the fields and sections of published ROS 2
// interface definitions with the native contract.
func VerifyROSContracts(directory projects.Directory, contract Contract) ([]ROSContractFinding, error) {
	groups, err := rosInterfaceGroups(contract)
	if err != nil {
		return nil, err
	}
	root, err := directory.Open()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	directory.Root, directory.Child = root, "."
	findings := []ROSContractFinding{}
	for _, pkg := range slices.Sorted(maps.Keys(groups)) {
		if !rosIdentifier.MatchString(pkg) || !projects.Relative(pkg) {
			return nil, fmt.Errorf("invalid ROS package name %q", pkg)
		}
		specs := slices.Clone(groups[pkg])
		slices.SortFunc(specs, func(a, b ROSInterface) int {
			if order := strings.Compare(a.Kind, b.Kind); order != 0 {
				return order
			}
			return strings.Compare(a.Name, b.Name)
		})
		for _, spec := range specs {
			if !rosInterfaceName.MatchString(spec.Name) || !projects.Relative(spec.Name) {
				return nil, fmt.Errorf("invalid ROS interface name %q", spec.Name)
			}
			var ext string
			var expected []rosSection
			switch spec.Kind {
			case "message":
				ext = "msg"
				expected = []rosSection{{"message", spec.Message}}
			case "service":
				ext = "srv"
				expected = []rosSection{{"request", spec.Request}, {"response", spec.Response}}
			case "action":
				ext = "action"
				expected = []rosSection{{"goal", spec.Goal}, {"result", spec.Result}, {"feedback", spec.Feedback}}
			default:
				return nil, fmt.Errorf("unsupported ROS interface kind %q for %q", spec.Kind, spec.Name)
			}
			id := path.Join(pkg, ext, spec.Name)
			file := path.Join(GeneratedDirectory, "ros2", id+"."+ext)
			report := func(rule, message string) {
				findings = append(findings, ROSContractFinding{
					File: file, Interface: id, Rule: rule, Message: message,
				})
			}
			data, err := directory.ReadFile(file, 2<<20)
			if err != nil {
				report("ros-interface-file", err.Error())
				continue
			}
			sections, err := readPublishedROSSections(data, len(expected))
			if err != nil {
				report("ros-interface-document", err.Error())
				continue
			}
			for i, section := range expected {
				fields := sections[i]
				if len(fields) != len(section.fields) {
					report("ros-interface-field-count", fmt.Sprintf("%s section has %d fields, expected %d.",
						section.role, len(fields), len(section.fields)))
					continue
				}
				for n, want := range section.fields {
					if got := fields[n]; got != want {
						report("ros-interface-field", fmt.Sprintf("%s field %d should be %s %q, found %s %q.",
							section.role, n+1, want.ScalarType, want.Name, got.ScalarType, got.Name))
					}
				}
			}
		}
	}
	return findings, nil
}

func readPublishedROSSections(data []byte, count int) ([][]ROSField, error) {
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("ROS interface must use UTF-8")
	}
	// Jazzy reads interface files with universal newline handling. It checks
	// literal separators before it parses comments or whitespace in fields.
	content := strings.ReplaceAll(strings.ReplaceAll(string(data), "\r\n", "\n"), "\r", "\n")
	sections := [][]ROSField{nil}
	seen := make(map[string]bool)
	for line, source := range strings.Split(content, "\n") {
		if source == "---" {
			if len(sections) == count {
				return nil, fmt.Errorf("unexpected section separator on line %d", line+1)
			}
			sections = append(sections, nil)
			clear(seen)
			continue
		}
		fieldText, _, _ := strings.Cut(source, "#")
		words := strings.FieldsFunc(fieldText, func(r rune) bool { return r == ' ' || r == '\t' })
		if len(words) == 0 {
			continue
		}
		if len(words) != 2 || !rosIdentifier.MatchString(words[1]) || slices.Contains(rosReservedIdentifiers, words[1]) {
			return nil, fmt.Errorf("expected a scalar field declaration on line %d", line+1)
		}
		var nativeType string
		switch words[0] {
		case "bool":
			nativeType = "Boolean"
		case "int64":
			nativeType = "Integer"
		case "float64":
			nativeType = "Real"
		case "string":
			nativeType = "String"
		default:
			return nil, fmt.Errorf("unsupported ROS field type %q on line %d", words[0], line+1)
		}
		name := words[1]
		if seen[name] {
			return nil, fmt.Errorf("duplicate ROS field %q on line %d", name, line+1)
		}
		seen[name] = true
		current := len(sections) - 1
		sections[current] = append(sections[current], ROSField{Name: name, ScalarType: nativeType})
	}
	if len(sections) != count {
		return nil, fmt.Errorf("expected %d sections separated by ---; found %d", count, len(sections))
	}
	return sections, nil
}
