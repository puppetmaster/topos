package forge

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/github"
)

// forgejo : Forgejo ou Gitea (même API, /api/v1), dont Codeberg.
type forgejo struct {
	base string // https://codeberg.org (sans / final)
	host string
	path string // chemin de l'instance (souvent vide)
	http *http.Client
	// pagesURL : adresse où envoyer le site (tests ; nil : PagesURL).
	pagesURL func(owner, name string) string
}

// CodebergURL : l'instance Codeberg, la seule avec un hébergement de sites connu.
const CodebergURL = "https://codeberg.org"

// NewForgejo : forge d'une instance Forgejo ou Gitea (h nil : client par défaut).
func NewForgejo(base string, h *http.Client) Forge {
	if h == nil {
		h = &http.Client{Timeout: 30 * time.Second}
	}
	base = strings.TrimRight(base, "/")
	f := forgejo{base: base, http: h}
	if u, err := url.Parse(base); err == nil {
		f.host, f.path = u.Host, strings.Trim(u.Path, "/")
	}
	return f
}

func (f forgejo) Kind() string { return KindForgejo }
func (f forgejo) codeberg() bool {
	return strings.EqualFold(f.host, "codeberg.org") && f.path == ""
}

func (f forgejo) Name() string {
	if f.codeberg() {
		return "Codeberg"
	}
	return f.host
}

// TokenURL : page des jetons de l'instance.
func (f forgejo) TokenURL() string { return f.base + "/user/settings/applications" }
func (f forgejo) TokenHelp() string {
	return "Donnez un nom au jeton (croquis), cochez « repository : Lecture et écriture » et « user : Lecture et écriture » (pour créer les dépôts), puis « Générer le jeton »."
}

type fjRepo struct {
	Name     string `json:"name"`
	FullName string `json:"full_name"`
	Private  bool   `json:"private"`
	Owner    struct {
		Login string `json:"login"`
	} `json:"owner"`
	Permissions struct {
		Push bool `json:"push"`
	} `json:"permissions"`
}

func (r fjRepo) repo() Repo {
	return Repo{Owner: r.Owner.Login, Name: r.Name, Private: r.Private, CanPush: r.Permissions.Push}
}

type fjError struct {
	Status int
	Msg    string
}

func (e *fjError) Error() string { return fmt.Sprintf("hébergeur (%d) : %s", e.Status, e.Msg) }

func (f forgejo) call(ctx context.Context, token, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, f.base+"/api/v1"+path, body)
	if err != nil {
		return err
	}
	if token != "" {
		if cleartext(f.base) {
			return errCleartext
		}
		req.Header.Set("Authorization", "token "+token)
	}
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := f.http.Do(req)
	if err != nil {
		return i18n.Errorf("%s injoignable : %w", f.Name(), err)
	}
	defer func() { _ = resp.Body.Close() }()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if resp.StatusCode < 300 {
		if out != nil && len(b) > 0 {
			return json.Unmarshal(b, out)
		}
		return nil
	}
	var m struct {
		Message string `json:"message"`
	}
	_ = json.Unmarshal(b, &m)
	low := strings.ToLower(m.Message + " " + string(b))
	switch {
	case resp.StatusCode == 403 && token != "" && strings.Contains(low, "scope"):
		return &ScopeError{Forge: f.Name(), Msg: m.Message}
	case resp.StatusCode == 401 || resp.StatusCode == 403 && token != "" && strings.Contains(low, "token"):
		return &authError{forge: f.Name()}
	case resp.StatusCode == 404:
		return ErrNotFound
	}
	if m.Message == "" {
		m.Message = http.StatusText(resp.StatusCode)
	}
	return &fjError{Status: resp.StatusCode, Msg: m.Message}
}

// Check : l'adresse est-elle une instance Forgejo ou Gitea (GET /api/v1/version) ?
func Check(ctx context.Context, f Forge) error {
	fj, ok := f.(forgejo)
	if !ok {
		return nil
	}
	var v struct {
		Version string `json:"version"`
	}
	if err := fj.call(ctx, "", "GET", "/version", nil, &v); err != nil || v.Version == "" {
		return i18n.Errorf("%s ne répond pas comme un hébergeur Forgejo ou Gitea : vérifiez l'adresse", fj.base)
	}
	return nil
}

func (f forgejo) User(ctx context.Context, token string) (User, error) {
	var u struct {
		Login    string `json:"login"`
		FullName string `json:"full_name"`
	}
	err := f.call(ctx, token, "GET", "/user", nil, &u)
	return User{Login: u.Login, Name: u.FullName}, err
}

func (f forgejo) GetRepo(ctx context.Context, token, owner, name string) (Repo, error) {
	if !ValidRepoName(owner) || !ValidRepoName(name) {
		return Repo{}, i18n.New("nom de dépôt invalide")
	}
	var r fjRepo
	err := f.call(ctx, token, "GET", "/repos/"+owner+"/"+name, nil, &r)
	return r.repo(), err
}

// ListRepos : deux pages de 50 (plafond de Forgejo par page).
func (f forgejo) ListRepos(ctx context.Context, token string) ([]Repo, error) {
	var out []Repo
	for page := 1; page <= 2; page++ {
		var rs []fjRepo
		if err := f.call(ctx, token, "GET", "/user/repos?limit=50&page="+strconv.Itoa(page), nil, &rs); err != nil {
			return out, err
		}
		for _, r := range rs {
			out = append(out, r.repo())
		}
		if len(rs) < 50 {
			break
		}
	}
	return out, nil
}

func (f forgejo) Contents(ctx context.Context, token, owner, name, path string) ([]byte, []Entry, error) {
	if !ValidRepoName(owner) || !ValidRepoName(name) {
		return nil, nil, i18n.New("nom de dépôt invalide")
	}
	p, err := github.ContentsPath(path)
	if err != nil {
		return nil, nil, err
	}
	var raw json.RawMessage
	if err := f.call(ctx, token, "GET", "/repos/"+owner+"/"+name+"/contents"+p, nil, &raw); err != nil {
		return nil, nil, err
	}
	return github.DecodeContents(raw)
}

func (f forgejo) CreateRepo(ctx context.Context, token, org, name, desc string, private bool) (Repo, error) {
	if !ValidRepoName(name) || (org != "" && !ValidRepoName(org)) {
		return Repo{}, i18n.New("nom de dépôt invalide : lettres, chiffres, . _ - seulement")
	}
	path := "/user/repos"
	if org != "" {
		path = "/orgs/" + org + "/repos"
	}
	var r fjRepo
	err := f.call(ctx, token, "POST", path, map[string]any{"name": name, "description": desc, "private": private}, &r)
	return r.repo(), err
}

func (f forgejo) Remote(owner, name string) string { return f.base + "/" + owner + "/" + name + ".git" }

func (f forgejo) RepoOf(remote string) (string, string, bool) {
	if f.host == "" || !strings.HasPrefix(f.base, "https://") {
		return "", "", false
	}
	return repoOfHost(remote, f.host, f.path)
}

// GitEnv : jeton en mot de passe (identifiant : le compte), par l'environnement.
func (f forgejo) GitEnv(a Account) []string {
	if a.Token == "" || f.host == "" || cleartext(f.base) {
		return nil // jamais de jeton en clair
	}
	login := a.Login
	if login == "" {
		login = "topo"
	}
	auth := base64.StdEncoding.EncodeToString([]byte(login + ":" + a.Token))
	return []string{
		"GIT_CONFIG_COUNT=1",
		"GIT_CONFIG_KEY_0=http." + f.base + "/.extraheader",
		"GIT_CONFIG_VALUE_0=AUTHORIZATION: basic " + auth,
	}
}

// Codeberg Pages : la branche « pages » d'un dépôt est servie à
// https://<compte>.codeberg.page/<dépôt>/, sans rien activer.
func (f forgejo) PagesBranch() string {
	if f.codeberg() {
		return "pages"
	}
	return ""
}

func (f forgejo) PagesURL(owner, name string) string {
	if !f.codeberg() {
		return ""
	}
	o := strings.ToLower(owner)
	if strings.EqualFold(name, "pages") {
		return "https://" + o + ".codeberg.page/"
	}
	return "https://" + o + ".codeberg.page/" + name + "/"
}

// EnablePages : sur Codeberg, rien à activer : le site est envoyé à git-pages (UploadPages).
func (f forgejo) EnablePages(ctx context.Context, token, owner, name, branch string) (string, error) {
	if !f.codeberg() {
		return "", errors.New(f.Name() + " n'héberge pas de sites")
	}
	return f.PagesURL(owner, name), nil
}

// UploadPages envoie le site à git-pages, le serveur de Codeberg Pages : archive tar.gz du
// dossier (et des fichiers extra à sa racine) en PUT sur l'adresse du site, avec le jeton
// du compte (en-tête Forge-Authorization ; git-pages vérifie auprès de Codeberg que le
// compte peut écrire dans le dépôt). Le site entier est remplacé. Les comptes récents n'ont
// que ce serveur : l'ancien, qui lisait la branche pages, leur est fermé.
func (f forgejo) UploadPages(ctx context.Context, token, owner, name, dir string, extra map[string][]byte) error {
	u := f.PagesURL(owner, name)
	if f.pagesURL != nil {
		u = f.pagesURL(owner, name)
	}
	if u == "" {
		return errors.New(f.Name() + " n'héberge pas de sites")
	}
	pr, pw := io.Pipe()
	go func() { pw.CloseWithError(writeSiteArchive(pw, dir, extra)) }()
	ctx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "PUT", u, pr)
	if err != nil {
		_ = pr.Close()
		return err
	}
	req.Header.Set("Content-Type", "application/x-tar+gzip")
	req.Header.Set("Forge-Authorization", "token "+token)
	resp, err := keepTokenHome(f.http).Do(req)
	if err != nil {
		return i18n.Errorf("%s Pages injoignable : %w", f.Name(), err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode/100 != 2 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		msg := strings.TrimSpace(string(b))
		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			return i18n.Errorf("%w (%s Pages : %s)", &authError{forge: f.Name()}, f.Name(), firstLine(msg))
		}
		return i18n.Errorf("%s Pages a refusé le site (%d) : %s", f.Name(), resp.StatusCode, firstLine(msg))
	}
	return nil
}

// keepTokenHome : copie du client qui retire l'en-tête Forge-Authorization d'une
// redirection vers un autre hôte. Go ne retire de lui-même que Authorization et Cookie :
// sans cela, une redirection 301/302 renverrait le jeton à l'hôte désigné.
func keepTokenHome(h *http.Client) *http.Client {
	c := *h
	prev := h.CheckRedirect
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > 0 && !strings.EqualFold(req.URL.Host, via[0].URL.Host) {
			req.Header.Del("Forge-Authorization")
		}
		if prev != nil {
			return prev(req, via)
		}
		if len(via) >= 10 {
			return i18n.New("trop de redirections")
		}
		return nil
	}
	return &c
}

func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if s == "" {
		return "sans message"
	}
	return s
}

// writeSiteArchive écrit l'archive tar.gz du dossier : fichiers ordinaires et dossiers
// seulement (aucun lien), chemins relatifs, puis les fichiers extra à la racine.
func writeSiteArchive(w io.Writer, dir string, extra map[string][]byte) error {
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil || rel == "." {
			return err
		}
		if _, ok := extra[rel]; ok {
			return nil // remplacé par la version extra
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: filepath.ToSlash(rel) + "/", Mode: 0o755, ModTime: info.ModTime()})
		case !info.Mode().IsRegular():
			return nil
		}
		if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: filepath.ToSlash(rel), Mode: 0o644, Size: info.Size(), ModTime: info.ModTime()}); err != nil {
			return err
		}
		fh, err := os.Open(p) //nolint:gosec // fichier du site construit par topo, parcouru par WalkDir
		if err != nil {
			return err
		}
		_, err = io.Copy(tw, fh)
		_ = fh.Close()
		return err
	})
	if err != nil {
		return err
	}
	names := make([]string, 0, len(extra))
	for n := range extra {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		b := extra[n]
		if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: n, Mode: 0o644, Size: int64(len(b)), ModTime: time.Now()}); err != nil {
			return err
		}
		if _, err := tw.Write(b); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}
