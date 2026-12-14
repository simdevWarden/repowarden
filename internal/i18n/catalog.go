// Package i18n traduit les messages de repowarden (français, anglais).
//
// Pourquoi : pendant la migration vers Go (ticket #627), les catalogues bash (hooks/lib/i18n/*.sh) restent la source
// unique des textes ; Go les lit tels quels pour que les deux implémentations affichent exactement la même chose.
package i18n

import (
	"fmt"
	"strings"
)

// ParseCatalog lit un catalogue bash : des entrées `clé) _M="texte" ;;` dans un `case`, texte en guillemets doubles
// (sur une ou plusieurs lignes). Les échappements bash des guillemets doubles (\" \$ \\ \`) sont résolus ; les autres
// (\n…) sont gardés, comme bash, pour le formatage printf.
func ParseCatalog(src string) (map[string]string, error) {
	out := map[string]string{}
	const marker = `) _M="`
	rest := src
	for {
		i := strings.Index(rest, marker)
		if i < 0 {
			return out, nil
		}
		lineStart := strings.LastIndexByte(rest[:i], '\n') + 1
		key := strings.TrimSpace(rest[lineStart:i])
		body := rest[i+len(marker):]
		val, n, err := doubleQuoted(body)
		if err != nil {
			return nil, fmt.Errorf("catalogue : entrée %q : %w", key, err)
		}
		if key != "*" && !strings.HasPrefix(key, "#") {
			out[key] = val
		}
		rest = body[n:]
	}
}

// doubleQuoted lit le contenu d'une chaîne bash entre guillemets doubles jusqu'au guillemet fermant ; renvoie le
// texte et le nombre d'octets consommés (guillemet fermant compris).
func doubleQuoted(s string) (string, int, error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '"':
			return b.String(), i + 1, nil
		case '\\':
			if i+1 < len(s) {
				switch next := s[i+1]; next {
				case '"', '$', '\\', '`':
					b.WriteByte(next)
					i++
					continue
				case '\n':
					i++ // continuation de ligne : supprimée
					continue
				}
			}
			b.WriteByte(c)
		case '$':
			// Une expansion non échappée serait résolue par bash à l'exécution : refusée, le texte ne serait pas le même
			if i+1 < len(s) && (s[i+1] == '{' || s[i+1] == '(' || s[i+1] == '_' || isLetter(s[i+1])) {
				return "", 0, fmt.Errorf("expansion shell non échappée à l'octet %d", i)
			}
			b.WriteByte(c)
		default:
			b.WriteByte(c)
		}
	}
	return "", 0, fmt.Errorf("guillemet fermant absent")
}

func isLetter(c byte) bool { return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') }
