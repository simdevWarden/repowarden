package commands

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/simdevWarden/repowarden/internal/app"
	"github.com/simdevWarden/repowarden/internal/forge"
	"github.com/simdevWarden/repowarden/internal/version"
)

// migrate : passage de repogarde à repowarden dans le projet courant (bin/migrate, docs/migration-v4.md).
//
//	repowarden migrate           applique la migration dans l'arbre de travail
//	repowarden migrate --pr      sur une branche chore/migration-repowarden-vN : commit, push et PR, ou MR sur
//	                             GitLab (rien si une PR/MR est ouverte)
//	repowarden migrate --hooks   déplace aussi les hooks lefthook résiduels dans .git/hooks-lefthook/
//
// Configuration, workflows (uses: vers le dépôt repowarden et sa version majeure, anciens noms, permissions), puis
// ce qui reste à faire à la main. Relançable : rien n'est fait deux fois. Les réécritures reprennent celles de sed
// -E ligne à ligne, en expressions POSIX (correspondance la plus longue, comme sed).
func migrate(a *app.App, args []string) int {
	if len(args) > 0 && isHelp(args[0]) {
		a.Help(a.UI.Out, "help.migrer")
		return 0
	}
	pr, hooks := false, false
	for _, arg := range args {
		switch arg {
		case "--pr":
			pr = true
		case "--hooks":
			hooks = true
		case "-h", "--help":
			a.Help(a.UI.Err, "help.migrer")
			return 0
		default:
			a.Error("install.unknown_arg", arg)
			return 1
		}
	}
	top := a.Cfg.Toplevel
	if top == "" {
		a.Error("install.not_repo")
		return 1
	}
	if err := os.Chdir(top); err != nil {
		a.UI.Error(err.Error())
		return 1
	}

	major := version.Major(version.Of(a.Root), a.Getenv)
	if major == "" {
		a.Error("mig.unknown_version", a.Root)
		return 1
	}
	if !regexp.MustCompile(`^[1-9][0-9]*$`).MatchString(major) {
		a.Error("mig.no_major", major)
		return 1
	}
	branch := "chore/migration-repowarden-v" + major
	f := forge.Detect(a.Getenv, a.Cfg.Get, a.Cfg.GetLocal, top)

	if pr {
		if f.Name == "gitlab" {
			if f.GitLab(a.Getenv) == nil {
				a.Error("bot.gl_no_token")
				return 1
			}
		} else if !a.GhPresent() {
			return 1
		}
		if out, _ := git("", "status", "--porcelain"); strings.TrimSpace(out) != "" {
			a.Error("mig.dirty")
			return 1
		}
		if migrationPROpen(a, f, branch) {
			a.Info("mig.pr_open", branch)
			return 0
		}
		if code := gitRun(a, "switch", "-q", "-c", branch); code != 0 {
			return code
		}
	}

	done := 0
	did := func(key string, args ...string) { done++; a.Ok(key, args...) }

	// 1. Configuration du projet
	if isFile(".repogarde.conf") {
		if exists(".repowarden.conf") {
			a.UI.Attention(a.T("mig.both", ".repogarde.conf", ".repowarden.conf"))
		} else {
			move(".repogarde.conf", ".repowarden.conf")
			version := regexp.MustCompilePOSIX(`^([[:space:]]*version[[:space:]]*=[[:space:]]*).*`)
			rewrite(".repowarden.conf", func(l string) (string, bool) {
				l = strings.ReplaceAll(l, "repogarde", "repowarden")
				return version.ReplaceAllString(l, "${1}"+major), true
			})
			did("mig.conf")
		}
	}
	if isDir(".repogarde") {
		if exists(".repowarden") {
			a.UI.Attention(a.T("mig.both", ".repogarde/", ".repowarden/"))
		} else {
			move(".repogarde", ".repowarden")
			did("mig.dir")
		}
	}

	// 2. Workflows : uses: vers l'ancien dépôt (toute référence : tag, branche d'essai) ; entrée retirée (version
	// désormais fixée par uses:) ; anciens noms ; tickets.yml de la v4 : création de branches (contents: write)
	uses := regexp.MustCompilePOSIX(`(uses:[[:space:]]*)[A-Za-z0-9_.-]+/repogarde((/[^@[:space:]]+)?)@[^[:space:]]+`)
	refLine := regexp.MustCompilePOSIX(`^[[:space:]]*repogarde-ref:`)
	secretRef := regexp.MustCompile(`(secrets|vars)\.REPOGARDE_[A-Z0-9_]+`)
	ticketsPerm := regexp.MustCompilePOSIX(`^[[:space:]]*permissions:[[:space:]]*\{[^}]*issues:`)
	openBrace := regexp.MustCompilePOSIX(`\{[[:space:]]*`)
	secrets := ""
	for _, wf := range workflows() {
		data, err := os.ReadFile(wf)
		if err != nil || !strings.Contains(strings.ToLower(string(data)), "repogarde") {
			continue
		}
		names := map[string]bool{}
		for _, m := range secretRef.FindAllString(string(data), -1) {
			names[m] = true
		}
		for _, n := range sortedKeys(names) {
			secrets += " " + strings.Replace(n, "REPOGARDE_", "REPOWARDEN_", 1)
		}
		changed := rewrite(wf, func(l string) (string, bool) {
			if loc := uses.FindStringSubmatchIndex(l); loc != nil {
				l = l[:loc[0]] + string(uses.ExpandString(nil, "${1}simdevWarden/repowarden${2}@v"+major, l, loc)) + l[loc[1]:]
			}
			if refLine.MatchString(l) {
				return "", false
			}
			l = strings.ReplaceAll(l, "SimBienvenueHoulBoumi/repogarde", "simdevWarden/repowarden")
			l = strings.ReplaceAll(l, "repogarde", "repowarden")
			return strings.ReplaceAll(l, "REPOGARDE_", "REPOWARDEN_"), true
		})
		// permissions du job (pas celles du workflow, souvent « {} »)
		if fileContains(wf, "repowarden/.github/workflows/tickets.yml") {
			if rewrite(wf, func(l string) (string, bool) {
				if ticketsPerm.MatchString(l) && !strings.Contains(l, "contents:") {
					l = replaceFirst(openBrace, l, "{ contents: write, ")
				}
				return l, true
			}) {
				changed = true
			}
		}
		if changed {
			did("mig.workflow", wf)
		}
	}
	if isFile(".github/workflows/repogarde.yml") && !exists(".github/workflows/repowarden.yml") {
		move(".github/workflows/repogarde.yml", ".github/workflows/repowarden.yml")
		did("mig.renamed", ".github/workflows/repogarde.yml", ".github/workflows/repowarden.yml")
	}

	// Releases : notes introduites par les tickets livrés, lisibles sur un dépôt privé seulement avec issues: read
	releasePerm := regexp.MustCompilePOSIX(`^[[:space:]]*permissions:[[:space:]]*\{[^}]*pull-requests:[^}]*\}`)
	closing := regexp.MustCompilePOSIX(`[[:space:]]*\}[[:space:]]*$`)
	for _, wf := range workflows() {
		if !fileContains(wf, "repowarden/.github/workflows/release-auto.yml") {
			continue
		}
		if rewrite(wf, func(l string) (string, bool) {
			if releasePerm.MatchString(l) && !strings.Contains(l, "issues:") {
				l = replaceFirst(closing, l, ", issues: read }")
			}
			return l, true
		}) {
			did("mig.release_issues", wf)
		}
	}

	// Suivi des tickets d'une version antérieure : sans l'événement push, le premier push d'une branche de ticket
	// n'ouvre pas la PR brouillon préremplie. Section on: remplacée par celle du modèle, le reste gardé.
	pushEvent := regexp.MustCompile(`(?m)^  push:`)
	for _, wf := range workflows() {
		data, err := os.ReadFile(wf)
		if err != nil || !isFile(wf) || !bytes.Contains(data, []byte("repowarden/.github/workflows/tickets.yml")) || pushEvent.Match(data) {
			continue
		}
		_ = os.WriteFile(wf, []byte(ticketsOnBlock(string(data))), fileMode(wf))
		did("mig.tickets_events", wf)
		a.Info("mig.tickets_labels")
	}

	// 3. Hooks lefthook résiduels (lefthook n'est plus pris en charge)
	common, _ := git("", "rev-parse", "--git-common-dir")
	hooksDir := strings.TrimSpace(common) + "/hooks"
	residual := ""
	entries, _ := filepath.Glob(hooksDir + "/*")
	sort.Strings(entries)
	for _, h := range entries {
		if isFile(h) && !strings.HasSuffix(h, ".sample") && fileContains(h, "lefthook") {
			residual += " " + filepath.Base(h)
		}
	}
	if residual != "" {
		if hooks {
			_ = os.MkdirAll(hooksDir+"-lefthook", 0o755)
			for _, h := range strings.Fields(residual) {
				_ = os.Rename(filepath.Join(hooksDir, h), filepath.Join(hooksDir+"-lefthook", h))
			}
			a.Ok("mig.hooks_moved", residual, hooksDir+"-lefthook/")
		} else {
			a.UI.Attention(a.T("mig.hooks_left", residual))
		}
	}
	for _, c := range []string{"lefthook.yml", "lefthook.yaml", ".lefthook.yml", ".lefthook.yaml"} {
		if isFile(c) {
			a.UI.Attention(a.T("mig.lefthook_conf", c))
		}
	}

	// 4. À faire à la main
	if secrets != "" {
		a.UI.Attention(a.T("mig.secrets", secrets))
	}
	if out, _ := git("", "grep", "-il", "repogarde", "--", ".", ":!CHANGELOG.md"); strings.TrimSpace(out) != "" {
		a.Info("mig.remaining", strings.ReplaceAll(out, "\n", " "))
	}

	if done == 0 {
		a.Ok("mig.nothing")
		if pr {
			_ = gitRun(a, "switch", "-q", "-")
			_ = gitRun(a, "branch", "-q", "-D", branch)
		}
		return 0
	}
	a.Info("mig.next")
	if !pr {
		return 0
	}
	if code := gitRun(a, "add", "-A"); code != 0 {
		return code
	}
	subject, body := a.T("mig.commit_subject", major), a.T("mig.commit_body")
	if code := runScript(a, filepath.Join(a.Root, "bin", "commit"), "-m", subject, "--type", "chore", "--scope", "migration", "--body", body); code != 0 {
		return code
	}
	if code := gitRun(a, "push", "-q", "-u", "origin", branch); code != 0 {
		return code
	}
	description := a.T("mig.pr_body") + "\n\n" + a.T("mig.pr_after")
	title := "chore(migration): " + subject
	if f.Name == "gitlab" {
		if err := f.GitLab(a.Getenv).CreateMergeRequest(f.Project, branch, title, description); err != nil {
			a.UI.Error(err.Error())
			return 1
		}
	} else if code := a.Gh.RunQuietOut("pr", "create", "--head", branch, "--title", title, "--body", description); code != 0 {
		return code
	}
	a.Ok("mig.pr_created", branch)
	return 0
}

// migrationPROpen : PR (GitHub) ou MR (GitLab) de migration déjà ouverte depuis branch ? Une erreur de lecture vaut
// non (la création échouera et le dira).
func migrationPROpen(a *app.App, f forge.Forge, branch string) bool {
	if f.Name == "gitlab" {
		open, err := f.GitLab(a.Getenv).OpenMergeRequest(f.Project, branch)
		return err == nil && open
	}
	out, _ := a.Gh.OutputQuiet("pr", "list", "--head", branch, "--state", "open", "--json", "number", "--jq", ".[].number")
	return strings.TrimSpace(out) != ""
}

// ticketsOnBlock remplace la section on: par celle du modèle de suivi des tickets (awk de bin/migrate) : de la ligne
// on: jusqu'à la ligne suivante qui commence par autre chose qu'une espace ou un #.
func ticketsOnBlock(s string) string {
	block := []string{"on:",
		"  pull_request:", // not pull_request_target: blocked by default in public repos since 2026-12-02 (#645)
		"    types: [opened, reopened, edited, synchronize, ready_for_review, converted_to_draft, closed]",
		"  pull_request_review:",
		"    types: [submitted]",
		"  issues:",
		"    types: [opened, labeled, assigned, closed]",
		"  push:",
		"    branches-ignore: [main, master, develop]"}
	lines, trailing := splitLines(s)
	var out []string
	in := false
	for _, l := range lines {
		if strings.HasPrefix(l, "on:") {
			out = append(out, block...)
			in = true
			continue
		}
		if in && l != "" && l[0] != ' ' && l[0] != '#' {
			in = false
		}
		if !in {
			out = append(out, l)
		}
	}
	// awk écrit toujours une fin de ligne
	_ = trailing
	return strings.Join(out, "\n") + "\n"
}

// rewrite applique fn à chaque ligne (keep=false : ligne supprimée) et réécrit le fichier s'il a changé ; vrai si
// changé (reecrire de bin/migrate : sed sans -i, comparé avant d'écrire).
func rewrite(path string, fn func(string) (string, bool)) bool {
	if !isFile(path) {
		return false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	lines, trailing := splitLines(string(data))
	var out []string
	for _, l := range lines {
		if nl, keep := fn(l); keep {
			out = append(out, nl)
		}
	}
	result := strings.Join(out, "\n")
	if trailing && len(out) > 0 {
		result += "\n"
	}
	if result == string(data) {
		return false
	}
	return os.WriteFile(path, []byte(result), fileMode(path)) == nil
}

// splitLines : lignes du texte, et s'il finit par une fin de ligne.
func splitLines(s string) ([]string, bool) {
	if s == "" {
		return nil, false
	}
	trailing := strings.HasSuffix(s, "\n")
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n"), trailing
}

func replaceFirst(re *regexp.Regexp, s, repl string) string {
	loc := re.FindStringIndex(s)
	if loc == nil {
		return s
	}
	return s[:loc[0]] + repl + s[loc[1]:]
}

// workflows : .github/workflows/*.yml puis *.yaml, triés comme le développement des motifs de bash.
func workflows() []string {
	var all []string
	for _, ext := range []string{"yml", "yaml"} {
		m, _ := filepath.Glob(".github/workflows/*." + ext)
		sort.Strings(m)
		for _, f := range m {
			if isFile(f) {
				all = append(all, filepath.ToSlash(f))
			}
		}
	}
	return all
}

// move : git mv, sinon déplacement simple (fichier non suivi).
func move(from, to string) {
	if _, err := git("", "mv", from, to); err != nil {
		_ = os.Rename(from, to)
	}
}

func gitRun(a *app.App, args ...string) int {
	cmd := exec.Command("git", args...)
	cmd.Stdout, cmd.Stderr = a.UI.Out, a.UI.Err
	return exitCode(cmd.Run())
}

// runScript lance un script bash de l'installation (assistant de commit…), sorties transmises.
func runScript(a *app.App, path string, args ...string) int {
	bash, err := exec.LookPath("bash")
	if err != nil {
		a.UI.Error("bash introuvable")
		return 1
	}
	cmd := exec.Command(bash, append([]string{path}, args...)...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, a.UI.Out, a.UI.Err
	return exitCode(cmd.Run())
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	if e, ok := err.(*exec.ExitError); ok {
		return e.ExitCode()
	}
	return 1
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

// isFile : fichier ordinaire, jamais un lien symbolique (Lstat) : un workflow remplacé par un lien ne doit pas faire
// lire ni réécrire un fichier hors du dépôt.
func isFile(p string) bool { st, err := os.Lstat(p); return err == nil && st.Mode().IsRegular() }

func isDir(p string) bool { st, err := os.Stat(p); return err == nil && st.IsDir() }

func fileContains(p, s string) bool {
	data, err := os.ReadFile(p)
	return err == nil && bytes.Contains(data, []byte(s))
}

func fileMode(p string) os.FileMode {
	if st, err := os.Stat(p); err == nil {
		return st.Mode().Perm()
	}
	return 0o644
}

func sortedKeys(m map[string]bool) []string {
	var k []string
	for x := range m {
		k = append(k, x)
	}
	sort.Strings(k)
	return k
}
