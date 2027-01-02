'use strict';
/* Annotations libres (tracés, textes, pictogrammes, zones) d'une photo de secteur ou d'un panorama : rendu SVG et
   contrôleur d'édition partagés par l'éditeur de secteur (outil « Annoter ») et l'éditeur de panorama (page Site / Topo).
   Le modèle est celui de internal/model/annot.go (coordonnées normalisées) ; le rendu définitif (site, PDF) est fait
   par le serveur : ici, un aperçu fidèle (même lissage Catmull-Rom centripète que internal/geom). */

const ANNOT_KINDS = [
  { id: 'path', label: tr('Chemin'), tip: tr('tracé libre (sentier, flèche, limite) : cliquez les points, Entrée pour terminer') },
  { id: 'text', label: tr('Texte'), tip: tr('texte d\'indication : cliquez où le poser') },
  { id: 'picto', label: tr('Picto'), tip: tr('pictogramme : cliquez où le poser') },
  { id: 'belay', label: tr('Relais hors voie'), tip: tr('relais hors des voies (rappel, arbre, sortie…) : cliquez où le poser') },
  { id: 'zone', label: tr('Zone'), tip: tr('zone hachurée (interdiction) : cliquez les sommets, Entrée pour fermer') },
];
const ANNOT_STYLES = [['sentier', tr('Sentier (pointillés)')], ['fleche', tr('Flèche')], ['double', tr('Double flèche')], ['rappel', tr('Descente en rappel')], ['linkup', tr('Linkup possible')], ['limite', tr('Limite (tirets)')], ['trait', tr('Trait simple')]];
const ANNOT_HEADS = ['fleche', 'double', 'rappel', 'linkup']; // styles terminés par une pointe
const ANNOT_PICTOS = [['interdit', tr('Escalade interdite')], ['faune', tr('Faune protégée')], ['chute_pierres', tr('Chute de pierres')], ['danger', tr('Danger')], ['info', tr('Information')], ['eau', tr('Point d\'eau')], ['parking', tr('Parking')],
  ['acces', tr('Accès')], ['descente', tr('Descente')], ['instable', tr('Rocher instable')], ['abri', tr('Abri')], ['vue', tr('Point de vue')], ['passage_interdit', tr('Passage interdit')], ['secours', tr('Point de secours')], ['bivouac', tr('Bivouac')], ['soleil', tr('Plein soleil')]];
// dessins du terrain : pictogrammes sans cadre (internal/picto, Land)
const ANNOT_LAND = [['sapin', tr('Sapin')], ['feuillu', tr('Arbre')], ['arbre_mort', tr('Arbre mort')], ['buisson', tr('Buisson')], ['herbe', tr('Herbe')], ['bloc', tr('Bloc')], ['eboulis', tr('Éboulis')],
  ['grotte', tr('Grotte')], ['cairn', tr('Cairn')], ['echelle', tr('Échelle')], ['corde_fixe', tr('Corde fixe')], ['grimpeur', tr('Grimpeur')]];
const ANNOT_PICTOS_ALL = [...ANNOT_PICTOS, ...ANNOT_LAND];
const ANNOT_BELAYS = [['relais', tr('Relais')], ['moulinette', tr('Moulinette')], ['rappel', tr('Rappel')], ['chaine', tr('Relais chaîné')], ['non_relie', tr('Points non reliés')], ['arbre', tr('Arbre')], ['sommet', tr('Sortie au sommet')], ['a_equiper', tr('Relais à équiper')]];
const ANNOT_FILLS = [['hachures', tr('Hachures')], ['teinte', tr('Teinte')], ['contour', tr('Contour seul')]];
// couleurs par défaut (internal/model annotDefaultColor) et nuancier proposé
const ANNOT_COLORS = { sentier: '#7a4a12', fleche: '#111111', double: '#111111', rappel: '#1565c0', linkup: '#8e24aa', limite: '#d40000', trait: '#111111', zone: '#d40000', text: '#111111' };
const ANNOT_PALETTE = [['#d40000', 'rouge'], ['#ef6c00', 'orange'], ['#f9a825', 'jaune'], ['#2e7d32', 'vert'], ['#1565c0', 'bleu'], ['#6a1b9a', 'violet'], ['#7a4a12', 'brun'], ['#111111', 'noir'], ['#ffffff', 'blanc']];
const annotColor = a => (a.color && /^#[0-9a-f]{6}$/i.test(a.color) && (a.kind === 'path' || a.kind === 'zone' || a.kind === 'text')) ? a.color.toLowerCase()
  : a.kind === 'path' ? (ANNOT_COLORS[a.style || 'sentier'] || ANNOT_COLORS.sentier) : (ANNOT_COLORS[a.kind] || '#111111');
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

// Pointes des tracés fléchés (comme internal/render/annot_head.go) : forme en épaisseurs de trait w (x vers l'arrière
// depuis la pointe, y sur la normale) ; le trait est raccourci de trim pour finir sous la pointe, orientée sur la courbe.
const ANNOT_HEAD_KINDS = [['effilee', tr('Effilée')], ['triangle', tr('Triangle')], ['chevron', tr('Chevron')], ['arrondie', tr('Arrondie')],
  ['harpon', tr('Harpon')], ['incurvee', tr('Incurvée')], ['point', tr('Chevron et point de départ')]];
const annotQuad = (a, c, b, n) => Array.from({ length: n }, (_, i) => { const t = (i + 1) / n, u = 1 - t; return [u * u * a[0] + 2 * u * t * c[0] + t * t * b[0], u * u * a[1] + 2 * u * t * c[1] + t * t * b[1]]; });
function annotRoundPoly(p, r) {
  const out = [], n = p.length;
  for (let i = 0; i < n; i++) {
    const a = p[(i + n - 1) % n], b = p[i], c = p[(i + 1) % n];
    let u1 = [a[0] - b[0], a[1] - b[1]], u2 = [c[0] - b[0], c[1] - b[1]];
    const l1 = Math.hypot(...u1), l2 = Math.hypot(...u2);
    u1 = [u1[0] / l1, u1[1] / l1]; u2 = [u2[0] / l2, u2[1] / l2];
    const half = Math.acos(Math.max(-1, Math.min(1, u1[0] * u2[0] + u1[1] * u2[1]))) / 2, d = Math.min(r / Math.tan(half), Math.min(l1, l2) / 2);
    const st = [b[0] + u1[0] * d, b[1] + u1[1] * d], en = [b[0] + u2[0] * d, b[1] + u2[1] * d];
    out.push(st, ...annotQuad(st, b, en, 4));
  }
  return out;
}
function annotHeadShape(h) {
  if (h === 'triangle') return { fill: [[[0, 0], [3.2, 1.6], [3.2, -1.6]]], len: 3.2, trim: 2.24 };
  if (h === 'chevron' || h === 'point') return { open: [[3, 2.2], [0, 0], [3, -2.2]], len: 3, trim: 0.6 };
  if (h === 'arrondie') { // l'arrondi recule le sommet : la forme est avancée jusqu'au bout du tracé
    const p = annotRoundPoly([[0, 0], [3.6, 2], [3.6, -2]], 0.45), x0 = Math.min(...p.map(q => q[0]));
    return { fill: [p.map(q => [q[0] - x0, q[1]])], len: 3.6, trim: 2.16 };
  }
  if (h === 'harpon') return { fill: [[[0, 0], [3.8, 2.1], [0.72 * 3.8, 0]]], len: 3.8, trim: 0.5 };
  if (h === 'incurvee') {
    const p = [[0, 0], ...annotQuad([0, 0], [1.8, 0.6], [4, 2], 8), [3.2, 0], [4, -2], ...annotQuad([4, -2], [1.8, -0.6], [0, 0], 8)];
    return { fill: [p.slice(0, -1)], len: 4, trim: 2.6 };
  }
  return { fill: [[[0, 0], [4, 1.8], [2.8, 0], [4, -1.8]]], len: 4, trim: 2.4 }; // effilée (défaut)
}
const annotBezAt = (s, t) => { const u = 1 - t; return [0, 1].map(k => u * u * u * s.p0[k] + 3 * u * u * t * s.c1[k] + 3 * u * t * t * s.c2[k] + t * t * t * s.p1[k]); };
function annotSplit(s, t) { // partie [0, t] du segment (de Casteljau)
  const l = (a, b) => [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t];
  const p01 = l(s.p0, s.c1), p12 = l(s.c1, s.c2), p23 = l(s.c2, s.p1), p012 = l(p01, p12), p123 = l(p12, p23);
  return { p0: s.p0, c1: p01, c2: p012, p1: l(p012, p123) };
}
const annotRevSegs = segs => segs.slice().reverse().map(s => ({ p0: s.p1, c1: s.c2, c2: s.c1, p1: s.p0 }));
// raccourcit segs de d pixels à la fin ; from : le point situé à back pixels de la fin (direction de la pointe)
function annotTrimEnd(segs, d, back) {
  const N = 64, pts = [], last = segs.length - 1;
  pts.push({ i: last, t: 1, p: segs[last].p1 });
  for (let i = last; i >= 0; i--) for (let k = N - 1; k >= 0; k--) pts.push({ i, t: k / N, p: annotBezAt(segs[i], k / N) });
  const at = target => {
    let acc = 0;
    for (let j = 1; j < pts.length; j++) {
      const sl = Math.hypot(pts[j].p[0] - pts[j - 1].p[0], pts[j].p[1] - pts[j - 1].p[1]);
      if (acc + sl >= target) {
        const f = sl ? (target - acc) / sl : 0, q = pts[j], t0 = pts[j - 1].i !== q.i ? 1 : pts[j - 1].t, t = t0 + (q.t - t0) * f;
        return { i: q.i, t, p: annotBezAt(segs[q.i], t), ok: true };
      }
      acc += sl;
    }
    return { ...pts[pts.length - 1], ok: false };
  };
  const b = at(back), c = at(d);
  if (!c.ok || d <= 0) return { segs, from: b.p };
  const out = segs.slice(0, c.i);
  if (c.t > 1e-6) out.push(annotSplit(segs[c.i], c.t));
  return { segs: out.length ? out : segs, from: b.p };
}
// forme sh posée à la pointe tip, orientée de from vers tip, épaisseur w (pixels) : { fill: [d], open: d }
function annotPlaceHead(sh, tip, from, w) {
  let ux = tip[0] - from[0], uy = tip[1] - from[1];
  const l = Math.hypot(ux, uy);
  if (l < 1e-9) return null;
  ux /= l; uy /= l;
  const pt = q => [tip[0] - ux * q[0] * w - uy * q[1] * w, tip[1] - uy * q[0] * w + ux * q[1] * w];
  const poly = (p, z) => p.map((q, i) => (i ? 'L' : 'M') + pt(q).map(v => v.toFixed(1)).join(' ')).join(' ') + (z ? ' Z' : '');
  return { fill: (sh.fill || []).map(p => poly(p, true)), open: sh.open ? poly(sh.open, false) : null };
}
// tracé fléché : segments raccourcis, pointes et rond de départ (pointe « point », sauf double flèche)
function annotHeads(segs, st, head, w) {
  const sh = annotHeadShape(head), heads = [], len = segs.reduce((n, s) => n + Math.hypot(s.p1[0] - s.p0[0], s.p1[1] - s.p0[1]), 0);
  const trim = len < (sh.len + sh.trim) * w * 1.5 ? 0 : sh.trim * w;
  let r = annotTrimEnd(segs, trim, sh.len * w);
  heads.push(annotPlaceHead(sh, segs[segs.length - 1].p1, r.from, w));
  let out = r.segs, dot = null;
  if (st === 'double') {
    r = annotTrimEnd(annotRevSegs(out), trim, sh.len * w);
    heads.push(annotPlaceHead(sh, segs[0].p0, r.from, w));
    out = annotRevSegs(r.segs);
  } else if (head === 'point') dot = segs[0].p0;
  return { segs: out, heads: heads.filter(Boolean), dot };
}

// choix de la pointe : une rangée de boutons, chacun dessinant sa pointe à la couleur du texte (val : pointe
// courante ; on(v) au clic)
function annotHeadPicker(val, on) {
  const col = 'currentColor';
  return h('span', { class: 'anrow anheads', role: 'group', 'aria-label': tr('Pointe de la flèche') }, ...ANNOT_HEAD_KINDS.map(([v, label]) => {
    const w = 2.2, seg = { p0: [4, 9], c1: [14, 9], c2: [24, 9], p1: [36, 9] }, hd = annotHeads([seg], 'fleche', v, w);
    const kids = [sv('path', { d: annotD(hd.segs), fill: 'none', stroke: col, 'stroke-width': w, 'stroke-linecap': 'round' })];
    for (const hh of hd.heads) {
      for (const fd of hh.fill) kids.push(sv('path', { d: fd, fill: col, stroke: col, 'stroke-width': w * 0.25, 'stroke-linejoin': 'round' }));
      if (hh.open) kids.push(sv('path', { d: hh.open, fill: 'none', stroke: col, 'stroke-width': w, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' }));
    }
    if (hd.dot) kids.push(sv('circle', { cx: hd.dot[0], cy: hd.dot[1], r: w * 1.5, fill: col }));
    return h('button', { type: 'button', class: 'btn small anhead-btn', title: label, 'aria-label': label, 'aria-pressed': String(v === val), onclick: () => on(v) },
      sv('svg', { width: 40, height: 18, viewBox: '0 0 40 18', 'aria-hidden': 'true', focusable: 'false' }, ...kids));
  }));
}

let annotHatchN = 0;

// Polices des textes : celles du thème et de la machine (GET /api/fonts, les mêmes que les couvertures et le PDF),
// chargées à la demande sous un nom à part (coverFontCSS) ; à leur arrivée, l'événement « annot-font » redessine.
const annotFontState = new Map(); // nom (minuscules) -> 'loading' | 'ready' | 'missing'
function annotFontFamily(a) {
  const title = 'var(--font-title, sans-serif)';
  if (!a.font) return title;
  const key = a.font.toLowerCase();
  if (!annotFontState.has(key) && typeof coverFonts === 'function') {
    annotFontState.set(key, 'loading');
    coverFonts().then(list => {
      const ok = list && list.fonts.some(f => f.name.toLowerCase() === key);
      annotFontState.set(key, ok ? 'ready' : 'missing');
      return ok ? coverLoadFont(list, a.font) : null;
    }).catch(() => annotFontState.set(key, 'missing')).finally(() => document.dispatchEvent(new Event('annot-font')));
  }
  return `"${coverFontCSS(a.font)}", ${title}`;
}
// largeur d'une ligne (pixels), mesurée avec la police résolue (canvas : sans variable CSS)
const annotCanvas = typeof document !== 'undefined' ? document.createElement('canvas').getContext('2d') : null;
function annotMeasure(line, a, fs) {
  if (!annotCanvas) return fs * 0.6 * line.length;
  const root = getComputedStyle(/** @type {Element} */ (/** @type {unknown} */ (document.documentElement))).getPropertyValue('--font-title').trim() || 'sans-serif';
  const fam = a.font ? `"${coverFontCSS(a.font)}", ${root}` : root;
  annotCanvas.font = `${a.italic ? 'italic ' : ''}${a.weight === 'regular' ? 400 : 700} ${fs}px ${fam}`;
  return annotCanvas.measureText(line).width;
}
// géométrie d'un texte : lignes, taille, boîte (pixels, centrée sur at), position de chaque ligne
function annotTextBox(a, W, H, k) {
  const fs = Math.max(0.0175 * W, 9 * k) * (a.size || 1), x = a.at[0] * W, y = a.at[1] * H;
  const lines = (a.text || '').split('\n'), lh = fs * 1.28;
  const bw = Math.max(fs, ...lines.map(l => annotMeasure(l, a, fs))), bh = lh * lines.length;
  const pad = a.bg === 'aucun' ? fs * 0.1 : a.bg === 'contour' ? fs * 0.2 : fs * 0.45;
  return { fs, x, y, lines, lh, bw, bh, pad, padY: a.bg ? pad : fs * 0.22 };
}

// Rendu des annotations dans un SVG en pixels de l'image (W × H). k : 1 / zoom (épaisseurs des poignées constantes à
// l'écran). opt.sels : indices sélectionnés ; opt.draft : indice en cours de tracé ; opt.ptr : pointeur (normalisé)
// pour le trait provisoire ; opt.edit : poignées et cibles cliquables (pas pour une annotation verrouillée ; une
// annotation masquée, _hid, n'est pas dessinée).
function annotLayer(list, W, H, k, opt) {
  opt = opt || {};
  const pick = opt.edit || opt.pick; // pick : les annotations reçoivent les clics, sans les poignées de l'édition
  const g = sv('g', { class: 'annots' }), marks = [];
  const lw = Math.max(2, 0.0035 * W);
  // un motif hachuré par couleur de zone
  const defs = sv('defs'), hatches = {}, run = ++annotHatchN;
  const hatch = col => {
    if (!hatches[col]) {
      hatches[col] = 'an-hatch-' + run + '-' + col.slice(1);
      defs.append(sv('pattern', { id: hatches[col], patternUnits: 'userSpaceOnUse', width: 0.014 * W, height: 0.014 * W, patternTransform: 'rotate(45)' },
        sv('rect', { width: 0.005 * W, height: 0.014 * W, fill: col, 'fill-opacity': 0.55 })));
    }
    return `url(#${hatches[col]})`;
  };
  g.append(defs);
  const sels = opt.sels || (opt.sel != null ? [opt.sel] : []);
  (list || []).forEach((a, i) => {
    if (opt.edit && a._hid) return;
    const isSel = sels.includes(i), data = pick && !a.locked ? { 'data-an': i } : {};
    const px = p => [p[0] * W, p[1] * H];
    if (a.kind === 'path' && a.points && a.points.length) {
      const segs = annotSmooth(a.points.map(px)), st = a.style || 'sentier', col = annotColor(a);
      const d = segs.length ? annotD(segs) : `M${px(a.points[0]).join(' ')}`;
      const w = (st === 'sentier' ? lw : st === 'linkup' ? lw * 1.5 : lw * 1.15) * (a.size || 1);
      const dash = st === 'sentier' ? `${w * 2.6} ${w * 2}` : st === 'limite' ? `${w * 3.6} ${w * 2}` : st === 'rappel' ? `${w * 4} ${w * 1.6} ${w * 0.6} ${w * 1.6}` : st === 'linkup' ? `0.1 ${w * 2.1}` : null;
      if (pick && !a.locked) g.append(sv('path', { ...data, d, fill: 'none', stroke: 'transparent', 'stroke-width': 16 * k, 'stroke-linecap': 'round', class: 'an-hit' }));
      if (isSel) g.append(sv('path', { d, fill: 'none', stroke: '#2b7cff', 'stroke-opacity': 0.45, 'stroke-width': w * 2.1 + 8 * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'pointer-events': 'none' }));
      // tracé fléché : le trait finit sous la pointe ; liserés blancs des pointes sous le trait
      const hd = ANNOT_HEADS.includes(st) && segs.length ? annotHeads(segs, st, a.head || 'effilee', w) : null, ld = hd ? annotD(hd.segs) : d;
      const hp = { 'pointer-events': 'none', 'stroke-linecap': 'round', 'stroke-linejoin': 'round' };
      g.append(sv('path', { d: ld, fill: 'none', stroke: '#fff', 'stroke-opacity': 0.85, 'stroke-width': w * 2.1, ...hp }));
      if (hd) for (const h of hd.heads) {
        for (const fd of h.fill) g.append(sv('path', { d: fd, fill: '#fff', stroke: '#fff', opacity: 0.85, 'stroke-width': w * 1.3, ...hp }));
        if (h.open) g.append(sv('path', { d: h.open, fill: 'none', stroke: '#fff', 'stroke-opacity': 0.85, 'stroke-width': w * 2.1, ...hp }));
      }
      g.append(sv('path', { d: ld, fill: 'none', stroke: col, 'stroke-width': w, 'stroke-dasharray': dash, ...hp }));
      if (hd) {
        for (const h of hd.heads) {
          for (const fd of h.fill) g.append(sv('path', { ...data, d: fd, fill: col, stroke: col, 'stroke-width': w * 0.25, 'stroke-linejoin': 'round' }));
          if (h.open) g.append(sv('path', { ...data, d: h.open, fill: 'none', stroke: col, 'stroke-width': w, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' }));
        }
        if (hd.dot) g.append(sv('circle', { ...data, cx: hd.dot[0], cy: hd.dot[1], r: w * 1.5, fill: col, stroke: '#fff', 'stroke-width': w * 0.8 }));
      }
    } else if (a.kind === 'zone' && a.points && a.points.length) {
      const d = a.points.map((p, j) => (j ? 'L' : 'M') + px(p).map(v => v.toFixed(1)).join(' ')).join(' ') + (a.points.length >= 3 ? ' Z' : '');
      if (isSel) g.append(sv('path', { d, fill: 'none', stroke: '#2b7cff', 'stroke-opacity': 0.45, 'stroke-width': lw * 1.8 + 8 * k, 'stroke-linejoin': 'round', 'pointer-events': 'none' }));
      g.append(sv('path', { d, fill: 'none', stroke: '#fff', 'stroke-opacity': 0.8, 'stroke-width': lw * 1.8, 'stroke-linejoin': 'round', 'pointer-events': 'none' }),
        sv('path', { ...data, d, fill: a.points.length < 3 || a.fill === 'contour' ? 'none' : a.fill === 'teinte' ? annotColor(a) : hatch(annotColor(a)), 'fill-opacity': a.fill === 'teinte' ? 0.28 : 1,
          stroke: annotColor(a), 'stroke-width': lw * 0.9, 'stroke-dasharray': `${lw * 3} ${lw * 1.8}`, 'stroke-linejoin': 'round' }));
      // une zone sans remplissage se choisit aussi par son intérieur
      if (pick && !a.locked && a.fill === 'contour' && a.points.length >= 3) g.append(sv('path', { ...data, d, fill: 'transparent', stroke: 'none', class: 'an-hit' }));
    } else if (a.kind === 'picto' && a.at) {
      const d = Math.max(0.045 * W, 12 * k) * (a.size || 1), [x, y] = px(a.at);
      if (isSel) marks.push(sv('circle', { cx: x, cy: y, r: d * 0.62, fill: 'none', stroke: '#2b7cff', 'stroke-width': 3 * k, 'pointer-events': 'none' }));
      marks.push(sv('use', { ...data, href: '/_edit/pictos.svg#pic-' + a.picto, x: x - d / 2, y: y - d / 2, width: d, height: d }));
      // zone de prise : le symbole vient d'un sprite externe, sans prise tant qu'il n'est pas chargé ni sur ses vides
      if (data['data-an'] != null) marks.push(sv('rect', { ...data, x: x - d / 2, y: y - d / 2, width: d, height: d, fill: 'transparent' }));
    } else if (a.kind === 'belay' && a.at) {
      const d = Math.max(0.03 * W, 10 * k) * (a.size || 1), [x, y] = px(a.at);
      if (isSel) marks.push(sv('circle', { cx: x, cy: y, r: d * 0.66, fill: 'none', stroke: '#2b7cff', 'stroke-width': 3 * k, 'pointer-events': 'none' }));
      marks.push(sv('use', { ...data, href: BELAY_SPRITE + a.belay, x: x - d / 2, y: y - d / 2, width: d, height: d }));
      // zone de prise : le symbole vient d'un sprite externe, sans prise tant qu'il n'est pas chargé ni sur ses vides
      if (data['data-an'] != null) marks.push(sv('rect', { ...data, x: x - d / 2, y: y - d / 2, width: d, height: d, fill: 'transparent' }));
    } else if (a.kind === 'text' && a.at) {
      // texte : comme le site et le PDF ; fond étiquette (défaut), contour ou aucun ; lignes alignées ; rotation
      // autour du centre ; trait de rappel jusqu'au point leader
      const b = annotTextBox(a, W, H, k), col = annotColor(a), halo = col === '#ffffff' ? '#111111' : '#ffffff';
      if (a.leader) {
        const lc = col === '#ffffff' ? '#111111' : col, [lx, ly] = px(a.leader);
        marks.push(sv('line', { x1: b.x, y1: b.y, x2: lx, y2: ly, stroke: '#fff', 'stroke-opacity': 0.85, 'stroke-width': lw * 2, 'stroke-linecap': 'round', 'pointer-events': 'none' }),
          sv('line', { x1: b.x, y1: b.y, x2: lx, y2: ly, stroke: lc, 'stroke-width': lw * 0.9, 'stroke-linecap': 'round', 'pointer-events': 'none' }),
          sv('circle', { cx: lx, cy: ly, r: lw * 1.6, fill: lc, stroke: '#fff', 'stroke-width': lw * 0.6, 'pointer-events': 'none' }));
      }
      const grp = sv('g', { ...data, transform: a.rotate ? `rotate(${a.rotate} ${b.x} ${b.y})` : null });
      const bx = b.x - b.bw / 2 - b.pad, by = b.y - b.bh / 2 - b.padY, bw = b.bw + 2 * b.pad, bh = b.bh + 2 * b.padY;
      // l'étiquette sert aussi de cible (transparente sans fond)
      grp.append(sv('rect', { x: bx, y: by, width: bw, height: bh, rx: b.fs * 0.35, fill: a.bg === 'contour' || a.bg === 'aucun' ? 'transparent' : halo, 'fill-opacity': a.bg ? 1 : 0.92 }));
      const al = a.align || 'center', tx = al === 'left' ? b.x - b.bw / 2 : al === 'right' ? b.x + b.bw / 2 : b.x;
      b.lines.forEach((line, n) => {
        const t = sv('text', { x: tx, y: b.y - b.bh / 2 + b.lh * (n + 0.5), 'font-size': b.fs, 'dominant-baseline': 'central', fill: col,
          stroke: a.bg === 'contour' ? halo : null, 'stroke-width': a.bg === 'contour' ? b.fs * 0.32 : null, 'stroke-linejoin': 'round', 'paint-order': 'stroke fill' });
        // propriétés posées par le CSSOM : elles passent devant la règle #ov text (et l'attribut style est refusé par la CSP)
        t.style.setProperty('font-family', annotFontFamily(a));
        t.style.setProperty('font-weight', a.weight === 'regular' ? '400' : '700');
        t.style.setProperty('font-style', a.italic ? 'italic' : 'normal');
        t.style.setProperty('text-anchor', al === 'left' ? 'start' : al === 'right' ? 'end' : 'middle');
        t.textContent = line;
        grp.append(t);
      });
      if (isSel) grp.append(sv('rect', { x: bx - 3 * k, y: by - 3 * k, width: bw + 6 * k, height: bh + 6 * k, rx: b.fs * 0.4, fill: 'none', stroke: '#2b7cff', 'stroke-width': 2.5 * k, 'pointer-events': 'none' }));
      marks.push(grp);
    }
  });
  g.append(...marks);
  // poignées : sommets de l'annotation choisie seule (ou en cours), trait provisoire jusqu'au pointeur
  const cur = opt.draft != null ? opt.draft : sels.length === 1 ? sels[0] : null;
  const a = cur != null && list ? list[cur] : null;
  if (opt.edit && a && a.points && !a.locked) {
    const last = a.points[a.points.length - 1];
    if (opt.draft != null && opt.ptr && last) {
      const ln = { x1: last[0] * W, y1: last[1] * H, x2: opt.ptr[0] * W, y2: opt.ptr[1] * H, 'pointer-events': 'none', 'stroke-linecap': 'round' };
      g.append(sv('line', { ...ln, stroke: '#fff', 'stroke-width': 5 * k }), sv('line', { ...ln, stroke: '#2b7cff', 'stroke-width': 2.5 * k, 'stroke-dasharray': `${6 * k} ${5 * k}` }));
    }
    a.points.forEach((p, j) => g.append(sv('circle', { 'data-anpt': cur + ':' + j, cx: p[0] * W, cy: p[1] * H, r: 6 * k, fill: '#fff', stroke: '#2b7cff', 'stroke-width': 2.5 * k, class: 'an-pt' })));
  }
  // poignée du bout du trait de rappel d'un texte choisi seul
  if (opt.edit && a && a.leader && !a.locked) g.append(sv('circle', { 'data-anpt': cur + ':L', cx: a.leader[0] * W, cy: a.leader[1] * H, r: 6 * k, fill: '#fff', stroke: '#2b7cff', 'stroke-width': 2.5 * k, class: 'an-pt' }));
  return g;
}

// Contrôleur d'édition. o : { list() (tableau modifiable, créé au besoin), commit() (avant une modification :
// historique), changed(full) (après : rendu, enregistrement ; full = barre et panneau à refaire), norm(ev) → [x, y]
// normalisé, ask(title, value) → Promise<string|null> ; facultatifs : snapPts() → points d'accroche venus d'ailleurs
// (nœuds des voies, normalisés), noSnap() → aimant suspendu, routes: { hidden(), toggle() } (masquer les voies),
// sprite (adresse des pictogrammes) }.
// Sélection : C.sels (indices, le dernier est la sélection principale C.sel). Une annotation verrouillée (locked) ne
// se choisit plus sur l'image, seulement dans la liste ; une annotation masquée (_hid, le temps de la séance) n'est
// plus dessinée dans l'éditeur.
// Styles enregistrés (`annot_styles:` du topo) : réglages nommés, partagés par toutes les photos du topo.
// Clés reprises par type : jamais la position, le texte ni la rotation.
const ANNOT_SAVED_KEYS = { path: ['style', 'head', 'size', 'color'], text: ['size', 'color', 'font', 'weight', 'italic', 'bg', 'align'], picto: ['picto', 'size'], belay: ['belay', 'size'], zone: ['color', 'fill'] };
const ANNOT_SAVED_MAX = 50;
let annotSavedP = null; // promesse de la liste
function annotSaved() {
  if (!annotSavedP) annotSavedP = api('/api/annot-styles').then(r => (r && r.styles) || []).catch(() => { annotSavedP = null; return []; });
  return annotSavedP;
}
async function annotSavedWrite(list) {
  const r = await api('/api/annot-styles', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ styles: list }) });
  annotSavedP = Promise.resolve((r && r.styles) || []);
  if (r && r.topo_mtime) { // topo.yaml a changé : pas de faux conflit sur la page Topo
    if (typeof topo !== 'undefined' && topo) topo.topoMTime = r.topo_mtime;
    document.dispatchEvent(new CustomEvent('topo-mtime', { detail: r.topo_mtime }));
  }
  document.dispatchEvent(new Event('annot-styles'));
  return annotSavedP;
}
// réglages de a à enregistrer sous name
function annotSavedFrom(a, name) {
  const s = { name, kind: a.kind };
  for (const k of ANNOT_SAVED_KEYS[a.kind] || []) {
    const v = a[k];
    if (v == null || v === '' || v === false || (k === 'size' && v === 1)) continue;
    s[k] = k === 'color' ? String(v).toLowerCase() : v;
  }
  if (a.kind === 'path' && !s.style) s.style = 'sentier';
  return s;
}
// applique le style s à a (les réglages absents du style reviennent au défaut)
function annotSavedApply(a, s) {
  for (const k of ANNOT_SAVED_KEYS[a.kind] || []) {
    if (k === 'picto' || k === 'belay' || k === 'style') { if (s[k]) a[k] = s[k]; continue; }
    if (s[k] == null || s[k] === '') delete a[k]; else a[k] = s[k];
  }
  if (a.kind === 'text' && a.font) annotFontFamily(a);
  return a;
}

const ANNOT_CLIP = 'croquis-annot-clip';
const ANNOT_SNAP_PX = 10; // rayon de l'aimant, en pixels d'écran
function annotController(o) {
  const C = { kind: 'path', style: 'sentier', head: 'effilee', picto: 'interdit', belay: 'rappel', fill: 'hachures', sels: [], draft: null, ptr: null, drag: null, box: null, snapAt: null, W: 1000, H: 1000, k: 1,
    saved: [], preset: {} }; // saved : styles enregistrés ; preset[type] : nom du style posé au prochain clic
  annotSaved().then(l => { C.saved = l; if (l.length) o.changed(true); });
  const onSaved = () => annotSaved().then(l => { C.saved = l; o.changed(true); });
  document.addEventListener('annot-styles', onSaved);
  C.dispose = () => document.removeEventListener('annot-styles', onSaved);
  const savedOf = kind => C.saved.filter(s => s.kind === kind);
  // nouvelle annotation : le style enregistré choisi dans la barre, s'il y en a un
  const born = a => { const s = savedOf(a.kind).find(x => x.name === C.preset[a.kind]); return s ? annotSavedApply(a, s) : a; };
  Object.defineProperty(C, 'sel', {
    get: () => (C.sels.length ? C.sels[C.sels.length - 1] : null),
    set: v => { C.sels = v == null ? [] : [v]; },
  });
  const list = () => o.list();
  const sizeOK = a => a.kind === 'path' ? a.points.length >= 2 : a.kind === 'zone' ? a.points.length >= 3 : true;
  const editable = i => { const a = list()[i]; return !!a && !a.locked && !a._hid; };
  const clone = a => { const c = JSON.parse(JSON.stringify(a)); delete c._hid; return c; };
  const ptsOf = a => a.points || (a.at ? (a.leader ? [a.at, a.leader] : [a.at]) : []);
  C.isSel = i => C.sels.includes(i);
  C.finish = () => {
    if (C.draft == null) return false;
    const L = list(), a = L[C.draft];
    if (a && !sizeOK(a)) { L.splice(C.draft, 1); C.sel = null; } else C.sel = C.draft;
    C.draft = null; o.changed(true);
    return true;
  };
  C.remove = () => {
    if (!C.sels.length) return false;
    o.commit();
    const L = list();
    [...C.sels].sort((a, b) => b - a).forEach(i => L.splice(i, 1));
    C.sels = []; C.draft = null; o.changed(true);
    return true;
  };
  C.setKind = k => { C.finish(); C.kind = k; C.sel = null; o.changed(true); };
  C.reset = () => { C.sels = []; C.draft = null; C.drag = null; C.ptr = null; C.box = null; C.snapAt = null; };
  C.select = (i, add) => {
    if (i == null) C.sels = [];
    else if (add) C.sels = C.isSel(i) ? C.sels.filter(j => j !== i) : [...C.sels, i];
    else C.sels = [i];
    o.changed(true);
  };
  C.selectAll = () => { C.finish(); C.sels = list().map((_, i) => i).filter(editable); o.changed(true); return true; };
  // ordre d'affichage : la dernière annotation est dessinée au-dessus. dir : +1 avancer, -1 reculer
  C.reorder = dir => {
    if (!C.sels.length) return false;
    const L = list(), n = L.length, picked = new Set(C.sels);
    o.commit();
    const ids = L.map((_, i) => i);
    const order = dir > 0 ? [...ids].reverse() : ids;
    for (const i of order) {
      if (!picked.has(i)) continue;
      const pos = ids.indexOf(i), to = pos + dir;
      if (to < 0 || to >= n || picked.has(ids[to])) continue;
      [ids[pos], ids[to]] = [ids[to], ids[pos]];
    }
    const copy = ids.map(i => L[i]);
    L.splice(0, n, ...copy);
    C.sels = C.sels.map(i => ids.indexOf(i));
    o.changed(true);
    return true;
  };
  const shift = (a, dx, dy) => { const sh = q => annotPt([q[0] + dx, q[1] + dy]); if (a.at) a.at = sh(a.at); if (a.points) a.points = a.points.map(sh); return a; };
  // copies ajoutées en tête de liste, puis choisies ; dx, dy : décalage (normalisé)
  const insert = (items, dx, dy) => {
    if (!items.length) return false;
    o.commit();
    const L = list(), at = L.length;
    items.forEach(a => L.push(shift(clone(a), dx, dy)));
    C.sels = items.map((_, j) => at + j);
    o.changed(true);
    return true;
  };
  C.duplicate = () => insert(C.sels.map(i => list()[i]), 0.02, 0.02);
  C.copy = () => {
    if (!C.sels.length) return false;
    try { localStorage.setItem(ANNOT_CLIP, JSON.stringify(C.sels.map(i => clone(list()[i])))); } catch (e) { return false; }
    return true;
  };
  C.paste = () => {
    let items;
    try { items = JSON.parse(localStorage.getItem(ANNOT_CLIP) || 'null'); } catch (e) { items = null; }
    if (!Array.isArray(items) || !items.length) return false;
    // même photo, même endroit : décalé, sinon la copie cacherait l'original
    const same = new Set(list().map(a => JSON.stringify(clone(a))));
    const over = items.some(a => same.has(JSON.stringify(a)));
    return insert(items, over ? 0.02 : 0, over ? 0.02 : 0);
  };
  C.toggleLock = i => { const a = list()[i]; if (!a) return; o.commit(); if (a.locked) delete a.locked; else { a.locked = true; C.sels = C.sels.filter(j => j !== i); } o.changed(true); };
  C.toggleHide = i => { const a = list()[i]; if (!a) return; if (a._hid) delete a._hid; else { a._hid = true; C.sels = C.sels.filter(j => j !== i); } o.changed(true); };
  C.nudge = (dx, dy) => {
    const ids = C.sels.filter(editable);
    if (!ids.length) return false;
    o.commit();
    ids.forEach(i => shift(list()[i], dx, dy));
    o.changed(false);
    return true;
  };

  // aimant : sommet d'une autre annotation, ou point venu d'ailleurs (nœuds des voies), à moins de ANNOT_SNAP_PX
  // pixels d'écran ; skip : annotations à ignorer (celles que l'on déplace)
  const snap = (p, skip) => {
    C.snapAt = null;
    if (o.noSnap && o.noSnap()) return p;
    const tol = ANNOT_SNAP_PX * C.k;
    let best = null, bd = tol;
    const test = q => { const d = Math.hypot((q[0] - p[0]) * C.W, (q[1] - p[1]) * C.H); if (d < bd) { bd = d; best = q; } };
    list().forEach((a, i) => { if (!a._hid && !(skip && skip.has(i))) ptsOf(a).forEach(test); });
    if (o.snapPts) o.snapPts().forEach(test);
    if (!best) return p;
    C.snapAt = best;
    return [best[0], best[1]];
  };

  C.down = async ev => {
    const t = ev.target && ev.target.closest ? ev.target : ev.target.parentNode;
    const vx = t && t.closest('[data-anpt]'), an = t && t.closest('[data-an]');
    const p = o.norm(ev);
    C.snapAt = null;
    if (vx && C.sels.length <= 1) {
      const [si, sj] = vx.dataset.anpt.split(':'), i = +si, j = sj === 'L' ? 'L' : +sj;
      C.drag = { type: 'vertex', i, j, moved: false };
      return true;
    }
    if (an && C.draft == null) {
      const i = +an.dataset.an;
      if (ev.shiftKey) { C.select(i, true); return true; }
      if (!C.isSel(i)) C.select(i);
      const ids = C.sels.filter(editable);
      C.drag = { type: 'move', ids, p0: p, orig: ids.map(j => clone(list()[j])), moved: false };
      return true;
    }
    if (ev.shiftKey && C.draft == null) { C.box = { p0: p, p1: p, add: C.sels.slice() }; return true; } // Maj + glisser : cadre de sélection
    if (p[0] < 0 || p[0] > 1 || p[1] < 0 || p[1] > 1) return true;
    const L = list(), q = annotPt(snap(p));
    if (C.draft != null) { o.commit(); L[C.draft].points.push(q); o.changed(false); return true; }
    if (C.sels.length) { C.sels = []; o.changed(true); return true; } // un clic sur le fond quitte d'abord la sélection
    if (C.kind === 'path' || C.kind === 'zone') {
      o.commit();
      L.push(born(C.kind === 'path' ? { kind: 'path', style: C.style, ...(C.head !== 'effilee' ? { head: C.head } : {}), points: [q] } : { kind: 'zone', points: [q], text: '', period: '', ...(C.fill === 'hachures' ? {} : { fill: C.fill }) }));
      C.draft = L.length - 1; C.sel = C.draft; o.changed(true);
    } else if (C.kind === 'picto') {
      o.commit(); L.push(born({ kind: 'picto', picto: C.picto, at: q, size: 1 })); C.sel = L.length - 1; o.changed(true);
    } else if (C.kind === 'belay') {
      o.commit(); L.push(born({ kind: 'belay', belay: C.belay, at: q, size: 1 })); C.sel = L.length - 1; o.changed(true);
    } else if (C.kind === 'text') {
      await new Promise(r => setTimeout(r, 0)); // appelé pendant l'appui : la fin de l'appui ôterait le curseur du champ de la fenêtre
      const s = await o.ask(tr('Texte d\'indication'), '');
      if (s && s.trim()) { o.commit(); list().push(born({ kind: 'text', at: q, text: s.trim().slice(0, ANNOT_TEXT_MAX), size: 1 })); C.sel = list().length - 1; o.changed(true); }
    }
    return true;
  };
  C.move = ev => {
    const p = o.norm(ev);
    if (C.box) { C.box.p1 = p; o.changed(false); return true; }
    if (!C.drag) {
      if (C.draft != null) { C.ptr = snap(p); o.changed(false); return true; }
      return false;
    }
    const d = C.drag;
    if (d.type === 'vertex') {
      const a = list()[d.i];
      if (!a) return true;
      if (!d.moved) { d.moved = true; o.commit(); }
      if (d.j === 'L') a.leader = annotPt(snap(p, new Set([d.i])));
      else a.points[d.j] = annotPt(snap(p, new Set([d.i])));
    } else {
      if (!d.ids.length) return true;
      if (!d.moved) { d.moved = true; o.commit(); }
      // une seule annotation à un point (texte, picto) : elle s'accroche ; sinon le groupe suit le pointeur
      let dx = p[0] - d.p0[0], dy = p[1] - d.p0[1];
      if (d.ids.length === 1 && d.orig[0].at) { const s = snap([d.orig[0].at[0] + dx, d.orig[0].at[1] + dy], new Set(d.ids)); dx = s[0] - d.orig[0].at[0]; dy = s[1] - d.orig[0].at[1]; }
      d.ids.forEach((i, j) => { const a = list()[i], src = d.orig[j]; if (src.at) a.at = annotPt([src.at[0] + dx, src.at[1] + dy]); if (src.points) a.points = src.points.map(q => annotPt([q[0] + dx, q[1] + dy])); });
    }
    o.changed(false);
    return true;
  };
  C.up = () => {
    if (C.box) {
      const b = C.box, x0 = Math.min(b.p0[0], b.p1[0]), x1 = Math.max(b.p0[0], b.p1[0]), y0 = Math.min(b.p0[1], b.p1[1]), y1 = Math.max(b.p0[1], b.p1[1]);
      const inside = q => q[0] >= x0 && q[0] <= x1 && q[1] >= y0 && q[1] <= y1;
      const hit = list().map((a, i) => i).filter(i => editable(i) && ptsOf(list()[i]).some(inside));
      C.sels = [...new Set([...b.add, ...hit])];
      C.box = null; o.changed(true);
      return true;
    }
    const had = !!C.drag; C.drag = null; C.snapAt = null;
    if (had) o.changed(true);
    return had;
  };
  C.key = ev => {
    const k = ev.key;
    if (k === 'Enter' && C.draft != null) { ev.preventDefault(); return C.finish(); }
    if (k === 'Escape') {
      if (C.draft != null) { ev.preventDefault(); return C.finish(); }
      if (C.sels.length) { ev.preventDefault(); C.sels = []; o.changed(true); return true; }
      return false;
    }
    if ((k === 'Delete' || k === 'Backspace') && C.draft != null) {
      ev.preventDefault(); o.commit();
      const a = list()[C.draft]; a.points.pop();
      if (!a.points.length) { list().splice(C.draft, 1); C.draft = null; C.sel = null; o.changed(true); } else o.changed(false);
      return true;
    }
    if ((k === 'Delete' || k === 'Backspace') && C.sels.length) { ev.preventDefault(); return C.remove(); }
    // flèches : décaler la sélection d'un pixel (Maj : 10)
    const arrows = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };
    if (arrows[k] && C.sels.length && C.draft == null) {
      ev.preventDefault();
      const s = (ev.shiftKey ? 10 : 1) * C.k;
      return C.nudge(arrows[k][0] * s / C.W, arrows[k][1] * s / C.H);
    }
    return false;
  };
  // Ctrl (ou Cmd) + touche : D dupliquer, C copier, V coller (d'une photo à l'autre), A tout choisir
  C.modKey = ev => {
    if (ev.altKey || ev.shiftKey) return false;
    const k = ev.key.toLowerCase();
    const done = r => { if (r) ev.preventDefault(); return r; };
    if (k === 'd') { ev.preventDefault(); return C.duplicate() || true; }
    if (k === 'c') return done(C.copy());
    if (k === 'v') return done(C.paste());
    if (k === 'a') { ev.preventDefault(); return C.selectAll(); }
    return false;
  };
  C.layer = (W, H, k) => {
    C.W = W; C.H = H; C.k = k;
    const g = annotLayer(list(), W, H, k, { sels: C.sels, draft: C.draft, ptr: C.ptr, edit: true });
    if (C.box) {
      const b = C.box, x = Math.min(b.p0[0], b.p1[0]) * W, y = Math.min(b.p0[1], b.p1[1]) * H;
      g.append(sv('rect', { x, y, width: Math.abs(b.p1[0] - b.p0[0]) * W, height: Math.abs(b.p1[1] - b.p0[1]) * H, fill: 'rgba(43,124,255,.08)', stroke: '#2b7cff', 'stroke-width': 1.5 * k, 'stroke-dasharray': `${5 * k} ${4 * k}`, 'pointer-events': 'none' }));
    }
    if (C.snapAt) g.append(sv('circle', { cx: C.snapAt[0] * W, cy: C.snapAt[1] * H, r: 9 * k, fill: 'none', stroke: '#ff9800', 'stroke-width': 2.5 * k, 'pointer-events': 'none' }));
    return g;
  };

  const forgetBtn = (kind, name) => h('button', { class: 'btn small', type: 'button', title: tr('Oublier ce style pour tout le topo (les annotations déjà posées gardent leurs réglages)'), onclick: async () => {
    try { await annotSavedWrite((await annotSaved()).filter(s => !(s.kind === kind && s.name === name))); delete C.preset[kind]; toast(tr('Style « {0} » oublié', name)); } catch (e) { toast(e.message, 'error'); }
  } }, tr('Oublier'));

  // ce que pose le prochain clic : { label, icon } (style enregistré, sinon style, pictogramme, relais ou remplissage)
  C.next = () => {
    const k = C.kind, p = savedOf(k).find(s => s.name === C.preset[k]);
    if (p) return { label: p.name, icon: annotSavedApply({ kind: k }, p) };
    if (k === 'text') return { label: tr('Texte'), icon: { kind: k } };
    const [key, opts] = { path: ['style', ANNOT_STYLES], picto: ['picto', ANNOT_PICTOS_ALL], belay: ['belay', ANNOT_BELAYS], zone: ['fill', ANNOT_FILLS] }[k];
    const name = opts.find(x => x[0] === C[key])[1];
    return { label: k === 'zone' ? tr('Zone') + ' : ' + name.toLowerCase() : name, icon: { kind: k, [key]: k === 'zone' && C.fill === 'hachures' ? null : C[key] } };
  };
  // boîte à outils : tout ce qui se pose, en un clic. Contrairement à la barre, un clic choisit toujours la prochaine
  // annotation : celle qui était choisie est quittée, jamais transformée (ses réglages sont dans le panneau).
  // Renvoie { node, sync } : sync met à jour les boutons sans les refaire (le curseur du clavier y reste).
  C.palette = () => {
    const tools = [], saved = h('div', { class: 'antools' }), foot = h('div', { class: 'anfoot' });
    let shown = null;
    const tool = (kind, key, v, label, icon) => {
      const b = h('button', { class: 'antool', type: 'button', title: label, 'aria-label': label, 'data-tool': key ? kind + ':' + v : kind, onclick: () => {
        if (key) C[key] = v;
        delete C.preset[kind]; C.setKind(kind);
      } }, annotIcon(icon, o.sprite));
      tools.push({ b, label, kind, on: () => C.kind === kind && !C.preset[kind] && (!key || C[key] === v) });
      return b;
    };
    const group = (label, ...kids) => h('div', { class: 'angrp', role: 'group', 'aria-label': label }, h('div', { class: 'angrpt' }, label), h('div', { class: 'antools' }, ...kids));
    const mine = h('div', { class: 'angrp', role: 'group', 'aria-label': tr('Styles enregistrés') }, h('div', { class: 'angrpt' }, tr('Styles enregistrés')), saved);
    const node = h('div', { class: 'anpalette' }, h('div', { class: 'angrps' },
      group(tr('Chemins et traits'), ...ANNOT_STYLES.map(([v, l]) => tool('path', 'style', v, l, { kind: 'path', style: v }))),
      group(tr('Texte et zones'), tool('text', null, null, tr('Texte'), { kind: 'text' }),
        ...ANNOT_FILLS.map(([v, l]) => tool('zone', 'fill', v, tr('Zone') + ' : ' + l.toLowerCase(), { kind: 'zone', fill: v === 'hachures' ? null : v }))),
      group(tr('Panneaux'), ...ANNOT_PICTOS.map(([v, l]) => tool('picto', 'picto', v, l, { kind: 'picto', picto: v }))),
      group(tr('Terrain'), ...ANNOT_LAND.map(([v, l]) => tool('picto', 'picto', v, l, { kind: 'picto', picto: v }))),
      group(tr('Relais hors voie'), ...ANNOT_BELAYS.map(([v, l]) => tool('belay', 'belay', v, l, { kind: 'belay', belay: v }))), mine), foot);
    const sync = () => {
      if (shown !== C.saved) {
        shown = C.saved;
        saved.replaceChildren(...shown.map(s => h('button', { class: 'antool wide', type: 'button', title: s.name, 'data-kind': s.kind, 'data-name': s.name, onclick: () => { C.preset[s.kind] = s.name; C.setKind(s.kind); } },
          annotIcon(annotSavedApply({ kind: s.kind }, s), o.sprite), h('span', null, s.name))));
        mine.hidden = !shown.length;
      }
      const p = savedOf(C.kind).find(s => s.name === C.preset[C.kind]);
      if (!p) delete C.preset[C.kind];
      for (const t of tools) t.b.setAttribute('aria-pressed', String(t.on()));
      for (const b of saved.children) b.setAttribute('aria-pressed', String(!!p && b.dataset.kind === p.kind && b.dataset.name === p.name));
      foot.replaceChildren(h('strong', null, C.next().label), h('span', null, C.draft != null ? tr('Cliquez la suite.')
        : C.kind === 'path' ? tr('Cliquez les points, puis Terminer.') : C.kind === 'zone' ? tr('Cliquez les coins, puis Terminer.') : tr('Cliquez sur la photo où le poser.')),
      C.draft != null ? h('button', { class: 'btn small primary', type: 'button', onclick: () => C.finish() }, tr('Terminer')) : p ? forgetBtn(p.kind, p.name) : '');
    };
    sync();
    return { node, sync };
  };

  // barre d'outils : les types, et le réglage de ce que le prochain clic pose
  C.toolbar = () => {
    const box = h('div', { class: 'annotbar' });
    box.append(h('div', { class: 'seg', role: 'group', 'aria-label': tr('Type d\'annotation') }, ANNOT_KINDS.map(t =>
      h('button', { class: 'btn small', type: 'button', title: t.tip, 'aria-pressed': String(C.kind === t.id), onclick: () => C.setKind(t.id) }, t.label))));
    // choix du type (style, pictogramme, relais) : il vaut pour le prochain clic ET pour les annotations choisies de ce
    // type (juste après la pose, l'annotation posée est choisie : changer le type la change, comme dans le panneau)
    const typeSel = (key, opts, next, cur) => {
      const L = list(), on = C.sels.filter(i => L[i] && L[i].kind === C.kind && !L[i].locked);
      const val = on.length ? (L[on[on.length - 1]][key] || C[key]) : C[key];
      box.append(annotSelect(opts, val, v => {
        C[key] = v;
        const LL = list(), sel = C.sels.filter(i => LL[i] && LL[i].kind === C.kind && !LL[i].locked);
        if (!sel.length) return;
        o.commit(); sel.forEach(i => { LL[i][key] = v; }); o.changed(true);
      }, on.length ? cur + (on.length > 1 ? ' (' + on.length + ' choisis)' : '') : next));
    };
    if (C.kind === 'path') typeSel('style', ANNOT_STYLES, tr('Style du prochain chemin'), tr('Style du chemin choisi'));
    if (C.kind === 'path' && ANNOT_HEADS.includes(C.style)) {
      const L = list(), on = C.sels.filter(i => L[i] && L[i].kind === 'path' && !L[i].locked && ANNOT_HEADS.includes(L[i].style || 'sentier'));
      box.append(annotHeadPicker(on.length ? (L[on[on.length - 1]].head || 'effilee') : C.head, v => {
        C.head = v;
        const LL = list(), sel = C.sels.filter(i => LL[i] && LL[i].kind === 'path' && !LL[i].locked && ANNOT_HEADS.includes(LL[i].style || 'sentier'));
        if (sel.length) { o.commit(); sel.forEach(i => { if (v === 'effilee') delete LL[i].head; else LL[i].head = v; }); }
        o.changed(true);
      }));
    }
    if (C.kind === 'picto') typeSel('picto', ANNOT_PICTOS_ALL, tr('Prochain pictogramme'), tr('Pictogramme choisi'));
    if (C.kind === 'belay') typeSel('belay', ANNOT_BELAYS, tr('Prochain relais'), tr('Type du relais choisi'));
    const mine = savedOf(C.kind);
    if (mine.length) {
      if (C.preset[C.kind] && !mine.some(s => s.name === C.preset[C.kind])) delete C.preset[C.kind];
      const kind = C.kind;
      box.append(annotSelect([['', tr('Sans style enregistré')], ...mine.map(s => [s.name, '★ ' + s.name])], C.preset[kind] || '', v => { if (v) C.preset[kind] = v; else delete C.preset[kind]; o.changed(true); }, tr('Style enregistré de la prochaine annotation')));
      const cur = C.preset[kind];
      if (cur) box.append(forgetBtn(kind, cur));
    }
    if (C.draft != null) box.append(h('button', { class: 'btn small primary', type: 'button', onclick: () => C.finish() }, tr('Terminer')));
    return box;
  };

  // panneau : la liste des annotations (la plus haute en tête), masquer, verrouiller ; les réglages de la sélection
  C.panel = () => {
    const L = list();
    const box = h('div', { class: 'annotpanel' });
    const head = h('div', { class: 'anhead' }, h('strong', null, L.length ? L.length + (L.length > 1 ? ' annotations' : ' annotation') : tr('Aucune annotation')));
    if (o.routes) {
      const hid = o.routes.hidden();
      head.append(h('button', { class: 'btn small', type: 'button', 'aria-pressed': String(hid), title: tr('Masquer les voies pour mieux voir la photo (H)'), onclick: () => o.routes.toggle() }, hid ? tr('Afficher les voies') : tr('Masquer les voies')));
    }
    box.append(head);
    if (!L.length) {
      box.append(h('p', { class: 'note' }, tr('Choisissez ce que vous voulez poser (bouton au-dessus de la photo), puis cliquez sur la photo.')));
      return box;
    }
    const ol = h('ol', { class: 'anlist', 'aria-label': tr('Annotations, de la plus haute à la plus basse') });
    for (let i = L.length - 1; i >= 0; i--) {
      const a = L[i], on = C.isSel(i);
      const pick = ev => { if (a.locked || a._hid) return; C.select(i, ev.shiftKey || ev.ctrlKey || ev.metaKey); };
      ol.append(h('li', { class: 'anitem' + (on ? ' on' : '') + (a._hid ? ' hid' : '') + (a.locked ? ' locked' : '') },
        h('button', { type: 'button', class: 'anpick', 'aria-pressed': String(on), title: a.locked ? tr('Verrouillée : déverrouillez-la pour la modifier') : tr('Choisir (Maj : ajouter à la sélection)'), onclick: pick },
          annotIcon(a, o.sprite), h('span', { class: 'anlabel' }, annotLabel(a))),
        h('button', { type: 'button', class: 'anicon', 'aria-pressed': String(!!a._hid), title: a._hid ? tr('Afficher') : tr('Masquer (le temps de la séance)'), 'aria-label': (a._hid ? tr('Afficher ') : tr('Masquer ')) + annotLabel(a), onclick: () => C.toggleHide(i) }, annotGlyph(a._hid ? 'eyeoff' : 'eye')),
        h('button', { type: 'button', class: 'anicon', 'aria-pressed': String(!!a.locked), title: a.locked ? tr('Déverrouiller') : tr('Verrouiller : ne se choisit plus sur la photo'), 'aria-label': (a.locked ? tr('Déverrouiller ') : tr('Verrouiller ')) + annotLabel(a), onclick: () => C.toggleLock(i) }, annotGlyph(a.locked ? 'lock' : 'unlock'))));
    }
    box.append(ol);
    const n = C.sels.length;
    if (n) {
      box.append(h('div', { class: 'anacts' },
        h('button', { class: 'btn small', type: 'button', title: tr('Dupliquer (Ctrl+D)'), onclick: () => C.duplicate() }, tr('Dupliquer')),
        h('button', { class: 'btn small', type: 'button', title: tr('Copier, pour coller sur une autre photo (Ctrl+C, puis Ctrl+V)'), onclick: () => { if (C.copy() && typeof toast === 'function') toast(n > 1 ? n + tr(' annotations copiées : Ctrl+V pour les coller') : tr('Annotation copiée : Ctrl+V pour la coller')); } }, tr('Copier')),
        h('button', { class: 'btn small', type: 'button', title: tr('Passer devant'), onclick: () => C.reorder(1) }, tr('Avancer')),
        h('button', { class: 'btn small', type: 'button', title: tr('Passer derrière'), onclick: () => C.reorder(-1) }, tr('Reculer')),
        h('button', { class: 'btn small danger', type: 'button', title: tr('Supprimer (Suppr)'), onclick: () => C.remove() }, tr('Supprimer'))));
    }
    if (n === 1) box.append(C.props(L[C.sel]));
    else if (n > 1) box.append(h('p', { class: 'note' }, n + tr(' annotations choisies : glissez-en une pour déplacer le groupe, flèches du clavier pour l\'ajuster.')));
    return box;
  };
  // réglages d'un texte : lignes, police, gras, italique, alignement, fond, taille, couleur, rotation, rappel
  C.textProps = (a, row, size, set, touch) => {
    const area = h('textarea', { rows: Math.min(6, Math.max(2, (a.text || '').split('\n').length)), maxlength: ANNOT_TEXT_MAX, 'aria-label': tr('Texte'), class: 'antext',
      oninput: e => { touch(); a.text = e.target.value.split('\n').slice(0, 8).join('\n'); o.changed(false); } }, a.text || '');
    const fonts = h('datalist', { id: 'anfonts' });
    const font = h('input', { type: 'text', list: 'anfonts', value: a.font || '', placeholder: tr('Police des titres'), 'aria-label': tr('Police'), autocomplete: 'off',
      onchange: e => set('font', e.target.value.trim()) });
    if (typeof coverFonts === 'function') {
      coverFonts().then(list => {
        fonts.replaceChildren(...(list ? list.fonts : []).map(f => h('option', { value: f.name }, f.source === 'theme' ? tr('thème') : 'machine')));
        if (list && !a.font) font.placeholder = (list.title || tr('Police des titres')) + ' (titres)';
      }).catch(() => { /* liste indisponible : saisie libre */ });
    }
    const tog = (label, key, on, off, tip) => h('button', { type: 'button', class: 'btn small', 'aria-pressed': String(key === 'weight' ? a.weight !== 'regular' : !!a[key]), title: tip,
      onclick: () => set(key, key === 'weight' ? (a.weight === 'regular' ? null : 'regular') : (a[key] ? null : on)) }, label);
    const rot = h('input', { type: 'range', min: -90, max: 90, step: 1, value: a.rotate || 0, 'aria-label': tr('Rotation (degrés)'),
      oninput: e => { touch(); const v = +e.target.value; if (v) a.rotate = v; else delete a.rotate; out.textContent = v + '°'; o.changed(false); } });
    const out = h('output', null, (a.rotate || 0) + '°');
    const lead = h('label', { class: 'anck' }, h('input', { type: 'checkbox', checked: !!a.leader,
      onchange: e => set('leader', e.target.checked ? annotPt([a.at[0] + 0.06, a.at[1] + 0.08]) : null) }), tr('Trait de rappel (glissez son bout)'));
    return [row(tr('Texte'), area), row(tr('Police'), h('span', { class: 'anrow' }, font, fonts)),
      row(tr('Style'), h('span', { class: 'anrow' }, tog(tr('G'), 'weight', null, null, tr('Gras')), tog('I', 'italic', true, null, tr('Italique')),
        annotSelect([['center', tr('Centré')], ['left', tr('À gauche')], ['right', tr('À droite')]], a.align || 'center', v => set('align', v === 'center' ? null : v), tr('Alignement des lignes')))),
      row(tr('Fond'), annotSelect([['etiquette', tr('Étiquette')], ['contour', tr('Contour')], ['aucun', tr('Aucun')]], a.bg || 'etiquette', v => set('bg', v === 'etiquette' ? null : v), tr('Fond du texte'))),
      row(tr('Taille'), size()), row(tr('Couleur'), annotSwatches(a, set)), row(tr('Rotation'), h('span', { class: 'anrow' }, rot, out)), lead];
  };
  // styles enregistrés : appliquer l'un d'eux à a, enregistrer les réglages de a, en oublier un
  C.savedRow = a => {
    const mine = savedOf(a.kind);
    const apply = v => { const s = mine.find(x => x.name === v); if (!s) return; o.commit(); annotSavedApply(a, s); if (a.kind === 'path') C.style = a.style; o.changed(true); };
    const save = async () => {
      const name = await o.ask(tr('Nom du style (pour tout le topo)'), '');
      const n = (name || '').trim().slice(0, 40);
      if (!n) return;
      const all = (await annotSaved()).filter(s => !(s.kind === a.kind && s.name.toLowerCase() === n.toLowerCase()));
      if (all.length >= ANNOT_SAVED_MAX) { toast(tr('Trop de styles enregistrés ({0} au plus)', ANNOT_SAVED_MAX), 'error'); return; }
      try { await annotSavedWrite([...all, annotSavedFrom(a, n)]); C.preset[a.kind] = n; toast(tr('Style « {0} » enregistré : choisissez-le dans la barre pour vos prochaines annotations', n)); } catch (e) { toast(e.message, 'error'); }
    };
    const ctl = h('span', { class: 'anrow' });
    if (mine.length) ctl.append(annotSelect([['', tr('Appliquer…')], ...mine.map(s => [s.name, '★ ' + s.name])], '', apply, tr('Appliquer un style enregistré')));
    ctl.append(h('button', { class: 'btn small', type: 'button', title: tr('Enregistrer ces réglages sous un nom, pour toutes les photos du topo'), onclick: save }, tr('Enregistrer…')));
    return h('div', { class: 'anfield' }, h('span', null, tr('Style enregistré')), ctl);
  };
  // l'annotation touchée sur la photo : son réglage principal et « Supprimer », le reste replié ; all : ouvrir la liste
  C.kindOf = () => { const a = list()[C.sel]; return a ? annotLabel({ ...a, text: '' }) : ''; };
  C.card = all => {
    const a = list()[C.sel], n = list().length, rows = [...C.props(a).children];
    const main = rows.splice(1, a.kind === 'zone' || a.kind === 'picto' ? 2 : 1); // la première ligne : les styles enregistrés
    return h('div', { class: 'annotpanel' }, h('div', { class: 'anprops' }, ...main,
      h('details', { class: 'anmore', open: C.more || null, ontoggle: ev => { C.more = ev.target.open; } }, h('summary', null, tr('Autres réglages')), h('div', { class: 'anprops' }, ...rows))),
    h('div', { class: 'anacts' }, h('button', { class: 'btn', type: 'button', onclick: () => C.duplicate() }, tr('Dupliquer')),
      h('button', { class: 'btn danger', type: 'button', id: 'f-an-del', onclick: () => C.remove() }, tr('Supprimer'))),
    n > 1 ? h('button', { class: 'linkbtn', type: 'button', id: 'f-an-all', onclick: all }, tr('Toutes les annotations ({0})', n)) : null);
  };
  // réglages de l'annotation a
  C.props = a => {
    const box = h('div', { class: 'anprops' });
    box.append(C.savedRow(a));
    let once = false;
    const touch = () => { if (!once) { once = true; o.commit(); } };
    const row = (label, ctl) => h('label', { class: 'anfield' }, h('span', null, label), ctl);
    const txt = (val, label, on, ph) => h('input', { type: 'text', value: val || '', maxlength: ANNOT_TEXT_MAX, placeholder: ph || '', 'aria-label': label, oninput: e => { touch(); on(e.target.value); o.changed(false); } });
    const size = label => h('input', { type: 'range', min: 0.5, max: 3, step: 0.1, value: a.size || 1, 'aria-label': label || tr('Taille'), oninput: e => { touch(); a.size = +e.target.value; o.changed(false); } });
    const set = (key, v) => { o.commit(); if (v == null || v === '') delete a[key]; else a[key] = v; o.changed(true); };
    if (a.kind === 'path') box.append(...[row(tr('Style'), annotSelect(ANNOT_STYLES, a.style || 'sentier', v => { o.commit(); a.style = v; C.style = v; o.changed(true); }, tr('Style du chemin'))),
      ANNOT_HEADS.includes(a.style || 'sentier') ? h('div', { class: 'anfield' }, h('span', null, tr('Pointe')), annotHeadPicker(a.head || 'effilee', v => { C.head = v; set('head', v === 'effilee' ? null : v); })) : null,
      row(tr('Couleur'), annotSwatches(a, set)), row(tr('Épaisseur'), size(tr('Épaisseur'))),
      row(tr('Légende'), txt(a.text, tr('Libellé dans la légende'), v => { a.text = v; }, tr('ex. Sentier d\'accès (facultatif)')))].filter(Boolean)); // sans pointe : rien, pas le mot « null »
    if (a.kind === 'text') box.append(...C.textProps(a, row, size, set, touch));
    if (a.kind === 'belay') box.append(row(tr('Relais'), annotSelect(ANNOT_BELAYS, a.belay, v => { o.commit(); a.belay = v; C.belay = v; o.changed(true); }, tr('Type de relais'))), row(tr('Taille'), size()), row(tr('Précision'), txt(a.text, tr('Précision (légende)'), v => { a.text = v; }, tr('ex. 2 × 30 m, dans la légende'))));
    if (a.kind === 'picto') box.append(row(tr('Pictogramme'), annotSelect(ANNOT_PICTOS_ALL, a.picto, v => { o.commit(); a.picto = v; C.picto = v; o.changed(true); }, tr('Pictogramme'))), row(tr('Taille'), size()), row(tr('Précision'), txt(a.text, tr('Précision (légende)'), v => { a.text = v; }, tr('facultatif, au survol sur la page web'))));
    if (a.kind === 'zone') box.append(row(tr('Motif'), txt(a.text, tr('Motif'), v => { a.text = v; }, tr('ex. nidification du faucon'))), row(tr('Période'), txt(a.period, tr('Période'), v => { a.period = v; }, tr('ex. 15 fév. – 30 juin'))),
      row(tr('Remplissage'), annotSelect(ANNOT_FILLS, a.fill || 'hachures', v => set('fill', v === 'hachures' ? null : v), tr('Remplissage de la zone'))), row(tr('Couleur'), annotSwatches(a, set)),
      h('p', { class: 'note' }, tr('Une zone rouge hachurée est une zone interdite : son motif et sa période s\'affichent avec les avertissements du secteur.')));
    return box;
  };
  return C;
}

// nuancier : couleurs proposées, couleur libre, retour à celle du style
function annotSwatches(a, set) {
  const cur = annotColor(a);
  const box = h('div', { class: 'answatches', role: 'group', 'aria-label': tr('Couleur') });
  for (const [c, name] of ANNOT_PALETTE) {
    box.append(h('button', { type: 'button', class: 'answatch', style: `--sw:${c}`, title: name, 'aria-label': name, 'aria-pressed': String(cur === c), onclick: () => set('color', c) }));
  }
  box.append(h('input', { type: 'color', value: cur, title: tr('Autre couleur'), 'aria-label': tr('Autre couleur'), onchange: e => set('color', e.target.value.toLowerCase()) }));
  if (a.color) box.append(h('button', { type: 'button', class: 'btn small', title: tr('Couleur par défaut du style'), onclick: () => set('color', null) }, tr('Défaut')));
  return box;
}

const annotSelect = (opts, val, on, label) => h('select', { 'aria-label': label, title: label, onchange: e => on(e.target.value) },
  opts.map(([v, l]) => h('option', { value: v, selected: v === val }, l)));

// libellé d'une annotation dans la liste
function annotLabel(a) {
  const kind = (ANNOT_KINDS.find(k => k.id === a.kind) || { label: a.kind }).label;
  if (a.kind === 'text') return a.text || tr('Texte');
  if (a.kind === 'picto') { const p = ANNOT_PICTOS_ALL.find(x => x[0] === a.picto); return (p ? p[1] : tr('Picto')) + (a.text ? ' — ' + a.text : ''); }
  if (a.kind === 'path') { const s = ANNOT_STYLES.find(x => x[0] === (a.style || 'sentier')); return a.text ? a.text : s ? s[1] : kind; }
  if (a.kind === 'zone') return tr('Zone') + (a.text ? ' — ' + a.text : '');
  if (a.kind === 'belay') { const b = ANNOT_BELAYS.find(x => x[0] === a.belay); return (b ? b[1] : tr('Relais')) + (a.text ? ' — ' + a.text : ''); }
  return kind;
}
// icône d'une annotation dans la liste (pictogramme : son dessin)
function annotIcon(a, sprite) {
  const box = { class: 'anico', width: 18, height: 18, viewBox: '0 0 24 24', 'aria-hidden': 'true', focusable: 'false' };
  if (a.kind === 'picto') return sv('svg', box, sv('use', { href: (sprite || '/_edit/pictos.svg') + '#pic-' + a.picto }));
  if (a.kind === 'belay') return sv('svg', box, sv('use', { href: BELAY_SPRITE + a.belay }));
  if (a.kind === 'text') return sv('svg', box, sv('text', { x: 12, y: 18, 'text-anchor': 'middle', 'font-size': 17, 'font-weight': 700, fill: annotColor(a) === '#ffffff' ? 'currentColor' : annotColor(a) }, 'T'));
  if (a.kind === 'zone') return sv('svg', box, sv('path', { d: 'M4 6L18 3L21 17L7 21Z', fill: a.fill === 'teinte' ? annotColor(a) : 'none', 'fill-opacity': 0.3, stroke: annotColor(a), 'stroke-width': 2, 'stroke-dasharray': '3 2' }), a.fill ? null : sv('path', { d: 'M8 17L16 7M11 18L18 10', stroke: annotColor(a), 'stroke-width': 1.5 }));
  const st = a.style || 'sentier';
  const tip = d => sv('path', { d, fill: 'none', stroke: annotColor(a), 'stroke-width': 2.2, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' });
  return sv('svg', box, sv('path', { d: 'M3 18C8 18 9 7 14 7S19 12 21 6', fill: 'none', stroke: annotColor(a), 'stroke-width': st === 'linkup' ? 3 : 2.4, 'stroke-linecap': 'round', 'stroke-dasharray': st === 'sentier' ? '4 3' : st === 'limite' ? '6 3' : st === 'rappel' ? '6 2 1.5 2' : st === 'linkup' ? '0.1 4.4' : null }),
    ANNOT_HEADS.includes(st) ? tip('M16.5 8L21 5L23 10') : null, st === 'double' ? tip('M7 14L3 18L7.5 21.5') : null);
}
// petites icônes des boutons de la liste
function annotGlyph(name) {
  const s = { width: 16, height: 16, viewBox: '0 0 16 16', fill: 'none', stroke: 'currentColor', 'stroke-width': 1.5, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'aria-hidden': 'true', focusable: 'false' };
  if (name === 'eye') return sv('svg', s, sv('path', { d: 'M1.5 8S4 3.5 8 3.5 14.5 8 14.5 8 12 12.5 8 12.5 1.5 8 1.5 8z' }), sv('circle', { cx: 8, cy: 8, r: 2 }));
  if (name === 'eyeoff') return sv('svg', s, sv('path', { d: 'M2 2L14 14M6.5 4C7 3.7 7.5 3.5 8 3.5 12 3.5 14.5 8 14.5 8 14 9 13.3 9.9 12.5 10.6M9.5 11.9C9 12.2 8.5 12.5 8 12.5 4 12.5 1.5 8 1.5 8 2.1 6.9 2.9 6 3.7 5.3' }));
  if (name === 'lock') return sv('svg', s, sv('rect', { x: 3.5, y: 7, width: 9, height: 7, rx: 1.5 }), sv('path', { d: 'M5.5 7V5a2.5 2.5 0 0 1 5 0v2' }));
  return sv('svg', s, sv('rect', { x: 3.5, y: 7, width: 9, height: 7, rx: 1.5 }), sv('path', { d: 'M5.5 7V5a2.5 2.5 0 0 1 4.8-1' }));
}

// nettoyage avant envoi au serveur : seules les clés du modèle, annotations incomplètes retirées
function annotClean(list) {
  return (list || []).filter(a => a && (a.kind === 'path' ? a.points && a.points.length >= 2 : a.kind === 'zone' ? a.points && a.points.length >= 3 : a.kind === 'text' ? a.at && (a.text || '').trim() : a.kind === 'picto' ? a.at && a.picto : a.kind === 'belay' ? a.at && a.belay : false))
    .map(a => {
      const o = { kind: a.kind };
      if (a.kind === 'path') o.style = a.style || 'sentier';
      if (a.kind === 'path' && ANNOT_HEADS.includes(o.style) && a.head && a.head !== 'effilee') o.head = a.head;
      if (a.picto) o.picto = a.picto;
      if (a.kind === 'belay') o.belay = a.belay;
      if (a.at) o.at = a.at;
      if (a.points) o.points = a.points;
      if ((a.text || '').trim()) o.text = a.text.trim();
      if ((a.period || '').trim()) o.period = a.period.trim();
      if (a.size && a.size !== 1) o.size = Math.round(a.size * 100) / 100;
      if (a.color && (a.kind === 'path' || a.kind === 'zone' || a.kind === 'text')) o.color = a.color.toLowerCase();
      if (a.fill && a.kind === 'zone' && a.fill !== 'hachures') o.fill = a.fill;
      if (a.kind === 'text') {
        if ((a.font || '').trim()) o.font = a.font.trim();
        if (a.weight === 'regular') o.weight = 'regular';
        if (a.italic) o.italic = true;
        if (a.bg && a.bg !== 'etiquette') o.bg = a.bg;
        if (a.align && a.align !== 'center') o.align = a.align;
        if (a.rotate) o.rotate = Math.round(a.rotate * 10) / 10;
        if (a.leader) o.leader = a.leader;
        o.text = (a.text || '').split('\n').map(l => l.trim()).join('\n').trim();
      }
      if (a.locked) o.locked = true;
      return o;
    });
}

// Éditeur d'annotations d'un panorama (pages Site et Topo) : boîte modale, image ajustée à la largeur et panneau des
// annotations à côté, mêmes outils que l'éditeur de secteur. Renvoie la nouvelle liste (OK) ou null (Annuler).
// Ctrl+Z / Ctrl+Maj+Z : annuler / rétablir.
function annotPanoramaDialog(url, list) {
  return new Promise(resolve => {
    let L = JSON.parse(JSON.stringify(list || []));
    const undo = [], redo = [];
    let W = 1000, H = 500;
    const svg = sv('svg', { 'aria-hidden': 'true' });
    const img = h('img', { src: mediaAt(url, Math.min(window.innerWidth, 1400)), alt: tr('Panorama'), draggable: false });
    const stage = h('div', { class: 'anstage' }, img, svg);
        const side = h('div', { class: 'anside' });
    const help = h('p', { class: 'note' }, tr('Choisissez un outil puis cliquez sur l\'image. Cliquez une annotation pour la modifier ou la déplacer (Maj : en choisir plusieurs, Maj + glisser : un cadre) ; Suppr la retire.'));
    const C = annotController({
      list: () => L,
      commit: () => { undo.push(JSON.stringify(L)); if (undo.length > 200) undo.shift(); redo.length = 0; },
      changed: full => { draw(); if (full) refresh(); },
      norm: ev => { const r = stage.getBoundingClientRect(); return [(ev.clientX - r.left) / r.width, (ev.clientY - r.top) / r.height]; },
      ask: (title, value) => dialog({ title, confirm: tr('Poser'), fields: [{ label: tr('Texte'), value, maxlength: ANNOT_TEXT_MAX }], valid: v => !!v[0].trim() }).then(r => r ? r[0] : null),
      noSnap: () => noSnap,
    });
    let noSnap = false;
    C.kind = 'path';
    // la boîte à outils de l'éditeur de secteur, à gauche de l'image. Petit écran : un bouton, qui montre ce que pose le
    // prochain clic, l'ouvre au-dessus de l'image ; elle se referme dès qu'un outil est choisi.
    const pal = C.palette(), palBox = h('div', { class: 'anpal', id: 'anpal' }, pal.node);
    const showPal = on => { palBox.classList.toggle('open', on); palBtn.setAttribute('aria-expanded', String(on)); };
    const palBtn = h('button', { class: 'btn ib', type: 'button', id: 'anpal-btn', 'aria-controls': 'anpal', 'aria-expanded': 'false', title: tr('Boîte à outils'), onclick: () => showPal(!palBox.classList.contains('open')) });
    palBox.addEventListener('click', ev => { if (/** @type {Element} */ (ev.target).closest('.antool')) showPal(false); });
    const endBtn = h('button', { class: 'btn primary', type: 'button', onclick: () => C.finish() }, tr('Terminer'));
    function refresh() {
      const nx = C.next();
      pal.sync(); endBtn.hidden = C.draft == null;
      palBtn.replaceChildren(annotIcon(nx.icon), h('span', null, nx.label + ' ▾'));
      side.replaceChildren(C.panel());
    }
    function draw() {
      const k = W / Math.max(1, stage.clientWidth);
      svg.setAttribute('viewBox', `0 0 ${W} ${H}`);
      svg.replaceChildren(C.layer(W, H, k));
    }
    img.addEventListener('load', () => { W = img.naturalWidth || 1000; H = img.naturalHeight || 500; draw(); });
    stage.addEventListener('pointerdown', ev => { if (ev.button !== 0) return; stage.setPointerCapture(ev.pointerId); ev.preventDefault(); noSnap = ev.altKey; C.down(ev); });
    stage.addEventListener('pointermove', ev => { noSnap = ev.altKey; C.move(ev); });
    stage.addEventListener('pointerup', () => { C.up(); });
    const step = (from, to) => { if (!from.length) return; to.push(JSON.stringify(L)); L = JSON.parse(from.pop()); C.reset(); draw(); refresh(); };
    function onkey(ev) {
      if (document.querySelectorAll('.modal.dlg').length > 1) return; // boîte « Texte » ouverte par-dessus
      const t = ev.target, typing = t && (t.tagName === 'INPUT' || t.tagName === 'TEXTAREA' || t.tagName === 'SELECT');
      const mod = ev.ctrlKey || ev.metaKey;
      if (mod && (ev.key === 'z' || ev.key === 'Z') && !typing) { ev.preventDefault(); ev.stopPropagation(); if (ev.shiftKey) step(redo, undo); else step(undo, redo); return; }
      if (typing) { if (ev.key === 'Escape') { ev.stopPropagation(); t.blur(); } return; }
      if (mod) { if (C.modKey(ev)) ev.stopPropagation(); return; }
      if (C.key(ev)) { ev.stopPropagation(); return; }
      if (ev.key === 'Escape') { ev.preventDefault(); ev.stopPropagation(); done(null); }
    }
    document.addEventListener('keydown', onkey, true);
    document.addEventListener('annot-font', draw); // police d'un texte arrivée : redessiner
    const box = h('div', { class: 'modal dlg' },
      h('div', { class: 'box wide annotdlg', role: 'dialog', 'aria-modal': 'true', 'aria-label': tr('Annoter le panorama') },
        h('h2', null, tr('Annoter le panorama')), h('div', { class: 'annotbarwrap' }, palBtn, endBtn), h('div', { class: 'anlayout' }, palBox, h('div', null, stage, help), side),
        h('p', { class: 'dlgactions' }, h('button', { class: 'btn', onclick: () => done(null) }, tr('Annuler')),
          h('button', { class: 'btn primary', onclick: () => { C.finish(); done(annotClean(L)); } }, 'OK'))));
    function done(v) { document.removeEventListener('keydown', onkey, true); document.removeEventListener('annot-font', draw); C.dispose(); box.remove(); resolve(v); }
    document.body.append(box);
    refresh();
    new ResizeObserver(() => draw()).observe(stage);
  });
}

// Bouton « Annoter… » d'une carte de panorama : ouvre l'éditeur, puis set(liste) si OK.
function annotPanoramaButton(url, list, set) {
  const n = (list || []).length;
  return h('button', { class: 'btn sm', type: 'button', title: tr('Chemins, textes, pictogrammes et zones interdites sur le panorama'), onclick: async () => {
    const r = await annotPanoramaDialog(url, list);
    if (r) set(r);
  } }, n ? tr('Annoter… ({0})', n) : tr('Annoter…'));
}
