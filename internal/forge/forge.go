// Package forge reconnaît la plateforme de gestion de version du dépôt courant, comme forge_init
// (hooks/lib/forge.sh) : github, gitlab, bitbucket, gitea ou other.
//
// Pourquoi : les commandes portées en Go (migrer, puis proteger…) choisissent GitHub (gh) ou GitLab (API REST)
// exactement comme leur version bash.
package forge

import (
	"net/http"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/simdevWarden/repowarden/internal/gitlab"
)

// Forge : plateforme du dépôt ; pour GitLab, hôte et chemin du projet.
type Forge struct {
	Name    string // github, gitlab, bitbucket, gitea, other
	Host    string // GitLab : hôte (REPOWARDEN_GITLAB_HOST > CI_SERVER_HOST > repowarden.gitlabHost > gitlab.com)
	Project string // GitLab : chemin du projet (groupe/projet), tiré du remote origin
}

// Detect : REPOWARDEN_FORGE, sinon le réglage forge (ou platform), sinon les variables de la CI, sinon l'adresse
// du remote origin (domaine interne reconnu s'il contient gitlab, gitea…). localCfg ne lit que le git config (local,
// global) : l'hôte GitLab, destination du jeton, ne vient jamais du .repowarden.conf versionné d'un dépôt cloné.
func Detect(getenv func(string) string, cfg, localCfg func(key, def string) string, dir string) Forge {
	name := getenv("REPOWARDEN_FORGE")
	if name == "" {
		name = cfg("forge", "")
	}
	if name == "" {
		name = cfg("platform", "")
	}
	origin := originURL(dir)
	if name == "" {
		switch {
		case getenv("GITHUB_ACTIONS") != "":
			name = "github"
		case getenv("GITLAB_CI") != "":
			name = "gitlab"
		case getenv("BITBUCKET_BUILD_NUMBER") != "":
			name = "bitbucket"
		case getenv("GITEA_ACTIONS") != "" || getenv("FORGEJO_ACTIONS") != "":
			name = "gitea"
		default:
			switch {
			case strings.Contains(origin, "github"):
				name = "github"
			case strings.Contains(origin, "gitlab"):
				name = "gitlab"
			case strings.Contains(origin, "bitbucket"):
				name = "bitbucket"
			case strings.Contains(origin, "gitea"), strings.Contains(origin, "forgejo"), strings.Contains(origin, "codeberg"):
				name = "gitea"
			default:
				name = "other"
			}
		}
	}
	f := Forge{Name: name}
	if name == "gitlab" {
		for _, h := range []string{getenv("REPOWARDEN_GITLAB_HOST"), getenv("CI_SERVER_HOST"), localCfg("gitlabHost", ""), "gitlab.com"} {
			if h != "" {
				f.Host = h
				break
			}
		}
		f.Project = ProjectPath(origin)
	}
	return f
}

// ProjectPath : chemin du projet tiré d'une adresse de dépôt (https://hôte/g/p.git, git@hôte:g/p.git).
func ProjectPath(url string) string {
	switch {
	case strings.Contains(url, "://"):
		url = url[strings.Index(url, "://")+3:]
		if i := strings.Index(url, "/"); i >= 0 {
			url = url[i+1:]
		}
	case strings.Contains(url, "@") && strings.Contains(url, ":"):
		url = url[strings.Index(url, ":")+1:]
	}
	return strings.TrimSuffix(url, ".git")
}

// GitLab : client de l'API du projet (CI_API_V4_URL en CI, sinon https://<hôte>/api/v4 ; http avec
// REPOWARDEN_GITLAB_INSECURE_HTTP=1), jeton REPOWARDEN_GITLAB_TOKEN ; nil sans jeton.
func (f Forge) GitLab(getenv func(string) string) *gitlab.Client {
	token := getenv("REPOWARDEN_GITLAB_TOKEN")
	if token == "" || !hostPattern.MatchString(f.Host) {
		return nil
	}
	base := getenv("CI_API_V4_URL")
	if base == "" {
		base = "https://" + f.Host + "/api/v4"
	}
	if getenv("REPOWARDEN_GITLAB_INSECURE_HTTP") == "1" {
		base = strings.Replace(base, "https:", "http:", 1)
	}
	return &gitlab.Client{Base: base, Token: token, HTTP: &http.Client{Timeout: 60 * time.Second}}
}

// hostPattern : nom d'hôte simple, port facultatif ; rien d'autre ne peut composer l'adresse de l'API (chemin,
// identifiants, schéma) qui reçoit le jeton.
var hostPattern = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?(:[0-9]{1,5})?$`)

func originURL(dir string) string {
	cmd := exec.Command("git", "remote", "get-url", "origin")
	cmd.Dir = dir
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}
