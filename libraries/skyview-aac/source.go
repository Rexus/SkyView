// Package skyviewaac identifies the optional SkyViewAaC native SysML library.
package skyviewaac

import _ "embed"

const (
	ID       = "skyview-aac"
	Version  = "1.0.0"
	Filename = "SkyViewAaC.sysml"
	SHA256   = "0a8edc8e737a1c6e73b163fcc29ad55200f604ee8928885805abb07d27e0bffc"
)

//go:embed models/SkyViewAaC.sysml
var source string

// Source returns a copy of the exact published library source bytes.
func Source() []byte { return []byte(source) }
