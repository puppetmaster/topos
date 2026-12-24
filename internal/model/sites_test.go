package model

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// jpegFile écrit un petit JPEG valide.
func jpegFile(t *testing.T, p string) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 40, 30))
	for x := range 40 {
		for y := range 30 {
			img.Set(x, y, color.RGBA{uint8(x * 5), uint8(y * 5), 90, 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// tree crée un dossier de topo : un nom finissant par .jpg est une image valide,
// les autres reçoivent leur contenu.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for n, c := range files {
		p := filepath.Join(dir, filepath.FromSlash(n))
		if strings.HasSuffix(n, ".jpg") {
			jpegFile(t, p)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

const secYAML = "name: %s\nroutes:\n  - { num: \"1\", name: V, grade: 6a }\n"

func sec(name string) string { return strings.Replace(secYAML, "%s", name, 1) }

func issues(t *Topo) string {
	var s []string
	for _, is := range t.Check() {
		s = append(s, is.String())
	}
	return strings.Join(s, "\n")
}

func TestLoadSiteFormats(t *testing.T) {
	cases := []struct {
		name      string
		files     map[string]string
		loadErr   string   // sous-chaîne attendue de l'erreur de chargement
		checkErr  string   // sous-chaîne attendue des erreurs de Check
		sites     []string // slugs attendus, dans l'ordre
		implicit  bool
		nsectors  int
		multi     bool
		sectorsOf map[string]string // site -> slugs de secteurs séparés par des virgules
	}{
		{name: "hérité : un site implicite", files: map[string]string{
			"topo.yaml": "title: Mon Topo\nlocation: { lat: 1, lon: 2 }\n", "sectors/01-a.yaml": sec("A"), "sectors/02-b.yaml": sec("B")},
			sites: []string{"mon-topo"}, implicit: true, nsectors: 2, sectorsOf: map[string]string{"mon-topo": "a,b"}},
		{name: "hérité : sectors: dans topo.yaml fixe l'ordre", files: map[string]string{
			"topo.yaml": "title: T\nsectors: [b.yaml, a.yaml]\n", "sectors/a.yaml": sec("A"), "sectors/b.yaml": sec("B")},
			sites: []string{"t"}, implicit: true, nsectors: 2, sectorsOf: map[string]string{"t": "b,a"}},
		{name: "à sites : ordre alphabétique des dossiers", files: map[string]string{
			"topo.yaml": "title: T\n", "sites/zeta/site.yaml": "name: Zeta\n", "sites/zeta/sectors/01-a.yaml": sec("A"),
			"sites/alpha/site.yaml":         "name: Alpha\nsectors: [02-d.yaml, 01-c.yaml]\n",
			"sites/alpha/sectors/01-c.yaml": sec("C"), "sites/alpha/sectors/02-d.yaml": sec("D")},
			sites: []string{"alpha", "zeta"}, nsectors: 3, multi: true, sectorsOf: map[string]string{"alpha": "d,c", "zeta": "a"}},
		{name: "à sites : sites: impose l'ordre", files: map[string]string{
			"topo.yaml": "title: T\nsites: [zeta, alpha]\n", "sites/zeta/site.yaml": "name: Zeta\n", "sites/zeta/sectors/01-a.yaml": sec("A"),
			"sites/alpha/site.yaml": "name: Alpha\n", "sites/alpha/sectors/01-a.yaml": sec("A")},
			sites: []string{"zeta", "alpha"}, nsectors: 2, multi: true},
		{name: "un seul site à sites", files: map[string]string{
			"topo.yaml": "title: T\n", "sites/s/site.yaml": "name: S\n", "sites/s/sectors/01-a.yaml": sec("A")},
			sites: []string{"s"}, nsectors: 1},
		{name: "même slug de secteur dans deux sites : permis", files: map[string]string{
			"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: A\n", "sites/a/sectors/01-x.yaml": sec("X"),
			"sites/b/site.yaml": "name: B\n", "sites/b/sectors/05-x.yaml": sec("X")},
			sites: []string{"a", "b"}, nsectors: 2, multi: true},
		{name: "mixte : sites/ et sectors/", files: map[string]string{
			"topo.yaml": "title: T\n", "sectors/01-a.yaml": sec("A"), "sites/s/site.yaml": "name: S\n", "sites/s/sectors/01-a.yaml": sec("A")},
			loadErr: "format mixte"},
		{name: "mixte : sectors: de topo.yaml avec sites/", files: map[string]string{
			"topo.yaml": "title: T\nsectors: [a.yaml]\n", "sites/s/site.yaml": "name: S\n", "sites/s/sectors/01-a.yaml": sec("A")},
			loadErr: "format mixte"},
		{name: "à sites : location dans topo.yaml refusée", files: map[string]string{
			"topo.yaml": "title: T\nlocation: { lat: 1, lon: 2 }\n", "sites/s/site.yaml": "name: S\n", "sites/s/sectors/01-a.yaml": sec("A")},
			loadErr: "site.yaml"},
		{name: "sites: avec un doublon", files: map[string]string{
			"topo.yaml": "title: T\nsites: [s, s]\n", "sites/s/site.yaml": "name: S\n", "sites/s/sectors/01-a.yaml": sec("A")},
			loadErr: "en double"},
		{name: "sites: avec un chemin", files: map[string]string{
			"topo.yaml": "title: T\nsites: [../x]\n"}, loadErr: "nom de dossier de site"},
		{name: "sites: désigne un site absent", files: map[string]string{
			"topo.yaml": "title: T\nsites: [ghost]\n", "sites/s/site.yaml": "name: S\n"}, loadErr: "ghost"},
		{name: "zéro site : sites/ vide", files: map[string]string{
			"topo.yaml": "title: T\n", "sites/.gitkeep": ""}, checkErr: "aucun site", multi: false},
		{name: "site sans secteur", files: map[string]string{
			"topo.yaml": "title: T\n", "sites/s/site.yaml": "name: S\n"}, sites: []string{"s"}, checkErr: "aucun secteur"},
		{name: "site sans nom", files: map[string]string{
			"topo.yaml": "title: T\n", "sites/s/site.yaml": "description: x\n", "sites/s/sectors/01-a.yaml": sec("A")},
			sites: []string{"s"}, nsectors: 1, checkErr: "name est obligatoire"},
		{name: "slug de site réservé", files: map[string]string{
			"topo.yaml": "title: T\n", "sites/assets/site.yaml": "name: S\n", "sites/assets/sectors/01-a.yaml": sec("A")},
			sites: []string{"assets"}, nsectors: 1, checkErr: "réservé"},
		{name: "slug de site invalide", files: map[string]string{
			"topo.yaml": "title: T\n", "sites/Mon Site/site.yaml": "name: S\n", "sites/Mon Site/sectors/01-a.yaml": sec("A")},
			sites: []string{"Mon Site"}, nsectors: 1, checkErr: "identifiant de site"},
		{name: "secteur en double dans un site", files: map[string]string{
			"topo.yaml": "title: T\n", "sites/s/site.yaml": "name: S\n", "sites/s/sectors/01-x.yaml": sec("X"), "sites/s/sectors/02-x.yaml": sec("X2")},
			sites: []string{"s"}, nsectors: 2, checkErr: "déjà utilisé"},
		{name: "location de site invalide", files: map[string]string{
			"topo.yaml": "title: T\n", "sites/s/site.yaml": "name: S\nlocation: { lat: 99, lon: 0 }\n", "sites/s/sectors/01-a.yaml": sec("A")},
			sites: []string{"s"}, nsectors: 1, checkErr: "latitude"},
		{name: "panorama de site introuvable", files: map[string]string{
			"topo.yaml": "title: T\n", "sites/s/site.yaml": "name: S\npanorama: { image: images/nope.jpg }\n", "sites/s/sectors/01-a.yaml": sec("A")},
			sites: []string{"s"}, nsectors: 1, checkErr: "image introuvable"},
		{name: "champ inconnu dans site.yaml", files: map[string]string{
			"topo.yaml": "title: T\n", "sites/s/site.yaml": "name: S\nbidule: 1\n", "sites/s/sectors/01-a.yaml": sec("A")},
			loadErr: "bidule"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := tree(t, c.files)
			topo, err := Load(dir)
			if c.loadErr != "" {
				if err == nil || !strings.Contains(err.Error(), c.loadErr) {
					t.Fatalf("erreur de chargement attendue (%q), obtenu : %v", c.loadErr, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if c.checkErr != "" {
				if got := issues(topo); !strings.Contains(got, c.checkErr) {
					t.Fatalf("Check devrait contenir %q :\n%s", c.checkErr, got)
				}
			} else if got := issues(topo); strings.Contains(got, "erreur") {
				t.Fatalf("Check : %s", got)
			}
			var slugs []string
			for _, st := range topo.Sites {
				slugs = append(slugs, st.Slug)
			}
			if c.sites != nil && strings.Join(slugs, ",") != strings.Join(c.sites, ",") {
				t.Errorf("sites = %v, attendu %v", slugs, c.sites)
			}
			if c.sites != nil && topo.Sites[0].Implicit != c.implicit {
				t.Errorf("Implicit = %v", topo.Sites[0].Implicit)
			}
			if c.sites != nil && topo.NumSectors() != c.nsectors {
				t.Errorf("%d secteurs, attendu %d", topo.NumSectors(), c.nsectors)
			}
			if topo.MultiSite() != c.multi {
				t.Errorf("MultiSite = %v", topo.MultiSite())
			}
			for site, want := range c.sectorsOf {
				var got []string
				for _, s := range topo.Site(site).Sectors {
					got = append(got, s.Slug)
				}
				if strings.Join(got, ",") != want {
					t.Errorf("secteurs de %s = %v, attendu %s", site, got, want)
				}
			}
		})
	}
}

func TestLegacyImplicitSiteFields(t *testing.T) {
	dir := tree(t, map[string]string{
		"topo.yaml":    "title: Mon Topo\nlocation: { lat: 1, lon: 2 }\npanorama: { image: images/p.jpg, caption: C }\n",
		"images/p.jpg": "", "sectors/01-a.yaml": sec("A")})
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	st := topo.Sites[0]
	if !st.Implicit || st.Name != "Mon Topo" || st.Dir != topo.Dir || st.Path != filepath.Join(topo.Dir, "topo.yaml") ||
		st.Location == nil || st.Location.Lat != 1 || st.Panorama == nil || st.Panorama.Abs == "" || len(st.Sectors) != 1 {
		t.Fatalf("site implicite : %+v", st)
	}
	if topo.Site("mon-topo") != st || topo.SiteOf(st.Sectors[0]) != st {
		t.Error("recherche de site")
	}
}

func TestMultiSiteCheckPrefixesMessages(t *testing.T) {
	dir := tree(t, map[string]string{
		"topo.yaml":         "title: T\n",
		"sites/a/site.yaml": "name: A\n", "sites/a/sectors/01-x.yaml": "name: X\nroutes:\n  - { num: \"1\", name: V, grade: zz }\n",
		"sites/b/site.yaml": "name: B\n", "sites/b/sectors/01-y.yaml": sec("Y")})
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	got := issues(topo)
	if !strings.Contains(got, "a/01-x.yaml voie") {
		t.Errorf("message non préfixé du site :\n%s", got)
	}
	// un seul site : pas de préfixe
	dir = tree(t, map[string]string{
		"topo.yaml": "title: T\n", "sites/a/site.yaml": "name: A\n", "sites/a/sectors/01-x.yaml": "name: X\nroutes:\n  - { num: \"1\", name: V, grade: zz }\n"})
	topo, _ = Load(dir)
	if got := issues(topo); strings.Contains(got, "a/01-x.yaml") || !strings.Contains(got, "01-x.yaml voie") {
		t.Errorf("un seul site : pas de préfixe attendu :\n%s", got)
	}
}

func TestSiteSymlinksRefused(t *testing.T) {
	outside := tree(t, map[string]string{"site.yaml": "name: Dehors\n", "sectors/01-a.yaml": sec("A"), "secret.jpg": ""})
	cases := map[string]func(dir string) error{
		"dossier de site vers l'extérieur": func(dir string) error {
			return os.Symlink(outside, filepath.Join(dir, "sites", "s"))
		},
		"site.yaml vers l'extérieur": func(dir string) error {
			return os.Symlink(filepath.Join(outside, "site.yaml"), filepath.Join(dir, "sites", "s", "site.yaml"))
		},
		"panorama vers l'extérieur": func(dir string) error {
			if err := os.WriteFile(filepath.Join(dir, "sites", "s", "site.yaml"), []byte("name: S\npanorama: { image: images/p.jpg }\n"), 0o644); err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Join(dir, "sites", "s", "images"), 0o755); err != nil {
				return err
			}
			return os.Symlink(filepath.Join(outside, "secret.jpg"), filepath.Join(dir, "sites", "s", "images", "p.jpg"))
		},
		"photo de secteur vers l'extérieur": func(dir string) error {
			if err := os.WriteFile(filepath.Join(dir, "sites", "s", "sectors", "01-a.yaml"),
				[]byte("name: A\nphotos:\n  - { id: p, file: ../../../../../../etc/passwd }\nroutes: []\n"), 0o644); err != nil {
				return err
			}
			return nil
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			dir := tree(t, map[string]string{"topo.yaml": "title: T\n"})
			if name != "dossier de site vers l'extérieur" {
				for n, c := range map[string]string{"sites/s/site.yaml": "name: S\n", "sites/s/sectors/01-a.yaml": sec("A")} {
					p := filepath.Join(dir, n)
					_ = os.MkdirAll(filepath.Dir(p), 0o755)
					_ = os.WriteFile(p, []byte(c), 0o644)
				}
			} else if err := os.MkdirAll(filepath.Join(dir, "sites"), 0o755); err != nil {
				t.Fatal(err)
			}
			if name == "site.yaml vers l'extérieur" {
				_ = os.Remove(filepath.Join(dir, "sites", "s", "site.yaml"))
			}
			if err := setup(dir); err != nil {
				t.Fatal(err)
			}
			if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "sort du dossier du topo") {
				t.Fatalf("lien sortant : erreur attendue, obtenu %v", err)
			}
		})
	}
}

func TestLoadDraftReplacesSiteYAML(t *testing.T) {
	dir := tree(t, map[string]string{"topo.yaml": "title: T\n", "sites/s/site.yaml": "name: S\n", "sites/s/sectors/01-a.yaml": sec("A")})
	topo, err := LoadDraft(dir, &Draft{Sites: map[string][]byte{filepath.Join(dir, "sites", "s", "site.yaml"): []byte("name: Brouillon\ndescription: d\n")}})
	if err != nil {
		t.Fatal(err)
	}
	if topo.Sites[0].Name != "Brouillon" || topo.Sites[0].Description != "d\n" && topo.Sites[0].Description != "d" {
		t.Errorf("brouillon de site : %+v", topo.Sites[0])
	}
	b, _ := os.ReadFile(filepath.Join(dir, "sites", "s", "site.yaml"))
	if string(b) != "name: S\n" {
		t.Error("le disque ne doit pas changer")
	}
}

func readTree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			r, _ := filepath.Rel(dir, p)
			out[filepath.ToSlash(r)] = string(b)
		}
		return nil
	})
	return out
}

func TestSaveSitePreservesCommentsAndSectors(t *testing.T) {
	dir := tree(t, map[string]string{
		"topo.yaml":                 "title: T\n",
		"sites/s/site.yaml":         "# en-tête\nname: S # nom\nsectors:\n  - 01-a.yaml # premier\nextra_inconnu_ok: 1\n",
		"sites/s/sectors/01-a.yaml": sec("A"), "sites/s/images/p.jpg": ""})
	// le champ inconnu est refusé par le chargement strict : on teste donc sans lui
	if err := os.WriteFile(filepath.Join(dir, "sites/s/site.yaml"), []byte("# en-tête\nname: S # nom\nsectors:\n  - 01-a.yaml # premier\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	st := topo.Sites[0]
	fi, _ := os.Stat(st.Path)
	_, err = SaveSite(dir, st, SiteEdit{Name: "Site Neuf", Description: "Ligne 1\n\nLigne 2", Approach: "10 min",
		Location: &Location{Lat: 45.5, Lon: 6.25}, Panorama: &Panorama{Image: "images/p.jpg", Caption: "Vue"}}, fi.ModTime().UnixNano())
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(st.Path)
	for _, want := range []string{"# en-tête", "# nom", "# premier", "name: Site Neuf", "approach: 10 min", "lat: 45.5", "image: images/p.jpg", "- 01-a.yaml"} {
		if !strings.Contains(string(b), want) {
			t.Errorf("manque %q dans :\n%s", want, b)
		}
	}
	if _, err := os.Stat(st.Path + ".bak"); err != nil {
		t.Error("pas de .bak")
	}
	topo, err = Load(dir)
	if err != nil || topo.Sites[0].Name != "Site Neuf" || topo.Sites[0].Panorama.Abs == "" {
		t.Fatalf("rechargement : %v", err)
	}
	// conflit de date, nom vide, image absente, lien implicite
	if _, err := SaveSite(dir, topo.Sites[0], SiteEdit{Name: "X"}, 1); !errors.Is(err, ErrConflict) {
		t.Errorf("conflit attendu : %v", err)
	}
	var inv *InvalidError
	fi, _ = os.Stat(st.Path)
	for name, e := range map[string]SiteEdit{
		"nom vide":         {Name: " "},
		"image absente":    {Name: "X", Panorama: &Panorama{Image: "images/absente.jpg"}},
		"légende seule":    {Name: "X", Panorama: &Panorama{Caption: "c"}},
		"latitude":         {Name: "X", Location: &Location{Lat: 100}},
		"accès multiligne": {Name: "X", Approach: "a\nb"},
		"image hors topo":  {Name: "X", Panorama: &Panorama{Image: "../../../x.jpg"}},
	} {
		if _, err := SaveSite(dir, topo.Sites[0], e, fi.ModTime().UnixNano()); !errors.As(err, &inv) {
			t.Errorf("%s : refus attendu, obtenu %v", name, err)
		}
	}
	// valeur inchangée : fichier non réécrit
	before, _ := os.ReadFile(st.Path)
	if _, err := SaveSite(dir, topo.Sites[0], SiteEdit{Name: "Site Neuf", Description: "Ligne 1\n\nLigne 2", Approach: "10 min",
		Location: &Location{Lat: 45.5, Lon: 6.25}, Panorama: &Panorama{Image: "images/p.jpg", Caption: "Vue"}}, fi.ModTime().UnixNano()); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(st.Path)
	if !bytes.Equal(before, after) {
		t.Error("une sauvegarde sans changement doit laisser le fichier intact")
	}
	// site implicite refusé
	legacy := tree(t, map[string]string{"topo.yaml": "title: T\n", "sectors/01-a.yaml": sec("A")})
	lt, _ := Load(legacy)
	if _, err := SaveSite(legacy, lt.Sites[0], SiteEdit{Name: "X"}, 0); err == nil {
		t.Error("le site implicite n'a pas de site.yaml")
	}
}

func TestSaveSiteOrderImplicitAndExplicit(t *testing.T) {
	// site implicite : écrit sectors: dans topo.yaml, commentaires conservés
	legacy := tree(t, map[string]string{"topo.yaml": "# topo\ntitle: T\n", "sectors/01-a.yaml": sec("A"), "sectors/02-b.yaml": sec("B")})
	lt, _ := Load(legacy)
	if _, err := SaveSiteOrder(lt.Sites[0], []string{"sectors/02-b.yaml", "sectors/01-a.yaml"}, 0); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(legacy, "topo.yaml"))
	if !strings.Contains(string(b), "# topo") || !strings.Contains(string(b), "sectors:") {
		t.Errorf("topo.yaml :\n%s", b)
	}
	lt, _ = Load(legacy)
	if lt.Sites[0].Sectors[0].Slug != "b" {
		t.Error("ordre non pris en compte")
	}
	// site explicite : dans site.yaml, pas dans topo.yaml
	dir := tree(t, map[string]string{"topo.yaml": "title: T\n", "sites/s/site.yaml": "name: S # n\n",
		"sites/s/sectors/01-a.yaml": sec("A"), "sites/s/sectors/02-b.yaml": sec("B")})
	topo, _ := Load(dir)
	if _, err := SaveSiteOrder(topo.Sites[0], []string{"sectors/02-b.yaml", "sectors/01-a.yaml"}, 0); err != nil {
		t.Fatal(err)
	}
	if tb, _ := os.ReadFile(filepath.Join(dir, "topo.yaml")); string(tb) != "title: T\n" {
		t.Error("topo.yaml ne doit pas changer")
	}
	topo, _ = Load(dir)
	if topo.Sites[0].Sectors[0].Slug != "b" || !strings.Contains(readTree(t, dir)["sites/s/site.yaml"], "# n") {
		t.Error("ordre ou commentaire du site")
	}
	if _, err := SaveSiteOrder(topo.Sites[0], []string{"sectors/01-a.yaml", "sectors/01-a.yaml"}, 0); err == nil {
		t.Error("doublon refusé")
	}
	if _, err := SaveSiteOrder(topo.Sites[0], []string{"../../x.yaml"}, 0); err == nil {
		t.Error("chemin sortant refusé")
	}
}

func TestCreateAndDeleteSite(t *testing.T) {
	dir := tree(t, map[string]string{"topo.yaml": "title: T\nsites: [a]\n", "sites/a/site.yaml": "name: A\n", "sites/a/sectors/01-x.yaml": sec("X")})
	slug, rel, err := CreateSite(dir, "Ma Falaise", "Bas", false)
	if err != nil || slug != "ma-falaise" || rel != "sites/ma-falaise/sectors/01-bas.yaml" {
		t.Fatalf("CreateSite : %q %q %v", slug, rel, err)
	}
	if _, _, err := CreateSite(dir, "Ma  falaise", "", false); err == nil {
		t.Error("un site existant ne doit pas être écrasé")
	}
	for _, bad := range []string{"", "  ", "!!!", "Assets", "a\x01b"} {
		if _, _, err := CreateSite(dir, bad, "", false); err == nil {
			t.Errorf("nom %q accepté", bad)
		}
	}
	// sites: ne liste pas le nouveau site : à l'appelant (SaveSiteListOrder)
	topo, _ := Load(dir)
	if len(topo.Sites) != 1 {
		t.Fatalf("sites = %d", len(topo.Sites))
	}
	if _, err := SaveSiteListOrder(dir, []string{"a", slug}, 0); err != nil {
		t.Fatal(err)
	}
	topo, _ = Load(dir)
	if len(topo.Sites) != 2 || issues(topo) != "" && strings.Contains(issues(topo), "erreur") {
		t.Fatalf("après ajout : %d sites\n%s", len(topo.Sites), issues(topo))
	}
	// suppression : à la corbeille, jamais détruit, retiré de sites:
	trashed, err := DeleteSite(topo, "a", 0)
	if err != nil {
		t.Fatal(err)
	}
	files := readTree(t, dir)
	if _, ok := files[trashed+"/site.yaml"]; !ok || files[trashed+"/sectors/01-x.yaml"] == "" {
		t.Errorf("le site doit être dans la corbeille (%s) : %v", trashed, keys(files))
	}
	if _, ok := files["sites/a/site.yaml"]; ok {
		t.Error("le site est encore à sa place")
	}
	topo, _ = Load(dir)
	if len(topo.Sites) != 1 || topo.Sites[0].Slug != slug || strings.Join(topo.SiteOrder, ",") != slug {
		t.Fatalf("après suppression : %v %v", len(topo.Sites), topo.SiteOrder)
	}
	// refus : dernier site
	if _, err := DeleteSite(topo, slug, 0); err == nil {
		t.Error("le dernier site ne peut pas être supprimé")
	}
	// refus : site implicite, site inconnu
	legacy := tree(t, map[string]string{"topo.yaml": "title: T\n", "sectors/01-a.yaml": sec("A")})
	lt, _ := Load(legacy)
	if _, err := DeleteSite(lt, lt.Sites[0].Slug, 0); err == nil {
		t.Error("le site implicite ne peut pas être supprimé")
	}
	if _, err := DeleteSite(topo, "nope", 0); err == nil {
		t.Error("site inconnu")
	}
	// un topo hérité ne reçoit pas de site
	if _, _, err := CreateSite(legacy, "Autre", "", false); err == nil {
		t.Error("CreateSite sur un topo hérité")
	}
}

func keys(m map[string]string) []string {
	var k []string
	for n := range m {
		k = append(k, n)
	}
	sort.Strings(k)
	return k
}

// ---- migration ----

const legacyTopo = `# topo de test
title: Ma Falaise
cover: images/cover.jpg
intro: intro.md
panorama:
  image: images/pano.jpg   # vue d'ensemble
  caption: Vue
location: {lat: 47.1, lon: 4.7} # approximatif
# ordre voulu des secteurs
sectors:
  - 02-b.yaml # le second d'abord
  - 01-a.yaml
`

func legacyFiles() map[string]string {
	return map[string]string{
		"topo.yaml": legacyTopo, "intro.md": "Bonjour ![x](images/intro.jpg)\n",
		"images/cover.jpg": "", "images/pano.jpg": "", "images/intro.jpg": "", "images/a.jpg": "", "images/shared.jpg": "", "images/lonely.jpg": "",
		"sectors/01-a.yaml":     "name: A\nphotos:\n  - { id: p, file: ../images/a.jpg }\n  - { id: s, file: ../images/shared.jpg }\n  - { id: c, file: ../images/cover.jpg }\nroutes:\n  - { num: \"1\", name: V, grade: 6a }\n",
		"sectors/02-b.yaml":     "# secteur B\nname: B\nphotos:\n  - { id: p, file: ../images/shared.jpg }\nillustrations:\n  - { file: ../images/intro.jpg }\nroutes:\n  - { num: \"1\", name: W, grade: 5a }\n",
		"sectors/02-b.yaml.bak": "ancienne sauvegarde",
	}
}

func TestMigratePlanAndApply(t *testing.T) {
	dir := tree(t, legacyFiles())
	before := readTree(t, dir)
	// --dry-run : le plan, rien d'écrit
	plan, err := Migrate(dir, true)
	if err != nil {
		t.Fatal(err)
	}
	if !equalTrees(before, readTree(t, dir)) {
		t.Fatal("dry-run : le disque a changé")
	}
	d := plan.Describe()
	for _, want := range []string{"sites/ma-falaise", "sectors/01-a.yaml → sites/ma-falaise/sectors/01-a.yaml", "images/a.jpg → sites/ma-falaise/images/a.jpg",
		"images/pano.jpg → sites/ma-falaise/images/pano.jpg", "images/shared.jpg → sites/ma-falaise/images/shared.jpg",
		"laissée en place (utilisée aussi ailleurs) : images/cover.jpg", "laissée en place (utilisée aussi ailleurs) : images/intro.jpg",
		"laissée en place (non référencée) : images/lonely.jpg"} {
		if !strings.Contains(d, want) {
			t.Errorf("plan sans %q :\n%s", want, d)
		}
	}
	if _, err := Migrate(dir, false); err != nil {
		t.Fatal(err)
	}
	after := readTree(t, dir)
	// aucun fichier perdu : tout ce qui existait existe, éventuellement déplacé
	moved := map[string]string{}
	for _, m := range plan.Moves {
		moved[m.From] = m.To
	}
	for f, content := range before {
		if f == "topo.yaml" {
			continue
		}
		to := f
		if m, ok := moved[f]; ok {
			to = m
		}
		got, ok := after[to]
		if !ok {
			t.Errorf("fichier perdu : %s (attendu %s)", f, to)
		} else if f != "sectors/01-a.yaml" && f != "sectors/02-b.yaml" && !strings.HasSuffix(f, ".jpg") && got != content {
			t.Errorf("%s modifié : %q", f, got)
		}
	}
	if after["sectors/02-b.yaml.bak"] != "ancienne sauvegarde" {
		t.Error("les .bak restent où ils sont")
	}
	top := after["topo.yaml"]
	for _, want := range []string{"# topo de test", "title: Ma Falaise", "cover: images/cover.jpg"} {
		if !strings.Contains(top, want) {
			t.Errorf("topo.yaml sans %q :\n%s", want, top)
		}
	}
	for _, gone := range []string{"sectors", "location", "panorama", "# ordre voulu"} {
		if strings.Contains(top, gone) {
			t.Errorf("topo.yaml contient encore %q :\n%s", gone, top)
		}
	}
	site := after["sites/ma-falaise/site.yaml"]
	for _, want := range []string{"name: Ma Falaise", "# ordre voulu des secteurs", "# le second d'abord", "# approximatif", "# vue d'ensemble", "location:", "- 02-b.yaml"} {
		if !strings.Contains(site, want) {
			t.Errorf("site.yaml sans %q :\n%s", want, site)
		}
	}
	// chemins réécrits pour les images restées à la racine
	if a := after["sites/ma-falaise/sectors/01-a.yaml"]; !strings.Contains(a, "file: ../../../images/cover.jpg") || !strings.Contains(a, "../images/a.jpg") {
		t.Errorf("secteur A :\n%s", a)
	}
	if b := after["sites/ma-falaise/sectors/02-b.yaml"]; !strings.Contains(b, "# secteur B") || !strings.Contains(b, "../../../images/intro.jpg") {
		t.Errorf("secteur B :\n%s", b)
	}
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := issues(topo); strings.Contains(got, "erreur") {
		t.Fatalf("Check après migration :\n%s", got)
	}
	st := topo.Sites[0]
	if st.Implicit || st.Name != "Ma Falaise" || st.Slug != "ma-falaise" || st.Sectors[0].Slug != "b" || st.Location == nil || st.Panorama == nil {
		t.Errorf("site migré : %+v", st)
	}
	// migrer deux fois : refusé
	if _, err := Migrate(dir, false); err == nil || !strings.Contains(err.Error(), "déjà au format à sites") {
		t.Errorf("seconde migration : %v", err)
	}
}

func equalTrees(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

func TestMigrateRollbackOnFailure(t *testing.T) {
	dir := tree(t, legacyFiles())
	before := readTree(t, dir)
	dirs := func() []string { // dossiers aussi : l'annulation ne laisse rien
		var out []string
		_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				r, _ := filepath.Rel(dir, p)
				out = append(out, r)
			}
			return nil
		})
		return out
	}
	dirsBefore := dirs()
	plan, err := PlanMigrate(dir)
	if err != nil {
		t.Fatal(err)
	}
	migrateHook = func() error { return errors.New("panne simulée") }
	defer func() { migrateHook = nil }()
	if err := plan.Apply(); err == nil || !strings.Contains(err.Error(), "panne simulée") {
		t.Fatalf("Apply : %v", err)
	}
	after := readTree(t, dir)
	delete(after, "topo.yaml.bak")
	if !equalTrees(before, after) {
		t.Errorf("l'état d'origine n'est pas restauré :\navant %v\naprès %v", keys(before), keys(after))
	}
	if strings.Join(dirs(), ",") != strings.Join(dirsBefore, ",") {
		t.Errorf("dossiers : %v -> %v", dirsBefore, dirs())
	}
	// et la migration réussit ensuite
	migrateHook = nil
	if err := plan.Apply(); err != nil {
		t.Fatalf("migration après annulation : %v", err)
	}
}

func TestMigrateRefusals(t *testing.T) {
	cases := map[string]struct {
		files map[string]string
		want  string
	}{
		"déjà à sites":       {map[string]string{"topo.yaml": "title: T\n", "sites/s/site.yaml": "name: S\n", "sites/s/sectors/01-a.yaml": sec("A")}, "déjà au format à sites"},
		"mixte":              {map[string]string{"topo.yaml": "title: T\n", "sectors/01-a.yaml": sec("A"), "sites/s/site.yaml": "name: S\n"}, "format mixte"},
		"titre inutilisable": {map[string]string{"topo.yaml": "title: \"!!!\"\n", "sectors/01-a.yaml": sec("A")}, "identifiant de site"},
		"titre réservé":      {map[string]string{"topo.yaml": "title: Assets\n", "sectors/01-a.yaml": sec("A")}, "identifiant de site"},
		"topo invalide":      {map[string]string{"topo.yaml": "title: T\n", "sectors/01-a.yaml": "name: A\nroutes:\n  - { num: \"1\", name: V, grade: zz }\n"}, "corrigez-le"},
		"sites/ existe":      {map[string]string{"topo.yaml": "title: T\n", "sectors/01-a.yaml": sec("A"), "sites/note.txt": "x"}, "existe déjà"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := tree(t, c.files)
			before := readTree(t, dir)
			if _, err := Migrate(dir, false); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("erreur attendue (%q) : %v", c.want, err)
			}
			if !equalTrees(before, readTree(t, dir)) {
				t.Error("un refus ne doit rien modifier")
			}
		})
	}
}

func TestMigrateRefusesSymlinkedFile(t *testing.T) {
	files := legacyFiles()
	dir := tree(t, files)
	// a.jpg devient un lien symbolique vers une autre image du topo : refusé
	if err := os.Remove(filepath.Join(dir, "images/a.jpg")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("lonely.jpg", filepath.Join(dir, "images/a.jpg")); err != nil {
		t.Fatal(err)
	}
	if _, err := Migrate(dir, false); err == nil || !strings.Contains(err.Error(), "lien symbolique") {
		t.Fatalf("lien symbolique : %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "sites")); err == nil {
		t.Error("rien ne doit être créé")
	}
}

// parking et foot survivent à un enregistrement qui ne les fournit pas (client ancien).
func TestSaveSiteKeepsParkingAndFoot(t *testing.T) {
	dir := tree(t, map[string]string{
		"topo.yaml":                 "title: T\n",
		"sites/s/site.yaml":         "name: S\nparking: {lat: 47.1, lon: 4.7} # garé ici\nfoot: {lat: 47.2, lon: 4.8}\n",
		"sites/s/sectors/01-a.yaml": sec("A"), "sites/s/images/p.jpg": ""})
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	st := topo.Sites[0]
	fi, _ := os.Stat(st.Path)
	if _, err := SaveSite(dir, st, SiteEdit{Name: "S2", Location: &Location{Lat: 1, Lon: 2}}, fi.ModTime().UnixNano()); err != nil {
		t.Fatal(err)
	}
	topo, err = Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	if s := topo.Sites[0]; s.Parking == nil || s.Parking.Lat != 47.1 || s.Foot == nil || s.Foot.Lon != 4.8 || s.Location == nil {
		t.Errorf("parking ou pied perdus : %+v", s)
	}
	b, _ := os.ReadFile(st.Path)
	if !strings.Contains(string(b), "# garé ici") {
		t.Errorf("commentaire perdu :\n%s", b)
	}
}

// Vignette du site : écrite, relue, retirée ; une image absente ou hors du topo est refusée ;
// nil n'y touche pas.
func TestSaveSiteThumb(t *testing.T) {
	dir := tree(t, map[string]string{
		"topo.yaml":         "title: T\n",
		"sites/s/site.yaml": "name: S\n", "sites/s/sectors/01-a.yaml": sec("A"), "sites/s/images/p.jpg": "", "sites/s/images/v.jpg": ""})
	topo, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	st := topo.Sites[0]
	str := func(s string) *string { return &s }
	if _, err := SaveSite(dir, st, SiteEdit{Name: "S", Thumb: str("images/v.jpg")}, 0); err != nil {
		t.Fatal(err)
	}
	topo, err = Load(dir)
	if err != nil || topo.Sites[0].Thumb != "images/v.jpg" || !strings.HasSuffix(topo.Sites[0].ThumbAbs, filepath.Join("images", "v.jpg")) {
		t.Fatalf("relecture : %v %+v", err, topo.Sites[0])
	}
	if _, err := SaveSite(dir, topo.Sites[0], SiteEdit{Name: "S2"}, 0); err != nil { // nil : vignette gardée
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(st.Path); !strings.Contains(string(b), "thumb: images/v.jpg") {
		t.Errorf("vignette perdue :\n%s", b)
	}
	for _, bad := range []string{"images/absente.jpg", "../../../x.jpg"} {
		if _, err := SaveSite(dir, topo.Sites[0], SiteEdit{Name: "S", Thumb: str(bad)}, 0); err == nil {
			t.Errorf("%s accepté", bad)
		}
	}
	if _, err := SaveSite(dir, topo.Sites[0], SiteEdit{Name: "S", Thumb: str("")}, 0); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(st.Path); strings.Contains(string(b), "thumb") {
		t.Errorf("vignette non retirée :\n%s", b)
	}
}

// TestMigrateKeepsSharedImage : une image de secteur que la bannière, une forme de couverture ou une
// introduction traduite utilise aussi reste en place ; la conversion réussit.
func TestMigrateKeepsSharedImage(t *testing.T) {
	cases := map[string]func(files map[string]string){
		"banniere": func(f map[string]string) {
			f["topo.yaml"] = strings.Replace(legacyTopo, "intro: intro.md\n", "intro: intro.md\nbanner: images/a.jpg\n", 1)
		},
		"forme de couverture": func(f map[string]string) {
			f["topo.yaml"] = "format: 2\n" + strings.Replace(legacyTopo, "intro: intro.md\n",
				"intro: intro.md\ncover_design:\n  shapes:\n    - {kind: image, file: images/a.jpg, x: 0.1, y: 0.1, w: 0.5, h: 0.5}\n", 1)
		},
		"introduction traduite": func(f map[string]string) {
			f["topo.yaml"] = "format: 5\n" + strings.Replace(legacyTopo, "intro: intro.md\n", "intro: intro.md\nlangs: [en]\n", 1)
			f["intro.en.md"] = "Hello ![x](images/a.jpg)\n"
		},
	}
	for name, mod := range cases {
		t.Run(name, func(t *testing.T) {
			files := legacyFiles()
			mod(files)
			dir := tree(t, files)
			plan, err := Migrate(dir, false)
			if err != nil {
				t.Fatalf("Migrate : %v", err)
			}
			if !slices.Contains(plan.Kept, "images/a.jpg") {
				t.Errorf("images/a.jpg devrait rester en place : %v", plan.Kept)
			}
			if _, err := os.Stat(filepath.Join(dir, "images", "a.jpg")); err != nil {
				t.Errorf("image déplacée : %v", err)
			}
		})
	}
}

// TestMigrateUndoErrorsReported : si l'annulation échoue elle-même, l'erreur le dit.
func TestMigrateUndoErrorsReported(t *testing.T) {
	dir := tree(t, legacyFiles())
	plan, err := PlanMigrate(dir)
	if err != nil {
		t.Fatal(err)
	}
	migrateHook = func() error {
		_ = os.Remove(filepath.Join(dir, "sites", "ma-falaise", SiteFile)) // l'annulation ne le retrouvera pas
		return errors.New("panne simulée")
	}
	defer func() { migrateHook = nil }()
	err = plan.Apply()
	if err == nil || !strings.Contains(err.Error(), "panne simulée") || !strings.Contains(err.Error(), "annulation incomplète") {
		t.Fatalf("Apply : %v", err)
	}
}
