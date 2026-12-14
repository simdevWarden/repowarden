// Package app réunit ce dont chaque commande portée a besoin, chargé comme le fait common.sh en bash : configuration
// du dépôt courant, langue, sorties, gh, et l'avertissement unique des anciens noms (repogarde).
package app

import (
	"io"
	"strings"

	"github.com/simdevWarden/repowarden"
	"github.com/simdevWarden/repowarden/internal/config"
	"github.com/simdevWarden/repowarden/internal/gh"
	"github.com/simdevWarden/repowarden/internal/i18n"
	"github.com/simdevWarden/repowarden/internal/ui"
)

// App : contexte d'une commande.
type App struct {
	Root   string
	Getenv func(string) string
	Cfg    *config.Config
	Tr     *i18n.Translator
	UI     *ui.UI
	Gh     *gh.Runner
}

// Options : entrées et sorties du processus (remplaçables dans les tests).
type Options struct {
	Root        string
	Dir         string // dossier courant (configuration du dépôt)
	Getenv      func(string) string
	Out, Err    io.Writer
	StderrIsTTY bool
	OldEnvNames []string // anciens noms REPOGARDE_* rencontrés (compat.Env)
}

// New charge le contexte et affiche, s'il y a lieu, l'avertissement des anciens noms (compat_warn).
func New(o Options) (*App, error) {
	cfg := config.Load(o.Dir)
	tr, err := i18n.Load(repowarden.Catalogs, i18n.ResolveLang(o.Getenv, cfg.Get("lang", "")))
	if err != nil {
		return nil, err
	}
	a := &App{
		Root:   o.Root,
		Getenv: o.Getenv,
		Cfg:    cfg,
		Tr:     tr,
		UI:     ui.New(o.Out, o.Err, o.Getenv, o.StderrIsTTY),
		Gh:     &gh.Runner{Out: o.Out, Err: o.Err},
	}
	if old := append(append([]string{}, o.OldEnvNames...), cfg.OldNames...); len(old) > 0 {
		a.UI.Attention(tr.T("compat.old_names", strings.Join(old, " ")))
	}
	return a, nil
}

// T traduit.
func (a *App) T(key string, args ...string) string { return a.Tr.T(key, args...) }

// Help écrit l'aide key (printf '%b\n' en bash) sur w.
func (a *App) Help(w io.Writer, key string) {
	_, _ = io.WriteString(w, i18n.Unescape(a.T(key))+"\n")
}

// Ok, Info, Step, Error : sorties traduites.
func (a *App) Ok(key string, args ...string)    { a.UI.Ok(a.T(key, args...)) }
func (a *App) Info(key string, args ...string)  { a.UI.Info(a.T(key, args...)) }
func (a *App) Step(key string, args ...string)  { a.UI.Step(a.T(key, args...)) }
func (a *App) Error(key string, args ...string) { a.UI.Error(a.T(key, args...)) }

// GhPresent : gh installé, sinon le message bot.no_gh (comme « command -v gh || err_t bot.no_gh »).
func (a *App) GhPresent() bool {
	if a.Gh.Present() {
		return true
	}
	a.Error("bot.no_gh")
	return false
}

// GhReady : gh installé et connecté (gh_ready en bash).
func (a *App) GhReady() bool {
	if !a.GhPresent() {
		return false
	}
	if !a.Gh.LoggedIn() {
		a.Error("gh.not_logged")
		return false
	}
	return true
}

// Repo : dépôt GitHub courant, GH_REPO sinon celui que gh déduit du dossier.
func (a *App) Repo() (string, int) {
	if r := a.Getenv("GH_REPO"); r != "" {
		return r, 0
	}
	out, code := a.Gh.Output("repo", "view", "--json", "nameWithOwner", "-q", ".nameWithOwner")
	return strings.TrimSpace(out), code
}
