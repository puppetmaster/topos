package model

import (
	"math"
	"reflect"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/i18n"
)

// Schéma d'une photo : le dessin au trait de la falaise, à la manière des topos des années 80 (crête, végétation,
// vires, dièdres, surplombs, grottes…). Le style « Old school » (theme.Look.Schema) le montre à la place de la photo,
// dans le PDF et sur le site ; les voies du secteur se tracent dessus. Dessin : internal/schema.

// Types d'élément d'un schéma (SchemaItem.Kind).
const (
	SchemaCrest    = "crest"    // crête, silhouette : trait fin
	SchemaForest   = "forest"   // végétation : zone fermée, lisière ondulée, semis d'étoiles
	SchemaClearing = "clearing" // rocher au milieu de la végétation : zone laissée blanche
	SchemaLine     = "line"     // trait libre du rocher
	SchemaLedge    = "ledge"    // vire : bande hachurée
	SchemaCorner   = "corner"   // dièdre : ligne à barbes
	SchemaOverhang = "overhang" // surplomb : rangée de tirets
	SchemaCave     = "cave"     // grotte, arche : croissant noir et hachures
	SchemaCrack    = "crack"    // fissure : double trait
	SchemaBlock    = "block"    // bloc : contour fermé, face ombrée
	SchemaWord     = "word"     // mot écrit sur le dessin
)

// SchemaKinds liste les types d'élément d'un schéma.
func SchemaKinds() []string {
	return []string{SchemaCrest, SchemaForest, SchemaClearing, SchemaLine, SchemaLedge, SchemaCorner, SchemaOverhang, SchemaCave, SchemaCrack, SchemaBlock, SchemaWord}
}

// SchemaClosed indique une forme fermée (3 points au moins).
func SchemaClosed(kind string) bool {
	return kind == SchemaForest || kind == SchemaClearing || kind == SchemaBlock
}

// schemaFlips indique un symbole qui a deux côtés (SchemaItem.Flip).
func schemaFlips(kind string) bool {
	return kind == SchemaLedge || kind == SchemaCorner || kind == SchemaOverhang || kind == SchemaCave || kind == SchemaBlock
}

// Plafonds d'un schéma.
const (
	MaxSchemaItems  = 500
	MaxSchemaPoints = 400
	MaxSchemaWord   = 60
)

// SchemaItem : un élément du schéma, en coordonnées normalisées de la photo (comme les tracés). Un mot a une position
// (At), un texte, une taille et une rotation facultatives ; les autres une suite de points lissée au rendu. Flip :
// le symbole passe de l'autre côté du trait (barbes d'un dièdre, bande d'une vire, tirets d'un surplomb).
type SchemaItem struct {
	Kind   string       `yaml:"kind" json:"kind"`
	Points [][2]float64 `yaml:"points,omitempty" json:"points,omitempty"`
	Flip   bool         `yaml:"flip,omitempty" json:"flip,omitempty"`
	At     *[2]float64  `yaml:"at,omitempty" json:"at,omitempty"`
	Text   string       `yaml:"text,omitempty" json:"text,omitempty"`
	Size   float64      `yaml:"size,omitempty" json:"size,omitempty"`
	Rotate float64      `yaml:"rotate,omitempty" json:"rotate,omitempty"`
}

// Validate contrôle un élément.
func (it SchemaItem) Validate() error {
	if !slices.Contains(SchemaKinds(), it.Kind) {
		return i18n.Errorf("type %q inconnu (%s)", it.Kind, strings.Join(SchemaKinds(), "|"))
	}
	if it.Kind == SchemaWord {
		if it.At == nil || !coordOK(*it.At) {
			return i18n.Errorf("mot sans position (at)")
		}
		if t := strings.TrimSpace(it.Text); t == "" || len([]rune(t)) > MaxSchemaWord || strings.ContainsAny(t, "\x00\r\n") {
			return i18n.Errorf("mot vide ou trop long (%d caractères au plus)", MaxSchemaWord)
		}
		if it.Size != 0 && !(it.Size >= MinAnnotSize && it.Size <= MaxAnnotSize) {
			return i18n.Errorf("size %v hors de [%v, %v]", it.Size, MinAnnotSize, MaxAnnotSize)
		}
		if math.IsNaN(it.Rotate) || math.Abs(it.Rotate) > MaxAnnotRotate {
			return i18n.Errorf("rotation %v hors de [-%d, %d]", it.Rotate, MaxAnnotRotate, MaxAnnotRotate)
		}
		if len(it.Points) > 0 || it.Flip {
			return i18n.Errorf("un mot n'a ni points ni côté")
		}
		return nil
	}
	if it.At != nil || it.Text != "" || it.Size != 0 || it.Rotate != 0 {
		return i18n.Errorf("position, texte, taille et rotation : mot seulement")
	}
	if it.Flip && !schemaFlips(it.Kind) {
		return i18n.Errorf("%s : pas de côté (flip)", it.Kind)
	}
	least := 2
	if SchemaClosed(it.Kind) {
		least = 3
	}
	if len(it.Points) < least {
		return i18n.Errorf("%s : %d points au moins", it.Kind, least)
	}
	if len(it.Points) > MaxSchemaPoints {
		return i18n.Errorf("trop de points (%d au plus)", MaxSchemaPoints)
	}
	for i, p := range it.Points {
		if !coordOK(p) {
			return i18n.Errorf("point %d hors de la photo", i+1)
		}
	}
	return nil
}

// ValidateSchema contrôle un schéma.
func ValidateSchema(list []SchemaItem) error {
	if len(list) > MaxSchemaItems {
		return i18n.Errorf("schéma : trop d'éléments (%d au plus)", MaxSchemaItems)
	}
	for i, it := range list {
		if err := it.Validate(); err != nil {
			return i18n.Errorf("schéma, élément %d : %w", i+1, err)
		}
	}
	return nil
}

// cleanSchema : forme écrite dans le YAML (coordonnées à 4 décimales, valeurs par défaut omises).
func cleanSchema(list []SchemaItem) []SchemaItem {
	out := make([]SchemaItem, len(list))
	r := func(p [2]float64) [2]float64 { return [2]float64{Round4(p[0]), Round4(p[1])} }
	for i, it := range list {
		c := SchemaItem{Kind: it.Kind, Flip: it.Flip, Text: strings.TrimSpace(it.Text), Size: math.Round(it.Size*100) / 100, Rotate: math.Round(it.Rotate*10) / 10}
		if c.Size == DefaultAnnotSize {
			c.Size = 0
		}
		if it.At != nil {
			p := r(*it.At)
			c.At = &p
		}
		for _, p := range it.Points {
			c.Points = append(c.Points, r(p))
		}
		out[i] = c
	}
	return out
}

var schemaKeyOrder = []string{"kind", "flip", "at", "text", "size", "rotate", "points"}

// schemaNode : un élément sur une ligne, comme un nœud de tracé : un schéma en compte des dizaines.
func schemaNode(it SchemaItem) *yaml.Node {
	m := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
	setStr(m, "kind", it.Kind, false, schemaKeyOrder)
	if it.Flip {
		setScalar(m, "flip", "true", "!!bool", schemaKeyOrder)
	}
	if it.At != nil {
		mapSet(m, "at", pairNode(*it.At), schemaKeyOrder)
	}
	setStr(m, "text", it.Text, true, schemaKeyOrder)
	if it.Size != 0 {
		setScalar(m, "size", fmtNum(it.Size), "!!float", schemaKeyOrder)
	}
	if it.Rotate != 0 {
		setScalar(m, "rotate", fmtNum(it.Rotate), "!!float", schemaKeyOrder)
	}
	if len(it.Points) > 0 {
		seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
		for _, p := range it.Points {
			seq.Content = append(seq.Content, pairNode(p))
		}
		mapSet(m, "points", seq, schemaKeyOrder)
	}
	return m
}

// setSchema écrit la clé schema de m (liste vide : clé retirée ; inchangée : nœud conservé, commentaires compris).
func setSchema(m *yaml.Node, list []SchemaItem) error {
	if err := ValidateSchema(list); err != nil {
		return err
	}
	list = cleanSchema(list)
	if len(list) == 0 {
		mapDel(m, "schema")
		return nil
	}
	if _, cur := mapGet(m, "schema"); cur != nil {
		var old []SchemaItem
		if cur.Decode(&old) == nil && reflect.DeepEqual(cleanSchema(old), list) {
			return nil
		}
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode}
	for _, it := range list {
		seq.Content = append(seq.Content, schemaNode(it))
	}
	mapSet(m, "schema", seq, photoKeyOrder)
	return nil
}

// SchemaRef : le secteur qui porte le schéma d'une photo partagée.
type SchemaRef struct {
	Site, Sector, Name string
	items              []SchemaItem
	annots             []Annotation
}

// EffSchema : le schéma de la photo : le sien, sinon celui d'un autre secteur du topo qui montre la même image
// (une falaise coupée en deux secteurs ne se dessine qu'une fois).
func (p *Photo) EffSchema() []SchemaItem {
	if len(p.Schema) > 0 || p.SchemaFrom == nil {
		return p.Schema
	}
	return p.SchemaFrom.items
}

// SchemaAnnotations : les annotations de la photo qui porte le schéma : ses sentiers font partie du dessin.
func (p *Photo) SchemaAnnotations() []Annotation {
	if len(p.Schema) > 0 || p.SchemaFrom == nil {
		return p.Annotations
	}
	return p.SchemaFrom.annots
}

// shareSchemas relie les photos sans schéma à la première photo du topo qui montre la même image et en a un.
func (t *Topo) shareSchemas() {
	owner := map[string]*SchemaRef{}
	for _, st := range t.Sites {
		for _, s := range st.Sectors {
			for i := range s.Photos {
				if p := &s.Photos[i]; len(p.Schema) > 0 && p.Abs != "" && owner[p.Abs] == nil {
					owner[p.Abs] = &SchemaRef{Site: st.Slug, Sector: s.Slug, Name: s.Name, items: p.Schema, annots: p.Annotations}
				}
			}
		}
	}
	if len(owner) == 0 {
		return
	}
	for _, st := range t.Sites {
		for _, s := range st.Sectors {
			for i := range s.Photos {
				if p := &s.Photos[i]; len(p.Schema) == 0 {
					p.SchemaFrom = owner[p.Abs]
				}
			}
		}
	}
}

func localizedSchema(list []SchemaItem, tx func(string) string) []SchemaItem {
	if list == nil {
		return nil
	}
	out := slices.Clone(list)
	for i := range out {
		if out[i].Text != "" {
			out[i].Text = tx(out[i].Text)
		}
	}
	return out
}
