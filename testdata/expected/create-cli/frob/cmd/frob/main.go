// Command frob: A thing that frobs.
package main

import (
	"os"

	"github.com/me/frob/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
