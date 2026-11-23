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

	"gopkg.in/yaml.v3"
)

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
}

var (
	sectorKeyOrder = []string{"name", "description", "approach", "orientation", "photos", "illustrations", "routes"}
	routeKeyOrder  = []string{"num", "name", "grade", "description", "openers", "status", "length", "pitches", "line"}
	lineKeyOrder   = []string{"photo", "points", "belays", "label"}
	photoKeyOrder  = []string{"id", "file", "caption", "credit", "no_title"}
)

// SaveSector réécrit le fichier YAML d'un secteur à partir de e, en éditant
// l'arbre yaml.v3 existant : champs non touchés, ordre des clés et commentaires
// sont conservés. Si modTimeNano != 0, le fichier doit avoir cette date de
// modification (sinon ErrConflict). L'écriture est atomique (fichier temporaire
// + renommage) et l'ancienne version est conservée dans <fichier>.bak.
// Renvoie la nouvelle date de modification (ns).
func SaveSector(path string, e SectorEdit, modTimeNano int64) (int64, error) {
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
	if old, err := os.ReadFile(path); err == nil {
		if err := os.WriteFile(path+".bak", old, 0o644); err != nil {
			return 0, fmt.Errorf("écriture de la sauvegarde : %w", err)
		}
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".topo-*.tmp")
	if err != nil {
		return 0, err
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // sans effet après le Rename
	if _, err := tmp.Write(buf.Bytes()); err != nil {
		_ = tmp.Close() // l'erreur d'écriture prime
		return 0, err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close() // l'erreur de synchronisation prime
		return 0, err
	}
	if err := tmp.Close(); err != nil {
		return 0, err
	}
	mode := os.FileMode(0o644)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}
	if err := os.Chmod(tmp.Name(), mode); err != nil {
		return 0, err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return 0, err
	}
	st, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return st.ModTime().UnixNano(), nil
}

func applySector(root *yaml.Node, e SectorEdit) error {
	setStr(root, "name", e.Name, false, sectorKeyOrder)
	setStr(root, "description", e.Description, true, sectorKeyOrder)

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
	return nil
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
