package server

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Rexus/SkyView/internal/projects"
)

func TestLocalGitStatusReportsIgnoredModelFiles(t *testing.T) {
	git, err := findGitExecutable()
	if err != nil {
		t.Skip("git is not installed")
	}
	root := t.TempDir()
	const model = "architecture/model"
	const prefix = model + "/"
	run := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), git, args...)
		cmd.Dir = root
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, output)
		}
	}
	write := func(name, contents string) {
		t.Helper()
		file := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(contents), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-b", "design")
	write(".gitignore", `/architecture/model/**/.*.views.json
/architecture/model/Legacy.views.json
/architecture/model/.skyview/layouts/
/architecture/model/.skyview/history/
/other/*.views.json
*.log
!/architecture/model/.Keep.views.json
`)
	write(".git/info/exclude", "/architecture/model/Info.views.json\n")
	tracked := []string{"add", "--", ".gitignore"}
	for _, name := range []string{"Main", "nested/Flow", "Legacy", "Tracked", "Keep", "Global", "Link", "Info"} {
		file := prefix + name + ".sysml"
		write(file, "package Model;")
		tracked = append(tracked, file)
	}
	write("other/Outside.sysml", "package Other;")
	tracked = append(tracked, "other/Outside.sysml")
	run(tracked...)
	for _, name := range []string{
		prefix + ".Main.views.json", prefix + "nested/.Flow.views.json", prefix + "Legacy.views.json",
		prefix + ".Tracked.views.json", prefix + ".Keep.views.json", prefix + "Global.views.json",
		prefix + "Info.views.json", prefix + ".NoSource.views.json",
		prefix + ".skyview/layouts/Main.layout.json", prefix + ".skyview/layouts/nested/Flow.layout.json",
		prefix + ".skyview/layouts/Tracked.layout.json", prefix + ".skyview/layouts/NoSource.layout.json",
		prefix + ".skyview/history/.Main.views.json", prefix + "Main.log", "other/.Outside.views.json",
	} {
		write(name, "{}")
	}
	if err := os.Symlink(filepath.Join(root, "other", ".Outside.views.json"), filepath.Join(root, filepath.FromSlash(prefix+".Link.views.json"))); err != nil {
		t.Logf("symlink control unavailable: %v", err)
	}
	run("add", "-f", "--", prefix+".Tracked.views.json", prefix+".skyview/layouts/Tracked.layout.json")
	customExcludes := filepath.Join(t.TempDir(), "excludes")
	if err := os.WriteFile(customExcludes, []byte("/architecture/model/Global.views.json\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run("config", "core.excludesFile", customExcludes)

	approved, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer approved.Close()
	checkout, err := findGitCheckout(projects.Directory{
		Path: filepath.Join(root, filepath.FromSlash(model)), Root: approved, Child: model,
	}, "")
	if err != nil || checkout == nil || checkout.modelRoot != model {
		t.Fatalf("bad checkout: %#v, %v", checkout, err)
	}
	index := filepath.Join(root, ".git", "index")
	before, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	status, err := checkout.readStatus(t.Context(), git, false)
	if err != nil {
		t.Fatal(err)
	}
	want := []ignoredModelFile{
		{Kind: "saved-views", Path: ".Main.views.json", Count: 4},
		{Kind: "layouts", Path: ".skyview/layouts/Main.layout.json", Count: 2},
	}
	if status.Branch != "design" || status.Untracked != 2 || !slices.Equal(status.IgnoredModelFiles, want) {
		t.Fatalf("unexpected Git status %+v, want the ignored files %+v and two untracked", status, want)
	}
	if after, err := os.ReadFile(index); err != nil || !bytes.Equal(before, after) {
		t.Fatalf("Git status changed the checkout index: %v", err)
	}
}
