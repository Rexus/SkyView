package standards

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const releaseRepository = "https://github.com/Systems-Modeling/SysML-v2-Release"

var bundleTag = regexp.MustCompile(`^\d{4}-\d{2}(\.\d+)?$`)
var digestPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)
var commitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)
var languageVersion = regexp.MustCompile(`^\d+\.\d+$`)

type Edition struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Document string `json:"document,omitempty"`
	Revised  string `json:"revised,omitempty"`
	URL      string `json:"url"`
}

type Bundle struct {
	Release     string    `json:"release"`
	Status      string    `json:"status"`
	PublishedAt string    `json:"publishedAt"`
	URL         string    `json:"url"`
	Editions    []Edition `json:"editions"`
}

func (r Release) Bundle() Bundle {
	url := releaseRepository + "/releases/tag/" + r.Version
	bundle := Bundle{r.Version, r.Status, r.Published, url, []Edition{}}
	if len(r.Editions) != 0 {
		bundle.Editions = r.Editions
		return bundle
	}
	for _, entry := range strings.Split(r.Specification, " / ") {
		name, version, _ := strings.Cut(entry, " ")
		if (name != "SysML" && name != "KerML") || !languageVersion.MatchString(version) {
			continue
		}
		edition := Edition{Name: name, Version: version, URL: url}
		if r.Status == "published" {
			edition.URL = "https://www.omg.org/spec/" + name + "/" + version + "/"
		}
		// This bundle includes the March 2026 revisions submitted to ISO.
		if r.ReleaseCommit == "9baca5908ca28b53da085de69336fde48420ea8f" && r.Status == "published" {
			edition.Revised = "2026-03"
			if name == "SysML" {
				edition.Document = "formal/26-03-02"
				edition.URL += "Language/PDF"
			} else {
				edition.Document = "formal/26-03-01"
				edition.URL += "PDF"
			}
		}
		bundle.Editions = append(bundle.Editions, edition)
	}
	return bundle
}

func ReadProfileLock(path string) (Release, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Release{}, err
	}
	var release Release
	if len(data) > 1<<20 || json.Unmarshal(data, &release) != nil || !bundleTag.MatchString(release.Version) ||
		!digestPattern.MatchString(release.JarSHA256) || !digestPattern.MatchString(release.LibraryTreeSHA256) ||
		!digestPattern.MatchString(release.KernelSHA256) || !digestPattern.MatchString(release.LibrarySHA256) ||
		!commitPattern.MatchString(release.ReleaseCommit) || len(release.Bundle().Editions) < 2 ||
		(release.Status != "published" && release.Status != "preview") ||
		!strings.HasPrefix(release.KernelURL, "https://github.com/Systems-Modeling/SysML-v2-Pilot-Implementation/releases/download/"+release.Version+"/") ||
		release.LibraryURL != "https://codeload.github.com/Systems-Modeling/SysML-v2-Release/zip/"+release.ReleaseCommit ||
		release.KernelEntry == "" {
		return Release{}, fmt.Errorf("invalid standards bundle lock: %s", path)
	}
	if _, err := time.Parse(time.RFC3339, release.Published); err != nil {
		return Release{}, fmt.Errorf("standards bundle %s has no publication date", release.Version)
	}
	seen := map[string]bool{}
	for _, edition := range release.Bundle().Editions {
		if edition.Name == "" || edition.Version == "" || seen[edition.Name] ||
			(!strings.HasPrefix(edition.URL, "https://www.omg.org/") && !strings.HasPrefix(edition.URL, releaseRepository+"/")) {
			return Release{}, fmt.Errorf("invalid specification identity in bundle %s", release.Version)
		}
		seen[edition.Name] = true
	}
	if !seen["SysML"] || !seen["KerML"] {
		return Release{}, fmt.Errorf("standards bundle %s must identify SysML and KerML together", release.Version)
	}
	return release, nil
}

// LoadProfiles reads additional locks from a server-managed directory. Project
// files can select a lock by identity but cannot supply one or name a path.
func (r *Runner) LoadProfiles(root string) (map[string]*Runner, error) {
	profiles := map[string]*Runner{}
	if root == "" {
		return profiles, nil
	}
	if !filepath.IsAbs(root) {
		return nil, fmt.Errorf("SKYVIEW_SYSML_PROFILES must be an absolute directory")
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		tag := entry.Name()
		if !entry.IsDir() || tag == r.release.Version || !bundleTag.MatchString(tag) {
			continue
		}
		home := filepath.Join(root, tag)
		release, err := ReadProfileLock(filepath.Join(home, "release.json"))
		if err != nil {
			return nil, err
		}
		if release.Version != tag {
			return nil, fmt.Errorf("standards bundle %s is in the wrong directory (%s)", release.Version, tag)
		}
		profile := *r
		profile.Home, profile.release = home, release
		// All installed profiles share the application-wide native process limit.
		profiles[tag] = &profile
	}
	return profiles, nil
}
