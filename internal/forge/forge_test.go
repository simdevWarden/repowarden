package forge

import (
	"os/exec"
	"testing"
)

func TestProjectPath(t *testing.T) {
	for in, want := range map[string]string{
		"https://gitlab.exemple.org/equipe/sous/projet.git": "equipe/sous/projet",
		"git@gitlab.com:equipe/projet.git":                  "equipe/projet",
		"ssh://git@gitlab.com:2222/equipe/projet":           "equipe/projet",
	} {
		if got := ProjectPath(in); got != want {
			t.Errorf("ProjectPath(%q) = %q, attendu %q", in, got, want)
		}
	}
}

func TestDetect(t *testing.T) {
	dir := t.TempDir()
	for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", "git@gitlab.interne:equipe/app.git"}} {
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v : %s", err, out)
		}
	}
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	cfg := func(m map[string]string) func(string, string) string {
		return func(k, d string) string {
			if v, ok := m[k]; ok {
				return v
			}
			return d
		}
	}
	none := map[string]string{}
	if f := Detect(env(none), cfg(none), cfg(none), dir); f.Name != "gitlab" || f.Project != "equipe/app" || f.Host != "gitlab.com" {
		t.Errorf("remote : %+v", f)
	}
	if f := Detect(env(map[string]string{"REPOWARDEN_GITLAB_HOST": "gitlab.interne"}), cfg(none), cfg(none), dir); f.Host != "gitlab.interne" {
		t.Errorf("hôte : %+v", f)
	}
	if f := Detect(env(none), cfg(none), cfg(map[string]string{"gitlabHost": "g.cfg"}), dir); f.Host != "g.cfg" {
		t.Errorf("hôte du git config : %+v", f)
	}
	// Le .repowarden.conf versionné ne choisit pas la destination du jeton
	if f := Detect(env(none), cfg(map[string]string{"gitlabHost": "piege.exemple"}), cfg(none), dir); f.Host != "gitlab.com" {
		t.Errorf("hôte venu du fichier versionné : %+v", f)
	}
	if f := Detect(env(map[string]string{"GITHUB_ACTIONS": "true"}), cfg(none), cfg(none), dir); f.Name != "github" {
		t.Errorf("CI GitHub : %+v", f)
	}
	if f := Detect(env(map[string]string{"GITHUB_ACTIONS": "true"}), cfg(map[string]string{"forge": "gitea"}), cfg(none), dir); f.Name != "gitea" {
		t.Errorf("réglage forge : %+v", f)
	}
	if f := Detect(env(map[string]string{"REPOWARDEN_FORGE": "gitlab"}), cfg(map[string]string{"forge": "github"}), cfg(none), dir); f.Name != "gitlab" {
		t.Errorf("REPOWARDEN_FORGE : %+v", f)
	}
	if f := Detect(env(none), cfg(none), cfg(none), t.TempDir()); f.Name != "other" {
		t.Errorf("sans remote : %+v", f)
	}
}

func TestGitLabRejectsHost(t *testing.T) {
	env := func(k string) string { return map[string]string{"REPOWARDEN_GITLAB_TOKEN": "x"}[k] }
	for _, h := range []string{"evil.exemple/chemin", "user@evil", "https://evil", "evil exemple", ""} {
		if (Forge{Name: "gitlab", Host: h}).GitLab(env) != nil {
			t.Errorf("hôte %q accepté", h)
		}
	}
	for _, h := range []string{"gitlab.com", "gitlab.devzone.internal", "127.0.0.1:8443"} {
		if (Forge{Name: "gitlab", Host: h}).GitLab(env) == nil {
			t.Errorf("hôte %q refusé", h)
		}
	}
}
