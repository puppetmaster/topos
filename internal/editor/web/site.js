'use strict';
/* Page « Site » (/edit/_site/<site>) : nom, description (Markdown), accès, position, panorama et
   ordre des secteurs d'un site d'escalade (sites/<site>/site.yaml). Chargée après topo.js (qui
   fournit fld, card, mount, pickImage, mdNode, orderList, parseCoord, thumb…) ; s'inscrit dans PAGES.
   Lecture : GET /api/site/<site>. Écriture : POST /api/site/<site> (JSON), date en chaîne.
   Topo hérité (un site implicite) : les métadonnées sont dans topo.yaml (page Topo) ; la page est en
   lecture seule, avec le bouton « Convertir au format à sites ».
   Aucun innerHTML : tout le DOM est construit par h(). */

PAGES['_site'] = async function sitePage(slug) {
  const app = $('#app');
  app.className = '';
  const fail = msg => app.append(h('p', { style: { padding: '2rem' } }, msg + ' — ', h('a', { href: '/edit' }, 'retour')));
  if (!slug) { fail('Site non précisé'); return; }
  let meta;
  try { meta = await api(siteAPI(slug)); } catch (e) { fail('Site introuvable : ' + slug + ' (' + e.message + ')'); return; }

  // ----- état -----
  let F, savedJSON = '', lastSnap = '', pendingBefore = null, snapTimer = 0;
  let undoStack = [], redoStack = [], saving = false, mtime = '', extChanged = false;
  const lim = meta.limits;
  const el = {};
  const errEls = [];
  const errs = {};
  const implicit = () => meta.implicit;

  const formFrom = m => ({
    name: m.name, description: m.description || '', approach: m.approach || '', warning: m.warning || '',
    lat: m.location ? String(m.location.lat) : '', lon: m.location ? String(m.location.lon) : '',
    panoImage: m.panorama ? m.panorama.image : '', panoURL: m.panorama ? m.panorama.url : '', panoCaption: m.panorama ? m.panorama.caption : '',
  });
  function adopt(m) {
    meta = m; mtime = m.mtime;
    F = formFrom(m);
    savedJSON = lastSnap = JSON.stringify(F);
    pendingBefore = null; undoStack = []; redoStack = []; extChanged = false;
  }
  adopt(meta);
  const dirty = () => !implicit() && JSON.stringify(F) !== savedJSON;
  const siteEntry = () => siteOf(slug); // entrée de /api/topo : secteurs, totaux, date (ordre, suppression)

  // ----- historique (instantanés ; une séance de saisie = un point) -----
  function commit() {
    clearTimeout(snapTimer);
    const now = JSON.stringify(F);
    if (pendingBefore !== null && pendingBefore !== now) { undoStack.push(pendingBefore); if (undoStack.length > 100) undoStack.shift(); redoStack = []; }
    pendingBefore = null; lastSnap = now;
    refreshUI();
  }
  function changed(now) {
    if (pendingBefore === null) pendingBefore = lastSnap;
    clearTimeout(snapTimer);
    if (now) commit(); else snapTimer = setTimeout(commit, 600);
    validate(); refreshUI();
  }
  function restore(snap) {
    F = JSON.parse(snap);
    lastSnap = snap; pendingBefore = null;
    buildBody(); validate(); refreshUI();
  }
  function undo() { commit(); if (!undoStack.length) return; redoStack.push(JSON.stringify(F)); restore(undoStack.pop()); }
  function redo() { commit(); if (!redoStack.length) return; undoStack.push(JSON.stringify(F)); restore(redoStack.pop()); }

  // ----- validation (miroir de model.SiteEdit ; le serveur reste l'autorité) -----
  function validate() {
    for (const k of Object.keys(errs)) delete errs[k];
    if (F.name.trim() === '') errs.name = 'Le nom du site est obligatoire.';
    const la = F.lat.trim(), lo = F.lon.trim();
    if (la !== '' || lo !== '') {
      const a = parseCoord(la), b = parseCoord(lo);
      if (la === '' || lo === '') errs.lat = 'Renseignez la latitude et la longitude, ou videz les deux.';
      else if (!(a >= -90 && a <= 90)) errs.lat = 'Latitude : un nombre entre −90 et 90.';
      else if (!(b >= -180 && b <= 180)) errs.lon = 'Longitude : un nombre entre −180 et 180.';
    }
    for (const e of errEls) {
      const msg = errs[e.key] || '';
      e.node.textContent = msg;
      e.node.hidden = !msg;
      for (const i of e.inputs) i.classList.toggle('bad', !!msg);
    }
  }
  function errSlot(key, ...inputs) {
    const node = h('div', { class: 'fielderr', role: 'alert', hidden: true });
    errEls.push({ key, node, inputs });
    return node;
  }
  function textField(key, label, o) {
    o = o || {};
    const inp = h('input', { type: 'text', value: F[key], maxlength: o.max, placeholder: o.placeholder || '', autocomplete: 'off', spellcheck: o.spell !== false, disabled: implicit(),
      oninput: () => { F[key] = inp.value; changed(); } });
    return h('div', null, fld(label, inp), errSlot(key, inp), o.note ? h('p', { class: 'note' }, o.note) : null);
  }

  // ----- cartes -----
  const convertNote = () => h('p', { class: 'note' }, 'Disponible après la conversion au format à sites.');
  function identityCard() {
    return card('Identité',
      implicit()
        ? h('div', null, fld('Nom du site', h('input', { type: 'text', value: F.name, disabled: true })),
          h('p', { class: 'note' }, 'Un topo au format hérité n\'a qu\'un site, qui porte le titre du topo : ', h('a', { href: '/edit/_topo' }, 'le modifier dans la page Topo'), '.'))
        : textField('name', 'Nom du site', { max: lim.name, note: 'Renommer le site ne change pas son dossier ni son adresse (sites/' + meta.slug + '/).' }),
      implicit()
        ? h('div', null, fld('Accès', h('input', { type: 'text', disabled: true })), convertNote())
        : textField('approach', 'Accès', { max: lim.approach, placeholder: 'ex. 5 min depuis le parking du Moulin', note: 'Marche d\'approche, parking : affiché sur la page du site et dans le PDF.' }),
      implicit()
        ? h('div', null, fld('Interdiction / avertissement', h('input', { type: 'text', disabled: true })), h('p', { class: 'note' }, 'Un topo au format hérité n\'a pas de site.yaml : l\'avertissement du site est disponible après la conversion. Écrivez-le en attendant sur le secteur.'))
        : textField('warning', 'Interdiction / avertissement', { max: lim.warning, placeholder: 'ex. Falaise fermée pour travaux jusqu\'au 30/06.', note: 'Affiché en rouge dans le PDF et le site, en haut de chaque secteur. Vaut pour tout le site.' }));
  }
  function locationCard() {
    const mk = (key, label, ph) => {
      const i = h('input', { type: 'text', inputMode: 'decimal', value: F[key], placeholder: ph, autocomplete: 'off', 'aria-label': label, disabled: implicit(),
        oninput: () => { F[key] = i.value; changed(); el.osm.update(); } });
      return i;
    };
    const lat = mk('lat', 'Latitude', 'ex. 47.10'), lon = mk('lon', 'Longitude', 'ex. 4.78');
    el.osm = mount(() => {
      const a = parseCoord(F.lat), b = parseCoord(F.lon);
      if (errs.lat || errs.lon || !(a >= -90 && a <= 90) || !(b >= -180 && b <= 180)) return h('span', { class: 'note' }, 'Renseignez les deux coordonnées pour voir le lieu.');
      return h('a', { class: 'btn sm', href: `https://www.openstreetmap.org/?mlat=${a.toFixed(5)}&mlon=${b.toFixed(5)}#map=14/${a.toFixed(5)}/${b.toFixed(5)}`, target: '_blank', rel: 'noopener noreferrer' }, 'Voir sur OpenStreetMap ↗');
    });
    return card('Position',
      h('div', { class: 'row2' }, fld('Latitude (°)', lat), fld('Longitude (°)', lon)),
      errSlot('lat', lat), errSlot('lon', lon),
      implicit()
        ? h('p', { class: 'note' }, 'La position de ce topo se règle dans la ', h('a', { href: '/edit/_topo' }, 'page Topo'), '.')
        : h('p', { class: 'note' }, 'Degrés décimaux, séparateur « . » ou « , ». Videz les deux champs pour retirer la position. Le site en tire un lien OpenStreetMap.'),
      el.osm);
  }
  function panoramaCard() {
    el.pano = mount(() => {
      const has = F.panoImage !== '';
      const cap = h('input', { type: 'text', value: F.panoCaption, maxlength: lim.caption, disabled: !has || implicit(), placeholder: 'Légende du panorama', autocomplete: 'off', 'aria-label': 'Légende du panorama',
        oninput: () => { F.panoCaption = cap.value; changed(); } });
      const clear = () => { F.panoImage = ''; F.panoURL = ''; F.panoCaption = ''; changed(true); el.pano.update(); };
      return [
        h('div', { class: 'imgrow' },
          h('div', { class: 'imgprev' }, has && F.panoURL ? h('img', { src: thumb(F.panoURL), alt: 'Panorama du site' }) : h('span', { class: 'note' }, 'aucune')),
          h('div', { class: 'imginfo' },
            h('strong', null, 'Panorama'), h('code', null, has ? F.panoImage : '—'),
            implicit() ? null : h('div', { class: 'imgbtns' },
              h('button', { class: 'btn sm', id: 'pano-pick', onclick: async () => {
                const r = await pickImage('panorama', F.panoImage, slug);
                if (r === null) return;
                if (r === 'none') { clear(); return; }
                F.panoImage = r.path; F.panoURL = r.url; changed(true); el.pano.update();
              } }, has ? 'Changer…' : 'Choisir…'),
              has ? h('button', { class: 'btn sm danger', onclick: clear }, 'Aucune') : null))),
        fld('Légende', cap),
        implicit() ? h('p', { class: 'note' }, 'Le panorama de ce topo se règle dans la ', h('a', { href: '/edit/_topo' }, 'page Topo'), '.') : null,
      ];
    });
    return card('Panorama', el.pano);
  }
  function sectorsCard() {
    el.orders = mount(() => {
      const st = siteEntry();
      if (!st || !st.sectors.length) return h('p', { class: 'note' }, 'Aucun secteur dans ce site.');
      return [
        h('p', { class: 'note' }, 'Glissez ou utilisez les flèches. L\'ordre s\'écrit tout de suite dans ' + (implicit() ? 'topo.yaml' : 'site.yaml') + ' (liste « sectors: ») : cette action n\'est pas annulable avec « Annuler ».'),
        orderList(st.sectors.map(x => ({ key: x.slug, name: x.name })), reorder),
        h('ul', { class: 'sitelinks' }, st.sectors.map(x => h('li', null, h('a', { href: secURL(slug, x.slug), onclick: ev => { if (!guard(secURL(slug, x.slug))) ev.preventDefault(); } }, 'Éditer « ' + x.name + ' »')))),
      ];
    });
    return card('Secteurs du site', el.orders);
  }
  async function reorder(slugs) {
    try {
      const r = await jsonPost(siteAPI(slug) + '/sectors/order', { slugs, topo_mtime: topo.topoMTime, site_mtime: implicit() ? '0' : mtime });
      if (!implicit()) mtime = r.siteMTime || mtime; // site.yaml vient d'être réécrit par cette action
      await refreshTopo();
      if (implicit()) topo.topoMTime = r.topoMTime;
      el.orders.update();
      toast('Ordre des secteurs enregistré');
    } catch (e) { handleErr(e, 'Réordonnancement impossible'); }
  }
  function dangerCard() {
    const last = topo.sites.length <= 1;
    return card('Supprimer le site',
      h('p', { class: 'note' }, 'Le dossier du site est déplacé dans ' + topo.trashDir + '/ (secteurs, photos et voies comprises) : rien n\'est effacé.'),
      h('button', { class: 'btn danger', id: 'site-del', disabled: last, onclick: async () => {
        if (await deleteSiteFlow(siteEntry())) { dropGuard(); location.href = '/edit'; }
      } }, 'Supprimer ce site…'),
      last ? h('p', { class: 'note' }, 'Un topo contient au moins un site : créez-en un autre pour pouvoir supprimer celui-ci.') : null);
  }
  function convertCard() {
    return h('section', { class: 'tcard convert' }, h('h2', null, 'Format du topo'),
      h('p', null, 'Ce topo est au format hérité : un seul site, implicite, dont les métadonnées sont dans topo.yaml. Pour décrire plusieurs sites, convertissez-le au format à sites.'),
      h('div', { class: 'convertacts' },
        h('button', { class: 'btn primary', id: 'convert', onclick: async () => {
          const sl = await convertFlow({ isDirty: dirty });
          if (sl) { dropGuard(); location.href = siteURL(sl); }
        } }, 'Convertir au format à sites'),
        h('span', { class: 'note' }, 'Le plan est montré avant toute modification ; rien n\'est converti sans votre accord.')));
  }

  // ----- description : Markdown + aperçu (même analyseur que le site) -----
  let prevSeq = 0, prevTimer = 0;
  function schedulePreview() {
    clearTimeout(prevTimer);
    prevTimer = setTimeout(async () => {
      const seq = ++prevSeq;
      try {
        const r = await jsonPost('/api/markdown', { text: F.description });
        if (seq !== prevSeq) return;
        el.preview.replaceChildren(...(r.blocks || []).map(mdNode).filter(Boolean));
        if (!r.blocks || !r.blocks.length) el.preview.append(h('p', { class: 'note' }, 'L\'aperçu apparaît ici.'));
      } catch (e) { if (seq === prevSeq) el.preview.replaceChildren(h('p', { class: 'note warn' }, 'Aperçu impossible : ' + e.message)); }
    }, 250);
  }
  function descriptionCard() {
    const ta = h('textarea', { class: 'mdedit', id: 'f-sdescription', value: F.description, spellcheck: true, disabled: implicit(), 'aria-label': 'Description du site (Markdown)', placeholder: 'Présentation du site, en Markdown…',
      oninput: () => { F.description = ta.value; changed(); schedulePreview(); } });
    el.preview = h('div', { class: 'mdprev', 'aria-label': 'Aperçu de la description' });
    return h('section', { class: 'tcard intro' }, h('h2', null, 'Description'),
      implicit() ? convertNote() : h('p', { class: 'note' }, 'Markdown ; mêmes règles de liens que le site (http, https, mailto ; le HTML brut est ignoré). Affichée sur la page du site et dans le PDF.'),
      h('div', { class: 'mdsplit' }, ta, el.preview));
  }

  function buildBody() {
    errEls.length = 0;
    el.body.replaceChildren(
      h('div', { class: 'tcol' }, implicit() ? convertCard() : null, identityCard(), locationCard(), panoramaCard(), sectorsCard(), dangerCard()),
      descriptionCard());
    schedulePreview();
  }

  // ----- en-tête et état -----
  function refreshUI() {
    PV.notify();
    const d = dirty();
    setStatus(el.status, implicit() ? 'ro' : saving ? 'saving' : d ? 'dirty' : 'ok');
    const bad = Object.keys(errs).length > 0;
    el.save.disabled = implicit() || saving || !d || bad || extChanged;
    el.save.title = implicit() ? 'Lecture seule : convertissez le topo pour modifier le site' : bad ? 'Corrigez les champs en erreur' : 'Enregistrer (Ctrl+S)';
    el.undo.disabled = implicit() || !(undoStack.length || (pendingBefore !== null && pendingBefore !== JSON.stringify(F)));
    el.redo.disabled = implicit() || !redoStack.length;
    document.title = (d ? '● ' : '') + meta.name + ' — site — éditeur';
    el.titleName.textContent = meta.name;
  }
  function setBanner(msg, ...buttons) {
    el.banner.replaceChildren(...(msg ? [h('div', { class: 'banner' }, h('span', null, msg), ...buttons)] : []));
  }
  function conflict(msg) {
    setBanner(msg || 'Le fichier du site a été modifié sur le disque.',
      h('button', { class: 'btn sm', id: 'site-reload', onclick: reloadFromDisk }, 'Recharger depuis le disque'),
      h('button', { class: 'btn sm', onclick: () => setBanner('') }, 'Garder mon travail ouvert'));
  }
  function handleErr(e, what) {
    if (e.status === 409) conflict(e.message); else toast(what + ' : ' + e.message, 'err');
  }
  async function reloadFromDisk() {
    if (dirty() && !confirm('Abandonner vos modifications non enregistrées et recharger le fichier ?')) return;
    try {
      const m = await api(siteAPI(slug));
      await refreshTopo();
      adopt(m);
      setBanner(''); buildBody(); validate(); refreshUI(); toast('Rechargé');
    } catch (e) { toast('Rechargement impossible : ' + e.message, 'err'); }
  }
  // modification externe : surveillance légère de la date du fichier (comme pour un secteur)
  async function pollExternal() {
    if (saving || extChanged || document.hidden || implicit()) return;
    try {
      const m = await api(siteAPI(slug));
      if (m.mtime !== mtime && !saving) {
        extChanged = true; refreshUI();
        conflict('Le fichier du site a été modifié en dehors de l\'éditeur. L\'enregistrement est bloqué tant que vous n\'avez pas rechargé.');
      }
    } catch (e) { /* serveur arrêté ou fichier en cours d'écriture */ }
  }
  setInterval(pollExternal, 4000);
  window.addEventListener('focus', pollExternal);

  // Contenu de la page tel qu'envoyé à l'enregistrement (sans la date) : sert aussi à l'aperçu PDF du brouillon.
  function draftBody() {
    return {
      name: F.name, description: F.description, approach: F.approach, warning: F.warning,
      location: F.lat.trim() !== '' ? { lat: parseCoord(F.lat), lon: parseCoord(F.lon) } : null,
      panorama: F.panoImage ? { image: F.panoImage, caption: F.panoCaption } : null,
    };
  }
  function pvDraft() {
    if (implicit()) return {};
    if (Object.keys(errs).length) return null;
    return { site: { slug, ...draftBody() } };
  }

  async function save() {
    commit();
    if (implicit() || saving || !dirty() || Object.keys(errs).length || extChanged) return;
    saving = true; refreshUI();
    try {
      const m = await jsonPost(siteAPI(slug), { mtime, ...draftBody() });
      saving = false;
      adopt(m);
      await refreshTopo(); // nom du site dans les listes
      setBanner('');
      buildBody(); validate(); refreshUI();
      toast('Site enregistré');
    } catch (e) { saving = false; handleErr(e, 'Enregistrement impossible'); refreshUI(); }
  }

  // ----- navigation et clavier -----
  function guard(href) {
    commit();
    if (!dirty()) return true;
    dialog({ title: 'Quitter sans enregistrer ?', confirm: 'Quitter', danger: true,
      body: [h('p', null, 'Des modifications du site ne sont pas enregistrées ; elles seraient perdues.')] }).then(r => { if (r) { dropGuard(); location.href = href; } });
    return false;
  }
  const onBeforeUnload = ev => { if (dirty()) { ev.preventDefault(); ev.returnValue = ''; } };
  const dropGuard = () => window.removeEventListener('beforeunload', onBeforeUnload);
  window.addEventListener('beforeunload', onBeforeUnload);
  document.addEventListener('keydown', ev => {
    if (document.querySelector('.modal')) return;
    const mod = ev.ctrlKey || ev.metaKey;
    if (mod && ev.key.toLowerCase() === 's') { ev.preventDefault(); save(); return; }
    if (mod && !isTyping(ev.target) && ev.key.toLowerCase() === 'z') { ev.preventDefault(); if (ev.shiftKey) redo(); else undo(); return; }
    if (mod && !isTyping(ev.target) && ev.key.toLowerCase() === 'y') { ev.preventDefault(); redo(); }
  });

  // ----- page -----
  el.status = statusEl();
  el.undo = undoBtn(undo);
  el.redo = redoBtn(redo);
  el.save = saveBtn(save);
  el.banner = h('div');
  el.body = h('div', { class: 'topobody sitebody' });
  app.replaceChildren(h('div', { class: 'shell' },
    appHeader({ active: 'secteurs', guard, status: el.status, undo: el.undo, redo: el.redo, site: previewSitePath(slug),
      pv: PV.attach({ scope: () => 'front', draft: pvDraft }), save: el.save }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pagewrap' },
      el.banner,
      topo.buildError ? h('div', { class: 'banner' }, 'Erreur de construction : ' + topo.buildError) : null,
      h('h1', { class: 'pagetitle' }, h('span', { class: 'sitelabel' }, 'Site'), el.titleName = h('span', null, meta.name)),
      el.body))));
  buildBody(); validate(); refreshUI();
  document.title = meta.name + ' — site — éditeur';
};
