#!/usr/bin/env bash
# Kubernetes (kustomize) : prettier sur les manifestes, rendu kustomize +
# validation des schémas (kubeconform, lu sur stdin : il ignore les fichiers
# sans extension .yaml) au push / en CI.
register kubernetes "kustomization.yaml kustomization.yml Kustomization" '\.ya?ml$'

# prettier vient de l'outillage Node : hors d'un projet Node (dépôt Go, Java…), son absence n'est pas une
# erreur, comme pour un README isolé ; il formate quand même les manifestes s'il est installé.
kubernetes_format() {
    if find_up package.json >/dev/null; then
        node_format "$@"
    else
        STANDALONE=1 node_format "$@"
    fi
}

kubernetes_test() {
    local rendered rc=0
    rendered="$(mktemp)"
    if has kubectl; then
        step_t lang.kubernetes.1
        kubectl kustomize . >"$rendered" || rc=1
    elif has kustomize; then
        step_t lang.kubernetes.2
        kustomize build . >"$rendered" || rc=1
    else
        warn_t lang.kubernetes.3
        rm -f "$rendered"
        return 0
    fi
    if [ "$rc" = 0 ] && has kubeconform; then
        step_t lang.kubernetes.4
        kubeconform -strict -summary -ignore-missing-schemas -cache "$(kubeconform_cache)" <"$rendered" || rc=1
    fi
    rm -f "$rendered"
    return "$rc"
}
