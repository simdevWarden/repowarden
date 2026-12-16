// Package testenv isole les tests qui lancent git.
//
// Pourquoi : un hook Git (pre-push de repowarden, qui lance les tests Go) transmet des variables comme GIT_DIR et
// GIT_INDEX_FILE ; dans un worktree, elles désignent le vrai dépôt. Un test qui crée un dépôt temporaire et y lance
// git les hérite : ses commits, ses « git init » et ses « git config » atteignent alors le vrai dépôt (commits « init »
// qui vident la branche, core.bare=true, réglages repowarden ajoutés). Les tests appellent Isolate au démarrage.
package testenv

import "os"

// gitRepoVars : variables qui désignent un dépôt, un index ou une configuration à la place de ceux du dossier courant.
var gitRepoVars = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY",
	"GIT_ALTERNATE_OBJECT_DIRECTORIES", "GIT_NAMESPACE", "GIT_PREFIX", "GIT_CONFIG", "GIT_CONFIG_PARAMETERS",
	"GIT_CONFIG_COUNT", "GIT_QUARANTINE_PATH",
}

// Isolate retire ces variables du processus de test (et donc des git qu'il lance).
func Isolate() {
	for _, v := range gitRepoVars {
		_ = os.Unsetenv(v)
	}
}
