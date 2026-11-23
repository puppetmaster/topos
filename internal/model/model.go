// Package model définit les types d'un topo, leur chargement depuis le disque
// (YAML + Markdown + images) et leur validation.
//
// Les structures portent des tags yaml.v3 : un éditeur peut charger un secteur
// (LoadSector), modifier Route.Line puis le réécrire.
package model

import (
	"github.com/puppetmaster/topos/internal/grade"
)

// Topo est le topo complet (topo.yaml + secteurs).
type Topo struct {
	Title    string `yaml:"title"`
	Subtitle string `yaml:"subtitle,omitempty"`
	Date     string `yaml:"date,omitempty"`
	Lang     string `yaml:"lang,omitempty"`
	Grading  string `yaml:"grading,omitempty"`
	Theme    string `yaml:"theme,omitempty"`
	Cover    string `yaml:"cover,omitempty"`
	// CoverTitle : superposer titre et auteurs sur la couverture (défaut : oui).
	// À désactiver si l\'image de couverture contient déjà son titre.
	CoverTitle *bool      `yaml:"cover_title,omitempty"`
	Panorama   *Panorama  `yaml:"panorama,omitempty"`
	Location   *Location  `yaml:"location,omitempty"`
	Authors    []Credit   `yaml:"authors,omitempty"`
	License    string     `yaml:"license,omitempty"`
	IntroFile  string     `yaml:"intro,omitempty"`
	PDF        PDFOptions `yaml:"pdf,omitempty"`
	Order      []string   `yaml:"sectors,omitempty"`

	// Champs résolus au chargement.
	Dir     string       `yaml:"-"`
	Slug    string       `yaml:"-"`
	Intro   string       `yaml:"-"` // Markdown de intro.md
	System  grade.System `yaml:"-"`
	Sectors []*Sector    `yaml:"-"`
}

// Panorama est l'image d'ensemble.
type Panorama struct {
	Image   string `yaml:"image"`
	Caption string `yaml:"caption,omitempty"`
}

// Location : coordonnées du site (lien OpenStreetMap).
type Location struct {
	Lat float64 `yaml:"lat"`
	Lon float64 `yaml:"lon"`
}

// Credit : un rôle et ses auteurs.
type Credit struct {
	Role  string   `yaml:"role"`
	Names []string `yaml:"names"`
}

// PDFOptions : format du PDF.
type PDFOptions struct {
	Paper       string `yaml:"paper,omitempty"`       // a4 | a5
	Orientation string `yaml:"orientation,omitempty"` // landscape | portrait
}

// Sector est un secteur (sectors/<slug>.yaml).
type Sector struct {
	Name          string         `yaml:"name"`
	Description   string         `yaml:"description,omitempty"`
	Approach      string         `yaml:"approach,omitempty"`
	Orientation   string         `yaml:"orientation,omitempty"`
	Photos        []Photo        `yaml:"photos,omitempty"`
	Illustrations []Illustration `yaml:"illustrations,omitempty"`
	Routes        []*Route       `yaml:"routes"`

	// Champs résolus.
	Slug string `yaml:"-"`
	Path string `yaml:"-"` // chemin absolu du fichier YAML
}

// Photo d'un secteur sur laquelle on trace les voies.
type Photo struct {
	ID      string `yaml:"id"`
	File    string `yaml:"file"` // relatif au fichier du secteur
	Caption string `yaml:"caption,omitempty"`
	Credit  string `yaml:"credit,omitempty"`
	NoTitle bool   `yaml:"no_title,omitempty"` // la photo contient déjà son titre

	Abs    string `yaml:"-"` // chemin absolu
	Width  int    `yaml:"-"`
	Height int    `yaml:"-"`
}

// Aspect renvoie largeur/hauteur (1 si inconnu).
func (p Photo) Aspect() float64 {
	if p.Width == 0 || p.Height == 0 {
		return 1
	}
	return float64(p.Width) / float64(p.Height)
}

// Illustration décorative.
type Illustration struct {
	File    string `yaml:"file"`
	Caption string `yaml:"caption,omitempty"`
	Credit  string `yaml:"credit,omitempty"`

	Abs    string `yaml:"-"`
	Width  int    `yaml:"-"`
	Height int    `yaml:"-"`
}

// Route est une voie.
type Route struct {
	Num         string   `yaml:"num"`
	Name        string   `yaml:"name"`
	Grade       string   `yaml:"grade,omitempty"`
	Description string   `yaml:"description,omitempty"`
	Openers     []string `yaml:"openers,omitempty"`
	Status      string   `yaml:"status,omitempty"` // project | closed
	Length      int      `yaml:"length,omitempty"`
	Pitches     []Pitch  `yaml:"pitches,omitempty"`
	Line        *Line    `yaml:"line,omitempty"`

	Parsed grade.Grade `yaml:"-"`
}

// Pitch : une longueur d'une grande voie.
type Pitch struct {
	Grade  string `yaml:"grade"`
	Length int    `yaml:"length,omitempty"`
}

// Line est le tracé d'une voie sur une photo, en coordonnées normalisées
// (origine en haut à gauche), du pied au sommet.
type Line struct {
	Photo  string       `yaml:"photo,omitempty"`
	Points [][2]float64 `yaml:"points"`
	Belays []int        `yaml:"belays,omitempty"`
	Label  *[2]float64  `yaml:"label,omitempty"`
}

// ShowCoverTitle indique si le titre doit être superposé à la couverture.
func (t *Topo) ShowCoverTitle() bool { return t.CoverTitle == nil || *t.CoverTitle }

// IsProject indique une voie en projet.
func (r *Route) IsProject() bool { return r.Status == "project" }

// Sector renvoie le secteur de ce nom ou de ce slug.
func (t *Topo) Sector(key string) *Sector {
	for _, s := range t.Sectors {
		if s.Slug == key || s.Name == key {
			return s
		}
	}
	return nil
}

// Photo renvoie la photo d'identifiant id.
func (s *Sector) Photo(id string) *Photo {
	for i := range s.Photos {
		if s.Photos[i].ID == id {
			return &s.Photos[i]
		}
	}
	return nil
}

// NumRoutes renvoie le nombre de voies.
func (s *Sector) NumRoutes() int { return len(s.Routes) }

// Histogram compte les voies par bande, dans l'ordre des bandes du système puis "?".
func (t *Topo) Histogram(s *Sector) []BandCount {
	counts := map[string]int{}
	for _, r := range s.Routes {
		counts[r.Parsed.Band]++
	}
	var out []BandCount
	for _, b := range append(t.System.Bands(), grade.Unknown) {
		out = append(out, BandCount{Band: b, Count: counts[b]})
	}
	return out
}

// BandCount : nombre de voies d'une bande.
type BandCount struct {
	Band  string
	Count int
}

// Openers liste tous les ouvreurs, triés par nombre de voies décroissant puis nom.
func (t *Topo) Openers() []string {
	counts := map[string]int{}
	for _, s := range t.Sectors {
		for _, r := range s.Routes {
			for _, o := range r.Openers {
				counts[o]++
			}
		}
	}
	var names []string
	for n := range counts {
		names = append(names, n)
	}
	sortStrings(names, func(a, b string) bool {
		if counts[a] != counts[b] {
			return counts[a] > counts[b]
		}
		return a < b
	})
	return names
}
