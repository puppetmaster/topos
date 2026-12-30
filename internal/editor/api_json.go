// Échanges JSON de l'API de l'éditeur : formes des secteurs, photos, voies et tracés, réponses et erreurs.

package editor

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"encoding/json"
	"errors"
	"net/http"

	"github.com/puppetmaster/topos/internal/belay"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/store"
	"github.com/puppetmaster/topos/internal/theme"
)

type lineJSON struct {
	Photo string `json:"photo"`
	// From : départ commun (voir model.From) ; les Points sont alors le tracé propre,
	// dont le premier point est recollé sur le relais de la référence à l'enregistrement.
	From   *model.From  `json:"from"`
	Points [][2]float64 `json:"points"`
	// Join : arrivée commune (voir model.Line.Join) ; le dernier point est recollé sur
	// le point de jonction à l'enregistrement.
	Join *model.From `json:"join"`
	// Starts : autres départs (voir model.Start) ; absent : aucun.
	Starts []model.Start `json:"starts,omitempty"`
	// Belays : relais intermédiaires ; type vide = défaut du thème. Top : type du
	// relais final (vide = défaut du thème).
	Belays []model.Belay `json:"belays"`
	// Nodes : nœuds à poignées (voir model.Node) ; les points sans entrée sont
	// auto. Absent ou null à l'enregistrement : nœuds existants conservés tels
	// quels (voir model.SectorEdit) ; [] : tous retirés. La lecture renvoie toujours une liste.
	Nodes []model.Node `json:"nodes"`
	Top   string       `json:"top"`
	Label *[2]float64  `json:"label"`
	// Labels : étiquettes de rappel, fractions de la longueur du tracé (voir model.Line).
	Labels []float64 `json:"labels,omitempty"`
	// GradePos : position imposée de la cotation (nil : placement automatique).
	GradePos *[2]float64 `json:"grade_pos"`
	// PitchPos : positions imposées des étiquettes des longueurs (clé : numéro, 1 = L1).
	PitchPos map[int][2]float64 `json:"pitch_pos,omitempty"`
	// Nom de la voie écrit le long du tracé (voir model.Line).
	Name     bool     `json:"name"`
	NameAt   *float64 `json:"name_at"`
	NameSide string   `json:"name_side"`
	// NameSize : facteur de taille du nom (nil = 1), voir model.Line.
	NameSize *float64 `json:"name_size"`
	// Style : épaisseur, trait et liseré du tracé (absent : ceux de la photo et du thème).
	Style *model.LineStyle `json:"style,omitempty"`
}

type routeJSON struct {
	Orig int `json:"orig"`
	// UID : identifiant caché de la voie (model.Route.ID) ; à l'enregistrement, vide = inchangé.
	UID         string   `json:"uid"`
	Num         string   `json:"num"`
	Name        string   `json:"name"`
	Grade       string   `json:"grade"`
	Description string   `json:"description"`
	Openers     []string `json:"openers"`
	Status      string   `json:"status"`
	Length      int      `json:"length"`
	// Warning : interdiction ou avertissement propre à la voie. À l'enregistrement,
	// absent (ou null) = inchangé, "" = retiré ; la lecture le renvoie toujours.
	// Warned (lecture seule) : la voie porte son propre avertissement (sens interdit ;
	// celui du secteur ou du site n'est pas répété voie par voie).
	Warning *string `json:"warning"`
	Warned  bool    `json:"warned"`
	// Pitches : longueurs (grandes voies). À l'enregistrement, absent = inchangé,
	// liste vide = longueurs retirées.
	Pitches []pitchJSON `json:"pitches"`
	fadeJSON
	Band  string    `json:"band"`
	Color string    `json:"color"`
	Text  string    `json:"text"`
	Line  *lineJSON `json:"line"`
	// Lines : tracés sur les autres photos (voir model.Route.Lines). La lecture renvoie
	// toujours une liste ; à l'enregistrement, absent (ou null) = inchangés, [] = retirés.
	Lines *[]lineJSON `json:"lines"`
	// Choice : voie choisie (model.Choice). La lecture le renvoie (null : voie non choisie) ; à
	// l'enregistrement, absent ou null = inchangé, draws 0 = retirée.
	Choice *model.Choice `json:"choice"`
	// AutoFrame (lecture seule) : cadre automatique du zoom de la fiche (model.ChoiceFrame sans
	// cadre réglé) ; absent sans tracé principal.
	AutoFrame *[4]float64 `json:"auto_frame,omitempty"`
}

// fadeJSON (lecture seule) : couleur et bande du niveau du dessus d'une cotation à cheval sur deux niveaux
// (« 8c+/9a »), absentes sinon : le tracé et le liseré de la pastille passent de l'une à l'autre.
type fadeJSON struct {
	Fade     string `json:"fade,omitempty"`
	FadeBand string `json:"fade_band,omitempty"`
}

// pitchJSON est une longueur d'une grande voie ; Band, Color et Text (lecture
// seule) donnent la couleur de sa cotation.
type pitchJSON struct {
	fadeJSON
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
	// Part : nom du sous-secteur dont la photo est la vue (vide : vue d'ensemble).
	Part string `json:"part"`
	// Zoom : place de la photo dans sa vue d'ensemble (vue découpée), absent sinon.
	Zoom    *model.Zoom `json:"zoom,omitempty"`
	URL     string      `json:"url"`
	W       int         `json:"w"`
	H       int         `json:"h"`
	Overlay string      `json:"overlay"` // full | lines | badges | none ; vide = automatique
	// PDFSide : côté de la photo à côté de sa liste dans le PDF (left | right ; vide = au choix).
	PDFSide string `json:"pdf_side"`
	// TextScale : facteurs de taille du texte de la photo (1 par défaut), à
	// multiplier par ceux du thème (/api/topo : text).
	TextScale model.TextScale `json:"text_scale"`
	// LineStyle : style des tracés de la photo (vide : celui du thème, /api/topo : lines).
	LineStyle  model.LineStyle `json:"line_style"`
	References []refJSON       `json:"references"`
	// Annotations : tracés libres, textes, pictogrammes et zones de la photo.
	Annotations []model.Annotation `json:"annotations"`
	// Schema : le schéma de la photo ; SchemaFrom : le secteur qui porte celui d'une photo partagée (Schema est alors le sien, à montrer seulement).
	Schema     []model.SchemaItem `json:"schema"`
	SchemaFrom *schemaFromJSON    `json:"schema_from,omitempty"`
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
	// Foot : départ du secteur ; SiteParking, SiteFoot (lecture seule) : repères de la carte où le choisir.
	Foot        *locJSON `json:"foot"`
	SiteParking *locJSON `json:"site_parking"`
	SiteFoot    *locJSON `json:"site_foot"`
	PDFLayout   string   `json:"pdf_layout"`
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
	// Abbr : abréviation du secteur (vide : initiale de son nom, Short) ; Borders : voies de
	// secteurs voisins tracées ici ; Neighbors : les autres secteurs du site et leurs voies.
	Abbr      string         `json:"abbr"`
	Short     string         `json:"short"`
	Borders   []borderJSON   `json:"borders"`
	Neighbors []neighborJSON `json:"neighbors"`
	Issues    []string       `json:"issues"`
	// ChoiceZone (lecture seule) : partie nette du gros plan d'une fiche de voie choisie, en mm (largeur, hauteur),
	// pour une demi-page et pour une page entière (model.Topo.ChoiceZone). Le cadre du zoom y a les proportions
	// de la zone imprimée. HalfBox, FullBox : la boîte entière du gros plan (largeur, hauteur, retraits gauche, haut
	// et bas de la partie nette, en mm : model.Topo.ChoiceBox), pour dessiner sur la photo ce que la fiche imprime.
	ChoiceZone *struct {
		Half    [2]float64 `json:"half"`
		Full    [2]float64 `json:"full"`
		HalfBox [5]float64 `json:"half_box"`
		FullBox [5]float64 `json:"full_box"`
	} `json:"choice_zone,omitempty"`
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

// borderJSON : voie d'un secteur voisin tracée dans ce secteur (model.Border). En lecture, Num (numéro
// préfixé, écrit dans la pastille), Name, Grade, Band, Color, Text et SectorName décrivent la voie d'origine
// (vides si elle n'existe plus). À l'enregistrement, seuls Sector, Route et Line comptent.
type borderJSON struct {
	fadeJSON
	Sector     string    `json:"sector"`
	Route      string    `json:"route"`
	Line       *lineJSON `json:"line"`
	Num        string    `json:"num,omitempty"`
	Name       string    `json:"name,omitempty"`
	Grade      string    `json:"grade,omitempty"`
	Band       string    `json:"band,omitempty"`
	Color      string    `json:"color,omitempty"`
	Text       string    `json:"text,omitempty"`
	SectorName string    `json:"sector_name,omitempty"`
}

// neighborJSON : un autre secteur du site et ses voies, pour choisir une voie voisine.
type neighborJSON struct {
	Slug   string              `json:"slug"`
	Name   string              `json:"name"`
	Short  string              `json:"short"`
	Routes []neighborRouteJSON `json:"routes"`
}

type neighborRouteJSON struct {
	Num   string `json:"num"`
	Name  string `json:"name"`
	Grade string `json:"grade"`
	Color string `json:"color"`
	Text  string `json:"text"`
}

type pdfPageJSON struct {
	Paper       string `json:"paper"`       // a4 (défaut) | a5
	Orientation string `json:"orientation"` // portrait (défaut) | landscape
}

type gradeJSON struct {
	fadeJSON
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

// apiError : réponse d'erreur, le message traduit dans la langue de la requête
// (format : clé du catalogue ; les erreurs en argument sont traduites aussi).
func apiError(w http.ResponseWriter, code int, format string, a ...any) {
	writeJSON(w, code, map[string]string{"error": scrubPaths(i18n.T(i18n.WriterLang(w), format, a...))})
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
	var f fadeJSON
	if parsed.BandTo != "" {
		f = fadeJSON{th.BandColor(parsed.BandTo), parsed.BandTo}
	}
	return gradeJSON{fadeJSON: f, Band: parsed.Band, Color: th.BandColor(parsed.Band), Text: th.BandText(parsed.Band), Valid: ok, Rank: parsed.Rank}
}

// maxExtraLines : plafond des tracés d'une voie sur les autres photos.
const maxExtraLines = 32

// lineToJSON : un tracé pour la réponse JSON.
func lineToJSON(l *model.Line) *lineJSON {
	var starts []model.Start
	for _, s := range l.Starts {
		starts = append(starts, model.Start{At: s.At, Points: append([][2]float64{}, s.Points...)})
	}
	return &lineJSON{Photo: l.Photo, From: l.From, Join: l.Join, Points: append([][2]float64{}, l.Points...), Starts: starts, Belays: append([]model.Belay{}, l.Belays...), Nodes: append([]model.Node{}, l.Nodes...), Top: l.Top, Label: l.Label, Labels: append([]float64(nil), l.Labels...), GradePos: l.GradePos, PitchPos: l.PitchPos,
		Name: l.NameOnLine, NameAt: l.NameAt, NameSide: l.NameSide, NameSize: l.NameSize, Style: l.Style}
}

// lineFromJSON vérifie un tracé reçu de la voie num et le convertit (points ramenés dans [0,1]).
func lineFromJSON(num string, lj *lineJSON, photoIDs map[string]bool) (*model.Line, error) {
	if lj.Photo != "" && !photoIDs[lj.Photo] {
		return nil, badReqf("voie %q : photo %q inconnue ou retirée (retirez d'abord son tracé)", num, lj.Photo)
	}
	l := &model.Line{Photo: lj.Photo}
	if f := lj.From; f != nil {
		belayOK := f.Belay >= 1 && f.Belay <= model.MaxPitches && f.Point == 0
		pointOK := f.Point >= 1 && f.Point <= 100000 && f.Belay == 0
		if f.Route == "" || len(f.Route) > 64 || (!belayOK && !pointOK) {
			return nil, badReqf("voie %q : départ commun invalide (voie de référence, et relais ou point ≥ 1 attendus)", num)
		}
		if f.Route == num {
			return nil, badReqf("voie %q : une voie ne peut pas partir de son propre tracé", num)
		}
		l.From = &model.From{Route: f.Route, Belay: f.Belay, Point: f.Point}
	}
	if f := lj.Join; f != nil {
		belayOK := f.Belay >= 1 && f.Belay <= model.MaxPitches && f.Point == 0
		pointOK := f.Point >= 1 && f.Point <= 100000 && f.Belay == 0
		if f.Route == "" || len(f.Route) > 64 || (!belayOK && !pointOK) {
			return nil, badReqf("voie %q : arrivée commune invalide (voie de référence, et relais ou point ≥ 1 attendus)", num)
		}
		if f.Route == num {
			return nil, badReqf("voie %q : une voie ne peut pas se rejoindre elle-même", num)
		}
		l.Join = &model.From{Route: f.Route, Belay: f.Belay, Point: f.Point}
	}
	for _, p := range lj.Points {
		l.Points = append(l.Points, [2]float64{clamp(p[0]), clamp(p[1])})
	}
	if len(lj.Starts) > model.MaxStarts {
		return nil, badReqf("voie %q : %d autres départs, %d au plus", num, len(lj.Starts), model.MaxStarts)
	}
	for i, s := range lj.Starts {
		if s.At < 1 || s.At >= len(lj.Points) || len(s.Points) == 0 || len(s.Points) > 5000 {
			return nil, badReqf("voie %q : autre départ %d invalide (jonction sur un point du tracé, 1 point au moins)", num, i+1)
		}
		st := model.Start{At: s.At}
		for _, p := range s.Points {
			st.Points = append(st.Points, [2]float64{clamp(p[0]), clamp(p[1])})
		}
		l.Starts = append(l.Starts, st)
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
				return nil, badReqf("voie %q : %s", num, is.Err)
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
	if len(lj.Labels) > model.MaxLabels {
		return nil, badReqf("voie %q : %d étiquettes de rappel au plus", num, model.MaxLabels)
	}
	for _, f := range lj.Labels {
		if !(f > 0 && f < 1) {
			return nil, badReqf("voie %q : étiquette de rappel hors du tracé (%v)", num, f)
		}
		l.Labels = append(l.Labels, model.Round2(f))
	}
	if len(lj.PitchPos) > model.MaxPitches {
		return nil, badReqf("voie %q : trop de positions d'étiquettes de longueurs", num)
	}
	for n, p := range lj.PitchPos {
		if n < 1 || n > model.MaxPitches {
			return nil, badReqf("voie %q : pitch_pos : longueur L%d impossible", num, n)
		}
		if l.PitchPos == nil {
			l.PitchPos = map[int][2]float64{}
		}
		l.PitchPos[n] = [2]float64{clamp(p[0]), clamp(p[1])}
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
	if st := lj.Style; st != nil {
		if err := st.Validate(); err != nil {
			return nil, badReqf("voie %q : style : %v", num, err)
		}
		if n := st.Normalized(); !n.IsZero() {
			l.Style = &n
		}
	}
	return l, nil
}

// schemaFromJSON : le secteur qui porte le schéma d'une photo partagée.
type schemaFromJSON struct {
	Site   string `json:"site"`
	Sector string `json:"sector"`
	Name   string `json:"name"`
}
