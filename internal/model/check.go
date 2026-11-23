package model

import (
	"fmt"
	"os"
	"path/filepath"
)

// Issue est un problème détecté par Check.
type Issue struct {
	Warning bool
	Where   string
	Msg     string
}

func (i Issue) String() string {
	lvl := "erreur"
	if i.Warning {
		lvl = "avertissement"
	}
	return fmt.Sprintf("%s: %s: %s", lvl, i.Where, i.Msg)
}

// Check valide le topo : numéros en double, images manquantes, cotations
// illisibles, points hors [0,1], photo inconnue…
func (t *Topo) Check() []Issue {
	var out []Issue
	errf := func(where, f string, a ...any) { out = append(out, Issue{false, where, fmt.Sprintf(f, a...)}) }
	warnf := func(where, f string, a ...any) { out = append(out, Issue{true, where, fmt.Sprintf(f, a...)}) }

	if t.Title == "" {
		errf("topo.yaml", "title est obligatoire")
	}
	exists := func(where, abs string) {
		if _, err := os.Stat(abs); err != nil {
			errf(where, "image introuvable : %s", abs)
		}
	}
	if t.Cover != "" {
		exists("topo.yaml", filepath.Join(t.Dir, t.Cover))
	} else {
		warnf("topo.yaml", "pas de cover")
	}
	if t.Panorama != nil {
		exists("topo.yaml", filepath.Join(t.Dir, t.Panorama.Image))
	}
	switch t.PDF.Paper {
	case "a4", "a5":
	default:
		errf("topo.yaml", "pdf.paper %q inconnu (a4|a5)", t.PDF.Paper)
	}
	switch t.PDF.Orientation {
	case "landscape", "portrait":
	default:
		errf("topo.yaml", "pdf.orientation %q inconnue (landscape|portrait)", t.PDF.Orientation)
	}
	if len(t.Sectors) == 0 {
		errf("topo.yaml", "aucun secteur")
	}
	slugs := map[string]string{}
	for _, s := range t.Sectors {
		where := filepath.Base(s.Path)
		if s.Name == "" {
			errf(where, "name est obligatoire")
		}
		if prev, dup := slugs[s.Slug]; dup {
			errf(where, "identifiant de secteur %q déjà utilisé par %s", s.Slug, prev)
		}
		slugs[s.Slug] = where
		ids := map[string]bool{}
		for _, p := range s.Photos {
			if p.ID == "" {
				errf(where, "photo %s sans id", p.File)
			}
			if ids[p.ID] {
				errf(where, "photo id %q en double", p.ID)
			}
			ids[p.ID] = true
			exists(where, p.Abs)
		}
		for _, il := range s.Illustrations {
			exists(where, il.Abs)
		}
		nums := map[string]bool{}
		for _, r := range s.Routes {
			rw := fmt.Sprintf("%s voie %q", where, r.Num)
			if r.Num == "" {
				errf(where, "voie %q sans num", r.Name)
			}
			if nums[r.Num] {
				errf(rw, "numéro en double")
			}
			nums[r.Num] = true
			if r.Name == "" {
				errf(rw, "name est obligatoire")
			}
			if _, ok := t.System.Parse(r.Grade); !ok {
				errf(rw, "cotation illisible %q (système %s)", r.Grade, t.System.Name())
			}
			for _, p := range r.Pitches {
				if _, ok := t.System.Parse(p.Grade); !ok {
					errf(rw, "cotation de longueur illisible %q", p.Grade)
				}
			}
			switch r.Status {
			case "", "project", "closed":
			default:
				errf(rw, "status %q inconnu (project|closed)", r.Status)
			}
			l := r.Line
			if l == nil {
				continue
			}
			if l.Photo == "" || !ids[l.Photo] {
				errf(rw, "line.photo %q inconnue", l.Photo)
			}
			if len(l.Points) < 2 {
				errf(rw, "line.points doit contenir au moins 2 points")
			}
			for i, p := range l.Points {
				if p[0] < 0 || p[0] > 1 || p[1] < 0 || p[1] > 1 {
					errf(rw, "point %d hors [0,1] : %v", i, p)
				}
			}
			for _, b := range l.Belays {
				if b < 0 || b >= len(l.Points) {
					errf(rw, "relais %d hors des points", b)
				}
			}
			if l.Label != nil && (l.Label[0] < 0 || l.Label[0] > 1 || l.Label[1] < 0 || l.Label[1] > 1) {
				errf(rw, "line.label hors [0,1]")
			}
		}
	}
	return out
}
