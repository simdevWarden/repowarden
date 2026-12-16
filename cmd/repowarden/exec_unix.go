//go:build !windows

package main

import (
	"fmt"
	"os"
	"syscall"
)

// execReplace remplace le processus par bash : signaux, terminal et code de retour sont ceux du script.
func execReplace(path string, argv []string) int {
	err := syscall.Exec(path, argv, os.Environ())
	fmt.Fprintln(os.Stderr, "✖", err)
	return 1
}
