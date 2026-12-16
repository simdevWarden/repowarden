#!/usr/bin/env bats
# Ticket #642 : MegaLinter sort de l'action principale pour ne plus télécharger
# son image quand il est désactivé. Ces tests lisent les fichiers, sans réseau.

@test "action.yml : aucune reference oxsecurity/megalinter, entree megalinter conservee" {
    cd "$BATS_TEST_DIRNAME/.."
    run grep -n "oxsecurity/megalinter" action.yml
    [ -z "$output" ] || { echo "Reference oxsecurity encore dans action.yml :"; echo "$output"; return 1; }
    grep -q "^  megalinter:" action.yml || { echo "Entree megalinter absente de action.yml"; return 1; }
}

@test "action.yml : megalinter: true affiche un avertissement vers l'action separee" {
    cd "$BATS_TEST_DIRNAME/.."
    grep -q "if: inputs.megalinter == 'true'" action.yml || { echo "Etape conditionnee megalinter absente"; return 1; }
    grep -q "simdevWarden/repowarden/megalinter" action.yml || { echo "Avertissement vers l'action separee absent"; return 1; }
    # L'image ne doit plus etre tiree : aucune etape uses: vers megalinter ici
    run grep -nE "^[[:space:]]*uses:.*megalinter" action.yml
    [ -z "$output" ] || { echo "Etape uses megalinter encore dans action.yml :"; echo "$output"; return 1; }
}

@test "megalinter/action.yml : image oxsecurity epinglee par empreinte et trois variables" {
    cd "$BATS_TEST_DIRNAME/.."
    [ -f megalinter/action.yml ] || { echo "megalinter/action.yml absent"; return 1; }
    grep -Eq "uses: oxsecurity/megalinter@[0-9a-f]{40} # v[0-9.]+" megalinter/action.yml || { echo "Empreinte de 40 caracteres hexa attendue"; return 1; }
    grep -q 'VALIDATE_ALL_CODEBASE: "false"' megalinter/action.yml || { echo "Variable VALIDATE_ALL_CODEBASE absente"; return 1; }
    grep -q 'DEFAULT_BRANCH: ${{ github.event.repository.default_branch }}' megalinter/action.yml || { echo "Variable DEFAULT_BRANCH absente"; return 1; }
    grep -q 'GITHUB_TOKEN: ${{ github.token }}' megalinter/action.yml || { echo "Variable GITHUB_TOKEN absente"; return 1; }
}
