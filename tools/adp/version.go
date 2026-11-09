// Package adp is the root of the ADP bundle. It holds the one version value
// shared by the CLI and the skill bundle.
package adp

import (
	_ "embed"
	"strings"
)

//go:embed VERSION
var version string

// Version is the CLI's and the bundle's version, from the VERSION file.
func Version() string { return strings.TrimSpace(version) }
