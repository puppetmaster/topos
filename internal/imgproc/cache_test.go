package imgproc

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	xdraw "golang.org/x/image/draw"
)

// photo écrit un JPEG w×h à motif non uniforme.
func photo(t *testing.T, p string, w, h, seed int) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{uint8(x*3 + seed), uint8(y*5 + seed*7), uint8((x ^ y) * 4), 255})
		}
	}
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(f, img, &jpeg.Options{Quality: 90}); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func jpgSize(t *testing.T, p string) (int, int) {
	t.Helper()
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		t.Fatal(err)
	}
	return cfg.Width, cfg.Height
}

// Les tailles produites sont celles de toujours : largeur demandée, plafonnée à
// celle de la source, sans doublon, hauteur proportionnelle ; les fichiers
// annoncés existent avec ces dimensions.
func TestVariantsDimensions(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.jpg")
	photo(t, src, 200, 100, 1)
	c := &Cache{Dir: filepath.Join(dir, "cache")}
	defer func() { _ = c.Close() }()
	vs, err := c.Variants(src, []int{80, 160, 240}, 80) // 240 > 200 : ramené à 200
	if err != nil {
		t.Fatal(err)
	}
	want := [][2]int{{80, 40}, {160, 80}, {200, 100}}
	if len(vs) != len(want) {
		t.Fatalf("%d variantes ; attendu %d", len(vs), len(want))
	}
	for i, v := range vs {
		if v.Width != want[i][0] || v.Height != want[i][1] {
			t.Errorf("variante %d : %dx%d ; attendu %v", i, v.Width, v.Height, want[i])
		}
		if w, h := jpgSize(t, v.Path); w != v.Width || h != v.Height {
			t.Errorf("fichier %s : %dx%d ; annoncé %dx%d", v.Path, w, h, v.Width, v.Height)
		}
	}
	// 300 et 240 donnent la même largeur effective : une seule variante
	vs, err = c.Variants(src, []int{240, 300}, 80)
	if err != nil || len(vs) != 1 || vs[0].Width != 200 {
		t.Errorf("doublons de largeur effective : %v %v", vs, err)
	}
}

// Le résultat ne dépend pas de l'état du cache : une variante manquante est
// identique octet pour octet qu'elle soit produite avec ou sans ses voisines.
func TestCascadeIndependentOfCacheState(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.jpg")
	photo(t, src, 300, 200, 2)
	widths := []int{50, 100, 200}
	read := func(c *Cache) map[int][]byte {
		vs, err := c.Variants(src, widths, 80)
		if err != nil {
			t.Fatal(err)
		}
		m := map[int][]byte{}
		for _, v := range vs {
			b, err := os.ReadFile(v.Path)
			if err != nil {
				t.Fatal(err)
			}
			m[v.Width] = b
		}
		return m
	}
	c1 := &Cache{Dir: filepath.Join(dir, "c1")}
	full := read(c1)
	_ = c1.Close()
	// cache partiel : seule la largeur intermédiaire manque
	c2 := &Cache{Dir: filepath.Join(dir, "c2")}
	_ = read(c2)
	vs, _ := c2.Variants(src, []int{100}, 80)
	if err := os.Remove(vs[0].Path); err != nil {
		t.Fatal(err)
	}
	part := read(c2)
	_ = c2.Close()
	for w, b := range full {
		if string(b) != string(part[w]) {
			t.Errorf("largeur %d : contenu différent avec un cache partiel", w)
		}
	}
}

// La cascade reste proche d'un redimensionnement direct depuis la source.
func TestCascadeCloseToDirect(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.jpg")
	smooth := image.NewRGBA(image.Rect(0, 0, 400, 300)) // une photo, pas un damier : peu de hautes fréquences
	for y := range 300 {
		for x := range 400 {
			smooth.Set(x, y, color.RGBA{uint8(x / 2), uint8(y / 2), uint8((x + y) / 4), 255})
		}
	}
	sf, _ := os.Create(src)
	_ = jpeg.Encode(sf, smooth, &jpeg.Options{Quality: 95})
	_ = sf.Close()
	f, _ := os.Open(src)
	img, _, _ := image.Decode(f)
	_ = f.Close()
	c := &Cache{Dir: filepath.Join(dir, "cache")}
	defer func() { _ = c.Close() }()
	vs, err := c.Variants(src, []int{100, 200}, 95)
	if err != nil {
		t.Fatal(err)
	}
	direct := image.NewRGBA(image.Rect(0, 0, 100, 75))
	xdraw.CatmullRom.Scale(direct, direct.Bounds(), img, img.Bounds(), xdraw.Over, nil)
	g, _ := os.Open(vs[0].Path)
	got, _, err := image.Decode(g)
	_ = g.Close()
	if err != nil {
		t.Fatal(err)
	}
	var sum, n float64
	for y := range 75 {
		for x := range 100 {
			a, b := direct.RGBAAt(x, y), color.RGBAModel.Convert(got.At(x, y)).(color.RGBA)
			for _, d := range []int{int(a.R) - int(b.R), int(a.G) - int(b.G), int(a.B) - int(b.B)} {
				sum += float64(d * d)
				n++
			}
		}
	}
	if mse := sum / n; mse > 30 {
		t.Errorf("écart cascade/direct trop grand : MSE %.1f", mse)
	}
}

// Warm : tous les jobs sont calculés, une seule fois par variante, et Variants
// les retrouve ensuite sans recalcul. À lancer avec -race.
func TestWarmConcurrent(t *testing.T) {
	dir := t.TempDir()
	var jobs []Job
	for i := range 12 {
		p := filepath.Join(dir, fmt.Sprintf("p%d.jpg", i))
		photo(t, p, 160+i, 120, i)
		jobs = append(jobs, Job{Src: p, Widths: []int{40, 80, 120}, Quality: 80})
	}
	jobs = append(jobs, jobs[0], jobs[1]) // doublons
	c := &Cache{Dir: filepath.Join(dir, "cache")}
	if err := c.Warm(context.Background(), jobs, 4); err != nil {
		t.Fatal(err)
	}
	ents, _ := os.ReadDir(filepath.Join(dir, "cache"))
	jpgs := 0
	for _, e := range ents {
		if variantName.MatchString(e.Name()) {
			jpgs++
		}
	}
	if jpgs != 36 {
		t.Errorf("%d variantes dans le cache ; attendu 36", jpgs)
	}
	before := map[string]time.Time{}
	for _, e := range ents {
		if st, err := e.Info(); err == nil {
			before[e.Name()] = st.ModTime()
		}
	}
	for _, j := range jobs {
		if _, err := c.Variants(j.Src, j.Widths, j.Quality); err != nil {
			t.Fatal(err)
		}
	}
	for n, mt := range before {
		if st, err := os.Stat(filepath.Join(dir, "cache", n)); err != nil || !st.ModTime().Equal(mt) {
			t.Errorf("%s réécrit après Warm", n)
		}
	}
	_ = c.Close()
}

// Warm ne perd pas les autres images quand l'une est illisible, et signale l'erreur.
func TestWarmBadImage(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "g.jpg")
	photo(t, good, 100, 80, 1)
	bad := filepath.Join(dir, "b.jpg")
	_ = os.WriteFile(bad, []byte("pas une image"), 0o644)
	c := &Cache{Dir: filepath.Join(dir, "cache")}
	defer func() { _ = c.Close() }()
	err := c.Warm(context.Background(), []Job{{bad, []int{50}, 80}, {good, []int{50}, 80}}, 2)
	if err == nil {
		t.Error("l'image illisible n'est pas signalée")
	}
	if v, err := c.Variants(good, []int{50}, 80); err != nil || v[0].Width != 50 {
		t.Errorf("la bonne image n'a pas été traitée : %v", err)
	}
}

func TestWarmCancel(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.jpg")
	photo(t, p, 100, 80, 1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c := &Cache{Dir: filepath.Join(dir, "cache")}
	defer func() { _ = c.Close() }()
	if err := c.Warm(ctx, []Job{{p, []int{50}, 80}}, 2); err == nil {
		t.Error("annulation ignorée")
	}
}

// Les demandes simultanées de la même variante ne la calculent qu'une fois.
func TestFlightsDedupe(t *testing.T) {
	var f flights
	var calls atomic.Int32
	release := make(chan struct{})
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			_ = f.do("k", func() error {
				calls.Add(1)
				<-release
				return nil
			})
		})
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	if n := calls.Load(); n != 1 {
		t.Errorf("%d calculs ; attendu 1", n)
	}
}

// Le budget mémoire borne les calculs simultanés, mais un calcul plus gros que
// le budget passe seul.
func TestBudget(t *testing.T) {
	b := newBudget(100)
	var cur, peak atomic.Int64
	var wg sync.WaitGroup
	for range 10 {
		wg.Go(func() {
			rel := b.acquire(40)
			n := cur.Add(1)
			for {
				p := peak.Load()
				if n <= p || peak.CompareAndSwap(p, n) {
					break
				}
			}
			time.Sleep(5 * time.Millisecond)
			cur.Add(-1)
			rel()
		})
	}
	wg.Wait()
	if peak.Load() > 2 {
		t.Errorf("pic de %d calculs simultanés ; budget pour 2", peak.Load())
	}
	rel := b.acquire(1000) // trop gros : accepté, seul
	rel()
}

// Deux processus (deux Cache sur le même dossier) qui calculent les mêmes
// variantes en même temps : aucun fichier partiel, mêmes résultats.
func TestTwoCachesSameDir(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.jpg")
	photo(t, src, 300, 200, 5)
	cdir := filepath.Join(dir, "cache")
	var wg sync.WaitGroup
	res := make([][]Variant, 2)
	for i := range 2 {
		wg.Go(func() {
			c := &Cache{Dir: cdir}
			defer func() { _ = c.Close() }()
			vs, err := c.Variants(src, []int{100, 200}, 80)
			if err != nil {
				t.Error(err)
			}
			res[i] = vs
		})
	}
	wg.Wait()
	for _, vs := range res {
		for _, v := range vs {
			if w, _ := jpgSize(t, v.Path); w != v.Width {
				t.Errorf("fichier incomplet ou faux : %s", v.Path)
			}
		}
	}
	ents, _ := os.ReadDir(cdir)
	for _, e := range ents {
		if filepath.Ext(e.Name()) == ".tmp" {
			t.Errorf("temporaire resté : %s", e.Name())
		}
	}
}

// Le hachage d'une source suit toujours son contenu : une image réécrite à taille et date identiques change
// de hachage, et aucun index n'est écrit dans le cache (correctif #49).
func TestSourceRehashesAndNoIndex(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.jpg")
	photo(t, src, 100, 80, 1)
	cdir := filepath.Join(dir, "cache")
	c := &Cache{Dir: cdir}
	if _, err := c.Variants(src, []int{50}, 80); err != nil {
		t.Fatal(err)
	}
	e, err := c.source(src)
	if err != nil || e.W != 100 || e.H != 80 || e.Sum == "" {
		t.Fatalf("source : %+v %v", e, err)
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(cdir, "index.json")); err == nil {
		t.Error("index.json écrit : il n'est jamais lu")
	}
	st, _ := os.Stat(src)
	photo(t, src, 100, 80, 9)
	if st2, _ := os.Stat(src); st2.Size() == st.Size() {
		_ = os.Chtimes(src, st.ModTime(), st.ModTime())
	}
	c2 := &Cache{Dir: cdir}
	defer func() { _ = c2.Close() }()
	e2, err := c2.source(src)
	if err != nil {
		t.Fatal(err)
	}
	if e2.Sum == e.Sum {
		t.Error("image réécrite : empreinte périmée")
	}
}

// compute relit les dimensions du fichier avant de le décoder : une source remplacée depuis source() est refusée.
func TestComputeRechecksDims(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.jpg")
	photo(t, src, 100, 80, 1)
	c := &Cache{Dir: filepath.Join(dir, "cache")}
	defer func() { _ = c.Close() }()
	root, err := c.open()
	if err != nil {
		t.Fatal(err)
	}
	info, err := c.source(src)
	if err != nil {
		t.Fatal(err)
	}
	steps := []*step{{name: key(info.Sum, 50, 80), tw: 50, th: 40}}
	// remplacée par une image d'autres dimensions
	photo(t, src, 120, 90, 2)
	if err := c.compute(root, src, info, 80, steps); err == nil || !strings.Contains(err.Error(), "dimensions changées") {
		t.Errorf("autres dimensions : %v", err)
	}
	// remplacée par une image qui dépasse les plafonds (en-tête PNG seul : rien n'est alloué ni décodé)
	var png bytes.Buffer
	png.WriteString("\x89PNG\r\n\x1a\n")
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], 30000)
	binary.BigEndian.PutUint32(ihdr[4:], 30000)
	ihdr[8], ihdr[9] = 8, 2
	chunk := append([]byte("IHDR"), ihdr...)
	_ = binary.Write(&png, binary.BigEndian, uint32(13))
	png.Write(chunk)
	_ = binary.Write(&png, binary.BigEndian, crc32.ChecksumIEEE(chunk))
	if err := os.WriteFile(src, png.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.compute(root, src, info, 80, steps); !errors.Is(err, ErrTooLarge) {
		t.Errorf("image géante : %v", err)
	}
}

// CopyTo ne recopie pas un fichier identique (même taille et même date), et le
// remplace quand la variante a changé.
func TestCopyToSkipsUnchanged(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "a.jpg")
	photo(t, src, 100, 80, 1)
	c := &Cache{Dir: filepath.Join(dir, "cache")}
	defer func() { _ = c.Close() }()
	v, err := c.Resize(src, 50, 80)
	if err != nil {
		t.Fatal(err)
	}
	out, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = out.Close() }()
	if err := c.CopyTo(out, "x/a.jpg", v); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "x", "a.jpg")
	st1, _ := os.Stat(p)
	if err := c.CopyTo(out, "x/a.jpg", v); err != nil {
		t.Fatal(err)
	}
	st2, _ := os.Stat(p)
	if !os.SameFile(st1, st2) || !st2.ModTime().Equal(st1.ModTime()) {
		t.Error("fichier identique recopié")
	}
	// la copie est remplacée si elle diffère
	if err := os.WriteFile(p, []byte("autre"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.CopyTo(out, "x/a.jpg", v); err != nil {
		t.Fatal(err)
	}
	if w, _ := jpgSize(t, p); w != 50 {
		t.Error("copie différente non remplacée")
	}
}
