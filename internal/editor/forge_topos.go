package editor

import (
	"context"
	"errors"
	"net/http"
	"path"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/forge"
	"github.com/puppetmaster/topos/internal/history"
	"github.com/puppetmaster/topos/internal/model"
)

// Ouvrir depuis GitHub ou Codeberg : les projets topo du compte connecté.
//
//	GET /api/forge/topos[?refresh=1] -> {account, projects: [topoProject], skipped}
//
// Un projet topo, ce sont deux dépôts : celui des données (topo.yaml, ou library.yaml pour
// une bibliothèque), que l'on copie pour travailler, et celui du site, que « Publier »
// remplit (publish.git de chaque topo.yaml). Seuls les dépôts de données sont proposés, avec
// le site de chacun ; les autres dépôts du compte (sites compris) ne le sont pas. Les
// fichiers sont lus par l'API de l'hébergeur, sans rien copier.

// topoProject : un dépôt de données de topo et ses sites.
type topoProject struct {
	Repo    string     `json:"repo"`  // « compte/dépôt » des données
	Kind    string     `json:"kind"`  // topo | library
	Title   string     `json:"title"` // titre du topo, nom de la bibliothèque
	Private bool       `json:"private"`
	CanPush bool       `json:"can_push"`
	Sites   []topoSite `json:"sites"`
	Local   string     `json:"local,omitempty"` // copie déjà présente dans le dossier des topos
}

// topoSite : le dépôt du site d'un topo (publish.git) et son adresse en ligne.
type topoSite struct {
	Topo  string `json:"topo,omitempty"` // titre du topo (bibliothèque)
	Repo  string `json:"repo"`           // « compte/dépôt », ou l'adresse git hors de l'hébergeur
	URL   string `json:"url,omitempty"`
	Other bool   `json:"other,omitempty"` // sur un autre hébergeur
}

const (
	toposScanWorkers = 6
	toposScanRepo    = 20 * time.Second // par dépôt
	toposMaxLibTopos = 40               // topos lus dans une bibliothèque
	toposCacheTTL    = 3 * time.Minute
)

// toposCache : dernière lecture, par compte (l'assistant se rouvre souvent de suite).
type toposCache struct {
	mu       sync.Mutex
	key      string
	at       time.Time
	projects []topoProject
	skipped  int
}

var topoListCache toposCache

// scanTopoProjects lit les dépôts repos (dans leur ordre) et renvoie les projets topo ;
// skipped : dépôts illisibles (droits, limite de l'API).
func scanTopoProjects(ctx context.Context, f forge.Forge, token string, repos []forge.Repo) (out []topoProject, skipped int) {
	cr, ok := f.(forge.ContentReader)
	if !ok {
		return nil, 0
	}
	res := make([]*topoProject, len(repos))
	errs := make([]bool, len(repos))
	sem := make(chan struct{}, toposScanWorkers)
	var wg sync.WaitGroup
	for i, r := range repos {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				if r := recover(); r != nil {
					errs[i] = true // ce dépôt est ignoré, le balayage continue
				}
			}()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				errs[i] = true
				return
			}
			defer func() { <-sem }()
			c, cancel := context.WithTimeout(ctx, toposScanRepo)
			defer cancel()
			p, err := readTopoProject(c, cr, f, token, r)
			res[i], errs[i] = p, err != nil
		}()
	}
	wg.Wait()
	for i, p := range res {
		if p != nil {
			out = append(out, *p)
		} else if errs[i] {
			skipped++
		}
	}
	return out, skipped
}

// readTopoProject : le projet du dépôt r, nil (sans erreur) si ce n'est pas un dépôt de
// données de topo.
func readTopoProject(ctx context.Context, cr forge.ContentReader, f forge.Forge, token string, r forge.Repo) (*topoProject, error) {
	_, root, err := cr.Contents(ctx, token, r.Owner, r.Name, "")
	if errors.Is(err, forge.ErrNotFound) {
		return nil, nil // dépôt vide
	}
	if err != nil {
		return nil, err
	}
	has := map[string]string{}
	for _, e := range root {
		has[e.Name] = e.Type
	}
	p := &topoProject{Repo: r.FullName(), Private: r.Private, CanPush: r.CanPush, Sites: []topoSite{}}
	switch {
	case has[model.LibraryFile] == "file":
		p.Kind = "library"
		if b, _, err := cr.Contents(ctx, token, r.Owner, r.Name, model.LibraryFile); err == nil {
			var l struct {
				Name string `yaml:"name"`
			}
			_ = yaml.Unmarshal(b, &l)
			p.Title = l.Name
		}
		if has[model.ToposDir] == "dir" {
			_, topos, err := cr.Contents(ctx, token, r.Owner, r.Name, model.ToposDir)
			if err != nil && !errors.Is(err, forge.ErrNotFound) {
				return nil, err
			}
			n := 0
			for _, e := range topos {
				if e.Type != "dir" || n >= toposMaxLibTopos {
					continue
				}
				n++
				title, git, err := readTopoYAML(ctx, cr, token, r, path.Join(model.ToposDir, e.Name, "topo.yaml"))
				if err == nil && git != "" {
					p.Sites = append(p.Sites, siteOf(f, title, git))
				}
			}
		}
	case has["topo.yaml"] == "file":
		p.Kind = "topo"
		title, git, err := readTopoYAML(ctx, cr, token, r, "topo.yaml")
		if err != nil {
			return nil, err
		}
		p.Title = title
		if git != "" {
			p.Sites = append(p.Sites, siteOf(f, "", git))
		}
	default:
		return nil, nil
	}
	if p.Title == "" {
		p.Title = r.Name
	}
	return p, nil
}

// readTopoYAML : titre et dépôt du site (publish.git) d'un topo.yaml du dépôt.
func readTopoYAML(ctx context.Context, cr forge.ContentReader, token string, r forge.Repo, file string) (title, git string, err error) {
	b, _, err := cr.Contents(ctx, token, r.Owner, r.Name, file)
	if err != nil {
		return "", "", err
	}
	var t struct {
		Title   string `yaml:"title"`
		Publish *struct {
			Git string `yaml:"git"`
		} `yaml:"publish"`
	}
	if yaml.Unmarshal(b, &t) != nil {
		return "", "", nil // illisible : un topo quand même, sans site connu
	}
	if t.Publish != nil && model.ValidPagesRemote(t.Publish.Git) == nil {
		git = t.Publish.Git
	}
	return t.Title, git, nil
}

func siteOf(f forge.Forge, topo, git string) topoSite {
	owner, name, ok := f.RepoOf(git)
	if !ok {
		return topoSite{Topo: topo, Repo: git, Other: true}
	}
	s := topoSite{Topo: topo, Repo: owner + "/" + name}
	if f.PagesBranch() != "" {
		s.URL = f.PagesURL(owner, name)
	}
	return s
}

func (s *Server) handleForgeTopos(w http.ResponseWriter, r *http.Request) {
	acct := s.gh.account()
	if acct == nil {
		writeJSON(w, 200, map[string]any{"account": nil, "projects": []topoProject{}})
		return
	}
	f := s.gh.forge(acct)
	account := map[string]any{"login": acct.Login, "forge": f.Name(), "kind": f.Kind()}
	key := f.Kind() + " " + acct.URL + " " + acct.Login
	c := &topoListCache
	c.mu.Lock()
	fresh := c.key == key && time.Since(c.at) < toposCacheTTL && r.URL.Query().Get("refresh") == ""
	projects, skipped := c.projects, c.skipped
	c.mu.Unlock()
	if !fresh {
		ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
		defer cancel()
		repos, err := f.ListRepos(ctx, acct.Token)
		if err != nil {
			apiFix(w, 502, fixOf(err), "%v", err)
			return
		}
		projects, skipped = scanTopoProjects(ctx, f, acct.Token, repos)
		if projects == nil {
			projects = []topoProject{}
		}
		if ctx.Err() == nil {
			c.mu.Lock()
			c.key, c.at, c.projects, c.skipped = key, time.Now(), projects, skipped
			c.mu.Unlock()
		}
	}
	out := make([]topoProject, len(projects))
	copy(out, projects)
	if l, ok := s.opts.Switcher.(*LocalSwitcher); ok {
		for i := range out {
			out[i].Local = l.localCopy(f, out[i].Repo)
		}
	}
	writeJSON(w, 200, map[string]any{"account": account, "projects": out, "skipped": skipped})
}

// localCopy : copie du dépôt repo (« compte/dépôt » de l'hébergeur f) déjà rangée dans le
// dossier des topos, sous le nom que lui donnerait la copie ; vide sinon. Le dépôt d'origine
// (origin) doit être le même : un autre topo du même nom n'est pas pris pour lui.
func (l *LocalSwitcher) localCopy(f forge.Forge, repo string) string {
	root := l.root()
	if root == "" {
		return ""
	}
	dir := filepath.Join(root, CloneName(repo))
	if !isWorkspaceDir(dir) {
		return ""
	}
	h, err := history.Open(dir)
	if err != nil {
		return ""
	}
	owner, name, ok := f.RepoOf(h.Remote())
	if !ok || !strings.EqualFold(owner+"/"+name, repo) {
		return ""
	}
	return dir
}
