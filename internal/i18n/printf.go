package i18n

import (
	"strconv"
	"strings"
)

// Sprintf formate comme le printf de bash, utilisé par les scripts : échappements du format (\n, \t…), %s, %b
// (argument dont les échappements sont résolus), %d, %% ; un argument manquant vaut vide (0 pour %d) ; des arguments
// en trop font reprendre le format depuis le début.
func Sprintf(format string, args ...string) string {
	var b strings.Builder
	for {
		used := 0
		for i := 0; i < len(format); i++ {
			c := format[i]
			if c == '\\' && i+1 < len(format) {
				n := escape(&b, format[i+1:])
				i += n
				continue
			}
			if c != '%' || i+1 >= len(format) {
				b.WriteByte(c)
				continue
			}
			verb := format[i+1]
			i++
			if verb == '%' {
				b.WriteByte('%')
				continue
			}
			arg, ok := "", used < len(args)
			if ok {
				arg = args[used]
			}
			used++
			switch verb {
			case 's':
				b.WriteString(arg)
			case 'b':
				b.WriteString(Unescape(arg))
			case 'd':
				n, err := strconv.ParseInt(strings.TrimSpace(arg), 10, 64)
				if err != nil {
					n = 0
				}
				b.WriteString(strconv.FormatInt(n, 10))
			default:
				b.WriteByte('%')
				b.WriteByte(verb)
				used--
			}
		}
		args = args[min(used, len(args)):]
		if len(args) == 0 || used == 0 {
			return b.String()
		}
	}
}

// Unescape résout les échappements de printf %b (et de printf '%b\n', utilisé pour les aides).
func Unescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+1 < len(s) {
			i += escape(&b, s[i+1:])
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// escape écrit la séquence qui suit une barre oblique inverse (s commence après elle) et renvoie le nombre d'octets
// consommés après la barre.
func escape(b *strings.Builder, s string) int {
	switch s[0] {
	case 'n':
		b.WriteByte('\n')
	case 't':
		b.WriteByte('\t')
	case 'r':
		b.WriteByte('\r')
	case 'a':
		b.WriteByte('\a')
	case 'b':
		b.WriteByte('\b')
	case 'f':
		b.WriteByte('\f')
	case 'v':
		b.WriteByte('\v')
	case 'e':
		b.WriteByte(0x1b)
	case '\\':
		b.WriteByte('\\')
	case '"':
		b.WriteByte('"')
	default:
		b.WriteByte('\\')
		b.WriteByte(s[0])
	}
	return 1
}
