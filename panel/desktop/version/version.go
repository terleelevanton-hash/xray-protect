// Package version holds the desktop application version.
// Injected at build time via -ldflags "-X .../desktop/version.Version=vX.Y.Z".
package version

// Version is the desktop app version.
var Version = "0.1.0"

// String returns the version string.
func String() string { return Version }
