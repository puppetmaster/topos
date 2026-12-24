'use strict';
/* Routage de l'éditeur et point d'entrée : /edit, /edit/sites, /edit/topo/…, /edit/site/…, anciennes adresses ; chargé
   en dernier (les pages — library.js, topo.js, site.js, theme.js — et les fichiers sector-*.js sont chargés avant). */

// ---------- routage ----------
const errorPage = (title, msg, file, back) => {
  document.title = title + ' · Croquis';
  $('#app').replaceChildren(h('div', { class: 'shell' }, appHeader({ active: back && back.active || 'topos', web: null, crumbs: [{ label: back && back.label || tr('Topos'), href: back && back.href || '/edit' }, { label: title }] }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pagewrap' },
      h('div', { class: 'banner', role: 'alert' }, h('div', null, h('strong', null, title), h('p', { class: 'errmsg' }, msg),
        file ? h('p', { class: 'note' }, tr('Fichier à corriger : '), h('code', null, file)) : null)),
      h('p', null, h('a', { class: 'btn', href: back && back.href || '/edit' }, '← ' + (back && back.label || tr('Topos'))))))));
};

const RESERVED_TOP = new Set(['sites', 'topo', 'site']);
async function main() {
  const app = $('#app');
  try { WS = await api('/api/workspace'); } catch (e) {
    app.replaceChildren(h('p', { style: { padding: '2rem' } }, tr('Impossible d\'ouvrir ce dossier : ') + e.message));
    return;
  }
  if (WS.standalone) { // topo autonome : un seul topo, son identifiant est stable ; il doit se charger
    CTX.topo = WS.topos[0].slug;
    try { topo = await api('/api/topo'); } catch (e) { errorPage(tr('Ce topo ne peut pas s\'ouvrir'), WS.topos[0].error || e.message, WS.topos[0].error_file || null); return; }
  }
  const parts = location.pathname.replace(/^\/edit\/?/, '').split('/').filter(Boolean).map(safeDecode);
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
  // topo autonome : l'accueil n'aurait qu'une carte ; on ouvre directement le topo
  if (!parts.length) { if (WS.standalone) { go(topoURL(CTX.topo)); return; } await PAGES.topos(); return; }
  if (parts[0] === 'sites' && parts.length === 1) { await PAGES.sites(); return; }
  if (parts[0] === 'topo' && parts.length >= 2 && (parts.length <= 3 || (parts[2] === '_pages' && parts.length <= 5))) {
    const tab = { undefined: '', _infos: '-infos', _apparence: '-theme', _pages: '-pages', _traductions: '-translations' }[parts[2]];
    if (tab === undefined) { errorPage(tr('Page inconnue'), tr('Cette adresse ne mène à aucune page de l\'éditeur.')); return; }
    const ts = WS.topos.find(x => x.slug === parts[1]);
    if (!ts) { errorPage(tr('Topo introuvable'), tr('Aucun topo « ') + parts[1] + tr(' » dans ce dossier.')); return; }
    if (ts.error) { errorPage(tr('Ce topo ne peut pas s\'ouvrir'), ts.error, ts.error_file || null); return; } // déjà connu : pas de requête vouée à l'échec
    CTX.topo = ts.slug;
    try { topo = await api('/api/topo'); } catch (e) { errorPage(tr('Ce topo ne peut pas s\'ouvrir'), e.message, ts.error_file || null); return; }
    await PAGES['topo' + tab](ts.slug, parts.slice(3).join('/'));
    return;
  }
  if (parts[0] === 'site' && parts.length >= 2 && (parts.length <= 3 || (parts.length === 4 && parts[2] === '_pages'))) {
    const sc = WS.sites.find(x => x.slug === parts[1]);
    const back = { active: 'sites', label: tr('Sites'), href: '/edit/sites' };
    if (!sc) { errorPage(tr('Site introuvable'), tr('Aucun site « ') + parts[1] + tr(' » dans ce dossier.'), null, back); return; }
    if (sc.error) { errorPage(tr('Ce site ne peut pas s\'ouvrir'), sc.error, sc.error_file, back); return; }
    CTX.topo = chooseTopoFor(sc);
    try { topo = await api('/api/topo'); } catch (e) { errorPage(tr('Aperçu impossible'), tr('Le topo « ') + CTX.topo + tr(' » qui sert à l\'aperçu de ce site ne se charge pas : ') + e.message, null, back); return; }
    if (parts.length === 2) await PAGES.site(parts[1]);
    else if (parts[2] === '_infos') await PAGES['site-infos'](parts[1]);
    else if (parts[2] === '_pages') await PAGES['site-pages'](parts[1], parts[3] || '');
    else if (parts[2].startsWith('_')) errorPage(tr('Page inconnue'), tr('Cette adresse ne mène à aucune page de l\'éditeur.'), null, back);
    else await editorPage(parts[1], parts[2]);
    return;
  }
  errorPage(tr('Page inconnue'), tr('Cette adresse ne mène à aucune page de l\'éditeur.'));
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
  errorPage(tr('Secteur introuvable'), tr('Aucun secteur « ') + slug + ' ».', null, { active: 'sites', label: tr('Sites'), href: '/edit/sites' });
}

// Page de choix : l'adresse /edit/<secteur> désigne des secteurs de même identifiant dans plusieurs sites.
function choicePage(slug, found) {
  setTitle(false, tr('Quel secteur ?'));
  const app = $('#app');
  app.className = '';
  app.replaceChildren(h('div', { class: 'shell' }, appHeader({ active: 'sites', web: null, crumbs: [{ label: tr('Sites'), href: '/edit/sites' }, { label: tr('Quel secteur ?') }] }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pagewrap' },
      h('h1', null, tr('Quel secteur ouvrir ?')),
      h('p', { class: 'helpline' }, tr('Plusieurs sites ont un secteur « ') + slug + tr(' » : cette ancienne adresse ne suffit plus. Choisissez le site.')),
      h('ul', { class: 'choicelist' }, found.map(x => h('li', null, h('a', { class: 'btn', href: '/edit/site/' + enc(x.site) + '/' + enc(x.slug) }, h('strong', null, x.name), h('span', { class: 'muted' }, tr(' — site ') + nameOf(x.site, WS.sites))))))))));
}

// ---------- éditeur de secteur ----------
// L'éditeur d'un secteur tient en plusieurs fichiers (sector-*.js) qui partagent S (état), el (DOM) et leurs
// fonctions par la portée globale des scripts classiques. editorPage() en est le chef d'orchestre : elle charge le
// secteur puis exécute, dans l'ordre, les installations init*() de chaque fichier (les instructions qui, avant le
// découpage, s'enchaînaient dans une seule fermeture).
async function editorPage(siteArg, slugArg) {
  site = siteArg; slug = slugArg;
  API = secAPI(site, slug); // toutes les requêtes du secteur passent par la route de son site
  try { data = await api(API); } catch (e) {
    const known = (typeof topo !== 'undefined' && topo && (topo.sites || []).find(x => x.slug === site)) || null;
    errorPage(tr('Secteur introuvable'), tr('Aucun secteur « ') + slug + tr(' » dans ce site.') + ' (' + e.message + ')', null,
      known ? { active: 'sites', label: known.name || site, href: siteURL(site) } : { active: 'sites', label: tr('Sites'), href: '/edit/sites' });
    return;
  }
  setTitle(false, data.name, siteName());
  initState();
  initDom();
  initView();
  initPointer();
  initStart();
}
