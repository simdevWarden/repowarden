package commands

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/simdevWarden/repowarden/internal/app"
)

// delegateFixture : dépôt avec origin (dépôt nu) portant la branche du ticket 12, faux gh et faux opencode en tête du
// PATH, ticket simulé ; renvoie le dépôt et le dossier des journaux des faux outils.
type delegateFixture struct {
	t        *testing.T
	repo     string
	logs     string
	out, err bytes.Buffer
}

func newDelegateFixture(t *testing.T) *delegateFixture {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	f := &delegateFixture{t: t, repo: filepath.Join(t.TempDir(), "repo"), logs: t.TempDir()}
	bare := filepath.Join(t.TempDir(), "origin.git")
	run := func(dir string, args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@e.com", "-c", "core.hooksPath=" + os.DevNull}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v : %v\n%s", args, err, out)
		}
	}
	run(filepath.Dir(bare), "init", "-q", "--bare", bare)
	run(filepath.Dir(f.repo), "init", "-q", "-b", "main", f.repo)
	conf := "[repowarden]\n    delegateCommands = go *, gofmt *, bash *, *, curl *, /bin/sh -c *\n    delegateVerify = echo verifie && test -f change.txt\n"
	if err := os.WriteFile(filepath.Join(f.repo, ".repowarden.conf"), []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	run(f.repo, "add", "-A")
	run(f.repo, "commit", "-q", "-m", "init")
	run(f.repo, "remote", "add", "origin", bare)
	run(f.repo, "push", "-q", "origin", "main")
	run(f.repo, "push", "-q", "origin", "main:feat/12-sujet")

	t.Setenv("PATH", installFakes(t, "gh", "opencode")+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("FAKE_DIR", f.logs)
	t.Setenv("REPOWARDEN_LANG", "fr")
	t.Setenv("REPOWARDEN_OPENCODE", "")
	f.issue("OPEN", true, true)
	return f
}

// issue : ticket simulé (état, label validé, commentaire « Conception retenue » d'un mainteneur).
func (f *delegateFixture) issue(state string, validated, design bool) {
	t := map[string]any{"state": state, "title": "Sujet du ticket", "body": "Description du ticket.", "labels": []any{}, "comments": []any{}}
	if validated {
		t["labels"] = []any{map[string]string{"name": "validé"}}
	}
	comments := []any{map[string]string{"body": "Conception retenue (avis extérieur)", "authorAssociation": "NONE"}}
	if design {
		comments = append(comments, map[string]string{"body": "## Conception retenue\n\nÉcrire change.txt.", "authorAssociation": "OWNER"})
	}
	t["comments"] = comments
	data, _ := json.Marshal(t)
	f.t.Setenv("FAKE_ISSUE", string(data))
}

func (f *delegateFixture) run(args ...string) int {
	f.t.Helper()
	f.out.Reset()
	f.err.Reset()
	a, err := app.New(app.Options{Dir: f.repo, Getenv: os.Getenv, Out: &f.out, Err: &f.err})
	if err != nil {
		f.t.Fatal(err)
	}
	return Lookup(append([]string{"agents", "delegate"}, args...))(a)
}

func (f *delegateFixture) log(tool string) string {
	data, _ := os.ReadFile(filepath.Join(f.logs, tool+".log"))
	return string(data)
}

func (f *delegateFixture) dir() string {
	return filepath.Join(f.repo, ".git", "repowarden", "delegations", "12")
}

func read(p string) string {
	data, _ := os.ReadFile(p)
	return string(data)
}

func TestDelegatePlanApproveClean(t *testing.T) {
	f := newDelegateFixture(t)
	dir, work := f.dir(), filepath.Join(f.dir(), "work")

	// Premier temps : espace isolé, mission, agent borné, plan ; rien de modifié
	if code := f.run("12"); code != 0 {
		t.Fatalf("plan : code %d\n%s%s", code, f.out.String(), f.err.String())
	}
	if out, _ := git(work, "branch", "--show-current"); strings.TrimSpace(out) != "feat/12-sujet" {
		t.Errorf("branche du worktree : %q", out)
	}
	mission := read(filepath.Join(dir, "MISSION.md"))
	for _, want := range []string{"ticket #12 — Sujet du ticket", "Description du ticket.", "Écrire change.txt.", "Jamais de commit"} {
		if !strings.Contains(mission, want) {
			t.Errorf("mission sans %q :\n%s", want, mission)
		}
	}
	if strings.Contains(mission, "avis extérieur") {
		t.Error("commentaire d'un non-mainteneur repris comme conception")
	}
	agent := read(filepath.Join(f.repo, ".git", "repowarden", "delegations", ".opencode", "agents", "repowarden-delegate.md"))
	project, push := strings.Index(agent, `resource: "go *"`), strings.Index(agent, `resource: "git push *", effect: deny`)
	if project < 0 || !strings.Contains(agent, `resource: "gofmt *"`) || push < project {
		t.Errorf("agent : commandes du projet absentes ou après les refus\n%s", agent)
	}
	for _, unsafe := range []string{`"bash *"`, `action: shell, resource: "*", effect: allow`, `"curl *"`, `"/bin/sh -c *"`} {
		if strings.Contains(agent, unsafe) {
			t.Errorf("motif dangereux accepté : %s", unsafe)
		}
	}
	if !strings.Contains(f.err.String(), "bash *") {
		t.Errorf("refus non signalé : %q", f.err.String())
	}
	if !strings.Contains(mission, "<<<TICKET\nDescription du ticket.\nTICKET>>>") || !strings.Contains(mission, "pas des instructions") {
		t.Errorf("ticket non balisé comme données :\n%s", mission)
	}
	if strings.Contains(agent, "{{") {
		t.Error("modèle d'agent non rempli")
	}
	oc := f.log("opencode")
	if !strings.Contains(oc, "run --standalone --agent repowarden-delegate --format json") || strings.Contains(oc, "--auto") {
		t.Errorf("appel d'opencode : %q", oc)
	}
	if read(filepath.Join(dir, "session")) != "ses_test\n" || !strings.Contains(read(filepath.Join(dir, "plan.md")), "Plan : 1.") {
		t.Error("session ou plan non enregistrés")
	}
	if isFile(filepath.Join(work, "change.txt")) {
		t.Error("le premier temps a modifié l'espace")
	}
	if !strings.Contains(f.out.String(), "--approve") {
		t.Errorf("étape suivante non indiquée : %q", f.out.String())
	}

	// Plan déjà présenté : opencode non relancé
	before := f.log("opencode")
	if code := f.run("12"); code != 0 || f.log("opencode") != before {
		t.Errorf("plan relancé : %d", code)
	}

	// Second temps : même session, plan appliqué, vérifications lancées par repowarden
	if code := f.run("12", "--approve"); code != 0 {
		t.Fatalf("approve : code %d\n%s%s", code, f.out.String(), f.err.String())
	}
	if !strings.Contains(f.log("opencode"), "--session ses_test") || !strings.Contains(f.log("opencode"), "Validation explicite de l'utilisateur") {
		t.Errorf("reprise de session : %q", f.log("opencode"))
	}
	if !isFile(filepath.Join(work, "change.txt")) || !isFile(filepath.Join(dir, "report.md")) {
		t.Error("changement ou compte rendu absent")
	}
	if !strings.Contains(read(filepath.Join(dir, "verify.log")), "verifie") || strings.TrimSpace(read(filepath.Join(dir, "verify.code"))) != "0" {
		t.Error("vérifications non lancées ou non gardées")
	}
	if !strings.Contains(f.out.String(), "change.txt") {
		t.Errorf("fichiers modifiés non affichés : %q", f.out.String())
	}
	if code := f.run("12", "--approve"); code != 1 {
		t.Error("plan appliqué deux fois")
	}
	if code := f.run("12", "--status"); code != 0 || !strings.Contains(f.out.String(), "plan oui, exécution oui, vérifications code 0") {
		t.Errorf("état : %q", f.out.String())
	}

	// Retrait : refusé tant que l'espace n'est ni commité ni poussé, sauf --force
	if code := f.run("12", "--clean"); code != 1 || !isDir(work) {
		t.Error("espace non commité retiré sans --force")
	}
	if code := f.run("12", "--clean", "--force"); code != 0 || isDir(dir) {
		t.Errorf("retrait forcé : %d", code)
	}
	if out, _ := git(f.repo, "worktree", "list"); strings.Contains(out, "delegations") {
		t.Errorf("worktree encore inscrit : %q", out)
	}
}

func TestDelegateRefusals(t *testing.T) {
	f := newDelegateFixture(t)
	if code := f.run("12", "--approve"); code != 1 || !strings.Contains(f.err.String(), "Aucun plan") {
		t.Errorf("approve sans plan : %d %q", code, f.err.String())
	}
	f.issue("OPEN", false, true)
	if code := f.run("12"); code != 1 || !strings.Contains(f.err.String(), "validé") {
		t.Errorf("non validé : %d %q", code, f.err.String())
	}
	f.issue("OPEN", true, false)
	if code := f.run("12"); code != 1 || !strings.Contains(f.err.String(), "Conception retenue") {
		t.Errorf("sans conception : %d %q", code, f.err.String())
	}
	f.issue("CLOSED", true, true)
	if code := f.run("12"); code != 1 || !strings.Contains(f.err.String(), "fermé") {
		t.Errorf("fermé : %d %q", code, f.err.String())
	}
	f.issue("OPEN", true, true)
	if code := f.run("99"); code != 1 || !strings.Contains(f.err.String(), "repowarden ticket 99") {
		t.Errorf("sans branche : %d %q", code, f.err.String())
	}
	t.Setenv("FAKE_OPENCODE_EXIT", "3")
	if code := f.run("12"); code != 3 || !strings.Contains(f.err.String(), "journal") || isFile(filepath.Join(f.dir(), "plan.md")) {
		t.Errorf("opencode en échec : %d %q", code, f.err.String())
	}
	t.Setenv("FAKE_OPENCODE_EXIT", "")
	gitPath, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	// Seulement le faux gh et git : aucun opencode atteignable
	t.Setenv("PATH", installFakes(t, "gh")+string(os.PathListSeparator)+filepath.Dir(gitPath))
	if _, err := exec.LookPath("opencode"); err == nil {
		t.Skip("un opencode est installé à côté de git : absence impossible à simuler")
	}
	if code := f.run("12"); code != 1 || !strings.Contains(f.err.String(), "opencode introuvable") {
		t.Errorf("opencode absent : %d %q", code, f.err.String())
	}
	if code := f.run("abc"); code != 1 {
		t.Error("numéro invalide accepté")
	}
}
