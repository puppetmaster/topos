package editor

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/pages"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/render/site"
	"github.com/puppetmaster/topos/internal/safefs"
	"github.com/puppetmaster/topos/internal/theme"
)

// Publication du site sur GitHub Pages depuis l'éditeur (menu Aperçu › Publier le site).
// Réglages dans topo.yaml (publish: git, branch, pdf) ; le site (et le PDF) est
// construit à neuf comme par `topo build --site-pdf`, puis poussé sur la branche dédiée
// (internal/pages) : le contenu de la branche est remplacé, son historique et ses fichiers
// non générés (CNAME) conservés. L'accès au dépôt est celui de git
// sur la machine : topo ne stocke ni ne demande aucun jeton.
//
//	GET  /api/publish                           -> {config, pages_url, git, job}
//	POST /api/publish/config {git,branch,pdf}   -> {config, pages_url, topo_mtime}   (git vide : réglages retirés)
//	POST /api/publish {}                        -> 202 {job}   (une publication à la fois par topo)
//
// (et /api/t/{topo}/publish… dans une bibliothèque)

// pubJob : publication en cours ou dernière publication d'un topo (en mémoire).
type pubJob struct {
	State    string        `json:"state"` // running | done | error
	Step     string        `json:"step"`  // étape en cours (texte)
	Started  time.Time     `json:"started"`
	Finished *time.Time    `json:"finished,omitempty"`
	Error    string        `json:"error,omitempty"`
	Result   *pages.Result `json:"result,omitempty"`
	Branch   string        `json:"branch,omitempty"`
	PagesURL string        `json:"pages_url,omitempty"`
}

type pubState struct {
	mu   sync.Mutex
	jobs map[string]*pubJob // clé de la vue
}

func (p *pubState) get(key string) *pubJob {
	p.mu.Lock()
	defer p.mu.Unlock()
	if j := p.jobs[key]; j != nil {
		c := *j
		return &c
	}
	return nil
}

func (p *pubState) update(key string, f func(*pubJob)) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if j := p.jobs[key]; j != nil {
		f(j)
	}
}

func gitAvailable() bool {
	_, err := exec.LookPath("git")
	return err == nil
}

func (s *scope) publishInfo() (map[string]any, error) {
	t, _, err := s.loadTopo()
	if err != nil {
		return nil, err
	}
	var cfg any
	if t.Publish != nil {
		cfg = map[string]any{"git": t.Publish.Git, "branch": t.Publish.BranchName(), "pdf": t.Publish.PDF}
	}
	return map[string]any{
		"config": cfg, "pages_url": t.Publish.PagesURL(), "git": gitAvailable(), "typst": typstAvailable(),
		"job": s.pub.get(s.v.key),
	}, nil
}

func (s *scope) handlePublishGet(w http.ResponseWriter, r *http.Request) {
	m, err := s.publishInfo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	writeJSON(w, 200, m)
}

func (s *scope) handlePublishConfig(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Git    string `json:"git"`
		Branch string `json:"branch"`
		PDF    bool   `json:"pdf"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	if s.provisional(w) {
		return
	}
	var p *model.Publish
	if req.Git != "" {
		p = &model.Publish{Git: req.Git, Branch: req.Branch, PDF: req.PDF}
	}
	unlock := s.topoLock()
	mt, err := model.SaveTopoPublish(s.dir, p, 0)
	unlock()
	s.invalidateLoad()
	if err != nil {
		apiWriteError(w, err, "")
		return
	}
	m, err := s.publishInfo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	m["topo_mtime"] = strconv.FormatInt(mt, 10)
	writeJSON(w, 200, m)
}

func (s *scope) handlePublish(w http.ResponseWriter, r *http.Request) {
	if s.provisional(w) {
		return
	}
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	if t.Publish == nil {
		apiError(w, 400, "réglez d'abord le dépôt de publication")
		return
	}
	if err := t.Publish.Validate(); err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	if !gitAvailable() {
		apiError(w, 400, "git est introuvable : installez-le pour publier")
		return
	}
	if t.Publish.PDF && !typstAvailable() {
		apiError(w, 400, "typst est introuvable : nécessaire pour joindre le PDF (ou décochez « Joindre le PDF »)")
		return
	}
	key := s.v.key
	s.pub.mu.Lock()
	if j := s.pub.jobs[key]; j != nil && j.State == "running" {
		s.pub.mu.Unlock()
		apiError(w, 409, "une publication est déjà en cours")
		return
	}
	if s.pub.jobs == nil {
		s.pub.jobs = map[string]*pubJob{}
	}
	job := &pubJob{State: "running", Step: "Vérification du topo", Started: time.Now(), Branch: t.Publish.BranchName(), PagesURL: t.Publish.PagesURL()}
	s.pub.jobs[key] = job
	s.pub.mu.Unlock()
	bg := s.bg
	if bg == nil {
		bg = context.Background()
	}
	s.wg.Add(1)
	go func() { defer s.wg.Done(); s.runPublish(bg, key, *t.Publish) }()
	writeJSON(w, 202, map[string]any{"job": s.pub.get(key)})
}

// runPublish construit le site (et le PDF) dans le cache du serveur, puis le publie.
func (s *scope) runPublish(ctx context.Context, key string, cfg model.Publish) {
	step := func(txt string) { s.pub.update(key, func(j *pubJob) { j.Step = txt }) }
	res, err := s.buildAndPublish(ctx, cfg, step)
	now := time.Now()
	s.pub.update(key, func(j *pubJob) {
		j.Finished = &now
		j.Step = ""
		if err != nil {
			j.State, j.Error = "error", scrubPaths(err.Error())
			return
		}
		j.State, j.Result = "done", &res
	})
	if err != nil {
		s.logf("publication de %s : %v", key, err)
	} else {
		s.logf("publication de %s : %s, %d fichiers, branche %s", key, res.Commit, res.Files, cfg.BranchName())
	}
	s.broadcast("publish:" + key)
}

func (s *scope) buildAndPublish(ctx context.Context, cfg model.Publish, step func(string)) (pages.Result, error) {
	var res pages.Result
	// topo et thème chargés à neuf, à part de la vue : une construction de plusieurs
	// minutes ne bloque pas l'édition (comme `topo build`)
	t, err := model.Load(s.dir)
	if err != nil {
		return res, err
	}
	th, err := theme.Load(t.Dir, t.Theme, s.opts.AllowExternalTheme)
	if err != nil {
		return res, err
	}
	defer func() { _ = th.Close() }()
	for _, is := range t.Check() {
		if !is.Warning {
			return res, fmt.Errorf("le topo a des erreurs à corriger avant de publier : %s", is)
		}
	}
	out, err := os.MkdirTemp(s.cacheDir, "publish-")
	if err != nil {
		return res, err
	}
	defer func() { _ = os.RemoveAll(out) }()
	rc := func(sub string) *render.Context {
		return &render.Context{Topo: t, Theme: th, OutDir: filepath.Join(out, sub), Cache: s.cache, TypstTimeout: s.opts.TypstTimeout,
			Logf: func(string, ...any) {}}
	}
	sr := site.Renderer{}
	if cfg.PDF {
		step("Construction du PDF")
		c := rc("pdf")
		if err := safefs.Adopt(c.OutDir); err != nil {
			return res, err
		}
		if err := (pdf.Renderer{Cover: true}).Render(ctx, c); err != nil {
			return res, fmt.Errorf("PDF : %w", err)
		}
		sr.PDF = filepath.Join(c.OutDir, t.Slug+".pdf")
		sr.Covers = map[string]string{"": pdf.CoverPath(c.OutDir, t.Slug)}
		if t.MultiSite() { // et le PDF de chaque site seul (lien sur sa page)
			sr.SitePDFs = map[string]string{}
			for _, st := range t.Sites {
				step("PDF du site " + st.Name)
				ts := t.ForSite(st.Slug)
				cs := rc("pdf-" + st.Slug)
				cs.Topo = ts
				if err := safefs.Adopt(cs.OutDir); err != nil {
					return res, err
				}
				if err := (pdf.Renderer{Cover: true}).Render(ctx, cs); err != nil {
					return res, fmt.Errorf("PDF du site %s : %w", st.Name, err)
				}
				sr.SitePDFs[st.Slug] = filepath.Join(cs.OutDir, ts.Slug+".pdf")
				sr.Covers[st.Slug] = pdf.CoverPath(cs.OutDir, ts.Slug)
			}
		}
	}
	step("Construction du site")
	c := rc("site")
	if err := safefs.Adopt(c.OutDir); err != nil {
		return res, err
	}
	if err := sr.Render(ctx, c); err != nil {
		return res, fmt.Errorf("site : %w", err)
	}
	step("Envoi vers le dépôt")
	msg := "Publication du topo"
	if v := s.opts.Version; v != "" {
		msg += " (topo " + v + ")"
	}
	return pages.Publish(ctx, c.OutDir, pages.Options{URL: cfg.Git, Branch: cfg.BranchName(), Message: msg, WorkDir: s.cacheDir})
}
