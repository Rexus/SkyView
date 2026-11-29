package standards

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

type AppRelease struct {
	Version     string `json:"version"`
	PublishedAt string `json:"publishedAt"`
	URL         string `json:"url"`
	Newer       bool   `json:"newer"`
}

type ReleaseUpdates struct {
	CheckedAt string      `json:"checkedAt,omitempty"`
	Disabled  bool        `json:"disabled,omitempty"`
	Published *Bundle     `json:"published,omitempty"`
	Preview   *Bundle     `json:"preview,omitempty"`
	App       *AppRelease `json:"app,omitempty"`
}

var appTag = regexp.MustCompile(`^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`)

func newerVersion(latest, current string) bool {
	next, base := appTag.FindStringSubmatch(latest), appTag.FindStringSubmatch(strings.SplitN(current, "-", 2)[0])
	if next == nil || base == nil {
		return false
	}
	diff := slices.CompareFunc(next[1:], base[1:], func(a, b string) int {
		if len(a) != len(b) {
			return len(a) - len(b)
		}
		return strings.Compare(a, b)
	})
	return diff > 0 || (diff == 0 && strings.Contains(current, "-"))
}

func DiscoverUpdates(ctx context.Context, current string) ReleaseUpdates {
	var result ReleaseUpdates
	result.CheckedAt = time.Now().UTC().Format(time.RFC3339)
	group := sync.WaitGroup{}
	group.Add(2)
	go func() {
		defer group.Done()
		var releases []upstreamRelease
		if githubJSON(ctx, "SysML-v2-Release/releases?per_page=30", &releases) != nil {
			return
		}
		for _, channel := range []string{"published", "latest"} {
			release, spec, status, err := selectRelease(releases, channel)
			if err != nil {
				continue
			}
			bundle := (Release{Version: release.Tag, Specification: spec, Status: status, Published: release.Published}).Bundle()
			if channel == "published" {
				result.Published = &bundle
			} else if status == "preview" {
				result.Preview = &bundle
			}
		}
	}()
	go func() {
		defer group.Done()
		var release upstreamRelease
		if githubReleaseJSON(ctx, "Rexus/SkyView/releases/latest", &release) != nil ||
			release.Draft || release.Prerelease || !appTag.MatchString(release.Tag) {
			return
		}
		result.App = &AppRelease{release.Tag, release.Published,
			"https://github.com/Rexus/SkyView/releases/tag/" + release.Tag, newerVersion(release.Tag, current)}
	}()
	group.Wait()
	return result
}
