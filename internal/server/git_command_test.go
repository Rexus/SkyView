package server

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestStandaloneGitOperationArguments(t *testing.T) {
	tests := []struct {
		name      string
		operation gitOperation
		want      []string
	}{
		{"local branch", gitOperation{kind: gitCheckoutLocal, branch: "feature/design"},
			[]string{"checkout", "--no-overwrite-ignore", "--no-guess", "feature/design", "--"}},
		{"model root with spaces", gitOperation{kind: gitInspectTree, ref: "refs/heads/main", modelRoot: "system models"},
			[]string{"cat-file", "-t", "refs/heads/main:system models"}},
		{"repository and destination", gitOperation{kind: gitClone, branch: "design", repository: "git@example.org:models/plant.git"},
			[]string{"clone", "--no-recurse-submodules", "--no-tags", "--no-local", "--template=", "--origin=origin",
				"--branch", "design", "--", "git@example.org:models/plant.git", cloneCheckout}},
		{"unknown operation", gitOperation{}, nil},
		{"option-shaped branch", gitOperation{kind: gitCheckoutLocal, branch: "-topic"}, nil},
		{"invalid model root", gitOperation{kind: gitInspectTree, ref: "refs/heads/main", modelRoot: "../models"}, nil},
		{"unsupported transport", gitOperation{kind: gitClone, repository: "file:///models/plant.git"}, nil},
		{"invalid push target", gitOperation{kind: gitPush, remote: "origin", branch: "main", ref: "refs/tags/demo"}, nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			args, err := test.operation.arguments()
			if (err != nil) != (test.want == nil) || !slices.Equal(args, test.want) {
				t.Fatalf("arguments() = %q, %v; want %q", args, err, test.want)
			}
		})
	}
}

func TestGitGlobalConfigMissing(t *testing.T) {
	home := t.TempDir()
	configHome := t.TempDir()
	if !gitGlobalConfigMissing(home, "") || !gitGlobalConfigMissing(home, configHome) {
		t.Fatal("an absent configuration must permit local-only Git identity")
	}
	if gitGlobalConfigMissing(home, "relative-config") {
		t.Fatal("a relative configuration directory must not be treated as absent")
	}
	if err := os.Mkdir(filepath.Join(configHome, "git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configHome, "git", "config"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if gitGlobalConfigMissing(home, configHome) {
		t.Fatal("an existing XDG Git configuration must not be treated as absent")
	}
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if gitGlobalConfigMissing(home, "") {
		t.Fatal("an existing personal Git configuration must not be treated as absent")
	}
}
