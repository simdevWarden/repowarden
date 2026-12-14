// Package ui affiche les messages avec la charte de repowarden (hooks/lib/ui.sh) : mêmes symboles, mêmes couleurs,
// mêmes sorties (stdout ou stderr).
package ui

import (
	"fmt"
	"io"
)

// UI écrit sur Out (✔ ℹ ▶ texte secondaire) et Err (✖ ⚠).
type UI struct {
	Out, Err io.Writer
	color    bool
}

// Couleurs dans un terminal ou si FORCE_COLOR est défini ; jamais avec NO_COLOR, TERM=dumb ou une sortie d'erreur
// redirigée (fichiers, tubes, tests), comme ui.sh.
func New(out, errw io.Writer, getenv func(string) string, stderrIsTerminal bool) *UI {
	color := getenv("NO_COLOR") == "" && getenv("TERM") != "dumb" && (getenv("FORCE_COLOR") != "" || stderrIsTerminal)
	return &UI{Out: out, Err: errw, color: color}
}

const (
	bold, dimmed, reset                   = "\033[1m", "\033[2m", "\033[0m"
	green, red, yellow, blue, cyan string = "\033[32m", "\033[31m", "\033[33m", "\033[34m", "\033[36m"
)

func (u *UI) c(code string) string {
	if u.color {
		return code
	}
	return ""
}

// Ok : réussite.
func (u *UI) Ok(msg string) { fmt.Fprintf(u.Out, "%s✔%s %s\n", u.c(green), u.c(reset), msg) }

// Info : information.
func (u *UI) Info(msg string) { fmt.Fprintf(u.Out, "%sℹ%s %s\n", u.c(blue), u.c(reset), msg) }

// Step : étape.
func (u *UI) Step(msg string) {
	fmt.Fprintf(u.Out, "%s▶%s %s%s%s\n", u.c(cyan), u.c(reset), u.c(bold), msg, u.c(reset))
}

// Error : erreur (sortie d'erreur).
func (u *UI) Error(msg string) {
	fmt.Fprintf(u.Err, "%s✖%s %s%s%s\n", u.c(red), u.c(reset), u.c(bold), msg, u.c(reset))
}

// Attention : avertissement affiché seulement (sortie d'erreur).
func (u *UI) Attention(msg string) { fmt.Fprintf(u.Err, "%s⚠%s %s\n", u.c(yellow), u.c(reset), msg) }

// Dim : texte secondaire.
func (u *UI) Dim(msg string) { fmt.Fprintf(u.Out, "%s%s%s\n", u.c(dimmed), msg, u.c(reset)) }
