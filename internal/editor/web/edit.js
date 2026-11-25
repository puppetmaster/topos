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

async function api(url, opts) {
  const r = await fetch(url, opts);
  let j = null;
  try { j = await r.json(); } catch (e) { /* corps non JSON */ }
  if (!r.ok) throw Object.assign(new Error((j && j.error) || r.statusText), { status: r.status });
  return j;
}

function toast(msg, kind) {
  let box = $('#toasts');
  if (!box) { box = h('div', { id: 'toasts', 'aria-live': 'polite' }); document.body.append(box); }
  const t = h('div', { class: 'toast ' + (kind || '') }, msg);
  box.append(t);
  setTimeout(() => t.remove(), kind === 'err' ? 7000 : 2600);
}

const isTyping = el => el && (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.tagName === 'SELECT' || el.isContentEditable);

let topo = null; // /api/topo
// L'aperçu du site est sur un autre port (autre origine que l'API d'écriture).
const previewURL = p => location.protocol + '//' + location.hostname + ':' + topo.previewPort + p;

// ---------- navigation de l'éditeur ----------
// Barre de navigation commune à toutes les pages de l'éditeur. Pour ajouter une
// page : une entrée dans NAV (id, libellé, href) et sa fonction dans PAGES, sous la
// clé du segment d'URL — toujours préfixé par « _ » (/edit/_topo, /edit/_theme…) :
// un identifiant de secteur ne commence jamais par « _ », donc aucun conflit avec
// /edit/{secteur}. La page reçoit #app vide et appelle navBar(son id) dans son en-tête.
const NAV = [
  { id: 'secteurs', label: 'Secteurs', href: '/edit' },
  { id: 'topo', label: 'Topo', href: '/edit/_topo' },
  { id: 'theme', label: 'Apparence', href: '/edit/_theme' },
];
// Les pages sont des fichiers web/*.js chargés APRÈS edit.js (voir edit.html) qui
// s'inscrivent ici, de façon synchrone, à leur chargement (topo.js : PAGES['_topo']).
const PAGES = {};
// guard (facultatif) : appelée avec l'adresse visée avant de quitter la page ; false
// annule la navigation (la page peut alors proposer de quitter, puis naviguer elle-même).
function navBar(active, guard) {
  return h('nav', { class: 'mainnav', 'aria-label': 'Sections de l\'éditeur' }, NAV.map(n => h('a', {
    class: 'navlink', href: n.href, 'aria-current': n.id === active ? 'page' : null,
    onclick: guard ? ev => { if (!guard(n.href)) ev.preventDefault(); } : null,
  }, n.label)));
}

// ---------- composants communs : boutons, état, en-tête, menu, aide ----------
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
const siteLink = path => ilink('↗', 'Voir le site', previewURL(path), { c: 'c2', title: 'Voir le site dans un nouvel onglet' });
const pdfLink = () => (topo.pdf ? ilink('⤓', 'Télécharger le PDF', previewURL('/topo.pdf'), { c: 'c2', title: 'Télécharger le PDF du topo' }) : null);
// Indicateur d'état : texte complet, version courte et simple pastille selon la largeur (CSS) ; lu en entier par les lecteurs d'écran.
const STATUS_TEXT = {
  dirty: ['●', 'Modifications non enregistrées', 'Non enregistré'],
  ok: ['✓', 'Enregistré', 'Enregistré'],
  saving: ['…', 'Enregistrement…', 'Enregistrement…'],
  ro: ['⊘', 'Lecture seule', 'Lecture seule'],
};
function statusEl() {
  return h('span', { class: 'status', role: 'status' }, h('span', { class: 'sd', 'aria-hidden': 'true' }), h('span', { class: 'sl', 'aria-hidden': 'true' }),
    h('span', { class: 'ss', 'aria-hidden': 'true' }), h('span', { class: 'sr' }));
}
function setStatus(el, kind) {
  const [g, long, short] = STATUS_TEXT[kind];
  el.className = 'status ' + (kind === 'dirty' || kind === 'ok' ? kind : '');
  el.title = long;
  el.children[0].textContent = g; el.children[1].textContent = long; el.children[2].textContent = short; el.children[3].textContent = long;
}
const undoBtn = fn => ibtn('↶', 'Annuler', { c: 'c1', title: 'Annuler (Ctrl+Z)', onclick: fn });
const redoBtn = fn => ibtn('↷', 'Rétablir', { c: 'c1', title: 'Rétablir (Ctrl+Maj+Z)', onclick: fn });
const saveBtn = fn => h('button', { class: 'btn primary', title: 'Enregistrer (Ctrl+S)', onclick: fn }, 'Enregistrer');

// En-tête commun à toutes les pages, toujours dans le même ordre : marque, onglets, contrôles de la page (o.controls),
// ressort, état, annuler / rétablir, voir le site, [PDF], aperçu PDF (o.pv), enregistrer, aide.
// o : { active, guard, controls[], status, undo, redo, site (chemin sur l'aperçu), pv, save, sector (aide du secteur) }.
function appHeader(o) {
  helpSector = !!o.sector;
  return h('div', { class: 'appbar' }, h('header', { class: 'apphead' },
    h('a', { class: 'brand', href: '/edit', title: 'Tous les secteurs', onclick: o.guard ? ev => { if (!o.guard('/edit')) ev.preventDefault(); } : null }, topo.title),
    navBar(o.active, o.guard),
    o.controls && o.controls.length ? h('div', { class: 'headctl' }, ...o.controls) : null,
    h('span', { class: 'sp' }),
    o.status, o.undo, o.redo,
    siteLink(o.site || '/'), pdfLink(), o.pv, o.save,
    h('button', { class: 'btn icon helpbtn', title: 'Raccourcis clavier (?)', 'aria-label': 'Raccourcis clavier', onclick: () => toggleHelp() }, '?')));
}

// Menu contextuel « ⋯ » : items [{ label, onclick, disabled, danger, title, note (explication visible sous le libellé) } | '-'] ; Échap, clic ailleurs, flèches.
let openMenu = null;
function closeMenu(refocus) {
  if (!openMenu) return;
  const { btn, menu } = openMenu;
  openMenu = null; menu.remove(); btn.setAttribute('aria-expanded', 'false');
  if (refocus) btn.focus();
}
function kebab(label, items) {
  const btn = h('button', { class: 'btn sm icon kebab', title: label, 'aria-label': label, 'aria-haspopup': 'menu', 'aria-expanded': 'false', onclick: ev => {
    ev.stopPropagation();
    if (openMenu && openMenu.btn === btn) return closeMenu(true);
    closeMenu();
    const menu = h('div', { class: 'menu', role: 'menu', 'aria-label': label }, items.map(it => it === '-' ? h('hr', { role: 'separator' }) : h('button', {
      class: 'menuitem' + (it.danger ? ' danger' : ''), role: 'menuitem', disabled: it.disabled, title: it.title, onclick: e => { e.stopPropagation(); closeMenu(); it.onclick(); },
    }, it.label, it.note ? h('span', { class: 'menunote' }, it.note) : null)));
    btn.parentNode.append(menu);
    const r = menu.getBoundingClientRect();
    if (r.bottom > window.innerHeight - 8 && btn.getBoundingClientRect().top > r.height) menu.classList.add('up');
    btn.setAttribute('aria-expanded', 'true');
    openMenu = { btn, menu };
    const first = $('.menuitem:not(:disabled)', menu); if (first) first.focus();
  } }, '⋯');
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
  ['Ctrl+S', 'enregistrer'],
  ['P', 'afficher / masquer l\'aperçu PDF fidèle du brouillon (rendu Typst, sans enregistrer)'],
  ['?', 'afficher / masquer cette aide'],
]];
const HELP_SITES = ['Sites et secteurs', [
  ['+ Site · + Secteur', 'ajouter un site (un topo hérité propose d\'abord de passer au format à sites) ou un secteur dans un site'],
  ['⋯ d\'un site ou d\'un secteur', 'monter, descendre, supprimer (déplacé dans la corbeille : rien n\'est effacé) ; un topo garde au moins un site, un site au moins un secteur'],
  ['Modifier le site', 'page du site (/edit/_site/nom) : description, accès, position, panorama, ordre des secteurs'],
]];
const HELP_SECTOR = [
  ['Tracé', [
    ['Clic sur la photo', 'ajouter un point à la voie sélectionnée (du pied au sommet)'],
    ['Maj + clic', 'insérer un point : près de la courbe, sans la déformer (le nouveau nœud est lisse) ; ailleurs, sur le segment le plus proche'],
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
    ['Aimant (bouton sous la photo)', 'un nœud posé ou déplacé seul s\'accroche à un nœud d\'une autre voie de la photo à moins de 10 px (anneau et numéro de la voie) ; réglage mémorisé'],
    ['M (maintenu)', 'sans aimant, le temps du geste (Ctrl, Alt et Maj ont déjà un autre rôle)'],
    ['Nœud partagé', 'nœud confondu (4 décimales) avec des nœuds d\'autres voies : « Partagé avec 10, 11 » ; relais communs au sommet compris'],
    ['Déplacer ensemble (bouton, actif par défaut)', 'glisser un nœud partagé déplace aussi ceux des autres voies, poignées relatives comprises ; une seule entrée d\'annulation'],
    ['Alt + glisser un nœud', 'ne déplace que cette voie (Alt + clic sur un tracé change toujours de voie ; un clic n\'est pas un glisser)'],
    ['Départ commun avec…', 'dans la fiche de la voie : reprend le début du tracé d\'une autre voie de la photo, avec aperçu avant d\'appliquer'],
    ['Simplifier…', 'dans la fiche de la voie : même courbe avec moins de points, tolérance réglable et aperçu ; Échap annule, Entrée applique'],
  ]],
  ['Voies', [
    ['Numéro puis Entrée', 'sélectionner une voie (ex. 12 ↵)'],
    ['/', 'filtrer la liste des voies (par numéro, nom ou cotation)'],
    ['↑ / ↓', 'voie précédente / suivante'],
    ['Alt + clic sur un tracé', 'sélectionner cette voie'],
    ['Échap', 'désélectionner point, puis voie (retour à la liste)'],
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
    ['A', 'mode Caler : le clic n\'ajoute plus de point, glisser déplace la référence'],
    ['Maj + molette', 'mode Caler : échelle autour du curseur'],
    ['Alt + molette · , · .', 'mode Caler : rotation par pas de 0,25°'],
    ['Échap', 'quitter le mode Caler / le calage 2 points'],
  ]],
];
function closeHelp() { const m = $('.modal.help'); if (m) { m.remove(); if (m._prev && m._prev.focus) m._prev.focus(); } }
function toggleHelp() {
  if ($('.modal.help')) return closeHelp();
  const sections = [...(helpSector ? HELP_SECTOR : []), HELP_COMMON, HELP_SITES];
  const rows = sections.flatMap(([title, list]) => [
    h('tr', { class: 'helpsec' }, h('th', { colspan: 2, scope: 'colgroup' }, title)),
    ...list.map(([a, b]) => h('tr', null, h('td', null, ...a.split(' · ').flatMap((x, i) => [i ? ' ' : '', h('kbd', null, x)])), h('td', null, b))),
  ]);
  const box = h('div', { class: 'box', role: 'dialog', 'aria-modal': 'true', 'aria-label': 'Raccourcis clavier', tabindex: -1 }, h('h2', null, 'Raccourcis clavier'), h('table', null, rows),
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
function dialog(o) {
  return new Promise(resolve => {
    const prev = document.activeElement;
    const inputs = (o.fields || []).map(f => h('input', { type: 'text', value: f.value || '', placeholder: f.placeholder || '', maxlength: f.maxlength || 200,
      autocomplete: 'off', 'aria-label': f.label, oninput: sync, onkeydown: ev => { if (ev.key === 'Enter') { ev.preventDefault(); ok(); } } }));
    const vals = () => inputs.map(i => i.value);
    const okBtn = h('button', { class: 'btn ' + (o.danger ? 'danger solid' : 'primary'), onclick: () => ok() }, o.confirm || 'OK');
    const box = h('div', { class: 'modal dlg', onclick: ev => { if (ev.target === box) done(null); } },
      h('div', { class: 'box ' + (o.wide ? 'medium' : 'small'), role: 'dialog', 'aria-modal': 'true', 'aria-label': o.title },
        h('h2', null, o.title), ...(o.body || []),
        ...(o.fields || []).map((f, i) => h('label', { class: 'dlgfield' }, f.label, inputs[i])),
        h('p', { class: 'dlgactions' }, o.hideCancel ? null : h('button', { class: 'btn', onclick: () => done(null) }, 'Annuler'), okBtn)));
    function sync() { okBtn.disabled = !!(o.valid && !o.valid(vals())); }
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
// Pages : /edit (accueil), /edit/_topo, /edit/_theme, /edit/_site/<site> (page d'un site : « _site » ne peut pas
// être un identifiant de site), /edit/<site>/<secteur>. L'ancienne adresse /edit/<secteur> redirige (voir main).
const enc = encodeURIComponent;
const secURL = (site, slug) => '/edit/' + enc(site) + '/' + enc(slug);
const secAPI = (site, slug) => '/api/site/' + enc(site) + '/sector/' + enc(slug);
const siteURL = slug => '/edit/_site/' + enc(slug);
const siteAPI = slug => '/api/site/' + enc(slug);
const siteOf = slug => (topo.sites || []).find(x => x.slug === slug) || null;
const isLegacy = () => topo.sites.length === 1 && topo.sites[0].implicit; // format hérité : un site implicite
// adresse du site généré (aperçu) : plusieurs sites -> /<site>/…, un seul -> chemins d'avant les sites
const previewSectorPath = (site, slug) => topo.multi ? '/' + enc(site) + '/' + enc(slug) + '.html' : '/secteurs/' + enc(slug) + '.html';
const previewSitePath = site => topo.multi ? '/' + enc(site) + '/index.html' : '/';
// dates de modification attendues par les routes d'ordre et de création de secteurs d'un site
const listTimes = st => ({ topo_mtime: topo.topoMTime, site_mtime: st.mtime });

// ---------- gestion des sites et des secteurs (actions immédiates sur topo.yaml, site.yaml, sectors/) ----------
const jsonPost = (url, body) => api(url, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
async function refreshTopo() { topo = await api('/api/topo'); }
const inSite = (st, text) => topo.multi ? text + ' (site ' + st.name + ')' : text;

// Crée un secteur vide dans le site st ; renvoie son identifiant, ou null (annulé / échec).
async function createSectorFlow(st) {
  const r = await dialog({
    title: 'Nouveau secteur', confirm: 'Créer',
    body: [h('p', { class: 'note' }, 'Un fichier sectors/NN-nom.yaml est créé' + (topo.multi ? ' dans le site « ' + st.name + ' »' : '') + ' (secteur vide) ; ajoutez-y ensuite photos et voies.')],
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
async function moveSectorFlow(st, slug, d) {
  const slugs = st.sectors.map(s => s.slug);
  const i = slugs.indexOf(slug), j = i + d;
  if (i < 0 || j < 0 || j >= slugs.length) return false;
  [slugs[i], slugs[j]] = [slugs[j], slugs[i]];
  try {
    await jsonPost(siteAPI(st.slug) + '/sectors/order', { slugs, ...listTimes(st) });
    await refreshTopo();
    return true;
  } catch (e) { toast('Réordonnancement impossible : ' + e.message, 'err'); return false; }
}

// Déplace le site slug de d rangs ; renvoie true si fait.
async function moveSiteFlow(slug, d) {
  const slugs = topo.sites.map(s => s.slug);
  const i = slugs.indexOf(slug), j = i + d;
  if (i < 0 || j < 0 || j >= slugs.length) return false;
  [slugs[i], slugs[j]] = [slugs[j], slugs[i]];
  try {
    await jsonPost('/api/sites/order', { slugs, topo_mtime: topo.topoMTime });
    await refreshTopo();
    return true;
  } catch (e) { toast('Réordonnancement impossible : ' + e.message, 'err'); return false; }
}

// Crée un site (dossier sites/<slug>/ + un premier secteur) ; renvoie son identifiant, ou null (annulé / échec).
// Un topo hérité doit d'abord être converti (convertFlow) : jamais automatiquement.
async function createSiteFlow(isDirty) {
  if (isLegacy() && !await convertFlow({ isDirty, why: 'Pour ajouter un site, ce topo doit d\'abord passer au format à sites.' })) return null;
  const r = await dialog({
    title: 'Nouveau site', confirm: 'Créer',
    body: [h('p', { class: 'note' }, 'Un site d\'escalade (falaise, massif) regroupe des secteurs. Un dossier sites/nom/ est créé avec son premier secteur ; description, accès, position et panorama se règlent ensuite sur la page du site.')],
    fields: [{ label: 'Nom du site', placeholder: 'ex. Falaise du Moulin', maxlength: 120 }, { label: 'Premier secteur (facultatif)', placeholder: 'Premier secteur', maxlength: 120 }],
    valid: v => v[0].trim() !== '',
  });
  if (!r) return null;
  try {
    const res = await jsonPost('/api/sites', { name: r[0].trim(), sector: r[1].trim(), topo_mtime: topo.topoMTime });
    await refreshTopo();
    toast('Site créé : ' + res.file.replace(/\/sectors\/.*/, '/'));
    return res.site;
  } catch (e) { toast('Création impossible : ' + e.message, 'err'); return null; }
}

// Supprime un site (dossier entier déplacé dans .corbeille/) après saisie de son nom ; renvoie true si fait.
async function deleteSiteFlow(st) {
  if (topo.sites.length <= 1) {
    await dialog({ title: 'Suppression impossible', confirm: 'OK', hideCancel: true, body: [h('p', null, 'Un topo contient au moins un site : créez-en un autre avant de supprimer « ' + st.name + ' ».')] });
    return false;
  }
  const n = st.sectors.length;
  const r = await dialog({
    title: 'Supprimer le site', confirm: 'Supprimer', danger: true,
    body: [
      h('p', null, 'Le dossier ', h('code', null, 'sites/' + st.slug + '/'), ' (' + plural(n, 'secteur', 'secteurs') + ', ' + plural(st.routes || 0, 'voie', 'voies') + ', photos) sera déplacé dans ',
        h('code', null, topo.trashDir + '/'), ' : rien n\'est effacé, vous pouvez le remettre à la main.'),
      h('p', null, 'Pour confirmer, tapez le nom du site : ', h('strong', null, st.name)),
    ],
    fields: [{ label: 'Nom du site', maxlength: 200 }],
    valid: v => v[0] === st.name,
  });
  if (!r) return false;
  try {
    const res = await jsonPost(siteAPI(st.slug) + '/delete', { name: r[0], topo_mtime: topo.topoMTime });
    await refreshTopo();
    toast('Site déplacé dans ' + res.trashed);
    return true;
  } catch (e) { toast('Suppression impossible : ' + e.message, 'err'); return false; }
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
        '). Les voies, les tracés, le site web et le PDF restent identiques.'),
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
(async function main() {
  try { topo = await api('/api/topo'); } catch (e) {
    $('#app').append(h('p', { style: { padding: '2rem' } }, 'Impossible de charger le topo : ' + e.message));
    return;
  }
  const parts = location.pathname.replace(/^\/edit\/?/, '').split('/').filter(Boolean).map(decodeURIComponent);
  const missing = what => $('#app').append(h('p', { style: { padding: '2rem' } }, what + ' — ', h('a', { href: '/edit' }, 'retour')));
  if (!parts.length) { pickerPage(); return; }
  if (parts[0].startsWith('_')) {
    const page = PAGES[parts[0]];
    if (!page || parts.length > 2 || (parts.length === 2 && parts[0] !== '_site')) missing('Page inconnue : ' + parts.join('/'));
    else await page(parts[1]);
    return;
  }
  if (parts.length === 2) { await editorPage(parts[0], parts[1]); return; }
  if (parts.length > 2) { missing('Adresse inconnue'); return; }
  // ancienne adresse /edit/<secteur> : on redirige si le secteur est unique, sinon on propose le choix
  const found = topo.sectors.filter(x => x.slug === parts[0]);
  if (found.length === 1) { location.replace(secURL(found[0].site, found[0].slug)); return; }
  if (found.length > 1) { choicePage(parts[0], found); return; }
  missing('Secteur introuvable : ' + parts[0]);
})();

// Page de choix : l'adresse /edit/<secteur> désigne des secteurs de même identifiant dans plusieurs sites.
function choicePage(slug, found) {
  document.title = 'Quel secteur ? — éditeur';
  const app = $('#app');
  app.className = '';
  app.replaceChildren(h('div', { class: 'shell' }, appHeader({ active: 'secteurs' }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pagewrap' },
      h('h1', null, 'Quel secteur ouvrir ?'),
      h('p', { class: 'helpline' }, 'Plusieurs sites ont un secteur « ' + slug + ' » : cette ancienne adresse ne suffit plus. Choisissez le site.'),
      h('ul', { class: 'choicelist' }, found.map(x => {
        const st = siteOf(x.site);
        return h('li', null, h('a', { class: 'btn', href: secURL(x.site, x.slug) }, h('strong', null, x.name), h('span', { class: 'muted' }, ' — site ' + (st ? st.name : x.site))));
      }))))));
}

// ---------- accueil : sites et secteurs ----------
const plural = (n, one, many) => `${n} ${n > 1 ? many : one}`;
function pickerPage(focus) {
  document.title = 'Éditeur — ' + topo.title;
  const app = $('#app');
  app.className = '';
  const sites = topo.sites, multi = sites.length > 1, nSites = sites.length;
  const tot = topo.sectors.reduce((a, s) => ({ routes: a.routes + s.routes, drawn: a.drawn + s.drawn, photos: a.photos + s.photos }), { routes: 0, drawn: 0, photos: 0 });
  const nSec = topo.sectors.length;
  const redraw = f => pickerPage(f);
  const addSector = async st => { const slug = await createSectorFlow(st); if (slug) location.href = secURL(st.slug, slug); };
  const addSite = async () => {
    const wasLegacy = isLegacy();
    const slug = await createSiteFlow();
    if (slug) location.href = siteURL(slug);
    else if (wasLegacy && !isLegacy()) redraw(); // converti, mais site non créé : l'accueil montre le nouveau format
  };
  const reorderSec = async (st, s, d) => { if (await moveSectorFlow(st, s.slug, d)) redraw({ site: st.slug, slug: s.slug }); };
  const card = (st, s, i) => {
    const n = st.sectors.length;
    return h('article', { class: 'cardwrap', 'data-site': st.slug, 'data-slug': s.slug },
      h('a', { class: 'card', href: secURL(st.slug, s.slug), 'aria-label': 'Ouvrir le secteur ' + s.name + (multi ? ' du site ' + st.name : '') },
        h('div', { class: 'thumb', style: s.cover ? { backgroundImage: `url("${s.cover}")` } : {} }),
        h('div', { class: 'body' },
          h('h3', null, s.name),
          h('div', { class: 'meta' }, plural(s.routes, 'voie', 'voies') + ' · ' + plural(s.photos, 'photo', 'photos'), s.warn ? [' ', warnSign('Interdiction ou avertissement sur ce secteur'), h('span', { class: 'warntxt' }, ' Interdiction')] : null),
          s.routes ? h('div', { class: 'prog' },
            h('div', { class: 'proglabel' }, h('span', null, `${s.drawn}/${s.routes} ${s.routes > 1 ? 'voies tracées' : 'voie tracée'}`), s.drawn < s.routes ? h('span', null, `${s.routes - s.drawn} à tracer`) : h('span', null, '✓')),
            h('div', { class: 'bar', role: 'progressbar', 'aria-label': 'Voies tracées', 'aria-valuemin': 0, 'aria-valuemax': s.routes, 'aria-valuenow': s.drawn },
              h('i', { class: s.drawn >= s.routes ? 'full' : '', style: { width: 100 * s.drawn / s.routes + '%' } }))) : h('div', { class: 'prog proglabel' }, 'Aucune voie pour l\'instant'))),
      h('div', { class: 'cardfoot' }, h('span', null, `Secteur ${i + 1} sur ${n}`),
        kebab('Actions du secteur ' + s.name + (multi ? ' (site ' + st.name + ')' : ''), [
          { label: 'Monter', disabled: i === 0, onclick: () => reorderSec(st, s, -1) },
          { label: 'Descendre', disabled: i === n - 1, onclick: () => reorderSec(st, s, 1) },
          '-',
          { label: 'Supprimer…', danger: true, disabled: n <= 1, note: n <= 1 ? (multi ? 'Un site garde au moins un secteur' : 'Le dernier secteur est conservé') : null,
            onclick: async () => { if (await deleteSectorFlow(st, s)) redraw(); } },
        ])));
  };
  const siteBlock = (st, i) => {
    const n = sites.length;
    const stats = [plural(st.sectors.length, 'secteur', 'secteurs'), plural(st.routes, 'voie', 'voies'), `${st.drawn}/${st.routes} tracées`];
    return h('section', { class: 'siteblock' + (multi ? ' multi' : ''), 'data-site': st.slug, 'aria-labelledby': 'sh-' + st.slug },
      h('header', { class: 'sitehead' },
        h('div', { class: 'sitetitle' },
          h('h2', { id: 'sh-' + st.slug }, h('span', { class: 'sitelabel' }, multi ? 'Site' : 'Site d\'escalade'), h('a', { href: siteURL(st.slug), title: 'Page du site : description, accès, position, panorama' }, st.name)),
          h('p', { class: 'sitestats' }, stats.join(' · '), st.warn ? [' · ', warnSign('Interdiction ou avertissement sur ce site'), h('span', { class: 'warntxt' }, ' Interdiction')] : null)),
        h('div', { class: 'siteacts' },
          h('button', { class: 'btn sm', onclick: () => addSector(st) }, '+ Secteur'),
          h('a', { class: 'btn sm', href: siteURL(st.slug) }, 'Modifier le site'),
          h('span', { class: 'kebabbox' }, kebab('Actions du site ' + st.name, [
            { label: 'Modifier le site', onclick: () => { location.href = siteURL(st.slug); } },
            { label: 'Monter', disabled: i === 0 || st.implicit, onclick: async () => { if (await moveSiteFlow(st.slug, -1)) redraw({ site: st.slug }); } },
            { label: 'Descendre', disabled: i === n - 1 || st.implicit, onclick: async () => { if (await moveSiteFlow(st.slug, 1)) redraw({ site: st.slug }); } },
            '-',
            { label: 'Supprimer…', danger: true, disabled: n <= 1, note: n <= 1 ? 'Un topo contient au moins un site' : null, onclick: async () => { if (await deleteSiteFlow(st)) redraw(); } },
          ])))),
      st.sectors.length ? h('div', { class: 'cards' }, st.sectors.map((s, j) => card(st, s, j)))
        : h('div', { class: 'emptystate' },
          h('h3', null, 'Aucun secteur dans ce site'),
          h('p', null, 'Un secteur regroupe une ou plusieurs photos de falaise et leurs voies.'),
          h('button', { class: 'btn primary', onclick: () => addSector(st) }, 'Créer le premier secteur')));
  };
  const techHelp = (isLegacy() ? 'Format hérité : un seul site, les secteurs sont des fichiers sectors/NN-nom.yaml. « + Site » propose de convertir le topo au format à sites. ' :
    'Chaque site est un dossier sites/nom/ (site.yaml et sectors/NN-nom.yaml). ') + (topo.manualOrder
    ? 'L\'ordre est celui des listes « sites: » (topo.yaml) et « sectors: » (site.yaml) ; « Monter » / « Descendre » les réécrit.'
    : 'Ils sont classés par nom de fichier ; « Monter » / « Descendre » écrit la liste d\'ordre correspondante.');
  app.replaceChildren(h('div', { class: 'shell' },
    appHeader({ active: 'secteurs' }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pagewrap' },
      topo.buildError ? h('div', { class: 'banner' }, 'Erreur de construction : ' + topo.buildError) : null,
      h('section', { class: 'summary', 'aria-label': 'Résumé du topo' },
        h('div', null,
          h('h1', null, topo.title),
          topo.subtitle ? h('p', { class: 'subtitle' }, topo.subtitle) : null,
          h('div', { class: 'sumstats' },
            h('span', { class: 'stat' }, h('b', null, nSites), nSites > 1 ? 'sites' : 'site'),
            h('span', { class: 'stat' }, h('b', null, nSec), nSec > 1 ? 'secteurs' : 'secteur'),
            h('span', { class: 'stat' }, h('b', null, tot.routes), tot.routes > 1 ? 'voies' : 'voie'),
            h('span', { class: 'stat', title: 'Voies dont le tracé est dessiné sur une photo' }, h('b', null, `${tot.drawn}/${tot.routes}`), 'tracées'),
            h('span', { class: 'stat' }, h('b', null, tot.photos), tot.photos > 1 ? 'photos' : 'photo'))),
        h('div', { class: 'sumlinks' },
          h('a', { class: 'btn', href: '/edit/_topo' }, 'Modifier le topo'),
          pdfLink(), // « Voir le site » est déjà dans la barre du haut
          h('button', { class: 'btn primary', id: 'add-site', onclick: addSite, title: isLegacy() ? 'Ajouter un second site (propose d\'abord de convertir le topo au format à sites)' : 'Ajouter un site d\'escalade' }, '+ Site'))),
      nSec ? h('p', { class: 'helpline' }, 'Choisissez un secteur pour tracer ses voies sur les photos. Les menus ⋯ changent l\'ordre ou suppriment un site ou un secteur.',
        h('button', { class: 'infobtn', title: techHelp, 'aria-label': 'Détails : ' + techHelp }, 'i')) : null,
      nSites ? sites.map(siteBlock)
        : h('div', { class: 'emptystate' },
          h('div', { class: 'big', 'aria-hidden': 'true' }, '⛰'),
          h('h2', null, 'Aucun site pour l\'instant'),
          h('p', null, 'Un topo contient au moins un site d\'escalade. Créez le premier, puis ajoutez-y des secteurs.'),
          h('button', { class: 'btn primary', onclick: addSite }, 'Créer votre premier site'))))));
  if (focus) {
    const sel = focus.slug ? `.cardwrap[data-site="${CSS.escape(focus.site)}"][data-slug="${CSS.escape(focus.slug)}"] .kebab` : `.siteblock[data-site="${CSS.escape(focus.site)}"] .kebabbox .kebab`;
    const k = $(sel); if (k) k.focus();
  }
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
  const titleOf = () => S.name + (topo.multi ? ' — ' + siteName() : '') + ' — éditeur';
  document.title = data.name + (topo.multi ? ' — ' + siteName() : '') + ' — éditeur';

  // ----- état -----
  let uid = 1;
  const S = {
    site, slug, mtime: data.mtime, name: '', description: '', approach: '', orientation: '', warning: '', siteWarning: '', photos: data.photos, illustrations: [], routes: [], file: data.file,
    photoId: null, sel: null, selPts: [], hoverPt: null,
    magnetOn: true, noMagnet: false, magnet: null, moveTogether: true, tool: null,
    view: { s: 1, tx: 0, ty: 0 }, undo: [], redo: [], origById: new Map(), savedJSON: '',
    // références : sélection et affichage = interface seulement ; opacité, calage, ajout/retrait = données (historique, enregistrement)
    refOrig: new Map(), illOrig: new Map(), pitchOrig: new Map(), refSel: null, refVisible: true, refCompare: false, align: false, calib: null, refKey: null, refT: 0, ptr: null,
    belayDefault: data.belay_default || 'relais', belayTypes: data.belay_types || [],
    hideLines: false, local: null, dragHandle: false, filter: '', tab: 'routes', buf: '', bufTimer: 0, space: false, typing: false, saving: false, extChanged: false, W: 1, H: 1,
  };
  // S.selPts : indices (triés) des nœuds sélectionnés de la voie sélectionnée. S.selPt (un seul nœud, ou null s'il y en a 0
  // ou plusieurs) reste l'interface historique : l'écrire remplace la sélection par ce seul nœud.
  Object.defineProperty(S, 'selPt', {
    get() { return this.selPts.length === 1 ? this.selPts[0] : null; },
    set(v) { this.selPts = v == null ? [] : [v]; },
  });
  const setSelPts = arr => { S.selPts = [...new Set(arr)].sort((a, b) => a - b); };
  try { S.magnetOn = localStorage.getItem('topo.edit.magnet') !== '0'; } catch (e) { /* stockage indisponible : actif */ }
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
    if (pi.color) grades.set(pi.grade, { band: pi.band, color: pi.color, text: pi.text });
    return { pid, grade: pi.grade, length: pi.length || 0, band: pi.band, color: pi.color, text: pi.text };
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
      grades.set(r.grade, { band: r.band, color: r.color, text: r.text });
      return { id, num: r.num, name: r.name, grade: r.grade, description: r.description, warning: r.warning || '', openers: r.openers, status: r.status, length: r.length, pitches: wrapPitches(r.pitches, S.pitchOrig), band: r.band, color: r.color, text: r.text, line: r.line };
    });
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
  const payload = () => ({
    name: S.name, description: S.description, approach: S.approach, orientation: S.orientation, warning: S.warning,
    routes: S.routes.map(r => ({
      orig: S.origById.has(r.id) ? S.origById.get(r.id) : -1,
      num: r.num, name: r.name, grade: r.grade, description: r.description, warning: r.warning || '', openers: r.openers,
      status: r.status, length: r.length || 0, line: r.line,
      pitches: (r.pitches || []).map(pi => ({ orig: S.pitchOrig.has(pi.pid) ? S.pitchOrig.get(pi.pid) : -1, grade: pi.grade, length: pi.length || 0 })),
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
  const payloadJSON = () => JSON.stringify(payload());
  S.savedJSON = payloadJSON();
  const dirty = () => payloadJSON() !== S.savedJSON;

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
  el.status = statusEl();
  el.save = saveBtn(() => save());
  el.undo = undoBtn(undo);
  el.redo = redoBtn(redo);
  el.photoSel = h('select', { title: 'Photo', onchange: ev => setPhoto(ev.target.value) });
  el.upload = h('input', { type: 'file', id: 'f-upload', accept: 'image/jpeg,image/png', hidden: true, onchange: uploadPhoto });
  el.banner = h('div');
  const cur = site + '/' + slug;
  el.sectorSel = h('select', { title: 'Secteur', 'aria-label': topo.multi ? 'Secteur (groupés par site)' : 'Secteur', onchange: ev => {
    const v = ev.target.value.split('/');
    if (guardLeave()) location.href = secURL(v[0], v[1]); else ev.target.value = cur;
  } });
  // plusieurs sites : secteurs groupés par site (optgroup) ; un seul : liste simple
  const sectorOptions = () => topo.multi
    ? topo.sites.map(st => h('optgroup', { label: st.name }, st.sectors.map(x => h('option', { value: st.slug + '/' + x.slug, selected: st.slug + '/' + x.slug === cur }, x.name))))
    : topo.sectors.map(x => h('option', { value: x.site + '/' + x.slug, selected: x.site + '/' + x.slug === cur }, x.name));
  el.sectorSel.replaceChildren(...sectorOptions());
  // fil « site › secteur » en tête du panneau de droite (plusieurs sites seulement) : lien vers la page du site
  el.crumbSec = h('strong', { class: 'crumbsec' }, data.name);
  el.crumb = topo.multi ? h('nav', { class: 'sitecrumb', 'aria-label': 'Site et secteur' }, h('span', { class: 'crumblabel' }, 'Site'),
    h('a', { class: 'crumbsite', href: siteURL(site), title: 'Page du site ' + siteName(), onclick: ev => { if (!guardLeave()) ev.preventDefault(); } }, siteName()),
    h('span', { class: 'crumbsep', 'aria-hidden': 'true' }, '›'), el.crumbSec) : null;

  el.hidden = h('button', { class: 'chip warnchip', hidden: true, title: 'Afficher de nouveau les tracés (H)', onclick: () => toggleHideLines() }, '◌ Tracés masqués · H pour afficher');
  el.top = appHeader({
    active: 'secteurs', guard: guardLeave, sector: true, site: previewSectorPath(site, slug),
    controls: [el.sectorSel, el.photoSel, ibtn('+', 'Photo', { c: 'c4', aria: 'Ajouter une photo au secteur', title: 'Ajouter une photo au secteur', onclick: () => el.upload.click() }), el.upload],
    status: el.status, undo: el.undo, redo: el.redo,
    pv: PV.attach({ scope: () => 'sector:' + site + '/' + slug, draft: () => ({ sector: payload() }) }),
    save: el.save,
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
  el.bufbox = h('span', { class: 'buf', hidden: true });
  el.hint = h('div', { class: 'hint' });
  el.stageNote = h('span', { class: 'chip warnchip', hidden: true }, 'Tracés masqués dans le PDF et le site');
  el.empty = h('div', { class: 'empty', hidden: true }, 'Ce secteur n\'a pas de photo : ajoutez-en une avec « + Photo ».');
  el.selRect = h('div', { class: 'selrect', hidden: true });
  el.stage = h('div', { id: 'stage' }, el.world, el.empty, el.selRect);
  // indication des nœuds partagés : pastille posée sur le coin de la photo (la barre du bas garde une hauteur stable)
  el.sharedGrp = h('div', { class: 'sharedgrp', role: 'group', 'aria-label': 'Nœud partagé avec d\'autres voies', hidden: true },
      el.sharedTxt = h('span', { class: 'sharedtxt' }),
      el.togetherBtn = h('button', { class: 'btn sm ib', type: 'button', id: 'f-together', 'aria-pressed': 'true', onclick: toggleTogether,
        title: 'Déplacer ensemble : glisser ce nœud déplace aussi les nœuds confondus des autres voies (Alt + glisser : cette voie seulement)' },
        sv('svg', { class: 'ico', viewBox: '0 0 16 16', width: 16, height: 16, fill: 'none', stroke: 'currentColor', 'stroke-width': 1.7, 'aria-hidden': 'true' },
          sv('circle', { cx: 6, cy: 8, r: 3.6 }), sv('circle', { cx: 10, cy: 8, r: 3.6 })),
        h('span', { class: 'lb' }, 'Déplacer ensemble')));
  // barre sous la photo : elle ne recouvre jamais la photo (zoom, saisie d'un numéro, avertissements, indication du mode)
  el.bar = h('div', { class: 'stagebar' },
    h('div', { class: 'zoomgrp', role: 'group', 'aria-label': 'Zoom de la photo' },
      h('button', { class: 'btn sm icon', title: 'Zoom −', 'aria-label': 'Zoom arrière', onclick: () => zoomBy(1 / 1.3) }, '−'), el.zoom,
      h('button', { class: 'btn sm icon', title: 'Zoom +', 'aria-label': 'Zoom avant', onclick: () => zoomBy(1.3) }, '+'),
      h('button', { class: 'btn sm', title: 'Ajuster à la fenêtre (F)', onclick: fit }, 'Ajuster')),
    el.nodeBar = h('div', { class: 'nodegrp', role: 'group', 'aria-label': 'Type du ou des nœuds sélectionnés', hidden: true }),
    h('div', { class: 'magnetgrp' },
      el.magnetBtn = h('button', { class: 'btn sm ib', type: 'button', id: 'f-magnet', 'aria-pressed': String(S.magnetOn), onclick: toggleMagnet,
        title: 'Aimant : un point posé ou déplacé s\'accroche à un nœud d\'une autre voie de la photo, à moins de 10 px (maintenir M : sans aimant)' },
        sv('svg', { class: 'ico', viewBox: '0 0 16 16', width: 16, height: 16, fill: 'none', stroke: 'currentColor', 'stroke-width': 1.7, 'aria-hidden': 'true' },
          sv('path', { d: 'M3 14V7a5 5 0 0 1 10 0v7M3 11h3M10 11h3', 'stroke-linejoin': 'round' })),
        h('span', { class: 'lb' }, 'Aimant'))),
    el.bufbox, el.hidden, el.stageNote, el.hint);

  // superposition de la photo courante : ce que le PDF et le site dessinent (l'éditeur trace toujours tout)
  el.overlay = h('select', { title: 'Ce que le PDF et le site dessinent sur la photo', onchange: ev => {
    const p = photo(); if (!p) return;
    pushHistory(); p.overlay = ev.target.value; ev.target.blur();
    syncOverlay(); updateStatus();
  } },
    [['full', 'complète'], ['badges', 'pastilles seules'], ['none', 'aucune']].map(([v, t]) => h('option', { value: v }, t)));
  el.overlayNote = h('p', { class: 'note', hidden: true }, 'Tracés masqués dans le PDF et le site');
  el.overlayBox = h('div', { class: 'overlaybox' }, h('label', null, 'Superposition : ', el.overlay), el.overlayNote);
  // taille du texte écrit sur les tracés de la photo courante (facteurs, 1 = taille du thème)
  const WARN_MAX = 200, WARN_COLOR = '#b3001b';
  const WARN_EXAMPLE = 'ex. Escalade interdite du 15/02 au 15/06.';
  const WARN_HELP = 'Affiché en rouge dans le PDF et le site.';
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
  el.sfile = h('p', { class: 'note', id: 'f-sfile' });
  el.sapproach = h('input', { type: 'text', id: 'f-approach', maxlength: 300, placeholder: 'ex. 5 min depuis le parking', oninput: ev => field(() => { S.approach = ev.target.value; }) });
  el.sorient = h('input', { type: 'text', id: 'f-orientation', maxlength: 40, list: 'orientations', placeholder: 'ex. S, NE…', oninput: ev => field(() => { S.orientation = ev.target.value; }) });
  el.orientList = h('datalist', { id: 'orientations' }, ['N', 'NE', 'E', 'SE', 'S', 'SO', 'O', 'NO'].map(v => h('option', { value: v })));
  el.swarn = h('input', { type: 'text', id: 'f-swarn', maxlength: WARN_MAX, placeholder: WARN_EXAMPLE, 'aria-describedby': 'f-swarn-note', oninput: ev => field(() => { S.warning = ev.target.value; }) });
  el.sdesc = h('textarea', { rows: 3, id: 'f-sdesc', oninput: ev => field(() => { S.description = ev.target.value; }) });
  el.list = h('ul', { id: 'routes', role: 'listbox', 'aria-label': 'Voies' });
  el.form = h('div', { class: 'form' });

  // gestion des secteurs : actions immédiates (hors historique), refusées tant que ce secteur a des modifications non enregistrées
  async function needClean(what) {
    if (!dirty()) return true;
    const r = await dialog({ title: 'Modifications non enregistrées', confirm: 'Enregistrer',
      body: [h('p', null, what + ' : enregistrez d\'abord les modifications de ce secteur.')] });
    if (!r) return false;
    await save();
    return !dirty();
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
    if (!await needClean('Réordonner les secteurs')) return;
    if (await moveSectorFlow(mySite(), slug, d)) { syncSectorSel(); toast('Ordre des secteurs enregistré' + (mySite().implicit ? ' dans topo.yaml' : ' dans site.yaml')); }
  }
  el.secUp = h('button', { class: 'btn sm', id: 'sec-up', title: 'Placer ce secteur avant le précédent', onclick: () => moveMySector(-1) }, '↑ Monter');
  el.secDown = h('button', { class: 'btn sm', id: 'sec-down', title: 'Placer ce secteur après le suivant', onclick: () => moveMySector(1) }, '↓ Descendre');
  el.secNew = h('button', { class: 'btn sm', id: 'sec-new', onclick: async () => {
    if (!await needClean('Créer un secteur')) return;
    const sl = await createSectorFlow(mySite()); if (sl) location.href = secURL(site, sl);
  } }, '+ Nouveau secteur');
  el.secDel = h('button', { class: 'btn sm danger', id: 'sec-del', title: 'Déplacer ce secteur dans la corbeille', onclick: async () => {
    if (!await needClean('Supprimer ce secteur')) return;
    if (await deleteSectorFlow(mySite(), { ...mySector(), name: S.name, file: S.file })) location.href = '/edit';
  } }, 'Supprimer ce secteur…');
  el.secDelNote = h('p', { class: 'note', hidden: true }, topo.multi ? 'Un site garde au moins un secteur : créez-en un autre pour pouvoir supprimer celui-ci.' : 'Le topo garde au moins un secteur : créez-en un autre pour pouvoir supprimer celui-ci.');

  el.photosBody = h('div', { class: 'panelbody' });
  el.illBody = h('div', { class: 'panelbody' });
  el.replaceFile = h('input', { type: 'file', id: 'f-replace-file', accept: 'image/jpeg,image/png', hidden: true, onchange: uploadReplace });
  el.illFile = h('input', { type: 'file', id: 'f-ill-file', accept: 'image/jpeg,image/png', hidden: true, onchange: uploadIllustration });
  // ----- colonne de droite : onglets Voies / Secteur / Photos / Illustrations / Référence -----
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
  el.prevRoute = h('button', { class: 'btn sm icon', id: 'f-prev', title: 'Voie précédente (↑)', 'aria-label': 'Voie précédente', onclick: () => stepRoute(-1) }, '‹');
  el.nextRoute = h('button', { class: 'btn sm icon', id: 'f-next', title: 'Voie suivante (↓)', 'aria-label': 'Voie suivante', onclick: () => stepRoute(1) }, '›');
  el.listView = h('div', { id: 'listview' },
    h('div', { class: 'listtools' }, el.filter, h('button', { class: 'btn', id: 'f-addroute', onclick: addRoute, title: 'Ajouter une voie (après la sélection)' }, '+ Voie')),
    el.count, el.listEmpty, el.list);
  el.detailView = h('div', { id: 'detailview', hidden: true },
    h('div', { class: 'detailhead' },
      h('button', { class: 'btn sm', id: 'f-back', title: 'Revenir à la liste des voies (Échap)', onclick: () => deselect() }, '← Toutes les voies'),
      h('span', { class: 'sp' }), el.prevRoute, el.nextRoute),
    h('div', { class: 'detailtitle' }, el.dPill, el.dName),
    el.toolBox = h('section', { class: 'toolbox', id: 'toolbox', role: 'group', hidden: true }), el.form);

  const sectorPanel = [
    h('label', null, 'Nom', el.sname), el.sfile,
    h('div', { class: 'row2' }, h('label', null, 'Approche', el.sapproach), h('label', null, 'Orientation', el.sorient)),
    h('label', { class: 'warnfield' }, 'Interdiction / avertissement', el.swarn), h('p', { class: 'note', id: 'f-swarn-note' }, WARN_HELP + ' Vaut pour tout le secteur.'),
    h('label', null, 'Description (Markdown)', el.sdesc), el.overlayBox, el.textBox,
    h('div', { class: 'mgmt' }, h('h3', null, topo.multi ? 'Gestion des secteurs du site' : 'Gestion des secteurs'),
      topo.multi ? h('p', { class: 'note sitelink' }, 'Site : ', h('a', { href: siteURL(site), onclick: ev => { if (!guardLeave()) ev.preventDefault(); } }, siteName())) : null,
      h('div', { class: 'actions' }, el.secUp, el.secDown, el.secNew, el.secDel), el.secDelNote,
      h('p', { class: 'note' }, 'Actions immédiates (hors annulation), écrites dans ' + (mySite() && mySite().implicit ? 'topo.yaml et sectors/' : 'le site (site.yaml et sectors/)') + '. Un secteur supprimé est déplacé dans ' + topo.trashDir + '/.')),
    el.orientList];
  const TABS = [
    ['routes', 'Voies', [el.listView, el.detailView], true],
    ['sector', 'Secteur', sectorPanel],
    ['photos', 'Photos', [el.photosBody, el.replaceFile]],
    ['ill', 'Illustrations', [el.illBody, el.illFile]],
    ['ref', 'Référence', [buildRefPanel()]],
  ];
  el.tabBadge = {}; el.tabBtn = {}; el.tabPanel = {};
  for (const [id, label, kids, flush] of TABS) {
    el.tabBadge[id] = h('span', { class: 'badge', hidden: true });
    el.tabBtn[id] = h('button', { class: 'tab', role: 'tab', id: 'tab-' + id, 'aria-controls': 'tp-' + id, 'aria-selected': 'false', tabindex: -1,
      onclick: () => showTab(id), onkeydown: ev => tabKey(ev, id) }, label, el.tabBadge[id]);
    el.tabPanel[id] = h('div', { class: 'tabpanel' + (flush ? ' flush' : ''), id: 'tp-' + id, role: 'tabpanel', 'aria-labelledby': 'tab-' + id, hidden: true }, ...kids);
  }
  el.side = h('aside', { class: 'side', 'aria-label': 'Voies et réglages du secteur' }, el.crumb,
    h('div', { class: 'tablist', role: 'tablist', 'aria-label': 'Sections du secteur' }, ...TABS.map(t => el.tabBtn[t[0]])),
    ...TABS.map(t => el.tabPanel[t[0]]));

  el.editor = h('div', { class: 'editor' }, el.top, el.banner, h('div', { class: 'main' }, h('div', { class: 'stagecol' }, el.stage, el.bar, el.sharedGrp), el.side));
  app.replaceChildren(el.editor);

  function showTab(id, focus) {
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
  // pastilles de comptage sur les onglets
  function renderTabs() {
    const p = photo();
    const counts = { routes: S.routes.length, photos: S.photos.length, ill: S.illustrations.length, ref: p ? p.references.length : 0 };
    for (const [id, n] of Object.entries(counts)) { el.tabBadge[id].hidden = !n; el.tabBadge[id].textContent = n; }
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
    const d = dirty();
    setStatus(el.status, S.saving ? 'saving' : d ? 'dirty' : 'ok');
    renderTabs();
    el.save.disabled = S.saving || !d;
    el.undo.disabled = !S.undo.length;
    el.redo.disabled = !S.redo.length;
    el.crumbSec.textContent = S.name;
    document.title = (d ? '● ' : '') + titleOf();
    PV.notify();
  }
  function guardLeave() { return !dirty() || confirm('Des modifications ne sont pas enregistrées. Quitter quand même ?'); }
  window.addEventListener('beforeunload', ev => { if (dirty()) { ev.preventDefault(); ev.returnValue = ''; } });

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
    const ns = Math.max(0.02, Math.min(12, v.s * f));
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
    el.photoSel.hidden = S.photos.length < 2;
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
    return { key: String(r.id), points: r.line.points, nodes: r.line.nodes || [], label: r.line.label || null, grade: r.grade || '', grade_pos: r.line.grade_pos || null,
      name: r.line.name ? (r.name || '') : '', name_at: r.line.name_at || 0, name_side: r.line.name_side || '', name_size: r.line.name_size || 0,
      belays: r.line.belays, top: r.line.top || '' };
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
    const sig = JSON.stringify([S.photoId, S.W, S.H, lines, text_scale]);
    if (sig === layoutSig) return;
    const keys = new Map(lines.map(li => [li.key, lineKey(li)]));
    inflight = true;
    api('/api/smooth', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ w: S.W, h: S.H, lines, text_scale }) })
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

  // ----- rendu SVG -----
  let svgQueued = false;
  function scheduleSvg() { if (!svgQueued) { svgQueued = true; requestAnimationFrame(() => { svgQueued = false; renderSvg(); }); } }

  // boutons « Simplifier… » et « Départ commun avec… » de la fiche : disponibles selon le nombre de points du tracé
  function syncLineTools() {
    const r = selRoute(), l = r && r.line, s1 = $('#f-simplify', el.form), s2 = $('#f-common', el.form);
    if (s1) { s1.disabled = !l || l.points.length < 3; s1.title = s1.disabled ? 'Il faut au moins 3 points pour simplifier' : 'Remplacer le tracé par une courbe à moins de points (aperçu avant d\'appliquer)'; }
    if (s2) { s2.disabled = !l || !l.points.length; s2.title = s2.disabled ? 'Posez d\'abord le pied de la voie' : 'Reprendre le début du tracé d\'une autre voie de la photo (départ commun)'; }
  }
  function renderSvg() {
    syncBelayBox(); syncNodeBar(); syncShared(); syncLineTools();
    if (!photo() || S.hideLines) { el.ov.replaceChildren(...(photo() ? calibMarkers(1 / S.view.s) : [])); return; }
    ensurePaths();
    const k = 1 / S.view.s;
    const sel = S.sel;
    const out = [], tags = [], top = [];
    const selSet = new Set(S.selPts), tool = S.tool && S.tool.preview ? S.tool : null;
    const selR = selRoute(), others = selR && selR.line && selR.line.photo === S.photoId ? otherPoints(selR.id) : null; // nœuds des autres voies (partage)
    const routes = S.routes.filter(r => r.line && r.line.photo === S.photoId && r.line.points.length > 0);
    routes.sort((a, b) => (a.id === sel) - (b.id === sel));
    for (const r of routes) {
      const l = r.line, isSel = r.id === sel, dim = sel != null && !isSel;
      const col = r.color || unknownBand().color;
      const w = isSel ? 4.5 : 3, wh = w + 3;
      const previewing = !!(tool && tool.rid === r.id);
      const g = sv('g', { opacity: dim ? 0.4 : previewing ? 0.3 : 1 });
      if (l.points.length >= 2) {
        const d = pathOf(r);
        g.append(
          sv('path', { class: 'hit', 'data-route': r.id, d, 'stroke-width': 16 * k, 'stroke-linecap': 'round' }),
          sv('path', { d, fill: 'none', stroke: '#fff', 'stroke-width': wh * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' }),
          sv('path', {
            'data-line': r.id, d, fill: 'none', stroke: col, 'stroke-width': w * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round',
            'stroke-dasharray': r.status === 'project' ? `${8 * k} ${6 * k}` : null,
          }));
      }
      // relais : symbole du type (mêmes dessins que le site et le PDF), dernier point compris ;
      // taille proportionnelle à celle des pastilles. Le relais final prend line.top, à défaut le
      // type d'un relais écrit sur ce point, à défaut le type par défaut du thème.
      const rel = relayTypes(l);
      const bsz = BELAY_SIZE * k * effScale(photo(), 'badge');
      for (const [i, t] of rel) {
        const p = l.points[i]; if (!p) continue;
        g.append(belaySymbol(t || S.belayDefault, p[0] * S.W - bsz / 2, p[1] * S.H - bsz / 2, bsz));
      }
      // pastille numérotée
      const lp = l.label || l.points[0];
      const bsc = effScale(photo(), 'badge');
      const bx = lp[0] * S.W, by = lp[1] * S.H, br = 11 * k * bsc;
      g.append(sv('g', { class: 'badge', 'data-badge': r.id },
        sv('circle', { cx: bx, cy: by, r: br, fill: col, stroke: '#fff', 'stroke-width': 2 * k }),
        sv('text', { x: bx, y: by, fill: r.text || unknownBand().text, 'font-size': (String(r.num).length > 2 ? 9 : 12) * k * bsc }, String(r.num))));
      // voie concernée par une interdiction : petit sens interdit accolé à la pastille (à droite, ou à gauche près du bord)
      if (warned(r)) {
        const wr = br * 0.84, wx = bx + br + wr + 2 * k > S.W ? bx - br - wr - 2 * k : bx + br + wr + 2 * k;
        g.append(sv('g', { class: 'wmark', 'data-wmark': r.id, 'pointer-events': 'none' },
          sv('circle', { cx: wx, cy: by, r: wr, fill: WARN_COLOR, stroke: '#fff', 'stroke-width': 1.5 * k }),
          sv('rect', { x: wx - wr * 0.62, y: by - wr * 0.2, width: wr * 1.24, height: wr * 0.4, rx: wr * 0.08, fill: '#fff' })));
      }
      // cotation écrite sur le tracé : Kalam gras, couleur de la voie, halo blanc (comme le site)
      const gp = gradePosOf(r);
      if (gp) {
        const fs = 0.0175 * S.W * effScale(photo(), 'grade');
        tags.push(sv('g', { class: 'gtag', 'data-gtag': r.id, opacity: dim ? 0.4 : 1 },
          sv('text', {
            x: gp[0] * S.W, y: gp[1] * S.H, fill: col, stroke: '#fff', 'stroke-width': 0.22 * fs,
            'stroke-linejoin': 'round', 'paint-order': 'stroke fill', 'font-size': fs,
          }, r.grade || '?')));
      }
      // nom écrit le long du tracé : textPath sur la ligne de base calculée par le serveur
      const ng = l.name && layout.get(String(r.id));
      if (ng && ng.name_path && r.name) {
        const fs = 0.0175 * S.W * (ng.name_scale || 1), pid = 'ename-' + r.id;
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
      }
      out.push(g);
    }
    if (S.magnet) top.push(...magnetMarks(S.magnet, k));
    el.ov.replaceChildren(...out, ...tags, ...top, ...calibMarkers(k));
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
    el.magnetBtn.setAttribute('aria-pressed', String(S.magnetOn));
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
    return q ? S.routes.filter(r => fold(r.num).includes(q) || fold(r.name).includes(q) || fold(r.grade).includes(q)) : S.routes;
  }
  function renderList() {
    const vis = visibleRoutes(), q = S.filter.trim();
    el.list.replaceChildren(...vis.map(r => h('li', {
      class: r.id === S.sel ? 'sel' : '', role: 'option', tabindex: 0, 'aria-selected': r.id === S.sel, 'data-id': r.id, title: r.description || '',
      onclick: () => selectRoute(r.id),
      onkeydown: ev => { if (ev.key === 'Enter' || ev.key === ' ') { ev.preventDefault(); ev.stopPropagation(); selectRoute(r.id); } },
    },
      h('span', { class: 'pill', style: { background: r.color, color: r.text } }, r.num),
      h('span', { class: 'nm' }, r.name || '(sans nom)'),
      warned(r) ? warnSign() : null,
      lineTag(r),
      r.status === 'project' ? h('span', { class: 'tag', title: 'projet' }, 'projet') : null,
      r.status === 'closed' ? h('span', { class: 'tag', title: 'fermée' }, 'fermée') : null,
      h('span', { class: 'gr' }, r.grade || ''))));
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
    const i = S.routes.indexOf(r);
    el.prevRoute.disabled = i <= 0; el.nextRoute.disabled = i >= S.routes.length - 1;
  }
  function stepRoute(d) {
    const i = S.routes.findIndex(r => r.id === S.sel), j = i + d;
    if (i >= 0 && j >= 0 && j < S.routes.length) selectRoute(S.routes[j].id);
  }

  async function fetchGrade(g) {
    if (grades.has(g)) return grades.get(g);
    const info = await api('/api/grade?g=' + encodeURIComponent(g));
    grades.set(g, info);
    return info;
  }
  function applyGrade(r) {
    const g = grades.get(r.grade);
    if (g) { r.band = g.band; r.color = g.color; r.text = g.text; }
  }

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
    const gbadge = h('span', { class: 'gradebadge', style: { background: r.color } });
    const idx = S.routes.indexOf(r);
    el.form.replaceChildren(...[
      h('div', { class: 'row' },
        h('label', null, 'Num', h('input', { type: 'text', value: r.num, id: 'f-num', oninput: bind('num') })),
        h('label', null, 'Nom', h('input', { type: 'text', value: r.name, id: 'f-name', oninput: bind('name') }))),
      h('div', { class: 'row3' },
        h('label', null, 'Cotation', gbadge, h('input', {
          type: 'text', value: r.grade, id: 'f-grade', oninput: async ev => {
            field(() => { r.grade = ev.target.value.trim(); applyGrade(r); gbadge.style.background = r.color; });
            const asked = r.grade;
            try {
              const g = await fetchGrade(asked);
              if (r.grade !== asked) return; // saisie plus récente
              applyGrade(r); gbadge.style.background = g.color; renderList(); renderSvg();
            } catch (e) { /* ignoré */ }
          },
        })),
        h('label', null, 'Statut', h('select', { onchange: bind('status') },
          [['', 'normale'], ['project', 'projet'], ['closed', 'fermée']].map(([v, t]) => h('option', { value: v, selected: v === (r.status || '') }, t)))),
        h('label', null, 'Longueur (m)', h('input', { type: 'number', min: 0, step: 1, value: r.length || '', oninput: bind('length', v => parseInt(v, 10) || 0) }))),
      h('label', null, 'Ouvreurs (séparés par des virgules)', h('input', { type: 'text', value: r.openers.join(', '), oninput: bind('openers', v => v.split(',').map(x => x.trim()).filter(Boolean)) })),
      h('label', { class: 'warnfield' }, 'Interdiction / avertissement', h('input', { type: 'text', id: 'f-warning', maxlength: WARN_MAX, value: r.warning || '', placeholder: WARN_EXAMPLE, 'aria-describedby': 'f-warning-note', oninput: bind('warning') })),
      h('p', { class: 'note', id: 'f-warning-note' }, WARN_HELP + (S.warning || S.siteWarning ? ' Le secteur ou le site a déjà un avertissement : cette voie le porte aussi.' : '')),
      h('label', null, 'Description', h('textarea', { rows: 3, value: r.description, oninput: bind('description') })),
      r.line ? lineTools(r) : null,
      pitchControls(r),
      r.line ? nameControls(r) : null,
      r.line ? (el.belayBox = h('div', { class: 'namebox belaybox', hidden: true })) : null,
      h('div', { class: 'actions' },
        h('button', { class: 'btn sm', onclick: () => moveRoute(-1), disabled: idx === 0, title: 'Monter la voie dans la liste' }, '↑ Monter'),
        h('button', { class: 'btn sm', onclick: () => moveRoute(1), disabled: idx === S.routes.length - 1, title: 'Descendre la voie dans la liste' }, '↓ Descendre'),
        h('button', { class: 'btn sm', onclick: addRoute, title: 'Ajouter une voie après celle-ci' }, '+ Voie'),
        r.line && r.line.label ? h('button', { class: 'btn sm', onclick: resetLabel, title: 'Remettre la pastille au pied de la voie' }, 'Pastille ⟲') : null,
        r.line ? h('button', { class: 'btn sm', id: 'f-gradeauto', onclick: resetGradePos, disabled: !r.line.grade_pos, title: 'Remettre la cotation à sa position automatique (G)' }, 'Cotation : position auto') : null,
        r.line ? h('button', { class: 'btn sm', onclick: clearLine }, 'Effacer le tracé') : null),
      h('div', { class: 'actions danger' }, h('button', { class: 'btn sm danger', onclick: deleteRoute }, 'Supprimer la voie'))].filter(Boolean));
    syncBelayBox();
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
  // longueurs (grandes voies) : liste de { cotation, longueur } ; la couleur de chaque cotation vient du serveur, comme pour la cotation de la voie
  function pitchControls(r) {
    const list = r.pitches || (r.pitches = []);
    const totalEl = h('span', { class: 'muted', id: 'f-pitch-total' });
    const syncTotal = () => { const t = list.reduce((a, p) => a + (p.length || 0), 0); totalEl.textContent = t ? `Σ ${t} m` : ''; };
    syncTotal();
    const rows = list.map((pi, i) => {
      const badge = h('span', { class: 'gradebadge', style: { background: pi.color || unknownBand().color } });
      const mark = bad => { gin.classList.toggle('bad', !!bad); gin.title = bad ? 'Cotation illisible pour ce système de cotation' : ''; };
      const gin = h('input', { type: 'text', class: 'f-pitch-grade', value: pi.grade, maxlength: 20, 'aria-label': `Cotation de la longueur ${i + 1}`,
        oninput: async ev => {
          field(() => { pi.grade = ev.target.value.trim(); const c = grades.get(pi.grade); if (c) Object.assign(pi, { band: c.band, color: c.color, text: c.text }); badge.style.background = pi.color || unknownBand().color; });
          const asked = pi.grade;
          mark(!asked);
          if (!asked) return;
          try {
            const info = await fetchGrade(asked);
            if (pi.grade !== asked) return; // saisie plus récente
            Object.assign(pi, { band: info.band, color: info.color, text: info.text });
            badge.style.background = info.color; mark(info.valid === false);
          } catch (e) { /* ignoré */ }
        } });
      mark(!pi.grade);
      const len = h('input', { type: 'number', class: 'f-pitch-len', min: 0, max: 5000, step: 1, value: pi.length || '', placeholder: 'm', 'aria-label': `Longueur ${i + 1} en mètres`,
        oninput: ev => { field(() => { pi.length = Math.max(0, parseInt(ev.target.value, 10) || 0); }); syncTotal(); } });
      return h('div', { class: 'pitchrow', 'data-pitch': i },
        h('span', { class: 'pitchn' }, 'L' + (i + 1)), h('span', { class: 'pitchg' }, badge, gin), len,
        h('button', { class: 'btn sm icon', title: 'Monter', 'aria-label': 'Monter la longueur ' + (i + 1), disabled: i === 0, onclick: () => movePitch(r, i, -1) }, '↑'),
        h('button', { class: 'btn sm icon', title: 'Descendre', 'aria-label': 'Descendre la longueur ' + (i + 1), disabled: i === list.length - 1, onclick: () => movePitch(r, i, 1) }, '↓'),
        h('button', { class: 'btn sm icon danger', title: 'Retirer cette longueur', 'aria-label': 'Retirer la longueur ' + (i + 1), onclick: () => removePitch(r, i) }, '×'));
    });
    return h('div', { class: 'pitchbox' },
      h('div', { class: 'pitchhead' }, h('h3', { title: 'Grande voie : une cotation et une longueur par longueur' }, 'Longueurs'), totalEl,
        h('button', { class: 'btn sm', id: 'f-pitch-add', onclick: () => addPitch(r) }, '+ Longueur')),
      ...rows,
      list.length ? null : h('p', { class: 'note' }, 'Voie d\'une seule longueur. « + Longueur » pour décrire une grande voie.'));
  }
  function addPitch(r) {
    pushHistory();
    const list = r.pitches || (r.pitches = []);
    const g = list.length ? list[list.length - 1].grade : r.grade;
    const c = grades.get(g) || {};
    list.push({ pid: uid++, grade: g || '', length: 0, band: c.band, color: c.color, text: c.text });
    renderForm(); updateStatus();
    const ins = el.form.querySelectorAll('.f-pitch-grade'); if (ins.length) { const l = ins[ins.length - 1]; l.focus(); l.select(); }
  }
  function movePitch(r, i, d) {
    const j = i + d, list = r.pitches;
    if (j < 0 || j >= list.length) return;
    pushHistory(); [list[i], list[j]] = [list[j], list[i]];
    renderForm(); updateStatus();
  }
  function removePitch(r, i) { pushHistory(); r.pitches.splice(i, 1); renderForm(); updateStatus(); }

  // ----- panneau Photos : légende, crédit, « titre déjà dans la photo », ordre, retrait, remplacement du fichier -----
  function renderPhotosPanel() {
    const n = S.photos.length;
    const items = S.photos.map((p, i) => {
      const used = S.routes.filter(r => r.line && r.line.photo === p.id).length;
      return h('div', { class: 'item' + (p.id === S.photoId ? ' cur' : ''), 'data-photo': p.id },
        h('div', { class: 'itemhead' },
          h('button', { class: 'thumbbtn', title: 'Afficher cette photo', 'aria-label': 'Afficher la photo ' + p.id, onclick: () => { if (p.id !== S.photoId) setPhoto(p.id); } }, h('img', { src: p.url, alt: '' })),
          h('div', { class: 'iteminfo' }, h('strong', null, `${i + 1}. ${p.id}`), h('span', { class: 'muted' }, `${p.w}×${p.h} · ${used} tracé${used > 1 ? 's' : ''}`)),
          h('div', { class: 'itemtools' },
            h('button', { class: 'btn sm icon f-photo-up', title: 'Monter', 'aria-label': 'Monter la photo ' + p.id, disabled: i === 0, onclick: () => movePhoto(i, -1) }, '↑'),
            h('button', { class: 'btn sm icon f-photo-down', title: 'Descendre', 'aria-label': 'Descendre la photo ' + p.id, disabled: i === n - 1, onclick: () => movePhoto(i, 1) }, '↓'),
            h('button', { class: 'btn sm icon danger f-photo-del', title: 'Retirer la photo du secteur (le fichier image est conservé)', 'aria-label': 'Retirer la photo ' + p.id, onclick: () => deletePhoto(p.id) }, '×'))),
        h('input', { type: 'text', class: 'f-photo-caption', placeholder: 'Légende', maxlength: 500, 'aria-label': 'Légende de la photo ' + p.id, value: p.caption || '',
          oninput: ev => field(() => { p.caption = ev.target.value; renderPhotoSel(); }) }),
        h('input', { type: 'text', class: 'f-photo-credit', placeholder: 'Crédit (auteur de la photo)', maxlength: 200, 'aria-label': 'Crédit de la photo ' + p.id, value: p.credit || '',
          oninput: ev => field(() => { p.credit = ev.target.value; }) }),
        h('div', { class: 'itemfoot' },
          h('label', { class: 'inline' }, h('input', { type: 'checkbox', class: 'f-photo-notitle', checked: !!p.no_title, onchange: ev => field(() => { p.no_title = ev.target.checked; }) }), 'Titre déjà dans la photo'),
          h('button', { class: 'btn sm f-photo-replace', title: 'Remplacer le fichier image en gardant l\'identifiant, les tracés et les références', onclick: () => { S.replaceId = p.id; el.replaceFile.click(); } }, 'Remplacer l\'image…')));
    });
    el.photosBody.replaceChildren(...items,
      ...(n ? [] : [h('p', { class: 'note' }, 'Aucune photo.')]),
      h('div', { class: 'actions' }, h('button', { class: 'btn sm', id: 'f-photo-add', onclick: () => el.upload.click() }, '+ Photo')));
  }
  function movePhoto(i, d) {
    const j = i + d;
    if (j < 0 || j >= S.photos.length) return;
    pushHistory(); [S.photos[i], S.photos[j]] = [S.photos[j], S.photos[i]];
    renderPhotoSel(); renderPhotosPanel(); updateStatus();
  }
  async function deletePhoto(id) {
    const p = S.photos.find(q => q.id === id); if (!p) return;
    const refs = S.routes.filter(r => r.line && r.line.photo === id);
    const body = refs.length
      ? [h('p', null, `${refs.length} voie${refs.length > 1 ? 's ont' : ' a'} un tracé sur cette photo (${refs.map(r => r.num).join(', ')}).`),
        h('p', null, 'Les tracés seront retirés avec la photo ; les voies restent dans le secteur. L\'image n\'est jamais supprimée du disque. Annulable (Ctrl+Z) tant que vous n\'avez pas enregistré.')]
      : [h('p', null, 'La photo est retirée du secteur ; le fichier image n\'est pas supprimé du disque. Annulable (Ctrl+Z) tant que vous n\'avez pas enregistré.')];
    const r = await dialog({ title: `Retirer la photo « ${p.id} »`, body, danger: true, confirm: refs.length ? 'Retirer la photo et les tracés' : 'Retirer la photo' });
    if (!r) return;
    pushHistory();
    for (const rt of refs) rt.line = null;
    S.photos = S.photos.filter(q => q.id !== id);
    S.selPt = null; S.hoverPt = null;
    if (S.photoId === id) { S.photoId = S.photos[0] ? S.photos[0].id : null; S.refSel = null; S.align = false; S.calib = null; loadPhoto(); }
    else renderPhotoSel();
    renderAll();
  }
  async function uploadReplace(ev) {
    const f = ev.target.files[0]; ev.target.value = '';
    const id = S.replaceId;
    if (!f || !id) return;
    const fd = new FormData();
    fd.append('kind', 'replace'); fd.append('photo', id); fd.append('mtime', String(S.mtime)); fd.append('file', f);
    try {
      toast('Envoi de ' + f.name + '…');
      const res = await api(API + '/photo', { method: 'POST', body: fd });
      const np = res.photos.find(q => q.id === id), p = S.photos.find(q => q.id === id);
      if (!np || !p) throw new Error('réponse inattendue');
      const old = p.w && p.h ? p.w / p.h : 0, nw = np.w && np.h ? np.w / np.h : 0;
      Object.assign(p, { file: np.file, url: np.url, w: np.w, h: np.h });
      S.mtime = res.mtime;
      if (S.photoId === id) loadPhoto();
      renderPhotosPanel();
      toast('Image remplacée (le fichier précédent est conservé sur le disque)');
      if (old && nw && Math.abs(old - nw) / old > 0.01 && S.routes.some(r => r.line && r.line.photo === id)) {
        toast('Proportions différentes : les tracés sont en coordonnées relatives, vérifiez-les', 'warn');
      }
    } catch (e) {
      if (e.status === 409) conflict(e.message); else toast('Remplacement impossible : ' + e.message, 'err');
    }
  }

  // ----- panneau Illustrations : images décoratives (légende, crédit, ordre, retrait ; fichiers jamais supprimés) -----
  function renderIllPanel() {
    const n = S.illustrations.length;
    const items = S.illustrations.map((il, i) => h('div', { class: 'item', 'data-ill': i },
      h('div', { class: 'itemhead' },
        h('div', { class: 'thumbbtn static' }, h('img', { src: il.url, alt: '' })),
        h('div', { class: 'iteminfo' }, h('strong', null, `${i + 1}. ${il.file.split('/').pop()}`), h('span', { class: 'muted' }, il.w ? `${il.w}×${il.h}` : '')),
        h('div', { class: 'itemtools' },
          h('button', { class: 'btn sm icon f-ill-up', title: 'Monter', 'aria-label': 'Monter l\'illustration ' + (i + 1), disabled: i === 0, onclick: () => moveIll(i, -1) }, '↑'),
          h('button', { class: 'btn sm icon f-ill-down', title: 'Descendre', 'aria-label': 'Descendre l\'illustration ' + (i + 1), disabled: i === n - 1, onclick: () => moveIll(i, 1) }, '↓'),
          h('button', { class: 'btn sm icon danger f-ill-del', title: 'Retirer du secteur (le fichier image est conservé)', 'aria-label': 'Retirer l\'illustration ' + (i + 1), onclick: () => removeIll(i) }, '×'))),
      h('input', { type: 'text', class: 'f-ill-caption', placeholder: 'Légende', maxlength: 500, 'aria-label': 'Légende de l\'illustration ' + (i + 1), value: il.caption,
        oninput: ev => field(() => { il.caption = ev.target.value; }) }),
      h('input', { type: 'text', class: 'f-ill-credit', placeholder: 'Crédit', maxlength: 200, 'aria-label': 'Crédit de l\'illustration ' + (i + 1), value: il.credit,
        oninput: ev => field(() => { il.credit = ev.target.value; }) })));
    el.illBody.replaceChildren(...items,
      ...(n ? [] : [h('p', { class: 'note' }, 'Aucune illustration. Elles comblent les espaces libres du PDF et s\'affichent sous les voies sur le site.')]),
      h('div', { class: 'actions' }, h('button', { class: 'btn sm', id: 'f-ill-add', onclick: () => el.illFile.click() }, '+ Illustration')));
  }
  function moveIll(i, d) {
    const j = i + d;
    if (j < 0 || j >= S.illustrations.length) return;
    pushHistory(); [S.illustrations[i], S.illustrations[j]] = [S.illustrations[j], S.illustrations[i]];
    renderIllPanel(); updateStatus();
  }
  function removeIll(i) { pushHistory(); S.illustrations.splice(i, 1); renderIllPanel(); updateStatus(); }
  async function uploadIllustration(ev) {
    const f = ev.target.files[0]; ev.target.value = '';
    if (!f) return;
    const fd = new FormData();
    fd.append('kind', 'illustration'); fd.append('mtime', String(S.mtime)); fd.append('file', f);
    try {
      toast('Envoi de ' + f.name + '…');
      const res = await api(API + '/photo', { method: 'POST', body: fd });
      pushHistory();
      S.illustrations.push({ iid: uid++, file: res.file, caption: '', credit: '', url: res.url, w: res.w, h: res.h });
      renderIllPanel(); updateStatus();
      toast('Illustration ajoutée : enregistrez pour la conserver');
    } catch (e) {
      if (e.status === 409) conflict(e.message); else toast('Envoi impossible : ' + e.message, 'err');
    }
  }

  function renderAll() {
    el.sname.value = S.name; el.sdesc.value = S.description; el.sapproach.value = S.approach; el.sorient.value = S.orientation; el.swarn.value = S.warning;
    el.sfile.textContent = `Fichier ${S.file} : renommer le secteur ne change ni ce nom de fichier ni l'adresse /edit/${site}/${slug}.`;
    refSync(); syncOverlay(); syncText(); renderPhotosPanel(); renderIllPanel(); syncSectorSel();
    renderList(); renderForm(); renderSvg(); updateHint(); updateStatus();
  }
  function updateHint() {
    const r = selRoute();
    el.hint.classList.toggle('mode', !!(S.align || S.calib));
    if (S.calib) { el.hint.textContent = CALIB_STEPS[S.calib.step] + ' — Échap : annuler'; return; }
    if (S.align) { el.hint.textContent = 'Caler : glisser = déplacer · Maj+molette = échelle · Alt+molette ou , . = rotation · Échap : quitter'; return; }
    el.hint.textContent = !r ? 'Sélectionnez une voie : liste, ou numéro + Entrée, ou Alt-clic sur son tracé'
      : (!r.line || !r.line.points.length) ? `Voie ${r.num} : cliquez sur la photo du pied vers le sommet`
        : S.selPts.length > 1 ? `${S.selPts.length} nœuds : glisser = déplacer ensemble · Suppr · N : type · B : relais · Échap : désélectionner`
        : S.selPt != null && r.line.points.length >= 2 ? 'Glisser une poignée (Alt : indépendante) · N : type du nœud · Maj-clic sur le tracé : insérer · clic droit : retirer · B : relais'
          : 'Clic : ajouter · Maj-clic : insérer · glisser : déplacer · clic droit : retirer · N : type du nœud · B : relais';
  }

  // ----- actions sur les voies -----
  function selectRoute(id) {
    closeTool(); S.magnet = null;
    if (S.tab !== 'routes') showTab('routes');
    S.sel = id; S.selPt = null; S.hoverPt = null;
    const r = selRoute();
    if (r && r.line && r.line.photo !== S.photoId && S.photos.some(p => p.id === r.line.photo)) { S.photoId = r.line.photo; loadPhoto(); }
    renderList(); renderForm(); renderSvg(); updateHint();
  }
  function deselect() { closeTool(); S.magnet = null; S.sel = null; S.selPt = null; renderList(); renderForm(); renderSvg(); updateHint(); }

  function nextNum() {
    const used = new Set(S.routes.map(r => r.num));
    const ints = S.routes.map(r => parseInt(r.num, 10)).filter(n => !isNaN(n));
    let n = (ints.length ? Math.max(...ints) : 0) + 1;
    while (used.has(String(n))) n++;
    return String(n);
  }
  function addRoute() {
    pushHistory();
    const nr = { id: uid++, num: nextNum(), name: 'Nouvelle voie', grade: '', description: '', warning: '', openers: [], status: '', length: 0, pitches: [], band: '?', color: unknownBand().color, text: unknownBand().text, line: null };
    applyGrade(nr);
    const i = S.routes.findIndex(r => r.id === S.sel);
    S.routes.splice(i >= 0 ? i + 1 : S.routes.length, 0, nr);
    selectRoute(nr.id);
    updateStatus();
    const inp = $('#f-name'); if (inp) { inp.focus(); inp.select(); }
  }
  function deleteRoute() {
    const r = selRoute(); if (!r) return;
    if (!confirm(`Supprimer la voie « ${r.num} — ${r.name} » ?`)) return;
    pushHistory();
    S.routes = S.routes.filter(x => x.id !== r.id);
    deselect(); updateStatus();
  }
  function moveRoute(d) {
    const i = S.routes.findIndex(r => r.id === S.sel), j = i + d;
    if (i < 0 || j < 0 || j >= S.routes.length) return;
    pushHistory();
    [S.routes[i], S.routes[j]] = [S.routes[j], S.routes[i]];
    renderList(); renderForm(); updateStatus();
  }
  function clearLine() { const r = selRoute(); if (!r) return; closeTool(); pushHistory(); r.line = null; S.selPt = null; renderAll(); }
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
  // Clic : ajoute un point en fin de tracé. Maj+clic : près de la courbe, insère un point SANS la déformer
  // (de Casteljau sur le segment le plus proche) ; loin de la courbe, insère un point sur le segment de polyligne le plus proche.
  const SNAP_PX = 14; // distance écran max à la courbe pour l'insertion sans déformation
  async function addPoint(ev, shift) {
    const r = selRoute();
    if (!r) return toast('Sélectionnez d\'abord une voie');
    const [x, y] = toNorm(ev);
    if (x < 0 || x > 1 || y < 0 || y > 1) return;
    const l = r.line;
    if (l && l.points.length && l.photo !== S.photoId) return toast('Le tracé de cette voie est sur une autre photo', 'warn');
    if (shift && l && l.points.length >= 2) {
      const segs = await segsOf(r);
      if (r.line !== l || selRoute() !== r) return; // la voie a changé pendant l'attente
      const hit = segs && nearestOnCurve(segs, x * S.W, y * S.H);
      if (hit && hit.dist * S.view.s <= SNAP_PX) { insertOnCurve(r, segs, hit); return; }
    }
    pushHistory();
    const hadLine = !!r.line;
    const line = ensureLine(r);
    line.photo = S.photoId;
    let p = [r4(x), r4(y)];
    if (!shift && magnetActive()) { const m = magnetFind([x, y]); if (m) p = m.pos; } // aimant : sur le nœud d'une autre voie
    S.magnet = null;
    let at = line.points.length;
    if (shift && line.points.length >= 2) {
      let best = Infinity;
      for (let i = 0; i < line.points.length - 1; i++) {
        const d = distSeg(x * S.W, y * S.H, line.points[i][0] * S.W, line.points[i][1] * S.H, line.points[i + 1][0] * S.W, line.points[i + 1][1] * S.H);
        if (d < best) { best = d; at = i + 1; }
      }
    }
    insertPoint(line, at, p);
    S.selPt = at;
    if (!hadLine) renderForm(); // la voie vient d'avoir un tracé : sa fiche gagne les réglages du tracé
    renderList(); renderSvg(); updateStatus(); updateHint();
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
  function lineTools(r) {
    const l = r.line, few = l.points.length < 3;
    return h('div', { class: 'namebox linetools' },
      h('h3', null, 'Tracé'),
      h('div', { class: 'actions' },
        h('button', { class: 'btn sm', id: 'f-simplify', disabled: few, onclick: openSimplify,
          title: few ? 'Il faut au moins 3 points pour simplifier' : 'Remplacer le tracé par une courbe à moins de points (aperçu avant d\'appliquer)' }, 'Simplifier…'),
        h('button', { class: 'btn sm', id: 'f-common', disabled: !l.points.length, onclick: openCommon,
          title: l.points.length ? 'Reprendre le début du tracé d\'une autre voie de la photo (départ commun)' : 'Posez d\'abord le pied de la voie' }, 'Départ commun avec…')));
  }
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
    const tool = { kind: 'simplify', rid: r.id, preview: null, opener: '#f-simplify', seq: 0, timer: 0, focus: slider, apply: () => {
      const d = tool.res; if (S.tool !== tool || !d || d.points.length >= l.points.length || r.line !== l) return;
      pushHistory();
      l.points = d.points; l.nodes = d.nodes; l.belays = d.belays; // étiquette, cotation imposée, nom, sommet : inchangés
      const n0 = tool.n0;
      closeTool(); S.selPt = null;
      renderAll(); toast(`Tracé simplifié : ${n0} → ${d.points.length} points`);
      const b = $('#f-simplify'); if (b) b.focus();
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
    const tool = { kind: 'common', rid: r.id, preview: null, opener: '#f-common', seq: 0, timer: 0, focus: sel, apply: () => {
      const c = tool.cand; if (S.tool !== tool || !c || r.line !== tool.line) return;
      pushHistory();
      Object.assign(r.line, { points: c.line.points, nodes: c.line.nodes, belays: c.line.belays, label: c.line.label });
      closeTool(); S.selPt = null;
      renderAll(); toast('Départ commun appliqué');
      const b = $('#f-common'); if (b) b.focus();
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
    const on = !!(l && l.photo === S.photoId && l.points.length >= 2 && idx.length && idx.every(i => l.points[i]) && photo() && !S.hideLines);
    el.nodeBar.hidden = !on;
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
    if (hd) { down.type = 'handle'; down.h = startHandle(hd.dataset.handle); if (!down.h) down = null; }
    else if (nt) { down.type = 'ntag'; down.id = +nt.dataset.ntag; }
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
    else if (down.ctrl && selectableRoute()) { down.type = 'rect'; down.add = ev.shiftKey; } // Ctrl + glisser sur le fond : rectangle de sélection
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
      // aimant : anneau sur le nœud d'une autre voie qu'un clic accrocherait (pas sur un objet existant, ni Maj / Ctrl / Alt)
      let m = null;
      if (S.ptr && selRoute() && !S.tool && magnetActive() && !S.hideLines && !S.align && !S.calib && !ev.shiftKey && !ev.ctrlKey && !ev.metaKey && !ev.altKey
        && !(ev.target.closest && ev.target.closest('[data-pt],[data-handle],[data-badge],[data-gtag],[data-ntag]')) && S.ptr[0] >= 0 && S.ptr[0] <= 1 && S.ptr[1] >= 0 && S.ptr[1] <= 1) m = magnetFind(S.ptr);
      const mk = m ? m.key : null, was = S.magnet ? S.magnet.key : null;
      if (mk !== was) S.magnet = m;
      if (i !== S.hoverPt || mk !== was) { S.hoverPt = i; renderSvg(); }
      return;
    }
    const dx = ev.clientX - down.x, dy = ev.clientY - down.y;
    if (!down.moved && Math.hypot(dx, dy) > 3) {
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
      setSelPts([]); S.magnet = null; renderSvg(); updateHint();
      return;
    }
    if (d.type === 'pt') { if (!d.moved && d.reduce) setSelPts([d.idx]); S.magnet = null; renderSvg(); updateHint(); return; }
    if (d.type === 'handle') { S.dragHandle = false; renderSvg(); updateHint(); return; }
    if (d.type === 'badge' || d.type === 'gtag' || d.type === 'ntag') {
      if (!d.moved) selectRoute(d.id); else { renderForm(); renderSvg(); }
      return;
    }
    if (d.type === 'align') return;
    if (d.type === 'calib') { if (!d.moved) calibClick(d.ev); return; }
    if (d.type === 'pan' || d.moved) return;
    // clic sur le fond ou sur un tracé
    const t = d.target.closest ? d.target : d.target.parentNode;
    const hit = t.closest('[data-route]');
    if (hit && (S.sel == null || d.alt)) { selectRoute(+hit.dataset.route); return; }
    if (S.hideLines) return toast('Tracés masqués (H) : appuyez sur H pour les afficher', 'warn');
    if (S.sel == null) return toast('Sélectionnez d\'abord une voie (liste ou numéro + Entrée)');
    addPoint(d.ev, d.shift);
  };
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
      if (S.buf) setBuf(''); else if (S.selPts.length) { S.selPt = null; renderSvg(); updateHint(); } else if (S.sel != null) deselect();
      return;
    }
    if (k === 'Enter') {
      if (S.buf) {
        const q = S.buf.toLowerCase();
        const r = S.routes.find(x => String(x.num).toLowerCase() === q);
        setBuf('');
        if (r) selectRoute(r.id); else toast('Pas de voie numéro ' + q);
      }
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
      h('p', { class: 'note', style: { marginTop: 0 } }, 'Image de référence superposée à la photo affichée, à caler pour comparer (touches V, C, A, [ ]).'),
      h('label', null, 'Affichée', el.refSel),
      h('label', { class: 'inline', style: { marginTop: '.75rem' } }, el.refShow, 'Visible (V) · maintenir C : 100 %'),
      h('label', null, 'Libellé', el.refLabel),
      h('label', null, 'Opacité ', el.refOpVal, el.refOp),
      h('div', { class: 'row4' }, num(0, 'dx', 0.001), num(1, 'dy', 0.001), num(2, 'échelle', 0.01, 0.02), num(3, 'rot. °', 0.25)),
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
  function needRef() { if (curRef()) return true; toast('Choisissez ou importez d\'abord une référence (onglet « Référence »)', 'warn'); return false; }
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
    const fd = new FormData();
    fd.append('kind', 'reference'); fd.append('mtime', String(S.mtime)); fd.append('file', f);
    try {
      toast('Envoi de ' + f.name + '…');
      const res = await api(API + '/photo', { method: 'POST', body: fd });
      pushHistory(); S.refKey = null;
      const r = { rid: uid++, file: res.file, label: f.name.replace(/\.[^.]+$/, ''), url: res.url, w: res.w, h: res.h, opacity: res.opacity, transform: res.transform.slice() };
      p.references.push(r);
      S.refSel = r.rid; S.refVisible = true;
      refChanged();
      toast('Référence ajoutée : enregistrez pour la conserver');
    } catch (e) {
      if (e.status === 409) conflict(e.message); else toast('Envoi impossible : ' + e.message, 'err');
    }
  }

  // ----- enregistrement -----
  function banner(kind, msg, ...buttons) {
    el.banner.replaceChildren();
    if (!msg) return;
    el.banner.replaceChildren(h('div', { class: 'banner ' + (kind || '') }, h('span', null, msg), ...buttons));
  }
  async function save() {
    if (S.saving) return;
    if (!dirty()) return toast('Rien à enregistrer');
    S.saving = true; updateStatus();
    try {
      const body = JSON.stringify({ mtime: S.mtime, ...payload() });
      const res = await api(API, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body });
      // les voies reviennent dans le même ordre : on associe les identifiants
      const old = S.routes;
      S.origById = new Map();
      res.routes.forEach((sr, i) => {
        const cr = old[i];
        if (!cr) return;
        S.origById.set(cr.id, i);
        grades.set(sr.grade, { band: sr.band, color: sr.color, text: sr.text, valid: true });
        Object.assign(cr, { band: sr.band, color: sr.color, text: sr.text });
        // les longueurs reviennent dans le même ordre : leur position dans le fichier est mise à jour
        (cr.pitches || []).forEach((pi, j) => { S.pitchOrig.set(pi.pid, j); const sp = sr.pitches[j]; if (sp) Object.assign(pi, { band: sp.band, color: sp.color, text: sp.text }); });
      });
      S.illOrig = new Map(); S.illustrations.forEach((il, i) => S.illOrig.set(il.iid, i));
      for (const ts of topo.sectors) if (ts.site === site && ts.slug === slug) ts.name = res.name;
      const sts = mySite(), sec = sts && sts.sectors.find(x => x.slug === slug); if (sec) sec.name = res.name;
      S.mtime = res.mtime;
      S.refOrig = new Map();
      for (const p of S.photos) p.references.forEach((r, i) => S.refOrig.set(r.rid, i));
      S.savedJSON = payloadJSON();
      S.extChanged = false;
      banner();
      toast('Enregistré');
      if (res.issues && res.issues.length) toast('Attention : ' + res.issues.slice(0, 3).join(' ; '), 'warn');
    } catch (e) {
      if (e.status === 409) conflict(e.message); else toast('Échec de l\'enregistrement : ' + e.message, 'err');
    } finally {
      S.saving = false; renderList(); renderSvg(); updateStatus();
    }
  }
  function conflict(msg) {
    banner('', msg || 'Le fichier a été modifié sur le disque.',
      h('button', { class: 'btn sm', onclick: reloadFromDisk }, 'Recharger depuis le disque'),
      h('button', { class: 'btn sm', onclick: () => banner() }, 'Garder mon travail ouvert'));
  }
  async function reloadFromDisk() {
    if (dirty() && !confirm('Abandonner vos modifications non enregistrées et recharger le fichier ?')) return;
    try {
      const d = await api(API);
      loadFrom(d);
      S.savedJSON = payloadJSON(); S.undo = []; S.redo = []; S.sel = null; S.selPt = null; S.extChanged = false;
      if (!S.photos.some(p => p.id === S.photoId)) S.photoId = S.photos[0] && S.photos[0].id;
      banner(); loadPhoto(); renderAll(); toast('Rechargé');
    } catch (e) { toast('Rechargement impossible : ' + e.message, 'err'); }
  }
  // modification externe : surveillance légère de la date du fichier
  async function pollExternal() {
    if (S.saving || S.extChanged || document.hidden) return;
    try {
      const d = await api(API);
      if (d.mtime !== S.mtime && !S.saving) {
        S.extChanged = true;
        conflict('Le fichier du secteur a été modifié en dehors de l\'éditeur. L\'enregistrement est bloqué tant que vous n\'avez pas rechargé.');
      }
    } catch (e) { /* serveur arrêté ou fichier en cours d'écriture */ }
  }
  setInterval(pollExternal, 4000);
  window.addEventListener('focus', pollExternal);

  async function uploadPhoto(ev) {
    const f = ev.target.files[0]; ev.target.value = '';
    if (!f) return;
    const fd = new FormData();
    fd.append('mtime', String(S.mtime)); fd.append('file', f);
    try {
      toast('Envoi de ' + f.name + '…');
      const res = await api(API + '/photo', { method: 'POST', body: fd });
      const have = new Set(S.photos.map(p => p.id));
      const added = wrapPhotos(res.photos.filter(p => !have.has(p.id)));
      S.photos = [...S.photos, ...added];
      // la photo est déjà dans le fichier : elle fait partie de l'état enregistré (sinon le secteur paraîtrait modifié)
      const sv0 = JSON.parse(S.savedJSON);
      for (const p of added) { sv0.photos.push(photoPayload(p)); sv0.photo_order.push(p.id); }
      S.savedJSON = JSON.stringify(sv0);
      S.mtime = res.mtime;
      S.photoId = S.photos[S.photos.length - 1].id;
      S.refSel = null; S.align = false; S.calib = null;
      if (S.sel != null) { S.sel = null; S.selPt = null; }
      loadPhoto(); renderAll();
      toast('Photo ajoutée');
    } catch (e) {
      if (e.status === 409) conflict(e.message); else toast('Envoi impossible : ' + e.message, 'err');
    }
  }

  // ----- démarrage -----
  initNodeBar();
  showTab('routes');
  loadPhoto();
  renderAll();
  window.__topoEditor = { S, payload, dirty, selectRoute, save, RefMath, curRef, undo, redo, showTab }; // pour les tests automatisés
}
