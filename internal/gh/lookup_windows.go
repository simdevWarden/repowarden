//go:build windows

package gh

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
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

// command : un gh sans extension est un script, lancé par bash comme le faisait la version bash. Ligne de commande
// construite ici : lancé par un programme natif, le runtime MSYS de Git pour Windows développe les motifs de fichiers
// des arguments non entourés de guillemets, et plante (0xC0000005) sur « .[].number » (filtre --jq de gh). Tout
// argument qui contient un caractère de motif est donc entouré de guillemets, ce qui le protège ; l'échappement reste
// celui de Windows, que MSYS lit déjà correctement.
func command(path string, args ...string) *exec.Cmd {
	if filepath.Ext(path) == "" {
		if bash, err := exec.LookPath("bash"); err == nil {
			argv := append([]string{bash, path}, args...)
			cmd := exec.Command(bash, argv[1:]...)
			cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: commandLine(argv)}
			return cmd
		}
	}
	return exec.Command(path, args...)
}

// commandLine : ligne de commande Windows de argv, chaque argument échappé comme syscall.EscapeArg, et toujours
// entouré de guillemets s'il contient un caractère de motif (sinon seulement s'il le faut).
func commandLine(argv []string) string {
	parts := make([]string, len(argv))
	for i, a := range argv {
		if strings.ContainsAny(a, "*?[]{}") && !strings.ContainsAny(a, " \t\"") {
			parts[i] = `"` + escapeQuoted(a) + `"`
		} else {
			parts[i] = syscall.EscapeArg(a)
		}
	}
	return strings.Join(parts, " ")
}

// escapeQuoted : contenu d'un argument entre guillemets (règles de Windows : barres obliques inverses doublées devant
// un guillemet et en fin d'argument, guillemets échappés).
func escapeQuoted(s string) string {
	var b strings.Builder
	slashes := 0
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '\\':
			slashes++
			b.WriteByte(c)
		case '"':
			b.WriteString(strings.Repeat(`\`, slashes+1))
			b.WriteByte(c)
			slashes = 0
		default:
			slashes = 0
			b.WriteByte(c)
		}
	}
	b.WriteString(strings.Repeat(`\`, slashes))
	return b.String()
}
