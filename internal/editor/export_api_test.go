package editor

import (
	"archive/zip"
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"
)

// Site à télécharger sans compte : construit dans le cache, archive zip du site entier (index.html à
// la racine du dossier de l'archive), puis téléchargée ; rien avant la préparation.
func TestSiteExport(t *testing.T) {
	s, _ := newTestServer(t)
	if w := do(s, "GET", "/api/site.zip", nil, ""); w.Code != 404 {
		t.Fatalf("avant : %d", w.Code)
	}
	post(t, s, "/api/export-site", `{"inconnu": 1}`, 400)
	m := post(t, s, "/api/export-site", `{"pdf": false}`, 200)
	if !strings.HasPrefix(m["url"].(string), "/api/site.zip?v=") || m["name"] != "t-site.zip" || m["files"].(float64) < 2 {
		t.Fatalf("réponse : %v", m)
	}
	w := do(s, "GET", "/api/site.zip", nil, "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/zip" || !strings.Contains(w.Header().Get("Content-Disposition"), "t-site.zip") {
		t.Fatalf("téléchargement : %d %v", w.Code, w.Header())
	}
	zr, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
		if !strings.HasPrefix(f.Name, "t-site/") {
			t.Errorf("hors du dossier de l'archive : %s", f.Name)
		}
	}
	if !names["t-site/index.html"] || len(names) != int(m["files"].(float64)) {
		t.Errorf("contenu : %v", names)
	}
}

// Service hébergé : le site n'est pas proposé en archive (le service publie lui-même).
func TestSiteExportHostedRefused(t *testing.T) {
	s, _ := newTestServerOpts(t, Options{Publisher: fakePublisherForExport{}})
	post(t, s, "/api/export-site", `{}`, 403)
}

type fakePublisherForExport struct{}

func (fakePublisherForExport) Status(context.Context, *http.Request, string) (HostedPublication, error) {
	return HostedPublication{}, nil
}
func (fakePublisherForExport) Publish(context.Context, *http.Request, string, bool) error { return nil }
