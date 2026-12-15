package commands

import (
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
