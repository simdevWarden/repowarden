//go:build !windows

package gh

import "os/exec"

func lookPath(name string) (string, error) { return exec.LookPath(name) }

func command(path string, args ...string) *exec.Cmd { return exec.Command(path, args...) }
