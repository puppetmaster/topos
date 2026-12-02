package model

// Tracés d'une voie sur plusieurs photos. Une voie a son tracé principal (Line) et,
// au besoin, des tracés sur d'autres photos du secteur (Lines), un au plus par photo :
// une voie à la jonction de deux photos se trace sur les deux.
//
// Le code qui travaille photo par photo (rendu, départs communs, éditeur) prend une
// vue de la photo (RoutesOnPhoto) : des copies des voies dont Line est le tracé sur
// cette photo. Il n'a pas à connaître Lines.

// AllLines renvoie les tracés de la voie : Line d'abord, puis Lines (sans les nil).
func (r *Route) AllLines() []*Line {
	var out []*Line
	if r.Line != nil {
		out = append(out, r.Line)
	}
	for _, l := range r.Lines {
		if l != nil {
			out = append(out, l)
		}
	}
	return out
}

// LineOn renvoie le tracé de la voie sur la photo (nil si elle n'y est pas tracée).
// Le premier trouvé l'emporte (Check signale les doublons).
func (r *Route) LineOn(photo string) *Line {
	for _, l := range r.AllLines() {
		if l.Photo == photo {
			return l
		}
	}
	return nil
}

// Drawn indique si la voie a au moins un tracé utilisable (2 points ou plus).
func (r *Route) Drawn() bool {
	for _, l := range r.AllLines() {
		if len(l.Points) >= 2 {
			return true
		}
	}
	return false
}

// LinePhotos renvoie les photos sur lesquelles la voie est tracée, dans l'ordre de
// ses tracés, sans doublon.
func (r *Route) LinePhotos() []string {
	var out []string
	seen := map[string]bool{}
	for _, l := range r.AllLines() {
		if !seen[l.Photo] {
			seen[l.Photo] = true
			out = append(out, l.Photo)
		}
	}
	return out
}

// RoutesOnPhoto renvoie la vue des voies sur une photo : une copie de chaque voie
// (dans le même ordre), dont Line est son tracé sur cette photo (nil sinon) et Lines
// vide. Les tracés sont partagés avec les voies d'origine (pas copiés) : les
// modifier modifie la voie.
func RoutesOnPhoto(routes []*Route, photo string) []*Route {
	out := make([]*Route, len(routes))
	for i, r := range routes {
		c := *r
		c.Line, c.Lines = r.LineOn(photo), nil
		out[i] = &c
	}
	return out
}

// routePhotos renvoie les photos tracées par au moins une voie, dans l'ordre d'apparition.
func routePhotos(routes []*Route) []string {
	var out []string
	seen := map[string]bool{}
	for _, r := range routes {
		for _, p := range r.LinePhotos() {
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	return out
}

// AlignFromAll applique AlignFrom photo par photo : chaque tracé à départ commun est
// recollé sur le relais de la référence tracée sur la même photo. Renvoie le nombre de
// tracés déplacés.
func AlignFromAll(routes []*Route) int {
	n := 0
	for _, p := range routePhotos(routes) {
		n += AlignFrom(RoutesOnPhoto(routes, p))
	}
	return n
}
