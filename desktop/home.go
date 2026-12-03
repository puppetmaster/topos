package main

import (
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
)

// home : page d'accueil servie dans la fenêtre (assets Wails) : ouvrir un dossier,
// créer une bibliothèque, reprendre un dossier récent. Les actions sont des requêtes
// POST vers /action/… de ce même gestionnaire : elles ouvrent les dialogues natifs,
// puis la fenêtre passe à l'éditeur.
func (d *desk) home() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		type item struct {
			I          int
			Name, Path string
			Missing    bool
		}
		var items []item
		for i, p := range d.cfg.recent() {
			items = append(items, item{I: i, Name: filepath.Base(p), Path: p, Missing: !isTopoDir(p)})
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if err := homeTmpl.Execute(w, map[string]any{"Recent": items, "Version": version}); err != nil {
			log.Print(err)
		}
	})
	// Les dialogues bloquent jusqu'au choix : la requête attend, la page affiche « … ».
	mux.HandleFunc("POST /action/open", func(w http.ResponseWriter, r *http.Request) {
		d.chooseAndOpen()
		w.WriteHeader(http.StatusNoContent)
	})
	// Ctrl+Maj+M sur l'accueil : barre de menu masquée ou rétablie (voir showMenuBar)
	mux.HandleFunc("POST /action/menubar", func(w http.ResponseWriter, r *http.Request) {
		d.showMenuBar(d.cfg.menuHidden())
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /action/new", func(w http.ResponseWriter, r *http.Request) {
		d.createAndOpen()
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /action/recent/{i}", func(w http.ResponseWriter, r *http.Request) {
		rec := d.cfg.recent()
		i, err := strconv.Atoi(r.PathValue("i"))
		if err != nil || i < 0 || i >= len(rec) {
			http.Error(w, "dossier inconnu", http.StatusBadRequest)
			return
		}
		if err := d.openDir(rec[i]); err != nil {
			if _, statErr := os.Stat(rec[i]); statErr != nil {
				d.cfg.forget(rec[i])
			}
			http.Error(w, err.Error(), http.StatusUnprocessableEntity)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /action/forget/{i}", func(w http.ResponseWriter, r *http.Request) {
		rec := d.cfg.recent()
		if i, err := strconv.Atoi(r.PathValue("i")); err == nil && i >= 0 && i < len(rec) {
			d.cfg.forget(rec[i])
		}
		w.WriteHeader(http.StatusNoContent)
	})
	// En-tête exigé : une page d'une autre origine (l'éditeur, en http) ne peut pas
	// l'envoyer sans requête préalable CORS, refusée ; elle ne peut donc pas ouvrir de dialogues.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Header.Get("X-Topo-Desktop") != "1" {
			http.Error(w, "requête refusée", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

var homeTmpl = template.Must(template.New("home").Parse(`<!doctype html>
<html lang="fr"><head><meta charset="utf-8"><title>Topo</title>
<style>
:root { color-scheme: light dark; --bg: #f5f1e8; --surface: #fffdf8; --fg: #1f2320; --muted: #6b6f68; --accent: #1f6fb5; --border: #ddd6c8; }
@media (prefers-color-scheme: dark) { :root { --bg: #131512; --surface: #1c1f1b; --fg: #ecebe6; --muted: #a3a79f; --accent: #6fa8dc; --border: #34382f; } }
* { box-sizing: border-box; }
body { margin: 0; min-height: 100vh; display: grid; place-items: center; background: var(--bg); color: var(--fg); font: 400 1rem/1.5 system-ui, sans-serif; }
main { width: min(40rem, 92vw); }
h1 { font-size: 2.4rem; margin: 0 0 .2rem; letter-spacing: .02em; }
.sub { color: var(--muted); margin: 0 0 2rem; }
.acts { display: flex; gap: .8rem; flex-wrap: wrap; margin-bottom: 2rem; }
button { font: inherit; cursor: pointer; border-radius: 10px; border: 1px solid var(--border); background: var(--surface); color: var(--fg); padding: .7rem 1.1rem; }
button.primary { background: var(--accent); border-color: var(--accent); color: #fff; font-weight: 600; }
button:disabled { opacity: .6; cursor: progress; }
h2 { font-size: 1rem; color: var(--muted); font-weight: 600; margin: 0 0 .6rem; }
ul { list-style: none; margin: 0; padding: 0; display: grid; gap: .5rem; }
li { display: flex; align-items: center; gap: .5rem; }
li .go { flex: 1; text-align: left; display: grid; gap: .1rem; padding: .6rem .9rem; }
li .go strong { font-weight: 600; }
li .go small { color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
li .x { padding: .4rem .7rem; color: var(--muted); }
.missing .go { opacity: .55; }
#err { color: #b3261e; min-height: 1.5em; }
footer { margin-top: 2.5rem; color: var(--muted); font-size: .85rem; }
</style></head>
<body><main>
<h1>Topo</h1>
<p class="sub">Topos d'escalade : édition des secteurs et des tracés, PDF et site web.</p>
<div class="acts">
  <button class="primary" data-act="/action/open">Ouvrir un dossier…</button>
  <button data-act="/action/new">Nouvelle bibliothèque…</button>
</div>
<p id="err" role="alert"></p>
{{if .Recent}}<h2>Récemment ouverts</h2>
<ul>{{range .Recent}}
  <li{{if .Missing}} class="missing"{{end}}><button class="go" data-act="/action/recent/{{.I}}" title="{{.Path}}"{{if .Missing}} disabled{{end}}><strong>{{.Name}}</strong><small>{{.Path}}{{if .Missing}} — introuvable{{end}}</small></button>
  <button class="x" data-act="/action/forget/{{.I}}" data-reload="1" title="Retirer de la liste" aria-label="Retirer {{.Name}} de la liste">✕</button></li>{{end}}
</ul>{{end}}
<footer>topo {{.Version}} · logiciel libre (AGPL v3)</footer>
</main>
<script>
document.addEventListener('click', async ev => {
  const b = ev.target.closest('button[data-act]');
  if (!b) return;
  const all = document.querySelectorAll('button');
  all.forEach(x => { x.disabled = true; });
  document.getElementById('err').textContent = '';
  try {
    const r = await fetch(b.dataset.act, { method: 'POST', headers: { 'X-Topo-Desktop': '1' } });
    if (!r.ok) document.getElementById('err').textContent = await r.text();
    else if (b.dataset.reload) location.reload();
  } finally { all.forEach(x => { x.disabled = x.closest('.missing') && x.classList.contains('go'); }); }
});
document.addEventListener('keydown', ev => {
  if ((ev.ctrlKey || ev.metaKey) && ev.shiftKey && (ev.key === 'M' || ev.key === 'm')) {
    ev.preventDefault();
    fetch('/action/menubar', { method: 'POST', headers: { 'X-Topo-Desktop': '1' } });
  }
});
</script>
</body></html>`))
