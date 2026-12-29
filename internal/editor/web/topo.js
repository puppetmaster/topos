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
const GEO_FORMAT = tr('Format attendu : latitude, longitude (ex. 47.0987, 4.7763).');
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
  if (!(lat >= -90 && lat <= 90)) return { err: tr('Latitude : un nombre entre −90 et 90 (la latitude se donne en premier).') };
  if (!(lon >= -180 && lon <= 180)) return { err: tr('Longitude : un nombre entre −180 et 180.') };
  return { lat, lon };
}
const geoText = l => l ? l.lat + ', ' + l.lon : '';
const geoErr = s => { const g = parseGeo(s); return g && g.err ? g.err : ''; };
const geoBody = s => { const g = parseGeo(s); return g && !g.err ? { lat: g.lat, lon: g.lon } : null; };
// Sentier d'approche : points d'un fichier GPX (traces, à défaut itinéraires) ; TRAIL_MAX : model.MaxTrailPoints
const TRAIL_MAX = 500;
function gpxPoints(text) {
  const doc = new DOMParser().parseFromString(text, 'text/xml');
  if (doc.getElementsByTagName('parsererror').length) throw new Error(tr('ce fichier n\'est pas un GPX lisible'));
  let list = [...doc.getElementsByTagNameNS('*', 'trkpt')];
  if (!list.length) list = [...doc.getElementsByTagNameNS('*', 'rtept')];
  return list.map(p => [parseFloat(p.getAttribute('lat')), parseFloat(p.getAttribute('lon'))])
    .filter(([a, b]) => a >= -90 && a <= 90 && b >= -180 && b <= 180);
}
const fmtDist = m => m < 995 ? Math.round(m / 10) * 10 + ' m' : (m / 1000).toLocaleString(document.documentElement.lang || 'fr', { maximumFractionDigits: 1, minimumFractionDigits: 1 }) + ' km';
const osmLinkURL = (a, b) => `https://www.openstreetmap.org/?mlat=${a.toFixed(5)}&mlon=${b.toFixed(5)}#map=16/${a.toFixed(5)}/${b.toFixed(5)}`;
// Champ de point géographique : get() renvoie le formulaire courant (il est remplacé par l'annulation), key sa clé,
// changed et errSlot viennent de la page ; le message d'erreur s'affiche via validate() (errs[key]).
function geoField(o) {
  const inp = h('input', { type: 'text', inputMode: 'decimal', value: o.get()[o.key], placeholder: o.placeholder || 'ex. 47.0987, 4.7763', autocomplete: 'off', spellcheck: false,
    'aria-label': o.label, disabled: !!o.disabled });
  const link = mount(() => {
    const g = parseGeo(o.get()[o.key]);
    if (!g) return h('span', { class: 'note' }, tr('Collez « latitude, longitude » depuis une carte pour vérifier le lieu.'));
    if (g.err) return null;
    return h('a', { class: 'btn sm', href: osmLinkURL(g.lat, g.lon), target: '_blank', rel: 'noopener noreferrer' }, tr('Voir sur OpenStreetMap ↗'));
  });
  inp.addEventListener('input', () => { o.get()[o.key] = inp.value; o.changed(); link.update(); });
  const pickBtn = mapButton({ id: 'map-' + o.key, title: o.label + tr(' : choisir sur la carte'), disabled: o.disabled,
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
  if (skip !== 'location' && a >= -90 && a <= 90 && b >= -180 && b <= 180) out.push({ lat: a, lon: b, label: tr('Position du site') });
  for (const [k, label] of [['parking', tr('Parking')], ['foot', tr('Pied de la falaise')]]) {
    const g = k !== skip ? parseGeo(F[k]) : null;
    if (g && !g.err) out.push({ lat: g.lat, lon: g.lon, label });
  }
  return out;
}
// Bouton de carte des champs Latitude / Longitude séparés (position du site ou du topo hérité).
function latLonMapButton(getF, latInp, lonInp, changed, after, disabled) {
  return mapButton({ id: 'map-location', title: tr('Position : choisir sur la carte'), disabled,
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
    const grid = h('div', { class: 'imggrid', role: 'listbox', 'aria-label': tr('Images disponibles') }, h('p', { class: 'note' }, tr('Chargement…')));
    const msg = h('p', { class: 'note', 'aria-live': 'polite' });
    const file = h('input', { type: 'file', accept: 'image/jpeg,image/png,image/webp,image/gif', hidden: true, onchange: upload });
    const upBtn = h('button', { class: 'btn primary', onclick: () => file.click() }, tr('Envoyer une image…'));
    const box = h('div', { class: 'modal dlg', onclick: ev => { if (ev.target === box) done(null); } },
      h('div', { class: 'box wide', role: 'dialog', 'aria-modal': 'true', 'aria-label': kind === 'page' ? tr('Choisir une image') : kind === 'cover' ? tr('Choisir la couverture') : kind === 'thumb' ? tr('Choisir la vignette') : kind === 'banner' ? tr('Choisir la bannière') : tr('Choisir le panorama') },
        h('h2', null, kind === 'page' ? tr('Image de la page') : kind === 'cover' ? tr('Image de couverture') : kind === 'thumb' ? tr('Vignette du site') : kind === 'banner' ? tr('Bannière du site web') : tr('Image de panorama')),
        h('p', { class: 'note' }, (site ? tr('Images du site et du dossier images/ du topo. Un envoi les ajoute à celles du site') : tr('Images du dossier images/. Un envoi les y ajoute')) + tr(' (JPEG, PNG, WebP ou GIF ; plafonds de taille habituels).')),
        grid, msg,
        h('p', { class: 'dlgactions' }, upBtn, file, h('button', { class: 'btn', onclick: () => done('none') }, tr('Aucune image')), h('button', { class: 'btn', onclick: () => done(null) }, tr('Annuler')))));
    function onkey(ev) { if (ev.key === 'Escape') { ev.preventDefault(); ev.stopPropagation(); done(null); } }
    function done(v) { document.removeEventListener('keydown', onkey, true); box.remove(); if (prev && prev.focus) prev.focus(); resolve(v); }
    async function upload() {
      const f = file.files[0];
      if (!f) return;
      const fd = new FormData();
      fd.append('kind', kind); fd.append('file', f);
      upBtn.disabled = true; msg.textContent = tr('Envoi…');
      try {
        const r = await api(site ? '/api/site/' + encodeURIComponent(site) + '/upload' : '/api/topo/upload', { method: 'POST', body: fd });
        done({ path: r.path, url: r.url, w: r.w, h: r.h });
      } catch (e) { msg.textContent = tr('Envoi impossible : ') + e.message; msg.classList.add('warn'); upBtn.disabled = false; }
    }
    document.addEventListener('keydown', onkey, true);
    document.body.append(box);
    upBtn.focus();
    api('/api/images' + (site ? '?site=' + encodeURIComponent(site) : '')).then(r => {
      if (!r.images.length) { grid.replaceChildren(h('p', { class: 'note' }, tr('Aucune image dans images/ : envoyez-en une.'))); return; }
      grid.replaceChildren(...r.images.map(im => h('button', { class: 'imgcell' + (im.path === current ? ' cur' : ''), role: 'option', 'aria-selected': im.path === current,
        title: im.path, onclick: () => done({ path: im.path, url: im.url, w: im.w, h: im.h }) },
        h('img', { src: im.thumb, alt: '', loading: 'lazy', decoding: 'async' }),
        h('span', { class: 'imgname' }, im.path.replace(/^images\//, '')),
        h('span', { class: 'imgmeta' }, `${im.w}×${im.h} · ${fmtSize(im.size)}`))));
    }).catch(e => { grid.replaceChildren(h('p', { class: 'note warn' }, tr('Liste impossible : ') + e.message)); });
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
      return h('span', { class: 'lnk', title: n.to ? tr('Lien relatif : ') + n.to : '' }, kids());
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
      h('button', { class: 'btn sm icon', title: tr('Monter'), 'aria-label': tr('Monter ') + s.name, disabled: i === 0, onclick: () => move(-1) }, '↑'),
      h('button', { class: 'btn sm icon', title: tr('Descendre'), 'aria-label': tr('Descendre ') + s.name, disabled: i === items.length - 1, onclick: () => move(1) }, '↓'));
  }));
}
PAGES['topo-infos'] = async function topoInfosPage(key) {
  const app = $('#app');
  app.className = '';
  let meta;
  try { meta = await api('/api/topo/meta'); } catch (e) {
    errorPage(tr('Informations indisponibles'), tr('Impossible de charger les informations de ce topo : ') + e.message, null, { label: tr('Topos'), href: '/edit' });
    return;
  }

  // ----- état -----
  // F : tout ce que le formulaire édite (instantanés JSON = historique et détection des changements).
  let F, savedJSON = '', savedKey = '', savedF = null, sending = false, seq = 0;
  let mtime = '', introMTime = '0', introLoaded = '';
  let licOther = false;
  const lim = meta.limits;
  const el = {};          // éléments utiles
  const FE = Autosave.fieldErrors(), errSlot = FE.slot; // messages d'erreur des champs (clés de errs)
  const hist = Autosave.history({ get: () => JSON.stringify(F), restore, onCommit: () => refreshUI() });

  function formFrom(m) {
    return {
      title: m.title, subtitle: m.subtitle || '', date: m.date || '', lang: m.lang, langs: m.publish_langs || [], grading: m.grading,
      license: m.license || '', url: m.url || '', report: m.report || '', weather: !!m.weather,
      cover: m.cover || '', coverURL: m.cover_url || '', coverDesign: m.cover_design || {},
      banner: m.banner || '', bannerURL: m.banner_url || '',
      panoImage: m.panorama ? m.panorama.image : '', panoURL: m.panorama ? m.panorama.url : '', panoCaption: m.panorama ? m.panorama.caption : '',
      panoAnnots: m.panorama ? m.panorama.annotations || [] : [],
      lat: m.location ? String(m.location.lat) : '', lon: m.location ? String(m.location.lon) : '',
      parking: geoText(m.parking), foot: geoText(m.foot),
      pdfPaper: m.pdf.paper, pdfOri: m.pdf.orientation, pdfBooklet: !!m.pdf.booklet,
      authors: m.authors.map(a => ({ orig: a.orig, role: a.role, names: a.names.join(', ') })),
      intro: m.intro.text,
    };
  }
  // Contenu de la page tel qu'envoyé à l'enregistrement (sans les dates de modification) : sert aussi à l'aperçu PDF du brouillon.
  function bodyFrom(f) {
    return {
      ...(meta.multi ? {} : { parking: geoBody(f.parking), foot: geoBody(f.foot) }), // à plusieurs sites : propres à chaque site
      title: f.title, subtitle: f.subtitle, date: f.date, lang: f.lang, langs: f.langs, grading: f.grading, license: f.license, url: f.url.trim(), report: f.report.trim(), weather: !!f.weather,
      cover: f.cover, cover_design: f.coverDesign || {}, banner: f.banner,
      panorama: f.panoImage ? { image: f.panoImage, caption: f.panoCaption, annotations: annotClean(f.panoAnnots) } : null,
      location: f.lat.trim() !== '' ? { lat: parseCoord(f.lat), lon: parseCoord(f.lon) } : null,
      authors: f.authors.map(a => ({ orig: a.orig, role: a.role, names: splitNames(a.names) })),
      pdf: { paper: f.pdfPaper, orientation: f.pdfOri, booklet: !!f.pdfBooklet },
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
    savedJSON = JSON.stringify(F); hist.reset(savedJSON);
    savedF = JSON.parse(savedJSON); savedKey = keyOf(savedF);
    licOther = F.license !== '' && !meta.licenses.includes(F.license);
    topo.topoMTime = m.topo_mtime;
    topo.title = m.title; // le fil d'Ariane suit le titre enregistré
    const cn = $('.crumbbar li.lv-topo .cname'); if (cn) cn.textContent = m.title;
  }
  adopt(meta);
  const grading0 = () => meta.grading; // système de cotation enregistré


  // ----- historique (instantanés ; une séance de saisie = un point) -----
  function commit() { hist.commit(); }
  function changed(now) {
    hist.changed(now);
    validate(); refreshUI();
  }
  function restore(snap) {
    F = JSON.parse(snap);
    licOther = F.license !== '' && !meta.licenses.includes(F.license);
    buildBody(); validate(); refreshUI(); scheduleImpact(); schedulePreview(); scheduleLicense();
  }
  const undo = () => hist.undo(), redo = () => hist.redo();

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
    if (F.title.trim() === '') errs.title = tr('Le titre est obligatoire.');
    if (F.report.trim() !== '' && !/^([\w.+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}|https?:\/\/[^\s/?#@]+\S*)$/.test(F.report.trim())) errs.report = tr('Adresse e-mail ou adresse complète (https://…) attendue.');
    if (F.url.trim() !== '' && !/^https?:\/\/[^\s/?#@]+[^\s?#]*$/.test(F.url.trim())) errs.url = tr('Adresse complète attendue (https://…), sans « ? » ni « # ».');
    if (!validDate(F.date)) errs.date = tr('Format AAAA-MM ou AAAA-MM-JJ (date existante).');
    const la = F.lat.trim(), lo = F.lon.trim();
    if (la !== '' || lo !== '') {
      const a = parseCoord(la), b = parseCoord(lo);
      if (la === '' || lo === '') errs.lat = tr('Renseignez la latitude et la longitude, ou videz les deux.');
      else if (!(a >= -90 && a <= 90)) errs.lat = tr('Latitude : un nombre entre −90 et 90.');
      else if (!(b >= -180 && b <= 180)) errs.lon = tr('Longitude : un nombre entre −180 et 180.');
    }
    if (!meta.multi) for (const k of ['parking', 'foot']) { const e = geoErr(F[k]); if (e) errs[k] = e; }
    F.authors.forEach((a, i) => {
      if (a.role.trim() === '') errs['role' + i] = tr('Rôle vide.');
      else if (splitNames(a.names).length === 0) errs['names' + i] = tr('Au moins un nom.');
    });
    FE.paint(errs);
  }

  function textField(key, label, o) {
    o = o || {};
    const inp = h('input', { type: 'text', value: F[key], maxlength: o.max, placeholder: o.placeholder || '', autocomplete: 'off', spellcheck: o.spell !== false,
      oninput: () => { F[key] = inp.value; changed(); o.after && o.after(); } });
    return h('div', null, fld(label, inp), errSlot(key, inp), o.note ? h('p', { class: 'note' }, o.note) : null);
  }
  // adjust : ajuste d'autres champs dans la même étape d'annulation ; after : après l'enregistrement de l'étape
  function selectField(key, label, options, after, confirmFn, adjust) {
    const sel = h('select', { onchange: async () => {
      const v = sel.value;
      if (confirmFn && !(await confirmFn(v))) { sel.value = F[key]; return; }
      F[key] = v; if (adjust) adjust(); changed(true); after && after();
    } },
      options.map(([v, t]) => h('option', { value: v, selected: v === F[key] }, t)));
    return fld(label, sel);
  }
  // Langues publiées en plus de la langue principale : un site et un PDF par langue ; les textes se traduisent dans
  // l'onglet Traductions.
  function langsField() {
    const others = meta.langs.filter(l => l !== F.lang);
    if (!others.length) return null;
    const box = l => h('label', { class: 'chk' }, h('input', { type: 'checkbox', checked: F.langs.includes(l), onchange: e => {
      F.langs = e.target.checked ? [...F.langs, l] : F.langs.filter(x => x !== l);
      changed(true); buildBody();
    } }), ' ' + langName(l));
    return h('div', { class: 'fld', id: 'fld-langs' }, h('span', { class: 'lbl' }, tr('Publier aussi en')),
      h('div', { class: 'chks' }, others.map(box)),
      h('p', { class: 'note' }, F.langs.length
        ? [tr('Un site et un PDF dans chaque langue. Les textes se traduisent dans '), h('a', { href: topoURL(key, '_traductions') }, tr('Traductions')), '.']
        : tr('Le topo reste dans sa seule langue.')));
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
    const out = [h('p', { class: 'note warn' }, tr('Changer de système réinterprète toutes les cotations des voies : elles ne sont pas converties, seule leur lecture change.'))];
    if (!impact) out.push(h('p', { class: 'note' }, tr('Vérification…')));
    else if (impact.error) out.push(h('p', { class: 'note warn' }, impact.error));
    else if (impact.unreadable === 0) out.push(h('p', { class: 'note ok' }, tr('Les {0} cotations existantes restent lisibles.', impact.total)));
    else out.push(h('p', { class: 'note warn strong' }, trn(impact.unreadable, '{0} cotation sur {1} ne serait plus lisible (la page web et le PDF refuseraient de se construire tant qu\'elle n\'est pas corrigée).', '{0} cotations sur {1} ne seraient plus lisibles (la page web et le PDF refuseraient de se construire tant qu\'elles ne sont pas corrigées).', impact.unreadable, impact.total)),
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
    const sel = h('select', { 'aria-label': tr('Licence'), onchange: () => {
      if (sel.value === 'none') { F.license = ''; licOther = false; } else if (sel.value === 'other') { licOther = true; if (meta.licenses.includes(F.license)) F.license = ''; } else { F.license = sel.value; licOther = false; }
      changed(true); el.licBox.update(); scheduleLicense();
    } }, [h('option', { value: 'none' }, tr('Aucune')), ...meta.licenses.map(l => h('option', { value: l }, l)), h('option', { value: 'other' }, tr('Autre (texte libre)…'))]);
    el.licBox = mount(() => {
      sel.value = mode();
      const txt = h('input', { type: 'text', value: F.license, maxlength: lim.license, placeholder: tr('ex. Tous droits réservés'), 'aria-label': tr('Texte de la licence'), autocomplete: 'off',
        oninput: () => { F.license = txt.value; changed(); scheduleLicense(); } });
      return [fld(tr('Licence'), sel), mode() === 'other' ? fld(tr('Texte de la licence'), txt) : null];
    });
    el.licInfo = mount(() => {
      if (F.license.trim() === '') return h('p', { class: 'note' }, tr('Aucune licence affichée.'));
      if (!licURL) return h('p', { class: 'note' }, tr('Texte libre : affiché tel quel, sans lien.'));
      return h('p', { class: 'note' }, tr('Adresse utilisée dans la page web et le PDF : '), h('a', { href: licURL, target: '_blank', rel: 'noopener noreferrer' }, licURL));
    });
    return card(tr('Licence'), el.licBox, el.licInfo);
  }

  // Adresse du site publié : liens complets des aperçus de partage (messageries, réseaux) et du plan du site
  function siteURLCard() {
    return card(tr('Adresse du site publié'),
      textField('url', tr('Adresse'), { max: 500, spell: false, placeholder: meta.pages_url || 'https://…',
        note: meta.pages_url
          ? tr('Vide : {0} (GitHub Pages). Renseignez-la pour un domaine à vous.', meta.pages_url)
          : tr('Sert à l\'aperçu du site quand on partage son lien (image, titre) et au plan du site pour les moteurs de recherche.') }));
  }

  // météo du jour sur le site (themes/default/web/assets/meteo.js)
  function weatherCard() {
    return card(tr('Météo'),
      h('label', { class: 'inline' }, h('input', { type: 'checkbox', id: 't-weather', checked: !!F.weather, onchange: ev => { F.weather = ev.target.checked; changed(true); } }), tr('Montrer la météo et les conditions de grimpe sur le site')),
      h('p', { class: 'note' }, tr('Chaque falaise reçoit une note sur 10 d\'après la pluie, l\'humidité, la température et le vent, et chaque secteur ses heures de soleil. Il faut la position de la falaise et, pour le soleil, l\'orientation des secteurs. Le navigateur du visiteur interroge le service Open-Meteo, qui voit alors son adresse IP ; le service est gratuit pour un usage non commercial.')));
  }

  // Signaler une erreur : lien de chaque voie et du pied de page du site
  function reportCard() {
    return card(tr('Signaler une erreur'),
      textField('report', tr('Où arrivent les messages'), { max: 500, spell: false, placeholder: tr('vous@exemple.org ou https://github.com/compte/dépôt'),
        note: tr('Vide : aucun lien. Renseigné, chaque voie de la page web reçoit un lien « Signaler » qui prépare un message avec son nom et son secteur. Une adresse e-mail est visible de tous sur le site ; un dépôt GitHub ou Codeberg reçoit des tickets ; toute autre adresse (formulaire en ligne) est ouverte telle quelle.') }));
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
    const lat = mk('lat', tr('Latitude'), 'ex. 47.10'), lon = mk('lon', tr('Longitude'), 'ex. 4.78');
    el.osm = mount(() => { const u = osmURL(); return u ? h('a', { class: 'btn sm', href: u, target: '_blank', rel: 'noopener noreferrer' }, tr('Voir sur OpenStreetMap ↗')) : h('span', { class: 'note' }, tr('Renseignez les deux coordonnées pour voir le lieu.')); });
    return card(tr('Lieu'),
      h('div', { class: 'row2' }, fld(tr('Latitude (°)'), lat), fld(tr('Longitude (°)'), lon)),
      errSlot('lat', lat), errSlot('lon', lon),
      h('p', { class: 'note' }, tr('Degrés décimaux (ex. 47.10). Videz les deux champs pour retirer le lieu.')),
      h('div', { class: 'geobtns' }, latLonMapButton(() => F, lat, lon, changed, () => el.osm.update()), el.osm));
  }
  // accès : parking de départ et pied de la falaise (un champ « latitude, longitude » chacun)
  function accessCard() {
    const mk = (key, label, note) => geoField({ get: () => F, key, label, changed, errSlot, note, near: () => knownPoints(F, key) });
    return card(tr('Accès'),
      mk('parking', tr('Parking'), tr('Point de départ de l\'approche : « latitude, longitude », choisi sur la carte ou collé. Videz le champ pour le retirer.')),
      mk('foot', tr('Pied de la falaise'), tr('Point d\'accès au pied de la falaise ; même format. Le PDF et la page web en tirent un itinéraire.')));
  }

  // ----- images (couverture, panorama) -----
  const GRADING_LABEL = { french: tr('Française (6a, 7b+…)'), uiaa: tr('UIAA (V, VII+…)'), yds: tr('Américaine YDS (5.10a…)'), font: tr('Fontainebleau (6A, 7B+…)') };
  function imageRow(kind, pathKey, urlKey, label) {
    return mount(() => {
      const has = F[pathKey] !== '';
      return h('div', { class: 'imgrow' },
        h('div', { class: 'imgprev' }, has && F[urlKey] ? h('img', { src: thumb(F[urlKey]), alt: label }) : h('span', { class: 'note' }, tr('aucune'))),
        h('div', { class: 'imginfo' },
          h('strong', null, label),
          h('div', { class: 'imgbtns' },
            h('button', { class: 'btn sm', onclick: async () => {
              const r = await pickImage(kind, F[pathKey]);
              if (r === null) return;
              if (r === 'none') { F[pathKey] = ''; F[urlKey] = ''; if (kind === 'panorama') { F.panoCaption = ''; F.panoAnnots = []; } } else { F[pathKey] = r.path; F[urlKey] = r.url; }
              changed(true); el.images.update();
            } }, has ? tr('Changer…') : tr('Choisir…')),
            has && kind === 'panorama' && F[urlKey] ? annotPanoramaButton(F[urlKey], F.panoAnnots, l => { F.panoAnnots = l; changed(true); el.images.update(); }) : null,
            has ? h('button', { class: 'btn sm danger', onclick: () => { F[pathKey] = ''; F[urlKey] = ''; if (kind === 'panorama') { F.panoCaption = ''; F.panoAnnots = []; } changed(true); el.images.update(); } }, tr('Aucune')) : null)));
    });
  }
  // Plusieurs sites (ou bibliothèque) : la position et le panorama d'un site se règlent sur sa page ; le panorama d'ici est celui du topo entier.
  function sitesNoteCard() {
    return card(tr('Lieu'),
      h('p', { class: 'note' }, (topo.inLibrary ? tr('Les sites sont partagés entre topos : ') : tr('Ce topo a plusieurs sites : ')) + tr('la position (latitude, longitude), le panorama, la description et l\'accès de chaque site se règlent sur sa page') + (topo.inLibrary ? tr(' (le changement vaut dans tous les topos qui utilisent le site).') : '.')),
      h('ul', { class: 'sitelinks' }, topo.sites.map(st => h('li', null, h('a', { href: siteURL(st.slug), onclick: ev => { if (!guard(siteURL(st.slug))) ev.preventDefault(); } }, st.name)))));
  }
  function imagesCard() {
    el.images = mount(() => {
      // Couverture du PDF : une image (rien n'est écrit dessus) et/ou des textes composés (coverEditor) ; sans
      // rien, la couverture générée (titre, sous-titre, auteurs et date sur une mosaïque de photos du topo).
      const cap = h('input', { type: 'text', value: F.panoCaption, maxlength: lim.caption, disabled: F.panoImage === '', placeholder: tr('Légende du panorama'), autocomplete: 'off', 'aria-label': tr('Légende du panorama'),
        oninput: () => { F.panoCaption = cap.value; changed(); } });
      const d = F.coverDesign || {};
      const composed = F.cover !== '' || (d.texts || []).length > 0 || !!d.color;
      const compose = async () => {
        const r = await coverEditor({ title: tr('Couverture du topo'), image: F.cover ? { path: F.cover, url: coverImgURL(F.coverURL, 1600) } : null,
          aspect: meta.cover_aspect, design: F.coverDesign, defaultText: F.title });
        if (r === null) return;
        F.coverDesign = r.design;
        if (!r.image) { F.cover = ''; F.coverURL = ''; } else if (r.image.path !== F.cover) { F.cover = r.image.path; F.coverURL = r.image.url; }
        changed(true); el.images.update();
      };
      return [
        h('div', { class: 'imgrow covrow' },
          h('button', { class: 'cvprevbtn', title: tr('Composer la couverture'), 'aria-label': tr('Composer la couverture'), onclick: compose },
            coverThumb({ design: d, image: coverImgURL(F.coverURL, 480), aspect: meta.cover_aspect,
              generated: h('span', { class: 'note' }, tr('générée')) })),
          h('div', { class: 'imginfo' },
            h('strong', null, tr('Couverture du PDF')),
            h('div', { class: 'imgbtns' },
              h('button', { class: 'btn sm primary', onclick: compose }, tr('Composer…')),
              h('button', { class: 'btn sm', onclick: async () => {
                const r = await pickImage('cover', F.cover);
                if (r === null) return;
                if (r === 'none') { F.cover = ''; F.coverURL = ''; } else { F.cover = r.path; F.coverURL = r.url; }
                changed(true); el.images.update();
              } }, F.cover ? tr('Changer l\'image…') : tr('Image…')),
              F.cover ? h('button', { class: 'btn sm danger', onclick: () => { F.cover = ''; F.coverURL = ''; changed(true); el.images.update(); } }, tr('Sans image')) : null,
              composed && !F.cover ? h('button', { class: 'btn sm', onclick: () => { F.coverDesign = {}; changed(true); el.images.update(); } }, tr('Couverture générée')) : null),
            h('p', { class: 'note' }, F.cover ? tr('L\'image est imprimée telle quelle, rien n\'y est écrit : ajoutez vos textes avec « Composer… ».')
              : composed ? tr('Couverture composée sur un aplat de couleur.')
              : tr('Générée : titre, sous-titre, auteurs et date sur une mosaïque de vos photos. « Composer… » pour la faire vous-même.')))),
        h('hr'),
        imageRow('banner', 'banner', 'bannerURL', tr('Bannière du site web')),
        h('p', { class: 'note' }, F.banner ? tr('Grande image en tête de l\'accueil du site web, titre et chiffres clés par-dessus.')
          : tr('Aucune : l\'accueil du site web montre ') + (F.cover ? tr('l\'image de couverture.') : tr('une mosaïque des photos des sites (ou le panorama).'))),
        h('hr'),
        imageRow('panorama', 'panoImage', 'panoURL', meta.multi ? tr('Panorama du topo') : tr('Panorama')),
        fld(tr('Légende'), cap),
        meta.multi ? h('p', { class: 'note' }, tr('Vue générale du topo entier. Chaque site a son propre panorama, sur sa page.')) : null,
      ];
    });
    return card(tr('Images'), el.images);
  }

  // ----- crédits -----
  function creditsCard() {
    el.credits = mount(() => {
      const rows = F.authors.map((a, i) => {
        const role = h('input', { type: 'text', value: a.role, maxlength: lim.credit_text, placeholder: tr('Rôle (ex. Photos)'), 'aria-label': tr('Rôle ') + (i + 1), autocomplete: 'off',
          oninput: () => { a.role = role.value; changed(); } });
        const names = h('input', { type: 'text', value: a.names, placeholder: tr('Noms, séparés par des virgules'), 'aria-label': tr('Noms du rôle ') + (i + 1), autocomplete: 'off',
          oninput: () => { a.names = names.value; changed(); chips.update(); } });
        const chips = mount(() => h('div', { class: 'chips' }, splitNames(a.names).map(n => h('span', { class: 'chip' }, n))));
        const move = d => { const j = i + d; [F.authors[i], F.authors[j]] = [F.authors[j], F.authors[i]]; changed(true); el.credits.update(); };
        return h('div', { class: 'credit' },
          h('div', { class: 'creditrow' }, role,
            h('button', { class: 'btn sm icon', title: tr('Monter'), 'aria-label': tr('Monter le rôle ') + (i + 1), disabled: i === 0, onclick: () => move(-1) }, '↑'),
            h('button', { class: 'btn sm icon', title: tr('Descendre'), 'aria-label': tr('Descendre le rôle ') + (i + 1), disabled: i === F.authors.length - 1, onclick: () => move(1) }, '↓'),
            h('button', { class: 'btn sm icon danger', title: tr('Retirer ce rôle'), 'aria-label': tr('Retirer le rôle ') + (i + 1), onclick: () => { F.authors.splice(i, 1); changed(true); el.credits.update(); } }, icon('close', 14))),
          errSlot('role' + i, role), names, errSlot('names' + i, names), chips);
      });
      return [
        ...rows,
        h('button', { class: 'btn sm', disabled: F.authors.length >= lim.credits, onclick: () => { F.authors.push({ orig: -1, role: '', names: '' }); changed(true); el.credits.update(); validate(); } }, tr('+ Ajouter un rôle')),
      ];
    });
    const ops = meta.openers.length
      ? h('div', { class: 'chips' }, meta.openers.map(o => h('span', { class: 'chip', title: trn(o.count, '{0} voie', '{0} voies', o.count) }, o.name, h('b', null, ' ' + o.count))))
      : h('p', { class: 'note' }, tr('Aucun ouvreur renseigné sur les voies.'));
    return card(tr('Crédits'),
      h('p', { class: 'note' }, tr('Chaque rôle apparaît sur la page de crédits du PDF et du site, dans cet ordre.')),
      el.credits,
      h('h3', null, tr('Ouvreurs des voies (information)')),
      h('p', { class: 'note' }, tr('Calculés à partir des voies de tous les secteurs, comme la page web et le PDF le font ; à modifier dans l\'éditeur de secteur.')),
      ops);
  }

  // ----- introduction : une page comme les autres (onglet Pages du topo) ; ici, son début et le lien -----
  function schedulePreview() { /* l'introduction s'écrit dans l'onglet Pages */ }
  function introCard() {
    const words = (F.intro.match(/[\p{L}\p{N}]+/gu) || []).length;
    const start = F.intro.trim().split('\n').filter(l => l.trim()).slice(0, 3).join(' ').replace(/[*_#>`]/g, '');
    return h('section', { class: 'tcard intro' }, h('h2', null, tr('Introduction')),
      h('p', { class: 'note' }, tr('Texte affiché au début du topo, sur la page web et dans le PDF. Elle s\'écrit dans l\'onglet Pages, comme les pages des sites.')),
      F.intro.trim() ? h('blockquote', { class: 'introsum' }, start.length > 280 ? start.slice(0, 280) + '…' : start) : h('p', { class: 'note' }, tr('Pas encore d\'introduction.')),
      h('p', null, h('a', { class: 'btn accent', id: 'open-intro', href: topoURL(key, '_pages/intro') }, F.intro.trim() ? tr('Écrire l\'introduction →') : tr('Écrire une introduction →')),
        F.intro.trim() ? h('span', { class: 'note' }, ' ' + trn(words, '{0} mot', '{0} mots', words)) : null));
  }

  // ----- construction -----
  function buildBody() {
    FE.clear();
    el.gradeWarn = mount(gradeWarning);
    const grading = selectField('grading', tr('Système de cotation'), meta.gradings.map(g => [g, GRADING_LABEL[g] || g]), () => { scheduleImpact(); el.gradeWarn.update(); }, confirmGrading);
    const left = h('div', { class: 'tcol' },
      card(tr('Identité'),
        textField('title', tr('Titre'), { max: lim.title }),
        textField('subtitle', tr('Sous-titre'), { max: lim.subtitle }),
        h('div', { class: 'row2' },
          textField('date', tr('Date de parution'), { placeholder: 'AAAA-MM', max: 10, spell: false }),
          selectField('lang', tr('Langue'), meta.langs.map(l => [l, langName(l)]), () => buildBody(), null,
          // la langue principale n'est pas une traduction : retirée des langues publiées en plus
          () => { F.langs = F.langs.filter(l => l !== F.lang); })),
        langsField(),
        grading, el.gradeWarn),
      Object.assign(card(tr('Format du PDF'),
        h('div', { class: 'row2' },
          selectField('pdfPaper', tr('Papier'), meta.papers.map(p => [p, p.toUpperCase()])),
          selectField('pdfOri', tr('Orientation'), meta.orientations.map(o => [o, o === 'landscape' ? tr('Paysage') : tr('Portrait')]))),
        // fascicule des voies choisies : un PDF à part par site (pdf.booklet)
        h('label', { class: 'inline' }, h('input', { type: 'checkbox', id: 't-booklet', checked: !!F.pdfBooklet, onchange: ev => { F.pdfBooklet = ev.target.checked; changed(true); } }),
          tr('Fascicule des voies choisies (un PDF à part par site)'))), { id: 'card-pdf' }),
      moreFold(tr('Couverture, lieu, licence et crédits…'), 'topo.more', tr('Couverture, panorama, lieu, licence et crédits.'),
        imagesCard(),
        meta.multi ? sitesNoteCard() : locationCard(),
        meta.multi ? null : accessCard(),
        licenseCard(),
        siteURLCard(),
        reportCard(), weatherCard(),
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
      title: tr('Changer le système de cotation ?'), confirm: tr('Changer'), danger: im.unreadable > 0,
      body: [h('p', null, tr('Toutes les cotations seront relues comme « {0} » (sans conversion).', v)),
        h('p', { class: im.unreadable ? 'note warn strong' : 'note' }, im.unreadable ? tr('{0} cotation(s) sur {1} ne seront plus lisibles : la page web et le PDF ne se construiront plus tant qu\'elles ne sont pas corrigées.', im.unreadable, im.total) : tr('Les {0} cotations existantes restent lisibles.', im.total))],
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
      const body = JSON.stringify({ topo_mtime: mtime, intro_mtime: introMTime, ...snap.body });
      const m = await api('/api/topo', { method: 'POST', headers: { 'Content-Type': 'application/json' }, keepalive: Autosave.keepalive(o, body), body });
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
    onState: i => { if (el.status) { setStatus(el.status, i.state, i.text); setTitle(i.state !== 'ok', tr('Informations'), topo.title, tr('Topos')); } },
    onConflict: () => CF.show(),
  });

  // ----- en-tête et état -----
  function refreshUI() {
    PV.notify();
    el.undo.disabled = !hist.canUndo();
    el.redo.disabled = !hist.canRedo();
    AS.touch();
  }
  function setBanner(msg) {
    el.banner.replaceChildren(...(msg ? [h('div', { class: 'banner' }, msg)] : []));
  }
  // Fichier modifié ailleurs : plus aucun enregistrement tant que l'utilisateur n'a pas choisi (ni écrasement, ni boucle)
  const CF = Autosave.conflicts({
    AS, banner: () => el.banner, name: 'topo', mine: tr('de ce topo'), reloaded: tr('Topo rechargé'),
    load: () => api('/api/topo/meta'),
    reload: async m => { await refreshTopo(); adopt(m); },
    rebuild: () => { buildBody(); validate(); refreshUI(); },
    diff: m => Autosave.diffFields(formFrom(m), F, { title: tr('Titre'), subtitle: tr('Sous-titre'), date: tr('Date'), lang: tr('Langue'), langs: tr('Publier aussi en'), grading: tr('Système de cotation'), license: tr('Licence'), cover: tr('Couverture'), coverDesign: tr('Couverture composée'),
      panoImage: tr('Panorama'), panoCaption: tr('Légende du panorama'), banner: tr('Bannière du site web'), lat: tr('Latitude'), lon: tr('Longitude'), parking: tr('Parking'), foot: tr('Pied de la falaise'), pdfPaper: tr('Papier'), pdfOri: tr('Orientation du PDF'), authors: tr('Auteurs'), intro: tr('Introduction') }),
    keep: m => {
      mtime = m.topo_mtime; introMTime = m.intro.mtime; introLoaded = m.intro.text; savedKey = '';
      // les auteurs sont reconnus par leur position dans le fichier : on ne garde que celle qui désigne le même auteur
      for (const a of F.authors) { const da = m.authors.find(x => x.orig === a.orig); if (!da || da.role !== (savedF.authors.find(x => x.orig === a.orig) || {}).role) a.orig = -1; }
    },
    external: m => { if (m.topo_mtime !== mtime || m.intro.mtime !== introMTime) AS.setConflict(tr('Le topo a été modifié en dehors de cet écran.')); },
    token: () => (sending ? null : seq), idle: () => false, refresh: () => refreshUI(),
  });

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
  const leave = Autosave.guardFor(AS, tr('de ce topo'));
  const guard = href => { commit(); return leave(href); };
  document.addEventListener('keydown', ev => {
    if (document.querySelector('.modal')) return;
    const mod = ev.ctrlKey || ev.metaKey;
    if (mod && ev.key.toLowerCase() === 's') { ev.preventDefault(); commit(); AS.flush().then(ok => toast(ok ? tr('Enregistré') : tr('Pas enregistré : ') + (AS.reason() || tr('voir le bandeau')), ok ? '' : 'warn')); return; }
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
      crumbs: [{ label: tr('Topos'), href: '/edit' }, { label: topo.title, href: topoURL(key), level: 'topo' }, { label: tr('Informations') }], tabs: topoTabs(key, 'infos'), tabsLabel: tr('Sections du topo') }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pagewrap' },
      el.banner,
      topo.buildError ? buildBanner(topo.buildError) : null,
      el.body))));
  buildBody(); validate(); refreshUI();
  setTitle(false, tr('Informations'), topo.title, tr('Topos'));
  // lien d'une autre page vers une carte (#card-pdf, depuis Apparence) : la page est construite après le chargement
  const target = location.hash.length > 1 && document.getElementById(location.hash.slice(1));
  if (target) target.scrollIntoView({ block: 'start' });
};
