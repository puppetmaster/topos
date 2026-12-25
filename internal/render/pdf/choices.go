// Voies choisies (model.Choice) : fiches détaillées, en chapitre du PDF (après les secteurs de leur
// site) et en fascicule à part (périmètre ScopeChoices, un PDF par site).

package pdf

import (
	"cmp"
	"fmt"
	"slices"

	"github.com/puppetmaster/topos/internal/i18n"
	"github.com/puppetmaster/topos/internal/mdtypst"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
)

// ScopeChoices : fascicule des voies choisies seul (couverture, chapitre, fiches).
const ScopeChoices = "choices"

// ChoiceSheet : la fiche d'une voie choisie. Why, Crux et Tips sont du balisage Typst.
type ChoiceSheet struct {
	// Site : slug du site (topo à plusieurs sites seulement), comme Sector.Site.
	Site string `json:"site,omitempty"`
	// Sector : nom du secteur ; SectorKey : ancre de sa page (« sec-<clé> », voir Sector.Key) ;
	// Orientation et SectorRoutes : rappel du secteur dans la fiche.
	Sector       string `json:"sector"`
	SectorKey    string `json:"sector_key"`
	Orientation  string `json:"orientation"`
	SectorRoutes int    `json:"sector_routes"`
	Route        Route  `json:"route"`
	// Openers : ouvreurs de la voie, en signature sous son nom ; vide : inconnus, rien d'écrit.
	Openers []string `json:"openers"`
	// Draws : 1 à 3 dégaines ; Label : leur nom (« Incontournable ») ; Full : fiche sur une page
	// entière (une demi-page sinon).
	Draws int    `json:"draws"`
	Label string `json:"label"`
	Full  bool   `json:"full"`
	Why   string `json:"why"`
	Crux  string `json:"crux"`
	Tips  string `json:"tips"`
	// Length : longueur en mètres (0 : inconnue) ; Bolts : dégaines de toutes ses longueurs (0 :
	// non renseigné) ; Pitches : nombre de longueurs (grande voie ; 0 sinon).
	Length  int `json:"length,omitempty"`
	Bolts   int `json:"bolts,omitempty"`
	Pitches int `json:"pitches,omitempty"`
	// Zoom : gros plan sur le tracé ; absent sans tracé principal.
	Zoom *Zoom `json:"zoom,omitempty"`
}

// Zoom : la photo du tracé principal, réduite à cette voie, et le cadre du gros plan ([x, y, largeur,
// hauteur] en fractions de la photo, voir model.ChoiceFrame).
type Zoom struct {
	Photo Photo      `json:"photo"`
	Frame [4]float64 `json:"frame"`
}

// BookletTopo : le topo du fascicule des voies choisies du site slug (model.Topo.ForSite, nom de
// fichier suffixé : « <topo>-<site>-voies-choisies ») ; nil si le topo ne demande pas de fascicule
// (pdf.booklet) ou si le site n'a aucune voie choisie. Il se rend avec le périmètre ScopeChoices.
func BookletTopo(t *model.Topo, slug string) *model.Topo {
	if !t.PDF.Booklet {
		return nil
	}
	ts := t.ForSite(slug)
	if ts == nil || !ts.Sites[0].HasChoices() {
		return nil
	}
	ts.Slug += "-" + model.Slugify(i18n.T(t.Lang, "Voies choisies"))
	return ts
}

// choiceLabels : libellés du chapitre et des fiches (data.json : présents seulement s'il y a des fiches).
func choiceLabels(lang string) map[string]string {
	l := render.Labels(map[string]string{
		"choices": i18n.K("Voies choisies"), "choice_sector_col": i18n.K("Secteur"), "choices_intro": i18n.K("Les voies que nous préférons, notées d'une à trois dégaines."),
		"choice_why": i18n.K("Pourquoi on l'aime"), "choice_crux": i18n.K("Le pas clé"), "choice_tips": i18n.K("Conseils"),
		"choice_sector": i18n.K("Dans le secteur"), "choice_route": i18n.K("Voie"), "choice_grade": i18n.K("Cotation"),
		"choice_draws": i18n.K("Dégaines"), "choice_length": i18n.K("Hauteur"), "choice_pitches": i18n.K("longueurs"), "choice_pitches_head": i18n.K("Longueurs"),
		"choice_orientation": i18n.K("Orientation"), "choice_by": i18n.K("ouverte par"), "choice_and": i18n.K("et"), "choice_sheet": i18n.K("Fiche {0} sur {1}"), "choice_sheets": i18n.K("Fiches {0} sur {1}"),
		"choice_see": i18n.K("Voir la page du secteur"),
	}, lang)
	for d := model.MinDraws; d <= model.MaxDraws; d++ {
		l[fmt.Sprintf("draws_%d", d)] = i18n.T(lang, model.ChoiceLabels[d])
	}
	return l
}

// choiceSheets : fiches des voies choisies du secteur s (vide sans voie choisie). prep prépare la
// photo du zoom (même nom que dans les pages du secteur : une seule image dans le PDF).
func choiceSheets(rc *render.Context, st *model.Site, s *model.Sector, key, imgPrefix string, prep func(src, name string) (string, int, int, error)) ([]ChoiceSheet, error) {
	var out []ChoiceSheet
	for _, r := range s.Routes {
		if !r.Chosen() {
			continue
		}
		c := r.Choice
		sh := ChoiceSheet{
			Sector: s.Name, SectorKey: key, Orientation: s.Orientation, SectorRoutes: len(s.Routes),
			Route: pdfRoute(rc, st, s, r), Draws: c.Draws, Label: i18n.T(rc.Topo.Lang, model.ChoiceLabel(c.Draws)),
			Full: c.FullPage(), Why: mdtypst.Blocks(c.Why), Crux: mdtypst.Blocks(c.Crux), Tips: mdtypst.Blocks(c.Tips),
			Length: r.EffLength(), Openers: append([]string{}, r.Openers...),
		}
		if r.MultiPitch() {
			sh.Pitches = len(r.Pitches)
		}
		for _, p := range r.Pitches {
			sh.Bolts += p.Bolts
		}
		if rc.Topo.MultiSite() {
			sh.Site = st.Slug
		}
		z, err := choiceZoom(rc, s, r, imgPrefix, prep)
		if err != nil {
			return nil, err
		}
		sh.Zoom = z
		// une demi-page dont la photo, réduite pour montrer tout le cadre, ne couvrirait pas sa boîte : pleine page
		if z != nil && !sh.Full && z.Photo.Width > 0 && z.Photo.Height > 0 &&
			rc.Topo.ChoiceFill(false, float64(z.Photo.Width)/float64(z.Photo.Height), z.Frame) < model.ChoiceMinFill {
			sh.Full = true
		}
		out = append(out, sh)
	}
	return out, nil
}

// choiceZoom : la photo du tracé principal de r, réduite à son tracé (sans nom le long du tracé,
// trop grand une fois agrandi, ni sous-secteurs), et le cadre du gros plan ; nil sans tracé.
func choiceZoom(rc *render.Context, s *model.Sector, r *model.Route, imgPrefix string, prep func(src, name string) (string, int, int, error)) (*Zoom, error) {
	id, frame, ok := model.ChoiceFrame(s.Routes, r)
	if !ok {
		return nil, nil
	}
	i := slices.IndexFunc(s.Photos, func(p model.Photo) bool { return p.ID == id })
	if i < 0 {
		return nil, nil // photo inconnue : Check le signale
	}
	p := &s.Photos[i]
	f, w, h, err := prep(p.Abs, fmt.Sprintf("%s-%s", imgPrefix, p.ID)+photoMark)
	if err != nil {
		return nil, err
	}
	dp := pdfPhoto(rc, s, p, f, w, h)
	dp.Lines = slices.DeleteFunc(dp.Lines, func(l Line) bool { return l.Num != r.Num || l.Border })
	for j := range dp.Lines {
		dp.Lines[j].NameText, dp.Lines[j].NamePath = "", nil
	}
	dp.Zones, dp.Caption, dp.NoTitle = nil, "", true
	if dp.Overlay == model.OverlayNone || dp.Overlay == model.OverlayBadges {
		dp.Overlay = model.OverlayFull // le gros plan montre le tracé
	}
	return &Zoom{Photo: dp, Frame: frame}, nil
}

// sortChoices : les fiches d'un site, de la plus notée à la moins notée, dans l'ordre du topo à
// égalité ; les pleines pages d'abord (dont les demi-pages passées en pleine page faute de place pour leur zoom), les demi-pages ensuite se suivent deux par deux.
func sortChoices(cs []ChoiceSheet) {
	slices.SortStableFunc(cs, func(a, b ChoiceSheet) int {
		if a.Full != b.Full {
			if a.Full {
				return -1
			}
			return 1
		}
		return cmp.Compare(b.Draws, a.Draws)
	})
}
