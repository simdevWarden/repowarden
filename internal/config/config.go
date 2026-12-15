// Package config lit les réglages repowarden.* comme cfg_r (hooks/lib/common.sh).
//
// Pourquoi : même source et mêmes priorités que la version bash pendant la migration : git config (local puis
// global), puis .repowarden.conf versionné à la racine du dépôt ; anciens noms (repogarde.*, .repogarde.conf) lus
// aussi, le nouveau l'emporte. Le format est lu par git lui-même (git config --get-regexp), sans réimplémenter son
// analyseur.
package config

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Config : réglages chargés une fois par processus.
type Config struct {
	Toplevel string   // racine du dépôt courant, vide hors dépôt
	git      []string // lignes « clé valeur » de git config
	file     []string // lignes « clé valeur » des fichiers versionnés
	OldNames []string // anciens noms rencontrés (avertissement unique)
}

const pattern = `^(repogarde|repowarden)\.`

// Load lit la configuration vue depuis dir.
func Load(dir string) *Config {
	c := &Config{}
	if out, err := git(dir, "rev-parse", "--show-toplevel"); err == nil {
		c.Toplevel = strings.TrimSpace(out)
	}
	out, _ := git(dir, "config", "--get-regexp", pattern)
	c.git = lines(out)
	for _, l := range c.git {
		if strings.HasPrefix(strings.ToLower(l), "repogarde.") {
			c.OldNames = append(c.OldNames, "repogarde.*")
			break
		}
	}
	if c.Toplevel != "" {
		// Ancien fichier d'abord : la dernière valeur trouvée l'emporte
		for _, name := range []string{".repogarde.conf", ".repowarden.conf"} {
			f := filepath.Join(c.Toplevel, name)
			if _, err := os.Stat(f); err != nil {
				continue
			}
			if name == ".repogarde.conf" {
				c.OldNames = append(c.OldNames, name)
			}
			out, _ := git(dir, "config", "-f", f, "--get-regexp", pattern)
			c.file = append(c.file, lines(out)...)
		}
	}
	return c
}

// Get renvoie repowarden.<key> (git config d'abord, puis fichiers versionnés), sinon def. Comparaison insensible à
// la casse (git met les noms en minuscules) ; une clé sans valeur vaut "true".
func (c *Config) Get(key, def string) string {
	if v, ok := lookup(key, c.git); ok {
		return v
	}
	if v, ok := lookup(key, c.file); ok {
		return v
	}
	return def
}

// GetLocal renvoie repowarden.<key> du seul git config (local puis global), jamais du .repowarden.conf versionné :
// pour un réglage qu'un dépôt cloné ne doit pas pouvoir imposer (destination d'un jeton…).
func (c *Config) GetLocal(key, def string) string {
	if v, ok := lookup(key, c.git); ok {
		return v
	}
	return def
}

func lookup(key string, ls []string) (string, bool) {
	val, found := "", false
	k := strings.ToLower(key)
	for _, l := range ls {
		name, v, hasVal := strings.Cut(l, " ")
		name = strings.ToLower(name)
		if name != "repowarden."+k && name != "repogarde."+k {
			continue
		}
		found = true
		if hasVal {
			val = v
		} else {
			val = "true"
		}
	}
	return val, found
}

func lines(s string) []string {
	var out []string
	for _, l := range strings.Split(s, "\n") {
		if l != "" {
			out = append(out, l)
		}
	}
	return out
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var out bytes.Buffer
	cmd.Stdout = &out
	err := cmd.Run()
	return out.String(), err
}
