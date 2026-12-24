package editor

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/safefs"
)

// Fascicule des voies choisies sans publication : construit à la demande (POST /api/pdf {booklet}) dans le périmètre
// des fiches, servi par GET /api/booklet/{site} ; annoncé par /api/topo seulement pour un site qui en a un.
func TestBookletOnDemand(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	dir := t.TempDir()
	files := map[string]string{
		"topo.yaml":                 "format: 6\ntitle: T\npdf: { booklet: true }\n",
		"sites/a/site.yaml":         "name: Alpha\n",
		"sites/a/sectors/01-x.yaml": "name: X\nroutes:\n  - { num: \"1\", name: Belle, grade: 6a, choice: { draws: 2 } }\n",
		"sites/b/site.yaml":         "name: Beta\n",
		"sites/b/sectors/01-y.yaml": "name: Y\nroutes:\n  - { num: \"1\", name: Banale, grade: 5a }\n",
	}
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s, err := New(Options{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	s.setAllowedHosts("127.0.0.1:8080")
	s.setPreviewHosts("127.0.0.1:8081")
	var calls atomic.Int32
	var scope string
	s.renderPDF = func(_ context.Context, rc *render.Context) error {
		calls.Add(1)
		scope = rc.PDFScope
		root, err := safefs.ResetDir(rc.OutDir)
		if err != nil {
			return err
		}
		defer func() { _ = root.Close() }()
		return safefs.WriteFile(root, rc.Topo.FileBase()+".pdf", []byte("%PDF-1.7 fascicule"), 0o644)
	}
	if w := do(s, "GET", "/api/booklet/a", nil, ""); w.Code != 404 {
		t.Fatalf("avant : %d", w.Code)
	}
	var tj map[string]any
	getJSON(t, s, "/api/topo", 200, &tj)
	var got []string
	for _, x := range tj["sites"].([]any) {
		st := x.(map[string]any)
		if st["booklet"] == true {
			got = append(got, st["slug"].(string))
		}
	}
	if strings.Join(got, ",") != "a" {
		t.Errorf("sites avec fascicule : %v (%v)", got, tj["sites"])
	}
	post(t, s, "/api/pdf", `{"booklet":"b"}`, 400) // aucune voie choisie
	post(t, s, "/api/pdf", `{"booklet":"nul"}`, 400)
	m := post(t, s, "/api/pdf", `{"booklet":"a"}`, 200)
	if u, _ := m["url"].(string); !strings.HasPrefix(u, "/api/booklet/a?v=") || calls.Load() != 1 || scope != "choices" {
		t.Fatalf("réponse %v, appels %d, périmètre %q", m, calls.Load(), scope)
	}
	w := do(s, "GET", "/api/booklet/a", nil, "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(w.Body.String(), "%PDF") ||
		!strings.Contains(w.Header().Get("Content-Disposition"), "-voies-choisies.pdf") {
		t.Fatalf("service : %d %v %s", w.Code, w.Header(), w.Body)
	}
}

// Export du site (sans publication) avec le PDF : le fascicule de chaque site qui en a est joint, dans chaque
// langue sous son vrai nom (« …-selected-routes.en.pdf », la langue une seule fois), et un site « choix-<x> » ne
// partage ni dossier de rendu ni miniature avec le fascicule du site « <x> ».
func TestBuildSiteBooklets(t *testing.T) {
	if !typstAvailable() {
		t.Skip("typst introuvable")
	}
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	dir := t.TempDir()
	sector := "name: X\nroutes:\n  - { num: \"1\", name: Belle, grade: 6a, choice: { draws: 2 } }\n"
	files := map[string]string{
		"topo.yaml":                         "format: 6\ntitle: T\nlangs: [en]\npdf: { booklet: true }\n",
		"sites/foo/site.yaml":               "name: Foo\n",
		"sites/foo/sectors/01-x.yaml":       sector,
		"sites/choix-foo/site.yaml":         "name: Choix\n",
		"sites/choix-foo/sectors/01-x.yaml": sector,
	}
	for name, body := range files {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	out, cleanup, err := BuildSite(context.Background(), BuildOptions{Dir: dir, PDF: true, TmpDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanup()
	var pdfs, covers []string
	_ = filepath.WalkDir(out, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			rel, _ := filepath.Rel(out, p)
			switch {
			case strings.HasSuffix(rel, ".pdf"):
				pdfs = append(pdfs, filepath.ToSlash(rel))
			case strings.Contains(rel, "pdf-couverture"):
				covers = append(covers, filepath.ToSlash(rel))
			}
		}
		return nil
	})
	all := strings.Join(pdfs, " ")
	for _, want := range []string{"foo/t-foo-voies-choisies.pdf", "foo/t-foo-selected-routes.en.pdf", "choix-foo/t-choix-foo-voies-choisies.pdf", "choix-foo/t-choix-foo-selected-routes.en.pdf"} {
		if !slices.Contains(pdfs, want) {
			t.Errorf("manque %s dans %s", want, all)
		}
	}
	if strings.Contains(all, ".en.en.") {
		t.Errorf("langue doublée : %s", all)
	}
	if len(covers) < 8 { // topo + 2 sites + 2 fascicules, dans 2 langues, moins les doublons : au moins 8 (aucune écrasée)
		t.Errorf("miniatures : %v", covers)
	}
}
