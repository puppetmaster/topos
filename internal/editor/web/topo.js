'use strict';
/* Page « Topo » (/edit/_topo) : topo.yaml et introduction. Chargée après edit.js
   (h, api, jsonPost, dialog, navBar, toast, topo, previewURL…) ; s'inscrit dans PAGES.
   Lecture : GET /api/topo/meta. Écriture : POST /api/topo (JSON), mtimes en chaînes.
   Aucun innerHTML : tout le DOM est construit par h() ; l'aperçu Markdown vient d'un
   arbre JSON de types fermés (POST /api/markdown), jamais de HTML. */

// ----- composants partagés avec la page Site (site.js) -----
const parseCoord = s => { s = s.trim().replace(',', '.'); return /^-?\d+(\.\d+)?$/.test(s) ? Number(s) : NaN; };
function fld(label, input, ...extra) { return h('label', { class: 'fld' }, h('span', { class: 'lbl' }, label), input, ...extra); }
function card(title, ...kids) { return h('section', { class: 'tcard' }, h('h2', null, title), ...kids); }
// mount : zone d'une carte re-rendue seule (le reste du formulaire garde le focus)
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
      h('div', { class: 'box wide', role: 'dialog', 'aria-modal': 'true', 'aria-label': kind === 'cover' ? 'Choisir la couverture' : 'Choisir le panorama' },
        h('h2', null, kind === 'cover' ? 'Image de couverture' : 'Image de panorama'),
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
PAGES['_topo'] = async function topoPage() {
  const app = $('#app');
  app.className = '';
  let meta;
  try { meta = await api('/api/topo/meta'); } catch (e) {
    app.append(h('p', { style: { padding: '2rem' } }, 'Impossible de charger topo.yaml : ' + e.message + ' — ', h('a', { href: '/edit' }, 'retour')));
    return;
  }

  // ----- état -----
  // F : tout ce que le formulaire édite (instantanés JSON = historique et détection des changements).
  let F, savedJSON = '', lastSnap = '', pendingBefore = null, snapTimer = 0;
  let undoStack = [], redoStack = [], saving = false, mtime = '', introMTime = '0', introLoaded = '';
  let licOther = false;
  const lim = meta.limits;
  const el = {};          // éléments utiles
  const errEls = [];      // [{ key, node, inputs }]

  function formFrom(m) {
    return {
      title: m.title, subtitle: m.subtitle || '', date: m.date || '', lang: m.lang, grading: m.grading,
      license: m.license || '',
      cover: m.cover || '', coverURL: m.cover_url || '', coverTitle: m.cover_title,
      panoImage: m.panorama ? m.panorama.image : '', panoURL: m.panorama ? m.panorama.url : '', panoCaption: m.panorama ? m.panorama.caption : '',
      lat: m.location ? String(m.location.lat) : '', lon: m.location ? String(m.location.lon) : '',
      pdfPaper: m.pdf.paper, pdfOri: m.pdf.orientation,
      authors: m.authors.map(a => ({ orig: a.orig, role: a.role, names: a.names.join(', ') })),
      intro: m.intro.text,
    };
  }
  function adopt(m) {
    meta = m; mtime = m.topo_mtime; introMTime = m.intro.mtime; introLoaded = m.intro.text;
    F = formFrom(m);
    savedJSON = lastSnap = JSON.stringify(F);
    pendingBefore = null; undoStack = []; redoStack = [];
    licOther = F.license !== '' && !meta.licenses.includes(F.license);
    topo.topoMTime = m.topo_mtime;
  }
  adopt(meta);
  const grading0 = () => meta.grading; // système de cotation enregistré

  const dirty = () => JSON.stringify(F) !== savedJSON;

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
  const splitNames = s => s.split(',').map(x => x.trim()).filter(Boolean);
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
  function selectField(key, label, options, after) {
    const sel = h('select', { onchange: () => { F[key] = sel.value; changed(true); after && after(); } },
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
    else out.push(h('p', { class: 'note warn strong' }, `${impact.unreadable} cotation${impact.unreadable > 1 ? 's' : ''} sur ${impact.total} ne seraient plus lisibles (le site et le PDF refuseraient de se construire tant qu'elles ne sont pas corrigées).`),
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
      return h('p', { class: 'note' }, 'Adresse utilisée dans le site et le PDF : ', h('a', { href: licURL, target: '_blank', rel: 'noopener noreferrer' }, licURL));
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
      h('p', { class: 'note' }, 'Degrés décimaux, séparateur « . » ou « , ». Videz les deux champs pour retirer le lieu. Le site en tire un lien OpenStreetMap.'),
      el.osm);
  }

  // ----- images (couverture, panorama) -----
  function imageRow(kind, pathKey, urlKey, label) {
    return mount(() => {
      const has = F[pathKey] !== '';
      return h('div', { class: 'imgrow' },
        h('div', { class: 'imgprev' }, has && F[urlKey] ? h('img', { src: thumb(F[urlKey]), alt: label }) : h('span', { class: 'note' }, 'aucune')),
        h('div', { class: 'imginfo' },
          h('strong', null, label), h('code', null, has ? F[pathKey] : '—'),
          h('div', { class: 'imgbtns' },
            h('button', { class: 'btn sm', onclick: async () => {
              const r = await pickImage(kind, F[pathKey]);
              if (r === null) return;
              if (r === 'none') { F[pathKey] = ''; F[urlKey] = ''; if (kind === 'panorama') F.panoCaption = ''; } else { F[pathKey] = r.path; F[urlKey] = r.url; }
              changed(true); el.images.update();
            } }, has ? 'Changer…' : 'Choisir…'),
            has ? h('button', { class: 'btn sm danger', onclick: () => { F[pathKey] = ''; F[urlKey] = ''; if (kind === 'panorama') F.panoCaption = ''; changed(true); el.images.update(); } }, 'Aucune') : null)));
    });
  }
  // Plusieurs sites : la position et le panorama d'un site se règlent sur sa page ; le panorama d'ici est celui du topo entier.
  function sitesNoteCard() {
    return card('Lieu',
      h('p', { class: 'note' }, 'Ce topo a plusieurs sites : la position (latitude, longitude), le panorama, la description et l\'accès de chaque site se règlent sur sa page.'),
      h('ul', { class: 'sitelinks' }, topo.sites.map(st => h('li', null, h('a', { href: siteURL(st.slug), onclick: ev => { if (!guard(siteURL(st.slug))) ev.preventDefault(); } }, st.name)))));
  }
  function imagesCard() {
    el.images = mount(() => {
      const ct = h('input', { type: 'checkbox', checked: F.coverTitle, disabled: F.cover === '', onchange: () => { F.coverTitle = ct.checked; changed(true); } });
      const cap = h('input', { type: 'text', value: F.panoCaption, maxlength: lim.caption, disabled: F.panoImage === '', placeholder: 'Légende du panorama', autocomplete: 'off', 'aria-label': 'Légende du panorama',
        oninput: () => { F.panoCaption = cap.value; changed(); } });
      return [
        imageRow('cover', 'cover', 'coverURL', 'Couverture'),
        h('label', { class: 'chk' }, ct, ' Superposer le titre et les auteurs à la couverture'),
        h('p', { class: 'note' }, 'À décocher si l\'image de couverture contient déjà son titre.'),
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
      h('p', { class: 'note' }, 'Calculés à partir des voies de tous les secteurs, comme le site et le PDF le font ; à modifier dans l\'éditeur de secteur.'),
      ops);
  }

  // ----- ordre des sites et des secteurs (actions immédiates, non annulables) -----
  // Un seul site : l'ordre de ses secteurs. Plusieurs : l'ordre des sites, puis celui des secteurs de chacun.
  async function applyOrder(url, body, writesTopo, done) {
    try {
      const r = await jsonPost(url, body);
      if (writesTopo) mtime = r.topoMTime; // topo.yaml vient d'être réécrit par cette action
      await refreshTopo();
      if (writesTopo) topo.topoMTime = mtime;
      el.orders.update();
      toast(done);
    } catch (e) { handleErr(e, 'Réordonnancement impossible'); }
  }
  function sectorsOrder(st) {
    return orderList(st.sectors.map(x => ({ key: x.slug, name: x.name })),
      slugs => applyOrder(siteAPI(st.slug) + '/sectors/order', { slugs, ...listTimes(st) }, st.implicit,
        'Ordre des secteurs enregistré dans ' + (st.implicit ? 'topo.yaml' : 'site.yaml')));
  }
  function ordersCard() {
    el.orders = mount(() => {
      if (topo.sites.length <= 1) {
        const st = topo.sites[0];
        return st ? [
          h('p', { class: 'note' }, 'Glissez ou utilisez les flèches. L\'ordre s\'écrit tout de suite dans ' + (st.implicit ? 'topo.yaml (liste « sectors: »)' : 'site.yaml (liste « sectors: »)') + ' : cette action n\'est pas annulable avec « Annuler ».'),
          sectorsOrder(st)] : h('p', { class: 'note' }, 'Aucun secteur.');
      }
      return [
        h('p', { class: 'note' }, 'Glissez ou utilisez les flèches. L\'ordre s\'écrit tout de suite (liste « sites: » de topo.yaml, « sectors: » de chaque site.yaml) : ces actions ne sont pas annulables avec « Annuler ».'),
        h('h3', null, 'Sites'),
        orderList(topo.sites.map(x => ({ key: x.slug, name: x.name })), slugs => applyOrder('/api/sites/order', { slugs, topo_mtime: mtime }, true, 'Ordre des sites enregistré dans topo.yaml')),
        ...topo.sites.flatMap(st => [h('h3', null, 'Secteurs de « ' + st.name + ' »'), sectorsOrder(st)]),
      ];
    });
    return card(topo.sites.length > 1 ? 'Ordre des sites et des secteurs' : 'Ordre des secteurs', el.orders);
  }

  // ----- introduction : Markdown + aperçu (même analyseur que le site) -----
  let prevSeq = 0, prevTimer = 0;
  function schedulePreview() {
    clearTimeout(prevTimer);
    prevTimer = setTimeout(async () => {
      const seq = ++prevSeq;
      try {
        const r = await jsonPost('/api/markdown', { text: F.intro });
        if (seq !== prevSeq) return;
        el.preview.replaceChildren(...(r.blocks || []).map(mdNode).filter(Boolean));
        if (!r.blocks || !r.blocks.length) el.preview.append(h('p', { class: 'note' }, 'L\'aperçu apparaît ici.'));
      } catch (e) { if (seq === prevSeq) el.preview.replaceChildren(h('p', { class: 'note warn' }, 'Aperçu impossible : ' + e.message)); }
    }, 250);
  }
  function introCard() {
    const ta = h('textarea', { class: 'mdedit', value: F.intro, spellcheck: true, 'aria-label': 'Introduction (Markdown)', placeholder: 'Introduction du topo, en Markdown…',
      oninput: () => { F.intro = ta.value; changed(); schedulePreview(); } });
    el.introTA = ta;
    el.preview = h('div', { class: 'mdprev', 'aria-label': 'Aperçu de l\'introduction' });
    const file = meta.intro.file || 'intro.md';
    return h('section', { class: 'tcard intro' }, h('h2', null, 'Introduction'),
      h('p', { class: 'note' }, meta.intro.file ? ['Fichier ', h('code', null, file), '.'] : 'Aucun fichier d\'introduction : il sera créé (intro.md) et déclaré dans topo.yaml à l\'enregistrement.',
        ' Markdown ; mêmes règles de liens que le site (http, https, mailto ; le HTML brut est ignoré).'),
      h('div', { class: 'mdsplit' }, ta, el.preview));
  }

  // ----- construction -----
  function buildBody() {
    errEls.length = 0;
    el.gradeWarn = mount(gradeWarning);
    const grading = selectField('grading', 'Système de cotation', meta.gradings.map(g => [g, g]), () => { scheduleImpact(); el.gradeWarn.update(); });
    const left = h('div', { class: 'tcol' },
      card('Identité',
        textField('title', 'Titre', { max: lim.title }),
        textField('subtitle', 'Sous-titre', { max: lim.subtitle }),
        h('div', { class: 'row2' },
          textField('date', 'Date de parution', { placeholder: 'AAAA-MM', max: 10, spell: false }),
          selectField('lang', 'Langue', meta.langs.map(l => [l, l === 'fr' ? 'Français' : 'English']))),
        grading, el.gradeWarn),
      imagesCard(),
      meta.multi ? sitesNoteCard() : locationCard(),
      card('PDF',
        h('div', { class: 'row2' },
          selectField('pdfPaper', 'Papier', meta.papers.map(p => [p, p.toUpperCase()])),
          selectField('pdfOri', 'Orientation', meta.orientations.map(o => [o, o === 'landscape' ? 'Paysage' : 'Portrait'])))),
      licenseCard(),
      creditsCard(),
      ordersCard());
    el.body.replaceChildren(left, introCard());
    scheduleLicense(); schedulePreview();
  }

  // ----- en-tête et état -----
  function refreshUI() {
    PV.notify();
    const d = dirty();
    setStatus(el.status, saving ? 'saving' : d ? 'dirty' : 'ok');
    const bad = Object.keys(errs).length > 0;
    el.save.disabled = saving || !d || bad;
    el.save.title = bad ? 'Corrigez les champs en erreur' : 'Enregistrer (Ctrl+S)';
    el.undo.disabled = !(undoStack.length || (pendingBefore !== null && pendingBefore !== JSON.stringify(F)));
    el.redo.disabled = !redoStack.length;
    document.title = (d ? '● ' : '') + 'Topo — éditeur';
  }
  function setBanner(msg, reload) {
    el.banner.replaceChildren(...(msg ? [h('div', { class: 'banner' }, msg, reload ? h('button', { class: 'btn sm', onclick: () => location.reload() }, 'Recharger la page') : null)] : []));
  }
  function handleErr(e, what) {
    if (e.status === 409) setBanner('Conflit : ' + e.message, true);
    else toast(what + ' : ' + e.message, 'err');
  }

  // Contenu de la page tel qu'envoyé à l'enregistrement (sans les dates de modification) :
  // sert aussi à l'aperçu PDF du brouillon.
  function draftBody() {
    return {
      title: F.title, subtitle: F.subtitle, date: F.date, lang: F.lang, grading: F.grading, license: F.license,
      cover: F.cover, cover_title: F.coverTitle,
      panorama: F.panoImage ? { image: F.panoImage, caption: F.panoCaption } : null,
      location: F.lat.trim() !== '' ? { lat: parseCoord(F.lat), lon: parseCoord(F.lon) } : null,
      authors: F.authors.map(a => ({ orig: a.orig, role: a.role, names: splitNames(a.names) })),
      pdf: { paper: F.pdfPaper, orientation: F.pdfOri },
    };
  }
  function pvDraft() {
    if (Object.keys(errs).length) return null;
    const t = draftBody();
    if (F.intro !== introLoaded) t.intro = { text: F.intro };
    return { topo: t };
  }

  async function save() {
    commit();
    if (saving || !dirty() || Object.keys(errs).length) return;
    if (F.grading !== grading0()) {
      let im = impact;
      if (!im || im.error) { try { im = await api('/api/topo/grading-impact?grading=' + encodeURIComponent(F.grading)); } catch (e) { toast(e.message, 'err'); return; } }
      const r = await dialog({
        title: 'Changer le système de cotation ?', confirm: 'Changer et enregistrer', danger: im.unreadable > 0,
        body: [h('p', null, `Toutes les cotations seront relues comme « ${F.grading} » (sans conversion).`),
          h('p', { class: im.unreadable ? 'note warn strong' : 'note' }, im.unreadable ? `${im.unreadable} cotation(s) sur ${im.total} ne seront plus lisibles : le site et le PDF ne se construiront plus tant qu'elles ne sont pas corrigées.` : `Les ${im.total} cotations existantes restent lisibles.`)],
      });
      if (!r) return;
    }
    const body = { topo_mtime: mtime, ...draftBody() };
    if (F.intro !== introLoaded) body.intro = { text: F.intro, mtime: introMTime };
    saving = true; refreshUI();
    try {
      const m = await jsonPost('/api/topo', body);
      saving = false;
      adopt(m);
      setBanner('');
      await refreshTopo(); // dates et noms des sites (la page Topo peut écrire site.yaml ou le titre du site implicite)
      topo.topoMTime = m.topo_mtime;
      buildBody(); validate(); refreshUI(); scheduleImpact();
      toast('Topo enregistré');
      checkBuild();
    } catch (e) { saving = false; handleErr(e, 'Enregistrement impossible'); refreshUI(); }
  }
  // Le site se reconstruit tout seul après l'écriture (surveillance des fichiers) : on signale un échec.
  async function checkBuild() {
    await new Promise(r => setTimeout(r, 1800));
    try { const t = await api('/api/topo'); if (t.buildError) setBanner('Erreur de construction : ' + t.buildError); } catch (e) { /* ignoré */ }
  }

  // ----- navigation et clavier -----
  function guard(href) {
    commit();
    if (!dirty()) return true;
    dialog({ title: 'Quitter sans enregistrer ?', confirm: 'Quitter', danger: true,
      body: [h('p', null, 'Des modifications du topo ne sont pas enregistrées ; elles seraient perdues.')] }).then(r => { if (r) { dropGuard(); location.href = href; } });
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
  el.body = h('div', { class: 'topobody' });
  app.replaceChildren(h('div', { class: 'shell' },
    appHeader({ active: 'topo', guard, status: el.status, undo: el.undo, redo: el.redo, pv: PV.attach({ scope: () => 'front', draft: pvDraft }), save: el.save }),
    h('div', { class: 'pagescroll' }, h('main', { class: 'pagewrap' },
      el.banner,
      topo.buildError ? h('div', { class: 'banner' }, 'Erreur de construction : ' + topo.buildError) : null,
      el.body))));
  buildBody(); validate(); refreshUI();
  document.title = 'Topo — éditeur';
};
