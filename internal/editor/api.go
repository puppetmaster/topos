package editor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	_ "image/jpeg" // décodeurs pour la validation des envois
	_ "image/png"
	"io"
	"math"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/safefs"
	"github.com/puppetmaster/topos/internal/theme"
)

// ---- JSON ----

type lineJSON struct {
	Photo  string       `json:"photo"`
	Points [][2]float64 `json:"points"`
	Belays []int        `json:"belays"`
	Label  *[2]float64  `json:"label"`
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
	Orig        int       `json:"orig"`
	Num         string    `json:"num"`
	Name        string    `json:"name"`
	Grade       string    `json:"grade"`
	Description string    `json:"description"`
	Openers     []string  `json:"openers"`
	Status      string    `json:"status"`
	Length      int       `json:"length"`
	Pitches     int       `json:"pitches"` // lecture seule : nombre de longueurs
	Band        string    `json:"band"`
	Color       string    `json:"color"`
	Text        string    `json:"text"`
	Line        *lineJSON `json:"line"`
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
	URL     string `json:"url"`
	W       int    `json:"w"`
	H       int    `json:"h"`
	Overlay string `json:"overlay"` // full | badges | none
	// TextScale : facteurs de taille du texte de la photo (1 par défaut), à
	// multiplier par ceux du thème (/api/topo : text).
	TextScale  model.TextScale `json:"text_scale"`
	References []refJSON       `json:"references"`
}

type sectorJSON struct {
	Slug        string      `json:"slug"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	MTime       int64       `json:"mtime,string"`
	Photos      []photoJSON `json:"photos"`
	Routes      []routeJSON `json:"routes"`
	Issues      []string    `json:"issues"`
}

type gradeJSON struct {
	Band  string `json:"band"`
	Color string `json:"color"`
	Text  string `json:"text"`
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func apiError(w http.ResponseWriter, code int, format string, a ...any) {
	writeJSON(w, code, map[string]string{"error": fmt.Sprintf(format, a...)})
}

func gradeInfo(t *model.Topo, th *theme.Theme, g string) gradeJSON {
	parsed, _ := t.System.Parse(g)
	return gradeJSON{Band: parsed.Band, Color: th.BandColor(parsed.Band), Text: th.BandText(parsed.Band)}
}

// ---- handlers ----

func (s *Server) handleTopo(w http.ResponseWriter, r *http.Request) {
	t, th, err := s.loadTopo()
	if err != nil {
		apiError(w, 500, "%v", err)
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
		Slug   string `json:"slug"`
		Name   string `json:"name"`
		Routes int    `json:"routes"`
		Drawn  int    `json:"drawn"`
		Photos int    `json:"photos"`
		Cover  string `json:"cover"`
	}
	secs := []sec{}
	for _, x := range t.Sectors {
		e := sec{Slug: x.Slug, Name: x.Name, Routes: len(x.Routes), Photos: len(x.Photos)}
		for _, rt := range x.Routes {
			if rt.Line != nil && len(rt.Line.Points) >= 2 {
				e.Drawn++
			}
		}
		if len(x.Photos) > 0 {
			e.Cover = s.mediaURL(x.Photos[0].Abs)
		}
		secs = append(secs, e)
	}
	s.mu.RLock()
	berr := s.buildErr
	hasPDF := s.pdfPath != ""
	s.mu.RUnlock()
	writeJSON(w, 200, map[string]any{
		"title": t.Title, "subtitle": t.Subtitle, "grading": t.System.Name(),
		"fonts": th.Fonts, "text": th.Text, "bands": bands, "sectors": secs, "buildError": berr,
		"pdf": s.opts.PDF, "pdfReady": hasPDF, "previewPort": s.previewPort,
	})
}

// sectorPath retrouve le fichier du secteur ; il doit rester dans le topo.
func (s *Server) sectorPath(t *model.Topo, slug string) (*model.Sector, error) {
	sec := t.Sector(slug)
	if sec == nil {
		return nil, errNotFound
	}
	rel, err := filepath.Rel(s.dir, sec.Path)
	if err != nil {
		return nil, ErrEscape
	}
	if _, err := SafeJoin(s.dir, filepath.ToSlash(rel)); err != nil {
		return nil, err
	}
	if ext := strings.ToLower(filepath.Ext(sec.Path)); ext != ".yaml" && ext != ".yml" {
		return nil, fmt.Errorf("%s n'est pas un fichier YAML", sec.Path)
	}
	return sec, nil
}

func (s *Server) mediaURL(abs string) string {
	rel, err := filepath.Rel(s.dir, abs)
	if err != nil || strings.HasPrefix(rel, "..") {
		return ""
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	for i, p := range parts {
		parts[i] = urlEscape(p)
	}
	return "/media/" + strings.Join(parts, "/")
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

func (s *Server) sectorView(t *model.Topo, th *theme.Theme, sec *model.Sector) sectorJSON {
	st, _ := os.Stat(sec.Path)
	v := sectorJSON{Slug: sec.Slug, Name: sec.Name, Description: sec.Description, Photos: []photoJSON{}, Routes: []routeJSON{}, Issues: []string{}}
	if st != nil {
		v.MTime = st.ModTime().UnixNano()
	}
	for _, p := range sec.Photos {
		pj := photoJSON{ID: p.ID, File: p.File, Caption: p.Caption, URL: s.mediaURL(p.Abs), W: p.Width, H: p.Height, Overlay: p.EffOverlay(), TextScale: p.TextScale.Eff(), References: []refJSON{}}
		for _, ref := range p.References {
			pj.References = append(pj.References, refJSON{
				File: ref.File, Label: ref.Label, URL: s.mediaURL(ref.Abs), W: ref.Width, H: ref.Height,
				Opacity: ref.EffOpacity(), Transform: ref.EffTransform(),
			})
		}
		v.Photos = append(v.Photos, pj)
	}
	for i, r := range sec.Routes {
		g := gradeInfo(t, th, r.Grade)
		rj := routeJSON{
			Orig: i, Num: r.Num, Name: r.Name, Grade: r.Grade, Description: r.Description,
			Openers: append([]string{}, r.Openers...), Status: r.Status, Length: r.Length, Pitches: len(r.Pitches),
			Band: g.Band, Color: g.Color, Text: g.Text,
		}
		if l := r.Line; l != nil {
			rj.Line = &lineJSON{Photo: l.Photo, Points: append([][2]float64{}, l.Points...), Belays: append([]int{}, l.Belays...), Label: l.Label, GradePos: l.GradePos,
				Name: l.NameOnLine, NameAt: l.NameAt, NameSide: l.NameSide, NameSize: l.NameSize}
		}
		v.Routes = append(v.Routes, rj)
	}
	base := filepath.Base(sec.Path)
	for _, is := range t.Check() {
		if !is.Warning && strings.HasPrefix(is.Where, base) {
			v.Issues = append(v.Issues, is.Where+" : "+is.Msg)
		}
	}
	return v
}

func (s *Server) handleSectorGet(w http.ResponseWriter, r *http.Request) {
	t, th, err := s.loadTopo()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	sec, err := s.sectorPath(t, r.PathValue("slug"))
	if err != nil {
		apiError(w, 404, "secteur introuvable")
		return
	}
	writeJSON(w, 200, s.sectorView(t, th, sec))
}

type refSaveJSON struct {
	Orig      int       `json:"orig"`
	File      string    `json:"file"`
	Label     string    `json:"label"`
	Opacity   float64   `json:"opacity"`
	Transform []float64 `json:"transform"`
}

type photoSaveJSON struct {
	ID string `json:"id"`
	// Overlay : full | badges | none ; absent = inchangé.
	Overlay *string `json:"overlay"`
	// TextScale : facteurs de taille du texte de la photo ; absent = inchangé.
	TextScale  *model.TextScale `json:"text_scale"`
	References []refSaveJSON    `json:"references"`
}

type saveRequest struct {
	MTime       int64           `json:"mtime,string"`
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Routes      []routeJSON     `json:"routes"`
	Photos      []photoSaveJSON `json:"photos"`
}

// referenceEdits valide les références envoyées par l'éditeur : photo connue,
// fichier image dans le dossier du topo, opacité dans [0,1], calage fini avec
// une échelle > 0.
func (s *Server) referenceEdits(sec *model.Sector, photos []photoSaveJSON) ([]model.PhotoEdit, error) {
	known := map[string]bool{}
	for _, p := range sec.Photos {
		known[p.ID] = true
	}
	var out []model.PhotoEdit
	for _, pj := range photos {
		if !known[pj.ID] {
			return nil, fmt.Errorf("photo %q inconnue", pj.ID)
		}
		pe := model.PhotoEdit{ID: pj.ID}
		if pj.Overlay != nil {
			if !model.ValidOverlay(*pj.Overlay) {
				return nil, fmt.Errorf("photo %q : overlay %q inconnu (full|badges|none)", pj.ID, *pj.Overlay)
			}
			o := *pj.Overlay
			pe.Overlay = &o
		}
		if pj.TextScale != nil {
			if !pj.TextScale.Valid() {
				return nil, fmt.Errorf("photo %q : text_scale hors de [%v, %v]", pj.ID, model.MinTextScale, model.MaxTextScale)
			}
			ts := *pj.TextScale
			pe.TextScale = &ts
		}
		for i, rj := range pj.References {
			where := fmt.Sprintf("photo %q, référence %d", pj.ID, i+1)
			if rj.File == "" || !imageExts[strings.ToLower(filepath.Ext(rj.File))] {
				return nil, fmt.Errorf("%s : fichier image invalide", where)
			}
			abs := filepath.Join(filepath.Dir(sec.Path), filepath.FromSlash(rj.File))
			rel, err := filepath.Rel(s.dir, abs)
			if err != nil {
				return nil, fmt.Errorf("%s : %w", where, ErrEscape)
			}
			if _, err := SafeJoin(s.dir, filepath.ToSlash(rel)); err != nil {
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

func clamp(x float64) float64 {
	if math.IsNaN(x) {
		return 0
	}
	return geom.Clamp01(x)
}

func (s *Server) handleSectorSave(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<20)
	var req saveRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	t, _, err := s.loadTopo()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	sec, err := s.sectorPath(t, r.PathValue("slug"))
	if err != nil {
		apiError(w, 404, "secteur introuvable")
		return
	}
	if req.MTime == 0 {
		apiError(w, 400, "mtime manquant")
		return
	}
	photoIDs := map[string]bool{}
	for _, p := range sec.Photos {
		photoIDs[p.ID] = true
	}
	edit := model.SectorEdit{Name: strings.TrimSpace(req.Name), Description: req.Description}
	for _, rj := range req.Routes {
		switch rj.Status {
		case "", "project", "closed":
		default:
			apiError(w, 400, "voie %q : statut %q inconnu", rj.Num, rj.Status)
			return
		}
		re := model.RouteEdit{Orig: rj.Orig, Route: model.Route{
			Num: strings.TrimSpace(rj.Num), Name: strings.TrimSpace(rj.Name), Grade: strings.TrimSpace(rj.Grade),
			Description: rj.Description, Openers: rj.Openers, Status: rj.Status, Length: rj.Length,
		}}
		if rj.Line != nil {
			if rj.Line.Photo != "" && !photoIDs[rj.Line.Photo] {
				apiError(w, 400, "voie %q : photo %q inconnue", rj.Num, rj.Line.Photo)
				return
			}
			l := &model.Line{Photo: rj.Line.Photo}
			for _, p := range rj.Line.Points {
				l.Points = append(l.Points, [2]float64{clamp(p[0]), clamp(p[1])})
			}
			l.Belays = rj.Line.Belays
			if rj.Line.Label != nil {
				l.Label = &[2]float64{clamp(rj.Line.Label[0]), clamp(rj.Line.Label[1])}
			}
			if rj.Line.GradePos != nil {
				l.GradePos = &[2]float64{clamp(rj.Line.GradePos[0]), clamp(rj.Line.GradePos[1])}
			}
			if !model.ValidNameSide(rj.Line.NameSide) {
				apiError(w, 400, "voie %q : name_side %q inconnu (left|right|on)", rj.Num, rj.Line.NameSide)
				return
			}
			if at := rj.Line.NameAt; at != nil && !(*at > 0 && *at < 1) {
				apiError(w, 400, "voie %q : name_at doit être dans ]0,1[", rj.Num)
				return
			}
			if sz := rj.Line.NameSize; sz != nil && !model.ValidTextScale(*sz) {
				apiError(w, 400, "voie %q : name_size doit être dans [%v, %v]", rj.Num, model.MinTextScale, model.MaxTextScale)
				return
			}
			l.NameOnLine, l.NameAt, l.NameSide, l.NameSize = rj.Line.Name, rj.Line.NameAt, rj.Line.NameSide, rj.Line.NameSize
			re.Line = l
		}
		edit.Routes = append(edit.Routes, re)
	}
	if edit.Photos, err = s.referenceEdits(sec, req.Photos); err != nil {
		apiError(w, 400, "%v", err)
		return
	}
	// contrôle de conflit + écriture : un seul enregistrement à la fois par secteur
	unlock := s.lockSector(sec.Path)
	_, err = model.SaveSector(sec.Path, edit, req.MTime)
	unlock()
	if err != nil {
		if errors.Is(err, model.ErrConflict) {
			apiError(w, 409, "%v : rechargez le secteur pour récupérer ses modifications (vos changements non enregistrés seraient perdus)", err)
			return
		}
		apiError(w, 500, "%v", err)
		return
	}
	s.respondSector(w, sec.Slug)
}

// respondSector recharge le secteur depuis le disque et le renvoie.
func (s *Server) respondSector(w http.ResponseWriter, slug string) {
	t, th, err := s.loadTopo()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	sec, err := s.sectorPath(t, slug)
	if err != nil {
		apiError(w, 500, "secteur introuvable après écriture")
		return
	}
	writeJSON(w, 200, s.sectorView(t, th, sec))
}

const maxUpload = 40 << 20

// handlePhotoUpload reçoit une image : par défaut une photo du secteur (copiée
// dans images/ et ajoutée au YAML) ; avec kind=reference, une image de
// référence copiée dans images/refs/ — le YAML n'est alors pas touché : le
// client l'ajoute à ses modifications et l'écrit avec « Enregistrer ».
func (s *Server) handlePhotoUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+(1<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		apiError(w, 400, "envoi invalide : %v", err)
		return
	}
	defer func() { _ = r.MultipartForm.RemoveAll() }() // fichiers temporaires du formulaire
	t, _, err := s.loadTopo()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	sec, err := s.sectorPath(t, r.PathValue("slug"))
	if err != nil {
		apiError(w, 404, "secteur introuvable")
		return
	}
	isRef := false
	switch r.FormValue("kind") {
	case "", "photo":
	case "reference":
		isRef = true
	default:
		apiError(w, 400, "type d'envoi inconnu")
		return
	}
	mtime, err := strconv.ParseInt(r.FormValue("mtime"), 10, 64)
	if err != nil || mtime == 0 {
		apiError(w, 400, "mtime manquant")
		return
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		apiError(w, 400, "fichier manquant")
		return
	}
	defer func() { _ = f.Close() }() // lecture seule
	data, err := io.ReadAll(io.LimitReader(f, maxUpload+1))
	if err != nil || len(data) > maxUpload {
		apiError(w, 413, "image trop volumineuse (max %d Mo)", maxUpload>>20)
		return
	}
	// Dimensions lues avant tout décodage : plafonds de pixels (bombe de décompression).
	cfg, format, err := imgproc.Probe(bytes.NewReader(data))
	if errors.Is(err, imgproc.ErrTooLarge) {
		apiError(w, 413, "%v", err)
		return
	}
	if err != nil || (format != "jpeg" && format != "png") {
		apiError(w, 400, "format d'image non pris en charge (JPEG ou PNG)")
		return
	}
	ext := ".jpg"
	if format == "png" {
		ext = ".png"
	}
	stem := model.Slugify(strings.TrimSuffix(filepath.Base(hdr.Filename), filepath.Ext(hdr.Filename)))
	if len(stem) > 60 {
		stem = strings.Trim(stem[:60], "-")
	}
	subdir, defStem := "images", "photo"
	if isRef {
		subdir, defStem = "images/refs", "reference"
	}
	if stem == "" {
		stem = defStem
	}
	if _, err := SafeJoin(s.dir, subdir); err != nil {
		apiError(w, 403, "dossier images refusé")
		return
	}
	// Contrôle de la date du secteur, réservation du nom et écriture sont faits
	// sous le verrou du secteur : un seul envoi ou enregistrement à la fois.
	defer s.lockSector(sec.Path)()
	if st, err := os.Stat(sec.Path); err != nil || st.ModTime().UnixNano() != mtime {
		apiError(w, 409, "%v : rechargez le secteur", model.ErrConflict)
		return
	}
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	defer func() { _ = root.Close() }() // aucune écriture en attente
	// Le nom est réservé par création exclusive (O_EXCL) : jamais deux fois le même.
	dstRel, err := safefs.Reserve(root, subdir, stem, ext)
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	if err := safefs.WriteFile(root, dstRel, data, 0o644); err != nil {
		_ = root.Remove(dstRel) // le nom réservé n'a plus d'objet
		apiError(w, 500, "%v", err)
		return
	}
	dst := filepath.Join(s.dir, filepath.FromSlash(dstRel))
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
	if _, err := model.AddPhoto(sec.Path, model.Photo{ID: id, File: filepath.ToSlash(rel), Caption: strings.TrimSpace(r.FormValue("caption"))}, mtime); err != nil {
		_ = root.Remove(dstRel)
		if errors.Is(err, model.ErrConflict) {
			apiError(w, 409, "%v : rechargez le secteur", err)
			return
		}
		apiError(w, 500, "%v", err)
		return
	}
	s.respondSector(w, sec.Slug)
}

// smoothLine est un tracé de la photo affichée : mêmes champs que render.LineInput.
type smoothLine struct {
	Key      string       `json:"key"`
	Points   [][2]float64 `json:"points"`
	Label    *[2]float64  `json:"label"`
	Grade    string       `json:"grade"`
	GradePos *[2]float64  `json:"grade_pos"`
	// Nom écrit le long du tracé : texte (vide : désactivé), centre (fraction de
	// la longueur, 0 : défaut) et côté (left|right|on).
	Name     string  `json:"name"`
	NameAt   float64 `json:"name_at"`
	NameSide string  `json:"name_side"`
	// NameSize : facteur de taille du nom propre à la voie (0 ou absent = 1).
	NameSize float64 `json:"name_size"`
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

type smoothResult struct {
	D        string     `json:"d"`         // chemin SVG, en pixels de l'image
	GradePos [2]float64 `json:"grade_pos"` // centre de la cotation, normalisé
	// Nom le long du tracé : ligne de base (chemin SVG polyligne, en pixels de
	// l'image, dans le sens de lecture) et facteur de taille du texte.
	NamePath  string  `json:"name_path,omitempty"`
	NameScale float64 `json:"name_scale,omitempty"` // relatif au corps de base (facteur × réduction auto)
	// GradeScale, BadgeScale : facteurs effectifs (thème × photo).
	GradeScale float64 `json:"grade_scale"`
	BadgeScale float64 `json:"badge_scale"`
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
func (s *Server) handleSmooth(w http.ResponseWriter, r *http.Request) {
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
		if len(l.Points) > 5000 || len(l.Grade) > 64 {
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
		in[i] = render.LineInput{Points: pts, Label: clampPair(l.Label), Grade: l.Grade, GradePos: clampPair(l.GradePos),
			NameText: strings.TrimSpace(l.Name), NameAt: l.NameAt, NameSide: l.NameSide, NameSize: l.NameSize}
	}
	out := make(map[string]smoothResult, len(in))
	for i, g := range render.Layout(in, req.W/req.H, sc) {
		if g.Segs == nil {
			continue
		}
		res := smoothResult{D: pathData(g.Segs, req.W, req.H), GradePos: [2]float64{g.GradePos.X, g.GradePos.Y},
			GradeScale: g.GradeScale, BadgeScale: g.BadgeScale}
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

func (s *Server) handleGrade(w http.ResponseWriter, r *http.Request) {
	t, th, err := s.loadTopo()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	writeJSON(w, 200, gradeInfo(t, th, r.URL.Query().Get("g")))
}
