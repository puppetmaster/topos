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
	"github.com/puppetmaster/topos/internal/safefs"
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

type panoJSON struct {
	Image   string `json:"image"`
	Caption string `json:"caption"`
	URL     string `json:"url,omitempty"`
}

type pdfJSON struct {
	Paper       string `json:"paper"`
	Orientation string `json:"orientation"`
}

type introJSON struct {
	Text  string `json:"text"`
	MTime int64  `json:"mtime,string"`
}

// topoSaveRequest : état complet de la page (voir model.TopoEdit).
type topoSaveRequest struct {
	TopoMTime  int64        `json:"topo_mtime,string"`
	Title      string       `json:"title"`
	Subtitle   string       `json:"subtitle"`
	Date       string       `json:"date"`
	Lang       string       `json:"lang"`
	Grading    string       `json:"grading"`
	License    string       `json:"license"`
	Cover      string       `json:"cover"`
	CoverTitle *bool        `json:"cover_title"` // absent = oui
	Panorama   *panoJSON    `json:"panorama"`
	Location   *locJSON     `json:"location"`
	Authors    []creditJSON `json:"authors"`
	PDF        pdfJSON      `json:"pdf"`
	Intro      *introJSON   `json:"intro"` // absent = introduction inchangée
}

// topoMeta lit l'état de la page Topo depuis le disque.
func (s *Server) topoMeta() (map[string]any, error) {
	t, _, err := s.loadTopo()
	if err != nil {
		return nil, err
	}
	m := map[string]any{
		"topo_mtime": strconv.FormatInt(s.topoMTime(), 10),
		"title":      t.Title, "subtitle": t.Subtitle, "date": t.Date, "lang": t.Lang,
		"grading": t.System.Name(), "theme": t.Theme,
		"license": t.License, "license_url": model.LicenseURL(t.License),
		"cover": t.Cover, "cover_url": "", "cover_title": t.ShowCoverTitle(),
		"pdf":      pdfJSON{Paper: t.PDF.Paper, Orientation: t.PDF.Orientation},
		"gradings": grade.Names(), "licenses": model.CommonLicenses,
		"langs": model.Langs, "papers": model.Papers, "orientations": model.Orientations,
		"limits": map[string]int{"title": model.MaxTitle, "subtitle": model.MaxSubtitle, "license": model.MaxLicense,
			"caption": model.MaxCaptionLen, "credits": model.MaxCredits, "names": model.MaxCreditNames, "credit_text": model.MaxCreditText, "intro": model.MaxIntroBytes},
	}
	if t.Cover != "" {
		m["cover_url"] = s.mediaURL(t.CoverAbs)
	}
	m["panorama"] = nil
	if p := t.Panorama; p != nil && p.Image != "" {
		m["panorama"] = panoJSON{Image: p.Image, Caption: p.Caption, URL: s.mediaURL(p.Abs)}
	}
	m["location"] = nil
	if l := t.Location; l != nil {
		m["location"] = locJSON{Lat: l.Lat, Lon: l.Lon}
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
	intro := map[string]any{"text": t.Intro, "file": t.IntroFile, "mtime": "0"}
	if t.IntroFile != "" {
		if abs, err := safefs.Resolve(s.dir, s.dir, t.IntroFile); err == nil {
			if st, err := os.Stat(abs); err == nil {
				intro["mtime"] = strconv.FormatInt(st.ModTime().UnixNano(), 10)
			}
		}
	}
	m["intro"] = intro
	m["sectors"] = s.sectorList(t)
	return m, nil
}

type sectorRef struct {
	Slug string `json:"slug"`
	Name string `json:"name"`
}

func (s *Server) sectorList(t *model.Topo) []sectorRef {
	out := []sectorRef{}
	for _, x := range t.Sectors {
		out = append(out, sectorRef{x.Slug, x.Name})
	}
	return out
}

// handleTopoMeta : GET /api/topo/meta.
func (s *Server) handleTopoMeta(w http.ResponseWriter, r *http.Request) {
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
		Title: req.Title, Subtitle: req.Subtitle, Date: req.Date, Lang: req.Lang, Grading: req.Grading,
		Cover: req.Cover, CoverTitle: req.CoverTitle == nil || *req.CoverTitle,
		License: req.License, PDFPaper: req.PDF.Paper, PDFOrientation: req.PDF.Orientation,
	}
	if p := req.Panorama; p != nil {
		e.Panorama = &model.Panorama{Image: p.Image, Caption: p.Caption}
	}
	if l := req.Location; l != nil {
		e.Location = &model.Location{Lat: l.Lat, Lon: l.Lon}
	}
	for _, c := range req.Authors {
		e.Authors = append(e.Authors, model.CreditEdit{Orig: c.Orig, Role: c.Role, Names: c.Names})
	}
	if req.Intro != nil {
		e.Intro = &model.IntroEdit{Text: req.Intro.Text, ModTime: req.Intro.MTime}
	}
	return e
}

// handleTopoSave : POST /api/topo — voir model.SaveTopo.
func (s *Server) handleTopoSave(w http.ResponseWriter, r *http.Request) {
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
	e := topoEditFrom(&req)
	unlock := s.topoLock()
	_, err := model.SaveTopo(s.dir, e, req.TopoMTime)
	unlock()
	s.invalidateLoad()
	if err != nil {
		apiWriteError(w, err, "rechargez la page pour récupérer les modifications (vos changements non enregistrés seraient perdus)")
		return
	}
	m, err := s.topoMeta()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	writeJSON(w, 200, m)
}

// handleGradingImpact : GET /api/topo/grading-impact?grading=… — essai à blanc :
// combien de cotations le système demandé ne saurait pas lire. Ne modifie rien.
func (s *Server) handleGradingImpact(w http.ResponseWriter, r *http.Request) {
	sys, err := grade.Get(r.URL.Query().Get("grading"))
	if err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	t, _, err := s.loadTopo()
	if err != nil {
		apiError(w, 500, "%v", err)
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

// handleImages : GET /api/images — images du dossier images/ (niveau supérieur,
// fichiers ordinaires seulement : ni lien symbolique, ni sous-dossier, ni rien
// hors de images/), avec leurs dimensions. Lecture par os.Root.
func (s *Server) handleImages(w http.ResponseWriter, r *http.Request) {
	out := []imageEntry{}
	if _, err := SafeJoin(s.dir, "images"); err != nil {
		writeJSON(w, 200, map[string]any{"images": out})
		return
	}
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	defer func() { _ = root.Close() }() // lecture seule
	d, err := root.Open("images")
	if err != nil {
		writeJSON(w, 200, map[string]any{"images": out}) // pas de dossier, ou lien refusé
		return
	}
	defer func() { _ = d.Close() }()
	entries, err := d.ReadDir(-1)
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
		rel := path.Join("images", name)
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
		u := s.mediaURL(filepath.Join(s.dir, filepath.FromSlash(rel)))
		out = append(out, imageEntry{Path: rel, URL: u, Thumb: u + "?w=240", W: cfg.Width, H: cfg.Height, Size: size})
	}
	writeJSON(w, 200, map[string]any{"images": out})
}

// handleTopoUpload : POST /api/topo/upload (multipart : file, kind=cover|panorama)
// — même chemin de réception que les photos de secteur (mêmes plafonds, nom
// réservé par création exclusive, écriture par safefs) ; l'image est copiée dans
// images/ et le YAML n'est pas touché : la page l'écrit avec « Enregistrer ».
func (s *Server) handleTopoUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+(1<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		apiError(w, 400, "envoi invalide : %v", err)
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }()
	kind := r.FormValue("kind")
	if kind != "cover" && kind != "panorama" {
		apiError(w, 400, "type d'envoi inconnu")
		return
	}
	up, ok := readImageUpload(w, r)
	if !ok {
		return
	}
	stem := up.stem
	if stem == "" {
		stem = kind
	}
	if _, err := SafeJoin(s.dir, "images"); err != nil {
		apiError(w, 403, "dossier images refusé")
		return
	}
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	defer func() { _ = root.Close() }()
	dstRel, err := safefs.Reserve(root, "images", stem, up.ext)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	if err := safefs.WriteFile(root, dstRel, up.data, 0o644); err != nil {
		_ = root.Remove(dstRel)
		apiError(w, 500, "%v", err)
		return
	}
	u := s.mediaURL(filepath.Join(s.dir, filepath.FromSlash(dstRel)))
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
