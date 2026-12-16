package version

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@e.com", "-c", "core.hooksPath=/dev/null"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v : %v\n%s", args, err, out)
	}
}

func TestNpmPackage(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"name":"repowarden","version":"4.18.4"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := Of(dir); got != "4.18.4" {
		t.Errorf("version %q", got)
	}
}

// Clone : la release taguée sur le merge de la livraison dans main l'emporte sur le tag plus ancien atteint par
// describe depuis develop ; à égalité, la stable l'emporte sur la préversion.
func TestClone(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte(`{"version":"0.0.0-dev"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "init", "-q", "-b", "develop")
	runGit(t, dir, "add", "-A")
	runGit(t, dir, "commit", "-q", "-m", "init")
	runGit(t, dir, "tag", "v1.0.0")
	runGit(t, dir, "commit", "-q", "--allow-empty", "-m", "feat")
	runGit(t, dir, "switch", "-q", "-c", "main", "v1.0.0")
	runGit(t, dir, "merge", "-q", "--no-ff", "-m", "livraison", "develop")
	runGit(t, dir, "tag", "v1.1.0-next.1")
	runGit(t, dir, "tag", "v1.1.0")
	runGit(t, dir, "switch", "-q", "develop")
	if got := Of(dir); got != "1.1.0" {
		t.Errorf("version %q, attendue 1.1.0", got)
	}
}

func TestMajor(t *testing.T) {
	env := func(m string) func(string) string {
		return func(k string) string {
			if k == "REPOWARDEN_MAJEURE" {
				return m
			}
			return ""
		}
	}
	for v, want := range map[string]string{"4.18.4": "4", "5.0.0-next.2": "4", "4.19.0-next.1": "4", "0.0.0-dev": "", "": "", "4": "4"} {
		if got := Major(v, env("")); got != want {
			t.Errorf("Major(%q) = %q, attendu %q", v, got, want)
		}
	}
	if Major("4.18.4", env("7")) != "7" {
		t.Error("REPOWARDEN_MAJEURE ignorée")
	}
}
