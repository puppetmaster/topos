package editor

import (
	"bytes"
	"encoding/base64"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"strings"
	"sync"

	"github.com/puppetmaster/topos/themes"
)

// Écran de chargement (web/boot.css) : le logo de Croquis, sa voie qui se trace et une ligne
// de texte. L'éditeur le met dans #app de chaque page (editPage) ; l'application de bureau
// l'affiche pendant que l'éditeur d'un dossier démarre (LoadingHandler).

var bootTmpl = template.Must(template.New("boot").Parse(`<div class="boot" role="status" aria-live="polite">
<svg viewBox="-1.5 -1.5 99 99" aria-hidden="true"><rect width="96" height="96" rx="6" fill="#faf8f5" stroke="#1e293b" stroke-width="4"/><path d="m18 24h36l4 10-3 18 4 16-3 12H18z" fill="#fff" stroke="#1e293b" stroke-width="5" stroke-linejoin="round"/><path d="M54 24h20v56H56l3-12-4-16 3-18z" fill="#e2e8f0" stroke="#1e293b" stroke-width="4" stroke-linejoin="round"/><path class="boot-route" pathLength="1" d="M38 76c-3-14 5-26 2-44" fill="none" stroke="#d95d39" stroke-width="5" stroke-linecap="round"/><circle class="boot-climber" cx="40" cy="30" r="6" fill="#d95d39" stroke="#1e293b" stroke-width="2"/><path d="M14 80h66" stroke="#1e293b" stroke-width="6" stroke-linecap="round"/></svg>
<p class="boot-name">Croquis</p>
<p class="boot-msg">{{.}}</p>
</div>`))

// bootHTML : l'écran de chargement, avec son message.
func bootHTML(msg string) string {
	var b strings.Builder
	if err := bootTmpl.Execute(&b, msg); err != nil {
		log.Print(err)
	}
	return b.String()
}

// editPage : edit.html avec l'écran de chargement dans #app (la page le remplace une fois
// affichée).
func editPage(raw []byte) []byte {
	return bytes.Replace(raw, []byte(`<div id="app"></div>`), []byte(`<div id="app">`+bootHTML("Chargement…")+`</div>`), 1)
}

var loadingTmpl = template.Must(template.New("loading").Parse(`<!doctype html>
<html lang="fr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Croquis</title>
<style>:root { color-scheme: light dark; } body { margin: 0; } {{.CSS}}</style>
</head><body>{{.Boot}}<script type="module" src="/wails/runtime.js"></script></body></html>`))

// loadingCSS : web/boot.css et la police du nom (Kalam), incluse : la page de l'application
// de bureau n'a pas l'éditeur derrière elle pour servir /_edit/fonts.
var loadingCSS = sync.OnceValue(func() template.CSS {
	css, _ := webFS.ReadFile("web/boot.css")
	font, _ := fs.ReadFile(themes.FS, "default/web/assets/fonts/Kalam-Bold.woff2")
	face := `@font-face { font-family: "Kalam"; font-weight: 700; src: local("Kalam Bold"), url("data:font/woff2;base64,` +
		base64.StdEncoding.EncodeToString(font) + `") format("woff2"); }` + "\n"
	return template.CSS(face + string(css)) //nolint:gosec // feuille et police embarquées, pas une entrée
})

// LoadingHandler : page de l'écran de chargement, pour l'application de bureau pendant que
// l'éditeur d'un dossier démarre ; ?n= : nom du dossier ouvert.
//
// La page charge le runtime de Wails (/wails/runtime.js, servi par la fenêtre) : une fois
// annoncé, la fenêtre peut exécuter du JavaScript dans les pages suivantes, celles de
// l'éditeur comprises (vidage des enregistrements avant un changement de dossier, voir
// desktop_api.go).
func LoadingHandler(w http.ResponseWriter, r *http.Request) {
	msg := "Ouverture…"
	if n := strings.TrimSpace(r.URL.Query().Get("n")); n != "" {
		msg = "Ouverture de « " + n + " »…"
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self'; connect-src 'self'; style-src 'unsafe-inline'; font-src data:; frame-ancestors 'none'")
	if err := loadingTmpl.Execute(w, map[string]any{
		"CSS":  loadingCSS(),
		"Boot": template.HTML(bootHTML(msg)), //nolint:gosec // échappé par bootTmpl
	}); err != nil {
		log.Print(err)
	}
}
