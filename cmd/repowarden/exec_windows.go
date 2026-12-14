//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
)

// execReplace : Windows n'a pas exec ; bash tourne en processus enfant, entrées et sorties partagées, son code de
// retour est rendu tel quel.
func execReplace(path string, argv []string) int {
	cmd := exec.Command(path, argv[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode()
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "✖", err)
		return 1
	}
	return 0
}
