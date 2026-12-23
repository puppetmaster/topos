package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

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
		return nil, i18n.Errorf("%s est un topo de la bibliothèque %s : ouvrez la bibliothèque (%s)", dir, lib, lib)
	case KindLibrarySite:
		return nil, i18n.Errorf("%s est un site de la bibliothèque %s : ouvrez la bibliothèque (%s)", dir, lib, lib)
	}
	if hint := WrongDirHint(dir); hint != "" {
		return nil, fmt.Errorf("%s", hint)
	}
	return nil, i18n.Errorf("%s n'est ni un topo (topo.yaml) ni une bibliothèque (%s)", dir, LibraryFile)
}

// virtualLibrary présente le topo autonome t comme une bibliothèque d'un topo.
func virtualLibrary(t *Topo) *Library {
	l := &Library{Dir: t.Dir, Name: t.Title, Virtual: true}
	ts := &TopoSummary{Slug: t.Slug, Dir: t.Dir, Title: t.Title, Subtitle: t.Subtitle, Topo: t,
		Sectors: t.NumSectors(), peekOK: true}
	ts.MTime = t.MTime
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

// CreateSite crée un site (dossier + site.yaml + premier secteur). Topo autonome :
// sites/<slug> du topo (hérité : refusé, « croquis migrate » d'abord) ; ne touche pas à `sites:`.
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
