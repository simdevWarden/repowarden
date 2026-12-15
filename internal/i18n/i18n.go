package i18n

import (
	"io/fs"
	"strings"
)

// Translator traduit dans une langue (fr ou en) ; une clé absente de l'anglais retombe sur le français, puis sur la
// clé elle-même (comme _tr en bash).
type Translator struct {
	Lang string
	fr   map[string]string
	en   map[string]string
}

// Load lit les catalogues fr.sh et en.sh de fsys (chemins hooks/lib/i18n/…).
func Load(fsys fs.FS, lang string) (*Translator, error) {
	t := &Translator{Lang: lang}
	for name, dst := range map[string]*map[string]string{"fr": &t.fr, "en": &t.en} {
		data, err := fs.ReadFile(fsys, "hooks/lib/i18n/"+name+".sh")
		if err != nil {
			return nil, err
		}
		m, err := ParseCatalog(string(data))
		if err != nil {
			return nil, err
		}
		// Messages des commandes nées en Go (go.go) : ajoutés au catalogue, sans écraser une clé bash
		for k, v := range goMessages[name] {
			if _, exists := m[k]; !exists {
				m[k] = v
			}
		}
		*dst = m
	}
	return t, nil
}

// T traduit key, arguments formatés comme printf en bash.
func (t *Translator) T(key string, args ...string) string {
	format, ok := "", false
	if t.Lang == "en" {
		format, ok = t.en[key]
	}
	if !ok || format == "" {
		format, ok = t.fr[key]
	}
	if !ok || format == "" {
		format = key
	}
	if len(args) == 0 {
		// Sans argument, bash garde le texte tel quel (pas de printf) : \n reste écrit, %b le résoudra à l'affichage
		return format
	}
	return Sprintf(format, args...)
}

// Has indique si la clé existe dans le catalogue français (langue de référence).
func (t *Translator) Has(key string) bool {
	_, ok := t.fr[key]
	return ok
}

// ResolveLang choisit la langue comme i18n_init : REPOWARDEN_LANG, sinon le réglage lang (git config puis
// .repowarden.conf), sinon anglais en CI, sinon la langue du système (LC_ALL, LC_MESSAGES, LANG).
func ResolveLang(getenv func(string) string, cfgLang string) string {
	lang := getenv("REPOWARDEN_LANG")
	if lang == "" {
		lang = cfgLang
	}
	if lang == "" {
		if getenv("CI") != "" {
			lang = "en"
		} else {
			for _, v := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
				if lang = getenv(v); lang != "" {
					break
				}
			}
		}
	}
	if strings.HasPrefix(strings.ToLower(lang), "fr") {
		return "fr"
	}
	return "en"
}
