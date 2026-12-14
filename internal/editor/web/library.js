'use strict';
/* Pages « Topos » (accueil), « Sites », page d'un topo (onglet Sites) et page d'un site (onglet Secteurs), plus les
   actions qui les accompagnent (créer, renommer, dupliquer, supprimer, ajouter ou retirer un site, convertir).
   Chargé après common.js (h, sv, api, jsonPost, dialog, kebab, toast, appHeader, lvChip, WS, CTX, topo, PAGES, URL…) ;
   s'inscrit dans PAGES (voir le routage de edit.js).
   Lecture : GET /api/workspace (tout l'espace de travail), GET /api/t/<topo>/topo (un topo).
   Écriture : /api/library/… (topos et sites : structurel, exclusif côté serveur), /api/t/<topo>/… (secteurs).
   Aucun innerHTML : tout le DOM est construit par h() ; les noms sont toujours du texte. */

const thumbW = (u, w) => (u && u.startsWith('/media/') ? u + (u.includes('?') ? '' : '?w=' + w) : u);
const bgStyle = (u, w) => (u ? { backgroundImage: `url("${thumbW(u, w || 480)}")` } : {});
const joinNames = names => names.join(', ');
const statsLine = (...parts) => parts.filter(Boolean).join(' · ');

// ---------------------------------------------------------------------------
// Composants
// ---------------------------------------------------------------------------

// Sens interdit : voir warnSign (common.js). Pastille « Interdiction » avec son mot.
const warnBadge = label => h('span', { class: 'warnbadge' }, warnSign(label), h('span', { class: 'warntxt' }, 'Interdiction'));
// site en construction (draft) : publié seulement nommé, grisé
const draftBadge = () => h('span', { class: 'draftbadge', title: 'Publié seulement nommé, grisé, sans ses pages' }, 'En construction');

// Vignette de repli d'un topo ou d'un site sans image : icône du niveau et initiale.
const noCover = (level, name) => h('div', { class: 'nocover lv-' + level, 'aria-hidden': 'true' }, lvIcon(level), h('span', null, (name || '?').trim().charAt(0).toUpperCase()));

// Liste de liens vers des topos (« Utilisé dans : A, B »).
function topoLinks(list) {
  const out = [];
  list.forEach((t, i) => { if (i) out.push(', '); out.push(h('a', { href: topoURL(t.slug) }, t.title)); });
  return out;
}

// Titre de page : nom (h1) ; la pastille du niveau est déjà dans le fil, juste au-dessus.
const pageTitle = (level, name, sub) => h('div', { class: 'pagehead lv-' + level },
  h('h1', null, h('span', { class: 'ptitle' }, name)),
  sub ? h('p', { class: 'subtitle' }, sub) : null);

// Rafraîchit l'espace de travail quand la fenêtre reprend le focus (fichiers modifiés à la main) et que rien n'est ouvert.
function refreshOnFocus(render) {
  let busy = false;
  const check = async () => {
    if (busy || document.hidden || $('.modal') || openMenu) return;
    busy = true;
    try {
      const w = await api('/api/workspace');
      if (JSON.stringify(w) !== JSON.stringify(WS) && !$('.modal')) { WS = w; if (CTX.topo && WS.standalone) topo = await api('/api/topo'); render(); }
    } catch (e) { /* serveur arrêté : ignoré */ } finally { busy = false; }
  };
  window.addEventListener('focus', check);
  document.addEventListener('visibilitychange', check);
  liveEvents('workspace', check); // topo, site créé ou supprimé ailleurs : la liste suit
}

// Bloc d'erreur d'un topo ou d'un site qui ne se charge pas : message lisible, fichier à corriger, le reste reste utilisable.
const errorBlock = (what, msg, file) => h('div', { class: 'cerr', role: 'group', 'aria-label': 'Erreur' },
  h('strong', null, '⚠ Ce ' + what + ' ne peut pas s\'ouvrir'),
  h('p', { class: 'errmsg' }, msg),
  file ? h('p', { class: 'note' }, 'Fichier à corriger : ', h('code', null, file)) : null);

// ---------------------------------------------------------------------------
// Dialogues et actions : topos
// ---------------------------------------------------------------------------

// Cases à cocher des sites d'une bibliothèque, dans l'ordre choisi (↑ ↓ pour le changer). chosen : tableau de slugs
// (modifié sur place) ; onChange() après chaque changement. Renvoie le nœud (fieldset).
function sitePicker(sites, chosen, onChange, legend) {
  const box = h('fieldset', { class: 'sitepicker' }, h('legend', null, legend));
  const draw = () => {
    box.replaceChildren(h('legend', null, legend), ...sites.map(sc => {
      const i = chosen.indexOf(sc.slug), on = i >= 0;
      const cb = h('input', { type: 'checkbox', checked: on, id: 'pick-' + sc.slug, onchange: () => {
        if (cb.checked) chosen.push(sc.slug); else chosen.splice(chosen.indexOf(sc.slug), 1);
        draw(); onChange(); const again = $('#pick-' + CSS.escape(sc.slug), box); if (again) again.focus();
      } });
      const move = d => { const j = chosen.indexOf(sc.slug) + d; [chosen[j - d], chosen[j]] = [chosen[j], chosen[j - d]]; draw(); onChange(); const b = $('[data-mv="' + CSS.escape(sc.slug + (d < 0 ? 'u' : 'd')) + '"]', box) || $('#pick-' + CSS.escape(sc.slug), box); if (b) b.focus(); };
      return h('div', { class: 'pickrow' + (on ? ' on' : '') },
        h('label', { for: 'pick-' + sc.slug }, cb, h('span', { class: 'pickname' }, sc.name),
          h('span', { class: 'muted' }, ' ' + statsLine(plural(sc.sectors, 'secteur', 'secteurs'), plural(sc.routes, 'voie', 'voies')))),
        on ? h('span', { class: 'pickorder' }, h('span', { class: 'ordnum', title: 'Place dans le topo' }, 'n° ' + (i + 1)),
          h('button', { class: 'btn sm icon', 'data-mv': sc.slug + 'u', title: 'Monter', 'aria-label': 'Monter ' + sc.name, disabled: i === 0, onclick: () => move(-1) }, '↑'),
          h('button', { class: 'btn sm icon', 'data-mv': sc.slug + 'd', title: 'Descendre', 'aria-label': 'Descendre ' + sc.name, disabled: i === chosen.length - 1, onclick: () => move(1) }, '↓')) : null);
    }));
  };
  draw();
  return box;
}

// « + Topo » : titre et sites à cocher (dans l'ordre). Renvoie le slug du nouveau topo, ou null.
async function createTopoFlow() {
  const sites = WS.sites.filter(s => !s.error);
  if (!sites.length) {
    const r = await dialog({ title: 'Créez d\'abord un site', confirm: 'Aller aux sites', wide: true,
      body: [h('p', null, 'Un topo se compose d\'un ou plusieurs sites d\'escalade de la bibliothèque, et elle n\'en a pas encore. Créez un site (une falaise, avec son premier secteur), puis revenez ici.')] });
    if (r) location.href = '/edit/sites';
    return null;
  }
  const chosen = [];
  const r = await dialog({
    title: 'Nouveau topo', confirm: 'Créer le topo', wide: true,
    body: [h('p', { class: 'note' }, 'Un topo est le document que vous publiez : titre, informations, apparence et sites d\'escalade choisis dans la bibliothèque. Vous pourrez ajouter, retirer et réordonner ses sites ensuite.')],
    fields: [{ label: 'Titre du topo', placeholder: 'ex. Côte-d\'Or', maxlength: WS.limits.title }],
    valid: v => v[0].trim() !== '' && chosen.length > 0,
    after: ctl => sitePicker(sites, chosen, ctl.sync, 'Sites du topo (cochez ; ↑ ↓ pour l\'ordre)'),
  });
  if (!r) return null;
  try {
    const res = await jsonPost('/api/library/topos', { title: r[0].trim(), sites: chosen });
    toast('Topo créé');
    return res.slug;
  } catch (e) { toast('Création impossible : ' + e.message, 'err'); return null; }
}

async function renameTopoFlow(t) {
  const r = await dialog({ title: 'Renommer le topo', confirm: 'Renommer', fields: [{ label: 'Titre du topo', value: t.title, maxlength: WS.limits.title }],
    body: [h('p', { class: 'note' }, 'Seul le titre change : le dossier du topo et son adresse restent les mêmes.')],
    valid: v => v[0].trim() !== '' && v[0].trim() !== t.title });
  if (!r) return false;
  try { await jsonPost('/api/library/topos/' + enc(t.slug) + '/rename', { title: r[0].trim(), mtime: t.mtime }); toast('Topo renommé'); return true; } catch (e) { toast('Renommage impossible : ' + e.message, 'err'); return false; }
}

async function duplicateTopoFlow(t) {
  const r = await dialog({ title: 'Dupliquer le topo', confirm: 'Dupliquer', fields: [{ label: 'Titre de la copie', value: t.title + ' (copie)', maxlength: WS.limits.title }],
    body: [h('p', { class: 'note' }, 'La copie reprend les informations, l\'apparence et les images du topo, et choisit les mêmes sites (ils restent partagés : un site n\'est pas copié).')],
    valid: v => v[0].trim() !== '' });
  if (!r) return null;
  try { const res = await jsonPost('/api/library/topos/' + enc(t.slug) + '/duplicate', { title: r[0].trim() }); toast('Topo dupliqué'); return res.slug; } catch (e) { toast('Duplication impossible : ' + e.message, 'err'); return null; }
}

async function deleteTopoFlow(t) {
  const r = await dialog({
    title: 'Supprimer le topo', confirm: 'Supprimer', danger: true,
    body: [
      h('p', null, 'Le topo « ', h('strong', null, t.title), ' » (informations, apparence, images) sera déplacé dans la corbeille de la bibliothèque (', h('code', null, WS.trashDir + '/'), ') : rien n\'est effacé.'),
      h('p', null, 'Ses sites ne sont pas touchés : ils restent dans la bibliothèque et dans les autres topos.'),
      h('p', null, 'Pour confirmer, tapez le titre du topo : ', h('strong', null, t.title)),
    ],
    fields: [{ label: 'Titre du topo', maxlength: 200 }], valid: v => v[0] === t.title });
  if (!r) return false;
  try { const res = await jsonPost('/api/library/topos/' + enc(t.slug) + '/delete', { title: r[0] }); toast('Topo déplacé dans ' + res.trashed); return true; } catch (e) { toast('Suppression impossible : ' + e.message, 'err'); return false; }
}

// Conversion d'un topo autonome en bibliothèque (copie vers un dossier frère ; les sources ne sont jamais modifiées).
async function convertLibraryFlow() {
  let name = WS.folder + '-bibliotheque';
  for (;;) {
    const r = await dialog({
      title: 'Convertir en bibliothèque', confirm: 'Voir le plan', wide: true,
      body: [
        h('p', null, 'Une bibliothèque réunit des sites partagés et plusieurs topos qui les choisissent. Ce topo et ses sites sont ', h('strong', null, 'copiés'), ' dans un nouveau dossier, à côté de celui-ci : ', h('strong', null, 'rien n\'est modifié ni supprimé ici'), '.'),
        h('p', { class: 'note' }, 'Choisissez le nom du nouveau dossier (un simple nom, pas un chemin). Le plan est montré avant toute copie.'),
      ],
      fields: [{ label: 'Nom du dossier de la bibliothèque', value: name, maxlength: 64 }], valid: v => v[0].trim() !== '' });
    if (!r) return;
    name = r[0].trim();
    let plan;
    try { plan = await jsonPost('/api/library/convert', { name, dry_run: true }); } catch (e) {
      await dialog({ title: 'Conversion impossible', confirm: 'OK', hideCancel: true, body: [h('p', null, e.message)] });
      continue;
    }
    const ext = plan.sites.flatMap(s => s.external);
    const go = await dialog({
      title: 'Plan de la conversion', confirm: 'Copier en bibliothèque', wide: true,
      body: [
        h('p', null, 'Une bibliothèque « ', h('strong', null, plan.name), ' » sera créée dans le dossier ', h('code', null, plan.folder), ', à côté de celui-ci.'),
        h('h3', null, plural(plan.topos.length, 'topo', 'topos')),
        h('ul', null, plan.topos.map(t => h('li', null, h('strong', null, t.title), ' : ' + plural(t.routes, 'voie', 'voies') + ', ' + plural(t.sites.length, 'site', 'sites') + ' (' + joinNames(t.sites.map(sl => nameOf(sl, plan.sites))) + ')'))),
        h('h3', null, plural(plan.sites.length, 'site', 'sites')),
        h('ul', null, plan.sites.map(s => h('li', null, h('strong', null, s.name), ' : ' + plural(s.routes, 'voie', 'voies')))),
        ext.length ? h('details', { class: 'plan' }, h('summary', null, 'Images partagées copiées dans leur site (' + ext.length + ')'), h('ul', null, ext.map(x => h('li', null, h('code', null, x))))) : null,
        h('p', { class: 'note' }, 'Les voies, les tracés, la page web et le PDF restent identiques. Le dossier actuel reste intact et continue de fonctionner.'),
      ].filter(Boolean) });
    if (!go) continue;
    try {
      const res = await jsonPost('/api/library/convert', { name });
      await dialog({
        title: 'Bibliothèque créée', confirm: 'OK', hideCancel: true, wide: true,
        body: [
          h('p', null, 'La bibliothèque « ', h('strong', null, res.name), ' » est prête, à côté de ce dossier. Ce dossier-ci n\'a pas été modifié.'),
          h('p', null, 'Pour l\'ouvrir, arrêtez ce serveur (Ctrl+C) puis lancez dans un terminal :'),
          h('pre', { class: 'cmd' }, res.command),
          h('p', { class: 'note' }, h('button', { class: 'btn sm', onclick: async ev => {
            try { await navigator.clipboard.writeText(res.command); ev.target.textContent = 'Copié'; } catch (e) { toast('Copie impossible : sélectionnez la commande', 'err'); }
          } }, 'Copier la commande')),
        ] });
    } catch (e) { toast('Conversion impossible : ' + e.message, 'err'); }
    return;
  }
}

// Explication affichée quand « + Topo » est désactivé (topo autonome). « Masquer » la réduit à une ligne (mémorisé dans
// le navigateur, pour toutes les pages) ; « Pourquoi ? » la redéploie. La conversion reste à portée dans les deux cas.
function standaloneNote() {
  const box = h('div', { class: 'standalonenote' });
  const set = v => { try { localStorage.setItem('topo.edit.standnote', v); } catch (e) { /* ignoré */ } };
  const paint = focusSel => {
    let compact = false;
    try { compact = localStorage.getItem('topo.edit.standnote') === '0'; } catch (e) { /* stockage indisponible : déployée */ }
    box.classList.toggle('compact', compact);
    const convert = h('button', { class: compact ? 'btn sm' : 'btn', id: 'convert-lib', onclick: convertLibraryFlow }, 'Convertir en bibliothèque…');
    box.replaceChildren(...(compact ? [
      h('p', null, h('strong', null, 'Topo autonome'), ' : un seul topo, des sites qui ne sont pas partagés.'),
      h('button', { class: 'btn sm', id: 'standalone-more', 'aria-expanded': 'false', onclick: () => { set('1'); paint('#standalone-hide'); } }, 'Pourquoi ?'),
      convert,
    ] : [
      h('p', null, h('strong', null, 'Ce dossier est un topo autonome.'), ' Il ne contient qu\'un topo, et ses sites ne sont partagés avec aucun autre. Pour créer d\'autres topos et partager des sites entre eux, convertissez-le en bibliothèque : le topo et ses sites sont copiés dans un nouveau dossier, sans rien modifier ici.'),
      h('div', { class: 'actions' }, convert,
        h('button', { class: 'btn', id: 'standalone-hide', onclick: () => { set('0'); paint('#standalone-more'); } }, 'Masquer cette explication')),
    ]));
    const f = focusSel && box.querySelector(focusSel); if (f) f.focus();
  };
  paint();
  return box;
}

// ---------------------------------------------------------------------------
// Dialogues et actions : sites
// ---------------------------------------------------------------------------

// Crée un site. Bibliothèque : dans la bibliothèque (et, si addTo, dans ce topo). Topo autonome : dans le dossier du topo
// (un topo hérité propose d'abord de passer au format à sites : jamais automatiquement). Renvoie le slug, ou null.
async function createSiteFlow(o) {
  o = o || {};
  if (WS.standalone && topo && isLegacy() && !await convertFlow({ isDirty: o.isDirty, why: 'Pour ajouter un site, ce topo doit d\'abord passer au format à sites.' })) return null;
  const r = await dialog({
    title: 'Nouveau site', confirm: 'Créer', wide: true,
    body: [h('p', { class: 'note' }, 'Un site d\'escalade (falaise, massif) regroupe des secteurs, avec leurs photos et leurs voies.' + (WS.standalone
      ? ' Il est créé dans le dossier du topo.'
      : ' Il est créé dans la bibliothèque' + (o.addTo ? ' et ajouté à ce topo' : ' ; il ne figure dans aucun topo tant que vous ne l\'ajoutez pas à un topo') + '.')
      + ' Description, accès, position et panorama se règlent ensuite sur la page du site.')],
    fields: [{ label: 'Nom du site', placeholder: 'ex. Falaise du Moulin', maxlength: WS.limits.site_name }, { label: 'Premier secteur (facultatif)', placeholder: 'Premier secteur', maxlength: 120 }],
    valid: v => v[0].trim() !== '',
  });
  if (!r) return null;
  try {
    let res;
    if (WS.standalone) { await refreshTopo(); res = await jsonPost('/api/sites', { name: r[0].trim(), sector: r[1].trim(), topo_mtime: topo.topoMTime }); }
    else res = await jsonPost('/api/library/sites', { name: r[0].trim(), sector: r[1].trim(), add_to: o.addTo || '', mtime: o.addTo ? String(topo.topoMTime) : '0' });
    toast('Site créé');
    return res.site;
  } catch (e) { toast('Création impossible : ' + e.message, 'err'); return null; }
}

// Supprime un site (dossier entier déplacé dans la corbeille) après saisie de son nom ; renvoie true si fait.
// Bibliothèque : refusée, avec la liste des topos, tant qu'un topo l'utilise. Topo autonome : jamais le dernier site.
async function deleteSiteFlow(sc) {
  const name = sc.name;
  if (!WS.standalone && sc.used_by && sc.used_by.length) {
    await dialog({ title: 'Suppression impossible', confirm: 'OK', hideCancel: true, wide: true, body: [
      h('p', null, 'Le site « ', h('strong', null, name), ' » est utilisé dans ' + (sc.used_by.length > 1 ? 'ces topos' : 'ce topo') + ' :'),
      h('ul', null, sc.used_by.map(t => h('li', null, h('a', { href: topoURL(t.slug) }, t.title)))),
      h('p', null, 'Retirez-le d\'abord de ' + (sc.used_by.length > 1 ? 'chacun d\'eux' : 'ce topo') + ' (bouton « Retirer du topo » de l\'onglet Sites du topo) : il ne sera alors plus utilisé et pourra être supprimé.')] });
    return false;
  }
  if (WS.standalone && WS.sites.length <= 1) {
    await dialog({ title: 'Suppression impossible', confirm: 'OK', hideCancel: true, body: [h('p', null, 'Un topo contient au moins un site : créez-en un autre avant de supprimer « ' + name + ' ».')] });
    return false;
  }
  const r = await dialog({
    title: 'Supprimer le site', confirm: 'Supprimer', danger: true,
    body: [
      h('p', null, 'Le site « ', h('strong', null, name), ' » (' + plural(sc.sectors, 'secteur', 'secteurs') + ', ' + plural(sc.routes || 0, 'voie', 'voies') + ', photos) sera déplacé dans la corbeille (', h('code', null, WS.trashDir + '/'), ') : rien n\'est effacé, vous pouvez le remettre à la main.'),
      h('p', null, 'Pour confirmer, tapez le nom du site : ', h('strong', null, name)),
    ],
    fields: [{ label: 'Nom du site', maxlength: 200 }], valid: v => v[0] === name });
  if (!r) return false;
  try {
    let res;
    if (WS.standalone) { await refreshTopo(); res = await jsonPost(siteAPI(sc.slug) + '/delete', { name: r[0], topo_mtime: topo.topoMTime }); }
    else res = await jsonPost('/api/library/sites/' + enc(sc.slug) + '/delete', { name: r[0] });
    toast('Site déplacé dans ' + res.trashed);
    return true;
  } catch (e) {
    if (e.status === 400 && /utilisé/.test(e.message)) await dialog({ title: 'Suppression refusée', confirm: 'OK', hideCancel: true, wide: true, body: [h('p', null, e.message)] });
    else toast('Suppression impossible : ' + e.message, 'err');
    return false;
  }
}

// ---------------------------------------------------------------------------
// Aperçu avec : le topo dont le thème, la cotation et la mise en page servent à afficher un site
// ---------------------------------------------------------------------------
function previewWith(site, guard) {
  if (!libMode()) return null;
  const sc = WS.sites.find(x => x.slug === site);
  const used = sc ? sc.used_by : [];
  const wrap = (...kids) => h('div', { class: 'pwith' }, ...kids);
  if (!used.length) {
    return wrap(h('span', { class: 'pwlabel' }, 'Aperçu avec :'), h('span', { class: 'pwval' }, 'un topo provisoire'),
      h('span', { class: 'pwnote', title: 'Aucun topo n\'utilise ce site : l\'aperçu (thème, cotations, PDF, page web) utilise un topo provisoire créé en mémoire, avec le thème par défaut. Ajoutez le site à un topo pour voir son vrai rendu.' }, '(aucun topo ne l\'utilise ; thème par défaut)'));
  }
  if (used.length === 1) return wrap(h('span', { class: 'pwlabel' }, 'Aperçu avec :'), h('a', { class: 'pwval', href: topoURL(used[0].slug) }, used[0].title));
  const sel = h('select', { id: 'pwith', 'aria-label': 'Topo qui sert à l\'aperçu de ce site', onchange: ev => {
    const k = ev.target.value;
    if (k === CTX.topo) return;
    const u = new URL(location.href); u.searchParams.set('topo', k);
    const href = u.pathname + u.search;
    if (guard && !guard(href)) { ev.target.value = CTX.topo; return; }
    try { localStorage.setItem(pvKey(site), k); } catch (e) { /* stockage indisponible */ }
    location.href = href;
  } }, used.map(t => h('option', { value: t.slug, selected: t.slug === CTX.topo }, t.title)));
  return wrap(h('label', { class: 'pwlabel', for: 'pwith' }, 'Aperçu avec :'), sel);
}

// ---------------------------------------------------------------------------
// Page « Topos » (accueil)
// ---------------------------------------------------------------------------
PAGES.topos = async function toposPage(focus) {
  const app = $('#app');
  app.className = '';
  setTitle(false, 'Topos');
  const redraw = f => PAGES.topos(f);
  const reload = async f => { WS = await api('/api/workspace'); if (WS.standalone) topo = await api('/api/topo'); redraw(f); };
  const add = async () => { const slug = await createTopoFlow(); if (slug) location.href = topoURL(slug); };
  const stand = WS.standalone;

  const card = t => {
    const href = topoURL(t.slug);
    const actions = [
      { label: 'Dupliquer…', disabled: stand, note: stand ? 'Un topo autonome n\'a qu\'un topo' : null, onclick: async () => { const s = await duplicateTopoFlow(t); if (s) location.href = topoURL(s); } },
      { label: 'Renommer…', onclick: async () => { if (await renameTopoFlow(t)) reload({ topo: t.slug }); } },
      '-',
      { label: 'Supprimer…', danger: true, disabled: stand, note: stand ? 'Un topo autonome n\'a qu\'un topo' : null, onclick: async () => { if (await deleteTopoFlow(t)) reload(); } },
    ];
    return h('article', { class: 'tcardx lv-topo' + (t.error ? ' bad' : ''), 'data-topo': t.slug, 'aria-labelledby': 'tt-' + t.slug },
      h('div', { class: 'tcover', 'aria-hidden': 'true', style: bgStyle(t.cover, 640) }, t.cover ? null : noCover('topo', t.title)),
      h('div', { class: 'tbody' },
        lvChip('topo'),
        h('h2', { class: 'ttitle', id: 'tt-' + t.slug }, t.title),
        t.subtitle ? h('p', { class: 'tsub' }, t.subtitle) : null,
        t.error ? errorBlock('topo', t.error, t.error_file)
          : [h('p', { class: 'tlabel' }, t.sites.length > 1 ? 'Sites :' : 'Site :'),
            h('ul', { class: 'tsites' }, t.sites.map(s => h('li', { class: s.missing ? 'missing' : '' }, s.name, s.missing ? h('span', { class: 'warntxt' }, ' (site introuvable)') : null))),
            h('p', { class: 'tstats' }, statsLine(plural(t.sectors, 'secteur', 'secteurs'), plural(t.routes, 'voie', 'voies')))]),
      h('div', { class: 'cardfoot' }, h('a', { class: 'btn sm stretch' + (t.error ? '' : ' primary'), href, 'aria-describedby': 'tt-' + t.slug }, t.error ? 'Voir le problème' : 'Ouvrir'),
        h('span', { class: 'kebabbox' }, kebab('Actions du topo ' + t.title, actions))));
  };

  const empty = () => h('div', { class: 'emptystate steps' },
    h('div', { class: 'big', 'aria-hidden': 'true' }, '▤'),
    h('h2', null, 'Aucun topo pour l\'instant'),
    h('p', null, 'Un topo est le document que vous publiez : il réunit un ou plusieurs sites d\'escalade. Trois étapes :'),
    h('ol', { class: 'stepslist' },
      h('li', null, h('strong', null, 'Créez un site'), ' d\'escalade (une falaise, avec ses secteurs, ses photos et ses voies) ', h('a', { href: '/edit/sites' }, 'dans « Sites »'), '.'),
      h('li', null, h('strong', null, 'Créez un topo'), ' avec « + Topo » : un titre, et les sites à y inclure (un site peut servir à plusieurs topos).'),
      h('li', null, h('strong', null, 'Générez'), ' sa page web (« Voir la page web », sur la page du topo) et son PDF (« Aperçu PDF » ; « Télécharger le PDF » avec ', h('code', null, 'topo serve --pdf'), '), ou en ligne de commande avec ', h('code', null, 'topo build'), '.')),
    h('button', { class: 'btn primary', onclick: add }, '+ Topo'));

  app.replaceChildren(h('div', { class: 'shell' },
    appHeader({ active: 'topos', web: stand ? '/' : null, crumbs: [{ label: 'Topos' }] }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pagewrap' },
      h('section', { class: 'summary', 'aria-label': 'Résumé' },
        h('div', null,
          h('h1', { class: 'libname' }, stand ? 'Topos' : WS.name),
          h('p', { class: 'subtitle' }, stand ? 'Topo autonome : un topo et ses sites.' : 'Bibliothèque : les topos que vous publiez, et les sites d\'escalade qu\'ils partagent.'),
          h('div', { class: 'sumstats' },
            h('span', { class: 'stat' }, h('b', null, WS.topos.length), WS.topos.length > 1 ? 'topos' : 'topo'),
            h('span', { class: 'stat' }, h('b', null, WS.sites.length), WS.sites.length > 1 ? 'sites' : 'site'))),
        h('div', { class: 'sumlinks' },
          h('a', { class: 'btn', href: '/edit/sites' }, 'Voir les sites'),
          h('button', { class: 'btn primary', id: 'add-topo', onclick: add, disabled: stand, 'aria-describedby': stand ? 'standalone-why' : null,
            title: stand ? 'Un topo autonome n\'a qu\'un topo : convertissez-le en bibliothèque' : 'Créer un topo' }, '+ Topo'))),
      stand && !(WS && WS.hosted) ? h('div', { id: 'standalone-why' }, standaloneNote()) : null,
      WS.topos.length ? h('div', { class: 'tgrid' }, WS.topos.map(card)) : empty()))));
  if (focus && focus.topo) { const k = $(`.tcardx[data-topo="${CSS.escape(focus.topo)}"] .kebab`); if (k) k.focus(); }
  if (!focus) refreshOnFocus(() => redraw());
};

// ---------------------------------------------------------------------------
// Page « Sites »
// ---------------------------------------------------------------------------
PAGES.sites = async function sitesPage(focus) {
  const app = $('#app');
  app.className = '';
  setTitle(false, 'Sites');
  const stand = WS.standalone;
  const redraw = f => PAGES.sites(f);
  const reload = async f => { WS = await api('/api/workspace'); if (stand) topo = await api('/api/topo'); redraw(f); };
  const add = async () => { const slug = await createSiteFlow({}); if (slug) location.href = siteURL(slug); };

  const card = sc => {
    const href = siteURL(sc.slug);
    const used = sc.used_by;
    return h('article', { class: 'scardx lv-site' + (sc.error ? ' bad' : ''), 'data-site': sc.slug, 'aria-labelledby': 'st-' + sc.slug },
      h('div', { class: 'scover', 'aria-hidden': 'true', style: bgStyle(sc.cover, 640) }, sc.cover ? null : noCover('site', sc.name)),
      h('div', { class: 'tbody' },
        lvChip('site'),
        h('h2', { class: 'ttitle', id: 'st-' + sc.slug }, sc.name),
        sc.error ? errorBlock('site', sc.error, sc.error_file) : [
          h('p', { class: 'tstats' }, statsLine(plural(sc.sectors, 'secteur', 'secteurs'), plural(sc.routes, 'voie', 'voies'), sc.routes ? `${sc.drawn}/${sc.routes} tracées` : null)),
          sc.warn ? h('p', null, warnBadge('Interdiction ou avertissement sur ce site')) : null,
          used.length ? h('p', { class: 'usedin' }, h('span', { class: 'tlabel' }, stand ? 'Topo : ' : 'Utilisé dans : '), ...topoLinks(used))
            : h('p', { class: 'usedin none' }, 'Dans aucun topo')]),
      h('div', { class: 'cardfoot' }, h('a', { class: 'btn sm stretch' + (sc.error ? '' : ' primary'), href, 'aria-describedby': 'st-' + sc.slug }, sc.error ? 'Voir le problème' : 'Ouvrir'),
        h('span', { class: 'kebabbox' }, kebab('Actions du site ' + sc.name, [
          { label: 'Informations du site', disabled: !!sc.error, onclick: () => { location.href = siteURL(sc.slug, '_infos'); } },
          '-',
          { label: 'Supprimer…', danger: true, note: !stand && used.length ? 'Utilisé dans ' + plural(used.length, 'topo', 'topos') + ' : retirez-le d\'abord' : null,
            onclick: async () => { if (await deleteSiteFlow(sc)) reload(); } },
        ]))));
  };
  const empty = () => h('div', { class: 'emptystate' },
    h('div', { class: 'big', 'aria-hidden': 'true' }, '⛰'),
    h('h2', null, 'Aucun site pour l\'instant'),
    h('p', null, 'Un site d\'escalade (une falaise, un massif) regroupe des secteurs, leurs photos et leurs voies. Les topos choisissent leurs sites parmi ceux-ci.'),
    h('button', { class: 'btn primary', onclick: add }, 'Créer votre premier site'));

  app.replaceChildren(h('div', { class: 'shell' },
    appHeader({ active: 'sites', web: stand ? '/' : null, crumbs: [{ label: 'Sites' }] }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pagewrap' },
      h('section', { class: 'summary', 'aria-label': 'Résumé' },
        h('div', null,
          h('h1', null, 'Sites d\'escalade'),
          h('p', { class: 'subtitle' }, stand ? 'Les sites de ce topo.' : 'Les falaises de la bibliothèque. Un site peut servir à plusieurs topos et n\'est corrigé qu\'une fois.'),
          h('div', { class: 'sumstats' }, h('span', { class: 'stat' }, h('b', null, WS.sites.length), WS.sites.length > 1 ? 'sites' : 'site'))),
        h('div', { class: 'sumlinks' }, h('button', { class: 'btn primary', id: 'add-site', onclick: add }, '+ Site'))),
      WS.sites.length ? h('div', { class: 'sgrid' }, WS.sites.map(card)) : empty()))));
  if (!focus) refreshOnFocus(() => redraw());
};

// ---------------------------------------------------------------------------
// Page d'un topo : onglet « Sites »
// ---------------------------------------------------------------------------
const topoTabs = (key, active) => ({ active, items: [
  { id: 'sites', label: 'Sites', href: topoURL(key) },
  { id: 'infos', label: 'Informations', href: topoURL(key, '_infos') },
  { id: 'pages', label: 'Pages', href: topoURL(key, '_pages') },
  { id: 'theme', label: 'Apparence', href: topoURL(key, '_apparence') },
] });

PAGES.topo = async function topoPage(key, focus) {
  const app = $('#app');
  app.className = '';
  const stand = WS.standalone;
  setTitle(false, topo.title, 'Topos');
  const nSites = topo.sites.length;
  const tot = topo.sites.reduce((a, s) => ({ sec: a.sec + s.sectors.length, routes: a.routes + s.routes, drawn: a.drawn + s.drawn }), { sec: 0, routes: 0, drawn: 0 });
  const redraw = async f => { WS = await api('/api/workspace'); await refreshTopo(); PAGES.topo(key, f); };
  const legacy = stand && isLegacy();

  // liste des sites du topo : bibliothèque -> /api/library/topos/<topo>/sites ; topo autonome : seulement l'ordre
  async function setSites(slugs) {
    if (stand) return jsonPost('/api/sites/order', { slugs, topo_mtime: topo.topoMTime });
    return jsonPost('/api/library/topos/' + enc(key) + '/sites', { sites: slugs, mtime: String(topo.topoMTime) });
  }
  // place le site slug à la position `to` ; lève l'erreur du serveur (l'ordre précédent est alors remis par l'appelant)
  const moveTo = async (slug, to) => {
    const slugs = topo.sites.map(s => s.slug), i = slugs.indexOf(slug);
    if (i < 0 || to < 0 || to >= slugs.length || i === to) return;
    slugs.splice(to, 0, slugs.splice(i, 1)[0]);
    await setSites(slugs);
    await redraw({ site: slug, handle: true });
  };
  const move = async (st, d) => {
    const i = topo.sites.findIndex(s => s.slug === st.slug);
    try { await moveTo(st.slug, i + d); } catch (e) { toast('Réordonnancement impossible : ' + e.message, 'err'); }
  };
  const remove = async st => {
    const r = await dialog({ title: 'Retirer le site du topo', confirm: 'Retirer du topo', wide: true, body: [
      h('p', null, 'Le site « ', h('strong', null, st.name), ' » ne figurera plus dans le topo « ', h('strong', null, topo.title), ' ».'),
      h('p', null, h('strong', null, 'Le site n\'est pas supprimé'), ' : il reste dans la bibliothèque (et dans les autres topos qui l\'utilisent). Vous pourrez le rajouter avec « + Ajouter un site ».')] });
    if (!r) return;
    try { await setSites(topo.sites.filter(s => s.slug !== st.slug).map(s => s.slug)); toast('Site retiré du topo'); await redraw(); } catch (e) { toast('Retrait impossible : ' + e.message, 'err'); }
  };
  const addExisting = async () => {
    const taken = new Set(topo.sites.map(s => s.slug));
    const avail = WS.sites.filter(s => !taken.has(s.slug) && !s.error);
    const chosen = [];
    const r = await dialog({
      title: 'Ajouter un site au topo', confirm: 'Ajouter', wide: true,
      body: [h('p', { class: 'note' }, 'Un site de la bibliothèque est partagé : le corriger ici le corrige dans tous les topos qui l\'utilisent.')],
      valid: () => chosen.length > 0,
      after: ctl => [
        avail.length ? sitePicker(avail, chosen, ctl.sync, 'Choisir dans la bibliothèque')
          : h('p', { class: 'note' }, 'Tous les sites de la bibliothèque sont déjà dans ce topo.'),
        h('div', { class: 'orcreate' }, h('span', null, 'Ou '), h('button', { class: 'btn', id: 'new-site-from-topo', onclick: () => ctl.close('__new__') }, 'Créer un nouveau site…')),
      ],
    });
    if (!r) return;
    if (r === '__new__') { const slug = await createSiteFlow({ addTo: key }); if (slug) { location.href = siteURL(slug); } return; }
    try {
      const res = await setSites([...topo.sites.map(s => s.slug), ...chosen]);
      toast(chosen.length > 1 ? 'Sites ajoutés au topo' : 'Site ajouté au topo');
      if (res.issues && res.issues.length) await dialog({ title: 'À vérifier', confirm: 'OK', hideCancel: true, wide: true, body: [h('p', null, 'Le topo est enregistré, mais il a maintenant des erreurs :'), h('ul', null, res.issues.map(x => h('li', null, x)))] });
      await redraw();
    } catch (e) { toast('Ajout impossible : ' + e.message, 'err'); }
  };
  const addNew = async () => {
    const slug = await createSiteFlow({ addTo: stand ? null : key });
    if (slug) location.href = siteURL(slug);
  };
  const deleteOwn = async st => { // topo autonome : « retirer » = supprimer le dossier du site
    const sc = WS.sites.find(x => x.slug === st.slug) || { slug: st.slug, name: st.name, sectors: st.sectors.length, routes: st.routes, used_by: [] };
    if (await deleteSiteFlow(sc)) await redraw();
  };

  const siteItem = (st, i) => {
    const sc = WS.sites.find(x => x.slug === st.slug) || {};
    const others = (sc.used_by || []).filter(t => t.slug !== key);
    const href = siteURL(st.slug);
    const only = nSites <= 1;
    return h('li', { class: 'sitewide lv-site', 'data-site': st.slug, 'aria-labelledby': 'sw-' + st.slug },
      nSites > 1 && !st.implicit ? sortHandle('le site ' + st.name) : null,
      h('div', { class: 'swpano', 'aria-hidden': 'true', style: bgStyle(sc.cover, 640) }, sc.cover ? null : noCover('site', st.name)),
      h('div', { class: 'swmain' },
        h('div', { class: 'swhead' },
          h('span', { class: 'swnum' }, `Site ${i + 1} sur ${nSites}`),
          h('h3', { id: 'sw-' + st.slug }, lvChip('site'), h('a', { class: 'stretch', href }, st.name))),
        h('p', { class: 'swstats' }, statsLine(plural(st.sectors.length, 'secteur', 'secteurs'), plural(st.routes, 'voie', 'voies'), st.routes ? `${st.drawn}/${st.routes} tracées` : null), st.warn ? [' ', warnBadge('Interdiction ou avertissement sur ce site')] : null, st.draft ? [' ', draftBadge()] : null),
        !stand ? h('p', { class: 'swshared' }, others.length ? ['Aussi utilisé dans : ', ...topoLinks(others)] : 'Utilisé seulement dans ce topo.') : null,
        h('span', { class: 'kebabbox swmenu' }, kebab('Actions du site ' + st.name, [
          { label: 'Monter', disabled: i === 0 || st.implicit, onclick: () => move(st, -1) },
          { label: 'Descendre', disabled: i === nSites - 1 || st.implicit, onclick: () => move(st, 1) },
          '-',
          stand ? { label: 'Supprimer le site…', danger: true, disabled: only, note: only ? 'Un topo garde au moins un site : créez-en un autre d\'abord' : null, onclick: () => deleteOwn(st) }
            : { label: 'Retirer du topo', disabled: only, note: only ? 'Un topo garde au moins un site : ajoutez-en un autre d\'abord' : 'Le site n\'est pas supprimé', onclick: () => remove(st) },
        ])),
        st.sectors.length ? h('details', { class: 'swsectors' }, h('summary', null, 'Secteurs (' + st.sectors.length + ')'),
          h('ul', { class: 'minis' }, st.sectors.map(x => h('li', null, h('a', { class: 'mini', href: secURL(st.slug, x.slug), 'aria-label': 'Ouvrir le secteur ' + x.name },
            h('span', { class: 'mthumb', style: bgStyle(x.cover, 240) }), h('span', { class: 'mname' }, x.name), h('span', { class: 'muted' }, plural(x.routes, 'voie', 'voies')), x.warn ? warnSign('Interdiction ou avertissement sur ce secteur') : null)))))
          : h('p', { class: 'note' }, 'Aucun secteur dans ce site.')));
  };

  const addBtn = stand
    ? h('button', { class: 'btn primary', id: 'add-site', onclick: addNew, title: legacy ? 'Ajouter un second site (propose d\'abord de convertir le topo au format à sites)' : 'Créer un site dans ce topo' }, '+ Créer un site')
    : h('button', { class: 'btn primary', id: 'add-site', onclick: addExisting }, '+ Ajouter un site');

  app.replaceChildren(h('div', { class: 'shell' },
    appHeader({ active: 'topos', web: '/', pv: PV.attach({ scope: () => 'front', draft: () => ({}) }),
      crumbs: [{ label: 'Topos', href: '/edit' }, { label: topo.title, level: 'topo' }], tabs: topoTabs(key, 'sites'), tabsLabel: 'Sections du topo' }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pagewrap' },
      topo.buildError ? buildBanner(topo.buildError) : null,
      firstSteps(key),
      h('section', { class: 'summary', 'aria-label': 'Résumé du topo' },
        h('div', null,
          pageTitle('topo', topo.title, topo.subtitle),
          h('div', { class: 'sumstats' },
            h('span', { class: 'stat' }, h('b', null, nSites), nSites > 1 ? 'sites' : 'site'),
            h('span', { class: 'stat' }, h('b', null, tot.sec), tot.sec > 1 ? 'secteurs' : 'secteur'),
            h('span', { class: 'stat' }, h('b', null, tot.routes), tot.routes > 1 ? 'voies' : 'voie'),
            h('span', { class: 'stat', title: 'Voies dont le tracé est dessiné sur une photo' }, h('b', null, `${tot.drawn}/${tot.routes}`), 'tracées'))),
        h('div', { class: 'sumlinks' }, addBtn)),
      h('p', { class: 'helpline' }, stand
        ? 'Les sites de ce topo. Glissez la poignée ⠿ d\'un site pour changer l\'ordre.'
        : 'Les sites de ce topo, dans l\'ordre de publication (glissez la poignée ⠿ pour le changer). Corriger un site le corrige dans tous les topos qui l\'utilisent.'),
      stand && !(WS && WS.hosted) ? h('div', { id: 'standalone-why' }, standaloneNote()) : null,
      h('h2', { class: 'sr', id: 'sitelist-h' }, 'Sites du topo'),
      h('ol', { class: 'sitelist', 'aria-labelledby': 'sitelist-h' }, topo.sites.map(siteItem))))));
  sortable($('.sitelist'), { itemSel: '.sitewide', key: e => e.dataset.site, label: e => 'Site ' + nameOf(e.dataset.site, topo.sites),
    enabled: () => nSites > 1, onMove: (from, to) => moveTo(topo.sites[from].slug, to) });
  if (focus && focus.site) {
    const it = $(`.sitewide[data-site="${CSS.escape(focus.site)}"]`);
    const t = it && (focus.handle ? $('.draghandle', it) : $('.kebab', it));
    if (t) t.focus();
  }
  if (!focus) refreshOnFocus(() => redraw());
};

// « Premiers pas » d'un topo neuf : ce qui reste à faire pour le publier, coché tout seul d'après le topo ; masquable,
// absent dès que tout est fait.
function firstSteps(key) {
  const dismissKey = 'topo:premiers-pas:' + key;
  try { if (localStorage.getItem(dismissKey)) return null; } catch (e) { /* stockage indisponible */ }
  const st = topo.sites[0];
  if (!st) return null;
  const sec = st.sectors[0];
  const secHref = sec ? secURL(st.slug, sec.slug) : siteURL(st.slug);
  const steps = [
    { done: topo.sites.some(x => x.photos > 0), label: 'Ajouter une photo de la falaise', note: 'dans un secteur, la photo sur laquelle on trace les voies', href: secHref, onclick: null },
    { done: topo.sites.some(x => x.drawn > 0), label: 'Tracer une première voie', note: 'cliquez sur la photo, du pied au sommet', href: secHref },
    { done: topo.sites.some(x => x.access), label: 'Indiquer l\'accès', note: 'position de la falaise, parking : itinéraire sur la page web et QR code dans le PDF', href: siteURL(st.slug, '_infos') },
    { done: !topo.authorsDefault, label: 'Compléter les informations', note: 'auteurs, date, licence', href: topoURL(key, '_infos') },
  ];
  if (!(WS && WS.hosted)) steps.push({ done: topo.publishSet, label: 'Publier', note: 'le site web et le PDF en ligne, les données sauvegardées', href: null, onclick: () => publishDialog() });
  const left = steps.filter(x => !x.done).length;
  if (!left) return null;
  const box = h('section', { class: 'firststeps', 'aria-label': 'Premiers pas' },
    h('div', { class: 'fshead' }, h('h2', null, 'Premiers pas'), h('span', { class: 'muted' }, (steps.length - left) + ' sur ' + steps.length),
      h('button', { class: 'linkbtn', onclick: () => { try { localStorage.setItem(dismissKey, '1'); } catch (e) { /* ignoré */ } box.remove(); } }, 'Masquer')),
    h('ol', null, steps.map(x => h('li', { class: x.done ? 'done' : null },
      h('span', { class: 'fscheck', 'aria-hidden': 'true' }, x.done ? '✓' : ''),
      h('span', { class: 'fstext' },
        x.done ? h('span', null, x.label) : (x.href ? h('a', { href: x.href }, x.label) : h('button', { class: 'linkbtn', onclick: x.onclick }, x.label)),
        h('span', { class: 'muted' }, ' — ' + x.note),
        x.done ? h('span', { class: 'sr' }, ' (fait)') : null)))));
  return box;
}

// ---------------------------------------------------------------------------
// Page d'un site : onglet « Secteurs »
// ---------------------------------------------------------------------------
const siteTabs = (slug, active) => ({ active, items: [
  { id: 'secteurs', label: 'Secteurs', href: siteURL(slug) },
  { id: 'infos', label: 'Informations', href: siteURL(slug, '_infos') },
  { id: 'pages', label: 'Pages', href: siteURL(slug, '_pages') },
] });

// Fil d'Ariane d'un site : Sites › Arcenant [› onglet].
const siteCrumbs = (slug, name, tabLabel) => [{ label: 'Sites', href: '/edit/sites' }, tabLabel ? { label: name, href: siteURL(slug), level: 'site' } : { label: name, level: 'site' }, tabLabel ? { label: tabLabel } : null].filter(Boolean);

// Bandeau discret : un site partagé se modifie pour tous ses topos.
function sharedBanner(slug) {
  if (WS.standalone) return null;
  const sc = WS.sites.find(x => x.slug === slug);
  if (!sc || sc.used_by.length < 2) return null;
  return h('p', { class: 'sharedbar', role: 'note' }, h('span', { class: 'sharedico', 'aria-hidden': 'true' }, '⇄'), 'Modifié ici, changé dans : ', ...topoLinks(sc.used_by));
}

PAGES.site = async function sitePage(slug, focus) {
  const app = $('#app');
  app.className = '';
  const st = siteOf(slug);
  if (!st) { errorPage('Site introuvable', 'Ce site ne fait pas partie du topo qui sert à l\'aperçu.', null, { active: 'sites', label: 'Sites', href: '/edit/sites' }); return; }
  setTitle(false, st.name, 'Sites');
  const redraw = async f => { await refreshTopo(); WS = await api('/api/workspace'); PAGES.site(slug, f); };
  const addSector = async () => { const s = await createSectorFlow(st); if (s) location.href = secURL(st.slug, s); };
  const reorder = async (s, d) => { if (await moveSectorFlow(st, s.slug, d)) redraw({ slug: s.slug }); };
  const nSec = st.sectors.length;
  const sc = WS.sites.find(x => x.slug === slug);
  const card = (s, i) => h('article', { class: 'cardwrap', 'data-site': st.slug, 'data-slug': s.slug },
    h('a', { class: 'card', href: secURL(st.slug, s.slug), 'aria-label': 'Ouvrir le secteur ' + s.name + ' du site ' + st.name },
      h('div', { class: 'thumb', style: s.cover ? { backgroundImage: `url("${s.cover}")` } : {} }, lvChip('sector')),
      h('div', { class: 'body' },
        h('h3', null, s.name),
        h('div', { class: 'meta' }, plural(s.routes, 'voie', 'voies') + ' · ' + plural(s.photos, 'photo', 'photos'), s.warn ? [' ', warnSign('Interdiction ou avertissement sur ce secteur'), h('span', { class: 'warntxt' }, ' Interdiction')] : null),
        s.routes ? h('div', { class: 'prog' },
          h('div', { class: 'proglabel' }, h('span', null, `${s.drawn}/${s.routes} ${s.routes > 1 ? 'voies tracées' : 'voie tracée'}`), s.drawn < s.routes ? h('span', null, `${s.routes - s.drawn} à tracer`) : h('span', null, '✓')),
          h('div', { class: 'bar', role: 'progressbar', 'aria-label': 'Voies tracées', 'aria-valuemin': 0, 'aria-valuemax': s.routes, 'aria-valuenow': s.drawn },
            h('i', { class: s.drawn >= s.routes ? 'full' : '', style: { width: 100 * s.drawn / s.routes + '%' } }))) : h('div', { class: 'prog proglabel' }, 'Aucune voie pour l\'instant'))),
    h('div', { class: 'cardfoot' }, nSec > 1 ? sortHandle('le secteur ' + s.name, 'x') : null, h('span', { class: 'footnum' }, `Secteur ${i + 1} sur ${nSec}`),
      // des voies sans tracé : ouvre le secteur sur la première (l'éditeur rouvre la voie de l'adresse)
      s.first_untraced && s.drawn < s.routes ? h('a', { class: 'btn sm primary f-trace', href: secURL(st.slug, s.slug) + '#voie-' + encodeURIComponent(s.first_untraced),
        title: 'Ouvrir le secteur sur la voie ' + s.first_untraced + ', la première sans tracé', 'aria-label': `Tracer les ${s.routes - s.drawn} voies sans tracé du secteur ${s.name}, en commençant par la voie ${s.first_untraced}` }, `Tracer (${s.routes - s.drawn})`) : null,
      kebab('Actions du secteur ' + s.name, [
        { label: 'Monter', disabled: i === 0, onclick: () => reorder(s, -1) },
        { label: 'Descendre', disabled: i === nSec - 1, onclick: () => reorder(s, 1) },
        '-',
        { label: 'Supprimer…', danger: true, disabled: nSec <= 1, note: nSec <= 1 ? 'Un site garde au moins un secteur' : null, onclick: async () => { if (await deleteSectorFlow(st, s)) redraw(); } },
      ])));
  app.replaceChildren(h('div', { class: 'shell' },
    appHeader({ active: 'sites', web: previewSitePath(slug), crumbs: siteCrumbs(slug, st.name), crumbExtra: previewWith(slug), tabs: siteTabs(slug, 'secteurs'), tabsLabel: 'Sections du site' }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pagewrap' },
      topo.buildError ? buildBanner(topo.buildError) : null,
      sharedBanner(slug),
      h('section', { class: 'summary', 'aria-label': 'Résumé du site' },
        h('div', null,
          pageTitle('site', st.name, null),
          h('div', { class: 'sumstats' },
            h('span', { class: 'stat' }, h('b', null, nSec), nSec > 1 ? 'secteurs' : 'secteur'),
            h('span', { class: 'stat' }, h('b', null, st.routes), st.routes > 1 ? 'voies' : 'voie'),
            h('span', { class: 'stat', title: 'Voies dont le tracé est dessiné sur une photo' }, h('b', null, `${st.drawn}/${st.routes}`), 'tracées'),
            st.warn ? warnBadge('Interdiction ou avertissement sur ce site') : null,
            st.draft ? draftBadge() : null,
            !WS.standalone && sc && sc.used_by.length < 2 ? h('span', { class: 'usedin' + (sc.used_by.length ? '' : ' none') }, sc.used_by.length ? ['Utilisé dans : ', ...topoLinks(sc.used_by)] : 'Dans aucun topo') : null)),
        h('div', { class: 'sumlinks' }, h('button', { class: 'btn primary', id: 'add-sector', onclick: addSector }, '+ Secteur'))),
      nSec ? [h('p', { class: 'helpline' }, 'Choisissez un secteur pour tracer ses voies. Glissez la poignée ⠿ pour changer l\'ordre.'),
        h('div', { class: 'cards sitecards' }, st.sectors.map(card))]
        : h('div', { class: 'emptystate' }, h('h3', null, 'Aucun secteur dans ce site'), h('p', null, 'Un secteur regroupe une ou plusieurs photos de falaise et leurs voies.'),
          h('button', { class: 'btn primary', onclick: addSector }, 'Créer le premier secteur'))))));
  const cardsBox = $('.cards');
  if (cardsBox) sortable(cardsBox, { itemSel: '.cardwrap', axis: 'x', key: e => e.dataset.slug, label: e => 'Secteur ' + nameOf(e.dataset.slug, st.sectors),
    enabled: () => nSec > 1, onMove: async (from, to) => { await moveSectorTo(st, st.sectors[from].slug, to); await redraw({ slug: st.sectors[to].slug, handle: true }); } });
  if (focus && focus.slug) { const w = $(`.cardwrap[data-slug="${CSS.escape(focus.slug)}"]`); const k = w && (focus.handle ? $('.draghandle', w) : $('.kebab', w)); if (k) k.focus(); }
};
