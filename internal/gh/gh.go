// Package gh lance GitHub CLI (gh), comme les scripts bash.
//
// Pourquoi : les commandes portées gardent la même dépendance que leur version bash (gh installé et connecté, ses
// identifiants, sa résolution du dépôt) ; les tests de bout en bout simulent gh de la même façon pour les deux.
package gh

import (
	"bytes"
	"io"
	"os/exec"
)

// Runner lance gh ; Out et Err reçoivent ses sorties quand elles ne sont pas capturées.
type Runner struct {
	Bin      string // chemin de gh (vide : cherché dans PATH)
	Out, Err io.Writer
}

// Present : gh est installé.
func (r *Runner) Present() bool {
	_, err := r.path()
	return err == nil
}

// LoggedIn : gh est installé et connecté (gh auth status réussi).
func (r *Runner) LoggedIn() bool {
	p, err := r.path()
	if err != nil {
		return false
	}
	return command(p, "auth", "status").Run() == nil
}

// Run lance gh, sorties transmises ; renvoie son code de retour (1 si gh n'a pas pu être lancé).
func (r *Runner) Run(args ...string) int {
	p, err := r.path()
	if err != nil {
		return 1
	}
	cmd := command(p, args...)
	cmd.Stdout, cmd.Stderr = r.Out, r.Err
	return code(cmd.Run())
}

// Output lance gh et renvoie sa sortie standard (erreurs transmises) et son code de retour.
func (r *Runner) Output(args ...string) (string, int) {
	p, err := r.path()
	if err != nil {
		return "", 1
	}
	var out bytes.Buffer
	cmd := command(p, args...)
	cmd.Stdout, cmd.Stderr = &out, r.Err
	rc := code(cmd.Run()) // avant out.String() : les opérandes de return sont évalués de gauche à droite
	return out.String(), rc
}

// OutputQuiet : comme Output, erreurs de gh masquées (2>/dev/null en bash : la commande les explique elle-même).
func (r *Runner) OutputQuiet(args ...string) (string, int) {
	saved := r.Err
	r.Err = io.Discard
	defer func() { r.Err = saved }()
	return r.Output(args...)
}

// RunQuietOut : comme Run, sortie standard masquée (>/dev/null), erreurs transmises.
func (r *Runner) RunQuietOut(args ...string) int {
	saved := r.Out
	r.Out = io.Discard
	defer func() { r.Out = saved }()
	return r.Run(args...)
}

func (r *Runner) path() (string, error) {
	if r.Bin != "" {
		return r.Bin, nil
	}
	return lookPath("gh")
}

func code(err error) int {
	if err == nil {
		return 0
	}
	if exit, ok := err.(*exec.ExitError); ok {
		return exit.ExitCode()
	}
	return 1
}
