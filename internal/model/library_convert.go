package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/safefs"
)

// Conversion de topos autonomes en bibliothèque (`croquis migrate --library`).
//
// Par COPIE : les sources ne sont jamais modifiées ni supprimées. Chaque site d'un
// topo source devient un site de la bibliothèque, chaque topo un topo qui liste ses
// sites. Tout est construit dans un dossier de préparation de la cible, vérifié
// (chargement, Check sans erreur, mêmes nombres de voies que la source), puis mis en
// place par renommages ; au moindre échec, tout ce qui a été créé est retiré.

// ConvertOptions règle la conversion.
type ConvertOptions struct {
	// Name : nom d'une bibliothèque nouvelle (défaut : nom du dossier cible).
	Name string
	// RenameSite : site « a » (ou « topo/a » pour un site d'un seul topo source) → « b ».
	RenameSite map[string]string
	// RenameTopo : identifiant de topo « a » (celui du titre) → « b ».
	RenameTopo map[string]string
}

// ConvertTopo décrit un topo créé.
type ConvertTopo struct {
	Source string   // dossier du topo source (celui donné par l'utilisateur)
	Slug   string   // identifiant (dossier) dans la bibliothèque
	Title  string   // titre du topo
	Sites  []string // identifiants de ses sites dans la bibliothèque, dans l'ordre
	Routes int
	Legacy bool // source au format hérité : migré d'abord, en interne, sur une copie

	dir string // dossier à copier (la source, ou sa copie migrée)
}

// ConvertSite décrit un site créé.
type ConvertSite struct {
	Topo    string // identifiant du topo source (dans la bibliothèque)
	OldSlug string
	Slug    string
	Name    string
	Routes  int
	// External : images qui sortaient du dossier du site (partagées avec le topo ou un
	// autre site) copiées dans son images/ ; chaque message dit d'où et où.
	External []string

	srcDir  string
	edits   map[string]map[int]string // fichier (relatif au site) -> n° de référence -> nouvelle valeur
	copies  []extCopy
	topoDir string
}

type extCopy struct{ from, to string } // from relatif au topo source, to relatif au site

// ConvertPlan est le plan d'une conversion (PlanConvert), appliqué par Apply.
type ConvertPlan struct {
	Target     string
	NewLibrary bool
	Name       string
	Topos      []*ConvertTopo
	Sites      []*ConvertSite

	temps []string // copies migrées (sources hérités), retirées par Close
}

// Close retire les copies temporaires du plan (sources au format hérité).
func (p *ConvertPlan) Close() {
	for _, t := range p.temps {
		_ = os.RemoveAll(t) // dossier créé par PlanConvert
	}
	p.temps = nil
}

// realPath résout les liens du plus long préfixe existant de p.
func realPath(p string) string {
	p = filepath.Clean(p)
	probe, rest := p, ""
	for {
		if r, err := filepath.EvalSymlinks(probe); err == nil {
			return filepath.Join(r, rest)
		}
		parent := filepath.Dir(probe)
		if parent == probe {
			return p
		}
		rest = filepath.Join(filepath.Base(probe), rest)
		probe = parent
	}
}

func defaultLibraryName(dir string) string {
	n := strings.ReplaceAll(filepath.Base(dir), "-", " ")
	r := []rune(strings.TrimSpace(n))
	if len(r) == 0 {
		return "Bibliothèque"
	}
	if r[0] >= 'a' && r[0] <= 'z' {
		r[0] -= 'a' - 'A'
	}
	return string(r)
}

// PlanConvert calcule la conversion des topos autonomes sources en topos et sites de
// la bibliothèque target (nouvelle, ou existante : elle est complétée). Rien n'est
// écrit dans target ni dans les sources ; seuls les sources au format hérité sont
// copiés dans un dossier temporaire pour être migrés (Close le retire). Refus clairs :
// cible dans une source (ou l'inverse), source déjà dans une bibliothèque, source
// invalide, lien symbolique, identifiant de site ou de topo déjà pris (utilisez
// RenameSite / RenameTopo), thème hors du topo.
func PlanConvert(target string, sources []string, opt ConvertOptions) (_ *ConvertPlan, err error) {
	if len(sources) == 0 {
		return nil, i18n.New("aucun topo à convertir")
	}
	target, err = filepath.Abs(target)
	if err != nil {
		return nil, err
	}
	p := &ConvertPlan{Target: target}
	defer func() {
		if err != nil {
			p.Close()
		}
	}()
	absSrc, err := absSources(target, sources)
	if err != nil {
		return nil, err
	}
	if err := p.planTarget(opt); err != nil {
		return nil, err
	}
	srcs, siteOwners, err := p.loadSources(sources, absSrc)
	if err != nil {
		return nil, err
	}
	if err := renameTopos(target, srcs, opt); err != nil {
		return nil, err
	}
	if err := p.planSites(srcs, siteOwners, opt); err != nil {
		return nil, err
	}
	return p, nil
}

// absSources : chemins absolus des sources, distinctes, et ni dans la cible ni autour d'elle.
func absSources(target string, sources []string) ([]string, error) {
	realTarget := realPath(target)
	seenSrc := map[string]bool{}
	absSrc := make([]string, len(sources))
	for i, s := range sources {
		abs, aerr := filepath.Abs(s)
		if aerr != nil {
			return nil, aerr
		}
		real := realPath(abs)
		if seenSrc[real] {
			return nil, i18n.Errorf("%s est donné deux fois", s)
		}
		seenSrc[real] = true
		if safefs.Within(real, realTarget) || safefs.Within(realTarget, real) {
			return nil, i18n.Errorf("la cible %s et la source %s ne doivent pas s'emboîter : la cible doit être hors des sources", target, s)
		}
		absSrc[i] = abs
	}
	return absSrc, nil
}

// planTarget : la cible est une bibliothèque existante, ou un dossier absent ou vide (nouvelle bibliothèque).
func (p *ConvertPlan) planTarget(opt ConvertOptions) (err error) {
	target := p.Target
	switch kind, lib, kerr := Classify(target); {
	case kerr != nil:
		return kerr
	case kind == KindLibrary:
		meta, merr := readLibraryMeta(target)
		if merr != nil {
			return merr
		}
		p.Name = meta.Name
	case kind == KindLibraryTopo || kind == KindLibrarySite:
		return i18n.Errorf("%s est dans la bibliothèque %s : donnez la racine de la bibliothèque comme cible", target, lib)
	case kind == KindStandalone:
		return i18n.Errorf("%s est un topo autonome, pas une bibliothèque : choisissez un autre dossier cible", target)
	default:
		if ents, rerr := os.ReadDir(target); rerr == nil && len(ents) > 0 {
			return i18n.Errorf("%s n'est pas une bibliothèque (pas de %s) et n'est pas vide : choisissez un dossier neuf ou une bibliothèque", target, LibraryFile)
		} else if rerr != nil && !errors.Is(rerr, fs.ErrNotExist) {
			return rerr
		}
		p.NewLibrary = true
		name := opt.Name
		if name == "" {
			name = defaultLibraryName(target)
		}
		if p.Name, err = ValidLibraryName(name); err != nil {
			return err
		}
	}
	return nil
}

// convertSrc : un topo source chargé (après migration d'une copie s'il est au format hérité).
type convertSrc struct {
	ct *ConvertTopo
	t  *Topo
}

// loadSources charge et contrôle les topos sources ; siteOwners : identifiant de site (avant renommage) ->
// topos sources.
func (p *ConvertPlan) loadSources(sources, absSrc []string) (srcs []convertSrc, siteOwners map[string][]string, _ error) {
	siteOwners = map[string][]string{}
	for i, s := range sources {
		abs := absSrc[i]
		kind, lib, kerr := Classify(abs)
		switch {
		case kerr != nil:
			return nil, nil, kerr
		case kind == KindLibraryTopo:
			return nil, nil, i18n.Errorf("%s est déjà un topo de la bibliothèque %s", s, lib)
		case kind != KindStandalone:
			if hint := WrongDirHint(abs); hint != "" {
				return nil, nil, errors.New(hint)
			}
			return nil, nil, i18n.Errorf("%s n'est pas un topo autonome (topo.yaml introuvable)", s)
		}
		ct := &ConvertTopo{Source: abs, dir: abs}
		t, lerr := Load(abs)
		if lerr != nil {
			return nil, nil, fmt.Errorf("%s : %w", s, lerr)
		}
		if len(t.Sites) == 1 && t.Sites[0].Implicit { // format hérité : migré d'abord, sur une copie
			dir, merr := p.migrateCopy(abs, s)
			if merr != nil {
				return nil, nil, merr
			}
			ct.dir, ct.Legacy = dir, true
			if t, lerr = Load(ct.dir); lerr != nil {
				return nil, nil, fmt.Errorf("%s : %w", s, lerr)
			}
		}
		for _, is := range t.Check() {
			if !is.Warning {
				return nil, nil, i18n.Errorf("%s est invalide, corrigez-le avant de le convertir (croquis check) : %s", s, is)
			}
		}
		if err := checkThemeInside(ct.dir, t.Theme); err != nil {
			return nil, nil, fmt.Errorf("%s : %w", s, err)
		}
		if err := checkNoLinks(ct.dir); err != nil {
			return nil, nil, fmt.Errorf("%s : %w", s, err)
		}
		ct.Title = t.Title
		ct.Slug = t.Slug
		for _, st := range t.Sites {
			siteOwners[st.Slug] = append(siteOwners[st.Slug], ct.Slug)
		}
		srcs = append(srcs, convertSrc{ct, t})
	}
	return srcs, siteOwners, nil
}

// migrateCopy copie le topo hérité abs dans un dossier temporaire du plan et l'y migre au format à sites.
func (p *ConvertPlan) migrateCopy(abs, s string) (string, error) {
	tmp, terr := os.MkdirTemp("", "topo-migrate-")
	if terr != nil {
		return "", terr
	}
	p.temps = append(p.temps, tmp)
	from, terr := os.OpenRoot(abs)
	if terr != nil {
		return "", terr
	}
	to, terr := os.OpenRoot(tmp)
	if terr != nil {
		_ = from.Close() // lecture seule
		return "", terr
	}
	cerr := copyTree(from, to, "topo", skipTopoCopy)
	_ = from.Close() // lecture seule
	_ = to.Close()   // écritures terminées
	if cerr != nil {
		return "", fmt.Errorf("%s : %w", s, cerr)
	}
	dir := filepath.Join(tmp, "topo")
	if _, merr := Migrate(dir, false); merr != nil {
		return "", i18n.Errorf("%s : conversion préalable au format à sites : %w", s, merr)
	}
	return dir, nil
}

// renameTopos applique --rename-topo et refuse les identifiants de topo en conflit.
func renameTopos(target string, srcs []convertSrc, opt ConvertOptions) error {
	usedTopo := map[string]string{}
	topoRen := map[string]bool{}
	for _, s := range srcs {
		ct := s.ct
		old := ct.Slug
		if nv, ok := opt.RenameTopo[old]; ok {
			ct.Slug, topoRen[old] = nv, true
		}
		if !ValidSlug(ct.Slug) {
			return i18n.Errorf("identifiant de topo %q invalide (a-z, 0-9 et « - »)", ct.Slug)
		}
		if prev, dup := usedTopo[ct.Slug]; dup {
			return i18n.Errorf("deux topos sources donnent l'identifiant %q (%s et %s) : utilisez --rename-topo %s=<autre>", ct.Slug, prev, ct.Source, ct.Slug)
		}
		usedTopo[ct.Slug] = ct.Source
		if _, err := os.Lstat(filepath.Join(target, ToposDir, ct.Slug)); err == nil {
			return i18n.Errorf("la bibliothèque a déjà un topo %q : utilisez --rename-topo %s=<autre> (rien n'est écrasé)", ct.Slug, old)
		}
	}
	for k := range opt.RenameTopo {
		if !topoRen[k] {
			return i18n.Errorf("--rename-topo %s=… : aucun topo source n'a cet identifiant", k)
		}
	}
	return nil
}

// planSites applique --rename-site (« a » ou « topo/a »), refuse les conflits et planifie chaque site.
func (p *ConvertPlan) planSites(srcs []convertSrc, siteOwners map[string][]string, opt ConvertOptions) error {
	target := p.Target
	siteRen := map[string]bool{}
	usedSite := map[string]string{}
	for _, s := range srcs {
		ct, t := s.ct, s.t
		srcTopoSlug := t.Slug
		for _, st := range t.Sites {
			newSlug := st.Slug
			for _, key := range []string{srcTopoSlug + "/" + st.Slug, st.Slug} { // la clé qualifiée l'emporte
				if nv, ok := opt.RenameSite[key]; ok {
					newSlug, siteRen[key] = nv, true
					break
				}
			}
			if !ValidSlug(newSlug) || ReservedSiteSlug(newSlug) {
				return i18n.Errorf("identifiant de site %q invalide ou réservé (a-z, 0-9 et « - »)", newSlug)
			}
			if _, dup := usedSite[newSlug]; dup {
				return i18n.Errorf("le site %q existe dans plusieurs topos sources (%s) : utilisez --rename-site %s/%s=<autre> (ou %s=<autre>)",
					newSlug, strings.Join(siteOwners[st.Slug], ", "), srcTopoSlug, st.Slug, st.Slug)
			}
			usedSite[newSlug] = srcTopoSlug
			if _, err := os.Lstat(filepath.Join(target, SitesDir, newSlug)); err == nil {
				return i18n.Errorf("la bibliothèque a déjà un site %q : utilisez --rename-site %s=<autre> (rien n'est écrasé)", newSlug, st.Slug)
			}
			cs := &ConvertSite{Topo: ct.Slug, OldSlug: st.Slug, Slug: newSlug, Name: st.Name, Routes: st.NumRoutes(),
				srcDir: st.Dir, topoDir: ct.dir}
			if err := planSiteRefs(ct.dir, st, cs); err != nil {
				return i18n.Errorf("site %q de %s : %w", st.Slug, ct.Source, err)
			}
			ct.Sites = append(ct.Sites, newSlug)
			ct.Routes += cs.Routes
			p.Sites = append(p.Sites, cs)
		}
		p.Topos = append(p.Topos, ct)
	}
	for k := range opt.RenameSite {
		if !siteRen[k] {
			return i18n.Errorf("--rename-site %s=… : aucun site source ne correspond", k)
		}
	}
	return nil
}

// checkThemeInside refuse un thème local situé hors du dossier du topo : la copie ne
// pourrait pas l'emporter (copiez-le dans le topo d'abord).
func checkThemeInside(dir, theme string) error {
	if theme == "" || theme == "default" {
		return nil
	}
	td := theme
	if !filepath.IsAbs(td) {
		td = filepath.Join(dir, td)
	}
	if st, err := os.Stat(td); err != nil || !st.IsDir() {
		return nil // thème embarqué (ou absent : build le dira)
	}
	if !safefs.Within(realPath(dir), realPath(td)) {
		return i18n.Errorf("le thème %q est hors du dossier du topo : copiez-le dans le topo avant de convertir", theme)
	}
	return nil
}

// checkNoLinks refuse un lien symbolique dans les fichiers qui seraient copiés.
func checkNoLinks(dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }() // lecture seule
	return fs.WalkDir(root.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != "." && skipConvertTop(p, d) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return i18n.Errorf("%w : %s (conversion refusée : la copie ne suit pas les liens)", safefs.ErrSymlink, filepath.Join(dir, filepath.FromSlash(p)))
		}
		return nil
	})
}

// skipConvertTop : ce que la copie d'un topo source ne reprend pas : ses sites (copiés
// à part dans la bibliothèque), sectors/ (reste d'un format hérité), build, corbeille,
// sauvegardes.
func skipConvertTop(rel string, d fs.DirEntry) bool {
	if rel == SitesDir || rel == SectorsDir || rel == ".git" {
		return true
	}
	return skipTopoCopy(rel, d)
}

// siteRefNodes renvoie les nœuds « chemin d'image » d'un fichier de site : l'image du
// panorama pour site.yaml, les `file` des photos, références et illustrations pour un secteur.
func siteRefNodes(root *yaml.Node, isSite bool) []*yaml.Node {
	if !isSite {
		return sectorRefNodes(root)
	}
	if _, pm := mapGet(root, "panorama"); pm != nil && pm.Kind == yaml.MappingNode {
		if _, im := mapGet(pm, "image"); im != nil && im.Kind == yaml.ScalarNode && im.Value != "" {
			return []*yaml.Node{im}
		}
	}
	return nil
}

// planSiteRefs cherche les images du site qui sortent de son dossier (partagées
// avec le topo : « ../../../images/x.jpg », ou avec un autre site) : elles seront
// copiées dans son images/ et leur chemin réécrit, car un site de bibliothèque ne
// lit que ses propres fichiers.
func planSiteRefs(topoDir string, st *Site, cs *ConvertSite) error {
	files := map[string]bool{SiteFile: true}
	for _, f := range globYAML(st.Dir, SectorsDir) {
		files[filepath.ToSlash(f)] = true
	}
	for _, s := range st.Sectors {
		if r, err := filepath.Rel(st.Dir, s.Path); err == nil && !strings.HasPrefix(r, "..") {
			files[filepath.ToSlash(r)] = true
		}
	}
	names := make([]string, 0, len(files))
	for f := range files {
		names = append(names, f)
	}
	sort.Strings(names)
	taken := map[string]bool{}
	if ents, err := os.ReadDir(filepath.Join(st.Dir, ImagesDir)); err == nil {
		for _, e := range ents {
			taken[e.Name()] = true
		}
	}
	assigned := map[string]string{} // source (relative au topo) -> images/<nom>
	for _, f := range names {
		abs := filepath.Join(st.Dir, filepath.FromSlash(f))
		doc, _, err := readDoc(abs, 0)
		if err != nil {
			if f == SiteFile {
				return err
			}
			continue // secteur non listé et illisible : copié tel quel (Check ne l'a pas chargé)
		}
		for i, n := range siteRefNodes(doc.Content[0], f == SiteFile) {
			ref, err := safefs.Resolve(topoDir, filepath.Dir(abs), n.Value)
			if err != nil {
				return refErr(f, "file", n.Value, err)
			}
			if safefs.Within(st.Dir, ref) {
				continue
			}
			relTopo, err := filepath.Rel(topoDir, ref)
			if err != nil {
				return err
			}
			relTopo = filepath.ToSlash(relTopo)
			dst, ok := assigned[relTopo]
			if !ok {
				base := path.Base(relTopo)
				stem, ext := strings.TrimSuffix(base, path.Ext(base)), path.Ext(base)
				name := base
				for k := 2; taken[name]; k++ {
					name = fmt.Sprintf("%s-%d%s", stem, k, ext)
				}
				taken[name] = true
				dst = "images/" + name
				assigned[relTopo] = dst
				cs.copies = append(cs.copies, extCopy{relTopo, dst})
				cs.External = append(cs.External, fmt.Sprintf("%s → %s/%s", relTopo, cs.Slug, dst))
			}
			rel, err := filepath.Rel(filepath.Dir(filepath.FromSlash(f)), filepath.FromSlash(dst))
			if err != nil {
				return err
			}
			if cs.edits == nil {
				cs.edits = map[string]map[int]string{}
			}
			if cs.edits[f] == nil {
				cs.edits[f] = map[int]string{}
			}
			cs.edits[f][i] = filepath.ToSlash(rel)
		}
	}
	return nil
}

// Describe décrit le plan (sortie de --dry-run).
func (p *ConvertPlan) Describe() string {
	var b strings.Builder
	if p.NewLibrary {
		fmt.Fprintf(&b, "nouvelle bibliothèque : %s (name : %q)\n", p.Target, p.Name)
	} else {
		fmt.Fprintf(&b, "bibliothèque existante complétée : %s (%q)\n", p.Target, p.Name)
	}
	for _, t := range p.Topos {
		legacy := ""
		if t.Legacy {
			legacy = " (format hérité : migré d'abord, sur une copie)"
		}
		fmt.Fprintf(&b, "topo %s ← %s%s : %q, %d voie(s), sites %s\n", t.Slug, t.Source, legacy, t.Title, t.Routes, strings.Join(t.Sites, ", "))
	}
	for _, s := range p.Sites {
		ren := ""
		if s.OldSlug != s.Slug {
			ren = " (renommé, ancien identifiant : " + s.OldSlug + ")"
		}
		fmt.Fprintf(&b, "site %s%s ← %s : %q, %d voie(s)\n", s.Slug, ren, s.srcDir, s.Name, s.Routes)
		for _, e := range s.External {
			fmt.Fprintf(&b, "  image partagée copiée dans le site : %s\n", e)
		}
	}
	b.WriteString("copie : couverture, introduction, images et thème de chaque topo ; ni build/, ni .corbeille/, ni .bak. Les sources ne sont pas modifiées.\n")
	return b.String()
}

// convertHooks : points d'arrêt des tests (échec simulé).
var convertHooks struct {
	afterStage func() error // préparation faite et vérifiée, rien n'est encore en place
	afterMove  func() error // sites et topos en place, avant le contrôle final
}

// Apply réalise la conversion. Tout ce qui a été créé est retiré si une étape échoue ;
// aucun fichier existant n'est écrasé et les sources ne sont jamais ouvertes en écriture.
func (p *ConvertPlan) Apply() (err error) {
	target := p.Target
	// premier ancêtre à créer (retiré s'il reste vide après un échec)
	firstNew := ""
	for d := target; ; d = filepath.Dir(d) {
		if _, e := os.Lstat(d); e == nil {
			break
		}
		firstNew = d
		if filepath.Dir(d) == d {
			break
		}
	}
	root, err := safefs.OpenDir(target)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }() // écritures terminées
	defer LockLibrary(target)()

	var rb [6]byte
	if _, err := rand.Read(rb[:]); err != nil {
		return err
	}
	stage := ".convert-" + hex.EncodeToString(rb[:])
	var placed []string // éléments mis en place (relatifs à la cible), à retirer en cas d'échec
	wroteLib := false
	defer func() {
		_ = safefs.RemoveAll(root, stage) // le dossier de préparation ne survit jamais
		if err == nil {
			return
		}
		if wroteLib {
			_ = root.Remove(LibraryFile)
		}
		for i := len(placed) - 1; i >= 0; i-- {
			_ = safefs.RemoveAll(root, placed[i])
		}
		if p.NewLibrary { // dossiers créés : retirés seulement s'ils sont vides
			for _, d := range []string{SitesDir, ToposDir} {
				_ = root.Remove(d)
			}
			for d := target; firstNew != "" && safefs.Within(firstNew, d); d = filepath.Dir(d) {
				if os.Remove(d) != nil {
					break
				}
			}
		}
	}()

	// 1. préparation
	if err := safefs.MkdirAll(root, path.Join(stage, SitesDir), 0o755); err != nil {
		return err
	}
	if err := safefs.MkdirAll(root, path.Join(stage, ToposDir), 0o755); err != nil {
		return err
	}
	name := p.Name
	q, err := yaml.Marshal(name)
	if err != nil {
		return err
	}
	if err := safefs.WriteFile(root, path.Join(stage, LibraryFile), []byte(FormatLine()+"name: "+strings.TrimSpace(string(q))+"\n"), 0o644); err != nil {
		return err
	}
	for _, s := range p.Sites {
		if err := p.stageSite(root, stage, s); err != nil {
			return i18n.Errorf("site %q : %w", s.OldSlug, err)
		}
	}
	for _, t := range p.Topos {
		if err := p.stageTopo(root, stage, t); err != nil {
			return i18n.Errorf("topo %q : %w", t.Source, err)
		}
	}
	// 2. contrôle de la préparation : se charge, Check sans erreur, mêmes voies
	if err := p.verify(filepath.Join(target, stage)); err != nil {
		return i18n.Errorf("contrôle avant mise en place : %w (conversion annulée, rien n'a été créé)", err)
	}
	if convertHooks.afterStage != nil {
		if err := convertHooks.afterStage(); err != nil {
			return err
		}
	}
	// 3. mise en place par renommages (jamais d'écrasement)
	if p.NewLibrary {
		for _, d := range []string{SitesDir, ToposDir} {
			if _, e := root.Lstat(d); e == nil {
				return i18n.Errorf("%s existe déjà dans la cible : conversion refusée", d)
			}
		}
	}
	for _, grp := range []struct {
		dir   string
		slugs []string
	}{{SitesDir, p.siteSlugs()}, {ToposDir, p.topoSlugs()}} {
		if _, e := root.Lstat(grp.dir); errors.Is(e, fs.ErrNotExist) {
			if err := safefs.MkdirAll(root, grp.dir, 0o755); err != nil {
				return err
			}
			if !p.NewLibrary { // bibliothèque existante sans ce dossier : retiré si échec
				placed = append(placed, grp.dir)
			}
		}
		for _, sl := range grp.slugs {
			dst := path.Join(grp.dir, sl)
			if _, e := root.Lstat(dst); e == nil {
				return i18n.Errorf("%s existe déjà : conversion refusée (rien n'est écrasé)", dst)
			}
			if err := root.Rename(path.Join(stage, dst), dst); err != nil {
				return i18n.Errorf("mise en place de %s : %w", dst, err)
			}
			placed = append(placed, dst)
		}
	}
	if p.NewLibrary {
		if err := safefs.WriteFile(root, LibraryFile, []byte(FormatLine()+"name: "+strings.TrimSpace(string(q))+"\n"), 0o644); err != nil {
			return err
		}
		wroteLib = true
	}
	if convertHooks.afterMove != nil {
		if err := convertHooks.afterMove(); err != nil {
			return err
		}
	}
	// 4. contrôle final, en place
	if err := p.verify(target); err != nil {
		return i18n.Errorf("contrôle après conversion : %w (conversion annulée)", err)
	}
	return nil
}

func (p *ConvertPlan) siteSlugs() []string {
	var out []string
	for _, s := range p.Sites {
		out = append(out, s.Slug)
	}
	return out
}

func (p *ConvertPlan) topoSlugs() []string {
	var out []string
	for _, t := range p.Topos {
		out = append(out, t.Slug)
	}
	return out
}

// stageSite copie le site dans la préparation : tout son dossier (sans .bak), les images
// partagées dans son images/, les chemins d'image réécrits.
func (p *ConvertPlan) stageSite(dst *os.Root, stage string, s *ConvertSite) error {
	src, err := os.OpenRoot(s.srcDir)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }() // lecture seule
	rel := path.Join(stage, SitesDir, s.Slug)
	if err := copyTree(src, dst, rel, skipTopoCopy); err != nil {
		return err
	}
	if len(s.copies) > 0 {
		top, err := os.OpenRoot(s.topoDir)
		if err != nil {
			return err
		}
		defer func() { _ = top.Close() }() // lecture seule
		for _, c := range s.copies {
			if err := safefs.CheckNoSymlinks(top, c.from); err != nil {
				return err
			}
			f, err := top.Open(c.from)
			if err != nil {
				return err
			}
			st, err := f.Stat()
			if err != nil || !st.Mode().IsRegular() {
				_ = f.Close() // lecture seule
				return i18n.Errorf("image partagée %s : fichier ordinaire attendu", c.from)
			}
			if _, e := dst.Lstat(path.Join(rel, c.to)); e == nil {
				_ = f.Close() // lecture seule
				return i18n.Errorf("%s existe déjà dans le site", c.to)
			}
			err = safefs.CopyFrom(dst, path.Join(rel, c.to), f, st.Mode().Perm())
			_ = f.Close() // lecture seule
			if err != nil {
				return err
			}
		}
	}
	files := make([]string, 0, len(s.edits))
	for f := range s.edits {
		files = append(files, f)
	}
	sort.Strings(files)
	for _, f := range files {
		fp := path.Join(rel, f)
		data, err := dst.ReadFile(fp)
		if err != nil {
			return err
		}
		var doc yaml.Node
		if err := yaml.Unmarshal(data, &doc); err != nil || doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
			return i18n.Errorf("%s illisible", f)
		}
		nodes := siteRefNodes(doc.Content[0], f == SiteFile)
		for i, v := range s.edits[f] {
			if i >= len(nodes) {
				return i18n.Errorf("%s : référence %d introuvable", f, i)
			}
			nodes[i].Value = v
		}
		valid := func(b []byte) error { return strictUnmarshal(b, &Sector{}) }
		if f == SiteFile {
			valid = func(b []byte) error { return strictUnmarshal(b, &Site{}) }
		}
		out, err := encodeDoc(&doc, valid)
		if err != nil {
			return err
		}
		if err := safefs.WriteFile(dst, fp, out, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// stageTopo copie le topo (couverture, introduction, images, thème…) et y écrit
// `sites:` avec les identifiants des sites de la bibliothèque.
func (p *ConvertPlan) stageTopo(dst *os.Root, stage string, t *ConvertTopo) error {
	src, err := os.OpenRoot(t.dir)
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }() // lecture seule
	rel := path.Join(stage, ToposDir, t.Slug)
	if err := copyTree(src, dst, rel, skipConvertTop); err != nil {
		return err
	}
	tp := path.Join(rel, "topo.yaml")
	data, err := dst.ReadFile(tp)
	if err != nil {
		return err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil || doc.Kind != yaml.DocumentNode || len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return i18n.New("topo.yaml illisible")
	}
	seq := &yaml.Node{Kind: yaml.SequenceNode, Style: yaml.FlowStyle}
	for _, s := range t.Sites {
		seq.Content = append(seq.Content, scalarNode(s, "!!str"))
	}
	mapSet(doc.Content[0], "sites", seq, topoKeyOrder)
	out, err := encodeDoc(&doc, func(b []byte) error { return strictUnmarshal(b, &Topo{}) })
	if err != nil {
		return err
	}
	return safefs.WriteFile(dst, tp, out, 0o644)
}

// verify charge les topos créés dans la bibliothèque lib (la préparation ou la cible),
// exige un Check sans erreur et les mêmes nombres de voies que les sources (par topo
// et par site).
func (p *ConvertPlan) verify(lib string) error {
	for _, t := range p.Topos {
		dir := filepath.Join(lib, ToposDir, t.Slug)
		nt, err := Load(dir)
		if err != nil {
			return i18n.Errorf("topo %q : %w", t.Slug, err)
		}
		for _, is := range nt.Check() {
			if !is.Warning {
				return i18n.Errorf("topo %q : %s", t.Slug, is)
			}
		}
		n := 0
		for _, s := range nt.AllSectors() {
			n += len(s.Routes)
		}
		if n != t.Routes || len(nt.Sites) != len(t.Sites) {
			return i18n.Errorf("topo %q : %d site(s) et %d voie(s) au lieu de %d et %d", t.Slug, len(nt.Sites), n, len(t.Sites), t.Routes)
		}
		for i, st := range nt.Sites {
			for _, cs := range p.Sites {
				//nolint:gocritic // badCond : faux positif (égalité à deux valeurs voulues)
				if cs.Slug == t.Sites[i] && cs.Slug == st.Slug && st.NumRoutes() != cs.Routes {
					return i18n.Errorf("site %q : %d voie(s) au lieu de %d", cs.Slug, st.NumRoutes(), cs.Routes)
				}
			}
		}
	}
	return nil
}

// ConvertToLibrary planifie puis, sauf dryRun, applique la conversion (voir PlanConvert).
func ConvertToLibrary(target string, sources []string, opt ConvertOptions, dryRun bool) (*ConvertPlan, error) {
	p, err := PlanConvert(target, sources, opt)
	if err != nil {
		return nil, err
	}
	if dryRun {
		return p, nil
	}
	defer p.Close()
	return p, p.Apply()
}
