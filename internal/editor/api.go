package editor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // décodeurs pour la validation des envois
	_ "image/png"
	"io"
	"math"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/puppetmaster/topos/internal/belay"
	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/store"
	"github.com/puppetmaster/topos/internal/store/mount"
	"github.com/puppetmaster/topos/internal/theme"
)

// ---- JSON ----

type lineJSON struct {
	Photo string `json:"photo"`
	// From : départ commun (voir model.From) ; les Points sont alors le tracé propre,
	// dont le premier point est recollé sur le relais de la référence à l'enregistrement.
	From   *model.From  `json:"from"`
	Points [][2]float64 `json:"points"`
	// Belays : relais intermédiaires ; type vide = défaut du thème. Top : type du
	// relais final (vide = défaut du thème).
	Belays []model.Belay `json:"belays"`
	// Nodes : nœuds à poignées (voir model.Node) ; les points sans entrée sont
	// auto. Absent ou null à l'enregistrement : nœuds existants conservés tels
	// quels (voir model.SectorEdit) ; [] : tous retirés. La lecture renvoie toujours une liste.
	Nodes []model.Node `json:"nodes"`
	Top   string       `json:"top"`
	Label *[2]float64  `json:"label"`
	// GradePos : position imposée de la cotation (nil : placement automatique).
	GradePos *[2]float64 `json:"grade_pos"`
	// Nom de la voie écrit le long du tracé (voir model.Line).
	Name     bool     `json:"name"`
	NameAt   *float64 `json:"name_at"`
	NameSide string   `json:"name_side"`
	// NameSize : facteur de taille du nom (nil = 1), voir model.Line.
	NameSize *float64 `json:"name_size"`
}

type routeJSON struct {
	Orig        int      `json:"orig"`
	Num         string   `json:"num"`
	Name        string   `json:"name"`
	Grade       string   `json:"grade"`
	Description string   `json:"description"`
	Openers     []string `json:"openers"`
	Status      string   `json:"status"`
	Length      int      `json:"length"`
	// Warning : interdiction ou avertissement propre à la voie. À l'enregistrement,
	// absent (ou null) = inchangé, "" = retiré ; la lecture le renvoie toujours.
	// Warned (lecture seule) : la voie est concernée par un avertissement, le sien
	// ou celui de son secteur ou de son site.
	Warning *string `json:"warning"`
	Warned  bool    `json:"warned"`
	// Pitches : longueurs (grandes voies). À l'enregistrement, absent = inchangé,
	// liste vide = longueurs retirées.
	Pitches []pitchJSON `json:"pitches"`
	Band    string      `json:"band"`
	Color   string      `json:"color"`
	Text    string      `json:"text"`
	Line    *lineJSON   `json:"line"`
	// Lines : tracés sur les autres photos (voir model.Route.Lines). La lecture renvoie
	// toujours une liste ; à l'enregistrement, absent (ou null) = inchangés, [] = retirés.
	Lines *[]lineJSON `json:"lines"`
}

// pitchJSON est une longueur d'une grande voie ; Band, Color et Text (lecture
// seule) donnent la couleur de sa cotation.
type pitchJSON struct {
	Orig   int    `json:"orig"`
	Grade  string `json:"grade"`
	Length int    `json:"length"`
	Bolts  int    `json:"bolts"`
	Name   string `json:"name"`
	// Description : Markdown en ligne, court.
	Description string `json:"description"`
	Band        string `json:"band,omitempty"`
	Color       string `json:"color,omitempty"`
	Text        string `json:"text,omitempty"`
	// Rank (lecture seule) : rang de la cotation (-1 si inconnue), pour calculer le maximum.
	Rank int `json:"rank"`
}

// illJSON est une illustration du secteur.
type illJSON struct {
	File    string `json:"file"`
	Caption string `json:"caption"`
	Credit  string `json:"credit"`
	// Place : auto | page | none (effectif, anciennes valeurs converties) ; Width : largeur
	// voulue en % de la largeur utile (effective, toujours présente).
	Place string  `json:"place"`
	Route string  `json:"route"`
	Width float64 `json:"width"`
	// Side : left | right (effectif).
	Side string `json:"side"`
	URL  string `json:"url"`
	W    int    `json:"w"`
	H    int    `json:"h"`
}

// refJSON est une image de référence (calque d'édition) d'une photo.
type refJSON struct {
	File      string     `json:"file"`
	Label     string     `json:"label"`
	URL       string     `json:"url"`
	W         int        `json:"w"`
	H         int        `json:"h"`
	Opacity   float64    `json:"opacity"`
	Transform [4]float64 `json:"transform"`
}

type photoJSON struct {
	ID      string `json:"id"`
	File    string `json:"file"`
	Caption string `json:"caption"`
	Credit  string `json:"credit"`
	NoTitle bool   `json:"no_title"`
	URL     string `json:"url"`
	W       int    `json:"w"`
	H       int    `json:"h"`
	Overlay string `json:"overlay"` // full | badges | none
	// PDFSide : côté de la photo à côté de sa liste dans le PDF (left | right ; vide = au choix).
	PDFSide string `json:"pdf_side"`
	// TextScale : facteurs de taille du texte de la photo (1 par défaut), à
	// multiplier par ceux du thème (/api/topo : text).
	TextScale  model.TextScale `json:"text_scale"`
	References []refJSON       `json:"references"`
	// Annotations : tracés libres, textes, pictogrammes et zones de la photo.
	Annotations []model.Annotation `json:"annotations"`
}

type sectorJSON struct {
	Site string `json:"site"` // slug du site (un topo hérité a un site implicite)
	Slug string `json:"slug"`
	File string `json:"file"` // nom du fichier YAML (non renommé avec le secteur)
	// Path : fichier du secteur relatif à l'espace de travail (historique : /api/history/…?path=).
	Path        string `json:"path"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Approach    string `json:"approach"`
	Orientation string `json:"orientation"`
	PDFLayout   string `json:"pdf_layout"`
	// PDFPhotos : mise en page des photos (model.SectorPhotoLayouts ; vide = auto).
	PDFPhotos string `json:"pdf_photos"`
	// PageBreaks : voies avant lesquelles la liste change de page (toujours présent).
	PageBreaks []string `json:"page_breaks"`
	// Warning : avertissement du secteur ; SiteWarning (lecture seule) : celui de
	// son site, pour que l'éditeur marque les voies concernées.
	Warning       string      `json:"warning"`
	SiteWarning   string      `json:"site_warning"`
	MTime         int64       `json:"mtime,string"`
	Photos        []photoJSON `json:"photos"`
	Illustrations []illJSON   `json:"illustrations"`
	Routes        []routeJSON `json:"routes"`
	Issues        []string    `json:"issues"`
	// BelayDefault : type des relais sans type propre (belay.default du thème).
	BelayDefault string `json:"belay_default"`
	// PitchPieces : une grande voie se dessine en morceaux colorés par cotation
	// (faux si le thème masque les étiquettes de longueurs : voie simple).
	PitchPieces bool `json:"pitch_pieces"`
	// PitchHalo : halo des grandes voies du thème (absent : aucun).
	PitchHalo *theme.Halo `json:"pitch_halo,omitempty"`
	// BelayTypes : types de relais proposés (ordre canonique, libellés français).
	BelayTypes []belayChoice `json:"belay_types"`
	// PDFPage : format du PDF (papier, orientation) ; l'éditeur dessine les tracés
	// aux tailles du gabarit pour ce format (même rendu que le PDF).
	PDFPage pdfPageJSON `json:"pdf_page"`
	// TitleFont : police des titres du thème (cotations, noms, numéros sur la photo).
	TitleFont *fontFamilyJSON `json:"title_font,omitempty"`
}

type pdfPageJSON struct {
	Paper       string `json:"paper"`       // a4 (défaut) | a5
	Orientation string `json:"orientation"` // portrait (défaut) | landscape
}

type gradeJSON struct {
	Band  string `json:"band"`
	Color string `json:"color"`
	Text  string `json:"text"`
	Valid bool   `json:"valid"` // cotation lisible dans le système du topo
	// Rank : rang comparable (-1 si inconnue), pour comparer des cotations.
	Rank int `json:"rank"`
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func apiError(w http.ResponseWriter, code int, format string, a ...any) {
	writeJSON(w, code, map[string]string{"error": scrubPaths(fmt.Sprintf(format, a...))})
}

// apiWriteError traduit l'erreur d'une écriture du modèle : conflit 409,
// donnée refusée par la validation 400, le reste 500.
func apiWriteError(w http.ResponseWriter, err error, conflictMsg string) {
	var invalid *model.InvalidError
	switch {
	case errors.Is(err, model.ErrConflict):
		apiError(w, 409, "%v : %s", err, conflictMsg)
	case errors.Is(err, store.ErrQuota):
		apiError(w, http.StatusInsufficientStorage, "%v", store.ErrQuota)
	case errors.As(err, &invalid):
		apiError(w, 400, "%v", err)
	default:
		apiError(w, 500, "%v", err)
	}
}

func gradeInfo(t *model.Topo, th *theme.Theme, g string) gradeJSON {
	parsed, ok := t.System.Parse(g)
	return gradeJSON{Band: parsed.Band, Color: th.BandColor(parsed.Band), Text: th.BandText(parsed.Band), Valid: ok, Rank: parsed.Rank}
}

// ---- handlers ----

func (s *scope) handleTopo(w http.ResponseWriter, r *http.Request) {
	t, th, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	type bandJSON struct {
		Key   string `json:"key"`
		Color string `json:"color"`
		Text  string `json:"text"`
	}
	var bands []bandJSON
	for _, b := range append(t.System.Bands(), "?") {
		bands = append(bands, bandJSON{b, th.BandColor(b), th.BandText(b)})
	}
	type sec struct {
		Site   string `json:"site"`
		Slug   string `json:"slug"`
		File   string `json:"file"`
		Name   string `json:"name"`
		Routes int    `json:"routes"`
		Drawn  int    `json:"drawn"`
		Photos int    `json:"photos"`
		Cover  string `json:"cover"`
		// FirstUntraced : numéro de la première voie sans tracé complet ("" si tout est tracé) ; sert au bouton « Tracer ».
		FirstUntraced string `json:"first_untraced,omitempty"`
		// Warn : un avertissement touche le secteur (site, secteur ou voie).
		Warn bool `json:"warn"`
	}
	type siteEntry struct {
		Slug     string `json:"slug"`
		Name     string `json:"name"`
		Implicit bool   `json:"implicit"`
		MTime    string `json:"mtime"` // date de site.yaml (ns) ; "0" pour un site implicite
		Routes   int    `json:"routes"`
		Drawn    int    `json:"drawn"`
		Photos   int    `json:"photos"`
		Sectors  []sec  `json:"sectors"`
		Warn     bool   `json:"warn"`   // un avertissement touche le site
		Draft    bool   `json:"draft"`  // site en construction (publié seulement nommé, grisé)
		Access   bool   `json:"access"` // position, parking ou pied de la falaise renseignés
	}
	secs := []sec{}
	sites := []siteEntry{}
	for _, st := range t.Sites {
		se := siteEntry{Slug: st.Slug, Name: st.Name, Implicit: st.Implicit, MTime: siteMTime(st), Sectors: []sec{}, Warn: render.SiteHasWarning(st), Draft: st.Draft,
			Access: st.Location != nil || st.Parking != nil || st.Foot != nil}
		for _, x := range st.Sectors {
			e := sec{Site: st.Slug, Slug: x.Slug, File: filepath.Base(x.Path), Name: x.Name, Routes: len(x.Routes), Warn: render.SectorHasWarning(st, x)}
			for _, ph := range x.Photos {
				if ph.Width > 0 { // fichier présent et lisible (une photo d'exemple absente ne compte pas)
					e.Photos++
				}
			}
			for _, rt := range x.Routes {
				if rt.Drawn() {
					e.Drawn++
				} else if e.FirstUntraced == "" {
					e.FirstUntraced = rt.Num
				}
			}
			if len(x.Photos) > 0 {
				e.Cover = s.mediaURL(x.Photos[0].Abs)
			}
			secs = append(secs, e)
			se.Sectors = append(se.Sectors, e)
			se.Routes += e.Routes
			se.Drawn += e.Drawn
			se.Photos += e.Photos
		}
		sites = append(sites, se)
	}
	s.v.mu.RLock()
	berr := s.v.buildErr
	hasPDF := s.v.pdfPath != ""
	s.v.mu.RUnlock()
	topoMTime := t.MTime // date du contenu chargé (jamais relevée après coup)
	writeJSON(w, 200, map[string]any{
		"key": s.v.key, "slug": t.Slug, "standalone": s.standalone, "inLibrary": s.lib, "provisional": s.v.provisional != "",
		"legacy":    len(t.Sites) == 1 && t.Sites[0].Implicit,
		"topoMTime": strconv.FormatInt(topoMTime, 10), "manualOrder": manualOrder(t), "trashDir": model.TrashDir,
		"title": t.Title, "subtitle": t.Subtitle, "grading": t.System.Name(),
		// premiers pas : auteurs encore ceux du squelette, publication réglée
		"authorsDefault": authorsDefault(t), "publishSet": t.Publish != nil && t.Publish.Git != "",
		"fonts": th.Fonts, "text": th.Text, "bands": bands, "sectors": secs, "sites": sites, "multi": t.MultiSite(), "buildError": scrubPaths(berr),
		"pdf": s.opts.PDF, "pdfReady": hasPDF, "typst": typstAvailable(), "gs": ghostscriptAvailable(), "previewPort": s.previewPort, "previewOrigin": s.previewOrigin(),
	})
}

// errAmbiguous : plusieurs sites ont un secteur de ce slug.
type errAmbiguous struct{ slug string }

func (e *errAmbiguous) Error() string {
	return fmt.Sprintf("plusieurs sites ont un secteur « %s » : utilisez /api/site/<site>/sector/%s", e.slug, e.slug)
}

// sectorPath retrouve le site et le fichier du secteur ; il doit rester dans le
// topo. site vide : le secteur de ce slug, s'il est unique dans le topo
// (errAmbiguous sinon).
func (s *scope) sectorPath(t *model.Topo, site, slug string) (*model.Site, *model.Sector, error) {
	var st *model.Site
	var sec *model.Sector
	if site != "" {
		if st = t.Site(site); st == nil {
			return nil, nil, errNotFound
		}
		sec = st.Sector(slug)
	} else {
		switch refs := t.FindSectors(slug); len(refs) {
		case 0:
		case 1:
			st, sec = refs[0].Site, refs[0].Sector
		default:
			return nil, nil, &errAmbiguous{slug}
		}
	}
	if sec == nil {
		return nil, nil, errNotFound
	}
	base := s.siteBase(st)
	rel, err := filepath.Rel(base, sec.Path)
	if err != nil {
		return nil, nil, ErrEscape
	}
	if _, err := SafeJoin(base, filepath.ToSlash(rel)); err != nil {
		return nil, nil, err
	}
	if ext := strings.ToLower(filepath.Ext(sec.Path)); ext != ".yaml" && ext != ".yml" {
		return nil, nil, fmt.Errorf("%s n'est pas un fichier YAML", sec.Path)
	}
	return st, sec, nil
}

// sectorFail écrit la réponse d'un secteur introuvable (404) ou ambigu (409).
func sectorFail(w http.ResponseWriter, err error) {
	var amb *errAmbiguous
	if errors.As(err, &amb) {
		apiError(w, 409, "%v", err)
		return
	}
	apiError(w, 404, "secteur introuvable")
}

// manualOrder indique que l'ordre des secteurs est écrit dans le fichier du site
// (un seul site : `sectors:` ; plusieurs sites : l'un d'eux au moins ou `sites:`).
func manualOrder(t *model.Topo) bool {
	if len(t.SiteOrder) > 0 {
		return true
	}
	for _, st := range t.Sites {
		if len(st.Order) > 0 {
			return true
		}
	}
	return false
}

func urlEscape(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_', c == '.', c == '~':
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func (s *scope) sectorView(t *model.Topo, th *theme.Theme, site *model.Site, sec *model.Sector) sectorJSON {
	v := sectorJSON{Site: site.Slug, Slug: sec.Slug, File: filepath.Base(sec.Path), Path: s.mustRelRoot(sec.Path), Name: sec.Name, Description: sec.Description,
		Approach: sec.Approach, Orientation: sec.Orientation, PDFLayout: sec.PDFLayout, PDFPhotos: sec.PDFPhotos, PageBreaks: append([]string{}, sec.PageBreaks...), Warning: sec.Warning, SiteWarning: site.Warning,
		Photos: []photoJSON{}, Illustrations: []illJSON{}, Routes: []routeJSON{}, Issues: []string{}, BelayDefault: th.BelayDefault(), BelayTypes: belayChoices()}
	v.PitchPieces = th.PitchLabels()
	v.PDFPage = pdfPageJSON{Paper: t.PDF.Paper, Orientation: t.PDF.Orientation}
	for _, f := range fontFamilies(th, s.v.key) {
		if f.Family == th.Fonts.Title {
			v.TitleFont = &f
		}
	}
	if v.PitchPieces && th.Pitches.Halo.Visible() {
		h := th.Pitches.Halo
		v.PitchHalo = &h
	}
	// date du contenu chargé (relevée avant sa lecture, cache compris), jamais un os.Stat
	// fait maintenant : une écriture entre-temps associerait l'ancien contenu à une date neuve.
	v.MTime = sec.MTime
	for _, p := range sec.Photos {
		pj := photoJSON{ID: p.ID, File: p.File, Caption: p.Caption, Credit: p.Credit, NoTitle: p.NoTitle, URL: s.mediaURL(p.Abs), W: p.Width, H: p.Height, Overlay: p.EffOverlay(), PDFSide: p.PDFSide, TextScale: p.TextScale.Eff(), References: []refJSON{}, Annotations: p.Annotations}
		if pj.Annotations == nil {
			pj.Annotations = []model.Annotation{}
		}
		for _, ref := range p.References {
			pj.References = append(pj.References, refJSON{
				File: ref.File, Label: ref.Label, URL: s.mediaURL(ref.Abs), W: ref.Width, H: ref.Height,
				Opacity: ref.EffOpacity(), Transform: ref.EffTransform(),
			})
		}
		v.Photos = append(v.Photos, pj)
	}
	for _, il := range sec.Illustrations {
		v.Illustrations = append(v.Illustrations, illJSON{File: il.File, Caption: il.Caption, Credit: il.Credit, Place: il.EffPlace(), Route: il.Route, Width: il.EffWidth(), Side: il.EffSide(), URL: s.mediaURL(il.Abs), W: il.Width, H: il.Height})
	}
	for i, r := range sec.Routes {
		g := gradeInfo(t, th, r.EffGrade()) // grande voie sans cotation : celle de ses longueurs (couleur, liste)
		warning := r.Warning
		rj := routeJSON{
			Warning: &warning, Warned: render.RouteWarned(site, sec, r),
			Orig: i, Num: r.Num, Name: r.Name, Grade: r.Grade, Description: r.Description,
			Openers: append([]string{}, r.Openers...), Status: r.Status, Length: r.Length, Pitches: []pitchJSON{},
			Band: g.Band, Color: g.Color, Text: g.Text,
		}
		for j, p := range r.Pitches {
			pg := gradeInfo(t, th, p.Grade)
			rj.Pitches = append(rj.Pitches, pitchJSON{Orig: j, Grade: p.Grade, Length: p.Length, Bolts: p.Bolts, Name: p.Name, Description: p.Description,
				Band: pg.Band, Color: pg.Color, Text: pg.Text, Rank: pg.Rank})
		}
		if l := r.Line; l != nil {
			rj.Line = lineToJSON(l)
		}
		lines := []lineJSON{}
		for _, l := range r.Lines {
			if l != nil {
				lines = append(lines, *lineToJSON(l))
			}
		}
		rj.Lines = &lines
		v.Routes = append(v.Routes, rj)
	}
	base := t.SiteWhere(site, filepath.Base(sec.Path))
	for _, is := range s.v.check(t) {
		if !is.Warning && strings.HasPrefix(is.Where, base) {
			v.Issues = append(v.Issues, is.Where+" : "+is.Msg)
		}
	}
	return v
}

func (s *scope) handleSectorGet(w http.ResponseWriter, r *http.Request) {
	t, th, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	st, sec, err := s.sectorPath(t, r.PathValue("site"), r.PathValue("slug"))
	if err != nil {
		sectorFail(w, err)
		return
	}
	// ?since=<mtime> : la page vérifie seulement que le secteur n'a pas changé (sondage toutes les 4 s) ;
	// inchangé, rien à construire ni à envoyer (204)
	if since := r.URL.Query().Get("since"); since != "" && since == strconv.FormatInt(sec.MTime, 10) {
		w.Header().Set("Cache-Control", "no-store")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSON(w, 200, s.sectorView(t, th, st, sec))
}

type refSaveJSON struct {
	Orig      int       `json:"orig"`
	File      string    `json:"file"`
	Label     string    `json:"label"`
	Opacity   float64   `json:"opacity"`
	Transform []float64 `json:"transform"`
}

type illSaveJSON struct {
	Orig    int    `json:"orig"`
	File    string `json:"file"`
	Caption string `json:"caption"`
	Credit  string `json:"credit"`
	Place   string `json:"place"`
	Route   string `json:"route"`
	// Width : largeur en % ; 0 = par défaut.
	Width float64 `json:"width"`
	// Side : left | right ; vide = right.
	Side string `json:"side"`
}

type photoSaveJSON struct {
	ID string `json:"id"`
	// Caption, Credit, NoTitle : absent = inchangé.
	Caption *string `json:"caption"`
	Credit  *string `json:"credit"`
	NoTitle *bool   `json:"no_title"`
	// Overlay : full | badges | none ; absent = inchangé.
	Overlay *string `json:"overlay"`
	// PDFSide : left | right | "" (au choix) ; absent = inchangé.
	PDFSide *string `json:"pdf_side"`
	// TextScale : facteurs de taille du texte de la photo ; absent = inchangé.
	TextScale  *model.TextScale `json:"text_scale"`
	References []refSaveJSON    `json:"references"`
	// Annotations : liste complète ; absent = inchangé.
	Annotations *[]model.Annotation `json:"annotations"`
}

type saveRequest struct {
	MTime       int64           `json:"mtime,string"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Approach    *string         `json:"approach"`    // absent = inchangé
	Orientation *string         `json:"orientation"` // absent = inchangé
	PDFLayout   *string         `json:"pdf_layout"`  // absent = inchangé
	PDFPhotos   *string         `json:"pdf_photos"`  // absent = inchangé
	PageBreaks  *[]string       `json:"page_breaks"` // absent = inchangé, [] = retirés
	Warning     *string         `json:"warning"`     // absent = inchangé, "" = retiré
	Routes      []routeJSON     `json:"routes"`
	Photos      []photoSaveJSON `json:"photos"`
	// PhotoOrder : photos à garder, dans l'ordre ; une photo absente est retirée
	// du YAML (son fichier image reste). Absent = inchangé.
	PhotoOrder []string `json:"photo_order"`
	// Illustrations : liste complète ; absent = inchangé, [] = toutes retirées.
	Illustrations *[]illSaveJSON `json:"illustrations"`
}

// Plafonds des champs texte d'un secteur.
const (
	maxCaption     = 500
	maxCredit      = 200
	maxApproach    = 300
	maxOrientation = 40
)

// oneLine vérifie un champ texte sur une ligne, de longueur bornée.
func oneLine(what, v string, max int) error {
	if len([]rune(v)) > max {
		return fmt.Errorf("%s : %d caractères au plus", what, max)
	}
	if strings.ContainsAny(v, "\r\n") {
		return fmt.Errorf("%s : une seule ligne", what)
	}
	return nil
}

// checkWarning valide le texte d'un avertissement (une seule ligne, MaxWarningLen
// caractères, sans caractère de contrôle) et le renvoie nettoyé ; erreur *badRequest.
func checkWarning(what, v string) (string, error) {
	v = strings.TrimSpace(v)
	if err := model.ValidWarning(v); err != nil {
		return "", badReqf("%s : %v", what, err)
	}
	return v, nil
}

// referenceEdits valide les références envoyées par l'éditeur : photo connue,
// fichier image dans le dossier du topo, opacité dans [0,1], calage fini avec
// une échelle > 0.
func (s *scope) referenceEdits(sec *model.Sector, photos []photoSaveJSON) ([]model.PhotoEdit, error) {
	known := map[string]bool{}
	for _, p := range sec.Photos {
		known[p.ID] = true
	}
	var out []model.PhotoEdit
	for _, pj := range photos {
		if !known[pj.ID] {
			return nil, fmt.Errorf("photo %q inconnue", pj.ID)
		}
		pe := model.PhotoEdit{ID: pj.ID, NoTitle: pj.NoTitle}
		if pj.Caption != nil {
			if err := oneLine("légende de la photo "+pj.ID, *pj.Caption, maxCaption); err != nil {
				return nil, err
			}
			c := strings.TrimSpace(*pj.Caption)
			pe.Caption = &c
		}
		if pj.Credit != nil {
			if err := oneLine("crédit de la photo "+pj.ID, *pj.Credit, maxCredit); err != nil {
				return nil, err
			}
			c := strings.TrimSpace(*pj.Credit)
			pe.Credit = &c
		}
		if pj.Overlay != nil {
			if !model.ValidOverlay(*pj.Overlay) {
				return nil, fmt.Errorf("photo %q : overlay %q inconnu (full|badges|none)", pj.ID, *pj.Overlay)
			}
			o := *pj.Overlay
			pe.Overlay = &o
		}
		if pj.PDFSide != nil {
			if *pj.PDFSide != "" && !slices.Contains(model.PhotoSides, *pj.PDFSide) {
				return nil, fmt.Errorf("photo %q : pdf_side %q inconnu (left|right)", pj.ID, *pj.PDFSide)
			}
			v := *pj.PDFSide
			pe.PDFSide = &v
		}
		if pj.TextScale != nil {
			if !pj.TextScale.Valid() {
				return nil, fmt.Errorf("photo %q : text_scale hors de [%v, %v]", pj.ID, model.MinTextScale, model.MaxTextScale)
			}
			ts := *pj.TextScale
			pe.TextScale = &ts
		}
		if pj.Annotations != nil {
			if err := model.ValidateAnnotations(*pj.Annotations); err != nil {
				return nil, fmt.Errorf("photo %q : %w", pj.ID, err)
			}
			pe.Annotations = pj.Annotations
		}
		for i, rj := range pj.References {
			where := fmt.Sprintf("photo %q, référence %d", pj.ID, i+1)
			if err := s.checkImageRef(sec, rj.File, false); err != nil {
				return nil, fmt.Errorf("%s : %w", where, err)
			}
			if !(rj.Opacity >= 0 && rj.Opacity <= 1) {
				return nil, fmt.Errorf("%s : opacité hors [0,1]", where)
			}
			t := model.IdentityTransform
			if len(rj.Transform) != 0 {
				if len(rj.Transform) != 4 {
					return nil, fmt.Errorf("%s : le calage doit avoir 4 valeurs", where)
				}
				copy(t[:], rj.Transform)
			}
			for _, v := range t {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					return nil, fmt.Errorf("%s : calage invalide", where)
				}
			}
			if !(t[2] > 0) {
				return nil, fmt.Errorf("%s : l'échelle doit être > 0", where)
			}
			op := rj.Opacity
			pe.References = append(pe.References, model.RefEdit{Orig: rj.Orig, Reference: model.Reference{
				File: rj.File, Label: strings.TrimSpace(rj.Label), Opacity: &op, Transform: t[:],
			}})
		}
		out = append(out, pe)
	}
	return out, nil
}

// checkImageRef valide un fichier image référencé par un secteur (chemin relatif
// à son fichier) : extension d'image, confiné au dossier du topo (liens
// compris) et, avec mustExist, fichier ordinaire existant.
func (s *scope) checkImageRef(sec *model.Sector, file string, mustExist bool) error {
	if file == "" || len(file) > 512 || !model.IsRaster(file) {
		return errors.New("fichier image invalide")
	}
	abs := filepath.Join(filepath.Dir(sec.Path), filepath.FromSlash(file))
	base := s.siteBaseOf(sec.Path)
	rel, err := filepath.Rel(base, abs)
	if err != nil {
		return ErrEscape
	}
	full, err := SafeJoin(base, filepath.ToSlash(rel))
	if err != nil {
		return err
	}
	if mustExist {
		if st, err := os.Stat(full); err != nil || !st.Mode().IsRegular() {
			return errors.New("fichier image introuvable")
		}
	}
	return nil
}

func clamp(x float64) float64 {
	if math.IsNaN(x) {
		return 0
	}
	return geom.Clamp01(x)
}

// badRequest : entrée refusée par la validation (réponse 400).
type badRequest struct{ msg string }

func (e *badRequest) Error() string { return e.msg }

func badReqf(format string, a ...any) error { return &badRequest{msg: fmt.Sprintf(format, a...)} }

// sectorEdit valide une requête d'enregistrement de secteur et la traduit en
// SectorEdit (enregistrement et aperçu PDF partagent cette validation). Les
// erreurs de validation sont des *badRequest.
func (s *scope) sectorEdit(t *model.Topo, sec *model.Sector, req *saveRequest) (edit model.SectorEdit, _ error) {
	// photos du secteur une fois l'enregistrement fait (la liste d'ordre retire les absentes)
	photoIDs := map[string]bool{}
	if req.PhotoOrder != nil {
		for _, id := range req.PhotoOrder {
			photoIDs[id] = true
		}
	} else {
		for _, p := range sec.Photos {
			photoIDs[p.ID] = true
		}
	}
	edit = model.SectorEdit{Name: strings.TrimSpace(req.Name), Description: req.Description, PhotoOrder: req.PhotoOrder}
	if err := oneLine("nom", edit.Name, 200); err != nil {
		return edit, badReqf("%v", err)
	}
	if req.Approach != nil {
		if err := oneLine("approche", *req.Approach, maxApproach); err != nil {
			return edit, badReqf("%v", err)
		}
		a := strings.TrimSpace(*req.Approach)
		edit.Approach = &a
	}
	if req.PDFLayout != nil {
		l := strings.TrimSpace(*req.PDFLayout)
		if l != "" && !slices.Contains(model.SectorLayouts, l) {
			return edit, badReqf("disposition PDF %q inconnue", l)
		}
		edit.PDFLayout = &l
	}
	if req.PDFPhotos != nil {
		l := strings.TrimSpace(*req.PDFPhotos)
		if l != "" && !slices.Contains(model.SectorPhotoLayouts, l) {
			return edit, badReqf("mise en page des photos %q inconnue", l)
		}
		edit.PDFPhotos = &l
	}
	if req.PageBreaks != nil {
		if len(*req.PageBreaks) > 200 {
			return edit, badReqf("trop de sauts de page")
		}
		for _, n := range *req.PageBreaks {
			if len(n) > 20 {
				return edit, badReqf("numéro de voie trop long dans les sauts de page")
			}
		}
		edit.PageBreaks = req.PageBreaks
	}
	if req.Orientation != nil {
		if err := oneLine("orientation", *req.Orientation, maxOrientation); err != nil {
			return edit, badReqf("%v", err)
		}
		o := strings.TrimSpace(*req.Orientation)
		edit.Orientation = &o
	}
	if req.Warning != nil {
		w, err := checkWarning("avertissement du secteur", *req.Warning)
		if err != nil {
			return edit, err
		}
		edit.Warning = &w
	}
	if req.Illustrations != nil {
		list := []model.IllustrationEdit{}
		if len(*req.Illustrations) > 200 {
			return edit, badReqf("trop d'illustrations")
		}
		for i, ij := range *req.Illustrations {
			if err := s.checkImageRef(sec, ij.File, true); err != nil {
				return edit, badReqf("illustration %d : %v", i+1, err)
			}
			if err := oneLine(fmt.Sprintf("légende de l'illustration %d", i+1), ij.Caption, maxCaption); err != nil {
				return edit, badReqf("%v", err)
			}
			if err := oneLine(fmt.Sprintf("crédit de l'illustration %d", i+1), ij.Credit, maxCredit); err != nil {
				return edit, badReqf("%v", err)
			}
			if w := ij.Width; w != 0 && !(w >= model.IllustrationWidthMin && w <= model.IllustrationWidthMax) {
				return edit, badReqf("illustration %d : largeur hors de %v à %v %%", i+1, model.IllustrationWidthMin, model.IllustrationWidthMax)
			}
			if ij.Side != "" && !slices.Contains(model.IllustrationSides, ij.Side) {
				return edit, badReqf("illustration %d : côté %q inconnu", i+1, ij.Side)
			}
			list = append(list, model.IllustrationEdit{Orig: ij.Orig, File: ij.File, Caption: ij.Caption, Credit: ij.Credit, Place: ij.Place, Route: ij.Route, Width: ij.Width, Side: ij.Side})
		}
		edit.Illustrations = &list
	}
	for _, rj := range req.Routes {
		switch rj.Status {
		case "", "project", "closed":
		default:
			return edit, badReqf("voie %q : statut %q inconnu", rj.Num, rj.Status)
		}
		var warnText *string
		if rj.Warning != nil {
			w, err := checkWarning(fmt.Sprintf("voie %q : avertissement", rj.Num), *rj.Warning)
			if err != nil {
				return edit, err
			}
			warnText = &w
		}
		re := model.RouteEdit{WarningText: warnText, Orig: rj.Orig, Route: model.Route{
			Num: strings.TrimSpace(rj.Num), Name: strings.TrimSpace(rj.Name), Grade: strings.TrimSpace(rj.Grade),
			Description: rj.Description, Openers: rj.Openers, Status: rj.Status, Length: rj.Length,
		}}
		if rj.Pitches != nil {
			if len(rj.Pitches) > model.MaxPitches {
				return edit, badReqf("voie %q : trop de longueurs (%d au plus)", rj.Num, model.MaxPitches)
			}
			list := make([]model.PitchEdit, 0, len(rj.Pitches))
			for i, pj := range rj.Pitches {
				g := strings.TrimSpace(pj.Grade)
				if _, ok := t.System.Parse(g); g == "" || !ok {
					return edit, badReqf("voie %q : longueur %d : cotation illisible %q (système %s)", rj.Num, i+1, pj.Grade, t.System.Name())
				}
				if pj.Length < 0 || pj.Length > model.MaxPitchLength {
					return edit, badReqf("voie %q : longueur %d : la longueur doit être dans [0, %d] m", rj.Num, i+1, model.MaxPitchLength)
				}
				if pj.Bolts < 0 || pj.Bolts > model.MaxPitchBolts {
					return edit, badReqf("voie %q : longueur %d : les dégaines doivent être dans [0, %d]", rj.Num, i+1, model.MaxPitchBolts)
				}
				if len(pj.Name) > 200 || len(pj.Description) > 2000 {
					return edit, badReqf("voie %q : longueur %d : nom ou description trop long", rj.Num, i+1)
				}
				list = append(list, model.PitchEdit{Orig: pj.Orig, Grade: g, Length: pj.Length, Bolts: pj.Bolts, Name: pj.Name, Description: pj.Description})
			}
			re.PitchList = &list
		}
		if rj.Line != nil {
			l, err := lineFromJSON(rj.Num, rj.Line, photoIDs)
			if err != nil {
				return edit, err
			}
			re.Line = l
		}
		if rj.Lines != nil {
			if len(*rj.Lines) > maxExtraLines {
				return edit, badReqf("voie %q : trop de tracés", rj.Num)
			}
			seen := map[string]bool{}
			if rj.Line != nil {
				seen[rj.Line.Photo] = true
			}
			for i := range *rj.Lines {
				lj := &(*rj.Lines)[i]
				if lj.Photo == "" {
					return edit, badReqf("voie %q : tracé %d des autres photos sans photo", rj.Num, i+1)
				}
				if seen[lj.Photo] {
					return edit, badReqf("voie %q : deux tracés sur la photo %q", rj.Num, lj.Photo)
				}
				seen[lj.Photo] = true
				l, err := lineFromJSON(rj.Num, lj, photoIDs)
				if err != nil {
					return edit, err
				}
				re.Lines = append(re.Lines, l)
			}
			re.LinesSet = true
		}
		edit.Routes = append(edit.Routes, re)
	}
	var err error
	if edit.Photos, err = s.referenceEdits(sec, req.Photos); err != nil {
		return edit, badReqf("%v", err)
	}
	return edit, nil
}

func (s *scope) handleSectorSave(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	var req saveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	st, sec, err := s.sectorPath(t, r.PathValue("site"), r.PathValue("slug"))
	if err != nil {
		sectorFail(w, err)
		return
	}
	if req.MTime == 0 {
		apiError(w, 400, "mtime manquant")
		return
	}
	edit, err := s.sectorEdit(t, sec, &req)
	if err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	// contrôle de conflit + écriture : un seul enregistrement à la fois par secteur
	unlock := s.lockSector(sec.Path)
	mt, err := model.SaveSector(sec.Path, edit, req.MTime)
	unlock()
	s.invalidateLoad()
	if err != nil {
		apiWriteError(w, err, "rechargez le secteur pour récupérer ses modifications (vos changements non enregistrés seraient perdus)")
		return
	}
	s.respondSector(w, st.Slug, sec.Slug, mt)
}

// respondSector recharge le secteur et le renvoie. mt est la date de l'écriture
// qu'on vient de faire : c'est CELLE-LÀ que le client adopte, jamais celle d'une
// version plus récente (écrite par un autre) qu'il n'a pas vue : son enregistrement
// suivant sera alors un conflit (409) et rien n'est écrasé. Si le chargement
// renvoie un contenu plus ancien que notre écriture (lecture commencée avant
// elle), on recharge une fois.
func (s *scope) respondSector(w http.ResponseWriter, site, slug string, mt int64) {
	for try := 0; ; try++ {
		t, th, err := s.loadTopo()
		if err != nil {
			s.failLoad(w, err)
			return
		}
		st, sec, err := s.sectorPath(t, site, slug)
		if err != nil {
			apiError(w, 500, "secteur introuvable après écriture")
			return
		}
		if mt != 0 && sec.MTime < mt && try < 2 {
			s.invalidateLoad()
			continue
		}
		v := s.sectorView(t, th, st, sec)
		if mt != 0 {
			v.MTime = mt
		}
		writeJSON(w, 200, v)
		return
	}
}

const maxUpload = 40 << 20

// imageUpload : image reçue par un formulaire multipart, déjà contrôlée.
type imageUpload struct {
	data []byte
	cfg  image.Config
	ext  string // .jpg ou .png
	stem string // nom de fichier nettoyé (peut être vide)
}

// readImageUpload lit le champ « file » : taille bornée, dimensions lues avant
// tout décodage (plafonds de imgproc), format JPEG ou PNG. Écrit la réponse
// d'erreur et renvoie false en cas de refus. Commun à tous les envois d'images.
func readImageUpload(w http.ResponseWriter, r *http.Request) (imageUpload, bool) {
	f, hdr, err := r.FormFile("file")
	if err != nil {
		apiError(w, 400, "fichier manquant")
		return imageUpload{}, false
	}
	defer func() { _ = f.Close() }() // lecture seule
	data, err := io.ReadAll(io.LimitReader(f, maxUpload+1))
	if err != nil || len(data) > maxUpload {
		apiError(w, 413, "image trop volumineuse (max %d Mo)", maxUpload>>20)
		return imageUpload{}, false
	}
	// Dimensions lues avant tout décodage : plafonds de pixels (bombe de décompression).
	cfg, format, err := imgproc.Probe(bytes.NewReader(data))
	if errors.Is(err, imgproc.ErrTooLarge) {
		apiError(w, 413, "%v", err)
		return imageUpload{}, false
	}
	ext := ""
	switch format {
	case "jpeg":
		ext = ".jpg"
	case "png", "gif", "webp":
		ext = "." + format
	}
	if err != nil || ext == "" {
		apiError(w, 400, "format d'image non pris en charge (JPEG, PNG, WebP ou GIF)")
		return imageUpload{}, false
	}
	stem := model.Slugify(strings.TrimSuffix(filepath.Base(hdr.Filename), filepath.Ext(hdr.Filename)))
	if len(stem) > 60 {
		stem = strings.Trim(stem[:60], "-")
	}
	return imageUpload{data: data, cfg: cfg, ext: ext, stem: stem}, true
}

// handlePhotoUpload reçoit une image (JPEG ou PNG, plafonds de imgproc) :
//   - par défaut (kind=photo) : une photo du secteur, copiée dans images/ et
//     ajoutée au YAML ;
//   - kind=replace&photo=<id> : nouvelle image de la photo <id> (copiée sous un
//     nom neuf dans images/, le YAML pointe dessus ; l'ancien fichier reste) ;
//   - kind=reference : une image de référence copiée dans images/refs/ ;
//   - kind=illustration : une illustration copiée dans images/.
//
// Pour reference et illustration le YAML n'est pas touché : le client l'ajoute
// à ses modifications et l'écrit avec « Enregistrer ».
func (s *scope) handlePhotoUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+(1<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		apiError(w, 400, "envoi invalide : %v", err)
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }() // fichiers temporaires du formulaire
	t, _, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	st, sec, err := s.sectorPath(t, r.PathValue("site"), r.PathValue("slug"))
	if err != nil {
		sectorFail(w, err)
		return
	}
	kind := r.FormValue("kind")
	var replaceID string
	switch kind {
	case "", "photo", "reference", "illustration":
	case "replace":
		replaceID = r.FormValue("photo")
		if sec.Photo(replaceID) == nil {
			apiError(w, 400, "photo %q inconnue", replaceID)
			return
		}
	default:
		apiError(w, 400, "type d'envoi inconnu")
		return
	}
	isRef := kind == "reference"
	isIll := kind == "illustration"
	mtime, err := strconv.ParseInt(r.FormValue("mtime"), 10, 64)
	if err != nil || mtime == 0 {
		apiError(w, 400, "mtime manquant")
		return
	}
	up, ok := readImageUpload(w, r)
	if !ok {
		return
	}
	data, cfg, ext, stem := up.data, up.cfg, up.ext, up.stem
	// les images d'un site vont dans son dossier images/ (celui du topo pour un topo hérité)
	imgBase := s.siteBase(st) // dossier du topo (autonome) ou du site (bibliothèque) : rien n'est écrit ailleurs
	imgDir := "images"
	if !st.Implicit {
		if rel, err := filepath.Rel(imgBase, st.Dir); err == nil {
			imgDir = path.Join(filepath.ToSlash(rel), "images")
		}
	}
	subdir, defStem := imgDir, "photo"
	switch {
	case isRef:
		subdir, defStem = imgDir+"/refs", "reference"
	case isIll:
		defStem = "illustration"
	}
	if stem == "" {
		stem = defStem
	}
	if _, err := SafeJoin(imgBase, subdir); err != nil {
		apiError(w, 403, "dossier images refusé")
		return
	}
	// Contrôle de la date du secteur, réservation du nom et écriture sont faits
	// sous le verrou du secteur : un seul envoi ou enregistrement à la fois.
	defer s.lockSector(sec.Path)()
	if err := model.CheckUnchanged(sec.Path, mtime); err != nil {
		apiError(w, 409, "%v : rechargez le secteur", model.ErrConflict)
		return
	}
	root, err := os.OpenRoot(imgBase)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	defer func() { _ = root.Close() }() // aucune écriture en attente
	// Le nom est réservé par création exclusive (O_EXCL) : jamais deux fois le même.
	dstRel, err := mount.Reserve(root, subdir, stem, ext)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	if err := mount.WriteFile(root, dstRel, data, 0o644); err != nil {
		_ = mount.Remove(root, dstRel) // le nom réservé n'a plus d'objet
		apiWriteError(w, err, "")
		return
	}
	dst := filepath.Join(imgBase, filepath.FromSlash(dstRel))
	if isIll {
		rel, err := filepath.Rel(filepath.Dir(sec.Path), dst)
		if err != nil {
			_ = mount.Remove(root, dstRel)
			apiError(w, 500, "%v", err)
			return
		}
		writeJSON(w, 200, illJSON{File: filepath.ToSlash(rel), Place: "auto", Width: model.IllustrationWidthColumn, Side: "right", URL: s.mediaURL(dst), W: cfg.Width, H: cfg.Height})
		return
	}
	if replaceID != "" {
		var newMT int64
		rel, err := filepath.Rel(filepath.Dir(sec.Path), dst)
		if err == nil {
			newMT, err = model.ReplacePhotoFile(sec.Path, replaceID, filepath.ToSlash(rel), mtime)
		}
		if err != nil {
			_ = mount.Remove(root, dstRel)
			apiWriteError(w, err, "rechargez le secteur")
			return
		}
		s.invalidateLoad()
		s.respondSector(w, st.Slug, sec.Slug, newMT)
		return
	}
	if isRef {
		rel, err := filepath.Rel(filepath.Dir(sec.Path), dst)
		if err != nil {
			apiError(w, 500, "%v", err)
			return
		}
		writeJSON(w, 200, refJSON{
			File: filepath.ToSlash(rel), URL: s.mediaURL(dst), W: cfg.Width, H: cfg.Height,
			Opacity: model.DefaultReferenceOpacity, Transform: model.IdentityTransform,
		})
		return
	}
	id := strings.TrimSuffix(path.Base(dstRel), ext) // stem, ou stem-2… : unique parmi les fichiers
	used := map[string]bool{}
	for _, p := range sec.Photos {
		used[p.ID] = true
	}
	base := id
	for n := 2; used[id]; n++ {
		id = fmt.Sprintf("%s-%d", base, n)
	}
	rel, err := filepath.Rel(filepath.Dir(sec.Path), dst)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	newMT, err := model.AddPhoto(sec.Path, model.Photo{ID: id, File: filepath.ToSlash(rel), Caption: strings.TrimSpace(r.FormValue("caption"))}, mtime)
	if err != nil {
		_ = mount.Remove(root, dstRel)
		apiWriteError(w, err, "rechargez le secteur")
		return
	}
	s.invalidateLoad()
	s.respondSector(w, st.Slug, sec.Slug, newMT)
}

// smoothLine est un tracé de la photo affichée : mêmes champs que render.LineInput.
type smoothLine struct {
	Key    string       `json:"key"`
	Points [][2]float64 `json:"points"`
	Label  *[2]float64  `json:"label"`
	// LabelHint : position souhaitée de la pastille quand elle n'est pas imposée
	// (départ commun : à côté de celle de la référence) ; Num : son texte (largeur).
	LabelHint *[2]float64 `json:"label_hint"`
	Num       string      `json:"num"`
	Grade     string      `json:"grade"`
	GradePos  *[2]float64 `json:"grade_pos"`
	// Nodes : nœuds à poignées (absent : tous auto), voir model.Node.
	Nodes []model.Node `json:"nodes"`
	// Belays, Top : relais (obstacles du placement des cotations).
	Belays []model.Belay `json:"belays"`
	Top    string        `json:"top"`
	// Nom écrit le long du tracé : texte (vide : désactivé), centre (fraction de
	// la longueur, 0 : défaut) et côté (left|right|on).
	Name     string  `json:"name"`
	NameAt   float64 `json:"name_at"`
	NameSide string  `json:"name_side"`
	// NameSize : facteur de taille du nom propre à la voie (0 ou absent = 1).
	NameSize float64 `json:"name_size"`
	// PitchGrades, PitchFirst : longueurs d'une grande voie étiquetée (voir
	// render.LineInput) ; Warn : voie concernée par un avertissement.
	PitchGrades []string `json:"pitch_grades"`
	PitchFirst  int      `json:"pitch_first"`
	Warn        bool     `json:"warn"`
}

// pitchLabelJSON : étiquette d'une longueur (« L2 » et sa cotation), centre normalisé.
type pitchLabelJSON struct {
	Text  string  `json:"text"`
	Grade string  `json:"grade"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

type smoothRequest struct {
	W float64 `json:"w"`
	H float64 `json:"h"`
	// Lines : tous les tracés de la photo, dans l'ordre des voies du secteur
	// (le placement des cotations en dépend, comme à la génération).
	Lines []smoothLine `json:"lines"`
	// TextScale : facteurs de taille du texte propres à la photo (absent = 1) ;
	// le serveur les multiplie par ceux du thème.
	TextScale *model.TextScale `json:"text_scale"`
}

// smoothSeg est un segment de Bézier cubique effectif, en coordonnées normalisées
// (arrondies à 1e-6). From et To sont les indices (dans les points envoyés) de
// ses extrémités : To == From+1, sauf si des points consécutifs identiques ont
// été fusionnés (From = dernier point du groupe de départ, To = premier du
// groupe d'arrivée). Insérer un point sur ce segment se fait à l'indice To.
type smoothSeg struct {
	From int        `json:"from"`
	To   int        `json:"to"`
	P0   [2]float64 `json:"p0"`
	C1   [2]float64 `json:"c1"`
	C2   [2]float64 `json:"c2"`
	P1   [2]float64 `json:"p1"`
}

func segsJSON(segs []geom.Bezier, spans []geom.Span) []smoothSeg {
	r6 := func(p geom.Point) [2]float64 { return [2]float64{model.Round6(p.X), model.Round6(p.Y)} }
	out := make([]smoothSeg, len(segs))
	for i, s := range segs {
		out[i] = smoothSeg{P0: r6(s.P0), C1: r6(s.C1), C2: r6(s.C2), P1: r6(s.P1)}
		if i < len(spans) {
			out[i].From, out[i].To = spans[i].From, spans[i].To
		}
	}
	return out
}

type smoothResult struct {
	D        string     `json:"d"`         // chemin SVG, en pixels de l'image
	GradePos [2]float64 `json:"grade_pos"` // centre de la cotation, normalisé
	// Segs : les segments de Bézier effectifs du tracé, en coordonnées
	// normalisées (voir smoothSeg).
	Segs []smoothSeg `json:"segs"`
	// Nom le long du tracé : ligne de base (chemin SVG polyligne, en pixels de
	// l'image, dans le sens de lecture) et facteur de taille du texte.
	NamePath  string  `json:"name_path,omitempty"`
	NameScale float64 `json:"name_scale,omitempty"` // relatif au corps de base (facteur × réduction auto)
	// GradeScale, BadgeScale : facteurs effectifs (thème × photo).
	GradeScale float64 `json:"grade_scale"`
	BadgeScale float64 `json:"badge_scale"`
	// BadgePos : centre de la pastille après placement (voir render.placeBadges) ;
	// BadgeFoot : pied du tracé (ou position souhaitée) ; BadgeLeader : un trait de rappel les relie.
	BadgePos    [2]float64 `json:"badge_pos"`
	BadgeFoot   [2]float64 `json:"badge_foot"`
	BadgeLeader bool       `json:"badge_leader"`
	// PitchLabels : étiquettes des longueurs (grande voie) ; elles remplacent la cotation.
	PitchLabels []pitchLabelJSON `json:"pitch_labels,omitempty"`
	// WarnSide : côté de la pastille où poser le sens interdit (l, r, t, b ; vide : aucun).
	WarnSide string `json:"warn_side,omitempty"`
}

func clampPair(p *[2]float64) *[2]float64 {
	if p == nil {
		return nil
	}
	return &[2]float64{clamp(p[0]), clamp(p[1])}
}

// handleSmooth renvoie, pour chaque tracé de la photo, le chemin SVG lissé et la
// position de la cotation, calculés par render.Layout : exactement ce que
// produisent le PDF et le site.
func (s *scope) handleSmooth(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	var req smoothRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	if req.W <= 0 || req.H <= 0 || len(req.Lines) > 500 {
		apiError(w, 400, "paramètres invalides")
		return
	}
	ts := req.TextScale.Eff()
	if !ts.Valid() {
		apiError(w, 400, "text_scale hors de [%v, %v]", model.MinTextScale, model.MaxTextScale)
		return
	}
	tt, err := s.themeText()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	sc := render.Scales{Grade: tt.Grade * ts.Grade, Name: tt.Name * ts.Name, Badge: tt.Badge * ts.Badge}
	in := make([]render.LineInput, len(req.Lines))
	for i, l := range req.Lines {
		if len(l.Points) > 5000 || len(l.Num) > 64 || len(l.Grade) > 64 {
			apiError(w, 400, "tracé trop gros")
			return
		}
		pts := make([][2]float64, len(l.Points))
		for j, p := range l.Points {
			pts[j] = [2]float64{clamp(p[0]), clamp(p[1])}
		}
		if len(l.Name) > 200 || !model.ValidNameSide(l.NameSide) {
			apiError(w, 400, "nom de voie ou côté invalide")
			return
		}
		if l.NameSize != 0 && !model.ValidTextScale(l.NameSize) {
			apiError(w, 400, "name_size hors de [%v, %v]", model.MinTextScale, model.MaxTextScale)
			return
		}
		if len(l.PitchGrades) > 100 || l.PitchFirst < 0 || l.PitchFirst > 100 {
			apiError(w, 400, "longueurs invalides")
			return
		}
		for _, g := range l.PitchGrades {
			if len(g) > 64 {
				apiError(w, 400, "longueurs invalides")
				return
			}
		}
		if len(l.Belays) > len(l.Points) || (l.Top != "" && !belay.Valid(l.Top)) {
			apiError(w, 400, "relais invalides")
			return
		}
		for _, b := range l.Belays {
			if b.Type != "" && !belay.Valid(b.Type) {
				apiError(w, 400, "type de relais %q inconnu", b.Type)
				return
			}
		}
		if len(l.Nodes) > len(l.Points) {
			apiError(w, 400, "trop de nœuds")
			return
		}
		for _, is := range model.CheckNodes(l.Nodes, len(l.Points), 0) {
			if !is.Warning {
				apiError(w, 400, "%s", is.Msg)
				return
			}
		}
		in[i] = render.LineInput{Points: pts, Nodes: l.Nodes, Label: clampPair(l.Label), LabelHint: clampPair(l.LabelHint), Num: l.Num, Grade: l.Grade, GradePos: clampPair(l.GradePos),
			Belays: l.Belays, Top: l.Top,
			NameText: strings.TrimSpace(l.Name), NameAt: l.NameAt, NameSide: l.NameSide, NameSize: l.NameSize,
			PitchGrades: l.PitchGrades, PitchFirst: l.PitchFirst, Warn: l.Warn}
	}
	out := make(map[string]smoothResult, len(in))
	for i, g := range render.Layout(in, req.W/req.H, sc) {
		if g.Segs == nil {
			continue
		}
		ptsG := make([]geom.Point, len(in[i].Points))
		for j, q := range in[i].Points {
			ptsG[j] = geom.Point{X: q[0], Y: q[1]}
		}
		res := smoothResult{D: pathData(g.Segs, req.W, req.H), Segs: segsJSON(g.Segs, geom.Spans(ptsG, req.W/req.H)), GradePos: [2]float64{g.GradePos.X, g.GradePos.Y},
			GradeScale: g.GradeScale, BadgeScale: g.BadgeScale,
			BadgePos: [2]float64{model.Round6(g.Label.X), model.Round6(g.Label.Y)}, BadgeFoot: [2]float64{model.Round6(g.Foot.X), model.Round6(g.Foot.Y)}, BadgeLeader: g.Leader}
		res.WarnSide = g.WarnSide
		for _, pl := range g.PitchLabels {
			res.PitchLabels = append(res.PitchLabels, pitchLabelJSON{Text: pl.Text, Grade: pl.Grade, X: model.Round6(pl.Pos.X), Y: model.Round6(pl.Pos.Y)})
		}
		if g.NameText != "" && len(g.NamePath) >= 2 {
			res.NamePath, res.NameScale = polyData(g.NamePath, req.W, req.H), g.NameScale
		}
		out[req.Lines[i].Key] = res
	}
	writeJSON(w, 200, out)
}

// polyData écrit une polyligne en chemin SVG (« M x y L x y … »), en pixels.
func polyData(pts []geom.Point, w, h float64) string {
	var d strings.Builder
	for i, p := range pts {
		if i == 0 {
			d.WriteString("M")
		} else {
			d.WriteString(" L")
		}
		fmt.Fprintf(&d, "%.2f %.2f", p.X*w, p.Y*h)
	}
	return d.String()
}

func pathData(segs []geom.Bezier, w, h float64) string {
	var d strings.Builder
	f := func(p geom.Point) string { return fmt.Sprintf("%.2f %.2f", p.X*w, p.Y*h) }
	for i, sg := range segs {
		if i == 0 {
			d.WriteString("M" + f(sg.P0))
		}
		d.WriteString(" C" + f(sg.C1) + " " + f(sg.C2) + " " + f(sg.P1))
	}
	return d.String()
}

func (s *scope) handleGrade(w http.ResponseWriter, r *http.Request) {
	t, th, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	writeJSON(w, 200, gradeInfo(t, th, r.URL.Query().Get("g")))
}

// maxExtraLines : plafond des tracés d'une voie sur les autres photos.
const maxExtraLines = 32

// lineToJSON : un tracé pour la réponse JSON.
func lineToJSON(l *model.Line) *lineJSON {
	return &lineJSON{Photo: l.Photo, From: l.From, Points: append([][2]float64{}, l.Points...), Belays: append([]model.Belay{}, l.Belays...), Nodes: append([]model.Node{}, l.Nodes...), Top: l.Top, Label: l.Label, GradePos: l.GradePos,
		Name: l.NameOnLine, NameAt: l.NameAt, NameSide: l.NameSide, NameSize: l.NameSize}
}

// lineFromJSON vérifie un tracé reçu de la voie num et le convertit (points ramenés dans [0,1]).
func lineFromJSON(num string, lj *lineJSON, photoIDs map[string]bool) (*model.Line, error) {
	if lj.Photo != "" && !photoIDs[lj.Photo] {
		return nil, badReqf("voie %q : photo %q inconnue ou retirée (retirez d'abord son tracé)", num, lj.Photo)
	}
	l := &model.Line{Photo: lj.Photo}
	if f := lj.From; f != nil {
		if f.Route == "" || len(f.Route) > 64 || f.Belay < 1 || f.Belay > model.MaxPitches {
			return nil, badReqf("voie %q : départ commun invalide (voie de référence et relais ≥ 1 attendus)", num)
		}
		if f.Route == num {
			return nil, badReqf("voie %q : une voie ne peut pas partir de son propre relais", num)
		}
		l.From = &model.From{Route: f.Route, Belay: f.Belay}
	}
	for _, p := range lj.Points {
		l.Points = append(l.Points, [2]float64{clamp(p[0]), clamp(p[1])})
	}
	if len(lj.Belays) > len(lj.Points) {
		return nil, badReqf("voie %q : trop de relais", num)
	}
	for _, b := range lj.Belays {
		if b.At < 0 || b.At >= len(lj.Points) {
			return nil, badReqf("voie %q : relais %d hors des points", num, b.At)
		}
		if b.Type != "" && !belay.Valid(b.Type) {
			return nil, badReqf("voie %q : type de relais %q inconnu", num, b.Type)
		}
	}
	if lj.Top != "" && !belay.Valid(lj.Top) {
		return nil, badReqf("voie %q : type de relais final %q inconnu", num, lj.Top)
	}
	l.Belays, l.Top = lj.Belays, lj.Top
	if lj.Nodes != nil {
		if len(lj.Nodes) > len(lj.Points) {
			return nil, badReqf("voie %q : trop de nœuds", num)
		}
		for _, is := range model.CheckNodes(lj.Nodes, len(lj.Points), 0) {
			if !is.Warning {
				return nil, badReqf("voie %q : %s", num, is.Msg)
			}
		}
		l.Nodes = lj.Nodes
	}
	if lj.Label != nil {
		l.Label = &[2]float64{clamp(lj.Label[0]), clamp(lj.Label[1])}
	}
	if lj.GradePos != nil {
		l.GradePos = &[2]float64{clamp(lj.GradePos[0]), clamp(lj.GradePos[1])}
	}
	if !model.ValidNameSide(lj.NameSide) {
		return nil, badReqf("voie %q : name_side %q inconnu (left|right|on)", num, lj.NameSide)
	}
	if at := lj.NameAt; at != nil && !(*at > 0 && *at < 1) {
		return nil, badReqf("voie %q : name_at doit être dans ]0,1[", num)
	}
	if sz := lj.NameSize; sz != nil && !model.ValidTextScale(*sz) {
		return nil, badReqf("voie %q : name_size doit être dans [%v, %v]", num, model.MinTextScale, model.MaxTextScale)
	}
	l.NameOnLine, l.NameAt, l.NameSide, l.NameSize = lj.Name, lj.NameAt, lj.NameSide, lj.NameSize
	return l, nil
}

// authorsDefault : auteurs absents, ou encore « Votre nom » (squelette d'un nouveau topo).
func authorsDefault(t *model.Topo) bool {
	for _, c := range t.Authors {
		for _, n := range c.Names {
			if n != "" && n != "Votre nom" {
				return false
			}
		}
	}
	return true
}
