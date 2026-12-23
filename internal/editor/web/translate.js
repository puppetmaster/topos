'use strict';
/* Page « Traductions » d'un topo (/edit/topo/<topo>/_traductions) : un tableau texte d'origine / traduction, groupé
   par site et par secteur, des filtres « à traduire » et « à revoir », le compte des traductions, et les textes longs
   (introduction, pages) côte à côte. Chargée après common.js (h, api, jsonPost, toast, statusEl, setStatus…) ;
   s'inscrit dans PAGES. Lecture : GET /api/translations?lang=. Écriture : POST /api/translations (un texte court)
   et POST /api/translations/file (un fichier Markdown traduit). Chaque traduction s'enregistre seule, peu après la
   frappe ; une traduction enregistrée est à jour (la marque « à revoir » tombe). Aucun innerHTML. */

PAGES['topo-translations'] = async function translationsPage(key) {
  const app = $('#app');
  app.className = '';
  setTitle(false, tr('Traductions'), topo.title, tr('Topos'));
  let base;
  try { base = await api('/api/translations'); } catch (e) {
    errorPage(tr('Traductions indisponibles'), tr('Impossible de charger les traductions de ce topo : ') + e.message, null, { label: tr('Topos'), href: '/edit' });
    return;
  }
  const LANG_KEY = 'topo.trlang.' + key;
  let lang = '';
  try { lang = localStorage.getItem(LANG_KEY) || ''; } catch (e) { /* stockage indisponible */ }
  if (!base.langs.includes(lang)) lang = base.langs[0] || '';
  const FILTER_KEY = 'topo.trfilter';
  let filter = 'all';
  try { filter = sessionStorage.getItem(FILTER_KEY) || 'all'; } catch (e) { /* stockage indisponible */ }
  let query = '';

  const el = { status: statusEl(), body: h('div', { class: 'trpage' }) };
  setStatus(el.status, 'ok');
  app.replaceChildren(h('div', { class: 'shell' },
    appHeader({ active: 'topos', status: el.status,
      crumbs: [{ label: tr('Topos'), href: '/edit' }, { label: topo.title, href: topoURL(key), level: 'topo' }, { label: tr('Traductions') }],
      tabs: topoTabs(key, 'translations'), tabsLabel: tr('Sections du topo') }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pagewrap' }, el.body))));

  if (!lang) {
    el.body.replaceChildren(h('section', { class: 'summary' }, h('div', null,
      h('h1', null, tr('Traductions')),
      h('p', { class: 'subtitle' }, tr('Ce topo n\'est publié qu\'en ') + langName(base.main) + '.'))),
    h('div', { class: 'tcard trempty' },
      h('p', null, tr('Pour le publier aussi dans une autre langue, cochez-la dans Informations (« Publier aussi en »). Ses textes se traduiront ici : le site et le PDF de cette langue reprennent ceux qui ne le sont pas encore dans la langue principale.')),
      base.available.length ? h('p', null, h('a', { class: 'btn accent', href: topoURL(key, '_infos') + '#fld-langs' }, tr('Choisir les langues →'))) : null));
    return;
  }

  // ----- enregistrement : une file par traduction, la dernière valeur gagne -----
  const pending = new Map(); // clé -> { timer, send }
  let inflight = 0, failed = '';
  function refreshStatus() {
    if (failed) setStatus(el.status, 'blocked', tr('Non enregistré : ') + failed);
    else if (inflight) setStatus(el.status, 'saving');
    else if (pending.size) setStatus(el.status, 'dirty');
    else setStatus(el.status, 'ok');
  }
  function queue(k, send, delay) {
    const p = pending.get(k);
    if (p) clearTimeout(p.timer);
    const job = { send, timer: setTimeout(() => run(k), delay) };
    pending.set(k, job);
    refreshStatus();
  }
  async function run(k) {
    const job = pending.get(k);
    if (!job) return true;
    clearTimeout(job.timer);
    pending.delete(k);
    inflight++; refreshStatus();
    try { await job.send(); failed = ''; return true; } catch (e) { failed = e.message; toast(tr('Traduction : ') + e.message, 'err'); return false; } finally { inflight--; refreshStatus(); }
  }
  const flushAll = async () => (await Promise.all([...pending.keys()].map(run))).every(Boolean);
  onFlush(async () => !document.body.contains(el.body) || flushAll());
  window.addEventListener('beforeunload', ev => { if (document.body.contains(el.body) && pending.size) { flushAll(); ev.preventDefault(); } });

  // ----- données -----
  let data;
  async function load() {
    try { data = await api('/api/translations?lang=' + encodeURIComponent(lang)); } catch (e) {
      el.body.replaceChildren(h('div', { class: 'banner', role: 'alert' }, h('strong', null, tr('Traductions indisponibles')), h('p', { class: 'errmsg' }, e.message)));
      return;
    }
    render();
  }

  // état d'une entrée : 'todo' (à traduire), 'review' (à revoir), 'done' ; un nom propre sans traduction reste tel quel
  const stateOf = e => e.translation === '' ? (e.name ? 'name' : 'todo') : e.review ? 'review' : 'done';
  const fileState = f => !f.exists ? 'todo' : f.stale ? 'review' : 'done';
  const shown = st => filter === 'all' || filter === st;
  const matches = (...ss) => !query || ss.some(s => s && s.toLowerCase().includes(query));

  function stats() {
    let total = 0, done = 0, review = 0;
    for (const g of data.groups) for (const e of g.entries) {
      if (!e.name) total++;
      const st = stateOf(e);
      if (st === 'review') review++; else if (st === 'done' && !e.name) done++;
    }
    for (const f of data.files) { total++; const st = fileState(f); if (st === 'review') review++; else if (st === 'done') done++; }
    return { total, done, review };
  }

  function pill(st) {
    const txt = { todo: tr('à traduire'), review: tr('à revoir'), done: tr('traduit'), name: tr('nom propre') }[st];
    return h('span', { class: 'trpill ' + st }, txt);
  }

  // une ligne : texte d'origine, traduction (enregistrée peu après la frappe), état
  function row(g, e) {
    const ta = h('textarea', { rows: 1, lang, spellcheck: 'true', 'aria-label': tr('Traduction de : ') + e.text,
      placeholder: e.name ? tr('Nom propre : laissez vide pour le garder tel quel') : '' });
    ta.value = e.translation;
    const status = h('span', { class: 'trstate' }, pill(stateOf(e)));
    const grow = () => { ta.style.height = 'auto'; ta.style.height = ta.scrollHeight + 2 + 'px'; };
    const send = v => () => jsonPost('/api/translations', { lang, site: g.site, text: e.text, translation: v }).then(() => {
      e.translation = v; e.review = false; e.from = '';
      status.replaceChildren(pill(stateOf(e))); from.hidden = true; revu.hidden = true; line.dataset.state = stateOf(e); summary();
    });
    const k = g.site + '\u0000' + e.text;
    ta.addEventListener('input', () => { grow(); queue(k, send(ta.value.trim() === '' ? '' : ta.value), 900); });
    ta.addEventListener('blur', () => { if (pending.has(k)) run(k); });
    const from = h('p', { class: 'trfrom note', hidden: !e.review || !e.from }, tr('Traduit d\'après : '), h('q', null, e.from || ''));
    const revu = h('button', { class: 'btn small', type: 'button', hidden: !e.review, title: tr('La traduction convient au nouveau texte : retirer la marque « à revoir »'),
      onclick: () => queue(k, send(ta.value), 0) }, tr('Revu'));
    requestAnimationFrame(grow);
    const line = h('div', { class: 'trrow', 'data-state': stateOf(e) },
      h('div', { class: 'trsrc', lang: data.main }, e.text, from),
      h('div', { class: 'trdst' }, ta),
      h('div', { class: 'trmeta' }, status, revu));
    return line;
  }

  // un fichier Markdown : l'original à gauche, la traduction à droite
  function fileCard(f) {
    const ta = h('textarea', { rows: 12, lang, spellcheck: 'true', 'aria-label': tr('Traduction : ') + f.title });
    ta.value = f.translation;
    const status = h('span', { class: 'trstate' }, pill(fileState(f)));
    const send = v => () => jsonPost('/api/translations/file', { lang, site: f.site || '', page: f.page || '', text: v }).then(() => {
      f.translation = v; f.exists = v !== ''; f.stale = false;
      status.replaceChildren(pill(fileState(f))); revu.hidden = true; staleNote.hidden = true; card.dataset.state = fileState(f); summary();
    });
    const k = 'file\u0000' + f.key;
    ta.addEventListener('input', () => queue(k, send(ta.value.trim() === '' ? '' : ta.value), 1500));
    ta.addEventListener('blur', () => { if (pending.has(k)) run(k); });
    const orig = h('textarea', { rows: 12, readOnly: true, lang: data.main, 'aria-label': tr('Texte d\'origine : ') + f.title });
    orig.value = f.original;
    const revu = h('button', { class: 'btn small', type: 'button', hidden: !f.stale, title: tr('La traduction convient au texte d\'origine actuel : retirer la marque « à revoir »'),
      onclick: () => queue(k, send(ta.value), 0) }, tr('Revu'));
    const staleNote = h('p', { class: 'note', hidden: !f.stale }, tr('Le texte d\'origine a changé depuis cette traduction.'));
    const card = h('section', { class: 'tcard trfile', id: 'tr-' + f.key, 'data-state': fileState(f) },
      h('div', { class: 'trhead' }, h('h3', null, f.title), status, revu),
      staleNote,
      h('div', { class: 'trcols' }, h('label', null, h('span', { class: 'lbl' }, langName(data.main)), orig), h('label', null, h('span', { class: 'lbl' }, langName(lang)), ta)));
    return card;
  }

  const el2 = {};
  function summary() {
    if (!el2.stats) return;
    const s = stats();
    const pct = s.total ? Math.round(100 * s.done / s.total) : 100;
    el2.stats.replaceChildren(...[
      h('span', { class: 'stat' }, h('b', null, pct + ' %'), tr('traduit')),
      h('span', { class: 'stat' }, h('b', null, s.done + ' / ' + s.total), tr('textes')),
      s.review ? h('span', { class: 'stat warn' }, h('b', null, s.review), tr('à revoir')) : null].filter(Boolean));
    el2.bar.style.width = pct + '%';
  }

  function applyFilter() {
    for (const r of el.body.querySelectorAll('.trrow, .trfile')) {
      const txt = r.classList.contains('trfile') ? r.textContent : r.querySelector('.trsrc').textContent + ' ' + r.querySelector('textarea').value;
      r.hidden = !shown(r.dataset.state === 'name' ? 'todo-name' : r.dataset.state) || !matches(txt.toLowerCase());
    }
    for (const g of el.body.querySelectorAll('.trgroup')) g.hidden = !g.querySelector('.trrow:not([hidden])');
    const longs = el.body.querySelector('.trsection');
    if (longs) longs.hidden = !el.body.querySelector('.trfile:not([hidden])');
    el2.none.hidden = !!el.body.querySelector('.trrow:not([hidden]), .trfile:not([hidden])');
  }

  function render() {
    const langPick = base.langs.length > 1
      ? h('label', { class: 'fld trlang' }, h('span', { class: 'lbl' }, tr('Langue')),
        h('select', { onchange: async e => { await flushAll(); lang = e.target.value; try { localStorage.setItem(LANG_KEY, lang); } catch (x) { /* ignoré */ } load(); } },
          base.langs.map(l => h('option', { value: l, selected: l === lang }, langName(l)))))
      : null;
    const filters = [['all', tr('Tout')], ['todo', tr('À traduire')], ['review', tr('À revoir')]];
    const filterBar = h('div', { class: 'trfilters', role: 'radiogroup', 'aria-label': tr('Afficher') },
      filters.map(([v, t]) => h('label', { class: 'chip' }, h('input', { type: 'radio', name: 'trfilter', value: v, checked: v === filter, onchange: () => {
        filter = v; try { sessionStorage.setItem(FILTER_KEY, v); } catch (x) { /* ignoré */ } applyFilter();
      } }), ' ' + t)),
      h('input', { type: 'search', class: 'trsearch', placeholder: tr('Chercher un texte'), 'aria-label': tr('Chercher un texte'), oninput: e => { query = e.target.value.trim().toLowerCase(); applyFilter(); } }));
    el2.stats = h('div', { class: 'sumstats' });
    el2.bar = h('span');
    el2.none = h('p', { class: 'note trnone', hidden: true }, tr('Aucun texte ne correspond.'));
    // catalogue gettext (.po) : pour un traducteur et ses outils (Poedit, Weblate…)
    const poFile = h('input', { type: 'file', accept: '.po,text/x-gettext-translation', hidden: true, onchange: async e => {
      const f = e.target.files[0];
      e.target.value = '';
      if (!f) return;
      try {
        await flushAll();
        const r = await jsonPost('/api/translations/po', { lang, po: await f.text() });
        const parts = [trn(r.written, '{0} traduction écrite', '{0} traductions écrites', r.written)];
        if (r.obsolete) parts.push(trn(r.obsolete, '{0} texte d\'origine changé depuis l\'export, ignoré', '{0} textes d\'origine changés depuis l\'export, ignorés', r.obsolete));
        toast(tr('Catalogue importé : ') + parts.join(' ; '), r.obsolete ? 'info' : '');
        load();
      } catch (err) { toast(tr('Import impossible : ') + err.message, 'err'); }
    } });
    const poTools = h('div', { class: 'trtools' },
      h('a', { class: 'btn small', href: ctxURL('/api/translations/po?lang=' + encodeURIComponent(lang)), download: '',
        title: tr('Tous les textes et leurs traductions, au format gettext (Poedit, Weblate, Lokalize…), pour un traducteur') }, tr('Exporter (.po)')),
      h('button', { class: 'btn small', type: 'button', title: tr('Écrire les traductions d\'un catalogue .po traduit'), onclick: () => poFile.click() }, tr('Importer un .po…')),
      poFile);
    const kindLabel = g => g.key === 'topo' ? tr('Topo') : g.sector ? tr('Secteur') : tr('Site');
    const groups = data.groups.filter(g => g.entries.length).map(g => h('section', { class: 'tcard trgroup', id: 'tr-' + g.key },
      h('h2', null, h('span', { class: 'trkind' }, kindLabel(g)), ' ', g.title),
      h('div', { class: 'trhead trcolhead', 'aria-hidden': 'true' }, h('span', null, langName(data.main)), h('span', null, langName(lang)), h('span')),
      g.entries.map(e => row(g, e))));
    el.body.replaceChildren(
      h('section', { class: 'summary' },
        h('div', null,
          h('h1', null, tr('Traductions')),
          h('p', { class: 'subtitle' }, langName(data.main) + ' → ' + langName(lang) + '. ' + tr('Ce qui n\'est pas traduit paraît en ') + langName(data.main) + tr(' sur le site et dans le PDF.')),
          el2.stats, h('div', { class: 'trbar', 'aria-hidden': 'true' }, el2.bar)),
        h('div', { class: 'trside' }, langPick, poTools)),
      filterBar,
      h('p', { class: 'note' }, tr('Les noms (sites, secteurs, voies) sont des noms propres : ils restent tels quels, sauf si vous leur donnez une traduction. Quand un texte d\'origine change, sa traduction le suit, marquée « à revoir ».')),
      ...groups,
      data.files.length ? h('h2', { class: 'trsection' }, tr('Textes longs')) : null,
      ...data.files.map(fileCard),
      el2.none);
    summary(); applyFilter();
    // lien direct vers un groupe (#sector/<site>/<secteur>, depuis le panneau d'un secteur)
    const target = location.hash.slice(1) && document.getElementById('tr-' + decodeURIComponent(location.hash.slice(1)));
    if (target) { target.scrollIntoView({ block: 'start' }); target.classList.add('flash'); }
  }
  load();
};
