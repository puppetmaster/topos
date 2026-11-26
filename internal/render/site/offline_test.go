package site

import (
	"context"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/theme"
)

func geoSites(t *testing.T) map[string][]byte {
	t.Helper()
	dir := writeTree(t, map[string]string{
		"topo.yaml": "title: T\nlang: fr\n",
		"sites/a/site.yaml": "name: Alpha\nlocation: { lat: 47.1, lon: 4.78 }\nparking: { lat: 47.09871, lon: 4.77632 }\n" +
			"foot: { lat: 47.09934, lon: 4.77705 }\n",
		"sites/a/images/p.jpg": "", "sites/a/sectors/01-x.yaml": sectorFor("X"),
		"sites/b/site.yaml":    "name: Bêta\nlocation: { lat: 1.5, lon: 2.5 }\n",
		"sites/b/images/p.jpg": "", "sites/b/sectors/01-y.yaml": sectorFor("Y"),
	})
	out, _ := renderDir(t, dir)
	return fileList(t, out)
}

func TestOfflineFiles(t *testing.T) {
	files := geoSites(t)
	for _, n := range []string{"sw.js", "manifest.webmanifest", "assets/icon-180.png", "assets/icon-192.png", "assets/icon-512.png"} {
		if files[n] == nil {
			t.Errorf("%s absent", n)
		}
	}
	// icône : PNG valide de la bonne taille
	img, err := png.Decode(strings.NewReader(string(files["assets/icon-192.png"])))
	if err != nil || img.Bounds().Dx() != 192 {
		t.Errorf("icône 192 invalide : %v", err)
	}
	var m manifest
	if err := json.Unmarshal(files["manifest.webmanifest"], &m); err != nil {
		t.Fatal(err)
	}
	if m.StartURL != "./" || m.Scope != "./" || m.Display != "standalone" || len(m.Icons) != 2 {
		t.Errorf("manifeste : %+v", m)
	}
	for _, ic := range m.Icons {
		if files[ic.Src] == nil {
			t.Errorf("icône %s du manifeste absente", ic.Src)
		}
	}
	// le service worker précharge chaque fichier (chemins relatifs) mais jamais les 1600 et 2400 px
	sw := string(files["sw.js"])
	if strings.Contains(sw, "__VERSION__") || strings.Contains(sw, "__FILES__") {
		t.Fatal("service worker : marqueurs non remplacés")
	}
	re := regexp.MustCompile(`const FILES = (\[.*\]);`)
	mm := re.FindStringSubmatch(sw)
	if mm == nil {
		t.Fatal("liste FILES introuvable")
	}
	var list []string
	if err := json.Unmarshal([]byte(mm[1]), &list); err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, f := range list {
		have[f] = true
		if strings.HasPrefix(f, "/") || strings.Contains(f, "://") {
			t.Errorf("chemin non relatif : %s", f)
		}
		if f != "./" && files[f] == nil {
			t.Errorf("préchargé mais non publié : %s", f)
		}
		if strings.Contains(f, "-2400.jpg") || strings.Contains(f, "-1600.jpg") {
			t.Errorf("variante non préchargée attendue : %s", f)
		}
	}
	for _, f := range []string{"./", "index.html", "voies.html", "a/index.html", "a/x.html", "assets/topo.js", "assets/style.css", "manifest.webmanifest"} {
		if !have[f] {
			t.Errorf("%s non préchargé", f)
		}
	}
	if have["sw.js"] {
		t.Error("sw.js ne doit pas se précharger lui-même")
	}
	imgs := 0
	for f := range have {
		if strings.HasPrefix(f, "images/") {
			imgs++
		}
	}
	if imgs == 0 {
		t.Error("aucune image préchargée")
	}
	// pages : manifeste, icône, indication hors ligne, CSP du service worker
	idx := string(files["index.html"])
	for _, want := range []string{`rel="manifest"`, `assets/icon-180.png`, `data-offline`, `manifest-src 'self'`, `worker-src 'self'`} {
		if !strings.Contains(idx, want) {
			t.Errorf("index.html sans %q", want)
		}
	}
	if !strings.Contains(string(files["a/index.html"]), `href="../manifest.webmanifest"`) {
		t.Error("page de site : manifeste non relatif à la racine")
	}
}

func TestOfflineVersionFollowsContent(t *testing.T) {
	ver := func(files map[string][]byte) string {
		return regexp.MustCompile(`const VERSION = '([0-9a-f]+)'`).FindStringSubmatch(string(files["sw.js"]))[1]
	}
	a, b := ver(geoSites(t)), ver(geoSites(t))
	if a != b {
		t.Errorf("build reproductible : version %s puis %s", a, b)
	}
	dir := writeTree(t, map[string]string{
		"topo.yaml": "title: Autre\n", "images/p.jpg": "", "sectors/01-x.yaml": sectorFor("X"),
	})
	out, _ := renderDir(t, dir)
	if c := ver(fileList(t, out)); c == a {
		t.Error("contenu différent, même version de cache")
	}
}

func TestNoOffline(t *testing.T) {
	dir := writeTree(t, map[string]string{"topo.yaml": "title: T\n", "images/p.jpg": "", "sectors/01-x.yaml": sectorFor("X")})
	topo, err := model.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	th, err := theme.Load(topo.Dir, topo.Theme, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = th.Close() }()
	cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "c")}
	defer func() { _ = cache.Close() }()
	out := filepath.Join(t.TempDir(), "site")
	rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(string, ...any) {}}
	if err := (Renderer{NoOffline: true}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"sw.js", "manifest.webmanifest"} {
		if _, err := os.Stat(filepath.Join(out, n)); err == nil {
			t.Errorf("%s publié malgré NoOffline", n)
		}
	}
	b, _ := os.ReadFile(filepath.Join(out, "index.html"))
	if strings.Contains(string(b), `rel="manifest"`) || strings.Contains(string(b), "data-offline") {
		t.Error("index.html référence le mode hors ligne")
	}
}

func TestAccessLinks(t *testing.T) {
	files := geoSites(t)
	a := string(files["a/index.html"])
	for _, want := range []string{
		"Itinéraire vers le parking", "Itinéraire vers le pied de la falaise",
		"47.09871, 4.77632", `data-copy="47.09871, 4.77632"`,
		`href="geo:47.09871,4.77632"`, // schéma conservé (template.URL)
		"openstreetmap.org/directions", "google.com/maps/dir/?api=1&amp;destination=47.09871%2C4.77632",
	} {
		if !strings.Contains(a, want) {
			t.Errorf("page du site sans %q", want)
		}
	}
	// site avec seulement une position : pas de section d'accès, le bouton carte reste
	b := string(files["b/index.html"])
	if strings.Contains(b, `class="access"`) {
		t.Error("section d'accès sans parking ni pied")
	}
	if !strings.Contains(b, "openstreetmap.org/?mlat=1.50000") {
		t.Error("lien « Voir sur la carte » perdu")
	}
	// aucune ressource externe : le rendu reste autonome (liens de navigation seulement)
	for n, c := range files {
		if strings.HasSuffix(n, ".html") && regexp.MustCompile(`(src|srcset)="https?://`).Match(c) {
			t.Errorf("%s charge une ressource externe", n)
		}
	}
}

func TestRouteIndexFilters(t *testing.T) {
	files := geoSites(t)
	v := string(files["voies.html"])
	for _, want := range []string{`data-chips-index`, `data-site-filter`, `data-sector-filter`, `data-len-min`, `data-len-max`, `data-reset`, `data-length="`, `data-site="Alpha"`, `href="a/x.html#voie-1"`} {
		if !strings.Contains(v, want) {
			t.Errorf("voies.html sans %q", want)
		}
	}
}
