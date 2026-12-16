package commands

import (
	"regexp"
	"strings"

	"github.com/simdevWarden/repowarden/internal/app"
)

// runList : repowarden run list [--workflow <nom>] [--limit N] (bin/run-list).
func runList(a *app.App, args []string) int {
	if len(args) > 0 && isFlagHelp(args[0]) {
		a.Help(a.UI.Out, "help.run")
		return 0
	}
	if !a.GhPresent() {
		return 1
	}
	workflow, limit := "", "20"
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--workflow":
			if i+1 >= len(args) || args[i+1] == "" {
				return missing(a, "--workflow attend un nom")
			}
			i++
			workflow = args[i]
		case "--limit":
			if i+1 >= len(args) || args[i+1] == "" {
				return missing(a, "--limit attend un nombre")
			}
			i++
			limit = args[i]
		default:
			a.Error("install.unknown_arg", args[i])
			return 1
		}
	}
	repo, code := a.Repo()
	if code != 0 {
		return code
	}
	gh := []string{"run", "list", "--repo", repo}
	if workflow != "" {
		a.Step("run.listing.workflow", workflow)
		gh = append(gh, "--workflow", workflow)
	} else {
		a.Step("run.listing.all")
	}
	// --jq plutôt que --template : le gabarit Go écrit les identifiants en notation scientifique (3.96e+10),
	// inutilisables par run rerun
	gh = append(gh, "--limit", limit, "--json", "databaseId,name,conclusion,createdAt,headBranch",
		"--jq", ".[] | [.databaseId, .name, .conclusion, .createdAt, .headBranch] | @tsv")
	return a.Gh.Run(gh...)
}

var runID = regexp.MustCompile(`^[0-9]+$`)

// runRerun : repowarden run rerun <id|--failed|--workflow <nom>> (bin/run-rerun).
func runRerun(a *app.App, args []string) int {
	if len(args) == 0 {
		a.Help(a.UI.Err, "help.run")
		return 1
	}
	if isFlagHelp(args[0]) {
		a.Help(a.UI.Out, "help.run")
		return 0
	}
	if !a.GhPresent() {
		return 1
	}
	var id string
	switch arg := args[0]; {
	case arg == "--failed":
		a.Step("run.rerun.failed")
		repo, code := a.Repo()
		if code != 0 {
			return code
		}
		out, code := a.Gh.Output("run", "list", "--repo", repo, "--limit", "1", "--json", "databaseId,conclusion",
			"--jq", `.[] | select(.conclusion=="failure") | .databaseId`)
		if code != 0 {
			return code
		}
		if id = strings.TrimSpace(out); id == "" {
			a.Error("run.rerun.none_failed")
			return 1
		}
	case arg == "--workflow":
		if len(args) < 2 || args[1] == "" {
			return missing(a, "--workflow attend un nom")
		}
		workflow := args[1]
		a.Step("run.rerun.workflow", workflow)
		repo, code := a.Repo()
		if code != 0 {
			return code
		}
		out, code := a.Gh.Output("run", "list", "--repo", repo, "--workflow", workflow, "--limit", "1",
			"--json", "databaseId", "--jq", ".[0].databaseId")
		if code != 0 {
			return code
		}
		if id = strings.TrimSpace(out); id == "" {
			a.Error("run.rerun.none_workflow", workflow)
			return 1
		}
	case runID.MatchString(arg):
		id = arg
	default:
		a.Error("install.unknown_arg", arg)
		return 1
	}
	a.Step("run.rerun.running", id)
	if code := a.Gh.Run("run", "rerun", id); code != 0 {
		return code
	}
	a.Ok("run.rerun.done", id)
	return 0
}
