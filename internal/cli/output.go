package cli

import (
	"os"
	"path/filepath"

	"github.com/Rexus/SkyView/internal/projects"
)

// The CLI operator selects the output directory. Once opened, publish the
// file inside that directory without following a symlink at the output name.
func writeOperatorOutput(name string, data []byte, mode os.FileMode, createParent bool) error {
	parent := filepath.Dir(name)
	if createParent {
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return err
		}
	}
	directory := projects.Directory{Path: parent}
	leaf := filepath.Base(name)
	if info, err := directory.Stat(leaf); err == nil {
		mode &= info.Mode().Perm()
	} else if !os.IsNotExist(err) {
		return err
	}
	return directory.WriteFile(leaf, data, mode, 0o755)
}
