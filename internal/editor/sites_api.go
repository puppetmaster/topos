package editor

import (
	"encoding/json"
	"maps"
	"net/http"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/puppetmaster/topos/internal/model"
)

// Gestion des sites (topo à un ou plusieurs sites d'escalade). Mêmes protections
// que les autres écritures (Host, Origin, jeton, JSON exigé, corps borné,
// contrôle de conflit sur la date de modification) ; les actions de gestion sont
// sérialisées par le verrou de topo.yaml.
//
//	GET  /api/sites                      -> { sites: [...], topoMTime, manualOrder, multi }
//	POST /api/sites          {name, sector?, topo_mtime}  crée sites/<slug>/ (+ un premier secteur)
//	POST /api/sites/order    {slugs, topo_mtime}          ordre des sites (`sites:` de topo.yaml)
//	GET  /api/site/{site}                -> métadonnées du site (voir siteJSON)
//	POST /api/site/{site}    {mtime, name, description, approach, location, parking?, foot?, panorama}
//	POST /api/site/{site}/delete {name, topo_mtime}       dossier du site mis à la corbeille
//	POST /api/migrate        {dry_run?}                    convertit un topo hérité (croquis migrate)
//
// Les secteurs d'un site : /api/site/{site}/sector/{slug}[/photo|/delete],
// /api/site/{site}/sectors et /api/site/{site}/sectors/order (mêmes traitements
// que les routes sans site, qui restent valables quand le slug est unique).

const maxSiteBody = 256 << 10

// siteJSON : un site et ses métadonnées. MTime est la date de modification
// (ns, chaîne) de File (site.yaml, ou topo.yaml pour un site implicite).
type siteJSON struct {
	Slug        string `json:"slug"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Approach    string `json:"approach"`
	// Warning : avertissement du site (site.yaml seulement : toujours vide pour un site implicite).
	Warning string `json:"warning"`
	// Draft : site en construction (publié seulement nommé, grisé).
	Draft    bool     `json:"draft"`
	Implicit bool     `json:"implicit"`
	File     string   `json:"file"`
	MTime    int64    `json:"mtime,string"`
	Location *locJSON `json:"location"`
	Parking  *locJSON `json:"parking"`
	Foot     *locJSON `json:"foot"`
	// Trail : sentier d'approche, points [lat, lon] (toujours présent).
	Trail    model.Trail `json:"trail"`
	Panorama *panoJSON   `json:"panorama"`
	// Thumb : vignette choisie (image relative au topo et adresse) ; absente = automatique.
	Thumb *panoJSON `json:"thumb"`
	// Cover : couverture du PDF du site seul ; absente = la vignette, sinon une mosaïque.
	Cover *panoJSON `json:"cover"`
	// CoverDesign : couverture composée (textes, cadrage, fond) ; CoverAspect : largeur / hauteur de la page.
	CoverDesign *model.CoverDesign `json:"cover_design"`
	CoverAspect float64            `json:"cover_aspect"`
	// Poster : affiche du site ; absente = aucune.
	Poster  *posterJSON    `json:"poster"`
	Sectors []sectorRef    `json:"sectors"`
	Routes  int            `json:"routes"`
	Limits  map[string]int `json:"limits"`
}

// siteSaveRequest : état complet de site.yaml (voir model.SiteEdit). Les chemins
// d'image sont relatifs au dossier du topo (comme ceux de /api/images).
type siteSaveRequest struct {
	MTime       int64  `json:"mtime,string"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Approach    string `json:"approach"`
	// Warning : absent (ou null) = inchangé, "" = retiré (un client ancien ne l'efface pas).
	Warning *string `json:"warning"`
	// Draft : absent = inchangé ; vrai = en construction ; faux = publié.
	Draft    *bool    `json:"draft"`
	Location *locJSON `json:"location"`
	Parking  optLoc   `json:"parking"` // absent = inchangé, null = retiré
	Foot     optLoc   `json:"foot"`
	// Trail : absent = inchangé, [] = retiré.
	Trail    *model.Trail `json:"trail"`
	Panorama *panoJSON    `json:"panorama"`
	// Thumb : image de la vignette relative au topo ; absent = inchangée, "" = automatique.
	Thumb *string `json:"thumb"`
	// Cover : couverture du PDF du site (relative au topo) ; absent = inchangée, "" = automatique.
	Cover *string `json:"cover"`
	// CoverDesign : couverture composée ; absent = inchangée, objet vide = retirée.
	CoverDesign *model.CoverDesign `json:"cover_design"`
	// Poster : absent = inchangée, null = retirée.
	Poster optPoster `json:"poster"`
}

// posterJSON : l'affiche d'un site ; image relative au topo (vide : celle du panorama) et son adresse.
type posterJSON struct {
	Image   string                `json:"image"`
	URL     string                `json:"url"`
	Credit  string                `json:"credit"`
	Style   string                `json:"style"`
	Sectors map[string][2]float64 `json:"sectors"`
}

// optPoster : comme optLoc, distingue une clé absente d'une clé `null`.
type optPoster struct {
	Set bool
	P   *posterJSON
}

func (o *optPoster) UnmarshalJSON(b []byte) error {
	o.Set = true
	return json.Unmarshal(b, &o.P)
}

func (s *scope) siteView(t *model.Topo, st *model.Site) siteJSON {
	v := siteJSON{
		Slug: st.Slug, Name: st.Name, Description: st.Description, Approach: st.Approach, Warning: st.Warning, Draft: st.Draft, Implicit: st.Implicit,
		File: s.mustRel(st.Path), Sectors: []sectorRef{}, Routes: st.NumRoutes(),
		Limits: map[string]int{"name": model.MaxSiteName, "approach": model.MaxSiteApproach, "description": model.MaxSiteDescription, "caption": model.MaxCaptionLen, "warning": model.MaxWarningLen},
	}
	v.MTime = st.MTime // date du contenu chargé, voir sectorView
	v.CoverDesign = s.coverDesignView(st.CoverDesign, s.relRoot)
	if _, th, err := s.loadTopo(); err == nil {
		v.CoverAspect = coverAspect(t, th)
	}
	if l := st.Location; l != nil {
		v.Location = &locJSON{Lat: l.Lat, Lon: l.Lon}
	}
	if l := st.Parking; l != nil {
		v.Parking = &locJSON{Lat: l.Lat, Lon: l.Lon}
	}
	if l := st.Foot; l != nil {
		v.Foot = &locJSON{Lat: l.Lat, Lon: l.Lon}
	}
	v.Trail = append(model.Trail{}, st.Trail...)
	if p := st.Panorama; p != nil && p.Image != "" {
		img := p.Image
		if rel, err := s.relRoot(p.Abs); err == nil {
			img = rel
		}
		v.Panorama = &panoJSON{Image: img, Caption: p.Caption, URL: s.mediaURL(p.Abs), Annotations: panoAnnots(p)}
	}
	if st.Thumb != "" {
		img := st.Thumb
		if rel, err := s.relRoot(st.ThumbAbs); err == nil {
			img = rel
		}
		v.Thumb = &panoJSON{Image: img, URL: s.mediaURL(st.ThumbAbs)}
	}
	if st.Cover != "" {
		img := st.Cover
		if rel, err := s.relRoot(st.CoverAbs); err == nil {
			img = rel
		}
		v.Cover = &panoJSON{Image: img, URL: s.mediaURL(st.CoverAbs)}
	}
	if p := st.Poster; p != nil {
		v.Poster = &posterJSON{Image: p.Image, Credit: p.Credit, Style: p.Style, Sectors: map[string][2]float64{}}
		if p.Image != "" {
			if rel, err := s.relRoot(p.Abs); err == nil {
				v.Poster.Image = rel
			}
			v.Poster.URL = s.mediaURL(p.Abs)
		}
		maps.Copy(v.Poster.Sectors, p.Sectors)
	}
	for _, x := range st.Sectors {
		v.Sectors = append(v.Sectors, sectorRef{st.Slug, x.Slug, x.Name})
	}
	return v
}

// handleSites : GET /api/sites.
func (s *scope) handleSites(w http.ResponseWriter, r *http.Request) {
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	out := []siteJSON{}
	for _, st := range t.Sites {
		out = append(out, s.siteView(t, st))
	}
	writeJSON(w, 200, map[string]any{
		"sites": out, "topoMTime": strconv.FormatInt(t.MTime, 10), "manualOrder": len(t.SiteOrder) > 0,
		"multi": t.MultiSite(), "legacy": len(t.Sites) == 1 && t.Sites[0].Implicit,
	})
}

// handleSiteGet : GET /api/site/{site}.
func (s *scope) handleSiteGet(w http.ResponseWriter, r *http.Request) {
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	st := t.Site(r.PathValue("site"))
	if st == nil {
		apiError(w, 404, "site introuvable")
		return
	}
	writeJSON(w, 200, s.siteView(t, st))
}

// handleSiteSave : POST /api/site/{site} — voir model.SaveSite.
func (s *scope) handleSiteSave(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxSiteBody)
	var req siteSaveRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	if req.MTime == 0 {
		apiError(w, 400, "mtime manquant")
		return
	}
	defer s.topoLock()()
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	st := t.Site(r.PathValue("site"))
	if st == nil {
		apiError(w, 404, "site introuvable")
		return
	}
	if st.Implicit {
		apiError(w, 400, "ce topo est au format hérité : ses métadonnées sont dans topo.yaml (POST /api/topo) ; convertissez-le (POST /api/migrate) pour avoir des sites")
		return
	}
	e, err := s.siteEditFrom(st, &req)
	if err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	mt, err := model.SaveSite(s.siteBase(st), st, e, req.MTime)
	// couverture composée (format 2), nouveaux traits et pictogrammes du panorama (format 8), sentier (format 9), affiche (format 14) : le fichier racine
	// dont le site dépend passe à ce format
	need := 1
	if !e.CoverDesign.Empty() {
		need = model.FormatCoverDesign
	}
	if e.Panorama != nil {
		need = max(need, model.AnnotFormat(e.Panorama.Annotations))
	}
	if e.Trail != nil && len(*e.Trail) > 0 {
		need = max(need, model.FormatAccess)
	}
	if e.Poster != nil {
		need = max(need, model.FormatPoster)
	}
	if err == nil && need > 1 {
		root := filepath.Join(s.dir, "topo.yaml")
		if s.lib {
			root = filepath.Join(s.root, model.LibraryFile)
		}
		_, err = model.RaiseFormatFile(root, need)
	}
	s.invalidateLoad()
	if err == nil {
		s.carryTranslations(t)
	}
	if err != nil {
		apiWriteError(w, err, "rechargez le site pour récupérer ses modifications (vos changements non enregistrés seraient perdus)")
		return
	}
	t, _, err = s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	st = t.Site(st.Slug)
	if st == nil {
		apiError(w, 500, "site introuvable après écriture")
		return
	}
	v := s.siteView(t, st)
	v.MTime = mt // la date de NOTRE écriture, jamais celle d'une version plus récente
	writeJSON(w, 200, v)
}

// siteEditFrom traduit la requête d'enregistrement d'un site en SiteEdit (le
// panorama passe d'un chemin relatif au topo à un chemin relatif au site).
func (s *scope) siteEditFrom(st *model.Site, req *siteSaveRequest) (model.SiteEdit, error) {
	e := model.SiteEdit{Name: req.Name, Description: req.Description, Approach: req.Approach, Draft: req.Draft}
	if req.Thumb != nil {
		th := strings.TrimSpace(*req.Thumb)
		if th != "" {
			rel, err := filepath.Rel(st.Dir, filepath.Join(s.root, filepath.FromSlash(th)))
			if err != nil {
				return e, badReqf("vignette : chemin d'image invalide")
			}
			th = filepath.ToSlash(rel)
		}
		e.Thumb = &th
	}
	if req.Cover != nil {
		cv := strings.TrimSpace(*req.Cover)
		if cv != "" {
			rel, err := filepath.Rel(st.Dir, filepath.Join(s.root, filepath.FromSlash(cv)))
			if err != nil {
				return e, badReqf("couverture : chemin d'image invalide")
			}
			cv = filepath.ToSlash(rel)
		}
		e.Cover = &cv
	}
	if d := req.CoverDesign; d != nil {
		// images posées : chemins relatifs à la racine (comme /api/images) -> relatifs au dossier du site
		for i := range d.Shapes {
			if sh := &d.Shapes[i]; sh.Kind == "image" && sh.File != "" {
				rel, err := filepath.Rel(st.Dir, filepath.Join(s.root, filepath.FromSlash(sh.File)))
				if err != nil {
					return e, badReqf("couverture : chemin d'image invalide")
				}
				sh.File = filepath.ToSlash(rel)
			}
		}
	}
	e.CoverDesign = req.CoverDesign
	if req.Warning != nil {
		w, err := checkWarning("avertissement du site", *req.Warning)
		if err != nil {
			return e, err
		}
		e.Warning = &w
	}
	if l := req.Location; l != nil {
		e.Location = &model.Location{Lat: l.Lat, Lon: l.Lon}
	}
	e.Parking, e.Foot, e.ParkingSet, e.FootSet = req.Parking.model(), req.Foot.model(), req.Parking.Set, req.Foot.Set
	e.Trail = req.Trail
	e.PosterSet = req.Poster.Set
	if p := req.Poster.P; p != nil {
		e.Poster = &model.Poster{Credit: p.Credit, Style: p.Style, Sectors: p.Sectors}
		if img := strings.TrimSpace(p.Image); img != "" {
			rel, err := filepath.Rel(st.Dir, filepath.Join(s.root, filepath.FromSlash(img)))
			if err != nil {
				return e, badReqf("affiche : chemin d'image invalide")
			}
			e.Poster.Image = filepath.ToSlash(rel)
		}
	}
	if p := req.Panorama; p != nil && p.Image != "" {
		rel, err := filepath.Rel(st.Dir, filepath.Join(s.root, filepath.FromSlash(p.Image)))
		if err != nil {
			return e, badReqf("panorama : chemin d'image invalide")
		}
		e.Panorama = &model.Panorama{Image: filepath.ToSlash(rel), Caption: p.Caption, Annotations: annotsFrom(p)}
	} else if p != nil && p.Caption != "" {
		e.Panorama = &model.Panorama{Caption: p.Caption} // refusé par la validation : légende sans image
	}
	return e, nil
}

type sitesReq struct {
	Name      string   `json:"name"`
	Sector    string   `json:"sector"`
	Slugs     []string `json:"slugs"`
	TopoMTime int64    `json:"topo_mtime,string"`
}

func decodeSitesReq(w http.ResponseWriter, r *http.Request) (sitesReq, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var req sitesReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return req, false
	}
	return req, true
}

// handleSiteCreate : POST /api/sites {name, sector?} — crée sites/<slug>/site.yaml
// et un premier secteur, et ajoute le site à `sites:` de topo.yaml si la liste existe.
func (s *scope) handleSiteCreate(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeSitesReq(w, r)
	if !ok {
		return
	}
	if _, _, err := model.ValidSiteName(req.Name); err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	if s.lib {
		apiError(w, 400, "bibliothèque : les sites d'un topo se règlent dans la liste de ses sites (/api/library/topos/<topo>/sites)")
		return
	}
	defer s.topoLock()()
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	if len(t.Sites) == 1 && t.Sites[0].Implicit {
		apiError(w, 400, "ce topo est au format hérité (un seul site implicite) : convertissez-le d'abord (POST /api/migrate)")
		return
	}
	_, slug, _ := model.ValidSiteName(req.Name)
	if t.Site(slug) != nil {
		apiError(w, 400, "un site « %s » existe déjà", slug)
		return
	}
	slug, sectorRel, err := model.CreateSite(s.dir, req.Name, req.Sector, false)
	if err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	var wrote int64
	if len(t.SiteOrder) > 0 {
		var slugs []string
		for _, st := range t.Sites {
			slugs = append(slugs, st.Slug)
		}
		if wrote, err = model.SaveSiteListOrder(s.dir, append(slugs, slug), req.TopoMTime); err != nil {
			s.removeFile(path.Join(model.SitesDir, slug)) // sans entrée dans `sites:`, il ne serait pas chargé
			s.failSectors(w, err)
			return
		}
	}
	s.invalidateLoad()
	s.sectorsOK(w, t, nil, wrote, map[string]any{"site": slug, "slug": model.SectorSlug(path.Base(sectorRel)), "file": sectorRel})
}

// handleSiteOrder : POST /api/sites/order {slugs, topo_mtime} — ordre des sites
// (permutation des sites existants), écrit dans `sites:` de topo.yaml.
func (s *scope) handleSiteOrder(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeSitesReq(w, r)
	if !ok {
		return
	}
	if req.TopoMTime == 0 {
		apiError(w, 400, "topo_mtime manquant")
		return
	}
	if s.lib {
		apiError(w, 400, "bibliothèque : les sites d'un topo se règlent dans la liste de ses sites (/api/library/topos/<topo>/sites)")
		return
	}
	defer s.topoLock()()
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	if len(t.Sites) == 1 && t.Sites[0].Implicit {
		apiError(w, 400, "ce topo est au format hérité : pas d'ordre de sites")
		return
	}
	if len(req.Slugs) != len(t.Sites) {
		apiError(w, 400, "la liste doit contenir exactement les %d sites existants", len(t.Sites))
		return
	}
	seen := map[string]bool{}
	for _, sl := range req.Slugs {
		if t.Site(sl) == nil || seen[sl] {
			apiError(w, 400, "site %q inconnu ou en double", sl)
			return
		}
		seen[sl] = true
	}
	wrote, err := model.SaveSiteListOrder(s.dir, req.Slugs, req.TopoMTime)
	if err != nil {
		s.failSectors(w, err)
		return
	}
	s.invalidateLoad()
	s.sectorsOK(w, t, nil, wrote, nil)
}

// handleSiteDelete : POST /api/site/{site}/delete {name, topo_mtime} — « name »
// est le nom exact du site (confirmation). Le dossier du site est déplacé dans
// <topo>/.corbeille/, jamais supprimé ; refus pour le dernier site et pour le
// site implicite d'un topo hérité.
func (s *scope) handleSiteDelete(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeSitesReq(w, r)
	if !ok {
		return
	}
	if s.lib {
		apiError(w, 400, "bibliothèque : un site se supprime depuis la liste des sites (/api/library/sites/<site>/delete), s'il n'est dans aucun topo")
		return
	}
	defer s.topoLock()()
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	st := t.Site(r.PathValue("site"))
	if st == nil {
		apiError(w, 404, "site introuvable")
		return
	}
	if req.Name != st.Name {
		apiError(w, 400, "confirmation : le nom saisi ne correspond pas au nom du site")
		return
	}
	trashed, wrote, err := model.DeleteSiteAt(t, st.Slug, req.TopoMTime)
	if err != nil {
		s.invalidateLoad()
		s.failSectors(w, err)
		return
	}
	s.invalidateLoad()
	s.sectorsOK(w, t, nil, wrote, map[string]any{"trashed": trashed})
}

// handleMigrate : POST /api/migrate {dry_run?} — convertit un topo hérité (voir
// model.Migrate / `croquis migrate`) ; dry_run renvoie le plan sans rien écrire.
func (s *scope) handleMigrate(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	var req struct {
		DryRun bool `json:"dry_run"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	if s.lib {
		apiError(w, 400, "bibliothèque : ce topo est déjà au format à sites")
		return
	}
	// le verrou exclusif de migMu est pris par la route (voir Handler) : plus aucune
	// écriture en cours ni nouvelle
	defer s.topoLock()()
	p, err := model.PlanMigrate(s.dir)
	if err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	var topoMT int64
	if !req.DryRun {
		if err := p.Apply(); err != nil {
			s.invalidateLoad()
			apiError(w, 500, "%v", err)
			return
		}
		s.invalidateLoad()
		if t, _, err := s.loadTopo(); err == nil {
			topoMT = t.MTime // topo.yaml tel que la conversion l'a écrit
		}
	} else {
		topoMT = p.TopoMTime()
	}
	type move struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	moves := []move{}
	for _, m := range p.Moves {
		moves = append(moves, move{m.From, m.To})
	}
	nz := func(l []string) []string {
		if l == nil {
			return []string{}
		}
		return l
	}
	writeJSON(w, 200, map[string]any{
		"dry_run": req.DryRun, "site": p.Slug, "name": p.Name, "moves": moves, "rewrites": nz(p.Rewrites),
		"kept": nz(p.Kept), "unreferenced": nz(p.Unreferenced), "topoMTime": strconv.FormatInt(topoMT, 10),
	})
}
