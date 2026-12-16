// Package compat reprend les anciens noms de repogarde (avant repowarden 4), comme hooks/lib/compat.sh : chaque
// variable REPOGARDE_* donne REPOWARDEN_* si la nouvelle n'est pas définie.
package compat

import (
	"sort"
	"strings"
)

// Env applique les anciens noms à l'environnement (lookup/set injectables pour les tests) et renvoie les anciens
// noms rencontrés, triés, pour un avertissement unique.
func Env(environ []string, lookup func(string) (string, bool), set func(string, string) error) []string {
	var old []string
	for _, kv := range environ {
		name, val, ok := strings.Cut(kv, "=")
		if !ok || !strings.HasPrefix(name, "REPOGARDE_") {
			continue
		}
		old = append(old, name)
		newName := "REPOWARDEN_" + strings.TrimPrefix(name, "REPOGARDE_")
		if _, defined := lookup(newName); !defined {
			_ = set(newName, val)
		}
	}
	sort.Strings(old)
	return old
}
