'use strict';
/* Page « Topo » (/edit/_topo) : topo.yaml et introduction. Chargée après common.js
   (h, api, jsonPost, dialog, navBar, toast, topo, previewURL…) ; s'inscrit dans PAGES.
   Lecture : GET /api/topo/meta. Écriture : POST /api/topo (JSON), mtimes en chaînes.
   Aucun innerHTML : tout le DOM est construit par h() ; l'aperçu Markdown vient d'un
   arbre JSON de types fermés (POST /api/markdown), jamais de HTML. */

// ----- composants partagés avec la page Site (site.js) -----
const parseCoord = s => { s = s.trim().replace(',', '.'); return /^-?\d+(\.\d+)?$/.test(s) ? Number(s) : NaN; };
// Point géographique saisi dans un seul champ « latitude, longitude » (collé depuis une carte : « 47.0987, 4.7763 »).
// Séparateurs admis : virgule, point-virgule ou espace (virgule décimale comprise : « 47,0987 4,7763 »).
// parseGeo : null si vide, { lat, lon } si valide, { err } sinon (message clair).
const GEO_FORMAT = 'Format attendu : latitude, longitude (ex. 47.0987, 4.7763).';
function parseGeo(s) {
  s = (s || '').replace(/[°()[\]]/g, ' ').trim();
  if (s === '') return null;
  let parts = null;
  for (const re of [/\s*;\s*/, /\s*,\s+|\s+/, /\s*,\s*/]) {
    const p = s.split(re);
    if (p.length === 2 && p[0] !== '' && p[1] !== '') { parts = p; break; }
  }
  if (!parts) return { err: GEO_FORMAT };
  const lat = parseCoord(parts[0]), lon = parseCoord(parts[1]);
  if (Number.isNaN(lat) || Number.isNaN(lon)) return { err: GEO_FORMAT };
  if (!(lat >= -90 && lat <= 90)) return { err: 'Latitude : un nombre entre −90 et 90 (la latitude se donne en premier).' };
  if (!(lon >= -180 && lon <= 180)) return { err: 'Longitude : un nombre entre −180 et 180.' };
  return { lat, lon };
}
const geoText = l => l ? l.lat + ', ' + l.lon : '';
const geoErr = s => { const g = parseGeo(s); return g && g.err ? g.err : ''; };
const geoBody = s => { const g = parseGeo(s); return g && !g.err ? { lat: g.lat, lon: g.lon } : null; };
const osmLinkURL = (a, b) => `https://www.openstreetmap.org/?mlat=${a.toFixed(5)}&mlon=${b.toFixed(5)}#map=16/${a.toFixed(5)}/${b.toFixed(5)}`;
// Champ de point géographique : get() renvoie le formulaire courant (il est remplacé par l'annulation), key sa clé,
// changed et errSlot viennent de la page ; le message d'erreur s'affiche via validate() (errs[key]).
function geoField(o) {
  const inp = h('input', { type: 'text', inputMode: 'decimal', value: o.get()[o.key], placeholder: o.placeholder || 'ex. 47.0987, 4.7763', autocomplete: 'off', spellcheck: false,
    'aria-label': o.label, disabled: !!o.disabled });
  const link = mount(() => {
    const g = parseGeo(o.get()[o.key]);
    if (!g) return h('span', { class: 'note' }, 'Collez « latitude, longitude » depuis une carte pour vérifier le lieu.');
    if (g.err) return null;
    return h('a', { class: 'btn sm', href: osmLinkURL(g.lat, g.lon), target: '_blank', rel: 'noopener noreferrer' }, 'Voir sur OpenStreetMap ↗');
  });
  inp.addEventListener('input', () => { o.get()[o.key] = inp.value; o.changed(); link.update(); });
  const pickBtn = mapButton({ id: 'map-' + o.key, title: o.label + ' : choisir sur la carte', disabled: o.disabled,
    point: () => { const g = parseGeo(o.get()[o.key]); return g && !g.err ? g : null; }, near: o.near,
    set: p => { inp.value = geoText(p); o.get()[o.key] = inp.value; o.changed(true); link.update(); } });
  inp.addEventListener('change', () => { // valeur valide : écriture normalisée « lat, lon »
    const g = parseGeo(inp.value);
    if (g && !g.err && inp.value !== geoText(g)) { inp.value = geoText(g); o.get()[o.key] = inp.value; o.changed(); link.update(); }
  });
  return h('div', null, fld(o.label, inp), o.errSlot(o.key, inp), o.note ? h('p', { class: 'note' }, o.note) : null, h('div', { class: 'geobtns' }, pickBtn, link));
}
// Points connus d'un formulaire (position lat / lon, parking, pied), sauf skip : repères de la carte.
function knownPoints(F, skip) {
  const out = [];
  const a = parseCoord(F.lat || ''), b = parseCoord(F.lon || '');
  if (skip !== 'location' && a >= -90 && a <= 90 && b >= -180 && b <= 180) out.push({ lat: a, lon: b, label: 'Position du site' });
  for (const [k, label] of [['parking', 'Parking'], ['foot', 'Pied de la falaise']]) {
    const g = k !== skip ? parseGeo(F[k]) : null;
    if (g && !g.err) out.push({ lat: g.lat, lon: g.lon, label });
  }
  return out;
}
// Bouton de carte des champs Latitude / Longitude séparés (position du site ou du topo hérité).
function latLonMapButton(getF, latInp, lonInp, changed, after, disabled) {
  return mapButton({ id: 'map-location', title: 'Position : choisir sur la carte', disabled,
    point: () => { const F = getF(), a = parseCoord(F.lat), b = parseCoord(F.lon); return a >= -90 && a <= 90 && b >= -180 && b <= 180 ? { lat: a, lon: b } : null; },
    near: () => knownPoints(getF(), 'location'),
    set: p => { const F = getF(); F.lat = latInp.value = String(p.lat); F.lon = lonInp.value = String(p.lon); changed(true); after(); } });
}
function fld(label, input, ...extra) { return h('label', { class: 'fld' }, h('span', { class: 'lbl' }, label), input, ...extra); }
function card(title, ...kids) { return h('section', { class: 'tcard' }, h('h2', null, title), ...kids); }
// mount : zone d'une carte re-rendue seule (le reste du formulaire garde le focus)
// « Plus de réglages » : le reste de la page, replié (l'état ouvert / fermé se garde le temps de l'onglet)
function moreFold(title, memo, hint, ...cards) {
  const d = h('details', { class: 'moredetail', id: 'more-' + memo.replace('.', '-') }, h('summary', null, title), hint ? h('p', { class: 'note' }, hint) : null, h('div', { class: 'tcol' }, ...cards));
  try { d.open = sessionStorage.getItem('topo.' + memo) === '1'; } catch (e) { /* stockage indisponible */ }
  d.addEventListener('toggle', () => { try { sessionStorage.setItem('topo.' + memo, d.open ? '1' : '0'); } catch (e) { /* ignoré */ } });
  return d;
}

function mount(fn) {
  const box = h('div', { class: 'mount' });
  box.update = () => box.replaceChildren(...[].concat(fn()).filter(x => x != null && x !== false));
  box.update();
  return box;
}

const thumb = u => u && u.startsWith('/media/') ? u + (u.includes('?') ? '' : '?w=240') : u;
const fmtSize = n => n > 1 << 20 ? (n / (1 << 20)).toFixed(1) + ' Mo' : Math.max(1, Math.round(n / 1024)) + ' Ko';

// Choix d'une image : grille des images de images/ ou envoi d'une nouvelle.
// Résout { path, url } (choix), 'none' (« aucune ») ou null (annulé).
function pickImage(kind, current, site) {
  return new Promise(resolve => {
    const prev = document.activeElement;
    const grid = h('div', { class: 'imggrid', role: 'listbox', 'aria-label': 'Images disponibles' }, h('p', { class: 'note' }, 'Chargement…'));
    const msg = h('p', { class: 'note', 'aria-live': 'polite' });
    const file = h('input', { type: 'file', accept: 'image/jpeg,image/png,image/webp,image/gif', hidden: true, onchange: upload });
    const upBtn = h('button', { class: 'btn primary', onclick: () => file.click() }, 'Envoyer une image…');
    const box = h('div', { class: 'modal dlg', onclick: ev => { if (ev.target === box) done(null); } },
      h('div', { class: 'box wide', role: 'dialog', 'aria-modal': 'true', 'aria-label': kind === 'page' ? 'Choisir une image' : kind === 'cover' ? 'Choisir la couverture' : kind === 'thumb' ? 'Choisir la vignette' : kind === 'banner' ? 'Choisir la bannière' : 'Choisir le panorama' },
        h('h2', null, kind === 'page' ? 'Image de la page' : kind === 'cover' ? 'Image de couverture' : kind === 'thumb' ? 'Vignette du site' : kind === 'banner' ? 'Bannière du site web' : 'Image de panorama'),
        h('p', { class: 'note' }, (site ? 'Images du site et du dossier images/ du topo. Un envoi les ajoute à celles du site' : 'Images du dossier images/. Un envoi les y ajoute') + ' (JPEG, PNG, WebP ou GIF ; plafonds de taille habituels).'),
        grid, msg,
        h('p', { class: 'dlgactions' }, upBtn, file, h('button', { class: 'btn', onclick: () => done('none') }, 'Aucune image'), h('button', { class: 'btn', onclick: () => done(null) }, 'Annuler'))));
    function onkey(ev) { if (ev.key === 'Escape') { ev.preventDefault(); ev.stopPropagation(); done(null); } }
    function done(v) { document.removeEventListener('keydown', onkey, true); box.remove(); if (prev && prev.focus) prev.focus(); resolve(v); }
    async function upload() {
      const f = file.files[0];
      if (!f) return;
      const fd = new FormData();
      fd.append('kind', kind); fd.append('file', f); if (site) fd.append('site', site);
      upBtn.disabled = true; msg.textContent = 'Envoi…';
      try {
        const r = await api('/api/topo/upload', { method: 'POST', body: fd });
        done({ path: r.path, url: r.url });
      } catch (e) { msg.textContent = 'Envoi impossible : ' + e.message; msg.classList.add('warn'); upBtn.disabled = false; }
    }
    document.addEventListener('keydown', onkey, true);
    document.body.append(box);
    upBtn.focus();
    api('/api/images' + (site ? '?site=' + encodeURIComponent(site) : '')).then(r => {
      if (!r.images.length) { grid.replaceChildren(h('p', { class: 'note' }, 'Aucune image dans images/ : envoyez-en une.')); return; }
      grid.replaceChildren(...r.images.map(im => h('button', { class: 'imgcell' + (im.path === current ? ' cur' : ''), role: 'option', 'aria-selected': im.path === current,
        title: im.path, onclick: () => done({ path: im.path, url: im.url }) },
        h('img', { src: im.thumb, alt: '', loading: 'lazy', decoding: 'async' }),
        h('span', { class: 'imgname' }, im.path.replace(/^images\//, '')),
        h('span', { class: 'imgmeta' }, `${im.w}×${im.h} · ${fmtSize(im.size)}`))));
    }).catch(e => { grid.replaceChildren(h('p', { class: 'note warn' }, 'Liste impossible : ' + e.message)); });
  });
}

const HREF_OK = /^(https?:\/\/|mailto:)/i;
function mdNode(n) {
  const kids = () => (n.c || []).map(mdNode);
  switch (n.t) {
    case 'p': return h('p', null, kids());
    case 'h': return h('h' + Math.min(6, Math.max(1, n.l || 1)), null, kids());
    case 'ul': return h('ul', null, kids());
    case 'ol': return h('ol', { start: n.s || 1 }, kids());
    case 'li': return h('li', null, kids());
    case 'bq': return h('blockquote', null, kids());
    case 'al': return h('div', { class: 'md-align-' + (['center', 'right', 'justify', 'left'].includes(n.x) ? n.x : 'left') }, kids()); // passage « ::: sens »
    case 'pre': return h('pre', null, h('code', null, n.x || ''));
    case 'hr': return h('hr');
    case 'br': return h('br');
    case 't': return document.createTextNode(n.x || '');
    case 'em': return h('em', null, kids());
    case 'strong': return h('strong', null, kids());
    case 'code': return h('code', null, n.x || '');
    case 'a':
      if (n.href && HREF_OK.test(n.href)) return h('a', { href: n.href, target: '_blank', rel: 'noopener noreferrer' }, kids());
      return h('span', { class: 'lnk', title: n.to ? 'Lien relatif : ' + n.to : '' }, kids());
    default: return null; // type inconnu : ignoré
  }
}

// Liste réordonnable (glisser ou flèches) : items [{ key, name }] ; onOrder(nouvel ordre des clés).
function orderList(items, onOrder) {
  let dragFrom = -1;
  return h('ol', { class: 'seclist' }, items.map((s, i) => {
    const move = d => { const k = items.map(x => x.key); [k[i], k[i + d]] = [k[i + d], k[i]]; onOrder(k); };
    return h('li', { class: 'secitem', draggable: true,
      ondragstart: ev => { dragFrom = i; ev.dataTransfer.effectAllowed = 'move'; ev.dataTransfer.setData('text/plain', s.key); },
      ondragover: ev => { if (dragFrom >= 0) { ev.preventDefault(); ev.currentTarget.classList.add('over'); } },
      ondragleave: ev => ev.currentTarget.classList.remove('over'),
      ondrop: ev => { ev.preventDefault(); const from = dragFrom; dragFrom = -1; ev.currentTarget.classList.remove('over'); if (from < 0 || from === i) return; const k = items.map(x => x.key); const [m] = k.splice(from, 1); k.splice(i, 0, m); onOrder(k); },
      ondragend: () => { dragFrom = -1; } },
      h('span', { class: 'grip', 'aria-hidden': 'true' }, '⠿'), h('span', { class: 'secname' }, s.name),
      h('button', { class: 'btn sm icon', title: 'Monter', 'aria-label': 'Monter ' + s.name, disabled: i === 0, onclick: () => move(-1) }, '↑'),
      h('button', { class: 'btn sm icon', title: 'Descendre', 'aria-label': 'Descendre ' + s.name, disabled: i === items.length - 1, onclick: () => move(1) }, '↓'));
  }));
}
PAGES['topo-infos'] = async function topoInfosPage(key) {
  const app = $('#app');
  app.className = '';
  let meta;
  try { meta = await api('/api/topo/meta'); } catch (e) {
    errorPage('Informations indisponibles', 'Impossible de charger les informations de ce topo : ' + e.message, null, { label: 'Topos', href: '/edit' });
    return;
  }

  // ----- état -----
  // F : tout ce que le formulaire édite (instantanés JSON = historique et détection des changements).
  let F, savedJSON = '', lastSnap = '', pendingBefore = null, snapTimer = 0, savedKey = '', savedF = null, sending = false, seq = 0;
  let undoStack = [], redoStack = [], mtime = '', introMTime = '0', introLoaded = '';
  let licOther = false;
  const lim = meta.limits;
  const el = {};          // éléments utiles
  const errEls = [];      // [{ key, node, inputs }]

  function formFrom(m) {
    return {
      title: m.title, subtitle: m.subtitle || '', date: m.date || '', lang: m.lang, grading: m.grading,
      license: m.license || '',
      cover: m.cover || '', coverURL: m.cover_url || '', coverDesign: m.cover_design || {},
      banner: m.banner || '', bannerURL: m.banner_url || '',
      panoImage: m.panorama ? m.panorama.image : '', panoURL: m.panorama ? m.panorama.url : '', panoCaption: m.panorama ? m.panorama.caption : '',
      panoAnnots: m.panorama ? m.panorama.annotations || [] : [],
      lat: m.location ? String(m.location.lat) : '', lon: m.location ? String(m.location.lon) : '',
      parking: geoText(m.parking), foot: geoText(m.foot),
      pdfPaper: m.pdf.paper, pdfOri: m.pdf.orientation,
      authors: m.authors.map(a => ({ orig: a.orig, role: a.role, names: a.names.join(', ') })),
      intro: m.intro.text,
    };
  }
  // Contenu de la page tel qu'envoyé à l'enregistrement (sans les dates de modification) : sert aussi à l'aperçu PDF du brouillon.
  function bodyFrom(f) {
    return {
      ...(meta.multi ? {} : { parking: geoBody(f.parking), foot: geoBody(f.foot) }), // à plusieurs sites : propres à chaque site
      title: f.title, subtitle: f.subtitle, date: f.date, lang: f.lang, grading: f.grading, license: f.license,
      cover: f.cover, cover_design: f.coverDesign || {}, banner: f.banner,
      panorama: f.panoImage ? { image: f.panoImage, caption: f.panoCaption, annotations: annotClean(f.panoAnnots) } : null,
      location: f.lat.trim() !== '' ? { lat: parseCoord(f.lat), lon: parseCoord(f.lon) } : null,
      authors: f.authors.map(a => ({ orig: a.orig, role: a.role, names: splitNames(a.names) })),
      pdf: { paper: f.pdfPaper, orientation: f.pdfOri },
    };
  }
  const splitNames = s => s.split(',').map(x => x.trim()).filter(Boolean);
  // clé de comparaison : tout ce qui s'écrit, introduction comprise (sans les positions des auteurs dans le fichier)
  const keyOf = f => JSON.stringify([bodyFrom(f), f.intro], (k, v) => (k === 'orig' ? undefined : v));
  // une autre écriture de topo.yaml depuis cette page (réglages de publication) : sa date devient la référence
  topoMTimeSink = d => { mtime = d; };
  function adopt(m) {
    meta = m; mtime = m.topo_mtime; introMTime = m.intro.mtime; introLoaded = m.intro.text;
    F = formFrom(m);
    savedJSON = lastSnap = JSON.stringify(F);
    pendingBefore = null; undoStack = []; redoStack = [];
    savedF = JSON.parse(savedJSON); savedKey = keyOf(savedF);
    licOther = F.license !== '' && !meta.licenses.includes(F.license);
    topo.topoMTime = m.topo_mtime;
    topo.title = m.title; // le fil d'Ariane suit le titre enregistré
    const cn = $('.crumbbar li.lv-topo .cname'); if (cn) cn.textContent = m.title;
  }
  adopt(meta);
  const grading0 = () => meta.grading; // système de cotation enregistré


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
    licOther = F.license !== '' && !meta.licenses.includes(F.license);
    buildBody(); validate(); refreshUI(); scheduleImpact(); schedulePreview(); scheduleLicense();
  }
  function undo() { commit(); if (!undoStack.length) return; redoStack.push(JSON.stringify(F)); restore(undoStack.pop()); }
  function redo() { commit(); if (!redoStack.length) return; undoStack.push(JSON.stringify(F)); restore(redoStack.pop()); }

  // ----- validation (miroir de model.SaveTopo ; le serveur reste l'autorité) -----
  const errs = {};
  function validDate(s) {
    if (s === '') return true;
    const m = /^(\d{4})-(\d{2})(?:-(\d{2}))?$/.exec(s);
    if (!m) return false;
    const y = +m[1], mo = +m[2];
    if (mo < 1 || mo > 12) return false;
    if (m[3] === undefined) return true;
    return +m[3] >= 1 && +m[3] <= new Date(y, mo, 0).getDate();
  }
  function validate() {
    for (const k of Object.keys(errs)) delete errs[k];
    if (F.title.trim() === '') errs.title = 'Le titre est obligatoire.';
    if (!validDate(F.date)) errs.date = 'Format AAAA-MM ou AAAA-MM-JJ (date existante).';
    const la = F.lat.trim(), lo = F.lon.trim();
    if (la !== '' || lo !== '') {
      const a = parseCoord(la), b = parseCoord(lo);
      if (la === '' || lo === '') errs.lat = 'Renseignez la latitude et la longitude, ou videz les deux.';
      else if (!(a >= -90 && a <= 90)) errs.lat = 'Latitude : un nombre entre −90 et 90.';
      else if (!(b >= -180 && b <= 180)) errs.lon = 'Longitude : un nombre entre −180 et 180.';
    }
    if (!meta.multi) for (const k of ['parking', 'foot']) { const e = geoErr(F[k]); if (e) errs[k] = e; }
    F.authors.forEach((a, i) => {
      if (a.role.trim() === '') errs['role' + i] = 'Rôle vide.';
      else if (splitNames(a.names).length === 0) errs['names' + i] = 'Au moins un nom.';
    });
    for (const e of errEls) {
      const msg = errs[e.key] || '';
      e.node.textContent = msg;
      e.node.hidden = !msg;
      for (const i of e.inputs) i.classList.toggle('bad', !!msg);
    }
  }
  // errSlot : emplacement du message d'erreur d'un champ (clé de errs)
  function errSlot(key, ...inputs) {
    const node = h('div', { class: 'fielderr', role: 'alert', hidden: true });
    errEls.push({ key, node, inputs });
    return node;
  }

  function textField(key, label, o) {
    o = o || {};
    const inp = h('input', { type: 'text', value: F[key], maxlength: o.max, placeholder: o.placeholder || '', autocomplete: 'off', spellcheck: o.spell !== false,
      oninput: () => { F[key] = inp.value; changed(); o.after && o.after(); } });
    return h('div', null, fld(label, inp), errSlot(key, inp), o.note ? h('p', { class: 'note' }, o.note) : null);
  }
  function selectField(key, label, options, after, confirmFn) {
    const sel = h('select', { onchange: async () => {
      const v = sel.value;
      if (confirmFn && !(await confirmFn(v))) { sel.value = F[key]; return; }
      F[key] = v; changed(true); after && after();
    } },
      options.map(([v, t]) => h('option', { value: v, selected: v === F[key] }, t)));
    return fld(label, sel);
  }
  // ----- système de cotation : essai à blanc -----
  let impact = null, impactSeq = 0, impactTimer = 0;
  function scheduleImpact() {
    clearTimeout(impactTimer);
    impactTimer = setTimeout(async () => {
      const seq = ++impactSeq;
      if (F.grading === grading0()) { impact = null; el.gradeWarn && el.gradeWarn.update(); return; }
      try {
        const r = await api('/api/topo/grading-impact?grading=' + encodeURIComponent(F.grading));
        if (seq === impactSeq) { impact = r; el.gradeWarn.update(); }
      } catch (e) { if (seq === impactSeq) { impact = { error: e.message }; el.gradeWarn.update(); } }
    }, 150);
  }
  function gradeWarning() {
    if (F.grading === grading0()) return [];
    const out = [h('p', { class: 'note warn' }, 'Changer de système réinterprète toutes les cotations des voies : elles ne sont pas converties, seule leur lecture change.')];
    if (!impact) out.push(h('p', { class: 'note' }, 'Vérification…'));
    else if (impact.error) out.push(h('p', { class: 'note warn' }, impact.error));
    else if (impact.unreadable === 0) out.push(h('p', { class: 'note ok' }, `Les ${impact.total} cotations existantes restent lisibles.`));
    else out.push(h('p', { class: 'note warn strong' }, `${impact.unreadable} cotation${impact.unreadable > 1 ? 's' : ''} sur ${impact.total} ne seraient plus lisibles (la page web et le PDF refuseraient de se construire tant qu'elles ne sont pas corrigées).`),
      h('ul', { class: 'exlist' }, impact.examples.map(x => h('li', null, x))));
    return out;
  }

  // ----- licence -----
  let licURL = '', licSeq = 0, licTimer = 0;
  function scheduleLicense() {
    clearTimeout(licTimer);
    licTimer = setTimeout(async () => {
      const seq = ++licSeq;
      let u = '';
      if (F.license.trim() !== '') { try { u = (await api('/api/license?l=' + encodeURIComponent(F.license))).url; } catch (e) { u = ''; } }
      if (seq === licSeq) { licURL = u; el.licInfo && el.licInfo.update(); }
    }, 200);
  }
  function licenseCard() {
    const mode = () => F.license === '' && !licOther ? 'none' : (meta.licenses.includes(F.license) && !licOther ? F.license : 'other');
    const sel = h('select', { 'aria-label': 'Licence', onchange: () => {
      if (sel.value === 'none') { F.license = ''; licOther = false; } else if (sel.value === 'other') { licOther = true; if (meta.licenses.includes(F.license)) F.license = ''; } else { F.license = sel.value; licOther = false; }
      changed(true); el.licBox.update(); scheduleLicense();
    } }, [h('option', { value: 'none' }, 'Aucune'), ...meta.licenses.map(l => h('option', { value: l }, l)), h('option', { value: 'other' }, 'Autre (texte libre)…')]);
    el.licBox = mount(() => {
      sel.value = mode();
      const txt = h('input', { type: 'text', value: F.license, maxlength: lim.license, placeholder: 'ex. Tous droits réservés', 'aria-label': 'Texte de la licence', autocomplete: 'off',
        oninput: () => { F.license = txt.value; changed(); scheduleLicense(); } });
      return [fld('Licence', sel), mode() === 'other' ? fld('Texte de la licence', txt) : null];
    });
    el.licInfo = mount(() => {
      if (F.license.trim() === '') return h('p', { class: 'note' }, 'Aucune licence affichée.');
      if (!licURL) return h('p', { class: 'note' }, 'Texte libre : affiché tel quel, sans lien.');
      return h('p', { class: 'note' }, 'Adresse utilisée dans la page web et le PDF : ', h('a', { href: licURL, target: '_blank', rel: 'noopener noreferrer' }, licURL));
    });
    return card('Licence', el.licBox, el.licInfo);
  }

  // ----- localisation -----
  function osmURL() {
    const a = parseCoord(F.lat), b = parseCoord(F.lon);
    if (errs.lat || errs.lon || !(a >= -90 && a <= 90) || !(b >= -180 && b <= 180)) return '';
    return `https://www.openstreetmap.org/?mlat=${a.toFixed(5)}&mlon=${b.toFixed(5)}#map=14/${a.toFixed(5)}/${b.toFixed(5)}`;
  }
  function locationCard() {
    const mk = (key, label, ph) => { const i = h('input', { type: 'text', inputMode: 'decimal', value: F[key], placeholder: ph, autocomplete: 'off', 'aria-label': label,
      oninput: () => { F[key] = i.value; changed(); el.osm.update(); } }); return i; };
    const lat = mk('lat', 'Latitude', 'ex. 47.10'), lon = mk('lon', 'Longitude', 'ex. 4.78');
    el.osm = mount(() => { const u = osmURL(); return u ? h('a', { class: 'btn sm', href: u, target: '_blank', rel: 'noopener noreferrer' }, 'Voir sur OpenStreetMap ↗') : h('span', { class: 'note' }, 'Renseignez les deux coordonnées pour voir le lieu.'); });
    return card('Lieu',
      h('div', { class: 'row2' }, fld('Latitude (°)', lat), fld('Longitude (°)', lon)),
      errSlot('lat', lat), errSlot('lon', lon),
      h('p', { class: 'note' }, 'Degrés décimaux (ex. 47.10). Videz les deux champs pour retirer le lieu.'),
      h('div', { class: 'geobtns' }, latLonMapButton(() => F, lat, lon, changed, () => el.osm.update()), el.osm));
  }
  // accès : parking de départ et pied de la falaise (un champ « latitude, longitude » chacun)
  function accessCard() {
    const mk = (key, label, note) => geoField({ get: () => F, key, label, changed, errSlot, note, near: () => knownPoints(F, key) });
    return card('Accès',
      mk('parking', 'Parking', 'Point de départ de l\'approche : « latitude, longitude », choisi sur la carte ou collé. Videz le champ pour le retirer.'),
      mk('foot', 'Pied de la falaise', 'Point d\'accès au pied de la falaise ; même format. Le PDF et la page web en tirent un itinéraire.'));
  }

  // ----- images (couverture, panorama) -----
  const GRADING_LABEL = { french: 'Française (6a, 7b+…)', uiaa: 'UIAA (V, VII+…)', yds: 'Américaine YDS (5.10a…)', font: 'Fontainebleau (6A, 7B+…)' };
  function imageRow(kind, pathKey, urlKey, label) {
    return mount(() => {
      const has = F[pathKey] !== '';
      return h('div', { class: 'imgrow' },
        h('div', { class: 'imgprev' }, has && F[urlKey] ? h('img', { src: thumb(F[urlKey]), alt: label }) : h('span', { class: 'note' }, 'aucune')),
        h('div', { class: 'imginfo' },
          h('strong', null, label),
          h('div', { class: 'imgbtns' },
            h('button', { class: 'btn sm', onclick: async () => {
              const r = await pickImage(kind, F[pathKey]);
              if (r === null) return;
              if (r === 'none') { F[pathKey] = ''; F[urlKey] = ''; if (kind === 'panorama') { F.panoCaption = ''; F.panoAnnots = []; } } else { F[pathKey] = r.path; F[urlKey] = r.url; }
              changed(true); el.images.update();
            } }, has ? 'Changer…' : 'Choisir…'),
            has && kind === 'panorama' && F[urlKey] ? annotPanoramaButton(F[urlKey], F.panoAnnots, l => { F.panoAnnots = l; changed(true); el.images.update(); }) : null,
            has ? h('button', { class: 'btn sm danger', onclick: () => { F[pathKey] = ''; F[urlKey] = ''; if (kind === 'panorama') { F.panoCaption = ''; F.panoAnnots = []; } changed(true); el.images.update(); } }, 'Aucune') : null)));
    });
  }
  // Plusieurs sites (ou bibliothèque) : la position et le panorama d'un site se règlent sur sa page ; le panorama d'ici est celui du topo entier.
  function sitesNoteCard() {
    return card('Lieu',
      h('p', { class: 'note' }, (topo.inLibrary ? 'Les sites sont partagés entre topos : ' : 'Ce topo a plusieurs sites : ') + 'la position (latitude, longitude), le panorama, la description et l\'accès de chaque site se règlent sur sa page' + (topo.inLibrary ? ' (le changement vaut dans tous les topos qui utilisent le site).' : '.')),
      h('ul', { class: 'sitelinks' }, topo.sites.map(st => h('li', null, h('a', { href: siteURL(st.slug), onclick: ev => { if (!guard(siteURL(st.slug))) ev.preventDefault(); } }, st.name)))));
  }
  function imagesCard() {
    el.images = mount(() => {
      // Couverture du PDF : une image (rien n'est écrit dessus) et/ou des textes composés (coverEditor) ; sans
      // rien, la couverture générée (titre, sous-titre, auteurs et date sur une mosaïque de photos du topo).
      const cap = h('input', { type: 'text', value: F.panoCaption, maxlength: lim.caption, disabled: F.panoImage === '', placeholder: 'Légende du panorama', autocomplete: 'off', 'aria-label': 'Légende du panorama',
        oninput: () => { F.panoCaption = cap.value; changed(); } });
      const d = F.coverDesign || {};
      const composed = F.cover !== '' || (d.texts || []).length > 0 || !!d.color;
      const compose = async () => {
        const r = await coverEditor({ title: 'Couverture du topo', image: F.cover ? { path: F.cover, url: coverImgURL(F.coverURL, 1600) } : null,
          aspect: meta.cover_aspect, design: F.coverDesign, defaultText: F.title });
        if (r === null) return;
        F.coverDesign = r.design;
        if (!r.image) { F.cover = ''; F.coverURL = ''; } else if (r.image.path !== F.cover) { F.cover = r.image.path; F.coverURL = r.image.url; }
        changed(true); el.images.update();
      };
      return [
        h('div', { class: 'imgrow covrow' },
          h('button', { class: 'cvprevbtn', title: 'Composer la couverture', 'aria-label': 'Composer la couverture', onclick: compose },
            coverThumb({ design: d, image: coverImgURL(F.coverURL, 480), aspect: meta.cover_aspect,
              generated: h('span', { class: 'note' }, 'générée') })),
          h('div', { class: 'imginfo' },
            h('strong', null, 'Couverture du PDF'),
            h('div', { class: 'imgbtns' },
              h('button', { class: 'btn sm primary', onclick: compose }, 'Composer…'),
              h('button', { class: 'btn sm', onclick: async () => {
                const r = await pickImage('cover', F.cover);
                if (r === null) return;
                if (r === 'none') { F.cover = ''; F.coverURL = ''; } else { F.cover = r.path; F.coverURL = r.url; }
                changed(true); el.images.update();
              } }, F.cover ? 'Changer l\'image…' : 'Image…'),
              F.cover ? h('button', { class: 'btn sm danger', onclick: () => { F.cover = ''; F.coverURL = ''; changed(true); el.images.update(); } }, 'Sans image') : null,
              composed && !F.cover ? h('button', { class: 'btn sm', onclick: () => { F.coverDesign = {}; changed(true); el.images.update(); } }, 'Couverture générée') : null),
            h('p', { class: 'note' }, F.cover ? 'L\'image est imprimée telle quelle, rien n\'y est écrit : ajoutez vos textes avec « Composer… ».'
              : composed ? 'Couverture composée sur un aplat de couleur.'
              : 'Générée : titre, sous-titre, auteurs et date sur une mosaïque de vos photos. « Composer… » pour la faire vous-même.'))),
        h('hr'),
        imageRow('banner', 'banner', 'bannerURL', 'Bannière du site web'),
        h('p', { class: 'note' }, F.banner ? 'Grande image en tête de l\'accueil du site web, titre et chiffres clés par-dessus.'
          : 'Aucune : l\'accueil du site web montre ' + (F.cover ? 'l\'image de couverture.' : 'une mosaïque des photos des sites (ou le panorama).')),
        h('hr'),
        imageRow('panorama', 'panoImage', 'panoURL', meta.multi ? 'Panorama du topo' : 'Panorama'),
        fld('Légende', cap),
        meta.multi ? h('p', { class: 'note' }, 'Vue générale du topo entier. Chaque site a son propre panorama, sur sa page.') : null,
      ];
    });
    return card('Images', el.images);
  }

  // ----- crédits -----
  function creditsCard() {
    el.credits = mount(() => {
      const rows = F.authors.map((a, i) => {
        const role = h('input', { type: 'text', value: a.role, maxlength: lim.credit_text, placeholder: 'Rôle (ex. Photos)', 'aria-label': 'Rôle ' + (i + 1), autocomplete: 'off',
          oninput: () => { a.role = role.value; changed(); } });
        const names = h('input', { type: 'text', value: a.names, placeholder: 'Noms, séparés par des virgules', 'aria-label': 'Noms du rôle ' + (i + 1), autocomplete: 'off',
          oninput: () => { a.names = names.value; changed(); chips.update(); } });
        const chips = mount(() => h('div', { class: 'chips' }, splitNames(a.names).map(n => h('span', { class: 'chip' }, n))));
        const move = d => { const j = i + d; [F.authors[i], F.authors[j]] = [F.authors[j], F.authors[i]]; changed(true); el.credits.update(); };
        return h('div', { class: 'credit' },
          h('div', { class: 'creditrow' }, role,
            h('button', { class: 'btn sm icon', title: 'Monter', 'aria-label': 'Monter le rôle ' + (i + 1), disabled: i === 0, onclick: () => move(-1) }, '↑'),
            h('button', { class: 'btn sm icon', title: 'Descendre', 'aria-label': 'Descendre le rôle ' + (i + 1), disabled: i === F.authors.length - 1, onclick: () => move(1) }, '↓'),
            h('button', { class: 'btn sm icon danger', title: 'Retirer ce rôle', 'aria-label': 'Retirer le rôle ' + (i + 1), onclick: () => { F.authors.splice(i, 1); changed(true); el.credits.update(); } }, '✕')),
          errSlot('role' + i, role), names, errSlot('names' + i, names), chips);
      });
      return [
        ...rows,
        h('button', { class: 'btn sm', disabled: F.authors.length >= lim.credits, onclick: () => { F.authors.push({ orig: -1, role: '', names: '' }); changed(true); el.credits.update(); validate(); } }, '+ Ajouter un rôle'),
      ];
    });
    const ops = meta.openers.length
      ? h('div', { class: 'chips' }, meta.openers.map(o => h('span', { class: 'chip', title: o.count + ' voie' + (o.count > 1 ? 's' : '') }, o.name, h('b', null, ' ' + o.count))))
      : h('p', { class: 'note' }, 'Aucun ouvreur renseigné sur les voies.');
    return card('Crédits',
      h('p', { class: 'note' }, 'Chaque rôle apparaît sur la page de crédits du PDF et du site, dans cet ordre.'),
      el.credits,
      h('h3', null, 'Ouvreurs des voies (information)'),
      h('p', { class: 'note' }, 'Calculés à partir des voies de tous les secteurs, comme la page web et le PDF le font ; à modifier dans l\'éditeur de secteur.'),
      ops);
  }

  // ----- introduction : une page comme les autres (onglet Pages du topo) ; ici, son début et le lien -----
  function schedulePreview() { /* l'introduction s'écrit dans l'onglet Pages */ }
  function introCard() {
    const words = (F.intro.match(/[\p{L}\p{N}]+/gu) || []).length;
    const start = F.intro.trim().split('\n').filter(l => l.trim()).slice(0, 3).join(' ').replace(/[*_#>`]/g, '');
    return h('section', { class: 'tcard intro' }, h('h2', null, 'Introduction'),
      h('p', { class: 'note' }, 'Texte affiché au début du topo, sur la page web et dans le PDF. Elle s\'écrit dans l\'onglet Pages, comme les pages des sites.'),
      F.intro.trim() ? h('blockquote', { class: 'introsum' }, start.length > 280 ? start.slice(0, 280) + '…' : start) : h('p', { class: 'note' }, 'Pas encore d\'introduction.'),
      h('p', null, h('a', { class: 'btn accent', id: 'open-intro', href: topoURL(key, '_pages/intro') }, F.intro.trim() ? 'Écrire l\'introduction →' : 'Écrire une introduction →'),
        F.intro.trim() ? h('span', { class: 'note' }, ' ' + words + (words > 1 ? ' mots' : ' mot')) : null));
  }

  // ----- construction -----
  function buildBody() {
    errEls.length = 0;
    el.gradeWarn = mount(gradeWarning);
    const grading = selectField('grading', 'Système de cotation', meta.gradings.map(g => [g, GRADING_LABEL[g] || g]), () => { scheduleImpact(); el.gradeWarn.update(); }, confirmGrading);
    const left = h('div', { class: 'tcol' },
      card('Identité',
        textField('title', 'Titre', { max: lim.title }),
        textField('subtitle', 'Sous-titre', { max: lim.subtitle }),
        h('div', { class: 'row2' },
          textField('date', 'Date de parution', { placeholder: 'AAAA-MM', max: 10, spell: false }),
          selectField('lang', 'Langue', meta.langs.map(l => [l, l === 'fr' ? 'Français' : 'English']))),
        grading, el.gradeWarn),
      moreFold('Couverture, crédits, licence, PDF…', 'topo.more', 'Couverture, panorama, lieu, format du PDF, licence et crédits.',
        imagesCard(),
        meta.multi ? sitesNoteCard() : locationCard(),
        meta.multi ? null : accessCard(),
        card('PDF',
          h('div', { class: 'row2' },
            selectField('pdfPaper', 'Papier', meta.papers.map(p => [p, p.toUpperCase()])),
            selectField('pdfOri', 'Orientation', meta.orientations.map(o => [o, o === 'landscape' ? 'Paysage' : 'Portrait'])))),
        licenseCard(),
        creditsCard()));
    el.body.replaceChildren(left, introCard());
    scheduleLicense(); schedulePreview();
  }

  // Changer de système de cotation relit toutes les cotations : on le confirme tout de suite, avant que rien ne s'enregistre
  async function confirmGrading(v) {
    if (v === grading0()) return true;
    let im;
    try { im = await api('/api/topo/grading-impact?grading=' + encodeURIComponent(v)); } catch (e) { toast(e.message, 'err'); return false; }
    return !!await dialog({
      title: 'Changer le système de cotation ?', confirm: 'Changer', danger: im.unreadable > 0,
      body: [h('p', null, `Toutes les cotations seront relues comme « ${v} » (sans conversion).`),
        h('p', { class: im.unreadable ? 'note warn strong' : 'note' }, im.unreadable ? `${im.unreadable} cotation(s) sur ${im.total} ne seront plus lisibles : la page web et le PDF ne se construiront plus tant qu'elles ne sont pas corrigées.` : `Les ${im.total} cotations existantes restent lisibles.`)],
    });
  }

  // ----- enregistrement automatique (voir autosave.js) -----
  // Les champs invalides gardent leur dernière valeur enregistrée : le reste de la page s'enregistre quand même.
  function snapshot() {
    const f = { ...F }, problems = Object.values(errs);
    if (errs.title) f.title = savedF.title;
    if (errs.date) f.date = savedF.date;
    if (errs.lat || errs.lon) { f.lat = savedF.lat; f.lon = savedF.lon; }
    if (errs.parking) f.parking = savedF.parking;
    if (errs.foot) f.foot = savedF.foot;
    if (Object.keys(errs).some(k => /^(role|names)\d+$/.test(k))) f.authors = savedF.authors;
    /** @type {any} */
    const body = bodyFrom(f);
    if (f.intro !== introLoaded) body.intro = { text: f.intro, mtime: introMTime };
    return { key: keyOf(f), body, problems, f };
  }
  async function send(snap, o) {
    sending = true; seq++;
    try {
      const m = await api('/api/topo', { method: 'POST', headers: { 'Content-Type': 'application/json' }, keepalive: !!(o && o.keepalive), body: JSON.stringify({ topo_mtime: mtime, intro_mtime: introMTime, ...snap.body }) });
      mtime = m.topo_mtime; introMTime = m.intro.mtime; introLoaded = snap.f.intro;
      meta = { ...meta, grading: snap.f.grading, title: m.title, topo_mtime: m.topo_mtime };
      topo.topoMTime = m.topo_mtime; topo.title = m.title; // le fil d'Ariane suit le titre enregistré
      const cn = $('.crumbbar li.lv-topo .cname'); if (cn) cn.textContent = m.title;
      savedKey = snap.key; savedF = snap.f; savedJSON = JSON.stringify(snap.f);
      setBanner('');
      refreshTopo().then(() => { topo.topoMTime = mtime; }).catch(() => {}); // dates et noms des sites (la page Topo peut écrire site.yaml ou le titre du site implicite)
      scheduleImpact(); checkBuild();
    } finally { sending = false; seq++; }
  }
  const AS = Autosave.create({
    snapshot, saved: () => savedKey, send,
    onState: i => { if (el.status) { setStatus(el.status, i.state, i.text); setTitle(i.state !== 'ok', 'Informations', topo.title, 'Topos'); } },
    onConflict: () => conflict(),
  });

  // ----- en-tête et état -----
  function refreshUI() {
    PV.notify();
    el.undo.disabled = !(undoStack.length || (pendingBefore !== null && pendingBefore !== JSON.stringify(F)));
    el.redo.disabled = !redoStack.length;
    AS.touch();
  }
  function setBanner(msg) {
    el.banner.replaceChildren(...(msg ? [h('div', { class: 'banner' }, msg)] : []));
  }
  // Fichier modifié ailleurs : plus aucun enregistrement tant que l'utilisateur n'a pas choisi (ni écrasement, ni boucle)
  function conflict() {
    el.banner.replaceChildren(Autosave.conflictBar('topo', reloadFromDisk, keepMine));
    refreshUI();
  }
  async function reloadFromDisk() {
    if (AS.hasUnsaved() && !await dialog({ title: 'Recharger depuis le disque ?', confirm: 'Abandonner mes modifications', danger: true,
      body: [h('p', null, 'Vos modifications de ce topo qui ne sont pas enregistrées seront perdues : c\'est la version qui est sur le disque qui sera affichée.')] })) return;
    try {
      const m = await api('/api/topo/meta');
      await refreshTopo();
      adopt(m);
      setBanner(''); AS.clearConflict(); buildBody(); validate(); refreshUI(); toast('Topo rechargé');
    } catch (e) { toast('Rechargement impossible : ' + e.message, 'err'); }
  }
  async function keepMine() {
    let m;
    try { m = await api('/api/topo/meta'); } catch (e) { return toast('Lecture du disque impossible : ' + e.message, 'err'); }
    const d = formFrom(m);
    const lines = Autosave.diffFields(d, F, { title: 'Titre', subtitle: 'Sous-titre', date: 'Date', lang: 'Langue', grading: 'Système de cotation', license: 'Licence', cover: 'Couverture', coverDesign: 'Couverture composée',
      panoImage: 'Panorama', panoCaption: 'Légende du panorama', banner: 'Bannière du site web', lat: 'Latitude', lon: 'Longitude', parking: 'Parking', foot: 'Pied de la falaise', pdfPaper: 'Papier', pdfOri: 'Orientation du PDF', authors: 'Auteurs', intro: 'Introduction' });
    if (!await Autosave.keepDialog(lines)) return;
    mtime = m.topo_mtime; introMTime = m.intro.mtime; introLoaded = m.intro.text; savedKey = '';
    // les auteurs sont reconnus par leur position dans le fichier : on ne garde que celle qui désigne le même auteur
    for (const a of F.authors) { const da = m.authors.find(x => x.orig === a.orig); if (!da || da.role !== (savedF.authors.find(x => x.orig === a.orig) || {}).role) a.orig = -1; }
    setBanner(''); AS.clearConflict(); toast('Votre version remplace celle du disque');
  }
  // modification externe : surveillance légère de la date du fichier (sans jamais confondre avec nos propres enregistrements)
  async function pollExternal() {
    if (document.hidden || sending || AS.inConflict()) return;
    const s0 = seq;
    try {
      const m = await api('/api/topo/meta');
      if (sending || seq !== s0 || AS.inConflict()) return;
      if (m.topo_mtime !== mtime || m.intro.mtime !== introMTime) AS.setConflict('Le topo a été modifié en dehors de cet écran.');
    } catch (e) { /* serveur arrêté ou fichier en cours d'écriture */ }
  }
  setInterval(pollExternal, 4000);
  window.addEventListener('focus', pollExternal);

  const draftBody = () => bodyFrom(F);
  function pvDraft() {
    if (Object.keys(errs).length) return null;
    /** @type {any} */
    const t = draftBody();
    if (F.intro !== introLoaded) t.intro = { text: F.intro };
    return { topo: t };
  }

  // Le site se reconstruit tout seul après l'écriture (surveillance des fichiers) : on signale un échec.
  async function checkBuild() {
    await new Promise(r => setTimeout(r, 1800));
    try { const t = await api('/api/topo'); if (t.buildError) setBanner(buildMessage(t.buildError).text); } catch (e) { /* ignoré */ }
  }

  // ----- navigation et clavier -----
  const leave = Autosave.guardFor(AS, 'de ce topo');
  const guard = href => { commit(); return leave(href); };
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
  el.body = h('div', { class: 'topobody' });
  app.replaceChildren(h('div', { class: 'shell' },
    appHeader({ active: 'topos', guard, status: el.status, undo: el.undo, redo: el.redo, pv: PV.attach({ scope: () => 'front', draft: pvDraft }),
      crumbs: [{ label: 'Topos', href: '/edit' }, { label: topo.title, href: topoURL(key), level: 'topo' }, { label: 'Informations' }], tabs: topoTabs(key, 'infos'), tabsLabel: 'Sections du topo' }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pagewrap' },
      el.banner,
      topo.buildError ? buildBanner(topo.buildError) : null,
      el.body))));
  buildBody(); validate(); refreshUI();
  setTitle(false, 'Informations', topo.title, 'Topos');
};
