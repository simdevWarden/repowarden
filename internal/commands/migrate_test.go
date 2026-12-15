package commands

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// migrer --pr sur GitLab : MR ouverte par l'API (titre, description encodés, branches), rien si une MR est ouverte.
func TestMigrateMRGitLab(t *testing.T) {
	f := newFixture(t)
	var mu sync.Mutex
	var created url.Values
	open := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		path := strings.TrimPrefix(r.URL.EscapedPath(), "/api/v4/")
		switch {
		case r.Method == "GET" && path == "projects/equipe%2Fapp/merge_requests":
			if r.URL.Query().Get("source_branch") != "chore/migration-repowarden-v4" {
				w.WriteHeader(400)
				return
			}
			if open {
				_, _ = w.Write([]byte(`[{"iid":3}]`))
			} else {
				_, _ = w.Write([]byte(`[]`))
			}
		case r.Method == "GET" && path == "projects/equipe%2Fapp":
			_ = json.NewEncoder(w).Encode(map[string]string{"default_branch": "main"})
		case r.Method == "POST" && path == "projects/equipe%2Fapp/merge_requests":
			body, _ := io.ReadAll(r.Body)
			created, _ = url.ParseQuery(string(body))
			_, _ = w.Write([]byte(`{}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()

	// Dépôt de projet sous repogarde, poussé sur un dépôt nu (origin), remote d'allure GitLab pour la forge
	root := filepath.Join(f.dir, "installation")
	for p, content := range map[string]string{
		"bin/repowarden": "", "hooks/lib/i18n/fr.sh": "",
		// Assistant de commit simulé : commit tel quel
		"bin/commit": "#!/usr/bin/env bash\nwhile [ $# -gt 0 ]; do case \"$1\" in -m) m=\"$2\"; shift ;; esac; shift; done\ngit -c core.hooksPath=/dev/null commit -q -m \"chore(migration): $m\"\n",
	} {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	repo, bare := filepath.Join(f.dir, "repo"), filepath.Join(f.dir, "origin.git")
	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@e.com", "-c", "core.hooksPath=/dev/null"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v : %v\n%s", args, err, out)
		}
	}
	run(f.dir, "init", "-q", "--bare", bare)
	run(f.dir, "init", "-q", "-b", "main", repo)
	if err := os.WriteFile(filepath.Join(repo, ".repogarde.conf"), []byte("[repogarde]\n    version = 3.5.0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	run(repo, "add", "-A")
	run(repo, "commit", "-q", "-m", "init")
	run(repo, "remote", "add", "origin", bare)
	run(repo, "push", "-q", "-u", "origin", "main")
	u, _ := url.Parse(srv.URL)
	f.env["REPOWARDEN_FORGE"] = "gitlab"
	f.env["REPOWARDEN_GITLAB_HOST"] = u.Host
	f.env["REPOWARDEN_GITLAB_INSECURE_HTTP"] = "1"
	f.env["REPOWARDEN_GITLAB_TOKEN"] = "glpat-test"
	f.env["REPOWARDEN_MAJEURE"] = "4"
	f.env["GIT_AUTHOR_NAME"], f.env["GIT_AUTHOR_EMAIL"] = "t", "t@e.com"
	f.env["GIT_COMMITTER_NAME"], f.env["GIT_COMMITTER_EMAIL"] = "t", "t@e.com"
	// Remote d'origine lu pour le chemin du projet : adresse GitLab, push vers le dépôt nu
	run(repo, "remote", "set-url", "origin", "git@gitlab.exemple:equipe/app.git")
	run(repo, "remote", "set-url", "--push", "origin", bare)

	wd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if err := os.Chdir(repo); err != nil {
		t.Fatal(err)
	}
	code := f.runIn(repo, root, "migrate", "--pr")
	if code != 0 {
		t.Fatalf("code %d : %s %s", code, f.out.String(), f.err.String())
	}
	if created.Get("title") != "chore(migration): "+strings.TrimSpace(f.trans("mig.commit_subject", "4")) ||
		created.Get("source_branch") != "chore/migration-repowarden-v4" || created.Get("target_branch") != "main" ||
		created.Get("remove_source_branch") != "true" || !strings.Contains(created.Get("description"), f.trans("mig.pr_after")) {
		t.Errorf("MR créée : %v", created)
	}
	if out, err := exec.Command("git", "--git-dir", bare, "branch", "--list", "chore/migration-repowarden-v4").Output(); err != nil || len(out) == 0 {
		t.Errorf("branche non poussée : %v", err)
	}
	// MR déjà ouverte : rien
	run(repo, "switch", "-q", "main")
	open, created = true, nil
	if code := f.runIn(repo, root, "migrate", "--pr"); code != 0 || created != nil || !strings.Contains(f.out.String(), "chore/migration-repowarden-v4") {
		t.Errorf("MR ouverte : %d %v %q", code, created, f.out.String())
	}
}

// Un workflow remplacé par un lien symbolique n'est ni lu ni réécrit : rien n'est écrit hors du dépôt.
func TestMigrateIgnoreLiensSymboliques(t *testing.T) {
	f := newFixture(t)
	outside := filepath.Join(t.TempDir(), "hors-depot.yml")
	original := "uses: SimBienvenueHoulBoumi/repogarde@v3\n"
	if err := os.WriteFile(outside, []byte(original), 0o600); err != nil {
		t.Fatal(err)
	}
	repo := filepath.Join(f.dir, "repo")
	if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("%v : %s", err, out)
	}
	if err := os.MkdirAll(filepath.Join(repo, ".github", "workflows"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(repo, ".github", "workflows", "piege.yml")); err != nil {
		t.Skipf("liens symboliques indisponibles : %v", err)
	}
	root := filepath.Join(f.dir, "installation")
	for _, p := range []string{"bin/repowarden", "hooks/lib/i18n/fr.sh"} {
		_ = os.MkdirAll(filepath.Dir(filepath.Join(root, p)), 0o700)
		_ = os.WriteFile(filepath.Join(root, p), nil, 0o600)
	}
	f.env["REPOWARDEN_MAJEURE"] = "4"
	wd, _ := os.Getwd()
	t.Cleanup(func() { _ = os.Chdir(wd) })
	if code := f.runIn(repo, root, "migrate"); code != 0 {
		t.Fatalf("code %d : %s", code, f.err.String())
	}
	if data, _ := os.ReadFile(outside); string(data) != original {
		t.Errorf("fichier hors du dépôt réécrit : %q", data)
	}
}
