package testenv

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// Les git de ce test lui-même sont isolés d'abord : lancés par un hook, ils hériteraient du vrai dépôt.
func init() { Isolate() }

// Avec GIT_DIR d'un autre dépôt (comme dans un hook), un git lancé après Isolate agit sur le dossier courant.
func TestIsolate(t *testing.T) {
	victim, work := t.TempDir(), t.TempDir()
	for _, d := range []string{victim, work} {
		if out, err := exec.Command("git", "init", "-q", d).CombinedOutput(); err != nil {
			t.Fatalf("%v : %s", err, out)
		}
	}
	t.Setenv("GIT_DIR", filepath.Join(victim, ".git"))
	t.Setenv("GIT_INDEX_FILE", filepath.Join(victim, ".git", "index"))
	Isolate()
	cmd := exec.Command("git", "config", "repowarden.marqueur", "oui")
	cmd.Dir = work
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v : %s", err, out)
	}
	if out, _ := exec.Command("git", "--git-dir", filepath.Join(victim, ".git"), "config", "--get", "repowarden.marqueur").Output(); len(out) != 0 {
		t.Fatal("réglage écrit dans l'autre dépôt")
	}
	if os.Getenv("GIT_DIR") != "" {
		t.Fatal("GIT_DIR encore défini")
	}
}
