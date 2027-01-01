package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"bytes"
	"errors"
	"fmt"
	_ "image/jpeg" // décodeurs pour DecodeConfig
	_ "image/png"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"unicode"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/grade"
	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/safefs"
)

func sortStrings(s []string, less func(a, b string) bool) {
	sort.Slice(s, func(i, j int) bool { return less(s[i], s[j]) })
}

// Draft : fichiers remplacés en mémoire pour un aperçu (rien n'est écrit sur le disque).
type Draft struct {
	TopoYAML []byte            // contenu de topo.yaml (nil : lu sur le disque)
	Sectors  map[string][]byte // chemin du fichier secteur (tel que chargé) -> YAML
	Sites    map[string][]byte // chemin du fichier site.yaml (tel que chargé) -> YAML
	Intro    *string           // texte de l'introduction (nil : lu sur le disque)
	Pages    map[string]string // chemin du fichier d'une page de site (tel que résolu) -> texte
}

// Load charge un topo depuis son dossier.
func Load(dir string) (*Topo, error) { return LoadDraft(dir, nil) }

// LoadDraft charge un topo comme Load, mais avec les fichiers de d (s'il n'est pas
// nil) à la place de ceux du disque. Les images référencées restent lues sur le
// disque, avec les mêmes contrôles de confinement.
func LoadDraft(dir string, d *Draft) (*Topo, error) {
	if d == nil {
		d = &Draft{}
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	topoPath, err := safefs.Resolve(dir, dir, "topo.yaml")
	if err != nil && d.TopoYAML != nil && errors.Is(err, fs.ErrNotExist) {
		// topo qui n'existe qu'en mémoire (aperçu provisoire d'un site de bibliothèque) :
		// aucun fichier de ce dossier n'est lu
		topoPath, err = filepath.Join(dir, "topo.yaml"), nil
	}
	if err != nil {
		if _, serr := os.Stat(dir); errors.Is(serr, fs.ErrNotExist) {
			return nil, i18n.Errorf("dossier introuvable : %s", dir)
		}
		return nil, i18n.Errorf("topo.yaml : %w", err)
	}
	data := d.TopoYAML
	var topoMTime int64
	if data == nil {
		if data, topoMTime, err = ReadFileStable(topoPath); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				if hint := WrongDirHint(dir); hint != "" {
					return nil, errors.New(hint)
				}
			}
			return nil, i18n.Errorf("lecture de topo.yaml : %w", err)
		}
	}
	if err := checkFormat("topo.yaml", data); err != nil {
		return nil, err
	}
	t := &Topo{}
	if err := strictUnmarshal(data, t); err != nil {
		return nil, i18n.Errorf("topo.yaml : %w", err)
	}
	t.Dir = dir
	t.MTime = topoMTime
	if libDir, ok := LibraryOf(dir); ok {
		// topo d'une bibliothèque : son identifiant est le nom de son dossier
		t.LibDir = libDir
		t.Slug = filepath.Base(dir)
		if !ValidSlug(t.Slug) {
			return nil, i18n.Errorf("nom de dossier de topo %q invalide (a-z, 0-9 et « - » : renommez le dossier)", t.Slug)
		}
	} else {
		t.Slug = Slugify(t.Title)
		if t.Slug == "" {
			t.Slug = "topo"
		}
	}
	if t.Lang == "" {
		t.Lang = "fr"
	}
	if t.Theme == "" {
		t.Theme = "default"
	}
	if t.PDF.Paper == "" {
		t.PDF.Paper = "a4"
	}
	if t.PDF.Orientation == "" {
		t.PDF.Orientation = "landscape"
	}
	if t.System, err = grade.Get(t.Grading); err != nil {
		return nil, err
	}
	// Toute référence de fichier du topo reste dans son dossier (liens compris).
	if t.IntroFile != "" {
		p, err := safefs.Resolve(dir, dir, t.IntroFile)
		t.IntroAbs = p
		if err != nil {
			return nil, refErr("topo.yaml", "intro", t.IntroFile, err)
		}
		if d.Intro != nil {
			t.Intro = *d.Intro
		} else {
			b, mt, err := ReadFileStable(p)
			if err != nil {
				return nil, i18n.Errorf("intro : %w", err)
			}
			t.Intro, t.IntroMTime = string(b), mt
		}
	} else if d.Intro != nil { // brouillon d'une première introduction (pas encore de fichier)
		t.Intro = *d.Intro
	}
	if t.Banner != "" {
		if t.BannerAbs, err = safefs.Resolve(dir, dir, t.Banner); err != nil {
			return nil, refErr("topo.yaml", "banner", t.Banner, err)
		}
		if err := checkSize("topo.yaml", "banner", t.BannerAbs); err != nil {
			return nil, err
		}
	}
	if err := t.CoverDesign.resolveImages(dir, dir, "topo.yaml"); err != nil {
		return nil, err
	}
	if t.Cover != "" {
		if t.CoverAbs, err = safefs.Resolve(dir, dir, t.Cover); err != nil {
			return nil, refErr("topo.yaml", "cover", t.Cover, err)
		}
		if err := checkSize("topo.yaml", "cover", t.CoverAbs); err != nil {
			return nil, err
		}
	}
	if t.Panorama != nil && t.Panorama.Image != "" {
		if t.Panorama.Abs, err = safefs.Resolve(dir, dir, t.Panorama.Image); err != nil {
			return nil, refErr("topo.yaml", "panorama.image", t.Panorama.Image, err)
		}
		if err := checkSize("topo.yaml", "panorama.image", t.Panorama.Abs); err != nil {
			return nil, err
		}
	}
	if err := t.loadSites(dir, topoPath, d); err != nil {
		return nil, err
	}
	if err := t.loadTranslations(); err != nil {
		return nil, err
	}
	t.shareSchemas()
	return t, nil
}

// SitesDir est le dossier (sous celui du topo) qui contient les sites.
const SitesDir = "sites"

// SectorsDir : dossier des fichiers secteurs, dans celui d'un site (ou d'un topo hérité).
// ImagesDir : dossier des photos, dans celui d'un topo ou d'un site.
const (
	SectorsDir = "sectors"
	ImagesDir  = "images"
)

// SiteFile est le fichier de métadonnées d'un site.
const SiteFile = "site.yaml"

// globYAML liste les fichiers YAML de dir/sub, triés, en chemins relatifs à dir.
func globYAML(dir, sub string) []string {
	var files []string
	for _, pat := range []string{"*.yaml", "*.yml"} {
		m, _ := filepath.Glob(filepath.Join(dir, sub, pat))
		for _, f := range m {
			files = append(files, filepath.Join(sub, filepath.Base(f)))
		}
	}
	sort.Strings(files)
	return files
}

// discoverSites liste (triés) les dossiers de sites/ qui contiennent un site.yaml
// ordinaire ; hasDir indique que sites/ existe.
func discoverSites(dir string) (slugs []string, hasDir bool) {
	entries, err := os.ReadDir(filepath.Join(dir, SitesDir))
	if err != nil {
		return nil, false
	}
	for _, e := range entries {
		if st, err := os.Stat(filepath.Join(dir, SitesDir, e.Name(), SiteFile)); err == nil && st.Mode().IsRegular() {
			slugs = append(slugs, e.Name())
		}
	}
	sort.Strings(slugs)
	return slugs, true
}

// loadSites remplit t.Sites : les sites de sites/ (format à sites) ou, à défaut,
// un site implicite fait de topo.yaml et de sectors/ (format hérité).
func (t *Topo) loadSites(dir, topoPath string, d *Draft) error {
	if t.InLibrary() {
		return t.loadLibrarySites(dir, d)
	}
	found, hasDir := discoverSites(dir)
	legacyFiles := t.LegacyOrder
	if len(legacyFiles) == 0 {
		legacyFiles = globYAML(dir, SectorsDir)
	}
	multi := len(t.SiteOrder) > 0 || len(found) > 0 || (hasDir && len(legacyFiles) == 0)
	if !multi {
		return t.loadImplicitSite(dir, topoPath, d, legacyFiles)
	}
	if ks := legacyGeoKeys(t); len(ks) > 0 {
		return i18n.Errorf("topo.yaml : « %s » appartient à sites/<site>/site.yaml dans le format à sites (« croquis migrate » convertit un topo hérité)", ks[0])
	}
	if len(legacyFiles) > 0 {
		return errors.New("format mixte : sites/ contient des sites et sectors/ (ou « sectors: » de topo.yaml) des secteurs ; " +
			"déplacez ces secteurs dans sites/<site>/sectors/ (« sectors: » se met dans site.yaml)")
	}
	slugs := found
	if len(t.SiteOrder) > 0 {
		slugs = nil
		seen := map[string]bool{}
		for _, e := range t.SiteOrder {
			if e == "" || strings.ContainsAny(e, "/\\") || e == "." || e == ".." {
				return i18n.Errorf("topo.yaml : sites : %q n'est pas un nom de dossier de site", e)
			}
			if seen[e] {
				return i18n.Errorf("topo.yaml : sites : %q en double", e)
			}
			seen[e] = true
			slugs = append(slugs, e)
		}
	}
	for _, slug := range slugs {
		st, err := t.loadSite(dir, d, slug)
		if err != nil {
			return err
		}
		t.Sites = append(t.Sites, st)
	}
	return nil
}

func (t *Topo) loadImplicitSite(dir, topoPath string, d *Draft, files []string) error {
	st := &Site{
		Name: t.Title, Slug: t.Slug, Dir: dir, Path: topoPath, Implicit: true,
		Location: t.LegacyLocation, Parking: t.LegacyParking, Foot: t.LegacyFoot, Panorama: t.Panorama, Order: t.LegacyOrder,
	}
	st.Root = dir
	st.MTime = t.MTime
	if err := st.loadSectors(dir, d, files, t.System, "topo.yaml", "topo"); err != nil {
		return err
	}
	t.Sites = []*Site{st}
	return nil
}

// loadSite charge sites/<slug>/site.yaml et les secteurs du site (topo autonome :
// tout reste confiné au dossier du topo).
func (t *Topo) loadSite(dir string, d *Draft, slug string) (*Site, error) {
	rel := SitesDir + "/" + slug + "/" + SiteFile
	sp, err := safefs.Resolve(dir, dir, rel)
	if err != nil {
		return nil, refErr("topo.yaml", "sites", slug, err)
	}
	return t.readSite(dir, sp, slug, rel, d, "topo")
}

// readSite lit le site.yaml sp et les secteurs du site. root est le dossier hors
// duquel aucun fichier du site ne peut être lu : celui du topo (topo autonome) ou
// celui du site (bibliothèque) ; scope (« topo » ou « site ») nomme ce dossier
// dans les messages. rel est le chemin de site.yaml tel qu'il est affiché.
func (t *Topo) readSite(root, sp, slug, rel string, d *Draft, scope string) (*Site, error) {
	where := rel
	data, ok := d.Sites[sp]
	var siteMTime int64
	if !ok {
		var err error
		if data, siteMTime, err = ReadFileStable(sp); err != nil {
			return nil, i18n.Errorf("site %q : %s introuvable ou illisible : %w", slug, rel, err)
		}
	}
	st := &Site{}
	if err := strictUnmarshal(data, st); err != nil {
		return nil, fmt.Errorf("%s : %w", where, err)
	}
	st.Slug, st.Dir, st.Path, st.Root = slug, filepath.Dir(sp), sp, root
	st.MTime = siteMTime
	if st.Panorama != nil && st.Panorama.Image != "" {
		var err error
		if st.Panorama.Abs, err = safefs.Resolve(root, st.Dir, st.Panorama.Image); err != nil {
			return nil, refErrScope(scope, where, "panorama.image", st.Panorama.Image, err)
		}
		if err := checkSize(where, "panorama.image", st.Panorama.Abs); err != nil {
			return nil, err
		}
	}
	if st.Poster != nil && st.Poster.Image != "" {
		var err error
		if st.Poster.Abs, err = safefs.Resolve(root, st.Dir, st.Poster.Image); err != nil {
			return nil, refErrScope(scope, where, "poster.image", st.Poster.Image, err)
		}
		if err := checkSize(where, "poster.image", st.Poster.Abs); err != nil {
			return nil, err
		}
	}
	if st.Thumb != "" {
		var err error
		if st.ThumbAbs, err = safefs.Resolve(root, st.Dir, st.Thumb); err != nil {
			return nil, refErrScope(scope, where, "thumb", st.Thumb, err)
		}
		if err := checkSize(where, "thumb", st.ThumbAbs); err != nil {
			return nil, err
		}
	}
	if err := st.CoverDesign.resolveImages(root, st.Dir, where); err != nil {
		return nil, err
	}
	if st.Cover != "" {
		var err error
		if st.CoverAbs, err = safefs.Resolve(root, st.Dir, st.Cover); err != nil {
			return nil, refErrScope(scope, where, "cover", st.Cover, err)
		}
		if err := checkSize(where, "cover", st.CoverAbs); err != nil {
			return nil, err
		}
	}
	if err := st.loadPages(root, where, scope, d.Pages); err != nil {
		return nil, err
	}
	files := st.Order
	if len(files) == 0 {
		files = globYAML(st.Dir, SectorsDir)
	}
	if err := st.loadSectors(root, d, files, t.System, where, scope); err != nil {
		return nil, err
	}
	return st, nil
}

// loadSectors charge les secteurs listés (chemins relatifs au dossier du site ;
// un nom sans dossier désigne un fichier de sectors/).
func (st *Site) loadSectors(root string, d *Draft, files []string, sys grade.System, where, scope string) error {
	// Chaque secteur se lit seul (fichier, YAML, dimensions des photos) : en parallèle, un téléphone ouvre un gros topo
	// plusieurs fois plus vite. L'ordre des secteurs et la première erreur (dans l'ordre des fichiers) ne changent pas.
	out, errs := make([]*Sector, len(files)), make([]error, len(files))
	var wg sync.WaitGroup
	slots := make(chan struct{}, max(1, runtime.GOMAXPROCS(0)))
	for i, f := range files {
		f = filepath.ToSlash(f)
		if !strings.Contains(f, "/") {
			f = "sectors/" + f
		}
		sp, err := safefs.Resolve(root, st.Dir, f)
		if err != nil {
			errs[i] = refErrScope(scope, where, "sectors", f, err)
			break // les suivants ne comptent plus : cette erreur est la première
		}
		b, draft := d.Sectors[sp]
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			if draft {
				out[i], errs[i] = loadSectorData(root, sp, b, sys, scope)
				return
			}
			b, mt, err := ReadFileStable(sp)
			if err != nil {
				errs[i] = err
				return
			}
			if out[i], errs[i] = loadSectorData(root, sp, b, sys, scope); errs[i] == nil {
				out[i].MTime = mt
			}
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			return err
		}
		st.Sectors = append(st.Sectors, out[i])
	}
	return nil
}

// refErr décrit une référence de fichier refusée.
func refErr(where, field, value string, err error) error {
	return refErrScope("topo", where, field, value, err)
}

// refErrScope est refErr pour un fichier confiné au dossier du « topo » ou du
// « site » (bibliothèque : un site ne lit que ses propres fichiers).
func refErrScope(scope, where, field, value string, err error) error {
	if errors.Is(err, safefs.ErrEscape) {
		extra := ""
		if scope == "site" {
			extra = " ; un site de bibliothèque ne lit que ses propres fichiers (copiez l'image dans son dossier images/)"
		}
		return i18n.Errorf("%s : %s %q sort du dossier du %s (chemin absolu, « .. » ou lien symbolique refusés)%s", where, field, value, scope, extra)
	}
	return fmt.Errorf("%s : %s %q : %w", where, field, value, err)
}

// checkSize refuse une image dont les dimensions dépassent les plafonds.
// Une image absente ou illisible n'est pas ici une erreur (c'est Check qui la signale).
func checkSize(where, field, abs string) error {
	if _, _, err := imgproc.ProbeFile(abs); errors.Is(err, imgproc.ErrTooLarge) {
		return fmt.Errorf("%s : %s %q : %w", where, field, filepath.Base(abs), err)
	}
	return nil
}

// loadSectorData : scope (« topo » ou « site ») nomme dans les messages le
// dossier root qui confine les fichiers du secteur.
func loadSectorData(topoDir, path string, data []byte, sys grade.System, scope string) (*Sector, error) {
	var err error
	s := &Sector{}
	if err := strictUnmarshal(data, s); err != nil {
		return nil, fmt.Errorf("%s : %w", filepath.Base(path), err)
	}
	for _, r := range s.Routes {
		if r == nil {
			return nil, i18n.Errorf("%s : une voie est vide (« - » sans contenu dans routes)", filepath.Base(path))
		}
	}
	s.Path = path
	s.Slug = SectorSlug(filepath.Base(path))
	if s.Slug == "" {
		s.Slug = Slugify(s.Name)
	}
	sdir := filepath.Dir(path)
	where := filepath.Base(path)
	// resolve confine une référence au topo puis lit les dimensions de l'image.
	resolve := func(field, file string) (string, int, int, error) {
		if file == "" {
			return "", 0, 0, nil // « sans file » est signalé par Check
		}
		abs, err := safefs.Resolve(topoDir, sdir, file)
		if err != nil {
			return "", 0, 0, refErrScope(scope, where, field, file, err)
		}
		w, h, err := imageSize(abs)
		if err != nil {
			return "", 0, 0, fmt.Errorf("%s : %s %q : %w", where, field, file, err)
		}
		return abs, w, h, nil
	}
	for i := range s.Photos {
		p := &s.Photos[i]
		if p.Abs, p.Width, p.Height, err = resolve("photos.file", p.File); err != nil {
			return nil, err
		}
		for j := range p.References {
			ref := &p.References[j]
			if ref.Abs, ref.Width, ref.Height, err = resolve("references.file", ref.File); err != nil {
				return nil, err
			}
		}
	}
	for i := range s.Illustrations {
		il := &s.Illustrations[i]
		if il.Abs, il.Width, il.Height, err = resolve("illustrations.file", il.File); err != nil {
			return nil, err
		}
	}
	for _, r := range s.Routes {
		if r.Line != nil && r.Line.Photo == "" && len(s.Photos) == 1 {
			r.Line.Photo = s.Photos[0].ID
		}
		if sys != nil {
			r.GradeAuto, r.LengthAuto = r.AutoGrade(sys), r.AutoLength()
			r.Parsed, _ = sys.Parse(r.EffGrade())
		}
	}
	AlignFromAll(s.Routes) // départs communs : premier point recollé sur le relais de la référence (photo par photo)
	return s, nil
}

func strictUnmarshal(data []byte, v any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	return dec.Decode(v)
}

// imageSize lit les dimensions de l'image sans la décoder. Une image absente
// ou illisible donne 0×0 (Check la signale) ; une image trop grande est une erreur.
func imageSize(path string) (w, h int, err error) {
	cfg, _, err := imgproc.ProbeFile(path)
	if errors.Is(err, imgproc.ErrTooLarge) {
		return 0, 0, err
	}
	if err != nil {
		return 0, 0, nil
	}
	return cfg.Width, cfg.Height, nil
}

// Slugify produit un identifiant ASCII minuscule pour une URL ou un fichier.
func Slugify(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range accents.Replace(strings.ToLower(s)) {
		switch {
		case r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
			dash = false
		default:
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	return strings.Trim(b.String(), "-")
}

// SectorNameKey : clé de comparaison des noms de secteur : casse, accents, apostrophes (' ou ’), espaces et
// ponctuation n'y comptent pas. Deux secteurs d'un même site ne devraient pas partager la même clé.
func SectorNameKey(name string) string {
	return Slugify(strings.NewReplacer("’", " ", "‘", " ", "ʼ", " ", "'", " ").Replace(name))
}

// SectorByName renvoie le secteur du site de même nom (selon SectorNameKey), ou nil.
func (st *Site) SectorByName(name string) *Sector {
	k := SectorNameKey(name)
	if k == "" {
		return nil
	}
	for _, s := range st.Sectors {
		if SectorNameKey(s.Name) == k {
			return s
		}
	}
	return nil
}

var accents = strings.NewReplacer(
	"à", "a", "â", "a", "ä", "a", "á", "a", "ç", "c", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"î", "i", "ï", "i", "í", "i", "ô", "o", "ö", "o", "ó", "o", "ù", "u", "û", "u", "ü", "u",
	"ú", "u", "ÿ", "y", "ñ", "n", "œ", "oe", "æ", "ae", "’", "", "'", "",
)
