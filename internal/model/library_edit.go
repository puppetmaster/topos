package model

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/safefs"
)

// Écritures sur une bibliothèque. Elles lisent le disque (jamais un état en
// cache), écrivent par safefs/os.Root (aucun lien suivi, jamais d'écrasement : un
// nom pris est une erreur), éditent les YAML en arbre yaml.v3 (commentaires et clés
// inconnues conservés, .bak, conflit par date de modification quand une date non
// nulle est donnée) et ne détruisent rien : un site ou un topo supprimé va dans
// <biblio>/.corbeille/.
//
// Verrous : les opérations qui créent, déplacent ou changent la composition de la
// bibliothèque tiennent LockLibrary(dir) ; l'édition d'un fichier tient LockSector
// du fichier (comme SaveSector, SaveSite…). Ordre : LockLibrary d'abord, fichiers
// ensuite, jamais l'inverse. Côté éditeur, ce sont des opérations « structurelles »
// au sens du verrou de migration (exclusif) ; les enregistrements de fichiers
// tiennent le verrou partagé.

// LockLibrary verrouille la composition de la bibliothèque dir (création,
// suppression, duplication de topos et de sites, liste de sites d'un topo).
func LockLibrary(dir string) (unlock func()) {
	return LockSector(filepath.Join(dir, LibraryFile))
}

// ErrStandalone : l'opération n'a de sens que dans une bibliothèque.
var ErrStandalone = errors.New("un topo autonome n'a qu'un seul topo : convertissez-le en bibliothèque (topo migrate --library)")

// SiteInUseError : suppression d'un site refusée parce que des topos l'utilisent.
type SiteInUseError struct {
	Site  string
	Topos []string // slugs
}

// As permet à errors.As(err, &*InvalidError) de reconnaître ce refus comme une
// donnée refusée (400 côté API) tout en gardant la liste des topos.
func (e *SiteInUseError) As(target any) bool {
	if p, ok := target.(**InvalidError); ok {
		*p = &InvalidError{Err: errors.New(e.Error())}
		return true
	}
	return false
}

func (e *SiteInUseError) Error() string {
	return fmt.Sprintf("le site %q est utilisé par le(s) topo(s) %s : retirez-le d'abord de leur liste de sites", e.Site, strings.Join(e.Topos, ", "))
}

// CreateLibrary crée une bibliothèque vide dans dir (créé si besoin) : library.yaml,
// sites/ et topos/. Refuse un dossier qui contient déjà library.yaml, topo.yaml,
// sites ou topos (rien n'est écrasé ni mélangé).
func CreateLibrary(dir, name string) error {
	name, err := ValidLibraryName(name)
	if err != nil {
		return err
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return err
	}
	for _, n := range []string{LibraryFile, "topo.yaml", SitesDir, ToposDir} {
		if _, err := os.Lstat(filepath.Join(dir, n)); err == nil {
			return fmt.Errorf("%s contient déjà %s : bibliothèque non créée", dir, n)
		}
	}
	root, err := safefs.OpenDir(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }() // rien en attente d'écriture
	defer LockLibrary(dir)()
	q, err := yaml.Marshal(name)
	if err != nil {
		return err
	}
	for _, f := range []struct{ name, data string }{
		{path.Join(SitesDir, ".gitkeep"), ""},
		{path.Join(ToposDir, ".gitkeep"), ""},
		{LibraryFile, "name: " + strings.TrimSpace(string(q)) + "\n"},
	} {
		if err := safefs.WriteFile(root, f.name, []byte(f.data), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// ValidTopoTitle vérifie le titre d'un topo et renvoie le titre nettoyé et
// l'identifiant (nom du dossier) qu'il donne.
func ValidTopoTitle(title string) (clean, slug string, err error) {
	title = strings.TrimSpace(title)
	if title == "" {
		return "", "", errors.New("le titre du topo est vide")
	}
	if err := oneLineField("titre", title, MaxTitle); err != nil {
		return "", "", err
	}
	slug = Slugify(title)
	if !ValidSlug(slug) {
		return "", "", errors.New("titre de topo invalide : il doit contenir au moins une lettre ou un chiffre")
	}
	return title, slug, nil
}

// TopoTemplate renvoie le topo.yaml d'un nouveau topo de bibliothèque.
func TopoTemplate(title string, sites []string) string {
	q, err := yaml.Marshal(title)
	t := strings.TrimSpace(string(q))
	if err != nil {
		t = fmt.Sprintf("%q", title)
	}
	return fmt.Sprintf(`title: %s
date: %s
lang: fr
grading: french        # french | uiaa | yds | font
theme: default
# cover: images/cover.jpg
authors:
  - { role: Auteur, names: [Votre nom] }
license: CC BY-NC-SA 4.0
intro: intro.md
pdf: { paper: a4, orientation: landscape }
sites: [%s]       # sites de la bibliothèque, dans l'ordre
`, t, time.Now().Format("2006-01"), strings.Join(sites, ", "))
}

// librarySites vérifie une liste de sites pour un topo : au moins un, sans
// doublon, tous présents dans la bibliothèque.
func (l *Library) checkSiteList(sites []string) error {
	if len(sites) == 0 {
		return invalidf("un topo doit garder au moins un site")
	}
	seen := map[string]bool{}
	for _, s := range sites {
		switch {
		case !ValidSlug(s) || ReservedSiteSlug(s):
			return invalidf("%q n'est pas un identifiant de site", s)
		case seen[s]:
			return invalidf("site %q en double", s)
		case !isRegular(filepath.Join(l.Dir, SitesDir, s, SiteFile)):
			return invalidf("site inconnu %q (la bibliothèque a : %s)", s, librarySiteNames(l.Dir))
		}
		seen[s] = true
	}
	return nil
}

func (l *Library) openRoot() (*os.Root, error) {
	if _, err := readLibraryMeta(l.Dir); err != nil {
		return nil, err
	}
	return os.OpenRoot(l.Dir)
}

// CreateTopo crée topos/<slug> (slug = identifiant du titre) avec topo.yaml,
// intro.md et la liste de sites donnée. Refuse un titre dont le dossier existe déjà.
// Le résultat est rechargé et vérifié ; en cas d'échec rien ne reste sur le disque.
func (l *Library) CreateTopo(title string, sites []string) (slug string, err error) {
	title, slug, err = ValidTopoTitle(title)
	if err != nil {
		return "", invalid(err)
	}
	defer LockLibrary(l.Dir)()
	if err := l.checkSiteList(sites); err != nil {
		return "", err
	}
	root, err := l.openRoot()
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }() // écritures terminées
	rel := path.Join(ToposDir, slug)
	if _, err := root.Lstat(rel); err == nil {
		return "", invalidf("un topo « %s » existe déjà (%s)", slug, rel)
	}
	fail := func(e error) (string, error) {
		_ = safefs.RemoveAll(root, rel) // le dossier que nous venons de créer
		return "", e
	}
	if err := safefs.WriteFile(root, path.Join(rel, "topo.yaml"), []byte(TopoTemplate(title, sites)), 0o644); err != nil {
		return fail(err)
	}
	if err := safefs.WriteFile(root, path.Join(rel, "intro.md"), []byte("Présentation du topo : accès, conseils.\n"), 0o644); err != nil {
		return fail(err)
	}
	if err := verifyTopo(filepath.Join(l.Dir, filepath.FromSlash(rel))); err != nil {
		return fail(fmt.Errorf("contrôle après création : %w (création annulée)", err))
	}
	return slug, nil
}

// verifyTopo charge le topo et refuse la moindre erreur de Check.
func verifyTopo(dir string) error {
	t, err := Load(dir)
	if err != nil {
		return err
	}
	for _, is := range t.Check() {
		if !is.Warning {
			return errors.New(is.String())
		}
	}
	return nil
}

// RenameTopo change le titre du topo (title de topo.yaml) ; le dossier, donc
// l'identifiant, ne change pas. Si modTimeNano != 0, topo.yaml doit avoir cette
// date (ErrConflict sinon). Renvoie la nouvelle date de modification.
func (l *Library) RenameTopo(slug, title string, modTimeNano int64) (int64, error) {
	title, _, err := ValidTopoTitle(title)
	if err != nil {
		return 0, invalid(err)
	}
	p, err := l.topoFile(slug)
	if err != nil {
		return 0, err
	}
	return renameTitle(p, title, modTimeNano)
}

// renameTitle réécrit `title:` de topo.yaml (arbre yaml.v3, .bak, atomique).
func renameTitle(p, title string, modTimeNano int64) (int64, error) {
	defer LockSector(p)()
	doc, err := readDoc(p, modTimeNano)
	if err != nil {
		return 0, err
	}
	if _, cur := mapGet(doc.Content[0], "title"); cur != nil && cur.Value == title {
		st, err := os.Stat(p)
		if err != nil {
			return 0, err
		}
		return st.ModTime().UnixNano(), nil
	}
	setStr(doc.Content[0], "title", title, false, topoKeyOrder)
	return writeDocValid(p, doc, func(b []byte) error { return strictUnmarshal(b, &Topo{}) })
}

func (l *Library) topoFile(slug string) (string, error) {
	if !ValidSlug(slug) {
		return "", invalidf("identifiant de topo %q invalide", slug)
	}
	p := filepath.Join(l.Dir, ToposDir, slug, "topo.yaml")
	if st, err := os.Lstat(filepath.Dir(p)); err != nil || !st.IsDir() {
		return "", invalidf("topo %q inconnu", slug)
	}
	if !isRegular(p) {
		return "", invalidf("topo %q : topo.yaml introuvable", slug)
	}
	return p, nil
}

// SetTopoSites remplace la liste ordonnée des sites d'un topo (ajout, retrait,
// réordonnancement en une fois) : `sites:` de topo.yaml, commentaires conservés.
// Refus de la vider, d'un doublon ou d'un site inconnu. Le topo qui en résulte n'est
// pas vérifié ici : Check dit si un site ajouté a des cotations illisibles dans son
// système. Si modTimeNano != 0, topo.yaml doit avoir cette date (ErrConflict sinon).
func (l *Library) SetTopoSites(slug string, sites []string, modTimeNano int64) (int64, error) {
	defer LockLibrary(l.Dir)()
	if _, err := l.topoFile(slug); err != nil {
		return 0, err
	}
	if err := l.checkSiteList(sites); err != nil {
		return 0, err
	}
	return SaveSiteListOrder(filepath.Join(l.Dir, ToposDir, slug), sites, modTimeNano)
}

// DeleteTopo met le topo à la corbeille de la bibliothèque (<biblio>/.corbeille/
// <horodatage>-topo-<slug> : dossier entier, build compris) ; ses sites ne sont pas
// touchés. Renvoie le chemin relatif du dossier dans la corbeille. L'API confirme le
// nom côté client (titre à retaper).
func (l *Library) DeleteTopo(slug string) (string, error) {
	if _, err := l.topoFile(slug); err != nil {
		return "", err
	}
	defer LockLibrary(l.Dir)()
	return trashDir(l.Dir, path.Join(ToposDir, slug), "topo", slug)
}

// trashDir déplace le dossier rel (sous lib) dans .corbeille/<horodatage>-<kind>-<slug>.
func trashDir(lib, rel, kind, slug string) (string, error) {
	root, err := os.OpenRoot(lib)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }() // pas d'écriture en attente
	if err := safefs.CheckNoSymlinks(root, rel); err != nil {
		return "", err
	}
	if st, err := root.Lstat(rel); err != nil {
		return "", err
	} else if !st.IsDir() {
		return "", fmt.Errorf("%s n'est pas un dossier", rel)
	}
	if err := safefs.MkdirAll(root, TrashDir, 0o755); err != nil {
		return "", err
	}
	stamp := time.Now().UTC().Format("20060102-150405")
	name := stamp + "-" + kind + "-" + slug
	for n := 2; ; n++ {
		if _, err := root.Lstat(path.Join(TrashDir, name)); errors.Is(err, fs.ErrNotExist) {
			break
		}
		if n > 1000 {
			return "", errors.New("aucun nom libre dans la corbeille")
		}
		name = fmt.Sprintf("%s-%s-%d-%s", stamp, kind, n, slug)
	}
	dst := path.Join(TrashDir, name)
	if err := root.Rename(rel, dst); err != nil {
		return "", err
	}
	return dst, nil
}

// DuplicateTopo copie le topo slug sous un nouveau titre : mêmes sites (partagés,
// jamais copiés), même introduction, images, thème et réglages ; ni build/ ni .bak.
// La copie est faite à côté puis renommée : un échec ne laisse rien. Renvoie
// l'identifiant du nouveau topo.
func (l *Library) DuplicateTopo(slug, title string) (string, error) {
	title, newSlug, err := ValidTopoTitle(title)
	if err != nil {
		return "", invalid(err)
	}
	if _, err := l.topoFile(slug); err != nil {
		return "", err
	}
	defer LockLibrary(l.Dir)()
	root, err := l.openRoot()
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }() // écritures terminées
	dst := path.Join(ToposDir, newSlug)
	if _, err := root.Lstat(dst); err == nil {
		return "", invalidf("un topo « %s » existe déjà (%s)", newSlug, dst)
	}
	var b [6]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	tmp := path.Join(ToposDir, ".copie-"+hex.EncodeToString(b[:]))
	fail := func(e error) (string, error) {
		_ = safefs.RemoveAll(root, tmp)
		return "", e
	}
	src, err := os.OpenRoot(filepath.Join(l.Dir, ToposDir, slug))
	if err != nil {
		return "", err
	}
	defer func() { _ = src.Close() }() // lecture seule
	if err := copyTree(src, root, tmp, skipTopoCopy); err != nil {
		return fail(err)
	}
	// nouveau titre dans la copie (aucun .bak : la copie n'a pas d'historique)
	tp := path.Join(tmp, "topo.yaml")
	data, err := root.ReadFile(tp)
	if err != nil {
		return fail(err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil || doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return fail(fmt.Errorf("topo.yaml de %s illisible", slug))
	}
	setStr(doc.Content[0], "title", title, false, topoKeyOrder)
	out, err := encodeDoc(&doc, func(b []byte) error { return strictUnmarshal(b, &Topo{}) })
	if err != nil {
		return fail(err)
	}
	if err := safefs.WriteFile(root, tp, out, 0o644); err != nil {
		return fail(err)
	}
	if _, err := root.Lstat(dst); err == nil {
		return fail(invalidf("un topo « %s » existe déjà (%s)", newSlug, dst))
	}
	if err := root.Rename(tmp, dst); err != nil {
		return fail(err)
	}
	if err := verifyTopo(filepath.Join(l.Dir, filepath.FromSlash(dst))); err != nil {
		_ = safefs.RemoveAll(root, dst)
		return "", fmt.Errorf("contrôle après duplication : %w (duplication annulée)", err)
	}
	return newSlug, nil
}

// skipTopoCopy : ce qu'une copie de topo ne reprend pas (sorties, sauvegardes, temporaires).
func skipTopoCopy(rel string, _ fs.DirEntry) bool {
	base := path.Base(rel)
	switch {
	case rel == "build" || rel == TrashDir || rel == ".cache":
		return true
	case strings.HasSuffix(base, ".bak"):
		return true
	case strings.HasPrefix(base, ".topo-") && strings.HasSuffix(base, ".tmp"):
		return true
	}
	return false
}

// copyTree copie le contenu de src vers dstRel (sous dst) : dossiers et fichiers
// ordinaires seulement, jamais de lien symbolique (erreur), rien n'est écrasé (dstRel
// ne doit pas exister). skip (peut être nil) écarte des chemins relatifs à src. Les
// modes sont conservés.
func copyTree(src, dst *os.Root, dstRel string, skip func(rel string, d fs.DirEntry) bool) error {
	if _, err := dst.Lstat(dstRel); err == nil {
		return fmt.Errorf("%s existe déjà : rien n'est écrasé", dstRel)
	}
	if err := safefs.MkdirAll(dst, dstRel, 0o755); err != nil {
		return err
	}
	return fs.WalkDir(src.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == "." {
			return nil
		}
		if skip != nil && skip(p, d) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		target := path.Join(dstRel, p)
		switch {
		case d.Type()&fs.ModeSymlink != 0:
			return fmt.Errorf("%w : %s (copie refusée)", safefs.ErrSymlink, filepath.Join(src.Name(), filepath.FromSlash(p)))
		case d.IsDir():
			return safefs.MkdirAll(dst, target, 0o755)
		case d.Type().IsRegular():
			f, err := src.Open(p)
			if err != nil {
				return err
			}
			defer func() { _ = f.Close() }() // lecture seule
			st, err := f.Stat()
			if err != nil {
				return err
			}
			return safefs.CopyFrom(dst, target, f, st.Mode().Perm())
		}
		return fmt.Errorf("%s : ni fichier ordinaire ni dossier", p)
	})
}

// CreateSite crée sites/<slug> dans la bibliothèque (site.yaml et un premier
// secteur) : même code que pour un topo autonome. Refuse un nom dont le dossier
// existe déjà. Aucun topo ne l'utilise tant qu'il n'est pas dans leur `sites:`.
func (l *Library) CreateSite(name, firstSector string, example bool) (slug, sectorRel string, err error) {
	defer LockLibrary(l.Dir)()
	if _, err := readLibraryMeta(l.Dir); err != nil {
		return "", "", err
	}
	return CreateSite(l.Dir, name, firstSector, example)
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
	doc, err := readDoc(p, modTimeNano)
	if err != nil {
		return 0, err
	}
	if _, cur := mapGet(doc.Content[0], "name"); cur != nil && cur.Value == name {
		st, err := os.Stat(p)
		if err != nil {
			return 0, err
		}
		return st.ModTime().UnixNano(), nil
	}
	setStr(doc.Content[0], "name", name, false, siteKeyOrder)
	return writeDocValid(p, doc, func(b []byte) error { return strictUnmarshal(b, &Site{}) })
}

// DeleteSite met le site à la corbeille de la bibliothèque. Refusé, avec la liste
// des topos (SiteInUseError), tant qu'un topo l'utilise : `sites:` de chaque
// topo.yaml est lu même si le topo est cassé.
func (l *Library) DeleteSite(slug string) (string, error) {
	if !ValidSlug(slug) || !isRegular(filepath.Join(l.Dir, SitesDir, slug, SiteFile)) {
		return "", invalidf("site %q inconnu", slug)
	}
	defer LockLibrary(l.Dir)()
	topos, err := listDirs(filepath.Join(l.Dir, ToposDir))
	if err != nil {
		return "", err
	}
	var users, unreadable []string
	for _, tn := range topos {
		tdir := filepath.Join(l.Dir, ToposDir, tn)
		_, _, sites, _, ok := peekTopo(tdir)
		if !ok && isRegular(filepath.Join(tdir, "topo.yaml")) {
			// topo.yaml existe mais ne se lit pas : on ne sait pas s'il utilise ce site
			unreadable = append(unreadable, tn)
			continue
		}
		for _, s := range sites {
			if s == slug {
				users = append(users, tn)
				break
			}
		}
	}
	if len(users) > 0 {
		return "", &SiteInUseError{Site: slug, Topos: users}
	}
	if len(unreadable) > 0 {
		return "", invalidf("suppression refusée : le fichier topos/%s/topo.yaml est illisible, on ne sait pas s'il utilise le site %q (corrigez-le d'abord)",
			strings.Join(unreadable, "/topo.yaml, topos/"), slug)
	}
	defer LockSector(filepath.Join(l.Dir, SitesDir, slug, SiteFile))() // pas d'enregistrement pendant le déplacement
	return TrashSite(l.Dir, slug)
}
