package commands

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/simdevWarden/repowarden/internal/app"
)

// fixture : faux gh (script) qui note ses appels et répond selon $GH_REPONSES, contexte en français sans couleur.
type fixture struct {
	t        *testing.T
	dir      string
	env      map[string]string
	out, err bytes.Buffer
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("faux gh en script POSIX")
	}
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	f := &fixture{t: t, dir: t.TempDir()}
	gh := `#!/bin/sh
echo "$*" >>"` + f.dir + `/log"
case "$*" in
    "auth status") [ -z "$GH_DECONNECTE" ] ;;
    "repo view "*) echo o/r ;;
    "pr checks "*) printf "$GH_CHECKS" ;;
    "run list --repo o/r --limit 1 --json databaseId,conclusion "*) printf "$GH_ECHEC" ;;
    "run list --repo o/r --workflow "*) printf "$GH_DERNIER" ;;
    "pr edit 99 "*) echo "PR introuvable" >&2; exit 4 ;;
esac
`
	if err := os.WriteFile(filepath.Join(f.dir, "gh"), []byte(gh), 0o700); err != nil {
		t.Fatal(err)
	}
	f.env = map[string]string{"REPOWARDEN_LANG": "fr", "PATH": f.dir + ":" + os.Getenv("PATH")}
	return f
}

func (f *fixture) run(args ...string) int {
	f.t.Helper()
	f.out.Reset()
	f.err.Reset()
	_ = os.Remove(filepath.Join(f.dir, "log"))
	for k, v := range f.env {
		f.t.Setenv(k, v)
	}
	fn := Lookup(args)
	if fn == nil {
		f.t.Fatalf("%v : commande non portée", args)
	}
	a, err := app.New(app.Options{Dir: f.t.TempDir(), Getenv: os.Getenv, Out: &f.out, Err: &f.err})
	if err != nil {
		f.t.Fatal(err)
	}
	return fn(a)
}

func (f *fixture) log() string {
	data, _ := os.ReadFile(filepath.Join(f.dir, "log"))
	return string(data)
}

func TestLookupNonPortees(t *testing.T) {
	for _, args := range [][]string{nil, {"ticket"}, {"ticket", "12"}, {"ticket", "new", "x"}, {"pr", "body", "1"}, {"bot"}, {"status"}} {
		if Lookup(args) != nil {
			t.Errorf("%v : devrait être confiée à bash", args)
		}
	}
}

func TestAideEtSousCommandes(t *testing.T) {
	f := newFixture(t)
	for _, args := range [][]string{{"run"}, {"run", "--help"}, {"pr", "help"}, {"run", "list", "--help"}, {"pr", "checks", "-h"}, {"ticket", "comment", "--help"}} {
		if code := f.run(args...); code != 0 || !strings.Contains(f.out.String(), "Usage") || f.log() != "" {
			t.Errorf("%v : code %d, sortie %q, gh %q", args, code, f.out.String(), f.log())
		}
	}
	if code := f.run("run", "inconnue"); code != 1 || !strings.Contains(f.err.String(), "inconnue") || !strings.Contains(f.err.String(), "Usage") {
		t.Errorf("sous-commande inconnue : %d %q", code, f.err.String())
	}
	// Ancien nom de premier niveau avec --help : refusé, comme bin/repowarden
	if code := f.run("run-list", "--help"); code != 1 || !strings.Contains(f.err.String(), "run-list") {
		t.Errorf("run-list --help : %d %q", code, f.err.String())
	}
	if code := f.run("pr-checks"); code != 1 || !strings.Contains(f.err.String(), "Usage") {
		t.Errorf("pr-checks sans argument : %d", code)
	}
}

func TestRunList(t *testing.T) {
	f := newFixture(t)
	if code := f.run("run", "list", "--workflow", "CI", "--limit", "5"); code != 0 {
		t.Fatalf("code %d : %s", code, f.err.String())
	}
	want := "run list --repo o/r --workflow CI --limit 5 --json databaseId,name,conclusion,createdAt,headBranch --jq .[] | [.databaseId, .name, .conclusion, .createdAt, .headBranch] | @tsv\n"
	if !strings.HasSuffix(f.log(), want) {
		t.Errorf("appel gh %q", f.log())
	}
	f.env["GH_REPO"] = "x/y"
	f.run("run", "list")
	if strings.Contains(f.log(), "repo view") || !strings.Contains(f.log(), "--repo x/y --limit 20 ") {
		t.Errorf("GH_REPO non suivi : %q", f.log())
	}
	if code := f.run("run", "list", "--limit"); code != 1 {
		t.Error("valeur absente acceptée")
	}
	if code := f.run("run", "list", "--trop"); code != 1 || !strings.Contains(f.err.String(), "--trop") {
		t.Error("option inconnue acceptée")
	}
}

func TestRunRerun(t *testing.T) {
	f := newFixture(t)
	if code := f.run("run", "rerun", "--failed"); code != 1 || !strings.Contains(f.err.String(), "échoué") {
		t.Errorf("aucun échec : %d %q", code, f.err.String())
	}
	f.env["GH_ECHEC"] = "123\n"
	if code := f.run("run", "rerun", "--failed"); code != 0 || !strings.HasSuffix(f.log(), "run rerun 123\n") {
		t.Errorf("relance du dernier échec : %d %q", code, f.log())
	}
	f.env["GH_DERNIER"] = "77\n"
	if code := f.run("run", "rerun", "--workflow", "CI"); code != 0 || !strings.HasSuffix(f.log(), "run rerun 77\n") {
		t.Errorf("--workflow : %d %q", code, f.log())
	}
	if code := f.run("run", "rerun", "456"); code != 0 || f.log() != "run rerun 456\n" || !strings.Contains(f.out.String(), "456") {
		t.Errorf("identifiant : %d %q", code, f.log())
	}
	if code := f.run("run", "rerun", "abc"); code != 1 {
		t.Error("identifiant non numérique accepté")
	}
	if code := f.run("run", "rerun"); code != 1 || !strings.Contains(f.err.String(), "Usage") {
		t.Error("sans argument : aide attendue sur stderr")
	}
}

func TestPrChecks(t *testing.T) {
	f := newFixture(t)
	f.env["GH_CHECKS"] = `pass\tlint\thttps://x/1\nfail\ttests\thttps://x/2\npending\te2e\thttps://x/3\nskipping\tdeploy\thttps://x/4\n`
	if code := f.run("pr", "checks", "#42"); code != 1 {
		t.Errorf("échec attendu, code %d", code)
	}
	if !strings.HasPrefix(f.log(), "pr checks 42 ") || !strings.Contains(f.err.String(), "tests") ||
		!strings.Contains(f.err.String(), "https://x/2") || !strings.Contains(f.out.String(), "e2e") ||
		!strings.Contains(f.err.String(), "2 réussi(s), 1 en échec, 1 en attente") || strings.Contains(f.out.String()+f.err.String(), "lint") {
		t.Errorf("sortie : %q / %q", f.out.String(), f.err.String())
	}
	f.env["GH_CHECKS"] = `pass\tlint\thttps://x/1\n`
	if code := f.run("pr", "checks", "42"); code != 0 || !strings.Contains(f.out.String(), "verts") {
		t.Errorf("tout vert : %d %q", code, f.out.String())
	}
	f.env["GH_CHECKS"] = `pending\te2e\thttps://x/3\n`
	if code := f.run("pr", "checks", "42"); code != 0 || !strings.Contains(f.out.String(), "0 en échec, 1 en attente") {
		t.Errorf("en attente : %d %q", code, f.out.String())
	}
	f.env["GH_CHECKS"] = ""
	if code := f.run("pr", "checks", "42"); code != 0 || !strings.Contains(f.out.String(), "Aucun check") {
		t.Errorf("aucun check : %d %q", code, f.out.String())
	}
}

func TestLabelsEtCommentaire(t *testing.T) {
	f := newFixture(t)
	if code := f.run("pr", "label", "12", "urgent"); code != 0 || f.log() != "pr edit 12 --add-label urgent\n" {
		t.Errorf("ajout : %d %q", code, f.log())
	}
	if code := f.run("pr-label", "12", "urgent", "--remove"); code != 0 || f.log() != "pr edit 12 --remove-label urgent\n" {
		t.Errorf("retrait : %d %q", code, f.log())
	}
	if code := f.run("pr", "label", "99", "x"); code != 4 || !strings.Contains(f.err.String(), "PR introuvable") {
		t.Errorf("erreur de gh : code %d (4 attendu), %q", code, f.err.String())
	}
	if code := f.run("ticket", "label", "5", "validé"); code != 0 || f.log() != "auth status\nissue edit 5 --add-label validé\n" {
		t.Errorf("ticket label : %d %q", code, f.log())
	}
	if code := f.run("ticket", "comment", "5", "texte \"cité\" $HOME"); code != 0 || !strings.HasSuffix(f.log(), "issue comment 5 --body texte \"cité\" $HOME\n") {
		t.Errorf("commentaire : %d %q", code, f.log())
	}
	f.env["GH_DECONNECTE"] = "1"
	if code := f.run("ticket-comment", "5", "x"); code != 1 || !strings.Contains(f.err.String(), "gh auth login") || strings.Contains(f.log(), "issue") {
		t.Errorf("gh déconnecté : %d %q %q", code, f.err.String(), f.log())
	}
	f.env["PATH"] = t.TempDir()
	if code := f.run("pr", "label", "1", "x"); code != 1 || !strings.Contains(f.err.String(), "gh") {
		t.Errorf("gh absent : %d %q", code, f.err.String())
	}
}
