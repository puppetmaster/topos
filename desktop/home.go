package main

import (
	"context"
	"encoding/json"
	"html/template"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/puppetmaster/topos/internal/editor"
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
	// Ouvrir depuis GitHub ou Codeberg : dépôts du compte connecté (celui de « Publier »),
	// puis copie dans un dossier choisi et ouverture.
	mux.HandleFunc("GET /action/repos", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
		defer cancel()
		out := map[string]any{"repos": []any{}}
		a, rs, err := editor.AccountRepos(ctx, nil, nil, nil)
		if a != nil {
			_, f, _ := editor.Account(nil, nil, nil)
			out["account"] = map[string]string{"login": a.Login, "forge": f.Name()}
			var list []map[string]any
			for _, x := range rs {
				list = append(list, map[string]any{"repo": x.FullName(), "private": x.Private})
			}
			if list != nil {
				out["repos"] = list
			}
		}
		if err != nil {
			out["error"] = err.Error()
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(out)
	})
	mux.HandleFunc("POST /action/clone", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Repo string `json:"repo"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&req); err != nil || req.Repo == "" {
			http.Error(w, "dépôt manquant", http.StatusBadRequest)
			return
		}
		if err := d.cloneAndOpen(req.Repo); err != nil {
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
#forge { margin-bottom: 2rem; padding: 1rem; border: 1px solid var(--border); border-radius: 12px; background: var(--surface); }
#forge select, #forge input { width: 100%; font: inherit; margin: .3rem 0; padding: .4rem .5rem; border-radius: 8px; border: 1px solid var(--border); background: var(--bg); color: var(--fg); }
.note { color: var(--muted); font-size: .9rem; margin: .3rem 0; }
.field { display: block; margin-top: .6rem; font-size: .9rem; color: var(--muted); }
footer { margin-top: 2.5rem; color: var(--muted); font-size: .85rem; }
</style></head>
<body><main>
<h1>Topo</h1>
<p class="sub">Topos d'escalade : édition des secteurs et des tracés, PDF et site web.</p>
<div class="acts">
  <button class="primary" data-act="/action/open">Ouvrir un dossier…</button>
  <button data-act="/action/new">Nouvelle bibliothèque…</button>
  <button id="fromForge" aria-expanded="false" aria-controls="forge">Ouvrir depuis GitHub ou Codeberg…</button>
</div>
<section id="forge" hidden>
  <h2>Ouvrir depuis GitHub ou Codeberg</h2>
  <p class="note" id="forgeAcct">…</p>
  <input type="search" id="forgeFilter" placeholder="Filtrer…" aria-label="Filtrer les dépôts" hidden>
  <select id="forgeList" size="8" aria-label="Dépôts" hidden></select>
  <label class="field">Ou l'adresse d'un dépôt <input type="text" id="forgeURL" placeholder="https://codeberg.org/compte/mon-topo-donnees.git" autocomplete="off" spellcheck="false"></label>
  <p class="note">topo en fait une copie dans le dossier que vous choisissez, puis l'ouvre. « Publier » continue ensuite sur les mêmes dépôts.</p>
  <div class="acts"><button class="primary" id="forgeGo" disabled>Choisir le dossier et ouvrir…</button></div>
</section>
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
// Ouvrir depuis GitHub ou Codeberg : liste des dépôts du compte connecté, ou adresse collée
const H = { 'X-Topo-Desktop': '1' };
const panel = document.getElementById('forge'), list = document.getElementById('forgeList'), filter = document.getElementById('forgeFilter');
const url = document.getElementById('forgeURL'), go = document.getElementById('forgeGo'), acct = document.getElementById('forgeAcct');
let repos = [];
const choice = () => url.value.trim() || list.value;
const sync = () => { go.disabled = !choice(); };
const fill = () => {
  const q = filter.value.toLowerCase();
  list.replaceChildren(...repos.filter(r => r.repo.toLowerCase().includes(q)).map(r => {
    const o = document.createElement('option'); o.value = r.repo; o.textContent = r.repo + (r.private ? ' (privé)' : ''); return o;
  }));
  sync();
};
async function openForge() {
  panel.hidden = false;
  document.getElementById('fromForge').setAttribute('aria-expanded', 'true');
  acct.textContent = 'Lecture des dépôts du compte…';
  try {
    const j = await (await fetch('/action/repos', { headers: H })).json();
    repos = j.repos || [];
    if (!j.account) acct.textContent = 'Aucun compte connecté sur cette machine : collez l\'adresse du dépôt (git doit y avoir accès), ou connectez un compte depuis « Publier » dans un dossier ouvert.';
    else acct.textContent = 'Compte ' + j.account.forge + ' : ' + j.account.login + (j.error ? ' — ' + j.error : (repos.length ? '' : ' — aucun dépôt où ce compte peut écrire'));
    filter.hidden = list.hidden = !repos.length;
    fill();
    (repos.length ? filter : url).focus();
  } catch (e) { acct.textContent = String(e); }
}
document.getElementById('fromForge').addEventListener('click', () => { if (panel.hidden) openForge(); else { panel.hidden = true; document.getElementById('fromForge').setAttribute('aria-expanded', 'false'); } });
filter.addEventListener('input', fill);
list.addEventListener('change', () => { url.value = ''; sync(); });
list.addEventListener('dblclick', () => { if (list.value) go.click(); });
url.addEventListener('input', sync);
go.addEventListener('click', async () => {
  const all = document.querySelectorAll('button');
  all.forEach(x => { x.disabled = true; });
  const err = document.getElementById('err');
  err.textContent = '';
  go.textContent = 'Copie en cours…';
  try {
    const r = await fetch('/action/clone', { method: 'POST', headers: Object.assign({ 'Content-Type': 'application/json' }, H), body: JSON.stringify({ repo: choice() }) });
    if (!r.ok) err.textContent = await r.text();
  } finally {
    go.textContent = 'Choisir le dossier et ouvrir…';
    all.forEach(x => { x.disabled = x.closest('.missing') && x.classList.contains('go'); });
    sync();
  }
});
if (new URLSearchParams(location.search).has('clone')) openForge();
document.addEventListener('keydown', ev => {
  if ((ev.ctrlKey || ev.metaKey) && ev.shiftKey && (ev.key === 'M' || ev.key === 'm')) {
    ev.preventDefault();
    fetch('/action/menubar', { method: 'POST', headers: { 'X-Topo-Desktop': '1' } });
  }
});
</script>
</body></html>`))
