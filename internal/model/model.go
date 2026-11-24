// Package model définit les types d'un topo, leur chargement depuis le disque
// (YAML + Markdown + images) et leur validation.
//
// Les structures portent des tags yaml.v3 : un éditeur peut charger un secteur
// (LoadSector), modifier Route.Line puis le réécrire.
package model

import (
	"fmt"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/grade"
)

// Topo est le topo complet (topo.yaml + secteurs).
type Topo struct {
	Title    string `yaml:"title"`
	Subtitle string `yaml:"subtitle,omitempty"`
	Date     string `yaml:"date,omitempty"`
	Lang     string `yaml:"lang,omitempty"`
	Grading  string `yaml:"grading,omitempty"`
	Theme    string `yaml:"theme,omitempty"`
	Cover    string `yaml:"cover,omitempty"`
	// CoverTitle : superposer titre et auteurs sur la couverture (défaut : oui).
	// À désactiver si l\'image de couverture contient déjà son titre.
	CoverTitle *bool      `yaml:"cover_title,omitempty"`
	Panorama   *Panorama  `yaml:"panorama,omitempty"`
	Location   *Location  `yaml:"location,omitempty"`
	Authors    []Credit   `yaml:"authors,omitempty"`
	License    string     `yaml:"license,omitempty"`
	IntroFile  string     `yaml:"intro,omitempty"`
	PDF        PDFOptions `yaml:"pdf,omitempty"`
	Order      []string   `yaml:"sectors,omitempty"`

	// Champs résolus au chargement.
	Dir   string `yaml:"-"`
	Slug  string `yaml:"-"`
	Intro string `yaml:"-"` // Markdown de intro.md
	// CoverAbs : chemin absolu (confiné au topo) de la couverture, vide sans cover.
	CoverAbs string       `yaml:"-"`
	System   grade.System `yaml:"-"`
	Sectors  []*Sector    `yaml:"-"`
}

// Panorama est l'image d'ensemble.
type Panorama struct {
	Image   string `yaml:"image"`
	Caption string `yaml:"caption,omitempty"`

	Abs string `yaml:"-"` // chemin absolu, confiné au topo
}

// Location : coordonnées du site (lien OpenStreetMap).
type Location struct {
	Lat float64 `yaml:"lat"`
	Lon float64 `yaml:"lon"`
}

// Credit : un rôle et ses auteurs.
type Credit struct {
	Role  string   `yaml:"role"`
	Names []string `yaml:"names"`
}

// PDFOptions : format du PDF.
type PDFOptions struct {
	Paper       string `yaml:"paper,omitempty"`       // a4 | a5
	Orientation string `yaml:"orientation,omitempty"` // landscape | portrait
}

// Sector est un secteur (sectors/<slug>.yaml).
type Sector struct {
	Name          string         `yaml:"name"`
	Description   string         `yaml:"description,omitempty"`
	Approach      string         `yaml:"approach,omitempty"`
	Orientation   string         `yaml:"orientation,omitempty"`
	Photos        []Photo        `yaml:"photos,omitempty"`
	Illustrations []Illustration `yaml:"illustrations,omitempty"`
	Routes        []*Route       `yaml:"routes"`

	// Champs résolus.
	Slug string `yaml:"-"`
	Path string `yaml:"-"` // chemin absolu du fichier YAML
}

// Photo d'un secteur sur laquelle on trace les voies.
type Photo struct {
	ID      string `yaml:"id"`
	File    string `yaml:"file"` // relatif au fichier du secteur
	Caption string `yaml:"caption,omitempty"`
	Credit  string `yaml:"credit,omitempty"`
	NoTitle bool   `yaml:"no_title,omitempty"` // la photo contient déjà son titre
	// Overlay : ce que le PDF et le site dessinent sur la photo (full | badges
	// | none ; vide = full). Pour les photos qui portent déjà des tracés peints.
	Overlay string `yaml:"overlay,omitempty"`
	// TextScale : facteurs de taille du texte écrit sur les tracés de cette
	// photo (cotations, noms, pastilles), multipliés par ceux du thème. Nil = 1.
	TextScale *TextScale `yaml:"text_scale,omitempty"`
	// References : images de calque (tracés d'un autre ouvreur…), réservées à
	// l'éditeur. Jamais utilisées par le PDF ni par le site.
	References []Reference `yaml:"references,omitempty"`

	Abs    string `yaml:"-"` // chemin absolu
	Width  int    `yaml:"-"`
	Height int    `yaml:"-"`
}

// Valeurs de Photo.Overlay.
const (
	OverlayFull   = "full"
	OverlayBadges = "badges"
	OverlayNone   = "none"
)

// ValidOverlay indique si o est une valeur d'overlay acceptable (vide = full).
func ValidOverlay(o string) bool {
	switch o {
	case "", OverlayFull, OverlayBadges, OverlayNone:
		return true
	}
	return false
}

// EffOverlay renvoie l'overlay effectif (full si vide).
func (p Photo) EffOverlay() string {
	if p.Overlay == "" {
		return OverlayFull
	}
	return p.Overlay
}

// Valeurs par défaut d'une référence.
const DefaultReferenceOpacity = 0.5

// Reference est une image de calque superposée à une photo dans l'éditeur.
//
// Transform = [dx, dy, échelle, rotation°] : dx et dy en fraction de la largeur
// et de la hauteur de la photo (coin haut-gauche de la référence), échelle
// relative à « la référence ajustée à la largeur de la photo », rotation en
// degrés (sens horaire) autour du centre de la référence. Absent = identité.
type Reference struct {
	File      string    `yaml:"file"` // relatif au fichier du secteur
	Label     string    `yaml:"label,omitempty"`
	Opacity   *float64  `yaml:"opacity,omitempty"` // 0..1, défaut 0,5
	Transform []float64 `yaml:"transform,omitempty"`

	Abs    string `yaml:"-"`
	Width  int    `yaml:"-"`
	Height int    `yaml:"-"`
}

// IdentityTransform est le calage par défaut d'une référence.
var IdentityTransform = [4]float64{0, 0, 1, 0}

// EffOpacity renvoie l'opacité effective (défaut 0,5).
func (r Reference) EffOpacity() float64 {
	if r.Opacity == nil {
		return DefaultReferenceOpacity
	}
	return *r.Opacity
}

// EffTransform renvoie le calage effectif (identité si absent ou mal formé).
func (r Reference) EffTransform() [4]float64 {
	if len(r.Transform) != 4 {
		return IdentityTransform
	}
	return [4]float64{r.Transform[0], r.Transform[1], r.Transform[2], r.Transform[3]}
}

// Aspect renvoie largeur/hauteur (1 si inconnu).
func (p Photo) Aspect() float64 {
	if p.Width == 0 || p.Height == 0 {
		return 1
	}
	return float64(p.Width) / float64(p.Height)
}

// Illustration décorative.
type Illustration struct {
	File    string `yaml:"file"`
	Caption string `yaml:"caption,omitempty"`
	Credit  string `yaml:"credit,omitempty"`

	Abs    string `yaml:"-"`
	Width  int    `yaml:"-"`
	Height int    `yaml:"-"`
}

// Route est une voie.
type Route struct {
	Num         string   `yaml:"num"`
	Name        string   `yaml:"name"`
	Grade       string   `yaml:"grade,omitempty"`
	Description string   `yaml:"description,omitempty"`
	Openers     []string `yaml:"openers,omitempty"`
	Status      string   `yaml:"status,omitempty"` // project | closed
	Length      int      `yaml:"length,omitempty"`
	Pitches     []Pitch  `yaml:"pitches,omitempty"`
	Line        *Line    `yaml:"line,omitempty"`

	Parsed grade.Grade `yaml:"-"`
}

// Pitch : une longueur d'une grande voie.
type Pitch struct {
	Grade  string `yaml:"grade"`
	Length int    `yaml:"length,omitempty"`
}

// Line est le tracé d'une voie sur une photo, en coordonnées normalisées
// (origine en haut à gauche), du pied au sommet.
type Line struct {
	Photo  string       `yaml:"photo,omitempty"`
	Points [][2]float64 `yaml:"points"`
	// Belays : relais intermédiaires (indices de points). Le dernier point est
	// toujours un relais, dont Top donne le type.
	Belays []Belay `yaml:"belays,omitempty"`
	// Nodes : poignées imposées de certains points (voir Node). Un point sans
	// entrée est un nœud auto : tangente calculée sur les positions voisines.
	Nodes []Node      `yaml:"nodes,omitempty"`
	Top   string      `yaml:"top,omitempty"`
	Label *[2]float64 `yaml:"label,omitempty"`
	// GradePos place la cotation écrite sur le tracé ; par défaut au milieu du tracé.
	GradePos *[2]float64 `yaml:"grade_pos,omitempty"`
	// NameOnLine écrit le nom de la voie le long du tracé (du pied vers le haut).
	NameOnLine bool `yaml:"name,omitempty"`
	// NameAt : centre du texte, en fraction de la longueur du tracé (défaut 0,62).
	NameAt *float64 `yaml:"name_at,omitempty"`
	// NameSide : left (défaut) | right | on — à gauche / à droite du trait, ou dessus.
	NameSide string `yaml:"name_side,omitempty"`
	// NameSize : facteur de taille du nom de cette voie (nil = 1), multiplié par
	// ceux du thème et de la photo.
	NameSize *float64 `yaml:"name_size,omitempty"`
}

// Belay : un relais intermédiaire, au point At du tracé. Type vide : type par
// défaut du thème (belay.default). Dans le YAML : un entier (type par défaut)
// ou { at: 6, type: rappel }.
type Belay struct {
	At   int    `json:"at"`
	Type string `json:"type"`
}

// UnmarshalYAML accepte un entier ou un dictionnaire { at, type }.
func (b *Belay) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind == yaml.ScalarNode {
		var at int
		if err := n.Decode(&at); err != nil {
			return fmt.Errorf("ligne %d : relais attendu (entier ou { at, type }) : %w", n.Line, err)
		}
		*b = Belay{At: at}
		return nil
	}
	var full struct {
		At   *int   `yaml:"at"`
		Type string `yaml:"type"`
	}
	if err := n.Decode(&full); err != nil {
		return err
	}
	if full.At == nil {
		return fmt.Errorf("ligne %d : relais sans « at »", n.Line)
	}
	*b = Belay{At: *full.At, Type: full.Type}
	return nil
}

// MarshalYAML écrit un entier quand le type est vide, sinon { at, type } en
// style flux.
func (b Belay) MarshalYAML() (any, error) {
	if b.Type == "" {
		return b.At, nil
	}
	return beNode(b), nil
}

func beNode(b Belay) *yaml.Node {
	return &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle, Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "at"}, {Kind: yaml.ScalarNode, Tag: "!!int", Value: fmt.Sprint(b.At)},
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "type"}, {Kind: yaml.ScalarNode, Tag: "!!str", Value: b.Type},
	}}
}

// Types de nœud (Node.Type). Un nœud auto n'a pas d'entrée : « auto » n'est pas
// une valeur écrite.
const (
	NodeSmooth    = "smooth"    // poignées alignées, longueurs libres
	NodeSymmetric = "symmetric" // alignées et de même longueur
	NodeCorner    = "corner"    // poignées indépendantes
)

// NodeTypes liste les types de nœud valides.
func NodeTypes() []string { return []string{NodeSmooth, NodeSymmetric, NodeCorner} }

// ValidNodeType indique si t est un type de nœud valide.
func ValidNodeType(t string) bool { return t == NodeSmooth || t == NodeSymmetric || t == NodeCorner }

// Node : nœud à poignées au point At (indice dans Points) du tracé. In et Out
// sont des décalages RELATIFS au point, en coordonnées normalisées (x fraction
// de la largeur, y fraction de la hauteur) ; In côté point précédent, Out côté
// point suivant. Nil = poignée absente. Pour smooth/symmetric, les poignées
// d'un nœud intérieur sont obligatoires ; au premier point seul Out sert, au
// dernier seul In (l'autre est toléré, ignoré au rendu, mais conservé). Pour
// corner elles sont facultatives : absente = point de contrôle confondu avec le
// nœud. YAML : { at: 1, type: smooth, in: [0.01, 0.08], out: [-0.01, -0.10] }.
type Node struct {
	At   int         `json:"at"`
	Type string      `json:"type"`
	In   *[2]float64 `json:"in"`
	Out  *[2]float64 `json:"out"`
}

// UnmarshalYAML lit { at, type, in, out } de façon stricte : « at » est
// obligatoire, toute autre clé est refusée.
func (nd *Node) UnmarshalYAML(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return fmt.Errorf("ligne %d : nœud attendu ({ at, type, in, out })", n.Line)
	}
	var full struct {
		At   *int        `yaml:"at"`
		Type string      `yaml:"type"`
		In   *[2]float64 `yaml:"in"`
		Out  *[2]float64 `yaml:"out"`
	}
	if err := strictDecode(n, &full); err != nil {
		return fmt.Errorf("ligne %d : nœud : %w", n.Line, err)
	}
	if full.At == nil {
		return fmt.Errorf("ligne %d : nœud sans « at »", n.Line)
	}
	*nd = Node{At: *full.At, Type: full.Type, In: full.In, Out: full.Out}
	return nil
}

// strictDecode décode n dans v en refusant les clés inconnues.
func strictDecode(n *yaml.Node, v any) error {
	b, err := yaml.Marshal(n)
	if err != nil {
		return err
	}
	return strictUnmarshal(b, v)
}

// MarshalYAML écrit le nœud en style flux, poignées à 4 décimales.
func (nd Node) MarshalYAML() (any, error) { return nodeNode(nd), nil }

func nodeNode(nd Node) *yaml.Node {
	m := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle, Content: []*yaml.Node{
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "at"}, {Kind: yaml.ScalarNode, Tag: "!!int", Value: fmt.Sprint(nd.At)},
		{Kind: yaml.ScalarNode, Tag: "!!str", Value: "type"}, {Kind: yaml.ScalarNode, Tag: "!!str", Value: nd.Type},
	}}
	for _, h := range []struct {
		k string
		v *[2]float64
	}{{"in", nd.In}, {"out", nd.Out}} {
		if h.v != nil {
			m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: h.k}, pairNode(*h.v))
		}
	}
	return m
}

// EffNameSize renvoie le facteur de taille du nom (1 si absent).
func (l *Line) EffNameSize() float64 {
	if l.NameSize == nil {
		return 1
	}
	return *l.NameSize
}

// Valeurs par défaut de l'écriture du nom le long du tracé.
const (
	DefaultNameAt   = 0.62
	DefaultNameSide = "left"
)

// ValidNameSide indique si s est un côté de nom valide (vide = défaut).
func ValidNameSide(s string) bool {
	switch s {
	case "", "left", "right", "on":
		return true
	}
	return false
}

// EffNameAt renvoie la position du nom (défaut DefaultNameAt).
func (l *Line) EffNameAt() float64 {
	if l.NameAt == nil {
		return DefaultNameAt
	}
	return *l.NameAt
}

// EffNameSide renvoie le côté du nom (défaut DefaultNameSide).
func (l *Line) EffNameSide() string {
	if l.NameSide == "" {
		return DefaultNameSide
	}
	return l.NameSide
}

// ShowCoverTitle indique si le titre doit être superposé à la couverture.
func (t *Topo) ShowCoverTitle() bool { return t.CoverTitle == nil || *t.CoverTitle }

// IsProject indique une voie en projet.
func (r *Route) IsProject() bool { return r.Status == "project" }

// Sector renvoie le secteur de ce nom ou de ce slug.
func (t *Topo) Sector(key string) *Sector {
	for _, s := range t.Sectors {
		if s.Slug == key || s.Name == key {
			return s
		}
	}
	return nil
}

// Photo renvoie la photo d'identifiant id.
func (s *Sector) Photo(id string) *Photo {
	for i := range s.Photos {
		if s.Photos[i].ID == id {
			return &s.Photos[i]
		}
	}
	return nil
}

// NumRoutes renvoie le nombre de voies.
func (s *Sector) NumRoutes() int { return len(s.Routes) }

// Histogram compte les voies par bande, dans l'ordre des bandes du système puis "?".
func (t *Topo) Histogram(s *Sector) []BandCount {
	counts := map[string]int{}
	for _, r := range s.Routes {
		counts[r.Parsed.Band]++
	}
	var out []BandCount
	for _, b := range append(t.System.Bands(), grade.Unknown) {
		out = append(out, BandCount{Band: b, Count: counts[b]})
	}
	return out
}

// BandCount : nombre de voies d'une bande.
type BandCount struct {
	Band  string
	Count int
}

// Openers liste tous les ouvreurs, triés par nombre de voies décroissant puis nom.
func (t *Topo) Openers() []string {
	counts := map[string]int{}
	for _, s := range t.Sectors {
		for _, r := range s.Routes {
			for _, o := range r.Openers {
				counts[o]++
			}
		}
	}
	var names []string
	for n := range counts {
		names = append(names, n)
	}
	sortStrings(names, func(a, b string) bool {
		if counts[a] != counts[b] {
			return counts[a] > counts[b]
		}
		return a < b
	})
	return names
}
