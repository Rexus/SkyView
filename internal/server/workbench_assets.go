package server

import "regexp"

// Vite fingerprints generated bundles. Browser caching applies only to those
// embedded files; the workbench document always selects the current build.
var immutableWorkbenchAsset = regexp.MustCompile(`^assets/[A-Za-z0-9._-]+-[A-Za-z0-9_-]{8}\.(?:js|css)$`)
