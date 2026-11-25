// Commande topo : écrit des topos d'escalade (YAML + Markdown + photos) et
// produit un PDF (Typst) et un site web statique.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/puppetmaster/topos/internal/editor"
	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/render/site"
	"github.com/puppetmaster/topos/internal/safefs"
	"github.com/puppetmaster/topos/internal/theme"
)

// version est injectée à la compilation : -ldflags "-X main.version=v1.2.3".
var version = "dev"

const usage = `topo — topos d'escalade en données

Usage :
  topo init <dir>                 squelette de topo (un site, un secteur) ; alias : topo new
  topo new-sector <dir> [--site s] <nom>
                                  nouveau fichier secteur (dans le site s s'il y en a plusieurs)
  topo migrate [--dry-run] <dir>  convertit un topo hérité (sectors/ à la racine) au format à sites
  topo check [dir]                validation du topo
  topo build [dir] [--pdf] [--site] [-o dossier] [--allow-external-theme] [--typst-timeout d]
                                  génère <dossier>/pdf/<slug>.pdf et <dossier>/site/
                                  (par défaut les deux ; dossier = <dir>/build)
  topo serve [dir] [--addr a] [--pdf] [--allow-external-theme] [--allow-host h,…] [--typst-timeout d]
                                  aperçu du site (rechargement auto) + éditeur de tracés sur /edit
                                  (écoute réseau : un jeton d'accès est exigé, affiché au démarrage)
  topo version                    affiche la version

Un thème est du code (gabarits HTML, JS, Typst) : n'utilisez que des thèmes de confiance.
Un thème situé hors du dossier du topo est refusé sauf avec --allow-external-theme.
`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprint(os.Stderr, usage)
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
	case "check":
		err = cmdCheck(args)
	case "build":
		err = cmdBuild(args)
	case "serve":
		err = cmdServe(args)
	case "version", "--version":
		fmt.Println("topo", version)
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		fmt.Fprintf(os.Stderr, "commande inconnue %q\n\n%s", cmd, usage)
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "topo:", err)
		os.Exit(1)
	}
}

// parseArgs accepte options et arguments positionnels mélangés.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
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

func cmdCheck(args []string) error {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	t, err := model.Load(dirArg(pos))
	if err != nil {
		return err
	}
	nerr := 0
	for _, is := range t.Check() {
		fmt.Println(is)
		if !is.Warning {
			nerr++
		}
	}
	routes := 0
	for _, s := range t.AllSectors() {
		routes += len(s.Routes)
	}
	if nerr > 0 {
		return fmt.Errorf("%d erreur(s)", nerr)
	}
	fmt.Printf("ok : %q, %d site(s), %d secteur(s), %d voie(s)\n", t.Title, len(t.Sites), t.NumSectors(), routes)
	return nil
}

func cmdBuild(args []string) error {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	doPDF := fs.Bool("pdf", false, "générer le PDF")
	doSite := fs.Bool("site", false, "générer le site")
	out := fs.String("o", "", "dossier de sortie (défaut : <topo>/build) ; <dossier>/site et <dossier>/pdf sont recréés à chaque génération (refusé s'ils existent, non vides, sans avoir été créés par topo)")
	allowExt := fs.Bool("allow-external-theme", false, "autorise un thème situé hors du dossier du topo (thème de confiance seulement)")
	typstTimeout := fs.Duration("typst-timeout", 0, "durée maximale de typst (défaut : TOPO_TYPST_TIMEOUT ou 5m)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if !*doPDF && !*doSite {
		*doPDF, *doSite = true, true
	}
	dir := dirArg(pos)
	t, err := model.Load(dir)
	if err != nil {
		return err
	}
	for _, is := range t.Check() {
		if !is.Warning {
			return fmt.Errorf("le topo est invalide (lancez `topo check`) : %s", is)
		}
	}
	th, err := theme.Load(t.Dir, t.Theme, *allowExt)
	if err != nil {
		return err
	}
	defer func() { _ = th.Close() }()
	outDir := *out
	if outDir == "" {
		outDir = filepath.Join(t.Dir, "build")
	}
	if outDir, err = filepath.Abs(outDir); err != nil {
		return err
	}
	// <topo>/build (défaut, ou donné explicitement comme par le Taskfile) est le
	// dossier de sortie de topo ; tout autre -o peut contenir des fichiers de l'utilisateur.
	defaultOut := outDir == filepath.Join(t.Dir, "build")
	// Un topo partagé peut contenir build/ (ou un sous-dossier) en lien symbolique :
	// on refuse avant de supprimer ou d'écrire quoi que ce soit.
	cacheDir := filepath.Join(outDir, ".cache", "img")
	if err := safefs.CheckOutputDir(t.Dir, outDir); err != nil {
		return err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	if err := safefs.CheckOutputDir(outDir, cacheDir); err != nil {
		return err
	}
	for _, r := range []string{"site", "pdf"} {
		if err := safefs.CheckOutputDir(outDir, filepath.Join(outDir, r)); err != nil {
			return err
		}
	}
	if defaultOut {
		// <topo>/build est le dossier de sortie de topo : on adopte celui d'une
		// version antérieure (sans marqueur). Un dossier -o n'est jamais adopté.
		for _, r := range []string{"site", "pdf"} {
			if err := safefs.Adopt(filepath.Join(outDir, r)); err != nil {
				return err
			}
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	cache := &imgproc.Cache{Dir: cacheDir}
	defer func() { _ = cache.Close() }() // lecture seule côté cache à ce stade
	logf := func(f string, a ...any) { fmt.Println(strings.TrimRight(fmt.Sprintf(f, a...), "\n")) }

	var rs []render.Renderer
	if *doPDF {
		rs = append(rs, pdf.Renderer{})
	}
	if *doSite {
		rs = append(rs, site.Renderer{})
	}
	for _, r := range rs {
		rc := &render.Context{Topo: t, Theme: th, OutDir: filepath.Join(outDir, r.Name()), Cache: cache, Logf: logf, TypstTimeout: *typstTimeout}
		if err := r.Render(ctx, rc); err != nil {
			return fmt.Errorf("%s : %w", r.Name(), err)
		}
	}
	return nil
}

func cmdServe(args []string) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fs.String("addr", "127.0.0.1:8080", "adresse d'écoute")
	doPDF := fs.Bool("pdf", false, "reconstruire aussi le PDF (servi sur /topo.pdf)")
	allowExt := fs.Bool("allow-external-theme", false, "autorise un thème situé hors du dossier du topo (thème de confiance seulement)")
	allowHost := fs.String("allow-host", "", "noms d'hôte supplémentaires acceptés dans l'en-tête Host (séparés par des virgules)")
	typstTimeout := fs.Duration("typst-timeout", 0, "durée maximale de typst (défaut : TOPO_TYPST_TIMEOUT ou 5m)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	var hosts []string
	for _, h := range strings.Split(*allowHost, ",") {
		if h = strings.TrimSpace(h); h != "" {
			hosts = append(hosts, h)
		}
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return editor.Serve(ctx, editor.Options{
		Dir: dirArg(pos), Addr: *addr, PDF: *doPDF,
		AllowExternalTheme: *allowExt, AllowedHosts: hosts, TypstTimeout: *typstTimeout,
		Logf: func(f string, a ...any) { fmt.Println(strings.TrimRight(fmt.Sprintf(f, a...), "\n")) },
		Ready: func(editorAddr, previewAddr, token string) {
			// 0.0.0.0 / [::] : adresse d'écoute, pas une adresse à ouvrir (et refusée par le contrôle de Host)
			fix := strings.NewReplacer("0.0.0.0:", "localhost:", "[::]:", "localhost:").Replace
			q := ""
			if token != "" {
				q = "?token=" + token // écoute réseau : le jeton est exigé, il est mis en cookie à la première visite
			}
			// aperçu (site) et éditeur (API d'écriture) : deux ports, donc deux origines
			fmt.Printf("topo serve : aperçu http://%s/%s  ·  éditeur http://%s/edit%s  (Ctrl+C pour arrêter)\n", fix(previewAddr), q, fix(editorAddr), q)
		},
	})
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

func cmdInit(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage : topo init <dir>")
	}
	dir := args[0]
	if _, err := os.Stat(filepath.Join(dir, "topo.yaml")); err == nil {
		return fmt.Errorf("%s/topo.yaml existe déjà", dir)
	}
	title := titleWords(strings.ReplaceAll(filepath.Base(dir), "-", " "))
	slug := model.Slugify(title)
	if !model.ValidSlug(slug) || model.ReservedSiteSlug(slug) {
		slug = "site"
	}
	site := path.Join(model.SitesDir, slug)
	files := map[string]string{
		"topo.yaml": fmt.Sprintf(`title: %s
subtitle: Falaise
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
# sites: [%s]          # ordre des sites (sinon : ordre alphabétique des dossiers de sites/)
`, title, "2025-01", slug),
		"intro.md": "Présentation du topo : accès, conseils.\n",
		path.Join(site, model.SiteFile): fmt.Sprintf(`name: %s
description: |
  Présentation du site (Markdown).
approach: Accès depuis le parking
# location: { lat: 45.0, lon: 5.0 }
# panorama: { image: images/panorama.jpg, caption: Vue d'ensemble }
`, title),
		path.Join(site, "sectors/01-premier-secteur.yaml"): model.SectorTemplate("Premier secteur", true),
		path.Join(site, "images/.gitkeep"):                 "",
	}
	root, err := safefs.OpenDir(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }() // rien en attente d'écriture
	for name, content := range files {
		// écriture atomique qui ne suit aucun lien symbolique du dossier
		if err := safefs.WriteFile(root, name, []byte(content), 0o644); err != nil {
			return err
		}
	}
	fmt.Printf("topo créé dans %s (site %s) : ajoutez des photos dans %s/images/ puis `topo check %s`\n", dir, slug, site, dir)
	return nil
}

func cmdMigrate(args []string) error {
	fs := flag.NewFlagSet("migrate", flag.ContinueOnError)
	dry := fs.Bool("dry-run", false, "affiche le plan sans rien modifier")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return fmt.Errorf("usage : topo migrate [--dry-run] <dir>")
	}
	p, err := model.Migrate(pos[0], *dry)
	if err != nil {
		return err
	}
	fmt.Print(p.Describe())
	if *dry {
		fmt.Println("--dry-run : rien n'a été modifié")
	} else {
		fmt.Printf("topo converti : site %q dans %s ; lancez `topo check %s`\n", p.Slug, filepath.Join(p.Dir, model.SitesDir, p.Slug), pos[0])
	}
	return nil
}

func cmdNewSector(args []string) error {
	fs := flag.NewFlagSet("new-sector", flag.ContinueOnError)
	siteSlug := fs.String("site", "", "site du nouveau secteur (obligatoire s'il y en a plusieurs)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) < 2 {
		return fmt.Errorf("usage : topo new-sector <dir> [--site s] <nom>")
	}
	dir, name := pos[0], strings.Join(pos[1:], " ")
	t, err := model.Load(dir)
	if err != nil {
		return err
	}
	var st *model.Site
	switch {
	case *siteSlug != "":
		if st = t.Site(*siteSlug); st == nil {
			return fmt.Errorf("site %q inconnu", *siteSlug)
		}
	case len(t.Sites) == 1:
		st = t.Sites[0]
	default:
		return fmt.Errorf("ce topo a %d sites : précisez --site", len(t.Sites))
	}
	rel, err := model.CreateSectorIn(st.Dir, name, true)
	if err != nil {
		return err
	}
	fmt.Println("créé", filepath.Join(st.Dir, filepath.FromSlash(rel)))
	if len(st.Order) > 0 {
		fmt.Printf("attention : %s liste les secteurs (`sectors:`) : ajoutez-y %s\n", filepath.Base(st.Path), filepath.Base(rel))
	}
	return nil
}
