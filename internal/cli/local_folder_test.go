package cli

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Rexus/SkyView/internal/projects"
)

func TestLocalFolderAuthorizeCommand(t *testing.T) {
	var out, errors bytes.Buffer
	workspace, directory := t.TempDir(), t.TempDir()
	args := []string{"local-folder", "authorize", "-workspace", workspace, "-name", "lab", "-directory", directory}
	result := Run(args, &out, &errors)
	if !projects.NativeFolderApprovals {
		if result == 0 || !strings.Contains(errors.String(), "disabled in this container build") {
			t.Fatalf("container approval was not refused: %s", errors.String())
		}
		return
	}
	if result != 0 || !strings.Contains(out.String(), "Refresh locations") {
		t.Fatalf("authorization command failed: %s", errors.String())
	}
	grants, err := projects.ReadLocalFolderApprovals(workspace)
	if err != nil || len(grants) != 1 || grants[0].Name != "lab" || !filepath.IsAbs(grants[0].Directory) {
		t.Fatalf("invalid saved approval: %+v, %v", grants, err)
	}
}
