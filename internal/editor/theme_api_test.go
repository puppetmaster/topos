package editor

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/imgproc"
	"github.com/puppetmaster/topos/internal/model"
	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/render/site"
	"github.com/puppetmaster/topos/internal/theme"
)

func getTheme(t *testing.T, s *Server) map[string]any {
	t.Helper()
	w := do(s, "GET", "/api/theme", nil, "")
	if w.Code != 200 {
		t.Fatalf("GET /api/theme : %d %s", w.Code, w.Body)
	}
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func themeBody(m map[string]any, overrides string) string {
	return `{"mode":"` + m["mode"].(string) + `","topo_mtime":"` + m["topo_mtime"].(string) + `","theme_mtime":"` + m["theme_mtime"].(string) +
		`","overrides":` + overrides + `}`
}

func writeTopoYAML(t *testing.T, s *Server, dir, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "topo.yaml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	s.invalidateLoad()
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestThemeGetEffectiveDefault(t *testing.T) {
	s, _ := newTestServer(t)
	m := getTheme(t, s)
	if m["mode"] != "embedded" || m["theme_mtime"] != "0" {
		t.Fatalf("mode : %v", m)
	}
	eff := m["effective"].(map[string]any)
	if eff["fonts"].(map[string]any)["title"] != "Kalam" {
		t.Errorf("effective : %v", eff)
	}
	bands := m["bands"].([]any)
	if len(bands) < 2 || bands[len(bands)-1].(map[string]any)["key"] != "?" || bands[0].(map[string]any)["sample"] == "" {
		t.Errorf("bandes : %v", bands)
	}
	fams := m["fonts"].([]any)
	var names []string
	for _, f := range fams {
		names = append(names, f.(map[string]any)["family"].(string))
	}
	if strings.Join(names, ",") != "Kalam,Open Sans" {
		t.Errorf("familles : %v", names)
	}
	// les polices sont servies
	w := do(s, "GET", "/api/theme/font/Kalam-Bold.ttf", nil, "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "font/ttf" || w.Body.Len() < 1000 {
		t.Errorf("police : %d %s", w.Code, w.Header().Get("Content-Type"))
	}
	if w := do(s, "GET", "/api/theme/font/Kalam-Bold.ttf", map[string]string{"If-None-Match": w.Header().Get("ETag")}, ""); w.Code != 304 {
		t.Errorf("police déjà reçue renvoyée en entier : %d", w.Code)
	}
	for _, bad := range []string{"/api/theme/font/nope.ttf", "/api/theme/font/..%2Ftheme.yaml", "/api/theme/font/theme.yaml"} {
		if w := do(s, "GET", bad, nil, ""); w.Code != 404 {
			t.Errorf("%s : %d", bad, w.Code)
		}
	}
}

func TestThemeCreateLocalFromEmbedded(t *testing.T) {
	s, dir := newTestServer(t)
	writeTopoYAML(t, s, dir, "# topo\ntitle: T   # titre\ntheme: default   # thème\nlang: fr\n")
	m := getTheme(t, s)
	body := themeBody(m, `{"colors":{"text":"#112233"},"bands":{"6":{"bg":"#AB0000","text":""}},"text":{"grade":1.5},"fonts":{"title":"Open Sans"}}`)
	w := do(s, "POST", "/api/theme", nil, body)
	if w.Code != 200 {
		t.Fatalf("POST : %d %s", w.Code, w.Body)
	}
	th := readFile(t, filepath.Join(dir, "theme", "theme.yaml"))
	for _, want := range []string{"Thème local", "text: \"#112233\"", "\"6\": \"#ab0000\"", "grade: 1.5", "title: Open Sans"} {
		if !strings.Contains(th, want) {
			t.Errorf("theme.yaml : manque %q\n%s", want, th)
		}
	}
	if strings.Contains(th, "muted") || strings.Contains(th, "\"5\"") {
		t.Errorf("theme.yaml ne doit contenir que les surcharges :\n%s", th)
	}
	ty := readFile(t, filepath.Join(dir, "topo.yaml"))
	for _, want := range []string{"# topo", "# titre", "# thème", "theme: theme", "lang: fr"} {
		if !strings.Contains(ty, want) {
			t.Errorf("topo.yaml : manque %q\n%s", want, ty)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "topo.yaml.bak")); err != nil {
		t.Errorf(".bak : %v", err)
	}
	var got map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if got["mode"] != "local" || got["dir"] != "theme" || got["theme_mtime"] == "0" {
		t.Errorf("état après écriture : %v", got)
	}
	eff := got["effective"].(map[string]any)
	if eff["colors"].(map[string]any)["text"] != "#112233" || eff["bands"].(map[string]any)["6"].(map[string]any)["bg"] != "#ab0000" {
		t.Errorf("effective : %v", eff)
	}
	if ov := got["overridden"].(map[string]any); len(ov["bands"].([]any)) != 1 || len(ov["colors"].([]any)) != 1 {
		t.Errorf("overridden : %v", ov)
	}
	// le site se construit avec le nouveau thème
	if _, th2, err := s.loadTopo(); err != nil || th2.Colors.Text != "#112233" {
		t.Errorf("thème rechargé : %v", err)
	}
}

func TestThemeEmbeddedNoValuesWritesNothing(t *testing.T) {
	s, dir := newTestServer(t)
	m := getTheme(t, s)
	w := do(s, "POST", "/api/theme", nil, themeBody(m, `{"colors":{"text":null},"bands":{"6":null}}`))
	if w.Code != 200 {
		t.Fatalf("POST : %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(dir, "theme")); err == nil {
		t.Error("aucun dossier theme/ ne doit être créé sans valeur")
	}
	if ty := readFile(t, filepath.Join(dir, "topo.yaml")); strings.Contains(ty, "theme:") {
		t.Errorf("topo.yaml modifié :\n%s", ty)
	}
}

func TestThemeEmbeddedConflict(t *testing.T) {
	s, dir := newTestServer(t)
	m := getTheme(t, s)
	// topo.yaml change après la lecture de la page
	writeTopoYAML(t, s, dir, "title: T2\n")
	st, _ := os.Stat(filepath.Join(dir, "topo.yaml"))
	_ = os.Chtimes(filepath.Join(dir, "topo.yaml"), st.ModTime().Add(5e9), st.ModTime().Add(5e9))
	w := do(s, "POST", "/api/theme", nil, themeBody(m, `{"colors":{"text":"#112233"}}`))
	if w.Code != 409 {
		t.Fatalf("attendu 409, reçu %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(dir, "theme")); err == nil {
		t.Error("theme/ ne doit pas être créé en cas de conflit")
	}
	if w := do(s, "POST", "/api/theme", nil, `{"mode":"embedded","topo_mtime":"0","theme_mtime":"0","overrides":{"colors":{"text":"#112233"}}}`); w.Code != 400 {
		t.Errorf("topo_mtime manquant : %d", w.Code)
	}
}

const localThemeYAML = `# mon thème
name: mien
fonts:
  title: Kalam   # titre
colors:
  # fond de page
  background: "#fafafa"
  bands:
    "6": { bg: "#0055d4", text: "#ffffff" }   # bleu
    "7": "#ff6600"
text:
  grade: 1.2
`

func localThemeServer(t *testing.T) (*Server, string) {
	s, dir := newTestServer(t)
	if err := os.MkdirAll(filepath.Join(dir, "look"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "look", "theme.yaml"), []byte(localThemeYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	writeTopoYAML(t, s, dir, "title: T\ntheme: look\n")
	return s, dir
}

func TestThemeEditLocalInPlace(t *testing.T) {
	s, dir := localThemeServer(t)
	m := getTheme(t, s)
	if m["mode"] != "local" || m["dir"] != "look" {
		t.Fatalf("état : %v", m)
	}
	if ov := m["overridden"].(map[string]any); len(ov["bands"].([]any)) != 2 || len(ov["text"].([]any)) != 1 {
		t.Errorf("overridden : %v", ov)
	}
	body := themeBody(m, `{"colors":{"background":null,"accent":"#00ff00"},"bands":{"7":null,"6":{"bg":"#0055d4","text":""},"5":{"bg":"#123456","text":"#fefefe"}},"text":{"grade":null,"badge":0.8}}`)
	w := do(s, "POST", "/api/theme", nil, body)
	if w.Code != 200 {
		t.Fatalf("POST : %d %s", w.Code, w.Body)
	}
	got := readFile(t, filepath.Join(dir, "look", "theme.yaml"))
	for _, want := range []string{"# mon thème", "name: mien", "title: Kalam # titre", "accent: \"#00ff00\"", "\"6\": \"#0055d4\"", "\"5\": {bg: \"#123456\", text: \"#fefefe\"}", "badge: 0.8"} {
		if !strings.Contains(got, want) {
			t.Errorf("manque %q\n%s", want, got)
		}
	}
	for _, gone := range []string{"background", "\"7\"", "grade:", "fond de page"} {
		if strings.Contains(got, gone) {
			t.Errorf("%q devrait être retiré\n%s", gone, got)
		}
	}
	if strings.Index(got, "\"5\"") > strings.Index(got, "\"6\"") {
		t.Errorf("les bandes doivent rester dans l'ordre :\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "look", "theme.yaml.bak")); err != nil {
		t.Errorf(".bak : %v", err)
	}
	if ty := readFile(t, filepath.Join(dir, "topo.yaml")); ty != "title: T\ntheme: look\n" {
		t.Errorf("topo.yaml ne doit pas changer :\n%s", ty)
	}
	// conflit : theme_mtime périmé
	w = do(s, "POST", "/api/theme", nil, body)
	if w.Code != 409 {
		t.Errorf("attendu 409, reçu %d %s", w.Code, w.Body)
	}
}

func TestThemeValidation(t *testing.T) {
	s, dir := newTestServer(t)
	m := getTheme(t, s)
	for name, ov := range map[string]string{
		"couleur":          `{"colors":{"text":"red"}}`,
		"couleur inconnue": `{"colors":{"bordure":"#112233"}}`,
		"fond de bande":    `{"bands":{"6":{"bg":"nope","text":""}}}`,
		"texte de bande":   `{"bands":{"6":{"bg":"#112233","text":"#12"}}}`,
		"nom de bande":     `{"bands":{"6 ; x":{"bg":"#112233","text":""}}}`,
		"échelle haute":    `{"text":{"grade":5}}`,
		"échelle basse":    `{"text":{"name":0.1}}`,
		"échelle zéro":     `{"text":{"badge":0}}`,
		"clé de taille":    `{"text":{"autre":1}}`,
		"police":           `{"fonts":{"title":"Comic Sans"}}`,
		"police css":       `{"fonts":{"body":"x\"};}"}}`,
		"clé de police":    `{"fonts":{"mono":"Kalam"}}`,
	} {
		w := do(s, "POST", "/api/theme", nil, themeBody(m, ov))
		if w.Code != 400 {
			t.Errorf("%s : attendu 400, reçu %d %s", name, w.Code, w.Body)
		}
	}
	if w := do(s, "POST", "/api/theme", nil, themeBody(m, `{"inconnu":{}}`)); w.Code != 400 {
		t.Errorf("clé inconnue : %d", w.Code)
	}
	if _, err := os.Stat(filepath.Join(dir, "theme")); err == nil {
		t.Error("une requête refusée ne doit rien écrire")
	}
}

func TestThemeExternalReadOnly(t *testing.T) {
	s, dir := newTestServer(t)
	ext := filepath.Join(filepath.Dir(dir), "extheme")
	if err := os.MkdirAll(ext, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ext, "theme.yaml"), []byte("name: ext\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	s.opts.AllowExternalTheme = true
	writeTopoYAML(t, s, dir, "title: T\ntheme: ../extheme\n")
	m := getTheme(t, s)
	if m["mode"] != "external" || m["reason"] == "" {
		t.Fatalf("état : %v", m)
	}
	w := do(s, "POST", "/api/theme", nil, themeBody(m, `{"colors":{"text":"#112233"}}`))
	if w.Code != 400 || !strings.Contains(w.Body.String(), "lecture seule") {
		t.Errorf("attendu 400 lecture seule, reçu %d %s", w.Code, w.Body)
	}
	if b := readFile(t, filepath.Join(ext, "theme.yaml")); b != "name: ext\n" {
		t.Errorf("le thème externe a été modifié : %q", b)
	}
	// un mode périmé côté page est un conflit
	if w := do(s, "POST", "/api/theme", nil, strings.Replace(themeBody(m, `{}`), "external", "local", 1)); w.Code != 409 {
		t.Errorf("mode périmé : %d", w.Code)
	}
}

func TestThemePathSafety(t *testing.T) {
	t.Run("theme.yaml lien symbolique", func(t *testing.T) {
		s, dir := localThemeServer(t)
		outside := filepath.Join(filepath.Dir(dir), "outside-theme.yaml")
		if err := os.WriteFile(outside, []byte("name: dehors\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, "look", "theme.yaml")
		_ = os.Remove(p)
		if err := os.Symlink(outside, p); err != nil {
			t.Skip(err)
		}
		s.invalidateLoad()
		m := getTheme(t, s)
		if m["mode"] != "external" {
			t.Fatalf("un theme.yaml lien doit être en lecture seule : %v", m)
		}
		if w := do(s, "POST", "/api/theme", nil, themeBody(m, `{"colors":{"text":"#112233"}}`)); w.Code != 400 {
			t.Errorf("attendu 400, reçu %d %s", w.Code, w.Body)
		}
		// même avec un client qui croit à un thème local : jamais d'écriture dans la cible
		w := do(s, "POST", "/api/theme", nil, `{"mode":"local","topo_mtime":"0","theme_mtime":"1","overrides":{"colors":{"text":"#112233"}}}`)
		if w.Code == 200 {
			t.Errorf("écriture acceptée : %s", w.Body)
		}
		if b := readFile(t, outside); b != "name: dehors\n" {
			t.Errorf("la cible du lien a été modifiée : %q", b)
		}
	})
	t.Run("dossier theme lien sortant, thème embarqué", func(t *testing.T) {
		s, dir := newTestServer(t)
		outside := filepath.Join(filepath.Dir(dir), "outside-dir")
		if err := os.MkdirAll(outside, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(dir, "theme")); err != nil {
			t.Skip(err)
		}
		m := getTheme(t, s)
		w := do(s, "POST", "/api/theme", nil, themeBody(m, `{"colors":{"text":"#112233"}}`))
		if w.Code != 400 {
			t.Errorf("attendu 400, reçu %d %s", w.Code, w.Body)
		}
		if ents, _ := os.ReadDir(outside); len(ents) != 0 {
			t.Errorf("écriture hors du topo : %v", ents)
		}
		if ty := readFile(t, filepath.Join(dir, "topo.yaml")); strings.Contains(ty, "theme:") {
			t.Errorf("topo.yaml modifié :\n%s", ty)
		}
	})
	t.Run("dossier du thème lien sortant déclaré", func(t *testing.T) {
		s, dir := newTestServer(t)
		outside := filepath.Join(filepath.Dir(dir), "outside-dir2")
		if err := os.MkdirAll(outside, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(outside, "theme.yaml"), []byte("name: x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(dir, "look")); err != nil {
			t.Skip(err)
		}
		writeTopoYAML(t, s, dir, "title: T\ntheme: look\n")
		// le chargement du thème est lui-même refusé (hors du topo) : rien n'est écrit
		w := do(s, "POST", "/api/theme", nil, `{"mode":"local","topo_mtime":"0","theme_mtime":"1","overrides":{"colors":{"text":"#112233"}}}`)
		if w.Code == 200 {
			t.Errorf("écriture acceptée : %s", w.Body)
		}
		if b := readFile(t, filepath.Join(outside, "theme.yaml")); b != "name: x\n" {
			t.Errorf("fichier hors du topo modifié : %q", b)
		}
	})
	t.Run("theme/theme.yaml déjà présent sans être déclaré", func(t *testing.T) {
		s, dir := newTestServer(t)
		if err := os.MkdirAll(filepath.Join(dir, "theme"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "theme", "theme.yaml"), []byte("name: a\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		m := getTheme(t, s)
		if w := do(s, "POST", "/api/theme", nil, themeBody(m, `{"colors":{"text":"#112233"}}`)); w.Code != 400 {
			t.Errorf("attendu 400, reçu %d %s", w.Code, w.Body)
		}
		if b := readFile(t, filepath.Join(dir, "theme", "theme.yaml")); b != "name: a\n" {
			t.Errorf("fichier écrasé : %q", b)
		}
	})
}

func TestThemeCrossOriginRejected(t *testing.T) {
	s, dir := newTestServer(t)
	m := getTheme(t, s)
	body := themeBody(m, `{"colors":{"text":"#112233"}}`)
	for name, h := range map[string]map[string]string{
		"origine étrangère": {"Origin": "http://evil.example"},
		"aperçu":            {"Origin": "http://127.0.0.1:8081"},
		"sans origine":      {"Origin": ""},
		"texte brut":        {"Content-Type": "text/plain"},
	} {
		w := do(s, "POST", "/api/theme", h, body)
		if w.Code != 403 && w.Code != 415 {
			t.Errorf("%s : attendu 403/415, reçu %d", name, w.Code)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "theme")); err == nil {
		t.Error("une requête refusée a écrit")
	}
}

// Après l'enregistrement, le site (variables CSS) et le PDF (data.json) portent les
// nouvelles couleurs et tailles ; l'éditeur de secteur les voit aussi.
func TestThemeSavedValuesReachRenderers(t *testing.T) {
	s, dir := newTestServer(t)
	m := getTheme(t, s)
	w := do(s, "POST", "/api/theme", nil, themeBody(m, `{"colors":{"text":"#102030","accent":"#aa11bb"},"bands":{"6":{"bg":"#0a0b0c","text":"#fafbfc"},"?":{"bg":"#444444","text":""}},"text":{"grade":1.7,"name":0.6,"badge":2}}`))
	if w.Code != 200 {
		t.Fatalf("POST : %d %s", w.Code, w.Body)
	}
	topo, err := model.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	th, err := theme.Load(topo.Dir, topo.Theme, false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = th.Close() }()
	cache := &imgproc.Cache{Dir: filepath.Join(t.TempDir(), "cache")}
	defer func() { _ = cache.Close() }()
	out := filepath.Join(t.TempDir(), "site")
	rc := &render.Context{Topo: topo, Theme: th, OutDir: out, Cache: cache, Logf: func(string, ...any) {}}
	if err := (site.Renderer{}).Render(context.Background(), rc); err != nil {
		t.Fatal(err)
	}
	css := readFile(t, filepath.Join(out, "assets", "theme.css"))
	for _, want := range []string{"--band-6:#0a0b0c", "--band-6-text:#fafbfc", "--accent:#aa11bb", "--band-unknown:#444444", "--band-unknown-text:#ffffff"} {
		if !strings.Contains(css, want) {
			t.Errorf("theme.css : manque %q\n%s", want, css)
		}
	}
	data, err := pdf.BuildData(&render.Context{Topo: topo, Theme: th, OutDir: t.TempDir(), Cache: cache, Logf: func(string, ...any) {}})
	if err != nil {
		t.Fatal(err)
	}
	if data.Colors["text"] != "#102030" || data.Colors["accent"] != "#aa11bb" {
		t.Errorf("pdf colors : %v", data.Colors)
	}
	found := false
	for _, b := range data.Bands {
		if b.Key == "6" {
			found = b.Color == "#0a0b0c" && b.Text == "#fafbfc"
		}
	}
	if !found {
		t.Errorf("pdf bands : %v", data.Bands)
	}
	if th.Text.Grade != 1.7 || th.Text.Name != 0.6 || th.Text.Badge != 2 {
		t.Errorf("tailles : %+v", th.Text)
	}
	if sc := render.PhotoScales(th, &model.Photo{}); sc.Grade != 1.7 || sc.Name != 0.6 || sc.Badge != 2 {
		t.Errorf("PhotoScales : %+v", sc)
	}
	// le cache de tailles du serveur (utilisé par /api/smooth) suit le thème
	if tx, err := s.themeText(); err != nil || tx.Grade != 1.7 {
		t.Errorf("themeText : %+v %v", tx, err)
	}
}

func TestThemeBelayDefaultAPI(t *testing.T) {
	s, dir := newTestServer(t)
	m := getTheme(t, s)
	if got := m["effective"].(map[string]any)["belay"].(map[string]any)["default"]; got != "relais" {
		t.Fatalf("défaut : %v", got)
	}
	if ch := m["belays"].([]any); len(ch) != 9 || ch[1].(map[string]any)["id"] != "moulinette" || ch[3].(map[string]any)["label"] != "Relais chaîné" {
		t.Errorf("choix : %v", ch)
	}
	// inconnu : refusé, rien n'est écrit
	if w := do(s, "POST", "/api/theme", nil, themeBody(m, `{"belay":{"default":"lune"}}`)); w.Code != 400 {
		t.Errorf("type inconnu : %d %s", w.Code, w.Body)
	}
	if w := do(s, "POST", "/api/theme", nil, themeBody(m, `{"belay":{"autre":"rappel"}}`)); w.Code != 400 {
		t.Errorf("clé inconnue : %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(dir, "theme")); err == nil {
		t.Fatal("thème écrit par une requête refusée")
	}
	if w := do(s, "POST", "/api/theme", nil, themeBody(m, `{"belay":{"default":"rappel"}}`)); w.Code != 200 {
		t.Fatalf("POST : %d %s", w.Code, w.Body)
	}
	if y := readFile(t, filepath.Join(dir, "theme", "theme.yaml")); !strings.Contains(y, "belay:") || !strings.Contains(y, "default: rappel") {
		t.Errorf("theme.yaml :\n%s", y)
	}
	m = getTheme(t, s)
	if m["effective"].(map[string]any)["belay"].(map[string]any)["default"] != "rappel" || m["overridden"].(map[string]any)["belay"].([]any)[0] != "default" {
		t.Errorf("relecture : %v", m)
	}
	// retour au défaut : surcharge retirée
	if w := do(s, "POST", "/api/theme", nil, themeBody(m, `{"belay":{"default":null}}`)); w.Code != 200 {
		t.Fatalf("retrait : %d %s", w.Code, w.Body)
	}
	if y := readFile(t, filepath.Join(dir, "theme", "theme.yaml")); strings.Contains(y, "belay") {
		t.Errorf("surcharge non retirée :\n%s", y)
	}
}

// Étiquettes L1, L2… des grandes voies (page Apparence) : affichées par défaut sans rien écrire ;
// « masquées » écrit pitches.labels: false dans le thème du topo ; le retour au défaut retire la clé.
func TestThemePitchLabelsAPI(t *testing.T) {
	s, dir := newTestServer(t)
	labels := func(m map[string]any, part string) bool {
		return m[part].(map[string]any)["pitches"].(map[string]any)["labels"].(bool)
	}
	m := getTheme(t, s)
	if !labels(m, "effective") || !labels(m, "defaults") {
		t.Fatalf("défaut : %v", m["effective"])
	}
	// valeur inconnue ou de mauvais type : refusée, rien n'est écrit
	for _, ov := range []string{`{"pitches":{"autre":true}}`, `{"pitches":{"labels":"non"}}`} {
		if w := do(s, "POST", "/api/theme", nil, themeBody(m, ov)); w.Code != 400 {
			t.Errorf("%s : %d %s", ov, w.Code, w.Body)
		}
	}
	// « affichées » (le défaut) alors qu'aucune surcharge n'existe : rien n'est écrit
	if w := do(s, "POST", "/api/theme", nil, themeBody(m, `{"pitches":{"labels":null}}`)); w.Code != 200 {
		t.Fatalf("défaut : %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(dir, "theme")); err == nil {
		t.Fatal("thème écrit pour la valeur par défaut")
	}
	// masquées : écrit dans le thème local du topo
	if w := do(s, "POST", "/api/theme", nil, themeBody(m, `{"pitches":{"labels":false}}`)); w.Code != 200 {
		t.Fatalf("POST : %d %s", w.Code, w.Body)
	}
	y := readFile(t, filepath.Join(dir, "theme", "theme.yaml"))
	if !strings.Contains(y, "pitches:") || !strings.Contains(y, "labels: false") {
		t.Errorf("theme.yaml :\n%s", y)
	}
	if !strings.Contains(readFile(t, filepath.Join(dir, "topo.yaml")), "theme: theme") {
		t.Error("topo.yaml ne désigne pas le thème local")
	}
	m = getTheme(t, s)
	if labels(m, "effective") || !labels(m, "defaults") || m["overridden"].(map[string]any)["pitches"].([]any)[0] != "labels" {
		t.Errorf("relecture : %v", m)
	}
	th, err := theme.Load(dir, "theme", false)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = th.Close() }()
	if th.PitchLabels() {
		t.Error("le thème chargé affiche encore les étiquettes")
	}
	// aperçu : la surcharge est appliquée en mémoire, sans écriture
	if d, err := theme.Draft(dir, "theme", false, model.ThemeOverrides{Pitches: map[string]*bool{"labels": ptr(true)}}); err != nil || !d.PitchLabels() {
		t.Errorf("Draft : %v", err)
	} else {
		_ = d.Close()
	}
	// de nouveau affichées : la surcharge est retirée, et la section vide avec elle
	if w := do(s, "POST", "/api/theme", nil, themeBody(m, `{"pitches":{"labels":null}}`)); w.Code != 200 {
		t.Fatalf("retrait : %d %s", w.Code, w.Body)
	}
	if y := readFile(t, filepath.Join(dir, "theme", "theme.yaml")); strings.Contains(y, "pitches") || strings.Contains(y, "labels") {
		t.Errorf("surcharge non retirée :\n%s", y)
	}
	if m = getTheme(t, s); !labels(m, "effective") || len(m["overridden"].(map[string]any)["pitches"].([]any)) != 0 {
		t.Errorf("relecture finale : %v", m)
	}
}

func ptr[T any](v T) *T { return &v }

// Style du PDF : la page Apparence propose les variantes ; choisir une base l'écrit dans le
// thème local (créé au besoin), les valeurs d'origine deviennent celles de la base ; les
// réglages pdf s'écrivent comme les autres surcharges, valeurs hors bornes refusées.
func TestThemePDFStyleAndBase(t *testing.T) {
	s, dir := newTestServer(t)
	m := getTheme(t, s)
	if m["base"] != "" || len(m["variants"].([]any)) < 3 || m["effective"].(map[string]any)["pdf"].(map[string]any)["titles"] != "plain" {
		t.Fatalf("état initial : base %v variantes %v", m["base"], m["variants"])
	}
	if w := do(s, "POST", "/api/theme", nil, themeBody(m, `{"base":"compact","pdf":{"margin":10}}`)); w.Code != 200 {
		t.Fatalf("POST : %d %s", w.Code, w.Body)
	}
	th := readFile(t, filepath.Join(dir, "theme", "theme.yaml"))
	if !strings.Contains(th, "base: compact") || !strings.Contains(th, "margin: 10.0") || strings.Index(th, "base:") > strings.Index(th, "pdf:") {
		t.Errorf("theme.yaml :\n%s", th)
	}
	m = getTheme(t, s)
	eff, def := m["effective"].(map[string]any)["pdf"].(map[string]any), m["defaults"].(map[string]any)["pdf"].(map[string]any)
	if m["base"] != "compact" || eff["titles"] != "band" || eff["margin"] != 10.0 || def["margin"] != 8.0 || def["scale"] != 0.88 {
		t.Errorf("après : base %v effectif %v origine %v", m["base"], eff, def)
	}
	before := readFile(t, filepath.Join(dir, "theme", "theme.yaml"))
	for _, bad := range []string{`{"base":"nope"}`, `{"pdf":{"scale":3}}`, `{"pdf":{"titles":"wavy"}}`, `{"pdf":{"margin":"large"}}`, `{"pdf":{"zoom":1}}`} {
		if w := do(s, "POST", "/api/theme", nil, themeBody(getTheme(t, s), bad)); w.Code != 400 {
			t.Errorf("%s : %d %s", bad, w.Code, w.Body)
		}
	}
	if readFile(t, filepath.Join(dir, "theme", "theme.yaml")) != before {
		t.Error("theme.yaml modifié malgré les refus")
	}
	// 1955 : un nom qui se lit aussi comme un nombre
	if w := do(s, "POST", "/api/theme", nil, themeBody(getTheme(t, s), `{"base":"1955"}`)); w.Code != 200 {
		t.Fatalf("base 1955 : %d %s", w.Code, w.Body)
	}
	if m := getTheme(t, s); m["base"] != "1955" || m["effective"].(map[string]any)["pdf"].(map[string]any)["titles"] != "frame" {
		t.Errorf("base 1955 : %v %v", m["base"], m["effective"])
	}
	// retour au style classique : la clé base disparaît
	if w := do(s, "POST", "/api/theme", nil, themeBody(getTheme(t, s), `{"base":""}`)); w.Code != 200 {
		t.Fatalf("POST : %d %s", w.Code, w.Body)
	}
	if th := readFile(t, filepath.Join(dir, "theme", "theme.yaml")); strings.Contains(th, "base:") {
		t.Errorf("base non retirée :\n%s", th)
	}
}

// Rotation automatique décochée : pdf.portrait vide est écrit « [] » (le défaut la met en marche) ; recochée (null,
// le défaut) : clé retirée.
func TestThemePortraitOff(t *testing.T) {
	s, dir := localThemeServer(t)
	m := getTheme(t, s)
	w := do(s, "POST", "/api/theme", nil, themeBody(m, `{"pdf":{"portrait":[]}}`))
	if w.Code != 200 {
		t.Fatalf("POST : %d %s", w.Code, w.Body)
	}
	if got := readFile(t, filepath.Join(dir, "look", "theme.yaml")); !strings.Contains(got, "portrait: []") {
		t.Fatalf("portrait: [] attendu :\n%s", got)
	}
	m = getTheme(t, s)
	w = do(s, "POST", "/api/theme", nil, themeBody(m, `{"pdf":{"portrait":null}}`))
	if w.Code != 200 {
		t.Fatalf("POST : %d %s", w.Code, w.Body)
	}
	if got := readFile(t, filepath.Join(dir, "look", "theme.yaml")); strings.Contains(got, "portrait") {
		t.Errorf("portrait devrait être retiré :\n%s", got)
	}
}
