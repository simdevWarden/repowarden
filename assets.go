// Package repowarden embarque les fichiers partagés entre la version Go et les scripts bash pendant la migration
// (ticket #627) : les catalogues de messages restent la source unique, lue par les deux.
package repowarden

import "embed"

// Catalogs : catalogues de messages français et anglais (hooks/lib/i18n), source unique des textes.
//
//go:embed hooks/lib/i18n/fr.sh hooks/lib/i18n/en.sh
var Catalogs embed.FS

// AgentTemplates : modèles d'agents versionnés (hooks/agents), dont celui des délégations à opencode.
//
//go:embed hooks/agents/opencode-delegate.md
var AgentTemplates embed.FS
