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
	"path/filepath"
	"strconv"
	"strings"

	"github.com/puppetmaster/topos/internal/geom"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/theme"
)

// ---- JSON ----

type lineJSON struct {
	Photo  string       `json:"photo"`
	Points [][2]float64 `json:"points"`
	Belays []int        `json:"belays"`
	Label  *[2]float64  `json:"label"`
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

type photoJSON struct {
	ID      string `json:"id"`
	File    string `json:"file"`
	Caption string `json:"caption"`
	URL     string `json:"url"`
	W       int    `json:"w"`
	H       int    `json:"h"`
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
	c := th.BandColor(parsed.Band)
	return gradeJSON{Band: parsed.Band, Color: c, Text: theme.TextOn(c)}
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
		c := th.BandColor(b)
		bands = append(bands, bandJSON{b, c, theme.TextOn(c)})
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
		"fonts": th.Fonts, "bands": bands, "sectors": secs, "buildError": berr,
		"pdf": s.opts.PDF, "pdfReady": hasPDF,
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
		v.Photos = append(v.Photos, photoJSON{ID: p.ID, File: p.File, Caption: p.Caption, URL: s.mediaURL(p.Abs), W: p.Width, H: p.Height})
	}
	for i, r := range sec.Routes {
		g := gradeInfo(t, th, r.Grade)
		rj := routeJSON{
			Orig: i, Num: r.Num, Name: r.Name, Grade: r.Grade, Description: r.Description,
			Openers: append([]string{}, r.Openers...), Status: r.Status, Length: r.Length, Pitches: len(r.Pitches),
			Band: g.Band, Color: g.Color, Text: g.Text,
		}
		if l := r.Line; l != nil {
			rj.Line = &lineJSON{Photo: l.Photo, Points: append([][2]float64{}, l.Points...), Belays: append([]int{}, l.Belays...), Label: l.Label}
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

type saveRequest struct {
	MTime       int64       `json:"mtime,string"`
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Routes      []routeJSON `json:"routes"`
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
			re.Line = l
		}
		edit.Routes = append(edit.Routes, re)
	}
	if _, err := model.SaveSector(sec.Path, edit, req.MTime); err != nil {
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

func (s *Server) handlePhotoUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload+(1<<20))
	if err := r.ParseMultipartForm(8 << 20); err != nil {
		apiError(w, 400, "envoi invalide : %v", err)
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
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width == 0 || (format != "jpeg" && format != "png") {
		apiError(w, 400, "format d'image non pris en charge (JPEG ou PNG)")
		return
	}
	ext := ".jpg"
	if format == "png" {
		ext = ".png"
	}
	stem := model.Slugify(strings.TrimSuffix(filepath.Base(hdr.Filename), filepath.Ext(hdr.Filename)))
	if stem == "" {
		stem = "photo"
	}
	imgDir := filepath.Join(s.dir, "images")
	if _, err := SafeJoin(s.dir, "images"); err != nil {
		apiError(w, 403, "dossier images refusé")
		return
	}
	if err := os.MkdirAll(imgDir, 0o755); err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	name := stem + ext
	for n := 2; ; n++ {
		if _, err := os.Stat(filepath.Join(imgDir, name)); os.IsNotExist(err) {
			break
		}
		name = fmt.Sprintf("%s-%d%s", stem, n, ext)
	}
	dst, err := SafeJoin(s.dir, "images/"+name)
	if err != nil {
		apiError(w, 403, "chemin refusé")
		return
	}
	// Vérifie la date du secteur avant d'écrire quoi que ce soit.
	if st, err := os.Stat(sec.Path); err != nil || st.ModTime().UnixNano() != mtime {
		apiError(w, 409, "%v : rechargez le secteur", model.ErrConflict)
		return
	}
	tmp, err := os.CreateTemp(imgDir, ".upload-*.tmp")
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // sans effet après le Rename
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close() // l'erreur d'écriture prime
		apiError(w, 500, "%v", err)
		return
	}
	if err := tmp.Close(); err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	_ = os.Chmod(tmp.Name(), 0o644)
	if err := os.Rename(tmp.Name(), dst); err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	id := stem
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
		_ = os.Remove(dst)
		if errors.Is(err, model.ErrConflict) {
			apiError(w, 409, "%v : rechargez le secteur", err)
			return
		}
		apiError(w, 500, "%v", err)
		return
	}
	s.respondSector(w, sec.Slug)
}

type smoothRequest struct {
	W     float64                 `json:"w"`
	H     float64                 `json:"h"`
	Lines map[string][][2]float64 `json:"lines"`
}

// handleSmooth renvoie, pour chaque tracé, le chemin SVG (coordonnées en pixels
// de l'image) produit par internal/geom : exactement le lissage du PDF et du site.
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
	out := make(map[string]string, len(req.Lines))
	for k, pts := range req.Lines {
		if len(pts) > 5000 {
			apiError(w, 400, "trop de points")
			return
		}
		gp := make([]geom.Point, len(pts))
		for i, p := range pts {
			gp[i] = geom.Point{X: clamp(p[0]), Y: clamp(p[1])}
		}
		out[k] = pathData(geom.SmoothAspect(gp, req.W/req.H), req.W, req.H)
	}
	writeJSON(w, 200, out)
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
