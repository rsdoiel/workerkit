// Command frob: A thing that frobs.
package main

import (
	"os"

	"example.net/other/frob/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
