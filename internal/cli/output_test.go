package cli

import (
	"os"
	"path/filepath"
	"testing"
)

func TestOperatorOutputRejectsSymbolicLink(t *testing.T) {
	original := filepath.Join(t.TempDir(), "original.svg")
	if err := os.WriteFile(original, []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(t.TempDir(), "drawing.svg")
	if err := os.Symlink(original, output); err != nil {
		t.Skipf("symbolic links unavailable: %v", err)
	}
	if err := writeOperatorOutput(output, []byte("render"), 0o644, false); err == nil {
		t.Fatal("output accepted a symbolic link")
	}
	data, err := os.ReadFile(original)
	if err != nil || string(data) != "existing" {
		t.Fatalf("original output changed: %q, %v", data, err)
	}
}
