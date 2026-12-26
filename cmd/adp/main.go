// Command adp answers ADP's questions and makes ADP's writes. See internal/cli.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"github.com/smoyerx/adp/internal/cli"
)

func main() {
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "adp: %s\n", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	src := cli.NewSource(dir)
	res := cli.Run(ctx, os.Args[1:], os.Environ(), os.Stdin, src, cli.NewWriter(src))
	stop()
	os.Stdout.WriteString(res.Stdout)
	os.Stderr.WriteString(res.Stderr)
	os.Exit(res.Code)
}
