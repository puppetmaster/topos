'use strict';
/* Éditeur de tracés — JS sans dépendance. Le lissage des courbes et la position
   automatique des cotations sont calculés par le serveur (/api/smooth,
   render.Layout) : même rendu que le PDF et le site.
   Les images de référence (calques de calage) sont gérées ici ; leurs calculs de
   calage sont dans align.js (fonctions pures, portées en Go dans internal/geom). */

// ---------- utilitaires ----------
const $ = (sel, el = document) => el.querySelector(sel);
const SVGNS = 'http://www.w3.org/2000/svg';

function h(tag, attrs, ...kids) {
  const el = document.createElement(tag);
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === false || v == null) continue;
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (k === 'class') el.className = v;
    else if (k === 'style' && typeof v === 'object') Object.assign(el.style, v);
    else if (k in el && k !== 'list') el[k] = v;
    else el.setAttribute(k, v === true ? '' : v);
  }
  for (const c of kids.flat()) if (c != null && c !== false) el.append(c.nodeType ? c : document.createTextNode(c));
  return el;
}
// Élément SVG construit par attributs et textContent : aucune donnée n'est jamais
// interprétée comme du balisage (pas d'innerHTML).
function sv(tag, attrs, ...kids) {
  const el = document.createElementNS(SVGNS, tag);
  for (const [k, v] of Object.entries(attrs || {})) if (v !== false && v != null) el.setAttribute(k, String(v));
  for (const c of kids.flat()) if (c != null && c !== false) el.append(c.nodeType ? c : document.createTextNode(String(c)));
  return el;
}

async function api(url, opts) {
  const r = await fetch(url, opts);
  let j = null;
  try { j = await r.json(); } catch (e) { /* corps non JSON */ }
  if (!r.ok) throw Object.assign(new Error((j && j.error) || r.statusText), { status: r.status });
  return j;
}

function toast(msg, kind) {
  let box = $('#toasts');
  if (!box) { box = h('div', { id: 'toasts', 'aria-live': 'polite' }); document.body.append(box); }
  const t = h('div', { class: 'toast ' + (kind || '') }, msg);
  box.append(t);
  setTimeout(() => t.remove(), kind === 'err' ? 7000 : 2600);
}

const isTyping = el => el && (el.tagName === 'INPUT' || el.tagName === 'TEXTAREA' || el.tagName === 'SELECT' || el.isContentEditable);

let topo = null; // /api/topo
// L'aperçu du site est sur un autre port (autre origine que l'API d'écriture).
const previewURL = p => location.protocol + '//' + location.hostname + ':' + topo.previewPort + p;

// ---------- routage ----------
(async function main() {
  try { topo = await api('/api/topo'); } catch (e) {
    $('#app').append(h('p', { style: { padding: '2rem' } }, 'Impossible de charger le topo : ' + e.message));
    return;
  }
  const m = location.pathname.match(/^\/edit\/([^/]+)\/?$/);
  if (m) await editorPage(decodeURIComponent(m[1])); else pickerPage();
})();

// ---------- sélecteur de secteur ----------
function pickerPage() {
  document.title = 'Éditeur — ' + topo.title;
  const app = $('#app');
  app.className = '';
  const cards = topo.sectors.map(s => h('a', { class: 'card', href: '/edit/' + encodeURIComponent(s.slug) },
    h('div', { class: 'thumb', style: s.cover ? { backgroundImage: `url("${s.cover}")` } : {} }),
    h('div', { class: 'body' },
      h('h2', null, s.name),
      h('div', { class: 'meta' }, `${s.routes} voie${s.routes > 1 ? 's' : ''} · ${s.drawn} tracée${s.drawn > 1 ? 's' : ''} · ${s.photos} photo${s.photos > 1 ? 's' : ''}`),
      h('div', { class: 'bar' }, h('i', { style: { width: (s.routes ? 100 * s.drawn / s.routes : 0) + '%' } })))));
  app.replaceChildren(h('div', { class: 'picker' },
    h('header', null,
      h('h1', null, topo.title),
      h('span', { class: 'sub' }, 'Éditeur de tracés — choisissez un secteur'),
      h('a', { class: 'btn', href: previewURL('/'), target: '_blank', rel: 'noopener' }, 'Aperçu du site'),
      topo.pdf ? h('a', { class: 'btn', href: previewURL('/topo.pdf'), target: '_blank', rel: 'noopener' }, 'PDF') : null),
    topo.buildError ? h('div', { class: 'banner' }, 'Erreur de construction : ' + topo.buildError) : null,
    h('div', { class: 'cards' }, cards)));
}

// ---------- éditeur ----------
async function editorPage(slug) {
  let data;
  try { data = await api('/api/sector/' + encodeURIComponent(slug)); } catch (e) {
    $('#app').append(h('p', { style: { padding: '2rem' } }, 'Secteur introuvable : ' + slug + ' — ', h('a', { href: '/edit' }, 'retour')));
    return;
  }
  document.title = data.name + ' — éditeur';

  // ----- état -----
  let uid = 1;
  const S = {
    slug, mtime: data.mtime, name: '', description: '', photos: data.photos, routes: [],
    photoId: null, sel: null, selPt: null, hoverPt: null,
    view: { s: 1, tx: 0, ty: 0 }, undo: [], redo: [], origById: new Map(), savedJSON: '',
    // références : sélection et affichage = interface seulement ; opacité, calage, ajout/retrait = données (historique, enregistrement)
    refOrig: new Map(), refSel: null, refVisible: true, refCompare: false, align: false, calib: null, refKey: null, refT: 0, ptr: null,
    hideLines: false, buf: '', bufTimer: 0, space: false, typing: false, saving: false, extChanged: false, W: 1, H: 1,
  };
  const grades = new Map(); // cotation -> {band,color,text}
  // dernière géométrie calculée par le serveur pour la photo affichée : id de voie -> {d, grade_pos}
  let layout = new Map(), layoutSig = '';
  let inflight = false, queued = false;

  // les références reçues du serveur reçoivent un identifiant local (rid) ; S.refOrig garde leur position dans le YAML
  function wrapPhotos(photos) {
    return photos.map(p => ({
      ...p,
      references: (p.references || []).map((r, i) => {
        const rid = uid++;
        S.refOrig.set(rid, i);
        return { rid, file: r.file, label: r.label || '', url: r.url, w: r.w, h: r.h, opacity: r.opacity, transform: r.transform.slice() };
      }),
    }));
  }
  function loadFrom(d) {
    S.name = d.name; S.description = d.description; S.mtime = d.mtime;
    S.refOrig = new Map(); S.photos = wrapPhotos(d.photos);
    S.refSel = null; S.align = false; S.calib = null;
    S.origById = new Map();
    S.routes = d.routes.map((r, i) => {
      const id = uid++;
      S.origById.set(id, i);
      grades.set(r.grade, { band: r.band, color: r.color, text: r.text });
      return { id, num: r.num, name: r.name, grade: r.grade, description: r.description, openers: r.openers, status: r.status, length: r.length, pitches: r.pitches, band: r.band, color: r.color, text: r.text, line: r.line };
    });
  }
  loadFrom(data);

  const payload = () => ({
    name: S.name, description: S.description,
    routes: S.routes.map(r => ({
      orig: S.origById.has(r.id) ? S.origById.get(r.id) : -1,
      num: r.num, name: r.name, grade: r.grade, description: r.description, openers: r.openers,
      status: r.status, length: r.length || 0, line: r.line,
    })),
    photos: S.photos.map(p => ({
      id: p.id,
      overlay: p.overlay || 'full',
      text_scale: tscale(p),
      references: p.references.map(r => ({
        orig: S.refOrig.has(r.rid) ? S.refOrig.get(r.rid) : -1,
        file: r.file, label: r.label, opacity: r.opacity, transform: r.transform,
      })),
    })),
  });
  // facteurs de taille du texte de la photo (1 par défaut), arrondis comme le serveur
  const r2 = x => Math.round(x * 100) / 100;
  const tscale = p => { const t = p.text_scale || {}; return { grade: r2(t.grade || 1), name: r2(t.name || 1), badge: r2(t.badge || 1) }; };
  // facteurs effectifs : thème (topo.text) × photo
  const effScale = (p, k) => ((topo.text && topo.text[k]) || 1) * (p ? tscale(p)[k] : 1);
  const payloadJSON = () => JSON.stringify(payload());
  S.savedJSON = payloadJSON();
  const dirty = () => payloadJSON() !== S.savedJSON;

  // bande « ? » : couleurs de repli des voies sans cotation connue (fournies par le thème)
  const unknownBand = () => topo.bands.find(b => b.key === '?') || { color: '#cccccc', text: '#000000' };

  const route = id => S.routes.find(r => r.id === id) || null;
  const selRoute = () => route(S.sel);
  const photo = () => S.photos.find(p => p.id === S.photoId) || null;
  S.photoId = (() => {
    const first = S.routes.find(r => r.line && S.photos.some(p => p.id === r.line.photo));
    return first ? first.line.photo : (S.photos[0] && S.photos[0].id) || null;
  })();

  // ----- historique -----
  const snap = () => JSON.stringify({ name: S.name, description: S.description, routes: S.routes, sel: S.sel, refs: S.photos.map(p => [p.id, p.references, p.overlay || 'full', tscale(p)]) });
  function restore(js) {
    const d = JSON.parse(js);
    S.name = d.name; S.description = d.description; S.routes = d.routes;
    for (const [id, refs, ov, ts] of d.refs) { const p = S.photos.find(q => q.id === id); if (p) { p.references = refs; p.overlay = ov; p.text_scale = ts; } }
    S.refKey = null;
    S.sel = S.routes.some(r => r.id === d.sel) ? d.sel : null;
    S.selPt = null; S.hoverPt = null;
    renderAll();
  }
  function pushHistory() {
    S.undo.push(snap());
    if (S.undo.length > 300) S.undo.shift();
    S.redo = [];
    updateStatus();
  }
  function undo() {
    if (!S.undo.length) return toast('Rien à annuler');
    S.redo.push(snap()); restore(S.undo.pop());
  }
  function redo() {
    if (!S.redo.length) return toast('Rien à rétablir');
    S.undo.push(snap()); restore(S.redo.pop());
  }

  // ----- DOM -----
  const app = $('#app');
  const el = {};
  el.status = h('span', { class: 'status' });
  el.save = h('button', { class: 'btn primary', title: 'Enregistrer (Ctrl+S)', onclick: () => save() }, 'Enregistrer');
  el.undo = h('button', { class: 'btn icon', title: 'Annuler (Ctrl+Z)', onclick: undo }, '↶');
  el.redo = h('button', { class: 'btn icon', title: 'Rétablir (Ctrl+Maj+Z)', onclick: redo }, '↷');
  el.photoSel = h('select', { title: 'Photo', onchange: ev => setPhoto(ev.target.value) });
  el.upload = h('input', { type: 'file', accept: 'image/jpeg,image/png', hidden: true, onchange: uploadPhoto });
  el.banner = h('div');
  el.sectorSel = h('select', { title: 'Secteur', onchange: ev => { if (guardLeave()) location.href = '/edit/' + encodeURIComponent(ev.target.value); else ev.target.value = slug; } },
    topo.sectors.map(s => h('option', { value: s.slug, selected: s.slug === slug }, s.name)));

  el.hidden = h('span', { class: 'hiddenflag', hidden: true, title: 'H : afficher les tracés' }, '◌ Tracés masqués (H)');
  el.top = h('div', { class: 'topbar' },
    h('a', { class: 'brand', href: '/edit', title: 'Tous les secteurs', onclick: ev => { if (!guardLeave()) ev.preventDefault(); } }, topo.title),
    el.sectorSel, el.photoSel,
    h('button', { class: 'btn', title: 'Ajouter une photo au secteur', onclick: () => el.upload.click() }, '+ Photo'), el.upload,
    h('span', { class: 'sp' }), el.hidden, el.status, el.undo, el.redo,
    h('a', { class: 'btn', href: previewURL('/secteurs/' + encodeURIComponent(slug) + '.html'), target: '_blank', rel: 'noopener', title: 'Aperçu du site' }, 'Aperçu'),
    el.save,
    h('button', { class: 'btn icon', title: 'Raccourcis (?)', onclick: toggleHelp }, '?'));

  el.img = h('img', { alt: '', draggable: false });
  el.ref = h('img', { class: 'ref', alt: '', draggable: false, onload: () => {
    const r = curRef();
    if (r && !(r.w && r.h)) { r.w = el.ref.naturalWidth; r.h = el.ref.naturalHeight; applyRef(); }
  } });
  el.ov = document.createElementNS(SVGNS, 'svg');
  el.ov.id = 'ov';
  el.world = h('div', { id: 'world' }, el.img, el.ref, el.ov);
  el.zoom = h('span', { class: 'zoom' }, '100%');
  el.bufbox = h('span', { class: 'buf', hidden: true });
  el.hint = h('div', { class: 'hint' });
  el.stageNote = h('div', { class: 'stagenote', hidden: true }, 'Tracés masqués dans le PDF et le site');
  el.empty = h('div', { class: 'empty', hidden: true }, 'Ce secteur n\'a pas de photo : ajoutez-en une avec « + Photo ».');
  el.stage = h('div', { id: 'stage' }, el.world, el.empty,
    h('div', { class: 'hud' },
      h('button', { class: 'btn', title: 'Zoom −', onclick: () => zoomBy(1 / 1.3) }, '−'), el.zoom,
      h('button', { class: 'btn', title: 'Zoom +', onclick: () => zoomBy(1.3) }, '+'),
      h('button', { class: 'btn', title: 'Ajuster à la fenêtre (F)', onclick: fit }, 'Ajuster'), el.bufbox),
    el.hint, el.stageNote);

  // superposition de la photo courante : ce que le PDF et le site dessinent (l'éditeur trace toujours tout)
  el.overlay = h('select', { title: 'Ce que le PDF et le site dessinent sur la photo', onchange: ev => {
    const p = photo(); if (!p) return;
    pushHistory(); p.overlay = ev.target.value; ev.target.blur();
    syncOverlay(); updateStatus();
  } },
    [['full', 'complète'], ['badges', 'pastilles seules'], ['none', 'aucune']].map(([v, t]) => h('option', { value: v }, t)));
  el.overlayNote = h('p', { class: 'note', hidden: true }, 'Tracés masqués dans le PDF et le site');
  el.overlayBox = h('div', { class: 'overlaybox' }, h('label', null, 'Superposition : ', el.overlay), el.overlayNote);
  // taille du texte écrit sur les tracés de la photo courante (facteurs, 1 = taille du thème)
  const TEXT_SLIDERS = [['grade', 'Cotations'], ['name', 'Noms'], ['badge', 'Pastilles']];
  el.tsRows = {};
  el.textBox = h('div', { class: 'textbox' }, h('h3', null, 'Taille du texte'),
    ...TEXT_SLIDERS.map(([k, label]) => {
      const val = h('span', { class: 'val' });
      const inp = h('input', { type: 'range', id: 'f-ts-' + k, min: 0.3, max: 3, step: 0.05, value: 1,
        'aria-label': 'Taille des ' + label.toLowerCase(),
        oninput: ev => {
          const p = photo(); if (!p) return;
          field(() => { p.text_scale = { ...tscale(p), [k]: r2(+ev.target.value) }; });
          syncText();
        } });
      const reset = h('button', { class: 'btn sm', id: 'f-tsr-' + k, title: 'Revenir à 1', onclick: () => {
        const p = photo(); if (!p || tscale(p)[k] === 1) return;
        pushHistory(); p.text_scale = { ...tscale(p), [k]: 1 }; S.typing = false;
        syncText(); renderSvg(); updateStatus();
      } }, '⟲');
      el.tsRows[k] = { inp, val, reset };
      return h('label', null, label + ' ', val, h('span', { class: 'rangerow' }, inp, reset));
    }),
    el.textNote = h('p', { class: 'note', hidden: true }));
  el.sname = h('input', { type: 'text', oninput: ev => field(() => { S.name = ev.target.value; }) });
  el.sdesc = h('textarea', { rows: 3, oninput: ev => field(() => { S.description = ev.target.value; }) });
  el.list = h('ul', { id: 'routes', role: 'listbox', 'aria-label': 'Voies' });
  el.form = h('div', { class: 'form' });
  el.side = h('aside', { class: 'side' },
    h('details', { class: 'sector' }, h('summary', null, 'Secteur'),
      h('label', null, 'Nom', el.sname), h('label', null, 'Description (Markdown)', el.sdesc), el.overlayBox, el.textBox),
    buildRefPanel(),
    h('div', { class: 'listhead' }, h('span', null, 'Voies'),
      h('button', { class: 'btn sm', onclick: addRoute, title: 'Ajouter une voie (après la sélection)' }, '+ Voie')),
    el.list, el.form);

  el.editor = h('div', { class: 'editor' }, el.top, el.banner, h('div', { class: 'main' }, el.stage, el.side));
  app.replaceChildren(el.editor);

  // sélecteur et avertissement de superposition pour la photo courante
  function syncOverlay() {
    const p = photo(), ov = (p && p.overlay) || 'full';
    el.overlayBox.hidden = !p;
    el.overlay.value = ov;
    el.overlayNote.hidden = el.stageNote.hidden = ov === 'full';
  }
  function syncText() {
    const p = photo();
    el.textBox.hidden = !p;
    if (!p) return;
    const ts = tscale(p), th = topo.text || {};
    for (const [k] of TEXT_SLIDERS) {
      const row = el.tsRows[k];
      row.inp.value = ts[k];
      row.val.textContent = '×' + ts[k].toFixed(2);
      row.reset.disabled = ts[k] === 1;
    }
    const mult = TEXT_SLIDERS.filter(([k]) => (th[k] || 1) !== 1).map(([k, l]) => `${l.toLowerCase()} ×${th[k]}`);
    el.textNote.hidden = !mult.length;
    el.textNote.textContent = mult.length ? 'Multipliés par le thème : ' + mult.join(', ') : '';
  }
  // H : masque tous les tracés, pastilles et cotations (affichage seulement, jamais enregistré)
  function toggleHideLines() {
    S.hideLines = !S.hideLines;
    el.hidden.hidden = !S.hideLines;
    renderSvg();
  }

  // ----- état & statut -----
  function updateStatus() {
    const d = dirty();
    el.status.className = 'status ' + (S.saving ? '' : d ? 'dirty' : 'ok');
    el.status.textContent = S.saving ? 'Enregistrement…' : d ? '● Modifications non enregistrées' : '✓ Enregistré';
    el.save.disabled = S.saving || !d;
    el.undo.disabled = !S.undo.length;
    el.redo.disabled = !S.redo.length;
    document.title = (d ? '● ' : '') + S.name + ' — éditeur';
  }
  function guardLeave() { return !dirty() || confirm('Des modifications ne sont pas enregistrées. Quitter quand même ?'); }
  window.addEventListener('beforeunload', ev => { if (dirty()) { ev.preventDefault(); ev.returnValue = ''; } });

  // field : modification d'un champ de formulaire (un seul point d'historique par séance de saisie)
  function field(fn) {
    if (!S.typing) { pushHistory(); S.typing = true; }
    fn();
    renderList(); renderSvg(); updateStatus();
  }
  document.addEventListener('focusout', () => { S.typing = false; });

  // ----- vue (zoom / pan) -----
  function applyView() {
    const v = S.view;
    el.world.style.transform = `translate(${v.tx}px, ${v.ty}px) scale(${v.s})`;
    el.zoom.textContent = Math.round(v.s * 100) + '%';
  }
  function fit() {
    const r = el.stage.getBoundingClientRect();
    // Zone encore sans taille (onglet en arrière-plan, panneau masqué) : on
    // réessaiera dès qu'elle en aura une, sinon le zoom resterait à 0 %.
    if (!(r.width > 0 && r.height > 0 && S.W > 0 && S.H > 0)) { S.needFit = true; return; }
    S.needFit = false;
    const s = Math.min(r.width / S.W, r.height / S.H) * 0.97;
    S.view = { s, tx: (r.width - S.W * s) / 2, ty: (r.height - S.H * s) / 2 };
    applyView(); renderSvg();
  }
  function zoomAt(f, cx, cy) {
    const v = S.view;
    const ns = Math.max(0.02, Math.min(12, v.s * f));
    f = ns / v.s;
    v.tx = cx - (cx - v.tx) * f; v.ty = cy - (cy - v.ty) * f; v.s = ns;
    applyView(); scheduleSvg();
  }
  function zoomBy(f) { const r = el.stage.getBoundingClientRect(); zoomAt(f, r.width / 2, r.height / 2); }
  el.stage.addEventListener('wheel', ev => {
    ev.preventDefault();
    if (S.align && curRef() && (ev.shiftKey || ev.altKey)) {
      // mode Caler : Maj+molette = échelle, Alt+molette = rotation de 0,25°, autour du curseur
      const d = ev.deltaY || ev.deltaX;
      if (!d) return;
      const piv = toNorm(ev);
      if (ev.shiftKey) refEdit('scale', x => setTransform(x, RefMath.scaleAround(x.transform, refG(x), Math.exp(-d * (ev.deltaMode === 1 ? 0.05 : 0.0015)), piv)));
      else refEdit('rot', x => setTransform(x, RefMath.rotateAround(x.transform, refG(x), d > 0 ? 0.25 : -0.25, piv)));
      return;
    }
    const r = el.stage.getBoundingClientRect();
    zoomAt(Math.exp(-ev.deltaY * (ev.deltaMode === 1 ? 0.05 : 0.0015)), ev.clientX - r.left, ev.clientY - r.top);
  }, { passive: false });
  new ResizeObserver(() => { if (S.needFit) fit(); else scheduleSvg(); }).observe(el.stage);
  document.addEventListener('visibilitychange', () => { if (!document.hidden && S.needFit) fit(); });

  function setPhoto(id) {
    S.photoId = id;
    S.refSel = null; S.align = false; S.calib = null;
    const r = selRoute();
    if (r && r.line && r.line.photo !== id) { S.sel = null; S.selPt = null; }
    loadPhoto();
    renderAll();
  }
  function loadPhoto() {
    const p = photo();
    el.empty.hidden = !!p;
    el.photoSel.replaceChildren(...S.photos.map((q, i) => h('option', { value: q.id, selected: q.id === S.photoId }, q.caption ? `${i + 1}. ${q.caption}` : `Photo ${i + 1} (${q.id})`)));
    el.photoSel.hidden = S.photos.length < 2;
    if (!p) { el.img.removeAttribute('src'); return; }
    S.W = p.w || 1000; S.H = p.h || 1000;
    sizeWorld();
    el.img.onload = () => {
      if (!p.w) { S.W = el.img.naturalWidth; S.H = el.img.naturalHeight; sizeWorld(); applyRef(); }
      fit();
    };
    el.img.src = p.url;
    fit();
  }
  function sizeWorld() {
    el.world.style.width = S.W + 'px'; el.world.style.height = S.H + 'px';
    el.ov.setAttribute('viewBox', `0 0 ${S.W} ${S.H}`);
    applyRef();
  }
  const toNorm = ev => {
    const r = el.world.getBoundingClientRect();
    return [(ev.clientX - r.left) / r.width, (ev.clientY - r.top) / r.height];
  };
  const clamp01 = x => Math.max(0, Math.min(1, x));
  const r4 = x => Math.round(x * 1e4) / 1e4;

  // ----- géométrie serveur (lissage + position des cotations) -----
  // La position automatique d'une cotation dépend de toutes les voies de la photo :
  // on redemande donc la géométrie de la photo entière dès qu'un tracé, une pastille,
  // une cotation (texte ou position) change.
  function layoutItems() {
    return S.routes.filter(r => r.line && r.line.photo === S.photoId && r.line.points.length >= 2)
      .map(r => ({ key: String(r.id), points: r.line.points, label: r.line.label || null, grade: r.grade || '', grade_pos: r.line.grade_pos || null,
        name: r.line.name ? (r.name || '') : '', name_at: r.line.name_at || 0, name_side: r.line.name_side || '', name_size: r.line.name_size || 0 }));
  }
  function ensurePaths() {
    if (inflight) { queued = true; return; }
    const lines = layoutItems();
    if (!lines.length) return;
    const text_scale = tscale(photo());
    const sig = JSON.stringify([S.photoId, S.W, S.H, lines, text_scale]);
    if (sig === layoutSig) return;
    inflight = true;
    api('/api/smooth', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ w: S.W, h: S.H, lines, text_scale }) })
      .then(res => { layout = new Map(Object.entries(res)); layoutSig = sig; })
      .catch(e => toast('Lissage : ' + e.message, 'err'))
      .finally(() => { inflight = false; renderSvg(); if (queued) { queued = false; ensurePaths(); } });
  }
  function polyD(l) { return 'M' + l.points.map(p => `${p[0] * S.W} ${p[1] * S.H}`).join(' L'); }
  function pathOf(r) {
    const l = r.line;
    if (l.points.length < 2) return '';
    const g = layout.get(String(r.id));
    return g ? g.d : polyD(l);
  }
  // centre de la cotation : position imposée, sinon celle calculée par le serveur (null tant qu'inconnue)
  function gradePosOf(r) {
    const l = r.line;
    if (l.points.length < 2) return null;
    if (l.grade_pos) return l.grade_pos;
    const g = layout.get(String(r.id));
    return g ? g.grade_pos : null;
  }

  // ----- rendu SVG -----
  let svgQueued = false;
  function scheduleSvg() { if (!svgQueued) { svgQueued = true; requestAnimationFrame(() => { svgQueued = false; renderSvg(); }); } }

  function renderSvg() {
    if (!photo() || S.hideLines) { el.ov.replaceChildren(...(photo() ? calibMarkers(1 / S.view.s) : [])); return; }
    ensurePaths();
    const k = 1 / S.view.s;
    const sel = S.sel;
    const out = [], tags = [];
    const routes = S.routes.filter(r => r.line && r.line.photo === S.photoId && r.line.points.length > 0);
    routes.sort((a, b) => (a.id === sel) - (b.id === sel));
    for (const r of routes) {
      const l = r.line, isSel = r.id === sel, dim = sel != null && !isSel;
      const col = r.color || unknownBand().color;
      const w = isSel ? 4.5 : 3, wh = w + 3;
      const g = sv('g', { opacity: dim ? 0.4 : 1 });
      if (l.points.length >= 2) {
        const d = pathOf(r);
        g.append(
          sv('path', { class: 'hit', 'data-route': r.id, d, 'stroke-width': 16 * k, 'stroke-linecap': 'round' }),
          sv('path', { d, fill: 'none', stroke: '#fff', 'stroke-width': wh * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' }),
          sv('path', {
            'data-line': r.id, d, fill: 'none', stroke: col, 'stroke-width': w * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round',
            'stroke-dasharray': r.status === 'project' ? `${8 * k} ${6 * k}` : null,
          }));
      }
      // relais : points marqués + dernier point
      const rel = new Set(l.belays); rel.add(l.points.length - 1);
      for (const i of rel) {
        const p = l.points[i]; if (!p) continue;
        g.append(sv('circle', { cx: p[0] * S.W, cy: p[1] * S.H, r: (isSel ? 6 : 5) * k, fill: col, stroke: '#fff', 'stroke-width': 2 * k }));
      }
      // pastille numérotée
      const lp = l.label || l.points[0];
      const bsc = effScale(photo(), 'badge');
      const bx = lp[0] * S.W, by = lp[1] * S.H, br = 11 * k * bsc;
      g.append(sv('g', { class: 'badge', 'data-badge': r.id },
        sv('circle', { cx: bx, cy: by, r: br, fill: col, stroke: '#fff', 'stroke-width': 2 * k }),
        sv('text', { x: bx, y: by, fill: r.text || unknownBand().text, 'font-size': (String(r.num).length > 2 ? 9 : 12) * k * bsc }, String(r.num))));
      // cotation écrite sur le tracé : Kalam gras, couleur de la voie, halo blanc (comme le site)
      const gp = gradePosOf(r);
      if (gp) {
        const fs = 0.0175 * S.W * effScale(photo(), 'grade');
        tags.push(sv('g', { class: 'gtag', 'data-gtag': r.id, opacity: dim ? 0.4 : 1 },
          sv('text', {
            x: gp[0] * S.W, y: gp[1] * S.H, fill: col, stroke: '#fff', 'stroke-width': 0.22 * fs,
            'stroke-linejoin': 'round', 'paint-order': 'stroke fill', 'font-size': fs,
          }, r.grade || '?')));
      }
      // nom écrit le long du tracé : textPath sur la ligne de base calculée par le serveur
      const ng = l.name && layout.get(String(r.id));
      if (ng && ng.name_path && r.name) {
        const fs = 0.0175 * S.W * (ng.name_scale || 1), pid = 'ename-' + r.id;
        tags.push(sv('g', { class: 'ntag', 'data-ntag': r.id, opacity: dim ? 0.4 : 1 },
          sv('path', { id: pid, d: ng.name_path, fill: 'none', stroke: 'none' }),
          sv('text', {
            fill: col, stroke: '#fff', 'stroke-width': 0.22 * fs, 'stroke-linejoin': 'round', 'paint-order': 'stroke fill', 'font-size': fs,
          }, sv('textPath', { href: '#' + pid, startOffset: '50%', 'text-anchor': 'middle' }, r.name))));
      }
      if (isSel) {
        l.points.forEach((p, i) => {
          const cx = p[0] * S.W, cy = p[1] * S.H;
          const active = i === S.selPt, hov = i === S.hoverPt, bel = rel.has(i);
          const rr = (active || hov ? 8 : 6) * k;
          g.append(sv('circle', { class: 'pt', 'data-pt': i, cx, cy, r: rr, fill: active ? col : '#fff', stroke: active ? '#fff' : col, 'stroke-width': 2.5 * k }));
          if (bel) g.append(sv('circle', { cx, cy, r: rr + 4 * k, fill: 'none', stroke: '#fff', 'stroke-width': 1.5 * k, 'pointer-events': 'none' }));
        });
      }
      out.push(g);
    }
    el.ov.replaceChildren(...out, ...tags, ...calibMarkers(k));
  }

  // ----- liste & formulaire -----
  function lineTag(r) {
    if (!r.line || r.line.points.length < 2) return h('span', { class: 'tag noline', title: r.line ? 'tracé incomplet (< 2 points)' : 'pas de tracé' }, r.line ? '1 pt' : '∅ pas de tracé');
    if (r.line.photo !== S.photoId) {
      const i = S.photos.findIndex(p => p.id === r.line.photo);
      return h('span', { class: 'tag', title: 'tracée sur une autre photo' }, 'photo ' + (i + 1));
    }
    return null;
  }
  function renderList() {
    el.list.replaceChildren(...S.routes.map(r => h('li', {
      class: r.id === S.sel ? 'sel' : '', role: 'option', 'aria-selected': r.id === S.sel, 'data-id': r.id, title: r.description || '',
      onclick: () => selectRoute(r.id),
    },
      h('span', { class: 'pill', style: { background: r.color, color: r.text } }, r.num),
      h('span', { class: 'nm' }, r.name || '(sans nom)'),
      lineTag(r),
      r.status === 'project' ? h('span', { class: 'tag', title: 'projet' }, 'projet') : null,
      r.status === 'closed' ? h('span', { class: 'tag', title: 'fermée' }, 'fermée') : null,
      h('span', { class: 'gr' }, r.grade || ''))));
    const li = $('li.sel', el.list);
    if (li) li.scrollIntoView({ block: 'nearest' });
  }

  async function fetchGrade(g) {
    if (grades.has(g)) return grades.get(g);
    const info = await api('/api/grade?g=' + encodeURIComponent(g));
    grades.set(g, info);
    return info;
  }
  function applyGrade(r) {
    const g = grades.get(r.grade);
    if (g) { r.band = g.band; r.color = g.color; r.text = g.text; }
  }

  function renderForm() {
    const r = selRoute();
    if (!r) {
      el.form.replaceChildren(h('h3', null, 'Voie'), h('p', { style: { color: 'var(--muted)', margin: '.3rem 0' } },
        'Sélectionnez une voie dans la liste (ou tapez son numéro puis Entrée), puis cliquez sur la photo pour tracer.'),
        h('div', { class: 'actions' }, h('button', { class: 'btn', onclick: addRoute }, '+ Ajouter une voie')));
      return;
    }
    const bind = (prop, conv) => ev => field(() => { r[prop] = conv ? conv(ev.target.value) : ev.target.value; });
    const gbadge = h('span', { class: 'gradebadge', style: { background: r.color } });
    const idx = S.routes.indexOf(r);
    el.form.replaceChildren(...[
      h('h3', null, 'Voie sélectionnée'),
      h('div', { class: 'row' },
        h('label', null, 'Num', h('input', { type: 'text', value: r.num, id: 'f-num', oninput: bind('num') })),
        h('label', null, 'Nom', h('input', { type: 'text', value: r.name, id: 'f-name', oninput: bind('name') })),
        h('label', null, 'Cotation', gbadge, h('input', {
          type: 'text', value: r.grade, id: 'f-grade', oninput: async ev => {
            field(() => { r.grade = ev.target.value.trim(); applyGrade(r); gbadge.style.background = r.color; });
            const asked = r.grade;
            try {
              const g = await fetchGrade(asked);
              if (r.grade !== asked) return; // saisie plus récente
              applyGrade(r); gbadge.style.background = g.color; renderList(); renderSvg();
            } catch (e) { /* ignoré */ }
          },
        }))),
      h('div', { class: 'row2' },
        h('label', null, 'Statut', h('select', { onchange: bind('status') },
          [['', 'normale'], ['project', 'projet'], ['closed', 'fermée']].map(([v, t]) => h('option', { value: v, selected: v === (r.status || '') }, t)))),
        h('label', null, 'Longueur (m)', h('input', { type: 'number', min: 0, step: 1, value: r.length || '', oninput: bind('length', v => parseInt(v, 10) || 0) }))),
      h('label', null, 'Ouvreurs (séparés par des virgules)', h('input', { type: 'text', value: r.openers.join(', '), oninput: bind('openers', v => v.split(',').map(x => x.trim()).filter(Boolean)) })),
      h('label', null, 'Description', h('textarea', { rows: 3, value: r.description, oninput: bind('description') })),
      r.pitches ? h('p', { style: { color: 'var(--muted)', fontSize: '12px' } }, `${r.pitches} longueur(s) définie(s) dans le YAML (conservées).`) : null,
      r.line ? nameControls(r) : null,
      h('div', { class: 'actions' },
        h('button', { class: 'btn sm', onclick: () => moveRoute(-1), disabled: idx === 0, title: 'Monter' }, '↑'),
        h('button', { class: 'btn sm', onclick: () => moveRoute(1), disabled: idx === S.routes.length - 1, title: 'Descendre' }, '↓'),
        h('button', { class: 'btn sm', onclick: addRoute }, '+ Voie'),
        r.line && r.line.label ? h('button', { class: 'btn sm', onclick: resetLabel, title: 'Remettre la pastille au pied de la voie' }, 'Pastille ⟲') : null,
        r.line ? h('button', { class: 'btn sm', id: 'f-gradeauto', onclick: resetGradePos, disabled: !r.line.grade_pos, title: 'Remettre la cotation à sa position automatique (G)' }, 'Cotation : position auto') : null,
        r.line ? h('button', { class: 'btn sm', onclick: clearLine }, 'Effacer le tracé') : null,
        h('button', { class: 'btn sm danger', onclick: deleteRoute }, 'Supprimer la voie'))].filter(Boolean));
  }
  // nom de la voie écrit le long du tracé : case, côté, position (name_at)
  function nameControls(r) {
    const l = r.line;
    const on = h('input', { type: 'checkbox', id: 'f-nameon', checked: !!l.name, onchange: ev => {
      field(() => { l.name = ev.target.checked; });
      side.disabled = at.disabled = size.disabled = sizeReset.disabled = !l.name;
    } });
    const side = h('select', { id: 'f-nameside', disabled: !l.name, onchange: ev => field(() => { l.name_side = ev.target.value === 'left' ? '' : ev.target.value; }) },
      [['left', 'à gauche du trait'], ['right', 'à droite du trait'], ['on', 'sur le trait']].map(([v, t]) => h('option', { value: v, selected: v === (l.name_side || 'left') }, t)));
    const at = h('input', { type: 'range', id: 'f-nameat', min: 0.05, max: 0.95, step: 0.01, value: l.name_at || 0.62, disabled: !l.name,
      oninput: ev => field(() => { l.name_at = r4(+ev.target.value); }) });
    // taille du nom : facteur propre à la voie (1 = pas de réglage), multiplié par thème et photo
    const sizeVal = h('span', { class: 'val' }, '×' + (l.name_size || 1).toFixed(2));
    const size = h('input', { type: 'range', id: 'f-namesize', min: 0.3, max: 3, step: 0.05, value: l.name_size || 1, disabled: !l.name,
      'aria-label': 'Taille du nom',
      oninput: ev => field(() => { const v = r2(+ev.target.value); l.name_size = v === 1 ? null : v; sizeVal.textContent = '×' + v.toFixed(2); sizeReset.disabled = !l.name || !l.name_size; }) });
    const sizeReset = h('button', { class: 'btn sm', id: 'f-namesizer', title: 'Revenir à 1', disabled: !l.name || !l.name_size, onclick: () => {
      pushHistory(); S.typing = false; l.name_size = null; size.value = 1; sizeVal.textContent = '×1.00'; sizeReset.disabled = true; renderSvg(); updateStatus();
    } }, '⟲');
    return h('div', { class: 'namebox' },
      h('label', { class: 'inline' }, on, 'Nom le long du tracé'),
      h('div', { class: 'row2' },
        h('label', null, 'Côté', side),
        h('label', null, 'Position (glisser le nom aussi)', at)),
      h('label', null, 'Taille du nom ', sizeVal, h('span', { class: 'rangerow' }, size, sizeReset)));
  }
  function renderAll() {
    el.sname.value = S.name; el.sdesc.value = S.description;
    refSync(); syncOverlay(); syncText();
    renderList(); renderForm(); renderSvg(); updateHint(); updateStatus();
  }
  function updateHint() {
    const r = selRoute();
    el.hint.classList.toggle('mode', !!(S.align || S.calib));
    if (S.calib) { el.hint.textContent = CALIB_STEPS[S.calib.step] + ' — Échap : annuler'; return; }
    if (S.align) { el.hint.textContent = 'Caler : glisser = déplacer · Maj+molette = échelle · Alt+molette ou , . = rotation · Échap : quitter'; return; }
    el.hint.textContent = !r ? 'Sélectionnez une voie : liste, ou numéro + Entrée, ou Alt-clic sur son tracé'
      : (!r.line || !r.line.points.length) ? `Voie ${r.num} : cliquez sur la photo du pied vers le sommet`
        : 'Clic : ajouter · Maj-clic : insérer · glisser : déplacer · clic droit : retirer · B : relais';
  }

  // ----- actions sur les voies -----
  function selectRoute(id) {
    S.sel = id; S.selPt = null; S.hoverPt = null;
    const r = selRoute();
    if (r && r.line && r.line.photo !== S.photoId && S.photos.some(p => p.id === r.line.photo)) { S.photoId = r.line.photo; loadPhoto(); }
    renderList(); renderForm(); renderSvg(); updateHint();
  }
  function deselect() { S.sel = null; S.selPt = null; renderList(); renderForm(); renderSvg(); updateHint(); }

  function nextNum() {
    const used = new Set(S.routes.map(r => r.num));
    const ints = S.routes.map(r => parseInt(r.num, 10)).filter(n => !isNaN(n));
    let n = (ints.length ? Math.max(...ints) : 0) + 1;
    while (used.has(String(n))) n++;
    return String(n);
  }
  function addRoute() {
    pushHistory();
    const nr = { id: uid++, num: nextNum(), name: 'Nouvelle voie', grade: '', description: '', openers: [], status: '', length: 0, pitches: 0, band: '?', color: unknownBand().color, text: unknownBand().text, line: null };
    applyGrade(nr);
    const i = S.routes.findIndex(r => r.id === S.sel);
    S.routes.splice(i >= 0 ? i + 1 : S.routes.length, 0, nr);
    selectRoute(nr.id);
    updateStatus();
    const inp = $('#f-name'); if (inp) { inp.focus(); inp.select(); }
  }
  function deleteRoute() {
    const r = selRoute(); if (!r) return;
    if (!confirm(`Supprimer la voie « ${r.num} — ${r.name} » ?`)) return;
    pushHistory();
    S.routes = S.routes.filter(x => x.id !== r.id);
    deselect(); updateStatus();
  }
  function moveRoute(d) {
    const i = S.routes.findIndex(r => r.id === S.sel), j = i + d;
    if (i < 0 || j < 0 || j >= S.routes.length) return;
    pushHistory();
    [S.routes[i], S.routes[j]] = [S.routes[j], S.routes[i]];
    renderList(); renderForm(); updateStatus();
  }
  function clearLine() { const r = selRoute(); if (!r) return; pushHistory(); r.line = null; S.selPt = null; renderAll(); }
  function resetGradePos() {
    const r = selRoute();
    if (!r || !r.line || !r.line.grade_pos) return;
    pushHistory(); r.line.grade_pos = null; renderAll();
  }
  function resetLabel() { const r = selRoute(); if (!r || !r.line) return; pushHistory(); r.line.label = null; renderAll(); }

  // ----- actions sur les points -----
  function ensureLine(r) {
    if (!r.line) r.line = { photo: S.photoId, points: [], belays: [], label: null, grade_pos: null };
    return r.line;
  }
  function addPoint(ev, shift) {
    const r = selRoute();
    if (!r) return toast('Sélectionnez d\'abord une voie');
    const [x, y] = toNorm(ev);
    if (x < 0 || x > 1 || y < 0 || y > 1) return;
    const l = r.line;
    if (l && l.points.length && l.photo !== S.photoId) return toast('Le tracé de cette voie est sur une autre photo', 'warn');
    pushHistory();
    const line = ensureLine(r);
    line.photo = S.photoId;
    const p = [r4(x), r4(y)];
    let at = line.points.length;
    if (shift && line.points.length >= 2) {
      let best = Infinity;
      for (let i = 0; i < line.points.length - 1; i++) {
        const d = distSeg(x * S.W, y * S.H, line.points[i][0] * S.W, line.points[i][1] * S.H, line.points[i + 1][0] * S.W, line.points[i + 1][1] * S.H);
        if (d < best) { best = d; at = i + 1; }
      }
    }
    line.points.splice(at, 0, p);
    line.belays = line.belays.map(b => (b >= at ? b + 1 : b));
    S.selPt = at;
    renderList(); renderSvg(); updateStatus(); updateHint();
  }
  function distSeg(px, py, ax, ay, bx, by) {
    const dx = bx - ax, dy = by - ay, L = dx * dx + dy * dy;
    const t = L ? Math.max(0, Math.min(1, ((px - ax) * dx + (py - ay) * dy) / L)) : 0;
    return Math.hypot(px - (ax + t * dx), py - (ay + t * dy));
  }
  function removePoint(i) {
    const r = selRoute();
    if (!r || !r.line || i == null || !r.line.points[i]) return;
    pushHistory();
    const l = r.line;
    l.points.splice(i, 1);
    l.belays = l.belays.filter(b => b !== i).map(b => (b > i ? b - 1 : b));
    if (!l.points.length) r.line = null;
    S.selPt = null; S.hoverPt = null;
    renderList(); renderSvg(); updateStatus(); updateHint();
  }
  function toggleBelay(i) {
    const r = selRoute();
    if (!r || !r.line || i == null || !r.line.points[i]) return toast('Survolez ou sélectionnez un point de la voie');
    if (i === r.line.points.length - 1) return toast('Le dernier point est toujours un relais');
    pushHistory();
    const l = r.line;
    l.belays = l.belays.includes(i) ? l.belays.filter(b => b !== i) : [...l.belays, i].sort((a, b) => a - b);
    renderSvg(); updateStatus();
  }

  // ----- pointeur -----
  let down = null;
  const panning = () => S.space;
  el.stage.addEventListener('contextmenu', ev => {
    ev.preventDefault();
    if (S.align || S.calib) return;
    const pt = ev.target.closest && ev.target.closest('[data-pt]');
    if (pt) removePoint(+pt.dataset.pt);
  });
  el.stage.addEventListener('pointerdown', ev => {
    if (!photo()) return;
    if (ev.button === 2) return;
    el.stage.setPointerCapture(ev.pointerId);
    down = { x: ev.clientX, y: ev.clientY, moved: false, target: ev.target, shift: ev.shiftKey, alt: ev.altKey || ev.ctrlKey || ev.metaKey, type: 'bg', ev };
    if (ev.button === 1 || (ev.button === 0 && panning())) {
      ev.preventDefault();
      down.type = 'pan'; down.tx = S.view.tx; down.ty = S.view.ty;
      el.stage.classList.add('panning');
      return;
    }
    if (ev.button !== 0) { down = null; return; }
    if (S.calib) { down.type = 'calib'; return; } // le clic est traité au relâchement
    if (S.align && curRef()) { down.type = 'align'; down.t0 = curRef().transform.slice(); down.p0 = toNorm(ev); return; }
    const t = ev.target.closest ? ev.target : ev.target.parentNode;
    const pt = t.closest('[data-pt]'), bd = t.closest('[data-badge]'), gt = t.closest('[data-gtag]'), nt = t.closest('[data-ntag]');
    if (nt) { down.type = 'ntag'; down.id = +nt.dataset.ntag; }
    else if (pt) { down.type = 'pt'; down.idx = +pt.dataset.pt; S.selPt = down.idx; renderSvg(); }
    else if (bd) { down.type = 'badge'; down.id = +bd.dataset.badge; }
    else if (gt) { down.type = 'gtag'; down.id = +gt.dataset.gtag; }
  });
  el.stage.addEventListener('pointermove', ev => {
    S.ptr = photo() ? toNorm(ev) : null;
    if (!down) {
      const pt = ev.target.closest && ev.target.closest('[data-pt]');
      const i = pt ? +pt.dataset.pt : null;
      if (i !== S.hoverPt) { S.hoverPt = i; renderSvg(); }
      return;
    }
    const dx = ev.clientX - down.x, dy = ev.clientY - down.y;
    if (!down.moved && Math.hypot(dx, dy) > 3) {
      down.moved = true;
      if (down.type === 'pt' || down.type === 'badge' || down.type === 'gtag' || down.type === 'ntag' || down.type === 'align') { pushHistory(); S.refKey = null; }
    }
    if (!down.moved) return;
    if (down.type === 'pan') {
      S.view.tx = down.tx + dx; S.view.ty = down.ty + dy; applyView();
    } else if (down.type === 'align') {
      const r = curRef(); if (!r) return;
      const [x, y] = toNorm(ev);
      r.transform = [r4(down.t0[0] + x - down.p0[0]), r4(down.t0[1] + y - down.p0[1]), down.t0[2], down.t0[3]];
      applyRef(); renderRefPanel(); updateStatus();
    } else if (down.type === 'pt') {
      const r = selRoute(); if (!r || !r.line) return;
      const [x, y] = toNorm(ev);
      r.line.points[down.idx] = [r4(clamp01(x)), r4(clamp01(y))];
      scheduleSvg(); updateStatus();
    } else if (down.type === 'badge') {
      const r = route(down.id); if (!r || !r.line) return;
      const [x, y] = toNorm(ev);
      r.line.label = [r4(clamp01(x)), r4(clamp01(y))];
      scheduleSvg(); updateStatus();
    } else if (down.type === 'ntag') {
      const r = route(down.id); if (!r || !r.line) return;
      const f = fractionOnLine(r, toNorm(ev));
      if (f != null) { r.line.name_at = r4(Math.max(0.05, Math.min(0.95, f))); scheduleSvg(); updateStatus(); syncNameAt(r); }
    } else if (down.type === 'gtag') {
      const r = route(down.id); if (!r || !r.line) return;
      const [x, y] = toNorm(ev);
      r.line.grade_pos = [r4(clamp01(x)), r4(clamp01(y))];
      scheduleSvg(); updateStatus();
    }
  });
  // fraction (0..1) de la longueur du tracé lissé la plus proche du point normalisé p :
  // on projette sur le chemin affiché (le navigateur sait mesurer un chemin SVG ; la
  // géométrie, elle, reste calculée par le serveur).
  function fractionOnLine(r, p) {
    const path = el.ov.querySelector('path[data-line="' + r.id + '"]');
    if (!path || !path.getTotalLength) return null;
    const total = path.getTotalLength();
    if (!(total > 0)) return null;
    const x = p[0] * S.W, y = p[1] * S.H;
    let best = 0, bd = Infinity;
    const n = 400;
    for (let i = 0; i <= n; i++) {
      const q = path.getPointAtLength(total * i / n);
      const d = (q.x - x) ** 2 + (q.y - y) ** 2;
      if (d < bd) { bd = d; best = i / n; }
    }
    return best;
  }
  function syncNameAt(r) { const i = $('#f-nameat'); if (i && r.line.name_at) i.value = r.line.name_at; }
  const endPointer = ev => {
    el.stage.classList.remove('panning');
    const d = down; down = null;
    if (!d) return;
    if (d.type === 'pt') { renderSvg(); updateHint(); return; }
    if (d.type === 'badge' || d.type === 'gtag' || d.type === 'ntag') {
      if (!d.moved) selectRoute(d.id); else { renderForm(); renderSvg(); }
      return;
    }
    if (d.type === 'align') return;
    if (d.type === 'calib') { if (!d.moved) calibClick(d.ev); return; }
    if (d.type === 'pan' || d.moved) return;
    // clic sur le fond ou sur un tracé
    const t = d.target.closest ? d.target : d.target.parentNode;
    const hit = t.closest('[data-route]');
    if (hit && (S.sel == null || d.alt)) { selectRoute(+hit.dataset.route); return; }
    if (S.hideLines) return toast('Tracés masqués (H) : appuyez sur H pour les afficher', 'warn');
    if (S.sel == null) return toast('Sélectionnez d\'abord une voie (liste ou numéro + Entrée)');
    addPoint(d.ev, d.shift);
  };
  el.stage.addEventListener('pointerup', endPointer);
  el.stage.addEventListener('pointercancel', () => { down = null; el.stage.classList.remove('panning'); });
  el.stage.addEventListener('pointerleave', () => { if (S.hoverPt != null && !down) { S.hoverPt = null; renderSvg(); } });

  // ----- clavier -----
  function setBuf(b) {
    S.buf = b;
    clearTimeout(S.bufTimer);
    el.bufbox.hidden = !b;
    el.bufbox.textContent = '→ ' + b;
    if (b) S.bufTimer = setTimeout(() => setBuf(''), 3000);
  }
  const endCompare = () => { if (S.refCompare) { S.refCompare = false; applyRef(); } };
  document.addEventListener('keyup', ev => {
    if (ev.code === 'Space') { S.space = false; el.stage.classList.remove('pan'); }
    if (ev.key === 'c' || ev.key === 'C') endCompare();
  });
  window.addEventListener('blur', () => { S.space = false; el.stage.classList.remove('pan'); endCompare(); });
  document.addEventListener('keydown', ev => {
    const mod = ev.ctrlKey || ev.metaKey;
    const k = ev.key;
    if (mod && (k === 's' || k === 'S')) { ev.preventDefault(); save(); return; }
    if (ev.key === 'Escape' && $('.modal')) { closeHelp(); return; }
    if (isTyping(ev.target)) { if (k === 'Escape') ev.target.blur(); return; }
    if (mod && (k === 'z' || k === 'Z')) { ev.preventDefault(); ev.shiftKey ? redo() : undo(); return; }
    if (mod && (k === 'y' || k === 'Y')) { ev.preventDefault(); redo(); return; }
    // [ et ] : sur clavier AZERTY ils s'obtiennent avec AltGr (Ctrl+Alt)
    if ((k === '[' || k === ']') && !ev.metaKey && !(ev.ctrlKey && !ev.altKey)) { ev.preventDefault(); stepOpacity(k === ']' ? 0.1 : -0.1); return; }
    if (mod || ev.altKey) return;
    if (ev.code === 'Space') { ev.preventDefault(); S.space = true; el.stage.classList.add('pan'); return; }
    if (k === '?') { toggleHelp(); return; }
    if (k === 'Escape') {
      if (S.calib || S.align) { leaveModes(); return; }
      if (S.buf) setBuf(''); else if (S.selPt != null) { S.selPt = null; renderSvg(); } else if (S.sel != null) deselect();
      return;
    }
    if (k === 'Enter') {
      if (S.buf) {
        const q = S.buf.toLowerCase();
        const r = S.routes.find(x => String(x.num).toLowerCase() === q);
        setBuf('');
        if (r) selectRoute(r.id); else toast('Pas de voie numéro ' + q);
      }
      return;
    }
    if (k === 'Backspace' && S.buf) { ev.preventDefault(); setBuf(S.buf.slice(0, -1)); return; }
    if (S.hideLines && (k === 'Delete' || k === 'Backspace' || k === 'b' || k === 'B' || k === 'g' || k === 'G')) {
      ev.preventDefault(); return toast('Tracés masqués (H) : appuyez sur H pour les afficher', 'warn');
    }
    if (k === 'Delete' || k === 'Backspace') {
      ev.preventDefault();
      removePoint(S.hoverPt != null ? S.hoverPt : S.selPt);
      return;
    }
    if (k === 'ArrowDown' || k === 'ArrowUp') {
      ev.preventDefault();
      if (!S.routes.length) return;
      const i = S.routes.findIndex(r => r.id === S.sel);
      const j = i < 0 ? (k === 'ArrowDown' ? 0 : S.routes.length - 1) : Math.max(0, Math.min(S.routes.length - 1, i + (k === 'ArrowDown' ? 1 : -1)));
      selectRoute(S.routes[j].id);
      return;
    }
    if (/^[0-9]$/.test(k) || (S.buf && /^[a-zA-Z'’]$/.test(k))) { setBuf(S.buf + k); return; }
    if (k === 'v' || k === 'V') { toggleRefVisible(); return; }
    if (k === 'h' || k === 'H') { toggleHideLines(); return; }
    if (k === 'a' || k === 'A') { toggleAlign(); return; }
    if ((k === 'c' || k === 'C') && curRef()) { if (!S.refCompare) { S.refCompare = true; applyRef(); } return; }
    if (S.align && (k === ',' || k === '.')) { rotateKey(k === '.' ? 0.25 : -0.25); return; }
    if (k === 'g' || k === 'G') { resetGradePos(); return; }
    if (k === 'b' || k === 'B') { toggleBelay(S.hoverPt != null ? S.hoverPt : S.selPt); return; }
    if (k === 'f' || k === 'F') { fit(); return; }
    if (k === '+' || k === '=') { zoomBy(1.3); return; }
    if (k === '-') { zoomBy(1 / 1.3); return; }
  });

  // ----- images de référence (calques de calage) -----
  const CALIB_STEPS = [
    'Calage 2 points (1/4) : cliquez le point A sur la RÉFÉRENCE',
    'Calage 2 points (2/4) : cliquez le MÊME point A sur la PHOTO',
    'Calage 2 points (3/4) : cliquez le point B sur la RÉFÉRENCE',
    'Calage 2 points (4/4) : cliquez le MÊME point B sur la PHOTO',
  ];
  const curRef = () => { const p = photo(); return (p && S.refSel != null && p.references.find(r => r.rid === S.refSel)) || null; };
  const refG = r => ({ W: S.W, H: S.H, aspect: (r.w && r.h) ? r.w / r.h : 1 });
  const refName = (r, i) => r.label || (r.file.split('/').pop() || `Référence ${i + 1}`);

  // dessine la référence sous les tracés, dans le même conteneur zoom/pan (la photo)
  function applyRef() {
    const r = curRef();
    if (!r || !(S.refVisible || S.refCompare)) { el.ref.style.display = 'none'; return; }
    if (el.ref.dataset.rid !== String(r.rid)) { el.ref.dataset.rid = r.rid; el.ref.src = r.url; }
    const g = refG(r), h2 = g.W / g.aspect, t = r.transform;
    Object.assign(el.ref.style, {
      display: 'block', width: g.W + 'px', height: h2 + 'px',
      transform: `translate(${t[0] * g.W + (t[2] - 1) * g.W / 2}px, ${t[1] * g.H + (t[2] - 1) * h2 / 2}px) rotate(${t[3]}deg) scale(${t[2]})`,
      opacity: S.refCompare ? 1 : r.opacity,
    });
  }
  // sortie des modes si plus de référence sélectionnée, puis rafraîchissement
  function refSync() {
    if (!curRef()) { S.align = false; S.calib = null; }
    el.stage.classList.toggle('aligning', S.align);
    applyRef(); renderRefPanel();
  }
  function refChanged() { refSync(); renderSvg(); updateHint(); updateStatus(); }
  // modification d'une référence ; les modifications successives du même champ (< 0,8 s) forment un seul pas d'historique
  function refEdit(key, fn) {
    const r = curRef(); if (!r) return;
    const now = Date.now();
    if (S.refKey !== key || now - S.refT > 800) pushHistory();
    S.refKey = key; S.refT = now;
    fn(r);
    applyRef(); renderRefPanel(); renderSvg(); updateStatus();
  }
  const setT = (r, i, v) => { const t = r.transform.slice(); t[i] = v; r.transform = t; };
  const setTransform = (r, t) => { r.transform = RefMath.round(t); };

  function buildRefPanel() {
    const num = (i, label, step, min) => {
      const inp = h('input', { type: 'number', step, min, title: label, oninput: ev => {
        const v = parseFloat(ev.target.value);
        if (!isFinite(v) || (i === 2 && v < 0.02)) return;
        refEdit('t' + i, r => setT(r, i, i === 3 ? Math.round(v * 100) / 100 : Math.round(v * 1e4) / 1e4));
      } });
      el['refT' + i] = inp;
      return h('label', null, label, inp);
    };
    el.refSel = h('select', { title: 'Référence affichée', onchange: ev => { S.refSel = ev.target.value === '' ? null : +ev.target.value; if (S.refSel != null) S.refVisible = true; ev.target.blur(); refChanged(); } });
    el.refLabel = h('input', { type: 'text', placeholder: 'Libellé (facultatif)', oninput: ev => refEdit('label', r => { r.label = ev.target.value; }) });
    el.refOp = h('input', { type: 'range', min: 0, max: 1, step: 0.05, title: 'Opacité ([ et ])', oninput: ev => refEdit('opacity', r => { r.opacity = Math.round(ev.target.value * 100) / 100; }), onchange: ev => ev.target.blur() });
    el.refOpVal = h('span', { class: 'val' });
    el.refShow = h('input', { type: 'checkbox', checked: true, onchange: ev => { S.refVisible = ev.target.checked; ev.target.blur(); refChanged(); } });
    el.refAlign = h('button', { class: 'btn sm', title: 'Caler : glisser pour déplacer la référence (A)', onclick: toggleAlign }, 'Caler');
    el.refCalib = h('button', { class: 'btn sm', title: 'Calage sur 2 points correspondants', onclick: startCalib }, 'Calage 2 points');
    el.refReset = h('button', { class: 'btn sm', title: 'Remettre le calage à l\'identité', onclick: resetRef }, 'Réinitialiser');
    el.refDel = h('button', { class: 'btn sm danger', title: 'Retirer cette référence du secteur (le fichier image est conservé)', onclick: removeRef }, 'Retirer');
    el.refFile = h('input', { type: 'file', accept: 'image/jpeg,image/png', hidden: true, onchange: uploadRef });
    el.refImport = h('button', { class: 'btn sm', onclick: () => { if (!photo()) return toast('Ce secteur n\'a pas de photo', 'warn'); el.refFile.click(); } }, 'Importer une référence');
    el.refBox = h('details', { class: 'sector refpanel' }, h('summary', null, 'Référence'), h('div', { class: 'refbody' },
      h('label', null, 'Affichée', el.refSel),
      h('label', { class: 'inline' }, el.refShow, 'Visible (V) · maintenir C : 100 %'),
      h('label', null, 'Libellé', el.refLabel),
      h('label', null, 'Opacité ', el.refOpVal, el.refOp),
      h('div', { class: 'row4' }, num(0, 'dx', 0.001), num(1, 'dy', 0.001), num(2, 'échelle', 0.01, 0.02), num(3, 'rot. °', 0.25)),
      h('div', { class: 'actions' }, el.refAlign, el.refCalib, el.refReset),
      h('div', { class: 'actions' }, el.refImport, el.refDel), el.refFile));
    return el.refBox;
  }
  function renderRefPanel() {
    const p = photo(), r = curRef(), refs = p ? p.references : [];
    const sig = refs.map(x => x.rid + ':' + refName(x, 0)).join('|') + '#' + S.refSel;
    if (el.refSel.dataset.sig !== sig) {
      el.refSel.replaceChildren(h('option', { value: '' }, 'Aucune'), ...refs.map((x, i) => h('option', { value: x.rid }, refName(x, i))));
      el.refSel.dataset.sig = sig;
    }
    el.refSel.value = S.refSel == null ? '' : String(S.refSel);
    const setVal = (inp, v) => { if (document.activeElement !== inp) inp.value = v; };
    setVal(el.refLabel, r ? r.label : '');
    setVal(el.refOp, r ? r.opacity : 0.5);
    el.refOpVal.textContent = r ? Math.round(r.opacity * 100) + ' %' : '';
    el.refShow.checked = S.refVisible;
    for (let i = 0; i < 4; i++) setVal(el['refT' + i], r ? r.transform[i] : '');
    for (const c of [el.refLabel, el.refOp, el.refShow, el.refAlign, el.refCalib, el.refReset, el.refDel, el.refT0, el.refT1, el.refT2, el.refT3]) c.disabled = !r;
    el.refImport.disabled = !p;
    el.refAlign.classList.toggle('active', S.align);
    el.refCalib.classList.toggle('active', !!S.calib);
    if (refs.length && !el.refBox.dataset.seen) { el.refBox.open = true; el.refBox.dataset.seen = '1'; }
  }
  function needRef() { if (curRef()) return true; toast('Choisissez ou importez d\'abord une référence (panneau « Référence »)', 'warn'); return false; }
  function toggleAlign() {
    if (S.align) { S.align = false; refChanged(); return; }
    if (!needRef()) return;
    S.align = true; S.calib = null; S.refVisible = true; refChanged();
  }
  function startCalib() {
    if (S.calib) { S.calib = null; refChanged(); return; }
    if (!needRef()) return;
    S.calib = { step: 0, pts: [] }; S.align = false; S.refVisible = true; refChanged();
  }
  function leaveModes() { S.align = false; S.calib = null; refChanged(); }
  function resetRef() { if (!curRef()) return; pushHistory(); S.refKey = null; curRef().transform = RefMath.IDENTITY.slice(); refChanged(); }
  function removeRef() {
    const r = curRef(); if (!r) return;
    if (!confirm(`Retirer la référence « ${refName(r, 0)} » de ce secteur ?\nLe fichier image n'est pas supprimé.`)) return;
    pushHistory(); S.refKey = null;
    const p = photo(); p.references = p.references.filter(x => x.rid !== r.rid);
    S.refSel = null; refChanged();
  }
  function stepOpacity(d) {
    const r = curRef(); if (!r) return;
    S.refVisible = true;
    refEdit('opacity', x => { x.opacity = Math.max(0, Math.min(1, Math.round((x.opacity + d) * 100) / 100)); });
  }
  function toggleRefVisible() {
    const p = photo();
    if (!p || !p.references.length) return toast('Aucune référence pour cette photo : « Importer une référence »', 'warn');
    if (!curRef()) { S.refSel = p.references[0].rid; S.refVisible = true; } else S.refVisible = !S.refVisible;
    refChanged();
  }
  function rotateKey(d) {
    const r = curRef(); if (!r) return;
    const piv = S.ptr && S.ptr[0] >= 0 && S.ptr[0] <= 1 && S.ptr[1] >= 0 && S.ptr[1] <= 1 ? S.ptr : [0.5, 0.5];
    refEdit('rot', x => setTransform(x, RefMath.rotateAround(x.transform, refG(x), d, piv)));
  }
  // marqueurs temporaires du calage 2 points : carrés orange = points de la référence, ronds cyan = points de la photo
  function calibMarkers(k) {
    const r = curRef();
    if (!S.calib || !r) return [];
    const g = refG(r), out = [];
    const pos = S.calib.pts.map(pt => pt.ref ? RefMath.toPhoto(r.transform, g, pt.ref) : pt.photo);
    for (let i = 0; i + 1 < pos.length; i += 2) {
      out.push(sv('line', {
        x1: pos[i][0] * S.W, y1: pos[i][1] * S.H, x2: pos[i + 1][0] * S.W, y2: pos[i + 1][1] * S.H,
        stroke: '#fff', 'stroke-width': 2 * k, 'stroke-dasharray': `${6 * k} ${4 * k}`, 'pointer-events': 'none',
      }));
    }
    pos.forEach((p, i) => {
      const isRef = i % 2 === 0, x = p[0] * S.W, y = p[1] * S.H, rr = 9 * k, col = isRef ? '#ff8a00' : '#00c8e0';
      out.push(isRef
        ? sv('rect', { x: x - rr, y: y - rr, width: 2 * rr, height: 2 * rr, fill: 'none', stroke: col, 'stroke-width': 3 * k, 'pointer-events': 'none' })
        : sv('circle', { cx: x, cy: y, r: rr, fill: 'none', stroke: col, 'stroke-width': 3 * k, 'pointer-events': 'none' }));
      out.push(sv('text', {
        x: x + 14 * k, y: y - 14 * k, fill: col, stroke: '#000', 'stroke-width': 3 * k,
        'paint-order': 'stroke', 'font-size': 16 * k, 'pointer-events': 'none',
      }, i < 2 ? 'A' : 'B'));
    });
    return out;
  }
  function calibClick(ev) {
    const r = curRef(), st = S.calib; if (!r || !st) return;
    const p = toNorm(ev);
    st.pts.push(st.step % 2 === 0 ? { ref: RefMath.toRef(r.transform, refG(r), p) } : { photo: p });
    st.step++;
    if (st.step < 4) { refChanged(); return; }
    const t = RefMath.align(st.pts[0].ref, st.pts[2].ref, st.pts[1].photo, st.pts[3].photo, refG(r));
    if (!t) { S.calib = { step: 0, pts: [] }; refChanged(); return toast('Calage impossible : les deux points sont confondus', 'err'); }
    pushHistory(); S.refKey = null;
    setTransform(r, t);
    S.calib = null; refChanged();
    toast(`Calage appliqué : échelle ${r.transform[2]}, rotation ${r.transform[3]}°`);
  }

  async function uploadRef(ev) {
    const f = ev.target.files[0]; ev.target.value = '';
    const p = photo();
    if (!f || !p) return;
    const fd = new FormData();
    fd.append('kind', 'reference'); fd.append('mtime', String(S.mtime)); fd.append('file', f);
    try {
      toast('Envoi de ' + f.name + '…');
      const res = await api('/api/sector/' + encodeURIComponent(slug) + '/photo', { method: 'POST', body: fd });
      pushHistory(); S.refKey = null;
      const r = { rid: uid++, file: res.file, label: f.name.replace(/\.[^.]+$/, ''), url: res.url, w: res.w, h: res.h, opacity: res.opacity, transform: res.transform.slice() };
      p.references.push(r);
      S.refSel = r.rid; S.refVisible = true;
      refChanged();
      toast('Référence ajoutée : enregistrez pour la conserver');
    } catch (e) {
      if (e.status === 409) conflict(e.message); else toast('Envoi impossible : ' + e.message, 'err');
    }
  }

  // ----- aide -----
  function closeHelp() { const m = $('.modal'); if (m) m.remove(); }
  function toggleHelp() {
    if ($('.modal')) return closeHelp();
    const rows = [
      ['Clic sur la photo', 'ajouter un point à la voie sélectionnée (du pied au sommet)'],
      ['Maj + clic', 'insérer un point sur le segment le plus proche'],
      ['Glisser un point', 'le déplacer'],
      ['Clic droit · Suppr · Retour arrière', 'retirer le point survolé (ou sélectionné)'],
      ['B', 'relais (oui/non) sur le point survolé ou sélectionné'],
      ['Glisser la pastille', 'déplacer le numéro (label)'],
      ['Glisser la cotation', 'déplacer la cotation écrite sur le tracé (grade_pos)'],
      ['Glisser le nom', 'faire glisser le nom écrit le long du tracé (name_at)'],
      ['G', 'cotation de la voie sélectionnée : retour à la position automatique'],
      ['Numéro puis Entrée', 'sélectionner une voie (ex. 12 ↵)'],
      ['↑ / ↓', 'voie précédente / suivante'],
      ['Alt + clic sur un tracé', 'sélectionner cette voie'],
      ['Échap', 'désélectionner point, puis voie'],
      ['Molette', 'zoom autour du curseur'],
      ['Espace + glisser · bouton du milieu', 'déplacer la photo'],
      ['F · + · −', 'ajuster · zoomer · dézoomer'],
      ['H', 'masquer / afficher tous les tracés, pastilles et cotations (comparer avec la photo ; non enregistré)'],
      ['V', 'afficher / masquer l\'image de référence'],
      ['C', 'maintenu : référence à 100 % d\'opacité (comparer)'],
      ['[ · ]', 'opacité de la référence −0,1 · +0,1'],
      ['A', 'mode Caler : le clic n\'ajoute plus de point, glisser déplace la référence'],
      ['Maj + molette', 'mode Caler : échelle autour du curseur'],
      ['Alt + molette · , · .', 'mode Caler : rotation par pas de 0,25°'],
      ['Échap', 'quitter le mode Caler / le calage 2 points'],
      ['Ctrl+Z · Ctrl+Maj+Z', 'annuler · rétablir'],
      ['Ctrl+S', 'enregistrer'],
      ['?', 'afficher / masquer cette aide'],
    ].map(([a, b]) => h('tr', null, h('td', null, ...a.split(' · ').flatMap((x, i) => [i ? ' ' : '', h('kbd', null, x)])), h('td', null, b)));
    document.body.append(h('div', { class: 'modal', onclick: ev => { if (ev.target.classList.contains('modal')) closeHelp(); } },
      h('div', { class: 'box', role: 'dialog', 'aria-label': 'Raccourcis' }, h('h2', null, 'Raccourcis clavier'), h('table', null, rows),
        h('p', { style: { textAlign: 'right', margin: '1rem 0 0' } }, h('button', { class: 'btn', onclick: closeHelp }, 'Fermer')))));
  }

  // ----- enregistrement -----
  function banner(kind, msg, ...buttons) {
    el.banner.replaceChildren();
    if (!msg) return;
    el.banner.replaceChildren(h('div', { class: 'banner ' + (kind || '') }, h('span', null, msg), ...buttons));
  }
  async function save() {
    if (S.saving) return;
    if (!dirty()) return toast('Rien à enregistrer');
    S.saving = true; updateStatus();
    try {
      const body = JSON.stringify({ mtime: S.mtime, ...payload() });
      const res = await api('/api/sector/' + encodeURIComponent(slug), { method: 'POST', headers: { 'Content-Type': 'application/json' }, body });
      // les voies reviennent dans le même ordre : on associe les identifiants
      const old = S.routes;
      S.origById = new Map();
      res.routes.forEach((sr, i) => {
        const cr = old[i];
        if (!cr) return;
        S.origById.set(cr.id, i);
        grades.set(sr.grade, { band: sr.band, color: sr.color, text: sr.text });
        Object.assign(cr, { band: sr.band, color: sr.color, text: sr.text, pitches: sr.pitches });
      });
      S.mtime = res.mtime;
      S.refOrig = new Map();
      for (const p of S.photos) p.references.forEach((r, i) => S.refOrig.set(r.rid, i));
      S.savedJSON = payloadJSON();
      S.extChanged = false;
      banner();
      toast('Enregistré');
      if (res.issues && res.issues.length) toast('Attention : ' + res.issues.slice(0, 3).join(' ; '), 'warn');
    } catch (e) {
      if (e.status === 409) conflict(e.message); else toast('Échec de l\'enregistrement : ' + e.message, 'err');
    } finally {
      S.saving = false; renderList(); renderSvg(); updateStatus();
    }
  }
  function conflict(msg) {
    banner('', msg || 'Le fichier a été modifié sur le disque.',
      h('button', { class: 'btn sm', onclick: reloadFromDisk }, 'Recharger depuis le disque'),
      h('button', { class: 'btn sm', onclick: () => banner() }, 'Garder mon travail ouvert'));
  }
  async function reloadFromDisk() {
    if (dirty() && !confirm('Abandonner vos modifications non enregistrées et recharger le fichier ?')) return;
    try {
      const d = await api('/api/sector/' + encodeURIComponent(slug));
      loadFrom(d);
      S.savedJSON = payloadJSON(); S.undo = []; S.redo = []; S.sel = null; S.selPt = null; S.extChanged = false;
      if (!S.photos.some(p => p.id === S.photoId)) S.photoId = S.photos[0] && S.photos[0].id;
      banner(); loadPhoto(); renderAll(); toast('Rechargé');
    } catch (e) { toast('Rechargement impossible : ' + e.message, 'err'); }
  }
  // modification externe : surveillance légère de la date du fichier
  async function pollExternal() {
    if (S.saving || S.extChanged || document.hidden) return;
    try {
      const d = await api('/api/sector/' + encodeURIComponent(slug));
      if (d.mtime !== S.mtime && !S.saving) {
        S.extChanged = true;
        conflict('Le fichier du secteur a été modifié en dehors de l\'éditeur. L\'enregistrement est bloqué tant que vous n\'avez pas rechargé.');
      }
    } catch (e) { /* serveur arrêté ou fichier en cours d'écriture */ }
  }
  setInterval(pollExternal, 4000);
  window.addEventListener('focus', pollExternal);

  async function uploadPhoto(ev) {
    const f = ev.target.files[0]; ev.target.value = '';
    if (!f) return;
    const fd = new FormData();
    fd.append('mtime', String(S.mtime)); fd.append('file', f);
    try {
      toast('Envoi de ' + f.name + '…');
      const res = await api('/api/sector/' + encodeURIComponent(slug) + '/photo', { method: 'POST', body: fd });
      const have = new Set(S.photos.map(p => p.id));
      S.photos = [...S.photos, ...wrapPhotos(res.photos.filter(p => !have.has(p.id)))];
      S.mtime = res.mtime;
      S.photoId = S.photos[S.photos.length - 1].id;
      S.refSel = null; S.align = false; S.calib = null;
      if (S.sel != null) { S.sel = null; S.selPt = null; }
      loadPhoto(); renderAll();
      toast('Photo ajoutée');
    } catch (e) {
      if (e.status === 409) conflict(e.message); else toast('Envoi impossible : ' + e.message, 'err');
    }
  }

  // ----- démarrage -----
  loadPhoto();
  renderAll();
  window.__topoEditor = { S, payload, selectRoute, save, RefMath, curRef, undo, redo }; // pour les tests automatisés
}
