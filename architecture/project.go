// Package architecture supplies the release snapshot of SkyView's own project.
package architecture

import (
	"embed"
	"io/fs"
)

const (
	ExampleID         = "skyview-architecture"
	CheckoutProjectID = "local-" + ExampleID
)

// Embed only tracked project inputs. Workspace history, drafts and caches are
// outside the release snapshot.
//
//go:embed .skyview.project.json README.md models/*.sysml models/.*.views.json
var content embed.FS

func Snapshot() fs.FS { return content }
