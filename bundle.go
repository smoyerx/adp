package adp

import "embed"

// Source is what adp install writes, as source: skills/, the shared
// references/, devdocs/glossary.md and the install script, embedded so that
// adp and the bundle build (cmd/adp-bundle) read one consistent tree
// whatever directory they run from.
//
//go:embed skills references devdocs/glossary.md install.sh
var Source embed.FS
