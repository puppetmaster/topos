// Package github relie topo à un compte GitHub sans clé SSH ni jeton à copier :
// connexion par code (« device flow » d'OAuth, comme gh auth login), puis quelques
// appels à l'API (compte, dépôt, GitHub Pages) et l'en-tête qui donne à git l'accès
// au dépôt le temps d'une commande.
//
// Le jeton ne quitte jamais la machine que vers github.com : il est rangé dans un
// fichier lisible par l'utilisateur seul (Store), jamais renvoyé au navigateur,
// jamais écrit dans une adresse de dépôt ni dans la configuration de git.
package github

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"golang.org/x/crypto/nacl/box"
)

// Scope : droits demandés. repo : créer les dépôts, envoyer les données et le site ;
// workflow : installer le workflow de publication automatique dans le dépôt des données.
const Scope = "repo workflow"

// Erreurs de l'attente de la connexion (PollDevice).
var (
	ErrPending  = i18n.New("en attente de la validation sur GitHub")
	ErrSlowDown = i18n.New("trop de demandes : ralentir")
	ErrExpired  = i18n.New("le code a expiré : recommencez")
	ErrDenied   = i18n.New("connexion refusée sur GitHub")
	ErrNotFound = i18n.New("introuvable sur GitHub")
	ErrAuth     = i18n.New("accès GitHub refusé : reconnectez-vous")
)

// Client : adresses de GitHub (remplaçables pour les tests) et client HTTP.
type Client struct {
	Web  string // https://github.com
	API  string // https://api.github.com
	HTTP *http.Client
}

// New : client de github.com.
func New() *Client {
	return &Client{Web: "https://github.com", API: "https://api.github.com", HTTP: &http.Client{Timeout: 30 * time.Second}}
}

// DeviceCode : code à saisir par l'utilisateur sur VerificationURI.
type DeviceCode struct {
	DeviceCode      string `json:"device_code"`
	UserCode        string `json:"user_code"`
	VerificationURI string `json:"verification_uri"`
	ExpiresIn       int    `json:"expires_in"`
	Interval        int    `json:"interval"`
}

// StartDevice demande un code de connexion pour l'application clientID.
func (c *Client) StartDevice(ctx context.Context, clientID string) (DeviceCode, error) {
	var d DeviceCode
	err := c.form(ctx, "/login/device/code", url.Values{"client_id": {clientID}, "scope": {Scope}}, &d)
	if err != nil {
		return d, err
	}
	if d.DeviceCode == "" || d.UserCode == "" || !strings.HasPrefix(d.VerificationURI, "https://") {
		return d, i18n.New("réponse de GitHub inattendue")
	}
	if d.Interval < 1 {
		d.Interval = 5
	}
	return d, nil
}

// PollDevice demande une fois si le code a été validé : le jeton, ou ErrPending,
// ErrSlowDown, ErrExpired, ErrDenied.
func (c *Client) PollDevice(ctx context.Context, clientID, deviceCode string) (string, error) {
	var r struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
		Desc        string `json:"error_description"`
	}
	err := c.form(ctx, "/login/oauth/access_token", url.Values{"client_id": {clientID}, "device_code": {deviceCode},
		"grant_type": {"urn:ietf:params:oauth:grant-type:device_code"}}, &r)
	if err != nil {
		return "", err
	}
	switch r.Error {
	case "":
		if r.AccessToken == "" {
			return "", i18n.New("réponse de GitHub sans jeton")
		}
		return r.AccessToken, nil
	case "authorization_pending":
		return "", ErrPending
	case "slow_down":
		return "", ErrSlowDown
	case "expired_token":
		return "", ErrExpired
	case "access_denied":
		return "", ErrDenied
	default:
		return "", i18n.Errorf("GitHub : %s", firstNonEmpty(r.Desc, r.Error))
	}
}

// AuthorizeURL : page « Authorize » de GitHub, qui renvoie le navigateur vers redirect (flux web, avec PKCE).
func (c *Client) AuthorizeURL(clientID, redirect, state, challenge string) string {
	return c.Web + "/login/oauth/authorize?" + url.Values{"client_id": {clientID}, "redirect_uri": {redirect}, "scope": {Scope},
		"state": {state}, "code_challenge": {challenge}, "code_challenge_method": {"S256"}}.Encode()
}

// ExchangeCode échange le code rendu par AuthorizeURL contre un jeton. GitHub exige le secret de l'application, même
// avec PKCE.
func (c *Client) ExchangeCode(ctx context.Context, clientID, secret, code, redirect, verifier string) (string, error) {
	var r struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
		Desc        string `json:"error_description"`
	}
	err := c.form(ctx, "/login/oauth/access_token", url.Values{"client_id": {clientID}, "client_secret": {secret}, "code": {code},
		"redirect_uri": {redirect}, "code_verifier": {verifier}}, &r)
	if err != nil {
		return "", err
	}
	if r.Error != "" {
		return "", i18n.Errorf("GitHub : %s", firstNonEmpty(r.Desc, r.Error))
	}
	if r.AccessToken == "" {
		return "", i18n.New("réponse de GitHub sans jeton")
	}
	return r.AccessToken, nil
}

func (c *Client) form(ctx context.Context, path string, v url.Values, out any) error {
	req, err := http.NewRequestWithContext(ctx, "POST", c.Web+path, strings.NewReader(v.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return i18n.Errorf("GitHub injoignable : %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode == 404 && path == "/login/device/code" {
		return i18n.New("GitHub ne connaît pas l'application de topo (identifiant TOPO_GITHUB_CLIENT_ID erroné, ou connexion par code non activée)")
	}
	if resp.StatusCode != 200 {
		return i18n.Errorf("GitHub : réponse %d", resp.StatusCode)
	}
	return json.Unmarshal(b, out)
}

// User : compte connecté.
type User struct {
	Login string `json:"login"`
	Name  string `json:"name"`
}

// Repo : dépôt.
type Repo struct {
	Name     string `json:"name"`
	FullName string `json:"full_name"`
	Private  bool   `json:"private"`
	CloneURL string `json:"clone_url"`
	HTMLURL  string `json:"html_url"`
	Owner    struct {
		Login string `json:"login"`
	} `json:"owner"`
	Permissions struct {
		Push bool `json:"push"`
	} `json:"permissions"`
}

// apiError : erreur de l'API (message de GitHub).
type apiError struct {
	Status int
	Msg    string
}

func (e *apiError) Error() string { return fmt.Sprintf("GitHub (%d) : %s", e.Status, e.Msg) }

func (c *Client) call(ctx context.Context, token, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.API+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return i18n.Errorf("GitHub injoignable : %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	switch {
	case resp.StatusCode == 401:
		return ErrAuth
	case resp.StatusCode == 404:
		return ErrNotFound
	case resp.StatusCode >= 300:
		var m struct {
			Message string `json:"message"`
			Errors  []struct {
				Message string `json:"message"`
			} `json:"errors"`
		}
		_ = json.Unmarshal(b, &m)
		msg := m.Message
		for _, e := range m.Errors {
			if e.Message != "" {
				msg += " : " + e.Message
			}
		}
		return &apiError{Status: resp.StatusCode, Msg: firstNonEmpty(msg, http.StatusText(resp.StatusCode))}
	}
	if out != nil && len(b) > 0 {
		return json.Unmarshal(b, out)
	}
	return nil
}

// User : le compte du jeton.
func (c *Client) User(ctx context.Context, token string) (User, error) {
	var u User
	err := c.call(ctx, token, "GET", "/user", nil, &u)
	return u, err
}

// GetRepo : un dépôt (ErrNotFound s'il n'existe pas ou n'est pas visible).
func (c *Client) GetRepo(ctx context.Context, token, owner, name string) (Repo, error) {
	var r Repo
	if !ValidRepoName(owner) || !ValidRepoName(name) {
		return r, i18n.New("nom de dépôt invalide")
	}
	err := c.call(ctx, token, "GET", "/repos/"+owner+"/"+name, nil, &r)
	return r, err
}

// ListRepos : dépôts du compte du jeton (les siens, ceux de ses organisations et ceux où il
// collabore), les plus récemment modifiés d'abord ; 100 au plus.
func (c *Client) ListRepos(ctx context.Context, token string) ([]Repo, error) {
	var rs []Repo
	err := c.call(ctx, token, "GET", "/user/repos?per_page=100&sort=updated&affiliation=owner,collaborator,organization_member", nil, &rs)
	return rs, err
}

// CreateRepo crée un dépôt : celui du compte connecté (org vide), ou d'une organisation
// dont le compte est membre.
func (c *Client) CreateRepo(ctx context.Context, token, org, name, description string, private bool) (Repo, error) {
	var r Repo
	if !ValidRepoName(name) || (org != "" && !ValidRepoName(org)) {
		return r, i18n.New("nom de dépôt invalide : lettres, chiffres, . _ - seulement")
	}
	path := "/user/repos"
	if org != "" {
		path = "/orgs/" + org + "/repos"
	}
	err := c.call(ctx, token, "POST", path, map[string]any{
		"name": name, "description": description, "private": private, "has_issues": false, "has_wiki": false, "has_projects": false,
	}, &r)
	return r, err
}

// EnablePages active GitHub Pages sur la branche du dépôt (racine), si ce n'est déjà
// fait, et renvoie l'adresse du site.
func (c *Client) EnablePages(ctx context.Context, token, owner, name, branch string) (string, error) {
	if !ValidRepoName(owner) || !ValidRepoName(name) {
		return "", i18n.New("nom de dépôt invalide")
	}
	var p struct {
		HTMLURL string `json:"html_url"`
	}
	path := "/repos/" + owner + "/" + name + "/pages"
	err := c.call(ctx, token, "GET", path, nil, &p)
	if errors.Is(err, ErrNotFound) {
		err = c.call(ctx, token, "POST", path, map[string]any{"source": map[string]string{"branch": branch, "path": "/"}}, &p)
		var ae *apiError
		if errors.As(err, &ae) && ae.Status == 409 { // déjà activé entre-temps
			err = c.call(ctx, token, "GET", path, nil, &p)
		}
	}
	return p.HTMLURL, err
}

// PagesBuild : dernière construction du site par GitHub Pages.
type PagesBuild struct {
	Status string `json:"status"` // queued | building | built | errored
	Commit string `json:"commit"` // commit construit (hash complet)
	Error  struct {
		Message string `json:"message"`
	} `json:"error"`
}

// LatestPagesBuild : où en est la mise en ligne du site (ErrNotFound : aucune encore).
func (c *Client) LatestPagesBuild(ctx context.Context, token, owner, name string) (PagesBuild, error) {
	var b PagesBuild
	if !ValidRepoName(owner) || !ValidRepoName(name) {
		return b, i18n.New("nom de dépôt invalide")
	}
	err := c.call(ctx, token, "GET", "/repos/"+owner+"/"+name+"/pages/builds/latest", nil, &b)
	return b, err
}

var repoNameRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)

// ValidRepoName : nom de compte ou de dépôt acceptable dans une adresse de l'API.
func ValidRepoName(s string) bool { return repoNameRe.MatchString(s) && s != "." && s != ".." }

// RepoOf lit le compte et le dépôt d'une adresse https de github.com (ok faux sinon).
func RepoOf(remote string) (owner, name string, ok bool) {
	u, err := url.Parse(remote)
	if err != nil || u.Scheme != "https" || !strings.EqualFold(u.Host, "github.com") || u.User != nil {
		return "", "", false
	}
	parts := strings.Split(strings.Trim(strings.TrimSuffix(strings.Trim(u.Path, "/"), ".git"), "/"), "/")
	if len(parts) != 2 || !ValidRepoName(parts[0]) || !ValidRepoName(parts[1]) {
		return "", "", false
	}
	return parts[0], parts[1], true
}

// GitEnv : variables d'environnement qui donnent à git l'accès aux dépôts https de
// github.com avec ce jeton, le temps d'une commande (même méthode que actions/checkout).
// Le jeton passe par l'environnement : jamais dans les arguments (visibles de tous les
// processus) ni dans la configuration de git.
func GitEnv(token string) []string {
	if token == "" {
		return nil
	}
	auth := base64.StdEncoding.EncodeToString([]byte("x-access-token:" + token))
	return []string{
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=http.https://github.com/.extraheader",
		"GIT_CONFIG_VALUE_0=AUTHORIZATION: basic " + auth,
	}
}

func firstNonEmpty(a ...string) string {
	for _, s := range a {
		if s != "" {
			return s
		}
	}
	return ""
}

// Scopes : droits accordés au jeton (en-tête X-OAuth-Scopes de GitHub).
func (c *Client) Scopes(ctx context.Context, token string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", c.API+"/user", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/vnd.github+json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, i18n.Errorf("GitHub injoignable : %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode == 401 {
		return nil, ErrAuth
	}
	var out []string
	for _, s := range strings.Split(resp.Header.Get("X-OAuth-Scopes"), ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out, nil
}

// HasScope : le droit want figure parmi scopes.
func HasScope(scopes []string, want string) bool {
	for _, s := range scopes {
		if s == want {
			return true
		}
	}
	return false
}

// AddDeployKey ajoute une clé SSH publique au dépôt (écriture si !readOnly) ; une clé
// de même titre est d'abord retirée.
func (c *Client) AddDeployKey(ctx context.Context, token, owner, name, title, publicKey string, readOnly bool) error {
	if err := c.DeleteDeployKey(ctx, token, owner, name, title); err != nil {
		return err
	}
	return c.call(ctx, token, "POST", "/repos/"+owner+"/"+name+"/keys",
		map[string]any{"title": title, "key": publicKey, "read_only": readOnly}, nil)
}

// DeleteDeployKey retire les clés de déploiement du dépôt qui portent ce titre.
func (c *Client) DeleteDeployKey(ctx context.Context, token, owner, name, title string) error {
	if !ValidRepoName(owner) || !ValidRepoName(name) {
		return i18n.New("nom de dépôt invalide")
	}
	var keys []struct {
		ID    int64  `json:"id"`
		Title string `json:"title"`
	}
	if err := c.call(ctx, token, "GET", "/repos/"+owner+"/"+name+"/keys?per_page=100", nil, &keys); err != nil {
		return err
	}
	for _, k := range keys {
		if k.Title == title {
			if err := c.call(ctx, token, "DELETE", fmt.Sprintf("/repos/%s/%s/keys/%d", owner, name, k.ID), nil, nil); err != nil {
				return err
			}
		}
	}
	return nil
}

var secretNameRe = regexp.MustCompile(`^[A-Z_][A-Z0-9_]{0,99}$`)

// SetSecret range un secret d'Actions dans le dépôt, chiffré pour sa clé publique
// (boîte scellée de libsodium, comme l'exige GitHub).
func (c *Client) SetSecret(ctx context.Context, token, owner, name, secret string, value []byte) error {
	if !ValidRepoName(owner) || !ValidRepoName(name) || !secretNameRe.MatchString(secret) {
		return i18n.New("nom de dépôt ou de secret invalide")
	}
	var pk struct {
		KeyID string `json:"key_id"`
		Key   string `json:"key"`
	}
	base := "/repos/" + owner + "/" + name + "/actions/secrets/"
	if err := c.call(ctx, token, "GET", base+"public-key", nil, &pk); err != nil {
		return err
	}
	raw, err := base64.StdEncoding.DecodeString(pk.Key)
	if err != nil || len(raw) != 32 {
		return i18n.New("clé publique des secrets du dépôt illisible")
	}
	var recipient [32]byte
	copy(recipient[:], raw)
	sealed, err := box.SealAnonymous(nil, value, &recipient, rand.Reader)
	if err != nil {
		return err
	}
	return c.call(ctx, token, "PUT", base+secret, map[string]string{
		"encrypted_value": base64.StdEncoding.EncodeToString(sealed), "key_id": pk.KeyID,
	}, nil)
}

// DeleteSecret retire un secret d'Actions (absent : sans erreur).
func (c *Client) DeleteSecret(ctx context.Context, token, owner, name, secret string) error {
	if !ValidRepoName(owner) || !ValidRepoName(name) || !secretNameRe.MatchString(secret) {
		return i18n.New("nom de dépôt ou de secret invalide")
	}
	err := c.call(ctx, token, "DELETE", "/repos/"+owner+"/"+name+"/actions/secrets/"+secret, nil, nil)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	return err
}

// Entry : une entrée d'un dossier de dépôt (Type : file, dir, symlink, submodule).
type Entry struct {
	Name string `json:"name"`
	Type string `json:"type"`
}

// Contents lit, sur la branche par défaut, le fichier (contenu) ou le dossier (entrées) au
// chemin path du dépôt ; path vide : la racine. ErrNotFound s'il n'existe pas (ou dépôt vide).
func (c *Client) Contents(ctx context.Context, token, owner, name, path string) ([]byte, []Entry, error) {
	if !ValidRepoName(owner) || !ValidRepoName(name) {
		return nil, nil, i18n.New("nom de dépôt invalide")
	}
	p, err := ContentsPath(path)
	if err != nil {
		return nil, nil, err
	}
	var raw json.RawMessage
	if err := c.call(ctx, token, "GET", "/repos/"+owner+"/"+name+"/contents"+p, nil, &raw); err != nil {
		return nil, nil, err
	}
	return DecodeContents(raw)
}

// ContentsPath : chemin d'API (« /a/b », vide pour la racine) d'un chemin de dépôt ; refuse
// « . », « .. » et les segments vides.
func ContentsPath(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	var b strings.Builder
	for _, seg := range strings.Split(path, "/") {
		if seg == "" || seg == "." || seg == ".." || strings.ContainsAny(seg, "\\\x00") {
			return "", errors.New("chemin invalide : " + path)
		}
		b.WriteString("/" + url.PathEscape(seg))
	}
	return b.String(), nil
}

// DecodeContents : réponse de l'API « contents » (GitHub, Forgejo et Gitea ont la même
// forme) : une liste pour un dossier, un objet (contenu en base64) pour un fichier.
func DecodeContents(raw json.RawMessage) ([]byte, []Entry, error) {
	s := bytes.TrimSpace(raw)
	if len(s) > 0 && s[0] == '[' {
		var es []Entry
		if err := json.Unmarshal(s, &es); err != nil {
			return nil, nil, err
		}
		return nil, es, nil
	}
	var f struct {
		Type     string `json:"type"`
		Encoding string `json:"encoding"`
		Content  string `json:"content"`
	}
	if err := json.Unmarshal(s, &f); err != nil {
		return nil, nil, err
	}
	if f.Type != "file" || f.Encoding != "base64" {
		return nil, nil, i18n.New("pas un fichier lisible")
	}
	b, err := base64.StdEncoding.DecodeString(strings.NewReplacer("\n", "", "\r", "").Replace(f.Content))
	return b, nil, err
}

// BranchHead : dernier commit de la branche du dépôt (ErrNotFound : branche ou dépôt absent).
func (c *Client) BranchHead(ctx context.Context, token, owner, name, branch string) (string, error) {
	if !ValidRepoName(owner) || !ValidRepoName(name) {
		return "", i18n.New("nom de dépôt invalide")
	}
	var b struct {
		Commit struct {
			SHA string `json:"sha"`
		} `json:"commit"`
	}
	err := c.call(ctx, token, "GET", "/repos/"+owner+"/"+name+"/branches/"+url.PathEscape(branch), nil, &b)
	return b.Commit.SHA, err
}

// WorkflowRun : une exécution d'un workflow de GitHub Actions.
type WorkflowRun struct {
	ID         int64  `json:"id"`
	Status     string `json:"status"`     // queued | in_progress | completed…
	Conclusion string `json:"conclusion"` // success | failure | cancelled…
	URL        string `json:"html_url"`
}

// workflowPath : chemin d'API d'un workflow, par le nom de son fichier.
func workflowPath(owner, name, file string) (string, error) {
	if !ValidRepoName(owner) || !ValidRepoName(name) || file == "" {
		return "", i18n.New("nom de dépôt invalide")
	}
	return "/repos/" + owner + "/" + name + "/actions/workflows/" + url.PathEscape(file), nil
}

// WorkflowRuns : exécutions du workflow pour ce commit, la plus récente d'abord (aucune si GitHub ne le connaît pas encore).
func (c *Client) WorkflowRuns(ctx context.Context, token, owner, name, file, commit string) ([]WorkflowRun, error) {
	p, err := workflowPath(owner, name, file)
	if err != nil {
		return nil, err
	}
	var out struct {
		Runs []WorkflowRun `json:"workflow_runs"`
	}
	err = c.call(ctx, token, "GET", p+"/runs?per_page=10&head_sha="+url.QueryEscape(commit), nil, &out)
	if errors.Is(err, ErrNotFound) {
		return nil, nil
	}
	return out.Runs, err
}

// DispatchWorkflow demande l'exécution du workflow sur la branche.
func (c *Client) DispatchWorkflow(ctx context.Context, token, owner, name, file, branch string) error {
	p, err := workflowPath(owner, name, file)
	if err != nil {
		return err
	}
	return c.call(ctx, token, "POST", p+"/dispatches", map[string]string{"ref": branch}, nil)
}
