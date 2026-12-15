//go:build windows

package gh

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// lookPath cherche gh comme bash (Git Bash) le ferait : le premier du PATH, qu'il soit un exécutable (.exe, .cmd…)
// ou un script sans extension. Pourquoi : les scripts que la version Go remplace trouvaient ainsi gh ; exec.LookPath
// de Windows ignorerait un gh sans extension placé avant (enveloppe, faux gh des tests) et lancerait un autre gh.
func lookPath(name string) (string, error) {
	exts := strings.Split(strings.ToLower(os.Getenv("PATHEXT")), ";")
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if dir == "" {
			continue
		}
		base := filepath.Join(dir, name)
		if st, err := os.Stat(base); err == nil && st.Mode().IsRegular() {
			return base, nil
		}
		for _, ext := range exts {
			if ext == "" {
				continue
			}
			if st, err := os.Stat(base + ext); err == nil && st.Mode().IsRegular() {
				return base + ext, nil
			}
		}
	}
	return "", errors.New(name + " introuvable dans PATH")
}

// command : un gh sans extension est un script, lancé par bash comme le faisait la version bash. MSYS=noglob : lancé
// par un programme natif, le runtime MSYS de Git pour Windows développe lui-même les motifs de fichiers des arguments,
// et plante (0xC0000005) sur un argument comme « .[].number » (filtre --jq de gh) ; les arguments doivent arriver
// tels quels.
func command(path string, args ...string) *exec.Cmd {
	if filepath.Ext(path) == "" {
		if bash, err := exec.LookPath("bash"); err == nil {
			cmd := exec.Command(bash, append([]string{path}, args...)...)
			cmd.Env = noGlobEnv(os.Environ())
			return cmd
		}
	}
	return exec.Command(path, args...)
}

// noGlobEnv ajoute noglob aux options MSYS de l'environnement (sans retirer celles déjà posées).
func noGlobEnv(env []string) []string {
	out := make([]string, 0, len(env)+1)
	found := false
	for _, kv := range env {
		if name, val, ok := strings.Cut(kv, "="); ok && strings.EqualFold(name, "MSYS") {
			found = true
			if !strings.Contains(" "+val+" ", " noglob ") {
				kv = name + "=" + strings.TrimSpace(val+" noglob")
			}
		}
		out = append(out, kv)
	}
	if !found {
		out = append(out, "MSYS=noglob")
	}
	return out
}
