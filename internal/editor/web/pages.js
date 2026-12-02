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

// ---------- onglet « Pages » d'un site ----------
PAGES['site-pages'] = async function sitePagesPage(slug, want) {
  const app = $('#app');
  app.className = '';
  const base = siteAPI(slug);
  const sc = WS.sites.find(x => x.slug === slug);
  const siteName = sc ? sc.name : slug;
  let pages = [];
  try { pages = (await api(base + '/pages')).pages; } catch (e) { errorPage('Pages indisponibles', e.message, null, { active: 'sites', label: 'Sites', href: '/edit/sites' }); return; }
  let cur = null; // page ouverte : { slug, url, mtime, saved, conflict, images, file, site_dir }
  let timer = 0, saving = null, ed = null;
  const el = {};
  el.status = statusEl();
  el.list = h('ol', { class: 'pg-nav', 'aria-label': 'Pages du site' });
  el.main = h('div', { class: 'pg-main' });
  const titleOf = s => (pages.find(p => p.slug === s) || {}).title || s;

  const first = want && pages.some(p => p.slug === want) ? want : pages.length ? pages[0].slug : null;
  const pv = PV.attach({ scope: () => 'page:' + slug + '/' + (cur ? cur.slug : first || '_'), empty: () => !cur,
    draft: () => (cur && ed ? { page: { text: ed.ta.value } } : null) });

  // ----- enregistrement -----
  const unsaved = () => !!(cur && ed && JSON.stringify([el.title.value, ed.ta.value]) !== cur.saved);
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
    const page = cur, snap = JSON.stringify([el.title.value, ed.ta.value]), title = el.title.value.trim() || page.title0;
    saving = (async () => {
      showStatus();
      try {
        if (force) page.mtime = (await api(page.url)).mtime;
        const r = await jsonPost(page.url, { title, text: ed.ta.value, mtime: page.mtime });
        page.mtime = r.mtime; page.saved = snap; page.conflict = false; page.error = ''; siteMTimeFrom(r);
        const p = pages.find(x => x.slug === page.slug); if (p && p.title !== title) { p.title = title; paintList(); }
        el.banner.hidden = true;
      } catch (e) {
        if (e.status === 409) { page.conflict = true; showConflict(); } else { page.error = e.message; toast(e.message, 'err'); }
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
        if (ok) await open(cur.slug, true);
      } }, 'Reprendre la version du disque'));
    el.banner.hidden = false;
  }

  // ----- liste des pages -----
  function paintList() {
    el.list.replaceChildren(...pages.map(p => h('li', { class: 'pg-item' + (cur && cur.slug === p.slug ? ' on' : ''), 'data-slug': p.slug },
      pages.length > 1 ? sortHandle('la page ' + p.title) : null,
      h('a', { href: pagesURL(slug, p.slug), 'aria-current': cur && cur.slug === p.slug ? 'page' : null, onclick: ev => { ev.preventDefault(); goPage(p.slug); } }, p.title),
      kebab('Actions de la page ' + p.title, [{ label: 'Supprimer…', danger: true, onclick: () => del(p) }]))));
    if (!pages.length) el.list.append(h('li', { class: 'note' }, 'Aucune page pour l\'instant.'));
  }
  sortable(el.list, {
    itemSel: '.pg-item', key: e => e.dataset.slug, label: e => titleOf(e.dataset.slug),
    onMove: async (from, to) => {
      const s = pages.map(p => p.slug); const [m] = s.splice(from, 1); s.splice(to, 0, m);
      siteMTimeFrom(await jsonPost(base + '/pages/order', { slugs: s }));
      pages = s.map(x => pages.find(p => p.slug === x)); paintList();
    },
  });
  async function add() {
    const r = await dialog({ title: 'Nouvelle page', confirm: 'Créer', fields: [{ label: 'Titre', placeholder: 'ex. Histoire du site', maxlength: 120 }], valid: v => v[0].trim() !== '' });
    if (!r || !await leaveOK()) return;
    try {
      const c = await jsonPost(base + '/pages', { title: r[0].trim() }); siteMTimeFrom(c);
      pages = (await api(base + '/pages')).pages; await open(c.slug); el.title.focus(); el.title.select();
    } catch (e) { toast(e.message, 'err'); }
  }
  async function del(p) {
    const ok = await dialog({ title: 'Supprimer la page ?', confirm: 'Supprimer', danger: true, body: [
      h('p', null, 'La page « ', h('strong', null, p.title), ' » ne sera plus publiée (site web et PDF).'),
      h('p', { class: 'note' }, 'Son fichier (' + p.file + ') est mis dans la corbeille du site, d\'où il peut être récupéré.')] });
    if (!ok) return;
    try {
      siteMTimeFrom(await jsonPost(base + '/page/' + enc(p.slug) + '/delete', {})); toast('Page supprimée');
      pages = (await api(base + '/pages')).pages;
      if (cur && cur.slug === p.slug) { cur = null; await open(pages.length ? pages[0].slug : null); } else paintList();
    } catch (e) { toast(e.message, 'err'); }
  }

  // ----- page ouverte -----
  async function open(page, discard) {
    clearTimeout(timer);
    if (ed) ed.exitFS();
    if (!page) {
      cur = null; ed = null; paintList(); showStatus();
      el.main.replaceChildren(h('div', { class: 'pg-empty' }, h('h2', null, 'Pages du site'),
        h('p', null, 'Racontez l\'histoire du site, ses anecdotes, vos conseils… Chaque page est publiée sur le site web et dans les PDF, avant les secteurs du site.'),
        h('button', { class: 'btn primary', onclick: add }, '+ Nouvelle page')));
      history.replaceState(null, '', pagesURL(slug)); return;
    }
    const url = base + '/page/' + enc(page);
    let p;
    try { p = await api(url); } catch (e) { toast(e.message, 'err'); return; }
    cur = { slug: page, url, mtime: p.mtime, saved: JSON.stringify([p.title, p.text]), conflict: false, error: '', title0: p.title };
    const images = Object.assign({}, p.images || {});
    el.title = h('input', { type: 'text', class: 'pg-title-in', value: p.title, maxlength: 120, 'aria-label': 'Titre de la page', oninput: schedule });
    el.banner = h('div', { class: 'banner warn pageconflict', role: 'alert', hidden: true });
    ed = docEditor({ value: p.text, label: 'Texte de la page', images,
      placeholder: 'Racontez… Titres, listes, **gras**, *italique*, liens. Une image se place seule sur sa ligne.', oninput: schedule,
      insertImage: async () => {
        const r = await pickImage('page', '', slug);
        if (!r || r === 'none') return null;
        const dir = (p.site_dir || '').replace(/\/$/, '');
        let rel = r.path;
        if (dir && rel.startsWith(dir + '/')) rel = rel.slice(dir.length + 1);
        else if (dir) { toast('Choisissez une image du dossier du site', 'err'); return null; }
        images[rel] = r.url;
        return rel;
      } });
    el.main.replaceChildren(el.banner, h('label', { class: 'pg-title-lbl' }, h('span', { class: 'lbl' }, 'Titre'), el.title), ed.root,
      h('p', { class: 'note' }, 'Fichier : ' + p.file + ' · enregistré tout seul (Ctrl+S pour tout de suite) · P : aperçu PDF de la page.'));
    paintList(); showStatus();
    history.replaceState(null, '', pagesURL(slug, page));
    if (discard) toast('Version du disque reprise');
    PV.notify();
  }
  async function goPage(page) {
    if (cur && cur.slug === page) return;
    if (cur && !await leaveOK()) return;
    await open(page);
  }

  // ----- clavier, sortie -----
  document.addEventListener('keydown', ev => {
    if (!document.body.contains(el.list) || $('.modal')) return;
    if ((ev.ctrlKey || ev.metaKey) && !ev.altKey && ev.key.toLowerCase() === 's') {
      ev.preventDefault(); save().then(ok => { if (ok) toast('Page enregistrée'); });
    }
  });
  const guard = href => { if (!unsaved()) return true; leaveOK().then(ok => { if (ok) { cur = null; location.href = href; } }); return false; };
  window.addEventListener('beforeunload', ev => { if (document.body.contains(el.list) && unsaved()) { save(); ev.preventDefault(); } });

  app.replaceChildren(h('div', { class: 'shell' },
    appHeader({ active: 'sites', guard, status: el.status, web: previewSitePath(slug), pv,
      crumbs: siteCrumbs(slug, siteName, 'Pages'), crumbExtra: previewWith(slug, guard), tabs: siteTabs(slug, 'pages'), tabsLabel: 'Sections du site' }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pgwrap' },
      h('nav', { class: 'pg-side', 'aria-label': 'Pages du site' }, h('h2', null, 'Pages'), el.list,
        h('button', { class: 'btn', id: 'pg-add', onclick: add }, '+ Nouvelle page'),
        h('p', { class: 'note' }, 'Glissez ⠿ pour changer l\'ordre : c\'est celui du site web et du PDF.')),
      el.main))));
  paintList();
  await open(first);
};
