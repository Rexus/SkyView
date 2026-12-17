package server

import (
	"context"
	"os"
	"os/exec"
	"path"
	"strings"
	"time"

	"github.com/Rexus/SkyView/internal/projects"
	"github.com/Rexus/SkyView/internal/views"
)

const gitIgnoreReadTimeout = 2 * time.Second

type ignoredModelFile struct {
	Kind  string `json:"kind"`
	Path  string `json:"path"`
	Count int    `json:"count"`
}

func readIgnoredModelFiles(ctx context.Context, git string, checkout *gitCheckout, env []string) []ignoredModelFile {
	// An advisory must leave time for the rest of the regular repository read.
	if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) <= 2*gitIgnoreReadTimeout {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, gitIgnoreReadTimeout)
	defer cancel()
	root, err := checkout.tree.OpenDirectory(checkout.modelRoot)
	if err != nil {
		return nil
	}
	defer root.Close()
	// Git uses the copied index and safe settings from the status read. The
	// fixed globs are relative to the selected model root, including its subfolders.
	cmd := exec.CommandContext(ctx, git, "--no-optional-locks", "-c", "core.fsmonitor=false",
		"-c", "core.hooksPath="+os.DevNull, "-c", "core.attributesFile="+os.DevNull, "-c", "core.excludesFile="+os.DevNull,
		"ls-files", "--others", "--ignored", "--exclude-standard", "-z", "--",
		":(glob)**/*.views.json", ":(glob).skyview/layouts/**/*.layout.json")
	data, err := boundedGitRead(cmd, root.Name(), env)
	if err != nil {
		return nil
	}
	return summarizeIgnoredModelFiles(ctx, projects.Directory{Root: root, Child: "."}, string(data))
}

func summarizeIgnoredModelFiles(ctx context.Context, project projects.Directory, data string) []ignoredModelFile {
	savedViews := ignoredModelFile{Kind: "saved-views"}
	layouts := ignoredModelFile{Kind: "layouts"}
	for name := range strings.SplitSeq(data, "\x00") {
		if ctx.Err() != nil {
			return nil
		}
		kind, source := ignoredModelFileSource(name)
		if !projects.ModelPath(source) || !regularIgnoredModelFile(project, name) || !regularIgnoredModelFile(project, source) {
			continue
		}
		row := &savedViews
		if kind == layouts.Kind {
			row = &layouts
		}
		if row.Count == 0 || name < row.Path {
			row.Path = name
		}
		row.Count++
	}
	var result []ignoredModelFile
	for _, row := range []ignoredModelFile{savedViews, layouts} {
		if row.Count != 0 {
			result = append(result, row)
		}
	}
	return result
}

func ignoredModelFileSource(name string) (kind, source string) {
	if !projects.Relative(name) || !projects.Included(name) {
		return "", ""
	}
	if layout, ok := strings.CutPrefix(name, ".skyview/layouts/"); ok {
		if stem, ok := strings.CutSuffix(layout, ".layout.json"); ok {
			return "layouts", stem + ".sysml"
		}
		return "", ""
	}
	if stem, ok := strings.CutSuffix(path.Base(name), ".views.json"); ok {
		source = path.Join(path.Dir(name), strings.TrimPrefix(stem, ".")+".sysml")
		preferred, legacy := views.SidecarNames(source)
		if name == preferred || name == legacy {
			return "saved-views", source
		}
	}
	return "", ""
}

func regularIgnoredModelFile(project projects.Directory, name string) bool {
	info, err := project.Stat(name)
	return err == nil && info.Mode().IsRegular()
}
