// Package pkgroot trouve le dossier de l'installation de repowarden (paquet npm ou clone) : scripts bash, hooks et
// catalogues y sont, le binaire Go en a besoin tant que toutes les commandes ne sont pas portées.
package pkgroot

import (
	"errors"
	"os"
	"path/filepath"
)

// Find : REPOWARDEN_ROOT (posé par le lanceur npm), sinon le premier dossier parent de l'exécutable (liens résolus)
// qui contient bin/repowarden et les catalogues de messages.
func Find(getenv func(string) string, executable func() (string, error)) (string, error) {
	if r := getenv("REPOWARDEN_ROOT"); r != "" {
		if isRoot(r) {
			return r, nil
		}
		return "", errors.New("REPOWARDEN_ROOT ne désigne pas une installation de repowarden : " + r)
	}
	exe, err := executable()
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	for dir := filepath.Dir(exe); ; dir = filepath.Dir(dir) {
		if isRoot(dir) {
			return dir, nil
		}
		if parent := filepath.Dir(dir); parent == dir {
			return "", errors.New("installation de repowarden introuvable autour de " + exe + " (REPOWARDEN_ROOT)")
		}
	}
}

func isRoot(dir string) bool {
	for _, f := range []string{"bin/repowarden", "hooks/lib/i18n/fr.sh"} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			return false
		}
	}
	return true
}
