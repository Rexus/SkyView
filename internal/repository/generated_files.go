package repository

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/Rexus/SkyView/internal/projects"
)

const (
	GeneratedDirectory      = "generated/aac"
	GeneratedEvidenceFile   = "evidence.json"
	generatedManifestFile   = "manifest.json"
	generatedManifestSize   = 512 << 10
	generatedAttributesFile = ".gitattributes"
	generatedAttributes     = "* -text\n"
	generatedLockFile       = ".skyview-aac-lock"
)

type GeneratedFilesReport struct {
	Version              int                   `json:"version"`
	State                string                `json:"state"`
	InputSHA256          string                `json:"inputSHA256"`
	PublishedInputSHA256 string                `json:"publishedInputSHA256,omitempty"`
	CanPublish           bool                  `json:"canPublish"`
	CanSync              bool                  `json:"canSync"`
	Applied              bool                  `json:"applied"`
	Problem              string                `json:"problem,omitempty"`
	BackupPath           string                `json:"backupPath,omitempty"`
	RecoveryPath         string                `json:"recoveryPath,omitempty"`
	Files                []GeneratedFileChange `json:"files"`
}

type GeneratedFileChange struct {
	Path           string `json:"path"`
	Action         string `json:"action"`
	CurrentSHA256  string `json:"currentSHA256,omitempty"`
	ProposedSHA256 string `json:"proposedSHA256,omitempty"`
}

type generatedManifest struct {
	Version     int                  `json:"version"`
	InputSHA256 string               `json:"inputSHA256"`
	Files       []generatedFileEntry `json:"files"`
}

type generatedFileEntry struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Bytes  int    `json:"bytes"`
}

// PlanGeneratedFiles compares the candidate files (relative to GeneratedDirectory)
// to both the published manifest and the actual files. It does not write to disk.
func PlanGeneratedFiles(directory projects.Directory, inputSHA256 string, files map[string][]byte) (*GeneratedFilesReport, error) {
	root, err := directory.Open()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	manifest, err := buildGeneratedManifest(inputSHA256, files)
	if err != nil {
		return nil, err
	}
	if _, err := encodeGeneratedManifest(manifest); err != nil {
		return nil, err
	}
	report, err := planGeneratedFiles(root, manifest)
	if err != nil {
		return nil, err
	}
	if err := inspectGeneratedLock(root, report); err != nil {
		return nil, err
	}
	return report, nil
}

// PublishGeneratedFiles creates a first publication exclusively. The manifest is
// published last. Until it exists and every file matches, there is no trusted
// publication. Existing output is either already current or left untouched.
func PublishGeneratedFiles(directory projects.Directory, inputSHA256 string, files map[string][]byte) (*GeneratedFilesReport, error) {
	return applyGeneratedFiles(directory, inputSHA256, files, false)
}

// SyncGeneratedFiles applies a reviewed change to a verified publication.
// The previous tree stays available at BackupPath.
func SyncGeneratedFiles(directory projects.Directory, inputSHA256 string, files map[string][]byte) (*GeneratedFilesReport, error) {
	return applyGeneratedFiles(directory, inputSHA256, files, true)
}

func applyGeneratedFiles(directory projects.Directory, inputSHA256 string, files map[string][]byte, sync bool) (report *GeneratedFilesReport, err error) {
	root, err := directory.Open()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	manifest, err := buildGeneratedManifest(inputSHA256, files)
	if err != nil {
		return nil, err
	}
	encoded, err := encodeGeneratedManifest(manifest)
	if err != nil {
		return nil, err
	}
	report, err = planGeneratedFiles(root, manifest)
	if err != nil {
		return report, err
	}
	if err := inspectGeneratedLock(root, report); err != nil {
		return report, err
	}
	if err := allowGeneratedApply(report, sync); err != nil {
		return report, err
	}
	if report.State == "current" {
		return report, nil
	}
	parentDir := projects.Directory{Root: root, Child: "generated"}
	parent, err := parentDir.Open()
	if errors.Is(err, os.ErrNotExist) {
		if err := root.Mkdir("generated", 0o755); err != nil && !errors.Is(err, os.ErrExist) {
			return report, err
		}
		parent, err = parentDir.Open()
	}
	if err != nil {
		return report, err
	}
	defer parent.Close()
	if err := checkSpelling(root.FS(), "generated/"+generatedLockFile); err != nil {
		return report, err
	}
	lock, err := parent.OpenFile(generatedLockFile, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		report.State, report.CanPublish, report.CanSync = "blocked", false, false
		report.RecoveryPath = path.Join("generated", generatedLockFile)
		return report, fmt.Errorf("reserve generated output operation at %s: %w", report.RecoveryPath, err)
	}
	lockInfo, err := lock.Stat()
	if err != nil {
		lock.Close()
		report.RecoveryPath = path.Join("generated", generatedLockFile)
		return report, err
	}
	retainLock := false
	defer func() {
		closeErr := lock.Close()
		if !retainLock {
			cleanupErr := verifyGeneratedIdentity(parent, generatedLockFile, lockInfo)
			if cleanupErr == nil {
				cleanupErr = parent.Remove(generatedLockFile)
			}
			if cleanupErr = errors.Join(closeErr, cleanupErr); cleanupErr != nil {
				report.RecoveryPath = path.Join("generated", generatedLockFile)
				err = errors.Join(err, fmt.Errorf("release generated output operation at %s: %w",
					report.RecoveryPath, cleanupErr))
			}
		}
	}()
	rescanned, err := planGeneratedFiles(root, manifest)
	if err != nil {
		return report, err
	}
	priorInput := report.PublishedInputSHA256
	report = rescanned
	if err := allowGeneratedApply(report, sync); err != nil {
		return report, err
	}
	if report.State == "current" {
		return report, nil
	}
	if sync {
		if report.PublishedInputSHA256 != priorInput {
			return report, fmt.Errorf("published input changed before the sync reservation")
		}
		archive := ".skyview-aac-" + strings.ToLower(rand.Text())
		if err := parent.Mkdir(archive, 0o700); err != nil {
			return report, fmt.Errorf("reserve generated output archive: %w", err)
		}
		report.RecoveryPath = path.Join("generated", archive)
		if _, err := fmt.Fprintln(lock, report.RecoveryPath); err != nil {
			return report, fmt.Errorf("record generated update recovery path: %w", err)
		}
		if err := lock.Sync(); err != nil {
			return report, fmt.Errorf("record generated update recovery path: %w", err)
		}
		if err := archiveGeneratedPublication(root, parent, archive, manifest, encoded, files, report); err != nil {
			// A move may have completed even when its follow-up verification failed.
			retainLock = report.BackupPath != ""
			return report, fmt.Errorf("sync generated output, retained work at %s: %w", report.RecoveryPath, err)
		}
		retainLock = true
	}
	if err := verifyGeneratedDirectory(root, parent, "generated"); err != nil {
		return report, err
	}
	if err := publishGeneratedFolder(parent, "aac", manifest, encoded, files); err != nil {
		if report.RecoveryPath != "" {
			err = fmt.Errorf("publish replacement, retained work at %s: %w", report.RecoveryPath, err)
		}
		return report, err
	}
	verified, err := planGeneratedFiles(root, manifest)
	if err != nil {
		return report, fmt.Errorf("generated publication failed final verification: %w", err)
	}
	if verified.State != "current" {
		return report, fmt.Errorf("generated publication failed final verification: %s", verified.Problem)
	}
	verified.Applied = true
	verified.BackupPath = report.BackupPath
	retainLock = false
	return verified, nil
}

func inspectGeneratedLock(root *os.Root, report *GeneratedFilesReport) error {
	lock := path.Join("generated", generatedLockFile)
	if err := checkSpelling(root.FS(), lock); err != nil {
		return err
	}
	if _, err := root.Lstat(lock); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	report.State, report.CanPublish, report.CanSync = "blocked", false, false
	report.Problem = "a generated-output operation is active or interrupted, inspect " + lock
	report.RecoveryPath = lock
	return nil
}

func allowGeneratedApply(report *GeneratedFilesReport, sync bool) error {
	if !sync && report.CanPublish || sync && report.CanSync {
		return nil
	}
	if sync && report.State == "new" {
		return fmt.Errorf("there is no published output to sync, use generate -apply for the first publication")
	}
	return fmt.Errorf("generated output publication refused: %s", report.Problem)
}

func archiveGeneratedPublication(root, parent *os.Root, archive string, desired generatedManifest, encoded []byte, files map[string][]byte, report *GeneratedFilesReport) error {
	selectedArchive, err := (projects.Directory{Root: parent, Child: archive}).Open()
	if err != nil {
		return err
	}
	defer selectedArchive.Close()
	old, original, err := verifiedGeneratedFolder(parent, "aac")
	if err != nil {
		return err
	}
	if old.InputSHA256 != report.PublishedInputSHA256 {
		return fmt.Errorf("published input changed after the sync preview")
	}
	if err := publishGeneratedFolder(parent, path.Join(archive, "candidate"), desired, encoded, files); err != nil {
		return err
	}
	staged, _, err := verifiedGeneratedFolder(parent, path.Join(archive, "candidate"))
	if err != nil {
		return err
	}
	if !sameGeneratedManifest(desired, staged) {
		return fmt.Errorf("staged output changed before publication")
	}
	// Recheck the prior bytes after staging. An external edit can still race
	// the move, so the archived directory is retained and verified again.
	current, identity, err := verifiedGeneratedFolder(parent, "aac")
	if err != nil {
		return err
	}
	if !os.SameFile(original, identity) || !sameGeneratedManifest(old, current) {
		return fmt.Errorf("published output changed during staging")
	}
	if err := verifyGeneratedDirectory(root, parent, "generated"); err != nil {
		return err
	}
	if err := verifyGeneratedDirectory(parent, selectedArchive, archive); err != nil {
		return err
	}
	if err := verifyGeneratedIdentity(parent, "aac", original); err != nil {
		return err
	}
	previous := path.Join(archive, "previous")
	if _, err := parent.Lstat(previous); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("generated archive destination is not available")
	}
	if err := parent.Rename("aac", previous); err != nil {
		return fmt.Errorf("retain previous generated output: %w", err)
	}
	report.BackupPath = path.Join("generated", previous)
	if err := verifyGeneratedDirectory(parent, selectedArchive, archive); err != nil {
		return err
	}
	saved, moved, err := verifiedGeneratedFolder(selectedArchive, "previous")
	if err != nil {
		return err
	}
	if !os.SameFile(original, moved) || !sameGeneratedManifest(old, saved) {
		return fmt.Errorf("archived publication changed during the move")
	}
	return nil
}

func publishGeneratedFolder(parent *os.Root, name string, manifest generatedManifest, encoded []byte, files map[string][]byte) error {
	if err := checkSpelling(parent.FS(), name); err != nil {
		return err
	}
	if err := parent.Mkdir(name, 0o755); err != nil {
		return fmt.Errorf("reserve generated directory %s: %w", name, err)
	}
	output, err := (projects.Directory{Root: parent, Child: name}).Open()
	if err != nil {
		return err
	}
	defer output.Close()
	directory := projects.Directory{Root: output, Child: "."}
	for _, entry := range manifest.Files {
		if err := directory.CreateFile(entry.Path, generatedContent(entry.Path, files), 0o644, 0o755); err != nil {
			return fmt.Errorf("publish %s: %w", entry.Path, err)
		}
	}
	if err := verifyGeneratedDirectory(parent, output, name); err != nil {
		return err
	}
	if err := directory.CreateFile(generatedManifestFile, encoded, 0o644, 0o755); err != nil {
		return err
	}
	return verifyGeneratedDirectory(parent, output, name)
}

func verifiedGeneratedFolder(parent *os.Root, name string) (generatedManifest, os.FileInfo, error) {
	folder, err := (projects.Directory{Root: parent, Child: name}).Open()
	if err != nil {
		return generatedManifest{}, nil, err
	}
	defer folder.Close()
	directory := projects.Directory{Root: folder, Child: "."}
	manifest, err := readGeneratedManifest(directory)
	if err != nil {
		return generatedManifest{}, nil, err
	}
	report, err := compareGeneratedFiles(&GeneratedFilesReport{}, directory, folder.FS(), manifest, manifest)
	if err != nil {
		return generatedManifest{}, nil, err
	}
	if report.State != "current" {
		return generatedManifest{}, nil, fmt.Errorf("%s: %s", name, report.Problem)
	}
	latest, err := readGeneratedManifest(directory)
	if err != nil {
		return generatedManifest{}, nil, err
	}
	if !sameGeneratedManifest(manifest, latest) {
		return generatedManifest{}, nil, fmt.Errorf("%s manifest changed during verification", name)
	}
	identity, err := folder.Stat(".")
	if err != nil {
		return generatedManifest{}, nil, err
	}
	return manifest, identity, verifyGeneratedIdentity(parent, name, identity)
}

func sameGeneratedManifest(a, b generatedManifest) bool {
	return a.Version == b.Version && a.InputSHA256 == b.InputSHA256 && slices.Equal(a.Files, b.Files)
}

func verifyGeneratedDirectory(root, selected *os.Root, name string) error {
	before, err := selected.Stat(".")
	if err != nil {
		return err
	}
	return verifyGeneratedIdentity(root, name, before)
}

func verifyGeneratedIdentity(root *os.Root, name string, expected os.FileInfo) error {
	after, err := (projects.Directory{Root: root, Child: "."}).Stat(name)
	if err != nil || !os.SameFile(expected, after) {
		return fmt.Errorf("%s changed during publication", name)
	}
	return nil
}

func buildGeneratedManifest(inputSHA256 string, files map[string][]byte) (generatedManifest, error) {
	if len(files) >= projects.MaxEntries {
		return generatedManifest{}, fmt.Errorf("too many generated files")
	}
	if _, present := files[generatedAttributesFile]; present {
		return generatedManifest{}, fmt.Errorf("%s is managed by SkyView", generatedAttributesFile)
	}
	manifest := generatedManifest{Version: 1, InputSHA256: inputSHA256}
	total := 0
	names := slices.AppendSeq([]string{generatedAttributesFile}, maps.Keys(files))
	slices.Sort(names)
	for _, name := range names {
		data := generatedContent(name, files)
		if len(data) > projects.MaxFile || total > projects.MaxArchive-len(data) {
			return generatedManifest{}, fmt.Errorf("generated files exceed the publication byte limits")
		}
		total += len(data)
		manifest.Files = append(manifest.Files, generatedFileEntry{Path: name, SHA256: generatedDigest(data), Bytes: len(data)})
	}
	return manifest, validateGeneratedManifest(manifest)
}

func generatedContent(name string, files map[string][]byte) []byte {
	if name == generatedAttributesFile {
		return []byte(generatedAttributes)
	}
	return files[name]
}

func validateGeneratedManifest(manifest generatedManifest) error {
	if manifest.Version != 1 || !validGeneratedDigest(manifest.InputSHA256) || len(manifest.Files) > projects.MaxEntries {
		return fmt.Errorf("invalid generated manifest version, input hash or file count")
	}
	spellings := map[string]string{}
	fileNames := map[string]bool{}
	total := 0
	for _, entry := range manifest.Files {
		name := entry.Path
		if !projects.Relative(GeneratedDirectory+"/"+name) || !validGeneratedDigest(entry.SHA256) {
			return fmt.Errorf("invalid generated artifact path or digest %q", name)
		}
		if entry.Bytes < 0 || entry.Bytes > projects.MaxFile || total > projects.MaxArchive-entry.Bytes {
			return fmt.Errorf("invalid generated artifact size %q", name)
		}
		if name == generatedAttributesFile && (entry.Bytes != len(generatedAttributes) || entry.SHA256 != generatedDigest([]byte(generatedAttributes))) {
			return fmt.Errorf("generated manifest differs from the required Git attributes")
		}
		total += entry.Bytes
		for _, char := range name {
			if !(char >= 'A' && char <= 'Z' || char >= 'a' && char <= 'z' || char >= '0' && char <= '9' || strings.ContainsRune("/._-", char)) {
				return fmt.Errorf("nonportable generated path %q", name)
			}
		}
		if fileNames[name] || strings.EqualFold(strings.SplitN(name, "/", 2)[0], generatedManifestFile) {
			return fmt.Errorf("duplicate or reserved generated path %q", name)
		}
		for current := name; current != "."; current = path.Dir(current) {
			component := path.Base(current)
			if len(component) > 255 {
				return fmt.Errorf("nonportable generated path component in %q", name)
			}
			if strings.EqualFold(component, ".git") ||
				strings.EqualFold(component, generatedAttributesFile) && current != generatedAttributesFile {
				return fmt.Errorf("reserved generated path %q", name)
			}
			fold := strings.ToLower(current)
			if old, present := spellings[fold]; present && old != current {
				return fmt.Errorf("case-conflicting generated paths %q and %q", old, current)
			}
			spellings[fold] = current
		}
		fileNames[name] = true
	}
	if len(spellings)+2 > projects.MaxEntries*4 {
		return fmt.Errorf("generated paths exceed the inventory limit")
	}
	for name := range fileNames {
		for dir := path.Dir(name); dir != "."; dir = path.Dir(dir) {
			if fileNames[dir] {
				return fmt.Errorf("generated path %q is both a file and directory", dir)
			}
		}
	}
	if !fileNames[GeneratedEvidenceFile] {
		return fmt.Errorf("generated files require %s", GeneratedEvidenceFile)
	}
	if !fileNames[generatedAttributesFile] {
		return fmt.Errorf("generated manifest requires %s", generatedAttributesFile)
	}
	return nil
}

func generatedDigest(data []byte) string {
	digest := sha256.Sum256(data)
	return hex.EncodeToString(digest[:])
}

func validGeneratedDigest(digest string) bool {
	return len(digest) == 64 && strings.Trim(digest, "0123456789abcdef") == ""
}

func encodeGeneratedManifest(manifest generatedManifest) ([]byte, error) {
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	if len(data) >= generatedManifestSize {
		return nil, fmt.Errorf("generated manifest exceeds its size limit")
	}
	return append(data, '\n'), nil
}

func readGeneratedManifest(dir projects.Directory) (generatedManifest, error) {
	var manifest generatedManifest
	data, err := dir.ReadFile(generatedManifestFile, generatedManifestSize)
	if err != nil {
		return manifest, err
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		return manifest, fmt.Errorf("invalid generated manifest JSON")
	}
	if err := validateGeneratedManifest(manifest); err != nil {
		return manifest, err
	}
	if !slices.IsSortedFunc(manifest.Files, func(a, b generatedFileEntry) int { return strings.Compare(a.Path, b.Path) }) {
		return manifest, fmt.Errorf("generated manifest entries are not sorted")
	}
	canonical, err := encodeGeneratedManifest(manifest)
	if err != nil || !bytes.Equal(canonical, data) {
		return manifest, fmt.Errorf("generated manifest differs from the canonical encoding")
	}
	return manifest, nil
}

func planGeneratedFiles(root *os.Root, desired generatedManifest) (*GeneratedFilesReport, error) {
	selected := projects.Directory{Root: root, Child: GeneratedDirectory}
	output, err := selected.Open()
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := checkSpelling(root.FS(), GeneratedDirectory); err != nil {
		if output != nil {
			output.Close()
		}
		return nil, err
	}
	report := &GeneratedFilesReport{Version: 1, State: "new", InputSHA256: desired.InputSHA256, CanPublish: true}
	if output == nil {
		for _, entry := range desired.Files {
			report.Files = append(report.Files, GeneratedFileChange{Path: entry.Path, Action: "new", ProposedSHA256: entry.SHA256})
		}
		return report, nil
	}
	defer output.Close()
	directory := projects.Directory{Root: output, Child: "."}
	old, err := readGeneratedManifest(directory)
	if err != nil {
		old = generatedManifest{}
		report.Problem = "generated output has no valid SkyView manifest: " + err.Error()
	}
	report.PublishedInputSHA256 = old.InputSHA256
	return compareGeneratedFiles(report, directory, output.FS(), old, desired)
}

func compareGeneratedFiles(report *GeneratedFilesReport, directory projects.Directory, root fs.FS, old, desired generatedManifest) (*GeneratedFilesReport, error) {
	changes := map[string]GeneratedFileChange{}
	oldFiles := map[string]generatedFileEntry{}
	oldDirs := map[string]bool{".": true}
	for _, entry := range old.Files {
		oldFiles[entry.Path] = entry
		changes[entry.Path] = GeneratedFileChange{Path: entry.Path}
		for dir := path.Dir(entry.Path); dir != "."; dir = path.Dir(dir) {
			oldDirs[dir] = true
		}
	}
	for _, entry := range desired.Files {
		changes[entry.Path] = GeneratedFileChange{Path: entry.Path, ProposedSHA256: entry.SHA256}
	}
	visited := 0
	err := fs.WalkDir(root, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		visited++
		if visited > projects.MaxEntries*4 {
			return fmt.Errorf("generated working directory exceeds the inventory limit")
		}
		if name == generatedManifestFile || entry.IsDir() && oldDirs[name] {
			return nil
		}
		change := changes[name]
		change.Path = name
		previous, owned := oldFiles[name]
		change.Action = "foreign"
		if owned {
			change.Action = "disturbed"
			info, err := entry.Info()
			if err == nil && info.Mode().IsRegular() && info.Size() == int64(previous.Bytes) {
				data, err := directory.ReadFile(name, int64(previous.Bytes))
				if err == nil {
					change.CurrentSHA256 = generatedDigest(data)
				}
				if change.CurrentSHA256 == previous.SHA256 {
					change.Action = compareOutputHashes(previous.SHA256, change.ProposedSHA256)
				}
			}
		}
		changes[name] = change
		if entry.IsDir() {
			return fs.SkipDir
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	report.State = "current"
	for _, name := range slices.Sorted(maps.Keys(changes)) {
		change := changes[name]
		if change.Action == "" {
			change.Action = "new"
			if _, present := oldFiles[name]; present {
				change.Action = "disturbed"
			}
		}
		switch change.Action {
		case "foreign", "disturbed":
			if report.Problem == "" {
				report.Problem = "generated output contains unowned or modified paths"
			}
		case "new", "changed", "stale":
			report.State = "drift"
		}
		report.Files = append(report.Files, change)
	}
	if report.Problem != "" {
		report.State = "blocked"
	} else if report.State != "current" || old.InputSHA256 != desired.InputSHA256 {
		report.State = "drift"
		report.Problem = "published outputs need review before a replacement"
		if old.InputSHA256 == desired.InputSHA256 {
			report.Problem = "proposed output differs from publication for the same input"
		}
	}
	report.CanPublish = report.State == "current"
	report.CanSync = report.CanPublish || report.State == "drift" && old.InputSHA256 != desired.InputSHA256
	return report, nil
}

func compareOutputHashes(old, desired string) string {
	if desired == "" {
		return "stale"
	}
	if old == desired {
		return "unchanged"
	}
	return "changed"
}
