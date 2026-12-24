package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/safefs"
)

// Move est un fichier déplacé par la migration (chemins relatifs au dossier du
// topo, séparateur « / »).
type Move struct{ From, To string }

// MigratePlan est le plan de conversion d'un topo hérité (sectors/ à la racine)
// en topo à sites (un seul site). Il est calculé sans rien écrire (PlanMigrate),
// puis appliqué par Apply.
type MigratePlan struct {
	Dir  string // dossier du topo (absolu)
	Slug string // dossier du nouveau site : sites/<Slug>/
	Name string // nom du site (titre du topo)

	// Moves : fichiers secteurs puis images référencées uniquement par les secteurs
	// ou par le panorama déplacé.
	Moves []Move
	// Rewrites : chemins d'images réécrits (image restée à la racine parce qu'elle
	// sert aussi ailleurs : couverture, introduction), un message par fichier YAML.
	Rewrites []string
	// Kept : images référencées par des secteurs ET ailleurs, laissées en place.
	Kept []string
	// Unreferenced : images que rien ne référence, laissées en place.
	Unreferenced []string
	// Routes : nombre de voies, vérifié après la conversion.
	Routes int // nombre de voies, vérifié après la conversion

	siteRel   string // sites/<slug>
	topoData  []byte // nouveau topo.yaml
	topoMTime int64  // date de topo.yaml au moment du plan : changée, la conversion est refusée (ErrConflict)
	topoOld   []byte
	siteData  []byte            // site.yaml
	sectorOut map[string][]byte // ancien chemin relatif -> contenu réécrit (absent : déplacé tel quel)
}

var mdImageRe = regexp.MustCompile(`!\[[^\]]*\]\(\s*<?([^)\s>]+)`)

// sectorRefNodes renvoie les scalaires `file` d'un secteur : photos, images de
// référence et illustrations.
func sectorRefNodes(root *yaml.Node) []*yaml.Node {
	var out []*yaml.Node
	add := func(m *yaml.Node) {
		if m.Kind != yaml.MappingNode {
			return
		}
		if _, f := mapGet(m, "file"); f != nil && f.Kind == yaml.ScalarNode {
			out = append(out, f)
		}
	}
	seq := func(m *yaml.Node, key string) []*yaml.Node {
		if _, v := mapGet(m, key); v != nil && v.Kind == yaml.SequenceNode {
			return v.Content
		}
		return nil
	}
	for _, p := range seq(root, "photos") {
		add(p)
		if p.Kind == yaml.MappingNode {
			for _, r := range seq(p, "references") {
				add(r)
			}
		}
	}
	for _, il := range seq(root, "illustrations") {
		add(il)
	}
	return out
}

// PlanMigrate calcule la conversion du topo hérité de dir. Il vérifie tout ce
// qui peut l'être avant de toucher au disque : le topo se charge et passe Check
// sans erreur, il est bien au format hérité, la cible n'existe pas, aucun
// fichier à déplacer n'est un lien symbolique.
func PlanMigrate(dir string) (*MigratePlan, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	t, err := Load(dir)
	if err != nil {
		return nil, err
	}
	if len(t.Sites) != 1 || !t.Sites[0].Implicit {
		return nil, i18n.New("ce topo est déjà au format à sites : rien à convertir")
	}
	for _, is := range t.Check() {
		if !is.Warning {
			return nil, i18n.Errorf("le topo est invalide, corrigez-le avant de le convertir (croquis check) : %s", is)
		}
	}
	slug := Slugify(t.Title)
	if !ValidSlug(slug) || ReservedSiteSlug(slug) {
		return nil, i18n.Errorf("le titre %q ne donne pas un identifiant de site utilisable (%q) ; modifiez le titre", t.Title, slug)
	}
	siteRel := path.Join(SitesDir, slug)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }() // lecture seule
	if _, err := root.Lstat(SitesDir); err == nil {
		return nil, i18n.Errorf("%s existe déjà : conversion refusée (rien n'est écrasé)", SitesDir)
	}
	p := &MigratePlan{Dir: dir, Slug: slug, Name: t.Title, siteRel: siteRel, sectorOut: map[string][]byte{}}
	for _, s := range t.Sites[0].Sectors {
		p.Routes += len(s.Routes)
	}
	rel := func(abs string) string {
		r, err := filepath.Rel(dir, abs)
		if err != nil {
			return ""
		}
		return filepath.ToSlash(r)
	}

	// fichiers secteurs : ceux de `sectors:` et tous ceux de sectors/ (brouillons non listés)
	secFiles := legacySectorFiles(dir, t.Sites[0].Sectors, rel)

	// images référencées par les secteurs, par le panorama, et « ailleurs »
	secDocs := map[string]*yaml.Node{}
	secRefs := map[string][]*yaml.Node{}
	refd := map[string]bool{} // P référencé par un secteur ou le panorama
	for _, f := range secFiles {
		if err := safefs.CheckNoSymlinks(root, f); err != nil {
			return nil, err
		}
		doc, _, err := readDoc(filepath.Join(dir, filepath.FromSlash(f)), 0)
		if err != nil {
			return nil, err
		}
		secDocs[f] = doc
		secRefs[f] = sectorRefNodes(doc.Content[0])
		for _, n := range secRefs[f] {
			abs, err := safefs.Resolve(dir, filepath.Dir(filepath.Join(dir, filepath.FromSlash(f))), n.Value)
			if err != nil {
				return nil, refErr(f, "file", n.Value, err)
			}
			refd[rel(abs)] = true
		}
	}
	topoDoc, topoMT, err := readDoc(filepath.Join(dir, "topo.yaml"), 0)
	if err != nil {
		return nil, err
	}
	p.topoMTime = topoMT
	if p.topoOld, _, err = ReadFileStable(filepath.Join(dir, "topo.yaml")); err != nil {
		return nil, err
	}
	top := topoDoc.Content[0]
	var panoImg *yaml.Node
	panoP := ""
	if _, pm := mapGet(top, "panorama"); pm != nil && pm.Kind == yaml.MappingNode {
		if _, im := mapGet(pm, "image"); im != nil && im.Kind == yaml.ScalarNode && im.Value != "" {
			panoImg = im
			abs, err := safefs.Resolve(dir, dir, im.Value)
			if err != nil {
				return nil, refErr("topo.yaml", "panorama.image", im.Value, err)
			}
			panoP = rel(abs)
			refd[panoP] = true
		}
	}
	elsewhere := imagesUsedElsewhere(dir, t, rel)
	moved := map[string]bool{}
	var imgs []string
	for r := range refd {
		if elsewhere[r] {
			p.Kept = append(p.Kept, r)
			continue
		}
		if err := safefs.CheckNoSymlinks(root, r); err != nil {
			return nil, err
		}
		if st, err := root.Lstat(r); err != nil || !st.Mode().IsRegular() {
			return nil, i18n.Errorf("image %s introuvable ou irrégulière : conversion refusée", r)
		}
		moved[r] = true
		imgs = append(imgs, r)
	}
	sort.Strings(p.Kept)
	sort.Strings(imgs)

	// déplacements : secteurs, puis images ; réécriture des chemins des secteurs
	for _, f := range secFiles {
		p.Moves = append(p.Moves, Move{f, path.Join(siteRel, f)})
	}
	for _, r := range imgs {
		p.Moves = append(p.Moves, Move{r, path.Join(siteRel, r)})
	}
	rewrite := func(where string, node *yaml.Node, oldDirAbs, newDirRel string) error {
		abs, err := safefs.Resolve(dir, oldDirAbs, node.Value)
		if err != nil {
			return refErr(where, "file", node.Value, err)
		}
		target := rel(abs)
		if moved[target] {
			target = path.Join(siteRel, target)
		}
		nv, err := filepath.Rel(filepath.FromSlash(newDirRel), filepath.FromSlash(target))
		if err != nil {
			return err
		}
		nv = filepath.ToSlash(nv)
		if path.Clean(node.Value) != nv {
			p.Rewrites = append(p.Rewrites, fmt.Sprintf("%s : %s → %s", where, node.Value, nv))
			node.Value = nv
			return errChanged
		}
		return nil
	}
	for _, f := range secFiles {
		changed := false
		oldDir := filepath.Dir(filepath.Join(dir, filepath.FromSlash(f)))
		newDir := path.Dir(path.Join(siteRel, f))
		for _, n := range secRefs[f] {
			if err := rewrite(path.Join(siteRel, f), n, oldDir, newDir); errors.Is(err, errChanged) {
				changed = true
			} else if err != nil {
				return nil, err
			}
		}
		if changed {
			b, err := encodeDoc(secDocs[f], func(b []byte) error { return strictUnmarshal(b, &Sector{}) })
			if err != nil {
				return nil, err
			}
			p.sectorOut[f] = b
		}
	}

	// site.yaml : nom du topo, puis location, panorama et sectors de topo.yaml
	// (clé et valeur déplacées avec leurs commentaires)
	siteDoc := &yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode}}}
	sm := siteDoc.Content[0]
	setStr(sm, "name", t.Title, false, siteKeyOrder)
	for _, key := range []string{"location", "parking", "foot", "panorama", "sectors"} {
		if i, v := mapGet(top, key); i >= 0 {
			sm.Content = append(sm.Content, top.Content[i], v)
			mapDel(top, key)
		}
	}
	if panoImg != nil {
		if err := rewrite("site.yaml", panoImg, dir, siteRel); err != nil && !errors.Is(err, errChanged) {
			return nil, err
		}
	}
	if p.siteData, err = encodeDoc(siteDoc, func(b []byte) error { return strictUnmarshal(b, &Site{}) }); err != nil {
		return nil, err
	}
	if p.topoData, err = encodeDoc(topoDoc, func(b []byte) error { return strictUnmarshal(b, &Topo{}) }); err != nil {
		return nil, err
	}

	p.Unreferenced = unreferencedImages(dir, rel, func(r string) bool { return refd[r] || elsewhere[r] })
	return p, nil
}

// legacySectorFiles : fichiers secteurs d'un topo sans sites, relatifs à dir et triés : ceux de `sectors:`
// et tous ceux de sectors/ (brouillons non listés).
func legacySectorFiles(dir string, sectors []*Sector, rel func(string) string) []string {
	secSet := map[string]bool{}
	var secFiles []string
	for _, s := range sectors {
		if r := rel(s.Path); !secSet[r] {
			secSet[r] = true
			secFiles = append(secFiles, r)
		}
	}
	for _, f := range globYAML(dir, SectorsDir) {
		if r := filepath.ToSlash(f); !secSet[r] {
			secSet[r] = true
			secFiles = append(secFiles, r)
		}
	}
	sort.Strings(secFiles)
	return secFiles
}

// imagesUsedElsewhere : images qu'un fichier autre qu'un secteur ou le panorama utilise (couverture,
// bannière, formes images de cover_design, introduction et ses traductions) ; elles restent en place.
func imagesUsedElsewhere(dir string, t *Topo, rel func(string) string) map[string]bool {
	elsewhere := map[string]bool{}
	for _, abs := range []string{t.CoverAbs, t.BannerAbs} {
		if abs != "" {
			elsewhere[rel(abs)] = true
		}
	}
	if t.CoverDesign != nil {
		for _, sh := range t.CoverDesign.Shapes {
			if sh.Abs != "" {
				elsewhere[rel(sh.Abs)] = true
			}
		}
	}
	mdImages := func(file, text string) {
		idir := dir
		if abs, err := safefs.Resolve(dir, dir, file); err == nil {
			idir = filepath.Dir(abs)
		}
		for _, m := range mdImageRe.FindAllStringSubmatch(text, -1) {
			if abs, err := safefs.Resolve(dir, idir, m[1]); err == nil {
				elsewhere[rel(abs)] = true
			}
		}
	}
	if t.Intro != "" && t.IntroFile != "" {
		mdImages(t.IntroFile, t.Intro)
	}
	for lang, f := range t.IntroTr {
		if t.IntroFile != "" {
			mdImages(TranslatedPath(t.IntroFile, lang), f.Text)
		}
	}
	return elsewhere
}

// unreferencedImages : images de dir que rien ne référence (used rend faux), hors build, corbeille, .git,
// sites et thème ; triées.
func unreferencedImages(dir string, rel func(string) string, used func(string) bool) []string {
	var out []string
	skip := map[string]bool{"build": true, TrashDir: true, ".git": true, SitesDir: true, "theme": true}
	_ = filepath.WalkDir(dir, func(fp string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		r := rel(fp)
		if d.IsDir() {
			if r != "." && (skip[r] || strings.HasPrefix(d.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type().IsRegular() && IsRaster(d.Name()) && !used(r) {
			out = append(out, r)
		}
		return nil
	})
	sort.Strings(out)
	return out
}

// migrateHook : point d'arrêt des tests (échec simulé après les déplacements).
var migrateHook func() error

var errChanged = i18n.New("chemin réécrit")

// Describe décrit le plan (sortie de --dry-run).
func (p *MigratePlan) Describe() string {
	var b strings.Builder
	fmt.Fprintf(&b, "nouveau site : %s/ (name : %q)\n", p.siteRel, p.Name)
	b.WriteString("site.yaml : name, puis location, panorama et sectors repris de topo.yaml (commentaires conservés)\n")
	for _, m := range p.Moves {
		fmt.Fprintf(&b, "déplacer %s → %s\n", m.From, m.To)
	}
	for _, r := range p.Rewrites {
		fmt.Fprintf(&b, "réécrire le chemin d'image %s\n", r)
	}
	for _, k := range p.Kept {
		fmt.Fprintf(&b, "laissée en place (utilisée aussi ailleurs) : %s\n", k)
	}
	for _, u := range p.Unreferenced {
		fmt.Fprintf(&b, "laissée en place (non référencée) : %s\n", u)
	}
	b.WriteString("restent en place : topo.yaml (sans location, panorama ni sectors), couverture, introduction, thème, build, .corbeille et les fichiers .bak\n")
	return b.String()
}

// Apply convertit le topo : tout est refait à l'envers si une étape échoue
// (aucun fichier n'est jamais écrasé : la cible n'existait pas). Le résultat est
// rechargé et contrôlé avant de rendre la main.
func (p *MigratePlan) Apply() (err error) {
	root, err := os.OpenRoot(p.Dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }() // écritures terminées
	var undo []func() error
	defer func() {
		if err == nil {
			return
		}
		var failed []error
		for i := len(undo) - 1; i >= 0; i-- {
			if e := undo[i](); e != nil {
				failed = append(failed, e)
			}
		}
		if len(failed) > 0 { // l'annulation elle-même a échoué : le dossier peut rester à moitié converti
			err = i18n.Errorf("%w ; annulation incomplète, vérifiez le dossier : %w", err, errors.Join(failed...))
		}
	}()
	mkdirs := func(dir string) error { // crée dir, mémorise ce qui est nouveau
		var fresh []string
		for d := dir; d != "." && d != "/" && d != ""; d = path.Dir(d) {
			if _, e := root.Lstat(d); e == nil {
				break
			}
			fresh = append(fresh, d)
		}
		if err := safefs.MkdirAll(root, dir, 0o755); err != nil {
			return err
		}
		for i := len(fresh) - 1; i >= 0; i-- { // l'annulation (en sens inverse) retire d'abord le plus profond
			d := fresh[i]
			undo = append(undo, func() error { return root.Remove(d) })
		}
		return nil
	}
	if _, e := root.Lstat(p.siteRel); e == nil {
		return i18n.Errorf("%s existe déjà : conversion refusée", p.siteRel)
	}
	if err := mkdirs(p.siteRel); err != nil {
		return err
	}
	if err := safefs.WriteFile(root, path.Join(p.siteRel, SiteFile), p.siteData, 0o644); err != nil {
		return err
	}
	undo = append(undo, func() error { return root.Remove(path.Join(p.siteRel, SiteFile)) })
	for _, m := range p.Moves {
		if _, e := root.Lstat(m.To); e == nil {
			return i18n.Errorf("%s existe déjà : conversion refusée", m.To)
		}
		if err := mkdirs(path.Dir(m.To)); err != nil {
			return err
		}
		if err := root.Rename(m.From, m.To); err != nil {
			return i18n.Errorf("déplacement de %s : %w", m.From, err)
		}
		from, to := m.From, m.To
		undo = append(undo, func() error { return root.Rename(to, from) })
		if b, ok := p.sectorOut[from]; ok {
			orig, e := root.ReadFile(to)
			if e != nil {
				return e
			}
			if err := safefs.WriteFile(root, to, b, 0o644); err != nil {
				return err
			}
			undo = append(undo, func() error { return safefs.WriteFile(root, to, orig, 0o644) })
		}
	}
	if migrateHook != nil {
		if err := migrateHook(); err != nil {
			return err
		}
	}
	// topo.yaml : sans location, parking, foot, panorama ni sectors (ancienne version dans topo.yaml.bak)
	if _, err := writeBytes(filepath.Join(p.Dir, "topo.yaml"), p.topoData, p.topoMTime); err != nil {
		return err
	}
	undo = append(undo, func() error { return safefs.WriteFile(root, "topo.yaml", p.topoOld, 0o644) })
	// sectors/ vide (hors .bak) : retiré, il ne sert plus à rien
	if ents, e := fs.ReadDir(root.FS(), SectorsDir); e == nil && len(ents) == 0 {
		if e := root.Remove(SectorsDir); e == nil {
			undo = append(undo, func() error { return root.Mkdir(SectorsDir, 0o755) })
		}
	}
	// le résultat doit se charger, valider, et contenir les mêmes voies
	t, err := Load(p.Dir)
	if err != nil {
		return i18n.Errorf("contrôle après conversion : %w (conversion annulée)", err)
	}
	for _, is := range t.Check() {
		if !is.Warning {
			return i18n.Errorf("contrôle après conversion : %s (conversion annulée)", is)
		}
	}
	n := 0
	for _, s := range t.AllSectors() {
		n += len(s.Routes)
	}
	if len(t.Sites) != 1 || t.Sites[0].Implicit || n != p.Routes {
		return i18n.Errorf("contrôle après conversion : %d site(s), %d voie(s) au lieu de %d (conversion annulée)", len(t.Sites), n, p.Routes)
	}
	return nil
}

// Migrate planifie puis applique la conversion de dir (dryRun : plan seul).
func Migrate(dir string, dryRun bool) (*MigratePlan, error) {
	p, err := PlanMigrate(dir)
	if err != nil {
		return nil, err
	}
	if dryRun {
		return p, nil
	}
	return p, p.Apply()
}
