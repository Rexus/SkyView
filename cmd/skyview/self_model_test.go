package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOpenArchitectureCheckout(t *testing.T) {
	checkout := t.TempDir()
	architecture := filepath.Join(checkout, "architecture")
	if err := os.MkdirAll(filepath.Join(architecture, "models"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string]string{
		".git":   "gitdir: worktree",
		"go.mod": "module github.com/Rexus/SkyView\n",
	} {
		if err := os.WriteFile(filepath.Join(checkout, name), []byte(data), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{checkout, filepath.Join(architecture, "missing"), filepath.Join(t.TempDir(), "architecture")} {
		if root, err := openArchitectureCheckout(path); err == nil {
			root.Close()
			t.Fatalf("allowed an invalid architecture path: %s", path)
		}
	}
	t.Chdir(filepath.Join(architecture, "models"))
	for _, path := range []string{"", architecture} {
		root, err := openArchitectureCheckout(path)
		if err != nil {
			t.Fatal(err)
		}
		info, err := root.Stat(".")
		actual, pathErr := os.Stat(architecture)
		root.Close()
		if err != nil || pathErr != nil || !os.SameFile(info, actual) {
			t.Fatal("self-model did not open the checkout's architecture directory")
		}
	}
	if err := separateArchitectureWorkspace(filepath.Join(architecture, "new-workspace"), architecture); err == nil {
		t.Fatal("allowed workspace files to be seeded inside the architecture project")
	}
	if err := separateArchitectureWorkspace(filepath.Join(checkout, "new-workspace"), architecture); err != nil {
		t.Fatal(err)
	}
}
