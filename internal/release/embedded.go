package release

import (
	"bytes"
	_ "embed"
)

//go:embed bootstrap.sh
var bootstrapScript []byte

// BootstrapScript returns the version-pinning bootstrap written by `vaw init`.
func BootstrapScript() []byte { return bytes.Clone(bootstrapScript) }

// UnconfiguredLock returns a starter lock that fails closed until an explicit
// version is pinned. It contains no synthetic release URL or checksum.
func UnconfiguredLock() []byte {
	return []byte("# Generated projects stay unconfigured until a real vaw release is pinned.\n" +
		"# Run `vaw upgrade --version vX.Y.Z` after an official release is available.\n" +
		"schema_version=1\nrepository=\nversion=\n")
}
