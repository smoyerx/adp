package adp

import "embed"

// Source is the skill bundle's source tree: skills/, the shared references/
// and docs/glossary.md, embedded so the bundle build (cmd/adp-bundle) reads
// one consistent tree whatever directory it runs from. The CLI doesn't use it.
//
//go:embed skills references docs/glossary.md
var Source embed.FS
