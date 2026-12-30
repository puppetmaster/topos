// Enregistrement d'un secteur (POST) : requête, contrôles, modifications appliquées au modèle.

package editor

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/model"
)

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
	// Part : nom du sous-secteur ("" : vue d'ensemble) ; absent = inchangé.
	Part *string `json:"part"`
	// Overlay : full | lines | badges | none, vide = automatique ; absent = inchangé.
	Overlay *string `json:"overlay"`
	// PDFSide : left | right | "" (au choix) ; absent = inchangé.
	PDFSide *string `json:"pdf_side"`
	// TextScale : facteurs de taille du texte de la photo ; absent = inchangé.
	TextScale *model.TextScale `json:"text_scale"`
	// LineStyle : style des tracés de la photo (vide : celui du thème) ; absent = inchangé.
	LineStyle  *model.LineStyle `json:"line_style"`
	References []refSaveJSON    `json:"references"`
	// Annotations : liste complète ; absent = inchangé.
	Annotations *[]model.Annotation `json:"annotations"`
	// Schema : schéma complet ; absent = inchangé.
	Schema *[]model.SchemaItem `json:"schema"`
}

type saveRequest struct {
	MTime       int64           `json:"mtime,string"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Approach    *string         `json:"approach"`    // absent = inchangé
	Orientation *string         `json:"orientation"` // absent = inchangé
	Foot        optLoc          `json:"foot"`        // absent = inchangé, null = retiré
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
	// Abbr : abréviation du secteur (absent = inchangée) ; Borders : voies voisines,
	// liste complète (absent = inchangées, [] = toutes retirées).
	Abbr    *string       `json:"abbr"`
	Borders *[]borderJSON `json:"borders"`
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
		return i18n.Errorf("%s : %d caractères au plus", what, max)
	}
	if strings.ContainsAny(v, "\r\n") {
		return i18n.Errorf("%s : une seule ligne", what)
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
			return nil, i18n.Errorf("photo %q inconnue", pj.ID)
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
		if pj.Part != nil {
			v := strings.TrimSpace(*pj.Part)
			if err := model.ValidPart(v); err != nil {
				return nil, i18n.Errorf("sous-secteur de la photo %s : %w", pj.ID, err)
			}
			pe.Part = &v
		}
		if pj.Overlay != nil {
			if !model.ValidOverlay(*pj.Overlay) {
				return nil, i18n.Errorf("photo %q : overlay %q inconnu (full|lines|badges|none)", pj.ID, *pj.Overlay)
			}
			o := *pj.Overlay
			pe.Overlay = &o
		}
		if pj.PDFSide != nil {
			if *pj.PDFSide != "" && !slices.Contains(model.PhotoSides, *pj.PDFSide) {
				return nil, i18n.Errorf("photo %q : pdf_side %q inconnu (left|right)", pj.ID, *pj.PDFSide)
			}
			v := *pj.PDFSide
			pe.PDFSide = &v
		}
		if pj.TextScale != nil {
			if !pj.TextScale.Valid() {
				return nil, i18n.Errorf("photo %q : text_scale hors de [%v, %v]", pj.ID, model.MinTextScale, model.MaxTextScale)
			}
			ts := *pj.TextScale
			pe.TextScale = &ts
		}
		if pj.LineStyle != nil {
			if err := pj.LineStyle.Validate(); err != nil {
				return nil, i18n.Errorf("photo %q : line_style : %w", pj.ID, err)
			}
			ls := *pj.LineStyle
			pe.LineStyle = &ls
		}
		if pj.Annotations != nil {
			if err := model.ValidateAnnotations(*pj.Annotations); err != nil {
				return nil, i18n.Errorf("photo %q : %w", pj.ID, err)
			}
			pe.Annotations = pj.Annotations
		}
		if pj.Schema != nil {
			if err := model.ValidateSchema(*pj.Schema); err != nil {
				return nil, i18n.Errorf("photo %q : %w", pj.ID, err)
			}
			pe.Schema = pj.Schema
		}
		for i, rj := range pj.References {
			where := fmt.Sprintf("photo %q, référence %d", pj.ID, i+1)
			if err := s.checkImageRef(sec, rj.File, false); err != nil {
				return nil, fmt.Errorf("%s : %w", where, err)
			}
			if !(rj.Opacity >= 0 && rj.Opacity <= 1) {
				return nil, i18n.Errorf("%s : opacité hors [0,1]", where)
			}
			t := model.IdentityTransform
			if len(rj.Transform) != 0 {
				if len(rj.Transform) != 4 {
					return nil, i18n.Errorf("%s : le calage doit avoir 4 valeurs", where)
				}
				copy(t[:], rj.Transform)
			}
			for _, v := range t {
				if math.IsNaN(v) || math.IsInf(v, 0) {
					return nil, i18n.Errorf("%s : calage invalide", where)
				}
			}
			if !(t[2] > 0) {
				return nil, i18n.Errorf("%s : l'échelle doit être > 0", where)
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
		return i18n.New("fichier image invalide")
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
			return i18n.New("fichier image introuvable")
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
type badRequest struct{ err error }

func (e *badRequest) Error() string { return e.err.Error() }
func (e *badRequest) Unwrap() error { return e.err }

func badReqf(format string, a ...any) error { return &badRequest{err: i18n.Errorf(format, a...)} }

// sectorEdit valide une requête d'enregistrement de secteur et la traduit en
// SectorEdit (enregistrement et aperçu PDF partagent cette validation). Les
// erreurs de validation sont des *badRequest.
func (s *scope) sectorEdit(t *model.Topo, sec *model.Sector, req *saveRequest) (edit model.SectorEdit, _ error) {
	photoIDs := sectorPhotoIDs(sec, req)
	edit = model.SectorEdit{Name: strings.TrimSpace(req.Name), Description: req.Description, PhotoOrder: req.PhotoOrder}
	if err := oneLine("nom", edit.Name, 200); err != nil {
		return edit, badReqf("%v", err)
	}
	if err := sectorFieldEdits(&edit, req); err != nil {
		return edit, err
	}
	if req.Illustrations != nil {
		list, err := s.illustrationEdits(sec, *req.Illustrations)
		if err != nil {
			return edit, err
		}
		edit.Illustrations = &list
	}
	for _, rj := range req.Routes {
		re, err := routeEdit(t, rj, photoIDs)
		if err != nil {
			return edit, err
		}
		edit.Routes = append(edit.Routes, re)
	}
	if req.Abbr != nil {
		a := strings.TrimSpace(*req.Abbr)
		if utf8.RuneCountInString(a) > model.MaxAbbr {
			return edit, badReqf("abréviation du secteur : %d caractères au plus", model.MaxAbbr)
		}
		edit.Abbr = &a
	}
	if req.Borders != nil {
		bs := []model.Border{}
		for _, bj := range *req.Borders {
			if bj.Line == nil {
				continue // voie voisine choisie mais pas encore tracée : rien à écrire
			}
			l, err := lineFromJSON(bj.Sector+"/"+bj.Route, bj.Line, photoIDs)
			if err != nil {
				return edit, err
			}
			if !model.ValidSlug(bj.Sector) || strings.TrimSpace(bj.Route) == "" {
				return edit, badReqf("voie voisine : secteur %q ou numéro %q invalide", bj.Sector, bj.Route)
			}
			bs = append(bs, model.Border{Sector: bj.Sector, Route: strings.TrimSpace(bj.Route), Line: l})
		}
		edit.Borders = &bs
	}
	var err error
	if edit.Photos, err = s.referenceEdits(sec, req.Photos); err != nil {
		return edit, badReqf("%v", err)
	}
	return edit, nil
}

// sectorPhotoIDs : photos du secteur une fois l'enregistrement fait (la liste d'ordre
// retire les absentes).
func sectorPhotoIDs(sec *model.Sector, req *saveRequest) map[string]bool {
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
	return photoIDs
}

// sectorFieldEdits contrôle et reporte les champs simples du secteur (approche,
// mises en page, sauts de page, orientation, avertissement).
func sectorFieldEdits(edit *model.SectorEdit, req *saveRequest) error {
	if req.Approach != nil {
		if err := oneLine("approche", *req.Approach, maxApproach); err != nil {
			return badReqf("%v", err)
		}
		a := strings.TrimSpace(*req.Approach)
		edit.Approach = &a
	}
	if req.Foot.Set {
		edit.Foot, edit.FootSet = req.Foot.model(), true
		if l := edit.Foot; l != nil {
			if err := model.CheckLocation(l.Lat, l.Lon); err != nil {
				return badReqf("départ du secteur : %v", err)
			}
		}
	}
	if req.PDFLayout != nil {
		l := strings.TrimSpace(*req.PDFLayout)
		if l != "" && !slices.Contains(model.SectorLayouts, l) {
			return badReqf("disposition PDF %q inconnue", l)
		}
		edit.PDFLayout = &l
	}
	if req.PDFPhotos != nil {
		l := strings.TrimSpace(*req.PDFPhotos)
		if l != "" && !slices.Contains(model.SectorPhotoLayouts, l) {
			return badReqf("mise en page des photos %q inconnue", l)
		}
		edit.PDFPhotos = &l
	}
	if req.PageBreaks != nil {
		if len(*req.PageBreaks) > 200 {
			return badReqf("trop de sauts de page")
		}
		for _, n := range *req.PageBreaks {
			if len(n) > 20 {
				return badReqf("numéro de voie trop long dans les sauts de page")
			}
		}
		edit.PageBreaks = req.PageBreaks
	}
	if req.Orientation != nil {
		if err := oneLine("orientation", *req.Orientation, maxOrientation); err != nil {
			return badReqf("%v", err)
		}
		o := strings.TrimSpace(*req.Orientation)
		edit.Orientation = &o
	}
	if req.Warning != nil {
		w, err := checkWarning("avertissement du secteur", *req.Warning)
		if err != nil {
			return err
		}
		edit.Warning = &w
	}
	return nil
}

// illustrationEdits contrôle la liste complète des illustrations du secteur.
func (s *scope) illustrationEdits(sec *model.Sector, ills []illSaveJSON) ([]model.IllustrationEdit, error) {
	list := []model.IllustrationEdit{}
	if len(ills) > 200 {
		return nil, badReqf("trop d'illustrations")
	}
	for i, ij := range ills {
		if err := s.checkImageRef(sec, ij.File, true); err != nil {
			return nil, badReqf("illustration %d : %v", i+1, err)
		}
		if err := oneLine(fmt.Sprintf("légende de l'illustration %d", i+1), ij.Caption, maxCaption); err != nil {
			return nil, badReqf("%v", err)
		}
		if err := oneLine(fmt.Sprintf("crédit de l'illustration %d", i+1), ij.Credit, maxCredit); err != nil {
			return nil, badReqf("%v", err)
		}
		if w := ij.Width; w != 0 && !(w >= model.IllustrationWidthMin && w <= model.IllustrationWidthMax) {
			return nil, badReqf("illustration %d : largeur hors de %v à %v %%", i+1, model.IllustrationWidthMin, model.IllustrationWidthMax)
		}
		if ij.Side != "" && !slices.Contains(model.IllustrationSides, ij.Side) {
			return nil, badReqf("illustration %d : côté %q inconnu", i+1, ij.Side)
		}
		list = append(list, model.IllustrationEdit{Orig: ij.Orig, File: ij.File, Caption: ij.Caption, Credit: ij.Credit, Place: ij.Place, Route: ij.Route, Width: ij.Width, Side: ij.Side})
	}
	return list, nil
}

// routeEdit contrôle une voie envoyée par le formulaire.
func routeEdit(t *model.Topo, rj routeJSON, photoIDs map[string]bool) (model.RouteEdit, error) {
	switch rj.Status {
	case "", "project", "closed":
	default:
		return model.RouteEdit{}, badReqf("voie %q : statut %q inconnu", rj.Num, rj.Status)
	}
	if rj.UID != "" && !model.ValidRouteID(rj.UID) {
		return model.RouteEdit{}, badReqf("voie %q : identifiant %q invalide", rj.Num, rj.UID)
	}
	var warnText *string
	if rj.Warning != nil {
		w, err := checkWarning(fmt.Sprintf("voie %q : avertissement", rj.Num), *rj.Warning)
		if err != nil {
			return model.RouteEdit{}, err
		}
		warnText = &w
	}
	re := model.RouteEdit{WarningText: warnText, Orig: rj.Orig, Route: model.Route{
		ID: rj.UID, Num: strings.TrimSpace(rj.Num), Name: strings.TrimSpace(rj.Name), Grade: strings.TrimSpace(rj.Grade),
		Description: rj.Description, Openers: rj.Openers, Status: rj.Status, Length: rj.Length,
	}}
	if rj.Pitches != nil {
		list, err := pitchEdits(t, rj)
		if err != nil {
			return re, err
		}
		re.PitchList = &list
	}
	if rj.Line != nil {
		l, err := lineFromJSON(rj.Num, rj.Line, photoIDs)
		if err != nil {
			return model.RouteEdit{}, err
		}
		re.Line = l
	}
	if rj.Lines != nil {
		lines, err := extraLines(rj, photoIDs)
		if err != nil {
			return re, err
		}
		re.Lines, re.LinesSet = lines, true
	}
	if c := rj.Choice; c != nil {
		re.ChoiceSet = true
		if c.Draws != 0 {
			re.Choice = model.NormChoice(c)
			if err := re.Choice.Validate(); err != nil {
				return re, badReqf("voie %q : %v", rj.Num, err)
			}
		}
	}
	return re, nil
}

// pitchEdits contrôle les longueurs d'une grande voie.
func pitchEdits(t *model.Topo, rj routeJSON) ([]model.PitchEdit, error) {
	if len(rj.Pitches) > model.MaxPitches {
		return nil, badReqf("voie %q : trop de longueurs (%d au plus)", rj.Num, model.MaxPitches)
	}
	list := make([]model.PitchEdit, 0, len(rj.Pitches))
	for i, pj := range rj.Pitches {
		g := strings.TrimSpace(pj.Grade)
		if _, ok := t.System.Parse(g); g == "" || !ok {
			return nil, badReqf("voie %q : longueur %d : cotation illisible %q (système %s)", rj.Num, i+1, pj.Grade, t.System.Name())
		}
		if pj.Length < 0 || pj.Length > model.MaxPitchLength {
			return nil, badReqf("voie %q : longueur %d : la longueur doit être dans [0, %d] m", rj.Num, i+1, model.MaxPitchLength)
		}
		if pj.Bolts < 0 || pj.Bolts > model.MaxPitchBolts {
			return nil, badReqf("voie %q : longueur %d : les dégaines doivent être dans [0, %d]", rj.Num, i+1, model.MaxPitchBolts)
		}
		if len(pj.Name) > 200 || len(pj.Description) > 2000 {
			return nil, badReqf("voie %q : longueur %d : nom ou description trop long", rj.Num, i+1)
		}
		list = append(list, model.PitchEdit{Orig: pj.Orig, Grade: g, Length: pj.Length, Bolts: pj.Bolts, Name: pj.Name, Description: pj.Description})
	}
	return list, nil
}

// extraLines contrôle les tracés d'une voie sur ses autres photos.
func extraLines(rj routeJSON, photoIDs map[string]bool) ([]*model.Line, error) {
	if len(*rj.Lines) > maxExtraLines {
		return nil, badReqf("voie %q : trop de tracés", rj.Num)
	}
	seen := map[string]bool{}
	var lines []*model.Line
	if rj.Line != nil {
		seen[rj.Line.Photo] = true
	}
	for i := range *rj.Lines {
		lj := &(*rj.Lines)[i]
		if lj.Photo == "" {
			return nil, badReqf("voie %q : tracé %d des autres photos sans photo", rj.Num, i+1)
		}
		if seen[lj.Photo] {
			return nil, badReqf("voie %q : deux tracés sur la photo %q", rj.Num, lj.Photo)
		}
		seen[lj.Photo] = true
		l, err := lineFromJSON(rj.Num, lj, photoIDs)
		if err != nil {
			return nil, err
		}
		lines = append(lines, l)
	}
	return lines, nil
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
	if err == nil {
		err = s.raiseSectorFormat(st.Slug, sec.Slug)
	}
	if err == nil {
		s.carryTranslations(t)
	}
	if err != nil {
		apiWriteError(w, err, "rechargez le secteur pour récupérer ses modifications (vos changements non enregistrés seraient perdus)")
		return
	}
	s.respondSector(w, st.Slug, sec.Slug, mt)
}

// raiseSectorFormat : un secteur qui vient d'utiliser une nouveauté du format 3 (étiquettes de rappel, voies
// voisines, abréviation, sous-secteurs), 4 (zoom), 6 (voies choisies) 7 (arrivée commune) , 8 (nouveaux traits et pictogrammes des annotations) ou 9 (départ du secteur) fait passer le fichier racine dont il dépend à ce format (jamais d'abaissement).
func (s *scope) raiseSectorFormat(site, slug string) error {
	t, _, err := s.loadTopo()
	if err != nil {
		return err
	}
	_, sec, err := s.sectorPath(t, site, slug)
	if err != nil || sec.FormatNeeded() < model.FormatBorders {
		return nil //nolint:nilerr // secteur introuvable : respondSector le dira
	}
	root := filepath.Join(s.dir, "topo.yaml")
	if s.lib {
		root = filepath.Join(s.root, model.LibraryFile)
	}
	if _, err := model.RaiseFormatFile(root, sec.FormatNeeded()); err != nil {
		return err
	}
	s.invalidateLoad()
	return nil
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
