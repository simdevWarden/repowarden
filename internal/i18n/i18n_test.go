package i18n

import (
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/simdevWarden/repowarden"
)

func TestParseCatalog(t *testing.T) {
	src := "_msg_fr() {\n    case \"$1\" in\n        # commentaire\n" +
		"        a.simple) _M=\"Bonjour %s\" ;;\n" +
		"        a.echap) _M=\"cite \\\"x\\\", \\$HOME, \\\\ et \\`y\\`, garde \\n\" ;;\n" +
		"        a.multi) _M=\"ligne 1\nligne 2\" ;;\n" +
		"        *) _M=\"\" ;;\n    esac\n}\n"
	m, err := ParseCatalog(src)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"a.simple": "Bonjour %s",
		"a.echap":  "cite \"x\", $HOME, \\ et `y`, garde \\n",
		"a.multi":  "ligne 1\nligne 2",
	}
	if len(m) != len(want) {
		t.Fatalf("%d entrées, %d attendues : %v", len(m), len(want), m)
	}
	for k, v := range want {
		if m[k] != v {
			t.Errorf("%s = %q, attendu %q", k, m[k], v)
		}
	}
	if _, err := ParseCatalog(`        b) _M="valeur $HOME" ;;`); err == nil {
		t.Error("expansion non échappée acceptée")
	}
	if _, err := ParseCatalog(`        c) _M="sans fin`); err == nil {
		t.Error("guillemet fermant absent accepté")
	}
}

func TestSprintfLikeBash(t *testing.T) {
	cases := []struct {
		format string
		args   []string
		want   string
	}{
		{"%s et %s", []string{"a", "b"}, "a et b"},
		{"manque : [%s]", nil, "manque : []"},
		{"100%% %d", []string{"7"}, "100% 7"},
		{"ligne\\nsuite %s", []string{"x"}, "ligne\nsuite x"},
		{"%b", []string{"a\\tb"}, "a\tb"},
		{"[%s]", []string{"1", "2"}, "[1][2]"},
		{"%d", []string{"pas un nombre"}, "0"},
	}
	for _, c := range cases {
		if got := Sprintf(c.format, c.args...); got != c.want {
			t.Errorf("Sprintf(%q, %q) = %q, attendu %q", c.format, c.args, got, c.want)
		}
	}
}

func TestTranslatorFallback(t *testing.T) {
	fsys := fstest.MapFS{
		"hooks/lib/i18n/fr.sh": {Data: []byte("        k.both) _M=\"bonjour %s\" ;;\n        k.fr) _M=\"seulement fr\" ;;\n")},
		"hooks/lib/i18n/en.sh": {Data: []byte("        k.both) _M=\"hello %s\" ;;\n")},
	}
	en, err := Load(fsys, "en")
	if err != nil {
		t.Fatal(err)
	}
	if got := en.T("k.both", "x"); got != "hello x" {
		t.Errorf("en : %q", got)
	}
	if got := en.T("k.fr"); got != "seulement fr" {
		t.Errorf("repli fr : %q", got)
	}
	if got := en.T("k.absente"); got != "k.absente" {
		t.Errorf("repli clé : %q", got)
	}
}

// Les vrais catalogues se lisent en entier, et chaque clé anglaise existe en français (langue de référence).
func TestRepositoryCatalogs(t *testing.T) {
	tr, err := Load(repowarden.Catalogs, "fr")
	if err != nil {
		t.Fatal(err)
	}
	if len(tr.fr) < 700 || len(tr.en) < 700 {
		t.Fatalf("catalogues incomplets : fr=%d en=%d", len(tr.fr), len(tr.en))
	}
	for k := range tr.en {
		if _, ok := tr.fr[k]; !ok {
			t.Errorf("clé anglaise absente du français : %s", k)
		}
	}
	if !strings.Contains(tr.T("help.main"), "repowarden <commande>") {
		t.Error("help.main mal lu")
	}
}

func TestResolveLang(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	cases := []struct {
		env  map[string]string
		cfg  string
		want string
	}{
		{map[string]string{"REPOWARDEN_LANG": "fr", "CI": "1"}, "en", "fr"},
		{map[string]string{}, "fr_FR", "fr"},
		{map[string]string{"CI": "true", "LANG": "fr_FR.UTF-8"}, "", "en"},
		{map[string]string{"LANG": "fr_FR.UTF-8"}, "", "fr"},
		{map[string]string{"LC_ALL": "de_DE"}, "", "en"},
	}
	for _, c := range cases {
		if got := ResolveLang(env(c.env), c.cfg); got != c.want {
			t.Errorf("ResolveLang(%v, %q) = %s, attendu %s", c.env, c.cfg, got, c.want)
		}
	}
}

// Parité avec bash : chaque clé, sans argument et avec deux, donne le même texte que _tr (hooks/lib/i18n.sh).
func TestParityWithBash(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil || runtime.GOOS == "windows" {
		// Windows : la parité est la même qu'ailleurs, les catalogues étant communs ; Git Bash y est trop lent
		t.Skip("bash absent ou Windows")
	}
	for _, lang := range []string{"fr", "en"} {
		tr, err := Load(repowarden.Catalogs, lang)
		if err != nil {
			t.Fatal(err)
		}
		script := `source hooks/lib/i18n.sh; REPOWARDEN_LANG=` + lang + `
while IFS= read -r k; do _tr "$k"; printf '%s\0' "$_T"; _tr "$k" "A" "B"; printf '%s\0' "$_T"; done`
		var keys []string
		for k := range tr.fr {
			if _, goOnly := goMessages["fr"][k]; !goOnly {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		cmd := exec.Command(bash, "-c", script)
		cmd.Dir = "../.."
		cmd.Stdin = strings.NewReader(strings.Join(keys, "\n") + "\n")
		out, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		got := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
		if len(got) != 2*len(keys) {
			t.Fatalf("%s : %d sorties bash pour %d clés", lang, len(got), len(keys))
		}
		for i, k := range keys {
			if g := tr.T(k); g != got[2*i] {
				t.Errorf("%s %s sans argument :\n go   %q\n bash %q", lang, k, g, got[2*i])
			}
			if g := tr.T(k, "A", "B"); g != got[2*i+1] {
				t.Errorf("%s %s avec arguments :\n go   %q\n bash %q", lang, k, g, got[2*i+1])
			}
		}
	}
}

// Messages déclarés en Go : chacun existe en français et en anglais, et aucun ne redéfinit une clé des catalogues bash.
func TestGoMessages(t *testing.T) {
	for k := range goMessages["fr"] {
		if _, ok := goMessages["en"][k]; !ok {
			t.Errorf("clé sans anglais : %s", k)
		}
	}
	for k := range goMessages["en"] {
		if _, ok := goMessages["fr"][k]; !ok {
			t.Errorf("clé sans français : %s", k)
		}
	}
	data, err := repowarden.Catalogs.ReadFile("hooks/lib/i18n/fr.sh")
	if err != nil {
		t.Fatal(err)
	}
	bash, err := ParseCatalog(string(data))
	if err != nil {
		t.Fatal(err)
	}
	for k := range goMessages["fr"] {
		if _, ok := bash[k]; ok {
			t.Errorf("clé déjà dans fr.sh : %s", k)
		}
	}
}
