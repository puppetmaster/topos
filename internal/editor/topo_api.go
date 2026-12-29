package editor

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/puppetmaster/topos/internal/grade"
	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render/site"
	"github.com/puppetmaster/topos/internal/store/mount"
)

// Page « Topo » : topo.yaml (titre, dates, cotation, images, crédits, licence,
// PDF) et introduction (Markdown). Lecture : GET /api/topo/meta ; écriture :
// POST /api/topo (JSON, contrôle de conflit sur topo.yaml et sur le fichier
// d'introduction). Convention des futures pages : lecture GET en JSON, écriture
// POST jsonOnly avec les dates de modification (chaînes) des fichiers touchés.

type creditJSON struct {
	Orig  int      `json:"orig"`
	Role  string   `json:"role"`
	Names []string `json:"names"`
}

type locJSON struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

// optLoc : coordonnées facultatives d'une requête ; Set distingue une clé absente
// (à ne pas toucher : client ancien) d'une clé `null` (à retirer).
type optLoc struct {
	Set bool
	Loc *locJSON
}

func (o *optLoc) UnmarshalJSON(b []byte) error {
	o.Set = true
	return json.Unmarshal(b, &o.Loc)
}

func (o optLoc) model() *model.Location {
	if o.Loc == nil {
		return nil
	}
	return &model.Location{Lat: o.Loc.Lat, Lon: o.Loc.Lon}
}

func locView(l *model.Location) *locJSON {
	if l == nil {
		return nil
	}
	return &locJSON{Lat: l.Lat, Lon: l.Lon}
}

type panoJSON struct {
	Image   string `json:"image"`
	Caption string `json:"caption"`
	URL     string `json:"url,omitempty"`
	// Annotations : annotations libres du panorama ; absent d'une requête = inchangées.
	Annotations *[]model.Annotation `json:"annotations,omitempty"`
}

// panoAnnots : annotations d'un panorama pour une réponse (jamais nil).
func panoAnnots(p *model.Panorama) *[]model.Annotation {
	l := []model.Annotation{}
	if p != nil && p.Annotations != nil {
		l = p.Annotations
	}
	return &l
}

// annotsFrom : annotations d'une requête (nil = inchangées).
func annotsFrom(p *panoJSON) []model.Annotation {
	if p == nil || p.Annotations == nil {
		return nil
	}
	if *p.Annotations == nil {
		return []model.Annotation{}
	}
	return *p.Annotations
}

type pdfJSON struct {
	Paper       string `json:"paper"`
	Orientation string `json:"orientation"`
	// Booklet : fascicule des voies choisies ; à l'enregistrement, absent = inchangé.
	Booklet *bool `json:"booklet,omitempty"`
}

type introJSON struct {
	Text  string `json:"text"`
	MTime int64  `json:"mtime,string"`
}

// topoSaveRequest : état complet de la page (voir model.TopoEdit).
type topoSaveRequest struct {
	TopoMTime int64  `json:"topo_mtime,string"`
	Title     string `json:"title"`
	Subtitle  string `json:"subtitle"`
	Date      string `json:"date"`
	Lang      string `json:"lang"`
	// Langs : langues publiées en plus de Lang ; absent = inchangées.
	Langs      *[]string `json:"langs"`
	Grading    string    `json:"grading"`
	License    string    `json:"license"`
	URL        *string   `json:"url"`     // adresse du site publié ; absent = inchangée, "" = retirée
	Report     *string   `json:"report"`  // où signaler une erreur ; absent = inchangé, "" = retiré
	Weather    *bool     `json:"weather"` // météo sur le site ; absent = inchangé
	Cover      string    `json:"cover"`
	CoverTitle *bool     `json:"cover_title"` // absent = oui
	// CoverDesign : couverture composée ; absent = inchangée, objet vide = retirée.
	CoverDesign *model.CoverDesign `json:"cover_design"`
	Banner      *string            `json:"banner"` // absent = inchangée, "" = aucune
	Panorama    *panoJSON          `json:"panorama"`
	Location    *locJSON           `json:"location"`
	Parking     optLoc             `json:"parking"` // absent = inchangé, null = retiré
	Foot        optLoc             `json:"foot"`
	Authors     []creditJSON       `json:"authors"`
	PDF         pdfJSON            `json:"pdf"`
	Intro       *introJSON         `json:"intro"` // absent = introduction inchangée
	// IntroMTime : date de l'introduction chez le client (renvoyée telle quelle quand
	// l'introduction n'est pas réécrite : la réponse ne donne jamais une date qu'il n'a pas vue).
	IntroMTime int64 `json:"intro_mtime,string"`
}

// topoMeta lit l'état de la page Topo depuis le disque.
func (s *scope) topoMeta() (map[string]any, error) {
	t, th, err := s.loadTopo()
	if err != nil {
		return nil, err
	}
	m := map[string]any{
		"topo_mtime": strconv.FormatInt(t.MTime, 10),
		"title":      t.Title, "subtitle": t.Subtitle, "date": t.Date, "lang": t.Lang, "publish_langs": append([]string{}, t.Langs...),
		"grading": t.System.Name(), "theme": t.Theme,
		"license": t.License, "license_url": model.LicenseURL(t.License),
		"url": t.URL, "report": t.Report, "weather": t.Weather, "pages_url": t.Publish.PagesURL(),
		"cover": t.Cover, "cover_url": "", "cover_title": t.ShowCoverTitle(), "banner": t.Banner, "banner_url": "",
		"cover_design": s.coverDesignView(t.CoverDesign, nil), "cover_aspect": coverAspect(t, th),
		"pdf":      pdfJSON{Paper: t.PDF.Paper, Orientation: t.PDF.Orientation, Booklet: &t.PDF.Booklet},
		"gradings": grade.Names(), "licenses": model.CommonLicenses,
		"langs": model.Langs, "papers": model.Papers, "orientations": model.Orientations,
		"limits": map[string]int{"title": model.MaxTitle, "subtitle": model.MaxSubtitle, "license": model.MaxLicense,
			"caption": model.MaxCaptionLen, "credits": model.MaxCredits, "names": model.MaxCreditNames, "credit_text": model.MaxCreditText, "intro": model.MaxIntroBytes},
	}
	if t.Cover != "" {
		m["cover_url"] = s.mediaURL(t.CoverAbs)
	}
	if t.Banner != "" {
		m["banner_url"] = s.mediaURL(t.BannerAbs)
	}
	// Un topo à un seul site : la page Topo montre (et écrit) la position et le
	// panorama de ce site, comme avant les sites. Plusieurs sites : le panorama
	// du topo ; la position est propre à chaque site (/api/site/{site}).
	m["panorama"] = nil
	pano, loc := t.Panorama, (*model.Location)(nil)
	if len(t.Sites) == 1 && !s.lib {
		loc = t.Sites[0].Location
		if p := t.Sites[0].Panorama; p != nil {
			pano = p
		}
	}
	if p := pano; p != nil && p.Image != "" {
		img := p.Image
		if rel, err := s.relTopo(p.Abs); err == nil {
			img = rel // relatif au topo, comme les images proposées par /api/images
		}
		m["panorama"] = panoJSON{Image: img, Caption: p.Caption, URL: s.mediaURL(p.Abs), Annotations: panoAnnots(p)}
	}
	m["location"], m["parking"], m["foot"] = nil, nil, nil
	if l := loc; l != nil {
		m["location"] = locJSON{Lat: l.Lat, Lon: l.Lon}
	}
	if len(t.Sites) == 1 && !s.lib {
		if l := t.Sites[0].Parking; l != nil {
			m["parking"] = locJSON{Lat: l.Lat, Lon: l.Lon}
		}
		if l := t.Sites[0].Foot; l != nil {
			m["foot"] = locJSON{Lat: l.Lat, Lon: l.Lon}
		}
	}
	credits := []creditJSON{}
	for i, c := range t.Authors {
		credits = append(credits, creditJSON{Orig: i, Role: c.Role, Names: append([]string{}, c.Names...)})
	}
	m["authors"] = credits
	type opener struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	}
	openers := []opener{}
	for _, o := range t.OpenerCounts() {
		openers = append(openers, opener{o.Name, o.Count})
	}
	m["openers"] = openers
	// introduction : fichier désigné par `intro:` ; sinon vide (créé à l'enregistrement)
	intro := map[string]any{"text": t.Intro, "file": t.IntroFile, "mtime": strconv.FormatInt(t.IntroMTime, 10)}
	m["intro"] = intro
	m["sectors"] = s.sectorList(t)
	m["sites"] = s.siteList(t)
	m["multi"] = t.MultiSite() || s.lib // la position et le panorama de chaque site se règlent sur sa page
	return m, nil
}

type sectorRef struct {
	Site string `json:"site"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// siteRef : un site et ses secteurs (liste de /api/topo et /api/topo/meta).
type siteRef struct {
	Slug     string      `json:"slug"`
	Name     string      `json:"name"`
	Implicit bool        `json:"implicit"`
	MTime    string      `json:"mtime"` // date de site.yaml (ns) ; "0" pour un site implicite
	Sectors  []sectorRef `json:"sectors"`
}

// sectorList : tous les secteurs, site par site (chaque entrée porte son site).
func (s *scope) sectorList(t *model.Topo) []sectorRef {
	out := []sectorRef{}
	for st, x := range t.AllSectors() {
		out = append(out, sectorRef{st.Slug, x.Slug, x.Name})
	}
	return out
}

func (s *scope) siteList(t *model.Topo) []siteRef {
	out := []siteRef{}
	for _, st := range t.Sites {
		sr := siteRef{Slug: st.Slug, Name: st.Name, Implicit: st.Implicit, MTime: siteMTime(st), Sectors: []sectorRef{}}
		for _, x := range st.Sectors {
			sr.Sectors = append(sr.Sectors, sectorRef{st.Slug, x.Slug, x.Name})
		}
		out = append(out, sr)
	}
	return out
}

// splitTopoEdit traduit la requête de la page Topo en TopoEdit et, selon le
// format, en SiteEdit : avec un seul site de sites/, la position et le panorama de
// la page Topo sont ceux du site (écrits dans site.yaml, retirés de topo.yaml) ;
// avec plusieurs sites, la position est refusée (elle est propre à chaque site).
func (s *scope) splitTopoEdit(t *model.Topo, req *topoSaveRequest) (model.TopoEdit, *model.Site, *model.SiteEdit, error) {
	te := topoEditFrom(req)
	switch {
	case t.MultiSite() || s.lib:
		if te.Location != nil {
			return te, nil, nil, badReqf("location : à régler dans le site (PUT /api/site/{site})")
		}
		if req.Parking.model() != nil || req.Foot.model() != nil {
			return te, nil, nil, badReqf("parking, foot : à régler dans le site (PUT /api/site/{site})")
		}
		te.ParkingSet, te.FootSet = false, false
	case len(t.Sites) == 1 && !t.Sites[0].Implicit:
		st := t.Sites[0]
		se := &model.SiteEdit{Name: st.Name, Description: st.Description, Approach: st.Approach, Location: te.Location,
			Parking: te.Parking, Foot: te.Foot, ParkingSet: te.ParkingSet, FootSet: te.FootSet}
		if p := te.Panorama; p != nil && p.Image != "" {
			rel, err := filepath.Rel(st.Dir, filepath.Join(s.dir, filepath.FromSlash(p.Image)))
			if err != nil {
				return te, nil, nil, badReqf("panorama : chemin d'image invalide")
			}
			se.Panorama = &model.Panorama{Image: filepath.ToSlash(rel), Caption: p.Caption, Annotations: p.Annotations}
			te.MinFormat = model.AnnotFormat(p.Annotations) // le fichier racine dit le format de tout le topo
		}
		te.Location, te.Panorama = nil, nil
		te.Parking, te.Foot, te.ParkingSet, te.FootSet = nil, nil, false, false
		return te, st, se, nil
	}
	return te, nil, nil, nil
}

// handleTopoMeta : GET /api/topo/meta.
func (s *scope) handleTopoMeta(w http.ResponseWriter, r *http.Request) {
	m, err := s.topoMeta()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	writeJSON(w, 200, m)
}

// topoEditFrom traduit la requête de la page Topo en TopoEdit (validé ensuite par le modèle).
func topoEditFrom(req *topoSaveRequest) model.TopoEdit {
	e := model.TopoEdit{
		Title: req.Title, Subtitle: req.Subtitle, Date: req.Date, Lang: req.Lang, Langs: req.Langs, Grading: req.Grading,
		Cover: req.Cover, Banner: req.Banner, CoverTitle: req.CoverTitle == nil || *req.CoverTitle, CoverDesign: req.CoverDesign,
		License: req.License, URL: req.URL, Report: req.Report, Weather: req.Weather, PDFPaper: req.PDF.Paper, PDFOrientation: req.PDF.Orientation, PDFBooklet: req.PDF.Booklet,
	}
	if p := req.Panorama; p != nil {
		e.Panorama = &model.Panorama{Image: p.Image, Caption: p.Caption, Annotations: annotsFrom(p)}
	}
	if l := req.Location; l != nil {
		e.Location = &model.Location{Lat: l.Lat, Lon: l.Lon}
	}
	e.ParkingSet, e.FootSet = req.Parking.Set, req.Foot.Set
	e.Parking, e.Foot = req.Parking.model(), req.Foot.model()
	for _, c := range req.Authors {
		e.Authors = append(e.Authors, model.CreditEdit{Orig: c.Orig, Role: c.Role, Names: c.Names})
	}
	if req.Intro != nil {
		e.Intro = &model.IntroEdit{Text: req.Intro.Text, ModTime: req.Intro.MTime}
	}
	return e
}

// handleTopoSave : POST /api/topo — voir model.SaveTopo.
func (s *scope) handleTopoSave(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, model.MaxIntroBytes+(256<<10))
	var req topoSaveRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	if req.TopoMTime == 0 {
		apiError(w, 400, "topo_mtime manquant")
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
	e, st, se, err := s.splitTopoEdit(t, &req)
	if err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	unlock := s.topoLock()
	if se != nil { // contrôle préalable : rien n'est écrit si le site refuse ou a changé
		if err = model.CheckUnchanged(st.Path, st.MTime); err == nil {
			_, err = model.SiteYAML(s.dir, st, *se)
		}
	}
	var topoMT, introMT int64
	if err == nil {
		topoMT, introMT, err = model.SaveTopoAt(s.dir, e, req.TopoMTime)
	}
	if err == nil && se != nil {
		// le site a la date qu'il avait au chargement : modifié depuis, il n'est pas écrasé
		_, err = model.SaveSite(s.dir, st, *se, st.MTime)
	}
	unlock()
	s.invalidateLoad()
	if err == nil {
		s.carryTranslations(t)
	}
	if err != nil {
		apiWriteError(w, err, "rechargez la page pour récupérer les modifications (vos changements non enregistrés seraient perdus)")
		return
	}
	m, err := s.topoMeta()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	// dates de NOS écritures (jamais celles d'une version plus récente, que le client n'a pas vue)
	m["topo_mtime"] = strconv.FormatInt(topoMT, 10)
	if intro, ok := m["intro"].(map[string]any); ok {
		switch {
		case introMT != 0:
			intro["mtime"] = strconv.FormatInt(introMT, 10)
		case req.IntroMTime != 0:
			intro["mtime"] = strconv.FormatInt(req.IntroMTime, 10)
		}
	}
	writeJSON(w, 200, m)
}

// handleGradingImpact : GET /api/topo/grading-impact?grading=… — essai à blanc :
// combien de cotations le système demandé ne saurait pas lire. Ne modifie rien.
func (s *scope) handleGradingImpact(w http.ResponseWriter, r *http.Request) {
	sys, err := grade.Get(r.URL.Query().Get("grading"))
	if err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	gi := t.GradeImpact(sys)
	ex := gi.Examples
	if ex == nil {
		ex = []string{}
	}
	writeJSON(w, 200, map[string]any{"grading": sys.Name(), "total": gi.Total, "unreadable": gi.Unreadable, "examples": ex})
}

// handleLicense : GET /api/license?l=… — adresse résolue d'une licence (même
// fonction que le site et le PDF).
func (s *Server) handleLicense(w http.ResponseWriter, r *http.Request) {
	l := r.URL.Query().Get("l")
	if len(l) > model.MaxLicense*4 {
		apiError(w, 400, "licence trop longue")
		return
	}
	writeJSON(w, 200, map[string]string{"url": model.LicenseURL(l)})
}

type imageEntry struct {
	Path  string `json:"path"` // relatif au topo : images/x.jpg
	URL   string `json:"url"`
	Thumb string `json:"thumb"`
	W     int    `json:"w"`
	H     int    `json:"h"`
	Size  int64  `json:"size"`
}

const maxImageList = 500

// imageDirs : base de lecture et dossiers d'images proposés. Sans site : images/ du
// topo (relatif au dossier du topo). Avec un site (?site=<slug>, site de sites/
// seulement) : celui du site puis, pour un topo autonome, images/ du topo ; dans une
// bibliothèque le dossier d'images d'un site ne mène jamais à celui d'un topo (ni
// d'un autre site). Chemins relatifs à base (dossier du topo, ou racine de la
// bibliothèque pour un site).
func (s *scope) imageDirs(siteSlug string) (base string, dirs []string) {
	if siteSlug == "" {
		return s.dir, []string{model.ImagesDir}
	}
	t, _, err := s.loadTopo()
	if err != nil {
		return s.dir, []string{model.ImagesDir}
	}
	st := t.Site(siteSlug)
	if st == nil || st.Implicit {
		return s.dir, []string{model.ImagesDir}
	}
	rel := path.Join(s.mustRelRoot(st.Dir), model.ImagesDir)
	if s.lib {
		return s.root, []string{rel}
	}
	return s.dir, []string{rel, model.ImagesDir}
}

// handleImages : GET /api/images[?site=<slug>] — images du dossier images/ du site
// (s'il est demandé) et de celui du topo (niveau supérieur, fichiers ordinaires
// seulement : ni lien symbolique, ni sous-dossier, ni rien hors de ces dossiers),
// avec leurs dimensions. Lecture par os.Root.
func (s *scope) handleImages(w http.ResponseWriter, r *http.Request) {
	out := []imageEntry{}
	site := r.URL.Query().Get("site")
	base, dirs := s.imageDirs(site)
	if site != "" && s.lib && (len(dirs) != 1 || dirs[0] == model.ImagesDir) {
		apiError(w, 404, "site introuvable")
		return
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	defer func() { _ = root.Close() }() // lecture seule
	for _, dir := range dirs {
		if _, err := SafeJoin(base, dir); err != nil {
			continue
		}
		d, err := root.Open(dir)
		if err != nil {
			continue // pas de dossier, ou lien refusé
		}
		entries, err := d.ReadDir(-1)
		_ = d.Close()
		if err != nil {
			apiError(w, 500, "%v", err)
			return
		}
		sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		for _, e := range entries {
			if len(out) >= maxImageList {
				break
			}
			name := e.Name()
			if !e.Type().IsRegular() || strings.HasPrefix(name, ".") || !model.IsRaster(name) {
				continue
			}
			rel := path.Join(dir, name)
			f, err := root.Open(rel)
			if err != nil {
				continue
			}
			cfg, _, perr := imgproc.Probe(f)
			var size int64
			if st, err := f.Stat(); err == nil {
				size = st.Size()
			}
			_ = f.Close()
			if perr != nil && !errors.Is(perr, imgproc.ErrTooLarge) {
				continue // illisible : pas une image
			}
			u := s.mediaURL(filepath.Join(base, filepath.FromSlash(rel)))
			out = append(out, imageEntry{Path: rel, URL: u, Thumb: u + "?w=240", W: cfg.Width, H: cfg.Height, Size: size})
		}
	}
	writeJSON(w, 200, map[string]any{"images": out})
}

// handleTopoUpload : POST /api/topo/upload (multipart : file, kind=cover|panorama|banner|thumb|page)
// ou POST /api/site/<site>/upload (l'image va dans le dossier images/ de ce site ; le site est
// dans le chemin pour que le droit sur le site soit contrôlé, jamais dans le formulaire)
// — même chemin de réception que les photos de secteur (mêmes plafonds, nom
// réservé par création exclusive, écriture par safefs) ; l'image est copiée dans
// images/ et le YAML n'est pas touché : la page l'écrit avec « Enregistrer ».
func (s *scope) handleTopoUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+(1<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		apiError(w, 400, "envoi invalide : %v", err)
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	kind := r.FormValue("kind")
	if kind != "cover" && kind != "panorama" && kind != "banner" && kind != "thumb" && kind != "page" {
		apiError(w, 400, "type d'envoi inconnu")
		return
	}
	site := r.PathValue("site")
	if site == "" && r.FormValue("site") != "" {
		apiError(w, 400, "envoi dans un site : utilisez /api/site/<site>/upload")
		return
	}
	// image d'une page libre : toujours dans le dossier de son site (le texte la cite par un chemin relatif au site)
	if kind == "page" && site == "" {
		apiError(w, 400, "image de page : site manquant")
		return
	}
	up, ok := readImageUpload(w, r, false)
	if !ok {
		return
	}
	stem := up.stem
	if stem == "" {
		stem = kind
	}
	base, imgDir := s.dir, model.ImagesDir
	if site != "" {
		b, dirs := s.imageDirs(site)
		if (s.lib && (len(dirs) != 1 || dirs[0] == model.ImagesDir)) || len(dirs) < 1 || (!s.lib && len(dirs) < 2) {
			apiError(w, 400, "site inconnu, ou topo au format hérité (images/ à la racine)")
			return
		}
		base, imgDir = b, dirs[0]
	} else if s.provisional(w) {
		return
	}
	if _, err := SafeJoin(base, imgDir); err != nil {
		apiError(w, 403, "dossier images refusé")
		return
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	defer func() { _ = root.Close() }()
	dstRel, err := mount.Reserve(root, imgDir, stem, up.ext)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	if err := mount.WriteFile(root, dstRel, up.data, 0o644); err != nil {
		_ = mount.Remove(root, dstRel)
		apiWriteError(w, err, "")
		return
	}
	u := s.mediaURL(filepath.Join(base, filepath.FromSlash(dstRel)))
	writeJSON(w, 200, imageEntry{Path: dstRel, URL: u, Thumb: u + "?w=240", W: up.cfg.Width, H: up.cfg.Height, Size: int64(len(up.data))})
}

// handleMarkdown : POST /api/markdown {text} — aperçu de l'introduction. Même
// analyseur et même politique de liens que le site (site.MarkdownTree) ; la
// réponse est un arbre JSON de types fermés, jamais du HTML (voir site.MDNode).
func (s *Server) handleMarkdown(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, model.MaxIntroBytes+(64<<10))
	var req struct {
		Text string `json:"text"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	if len(req.Text) > model.MaxIntroBytes {
		apiError(w, 413, "texte trop long")
		return
	}
	nodes := site.MarkdownTree(req.Text)
	if nodes == nil {
		nodes = []site.MDNode{}
	}
	writeJSON(w, 200, map[string]any{"blocks": nodes})
}

// Introduction du topo traitée comme une page (onglet Pages du topo) :
//
//	GET  …/topo/intro              -> {text, file, mtime}
//	POST …/topo/intro {text,mtime} -> {mtime, topo_mtime}  (409 : modifiée ailleurs)
//
// Un premier texte crée le fichier (intro.md…) et le déclare dans topo.yaml.
func (s *scope) handleIntroGet(w http.ResponseWriter, r *http.Request) {
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"text": t.Intro, "file": t.IntroFile, "mtime": strconv.FormatInt(t.IntroMTime, 10),
		"limit": model.MaxIntroBytes})
}

func (s *scope) handleIntroSave(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, model.MaxIntroBytes+(64<<10))
	var req struct {
		Text  string `json:"text"`
		MTime int64  `json:"mtime,string"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	if s.provisional(w) {
		return
	}
	unlock := s.topoLock()
	topoMT, introMT, err := model.SaveIntro(s.dir, model.IntroEdit{Text: req.Text, ModTime: req.MTime})
	unlock()
	s.invalidateLoad()
	if err != nil {
		apiWriteError(w, err, "l'introduction a été modifiée ailleurs")
		return
	}
	writeJSON(w, 200, map[string]any{"mtime": strconv.FormatInt(introMT, 10), "topo_mtime": strconv.FormatInt(topoMT, 10)})
}
