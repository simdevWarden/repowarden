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

// fakeGitLab : API GitLab simulée (projets, fichiers, branches protégées, réglages, issues), appels notés.
type fakeGitLab struct {
	mu           sync.Mutex
	calls        []string
	projects     []string          // chemins (g/a…), branche par défaut main
	confs        map[string]string // contenu de .repowarden.conf par projet
	protected    map[string]string // branche protégée (JSON) par projet
	settings     map[string]string // réglages de fusion (JSON) par projet
	rejectWrites map[string]bool   // écritures refusées (403)
	issues       string            // réponse de la recherche d'issues
	token        string            // jeton reçu
	forms        map[string]url.Values
}

func (g *fakeGitLab) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	path := strings.TrimPrefix(r.URL.EscapedPath(), "/api/v4/")
	body, _ := io.ReadAll(r.Body)
	form, _ := url.ParseQuery(string(body))
	call := r.Method + " " + path
	if r.URL.RawQuery != "" {
		call += "?" + r.URL.RawQuery
	}
	g.calls = append(g.calls, call)
	g.forms[r.Method+" "+path] = form
	g.token = r.Header.Get("PRIVATE-TOKEN")
	name := strings.TrimPrefix(path, "projects/g%2F")
	name, _, _ = strings.Cut(name, "/")
	notFound := func() { w.WriteHeader(404); _, _ = w.Write([]byte(`{"message":"404 Not Found"}`)) }
	switch {
	case r.Method == "GET" && (path == "projects" || path == "groups/g/projects"):
		var out []map[string]any
		for _, p := range g.projects {
			out = append(out, map[string]any{"path_with_namespace": "g/" + p, "default_branch": "main"})
		}
		_ = json.NewEncoder(w).Encode(out)
	case r.Method == "GET" && strings.HasSuffix(path, "/repository/files/.repowarden.conf/raw"):
		if c, ok := g.confs[name]; ok {
			_, _ = w.Write([]byte(c))
			return
		}
		notFound()
	case r.Method == "GET" && strings.Contains(path, "/repository/files/"):
		notFound()
	case r.Method == "GET" && strings.HasSuffix(path, "/protected_branches/main"):
		if c, ok := g.protected[name]; ok {
			_, _ = w.Write([]byte(c))
			return
		}
		notFound()
	case r.Method == "GET" && path == "projects/g%2Fpilote/issues":
		_, _ = w.Write([]byte(g.issues))
	case r.Method == "GET" && strings.HasPrefix(path, "projects/g%2F") && !strings.Contains(strings.TrimPrefix(path, "projects/g%2F"), "/"):
		if !contains(g.projects, name) {
			notFound()
			return
		}
		if s, ok := g.settings[name]; ok {
			_, _ = w.Write([]byte(s))
			return
		}
		_, _ = w.Write([]byte(`{"default_branch":"main","only_allow_merge_if_pipeline_succeeds":false}`))
	case r.Method != "GET":
		if g.rejectWrites[name] {
			w.WriteHeader(403)
			_, _ = w.Write([]byte(`{"message":"403 Forbidden"}`))
			return
		}
		_, _ = w.Write([]byte(`{}`))
	default:
		notFound()
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}

func (g *fakeGitLab) wrote(prefix string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, c := range g.calls {
		if strings.HasPrefix(c, prefix) {
			return true
		}
	}
	return false
}

const protectionOK = `{"push_access_levels":[{"access_level":40}],"merge_access_levels":[{"access_level":30}],"allow_force_push":false}`
const settingsOK = `{"default_branch":"main","only_allow_merge_if_pipeline_succeeds":true,"only_allow_merge_if_all_discussions_are_resolved":true,"remove_source_branch_after_merge":true}`

// gitlabFixture : faux GitLab, projets g/a (non adopté), g/b (off), g/c (auto, périmé), g/d (pr), g/e (à jour),
// dépôts nus locaux pour les clones, migrer et proteger simulés.
func gitlabFixture(t *testing.T) (*fixture, *fakeGitLab) {
	f := newFixture(t)
	g := &fakeGitLab{
		confs:        map[string]string{"b": "[repowarden]\n    bot = off\n", "c": "[repowarden]\n", "d": "[repowarden]\n    bot = pr\n", "e": "[repogarde]\n"},
		protected:    map[string]string{"e": protectionOK},
		settings:     map[string]string{"e": settingsOK},
		rejectWrites: map[string]bool{},
		forms:        map[string]url.Values{},
		issues:       "[]",
	}
	srv := httptest.NewServer(g)
	t.Cleanup(srv.Close)
	gitDir := filepath.Join(f.dir, "git")
	for _, p := range []string{"a", "b", "c", "d", "e"} {
		g.projects = append(g.projects, p)
		src := filepath.Join(t.TempDir(), p)
		for _, args := range [][]string{
			{"init", "-q", "-b", "main", src},
			{"-C", src, "-c", "user.name=t", "-c", "user.email=t@e.com", "commit", "-q", "--allow-empty", "-m", "init"},
			{"clone", "-q", "--bare", src, filepath.Join(gitDir, "g", p+".git")},
		} {
			if out, err := exec.Command("git", args...).CombinedOutput(); err != nil {
				t.Fatalf("git %v : %v\n%s", args, err, out)
			}
		}
	}
	bin := filepath.Join(f.dir, "bin")
	if err := os.MkdirAll(bin, 0o700); err != nil {
		t.Fatal(err)
	}
	migrate := `#!/usr/bin/env bash
n="$(basename "$PWD")"
echo "migrate $n $* forge=$REPOWARDEN_FORGE ident=$(git config user.name) <$(git config user.email)>" >>"` + f.dir + `/log"
echo "helper $n $(git config --get-all credential.helper | tail -n 1)" >>"` + f.dir + `/log"
case " ${MIG_PR:-} " in
    *" $n "*) echo "✔ PR de migration ouverte (chore/migration-repowarden-v4)." ;;
    *) echo "✔ Rien à migrer : le projet utilise déjà les noms de repowarden." ;;
esac
`
	for name, content := range map[string]string{"migrate": migrate, "protect": "#!/usr/bin/env bash\necho \"protect $*\" >>\"" + f.dir + "/log\"\n"} {
		if err := os.WriteFile(filepath.Join(bin, name), []byte(content), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	u, _ := url.Parse(srv.URL)
	f.env["REPOWARDEN_GITLAB_HOST"] = u.Host
	f.env["REPOWARDEN_GITLAB_INSECURE_HTTP"] = "1"
	f.env["REPOWARDEN_GITLAB_TOKEN"] = "glpat-secret-du-test"
	f.env["REPOWARDEN_BOT_GIT"] = "file://" + gitDir
	f.env["REPOWARDEN_BIN"] = bin
	f.env["REPOWARDEN_BOT_NAME"] = "repowarden-bot"
	t.Setenv("REPOWARDEN_FORGE", "")
	return f, g
}

func TestBotGitLab(t *testing.T) {
	f, g := gitlabFixture(t)
	f.env["MIG_PR"] = "g_c"
	report := filepath.Join(t.TempDir(), "rapport.md")
	if code := f.run("bot", "--forge", "gitlab", "--rapport", report); code != 0 {
		t.Fatalf("code %d : %s", code, f.err.String())
	}
	if g.token != "glpat-secret-du-test" {
		t.Error("jeton non transmis")
	}
	if !g.wrote("GET projects?membership=true&min_access_level=40&archived=false&per_page=100&page=1") {
		t.Errorf("liste des projets : %v", g.calls)
	}
	// auto, périmé : réglages de fusion puis branche protégée
	if form := g.forms["PUT projects/g%2Fc"]; form.Get("only_allow_merge_if_pipeline_succeeds") != "true" ||
		form.Get("remove_source_branch_after_merge") != "true" {
		t.Errorf("réglages de g/c : %v", form)
	}
	if form := g.forms["POST projects/g%2Fc/protected_branches"]; form.Get("name") != "main" ||
		form.Get("push_access_level") != "40" || form.Get("merge_access_level") != "30" || form.Get("allow_force_push") != "false" {
		t.Errorf("protection de g/c : %v", form)
	}
	// pr (d) et à jour (e) : rien d'écrit ; non adopté (a) et off (b) : ni écriture ni migration
	for _, p := range []string{"a", "b", "d", "e"} {
		for _, m := range []string{"PUT", "POST", "DELETE"} {
			if g.wrote(m + " projects/g%2F" + p) {
				t.Errorf("écriture sur g/%s : %s", p, m)
			}
		}
	}
	log := f.log()
	if !strings.Contains(log, "migrate g_c --pr forge=gitlab ident=repowarden-bot <repowarden-bot@noreply.") {
		t.Errorf("migration de g/c : %q", log)
	}
	if strings.Contains(log, "migrate g_a") || strings.Contains(log, "migrate g_b") || strings.Contains(log, "protect ") {
		t.Errorf("appels inattendus : %q", log)
	}
	// Jeton jamais écrit dans les clones ni affiché : aide de git lue dans l'environnement
	if !strings.Contains(log, `password=$REPOWARDEN_GITLAB_TOKEN`) || strings.Contains(log+f.out.String()+f.err.String(), "glpat-secret") {
		t.Errorf("jeton exposé ou aide absente : %q", log)
	}
	data, _ := os.ReadFile(report)
	for _, want := range []string{
		"| `g/a` | — | non adopté",
		"| `g/b` | off | ignoré",
		"| `g/c` | auto | ✔ appliquée | ✔ PR ouverte |",
		"| `g/d` | pr | ⚠ périmée : branche par défaut ou réglages de fusion à protéger | rien à migrer |",
		"| `g/e` | auto | à jour | rien à migrer |",
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("rapport sans %q :\n%s", want, data)
		}
	}
}

func TestBotGitLabGroupDryRunAndErrors(t *testing.T) {
	f, g := gitlabFixture(t)
	if code := f.run("bot", "--forge", "gitlab", "--group", "g", "--dry-run"); code != 0 {
		t.Fatalf("dry-run : %d %s", code, f.err.String())
	}
	if !g.wrote("GET groups/g/projects?include_subgroups=true&archived=false&per_page=100&page=1") {
		t.Errorf("projets du groupe : %v", g.calls)
	}
	for _, m := range []string{"PUT", "POST", "DELETE"} {
		if g.wrote(m + " ") {
			t.Errorf("écriture en dry-run : %s", m)
		}
	}
	if !strings.Contains(f.log(), "migrate g_c  forge=gitlab") || !strings.Contains(f.out.String(), "dry-run") {
		t.Errorf("dry-run : %q", f.log())
	}

	// Une erreur n'arrête pas les autres projets ; détail dans le rapport, échec à la fin
	g.confs["b"] = "[repowarden]\n    bot = peut-etre\n"
	g.rejectWrites["c"] = true
	report := filepath.Join(t.TempDir(), "rapport.md")
	if code := f.run("bot", "--forge", "gitlab", "--rapport", report); code != 1 {
		t.Errorf("échec attendu, code %d", code)
	}
	data, _ := os.ReadFile(report)
	for _, want := range []string{"| `g/b` | `peut-etre` | ✖ bot = peut-etre", "| `g/c` | auto | ✖ PUT projects/g%2Fc : HTTP 403 Forbidden |", "| `g/e` | auto | à jour"} {
		if !strings.Contains(string(data), want) {
			t.Errorf("rapport sans %q :\n%s", want, data)
		}
	}
	if !strings.Contains(f.err.String(), "2 erreur(s)") {
		t.Errorf("verdict : %q", f.err.String())
	}
}

func TestBotGitLabProtectionReplacedAndRefusals(t *testing.T) {
	f, g := gitlabFixture(t)
	g.protected["c"] = `{"push_access_levels":[{"access_level":30}],"merge_access_levels":[{"access_level":30}],"allow_force_push":true}`
	if code := f.run("bot", "--forge", "gitlab", "--repo", "g/c"); code != 0 {
		t.Fatalf("code %d : %s", code, f.err.String())
	}
	if !g.wrote("DELETE projects/g%2Fc/protected_branches/main") || !g.wrote("POST projects/g%2Fc/protected_branches") {
		t.Errorf("protection non remplacée : %v", g.calls)
	}
	f.env["REPOWARDEN_GITLAB_TOKEN"] = ""
	if code := f.run("bot", "--forge", "gitlab"); code != 1 || !strings.Contains(f.err.String(), "REPOWARDEN_GITLAB_TOKEN") {
		t.Errorf("sans jeton : %d %q", code, f.err.String())
	}
	f.env["REPOWARDEN_GITLAB_TOKEN"] = "x"
	if code := f.run("bot", "--forge", "bitbucket"); code != 1 || !strings.Contains(f.err.String(), "github ou gitlab") {
		t.Errorf("forge inconnue : %d %q", code, f.err.String())
	}
	if code := f.run("bot", "--forge", "gitlab", "--repo", "g/inconnu"); code != 1 || !strings.Contains(f.err.String(), "g/inconnu") {
		t.Errorf("projet illisible : %d %q", code, f.err.String())
	}
}

func TestBotReportGitLab(t *testing.T) {
	f, g := gitlabFixture(t)
	report := filepath.Join(t.TempDir(), "rapport.md")
	if err := os.WriteFile(report, []byte("## Rapport & suite = fin\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := f.run("bot", "report", "--forge", "gitlab", report); code != 1 || !strings.Contains(f.err.String(), "REPOWARDEN_BOT_REPORT_PROJECT") {
		t.Errorf("sans projet : %d %q", code, f.err.String())
	}
	f.env["REPOWARDEN_BOT_REPORT_PROJECT"] = "g/pilote"
	if code := f.run("bot", "report", "--forge", "gitlab", report); code != 0 {
		t.Fatalf("création : %d %s", code, f.err.String())
	}
	if form := g.forms["POST projects/g%2Fpilote/issues"]; form.Get("title") != botReportTitle || form.Get("description") != "## Rapport & suite = fin\n" {
		t.Errorf("issue créée : %v", form)
	}
	g.issues = `[{"iid":7,"title":"` + botReportTitle + `"},{"iid":8,"title":"Autre"}]`
	if code := f.run("bot", "rapport", "--forge", "gitlab", report); code != 0 || !strings.Contains(f.out.String(), "#7") ||
		!strings.Contains(f.err.String(), "bot report") {
		t.Errorf("mise à jour (ancien nom) : %d %q %q", code, f.out.String(), f.err.String())
	}
	if form := g.forms["PUT projects/g%2Fpilote/issues/7"]; form.Get("description") != "## Rapport & suite = fin\n" {
		t.Errorf("issue mise à jour : %v", form)
	}
}
