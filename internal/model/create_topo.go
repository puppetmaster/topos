package model

import (
	"github.com/puppetmaster/topos/internal/i18n"

	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/puppetmaster/topos/internal/safefs"
)

// CreateTopo crée un topo autonome dans dir (dossier vide ou absent) : topo.yaml,
// introduction, un site et son premier secteur (squelette de `croquis init`). title vide : le
// nom du dossier. example : secteur avec une photo et une voie d'exemple à remplacer (`topo
// init`) ; sinon un secteur vide, valide tel quel (éditeur). Renvoie l'identifiant du site.
func CreateTopo(dir, title string, example bool) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for _, n := range []string{"topo.yaml", LibraryFile, SitesDir, SectorsDir} {
		if _, err := os.Lstat(filepath.Join(dir, n)); err == nil {
			if n == LibraryFile {
				return "", i18n.Errorf("%s est une bibliothèque : créez-y le topo depuis l'onglet Topos (ou `croquis new-topo`)", dir)
			}
			return "", i18n.Errorf("%s contient déjà %s : topo non créé", dir, n)
		}
	}
	title = strings.TrimSpace(title)
	if title == "" {
		title = titleCase(strings.ReplaceAll(filepath.Base(dir), "-", " "))
	}
	if strings.ContainsAny(title, "\n\r") || len([]rune(title)) > MaxTitle {
		return "", i18n.Errorf("titre invalide (une ligne, %d caractères au plus)", MaxTitle)
	}
	slug := Slugify(title)
	if !ValidSlug(slug) || ReservedSiteSlug(slug) {
		slug = "site"
	}
	q, err := yaml.Marshal(title)
	if err != nil {
		return "", err
	}
	t := strings.TrimSpace(string(q))
	site := path.Join(SitesDir, slug)
	first := i18n.S("Premier secteur")
	files := map[string]string{
		"topo.yaml": FormatLine() + i18n.S(`title: %s
subtitle: Falaise
date: %s
lang: %s
grading: french        # french | uiaa | yds | font
theme: default
# cover: images/cover.jpg
authors:
  - { role: Auteur, names: [Votre nom] }
license: CC BY-NC-SA 4.0
intro: intro.md
pdf: { paper: a4, orientation: landscape }
# sites: [%s]          # ordre des sites (sinon : ordre alphabétique des dossiers de sites/)
`, t, time.Now().Format("2006-01"), i18n.Lang(), slug),
		"intro.md": "", // vide : un texte factice serait publié tel quel
		path.Join(site, SiteFile): i18n.S(`name: %s
# description: l'ambiance, le rocher, la saison (Markdown)
# approach: accès depuis le parking
# location: { lat: 45.0, lon: 5.0 }
# panorama: { image: images/panorama.jpg, caption: Vue d'ensemble }
`, t),
		path.Join(site, "sectors/01-"+Slugify(first)+".yaml"): SectorTemplate(first, example),
		path.Join(site, "images/.gitkeep"):                    "",
	}
	if example { // la photo citée par le secteur d'exemple : check passe tel quel
		files[path.Join(site, PlaceholderPhotoFile)] = string(PlaceholderPhoto())
	}
	root, err := safefs.OpenDir(dir)
	if err != nil {
		return "", err
	}
	defer func() { _ = root.Close() }() // rien en attente d'écriture
	for name, content := range files {
		// écriture atomique qui ne suit aucun lien symbolique du dossier
		if err := safefs.WriteFile(root, name, []byte(content), 0o644); err != nil {
			return "", err
		}
	}
	return slug, nil
}

// titleCase met une majuscule à chaque mot.
func titleCase(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		r := []rune(w)
		r[0] = []rune(strings.ToUpper(string(r[0])))[0]
		words[i] = string(r)
	}
	return strings.Join(words, " ")
}
