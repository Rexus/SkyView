package skyviewaac_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/libraries/skyview-aac"
)

const libraryPath = "models/" + skyviewaac.Filename

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.FromSlash(name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestLibraryPayload(t *testing.T) {
	var lock struct {
		SchemaVersion int               `json:"schemaVersion"`
		ID            string            `json:"id"`
		Version       string            `json:"version"`
		License       string            `json:"license"`
		Files         map[string]string `json:"files"`
	}
	if err := json.Unmarshal(readFixture(t, "library.json"), &lock); err != nil {
		t.Fatal(err)
	}
	if lock.SchemaVersion != 1 || lock.ID != skyviewaac.ID || lock.Version != skyviewaac.Version || lock.License != "MIT" {
		t.Fatalf("unexpected library identity: %+v", lock)
	}
	if lock.Files[libraryPath] != skyviewaac.SHA256 || skyviewaac.SHA256 != fmt.Sprintf("%x", sha256.Sum256(skyviewaac.Source())) {
		t.Fatal("embedded library digest differs from the declared identity")
	}
	requiredFiles := []string{libraryPath, "LICENSE", "NOTICE"}
	if len(lock.Files) != len(requiredFiles) {
		t.Fatalf("unexpected pinned files: %v", lock.Files)
	}
	for _, name := range requiredFiles {
		actual := fmt.Sprintf("%x", sha256.Sum256(readFixture(t, name)))
		if actual != lock.Files[name] {
			t.Errorf("%s: got SHA-256 %s; expected %s", name, actual, lock.Files[name])
		}
	}
}

func TestNativeSkyViewAaC(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires installed pinned native checker")
	}
	runner := standards.NewRunner(standards.DefaultHome(), "")
	run := func(t *testing.T, files map[string]string, expected, diagnosticFile string) {
		t.Helper()
		report, err := runner.Check(t.Context(), files)
		if err != nil || report.Status != expected || report.FilesChecked != len(files) {
			t.Fatalf("native check: got %s (%d files), want %s (%d files): %v\n%+v",
				report.Status, report.FilesChecked, expected, len(files), err, report.Diagnostics)
		}
		matches := false
		for _, finding := range report.Diagnostics {
			if finding.Severity != "error" {
				continue
			}
			if expected == "passed" || finding.File != diagnosticFile {
				t.Errorf("unexpected native error: %+v", finding)
			}
			matches = matches || finding.File == diagnosticFile
		}
		if expected == "failed" && !matches {
			t.Fatalf("missing project error for %s: %+v", diagnosticFile, report.Diagnostics)
		}
	}

	library := string(skyviewaac.Source())
	const catalog = "examples/CatalogService.sysml"
	catalogModel := string(readFixture(t, catalog))
	t.Run("with-library", func(t *testing.T) {
		const arm = "examples/RobotArm.sysml"
		const choices = "examples/TechnologyChoices.sysml"
		run(t, map[string]string{
			libraryPath: library,
			catalog:     catalogModel,
			arm:         string(readFixture(t, arm)),
			choices:     string(readFixture(t, choices)),
		}, "passed", "")
	})

	t.Run("without-library", func(t *testing.T) {
		run(t, map[string]string{catalog: catalogModel}, "failed", catalog)
	})

	t.Run("unsupported-enum-member", func(t *testing.T) {
		const invalid = "WrongLanguage.sysml"
		run(t, map[string]string{
			libraryPath: library,
			invalid:     string(readFixture(t, "testdata/WrongLanguage.sysml.invalid")),
		}, "failed", invalid)
	})
}
