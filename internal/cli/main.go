// Package cli : la ligne de commande croquis (ancien nom : topo). Elle écrit des topos d'escalade
// (YAML + Markdown + photos) et produit un PDF (Typst) et un site web statique.
package cli

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"slices"
	"strings"
	"syscall"
	"time"
	"unicode"

	"github.com/puppetmaster/topos/internal/editor"
	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/recent"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/render/site"
	"github.com/puppetmaster/topos/internal/safefs"
	"github.com/puppetmaster/topos/internal/sysdns"
	"github.com/puppetmaster/topos/internal/theme"
)

// version : celle du programme (cmd/croquis, cmd/topo : -ldflags "-X main.version=v1.2.3"),
// donnée à Main.
var version = "dev"

var usageText = i18n.K(`croquis — topos d'escalade en données (ancien nom : topo)

Usage :
  croquis init <dir>                 squelette de topo autonome (un site, un secteur) ; alias : croquis new
  croquis init --library <dir> [--name n]
                                  bibliothèque vide (sites partagés + topos qui en choisissent)
  croquis new-topo <biblio> <titre> [--sites a,b]
                                  nouveau topo de la bibliothèque, avec des sites existants
  croquis new-site <biblio> <nom>    nouveau site dans la bibliothèque
  croquis new-sector <dir> [--site s] <nom>
                                  nouveau fichier secteur (dir : topo ou bibliothèque ; --site s
                                  obligatoire s'il y a plusieurs sites)
  croquis migrate [--dry-run] <dir>  convertit un topo hérité (sectors/ à la racine) au format à sites
  croquis migrate --library <cible> [--name n] [--rename-site a=b] [--rename-topo a=b] [--dry-run] <topo>...
                                  copie un ou plusieurs topos autonomes dans une bibliothèque (nouvelle
                                  ou existante) ; les sources ne sont jamais modifiées
  croquis check [dir]                validation d'un topo, ou de toute une bibliothèque (topos et sites)
  croquis build [dir] [--pdf] [--site] [--site-pdf] [-o dossier] [--topo t] [--allow-external-theme] [--typst-timeout d]
                                  génère <dossier>/pdf/<slug>.pdf et <dossier>/site/
                                  (par défaut les deux ; dossier = <dir>/build) ; bibliothèque : tous ses
                                  topos (<biblio>/topos/<t>/build, ou <dossier>/<t> avec -o), --topo t pour
                                  un seul ; <biblio>/topos/<t> en construit un seul
                                  imprimerie : [--print [--bleed mm] [--binding mm] [--spine mm] [--paper mm]
                                  [--pdfx [--icc profil]]] (PDF prêt à imprimer, dos carré collé)
  croquis serve [dir] [--addr a] [--preview-addr a] [--root d] [--pdf] [--allow-external-theme] [--allow-host h,…] [--app] [--typst-timeout d]
                                  éditeur sur /edit (topos, sites, secteurs, tracés) + pages web des topos
                                  avec rechargement auto ; dir : une bibliothèque, un de ses topos
                                  (<biblio>/topos/x) ou sites (<biblio>/sites/y : la bibliothèque s'ouvre
                                  dessus), ou un topo autonome (écoute réseau : un jeton d'accès est
                                  exigé, affiché au démarrage)
  croquis clone <compte/dépôt | adresse> [dossier]
                                  copie le dépôt des données d'un topo ou d'une bibliothèque (accès du
                                  compte connecté par « Publier », sinon de git sur la machine) ;
                                  dossier par défaut : le nom du dépôt sans « -donnees »
  croquis translations export [dir] [-lang l] [-o fichier.po] [--force]
  croquis translations import [-lang l] <fichier.po> [dir]
                                  textes du topo à traduire, en catalogue gettext (.po) pour un traducteur ;
                                  l'import écrit ses traductions (les « fuzzy » restent à revoir) ;
                                  l'export n'écrase un fichier existant qu'avec --force
  croquis version                    affiche la version

Toutes les options : croquis <commande> -h

Un thème est du code (gabarits HTML, JS, Typst) : n'utilisez que des thèmes de confiance.
Un thème situé hors du dossier du topo est refusé sauf avec --allow-external-theme.
`)

// usage : l'aide de la commande, dans la langue de l'interface.
func usage() string { return i18n.S(usageText) }

// newFlagSet : les options d'une sous-commande ; l'aide (-h) est dans la langue de l'interface.
func newFlagSet(name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(flagOut{os.Stderr})
	fs.Usage = func() {
		w := fs.Output()
		fmt.Fprint(w, i18n.S("Options de croquis %s :\n", name))
		fs.VisitAll(func(f *flag.Flag) {
			typ, help := flag.UnquoteUsage(f)
			line := "  -" + f.Name
			if typ != "" {
				line += " " + typ
			}
			line += "\n    \t" + strings.ReplaceAll(help, "\n", "\n    \t")
			switch f.DefValue {
			case "", "false", "0", "0s", "[]", "map[]":
			default:
				line += i18n.S(" (défaut : %s)", f.DefValue)
			}
			fmt.Fprintln(w, line)
		})
	}
	return fs
}

// Main : la commande croquis (os.Args), version v ; cmd/croquis et l'ancien nom cmd/topo
// (gardé pour les workflows de publication déjà installés, qui compilent ./cmd/topo).
func Main(v string) {
	if v != "" {
		version = v
		render.Version = v
	}
	i18n.SetLang(i18n.FromEnv())
	sysdns.Setup() // Android : serveurs DNS donnés par l'application
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage())
		os.Exit(2)
	}
	var err error
	switch cmd, args := os.Args[1], os.Args[2:]; cmd {
	case "init", "new":
		err = cmdInit(args)
	case "migrate":
		err = cmdMigrate(args)
	case "new-sector":
		err = cmdNewSector(args)
	case "new-topo":
		err = cmdNewTopo(args)
	case "new-site":
		err = cmdNewSite(args)
	case "check":
		err = cmdCheck(args)
	case "build":
		err = cmdBuild(args)
	case "serve":
		err = cmdServe(args)
	case "clone":
		err = cmdClone(args)
	case "translations":
		err = cmdTranslations(args)
	case "version", "--version":
		fmt.Print(i18n.S("croquis %s (format des fichiers : %d)\n", version, model.FormatVersion))
	case "help", "-h", "--help":
		fmt.Print(usage())
	default:
		fmt.Fprint(os.Stderr, i18n.S("commande inconnue %q\n\n%s", cmd, usage()))
		os.Exit(2)
	}
	if errors.Is(err, flag.ErrHelp) {
		return // -h d'une commande : l'aide est affichée, ce n'est pas une erreur
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "croquis:", i18n.Localize(err, i18n.Lang()))
		os.Exit(1)
	}
}

// flagOut : la sortie des options. Le paquet flag y écrit lui-même ses erreurs, en anglais ; elles sont
// retraduites par flagError, qui les renvoie à Main : on ne les imprime pas deux fois.
type flagOut struct{ w io.Writer }

func (o flagOut) Write(p []byte) (int, error) {
	if _, ok := flagError(errors.New(strings.TrimSpace(string(p)))); ok {
		return len(p), nil
	}
	return o.w.Write(p)
}

var (
	flagUndefined = regexp.MustCompile(`^flag provided but not defined: (-\S+)$`)
	flagNeedsArg  = regexp.MustCompile(`^flag needs an argument: (-\S+)$`)
	flagInvalid   = regexp.MustCompile(`^(?:invalid value (".*") for flag (-\S+): (.*)|invalid boolean value (".*") for (-\S+): (.*))$`)
)

// flagError : l'erreur du paquet flag (anglais) en message traduit ; ok est faux si err n'en est pas une.
func flagError(err error) (error, bool) {
	m := err.Error()
	switch {
	case flagUndefined.MatchString(m):
		return i18n.Errorf("option inconnue : %s (liste : croquis help, ou -h après la commande)", flagUndefined.FindStringSubmatch(m)[1]), true
	case flagNeedsArg.MatchString(m):
		return i18n.Errorf("l'option %s demande une valeur", flagNeedsArg.FindStringSubmatch(m)[1]), true
	case flagInvalid.MatchString(m):
		g := flagInvalid.FindStringSubmatch(m)
		if g[1] != "" {
			return i18n.Errorf("valeur %s invalide pour l'option %s : %s", g[1], g[2], g[3]), true
		}
		return i18n.Errorf("valeur %s invalide pour l'option %s : %s", g[4], g[5], g[6]), true
	}
	return err, false
}

// parseArgs accepte options et arguments positionnels mélangés.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			err, _ = flagError(err)
			return nil, err
		}
		args = fs.Args()
		if len(args) == 0 {
			return pos, nil
		}
		pos = append(pos, args[0])
		args = args[1:]
	}
}

func dirArg(pos []string) string {
	if len(pos) > 0 {
		return pos[0]
	}
	return "."
}

// kvFlag est une option répétable « a=b » (--rename-site a=b --rename-site c=d).
type kvFlag map[string]string

func (k kvFlag) String() string { return fmt.Sprint(map[string]string(k)) }

func (k kvFlag) Set(v string) error {
	a, b, ok := strings.Cut(v, "=")
	if !ok || strings.TrimSpace(a) == "" || strings.TrimSpace(b) == "" {
		return i18n.Errorf("%q : attendu « ancien=nouveau »", v)
	}
	k[strings.TrimSpace(a)] = strings.TrimSpace(b)
	return nil
}

// loadChecked charge un topo (autonome ou de bibliothèque) et refuse une erreur de Check.
func loadChecked(dir string) (*model.Topo, error) {
	t, err := model.Load(dir)
	if err != nil {
		return nil, err
	}
	for _, is := range t.Check() {
		if !is.Warning {
			return nil, i18n.Errorf("le topo %s est invalide (lancez `croquis check`) : %s", t.Slug, is.Line(i18n.Lang()))
		}
	}
	return t, nil
}

// wrongSite refuse un dossier de site de bibliothèque donné à la place d'un topo ou d'une bibliothèque.
func wrongSite(dir string, kind model.DirKind, lib string) error {
	if kind == model.KindLibrarySite {
		return i18n.Errorf("%s est un site de la bibliothèque %s : donnez la bibliothèque (%s) ou l'un de ses topos (%s)",
			dir, lib, lib, filepath.Join(lib, model.ToposDir, "<topo>"))
	}
	return nil
}

func cmdCheck(args []string) error {
	fs := newFlagSet("check")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	dir := dirArg(pos)
	kind, lib, err := model.Classify(dir)
	if err != nil {
		return err
	}
	if err := wrongSite(dir, kind, lib); err != nil {
		return err
	}
	if kind == model.KindLibrary {
		return checkLibrary(dir)
	}
	t, err := model.Load(dir)
	if err != nil {
		return err
	}
	nerr := 0
	for _, is := range t.Check() {
		fmt.Println(is.Line(i18n.Lang()))
		if !is.Warning {
			nerr++
		}
	}
	routes := 0
	for _, s := range t.AllSectors() {
		routes += len(s.Routes)
	}
	if nerr > 0 {
		return i18n.Errorf("%d erreur(s)", nerr)
	}
	fmt.Print(i18n.S("ok : %q, %d site(s), %d secteur(s), %d voie(s)\n", t.Title, len(t.Sites), t.NumSectors(), routes))
	return nil
}

// checkLibrary vérifie tous les topos et tous les sites d'une bibliothèque.
func checkLibrary(dir string) error {
	l, err := model.OpenLibrary(dir)
	if err != nil {
		return err
	}
	nerr := 0
	for _, is := range l.Check() {
		fmt.Println(is.Line(i18n.Lang()))
		if !is.Warning {
			nerr++
		}
	}
	routes := 0
	for _, s := range l.Sites {
		routes += s.Routes
	}
	if nerr > 0 {
		return i18n.Errorf("%d erreur(s)", nerr)
	}
	fmt.Print(i18n.S("ok : bibliothèque %q, %d topo(s), %d site(s), %d voie(s)\n", l.Name, len(l.Topos), len(l.Sites), routes))
	return nil
}

// buildOpts regroupe les options de génération d'un topo.
type buildOpts struct {
	pdf, site    bool
	sitePDF      bool   // -site-pdf : PDF joint au site
	out          string // -o (vide : <topo>/build) ; bibliothèque : <out>/<topo>
	allowExt     bool
	typstTimeout time.Duration
	print        *render.Print // --print : PDF pour une imprimerie (<sortie>/print)
}

func cmdBuild(args []string) error {
	fs := newFlagSet("build")
	doPDF := fs.Bool("pdf", false, i18n.S("générer le PDF"))
	doSite := fs.Bool("site", false, i18n.S("générer le site"))
	sitePDF := fs.Bool("site-pdf", false, i18n.S("joindre le PDF au site (lien de téléchargement sur l'accueil ; implique -pdf et -site)"))
	out := fs.String("o", "", i18n.S("dossier de sortie (défaut : <topo>/build ; bibliothèque : <topo>/build de chaque topo, ou <dossier>/<topo> avec -o) ; <dossier>/site et <dossier>/pdf sont recréés à chaque génération (refusé s'ils existent, non vides, sans avoir été créés par croquis)"))
	only := fs.String("topo", "", i18n.S("bibliothèque : ne générer que ce topo (identifiant du dossier dans topos/)"))
	allowExt := fs.Bool("allow-external-theme", false, i18n.S("autorise un thème situé hors du dossier du topo (thème de confiance seulement)"))
	typstTimeout := fs.Duration("typst-timeout", 0, i18n.S("durée maximale de typst (défaut : TOPO_TYPST_TIMEOUT ou 5m)"))
	doPrint := fs.Bool("print", false, i18n.S("PDF pour une imprimerie, reliure dos carré collé (<sortie>/print) : pages intérieures avec fond perdu et marge de reliure, couverture à plat avec le dos"))
	bleed := fs.Float64("bleed", render.PrintBleed, i18n.S("--print : fond perdu, en mm"))
	binding := fs.Float64("binding", render.PrintBinding, i18n.S("--print : marge ajoutée côté dos, en mm"))
	spine := fs.Float64("spine", 0, i18n.S("--print : épaisseur du dos en mm, donnée par l'imprimeur (défaut : nombre de feuilles × --paper)"))
	paper := fs.Float64("paper", render.PrintPaper, i18n.S("--print : épaisseur d'une feuille en mm (calcul du dos)"))
	pdfx := fs.Bool("pdfx", false, i18n.S("--print : aussi en PDF/X-4 CMJN (fichiers -x4 ; Ghostscript nécessaire)"))
	icc := fs.String("icc", "", i18n.S("--print --pdfx : profil CMJN (défaut : FOGRA39 s'il est installé, sinon celui de Ghostscript)"))
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if *sitePDF {
		*doPDF, *doSite = true, true
	}
	if !*doPDF && !*doSite && !*doPrint {
		*doPDF, *doSite = true, true
	}
	o := buildOpts{pdf: *doPDF, site: *doSite, sitePDF: *sitePDF, out: *out, allowExt: *allowExt, typstTimeout: *typstTimeout}
	if *doPrint {
		if *bleed < 0 || *bleed > 10 || *binding < 0 || *binding > 20 || *spine < 0 || *spine > 100 || *paper <= 0 || *paper > 1 {
			return i18n.New("--print : --bleed de 0 à 10 mm, --binding de 0 à 20, --spine de 0 à 100, --paper de 0 à 1")
		}
		o.print = &render.Print{Bleed: *bleed, Binding: *binding, Spine: *spine, Paper: *paper, PDFX: *pdfx, ICC: *icc}
	} else if *pdfx || *icc != "" {
		return i18n.New("--pdfx et --icc s'utilisent avec --print")
	}
	dir := dirArg(pos)
	kind, lib, err := model.Classify(dir)
	if err != nil {
		return err
	}
	if err := wrongSite(dir, kind, lib); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if kind != model.KindLibrary {
		if *only != "" {
			return i18n.Errorf("--topo ne s'applique qu'à une bibliothèque (%s n'en est pas une)", dir)
		}
		t, err := loadChecked(dir)
		if err != nil {
			return err
		}
		outDir := o.out
		if outDir == "" {
			outDir = filepath.Join(t.Dir, "build")
		}
		return buildTopo(ctx, t, o, outDir)
	}
	l, err := model.OpenLibrary(dir)
	if err != nil {
		return err
	}
	var todo []*model.TopoSummary
	for _, ts := range l.Topos {
		if *only == "" || ts.Slug == *only {
			todo = append(todo, ts)
		}
	}
	switch {
	case *only != "" && len(todo) == 0:
		return i18n.Errorf("topo %q inconnu dans la bibliothèque %q", *only, l.Name)
	case len(todo) == 0:
		return i18n.Errorf("la bibliothèque %q n'a aucun topo : créez-en un avec `croquis new-topo %s <titre>`", l.Name, dir)
	}
	// tout est vérifié avant de générer quoi que ce soit
	topos := make([]*model.Topo, 0, len(todo))
	var bad []string
	for _, ts := range todo {
		if ts.Err != nil {
			bad = append(bad, i18n.S("topo %s : %v", ts.Slug, ts.Err))
			continue
		}
		t, err := loadChecked(ts.Dir)
		if err != nil {
			bad = append(bad, err.Error())
			continue
		}
		topos = append(topos, t)
	}
	if len(bad) > 0 {
		return i18n.Errorf("rien n'a été généré : %s", strings.Join(bad, " ; "))
	}
	for _, t := range topos {
		outDir := filepath.Join(t.Dir, "build")
		if o.out != "" {
			outDir = filepath.Join(o.out, t.Slug)
		}
		fmt.Print(i18n.S("topo %s\n", t.Slug))
		if err := buildTopo(ctx, t, o, outDir); err != nil {
			return i18n.Errorf("topo %s : %w", t.Slug, err)
		}
	}
	return nil
}

// buildTopo génère le PDF et/ou le site de t dans outDir/pdf et outDir/site.
func buildTopo(ctx context.Context, t *model.Topo, o buildOpts, outDir string) error {
	// sites en construction : nommés (grisés), sans aucune de leurs pages
	t, err := t.WithoutDrafts()
	if err != nil {
		return err
	}
	th, err := theme.Load(t.Dir, t.Theme, o.allowExt)
	if err != nil {
		return err
	}
	defer func() { _ = th.Close() }()
	if outDir, err = filepath.Abs(outDir); err != nil {
		return err
	}
	// <topo>/build (défaut, ou donné explicitement comme par le Taskfile) est le
	// dossier de sortie de topo ; tout autre -o peut contenir des fichiers de l'utilisateur.
	defaultOut := outDir == filepath.Join(t.Dir, "build")
	// Un topo partagé peut contenir build/ (ou un sous-dossier) en lien symbolique :
	// on refuse avant de supprimer ou d'écrire quoi que ce soit.
	// cache d'images durable, hors du dossier de sortie (voir imgproc.DefaultDir) ;
	// à défaut de dossier de cache utilisateur : <sortie>/.cache/img
	cacheDir, err := imgproc.DefaultDir()
	inOut := err != nil
	if inOut {
		cacheDir = filepath.Join(outDir, ".cache", "img")
	}
	if err := safefs.CheckOutputDir(t.Dir, outDir); err != nil {
		return err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	if inOut {
		if err := safefs.CheckOutputDir(outDir, cacheDir); err != nil {
			return err
		}
	}
	// dossiers produits : site/, puis pdf/, pdf-1955/, pdf-sites/, pdf-choices/, pdf-posters/ et print/ de la langue principale et, pour
	// chaque autre langue publiée, <langue>/pdf/, <langue>/pdf-1955/, <langue>/pdf-sites/, <langue>/pdf-choices/, <langue>/pdf-posters/ et <langue>/print/
	langs := t.PublishedLangs()
	outs := []string{"site"}
	for _, l := range langs {
		for _, r := range []string{"pdf", "pdf-1955", "pdf-sites", "pdf-choices", "pdf-posters", "print"} {
			outs = append(outs, filepath.Join(langDir(t, l), r))
		}
	}
	for _, r := range outs {
		if err := safefs.CheckOutputDir(outDir, filepath.Join(outDir, r)); err != nil {
			return err
		}
	}
	if defaultOut {
		// <topo>/build est le dossier de sortie de topo : on adopte celui d'une
		// version antérieure (sans marqueur). Un dossier -o n'est jamais adopté.
		for _, r := range outs {
			if err := safefs.Adopt(filepath.Join(outDir, r)); err != nil {
				return err
			}
		}
	}
	cache := &imgproc.Cache{Dir: cacheDir}
	defer func() {
		if err := cache.Close(); err != nil { // enregistre l'index des sources
			fmt.Fprintln(os.Stderr, i18n.S("croquis : cache d'images :"), err)
		}
	}()
	limitMemory()
	logf := func(f string, a ...any) { fmt.Println(strings.TrimRight(i18n.S(f, a...), "\n")) }

	rcFor := func(tt *model.Topo, dir string) *render.Context {
		return &render.Context{Topo: tt, Theme: th, OutDir: dir, Cache: cache, Logf: logf, TypstTimeout: o.typstTimeout}
	}
	sr := site.Renderer{LangPDFs: map[string]site.PDFSet{}}
	for _, l := range langs {
		tl, dir := t.Localized(l), filepath.Join(outDir, langDir(t, l))
		set := site.PDFSet{Covers: map[string]string{}} // miniatures de couverture (fenêtre de choix des PDF du site web)
		if o.pdf {
			// la miniature ne sert qu'au site web (PDF joint) : pas de seconde passe sinon
			if err := (pdf.Renderer{Cover: o.sitePDF}).Render(ctx, rcFor(tl, filepath.Join(dir, "pdf"))); err != nil {
				return i18n.Errorf("pdf : %w", err)
			}
			set.PDF = filepath.Join(dir, "pdf", tl.FileBase()+".pdf")
			set.Covers[""] = pdf.CoverPath(filepath.Join(dir, "pdf"), tl.FileBase())
			// version « 1955 » proposée en plus (version_1955 de topo.yaml) : tout le topo, dans pdf-1955/
			if set.PDF1955, err = build1955(ctx, rcFor(tl, filepath.Join(dir, "pdf-1955")), o.sitePDF); err != nil {
				return err
			}
			if set.PDF1955 != "" {
				set.Covers[site.Cover1955] = pdf.CoverPath(filepath.Dir(set.PDF1955), tl.FileBase())
			}
			// topo à plusieurs sites : aussi le PDF de chaque site seul (pdf-sites/<site>/)
			if t.MultiSite() {
				if set.SitePDFs, err = buildSitePDFs(ctx, tl, filepath.Join(dir, "pdf-sites"), o.sitePDF, rcFor, tl.ForSite, ""); err != nil {
					return err
				}
				for slug, p := range set.SitePDFs {
					set.Covers[slug] = pdf.CoverPath(filepath.Dir(p), strings.TrimSuffix(filepath.Base(p), ".pdf"))
				}
			}
			// fascicule des voies choisies de chaque site qui en a (pdf-choices/<site>/) ; sans fascicule, un
			// dossier d'une génération précédente est vidé
			bdir := filepath.Join(dir, "pdf-choices")
			if _, statErr := os.Lstat(bdir); t.PDF.Booklet || statErr == nil {
				forBooklet := func(slug string) *model.Topo { return pdf.BookletTopo(tl, slug) }
				if set.Booklets, err = buildSitePDFs(ctx, tl, bdir, o.sitePDF, rcFor, forBooklet, pdf.ScopeChoices); err != nil {
					return err
				}
				for slug, p := range set.Booklets {
					set.Covers[site.BookletCoverKey(slug)] = pdf.CoverPath(filepath.Dir(p), strings.TrimSuffix(filepath.Base(p), ".pdf"))
				}
			}
			// affiche de chaque site qui en demande une (pdf-posters/<site>/), de la même façon
			pdir := filepath.Join(dir, "pdf-posters")
			if _, statErr := os.Lstat(pdir); statErr == nil || slices.ContainsFunc(tl.Sites, func(st *model.Site) bool { return st.Poster != nil }) {
				if set.Posters, err = buildSitePDFs(ctx, tl, pdir, false, rcFor, tl.PosterTopo, pdf.ScopePoster); err != nil {
					return err
				}
			}
		}
		if o.print != nil {
			rc := rcFor(tl, filepath.Join(dir, "print"))
			rc.Print = o.print
			if err := (pdf.Renderer{}).Render(ctx, rc); err != nil {
				return i18n.Errorf("pdf (imprimerie) : %w", err)
			}
		}
		if !o.sitePDF || !o.pdf {
			continue
		}
		if l == t.Lang {
			sr.PDF, sr.PDF1955, sr.SitePDFs, sr.Booklets, sr.Posters, sr.Covers = set.PDF, set.PDF1955, set.SitePDFs, set.Booklets, set.Posters, set.Covers // générés juste avant
		} else {
			sr.LangPDFs[l] = set
		}
	}
	if o.site {
		if err := sr.Render(ctx, rcFor(t, filepath.Join(outDir, "site"))); err != nil {
			return i18n.Errorf("site : %w", err)
		}
	}
	// purge légère (au plus une fois par jour) : sans conséquence si elle échoue
	if res, ran, err := cache.AutoPurge(); err != nil {
		fmt.Fprintln(os.Stderr, i18n.S("croquis : purge du cache d'images :"), err)
	} else if ran && res.Removed > 0 {
		logf("cache d'images purgé : %s", res)
	}
	return nil
}

// langDir : dossier de sortie des PDF d'une langue, relatif au dossier de sortie : "" pour la langue principale
// (pdf/, pdf-sites/, print/), la langue pour une autre (en/pdf/…).
func langDir(t *model.Topo, lang string) string {
	if lang == t.Lang {
		return ""
	}
	return lang
}

// build1955 génère le PDF de la version « 1955 » dans rc.OutDir et renvoie son chemin ; vide si le topo n'en propose pas
// (render.Version1955) : le PDF d'une génération précédente est alors retiré.
func build1955(ctx context.Context, rc *render.Context, cover bool) (string, error) {
	drawn, closeTheme, err := render.Version1955(rc)
	if err != nil {
		return "", err
	}
	defer closeTheme()
	if drawn == nil {
		if _, err := os.Lstat(rc.OutDir); err != nil {
			return "", nil
		}
		root, err := safefs.ResetDirKeep(rc.OutDir)
		if err != nil {
			return "", err
		}
		return "", root.Close()
	}
	if err := (pdf.Renderer{Cover: cover}).Render(ctx, drawn); err != nil {
		return "", i18n.Errorf("PDF de la version 1955 : %w", err)
	}
	return filepath.Join(rc.OutDir, rc.Topo.FileBase()+".pdf"), nil
}

// buildSitePDFs génère un PDF par site dans dir/<site>/ : le topo de chaque site est topoFor(slug)
// (model.Topo.ForSite pour le PDF du site seul, pdf.BookletTopo pour le fascicule des voies
// choisies, model.Topo.PosterTopo pour l'affiche ; nil : rien pour ce site), rendu avec le périmètre scope. Il renvoie leurs chemins par
// site (nil sans aucun). dir est recréé : il appartient à topo (marqueur voisin, comme pdf/ et site/).
func buildSitePDFs(ctx context.Context, t *model.Topo, dir string, cover bool, rcFor func(*model.Topo, string) *render.Context,
	topoFor func(string) *model.Topo, scope string) (map[string]string, error) {
	// dossier recréé, sauf les sous-dossiers des sites actuels (leurs images servent de
	// cache) ; celui d'un site retiré du topo disparaît
	// (un site sans fascicule ne garde rien : un ancien PDF ne reste pas dans la sortie)
	var slugs []string
	tops := map[string]*model.Topo{}
	for _, st := range t.Sites {
		if ts := topoFor(st.Slug); ts != nil {
			tops[st.Slug] = ts
			slugs = append(slugs, st.Slug)
		}
	}
	root, err := safefs.ResetDirKeep(dir, slugs...)
	if err != nil {
		return nil, err
	}
	_ = root.Close() // rien en attente d'écriture
	var out map[string]string
	for _, st := range t.Sites {
		ts := tops[st.Slug]
		if ts == nil {
			continue
		}
		// le marqueur du sous-dossier (fichier voisin) a été supprimé avec le reste : on le remet
		if err := safefs.Adopt(filepath.Join(dir, st.Slug)); err != nil {
			return nil, err
		}
		rc := rcFor(ts, filepath.Join(dir, st.Slug))
		rc.PDFScope = scope
		if err := (pdf.Renderer{Cover: cover}).Render(ctx, rc); err != nil {
			switch scope {
			case pdf.ScopeChoices:
				return nil, i18n.Errorf("fascicule du site %s : %w", st.Name, err)
			case pdf.ScopePoster:
				return nil, i18n.Errorf("affiche du site %s : %w", st.Name, err)
			}
			return nil, i18n.Errorf("PDF du site %s : %w", st.Name, err)
		}
		if out == nil {
			out = map[string]string{}
		}
		out[st.Slug] = filepath.Join(dir, st.Slug, ts.FileBase()+".pdf")
	}
	return out, nil
}

// limitMemory : la parallélisation des images garde de gros tampons ; le GC doit
// serrer avant de gonfler (sauf si l'utilisateur a fixé GOMEMLIMIT). La limite
// suit la mémoire de la machine (2 Go au plus).
func limitMemory() {
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(imgproc.MemoryLimit())
	}
}

func cmdClone(args []string) error {
	if len(args) < 1 || len(args) > 2 || strings.HasPrefix(args[0], "-") {
		return i18n.New("usage : croquis clone <compte/dépôt | adresse> [dossier]")
	}
	dest := editor.CloneName(args[0])
	if len(args) == 2 {
		dest = args[1]
	}
	dir, err := editor.Clone(context.Background(), editor.CloneOptions{Repo: args[0], Dest: dest})
	if err != nil {
		return err
	}
	fmt.Print(i18n.S("copié dans %s ; pour l'ouvrir : croquis serve %s\n", dir, dir))
	return nil
}

func cmdServe(args []string) error {
	limitMemory()
	fs := newFlagSet("serve")
	addr := fs.String("addr", "127.0.0.1:8080", i18n.S("adresse d'écoute"))
	previewAddr := fs.String("preview-addr", "", i18n.S("adresse d'écoute des pages web (hôte:port, :port ou port) ; défaut : le port de l'éditeur + 1, ou un port libre s'il est pris"))
	doPDF := fs.Bool("pdf", false, i18n.S("reconstruire aussi le PDF (servi sur /topo.pdf)"))
	allowExt := fs.Bool("allow-external-theme", false, i18n.S("autorise un thème situé hors du dossier du topo (thème de confiance seulement)"))
	allowHost := fs.String("allow-host", "", i18n.S("noms d'hôte supplémentaires acceptés dans l'en-tête Host (séparés par des virgules)"))
	typstTimeout := fs.Duration("typst-timeout", 0, i18n.S("durée maximale de typst (défaut : TOPO_TYPST_TIMEOUT ou 5m)"))
	// --app : lancé par l'application Android (android/) : jeton exigé même sur 127.0.0.1 (les autres applications
	// du téléphone peuvent joindre ce port), ligne « TOPO_READY <adresse> » que l'application lit pour ouvrir l'éditeur,
	// et « TOPO_ORIGINS <éditeur> <pages web> » : les seules origines locales que sa WebView peut charger.
	app := fs.Bool("app", false, i18n.S("mode application (Android) : jeton exigé, ligne TOPO_READY sur la sortie standard"))
	root := fs.String("root", "", i18n.S("dossier des topos (accueil, menu « Mes topos » : listés, nouveaux topos et copies rangés dedans) ; défaut : ~/Topos"))
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	// sans dossier, hors d'un topo : l'accueil (croquis serve sur cette machine)
	home := len(pos) == 0 && !*app
	if home {
		if k, _, err := model.Classify("."); err == nil && k != model.KindUnknown {
			home = false
		}
	}
	startDir := dirArg(pos)
	if *app && len(pos) == 0 {
		// Android : --root est le dossier choisi dans l'application ; on y ouvre un topo
		if *root == "" {
			return i18n.New("croquis serve --app : donnez un dossier, ou le dossier des topos (--root)")
		}
		if startDir, *root, err = appFolders(*root, recent.Default().Paths()); err != nil {
			return err
		}
	}
	if !home {
		if _, _, err := model.Classify(startDir); err != nil {
			return err
		}
	}
	var hosts []string
	for _, h := range strings.Split(*allowHost, ",") {
		if h = strings.TrimSpace(h); h != "" {
			hosts = append(hosts, h)
		}
	}
	// SIGTERM : arrêt demandé par Android (ou un gestionnaire de services) ; arrêt propre comme Ctrl+C
	// (dernière version automatique de l'historique comprise)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	first := true
	opts := editor.Options{
		Dir: startDir, Addr: *addr, PreviewAddr: *previewAddr, PDF: *doPDF, BuildQuiet: 5 * time.Second, Version: version,
		AllowExternalTheme: *allowExt, AllowedHosts: hosts, TypstTimeout: *typstTimeout, RequireToken: *app, Remote: *app,
		Logf: func(f string, a ...any) { fmt.Println(strings.TrimRight(i18n.S(f, a...), "\n")) },
		Ready: func(editorAddr, previewAddr, token string) {
			if *app {
				// à chaque (re)lancement : les origines que la WebView peut charger (éditeur, pages web) ;
				// la première fois, l'adresse à ouvrir
				fmt.Printf("TOPO_ORIGINS http://%s http://%s\n", editorAddr, previewAddr)
				if first {
					fmt.Printf("TOPO_READY http://%s%s?token=%s\n", editorAddr, editor.EditPath(startDir), token)
					first = false
				}
				return
			}
			// 0.0.0.0 / [::] : adresse d'écoute, pas une adresse à ouvrir (et refusée par le contrôle de Host)
			fix := strings.NewReplacer("0.0.0.0:", "localhost:", "[::]:", "localhost:").Replace
			q := ""
			if token != "" {
				q = "?token=" + token // écoute réseau : le jeton est exigé, il est mis en cookie à la première visite
			}
			// pages web (aperçu) et éditeur (API d'écriture) : deux ports, donc deux origines
			path := "/edit" // après un changement de dossier (menu « Mes topos »)
			if first {
				path, first = editor.EditPath(startDir), false
			}
			fmt.Print(i18n.S("croquis serve : éditeur http://%s%s%s  ·  pages web http://%s/%s  (Ctrl+C pour arrêter)\n", fix(editorAddr), path, q, fix(previewAddr), q))
		},
	}
	if home {
		opts.Dir, first = "", false
	}
	if *root != "" {
		abs, err := filepath.Abs(*root)
		if err != nil {
			return err
		}
		*root = abs
	}
	return serveLoop(ctx, opts, *root, *app)
}

// titleWords met une majuscule à chaque mot (strings.Title est déprécié).
func titleWords(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		r := []rune(w)
		r[0] = unicode.ToUpper(r[0])
		words[i] = string(r)
	}
	return strings.Join(words, " ")
}

// dirTitle : titre proposé d'après le nom du dossier dir, pris sur son chemin absolu
// (« croquis init . » prend le nom du dossier courant, pas « . »).
func dirTitle(dir string) string {
	if abs, err := filepath.Abs(dir); err == nil {
		dir = abs
	}
	return titleWords(strings.ReplaceAll(filepath.Base(dir), "-", " "))
}

func cmdInit(args []string) error {
	fs := newFlagSet("init")
	lib := fs.Bool("library", false, i18n.S("crée une bibliothèque (sites partagés + topos) au lieu d'un topo autonome"))
	name := fs.String("name", "", i18n.S("nom de la bibliothèque (avec --library ; défaut : nom du dossier)"))
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return i18n.Errorf("usage : croquis init [--library [--name n]] <dir>")
	}
	dir := pos[0]
	if *lib {
		return initLibrary(dir, *name)
	}
	if *name != "" {
		return i18n.Errorf("--name n'a de sens qu'avec --library")
	}
	if _, err := os.Stat(filepath.Join(dir, "topo.yaml")); err == nil {
		return i18n.Errorf("%s/topo.yaml existe déjà", dir)
	}
	if _, err := os.Stat(filepath.Join(dir, model.LibraryFile)); err == nil {
		return i18n.Errorf("%s est une bibliothèque : `croquis new-topo` y crée un topo", dir)
	}
	slug, err := model.CreateTopo(dir, dirTitle(dir), true)
	if err != nil {
		return err
	}
	site := path.Join(model.SitesDir, slug)
	fmt.Print(i18n.S("topo créé dans %s (site %s) : ajoutez des photos dans %s/images/ puis `croquis check %s`\n", dir, slug, site, dir))
	return nil
}

func initLibrary(dir, name string) error {
	if name == "" {
		name = dirTitle(dir)
	}
	if err := model.CreateLibrary(dir, name); err != nil {
		return err
	}
	fmt.Print(i18n.S("bibliothèque %q créée dans %s : `croquis new-site %s <nom>` puis `croquis new-topo %s <titre> --sites <site>`\n", name, dir, dir, dir))
	return nil
}

func cmdNewTopo(args []string) error {
	fs := newFlagSet("new-topo")
	sites := fs.String("sites", "", i18n.S("sites du topo, séparés par des virgules (défaut : l'unique site de la bibliothèque)"))
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) < 2 {
		return i18n.Errorf("usage : croquis new-topo <biblio> <titre> [--sites a,b]")
	}
	dir, title := pos[0], strings.Join(pos[1:], " ")
	l, err := openLibraryArg(dir)
	if err != nil {
		return err
	}
	var list []string
	for _, s := range strings.Split(*sites, ",") {
		if s = strings.TrimSpace(s); s != "" {
			list = append(list, s)
		}
	}
	if len(list) == 0 {
		switch len(l.Sites) {
		case 1:
			list = []string{l.Sites[0].Slug}
		case 0:
			return i18n.Errorf("la bibliothèque n'a aucun site : créez-en un avec `croquis new-site %s <nom>`", dir)
		default:
			var names []string
			for _, s := range l.Sites {
				names = append(names, s.Slug)
			}
			return i18n.Errorf("la bibliothèque a %d sites (%s) : précisez --sites a,b", len(l.Sites), strings.Join(names, ", "))
		}
	}
	slug, err := l.CreateTopo(title, list)
	if err != nil {
		return err
	}
	fmt.Println(i18n.S("créé"), filepath.Join(l.Dir, model.ToposDir, slug), i18n.S("(sites :"), strings.Join(list, ", ")+")")
	return nil
}

func cmdNewSite(args []string) error {
	fs := newFlagSet("new-site")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) < 2 {
		return i18n.Errorf("usage : croquis new-site <biblio> <nom>")
	}
	l, err := openLibraryArg(pos[0])
	if err != nil {
		return err
	}
	slug, _, err := l.CreateSite(strings.Join(pos[1:], " "), "", false)
	if err != nil {
		return err
	}
	fmt.Println(i18n.S("créé"), filepath.Join(l.Dir, model.SitesDir, slug), i18n.S("(ajoutez-le à un topo : `croquis new-topo` ou « sites: » de son topo.yaml)"))
	return nil
}

// openLibraryArg ouvre la bibliothèque dir ; un autre dossier est refusé avec son explication.
func openLibraryArg(dir string) (*model.Library, error) {
	kind, lib, err := model.Classify(dir)
	if err != nil {
		return nil, err
	}
	switch kind {
	case model.KindLibrary:
		return model.OpenLibrary(dir)
	case model.KindLibraryTopo, model.KindLibrarySite:
		return nil, i18n.Errorf("%s est dans la bibliothèque %s : donnez la racine de la bibliothèque", dir, lib)
	case model.KindStandalone:
		return nil, i18n.Errorf("%s est un topo autonome, pas une bibliothèque (%s) : `croquis init --library <dir>` en crée une, `croquis migrate --library <dir> %s` y copie ce topo", dir, model.LibraryFile, dir)
	}
	return nil, i18n.Errorf("%s n'est pas une bibliothèque (%s introuvable) : `croquis init --library %s` en crée une", dir, model.LibraryFile, dir)
}

func cmdMigrate(args []string) error {
	fs := newFlagSet("migrate")
	dry := fs.Bool("dry-run", false, i18n.S("affiche le plan sans rien modifier"))
	library := fs.String("library", "", i18n.S("copie les topos autonomes donnés dans cette bibliothèque (créée si besoin) au lieu de convertir sur place"))
	name := fs.String("name", "", i18n.S("avec --library : nom d'une bibliothèque nouvelle (défaut : nom du dossier)"))
	renSite, renTopo := kvFlag{}, kvFlag{}
	fs.Var(renSite, "rename-site", i18n.S("avec --library : renomme un site (a=b, ou topo/a=b) en cas de conflit ; répétable"))
	fs.Var(renTopo, "rename-topo", i18n.S("avec --library : renomme un topo (a=b) en cas de conflit ; répétable"))
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if *library != "" {
		return migrateToLibrary(*library, pos, model.ConvertOptions{Name: *name, RenameSite: renSite, RenameTopo: renTopo}, *dry)
	}
	if *name != "" || len(renSite) > 0 || len(renTopo) > 0 {
		return i18n.Errorf("--name, --rename-site et --rename-topo ne servent qu'avec --library")
	}
	if len(pos) != 1 {
		return i18n.Errorf("usage : croquis migrate [--dry-run] <dir>   ou   croquis migrate --library <cible> <topo> [<topo> …]")
	}
	p, err := model.Migrate(pos[0], *dry)
	if err != nil {
		return err
	}
	fmt.Print(p.Describe())
	if *dry {
		fmt.Println(i18n.S("--dry-run : rien n'a été modifié"))
	} else {
		fmt.Print(i18n.S("topo converti : site %q dans %s ; lancez `croquis check %s`\n", p.Slug, filepath.Join(p.Dir, model.SitesDir, p.Slug), pos[0]))
	}
	return nil
}

func migrateToLibrary(target string, sources []string, opt model.ConvertOptions, dry bool) error {
	if len(sources) == 0 {
		return i18n.Errorf("usage : croquis migrate --library <cible> <topo>... (aucun topo à convertir)")
	}
	p, err := model.ConvertToLibrary(target, sources, opt, dry)
	if err != nil {
		return err
	}
	fmt.Print(p.Describe())
	if dry {
		fmt.Println(i18n.S("--dry-run : rien n'a été créé ni modifié"))
	} else {
		fmt.Print(i18n.S("bibliothèque %s : %d topo(s), %d site(s) créés ; sources inchangées ; lancez `croquis check %s`\n", p.Target, len(p.Topos), len(p.Sites), target))
	}
	return nil
}

func cmdNewSector(args []string) error {
	fs := newFlagSet("new-sector")
	siteSlug := fs.String("site", "", i18n.S("site du nouveau secteur (obligatoire s'il y en a plusieurs)"))
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) < 2 {
		return i18n.Errorf("usage : croquis new-sector <dir> [--site s] <nom>")
	}
	dir, name := pos[0], strings.Join(pos[1:], " ")
	kind, lib, err := model.Classify(dir)
	if err != nil {
		return err
	}
	if err := wrongSite(dir, kind, lib); err != nil {
		return err
	}
	var st *model.Site
	if kind == model.KindLibrary {
		l, err := model.OpenLibrary(dir)
		if err != nil {
			return err
		}
		var cands []*model.SiteSummary
		for _, s := range l.Sites {
			if s.Err == nil && (*siteSlug == "" || s.Slug == *siteSlug) {
				cands = append(cands, s)
			}
		}
		switch {
		case *siteSlug != "" && len(cands) == 0:
			return i18n.Errorf("site %q inconnu (ou cassé) dans la bibliothèque %q", *siteSlug, l.Name)
		case len(cands) == 1:
			st = cands[0].Site
		case len(cands) == 0:
			return i18n.Errorf("la bibliothèque n'a aucun site : `croquis new-site %s <nom>`", dir)
		default:
			return i18n.Errorf("cette bibliothèque a %d sites : précisez --site", len(cands))
		}
	} else {
		t, err := model.Load(dir)
		if err != nil {
			return err
		}
		switch {
		case *siteSlug != "":
			if st = t.Site(*siteSlug); st == nil {
				return i18n.Errorf("site %q inconnu", *siteSlug)
			}
		case len(t.Sites) == 1:
			st = t.Sites[0]
		default:
			return i18n.Errorf("ce topo a %d sites : précisez --site", len(t.Sites))
		}
	}
	rel, err := model.CreateSectorIn(st.Dir, name, true)
	if err != nil {
		return err
	}
	fmt.Println(i18n.S("créé"), filepath.Join(st.Dir, filepath.FromSlash(rel)))
	if len(st.Order) > 0 {
		fmt.Print(i18n.S("attention : %s liste les secteurs (`sectors:`) : ajoutez-y %s\n", filepath.Base(st.Path), filepath.Base(rel)))
	}
	return nil
}
