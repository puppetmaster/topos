// Commande topo : écrit des topos d'escalade (YAML + Markdown + photos) et
// produit un PDF (Typst) et un site web statique.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"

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
  topo init <dir>                 squelette de topo
  topo new-sector <dir> <nom>     nouveau fichier secteur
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
	case "init":
		err = cmdInit(args)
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
	for _, s := range t.Sectors {
		routes += len(s.Routes)
	}
	if nerr > 0 {
		return fmt.Errorf("%d erreur(s)", nerr)
	}
	fmt.Printf("ok : %q, %d secteur(s), %d voie(s)\n", t.Title, len(t.Sectors), routes)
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

func cmdInit(args []string) error {
	if len(args) != 1 {
		return fmt.Errorf("usage : topo init <dir>")
	}
	dir := args[0]
	if _, err := os.Stat(filepath.Join(dir, "topo.yaml")); err == nil {
		return fmt.Errorf("%s/topo.yaml existe déjà", dir)
	}
	title := strings.Title(strings.ReplaceAll(filepath.Base(dir), "-", " ")) //nolint:staticcheck
	files := map[string]string{
		"topo.yaml": fmt.Sprintf(`title: %s
subtitle: Falaise
date: %s
lang: fr
grading: french        # french | uiaa | yds | font
theme: default
# cover: images/cover.jpg
# panorama: { image: images/panorama.jpg, caption: Vue d'ensemble }
authors:
  - { role: Auteur, names: [Votre nom] }
license: CC BY-NC-SA 4.0
intro: intro.md
pdf: { paper: a4, orientation: landscape }
`, title, "2025-01"),
		"intro.md":                        "Présentation de la falaise, accès, conseils.\n",
		"sectors/01-premier-secteur.yaml": sectorTemplate("Premier secteur"),
		"images/.gitkeep":                 "",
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
	fmt.Printf("topo créé dans %s : ajoutez des photos dans images/ puis `topo check %s`\n", dir, dir)
	return nil
}

func sectorTemplate(name string) string {
	return fmt.Sprintf(`name: %s
description: |
  Description du secteur (Markdown).
photos:
  - id: main
    file: ../images/photo.jpg
routes:
  - num: "1"
    name: Première voie
    grade: 5a
    description: Description courte.
    openers: [Nom Prénom]
    line:
      photo: main
      points: [[0.30, 0.95], [0.32, 0.60], [0.33, 0.20]]
`, name)
}

func cmdNewSector(args []string) error {
	if len(args) < 2 {
		return fmt.Errorf("usage : topo new-sector <dir> <nom>")
	}
	dir, name := args[0], strings.Join(args[1:], " ")
	slug := model.Slugify(name)
	if slug == "" {
		return fmt.Errorf("nom de secteur invalide")
	}
	existing, _ := filepath.Glob(filepath.Join(dir, "sectors", "*.y*ml"))
	rel := filepath.ToSlash(filepath.Join("sectors", fmt.Sprintf("%02d-%s.yaml", len(existing)+1, slug)))
	path := filepath.Join(dir, filepath.FromSlash(rel))
	root, err := safefs.OpenDir(dir)
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }() // rien en attente d'écriture
	if _, err := root.Lstat(rel); err == nil {
		return fmt.Errorf("%s existe déjà", path)
	}
	if err := safefs.WriteFile(root, rel, []byte(sectorTemplate(name)), 0o644); err != nil {
		return err
	}
	fmt.Println("créé", path)
	return nil
}
