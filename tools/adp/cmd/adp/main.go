// Command adp answers ADP's read-only questions. See internal/cli.
package main

import (
	"context"
	"fmt"
	"os"
	"os/signal"

	"adp/internal/cli"
)

func main() {
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "adp: %s\n", err)
		os.Exit(1)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	res := cli.Run(ctx, os.Args[1:], os.Environ(), cli.NewSource(dir))
	stop()
	os.Stdout.WriteString(res.Stdout)
	os.Stderr.WriteString(res.Stderr)
	os.Exit(res.Code)
}
