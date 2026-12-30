package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/pathlock"
	"github.com/puppetmaster/topos/internal/store"
	"github.com/puppetmaster/topos/internal/store/fsstore"
	"github.com/puppetmaster/topos/internal/store/mount"
)

// sectorLocks : un verrou par fichier secteur, pour que « contrôle de conflit
// + écriture » soit atomique entre requêtes concurrentes.
var sectorLocks pathlock.Set

// LockSector verrouille le fichier secteur path et renvoie la fonction de
// déverrouillage. SaveSector et AddPhoto prennent déjà ce verrou : les
// appelants qui enchaînent plusieurs opérations (envoi d'une photo) l'utilisent
// avec un verrou à eux (voir editor) ou s'en remettent à l'atomicité de chacune.
func LockSector(path string) (unlock func()) {
	return sectorLocks.Lock(path)
}

// ErrConflict : le fichier a été modifié depuis son chargement.
var ErrConflict = store.ErrConflict

// InvalidError : la modification demandée est refusée par la validation (donnée
// saisie incorrecte, résultat qui ne serait plus un topo valide). Son message est
// en français et destiné à l'utilisateur ; l'éditeur le renvoie en 400 (une
// erreur d'entrée-sortie, elle, reste une 500).
type InvalidError struct{ Err error }

func (e *InvalidError) Error() string { return e.Err.Error() }
func (e *InvalidError) Unwrap() error { return e.Err }

// invalid enveloppe err (nil reste nil) dans une InvalidError.
func invalid(err error) error {
	if err == nil {
		return nil
	}
	var ie *InvalidError
	if errors.As(err, &ie) || errors.Is(err, ErrConflict) {
		return err
	}
	return &InvalidError{Err: err}
}

func invalidf(format string, a ...any) error { return &InvalidError{Err: i18n.Errorf(format, a...)} }

// RouteEdit est une voie à écrire. Orig est la position de la voie dans le
// fichier chargé (-1 pour une voie nouvelle) : la voie réutilise alors son
// nœud YAML, ce qui préserve commentaires et champs inconnus (pitches…).
type RouteEdit struct {
	Orig int `json:"orig"`
	Route
	// PitchList : longueurs à écrire (pitches). Nil = ne pas toucher (les
	// longueurs du YAML, commentaires compris, sont conservées) ; liste vide =
	// retirer la clé.
	PitchList *[]PitchEdit `json:"-"`
	// WarningText : nil = ne pas toucher à `warning` (un client qui ignore le
	// champ ne l'efface pas) ; chaîne vide = retirer la clé. Prime sur Route.Warning.
	WarningText *string `json:"-"`
	// LinesSet : Route.Lines est la liste à écrire (vide : clé `lines` retirée). Faux =
	// ne pas toucher aux tracés des autres photos (un client qui les ignore ne les efface pas).
	LinesSet bool `json:"-"`
	// ChoiceSet : Route.Choice est la voie choisie à écrire (nil : clé `choice` retirée). Faux = ne
	// pas y toucher (un client qui l'ignore ne l'efface pas).
	ChoiceSet bool `json:"-"`
}

// PitchEdit est une longueur à écrire. Orig est sa position dans la liste
// chargée (-1 pour une longueur nouvelle) : le nœud YAML est alors réutilisé.
type PitchEdit struct {
	Orig   int    `json:"orig"`
	Grade  string `json:"grade"`
	Length int    `json:"length"`
	// Bolts, Name, Description : voir Pitch (vide ou 0 : clé retirée).
	Bolts       int    `json:"bolts"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Plafonds des longueurs d'une voie.
const (
	MaxPitches     = 100
	MaxPitchLength = 5000 // m
	MaxPitchBolts  = 200  // dégaines par longueur
)

// IllustrationEdit est une illustration à écrire. Orig : position dans la liste
// chargée (-1 pour une nouvelle), le nœud YAML est alors réutilisé.
type IllustrationEdit struct {
	Orig    int    `json:"orig"`
	File    string `json:"file"`
	Caption string `json:"caption"`
	Credit  string `json:"credit"`
	// Place : auto | page | none (vide et auto : clé retirée ; anciennes valeurs converties, voir
	// Illustration.EffPlace). Route : voie après laquelle l'illustration s'insère dans la liste (vide : aucune).
	// Width : largeur voulue en % (IllustrationWidthMin à Max, arrondie) ; 0 : largeur d'une colonne
	// (le défaut), clé retirée.
	// Les anciennes clés size, scale et offset sont toujours retirées : la largeur les remplace.
	Place string  `json:"place"`
	Route string  `json:"route"`
	Width float64 `json:"width"`
	// Side : left | right (vide et right : clé retirée).
	Side string `json:"side"`
}

// SectorEdit est l'état éditable d'un secteur.
type SectorEdit struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Routes      []RouteEdit `json:"routes"`
	// Approach, Orientation, Warning : nil = ne pas toucher ; chaîne vide = retirer la clé.
	Approach    *string `json:"approach,omitempty"`
	Orientation *string `json:"orientation,omitempty"`
	// Foot : départ du secteur, écrit si FootSet (nil : clé retirée).
	Foot    *Location `json:"foot,omitempty"`
	FootSet bool      `json:"-"`
	// PDFLayout : disposition dans le PDF (auto | compact | split) ; nil = ne pas toucher, "" ou auto = retirée.
	PDFLayout *string `json:"pdf_layout,omitempty"`
	// PDFPhotos : mise en page des photos (auto | together | each) ; nil = ne pas toucher, "" ou auto = retirée.
	PDFPhotos *string `json:"pdf_photos,omitempty"`
	// PageBreaks : numéros des voies avant lesquelles la liste change de page ; nil = ne pas
	// toucher, liste vide = clé retirée. Doublons et vides écartés ; l'ordre est gardé.
	PageBreaks *[]string `json:"page_breaks,omitempty"`
	Warning    *string   `json:"warning,omitempty"`
	// Photos : modifications à écrire, par photo. Nil = ne rien toucher ; une
	// photo absente de la liste n'est pas modifiée.
	Photos []PhotoEdit `json:"photos,omitempty"`
	// PhotoOrder : identifiants des photos à garder, dans l'ordre voulu. Nil = ne
	// pas toucher ; une photo absente de la liste est retirée du YAML (jamais son
	// fichier image). Refusé si une voie du résultat trace encore sur une photo retirée.
	PhotoOrder []string `json:"photo_order,omitempty"`
	// Illustrations : liste complète à écrire. Nil = ne pas toucher ; liste vide =
	// retirer la clé. Les fichiers images ne sont jamais supprimés.
	Illustrations *[]IllustrationEdit `json:"illustrations,omitempty"`
	// Abbr : abréviation du secteur ; nil = ne pas toucher, "" = retirée.
	Abbr *string `json:"abbr,omitempty"`
	// Borders : voies de secteurs voisins tracées ici (liste complète) ; nil = ne pas
	// toucher, liste vide = clé retirée.
	Borders *[]Border `json:"borders,omitempty"`
}

// PhotoEdit est l'état éditable des références d'une photo (identifiée par id).
// Les références absentes de la liste sont retirées du YAML (jamais le fichier image).
type PhotoEdit struct {
	ID string `json:"id"`
	// Caption, Credit, NoTitle : nil = ne pas toucher ; vide / faux = clé retirée.
	Caption *string `json:"caption,omitempty"`
	Credit  *string `json:"credit,omitempty"`
	NoTitle *bool   `json:"no_title,omitempty"`
	// Part : nom du sous-secteur ; "" = clé retirée (vue d'ensemble). Nil = ne pas toucher.
	Part *string `json:"part,omitempty"`
	// Overlay : full | lines | badges | none (vide = automatique, clé retirée du YAML).
	// Nil = ne pas toucher.
	Overlay *string `json:"overlay,omitempty"`
	// PDFSide : left | right ; "" = clé retirée (au choix de la mise en page). Nil = ne pas toucher.
	PDFSide *string `json:"pdf_side,omitempty"`
	// TextScale : facteurs de taille du texte de la photo (forme scalaire si les
	// trois sont égaux, clé retirée s'ils valent tous 1). Nil = ne pas toucher.
	TextScale *TextScale `json:"text_scale,omitempty"`
	// LineStyle : style des tracés de la photo (style vide : clé retirée) ; nil = inchangé.
	LineStyle  *LineStyle `json:"line_style,omitempty"`
	References []RefEdit  `json:"references"`
	// Annotations : liste complète à écrire. Nil = ne pas toucher ; liste vide =
	// retirer la clé.
	Annotations *[]Annotation `json:"annotations,omitempty"`
	// Schema : schéma complet à écrire. Nil = ne pas toucher ; vide = retirer la clé.
	Schema *[]SchemaItem `json:"schema,omitempty"`
}

// RefEdit est une référence à écrire. Orig est sa position dans la liste
// chargée (-1 pour une référence nouvelle) : le nœud YAML est alors réutilisé.
type RefEdit struct {
	Orig int `json:"orig"`
	Reference
}

var (
	sectorKeyOrder = []string{"name", "abbr", "warning", "description", "approach", "orientation", "foot", "pdf_layout", "pdf_photos", "page_breaks", "photos", "illustrations", "routes", "borders"}
	borderKeyOrder = []string{"sector", "route", "line"}
	routeKeyOrder  = []string{"id", "num", "name", "grade", "warning", "description", "openers", "status", "length", "pitches", "choice", "line", "lines"}
	lineKeyOrder   = []string{"photo", "from", "points", "join", "starts", "belays", "nodes", "top", "label", "labels", "grade_pos", "pitch_pos", "name", "name_at", "name_side", "name_size", "style"}
	photoKeyOrder  = []string{"id", "file", "caption", "credit", "no_title", "part", "zoom", "overlay", "pdf_side", "text_scale", "line_style", "references", "annotations", "schema"}
	illKeyOrder    = []string{"file", "caption", "credit", "place", "route", "width", "side"}
	pitchKeyOrder  = []string{"grade", "length", "bolts", "name", "description"}
	refKeyOrder    = []string{"file", "label", "opacity", "transform"}
)

// SaveSector réécrit le fichier YAML d'un secteur à partir de e, en éditant
// l'arbre yaml.v3 existant : champs non touchés, ordre des clés et commentaires
// sont conservés. Si modTimeNano != 0, le fichier doit avoir cette date de
// modification (sinon ErrConflict). L'écriture est atomique (fichier temporaire
// + renommage) et l'ancienne version est conservée dans <fichier>.bak.
// Renvoie la nouvelle date de modification (ns).
func SaveSector(path string, e SectorEdit, modTimeNano int64) (int64, error) {
	defer LockSector(path)()
	doc, base, err := readDoc(path, modTimeNano)
	if err != nil {
		return 0, err
	}
	root := doc.Content[0]
	if err := applySector(root, e); err != nil {
		return 0, invalid(err)
	}
	return writeDoc(path, doc, base)
}

// SectorYAML calcule en mémoire le YAML qu'écrirait SaveSector pour e, sans
// contrôle de conflit et sans rien écrire (aperçu d'un brouillon).
func SectorYAML(path string, e SectorEdit) ([]byte, error) {
	doc, _, err := readDoc(path, 0)
	if err != nil {
		return nil, err
	}
	if err := applySector(doc.Content[0], e); err != nil {
		return nil, invalid(err)
	}
	return encodeDoc(doc, func(b []byte) error { return strictUnmarshal(b, &Sector{}) })
}

// AddPhoto ajoute une photo à la liste photos d'un secteur (même principe).
func AddPhoto(path string, p Photo, modTimeNano int64) (int64, error) {
	defer LockSector(path)()
	doc, base, err := readDoc(path, modTimeNano)
	if err != nil {
		return 0, err
	}
	root := doc.Content[0]
	photos := ensureSeq(root, "photos", sectorKeyOrder)
	if len(photos.Content) == 1 {
		// la photo d'un tracé est implicite tant que le secteur n'en a qu'une : on l'écrit avant d'en ajouter une
		if _, id := mapGet(photos.Content[0], "id"); id != nil {
			explicitLinePhoto(root, id.Value)
		}
	}
	m := &yaml.Node{Kind: yaml.MappingNode}
	setStr(m, "id", p.ID, false, photoKeyOrder)
	setStr(m, "file", p.File, false, photoKeyOrder)
	setStr(m, "caption", p.Caption, true, photoKeyOrder)
	setStr(m, "credit", p.Credit, true, photoKeyOrder)
	setStr(m, "part", p.Part, true, photoKeyOrder)
	if p.Zoom != nil {
		mapSet(m, "zoom", zoomNode(p.Zoom), photoKeyOrder)
	}
	if len(p.References) > 0 {
		refs := make([]RefEdit, len(p.References))
		for i, r := range p.References {
			refs[i] = RefEdit{Orig: -1, Reference: r}
		}
		if err := applyReferences(m, refs); err != nil {
			return 0, err
		}
	}
	photos.Content = append(photos.Content, m)
	return writeDoc(path, doc, base)
}

// ReplacePhotoFile fait pointer la photo id vers un autre fichier (relatif au
// fichier du secteur) ; l'identifiant, les légendes, les références et les
// tracés sont conservés. L'ancien fichier image n'est pas touché.
func ReplacePhotoFile(path, id, file string, modTimeNano int64) (int64, error) {
	defer LockSector(path)()
	doc, base, err := readDoc(path, modTimeNano)
	if err != nil {
		return 0, err
	}
	_, seq := mapGet(doc.Content[0], "photos")
	if seq != nil && seq.Kind == yaml.SequenceNode {
		for _, c := range seq.Content {
			if _, v := mapGet(c, "id"); c.Kind == yaml.MappingNode && v != nil && v.Value == id {
				setStr(c, "file", file, false, photoKeyOrder)
				return writeDoc(path, doc, base)
			}
		}
	}
	return 0, i18n.Errorf("photo %q inconnue", id)
}

// ReadFileStable lit path et renvoie son contenu avec la date de modification (ns)
// de CE contenu : la date est lue avant, puis vérifiée après la lecture (même
// fichier, même date, même taille) ; sinon on recommence. Une date qui n'est pas
// celle du contenu renvoyé laisserait un client écraser une version qu'il n'a
// jamais vue : en cas de doute, ErrConflict.
func ReadFileStable(path string) ([]byte, int64, error) {
	return readStable(os.Stat, os.Open, path)
}

// MaxFileSize plafonne la taille d'un fichier texte du topo lu en entier (YAML, introduction,
// pages) : un fichier énorme (dépôt copié, erreur de manipulation) est refusé avant d'occuper
// la mémoire.
const MaxFileSize = 16 << 20

// ErrFileTooLarge : fichier plus gros que MaxFileSize.
var ErrFileTooLarge = i18n.Errorf("fichier trop gros (%d Mio au plus)", MaxFileSize>>20)

// readCapped lit name en entier (ouvert par open), au plus MaxFileSize octets (ErrFileTooLarge au-delà).
func readCapped[F io.ReadCloser](open func(string) (F, error), name string) ([]byte, error) {
	f, err := open(name)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxFileSize {
		return nil, fmt.Errorf("%s : %w", filepath.Base(name), ErrFileTooLarge)
	}
	return b, nil
}

func readStable[F io.ReadCloser](stat func(string) (fs.FileInfo, error), open func(string) (F, error), name string) ([]byte, int64, error) {
	return fsstore.ReadStable(stat, func(n string) ([]byte, error) { return readCapped(open, n) }, name)
}

// TestHook : point d'arrêt des tests (nil hors tests). Appelé avec le nom du
// point : « read:after-stat » (entre la date et la lecture d'un fichier),
// « write:before-commit » (juste avant le renommage d'une écriture),
// « write:after-commit » (juste après).
var TestHook func(point string)

func init() { fsstore.Hook = hook } // lectures et écritures stables : même point d'arrêt

func hook(point string) {
	if h := TestHook; h != nil {
		h(point)
	}
}

// readDoc lit le fichier YAML path ; si modTimeNano != 0 il doit avoir cette date
// (ErrConflict sinon). Renvoie aussi la date de modification du contenu lu : à
// repasser à writeBytes, qui vérifie qu'elle n'a pas changé au moment d'écrire.
func readDoc(path string, modTimeNano int64) (*yaml.Node, int64, error) {
	data, mt, err := ReadFileStable(path)
	if err != nil {
		return nil, 0, err
	}
	if modTimeNano != 0 && mt != modTimeNano {
		return nil, 0, ErrConflict
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, 0, fmt.Errorf("%s : %w", filepath.Base(path), err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, 0, i18n.Errorf("%s : doit être une table YAML", filepath.Base(path))
	}
	return &doc, mt, nil
}

func writeDoc(path string, doc *yaml.Node, base int64) (int64, error) {
	return writeDocValid(path, doc, base, func(b []byte) error { return strictUnmarshal(b, &Sector{}) })
}

// writeDocValid écrit doc (atomiquement, avec .bak) si valid accepte le YAML produit.
// base : date du contenu dont doc est tiré (0 = pas de contrôle), voir writeBytes.
func writeDocValid(path string, doc *yaml.Node, base int64, valid func([]byte) error) (int64, error) {
	b, err := encodeDoc(doc, valid)
	if err != nil {
		return 0, err
	}
	return writeBytes(path, b, base)
}

// encodeDoc sérialise doc ; valid doit accepter le résultat (garde-fou : le
// fichier produit reste un topo ou un secteur valide).
func encodeDoc(doc *yaml.Node, valid func([]byte) error) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	if err := valid(buf.Bytes()); err != nil {
		return nil, invalidf("résultat invalide, rien n'a été écrit : %v", err)
	}
	return buf.Bytes(), nil
}

// writeBytes remplace path par data (atomiquement, sans suivre de lien, avec la
// sauvegarde .bak de la session) et renvoie la nouvelle date de modification ; base :
// date du contenu dont data est tiré (0 : sans contrôle), ErrConflict s'il a changé.
// Règles détaillées : fsstore.FS.Write, qui fait l'écriture.
//
// Espace monté (service hébergé) : l'écriture passe par son Store (base puis miroir,
// date = version), voir store/mount.
func writeBytes(path string, data []byte, base int64) (int64, error) {
	return writeBytesV(path, data, fsstore.VersionOf(base))
}

// writeBytesV : comme writeBytes, avec une version de référence explicite (store.Absent : création
// exclusive).
func writeBytesV(path string, data []byte, base store.Version) (int64, error) {
	if st, rel, ok := mount.Of(path); ok {
		v, err := st.Write(context.Background(), rel, data, base)
		if err != nil {
			return 0, err
		}
		return fsstore.Nano(v), nil
	}
	root, name := fsstore.Split(path)
	v, err := fsstore.New(root).Write(context.Background(), name, data, base)
	if err != nil {
		return 0, err
	}
	return fsstore.Nano(v), nil
}

// setFrom écrit line.from en style flux ({route: "20", belay: 1}) ; clé retirée sans départ commun,
// inchangée (style et commentaires conservés) si la valeur est la même.
func setFrom(ln *yaml.Node, f *From) { setRef(ln, "from", f) }

// setRef écrit sous key (from ou join) un départ ou une arrivée commune, ou retire la clé (f nil).
func setRef(ln *yaml.Node, key string, f *From) {
	if f == nil || f.Route == "" {
		mapDel(ln, key)
		return
	}
	if _, cur := mapGet(ln, key); cur != nil {
		var old From
		if err := cur.Decode(&old); err == nil && old == *f {
			return
		}
	}
	route := scalarNode(f.Route, "!!str")
	route.Style = yaml.DoubleQuotedStyle
	at, n := "belay", f.Belay
	if f.Point != 0 {
		at, n = "point", f.Point
	}
	m := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle, Content: []*yaml.Node{
		scalarNode("route", "!!str"), route,
		scalarNode(at, "!!str"), scalarNode(strconv.Itoa(n), "!!int"),
	}}
	mapSet(ln, key, m, lineKeyOrder)
}

func applySector(root *yaml.Node, e SectorEdit) error {
	// départs communs : le premier point propre est recollé sur le relais de la référence
	rs := make([]*Route, len(e.Routes))
	for i := range e.Routes {
		rs[i] = &e.Routes[i].Route
	}
	AlignFromAll(rs)
	setStr(root, "name", e.Name, false, sectorKeyOrder)
	setStr(root, "description", e.Description, true, sectorKeyOrder)
	if e.Approach != nil {
		setStr(root, "approach", strings.TrimSpace(*e.Approach), true, sectorKeyOrder)
	}
	if e.Orientation != nil {
		setStr(root, "orientation", strings.TrimSpace(*e.Orientation), true, sectorKeyOrder)
	}
	if e.FootSet {
		if e.Foot != nil {
			if err := CheckLocation(e.Foot.Lat, e.Foot.Lon); err != nil {
				return i18n.Errorf("départ du secteur : %w", err)
			}
		}
		setGeo(root, "foot", e.Foot, sectorKeyOrder)
	}
	if e.PDFLayout != nil {
		lay := strings.TrimSpace(*e.PDFLayout)
		if lay == "auto" {
			lay = ""
		}
		if lay != "" && !slices.Contains(SectorLayouts, lay) {
			return i18n.Errorf("disposition PDF %q inconnue", lay)
		}
		setStr(root, "pdf_layout", lay, true, sectorKeyOrder)
	}
	if e.PDFPhotos != nil {
		pp := strings.TrimSpace(*e.PDFPhotos)
		if pp == "auto" {
			pp = ""
		}
		if pp != "" && !slices.Contains(SectorPhotoLayouts, pp) {
			return i18n.Errorf("mise en page des photos %q inconnue", pp)
		}
		setStr(root, "pdf_photos", pp, true, sectorKeyOrder)
	}
	if e.PageBreaks != nil {
		seen := map[string]bool{}
		var uniq []string
		for _, n := range *e.PageBreaks {
			if n = strings.TrimSpace(n); n != "" && !seen[n] {
				seen[n] = true
				uniq = append(uniq, n)
			}
		}
		setStrList(root, "page_breaks", uniq, sectorKeyOrder)
	}
	if e.Warning != nil {
		w := strings.TrimSpace(*e.Warning)
		if err := ValidWarning(w); err != nil {
			return i18n.Errorf("warning du secteur : %w", err)
		}
		setStr(root, "warning", w, true, sectorKeyOrder)
	}
	if err := applyPhotos(root, e.Photos); err != nil {
		return err
	}
	removed, before, err := applyPhotoOrder(root, e.PhotoOrder)
	if err != nil {
		return err
	}
	if err := applyIllustrations(root, e.Illustrations); err != nil {
		return err
	}

	routes := ensureSeq(root, "routes", sectorKeyOrder)
	old := append([]*yaml.Node(nil), routes.Content...)
	nphotos := 0
	if _, v := mapGet(root, "photos"); v != nil {
		nphotos = len(v.Content)
	}
	var content []*yaml.Node
	used := map[int]bool{}
	for i, re := range e.Routes {
		var n *yaml.Node
		if re.Orig >= 0 {
			if re.Orig >= len(old) || used[re.Orig] {
				return i18n.Errorf("voie %d : référence d'origine %d invalide", i+1, re.Orig)
			}
			used[re.Orig] = true
			n = old[re.Orig]
		} else {
			n = &yaml.Node{Kind: yaml.MappingNode}
		}
		if n.Kind != yaml.MappingNode {
			return i18n.Errorf("voie %d : n'est pas une table YAML", i+1)
		}
		if err := applyRoute(n, re.Route, nphotos); err != nil {
			return i18n.Errorf("voie %q : %w", re.Num, err)
		}
		if re.LinesSet {
			if err := applyLines(n, re.Lines); err != nil {
				return i18n.Errorf("voie %q : %w", re.Num, err)
			}
		}
		if re.ChoiceSet {
			if err := applyChoice(n, re.Choice); err != nil {
				return i18n.Errorf("voie %q : %w", re.Num, err)
			}
		}
		if re.WarningText != nil {
			w := strings.TrimSpace(*re.WarningText)
			if err := ValidWarning(w); err != nil {
				return i18n.Errorf("voie %q : warning : %w", re.Num, err)
			}
			setStr(n, "warning", w, true, routeKeyOrder)
		}
		if re.PitchList != nil {
			if err := applyPitches(n, *re.PitchList); err != nil {
				return i18n.Errorf("voie %q : %w", re.Num, err)
			}
		}
		if id := lineRef(n, removed, before); id != "" {
			return i18n.Errorf("voie %q : son tracé est sur la photo %q, qui est retirée (retirez d'abord le tracé)", re.Num, id)
		}
		content = append(content, n)
	}
	routes.Content = content
	if e.Abbr != nil {
		a := strings.TrimSpace(*e.Abbr)
		if utf8.RuneCountInString(a) > MaxAbbr {
			return i18n.Errorf("abréviation du secteur %q trop longue (%d caractères au plus)", a, MaxAbbr)
		}
		setStr(root, "abbr", a, true, sectorKeyOrder)
	}
	if e.Borders != nil {
		if err := applyBorders(root, *e.Borders, removed, before); err != nil {
			return err
		}
	} else if _, cur := mapGet(root, "borders"); cur != nil {
		for _, n := range cur.Content {
			if id := lineRef(n, removed, before); id != "" {
				return i18n.Errorf("une voie voisine est tracée sur la photo %q, qui est retirée (retirez d'abord son tracé)", id)
			}
		}
	}
	return nil
}

// applyBorders écrit la liste des voies voisines ; une entrée déjà présente (même secteur, voie et photo)
// garde son nœud (commentaires, mise en forme).
func applyBorders(root *yaml.Node, bs []Border, removed map[string]bool, before []string) error {
	if len(bs) == 0 {
		mapDel(root, "borders")
		return nil
	}
	key := func(sector, route, photo string) string { return sector + "\x00" + route + "\x00" + photo }
	old := map[string]*yaml.Node{}
	if _, cur := mapGet(root, "borders"); cur != nil && cur.Kind == yaml.SequenceNode {
		for _, c := range cur.Content {
			var b Border
			if c.Kind == yaml.MappingNode && c.Decode(&b) == nil && b.Line != nil {
				old[key(b.Sector, b.Route, b.Line.Photo)] = c
			}
		}
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode}
	for i, b := range bs {
		b.Sector, b.Route = strings.TrimSpace(b.Sector), strings.TrimSpace(b.Route)
		if !ValidSlug(b.Sector) || b.Route == "" || b.Line == nil || b.Line.Photo == "" {
			return i18n.Errorf("voie voisine %d : secteur, numéro et tracé (avec sa photo) obligatoires", i+1)
		}
		n := old[key(b.Sector, b.Route, b.Line.Photo)]
		if n == nil {
			n = &yaml.Node{Kind: yaml.MappingNode}
		}
		setStr(n, "sector", b.Sector, false, borderKeyOrder)
		setStr(n, "route", b.Route, false, borderKeyOrder)
		ln := &yaml.Node{Kind: yaml.MappingNode}
		if _, cur := mapGet(n, "line"); cur != nil && cur.Kind == yaml.MappingNode {
			ln = cur
		}
		l := *b.Line
		l.From, l.Join, l.Belays, l.PitchPos, l.NameOnLine, l.NameAt, l.NameSide, l.NameSize, l.GradePos, l.Starts = nil, nil, nil, nil, false, nil, "", nil, nil, nil
		if err := applyLine(ln, &l, false); err != nil {
			return i18n.Errorf("voie voisine %s/%s : %w", b.Sector, b.Route, err)
		}
		mapSet(n, "line", ln, borderKeyOrder)
		if id := lineRef(n, removed, before); id != "" {
			return i18n.Errorf("voie voisine %s/%s : son tracé est sur la photo %q, qui est retirée", b.Sector, b.Route, id)
		}
		seq.Content = append(seq.Content, n)
	}
	mapSet(root, "borders", seq, sectorKeyOrder)
	return nil
}

// explicitLinePhoto écrit photo: id sur les tracés (line des voies et des voies voisines) qui n'ont pas
// de clé photo : implicite quand le secteur n'a qu'une photo, elle ne l'est plus dès qu'il en a deux.
func explicitLinePhoto(root *yaml.Node, id string) {
	for _, key := range []string{"routes", "borders"} {
		_, seq := mapGet(root, key)
		if seq == nil || seq.Kind != yaml.SequenceNode {
			continue
		}
		for _, r := range seq.Content {
			if r.Kind != yaml.MappingNode {
				continue
			}
			if _, ln := mapGet(r, "line"); ln != nil && ln.Kind == yaml.MappingNode {
				if k, _ := mapGet(ln, "photo"); k < 0 {
					setStr(ln, "photo", id, false, lineKeyOrder)
				}
			}
		}
	}
}
