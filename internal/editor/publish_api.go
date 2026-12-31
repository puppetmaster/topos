package editor

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/puppetmaster/topos/internal/forge"
	"github.com/puppetmaster/topos/internal/github"
	"github.com/puppetmaster/topos/internal/history"
	"github.com/puppetmaster/topos/internal/imgproc"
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
// construit à neuf comme par `croquis build --site-pdf`, puis poussé sur la branche dédiée
// (internal/pages) : le contenu de la branche est remplacé, son historique et ses fichiers
// non générés (CNAME) conservés. L'accès au dépôt est celui du compte GitHub connecté
// (github_api.go) pour un dépôt https de github.com, sinon celui de git sur la machine.
//
//	GET  /api/publish                           -> {config, pages_url, git, job}
//	POST /api/publish/config {git,branch,pdf}   -> {config, pages_url, topo_mtime}   (git vide : réglages retirés)
//	POST /api/publish {}                        -> 202 {job}   (une publication à la fois par topo)
//	POST /api/publish/github {repo,pdf}         -> 202 {job}   (compte connecté : dépôt créé au besoin, réglé, publié)
//
// (et /api/t/{topo}/publish… dans une bibliothèque)

// jobState : état d'une tâche de fond (publication, envoi des données), tel que le lit l'éditeur.
type jobState string

const (
	jobRunning jobState = "running"
	jobDone    jobState = "done"
	jobError   jobState = "error"
)

// pubJob : publication en cours ou dernière publication d'un topo (en mémoire).
type pubJob struct {
	State    jobState      `json:"state"`
	Step     string        `json:"step"` // étape en cours (texte)
	Started  time.Time     `json:"started"`
	Finished *time.Time    `json:"finished,omitempty"`
	Error    string        `json:"error,omitempty"`
	Result   *pages.Result `json:"result,omitempty"`
	Branch   string        `json:"branch,omitempty"`
	PagesURL string        `json:"pages_url,omitempty"`
	// publication en un geste (publish_all.go)
	All       bool                `json:"all,omitempty"`        // données sauvegardées puis site publié
	Fix       string              `json:"fix,omitempty"`        // échec : remède proposé (voir fixOf)
	Data      *history.SyncResult `json:"data,omitempty"`       // sauvegarde des données
	DataRepo  string              `json:"data_repo,omitempty"`  // compte/dépôt des données
	SiteRepo  string              `json:"site_repo,omitempty"`  // compte/dépôt du site
	Live      bool                `json:"live,omitempty"`       // GitHub Pages a mis la nouvelle version en ligne
	Forge     string              `json:"forge,omitempty"`      // hébergeur (GitHub, Codeberg…)
	RunURL    string              `json:"run_url,omitempty"`    // construction par GitHub Actions (publish_remote.go)
	NoSite    bool                `json:"no_site,omitempty"`    // l'hébergeur ne publie pas de site : données seulement
	TopoMTime string              `json:"topo_mtime,omitempty"` // topo.yaml réécrit (réglages de publication)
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
	m := map[string]any{
		"config": cfg, "pages_url": t.Publish.PagesURL(), "git": gitAvailable(), "typst": s.opts.Remote || typstAvailable(), "remote": s.opts.Remote,
		"job": s.pub.get(s.v.key), "github": s.gh.info(), "title": t.Title, "auto": s.gh.cfg != nil && s.autoState(),
	}
	if s.gh.cfg != nil {
		d := s.dataInfo()
		m["data"] = d
		m["pending"] = pendingOf(d)
		if errs := topoErrors(t, s.lang); len(errs) > 0 {
			m["topo_errors"] = errs[:min(len(errs), 10)]
		}
		if a := s.gh.account(); a != nil {
			f := s.gh.forge(a)
			m["forge"], m["pages"] = f.Name(), f.PagesBranch() != "" && (!s.opts.Remote || s.remoteSite(a))
			m["pages_preview"] = f.PagesURL(a.Login, repoBase(t.Title, "topo"))
			if t.Publish != nil {
				if o, n, ok := s.gh.repoOf(t.Publish.Git); ok {
					m["site_on_github"] = true // (sur la forge du compte, GitHub ou une autre)
					if u := f.PagesURL(o, n); u != "" {
						m["pages_url"] = u
					}
				}
			}
		}
	}
	return m, nil
}

// pendingOf : modifications pas encore sauvegardées sur le dépôt des données (fichiers
// modifiés et versions à envoyer ; -1 : jamais envoyé, ou aucun dépôt relié).
func pendingOf(d map[string]any) int {
	if d["remote"] == nil || d["remote"] == "" {
		return -1
	}
	ahead, _ := d["ahead"].(int)
	if ahead < 0 {
		return -1
	}
	ch, _ := d["changes"].(int)
	return ch + ahead
}

// handleGitHubCheck : GET /api/github/check, le jeton du compte est-il encore accepté
// (révoqué sur GitHub, application retirée…) ? {ok}, ok vrai si GitHub est injoignable.
func (s *Server) handleGitHubCheck(w http.ResponseWriter, r *http.Request) {
	a := s.gh.account()
	if a == nil {
		writeJSON(w, 200, map[string]any{"ok": false, "account": false})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()
	_, err := s.gh.forge(a).User(ctx, a.Token)
	writeJSON(w, 200, map[string]any{"ok": !errors.Is(err, forge.ErrAuth), "account": true})
}

func (s *scope) handlePublishGet(w http.ResponseWriter, r *http.Request) {
	if s.opts.Publisher != nil {
		s.hostedPublishGet(w, r)
		return
	}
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
	if s.opts.Publisher != nil {
		s.hostedPublish(w, r)
		return
	}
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
	s.startPublish(w, *t.Publish, 0)
}

// startPublish lance la publication (réglages validés) et répond 202, ou 409 si une
// publication du topo est déjà en cours. topoMTime : nouvelle date de topo.yaml à
// renvoyer (0 : aucune).
func (s *scope) startPublish(w http.ResponseWriter, cfg model.Publish, topoMTime int64) {
	key := s.v.key
	s.pub.mu.Lock()
	if j := s.pub.jobs[key]; j != nil && j.State == jobRunning {
		s.pub.mu.Unlock()
		apiError(w, 409, "une publication est déjà en cours")
		return
	}
	if s.pub.jobs == nil {
		s.pub.jobs = map[string]*pubJob{}
	}
	job := &pubJob{State: jobRunning, Step: "Vérification du topo", Started: time.Now(), Branch: cfg.BranchName(), PagesURL: cfg.PagesURL()}
	s.pub.jobs[key] = job
	s.pub.mu.Unlock()
	bg := s.bg
	if bg == nil {
		bg = context.Background()
	}
	s.wg.Add(1)
	go func() { defer s.wg.Done(); defer s.recoverTask("runPublish"); s.runPublish(bg, key, cfg) }()
	resp := map[string]any{"job": s.pub.get(key)}
	if topoMTime != 0 {
		resp["topo_mtime"] = strconv.FormatInt(topoMTime, 10)
	}
	writeJSON(w, 202, resp)
}

// runPublish construit le site (et le PDF) dans le cache du serveur, puis le publie.
func (s *scope) runPublish(ctx context.Context, key string, cfg model.Publish) {
	step := func(txt string) { s.pub.update(key, func(j *pubJob) { j.Step = txt }) }
	var res pages.Result
	err := s.safely("la publication", func() (e error) { res, e = s.buildAndPublish(ctx, cfg, step, nil); return })
	now := time.Now()
	s.pub.update(key, func(j *pubJob) {
		j.Finished = &now
		j.Step = ""
		if err != nil {
			j.State, j.Error = jobError, scrubPaths(err.Error())
			return
		}
		j.State, j.Result = jobDone, &res
	})
	if err != nil {
		s.logf("publication de %s : %v", key, err)
	} else {
		s.logf("publication de %s : %s, %d fichiers, branche %s", key, res.Commit, res.Files, cfg.BranchName())
	}
	s.broadcast("publish:" + key)
}

// extra : fichiers ajoutés à la racine du site publié (pages.Options.Extra).
func (s *scope) buildAndPublish(ctx context.Context, cfg model.Publish, step func(string), extra map[string][]byte) (pages.Result, error) {
	var res pages.Result
	out, cleanup, err := BuildSite(ctx, BuildOptions{Dir: s.dir, PDF: cfg.PDF, Cache: s.cache, TmpDir: s.cacheDir,
		TypstTimeout: s.opts.TypstTimeout, AllowExternalTheme: s.opts.AllowExternalTheme, Step: step})
	if err != nil {
		return res, err
	}
	defer cleanup()
	step("Envoi vers le dépôt")
	msg := "Publication du topo"
	if v := s.opts.Version; v != "" {
		msg += " (croquis " + v + ")"
	}
	// dépôt de la forge du compte connecté : git reçoit l'accès du compte, puis le site
	// est activé sur la branche (GitHub Pages : une fois, sans passer par les réglages)
	owner, repo, onForge := s.gh.repoOf(cfg.Git)
	var acct *github.Account
	if onForge {
		acct = s.gh.account()
	}
	o := pages.Options{URL: cfg.Git, Branch: cfg.BranchName(), Message: msg, WorkDir: s.cacheDir, Extra: extra}
	f := s.gh.forge(acct)
	if acct != nil {
		o.Env = f.GitEnv(*acct)
	}
	res, err = pages.Publish(ctx, out, o)
	if err != nil || acct == nil || f.PagesBranch() == "" {
		return res, err
	}
	if up, ok := f.(forge.PagesUpload); ok {
		step("Envoi du site à " + f.Name() + " Pages")
		if err := up.UploadPages(ctx, acct.Token, owner, repo, out, extra); err != nil {
			return res, err
		}
	}
	step("Activation du site sur " + f.Name())
	u, perr := f.EnablePages(ctx, acct.Token, owner, repo, cfg.BranchName())
	switch {
	case perr != nil:
		w := f.Name() + " n'a pas pu activer le site (" + perr.Error() + ")"
		if f.Kind() == forge.KindGitHub {
			w += " : dans le dépôt, Settings › Pages, choisissez la branche " + cfg.BranchName() + "."
		}
		res.Warnings = append(res.Warnings, w)
	case u != "":
		s.pub.update(s.v.key, func(j *pubJob) { j.PagesURL = u })
	}
	return res, nil
}

// BuildOptions : construction du site d'un topo pour le publier.
type BuildOptions struct {
	Dir                string // dossier du topo
	PDF                bool   // joindre le PDF (et celui de chaque site)
	Cache              *imgproc.Cache
	TmpDir             string // dossier des constructions (le site y est construit puis supprimé par cleanup)
	TypstTimeout       time.Duration
	AllowExternalTheme bool
	Step               func(string) // étape en cours (texte), peut être nil
	// EmbeddedThemeOnly : refuser un thème de topo (service hébergé : un thème est du code,
	// seul le thème embarqué, réglé par la page Apparence, est autorisé).
	EmbeddedThemeOnly bool
}

// BuildSite construit à neuf le site du topo (comme croquis build --site --pdf) dans un
// dossier temporaire et renvoie le dossier du site ; cleanup supprime le tout. Le topo
// et le thème sont chargés à part : une construction longue ne bloque pas l'édition.
// Publication Git (croquis serve) et service hébergé (croquis-host) l'utilisent.
func BuildSite(ctx context.Context, o BuildOptions) (siteDir string, cleanup func(), err error) {
	step := o.Step
	if step == nil {
		step = func(string) {}
	}
	t, err := model.Load(o.Dir)
	if err != nil {
		return "", nil, err
	}
	if o.EmbeddedThemeOnly && !theme.HostedOK(t.Dir, t.Theme) {
		return "", nil, i18n.Errorf("thème « %s » refusé : le service hébergé n'accepte que le thème intégré, ses variantes et les réglages de la page Apparence (réglable par la page Apparence)", t.Theme)
	}
	th, err := theme.Load(t.Dir, t.Theme, o.AllowExternalTheme)
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = th.Close() }()
	for _, is := range t.Check() {
		if !is.Warning {
			return "", nil, i18n.Errorf("le topo a des erreurs à corriger avant de publier : %s : %v", is.Where, is.Err)
		}
	}
	// sites en construction : publiés seulement nommés (grisés), sans aucune de leurs pages
	if t, err = t.WithoutDrafts(); err != nil {
		return "", nil, err
	}
	out, err := os.MkdirTemp(o.TmpDir, "publish-")
	if err != nil {
		return "", nil, err
	}
	cleanup = func() { _ = os.RemoveAll(out) }
	fail := func(e error) (string, func(), error) { cleanup(); return "", nil, e }
	rc := func(sub string) *render.Context {
		return &render.Context{NoSystemFonts: o.EmbeddedThemeOnly, Topo: t, Theme: th, OutDir: filepath.Join(out, sub), Cache: o.Cache, TypstTimeout: o.TypstTimeout,
			Logf: func(string, ...any) {}}
	}
	sr := site.Renderer{LangPDFs: map[string]site.PDFSet{}}
	if o.PDF {
		for _, l := range t.PublishedLangs() {
			tl, sub := t.Localized(l), "pdf"
			if l != t.Lang {
				sub = "pdf." + l
			}
			step("Construction du PDF" + langStep(t, l))
			c := rc(sub)
			c.Topo = tl
			if err := safefs.Adopt(c.OutDir); err != nil {
				return fail(err)
			}
			if err := (pdf.Renderer{Cover: true}).Render(ctx, c); err != nil {
				return fail(i18n.Errorf("PDF : %w", err))
			}
			set := site.PDFSet{PDF: filepath.Join(c.OutDir, tl.FileBase()+".pdf"), Covers: map[string]string{"": pdf.CoverPath(c.OutDir, tl.FileBase())}}
			// version « 1955 » proposée en plus du style du topo
			c5 := rc(sub + ".v1955")
			c5.Topo = tl
			drawn, closeTheme, err := render.Version1955(c5)
			if err != nil {
				return fail(err)
			}
			if drawn != nil {
				step("PDF de la version 1955" + langStep(t, l))
				err := safefs.Adopt(drawn.OutDir)
				if err == nil {
					err = (pdf.Renderer{Cover: true}).Render(ctx, drawn)
				}
				if err != nil {
					closeTheme()
					return fail(i18n.Errorf("PDF de la version 1955 : %w", err))
				}
				set.PDF1955 = filepath.Join(drawn.OutDir, tl.FileBase()+".pdf")
				set.Covers[site.Cover1955] = pdf.CoverPath(drawn.OutDir, tl.FileBase())
			}
			closeTheme()
			if t.MultiSite() { // et le PDF de chaque site seul (lien sur sa page)
				set.SitePDFs = map[string]string{}
				for _, st := range tl.Sites {
					step("PDF du site " + st.Name + langStep(t, l))
					ts := tl.ForSite(st.Slug)
					cs := rc(sub + "-" + st.Slug)
					cs.Topo = ts
					if err := safefs.Adopt(cs.OutDir); err != nil {
						return fail(err)
					}
					if err := (pdf.Renderer{Cover: true}).Render(ctx, cs); err != nil {
						return fail(i18n.Errorf("PDF du site %s : %w", st.Name, err))
					}
					set.SitePDFs[st.Slug] = filepath.Join(cs.OutDir, ts.FileBase()+".pdf")
					set.Covers[st.Slug] = pdf.CoverPath(cs.OutDir, ts.FileBase())
				}
			}
			// fascicule des voies choisies de chaque site qui en a (lien à l'accueil et sur la page du site)
			for _, st := range tl.Sites {
				tb := pdf.BookletTopo(tl, st.Slug)
				if tb == nil {
					continue
				}
				step("Fascicule des voies choisies " + st.Name + langStep(t, l))
				cb := rc(sub + "_choix_" + st.Slug)
				cb.Topo, cb.PDFScope = tb, pdf.ScopeChoices
				if err := safefs.Adopt(cb.OutDir); err != nil {
					return fail(err)
				}
				if err := (pdf.Renderer{Cover: true}).Render(ctx, cb); err != nil {
					return fail(i18n.Errorf("fascicule du site %s : %w", st.Name, err))
				}
				if set.Booklets == nil {
					set.Booklets = map[string]string{}
				}
				set.Booklets[st.Slug] = filepath.Join(cb.OutDir, tb.FileBase()+".pdf")
				set.Covers[site.BookletCoverKey(st.Slug)] = pdf.CoverPath(cb.OutDir, tb.FileBase())
			}
			// affiche de chaque site qui en demande une (lien sur la page du site)
			for _, st := range tl.Sites {
				tp := tl.PosterTopo(st.Slug)
				if tp == nil {
					continue
				}
				step("Affiche du site " + st.Name + langStep(t, l))
				cp := rc(sub + "_affiche_" + st.Slug)
				cp.Topo, cp.PDFScope = tp, pdf.ScopePoster
				if err := safefs.Adopt(cp.OutDir); err != nil {
					return fail(err)
				}
				if err := (pdf.Renderer{}).Render(ctx, cp); err != nil {
					return fail(i18n.Errorf("affiche du site %s : %w", st.Name, err))
				}
				if set.Posters == nil {
					set.Posters = map[string]string{}
				}
				set.Posters[st.Slug] = filepath.Join(cp.OutDir, tp.FileBase()+".pdf")
			}
			if l == t.Lang {
				sr.PDF, sr.PDF1955, sr.SitePDFs, sr.Booklets, sr.Posters, sr.Covers = set.PDF, set.PDF1955, set.SitePDFs, set.Booklets, set.Posters, set.Covers
			} else {
				sr.LangPDFs[l] = set
			}
		}
	}
	step("Construction du site")
	c := rc("site")
	if err := safefs.Adopt(c.OutDir); err != nil {
		return fail(err)
	}
	if err := sr.Render(ctx, c); err != nil {
		return fail(i18n.Errorf("site : %w", err))
	}
	return c.OutDir, cleanup, nil
}

// ---- service hébergé : publication par la file de tâches du service ----

// HostedPublication : état de la publication d'un topo hébergé (site servi par le service).
type HostedPublication struct {
	URL       string     `json:"url"`               // adresse du site en ligne (avant toute publication : celle qu'il aura)
	Domains   []string   `json:"domains,omitempty"` // domaines propres du topo
	State     string     `json:"state"`             // "" (jamais) | queued | running | done | error
	Step      string     `json:"step,omitempty"`
	PDF       bool       `json:"pdf"`
	Started   *time.Time `json:"started,omitempty"`
	Finished  *time.Time `json:"finished,omitempty"`
	Error     string     `json:"error,omitempty"`
	Files     int        `json:"files"`
	Bytes     int64      `json:"bytes"`
	Published *time.Time `json:"published,omitempty"` // dernière publication réussie
}

// ErrPublishBusy : une publication du topo est déjà en attente ou en cours.
var ErrPublishBusy = i18n.New("une publication de ce topo est déjà en cours")

// Publisher : publication dans le service hébergé (croquis-host) ; nil : publication Git.
type Publisher interface {
	Status(ctx context.Context, r *http.Request, topo string) (HostedPublication, error)
	Publish(ctx context.Context, r *http.Request, topo string, pdf bool) error
}

func (s *scope) hostedPublishGet(w http.ResponseWriter, r *http.Request) {
	st, err := s.opts.Publisher.Status(r.Context(), r, s.v.key)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	writeJSON(w, 200, map[string]any{"hosted": st, "typst": typstAvailable()})
}

func (s *scope) hostedPublish(w http.ResponseWriter, r *http.Request) {
	var req struct {
		PDF bool `json:"pdf"`
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	if _, _, err := s.loadTopo(); err != nil {
		s.failLoad(w, err)
		return
	}
	if err := s.opts.Publisher.Publish(r.Context(), r, s.v.key, req.PDF); err != nil {
		if errors.Is(err, ErrPublishBusy) {
			apiError(w, 409, "%v", err)
			return
		}
		apiError(w, 500, "%v", err)
		return
	}
	s.hostedPublishGet(w, r)
}

// langStep : suffixe d'une étape de publication dans une autre langue que la principale (« (EN) ») ; l'éditeur
// traduit l'étape par son début, le suffixe reste tel quel.
func langStep(t *model.Topo, lang string) string {
	if lang == t.Lang {
		return ""
	}
	return " (" + strings.ToUpper(lang) + ")"
}
