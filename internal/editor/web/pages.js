'use strict';
/* Pages libres d'un site (API …/site/<site>/pages, voir internal/editor/pages_api.go) et éditeur de textes longs.

   - docEditor : composant d'écriture partagé (pages des sites, introduction du topo) : barre de mise en forme
     (gras, italique, titres, liste, lien, image), texte et aperçu côte à côte qui défilent ensemble, nombre de mots,
     mode plein écran (Échap pour sortir).
   - PAGES['site-pages'] : onglet « Pages » d'un site (/edit/site/<site>/_pages[/<page>]) : liste des pages à gauche
     (créer, ordonner par glisser-déposer, supprimer), page choisie à droite en pleine largeur, enregistrée toute
     seule (1,5 s après la frappe, au changement de page, Ctrl+S), aperçu PDF de la page (P).
     Conflit (page modifiée ailleurs) : bandeau « Garder ma version » / « Reprendre la version du disque » ; jamais de
     texte perdu sans le demander.
   - sitePagesCard : résumé dans la fiche du site, avec le lien vers l'onglet.
   Une image se place seule sur sa ligne : ![légende](images/photo.jpg), chemin relatif au dossier du site. */

// La fiche du site suit la date de site.yaml (conflits) : créer, ordonner, supprimer ou renommer une page la change ;
// la fiche ouverte reçoit la nouvelle date ici (site.js), sans quoi elle croirait à une modification extérieure.
/** @type {((mtime: string) => void) | null} */
let siteMTimeSink = null;
const siteMTimeFrom = r => { if (r && r.site_mtime && siteMTimeSink) siteMTimeSink(r.site_mtime); };

const PAGE_IMG_RE = /^!\[([^\]]*)\]\(\s*<?([^)\s>]+)>?(?:\s+"([^"]*)")?\s*\)$/;
const pagesURL = (slug, page) => siteURL(slug, '_pages' + (page ? '/' + enc(page) : ''));

// ---------- composant d'écriture ----------
// o : { value, label, placeholder, oninput(text), images (chemin -> adresse, pour l'aperçu des images ; absent : pas
// d'images), insertImage (async () => chemin relatif ou null ; absent : pas de bouton), extra (nœuds de la barre) }.
// Renvoie { root, ta, set(text), preview() }.
function docEditor(o) {
  const ta = h('textarea', { class: 'mdedit docta', spellcheck: true, 'aria-label': o.label, placeholder: o.placeholder || '' });
  ta.value = o.value || '';
  const prev = h('div', { class: 'mdprev docprev', 'aria-label': 'Aperçu : ' + o.label });
  const words = h('span', { class: 'note docwords', 'aria-live': 'off' });
  const fsBtn = h('button', { class: 'btn sm', type: 'button', 'aria-pressed': 'false', title: 'Écrire en plein écran (Échap pour sortir)' }, 'Plein écran');
  let root;
  const input = () => { ta.dispatchEvent(new Event('input', { bubbles: true })); };
  // titres : la ligne du curseur devient « ## Titre » (ou « ### », ou redevient du texte)
  const heading = lvl => {
    const s = ta.value.lastIndexOf('\n', ta.selectionStart - 1) + 1;
    let e = ta.value.indexOf('\n', ta.selectionStart); if (e < 0) e = ta.value.length;
    const line = ta.value.slice(s, e).replace(/^#{1,6}\s*/, '');
    const want = '#'.repeat(lvl) + ' ';
    const cur = (ta.value.slice(s, e).match(/^#{1,6}\s/) || [''])[0];
    ta.setRangeText((cur === want ? '' : want) + (line || 'Titre'), s, e, 'select');
    ta.focus(); input();
  };
  const tools = [
    mdToolbar(ta, () => {}),
    h('button', { class: 'btn sm mdbtn', type: 'button', title: 'Grand titre (## en début de ligne)', onclick: () => heading(2) }, 'Titre'),
    h('button', { class: 'btn sm mdbtn', type: 'button', title: 'Sous-titre (### en début de ligne)', onclick: () => heading(3) }, 'Sous-titre'),
    o.insertImage ? h('button', { class: 'btn sm', type: 'button', onclick: async () => {
      const rel = await o.insertImage();
      if (!rel) return;
      const s = ta.selectionStart, before = ta.value.slice(0, s);
      const line = (before && !before.endsWith('\n') ? '\n\n' : before.endsWith('\n\n') || !before ? '' : '\n') + '![Légende de la photo](' + rel + ')\n\n';
      ta.setRangeText(line, s, ta.selectionEnd, 'end');
      ta.focus(); input();
    } }, 'Insérer une image…') : null,
    ...(o.extra || []),
    h('span', { class: 'sp' }), words, fsBtn];
  // aperçu : texte par l'analyseur du site (arbre JSON, jamais de HTML), images seules sur leur ligne
  let pseq = 0, ptimer = 0;
  async function renderPreview() {
    const seq = ++pseq;
    const parts = [];
    let cur = [];
    const flush = () => { if (cur.join('\n').trim()) parts.push({ text: cur.join('\n') }); cur = []; };
    for (const l of ta.value.split('\n')) {
      const m = o.images ? PAGE_IMG_RE.exec(l.trim()) : null;
      if (m) { flush(); parts.push({ img: m[2], cap: m[3] || m[1] }); } else cur.push(l);
    }
    flush();
    const out = [];
    for (const x of parts) {
      if (x.img) {
        const src = o.images[x.img];
        out.push(h('figure', { class: 'pagefig' }, src ? h('img', { src, alt: x.cap }) : h('p', { class: 'note warn' }, 'Image introuvable dans le site : ' + x.img),
          x.cap ? h('figcaption', null, x.cap) : null));
        continue;
      }
      try { const r = await jsonPost('/api/markdown', { text: x.text }); out.push(...(r.blocks || []).map(mdNode).filter(Boolean)); } catch (e) { out.push(h('p', { class: 'note warn' }, e.message)); }
    }
    if (seq === pseq) prev.replaceChildren(...(out.length ? out : [h('p', { class: 'note' }, 'L\'aperçu apparaît ici.')]));
  }
  const schedulePreview = () => { clearTimeout(ptimer); ptimer = setTimeout(renderPreview, 250); };
  const countWords = () => { const n = (ta.value.match(/[\p{L}\p{N}]+/gu) || []).length; words.textContent = n + (n > 1 ? ' mots' : ' mot'); };
  ta.addEventListener('input', () => { countWords(); schedulePreview(); if (o.oninput) o.oninput(ta.value); });
  // défilement lié : l'aperçu suit la position relative du texte
  let syncing = false;
  const link = (a, b) => a.addEventListener('scroll', () => {
    if (syncing) { syncing = false; return; }
    const r = a.scrollTop / Math.max(1, a.scrollHeight - a.clientHeight);
    syncing = true; b.scrollTop = r * (b.scrollHeight - b.clientHeight);
  });
  link(ta, prev); link(prev, ta);
  // plein écran : la zone d'écriture recouvre la page ; Échap ou le bouton en sort
  // (déplacé dans <body> : un conteneur de la page enfermerait sinon la position fixe ; un repère garde sa place)
  const spot = document.createComment('docEditor');
  const setFS = on => {
    if (on && !root.classList.contains('docfs')) { root.replaceWith(spot); document.body.append(root); }
    if (!on && root.classList.contains('docfs') && spot.parentNode) spot.replaceWith(root);
    root.classList.toggle('docfs', on); fsBtn.setAttribute('aria-pressed', String(on)); fsBtn.textContent = on ? 'Quitter le plein écran' : 'Plein écran';
    document.body.classList.toggle('docfs-on', on); ta.focus();
  };
  fsBtn.addEventListener('click', () => setFS(!root.classList.contains('docfs')));
  root = h('div', { class: 'doced' }, h('div', { class: 'doctools', role: 'toolbar', 'aria-label': 'Mise en forme' }, ...tools), h('div', { class: 'docsplit' }, ta, prev));
  root.addEventListener('keydown', ev => { if (ev.key === 'Escape' && root.classList.contains('docfs') && !$('.modal')) { ev.preventDefault(); ev.stopPropagation(); setFS(false); } });
  countWords(); renderPreview();
  return { root, ta, set(text) { ta.value = text; countWords(); renderPreview(); }, preview: renderPreview, exitFS: () => { if (root.classList.contains('docfs')) setFS(false); } };
}

// ---------- fiche du site : résumé des pages ----------
function sitePagesCard(slug) {
  const list = h('ul', { class: 'pg-sum' }, h('li', { class: 'note' }, 'Chargement…'));
  (async () => {
    let pages;
    try { pages = (await api(siteAPI(slug) + '/pages')).pages; } catch (e) { list.replaceChildren(h('li', { class: 'note' }, e.message)); return; }
    list.replaceChildren(...(pages.length ? pages.map(p => h('li', null, h('a', { href: pagesURL(slug, p.slug) }, p.title)))
      : [h('li', { class: 'note' }, 'Aucune page pour l\'instant.')]));
  })();
  return card('Pages', h('p', { class: 'note' }, 'Histoire du site, anecdotes, conseils… Chaque page est publiée sur le site web (lien « À lire » de la page du site) et dans les PDF, avant les secteurs du site.'),
    list, h('p', null, h('a', { class: 'btn primary', id: 'open-pages', href: pagesURL(slug) }, 'Écrire les pages →')));
}

// ---------- espace des pages : onglet Pages d'un topo (introduction + pages de ses sites) ou d'un site ----------
// o : { intro (vrai : l'introduction du topo en tête), sites ([{ slug, name }] : leurs pages, groupées par site
// s'il y en a plusieurs), want (entrée à ouvrir : 'intro' ou '<site>/<page>'), urlOf(clé ou null),
// header({ pv, status, guard }) : en-tête de la page }.
// Une entrée : { key, kind ('intro' | 'page'), site, slug, title, file }. L'introduction est une page comme une
// autre (même éditeur, enregistrement, conflit, aperçu PDF), toujours en tête : ni déplacée ni supprimée.
async function pagesWorkspace(o) {
  const app = $('#app');
  app.className = '';
  const groups = []; // [{ site, name, entries }]
  async function loadAll() {
    groups.length = 0;
    if (o.intro) groups.push({ site: null, name: 'Topo', entries: [{ key: 'intro', kind: 'intro', title: 'Introduction' }] });
    for (const st of o.sites) {
      const ps = (await api(siteAPI(st.slug) + '/pages')).pages;
      groups.push({ site: st.slug, name: st.name, entries: ps.map(p => ({ key: st.slug + '/' + p.slug, kind: 'page', site: st.slug, slug: p.slug, title: p.title, file: p.file })) });
    }
  }
  try { await loadAll(); } catch (e) { errorPage('Pages indisponibles', e.message); return; }
  const all = () => groups.flatMap(g => g.entries);
  const find = key => all().find(e => e.key === key) || null;
  let cur = null; // entrée ouverte : { entry, url, mtime, saved, conflict, error }
  let timer = 0, saving = null, ed = null;
  const el = {};
  el.status = statusEl();
  el.nav = h('div', { class: 'pg-navs' });
  el.main = h('div', { class: 'pg-main' });

  const first = (o.want && find(o.want) ? o.want : (all()[0] || {}).key) || null;
  const scopeOf = e => (!e ? 'front' : e.kind === 'intro' ? 'front' : 'page:' + e.site + '/' + e.slug);
  const pv = PV.attach({ scope: () => scopeOf(cur ? cur.entry : find(first)), empty: () => !cur,
    draft: () => (!cur || !ed ? null : cur.entry.kind === 'intro' ? { intro: ed.ta.value } : { page: { text: ed.ta.value } }) });

  // ----- enregistrement -----
  const titleVal = () => (el.title ? el.title.value : '');
  const unsaved = () => !!(cur && ed && JSON.stringify([titleVal(), ed.ta.value]) !== cur.saved);
  function showStatus() {
    if (!cur) { setStatus(el.status, 'ok'); return; }
    if (cur.conflict) setStatus(el.status, 'conflict', 'Conflit : la page a été modifiée ailleurs');
    else if (saving) setStatus(el.status, 'saving');
    else if (cur.error) setStatus(el.status, 'blocked', 'Non enregistré : ' + cur.error);
    else setStatus(el.status, unsaved() ? 'dirty' : 'ok');
  }
  // force : écrase la version du disque (après conflit). Vrai si tout est enregistré.
  async function save(force) {
    clearTimeout(timer);
    if (!cur || !unsaved()) return true;
    if (cur.conflict && !force) return false;
    if (saving) { await saving; return save(force); }
    const page = cur, snap = JSON.stringify([titleVal(), ed.ta.value]), e = page.entry;
    const title = titleVal().trim() || e.title;
    saving = (async () => {
      showStatus();
      try {
        if (force) page.mtime = (await api(page.url)).mtime;
        const r = await jsonPost(page.url, e.kind === 'intro' ? { text: ed.ta.value, mtime: page.mtime } : { title, text: ed.ta.value, mtime: page.mtime });
        page.mtime = r.mtime; page.saved = snap; page.conflict = false; page.error = ''; siteMTimeFrom(r);
        if (e.kind === 'intro' && r.topo_mtime && topo) topo.topoMTime = r.topo_mtime;
        if (e.kind === 'page' && e.title !== title) { e.title = title; paintNav(); }
        el.banner.hidden = true;
      } catch (err) {
        if (err.status === 409) { page.conflict = true; showConflict(); } else { page.error = err.message; toast(err.message, 'err'); }
      } finally { saving = null; showStatus(); }
    })();
    await saving;
    return !unsaved();
  }
  const schedule = () => { showStatus(); clearTimeout(timer); timer = setTimeout(save, 1500); PV.notify(); };
  // quitter la page ouverte (autre page, autre écran) : jamais de texte perdu sans le demander
  async function leaveOK() {
    if (await save() || !unsaved()) return true;
    return !!await dialog({ title: 'Quitter sans enregistrer ?', confirm: 'Quitter et perdre mon texte', danger: true,
      body: [h('p', null, cur.conflict ? 'La page a été modifiée ailleurs : votre texte n\'est pas enregistré. Choisissez « Garder ma version » pour l\'enregistrer.'
        : 'Votre texte n\'a pas pu être enregistré (' + (cur.error || 'erreur') + ').')] });
  }
  function showConflict() {
    el.banner.replaceChildren(
      h('strong', null, 'Cette page a été modifiée ailleurs'), ' (autre onglet, autre éditeur). Votre texte est toujours ici. ',
      h('button', { class: 'btn sm primary', type: 'button', id: 'page-keep-mine', onclick: () => save(true) }, 'Garder ma version'), ' ',
      h('button', { class: 'btn sm', type: 'button', id: 'page-take-disk', onclick: async () => {
        const ok = await dialog({ title: 'Reprendre la version du disque ?', confirm: 'Reprendre et perdre mon texte', danger: true,
          body: [h('p', null, 'Votre texte non enregistré sera remplacé. Copiez-le d\'abord si vous voulez en garder une partie.')] });
        if (ok) await open(cur.entry.key, true);
      } }, 'Reprendre la version du disque'));
    el.banner.hidden = false;
  }

  // ----- liste des pages (par groupe : le topo, puis chaque site) -----
  const multi = groups.length > 1;
  function paintNav() {
    el.nav.replaceChildren(...groups.map(g => {
      const ol = h('ol', { class: 'pg-nav', 'aria-label': g.site ? 'Pages du site ' + g.name : 'Pages du topo' });
      ol.replaceChildren(...g.entries.map(e => h('li', { class: 'pg-item' + (e.kind === 'intro' ? ' pg-intro' : '') + (cur && cur.entry.key === e.key ? ' on' : ''), 'data-key': e.key },
        e.kind === 'page' && g.entries.length > 1 ? sortHandle('la page ' + e.title) : null,
        h('a', { href: o.urlOf(e.key), 'aria-current': cur && cur.entry.key === e.key ? 'page' : null, onclick: ev => { ev.preventDefault(); goPage(e.key); } }, e.title),
        e.kind === 'page' ? kebab('Actions de la page ' + e.title, [{ label: 'Supprimer…', danger: true, onclick: () => del(e) }]) : null)));
      if (g.site && !g.entries.length) ol.append(h('li', { class: 'note' }, 'Aucune page pour l\'instant.'));
      if (g.site && g.entries.length > 1) sortable(ol, {
        itemSel: '.pg-item', key: x => x.dataset.key, label: x => (find(x.dataset.key) || {}).title || '',
        onMove: async (from, to) => {
          const s = g.entries.map(x => x.slug); const [m] = s.splice(from, 1); s.splice(to, 0, m);
          siteMTimeFrom(await jsonPost(siteAPI(g.site) + '/pages/order', { slugs: s }));
          g.entries = s.map(x => g.entries.find(e => e.slug === x)); paintNav();
        },
      });
      return h('section', { class: 'pg-group' },
        multi || !g.site ? h('h3', null, g.site ? g.name : 'Topo') : null, ol,
        g.site ? h('button', { class: 'btn sm pg-add', 'data-site': g.site, onclick: () => add(g) }, '+ Nouvelle page') : null);
    }));
  }
  async function add(g) {
    const r = await dialog({ title: 'Nouvelle page' + (multi ? ' (' + g.name + ')' : ''), confirm: 'Créer', fields: [{ label: 'Titre', placeholder: 'ex. Histoire du site', maxlength: 120 }], valid: v => v[0].trim() !== '' });
    if (!r || !await leaveOK()) return;
    try {
      const c = await jsonPost(siteAPI(g.site) + '/pages', { title: r[0].trim() }); siteMTimeFrom(c);
      await loadAll(); await open(g.site + '/' + c.slug); el.title.focus(); el.title.select();
    } catch (e) { toast(e.message, 'err'); }
  }
  async function del(e) {
    const ok = await dialog({ title: 'Supprimer la page ?', confirm: 'Supprimer', danger: true, body: [
      h('p', null, 'La page « ', h('strong', null, e.title), ' » ne sera plus publiée (site web et PDF).'),
      h('p', { class: 'note' }, 'Son fichier (' + e.file + ') est mis dans la corbeille du site, d\'où il peut être récupéré.')] });
    if (!ok) return;
    try {
      siteMTimeFrom(await jsonPost(siteAPI(e.site) + '/page/' + enc(e.slug) + '/delete', {})); toast('Page supprimée');
      await loadAll();
      if (cur && cur.entry.key === e.key) { cur = null; await open((all()[0] || {}).key || null); } else paintNav();
    } catch (err) { toast(err.message, 'err'); }
  }

  // ----- page ouverte -----
  async function open(key, discard) {
    clearTimeout(timer);
    if (ed) ed.exitFS();
    const e = key ? find(key) : null;
    if (!e) {
      cur = null; ed = null; el.title = null; paintNav(); showStatus();
      el.main.replaceChildren(h('div', { class: 'pg-empty' }, h('h2', null, 'Pages'),
        h('p', null, 'Racontez l\'histoire du site, ses anecdotes, vos conseils… Chaque page est publiée sur le site web et dans les PDF, avant les secteurs du site.')));
      history.replaceState(null, '', o.urlOf(null)); return;
    }
    const url = e.kind === 'intro' ? '/api/topo/intro' : siteAPI(e.site) + '/page/' + enc(e.slug);
    let p;
    try { p = await api(url); } catch (err) { toast(err.message, 'err'); return; }
    const title0 = e.kind === 'intro' ? 'Introduction' : p.title;
    if (e.kind === 'intro') {
      el.title = null;
    } else {
      el.title = h('input', { type: 'text', class: 'pg-title-in', value: p.title, maxlength: 120, 'aria-label': 'Titre de la page', oninput: schedule });
    }
    cur = { entry: e, url, mtime: p.mtime, saved: JSON.stringify([e.kind === 'intro' ? '' : p.title, p.text]), conflict: false, error: '' };
    el.banner = h('div', { class: 'banner warn pageconflict', role: 'alert', hidden: true });
    const images = Object.assign({}, p.images || {});
    ed = docEditor(e.kind === 'intro'
      ? { value: p.text, label: 'Introduction', placeholder: 'Présentez votre topo : la région, l\'esprit, les conseils…', oninput: schedule }
      : { value: p.text, label: 'Texte de la page', images,
        placeholder: 'Racontez… Titres, listes, **gras**, *italique*, liens. Une image se place seule sur sa ligne.', oninput: schedule,
        insertImage: async () => {
          const r = await pickImage('page', '', e.site);
          if (!r || r === 'none') return null;
          const dir = (p.site_dir || '').replace(/\/$/, '');
          let rel = r.path;
          if (dir && rel.startsWith(dir + '/')) rel = rel.slice(dir.length + 1);
          else if (dir) { toast('Choisissez une image du dossier du site', 'err'); return null; }
          images[rel] = r.url;
          return rel;
        } });
    el.main.replaceChildren(el.banner,
      e.kind === 'intro'
        ? h('div', { class: 'pg-title-lbl' }, h('h2', { class: 'pg-title-fixed' }, title0), h('p', { class: 'note' }, 'Au début du topo, sur la page web et dans le PDF (page de présentation).'))
        : h('label', { class: 'pg-title-lbl' }, h('span', { class: 'lbl' }, 'Titre'), el.title),
      ed.root,
      h('p', { class: 'note' }, (p.file ? 'Fichier : ' + p.file + ' · ' : e.kind === 'intro' ? 'Le fichier intro.md sera créé au premier enregistrement · ' : '') +
        'enregistré tout seul (Ctrl+S pour tout de suite) · P : aperçu PDF' + (e.kind === 'intro' ? ' des premières pages.' : ' de la page.')));
    paintNav(); showStatus();
    history.replaceState(null, '', o.urlOf(e.key));
    if (discard) toast('Version du disque reprise');
    PV.notify();
  }
  async function goPage(key) {
    if (cur && cur.entry.key === key) return;
    if (cur && !await leaveOK()) return;
    await open(key);
  }

  // ----- clavier, sortie -----
  document.addEventListener('keydown', ev => {
    if (!document.body.contains(el.nav) || $('.modal')) return;
    if ((ev.ctrlKey || ev.metaKey) && !ev.altKey && ev.key.toLowerCase() === 's') {
      ev.preventDefault(); save().then(ok => { if (ok) toast('Page enregistrée'); });
    }
  });
  const guard = href => { if (!unsaved()) return true; leaveOK().then(ok => { if (ok) { cur = null; location.href = href; } }); return false; };
  window.addEventListener('beforeunload', ev => { if (document.body.contains(el.nav) && unsaved()) { save(); ev.preventDefault(); } });

  app.replaceChildren(h('div', { class: 'shell' }, o.header({ pv, status: el.status, guard }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pgwrap' },
      h('nav', { class: 'pg-side', 'aria-label': 'Pages' }, h('h2', null, 'Pages'), el.nav,
        h('p', { class: 'note' }, 'Glissez ⠿ pour changer l\'ordre : c\'est celui du site web et du PDF.')),
      el.main))));
  paintNav();
  await open(first);
}

// Onglet « Pages » d'un site : ses pages (/edit/site/<site>/_pages[/<page>]).
PAGES['site-pages'] = async function sitePagesPage(slug, want) {
  const sc = WS.sites.find(x => x.slug === slug);
  const name = sc ? sc.name : slug;
  await pagesWorkspace({
    intro: false, sites: [{ slug, name }], want: want ? slug + '/' + want : '',
    urlOf: key => pagesURL(slug, key ? key.split('/')[1] : ''),
    header: ({ pv, status, guard }) => appHeader({ active: 'sites', guard, status, web: previewSitePath(slug), pv,
      crumbs: siteCrumbs(slug, name, 'Pages'), crumbExtra: previewWith(slug, guard), tabs: siteTabs(slug, 'pages'), tabsLabel: 'Sections du site' }),
  });
};

// Onglet « Pages » d'un topo : son introduction puis les pages de ses sites
// (/edit/topo/<topo>/_pages[/intro | /<site>/<page>]).
PAGES['topo-pages'] = async function topoPagesPage(key, want) {
  const sites = (topo.sites || []).filter(st => !st.implicit).map(st => ({ slug: st.slug, name: st.name }));
  await pagesWorkspace({
    intro: true, sites, want: want || 'intro',
    urlOf: k => topoURL(key, '_pages' + (k ? '/' + k.split('/').map(enc).join('/') : '')),
    header: ({ pv, status, guard }) => appHeader({ active: 'topos', guard, status, pv,
      crumbs: [{ label: 'Topos', href: '/edit' }, { label: topo.title, href: topoURL(key), level: 'topo' }, { label: 'Pages' }], tabs: topoTabs(key, 'pages'), tabsLabel: 'Sections du topo' }),
  });
};
