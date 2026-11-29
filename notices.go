package skyview

import "embed"

// LegalNotices contains the repository license and project credits for offline access.
//
//go:embed LICENSE CREDITS.md
var LegalNotices embed.FS
