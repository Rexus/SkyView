package cli_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/cli"
	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/repository"
	"github.com/Rexus/SkyView/internal/standards"
	"github.com/Rexus/SkyView/libraries/skyview-aac"
)

func TestRepositoryVerifyReportsUnavailableMethodologySeparately(t *testing.T) {
	project := t.TempDir()
	put(t, filepath.Join(project, projects.MethodologyFile), []byte(`{"version":1,"profile":"unknown-workflow"}`))
	var output, diagnostic bytes.Buffer
	if got := cli.Run([]string{"repo", "verify", "-project-dir", project}, &output, &diagnostic); got != 1 {
		t.Fatalf("exit = %d, want 1: %s %s", got, &output, &diagnostic)
	}
	var report struct {
		NativeValidation        string `json:"nativeValidation"`
		ArchitectureConformance string `json:"architectureConformance"`
		BehaviorVerification    string `json:"behaviorVerification"`
		Methodology             struct {
			Profile string `json:"profile"`
			Status  string `json:"status"`
		} `json:"methodology"`
		Passed  bool   `json:"passed"`
		Problem string `json:"problem"`
	}
	if err := json.Unmarshal(output.Bytes(), &report); err != nil {
		t.Fatalf("failed verification did not emit JSON: %v, %s", err, &output)
	}
	if report.Passed || report.NativeValidation != "not-run" || report.ArchitectureConformance != "not-run" ||
		report.BehaviorVerification != "not-run" || report.Methodology.Profile != "unknown-workflow" ||
		report.Methodology.Status != "unavailable" || !strings.Contains(report.Problem, "declare the SkyViewAaC dependency") {
		t.Fatalf("incorrect verification stages: %+v", report)
	}
}

func TestNativeRepositoryVerificationRefusesStaleInterfaces(t *testing.T) {
	if os.Getenv("SKYVIEW_NATIVE_TESTS") != "1" {
		t.Skip("requires the pinned native standards installation")
	}
	project := t.TempDir()
	setup := []string{"-project-dir", project}
	invoke(t, 0, append([]string{"repo", "init", "-apply"}, setup...)...)
	settings := projects.DefaultMethodology()
	settings.Dependencies = []projects.MethodologyDependency{{
		ID: skyviewaac.ID, Version: skyviewaac.Version, SHA256: skyviewaac.SHA256,
		Source: "https://example.test/skyview-aac/1.0.0",
	}}
	data, err := settings.Encode()
	if err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(project, projects.MethodologyFile), data)
	library := filepath.Join(project, "models", "libraries")
	if err := os.Mkdir(library, 0o755); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(library, skyviewaac.Filename), skyviewaac.Source())
	model, err := os.ReadFile(filepath.Join("..", "repository", "testdata", "ScalarHTTP.sysml"))
	if err != nil {
		t.Fatal(err)
	}
	modelPath := filepath.Join(project, "models", "ScalarHTTP.sysml")
	put(t, modelPath, model)
	invoke(t, 0, append([]string{"repo", "generate", "-apply"}, setup...)...)
	verify := func(wantExit int, architecture string) {
		t.Helper()
		var output, diagnostic bytes.Buffer
		if got := cli.Run(append([]string{"repo", "verify"}, setup...), &output, &diagnostic); got != wantExit {
			t.Fatalf("exit = %d, want %d: %s %s", got, wantExit, &output, &diagnostic)
		}
		var result struct {
			NativeValidation        string                           `json:"nativeValidation"`
			ArchitectureConformance string                           `json:"architectureConformance"`
			BehaviorVerification    string                           `json:"behaviorVerification"`
			ArtifactState           repository.GeneratedFilesReport  `json:"artifactState"`
			OpenAPIFindings         []repository.HTTPContractFinding `json:"openAPIFindings"`
			Passed                  bool                             `json:"passed"`
		}
		if err := json.Unmarshal(output.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if result.Passed != (wantExit == 0) || result.NativeValidation != "passed" ||
			result.ArchitectureConformance != architecture || result.BehaviorVerification != "not-run" {
			t.Fatalf("unexpected verification stages: %+v", result)
		}
		if wantExit != 0 && (result.ArtifactState.State != "drift" || len(result.OpenAPIFindings) == 0) {
			t.Fatalf("a published endpoint difference was not independently checked: %+v", result)
		}
	}
	verify(0, "passed")
	if bytes.Count(model, []byte(`"/ready"`)) != 1 {
		t.Fatal("expected one ready endpoint in the model fixture")
	}
	put(t, modelPath, bytes.ReplaceAll(model, []byte(`"/ready"`), []byte(`"/readiness"`)))
	verify(1, "failed")
}

func TestRepositorySetupPreviewApplyAndRepeat(t *testing.T) {
	parent := t.TempDir()
	project := filepath.Join(parent, "New project")
	args := []string{"-project-dir", project, "-template", "software-architecture", "-root-package", "Control", "-name", "Control project", "-json"}
	preview := invoke(t, 0, append([]string{"repo", "plan"}, args...)...)
	if got := invoke(t, 0, append([]string{"repo", "init"}, args...)...); got != preview {
		t.Fatalf("init without apply did not produce the same plan: %s", got)
	}
	if _, err := os.Stat(project); !os.IsNotExist(err) {
		t.Fatalf("preview changed the filesystem: %v", err)
	}
	var planned repository.SetupReport
	if err := json.Unmarshal([]byte(preview), &planned); err != nil || planned.Mode != "new" || planned.Applied || len(planned.Files) < 9 {
		t.Fatalf("invalid preview: %s, %v", preview, err)
	}
	for i, file := range planned.Files {
		if file.Action != "create" || len(file.TemplateSHA256) != 64 || (i > 0 && planned.Files[i-1].Path >= file.Path) {
			t.Fatalf("expected ordered, reproducible preview: %+v", planned)
		}
	}
	apply := append([]string{"repo", "init", "-apply"}, args...)
	actual := invoke(t, 0, apply...)
	var created repository.SetupReport
	if err := json.Unmarshal([]byte(actual), &created); err != nil || !created.Applied || len(created.Files) != len(planned.Files) {
		t.Fatalf("invalid apply receipt: %s, %v", actual, err)
	}
	for i, file := range created.Files {
		expected := planned.Files[i]
		if file.Action != "created" || file.Path != expected.Path || file.TemplateSHA256 != expected.TemplateSHA256 {
			t.Fatalf("apply differed from preview: got %+v, want %+v", file, expected)
		}
	}
	directory := projects.Directory{Path: project}
	settings, _, err := projects.ReadMethodology(directory.ReadFile)
	if err != nil || settings.Profile != projects.MethodologyUnrestricted || settings.RootPackage != "Control" || settings.Template != "software-architecture" {
		t.Fatalf("unexpected methodology: %+v, %v", settings, err)
	}
	pin, err := standards.ReadProjectPin(directory.ReadFile)
	identity := standards.BuildIdentity()
	if err != nil || pin.Release != identity.Release.Version || pin.Lock != identity.LockSHA256 {
		t.Fatalf("unexpected offline standards pin: %+v, %v", pin, err)
	}
	data, err := directory.ReadFile(projects.ManifestName, 4096)
	if err != nil {
		t.Fatal(err)
	}
	var manifest projects.Manifest
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Name != "Control project" || manifest.DefaultView == nil || manifest.DefaultView.File != "models/Control.sysml" {
		t.Fatalf("unexpected manifest: %+v", manifest)
	}
	actual = invoke(t, 0, apply...)
	if strings.Contains(actual, `"action": "created"`) || strings.Count(actual, `"action": "unchanged"`) != len(planned.Files) {
		t.Fatalf("repeat was not a no-op: %s", actual)
	}
	guide := filepath.Join(project, "contracts", "README.md")
	if err := os.Remove(guide); err != nil {
		t.Fatal(err)
	}
	actual = invoke(t, 0, apply...)
	if strings.Count(actual, `"action": "created"`) != 1 || strings.Count(actual, `"action": "unchanged"`) != len(planned.Files)-1 {
		t.Fatalf("retry did not complete just the missing file: %s", actual)
	}
}

func TestRepositoryValidationNeverReplacesInput(t *testing.T) {
	root := t.TempDir()
	pin := filepath.Join(root, standards.ProjectPinFile)
	original := []byte("{ malformed pin }\n")
	if err := os.WriteFile(pin, original, 0o644); err != nil {
		t.Fatal(err)
	}
	invoke(t, 1, "repo", "validate", "-project-dir", root, "-report", pin)
	if data, err := os.ReadFile(pin); err != nil || !bytes.Equal(data, original) {
		t.Fatalf("validation replaced existing pin: %v", err)
	}
	report := filepath.Join(root, "first-attempt.json")
	invoke(t, 1, "repo", "validate", "-project-dir", root, "-report", report)
	data, err := os.ReadFile(report)
	if err != nil {
		t.Fatal(err)
	}
	var result standards.Result
	if err := json.Unmarshal(data, &result); err != nil || result.Status != "unavailable" || result.Error == "" {
		t.Fatalf("missing unavailable outcome in %q: %v", data, err)
	}
}

func TestRepositorySetupAdoptionPreservesExistingProject(t *testing.T) {
	project := t.TempDir()
	originals := map[string]string{
		"model.sysml":               "package Existing;\r\n",
		".git/config":               "existing Git metadata\n",
		"src/main.go":               "package existing\n",
		"contracts/README.md":       "existing contracts\n",
		projects.MethodologyFile:    "existing project settings\n",
		projects.LegacyManifestName: "existing legacy manifest\n",
		standards.ProjectPinFile:    "existing project pin\n",
	}
	for path, data := range originals {
		name := filepath.Join(project, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		put(t, name, []byte(data))
	}
	message := invoke(t, 1, "repo", "init", "-apply", "-project-dir", project)
	if !strings.Contains(message, "use -adopt") {
		t.Fatalf("existing-project refusal was not actionable: %s", message)
	}
	if _, err := os.Stat(filepath.Join(project, "generated")); !os.IsNotExist(err) {
		t.Fatalf("fresh-project refusal wrote to the checkout: %v", err)
	}
	actual := invoke(t, 0, "repo", "init", "-apply", "-adopt", "-project-dir", project)
	if !strings.Contains(actual, "preserve  contracts/README.md") || !strings.Contains(actual, "created   generated/README.md") {
		t.Fatalf("expected safe adoption actions: %s", actual)
	}
	for path, data := range originals {
		reopened, err := os.ReadFile(filepath.Join(project, filepath.FromSlash(path)))
		if err != nil || string(reopened) != data {
			t.Fatalf("adoption modified %s: %q, %v", path, reopened, err)
		}
	}
	for _, path := range []string{projects.ManifestName, "models"} {
		if _, err := os.Stat(filepath.Join(project, path)); !os.IsNotExist(err) {
			t.Fatalf("adoption created redundant project path %s: %v", path, err)
		}
	}
}

func TestRepositorySetupRejectsConflictingPathsBeforeAnyWrites(t *testing.T) {
	project := t.TempDir()
	if err := os.Mkdir(filepath.Join(project, "Contracts"), 0o755); err != nil {
		t.Fatal(err)
	}
	actual := invoke(t, 1, "repo", "init", "-adopt", "-apply", "-project-dir", project)
	if !strings.Contains(actual, `conflicts with "Contracts"`) {
		t.Fatalf("case-folded project paths were not refused: %s", actual)
	}
	if _, err := os.Stat(filepath.Join(project, "generated")); !os.IsNotExist(err) {
		t.Fatalf("failed preflight wrote to the checkout: %v", err)
	}
}

func TestRepositorySetupRefusesGitMetadataAndSymbolicLinks(t *testing.T) {
	project := t.TempDir()
	gitDir := filepath.Join(project, ".git")
	if err := os.Mkdir(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	message := invoke(t, 1, "repo", "init", "-apply", "-project-dir", filepath.Join(gitDir, "new"))
	if !strings.Contains(message, "outside Git metadata") {
		t.Fatalf("expected protected Git directory: %s", message)
	}
	if entries, err := os.ReadDir(gitDir); err != nil || len(entries) != 0 {
		t.Fatalf("Git directory changed: %v, %v", entries, err)
	}
	t.Run("symlink", func(t *testing.T) {
		outside := t.TempDir()
		if err := os.Symlink(outside, filepath.Join(project, "contracts")); err != nil {
			t.Skipf("symlink creation unavailable: %v", err)
		}
		message := invoke(t, 1, "repo", "init", "-adopt", "-apply", "-project-dir", project)
		if !strings.Contains(message, "symbolic links are not supported") {
			t.Fatalf("expected a symbolic link refusal: %s", message)
		}
		if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
			t.Fatalf("linked external directory changed: %v, %v", entries, err)
		}
	})
}
