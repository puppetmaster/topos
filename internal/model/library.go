package model

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/safefs"
)

// Une bibliothèque réunit des sites partagés et des topos qui en choisissent :
//
//	<biblio>/library.yaml                 name (obligatoire) ; marqueur de bibliothèque
//	<biblio>/sites/<site>/site.yaml       un site (+ sectors/, images/)
//	<biblio>/topos/<topo>/topo.yaml       un topo ; « sites: » (obligatoire) liste ses sites, dans l'ordre
//	<biblio>/topos/<topo>/{intro.md,images/,theme/,build/}
//	<biblio>/.corbeille/                  sites et topos supprimés (jamais détruits)
//
// Un même site peut figurer dans plusieurs topos et n'est corrigé qu'une fois.
const (
	// LibraryFile est le fichier qui marque une bibliothèque.
	LibraryFile = "library.yaml"
	// ToposDir est le dossier (sous celui de la bibliothèque) qui contient les topos.
	ToposDir = "topos"
	// MaxLibraryName borne le nom d'une bibliothèque.
	MaxLibraryName = 120
)

// LibraryMeta est le contenu de library.yaml.
type LibraryMeta struct {
	Name string `yaml:"name"`
}

// LibraryOf indique si topoDir est le dossier d'un topo de bibliothèque
// (<biblio>/topos/<topo>, <biblio> contenant library.yaml) et renvoie la racine de
// la bibliothèque.
func LibraryOf(topoDir string) (libDir string, ok bool) {
	topoDir = filepath.Clean(topoDir)
	parent := filepath.Dir(topoDir)
	if filepath.Base(parent) != ToposDir {
		return "", false
	}
	lib := filepath.Dir(parent)
	if isRegular(filepath.Join(lib, LibraryFile)) {
		return lib, true
	}
	return "", false
}

// siteLibraryOf est LibraryOf pour le dossier d'un site (<biblio>/sites/<site>).
func siteLibraryOf(siteDir string) (libDir string, ok bool) {
	siteDir = filepath.Clean(siteDir)
	parent := filepath.Dir(siteDir)
	if filepath.Base(parent) != SitesDir {
		return "", false
	}
	lib := filepath.Dir(parent)
	if isRegular(filepath.Join(lib, LibraryFile)) {
		return lib, true
	}
	return "", false
}

func isRegular(p string) bool {
	st, err := os.Lstat(p)
	return err == nil && st.Mode().IsRegular()
}

// DirKind est la nature d'un dossier donné à la ligne de commande.
type DirKind int

// Natures de dossier reconnues par Classify.
const (
	KindUnknown     DirKind = iota // ni topo ni bibliothèque
	KindStandalone                 // topo autonome : topo.yaml (et ses sites/ ou sectors/)
	KindLibrary                    // racine de bibliothèque : library.yaml
	KindLibraryTopo                // <biblio>/topos/<topo>
	KindLibrarySite                // <biblio>/sites/<site>
)

// Classify reconnaît la nature de dir. lib est la racine de la bibliothèque pour
// KindLibraryTopo et KindLibrarySite. Un dossier qui porte à la fois library.yaml
// et topo.yaml est ambigu (erreur).
func Classify(dir string) (kind DirKind, lib string, err error) {
	dir, err = filepath.Abs(dir)
	if err != nil {
		return KindUnknown, "", err
	}
	hasLib := isRegular(filepath.Join(dir, LibraryFile))
	hasTopo := isRegular(filepath.Join(dir, "topo.yaml"))
	switch {
	case hasLib && hasTopo:
		return KindUnknown, "", fmt.Errorf("%s contient à la fois %s et topo.yaml : une bibliothèque et un topo ne partagent pas le même dossier", dir, LibraryFile)
	case hasLib:
		return KindLibrary, dir, nil
	case hasTopo:
		if l, ok := LibraryOf(dir); ok {
			return KindLibraryTopo, l, nil
		}
		return KindStandalone, "", nil
	}
	if isRegular(filepath.Join(dir, SiteFile)) {
		if l, ok := siteLibraryOf(dir); ok {
			return KindLibrarySite, l, nil
		}
	}
	return KindUnknown, "", nil
}

// WrongDirHint explique, quand dir n'est pas un topo mais autre chose que topo
// reconnaît (bibliothèque, site de bibliothèque, dossier de site), quoi donner à la
// place. Chaîne vide si rien de particulier.
func WrongDirHint(dir string) string {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	switch kind, lib, err := Classify(dir); {
	case err != nil:
		return err.Error()
	case kind == KindLibrary:
		return fmt.Sprintf("%s est une bibliothèque (%s), pas un topo : donnez un de ses topos (%s/<topo>) ou utilisez `topo build`/`topo check` sur la bibliothèque", dir, LibraryFile, filepath.Join(dir, ToposDir))
	case kind == KindLibrarySite:
		return fmt.Sprintf("%s est un site de la bibliothèque %s, pas un topo : donnez la bibliothèque ou l'un de ses topos (%s/<topo>)", dir, lib, filepath.Join(lib, ToposDir))
	}
	if isRegular(filepath.Join(dir, SiteFile)) {
		return fmt.Sprintf("%s est un dossier de site (%s), pas un topo : donnez le dossier du topo ou de la bibliothèque qui le contient", dir, SiteFile)
	}
	return ""
}

// ---------------------------------------------------------------------------
// Chargement
// ---------------------------------------------------------------------------

// TopoSummary résume un topo d'une bibliothèque. Un topo qui ne se charge pas est
// quand même présent (Err non nil, Topo nil) : un topo cassé n'empêche pas d'ouvrir
// la bibliothèque ni de corriger les autres.
type TopoSummary struct {
	Slug     string // nom du dossier
	Dir      string // <biblio>/topos/<slug>
	Title    string // titre lu dans topo.yaml (le nom du dossier si illisible)
	Subtitle string
	// SiteSlugs : « sites: » de topo.yaml, lu sans validation (présent même si le topo est cassé).
	SiteSlugs []string
	MTime     int64 // date de modification de topo.yaml (ns, 0 si absent)
	Err       error // le topo ne se charge pas
	Topo      *Topo // nil si Err != nil
	Sectors   int
	Routes    int

	peekOK bool // topo.yaml est une table YAML lisible (SiteSlugs est fiable)
}

// SiteSummary résume un site d'une bibliothèque (site cassé : Err non nil).
type SiteSummary struct {
	Slug    string
	Dir     string // <biblio>/sites/<slug>
	Name    string
	MTime   int64 // date de modification de site.yaml (ns)
	Err     error
	Site    *Site // chargé sans système de cotation (Route.Parsed vide) ; nil si Err != nil
	Sectors int
	Routes  int
	UsedBy  []string // slugs des topos qui le listent (dans l'ordre des topos)
}

// Library est une bibliothèque ouverte : ses topos et ses sites, y compris cassés.
type Library struct {
	Dir  string
	Name string
	// Virtual : bibliothèque d'un seul topo qui présente un topo autonome (voir Workspace).
	Virtual bool
	Topos   []*TopoSummary // par ordre alphabétique des dossiers
	Sites   []*SiteSummary // par ordre alphabétique des dossiers
}

// Topo renvoie le résumé du topo de ce slug (nil si inconnu).
func (l *Library) Topo(slug string) *TopoSummary {
	for _, t := range l.Topos {
		if t.Slug == slug {
			return t
		}
	}
	return nil
}

// Site renvoie le résumé du site de ce slug (nil si inconnu).
func (l *Library) Site(slug string) *SiteSummary {
	for _, s := range l.Sites {
		if s.Slug == slug {
			return s
		}
	}
	return nil
}

// UsedBy renvoie les slugs des topos qui listent le site (vide : site inutilisé).
// La liste vient de `sites:` de chaque topo.yaml, lu même si le topo est cassé.
func (l *Library) UsedBy(site string) []string {
	var out []string
	for _, t := range l.Topos {
		for _, s := range t.SiteSlugs {
			if s == site {
				out = append(out, t.Slug)
				break
			}
		}
	}
	return out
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

// ValidLibraryName vérifie le nom d'une bibliothèque et le renvoie nettoyé.
func ValidLibraryName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("le nom de la bibliothèque est vide")
	}
	if err := oneLineField("nom de la bibliothèque", name, MaxLibraryName); err != nil {
		return "", err
	}
	return name, nil
}

// OpenLibrary ouvre la bibliothèque de racine dir. Seule une bibliothèque
// inutilisable (library.yaml absent ou invalide, dossier illisible) est une erreur :
// un topo ou un site cassé est signalé dans son résumé et par Check.
func OpenLibrary(dir string) (*Library, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	meta, err := readLibraryMeta(dir)
	if err != nil {
		return nil, err
	}
	l := &Library{Dir: dir, Name: meta.Name}
	siteNames, err := listDirs(filepath.Join(dir, SitesDir))
	if err != nil {
		return nil, err
	}
	topoNames, err := listDirs(filepath.Join(dir, ToposDir))
	if err != nil {
		return nil, err
	}
	for _, n := range siteNames {
		l.Sites = append(l.Sites, loadSiteSummary(dir, n))
	}
	for _, n := range topoNames {
		l.Topos = append(l.Topos, loadTopoSummary(dir, n))
	}
	for _, s := range l.Sites {
		s.UsedBy = l.UsedBy(s.Slug)
	}
	return l, nil
}

func readLibraryMeta(dir string) (*LibraryMeta, error) {
	p, err := safefs.Resolve(dir, dir, LibraryFile)
	if err != nil {
		return nil, fmt.Errorf("%s : %w", LibraryFile, err)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			if hint := WrongDirHint(dir); hint != "" {
				return nil, errors.New(hint)
			}
			return nil, fmt.Errorf("%s n'est pas une bibliothèque (%s introuvable)", dir, LibraryFile)
		}
		return nil, err
	}
	meta := &LibraryMeta{}
	if err := strictUnmarshal(data, meta); err != nil {
		return nil, fmt.Errorf("%s : %w", LibraryFile, err)
	}
	if strings.TrimSpace(meta.Name) == "" {
		return nil, fmt.Errorf("%s : name est obligatoire", LibraryFile)
	}
	if meta.Name, err = ValidLibraryName(meta.Name); err != nil {
		return nil, fmt.Errorf("%s : %w", LibraryFile, err)
	}
	return meta, nil
}

// listDirs liste (triés) les sous-dossiers visibles de dir ; un dossier absent
// donne une liste vide. Les liens symboliques sont listés (le chargement les refuse).
func listDirs(dir string) ([]string, error) {
	st, err := os.Lstat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if st.Mode()&fs.ModeSymlink != 0 {
		return nil, fmt.Errorf("%w : %s", safefs.ErrSymlink, dir)
	}
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		if e.IsDir() || e.Type()&fs.ModeSymlink != 0 {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out, nil
}

// peekTopo lit le titre, le sous-titre et `sites:` de topo.yaml sans rien valider.
func peekTopo(dir string) (title, subtitle string, sites []string, mtime int64, ok bool) {
	// la date est celle du contenu lu (relevée avant la lecture)
	data, mtime, err := ReadFileStable(filepath.Join(dir, "topo.yaml"))
	if err != nil {
		return "", "", nil, 0, false
	}
	var v struct {
		Title    string   `yaml:"title"`
		Subtitle string   `yaml:"subtitle"`
		Sites    []string `yaml:"sites"`
	}
	err = yaml.Unmarshal(data, &v) // lecture indulgente : un type faux laisse le reste utilisable
	return v.Title, v.Subtitle, v.Sites, mtime, err == nil
}

func loadTopoSummary(lib, slug string) *TopoSummary {
	dir := filepath.Join(lib, ToposDir, slug)
	ts := &TopoSummary{Slug: slug, Dir: dir, Title: slug}
	title, sub, sites, mt, ok := peekTopo(dir)
	if title != "" {
		ts.Title = title
	}
	ts.Subtitle, ts.SiteSlugs, ts.MTime, ts.peekOK = sub, sites, mt, ok
	if st, err := os.Lstat(dir); err != nil {
		ts.Err = err
		return ts
	} else if st.Mode()&fs.ModeSymlink != 0 {
		ts.Err = fmt.Errorf("%w : %s", safefs.ErrSymlink, dir)
		return ts
	}
	if !isRegular(filepath.Join(dir, "topo.yaml")) {
		ts.Err = fmt.Errorf("topos/%s : topo.yaml introuvable (dossier qui n'est pas un topo ?)", slug)
		return ts
	}
	t, err := Load(dir)
	if err != nil {
		ts.Err = err
		return ts
	}
	ts.Topo, ts.Title = t, t.Title
	if t.MTime != 0 {
		ts.MTime = t.MTime // date du contenu chargé
	}
	ts.Sectors = t.NumSectors()
	for _, s := range t.AllSectors() {
		ts.Routes += len(s.Routes)
	}
	return ts
}

func loadSiteSummary(lib, slug string) *SiteSummary {
	dir := filepath.Join(lib, SitesDir, slug)
	ss := &SiteSummary{Slug: slug, Dir: dir, Name: slug}
	if st, err := os.Lstat(dir); err != nil {
		ss.Err = err
		return ss
	} else if st.Mode()&fs.ModeSymlink != 0 {
		ss.Err = fmt.Errorf("%w : %s", safefs.ErrSymlink, dir)
		return ss
	}
	if !ValidSlug(slug) {
		ss.Err = fmt.Errorf("sites/%s : nom de dossier de site invalide (a-z, 0-9 et « - » : renommez le dossier)", slug)
		return ss
	}
	if st, err := os.Stat(filepath.Join(dir, SiteFile)); err == nil {
		ss.MTime = st.ModTime().UnixNano()
	} else {
		ss.Err = fmt.Errorf("sites/%s : %s introuvable (dossier qui n'est pas un site ?)", slug, SiteFile)
		return ss
	}
	st, err := loadLibrarySite(lib, slug, nil, &Draft{})
	if err != nil {
		ss.Err = err
		return ss
	}
	ss.Site, ss.Name = st, st.Name
	if st.MTime != 0 {
		ss.MTime = st.MTime // date du contenu chargé
	}
	ss.Sectors = len(st.Sectors)
	ss.Routes = st.NumRoutes()
	return ss
}

// loadLibrarySite charge sites/<slug> d'une bibliothèque, confiné à son propre
// dossier. sys peut être nil (cotations non interprétées).
func loadLibrarySite(lib, slug string, t *Topo, d *Draft) (*Site, error) {
	rel := SitesDir + "/" + slug + "/" + SiteFile
	if !ValidSlug(slug) {
		return nil, fmt.Errorf("%s : identifiant de site %q invalide", rel, slug)
	}
	siteDir := filepath.Join(lib, SitesDir, slug)
	// le dossier du site est la racine de confinement : ni lui ni sites/ ne sont des liens
	for _, p := range []string{filepath.Join(lib, SitesDir), siteDir} {
		if st, err := os.Lstat(p); err != nil {
			return nil, fmt.Errorf("site %q : %w", slug, err)
		} else if st.Mode()&fs.ModeSymlink != 0 {
			return nil, fmt.Errorf("site %q : %w : %s", slug, safefs.ErrSymlink, p)
		}
	}
	sp, err := safefs.Resolve(siteDir, siteDir, SiteFile)
	if err != nil {
		return nil, refErrScope("site", rel, "fichier", SiteFile, err)
	}
	if t == nil {
		t = &Topo{} // pas de topo : cotations non interprétées
	}
	return t.readSite(siteDir, sp, slug, rel, d, "site")
}

// loadLibrarySites remplit t.Sites pour un topo de bibliothèque : `sites:` est
// obligatoire (au moins un site existant, sans doublon) ; le topo n'a ni sites/ ni
// sectors/ à lui, et tout fichier d'un site reste dans le dossier de CE site.
func (t *Topo) loadLibrarySites(dir string, d *Draft) error {
	if _, err := os.Lstat(filepath.Join(dir, SitesDir)); err == nil {
		return fmt.Errorf("un topo de bibliothèque n'a pas de dossier %s/ : ses sites sont ceux de la bibliothèque (%s) et se listent dans « sites: » de topo.yaml",
			SitesDir, filepath.Join(t.LibDir, SitesDir))
	}
	if len(globYAML(dir, "sectors")) > 0 || len(t.LegacyOrder) > 0 {
		return errors.New("un topo de bibliothèque n'a pas de secteurs à lui (sectors/, « sectors: ») : les secteurs sont dans les sites de la bibliothèque")
	}
	if ks := legacyGeoKeys(t); len(ks) > 0 {
		return fmt.Errorf("topo.yaml : « %s » appartient à un site de la bibliothèque (sites/<site>/site.yaml)", ks[0])
	}
	if len(t.SiteOrder) == 0 {
		return fmt.Errorf("topo.yaml : « sites: » est obligatoire dans une bibliothèque (au moins un site parmi %s)", librarySiteNames(t.LibDir))
	}
	seen := map[string]bool{}
	for _, slug := range t.SiteOrder {
		switch {
		case !ValidSlug(slug) || ReservedSiteSlug(slug):
			return fmt.Errorf("topo.yaml : sites : %q n'est pas un identifiant de site (a-z, 0-9 et « - »)", slug)
		case seen[slug]:
			return fmt.Errorf("topo.yaml : sites : %q en double", slug)
		}
		seen[slug] = true
		if !isRegular(filepath.Join(t.LibDir, SitesDir, slug, SiteFile)) {
			return fmt.Errorf("topo.yaml : sites : site inconnu %q (la bibliothèque a : %s)", slug, librarySiteNames(t.LibDir))
		}
		st, err := loadLibrarySite(t.LibDir, slug, t, d)
		if err != nil {
			return err
		}
		t.Sites = append(t.Sites, st)
	}
	return nil
}

// librarySiteNames liste les sites d'une bibliothèque pour un message d'erreur.
func librarySiteNames(lib string) string {
	names, _ := listDirs(filepath.Join(lib, SitesDir))
	var ok []string
	for _, n := range names {
		if isRegular(filepath.Join(lib, SitesDir, n, SiteFile)) {
			ok = append(ok, n)
		}
	}
	if len(ok) == 0 {
		return "aucun (créez-en un avec `topo new-site`)"
	}
	return strings.Join(ok, ", ")
}

// ---------------------------------------------------------------------------
// Vérification globale
// ---------------------------------------------------------------------------

// Check vérifie toute la bibliothèque : chaque topo (champs, liste de sites,
// cotations lisibles dans SON système, avec le nom du topo) et chaque site (une seule
// fois, même s'il sert à plusieurs topos). Erreurs : topo qui ne se charge pas, topo
// sans site, site inconnu, doublon, site cassé ; information (non bloquante) : site
// qu'aucun topo n'utilise.
func (l *Library) Check() []Issue {
	var out []Issue
	if l.Virtual {
		for _, ts := range l.Topos {
			if ts.Topo != nil {
				out = append(out, ts.Topo.Check()...)
			}
		}
		return out
	}
	add := func(where, f string, a ...any) {
		out = append(out, Issue{Where: where, Msg: fmt.Sprintf(f, a...)})
	}
	for _, ts := range l.Topos {
		where := "topos/" + ts.Slug
		if ts.Err != nil {
			// causes précises d'abord (liste de sites), message de chargement sinon
			refs := 0
			if ts.peekOK {
				if len(ts.SiteSlugs) == 0 {
					add(where+"/topo.yaml", "topo sans site : « sites: » est obligatoire (au moins un site de la bibliothèque)")
					refs++
				}
				seen := map[string]bool{}
				for _, s := range ts.SiteSlugs {
					switch {
					case seen[s]:
						add(where+"/topo.yaml", "site %q en double dans « sites: »", s)
						refs++
					case l.Site(s) == nil:
						add(where+"/topo.yaml", "site inconnu %q (la bibliothèque a : %s)", s, l.siteList())
						refs++
					}
					seen[s] = true
				}
			}
			if refs == 0 {
				add(where, "%v", ts.Err)
			}
		}
		if ts.Topo != nil {
			for _, is := range ts.Topo.check(scopeMeta | scopeGrade) {
				if is.scope == scopeMeta {
					is.Where = where + "/" + is.Where
				}
				out = append(out, is)
			}
		}
	}
	var loaded []*Site
	for _, ss := range l.Sites {
		if ss.Err != nil {
			add("sites/"+ss.Slug, "%v", ss.Err)
			continue
		}
		loaded = append(loaded, ss.Site)
		if len(ss.UsedBy) == 0 {
			out = append(out, Issue{Warning: true, Info: true, Where: "sites/" + ss.Slug,
				Msg: "site utilisé par aucun topo"})
		}
	}
	view := &Topo{Title: l.Name, LibDir: l.Dir, Sites: loaded}
	for _, is := range view.check(scopeData) {
		is.Where = "sites/" + is.Where
		out = append(out, is)
	}
	return out
}

func (l *Library) siteList() string {
	var n []string
	for _, s := range l.Sites {
		n = append(n, s.Slug)
	}
	if len(n) == 0 {
		return "aucun"
	}
	return strings.Join(n, ", ")
}
