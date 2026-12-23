package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"cmp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Sous-secteurs. Un secteur très large se découpe en zones nommées sans cesser d'être un
// seul secteur (nom, description, approche, interdiction et liste de voies communs) : une
// photo qui porte un nom (Photo.Part) est la vue zoomée d'un sous-secteur ; les photos sans
// nom sont la vue d'ensemble. Les voies d'un sous-secteur sont celles tracées sur ses photos :
// aucune plage de numéros à tenir à jour, une renumérotation ne change rien.

// MaxPartLen : longueur maximale (en caractères) d'un nom de sous-secteur.
const MaxPartLen = 60

// ValidPart vérifie un nom de sous-secteur : vide (vue d'ensemble), ou une ligne d'au plus
// MaxPartLen caractères, sans caractère de contrôle ni espace autour.
func ValidPart(s string) error {
	if !utf8.ValidString(s) {
		return i18n.New("texte invalide (UTF-8 attendu)")
	}
	if utf8.RuneCountInString(s) > MaxPartLen {
		return i18n.Errorf("%d caractères au plus", MaxPartLen)
	}
	if strings.TrimSpace(s) != s {
		return i18n.New("espaces en trop au début ou à la fin")
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return i18n.New("une seule ligne, sans caractère de contrôle")
		}
	}
	return nil
}

// Part est un sous-secteur : son nom, ses photos (dans l'ordre du secteur) et ses voies
// (dans l'ordre du secteur).
type Part struct {
	Name   string
	Photos []*Photo
	Routes []*Route
}

// HasParts indique qu'au moins une photo du secteur porte un nom de sous-secteur.
func (s *Sector) HasParts() bool {
	for i := range s.Photos {
		if s.Photos[i].Part != "" {
			return true
		}
	}
	return false
}

// Parts découpe le secteur en sous-secteurs. overview : les photos sans nom (vue d'ensemble) ;
// parts : un sous-secteur par nom, dans l'ordre de leur première photo ; nil si aucune photo
// n'est nommée. Une voie est dans chaque sous-secteur dont une photo porte son tracé (2 points
// au moins) : une voie tracée dans deux zones est dans les deux listes. Une voie qui n'est
// tracée sur aucune de ces photos (sans tracé, ou tracée seulement sur la vue d'ensemble) suit
// la voie qui la précède ; en tête de liste, elle va au premier sous-secteur.
func (s *Sector) Parts() (overview []*Photo, parts []Part) {
	idx := map[string]int{}   // nom -> sous-secteur
	photo := map[string]int{} // id de photo -> sous-secteur
	for i := range s.Photos {
		p := &s.Photos[i]
		if p.Part == "" {
			overview = append(overview, p)
			continue
		}
		n, ok := idx[p.Part]
		if !ok {
			n = len(parts)
			idx[p.Part] = n
			parts = append(parts, Part{Name: p.Part})
		}
		parts[n].Photos = append(parts[n].Photos, p)
		photo[p.ID] = n
	}
	if len(parts) == 0 {
		return overview, nil
	}
	last := 0
	for _, r := range s.Routes {
		var on []int
		for _, l := range r.AllLines() {
			if n, ok := photo[l.Photo]; ok && len(l.Points) >= 2 && !slices.Contains(on, n) {
				on = append(on, n)
			}
		}
		if len(on) == 0 {
			on = []int{last}
		} else {
			last = slices.Max(on)
		}
		for _, n := range on {
			parts[n].Routes = append(parts[n].Routes, r)
		}
	}
	return overview, parts
}

// PartZone : la place d'un sous-secteur sur une photo de la vue d'ensemble. Rect : [x, y, w, h]
// en fractions de la photo, le cadre qui couvre tous les zooms du sous-secteur pris sur elle.
type PartZone struct {
	Part string
	Rect [4]float64
}

// PartZones : les sous-secteurs dont une photo est un zoom de la photo of, dans l'ordre de
// Parts ; nil s'il n'y en a pas. Les zooms d'un même sous-secteur se fondent en un cadre ; deux
// cadres voisins qui se recouvrent un peu sont recoupés (voir splitZones), pour le dessin.
func (s *Sector) PartZones(of string) []PartZone {
	var out []PartZone
	at := map[string]int{}
	for i := range s.Photos {
		p := &s.Photos[i]
		if p.Part == "" || p.Zoom == nil || p.Zoom.Of != of || !p.Zoom.ValidRect() {
			continue
		}
		r := p.Zoom.Rect
		n, ok := at[p.Part]
		if !ok {
			at[p.Part] = len(out)
			out = append(out, PartZone{Part: p.Part, Rect: r})
			continue
		}
		o := out[n].Rect
		x0, y0 := min(o[0], r[0]), min(o[1], r[1])
		x1, y1 := max(o[0]+o[2], r[0]+r[2]), max(o[1]+o[3], r[1]+r[3])
		out[n].Rect = [4]float64{x0, y0, x1 - x0, y1 - y0}
	}
	splitZones(out)
	return out
}

// splitZones recoupe les cadres pour les dessiner sur la vue d'ensemble : deux zooms
// voisins qui se recouvrent un peu (moins de la moitié du plus étroit) se partagent la bande
// commune en son milieu : un seul trait les sépare.
func splitZones(out []PartZone) {
	order := make([]int, len(out))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(out[a].Rect[0], out[b].Rect[0]) })
	for k, i := range order {
		for _, j := range order[k+1:] {
			a, b := &out[i].Rect, &out[j].Rect
			over := a[0] + a[2] - b[0]
			vert := min(a[1]+a[3], b[1]+b[3]) - max(a[1], b[1])
			if over <= 0 || vert <= 0 || b[0]+b[2] <= a[0]+a[2] || over >= min(a[2], b[2])/2 {
				continue
			}
			mid := b[0] + over/2
			a[2] = mid - a[0]
			b[2] = b[0] + b[2] - mid
			b[0] = mid
		}
	}
}
