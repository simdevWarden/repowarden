package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// Binaire compilé puis lancé sur une fausse installation : commande portée (--version) en Go, les autres confiées
// au point d'entrée bash avec les mêmes arguments, entrée, sorties et code de retour.
func TestBinaire(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("bash de test POSIX")
	}
	bin := filepath.Join(t.TempDir(), "repowarden")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("compilation : %v\n%s", err, out)
	}
	root := t.TempDir()
	for f, content := range map[string]string{
		"bin/repowarden":       "#!/usr/bin/env bash\nread -r ligne\necho \"bash : $* | $ligne\"\necho erreur >&2\nexit 3\n",
		"hooks/lib/i18n/fr.sh": "",
		"package.json":         `{"version": "9.8.7"}`,
	} {
		p := filepath.Join(root, f)
		if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	run := func(args ...string) (string, string, int) {
		cmd := exec.Command(bin, args...)
		cmd.Env = append(os.Environ(), "REPOWARDEN_ROOT="+root, "REPOGARDE_LANG=fr")
		cmd.Stdin = strings.NewReader("entrée\n")
		var out, errb strings.Builder
		cmd.Stdout, cmd.Stderr = &out, &errb
		err := cmd.Run()
		code := 0
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			code = exit.ExitCode()
		} else if err != nil {
			t.Fatal(err)
		}
		return out.String(), errb.String(), code
	}
	if out, _, code := run("--version"); out != "9.8.7\n" || code != 0 {
		t.Errorf("--version : %q (%d)", out, code)
	}
	out, errOut, code := run("ticket", "new", "titre avec espaces")
	if out != "bash : ticket new titre avec espaces | entrée\n" || errOut != "erreur\n" || code != 3 {
		t.Errorf("délégation : out=%q err=%q code=%d", out, errOut, code)
	}
	if _, errOut, code := run(); code != 3 || errOut != "erreur\n" {
		t.Errorf("sans argument : délégué attendu (%q, %d)", errOut, code)
	}
}
