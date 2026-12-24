package model

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/safefs"
	"github.com/puppetmaster/topos/internal/store"
	"github.com/puppetmaster/topos/internal/store/mount"
)

// Édition des pages libres d'un site (éditeur) : création, texte et titre, ordre,
// suppression (le fichier va dans la corbeille du site). site.yaml garde ses commentaires.

// MaxPageTitle : longueur maximale du titre d'une page.
const MaxPageTitle = 120

// PagesDir : dossier des pages d'un site.
const PagesDir = "pages"

func validPageTitle(title string) (string, error) {
	t := strings.TrimSpace(title)
	if t == "" {
		return "", invalidf("titre de la page manquant")
	}
	if err := oneLineField("titre de la page", t, MaxPageTitle); err != nil {
		return "", invalid(err)
	}
	return t, nil
}

// editPages applique f à la liste `pages:` de site.yaml (nœuds YAML), puis l'écrit.
func editPages(st *Site, f func(seq *yaml.Node) error) (int64, error) {
	if st.Implicit {
		return 0, invalidf("le site implicite d'un topo hérité n'a pas de site.yaml (convertissez le topo avec « croquis migrate »)")
	}
	defer LockSector(st.Path)()
	doc, base, err := readDoc(st.Path, 0)
	if err != nil {
		return 0, err
	}
	root := doc.Content[0]
	seq := ensureSeq(root, "pages", siteKeyOrder)
	if err := f(seq); err != nil {
		return 0, err
	}
	if len(seq.Content) == 0 {
		mapDel(root, "pages")
	}
	return writeDocValid(st.Path, doc, base, func(b []byte) error { return strictUnmarshal(b, &Site{}) })
}

// pageIndex : rang de la page slug dans la liste YAML (-1 : absente).
func pageIndex(seq *yaml.Node, slug string) int {
	for i, n := range seq.Content {
		if n.Kind != yaml.MappingNode {
			continue
		}
		if _, f := mapGet(n, "file"); f != nil && pageSlug(f.Value) == slug {
			return i
		}
	}
	return -1
}

// AddSitePage crée une page vide (pages/<nom>.md, nom tiré du titre) à la fin de la
// liste et renvoie son identifiant et la nouvelle date de site.yaml.
func AddSitePage(st *Site, title string) (slug string, siteMTime int64, err error) {
	title, err = validPageTitle(title)
	if err != nil {
		return "", 0, err
	}
	base := Slugify(title)
	if base == "" {
		base = "page"
	}
	taken := map[string]bool{}
	for _, p := range st.Pages {
		taken[p.Slug] = true
	}
	slug = base
	for i := 2; taken[slug]; i++ {
		slug = fmt.Sprintf("%s-%d", base, i)
	}
	if !ValidSlug(slug) {
		return "", 0, invalidf("titre inutilisable comme nom de fichier : %q", title)
	}
	rel := path.Join(PagesDir, slug+".md")
	root, err := safefs.OpenDir(st.Dir)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = root.Close() }() // écritures terminées
	if _, err := root.Lstat(rel); err == nil {
		return "", 0, invalidf("le fichier %s existe déjà", rel)
	}
	if err := mount.MkdirAll(root, PagesDir, 0o755); err != nil {
		return "", 0, err
	}
	if err := mount.WriteFile(root, rel, nil, 0o644); err != nil {
		return "", 0, err
	}
	siteMTime, err = editPages(st, func(seq *yaml.Node) error {
		m := &yaml.Node{Kind: yaml.MappingNode}
		m.Content = append(m.Content, scalarNode("title", "!!str"), scalarNode(title, "!!str"),
			scalarNode("file", "!!str"), scalarNode(rel, "!!str"))
		seq.Content = append(seq.Content, m)
		return nil
	})
	if err != nil {
		_ = mount.Remove(root, rel) // la page n'est référencée par rien
		return "", 0, err
	}
	return slug, siteMTime, nil
}

// SaveSitePage écrit le texte de la page slug (modTimeNano : date du texte lu par le
// client, 0 : fichier absent à la lecture, donc création exclusive) et son titre ; renvoie la nouvelle date du texte et, si le
// titre a changé, celle de site.yaml (0 sinon).
func SaveSitePage(st *Site, slug, title, text string, modTimeNano int64) (textMTime, siteMTime int64, err error) {
	title, err = validPageTitle(title)
	if err != nil {
		return 0, 0, err
	}
	if len(text) > MaxPageBytes || !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return 0, 0, invalidf("texte invalide ou trop long (%d Ko au plus)", MaxPageBytes>>10)
	}
	pg := st.Page(slug)
	if pg == nil {
		return 0, 0, invalidf("page %q inconnue", slug)
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	cur, mt, err := ReadFileStable(pg.Abs)
	switch {
	case errors.Is(err, os.ErrNotExist):
		mt = 0
	case err != nil:
		return 0, 0, err
	case mt != modTimeNano && string(cur) != text:
		return 0, 0, ErrConflict // 0 : le client n'a pas vu de fichier, il ne doit pas écraser celui d'un autre
	}
	if string(cur) != text {
		base := store.Version(strconv.FormatInt(mt, 10))
		if mt == 0 {
			base = store.Absent // création exclusive
		}
		if mt, err = writeBytesV(pg.Abs, []byte(text), base); err != nil {
			return 0, 0, err
		}
	}
	if title != pg.Title {
		siteMTime, err = editPages(st, func(seq *yaml.Node) error {
			i := pageIndex(seq, slug)
			if i < 0 {
				return invalidf("page %q inconnue", slug)
			}
			setStr(seq.Content[i], "title", title, false, []string{"title", "file"})
			return nil
		})
		if err != nil {
			return 0, 0, err
		}
	}
	return mt, siteMTime, nil
}

// OrderSitePages range les pages dans l'ordre de slugs (tous, une fois chacun).
func OrderSitePages(st *Site, slugs []string) (int64, error) {
	return editPages(st, func(seq *yaml.Node) error {
		if len(slugs) != len(seq.Content) {
			return invalidf("ordre des pages : %d pages attendues", len(seq.Content))
		}
		out := make([]*yaml.Node, 0, len(slugs))
		for _, s := range slugs {
			i := pageIndex(seq, s)
			if i < 0 || slices.Contains(out, seq.Content[i]) {
				return invalidf("ordre des pages : page %q inconnue ou répétée", s)
			}
			out = append(out, seq.Content[i])
		}
		seq.Content = out
		return nil
	})
}

// DeleteSitePage retire la page slug de la liste ; son fichier part dans la corbeille
// du site (<site>/.corbeille/), d'où il peut être récupéré. Renvoie la date de site.yaml.
func DeleteSitePage(st *Site, slug string) (int64, error) {
	pg := st.Page(slug)
	if pg == nil {
		return 0, invalidf("page %q inconnue", slug)
	}
	mt, err := editPages(st, func(seq *yaml.Node) error {
		i := pageIndex(seq, slug)
		if i < 0 {
			return invalidf("page %q inconnue", slug)
		}
		seq.Content = slices.Delete(seq.Content, i, i+1)
		return nil
	})
	if err != nil {
		return 0, err
	}
	rel, err := filepath.Rel(st.Dir, pg.Abs)
	if err != nil {
		return mt, nil // liste à jour ; le fichier reste en place
	}
	root, err := safefs.OpenDir(st.Dir)
	if err != nil {
		return mt, nil
	}
	defer func() { _ = root.Close() }() // écritures terminées
	if _, err := root.Lstat(rel); err != nil {
		return mt, nil
	}
	if err := mount.MkdirAll(root, TrashDir, 0o755); err != nil {
		return mt, nil
	}
	dst := path.Join(TrashDir, time.Now().UTC().Format("20060102-150405")+"-"+path.Base(filepath.ToSlash(rel)))
	_ = mount.Rename(root, rel, dst) // échec : le fichier reste, non référencé
	return mt, nil
}

// Page renvoie la page slug du site (nil sinon).
func (st *Site) Page(slug string) *SitePage {
	for i := range st.Pages {
		if st.Pages[i].Slug == slug {
			return &st.Pages[i]
		}
	}
	return nil
}
