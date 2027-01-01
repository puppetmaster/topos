package model

import (
	"math"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/i18n"
)

// FormatPoster : premier format qui connaît `poster:` (site.yaml).
const FormatPoster = 14

// Styles d'une affiche.
const (
	PosterPhoto = ""     // la photo en largeur, couleurs des niveaux, polices du topo
	Poster1955  = "1955" // papier jauni, encre noire et rouge, filets : pour un dessin
)

// Poster : affiche d'un site, une page A3 à imprimer (parking, gîte, club) : la falaise et ses secteurs numérotés, leurs
// voies et cotations, les interdictions, l'accès et le code QR du topo en ligne. Sa présence dans site.yaml la demande.
type Poster struct {
	// Image : vue de la falaise, relative au dossier du site ; vide = l'image du panorama.
	Image string `yaml:"image,omitempty" json:"image"`
	// Credit : auteur de l'image, écrit au bas de l'affiche.
	Credit string `yaml:"credit,omitempty" json:"credit"`
	Style  string `yaml:"style,omitempty" json:"style"`
	// Sectors : place de chaque secteur sur l'image (identifiant -> [x, y] en fractions, depuis le coin haut gauche).
	Sectors map[string][2]float64 `yaml:"sectors,omitempty" json:"sectors"`

	Abs string `yaml:"-" json:"-"` // chemin absolu de Image, confiné au topo
}

// posterKeyOrder : ordre des clés de `poster:`.
var posterKeyOrder = []string{"image", "credit", "style", "sectors"}

// Validate : crédit sur une ligne, style connu, positions dans l'image. Une affiche absente est valide.
func (p *Poster) Validate() error {
	if p == nil {
		return nil
	}
	if err := oneLineField("crédit de l'affiche", p.Credit, MaxCaptionLen); err != nil {
		return err
	}
	if p.Style != PosterPhoto && p.Style != Poster1955 {
		return i18n.Errorf("affiche : style %q inconnu (1955, ou rien)", p.Style)
	}
	for slug, at := range p.Sectors {
		if !ValidSlug(slug) {
			return i18n.Errorf("affiche : identifiant de secteur %q invalide", slug)
		}
		for _, v := range at {
			if math.IsNaN(v) || v < 0 || v > 1 {
				return i18n.Errorf("affiche : la place du secteur %q sort de l'image", slug)
			}
		}
	}
	return nil
}

// PosterImage : l'image de l'affiche du site (chemin absolu) : la sienne, sinon celle du panorama ; vide sans aucune.
func (st *Site) PosterImage() string {
	if st.Poster != nil && st.Poster.Abs != "" {
		return st.Poster.Abs
	}
	if st.Panorama != nil {
		return st.Panorama.Abs
	}
	return ""
}

// setPoster écrit `poster:` ; nil : clé retirée. Les secteurs vont dans l'ordre de leur identifiant, sur une ligne chacun.
func setPoster(root *yaml.Node, p *Poster) {
	if p == nil {
		mapDel(root, "poster")
		return
	}
	pm := subMap(root, "poster", siteKeyOrder)
	pm.Style = 0
	setStr(pm, "image", strings.TrimSpace(p.Image), true, posterKeyOrder)
	setStr(pm, "credit", strings.TrimSpace(p.Credit), true, posterKeyOrder)
	setStr(pm, "style", p.Style, true, posterKeyOrder)
	if _, n := mapGet(pm, "style"); n != nil {
		n.Style = yaml.DoubleQuotedStyle // « 1955 » sans guillemets serait un nombre
	}
	slugs := make([]string, 0, len(p.Sectors))
	for s := range p.Sectors {
		slugs = append(slugs, s)
	}
	slices.Sort(slugs)
	if len(slugs) == 0 {
		mapDel(pm, "sectors")
	} else {
		m := &yaml.Node{Kind: yaml.MappingNode}
		for _, s := range slugs {
			at := p.Sectors[s]
			m.Content = append(m.Content, scalarNode(s, "!!str"),
				&yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle, Content: []*yaml.Node{floatNode(math.Round(at[0]*1e4) / 1e4), floatNode(math.Round(at[1]*1e4) / 1e4)}})
		}
		mapSet(pm, "sectors", m, posterKeyOrder)
	}
	if len(pm.Content) == 0 { // affiche demandée sans réglage : `poster: {}`
		pm.Style = yaml.FlowStyle
	}
}

// PosterTopo : le topo de l'affiche du site slug (ForSite, nom de fichier suffixé : « <topo>-<site>-affiche ») ; nil si le
// site n'en demande pas.
func (t *Topo) PosterTopo(slug string) *Topo {
	ts := t.ForSite(slug)
	if ts == nil || ts.Sites[0].Poster == nil {
		return nil
	}
	ts.Slug += "-" + Slugify(i18n.T(t.Lang, "Affiche"))
	return ts
}
