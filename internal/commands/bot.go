package commands

import (
	"bytes"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/simdevWarden/repowarden/internal/app"
	"github.com/simdevWarden/repowarden/internal/gitlab"
)

// Bot d'organisation (bin/bot, ticket #627 ; GitLab : ticket #626). Un projet est adopté s'il a un .repowarden.conf ;
// sa clé bot y décide : auto (défaut : protection appliquée, PR de migration), pr (PR seulement), off (ignoré).
//
//	repowarden bot [--forge github|gitlab] [--repo o/r]… [--group g] [--dry-run] [--rapport FICHIER]
//	repowarden bot report [--forge github|gitlab] FICHIER
//	repowarden bot init
//
// GitHub : GH_TOKEN, jeton d'installation de l'App du bot. GitLab : REPOWARDEN_GITLAB_HOST (défaut gitlab.com) et
// REPOWARDEN_GITLAB_TOKEN (portée api, Maintainer des projets tenus). proteger et migrer restent les scripts bash
// de l'installation jusqu'à leur portage.

const botReportTitle = "Rapport du bot repowarden"

const botWorkflow = `# Bot repowarden : chaque nuit, tient à jour les projets où son App est
# installée (protection, PR de migration) ; rapport dans l'issue « Rapport du
# bot repowarden ». Identifiants : repowarden app init --bot.
name: bot

on:
  schedule:
    - cron: "17 3 * * *"
  workflow_dispatch:
    inputs:
      dry-run:
        description: Voir ce qui serait fait, sans rien modifier
        type: boolean
        default: false

# Un passage à la fois
concurrency:
  group: bot
  cancel-in-progress: false

permissions: {}

jobs:
  bot:
    uses: simdevWarden/repowarden/.github/workflows/bot.yml@v4
    permissions: { contents: read, issues: write }
    with:
      app-client-id: ${{ vars.REPOWARDEN_BOT_CLIENT_ID }}
      dry-run: ${{ inputs.dry-run || false }}
    secrets:
      app-key: ${{ secrets.REPOWARDEN_BOT_KEY }}
`

// botForge : accès à la forge du passage ou du rapport.
type botForge struct {
	name string // github ou gitlab
	gl   *gitlab.Client
	host string
}

func botCmd(a *app.App, args []string) int {
	sub := ""
	if len(args) > 0 {
		sub = args[0]
	}
	if sub == "rapport" {
		a.UI.Attention(a.T("cli.deprecated_name", "bot rapport", "bot report"))
		sub = "report"
	}
	switch sub {
	case "-h", "--help":
		a.Help(a.UI.Out, "help.bot")
		return 0
	case "init":
		if !a.GhPresent() {
			return 1
		}
		return botInit(a)
	case "report":
		return botReport(a, args[1:])
	}
	return botRun(a, args)
}

// chooseForge : --forge ; gitlab demande son jeton et impose la forge aux scripts appelés (migrer).
func chooseForge(a *app.App, name string) (*botForge, bool) {
	switch name {
	case "github":
		return &botForge{name: "github"}, true
	case "gitlab":
		token := a.Getenv("REPOWARDEN_GITLAB_TOKEN")
		if token == "" {
			a.Error("bot.gl_no_token")
			return nil, false
		}
		host := a.Getenv("REPOWARDEN_GITLAB_HOST")
		if host == "" {
			host = "gitlab.com"
		}
		scheme := "https"
		if a.Getenv("REPOWARDEN_GITLAB_INSECURE_HTTP") == "1" {
			scheme = "http"
		}
		_ = os.Setenv("REPOWARDEN_FORGE", "gitlab")
		return &botForge{name: "gitlab", host: host, gl: &gitlab.Client{
			Base: scheme + "://" + host + "/api/v4", Token: token, HTTP: &http.Client{Timeout: 60 * time.Second},
		}}, true
	}
	a.Error("bot.forge_invalid", name)
	return nil, false
}

func botInit(a *app.App) int {
	if a.Cfg.Toplevel == "" {
		a.Error("install.not_repo")
		return 1
	}
	rel := ".github/workflows/bot.yml"
	f := filepath.Join(a.Cfg.Toplevel, filepath.FromSlash(rel))
	if _, err := os.Stat(f); err == nil {
		a.UI.Attention(a.T("bot.init_exists", rel))
		return 0
	}
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		a.UI.Error(err.Error())
		return 1
	}
	if err := os.WriteFile(f, []byte(botWorkflow), 0o644); err != nil {
		a.UI.Error(err.Error())
		return 1
	}
	a.Ok("bot.init_done", rel)
	a.UI.Dim(a.T("bot.init_next"))
	return 0
}

func botReport(a *app.App, args []string) int {
	if len(args) > 0 && isFlagHelp(args[0]) {
		a.Help(a.UI.Out, "help.bot")
		return 0
	}
	forge := &botForge{name: "github"}
	if len(args) > 0 && args[0] == "--forge" {
		if len(args) < 2 {
			return missing(a, "--forge attend github ou gitlab")
		}
		var ok bool
		if forge, ok = chooseForge(a, args[1]); !ok {
			return 1
		}
		args = args[2:]
	}
	if len(args) == 0 || args[0] == "" {
		return missing(a, "repowarden bot rapport FICHIER")
	}
	file := args[0]
	body, err := os.ReadFile(file)
	if err != nil {
		a.Error("bot.no_report", file)
		return 1
	}
	if forge.name == "gitlab" {
		project := a.Getenv("REPOWARDEN_BOT_REPORT_PROJECT")
		if project == "" {
			a.Error("bot.gl_no_report_project")
			return 1
		}
		iid, err := forge.gl.Report(project, botReportTitle, body)
		if err != nil {
			a.UI.Error(err.Error())
			return 1
		}
		if iid > 0 {
			a.Ok("bot.report_updated", strconv.Itoa(iid))
		} else {
			a.Ok("bot.report_created")
		}
		return 0
	}
	if !a.GhPresent() {
		return 1
	}
	out, code := a.Gh.Output("issue", "list", "--state", "open", "--search", `"`+botReportTitle+`" in:title`,
		"--json", "number,title", "--jq", `.[] | select(.title == "`+botReportTitle+`") | .number`)
	if code != 0 {
		return code
	}
	if n := strings.TrimSpace(strings.SplitN(out, "\n", 2)[0]); n != "" {
		if code := a.Gh.RunQuietOut("issue", "edit", n, "--body-file", file); code != 0 {
			return code
		}
		a.Ok("bot.report_updated", n)
		return 0
	}
	if code := a.Gh.RunQuietOut("issue", "create", "--title", botReportTitle, "--body-file", file); code != 0 {
		return code
	}
	a.Ok("bot.report_created")
	return 0
}

// botRepo : dépôt ou projet du passage (branche par défaut : GitLab seulement).
type botRepo struct{ name, branch string }

// botRun : passage sur chaque projet adopté, puis rapport (stdout, --rapport, résumé de la CI).
func botRun(a *app.App, args []string) int {
	forge := &botForge{name: "github"}
	var repos []string
	group, report, dryRun := "", "", false
	for i := 0; i < len(args); i++ {
		next := func(msg string) (string, bool) {
			if i+1 >= len(args) || args[i+1] == "" {
				missing(a, msg)
				return "", false
			}
			i++
			return args[i], true
		}
		var ok bool
		switch args[i] {
		case "--forge":
			var name string
			if name, ok = next("--forge attend github ou gitlab"); !ok {
				return 1
			}
			if forge, ok = chooseForge(a, name); !ok {
				return 1
			}
		case "--group":
			if group, ok = next("--group attend un groupe GitLab"); !ok {
				return 1
			}
		case "--repo":
			var r string
			if r, ok = next("--repo attend propriétaire/nom"); !ok {
				return 1
			}
			repos = append(repos, r)
		case "--rapport":
			if report, ok = next("--rapport attend un fichier"); !ok {
				return 1
			}
		case "--dry-run":
			dryRun = true
		default:
			a.Error("install.unknown_arg", args[i])
			return 1
		}
	}

	list, code := botRepos(a, forge, repos, group)
	if code != 0 {
		return code
	}
	work, err := os.MkdirTemp("", "repowarden-bot-")
	if err != nil {
		a.UI.Error(err.Error())
		return 1
	}
	defer os.RemoveAll(work)

	gitURL := a.Getenv("REPOWARDEN_BOT_GIT")
	helper := "!gh auth git-credential"
	if forge.name == "gitlab" {
		if gitURL == "" {
			gitURL = "https://" + forge.host
		}
		// Jeton lu dans l'environnement au moment du clone et du push : jamais écrit dans la configuration ni affiché
		helper = `!f() { echo username=oauth2; echo "password=$REPOWARDEN_GITLAB_TOKEN"; }; f`
	} else if gitURL == "" {
		gitURL = "https://github.com"
	}
	name := a.Getenv("REPOWARDEN_BOT_NAME")
	if name == "" {
		name = "repowarden-bot"
	}
	email := botEmail(a, forge, name)
	bin := a.Getenv("REPOWARDEN_BIN")
	if bin == "" {
		bin = filepath.Join(a.Root, "bin")
	}

	rows := "| " + a.T("bot.col_repo") + " | " + a.T("bot.col_mode") + " | " + a.T("bot.col_protection") + " | " +
		a.T("bot.col_migration") + " |\n|---|---|---|---|"
	row := func(cols ...string) { rows += "\n| `" + cols[0] + "` | " + strings.Join(cols[1:], " | ") + " |" }
	migNothing := a.T("mig.nothing")
	migOpen, _, _ := strings.Cut(a.T("mig.pr_open", ""), "(")
	errs := 0

	for _, r := range list {
		a.Step("bot.repo", r.name)
		conf := filepath.Join(work, strings.ReplaceAll(r.name, "/", "_")+".conf")
		if !botReadConf(a, forge, r, conf) {
			msg := a.T("bot.not_adopted")
			a.UI.Info(msg)
			row(r.name, "—", msg, "—")
			continue
		}
		mode := botMode(conf)
		switch mode {
		case "off":
			msg := a.T("bot.ignored")
			a.UI.Info(msg)
			row(r.name, "off", msg, "—")
			continue
		case "auto", "pr":
		default:
			msg := a.T("bot.mode_invalid", mode)
			a.UI.Error(msg)
			row(r.name, "`"+mode+"`", "✖ "+msg, "—")
			errs++
			continue
		}

		clone := filepath.Join(work, strings.ReplaceAll(r.name, "/", "_"))
		if out, err := git("", "clone", "-q", "--depth", "1", "-c", "credential.helper=", "-c", "credential.helper="+helper,
			gitURL+"/"+r.name+".git", clone); err != nil {
			last := lastError(out)
			a.Error("bot.clone_failed", last)
			row(r.name, mode, "✖ "+last, "—")
			errs++
			continue
		}
		_, _ = git(clone, "config", "user.name", name)
		_, _ = git(clone, "config", "user.email", email)

		// Protection : vérifiée, appliquée seulement en auto (hors --dry-run)
		var protection string
		if forge.name == "gitlab" {
			upToDate, err := forge.gl.ProtectionUpToDate(r.name, r.branch)
			switch {
			case err == nil && upToDate:
				protection = a.T("bot.prot_ok")
			case err == nil && (mode == "pr" || dryRun):
				protection = a.T("bot.gl_prot_stale")
			case err == nil:
				err = forge.gl.Protect(r.name, r.branch)
				if err == nil {
					protection = a.T("bot.prot_applied")
				}
			}
			if err != nil {
				protection = a.T("bot.error", escapePipes(err.Error()))
				errs++
			}
		} else {
			checks := botChecks(a, r.name, conf)
			if _, err := script(clone, filepath.Join(bin, "protect"), "--repo", r.name, "--checks", checks, "--verifier"); err == nil {
				protection = a.T("bot.prot_ok")
			} else if mode == "pr" || dryRun {
				protection = a.T("bot.prot_stale")
			} else if out, err := script(clone, filepath.Join(bin, "protect"), "--repo", r.name, "--checks", checks); err == nil {
				protection = a.T("bot.prot_applied")
			} else {
				protection = a.T("bot.error", lastError(out))
				errs++
			}
		}
		a.UI.Info(protection)

		// Migration : par PR seulement (dans le clone jetable en --dry-run)
		migArgs := []string{"--pr"}
		if dryRun {
			migArgs = nil
		}
		var migration string
		out, err := script(clone, filepath.Join(bin, "migrate"), migArgs...)
		switch {
		case err != nil:
			migration = a.T("bot.error", lastError(out))
			errs++
		case strings.Contains(out, migNothing):
			migration = a.T("bot.mig_none")
		case strings.Contains(out, migOpen):
			migration = a.T("bot.mig_open")
		case dryRun:
			migration = a.T("bot.mig_todo")
		default:
			migration = a.T("bot.mig_pr")
		}
		a.UI.Info(migration)
		row(r.name, mode, protection, migration)
	}

	head := a.T("bot.report_head", time.Now().UTC().Format("2006-01-02 15:04")+" UTC")
	if dryRun {
		head += " " + a.T("bot.report_dry")
	}
	text := "## " + botReportTitle + "\n\n" + head + "\n\n" + rows
	_, _ = a.UI.Out.Write([]byte("\n" + text + "\n"))
	if report != "" {
		if err := os.WriteFile(report, []byte(text+"\n"), 0o644); err != nil {
			a.UI.Error(err.Error())
			return 1
		}
	}
	if summary := a.Getenv("GITHUB_STEP_SUMMARY"); summary != "" {
		if f, err := os.OpenFile(summary, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
			_, _ = f.WriteString(text + "\n")
			_ = f.Close()
		}
	}
	if errs > 0 {
		a.Error("bot.failed", strconv.Itoa(errs))
		return 1
	}
	return 0
}

// botRepos : dépôts du passage. GitHub : --repo, sinon ceux de l'installation de l'App (archivés exclus) ;
// GitLab : --repo (branche par défaut lue), sinon les projets du groupe ou du jeton.
func botRepos(a *app.App, forge *botForge, repos []string, group string) ([]botRepo, int) {
	var list []botRepo
	if forge.name == "gitlab" {
		if len(repos) > 0 {
			for _, r := range repos {
				p, err := forge.gl.Project(r)
				if err != nil {
					a.Error("bot.gl_project_unreadable", r)
					return nil, 1
				}
				list = append(list, botRepo{r, p.DefaultBranch})
			}
			return list, 0
		}
		projects, err := forge.gl.Projects(group)
		if err != nil {
			a.Error("bot.gl_list_failed")
			a.UI.Error(err.Error())
			return nil, 1
		}
		for _, p := range projects {
			list = append(list, botRepo{p.Path, p.DefaultBranch})
		}
		return list, 0
	}
	if !a.GhPresent() {
		return nil, 1
	}
	if len(repos) == 0 {
		out, code := a.Gh.Output("api", "installation/repositories", "--paginate",
			"--jq", ".repositories[] | select(.archived | not) | .full_name")
		if code != 0 {
			return nil, code
		}
		repos = strings.Fields(out)
	}
	for _, r := range repos {
		list = append(list, botRepo{name: r})
	}
	return list, 0
}

// botEmail : REPOWARDEN_BOT_EMAIL, sinon <id>+<slug>[bot]@users.noreply.github.com (seule forme que GitHub
// rattache à l'App ; slug tiré du nom, un jeton d'installation ne pouvant pas lire /app), repli signalé ; GitLab :
// adresse sans boîte de l'instance.
func botEmail(a *app.App, forge *botForge, name string) string {
	if e := a.Getenv("REPOWARDEN_BOT_EMAIL"); e != "" {
		return e
	}
	if forge.name == "gitlab" {
		return "repowarden-bot@noreply." + forge.host
	}
	slug := strings.TrimSuffix(name, "[bot]")
	out, code := a.Gh.OutputQuiet("api", "users/"+slug+"[bot]", "--jq", ".id")
	id := strings.TrimSpace(out)
	if code != 0 || !digits.MatchString(id) {
		fallback := "repowarden-bot@users.noreply.github.com"
		a.UI.Attention(a.T("bot.email_fallback", slug+"[bot]", fallback))
		return fallback
	}
	return id + "+" + slug + "[bot]@users.noreply.github.com"
}

var digits = regexp.MustCompile(`^[0-9]+$`)

// botReadConf écrit la configuration du dépôt dans conf (.repowarden.conf, sinon l'ancien .repogarde.conf, section
// renommée) ; faux si le dépôt n'en a pas.
func botReadConf(a *app.App, forge *botForge, r botRepo, conf string) bool {
	var data []byte
	for _, f := range []string{".repowarden.conf", ".repogarde.conf"} {
		if forge.name == "gitlab" {
			d, found, err := forge.gl.RawFile(r.name, f, r.branch)
			if err == nil && found {
				data = d
				break
			}
			continue
		}
		out, code := a.Gh.OutputQuiet("api", "-H", "Accept: application/vnd.github.raw", "repos/"+r.name+"/contents/"+f)
		if code == 0 {
			data = []byte(out)
			break
		}
	}
	if data == nil {
		return false
	}
	data = regexp.MustCompile(`(?m)^\[repogarde\]`).ReplaceAll(data, []byte("[repowarden]"))
	return os.WriteFile(conf, data, 0o600) == nil
}

func botMode(conf string) string {
	out, err := git("", "config", "-f", conf, "repowarden.bot")
	if err != nil {
		return "auto"
	}
	return strings.TrimSpace(out)
}

// botChecks : vérifications exigées : requiredChecks du projet, sinon celles du ruleset repowarden en ligne (jamais
// retirées), sinon repowarden.
func botChecks(a *app.App, repo, conf string) string {
	if out, err := git("", "config", "-f", conf, "repowarden.requiredChecks"); err == nil && strings.TrimSpace(out) != "" {
		return strings.TrimSpace(out)
	}
	out, code := a.Gh.OutputQuiet("api", "repos/"+repo+"/rulesets", "--jq", `.[] | select(.name == "repowarden") | .id`)
	if id := strings.TrimSpace(out); code == 0 && id != "" {
		checks, code := a.Gh.OutputQuiet("api", "repos/"+repo+"/rulesets/"+id,
			"--jq", `[.rules[] | select(.type == "required_status_checks") | .parameters.required_status_checks[].context] | join(",")`)
		if c := strings.TrimSpace(checks); code == 0 && c != "" {
			return c
		}
	}
	return "repowarden"
}

// lastError : dernière ligne d'erreur d'une sortie (✖ …), sinon sa dernière ligne ; | échappé pour le tableau.
func lastError(out string) string {
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	last := ""
	for _, l := range lines {
		if i := strings.Index(l, "✖"); i >= 0 {
			last = strings.TrimLeft(l[i+len("✖"):], " ")
		}
	}
	if last == "" && len(lines) > 0 {
		last = lines[len(lines)-1]
	}
	return escapePipes(last)
}

func escapePipes(s string) string { return strings.ReplaceAll(s, "|", `\|`) }

// git lance git dans dir (vide : dossier courant) ; sortie standard et erreurs réunies.
func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	return out.String(), err
}

// script lance un script bash de l'installation (proteger, migrer) dans dir ; sortie et erreurs réunies.
func script(dir, path string, args ...string) (string, error) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		return "bash introuvable", errors.New("bash introuvable")
	}
	cmd := exec.Command(bash, append([]string{path}, args...)...)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err = cmd.Run()
	return out.String(), err
}
