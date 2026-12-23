package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"math"
	"strconv"

	"gopkg.in/yaml.v3"
)

// Vue d'ensemble assemblée. Un secteur découpé en sous-secteurs sans photo large de toute la falaise
// reçoit de l'éditeur une vue d'ensemble faite des photos des sous-secteurs posées côte à côte (même
// hauteur, petite marge) : chacune devient le zoom de son emplacement (Photo.Zoom), et le reste
// (cadres des zones, tracés déduits) marche comme avec une vraie photo d'ensemble.

// MontageID : identifiant de la vue d'ensemble assemblée du secteur sector.
func MontageID(sector string) string { return sector + "-ensemble" }

// MontagePlan : ce qu'assemble la vue d'ensemble d'un secteur. ID : identifiant de la vue ; Existing :
// la vue déjà assemblée (nil la première fois) ; Sources : les photos des sous-secteurs à poser, dans
// l'ordre du secteur.
type MontagePlan struct {
	ID       string
	Existing *Photo
	Sources  []*Photo
}

// PlanMontage dit ce qu'assemblerait la vue d'ensemble du secteur : les photos de sous-secteur qui ne
// sont pas découpées dans une autre photo (ou qui le sont dans la vue assemblée elle-même). Erreur si
// le secteur a une vraie vue d'ensemble (photo sans sous-secteur ni zoom, autre que la vue assemblée)
// ou aucune photo de sous-secteur à poser.
func (s *Sector) PlanMontage() (MontagePlan, error) {
	pl := MontagePlan{ID: MontageID(s.Slug)}
	for i := range s.Photos {
		p := &s.Photos[i]
		switch {
		case p.ID == pl.ID && p.Part == "" && p.Zoom == nil:
			pl.Existing = p
		case p.Part == "" && p.Zoom == nil:
			return MontagePlan{}, i18n.Errorf("le secteur a déjà une vue d'ensemble (photo %q)", p.ID)
		}
	}
	for i := range s.Photos {
		p := &s.Photos[i]
		if p.Part != "" && (p.Zoom == nil || p.Zoom.Of == pl.ID) {
			pl.Sources = append(pl.Sources, p)
		}
	}
	if len(pl.Sources) == 0 {
		return MontagePlan{}, i18n.Errorf("aucune photo de sous-secteur à assembler")
	}
	return pl, nil
}

// NeedsMontage indique que la vue d'ensemble assemblée est à faire ou à refaire : le secteur n'a pas
// de vraie vue d'ensemble et une photo de sous-secteur n'est encore placée nulle part.
func (s *Sector) NeedsMontage() bool {
	pl, err := s.PlanMontage()
	if err != nil {
		return false
	}
	for _, p := range pl.Sources {
		if p.Zoom == nil {
			return true
		}
	}
	return false
}

// zoomNode : le nœud YAML d'un zoom, en ligne ({of: …, rect: [x, y, w, h]}), cadre arrondi à 1e-4.
func zoomNode(z *Zoom) *yaml.Node {
	zn := &yaml.Node{Kind: yaml.MappingNode, Style: yaml.FlowStyle}
	setStr(zn, "of", z.Of, false, nil)
	rect := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, v := range z.Rect {
		rect.Content = append(rect.Content, &yaml.Node{Kind: yaml.ScalarNode, Value: strconv.FormatFloat(math.Round(v*1e4)/1e4, 'f', -1, 64)})
	}
	mapSet(zn, "rect", rect, nil)
	return zn
}

// ApplyMontage écrit dans le fichier du secteur (path, chargé à la date modTimeNano) la vue d'ensemble
// assemblée id (image file, relative au fichier du secteur) et la place de chaque photo posée (rects,
// par identifiant, en fractions de la vue). La vue est ajoutée en tête des photos si elle n'y est pas,
// sinon seul son fichier change ; les autres réglages des photos sont gardés.
func ApplyMontage(path, id, file string, rects map[string][4]float64, modTimeNano int64) (int64, error) {
	defer LockSector(path)()
	doc, base, err := readDoc(path, modTimeNano)
	if err != nil {
		return 0, err
	}
	root := doc.Content[0]
	photos := ensureSeq(root, "photos", sectorKeyOrder)
	var found *yaml.Node
	seen := map[string]bool{}
	for _, c := range photos.Content {
		if c.Kind != yaml.MappingNode {
			continue
		}
		_, v := mapGet(c, "id")
		if v == nil {
			continue
		}
		if v.Value == id {
			found = c
		}
		if r, ok := rects[v.Value]; ok {
			z := &Zoom{Of: id, Rect: r}
			if !z.ValidRect() {
				return 0, invalidf("photo %q : cadre %v hors de la vue d'ensemble", v.Value, r)
			}
			mapSet(c, "zoom", zoomNode(z), photoKeyOrder)
			seen[v.Value] = true
		}
	}
	for pid := range rects {
		if !seen[pid] {
			return 0, invalidf("photo %q inconnue", pid)
		}
	}
	if found != nil {
		setStr(found, "file", file, false, photoKeyOrder)
		return writeDoc(path, doc, base)
	}
	if len(photos.Content) == 1 {
		// la photo d'un tracé est implicite tant que le secteur n'en a qu'une : on l'écrit avant d'en ajouter une
		if _, pid := mapGet(photos.Content[0], "id"); pid != nil {
			explicitLinePhoto(root, pid.Value)
		}
	}
	m := &yaml.Node{Kind: yaml.MappingNode}
	setStr(m, "id", id, false, photoKeyOrder)
	setStr(m, "file", file, false, photoKeyOrder)
	photos.Content = append([]*yaml.Node{m}, photos.Content...)
	return writeDoc(path, doc, base)
}
