// Package commands : commandes de repowarden portées en Go (ticket #627). Une commande absente d'ici est confiée au
// point d'entrée bash par cmd/repowarden.
package commands

import (
	"github.com/simdevWarden/repowarden/internal/app"
)

// Func exécute une commande portée et renvoie son code de retour.
type Func func(a *app.App) int

// Lookup renvoie la commande portée qui traite args, ou nil (commande confiée à bash). Le choix ne dépend que des
// arguments : rien n'est chargé pour une commande non portée.
func Lookup(args []string) Func {
	if len(args) == 0 {
		return nil
	}
	rest := args[1:]
	switch args[0] {
	case "run":
		return group("help.run", rest, map[string]func(*app.App, []string) int{"list": runList, "rerun": runRerun})
	case "pr":
		return group("help.pr", rest, map[string]func(*app.App, []string) int{"label": prLabel, "checks": prChecks, "body": prBody})
	case "bot":
		return with(botCmd, rest)
	case "migrate":
		return with(migrate, rest)
	case "migrer":
		// Ancien nom (#565) : même avertissement que bin/repowarden
		return func(a *app.App) int {
			a.UI.Attention(a.T("cli.deprecated_name", "migrer", "migrate"))
			return migrate(a, rest)
		}
	case "agents":
		// Seule la délégation est en Go ; init, remove… restent en bash. L'aide de agents est complétée ici par
		// celle de delegate (texte déclaré en Go, pas dans les catalogues bash)
		if len(rest) > 0 && rest[0] == "delegate" {
			return with(delegate, rest[1:])
		}
		if len(rest) > 0 && isHelp(rest[0]) {
			return func(a *app.App) int {
				a.Help(a.UI.Out, "help.agents")
				a.Help(a.UI.Out, "help.agents_delegate")
				return 0
			}
		}
		return nil
	case "ticket":
		if len(rest) > 0 {
			switch rest[0] {
			case "comment":
				return with(ticketComment, rest[1:])
			case "label":
				return with(ticketLabel, rest[1:])
			}
		}
		return nil
	}
	// Anciens noms de premier niveau (run-list…) : même traitement que leur sous-commande, sauf --help en premier
	// argument, refusé comme par bin/repowarden (ces noms n'ont pas d'aide propre)
	aliases := map[string]func(*app.App, []string) int{
		"run-list": runList, "run-rerun": runRerun, "pr-label": prLabel, "pr-checks": prChecks,
		"ticket-comment": ticketComment, "ticket-label": ticketLabel,
	}
	f, ok := aliases[args[0]]
	if !ok {
		return nil
	}
	if len(rest) > 0 && isHelp(rest[0]) {
		name := args[0]
		return func(a *app.App) int {
			a.Error("install.unknown_arg", name)
			a.Help(a.UI.Err, "help.main")
			return 1
		}
	}
	return with(f, rest)
}

// group : commande à sous-commandes (run, pr) ; sans sous-commande ou avec --help, son aide ; sous-commande
// inconnue, refusée avec l'aide.
func group(help string, rest []string, subs map[string]func(*app.App, []string) int) Func {
	if len(rest) == 0 || isHelp(rest[0]) {
		return func(a *app.App) int { a.Help(a.UI.Out, help); return 0 }
	}
	if f, ok := subs[rest[0]]; ok {
		return with(f, rest[1:])
	}
	return func(a *app.App) int {
		a.Error("install.unknown_arg", rest[0])
		a.Help(a.UI.Err, help)
		return 1
	}
}

func with(f func(*app.App, []string) int, args []string) Func {
	return func(a *app.App) int { return f(a, args) }
}

func isHelp(s string) bool { return s == "-h" || s == "--help" || s == "help" }

// isFlagHelp : -h ou --help (forme acceptée par les sous-commandes elles-mêmes).
func isFlagHelp(s string) bool { return s == "-h" || s == "--help" }

// missing : valeur d'option absente (${1:?…} en bash).
func missing(a *app.App, msg string) int {
	a.UI.Error(msg)
	return 1
}
