'use strict';
/* Page « Site » (/edit/_site/<site>) : nom, description (Markdown), accès, position, panorama et
   ordre des secteurs d'un site d'escalade (sites/<site>/site.yaml). Chargée après topo.js (qui
   fournit fld, card, mount, pickImage, mdNode, orderList, parseCoord, thumb…) ; s'inscrit dans PAGES.
   Lecture : GET /api/site/<site>. Écriture : POST /api/site/<site> (JSON), date en chaîne.
   Topo hérité (un site implicite) : les métadonnées sont dans topo.yaml (page Topo) ; la page est en
   lecture seule, avec le bouton « Convertir au format à sites ».
   Aucun innerHTML : tout le DOM est construit par h(). */

PAGES['site-infos'] = async function siteInfosPage(slug) {
  const app = $('#app');
  app.className = '';
  const fail = msg => errorPage('Site indisponible', msg, null, { active: 'sites', label: 'Sites', href: '/edit/sites' });
  if (!slug) { fail('Site non précisé'); return; }
  let meta;
  try { meta = await api(siteAPI(slug)); } catch (e) { fail('Site introuvable : ' + slug + ' (' + e.message + ')'); return; }

  // ----- état -----
  let F, savedJSON = '', lastSnap = '', pendingBefore = null, snapTimer = 0, savedKey = '', savedF = null, sending = false, seq = 0;
  let undoStack = [], redoStack = [], mtime = '';
  const lim = meta.limits;
  const el = {};
  const errEls = [];
  const errs = {};
  const implicit = () => meta.implicit;

  const formFrom = m => ({
    name: m.name, description: m.description || '', approach: m.approach || '', warning: m.warning || '', draft: !!m.draft,
    lat: m.location ? String(m.location.lat) : '', lon: m.location ? String(m.location.lon) : '',
    parking: geoText(m.parking), foot: geoText(m.foot),
    panoImage: m.panorama ? m.panorama.image : '', panoURL: m.panorama ? m.panorama.url : '', panoCaption: m.panorama ? m.panorama.caption : '',
    panoAnnots: m.panorama ? m.panorama.annotations || [] : [],
    thumbImage: m.thumb ? m.thumb.image : '', thumbURL: m.thumb ? m.thumb.url : '',
    coverImage: m.cover ? m.cover.image : '', coverURL: m.cover ? m.cover.url : '', coverDesign: m.cover_design || {},
  });
  siteMTimeSink = d => { mtime = d; if (meta) meta.mtime = d; }; // pages du site (pages.js)
  function adopt(m) {
    meta = m; mtime = m.mtime;
    F = formFrom(m);
    savedJSON = lastSnap = JSON.stringify(F);
    pendingBefore = null; undoStack = []; redoStack = [];
    savedF = JSON.parse(savedJSON); savedKey = JSON.stringify(bodyFrom(savedF));
  }
  // Contenu de la page tel qu'envoyé à l'enregistrement (sans la date) à partir de f : sert aussi à l'aperçu PDF du brouillon.
  function bodyFrom(f) {
    return {
      name: f.name, description: f.description, approach: f.approach, warning: f.warning, draft: !!f.draft,
      location: f.lat.trim() !== '' ? { lat: parseCoord(f.lat), lon: parseCoord(f.lon) } : null,
      parking: geoBody(f.parking), foot: geoBody(f.foot),
      panorama: f.panoImage ? { image: f.panoImage, caption: f.panoCaption, annotations: annotClean(f.panoAnnots) } : null,
      thumb: f.thumbImage, cover: f.coverImage, cover_design: f.coverDesign || {},
    };
  }
  adopt(meta);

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
    for (const k of ['parking', 'foot']) { const e = geoErr(F[k]); if (e) errs[k] = e; }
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
    // o.note : sous le champ (ce qui évite une erreur) ; o.tip : en infobulle (le reste)
    const inp = h('input', { type: 'text', value: F[key], maxlength: o.max, placeholder: o.placeholder || '', title: o.tip || null, autocomplete: 'off', spellcheck: o.spell !== false, disabled: implicit(),
      oninput: () => { F[key] = inp.value; changed(); } });
    return h('div', null, fld(label, inp), errSlot(key, inp), o.note ? h('p', { class: 'note' }, o.note) : null);
  }

  // ----- cartes -----
  const convertNote = () => h('p', { class: 'note' }, 'Disponible après la conversion au format à sites.');
  // Site en construction : publié seulement nommé, grisé, sans aucune de ses pages (l'aperçu le montre en entier)
  function draftField() {
    if (implicit()) return null;
    const cb = h('input', { type: 'checkbox', id: 'site-draft', checked: !!F.draft, onchange: () => { F.draft = cb.checked; changed(true); el.draftNote.update(); } });
    el.draftNote = mount(() => h('p', { class: 'note' + (F.draft ? ' warn' : '') }, F.draft
      ? 'Ce site est en construction : le site web et les PDF publiés le nomment, grisé, sans lien ni aucune de ses pages. L\'aperçu de l\'éditeur le montre en entier.'
      : 'Cochez pour préparer ce site sans le publier : il reste nommé, grisé et non consultable.'));
    return h('div', { class: 'draftfield' }, h('label', { class: 'chk' }, cb, ' Site en construction (brouillon)'), el.draftNote);
  }
  function identityCard() {
    return card('Identité', draftField(),
      implicit()
        ? h('div', null, fld('Nom du site', h('input', { type: 'text', value: F.name, disabled: true })),
          h('p', { class: 'note' }, 'Un topo de l\'ancien format n\'a qu\'un site, qui porte le titre du topo : ', h('a', { href: topoURL(CTX.topo, '_infos') }, 'le modifier dans les informations du topo'), '.'))
        : textField('name', 'Nom du site', { max: lim.name, tip: 'Le nom change à l\'écran, pas l\'adresse de la page.' }),
      implicit()
        ? h('div', null, fld('Accès', h('input', { type: 'text', disabled: true })), convertNote())
        : textField('approach', 'Accès', { max: lim.approach, placeholder: 'ex. 5 min depuis le parking du Moulin', tip: 'Marche d\'approche, parking.' }),
      implicit()
        ? h('div', null, fld('Interdiction / avertissement', h('input', { type: 'text', disabled: true })), h('p', { class: 'note' }, 'Ce topo est dans l\'ancien format : l\'avertissement du site est disponible après la conversion. Écrivez-le en attendant sur le secteur.'))
        : textField('warning', 'Interdiction / avertissement', { max: lim.warning, placeholder: 'ex. Falaise fermée pour travaux jusqu\'au 30/06.', note: 'Affiché en rouge en haut de chaque secteur, dans le PDF et la page web.' }));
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
        ? h('p', { class: 'note' }, 'La position de ce topo se règle dans la ', h('a', { href: topoURL(CTX.topo, '_infos') }, 'informations du topo'), '.')
        : h('p', { class: 'note' }, 'Degrés décimaux (ex. 47.10). Videz les deux champs pour retirer la position.'),
      h('div', { class: 'geobtns' }, latLonMapButton(() => F, lat, lon, changed, () => el.osm.update(), implicit()), el.osm));
  }
  // accès : parking de départ et pied de la falaise (un champ « latitude, longitude » chacun)
  function accessCard() {
    const mk = (key, label, note) => geoField({ get: () => F, key, label, changed, errSlot, disabled: implicit(), note, near: () => knownPoints(F, key) });
    return card('Accès',
      mk('parking', 'Parking', 'Point de départ de l\'approche : « latitude, longitude », choisi sur la carte ou collé. Videz le champ pour le retirer.'),
      mk('foot', 'Pied de la falaise', 'Point d\'accès au pied de la falaise ; même format. Le PDF et la page web en tirent un itinéraire.'),
      implicit() ? h('p', { class: 'note' }, 'Le parking et le pied de ce topo se règlent dans les ', h('a', { href: topoURL(CTX.topo, '_infos') }, 'informations du topo'), '.') : null);
  }
  // Vignette : l'image des cartes du site (accueil du topo) ; aucune = la première photo de ses secteurs
  function thumbCard() {
    el.thumb = mount(() => {
      const has = F.thumbImage !== '';
      return [
        h('div', { class: 'imgrow' },
          h('div', { class: 'imgprev' }, has && F.thumbURL ? h('img', { src: thumb(F.thumbURL), alt: 'Vignette du site' }) : h('span', { class: 'note' }, 'automatique')),
          h('div', { class: 'imginfo' },
            h('strong', null, 'Vignette'),
            h('div', { class: 'imgbtns' },
              h('button', { class: 'btn sm', id: 'thumb-pick', onclick: async () => {
                const r = await pickImage('thumb', F.thumbImage, slug);
                if (r === null) return;
                if (r === 'none') { F.thumbImage = ''; F.thumbURL = ''; } else { F.thumbImage = r.path; F.thumbURL = r.url; }
                changed(true); el.thumb.update();
              } }, has ? 'Changer…' : 'Choisir…'),
              has ? h('button', { class: 'btn sm', onclick: () => { F.thumbImage = ''; F.thumbURL = ''; changed(true); el.thumb.update(); } }, 'Automatique') : null))),
        h('p', { class: 'note' }, has ? 'Image des cartes du site sur l\'accueil du topo et dans son en-tête.' : 'Sans choix, la première photo de ses secteurs. Choisissez n\'importe quelle image du site (photo, illustration, panorama…).'),
      ];
    });
    return card('Vignette', el.thumb);
  }
  // Couverture du site : image (rien n'y est écrit) et textes composés (coverEditor). Elle ouvre le site dans le PDF du
  // topo complet et fait la couverture du PDF du site seul ; sans elle, le PDF du site a une couverture générée.
  function coverCard() {
    el.cover = mount(() => {
      const d = F.coverDesign || {};
      const has = F.coverImage !== '' || (d.texts || []).length > 0 || !!d.color;
      const compose = async () => {
        const r = await coverEditor({ title: 'Couverture du site', image: F.coverImage ? { path: F.coverImage, url: coverImgURL(F.coverURL, 1600) } : null,
          aspect: meta.cover_aspect, design: F.coverDesign, defaultText: F.name, site: slug });
        if (r === null) return;
        F.coverDesign = r.design;
        if (!r.image) { F.coverImage = ''; F.coverURL = ''; } else if (r.image.path !== F.coverImage) { F.coverImage = r.image.path; F.coverURL = r.image.url; }
        changed(true); el.cover.update();
      };
      return [
        h('div', { class: 'imgrow covrow' },
          h('button', { class: 'cvprevbtn', title: 'Composer la couverture', 'aria-label': 'Composer la couverture du site', onclick: compose },
            coverThumb({ design: d, image: coverImgURL(F.coverURL, 480), aspect: meta.cover_aspect, generated: h('span', { class: 'note' }, 'aucune') })),
          h('div', { class: 'imginfo' },
            h('strong', null, 'Couverture du site'),
            h('div', { class: 'imgbtns' },
              h('button', { class: 'btn sm primary', onclick: compose }, 'Composer…'),
              h('button', { class: 'btn sm', id: 'cover-pick', onclick: async () => {
                const r = await pickImage('cover', F.coverImage, slug);
                if (r === null) return;
                if (r === 'none') { F.coverImage = ''; F.coverURL = ''; } else { F.coverImage = r.path; F.coverURL = r.url; }
                changed(true); el.cover.update();
              } }, F.coverImage ? 'Changer l\'image…' : 'Image…'),
              has ? h('button', { class: 'btn sm danger', onclick: () => { F.coverImage = ''; F.coverURL = ''; F.coverDesign = {}; changed(true); el.cover.update(); } }, 'Aucune') : null))),
        h('p', { class: 'note' }, has ? 'Elle ouvre le site dans le PDF du topo complet (une page pleine) et fait la couverture du PDF du site seul. Rien n\'est écrit sur l\'image : vos textes s\'ajoutent avec « Composer… ».'
          : 'Aucune : le site s\'ouvre directement sur sa page de présentation ; son PDF à part a une couverture générée (ses photos et son nom).'),
      ];
    });
    return card('Couverture', el.cover);
  }
  function panoramaCard() {
    el.pano = mount(() => {
      const has = F.panoImage !== '';
      const cap = h('input', { type: 'text', value: F.panoCaption, maxlength: lim.caption, disabled: !has || implicit(), placeholder: 'Légende du panorama', autocomplete: 'off', 'aria-label': 'Légende du panorama',
        oninput: () => { F.panoCaption = cap.value; changed(); } });
      const clear = () => { F.panoImage = ''; F.panoURL = ''; F.panoCaption = ''; F.panoAnnots = []; changed(true); el.pano.update(); };
      return [
        h('div', { class: 'imgrow' },
          h('div', { class: 'imgprev' }, has && F.panoURL ? h('img', { src: thumb(F.panoURL), alt: 'Panorama du site' }) : h('span', { class: 'note' }, 'aucune')),
          h('div', { class: 'imginfo' },
            h('strong', null, 'Panorama'),
            implicit() ? null : h('div', { class: 'imgbtns' },
              h('button', { class: 'btn sm', id: 'pano-pick', onclick: async () => {
                const r = await pickImage('panorama', F.panoImage, slug);
                if (r === null) return;
                if (r === 'none') { clear(); return; }
                F.panoImage = r.path; F.panoURL = r.url; changed(true); el.pano.update();
              } }, has ? 'Changer…' : 'Choisir…'),
              has && F.panoURL ? annotPanoramaButton(F.panoURL, F.panoAnnots, l => { F.panoAnnots = l; changed(true); el.pano.update(); }) : null,
              has ? h('button', { class: 'btn sm danger', onclick: clear }, 'Aucune') : null))),
        fld('Légende', cap),
        implicit() ? h('p', { class: 'note' }, 'Le panorama de ce topo se règle dans la ', h('a', { href: topoURL(CTX.topo, '_infos') }, 'informations du topo'), '.') : null,
      ];
    });
    return card('Panorama', el.pano);
  }
  function dangerCard() {
    const sc = WS.sites.find(x => x.slug === slug) || { slug, name: meta.name, sectors: meta.sectors.length, routes: meta.routes, used_by: [] };
    const used = !WS.standalone && sc.used_by.length > 0;
    return card('Supprimer le site',
      h('p', { class: 'note' }, 'Le site va à la corbeille avec ses secteurs, photos et voies : rien n\'est effacé.'),
      h('button', { class: 'btn danger', id: 'site-del', disabled: !WS.standalone ? false : WS.sites.length <= 1, onclick: async () => {
        if (await deleteSiteFlow(sc)) { dropGuard(); location.href = '/edit/sites'; }
      } }, 'Supprimer ce site…'),
      used ? h('p', { class: 'note' }, 'Ce site est utilisé dans ' + plural(sc.used_by.length, 'topo', 'topos') + ' : la suppression sera refusée tant qu\'il y figure (« Retirer du topo », onglet Sites du topo).') : null,
      WS.standalone && WS.sites.length <= 1 ? h('p', { class: 'note' }, 'Un topo contient au moins un site : créez-en un autre pour pouvoir supprimer celui-ci.') : null);
  }
  function convertCard() {
    return h('section', { class: 'tcard convert' }, h('h2', null, 'Format du topo'),
      h('p', null, 'Ce topo est dans l\'ancien format : il n\'a qu\'un seul site. Pour en décrire plusieurs, convertissez-le.'),
      h('div', { class: 'convertacts' },
        h('button', { class: 'btn primary', id: 'convert', onclick: async () => {
          const sl = await convertFlow({ isDirty: () => false });
          if (sl) { dropGuard(); location.href = siteURL(sl); }
        } }, 'Convertir au format à sites'),
        h('span', { class: 'note' }, 'Le plan est montré avant toute modification ; rien n\'est converti sans votre accord.')));
  }

  // ----- description : même éditeur que les pages (mode visuel, mode avancé ; pages.js : docEditor) -----
  function descriptionCard() {
    el.desc = docEditor({ value: F.description, label: 'Description du site', readOnly: implicit(),
      placeholder: 'Présentez le site : l\'ambiance, le rocher, les conseils…',
      oninput: () => { F.description = el.desc.value(); changed(); } });
    return h('section', { class: 'tcard intro sitedesc' }, h('h2', null, 'Description'),
      implicit() ? convertNote() : h('p', { class: 'note' }, 'Affichée sur la page du site et dans le PDF. Même éditeur que les pages : « Mode avancé » montre le Markdown.'),
      el.desc.root);
  }

  function buildBody() {
    errEls.length = 0;
    el.body.replaceChildren(
      h('div', { class: 'tcol' }, implicit() ? convertCard() : null, identityCard(), implicit() ? null : sitePagesCard(slug), implicit() ? null : thumbCard(), implicit() ? null : coverCard(),
        moreFold('Position, accès, panorama, suppression…', 'site.more', 'Lieu sur la carte, parking et pied de la falaise, vue d\'ensemble et suppression du site.', locationCard(), accessCard(), panoramaCard(), dangerCard())),
      descriptionCard());
  }

  // ----- enregistrement automatique (voir autosave.js) -----
  // Les champs invalides gardent leur dernière valeur enregistrée : le reste de la page s'enregistre quand même.
  function snapshot() {
    const f = { ...F }, problems = Object.values(errs);
    if (errs.name) f.name = savedF.name;
    if (errs.lat || errs.lon) { f.lat = savedF.lat; f.lon = savedF.lon; }
    if (errs.parking) f.parking = savedF.parking;
    if (errs.foot) f.foot = savedF.foot;
    const body = bodyFrom(f);
    return { key: JSON.stringify(body), body, problems, f };
  }
  async function send(snap, o) {
    sending = true; seq++;
    try {
      const m = await api(siteAPI(slug), { method: 'POST', headers: { 'Content-Type': 'application/json' }, keepalive: !!(o && o.keepalive), body: JSON.stringify({ mtime, ...snap.body }) });
      mtime = m.mtime; meta = { ...meta, name: m.name, mtime: m.mtime };
      savedKey = snap.key; savedF = snap.f; savedJSON = JSON.stringify(snap.f);
      setBanner('');
      refreshTopo().catch(() => {}); // nom du site dans les listes
      api('/api/workspace').then(w => { WS = w; }).catch(() => {});
    } finally { sending = false; seq++; }
  }
  const AS = Autosave.create({
    readOnly: implicit, snapshot, saved: () => savedKey, send,
    onState: i => { if (el.status) { setStatus(el.status, i.state, i.text); setTitle(i.state !== 'ok' && i.state !== 'ro', 'Informations', meta.name, 'Sites'); } },
    onConflict: () => conflict(),
  });

  // ----- en-tête et état -----
  function refreshUI() {
    PV.notify();
    el.undo.disabled = implicit() || !(undoStack.length || (pendingBefore !== null && pendingBefore !== JSON.stringify(F)));
    el.redo.disabled = implicit() || !redoStack.length;
    el.titleName.textContent = meta.name;
    const cn = $('.crumbbar li.lv-site .cname'); if (cn) cn.textContent = meta.name;
    AS.touch();
  }
  function setBanner(msg, ...buttons) {
    el.banner.replaceChildren(...(msg ? [h('div', { class: 'banner' }, h('span', null, msg), ...buttons)] : []));
  }
  // Fichier modifié ailleurs : plus aucun enregistrement tant que l'utilisateur n'a pas choisi (ni écrasement, ni boucle)
  function conflict() {
    el.banner.replaceChildren(Autosave.conflictBar('site', reloadFromDisk, keepMine));
    refreshUI();
  }
  async function reloadFromDisk() {
    if (AS.hasUnsaved() && !await dialog({ title: 'Recharger depuis le disque ?', confirm: 'Abandonner mes modifications', danger: true,
      body: [h('p', null, 'Vos modifications de ce site qui ne sont pas enregistrées seront perdues : c\'est la version qui est sur le disque qui sera affichée.')] })) return;
    try {
      const m = await api(siteAPI(slug));
      await refreshTopo();
      adopt(m);
      setBanner(''); AS.clearConflict(); buildBody(); validate(); refreshUI(); toast('Site rechargé');
    } catch (e) { toast('Rechargement impossible : ' + e.message, 'err'); }
  }
  async function keepMine() {
    let m;
    try { m = await api(siteAPI(slug)); } catch (e) { return toast('Lecture du disque impossible : ' + e.message, 'err'); }
    const lines = Autosave.diffFields(formFrom(m), F, { name: 'Nom', approach: 'Accès', warning: 'Interdiction', lat: 'Latitude', lon: 'Longitude', parking: 'Parking', foot: 'Pied de la falaise', description: 'Description', panoImage: 'Image du panorama', panoCaption: 'Légende du panorama', thumbImage: 'Vignette' });
    if (!await Autosave.keepDialog(lines)) return;
    mtime = m.mtime; savedKey = '';
    setBanner(''); AS.clearConflict(); toast('Votre version remplace celle du disque');
  }
  // modification externe : surveillance légère de la date du fichier (sans jamais confondre avec nos propres enregistrements)
  async function pollExternal() {
    if (document.hidden || implicit() || sending || AS.inConflict()) return;
    const s0 = seq;
    try {
      const m = await api(siteAPI(slug));
      if (sending || seq !== s0 || AS.inConflict()) return;
      if (m.mtime === mtime) return;
      if (!AS.hasUnsaved()) { await refreshTopo(); adopt(m); buildBody(); validate(); refreshUI(); toast('Site mis à jour : modifié ailleurs', 'info'); } else AS.setConflict('Le site a été modifié en dehors de cet écran.');
    } catch (e) { /* serveur arrêté ou fichier en cours d'écriture */ }
  }
  setInterval(pollExternal, 4000);
  window.addEventListener('focus', pollExternal);
  liveEvents('site:' + slug, pollExternal);

  const draftBody = () => bodyFrom(F);
  function pvDraft() {
    if (implicit()) return {};
    if (Object.keys(errs).length) return null;
    return { site: { slug, ...draftBody() } };
  }

  // ----- navigation et clavier -----
  const leave = Autosave.guardFor(AS, 'de ce site');
  const guard = href => { commit(); return leave(href); };
  const dropGuard = () => AS.drop();
  document.addEventListener('keydown', ev => {
    if (document.querySelector('.modal')) return;
    const mod = ev.ctrlKey || ev.metaKey;
    if (mod && ev.key.toLowerCase() === 's') { ev.preventDefault(); commit(); AS.flush().then(ok => toast(ok ? 'Enregistré' : 'Pas enregistré : ' + (AS.reason() || 'voir le bandeau'), ok ? '' : 'warn')); return; }
    if (mod && !isTyping(ev.target) && ev.key.toLowerCase() === 'z') { ev.preventDefault(); if (ev.shiftKey) redo(); else undo(); return; }
    if (mod && !isTyping(ev.target) && ev.key.toLowerCase() === 'y') { ev.preventDefault(); redo(); }
  });

  // ----- page -----
  el.status = statusEl();
  el.undo = undoBtn(undo);
  el.redo = redoBtn(redo);
  el.banner = h('div');
  el.body = h('div', { class: 'topobody sitebody' });
  app.replaceChildren(h('div', { class: 'shell' },
    appHeader({ active: 'sites', guard, status: el.status, undo: el.undo, redo: el.redo, web: previewSitePath(slug),
      crumbs: siteCrumbs(slug, meta.name, 'Informations'), crumbExtra: previewWith(slug, guard), tabs: siteTabs(slug, 'infos'), tabsLabel: 'Sections du site',
      pv: PV.attach({ scope: () => 'front', draft: pvDraft }) }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pagewrap' },
      el.banner,
      topo.buildError ? buildBanner(topo.buildError) : null,
      sharedBanner(slug),
      h('div', { class: 'pagehead lv-site sr' }, h('h1', null, el.titleName = h('span', { class: 'ptitle' }, meta.name))),
      el.body))));
  buildBody(); validate(); refreshUI();
  setTitle(false, 'Informations', meta.name, 'Sites');
};
