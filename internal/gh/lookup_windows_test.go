//go:build windows

package gh

import (
	"os"
	"path/filepath"
	"testing"
)

// Le premier gh du PATH l'emporte, script sans extension compris (comme bash) ; sinon un .exe plus loin.
func TestLookPathCommeBash(t *testing.T) {
	script, exe := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(script, "gh"), []byte("#!/usr/bin/env bash\necho faux\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(exe, "gh.exe"), nil, 0o700); err != nil {
		t.Fatal(err)
	}
	path := os.Getenv("PATH") // pour trouver bash à la fin
	t.Setenv("PATHEXT", ".COM;.EXE;.BAT;.CMD")
	t.Setenv("PATH", script+string(os.PathListSeparator)+exe)
	if got, err := lookPath("gh"); err != nil || got != filepath.Join(script, "gh") {
		t.Fatalf("lookPath = %q, %v", got, err)
	}
	t.Setenv("PATH", exe)
	if got, err := lookPath("gh"); err != nil || got != filepath.Join(exe, "gh.exe") {
		t.Fatalf("lookPath = %q, %v", got, err)
	}
	t.Setenv("PATH", path)
	if cmd := command(filepath.Join(script, "gh"), "auth", "status"); filepath.Base(cmd.Path) == "gh" {
		t.Fatalf("script lancé sans bash : %v", cmd.Args)
	}
}
