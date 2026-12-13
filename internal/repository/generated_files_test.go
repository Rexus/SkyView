package repository

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/Rexus/SkyView/internal/projects"
)

func generatedTestFiles(input string) map[string][]byte {
	return map[string][]byte{
		GeneratedEvidenceFile:     []byte(`{"version":1,"inputSHA256":"` + input + `"}` + "\n"),
		"component/example.go":    []byte("package component\n"),
		"reports/interfaces.json": []byte("[]\n"),
	}
}

func TestGeneratedFilesFirstPublicationAndRepeat(t *testing.T) {
	project := t.TempDir()
	directory := projects.Directory{Path: project}
	input := strings.Repeat("a", 64)
	files := generatedTestFiles(input)
	plan, err := PlanGeneratedFiles(directory, input, files)
	if err != nil || plan.State != "new" || plan.Applied || !plan.CanPublish {
		t.Fatalf("preview: %+v, %v", plan, err)
	}
	if _, err := os.Stat(filepath.Join(project, "generated")); !os.IsNotExist(err) {
		t.Fatalf("preview wrote to disk: %v", err)
	}
	for i, entry := range plan.Files {
		if entry.Action != "new" || len(entry.ProposedSHA256) != 64 || i > 0 && plan.Files[i-1].Path >= entry.Path {
			t.Fatalf("invalid deterministic preview: %+v", plan.Files)
		}
	}
	publication, err := PublishGeneratedFiles(directory, input, files)
	if err != nil || publication.State != "current" || !publication.Applied || publication.PublishedInputSHA256 != input {
		t.Fatalf("publish: %+v, %v", publication, err)
	}
	if attrs := readTestGeneratedFile(t, project, generatedAttributesFile); string(attrs) != generatedAttributes {
		t.Fatalf("portable Git attributes missing: %q", attrs)
	}
	manifest := readTestGeneratedFile(t, project, generatedManifestFile)
	var saved generatedManifest
	if err := json.Unmarshal(manifest, &saved); err != nil || saved.InputSHA256 != input || len(saved.Files) != len(plan.Files) {
		t.Fatalf("invalid ownership manifest: %+v, %v", saved, err)
	}
	for _, entry := range saved.Files {
		data := readTestGeneratedFile(t, project, entry.Path)
		if entry.SHA256 != generatedDigest(data) || entry.Bytes != len(data) {
			t.Fatalf("manifest does not own actual artifact bytes: %+v", entry)
		}
	}
	repeat, err := PublishGeneratedFiles(directory, input, files)
	if err != nil || repeat.State != "current" || repeat.Applied || !repeat.CanPublish {
		t.Fatalf("repeat was not a no-op: %+v, %v", repeat, err)
	}
	if current := readTestGeneratedFile(t, project, generatedManifestFile); !bytes.Equal(manifest, current) {
		t.Fatalf("repeat changed manifest: %q", current)
	}
	otherProject := t.TempDir()
	if _, err := PublishGeneratedFiles(projects.Directory{Path: otherProject}, input, files); err != nil {
		t.Fatal(err)
	}
	if other := readTestGeneratedFile(t, otherProject, generatedManifestFile); !bytes.Equal(manifest, other) {
		t.Fatalf("the same bytes in another checkout did not yield the same manifest: %q", other)
	}
}

func TestGeneratedFilesDriftAndForeignPathsCannotBePublished(t *testing.T) {
	project := t.TempDir()
	directory := projects.Directory{Path: project}
	input := strings.Repeat("a", 64)
	before := generatedTestFiles(input)
	if _, err := PublishGeneratedFiles(directory, input, before); err != nil {
		t.Fatal(err)
	}
	manifest := readTestGeneratedFile(t, project, generatedManifestFile)
	other := strings.Repeat("b", 64)
	after := generatedTestFiles(other)
	delete(after, "reports/interfaces.json")
	after["component/new.go"] = []byte("package component\n")
	plan, err := PlanGeneratedFiles(directory, other, after)
	if err != nil || plan.State != "drift" || plan.CanPublish {
		t.Fatalf("expected a clean drift plan: %+v, %v", plan, err)
	}
	assertTestGeneratedAction(t, plan, GeneratedEvidenceFile, "changed")
	assertTestGeneratedAction(t, plan, "reports/interfaces.json", "stale")
	assertTestGeneratedAction(t, plan, "component/example.go", "unchanged")
	assertTestGeneratedAction(t, plan, "component/new.go", "new")
	if _, err := PublishGeneratedFiles(directory, other, after); err == nil {
		t.Fatal("existing output was allowed to be replaced")
	}
	if err := os.WriteFile(filepath.Join(project, GeneratedDirectory, "component", "example.go"), []byte("authored edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, GeneratedDirectory, "manual.txt"), []byte("manual\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(project, GeneratedDirectory, "reports", "interfaces.json")); err != nil {
		t.Fatal(err)
	}
	plan, err = PublishGeneratedFiles(directory, other, after)
	if err == nil || plan.State != "blocked" || plan.Applied || plan.CanPublish {
		t.Fatalf("expected a blocked publication: %+v, %v", plan, err)
	}
	assertTestGeneratedAction(t, plan, "component/example.go", "disturbed")
	assertTestGeneratedAction(t, plan, "reports/interfaces.json", "disturbed")
	assertTestGeneratedAction(t, plan, "manual.txt", "foreign")
	if !bytes.Equal(manifest, readTestGeneratedFile(t, project, generatedManifestFile)) ||
		string(readTestGeneratedFile(t, project, "component/example.go")) != "authored edit\n" ||
		string(readTestGeneratedFile(t, project, "manual.txt")) != "manual\n" {
		t.Fatal("refused publication changed existing output")
	}
	if _, err := os.Stat(filepath.Join(project, GeneratedDirectory, "component", "new.go")); !os.IsNotExist(err) {
		t.Fatalf("refusal created a candidate file: %v", err)
	}
}

func TestGeneratedFilesRefuseUnownedOrAlteredEvidence(t *testing.T) {
	project := t.TempDir()
	directory := projects.Directory{Path: project}
	input := strings.Repeat("a", 64)
	files := generatedTestFiles(input)
	if err := os.MkdirAll(filepath.Join(project, GeneratedDirectory), 0o755); err != nil {
		t.Fatal(err)
	}
	plan, err := PublishGeneratedFiles(directory, input, files)
	if err == nil || plan.State != "blocked" || !strings.Contains(plan.Problem, "no valid SkyView manifest") {
		t.Fatalf("an empty pre-existing directory was silently adopted: %+v, %v", plan, err)
	}
	if err := os.Remove(filepath.Join(project, GeneratedDirectory)); err != nil {
		t.Fatal(err)
	}
	if _, err := PublishGeneratedFiles(directory, input, files); err != nil {
		t.Fatal(err)
	}
	// This is an edit to otherwise valid bytes, rather than a candidate difference.
	modified := append([]byte(" "), files[GeneratedEvidenceFile]...)
	if err := os.WriteFile(filepath.Join(project, GeneratedDirectory, GeneratedEvidenceFile), modified, 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err = PublishGeneratedFiles(directory, input, files)
	if err == nil || plan.State != "blocked" {
		t.Fatalf("edited evidence was not refused: %+v, %v", plan, err)
	}
	assertTestGeneratedAction(t, plan, GeneratedEvidenceFile, "disturbed")
	if !bytes.Equal(modified, readTestGeneratedFile(t, project, GeneratedEvidenceFile)) {
		t.Fatal("refusal changed the evidence")
	}
}

func TestGeneratedFilesRejectUnsafePathsBeforeWrite(t *testing.T) {
	project := t.TempDir()
	directory := projects.Directory{Path: project}
	input := strings.Repeat("a", 64)
	for _, name := range []string{"../outside.txt", `C:\outside.txt`, "COMPONENT/new.go", "component", "manifest.json", ".gitattributes", "nested/.gitattributes", "nested/.git/config", "NUL.txt"} {
		t.Run(name, func(t *testing.T) {
			files := generatedTestFiles(input)
			files[name] = []byte("forbidden\n")
			if _, err := PublishGeneratedFiles(directory, input, files); err == nil {
				t.Fatalf("unsafe output path %q was accepted", name)
			}
			if _, err := os.Stat(filepath.Join(project, "generated")); !os.IsNotExist(err) {
				t.Fatalf("path preflight wrote to disk: %v", err)
			}
		})
	}
	t.Run("symlink", func(t *testing.T) {
		outside := t.TempDir()
		if err := os.Symlink(outside, filepath.Join(project, "generated")); err != nil {
			t.Skipf("symlink creation unavailable: %v", err)
		}
		if _, err := PublishGeneratedFiles(directory, input, generatedTestFiles(input)); err == nil {
			t.Fatal("generated directory symlink was followed")
		}
		if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
			t.Fatalf("followed symlink or touched its target: %v, %v", entries, err)
		}
	})
}

func TestGeneratedFilesConcurrentFirstPublication(t *testing.T) {
	project := t.TempDir()
	directory := projects.Directory{Path: project}
	start := make(chan struct{})
	input := strings.Repeat("a", 64)
	files := generatedTestFiles(input)
	var workers sync.WaitGroup
	results := make(chan bool, 2)
	for i := 0; i < cap(results); i++ {
		workers.Go(func() {
			<-start
			report, err := PublishGeneratedFiles(directory, input, files)
			results <- err == nil && report.Applied
		})
	}
	close(start)
	workers.Wait()
	close(results)
	applies := 0
	for published := range results {
		if published {
			applies++
		}
	}
	plan, err := PlanGeneratedFiles(directory, input, files)
	if err != nil || plan.State != "current" || applies != 1 {
		t.Fatalf("expected one verified publication, got %d: %+v, %v", applies, plan, err)
	}
}

func TestGeneratedFilesSyncPreservesVerifiedPreviousPublication(t *testing.T) {
	project := t.TempDir()
	directory := projects.Directory{Path: project}
	oldInput, newInput := strings.Repeat("a", 64), strings.Repeat("b", 64)
	before, after := generatedTestFiles(oldInput), generatedTestFiles(newInput)
	delete(after, "reports/interfaces.json")
	after["component/new.go"] = []byte("package component\n")
	developer := filepath.Join(project, "implementation.go")
	if err := os.WriteFile(developer, []byte("package implementation\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := PublishGeneratedFiles(directory, oldInput, before); err != nil {
		t.Fatal(err)
	}
	previousManifest := readTestGeneratedFile(t, project, generatedManifestFile)
	plan, err := PlanGeneratedFiles(directory, newInput, after)
	if err != nil || plan.State != "drift" || !plan.CanSync || plan.CanPublish || plan.BackupPath != "" {
		t.Fatalf("preview did not identify a safe update: %+v, %v", plan, err)
	}
	report, err := SyncGeneratedFiles(directory, newInput, after)
	if err != nil || report.State != "current" || !report.Applied || report.PublishedInputSHA256 != newInput {
		t.Fatalf("sync failed: %+v, %v", report, err)
	}
	if report.BackupPath == "" || strings.HasPrefix(report.BackupPath, GeneratedDirectory+"/") || report.RecoveryPath != "" {
		t.Fatalf("sync did not retain a separate rollback tree: %+v", report)
	}
	backupManifest, err := projects.ReadFile(project, report.BackupPath+"/"+generatedManifestFile, generatedManifestSize)
	if err != nil || !bytes.Equal(backupManifest, previousManifest) {
		t.Fatalf("previous manifest was changed: %q, %v", backupManifest, err)
	}
	for name, expected := range before {
		data, err := projects.ReadFile(project, report.BackupPath+"/"+name, projects.MaxFile)
		if err != nil || !bytes.Equal(data, expected) {
			t.Fatalf("previous bytes for %s were changed: %q, %v", name, data, err)
		}
	}
	for name, expected := range after {
		if data := readTestGeneratedFile(t, project, name); !bytes.Equal(data, expected) {
			t.Fatalf("replacement bytes for %s differ: %q", name, data)
		}
	}
	if _, err := os.Stat(filepath.Join(project, GeneratedDirectory, "reports", "interfaces.json")); !os.IsNotExist(err) {
		t.Fatalf("obsolete output survived in the new publication: %v", err)
	}
	data, err := os.ReadFile(developer)
	if err != nil || string(data) != "package implementation\n" {
		t.Fatalf("developer source changed: %q, %v", data, err)
	}
	repeat, err := SyncGeneratedFiles(directory, newInput, after)
	if err != nil || repeat.State != "current" || repeat.Applied || repeat.BackupPath != "" {
		t.Fatalf("repeat was not a no-op: %+v, %v", repeat, err)
	}

	// A rollback receipt is a complete tree that can be moved back after the
	// caller moves the replacement aside.
	moved := filepath.Join(project, "generated", "replacement")
	if err := os.Rename(filepath.Join(project, GeneratedDirectory), moved); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(project, report.BackupPath), filepath.Join(project, GeneratedDirectory)); err != nil {
		t.Fatal(err)
	}
	restored, err := PlanGeneratedFiles(directory, oldInput, before)
	if err != nil || restored.State != "current" {
		t.Fatalf("archived publication was not restorable: %+v, %v", restored, err)
	}
}

func TestGeneratedFilesConcurrentSyncPublishesOnce(t *testing.T) {
	project := t.TempDir()
	directory := projects.Directory{Path: project}
	oldInput, newInput := strings.Repeat("a", 64), strings.Repeat("b", 64)
	before, after := generatedTestFiles(oldInput), generatedTestFiles(newInput)
	if _, err := PublishGeneratedFiles(directory, oldInput, before); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan bool, 2)
	var workers sync.WaitGroup
	for i := 0; i < cap(results); i++ {
		workers.Go(func() {
			<-start
			report, err := SyncGeneratedFiles(directory, newInput, after)
			results <- err == nil && report.Applied
		})
	}
	close(start)
	workers.Wait()
	close(results)
	publications := 0
	for applied := range results {
		if applied {
			publications++
		}
	}
	plan, err := PlanGeneratedFiles(directory, newInput, after)
	if err != nil || plan.State != "current" || publications != 1 {
		t.Fatalf("expected one verified sync, got %d: %+v, %v", publications, plan, err)
	}
	entries, err := os.ReadDir(filepath.Join(project, "generated"))
	if err != nil || len(entries) != 2 {
		t.Fatalf("expected only current output and one archive: %v, %v", entries, err)
	}
}

func TestGeneratedFilesSyncRefusesSameInputAndDisturbedOutputs(t *testing.T) {
	project := t.TempDir()
	directory := projects.Directory{Path: project}
	oldInput, newInput := strings.Repeat("a", 64), strings.Repeat("b", 64)
	before, after := generatedTestFiles(oldInput), generatedTestFiles(newInput)
	if _, err := PublishGeneratedFiles(directory, oldInput, before); err != nil {
		t.Fatal(err)
	}
	inconsistent := generatedTestFiles(oldInput)
	inconsistent["component/example.go"] = []byte("package wrong\n")
	report, err := SyncGeneratedFiles(directory, oldInput, inconsistent)
	if err == nil || report.CanSync || report.BackupPath != "" || !strings.Contains(report.Problem, "same input") {
		t.Fatalf("same-input output difference was accepted: %+v, %v", report, err)
	}
	disturbed := filepath.Join(project, GeneratedDirectory, "component", "example.go")
	if err := os.WriteFile(disturbed, []byte("hand edit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	report, err = SyncGeneratedFiles(directory, newInput, after)
	if err == nil || report.State != "blocked" || report.CanSync || report.BackupPath != "" {
		t.Fatalf("modified output was accepted for replacement: %+v, %v", report, err)
	}
	assertTestGeneratedAction(t, report, "component/example.go", "disturbed")
	if data := readTestGeneratedFile(t, project, "component/example.go"); string(data) != "hand edit\n" {
		t.Fatalf("refused sync altered a hand edit: %q", data)
	}
	entries, err := os.ReadDir(filepath.Join(project, "generated"))
	if err != nil || len(entries) != 1 || entries[0].Name() != "aac" {
		t.Fatalf("preflight refusal created extra files: %v, %v", entries, err)
	}
}

func TestGeneratedFilesInterruptedSyncBlocksFirstPublication(t *testing.T) {
	project := t.TempDir()
	directory := projects.Directory{Path: project}
	oldInput, newInput := strings.Repeat("a", 64), strings.Repeat("b", 64)
	before, after := generatedTestFiles(oldInput), generatedTestFiles(newInput)
	if _, err := PublishGeneratedFiles(directory, oldInput, before); err != nil {
		t.Fatal(err)
	}
	generated := filepath.Join(project, "generated")
	archive := filepath.Join(generated, ".skyview-aac-interrupted")
	if err := os.Mkdir(archive, 0o700); err != nil {
		t.Fatal(err)
	}
	previous := filepath.Join(archive, "previous")
	if err := os.Rename(filepath.Join(project, GeneratedDirectory), previous); err != nil {
		t.Fatal(err)
	}
	lock := filepath.Join(generated, generatedLockFile)
	receipt := []byte("generated/.skyview-aac-interrupted\n")
	if err := os.WriteFile(lock, receipt, 0o600); err != nil {
		t.Fatal(err)
	}
	plan, err := PlanGeneratedFiles(directory, newInput, after)
	if err != nil || plan.State != "blocked" || plan.CanPublish || plan.CanSync ||
		plan.RecoveryPath != "generated/"+generatedLockFile {
		t.Fatalf("interrupted sync has no recovery receipt: %+v, %v", plan, err)
	}
	if report, err := PublishGeneratedFiles(directory, newInput, after); err == nil || report.CanPublish {
		t.Fatalf("first publication bypassed the interrupted sync: %+v, %v", report, err)
	}
	if _, err := os.Stat(filepath.Join(project, GeneratedDirectory)); !os.IsNotExist(err) {
		t.Fatalf("blocked publication recreated the current directory: %v", err)
	}
	if data, err := os.ReadFile(filepath.Join(previous, GeneratedEvidenceFile)); err != nil ||
		!bytes.Equal(data, before[GeneratedEvidenceFile]) {
		t.Fatalf("blocked operation changed the retained prior output: %q, %v", data, err)
	}
	if data, err := os.ReadFile(lock); err != nil || !bytes.Equal(data, receipt) {
		t.Fatalf("blocked operation changed the recovery receipt: %q, %v", data, err)
	}
}

func TestGeneratedFilesRejectReplacedDirectoryIdentity(t *testing.T) {
	project := t.TempDir()
	name := filepath.Join(project, "generated")
	if err := os.Mkdir(name, 0o755); err != nil {
		t.Fatal(err)
	}
	parent, err := os.OpenRoot(project)
	if err != nil {
		t.Fatal(err)
	}
	defer parent.Close()
	selected, err := parent.Lstat("generated")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(name, filepath.Join(project, "moved-generated")); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(name, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := verifyGeneratedIdentity(parent, "generated", selected); err == nil {
		t.Fatal("a replacement directory was accepted as the original generated root")
	}
}

func assertTestGeneratedAction(t *testing.T, report *GeneratedFilesReport, name, action string) {
	t.Helper()
	for _, entry := range report.Files {
		if entry.Path == name {
			if entry.Action != action {
				t.Fatalf("action for %s is %s, want %s", name, entry.Action, action)
			}
			return
		}
	}
	t.Fatalf("no action for %s: %+v", name, report.Files)
}

func readTestGeneratedFile(t *testing.T, root, name string) []byte {
	t.Helper()
	data, err := projects.ReadFile(root, GeneratedDirectory+"/"+name, projects.MaxFile)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
