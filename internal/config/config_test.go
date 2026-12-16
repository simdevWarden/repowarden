package config

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func run(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v : %v\n%s", args, err, out)
	}
}

func TestPriorities(t *testing.T) {
	// Configuration globale isolée du poste
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir := t.TempDir()
	run(t, dir, "init", "-q")
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(".repogarde.conf", "[repogarde]\n    lang = en\n    ancien = oui\n")
	write(".repowarden.conf", "[repowarden]\n    lang = fr\n    strict\n    requiredChecks = repowarden,tests\n")
	run(t, dir, "config", "repowarden.forge", "gitlab")
	sub := filepath.Join(dir, "sous")
	if err := os.Mkdir(sub, 0o700); err != nil {
		t.Fatal(err)
	}
	c := Load(sub)
	real, _ := filepath.EvalSymlinks(dir)
	if got, _ := filepath.EvalSymlinks(c.Toplevel); got != real {
		t.Errorf("racine %q, attendue %q", c.Toplevel, real)
	}
	cases := map[string]string{
		"lang":           "fr",               // nouveau fichier l'emporte sur l'ancien
		"ancien":         "oui",              // ancien fichier encore lu
		"strict":         "true",             // clé sans valeur
		"requiredchecks": "repowarden,tests", // casse indifférente
		"forge":          "gitlab",           // git config
		"absente":        "défaut",
	}
	for k, want := range cases {
		if got := c.Get(k, "défaut"); got != want {
			t.Errorf("%s = %q, attendu %q", k, got, want)
		}
	}
	// git config l'emporte sur le fichier versionné
	run(t, dir, "config", "repowarden.lang", "en")
	if got := Load(dir).Get("lang", ""); got != "en" {
		t.Errorf("git config devrait l'emporter : %q", got)
	}
	if len(c.OldNames) == 0 {
		t.Error("ancien fichier non signalé")
	}
}

func TestOutsideRepository(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	c := Load(t.TempDir())
	if c.Toplevel != "" || c.Get("lang", "x") != "x" {
		t.Errorf("hors dépôt : %+v", c)
	}
}
