package editor

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/puppetmaster/topos/internal/render"
	"github.com/puppetmaster/topos/internal/render/pdf"
	"github.com/puppetmaster/topos/internal/safefs"
)

func TestPrintReqOpts(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	p, err := printReq{}.printOpts()
	if err != nil || p.Bleed != render.PrintBleed || p.Binding != render.PrintBinding || p.Paper != render.PrintPaper || p.Spine != 0 || p.PDFX {
		t.Errorf("défauts : %+v (%v)", p, err)
	}
	p, err = printReq{Bleed: f(0), Binding: f(6), Spine: 8.4, Paper: 0.12, PDFX: true}.printOpts()
	if err != nil || p.Bleed != 0 || p.Binding != 6 || p.Spine != 8.4 || p.Paper != 0.12 || !p.PDFX {
		t.Errorf("donnés : %+v (%v)", p, err)
	}
	for _, q := range []printReq{{Bleed: f(-1)}, {Bleed: f(11)}, {Binding: f(21)}, {Spine: -1}, {Spine: 101}, {Paper: 0.01}, {Paper: 2}} {
		if _, err := q.printOpts(); err == nil {
			t.Errorf("%+v accepté", q)
		}
	}
}

// Imprimé depuis l'éditeur : réglages transmis au moteur, archive zip des fichiers (récapitulatif compris)
// téléchargée ensuite ; rien n'est écrit dans le dossier du topo.
func TestPrintBuildAndDownload(t *testing.T) {
	if !typstAvailable() {
		t.Skip("typst introuvable")
	}
	s, dir := newTestServer(t)
	var got *render.Print
	s.renderPDF = func(_ context.Context, rc *render.Context) error {
		got = rc.Print
		root, err := safefs.ResetDir(rc.OutDir)
		if err != nil {
			return err
		}
		defer func() { _ = root.Close() }()
		slug := rc.Topo.Slug
		for name, body := range map[string]string{
			slug + pdf.PrintInterior: "%PDF intérieur", slug + pdf.PrintCover: "%PDF couverture",
			slug + pdf.PrintSpecs: pdf.PrintSpecText("a4", "landscape", 42, 0, rc.Print, ""),
		} {
			if err := safefs.WriteFile(root, name, []byte(body), 0o644); err != nil {
				return err
			}
		}
		return nil
	}
	// rien de préparé : rien à télécharger
	if w := do(s, "GET", "/api/print.zip", nil, ""); w.Code != 404 {
		t.Fatalf("avant : %d", w.Code)
	}
	post(t, s, "/api/print", `{"spine": 120}`, 400)
	m := post(t, s, "/api/print", `{"spine": 0, "paper": 0.1}`, 200)
	if got == nil || got.Bleed != render.PrintBleed || got.Paper != 0.1 {
		t.Fatalf("réglages transmis : %+v", got)
	}
	if m["pages"] != float64(42) || m["spine"] != 2.1 || !strings.HasPrefix(m["url"].(string), "/api/print.zip?v=") {
		t.Fatalf("réponse : %v", m)
	}
	w := do(s, "GET", m["url"].(string), nil, "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/zip" || !strings.Contains(w.Header().Get("Content-Disposition"), "attachment") {
		t.Fatalf("téléchargement : %d %v", w.Code, w.Header())
	}
	zr, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
		if strings.HasSuffix(f.Name, "-interieur.pdf") {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			_ = rc.Close()
			if string(b) != "%PDF intérieur" {
				t.Errorf("contenu : %q", b)
			}
		}
	}
	if len(names) != 3 || !strings.HasSuffix(names[2], "-impression.txt") || !strings.Contains(names[0], "-imprimerie/") {
		t.Errorf("archive : %v", names)
	}
	// le dossier du topo est intact
	if _, err := os.Stat(filepath.Join(dir, "build")); err == nil {
		t.Error("build/ écrit dans le topo")
	}
	// PDF/X-4 sans Ghostscript : refusé clairement
	if !ghostscriptAvailable() {
		post(t, s, "/api/print", `{"pdfx": true}`, 501)
	}
}
