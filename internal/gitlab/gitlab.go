// Package gitlab parle à l'API REST v4 de GitLab (gitlab.com ou instance auto-hébergée) pour le bot d'organisation
// (ticket #626).
//
// Pourquoi : le bot tient les projets GitLab comme les dépôts GitHub (adoption par .repowarden.conf, protection de
// la branche par défaut, rapport) ; un client HTTP de la bibliothèque standard suffit, sans glab ni curl.
package gitlab

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Client : Base est l'adresse de l'API (https://<hôte>/api/v4), Token un jeton de portée api.
type Client struct {
	Base  string
	Token string
	HTTP  *http.Client
}

// Project : projet tenu par le bot.
type Project struct {
	Path          string `json:"path_with_namespace"`
	DefaultBranch string `json:"default_branch"`
	Archived      bool   `json:"archived"`
}

// Enc encode un chemin de projet, de branche ou de fichier pour l'API (tout sauf les caractères non réservés).
func Enc(s string) string { return url.PathEscape(s) }

// Error : réponse HTTP en échec, texte court pour le rapport (jamais le jeton).
type Error struct {
	Method, Path string
	Status       int
	Message      string
}

func (e *Error) Error() string {
	msg := fmt.Sprintf("%s %s : HTTP %d", e.Method, e.Path, e.Status)
	// GitLab répète souvent le code (« 403 Forbidden ») : pas deux fois
	if m := strings.TrimPrefix(e.Message, strconv.Itoa(e.Status)+" "); m != "" {
		msg += " " + m
	}
	return msg
}

// NotFound : ressource absente (404).
func NotFound(err error) bool {
	e, ok := err.(*Error)
	return ok && e.Status == http.StatusNotFound
}

func (c *Client) do(method, path string, form url.Values) ([]byte, error) {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequest(method, strings.TrimSuffix(c.Base, "/")+"/"+path, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("PRIVATE-TOKEN", c.Token)
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s %s : %v", method, strings.SplitN(path, "?", 2)[0], err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		var m struct {
			Message any `json:"message"`
			Error   any `json:"error"`
		}
		_ = json.Unmarshal(data, &m)
		text := ""
		for _, v := range []any{m.Message, m.Error} {
			if v != nil && text == "" {
				text = strings.TrimSpace(fmt.Sprint(v))
			}
		}
		return nil, &Error{Method: method, Path: strings.SplitN(path, "?", 2)[0], Status: resp.StatusCode, Message: text}
	}
	return data, nil
}

func (c *Client) getJSON(path string, out any) error {
	data, err := c.do(http.MethodGet, path, nil)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

// Projects : projets du groupe (sous-groupes compris), sinon ceux où le jeton est Maintainer ; archivés et projets
// vides (sans branche par défaut) exclus. Toutes les pages (100 par page).
func (c *Client) Projects(group string) ([]Project, error) {
	base := "projects?membership=true&min_access_level=40&archived=false"
	if group != "" {
		base = "groups/" + Enc(group) + "/projects?include_subgroups=true&archived=false"
	}
	var all []Project
	for page := 1; ; page++ {
		var batch []Project
		if err := c.getJSON(base+"&per_page=100&page="+strconv.Itoa(page), &batch); err != nil {
			return nil, err
		}
		for _, p := range batch {
			if p.DefaultBranch != "" && !p.Archived {
				all = append(all, p)
			}
		}
		if len(batch) < 100 {
			return all, nil
		}
	}
}

// Project : un projet (branche par défaut).
func (c *Client) Project(path string) (Project, error) {
	var p Project
	err := c.getJSON("projects/"+Enc(path), &p)
	return p, err
}

// RawFile : contenu d'un fichier du projet à la référence ref ; found=false s'il n'existe pas.
func (c *Client) RawFile(path, file, ref string) ([]byte, bool, error) {
	data, err := c.do(http.MethodGet, "projects/"+Enc(path)+"/repository/files/"+Enc(file)+"/raw?ref="+url.QueryEscape(ref), nil)
	if NotFound(err) {
		return nil, false, nil
	}
	return data, err == nil, err
}

type accessLevels []struct {
	AccessLevel int `json:"access_level"`
}

func (l accessLevels) only(level int) bool { return len(l) == 1 && l[0].AccessLevel == level }

type protectedBranch struct {
	Push           accessLevels `json:"push_access_levels"`
	Merge          accessLevels `json:"merge_access_levels"`
	AllowForcePush bool         `json:"allow_force_push"`
}

// Règles attendues : branche par défaut protégée (push : mainteneurs ; fusion : développeurs ; jamais de push forcé)
// ; projet : fusion seulement avec un pipeline réussi et toutes les discussions résolues, branche source supprimée.
const (
	levelDeveloper  = 30
	levelMaintainer = 40
)

func (b protectedBranch) ok() bool {
	return b.Push.only(levelMaintainer) && b.Merge.only(levelDeveloper) && !b.AllowForcePush
}

type mergeSettings struct {
	PipelineMustSucceed bool `json:"only_allow_merge_if_pipeline_succeeds"`
	DiscussionsResolved bool `json:"only_allow_merge_if_all_discussions_are_resolved"`
	RemoveSourceBranch  bool `json:"remove_source_branch_after_merge"`
}

func (s mergeSettings) ok() bool {
	return s.PipelineMustSucceed && s.DiscussionsResolved && s.RemoveSourceBranch
}

// ProtectionUpToDate : protection du projet à jour (lecture seule).
func (c *Client) ProtectionUpToDate(path, branch string) (bool, error) {
	var b protectedBranch
	if err := c.getJSON("projects/"+Enc(path)+"/protected_branches/"+Enc(branch), &b); err != nil {
		if NotFound(err) {
			return false, nil
		}
		return false, err
	}
	if !b.ok() {
		return false, nil
	}
	var s mergeSettings
	if err := c.getJSON("projects/"+Enc(path), &s); err != nil {
		return false, err
	}
	return s.ok(), nil
}

// Protect applique la protection. Une branche protégée autrement est déprotégée puis reprotégée : l'API ne modifie
// pas les niveaux d'accès en place.
func (c *Client) Protect(path, branch string) error {
	p := "projects/" + Enc(path)
	if _, err := c.do(http.MethodPut, p, url.Values{
		"only_allow_merge_if_pipeline_succeeds":            {"true"},
		"only_allow_merge_if_all_discussions_are_resolved": {"true"},
		"remove_source_branch_after_merge":                 {"true"},
	}); err != nil {
		return err
	}
	var b protectedBranch
	err := c.getJSON(p+"/protected_branches/"+Enc(branch), &b)
	switch {
	case err == nil && b.ok():
		return nil
	case err == nil:
		if _, err := c.do(http.MethodDelete, p+"/protected_branches/"+Enc(branch), nil); err != nil {
			return err
		}
	case !NotFound(err):
		return err
	}
	_, err = c.do(http.MethodPost, p+"/protected_branches", url.Values{
		"name":               {branch},
		"push_access_level":  {strconv.Itoa(levelMaintainer)},
		"merge_access_level": {strconv.Itoa(levelDeveloper)},
		"allow_force_push":   {"false"},
	})
	return err
}

// Report publie body dans l'issue ouverte de titre title du projet (créée si absente) ; renvoie son numéro (iid)
// si elle existait, 0 si elle vient d'être créée.
func (c *Client) Report(project, title string, body []byte) (int, error) {
	p := "projects/" + Enc(project)
	var issues []struct {
		IID   int    `json:"iid"`
		Title string `json:"title"`
	}
	if err := c.getJSON(p+"/issues?state=opened&in=title&per_page=100&search="+url.QueryEscape(title), &issues); err != nil {
		return 0, err
	}
	for _, i := range issues {
		if i.Title == title {
			_, err := c.do(http.MethodPut, p+"/issues/"+strconv.Itoa(i.IID), url.Values{"description": {string(body)}})
			return i.IID, err
		}
	}
	_, err := c.do(http.MethodPost, p+"/issues", url.Values{"title": {title}, "description": {string(body)}})
	return 0, err
}

// OpenMergeRequest : une MR ouverte depuis la branche source existe-t-elle ?
func (c *Client) OpenMergeRequest(project, source string) (bool, error) {
	var mrs []struct {
		IID int `json:"iid"`
	}
	err := c.getJSON("projects/"+Enc(project)+"/merge_requests?state=opened&source_branch="+url.QueryEscape(source), &mrs)
	return len(mrs) > 0, err
}

// CreateMergeRequest ouvre une MR vers la branche par défaut du projet, branche source supprimée à la fusion.
func (c *Client) CreateMergeRequest(project, source, title, description string) error {
	p, err := c.Project(project)
	if err != nil {
		return err
	}
	_, err = c.do(http.MethodPost, "projects/"+Enc(project)+"/merge_requests", url.Values{
		"title": {title}, "description": {description}, "source_branch": {source},
		"target_branch": {p.DefaultBranch}, "remove_source_branch": {"true"},
	})
	return err
}
