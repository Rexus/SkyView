package standards

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os/exec"
)

func releaseIdentity(r Release) string {
	b, _ := json.Marshal(r)
	if runtime := pilotRuntimeHash(r); runtime != r.JarSHA256 {
		b = append(append(b, 0), runtime...)
	}
	return hashBytes(b)
}
func hashBytes(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

type Identity struct {
	Release       Release `json:"release"`
	Bundle        Bundle  `json:"bundle"`
	LockSHA256    string  `json:"lockSHA256"`
	AdapterSHA256 string  `json:"adapterSHA256"`
	RuntimeSHA256 string  `json:"runtimeSHA256"`
	State         string  `json:"state"`
	Error         string  `json:"error,omitempty"`
	Scope         string  `json:"scope"`
}

func BuildIdentity() Identity {
	return identity(Pinned())
}
func identity(release Release) Identity {
	return Identity{Release: release, Bundle: release.Bundle(), LockSHA256: releaseIdentity(release), AdapterSHA256: hashBytes(bridge), RuntimeSHA256: pilotRuntimeHash(release), State: "not-verified", Scope: "Official static validation plus SkyView supplementary rules."}
}
func (r *Runner) Release() Release   { return r.release }
func (r *Runner) LockSHA256() string { return releaseIdentity(r.release) }

func (r *Runner) Identity() Identity {
	info := identity(r.release)
	if err := verifyRelease(r.Home, r.release); err != nil {
		info.State = "unavailable"
		info.Error = err.Error()
		return info
	}
	info.State = "verified"
	if _, err := exec.LookPath(r.Java); err != nil {
		info.State = "unavailable"
		info.Error = "Java is unavailable. Install JDK 21 or later on the SkyView host and set JAVA_HOME or SKYVIEW_SYSML_JAVA, then restart SkyView."
	}
	return info
}
