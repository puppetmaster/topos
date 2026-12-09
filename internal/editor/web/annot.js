'use strict';
/* Annotations libres (tracés, textes, pictogrammes, zones) d'une photo de secteur ou d'un panorama : rendu SVG et
   contrôleur d'édition partagés par l'éditeur de secteur (outil « Annoter ») et l'éditeur de panorama (page Site / Topo).
   Le modèle est celui de internal/model/annot.go (coordonnées normalisées) ; le rendu définitif (site, PDF) est fait
   par le serveur : ici, un aperçu fidèle (même lissage Catmull-Rom centripète que internal/geom). */

const ANNOT_KINDS = [
  { id: 'path', label: 'Chemin', tip: 'tracé libre (sentier, flèche, limite) : cliquez les points, Entrée pour terminer' },
  { id: 'text', label: 'Texte', tip: 'texte d\'indication : cliquez où le poser' },
  { id: 'picto', label: 'Picto', tip: 'pictogramme : cliquez où le poser' },
  { id: 'zone', label: 'Zone', tip: 'zone hachurée (interdiction) : cliquez les sommets, Entrée pour fermer' },
];
const ANNOT_STYLES = [['sentier', 'Sentier (pointillés)'], ['fleche', 'Flèche'], ['limite', 'Limite (tirets rouges)']];
const ANNOT_PICTOS = [['interdit', 'Escalade interdite'], ['faune', 'Faune protégée'], ['chute_pierres', 'Chute de pierres'], ['danger', 'Danger'], ['info', 'Information'], ['eau', 'Point d\'eau'], ['parking', 'Parking']];
const ANNOT_COLORS = { sentier: '#7a4a12', fleche: '#111111', limite: '#d40000' };
const ANNOT_RED = '#d40000';
const ANNOT_TEXT_MAX = 200;

const annotClamp = v => Math.max(0, Math.min(1, v));
const annotR4 = v => Math.round(v * 1e4) / 1e4;
const annotPt = p => [annotR4(annotClamp(p[0])), annotR4(annotClamp(p[1]))];

// Catmull-Rom centripète (alpha 0,5), extrémités réfléchies : segments de Bézier en pixels (comme geom.SmoothNodes sans nœud)
function annotSmooth(pts) {
  const p = [];
  for (const q of pts) if (!p.length || Math.hypot(q[0] - p[p.length - 1][0], q[1] - p[p.length - 1][1]) > 1e-9) p.push(q);
  const n = p.length, out = [];
  if (n < 2) return out;
  const sub = (a, b) => [a[0] - b[0], a[1] - b[1]], add = (a, b) => [a[0] + b[0], a[1] + b[1]], mul = (a, k) => [a[0] * k, a[1] * k];
  const dist = (a, b) => Math.sqrt(Math.hypot(a[0] - b[0], a[1] - b[1]));
  for (let i = 0; i < n - 1; i++) {
    const p1 = p[i], p2 = p[i + 1];
    const p0 = i === 0 ? sub(mul(p1, 2), p2) : p[i - 1];
    const p3 = i === n - 2 ? sub(mul(p2, 2), p1) : p[i + 2];
    const d1 = dist(p0, p1), d2 = dist(p1, p2), d3 = dist(p2, p3);
    const d1s = d1 * d1, d2s = d2 * d2, d3s = d3 * d3;
    const c1 = mul(add(sub(mul(p2, d1s), mul(p0, d2s)), mul(p1, 2 * d1s + 3 * d1 * d2 + d2s)), 1 / (3 * d1 * (d1 + d2)));
    const c2 = mul(add(sub(mul(p1, d3s), mul(p3, d2s)), mul(p2, 2 * d3s + 3 * d3 * d2 + d2s)), 1 / (3 * d3 * (d3 + d2)));
    out.push({ p0: p1, c1, c2, p1: p2 });
  }
  return out;
}

const annotD = segs => segs.map((s, i) => (i ? '' : `M${s.p0[0].toFixed(1)} ${s.p0[1].toFixed(1)} `) + `C${s.c1[0].toFixed(1)} ${s.c1[1].toFixed(1)} ${s.c2[0].toFixed(1)} ${s.c2[1].toFixed(1)} ${s.p1[0].toFixed(1)} ${s.p1[1].toFixed(1)}`).join(' ');

// pointe de flèche au bout du dernier segment (pixels) ; L = 2,2 % de la largeur
function annotArrow(seg, W) {
  const tip = seg.p1;
  let from = seg.c2;
  if (Math.hypot(tip[0] - from[0], tip[1] - from[1]) < 1e-6) from = seg.c1;
  if (Math.hypot(tip[0] - from[0], tip[1] - from[1]) < 1e-6) from = seg.p0;
  let dx = tip[0] - from[0], dy = tip[1] - from[1];
  const l = Math.hypot(dx, dy);
  if (l < 1e-9) return null;
  dx /= l; dy /= l;
  const L = 0.022 * W, w = L * 0.55, bx = tip[0] - dx * L, by = tip[1] - dy * L;
  return `M${tip[0].toFixed(1)} ${tip[1].toFixed(1)} L${(bx - dy * w).toFixed(1)} ${(by + dx * w).toFixed(1)} L${(bx + dy * w).toFixed(1)} ${(by - dx * w).toFixed(1)} Z`;
}

let annotHatchN = 0;

// Rendu des annotations dans un SVG en pixels de l'image (W × H). k : 1 / zoom (épaisseurs des poignées constantes à
// l'écran). opt.sel : indice sélectionné ; opt.draft : indice en cours de tracé ; opt.ptr : pointeur (normalisé) pour
// le trait provisoire ; opt.edit : poignées et cibles cliquables.
function annotLayer(list, W, H, k, opt) {
  opt = opt || {};
  const g = sv('g', { class: 'annots' }), marks = [];
  const hid = 'an-hatch-' + (++annotHatchN);
  const lw = Math.max(2, 0.0035 * W);
  g.append(sv('defs', null, sv('pattern', { id: hid, patternUnits: 'userSpaceOnUse', width: 0.014 * W, height: 0.014 * W, patternTransform: 'rotate(45)' },
    sv('rect', { width: 0.005 * W, height: 0.014 * W, fill: ANNOT_RED, 'fill-opacity': 0.55 }))));
  (list || []).forEach((a, i) => {
    const isSel = opt.sel === i, data = opt.edit ? { 'data-an': i } : {};
    const px = p => [p[0] * W, p[1] * H];
    if (a.kind === 'path' && a.points && a.points.length) {
      const segs = annotSmooth(a.points.map(px)), st = a.style || 'sentier', col = ANNOT_COLORS[st] || ANNOT_COLORS.sentier;
      const d = segs.length ? annotD(segs) : `M${px(a.points[0]).join(' ')}`;
      const w = st === 'sentier' ? lw : lw * 1.15;
      const dash = st === 'sentier' ? `${w * 2.6} ${w * 2}` : st === 'limite' ? `${w * 3.6} ${w * 2}` : null;
      if (opt.edit) g.append(sv('path', { ...data, d, fill: 'none', stroke: 'transparent', 'stroke-width': 16 * k, 'stroke-linecap': 'round', class: 'an-hit' }));
      if (isSel) g.append(sv('path', { d, fill: 'none', stroke: '#2b7cff', 'stroke-opacity': 0.45, 'stroke-width': w * 2.1 + 8 * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'pointer-events': 'none' }));
      g.append(sv('path', { d, fill: 'none', stroke: '#fff', 'stroke-opacity': 0.85, 'stroke-width': w * 2.1, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'pointer-events': 'none' }),
        sv('path', { d, fill: 'none', stroke: col, 'stroke-width': w, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'stroke-dasharray': dash, 'pointer-events': 'none' }));
      if (st === 'fleche' && segs.length) {
        const ad = annotArrow(segs[segs.length - 1], W);
        if (ad) g.append(sv('path', { ...data, d: ad, fill: col, stroke: '#fff', 'stroke-width': w * 0.6, 'paint-order': 'stroke fill' }));
      }
    } else if (a.kind === 'zone' && a.points && a.points.length) {
      const d = a.points.map((p, j) => (j ? 'L' : 'M') + px(p).map(v => v.toFixed(1)).join(' ')).join(' ') + (a.points.length >= 3 ? ' Z' : '');
      if (isSel) g.append(sv('path', { d, fill: 'none', stroke: '#2b7cff', 'stroke-opacity': 0.45, 'stroke-width': lw * 1.8 + 8 * k, 'stroke-linejoin': 'round', 'pointer-events': 'none' }));
      g.append(sv('path', { d, fill: 'none', stroke: '#fff', 'stroke-opacity': 0.8, 'stroke-width': lw * 1.8, 'stroke-linejoin': 'round', 'pointer-events': 'none' }),
        sv('path', { ...data, d, fill: a.points.length >= 3 ? `url(#${hid})` : 'none', stroke: ANNOT_RED, 'stroke-width': lw * 0.9, 'stroke-dasharray': `${lw * 3} ${lw * 1.8}`, 'stroke-linejoin': 'round' }));
    } else if (a.kind === 'picto' && a.at) {
      const d = Math.max(0.045 * W, 12 * k) * (a.size || 1), [x, y] = px(a.at);
      if (isSel) marks.push(sv('circle', { cx: x, cy: y, r: d * 0.62, fill: 'none', stroke: '#2b7cff', 'stroke-width': 3 * k, 'pointer-events': 'none' }));
      marks.push(sv('use', { ...data, href: '/_edit/pictos.svg#pic-' + a.picto, x: x - d / 2, y: y - d / 2, width: d, height: d }));
    } else if (a.kind === 'text' && a.at) {
      const fs = Math.max(0.0175 * W, 9 * k) * (a.size || 1), [x, y] = px(a.at);
      const t = sv('text', { ...data, x, y, 'font-size': fs, 'font-weight': 700, 'text-anchor': 'middle', 'dominant-baseline': 'central', fill: '#111', stroke: '#fff', 'stroke-width': fs * 0.55, 'stroke-linejoin': 'round', 'paint-order': 'stroke fill', style: 'font-family: var(--font-title, sans-serif)' });
      t.textContent = a.text || '';
      if (isSel) marks.push(sv('rect', { x: x - fs * 0.32 * Math.max(2, (a.text || '').length), y: y - fs * 0.85, width: fs * 0.64 * Math.max(2, (a.text || '').length), height: fs * 1.7, rx: fs * 0.3, fill: 'none', stroke: '#2b7cff', 'stroke-width': 2.5 * k, 'pointer-events': 'none' }));
      marks.push(t);
    }
  });
  g.append(...marks);
  // poignées : sommets de l'annotation choisie (ou en cours), trait provisoire jusqu'au pointeur
  const cur = opt.draft != null ? opt.draft : opt.sel;
  const a = cur != null && list ? list[cur] : null;
  if (opt.edit && a && a.points) {
    const last = a.points[a.points.length - 1];
    if (opt.draft != null && opt.ptr && last) {
      const ln = { x1: last[0] * W, y1: last[1] * H, x2: opt.ptr[0] * W, y2: opt.ptr[1] * H, 'pointer-events': 'none', 'stroke-linecap': 'round' };
      g.append(sv('line', { ...ln, stroke: '#fff', 'stroke-width': 5 * k }), sv('line', { ...ln, stroke: '#2b7cff', 'stroke-width': 2.5 * k, 'stroke-dasharray': `${6 * k} ${5 * k}` }));
    }
    a.points.forEach((p, j) => g.append(sv('circle', { 'data-anpt': cur + ':' + j, cx: p[0] * W, cy: p[1] * H, r: 6 * k, fill: '#fff', stroke: '#2b7cff', 'stroke-width': 2.5 * k, class: 'an-pt' })));
  }
  return g;
}

// Contrôleur d'édition. o : { list() (tableau modifiable, créé au besoin), commit() (avant une modification :
// historique), changed(full) (après : rendu, enregistrement ; full = la barre d'outils doit être refaite),
// norm(ev) → [x, y] normalisé, ask(title, value) → Promise<string|null> }.
function annotController(o) {
  const C = { kind: 'path', style: 'sentier', picto: 'interdit', sel: null, draft: null, ptr: null, drag: null };
  const list = () => o.list();
  const sizeOK = a => a.kind === 'path' ? a.points.length >= 2 : a.kind === 'zone' ? a.points.length >= 3 : true;
  C.finish = () => {
    if (C.draft == null) return false;
    const L = list(), a = L[C.draft];
    if (a && !sizeOK(a)) { L.splice(C.draft, 1); C.sel = null; } else C.sel = C.draft;
    C.draft = null; o.changed(true);
    return true;
  };
  C.remove = () => {
    if (C.sel == null) return false;
    o.commit(); list().splice(C.sel, 1); C.sel = null; C.draft = null; o.changed(true);
    return true;
  };
  C.setKind = k => { C.finish(); C.kind = k; C.sel = null; o.changed(true); };
  C.reset = () => { C.sel = null; C.draft = null; C.drag = null; C.ptr = null; };
  C.down = async ev => {
    const t = ev.target && ev.target.closest ? ev.target : ev.target.parentNode;
    const vx = t && t.closest('[data-anpt]'), an = t && t.closest('[data-an]');
    const p = o.norm(ev);
    if (vx) {
      const [i, j] = vx.dataset.anpt.split(':').map(Number);
      C.drag = { type: 'vertex', i, j, moved: false };
      return true;
    }
    if (an && C.draft == null) {
      const i = +an.dataset.an;
      if (C.sel !== i) { C.sel = i; o.changed(true); }
      C.drag = { type: 'move', i, p0: p, orig: JSON.parse(JSON.stringify(list()[i])), moved: false };
      return true;
    }
    if (p[0] < 0 || p[0] > 1 || p[1] < 0 || p[1] > 1) return true;
    const L = list(), q = annotPt(p);
    if (C.draft != null) { o.commit(); L[C.draft].points.push(q); o.changed(false); return true; }
    if (C.sel != null) { C.sel = null; o.changed(true); return true; } // un clic sur le fond quitte d'abord la sélection
    if (C.kind === 'path' || C.kind === 'zone') {
      o.commit();
      L.push(C.kind === 'path' ? { kind: 'path', style: C.style, points: [q] } : { kind: 'zone', points: [q], text: '', period: '' });
      C.draft = C.sel = L.length - 1; o.changed(true);
    } else if (C.kind === 'picto') {
      o.commit(); L.push({ kind: 'picto', picto: C.picto, at: q, size: 1 }); C.sel = L.length - 1; o.changed(true);
    } else if (C.kind === 'text') {
      const s = await o.ask('Texte d\'indication', '');
      if (s && s.trim()) { o.commit(); list().push({ kind: 'text', at: q, text: s.trim().slice(0, ANNOT_TEXT_MAX), size: 1 }); C.sel = list().length - 1; o.changed(true); }
    }
    return true;
  };
  C.move = ev => {
    const p = o.norm(ev);
    if (!C.drag) {
      if (C.draft != null) { C.ptr = p; o.changed(false); return true; }
      return false;
    }
    const d = C.drag, a = list()[d.i];
    if (!a) return true;
    if (!d.moved) { d.moved = true; o.commit(); }
    if (d.type === 'vertex') a.points[d.j] = annotPt(p);
    else {
      const dx = p[0] - d.p0[0], dy = p[1] - d.p0[1], sh = q => annotPt([q[0] + dx, q[1] + dy]);
      if (d.orig.at) a.at = sh(d.orig.at);
      if (d.orig.points) a.points = d.orig.points.map(sh);
    }
    o.changed(false);
    return true;
  };
  C.up = () => { const had = !!C.drag; C.drag = null; return had; };
  C.key = ev => {
    const k = ev.key;
    if (k === 'Enter' && C.draft != null) { ev.preventDefault(); return C.finish(); }
    if (k === 'Escape') {
      if (C.draft != null) { ev.preventDefault(); return C.finish(); }
      if (C.sel != null) { ev.preventDefault(); C.sel = null; o.changed(true); return true; }
      return false;
    }
    if ((k === 'Delete' || k === 'Backspace') && C.draft != null) {
      ev.preventDefault(); o.commit();
      const a = list()[C.draft]; a.points.pop();
      if (!a.points.length) { list().splice(C.draft, 1); C.draft = C.sel = null; o.changed(true); } else o.changed(false);
      return true;
    }
    if ((k === 'Delete' || k === 'Backspace') && C.sel != null) { ev.preventDefault(); return C.remove(); }
    return false;
  };
  C.layer = (W, H, k) => annotLayer(list(), W, H, k, { sel: C.sel, draft: C.draft, ptr: C.ptr, edit: true });

  // barre d'outils : types, réglage par défaut, et propriétés de l'annotation choisie
  C.toolbar = () => {
    const box = h('div', { class: 'annotbar' });
    box.append(h('div', { class: 'seg', role: 'group', 'aria-label': 'Type d\'annotation' }, ANNOT_KINDS.map(t =>
      h('button', { class: 'btn small', type: 'button', title: t.tip, 'aria-pressed': String(C.kind === t.id && C.sel == null), onclick: () => C.setKind(t.id) }, t.label))));
    let once = false;
    const touch = () => { if (!once) { once = true; o.commit(); } };
    const sel = (opts, val, on, label) => h('select', { 'aria-label': label, title: label, onchange: e => on(e.target.value) },
      opts.map(([v, l]) => h('option', { value: v, selected: v === val }, l)));
    const a = C.sel != null ? list()[C.sel] : null;
    if (!a) {
      if (C.kind === 'path') box.append(sel(ANNOT_STYLES, C.style, v => { C.style = v; }, 'Style du chemin'));
      if (C.kind === 'picto') box.append(sel(ANNOT_PICTOS, C.picto, v => { C.picto = v; }, 'Pictogramme'));
      return box;
    }
    const txt = (val, label, on, ph) => h('input', { type: 'text', value: val || '', maxlength: ANNOT_TEXT_MAX, placeholder: ph || '', 'aria-label': label, title: label, oninput: e => { touch(); on(e.target.value); o.changed(false); } });
    const size = () => h('label', { class: 'annotsize', title: 'Taille' }, 'Taille ', h('input', { type: 'range', min: 0.5, max: 3, step: 0.1, value: a.size || 1,
      oninput: e => { touch(); a.size = +e.target.value; o.changed(false); } }));
    if (a.kind === 'path') box.append(sel(ANNOT_STYLES, a.style || 'sentier', v => { o.commit(); a.style = v; C.style = v; o.changed(false); }, 'Style du chemin'));
    if (a.kind === 'text') box.append(txt(a.text, 'Texte', v => { a.text = v; }), size());
    if (a.kind === 'picto') box.append(sel(ANNOT_PICTOS, a.picto, v => { o.commit(); a.picto = v; C.picto = v; o.changed(false); }, 'Pictogramme'), size(), txt(a.text, 'Précision (légende)', v => { a.text = v; }, 'précision (facultatif)'));
    if (a.kind === 'zone') box.append(txt(a.text, 'Motif', v => { a.text = v; }, 'motif, ex. nidification du faucon'), txt(a.period, 'Période', v => { a.period = v; }, 'période, ex. 15 fév. – 30 juin'));
    if (C.draft != null) box.append(h('button', { class: 'btn small primary', type: 'button', onclick: () => C.finish() }, 'Terminer'));
    box.append(h('button', { class: 'btn small danger', type: 'button', title: 'Supprimer l\'annotation (Suppr)', onclick: () => C.remove() }, 'Supprimer'));
    return box;
  };
  return C;
}

// nettoyage avant envoi au serveur : seules les clés du modèle, annotations incomplètes retirées
function annotClean(list) {
  return (list || []).filter(a => a && (a.kind === 'path' ? a.points && a.points.length >= 2 : a.kind === 'zone' ? a.points && a.points.length >= 3 : a.kind === 'text' ? a.at && (a.text || '').trim() : a.kind === 'picto' ? a.at && a.picto : false))
    .map(a => {
      const o = { kind: a.kind };
      if (a.kind === 'path') o.style = a.style || 'sentier';
      if (a.picto) o.picto = a.picto;
      if (a.at) o.at = a.at;
      if (a.points) o.points = a.points;
      if ((a.text || '').trim()) o.text = a.text.trim();
      if ((a.period || '').trim()) o.period = a.period.trim();
      if (a.size && a.size !== 1) o.size = Math.round(a.size * 100) / 100;
      return o;
    });
}

// Éditeur d'annotations d'un panorama (pages Site et Topo) : boîte modale, image ajustée à la largeur, mêmes outils
// que l'éditeur de secteur. Renvoie la nouvelle liste (OK) ou null (Annuler). Ctrl+Z / Ctrl+Maj+Z : annuler / rétablir.
function annotPanoramaDialog(url, list) {
  return new Promise(resolve => {
    let L = JSON.parse(JSON.stringify(list || []));
    const undo = [], redo = [];
    let W = 1000, H = 500;
    const svg = sv('svg', { 'aria-hidden': 'true' });
    const img = h('img', { src: mediaAt(url, Math.min(window.innerWidth, 1400)), alt: 'Panorama', draggable: false });
    const stage = h('div', { class: 'anstage' }, img, svg);
    const bar = h('div', { class: 'annotbarwrap' });
    const help = h('p', { class: 'note' }, 'Choisissez un type puis cliquez sur l\'image. Cliquez une annotation pour la modifier ou la déplacer ; Suppr la retire.');
    const C = annotController({
      list: () => L,
      commit: () => { undo.push(JSON.stringify(L)); if (undo.length > 200) undo.shift(); redo.length = 0; },
      changed: full => { draw(); if (full) bar.replaceChildren(C.toolbar()); },
      norm: ev => { const r = stage.getBoundingClientRect(); return [(ev.clientX - r.left) / r.width, (ev.clientY - r.top) / r.height]; },
      ask: (title, value) => dialog({ title, confirm: 'Poser', fields: [{ label: 'Texte', value, maxlength: ANNOT_TEXT_MAX }], valid: v => !!v[0].trim() }).then(r => r ? r[0] : null),
    });
    C.kind = 'path';
    function draw() {
      const k = W / Math.max(1, stage.clientWidth);
      svg.setAttribute('viewBox', `0 0 ${W} ${H}`);
      svg.replaceChildren(C.layer(W, H, k));
    }
    img.addEventListener('load', () => { W = img.naturalWidth || 1000; H = img.naturalHeight || 500; draw(); });
    stage.addEventListener('pointerdown', ev => { if (ev.button !== 0) return; stage.setPointerCapture(ev.pointerId); ev.preventDefault(); C.down(ev); });
    stage.addEventListener('pointermove', ev => { C.move(ev); });
    stage.addEventListener('pointerup', () => { C.up(); });
    const step = (from, to) => { if (!from.length) return; to.push(JSON.stringify(L)); L = JSON.parse(from.pop()); C.reset(); draw(); bar.replaceChildren(C.toolbar()); };
    function onkey(ev) {
      if (document.querySelectorAll('.modal.dlg').length > 1) return; // boîte « Texte » ouverte par-dessus
      const t = ev.target, typing = t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.tagName === 'SELECT');
      if ((ev.ctrlKey || ev.metaKey) && (ev.key === 'z' || ev.key === 'Z') && !typing) { ev.preventDefault(); ev.stopPropagation(); if (ev.shiftKey) step(redo, undo); else step(undo, redo); return; }
      if (typing) { if (ev.key === 'Escape') { ev.stopPropagation(); t.blur(); } return; }
      if (C.key(ev)) { ev.stopPropagation(); return; }
      if (ev.key === 'Escape') { ev.preventDefault(); ev.stopPropagation(); done(null); }
    }
    document.addEventListener('keydown', onkey, true);
    const box = h('div', { class: 'modal dlg' },
      h('div', { class: 'box wide annotdlg', role: 'dialog', 'aria-modal': 'true', 'aria-label': 'Annoter le panorama' },
        h('h2', null, 'Annoter le panorama'), bar, stage, help,
        h('p', { class: 'dlgactions' }, h('button', { class: 'btn', onclick: () => done(null) }, 'Annuler'),
          h('button', { class: 'btn primary', onclick: () => { C.finish(); done(annotClean(L)); } }, 'OK'))));
    function done(v) { document.removeEventListener('keydown', onkey, true); box.remove(); resolve(v); }
    document.body.append(box);
    bar.replaceChildren(C.toolbar());
    new ResizeObserver(() => draw()).observe(stage);
  });
}

// Bouton « Annoter… » d'une carte de panorama : ouvre l'éditeur, puis set(liste) si OK.
function annotPanoramaButton(url, list, set) {
  const n = (list || []).length;
  return h('button', { class: 'btn sm', type: 'button', title: 'Chemins, textes, pictogrammes et zones interdites sur le panorama', onclick: async () => {
    const r = await annotPanoramaDialog(url, list);
    if (r) set(r);
  } }, n ? `Annoter… (${n})` : 'Annoter…');
}
