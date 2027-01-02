'use strict';
/* Utilitaires et composants communs à toutes les pages de l'éditeur (secteur, site, topo, apparence, accueil) : h, sv,
   api, toast, navigation, en-tête, menus, aide, dialogue, adresses. Chargé avant tous les autres scripts de l'éditeur
   (voir DESIGN.md, « Fichiers JavaScript de l'éditeur »). Pas de bundler ni de module : des scripts classiques,
   dont les déclarations de premier niveau sont partagées. */

// ---------- utilitaires ----------
const $ = (sel, el = document) => el.querySelector(sel);
const SVGNS = 'http://www.w3.org/2000/svg';

function h(tag, attrs, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === false || v == null) continue;
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (k === 'class') el.className = v;
    else if (k === 'style' && typeof v === 'object') Object.assign(el.style, v);
    else if (k in el && k !== 'list') el[k] = v;
    else el.setAttribute(k, v === true ? '' : v);
  }
  for (const c of kids.flat()) if (c != null && c !== false) el.append(c.nodeType ? c : document.createTextNode(c));
  return el;
}
// Images de l'éditeur à la taille utile, jamais en pleine résolution : une photo de 17 Mpx décodée occupe 70 Mo
// dans le navigateur, de quoi faire saccader ou tuer l'onglet d'un téléphone. /media/…?w=N sert une réduction du
// cache d'images du serveur ; les largeurs vont par paliers fixes pour que ce cache serve à tous les écrans.
// cssW : largeur affichée en pixels CSS ; la densité de l'écran est comptée jusqu'à 2 (au-delà, l'œil ne voit
// pas la différence et la mémoire double encore). natW : largeur de l'original quand on la connaît.
// Appareil d'au plus 4 Go (navigator.deviceMemory, Chromium, donc la WebView Android ; absent ailleurs) : pas de
// palier 4096, qui décodé occupe environ 45 Mo (sur tablette, Android coupait alors le moteur de la page) ; 2048
// suffit à zoomer une photo sur un écran de tablette. Un ordinateur (8 Go et plus, ou valeur inconnue) garde 4096.
const MEDIA_MAX = (gb => (gb > 0 && gb <= 4 ? 2048 : 4096))(/** @type {any} */ (navigator).deviceMemory);
const MEDIA_TIERS = [320, 640, 1024, 2048, 4096].filter(t => t <= MEDIA_MAX);
const mediaTier = cssW => {
  const need = cssW * Math.min(window.devicePixelRatio || 1, 2);
  return MEDIA_TIERS.find(t => t >= need) || MEDIA_TIERS[MEDIA_TIERS.length - 1];
};
function mediaAt(u, cssW, natW) {
  if (!u || !u.startsWith('/media/') || u.includes('?')) return u;
  const t = mediaTier(cssW);
  return natW && natW <= t ? u : u + '?w=' + t;
}

// Élément SVG construit par attributs et textContent : aucune donnée n'est jamais
// interprétée comme du balisage (pas d'innerHTML).
function sv(tag, attrs, ...kids) {
  const el = document.createElementNS(SVGNS, tag);
  for (const [k, v] of Object.entries(attrs || {})) if (v !== false && v != null) el.setAttribute(k, String(v));
  for (const c of kids.flat()) if (c != null && c !== false) el.append(c.nodeType ? c : document.createTextNode(String(c)));
  return el;
}

// Symboles des relais : inclus dans la page (editPage, boot.go). Pris dans un fichier à part, chacun redemandait ce fichier
// au serveur à chaque nouveau dessin du tracé.
const BELAY_SPRITE = '#bel-';

// Contexte : le topo dont l'application parle (CTX.topo : identifiant d'un topo, ou « _<site> » : topo provisoire
// d'un site qu'aucun topo n'utilise). Tout appel /api/… (sauf l'espace de travail, la bibliothèque et les images
// d'aperçu) est automatiquement préfixé par /api/t/<topo>/… : les pages ne connaissent que les anciennes adresses.
const CTX = { topo: null };
const NO_CTX = /^\/api\/(workspace|library\/|preview\/|pdf-preview-img\/|history\/|desktop\/|github(\/|$)|forge\/|switch(\/|$))/;
const ctxURL = url => (CTX.topo && url.startsWith('/api/') && !NO_CTX.test(url) ? '/api/t/' + encodeURIComponent(CTX.topo) + url.slice(4) : url);
async function api(url, opts) {
  const r = await fetch(ctxURL(url), opts);
  let j = null;
  try { j = await r.json(); } catch (e) { /* corps non JSON */ }
  if (!r.ok) throw Object.assign(new Error((j && j.error) || r.statusText), { status: r.status, data: j });
  return j;
}

// Enregistrements en attente de la page (Autosave, pages d'un site), vidés à la demande de l'application de bureau avant
// un changement de dossier : la fenêtre appelle croquisFlush(), qui enregistre tout puis le signale à l'éditeur
// (POST /api/desktop/flushed, attendu par la fenêtre avant d'afficher l'écran de chargement et d'arrêter l'éditeur).
// Sans cela, la modification de la dernière seconde ne partirait qu'au départ de la page, vers un éditeur qui s'arrête.
const flushHooks = [];
/** @param {() => Promise<boolean>} fn : enregistre tout ; vrai si tout est enregistré */
function onFlush(fn) { flushHooks.push(fn); }
async function flushAll() {
  const rs = await Promise.allSettled(flushHooks.map(f => f()));
  return rs.every(r => r.status === 'fulfilled' && r.value !== false);
}
window.croquisFlush = async () => {
  const ok = await flushAll();
  try { await api('/api/desktop/flushed', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ ok }) }); } catch (e) { /* hors application de bureau : route absente */ }
  return ok;
};

// action (facultative) : { label, onclick } : un bouton dans le message (« Annuler »), qui le laisse plus longtemps.
function toast(msg, kind, action) {
  let box = $('#toasts');
  if (!box) { box = h('div', { id: 'toasts', 'aria-live': 'polite' }); document.body.append(box); }
  // le même message déjà affiché n'est pas répété
  if (!action && [...box.children].some(c => c.dataset.msg === msg && c.dataset.kind === (kind || ''))) return;
  const t = h('div', { class: 'toast ' + (kind || ''), 'data-msg': msg, 'data-kind': kind || '' }, msg);
  if (action) t.append(' ', h('button', { type: 'button', class: 'toastbtn', onclick: () => { t.remove(); action.onclick(); } }, action.label));
  box.append(t);
  setTimeout(() => t.remove(), kind === 'err' ? 7000 : action || kind === 'info' ? 8000 : 2600);
}

// Bandeau persistant « serveur injoignable » (un seul, quel que soit le nombre de requêtes qui échouent) : chaque
// fonction qui détecte la coupure l'allume sous sa clé et l'éteint à sa première réussite.
const netFails = new Set();
function netDown(key, on) {
  if (on) netFails.add(key); else netFails.delete(key);
  let b = $('#netbanner');
  if (!netFails.size) { if (b) b.remove(); return; }
  if (b) return;
  b = h('div', { id: 'netbanner', class: 'netbanner', role: 'status' }, tr('Serveur injoignable : nouvel essai en cours…'));
  document.body.append(b);
}

const isTyping = el => el && (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.tagName === 'SELECT' || el.isContentEditable);

let topo = null; // /api/topo du topo de contexte (CTX.topo)
let WS = null;   // /api/workspace : la bibliothèque (ou le topo autonome) : ses topos et ses sites
// Les pages web sont sur un autre port (autre origine que l'API d'écriture) ; bibliothèque : sous /<topo>/.
// Flux de l'éditeur (/api/events, events.go) : une modification de l'espace (autre onglet, autre personne) appelle
// onChange sans attendre le sondage ; la présence (service hébergé) remplit le badge de l'en-tête. Le sondage des pages
// reste en secours (flux coupé, navigateur sans EventSource).
const LIVE = { el: null, you: '', where: '' };
function presenceBadge() {
  if (!LIVE.el) LIVE.el = h('span', { class: 'presence', hidden: true, role: 'status', 'aria-live': 'polite' });
  return LIVE.el;
}
function showPresence(people) {
  const el = presenceBadge(), others = (people || []).filter(p => p.id && p.id !== LIVE.you), names = others.map(p => p.name);
  el.hidden = !names.length;
  el.textContent = names.length === 1 ? names[0] + tr(' est aussi sur cette page') : names.length + tr(' personnes sont aussi sur cette page');
  el.title = names.join(', ');
}
function liveEvents(where, onChange) {
  if (typeof EventSource === 'undefined') return;
  LIVE.where = where;
  const onmessage = e => {
    let m;
    try { m = JSON.parse(e.data); } catch (x) { return; }
    if (m.type === 'hello') LIVE.you = m.you || '';
    else if (m.type === 'data') { if (typeof pubBadgeRefresh === 'function') pubBadgeRefresh(); } // récupération, envoi des données
    else if (m.type === 'change') { if (onChange) onChange(); }
    else if (m.type === 'presence' && m.where === LIVE.where) showPresence(m.people);
  };
  // Un navigateur n'ouvre que 6 connexions par adresse et garde le flux d'une page quittée (retour arrière instantané) :
  // au bout de 6 pages, plus aucune requête ne partait, enregistrement compris. Le flux se ferme donc avec la page, ou
  // quand son onglet reste caché, et se rouvre à son retour (en vérifiant ce qui a changé entre-temps).
  let es = null, timer = 0;
  const open = () => { if (!es) { es = new EventSource('/api/events?where=' + encodeURIComponent(where)); es.onmessage = onmessage; } };
  const close = () => { if (es) { es.close(); es = null; } };
  const back = () => { if (!es) { open(); if (onChange) onChange(); } };
  window.addEventListener('pagehide', close);
  window.addEventListener('pageshow', ev => { if (ev.persisted) back(); });
  document.addEventListener('visibilitychange', () => {
    clearTimeout(timer);
    if (document.visibilityState === 'hidden') timer = setTimeout(close, 5000); else back();
  });
  open();
}

const previewURL = p => ((topo || WS).previewOrigin || location.protocol + '//' + location.hostname + ':' + (topo || WS).previewPort) + (WS && !WS.standalone && CTX.topo ? '/' + encodeURIComponent(CTX.topo) : '') + p;

// Application de bureau (WS.desktop) : la fenêtre n'a pas d'onglets ; les liens « nouvel onglet » et window.open
// s'ouvrent dans le navigateur du système (POST /api/desktop/open, voir internal/editor/desktop_api.go).
// Écriture de topo.yaml hors du formulaire de la page (réglages de publication) : la page ouverte qui suit la date
// de topo.yaml (Informations, Apparence) la reçoit ici, sans quoi elle croirait à une modification extérieure.
/** @type {((mtime: string) => void) | null} */
let topoMTimeSink = null;
document.addEventListener('topo-mtime', ev => { const d = /** @type {CustomEvent} */ (ev).detail; if (d && topoMTimeSink) topoMTimeSink(d); });

const isDesktop = () => !!(WS && WS.desktop);
function openExternal(url) {
  const abs = new URL(url, location.href).href;
  api('/api/desktop/open', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ url: abs }) })
    .catch(e => toast(e.message, 'err'));
}
(() => {
  const nativeOpen = window.open.bind(window);
  // fullPDF ouvre un onglet vide puis y charge le PDF : un faux onglet transmet l'adresse au navigateur du système
  window.open = (url, target, features) => {
    if (!isDesktop()) return nativeOpen(url, target, features);
    if (url) { openExternal(url); return null; }
    const fake = { closed: false, opener: null, document: { title: '', body: {} }, close() { fake.closed = true; },
      location: { set href(u) { if (!fake.closed) openExternal(u); } } };
    return /** @type {Window} */ (/** @type {unknown} */ (fake));
  };
  document.addEventListener('click', ev => {
    if (!isDesktop() || ev.defaultPrevented || ev.button !== 0) return;
    const a = ev.target instanceof Element ? /** @type {HTMLAnchorElement | null} */ (ev.target.closest('a[href]')) : null;
    if (!a || (a.target !== '_blank' && new URL(a.href, location.href).origin === location.origin)) return;
    ev.preventDefault();
    openExternal(a.href);
  }, true);
})();

// ---------- navigation de l'éditeur ----------
// Vocabulaire : « topo » = le document (informations, apparence, sites choisis) ; « site » (d'escalade) = la falaise,
// partagée par les topos qui la choisissent ; « secteur » = un ensemble de photos et de voies d'un site ; « page web »
// = le site Internet généré d'un topo. Navigation principale : Topos | Sites ; sous l'en-tête, un fil d'Ariane
// (chaque niveau cliquable) ; un niveau a une icône, une couleur et un mot constants (LEVELS).
const NAV = [
  { id: 'topos', label: tr('Topos'), href: '/edit' },
  { id: 'sites', label: tr('Sites'), href: '/edit/sites' },
];
// Les pages sont des fichiers web/*.js chargés APRÈS common.js (voir edit.html) qui s'inscrivent ici, de façon
// synchrone, à leur chargement (library.js : PAGES.topos, PAGES.sites, PAGES.topo, PAGES.site ; topo.js :
// PAGES['topo-infos'] ; theme.js : PAGES['topo-theme'] ; site.js : PAGES['site-infos']). La page reçoit #app vide.
const PAGES = {};
// guard (facultatif) : appelée avec l'adresse visée avant de quitter la page ; false
// annule la navigation (la page peut alors proposer de quitter, puis naviguer elle-même).
function navBar(active, guard) {
  return h('nav', { class: 'mainnav', 'aria-label': tr('Sections de l\'éditeur') }, NAV.map(n => h('a', {
    class: 'navlink', href: n.href, 'aria-current': n.id === active ? 'page' : null,
    onclick: guard ? ev => { if (!guard(n.href)) ev.preventDefault(); } : null,
  }, n.label)));
}

// Niveaux : mot, icône (SVG, jamais la couleur seule) et couleur (--lv-…, AA en clair et en sombre) constants.
const LEVELS = {
  topo: { word: tr('Topo'), paths: ['M3 3.5h6a2 2 0 0 1 2 2V13a1.5 1.5 0 0 0-1.5-1.5H3z', 'M13 3.5H7'] },
  site: { word: tr('Site'), paths: ['M1.5 13 6 4.5 8.5 9 10 7l4.5 6z'] },
  sector: { word: tr('Secteur'), paths: ['M2 3.5h12v9H2z', 'M2 10l3.5-3 3 2.5 2-1.5L14 11'] },
};
function lvIcon(level) {
  return sv('svg', { class: 'lvico', viewBox: '0 0 16 16', width: 14, height: 14, 'aria-hidden': 'true', focusable: 'false', fill: 'none', stroke: 'currentColor', 'stroke-width': 1.5, 'stroke-linejoin': 'round', 'stroke-linecap': 'round' },
    LEVELS[level].paths.map(d => sv('path', { d })));
}
// Icônes de l'interface, dessinées (16 × 16, trait) : les caractères ⌂ ▭ ⇣ ＋ ↶… manquent dans bien des polices ou
// changent d'allure d'un système à l'autre. icon(nom) : <svg> à mettre dans un bouton ou une ligne de menu.
const ICONS = {
  plus: ['M8 3v10M3 8h10'],
  folder: ['M2 4.5h4l1.5 1.5H14v6.5H2z'],
  download: ['M8 2.5v8M4.5 7 8 10.5 11.5 7M3 13.5h10'],
  home: ['M2.5 7.5 8 3l5.5 4.5', 'M4 6.5v6.5h8V6.5'],
  close: ['M4 4l8 8M12 4l-8 8'],
  doc: ['M3.5 1.8h6l3 3v9.4h-9z', 'M9.5 1.8v3h3M5.5 8h5M5.5 10.5h5'],
  undo: ['M5.5 3.5 2.5 6.5l3 3', 'M2.5 6.5h7a3.5 3.5 0 0 1 0 7H7'],
  redo: ['M10.5 3.5l3 3-3 3', 'M13.5 6.5h-7a3.5 3.5 0 0 0 0 7H9'],
  pointer: ['M3.5 2.5l9 4.5-4 1.2-1.6 4.3z'],
  rect: ['M2.5 4h11v8h-11z'],
  ellipse: ['M8 3.5c3 0 5.5 2 5.5 4.5S11 12.5 8 12.5 2.5 10.5 2.5 8 5 3.5 8 3.5z'],
  line: ['M3 13 13 3'],
  arrow: ['M3 13 13 3', 'M7 3h6v6'],
  pencil: ['M3 13l1-3.5L11 2.5l2.5 2.5L6.5 12z', 'M9.5 4l2.5 2.5'],
  image: ['M2 3h12v10H2z', 'M2 11l3.5-3.5 3 3 2-2L14 12', 'M10.5 5.5h.01'],
  multi: ['M2 5h6v6H2z', 'M8 2.5h5.5V8H11', 'M5 5V2.5h3'],
};
function icon(name, size) {
  const s = size || 16;
  return sv('svg', { class: 'hico', viewBox: '0 0 16 16', width: s, height: s, fill: 'none', stroke: 'currentColor', 'stroke-width': 1.6, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true', focusable: 'false' },
    ICONS[name].map(d => sv('path', { d })));
}
// Pastille de niveau : icône + mot (« Topo », « Site », « Secteur »).
const lvChip = level => h('span', { class: 'lvchip lv-' + level }, lvIcon(level), h('span', { class: 'lvword' }, LEVELS[level].word));
// Logo de l'application (desktop/build/appicon.svg, sans les traits fins illisibles à cette taille ; comme l'icône
// de l'onglet) : une falaise, une voie et son relais.
const logo = () => sv('svg', { class: 'logo', viewBox: '-1.5 -1.5 99 99', width: 24, height: 24, 'aria-hidden': 'true', focusable: 'false' },
  sv('rect', { width: 96, height: 96, rx: 6, fill: '#faf8f5', stroke: '#1e293b', 'stroke-width': 4 }),
  sv('path', { d: 'm18 24h36l4 10-3 18 4 16-3 12H18z', fill: '#fff', stroke: '#1e293b', 'stroke-width': 5, 'stroke-linejoin': 'round' }),
  sv('path', { d: 'M54 24h20v56H56l3-12-4-16 3-18z', fill: '#e2e8f0', stroke: '#1e293b', 'stroke-width': 4, 'stroke-linejoin': 'round' }),
  sv('path', { d: 'M38 76c-3-14 5-26 2-44', fill: 'none', stroke: '#d95d39', 'stroke-width': 5, 'stroke-linecap': 'round' }),
  sv('circle', { cx: 40, cy: 30, r: 6, fill: '#d95d39', stroke: '#1e293b', 'stroke-width': 2 }),
  sv('path', { d: 'M14 80h66', stroke: '#1e293b', 'stroke-width': 6, 'stroke-linecap': 'round' }));
// Titre de l'onglet : « Ultime atome · Arcenant · Croquis ».
const setTitle = (dirty, ...parts) => { document.title = (dirty ? '● ' : '') + parts.filter(Boolean).join(' · ') + ' · Croquis'; };

// Fil d'Ariane de l'en-tête : items [{ label, href, level }] ; le dernier est la page courante (pas de lien). Il ne
// répète pas ce que l'en-tête montre déjà : le dossier ouvert (« Mes topos »), la liste Topos ou Sites (boutons
// Topos | Sites d'une bibliothèque), la section de la page (onglets). Topo autonome : le topo, déjà nommé par « Mes
// topos », n'y figure qu'en icône, pour remonter depuis un site.
function headCrumbs(items, tabs) {
  const standalone = !!(WS && WS.standalone);
  items = items.filter(it => it.level || it.node || !((it.href === '/edit' || it.href === '/edit/sites') || (!it.href && (it.label === 'Topos' || it.label === 'Sites'))));
  if (tabs && items.length) {
    const last = items[items.length - 1];
    if (!last.level && !last.node && !last.href) items = items.slice(0, -1); // « Informations », « Pages »… : l'onglet actif
  }
  if (standalone) {
    if (items.length && items[0].level === 'topo') items = items.slice(1);
    const t = WS.topos && WS.topos[0];
    if (items.length && t) items = [{ label: t.title || tr('Topo'), href: topoURL(t.slug), level: 'topo', compact: true }, ...items];
  }
  return items;
}
// Choix du site dans le fil d'Ariane, comme celui du secteur : une liste quand la bibliothèque a plusieurs sites
// (null sinon). hrefOf(slug) : la page où aller ; guard : modifications pas encore enregistrées.
function siteSelect(cur, hrefOf, guard) {
  const sites = ((WS && WS.sites) || []).filter(x => !x.error);
  if (sites.length < 2 || !sites.some(x => x.slug === cur)) return null;
  const sel = h('select', { class: 'sitesel', title: tr('Changer de site'), 'aria-label': tr('Site affiché : en choisir un autre'), onchange: () => {
    if (sel.value === cur) return;
    const href = hrefOf(sel.value);
    if (guard && !guard(href)) sel.value = cur;
    else location.href = href;
  } }, sites.map(x => h('option', { value: x.slug, selected: x.slug === cur }, x.name)));
  return sel;
}
// Même onglet (Informations, Pages…) d'un autre site.
const sameSiteTab = other => location.pathname.replace(/^\/edit\/site\/[^/]+/, '/edit/site/' + enc(other)) + location.search;
function crumbNav(items, guard) {
  const lis = items.map((it, i) => {
    const last = i === items.length - 1;
    const inner = it.compact ? [lvIcon(it.level)] : [it.level ? h('span', { class: 'lvico-wrap', title: LEVELS[it.level].word }, lvIcon(it.level)) : null, it.node || h('span', { class: 'cname' }, it.label)];
    const cls = 'crumb' + (it.level ? ' lv-' + it.level : '') + (it.compact ? ' compact' : '');
    // liste de choix (site d'un secteur) avec un lien : l'icône remonte, la liste change de site
    if (it.node && it.href && !last && it.level) return h('li', { class: cls }, h('a', { class: 'lvico-wrap', href: it.href, title: it.label, 'aria-label': it.label,
      onclick: guard ? ev => { if (!guard(it.href)) ev.preventDefault(); } : null }, lvIcon(it.level)), it.node);
    return h('li', { class: cls }, last || !it.href ? h('span', { 'aria-current': last ? 'page' : null }, ...inner)
      : h('a', { href: it.href, title: it.compact ? it.label : null, 'aria-label': it.compact ? it.label : null, onclick: guard ? ev => { if (!guard(it.href)) ev.preventDefault(); } : null }, ...inner));
  });
  return h('nav', { class: 'crumbs', 'aria-label': tr('Fil d\'Ariane') }, h('ol', null, ...lis));
}
// Onglets d'une page : { items: [{ id, label, href }], active } ; extra : contrôle à droite (aperçu d'un site partagé).
function tabBar(t, label, guard, extra) {
  const nav = h('nav', { class: 'tabnav', 'aria-label': label || tr('Sections de la page') }, t.items.map(it => h('a', {
    class: 'ptab', href: it.href, 'aria-current': it.id === t.active ? 'page' : null,
    onclick: guard ? ev => { if (!guard(it.href)) ev.preventDefault(); } : null }, it.label)));
  // téléphone : les onglets défilent sur une ligne ; celui qui est ouvert est en vue
  requestAnimationFrame(() => { const a = nav.querySelector('[aria-current]'); if (a && nav.scrollWidth > nav.clientWidth) nav.scrollLeft = a.offsetLeft - nav.offsetLeft - (nav.clientWidth - a.offsetWidth) / 2; });
  return h('div', { class: 'tabbar' }, nav, extra || null);
}

// ---------- composants communs : boutons, état, en-tête, menu, aide ----------
// Barre de mise en forme d'un champ de texte (Gras, Italique, Lien, Liste) : écrit la syntaxe pour vous, sans qu'il faille la
// connaître. Ctrl+B et Ctrl+I marchent aussi. ta : le <textarea> ; after() : à appeler après chaque changement du texte.
function mdToolbar(ta, after) {
  const apply = fn => { ta.focus(); fn(ta); ta.dispatchEvent(new Event('input', { bubbles: true })); if (after) after(); };
  const wrap = (a, b, ph) => apply(t => {
    const s = t.selectionStart, e = t.selectionEnd, sel = t.value.slice(s, e) || ph;
    t.setRangeText(a + sel + b, s, e, 'select');
    t.setSelectionRange(s + a.length, s + a.length + sel.length);
  });
  const link = () => apply(t => {
    const s = t.selectionStart, e = t.selectionEnd, sel = t.value.slice(s, e) || tr('texte du lien');
    const url = 'https://';
    t.setRangeText('[' + sel + '](' + url + ')', s, e, 'end');
    const u = s + sel.length + 3; t.setSelectionRange(u, u + url.length);
  });
  const list = () => apply(t => {
    const s = t.value.lastIndexOf('\n', t.selectionStart - 1) + 1; let e = t.value.indexOf('\n', t.selectionEnd); if (e < 0) e = t.value.length;
    const lines = t.value.slice(s, e).split('\n').map(l => (/^\s*[-*] /.test(l) ? l : '- ' + l));
    t.setRangeText(lines.join('\n'), s, e, 'select');
  });
  const btn = (label, title, fn, cls) => h('button', { type: 'button', class: 'btn sm mdbtn ' + (cls || ''), title, 'aria-label': title, onclick: fn }, label);
  ta.addEventListener('keydown', ev => {
    if (!(ev.ctrlKey || ev.metaKey) || ev.altKey) return;
    const k = ev.key.toLowerCase();
    if (k === 'b') { ev.preventDefault(); wrap('**', '**', 'texte en gras'); } else if (k === 'i') { ev.preventDefault(); wrap('*', '*', 'texte en italique'); }
  });
  return h('div', { class: 'mdtools', role: 'toolbar', 'aria-label': tr('Mise en forme du texte') },
    btn(tr('Gras'), tr('Gras (Ctrl+B)'), () => wrap('**', '**', 'texte en gras'), 'b'), btn(tr('Italique'), tr('Italique (Ctrl+I)'), () => wrap('*', '*', 'texte en italique'), 'i'),
    btn(tr('Lien'), tr('Insérer un lien'), link), btn(tr('Liste'), tr('Mettre en liste à puces'), list),
    infoTip(tr('Écrivez comme dans un message. Choisissez un mot puis cliquez sur Gras, Italique ou Lien ; Liste met une puce devant chaque ligne. Seuls les liens http, https et mailto sont gardés ; le reste du code est ignoré.'), tr('Aide sur la mise en forme')));
}

// Petit « i » : un clic (ou Entrée) montre une phrase de détail technique, un autre clic ou Échap la referme.
// Sert à garder les noms de fichiers et de champs hors de l'écran principal.
function infoTip(text, label) {
  const pop = h('span', { class: 'tip', role: 'note', hidden: true }, text);
  const b = h('button', { type: 'button', class: 'infobtn', 'aria-label': label || tr('Détail technique'), 'aria-expanded': 'false',
    onclick: ev => { ev.stopPropagation(); const opening = pop.hidden; closeTips(); pop.hidden = !opening; b.setAttribute('aria-expanded', String(opening)); } }, 'i');
  return h('span', { class: 'tipwrap' }, b, pop);
}
function closeTips() {
  for (const p of document.querySelectorAll('.tip:not([hidden])')) { p.hidden = true; const b = p.previousSibling; if (b && b.setAttribute) b.setAttribute('aria-expanded', 'false'); }
}
document.addEventListener('click', closeTips);
document.addEventListener('keydown', ev => { if (ev.key === 'Escape') closeTips(); });

// Bouton icône + libellé. Le libellé se replie (CSS, classes c1…c4 : voir « .apphead » dans edit.css) quand
// l'en-tête est étroit ; le nom accessible et l'infobulle restent. o : { title, id, c, disabled, onclick }.
function ibtn(ico, label, o) {
  o = o || {};
  return h('button', { class: 'btn ib ' + (o.c || ''), id: o.id, title: o.title || label, 'aria-label': o.aria || label, disabled: o.disabled, onclick: o.onclick },
    h('span', { class: 'ico', 'aria-hidden': 'true' }, ico), h('span', { class: 'lb' }, label));
}
function ilink(ico, label, href, o) {
  o = o || {};
  return h('a', { class: 'btn ib ' + (o.c || ''), href, target: '_blank', rel: 'noopener', title: o.title || label, 'aria-label': label + ' (nouvel onglet)' },
    h('span', { class: 'ico', 'aria-hidden': 'true' }, ico), h('span', { class: 'lb' }, label));
}
// Indicateur d'état : texte complet, version courte et simple pastille selon la largeur (CSS) ; lu en entier par les lecteurs d'écran.
// Enregistrement automatique : « Enregistré », « Enregistrement… », « Non enregistré : raison » (voir autosave.js).
const STATUS_TEXT = {
  dirty: ['●', tr('Modifications non enregistrées'), tr('À enregistrer')],
  ok: ['✓', tr('Enregistré'), tr('Enregistré')],
  saving: ['…', tr('Enregistrement…'), tr('Envoi…')],
  pending: ['…', tr('Enregistrement…'), tr('Envoi…')],
  blocked: ['⚠', tr('Non enregistré'), tr('Non enregistré')],
  offline: ['⚠', tr('Non enregistré'), tr('Non enregistré')],
  conflict: ['⚠', tr('Conflit'), tr('Conflit')],
  ro: ['⊘', tr('Lecture seule'), tr('Lecture seule')],
};
function statusEl() {
  return h('span', { class: 'status', role: 'status' }, h('span', { class: 'sd', 'aria-hidden': 'true' }), h('span', { class: 'sl', 'aria-hidden': 'true' }),
    h('span', { class: 'ss', 'aria-hidden': 'true' }), h('span', { class: 'sr' }));
}
// kind : clé de STATUS_TEXT ; text : texte complet à la place du texte par défaut (la raison d'un « Non enregistré »)
function setStatus(el, kind, text) {
  const [g, long, short] = STATUS_TEXT[kind];
  const warn = kind === 'blocked' || kind === 'offline' || kind === 'conflict';
  el.className = 'status ' + (kind === 'ok' ? 'ok' : kind === 'dirty' ? 'dirty' : warn ? 'warn' : kind === 'saving' || kind === 'pending' ? 'busy' : '');
  const full = text || long;
  el.title = full;
  el.children[0].textContent = g; el.children[1].textContent = full; el.children[2].textContent = short; el.children[3].textContent = full;
}
// Annuler / Rétablir : icône seule (nom accessible et infobulle)
// (flèches dessinées en SVG : les caractères ↶ ↷ sont minuscules dans la plupart des polices)
const arrowIco = d => sv('svg', { class: 'hico', viewBox: '0 0 16 16', width: 18, height: 18, fill: 'none', stroke: 'currentColor', 'stroke-width': 1.8, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true', focusable: 'false' },
  sv('path', { d: d[0] }), sv('path', { d: d[1] }));
// « (Ctrl+Z) » d'un message : sur un écran tactile, sans clavier, c'est le bouton ↶ qui annule
const undoHint = s => (window.matchMedia && matchMedia('(pointer: coarse)').matches ? s.replace('(Ctrl+Z)', tr('(bouton ↶)')) : s);
const undoBtn = fn => ibtn(arrowIco(['M5.5 3.5L2.5 6.5l3 3', 'M2.8 6.5H9.5a3.5 3.5 0 0 1 0 7H7']), tr('Annuler'), { c: 'c0', aria: tr('Annuler la dernière modification'), title: tr('Annuler (Ctrl+Z)'), onclick: fn });
const redoBtn = fn => ibtn(arrowIco(['M10.5 3.5l3 3-3 3', 'M13.2 6.5H6.5a3.5 3.5 0 0 0 0 7H9']), tr('Rétablir'), { c: 'c0', title: tr('Rétablir (Ctrl+Maj+Z)'), onclick: fn });

// En-tête commun à toutes les pages, toujours dans le même ordre : marque « Topo », navigation Topos | Sites, contrôles
// de la page (o.controls), ressort, état d'enregistrement, annuler / rétablir, « Aperçu » (menu), aide ;
// puis le fil d'Ariane (o.crumbs, avec o.crumbExtra à droite) et les onglets (o.tabs). Il n'y a plus de bouton
// Enregistrer : tout s'enregistre tout seul (Ctrl+S force).
// o : { active ('topos' | 'sites'), guard, controls[], status, undo, redo, web (chemin sur la page web du topo ; défaut « / »
// quand la page a un topo ; null : aucun lien), pv (aperçu PDF attaché : voir PV.attach), sector (aide du secteur),
// previewItems (entrées ajoutées au menu Aperçu), crumbs, crumbExtra, tabs, tabsLabel }.
// PDF complet du topo. Avec --pdf, le serveur le tient à jour : on l'ouvre. Sinon il est construit à la demande
// (POST /api/pdf, 10 à 30 s) ; une seule construction à la fois, un deuxième clic attend la même.
// application Android : rien ne se construit sur l'appareil, « Publier » le fait faire par GitHub (publish_remote.go)
const noBuild = () => !!((topo && topo.remote) || (WS && WS.remote));
const fullPDFAvailable = () => !!(topo && CTX.topo && (topo.pdf || topo.typst));
// langues publiées du topo, la principale d'abord (une seule : topo monolingue)
const topoLangs = () => (topo && topo.langs && topo.langs.length ? topo.langs : [topo && topo.lang || 'fr']);
let pdfRun = null;
// PDF complet dans une autre langue publiée : toujours construit à la demande (POST /api/pdf {lang})
function langPDF(lang) { return builtPDF({ lang }); }
// fascicule des voies choisies d'un site : construit à la demande (POST /api/pdf {booklet}), sans publication
function bookletPDF(site, lang) { return builtPDF(lang ? { booklet: site, lang } : { booklet: site }); }
// affiche d'un site : construite à la demande, comme le fascicule
function posterPDF(site, lang) { return builtPDF(lang ? { poster: site, lang } : { poster: site }); }
function builtPDF(req) {
  const tab = window.open('', '_blank');
  if (tab) { tab.opener = null; try { tab.document.title = 'PDF'; tab.document.body.textContent = tr('Construction du PDF…'); } catch (e) { /* onglet fermé */ } }
  if (pdfRun) { toast(tr('Une construction de PDF est déjà en cours…')); if (tab) tab.close(); return Promise.resolve(); }
  const t0 = Date.now();
  const bar = h('div', { class: 'pdfbusy', role: 'status' }, h('span', { class: 'pvdot', 'aria-hidden': 'true' }), h('span', null, tr('Construction du PDF… 0 s')));
  document.body.append(bar);
  const tick = setInterval(() => { bar.lastChild.textContent = tr('Construction du PDF… ') + Math.round((Date.now() - t0) / 1000) + ' s'; }, 500);
  pdfRun = api('/api/pdf', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(req) })
    .finally(() => { clearInterval(tick); bar.remove(); pdfRun = null; });
  return pdfRun.then(res => {
    if (tab && !tab.closed) tab.location.href = ctxURL(res.url); else window.open(ctxURL(res.url), '_blank', 'noopener');
  }, e => {
    try { if (tab) tab.close(); } catch (x) { /* ignoré */ }
    toast(tr('PDF : ') + e.message, 'err');
  });
}
function fullPDF() {
  // l'onglet s'ouvre tout de suite (un clic ; après la construction le navigateur pourrait bloquer l'ouverture)
  const tab = window.open('', '_blank');
  const say = msg => { try { if (tab) { tab.document.title = 'PDF'; tab.document.body.textContent = msg; } } catch (e) { /* onglet fermé */ } };
  if (topo.pdf) {
    if (tab) { tab.opener = null; tab.location.href = previewURL('/topo.pdf'); }
    return Promise.resolve();
  }
  if (tab) tab.opener = null;
  say(tr('Construction du PDF…'));
  if (!pdfRun) {
    const t0 = Date.now();
    const bar = h('div', { class: 'pdfbusy', role: 'status' }, h('span', { class: 'pvdot', 'aria-hidden': 'true' }), h('span', null, tr('Construction du PDF… 0 s')));
    document.body.append(bar);
    const tick = setInterval(() => { bar.lastChild.textContent = tr('Construction du PDF… ') + Math.round((Date.now() - t0) / 1000) + ' s'; }, 500);
    pdfRun = api('/api/pdf', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' })
      .finally(() => { clearInterval(tick); bar.remove(); pdfRun = null; });
  }
  return pdfRun.then(res => {
    if (tab && !tab.closed) tab.location.href = previewURL(res.url); else window.open(previewURL(res.url), '_blank', 'noopener');
  }, e => {
    try { if (tab) tab.close(); } catch (x) { /* ignoré */ }
    toast(tr('PDF : ') + e.message, 'err');
  });
}
// PDF pour une imprimerie (reliure dos carré collé) : pages intérieures et couverture à plat, construites à la demande
// (POST /api/print) puis téléchargées d'un coup (archive zip). Jamais publiées avec le site.
const PRINT_KEY = 'topo.print.';
const mmVal = s => { const t = String(s).trim().replace(',', '.'); return t === '' ? 0 : (/^\d+(\.\d+)?$/.test(t) ? parseFloat(t) : NaN); };
let printRun = null;
// papiers intérieurs courants : épaisseur d'une feuille (mm, valeurs moyennes ; l'imprimeur donne la sienne)
const PRINT_PAPERS = [
  [0.1, tr('Couché mat 115 g — le plus courant pour un topo en couleurs')],
  [0.09, tr('Couché brillant 115 g')],
  [0.12, tr('Couché mat 135 g')],
  [0.13, tr('Couché mat 150 g')],
  [0.11, tr('Offset 90 g (papier non couché)')],
  [0.14, tr('Offset 120 g')],
];
async function printDialog() {
  if (printRun) { toast(tr('Préparation pour l\'imprimerie déjà en cours…')); return; }
  let saved = {};
  try { saved = JSON.parse(localStorage.getItem(PRINT_KEY + CTX.topo) || '{}') || {}; } catch (e) { /* stockage indisponible */ }
  const x4 = h('input', { type: 'checkbox', checked: !!(saved.pdfx && topo.gs), disabled: !topo.gs });
  const known = PRINT_PAPERS.some(([v]) => v === saved.paper);
  // papier : une liste, ou « Autre » et l'épaisseur d'une feuille
  const paperSel = h('select', { 'aria-label': tr('Papier des pages intérieures') },
    ...PRINT_PAPERS.map(([v, label]) => h('option', { value: String(v), selected: (saved.paper || 0.1) === v }, label)),
    h('option', { value: 'other', selected: !!saved.paper && !known }, tr('Autre papier…')));
  const paperMM = h('input', { type: 'text', value: saved.paper && !known ? decimal(saved.paper) : decimal('0.1'), autocomplete: 'off', 'aria-label': tr('Épaisseur d\'une feuille en mm') });
  const paperOther = h('label', { class: 'dlgfield', hidden: known || !saved.paper }, tr('Épaisseur d\'une feuille, en mm'), paperMM);
  // dos : calculé, sauf si l'imprimeur a donné sa valeur
  const hasSpine = h('input', { type: 'checkbox', checked: !!saved.spine });
  const spineIn = h('input', { type: 'text', value: saved.spine ? decimal(saved.spine) : '', placeholder: tr('par exemple 8,4'), autocomplete: 'off', 'aria-label': tr('Épaisseur du dos en mm') });
  const spineBox = h('label', { class: 'dlgfield', hidden: !saved.spine }, tr('Épaisseur du dos donnée par l\'imprimeur, en mm'), spineIn);
  const paperVal = () => (paperSel.value === 'other' ? mmVal(paperMM.value) : +paperSel.value);
  const spineVal = () => (hasSpine.checked ? mmVal(spineIn.value) : 0);
  // topo publié en plusieurs langues : les fichiers d'une seule, mis en page à part
  const langs = topoLangs();
  const langSel = langs.length > 1 ? h('select', { 'aria-label': tr('Langue') },
    langs.map(l => h('option', { value: l, selected: l === (saved.lang || langs[0]) }, langName(l)))) : null;
  const v = await dialog({
    title: tr('Fichiers pour l\'imprimerie'), confirm: tr('Préparer et télécharger'), wide: true,
    body: ctl => {
      const sync = () => { paperOther.hidden = paperSel.value !== 'other'; spineBox.hidden = !hasSpine.checked; ctl.sync(); };
      paperSel.onchange = sync; paperMM.oninput = sync; hasSpine.onchange = () => { sync(); if (hasSpine.checked) spineIn.focus(); }; spineIn.oninput = sync;
      return [
        h('p', null, tr('Pour une reliure dos carré collé : les pages intérieures (fond perdu de 3 mm, marge de reliure, nombre de pages pair, images en haute définition) et la couverture à plat (4e de couverture, dos, 1re), avec un récapitulatif à transmettre à l\'imprimeur. Une archive zip, rien n\'est publié.')),
        langSel ? h('label', { class: 'dlgfield' }, tr('Langue'), langSel) : null,
        h('h3', { class: 'dlgsub' }, tr('Le dos du livre')),
        h('p', { class: 'note' }, tr('Sa largeur dépend du nombre de pages et du papier : choisissez le papier prévu, topo calcule le dos. Si vous ne savez pas, gardez le premier choix. ') +
          tr('Quand l\'imprimeur vous annonce l\'épaisseur exacte (dans son devis ou son gabarit de couverture), donnez-la : seule la couverture change.')),
        h('label', { class: 'dlgfield' }, tr('Papier des pages intérieures'), paperSel),
        paperOther,
        h('label', { class: 'dlgcheck' }, hasSpine, tr(' L\'imprimeur m\'a donné l\'épaisseur du dos')),
        spineBox,
      ];
    },
    after: () => [h('h3', { class: 'dlgsub' }, tr('Couleurs')),
      h('label', { class: 'dlgcheck' }, x4, tr(' Aussi en PDF/X-4 CMJN (seulement si l\'imprimerie l\'exige)')),
      topo.gs ? null : h('p', { class: 'note' }, tr('Ghostscript est introuvable sur cette machine : seulement en RVB (la plupart des imprimeurs le convertissent eux-mêmes).'))],
    valid: () => { const sp = spineVal(), pa = paperVal(); return (!hasSpine.checked || (sp > 0 && sp <= 100)) && pa >= 0.03 && pa <= 1; },
  });
  if (!v) return;
  const req = { spine: spineVal(), paper: paperVal(), pdfx: x4.checked };
  if (langSel && langSel.value !== langs[0]) req.lang = langSel.value;
  try { localStorage.setItem(PRINT_KEY + CTX.topo, JSON.stringify(req)); } catch (e) { /* stockage indisponible */ }
  const t0 = Date.now();
  const bar = h('div', { class: 'pdfbusy', role: 'status' }, h('span', { class: 'pvdot', 'aria-hidden': 'true' }), h('span', null, tr('Préparation pour l\'imprimerie… 0 s')));
  document.body.append(bar);
  const tick = setInterval(() => { bar.lastChild.textContent = tr('Préparation pour l\'imprimerie… ') + Math.round((Date.now() - t0) / 1000) + ' s'; }, 500);
  printRun = api('/api/print', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(req) })
    .finally(() => { clearInterval(tick); bar.remove(); printRun = null; });
  try {
    const res = await printRun;
    const a = h('a', { href: ctxURL(res.url), download: res.name, hidden: true });
    document.body.append(a); a.click(); a.remove();
    // le récapitulatif : ce que l'imprimeur demandera (format, pages, dos, taille de la couverture)
    await dialog({ title: tr('Fichiers prêts'), confirm: tr('Fermer'), hideCancel: true, wide: true, body: [
      h('p', null, tr('L\'archive {0} est téléchargée : ', res.name) + trn(res.pages, '{0} page intérieure', '{0} pages intérieures', res.pages) + tr(', dos de ') + Number(res.spine).toLocaleString(LOCALE) + ' mm.'),
      h('pre', { class: 'printspec' }, res.spec || ''),
      // photos que le papier montrerait floues : à dire avant l'envoi à l'imprimeur
      ...((res.low || []).length ? [h('h3', { class: 'dlgsub' }, trn(res.low.length, '{0} photo sera floue sur le papier', '{0} photos seront floues sur le papier', res.low.length)),
        h('p', { class: 'note' }, tr('Leur fichier est trop petit pour leur taille imprimée. Remplacez-les par l\'original de l\'appareil photo, ou montrez-les plus petites.')),
        h('ul', { class: 'printlow' }, res.low.map(l => h('li', null, h('strong', null, l.sector), l.photo && l.photo !== l.sector ? ', ' + l.photo : '',
          h('span', { class: 'note' }, ' ' + tr('{0} pixels de large, il en faudrait {1}', l.width.toLocaleString(LOCALE), l.want.toLocaleString(LOCALE))))))] : []),
      h('p', { class: 'note' }, req.spine ? tr('Le dos a l\'épaisseur que vous avez donnée.')
        : tr('Le dos est calculé d\'après le papier choisi. Si l\'imprimeur annonce une autre épaisseur, refaites les fichiers avec sa valeur : seule la couverture change.')),
    ] });
  } catch (e) { toast(tr('Imprimerie : ') + e.message, 'err'); }
}
// Site à télécharger, sans compte ni publication : construit comme « Publier » (POST /api/export-site), puis
// téléchargé d'un coup (archive zip) ; on dépose son contenu chez l'hébergeur web de son choix.
let exportRun = null;
const siteExportAvailable = () => !!(topo && CTX.topo && !(WS && WS.hosted) && !noBuild());
async function siteExport() {
  if (exportRun) { toast(tr('Préparation du site déjà en cours…')); return; }
  const withPDF = h('input', { type: 'checkbox', checked: !!topo.typst, disabled: !topo.typst });
  const v = await dialog({
    title: tr('Télécharger le site'), confirm: tr('Préparer et télécharger'),
    body: [
      h('p', null, tr('Le site web du topo, prêt à mettre en ligne, dans une archive zip. Pas besoin de compte : rien n\'est publié.')),
      h('label', { class: 'dlgcheck' }, withPDF, tr(' Joindre le PDF du topo (lien de téléchargement sur le site ; plus long)')),
      topo.typst ? null : h('p', { class: 'note' }, tr('typst est introuvable sur cette machine : le site sera sans PDF.')),
    ],
  });
  if (!v) return;
  const t0 = Date.now();
  const bar = h('div', { class: 'pdfbusy', role: 'status' }, h('span', { class: 'pvdot', 'aria-hidden': 'true' }), h('span', null, tr('Préparation du site… 0 s')));
  document.body.append(bar);
  const tick = setInterval(() => { bar.lastChild.textContent = tr('Préparation du site… ') + Math.round((Date.now() - t0) / 1000) + ' s'; }, 500);
  exportRun = api('/api/export-site', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ pdf: withPDF.checked }) })
    .finally(() => { clearInterval(tick); bar.remove(); exportRun = null; });
  try {
    const res = await exportRun;
    const a = h('a', { href: ctxURL(res.url), download: res.name, hidden: true });
    document.body.append(a); a.click(); a.remove();
    await dialog({ title: tr('Site prêt'), confirm: tr('Fermer'), hideCancel: true, body: [
      h('p', null, 'L\'archive ' + res.name + tr(' est téléchargée (') + trn(res.files, '{0} fichier', '{0} fichiers', res.files) + ').'),
      h('p', { class: 'note' }, tr('Décompressez-la, puis déposez le contenu de son dossier chez n\'importe quel hébergeur web : index.html est la page d\'accueil du topo. Pour le mettre en ligne en un clic et le sauvegarder, utilisez plutôt « Publier ».')),
    ] });
  } catch (e) { toast(tr('Site : ') + e.message, 'err'); }
}
// fascicules des voies choisies : une entrée par site qui en a
const bookletSites = () => (fullPDFAvailable() && topo.typst ? (topo.sites || []).filter(st => st.booklet) : []);
// un fascicule par site et par langue publiée (la principale d'abord)
const bookletLangs = () => topoLangs().map((l, i) => i ? l : '');
const bookletLabel = (st, l) => l ? tr('Fascicule (site {0}) en {1}', st.name, langName(l)) : tr('Fascicule (site {0})', st.name);
// version « 1955 » du topo complet, proposée en plus de son style (réglage de la page Apparence)
const pdf1955 = lang => builtPDF(lang ? { v1955: true, lang } : { v1955: true });
const items1955 = () => (fullPDFAvailable() && topo.typst && topo.version1955 ? bookletLangs().map(l => ({ label: l ? tr('PDF version 1955 en {0}', langName(l)) : tr('PDF version 1955'), note: tr('falaises dessinées, construit à la demande'), onclick: () => pdf1955(l) })) : []);
const bookletItems = () => bookletSites().flatMap(st => bookletLangs().map(l => ({ label: bookletLabel(st, l), note: tr('voies choisies, construit à la demande'), onclick: () => bookletPDF(st.slug, l) })));
const posterItems = () => (fullPDFAvailable() && topo.typst ? (topo.sites || []).filter(st => st.poster) : []).flatMap(st => bookletLangs().map(l => ({
  label: l ? tr('Affiche (site {0}) en {1}', st.name, langName(l)) : tr('Affiche (site {0})', st.name), note: tr('à imprimer, construite à la demande'), onclick: () => posterPDF(st.slug, l) })));
function previewMenu(o, web, asItems) { // asItems : les lignes seules, pour un autre menu
  if (noBuild()) web = null;
  const online = noBuild() && topo && CTX.topo ? topo.siteURL : '';
  const items = () => [
    online ? { label: tr('Voir le site en ligne'), note: tr('dans le navigateur'), onclick: () => window.open(online, '_blank', 'noopener') } : null,
    // le bouton « PDF » de la barre fait la même chose : l'entrée ne sert que s'il est caché (téléphone)
    o.pv && !o.pv.offsetParent ? { label: PV.isOpen() ? tr('Masquer l\'aperçu PDF') : tr('Aperçu PDF à côté de la page'), note: tr('raccourci : P'), onclick: () => PV.toggle() } : null,
    web == null ? null : { label: tr('Voir la page web'), note: tr('dans un nouvel onglet'), onclick: () => window.open(previewURL(web), '_blank', 'noopener') },
    // topo publié en plusieurs langues : la même page dans chaque autre langue (sous /<langue>/)
    ...(web == null ? [] : topoLangs().slice(1).map(l => ({ label: tr('Voir la page web en ') + langName(l), note: tr('dans un nouvel onglet'),
      onclick: () => window.open(previewURL('/' + l + (web.startsWith('/') ? web : '/' + web)), '_blank', 'noopener') }))),
    fullPDFAvailable() ? { label: tr('PDF complet'), note: topo.pdf ? tr('toutes les pages') : tr('construit à la demande'), onclick: () => fullPDF() } : null,
    ...(fullPDFAvailable() && topo.typst ? topoLangs().slice(1).map(l => ({ label: tr('PDF complet en ') + langName(l), note: tr('construit à la demande'), onclick: () => langPDF(l) })) : []),
    ...items1955(),
    ...bookletItems(),
    ...posterItems(),
    (fullPDFAvailable() && topo.typst) || siteExportAvailable() ? '-' : null,
    fullPDFAvailable() && topo.typst ? { label: tr('Pour l\'imprimerie…'), note: tr('fichiers à télécharger'), onclick: () => printDialog() } : null,
    siteExportAvailable() ? { label: tr('Télécharger le site…'), note: tr('archive zip, sans compte'), onclick: () => siteExport() } : null,
    ...(o.previewItems ? ['-', ...o.previewItems()] : []),
  ].filter(Boolean);
  if (asItems) return items();
  if (!items().length) return null;
  return h('span', { class: 'kebabbox' }, kebab(tr('Aperçu'), items, { text: [sv('svg', { class: 'hico', viewBox: '0 0 16 16', width: 16, height: 16, fill: 'none', stroke: 'currentColor', 'stroke-width': 1.7, 'stroke-linejoin': 'round', 'aria-hidden': 'true', focusable: 'false' },
    sv('path', { d: 'M1.5 8S4 3.5 8 3.5 14.5 8 14.5 8 12 12.5 8 12.5 1.5 8 1.5 8z' }), sv('circle', { cx: 8, cy: 8, r: 2 })), h('span', { class: 'lb' }, tr('Aperçu')), h('span', { class: 'caret' }, ' ▾')], cls: 'btn ib previewbtn', title: tr('Voir le résultat : aperçu PDF, page web, PDF complet') }));
}
// Groupe de l'en-tête : rien s'il est vide.
function hgroup(cls, ...kids) {
  kids = kids.filter(Boolean);
  return kids.length ? h('span', { class: 'hgroup ' + cls }, ...kids) : null;
}
// Bouton « Publier » de l'en-tête (pages d'un topo) : données et site sur GitHub, ou site en ligne (service hébergé).
function publishButton(quiet) { // quiet : pas l'action principale de la page (secteur : « Nouvelle voie »)
  if (!CTX.topo) return null;
  const hosted = !!(WS && WS.hosted);
  if (!hosted) setTimeout(pubBadgeRefresh, 0); // pastille : modifications pas encore publiées
  return h('button', { class: 'btn pubbtn' + (quiet ? '' : ' primary'), type: 'button', title: hosted ? tr('Publier le site en ligne') : tr('Publier le site et sauvegarder les données'), onclick: () => publishDialog() }, tr('Publier'));
}
// Erreur de construction de la page web, en clair : « topo invalide : erreur: 01-x.yaml: image introuvable: sites/a/images/p.jpg »
// devient « Image introuvable dans le secteur 01-x : sites/a/images/p.jpg », avec un lien vers le secteur. Le texte brut
// reste en infobulle.
function buildMessage(raw) {
  let m = String(raw || '').replace(/^topo invalide\s*:\s*/i, '').replace(/^erreur\s*:\s*/i, '');
  let link = null, short;
  const img = /^(?:([a-z0-9-]+)\/)?([^\s:/]+)\.yaml\s*:\s*image introuvable\s*:\s*(\S+)/i.exec(m);
  if (img) {
    const site = img[1] || (/sites\/([a-z0-9-]+)\//.exec(img[3]) || [])[1];
    short = tr('Image introuvable dans le secteur « {0} »', img[2]);
    m = tr('Une image est introuvable dans le secteur « {0} » : {1}. Ajoutez le fichier, ou changez la photo dans le secteur.', img[2], img[3]);
    if (site) link = { label: tr('Ouvrir le secteur'), href: secURL(site, img[2]) };
  } else if (/introuvable/i.test(m)) {
    short = tr('Un fichier est introuvable');
    m = tr('Un fichier est introuvable : ') + m;
  } else {
    short = tr('La page web ne peut pas être construite');
    m = tr('La page web ne peut pas être construite : ') + m;
  }
  return { text: m, short, link };
}
// Une ligne : le problème en bref, le lien qui le règle, le détail à déplier.
function buildBanner(raw) {
  const b = buildMessage(raw);
  return h('details', { class: 'banner buildbanner', title: String(raw) },
    h('summary', null, h('span', { class: 'bbico', 'aria-hidden': 'true' }, '⚠'), h('span', { class: 'bbtext' }, b.short),
      b.link ? h('a', { class: 'bblink', href: b.link.href }, b.link.label + ' ›') : null, h('span', { class: 'bbmore' }, tr('Détails'))),
    h('p', null, b.text));
}
// Menu « Mes topos » (GET /api/switch) : passer à un autre dossier (application, croquis serve) ou à un
// autre espace (service hébergé) sans quitter l'éditeur. La liste est relue à chaque ouverture du menu.
let PLACES = null;
function loadPlaces() { return api('/api/switch').then(p => { PLACES = p; return p; }).catch(() => PLACES); }
// Passer à un autre dossier (menu « Mes topos », fenêtre Compte) : POST /api/switch/<act>, puis la page suivante.
async function switchGo(guard, act, body, label) {
  if (guard && !guard('/edit')) return;
  const veil = h('div', { class: 'switchveil', role: 'status' }, h('p', null, label || tr('Ouverture…')));
  document.body.append(veil);
  let r;
  try { r = await jsonPost('/api/switch/' + act, body); } catch (e) { veil.remove(); toast(e.message, 'err'); return; }
  if (!r || r.url == null) { veil.remove(); return; }
  if (r.url === '') { // la fenêtre de l'application change d'elle-même ; annulé si rien ne se passe
    setTimeout(() => veil.remove(), 15000);
    return;
  }
  // croquis serve : le même serveur redémarre sur l'autre dossier ; on attend qu'il réponde
  const t0 = Date.now();
  await new Promise(res => setTimeout(res, 600));
  const probe = r.url === '/' ? '/action/places' : '/api/workspace'; // accueil, ou éditeur
  while (Date.now() - t0 < 30000) {
    try { const x = await fetch(probe, { cache: 'no-store' }); if (x.ok) break; } catch (e) { /* redémarrage */ }
    await new Promise(res => setTimeout(res, 400));
  }
  location.href = r.url;
}
function placesButton(guard) {
  if (!WS || !WS.switch) return null;
  if (!PLACES) loadPlaces();
  const go = (act, body, label) => switchGo(guard, act, body, label);
  const MAX_RECENT = 8; // topos affichés en plus de l'ouvert ; le reste se déplie sous « N autres »
  const hosted = !!(WS && WS.hosted);
  const items = () => {
    const p = PLACES || { items: [] };
    // dossier à part : titre, puis dossier (dialogue du système, ou chemin proposé sous le dossier parent)
    const create = async (kind, what) => {
      const base = p.parent ? p.parent.replace(/\/+$/, '') + '/' : '';
      const fields = [{ label: kind === 'topo' ? tr('Titre du topo') : tr('Nom de la bibliothèque'), value: '' }];
      if (!p.browse && !p.new_named) fields.push({ label: tr('Dossier (vide ou absent ; par défaut : d\'après le titre)'), value: base });
      const v = await dialog({ title: what, confirm: p.browse && !p.new_named ? tr('Choisir le dossier…') : tr('Créer'), fields, valid: v => !!v[0].trim(),
        body: p.root ? [h('p', { class: 'note' }, tr('Rangé dans ') + p.root + tr(', dans un dossier nommé d\'après le titre.'))] : [] });
      if (!v) return;
      let path = p.browse || p.new_named ? '' : v[1].trim();
      if (!p.browse && !p.new_named && (path === '' || path === base || path.endsWith('/'))) path = (path || base) + slugOf(v[0]);
      go('new', { kind, path, title: v[0].trim() }, tr('Création de « {0} »…', v[0].trim()));
    };
    // une ligne par topo : son titre, et dessous son dossier abrégé (chemin entier en infobulle) ; hébergé : le rôle.
    // Le topo ouvert est coché (menuitemradio) ; un clic dessus referme le menu.
    const place = it => ({ mrow: true, radio: !!it.current, ic: it.current ? '✓' : '', cls: it.current ? 'strong cur' : '',
      label: it.name, sub: hosted ? null : shortDir(it.detail), hint: hosted ? it.detail : null, title: hosted ? null : it.detail,
      onclick: it.current ? null : () => (it.url ? (location.href = it.url) : go('open', { path: it.id }, tr('Ouverture de « {0} »…', it.name))) });
    const cur = p.items.find(it => it.current) || (WS ? { current: true, name: WS.name || tr('Topos'), detail: '' } : null);
    const live = p.items.filter(it => !it.current && !it.missing), missing = p.items.filter(it => it.missing && !it.current);
    const out = [];
    // 1. les topos : l'ouvert d'abord, puis les autres (dossier des topos et récents qui existent encore)
    out.push({ heading: hosted ? tr('Mes espaces') : tr('Mes topos') });
    if (cur) out.push(place(cur));
    live.slice(0, MAX_RECENT).forEach(it => out.push(place(it)));
    const rest = live.slice(MAX_RECENT);
    if (rest.length) out.push({ group: { label: tr('Autres ') + (hosted ? 'espaces' : 'topos'), items: rest.map(place) }, label: trn(rest.length, '{0} autre', '{0} autres', rest.length) });
    // 2. dossiers disparus : repliés ; un clic en retire un de la liste
    const forget = async list => { for (const it of list) await jsonPost('/api/switch/forget', { path: it.id }).catch(() => {}); loadPlaces(); };
    if (missing.length) out.push({ group: { label: tr('Dossiers introuvables'), items: [
      ...missing.map(it => ({ mrow: true, cls: 'gone', label: it.name, sub: shortDir(it.detail), title: it.detail, hint: tr('Retirer'),
        onclick: () => { forget([it]); toast(tr('« {0} » retiré de la liste', it.name)); } })),
      missing.length > 1 ? { mrow: true, label: tr('Les retirer tous de la liste'), onclick: () => forget(missing) } : null,
    ].filter(Boolean) }, label: trn(missing.length, '{0} dossier introuvable', '{0} dossiers introuvables', missing.length) });
    // 4. actions : d'abord celles qu'on veut presque toujours, le reste sous « Plus »
    const acts = [], more = [];
    const lib = WS && !WS.standalone && typeof createTopoFlow === 'function';
    if (lib) acts.push({ mrow: true, ic: 'plus', cls: 'strong', label: tr('Nouveau topo dans « {0} »…', WS.name || tr('cette bibliothèque')), onclick: async () => { const sl = await createTopoFlow(); if (sl) location.href = topoURL(sl); } });
    if (p.new) (lib ? more : acts).push({ mrow: true, ic: lib ? '' : 'plus', cls: lib ? '' : 'strong', label: lib ? tr('Nouveau topo à part…') : tr('Nouveau topo…'), onclick: () => create('topo', tr('Nouveau topo')) });
    if (p.browse) acts.push({ mrow: true, ic: 'folder', label: tr('Ouvrir un dossier…'), onclick: () => go('open', { path: '' }) });
    else if (p.open_path) acts.push({ mrow: true, ic: 'folder', label: tr('Ouvrir un dossier…'), onclick: async () => {
      const v = await dialog({ title: tr('Ouvrir un dossier'), confirm: tr('Ouvrir'), fields: [{ label: tr('Chemin du topo ou de la bibliothèque'), value: p.parent ? p.parent + '/' : '' }], valid: v => !!v[0].trim() });
      if (v) go('open', { path: v[0] });
    } });
    if (p.clone) acts.push({ mrow: true, ic: 'download', label: tr('Ouvrir depuis un compte en ligne…'), sub: tr('GitHub, Codeberg ou Forgejo'), title: tr('Un topo sauvegardé sur GitHub, Codeberg ou votre serveur Forgejo'), onclick: () => cloneDialog(p, go) });
    if (p.new) more.push({ mrow: true, label: tr('Nouvelle bibliothèque…'), onclick: () => create('library', tr('Nouvelle bibliothèque')) });
    if (p.root_set) more.push({ mrow: true, label: tr('Dossier des topos…'), title: tr('Actuellement : ') + p.root, onclick: async () => {
      let path = '';
      if (!p.browse) {
        const v = await dialog({ title: tr('Dossier des topos'), confirm: tr('Choisir'), fields: [{ label: tr('Dossier où sont rangés vos topos (créé s\'il n\'existe pas)'), value: p.parent || '' }], valid: v => !!v[0].trim() });
        if (!v) return;
        path = v[0].trim();
      }
      try { PLACES = await jsonPost('/api/switch/root', { path }); toast(tr('Dossier des topos : ') + PLACES.root); } catch (e) { toast(e.message, 'err'); }
    } });
    if (more.length < 2) acts.push(...more); // « Plus » pour au moins deux actions ; une seule s'affiche directement
    if (acts.length) out.push('-', ...acts);
    // 5. ligne du bas : accueil et « Plus » ; hébergé : la page du compte
    const foot = [];
    if (p.home_page) foot.push({ mrow: true, ic: 'home', label: tr('Tous mes topos'), title: tr('Accueil : tous vos topos, en ligne et sur cette machine'), onclick: () => go('home', {}, tr('Retour à l\'accueil…')) });
    if (p.home) foot.push({ mrow: true, ic: 'home', label: tr('Tous mes espaces'), hint: '↗', onclick: () => { location.href = p.home; } });
    if (more.length >= 2) foot.push({ group: { label: tr('Plus'), trail: true, items: more }, label: tr('Plus') });
    if (foot.length) out.push('-', foot.length > 1 ? { row: foot } : foot[0]);
    return out;
  };
  const name = (WS && WS.name) || tr('Topos');
  const folder = sv('svg', { class: 'hico', viewBox: '0 0 16 16', width: 16, height: 16, fill: 'none', stroke: 'currentColor', 'stroke-width': 1.6, 'stroke-linejoin': 'round', 'aria-hidden': 'true', focusable: 'false' },
    sv('path', { d: 'M1.8 4.2a1 1 0 0 1 1-1h3.4l1.4 1.6h5.6a1 1 0 0 1 1 1v6.9a1 1 0 0 1-1 1H2.8a1 1 0 0 1-1-1z' }));
  const btn = kebab(hosted ? tr('Mes espaces') : tr('Mes topos'), items, { cls: 'btn ib placesbtn', menuCls: 'placesmenu', title: (hosted ? tr('Mes espaces : ') : tr('Mes topos : ')) + name + tr(' (changer de dossier ou d\'espace)'), text: [folder, h('span', { class: 'lb placesname' }, name), h('span', { class: 'caret' }, ' ▾')] });
  btn.addEventListener('pointerenter', () => loadPlaces(), { once: true });
  btn.addEventListener('focus', () => loadPlaces(), { once: true });
  return h('span', { class: 'kebabbox placesbox' }, btn);
}
// shortDir : dossier affiché sous le titre d'un topo : « ~/Topos/beaunois » tel quel, un long chemin réduit à ses
// derniers dossiers (« …/chemin/falaise ») ; le chemin entier reste en infobulle.
function shortDir(d) {
  d = String(d || '');
  if (d.length <= 34) return d;
  const parts = d.split('/').filter(Boolean);
  let tail = parts.pop() || d;
  while (parts.length && tail.length + parts[parts.length - 1].length < 30) tail = parts.pop() + '/' + tail;
  return '…/' + tail;
}
// slugOf : nom de dossier tiré d'un titre (« Les Dentelles » : les-dentelles).
const slugOf = t => t.normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '') || 'topo';
// Copie d'un dépôt (compte connecté : sa liste ; sinon une adresse), puis ouverture.
// « Ouvrir depuis un compte en ligne » : l'assistant partagé (openrepo.js) dans une fenêtre de l'éditeur.
function cloneDialog(p, go) {
  const named = !!p.root; // dossier des topos : la copie s'y range, au nom du dépôt
  const prev = document.activeElement;
  let w = null;
  const close = () => { w.destroy(); document.removeEventListener('keydown', onkey, true); box.remove(); if (prev && prev.focus) prev.focus(); };
  const onkey = ev => { if (ev.key === 'Escape') { ev.preventDefault(); ev.stopPropagation(); close(); } };
  w = topoOpenRepo({
    base: '/api', cls: { btn: 'btn', primary: 'btn primary', note: 'note', err: 'puberr', link: 'linkbtn' },
    parent: { need: !named && !p.browse, value: p.parent || '' },
    rootNote: named ? tr('La copie sera rangée dans ') + p.root + '.' : '',
    onClone: (repo, parent) => { close(); go('clone', { repo, parent: p.browse || named ? '' : parent }, tr('Copie de ') + repo + '…'); },
    onOpenLocal: path => { close(); go('open', { path }, tr('Ouverture…')); },
  });
  const box = h('div', { class: 'modal dlg', onclick: ev => { if (ev.target === box) close(); } },
    h('div', { class: 'box medium', role: 'dialog', 'aria-modal': 'true', 'aria-label': tr('Ouvrir depuis un compte en ligne') },
      h('h2', null, tr('Ouvrir depuis un compte en ligne')), w.el,
      h('p', { class: 'dlgactions' }, h('button', { class: 'btn', onclick: close }, tr('Fermer')))));
  document.addEventListener('keydown', onkey, true);
  document.body.append(box);
}
// Bouton « Compte » de l'en-tête (pas dans le service hébergé, qui a ses propres comptes) : le compte GitHub ou
// Codeberg de cet appareil, celui de Publier et des topos en ligne. Pastille verte et identifiant une fois connecté,
// « Compte » sinon ; un clic ouvre la fenêtre Compte. Caché si croquis n'a pas de connexion aux hébergeurs.
/** @type {any} */ let ACCOUNT = null; // GET /api/github
const accountBtns = new Set();
function accountPaint() {
  const gh = ACCOUNT || {}, a = gh.account;
  for (const b of accountBtns) {
    if (!b.isConnected) { accountBtns.delete(b); continue; }
    b.hidden = !gh.available;
    b.classList.toggle('on', !!a);
    b.querySelector('.lb').textContent = a ? a.login : tr('Compte');
    b.title = a ? tr('Compte ') + (a.forge || 'GitHub') + tr(' : {0} (sauvegarde, publication, topos en ligne)', a.login) : tr('Connecter un compte GitHub ou Codeberg pour publier et sauvegarder');
    b.setAttribute('aria-label', a ? tr('Compte ') + (a.forge || 'GitHub') + ' : ' + a.login : tr('Compte : pas connecté'));
  }
}
function accountRefresh() {
  return api('/api/github').then(gh => { ACCOUNT = gh; accountPaint(); accountWatch(); return gh; }).catch(() => ACCOUNT);
}
// Connexion en attente, reprise après la fermeture de l'application : le bouton Compte la suit, et dit sa fin (les
// fenêtres Compte et Publier, ouvertes, la disent elles-mêmes).
let accountTimer = 0;
function accountWatch() {
  if (accountTimer || !ACCOUNT || !ACCOUNT.login || ACCOUNT.login.state !== 'pending') return;
  accountTimer = window.setTimeout(async () => {
    accountTimer = 0;
    const gh = await accountRefresh();
    if (!gh || document.querySelector('.modal')) return;
    if (gh.account) toast(tr('Compte ') + (gh.account.forge || 'GitHub') + tr(' connecté'));
    else if (gh.login && gh.login.state === 'error') toast(tr('La connexion n\'a pas abouti (') + gh.login.error + ').', 'err');
  }, 2500);
}
// Service hébergé : le compte connecté, « Vos espaces » et « Se déconnecter » (page du service, qui le demande)
function hostedAccountButton(hs) {
  const ico = sv('svg', { class: 'hico', viewBox: '0 0 16 16', width: 16, height: 16, fill: 'none', stroke: 'currentColor', 'stroke-width': 1.6, 'aria-hidden': 'true', focusable: 'false' },
    sv('circle', { cx: 8, cy: 5.5, r: 2.8 }), sv('path', { d: 'M2.5 14.5c.6-3 2.8-4.6 5.5-4.6s4.9 1.6 5.5 4.6' }));
  const items = () => [
    hs.user ? { head: { name: hs.user, sub: tr('Compte connecté') } } : null, hs.user ? '-' : null,
    hs.home ? { label: tr('Vos espaces'), onclick: () => { location.href = hs.home; } } : null,
    hs.logout ? { label: tr('Se déconnecter…'), onclick: () => { location.href = hs.logout; } } : null,
  ].filter(Boolean);
  return kebab(tr('Compte') + (hs.user ? ' : ' + hs.user : ''), items, { cls: 'btn ib c1 acctbtn on hostacct', title: hs.user ? tr('Connecté : ') + hs.user : tr('Compte'), text: [ico, h('span', { class: 'lb' }, tr('Compte'))] });
}
function accountButton(guard) {
  if (WS && WS.hosted) return hostedAccountButton(WS.hosted);
  const b = h('button', { class: 'btn ib c1 acctbtn', type: 'button', hidden: true, onclick: () => accountDialog(guard) },
    sv('svg', { class: 'hico', viewBox: '0 0 16 16', width: 16, height: 16, fill: 'none', stroke: 'currentColor', 'stroke-width': 1.6, 'aria-hidden': 'true', focusable: 'false' },
      sv('circle', { cx: 8, cy: 5.5, r: 2.8 }), sv('path', { d: 'M2.5 14.5c.6-3 2.8-4.6 5.5-4.6s4.9 1.6 5.5 4.6' })),
    h('span', { class: 'acctdot', 'aria-hidden': 'true' }), h('span', { class: 'lb' }, ''));
  accountBtns.add(b);
  if (ACCOUNT) setTimeout(accountPaint); else accountRefresh();
  return b;
}
// Fenêtre « Compte » : l'assistant partagé (openrepo.js) en mode compte : qui est connecté, se déconnecter, ses topos
// en ligne ; sans compte, le choix de l'hébergeur.
async function accountDialog(guard) {
  if (!PLACES && WS && WS.switch) await loadPlaces(); // « Mes topos en ligne » : copier ou ouvrir comme le menu Mes topos
  const prev = document.activeElement;
  let w = null;
  const close = () => { w.destroy(); document.removeEventListener('keydown', onkey, true); box.remove(); if (prev && prev.focus) prev.focus(); };
  const onkey = ev => { if (ev.key === 'Escape') { ev.preventDefault(); ev.stopPropagation(); close(); } };
  const p = PLACES || {};
  const named = !!p.root;
  w = topoOpenRepo({
    base: '/api', account: true, cls: { btn: 'btn', primary: 'btn primary', note: 'note', err: 'puberr', link: 'linkbtn' },
    parent: { need: !named && !p.browse, value: p.parent || '' },
    rootNote: named ? tr('La copie sera rangée dans ') + p.root + '.' : '',
    onClone: p.clone ? (repo, parent) => { close(); switchGo(guard, 'clone', { repo, parent: p.browse || named ? '' : parent }, tr('Copie de ') + repo + '…'); } : null,
    onOpenLocal: path => { close(); switchGo(guard, 'open', { path }, tr('Ouverture…')); },
    onAccount: gh => { ACCOUNT = gh; accountPaint(); },
  });
  const box = h('div', { class: 'modal dlg', onclick: ev => { if (ev.target === box) close(); } },
    h('div', { class: 'box medium', role: 'dialog', 'aria-modal': 'true', 'aria-label': tr('Compte') },
      h('h2', null, tr('Compte')), w.el,
      h('p', { class: 'dlgactions' }, h('button', { class: 'btn', onclick: close }, tr('Fermer')))));
  document.addEventListener('keydown', onkey, true);
  document.body.append(box);
}
// En-tête : une seule barre. Le dossier ouvert (« Mes topos »), Topos | Sites (bibliothèque seulement), le fil
// d'Ariane, puis l'état d'enregistrement, Aperçu, Publier et le menu ⋯ (historique, aide). Les onglets de la page
// suivent, sur leur propre ligne.
function appHeader(o) {
  helpSector = !!o.sector;
  const web = o.web === undefined ? (CTX.topo ? '/' : null) : o.web;
  const crumbs = o.crumbs ? headCrumbs(o.crumbs, o.tabs) : [];
  // secteur, sur téléphone : retour, nom du secteur, annuler et ⋯ ; le reste de la barre (.secbar, edit.css) est dans ⋯
  const small = matchMedia('(max-width: 600px)');
  const menu = !o.sector ? o.menu : () => [...o.menu(), ...(small.matches ? [
    { label: tr('Rétablir'), disabled: o.redo.disabled, onclick: () => o.redo.click() },
    { label: tr('Aperçu'), cls: 'flat', group: { trail: true, items: previewMenu(o, web, true) } },
    CTX.topo ? { label: tr('Publier…'), onclick: () => publishDialog() } : null, '-'].filter(Boolean) : [])];
  return cliffBehind(h('div', { class: 'appbar' + (o.sector ? ' secbar' : '') }, h('header', { class: 'apphead' },
    o.sector ? h('a', { class: 'btn icon secback', href: o.back, title: tr('Tous les secteurs'), 'aria-label': tr('Tous les secteurs'), onclick: ev => { if (o.guard && !o.guard(o.back)) ev.preventDefault(); } }, '‹') : null,
    // hébergé : le logo ramène à « Vos espaces » (la liste des espaces du compte), comme sur les pages du service
    ((home, label) => h('a', { class: 'brand', href: home, title: label, 'aria-label': label, onclick: o.guard ? ev => { if (!o.guard(home)) ev.preventDefault(); } : null }, logo(), h('span', { class: 'brandname' }, tr('Croquis'))))(
      WS && WS.hosted && WS.hosted.home ? WS.hosted.home : '/edit', WS && WS.hosted && WS.hosted.home ? tr('Croquis : vos espaces') : tr('Croquis : accueil')),
    placesButton(o.guard),
    WS && !WS.standalone ? navBar(o.active, o.guard) : null,
    crumbs.length ? crumbNav(crumbs, o.guard) : h('span', { class: 'sp' }),
    presenceBadge(),
    // annuler / rétablir à la même place sur toutes les pages : grisés là où rien ne s'annule (la barre ne bouge pas)
    hgroup('hg-edit', o.status, o.undo || idleUndo(undoBtn), o.redo || idleUndo(redoBtn)),
    hgroup('hg-view hseg', o.pv || null, previewMenu(o, web)), // pv : bouton à bascule de l'aperçu PDF (PV.attach)
    publishButton(!!o.sector),
    o.sector && !(WS && WS.hosted) ? (ACCOUNT || accountRefresh(), null) : accountButton(o.guard), // secteur : « Compte… » dans le menu ⋯
    moreMenu(menu)),
    o.tabs ? tabBar(o.tabs, o.tabsLabel, o.guard, o.crumbExtra) : (o.crumbExtra ? h('div', { class: 'tabbar' }, h('span', { class: 'sp' }), o.crumbExtra) : null),
    CTX.topo && !(WS && WS.hosted) && typeof syncBar === 'function' ? syncBar() : null));
}
// Thème Topo 1955 : la falaise (ui-topo.css, .shell::before) a le pied sur le filet du résumé et monte derrière les boutons
// de l'en-tête. Sa place dépend de ce qui précède le résumé (onglets, bannières) : mesurée ici, puis elle suit le défilement.
function cliffBehind(bar) {
  const seen = new ResizeObserver(() => {
    const shell = bar.closest('.shell'), sum = shell && $('.pagewrap .summary', shell);
    if (!sum) return;
    const scroll = $('.pagescroll', shell), flat = getComputedStyle(sum).display === 'contents'; // téléphone : le filet est sous le titre
    const r = (flat ? sum.firstElementChild : sum).getBoundingClientRect(), s = shell.getBoundingClientRect();
    const follow = () => { shell.style.setProperty('--cliff-y', -scroll.scrollTop + 'px'); shell.toggleAttribute('data-scrolled', scroll.scrollTop > 0); };
    shell.style.setProperty('--cliff-foot', r.bottom + scroll.scrollTop - s.top + 'px');
    shell.style.setProperty('--cliff-head', bar.offsetHeight + 'px');
    shell.style.setProperty('--cliff-right', s.right - r.right + 'px');
    shell.toggleAttribute('data-cliff', true);
    if (!scroll.onscroll) { scroll.onscroll = follow; seen.observe(sum.parentElement); seen.observe(sum); }
    follow();
  });
  seen.observe(bar);
  return bar;
}
// Annuler ou rétablir grisé : page sans modification à annuler (liste des sites, des secteurs…).
function idleUndo(make) {
  const b = make(null);
  b.disabled = true;
  b.title += tr(' : rien à annuler sur cette page');
  return b;
}
// Menu ⋯ de l'en-tête : historique des versions (ou, service hébergé, membres et espaces) et aide.
function moreMenu(own) { // own : lignes propres à la page, en tête (() => items)
  const hosted = WS && WS.hosted;
  if (!hosted) histStart();
  const items = () => [
    ...(own ? own() : []),
    hosted ? null : { label: tr('Historique'), note: histNote(), onclick: () => histDialog() },
    hosted && hosted.members ? { label: tr('Membres'), onclick: () => { location.href = hosted.members; } } : null,
    hosted && hosted.home ? { label: tr('Vos espaces'), note: tr('compte, déconnexion'), onclick: () => { location.href = hosted.home; } } : null,
    // « Compte… » seulement quand le bouton Compte de la barre est caché (téléphone) : pas de doublon
    !hosted && ACCOUNT && ACCOUNT.available && ![...accountBtns].some(b => b.isConnected && b.offsetParent) ? { label: tr('Compte…'), note: ACCOUNT.account ? (ACCOUNT.account.forge || 'GitHub') + ' : ' + ACCOUNT.account.login : tr('pas connecté'), onclick: () => accountDialog() } : null,
    { label: tr('Thème de l\'interface'), cls: 'flat', group: { trail: true, items: uiThemes().map(([v, name]) => ({ mrow: true, ic: v === uiTheme() ? '✓' : '', label: name, radio: v === uiTheme(), onclick: () => setUI(v) })) } },
    { label: tr('Aide et raccourcis'), note: 'touche ?', onclick: () => toggleHelp() },
  ].filter(Boolean);
  return kebab(own ? tr('Secteur, historique et aide') : tr('Historique et aide'), items, { cls: 'btn icon morebtn', title: own ? tr('Infos, photos et mise en page du secteur ; historique, aide') : hosted ? tr('Membres, espaces, aide et raccourcis') : tr('Historique, aide et raccourcis') });
}

// Menu contextuel « ⋯ » : items [{ label, onclick, disabled, danger, title, note (explication visible sous le libellé),
// checked (case à cocher : true / false), icon (nœud placé avant le libellé), keep (le menu reste ouvert) } | '-'] ;
// Échap, clic ailleurs, flèches. items peut être une fonction (liste calculée à l'ouverture). o : { text, cls, title,
// menuCls } pour un bouton à texte (« Aperçu ▾ ») au lieu du « ⋯ ». Un item : { label, onclick, note, checked, disabled,
// danger, icon, keep, title } ou, pour les menus à lignes courtes (« Mes topos ») :
//   mrow: true, ic, hint   ligne sur une seule ligne : pastille à gauche, indice court à droite
//   cls                    classe en plus (link : en bleu ; strong : en gras)
//   sub                    seconde ligne, en petit (le dossier d'un topo)
//   radio: true / false    choix exclusif (menuitemradio) : true pour l'élément courant
//   soft: true             ligne lisible mais inactive (aria-disabled), qui reste dans l'ordre des flèches
//   head: { name, sub, title }   en-tête non focalisable
//   heading                titre d'un groupe de lignes (seul dans l'item ; title reste l'infobulle d'une ligne)
//   group: { items, open, label, trail }   ligne qui déplie ou replie un groupe (aria-expanded) ; le menu reste ouvert ;
//                                          trail : flèche ▾ ▴ à droite au lieu de ▸ à gauche
//   row: [items]           plusieurs boutons sur une ligne
let openMenu = null, menuSeq = 0;
function closeMenu(refocus) {
  if (!openMenu) return;
  const { btn, menu } = openMenu;
  openMenu = null; menu.remove(); btn.setAttribute('aria-expanded', 'false');
  if (refocus) btn.focus();
}
// Lignes à parcourir au clavier : boutons actifs, hors des groupes repliés.
const menuItems = menu => [...menu.querySelectorAll('.menuitem:not(:disabled)')].filter(x => !x.closest('[hidden]'));
// Posé à l'écran (jamais rogné par une zone à défilement) : sous le bouton, aligné à droite, ou au-dessus s'il n'y a pas de place.
function placeMenu(btn, menu) {
  menu.style.position = 'fixed'; menu.style.right = 'auto'; menu.style.bottom = 'auto';
  const br = btn.getBoundingClientRect(), mr = menu.getBoundingClientRect();
  menu.style.left = Math.min(Math.max(8, br.right - mr.width), window.innerWidth - mr.width - 8) + 'px';
  menu.style.top = (br.bottom + mr.height + 8 > window.innerHeight ? Math.max(8, br.top - mr.height - 4) : br.bottom + 4) + 'px';
}
// Un item du modèle (voir plus haut) : la liste des nœuds qu'il ajoute au menu (un groupe déplié vient après sa ligne).
function menuEntry(it, btn, menu) {
  if (it === '-') return [h('hr', { role: 'separator' })];
  if (it.heading) return [h('div', { class: 'menutitle', role: 'presentation' }, it.heading)]; // titre d'un groupe de lignes
  if (it.head) {
    const hd = it.head;
    return [h('div', { class: 'menuhead', role: 'presentation', title: hd.title }, h('span', { class: 'mic', 'aria-hidden': 'true' }, '✓'), h('span', { class: 'mhname' }, hd.name), hd.sub ? h('span', { class: 'mhsub' }, hd.sub) : null)];
  }
  if (it.row) {
    const nodes = it.row.map(x => menuEntry(x, btn, menu));
    return [h('div', { class: 'menurow' }, nodes.map(n => n[0])), ...nodes.flatMap(n => n.slice(1))];
  }
  const g = it.group, mrow = it.mrow || g || it.soft;
  let panel = null, trail = null;
  const el = h('button', {
    class: 'menuitem' + (mrow ? ' mrow' : '') + (it.danger ? ' danger' : '') + (it.soft ? ' soft' : '') + (it.cls ? ' ' + it.cls : ''), type: 'button',
    role: it.radio != null ? 'menuitemradio' : it.checked == null ? 'menuitem' : 'menuitemcheckbox',
    'aria-checked': it.radio != null ? String(!!it.radio) : it.checked == null ? null : String(!!it.checked),
    disabled: it.disabled, title: it.title, 'aria-disabled': it.soft ? 'true' : null, 'aria-expanded': g ? String(!!g.open) : null,
    onclick: e => {
      e.stopPropagation();
      if (it.soft) return;
      if (g) { // le menu reste ouvert ; le focus va sur la première ligne révélée
        const open = el.getAttribute('aria-expanded') !== 'true';
        el.setAttribute('aria-expanded', String(open)); panel.hidden = !open;
        if (trail) trail.textContent = open ? '▴' : '▾';
        if (open) { const f = menuItems(panel).find(x => x.getAttribute('aria-disabled') !== 'true') || menuItems(panel)[0]; if (f) f.focus(); }
        // le menu a grandi ou rétréci : le ramener dans l'écran
        const mr = menu.getBoundingClientRect(), top = Math.max(8, Math.min(mr.top, window.innerHeight - mr.height - 8));
        if (Math.abs(top - mr.top) > 0.5) menu.style.top = top + 'px';
        return;
      }
      if (!it.keep) closeMenu(true);
      if (it.onclick) it.onclick();
    },
  });
  if (it.checked != null) el.append(h('span', { class: 'mcheck', 'aria-hidden': 'true' }, it.checked ? '✓' : ''));
  if (mrow) el.append(h('span', { class: 'mic', 'aria-hidden': 'true' }, g && !g.trail ? '▸' : ICONS[it.ic] ? icon(it.ic, 14) : it.ic || ''));
  if (it.icon) el.append(it.icon);
  el.append(h('span', { class: 'mlabel' }, it.label));
  if (mrow && it.sub) el.append(h('span', { class: 'msub' }, it.sub));
  if (mrow) {
    trail = g && g.trail ? h('span', { class: 'mhint', 'aria-hidden': 'true' }, g.open ? '▴' : '▾') : null;
    el.append(trail || h('span', { class: 'mhint' }, it.hint || ''));
  }
  if (it.note) el.append(h('span', { class: 'menunote' }, it.note));
  if (!g) return [el];
  const id = 'menugroup' + (++menuSeq);
  el.setAttribute('aria-controls', id);
  panel = h('div', { class: 'menugroup' + (g.trail ? '' : ' nested'), id, role: 'group', 'aria-label': g.label || it.label, hidden: !g.open }, g.items.flatMap(x => menuEntry(x, btn, menu)));
  return [el, panel];
}
function kebab(label, items, o) {
  o = o || {};
  const build = () => (typeof items === 'function' ? items() : items);
  const btn = h('button', { class: o.cls || 'btn sm icon kebab', id: o.id, title: o.title || label, 'aria-label': label, 'aria-haspopup': 'menu', 'aria-expanded': 'false', onclick: ev => {
    ev.stopPropagation();
    if (openMenu && openMenu.btn === btn) return closeMenu(true);
    closeMenu();
    const menu = h('div', { class: 'menu' + (o.menuCls ? ' ' + o.menuCls : ''), role: 'menu', 'aria-label': label });
    menu.append(...build().flatMap(it => menuEntry(it, btn, menu)));
    btn.parentNode.append(menu);
    placeMenu(btn, menu);
    btn.setAttribute('aria-expanded', 'true');
    openMenu = { btn, menu };
    const first = menuItems(menu)[0]; if (first) first.focus();
  } }, o.text || '⋯');
  return btn;
}
document.addEventListener('click', () => closeMenu());
document.addEventListener('keydown', ev => {
  if (!openMenu) return;
  if (ev.key === 'Escape') { ev.preventDefault(); ev.stopPropagation(); closeMenu(true); return; }
  if (ev.key === 'Tab') { closeMenu(); return; }
  const cur = document.activeElement;
  if (ev.key === 'ArrowRight' || ev.key === 'ArrowLeft') { // → ouvre un groupe, ← le referme (depuis sa ligne ou l'une de ses lignes)
    if (!openMenu.menu.contains(cur)) return;
    const panel = cur.closest('.menugroup[role="group"]'), t = cur.getAttribute('aria-expanded') != null ? cur : null;
    if (ev.key === 'ArrowRight' && t && t.getAttribute('aria-expanded') === 'false') { ev.preventDefault(); t.click(); }
    else if (ev.key === 'ArrowLeft' && t && t.getAttribute('aria-expanded') === 'true') { ev.preventDefault(); t.click(); }
    else if (ev.key === 'ArrowLeft' && panel) {
      const tg = openMenu.menu.querySelector('[aria-controls="' + panel.id + '"]');
      if (tg) { ev.preventDefault(); tg.click(); tg.focus(); }
    }
    return;
  }
  if (ev.key !== 'ArrowDown' && ev.key !== 'ArrowUp' && ev.key !== 'Home' && ev.key !== 'End') return;
  const items = menuItems(openMenu.menu);
  if (!items.length || ((ev.key === 'Home' || ev.key === 'End') && !openMenu.menu.contains(cur))) return;
  ev.preventDefault();
  if (ev.key === 'Home' || ev.key === 'End') { items[ev.key === 'Home' ? 0 : items.length - 1].focus(); return; }
  const i = items.indexOf(cur);
  items[(i + (ev.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length].focus();
}, true);

// Aide : raccourcis. Commune à toutes les pages (touche ?), complétée par ceux du secteur quand une page de secteur est ouverte.
let helpSector = false;
const HELP_COMMON = [tr('Général'), [
  [tr('Ctrl+Z · Ctrl+Maj+Z'), tr('annuler · rétablir (hors d\'un champ de texte)')],
  ['Ctrl+S', tr('enregistrer tout de suite (sinon, c\'est automatique, une seconde après la dernière modification)')],
  ['P', tr('afficher / masquer l\'aperçu PDF fidèle du brouillon (rendu Typst, sans enregistrer)')],
  ['?', tr('afficher / masquer cette aide')],
  [tr('Ctrl+Maj+M'), tr('application de bureau : masquer / rétablir la barre de menu de la fenêtre')],
]];
const HELP_SITES = [tr('Topos, sites et secteurs'), [
  [tr('Topos · Sites'), tr('un topo choisit un ou plusieurs sites d\'escalade de la bibliothèque ; un site (une falaise) peut servir à plusieurs topos et n\'est corrigé qu\'une fois')],
  [tr('Fil d\'Ariane'), tr('sous l\'en-tête : Topos › topo › onglet, ou Sites › site › secteur ; chaque niveau est un lien (le niveau courant est en gras)')],
  [tr('+ Topo · + Site · + Secteur'), tr('créer un topo (titre et sites choisis), un site d\'escalade ou un secteur ; un topo hérité propose d\'abord de passer au format à sites')],
  [tr('Retirer du topo'), tr('ôte un site d\'un topo sans le supprimer (il reste dans la bibliothèque et dans les autres topos) ; un topo garde au moins un site')],
  [tr('⋯ d\'une carte'), tr('monter, descendre, renommer, dupliquer, supprimer (déplacé dans la corbeille : rien n\'est effacé) ; un site utilisé par un topo ne se supprime pas')],
  [tr('Aperçu avec'), tr('un site partagé s\'affiche avec le thème, la cotation et la mise en page d\'un des topos qui l\'utilisent (à choisir) ; sans topo : un topo provisoire en mémoire')],
  [tr('Voir la page web'), tr('la page web du topo (générée à la demande, rechargée toute seule), dans un nouvel onglet')],
]];
// Les 8 lignes essentielles (aide du secteur) ; le reste est replié sous « Tous les raccourcis ».
const HELP_ESSENTIAL_SECTOR = [
  [tr('T · Tracer'), tr('cliquer du pied au sommet (le premier clic crée la voie), puis « Terminer » (Entrée ou double-clic) ; sur une voie déjà tracée, un clic au-delà d\'un bout la prolonge (pied ou sommet)')],
  [tr('S · Choisir'), tr('cliquer une voie pour la choisir ; glisser un point, une pastille ou une cotation pour le déplacer')],
  [tr('R · Relais'), tr('cliquer un point du tracé : relais oui ou non (le type se choisit dans la barre)')],
  [tr('Suppr · clic droit'), tr('retirer le point sélectionné (au doigt : « Retirer » dans la barre de la voie)')],
  [tr('Molette · glisser le fond'), tr('zoomer · déplacer la photo ; F : tout voir')],
  [tr('Ctrl+Z · Ctrl+Maj+Z'), tr('annuler · rétablir (même après l\'enregistrement)')],
  [tr('Enregistrement'), tr('automatique ; Ctrl+S pour le faire tout de suite')],
  [tr('P · ?'), tr('aperçu PDF · cette aide')],
];
const HELP_ESSENTIAL_PAGE = [
  [tr('Enregistrement'), tr('automatique, une seconde après la dernière modification ; Ctrl+S pour le faire tout de suite')],
  [tr('Ctrl+Z · Ctrl+Maj+Z'), tr('annuler · rétablir (même après l\'enregistrement ; hors d\'un champ de texte)')],
  ['P', tr('aperçu PDF du brouillon')],
  ['?', tr('cette aide')],
];
const HELP_SECTOR = [
  [tr('Outils'), [
    [tr('S · T · R · D'), tr('raccourcis : revenir aux voies · tracer (« Nouvelle voie ») · poser des relais · annoter ; la photo ne reçoit un point que pendant un tracé')],
    [tr('Tracer'), tr('sans voie choisie (ou voie choisie déjà tracée) : le premier clic crée une nouvelle voie, nommée à la fin du tracé, avec « Numéroter N (à sa place) » si les numéros suivent l\'ordre des pieds ; clics du pied au sommet (trait provisoire jusqu\'au pointeur), Retour arrière retire le dernier point ; Entrée, Échap, double-clic ou « Terminer » (un Ctrl+Z juste après retire tout le tracé) ; clic sur le tracé existant : insérer un point ; clic au-delà : prolonger le bout le plus proche, le sommet ou le pied (le trait provisoire part de ce bout) ; l\'aimant joue aux deux bouts ; « Recommencer » (annulable) ; les numéros, noms et cotations des autres voies ne détournent pas le tracé (Alt / Ctrl + clic, la liste ou ◀ ▶ en plein écran : changer de voie)')],
    [tr('Prolonger depuis le pied / le sommet'), tr('choisir la voie, puis son premier ou son dernier nœud : le bouton de la barre reprend le tracé à ce bout. Une voie à départ commun ne se prolonge pas par le pied : « Au pied » dans la carte Départ de la fiche')],
    [tr('Relais'), tr('clic sur un point : relais oui/non, avec le type choisi dans la barre ; clic ailleurs sur le tracé : nouveau point relais')],
    [tr('Retirer un point'), tr('clic droit ou Suppr ; au doigt : sélectionner le point puis « Retirer » dans la barre de la voie (une voie garde au moins 2 points ; pour tout effacer : menu ⋯ de la barre › Effacer le tracé)')],
  ]],
  [tr('Tracé'), [
    [tr('Barre de la voie'), tr('une voie choisie : menu Relais (type de chaque relais) et menu ⋯ (aimant, simplifier, départ commun, autre départ, positions automatiques, effacer le tracé) ; un nœud choisi : son type, prolonger un bout, retirer ; au bout, la consigne')],
    [tr('Maj + clic'), tr('voie choisie : insérer un point au milieu du tracé, aussi près du premier et du dernier segment : près de la courbe sans la déformer (le nouveau nœud est lisse), ailleurs sur le segment le plus proche')],
    [tr('Glisser un point'), tr('le déplacer (ses poignées le suivent) ; s\'il est sélectionné avec d\'autres, tous bougent ensemble (bornés dans la photo)')],
    [tr('Glisser une poignée'), tr('courbe du nœud sélectionné : un nœud auto devient lisse ; lisse : l\'autre poignée reste alignée ; symétrique : en miroir ; angle : indépendante')],
    [tr('Alt + glisser une poignée'), tr('poignée indépendante : le nœud devient un angle')],
    [tr('N · Maj + N'), tr('type du ou des nœuds sélectionnés suivant · précédent (auto, lisse, symétrique, angle) ; même choix dans le menu du type de nœud de la barre, avec « Retirer les poignées » ; plusieurs nœuds de types différents : boutons « mixtes »')],
    [tr('Clic droit · Suppr · Retour arrière'), tr('retirer le point survolé (ou sélectionné) ; plusieurs nœuds sélectionnés : Suppr les retire tous (clic droit : celui visé)')],
    ['B', tr('relais (oui/non) sur le point survolé ou sélectionné ; plusieurs nœuds : si tous sont déjà des relais on les retire, sinon ils le deviennent tous')],
    [tr('Maj + B'), tr('type de relais suivant (pas de relais, relais, moulinette, rappel, chaîné, non reliés, arbre, sommet, à équiper) ; le dernier point est toujours un relais ; plusieurs : le type qui suit celui du premier relais sélectionné, pour tous')],
    [tr('Glisser la pastille'), tr('déplacer le numéro (label)')],
    [tr('Glisser la cotation'), tr('déplacer la cotation écrite sur le tracé (grade_pos), ou l\'étiquette d\'une longueur d\'une grande voie (pitch_pos)')],
    [tr('Glisser le nom'), tr('faire glisser le nom écrit le long du tracé (name_at)')],
    [tr('Glisser une étiquette de rappel'), tr('la pastille posée sur le tracé (« + Étiquette sur le tracé », carte Sur la photo) glisse le long du trait (labels)')],
    ['G', tr('cotation (et étiquettes des longueurs) de la voie sélectionnée : retour à la position automatique')],
  ]],
  [tr('Plusieurs nœuds'), [
    [tr('Ctrl + clic · Cmd + clic'), tr('ajouter un nœud à la sélection ou l\'en retirer (un clic simple sur un nœud non sélectionné le sélectionne seul)')],
    [tr('Ctrl + glisser sur la photo'), tr('rectangle de sélection : remplace la sélection ; avec Maj, s\'y ajoute')],
    [tr('Ctrl + A'), tr('sélectionner tous les nœuds de la voie sélectionnée')],
    [tr('Échap'), tr('vider la sélection de nœuds (puis, au second appui, désélectionner la voie)')],
    [tr('Poignées'), tr('affichées seulement quand un seul nœud est sélectionné')],
  ]],
  [tr('Voies communes'), [
    [tr('Aimant (interrupteur de la barre, actif par défaut)'), tr('un nœud posé ou déplacé seul s\'accroche à un nœud d\'une autre voie de la photo à moins de 10 px (anneau et numéro de la voie) ; réglage mémorisé')],
    [tr('M (maintenu)'), tr('sans aimant, le temps du geste (Ctrl, Alt et Maj ont déjà un autre rôle)')],
    [tr('Nœud partagé'), tr('nœud confondu (4 décimales) avec des nœuds d\'autres voies : « Partagé avec 10, 11 » ; relais communs au sommet compris')],
    [tr('Déplacer ensemble (bouton, actif par défaut)'), tr('glisser un nœud partagé déplace aussi ceux des autres voies, poignées relatives comprises ; une seule entrée d\'annulation')],
    [tr('Alt + glisser un nœud'), tr('ne déplace que cette voie (Alt + clic sur un tracé change toujours de voie ; un clic n\'est pas un glisser)')],
    [tr('Départ commun avec…'), tr('menu ⋯ du tracé : reprend le début du tracé d\'une autre voie de la photo, avec aperçu avant d\'appliquer. Variante : commencer son tracé sur un point de la voie d\'origine (aimant), ou y glisser le premier point d\'une voie déjà tracée (ou amener un point de la voie d\'origine sur son pied), la fait partir de ce point')],
    [tr('Simplifier…'), tr('menu ⋯ du tracé : même courbe avec moins de points, tolérance réglable et aperçu ; Échap annule, Entrée applique')],
  ]],
  [tr('Voies'), [
    [tr('Numéro puis Entrée'), tr('sélectionner une voie (ex. 12 ↵)')],
    [tr('+ Voie · numéro saisi · ⋯'), tr('⋯ › « + Voie après celle-ci » prend le numéro suivant la voie choisie et décale les suivantes s\'il est pris (« Plutôt 10b » : sans décalage) ; « + Variante de cette voie » ajoute 10b, 10c… sans rien décaler (une variante ne compte pas, même renommée « 10bis ») ; supprimer une voie referme le trou (« Garder les numéros ») ; saisir un numéro déjà pris déplace la voie (« Annuler ») ; monter ou descendre une voie dans la liste lui donne le numéro de celle qu\'elle dépasse (« Garder les numéros ») ; ⋯ › Renuméroter dans l\'ordre de la liste')],
    ['/', tr('filtrer la liste des voies (par numéro, nom ou cotation)')],
    [tr('✎ Saisie rapide'), tr('menu ⋯ de l\'en-tête : nom et cotation dans chaque ligne de la liste ; Tab : champ suivant ; Entrée : même champ de la voie suivante (Maj : précédente) ; sur la dernière voie : nouvelle voie')],
    ['↑ / ↓', tr('voie précédente / suivante')],
    [tr('Alt + clic sur un tracé'), tr('sélectionner cette voie')],
    [tr('Échap'), tr('refermer un cran à la fois : panneau d\'outil ou Infos, tracé (terminé), outil, nœuds, voie, puis plein écran')],
  ]],
  [tr('Photo'), [
    [tr('Molette'), tr('zoom autour du curseur')],
    [tr('glisser sur la photo · Maj + molette'), tr('déplacer la photo (aussi Espace + glisser, bouton du milieu)')],
    [tr('F · + · −'), tr('ajuster · zoomer · dézoomer')],
    ['E', tr('plein écran : la photo et ses outils seuls, zoom gardé ; barre du bas : ‹ voie ›, Infos (la fiche à côté de la photo), Annuler, Rétablir (stylet : il édite, les doigts déplacent et zooment)')],
    [tr('Stylet · Tracer'), tr('glisser le stylet trace la voie à main levée (simplifiée en points au lever) ; un toucher pose un point')],
    [tr('Multi (écran tactile)'), tr('voie choisie : bouton Multi enfoncé, toucher un nœud l\'ajoute à la sélection ou l\'en retire, glisser sur la photo encadre plusieurs nœuds ; relâcher Multi pour déplacer le groupe')],
    [tr('Cotation (écran tactile)'), tr('sous le champ, des pastilles composent la cotation dans l\'échelle du topo (chiffre, lettre, signe) et rappellent celles du secteur')],
    [tr('Retour (application Android)'), tr('ferme d\'abord ce qui est ouvert (menu, boîte, panneau Infos), puis termine l\'outil, désélectionne et quitte le plein écran ; ensuite seulement, la page précédente')],
    ['H', tr('masquer / afficher tous les tracés, pastilles et cotations (comparer avec la photo ; non enregistré)')],
  ]],
  [tr('Référence (panneau Photos › Image de référence)'), [
    ['V', tr('afficher / masquer l\'image de référence')],
    ['C', tr('maintenu : référence à 100 % d\'opacité (comparer)')],
    ['[ · ]', tr('opacité de la référence −0,1 · +0,1')],
    ['A', tr('mode Caler : glisser déplace la référence')],
    [tr('Maj + molette'), tr('mode Caler : échelle autour du curseur')],
    [tr('Alt + molette · , · .'), tr('mode Caler : rotation par pas de 0,25°')],
    [tr('Échap'), tr('quitter le mode Caler / le calage 2 points')],
  ]],
];
function closeHelp() { const m = $('.modal.help'); if (m) { m.remove(); if (m._prev && m._prev.focus) m._prev.focus(); } }
// Une phrase d'aide pour la page ouverte (en tête de l'aide « ? »).
function pageHelp() {
  const p = location.pathname.replace(/\/+$/, '');
  if (helpSector) return tr('Choisissez une voie, puis l\'outil Tracer : touchez la photo du pied au sommet ; « + Voie » insère après la voie choisie et décale les numéros suivants si besoin. Tout s\'enregistre tout seul.');
  if (/\/edit\/topo\/[^/]+\/_apparence$/.test(p)) return tr('Choisissez une palette, une taille de texte et une écriture : l\'aperçu se met à jour tout de suite.');
  if (/\/edit\/topo\/[^/]+\/_infos$/.test(p)) return tr('Titre, introduction et réglages du topo. Tout s\'enregistre tout seul.');
  if (/\/edit\/topo\/[^/]+$/.test(p)) return tr('Les sites de ce topo, dans l\'ordre de publication : pour changer l\'ordre, glissez la poignée d\'une carte ou passez par son menu ⋯ (Monter, Descendre).');
  if (/\/edit\/site\/[^/]+\/_infos$/.test(p)) return tr('Nom, description et accès du site. Tout s\'enregistre tout seul.');
  if (/\/edit\/site\/[^/]+$/.test(p)) return tr('Les secteurs de ce site : ouvrez-en un pour tracer ses voies.');
  if (p === '/edit/sites') return tr('Un site est une falaise, partagée entre vos topos. « + Site » en crée un.');
  if (p === '/edit') return tr('Chaque carte est un topo : le document que vous publiez. « + Topo » en crée un.');
  return '';
}
function toggleHelp() {
  if ($('.modal.help')) return closeHelp();
  // version et code source (AGPL v3 : tout utilisateur de l'éditeur peut obtenir le code)
  const about = h('p', { class: 'note helpabout' }, tr('topo — logiciel libre (GNU AGPL v3).'));
  fetch('/_edit/about.json').then(r => r.json()).then(a => about.replaceChildren(
    'croquis ' + a.version + ' — logiciel libre (GNU AGPL v3) · ',
    h('a', { href: a.source, target: '_blank', rel: 'noopener noreferrer' }, tr('Code source')))).catch(() => {});
  const keys = a => a.split(' · ').flatMap((x, i) => [i ? ' ' : '', h('kbd', null, x)]);
  const rowsOf = list => list.map(([a, b]) => h('tr', null, h('td', null, ...keys(a)), h('td', null, b)));
  const all = [...(helpSector ? HELP_SECTOR : []), HELP_COMMON, HELP_SITES];
  const allRows = all.flatMap(([title, list]) => [h('tr', { class: 'helpsec' }, h('th', { colspan: 2, scope: 'colgroup' }, title)), ...rowsOf(list)]);
  const box = h('div', { class: 'box', role: 'dialog', 'aria-modal': 'true', 'aria-label': tr('Aide'), tabindex: -1 }, h('h2', null, tr('Aide')),
    pageHelp() ? h('p', { class: 'helplead' }, pageHelp()) : null,
    h('table', { class: 'helpmain' }, rowsOf(helpSector ? HELP_ESSENTIAL_SECTOR : HELP_ESSENTIAL_PAGE)),
    h('details', { class: 'helpall' }, h('summary', null, tr('Tous les raccourcis')), h('table', null, allRows)),
    about,
    h('p', { class: 'helpacts' }, WS && WS.menubar ? h('button', { class: 'btn helpmenubar', title: tr('Ctrl+Maj+M'), onclick: () => toggleMenuBar() }, tr('Barre de menu : afficher / masquer')) : null,
      langSelect(), uiSelect(), h('span', { class: 'sp' }), h('button', { class: 'btn', onclick: closeHelp }, tr('Fermer'))));
  const m = h('div', { class: 'modal help', onclick: ev => { if (ev.target === m) closeHelp(); } }, box);
  m._prev = document.activeElement;
  document.body.append(m);
  box.focus();
}
// Application de bureau (hors macOS) : Ctrl+Maj+M masque ou rétablit la barre de menu de la fenêtre. Lu par la page : la
// barre masquée n'a plus de raccourcis.
async function toggleMenuBar() {
  try {
    const r = await api('/api/desktop/menubar', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{"toggle":true}' });
    toast(r.shown ? tr('Barre de menu affichée') : tr('Barre de menu masquée : Ctrl+Maj+M pour la rétablir'));
    const b = $('.helpmenubar'); if (b) b.textContent = r.shown ? tr('Masquer la barre de menu') : tr('Afficher la barre de menu');
  } catch (e) { toast(e.message, 'err'); }
}
document.addEventListener('keydown', ev => {
  if (WS && WS.menubar && (ev.ctrlKey || ev.metaKey) && ev.shiftKey && !ev.altKey && (ev.key === 'M' || ev.key === 'm')) { ev.preventDefault(); ev.stopPropagation(); toggleMenuBar(); }
}, true);
// « ? » ouvre l'aide sur toutes les pages, Échap la ferme (phase de capture : les autres écouteurs ne voient pas la touche).
document.addEventListener('keydown', ev => {
  if (ev.key === 'Escape' && $('.modal.help')) { ev.preventDefault(); ev.stopPropagation(); closeHelp(); return; }
  if (ev.key === '?' && !ev.ctrlKey && !ev.metaKey && !ev.altKey && !isTyping(ev.target) && !$('.modal.dlg')) { ev.preventDefault(); ev.stopPropagation(); toggleHelp(); }
}, true);

// ---------- boîte de dialogue ----------
// Remplace confirm() : promesse résolue par null (annulé) ou par les valeurs saisies
// (tableau de chaînes, dans l'ordre de o.fields). o : { title, body (nœuds), fields
// [{ label, value, placeholder, maxlength }], valid(values) -> bool, confirm, danger, wide, hideCancel }.
// body peut être une fonction (ctl) -> nœuds ; after(ctl) -> nœuds placés sous les champs : ctl.sync() recalcule la validité
// (cases à cocher…), ctl.close(v) ferme en résolvant v.
function dialog(o) {
  return new Promise(resolve => {
    const prev = document.activeElement;
    const inputs = (o.fields || []).map(f => h('input', { type: 'text', value: f.value || '', placeholder: f.placeholder || '', maxlength: f.maxlength || 200,
      autocomplete: 'off', 'aria-label': f.label, oninput: sync, onkeydown: ev => { if (ev.key === 'Enter') { ev.preventDefault(); ok(); } } }));
    const vals = () => inputs.map(i => i.value);
    const okBtn = h('button', { class: 'btn ' + (o.danger ? 'danger solid' : 'primary'), onclick: () => ok() }, o.confirm || 'OK');
    const ctl = { sync: () => sync(), close: v => done(v) };
    const bodyNodes = typeof o.body === 'function' ? o.body(ctl) : (o.body || []);
    const box = h('div', { class: 'modal dlg' + (o.cls ? ' ' + o.cls : ''), onclick: ev => { if (ev.target === box && !o.sticky) done(null); } }, // sticky : un clic à côté ne perd pas le travail
      h('div', { class: 'box ' + (o.wide ? 'medium' : 'small'), role: 'dialog', 'aria-modal': 'true', 'aria-label': o.title },
        h('h2', null, o.title), ...bodyNodes,
        ...(o.fields || []).map((f, i) => h('label', { class: 'dlgfield' }, f.label, inputs[i])),
        ...(o.after ? [].concat(o.after(ctl)) : []),
        h('p', { class: 'dlgactions' }, o.hideCancel ? null : h('button', { class: 'btn', onclick: () => done(null) }, tr('Annuler')), okBtn)));
    function sync() { okBtn.disabled = !!(o.valid && !o.valid(vals(), ctl)); }
    function ok() { if (!okBtn.disabled) done(vals()); }
    function onkey(ev) {
      if (ev.key === 'Escape') { ev.preventDefault(); ev.stopPropagation(); done(null); }
    }
    function done(v) {
      document.removeEventListener('keydown', onkey, true);
      box.remove();
      if (prev && prev.focus) prev.focus();
      resolve(v);
    }
    document.addEventListener('keydown', onkey, true);
    document.body.append(box);
    sync();
    (inputs[0] || okBtn).focus();
  });
}

// ---------- adresses ----------
// Pages : /edit (Topos), /edit/sites (Sites), /edit/topo/<topo> (onglet Sites), /edit/topo/<topo>/_infos (Informations),
// /edit/topo/<topo>/_apparence, /edit/site/<site> (onglet Secteurs), /edit/site/<site>/_infos, /edit/site/<site>/<secteur>
// (?topo=<topo> : topo de l'aperçu). Les « _… » ne sont jamais des identifiants de secteur. Anciennes adresses
// (/edit/_topo, /edit/_theme, /edit/_site/<site>, /edit/<site>/<secteur>, /edit/<secteur>) : redirigées par main().
const enc = encodeURIComponent;
// décodage d'un morceau d'adresse qui ne lève jamais : « % » mal formé (adresse tapée à la main) : le texte tel quel
const safeDecode = s => { try { return decodeURIComponent(s); } catch (e) { return s; } };
const libMode = () => !!WS && !WS.standalone;
// topo de l'aperçu à reporter dans l'adresse (pas pour le topo provisoire « _<site> »)
const topoQ = () => (libMode() && CTX.topo && !CTX.topo.startsWith('_') ? '?topo=' + enc(CTX.topo) : '');
const topoURL = (t, tab) => '/edit/topo/' + enc(t) + (tab ? '/' + tab : '');
const siteURL = (slug, tab) => '/edit/site/' + enc(slug) + (tab ? '/' + tab : '') + topoQ();
const secURL = (site, slug) => '/edit/site/' + enc(site) + '/' + enc(slug) + topoQ();
const secAPI = (site, slug) => '/api/site/' + enc(site) + '/sector/' + enc(slug);
const siteAPI = slug => '/api/site/' + enc(slug);
const siteOf = slug => (topo.sites || []).find(x => x.slug === slug) || null;
const isLegacy = () => topo.sites.length === 1 && topo.sites[0].implicit; // format hérité : un site implicite
// adresse de la page web générée : plusieurs sites -> /<site>/…, un seul -> chemins d'avant les sites
const previewSectorPath = (site, slug) => topo.multi ? '/' + enc(site) + '/' + enc(slug) + '.html' : '/secteurs/' + enc(slug) + '.html';
const previewSitePath = site => topo.multi ? '/' + enc(site) + '/index.html' : '/';
// dates de modification attendues par les routes d'ordre et de création de secteurs d'un site
const listTimes = st => ({ topo_mtime: topo.topoMTime, site_mtime: st.mtime });
const plural = (n, one, many) => `${n} ${n > 1 ? many : one}`;
const nameOf = (slug, list) => ((list || []).find(x => x.slug === slug) || { name: slug }).name;


// Sens interdit (disque rouge, barre blanche : dessiné en CSS) qui marque une voie, un secteur ou un site concerné
// par une interdiction ou un avertissement ; le texte alternatif porte le sens, pas la couleur seule.
const warnSign = (label) => h('span', { class: 'wsign', role: 'img', 'aria-label': label || tr('Interdiction ou avertissement'), title: label || tr('Interdiction ou avertissement') });

// ----- bouton Retour (application Android) -----
// L'éditeur ne met pas ses états internes (menu, boîte de dialogue, panneau, plein écran, voie choisie) dans
// l'historique du navigateur : sans ce relais, Retour quitterait la page. L'application (android/) appelle
// topoBack() avant de reculer : true = Retour a servi ici (fermer, sortir, désélectionner), false = rien à
// défaire, l'application recule d'une page. Une page peut ajouter ses propres étapes par backHook (éditeur de
// secteur : voir sector-view.js), appelée quand aucun menu ni aucune boîte de dialogue n'est ouvert.
/** @type {(() => boolean) | null} */
let backHook = null;
function topoBack() {
  const a = document.activeElement;
  if (openMenu || $('.modal') || $('.menu')) {
    // la fenêtre du dessus gère Échap (menu, dialogue, aide, historique, publication…)
    (a && a !== document.body ? a : document).dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true, cancelable: true }));
    return true;
  }
  return !!(backHook && backHook());
}
