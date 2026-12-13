package projects

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestProjectNamingRules(t *testing.T) {
	settings, err := ParseMethodology([]byte(`{"version":1,"profile":"unrestricted","naming":{"files":{"style":"snake-case","enforcement":"enforced"},"definitions":{"style":"pascal-case","enforcement":"advisory"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := settings.Encode()
	if err != nil {
		t.Fatal(err)
	}
	settings, err = ParseMethodology(encoded)
	if err != nil {
		t.Fatal(err)
	}
	if got := FormatNaming("HTTPStatus Lamp", settings.NamingStyle(NamingFiles, "preserve")); got != "http_status_lamp" {
		t.Fatalf("filename suggestion = %q", got)
	}
	if err := settings.CheckGuidedName(NamingFiles, "http_status_lamp"); err != nil {
		t.Fatal(err)
	}
	if err := settings.CheckGuidedName(NamingFiles, "HttpStatusLamp"); err == nil {
		t.Fatal("an enforced rule accepted the wrong style")
	}
	if err := settings.CheckGuidedName(NamingDefinitions, "httpStatusLamp"); err != nil {
		t.Fatalf("advisory override refused: %v", err)
	}
	bad := []string{
		`{"version":1,"profile":"unrestricted","naming":{"unknown":{"style":"preserve","enforcement":"advisory"}}}`,
		`{"version":1,"profile":"unrestricted","naming":{"packages":{"style":"kebab-case","enforcement":"enforced"}}}`,
		`{"version":1,"profile":"unrestricted","naming":{"files":{"style":"snake-case","enforcement":"invalid"}}}`,
	}
	for _, text := range bad {
		if _, err := ParseMethodology([]byte(text)); err == nil {
			t.Errorf("accepted unsupported methodology record %s", text)
		}
	}
}

func TestCheckNewPathRejectsPortableCollisionsAndOnlyChecksNewDirectories(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "Models"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "Models", "Drive.sysml"), []byte("package Drive;"), 0600); err != nil {
		t.Fatal(err)
	}
	directory := Directory{Path: root}
	for _, name := range []string{"Models/Drive.sysml", "Models/drive.sysml", "models/Fresh.sysml"} {
		if err := directory.CheckNewPath(name, nil); !errors.Is(err, os.ErrExist) {
			t.Errorf("%q collision = %v", name, err)
		}
	}
	var names []string
	if err := directory.CheckNewPath("Models/devices/Drive.sysml", func(name string) error {
		names = append(names, name)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(names) != 1 || names[0] != "devices" {
		t.Fatalf("directory rule applied to the wrong segments: %v", names)
	}
}
