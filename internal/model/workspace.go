package model

import (
	"fmt"
	"path/filepath"
)

// Workspace est la vue uniforme de ce que l'éditeur ouvre : une bibliothèque de
// topos et de sites, ou — pour qu'un seul code serve les deux — un topo autonome
// présenté comme une bibliothèque d'un seul topo avec ses sites (Standalone). Un
// topo autonome est lu et écrit exactement comme avant : ses sites restent dans son
// dossier et rien n'est converti.
type Workspace struct {
	// Standalone : topo autonome (Library.Virtual est vrai). Les opérations qui
	// créent, suppriment ou dupliquent un topo y répondent ErrStandalone.
	Standalone bool
	// Dir : dossier ouvert (celui du topo autonome, la racine de la bibliothèque).
	Dir     string
	Library *Library
}

// OpenWorkspace ouvre dir : une racine de bibliothèque (library.yaml) ou un topo
// autonome (topo.yaml, format à sites ou hérité). Un topo ou un site de
// bibliothèque est refusé avec l'indication du dossier à donner à la place. Un topo
// autonome qui ne se charge pas est une erreur (comme Load).
func OpenWorkspace(dir string) (*Workspace, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	kind, lib, err := Classify(dir)
	if err != nil {
		return nil, err
	}
	switch kind {
	case KindLibrary:
		l, err := OpenLibrary(dir)
		if err != nil {
			return nil, err
		}
		return &Workspace{Dir: dir, Library: l}, nil
	case KindStandalone:
		t, err := Load(dir)
		if err != nil {
			return nil, err
		}
		return &Workspace{Standalone: true, Dir: dir, Library: virtualLibrary(t)}, nil
	case KindLibraryTopo:
		return nil, fmt.Errorf("%s est un topo de la bibliothèque %s : ouvrez la bibliothèque (%s)", dir, lib, lib)
	case KindLibrarySite:
		return nil, fmt.Errorf("%s est un site de la bibliothèque %s : ouvrez la bibliothèque (%s)", dir, lib, lib)
	}
	if hint := WrongDirHint(dir); hint != "" {
		return nil, fmt.Errorf("%s", hint)
	}
	return nil, fmt.Errorf("%s n'est ni un topo (topo.yaml) ni une bibliothèque (%s)", dir, LibraryFile)
}

// virtualLibrary présente le topo autonome t comme une bibliothèque d'un topo.
func virtualLibrary(t *Topo) *Library {
	l := &Library{Dir: t.Dir, Name: t.Title, Virtual: true}
	ts := &TopoSummary{Slug: t.Slug, Dir: t.Dir, Title: t.Title, Subtitle: t.Subtitle, Topo: t,
		Sectors: t.NumSectors(), peekOK: true}
	_, _, _, ts.MTime, _ = peekTopo(t.Dir)
	for _, st := range t.Sites {
		ts.SiteSlugs = append(ts.SiteSlugs, st.Slug)
		ss := &SiteSummary{Slug: st.Slug, Dir: st.Dir, Name: st.Name, Site: st, Sectors: len(st.Sectors),
			Routes: st.NumRoutes(), UsedBy: []string{t.Slug}}
		ts.Routes += ss.Routes
		l.Sites = append(l.Sites, ss)
	}
	l.Topos = []*TopoSummary{ts}
	return l
}

// Check vérifie tout l'espace de travail : Topo.Check pour un topo autonome,
// Library.Check pour une bibliothèque.
func (w *Workspace) Check() []Issue { return w.Library.Check() }

// Reload relit le disque (après une écriture).
func (w *Workspace) Reload() (*Workspace, error) { return OpenWorkspace(w.Dir) }

// CreateSite crée un site (dossier + site.yaml + premier secteur). Topo autonome :
// sites/<slug> du topo (hérité : refusé, « topo migrate » d'abord) ; ne touche pas à `sites:`.
func (w *Workspace) CreateSite(name, firstSector string, example bool) (slug, sectorRel string, err error) {
	if w.Standalone {
		defer LockSector(filepath.Join(w.Dir, "topo.yaml"))()
		return CreateSite(w.Dir, name, firstSector, example)
	}
	return w.Library.CreateSite(name, firstSector, example)
}

// DeleteSite met un site à la corbeille. Topo autonome : règles de DeleteSite
// (jamais le dernier site ni un site implicite). Bibliothèque : refusé tant qu'un
// topo l'utilise (SiteInUseError).
func (w *Workspace) DeleteSite(slug string) (string, error) {
	if w.Standalone {
		return DeleteSite(w.Library.Topos[0].Topo, slug, 0)
	}
	return w.Library.DeleteSite(slug)
}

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

// RenameTopo change le titre du topo (pas son dossier).
func (w *Workspace) RenameTopo(slug, title string, modTimeNano int64) (int64, error) {
	if w.Standalone {
		if slug != w.Library.Topos[0].Slug {
			return 0, invalidf("topo %q inconnu", slug)
		}
		title, _, err := ValidTopoTitle(title)
		if err != nil {
			return 0, invalid(err)
		}
		return renameTitle(filepath.Join(w.Dir, "topo.yaml"), title, modTimeNano)
	}
	return w.Library.RenameTopo(slug, title, modTimeNano)
}

// SetTopoSites règle la liste ordonnée des sites d'un topo. Topo autonome : seul
// l'ordre peut changer (ajouter ou retirer un site, c'est créer ou supprimer son dossier).
func (w *Workspace) SetTopoSites(slug string, sites []string, modTimeNano int64) (int64, error) {
	if !w.Standalone {
		return w.Library.SetTopoSites(slug, sites, modTimeNano)
	}
	ts := w.Library.Topos[0]
	if slug != ts.Slug {
		return 0, invalidf("topo %q inconnu", slug)
	}
	if len(sites) != len(ts.SiteSlugs) {
		return 0, invalidf("topo autonome : la liste ne peut que réordonner ses sites (%d) ; créez ou supprimez un site pour en changer le nombre", len(ts.SiteSlugs))
	}
	have := map[string]bool{}
	for _, s := range ts.SiteSlugs {
		have[s] = true
	}
	seen := map[string]bool{}
	for _, s := range sites {
		if !have[s] || seen[s] {
			return 0, invalidf("site %q inconnu ou en double", s)
		}
		seen[s] = true
	}
	return SaveSiteListOrder(w.Dir, sites, modTimeNano)
}

// CreateTopo, DeleteTopo et DuplicateTopo n'existent que dans une bibliothèque.
func (w *Workspace) CreateTopo(title string, sites []string) (string, error) {
	if w.Standalone {
		return "", ErrStandalone
	}
	return w.Library.CreateTopo(title, sites)
}

// DeleteTopo : voir Library.DeleteTopo.
func (w *Workspace) DeleteTopo(slug string) (string, error) {
	if w.Standalone {
		return "", ErrStandalone
	}
	return w.Library.DeleteTopo(slug)
}

// DuplicateTopo : voir Library.DuplicateTopo.
func (w *Workspace) DuplicateTopo(slug, title string) (string, error) {
	if w.Standalone {
		return "", ErrStandalone
	}
	return w.Library.DuplicateTopo(slug, title)
}
