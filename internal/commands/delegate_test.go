package commands

import (
	"bytes"
	"encoding/json"
	"fmt"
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
	if strings.Contains(oc, "--model") {
		t.Errorf("--model passé sans delegateModels : %q", oc)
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

func TestDelegateModelRoundRobin(t *testing.T) {
	f := newDelegateFixture(t)
	// branches 13,14,15,16 pour des délégations successives
	for _, n := range []string{"13", "14", "15", "16"} {
		cmd := exec.Command("git", "-C", f.repo, "push", "-q", "origin", "main:feat/"+n+"-sujet")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("branche %s : %v\n%s", n, err, out)
		}
	}
	conf := "[repowarden]\n    delegateCommands = go *\n    delegateVerify = echo ok\n    delegateModels = m/a, m/b, m/c\n"
	if err := os.WriteFile(filepath.Join(f.repo, ".repowarden.conf"), []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	// index absent : on part du début, puis tourniquet puis retour au début
	for i, tc := range []struct{ n, want string }{
		{"12", "m/a"}, {"13", "m/b"}, {"14", "m/c"}, {"15", "m/a"},
	} {
		f.issue("OPEN", true, true)
		if code := f.run(tc.n); code != 0 {
			t.Fatalf("plan %s : code %d\n%s%s", tc.n, code, f.out.String(), f.err.String())
		}
		log := f.log("opencode")
		if !strings.Contains(log, "--model "+tc.want) {
			t.Fatalf("délégation %d (%s) : modèle %q absent du log\n%s", i, tc.n, tc.want, log)
		}
		_ = os.WriteFile(filepath.Join(f.logs, "opencode.log"), nil, 0o600)
	}
	// rotation mémorisée (dernier utilisé = m/a, index 0)
	rot := strings.TrimSpace(read(filepath.Join(f.repo, ".git", "repowarden", "delegations", "rotation")))
	if rot != "0" {
		t.Errorf("rotation = %q, attendu 0 (m/a)", rot)
	}
	// index corrompu : repart du début
	if err := os.WriteFile(filepath.Join(f.repo, ".git", "repowarden", "delegations", "rotation"), []byte("pas-un-nombre\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(f.logs, "opencode.log"), nil, 0o600)
	if code := f.run("16"); code != 0 {
		t.Fatalf("plan 16 : code %d\n%s%s", code, f.out.String(), f.err.String())
	}
	if !strings.Contains(f.log("opencode"), "--model m/a") {
		t.Errorf("index corrompu : attendu m/a, log:\n%s", f.log("opencode"))
	}
}

func TestDelegateModelFallback(t *testing.T) {
	f := newDelegateFixture(t)
	conf := "[repowarden]\n    delegateCommands = go *\n    delegateVerify = echo ok\n    delegateModels = m/bad, m/good\n"
	if err := os.WriteFile(filepath.Join(f.repo, ".repowarden.conf"), []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_OPENCODE_FAIL_MODEL", "m/bad")
	if code := f.run("12"); code != 0 {
		t.Fatalf("plan avec repli : code %d\n%s%s", code, f.out.String(), f.err.String())
	}
	log := f.log("opencode")
	if !strings.Contains(log, "--model m/bad") || !strings.Contains(log, "--model m/good") {
		t.Errorf("les deux essais attendus dans le log:\n%s", log)
	}
	if !strings.Contains(read(filepath.Join(f.dir(), "model")), "m/good") {
		t.Error("modèle retenu non enregistré")
	}
	journal := read(filepath.Join(f.dir(), "journal.log"))
	if !strings.Contains(journal, "m/bad") || !strings.Contains(journal, "m/good") {
		t.Errorf("journal sans les essais:\n%s", journal)
	}
	out := f.out.String() + f.err.String()
	if !strings.Contains(out, "m/bad") || !strings.Contains(out, "m/good") {
		t.Errorf("modèles écarté/retenu non affichés:\n%s", out)
	}

	// tous échouent : erreur, pas de plan
	f2 := newDelegateFixture(t)
	conf2 := "[repowarden]\n    delegateCommands = go *\n    delegateVerify = echo ok\n    delegateModels = m/bad1, m/bad2\n"
	if err := os.WriteFile(filepath.Join(f2.repo, ".repowarden.conf"), []byte(conf2), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_OPENCODE_FAIL_MODEL", "m/bad1,m/bad2")
	if code := f2.run("12"); code == 0 {
		t.Fatal("tous les modèles en échec : code 0")
	}
	if isFile(filepath.Join(f2.dir(), "plan.md")) {
		t.Error("plan enregistré alors que tous les modèles ont échoué")
	}
	journal2 := read(filepath.Join(f2.dir(), "journal.log"))
	if !strings.Contains(journal2, "m/bad1") || !strings.Contains(journal2, "m/bad2") {
		t.Errorf("journal sans les essais:\n%s", journal2)
	}
}

func TestDelegateModelNoSessionFallback(t *testing.T) {
	f := newDelegateFixture(t)
	conf := "[repowarden]\n    delegateCommands = go *\n    delegateVerify = echo ok\n    delegateModels = m/no-session, m/good\n"
	if err := os.WriteFile(filepath.Join(f.repo, ".repowarden.conf"), []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	// Code 0 mais aucune session : on replie sur le modèle suivant.
	t.Setenv("FAKE_OPENCODE_NO_SESSION", "m/no-session")
	if code := f.run("12"); code != 0 {
		t.Fatalf("plan sans session : code %d\n%s%s", code, f.out.String(), f.err.String())
	}
	if !strings.Contains(read(filepath.Join(f.dir(), "model")), "m/good") {
		t.Error("repli sur m/good attendu après une sortie sans session")
	}
	journal := read(filepath.Join(f.dir(), "journal.log"))
	if !strings.Contains(journal, "model=m/no-session code=0 session=false") {
		t.Errorf("essai sans session non noté dans le journal:\n%s", journal)
	}
}

func TestDelegateModelForcedAndKeptOnApprove(t *testing.T) {
	f := newDelegateFixture(t)
	conf := "[repowarden]\n    delegateCommands = go *, gofmt *, bash *, *, curl *, /bin/sh -c *\n    delegateVerify = echo verifie && test -f change.txt\n    delegateModels = m/a, m/b, m/c\n"
	if err := os.WriteFile(filepath.Join(f.repo, ".repowarden.conf"), []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	// modèle imposé : hors tourniquet, rotation inchangée
	if code := f.run("12", "--model", "m/forced"); code != 0 {
		t.Fatalf("plan --model : code %d\n%s%s", code, f.out.String(), f.err.String())
	}
	log := f.log("opencode")
	if !strings.Contains(log, "--model m/forced") {
		t.Errorf("modèle imposé absent du log:\n%s", log)
	}
	if isFile(filepath.Join(f.repo, ".git", "repowarden", "delegations", "rotation")) {
		t.Error("rotation modifiée alors que le modèle est imposé")
	}
	if strings.TrimSpace(read(filepath.Join(f.dir(), "model"))) != "m/forced" {
		t.Error("modèle imposé non enregistré")
	}
	// approve : reprend le même modèle
	if code := f.run("12", "--approve"); code != 0 {
		t.Fatalf("approve : code %d\n%s%s", code, f.out.String(), f.err.String())
	}
	log2 := f.log("opencode")
	// les deux appels (plan + approve) doivent porter --model m/forced
	count := strings.Count(log2, "--model m/forced")
	if count < 2 {
		t.Errorf("modèle non repris au approve (occurrences=%d):\n%s", count, log2)
	}
	// status affiche le modèle
	if code := f.run("12", "--status"); code != 0 || !strings.Contains(f.out.String(), "m/forced") {
		t.Errorf("status sans modèle:\n%s", f.out.String())
	}
}

func TestDelegateModelNoFallbackOnApprove(t *testing.T) {
	f := newDelegateFixture(t)
	conf := "[repowarden]\n    delegateCommands = go *\n    delegateVerify = echo ok\n    delegateModels = m/a, m/b\n"
	if err := os.WriteFile(filepath.Join(f.repo, ".repowarden.conf"), []byte(conf), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := f.run("12"); code != 0 {
		t.Fatalf("plan : code %d\n%s%s", code, f.out.String(), f.err.String())
	}
	// échec au second temps : pas de repli, erreur rendue
	t.Setenv("FAKE_OPENCODE_EXIT", "3")
	if code := f.run("12", "--approve"); code != 3 {
		t.Errorf("approve en échec : code %d attendu 3", code)
	}
	// un seul appel d'approve (pas de tentative sur m/b)
	log := f.log("opencode")
	// le log contient le plan (1 appel) + l'approve (1 appel) = 2 lignes "run ..."
	lines := strings.Split(strings.TrimSpace(log), "\n")
	if len(lines) != 2 {
		t.Errorf("repli inattendu au approve, appels=%d:\n%s", len(lines), log)
	}
}

func TestDelegateMissionCommands(t *testing.T) {
	f := newDelegateFixture(t)
	if code := f.run("12"); code != 0 {
		t.Fatalf("plan : code %d\n%s%s", code, f.out.String(), f.err.String())
	}
	mission := read(filepath.Join(f.dir(), "MISSION.md"))
	for _, want := range []string{
		"## Commandes autorisées", "git rm <chemin>", "git rm -r <chemin>",
		"`go *`", "`gofmt *`", "une commande à la fois", "`|`", "`&&`", "`||`", "`;`",
		"ne jamais conclure que le shell est fermé", "vérifications du projet", "recopier dans le compte rendu",
	} {
		if !strings.Contains(mission, want) {
			t.Errorf("mission sans %q :\n%s", want, mission)
		}
	}
	for _, unwanted := range []string{"`bash *`", "`curl *`", "`/bin/sh -c *`"} {
		if strings.Contains(mission, unwanted) {
			t.Errorf("motif dangereux dans la mission : %s", unwanted)
		}
	}
}

func TestDelegateAgentDeleteRules(t *testing.T) {
	f := newDelegateFixture(t)
	if code := f.run("12"); code != 0 {
		t.Fatalf("plan : code %d\n%s%s", code, f.out.String(), f.err.String())
	}
	agent := read(filepath.Join(f.repo, ".git", "repowarden", "delegations", ".opencode", "agents", "repowarden-delegate.md"))
	for _, want := range []string{
		`resource: "git rm *", effect: allow`,
		`resource: "git rm -r *", effect: allow`,
		`resource: "git rm --cached *", effect: deny`,
		`resource: "rm -rf *", effect: deny`,
		"Supprime un fichier suivi avec `git rm",
		// Fidélité du compte rendu : sortie réelle ou « non lancée » avec la commande refusée.
		"sortie réelle", "« non lancée »",
	} {
		if !strings.Contains(agent, want) {
			t.Errorf("modèle d'agent sans %q :\n%s", want, agent)
		}
	}
	allow, deny := strings.Index(agent, `resource: "git rm *", effect: allow`), strings.Index(agent, `resource: "git rm --cached *", effect: deny`)
	if allow < 0 || deny < allow {
		t.Errorf("refus git rm --cached après l'autorisation attendu : allow=%d deny=%d", allow, deny)
	}
}

func TestDelegateBilan(t *testing.T) {
	f := newDelegateFixture(t)
	journal := filepath.Join(f.dir(), "journal.log")
	if err := os.MkdirAll(filepath.Dir(journal), 0o700); err != nil {
		t.Fatal(err)
	}
	event := func(cmd, status string) string {
		return fmt.Sprintf(`{"type":"tool_use","part":{"type":"tool","tool":"shell","state":{"status":%q,"input":{"command":%q}}}}`+"\n", status, cmd)
	}
	data := event("go test ./...", "completed") + event("go vet ./...", "error") +
		event("pwd && ls -la", "error") +
		`{"type":"tool_use","part":{"type":"tool","tool":"read","state":{"status":"completed","input":{"path":"x"}}}}` + "\n"
	if err := os.WriteFile(journal, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	a, err := app.New(app.Options{Dir: f.repo, Getenv: os.Getenv, Out: &f.out, Err: &f.err})
	if err != nil {
		t.Fatal(err)
	}
	delegateBilan(a, newDelegation(filepath.Join(f.repo, ".git"), "12"))
	out := f.out.String() + f.err.String()
	for _, want := range []string{"1 commande(s) réussie(s), 2 refusée(s)", "gofmt *"} {
		if !strings.Contains(out, want) {
			t.Errorf("bilan sans %q :\n%s", want, out)
		}
	}
	if strings.Contains(out, "Commande du projet jamais lancée : go *") {
		t.Errorf("avertissement pour une commande pourtant lancée :\n%s", out)
	}
}

// TestDelegateAgentReadCommands : les commandes de lecture inoffensives (cd, pwd, echo, sed -n) sont permises, et
// sed -n reste refusé avec -i (écriture en place), refus placé après l'autorisation (#641).
func TestDelegateAgentReadCommands(t *testing.T) {
	f := newDelegateFixture(t)
	if code := f.run("12"); code != 0 {
		t.Fatalf("plan : code %d\n%s%s", code, f.out.String(), f.err.String())
	}
	agent := read(filepath.Join(f.repo, ".git", "repowarden", "delegations", ".opencode", "agents", "repowarden-delegate.md"))
	for _, want := range []string{`resource: "pwd", effect: allow`, `resource: "cd *", effect: allow`,
		`resource: "echo *", effect: allow`, `resource: "sed -n *", effect: allow`,
		`resource: "sed -n -i*", effect: deny`, `resource: "sed -n * -i*", effect: deny`} {
		if !strings.Contains(agent, want) {
			t.Errorf("modèle d'agent sans %q", want)
		}
	}
	if allow, deny := strings.Index(agent, `resource: "sed -n *", effect: allow`), strings.Index(agent, `resource: "sed -n -i*", effect: deny`); deny < allow {
		t.Errorf("refus de sed -n -i avant l'autorisation : allow=%d deny=%d", allow, deny)
	}
}

// TestDelegateApproveNote : --note transmet les remarques de relecture avec la validation ; seul, sans --approve,
// il est refusé (#641).
func TestDelegateApproveNote(t *testing.T) {
	f := newDelegateFixture(t)
	if code := f.run("12", "--note", "ne touche pas a x.go"); code != 1 || !strings.Contains(f.err.String(), "--approve") {
		t.Fatalf("--note sans --approve : code %d %q", code, f.err.String())
	}
	if code := f.run("12"); code != 0 {
		t.Fatalf("plan : code %d\n%s%s", code, f.out.String(), f.err.String())
	}
	if code := f.run("12", "--approve", "--note"); code != 1 {
		t.Fatalf("--note sans texte accepté : code %d", code)
	}
	if code := f.run("12", "--approve", "--note", "ne touche pas a x.go, autre PR"); code != 0 {
		t.Fatalf("approve : code %d\n%s%s", code, f.out.String(), f.err.String())
	}
	if log := f.log("opencode"); !strings.Contains(log, "Remarques de relecture du plan") || !strings.Contains(log, "ne touche pas a x.go, autre PR") {
		t.Errorf("remarques non transmises : %q", log)
	}
	// Le compte rendu est écrit à son chemin, sans les remarques : sous Windows, un nom qui les contient bloquait
	// le nettoyage du test (#673)
	reports, _ := filepath.Glob(filepath.Join(f.repo, ".git", "repowarden", "delegations", "12", "*"))
	for _, r := range reports {
		if strings.Contains(filepath.Base(r), "Remarques") {
			t.Errorf("remarques dans un nom de fichier : %s", r)
		}
	}
}
