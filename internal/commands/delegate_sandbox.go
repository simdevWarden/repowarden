package commands

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Bac à sable système de l'agent délégué (#635) : l'agent tourne avec les droits de l'utilisateur et le texte d'un
// ticket peut tenter de le détourner (injection de consignes). Isolé, il ne lit aucun identifiant du poste et n'écrit
// que dans son espace de délégation, ses dossiers temporaires et les caches des outils ; les hooks et la config Git du
// dépôt restent hors d'atteinte (un hook modifié s'exécuterait plus tard avec les droits de l'utilisateur).
// macOS : sandbox-exec ; Linux : bwrap. Réseau non filtré (le modèle est distant) : voir docs/agents.md.
//
// Réglage delegateSandbox (.repowarden.conf ou git config) : auto (défaut : isolé si l'outil existe, sinon
// avertissement), required (refus sans isolation), off (aucune isolation).

// sandboxPaths : chemins absolus (liens résolus) qui décident des droits de l'agent.
type sandboxPaths struct {
	home     string   // dossier personnel
	writable []string // seuls dossiers où l'agent écrit
	secrets  []string // identifiants, illisibles pour l'agent
	readOnly []string // sous un dossier inscriptible mais à protéger (hooks, config Git)
}

// sandboxSecrets : identifiants du poste, relatifs au dossier personnel.
var sandboxSecrets = []string{
	".ssh", ".gnupg", ".aws", ".azure", ".kube", ".docker", ".netrc", ".git-credentials", ".password-store",
	".config/gh", ".config/gcloud", ".config/git/credentials", ".config/hub", ".npmrc", ".pypirc",
	"Library/Keychains",
}

// sandboxCaches : caches et données des outils, relatifs au dossier personnel (opencode, Go, npm, pip).
var sandboxCaches = []string{
	".local/share/opencode", ".local/state/opencode", ".config/opencode", ".cache", "Library/Caches",
	"go", ".npm",
}

// realPath : chemin absolu, liens résolus quand il existe (macOS : /var -> /private/var, que le noyau compare).
func realPath(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

// delegationSandboxPaths : droits de l'agent pour une délégation. common : dossier Git commun du dépôt.
func delegationSandboxPaths(home, common string, d delegation) sandboxPaths {
	home = realPath(home)
	common = realPath(common)
	p := sandboxPaths{home: home}
	add := func(list *[]string, path string) {
		path = realPath(path)
		for _, x := range *list {
			if x == path {
				return
			}
		}
		*list = append(*list, path)
	}
	// Espace de délégation (worktree, plan, compte rendu), et ce que Git écrit pour ce worktree
	add(&p.writable, d.dir)
	add(&p.writable, filepath.Join(common, "worktrees"))
	add(&p.writable, filepath.Join(common, "objects"))
	for _, t := range []string{os.TempDir(), "/tmp", "/private/tmp", "/dev"} {
		if runtime.GOOS != "windows" {
			add(&p.writable, t)
		}
	}
	for _, c := range sandboxCaches {
		add(&p.writable, filepath.Join(home, c))
	}
	for _, s := range sandboxSecrets {
		add(&p.secrets, filepath.Join(home, s))
	}
	add(&p.readOnly, filepath.Join(common, "hooks"))
	add(&p.readOnly, filepath.Join(common, "config"))
	return p
}

// sbString : chaîne du langage des profils sandbox-exec (guillemets et barres obliques échappés).
func sbString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// darwinProfile : profil sandbox-exec. Le dernier filtre qui correspond l'emporte : tout permis, puis écriture
// refusée hors des dossiers inscriptibles, puis identifiants et hooks refusés.
func darwinProfile(p sandboxPaths) string {
	var b strings.Builder
	b.WriteString("(version 1)\n(allow default)\n")
	b.WriteString("(deny file-write* (require-not (require-any")
	for _, w := range p.writable {
		fmt.Fprintf(&b, " (subpath %s)", sbString(w))
	}
	b.WriteString(")))\n")
	b.WriteString("(deny file-read* file-write*")
	for _, s := range p.secrets {
		fmt.Fprintf(&b, " (subpath %s)", sbString(s))
	}
	b.WriteString(")\n(deny file-write*")
	for _, r := range p.readOnly {
		fmt.Fprintf(&b, " (subpath %s)", sbString(r))
	}
	b.WriteString(")\n")
	return b.String()
}

// bwrapArgs : arguments de bwrap. Racine en lecture seule, dossiers inscriptibles (existants) remontés en écriture,
// hooks et config Git de nouveau en lecture seule, identifiants masqués (tmpfs pour un dossier, /dev/null pour un
// fichier). exists : fonction de test, remplacée dans les tests.
func bwrapArgs(p sandboxPaths, exists func(string) (dir bool, ok bool)) []string {
	args := []string{"--die-with-parent", "--ro-bind", "/", "/", "--dev", "/dev", "--proc", "/proc"}
	writable := append([]string{}, p.writable...)
	sort.Strings(writable) // un parent avant ses enfants
	for _, w := range writable {
		if w == "/dev" {
			continue
		}
		if _, ok := exists(w); ok {
			args = append(args, "--bind", w, w)
		}
	}
	for _, r := range p.readOnly {
		if _, ok := exists(r); ok {
			args = append(args, "--ro-bind", r, r)
		}
	}
	for _, s := range p.secrets {
		if dir, ok := exists(s); ok {
			if dir {
				args = append(args, "--tmpfs", s)
			} else {
				args = append(args, "--ro-bind", "/dev/null", s)
			}
		}
	}
	return append(args, "--")
}

func pathExists(p string) (bool, bool) {
	st, err := os.Stat(p)
	if err != nil {
		return false, false
	}
	return st.IsDir(), true
}

// sandboxTool : outil d'isolation disponible sur ce système ("" si aucun). Sous Linux, bwrap doit aussi pouvoir
// créer son espace (espaces de noms utilisateur autorisés) : essai à blanc.
func sandboxTool(goos string, look func(string) (string, error), probe func(name string, args ...string) error) string {
	switch goos {
	case "darwin":
		if _, err := look("sandbox-exec"); err == nil {
			return "sandbox-exec"
		}
	case "linux":
		if _, err := look("bwrap"); err == nil && probe("bwrap", "--ro-bind", "/", "/", "--dev", "/dev", "true") == nil {
			return "bwrap"
		}
	}
	return ""
}

// sandboxCommand : commande de l'agent, isolée selon delegateSandbox. tool : outil utilisé ("" sans isolation).
// Erreur : réglage inconnu, ou required sans outil disponible.
func sandboxCommand(mode, tool string, p sandboxPaths, bin string, args []string) (name string, argv []string, err error) {
	switch mode {
	case "off":
		return bin, args, nil
	case "", "auto", "required":
	default:
		return "", nil, fmt.Errorf("mode")
	}
	switch tool {
	case "sandbox-exec":
		return "sandbox-exec", append([]string{"-p", darwinProfile(p), bin}, args...), nil
	case "bwrap":
		return "bwrap", append(append(bwrapArgs(p, pathExists), bin), args...), nil
	}
	if mode == "required" {
		return "", nil, fmt.Errorf("unavailable")
	}
	return bin, args, nil
}

// delegateSandboxMode : réglage normalisé (minuscules, auto par défaut).
func delegateSandboxMode(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if v == "" {
		return "auto"
	}
	return v
}

// probeCommand : lance une commande sans sortie, pour l'essai à blanc de bwrap.
func probeCommand(name string, args ...string) error {
	return exec.Command(name, args...).Run()
}
