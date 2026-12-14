// Commande repowarden : point d'entrée Go (ticket #627).
//
// Pourquoi : repowarden passe de bash à Go par étapes. Ce binaire exécute les commandes déjà portées et confie les
// autres au point d'entrée bash (bin/repowarden) de la même installation, avec les mêmes arguments, entrées, sorties
// et code de retour : aucune étape de la migration ne change l'usage.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/simdevWarden/repowarden/internal/app"
	"github.com/simdevWarden/repowarden/internal/commands"
	"github.com/simdevWarden/repowarden/internal/compat"
	"github.com/simdevWarden/repowarden/internal/pkgroot"
	"github.com/simdevWarden/repowarden/internal/version"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	oldNames := compat.Env(os.Environ(), os.LookupEnv, os.Setenv)
	root, err := pkgroot.Find(os.Getenv, os.Executable)
	if err != nil {
		fmt.Fprintln(os.Stderr, "✖", err)
		return 1
	}
	if len(args) == 1 {
		switch args[0] {
		case "-v", "--version", "version":
			fmt.Println(version.Of(root))
			return 0
		}
	}
	if f := commands.Lookup(args); f != nil {
		dir, _ := os.Getwd()
		st, _ := os.Stderr.Stat()
		a, err := app.New(app.Options{
			Root: root, Dir: dir, Getenv: os.Getenv, Out: os.Stdout, Err: os.Stderr,
			StderrIsTTY: st != nil && st.Mode()&os.ModeCharDevice != 0, OldEnvNames: oldNames,
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, "✖", err)
			return 1
		}
		return f(a)
	}
	return delegate(root, args)
}

// delegate confie la commande au point d'entrée bash de l'installation (commande pas encore portée).
func delegate(root string, args []string) int {
	bash, err := exec.LookPath("bash")
	if err != nil {
		fmt.Fprintln(os.Stderr, "✖ bash introuvable : requis pour cette commande, pas encore portée en Go (ticket #627)")
		return 1
	}
	return execReplace(bash, append([]string{bash, filepath.Join(root, "bin", "repowarden")}, args...))
}
