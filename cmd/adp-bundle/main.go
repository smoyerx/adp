// Command adp-bundle builds ADP's skill bundle: one self-contained directory
// per skill, each with its own copy of the shared references/ and of ADP's
// vocabulary from the glossary, stamped with the bundle's version. Run it in the repository root:
//
//	go run ./cmd/adp-bundle --out <dir>
//
// It writes only its own skills' directories in <dir>, and never touches
// anything else there.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/smoyerx/adp"
)

func main() {
	out := flag.String("out", "", "the directory to build the skills into (required)")
	flag.Parse()
	if *out == "" || flag.NArg() > 0 {
		fmt.Fprintln(os.Stderr, "usage: adp-bundle --out <dir>")
		os.Exit(2)
	}
	names, err := build(adp.Source, adp.Version(), *out)
	if err != nil {
		fmt.Fprintln(os.Stderr, "adp-bundle:", err)
		os.Exit(1)
	}
	for _, name := range names {
		fmt.Printf("adp-bundle %s: wrote %s\n", adp.Version(), filepath.Join(*out, name))
	}
}
