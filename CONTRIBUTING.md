# Contribuer

Règles de travail (tickets, commits, interdits) : [`AGENTS.md`](https://github.com/simdevWarden/repowarden/blob/develop/AGENTS.md), à lire avant tout changement.

## Mise en place

```bash
brew install bats-core shellcheck actionlint gitleaks   # ou équivalents apt / winget
./install.sh   # hooks repowarden sur ce dépôt (il se teste lui-même)
```

## Avant chaque PR

```bash
shellcheck bin/* ci/*.sh ci/tickets/*.sh hooks/pre-commit hooks/prepare-commit-msg hooks/commit-msg hooks/pre-push hooks/post-checkout hooks/post-merge hooks/lib/*.sh hooks/lib/i18n/*.sh hooks/lang/*.sh install.sh
actionlint .github/workflows/*.yml
bats test/                      # tests unitaires et d'intégration
test/e2e/run.sh python go       # tests réels (les langages dont l'outillage est installé)
```

La CI relance tout sur Linux, macOS et Windows, plus un job e2e par langage avec son vrai outillage.

Les tests touchés tournent aussi sous **bash 3.2** (`/bin/bash` de macOS en tête du `PATH`). Sans bash 3.2 sur le poste (Linux, conteneur devzone), ce sont les jobs macOS de la CI qui le couvrent : les surveiller (`repowarden pr checks <n>`) et ne déclarer le travail fini qu'une fois verts. Facultatif, pour essayer avant la CI, bash 3.2 compilé localement (vérifié sous Ubuntu 24.04, gcc 13 ; `bison` requis, le parseur livré est périmé) :

```bash
curl -fsSLO https://ftp.gnu.org/gnu/bash/bash-3.2.57.tar.gz && tar xzf bash-3.2.57.tar.gz && cd bash-3.2.57
./configure --build="$(uname -m)-unknown-linux-gnu" --without-bash-malloc \
  CFLAGS="-O2 -std=gnu89 -Wno-implicit-function-declaration -Wno-implicit-int -Wno-incompatible-pointer-types -Wno-int-conversion"
make && mkdir -p ~/bash32 && cp bash ~/bash32/
PATH="$HOME/bash32:$PATH" bats test/<fichier>.bats   # bats suit le bash du PATH
```

## Version Go (migration en cours, ticket #627)

repowarden passe de bash à Go par étapes. Le binaire `repowarden` (`cmd/repowarden`) exécute les commandes déjà
portées et confie les autres au point d'entrée bash `bin/repowarden`, avec les mêmes arguments, entrées, sorties et
code de retour : l'usage ne change à aucune étape.

- **Distribution** : le paquet npm embarque un binaire par plateforme (`dist/`, construit à la publication par
  `go run ./tools/dist`) ; `bin/repowarden.js` lance celui de la machine, ou le point d'entrée bash s'il n'y en a pas.
- **Source unique des textes** : les catalogues `hooks/lib/i18n/*.sh`, lus par bash et par Go (test de parité).
- **Tests** : `go vet ./... && go test ./...` (CI : Linux, macOS, Windows) ; les tests bats restent le contrat de bout
  en bout jusqu'au portage de chaque commande.

```bash
go test ./...                    # tests Go
go run ./tools/dist              # binaires de toutes les plateformes dans dist/
node bin/repowarden.js --version # comme après npm install -g
go build -o dist/repowarden ./cmd/repowarden && REPOWARDEN_TEST_BIN=$PWD/dist/repowarden bats test/   # bats contre le binaire Go (CI)
```

Commandes portées : `run list|rerun`, `pr label|checks|body`, `ticket comment|label`, `bot` (GitHub et GitLab), `migrate` (et leurs anciens noms `run-list`…).

## Conventions

- **Branches** : `<type>/<sujet>` (`feat/helm-unittest`, `fix/windows-paths`).
- **Commits** : [Conventional Commits](https://www.conventionalcommits.org). Le type détermine la version publiée : `fix` → correctif, `feat` → mineure, `!` → majeure.
- **Bash 3.2** (macOS) : pas de tableaux associatifs ni de `mapfile`. Dans les fonctions appelées par fichier, pas de sous-processus (`$(…)`) : résultat dans `REPLY`. Dans un test bats, une condition s'écrit `[[ … ]] || false` (sinon `set -e` ignore son échec sous bash 3.2 et le test passe à tort ; contrôlé par `test/test_names.bats`).
- **Noms de tests bats en ASCII** (bats Windows ignore les autres). Dans `languages.bats`, le nom commence par un préfixe couvert par les filtres Windows de `ci.yml` (`detection`, `format`, `pre-push`…) : un test vérifie qu'aucun n'est oublié.
- **Performance** : chaque création de processus coûte 20 à 50 ms sous Windows. Lire la config avec `cfg_r` (sans sous-shell), réutiliser `GIT_TOPLEVEL`, éviter `$(…)` dans les boucles.
- Un outil absent n'est **jamais bloquant** côté poste (`warn` / `tool_missing`) ; le mode strict de la CI le rend bloquant.

## Tests contre GitHub

`test/gh/` lance pour de vrai chaque commande qui appelle `gh` (`ticket`, `tickets sync`, `pr`, `run`) contre un dépôt de test, remis à zéro à chaque passage (tickets et PR fermés, branches supprimées). Workflow `integration-gh.yml` : sur `develop` et à la demande, jamais sur une PR ; sauté (job vert) tant que rien n'est configuré.

- **Dépôt de test** : initialisé (README), topic `repowarden-it` (sans lui, rien n'est fait) ; un workflow trivial (`on: [push, pull_request]`, une étape `run: "true"`) donne des runs à `run list`.
- **Variable** `REPOWARDEN_IT_REPO` (`propriétaire/nom`) et **secret** `REPOWARDEN_IT_TOKEN` : jeton fine-grained limité au dépôt de test (Contents, Issues, Pull requests en écriture ; Actions en lecture).
- En local, `gh` connecté : `REPOWARDEN_IT_REPO=propriétaire/nom bats test/gh/`.

## Tests contre GitLab

`test/gitlab/` lance pour de vrai chaque commande qui parle à GitLab via la couche forge (`forge.bats`), contre un projet de test sur une instance GitLab dédiée. S'exécute avec :

```bash
REPOWARDEN_IT_GITLAB_URL=http://gitlab.localhost:8929
REPOWARDEN_IT_GITLAB_TOKEN=jeton-root bats test/gitlab/
```

- **Module devzone** : instance GitLab http://gitlab.localhost:8929, jeton root dans les secrets du module, rien laissé sur l'instance à la fin de chaque passage (teardown_file supprime le projet créé).
- **Variables** `REPOWARDEN_IT_GITLAB_URL` et **secret** `REPOWARDEN_IT_GITLAB_TOKEN` : l'URL peut commencer par `http://` (alors `REPOWARDEN_GITLAB_INSECURE_HTTP=1`) ou `https://` ; le jeton doit avoir accès aux projets Issues, MR, branches.
- En local, la variable d'environnement doit être déclarée : `REPOWARDEN_IT_GITLAB_URL=… REPOWARDEN_IT_GITLAB_TOKEN=… bats test/gitlab/`.

Chaque PR d'une étape de #531 fait passer `bats test/gitlab/` et note le résultat sur la PR. Si docs/ a une page sur les tests d'intégration (cherche « test/gh »), même ajout.

## Ajouter un langage ou un outil

1. `hooks/lang/<nom>.sh` : `register`, `<nom>_format`, `<nom>_test` (voir `docs/technologies.md`).
2. `test/e2e/<nom>/` : `project/` (sain), `bad/` (mal formaté), `break/` (tests cassés), `keep/` (à ne pas modifier), `e2e.env`.
3. Ajouter `<nom>` à la matrice de `.github/workflows/e2e.yml` avec l'installation de son outillage.
4. Mettre à jour le tableau de `docs/technologies.md`.

## Branches et releases

- Les PR visent **`develop`** (branche par défaut) ; une PR ouverte vers `main` est reciblée automatiquement. **Seul `develop` entre dans `main`**, par la PR de livraison, toujours avec une approbation humaine.
- À chaque merge sur `develop` : une **préversion** `vX.Y.Z-next.N` (npm `next`) et la **PR de livraison** `develop` → `main` tenue à jour (version à venir, notes). La merger, en merge commit, publie : tag `vX.Y.Z`, release GitHub (notes de version), `v4`, npm `latest`, site. Aucun fichier n'est écrit : la version est portée par le tag.
- Détail : [Versions et releases, mode tag](https://simdevwarden.github.io/repowarden/releases/#flux-develop-main-mode-tag-recommande).
