package projects

import (
	"bytes"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestMissingMethodologyUsesUnrestricted(t *testing.T) {
	root := t.TempDir()
	settings, stored, err := ReadMethodology(func(file string, limit int64) ([]byte, error) {
		if file != MethodologyFile || limit != MethodologySize {
			t.Fatalf("read %q with limit %d", file, limit)
		}
		return ReadFile(root, file, limit)
	})
	if err != nil || stored != nil || settings.Version != 1 || settings.Profile != MethodologyUnrestricted {
		t.Fatalf("settings=%+v stored=%q err=%v", settings, stored, err)
	}
	if _, err := ReadFile(root, MethodologyFile, MethodologySize); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("reading legacy defaults must leave the sidecar absent, got %v", err)
	}
	_, _, err = ReadMethodology(func(string, int64) ([]byte, error) {
		return nil, fs.ErrPermission
	})
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("inaccessible sidecar treated as absent: %v", err)
	}
}

func TestMethodologyRoundTripPreservesOptionalProfileAndPins(t *testing.T) {
	first := MethodologyDependency{"core", "5.1.8-compat.2", "https://example.org/releases/core.zip", strings.Repeat("0a", 32)}
	second := MethodologyDependency{"views", "2.0.0", "https://example.org/releases/views.zip", strings.Repeat("bc", 32)}
	settings := MethodologySettings{
		Version: 1, Profile: "optional-profile", Process: "agile-mbse",
		Template: "guided-mbse", RootPackage: "CartRig",
		Dependencies: []MethodologyDependency{second, first},
	}
	encoded, err := settings.Encode()
	if err != nil {
		t.Fatal(err)
	}
	if settings.Dependencies[0] != second {
		t.Fatal("encoding reordered the caller's dependency list")
	}
	slices.Reverse(settings.Dependencies)
	reordered, err := settings.Encode()
	if err != nil || !bytes.Equal(encoded, reordered) {
		t.Fatalf("Canonical encode failed, err=%v, data=%s", err, reordered)
	}

	catalog := t.TempDir()
	project, err := Create(catalog, Manifest{Name: "Cart rig"}, map[string][]byte{
		MethodologyFile: encoded, "models/CartRig.sysml": []byte("package CartRig;\n"),
	})
	if err != nil {
		t.Fatal(err)
	}
	archive, err := Export(filepath.Join(catalog, project.ID), project, true)
	if err != nil {
		t.Fatal(err)
	}
	files, err := Unpack(archive, ".")
	if err != nil || !bytes.Equal(files[MethodologyFile], encoded) {
		t.Fatalf("archive altered or lost the methodology: %v", err)
	}
	reopened, err := ParseMethodology(files[MethodologyFile])
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Profile != settings.Profile || reopened.Process != settings.Process ||
		reopened.Template != settings.Template || reopened.RootPackage != settings.RootPackage ||
		!slices.Equal(reopened.Dependencies, settings.Dependencies) {
		t.Fatalf("project settings changed across export: %+v", reopened)
	}
}

func TestRejectMalformedMethodology(t *testing.T) {
	for _, invalid := range []string{
		`{}`,
		`null`,
		`{"version":2,"profile":"unrestricted"}`,
		`{"version":1,"profile":"../custom"}`,
		`{"version":1,"profile":"unrestricted","process":"more details"}`,
		`{"version":1,"profile":"unrestricted","template":"../../x"}`,
		`{"version":1,"profile":"unrestricted","rootPackage":"AUX"}`,
		`{"version":1,"profile":"unrestricted","rootPackage":"Facility::Sub"}`,
		`{"version":1,"profile":"unrestricted","rootPackage":"Rig; part Intruder"}`,
		`{"version":1,"profile":"unrestricted","localUser":"local"}`,
		`{"version":1,"profile":"unrestricted"} {}`,
		strings.Repeat(" ", MethodologySize+1),
	} {
		if _, err := ParseMethodology([]byte(invalid)); err == nil {
			t.Errorf("accepted malformed project methodology (%d bytes)", len(invalid))
		}
	}
}

func TestRejectMalformedMethodologyDependencies(t *testing.T) {
	pin := MethodologyDependency{"core", "5.1.8", "https://example.org/releases/core.zip", strings.Repeat("0a", 32)}
	for _, candidate := range []MethodologyDependency{
		{".", pin.Version, pin.Source, pin.SHA256},
		{pin.ID, "../../source", pin.Source, pin.SHA256},
		{pin.ID, pin.Version, "http://example.org/core.zip", pin.SHA256},
		{pin.ID, pin.Version, "file:///local/core.zip", pin.SHA256},
		{pin.ID, pin.Version, "https://user:token@example.org/core.zip", pin.SHA256},
		{pin.ID, pin.Version, "https://example.org/a/%2e%2e/core.zip", pin.SHA256},
		{pin.ID, pin.Version, "https://example.org/core.zip?key=token", pin.SHA256},
		{pin.ID, pin.Version, "https://example.org/core.zip#latest", pin.SHA256},
		{pin.ID, pin.Version, pin.Source, "missing"},
	} {
		settings := DefaultMethodology()
		settings.Dependencies = []MethodologyDependency{candidate}
		if _, err := settings.Encode(); err == nil {
			t.Error("accepted a malformed methodology dependency")
		}
	}
	settings := DefaultMethodology()
	settings.Dependencies = []MethodologyDependency{pin, pin}
	if _, err := settings.Encode(); err == nil {
		t.Error("accepted a duplicate methodology dependency")
	}
}
