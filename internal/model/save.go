package model

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/belay"
	"github.com/puppetmaster/topos/internal/safefs"
)

// sectorLocks : un verrou par fichier secteur, pour que « contrôle de conflit
// + écriture » soit atomique entre requêtes concurrentes.
var sectorLocks sync.Map

// LockSector verrouille le fichier secteur path et renvoie la fonction de
// déverrouillage. SaveSector et AddPhoto prennent déjà ce verrou : les
// appelants qui enchaînent plusieurs opérations (envoi d'une photo) l'utilisent
// avec un verrou à eux (voir editor) ou s'en remettent à l'atomicité de chacune.
func LockSector(path string) (unlock func()) {
	m, _ := sectorLocks.LoadOrStore(filepath.Clean(path), &sync.Mutex{})
	mu := m.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

// ErrConflict : le fichier a été modifié depuis son chargement.
var ErrConflict = errors.New("le fichier a été modifié en dehors de l'éditeur")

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

func invalidf(format string, a ...any) error { return &InvalidError{Err: fmt.Errorf(format, a...)} }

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
	// Place, Size : emplacement et taille dans le PDF (vide, « auto » et « l » : par défaut, clé retirée).
	// Route : voie après laquelle l'illustration s'insère dans la liste (vide : aucune).
	Place string `json:"place"`
	Size  string `json:"size"`
	Route string `json:"route"`
	// Scale : facteur de taille (IllustrationScaleMin à Max) ; 1 ou 0 : clé retirée. Offset :
	// décalage en mm (±IllustrationOffsetMax), nul : clé retirée. Nil = ne pas toucher.
	Scale  *float64   `json:"scale,omitempty"`
	Offset *IllOffset `json:"offset,omitempty"`
}

// SectorEdit est l'état éditable d'un secteur.
type SectorEdit struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Routes      []RouteEdit `json:"routes"`
	// Approach, Orientation, Warning : nil = ne pas toucher ; chaîne vide = retirer la clé.
	Approach    *string `json:"approach,omitempty"`
	Orientation *string `json:"orientation,omitempty"`
	// PDFLayout : disposition dans le PDF (auto | compact | split) ; nil = ne pas toucher, "" ou auto = retirée.
	PDFLayout *string `json:"pdf_layout,omitempty"`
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
}

// PhotoEdit est l'état éditable des références d'une photo (identifiée par id).
// Les références absentes de la liste sont retirées du YAML (jamais le fichier image).
type PhotoEdit struct {
	ID string `json:"id"`
	// Caption, Credit, NoTitle : nil = ne pas toucher ; vide / faux = clé retirée.
	Caption *string `json:"caption,omitempty"`
	Credit  *string `json:"credit,omitempty"`
	NoTitle *bool   `json:"no_title,omitempty"`
	// Overlay : full | badges | none (vide = full, clé retirée du YAML).
	// Nil = ne pas toucher.
	Overlay *string `json:"overlay,omitempty"`
	// TextScale : facteurs de taille du texte de la photo (forme scalaire si les
	// trois sont égaux, clé retirée s'ils valent tous 1). Nil = ne pas toucher.
	TextScale  *TextScale `json:"text_scale,omitempty"`
	References []RefEdit  `json:"references"`
	// Annotations : liste complète à écrire. Nil = ne pas toucher ; liste vide =
	// retirer la clé.
	Annotations *[]Annotation `json:"annotations,omitempty"`
}

// RefEdit est une référence à écrire. Orig est sa position dans la liste
// chargée (-1 pour une référence nouvelle) : le nœud YAML est alors réutilisé.
type RefEdit struct {
	Orig int `json:"orig"`
	Reference
}

var (
	sectorKeyOrder = []string{"name", "warning", "description", "approach", "orientation", "pdf_layout", "page_breaks", "photos", "illustrations", "routes"}
	routeKeyOrder  = []string{"num", "name", "grade", "warning", "description", "openers", "status", "length", "pitches", "line"}
	lineKeyOrder   = []string{"photo", "from", "points", "belays", "nodes", "top", "label", "grade_pos", "name", "name_at", "name_side", "name_size"}
	photoKeyOrder  = []string{"id", "file", "caption", "credit", "no_title", "overlay", "text_scale", "references", "annotations"}
	illKeyOrder    = []string{"file", "caption", "credit", "place", "route", "size", "scale", "offset"}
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
	m := &yaml.Node{Kind: yaml.MappingNode}
	setStr(m, "id", p.ID, false, photoKeyOrder)
	setStr(m, "file", p.File, false, photoKeyOrder)
	setStr(m, "caption", p.Caption, true, photoKeyOrder)
	setStr(m, "credit", p.Credit, true, photoKeyOrder)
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
	return 0, fmt.Errorf("photo %q inconnue", id)
}

// ReadFileStable lit path et renvoie son contenu avec la date de modification (ns)
// de CE contenu : la date est lue avant, puis vérifiée après la lecture (même
// fichier, même date, même taille) ; sinon on recommence. Une date qui n'est pas
// celle du contenu renvoyé laisserait un client écraser une version qu'il n'a
// jamais vue : en cas de doute, ErrConflict.
func ReadFileStable(path string) ([]byte, int64, error) {
	return readStable(os.Stat, os.ReadFile, path)
}

func readStable(stat func(string) (fs.FileInfo, error), read func(string) ([]byte, error), name string) ([]byte, int64, error) {
	for range 5 {
		st1, err := stat(name)
		if err != nil {
			return nil, 0, err
		}
		hook("read:after-stat")
		data, err := read(name)
		if err != nil {
			return nil, 0, err
		}
		st2, err := stat(name)
		if err != nil {
			return nil, 0, err
		}
		if os.SameFile(st1, st2) && st1.ModTime().Equal(st2.ModTime()) && st1.Size() == st2.Size() {
			return data, st1.ModTime().UnixNano(), nil
		}
	}
	return nil, 0, ErrConflict
}

// TestHook : point d'arrêt des tests (nil hors tests). Appelé avec le nom du
// point : « read:after-stat » (entre la date et la lecture d'un fichier),
// « write:before-commit » (juste avant le renommage d'une écriture),
// « write:after-commit » (juste après).
var TestHook func(point string)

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
		return nil, 0, fmt.Errorf("%s : doit être une table YAML", filepath.Base(path))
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

// bakDone : fichiers dont la sauvegarde .bak de la session a déjà été faite (voir writeBytes).
var bakDone sync.Map

// writeBytes remplace path par data (atomiquement), sans suivre de lien, et
// renvoie la nouvelle date de modification.
//
// Sauvegarde : <fichier>.bak garde l'état d'AVANT la première modification de
// ce fichier par ce processus (donc par session d'édition) ; les écritures
// suivantes ne la touchent plus. Avec l'enregistrement automatique, une
// sauvegarde réécrite à chaque fois ne vaudrait rien.
//
// Écriture inchangée : si data est identique au contenu actuel, rien n'est
// écrit (ni fichier, ni .bak, ni date de modification) ; la date renvoyée est
// celle du contenu lu (jamais celle d'une version qu'on n'a pas comparée).
//
// base : date du contenu dont data est tiré (celle que readDoc a renvoyée).
// Si elle n'est pas nulle, le fichier doit encore l'avoir au moment d'écrire
// (ErrConflict sinon) : une modification faite hors de l'éditeur entre la
// lecture et l'écriture n'est jamais écrasée.
//
// Date : posée sur le fichier temporaire AVANT le renommage (jamais d'instant
// où le nouveau contenu porte l'ancienne date) ; strictement postérieure à celle
// de l'ancien contenu même sur un système de fichiers à horloge grossière. La
// valeur renvoyée est celle du fichier écrit, relue sur le temporaire.
func writeBytes(path string, data []byte, base int64) (int64, error) {
	// Toutes les écritures se font dans le dossier du secteur, par fichier
	// temporaire + renommage : un lien (.bak, fichier secteur) est remplacé et
	// jamais suivi.
	dir, name := filepath.Split(path)
	root, err := os.OpenRoot(filepath.Clean(dir))
	if err != nil {
		return 0, err
	}
	defer func() { _ = root.Close() }() // aucune écriture en attente
	mode := os.FileMode(0o644)
	var oldMTime time.Time
	old, oldNano, oldErr := readStable(root.Stat, root.ReadFile, name)
	if oldErr == nil {
		oldMTime = time.Unix(0, oldNano)
		if st, err := root.Stat(name); err == nil {
			mode = st.Mode().Perm()
		}
	}
	if errors.Is(oldErr, ErrConflict) {
		return 0, oldErr // fichier qui change sous nos yeux
	}
	if base != 0 {
		if oldErr == nil && oldNano != base {
			return 0, ErrConflict
		}
		if oldErr != nil {
			// lien vers un fichier hors du dossier (remplacé, jamais suivi) : la date de
			// référence est celle de sa cible, lue comme readDoc l'a lue
			if st, err := os.Stat(path); err != nil || st.ModTime().UnixNano() != base {
				return 0, ErrConflict
			}
		}
	}
	if oldErr == nil && bytes.Equal(old, data) {
		return oldNano, nil // aucun changement réel
	}
	if _, done := bakDone.LoadOrStore(filepath.Clean(path), true); !done && oldErr == nil {
		// la sauvegarde garde le mode du fichier d'origine (un secteur en 0600 reste privé)
		if err := safefs.WriteFile(root, name+".bak", old, mode); err != nil {
			bakDone.Delete(filepath.Clean(path))
			return 0, fmt.Errorf("écriture de la sauvegarde : %w", err)
		}
	}
	w, err := safefs.Create(root, name, mode)
	if err != nil {
		return 0, err
	}
	if _, err := w.Write(data); err != nil {
		w.Abort()
		return 0, err
	}
	nm := time.Now()
	if !oldMTime.IsZero() && !nm.After(oldMTime) {
		nm = oldMTime.Add(time.Microsecond)
	}
	hook("write:before-commit")
	// Dernier contrôle, au plus près du renommage : le fichier n'a pas bougé depuis la lecture.
	if oldErr == nil {
		if st, err := root.Stat(name); err != nil || st.ModTime().UnixNano() != oldNano {
			w.Abort()
			return 0, ErrConflict
		}
	}
	mt, err := w.CommitAt(nm)
	hook("write:after-commit")
	return mt, err
}

// setFrom écrit line.from en style flux ({route: "20", belay: 1}) ; clé retirée sans départ commun,
// inchangée (style et commentaires conservés) si la valeur est la même.
func setFrom(ln *yaml.Node, f *From) {
	if f == nil || f.Route == "" {
		mapDel(ln, "from")
		return
	}
	if _, cur := mapGet(ln, "from"); cur != nil {
		var old From
		if err := cur.Decode(&old); err == nil && old == *f {
			return
		}
	}
	route := scalarNode(f.Route, "!!str")
	route.Style = yaml.DoubleQuotedStyle
	m := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle, Content: []*yaml.Node{
		scalarNode("route", "!!str"), route,
		scalarNode("belay", "!!str"), scalarNode(strconv.Itoa(f.Belay), "!!int"),
	}}
	mapSet(ln, "from", m, lineKeyOrder)
}

func applySector(root *yaml.Node, e SectorEdit) error {
	// départs communs : le premier point propre est recollé sur le relais de la référence
	rs := make([]*Route, len(e.Routes))
	for i := range e.Routes {
		rs[i] = &e.Routes[i].Route
	}
	AlignFrom(rs)
	setStr(root, "name", e.Name, false, sectorKeyOrder)
	setStr(root, "description", e.Description, true, sectorKeyOrder)
	if e.Approach != nil {
		setStr(root, "approach", strings.TrimSpace(*e.Approach), true, sectorKeyOrder)
	}
	if e.Orientation != nil {
		setStr(root, "orientation", strings.TrimSpace(*e.Orientation), true, sectorKeyOrder)
	}
	if e.PDFLayout != nil {
		lay := strings.TrimSpace(*e.PDFLayout)
		if lay == "auto" {
			lay = ""
		}
		if lay != "" && !slices.Contains(SectorLayouts, lay) {
			return fmt.Errorf("disposition PDF %q inconnue", lay)
		}
		setStr(root, "pdf_layout", lay, true, sectorKeyOrder)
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
			return fmt.Errorf("warning du secteur : %w", err)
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
				return fmt.Errorf("voie %d : référence d'origine %d invalide", i+1, re.Orig)
			}
			used[re.Orig] = true
			n = old[re.Orig]
		} else {
			n = &yaml.Node{Kind: yaml.MappingNode}
		}
		if n.Kind != yaml.MappingNode {
			return fmt.Errorf("voie %d : n'est pas une table YAML", i+1)
		}
		if err := applyRoute(n, re.Route, nphotos); err != nil {
			return fmt.Errorf("voie %q : %w", re.Num, err)
		}
		if re.WarningText != nil {
			w := strings.TrimSpace(*re.WarningText)
			if err := ValidWarning(w); err != nil {
				return fmt.Errorf("voie %q : warning : %w", re.Num, err)
			}
			setStr(n, "warning", w, true, routeKeyOrder)
		}
		if re.PitchList != nil {
			if err := applyPitches(n, *re.PitchList); err != nil {
				return fmt.Errorf("voie %q : %w", re.Num, err)
			}
		}
		if id := lineRef(n, removed, before); id != "" {
			return fmt.Errorf("voie %q : son tracé est sur la photo %q, qui est retirée (retirez d'abord le tracé)", re.Num, id)
		}
		content = append(content, n)
	}
	routes.Content = content
	return nil
}

// lineRef renvoie l'identifiant de la photo retirée sur laquelle la voie n trace
// encore, "" sinon. Sans clé photo, le tracé est sur l'unique photo d'avant
// (before) quand il n'y en avait qu'une.
func lineRef(n *yaml.Node, removed map[string]bool, before []string) string {
	_, ln := mapGet(n, "line")
	if ln == nil || ln.Kind != yaml.MappingNode || len(removed) == 0 {
		return ""
	}
	if _, ph := mapGet(ln, "photo"); ph != nil {
		if removed[ph.Value] {
			return ph.Value
		}
		return ""
	}
	if len(before) == 1 && removed[before[0]] {
		return before[0]
	}
	return ""
}

// applyPhotoOrder range les photos selon ids (nil : rien) et retire les absentes.
// Renvoie les identifiants retirés et la liste d'identifiants d'avant.
func applyPhotoOrder(root *yaml.Node, ids []string) (map[string]bool, []string, error) {
	_, seq := mapGet(root, "photos")
	var before []string
	byID := map[string]*yaml.Node{}
	if seq != nil && seq.Kind == yaml.SequenceNode {
		for _, c := range seq.Content {
			if _, v := mapGet(c, "id"); c.Kind == yaml.MappingNode && v != nil {
				before = append(before, v.Value)
				byID[v.Value] = c
			}
		}
	}
	if ids == nil {
		return nil, before, nil
	}
	var content []*yaml.Node
	kept := map[string]bool{}
	for _, id := range ids {
		n, ok := byID[id]
		if !ok {
			return nil, nil, fmt.Errorf("photo %q inconnue", id)
		}
		if kept[id] {
			return nil, nil, fmt.Errorf("photo %q en double dans l'ordre", id)
		}
		kept[id] = true
		content = append(content, n)
	}
	removed := map[string]bool{}
	for _, id := range before {
		if !kept[id] {
			removed[id] = true
		}
	}
	switch {
	case len(content) == 0 && seq != nil:
		mapDel(root, "photos")
	case seq != nil:
		seq.Content = content
	}
	return removed, before, nil
}

// applyIllustrations écrit la liste des illustrations (nil : rien).
func applyIllustrations(root *yaml.Node, list *[]IllustrationEdit) error {
	if list == nil {
		return nil
	}
	_, cur := mapGet(root, "illustrations")
	var old []*yaml.Node
	if cur != nil && cur.Kind == yaml.SequenceNode {
		old = append(old, cur.Content...)
	}
	if len(*list) == 0 {
		mapDel(root, "illustrations")
		return nil
	}
	var content []*yaml.Node
	used := map[int]bool{}
	for i, ie := range *list {
		var n *yaml.Node
		if ie.Orig >= 0 {
			if ie.Orig >= len(old) || used[ie.Orig] {
				return fmt.Errorf("illustration %d : référence d'origine %d invalide", i+1, ie.Orig)
			}
			used[ie.Orig] = true
			n = old[ie.Orig]
		} else {
			n = &yaml.Node{Kind: yaml.MappingNode}
		}
		if n.Kind != yaml.MappingNode {
			return fmt.Errorf("illustration %d : n'est pas une table YAML", i+1)
		}
		if ie.File == "" {
			return fmt.Errorf("illustration %d : file manquant", i+1)
		}
		setStr(n, "file", ie.File, false, illKeyOrder)
		setStr(n, "caption", strings.TrimSpace(ie.Caption), true, illKeyOrder)
		setStr(n, "credit", strings.TrimSpace(ie.Credit), true, illKeyOrder)
		place, size := ie.Place, ie.Size
		if place == "auto" {
			place = ""
		}
		if size == "l" {
			size = ""
		}
		if place != "" && !slices.Contains(IllustrationPlaces, place) {
			return fmt.Errorf("illustration %d : emplacement %q inconnu", i+1, place)
		}
		if size != "" && !slices.Contains(IllustrationSizes, size) {
			return fmt.Errorf("illustration %d : taille %q inconnue", i+1, size)
		}
		setStr(n, "place", place, true, illKeyOrder)
		setStr(n, "route", strings.TrimSpace(ie.Route), true, illKeyOrder)
		setStr(n, "size", size, true, illKeyOrder)
		if err := setIllScale(n, ie.Scale); err != nil {
			return fmt.Errorf("illustration %d : %w", i+1, err)
		}
		if err := setIllOffset(n, ie.Offset); err != nil {
			return fmt.Errorf("illustration %d : %w", i+1, err)
		}
		content = append(content, n)
	}
	if cur == nil || cur.Kind != yaml.SequenceNode {
		cur = &yaml.Node{Kind: yaml.SequenceNode}
		mapSet(root, "illustrations", cur, sectorKeyOrder)
	}
	cur.Content = content
	return nil
}

// setIllScale écrit scale (2 décimales) ; 1 retire la clé, nil n'y touche pas.
func setIllScale(n *yaml.Node, sc *float64) error {
	if sc == nil {
		return nil
	}
	v := *sc
	if v == 0 {
		v = 1
	}
	if !(v >= IllustrationScaleMin && v <= IllustrationScaleMax) {
		return fmt.Errorf("échelle %v hors de %v à %v", v, IllustrationScaleMin, IllustrationScaleMax)
	}
	v = Round2(v)
	if v == 1 {
		mapDel(n, "scale")
		return nil
	}
	if _, cur := mapGet(n, "scale"); cur != nil && cur.Kind == yaml.ScalarNode {
		if old, err := strconv.ParseFloat(cur.Value, 64); err == nil && Round2(old) == v {
			return nil
		}
	}
	mapSet(n, "scale", scalarNode(fmtFloat(v), "!!float"), illKeyOrder)
	return nil
}

// setIllOffset écrit offset en style flux ({x: 3.5, y: -2}, axes nuls omis, 2 décimales) ;
// un décalage nul retire la clé, nil n'y touche pas.
func setIllOffset(n *yaml.Node, o *IllOffset) error {
	if o == nil {
		return nil
	}
	x, y := Round2(o.X), Round2(o.Y)
	if !(math.Abs(x) <= IllustrationOffsetMax && math.Abs(y) <= IllustrationOffsetMax) {
		return fmt.Errorf("décalage (%v, %v) hors de ±%v mm", o.X, o.Y, IllustrationOffsetMax)
	}
	if x == 0 && y == 0 {
		mapDel(n, "offset")
		return nil
	}
	if _, cur := mapGet(n, "offset"); cur != nil {
		var old IllOffset
		if err := cur.Decode(&old); err == nil && Round2(old.X) == x && Round2(old.Y) == y {
			return nil
		}
	}
	m := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
	for _, kv := range []struct {
		k string
		v float64
	}{{"x", x}, {"y", y}} {
		if kv.v != 0 {
			m.Content = append(m.Content, scalarNode(kv.k, "!!str"), scalarNode(fmtFloat(kv.v), "!!float"))
		}
	}
	mapSet(n, "offset", m, illKeyOrder)
	return nil
}

// oneLine remplace les sauts de ligne par des espaces (texte court d'une longueur).
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// applyPitches écrit les longueurs de la voie n (liste vide : clé retirée).
func applyPitches(n *yaml.Node, list []PitchEdit) error {
	if len(list) > MaxPitches {
		return fmt.Errorf("trop de longueurs (%d au plus)", MaxPitches)
	}
	_, cur := mapGet(n, "pitches")
	var old []*yaml.Node
	if cur != nil && cur.Kind == yaml.SequenceNode {
		old = append(old, cur.Content...)
	}
	if len(list) == 0 {
		mapDel(n, "pitches")
		return nil
	}
	var content []*yaml.Node
	used := map[int]bool{}
	for i, pe := range list {
		g := strings.TrimSpace(pe.Grade)
		if g == "" {
			return fmt.Errorf("longueur %d : cotation manquante", i+1)
		}
		if pe.Length < 0 || pe.Length > MaxPitchLength {
			return fmt.Errorf("longueur %d : longueur hors de [0, %d] m", i+1, MaxPitchLength)
		}
		var pn *yaml.Node
		if pe.Orig >= 0 {
			if pe.Orig >= len(old) || used[pe.Orig] {
				return fmt.Errorf("longueur %d : référence d'origine %d invalide", i+1, pe.Orig)
			}
			used[pe.Orig] = true
			pn = old[pe.Orig]
		} else {
			pn = &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
		}
		if pn.Kind != yaml.MappingNode {
			return fmt.Errorf("longueur %d : n'est pas une table YAML", i+1)
		}
		if pe.Bolts < 0 || pe.Bolts > MaxPitchBolts {
			return fmt.Errorf("longueur %d : dégaines hors de [0, %d]", i+1, MaxPitchBolts)
		}
		setStr(pn, "grade", g, false, pitchKeyOrder)
		setStr(pn, "name", oneLine(pe.Name), true, pitchKeyOrder)
		setStr(pn, "description", oneLine(pe.Description), true, pitchKeyOrder)
		if pe.Bolts > 0 {
			setScalar(pn, "bolts", strconv.Itoa(pe.Bolts), "!!int", pitchKeyOrder)
		} else {
			mapDel(pn, "bolts")
		}
		if pe.Length > 0 {
			setScalar(pn, "length", strconv.Itoa(pe.Length), "!!int", pitchKeyOrder)
		} else {
			mapDel(pn, "length")
		}
		content = append(content, pn)
	}
	if cur == nil || cur.Kind != yaml.SequenceNode {
		cur = &yaml.Node{Kind: yaml.SequenceNode}
		mapSet(n, "pitches", cur, routeKeyOrder)
	}
	cur.Content = content
	return nil
}

// applyPhotos écrit les références des photos listées.
func applyPhotos(root *yaml.Node, photos []PhotoEdit) error {
	if len(photos) == 0 {
		return nil
	}
	_, seq := mapGet(root, "photos")
	for _, pe := range photos {
		var pn *yaml.Node
		if seq != nil && seq.Kind == yaml.SequenceNode {
			for _, c := range seq.Content {
				if _, id := mapGet(c, "id"); c.Kind == yaml.MappingNode && id != nil && id.Value == pe.ID {
					pn = c
					break
				}
			}
		}
		if pn == nil {
			return fmt.Errorf("photo %q inconnue", pe.ID)
		}
		if pe.Caption != nil {
			setStr(pn, "caption", strings.TrimSpace(*pe.Caption), true, photoKeyOrder)
		}
		if pe.Credit != nil {
			setStr(pn, "credit", strings.TrimSpace(*pe.Credit), true, photoKeyOrder)
		}
		if pe.NoTitle != nil {
			if *pe.NoTitle {
				setScalar(pn, "no_title", "true", "!!bool", photoKeyOrder)
			} else {
				mapDel(pn, "no_title")
			}
		}
		if pe.Overlay != nil {
			if !ValidOverlay(*pe.Overlay) {
				return fmt.Errorf("photo %q : overlay %q inconnu (full|badges|none)", pe.ID, *pe.Overlay)
			}
			o := *pe.Overlay
			if o == OverlayFull {
				o = ""
			}
			setStr(pn, "overlay", o, true, photoKeyOrder)
		}
		if pe.TextScale != nil {
			if err := setTextScale(pn, *pe.TextScale); err != nil {
				return fmt.Errorf("photo %q : %w", pe.ID, err)
			}
		}
		if err := applyReferences(pn, pe.References); err != nil {
			return fmt.Errorf("photo %q : %w", pe.ID, err)
		}
		if pe.Annotations != nil {
			if err := setAnnotations(pn, *pe.Annotations, photoKeyOrder); err != nil {
				return fmt.Errorf("photo %q : %w", pe.ID, err)
			}
		}
	}
	return nil
}

func applyReferences(pn *yaml.Node, refs []RefEdit) error {
	_, cur := mapGet(pn, "references")
	var old []*yaml.Node
	if cur != nil && cur.Kind == yaml.SequenceNode {
		old = append(old, cur.Content...)
	}
	if len(refs) == 0 {
		mapDel(pn, "references")
		return nil
	}
	var content []*yaml.Node
	used := map[int]bool{}
	for i, re := range refs {
		var n *yaml.Node
		if re.Orig >= 0 {
			if re.Orig >= len(old) || used[re.Orig] {
				return fmt.Errorf("référence %d : référence d'origine %d invalide", i+1, re.Orig)
			}
			used[re.Orig] = true
			n = old[re.Orig]
		} else {
			n = &yaml.Node{Kind: yaml.MappingNode}
		}
		if n.Kind != yaml.MappingNode {
			return fmt.Errorf("référence %d : n'est pas une table YAML", i+1)
		}
		if re.File == "" {
			return fmt.Errorf("référence %d : file manquant", i+1)
		}
		o := re.EffOpacity()
		if !(o >= 0 && o <= 1) {
			return fmt.Errorf("référence %d : opacité hors [0,1]", i+1)
		}
		t := re.EffTransform()
		for _, v := range t {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return fmt.Errorf("référence %d : calage invalide", i+1)
			}
		}
		if !(t[2] > 0) {
			return fmt.Errorf("référence %d : l'échelle doit être > 0", i+1)
		}
		setStr(n, "file", re.File, false, refKeyOrder)
		setStr(n, "label", re.Label, true, refKeyOrder)
		setOpacity(n, o)
		setTransform(n, t)
		content = append(content, n)
	}
	if cur == nil || cur.Kind != yaml.SequenceNode {
		cur = &yaml.Node{Kind: yaml.SequenceNode}
		mapSet(pn, "references", cur, photoKeyOrder)
	}
	cur.Content = content
	return nil
}

// Round2 arrondit à 2 décimales.
func Round2(x float64) float64 { return math.Round(x*1e2) / 1e2 }

// setOpacity écrit opacity ; la valeur par défaut (0,5) supprime la clé, sauf
// si elle y figure déjà à l'identique.
func setOpacity(n *yaml.Node, o float64) {
	o = Round4(o)
	if _, cur := mapGet(n, "opacity"); cur != nil && cur.Kind == yaml.ScalarNode {
		if v, err := strconv.ParseFloat(cur.Value, 64); err == nil && Round4(v) == o {
			return
		}
	}
	if o == DefaultReferenceOpacity {
		mapDel(n, "opacity")
		return
	}
	mapSet(n, "opacity", scalarNode(fmtFloat(o), "!!float"), refKeyOrder)
}

// setTransform écrit transform en style flux (dx, dy, échelle à 4 décimales,
// rotation à 2) ; l'identité supprime la clé.
func setTransform(n *yaml.Node, t [4]float64) {
	vals := [4]float64{Round4(t[0]), Round4(t[1]), Round4(t[2]), Round2(t[3])}
	if _, cur := mapGet(n, "transform"); cur != nil && cur.Kind == yaml.SequenceNode && len(cur.Content) == 4 {
		same := true
		for i, c := range cur.Content {
			v, err := strconv.ParseFloat(c.Value, 64)
			if err != nil || roundTransform(i, v) != vals[i] {
				same = false
			}
		}
		if same {
			return
		}
	}
	if vals == IdentityTransform {
		mapDel(n, "transform")
		return
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for i, v := range vals {
		seq.Content = append(seq.Content, scalarNode(fmtFloat(roundTransform(i, v)), "!!float"))
	}
	mapSet(n, "transform", seq, refKeyOrder)
}

func roundTransform(i int, v float64) float64 {
	if i == 3 {
		return Round2(v)
	}
	return Round4(v)
}

func applyRoute(n *yaml.Node, r Route, nphotos int) error {
	setStr(n, "num", r.Num, false, routeKeyOrder)
	setStr(n, "name", r.Name, false, routeKeyOrder)
	setStr(n, "grade", r.Grade, true, routeKeyOrder)
	setStr(n, "description", r.Description, true, routeKeyOrder)
	setStrList(n, "openers", r.Openers, routeKeyOrder)
	setStr(n, "status", r.Status, true, routeKeyOrder)
	if r.Length > 0 {
		setScalar(n, "length", strconv.Itoa(r.Length), "!!int", routeKeyOrder)
	} else {
		mapDel(n, "length")
	}
	if r.Line == nil {
		mapDel(n, "line")
		return nil
	}
	l := r.Line
	for _, p := range l.Points {
		if math.IsNaN(p[0]) || math.IsNaN(p[1]) || math.IsInf(p[0], 0) || math.IsInf(p[1], 0) {
			return errors.New("point invalide")
		}
	}
	_, ln := mapGet(n, "line")
	if ln == nil || ln.Kind != yaml.MappingNode {
		ln = &yaml.Node{Kind: yaml.MappingNode}
		mapSet(n, "line", ln, routeKeyOrder)
	}
	// La photo est implicite quand le secteur n'en a qu'une et que la clé manque.
	if k, _ := mapGet(ln, "photo"); k < 0 && nphotos == 1 {
		// rien à écrire
	} else {
		setStr(ln, "photo", l.Photo, true, lineKeyOrder)
	}
	setFrom(ln, l.From)
	setPoints(ln, l.Points)
	var belays []Belay
	seenAt := map[int]bool{}
	for _, b := range l.Belays {
		if b.At < 0 || b.At >= len(l.Points) || seenAt[b.At] {
			continue
		}
		if b.Type != "" && !belay.Valid(b.Type) {
			return fmt.Errorf("type de relais %q inconnu", b.Type)
		}
		seenAt[b.At] = true
		belays = append(belays, b)
	}
	if len(belays) == 0 {
		mapDel(ln, "belays")
	} else {
		_, cur := mapGet(ln, "belays")
		same := cur != nil && cur.Kind == yaml.SequenceNode && len(cur.Content) == len(belays)
		if same {
			for i, c := range cur.Content {
				var old Belay
				if err := c.Decode(&old); err != nil || old != belays[i] {
					same = false
				}
			}
		}
		if !same {
			seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
			for _, b := range belays {
				if b.Type == "" {
					seq.Content = append(seq.Content, scalarNode(strconv.Itoa(b.At), "!!int"))
				} else {
					seq.Content = append(seq.Content, beNode(b))
				}
			}
			mapSet(ln, "belays", seq, lineKeyOrder)
		}
	}
	if err := setNodes(ln, l.Nodes, len(l.Points)); err != nil {
		return err
	}
	if l.Top != "" && !belay.Valid(l.Top) {
		return fmt.Errorf("type de relais %q inconnu", l.Top)
	}
	setStr(ln, "top", l.Top, true, lineKeyOrder)
	if l.Label == nil {
		mapDel(ln, "label")
	} else {
		setPair(ln, "label", *l.Label)
	}
	if l.GradePos == nil {
		mapDel(ln, "grade_pos")
	} else {
		setPair(ln, "grade_pos", *l.GradePos)
	}
	if l.NameOnLine {
		setScalar(ln, "name", "true", "!!bool", lineKeyOrder)
	} else {
		mapDel(ln, "name")
	}
	if l.NameAt == nil || Round2(*l.NameAt) == DefaultNameAt {
		mapDel(ln, "name_at")
	} else {
		setScalar(ln, "name_at", fmtNum(*l.NameAt), "!!float", lineKeyOrder)
	}
	if l.NameSize != nil {
		if !ValidTextScale(*l.NameSize) {
			return fmt.Errorf("name_size %v hors de [%v, %v]", *l.NameSize, MinTextScale, MaxTextScale)
		}
	}
	if l.NameSize == nil || Round2(*l.NameSize) == 1 {
		mapDel(ln, "name_size")
	} else {
		setScalar(ln, "name_size", fmtNum(*l.NameSize), "!!float", lineKeyOrder)
	}
	if l.NameSide == "" || l.NameSide == DefaultNameSide {
		mapDel(ln, "name_side")
	} else {
		setStr(ln, "name_side", l.NameSide, true, lineKeyOrder)
	}
	return nil
}

// setTextScale écrit text_scale : clé retirée si tout vaut 1, forme scalaire si
// les trois facteurs sont égaux, table { grade, name, badge } sinon. Une valeur
// inchangée (aux arrondis près) garde sa forme et ses commentaires.
func setTextScale(pn *yaml.Node, ts TextScale) error {
	for _, v := range []float64{ts.Grade, ts.Name, ts.Badge} {
		if !finite(v) || !ValidTextScale(v) {
			return fmt.Errorf("text_scale %v hors de [%v, %v]", v, MinTextScale, MaxTextScale)
		}
	}
	ts = ts.round2()
	if _, cur := mapGet(pn, "text_scale"); cur != nil {
		var old TextScale
		if err := cur.Decode(&old); err == nil && old.Valid() && old.round2() == ts {
			return nil
		}
	}
	if ts.IsOne() {
		mapDel(pn, "text_scale")
		return nil
	}
	if ts.Grade == ts.Name && ts.Name == ts.Badge {
		mapSet(pn, "text_scale", scalarNode(fmtNum(ts.Grade), "!!float"), photoKeyOrder)
		return nil
	}
	m := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
	for _, f := range []struct {
		k string
		v float64
	}{{"grade", ts.Grade}, {"name", ts.Name}, {"badge", ts.Badge}} {
		m.Content = append(m.Content, scalarNode(f.k, "!!str"), scalarNode(fmtNum(f.v), "!!float"))
	}
	mapSet(pn, "text_scale", m, photoKeyOrder)
	return nil
}

// fmtNum formate un flottant YAML à 2 décimales (sans zéros inutiles).
func fmtNum(x float64) string {
	s := strconv.FormatFloat(Round2(x), 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

// Round4 arrondit à 4 décimales.
func Round4(x float64) float64 { return math.Round(x*1e4) / 1e4 }

// Round6 arrondit à 6 décimales (précision des coordonnées renvoyées par l'API).
func Round6(x float64) float64 { return math.Round(x*1e6) / 1e6 }

// fmtFloat formate un flottant YAML ; les entiers gardent ".0" pour rester
// des !!float (sinon yaml.v3 écrirait une étiquette explicite).
func fmtFloat(x float64) string {
	s := strconv.FormatFloat(Round4(x)+0, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}
	return s
}

func pairNode(p [2]float64) *yaml.Node {
	return &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle, Content: []*yaml.Node{
		scalarNode(fmtFloat(p[0]), "!!float"), scalarNode(fmtFloat(p[1]), "!!float"),
	}}
}

func readPair(n *yaml.Node) ([2]float64, bool) {
	if n.Kind != yaml.SequenceNode || len(n.Content) != 2 {
		return [2]float64{}, false
	}
	a, e1 := strconv.ParseFloat(n.Content[0].Value, 64)
	b, e2 := strconv.ParseFloat(n.Content[1].Value, 64)
	return [2]float64{a, b}, e1 == nil && e2 == nil
}

func setPair(m *yaml.Node, key string, p [2]float64) {
	if _, cur := mapGet(m, key); cur != nil {
		if q, ok := readPair(cur); ok && Round4(q[0]) == Round4(p[0]) && Round4(q[1]) == Round4(p[1]) {
			return
		}
	}
	mapSet(m, key, pairNode(p), lineKeyOrder)
}

// setPoints écrit points en style flux, sauf s'ils sont inchangés (aux
// arrondis près) : le style d'origine est alors conservé.
func setPoints(ln *yaml.Node, pts [][2]float64) {
	if _, cur := mapGet(ln, "points"); cur != nil && cur.Kind == yaml.SequenceNode && len(cur.Content) == len(pts) {
		same := true
		for i, c := range cur.Content {
			if q, ok := readPair(c); !ok || Round4(q[0]) != Round4(pts[i][0]) || Round4(q[1]) != Round4(pts[i][1]) {
				same = false
				break
			}
		}
		if same {
			return
		}
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, p := range pts {
		seq.Content = append(seq.Content, pairNode(p))
	}
	mapSet(ln, "points", seq, lineKeyOrder)
}

// setNodes écrit nodes (style flux, 4 décimales, triés par indice). nil = ne pas
// toucher à la clé existante (client qui ignore les nœuds) ; elle doit alors
// rester cohérente avec les npoints points, sinon erreur : jamais de nœud
// orphelin ni de perte silencieuse. Liste vide : clé retirée. Liste inchangée
// (aux arrondis près) : nœud YAML non touché, commentaires compris.
func setNodes(ln *yaml.Node, nodes []Node, npoints int) error {
	if nodes == nil {
		_, cur := mapGet(ln, "nodes")
		if cur == nil || cur.Kind != yaml.SequenceNode {
			return nil
		}
		for _, c := range cur.Content {
			var old Node
			if err := c.Decode(&old); err != nil {
				return invalidf("nodes illisible : %v", err)
			}
			if old.At < 0 || old.At >= npoints {
				return invalidf("le nœud %d n'a plus de point : envoyez « nodes » avec les points modifiés", old.At)
			}
		}
		return nil
	}
	list := append([]Node(nil), nodes...)
	sort.SliceStable(list, func(i, j int) bool { return list[i].At < list[j].At })
	for _, is := range CheckNodes(list, npoints, 0) {
		if !is.Warning {
			return invalidf("%s", is.Msg)
		}
	}
	if len(list) == 0 {
		mapDel(ln, "nodes")
		return nil
	}
	if _, cur := mapGet(ln, "nodes"); cur != nil && cur.Kind == yaml.SequenceNode && len(cur.Content) == len(list) {
		same := true
		for i, c := range cur.Content {
			var old Node
			if err := c.Decode(&old); err != nil || !sameNode(old, list[i]) {
				same = false
				break
			}
		}
		if same {
			return nil
		}
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, nd := range list {
		seq.Content = append(seq.Content, nodeNode(nd))
	}
	mapSet(ln, "nodes", seq, lineKeyOrder)
	return nil
}

// sameNode compare deux nœuds aux arrondis d'écriture près (4 décimales).
func sameNode(a, b Node) bool {
	same := func(p, q *[2]float64) bool {
		if p == nil || q == nil {
			return p == q
		}
		return Round4(p[0]) == Round4(q[0]) && Round4(p[1]) == Round4(q[1])
	}
	return a.At == b.At && a.Type == b.Type && same(a.In, b.In) && same(a.Out, b.Out)
}

// ---- utilitaires yaml.Node ----

func scalarNode(v, tag string) *yaml.Node {
	return &yaml.Node{Kind: yaml.ScalarNode, Tag: tag, Value: v}
}

// mapGet renvoie l'indice de la clé et le nœud valeur (-1, nil si absent).
func mapGet(m *yaml.Node, key string) (int, *yaml.Node) {
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return i, m.Content[i+1]
		}
	}
	return -1, nil
}

func mapDel(m *yaml.Node, key string) {
	if i, _ := mapGet(m, key); i >= 0 {
		m.Content = append(m.Content[:i], m.Content[i+2:]...)
	}
}

// mapSet remplace la valeur de key, ou insère la clé à sa place canonique.
func mapSet(m *yaml.Node, key string, v *yaml.Node, order []string) {
	if i, old := mapGet(m, key); i >= 0 {
		v.HeadComment, v.LineComment, v.FootComment = old.HeadComment, old.LineComment, old.FootComment
		m.Content[i+1] = v
		return
	}
	pos := len(m.Content)
	rank := indexOf(order, key)
	for i := 0; i+1 < len(m.Content); i += 2 {
		if r := indexOf(order, m.Content[i].Value); r > rank && rank >= 0 {
			pos = i
			break
		}
	}
	kn := scalarNode(key, "!!str")
	m.Content = append(m.Content, nil, nil)
	copy(m.Content[pos+2:], m.Content[pos:])
	m.Content[pos], m.Content[pos+1] = kn, v
}

func indexOf(s []string, k string) int {
	for i, x := range s {
		if x == k {
			return i
		}
	}
	return -1
}

func ensureSeq(m *yaml.Node, key string, order []string) *yaml.Node {
	if _, v := mapGet(m, key); v != nil && v.Kind == yaml.SequenceNode {
		return v
	}
	v := &yaml.Node{Kind: yaml.SequenceNode}
	mapSet(m, key, v, order)
	return v
}

// setScalar écrit un scalaire s'il a changé (le style d'origine est gardé).
func setScalar(m *yaml.Node, key, val, tag string, order []string) {
	if _, cur := mapGet(m, key); cur != nil && cur.Kind == yaml.ScalarNode {
		if cur.Value == val {
			return
		}
		cur.Value, cur.Tag = val, tag
		return
	}
	mapSet(m, key, scalarNode(val, tag), order)
}

// setStr écrit une chaîne. omitEmpty : une valeur vide supprime la clé.
func setStr(m *yaml.Node, key, val string, omitEmpty bool, order []string) {
	if val == "" && omitEmpty {
		mapDel(m, key)
		return
	}
	if _, cur := mapGet(m, key); cur != nil && cur.Kind == yaml.ScalarNode {
		if cur.Value == val || strings.TrimRight(cur.Value, "\n") == strings.TrimRight(val, "\n") && strings.Contains(val, "\n") == strings.Contains(cur.Value, "\n") {
			return
		}
		cur.Value, cur.Tag = val, "!!str"
		if strings.Contains(val, "\n") && cur.Style&(yaml.LiteralStyle|yaml.FoldedStyle) == 0 {
			cur.Style = yaml.LiteralStyle
		} else if !strings.Contains(val, "\n") && cur.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
			cur.Style = 0
		}
		return
	}
	n := scalarNode(val, "!!str")
	if strings.Contains(val, "\n") {
		n.Style = yaml.LiteralStyle
	}
	mapSet(m, key, n, order)
}

func setStrList(m *yaml.Node, key string, vals []string, order []string) {
	var clean []string
	for _, v := range vals {
		if v = strings.TrimSpace(v); v != "" {
			clean = append(clean, v)
		}
	}
	if len(clean) == 0 {
		mapDel(m, key)
		return
	}
	if _, cur := mapGet(m, key); cur != nil && cur.Kind == yaml.SequenceNode && len(cur.Content) == len(clean) {
		same := true
		for i, c := range cur.Content {
			if c.Value != clean[i] {
				same = false
			}
		}
		if same {
			return
		}
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, v := range clean {
		seq.Content = append(seq.Content, scalarNode(v, "!!str"))
	}
	mapSet(m, key, seq, order)
}
