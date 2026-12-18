package projects

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"sort"
	"strings"
	"unicode/utf8"
)

const ManifestName = ".skyview.project.json"
const LegacyManifestName = "skyview.project.json"
const MaxFile = 16 << 20
const MaxArchive = 64 << 20
const MaxEntries = 4000

var errRemoved = errors.New("project removed")

type Origin struct {
	Kind       string `json:"kind"`
	Repository string `json:"repository,omitempty"`
	Ref        string `json:"ref,omitempty"`
	Commit     string `json:"commit,omitempty"`
	Directory  string `json:"directory,omitempty"`
	Example    string `json:"example,omitempty"`
}
type Manifest struct {
	Version           int                `json:"version"`
	Name              string             `json:"name"`
	Origin            Origin             `json:"origin"`
	WorkspaceID       string             `json:"workspaceId,omitempty"`
	Removed           bool               `json:"removed,omitempty"`
	DefaultView       *DefaultView       `json:"defaultView,omitempty"`
	GitIgnoreWarnings []GitIgnoreWarning `json:"gitIgnoreWarnings,omitempty"`
}

// GitIgnoreWarning describes missing snapshot paths that match a committed ignore rule.
type GitIgnoreWarning struct {
	Kind     string `json:"kind"`
	Path     string `json:"path"`
	RuleFile string `json:"ruleFile"`
	Count    int    `json:"count"`
}

type DefaultView struct {
	File string `json:"file"`
	ID   string `json:"id"`
}

type Info struct {
	ReadOnly bool   `json:"readOnly,omitempty"`
	ID       string `json:"id"`
	Manifest
	ManifestFile string `json:"-"`
}

func ValidID(id string) bool {
	if id == "" || len(id) > 90 || strings.HasPrefix(id, ".") {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}
func Read(root, id string) (Info, error) {
	if !ValidID(id) {
		return Info{}, fmt.Errorf("invalid project ID")
	}
	name, err := MetadataPath(root, id+"/"+ManifestName, id+"/"+LegacyManifestName)
	if err != nil {
		return Info{}, err
	}
	data, err := ReadFile(root, name, 16<<10)
	if err != nil {
		return Info{}, err
	}
	var m Manifest
	if json.Unmarshal(data, &m) != nil || m.Version != 1 || strings.TrimSpace(m.Name) == "" {
		return Info{}, fmt.Errorf("invalid project manifest")
	}
	if m.Removed {
		return Info{}, errRemoved
	}
	return Info{ID: id, Manifest: m, ManifestFile: name}, nil
}
func List(root string) ([]Info, error) {
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return []Info{}, nil
	}
	if err != nil {
		return nil, err
	}
	result := []Info{}
	for _, entry := range entries {
		if !entry.IsDir() || !ValidID(entry.Name()) {
			continue
		}
		info, err := Read(root, entry.Name())
		// A directory copied into the catalog only becomes a project once its manifest exists.
		if errors.Is(err, errRemoved) || errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		result = append(result, info)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Name < result[j].Name })
	return result, nil
}

// Create publishes one complete directory. Caller owns catalog serialization.
func Create(root string, manifest Manifest, files map[string][]byte) (Info, error) {
	manifest.Name = strings.TrimSpace(manifest.Name)
	if manifest.Name == "" || len(manifest.Name) > 120 {
		return Info{}, fmt.Errorf("project name must be 1–120 characters")
	}
	manifest.Version = 1
	manifest.Removed = false
	if err := os.MkdirAll(root, 0755); err != nil {
		return Info{}, err
	}
	catalog, err := os.OpenRoot(root)
	if err != nil {
		return Info{}, err
	}
	defer catalog.Close()
	stage := ".import-" + rand.Text()
	if err := catalog.Mkdir(stage, 0o700); err != nil {
		return Info{}, err
	}
	defer catalog.RemoveAll(stage)
	staging, err := catalog.OpenRoot(stage)
	if err != nil {
		return Info{}, err
	}
	defer staging.Close()
	modelCount, total := 0, 0
	names := map[string]bool{}
	spellings := map[string]string{}
	if len(files) > MaxEntries {
		return Info{}, fmt.Errorf("too many project files")
	}
	for name, data := range files {
		if !Relative(name) || !Included(name) {
			return Info{}, fmt.Errorf("unsupported project path %q", name)
		}
		if strings.EqualFold(name, ManifestName) || strings.EqualFold(name, LegacyManifestName) {
			if name != ManifestName && name != LegacyManifestName {
				return Info{}, fmt.Errorf("manifest filename must be %s", ManifestName)
			}
			continue
		}
		if err := recordPath(spellings, name); err != nil {
			return Info{}, err
		}
		if names[strings.ToLower(name)] {
			return Info{}, fmt.Errorf("case-colliding project paths")
		}
		names[strings.ToLower(name)] = true
		if len(data) > MaxFile {
			return Info{}, fmt.Errorf("project file exceeds 16 MiB")
		}
		total += len(data)
		if total > MaxArchive {
			return Info{}, fmt.Errorf("project exceeds 64 MiB")
		}
		if ModelPath(name) {
			if !utf8.Valid(data) {
				return Info{}, fmt.Errorf("SysML source must be UTF-8")
			}
			modelCount++
		}
		if err = staging.MkdirAll(path.Dir(name), 0o755); err != nil {
			return Info{}, err
		}
		if err = staging.WriteFile(name, data, 0o644); err != nil {
			return Info{}, err
		}
	}
	if modelCount == 0 {
		return Info{}, fmt.Errorf("selected directory contains no .sysml models")
	}
	data, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return Info{}, err
	}
	if err = staging.WriteFile(ManifestName, append(data, '\n'), 0o644); err != nil {
		return Info{}, err
	}
	suffix := make([]byte, 8)
	if _, err = rand.Read(suffix); err != nil {
		return Info{}, err
	}
	id := "project-" + hex.EncodeToString(suffix)
	// Close the stage handle before moving the directory on Windows.
	if err = staging.Close(); err != nil {
		return Info{}, err
	}
	if _, err = catalog.Lstat(id); !os.IsNotExist(err) {
		if err == nil {
			err = fmt.Errorf("project ID already exists")
		}
		return Info{}, err
	}
	if err = catalog.Rename(stage, id); err != nil {
		return Info{}, err
	}
	return Info{ID: id, Manifest: manifest}, nil
}
