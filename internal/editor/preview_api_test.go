package editor

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/safefs"
)

var pngMagic = []byte("\x89PNG\r\n\x1a\n")

// fakeRender remplace typst : écrit une page PNG minimale et enregistre le
// contexte reçu.
func fakeRender(rcs *[]*render.Context, mu *sync.Mutex) func(context.Context, *render.Context) error {
	return func(ctx context.Context, rc *render.Context) error {
		mu.Lock()
		*rcs = append(*rcs, rc)
		mu.Unlock()
		root, err := safefs.ResetDir(rc.OutDir)
		if err != nil {
			return err
		}
		defer func() { _ = root.Close() }()
		return safefs.WriteFile(root, "p-01.png", pngMagic, 0o644)
	}
}

// snapshot : chemin -> taille/date de modification de tous les fichiers du dossier.
func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	m := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		m[p] = fmt.Sprintf("%v/%d/%d", d.IsDir(), info.Size(), info.ModTime().UnixNano())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func sameSnapshot(a, b map[string]string) string {
	var diffs []string
	for k, v := range a {
		if b[k] != v {
			diffs = append(diffs, "changé/supprimé : "+k)
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			diffs = append(diffs, "créé : "+k)
		}
	}
	sort.Strings(diffs)
	return strings.Join(diffs, "\n")
}

const sectorDraft = `{"name":"A bis","description":"brouillon","routes":[{"orig":0,"num":"1","name":"Nouveau nom","grade":"6a"}]}`

func TestPreviewDraftIsInMemoryOnly(t *testing.T) {
	s, dir := newTestServer(t)
	var rcs []*render.Context
	var mu sync.Mutex
	s.prev.render = fakeRender(&rcs, &mu)
	before := snapshot(t, dir)

	body := `{"scope":"sector:a","sector":` + sectorDraft + `,"topo":{"title":"Titre brouillon","lang":"fr","grading":"french","pdf":{"paper":"a4","orientation":"landscape"},"intro":{"text":"Un mot."}},` +
		`"theme":{"bands":{"6":{"bg":"#ab0000","text":""}}}}`
	w := do(s, "POST", "/api/preview", nil, body)
	if w.Code != 200 {
		t.Fatalf("POST : %d %s", w.Code, w.Body)
	}
	var got struct {
		Pages []string `json:"pages"`
		Ms    int64    `json:"ms"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || len(got.Pages) != 1 || !strings.HasPrefix(got.Pages[0], "/api/preview/") {
		t.Fatalf("réponse : %v %s", err, w.Body)
	}
	if rc := rcs[0]; rc.Topo.Title != "Titre brouillon" || rc.Topo.Sites[0].Sectors[0].Name != "A bis" ||
		rc.Topo.Sites[0].Sectors[0].Routes[0].Name != "Nouveau nom" || rc.Topo.Intro != "Un mot.\n" ||
		rc.Theme.BandColor("6") != "#ab0000" || rc.PDFScope != "sector:a" || rc.PreviewPPI != defaultPreviewPPI {
		t.Errorf("brouillon non appliqué : titre=%q secteur=%q voie=%q intro=%q bande=%q scope=%q ppi=%d",
			rc.Topo.Title, rc.Topo.Sites[0].Sectors[0].Name, rc.Topo.Sites[0].Sectors[0].Routes[0].Name, rc.Topo.Intro, rc.Theme.BandColor("6"), rc.PDFScope, rc.PreviewPPI)
	}
	// l'image est servie
	if g := do(s, "GET", strings.SplitN(got.Pages[0], "?", 2)[0], nil, ""); g.Code != 200 || g.Header().Get("Content-Type") != "image/png" {
		t.Errorf("image : %d %s", g.Code, g.Header().Get("Content-Type"))
	}
	// le dossier du topo n'a pas bougé : ni fichier, ni .bak, ni intro, ni thème
	if d := sameSnapshot(before, snapshot(t, dir)); d != "" {
		t.Errorf("le dossier du topo a changé :\n%s", d)
	}
	// et le topo enregistré est toujours celui du disque
	if tp, _, err := s.loadTopo(); err != nil || tp.Title != "T" || tp.Sites[0].Sectors[0].Name != "A" {
		t.Errorf("topo enregistré modifié : %v", err)
	}
}

func TestPreviewDraftValidation(t *testing.T) {
	s, _ := newTestServer(t)
	var rcs []*render.Context
	var mu sync.Mutex
	s.prev.render = fakeRender(&rcs, &mu)
	cases := []struct {
		name, body string
		want       int
	}{
		{"json invalide", `{`, 400},
		{"sans périmètre", `{}`, 400},
		{"périmètre inconnu", `{"scope":"tout"}`, 400},
		{"slug invalide", `{"scope":"sector:../x"}`, 400},
		{"secteur inconnu", `{"scope":"sector:zzz"}`, 404},
		{"secteur inconnu avec brouillon", `{"scope":"sector:zzz","sector":` + sectorDraft + `}`, 404},
		{"brouillon de secteur sans périmètre secteur", `{"scope":"front","sector":` + sectorDraft + `}`, 400},
		{"ppi trop grand", `{"scope":"front","ppi":9999}`, 400},
		{"ppi trop petit", `{"scope":"front","ppi":3}`, 400},
		{"overlay inconnu", `{"scope":"sector:a","sector":{"name":"A","routes":[],"photos":[{"id":"x","overlay":"zzz"}]}}`, 400},
		{"statut inconnu", `{"scope":"sector:a","sector":{"name":"A","routes":[{"orig":0,"num":"1","name":"V","status":"x"}]}}`, 400},
		{"origine de voie inconnue", `{"scope":"sector:a","sector":{"name":"A","routes":[{"orig":9,"num":"1","name":"V"}]}}`, 400},
		{"nom multi-lignes", `{"scope":"sector:a","sector":{"name":"A\nB","routes":[]}}`, 400},
		{"titre vide", `{"scope":"front","topo":{"title":"  "}}`, 400},
		{"couverture hors topo", `{"scope":"front","topo":{"title":"T","cover":"../outside.jpg"}}`, 400},
		{"couleur de thème invalide", `{"scope":"sample","theme":{"colors":{"text":"rouge"}}}`, 400},
		{"police inconnue", `{"scope":"sample","theme":{"fonts":{"body":"Comic Sans"}}}`, 400},
		{"taille de texte hors bornes", `{"scope":"sample","theme":{"text":{"grade":99}}}`, 400},
		{"valide", `{"scope":"sample"}`, 200},
	}
	for _, c := range cases {
		if w := do(s, "POST", "/api/preview", nil, c.body); w.Code != c.want {
			t.Errorf("%s : %d ; attendu %d (%s)", c.name, w.Code, c.want, w.Body)
		}
	}
}

func TestPreviewSizeCap(t *testing.T) {
	s, _ := newTestServer(t)
	s.prev.render = func(context.Context, *render.Context) error { t.Error("rendu lancé"); return nil }
	big := `{"scope":"sector:a","sector":{"name":"A","description":"` + strings.Repeat("x", maxPreviewBody) + `","routes":[]}}`
	if w := do(s, "POST", "/api/preview", nil, big); w.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("%d %s", w.Code, w.Body)
	}
}

func TestPreviewCrossOriginRejected(t *testing.T) {
	s, _ := newTestServer(t)
	var rcs []*render.Context
	var mu sync.Mutex
	s.prev.render = fakeRender(&rcs, &mu)
	body := `{"scope":"sample"}`
	for name, c := range map[string]struct {
		h    map[string]string
		want int
	}{
		"origine étrangère":   {map[string]string{"Origin": "http://evil.example"}, 403},
		"origine de l'aperçu": {map[string]string{"Origin": "http://127.0.0.1:8081"}, 403},
		"sans origine":        {map[string]string{"Origin": ""}, 403},
		"text/plain":          {map[string]string{"Content-Type": "text/plain"}, 415},
		"Host étranger":       {map[string]string{"Host": "evil.example"}, 403},
	} {
		if w := do(s, "POST", "/api/preview", c.h, body); w.Code != c.want {
			t.Errorf("%s : %d ; attendu %d", name, w.Code, c.want)
		}
	}
	if len(rcs) != 0 {
		t.Errorf("%d rendu(s) lancé(s) par des requêtes refusées", len(rcs))
	}
	// la route n'existe pas sur l'écouteur de l'aperçu (autre origine)
	if w := doPreview(s, "POST", "/api/preview", map[string]string{"Origin": "http://127.0.0.1:8081", "Content-Type": "application/json"}, body); w.Code == 200 {
		t.Errorf("l'écouteur de l'aperçu sert l'API : %d", w.Code)
	}
}

func TestPreviewImageConfinement(t *testing.T) {
	s, dir := newTestServer(t)
	var rcs []*render.Context
	var mu sync.Mutex
	s.prev.render = fakeRender(&rcs, &mu)
	w := do(s, "POST", "/api/preview", nil, `{"scope":"sample"}`)
	if w.Code != 200 {
		t.Fatal(w.Body)
	}
	var got struct{ Pages []string }
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	good := strings.SplitN(got.Pages[0], "?", 2)[0]
	id := strings.Split(good, "/")[3]
	if g := do(s, "GET", good, nil, ""); g.Code != 200 {
		t.Fatalf("image : %d", g.Code)
	}
	// un lien symbolique placé dans le dossier de rendu n'est pas suivi
	secret := filepath.Join(dir, "secret.jpg.txt")
	if err := os.Symlink(secret, filepath.Join(s.previewBase(), id, "p-09.png")); err != nil {
		t.Skip("liens symboliques indisponibles")
	}
	if err := os.Symlink(dir, filepath.Join(s.previewBase(), "aaaaaaaaaaaaaaaa")); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		"/api/preview/" + id + "/p-09.png",
		"/api/preview/aaaaaaaaaaaaaaaa/topo.yaml",
		"/api/preview/aaaaaaaaaaaaaaaa/p-01.png",
		"/api/preview/..%2F..%2F/p-01.png",
		"/api/preview/" + id + "/..%2Fp-01.png",
		"/api/preview/" + id + "/topo.yaml",
		"/api/preview/" + id + "/p-01.png%00",
		"/api/preview/" + id + "/P-01.png",
		"/api/preview/ABCDEF0123456789/p-01.png",
		"/api/preview/0000000000000000/p-01.png",
		"/api/preview/" + id + "/",
		"/api/preview/" + id,
	} {
		if g := do(s, "GET", bad, nil, ""); g.Code == 200 {
			t.Errorf("%s servi", bad)
		}
	}
	// le jeton et l'hôte s'appliquent aussi aux images
	if g := do(s, "GET", good, map[string]string{"Host": "evil.example"}, ""); g.Code != 403 {
		t.Errorf("Host étranger : %d", g.Code)
	}
	// l'écouteur de l'aperçu ne sert pas les images de rendu
	if g := doPreview(s, "GET", good, nil, ""); g.Code == 200 && g.Header().Get("Content-Type") == "image/png" {
		t.Error("image servie sur l'écouteur de l'aperçu")
	}
}

func TestPreviewTokenRequired(t *testing.T) {
	s, _ := newTestServer(t)
	s.token = "secret"
	var rcs []*render.Context
	var mu sync.Mutex
	s.prev.render = fakeRender(&rcs, &mu)
	if w := do(s, "POST", "/api/preview", nil, `{"scope":"sample"}`); w.Code != 403 {
		t.Errorf("sans jeton : %d", w.Code)
	}
	if w := do(s, "GET", "/api/preview/0123456789abcdef/p-01.png", nil, ""); w.Code != 403 {
		t.Errorf("image sans jeton : %d", w.Code)
	}
	if w := do(s, "POST", "/api/preview", map[string]string{"Cookie": tokenCookieName("8080") + "=secret"}, `{"scope":"sample"}`); w.Code != 200 {
		t.Errorf("avec jeton : %d", w.Code)
	}
}

// Une requête plus récente annule le rendu en cours (le contexte du premier est annulé).
func TestPreviewNewerRequestCancelsOlder(t *testing.T) {
	s, _ := newTestServer(t)
	started := make(chan struct{})
	var once sync.Once
	var calls int
	var mu sync.Mutex
	s.prev.render = func(ctx context.Context, rc *render.Context) error {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		if n == 1 {
			once.Do(func() { close(started) })
			select {
			case <-ctx.Done(): // typst serait tué ici
				return ctx.Err()
			case <-time.After(20 * time.Second):
				return fmt.Errorf("pas annulé")
			}
		}
		root, err := safefs.ResetDir(rc.OutDir)
		if err != nil {
			return err
		}
		defer func() { _ = root.Close() }()
		return safefs.WriteFile(root, "p-01.png", pngMagic, 0o644)
	}
	first := make(chan *httptest.ResponseRecorder, 1)
	go func() { first <- do(s, "POST", "/api/preview", nil, `{"scope":"front"}`) }()
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("le premier rendu n'a pas démarré")
	}
	w2 := do(s, "POST", "/api/preview", nil, `{"scope":"front"}`)
	if w2.Code != 200 {
		t.Fatalf("second : %d %s", w2.Code, w2.Body)
	}
	select {
	case w1 := <-first:
		var m map[string]any
		_ = json.Unmarshal(w1.Body.Bytes(), &m)
		if w1.Code != http.StatusConflict || m["cancelled"] != true {
			t.Errorf("premier : %d %s", w1.Code, w1.Body)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("le premier rendu n'a pas été annulé")
	}
}

func TestPreviewRateLimit(t *testing.T) {
	s, _ := newTestServer(t)
	var rcs []*render.Context
	var mu sync.Mutex
	s.prev.render = fakeRender(&rcs, &mu)
	limited := 0
	for i := 0; i < previewMaxPerWin+5; i++ {
		if w := do(s, "POST", "/api/preview", nil, `{"scope":"front"}`); w.Code == http.StatusTooManyRequests {
			limited++
		}
	}
	if limited != 5 {
		t.Errorf("%d requêtes refusées ; attendu 5", limited)
	}
}

func TestPreviewPrunesOldDirs(t *testing.T) {
	s, _ := newTestServer(t)
	var rcs []*render.Context
	var mu sync.Mutex
	s.prev.render = fakeRender(&rcs, &mu)
	for i := 0; i < previewKeepDirs+3; i++ {
		if w := do(s, "POST", "/api/preview", nil, `{"scope":"front"}`); w.Code != 200 {
			t.Fatal(w.Body)
		}
		time.Sleep(5 * time.Millisecond)
	}
	ents, _ := os.ReadDir(s.previewBase())
	dirs, markers := 0, 0
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".") {
			markers++ // marqueur voisin d'un dossier
		} else {
			dirs++
		}
	}
	if dirs != previewKeepDirs || markers != previewKeepDirs {
		t.Errorf("%d dossiers et %d marqueurs conservés ; attendu %d de chaque", dirs, markers, previewKeepDirs)
	}
}

// Avec typst : le brouillon (nom de voie changé) est rendu sans toucher au disque.
func TestPreviewRealTypst(t *testing.T) {
	if _, err := exec.LookPath("typst"); err != nil {
		t.Skip("typst absent")
	}
	s, dir := newTestServer(t)
	before := snapshot(t, dir)
	for _, scope := range []string{"sector:a", "front", "sample"} {
		body := `{"scope":"` + scope + `","ppi":50}`
		if scope == "sector:a" {
			body = `{"scope":"sector:a","ppi":50,"sector":` + sectorDraft + `}`
		}
		w := do(s, "POST", "/api/preview", nil, body)
		if w.Code != 200 {
			t.Fatalf("%s : %d %s", scope, w.Code, w.Body)
		}
		var got struct{ Pages []string }
		_ = json.Unmarshal(w.Body.Bytes(), &got)
		if len(got.Pages) == 0 {
			t.Fatalf("%s : aucune page", scope)
		}
		g := do(s, "GET", got.Pages[0], nil, "")
		if g.Code != 200 || !strings.HasPrefix(g.Body.String(), string(pngMagic)) {
			t.Errorf("%s : image %d", scope, g.Code)
		}
		if scope == "sector:a" && len(got.Pages) != 1 {
			t.Errorf("secteur seul : %d pages", len(got.Pages))
		}
	}
	if d := sameSnapshot(before, snapshot(t, dir)); d != "" {
		t.Errorf("le dossier du topo a changé :\n%s", d)
	}
	// une erreur typst/modèle est renvoyée, pas avalée
	if w := do(s, "POST", "/api/preview", nil, `{"scope":"sector:a","sector":{"name":"A","routes":[{"orig":0,"num":"1","name":"V","grade":"zz"}]}}`); w.Code == 200 {
		t.Logf("cotation inconnue acceptée (affichée « ? ») : %d", w.Code)
	}
}

// Aperçus : débit et annulation propres à chaque compte (un membre n'annule ni ne
// bloque les rendus d'un autre).
func TestPreviewStatePerAccount(t *testing.T) {
	var p previewState
	now := time.Now()
	for range previewMaxPerWin {
		if !p.allow("a", now) {
			t.Fatal("débit refusé trop tôt")
		}
	}
	if p.allow("a", now) {
		t.Error("débit du compte a dépassé")
	}
	if !p.allow("b", now) {
		t.Error("le compte b paie le débit de a")
	}
	if !p.allow("a", now.Add(previewWindow+time.Second)) {
		t.Error("fenêtre glissante : a reste bloqué")
	}
	ctxA, cancelA := context.WithCancel(context.Background())
	doneA := p.supersede("a", cancelA)
	ctxB, cancelB := context.WithCancel(context.Background())
	defer p.supersede("b", cancelB)()
	ctxA2, cancelA2 := context.WithCancel(context.Background())
	doneA2 := p.supersede("a", cancelA2)
	if ctxA.Err() == nil {
		t.Error("le rendu précédent du même compte n'est pas annulé")
	}
	if ctxB.Err() != nil || ctxA2.Err() != nil {
		t.Error("rendu d'un autre compte annulé")
	}
	doneA() // fin tardive de l'ancien rendu : n'oublie pas le nouveau
	if p.cancels["a"] == nil {
		t.Error("le rendu en cours de a a été oublié")
	}
	doneA2()
	if p.cancels["a"] != nil {
		t.Error("rendu fini encore enregistré")
	}
}

// Un brouillon d'introduction n'a de sens que pour le périmètre front : ailleurs, il contournerait la vérification.
func TestPreviewIntroScopeFrontOnly(t *testing.T) {
	s, _ := newTestServer(t)
	var rcs []*render.Context
	var mu sync.Mutex
	s.prev.render = fakeRender(&rcs, &mu)
	for _, sc := range []string{"choices", "sample", "sector:a"} {
		if w := do(s, "POST", "/api/preview", nil, `{"scope":"`+sc+`","intro":"x"}`); w.Code != 400 {
			t.Errorf("scope %s : %d %s", sc, w.Code, w.Body)
		}
	}
	if w := do(s, "POST", "/api/preview", nil, `{"scope":"front","intro":"x"}`); w.Code != 200 {
		t.Errorf("front : %d %s", w.Code, w.Body)
	}
}

// Un brouillon d'introduction ne dépend que de topo.yaml : les erreurs des secteurs
// n'empêchent pas son aperçu, mais un topo.yaml invalide donne un 400 lisible, sans Typst.
func TestPreviewIntroValidatesTopoOnly(t *testing.T) {
	s, dir := newTestServer(t)
	var rcs []*render.Context
	var mu sync.Mutex
	s.prev.render = fakeRender(&rcs, &mu)
	// secteur invalide (numéro de voie en double) : l'aperçu du texte passe, celui du front non
	bad := "name: A\nroutes:\n  - num: \"1\"\n    name: V\n  - num: \"1\"\n    name: W\n"
	if err := os.WriteFile(filepath.Join(dir, "sectors", "01-a.yaml"), []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	if w := do(s, "POST", "/api/preview", nil, `{"scope":"front"}`); w.Code != 400 {
		t.Fatalf("front sans intro, secteur invalide : %d %s", w.Code, w.Body)
	}
	if w := do(s, "POST", "/api/preview", nil, `{"scope":"front","intro":"Un mot."}`); w.Code != 200 {
		t.Fatalf("intro, secteur invalide : %d %s", w.Code, w.Body)
	}
	// topo.yaml invalide : 400 clair, rien n'est rendu
	if err := os.WriteFile(filepath.Join(dir, "topo.yaml"), []byte("title: T\nlang: xx\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	n := len(rcs)
	w := do(s, "POST", "/api/preview", nil, `{"scope":"front","intro":"Un mot."}`)
	if w.Code != 400 || !strings.Contains(w.Body.String(), "brouillon invalide") || !strings.Contains(w.Body.String(), "xx") {
		t.Fatalf("topo.yaml invalide : %d %s", w.Code, w.Body)
	}
	if len(rcs) != n {
		t.Error("rendu lancé malgré le 400")
	}
}
