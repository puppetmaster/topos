package editor

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/puppetmaster/topos/internal/belay"
	"github.com/puppetmaster/topos/internal/grade"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/theme"
)

// Page « Apparence » : couleurs, tailles de texte et polices du thème. La page
// montre le thème effectif (thème embarqué + thème du topo) et n'écrit que dans
// un thème local du topo (<topo>/theme/theme.yaml), jamais dans le thème
// embarqué ni hors du topo. Lecture : GET /api/theme ; écriture : POST /api/theme
// (JSON, surcharges seulement, null = retirer la surcharge).

type themeBandJSON struct {
	BG       string `json:"bg"`
	Text     string `json:"text"` // couleur effective du texte
	Explicit bool   `json:"explicit_text"`
}

type themeValues struct {
	Fonts  theme.Fonts              `json:"fonts"`
	Colors map[string]string        `json:"colors"`
	Bands  map[string]themeBandJSON `json:"bands"`
	Text   theme.Text               `json:"text"`
	Belay  theme.Belay              `json:"belay"`
	// Routes : disposition de la liste des voies (valeur effective, jamais vide).
	Routes theme.Routes `json:"routes"`
	// Pitches : étiquettes L1, L2… affichées (valeur effective, jamais nulle).
	Pitches themePitches `json:"pitches"`
	// PDF : allure du PDF (valeurs effectives).
	PDF theme.PDFStyle `json:"pdf"`
	// Lines : style des tracés (épaisseur, trait, liseré).
	Lines model.LineStyle `json:"lines"`
}

type themePitches struct {
	Labels bool `json:"labels"`
}

func valuesOf(th *theme.Theme, bands []string) themeValues {
	c := th.Colors
	v := themeValues{
		Fonts: th.Fonts, Text: th.Text, Belay: theme.Belay{Default: th.BelayDefault()}, Routes: theme.Routes{Layout: th.RouteLayout()}, Pitches: themePitches{Labels: th.PitchLabels()}, PDF: th.PDF, Lines: th.Lines, Bands: map[string]themeBandJSON{},
		Colors: map[string]string{"text": c.Text, "muted": c.Muted, "background": c.Background, "accent": c.Accent, "badge": c.Badge},
	}
	for _, b := range bands {
		st := th.StyleOf(b)
		v.Bands[b] = themeBandJSON{BG: st.BG, Text: th.BandText(b), Explicit: st.Text != ""}
	}
	return v
}

type bandSample struct {
	Key    string `json:"key"`
	Sample string `json:"sample"` // une cotation de cette bande, pour l'aperçu
}

// bandSamples : bandes du système de cotation (+ « ? ») avec un exemple de cotation.
func bandSamples(sys grade.System) []bandSample {
	out := []bandSample{}
	for _, b := range append(sys.Bands(), grade.Unknown) {
		sample := b
		for _, c := range []string{b + "a+", b + "a", b + "b", b} {
			if g, ok := sys.Parse(c); ok && g.Band == b && !g.IsUnknown() {
				sample = c
				break
			}
		}
		out = append(out, bandSample{b, sample})
	}
	return out
}

type fontFaceJSON struct {
	File   string `json:"file"`
	URL    string `json:"url"`
	Weight int    `json:"weight"`
	Italic bool   `json:"italic"`
}

type fontFamilyJSON struct {
	Family string         `json:"family"`
	Faces  []fontFaceJSON `json:"faces"`
}

// fontFamilies : les polices du thème ; leurs adresses passent par la route du topo (/api/t/<topo>/theme/font/…),
// nom de fichier échappé (l'adresse est posée telle quelle dans url("…") par les pages).
func fontFamilies(th *theme.Theme, key string) []fontFamilyJSON {
	out := []fontFamilyJSON{}
	idx := map[string]int{}
	for _, f := range th.FontFaces() {
		i, ok := idx[f.Family]
		if !ok {
			i = len(out)
			idx[f.Family] = i
			out = append(out, fontFamilyJSON{Family: f.Family, Faces: []fontFaceJSON{}})
		}
		out[i].Faces = append(out[i].Faces, fontFaceJSON{File: f.File, URL: "/api/t/" + url.PathEscape(key) + "/theme/font/" + url.PathEscape(f.File[len("fonts/"):]), Weight: f.Weight, Italic: f.Italic})
	}
	// ordre alphabétique des familles (FontFaces est trié par fichier)
	slices.SortFunc(out, func(a, b fontFamilyJSON) int { return strings.Compare(a.Family, b.Family) })
	return out
}

// themeState lit l'état de la page Apparence depuis le disque.
func (s *scope) themeState() (map[string]any, error) {
	t, th, err := s.loadTopo()
	if err != nil {
		return nil, err
	}
	// valeurs « d'origine » : celles de la base choisie (variante embarquée ou thème par défaut)
	base := th.Base
	if theme.IsVariant(t.Theme) {
		base = t.Theme
	}
	def, err := theme.BaseDefaults(base)
	if err != nil {
		return nil, err
	}
	defer func() { _ = def.Close() }()
	tg := theme.Resolve(s.dir, t.Theme)
	bs := bandSamples(t.System)
	keys := make([]string, 0, len(bs))
	for _, b := range bs {
		keys = append(keys, b.Key)
	}
	over := theme.EmptyOverridden()
	themeMTime := "0"
	if tg.Mode == theme.ModeLocal {
		// surcharges + date du MÊME contenu ; ce doit être le fichier d'où vient le thème
		// effectif (th) : sinon la page montrerait un thème et enverrait la date d'un autre
		var mt int64
		if over, mt, err = theme.ReadOverriddenAt(tg.File); err != nil {
			return nil, err
		}
		if mt != s.v.themeDate() {
			s.invalidateLoad()
			return nil, errThemeMoved
		}
		themeMTime = strconv.FormatInt(mt, 10)
	}
	return map[string]any{
		"mode": tg.Mode, "reason": tg.Reason, "theme": t.Theme, "dir": tg.Rel, "title": t.Title,
		// orientation du PDF du topo : les pages portrait (pdf.portrait) n'agissent qu'en paysage
		"orientation": t.PDF.Orientation,
		"topo_mtime":  strconv.FormatInt(t.MTime, 10), "theme_mtime": themeMTime,
		"effective": valuesOf(th, keys), "defaults": valuesOf(def, keys), "overridden": over,
		"bands": bs, "fonts": fontFamilies(th, s.v.key),
		"limits": map[string]float64{"text_min": model.MinTextScale, "text_max": model.MaxTextScale},
		"belays": belayChoices(),
		// route_layouts : dispositions de la liste des voies (theme.RouteLayouts)
		"route_layouts": theme.RouteLayouts,
		// base : variante de départ du thème local ; variants : variantes embarquées proposées ;
		// pdf_limits : bornes et choix de l'allure du PDF
		"base": base, "variants": theme.Variants(),
		// version_1955 : proposer aussi le topo dans le style « 1955 » (topo.yaml) ; drawings : au moins une falaise dessinée
		"version_1955": t.Version1955, "drawings": t.HasDrawings(),
		"pdf_limits": map[string]any{
			"scale": []float64{theme.MinPDFScale, theme.MaxPDFScale}, "margin": []float64{theme.MinPDFMargin, theme.MaxPDFMargin},
			"corners": []float64{0, theme.MaxPDFCorners}, "illustration_corners": []float64{0, theme.MaxPDFCorners}, "titles": theme.PDFTitleStyles, "footer": theme.PDFFooters,
			"portrait": theme.PDFPortraits,
		},
	}, nil
}

var errThemeMoved = i18n.New("le thème a changé pendant la lecture : réessayez")

// themeStateRetry : themeState, avec quelques essais si le fichier du thème change pendant la lecture.
func (s *scope) themeStateRetry() (map[string]any, error) {
	for range 4 {
		m, err := s.themeState()
		if !errors.Is(err, errThemeMoved) {
			return m, err
		}
	}
	return nil, errThemeMoved
}

// handleThemeGet : GET /api/theme.
func (s *scope) handleThemeGet(w http.ResponseWriter, r *http.Request) {
	m, err := s.themeStateRetry()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	writeJSON(w, 200, m)
}

type themeSaveRequest struct {
	Mode       string               `json:"mode"`
	TopoMTime  int64                `json:"topo_mtime,string"`
	ThemeMTime int64                `json:"theme_mtime,string"`
	Overrides  model.ThemeOverrides `json:"overrides"`
	// Version1955 : réglage de topo.yaml (model.Topo.Version1955) ; absent = inchangé.
	Version1955 *bool `json:"version_1955,omitempty"`
}

// handleThemeSave : POST /api/theme — voir theme.Save.
func (s *scope) handleThemeSave(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var req themeSaveRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		apiError(w, 400, "requête invalide : %v", err)
		return
	}
	if (req.Mode == theme.ModeEmbedded || req.Version1955 != nil) && req.TopoMTime == 0 {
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
	unlock := s.topoLock()
	res, err := saveTheme(s.dir, t.Theme, req)
	unlock()
	s.invalidateLoad()
	if err != nil {
		apiWriteError(w, err, "rechargez la page pour récupérer les modifications (vos changements non enregistrés seraient perdus)")
		return
	}
	m, err := s.themeStateRetry()
	if err != nil {
		apiError(w, 500, "%v", err)
		return
	}
	// dates de NOS écritures, jamais celles d'une version plus récente que le client n'a pas vue
	if res.TopoMTime != 0 {
		m["topo_mtime"] = strconv.FormatInt(res.TopoMTime, 10)
	}
	if res.ThemeMTime != 0 {
		m["theme_mtime"] = strconv.FormatInt(res.ThemeMTime, 10)
	}
	writeJSON(w, 200, m)
}

// saveTheme enregistre les réglages du thème et, si req le donne, celui de topo.yaml. Chaque écriture vérifie la date de
// son fichier. Thème embarqué : theme.Save réécrit lui-même topo.yaml (theme: theme), le réglage vient donc après.
func saveTheme(dir, name string, req themeSaveRequest) (theme.SaveResult, error) {
	save := func() (theme.SaveResult, error) {
		return theme.Save(dir, name, req.Mode, req.Overrides, req.TopoMTime, req.ThemeMTime)
	}
	if req.Version1955 == nil {
		return save()
	}
	if req.Mode == theme.ModeEmbedded {
		res, err := save()
		if err != nil {
			return res, err
		}
		res.TopoMTime, err = model.SaveTopoVersion1955(dir, *req.Version1955, res.TopoMTime)
		return res, err
	}
	mt, err := model.SaveTopoVersion1955(dir, *req.Version1955, req.TopoMTime)
	if err != nil {
		return theme.SaveResult{}, err
	}
	res, err := save()
	res.TopoMTime = mt
	return res, err
}

var fontNameRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}\.(ttf|otf)$`)

// handleThemeFont : GET /api/theme/font/{name} — police du dossier fonts/ du thème
// (embarquée ou du topo), pour les aperçus de la page Apparence. Seules les polices
// reconnues par le thème sont servies, lues par os.Root.
func (s *scope) handleThemeFont(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	if !fontNameRe.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	_, th, err := s.loadTopo()
	if err != nil {
		s.failLoad(w, err)
		return
	}
	known := false
	for _, f := range th.FontFaces() {
		if f.File == "fonts/"+name {
			known = true
		}
	}
	if !known {
		http.NotFound(w, r)
		return
	}
	b, err := th.ReadFile("fonts/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	ct := "font/ttf"
	if name[len(name)-4:] == ".otf" {
		ct = "font/otf"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("ETag", `"`+contentTag(b)+`"`) // déjà reçue (plusieurs centaines de Ko) : 304
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(b))
}

type belayChoice struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// belayChoices : types de relais proposés (ordre canonique), libellés français.
func belayChoices() []belayChoice {
	out := []belayChoice{}
	for _, id := range belay.IDs() {
		out = append(out, belayChoice{id, belay.Label(id, "fr")})
	}
	return out
}
