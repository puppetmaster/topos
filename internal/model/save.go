package model

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"gopkg.in/yaml.v3"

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

// RouteEdit est une voie à écrire. Orig est la position de la voie dans le
// fichier chargé (-1 pour une voie nouvelle) : la voie réutilise alors son
// nœud YAML, ce qui préserve commentaires et champs inconnus (pitches…).
type RouteEdit struct {
	Orig int `json:"orig"`
	Route
}

// SectorEdit est l'état éditable d'un secteur.
type SectorEdit struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Routes      []RouteEdit `json:"routes"`
	// Photos : références à écrire, par photo. Nil = ne rien toucher ; une
	// photo absente de la liste n'est pas modifiée.
	Photos []PhotoEdit `json:"photos,omitempty"`
}

// PhotoEdit est l'état éditable des références d'une photo (identifiée par id).
// Les références absentes de la liste sont retirées du YAML (jamais le fichier image).
type PhotoEdit struct {
	ID string `json:"id"`
	// Overlay : full | badges | none (vide = full, clé retirée du YAML).
	// Nil = ne pas toucher.
	Overlay *string `json:"overlay,omitempty"`
	// TextScale : facteurs de taille du texte de la photo (forme scalaire si les
	// trois sont égaux, clé retirée s'ils valent tous 1). Nil = ne pas toucher.
	TextScale  *TextScale `json:"text_scale,omitempty"`
	References []RefEdit  `json:"references"`
}

// RefEdit est une référence à écrire. Orig est sa position dans la liste
// chargée (-1 pour une référence nouvelle) : le nœud YAML est alors réutilisé.
type RefEdit struct {
	Orig int `json:"orig"`
	Reference
}

var (
	sectorKeyOrder = []string{"name", "description", "approach", "orientation", "photos", "illustrations", "routes"}
	routeKeyOrder  = []string{"num", "name", "grade", "description", "openers", "status", "length", "pitches", "line"}
	lineKeyOrder   = []string{"photo", "points", "belays", "label", "grade_pos", "name", "name_at", "name_side", "name_size"}
	photoKeyOrder  = []string{"id", "file", "caption", "credit", "no_title", "overlay", "text_scale", "references"}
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
	doc, err := readDoc(path, modTimeNano)
	if err != nil {
		return 0, err
	}
	root := doc.Content[0]
	if err := applySector(root, e); err != nil {
		return 0, err
	}
	return writeDoc(path, doc)
}

// AddPhoto ajoute une photo à la liste photos d'un secteur (même principe).
func AddPhoto(path string, p Photo, modTimeNano int64) (int64, error) {
	defer LockSector(path)()
	doc, err := readDoc(path, modTimeNano)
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
	return writeDoc(path, doc)
}

func readDoc(path string, modTimeNano int64) (*yaml.Node, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if modTimeNano != 0 && st.ModTime().UnixNano() != modTimeNano {
		return nil, ErrConflict
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("%s : %w", filepath.Base(path), err)
	}
	if doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("%s : un secteur doit être une table YAML", filepath.Base(path))
	}
	return &doc, nil
}

func writeDoc(path string, doc *yaml.Node) (int64, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return 0, err
	}
	if err := enc.Close(); err != nil {
		return 0, err
	}
	// Garde-fou : le résultat doit rester un secteur valide.
	if err := strictUnmarshal(buf.Bytes(), &Sector{}); err != nil {
		return 0, fmt.Errorf("résultat invalide, rien n'a été écrit : %w", err)
	}
	// Toutes les écritures se font dans le dossier du secteur, par fichier
	// temporaire + renommage : un lien (.bak, fichier secteur) est remplacé et
	// jamais suivi.
	dir, base := filepath.Split(path)
	root, err := os.OpenRoot(filepath.Clean(dir))
	if err != nil {
		return 0, err
	}
	defer func() { _ = root.Close() }() // aucune écriture en attente
	mode := os.FileMode(0o644)
	var oldMTime time.Time
	if st, err := root.Stat(base); err == nil {
		mode = st.Mode().Perm()
		oldMTime = st.ModTime()
	}
	if old, err := root.ReadFile(base); err == nil {
		// la sauvegarde garde le mode du fichier d'origine (un secteur en 0600 reste privé)
		if err := safefs.WriteFile(root, base+".bak", old, mode); err != nil {
			return 0, fmt.Errorf("écriture de la sauvegarde : %w", err)
		}
	}
	w, err := safefs.Create(root, base, mode)
	if err != nil {
		return 0, err
	}
	if _, err := w.Write(buf.Bytes()); err != nil {
		w.Abort()
		return 0, err
	}
	if err := w.Commit(); err != nil {
		return 0, err
	}
	st, err := root.Stat(base)
	if err != nil {
		return 0, err
	}
	// La date de modification doit changer à chaque écriture, même sur un
	// système de fichiers à horloge grossière : c'est ce qui détecte les conflits.
	if !oldMTime.IsZero() && !st.ModTime().After(oldMTime) {
		nm := oldMTime.Add(time.Microsecond)
		if err := root.Chtimes(base, nm, nm); err != nil {
			return 0, err
		}
		if st, err = root.Stat(base); err != nil {
			return 0, err
		}
	}
	return st.ModTime().UnixNano(), nil
}

func applySector(root *yaml.Node, e SectorEdit) error {
	setStr(root, "name", e.Name, false, sectorKeyOrder)
	setStr(root, "description", e.Description, true, sectorKeyOrder)
	if err := applyPhotos(root, e.Photos); err != nil {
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
		content = append(content, n)
	}
	routes.Content = content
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
	setPoints(ln, l.Points)
	var belays []int
	for _, b := range l.Belays {
		if b >= 0 && b < len(l.Points) {
			belays = append(belays, b)
		}
	}
	if len(belays) == 0 {
		mapDel(ln, "belays")
	} else {
		_, cur := mapGet(ln, "belays")
		same := false
		if cur != nil && cur.Kind == yaml.SequenceNode && len(cur.Content) == len(belays) {
			same = true
			for i, c := range cur.Content {
				if v, err := strconv.Atoi(c.Value); err != nil || v != belays[i] {
					same = false
				}
			}
		}
		if !same {
			seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
			for _, b := range belays {
				seq.Content = append(seq.Content, scalarNode(strconv.Itoa(b), "!!int"))
			}
			mapSet(ln, "belays", seq, lineKeyOrder)
		}
	}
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

// fmtFloat formate un flottant YAML ; les entiers gardent ".0" pour rester
// des !!float (sinon yaml.v3 écrirait une étiquette explicite).
func fmtFloat(x float64) string {
	s := strconv.FormatFloat(Round4(x), 'f', -1, 64)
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
