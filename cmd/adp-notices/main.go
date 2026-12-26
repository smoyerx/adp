// Command adp-notices writes THIRD_PARTY_NOTICES, the license notices of the
// code compiled into the adp binary other than ADP's own, which each release
// archive holds. Run it in the repository root after changing a dependency:
//
//	go run ./cmd/adp-notices
//
// Its test fails when the committed file isn't what it writes.
package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// noticesFile is the file written, in the repository root.
const noticesFile = "THIRD_PARTY_NOTICES"

func main() {
	if len(os.Args) > 1 {
		fmt.Fprintln(os.Stderr, "usage: adp-notices")
		os.Exit(2)
	}
	data, err := generate(".")
	if err == nil {
		err = os.WriteFile(filepath.Join(".", noticesFile), data, 0o644)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "adp-notices:", err)
		os.Exit(1)
	}
	fmt.Println("adp-notices: wrote", noticesFile)
}
