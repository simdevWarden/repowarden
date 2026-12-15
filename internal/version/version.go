// Package version donne la version d'une installation de repowarden, comme repowarden_version_r (hooks/lib/ui.sh) :
// paquet npm (package.json, écrit à la publication) ; clone (dépôt git) : dernier tag vX.Y.Z atteint.
package version

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Of renvoie la version de l'installation située en root.
func Of(root string) string {
	v := packageVersion(root)
	if _, err := os.Stat(filepath.Join(root, ".git")); err != nil {
		return v
	}
	if tag := nearestTag(root); tag != "" {
		return strings.TrimPrefix(tag, "v")
	}
	return v
}

func packageVersion(root string) string {
	data, err := os.ReadFile(filepath.Join(root, "package.json"))
	if err != nil {
		return ""
	}
	var p struct {
		Version string `json:"version"`
	}
	if json.Unmarshal(data, &p) != nil {
		return ""
	}
	return p.Version
}

// nearestTag : tag le plus proche de HEAD (git describe), remplacé par un tag de release dont le commit mergé est au
// moins aussi proche (la release est taguée sur le merge de la livraison dans main, invisible depuis develop pour
// describe) ; à égalité, la version stable l'emporte sur la préversion.
func nearestTag(root string) string {
	best, _ := git(root, "describe", "--tags", "--abbrev=0", "--match", "v[0-9]*")
	dist := -1
	if best != "" {
		dist = count(root, best+"..HEAD")
	}
	out, _ := git(root, "tag", "--no-merged", "HEAD", "--list", "v[0-9]*")
	for _, t := range strings.Fields(out) {
		if _, err := git(root, "merge-base", "--is-ancestor", t+"^2", "HEAD"); err != nil {
			continue
		}
		d := count(root, t+"^2..HEAD")
		if best == "" || d < dist || (d == dist && !strings.Contains(t, "-") && strings.Contains(best, "-")) {
			best, dist = t, d
		}
	}
	return best
}

func count(root, rng string) int {
	out, err := git(root, "rev-list", "--count", rng)
	if err != nil {
		return 1 << 30
	}
	n, err := strconv.Atoi(out)
	if err != nil {
		return 1 << 30
	}
	return n
}

// git sans les variables que git exporte aux hooks (worktree) : elles l'emporteraient sur -C, ce seraient les tags
// du projet et non ceux de repowarden.
func git(root string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
	for _, kv := range os.Environ() {
		switch strings.SplitN(kv, "=", 2)[0] {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR":
			continue
		}
		cmd.Env = append(cmd.Env, kv)
	}
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

// Major : version majeure dont le tag flottant (vN) est publié, pour la version v (repowarden_majeure_r) : sa
// majeure ; préversion d'une nouvelle majeure (X.0.0-next…) : X-1, vX n'existant pas encore ; 0.0.0-dev (clone sans
// tags) ou vide : vide. REPOWARDEN_MAJEURE l'impose (tests, clone sans tags).
func Major(v string, getenv func(string) string) string {
	if m := getenv("REPOWARDEN_MAJEURE"); m != "" {
		return m
	}
	if v == "" || v == "0.0.0-dev" {
		return ""
	}
	major, _, _ := strings.Cut(v, ".")
	major, _, _ = strings.Cut(major, "-")
	if strings.Contains(v, ".0.0-") {
		if n, err := strconv.Atoi(major); err == nil {
			return strconv.Itoa(n - 1)
		}
	}
	return major
}
