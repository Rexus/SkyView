package projects

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	MethodologyFile         = ".skyview.methodology.json"
	MethodologySize         = 32 << 10
	MethodologyUnrestricted = "unrestricted"
)

// MethodologySettings records shared project intent. The installation
// determines which profiles and dependencies it can actually use.
type MethodologySettings struct {
	Version      int                     `json:"version"`
	Profile      string                  `json:"profile"`
	Process      string                  `json:"process,omitempty"`
	Template     string                  `json:"template,omitempty"`
	RootPackage  string                  `json:"rootPackage,omitempty"`
	Dependencies []MethodologyDependency `json:"dependencies,omitempty"`
	Naming       map[string]NamingRule   `json:"naming,omitempty"`
}

// MethodologyDependency identifies the expected public source and its bytes.
// Reading these declarations performs no dependency acquisition.
type MethodologyDependency struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	Source  string `json:"source"`
	SHA256  string `json:"sha256"`
}

var (
	methodologyID      = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	methodologyVersion = regexp.MustCompile(`^[A-Za-z0-9]+(?:[._+-][A-Za-z0-9]+)*$`)
	methodologyPackage = regexp.MustCompile(`^[A-Z][A-Za-z0-9_]*$`)
)

func DefaultMethodology() MethodologySettings {
	return MethodologySettings{Version: 1, Profile: MethodologyUnrestricted}
}

// ValidMethodologyRootPackage accepts names usable as both an unquoted native
// package and a portable file stem for a generated model.
func ValidMethodologyRootPackage(name string) bool {
	return len(name) <= 120 && methodologyPackage.MatchString(name) && ModelPath("models/"+name+".sysml")
}

// ReadMethodology returns the stored bytes for revision checks. A missing
// sidecar uses the default without requiring projects to migrate.
func ReadMethodology(read func(string, int64) ([]byte, error)) (MethodologySettings, []byte, error) {
	data, err := read(MethodologyFile, MethodologySize)
	if errors.Is(err, os.ErrNotExist) {
		return DefaultMethodology(), nil, nil
	}
	if err != nil {
		return MethodologySettings{}, nil, err
	}
	settings, err := ParseMethodology(data)
	return settings, data, err
}

func ParseMethodology(data []byte) (MethodologySettings, error) {
	var settings MethodologySettings
	if len(data) > MethodologySize {
		return settings, fmt.Errorf("project methodology exceeds 32 KiB")
	}
	if !utf8.Valid(data) {
		return settings, fmt.Errorf("project methodology must be UTF-8")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&settings); err != nil {
		return MethodologySettings{}, fmt.Errorf("invalid project methodology: %w", err)
	}
	if _, err := decoder.Token(); err != io.EOF {
		return MethodologySettings{}, fmt.Errorf("expected a single project methodology object")
	}
	if err := settings.validate(); err != nil {
		return MethodologySettings{}, err
	}
	return settings, nil
}

func (settings MethodologySettings) Encode() ([]byte, error) {
	if err := settings.validate(); err != nil {
		return nil, err
	}
	settings.Dependencies = slices.Clone(settings.Dependencies)
	slices.SortFunc(settings.Dependencies, func(a, b MethodologyDependency) int {
		return strings.Compare(a.ID, b.ID)
	})
	data, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return nil, err
	}
	if len(data)+1 > MethodologySize {
		return nil, fmt.Errorf("project methodology exceeds 32 KiB")
	}
	return append(data, '\n'), nil
}

func (settings MethodologySettings) validate() error {
	if settings.Version != 1 {
		return fmt.Errorf("expected a version 1 project methodology")
	}
	if !validMethodologyID(settings.Profile) {
		return fmt.Errorf("invalid methodology profile ID")
	}
	if settings.Process != "" && !validMethodologyID(settings.Process) {
		return fmt.Errorf("invalid methodology process ID")
	}
	if settings.Template != "" && !validMethodologyID(settings.Template) {
		return fmt.Errorf("invalid methodology template ID")
	}
	if settings.RootPackage != "" && !ValidMethodologyRootPackage(settings.RootPackage) {
		return fmt.Errorf("invalid root package name: use an uppercase initial and letters, digits or underscores")
	}
	for _, category := range slices.Sorted(maps.Keys(settings.Naming)) {
		if err := settings.Naming[category].validate(category); err != nil {
			return err
		}
	}
	dependencies := make(map[string]bool, len(settings.Dependencies))
	for _, dependency := range settings.Dependencies {
		if !validMethodologyID(dependency.ID) {
			return fmt.Errorf("invalid methodology dependency ID")
		}
		if dependencies[dependency.ID] {
			return fmt.Errorf("duplicate methodology dependency %q", dependency.ID)
		}
		dependencies[dependency.ID] = true
		if len(dependency.Version) > 80 || !methodologyVersion.MatchString(dependency.Version) {
			return fmt.Errorf("invalid version for methodology dependency %q", dependency.ID)
		}
		if !validMethodologySource(dependency.Source) {
			return fmt.Errorf("methodology dependency %q requires an HTTPS source URL without credentials, query or fragment", dependency.ID)
		}
		if len(dependency.SHA256) != 64 || strings.Trim(dependency.SHA256, "0123456789abcdef") != "" {
			return fmt.Errorf("methodology dependency %q requires a lowercase SHA-256 digest", dependency.ID)
		}
	}
	return nil
}

func validMethodologyID(id string) bool {
	return len(id) <= 64 && methodologyID.MatchString(id)
}

func validMethodologySource(source string) bool {
	if len(source) > 1024 || !strings.HasPrefix(source, "https://") || strings.ContainsAny(source, " \t\r\n#") {
		return false
	}
	address, err := url.Parse(source)
	return err == nil && address.Hostname() != "" && address.User == nil && address.RawQuery == "" &&
		!address.ForceQuery && strings.HasPrefix(address.Path, "/") && Relative(strings.TrimPrefix(address.Path, "/"))
}
