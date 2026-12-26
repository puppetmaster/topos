package editor

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
)

// Espace de travail : la bibliothèque (ses topos et ses sites) ou, pour un topo
// autonome, son unique topo et ses sites. Mêmes protections que les autres écritures
// (Host, Origin, jeton, JSON exigé, corps borné, contrôle de conflit par date).
//
//	GET  /api/workspace                         -> topos et sites (cartes), sans rien charger d'autre
//	POST /api/library/topos {title, sites}      crée un topo (ses sites, dans l'ordre)
//	POST /api/library/topos/{topo}/rename {title, mtime}
//	POST /api/library/topos/{topo}/duplicate {title}
//	POST /api/library/topos/{topo}/delete {title}      corbeille ; le titre est retapé
//	POST /api/library/topos/{topo}/sites {sites, mtime}  sites choisis, dans l'ordre
//	POST /api/library/sites {name, sector, add_to, mtime}  crée un site (et l'ajoute à un topo)
//	POST /api/library/sites/{site}/delete {name}        refusée si un topo l'utilise
//	POST /api/library/convert {name, dry_run}           topo autonome -> bibliothèque (copie)

const maxWorkspaceBody = 64 << 10

type refJ struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
}

type siteMini struct {
	Slug    string `json:"slug"`
	Name    string `json:"name"`
	Missing bool   `json:"missing,omitempty"` // listé par le topo mais absent de la bibliothèque
}

type topoCard struct {
	Slug      string     `json:"slug"`
	Title     string     `json:"title"`
	Subtitle  string     `json:"subtitle"`
	Error     string     `json:"error,omitempty"`
	ErrorFile string     `json:"error_file,omitempty"` // fichier à corriger, relatif à la bibliothèque
	Sites     []siteMini `json:"sites"`
	Sectors   int        `json:"sectors"`
	Routes    int        `json:"routes"`
	Cover     string     `json:"cover"`
	MTime     string     `json:"mtime"`
	Legacy    bool       `json:"legacy,omitempty"`
}

type siteCard struct {
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	Error     string `json:"error,omitempty"`
	ErrorFile string `json:"error_file,omitempty"`
	Sectors   int    `json:"sectors"`
	Routes    int    `json:"routes"`
	Drawn     int    `json:"drawn"`
	Photos    int    `json:"photos"`
	Warn      bool   `json:"warn"` // interdiction ou avertissement
	Cover     string `json:"cover"`
	UsedBy    []refJ `json:"used_by"`
	MTime     string `json:"mtime"`
}

// topoKeyOf : identifiant d'un topo dans l'API (topo autonome : son identifiant stable).
func (s *Server) topoKeyOf(ts *model.TopoSummary) string {
	if s.standalone {
		return s.soleKey
	}
	return ts.Slug
}

// fileOfErr devine le fichier à corriger pour un topo ou un site en erreur.
func relErrFile(kind, slug string, standalone bool) string {
	switch {
	case kind == "topo" && standalone:
		return "topo.yaml"
	case kind == "topo":
		return filepath.ToSlash(filepath.Join(model.ToposDir, slug, "topo.yaml"))
	case standalone:
		return filepath.ToSlash(filepath.Join(model.SitesDir, slug, model.SiteFile))
	}
	return filepath.ToSlash(filepath.Join(model.SitesDir, slug, model.SiteFile))
}

func (s *Server) siteCardOf(ws *model.Workspace, ss *model.SiteSummary) siteCard {
	c := siteCard{Slug: ss.Slug, Name: ss.Name, Sectors: ss.Sectors, Routes: ss.Routes, UsedBy: []refJ{}, MTime: strconv.FormatInt(ss.MTime, 10)}
	if ss.Err != nil {
		c.Error = ss.Err.Error()
		c.ErrorFile = relErrFile("site", ss.Slug, s.standalone)
	}
	if st := ss.Site; st != nil {
		c.Warn = render.SiteHasWarning(st)
		for _, x := range st.Sectors {
			c.Photos += len(x.Photos)
			for _, r := range x.Routes {
				if r.Drawn() {
					c.Drawn++
				}
			}
		}
		c.Cover = s.siteCover(st)
	}
	for _, tslug := range ws.Library.UsedBy(ss.Slug) {
		if ts := ws.Library.Topo(tslug); ts != nil {
			c.UsedBy = append(c.UsedBy, refJ{Slug: s.topoKeyOf(ts), Title: ts.Title})
		}
	}
	return c
}

// siteCover : le panorama du site, à défaut la première photo de son premier secteur.
func (s *Server) siteCover(st *model.Site) string {
	if p := st.Panorama; p != nil && p.Abs != "" {
		if u := s.mediaURL(p.Abs); u != "" {
			return u
		}
	}
	for _, x := range st.Sectors {
		if len(x.Photos) > 0 {
			return s.mediaURL(x.Photos[0].Abs)
		}
	}
	return ""
}

func (s *Server) topoCardOf(ws *model.Workspace, ts *model.TopoSummary) topoCard {
	c := topoCard{Slug: s.topoKeyOf(ts), Title: ts.Title, Subtitle: ts.Subtitle, Sites: []siteMini{}, Sectors: ts.Sectors, Routes: ts.Routes, MTime: strconv.FormatInt(ts.MTime, 10)}
	if ts.Err != nil {
		c.Error = ts.Err.Error()
		c.ErrorFile = relErrFile("topo", ts.Slug, s.standalone)
	}
	for _, slug := range ts.SiteSlugs {
		m := siteMini{Slug: slug, Name: slug}
		if ss := ws.Library.Site(slug); ss != nil {
			m.Name = ss.Name
		} else {
			m.Missing = true
		}
		c.Sites = append(c.Sites, m)
	}
	if t := ts.Topo; t != nil {
		c.Legacy = len(t.Sites) == 1 && t.Sites[0].Implicit
		if t.CoverAbs != "" {
			c.Cover = s.mediaURL(t.CoverAbs)
		}
		if c.Cover == "" && t.Panorama != nil && t.Panorama.Abs != "" {
			c.Cover = s.mediaURL(t.Panorama.Abs)
		}
		for _, st := range t.Sites {
			if c.Cover == "" {
				c.Cover = s.siteCover(st)
			}
		}
	}
	return c
}

func (s *Server) handleWorkspace(w http.ResponseWriter, r *http.Request) {
	ws, err := s.workspace()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	topos := []topoCard{}
	for _, ts := range ws.Library.Topos {
		topos = append(topos, s.topoCardOf(ws, ts))
	}
	sites := []siteCard{}
	for _, ss := range ws.Library.Sites {
		sites = append(sites, s.siteCardOf(ws, ss))
	}
	legacy := false
	if s.standalone && len(topos) == 1 {
		legacy = topos[0].Legacy
	}
	writeJSON(w, 200, map[string]any{
		"name": ws.Library.Name, "standalone": s.standalone, "legacy": legacy, "folder": filepath.Base(s.dir),
		"topos": topos, "sites": sites, "previewPort": s.previewPort, "previewOrigin": s.previewOrigin(), "hosted": s.hostedLinks(r), "pdf": s.opts.PDF, "remote": s.opts.Remote, "trashDir": model.TrashDir,
		"desktop": s.opts.OpenURL != nil, "switch": s.opts.Switcher != nil, "menubar": s.opts.MenuBar != nil, "limits": map[string]int{"title": model.MaxTitle, "site_name": model.MaxSiteName},
	})
}

type workspaceReq struct {
	Title  string   `json:"title"`
	Name   string   `json:"name"`
	Sector string   `json:"sector"`
	Sites  []string `json:"sites"`
	AddTo  string   `json:"add_to"`
	MTime  int64    `json:"mtime,string"`
	DryRun bool     `json:"dry_run"`
}

func decodeWorkspaceReq(w http.ResponseWriter, r *http.Request) (workspaceReq, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, maxWorkspaceBody)
	var req workspaceReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return req, false
	}
	return req, true
}

// failWorkspace traduit l'erreur d'une opération de l'espace de travail.
func failWorkspace(w http.ResponseWriter, err error) {
	if errors.Is(err, model.ErrStandalone) {
		apiError(w, 400, "ce dossier est un topo autonome : il n'a qu'un topo. Convertissez-le en bibliothèque pour en créer d'autres et partager des sites.")
		return
	}
	apiWriteError(w, err, "rechargez la page pour récupérer les modifications")
}

// fresh relit l'espace de travail sur le disque (une opération structurelle ne se
// décide jamais sur un état en cache).
func (s *Server) fresh() (*model.Workspace, error) {
	s.invalidateWorkspace()
	return s.workspace()
}

func (s *Server) handleTopoCreate(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeWorkspaceReq(w, r)
	if !ok {
		return
	}
	ws, err := s.fresh()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	slug, err := ws.CreateTopo(req.Title, req.Sites)
	s.invalidateAll()
	if err != nil {
		failWorkspace(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"slug": slug})
}

// topoSummary renvoie le résumé du topo de cette clé de l'API (nil : inconnu).
func (s *Server) topoSummary(ws *model.Workspace, key string) *model.TopoSummary {
	if s.standalone {
		if key == s.soleKey && len(ws.Library.Topos) == 1 {
			return ws.Library.Topos[0]
		}
		return nil
	}
	return ws.Library.Topo(key)
}

func (s *Server) handleTopoRename(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeWorkspaceReq(w, r)
	if !ok {
		return
	}
	ws, err := s.fresh()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	ts := s.topoSummary(ws, r.PathValue("topo"))
	if ts == nil {
		apiError(w, 404, "topo introuvable")
		return
	}
	mt, err := ws.RenameTopo(ts.Slug, req.Title, req.MTime)
	s.invalidateAll()
	if err != nil {
		failWorkspace(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"mtime": strconv.FormatInt(mt, 10)})
}

func (s *Server) handleTopoDuplicate(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeWorkspaceReq(w, r)
	if !ok {
		return
	}
	ws, err := s.fresh()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	ts := s.topoSummary(ws, r.PathValue("topo"))
	if ts == nil {
		apiError(w, 404, "topo introuvable")
		return
	}
	slug, err := ws.DuplicateTopo(ts.Slug, req.Title)
	s.invalidateAll()
	if err != nil {
		failWorkspace(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"slug": slug})
}

func (s *Server) handleTopoDelete(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeWorkspaceReq(w, r)
	if !ok {
		return
	}
	ws, err := s.fresh()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	ts := s.topoSummary(ws, r.PathValue("topo"))
	if ts == nil {
		apiError(w, 404, "topo introuvable")
		return
	}
	if s.standalone {
		failWorkspace(w, model.ErrStandalone)
		return
	}
	if req.Title != ts.Title {
		apiError(w, 400, "confirmation : le titre saisi ne correspond pas au titre du topo")
		return
	}
	trashed, err := ws.DeleteTopo(ts.Slug)
	s.invalidateAll()
	if err != nil {
		failWorkspace(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"trashed": trashed})
}

// handleTopoSites : sites choisis par un topo, dans l'ordre. Refus de vider la liste,
// d'un doublon, d'un site inconnu ; la réponse signale les cotations qu'un site ajouté
// ne saurait pas lire (Check), sans bloquer.
func (s *Server) handleTopoSites(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeWorkspaceReq(w, r)
	if !ok {
		return
	}
	ws, err := s.fresh()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	ts := s.topoSummary(ws, r.PathValue("topo"))
	if ts == nil {
		apiError(w, 404, "topo introuvable")
		return
	}
	if len(req.Sites) == 0 {
		apiError(w, 400, "un topo garde au moins un site : ajoutez-en un autre avant de retirer celui-ci")
		return
	}
	mt, err := ws.SetTopoSites(ts.Slug, req.Sites, req.MTime)
	s.invalidateAll()
	if err != nil {
		failWorkspace(w, err)
		return
	}
	issues := []string{}
	if !s.standalone {
		if t, err := model.Load(ts.Dir); err != nil {
			issues = append(issues, err.Error())
		} else {
			for _, is := range t.Check() {
				if !is.Warning {
					issues = append(issues, is.Line(i18n.ReqLang(r)))
				}
			}
		}
	}
	writeJSON(w, 200, map[string]any{"mtime": strconv.FormatInt(mt, 10), "issues": issues})
}

// handleLibrarySiteCreate : crée un site de la bibliothèque (dossier, site.yaml,
// premier secteur) et, si add_to désigne un topo, l'ajoute à la fin de ses sites.
func (s *Server) handleLibrarySiteCreate(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeWorkspaceReq(w, r)
	if !ok {
		return
	}
	if s.standalone {
		apiError(w, 400, "topo autonome : ses sites se créent depuis son propre dossier (/api/sites)")
		return
	}
	if _, _, err := model.ValidSiteName(req.Name); err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	ws, err := s.fresh()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	var target *model.TopoSummary
	if req.AddTo != "" {
		if target = ws.Library.Topo(req.AddTo); target == nil {
			apiError(w, 404, "topo introuvable")
			return
		}
	}
	slug, sectorRel, err := ws.CreateSite(req.Name, req.Sector, false)
	s.invalidateAll()
	if err != nil {
		failWorkspace(w, err)
		return
	}
	if target != nil {
		sites := append(append([]string{}, target.SiteSlugs...), slug)
		if _, err := ws.SetTopoSites(target.Slug, sites, req.MTime); err != nil {
			s.invalidateAll()
			// le site existe, il n'est simplement dans aucun topo : on le dit
			apiError(w, 409, "le site « %s » est créé, mais il n'a pas pu être ajouté au topo « %s » : %v", req.Name, target.Title, err)
			return
		}
		s.invalidateAll()
	}
	writeJSON(w, 200, map[string]any{"site": slug, "file": sectorRel, "sector": model.SectorSlug(filepath.Base(sectorRel))})
}

// handleLibrarySiteDelete : met le site à la corbeille, sauf si un topo l'utilise ou si
// l'un des topo.yaml est illisible (on ne saurait pas s'il l'utilise).
func (s *Server) handleLibrarySiteDelete(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeWorkspaceReq(w, r)
	if !ok {
		return
	}
	if s.standalone {
		apiError(w, 400, "topo autonome : un site se supprime avec /api/site/<site>/delete")
		return
	}
	ws, err := s.fresh()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	ss := ws.Library.Site(r.PathValue("site"))
	if ss == nil {
		apiError(w, 404, "site introuvable")
		return
	}
	if req.Name != ss.Name {
		apiError(w, 400, "confirmation : le nom saisi ne correspond pas au nom du site")
		return
	}
	trashed, err := ws.DeleteSite(ss.Slug)
	s.invalidateAll()
	var inUse *model.SiteInUseError
	if errors.As(err, &inUse) {
		used := []refJ{}
		var titles []string
		for _, tslug := range inUse.Topos {
			title := tslug
			if ts := ws.Library.Topo(tslug); ts != nil {
				title = ts.Title
			}
			used = append(used, refJ{Slug: tslug, Title: title})
			titles = append(titles, "« "+title+" »")
		}
		writeJSON(w, 400, map[string]any{
			"error":   scrubPaths(fmt.Sprintf("Suppression refusée : le site « %s » est utilisé dans %s. Retirez-le d'abord de chacun de ces topos.", ss.Name, strings.Join(titles, ", "))),
			"used_by": used,
		})
		return
	}
	if err != nil {
		failWorkspace(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"trashed": trashed})
}

var convertNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._ -]{0,63}$`)

// shellQuote : texte à coller dans un shell.
func shellQuote(s string) string {
	if regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`).MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// handleConvertLibrary : copie le topo autonome en bibliothèque, dans un dossier FRÈRE
// du sien (le nom est choisi par l'utilisateur, un simple nom de dossier). Les sources
// ne sont jamais modifiées (voir model.ConvertToLibrary). dry_run : le plan seulement.
func (s *Server) handleConvertLibrary(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeWorkspaceReq(w, r)
	if !ok {
		return
	}
	if !s.standalone {
		apiError(w, 400, "ce dossier est déjà une bibliothèque")
		return
	}
	name := strings.TrimSpace(req.Name)
	if !convertNameRe.MatchString(name) || strings.Contains(name, "..") || strings.HasSuffix(name, ".") {
		apiError(w, 400, "nom de dossier invalide : lettres, chiffres, espaces, « - », « _ » et « . » (64 caractères au plus, sans « .. »)")
		return
	}
	target := filepath.Join(filepath.Dir(s.dir), name)
	if _, err := os.Lstat(target); err == nil {
		apiError(w, 400, "le dossier « %s » existe déjà à côté de celui-ci : choisissez un autre nom", name)
		return
	}
	opt := model.ConvertOptions{}
	if t := strings.TrimSpace(req.Title); t != "" {
		opt.Name = t
	}
	plan, err := model.ConvertToLibrary(target, []string{s.dir}, opt, req.DryRun)
	if err != nil {
		apiWriteError(w, err, "")
		return
	}
	type topoJ struct {
		Slug   string   `json:"slug"`
		Title  string   `json:"title"`
		Sites  []string `json:"sites"`
		Routes int      `json:"routes"`
	}
	type siteJ struct {
		Slug     string   `json:"slug"`
		Name     string   `json:"name"`
		Routes   int      `json:"routes"`
		External []string `json:"external"`
	}
	topos := []topoJ{}
	for _, t := range plan.Topos {
		topos = append(topos, topoJ{t.Slug, t.Title, t.Sites, t.Routes})
	}
	sites := []siteJ{}
	for _, st := range plan.Sites {
		ext := st.External
		if ext == nil {
			ext = []string{}
		}
		sites = append(sites, siteJ{st.Slug, st.Name, st.Routes, ext})
	}
	writeJSON(w, 200, map[string]any{
		"dry_run": req.DryRun, "name": plan.Name, "folder": name, "target": plan.Target,
		"command": "croquis serve " + shellQuote(plan.Target), "topos": topos, "sites": sites,
	})
}
