package model

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/puppetmaster/topos/internal/grade"
)

// Aides utilisées par les seuls tests (déplacées hors du code de production).

// LoadSector charge un secteur d'un topo dont le dossier est le parent du
// dossier du secteur (sectors/x.yaml). sys peut être nil (cotations non interprétées).
func LoadSector(path string, sys grade.System) (*Sector, error) {
	return LoadSectorIn(filepath.Dir(filepath.Dir(path)), path, sys)
}

// LoadSectorIn charge un secteur ; les fichiers qu'il référence doivent rester
// dans topoDir. sys peut être nil (cotations non interprétées).
func LoadSectorIn(topoDir, path string, sys grade.System) (*Sector, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return LoadSectorData(topoDir, path, data, sys)
}

// LoadSectorData est LoadSectorIn pour un contenu YAML déjà lu (path ne sert
// qu'à situer le secteur et ses images).
func LoadSectorData(topoDir, path string, data []byte, sys grade.System) (*Sector, error) {
	return loadSectorData(topoDir, path, data, sys, "topo")
}

// CreateSector crée sectors/NN-slug.yaml dans le dossier du topo hérité : voir CreateSectorIn.
func CreateSector(topoDir, name string, example bool) (string, error) {
	return CreateSectorIn(topoDir, name, example)
}

// SaveTopoOrder écrit `sectors:` de topo.yaml d'un topo hérité : voir SaveOrder.
func SaveTopoOrder(topoDir string, files []string, modTimeNano int64) (int64, error) {
	return saveOrder(filepath.Join(topoDir, "topo.yaml"), topoDir, "sectors", files, modTimeNano,
		func(b []byte) error { return strictUnmarshal(b, &Topo{}) })
}

// SaveTopo réécrit topo.yaml à partir de e, en éditant l'arbre yaml.v3 : champs
// non touchés (theme, sectors, intro…), commentaires et ordre des clés sont
// conservés ; une clé réglée à vide ou à sa valeur par défaut est retirée ; une
// valeur inchangée n'est pas réécrite. Mêmes règles que le chargement (dates,
// langue, système de cotation, papier, images confinées au dossier du topo).
//
// Si e.Intro est fourni, le Markdown est écrit dans le fichier désigné par
// `intro:` (intro.md, ou un nom libre dérivé, créé avec la clé si absente), par
// safefs : atomique, avec .bak, aucun lien suivi (un fichier d'introduction qui
// est un lien symbolique est refusé). Rien n'est écrit tant que tout n'est pas
// valide.
//
// Si modTimeNano != 0, topo.yaml doit avoir cette date de modification (sinon
// ErrConflict). Renvoie la nouvelle date de modification de topo.yaml (ns).
func SaveTopo(topoDir string, e TopoEdit, modTimeNano int64) (int64, error) {
	mt, _, err := SaveTopoAt(topoDir, e, modTimeNano)
	return mt, err
}

// ExpectedPitches renvoie le nombre de longueurs que doit décrire r : celui des
// relais de son tracé effectif, sommet compris (0 : pas de tracé utilisable).
func ExpectedPitches(routes []*Route, r *Route) int {
	l, err := EffectiveLine(routes, r)
	if err != nil || l == nil {
		return 0
	}
	return len(l.PitchEnds())
}

// LoadTopo charge le topo de ce slug (erreur de chargement renvoyée telle quelle).
func (l *Library) LoadTopo(slug string) (*Topo, error) {
	if !ValidSlug(slug) {
		return nil, fmt.Errorf("identifiant de topo %q invalide", slug)
	}
	if l.Topo(slug) == nil {
		return nil, fmt.Errorf("topo %q inconnu dans la bibliothèque %q", slug, l.Name)
	}
	return Load(filepath.Join(l.Dir, ToposDir, slug))
}

// RenameSite change le nom affiché du site (name de site.yaml) ; le dossier ne
// change pas. Si modTimeNano != 0, site.yaml doit avoir cette date (ErrConflict sinon).
func (l *Library) RenameSite(slug, name string, modTimeNano int64) (int64, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return 0, invalidf("le nom du site est obligatoire")
	}
	if err := oneLineField("nom du site", name, MaxSiteName); err != nil {
		return 0, invalid(err)
	}
	if !ValidSlug(slug) || !isRegular(filepath.Join(l.Dir, SitesDir, slug, SiteFile)) {
		return 0, invalidf("site %q inconnu", slug)
	}
	p := filepath.Join(l.Dir, SitesDir, slug, SiteFile)
	defer LockSector(p)()
	doc, base, err := readDoc(p, modTimeNano)
	if err != nil {
		return 0, err
	}
	if _, cur := mapGet(doc.Content[0], "name"); cur != nil && cur.Value == name {
		return base, nil // date du contenu lu
	}
	setStr(doc.Content[0], "name", name, false, siteKeyOrder)
	return writeDocValid(p, doc, base, func(b []byte) error { return strictUnmarshal(b, &Site{}) })
}

// Check vérifie tout l'espace de travail : Topo.Check pour un topo autonome,
// Library.Check pour une bibliothèque.
func (w *Workspace) Check() []Issue { return w.Library.Check() }

// Reload relit le disque (après une écriture).
func (w *Workspace) Reload() (*Workspace, error) { return OpenWorkspace(w.Dir) }

// RenameSite change le nom affiché d'un site (pas son dossier). Un site implicite
// d'un topo hérité porte le titre du topo : refusé.
func (w *Workspace) RenameSite(slug, name string, modTimeNano int64) (int64, error) {
	if w.Standalone {
		t := w.Library.Topos[0].Topo
		st := t.Site(slug)
		switch {
		case st == nil:
			return 0, invalidf("site %q inconnu", slug)
		case st.Implicit:
			return 0, invalidf("le site implicite d'un topo hérité porte le titre du topo")
		}
	}
	l := w.Library
	if w.Standalone {
		// même fichier, même code : sites/<slug>/site.yaml du topo
		l = &Library{Dir: w.Dir}
	}
	return l.RenameSite(slug, name, modTimeNano)
}
