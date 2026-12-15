// Command wk keeps a workspace of projects. The work is in internal/cli.
package main

import (
	"os"

	"github.com/rsdoiel/workerkit/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}
