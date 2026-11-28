// Command im-alter selects an enabled input source by its identifier.
package main

import (
	"fmt"
	"io"
	"os"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr, selectSource))
}

func run(args []string, stderr io.Writer, selectSource func(string) error) int {
	if len(args) != 1 {
		_, _ = fmt.Fprintln(stderr, "usage: im-alter {ALIAS|INPUT_SOURCE_ID}")
		return 2
	}
	if err := selectSource(args[0]); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
