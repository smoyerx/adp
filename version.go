// Package adp is the root of the ADP bundle. It holds the one version value
// shared by the CLI and the skill bundle.
package adp

import (
	"runtime/debug"
	"sync"
)

// version is set by a release build, with -ldflags "-X github.com/smoyerx/adp.version=<v>",
// to its tag's version (#3's design, Versions). Any other build leaves it
// empty.
var version string

var derived = sync.OnceValue(func() string { return derive(debug.ReadBuildInfo()) })

// Version is the CLI's and the bundle's version: a release build's, or else
// one derived from git (#3's spec §2.1).
func Version() string {
	if version != "" {
		return version
	}
	return derived()
}

// derive gives the version of a build that isn't from a release tag, from
// the commit Go recorded: 0.0.0-dev+<the commit's first 12 hex digits>,
// with .dirty when the tree had uncommitted changes, or 0.0.0-dev with no
// git information, as in go test or go run. It sorts below every release,
// and no release tag can produce it.
func derive(bi *debug.BuildInfo, ok bool) string {
	const base = "0.0.0-dev"
	if !ok || bi == nil {
		return base
	}
	var rev string
	var dirty bool
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if len(rev) < 12 {
		return base
	}
	v := base + "+" + rev[:12]
	if dirty {
		v += ".dirty"
	}
	return v
}
