// Enregistrement d'un secteur : photos, ordre, illustrations, longueurs, références.

package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"math"
	"slices"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// lineRef renvoie l'identifiant de la photo retirée sur laquelle la voie n trace
// encore (line ou lines), "" sinon. Sans clé photo, le tracé principal est sur
// l'unique photo d'avant (before) quand il n'y en avait qu'une.
func lineRef(n *yaml.Node, removed map[string]bool, before []string) string {
	if len(removed) == 0 {
		return ""
	}
	if _, seq := mapGet(n, "lines"); seq != nil && seq.Kind == yaml.SequenceNode {
		for _, c := range seq.Content {
			if _, ph := mapGet(c, "photo"); ph != nil && removed[ph.Value] {
				return ph.Value
			}
		}
	}
	_, ln := mapGet(n, "line")
	if ln == nil || ln.Kind != yaml.MappingNode {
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
			return nil, nil, i18n.Errorf("photo %q inconnue", id)
		}
		if kept[id] {
			return nil, nil, i18n.Errorf("photo %q en double dans l'ordre", id)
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
	// une vue d'ensemble retirée : ses zooms deviennent des photos indépendantes (zoom.of serait orphelin)
	for _, n := range content {
		if _, z := mapGet(n, "zoom"); z != nil {
			if _, of := mapGet(z, "of"); of != nil && removed[of.Value] {
				mapDel(n, "zoom")
			}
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
				return i18n.Errorf("illustration %d : référence d'origine %d invalide", i+1, ie.Orig)
			}
			used[ie.Orig] = true
			n = old[ie.Orig]
		} else {
			n = &yaml.Node{Kind: yaml.MappingNode}
		}
		if n.Kind != yaml.MappingNode {
			return i18n.Errorf("illustration %d : n'est pas une table YAML", i+1)
		}
		if ie.File == "" {
			return i18n.Errorf("illustration %d : file manquant", i+1)
		}
		setStr(n, "file", ie.File, false, illKeyOrder)
		setStr(n, "caption", strings.TrimSpace(ie.Caption), true, illKeyOrder)
		setStr(n, "credit", strings.TrimSpace(ie.Credit), true, illKeyOrder)
		place := Illustration{Place: ie.Place}.EffPlace()
		if ie.Place != "" && !slices.Contains(IllustrationPlaces, ie.Place) && !slices.Contains(illustrationLegacyPlaces, ie.Place) {
			return i18n.Errorf("illustration %d : emplacement %q inconnu", i+1, ie.Place)
		}
		if place == "auto" {
			place = ""
		}
		w := math.Round(ie.Width)
		if w != 0 && !(w >= IllustrationWidthMin && w <= IllustrationWidthMax) {
			return i18n.Errorf("illustration %d : largeur %v hors de %v à %v %%", i+1, ie.Width, IllustrationWidthMin, IllustrationWidthMax)
		}
		setStr(n, "place", place, true, illKeyOrder)
		setStr(n, "route", strings.TrimSpace(ie.Route), true, illKeyOrder)
		if w == IllustrationWidthColumn {
			mapDel(n, "width")
		} else {
			mapSet(n, "width", scalarNode(strconv.Itoa(int(w)), "!!int"), illKeyOrder)
		}
		switch ie.Side {
		case "", "right":
			mapDel(n, "side")
		case "left":
			setStr(n, "side", "left", true, illKeyOrder)
		default:
			return i18n.Errorf("illustration %d : côté %q inconnu", i+1, ie.Side)
		}
		for _, k := range []string{"size", "scale", "offset"} {
			mapDel(n, k)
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

// oneLine remplace les sauts de ligne par des espaces (texte court d'une longueur).
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// applyPitches écrit les longueurs de la voie n (liste vide : clé retirée).
func applyPitches(n *yaml.Node, list []PitchEdit) error {
	if len(list) > MaxPitches {
		return i18n.Errorf("trop de longueurs (%d au plus)", MaxPitches)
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
			return i18n.Errorf("longueur %d : cotation manquante", i+1)
		}
		if pe.Length < 0 || pe.Length > MaxPitchLength {
			return i18n.Errorf("longueur %d : longueur hors de [0, %d] m", i+1, MaxPitchLength)
		}
		var pn *yaml.Node
		if pe.Orig >= 0 {
			if pe.Orig >= len(old) || used[pe.Orig] {
				return i18n.Errorf("longueur %d : référence d'origine %d invalide", i+1, pe.Orig)
			}
			used[pe.Orig] = true
			pn = old[pe.Orig]
		} else {
			pn = &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
		}
		if pn.Kind != yaml.MappingNode {
			return i18n.Errorf("longueur %d : n'est pas une table YAML", i+1)
		}
		if pe.Bolts < 0 || pe.Bolts > MaxPitchBolts {
			return i18n.Errorf("longueur %d : dégaines hors de [0, %d]", i+1, MaxPitchBolts)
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
			return i18n.Errorf("photo %q inconnue", pe.ID)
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
		if pe.Part != nil {
			pt := strings.TrimSpace(*pe.Part)
			if err := ValidPart(pt); err != nil {
				return i18n.Errorf("photo %q : part : %w", pe.ID, err)
			}
			setStr(pn, "part", pt, true, photoKeyOrder)
		}
		if pe.Overlay != nil {
			if !ValidOverlay(*pe.Overlay) {
				return i18n.Errorf("photo %q : overlay %q inconnu (full|lines|badges|none)", pe.ID, *pe.Overlay)
			}
			setStr(pn, "overlay", *pe.Overlay, true, photoKeyOrder) // vide : automatique, clé retirée
		}
		if pe.PDFSide != nil {
			if *pe.PDFSide != "" && !slices.Contains(PhotoSides, *pe.PDFSide) {
				return i18n.Errorf("photo %q : pdf_side %q inconnu (left|right)", pe.ID, *pe.PDFSide)
			}
			setStr(pn, "pdf_side", *pe.PDFSide, true, photoKeyOrder)
		}
		if pe.LineStyle != nil {
			if err := setLineStyle(pn, "line_style", pe.LineStyle, photoKeyOrder); err != nil {
				return i18n.Errorf("photo %q : %w", pe.ID, err)
			}
		}
		if pe.TextScale != nil {
			if err := setTextScale(pn, *pe.TextScale); err != nil {
				return i18n.Errorf("photo %q : %w", pe.ID, err)
			}
		}
		if err := applyReferences(pn, pe.References); err != nil {
			return i18n.Errorf("photo %q : %w", pe.ID, err)
		}
		if pe.Annotations != nil {
			if err := setAnnotations(pn, *pe.Annotations, photoKeyOrder); err != nil {
				return i18n.Errorf("photo %q : %w", pe.ID, err)
			}
		}
		if pe.Schema != nil {
			if err := setSchema(pn, *pe.Schema); err != nil {
				return i18n.Errorf("photo %q : %w", pe.ID, err)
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
				return i18n.Errorf("référence %d : référence d'origine %d invalide", i+1, re.Orig)
			}
			used[re.Orig] = true
			n = old[re.Orig]
		} else {
			n = &yaml.Node{Kind: yaml.MappingNode}
		}
		if n.Kind != yaml.MappingNode {
			return i18n.Errorf("référence %d : n'est pas une table YAML", i+1)
		}
		if re.File == "" {
			return i18n.Errorf("référence %d : file manquant", i+1)
		}
		o := re.EffOpacity()
		if !(o >= 0 && o <= 1) {
			return i18n.Errorf("référence %d : opacité hors [0,1]", i+1)
		}
		t := re.EffTransform()
		for _, v := range t {
			if math.IsNaN(v) || math.IsInf(v, 0) {
				return i18n.Errorf("référence %d : calage invalide", i+1)
			}
		}
		if !(t[2] > 0) {
			return i18n.Errorf("référence %d : l'échelle doit être > 0", i+1)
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
