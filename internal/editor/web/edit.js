'use strict';
/* Éditeur de tracés — JS sans dépendance. Le lissage des courbes et la position
   automatique des cotations sont calculés par le serveur (/api/smooth,
   render.Layout) : même rendu que le PDF et le site.
   Les images de référence (calques de calage) sont gérées ici ; leurs calculs de
   calage sont dans align.js (fonctions pures, portées en Go dans internal/geom). */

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
// Élément SVG construit par attributs et textContent : aucune donnée n'est jamais
// interprétée comme du balisage (pas d'innerHTML).
function sv(tag, attrs, ...kids) {
  const el = document.createElementNS(SVGNS, tag);
  for (const [k, v] of Object.entries(attrs || {})) if (v !== false && v != null) el.setAttribute(k, String(v));
  for (const c of kids.flat()) if (c != null && c !== false) el.append(c.nodeType ? c : document.createTextNode(String(c)));
  return el;
}

// Contexte : le topo dont l'application parle (CTX.topo : identifiant d'un topo, ou « _<site> » : topo provisoire
// d'un site qu'aucun topo n'utilise). Tout appel /api/… (sauf l'espace de travail, la bibliothèque et les images
// d'aperçu) est automatiquement préfixé par /api/t/<topo>/… : les pages ne connaissent que les anciennes adresses.
const CTX = { topo: null };
const NO_CTX = /^\/api\/(workspace|library\/|preview\/)/;
const ctxURL = url => (CTX.topo && url.startsWith('/api/') && !NO_CTX.test(url) ? '/api/t/' + encodeURIComponent(CTX.topo) + url.slice(4) : url);
async function api(url, opts) {
  const r = await fetch(ctxURL(url), opts);
  let j = null;
  try { j = await r.json(); } catch (e) { /* corps non JSON */ }
  if (!r.ok) throw Object.assign(new Error((j && j.error) || r.statusText), { status: r.status });
  return j;
}

// action (facultative) : { label, onclick } : un bouton dans le message (« Annuler »), qui le laisse plus longtemps.
function toast(msg, kind, action) {
  let box = $('#toasts');
  if (!box) { box = h('div', { id: 'toasts', 'aria-live': 'polite' }); document.body.append(box); }
  const t = h('div', { class: 'toast ' + (kind || '') }, msg);
  if (action) t.append(' ', h('button', { type: 'button', class: 'toastbtn', onclick: () => { t.remove(); action.onclick(); } }, action.label));
  box.append(t);
  setTimeout(() => t.remove(), kind === 'err' ? 7000 : action ? 8000 : 2600);
}

const isTyping = el => el && (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.tagName === 'SELECT' || el.isContentEditable);

let topo = null; // /api/topo du topo de contexte (CTX.topo)
let WS = null;   // /api/workspace : la bibliothèque (ou le topo autonome) : ses topos et ses sites
// Les pages web sont sur un autre port (autre origine que l'API d'écriture) ; bibliothèque : sous /<topo>/.
const previewURL = p => location.protocol + '//' + location.hostname + ':' + (topo || WS).previewPort + (WS && !WS.standalone && CTX.topo ? '/' + encodeURIComponent(CTX.topo) : '') + p;

// ---------- navigation de l'éditeur ----------
// Vocabulaire : « topo » = le document (informations, apparence, sites choisis) ; « site » (d'escalade) = la falaise,
// partagée par les topos qui la choisissent ; « secteur » = un ensemble de photos et de voies d'un site ; « page web »
// = le site Internet généré d'un topo. Navigation principale : Topos | Sites ; sous l'en-tête, un fil d'Ariane
// (chaque niveau cliquable) ; un niveau a une icône, une couleur et un mot constants (LEVELS).
const NAV = [
  { id: 'topos', label: 'Topos', href: '/edit' },
  { id: 'sites', label: 'Sites', href: '/edit/sites' },
];
// Les pages sont des fichiers web/*.js chargés APRÈS edit.js (voir edit.html) qui s'inscrivent ici, de façon
// synchrone, à leur chargement (library.js : PAGES.topos, PAGES.sites, PAGES.topo, PAGES.site ; topo.js :
// PAGES['topo-infos'] ; theme.js : PAGES['topo-theme'] ; site.js : PAGES['site-infos']). La page reçoit #app vide.
const PAGES = {};
// guard (facultatif) : appelée avec l'adresse visée avant de quitter la page ; false
// annule la navigation (la page peut alors proposer de quitter, puis naviguer elle-même).
function navBar(active, guard) {
  return h('nav', { class: 'mainnav', 'aria-label': 'Sections de l\'éditeur' }, NAV.map(n => h('a', {
    class: 'navlink', href: n.href, 'aria-current': n.id === active ? 'page' : null,
    onclick: guard ? ev => { if (!guard(n.href)) ev.preventDefault(); } : null,
  }, n.label)));
}

// Niveaux : mot, icône (SVG, jamais la couleur seule) et couleur (--lv-…, AA en clair et en sombre) constants.
const LEVELS = {
  topo: { word: 'Topo', paths: ['M3 3.5h6a2 2 0 0 1 2 2V13a1.5 1.5 0 0 0-1.5-1.5H3z', 'M13 3.5H7'] },
  site: { word: 'Site', paths: ['M1.5 13 6 4.5 8.5 9 10 7l4.5 6z'] },
  sector: { word: 'Secteur', paths: ['M2 3.5h12v9H2z', 'M2 10l3.5-3 3 2.5 2-1.5L14 11'] },
};
function lvIcon(level) {
  return sv('svg', { class: 'lvico', viewBox: '0 0 16 16', width: 14, height: 14, 'aria-hidden': 'true', focusable: 'false', fill: 'none', stroke: 'currentColor', 'stroke-width': 1.5, 'stroke-linejoin': 'round', 'stroke-linecap': 'round' },
    LEVELS[level].paths.map(d => sv('path', { d })));
}
// Pastille de niveau : icône + mot (« Topo », « Site », « Secteur »).
const lvChip = level => h('span', { class: 'lvchip lv-' + level }, lvIcon(level), h('span', { class: 'lvword' }, LEVELS[level].word));
// Logo de l'application : un rond bleu et une voie (comme l'icône de l'onglet).
const logo = () => sv('svg', { class: 'logo', viewBox: '0 0 32 32', width: 24, height: 24, 'aria-hidden': 'true', focusable: 'false' },
  sv('circle', { cx: 16, cy: 16, r: 15, fill: 'currentColor' }),
  sv('path', { d: 'M9 24 C12 14 14 12 16 8 S 21 6 23 7', stroke: '#fff', 'stroke-width': 3, fill: 'none', 'stroke-linecap': 'round' }));
// Titre de l'onglet : « Ultime atome · Arcenant · Topo ».
const setTitle = (dirty, ...parts) => { document.title = (dirty ? '● ' : '') + parts.filter(Boolean).join(' · ') + ' · Topo'; };

// Fil d'Ariane : items [{ label, href, level }] ; le dernier est la page courante (pas de lien). extra : contrôle à droite.
function crumbBar(items, guard, extra) {
  const lis = items.map((it, i) => {
    const last = i === items.length - 1;
    const inner = [it.level ? lvChip(it.level) : null, it.node || h('span', { class: 'cname' }, it.label)];
    return h('li', { class: 'crumb' + (it.level ? ' lv-' + it.level : '') }, last || !it.href ? h('span', { 'aria-current': last ? 'page' : null }, ...inner)
      : h('a', { href: it.href, onclick: guard ? ev => { if (!guard(it.href)) ev.preventDefault(); } : null }, ...inner));
  });
  return h('div', { class: 'crumbbar' }, h('nav', { class: 'crumbs', 'aria-label': 'Fil d\'Ariane' }, h('ol', null, ...lis)), extra || null);
}
// Onglets d'une page : { items: [{ id, label, href }], active }.
function tabBar(t, label, guard) {
  return h('nav', { class: 'tabbar', 'aria-label': label || 'Sections de la page' }, t.items.map(it => h('a', {
    class: 'ptab', href: it.href, 'aria-current': it.id === t.active ? 'page' : null,
    onclick: guard ? ev => { if (!guard(it.href)) ev.preventDefault(); } : null }, it.label)));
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
    const s = t.selectionStart, e = t.selectionEnd, sel = t.value.slice(s, e) || 'texte du lien';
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
  return h('div', { class: 'mdtools', role: 'toolbar', 'aria-label': 'Mise en forme du texte' },
    btn('Gras', 'Gras (Ctrl+B)', () => wrap('**', '**', 'texte en gras'), 'b'), btn('Italique', 'Italique (Ctrl+I)', () => wrap('*', '*', 'texte en italique'), 'i'),
    btn('Lien', 'Insérer un lien', link), btn('Liste', 'Mettre en liste à puces', list),
    infoTip('Écrivez comme dans un message. Choisissez un mot puis cliquez sur Gras, Italique ou Lien ; Liste met une puce devant chaque ligne. Seuls les liens http, https et mailto sont gardés ; le reste du code est ignoré.', 'Aide sur la mise en forme'));
}

// Petit « i » : un clic (ou Entrée) montre une phrase de détail technique, un autre clic ou Échap la referme.
// Sert à garder les noms de fichiers et de champs hors de l'écran principal.
function infoTip(text, label) {
  const pop = h('span', { class: 'tip', role: 'note', hidden: true }, text);
  const b = h('button', { type: 'button', class: 'infobtn', 'aria-label': label || 'Détail technique', 'aria-expanded': 'false',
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
  dirty: ['●', 'Modifications non enregistrées', 'Non enregistré'],
  ok: ['✓', 'Enregistré', 'Enregistré'],
  saving: ['…', 'Enregistrement…', 'Enregistrement…'],
  pending: ['…', 'Enregistrement…', 'Enregistrement…'],
  blocked: ['⚠', 'Non enregistré', 'Non enregistré'],
  offline: ['⚠', 'Non enregistré', 'Non enregistré'],
  conflict: ['⚠', 'Conflit', 'Conflit'],
  ro: ['⊘', 'Lecture seule', 'Lecture seule'],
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
const undoBtn = fn => ibtn('↶', 'Annuler', { c: 'c0', title: 'Annuler (Ctrl+Z)', onclick: fn });
const redoBtn = fn => ibtn('↷', 'Rétablir', { c: 'c0', title: 'Rétablir (Ctrl+Maj+Z)', onclick: fn });

// En-tête commun à toutes les pages, toujours dans le même ordre : marque « Topo », navigation Topos | Sites, contrôles
// de la page (o.controls), ressort, état d'enregistrement, annuler / rétablir, « Aperçu » (menu), aide ;
// puis le fil d'Ariane (o.crumbs, avec o.crumbExtra à droite) et les onglets (o.tabs). Il n'y a plus de bouton
// Enregistrer : tout s'enregistre tout seul (Ctrl+S force).
// o : { active ('topos' | 'sites'), guard, controls[], status, undo, redo, web (chemin sur la page web du topo ; défaut « / »
// quand la page a un topo ; null : aucun lien), pv (aperçu PDF attaché : voir PV.attach), sector (aide du secteur),
// previewItems (entrées ajoutées au menu Aperçu), crumbs, crumbExtra, tabs, tabsLabel }.
// PDF complet du topo. Avec --pdf, le serveur le tient à jour : on l'ouvre. Sinon il est construit à la demande
// (POST /api/pdf, 10 à 30 s) ; une seule construction à la fois, un deuxième clic attend la même.
const fullPDFAvailable = () => !!(topo && CTX.topo && (topo.pdf || topo.typst));
let pdfRun = null;
function fullPDF() {
  // l'onglet s'ouvre tout de suite (un clic ; après la construction le navigateur pourrait bloquer l'ouverture)
  const tab = window.open('', '_blank');
  const say = msg => { try { if (tab) { tab.document.title = 'PDF'; tab.document.body.textContent = msg; } } catch (e) { /* onglet fermé */ } };
  if (topo.pdf) {
    if (tab) { tab.opener = null; tab.location.href = previewURL('/topo.pdf'); }
    return Promise.resolve();
  }
  if (tab) tab.opener = null;
  say('Construction du PDF…');
  if (!pdfRun) {
    const t0 = Date.now();
    const bar = h('div', { class: 'pdfbusy', role: 'status' }, h('span', { class: 'pvdot', 'aria-hidden': 'true' }), h('span', null, 'Construction du PDF… 0 s'));
    document.body.append(bar);
    const tick = setInterval(() => { bar.lastChild.textContent = 'Construction du PDF… ' + Math.round((Date.now() - t0) / 1000) + ' s'; }, 500);
    pdfRun = api('/api/pdf', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' })
      .finally(() => { clearInterval(tick); bar.remove(); pdfRun = null; });
  }
  return pdfRun.then(res => {
    if (tab && !tab.closed) tab.location.href = previewURL(res.url); else window.open(previewURL(res.url), '_blank', 'noopener');
  }, e => {
    try { if (tab) tab.close(); } catch (x) { /* ignoré */ }
    toast('PDF : ' + e.message, 'err');
  });
}
function previewMenu(o, web) {
  const items = () => [
    o.pv ? { label: PV.isOpen() ? 'Masquer l\'aperçu PDF' : 'Aperçu PDF à côté de la page', note: 'raccourci : P', onclick: () => PV.toggle() } : null,
    web == null ? null : { label: 'Voir la page web', note: 'dans un nouvel onglet', onclick: () => window.open(previewURL(web), '_blank', 'noopener') },
    fullPDFAvailable() ? { label: 'PDF complet', note: topo.pdf ? 'toutes les pages' : 'construit à la demande', onclick: () => fullPDF() } : null,
    ...(o.previewItems ? ['-', ...o.previewItems()] : []),
  ].filter(Boolean);
  if (!items().length) return null;
  return h('span', { class: 'kebabbox' }, kebab('Aperçu', items, { text: 'Aperçu ▾', cls: 'btn ib previewbtn', title: 'Voir le résultat : aperçu PDF, page web, PDF complet' }));
}
function appHeader(o) {
  helpSector = !!o.sector;
  const web = o.web === undefined ? (CTX.topo ? '/' : null) : o.web;
  return h('div', { class: 'appbar' }, h('header', { class: 'apphead' },
    h('a', { class: 'brand', href: '/edit', title: 'Topo : accueil (tous les topos)', 'aria-label': 'Topo : accueil', onclick: o.guard ? ev => { if (!o.guard('/edit')) ev.preventDefault(); } : null }, logo(), h('span', { class: 'brandname' }, 'Topo')),
    navBar(o.active, o.guard),
    o.controls && o.controls.length ? h('div', { class: 'headctl' }, ...o.controls) : null,
    h('span', { class: 'sp' }),
    o.status, o.undo, o.redo,
    previewMenu(o, web),
    h('button', { class: 'btn icon helpbtn', title: 'Aide et raccourcis (?)', 'aria-label': 'Aide et raccourcis', onclick: () => toggleHelp() }, '?')),
    o.crumbs ? crumbBar(o.crumbs, o.guard, o.crumbExtra) : null,
    o.tabs ? tabBar(o.tabs, o.tabsLabel, o.guard) : null);
}

// Menu contextuel « ⋯ » : items [{ label, onclick, disabled, danger, title, note (explication visible sous le libellé),
// checked (case à cocher : true / false), icon (nœud placé avant le libellé), keep (le menu reste ouvert) } | '-'] ;
// Échap, clic ailleurs, flèches. items peut être une fonction (liste calculée à l'ouverture). o : { text, cls, title }
// pour un bouton à texte (« Aperçu ▾ ») au lieu du « ⋯ ».
let openMenu = null;
function closeMenu(refocus) {
  if (!openMenu) return;
  const { btn, menu } = openMenu;
  openMenu = null; menu.remove(); btn.setAttribute('aria-expanded', 'false');
  if (refocus) btn.focus();
}
function kebab(label, items, o) {
  o = o || {};
  const build = () => (typeof items === 'function' ? items() : items);
  const btn = h('button', { class: o.cls || 'btn sm icon kebab', id: o.id, title: o.title || label, 'aria-label': label, 'aria-haspopup': 'menu', 'aria-expanded': 'false', onclick: ev => {
    ev.stopPropagation();
    if (openMenu && openMenu.btn === btn) return closeMenu(true);
    closeMenu();
    const menu = h('div', { class: 'menu', role: 'menu', 'aria-label': label }, build().map(it => it === '-' ? h('hr', { role: 'separator' }) : h('button', {
      class: 'menuitem' + (it.danger ? ' danger' : ''), role: it.checked == null ? 'menuitem' : 'menuitemcheckbox', 'aria-checked': it.checked == null ? null : String(!!it.checked),
      disabled: it.disabled, title: it.title, onclick: e => { e.stopPropagation(); if (!it.keep) closeMenu(true); it.onclick(); },
    }, it.checked == null ? null : h('span', { class: 'mcheck', 'aria-hidden': 'true' }, it.checked ? '✓' : ''), it.icon || null, h('span', { class: 'mlabel' }, it.label), it.note ? h('span', { class: 'menunote' }, it.note) : null)));
    btn.parentNode.append(menu);
    // posé à l'écran (jamais rogné par une zone à défilement) : sous le bouton, aligné à droite, ou au-dessus s'il n'y a pas de place
    menu.style.position = 'fixed'; menu.style.right = 'auto'; menu.style.bottom = 'auto';
    const br = btn.getBoundingClientRect(), mr = menu.getBoundingClientRect();
    menu.style.left = Math.min(Math.max(8, br.right - mr.width), window.innerWidth - mr.width - 8) + 'px';
    menu.style.top = (br.bottom + mr.height + 8 > window.innerHeight ? Math.max(8, br.top - mr.height - 4) : br.bottom + 4) + 'px';
    btn.setAttribute('aria-expanded', 'true');
    openMenu = { btn, menu };
    const first = $('.menuitem:not(:disabled)', menu); if (first) first.focus();
  } }, o.text || '⋯');
  return btn;
}
document.addEventListener('click', () => closeMenu());
document.addEventListener('keydown', ev => {
  if (!openMenu) return;
  if (ev.key === 'Escape') { ev.preventDefault(); ev.stopPropagation(); closeMenu(true); return; }
  if (ev.key === 'Tab') { closeMenu(); return; }
  if (ev.key !== 'ArrowDown' && ev.key !== 'ArrowUp') return;
  ev.preventDefault();
  const items = [...openMenu.menu.querySelectorAll('.menuitem:not(:disabled)')];
  if (!items.length) return;
  const i = items.indexOf(document.activeElement);
  items[(i + (ev.key === 'ArrowDown' ? 1 : -1) + items.length) % items.length].focus();
}, true);

// Aide : raccourcis. Commune à toutes les pages (touche ?), complétée par ceux du secteur quand une page de secteur est ouverte.
let helpSector = false;
const HELP_COMMON = ['Général', [
  ['Ctrl+Z · Ctrl+Maj+Z', 'annuler · rétablir (hors d\'un champ de texte)'],
  ['Ctrl+S', 'enregistrer tout de suite (sinon, c\'est automatique, une seconde après la dernière modification)'],
  ['P', 'afficher / masquer l\'aperçu PDF fidèle du brouillon (rendu Typst, sans enregistrer)'],
  ['?', 'afficher / masquer cette aide'],
]];
const HELP_SITES = ['Topos, sites et secteurs', [
  ['Topos · Sites', 'un topo choisit un ou plusieurs sites d\'escalade de la bibliothèque ; un site (une falaise) peut servir à plusieurs topos et n\'est corrigé qu\'une fois'],
  ['Fil d\'Ariane', 'sous l\'en-tête : Topos › topo › onglet, ou Sites › site › secteur ; chaque niveau est un lien (le niveau courant est en gras)'],
  ['+ Topo · + Site · + Secteur', 'créer un topo (titre et sites choisis), un site d\'escalade ou un secteur ; un topo hérité propose d\'abord de passer au format à sites'],
  ['Retirer du topo', 'ôte un site d\'un topo sans le supprimer (il reste dans la bibliothèque et dans les autres topos) ; un topo garde au moins un site'],
  ['⋯ d\'une carte', 'monter, descendre, renommer, dupliquer, supprimer (déplacé dans la corbeille : rien n\'est effacé) ; un site utilisé par un topo ne se supprime pas'],
  ['Aperçu avec', 'un site partagé s\'affiche avec le thème, la cotation et la mise en page d\'un des topos qui l\'utilisent (à choisir) ; sans topo : un topo provisoire en mémoire'],
  ['Voir la page web', 'la page web du topo (générée à la demande, rechargée toute seule), dans un nouvel onglet'],
]];
// Les 8 lignes essentielles (aide du secteur) ; le reste est replié sous « Tous les raccourcis ».
const HELP_ESSENTIAL_SECTOR = [
  ['T · Tracer', 'choisir la voie, cliquer du pied au sommet, puis « Terminer » (Entrée ou double-clic)'],
  ['S · Sélection', 'cliquer une voie pour la choisir ; glisser un point, une pastille ou une cotation pour le déplacer'],
  ['R · Relais', 'cliquer un point du tracé : relais oui ou non (le type se choisit dans la barre)'],
  ['E · Gomme', 'cliquer un point pour le retirer'],
  ['Molette · glisser le fond', 'zoomer · déplacer la photo ; F : tout voir'],
  ['Ctrl+Z · Ctrl+Maj+Z', 'annuler · rétablir (même après l\'enregistrement)'],
  ['Enregistrement', 'automatique ; Ctrl+S pour le faire tout de suite'],
  ['P · ?', 'aperçu PDF · cette aide'],
];
const HELP_ESSENTIAL_PAGE = [
  ['Enregistrement', 'automatique, une seconde après la dernière modification ; Ctrl+S pour le faire tout de suite'],
  ['Ctrl+Z · Ctrl+Maj+Z', 'annuler · rétablir (même après l\'enregistrement ; hors d\'un champ de texte)'],
  ['P', 'aperçu PDF du brouillon'],
  ['?', 'cette aide'],
];
const HELP_SECTOR = [
  ['Outils', [
    ['S · T · R · E', 'outil Sélection (par défaut) · Tracer · Relais · Gomme ; la photo ne reçoit un point que dans l\'outil Tracer'],
    ['Tracer', 'clics du pied au sommet (trait provisoire jusqu\'au pointeur) ; Entrée, Échap, double-clic ou « Terminer » ; clic sur le tracé existant : insérer un point ; clic au-delà : prolonger ; « Recommencer » (annulable)'],
    ['Relais', 'clic sur un point : relais oui/non, avec le type choisi dans la barre ; clic ailleurs sur le tracé : nouveau point relais'],
    ['Gomme', 'clic sur un point : le retirer (une voie garde au moins 2 points ; pour tout effacer : Outils avancés)'],
  ]],
  ['Tracé', [
    ['Maj + clic', 'outil Sélection : insérer un point près de la courbe, sans la déformer (le nouveau nœud est lisse) ; ailleurs, sur le segment le plus proche'],
    ['Glisser un point', 'le déplacer (ses poignées le suivent) ; s\'il est sélectionné avec d\'autres, tous bougent ensemble (bornés dans la photo)'],
    ['Glisser une poignée', 'courbe du nœud sélectionné : un nœud auto devient lisse ; lisse : l\'autre poignée reste alignée ; symétrique : en miroir ; angle : indépendante'],
    ['Alt + glisser une poignée', 'poignée indépendante : le nœud devient un angle'],
    ['N · Maj + N', 'type du ou des nœuds sélectionnés suivant · précédent (auto, lisse, symétrique, angle) ; mêmes boutons sous la photo, dont « Retirer les poignées » ; plusieurs nœuds de types différents : boutons « mixtes »'],
    ['Clic droit · Suppr · Retour arrière', 'retirer le point survolé (ou sélectionné) ; plusieurs nœuds sélectionnés : Suppr les retire tous (clic droit : celui visé)'],
    ['B', 'relais (oui/non) sur le point survolé ou sélectionné ; plusieurs nœuds : si tous sont déjà des relais on les retire, sinon ils le deviennent tous'],
    ['Maj + B', 'type de relais suivant (relais, moulinette, rappel, chaîné, non reliés, arbre, sommet, à équiper) ; le dernier point est toujours un relais ; plusieurs : le type qui suit celui du premier relais sélectionné, pour tous'],
    ['Glisser la pastille', 'déplacer le numéro (label)'],
    ['Glisser la cotation', 'déplacer la cotation écrite sur le tracé (grade_pos)'],
    ['Glisser le nom', 'faire glisser le nom écrit le long du tracé (name_at)'],
    ['G', 'cotation de la voie sélectionnée : retour à la position automatique'],
  ]],
  ['Plusieurs nœuds', [
    ['Ctrl + clic · Cmd + clic', 'ajouter un nœud à la sélection ou l\'en retirer (un clic simple sur un nœud non sélectionné le sélectionne seul)'],
    ['Ctrl + glisser sur la photo', 'rectangle de sélection : remplace la sélection ; avec Maj, s\'y ajoute'],
    ['Ctrl + A', 'sélectionner tous les nœuds de la voie sélectionnée'],
    ['Échap', 'vider la sélection de nœuds (puis, au second appui, désélectionner la voie)'],
    ['Poignées', 'affichées seulement quand un seul nœud est sélectionné'],
  ]],
  ['Voies communes', [
    ['Aimant (Outils avancés, actif par défaut)', 'un nœud posé ou déplacé seul s\'accroche à un nœud d\'une autre voie de la photo à moins de 10 px (anneau et numéro de la voie) ; réglage mémorisé'],
    ['M (maintenu)', 'sans aimant, le temps du geste (Ctrl, Alt et Maj ont déjà un autre rôle)'],
    ['Nœud partagé', 'nœud confondu (4 décimales) avec des nœuds d\'autres voies : « Partagé avec 10, 11 » ; relais communs au sommet compris'],
    ['Déplacer ensemble (bouton, actif par défaut)', 'glisser un nœud partagé déplace aussi ceux des autres voies, poignées relatives comprises ; une seule entrée d\'annulation'],
    ['Alt + glisser un nœud', 'ne déplace que cette voie (Alt + clic sur un tracé change toujours de voie ; un clic n\'est pas un glisser)'],
    ['Départ commun avec…', 'Outils avancés : reprend le début du tracé d\'une autre voie de la photo, avec aperçu avant d\'appliquer'],
    ['Simplifier…', 'Outils avancés : même courbe avec moins de points, tolérance réglable et aperçu ; Échap annule, Entrée applique'],
  ]],
  ['Voies', [
    ['Numéro puis Entrée', 'sélectionner une voie (ex. 12 ↵)'],
    ['+ Voie · numéro saisi · ⋯', '⋯ › « + Voie après celle-ci » prend le numéro suivant la voie choisie et décale les suivantes s\'il est pris (« Plutôt 10b » : sans décalage) ; supprimer une voie referme le trou (« Garder les numéros ») ; saisir un numéro déjà pris déplace la voie (« Annuler ») ; monter ou descendre une voie dans la liste lui donne le numéro de celle qu\'elle dépasse (« Garder les numéros ») ; ⋯ › Renuméroter dans l\'ordre de la liste'],
    ['/', 'filtrer la liste des voies (par numéro, nom ou cotation)'],
    ['↑ / ↓', 'voie précédente / suivante'],
    ['Alt + clic sur un tracé', 'sélectionner cette voie'],
    ['Échap', 'désélectionner point, puis voie (retour à la liste) ; dans Tracer : terminer le tracé'],
  ]],
  ['Photo', [
    ['Molette', 'zoom autour du curseur'],
    ['glisser sur la photo · Maj + molette', 'déplacer la photo (aussi Espace + glisser, bouton du milieu)'],
    ['F · + · −', 'ajuster · zoomer · dézoomer'],
    ['H', 'masquer / afficher tous les tracés, pastilles et cotations (comparer avec la photo ; non enregistré)'],
  ]],
  ['Référence (onglet « Référence »)', [
    ['V', 'afficher / masquer l\'image de référence'],
    ['C', 'maintenu : référence à 100 % d\'opacité (comparer)'],
    ['[ · ]', 'opacité de la référence −0,1 · +0,1'],
    ['A', 'mode Caler : glisser déplace la référence'],
    ['Maj + molette', 'mode Caler : échelle autour du curseur'],
    ['Alt + molette · , · .', 'mode Caler : rotation par pas de 0,25°'],
    ['Échap', 'quitter le mode Caler / le calage 2 points'],
  ]],
];
function closeHelp() { const m = $('.modal.help'); if (m) { m.remove(); if (m._prev && m._prev.focus) m._prev.focus(); } }
// Une phrase d'aide pour la page ouverte (en tête de l'aide « ? »).
function pageHelp() {
  const p = location.pathname.replace(/\/+$/, '');
  if (helpSector) return 'Choisissez une voie, puis l\'outil Tracer : touchez la photo du pied au sommet ; « + Voie » insère après la voie choisie et décale les numéros suivants si besoin. Tout s\'enregistre tout seul.';
  if (/\/edit\/topo\/[^/]+\/_apparence$/.test(p)) return 'Choisissez une palette, une taille de texte et une écriture : l\'aperçu se met à jour tout de suite.';
  if (/\/edit\/topo\/[^/]+\/_infos$/.test(p)) return 'Titre, introduction et réglages du topo. Tout s\'enregistre tout seul.';
  if (/\/edit\/topo\/[^/]+$/.test(p)) return 'Les sites de ce topo, dans l\'ordre de publication : glissez la poignée pour changer l\'ordre.';
  if (/\/edit\/site\/[^/]+\/_infos$/.test(p)) return 'Nom, description et accès du site. Tout s\'enregistre tout seul.';
  if (/\/edit\/site\/[^/]+$/.test(p)) return 'Les secteurs de ce site : ouvrez-en un pour tracer ses voies.';
  if (p === '/edit/sites') return 'Un site est une falaise, partagée entre vos topos. « + Site » en crée un.';
  if (p === '/edit') return 'Chaque carte est un topo : le document que vous publiez. « + Topo » en crée un.';
  return '';
}
function toggleHelp() {
  if ($('.modal.help')) return closeHelp();
  const keys = a => a.split(' · ').flatMap((x, i) => [i ? ' ' : '', h('kbd', null, x)]);
  const rowsOf = list => list.map(([a, b]) => h('tr', null, h('td', null, ...keys(a)), h('td', null, b)));
  const all = [...(helpSector ? HELP_SECTOR : []), HELP_COMMON, HELP_SITES];
  const allRows = all.flatMap(([title, list]) => [h('tr', { class: 'helpsec' }, h('th', { colspan: 2, scope: 'colgroup' }, title)), ...rowsOf(list)]);
  const box = h('div', { class: 'box', role: 'dialog', 'aria-modal': 'true', 'aria-label': 'Aide', tabindex: -1 }, h('h2', null, 'Aide'),
    pageHelp() ? h('p', { class: 'helplead' }, pageHelp()) : null,
    h('table', { class: 'helpmain' }, rowsOf(helpSector ? HELP_ESSENTIAL_SECTOR : HELP_ESSENTIAL_PAGE)),
    h('details', { class: 'helpall' }, h('summary', null, 'Tous les raccourcis'), h('table', null, allRows)),
    h('p', { style: { textAlign: 'right', margin: '1rem 0 0' } }, h('button', { class: 'btn', onclick: closeHelp }, 'Fermer')));
  const m = h('div', { class: 'modal help', onclick: ev => { if (ev.target === m) closeHelp(); } }, box);
  m._prev = document.activeElement;
  document.body.append(m);
  box.focus();
}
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
    const box = h('div', { class: 'modal dlg', onclick: ev => { if (ev.target === box) done(null); } },
      h('div', { class: 'box ' + (o.wide ? 'medium' : 'small'), role: 'dialog', 'aria-modal': 'true', 'aria-label': o.title },
        h('h2', null, o.title), ...bodyNodes,
        ...(o.fields || []).map((f, i) => h('label', { class: 'dlgfield' }, f.label, inputs[i])),
        ...(o.after ? [].concat(o.after(ctl)) : []),
        h('p', { class: 'dlgactions' }, o.hideCancel ? null : h('button', { class: 'btn', onclick: () => done(null) }, 'Annuler'), okBtn)));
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

// ---------- gestion des sites et des secteurs (actions immédiates sur topo.yaml, site.yaml, sectors/) ----------
const jsonPost = (url, body) => api(url, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
async function refreshTopo() { topo = await api('/api/topo'); }
const inSite = (st, text) => topo.multi ? text + ' (site ' + st.name + ')' : text;

// Crée un secteur vide dans le site st ; renvoie son identifiant, ou null (annulé / échec).
async function createSectorFlow(st) {
  const r = await dialog({
    title: 'Nouveau secteur', confirm: 'Créer',
    body: [h('p', { class: 'note' }, 'Un secteur vide est créé' + (topo.multi ? ' dans le site « ' + st.name + ' »' : '') + ' : ajoutez-y ensuite des photos et des voies.')],
    fields: [{ label: 'Nom du secteur', placeholder: 'ex. Grand mur', maxlength: 120 }],
    valid: v => v[0].trim() !== '',
  });
  if (!r) return null;
  try {
    const res = await jsonPost(siteAPI(st.slug) + '/sectors', { name: r[0].trim(), ...listTimes(st) });
    await refreshTopo();
    toast('Secteur créé : ' + res.file);
    return res.slug;
  } catch (e) { toast('Création impossible : ' + e.message, 'err'); return null; }
}

// Supprime (déplace dans .corbeille/) après saisie du nom ; renvoie true si fait.
async function deleteSectorFlow(st, sec) {
  const last = st.sectors.length <= 1;
  if (last) {
    await dialog({ title: 'Suppression impossible', confirm: 'OK', hideCancel: true,
      body: [h('p', null, (topo.multi ? 'Le site « ' + st.name + ' »' : 'Le topo') + ' doit garder au moins un secteur : créez-en un autre avant de supprimer celui-ci.')] });
    return false;
  }
  const r = await dialog({
    title: 'Supprimer le secteur', confirm: 'Supprimer', danger: true,
    body: [
      h('p', null, 'Le fichier ', h('code', null, sec.file), ' sera déplacé dans ', h('code', null, topo.trashDir + '/'), ' (rien n\'est effacé : vous pouvez le remettre à la main).'),
      h('p', null, 'Pour confirmer, tapez le nom du secteur : ', h('strong', null, sec.name)),
    ],
    fields: [{ label: 'Nom du secteur', maxlength: 200 }],
    valid: v => v[0] === sec.name,
  });
  if (!r) return false;
  try {
    const res = await jsonPost(secAPI(st.slug, sec.slug) + '/delete', { name: r[0], ...listTimes(st) });
    await refreshTopo();
    toast('Secteur déplacé dans ' + res.trashed);
    return true;
  } catch (e) { toast('Suppression impossible : ' + e.message, 'err'); return false; }
}

// Déplace le secteur slug du site st de d rangs (−1 : plus tôt) ; renvoie true si fait.
// Place le secteur slug à la position `to` (0 = premier) ; lève l'erreur du serveur (l'appelant remet l'ancien ordre).
async function moveSectorTo(st, slug, to) {
  const slugs = st.sectors.map(s => s.slug);
  const i = slugs.indexOf(slug);
  if (i < 0 || to < 0 || to >= slugs.length || i === to) return;
  slugs.splice(to, 0, slugs.splice(i, 1)[0]);
  await jsonPost(siteAPI(st.slug) + '/sectors/order', { slugs, ...listTimes(st) });
  await refreshTopo();
}
async function moveSectorFlow(st, slug, d) {
  const i = st.sectors.findIndex(s => s.slug === slug);
  if (i < 0 || i + d < 0 || i + d >= st.sectors.length) return false;
  try { await moveSectorTo(st, slug, i + d); return true; } catch (e) { toast('Réordonnancement impossible : ' + e.message, 'err'); return false; }
}

// Conversion d'un topo hérité au format à sites : plan (essai à blanc), confirmation explicite, puis conversion.
// o : { isDirty() -> bool (modifications non enregistrées dans cet onglet : refus), why }. Renvoie l'identifiant du site créé par la conversion, ou false.
async function convertFlow(o) {
  o = o || {};
  if (o.isDirty && o.isDirty()) {
    await dialog({ title: 'Modifications non enregistrées', confirm: 'OK', hideCancel: true,
      body: [h('p', null, 'Enregistrez ou annulez d\'abord vos modifications : la conversion déplace des fichiers et recharge l\'éditeur.')] });
    return false;
  }
  let plan;
  try { plan = await jsonPost('/api/migrate', { dry_run: true }); } catch (e) {
    await dialog({ title: 'Conversion impossible', confirm: 'OK', hideCancel: true, body: [h('p', null, e.message)] });
    return false;
  }
  const list = (title, items, note) => items.length ? h('details', { class: 'plan' }, h('summary', null, title + ' (' + items.length + ')'),
    note ? h('p', { class: 'note' }, note) : null, h('ul', null, items.map(x => h('li', null, h('code', null, x))))) : null;
  const sectors = plan.moves.filter(m => /^sectors\//.test(m.from)).length;
  const r = await dialog({
    title: 'Passer au format à sites', confirm: 'Convertir ce topo', wide: true,
    body: [
      o.why ? h('p', null, o.why) : null,
      h('p', null, 'Les secteurs et leurs images seront rangés dans un site « ', h('strong', null, plan.name), ' » (dossier ', h('code', null, 'sites/' + plan.site + '/'),
        '). Les voies, les tracés, la page web et le PDF restent identiques.'),
      h('p', { class: 'note' }, plan.moves.length + ' fichier' + (plan.moves.length > 1 ? 's' : '') + ' déplacé' + (plan.moves.length > 1 ? 's' : '') + ' (dont ' + plural(sectors, 'secteur', 'secteurs') + ').'
        + ' Rien n\'est effacé ; si une étape échoue, tout est remis comme avant. Un enregistrement fait pendant la conversion n\'est pas perdu.'),
      list('Fichiers déplacés', plan.moves.map(m => m.from + ' → ' + m.to)),
      list('Chemins d\'images réécrits', plan.rewrites),
      list('Images laissées en place', plan.kept, 'Elles servent aussi à la couverture, à l\'introduction ou ailleurs.'),
      list('Images que rien ne référence', plan.unreferenced, 'Laissées en place.'),
      h('p', { class: 'note' }, 'Cette conversion ne se défait pas d\'un clic : si le dossier est suivi avec git, pensez à valider vos modifications avant.'),
    ].filter(Boolean),
  });
  if (!r) return false;
  try {
    const res = await jsonPost('/api/migrate', {});
    await refreshTopo();
    toast('Topo converti : ' + res.moves.length + ' fichiers déplacés dans sites/' + res.site + '/');
    return res.site;
  } catch (e) {
    toast('Conversion impossible : ' + e.message, 'err');
    try { await refreshTopo(); } catch (e2) { /* ignoré */ }
    return false;
  }
}

// ---------- routage ----------
const errorPage = (title, msg, file, back) => {
  document.title = title + ' · Topo';
  $('#app').replaceChildren(h('div', { class: 'shell' }, appHeader({ active: back && back.active || 'topos', web: null, crumbs: [{ label: back && back.label || 'Topos', href: back && back.href || '/edit' }, { label: title }] }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pagewrap' },
      h('div', { class: 'banner', role: 'alert' }, h('div', null, h('strong', null, title), h('p', { class: 'errmsg' }, msg),
        file ? h('p', { class: 'note' }, 'Fichier à corriger : ', h('code', null, file)) : null)),
      h('p', null, h('a', { class: 'btn', href: back && back.href || '/edit' }, '← ' + (back && back.label || 'Topos')))))));
};

const RESERVED_TOP = new Set(['sites', 'topo', 'site']);
async function main() {
  const app = $('#app');
  try { WS = await api('/api/workspace'); } catch (e) {
    app.append(h('p', { style: { padding: '2rem' } }, 'Impossible d\'ouvrir ce dossier : ' + e.message));
    return;
  }
  if (WS.standalone) { // topo autonome : un seul topo, son identifiant est stable ; il doit se charger
    CTX.topo = WS.topos[0].slug;
    try { topo = await api('/api/topo'); } catch (e) { errorPage('Ce topo ne peut pas s\'ouvrir', WS.topos[0].error || e.message, WS.topos[0].error_file || null); return; }
  }
  const parts = location.pathname.replace(/^\/edit\/?/, '').split('/').filter(Boolean).map(decodeURIComponent);
  const go = href => location.replace(href);
  // ----- anciennes adresses -----
  if (parts[0] === '_topo' || parts[0] === '_theme') {
    const tab = parts[0] === '_topo' ? '_infos' : '_apparence';
    const key = CTX.topo || (WS.topos.length === 1 ? WS.topos[0].slug : null);
    go(key ? topoURL(key, tab) : '/edit');
    return;
  }
  if (parts[0] === '_site' && parts.length === 2) { go('/edit/site/' + enc(parts[1]) + '/_infos'); return; }
  if (parts.length === 2 && !RESERVED_TOP.has(parts[0]) && !parts[0].startsWith('_')) { go('/edit/site/' + enc(parts[0]) + '/' + enc(parts[1])); return; }
  if (parts.length === 1 && !RESERVED_TOP.has(parts[0]) && !parts[0].startsWith('_')) { await legacySector(parts[0]); return; }
  // ----- pages -----
  if (!parts.length) { await PAGES.topos(); return; }
  if (parts[0] === 'sites' && parts.length === 1) { await PAGES.sites(); return; }
  if (parts[0] === 'topo' && parts.length >= 2 && parts.length <= 3) {
    const tab = { undefined: '', _infos: '-infos', _apparence: '-theme' }[parts[2]];
    if (tab === undefined) { errorPage('Page inconnue', 'Cette adresse ne mène à aucune page de l\'éditeur.'); return; }
    const ts = WS.topos.find(x => x.slug === parts[1]);
    if (!ts) { errorPage('Topo introuvable', 'Aucun topo « ' + parts[1] + ' » dans ce dossier.'); return; }
    if (ts.error) { errorPage('Ce topo ne peut pas s\'ouvrir', ts.error, ts.error_file || null); return; } // déjà connu : pas de requête vouée à l'échec
    CTX.topo = ts.slug;
    try { topo = await api('/api/topo'); } catch (e) { errorPage('Ce topo ne peut pas s\'ouvrir', e.message, ts.error_file || null); return; }
    await PAGES['topo' + tab](ts.slug);
    return;
  }
  if (parts[0] === 'site' && parts.length >= 2 && parts.length <= 3) {
    const sc = WS.sites.find(x => x.slug === parts[1]);
    const back = { active: 'sites', label: 'Sites', href: '/edit/sites' };
    if (!sc) { errorPage('Site introuvable', 'Aucun site « ' + parts[1] + ' » dans ce dossier.', null, back); return; }
    if (sc.error) { errorPage('Ce site ne peut pas s\'ouvrir', sc.error, sc.error_file, back); return; }
    CTX.topo = chooseTopoFor(sc);
    try { topo = await api('/api/topo'); } catch (e) { errorPage('Aperçu impossible', 'Le topo « ' + CTX.topo + ' » qui sert à l\'aperçu de ce site ne se charge pas : ' + e.message, null, back); return; }
    if (parts.length === 2) await PAGES.site(parts[1]);
    else if (parts[2] === '_infos') await PAGES['site-infos'](parts[1]);
    else if (parts[2].startsWith('_')) errorPage('Page inconnue', 'Cette adresse ne mène à aucune page de l\'éditeur.', null, back);
    else await editorPage(parts[1], parts[2]);
    return;
  }
  errorPage('Page inconnue', 'Cette adresse ne mène à aucune page de l\'éditeur.');
}
// les pages (library.js, topo.js, site.js, theme.js) sont chargées après ce fichier : on démarre quand tout est là
if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', main); else main();

// Topo qui sert à prévisualiser un site : celui de ?topo=, sinon le dernier choisi pour ce site, sinon le premier qui
// l'utilise, sinon le topo provisoire « _<site> » (aucun topo n'utilise ce site). Topo autonome : son unique topo.
const pvKey = slug => 'topo.pvtopo.' + slug;
function chooseTopoFor(sc) {
  if (WS.standalone) return WS.topos[0].slug;
  const used = sc.used_by.map(x => x.slug);
  const want = new URLSearchParams(location.search).get('topo');
  if (want && used.includes(want)) return want;
  try { const m = localStorage.getItem(pvKey(sc.slug)); if (m && used.includes(m)) return m; } catch (e) { /* stockage indisponible */ }
  return used[0] || '_' + sc.slug;
}

// Ancienne adresse /edit/<secteur> : redirige si le secteur est unique, sinon propose le choix.
async function legacySector(slug) {
  const found = [];
  for (const ts of WS.topos) {
    if (ts.error) continue;
    try {
      const prev = CTX.topo; CTX.topo = ts.slug;
      const t = await api('/api/topo');
      CTX.topo = prev;
      for (const x of t.sectors) if ((x.slug === slug) && !found.some(f => f.site === x.site && f.slug === x.slug)) found.push(x);
    } catch (e) { /* topo illisible : ignoré */ }
  }
  CTX.topo = WS.standalone ? WS.topos[0].slug : null;
  if (found.length === 1) { location.replace('/edit/site/' + enc(found[0].site) + '/' + enc(found[0].slug)); return; }
  if (found.length > 1) { choicePage(slug, found); return; }
  errorPage('Secteur introuvable', 'Aucun secteur « ' + slug + ' ».', null, { active: 'sites', label: 'Sites', href: '/edit/sites' });
}

// Page de choix : l'adresse /edit/<secteur> désigne des secteurs de même identifiant dans plusieurs sites.
function choicePage(slug, found) {
  setTitle(false, 'Quel secteur ?');
  const app = $('#app');
  app.className = '';
  app.replaceChildren(h('div', { class: 'shell' }, appHeader({ active: 'sites', web: null, crumbs: [{ label: 'Sites', href: '/edit/sites' }, { label: 'Quel secteur ?' }] }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pagewrap' },
      h('h1', null, 'Quel secteur ouvrir ?'),
      h('p', { class: 'helpline' }, 'Plusieurs sites ont un secteur « ' + slug + ' » : cette ancienne adresse ne suffit plus. Choisissez le site.'),
      h('ul', { class: 'choicelist' }, found.map(x => h('li', null, h('a', { class: 'btn', href: '/edit/site/' + enc(x.site) + '/' + enc(x.slug) }, h('strong', null, x.name), h('span', { class: 'muted' }, ' — site ' + nameOf(x.site, WS.sites))))))))));
}

// Sens interdit (disque rouge, barre blanche : dessiné en CSS) qui marque une voie, un secteur ou un site concerné
// par une interdiction ou un avertissement ; le texte alternatif porte le sens, pas la couleur seule.
const warnSign = (label) => h('span', { class: 'wsign', role: 'img', 'aria-label': label || 'Interdiction ou avertissement', title: label || 'Interdiction ou avertissement' });

// ---------- éditeur ----------
async function editorPage(site, slug) {
  const API = secAPI(site, slug); // toutes les requêtes du secteur passent par la route de son site
  let data;
  try { data = await api(API); } catch (e) {
    $('#app').append(h('p', { style: { padding: '2rem' } }, 'Secteur introuvable : ' + site + '/' + slug + ' — ', h('a', { href: '/edit' }, 'retour')));
    return;
  }
  const siteName = () => (siteOf(site) || { name: site }).name;
  const titleOf = dirty => setTitle(dirty, S.name, siteName());
  setTitle(false, data.name, siteName());

  // ----- état -----
  let uid = 1;
  const S = {
    site, slug, mtime: data.mtime, name: '', description: '', approach: '', orientation: '', warning: '', siteWarning: '', photos: data.photos, illustrations: [], routes: [], file: data.file,
    photoId: null, sel: null, selPts: [], hoverPt: null,
    magnetOn: true, noMagnet: false, magnet: null, moveTogether: true, tool: null,
    // outil de la photo : select (défaut) | draw (Tracer) | belay (Relais) | erase (Gomme) ; belayPick : type posé par l'outil Relais ('' = défaut du thème)
    mode: 'select', belayPick: '', adv: false, more: false, insHover: null, lastAdd: null, sending: false, seq: 0,
    view: { s: 1, tx: 0, ty: 0 }, undo: [], redo: [], origById: new Map(), savedP: null, savedKey: '',
    // références : sélection et affichage = interface seulement ; opacité, calage, ajout/retrait = données (historique, enregistrement)
    refOrig: new Map(), illOrig: new Map(), pitchOrig: new Map(), pitchSel: null, bw: new Map(), refSel: null, refVisible: true, refCompare: false, align: false, calib: null, refKey: null, refT: 0, ptr: null,
    belayDefault: data.belay_default || 'relais', pitchPieces: data.pitch_pieces !== false, pitchHalo: data.pitch_halo || null, belayTypes: data.belay_types || [],
    hideLines: false, local: null, dragHandle: false, filter: '', tab: 'routes', buf: '', bufTimer: 0, space: false, typing: false, W: 1, H: 1,
  };
  // S.selPts : indices (triés) des nœuds sélectionnés de la voie sélectionnée. S.selPt (un seul nœud, ou null s'il y en a 0
  // ou plusieurs) reste l'interface historique : l'écrire remplace la sélection par ce seul nœud.
  Object.defineProperty(S, 'selPt', {
    get() { return this.selPts.length === 1 ? this.selPts[0] : null; },
    set(v) { this.selPts = v == null ? [] : [v]; },
  });
  const setSelPts = arr => { S.selPts = [...new Set(arr)].sort((a, b) => a - b); };
  try { S.magnetOn = localStorage.getItem('topo.edit.magnet') !== '0'; } catch (e) { /* stockage indisponible : actif */ }
  try { S.adv = localStorage.getItem('topo.edit.adv') === '1'; S.more = localStorage.getItem('topo.edit.more') === '1'; } catch (e) { /* stockage indisponible : repliés */ }
  const pref = (k, v) => { try { localStorage.setItem('topo.edit.' + k, v ? '1' : '0'); } catch (e) { /* ignoré */ } };
  const WARN_MAX = 200, WARN_COLOR = '#b3001b';
  const grades = new Map(); // cotation -> {band,color,text}
  // dernière géométrie calculée par le serveur pour la photo affichée : id de voie -> {d, grade_pos}
  let layout = new Map(), layoutSig = '';
  let inflight = false, queued = false;

  // les références reçues du serveur reçoivent un identifiant local (rid) ; S.refOrig garde leur position dans le YAML
  function wrapPhotos(photos) {
    return photos.map(p => ({
      ...p,
      references: (p.references || []).map((r, i) => {
        const rid = uid++;
        S.refOrig.set(rid, i);
        return { rid, file: r.file, label: r.label || '', url: r.url, w: r.w, h: r.h, opacity: r.opacity, transform: r.transform.slice() };
      }),
    }));
  }
  const wrapPitches = (pitches, orig) => (pitches || []).map(pi => {
    const pid = uid++;
    if (orig) orig.set(pid, pi.orig);
    if (pi.color) grades.set(pi.grade, { band: pi.band, color: pi.color, text: pi.text, rank: pi.rank });
    return { pid, grade: pi.grade, length: pi.length || 0, bolts: pi.bolts || 0, name: pi.name || '', description: pi.description || '', band: pi.band, color: pi.color, text: pi.text };
  });
  function loadFrom(d) {
    S.name = d.name; S.description = d.description; S.mtime = d.mtime; S.file = d.file;
    S.approach = d.approach || ''; S.orientation = d.orientation || '';
    S.warning = d.warning || ''; S.siteWarning = d.site_warning || '';
    S.illOrig = new Map(); S.pitchOrig = new Map();
    S.illustrations = d.illustrations.map((il, i) => { const iid = uid++; S.illOrig.set(iid, i); return { iid, file: il.file, caption: il.caption || '', credit: il.credit || '', url: il.url, w: il.w, h: il.h }; });
    S.refOrig = new Map(); S.photos = wrapPhotos(d.photos);
    S.refSel = null; S.align = false; S.calib = null;
    S.origById = new Map();
    S.routes = d.routes.map((r, i) => {
      const id = uid++;
      S.origById.set(id, i);
      if (r.grade) grades.set(r.grade, { band: r.band, color: r.color, text: r.text }); // grande voie sans cotation : la couleur vient des longueurs
      return { id, num: r.num, name: r.name, grade: r.grade, description: r.description, warning: r.warning || '', openers: r.openers, status: r.status, length: r.length, pitches: wrapPitches(r.pitches, S.pitchOrig), band: r.band, color: r.color, text: r.text, line: r.line };
    });
    linkFrom();
  }
  // départ commun : on retient aussi l'identifiant (interne) de la voie de référence, pour suivre ses changements de numéro
  function linkFrom() {
    for (const r of S.routes) {
      const f = r.line && r.line.from;
      if (f) { const ref = S.routes.find(x => String(x.num) === String(f.route)); if (ref) f.rid = ref.id; }
    }
  }
  loadFrom(data);

  const photoPayload = p => ({
    id: p.id,
    caption: p.caption || '', credit: p.credit || '', no_title: !!p.no_title,
    overlay: p.overlay || 'full',
    text_scale: tscale(p),
    references: p.references.map(r => ({
      orig: S.refOrig.has(r.rid) ? S.refOrig.get(r.rid) : -1,
      file: r.file, label: r.label, opacity: r.opacity, transform: r.transform,
    })),
  });
  const payload = () => (syncFrom(), {
    name: S.name, description: S.description, approach: S.approach, orientation: S.orientation, warning: S.warning,
    routes: S.routes.map(r => ({
      orig: S.origById.has(r.id) ? S.origById.get(r.id) : -1,
      num: r.num, name: r.name, grade: r.grade, description: r.description, warning: r.warning || '', openers: r.openers,
      status: r.status, length: r.length || 0, line: r.line,
      pitches: (r.pitches || []).map(pi => ({ orig: S.pitchOrig.has(pi.pid) ? S.pitchOrig.get(pi.pid) : -1, grade: pi.grade, length: pi.length || 0, bolts: pi.bolts || 0, name: pi.name || '', description: pi.description || '' })),
    })),
    photos: S.photos.map(photoPayload),
    photo_order: S.photos.map(p => p.id),
    illustrations: S.illustrations.map(il => ({ orig: S.illOrig.has(il.iid) ? S.illOrig.get(il.iid) : -1, file: il.file, caption: il.caption, credit: il.credit })),
  });
  // facteurs de taille du texte de la photo (1 par défaut), arrondis comme le serveur
  const r2 = x => Math.round(x * 100) / 100;
  const tscale = p => { const t = p.text_scale || {}; return { grade: r2(t.grade || 1), name: r2(t.name || 1), badge: r2(t.badge || 1) }; };
  // facteurs effectifs : thème (topo.text) × photo
  const effScale = (p, k) => ((topo.text && topo.text[k]) || 1) * (p ? tscale(p)[k] : 1);
  // ----- enregistrement automatique : ce qui s'écrit, et quand (voir autosave.js) -----
  // clé de comparaison : ce qui serait écrit, sans les positions dans le fichier (orig), qui changent à chaque enregistrement
  const keyOf = p => JSON.stringify(p, (k, v) => (k === 'orig' ? undefined : v));
  S.savedP = payload(); S.savedKey = keyOf(S.savedP);
  const gradeState = g => { g = (g || '').trim(); if (!g) return 'ok'; const c = grades.get(g); return !c ? 'checking' : c.valid === false ? 'bad' : 'ok'; };
  // L'état courant, où les parties qui ne peuvent pas s'enregistrer maintenant (tracé à un seul point, cotation illisible,
  // texte trop long…) gardent leur dernière valeur enregistrée : le reste s'écrit, jamais un état invalide.
  function snapshot() {
    const full = payload(), probs = [], sv = S.savedP, pitchSubst = [];
    const savedRoute = r => (r.orig >= 0 && sv.routes[r.orig]) || null;
    const routes = full.routes.map((r, i) => {
      let out = r; const sr = savedRoute(r), lab = 'voie ' + r.num;
      const fix = (patch, why) => { out = { ...out, ...patch }; probs.push(why); };
      if (r.line && r.line.points.length === 1) fix({ line: sr ? sr.line : null }, 'le tracé de la ' + lab + ' n\'a qu\'un point (il en faut 2 au moins)');
      const gs = gradeState(r.grade);
      if (gs !== 'ok') fix({ grade: sr ? sr.grade : '' }, gs === 'bad' ? 'cotation illisible « ' + r.grade + ' » (' + lab + ')' : 'cotation de la ' + lab + ' en cours de vérification');
      if ((r.warning || '').length > WARN_MAX) fix({ warning: sr ? sr.warning : '' }, 'interdiction trop longue (' + lab + ' : ' + WARN_MAX + ' signes au plus)');
      if (r.pitches.some(pi => !pi.grade.trim() || gradeState(pi.grade) !== 'ok')) {
        pitchSubst[i] = true;
        fix({ pitches: sr ? sr.pitches.map((pi, j) => ({ ...pi, orig: j })) : [] }, 'cotation illisible dans une longueur (' + lab + ')');
      }
      return out;
    });
    const body = { ...full, routes };
    if (!full.name.trim()) { body.name = sv.name; probs.push('le nom du secteur est vide'); }
    if (full.warning.length > WARN_MAX) { body.warning = sv.warning; probs.push('interdiction du secteur trop longue (' + WARN_MAX + ' signes au plus)'); }
    return {
      key: keyOf(body), body, problems: probs, pitchSubst,
      // l'état tel qu'envoyé : l'utilisateur continue à modifier pendant la requête, les positions dans le fichier s'en déduisent
      ids: S.routes.map(r => r.id), pitchIds: S.routes.map(r => (r.pitches || []).map(pi => pi.pid)),
      illIds: S.illustrations.map(il => il.iid), refIds: S.photos.map(p => p.references.map(rf => rf.rid)),
    };
  }
  async function send(snap, o) {
    S.sending = true; S.seq++;
    try {
      const res = await api(API, { method: 'POST', headers: { 'Content-Type': 'application/json' }, keepalive: !!(o && o.keepalive), body: JSON.stringify({ mtime: S.mtime, ...snap.body }) });
      S.origById = new Map();
      res.routes.forEach((sr, i) => {
        const id = snap.ids[i]; if (id == null) return;
        S.origById.set(id, i);
        grades.set(sr.grade, { rank: (grades.get(sr.grade) || {}).rank, band: sr.band, color: sr.color, text: sr.text, valid: true });
        const cr = route(id);
        if (cr) Object.assign(cr, { band: sr.band, color: sr.color, text: sr.text });
        if (snap.pitchSubst[i]) return; // longueurs non écrites : leurs positions dans le fichier n'ont pas changé
        snap.pitchIds[i].forEach((pid, j) => {
          S.pitchOrig.set(pid, j);
          const pi = cr && cr.pitches.find(x => x.pid === pid), sp = sr.pitches[j];
          if (pi && sp) Object.assign(pi, { band: sp.band, color: sp.color, text: sp.text });
        });
      });
      S.illOrig = new Map(snap.illIds.map((iid, i) => [iid, i]));
      S.refOrig = new Map(); snap.refIds.forEach(rids => rids.forEach((rid, i) => S.refOrig.set(rid, i)));
      for (const ts of topo.sectors) if (ts.site === site && ts.slug === slug) ts.name = res.name;
      const sts = mySite(), sec = sts && sts.sectors.find(x => x.slug === slug); if (sec) sec.name = res.name;
      S.mtime = res.mtime;
      S.savedP = snap.body; S.savedKey = snap.key;
      if (el.banner) el.banner.replaceChildren();
      if (res.issues && res.issues.length) toast('Attention : ' + res.issues.slice(0, 3).join(' ; '), 'warn');
      renderList(); renderSvg();
    } finally { S.sending = false; S.seq++; }
  }
  const AS = Autosave.create({
    snapshot, saved: () => S.savedKey, send,
    onState: i => { if (el.status) { setStatus(el.status, i.state, i.text); titleOf(i.state !== 'ok'); } },
    onConflict: msg => showConflict(msg),
  });
  const guardLeave = Autosave.guardFor(AS, 'de ce secteur');

  // bande « ? » : couleurs de repli des voies sans cotation connue (fournies par le thème)
  const unknownBand = () => topo.bands.find(b => b.key === '?') || { color: '#cccccc', text: '#000000' };

  const route = id => S.routes.find(r => r.id === id) || null;
  const selRoute = () => route(S.sel);
  const photo = () => S.photos.find(p => p.id === S.photoId) || null;
  S.photoId = (() => {
    const first = S.routes.find(r => r.line && S.photos.some(p => p.id === r.line.photo));
    return first ? first.line.photo : (S.photos[0] && S.photos[0].id) || null;
  })();

  // ----- historique -----
  const snap = () => JSON.stringify({ name: S.name, description: S.description, approach: S.approach, orientation: S.orientation, warning: S.warning, routes: S.routes, sel: S.sel, photos: S.photos, illustrations: S.illustrations });
  function restore(js) {
    const d = JSON.parse(js);
    S.name = d.name; S.description = d.description; S.approach = d.approach; S.orientation = d.orientation; S.warning = d.warning || ''; S.routes = d.routes; S.illustrations = d.illustrations;
    // le fichier image d'une photo (remplacement) n'est pas annulable : on garde l'actuel
    S.photos = d.photos.map(rp => { const cur = S.photos.find(q => q.id === rp.id); return cur ? { ...rp, file: cur.file, url: cur.url, w: cur.w, h: cur.h } : rp; });
    S.refKey = null;
    S.sel = S.routes.some(r => r.id === d.sel) ? d.sel : null;
    if (!S.routes.some(r => (r.pitches || []).some(p => p.pid === S.pitchSel))) S.pitchSel = null;
    S.selPt = null; S.hoverPt = null; S.magnet = null; closeTool();
    if (!photo()) { S.photoId = S.photos[0] ? S.photos[0].id : null; S.refSel = null; S.align = false; S.calib = null; loadPhoto(); } else renderPhotoSel();
    renderAll();
  }
  function pushHistory() {
    S.undo.push(snap());
    if (S.undo.length > 300) S.undo.shift();
    S.redo = [];
    updateStatus();
  }
  function undo() {
    if (!S.undo.length) return toast('Rien à annuler');
    S.redo.push(snap()); restore(S.undo.pop());
  }
  function redo() {
    if (!S.redo.length) return toast('Rien à rétablir');
    S.undo.push(snap()); restore(S.redo.pop());
  }

  // ----- DOM -----
  const app = $('#app');
  const el = {};
  const svgIco = kids => sv('svg', { class: 'ico', viewBox: '0 0 16 16', width: 16, height: 16, fill: 'none', stroke: 'currentColor', 'stroke-width': 1.7, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true', focusable: 'false' }, ...kids);
  el.status = statusEl();
  el.undo = undoBtn(undo);
  el.redo = redoBtn(redo);
  el.photoSel = h('select', { id: 'f-photosel', title: 'Photo affichée', 'aria-label': 'Photo affichée', onchange: ev => setPhoto(ev.target.value) });
  el.upload = h('input', { type: 'file', id: 'f-upload', accept: 'image/jpeg,image/png', hidden: true, onchange: ev => { const f = ev.target.files[0]; ev.target.value = ''; uploadPhotoFile(f); } });
  el.banner = h('div');
  const cur = site + '/' + slug;
  // secteurs de CE site, puis la page du site et les autres sites (leur page : on n'y mélange pas leurs secteurs)
  el.sectorSel = h('select', { id: 'f-sectorsel', title: 'Changer de secteur', 'aria-label': 'Secteur affiché : en choisir un autre', onchange: ev => {
    const v = ev.target.value;
    if (v === cur) return;
    const href = v.startsWith('site:') ? siteURL(v.slice(5)) : secURL(site, v);
    if (!guardLeave(href)) ev.target.value = cur;
    else location.href = href;
  } });
  const sectorOptions = () => {
    const st = siteOf(site);
    const others = (WS.sites || []).filter(x => x.slug !== site && !x.error);
    return [h('optgroup', { label: 'Secteurs du site ' + siteName() }, (st ? st.sectors : []).map(x => h('option', { value: x.slug, selected: x.slug === slug }, x.name))),
      h('optgroup', { label: 'Ailleurs' }, h('option', { value: 'site:' + site }, '↑ Page du site « ' + siteName() + ' »'), others.map(x => h('option', { value: 'site:' + x.slug }, '→ ' + x.name)))];
  };
  el.sectorSel.replaceChildren(...sectorOptions());

  // « Aperçu avec le topo … » : seulement s'il y a plusieurs topos qui utilisent le site
  function previewItems() {
    const sc = libMode() ? (WS.sites || []).find(x => x.slug === site) : null;
    if (!sc || sc.used_by.length < 2) return [];
    return sc.used_by.map(t => ({ label: 'Avec le topo « ' + t.title + ' »', checked: t.slug === CTX.topo, onclick: () => {
      if (t.slug === CTX.topo) return;
      const u = new URL(location.href); u.searchParams.set('topo', t.slug);
      try { localStorage.setItem(pvKey(site), t.slug); } catch (e) { /* stockage indisponible */ }
      const href = u.pathname + u.search;
      if (guardLeave(href)) location.href = href;
    } }));
  }

  el.top = appHeader({
    active: 'sites', guard: guardLeave, sector: true, web: previewSectorPath(site, slug),
    crumbs: [{ label: siteName(), href: siteURL(site), level: 'site' }, { label: data.name, level: 'sector', node: el.sectorSel }],
    previewItems,
    status: el.status, undo: el.undo, redo: el.redo,
    pv: PV.attach({ empty: () => !S.photos.length && !S.routes.length, scope: () => 'sector:' + site + '/' + slug, draft: () => (S.photos.length && S.routes.length ? { sector: snapshot().body } : null) }),
  });

  el.img = h('img', { alt: '', draggable: false });
  el.ref = h('img', { class: 'ref', alt: '', draggable: false, onload: () => {
    const r = curRef();
    if (r && !(r.w && r.h)) { r.w = el.ref.naturalWidth; r.h = el.ref.naturalHeight; applyRef(); }
  } });
  el.ov = document.createElementNS(SVGNS, 'svg');
  el.ov.id = 'ov';
  el.world = h('div', { id: 'world' }, el.img, el.ref, el.ov);
  el.zoom = h('span', { class: 'zoom', 'aria-live': 'off' }, '100%');
  const Z_MIN = 0.02, Z_MAX = 12, zToV = z => Math.round(Math.log(z) * 100), vToZ = v => Math.exp(v / 100);
  el.zoomRange = h('input', { type: 'range', id: 'f-zoom', class: 'zoomrange', min: zToV(Z_MIN), max: zToV(Z_MAX), step: 1, value: 0, 'aria-label': 'Zoom de la photo', title: 'Zoom (molette de la souris, touches + et −)',
    oninput: ev => { const r = el.stage.getBoundingClientRect(); zoomAt(vToZ(+ev.target.value) / S.view.s, r.width / 2, r.height / 2); } });
  el.bufbox = h('span', { class: 'buf', hidden: true });
  el.stageNote = h('span', { class: 'chip warnchip', hidden: true }, 'Tracés masqués dans le PDF et la page web');
  el.hidden = h('button', { class: 'chip warnchip', hidden: true, title: 'Afficher de nouveau les tracés (H)', onclick: () => toggleHideLines() }, '◌ Tracés masqués · H pour afficher');
  el.selRect = h('div', { class: 'selrect', hidden: true });
  // photo absente : zone où l'on dépose une photo (ou que l'on remplace par le choix d'un fichier)
  el.empty = h('div', { class: 'empty', hidden: true },
    h('div', { class: 'dropbox' },
      svgIco([sv('rect', { x: 2, y: 3, width: 12, height: 10, rx: 1.5 }), sv('path', { d: 'M2.5 11l3-3 2.5 2 2-1.5L13.5 11' }), sv('circle', { cx: 10.6, cy: 6, r: 1 })]),
      h('p', { class: 'droptitle' }, 'Déposez une photo ici ou choisissez un fichier'),
      h('button', { class: 'btn primary', id: 'f-pick-photo', onclick: () => el.upload.click() }, 'Choisir une photo…'),
      h('p', { class: 'note' }, 'Image JPEG ou PNG : de préférence la falaise vue de face.')));
  el.dropHint = h('div', { class: 'drophint', hidden: true, 'aria-hidden': 'true' }, 'Déposez la photo pour l\'ajouter au secteur');
  el.stage = h('div', { id: 'stage', class: 'm-select' }, el.world, el.empty, el.selRect, el.dropHint);
  // indication des nœuds partagés : pastille posée sur le coin de la photo (la barre du bas garde une hauteur stable)
  el.sharedGrp = h('div', { class: 'sharedgrp', role: 'group', 'aria-label': 'Nœud partagé avec d\'autres voies', hidden: true },
      el.sharedTxt = h('span', { class: 'sharedtxt' }),
      el.togetherBtn = h('button', { class: 'btn sm ib', type: 'button', id: 'f-together', 'aria-pressed': 'true', onclick: toggleTogether,
        title: 'Déplacer ensemble : glisser ce nœud déplace aussi les nœuds confondus des autres voies (Alt + glisser : cette voie seulement)' },
        sv('svg', { class: 'ico', viewBox: '0 0 16 16', width: 16, height: 16, fill: 'none', stroke: 'currentColor', 'stroke-width': 1.7, 'aria-hidden': 'true' },
          sv('circle', { cx: 6, cy: 8, r: 3.6 }), sv('circle', { cx: 10, cy: 8, r: 3.6 })),
        h('span', { class: 'lb' }, 'Déplacer ensemble')));

  // ----- outils de la photo : Sélection, Tracer, Relais, Gomme (un seul actif à la fois) -----
  const TOOLS = [
    { id: 'select', label: 'Sélection', key: 'S', tip: 'choisir une voie, déplacer un point, une pastille ou une cotation', ico: () => [sv('path', { d: 'M3.5 2.5l8 4.6-3.6 1-1.8 3.4z' })] },
    { id: 'draw', label: 'Tracer', key: 'T', tip: 'poser les points d\'une voie, du pied au sommet', ico: () => [sv('path', { d: 'M2.5 13.5C4 8 6.5 11 8 7s3.5-3 5.5-4.5' }), sv('circle', { cx: 2.8, cy: 13.2, r: 1.4, fill: 'currentColor', stroke: 'none' })] },
    { id: 'belay', label: 'Relais', key: 'R', tip: 'mettre ou retirer un relais sur un point du tracé', ico: () => [sv('circle', { cx: 8, cy: 8, r: 5 }), sv('circle', { cx: 8, cy: 8, r: 1.8, fill: 'currentColor', stroke: 'none' })] },
    { id: 'erase', label: 'Gomme', key: 'E', tip: 'retirer un point du tracé', ico: () => [sv('path', { d: 'M9.5 2.8l4 4-6 6H4.6L2.6 10.3z' }), sv('path', { d: 'M6 6.2l4 4M8 13.2h6' })] },
  ];
  el.toolBtns = {};
  el.finishBtn = h('button', { class: 'btn sm primary', type: 'button', id: 'f-finish', onclick: () => finishDraw() }, '✓ Terminer');
  el.restartBtn = h('button', { class: 'btn sm', type: 'button', id: 'f-restart', title: 'Effacer le tracé de cette voie et le refaire (Ctrl+Z pour revenir)', onclick: () => restartLine() }, 'Recommencer le tracé');
  el.belayMenu = kebab('Type de relais posé par l\'outil', () => S.belayTypes.map(b => ({
    label: b.label, checked: b.id === (S.belayPick || S.belayDefault), icon: sv('svg', { class: 'belayico', width: 20, height: 20, viewBox: '0 0 22 22', 'aria-hidden': 'true' }, belaySymbol(b.id, 1, 1, 20)),
    onclick: () => pickBelay(b.id),
  })), { text: '…', cls: 'btn sm ib belaymenu', title: 'Choisir le type de relais' });
  el.belayMenuBox = h('span', { class: 'kebabbox' }, el.belayMenu);
  el.toolHelp = h('span', { class: 'toolhelp', id: 'f-toolhelp', 'aria-live': 'polite' });
  el.toolExtra = h('div', { class: 'toolextra' });
  el.toolbar = h('div', { class: 'toolbar', role: 'toolbar', 'aria-label': 'Outils de la photo' },
    h('div', { class: 'toolgrp' }, TOOLS.map(t => el.toolBtns[t.id] = h('button', { class: 'btn tool', type: 'button', 'data-tool': t.id, 'aria-pressed': String(t.id === S.mode), 'aria-keyshortcuts': t.key,
      title: `${t.label} (${t.key}) : ${t.tip}`, onclick: () => setMode(t.id) }, svgIco(t.ico()), h('span', { class: 'lb' }, t.label)))),
    el.toolHelp, el.toolExtra);
  el.guide = h('div', { class: 'guide', hidden: true });

  // barre sous la photo : zoom, Ajuster, nœud sélectionné ; elle ne recouvre jamais la photo
  el.nodeBar = h('div', { class: 'nodegrp', role: 'group', 'aria-label': 'Type du ou des nœuds sélectionnés', hidden: true });
  el.nodeMenu = kebab('Type du nœud sélectionné', () => nodeMenuItems(), { text: 'Nœud ▾', cls: 'btn sm ib nodemenu', title: 'Type du nœud sélectionné : auto, lisse, symétrique, angle' });
  el.nodeMenuBox = h('span', { class: 'kebabbox', hidden: true }, el.nodeMenu);
  el.photoBox = h('label', { class: 'photobox', hidden: true }, 'Photo ', el.photoSel);
  el.bar = h('div', { class: 'stagebar' },
    h('div', { class: 'zoomgrp', role: 'group', 'aria-label': 'Zoom de la photo' }, el.zoomRange, el.zoom,
      h('button', { class: 'btn sm', id: 'f-fit', title: 'Tout voir (F)', onclick: fit }, 'Ajuster')),
    el.photoBox, el.nodeBar, el.nodeMenuBox, el.bufbox, el.hidden, el.stageNote);

  // superposition de la photo courante : ce que le PDF et le site dessinent (l'éditeur trace toujours tout)
  el.overlay = h('select', { title: 'Ce que le PDF et le site dessinent sur la photo', onchange: ev => {
    const p = photo(); if (!p) return;
    pushHistory(); p.overlay = ev.target.value; ev.target.blur();
    syncOverlay(); updateStatus();
  } },
    [['full', 'tracés et pastilles'], ['badges', 'pastilles seules'], ['none', 'rien']].map(([v, t]) => h('option', { value: v }, t)));
  el.overlayNote = h('p', { class: 'note', hidden: true }, 'Tracés masqués dans le PDF et la page web');
  el.overlayBox = h('div', { class: 'overlaybox' }, h('label', null, 'Montrer dans le PDF et la page web : ', el.overlay), el.overlayNote);
  // taille du texte écrit sur les tracés de la photo courante (facteurs, 1 = taille du thème)
  const WARN_EXAMPLE = 'ex. Escalade interdite du 15/02 au 15/06.';
  const WARN_HELP = 'Affiché en rouge dans le PDF et la page web.';
  const TEXT_SLIDERS = [['grade', 'Cotations'], ['name', 'Noms'], ['badge', 'Pastilles']];
  el.tsRows = {};
  el.textBox = h('div', { class: 'textbox' }, h('h3', null, 'Taille du texte'),
    ...TEXT_SLIDERS.map(([k, label]) => {
      const val = h('span', { class: 'val' });
      const inp = h('input', { type: 'range', id: 'f-ts-' + k, min: 0.3, max: 3, step: 0.05, value: 1,
        'aria-label': 'Taille des ' + label.toLowerCase(),
        oninput: ev => {
          const p = photo(); if (!p) return;
          field(() => { p.text_scale = { ...tscale(p), [k]: r2(+ev.target.value) }; });
          syncText();
        } });
      const reset = h('button', { class: 'btn sm', id: 'f-tsr-' + k, title: 'Revenir à 1', onclick: () => {
        const p = photo(); if (!p || tscale(p)[k] === 1) return;
        pushHistory(); p.text_scale = { ...tscale(p), [k]: 1 }; S.typing = false;
        syncText(); renderSvg(); updateStatus();
      } }, '⟲');
      el.tsRows[k] = { inp, val, reset };
      return h('label', null, label + ' ', val, h('span', { class: 'rangerow' }, inp, reset));
    }),
    el.textNote = h('p', { class: 'note', hidden: true }));
  el.sname = h('input', { type: 'text', id: 'f-sname', maxlength: 200, oninput: ev => field(() => { S.name = ev.target.value; }) });
  el.sapproach = h('input', { type: 'text', id: 'f-approach', maxlength: 300, placeholder: 'ex. 5 min depuis le parking', oninput: ev => field(() => { S.approach = ev.target.value; }) });
  el.sorient = h('input', { type: 'text', id: 'f-orientation', maxlength: 40, list: 'orientations', placeholder: 'ex. S, NE…', oninput: ev => field(() => { S.orientation = ev.target.value; }) });
  el.orientList = h('datalist', { id: 'orientations' }, ['N', 'NE', 'E', 'SE', 'S', 'SO', 'O', 'NO'].map(v => h('option', { value: v })));
  el.swarn = h('input', { type: 'text', id: 'f-swarn', maxlength: WARN_MAX, placeholder: WARN_EXAMPLE, 'aria-describedby': 'f-swarn-note', oninput: ev => field(() => { S.warning = ev.target.value; }) });
  el.sdesc = h('textarea', { rows: 3, id: 'f-sdesc', oninput: ev => field(() => { S.description = ev.target.value; }) });
  el.list = h('ul', { id: 'routes', role: 'listbox', 'aria-label': 'Voies' });
  sortable(el.list, { itemSel: 'li', key: e => e.dataset.id, label: e => 'Voie ' + ((S.routes.find(r => String(r.id) === e.dataset.id) || {}).num || ''),
    enabled: () => !!el.listDnD, undo: false, onMove: (from, to) => moveRouteTo(from, to) });
  el.form = h('div', { class: 'form' });

  // gestion des secteurs : actions immédiates (hors historique) ; ce secteur est d'abord enregistré
  async function settle(what) {
    if (await AS.flush()) return true;
    await dialog({ title: 'Enregistrement impossible pour l\'instant', confirm: 'OK', hideCancel: true,
      body: [h('p', null, what + ' : ce secteur doit d\'abord être enregistré.'), h('p', { class: 'note' }, AS.reason() ? 'Raison : ' + AS.reason() + '.' : '')] });
    return false;
  }
  const mySite = () => siteOf(site);
  const mySector = () => { const st = mySite(); return (st && st.sectors.find(x => x.slug === slug)) || { slug, name: S.name, file: S.file }; };
  function syncSectorSel() {
    el.sectorSel.replaceChildren(...sectorOptions());
    const st = mySite(), n = st ? st.sectors.length : 0, i = st ? st.sectors.findIndex(x => x.slug === slug) : -1;
    el.secUp.disabled = i <= 0; el.secDown.disabled = i < 0 || i >= n - 1;
    el.secDel.disabled = n <= 1;
    el.secDelNote.hidden = n > 1;
  }
  async function moveMySector(d) {
    if (!await settle('Réordonner les secteurs')) return;
    if (await moveSectorFlow(mySite(), slug, d)) { syncSectorSel(); toast('Ordre des secteurs enregistré'); }
  }
  el.secUp = h('button', { class: 'btn sm', id: 'sec-up', title: 'Placer ce secteur avant le précédent', onclick: () => moveMySector(-1) }, '↑ Monter');
  el.secDown = h('button', { class: 'btn sm', id: 'sec-down', title: 'Placer ce secteur après le suivant', onclick: () => moveMySector(1) }, '↓ Descendre');
  el.secNew = h('button', { class: 'btn sm', id: 'sec-new', onclick: async () => {
    if (!await settle('Créer un secteur')) return;
    const sl = await createSectorFlow(mySite()); if (sl) { AS.drop(); location.href = secURL(site, sl); }
  } }, '+ Nouveau secteur');
  el.secDel = h('button', { class: 'btn sm danger', id: 'sec-del', title: 'Mettre ce secteur à la corbeille', onclick: async () => {
    if (!await settle('Supprimer ce secteur')) return;
    if (await deleteSectorFlow(mySite(), { ...mySector(), name: S.name, file: S.file })) { AS.drop(); location.href = siteURL(site); }
  } }, 'Supprimer ce secteur…');
  el.secDelNote = h('p', { class: 'note', hidden: true }, topo.multi ? 'Un site garde au moins un secteur : créez-en un autre pour pouvoir supprimer celui-ci.' : 'Le topo garde au moins un secteur : créez-en un autre pour pouvoir supprimer celui-ci.');

  el.photosBody = h('div', { class: 'panelbody' });
  el.illBody = h('div', { class: 'panelbody' });
  sortable(el.illBody, { itemSel: '.item', undo: false, key: e => e.dataset.iid, label: e => 'Illustration ' + (+e.dataset.ill + 1),
    enabled: () => S.illustrations.length > 1, onMove: (from, to) => moveIllTo(from, to, true) });
  el.replaceFile = h('input', { type: 'file', id: 'f-replace-file', accept: 'image/jpeg,image/png', hidden: true, onchange: uploadReplace });
  el.illFile = h('input', { type: 'file', id: 'f-ill-file', accept: 'image/jpeg,image/png', hidden: true, onchange: uploadIllustration });
  // ----- colonne de droite : deux onglets, Voies et Secteur -----
  el.filter = h('input', { type: 'search', id: 'f-filter', placeholder: 'Filtrer : numéro ou nom', 'aria-label': 'Filtrer les voies par numéro ou nom', autocomplete: 'off',
    oninput: ev => { S.filter = ev.target.value; renderList(); },
    onkeydown: ev => {
      if (ev.key === 'Enter') { const v = visibleRoutes(); if (v.length) { ev.preventDefault(); el.filter.blur(); selectRoute(v[0].id); } }
      else if (ev.key === 'Escape' && el.filter.value) { ev.stopPropagation(); el.filter.value = ''; S.filter = ''; renderList(); }
    } });
  el.count = h('p', { class: 'listcount', hidden: true, 'aria-live': 'polite' });
  el.listEmpty = h('p', { class: 'listempty', hidden: true });
  el.dPill = h('span', { class: 'pill' });
  el.dName = h('span', { class: 'nm' });
  el.routeMenu = kebab('Autres actions de la voie', () => {
    const i = S.routes.findIndex(r => r.id === S.sel);
    return [
      { label: '+ Voie après celle-ci', note: 'prend le numéro suivant ; décale les suivantes si besoin', onclick: () => addRoute() },
      '-',
      { label: '↑ Monter dans la liste', disabled: i <= 0, onclick: () => moveRoute(-1) },
      { label: '↓ Descendre dans la liste', disabled: i < 0 || i >= S.routes.length - 1, onclick: () => moveRoute(1) },
      { label: 'Renuméroter dans l\'ordre de la liste…', disabled: S.routes.length < 2, onclick: () => renumberInOrder() },
      '-',
      { label: 'Supprimer la voie…', danger: true, onclick: () => deleteRoute() },
    ];
  }, { title: 'Ajouter une voie après celle-ci, monter, descendre, renuméroter, supprimer' });
  el.listMenu = kebab('Autres actions sur la liste des voies', () => [
    { label: 'Renuméroter dans l\'ordre de la liste…', disabled: S.routes.length < 2, note: 'toute la liste, avec un aperçu', onclick: () => renumberInOrder() },
  ], { id: 'f-listmenu', title: 'Renuméroter dans l\'ordre de la liste' });
  el.listView = h('div', { id: 'listview' },
    h('div', { class: 'listtools' }, el.filter, h('button', { class: 'btn primary', id: 'f-addroute', onclick: addRoute, title: 'Ajouter une voie (après la sélection ; les numéros suivants se décalent si besoin)' }, '+ Voie'), h('span', { class: 'kebabbox' }, el.listMenu)),
    el.count, el.listEmpty, el.list);
  el.detailView = h('div', { id: 'detailview', hidden: true },
    h('div', { class: 'detailhead' },
      h('button', { class: 'btn sm', id: 'f-back', title: 'Revenir à la liste des voies (Échap)', onclick: () => deselect() }, '← Toutes les voies'),
      h('span', { class: 'sp' }),
      h('button', { class: 'btn sm', id: 'f-addafter', title: 'Ajouter une voie juste après celle-ci : elle prend le numéro suivant, les suivantes se décalent si besoin', onclick: () => addRoute() }, '+ Voie après'),
      h('span', { class: 'kebabbox' }, el.routeMenu)),
    h('div', { class: 'detailtitle' }, el.dPill, el.dName),
    el.toolBox = h('section', { class: 'toolbox', id: 'toolbox', role: 'group', hidden: true }), el.form);

  // sections repliables de l'onglet Secteur : le rare est rangé
  el.secCount = {};
  const section = (id, title, kids, open) => {
    const cnt = h('span', { class: 'seccount', hidden: true });
    el.secCount[id] = cnt;
    return h('details', { class: 'sect', id: 'sec-' + id, open: open || null }, h('summary', null, h('span', { class: 'sectitle' }, title), cnt), h('div', { class: 'secbody' }, ...kids));
  };
  el.secMore = section('more', 'Plus d\'options', [
    h('label', { class: 'warnfield' }, 'Interdiction / avertissement du secteur', el.swarn), h('p', { class: 'note', id: 'f-swarn-note' }, WARN_HELP + ' Vaut pour tout le secteur.'),
    h('div', { class: 'mgmt' }, h('h3', null, topo.multi ? 'Secteurs du site' : 'Secteurs'),
      h('div', { class: 'actions' }, el.secUp, el.secDown, el.secNew, el.secDel), el.secDelNote,
      h('p', { class: 'note' }, 'Ces actions sont immédiates (pas d\'annulation). Un secteur supprimé est mis à la corbeille : rien n\'est effacé.'))]);
  const sectorPanel = [
    h('label', null, 'Nom du secteur', el.sname),
    h('div', { class: 'row2' }, h('label', null, 'Approche', el.sapproach), h('label', null, 'Orientation', el.sorient)),
    mdToolbar(el.sdesc, () => {}),
    h('label', null, 'Description', el.sdesc),
    section('photos', 'Photos', [el.photosBody, el.replaceFile], true),
    section('display', 'Affichage sur la photo', [el.overlayBox, el.textBox]),
    section('ill', 'Illustrations', [el.illBody, el.illFile]),
    section('ref', 'Image de référence', [buildRefPanel()]),
    el.secMore,
    el.orientList];
  const TABS = [
    ['routes', 'Voies', [el.listView, el.detailView], true],
    ['sector', 'Secteur', sectorPanel],
  ];
  el.tabBadge = {}; el.tabBtn = {}; el.tabPanel = {};
  for (const [id, label, kids, flush] of TABS) {
    el.tabBadge[id] = h('span', { class: 'badge', hidden: true });
    el.tabBtn[id] = h('button', { class: 'tab', role: 'tab', id: 'tab-' + id, 'aria-controls': 'tp-' + id, 'aria-selected': 'false', tabindex: -1,
      onclick: () => showTab(id), onkeydown: ev => tabKey(ev, id) }, label, el.tabBadge[id]);
    el.tabPanel[id] = h('div', { class: 'tabpanel' + (flush ? ' flush' : ''), id: 'tp-' + id, role: 'tabpanel', 'aria-labelledby': 'tab-' + id, hidden: true }, ...kids);
  }
  // Petit écran (≤ 900 px) : la photo est en haut, le panneau en bas ; cette glissière (souris, doigt, flèches) règle sa
  // hauteur, et le bouton la replie (la photo prend toute la place) ou la rouvre.
  const SIDE_KEY = 'topo.sideh';
  const sideMax = () => Math.max(160, Math.round(el.editor.getBoundingClientRect().height * 0.8));
  const SIDE_MIN = 52;
  let sideH = 0;
  try { sideH = +sessionStorage.getItem(SIDE_KEY) || 0; } catch (e) { /* stockage indisponible */ }
  const setSideH = (px, keep) => {
    sideH = Math.round(Math.min(Math.max(px, SIDE_MIN), sideMax()));
    el.main.style.setProperty('--side-h', sideH + 'px');
    el.sideToggle.setAttribute('aria-expanded', String(sideH > SIDE_MIN + 8));
    el.sideToggle.textContent = sideH > SIDE_MIN + 8 ? '▾ Replier la liste' : '▴ Voies et réglages';
    if (!keep) { try { sessionStorage.setItem(SIDE_KEY, String(sideH)); } catch (e) { /* ignoré */ } }
  };
  el.sideToggle = h('button', { type: 'button', class: 'btn sm sidetoggle', onclick: () => setSideH(sideH > SIDE_MIN + 8 ? SIDE_MIN : Math.round(el.editor.getBoundingClientRect().height * 0.45)) });
  el.sideGrip = h('div', { class: 'sidegrip' },
    h('div', { class: 'gripbar', role: 'separator', 'aria-orientation': 'horizontal', tabindex: 0, 'aria-label': 'Hauteur du panneau : glisser, ou flèches haut et bas',
      onkeydown: ev => { if (ev.key === 'ArrowUp' || ev.key === 'ArrowDown') { ev.preventDefault(); setSideH(sideH + (ev.key === 'ArrowUp' ? 40 : -40)); } },
      onpointerdown: ev => {
        ev.preventDefault(); const g = ev.currentTarget; g.setPointerCapture(ev.pointerId);
        const y0 = ev.clientY, h0 = sideH;
        const mv = e => setSideH(h0 + (y0 - e.clientY), true);
        const up = () => { g.removeEventListener('pointermove', mv); g.removeEventListener('pointerup', up); g.removeEventListener('pointercancel', up); setSideH(sideH); };
        g.addEventListener('pointermove', mv); g.addEventListener('pointerup', up); g.addEventListener('pointercancel', up);
      } }, h('span', { 'aria-hidden': 'true' })),
    el.sideToggle);
  el.side = h('aside', { class: 'side', 'aria-label': 'Voies et réglages du secteur' },
    el.sideGrip,
    h('div', { class: 'tablist', role: 'tablist', 'aria-label': 'Sections du secteur' }, ...TABS.map(t => el.tabBtn[t[0]])),
    ...TABS.map(t => el.tabPanel[t[0]]));

  el.main = h('div', { class: 'main' }, h('div', { class: 'stagecol' }, el.guide, el.toolbar, h('div', { class: 'stagewrap' }, el.stage, el.sharedGrp), el.bar), el.side);
  el.editor = h('div', { class: 'editor' }, el.top, el.banner, el.main);
  app.replaceChildren(el.editor);
  setSideH(sideH || Math.round(el.editor.getBoundingClientRect().height * (window.innerWidth <= 600 ? 0.36 : 0.42)) || 300, true);

  // Photos : un fichier glissé n'importe où sur l'écran est ajouté au secteur
  const hasFiles = ev => ev.dataTransfer && [...(ev.dataTransfer.types || [])].includes('Files');
  let dragDepth = 0;
  el.editor.addEventListener('dragenter', ev => { if (hasFiles(ev)) { ev.preventDefault(); dragDepth++; el.dropHint.hidden = false; el.stage.classList.add('dropping'); } });
  el.editor.addEventListener('dragover', ev => { if (hasFiles(ev)) { ev.preventDefault(); ev.dataTransfer.dropEffect = 'copy'; } });
  el.editor.addEventListener('dragleave', ev => { if (hasFiles(ev) && --dragDepth <= 0) { dragDepth = 0; el.dropHint.hidden = true; el.stage.classList.remove('dropping'); } });
  el.editor.addEventListener('drop', async ev => {
    if (!hasFiles(ev)) return;
    ev.preventDefault(); dragDepth = 0; el.dropHint.hidden = true; el.stage.classList.remove('dropping');
    for (const f of [...ev.dataTransfer.files]) await uploadPhotoFile(f);
  });

  const SECT_OF = { photos: 'photos', ill: 'ill', ref: 'ref' };
  function showTab(id, focus) {
    if (SECT_OF[id]) { const d = $('#sec-' + SECT_OF[id]); if (d) d.open = true; id = 'sector'; }
    S.tab = id;
    for (const [tid] of TABS) {
      const on = tid === id;
      el.tabBtn[tid].setAttribute('aria-selected', String(on));
      el.tabBtn[tid].tabIndex = on ? 0 : -1;
      el.tabPanel[tid].hidden = !on;
    }
    if (focus) el.tabBtn[id].focus();
  }
  function tabKey(ev, id) {
    const ids = TABS.map(t => t[0]);
    const i = ids.indexOf(id);
    const j = ev.key === 'ArrowRight' ? (i + 1) % ids.length : ev.key === 'ArrowLeft' ? (i + ids.length - 1) % ids.length : ev.key === 'Home' ? 0 : ev.key === 'End' ? ids.length - 1 : -1;
    if (j < 0) return;
    ev.preventDefault(); showTab(ids[j], true);
  }
  // compteurs : le nombre de voies sur l'onglet, celui des photos, illustrations et références sur leurs sections
  function renderTabs() {
    const p = photo();
    el.tabBadge.routes.hidden = !S.routes.length; el.tabBadge.routes.textContent = S.routes.length;
    for (const [id, n] of Object.entries({ photos: S.photos.length, ill: S.illustrations.length, ref: p ? p.references.length : 0 })) { el.secCount[id].hidden = !n; el.secCount[id].textContent = n; }
  }

  // étapes guidées d'un secteur neuf : photo, voie, tracé ; elles disparaissent d'elles-mêmes
  function syncGuide() {
    const hasPhoto = S.photos.length > 0, hasRoute = S.routes.length > 0, drawn = S.routes.some(r => r.line && r.line.points.length >= 2);
    if (hasPhoto && hasRoute && drawn) S.guideDone = true;
    el.guide.hidden = !!S.guideDone;
    if (S.guideDone) return;
    const r = selRoute();
    const step = (n, label, done, now, action) => h('li', { class: done ? 'done' : now ? 'now' : '', 'aria-current': now ? 'step' : null },
      h('span', { class: 'stepn', 'aria-hidden': 'true' }, done ? '✓' : String(n)), h('span', { class: 'steptxt' }, label), now ? action : null);
    el.guide.replaceChildren(h('ol', { class: 'steps', 'aria-label': 'Pour commencer' },
      step(1, 'Photo', hasPhoto, !hasPhoto, h('span', { class: 'stepnote' }, 'déposez-la dans la zone ci-dessous')),
      step(2, 'Voie', hasRoute, hasPhoto && !hasRoute, h('button', { class: 'btn sm primary', id: 'f-guide-route', onclick: addRoute }, 'Ajoutez la première voie')),
      step(3, 'Tracé', drawn, hasPhoto && hasRoute && !drawn, r && !(r.line && r.line.points.length >= 2)
        ? h('button', { class: 'btn sm primary', id: 'f-guide-draw', onclick: () => startDraw(r) }, 'Tracer cette voie')
        : h('span', { class: 'stepnote' }, 'choisissez une voie, puis « Tracer »'))));
  }

  // sélecteur et avertissement de superposition pour la photo courante
  function syncOverlay() {
    const p = photo(), ov = (p && p.overlay) || 'full';
    el.overlayBox.hidden = !p;
    el.overlay.value = ov;
    el.overlayNote.hidden = el.stageNote.hidden = ov === 'full';
  }
  function syncText() {
    const p = photo();
    el.textBox.hidden = !p;
    if (!p) return;
    const ts = tscale(p), th = topo.text || {};
    for (const [k] of TEXT_SLIDERS) {
      const row = el.tsRows[k];
      row.inp.value = ts[k];
      row.val.textContent = '×' + ts[k].toFixed(2);
      row.reset.disabled = ts[k] === 1;
    }
    const mult = TEXT_SLIDERS.filter(([k]) => (th[k] || 1) !== 1).map(([k, l]) => `${l.toLowerCase()} ×${th[k]}`);
    el.textNote.hidden = !mult.length;
    el.textNote.textContent = mult.length ? 'Multipliés par le thème : ' + mult.join(', ') : '';
  }
  // H : masque tous les tracés, pastilles et cotations (affichage seulement, jamais enregistré)
  function toggleHideLines() {
    S.hideLines = !S.hideLines;
    el.hidden.hidden = !S.hideLines;
    renderSvg();
  }

  // ----- état & statut -----
  function updateStatus() {
    renderTabs(); syncGuide();
    el.undo.disabled = !S.undo.length;
    el.redo.disabled = !S.redo.length;
    const o = el.sectorSel.selectedOptions[0]; if (o && o.value === slug) o.textContent = S.name || '(sans nom)';
    AS.touch();
    PV.notify();
  }

  // field : modification d'un champ de formulaire (un seul point d'historique par séance de saisie)
  function field(fn) {
    if (!S.typing) { pushHistory(); S.typing = true; }
    fn();
    renderList(); renderSvg(); updateStatus();
  }
  document.addEventListener('focusout', () => { S.typing = false; });

  // ----- vue (zoom / pan) -----
  function applyView() {
    const v = S.view;
    el.world.style.transform = `translate(${v.tx}px, ${v.ty}px) scale(${v.s})`;
    el.zoom.textContent = Math.round(v.s * 100) + '%';
    if (el.zoomRange && +el.zoomRange.value !== zToV(v.s)) el.zoomRange.value = zToV(v.s);
  }
  function fit() {
    const r = el.stage.getBoundingClientRect();
    // Zone encore sans taille (onglet en arrière-plan, panneau masqué) : on
    // réessaiera dès qu'elle en aura une, sinon le zoom resterait à 0 %.
    if (!(r.width > 0 && r.height > 0 && S.W > 0 && S.H > 0)) { S.needFit = true; return; }
    S.needFit = false;
    const s = Math.min(r.width / S.W, r.height / S.H) * 0.97;
    S.view = { s, tx: (r.width - S.W * s) / 2, ty: (r.height - S.H * s) / 2 };
    applyView(); renderSvg();
  }
  function zoomAt(f, cx, cy) {
    const v = S.view;
    const ns = Math.max(Z_MIN, Math.min(Z_MAX, v.s * f));
    f = ns / v.s;
    v.tx = cx - (cx - v.tx) * f; v.ty = cy - (cy - v.ty) * f; v.s = ns;
    applyView(); scheduleSvg();
  }
  function zoomBy(f) { const r = el.stage.getBoundingClientRect(); zoomAt(f, r.width / 2, r.height / 2); }
  el.stage.addEventListener('wheel', ev => {
    ev.preventDefault();
    if (S.align && curRef() && (ev.shiftKey || ev.altKey)) {
      // mode Caler : Maj+molette = échelle, Alt+molette = rotation de 0,25°, autour du curseur
      const d = ev.deltaY || ev.deltaX;
      if (!d) return;
      const piv = toNorm(ev);
      if (ev.shiftKey) refEdit('scale', x => setTransform(x, RefMath.scaleAround(x.transform, refG(x), Math.exp(-d * (ev.deltaMode === 1 ? 0.05 : 0.0015)), piv)));
      else refEdit('rot', x => setTransform(x, RefMath.rotateAround(x.transform, refG(x), d > 0 ? 0.25 : -0.25, piv)));
      return;
    }
    if (ev.shiftKey || (!ev.ctrlKey && Math.abs(ev.deltaX) > Math.abs(ev.deltaY))) {
      // Maj+molette, ou balayage horizontal du pavé tactile : défilement horizontal
      const d = (ev.deltaY || ev.deltaX) * (ev.deltaMode === 1 ? 16 : 1);
      S.view.tx -= d; applyView(); scheduleSvg();
      return;
    }
    const r = el.stage.getBoundingClientRect();
    zoomAt(Math.exp(-ev.deltaY * (ev.deltaMode === 1 ? 0.05 : 0.0015)), ev.clientX - r.left, ev.clientY - r.top);
  }, { passive: false });
  new ResizeObserver(() => { if (S.needFit) fit(); else scheduleSvg(); }).observe(el.stage);
  document.addEventListener('visibilitychange', () => { if (!document.hidden && S.needFit) fit(); });

  function setPhoto(id) {
    closeTool(); S.magnet = null;
    S.photoId = id;
    S.refSel = null; S.align = false; S.calib = null;
    const r = selRoute();
    if (r && r.line && r.line.photo !== id) { S.sel = null; S.selPt = null; }
    loadPhoto();
    renderAll();
  }
  function renderPhotoSel() {
    el.photoSel.replaceChildren(...S.photos.map((q, i) => h('option', { value: q.id, selected: q.id === S.photoId }, q.caption ? `${i + 1}. ${q.caption}` : `Photo ${i + 1} (${q.id})`)));
    el.photoBox.hidden = S.photos.length < 2;
  }
  function loadPhoto() {
    const p = photo();
    el.empty.hidden = !!p;
    renderPhotoSel();
    if (!p) { el.img.removeAttribute('src'); return; }
    S.W = p.w || 1000; S.H = p.h || 1000;
    sizeWorld();
    el.img.onload = () => {
      if (!p.w) { S.W = el.img.naturalWidth; S.H = el.img.naturalHeight; sizeWorld(); applyRef(); }
      fit();
    };
    el.img.src = p.url;
    fit();
  }
  function sizeWorld() {
    el.world.style.width = S.W + 'px'; el.world.style.height = S.H + 'px';
    el.ov.setAttribute('viewBox', `0 0 ${S.W} ${S.H}`);
    applyRef();
  }
  const toNorm = ev => {
    const r = el.world.getBoundingClientRect();
    return [(ev.clientX - r.left) / r.width, (ev.clientY - r.top) / r.height];
  };
  const clamp01 = x => Math.max(0, Math.min(1, x));
  const r4 = x => Math.round(x * 1e4) / 1e4;

  // ----- géométrie serveur (lissage + position des cotations) -----
  // La position automatique d'une cotation dépend de toutes les voies de la photo :
  // on redemande donc la géométrie de la photo entière dès qu'un tracé, une pastille,
  // une cotation (texte ou position) change.
  // une ligne telle que l'attend /api/smooth (points, nœuds, relais : tout ce qui change la courbe ou la cotation)
  function lineItem(r) {
    return { key: String(r.id), points: r.line.points, nodes: r.line.nodes || [], label: r.line.label || null, grade: effGrade(r), grade_pos: r.line.grade_pos || null,
      name: r.line.name ? (r.name || '') : '', name_at: r.line.name_at || 0, name_side: r.line.name_side || '', name_size: r.line.name_size || 0,
      belays: r.line.belays, top: r.line.top || '', num: String(r.num), label_hint: badgeHint(r) };
  }
  function layoutItems() {
    return S.routes.filter(r => r.line && r.line.photo === S.photoId && r.line.points.length >= 2).map(lineItem);
  }
  // clé d'une ligne pour la courbe : points + nœuds. Les segments reçus (ou calculés localement) ne servent qu'à
  // une ligne dont la clé n'a pas changé depuis.
  const lineKey = l => JSON.stringify([l.points, l.nodes || []]);
  let layoutKeys = new Map(); // id de voie (texte) -> lineKey de la requête dont vient layout
  function ensurePaths() {
    // pendant le glisser d'une poignée la courbe est calculée localement (S.local) : aucune requête
    if (S.dragHandle) return;
    if (inflight) { queued = true; return; }
    const lines = layoutItems();
    if (!lines.length) return;
    const text_scale = tscale(photo());
    const badge_min = badgeMin();
    const sig = JSON.stringify([S.photoId, S.W, S.H, lines, text_scale, badge_min]);
    if (sig === layoutSig) return;
    const keys = new Map(lines.map(li => [li.key, lineKey(li)]));
    inflight = true;
    api('/api/smooth', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ w: S.W, h: S.H, lines, text_scale, badge_min }) })
      .then(res => {
        if (S.dragHandle) return; // réponse périmée : un glisser de poignée a commencé entre-temps
        layout = new Map(Object.entries(res)); layoutKeys = keys; layoutSig = sig;
        if (S.local && keys.get(String(S.local.id)) === S.local.key) S.local = null;
      })
      .catch(e => toast('Lissage : ' + e.message, 'err'))
      .finally(() => { inflight = false; renderSvg(); if (queued) { queued = false; ensurePaths(); } });
  }
  // segments de Bézier effectifs d'une voie, seulement s'ils correspondent à son état actuel (sinon null)
  function freshSegs(r) {
    const l = r.line;
    if (!l || l.points.length < 2) return null;
    const key = lineKey(l);
    if (S.local && S.local.id === r.id && S.local.key === key) return S.local.segs;
    const g = layout.get(String(r.id));
    return g && g.segs && layoutKeys.get(String(r.id)) === key ? g.segs : null;
  }
  // idem, en les demandant au serveur si besoin ; null si la voie a changé pendant l'attente ou en cas d'échec
  async function segsOf(r) {
    const f = freshSegs(r);
    if (f) return f;
    const l = r.line;
    if (!l || l.points.length < 2) return null;
    const key = lineKey(l), item = lineItem(r);
    try {
      const res = await api('/api/smooth', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ w: S.W, h: S.H, lines: [item], text_scale: tscale(photo()) }) });
      const g = res[item.key];
      return g && r.line === l && lineKey(l) === key ? g.segs : null;
    } catch (e) { toast('Lissage : ' + e.message, 'err'); return null; }
  }
  function polyD(l) { return 'M' + l.points.map(p => `${p[0] * S.W} ${p[1] * S.H}`).join(' L'); }
  const segsD = segs => segs.map((q, i) => (i ? '' : `M${q.p0[0] * S.W} ${q.p0[1] * S.H} `) + `C${q.c1[0] * S.W} ${q.c1[1] * S.H} ${q.c2[0] * S.W} ${q.c2[1] * S.H} ${q.p1[0] * S.W} ${q.p1[1] * S.H}`).join(' ');
  function pathOf(r) {
    const l = r.line;
    if (l.points.length < 2) return '';
    if (S.local && S.local.id === r.id && S.local.key === lineKey(l)) return S.local.d;
    const g = layout.get(String(r.id));
    return g ? g.d : polyD(l);
  }
  // centre de la cotation : position imposée, sinon celle calculée par le serveur (null tant qu'inconnue)
  function gradePosOf(r) {
    const l = r.line;
    if (l.points.length < 2) return null;
    if (l.grade_pos) return l.grade_pos;
    const g = layout.get(String(r.id));
    return g ? g.grade_pos : null;
  }

  // ----- relais typés -----
  // line.belays : [{ at, type }] (type vide : défaut du thème) ; line.top : type du relais final.
  const BELAY_SIZE = 20;   // côté du symbole (px écran, à l'échelle des pastilles)
  const BELAY_SPRITE = '/_edit/belays.svg#bel-';
  // Map point -> type ('' = défaut du thème), relais final compris
  function relayTypes(l) {
    const m = new Map();
    for (const b of l.belays) if (!m.has(b.at)) m.set(b.at, b.type || '');
    const last = l.points.length - 1;
    if (last >= 0) m.set(last, l.top || m.get(last) || '');
    return m;
  }
  function belaySymbol(type, x, y, size) {
    return sv('use', { href: BELAY_SPRITE + type, x, y, width: size, height: size, 'pointer-events': 'none' });
  }
  const belayLabel = t => { const b = S.belayTypes.find(x => x.id === t); return b ? b.label : t; };
  // type effectif du relais au point i (null : pas un relais)
  function belayAt(l, i) {
    const m = relayTypes(l);
    return m.has(i) ? m.get(i) : null;
  }
  function setBelayType(l, i, t) {
    if (i === l.points.length - 1) { l.top = t; return; }
    const b = l.belays.find(x => x.at === i);
    if (b) b.type = t;
  }
  // « Type de relais » : visible quand le point sélectionné est un relais (ou le dernier point)
  function syncBelayBox() {
    const box = el.belayBox;
    if (!box || !box.isConnected) return;
    const r = selRoute(), l = r && r.line;
    const t = l && S.selPt != null && l.points[S.selPt] ? belayAt(l, S.selPt) : null;
    if (t === null) { box.hidden = true; box.dataset.key = ''; return; }
    box.hidden = false;
    const key = [r.id, S.selPt, l.points.length].join(':');
    if (box.dataset.key !== key) {
      box.dataset.key = key;
      const sel = h('select', { id: 'f-belaytype', 'aria-label': 'Type de relais',
        onchange: ev => { field(() => setBelayType(l, S.selPt, ev.target.value)); } },
        h('option', { value: '' }, 'Par défaut du thème (' + belayLabel(S.belayDefault) + ')'),
        S.belayTypes.map(b => h('option', { value: b.id }, b.label)));
      const icon = sv('svg', { class: 'belayicon', width: 22, height: 22, viewBox: '0 0 22 22', 'aria-hidden': 'true' });
      box.replaceChildren(
        h('label', null, 'Type de relais (point ' + (S.selPt + 1) + (S.selPt === l.points.length - 1 ? ', sommet' : '') + ')',
          h('span', { class: 'rangerow' }, icon, sel)),
        h('p', { class: 'note' }, 'B : relais oui/non · Maj+B : type suivant'));
      box._sel = sel; box._icon = icon;
    }
    const cur = t === '' ? '' : t;
    if (box._sel.value !== cur) box._sel.value = cur;
    box._icon.replaceChildren(belaySymbol(t || S.belayDefault, 1, 1, 20));
  }

  // ----- nœuds à poignées (line.nodes) -----
  // line.nodes : [{ at, type: smooth|symmetric|corner, in, out }] ; in / out : décalage [dx, dy] normalisé relatif au
  // point (null = absente). Un point sans entrée est « auto » (tangente Catmull-Rom calculée par le serveur).
  // Règles du serveur : nœud intérieur smooth/symmetric : in ET out ; premier : out ; dernier : in ; |v| <= 1.
  // Les alignements se calculent en PIXELS (S.W, S.H), jamais en normalisé : la photo n'est pas carrée.
  const NODE_TYPES = ['auto', 'smooth', 'symmetric', 'corner'];
  const NODE_LABEL = { auto: 'Auto', smooth: 'Lisse', symmetric: 'Symétrique', corner: 'Angle' };
  const samePt = (a, b) => a[0] === b[0] && a[1] === b[1];
  // points consécutifs identiques (fusionnés pour le lissage) : [premier, dernier] indice du groupe de i
  function groupOf(l, i) {
    let a = i, b = i;
    while (a > 0 && samePt(l.points[a - 1], l.points[i])) a--;
    while (b < l.points.length - 1 && samePt(l.points[b + 1], l.points[i])) b++;
    return [a, b];
  }
  // nœud qui s'applique au point i (le premier défini du groupe, comme le serveur) ou null (auto)
  function getNode(l, i) {
    const [a, b] = groupOf(l, i);
    return (l.nodes || []).find(nd => nd.at >= a && nd.at <= b) || null;
  }
  const nodeType = (l, i) => { const nd = getNode(l, i); return nd ? nd.type : 'auto'; };
  function putNode(l, nd) {
    const list = l.nodes || (l.nodes = []);
    const j = list.findIndex(x => x.at === nd.at);
    if (j >= 0) list[j] = nd; else { list.push(nd); list.sort((p, q) => p.at - q.at); }
    return nd;
  }
  function dropNode(l, nd) { l.nodes = (l.nodes || []).filter(x => x !== nd); }
  // vecteurs : normalisé <-> pixels, bornes, arrondi
  const toPx = v => [v[0] * S.W, v[1] * S.H];
  const lenPx = v => Math.hypot(v[0] * S.W, v[1] * S.H);
  function fromPx(p) {
    let v = [p[0] / S.W, p[1] / S.H];
    const m = Math.max(Math.abs(v[0]), Math.abs(v[1]));
    if (m > 1) v = [v[0] / m, v[1] / m]; // |v| <= 1 sans changer la direction
    return [r4(v[0]), r4(v[1])];
  }
  const nonZero = v => !!v && lenPx(v) > 1e-6;
  // poignée « raisonnable » quand rien n'est calculable : tangente du voisinage, tiers de la distance au voisin
  function fallbackHandle(l, i, side) {
    const n = l.points.length, p = toPx(l.points[i]);
    const q = toPx(l.points[side === 'out' ? Math.min(n - 1, i + 1) : Math.max(0, i - 1)]);
    const prev = toPx(l.points[Math.max(0, i - 1)]), next = toPx(l.points[Math.min(n - 1, i + 1)]);
    let t = [next[0] - prev[0], next[1] - prev[1]], tl = Math.hypot(t[0], t[1]);
    const dist = Math.hypot(q[0] - p[0], q[1] - p[1]);
    if (!(tl > 0)) return [0, 0];
    const f = (side === 'out' ? 1 : -1) * dist / 3 / tl;
    return fromPx([t[0] * f, t[1] * f]);
  }
  // poignées effectives du point i (groupe fusionné compris) : lues dans les segments du serveur ; sans segments, calculées.
  // Un côté qui n'existe pas (pas de segment : premier, dernier) vaut null.
  function effHandles(l, i, segs) {
    const [a, b] = groupOf(l, i), n = l.points.length;
    let inH = null, outH = null;
    if (segs) {
      const so = segs.find(q => q.from === b), si = segs.find(q => q.to === a);
      if (so) outH = [r4(so.c1[0] - so.p0[0]), r4(so.c1[1] - so.p0[1])];
      if (si) inH = [r4(si.c2[0] - si.p1[0]), r4(si.c2[1] - si.p1[1])];
    } else {
      if (b < n - 1) outH = fallbackHandle(l, i, 'out');
      if (a > 0) inH = fallbackHandle(l, i, 'in');
    }
    return { in: inH, out: outH };
  }
  // complète les poignées obligatoires manquantes d'un nœud smooth/symmetric (à l'insertion d'un point après le dernier, etc.)
  function completeNode(l, nd) {
    const n = l.points.length;
    for (const side of ['in', 'out']) {
      const need = side === 'in' ? nd.at > 0 : nd.at < n - 1;
      if (!need || nd[side]) continue;
      const opp = nd[side === 'in' ? 'out' : 'in'];
      if (nonZero(opp)) {
        const nb = l.points[nd.at + (side === 'out' ? 1 : -1)], p = l.points[nd.at];
        const o = toPx(opp), ol = Math.hypot(o[0], o[1]);
        const L = nd.type === 'symmetric' ? ol : Math.hypot((nb[0] - p[0]) * S.W, (nb[1] - p[1]) * S.H) / 3;
        nd[side] = fromPx([-o[0] / ol * L, -o[1] / ol * L]);
      } else nd[side] = fallbackHandle(l, nd.at, side);
    }
  }
  // garde les nœuds valides après toute modification des points : sans nœud orphelin ni poignée obligatoire manquante
  function normalizeNodes(l) {
    const n = l.points.length;
    if (n < 2) { l.nodes = []; return; }
    l.nodes = (l.nodes || []).filter(nd => nd.at >= 0 && nd.at < n);
    for (const nd of l.nodes) if (nd.type !== 'corner') completeNode(l, nd);
  }
  // SEUL point d'entrée pour insérer / supprimer un point : renumérote relais et nœuds
  function insertPoint(l, at, p) {
    l.points.splice(at, 0, p);
    l.belays = l.belays.map(b => ({ at: b.at >= at ? b.at + 1 : b.at, type: b.type }));
    if (l.nodes) l.nodes = l.nodes.map(nd => ({ ...nd, at: nd.at >= at ? nd.at + 1 : nd.at }));
    normalizeNodes(l);
  }
  function removePoint(l, i) {
    l.points.splice(i, 1);
    l.belays = l.belays.filter(b => b.at !== i).map(b => ({ at: b.at > i ? b.at - 1 : b.at, type: b.type }));
    if (l.nodes) l.nodes = l.nodes.filter(nd => nd.at !== i).map(nd => ({ ...nd, at: nd.at > i ? nd.at - 1 : nd.at }));
    normalizeNodes(l);
  }
  // poignées à dessiner pour le point i : [{ side, v, auto }] (v : décalage normalisé), seulement les côtés qui existent et non nuls
  function handlesOf(r, i) {
    const l = r.line, n = l.points.length, nd = getNode(l, i), [a, b] = groupOf(l, i);
    const out = [];
    const src = nd ? { in: nd.in, out: nd.out } : effHandles(l, i, freshSegs(r));
    if (!nd && !freshSegs(r)) return out;
    for (const side of ['in', 'out']) {
      if (side === 'in' ? a === 0 : b === n - 1) continue;
      if (nonZero(src[side])) out.push({ side, v: src[side], auto: !nd });
    }
    return out;
  }

  // marqueur d'un point selon le type de son nœud : auto = rond, lisse = carré arrondi, symétrique = carré arrondi
  // avec point central, angle = losange. s : demi-taille ; attrs : attributs du tracé ; ink : couleur du point central.
  function nodeShape(type, cx, cy, s, attrs, ink) {
    if (type === 'smooth' || type === 'symmetric') {
      const q = s * 0.9, shape = sv('rect', { x: cx - q, y: cy - q, width: 2 * q, height: 2 * q, rx: q * 0.38, ...attrs });
      return type === 'smooth' ? [shape] : [shape, sv('circle', { cx, cy, r: q * 0.36, fill: ink, 'pointer-events': 'none' })];
    }
    if (type === 'corner') {
      const q = s * 1.3;
      return [sv('path', { d: `M${cx} ${cy - q}L${cx + q} ${cy}L${cx} ${cy + q}L${cx - q} ${cy}Z`, 'stroke-linejoin': 'round', ...attrs })];
    }
    return [sv('circle', { cx, cy, r: s, ...attrs })];
  }
  // poignées d'un nœud : trait fin + petit rond (halo clair sous un contour sombre : lisibles sur photo claire et sombre),
  // pointillé et atténué pour les poignées auto (effectives, lues dans les segments du serveur). La zone de prise fait
  // 20 px de diamètre ; si la poignée est tout près du point, elle est réduite pour ne jamais recouvrir le point.
  function handleMarks(r, i, k) {
    const l = r.line, p = l.points[i], cx = p[0] * S.W, cy = p[1] * S.H, out = [];
    for (const hd of handlesOf(r, i)) {
      const hx = cx + hd.v[0] * S.W, hy = cy + hd.v[1] * S.H, len = lenPx(hd.v) * S.view.s; // longueur à l'écran
      const dash = hd.auto ? `${3 * k} ${3 * k}` : null, op = hd.auto ? 0.8 : 1;
      out.push(
        sv('line', { x1: cx, y1: cy, x2: hx, y2: hy, stroke: '#fff', 'stroke-width': 3.4 * k, 'stroke-opacity': 0.75 * op, 'stroke-dasharray': dash, 'pointer-events': 'none' }),
        sv('line', { x1: cx, y1: cy, x2: hx, y2: hy, stroke: '#111', 'stroke-width': 1.3 * k, 'stroke-opacity': op, 'stroke-dasharray': dash, 'pointer-events': 'none' }),
        sv('circle', { cx: hx, cy: hy, r: 6.6 * k, fill: 'none', stroke: '#fff', 'stroke-width': 1.8 * k, 'stroke-opacity': 0.85, 'pointer-events': 'none' }),
        sv('circle', { class: 'hdv', cx: hx, cy: hy, r: 4.8 * k, fill: hd.auto ? 'rgba(255,255,255,.4)' : '#fff', stroke: '#111', 'stroke-width': 2 * k, 'stroke-opacity': op, 'pointer-events': 'none' }));
      const hr = len >= 19 ? 10 : len - 9;
      if (hr >= 3) out.push(sv('circle', { class: 'hd', 'data-handle': hd.side, cx: hx, cy: hy, r: hr * k, fill: 'transparent' }));
    }
    return out;
  }

  // Pastilles de l'aperçu : leur position vient du serveur (render.placeBadges, le même calcul que le PDF et la page
  // web : écartées pour ne pas se recouvrir, trait de rappel vers le pied si elles s'en éloignent). Une position
  // enregistrée (line.label) est prioritaire et ne bouge jamais. Affichage seulement : line.label n'est pas modifié.
  // La taille dessinée est au minimum celle de 9 px de rayon (~0,8 de la taille normale) : badgeScale().
  const badgeScale = () => Math.max(effScale(photo(), 'badge'), 9 / 11);
  const BADGE_NOMINAL = 0.026; // côté nominal d'une pastille, en part de la largeur de la photo (render.badgeSize)
  // numéro long (« 16bis ») : pastille élargie, comme le PDF et la page web (render.badgeWidthFactor)
  const badgeWide = r => { const n = [...String(r.num)].length; return n <= 2 ? 1 : 0.36 * n + 0.3; };
  // facteur minimal de taille demandé au serveur pour le placement : la pastille est dessinée à taille d'écran fixe,
  // elle occupe donc une part de photo plus grande quand la photo est petite à l'écran (0 : la taille réelle suffit)
  function badgeMin() {
    if (!photo() || !S.W || !S.view || !S.view.s) return 0;
    const need = 22 * badgeScale() / (BADGE_NOMINAL * S.W * S.view.s);
    return need <= effScale(photo(), 'badge') ? 0 : Math.min(3, Math.ceil(need * 10) / 10);
  }
  // pastille d'un départ commun : au pied de la voie commune (celui de la racine, ou sa pastille imposée), à droite
  // de celle de la référence ; null pour une autre voie (même règle que render.Lines)
  function badgeHint(r) {
    if (r.line.label || !fromOff(r)) return null;
    let root = r;
    for (let i = 0; i < 9 && fromRef(root); i++) root = fromRef(root).ref;
    const f0 = effLine(r).points[0];
    const foot = (root !== r && root.line.label) || f0;
    const same = o => o.line && !o.line.label && fromOff(o) && effLine(o).points[0][0] === f0[0] && effLine(o).points[0][1] === f0[1];
    const n = S.routes.slice(0, S.routes.indexOf(r)).filter(same).length + 1;
    return [foot[0] + n * BADGE_NOMINAL * badgeScale() * 1.08, foot[1]];
  }
  function badgePlaces(routes) {
    const out = new Map();
    for (const r of routes) {
      const l = r.line, g = layout.get(String(r.id)), hint = badgeHint(r);
      const foot = l.label || hint || l.points[0];
      let pos = foot, moved = false;
      // la réponse du serveur ne vaut que pour le pied actuel (pas pendant qu'on déplace le premier point)
      if (!l.label && g && g.badge_pos && g.badge_foot[0] === foot[0] && g.badge_foot[1] === foot[1]) { pos = g.badge_pos; moved = g.badge_leader; }
      out.set(r.id, { x: pos[0] * S.W, y: pos[1] * S.H, x0: foot[0] * S.W, y0: foot[1] * S.H, moved });
    }
    return out;
  }

  // ----- rendu SVG -----
  let svgQueued = false;
  function scheduleSvg() { if (!svgQueued) { svgQueued = true; requestAnimationFrame(() => { svgQueued = false; renderSvg(); }); } }

  function renderSvg() {
    syncBelayBox(); syncNodeBar(); syncShared(); syncAdvButtons();
    if (!photo() || S.hideLines) { el.ov.replaceChildren(...(photo() ? calibMarkers(1 / S.view.s) : [])); return; }
    syncFrom();
    ensurePaths();
    const k = 1 / S.view.s;
    const sel = S.sel;
    const out = [], tags = [], top = [], leaders = [];
    const selSet = new Set(S.selPts), tool = S.tool && S.tool.preview ? S.tool : null;
    const selR = selRoute(), others = selR && selR.line && selR.line.photo === S.photoId ? otherPoints(selR.id) : null; // nœuds des autres voies (partage)
    const routes = S.routes.filter(r => r.line && r.line.photo === S.photoId && r.line.points.length > 0);
    routes.sort((a, b) => (a.id === sel) - (b.id === sel));
    const badgeAt = badgePlaces(routes);
    for (const r of routes) {
      const l = r.line, isSel = r.id === sel, dim = sel != null && !isSel;
      const col = r.color || unknownBand().color;
      const w = isSel ? 4.5 : 3, wh = w + 3;
      const previewing = !!(tool && tool.rid === r.id);
      // photo petite (tablette, téléphone) : une voie choisie met les autres presque en retrait, pour que ses pastilles et sa cotation se lisent
      const g = sv('g', { opacity: dim ? (el.stage.clientWidth < 600 ? 0.12 : 0.4) : previewing ? 0.3 : 1 });
      // grande voie : morceaux colorés par cotation + halo continu (comme le PDF et la page web) ;
      // pg sert aussi aux étiquettes et au surlignage d'une longueur de la voie choisie
      const pgAll = S.pitchPieces ? pitchGeom(r) : null, pg = isSel ? pgAll : null;
      const dashed = r.status === 'project' ? `${8 * k} ${6 * k}` : null;
      const pieces = pgAll ? pgAll.filter(x => x && !x.common) : [];
      if (l.points.length >= 2 && pieces.length && S.pitchHalo) {
        const hh = S.pitchHalo;
        g.append(sv('path', { class: 'grandhalo', d: pathOf(r), fill: 'none', stroke: hh.color, 'stroke-opacity': hh.opacity, 'stroke-width': w * hh.width * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'pointer-events': 'none' }));
      }
      // départ commun : la partie commune (dessinée par la référence) en pointillé discret sur la voie choisie
      if (isSel && l.from && fromOff(r)) {
        const cs = commonSegs(r, l.from.belay);
        if (cs && cs.length) {
          const cd = segsD(cs);
          g.append(sv('path', { class: 'commonpath', d: cd, fill: 'none', stroke: '#111', 'stroke-opacity': 0.45, 'stroke-width': 4.2 * k, 'stroke-linecap': 'round', 'stroke-dasharray': `0.1 ${7 * k}`, 'pointer-events': 'none' }),
            sv('path', { class: 'commonpath', d: cd, fill: 'none', stroke: '#fff', 'stroke-opacity': 0.95, 'stroke-width': 2.4 * k, 'stroke-linecap': 'round', 'stroke-dasharray': `0.1 ${7 * k}`, 'pointer-events': 'none' }));
        }
      }
      if (pg) {
        const cur = pg.find(x => x && x.pid === S.pitchSel);
        if (cur) g.append(sv('path', { d: cur.d, fill: 'none', stroke: '#fff', 'stroke-opacity': 0.85, 'stroke-width': 17 * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'pointer-events': 'none' }),
          sv('path', { class: 'pitchhl', d: cur.d, fill: 'none', stroke: col, 'stroke-opacity': 0.55, 'stroke-width': 12 * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'pointer-events': 'none' }));
      }
      if (l.points.length >= 2) {
        const d = pathOf(r);
        g.append(
          sv('path', { class: 'hit', 'data-route': r.id, d, 'stroke-width': 16 * k, 'stroke-linecap': 'round' }),
          sv('path', { d, fill: 'none', stroke: '#fff', 'stroke-width': wh * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' }));
        // longueurs sans morceau (plus de longueurs que de relais, ou l'inverse) : le tracé garde la couleur de la voie
        const covered = pieces.length && pieces.length === belayEnds(l).length;
        g.append(sv('path', { 'data-line': r.id, d, fill: 'none', stroke: covered ? 'none' : col, 'stroke-width': w * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'stroke-dasharray': dashed }));
        for (const x of pieces) {
          g.append(sv('path', { class: 'pitchseg', d: x.d, fill: 'none', stroke: x.color || col, 'stroke-width': w * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'stroke-dasharray': dashed, 'pointer-events': 'none' }));
        }
      }
      // relais : symbole du type (mêmes dessins que la page web et le PDF), dernier point compris ;
      // taille proportionnelle à celle des pastilles. Le relais final prend line.top, à défaut le
      // type d'un relais écrit sur ce point, à défaut le type par défaut du thème.
      const rel = relayTypes(l);
      const bsz = BELAY_SIZE * k * badgeScale();
      for (const [i, t] of rel) {
        const p = l.points[i]; if (!p) continue;
        g.append(belaySymbol(t || S.belayDefault, p[0] * S.W - bsz / 2, p[1] * S.H - bsz / 2, bsz));
      }
      // pastille numérotée
      const bsc = badgeScale();
      const bp = badgeAt.get(r.id), bx = bp.x, by = bp.y, br = 11 * k * bsc, bwf = badgeWide(r);
      // trait de rappel vers le pied : sous toutes les pastilles (celles des autres voies comprises)
      if (bp.moved) leaders.push(sv('g', { opacity: g.getAttribute('opacity') },
        sv('line', { x1: bp.x0, y1: bp.y0, x2: bx, y2: by, stroke: '#fff', 'stroke-width': 3.2 * k, 'stroke-opacity': 0.85, 'stroke-linecap': 'round', 'pointer-events': 'none' }),
        sv('line', { x1: bp.x0, y1: bp.y0, x2: bx, y2: by, stroke: col, 'stroke-width': 1.4 * k, 'stroke-linecap': 'round', 'pointer-events': 'none' }),
        sv('circle', { cx: bp.x0, cy: bp.y0, r: 2.4 * k, fill: col, stroke: '#fff', 'stroke-width': 1.2 * k, 'pointer-events': 'none' })));
      g.append(sv('g', { class: 'badge', 'data-badge': r.id },
        bwf > 1 ? sv('rect', { x: bx - br * bwf, y: by - br, width: 2 * br * bwf, height: 2 * br, rx: br * 0.9, fill: col, stroke: '#fff', 'stroke-width': 2 * k })
          : sv('circle', { cx: bx, cy: by, r: br, fill: col, stroke: '#fff', 'stroke-width': 2 * k }),
        sv('text', { x: bx, y: by, fill: r.text || unknownBand().text, 'font-size': (bwf > 1 ? 10.5 : 12) * k * bsc }, String(r.num))));
      // voie concernée par une interdiction : petit sens interdit accolé à la pastille (à droite, ou à gauche près du bord)
      if (warned(r)) {
        const wr = br * 0.84, bh = br * bwf, wx = bx + bh + wr + 2 * k > S.W ? bx - bh - wr - 2 * k : bx + bh + wr + 2 * k;
        g.append(sv('g', { class: 'wmark', 'data-wmark': r.id, 'pointer-events': 'none' },
          sv('circle', { cx: wx, cy: by, r: wr, fill: WARN_COLOR, stroke: '#fff', 'stroke-width': 1.5 * k }),
          sv('rect', { x: wx - wr * 0.62, y: by - wr * 0.2, width: wr * 1.24, height: wr * 0.4, rx: wr * 0.08, fill: '#fff' })));
      }
      // cotation écrite sur le tracé : Kalam gras, couleur de la voie, halo blanc (comme la page web)
      const gp = gradePosOf(r);
      if (gp) {
        const fs = Math.max(0.0175 * S.W * effScale(photo(), 'grade'), 11 * k);
        tags.push(sv('g', { class: 'gtag', 'data-gtag': r.id, opacity: dim ? 0.4 : 1 },
          sv('text', {
            x: gp[0] * S.W, y: gp[1] * S.H, fill: col, stroke: '#fff', 'stroke-width': 0.22 * fs,
            'stroke-linejoin': 'round', 'paint-order': 'stroke fill', 'font-size': fs,
          }, effGrade(r) || '?')));
      }
      // étiquettes « L1 », « L2 »… de la voie choisie (grande voie), à côté du milieu de chaque morceau
      if (pg) {
        const fs = Math.max(0.014 * S.W * effScale(photo(), 'grade'), 10 * k);
        for (const x of pg) {
          if (!x || x.common) continue;
          tags.push(sv('g', { class: 'ptag' + (x.pid === S.pitchSel ? ' sel' : ''), 'data-ptag': x.pid },
            sv('text', { x: x.mid[0] + fs * 0.9, y: x.mid[1], fill: '#111', stroke: '#fff', 'stroke-width': 0.2 * fs, 'stroke-linejoin': 'round', 'paint-order': 'stroke fill', 'font-size': x.pid === S.pitchSel ? fs * 1.25 : fs, 'font-weight': 700, 'pointer-events': 'none' }, 'L' + x.n)));
        }
      }
      // nom écrit le long du tracé : textPath sur la ligne de base calculée par le serveur (même chemin que le PDF et la page web :
      // écart borné dans les coudes, lissé, bouts prolongés ; geom.OffsetAlongOpts)
      const ng = l.name && layout.get(String(r.id));
      if (ng && ng.name_path && r.name) {
        const fs = Math.max(0.0175 * S.W * (ng.name_scale || 1), 11 * k), pid = 'ename-' + r.id;
        tags.push(sv('g', { class: 'ntag', 'data-ntag': r.id, opacity: dim ? 0.4 : 1 },
          sv('path', { id: pid, d: ng.name_path, fill: 'none', stroke: 'none' }),
          sv('text', {
            fill: col, stroke: '#fff', 'stroke-width': 0.22 * fs, 'stroke-linejoin': 'round', 'paint-order': 'stroke fill', 'font-size': fs,
          }, sv('textPath', { href: '#' + pid, startOffset: '50%', 'text-anchor': 'middle' }, r.name))));
      }
      if (isSel) {
        l.points.forEach((p, i) => {
          const cx = p[0] * S.W, cy = p[1] * S.H;
          const active = selSet.has(i), hov = i === S.hoverPt, bel = rel.has(i);
          const nt = nodeType(l, i);
          if (COARSE() && !previewing) g.append(sv('circle', { class: 'pt', 'data-pt': i, cx, cy, r: 22 * k, fill: 'transparent', stroke: 'none' })); // cible large pour le doigt
          if (previewing) { // aperçu en cours : l'ancien tracé garde de petits points atténués, non saisissables
            g.append(sv('circle', { cx, cy, r: 3.4 * k, fill: '#fff', 'fill-opacity': 0.75, stroke: '#111', 'stroke-opacity': 0.55, 'stroke-width': k, 'pointer-events': 'none' }));
            return;
          }
          // nœud partagé avec une autre voie : anneau en pointillé sous le marqueur
          if (others && others.has(ptKey(p))) g.append(sv('circle', { cx, cy, r: 12.5 * k, fill: 'none', stroke: '#fff', 'stroke-width': 1.8 * k, 'stroke-dasharray': `${3 * k} ${2.5 * k}`, 'stroke-opacity': 0.95, 'pointer-events': 'none' }),
            sv('circle', { cx, cy, r: 12.5 * k, fill: 'none', stroke: '#111', 'stroke-width': 0.8 * k, 'stroke-dasharray': `${3 * k} ${2.5 * k}`, 'stroke-opacity': 0.55, 'pointer-events': 'none' }));
          if (bel) {
            // relais : la poignée entoure le symbole (anneau de la voie quand le point est actif ou survolé) ;
            // un nœud non auto y ajoute une petite marque de type, en haut à droite du symbole
            g.append(sv('circle', { class: 'pt', 'data-pt': i, cx, cy, r: bsz / 2 + 3 * k, fill: 'transparent', stroke: active ? col : hov ? '#fff' : 'none', 'stroke-width': 2.5 * k }));
            if (nt !== 'auto') g.append(...nodeShape(nt, cx + bsz / 2, cy - bsz / 2, 4.5 * k, { fill: '#fff', stroke: '#111', 'stroke-width': 1.6 * k, 'pointer-events': 'none' }, active ? col : '#111'));
            return;
          }
          const rr = (active || hov ? 8 : 6) * k;
          g.append(...nodeShape(nt, cx, cy, rr, { class: 'pt', 'data-pt': i, fill: active ? col : '#fff', stroke: active ? '#fff' : col, 'stroke-width': 2.5 * k }, active ? '#fff' : col));
        });
        // poignées du nœud sélectionné : couche tout au-dessus (même des cotations), prise prioritaire, taille constante à l'écran
        if (!previewing && l.points.length >= 2 && S.selPt != null && l.points[S.selPt]) top.push(...handleMarks(r, S.selPt, k));
        if (previewing) top.push(...previewMarks(tool, col, w, k));
        // outil Tracer : trait provisoire du dernier point jusqu'au pointeur (ou au nœud visé par l'aimant) ;
        // près du tracé existant, un anneau annonce qu'un clic y insérera un point
        if (S.mode === 'draw' && !previewing && l.points.length >= 1 && S.ptr && !S.dragHandle) {
          if (S.insHover) {
            const x = S.insHover[0] * S.W, y = S.insHover[1] * S.H;
            top.push(sv('circle', { cx: x, cy: y, r: 9 * k, fill: 'none', stroke: '#fff', 'stroke-width': 4 * k, 'pointer-events': 'none' }),
              sv('circle', { cx: x, cy: y, r: 9 * k, fill: 'none', stroke: col, 'stroke-width': 2 * k, 'pointer-events': 'none' }));
          } else if (S.ptr[0] >= 0 && S.ptr[0] <= 1 && S.ptr[1] >= 0 && S.ptr[1] <= 1) {
            const lp2 = l.points[l.points.length - 1], tg = S.magnet ? S.magnet.pos : S.ptr;
            const a = { x1: lp2[0] * S.W, y1: lp2[1] * S.H, x2: tg[0] * S.W, y2: tg[1] * S.H, 'stroke-linecap': 'round', 'pointer-events': 'none' };
            top.push(sv('line', { ...a, stroke: '#fff', 'stroke-width': (w + 3) * k, 'stroke-opacity': 0.8 }),
              sv('line', { ...a, stroke: col, 'stroke-width': w * k, 'stroke-dasharray': `${7 * k} ${6 * k}` }));
          }
        }
      }
      out.push(g);
    }
    if (S.magnet) top.push(...magnetMarks(S.magnet, k));
    el.ov.replaceChildren(...leaders, ...out, ...tags, ...top, ...calibMarkers(k));
  }

  // aperçu d'un outil (Simplifier, Départ commun) : nouveau tracé plein par-dessus l'ancien atténué, et ses points
  function previewMarks(tool, col, w, k) {
    const pv = tool.preview, out = [];
    if (!pv || !pv.segs || !pv.segs.length) return out;
    const d = segsD(pv.segs);
    out.push(sv('path', { d, fill: 'none', stroke: '#fff', 'stroke-width': (w + 3) * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'pointer-events': 'none' }),
      sv('path', { d, fill: 'none', stroke: col, 'stroke-width': w * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'pointer-events': 'none' }));
    pv.points.forEach((p, i) => {
      const nd = (pv.nodes || []).find(x => x.at === i);
      out.push(...nodeShape(nd ? nd.type : 'auto', p[0] * S.W, p[1] * S.H, 6.5 * k, { fill: '#fff', stroke: col, 'stroke-width': 2.6 * k, 'pointer-events': 'none' }, col));
    });
    if (pv.joint != null && pv.points[pv.joint]) {
      const p = pv.points[pv.joint];
      out.push(sv('circle', { cx: p[0] * S.W, cy: p[1] * S.H, r: 13 * k, fill: 'none', stroke: '#fff', 'stroke-width': 3.4 * k, 'pointer-events': 'none' }),
        sv('circle', { cx: p[0] * S.W, cy: p[1] * S.H, r: 13 * k, fill: 'none', stroke: '#e8590c', 'stroke-width': 2 * k, 'pointer-events': 'none' }));
    }
    return out;
  }
  // aimant : anneau sur le nœud visé et numéro de la ou des voies qui le portent
  function magnetMarks(m, k) {
    const x = m.pos[0] * S.W, y = m.pos[1] * S.H, label = (m.nums.length > 1 ? 'voies ' : 'voie ') + m.nums.join(', ');
    return [
      sv('circle', { cx: x, cy: y, r: 11 * k, fill: 'none', stroke: '#111', 'stroke-width': 5 * k, 'stroke-opacity': 0.7, 'pointer-events': 'none' }),
      sv('circle', { cx: x, cy: y, r: 11 * k, fill: 'none', stroke: '#ffd43b', 'stroke-width': 3 * k, 'pointer-events': 'none' }),
      sv('text', { class: 'magnetlabel', x: x + 16 * k, y: y - 16 * k, fill: '#fff', stroke: '#111', 'stroke-width': 3.4 * k, 'stroke-linejoin': 'round', 'paint-order': 'stroke', 'font-size': 13 * k, 'text-anchor': 'start', 'pointer-events': 'none' }, label),
    ];
  }

  // ----- nœuds partagés entre voies de la même photo, aimant -----
  const ptKey = p => p[0] + ',' + p[1]; // positions à 4 décimales : l'égalité de texte est l'égalité des nœuds
  // nœuds des autres voies de la photo : position -> [{ r, j }]
  function otherPoints(selId) {
    const m = new Map();
    for (const r2 of S.routes) {
      if (r2.id === selId || !r2.line || r2.line.photo !== S.photoId) continue;
      r2.line.points.forEach((q, j) => { const key = ptKey(q), a = m.get(key); if (a) a.push({ r: r2, j }); else m.set(key, [{ r: r2, j }]); });
    }
    return m;
  }
  // indication « partagé avec … » et bouton « Déplacer ensemble » : visibles si un nœud sélectionné est confondu avec un nœud d'une autre voie
  function syncShared() {
    const r = selRoute(), l = r && r.line, nums = [];
    if (l && l.photo === S.photoId && S.selPts.length && photo() && !S.hideLines && !S.tool) {
      const others = otherPoints(r.id), seen = new Set();
      for (const i of S.selPts) for (const o of others.get(ptKey(l.points[i] || [])) || []) if (!seen.has(o.r.id)) { seen.add(o.r.id); nums.push(o.r.num); }
    }
    el.sharedGrp.hidden = !nums.length;
    if (!nums.length) return;
    const txt = (S.selPts.length > 1 ? 'Partagés avec ' : 'Partagé avec ') + nums.join(', ');
    el.sharedTxt.textContent = txt; el.sharedTxt.title = txt;
    el.togetherBtn.setAttribute('aria-pressed', String(S.moveTogether));
  }
  function toggleTogether() { S.moveTogether = !S.moveTogether; syncShared(); toast(S.moveTogether ? 'Déplacer ensemble : actif' : 'Déplacer ensemble : cette voie seulement'); }
  function toggleMagnet() {
    S.magnetOn = !S.magnetOn; S.magnet = null;
    try { localStorage.setItem('topo.edit.magnet', S.magnetOn ? '1' : '0'); } catch (e) { /* ignoré */ }
    renderSvg(); toast(S.magnetOn ? 'Aimant actif' : 'Aimant désactivé');
  }
  const MAGNET_PX = 10; // portée de l'aimant, en pixels d'écran
  const magnetActive = () => S.magnetOn && !S.noMagnet;
  // nœud d'une AUTRE voie de la photo le plus proche de pos (normalisé) à moins de MAGNET_PX pixels d'écran :
  // { pos, nums (voies portant un nœud à cette position), key } ou null. skip : Set de « idVoie:indice » à ignorer.
  function magnetFind(pos, skip) {
    const r = selRoute(); if (!r) return null;
    let best = null, bd = MAGNET_PX / S.view.s;
    for (const r2 of S.routes) {
      if (r2.id === r.id || !r2.line || r2.line.photo !== S.photoId) continue;
      r2.line.points.forEach((q, j) => {
        if (skip && skip.has(r2.id + ':' + j)) return;
        const d = Math.hypot((q[0] - pos[0]) * S.W, (q[1] - pos[1]) * S.H);
        if (d <= bd) { bd = d; best = q; }
      });
    }
    if (!best) return null;
    const nums = [];
    for (const o of otherPoints(r.id).get(ptKey(best)) || []) if (!nums.includes(o.r.num) && !(skip && skip.has(o.r.id + ':' + o.j))) nums.push(o.r.num);
    return { pos: best.slice(), nums, key: ptKey(best) };
  }

  // ----- liste & formulaire -----
  // voie concernée par une interdiction : la sienne, celle du secteur ou celle du site
  function warned(r) { return !!((r.warning || '').trim() || (S.warning || '').trim() || (S.siteWarning || '').trim()); }
  function lineTag(r) {
    if (!r.line || r.line.points.length < 2) return h('span', { class: 'tag noline', title: r.line ? 'tracé incomplet (< 2 points)' : 'pas de tracé' }, r.line ? '1 pt' : '∅ pas de tracé');
    if (r.line.photo !== S.photoId) {
      const i = S.photos.findIndex(p => p.id === r.line.photo);
      return h('span', { class: 'tag', title: 'tracée sur une autre photo' }, 'photo ' + (i + 1));
    }
    return null;
  }
  // filtre de la liste : numéro, nom ou cotation, sans tenir compte de la casse ni des accents
  const fold = x => String(x == null ? '' : x).normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase();
  function visibleRoutes() {
    const q = fold(S.filter.trim());
    return q ? S.routes.filter(r => fold(r.num).includes(q) || fold(r.name).includes(q) || fold(effGrade(r)).includes(q)) : S.routes;
  }
  function renderList() {
    const vis = visibleRoutes(), q = S.filter.trim();
    const canSort = !q && S.routes.length > 1;
    el.list.replaceChildren(...vis.map(r => h('li', {
      class: r.id === S.sel ? 'sel' : '', role: 'option', tabindex: 0, 'aria-selected': String(r.id === S.sel), 'data-id': r.id, title: r.description || '',
      onclick: () => selectRoute(r.id),
      onkeydown: ev => { if (ev.key === 'Enter' || ev.key === ' ') { ev.preventDefault(); ev.stopPropagation(); selectRoute(r.id); } },
    },
      canSort ? sortHandle('la voie ' + (r.num || r.name || '')) : null,
      h('span', { class: 'pill', style: { background: r.color, color: r.text } }, r.num),
      h('span', { class: 'nm' }, r.name || '(sans nom)'),
      warned(r) ? warnSign() : null,
      lineTag(r),
      r.status === 'project' ? h('span', { class: 'tag', title: 'projet' }, 'projet') : null,
      r.status === 'closed' ? h('span', { class: 'tag', title: 'fermée' }, 'fermée') : null,
      h('span', { class: 'gr' }, effGrade(r) || ''))));
    el.listDnD = canSort;
    el.count.hidden = !q;
    el.count.textContent = `${vis.length} voie${vis.length > 1 ? 's' : ''} sur ${S.routes.length}`;
    el.listEmpty.hidden = vis.length > 0;
    el.listEmpty.textContent = S.routes.length ? `Aucune voie ne correspond à « ${q} ».` : 'Ce secteur n\'a pas encore de voie : « + Voie » pour en ajouter une.';
    syncRoutesView();
  }
  // liste ou fiche : une voie sélectionnée remplace la liste par sa fiche (« ← Toutes les voies » pour revenir)
  function syncRoutesView() {
    const r = selRoute();
    el.listView.hidden = !!r; el.detailView.hidden = !r;
    if (!r) return;
    el.dPill.textContent = r.num; el.dPill.style.background = r.color; el.dPill.style.color = r.text;
    el.dName.textContent = r.name || '(sans nom)';
  }

  async function fetchGrade(g) {
    if (grades.has(g) && grades.get(g).rank !== undefined) return grades.get(g);
    const info = await api('/api/grade?g=' + encodeURIComponent(g));
    grades.set(g, info);
    return info;
  }
  function applyGrade(r) {
    const eg = effGrade(r);
    const g = eg ? grades.get(eg) : (!(r.pitches || []).length ? Object.assign({ band: '?' }, unknownBand()) : null);
    if (g) { r.band = g.band; r.color = g.color; r.text = g.text; }
  }

  // fiche courte : numéro, nom, cotation, ouvreurs, description (et l'interdiction si elle est remplie) ;
  // le reste est rangé sous « Plus d'options » (replié, état mémorisé) et « Outils avancés »
  function renderForm() {
    const r = selRoute();
    syncRoutesView();
    // défilement de l'onglet : en haut pour une nouvelle fiche, à sa place en revenant à la liste
    const panel = el.tabPanel.routes;
    if (r && S.shownSel == null) S.listScroll = panel.scrollTop;
    if (r && S.shownSel !== S.sel) panel.scrollTop = 0;
    if (!r && S.shownSel != null) panel.scrollTop = S.listScroll || 0;
    S.shownSel = r ? S.sel : null;
    if (!r) { el.form.replaceChildren(); return; }
    const bind = (prop, conv) => ev => field(() => { r[prop] = conv ? conv(ev.target.value) : ev.target.value; });
    let numBefore = r.num;
    const gbadge = h('span', { class: 'gradebadge', style: { background: r.color } });
    const gradeErr = h('p', { class: 'fielderr', id: 'f-grade-err', role: 'alert', hidden: true });
    const gradeIn = h('input', {
      type: 'text', value: r.grade, id: 'f-grade', 'aria-describedby': 'f-grade-err', autocomplete: 'off', oninput: async ev => {
        field(() => { r.grade = ev.target.value.trim(); applyGrade(r); gbadge.style.background = r.color; });
        const asked = r.grade;
        try {
          const g = await fetchGrade(asked);
          if (r.grade !== asked) return; // saisie plus récente
          applyGrade(r); gbadge.style.background = g.color; renderList(); renderSvg();
          showGradeState(); updateStatus();
        } catch (e) { /* ignoré */ }
      },
    });
    // cotation illisible : dite près du champ, et non enregistrée tant qu'elle ne l'est pas
    function showGradeState() {
      const bad = gradeState(r.grade) === 'bad';
      gradeIn.classList.toggle('bad', bad);
      gradeErr.hidden = !bad;
      gradeErr.textContent = bad ? 'Cotation illisible : « ' + r.grade + ' » n\'est pas reconnue. Elle ne sera pas enregistrée tant qu\'elle n\'est pas corrigée.' : '';
    }
    showGradeState();
    const warnField = () => [
      h('label', { class: 'warnfield' }, 'Interdiction / avertissement', h('input', { type: 'text', id: 'f-warning', maxlength: WARN_MAX, value: r.warning || '', placeholder: WARN_EXAMPLE, 'aria-describedby': 'f-warning-note', oninput: bind('warning') })),
      h('p', { class: 'note', id: 'f-warning-note' }, WARN_HELP + (S.warning || S.siteWarning ? ' Le secteur ou le site a déjà un avertissement : cette voie le porte aussi.' : '')),
    ];
    const hasWarn = !!(r.warning || '').trim();
    const ln = r.line, n = ln ? ln.points.length : 0;
    el.advBtn = kebab('Outils avancés', advItems, { text: 'Outils avancés ▾', cls: 'btn sm ib', id: 'f-adv', title: 'Nœuds, simplifier, départ commun, aimant, effacer le tracé…' });
    // le contenu du repliable n'est construit que lorsqu'on l'ouvre : rien de caché ne reste dans la page
    const moreBody = () => [
      h('div', { class: 'row2' },
        h('label', null, 'Statut', h('select', { id: 'f-status', onchange: bind('status') },
          [['', 'normale'], ['project', 'projet'], ['closed', 'fermée']].map(([v, t]) => h('option', { value: v, selected: v === (r.status || '') }, t)))),
        h('label', null, 'Longueur (m)', h('input', { type: 'number', id: 'f-length', min: 0, step: 1, value: r.length || '', oninput: bind('length', v => parseInt(v, 10) || 0) }))),
      ...(hasWarn ? [] : warnField()),
      r.line ? nameControls(r) : null,
      r.line ? (el.belayBox = h('div', { class: 'namebox belaybox', hidden: true })) : null,
      h('div', { class: 'actions' }, h('span', { class: 'kebabbox' }, el.advBtn))].filter(Boolean);
    const more = h('details', { class: 'more', id: 'f-more', open: S.more || null, ontoggle: ev => {
      S.more = ev.target.open; pref('more', S.more);
      if (S.more && ev.target.children.length < 2) { ev.target.append(...moreBody()); syncBelayBox(); }
    } }, h('summary', null, 'Plus d\'options'));
    if (S.more) more.append(...moreBody());
    const nameIn = h('input', { type: 'text', value: r.name, id: 'f-name', oninput: bind('name'), onkeydown: ev => {
      if (ev.key === 'Enter' && !r.line) { ev.preventDefault(); const b = $('#f-draw-route'); if (b) b.focus(); }
    } });
    el.form.replaceChildren(...[
      h('div', { class: 'row' },
        h('label', null, 'Numéro', h('input', { type: 'text', value: r.num, id: 'f-num', oninput: bind('num'),
          // numéro d'avant la saisie ; la renumérotation des voisines se décide à la validation (change), jamais à chaque frappe
          onfocus: () => { numBefore = r.num; }, onchange: () => { const b = numBefore; numBefore = r.num; numTyped(r, b); } })),
        h('label', null, 'Nom', nameIn)),
      h('div', { class: 'row2c' },
        h('label', null, 'Cotation', gbadge, gradeIn),
        h('label', null, 'Ouvreur(s)', h('input', { type: 'text', id: 'f-openers', value: r.openers.join(', '), placeholder: 'séparés par des virgules', oninput: bind('openers', v => v.split(',').map(x => x.trim()).filter(Boolean)) }))),
      gradeErr,
      el.calc = h('p', { class: 'note calc', id: 'f-calc', hidden: true }),
      h('label', null, 'Description', h('textarea', { rows: 2, id: 'f-desc', value: r.description, oninput: bind('description') })),
      ...(hasWarn ? warnField() : []),
      n < 2 ? h('div', { class: 'drawcall' }, h('button', { class: 'btn primary', id: 'f-draw-route', onclick: () => startDraw(r) }, n ? 'Continuer le tracé de cette voie' : 'Tracer cette voie'),
        h('span', { class: 'note' }, n ? 'Un seul point posé pour l\'instant.' : 'Cliquez ensuite sur la photo, du pied au sommet.')) : null,
      bigwall(r),
      more].filter(Boolean));
    syncBelayBox(); syncCalc();
  }
  // nom de la voie écrit le long du tracé : case, côté, position (name_at)
  function nameControls(r) {
    const l = r.line;
    const on = h('input', { type: 'checkbox', id: 'f-nameon', checked: !!l.name, onchange: ev => {
      field(() => { l.name = ev.target.checked; });
      side.disabled = at.disabled = size.disabled = sizeReset.disabled = !l.name;
    } });
    const side = h('select', { id: 'f-nameside', disabled: !l.name, onchange: ev => field(() => { l.name_side = ev.target.value === 'left' ? '' : ev.target.value; }) },
      [['left', 'à gauche du trait'], ['right', 'à droite du trait'], ['on', 'sur le trait']].map(([v, t]) => h('option', { value: v, selected: v === (l.name_side || 'left') }, t)));
    const at = h('input', { type: 'range', id: 'f-nameat', min: 0.05, max: 0.95, step: 0.01, value: l.name_at || 0.62, disabled: !l.name,
      oninput: ev => field(() => { l.name_at = r4(+ev.target.value); }) });
    // taille du nom : facteur propre à la voie (1 = pas de réglage), multiplié par thème et photo
    const sizeVal = h('span', { class: 'val' }, '×' + (l.name_size || 1).toFixed(2));
    const size = h('input', { type: 'range', id: 'f-namesize', min: 0.3, max: 3, step: 0.05, value: l.name_size || 1, disabled: !l.name,
      'aria-label': 'Taille du nom',
      oninput: ev => field(() => { const v = r2(+ev.target.value); l.name_size = v === 1 ? null : v; sizeVal.textContent = '×' + v.toFixed(2); sizeReset.disabled = !l.name || !l.name_size; }) });
    const sizeReset = h('button', { class: 'btn sm', id: 'f-namesizer', title: 'Revenir à 1', disabled: !l.name || !l.name_size, onclick: () => {
      pushHistory(); S.typing = false; l.name_size = null; size.value = 1; sizeVal.textContent = '×1.00'; sizeReset.disabled = true; renderSvg(); updateStatus();
    } }, '⟲');
    return h('div', { class: 'namebox' },
      h('label', { class: 'inline' }, on, 'Nom le long du tracé'),
      h('div', { class: 'row2' },
        h('label', null, 'Côté', side),
        h('label', null, 'Position (glisser le nom aussi)', at)),
      h('label', null, 'Taille du nom ', sizeVal, h('span', { class: 'rangerow' }, size, sizeReset)));
  }
  // ----- départ commun (line.from) -----
  // Le tracé propre d'une voie commence au relais k d'une autre voie (line.from = { route, belay, rid }) : son premier
  // point coïncide avec ce relais ; son chemin effectif est celui de la référence jusqu'au relais, puis le tracé propre.
  // `rid` (identifiant interne de la référence, jamais écrit) fait suivre un changement de numéro ; le serveur l'ignore.
  const routeByNum = n => S.routes.find(r => String(r.num) === String(n)) || null;
  function fromRef(r) {
    const f = r.line && r.line.from;
    if (!f) return null;
    const ref = f.rid != null ? route(f.rid) : routeByNum(f.route);
    return ref && ref !== r && ref.line && ref.line.photo === r.line.photo ? { ref, k: f.belay } : null;
  }
  // tracé effectif { points, ends } (ends : relais triés, sommet en dernier) ; null si le départ commun est inutilisable
  function effLine(r, depth = 0) {
    const l = r.line;
    if (!l || l.points.length < 2 || depth > 8) return null;
    if (!l.from) return { points: l.points, ends: belayEnds(l) };
    const fr = fromRef(r), re = fr && effLine(fr.ref, depth + 1);
    if (!re || !(fr.k >= 1 && fr.k <= re.ends.length - 1)) return null;
    const idx = re.ends[fr.k - 1];
    return { points: re.points.slice(0, idx).concat(l.points), ends: re.ends.slice(0, fr.k).concat(belayEnds(l).map(e => e + idx)) };
  }
  // rang (k) du relais de départ commun si utilisable, sinon 0 : nombre de longueurs que la voie partage avec sa référence
  const fromOff = r => (r.line && r.line.from && fromRef(r) && effLine(r) ? r.line.from.belay : 0);
  // longueurs attendues : celles du tracé effectif (une par relais, sommet compris)
  const nPitches = r => (r.line ? fromOff(r) + belayEnds(r.line).length : 0);
  function fromPoint(r) {
    const fr = fromRef(r), re = fr && effLine(fr.ref);
    return re && fr.k >= 1 && fr.k <= re.ends.length - 1 ? re.points[re.ends[fr.k - 1]] : null;
  }
  // suit les numéros et colle le premier point propre sur le relais de la référence (le serveur fait de même à l'enregistrement)
  function syncFrom() {
    Renum.followFrom(S.routes); // numéros suivis, référence supprimée : détachée
    for (let pass = 0; pass < 3; pass++) {
      for (const r of S.routes) {
        if (!r.line || !r.line.from || !r.line.points.length) continue;
        const p = fromPoint(r), q = r.line.points[0];
        if (p && (q[0] !== p[0] || q[1] !== p[1])) r.line.points[0] = [p[0], p[1]];
      }
    }
  }
  // la voie `o` dépend-elle de `r` (directement ou par une chaîne) ? Refusé pour éviter les cycles.
  function dependsOn(o, r, depth = 0) {
    const fr = depth < 9 && fromRef(o);
    return !!fr && (fr.ref === r || dependsOn(fr.ref, r, depth + 1));
  }
  // choix possibles : relais intermédiaires des autres voies tracées sur la photo (ceux déjà communs se trouvent chez la racine)
  function fromOptions(r) {
    const out = [];
    for (const o of S.routes) {
      if (o === r || !o.line || o.line.photo !== S.photoId || o.line.points.length < 2 || dependsOn(o, r)) continue;
      const e = effLine(o);
      if (!e) continue;
      for (let k = fromOff(o) + 1; k <= e.ends.length - 1; k++) out.push({ value: o.id + '|' + k, label: `relais ${k} de la voie ${o.num}` });
    }
    return out;
  }
  // choisit (ou retire, val vide) le départ commun de la voie choisie
  function chooseFrom(r, val) {
    pushHistory(); S.typing = false;
    if (!val) {
      if (r.line) r.line.from = null;
      renderForm(); renderSvg(); renderList(); updateStatus();
      return toast('Départ commun retiré : le tracé part de son premier point');
    }
    const [rid, k] = val.split('|'), ref = route(+rid);
    if (!ref) return;
    if (!r.line) r.line = { photo: S.photoId, points: [], belays: [], nodes: [], top: '', label: null, grade_pos: null };
    const l = r.line;
    l.from = { route: ref.num, belay: +k, rid: ref.id };
    const p = fromPoint(r);
    if (!p) { l.from = null; return toast('Ce relais n\'existe pas', 'warn'); }
    let dropped = 0;
    if (!l.points.length) l.points.push([p[0], p[1]]);
    else {
      // le point propre le plus proche du relais, s'il en est tout près, marque la fin de la partie commune : ce qui précède est retiré
      let j = -1, best = 0.04 * S.W;
      l.points.forEach((q, i) => { const d = Math.hypot((q[0] - p[0]) * S.W, (q[1] - p[1]) * S.H); if (d < best) { best = d; j = i; } });
      if (j > 0) {
        dropped = j;
        l.points.splice(0, j);
        l.belays = (l.belays || []).filter(b => b.at > j).map(b => ({ ...b, at: b.at - j }));
        l.nodes = (l.nodes || []).filter(n => n.at >= j).map(n => (n.at === j ? { ...n, at: 0, type: 'corner', in: null } : { ...n, at: n.at - j })); // le nouveau premier point n'a plus de poignée d'entrée
        S.selPt = null; S.selPts = [];
      }
      l.points[0] = [p[0], p[1]];
    }
    renderForm(); renderSvg(); renderList(); updateStatus();
    toast(`Départ commun : relais ${k} de la voie ${ref.num}` + (dropped ? ` (${dropped} point${dropped > 1 ? 's' : ''} de la partie commune retiré${dropped > 1 ? 's' : ''})` : ''));
  }
  // chemin dessiné de la voie `r` du pied jusqu'à son relais effectif k : segments de la référence (récursif), null si inconnu
  function commonSegs(r, k, depth = 0) {
    if (depth > 8 || !r.line) return null;
    const f = r.line.from, off = f ? fromOff(r) : 0;
    if (f && !off) return null;
    if (f && k <= off) return commonSegs(fromRef(r).ref, k, depth + 1);
    const own = freshSegs(r), at = belayEnds(r.line)[k - off - 1];
    if (!own || at == null || !own.every(q => q.to !== undefined)) return null;
    const pre = off ? commonSegs(fromRef(r).ref, off, depth + 1) : [];
    return pre ? pre.concat(own.filter(q => q.to <= at)) : null;
  }

  // ----- grande voie : l'« échelle » des longueurs -----
  // La longueur i s'étend du relais i-1 (ou du pied) au relais i (le dernier relais est le sommet) : le lien avec le tracé
  // est implicite, par l'ordre (relais triés par position le long du tracé). Même règle que model.Line.PitchEnds.
  function belayEnds(l) {
    if (!l || l.points.length < 2) return [];
    const last = l.points.length - 1, seen = new Set(), ends = [];
    for (const b of l.belays || []) if (b.at > 0 && b.at < last && !seen.has(b.at)) { seen.add(b.at); ends.push(b.at); }
    return ends.sort((a, b) => a - b).concat(last);
  }
  const pitchFilled = pi => !!(pi.length || pi.bolts || (pi.name || '').trim() || (pi.description || '').trim());
  const newPitch = (grade, c) => ({ pid: uid++, grade, length: 0, bolts: 0, name: '', description: '', band: c && c.band, color: c && c.color, text: c && c.text });
  function ensureGrade(pi) {
    if (!pi.grade) return;
    fetchGrade(pi.grade).then(info => {
      Object.assign(pi, { band: info.band, color: info.color, text: info.text });
      const b = el.form.querySelector('.bwcard[data-pid="' + pi.pid + '"] .gradebadge'); if (b) b.style.background = info.color;
      renderSvg(); syncCalc();
    }).catch(() => { /* ignoré */ });
  }
  // valeurs calculées : cotation maximale des longueurs, somme des mètres (jamais écrites sans « Utiliser »)
  function calcOf(r) {
    const list = r.pitches || [];
    let best = null;
    for (const pi of list) {
      const c = grades.get(pi.grade);
      if (c && c.rank !== undefined && c.rank >= 0 && (!best || c.rank > best.rank)) best = { grade: pi.grade, rank: c.rank };
    }
    return { grade: best ? best.grade : '', length: list.reduce((a, p) => a + (p.length || 0), 0), unknown: list.filter(pi => pi.grade && (grades.get(pi.grade) || {}).rank === undefined) };
  }
  // cotation effective : celle de la voie, à défaut le maximum des longueurs (jamais écrite sans « Utiliser »)
  function effGrade(r) { return r.grade || (r.pitches && r.pitches.length ? calcOf(r).grade : ''); }
  // la couleur d'une grande voie sans cotation propre suit ses longueurs : rafraîchit liste et photo si elle change
  function syncEffColor(r) {
    if (r.grade) return;
    const old = r.color;
    applyGrade(r);
    if (r.color !== old) { renderList(); renderSvg(); }
  }
  function syncCalc() {
    const box = el.calc, r = selRoute();
    if (!box || !box.isConnected || !r) return;
    const list = r.pitches || [];
    const cc = calcOf(r);
    syncEffColor(r);
    if (cc.unknown.length) { // rangs pas encore connus : on les demande, puis on recalcule
      Promise.all(cc.unknown.map(pi => fetchGrade(pi.grade).catch(() => null))).then(() => { if (selRoute() === r && !calcOf(r).unknown.some(pi => grades.get(pi.grade) === undefined)) syncCalc(); });
    }
    const parts = [];
    if (list.length >= 2 && cc.grade && cc.grade !== r.grade) parts.push(h('span', { class: 'calcitem' }, `${cc.grade} (max des longueurs)`,
      h('button', { class: 'btn sm', id: 'f-use-grade', type: 'button', onclick: () => useCalc(r, 'grade') }, 'Utiliser')));
    if (list.length >= 2 && cc.length > 0 && cc.length !== (r.length || 0)) parts.push(h('span', { class: 'calcitem' }, `Σ ${cc.length} m`,
      h('button', { class: 'btn sm', id: 'f-use-length', type: 'button', onclick: () => useCalc(r, 'length') }, 'Utiliser')));
    box.replaceChildren(...parts);
    box.hidden = !parts.length;
  }
  function useCalc(r, what) {
    const cc = calcOf(r);
    pushHistory(); S.typing = false;
    if (what === 'grade' && cc.grade) {
      r.grade = cc.grade; applyGrade(r);
      const g = $('#f-grade'); if (g) g.value = r.grade;
      fetchGrade(r.grade).then(() => { applyGrade(r); renderList(); renderSvg(); renderForm(); }).catch(() => { /* ignoré */ });
    }
    if (what === 'length') { r.length = cc.length; const f = $('#f-length'); if (f) f.value = r.length; }
    renderList(); renderSvg(); updateStatus(); syncCalc();
  }
  function bigwallSummary(r) {
    const list = r.pitches || [], n = nPitches(r);
    return list.length ? `Grande voie · ${list.length} longueur${list.length > 1 ? 's' : ''}` + (r.line && n !== list.length ? ' ⚠' : '') : 'Grande voie';
  }
  function pitchBanner(r) {
    const list = r.pitches || [], l = r.line, n = nPitches(r);
    if (!l || n === 0 || list.length === n || (!list.length && n < 2)) return null;
    const few = list.length < n, d = Math.abs(n - list.length);
    return h('div', { class: 'bwbanner', role: 'status', id: 'f-bw-banner' },
      h('p', null, `${list.length} longueur${list.length > 1 ? 's' : ''} pour ${n} relais sur le tracé (sommet compris) : il faut une longueur par relais.`),
      h('button', { class: 'btn sm', id: 'f-bw-fix', type: 'button', onclick: () => few ? addMissingPitches(r) : removeExtraPitches(r) },
        few ? 'Ajouter les longueurs manquantes' : 'Retirer les longueurs en trop'),
      h('span', { class: 'note' }, few ? `Ajoute ${d} longueur${d > 1 ? 's' : ''} en haut, ou placez les relais avec l'outil Relais.` : `Retire ${d} longueur${d > 1 ? 's' : ''} en haut, ou ajoutez des relais au tracé.`));
  }
  // « Départ commun » : la voie part du relais k d'une autre voie tracée sur la même photo
  function fromBox(r) {
    const opts = fromOptions(r), f = r.line && r.line.from, fr = f && fromRef(r), ok = !!(fr && effLine(r));
    const cur = f ? (fr ? fr.ref.id : (f.rid != null ? f.rid : '?')) + '|' + f.belay : '';
    if (f && !opts.some(o => o.value === cur)) opts.unshift({ value: cur, label: `relais ${f.belay} de la voie ${f.route}` });
    if (!f && !opts.length) return null; // rien à proposer sur cette photo
    const sel = h('select', { id: 'f-from', 'aria-label': 'Départ commun', onchange: ev => chooseFrom(r, ev.target.value) },
      h('option', { value: '' }, 'Aucun'), opts.map(o => h('option', { value: o.value }, o.label)));
    sel.value = cur;
    return h('div', { class: 'frombox' + (f && !ok ? ' bad' : '') },
      h('label', null, 'Départ commun', sel),
      f && !ok ? h('p', { class: 'note warn', id: 'f-from-bad' }, 'La voie de référence ou son relais n\'existe plus : le tracé n\'est pas raccordé.')
        : f ? h('p', { class: 'note', id: 'f-from-note' }, `Le tracé propre part du relais ${f.belay} de la voie ${fr.ref.num} ; la partie commune est dessinée par cette voie (pointillé sur la photo). Décrivez toutes les longueurs, la commune comprise.`)
          : h('p', { class: 'note' }, 'Plusieurs voies qui partent du même relais : choisissez-le ici plutôt que de retracer la longueur commune.'));
  }
  function bigwall(r) {
    const list = r.pitches || (r.pitches = []), l = r.line, P = list.length;
    const ends = belayEnds(l), last = l && l.points.length - 1, off = fromOff(r), fr = off ? fromRef(r) : null;
    const open = S.bw.has(r.id) ? S.bw.get(r.id) : P >= 2 || !!(l && l.from);
    const ladder = h('div', { class: 'ladder', id: 'f-ladder' });
    const relayRow = k => { // relais qui termine la longueur k (du bas vers le haut)
      if (k < off) return h('div', { class: 'bwrelay common' }, h('span', { class: 'bwrl' }, 'Relais ' + (k + 1)), h('span', { class: 'note' }, 'commun avec la voie ' + fr.ref.num));
      if (!l || l.points.length < 2) return h('div', { class: 'bwrelay none' }, h('span', { class: 'note' }, k === P - 1 ? 'Sommet' : 'Relais'));
      if (k - off >= ends.length) {
        return h('div', { class: 'bwrelay missing' }, h('span', { class: 'note' }, 'Relais à placer sur le tracé'),
          h('button', { class: 'btn sm', type: 'button', onclick: () => { setMode('belay'); toast('Outil Relais : cliquez sur le tracé pour poser le relais'); } }, 'Outil Relais'));
      }
      const at = ends[k - off], top = at === last;
      const cur = (belayAt(l, at) || '');
      const icon = sv('svg', { class: 'belayicon', width: 22, height: 22, viewBox: '0 0 22 22', 'aria-hidden': 'true' }, belaySymbol(cur || S.belayDefault, 1, 1, 20));
      const sel = h('select', { class: 'f-bw-relay', 'aria-label': top ? 'Type du relais du sommet' : 'Type du relais ' + (k + 1),
        onchange: ev => { field(() => setBelayType(l, at, ev.target.value)); icon.replaceChildren(belaySymbol(ev.target.value || S.belayDefault, 1, 1, 20)); } },
        h('option', { value: '' }, 'Par défaut (' + belayLabel(S.belayDefault) + ')'), S.belayTypes.map(b => h('option', { value: b.id, selected: b.id === cur }, b.label)));
      sel.value = cur;
      return h('div', { class: 'bwrelay' + (top ? ' summit' : '') }, icon, h('span', { class: 'bwrl' }, top ? 'Sommet' : 'Relais ' + (k + 1)), sel);
    };
    const card = (pi, i) => {
      const badge = h('span', { class: 'gradebadge', style: { background: pi.color || unknownBand().color } });
      const mark = bad => { gin.classList.toggle('bad', !!bad); gin.title = bad ? 'Cotation illisible pour ce système de cotation' : ''; };
      const gin = h('input', { type: 'text', class: 'f-pitch-grade', value: pi.grade, maxlength: 20, 'aria-label': `Cotation de la longueur ${i + 1}`,
        oninput: async ev => {
          field(() => { pi.grade = ev.target.value.trim(); const c = grades.get(pi.grade); if (c) Object.assign(pi, { band: c.band, color: c.color, text: c.text }); badge.style.background = pi.color || unknownBand().color; });
          syncCalc();
          const asked = pi.grade;
          mark(!asked);
          if (!asked) return;
          try {
            const info = await fetchGrade(asked);
            if (pi.grade !== asked) return; // saisie plus récente
            Object.assign(pi, { band: info.band, color: info.color, text: info.text });
            badge.style.background = info.color; mark(info.valid === false); syncCalc();
          } catch (e) { /* ignoré */ }
        } });
      mark(!pi.grade);
      // champ numérique suivi de son unité (« m », « dég. ») : lisible même rempli
      const num = (cls, label, ph, prop, max) => h('label', { class: 'bwnum', title: label },
        h('input', { type: 'number', class: cls, min: 0, max, step: 1, value: pi[prop] || '', 'aria-label': `${label} de la longueur ${i + 1}`,
          oninput: ev => { field(() => { pi[prop] = Math.max(0, parseInt(ev.target.value, 10) || 0); }); syncCalc(); } }),
        h('span', { class: 'unit', 'aria-hidden': 'true' }, ph));
      const desc = h('input', { type: 'text', class: 'f-pitch-desc', value: pi.description || '', maxlength: 200, placeholder: 'Description courte (Markdown)', 'aria-label': `Description de la longueur ${i + 1}`,
        oninput: ev => field(() => { pi.description = ev.target.value; }) });
      const pname = h('input', { type: 'text', class: 'f-pitch-name', value: pi.name || '', maxlength: 60, placeholder: 'Ex. : Le pilier', 'aria-label': `Nom de la longueur ${i + 1}`,
        oninput: ev => field(() => { pi.name = ev.target.value; }) });
      return h('div', { class: 'bwcard' + (i < off ? ' common' : '') + (S.pitchSel === pi.pid ? ' sel' : ''), 'data-pid': pi.pid, 'data-n': i + 1, 'data-pitch': i, tabindex: -1,
        onfocusin: () => { if (S.pitchSel !== pi.pid) selectPitch(pi.pid); }, onclick: () => { if (S.pitchSel !== pi.pid) selectPitch(pi.pid); } },
        h('div', { class: 'bwline' },
          P > 1 ? sortHandle('la longueur ' + (i + 1)) : null,
          h('span', { class: 'pitchn' }, 'L' + (i + 1)),
          h('span', { class: 'pitchg' }, badge, gin),
          num('f-pitch-len', 'Mètres', 'm', 'length', 5000),
          num('f-pitch-bolts', 'Dégaines', 'dég.', 'bolts', 200),
          h('button', { class: 'btn sm icon danger', type: 'button', title: 'Retirer cette longueur', 'aria-label': 'Retirer la longueur ' + (i + 1), onclick: ev => { ev.stopPropagation(); removePitch(r, i); } }, '×')),
        i < off ? h('div', { class: 'bwcommon', title: 'Cette longueur est dessinée par la voie ' + fr.ref.num + ' ; sa cotation reste modifiable ici.' }, 'commune avec la voie ' + fr.ref.num) : null,
        h('div', { class: 'bwtext' }, pname, desc));
    };
    for (let i = P - 1; i >= 0; i--) { ladder.append(relayRow(i), card(list[i], i)); }
    if (P) ladder.append(h('div', { class: 'bwfoot note' }, 'Pied de la voie'));
    if (P > 1) {
      sortable(ladder, { itemSel: '.bwcard', key: e => e.dataset.pid, label: e => 'Longueur ' + e.dataset.n, undo: false, enabled: () => true,
        onMove: (from, to) => movePitchTo(r, P - 1 - from, P - 1 - to) });
    }
    const total = list.reduce((a, p) => a + (p.length || 0), 0);
    const det = h('details', { class: 'more bigwall', id: 'f-bigwall', open: open || null, ontoggle: ev => { S.bw.set(r.id, ev.target.open); } },
      h('summary', null, bigwallSummary(r), total && P > 1 ? h('span', { class: 'muted' }, `Σ ${total} m`) : null),
      fromBox(r),
      pitchBanner(r),
      P ? ladder : h('p', { class: 'note' }, 'Voie d\'une seule longueur. Pour une grande voie, ajoutez ses longueurs : une par relais, du pied vers le sommet.'),
      h('div', { class: 'bwactions' }, h('button', { class: 'btn sm', id: 'f-pitch-add', type: 'button', onclick: () => addPitch(r) }, P ? '+ Longueur' : '+ Décrire les longueurs')));
    return det;
  }
  function selectPitch(pid, o) {
    S.pitchSel = pid;
    for (const c of el.form.querySelectorAll('.bwcard')) c.classList.toggle('sel', +c.dataset.pid === pid);
    renderSvg();
    if (o && o.scroll) {
      const r = selRoute(), det = $('#f-bigwall');
      if (det && !det.open) { det.open = true; S.bw.set(r.id, true); }
      const c = el.form.querySelector('.bwcard[data-pid="' + pid + '"]');
      if (c) c.scrollIntoView({ block: 'nearest', behavior: 'smooth' });
    }
  }
  // clic sur un morceau du tracé de la voie choisie : sélectionne la longueur correspondante
  function pickPitchAt(d) {
    const r = selRoute();
    if (!r || !r.line || (r.pitches || []).length < 2) return;
    const [x, y] = toNorm(d.ev);
    segsOf(r).then(segs => {
      if (!segs || selRoute() !== r) return;
      const hit = nearestOnCurve(segs, x * S.W, y * S.H);
      if (!hit || hit.dist * S.view.s > 24) return;
      const to = segs[hit.k].to, i = belayEnds(r.line).findIndex(e => to <= e) + fromOff(r);
      if (i >= fromOff(r) && i < r.pitches.length) selectPitch(r.pitches[i].pid, { scroll: true });
    });
  }
  // chemin du morceau sélectionné (et centres des étiquettes « L1 »… de la voie choisie)
  function pitchGeom(r) {
    const l = r.line, list = r.pitches || [];
    if (!l || l.points.length < 2 || list.length < 2) return null;
    const ends = belayEnds(l), segs = freshSegs(r), off = fromOff(r);
    const fr = off ? fromRef(r) : null, refPg = fr ? pitchGeom(fr.ref) : null;
    const out = list.map((pi, i) => {
      if (i < off) { // longueur commune : géométrie de la référence (pour le surlignage), jamais redessinée
        const x = refPg && refPg[i];
        return x ? { pid: pi.pid, n: i + 1, d: x.d, mid: x.mid, color: pi.color, common: true } : null;
      }
      if (i - off >= ends.length) return null;
      const a = i - off ? ends[i - off - 1] : 0, b = ends[i - off];
      const sub = segs && segs.every(q => q.to !== undefined) ? segs.filter(q => q.from >= a && q.to <= b) : null;
      let d, mid;
      if (sub && sub.length) {
        d = sub.map((q, j) => (j ? '' : `M${q.p0[0] * S.W} ${q.p0[1] * S.H} `) + `C${q.c1[0] * S.W} ${q.c1[1] * S.H} ${q.c2[0] * S.W} ${q.c2[1] * S.H} ${q.p1[0] * S.W} ${q.p1[1] * S.H}`).join(' ');
        const q = sub[sub.length >> 1], t = sub.length % 2 ? 0.5 : 0, u = 1 - t, A = u * u * u, B = 3 * u * u * t, C = 3 * u * t * t, D = t * t * t;
        mid = [(A * q.p0[0] + B * q.c1[0] + C * q.c2[0] + D * q.p1[0]) * S.W, (A * q.p0[1] + B * q.c1[1] + C * q.c2[1] + D * q.p1[1]) * S.H];
      } else {
        const pts = l.points.slice(a, b + 1);
        d = 'M' + pts.map(p => `${p[0] * S.W} ${p[1] * S.H}`).join(' L');
        const m = pts[pts.length >> 1]; mid = [m[0] * S.W, m[1] * S.H];
      }
      return { pid: pi.pid, n: i + 1, d, mid, color: pi.color };
    });
    return out;
  }
  function addPitch(r) {
    pushHistory();
    const list = r.pitches || (r.pitches = []);
    const g = (list.length ? list[list.length - 1].grade : r.grade) || '?';
    const pi = newPitch(g, grades.get(g));
    list.push(pi);
    S.pitchSel = pi.pid; S.bw.set(r.id, true);
    renderForm(); renderSvg(); updateStatus(); ensureGrade(pi);
    const c = el.form.querySelector('.bwcard[data-pid="' + pi.pid + '"] .f-pitch-grade'); if (c) { c.focus(); c.select(); }
    const l = r.line, n = nPitches(r);
    if (l && l.points.length >= 2 && list.length > n) {
      toast(`Longueur L${list.length} ajoutée : placez son relais sur le tracé (outil Relais).`, '', { label: 'Ajouter le relais', onclick: () => addBelayForPitch(r) });
    }
  }
  // pose un relais au milieu du dernier morceau du tracé (celui de la longueur du haut)
  async function addBelayForPitch(r) {
    const l = r.line; if (!l || l.points.length < 2) return;
    const segs = await segsOf(r);
    if (!segs || selRoute() !== r || r.line !== l) return;
    const ends = belayEnds(l), a = ends.length > 1 ? ends[ends.length - 2] : 0;
    const k = segs.findIndex(q => q.from >= a && q.to <= l.points.length - 1);
    if (k < 0) return;
    const sub = segs.map((q, i) => [q, i]).filter(([q]) => q.from >= a);
    const [, kk] = sub[sub.length >> 1];
    pushHistory();
    insertOnCurve(r, segs, { k: kk, t: 0.5, dist: 0 });
    const at = S.selPt;
    if (at != null && at > 0 && at < l.points.length - 1) l.belays = [...l.belays, { at, type: '' }].sort((p, q) => p.at - q.at);
    renderSvg(); renderForm(); updateStatus(); toast('Relais ajouté au tracé');
  }
  function addMissingPitches(r) {
    const list = r.pitches || (r.pitches = []), n = nPitches(r);
    if (list.length >= n) return;
    pushHistory();
    const g = (list.length ? list[list.length - 1].grade : r.grade) || '?';
    const added = [];
    while (list.length < n) { const pi = newPitch(g, grades.get(g)); list.push(pi); added.push(pi); }
    S.bw.set(r.id, true); S.pitchSel = added[added.length - 1].pid;
    renderForm(); renderSvg(); updateStatus(); added.forEach(ensureGrade);
  }
  async function removeExtraPitches(r) {
    const list = r.pitches || [], n = nPitches(r);
    if (list.length <= n) return;
    const extra = list.slice(n);
    if (extra.some(pitchFilled)) {
      const ok = await dialog({ title: 'Retirer des longueurs ?', confirm: 'Retirer', danger: true,
        body: [h('p', null, `${extra.length} longueur${extra.length > 1 ? 's' : ''} en haut ${extra.length > 1 ? 'seront retirées' : 'sera retirée'}, avec ${extra.length > 1 ? 'leurs' : 'sa'} saisie (mètres, dégaines, description).`),
          h('p', { class: 'note' }, 'Ctrl+Z permet de revenir en arrière.')] });
      if (!ok) return;
    }
    pushHistory();
    r.pitches.splice(n);
    if (!r.pitches.some(p => p.pid === S.pitchSel)) S.pitchSel = null;
    renderForm(); renderSvg(); updateStatus();
  }
  function movePitchTo(r, from, to) {
    const list = r.pitches;
    if (from === to || from < 0 || to < 0 || from >= list.length || to >= list.length) return;
    pushHistory(); list.splice(to, 0, list.splice(from, 1)[0]);
    renderForm(); renderSvg(); updateStatus();
  }
  async function removePitch(r, i) {
    const pi = r.pitches[i];
    if (pitchFilled(pi)) {
      const ok = await dialog({ title: `Retirer la longueur L${i + 1} ?`, confirm: 'Retirer', danger: true,
        body: [h('p', null, 'Sa saisie (mètres, dégaines, description) sera perdue.'), h('p', { class: 'note' }, 'Ctrl+Z permet de revenir en arrière.')] });
      if (!ok) return;
    }
    pushHistory(); r.pitches.splice(i, 1);
    if (S.pitchSel === pi.pid) S.pitchSel = null;
    renderForm(); renderSvg(); updateStatus();
  }

  // ----- section Photos : vignettes, ajout ; réglages de la photo affichée (légende, crédit, ordre, retrait, remplacement) -----
  function renderPhotosPanel() {
    const n = S.photos.length, p = photo();
    const wasOpen = !!(el.photosBody.querySelector('.photoopts') || {}).open;
    const thumbs = h('div', { class: 'thumbs' },
      ...S.photos.map((q, i) => h('div', { class: 'thumbitem', 'data-photo': q.id },
        h('button', { class: 'thumbbtn big' + (q.id === S.photoId ? ' cur' : ''), 'data-photo': q.id, type: 'button', 'aria-pressed': String(q.id === S.photoId),
          title: q.caption || 'Photo ' + (i + 1), 'aria-label': 'Afficher la photo ' + (i + 1) + (q.caption ? ' : ' + q.caption : ''), onclick: () => { if (q.id !== S.photoId) setPhoto(q.id); } },
        h('img', { src: q.url, alt: '' }), h('span', { class: 'thumbn', 'aria-hidden': 'true' }, String(i + 1))),
        n > 1 ? sortHandle('la photo ' + (i + 1), 'x') : null)),
      h('button', { class: 'thumbadd', id: 'f-photo-add', type: 'button', title: 'Ajouter une photo (ou la déposer n\'importe où sur la page)', 'aria-label': 'Ajouter une photo', onclick: () => el.upload.click() },
        h('span', { class: 'plus', 'aria-hidden': 'true' }, '+'), h('span', { class: 'lb' }, 'Ajouter')));
    sortable(thumbs, { itemSel: '.thumbitem', axis: 'x', undo: false, key: e => e.dataset.photo,
      label: e => 'Photo ' + (S.photos.findIndex(q => q.id === e.dataset.photo) + 1), enabled: () => n > 1, onMove: (from, to) => movePhotoTo(from, to, true) });
    let item = null;
    if (p) {
      const i = S.photos.indexOf(p), used = S.routes.filter(r => r.line && r.line.photo === p.id).length;
      item = h('details', { class: 'photoopts', open: wasOpen || null }, h('summary', null, 'Réglages de la photo ' + (i + 1)),
        h('div', { class: 'item cur', 'data-photo': p.id },
          h('div', { class: 'itemhead' },
            h('div', { class: 'iteminfo' }, h('strong', null, `Photo ${i + 1}`), h('span', { class: 'muted' }, `${p.w}×${p.h} · ${used} tracé${used > 1 ? 's' : ''}`)),
            h('div', { class: 'itemtools' },
              h('button', { class: 'btn sm icon f-photo-up', title: 'Monter', 'aria-label': 'Monter la photo ' + (i + 1), disabled: i === 0, onclick: () => movePhoto(i, -1) }, '↑'),
              h('button', { class: 'btn sm icon f-photo-down', title: 'Descendre', 'aria-label': 'Descendre la photo ' + (i + 1), disabled: i === n - 1, onclick: () => movePhoto(i, 1) }, '↓'),
              h('button', { class: 'btn sm icon danger f-photo-del', title: 'Retirer la photo du secteur (le fichier image est conservé)', 'aria-label': 'Retirer la photo ' + (i + 1), onclick: () => deletePhoto(p.id) }, '×'))),
          h('input', { type: 'text', class: 'f-photo-caption', placeholder: 'Légende', maxlength: 500, 'aria-label': 'Légende de la photo ' + (i + 1), value: p.caption || '',
            oninput: ev => field(() => { p.caption = ev.target.value; renderPhotoSel(); }) }),
          h('input', { type: 'text', class: 'f-photo-credit', placeholder: 'Crédit (auteur de la photo)', maxlength: 200, 'aria-label': 'Crédit de la photo ' + (i + 1), value: p.credit || '',
            oninput: ev => field(() => { p.credit = ev.target.value; }) }),
          h('div', { class: 'itemfoot' },
            h('label', { class: 'inline' }, h('input', { type: 'checkbox', class: 'f-photo-notitle', checked: !!p.no_title, onchange: ev => field(() => { p.no_title = ev.target.checked; }) }), 'Titre déjà dans la photo'),
            h('button', { class: 'btn sm f-photo-replace', title: 'Remplacer l\'image en gardant les tracés et les références', onclick: () => { S.replaceId = p.id; el.replaceFile.click(); } }, 'Remplacer l\'image…'))));
    }
    el.photosBody.replaceChildren(thumbs, ...(n ? [] : [h('p', { class: 'note' }, 'Aucune photo : ajoutez-en une, ou déposez-la sur la page.')]), item);
  }
  function movePhoto(i, d) { movePhotoTo(i, i + d); }
  // déplacement d'une photo (glisser, clavier ou ↑ ↓) ; le panneau est reconstruit, la poignée garde le focus
  function movePhotoTo(from, to, keepFocus) {
    if (from === to || from < 0 || to < 0 || from >= S.photos.length || to >= S.photos.length) return;
    pushHistory(); S.photos.splice(to, 0, S.photos.splice(from, 1)[0]);
    const id = S.photos[to].id;
    renderPhotoSel(); renderPhotosPanel(); updateStatus();
    if (keepFocus) { const t = el.photosBody.querySelector(`.thumbitem[data-photo="${CSS.escape(id)}"] .draghandle`); if (t) t.focus(); }
  }
  async function deletePhoto(id) {
    const p = S.photos.find(q => q.id === id); if (!p) return;
    const refs = S.routes.filter(r => r.line && r.line.photo === id);
    const body = refs.length
      ? [h('p', null, `${refs.length} voie${refs.length > 1 ? 's ont' : ' a'} un tracé sur cette photo (${refs.map(r => r.num).join(', ')}).`),
        h('p', null, 'Les tracés seront retirés avec la photo ; les voies restent dans le secteur. L\'image n\'est jamais supprimée. Vous pouvez annuler (Ctrl+Z).')]
      : [h('p', null, 'La photo est retirée du secteur ; l\'image n\'est pas supprimée. Vous pouvez annuler (Ctrl+Z).')];
    const r = await dialog({ title: 'Retirer cette photo ?', body, danger: true, confirm: refs.length ? 'Retirer la photo et les tracés' : 'Retirer la photo' });
    if (!r) return;
    pushHistory();
    for (const rt of refs) rt.line = null;
    S.photos = S.photos.filter(q => q.id !== id);
    S.selPt = null; S.hoverPt = null;
    if (S.photoId === id) { S.photoId = S.photos[0] ? S.photos[0].id : null; S.refSel = null; S.align = false; S.calib = null; loadPhoto(); }
    else renderPhotoSel();
    renderAll();
  }
  // un envoi qui écrit le fichier du secteur (photo, remplacement) : on enregistre d'abord, l'enregistrement automatique attend
  async function withUpload(what, fn) {
    if (!await settle(what)) return;
    AS.pause();
    try { await fn(); } catch (e) {
      if (e.status === 409) AS.setConflict(e.message); else toast(what + ' impossible : ' + e.message, 'err');
    } finally { AS.resume(); }
  }
  async function uploadReplace(ev) {
    const f = ev.target.files[0]; ev.target.value = '';
    const id = S.replaceId;
    if (!f || !id) return;
    await withUpload('Remplacement de l\'image', async () => {
      const fd = new FormData();
      fd.append('kind', 'replace'); fd.append('photo', id); fd.append('mtime', String(S.mtime)); fd.append('file', f);
      toast('Envoi de ' + f.name + '…');
      const res = await api(API + '/photo', { method: 'POST', body: fd });
      const np = res.photos.find(q => q.id === id), p = S.photos.find(q => q.id === id);
      if (!np || !p) throw new Error('réponse inattendue');
      const old = p.w && p.h ? p.w / p.h : 0, nw = np.w && np.h ? np.w / np.h : 0;
      Object.assign(p, { file: np.file, url: np.url, w: np.w, h: np.h });
      S.mtime = res.mtime;
      if (S.photoId === id) loadPhoto();
      renderPhotosPanel();
      toast('Image remplacée (l\'ancienne est conservée sur le disque)');
      if (old && nw && Math.abs(old - nw) / old > 0.01 && S.routes.some(r => r.line && r.line.photo === id)) {
        toast('Proportions différentes : les tracés sont en coordonnées relatives, vérifiez-les', 'warn');
      }
    });
  }

  // ----- section Illustrations : images décoratives (légende, crédit, ordre, retrait ; fichiers jamais supprimés) -----
  function renderIllPanel() {
    const n = S.illustrations.length;
    const items = S.illustrations.map((il, i) => h('div', { class: 'item', 'data-ill': i, 'data-iid': il.iid },
      h('div', { class: 'itemhead' },
        n > 1 ? sortHandle('l\'illustration ' + (i + 1), 'y') : null,
        h('div', { class: 'thumbbtn static' }, h('img', { src: il.url, alt: '' })),
        h('div', { class: 'iteminfo' }, h('strong', null, `Illustration ${i + 1}`), h('span', { class: 'muted' }, il.w ? `${il.w}×${il.h}` : '')),
        h('div', { class: 'itemtools' },
          h('button', { class: 'btn sm icon f-ill-up', title: 'Monter', 'aria-label': 'Monter l\'illustration ' + (i + 1), disabled: i === 0, onclick: () => moveIll(i, -1) }, '↑'),
          h('button', { class: 'btn sm icon f-ill-down', title: 'Descendre', 'aria-label': 'Descendre l\'illustration ' + (i + 1), disabled: i === n - 1, onclick: () => moveIll(i, 1) }, '↓'),
          h('button', { class: 'btn sm icon danger f-ill-del', title: 'Retirer du secteur (l\'image est conservée)', 'aria-label': 'Retirer l\'illustration ' + (i + 1), onclick: () => removeIll(i) }, '×'))),
      h('input', { type: 'text', class: 'f-ill-caption', placeholder: 'Légende', maxlength: 500, 'aria-label': 'Légende de l\'illustration ' + (i + 1), value: il.caption,
        oninput: ev => field(() => { il.caption = ev.target.value; }) }),
      h('input', { type: 'text', class: 'f-ill-credit', placeholder: 'Crédit', maxlength: 200, 'aria-label': 'Crédit de l\'illustration ' + (i + 1), value: il.credit,
        oninput: ev => field(() => { il.credit = ev.target.value; }) })));
    el.illBody.replaceChildren(...items,
      ...(n ? [] : [h('p', { class: 'note' }, 'Aucune illustration. Elles comblent les espaces libres du PDF et s\'affichent sous les voies sur la page web.')]),
      h('div', { class: 'actions' }, h('button', { class: 'btn sm', id: 'f-ill-add', onclick: () => el.illFile.click() }, '+ Illustration')));
  }
  function moveIll(i, d) { moveIllTo(i, i + d); }
  function moveIllTo(from, to, keepFocus) {
    if (from === to || from < 0 || to < 0 || from >= S.illustrations.length || to >= S.illustrations.length) return;
    pushHistory(); S.illustrations.splice(to, 0, S.illustrations.splice(from, 1)[0]);
    const iid = S.illustrations[to].iid;
    renderIllPanel(); updateStatus();
    if (keepFocus) { const t = el.illBody.querySelector(`.item[data-iid="${iid}"] .draghandle`); if (t) t.focus(); }
  }
  function removeIll(i) { pushHistory(); S.illustrations.splice(i, 1); renderIllPanel(); updateStatus(); }
  async function uploadIllustration(ev) {
    const f = ev.target.files[0]; ev.target.value = '';
    if (!f) return;
    await withUpload('Envoi de l\'illustration', async () => {
      const fd = new FormData();
      fd.append('kind', 'illustration'); fd.append('mtime', String(S.mtime)); fd.append('file', f);
      toast('Envoi de ' + f.name + '…');
      const res = await api(API + '/photo', { method: 'POST', body: fd });
      pushHistory();
      S.illustrations.push({ iid: uid++, file: res.file, caption: '', credit: '', url: res.url, w: res.w, h: res.h });
      renderIllPanel(); updateStatus();
      toast('Illustration ajoutée');
    });
  }

  function renderAll() {
    el.sname.value = S.name; el.sdesc.value = S.description; el.sapproach.value = S.approach; el.sorient.value = S.orientation; el.swarn.value = S.warning;
    if (S.warning && !$('#sec-more').open) $('#sec-more').open = true;
    refSync(); syncOverlay(); syncText(); renderPhotosPanel(); renderIllPanel(); syncSectorSel();
    renderList(); renderForm(); renderSvg(); syncMode(); updateStatus();
  }
  // une phrase d'aide, une seule ligne, selon l'outil
  function updateHint() {
    const r = selRoute(), n = r && r.line ? r.line.points.length : 0;
    el.toolbar.classList.toggle('mode', !!(S.align || S.calib));
    let t;
    if (S.calib) t = CALIB_STEPS[S.calib.step] + ' — Échap : annuler';
    else if (S.align) t = 'Caler : glisser = déplacer · Maj+molette = échelle · Alt+molette ou , . = rotation · Échap : quitter';
    else if (S.mode === 'draw') t = !r ? 'Choisissez la voie à tracer.' : !n ? `Voie ${r.num} : cliquez du pied de la voie vers le sommet.` : n === 1 ? 'Cliquez le point suivant, en montant vers le sommet.' : 'Continuez vers le sommet, puis « Terminer » (Entrée ou double-clic).';
    else if (S.mode === 'belay') t = !r ? 'Cliquez le tracé d\'une voie pour la choisir, puis un de ses points.' : 'Cliquez un point : relais ou non. Cliquez le tracé : nouveau point relais.';
    else if (S.mode === 'erase') t = !r ? 'Cliquez le tracé d\'une voie pour la choisir, puis le point à retirer.' : 'Cliquez un point pour le retirer.';
    else t = !r ? 'Cliquez sur une voie pour la choisir.' : S.selPts.length > 1 ? `${S.selPts.length} points choisis : glissez-les ensemble · Suppr : les retirer.` : 'Glissez un point pour le déplacer · Maj+clic sur le tracé : ajouter un point.';
    el.toolHelp.textContent = t; el.toolHelp.title = t;
  }

  // ----- outils de la photo -----
  const cursorOf = { select: 'm-select', draw: 'm-draw', belay: 'm-belay', erase: 'm-erase' };
  function syncMode() {
    const r = selRoute(), n = r && r.line ? r.line.points.length : 0;
    for (const t of TOOLS) { const b = el.toolBtns[t.id]; b.setAttribute('aria-pressed', String(S.mode === t.id)); b.disabled = !photo(); }
    for (const [m, c] of Object.entries(cursorOf)) el.stage.classList.toggle(c, S.mode === m);
    el.finishBtn.disabled = n < 2; el.finishBtn.title = n < 2 ? 'Posez au moins 2 points (pied, puis sommet)' : 'Terminer le tracé (Entrée)';
    const t = S.belayPick || S.belayDefault;
    el.belayMenu.replaceChildren(sv('svg', { class: 'belayico', width: 18, height: 18, viewBox: '0 0 22 22', 'aria-hidden': 'true' }, belaySymbol(t, 1, 1, 20)), h('span', null, 'Type : ' + belayLabel(t) + ' ▾'));
    el.toolExtra.replaceChildren(...(S.mode === 'draw' ? [n ? el.restartBtn : null, el.finishBtn] : S.mode === 'belay' ? [el.belayMenuBox] : []).filter(Boolean));
    updateHint();
  }
  // Un seul point posé est un tracé en cours : quand on quitte l'outil Tracer, il est retiré (annulable)
  function dropLonePoint() {
    const r = selRoute();
    if (S.mode !== 'draw' || !r || !r.line || r.line.points.length !== 1) return;
    pushHistory(); r.line = null; S.selPt = null; renderForm(); renderList();
  }
  function setMode(m) {
    if (m === S.mode) { if (m !== 'select') setMode('select'); return; }
    closeTool();
    dropLonePoint();
    S.mode = m; S.magnet = null; S.hoverPt = null; S.insHover = null; S.lastAdd = null;
    if (S.align || S.calib) { S.align = false; S.calib = null; refChanged(); }
    syncMode(); renderSvg(); renderForm(); syncGuide();
    if (m === 'draw' && !selRoute()) askRoute();
  }
  // « Quelle voie ? » : l'outil Tracer a besoin d'une voie ; on propose celles qui n'ont pas de tracé, ou une nouvelle
  async function askRoute() {
    const free = S.routes.filter(r => !r.line || r.line.points.length < 2);
    const r = await dialog({
      title: 'Quelle voie voulez-vous tracer ?', confirm: 'Nouvelle voie',
      body: ctl => [free.length
        ? h('ul', { class: 'choicelist routepick' }, free.map(x => h('li', null, h('button', { class: 'btn', type: 'button', 'data-pick': x.id, onclick: () => ctl.close({ id: x.id }) },
          h('span', { class: 'pill', style: { background: x.color, color: x.text } }, x.num), h('span', { class: 'nm' }, x.name || '(sans nom)')))))
        : h('p', { class: 'note' }, S.routes.length ? 'Toutes les voies ont déjà un tracé.' : 'Il n\'y a pas encore de voie dans ce secteur.')],
    });
    if (S.mode !== 'draw') return;
    if (!r) { setMode('select'); return; }
    if (r.id != null) { selectRoute(r.id); return; }
    addRoute(true);
  }
  function startDraw(r) {
    if (r && S.sel !== r.id) selectRoute(r.id);
    if (S.mode !== 'draw') setMode('draw'); else syncMode();
    el.stage.focus && el.stage.focus();
  }
  // Terminer : au moins 2 points ; sinon on reste dans l'outil. force (Échap) : le point seul est retiré.
  function finishDraw(force) {
    const r = selRoute(), n = r && r.line ? r.line.points.length : 0;
    if (S.mode !== 'draw') return;
    if (n === 1 && !force) { toast('Posez au moins 2 points : le pied, puis le sommet.', 'warn'); return; }
    setMode('select');
    if (n >= 2) toast('Tracé terminé');
  }
  function restartLine() {
    const r = selRoute(); if (!r || !r.line) return;
    closeTool(); pushHistory(); r.line = null; S.selPt = null; S.insHover = null;
    renderAll(); toast('Tracé effacé : vous pouvez le refaire (Ctrl+Z pour le retrouver)');
  }
  // outil Relais : clic sur un point = relais ou non ; le type posé est choisi dans la barre
  function pickBelay(id) {
    S.belayPick = id === S.belayDefault ? '' : id;
    const r = selRoute(), l = r && r.line;
    if (l && S.selPt != null && l.points[S.selPt] && belayAt(l, S.selPt) !== null) { pushHistory(); setBelayType(l, S.selPt, S.belayPick); renderSvg(); updateStatus(); }
    syncMode();
  }
  function belayClick(i) {
    const r = selRoute(); if (!r || !r.line || !r.line.points[i]) return;
    const l = r.line, last = l.points.length - 1;
    pushHistory();
    if (i === last) { l.top = S.belayPick; toast('Relais du sommet : ' + belayLabel(S.belayPick || S.belayDefault)); }
    else if (l.belays.some(b => b.at === i)) { l.belays = l.belays.filter(b => b.at !== i); toast('Relais retiré'); }
    else { l.belays = [...l.belays, { at: i, type: S.belayPick }].sort((a, b) => a.at - b.at); toast('Relais posé : ' + belayLabel(S.belayPick || S.belayDefault)); }
    S.selPt = i; renderSvg(); renderForm(); updateStatus(); updateHint();
  }
  // outil Gomme : clic sur un point = le retirer ; jamais toute la voie d'un clic
  function eraseClick(i) {
    const r = selRoute(); if (!r || !r.line || !r.line.points[i]) return;
    if (r.line.points.length <= 2) return toast('Une voie garde au moins 2 points. Pour effacer tout le tracé : Outils avancés › Effacer le tracé.', 'warn');
    deletePoint(i);
  }
  // Outils avancés : rare, rangé dans un menu
  function advItems() {
    const r = selRoute(), l = r && r.line, sel = S.selPts.length > 0 && !!l;
    const t = sel ? new Set(S.selPts.map(i => nodeType(l, i))) : new Set();
    return [
      { label: 'Boutons de nœud sous la photo', note: 'type du nœud choisi : auto, lisse, symétrique, angle', checked: S.adv, keep: false, onclick: () => { S.adv = !S.adv; pref('adv', S.adv); renderSvg(); } },
      { label: 'Aimant (s\'accrocher aux autres voies)', checked: S.magnetOn, onclick: toggleMagnet },
      '-',
      ...NODE_TYPES.map(nt => ({ label: 'Nœud : ' + NODE_LABEL[nt].toLowerCase(), disabled: !sel, checked: sel && t.size === 1 && t.has(nt) ? true : false, onclick: () => setNodeTypes(S.selPts.slice(), nt) })),
      { label: 'Retirer les poignées du nœud', disabled: !sel, onclick: () => setNodeTypes(S.selPts.slice(), 'corner', true) },
      '-',
      { label: 'Simplifier le tracé…', disabled: !l || l.points.length < 3, note: !l || l.points.length < 3 ? 'il faut au moins 3 points' : null, onclick: openSimplify },
      { label: 'Départ commun avec une autre voie…', disabled: !l || !l.points.length, onclick: openCommon },
      '-',
      { label: 'Cotation : position automatique', disabled: !l || !l.grade_pos, onclick: resetGradePos },
      { label: 'Pastille : retour au pied de la voie', disabled: !l || !l.label, onclick: resetLabel },
      { label: 'Effacer le tracé', danger: true, disabled: !l, onclick: clearLine },
    ];
  }
  function nodeMenuItems() {
    const r = selRoute(), l = r && r.line, idx = S.selPts;
    const types = new Set(l ? idx.map(i => nodeType(l, i)) : []);
    return [
      ...NODE_TYPES.map(nt => ({ label: NODE_LABEL[nt], checked: types.size === 1 && types.has(nt), onclick: () => setNodeTypes(S.selPts.slice(), nt) })),
      '-',
      { label: 'Retirer les poignées', onclick: () => setNodeTypes(S.selPts.slice(), 'corner', true) },
    ];
  }
  const syncAdvButtons = () => {};

  // ----- actions sur les voies -----
  function selectRoute(id) {
    closeTool(); dropLonePoint(); S.magnet = null; S.insHover = null;
    if (S.tab !== 'routes') showTab('routes');
    S.sel = id; S.selPt = null; S.hoverPt = null; S.pitchSel = null;
    const r = selRoute();
    if (r && r.line && r.line.photo !== S.photoId && S.photos.some(p => p.id === r.line.photo)) { S.photoId = r.line.photo; loadPhoto(); }
    renderList(); renderForm(); renderSvg(); syncMode(); syncGuide();
  }
  function deselect() { closeTool(); dropLonePoint(); S.magnet = null; S.insHover = null; S.sel = null; S.selPt = null; renderList(); renderForm(); renderSvg(); syncMode(); syncGuide(); }

  function nextNum() {
    const used = new Set(S.routes.map(r => r.num));
    const ints = S.routes.map(r => parseInt(r.num, 10)).filter(n => !isNaN(n));
    let n = (ints.length ? Math.max(...ints) : 0) + 1;
    while (used.has(String(n))) n++;
    return String(n);
  }

  // ----- renumérotation automatique (calculs purs : renum.js ; une opération = une étape d'historique) -----
  // Applique des changements { id, avant, apres } ; revert : remet « avant » aux voies qui n'ont pas bougé depuis.
  function applyNums(changes, revert) {
    const by = new Map(S.routes.map(r => [r.id, r]));
    for (const c of changes) {
      const r = by.get(c.id);
      if (!r) continue;
      if (revert) { if (r.num === c.apres) r.num = c.avant; } else r.num = c.apres;
    }
  }
  const refreshNums = () => { renderList(); renderForm(); renderSvg(); updateStatus(); };
  // Étape d'historique que l'opération vient d'ajouter (pour savoir si rien n'a changé depuis).
  const histTop = () => ({ n: S.undo.length, top: S.undo[S.undo.length - 1], redo: S.redo.length });
  const histSame = t => t.n === S.undo.length && t.top === S.undo[S.undo.length - 1] && t.redo === S.redo.length;
  // Retouche après coup (« Plutôt 10b », « Garder les numéros ») : si rien d'autre n'a été fait, dans la même étape
  // d'historique (un seul Ctrl+Z revient à l'état d'origine) ; sinon, en nouvelle étape.
  function amend(tok, fn) {
    if (!histSame(tok)) pushHistory();
    fn(); refreshNums();
  }
  // Annulation d'une opération : Ctrl+Z si c'est toujours la dernière étape, sinon retour des numéros concernés.
  function undoOp(tok, fn) {
    if (histSame(tok)) undo(); else { pushHistory(); fn(); refreshNums(); }
  }
  // Les textes du secteur citent-ils les numéros changés ? (on ne les réécrit jamais)
  function citesNums(changes) {
    return Renum.citesChanged([S.description, S.warning, ...S.routes.flatMap(r => [r.description, r.warning])], changes);
  }
  const CHECK_TEXTS = 'Vérifiez les textes qui citent des numéros.';
  const withCheck = (msg, changes) => msg + (citesNums(changes) ? ' ' + CHECK_TEXTS : '');

  // « + Voie » : après la voie sélectionnée (de base N), la nouvelle voie prend N+1 ; si N+1 est pris, les bases ≥ N+1
  // font +1 (variantes comprises). Rien de sélectionné ou dernière voie de la liste : numéro suivant (max + 1).
  // La fiche propose ensuite « Tracer cette voie ».
  function addRoute(keepMode) {
    if (keepMode !== true) dropLonePoint();
    pushHistory();
    const i = S.routes.findIndex(r => r.id === S.sel);
    let plan = i >= 0 && i < S.routes.length - 1 ? Renum.planInsert(S.routes, S.routes[i].num) : null;
    if (plan && Renum.conflicts(S.routes, plan.changes)) plan = null; // jamais de doublon : numéro suivant, sans décalage
    const changes = plan ? plan.changes : [];
    const nr = { id: uid++, num: plan ? plan.num : nextNum(), name: 'Nouvelle voie', grade: '', description: '', warning: '', openers: [], status: '', length: 0, pitches: [], band: '?', color: unknownBand().color, text: unknownBand().text, line: null };
    applyNums(changes);
    applyGrade(nr);
    S.routes.splice(i >= 0 ? i + 1 : S.routes.length, 0, nr);
    const tok = histTop();
    selectRoute(nr.id);
    updateStatus();
    const inp = $('#f-name'); if (inp) { inp.focus(); inp.select(); }
    if (!changes.length) return;
    const alt = plan.alt;
    toast(withCheck(`Voie ${nr.num} insérée : ${Renum.describe(changes)}.`, changes), '', !alt ? null : { label: 'Plutôt ' + alt, onclick: () => {
      if (!S.routes.includes(nr)) return toast('La voie insérée n\'existe plus.', 'warn');
      amend(tok, () => {
        applyNums(changes, true);
        const b = Renum.parse(alt).base, s = Renum.freeVariant(S.routes.filter(r => r !== nr), b);
        nr.num = s == null ? nr.num : Renum.fmt(b, s);
      });
      toast(`Voie ${nr.num} insérée, les autres numéros sont inchangés.`);
    } });
  }
  async function deleteRoute() {
    const r = selRoute(); if (!r) return;
    const deps = S.routes.filter(x => x !== r && x.line && x.line.from && (fromRef(x) || {}).ref === r); // voies qui partent d'un relais de celle-ci
    const ok = await dialog({ title: 'Supprimer cette voie ?', confirm: 'Supprimer', danger: true,
      body: [h('p', null, 'La voie ', h('strong', null, `${r.num} — ${r.name || '(sans nom)'}`), ' et son tracé seront supprimés. Vous pouvez annuler (Ctrl+Z).'),
        deps.length ? h('p', { class: 'note', id: 'del-from-note' }, `${deps.length > 1 ? 'Les voies' : 'La voie'} ${deps.map(x => x.num).join(', ')} ${deps.length > 1 ? 'perdent' : 'perd'} leur départ commun avec elle : leur tracé propre est conservé, mais ne part plus de la voie supprimée.`) : null] });
    if (!ok || selRoute() !== r) return;
    pushHistory();
    // une voie « 11 » sans variante restante : les bases suivantes remontent d'un cran ; supprimer « 11b » ne décale rien
    const changes = Renum.planDelete(S.routes, r);
    S.routes = S.routes.filter(x => x.id !== r.id);
    for (const x of deps) if (x.line) x.line.from = null; // départ commun détaché, tracé propre conservé
    applyNums(changes);
    deselect(); updateStatus();
    if (!changes.length) return;
    const tok = histTop();
    toast(withCheck(`Voie ${r.num} supprimée : ${Renum.describe(changes)}.`, changes), '', { label: 'Garder les numéros', onclick: () => amend(tok, () => applyNums(changes, true)) });
  }
  // Numéro saisi à la main (validé : Entrée ou sortie du champ), `avant` : numéro d'avant la saisie. Vers une base déjà
  // prise : c'est un déplacement (B < A : les bases B…A−1 font +1 ; B > A : A+1…B font −1). Le numéro saisi est gardé tel quel.
  function numTyped(r, avant) {
    if (r.num === avant || !S.routes.includes(r)) return;
    const changes = Renum.planMove(S.routes, r.id, avant, r.num);
    if (!changes || !changes.length) return;
    applyNums(changes);
    S.typing = false;
    const tok = histTop(), now = r.num;
    renderList(); renderSvg(); updateStatus();
    toast(withCheck(`Voie ${avant} passée en ${now} : ${Renum.describe(changes)}.`, changes), '', { label: 'Annuler', onclick: () => undoOp(tok, () => {
      applyNums(changes, true); if (r.num === now) r.num = avant;
    }) });
  }
  // Menu ⋯ : « Renuméroter dans l'ordre de la liste… » (toute la liste) ; aperçu avant d'appliquer.
  async function renumberInOrder() {
    const changes = Renum.planOrder(S.routes);
    const byId = new Map(S.routes.map(r => [r.id, r]));
    const ok = await dialog({ title: 'Renuméroter dans l\'ordre de la liste', wide: true, confirm: changes.length ? 'Renuméroter' : 'Fermer', hideCancel: !changes.length,
      body: changes.length ? [
        h('p', null, `${changes.length} voie${changes.length > 1 ? 's changent' : ' change'} de numéro. Les numéros commencent à la plus petite base actuelle ; une voie à suffixe (b, bis, ') suit celle qui la précède ; les numéros sans chiffre en tête restent. Vous pouvez annuler (Ctrl+Z).`),
        h('ul', { class: 'renumlist', id: 'renum-preview' }, changes.map(c => h('li', null,
          h('span', { class: 'was' }, c.avant), ' → ', h('strong', null, c.apres), ' ', h('span', { class: 'nm' }, (byId.get(c.id) || {}).name || '(sans nom)'))))]
        : [h('p', null, 'Aucun changement : les numéros suivent déjà l\'ordre de la liste.')] });
    if (!ok || !changes.length) return;
    // la liste n'a pas pu changer pendant le dialogue (modal) ; on le vérifie quand même
    if (changes.some(c => (byId.get(c.id) || {}).num !== c.avant)) return toast('La liste a changé : recommencez.', 'warn');
    pushHistory();
    applyNums(changes);
    refreshNums();
    const tok = histTop();
    toast(withCheck(`${changes.length} voie${changes.length > 1 ? 's renumérotées' : ' renumérotée'}.`, changes), '', { label: 'Annuler', onclick: () => undoOp(tok, () => applyNums(changes, true)) });
  }
  function moveRoute(d) {
    const i = S.routes.findIndex(r => r.id === S.sel);
    moveRouteTo(i, i + d);
  }
  // glisser-déposer, flèches sur la poignée, ↑↓ du menu : la voie `from` passe à la place `to` et prend le numéro de
  // la voie qu'elle dépasse, les autres se décalent (Renum.planReorder) ; une seule étape (Ctrl+Z annule tout),
  // « Garder les numéros » ne garde que le nouvel ordre.
  function moveRouteTo(from, to) {
    if (from === to || from < 0 || to < 0 || from >= S.routes.length || to >= S.routes.length) return;
    pushHistory();
    const r = S.routes[from];
    S.routes.splice(to, 0, S.routes.splice(from, 1)[0]);
    const plan = Renum.planReorder(S.routes, r.id, to, to < from);
    const avant = r.num;
    if (plan) { applyNums(plan.changes); r.num = plan.num; }
    renderList(); renderForm(); renderSvg(); updateStatus();
    if (!plan) return;
    const tok = histTop(), now = r.num, changes = plan.changes;
    toast(withCheck(`Voie ${avant} devenue ${now} : ${Renum.describe(changes)}.`, changes), '', { label: 'Garder les numéros', onclick: () => {
      if (!S.routes.includes(r)) return;
      amend(tok, () => { applyNums(changes, true); if (r.num === now) r.num = avant; });
    } });
  }
  function clearLine() { const r = selRoute(); if (!r) return; closeTool(); pushHistory(); r.line = null; S.selPt = null; renderAll(); toast('Tracé effacé (Ctrl+Z pour le retrouver)'); }
  function resetGradePos() {
    const r = selRoute();
    if (!r || !r.line || !r.line.grade_pos) return;
    pushHistory(); r.line.grade_pos = null; renderAll();
  }
  function resetLabel() { const r = selRoute(); if (!r || !r.line) return; pushHistory(); r.line.label = null; renderAll(); }

  // ----- actions sur les points -----
  function ensureLine(r) {
    if (!r.line) r.line = { photo: S.photoId, points: [], belays: [], nodes: [], top: '', label: null, grade_pos: null };
    if (!r.line.nodes) r.line.nodes = [];
    return r.line;
  }
  // Outil Tracer : un clic ajoute un point en fin de tracé ; sur le tracé existant (à moins de 14 px), il en insère un SANS
  // déformer la courbe (de Casteljau sur le segment le plus proche, le nouveau nœud est lisse). Outil Sélection, Maj+clic :
  // même insertion ; loin de la courbe, elle se fait sur le segment de polyligne le plus proche.
  const SNAP_PX = 14; // distance écran max à la courbe pour l'insertion sans déformation
  async function addPoint(ev, shift, draw) {
    const r = selRoute();
    if (!r) return toast('Sélectionnez d\'abord une voie');
    const [x, y] = toNorm(ev);
    if (x < 0 || x > 1 || y < 0 || y > 1) return;
    const l = r.line;
    if (l && l.points.length && l.photo !== S.photoId) return toast('Le tracé de cette voie est sur une autre photo', 'warn');
    // double-clic : le second clic tombe sur le premier point, on ne pose pas de doublon (l'appelant termine)
    if (draw && l && l.points.length) {
      const lp = l.points[l.points.length - 1], px = Math.hypot((lp[0] - x) * S.W, (lp[1] - y) * S.H) * S.view.s;
      if (px < 5 && S.lastAdd && Date.now() - S.lastAdd < 600) return 'dbl';
    }
    if ((shift || draw) && l && l.points.length >= 2) {
      const segs = await segsOf(r);
      if (r.line !== l || selRoute() !== r) return; // la voie a changé pendant l'attente
      const hit = segs && nearestOnCurve(segs, x * S.W, y * S.H);
      if (hit && hit.dist * S.view.s <= SNAP_PX) { insertOnCurve(r, segs, hit); return hit; }
    }
    pushHistory();
    const hadLine = !!r.line;
    const line = ensureLine(r);
    line.photo = S.photoId;
    let p = [r4(x), r4(y)];
    if (!shift && magnetActive()) { const m = magnetFind([x, y]); if (m) p = m.pos; } // aimant : sur le nœud d'une autre voie
    S.magnet = null; S.insHover = null;
    let at = line.points.length;
    if (shift && !draw && line.points.length >= 2) {
      let best = Infinity;
      for (let i = 0; i < line.points.length - 1; i++) {
        const d = distSeg(x * S.W, y * S.H, line.points[i][0] * S.W, line.points[i][1] * S.H, line.points[i + 1][0] * S.W, line.points[i + 1][1] * S.H);
        if (d < best) { best = d; at = i + 1; }
      }
    }
    insertPoint(line, at, p);
    S.selPt = at; S.lastAdd = Date.now();
    if (!hadLine || line.points.length <= 2) renderForm(); // la voie vient d'avoir un tracé : sa fiche s'en ressent
    renderList(); renderSvg(); updateStatus(); syncMode();
  }
  function distSeg(px, py, ax, ay, bx, by) {
    const dx = bx - ax, dy = by - ay, L = dx * dx + dy * dy;
    const t = L ? Math.max(0, Math.min(1, ((px - ax) * dx + (py - ay) * dy) / L)) : 0;
    return Math.hypot(px - (ax + t * dx), py - (ay + t * dy));
  }
  // point de la courbe (segments effectifs, normalisés) le plus proche de (px, py) en pixels : { k, t, dist (px image) }
  function nearestOnCurve(segs, px, py) {
    const at = (q, t) => {
      const u = 1 - t, a = u * u * u, b = 3 * u * u * t, c = 3 * u * t * t, d = t * t * t;
      return [(a * q.p0[0] + b * q.c1[0] + c * q.c2[0] + d * q.p1[0]) * S.W, (a * q.p0[1] + b * q.c1[1] + c * q.c2[1] + d * q.p1[1]) * S.H];
    };
    const dist = (q, t) => { const m = at(q, t); return Math.hypot(m[0] - px, m[1] - py); };
    let best = null;
    segs.forEach((q, k) => {
      const N = 48;
      let bt = 0, bd = Infinity;
      for (let j = 0; j <= N; j++) { const d = dist(q, j / N); if (d < bd) { bd = d; bt = j / N; } }
      let lo = Math.max(0, bt - 1 / N), hi = Math.min(1, bt + 1 / N); // affinage par recherche ternaire
      for (let it = 0; it < 30; it++) {
        const m1 = lo + (hi - lo) / 3, m2 = hi - (hi - lo) / 3;
        if (dist(q, m1) < dist(q, m2)) hi = m2; else lo = m1;
      }
      const t = (lo + hi) / 2, d = dist(q, t);
      if (!best || d < best.dist) best = { k, t, dist: d };
    });
    return best;
  }
  // Insertion sans déformation : de Casteljau coupe le segment en deux Bézier qui reproduisent exactement la courbe.
  // Le nouveau nœud est lisse ; les deux voisins reçoivent, côté du nouveau point, la poignée de leur demi-segment
  // (un voisin auto devient lisse avec ses poignées figées ; symétrique devient lisse, longueurs différentes ; angle reste angle).
  function insertOnCurve(r, segs, hit) {
    const l = r.line, q = segs[hit.k], t = hit.t;
    const lerp = (a, b) => [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t];
    const A = lerp(q.p0, q.c1), B = lerp(q.c1, q.c2), C = lerp(q.c2, q.p1), D = lerp(A, B), E = lerp(B, C), P = lerp(D, E);
    const Pr = [r4(P[0]), r4(P[1])];
    const rel = (a, o) => [a[0] - o[0], a[1] - o[1]];
    const effFrom = effHandles(l, q.from, segs), effTo = effHandles(l, q.to, segs); // avant renumérotation
    pushHistory();
    insertPoint(l, q.to, Pr);
    putNode(l, { at: q.to, type: 'smooth', in: fromPx(toPx(rel(D, Pr))), out: fromPx(toPx(rel(E, Pr))) });
    const retarget = (idx, side, v, eff) => {
      let nd = getNode(l, idx);
      if (!nd) nd = putNode(l, { at: idx, type: 'smooth', in: eff.in, out: eff.out }); // auto -> lisse, poignées figées
      else if (nd.type === 'symmetric') nd.type = 'smooth';
      nd[side] = nonZero(v) || nd.type !== 'corner' ? fromPx(toPx(v)) : null;
    };
    retarget(q.from, 'out', rel(A, q.p0), effFrom);
    retarget(q.to + 1, 'in', rel(C, q.p1), effTo);
    normalizeNodes(l);
    S.selPt = q.to;
    renderList(); renderSvg(); updateStatus(); updateHint();
  }
  // Retire le point i de la voie sélectionnée (clic droit, Suppr) : relais et nœuds renumérotés ; les voisins gardent leurs poignées
  function deletePoint(i) {
    const r = selRoute();
    if (!r || !r.line || i == null || !r.line.points[i]) return;
    pushHistory();
    removePoint(r.line, i);
    if (!r.line.points.length) { r.line = null; renderForm(); }
    S.selPt = null; S.hoverPt = null;
    renderList(); renderSvg(); updateStatus(); updateHint();
  }
  // Retire plusieurs points d'un coup (Suppr sur une sélection) : une seule entrée d'annulation, relais et nœuds renumérotés
  function deleteSelection() {
    const r = selRoute(), idx = S.selPts.slice().filter(i => r && r.line && r.line.points[i]);
    if (!r || !idx.length) return;
    pushHistory();
    for (const i of idx.sort((a, b) => b - a)) removePoint(r.line, i);
    if (!r.line.points.length) { r.line = null; renderForm(); }
    S.selPt = null; S.hoverPt = null;
    renderList(); renderSvg(); updateStatus(); updateHint();
    toast(idx.length + ' points retirés');
  }
  // ----- glisser une poignée -----
  // auto : devient lisse, l'autre poignée figée à sa valeur effective (alignée) ; lisse : l'opposée reste alignée et garde sa
  // longueur ; symétrique : l'opposée en miroir ; angle : seule la poignée tirée bouge. Alt : indépendante, le nœud devient angle.
  // Pendant le glisser la courbe est recalculée localement à partir des segments du serveur (S.local) : pas de requête.
  function startHandle(side) {
    const r = selRoute(), i = S.selPt;
    if (!r || !r.line || i == null || !r.line.points[i]) return null;
    const l = r.line, segs = freshSegs(r), nd = getNode(l, i);
    const eff = effHandles(l, i, segs);
    const other = side === 'in' ? 'out' : 'in';
    const base = nd ? { in: nd.in, out: nd.out } : eff;
    return { r, i, side, other, base, otherLen: base[other] ? lenPx(base[other]) : 0, segs: segs ? JSON.parse(JSON.stringify(segs)) : null };
  }
  function dragHandle(d, ev) {
    const l = d.r.line; if (!l || !l.points[d.i]) return;
    const p = l.points[d.i], [x, y] = toNorm(ev);
    const v = fromPx(toPx([x - p[0], y - p[1]]));
    let nd = getNode(l, d.i);
    if (!nd) nd = putNode(l, { at: d.i, type: 'smooth', in: d.base.in, out: d.base.out }); // auto -> lisse
    if (ev.altKey) nd.type = 'corner';
    nd[d.side] = v;
    const n = l.points.length, hasOther = d.other === 'in' ? d.i > 0 : d.i < n - 1;
    if (hasOther && nd.type === 'symmetric') nd[d.other] = fromPx(toPx(v).map(c => -c));
    else if (hasOther && nd.type === 'smooth') {
      const pv = toPx(v), pl = Math.hypot(pv[0], pv[1]);
      if (pl > 1e-9) nd[d.other] = fromPx(pv.map(c => -c / pl * d.otherLen)); // sinon : direction inchangée
    }
    // courbe locale : seuls les segments voisins du nœud changent (les poignées d'un nœud ne touchent pas l'auto des voisins)
    if (d.segs) {
      const [a, b] = groupOf(l, d.i);
      const so = d.segs.find(q => q.from === b), si = d.segs.find(q => q.to === a);
      if (so) so.c1 = [so.p0[0] + (nd.out ? nd.out[0] : 0), so.p0[1] + (nd.out ? nd.out[1] : 0)];
      if (si) si.c2 = [si.p1[0] + (nd.in ? nd.in[0] : 0), si.p1[1] + (nd.in ? nd.in[1] : 0)];
      S.local = { id: d.r.id, key: lineKey(l), segs: d.segs, d: segsD(d.segs) };
      S.dragHandle = true;
    }
    scheduleSvg(); updateStatus();
  }

  // ----- outils sur le tracé : Simplifier…, Départ commun avec… -----
  // Un panneau (S.tool, el.toolBox en tête de la fiche) montre un aperçu sur la photo (S.tool.preview) avant d'appliquer ;
  // Échap annule, Entrée applique, un seul pas d'annulation. Pendant qu'il est ouvert la photo n'est plus modifiable.
  const fmt1 = x => x.toLocaleString('fr-FR', { maximumFractionDigits: 1 });
  function closeTool(refocus) {
    const t = S.tool; if (!t) return;
    S.tool = null; clearTimeout(t.timer);
    el.toolBox.hidden = true; el.toolBox.replaceChildren();
    renderSvg();
    if (refocus) { const b = $(t.opener); if (b) b.focus(); }
  }
  // ouvre le panneau : t = { kind, rid, opener (sélecteur du bouton à refocaliser), apply(), focus (élément) }
  function showTool(t, title, ...kids) {
    closeTool();
    showTab('routes');
    S.tool = t; S.magnet = null;
    el.toolBox.setAttribute('aria-label', title);
    el.toolBox.replaceChildren(h('h3', null, title), ...kids);
    el.toolBox.hidden = false;
    el.tabPanel.routes.scrollTop = 0;
    renderSvg();
    if (t.focus) t.focus.focus();
  }
  const toolButtons = (apply, label) => h('div', { class: 'actions' }, apply, h('button', { class: 'btn', type: 'button', id: 'f-tool-cancel', onclick: () => closeTool(true) }, 'Annuler'));

  function openSimplify() {
    const r = selRoute(); if (!r || !r.line) return;
    if (S.hideLines) return toast('Tracés masqués (H) : appuyez sur H pour les afficher', 'warn');
    const l = r.line;
    if (l.points.length < 3) return toast('Il faut au moins 3 points pour simplifier', 'warn');
    const val = h('span', { class: 'val' }), res = h('p', { class: 'toolres', 'aria-live': 'polite' }, 'Calcul…');
    const slider = h('input', { type: 'range', id: 'f-simpl-tol', min: 0.5, max: 30, step: 0.5, value: S.simplifyTol || 3, 'aria-label': 'Tolérance de simplification, en pixels de la photo',
      oninput: () => { tool.preview = null; apply.disabled = true; val.textContent = fmt1(+slider.value) + ' px'; clearTimeout(tool.timer); tool.timer = setTimeout(run, 120); } });
    const apply = h('button', { class: 'btn primary', type: 'button', id: 'f-simpl-apply', disabled: true, onclick: () => tool.apply() }, 'Appliquer');
    const tool = { kind: 'simplify', rid: r.id, preview: null, opener: '#f-adv', seq: 0, timer: 0, focus: slider, apply: () => {
      const d = tool.res; if (S.tool !== tool || !d || d.points.length >= l.points.length || r.line !== l) return;
      pushHistory();
      l.points = d.points; l.nodes = d.nodes; l.belays = d.belays; // étiquette, cotation imposée, nom, sommet : inchangés
      const n0 = tool.n0;
      closeTool(); S.selPt = null;
      renderAll(); toast(`Tracé simplifié : ${n0} → ${d.points.length} points`);
      const b = $('#f-adv'); if (b) b.focus();
    } };
    tool.n0 = l.points.length;
    async function run() {
      const my = ++tool.seq, t = +slider.value;
      S.simplifyTol = t; val.textContent = fmt1(t) + ' px';
      let d;
      try { d = await jsonPost('/api/simplify', { w: S.W, h: S.H, points: l.points, nodes: l.nodes || [], belays: l.belays, tolerance: t }); } catch (e) {
        if (S.tool === tool && my === tool.seq) res.textContent = 'Simplification impossible : ' + e.message;
        return;
      }
      if (S.tool !== tool || my !== tool.seq) return; // périmé
      tool.res = d; tool.preview = { segs: d.segs, points: d.points, nodes: d.nodes };
      const fewer = d.points.length < l.points.length;
      res.textContent = `${l.points.length} → ${d.points.length} points, écart max ${fmt1(d.max_error)} px photo` + (fewer ? '' : ' : rien à simplifier à cette tolérance');
      apply.disabled = !fewer;
      renderSvg();
    }
    showTool(tool, 'Simplifier le tracé',
      h('label', null, 'Tolérance ', val, slider),
      res,
      h('p', { class: 'note' }, 'Même courbe avec moins de points : l\'écart ne dépasse jamais la tolérance (en pixels de la photo). Extrémités, relais et angles sont conservés ; pastille et cotation ne bougent pas. Aperçu sur la photo : nouveau tracé plein, ancien atténué.'),
      toolButtons(apply));
    val.textContent = fmt1(+slider.value) + ' px';
    run();
  }

  // Départ commun : reprend le début du tracé de l'autre voie, du pied jusqu'au point de sa courbe le plus proche du pied de
  // la voie courante (découpe exacte de Casteljau), puis enchaîne avec le tracé courant (son pied est remplacé par ce point).
  // Renvoie { line, nPre, off (écart pied -> point repris, px photo), joint } ou { error }.
  function buildCommon(r, o, segsO, segsR) {
    const lo = o.line, lr = r.line, foot = lr.points[0];
    if (lr.points.length >= 2 && !segsR) return { error: 'Impossible de calculer la courbe de cette voie.' };
    const hit = nearestOnCurve(segsO, foot[0] * S.W, foot[1] * S.H);
    if (!hit) return { error: `La voie ${o.num} n'a pas de tracé exploitable.` };
    const q = segsO[hit.k], t = hit.t;
    const lerp = (a, b) => [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t];
    const A = lerp(q.p0, q.c1), B = lerp(q.c1, q.c2), C = lerp(q.c2, q.p1), D = lerp(A, B), E = lerp(B, C), P = lerp(D, E);
    const Pr = [r4(P[0]), r4(P[1])];
    const dpx = (a, b) => Math.hypot((a[0] - b[0]) * S.W, (a[1] - b[1]) * S.H);
    if (dpx(Pr, lo.points[0]) < 2) return { error: `Le pied de la voie ${r.num} est au plus près du pied de la voie ${o.num} : il n'y a rien à reprendre.` };
    const rel = (a, c) => fromPx(toPx([a[0] - c[0], a[1] - c[1]]));
    // coupe : au point d'une extrémité du segment si on y tombe (< 0,5 px), sinon de Casteljau au milieu du segment
    let e, split = false;
    if (dpx(Pr, q.p0) < 0.5) e = q.from; else if (dpx(Pr, q.p1) < 0.5) e = q.to; else { e = q.from; split = true; }
    const [ga] = groupOf(lo, e), effE = effHandles(lo, e, segsO);
    const prefixPts = lo.points.slice(0, e + 1).map(p => p.slice());
    const prefixNodes = (lo.nodes || []).filter(nd => nd.at < ga).map(nd => ({ ...nd, in: nd.in && nd.in.slice(), out: nd.out && nd.out.slice() }));
    let jIn;
    if (split) {
      const nd0 = getNode(lo, e);
      const nd = nd0 ? { ...nd0, in: nd0.in && nd0.in.slice(), out: null } : { at: e, type: 'smooth', in: effE.in, out: null };
      if (nd.type === 'symmetric') nd.type = 'smooth';
      nd.out = rel(A, q.p0);
      if (e === 0) nd.in = null;
      prefixNodes.push(nd);
      prefixPts.push(Pr);
      jIn = rel(D, Pr);
    } else jIn = effE.in;
    const nPre = prefixPts.length, jIdx = nPre - 1, shift = jIdx; // un point de la voie courante d'indice i >= 1 devient i + shift
    const jOut = lr.points.length >= 2 ? effHandles(lr, 0, segsR).out : null;
    // type du nœud de jonction : lisse si les poignées sont alignées et opposées, angle sinon
    let jt = 'corner';
    if (nonZero(jIn) && nonZero(jOut)) {
      const a = toPx(jIn), b = toPx(jOut), la = Math.hypot(a[0], a[1]), lb = Math.hypot(b[0], b[1]);
      if (a[0] * b[0] + a[1] * b[1] < 0 && Math.abs(a[0] * b[1] - a[1] * b[0]) / (la * lb) <= 0.04) jt = 'smooth';
    } else if (!jOut && nonZero(jIn)) jt = 'smooth';
    const join = { at: jIdx, type: jt, in: nonZero(jIn) || jt === 'smooth' ? jIn : null, out: nonZero(jOut) || (jt === 'smooth' && jOut) ? jOut : null };
    const rNodes = (lr.nodes || []).filter(nd => nd.at >= 1).map(nd => ({ ...nd, in: nd.in && nd.in.slice(), out: nd.out && nd.out.slice(), at: nd.at + shift }));
    const points = [...prefixPts, ...lr.points.slice(1).map(p => p.slice())];
    const belays = lr.belays.map(b => ({ at: b.at === 0 ? jIdx : b.at + shift, type: b.type })).sort((a, b) => a.at - b.at);
    const line = { ...lr, points, nodes: [...prefixNodes, join, ...rNodes], belays, label: lr.label || foot.slice() };
    return { line, nPre, off: dpx(foot, Pr), joint: jIdx };
  }
  function openCommon() {
    const r = selRoute(); if (!r || !r.line) return;
    if (S.hideLines) return toast('Tracés masqués (H) : appuyez sur H pour les afficher', 'warn');
    if (!r.line.points.length) return toast('Posez d\'abord le pied de la voie (un clic sur la photo) : le départ commun part de là', 'warn');
    const cands = S.routes.filter(o => o.id !== r.id && o.line && o.line.photo === S.photoId && o.line.points.length);
    const msg = h('p', { class: 'toolres', 'aria-live': 'polite' });
    const apply = h('button', { class: 'btn primary', type: 'button', id: 'f-common-apply', disabled: true, onclick: () => tool.apply() }, 'Appliquer');
    const sel = h('select', { id: 'f-common-sel', 'aria-label': 'Voie avec laquelle partager le départ', onchange: () => compute(+sel.value) },
      h('option', { value: '' }, cands.length ? 'Choisir une voie…' : 'Aucune autre voie tracée sur cette photo'),
      cands.map(o => h('option', { value: o.id, disabled: o.line.points.length < 2 }, `${o.num} — ${o.name || '(sans nom)'}` + (o.line.points.length < 2 ? ' (tracé incomplet)' : ''))));
    const tool = { kind: 'common', rid: r.id, preview: null, opener: '#f-adv', seq: 0, timer: 0, focus: sel, apply: () => {
      const c = tool.cand; if (S.tool !== tool || !c || r.line !== tool.line) return;
      pushHistory();
      Object.assign(r.line, { points: c.line.points, nodes: c.line.nodes, belays: c.line.belays, label: c.line.label });
      closeTool(); S.selPt = null;
      renderAll(); toast('Départ commun appliqué');
      const b = $('#f-adv'); if (b) b.focus();
    } };
    tool.line = r.line;
    async function compute(id) {
      const my = ++tool.seq, o = S.routes.find(x => x.id === id);
      tool.preview = null; tool.cand = null; apply.disabled = true; msg.removeAttribute('role');
      if (!o) { msg.textContent = ''; renderSvg(); return; }
      msg.textContent = 'Calcul…';
      const segsO = o.line && o.line.points.length >= 2 ? await segsOf(o) : null;
      const segsR = r.line.points.length >= 2 ? await segsOf(r) : null;
      if (S.tool !== tool || my !== tool.seq) return;
      const c = segsO ? buildCommon(r, o, segsO, segsR) : { error: `La voie ${o.num} n'a pas de tracé : rien à reprendre.` };
      if (c.error) { msg.textContent = c.error; msg.setAttribute('role', 'alert'); renderSvg(); return; }
      let segs;
      try {
        const item = { ...lineItem({ ...r, line: c.line }), key: 'preview' };
        const sm = await api('/api/smooth', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ w: S.W, h: S.H, lines: [item], text_scale: tscale(photo()) }) });
        segs = sm.preview && sm.preview.segs;
      } catch (e) { msg.textContent = 'Aperçu impossible : ' + e.message; return; }
      if (S.tool !== tool || my !== tool.seq) return;
      tool.cand = c;
      tool.preview = { segs, points: c.line.points, nodes: c.line.nodes, joint: c.joint };
      const n0 = r.line.points.length;
      msg.textContent = `${plural(c.nPre, 'point repris', 'points repris')} de la voie ${o.num}, du pied jusqu'au point le plus proche du pied de la voie ${r.num} (à ${fmt1(c.off)} px), puis le tracé actuel : ${n0} → ${c.line.points.length} points. Les relais de la voie ${o.num} ne sont pas copiés.`;
      apply.disabled = false;
      renderSvg();
    }
    showTool(tool, 'Départ commun',
      h('label', null, 'Partager le départ avec', sel),
      msg,
      h('p', { class: 'note' }, 'Le début du tracé de l\'autre voie est repris à l\'identique (découpe exacte de la courbe), puis le tracé de la voie continue depuis ce point ; son pied est remplacé. La pastille reste où elle est.'),
      toolButtons(apply));
    if (!cands.length) msg.textContent = 'Aucune autre voie n\'a de tracé sur cette photo : rien à reprendre.';
  }

  // ----- type du nœud -----
  // Renvoie le nœud (ou null = auto) qu'il faut écrire pour que le point i prenne ce type SANS changer la forme de la courbe :
  // les poignées effectives sont figées (symétrique : longueurs moyennées ; lisse : alignées sur la poignée « out »).
  function nodeFor(l, i, type, segs) {
    if (type === 'auto') return null;
    const n = l.points.length, cur = getNode(l, i), eff = effHandles(l, i, segs);
    const needIn = i > 0, needOut = i < n - 1;
    let vin = cur ? cur.in : eff.in, vout = cur ? cur.out : eff.out;
    if (type !== 'corner') {
      if (needIn && !nonZero(vin)) vin = nonZero(eff.in) ? eff.in : fallbackHandle(l, i, 'in');
      if (needOut && !nonZero(vout)) vout = nonZero(eff.out) ? eff.out : fallbackHandle(l, i, 'out');
    }
    if (!needIn) vin = null;
    if (!needOut) vout = null;
    if (type !== 'corner' && vin && vout) {
      const pi = toPx(vin), po = toPx(vout), li = Math.hypot(pi[0], pi[1]), lo = Math.hypot(po[0], po[1]);
      const dir = lo > 0 ? [po[0] / lo, po[1] / lo] : [-pi[0] / li, -pi[1] / li];
      const lin = type === 'symmetric' ? (li + lo) / 2 : li, lout = type === 'symmetric' ? (li + lo) / 2 : lo;
      vin = fromPx([-dir[0] * lin, -dir[1] * lin]); vout = fromPx([dir[0] * lout, dir[1] * lout]);
    }
    if (type === 'corner') { vin = nonZero(vin) ? vin : null; vout = nonZero(vout) ? vout : null; }
    return { at: cur ? cur.at : i, type, in: vin, out: vout };
  }
  // Applique un type à tous les nœuds idxs (une entrée d'annulation) ; removeHandles : angle sans poignée.
  async function setNodeTypes(idxs, type, removeHandles) {
    const r = selRoute();
    if (!r || !r.line || !idxs.length || idxs.some(i => !r.line.points[i])) return toast('Sélectionnez un point de la voie');
    const l = r.line;
    if (l.points.length < 2) return toast('Un nœud demande au moins deux points', 'warn');
    if (S.hideLines) return toast('Tracés masqués (H) : appuyez sur H pour les afficher', 'warn');
    const segs = await segsOf(r);
    if (r.line !== l || selRoute() !== r || JSON.stringify(S.selPts) !== JSON.stringify(idxs)) return; // l'état a changé pendant l'attente du serveur
    const ch = [];
    for (const i of idxs) {
      const cur = getNode(l, i);
      const nd = removeHandles ? { at: cur ? cur.at : i, type: 'corner', in: null, out: null } : nodeFor(l, i, type, segs);
      if (JSON.stringify(nd) !== JSON.stringify(cur)) ch.push({ cur, nd });
    }
    if (!ch.length) return;
    pushHistory();
    for (const c of ch) if (c.cur) dropNode(l, c.cur);
    for (const c of ch) if (c.nd) putNode(l, c.nd);
    renderSvg(); updateStatus(); updateHint();
  }
  // N : type suivant, à partir du type du premier nœud sélectionné, appliqué à tous
  function cycleNodeType(d) {
    const r = selRoute(), idx = S.selPts.slice();
    if (!r || !r.line || !idx.length || !r.line.points[idx[0]]) return toast('Sélectionnez un point de la voie');
    const t = nodeType(r.line, idx[0]), nt = NODE_TYPES[(NODE_TYPES.indexOf(t) + d + NODE_TYPES.length) % NODE_TYPES.length];
    setNodeTypes(idx, nt).then(() => { if (idx.every(i => nodeType(r.line || {}, i) === nt)) toast((idx.length > 1 ? idx.length + ' nœuds : ' : 'Nœud : ') + NODE_LABEL[nt].toLowerCase()); });
  }
  // icônes de la barre (SVG en trait, couleur du texte)
  const NODE_ICONS = {
    auto: () => [sv('circle', { cx: 8, cy: 8, r: 4.6 })],
    smooth: () => [sv('rect', { x: 3.4, y: 3.4, width: 9.2, height: 9.2, rx: 3 })],
    symmetric: () => [sv('rect', { x: 3.4, y: 3.4, width: 9.2, height: 9.2, rx: 3 }), sv('circle', { cx: 8, cy: 8, r: 1.6, fill: 'currentColor', stroke: 'none' })],
    corner: () => [sv('path', { d: 'M8 2.6L13.4 8L8 13.4L2.6 8Z', 'stroke-linejoin': 'round' })],
    none: () => [sv('path', { d: 'M2.5 13.5L13.5 2.5' }), sv('circle', { cx: 2.5, cy: 13.5, r: 1.6, fill: 'currentColor' }), sv('circle', { cx: 13.5, cy: 2.5, r: 1.6, fill: 'currentColor' })],
  };
  function initNodeBar() {
    const mk = (key, label, title, fn, type) => h('button', { class: 'btn sm ib nb', type: 'button', 'data-nb': key, 'aria-pressed': type ? 'false' : null, title, 'aria-label': label, onclick: fn },
      sv('svg', { class: 'ico', viewBox: '0 0 16 16', width: 16, height: 16, fill: 'none', stroke: 'currentColor', 'stroke-width': 1.7, 'aria-hidden': 'true' }, ...NODE_ICONS[key]()),
      h('span', { class: 'lb' }, label));
    const hintTxt = { auto: 'tangente automatique', smooth: 'poignées alignées', symmetric: 'poignées alignées et de même longueur', corner: 'poignées indépendantes' };
    el.nodeBtns = NODE_TYPES.map(t => mk(t, NODE_LABEL[t], `${NODE_LABEL[t]} : ${hintTxt[t]} (N : type suivant)`, () => setNodeTypes(S.selPts.slice(), t), true));
    el.nodeNone = mk('none', 'Retirer les poignées', 'Retirer les poignées : angle sans poignées (segment droit)', () => setNodeTypes(S.selPts.slice(), 'corner', true));
    el.nodeNone.querySelector('.lb').hidden = true;
    el.nodeCount = h('span', { class: 'sr', 'aria-live': 'polite' }); // lu par les lecteurs d'écran ; le nombre est visible dans l'indication de la barre
    el.nodeBar.replaceChildren(el.nodeCount, ...el.nodeBtns, el.nodeNone);
  }
  // groupe de boutons visible seulement si au moins un nœud de la voie sélectionnée est sélectionné ; il agit sur tous
  // les nœuds sélectionnés. Types différents : les types présents sont en état « mixed ».
  function syncNodeBar() {
    const r = selRoute(), l = r && r.line, idx = S.selPts;
    const ok = !!(l && l.photo === S.photoId && l.points.length >= 2 && idx.length && idx.every(i => l.points[i]) && photo() && !S.hideLines);
    // boutons de nœud : seulement avec « Outils avancés › Boutons de nœud » ; sinon un petit menu « Nœud ▾ » près du nœud choisi
    const on = ok && S.adv;
    el.nodeBar.hidden = !on;
    el.nodeMenuBox.hidden = !(ok && !S.adv);
    if (!on) return;
    const types = new Set(idx.map(i => nodeType(l, i)));
    for (const b of el.nodeBtns) b.setAttribute('aria-pressed', types.has(b.dataset.nb) ? (types.size > 1 ? 'mixed' : 'true') : 'false');
    el.nodeNone.disabled = idx.every(i => { const nd = getNode(l, i); return nd && nd.type === 'corner' && !(nd.in || nd.out); });
    el.nodeCount.textContent = idx.length > 1 ? idx.length + ' nœuds sélectionnés' : '';
  }

  function toggleBelay(i) {
    const r = selRoute();
    if (!r || !r.line || i == null || !r.line.points[i]) return toast('Survolez ou sélectionnez un point de la voie');
    if (i === r.line.points.length - 1) return toast('Le dernier point est toujours un relais (Maj+B : changer son type)');
    pushHistory();
    const l = r.line;
    l.belays = l.belays.some(b => b.at === i) ? l.belays.filter(b => b.at !== i) : [...l.belays, { at: i, type: '' }].sort((a, b) => a.at - b.at);
    renderSvg(); updateStatus();
  }
  // B sur plusieurs nœuds : si tous (hors dernier point, toujours relais) sont déjà des relais, on les retire tous ; sinon on
  // en fait des relais de tous. Une seule entrée d'annulation.
  function toggleBelaySel() {
    const r = selRoute(); if (!r || !r.line) return;
    const l = r.line, last = l.points.length - 1, idx = S.selPts.filter(i => l.points[i] && i !== last);
    if (!idx.length) return toast('Le dernier point est toujours un relais (Maj+B : changer son type)');
    const all = idx.every(i => l.belays.some(b => b.at === i));
    pushHistory();
    l.belays = all ? l.belays.filter(b => !idx.includes(b.at)) : [...l.belays, ...idx.filter(i => !l.belays.some(b => b.at === i)).map(i => ({ at: i, type: '' }))].sort((a, b) => a.at - b.at);
    renderSvg(); updateStatus();
    toast(all ? idx.length + ' relais retirés' : 'Relais sur ' + idx.length + ' nœuds');
  }
  // Maj+B sur plusieurs nœuds : tous les relais sélectionnés prennent le type qui suit celui du premier d'entre eux
  function cycleBelaySel() {
    const r = selRoute(); if (!r || !r.line) return;
    const l = r.line, rel = S.selPts.filter(i => l.points[i] && belayAt(l, i) !== null);
    if (!rel.length) return toast('Aucun relais dans la sélection (B : en faire des relais)');
    const ids = S.belayTypes.map(b => b.id), eff = belayAt(l, rel[0]) || S.belayDefault;
    const next = ids[(ids.indexOf(eff) + 1) % ids.length];
    pushHistory();
    for (const i of rel) setBelayType(l, i, next === S.belayDefault ? '' : next);
    renderSvg(); updateStatus();
    toast('Relais : ' + belayLabel(next));
  }
  // Maj+B : type de relais suivant (dans l'ordre de la légende) sur le point survolé ou sélectionné ;
  // le type par défaut du thème s'écrit « vide », jamais en dur.
  function cycleBelay(i) {
    const r = selRoute();
    if (!r || !r.line || i == null || !r.line.points[i]) return toast('Survolez ou sélectionnez un point de la voie');
    const cur = belayAt(r.line, i);
    if (cur === null) return toast('Ce point n\'est pas un relais (B : en faire un relais)');
    const ids = S.belayTypes.map(b => b.id);
    const eff = cur || S.belayDefault;
    const next = ids[(ids.indexOf(eff) + 1) % ids.length];
    pushHistory();
    setBelayType(r.line, i, next === S.belayDefault ? '' : next);
    S.selPt = i;
    renderSvg(); updateStatus();
    toast('Relais : ' + belayLabel(next));
  }

  // ----- pointeur -----
  let down = null;
  // Écran tactile : un doigt = comme la souris (toucher = sélectionner ou poser un point, glisser un point, glisser le fond =
  // déplacer la vue) ; deux doigts = pincer pour zoomer ET déplacer la vue. Le geste à deux doigts n'écrit jamais rien.
  let lastTouch = false;
  const COARSE = () => lastTouch || (window.matchMedia && matchMedia('(pointer: coarse)').matches);
  const tpts = new Map();
  let gest = null;
  const stageXY = (x, y) => { const r = el.stage.getBoundingClientRect(); return [x - r.left, y - r.top]; };
  const gestState = () => { const [a, b] = [...tpts.values()]; const [ax, ay] = stageXY(a.x, a.y), [bx, by] = stageXY(b.x, b.y); return { d: Math.max(1, Math.hypot(ax - bx, ay - by)), cx: (ax + bx) / 2, cy: (ay + by) / 2 }; };
  el.stage.addEventListener('pointerdown', ev => {
    lastTouch = ev.pointerType === 'touch' || ev.pointerType === 'pen';
    if (ev.pointerType !== 'touch') return;
    tpts.set(ev.pointerId, { x: ev.clientX, y: ev.clientY });
    if (tpts.size === 1) return;
    // un point ou une étiquette déjà en cours de déplacement garde la main (le 2e doigt est ignoré)
    if (down && down.moved && down.type !== 'pan' && down.type !== 'bg') { ev.stopImmediatePropagation(); return; }
    if (down) { el.stage.classList.remove('panning'); down = null; }
    try { el.stage.setPointerCapture(ev.pointerId); } catch (e) { /* ignoré */ }
    if (tpts.size === 2) { gest = { ...gestState(), v0: { ...S.view } }; }
    ev.stopImmediatePropagation(); ev.preventDefault();
  }, true);
  el.stage.addEventListener('pointermove', ev => {
    if (ev.pointerType !== 'touch' || !tpts.has(ev.pointerId)) return;
    tpts.set(ev.pointerId, { x: ev.clientX, y: ev.clientY });
    if (!gest || tpts.size < 2) return;
    const n = gestState(), v = S.view, k0 = gest.v0;
    const ns = Math.max(Z_MIN, Math.min(Z_MAX, k0.s * n.d / gest.d)), f = ns / k0.s;
    v.s = ns; v.tx = n.cx - (gest.cx - k0.tx) * f; v.ty = n.cy - (gest.cy - k0.ty) * f;
    applyView(); scheduleSvg();
    ev.stopImmediatePropagation(); ev.preventDefault();
  }, true);
  const endTouch = ev => {
    if (ev.pointerType !== 'touch' || !tpts.has(ev.pointerId)) return;
    const wasGesture = !!gest;
    tpts.delete(ev.pointerId);
    if (wasGesture) { if (tpts.size < 2) gest = null; down = null; el.stage.classList.remove('panning'); ev.stopImmediatePropagation(); }
  };
  el.stage.addEventListener('pointerup', endTouch, true);
  el.stage.addEventListener('pointercancel', endTouch, true);
  const panning = () => S.space;
  el.stage.addEventListener('contextmenu', ev => {
    ev.preventDefault();
    if (S.align || S.calib || S.tool) return;
    if (ev.ctrlKey && ev.button === 0) return; // Ctrl + clic (macOS) : sélection multiple, pas un clic droit
    const pt = ev.target.closest && ev.target.closest('[data-pt]');
    if (pt) deletePoint(+pt.dataset.pt);
  });
  el.stage.addEventListener('pointerdown', ev => {
    if (!photo()) return;
    if (ev.button === 2) return;
    el.stage.setPointerCapture(ev.pointerId);
    // alt : Alt (ou Ctrl / Cmd) change de voie quand on clique sur un tracé ; Ctrl / Cmd sert en plus à la sélection multiple
    down = { x: ev.clientX, y: ev.clientY, moved: false, target: ev.target, shift: ev.shiftKey, alt: ev.altKey || ev.ctrlKey || ev.metaKey, ctrl: ev.ctrlKey || ev.metaKey, type: 'bg', ev };
    if (ev.button === 1 || (ev.button === 0 && panning())) {
      ev.preventDefault();
      down.type = 'pan'; down.tx = S.view.tx; down.ty = S.view.ty;
      el.stage.classList.add('panning');
      return;
    }
    if (ev.button !== 0) { down = null; return; }
    if (S.tool) { down.block = true; return; } // un panneau d'outil est ouvert : la photo ne se modifie plus (glisser = déplacer la vue)
    if (S.calib) { down.type = 'calib'; return; } // le clic est traité au relâchement
    if (S.align && curRef()) { down.type = 'align'; down.t0 = curRef().transform.slice(); down.p0 = toNorm(ev); return; }
    const t = ev.target.closest ? ev.target : ev.target.parentNode;
    const pt = t.closest('[data-pt]'), bd = t.closest('[data-badge]'), gt = t.closest('[data-gtag]'), nt = t.closest('[data-ntag]'), hd = t.closest('[data-handle]');
    const m = S.mode;
    if (hd && m !== 'belay' && m !== 'erase') { down.type = 'handle'; down.h = startHandle(hd.dataset.handle); if (!down.h) down = null; }
    else if ((nt || bd || gt) && m !== 'select') { down.type = 'pick'; down.id = +(nt || bd || gt).dataset[nt ? 'ntag' : bd ? 'badge' : 'gtag']; }
    else if (nt) { down.type = 'ntag'; down.id = +nt.dataset.ntag; }
    else if (pt && m === 'belay') { down.type = 'belay-pt'; down.idx = +pt.dataset.pt; }
    else if (pt && m === 'erase') { down.type = 'erase-pt'; down.idx = +pt.dataset.pt; }
    else if (pt) {
      // Ctrl / Cmd + clic : ajoute le nœud à la sélection ou l'en retire (puis, s'il en fait partie, glisser déplace le groupe).
      // Clic simple sur un nœud non sélectionné : sélection unique. Sur un nœud déjà sélectionné : la sélection est gardée
      // (pour glisser le groupe) et se réduit à ce nœud au relâchement si l'on n'a pas glissé.
      down.type = 'pt'; down.idx = +pt.dataset.pt;
      if (down.ctrl) {
        const had = S.selPts.includes(down.idx);
        setSelPts(had ? S.selPts.filter(i => i !== down.idx) : [...S.selPts, down.idx]);
        if (had) down.type = 'noop';
      } else if (!S.selPts.includes(down.idx)) setSelPts([down.idx]);
      else if (S.selPts.length > 1) down.reduce = true;
      renderSvg(); updateHint();
    }
    else if (bd) { down.type = 'badge'; down.id = +bd.dataset.badge; }
    else if (gt) { down.type = 'gtag'; down.id = +gt.dataset.gtag; }
    else if (down.ctrl && m === 'select' && selectableRoute()) { down.type = 'rect'; down.add = ev.shiftKey; } // Ctrl + glisser sur le fond : rectangle de sélection
  });
  // voie sélectionnée dont les nœuds sont sélectionnables (visibles, sur la photo affichée)
  function selectableRoute() {
    const r = selRoute();
    return r && r.line && r.line.photo === S.photoId && r.line.points.length && !S.hideLines && !S.align && !S.calib ? r : null;
  }
  el.stage.addEventListener('pointermove', ev => {
    S.ptr = photo() ? toNorm(ev) : null;
    if (!down) {
      const pt = ev.target.closest && ev.target.closest('[data-pt]');
      const i = pt ? +pt.dataset.pt : null;
      // aimant : anneau sur le nœud d'une autre voie qu'un clic accrocherait (outil Tracer ; pas sur un objet existant, ni Maj / Ctrl / Alt)
      let m = null, ins = null;
      const free = S.ptr && selRoute() && S.mode === 'draw' && !S.tool && !S.hideLines && !S.align && !S.calib && !ev.shiftKey && !ev.ctrlKey && !ev.metaKey && !ev.altKey
        && !(ev.target.closest && ev.target.closest('[data-pt],[data-handle],[data-badge],[data-gtag],[data-ntag]')) && S.ptr[0] >= 0 && S.ptr[0] <= 1 && S.ptr[1] >= 0 && S.ptr[1] <= 1;
      if (free && magnetActive()) m = magnetFind(S.ptr);
      // près du tracé existant : un clic y insérera un point
      if (free && !m) {
        const r = selRoute(), segs = r.line && r.line.points.length >= 2 ? freshSegs(r) : null, hit = segs && nearestOnCurve(segs, S.ptr[0] * S.W, S.ptr[1] * S.H);
        if (hit && hit.dist * S.view.s <= SNAP_PX) {
          const q = segs[hit.k], u = 1 - hit.t, a = u * u * u, b2 = 3 * u * u * hit.t, c = 3 * u * hit.t * hit.t, d = hit.t * hit.t * hit.t;
          ins = [a * q.p0[0] + b2 * q.c1[0] + c * q.c2[0] + d * q.p1[0], a * q.p0[1] + b2 * q.c1[1] + c * q.c2[1] + d * q.p1[1]];
        }
      }
      const mk = m ? m.key : null, was = S.magnet ? S.magnet.key : null;
      if (mk !== was) S.magnet = m;
      const insChanged = (ins ? ins.join() : '') !== (S.insHover ? S.insHover.join() : '');
      S.insHover = ins;
      if (i !== S.hoverPt || mk !== was || insChanged || (S.mode === 'draw' && selRoute())) { S.hoverPt = i; if (S.mode === 'draw') scheduleSvg(); else renderSvg(); }
      return;
    }
    const dx = ev.clientX - down.x, dy = ev.clientY - down.y;
    if (!down.moved && Math.hypot(dx, dy) > (down.ev && down.ev.pointerType === 'touch' ? 9 : 3)) {
      down.moved = true;
      if (down.type === 'pt' || down.type === 'badge' || down.type === 'gtag' || down.type === 'ntag' || down.type === 'align' || down.type === 'handle') { pushHistory(); S.refKey = null; }
      if (down.type === 'pt') down.drag = startPtDrag(down, ev);
    }
    if (!down.moved) return;
    // glisser sur le fond (ou un tracé) déplace la vue ; un simple clic sans
    // bouger ajoute toujours un point (traité au relâchement)
    if (down.type === 'bg') {
      down.type = 'pan'; down.tx = S.view.tx; down.ty = S.view.ty;
      el.stage.classList.add('panning');
    }
    if (down.type === 'pan') {
      S.view.tx = down.tx + dx; S.view.ty = down.ty + dy; applyView();
    } else if (down.type === 'align') {
      const r = curRef(); if (!r) return;
      const [x, y] = toNorm(ev);
      r.transform = [r4(down.t0[0] + x - down.p0[0]), r4(down.t0[1] + y - down.p0[1]), down.t0[2], down.t0[3]];
      applyRef(); renderRefPanel(); updateStatus();
    } else if (down.type === 'handle') {
      dragHandle(down.h, ev);
    } else if (down.type === 'pt') {
      dragPoints(down.drag, ev);
    } else if (down.type === 'rect') {
      drawSelRect(down, ev);
    } else if (down.type === 'badge') {
      const r = route(down.id); if (!r || !r.line) return;
      const [x, y] = toNorm(ev);
      r.line.label = [r4(clamp01(x)), r4(clamp01(y))];
      scheduleSvg(); updateStatus();
    } else if (down.type === 'ntag') {
      const r = route(down.id); if (!r || !r.line) return;
      const f = fractionOnLine(r, toNorm(ev));
      if (f != null) { r.line.name_at = r4(Math.max(0.05, Math.min(0.95, f))); scheduleSvg(); updateStatus(); syncNameAt(r); }
    } else if (down.type === 'gtag') {
      const r = route(down.id); if (!r || !r.line) return;
      const [x, y] = toNorm(ev);
      r.line.grade_pos = [r4(clamp01(x)), r4(clamp01(y))];
      scheduleSvg(); updateStatus();
    }
  });
  // ----- glisser des nœuds -----
  // Un nœud sélectionné entraîne tous les nœuds sélectionnés (bornés ensemble dans la photo, sans déformer le groupe). Les
  // nœuds confondus des autres voies de la photo suivent (« Déplacer ensemble », sauf Alt). Un seul nœud déplacé : aimant.
  function startPtDrag(d, ev) {
    const r = selRoute(); if (!r || !r.line) return null;
    const l = r.line;
    const idxs = S.selPts.includes(d.idx) ? S.selPts.slice() : [d.idx];
    const orig = idxs.map(i => l.points[i].slice());
    const solo = d.ev.altKey || ev.altKey; // Alt : cette voie seulement
    const partners = [];
    if (S.moveTogether && !solo) {
      const others = otherPoints(r.id);
      idxs.forEach((i, kk) => { for (const o of others.get(ptKey(l.points[i])) || []) partners.push({ line: o.r.line, j: o.j, kk, id: o.r.id }); });
    }
    return { r, l, idxs, orig, partners, skip: new Set(partners.map(p => p.id + ':' + p.j)), p0: toNorm(d.ev) };
  }
  function dragPoints(g, ev) {
    if (!g || !g.l || g.r !== selRoute() || g.r.line !== g.l) return;
    const [x, y] = toNorm(ev);
    let dx, dy;
    if (g.idxs.length === 1) {
      // un seul nœud : posé sous le pointeur, borné à la photo, accroché par l'aimant
      let t = [clamp01(x), clamp01(y)];
      S.magnet = null;
      if (magnetActive()) { const m = magnetFind(t, g.skip); if (m) { t = m.pos; S.magnet = m; } }
      dx = t[0] - g.orig[0][0]; dy = t[1] - g.orig[0][1];
    } else {
      // groupe : même décalage pour tous, borné pour que tous restent dans la photo
      const xs = g.orig.map(p => p[0]), ys = g.orig.map(p => p[1]);
      dx = Math.max(-Math.min(...xs), Math.min(1 - Math.max(...xs), x - g.p0[0]));
      dy = Math.max(-Math.min(...ys), Math.min(1 - Math.max(...ys), y - g.p0[1]));
    }
    dx = r4(dx); dy = r4(dy);
    const at = kk => [r4(g.orig[kk][0] + dx), r4(g.orig[kk][1] + dy)];
    g.idxs.forEach((i, kk) => { g.l.points[i] = at(kk); });
    for (const p of g.partners) if (p.line && p.line.points[p.j]) p.line.points[p.j] = at(p.kk);
    scheduleSvg(); updateStatus();
  }
  // rectangle de sélection (Ctrl + glisser sur le fond) : tracé dans la zone de la photo, sélectionne au relâchement
  function drawSelRect(d, ev) {
    const sr = el.stage.getBoundingClientRect();
    const x0 = Math.min(d.x, ev.clientX) - sr.left, y0 = Math.min(d.y, ev.clientY) - sr.top;
    Object.assign(el.selRect.style, { left: x0 + 'px', top: y0 + 'px', width: Math.abs(ev.clientX - d.x) + 'px', height: Math.abs(ev.clientY - d.y) + 'px' });
    el.selRect.hidden = false;
  }
  function endSelRect(d, ev) {
    el.selRect.hidden = true;
    const r = selectableRoute(); if (!r) return;
    const wr = el.world.getBoundingClientRect();
    const nx = cx => (cx - wr.left) / wr.width, ny = cy => (cy - wr.top) / wr.height;
    const x0 = Math.min(nx(d.x), nx(ev.clientX)), x1 = Math.max(nx(d.x), nx(ev.clientX)), y0 = Math.min(ny(d.y), ny(ev.clientY)), y1 = Math.max(ny(d.y), ny(ev.clientY));
    const inside = r.line.points.map((p, i) => (p[0] >= x0 && p[0] <= x1 && p[1] >= y0 && p[1] <= y1 ? i : -1)).filter(i => i >= 0);
    setSelPts(d.add ? [...S.selPts, ...inside] : inside);
    renderSvg(); updateHint();
  }
  // fraction (0..1) de la longueur du tracé lissé la plus proche du point normalisé p :
  // on projette sur le chemin affiché (le navigateur sait mesurer un chemin SVG ; la
  // géométrie, elle, reste calculée par le serveur).
  function fractionOnLine(r, p) {
    const path = el.ov.querySelector('path[data-line="' + r.id + '"]');
    if (!path || !path.getTotalLength) return null;
    const total = path.getTotalLength();
    if (!(total > 0)) return null;
    const x = p[0] * S.W, y = p[1] * S.H;
    let best = 0, bd = Infinity;
    const n = 400;
    for (let i = 0; i <= n; i++) {
      const q = path.getPointAtLength(total * i / n);
      const d = (q.x - x) ** 2 + (q.y - y) ** 2;
      if (d < bd) { bd = d; best = i / n; }
    }
    return best;
  }
  function syncNameAt(r) { const i = $('#f-nameat'); if (i && r.line.name_at) i.value = r.line.name_at; }
  const endPointer = ev => {
    el.stage.classList.remove('panning');
    const d = down; down = null;
    if (!d) return;
    if (d.block) return;
    if (d.type === 'noop') return;
    if (d.type === 'rect') {
      if (d.moved) { endSelRect(d, ev); return; }
      // Ctrl + clic sans glisser : sur le tracé d'une autre voie, la sélectionne ; ailleurs, vide la sélection de nœuds
      const t0 = d.target.closest ? d.target : d.target.parentNode, hit0 = t0.closest('[data-route]');
      if (hit0 && +hit0.dataset.route !== S.sel) { selectRoute(+hit0.dataset.route); return; }
      if (hit0 && +hit0.dataset.route === S.sel) pickPitchAt(d); // grande voie : le morceau cliqué sélectionne sa longueur
      setSelPts([]); S.magnet = null; renderSvg(); updateHint();
      return;
    }
    if (d.type === 'pt') {
      if (!d.moved && d.reduce) setSelPts([d.idx]);
      S.magnet = null; renderSvg(); updateHint();
      // outil Tracer : cliquer le dernier point (le second clic d'un double-clic) termine le tracé
      const r = selRoute();
      if (!d.moved && S.mode === 'draw' && r && r.line && r.line.points.length >= 2 && d.idx === r.line.points.length - 1) finishDraw();
      return;
    }
    if (d.type === 'handle') { S.dragHandle = false; renderSvg(); updateHint(); return; }
    if (d.type === 'badge' || d.type === 'gtag' || d.type === 'ntag') {
      if (!d.moved) selectRoute(d.id); else { renderForm(); renderSvg(); }
      return;
    }
    if (d.type === 'align') return;
    if (d.type === 'calib') { if (!d.moved) calibClick(d.ev); return; }
    if (d.type === 'belay-pt') { if (!d.moved) belayClick(d.idx); return; }
    if (d.type === 'erase-pt') { if (!d.moved) eraseClick(d.idx); return; }
    if (d.type === 'pick') { if (!d.moved) selectRoute(d.id); return; }
    if (d.type === 'pan' || d.moved) return;
    // clic sur le fond ou sur un tracé
    const t = d.target.closest ? d.target : d.target.parentNode;
    const hit = t.closest('[data-route]'), hitId = hit ? +hit.dataset.route : null;
    if (S.hideLines && S.mode !== 'select') return toast('Tracés masqués (H) : appuyez sur H pour les afficher', 'warn');
    switch (S.mode) {
      case 'draw': {
        if (S.hideLines) return toast('Tracés masqués (H) : appuyez sur H pour les afficher', 'warn');
        if (S.sel == null) { askRoute(); return; }
        addPoint(d.ev, false, true).then(res => { if (res === 'dbl') finishDraw(); });
        return;
      }
      case 'belay': {
        if (S.sel == null || (hitId != null && hitId !== S.sel)) { if (hitId != null) selectRoute(hitId); return; }
        const r = selRoute();
        if (hitId == null || !r || !r.line || r.line.points.length < 2) return;
        const [x, y] = toNorm(d.ev);
        segsOf(r).then(segs => {
          if (!segs || selRoute() !== r) return;
          const h2 = nearestOnCurve(segs, x * S.W, y * S.H);
          if (!h2 || h2.dist * S.view.s > SNAP_PX) return;
          insertOnCurve(r, segs, h2);
          const at = S.selPt;
          if (at != null && at < r.line.points.length - 1) { r.line.belays = [...r.line.belays, { at, type: S.belayPick }].sort((a, b) => a.at - b.at); }
          renderSvg(); renderForm(); updateStatus(); toast('Point relais posé');
        });
        return;
      }
      case 'erase': {
        if (hitId != null && hitId !== S.sel) selectRoute(hitId);
        return;
      }
      default: {
        // outil Sélection : jamais d'ajout de point par un simple clic
        if (hitId != null) { if (hitId !== S.sel) selectRoute(hitId); else if (d.shift) shiftInsert(d); else pickPitchAt(d); return; }
        if (d.shift && S.sel != null) { shiftInsert(d); return; }
        if (S.selPts.length) { setSelPts([]); S.magnet = null; renderSvg(); updateHint(); return; }
        if (S.sel != null) deselect();
      }
    }
  };
  // Maj+clic (outil Sélection) : insère un point sur la voie choisie
  function shiftInsert(d) {
    if (S.hideLines) return toast('Tracés masqués (H) : appuyez sur H pour les afficher', 'warn');
    if (S.sel == null) return;
    addPoint(d.ev, true, false);
  }
  el.stage.addEventListener('pointerup', endPointer);
  el.stage.addEventListener('pointercancel', () => { if (S.dragHandle) { S.dragHandle = false; renderSvg(); } down = null; S.magnet = null; el.selRect.hidden = true; el.stage.classList.remove('panning'); });
  el.stage.addEventListener('pointerleave', () => { if ((S.hoverPt != null || S.magnet) && !down) { S.hoverPt = null; S.magnet = null; renderSvg(); } });

  // ----- clavier -----
  function setBuf(b) {
    S.buf = b;
    clearTimeout(S.bufTimer);
    el.bufbox.hidden = !b;
    el.bufbox.textContent = '→ ' + b;
    if (b) S.bufTimer = setTimeout(() => setBuf(''), 3000);
  }
  const endCompare = () => { if (S.refCompare) { S.refCompare = false; applyRef(); } };
  // M maintenu : sans aimant (Ctrl est pris par la sélection multiple, Alt par « cette voie seulement », Maj par l'insertion)
  function setNoMagnet(v) { if (S.noMagnet === v) return; S.noMagnet = v; if (v && S.magnet) { S.magnet = null; renderSvg(); } }
  document.addEventListener('keyup', ev => {
    if (ev.code === 'Space') { S.space = false; el.stage.classList.remove('pan'); }
    if (ev.key === 'c' || ev.key === 'C') endCompare();
    if (ev.key === 'm' || ev.key === 'M') setNoMagnet(false);
  });
  window.addEventListener('blur', () => { S.space = false; el.stage.classList.remove('pan'); endCompare(); setNoMagnet(false); });
  document.addEventListener('keydown', ev => {
    if ($('.modal.dlg')) return; // une boîte de dialogue est ouverte : elle gère ses touches
    const mod = ev.ctrlKey || ev.metaKey;
    const k = ev.key;
    if (mod && (k === 's' || k === 'S')) { ev.preventDefault(); save(); return; }
    if (S.tool) { // un panneau d'outil est ouvert : Échap annule, Entrée applique (depuis le curseur), les autres raccourcis sont inactifs
      if (k === 'Escape') { ev.preventDefault(); closeTool(true); }
      else if (k === 'Enter' && (ev.target === document.body || (ev.target.type === 'range'))) { ev.preventDefault(); S.tool.apply(); }
      return;
    }
    if (isTyping(ev.target)) { if (k === 'Escape') ev.target.blur(); return; }
    if (mod && !ev.shiftKey && !ev.altKey && (k === 'a' || k === 'A')) { // Ctrl+A : tous les nœuds de la voie sélectionnée
      const r = selRoute();
      if (!r || !r.line || !r.line.points.length) return;
      ev.preventDefault();
      if (S.hideLines) return toast('Tracés masqués (H) : appuyez sur H pour les afficher', 'warn');
      if (!selectableRoute()) return;
      setSelPts(r.line.points.map((_, i) => i)); renderSvg(); updateHint();
      return;
    }
    if (mod && (k === 'z' || k === 'Z')) { ev.preventDefault(); ev.shiftKey ? redo() : undo(); return; }
    if (mod && (k === 'y' || k === 'Y')) { ev.preventDefault(); redo(); return; }
    // [ et ] : sur clavier AZERTY ils s'obtiennent avec AltGr (Ctrl+Alt)
    if ((k === '[' || k === ']') && !ev.metaKey && !(ev.ctrlKey && !ev.altKey)) { ev.preventDefault(); stepOpacity(k === ']' ? 0.1 : -0.1); return; }
    if (mod || ev.altKey) return;
    if ((k === 'm' || k === 'M') && !ev.repeat) { setNoMagnet(true); return; }
    if (ev.code === 'Space') { ev.preventDefault(); S.space = true; el.stage.classList.add('pan'); return; }
    if (k === '/') { ev.preventDefault(); if (S.sel != null) deselect(); showTab('routes'); el.filter.focus(); el.filter.select(); return; }
    if (k === 'Escape') {
      if (S.calib || S.align) { leaveModes(); return; }
      if (S.mode === 'draw') { finishDraw(true); return; }
      if (S.mode !== 'select' && !S.buf) { setMode('select'); return; }
      if (S.buf) setBuf(''); else if (S.selPts.length) { S.selPt = null; renderSvg(); updateHint(); } else if (S.sel != null) deselect();
      return;
    }
    if (k === 'Enter') {
      if (S.buf) {
        const q = S.buf.toLowerCase();
        const r = S.routes.find(x => String(x.num).toLowerCase() === q);
        setBuf('');
        if (r) selectRoute(r.id); else toast('Pas de voie numéro ' + q);
      } else if (S.mode === 'draw') finishDraw();
      return;
    }
    if (k === 'Backspace' && S.buf) { ev.preventDefault(); setBuf(S.buf.slice(0, -1)); return; }
    if (S.hideLines && (k === 'Delete' || k === 'Backspace' || k === 'b' || k === 'B' || k === 'g' || k === 'G' || k === 'n' || k === 'N')) {
      ev.preventDefault(); return toast('Tracés masqués (H) : appuyez sur H pour les afficher', 'warn');
    }
    if (k === 'Delete' || k === 'Backspace') {
      ev.preventDefault();
      if (S.selPts.length > 1) deleteSelection(); else deletePoint(S.hoverPt != null ? S.hoverPt : S.selPt);
      return;
    }
    if (k === 'ArrowDown' || k === 'ArrowUp') {
      ev.preventDefault();
      if (!S.routes.length) return;
      const i = S.routes.findIndex(r => r.id === S.sel);
      const j = i < 0 ? (k === 'ArrowDown' ? 0 : S.routes.length - 1) : Math.max(0, Math.min(S.routes.length - 1, i + (k === 'ArrowDown' ? 1 : -1)));
      selectRoute(S.routes[j].id);
      return;
    }
    if (/^[0-9]$/.test(k) || (S.buf && /^[a-zA-Z'’]$/.test(k))) { setBuf(S.buf + k); return; }
    // outils de la photo : S Sélection, T Tracer, R Relais, E Gomme (G, N, B, M, V, C, A, H, F, P étaient déjà pris)
    const goTool = { s: 'select', t: 'draw', r: 'belay', e: 'erase' }[k.toLowerCase()];
    if (goTool && k.length === 1 && photo()) { if (S.mode !== goTool) setMode(goTool); return; }
    if (k === 'v' || k === 'V') { toggleRefVisible(); return; }
    if (k === 'h' || k === 'H') { toggleHideLines(); return; }
    if (k === 'a' || k === 'A') { toggleAlign(); return; }
    if ((k === 'c' || k === 'C') && curRef()) { if (!S.refCompare) { S.refCompare = true; applyRef(); } return; }
    if (S.align && (k === ',' || k === '.')) { rotateKey(k === '.' ? 0.25 : -0.25); return; }
    if (k === 'g' || k === 'G') { resetGradePos(); return; }
    if (k === 'b' || k === 'B') {
      if (S.selPts.length > 1) { if (ev.shiftKey) cycleBelaySel(); else toggleBelaySel(); return; }
      const i = S.hoverPt != null ? S.hoverPt : S.selPt; if (ev.shiftKey) cycleBelay(i); else toggleBelay(i); return;
    }
    if (k === 'n' || k === 'N') { cycleNodeType(ev.shiftKey ? -1 : 1); return; }
    if (k === 'f' || k === 'F') { fit(); return; }
    if (k === '+' || k === '=') { zoomBy(1.3); return; }
    if (k === '-') { zoomBy(1 / 1.3); return; }
  });

  // ----- images de référence (calques de calage) -----
  const CALIB_STEPS = [
    'Calage 2 points (1/4) : cliquez le point A sur la RÉFÉRENCE',
    'Calage 2 points (2/4) : cliquez le MÊME point A sur la PHOTO',
    'Calage 2 points (3/4) : cliquez le point B sur la RÉFÉRENCE',
    'Calage 2 points (4/4) : cliquez le MÊME point B sur la PHOTO',
  ];
  const curRef = () => { const p = photo(); return (p && S.refSel != null && p.references.find(r => r.rid === S.refSel)) || null; };
  const refG = r => ({ W: S.W, H: S.H, aspect: (r.w && r.h) ? r.w / r.h : 1 });
  const refName = (r, i) => r.label || (r.file.split('/').pop() || `Référence ${i + 1}`);

  // dessine la référence sous les tracés, dans le même conteneur zoom/pan (la photo)
  function applyRef() {
    const r = curRef();
    if (!r || !(S.refVisible || S.refCompare)) { el.ref.style.display = 'none'; return; }
    if (el.ref.dataset.rid !== String(r.rid)) { el.ref.dataset.rid = r.rid; el.ref.src = r.url; }
    const g = refG(r), h2 = g.W / g.aspect, t = r.transform;
    Object.assign(el.ref.style, {
      display: 'block', width: g.W + 'px', height: h2 + 'px',
      transform: `translate(${t[0] * g.W + (t[2] - 1) * g.W / 2}px, ${t[1] * g.H + (t[2] - 1) * h2 / 2}px) rotate(${t[3]}deg) scale(${t[2]})`,
      opacity: S.refCompare ? 1 : r.opacity,
    });
  }
  // sortie des modes si plus de référence sélectionnée, puis rafraîchissement
  function refSync() {
    if (!curRef()) { S.align = false; S.calib = null; }
    el.stage.classList.toggle('aligning', S.align);
    applyRef(); renderRefPanel();
  }
  function refChanged() { refSync(); renderSvg(); updateHint(); updateStatus(); }
  // modification d'une référence ; les modifications successives du même champ (< 0,8 s) forment un seul pas d'historique
  function refEdit(key, fn) {
    const r = curRef(); if (!r) return;
    const now = Date.now();
    if (S.refKey !== key || now - S.refT > 800) pushHistory();
    S.refKey = key; S.refT = now;
    fn(r);
    applyRef(); renderRefPanel(); renderSvg(); updateStatus();
  }
  const setT = (r, i, v) => { const t = r.transform.slice(); t[i] = v; r.transform = t; };
  const setTransform = (r, t) => { r.transform = RefMath.round(t); };

  function buildRefPanel() {
    const num = (i, label, step, min) => {
      const inp = h('input', { type: 'number', step, min, title: label, oninput: ev => {
        const v = parseFloat(ev.target.value);
        if (!isFinite(v) || (i === 2 && v < 0.02)) return;
        refEdit('t' + i, r => setT(r, i, i === 3 ? Math.round(v * 100) / 100 : Math.round(v * 1e4) / 1e4));
      } });
      el['refT' + i] = inp;
      return h('label', null, label, inp);
    };
    el.refSel = h('select', { title: 'Référence affichée', onchange: ev => { S.refSel = ev.target.value === '' ? null : +ev.target.value; if (S.refSel != null) S.refVisible = true; ev.target.blur(); refChanged(); } });
    el.refLabel = h('input', { type: 'text', placeholder: 'Libellé (facultatif)', oninput: ev => refEdit('label', r => { r.label = ev.target.value; }) });
    el.refOp = h('input', { type: 'range', min: 0, max: 1, step: 0.05, title: 'Opacité ([ et ])', oninput: ev => refEdit('opacity', r => { r.opacity = Math.round(ev.target.value * 100) / 100; }), onchange: ev => ev.target.blur() });
    el.refOpVal = h('span', { class: 'val' });
    el.refShow = h('input', { type: 'checkbox', checked: true, onchange: ev => { S.refVisible = ev.target.checked; ev.target.blur(); refChanged(); } });
    el.refAlign = h('button', { class: 'btn sm', title: 'Caler : glisser pour déplacer la référence (A)', onclick: toggleAlign }, 'Caler');
    el.refCalib = h('button', { class: 'btn sm', title: 'Calage sur 2 points correspondants', onclick: startCalib }, 'Calage 2 points');
    el.refReset = h('button', { class: 'btn sm', title: 'Remettre le calage à l\'identité', onclick: resetRef }, 'Réinitialiser');
    el.refDel = h('button', { class: 'btn sm danger', title: 'Retirer cette référence du secteur (le fichier image est conservé)', onclick: removeRef }, 'Retirer');
    el.refFile = h('input', { type: 'file', accept: 'image/jpeg,image/png', hidden: true, onchange: uploadRef });
    el.refImport = h('button', { class: 'btn sm', onclick: () => { if (!photo()) return toast('Ce secteur n\'a pas de photo', 'warn'); el.refFile.click(); } }, 'Importer une référence');
    el.refBox = h('div', { class: 'refpanel' },
      h('p', { class: 'note', style: { marginTop: 0 } }, 'Une autre image posée sur la photo, à caler pour comparer (touches V, C, A, [ ]).'),
      h('label', null, 'Affichée', el.refSel),
      h('label', { class: 'inline', style: { marginTop: '.75rem' } }, el.refShow, 'Visible (V) · maintenir C : 100 %'),
      h('label', null, 'Libellé', el.refLabel),
      h('label', null, 'Opacité ', el.refOpVal, el.refOp),
      h('div', { class: 'row4' }, num(0, 'Décalage →', 0.001), num(1, 'Décalage ↓', 0.001), num(2, 'Taille', 0.01, 0.02), num(3, 'Rotation °', 0.25)),
      h('div', { class: 'actions' }, el.refAlign, el.refCalib, el.refReset),
      h('div', { class: 'actions' }, el.refImport, el.refDel), el.refFile);
    return el.refBox;
  }
  function renderRefPanel() {
    const p = photo(), r = curRef(), refs = p ? p.references : [];
    const sig = refs.map(x => x.rid + ':' + refName(x, 0)).join('|') + '#' + S.refSel;
    if (el.refSel.dataset.sig !== sig) {
      el.refSel.replaceChildren(h('option', { value: '' }, 'Aucune'), ...refs.map((x, i) => h('option', { value: x.rid }, refName(x, i))));
      el.refSel.dataset.sig = sig;
    }
    el.refSel.value = S.refSel == null ? '' : String(S.refSel);
    const setVal = (inp, v) => { if (document.activeElement !== inp) inp.value = v; };
    setVal(el.refLabel, r ? r.label : '');
    setVal(el.refOp, r ? r.opacity : 0.5);
    el.refOpVal.textContent = r ? Math.round(r.opacity * 100) + ' %' : '';
    el.refShow.checked = S.refVisible;
    for (let i = 0; i < 4; i++) setVal(el['refT' + i], r ? r.transform[i] : '');
    for (const c of [el.refLabel, el.refOp, el.refShow, el.refAlign, el.refCalib, el.refReset, el.refDel, el.refT0, el.refT1, el.refT2, el.refT3]) c.disabled = !r;
    el.refImport.disabled = !p;
    el.refAlign.classList.toggle('active', S.align);
    el.refCalib.classList.toggle('active', !!S.calib);
  }
  function needRef() { if (curRef()) return true; toast('Choisissez ou importez d\'abord une image de référence (onglet Secteur › Image de référence)', 'warn'); return false; }
  function toggleAlign() {
    if (S.align) { S.align = false; refChanged(); return; }
    if (!needRef()) return;
    S.align = true; S.calib = null; S.refVisible = true; refChanged();
  }
  function startCalib() {
    if (S.calib) { S.calib = null; refChanged(); return; }
    if (!needRef()) return;
    S.calib = { step: 0, pts: [] }; S.align = false; S.refVisible = true; refChanged();
  }
  function leaveModes() { S.align = false; S.calib = null; refChanged(); }
  function resetRef() { if (!curRef()) return; pushHistory(); S.refKey = null; curRef().transform = RefMath.IDENTITY.slice(); refChanged(); }
  function removeRef() {
    const r = curRef(); if (!r) return;
    if (!confirm(`Retirer la référence « ${refName(r, 0)} » de ce secteur ?\nLe fichier image n'est pas supprimé.`)) return;
    pushHistory(); S.refKey = null;
    const p = photo(); p.references = p.references.filter(x => x.rid !== r.rid);
    S.refSel = null; refChanged();
  }
  function stepOpacity(d) {
    const r = curRef(); if (!r) return;
    S.refVisible = true;
    refEdit('opacity', x => { x.opacity = Math.max(0, Math.min(1, Math.round((x.opacity + d) * 100) / 100)); });
  }
  function toggleRefVisible() {
    const p = photo();
    if (!p || !p.references.length) return toast('Aucune référence pour cette photo : « Importer une référence »', 'warn');
    if (!curRef()) { S.refSel = p.references[0].rid; S.refVisible = true; } else S.refVisible = !S.refVisible;
    refChanged();
  }
  function rotateKey(d) {
    const r = curRef(); if (!r) return;
    const piv = S.ptr && S.ptr[0] >= 0 && S.ptr[0] <= 1 && S.ptr[1] >= 0 && S.ptr[1] <= 1 ? S.ptr : [0.5, 0.5];
    refEdit('rot', x => setTransform(x, RefMath.rotateAround(x.transform, refG(x), d, piv)));
  }
  // marqueurs temporaires du calage 2 points : carrés orange = points de la référence, ronds cyan = points de la photo
  function calibMarkers(k) {
    const r = curRef();
    if (!S.calib || !r) return [];
    const g = refG(r), out = [];
    const pos = S.calib.pts.map(pt => pt.ref ? RefMath.toPhoto(r.transform, g, pt.ref) : pt.photo);
    for (let i = 0; i + 1 < pos.length; i += 2) {
      out.push(sv('line', {
        x1: pos[i][0] * S.W, y1: pos[i][1] * S.H, x2: pos[i + 1][0] * S.W, y2: pos[i + 1][1] * S.H,
        stroke: '#fff', 'stroke-width': 2 * k, 'stroke-dasharray': `${6 * k} ${4 * k}`, 'pointer-events': 'none',
      }));
    }
    pos.forEach((p, i) => {
      const isRef = i % 2 === 0, x = p[0] * S.W, y = p[1] * S.H, rr = 9 * k, col = isRef ? '#ff8a00' : '#00c8e0';
      out.push(isRef
        ? sv('rect', { x: x - rr, y: y - rr, width: 2 * rr, height: 2 * rr, fill: 'none', stroke: col, 'stroke-width': 3 * k, 'pointer-events': 'none' })
        : sv('circle', { cx: x, cy: y, r: rr, fill: 'none', stroke: col, 'stroke-width': 3 * k, 'pointer-events': 'none' }));
      out.push(sv('text', {
        x: x + 14 * k, y: y - 14 * k, fill: col, stroke: '#000', 'stroke-width': 3 * k,
        'paint-order': 'stroke', 'font-size': 16 * k, 'pointer-events': 'none',
      }, i < 2 ? 'A' : 'B'));
    });
    return out;
  }
  function calibClick(ev) {
    const r = curRef(), st = S.calib; if (!r || !st) return;
    const p = toNorm(ev);
    st.pts.push(st.step % 2 === 0 ? { ref: RefMath.toRef(r.transform, refG(r), p) } : { photo: p });
    st.step++;
    if (st.step < 4) { refChanged(); return; }
    const t = RefMath.align(st.pts[0].ref, st.pts[2].ref, st.pts[1].photo, st.pts[3].photo, refG(r));
    if (!t) { S.calib = { step: 0, pts: [] }; refChanged(); return toast('Calage impossible : les deux points sont confondus', 'err'); }
    pushHistory(); S.refKey = null;
    setTransform(r, t);
    S.calib = null; refChanged();
    toast(`Calage appliqué : échelle ${r.transform[2]}, rotation ${r.transform[3]}°`);
  }

  async function uploadRef(ev) {
    const f = ev.target.files[0]; ev.target.value = '';
    const p = photo();
    if (!f || !p) return;
    await withUpload('Envoi de la référence', async () => {
      const fd = new FormData();
      fd.append('kind', 'reference'); fd.append('mtime', String(S.mtime)); fd.append('file', f);
      toast('Envoi de ' + f.name + '…');
      const res = await api(API + '/photo', { method: 'POST', body: fd });
      pushHistory(); S.refKey = null;
      const r = { rid: uid++, file: res.file, label: f.name.replace(/\.[^.]+$/, ''), url: res.url, w: res.w, h: res.h, opacity: res.opacity, transform: res.transform.slice() };
      p.references.push(r);
      S.refSel = r.rid; S.refVisible = true;
      refChanged();
      toast('Référence ajoutée');
    });
  }

  // ----- enregistrement automatique : conflit, rechargement, envoi de photos (l'envoi lui-même : snapshot() et send(), plus haut) -----
  // Fichier modifié ailleurs : plus aucun enregistrement tant que l'utilisateur n'a pas choisi (jamais d'écrasement, jamais de boucle).
  function showConflict() {
    el.banner.replaceChildren(Autosave.conflictBar('secteur', reloadFromDisk, keepMine));
    updateStatus();
  }
  async function reloadFromDisk() {
    if (AS.hasUnsaved() && !await dialog({ title: 'Recharger depuis le disque ?', confirm: 'Abandonner mes modifications', danger: true,
      body: [h('p', null, 'Vos modifications de ce secteur qui ne sont pas enregistrées seront perdues : c\'est la version qui est sur le disque qui sera affichée.')] })) return;
    try {
      const d = await api(API);
      loadFrom(d);
      S.savedP = payload(); S.savedKey = keyOf(S.savedP); S.undo = []; S.redo = []; S.sel = null; S.selPt = null; S.guideDone = false;
      if (!S.photos.some(p => p.id === S.photoId)) S.photoId = S.photos[0] && S.photos[0].id;
      el.banner.replaceChildren(); AS.clearConflict(); loadPhoto(); renderAll(); toast('Secteur rechargé');
    } catch (e) { toast('Rechargement impossible : ' + e.message, 'err'); }
  }
  // ce qui est sur le disque et que « Garder ma version » remplacerait (voie par voie, par identité : nom puis tracé)
  function diffWithDisk(d) {
    const lines = Autosave.diffFields(
      { name: d.name, description: d.description || '', approach: d.approach || '', orientation: d.orientation || '', warning: d.warning || '' },
      { name: S.name, description: S.description, approach: S.approach, orientation: S.orientation, warning: S.warning },
      { name: 'Nom du secteur', description: 'Description du secteur', approach: 'Approche', orientation: 'Orientation', warning: 'Interdiction du secteur' });
    // appariement par identité de voie (nom, puis tracé), pas par numéro : après une renumérotation, comparer par numéro
    // listerait presque toutes les voies. En dernier recours seulement, le même numéro.
    const labels = { name: 'nom', grade: 'cotation', description: 'description', status: 'statut', length: 'longueur', warning: 'interdiction' };
    const norm = v => String(v == null ? '' : v).trim().toLowerCase();
    const lineKey = r => (r.line && r.line.points ? JSON.stringify(r.line.points) : '');
    const free = new Set(S.routes), pairs = [], lost = [];
    const take = (dr, pick) => { const m = [...free].filter(pick); if (m.length === 1) { free.delete(m[0]); pairs.push([dr, m[0]]); return true; } return false; };
    const steps = [
      (dr, m) => norm(m.name) !== '' && norm(m.name) === norm(dr.name) && lineKey(m) !== '' && lineKey(m) === lineKey(dr),
      (dr, m) => norm(m.name) !== '' && norm(m.name) === norm(dr.name),
      (dr, m) => lineKey(m) !== '' && lineKey(m) === lineKey(dr),
      (dr, m) => String(m.num) === String(dr.num),
    ];
    let todo = d.routes.slice();
    for (const f of steps) { todo = todo.filter(dr => !take(dr, m => f(dr, m))); }
    lost.push(...todo);
    const renum = pairs.filter(([dr, m]) => String(dr.num) !== String(m.num)).length;
    if (renum) lines.push(renum > 1 ? renum + ' voies renumérotées (même voie, autre numéro sur le disque)' : '1 voie renumérotée (même voie, autre numéro sur le disque)');
    for (const [dr, m] of pairs) {
      const ch = Object.entries(labels).filter(([k]) => String(dr[k] == null ? '' : dr[k]) !== String(m[k] == null ? '' : m[k])).map(([, l]) => l);
      if (JSON.stringify(dr.openers || []) !== JSON.stringify(m.openers || [])) ch.push('ouvreurs');
      if (JSON.stringify(dr.line || null) !== JSON.stringify(m.line || null)) ch.push('tracé');
      if (JSON.stringify((dr.pitches || []).map(p => [p.grade, p.length])) !== JSON.stringify((m.pitches || []).map(p => [p.grade, p.length]))) ch.push('longueurs');
      if (ch.length) lines.push('Voie ' + m.num + ' « ' + (m.name || dr.name || 'sans nom') + ' » : ' + (ch.length > 1 ? 'différences' : 'différence') + ' (' + ch.join(', ') + ')');
    }
    for (const dr of lost) lines.push('Voie ' + dr.num + ' « ' + (dr.name || 'sans nom') + ' » : sur le disque seulement, elle sera supprimée');
    for (const r of free) lines.push('Voie ' + r.num + ' « ' + (r.name || 'sans nom') + ' » : ajoutée chez vous, elle sera créée');
    const dp = new Set(d.photos.map(p => p.id)), mp = new Set(S.photos.map(p => p.id));
    for (const id of dp) if (!mp.has(id)) lines.push('Photo « ' + id + ' » : sur le disque seulement, elle sera retirée du secteur');
    return lines;
  }
  async function keepMine() {
    let d;
    try { d = await api(API); } catch (e) { return toast('Lecture du disque impossible : ' + e.message, 'err'); }
    if (!await Autosave.keepDialog(diffWithDisk(d))) return;
    // les positions des voies dans le fichier ont pu changer : on ne garde que celles qui désignent encore la même voie
    const sameAt = (list, i, key, val) => list[i] && String(list[i][key]) === String(val);
    for (const r of S.routes) {
      const o = S.origById.get(r.id), sr = o != null ? S.savedP.routes[o] : null;
      if (o == null || !sr || !sameAt(d.routes, o, 'num', sr.num)) { S.origById.delete(r.id); for (const pi of r.pitches || []) S.pitchOrig.delete(pi.pid); }
    }
    for (const il of S.illustrations) { const o = S.illOrig.get(il.iid); if (o == null || !sameAt(d.illustrations, o, 'file', il.file)) S.illOrig.delete(il.iid); }
    for (const p of S.photos) {
      const dp = d.photos.find(x => x.id === p.id);
      for (const rf of p.references) { const o = S.refOrig.get(rf.rid); if (!dp || o == null || !sameAt(dp.references || [], o, 'file', rf.file)) S.refOrig.delete(rf.rid); }
    }
    S.mtime = d.mtime; S.savedKey = ''; // tout est renvoyé
    el.banner.replaceChildren(); AS.clearConflict(); toast('Votre version remplace celle du disque');
  }
  // modification externe : surveillance légère de la date du fichier (sans jamais confondre avec nos propres enregistrements)
  async function pollExternal() {
    if (document.hidden || S.sending || AS.inConflict()) return;
    const seq = S.seq;
    try {
      const d = await api(API);
      if (S.sending || S.seq !== seq || AS.inConflict()) return; // un enregistrement a eu lieu pendant la lecture
      if (d.mtime !== S.mtime) AS.setConflict('Le secteur a été modifié en dehors de cet écran.');
    } catch (e) { /* serveur arrêté ou fichier en cours d'écriture */ }
  }
  setInterval(pollExternal, 4000);
  window.addEventListener('focus', pollExternal);

  // Ajout d'une photo (bouton, zone de dépôt, glisser-déposer) : elle est tout de suite dans le fichier du secteur
  async function uploadPhotoFile(f) {
    if (!f) return;
    if (!/^image\/(jpeg|png)$/.test(f.type) && !/\.(jpe?g|png)$/i.test(f.name)) return toast('« ' + f.name + ' » n\'est pas une photo JPEG ou PNG.', 'warn');
    await withUpload('Ajout de la photo', async () => {
      const fd = new FormData();
      fd.append('mtime', String(S.mtime)); fd.append('file', f);
      toast('Envoi de ' + f.name + '…');
      const res = await api(API + '/photo', { method: 'POST', body: fd });
      const have = new Set(S.photos.map(p => p.id));
      const added = wrapPhotos(res.photos.filter(p => !have.has(p.id)));
      S.photos = [...S.photos, ...added];
      // la photo est déjà dans le fichier : elle fait partie de l'état enregistré
      for (const p of added) { S.savedP.photos.push(photoPayload(p)); S.savedP.photo_order.push(p.id); }
      S.savedKey = keyOf(S.savedP);
      S.mtime = res.mtime;
      S.photoId = S.photos[S.photos.length - 1].id;
      S.refSel = null; S.align = false; S.calib = null;
      if (S.sel != null) { S.sel = null; S.selPt = null; }
      loadPhoto(); renderAll();
      toast('Photo ajoutée');
    });
  }

  // ----- démarrage -----
  initNodeBar();
  showTab('routes');
  loadPhoto();
  renderAll();
  window.__topoEditor = { S, payload, snapshot, AS, selectRoute, flush: () => AS.flush(), RefMath, curRef, undo, redo, showTab, setMode, grades }; // pour les tests automatisés
}
