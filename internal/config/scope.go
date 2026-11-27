package config

import (
	"crypto/sha256"
	"encoding/hex"
	"path/filepath"
)

// scopeBytes is how many bytes of the home path's hash end up in a scoped name.
const scopeBytes = 4

// Scope makes the name of a machine-wide Docker object (the proxy, the shared resource servers, their networks and
// volumes, checkout forwarders) belong to one localspace home. Docker names and labels are shared by every home on
// the machine, so without it two homes (a developer's own and an integration test's) would stop and remove each
// other's objects. The default home keeps the bare name, which leaves the objects of existing installations
// where they are; any other home gets a suffix derived from its path.
func Scope(home, name string) string {
	if def, err := defaultHome(); err == nil && canonical(def) == canonical(home) {
		return name
	}

	sum := sha256.Sum256([]byte(canonical(home)))

	return name + "-" + hex.EncodeToString(sum[:scopeBytes])
}

// canonical is path as one stable spelling: absolute, with symlinks (such as macOS's /var → /private/var) resolved
// where the path exists.
func canonical(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}

	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}

	return filepath.Clean(path)
}
