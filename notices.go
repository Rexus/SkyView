package skyview

import "embed"

// LegalNotices contains the repository notices and workbench help for offline access.
//
//go:embed LICENSE CREDITS.md docs/help/README.md
var LegalNotices embed.FS
