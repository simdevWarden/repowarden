package commands

import (
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/simdevWarden/repowarden/internal/app"
)

// prLabel : repowarden pr label <n> <label> [--remove] (bin/pr-label).
func prLabel(a *app.App, args []string) int {
	return label(a, args, labelSpec{help: "help.pr", ready: a.GhPresent, kind: "pr", keys: "pr.label"})
}

// ticketLabel : repowarden ticket label <n> <label> [--remove] (bin/ticket-label).
func ticketLabel(a *app.App, args []string) int {
	return label(a, args, labelSpec{help: "help.ticket", ready: a.GhReady, kind: "issue", keys: "tk.label"})
}

type labelSpec struct {
	help  string
	ready func() bool
	kind  string // pr ou issue (gh pr edit, gh issue edit)
	keys  string // préfixe des messages
}

func label(a *app.App, args []string, s labelSpec) int {
	if len(args) > 0 && isFlagHelp(args[0]) {
		a.Help(a.UI.Out, s.help)
		return 0
	}
	if len(args) < 2 {
		a.Help(a.UI.Err, s.help)
		return 1
	}
	if !s.ready() {
		return 1
	}
	n, name, remove := args[0], args[1], false
	for _, arg := range args[2:] {
		if arg != "--remove" {
			a.Error("install.unknown_arg", arg)
			return 1
		}
		remove = true
	}
	verb, flag := "adding", "--add-label"
	done := "added"
	if remove {
		verb, flag, done = "removing", "--remove-label", "removed"
	}
	a.Step(s.keys+"."+verb, name, n)
	if code := a.Gh.Run(s.kind, "edit", n, flag, name); code != 0 {
		return code
	}
	a.Ok(s.keys+"."+done, name, n)
	return 0
}

// ticketComment : repowarden ticket comment <n> "<texte>" (bin/ticket-comment).
func ticketComment(a *app.App, args []string) int {
	if len(args) > 0 && isFlagHelp(args[0]) {
		a.Help(a.UI.Out, "help.ticket")
		return 0
	}
	if len(args) < 2 {
		a.Help(a.UI.Err, "help.ticket")
		return 1
	}
	if !a.GhReady() {
		return 1
	}
	n := args[0]
	a.Step("tk.comment.adding", n)
	if code := a.Gh.Run("issue", "comment", n, "--body", args[1]); code != 0 {
		return code
	}
	a.Ok("tk.comment.added", n)
	return 0
}

// prChecks : repowarden pr checks <n> (bin/pr-checks). Le verdict se calcule sur les lignes de gh pr checks, pas sur
// son code ; sans ligne, un code non nul est une vraie erreur (PR introuvable…), déjà expliquée par gh.
func prChecks(a *app.App, args []string) int {
	if len(args) != 1 {
		a.Help(a.UI.Err, "help.pr")
		return 1
	}
	if isFlagHelp(args[0]) {
		a.Help(a.UI.Out, "help.pr")
		return 0
	}
	if !a.GhPresent() {
		return 1
	}
	n := strings.TrimPrefix(args[0], "#")
	a.Step("pr.checks.checking", n)
	out, code := a.Gh.Output("pr", "checks", n, "--json", "name,bucket,link", "-q", ".[] | [.bucket, .name, .link] | @tsv")
	if strings.TrimSpace(out) == "" {
		if code == 0 {
			a.Info("pr.checks.none", n)
		}
		return code
	}
	passed, failed, pending := 0, 0, 0
	for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
		f := strings.SplitN(line, "\t", 3)
		for len(f) < 3 {
			f = append(f, "")
		}
		switch f[0] {
		case "pass", "skipping":
			passed++
		case "fail", "cancel":
			failed++
			a.Error("pr.checks.failed", f[1], f[2])
		case "pending":
			pending++
			a.Info("pr.checks.pending", f[1])
		}
	}
	counts := []string{n, strconv.Itoa(passed), strconv.Itoa(failed), strconv.Itoa(pending)}
	switch {
	case failed > 0:
		a.Error("pr.checks.verdict", counts...)
		return 1
	case pending > 0:
		a.Info("pr.checks.verdict", counts...)
	default:
		a.Ok("pr.checks.green", n)
	}
	return 0
}

var (
	prNumber   = regexp.MustCompile(`^[0-9]+$`)
	ticketLine = regexp.MustCompile(`(?m)^Ticket : #[0-9]+`)
)

// prBody : repowarden pr body <n> (--file <fichier> | --text "<texte>") [--dry-run] (bin/pr-body). Remplace la
// description d'une PR ouverte ; la cible est lue et affichée avant toute écriture (garde-fou contre une PR
// périmée ou fusionnée) ; la ligne « Ticket : #N » de l'ancienne description est reprise si le texte n'en a pas.
func prBody(a *app.App, args []string) int {
	if len(args) > 0 && isFlagHelp(args[0]) {
		a.Help(a.UI.Out, "help.pr")
		return 0
	}
	var n, file, text string
	withFile, withText, dryRun := false, false, false
	for i := 0; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--file" || arg == "--text":
			if i+1 >= len(args) {
				a.Error("pr.body.missing_value", arg)
				return 1
			}
			i++
			if arg == "--file" {
				file, withFile = args[i], true
			} else {
				text, withText = args[i], true
			}
		case arg == "--dry-run":
			dryRun = true
		case strings.HasPrefix(arg, "-"):
			a.Error("install.unknown_arg", arg)
			return 1
		default:
			if n != "" {
				a.Error("install.unknown_arg", arg)
				return 1
			}
			n = strings.TrimPrefix(arg, "#")
		}
	}
	// Refus qui ne demandent ni gh ni le réseau d'abord
	switch {
	case !prNumber.MatchString(n):
		a.Error("pr.body.no_number")
		return 1
	case withFile && withText:
		a.Error("pr.body.two_sources")
		return 1
	case !withFile && !withText:
		a.Error("pr.body.no_source")
		return 1
	}
	body := text
	if withFile {
		data, err := os.ReadFile(file)
		if err != nil {
			a.Error("pr.body.file_unreadable", file)
			return 1
		}
		body = string(data)
	}
	if !a.GhReady() {
		return 1
	}
	if strings.TrimSpace(body) == "" {
		a.Error("pr.body.empty")
		return 1
	}
	meta, code := a.Gh.OutputQuiet("pr", "view", n, "--json", "state,title,headRefName", "--jq", ".state, .title, .headRefName")
	if code != 0 {
		a.Error("pr.body.not_found", n)
		return 1
	}
	f := strings.SplitN(strings.TrimSuffix(meta, "\n"), "\n", 3)
	for len(f) < 3 {
		f = append(f, "")
	}
	if f[0] != "OPEN" {
		a.Error("pr.body.not_open", n, f[0])
		return 1
	}
	a.Info("pr.body.target", n, f[1], f[2])
	if !ticketLine.MatchString(body) {
		old, code := a.Gh.Output("pr", "view", n, "--json", "body", "--jq", ".body")
		if code != 0 {
			return code
		}
		if line := ticketLine.FindString(strings.ReplaceAll(old, "\r", "")); line != "" {
			if !strings.HasSuffix(body, "\n") {
				body += "\n"
			}
			body += "\n" + line + "\n"
			a.Info("pr.body.ticket_kept", line)
		}
	}
	if dryRun {
		a.Info("pr.body.dry_run", n)
		return 0
	}
	// Fichier temporaire : gh pr edit --body-file reçoit le texte tel quel (guillemets, $, retours ligne)
	tmp, err := os.CreateTemp("", "repowarden-pr-body-*")
	if err != nil {
		a.UI.Error(err.Error())
		return 1
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(body); err != nil {
		a.UI.Error(err.Error())
		return 1
	}
	if err := tmp.Close(); err != nil {
		a.UI.Error(err.Error())
		return 1
	}
	a.Step("pr.body.writing", n)
	if code := a.Gh.RunQuietOut("pr", "edit", n, "--body-file", tmp.Name()); code != 0 {
		return code
	}
	a.Ok("pr.body.done", n)
	return 0
}
