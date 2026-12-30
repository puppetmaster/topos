package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"fmt"
	"reflect"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// SectorDiff : différences lisibles entre deux versions d'un secteur (historique,
// propositions à valider) : champs du secteur, voies ajoutées, supprimées,
// renumérotées ou modifiées (avec la liste de ce qui a changé), photos et annotations.
type SectorDiff struct {
	Fields      []string     `json:"fields"`      // champs du secteur modifiés (nom, description…)
	Added       []RouteRef   `json:"added"`       // voies ajoutées
	Removed     []RouteRef   `json:"removed"`     // voies supprimées
	Renumbered  []Renumber   `json:"renumbered"`  // même voie, autre numéro
	Changed     []RouteDelta `json:"changed"`     // voies modifiées
	Photos      []string     `json:"photos"`      // photos ajoutées ou retirées (« + id », « − id »)
	Annotations []string     `json:"annotations"` // photos dont les annotations ont changé
}

// RouteRef : une voie (numéro et nom).
type RouteRef struct {
	Num  string `json:"num"`
	Name string `json:"name"`
}

// Renumber : voie renumérotée.
type Renumber struct {
	From string `json:"from"`
	To   string `json:"to"`
	Name string `json:"name"`
}

// RouteDelta : voie modifiée et ce qui a changé (libellés lisibles).
type RouteDelta struct {
	RouteRef
	What []string `json:"what"`
}

// Empty indique qu'aucune différence n'a été relevée.
func (d SectorDiff) Empty() bool {
	return len(d.Fields)+len(d.Added)+len(d.Removed)+len(d.Renumbered)+len(d.Changed)+len(d.Photos)+len(d.Annotations) == 0
}

// Summary : résumé d'une ligne (« 2 voies ajoutées, 1 modifiée, description »).
func (d SectorDiff) Summary() string {
	var parts []string
	plural := func(n int, one, many string) string {
		if n == 1 {
			return "1 " + one
		}
		return fmt.Sprintf("%d %s", n, many)
	}
	if n := len(d.Added); n > 0 {
		parts = append(parts, plural(n, "voie ajoutée", "voies ajoutées"))
	}
	if n := len(d.Changed); n > 0 {
		parts = append(parts, plural(n, "voie modifiée", "voies modifiées"))
	}
	if n := len(d.Removed); n > 0 {
		parts = append(parts, plural(n, "voie supprimée", "voies supprimées"))
	}
	if n := len(d.Renumbered); n > 0 {
		parts = append(parts, plural(n, "voie renumérotée", "voies renumérotées"))
	}
	parts = append(parts, d.Fields...)
	if len(d.Photos) > 0 {
		parts = append(parts, "photos")
	}
	if len(d.Annotations) > 0 {
		parts = append(parts, "annotations")
	}
	if len(parts) == 0 {
		return "aucun changement de contenu"
	}
	return strings.Join(parts, ", ")
}

// parseSectorLoose lit un secteur sans contrôle ni résolution de chemins (une
// version passée peut référencer des images disparues). Vide : secteur vide.
func parseSectorLoose(b []byte) (*Sector, error) {
	var s Sector
	if len(strings.TrimSpace(string(b))) == 0 {
		return &s, nil
	}
	if err := yaml.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	return &s, nil
}

// DiffSector compare deux versions d'un fichier secteur (old ou new vides : secteur
// créé ou supprimé). Les voies sont appariées par numéro ; une voie disparue et une
// voie apparue de même nom sont une renumérotation.
func DiffSector(old, new []byte) (SectorDiff, error) {
	a, err := parseSectorLoose(old)
	if err != nil {
		return SectorDiff{}, i18n.Errorf("ancienne version : %w", err)
	}
	b, err := parseSectorLoose(new)
	if err != nil {
		return SectorDiff{}, i18n.Errorf("nouvelle version : %w", err)
	}
	d := SectorDiff{}
	for _, f := range []struct {
		label  string
		va, vb string
	}{
		{"nom", a.Name, b.Name}, {"description", a.Description, b.Description}, {"accès", a.Approach, b.Approach},
		{"orientation", a.Orientation, b.Orientation}, {"départ", yamlOf(a.Foot), yamlOf(b.Foot)}, {"avertissement", a.Warning, b.Warning},
		{"abréviation", a.Abbr, b.Abbr}, {"mise en page PDF", a.PDFLayout, b.PDFLayout}, {"photos du PDF", a.PDFPhotos, b.PDFPhotos},
		{"sauts de page", strings.Join(a.PageBreaks, ","), strings.Join(b.PageBreaks, ",")},
	} {
		if strings.TrimSpace(f.va) != strings.TrimSpace(f.vb) {
			d.Fields = append(d.Fields, f.label)
		}
	}
	if !reflect.DeepEqual(illFiles(a), illFiles(b)) {
		d.Fields = append(d.Fields, "illustrations")
	}
	if yamlOf(a.Borders) != yamlOf(b.Borders) {
		d.Fields = append(d.Fields, "voies voisines")
	}
	// photos et annotations
	pa, pb := map[string]*Photo{}, map[string]*Photo{}
	for i := range a.Photos {
		pa[a.Photos[i].ID] = &a.Photos[i]
	}
	for i := range b.Photos {
		pb[b.Photos[i].ID] = &b.Photos[i]
		if _, ok := pa[b.Photos[i].ID]; !ok {
			d.Photos = append(d.Photos, "+ "+b.Photos[i].ID)
		}
	}
	for i := range a.Photos {
		id := a.Photos[i].ID
		p2, ok := pb[id]
		if !ok {
			d.Photos = append(d.Photos, "− "+id)
			continue
		}
		// fichier, légende, crédit, sous-secteur, zoom… : tout sauf les annotations et le schéma, comptés à part
		x, y := a.Photos[i], *p2
		if yamlOf(cleanSchema(x.Schema)) != yamlOf(cleanSchema(y.Schema)) && !slices.Contains(d.Fields, "schéma") {
			d.Fields = append(d.Fields, "schéma")
		}
		x.Annotations, y.Annotations, x.Schema, y.Schema = nil, nil, nil, nil
		if yamlOf(x) != yamlOf(y) {
			d.Photos = append(d.Photos, "≠ "+id)
		}
		if !reflect.DeepEqual(cleanAnnotations(a.Photos[i].Annotations), cleanAnnotations(p2.Annotations)) {
			d.Annotations = append(d.Annotations, id)
		}
	}
	if len(d.Photos) == 0 && len(a.Photos) == len(b.Photos) {
		for i := range a.Photos {
			if a.Photos[i].ID != b.Photos[i].ID {
				d.Fields = append(d.Fields, "ordre des photos")
				break
			}
		}
	}
	// voies
	ra, rb := map[string]*Route{}, map[string]*Route{}
	for _, r := range a.Routes {
		ra[r.Num] = r
	}
	for _, r := range b.Routes {
		rb[r.Num] = r
	}
	var added, removed []*Route
	for _, r := range b.Routes {
		if _, ok := ra[r.Num]; !ok {
			added = append(added, r)
		}
	}
	for _, r := range a.Routes {
		r2, ok := rb[r.Num]
		if !ok {
			removed = append(removed, r)
			continue
		}
		if w := routeChanges(r, r2); len(w) > 0 {
			d.Changed = append(d.Changed, RouteDelta{RouteRef{r2.Num, r2.Name}, w})
		}
	}
	// renumérotations : même nom (non vide) des deux côtés
	used := map[*Route]bool{}
	for _, rm := range removed {
		for _, ad := range added {
			if !used[ad] && rm.Name != "" && rm.Name == ad.Name {
				used[ad], used[rm] = true, true
				d.Renumbered = append(d.Renumbered, Renumber{From: rm.Num, To: ad.Num, Name: ad.Name})
				if w := routeChanges(rm, ad); len(w) > 0 {
					d.Changed = append(d.Changed, RouteDelta{RouteRef{ad.Num, ad.Name}, w})
				}
				break
			}
		}
	}
	for _, r := range added {
		if !used[r] {
			d.Added = append(d.Added, RouteRef{r.Num, r.Name})
		}
	}
	for _, r := range removed {
		if !used[r] {
			d.Removed = append(d.Removed, RouteRef{r.Num, r.Name})
		}
	}
	// repli : une différence que les rubriques ci-dessus ne nomment pas (mise en forme du YAML exclue)
	if d.Empty() && yamlOf(a) != yamlOf(b) {
		d.Fields = append(d.Fields, "autres changements")
	}
	return d, nil
}

// yamlOf : la forme canonique d'une valeur (champs vides omis), pour comparer sans tenir compte de nil ou vide.
func yamlOf(v any) string {
	b, err := yaml.Marshal(v)
	if err != nil {
		return fmt.Sprintf("%#v", v)
	}
	return string(b)
}

func illFiles(s *Sector) []string {
	var out []string
	for _, il := range s.Illustrations {
		out = append(out, il.File+"|"+il.Caption+"|"+il.Credit)
	}
	return out
}

// routeChanges : ce qui diffère entre deux versions d'une voie (libellés lisibles).
func routeChanges(a, b *Route) []string {
	var w []string
	if a.Name != b.Name {
		w = append(w, "nom")
	}
	if a.Grade != b.Grade {
		w = append(w, "cotation "+orDash(a.Grade)+" → "+orDash(b.Grade))
	}
	if strings.TrimSpace(a.Description) != strings.TrimSpace(b.Description) {
		w = append(w, "description")
	}
	if strings.Join(a.Openers, ", ") != strings.Join(b.Openers, ", ") {
		w = append(w, "ouvreurs")
	}
	if a.Status != b.Status {
		w = append(w, "statut")
	}
	if a.Length != b.Length {
		w = append(w, "longueur")
	}
	if strings.TrimSpace(a.Warning) != strings.TrimSpace(b.Warning) {
		w = append(w, "avertissement")
	}
	if !reflect.DeepEqual(a.Pitches, b.Pitches) {
		w = append(w, "longueurs")
	}
	if !reflect.DeepEqual(a.Choice, b.Choice) {
		w = append(w, "voie choisie")
	}
	w = append(w, lineChanges(a.Line, b.Line, "")...)
	// tracés sur les autres photos, comparés photo par photo
	extra := func(r *Route) map[string]*Line {
		m := map[string]*Line{}
		for _, l := range r.Lines {
			if l != nil && m[l.Photo] == nil {
				m[l.Photo] = l
			}
		}
		return m
	}
	ea, eb := extra(a), extra(b)
	var photos []string
	for _, r := range []*Route{a, b} {
		for _, l := range r.Lines {
			if l != nil && !slices.Contains(photos, l.Photo) {
				photos = append(photos, l.Photo)
			}
		}
	}
	for _, p := range photos {
		w = append(w, lineChanges(ea[p], eb[p], " (photo "+p+")")...)
	}
	return w
}

// lineChanges : ce qui diffère entre deux versions d'un tracé ; suffix précise la photo.
func lineChanges(la, lb *Line, suffix string) []string {
	var w []string
	switch {
	case la == nil && lb != nil:
		w = append(w, "tracé ajouté"+suffix)
	case la != nil && lb == nil:
		w = append(w, "tracé retiré"+suffix)
	case la != nil && lb != nil:
		if !reflect.DeepEqual(roundPts(la.Points), roundPts(lb.Points)) || !reflect.DeepEqual(la.Nodes, lb.Nodes) || la.Photo != lb.Photo || !reflect.DeepEqual(la.From, lb.From) || !reflect.DeepEqual(la.Join, lb.Join) || !sameStarts(la.Starts, lb.Starts) || !reflect.DeepEqual(la.Style, lb.Style) {
			w = append(w, "tracé"+suffix)
		}
		if !reflect.DeepEqual(la.Belays, lb.Belays) || la.Top != lb.Top {
			w = append(w, "relais"+suffix)
		}
		if !reflect.DeepEqual(la.Label, lb.Label) || !slices.Equal(la.Labels, lb.Labels) || !reflect.DeepEqual(la.GradePos, lb.GradePos) || !reflect.DeepEqual(la.PitchPos, lb.PitchPos) ||
			la.NameOnLine != lb.NameOnLine || !reflect.DeepEqual(la.NameAt, lb.NameAt) || la.NameSide != lb.NameSide || !reflect.DeepEqual(la.NameSize, lb.NameSize) {
			w = append(w, "étiquettes"+suffix)
		}
	}
	return w
}

// sameStarts : mêmes autres départs, aux arrondis près.
func sameStarts(a, b []Start) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].At != b[i].At || !reflect.DeepEqual(roundPts(a[i].Points), roundPts(b[i].Points)) {
			return false
		}
	}
	return true
}

func orDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func roundPts(pts [][2]float64) [][2]float64 {
	out := make([][2]float64, len(pts))
	for i, p := range pts {
		out[i] = [2]float64{Round4(p[0]), Round4(p[1])}
	}
	return out
}
