# Agents IA

Un agent IA (Claude Code, opencode…) peut modifier une branche protégée, travailler sans ticket ou contourner les hooks. Les hooks git ne l'arrêtent qu'au commit et la CI qu'à la PR : le travail fait d'ici là est perdu. Le **garde-fou** l'arrête **avant chaque action**, avec la commande repowarden à lancer à la place.

```bash
repowarden agents init        # Claude Code et opencode, dans le dépôt (à versionner)
git add .claude/settings.json .claude/skills/repowarden/SKILL.md .opencode/plugins/repowarden-garde.js .opencode/plugins/repowarden-garde-v2.js .opencode/skills/repowarden/SKILL.md
```

## Ce qui est refusé

Seulement dans un dépôt repowarden (`.repowarden.conf`, réglage `repowarden.*` ou hooks repowarden actifs) ; ailleurs, tout est permis. Mêmes réglages que les hooks.

| Action de l'agent | Refusée quand | À la place |
|---|---|---|
| Modifier un fichier | HEAD détaché ; branche protégée (`protectedBranches`, `integrationBranch`) ; si le dépôt suit ses [tickets](tickets.md) : branche qui n'est pas celle d'un ticket (`type/<n>-sujet`). Jamais pour un fichier ignoré par git et non suivi (`git check-ignore`) : il n'est jamais versionné | `repowarden ticket <n>` (sans suivi des tickets : `git switch -c <type>/<sujet>`) |
| Modifier la configuration d'un outil de vérification (`.github/actionlint.yaml`/`.yml`, `.shellcheckrc`, `.markdownlint*`, `.yamllint*`, `.gitleaks.toml`, `.gitleaksignore`, `.pre-commit-config.yaml`, `.repowarden.conf`), par édition du fichier ou par redirection shell (`>`, `>>`, `2>`, `&>` ; outils d'édition, redirections et commandes de fichiers usuelles, pas un script lancé par un interpréteur) | toujours, en tout lieu du dépôt, sauf `repowarden.agentsConfig = true` : régler un outil est une décision du mainteneur | corriger le code plutôt que la règle ; seul le mainteneur règle l'outil |
| Écrire ou commiter un chemin protégé (`agentsProtectedPaths`, voir [configuration](configuration.md)), par édition, redirection shell ou commande de fichiers usuelle, ou par `repowarden cc` / `git commit` dont l'index, `-a` ou les chemins donnés le touchent | toujours si le réglage nomme le chemin (lu dans l'arbre et dans `HEAD`), même avec `agentsConfig = true` : décision du mainteneur | demander au mainteneur |
| Créer une branche (`git checkout -b`, `git switch -c`, `git branch <nom>`, `git worktree add -b`) | le dépôt suit ses tickets | `repowarden ticket <n>` : la branche naît du ticket |
| `git commit` | toujours, sauf `--amend --no-edit` | `repowarden cc -m "…" --refs "Ticket : #<n>"` (ou `git cc`) |
| `repowarden cc`, `git cc` | branche protégée : le commit y serait refusé, et sans terminal `cc` ne crée pas de branche à la place de l'agent | `git switch -c <type>/<sujet>` (les modifications suivent) ; si le dépôt suit ses tickets : `repowarden ticket <n>` |
| tout commit (`git commit --amend --no-edit` compris) | hooks repowarden inactifs dans le dépôt (aucun `core.hooksPath` vers les hooks repowarden) : messages, secrets et formatage ne seraient pas vérifiés | `repowarden install` (ou `--global`) |
| `--no-verify` (et `git commit -n`) | toujours | relancer sans, corriger ce que les hooks signalent |
| `git add .`, `-A`, `--all` | toujours | `git add <fichiers>` |
| commande dont le chemin contient une espace (`"/opt/mon dossier/git" commit …`), une extension Windows (`git.exe`, `repowarden.cmd`) ou un guillemet non fermé | reconnue sur le dernier élément du chemin (`/` ou `\`, sans `.exe`/`.cmd`/`.bat`) et refusée comme sa forme courte ; un guillemet non fermé est une commande illisible, refusée (dans le doute, refuser) | corriger les guillemets et lancer la commande courte |
| `git push` forcé : `--force`, `-f` (`-uf`…), `--force-with-lease[=…]`, `--force-if-includes`, refspec `+branche` | toujours : il réécrit l'historique déjà poussé | corriger par un nouveau commit (`repowarden cc …`), puis `git push` sans forcer |
| `gh issue create` | toujours | `repowarden ticket new "<titre>"` |
| `repowarden ticket new` | toujours, sauf `repowarden.agentsTickets = true` : créer un ticket est une décision du mainteneur (`--help` reste permis) | signaler le défaut au mainteneur, qui crée le ticket ; ou le noter sur le ticket en cours |
| **workdir** (format opencode) | l'argument `workdir` présent et non vide devient le dossier de départ de la commande (absolu ou relatif résolu depuis `cwd`) ; dossier inexistant : dossier existant le plus proche (`dossier_r`) | `repowarden ticket <n>` (sans suivi des tickets : `git switch -c <type>/<sujet>`) |
| `gh issue comment`, `gh issue edit` | toujours | `repowarden ticket comment <n> "…"`, `repowarden ticket label <n> <label>` |
| `gh pr create` | toujours : la PR brouillon est ouverte par le bot au premier push | `git push -u origin HEAD` |
| `gh run rerun` | toujours | `repowarden run rerun <id>` |
| `gh pr ready`, `gh pr merge`, `gh pr review --approve`, `gh api …/pending_deployments` en écriture | toujours, même avec un ticket : décision du mainteneur | annoncer la PR prête, le mainteneur décide |
| `gh api` en écriture sur les étiquettes de décision d'un ticket : `POST`/`DELETE`/`PUT` sur `…/issues/<n>/labels[/<nom>]`, `PATCH …/issues/<n>` avec `labels`, `--input` | toujours, même avec `REPOWARDEN_TICKET=<n>` : poser, retirer ou remplacer `validé`, un statut ou `à décider` est une décision du mainteneur ; une écriture qui remplace ou vide l'ensemble est refusée dans le doute, et les autres étiquettes restent soumises au ticket validé | demander au mainteneur de changer l'étiquette |
| `repowarden ticket label <n> validé` (et `--remove`), toute étiquette de statut (`statut: …`) ou `à décider` | toujours, même avec `REPOWARDEN_TICKET=<n>` : valider un ticket est une décision du mainteneur | demander au mainteneur de valider le ticket, puis `repowarden ticket <n>` ; les autres étiquettes (`type: fix`…) restent permises |
| toute autre commande `gh` (refus par défaut) : `gh api` en écriture (`-X` autre que `GET`, `-f`/`-F`/`--input` sans `-X GET`, mutation `graphql`), `gh repo edit`, `gh issue close`, `gh pr comment`, `gh pr review` sans `--approve`, `gh release create`, `gh label create`, `gh gist`, sous-commande inconnue… | sans préfixe `REPOWARDEN_TICKET=<n>` d'un ticket **ouvert et validé** (lu par `gh issue view <n>`, dans le dépôt courant ou celui de `-R`) ; ticket illisible : refusé (écriture sans preuve de ticket) | créer le ticket (`repowarden ticket new`), le faire valider, puis `REPOWARDEN_TICKET=<n> gh …` |

Seules les lectures `gh` connues sont permises sans ticket : `view`, `list`, `status`, `checks`, `diff`, `watch`, `gh search`, `gh browse`, `gh api` en lecture, `gh auth status`, l'aide (`--help`), ainsi que `gh pr edit` (description de la PR). **Tout ce qui n'est pas une lecture est refusé sans ticket**, une sous-commande oubliée ou future comprise. Tout changement, réglage GitHub compris, part d'un ticket créé avant.

L'aide et l'aperçu (`--help`, `-h`, `--dry-run` de `repowarden cc`, `git cc`, `git commit`) sont toujours permis : rien n'est commité. Chaque commande d'une ligne shell est vérifiée (`&&`, `;`, `|`…), dans le bon dépôt (`cd`, `git -C`). Un refus vaut pour **toute la ligne** : rien n'en est lancé, pas même les autres commandes (`git add a.txt && git commit …` n'ajoute rien), et le message le dit. Un refus donne la raison et la commande :

```text
✖ repowarden : modification refusée : « main » est une branche protégée.
  → Travailler sur la branche d'un ticket : repowarden ticket <n>
```

## Outils pris en charge

| Outil | Branchement | Projet (`--projet`, défaut) | Utilisateur (`--global`) |
|---|---|---|---|
| [Claude Code](https://code.claude.com/docs/en/hooks) | hook `PreToolUse` (outils `Edit`, `Write`, `MultiEdit`, `NotebookEdit`, `Bash`) : `repowarden guard --format claude` | `.claude/settings.json` | `$CLAUDE_CONFIG_DIR/settings.json` ([défini](https://code.claude.com/docs/en/settings)), sinon `~/.claude/settings.json` |
| [opencode](https://opencode.ai/docs/plugins/) 1.x | plugin, crochet `tool.execute.before` (outils `edit`, `write`, `apply_patch`, `bash`) | `.opencode/plugins/repowarden-garde.js` | `$OPENCODE_CONFIG_DIR/plugins/` ([défini](https://opencode.ai/docs/config/)), sinon `${XDG_CONFIG_HOME:-~/.config}/opencode/plugins/` |
| opencode 2.x (`@opencode/cli`) | plugin `{ id, setup }`, crochet `ctx.tool.hook("execute.before")` (outils `edit`, `write`, `shell`) | `.opencode/plugins/repowarden-garde-v2.js` | même dossier |

Deux fichiers, un par version d'opencode : opencode 1.x prend un module qui a un export par défaut `{ id, setup }` pour un plugin 2.x et n'appelle plus son export 1.x. Chaque version charge les deux ; celui de l'autre version ne fait rien. Essayé avec opencode 1.18.34, 1.19.4 et 2.1.4.

`repowarden agents init --claude` ou `--opencode` pour un seul outil. Relançable : un `settings.json` existant est complété (rien si le hook y est déjà), un plugin modifié est gardé tel quel et signalé. **Le garde-fou suit les mises à jour de repowarden** : un plugin posé par repowarden (première ligne `// Garde-fou repowarden pour opencode…`, l'ancien plugin autonome compris) ou un hook `repowarden guard…` d'une autre forme que l'actuelle est remplacé par le modèle, les autres hooks restant intacts (« garde-fou mis à jour »). Un fichier personnel (sans cet en-tête) n'est jamais écrasé. `repowarden statut` signale un garde-fou périmé, du dépôt ou de l'utilisateur, avec `repowarden agents init` (`--global` pour l'utilisateur) ; `repowarden install` met à jour, sans question, le garde-fou de l'utilisateur déjà branché. Hooks repowarden inactifs (dépôt, ou `--global` sans `repowarden install --global`) : signalé, avec la commande, puisque le garde-fou refusera alors les commits. `repowarden statut` et `repowarden install` signalent un agent présent (`claude` ou `opencode` dans le `PATH`, ou leur dossier de configuration) sans garde-fou branché, ni dans le dépôt ni pour l'utilisateur, avec `repowarden agents init` ; `install` le propose dans un terminal.

### Retirer le garde-fou

```bash
repowarden agents remove             # dépôt ; --global : configuration de l'utilisateur
```

Mêmes options qu'`init` (`--claude`, `--opencode`, `--projet`, `--global`). Seul ce qu'`init` a écrit part : dans `settings.json`, les commandes `repowarden guard` (les autres hooks et réglages restent ; le fichier est supprimé s'il ne contient plus rien) ; chaque plugin opencode s'il est identique à son modèle (modifié, il est gardé et signalé). Relancé, rien à retirer, sans erreur.

### Personnaliser la skill

Si la skill repowarden posée par `repowarden agents init` garde son repère `<!-- repowarden:skill ... -->`, elle est considérée comme posée par repowarden et sera remplacée par le modèle à la prochaine relance d'`agents init`. Pour la personnaliser, retirer cette ligne repère dans `SKILL.md` (Claude Code ou opencode, projet ou global). Une skill sans repère est gardée telle quelle par `agents init` et par `agents retirer`.

## Déléguer un ticket à opencode

`repowarden agents delegate <n>` fait travailler opencode sur un ticket **validé**, en deux temps, sans commande à
lancer à la main ni approbation globale :

```bash
repowarden ticket <n>                      # branche du ticket, si ce n'est pas fait
repowarden agents delegate <n>             # l'agent lit le ticket et présente son plan : rien n'est modifié
repowarden agents delegate <n> --approve   # ta validation : il applique le plan, puis les vérifications tournent
repowarden agents delegate <n> --approve --note "garde x.go : une autre PR le modifie"   # validation avec tes remarques
repowarden agents delegate <n> --status    # état ; --clean retire l'espace isolé
repowarden agents delegate <n> --model fournisseur/modèle   # impose un modèle pour cette délégation
```

- **Préalables** : ticket ouvert, label `validé`, commentaire « Conception retenue » d'un mainteneur, branche du ticket
  sur `origin`. La mission de l'agent (`MISSION.md`) est tirée du ticket et de cette conception ; elle liste les
  commandes autorisées et rappelle qu'un refus ne concerne que la commande refusée.
- **Espace isolé** : worktree Git dans `.git/repowarden/delegations/<n>/work`, sur la branche du ticket. Ton arbre de
  travail n'est pas touché ; le plan, la session, le journal et les vérifications sont gardés à côté.
- **Agent borné** : modèle versionné `hooks/agents/opencode-delegate.md`. Tout est refusé sauf la lecture, la
  modification dans l'espace isolé, les commandes Git en lecture, les commandes de lecture inoffensives (`ls`,
  `cat`, `cd`, `pwd`, `echo`, `sed -n` mais pas `sed -n -i`, …), `git rm <chemin>` / `git rm -r <chemin>` et celles
  du projet (`delegateCommands` dans `.repowarden.conf`) ; `git commit`, `git push`, changement de branche, `gh`,
  `rm -rf` et `git rm --cached` restent toujours refusés.
- **Bac à sable système** (`delegateSandbox`, #635) : l'agent tourne isolé, sous `sandbox-exec` (macOS) ou `bwrap`
  (Linux). Il ne lit aucun identifiant du poste (`~/.ssh`, `~/.gnupg`, `~/.aws`, `~/.kube`, `~/.docker`,
  `~/.config/gh`, `~/.netrc`, trousseau macOS…) et n'écrit que dans son espace de délégation, les dossiers temporaires
  et les caches des outils (opencode, Go, npm) ; les hooks et la config Git du dépôt restent en lecture seule. Le réseau
  n'est pas filtré (le modèle est distant) : le texte d'un ticket peut encore pousser l'agent à envoyer ce qu'il lit
  dans le dépôt. `auto` (défaut) isole quand l'outil existe et avertit sinon (Windows, `bwrap` absent ou espaces de
  noms utilisateur interdits) ; `required` refuse de lancer l'agent sans isolation ; `off` la retire.
- **Validation** : sans `--approve`, rien n'est modifié. `--note "<remarques>"` (seulement avec `--approve`)
  transmet tes remarques de relecture du plan avec la validation ; elles priment sur le plan présenté, sans tout
  refaire pour une correction. Les vérifications (`delegateVerify`) sont lancées par
  repowarden, pas par l'agent, et leur sortie est gardée. Après le second temps, repowarden affiche le bilan des appels
  `shell` du journal (réussis/refusés) et avertit pour chaque `delegateCommands` jamais lancée.
- **Après** : relis (`git -C .git/repowarden/delegations/<n>/work diff`), puis `repowarden cc` dans l'espace isolé,
  push et PR, comme pour un travail fait à la main.
- **Modèles** : `delegateModels` (`.repowarden.conf`) est une liste ordonnée de modèles opencode au format
  `fournisseur/modèle`, séparés par des virgules (par exemple les modèles de `~/.config/opencode/opencode.jsonc`).
  Chaque nouvelle délégation prend le modèle suivant en tourniquet : l'index du dernier modèle utilisé est gardé dans
  `.git/repowarden/delegations/rotation`, partagé par toutes les délégations du dépôt (index absent ou corrompu : on
  repart du début). Le modèle retenu est écrit dans `.git/repowarden/delegations/<n>/model` et **repris tel quel par
  `--approve`** (même session) : `--status` l'affiche. `--model fournisseur/modèle` impose un modèle pour une
  délégation, hors tourniquet. Liste vide ou absente : aucun `--model` n'est passé, comportement inchangé.
- **Échec d'un modèle** (premier temps seulement) : code non nul, ou aucune session dans la sortie. Le modèle suivant
  est tenté, au plus une fois par modèle ; chaque essai est noté dans `journal.log` avec son modèle et son code, et le
  premier temps affiche le modèle utilisé et les modèles écartés. Si tous échouent, erreur avec le journal. Au second
  temps (`--approve`), pas de changement de modèle : l'échec est rendu tel quel, avec le journal.

## Vérificateur : `repowarden guard`

Un seul vérificateur pour tous les outils : il lit l'action sur l'entrée standard (JSON) et répond par son code de sortie.

| Code | Sens | Effet |
|---|---|---|
| 0 | permis | l'action s'exécute |
| 2 | refusé | Claude Code bloque l'appel et transmet le message à l'agent ; le plugin opencode lève une erreur avec ce message |
| autre | garde-fou en panne (jq absent, JSON illisible) | rien n'est bloqué : un avertissement seulement |

Formats : `--format claude` (`tool_name`, `tool_input`, `cwd` : entrée du hook `PreToolUse`), `--format opencode` (défaut : `tool`, `args`, `cwd`).

## Consignes de code

Toute nouvelle fonction a, juste au-dessus, une à deux lignes qui disent ce qu'elle fait et **pourquoi**, sans paraphraser le code : des fonctionnalités documentées dans le code, sans gros blocs de commentaires. À reprendre dans les consignes du projet (`AGENTS.md`, `CLAUDE.md`…) ; le pre-commit et la CI signalent les oublis ([fonctions sans commentaire](hooks.md#fonctions-sans-commentaire)).

## Carte du projet

**Avant de modifier un fichier X : `repowarden carte X`.** L'agent lit l'extrait utile au lieu d'explorer le dépôt : les fonctions de X et leur pourquoi, les tests qui le couvrent (à écrire d'abord, puis à relancer, avec la commande), les tickets qui l'ont modifié et leur conception ([carte du projet](carte.md)). `repowarden carte <fonction>` et `repowarden carte '#<n>'` aussi. À reprendre dans les consignes du projet (`AGENTS.md`, `CLAUDE.md`…). Un refus de modification du garde-fou le rappelle :

```text
✖ repowarden : modification refusée : « main » est une branche protégée.
  → Travailler sur la branche d'un ticket : repowarden ticket <n>
  → Avant de modifier bin/guard, une fois sur la bonne branche : repowarden carte bin/guard (fonctions, tests, tickets)
```

## Limites

- **Filet, pas mur** : les hooks git et la vérification `ticket` en CI restent la protection. Une modification faite par le shell (`sed -i`, redirection `>`, script) n'est pas vue avant le commit, où les hooks la vérifient.
- **Chemins protégés : la garde fiable est au commit.** Le hook d'outil ne voit que les chemins en clair dans l'action (édition, redirection, commandes de fichiers usuelles) ; un script, un `sed -i` obscur ou une génération les modifie sans qu'il le sache. Le **pre-commit** refuse donc tout commit d'agent dont l'index touche un motif de `agentsProtectedPaths`. Il reconnaît l'agent à l'environnement du commit : `CLAUDECODE` (posée par Claude Code), `OPENCODE` (posée par opencode, héritée par ses commandes shell) ou `REPOWARDEN_AGENT=1` (explicite : à exporter par tout autre lanceur d'agent, `devzone agent` et `claude -p` compris). Un humain dans un terminal, sans ces variables, commite comme avant.
- **Écritures GitHub** : seules celles de `gh` sont vues, et seulement depuis un dépôt repowarden : `gh -R …` lancé hors d'un tel dépôt n'est pas vu ; l'interface web et `curl` vers l'API non plus.
- **Lecture d'une ligne shell** : découpage simple (sans interpréter les guillemets ni les sous-shells) ; une commande cachée dans `bash -c "…"` ou une variable n'est pas vue.
- **Prérequis** : `repowarden` dans le `PATH` (`npm install -g repowarden`) et [jq](https://jqlang.org). Sinon, rien n'est bloqué (le garde-fou ne bloque jamais un agent par une panne).
- **opencode** : l'API des plugins évolue. En 1.x, le crochet documenté `tool.execute.before` ; en 2.x, `ctx.tool.hook("execute.before")`, établi par essai (pas encore documenté). Un plugin repowarden posé avant le plugin 2.x est signalé périmé par `repowarden statut` et complété par `repowarden agents init`.
- **Autres outils** (Cursor, Gemini CLI…) : pas encore pris en charge ; seuls les hooks et la CI s'appliquent.
