package editor

import (
	"html/template"
	"log"
	"net/http"
	"strings"
)

// Accueil commun à l'application de bureau et à `croquis serve` sans dossier : dossiers
// récents, nouveau topo, nouvelle bibliothèque, ouvrir un dossier, ouvrir depuis GitHub ou
// Codeberg. Les actions passent par le même LocalSwitcher que le menu « Mes topos » ; la page
// les appelle avec l'en-tête X-Topo-Home (une page d'une autre origine ne peut pas l'envoyer
// sans requête CORS préalable, refusée).
//
//	GET  /                      page
//	GET  /action/places         Places
//	POST /action/{open,clone,new,forget}  mêmes corps que /api/switch/…
//	GET  /action/openrepo.{js,css}  assistant « Ouvrir depuis GitHub ou Codeberg » (web/openrepo.*)
//	GET  /action/github, /action/forge/topos, POST /action/github/login…  connexion du compte
//	     et projets topo du compte, comme /api/… dans l'éditeur (forge_topos.go)

// HomeOptions : accueil.
type HomeOptions struct {
	Switcher *LocalSwitcher
	Version  string
	// OpenURL : ouvre une adresse dans le navigateur du système (application de bureau).
	OpenURL func(url string) error
	// Extra : routes en plus (application de bureau : barre de menu).
	Extra map[string]http.HandlerFunc
	// Hosts : en-têtes Host acceptés (croquis serve : contre le « DNS rebinding ») ; vide :
	// pas de contrôle (application de bureau, servie par la fenêtre).
	Hosts []string
	// GitHub : connexion au compte (nil : celle de topo, comme l'éditeur ; tests : faux GitHub).
	GitHub *GitHubOptions
}

// HomeHeader : en-tête exigé des actions de l'accueil.
const HomeHeader = "X-Topo-Home"

// HomeHandler : l'accueil.
func HomeHandler(o HomeOptions) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; frame-ancestors 'none'")
		if err := homeTmpl.Execute(w, map[string]any{"Version": o.Version, "Desktop": o.OpenURL != nil}); err != nil {
			log.Print(err)
		}
	})
	mux.HandleFunc("GET /action/places", func(w http.ResponseWriter, r *http.Request) {
		p, err := o.Switcher.Places(r)
		if err != nil {
			apiError(w, 500, "%s", err.Error())
			return
		}
		writeJSON(w, 200, p)
	})
	// logf : les connexions de compte (waitGitHub, OAuth) écrivent dans le journal ; sans lui,
	// la fin d'une connexion arrêtait l'application (pointeur nul)
	srv := &Server{opts: Options{Switcher: o.Switcher, OpenURL: o.OpenURL, GitHub: o.GitHub}, logf: log.Printf}
	for _, a := range []string{"open", "clone", "new", "forget", "home", "root"} {
		mux.HandleFunc("POST /action/"+a, srv.handleSwitchAct(a))
	}
	// compte (celui de « Publier ») et projets topo : l'assistant d'ouverture
	srv.gh.cfg = githubConfig(srv.opts, log.Printf)
	mux.HandleFunc("GET /action/github", srv.handleGitHubGet)
	mux.HandleFunc("GET /action/forge/topos", srv.handleForgeTopos)
	if srv.gh.cfg != nil {
		mux.HandleFunc("POST /action/github/login", jsonOnly(srv.handleGitHubLogin))
		mux.HandleFunc("POST /action/github/login/cancel", jsonOnly(srv.handleGitHubCancel))
		mux.HandleFunc("POST /action/github/logout", jsonOnly(srv.handleGitHubLogout))
		mux.HandleFunc("POST /action/forge/probe", jsonOnly(srv.handleForgeProbe))
		mux.HandleFunc("POST /action/forge/token", jsonOnly(srv.handleForgeToken))
		mux.HandleFunc("POST /action/forge/oauth/start", jsonOnly(srv.handleOAuthStart))
		mux.HandleFunc("GET "+oauthCallbackPath, srv.handleOAuthCallback)
	}
	if o.OpenURL != nil { // application de bureau : liens dans le navigateur du système
		mux.HandleFunc("POST /action/desktop/open", jsonOnly(srv.handleDesktopOpen))
	}
	for name, typ := range map[string]string{"openrepo.js": "text/javascript", "openrepo.css": "text/css"} {
		mux.HandleFunc("GET /action/"+name, func(w http.ResponseWriter, r *http.Request) {
			b, err := webFS.ReadFile("web/" + name)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", typ+"; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			_, _ = w.Write(b)
		})
	}
	for p, h := range o.Extra {
		mux.HandleFunc(p, h)
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if len(o.Hosts) > 0 && !hostIn(r.Host, o.Hosts) {
			http.Error(w, "hôte refusé", http.StatusForbidden)
			return
		}
		if r.Method != http.MethodGet && r.Header.Get(HomeHeader) != "1" {
			http.Error(w, "requête refusée", http.StatusForbidden)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func hostIn(h string, hosts []string) bool {
	for _, x := range hosts {
		if strings.EqualFold(h, x) {
			return true
		}
	}
	return false
}

var homeTmpl = template.Must(template.New("home").Parse(`<!doctype html>
<html lang="fr"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>Croquis</title>
<style>
:root { color-scheme: light dark; --bg: #f5f1e8; --surface: #fffdf8; --fg: #1f2320; --muted: #6b6f68; --accent: #1f6fb5; --border: #ddd6c8; --err: #b3261e; }
@media (prefers-color-scheme: dark) { :root { --bg: #131512; --surface: #1c1f1b; --fg: #ecebe6; --muted: #a3a79f; --accent: #6fa8dc; --border: #34382f; --err: #f2b8b5; } }
* { box-sizing: border-box; }
body { margin: 0; min-height: 100vh; display: grid; place-items: start center; background: var(--bg); color: var(--fg); font: 400 1rem/1.5 system-ui, sans-serif; }
main { width: min(46rem, 92vw); padding: 3rem 0 2rem; }
h1 { font-size: 2.4rem; margin: 0 0 .2rem; letter-spacing: .02em; }
.sub { color: var(--muted); margin: 0 0 1.6rem; }
.acts { display: grid; grid-template-columns: repeat(auto-fit, minmax(13rem, 1fr)); gap: .7rem; margin-bottom: 1.2rem; }
.act { text-align: left; display: grid; gap: .15rem; padding: .9rem 1rem; }
.act strong { font-weight: 650; }
.act small { color: var(--muted); }
.act.primary { background: var(--accent); border-color: var(--accent); color: #fff; }
.act.primary small { color: #e8f0fa; }
button { font: inherit; cursor: pointer; border-radius: 12px; border: 1px solid var(--border); background: var(--surface); color: var(--fg); padding: .6rem 1rem; }
button:disabled { opacity: .6; cursor: progress; }
h2 { font-size: 1rem; color: var(--muted); font-weight: 600; margin: 1.6rem 0 .6rem; }
ul { list-style: none; margin: 0; padding: 0; display: grid; gap: .5rem; }
li { display: flex; align-items: center; gap: .5rem; }
li .go { flex: 1; text-align: left; display: grid; gap: .1rem; padding: .6rem .9rem; min-width: 0; }
li .go strong { font-weight: 600; }
li .go small { color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
li .x { padding: .4rem .7rem; color: var(--muted); }
.missing .go { opacity: .55; }
#err { color: var(--err); min-height: 1.5em; margin: .3rem 0; }
.panel { margin: 1rem 0; padding: 1rem; border: 1px solid var(--border); border-radius: 12px; background: var(--surface); }
.panel h3 { margin: 0 0 .5rem; font-size: 1.05rem; }
.panel label { display: block; margin: .6rem 0 .2rem; font-size: .9rem; color: var(--muted); }
.panel input, .panel select { width: 100%; font: inherit; padding: .45rem .55rem; border-radius: 8px; border: 1px solid var(--border); background: var(--bg); color: var(--fg); }
.panel .row { display: flex; gap: .6rem; justify-content: flex-end; margin-top: .8rem; }
.panel .primary { background: var(--accent); border-color: var(--accent); color: #fff; font-weight: 600; }
.note { color: var(--muted); font-size: .9rem; }
button.link { border: 0; background: none; padding: 0; color: var(--accent); text-decoration: underline; font-size: inherit; }
.veil { position: fixed; inset: 0; display: grid; place-items: center; background: color-mix(in srgb, var(--bg) 75%, transparent); }
.veil p { padding: 1rem 1.5rem; border-radius: 12px; background: var(--surface); border: 1px solid var(--border); font-weight: 600; }
footer { margin-top: 2.5rem; color: var(--muted); font-size: .85rem; }
.top { display: flex; align-items: center; justify-content: space-between; gap: 1rem; }
.acct { display: inline-flex; align-items: center; gap: .45rem; padding: .4rem .85rem; border-radius: 99px; font-size: .9rem; max-width: 50%; }
.acct .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--muted); flex: none; }
.acct.on .dot { background: #2e9e5b; }
.acct .who { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.acct:not(.on) .who { color: var(--muted); }
</style><link rel="stylesheet" href="/action/openrepo.css"></head>
<body><main>
<div class="top"><h1>Croquis</h1><button class="acct" id="acct" data-panel="account" hidden><span class="dot" aria-hidden="true"></span><span class="who"></span></button></div>
<p class="sub">Topos d'escalade : photos et tracés des voies, PDF à imprimer et site web.</p>
<p class="note" id="root" hidden></p>
<div class="acts">
  <button class="act primary" data-panel="topo"><strong>Nouveau topo</strong><small>Une falaise, ses secteurs et ses voies</small></button>
  <button class="act" data-panel="clone"><strong>Ouvrir depuis GitHub ou Codeberg</strong><small>Reprendre un topo déjà sauvegardé</small></button>
  <button class="act" id="openDir"><strong>Ouvrir un dossier</strong><small>Un topo ou une bibliothèque sur cette machine</small></button>
  <button class="act" data-panel="library"><strong>Nouvelle bibliothèque</strong><small>Plusieurs topos qui partagent leurs sites</small></button>
</div>
<div id="panel"></div>
<p id="err" role="alert"></p>
<section id="recents" hidden><h2>Récemment ouverts</h2><ul id="list"></ul></section>
<footer>croquis {{.Version}} · logiciel libre (AGPL v3)</footer>
</main>
<script src="/action/openrepo.js"></script>
<script>
const H = { 'X-Topo-Home': '1' };
// application de bureau : la fenêtre n'a pas d'onglets ; window.open passe par le navigateur du système
if ({{.Desktop}}) window.open = url => { if (url) fetch('/action/desktop/open', { method: 'POST', headers: Object.assign({ 'Content-Type': 'application/json' }, H), body: JSON.stringify({ url: new URL(url, location.href).href }) }).catch(() => {}); return null; };
const $ = s => document.querySelector(s);
const el = (tag, attrs, ...kids) => { const e = document.createElement(tag); for (const [k, v] of Object.entries(attrs || {})) { if (k.startsWith('on')) e.addEventListener(k.slice(2), v); else if (v != null && v !== false) e.setAttribute(k, v === true ? '' : v); } for (const k of kids.flat()) if (k != null) e.append(k); return e; };
let P = null;
const slugOf = t => t.normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '') || 'topo';
const err = m => { $('#err').textContent = m || ''; };
async function places() {
  P = await (await fetch('/action/places', { headers: H })).json();
  const list = $('#list');
  list.replaceChildren(...P.items.map(it => el('li', { class: it.missing ? 'missing' : null },
    el('button', { class: 'go', title: it.id, disabled: it.missing, onclick: () => act('open', { path: it.id }, 'Ouverture de « ' + it.name + ' »…') },
      el('strong', null, it.name), el('small', null, it.detail + (it.missing ? ' — introuvable' : ''))),
    el('button', { class: 'x', title: 'Retirer de la liste', 'aria-label': 'Retirer ' + it.name + ' de la liste', onclick: async () => { await post('forget', { path: it.id }); places(); } }, '✕'))));
  $('#recents').hidden = !P.items.length;
  const root = $('#root');
  root.hidden = !P.root;
  root.replaceChildren('Vos topos sont rangés dans ', el('strong', null, P.root || ''), ...(P.root_set ? [' · ', el('button', { class: 'link', onclick: changeRoot }, 'Changer…')] : []));
  $('#openDir').hidden = !(P.browse || P.open_path);
  if (!P.new) document.querySelectorAll('[data-panel=topo],[data-panel=library]').forEach(b => { b.hidden = true; });
  if (!P.clone) document.querySelector('[data-panel=clone]').hidden = true;
}
async function post(a, body) {
  const r = await fetch('/action/' + a, { method: 'POST', headers: Object.assign({ 'Content-Type': 'application/json' }, H), body: JSON.stringify(body) });
  const t = await r.text();
  let j = {}; try { j = JSON.parse(t); } catch (e) { /* texte */ }
  if (!r.ok) throw new Error(j.error || t);
  return j;
}
async function act(a, body, label) {
  err('');
  const veil = el('div', { class: 'veil', role: 'status' }, el('p', null, label || 'Un instant…'));
  document.body.append(veil);
  let r;
  try { r = await post(a, body); } catch (e) { veil.remove(); err(e.message); return; }
  if (r.url == null) { veil.remove(); return; }
  if (r.url === '') { setTimeout(() => veil.remove(), 15000); return; } // la fenêtre change d'elle-même
  const t0 = Date.now();
  await new Promise(res => setTimeout(res, 600));
  while (Date.now() - t0 < 30000) {
    try { const x = await fetch('/api/workspace', { cache: 'no-store' }); if (x.ok) break; } catch (e) { /* redémarrage */ }
    await new Promise(res => setTimeout(res, 400));
  }
  location.href = r.url;
}
async function changeRoot() {
  if (P.browse) { try { await post('root', { path: '' }); } catch (e) { err(e.message); } places(); return; }
  const box = $('#panel');
  box.dataset.kind = 'root';
  const path = el('input', { value: P.parent || '', spellcheck: 'false' });
  box.replaceChildren(el('div', { class: 'panel' }, el('h3', null, 'Dossier des topos'),
    el('p', { class: 'note' }, 'Les topos et bibliothèques qu\'il contient sont listés ici ; les nouveaux y sont rangés. Il est créé s\'il n\'existe pas.'),
    field('Dossier', path),
    el('div', { class: 'row' }, el('button', { onclick: () => { box.replaceChildren(); box.dataset.kind = ''; } }, 'Annuler'),
      el('button', { class: 'primary', onclick: async () => { try { await post('root', { path: path.value.trim() }); box.replaceChildren(); box.dataset.kind = ''; places(); } catch (e) { err(e.message); } } }, 'Choisir'))));
  path.focus();
}
function field(label, input) { return [el('label', null, label), input]; }
function panel(kind) {
  const box = $('#panel');
  if (box.closeWizard) { box.closeWizard(); box.closeWizard = null; } // l'assistant d'ouverture cesse d'attendre
  if (box.dataset.kind === kind) { box.replaceChildren(); box.dataset.kind = ''; return; }
  box.dataset.kind = kind;
  const base = P && P.parent ? P.parent.replace(/\/+$/, '') + '/' : '';
  const go = el('button', { class: 'primary' }, P.browse && !P.new_named ? 'Choisir le dossier…' : 'Créer');
  const cancel = el('button', { onclick: () => { if (box.closeWizard) { box.closeWizard(); box.closeWizard = null; } box.replaceChildren(); box.dataset.kind = ''; } }, 'Annuler');
  if (kind === 'topo' || kind === 'library') {
    const title = el('input', { maxlength: 120, placeholder: kind === 'topo' ? 'ex. Falaise de Bouilland' : 'ex. Topos de Côte-d\'Or' });
    const dir = el('input', { value: base, spellcheck: 'false' });
    title.addEventListener('input', () => { if (!dir.dataset.touched) dir.value = base + (title.value.trim() ? slugOf(title.value) : ''); });
    dir.addEventListener('input', () => { dir.dataset.touched = '1'; });
    go.addEventListener('click', () => {
      if (!title.value.trim()) { title.focus(); return; }
      act('new', { kind, title: title.value.trim(), path: P.browse || P.new_named ? '' : dir.value.trim() }, 'Création de « ' + title.value.trim() + ' »…');
    });
    box.replaceChildren(el('div', { class: 'panel' },
      el('h3', null, kind === 'topo' ? 'Nouveau topo' : 'Nouvelle bibliothèque'),
      el('p', { class: 'note' }, kind === 'topo' ? 'Un dossier avec le topo, un premier site et un premier secteur, prêts à remplir.' : 'Un dossier pour plusieurs topos qui partagent leurs sites : un site s\'y corrige une seule fois.'),
      field(kind === 'topo' ? 'Titre du topo' : 'Nom de la bibliothèque', title),
      P.new_named ? el('p', { class: 'note' }, 'Rangé dans ' + (P.root || P.parent) + ', dans un dossier nommé d\'après le titre.') : P.browse ? null : field('Dossier (créé s\'il n\'existe pas)', dir),
      el('div', { class: 'row' }, cancel, go)));
    title.focus();
    return;
  }
  // clone, account : l'assistant partagé (openrepo.js) ; account : le compte d'abord, ses topos sur demande
  const w = topoOpenRepo({
    base: '/action', headers: H, cls: { btn: '', primary: 'primary', note: 'note', link: 'link' },
    account: kind === 'account', onAccount: gh => account(gh),
    parent: { need: !P.browse && !P.root, value: P.parent || '' },
    rootNote: P.root ? 'La copie sera rangée dans ' + P.root + '.' : '',
    onClone: !P.clone ? null : (repo, parent) => act('clone', { repo, parent: P.browse || P.root ? '' : parent }, 'Copie de ' + repo + '…'),
    onOpenLocal: path => act('open', { path }, 'Ouverture…'),
  });
  box.closeWizard = () => w.destroy();
  box.replaceChildren(el('div', { class: 'panel' }, el('h3', null, kind === 'account' ? 'Compte' : 'Ouvrir depuis GitHub ou Codeberg'), w.el, el('div', { class: 'row' }, cancel)));
}
// bouton Compte : le compte GitHub ou Codeberg de cet appareil (celui de Publier), caché sans connexion possible
async function account(gh) {
  if (!gh) { try { gh = await (await fetch('/action/github', { headers: H })).json(); } catch (e) { gh = {}; } }
  const b = $('#acct'), a = gh.account;
  b.hidden = !gh.available;
  b.classList.toggle('on', !!a);
  b.querySelector('.who').textContent = a ? a.login + ' · ' + (a.forge || 'GitHub') : 'Se connecter';
  b.title = a ? 'Compte ' + (a.forge || 'GitHub') + ' de cet appareil : publication, sauvegarde, topos en ligne' : 'Connecter un compte GitHub ou Codeberg';
  b.setAttribute('aria-label', a ? 'Compte ' + (a.forge || 'GitHub') + ' : ' + a.login : 'Compte : pas connecté');
}
account();
document.querySelectorAll('[data-panel]').forEach(b => b.addEventListener('click', () => panel(b.dataset.panel)));
$('#openDir').addEventListener('click', async () => {
  if (P.browse) { act('open', { path: '' }); return; }
  const base = P.parent ? P.parent.replace(/\/+$/, '') + '/' : '';
  const box = $('#panel');
  box.dataset.kind = 'open';
  const path = el('input', { value: base, spellcheck: 'false' });
  box.replaceChildren(el('div', { class: 'panel' }, el('h3', null, 'Ouvrir un dossier'), field('Chemin du topo ou de la bibliothèque', path),
    el('div', { class: 'row' }, el('button', { onclick: () => { box.replaceChildren(); box.dataset.kind = ''; } }, 'Annuler'),
      el('button', { class: 'primary', onclick: () => act('open', { path: path.value.trim() }) }, 'Ouvrir'))));
  path.focus();
});
places().then(() => { if (new URLSearchParams(location.search).has('clone') && P.clone) panel('clone'); }).catch(e => err(String(e)));
// application de bureau : Ctrl+Maj+M rétablit la barre de menu (route absente ailleurs : sans effet)
document.addEventListener('keydown', ev => {
  if ((ev.ctrlKey || ev.metaKey) && ev.shiftKey && (ev.key === 'M' || ev.key === 'm')) { ev.preventDefault(); fetch('/action/menubar', { method: 'POST', headers: H }).catch(() => {}); }
});
</script>
</body></html>`))
