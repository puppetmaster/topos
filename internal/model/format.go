package model

import (
	"github.com/puppetmaster/topos/internal/i18n"
	"github.com/puppetmaster/topos/internal/picto"

	"strconv"

	"gopkg.in/yaml.v3"
)

// Version du format des fichiers d'un topo (topo.yaml, site.yaml, secteurs, pages) et
// d'une bibliothèque (library.yaml). Référence complète : docs/format.md.
//
// La clé `format:` se met à la racine de topo.yaml et de library.yaml ; absente, elle
// vaut 1. Les sites et secteurs suivent le fichier racine de leur topo ou de leur
// bibliothèque.
//
// La lecture est stricte : une clé inconnue est une erreur. Un fichier écrit pour un
// format plus récent serait donc refusé par une version de topo plus ancienne avec une
// erreur obscure ; la version le dit clairement (ErrNewerFormat) avant toute lecture.
//
// Quand augmenter FormatVersion : à toute modification qu'une version antérieure de topo
// ne saurait pas lire (clé ou valeur nouvelle, sens changé). Les anciens formats restent
// lus. Il faut alors aussi :
//   - écrire `format: <nouvelle version>` dans topo.yaml ou library.yaml dès qu'un
//     fichier du topo utilise une nouveauté (FormatLine donne la ligne à écrire) ;
//   - décrire le changement dans docs/format.md (« Historique du format »).
//
// Format 2 : couvertures composées (`cover_design:` de topo.yaml et de site.yaml).
// Format 3 : étiquettes de rappel (`labels:` d'un tracé), voies voisines (`borders:`),
// abréviation d'un secteur (`abbr:`) et sous-secteurs (`part:` d'une photo).
// Format 4 : place d'une vue zoomée dans sa vue d'ensemble (`zoom:` d'une photo).
// Format 5 : langues publiées en plus de la langue principale (`langs:` de topo.yaml, voir translate.go).
// Format 6 : adresse du site publié (`url:` de topo.yaml, voir publish.go) et voies choisies (`choice:` d'une voie :
// dégaines, pourquoi, pas clé, conseils, cadre de la fiche ; voir choice.go) et fascicule (`booklet:` de `pdf`).
// Format 7 : arrivée commune d'un tracé (`join:`, un départ variant qui rejoint une voie ; voir from.go).
// Format 8 : nouvelles valeurs des annotations : traits `linkup` et `trait`, panneaux `passage_interdit`, `secours`,
// `bivouac`, `soleil` et dessins du terrain (`sapin`… `grimpeur`), voir AnnotFormat.
// Format 9 : où signaler une erreur (`report:` de topo.yaml, voir report.go), sentier d'approche (`trail:` de site.yaml)
// et départ d'un secteur (`foot:`), voir trail.go.
// Format 10 : forme de la pointe d'un tracé fléché (`head:` d'une annotation et d'un style enregistré), voir AnnotHeads.
// Format 11 : météo du jour sur le site (`weather:` de topo.yaml, voir weather.go).
// Format 12 : schéma d'une photo (`schema:`, dessin au trait de la falaise, voir schema.go) et style `schema`.
// Format 13 : version « 1955 » proposée en plus du style du topo (`version_1955:` de topo.yaml, voir version1955.go).
// Format 14 : affiche d'un site (`poster:` de site.yaml, voir poster.go).
const FormatVersion = 14

// FormatSchema : premier format qui connaît `schema:` (photos).
const FormatSchema = 12

// FormatHead : premier format qui connaît `head:` (annotations).
const FormatHead = 10

// FormatAnnot : premier format qui connaît les traits et pictogrammes ajoutés aux annotations (AnnotFormat).
const FormatAnnot = 8

// annotNew8 : valeurs de `style` et de `picto` qu'une version antérieure au format 8 refuse.
var annotNew8 = map[string]bool{
	StyleLink: true, StylePlain: true,
	picto.Passage: true, picto.Secours: true, picto.Bivouac: true, picto.Soleil: true,
	picto.Sapin: true, picto.Feuillu: true, picto.ArbreMort: true, picto.Buisson: true, picto.Herbe: true, picto.Bloc: true,
	picto.Eboulis: true, picto.Grotte: true, picto.Cairn: true, picto.Echelle: true, picto.Corde: true, picto.Grimpeur: true,
}

// AnnotFormat : format qu'exigent ces annotations (FormatHead si l'une a une pointe choisie, FormatAnnot si l'une
// emploie un trait ou un pictogramme du format 8, 1 sinon).
func AnnotFormat(list []Annotation) int {
	for _, a := range list {
		if a.Head != "" && a.Head != HeadDefault {
			return FormatHead
		}
	}
	for _, a := range list {
		if (a.Kind == AnnotPath && annotNew8[a.Style]) || (a.Kind == AnnotPicto && annotNew8[a.Picto]) {
			return FormatAnnot
		}
	}
	return 1
}

// FormatJoin : premier format qui connaît `join:` (tracés).
const FormatJoin = 7

// FormatZoom : premier format qui connaît `zoom:` (photos).
const FormatZoom = 4

// FormatCoverDesign : premier format qui connaît `cover_design:`.
const FormatCoverDesign = 2

// FormatBorders : premier format qui connaît `labels:`, `borders:`, `abbr:` et `part:` (secteurs).
const FormatBorders = 3

// FormatNeeded : format qu'exige le contenu du secteur (1 s'il n'utilise aucune nouveauté).
func (s *Sector) FormatNeeded() int {
	for i := range s.Photos {
		if len(s.Photos[i].Schema) > 0 {
			return FormatSchema
		}
	}
	for i := range s.Photos {
		if AnnotFormat(s.Photos[i].Annotations) >= FormatHead {
			return FormatHead
		}
	}
	if s.Foot != nil {
		return FormatAccess
	}
	for _, r := range s.Routes {
		if r.ID != "" {
			return FormatRouteID
		}
	}
	for i := range s.Photos {
		if AnnotFormat(s.Photos[i].Annotations) >= FormatAnnot {
			return FormatAnnot
		}
	}
	for _, r := range s.Routes {
		for _, l := range r.AllLines() {
			if l != nil && l.Join != nil {
				return FormatJoin
			}
		}
	}
	for _, r := range s.Routes {
		if r.Choice != nil {
			return FormatChoice
		}
	}
	for i := range s.Photos {
		if s.Photos[i].Zoom != nil {
			return FormatZoom
		}
	}
	if s.Abbr != "" || len(s.Borders) > 0 || s.HasParts() {
		return FormatBorders
	}
	for _, r := range s.Routes {
		for _, l := range r.AllLines() {
			if l != nil && len(l.Labels) > 0 {
				return FormatBorders
			}
		}
	}
	return 1
}

// ErrNewerFormat : fichier d'un format plus récent que FormatVersion (mettre topo à jour).
var ErrNewerFormat = i18n.New("format plus récent que cette version de croquis")

// FormatBase : format des fichiers racine créés par topo. Un topo n'est écrit dans un format plus récent
// que lorsqu'il en utilise une nouveauté (raiseFormat) : les versions plus anciennes de topo lisent tous les
// autres.
const FormatBase = 1

// FormatLine : ligne `format:` des fichiers racine créés par topo.
func FormatLine() string { return "format: " + strconv.Itoa(FormatBase) + "\n" }

// checkFormat lit la clé `format:` de data (fichier racine nommé file) avant la lecture
// stricte : un format plus récent est refusé avec un message clair, une valeur
// impossible aussi. Une erreur de syntaxe est laissée à la lecture stricte.
func checkFormat(file string, data []byte) error {
	var v struct {
		Format yaml.Node `yaml:"format"`
	}
	if yaml.Unmarshal(data, &v) != nil || v.Format.Kind == 0 {
		return nil
	}
	n, err := strconv.Atoi(v.Format.Value)
	if v.Format.Kind != yaml.ScalarNode || err != nil || n < 1 {
		return i18n.Errorf("%s : format %q invalide (entier, 1 ou plus)", file, v.Format.Value)
	}
	if n > FormatVersion {
		return i18n.Errorf("%s est au format %d, plus récent que celui que lit cette version de croquis (format %d) : mettez croquis à jour : %w",
			file, n, FormatVersion, ErrNewerFormat)
	}
	return nil
}

// formatOf : valeur de `format:` à la racine (1 si absente ou illisible).
func formatOf(root *yaml.Node) int {
	if _, n := mapGet(root, "format"); n != nil {
		if v, err := strconv.Atoi(n.Value); err == nil && v >= 1 {
			return v
		}
	}
	return 1
}

// raiseFormat écrit `format: v` en tête de root s'il est absent ou plus ancien (jamais d'abaissement).
func raiseFormat(root *yaml.Node, v int) {
	if formatOf(root) >= v {
		return
	}
	if _, n := mapGet(root, "format"); n != nil { // valeur remplacée sur place : commentaire gardé
		n.Value, n.Tag, n.Kind, n.Style = strconv.Itoa(v), "!!int", yaml.ScalarNode, 0
		return
	}
	key := scalarNode("format", "!!str")
	if len(root.Content) > 0 { // le commentaire d'en-tête du fichier reste en tête
		key.HeadComment, root.Content[0].HeadComment = root.Content[0].HeadComment, ""
	}
	root.Content = append([]*yaml.Node{key, scalarNode(strconv.Itoa(v), "!!int")}, root.Content...)
}

// RaiseFormatFile : raiseFormat dans un fichier racine (topo.yaml ou library.yaml). Rien n'est écrit si son
// format suffit déjà ; renvoie alors 0, sinon la nouvelle date du fichier.
func RaiseFormatFile(path string, v int) (int64, error) {
	doc, mt, err := readDoc(path, 0)
	if err != nil {
		return 0, err
	}
	root := doc.Content[0]
	if formatOf(root) >= v {
		return 0, nil
	}
	raiseFormat(root, v)
	return writeDocValid(path, doc, mt, func([]byte) error { return nil })
}
