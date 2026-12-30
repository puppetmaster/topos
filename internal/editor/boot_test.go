package editor

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoadingHandler(t *testing.T) {
	rec := httptest.NewRecorder()
	(&LocalSwitcher{}).LoadingHandler(rec, httptest.NewRequest("GET", "/loading?n=%3Cb%3Etopos%3C%2Fb%3E", nil))
	body := rec.Body.String()
	for _, want := range []string{`class="boot"`, "Ouverture de « &lt;b&gt;topos&lt;/b&gt; »…", `font-family: "Kalam"`, ".boot-route", `src="/wails/runtime.js"`} {
		if !strings.Contains(body, want) {
			t.Errorf("page de chargement sans %q", want)
		}
	}
	if strings.Contains(body, "<b>topos") {
		t.Error("nom du dossier non échappé")
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "default-src 'none'") {
		t.Errorf("CSP : %q", csp)
	}
}

func TestEditPageBoot(t *testing.T) {
	b, err := webFS.ReadFile("web/edit.html")
	if err != nil {
		t.Fatal(err)
	}
	out := string(editPage(b, "fr"))
	if !strings.Contains(out, `<div id="app"><div class="boot"`) || !strings.Contains(out, "Chargement…") {
		t.Error("edit.html sans écran de chargement dans #app")
	}
	if !strings.Contains(out, `href="/_edit/boot.css?v=`) {
		t.Error("edit.html sans boot.css")
	}
}
