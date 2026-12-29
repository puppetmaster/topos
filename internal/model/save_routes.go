// Enregistrement d'un secteur : voies, tracés et réglages d'affichage.

package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"math"
	"strconv"

	"github.com/puppetmaster/topos/internal/belay"
	"gopkg.in/yaml.v3"
)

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
	if r.ID != "" { // vide : inchangé (client qui ignore le champ)
		setStr(n, "id", r.ID, false, routeKeyOrder)
	}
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
	_, ln := mapGet(n, "line")
	if ln == nil || ln.Kind != yaml.MappingNode {
		ln = &yaml.Node{Kind: yaml.MappingNode}
		mapSet(n, "line", ln, routeKeyOrder)
	}
	// La photo est implicite quand le secteur n'en a qu'une et que la clé manque.
	k, _ := mapGet(ln, "photo")
	return applyLine(ln, r.Line, k < 0 && nphotos == 1)
}

// applyLines écrit les tracés d'une voie sur les autres photos (clé lines ; liste vide :
// clé retirée). Le nœud d'un tracé déjà écrit pour la même photo est réutilisé (ses
// commentaires sont gardés).
func applyLines(n *yaml.Node, lines []*Line) error {
	if len(lines) == 0 {
		mapDel(n, "lines")
		return nil
	}
	old := map[string]*yaml.Node{}
	if _, cur := mapGet(n, "lines"); cur != nil && cur.Kind == yaml.SequenceNode {
		for _, c := range cur.Content {
			if c.Kind != yaml.MappingNode {
				continue
			}
			if _, ph := mapGet(c, "photo"); ph != nil && old[ph.Value] == nil {
				old[ph.Value] = c
			}
		}
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode}
	seen := map[string]bool{}
	for i, l := range lines {
		if l == nil || l.Photo == "" {
			return i18n.Errorf("lines %d : photo manquante", i+1)
		}
		if seen[l.Photo] {
			return i18n.Errorf("lines : deux tracés sur la photo %q", l.Photo)
		}
		seen[l.Photo] = true
		ln := old[l.Photo]
		if ln == nil {
			ln = &yaml.Node{Kind: yaml.MappingNode}
		}
		if err := applyLine(ln, l, false); err != nil {
			return i18n.Errorf("lines (photo %q) : %w", l.Photo, err)
		}
		seq.Content = append(seq.Content, ln)
	}
	mapSet(n, "lines", seq, routeKeyOrder)
	return nil
}

// applyLine écrit un tracé dans son nœud ln. implicitPhoto : ne pas écrire la clé photo
// (secteur à une seule photo, clé absente).
func applyLine(ln *yaml.Node, l *Line, implicitPhoto bool) error {
	for _, p := range l.Points {
		if math.IsNaN(p[0]) || math.IsNaN(p[1]) || math.IsInf(p[0], 0) || math.IsInf(p[1], 0) {
			return i18n.New("point invalide")
		}
	}
	if !implicitPhoto {
		setStr(ln, "photo", l.Photo, true, lineKeyOrder)
	}
	setFrom(ln, l.From)
	setPoints(ln, l.Points)
	setRef(ln, "join", l.Join)
	if err := setStarts(ln, l.Starts, len(l.Points)); err != nil {
		return err
	}
	var belays []Belay
	seenAt := map[int]bool{}
	for _, b := range l.Belays {
		if b.At < 0 || b.At >= len(l.Points) || seenAt[b.At] {
			continue
		}
		if b.Type != "" && !belay.Valid(b.Type) {
			return i18n.Errorf("type de relais %q inconnu", b.Type)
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
		return i18n.Errorf("type de relais %q inconnu", l.Top)
	}
	setStr(ln, "top", l.Top, true, lineKeyOrder)
	if l.Label == nil {
		mapDel(ln, "label")
	} else {
		setPair(ln, "label", *l.Label)
	}
	setLabels(ln, l.Labels)
	if l.GradePos == nil {
		mapDel(ln, "grade_pos")
	} else {
		setPair(ln, "grade_pos", *l.GradePos)
	}
	setPitchPos(ln, l.PitchPos)
	if l.NameOnLine {
		setScalar(ln, "name", "true", "!!bool", lineKeyOrder)
	} else {
		mapDel(ln, "name")
	}
	// 4 décimales : à 2, un nom recalé après un ajout au pied glisserait de quelques pixels à la relecture
	if l.NameAt == nil || Round4(*l.NameAt) == DefaultNameAt {
		mapDel(ln, "name_at")
	} else {
		setScalar(ln, "name_at", fmtFloat(*l.NameAt), "!!float", lineKeyOrder)
	}
	if l.NameSize != nil {
		if !ValidTextScale(*l.NameSize) {
			return i18n.Errorf("name_size %v hors de [%v, %v]", *l.NameSize, MinTextScale, MaxTextScale)
		}
	}
	if l.NameSize == nil || Round2(*l.NameSize) == 1 {
		mapDel(ln, "name_size")
	} else {
		setScalar(ln, "name_size", fmtNum(*l.NameSize), "!!float", lineKeyOrder)
	}
	if err := setLineStyle(ln, "style", l.Style, lineKeyOrder); err != nil {
		return err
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
			return i18n.Errorf("text_scale %v hors de [%v, %v]", v, MinTextScale, MaxTextScale)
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
