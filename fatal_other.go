//go:build !windows

package main

import (
	"fmt"
	"os"
)

func showFatalError(title, message string) {
	fmt.Fprintf(os.Stderr, "%s: %s\n", title, message)
}
