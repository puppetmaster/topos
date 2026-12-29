'use strict';
/* Éditeur de secteur : relais typés et nœuds à poignées.
   Fragment de la fermeture historique d'editorPage : ces déclarations sont de portée globale (partagées par les
   scripts de l'éditeur, voir DESIGN.md) ; les instructions s'exécutent dans initNodes(), appelée par editorPage()
   dans l'ordre des fichiers. */

// Map point -> type ('' = défaut du thème), relais final compris
function relayTypes(l) {
  const m = new Map();
  for (const b of l.belays) if (!m.has(b.at)) m.set(b.at, b.type || '');
  const last = l.points.length - 1;
  if (last >= 0) m.set(last, l.top || m.get(last) || '');
  return m;
}

function belaySymbol(type, x, y, size) {
  return sv('use', { href: BELAY_SPRITE + type, x, y, width: size, height: size, 'pointer-events': 'none' });
}

const belayLabel = t => { const b = S.belayTypes.find(x => x.id === t); return b ? b.label : t; };

// type effectif du relais au point i (null : pas un relais)
function belayAt(l, i) {
  const m = relayTypes(l);
  return m.has(i) ? m.get(i) : null;
}

function setBelayType(l, i, t) {
  if (i === l.points.length - 1) { l.top = t; return; }
  const b = l.belays.find(x => x.at === i);
  if (b) b.type = t;
}

// relais de la voie (intermédiaires puis sommet), du pied au sommet, avec leur nom (« Relais 1 », « Sommet »)
function relayList(l) {
  if (!l || l.points.length < 2) return [];
  const last = l.points.length - 1;
  let n = 0;
  return [...relayTypes(l)].sort((a, b) => a[0] - b[0]).map(([at, t]) => ({ at, t, name: at === last ? tr('Sommet') : tr('Relais ') + (++n) }));
}

// icône d'un type de relais ; « pas de relais » (aucun, rien dessiné sur la photo) : un cercle barré en pointillés
const belayIco = t => (t || S.belayDefault) === 'aucun'
  ? sv('svg', { class: 'ico belayico none', viewBox: '0 0 22 22', width: 16, height: 16, 'aria-hidden': 'true' }, sv('circle', { cx: 11, cy: 11, r: 8, fill: 'none', stroke: '#888', 'stroke-width': 2, 'stroke-dasharray': '3 2.4' }), sv('path', { d: 'M5.5 16.5l11-11', stroke: '#888', 'stroke-width': 2, 'stroke-linecap': 'round' }))
  : sv('svg', { class: 'ico belayico', viewBox: '0 0 22 22', width: 16, height: 16, 'aria-hidden': 'true' }, belaySymbol(t || S.belayDefault, 1, 1, 20));

// menu « Relais » de la barre (el.relayMenu) : chaque relais, son type en tête ; un groupe par relais (ouvert : celui du point choisi,
// ou le seul) avec les types, coché le sien ; puis l'outil Relais pour en poser ou en retirer.
function relayMenuItems() {
  const r = selRoute(), l = r && r.line, rel = relayList(l);
  const set = (at, t) => { const rr = selRoute(); if (!rr || !rr.line) return; pushHistory(); S.typing = false; setBelayType(rr.line, at, t); renderList(); renderSvg(); updateStatus(); };
  return [...rel.map(b => ({ label: b.name + ' : ' + (b.t ? belayLabel(b.t) : tr('par défaut')), icon: belayIco(b.t), cls: 'belayrow', group: { label: b.name, open: b.at === S.selPt || rel.length === 1, items: [
    { label: tr('Par défaut du thème (') + belayLabel(S.belayDefault) + ')', icon: belayIco(''), checked: !b.t, onclick: () => set(b.at, '') },
    ...S.belayTypes.map(x => ({ label: x.label, icon: belayIco(x.id), checked: b.t === x.id, onclick: () => set(b.at, x.id) }))] } })),
    '-', { label: tr('Poser ou retirer un relais…'), note: tr('outil Relais, puis clic sur un point'), onclick: () => setMode('belay') }];
}

// barre des outils du tracé (el.traceGrp) : visible quand la voie choisie est tracée sur la photo affichée, hors
// panneau d'outil, calage et alignement. Le menu « Relais de la voie » (icône et texte, pour ne pas le confondre avec l'outil
// Relais) prend le type du relais du point choisi ; son infobulle le nomme, à défaut leur nombre. Masqué avec l'outil Relais.
function syncBelayBox() {
  const g = el.traceGrp;
  if (!g) return;
  const r = selRoute(), l = r && r.line;
  const on = !!(r && !r.ext && l && l.photo === S.photoId && l.points.length >= 2 && photo() && !S.hideLines && !S.tool && !S.align && !S.calib);
  g.hidden = !on;
  if (!on) return;
  // outil Relais actif : son menu « Type » règle déjà le relais du point choisi ; pas deux menus de type côte à côte
  el.relayMenu.hidden = S.mode === 'belay';
  const rel = relayList(l), cur = rel.find(b => b.at === S.selPt);
  const key = [r.id, S.selPt, rel.map(b => b.at + '=' + b.t).join(','), S.belayDefault].join(':');
  if (el.relayMenu.dataset.key !== key) {
    el.relayMenu.dataset.key = key;
    const lab = cur ? cur.name + ' : ' + (cur.t ? belayLabel(cur.t) : tr('par défaut')) : rel.length > 1 ? tr('{0} relais', rel.length) : tr('1 relais');
    el.relayMenu.replaceChildren(belayIco(cur ? cur.t : ''), h('span', { class: 'lb' }, tr('Relais de la voie')), h('span', { class: 'caret', 'aria-hidden': 'true' }, '▾'));
    el.relayMenu.setAttribute('aria-label', tr('Relais de la voie — ') + lab);
    el.relayMenu.title = tr('Relais de la voie (') + lab + tr(') : type de chaque relais. Point choisi : B relais oui/non, Maj+B type suivant');
    el.relayMenu.classList.toggle('cur', !!cur);
  }
  for (const it of traceItems(r)) {
    const b = { [tr('Simplifier…')]: el.simplifyBtn, [tr('Départ commun…')]: el.commonBtn, [tr('+ Autre départ')]: el.startBtn }[it.label];
    if (b) { b.title = it.label.replace('…', '').replace('+ ', '') + (it.note ? ' : ' + it.note : ''); b.classList.toggle('soft', !!it.disabled); }
  }
}


// ----- nœuds à poignées (line.nodes) -----
// line.nodes : [{ at, type: smooth|symmetric|corner, in, out }] ; in / out : décalage [dx, dy] normalisé relatif au
// point (null = absente). Un point sans entrée est « auto » (tangente Catmull-Rom calculée par le serveur).
// Règles du serveur : nœud intérieur smooth/symmetric : in ET out ; premier : out ; dernier : in ; |v| <= 1.
// Les alignements se calculent en PIXELS (S.W, S.H), jamais en normalisé : la photo n'est pas carrée.
const NODE_TYPES = ['auto', 'smooth', 'symmetric', 'corner'];

const NODE_LABEL = { auto: tr('Auto'), smooth: tr('Lisse'), symmetric: tr('Symétrique'), corner: tr('Angle') };

const samePt = (a, b) => a[0] === b[0] && a[1] === b[1];

// points consécutifs identiques (fusionnés pour le lissage) : [premier, dernier] indice du groupe de i
function groupOf(l, i) {
  let a = i, b = i;
  while (a > 0 && samePt(l.points[a - 1], l.points[i])) a--;
  while (b < l.points.length - 1 && samePt(l.points[b + 1], l.points[i])) b++;
  return [a, b];
}

// nœud qui s'applique au point i (le premier défini du groupe, comme le serveur) ou null (auto)
function getNode(l, i) {
  const [a, b] = groupOf(l, i);
  return (l.nodes || []).find(nd => nd.at >= a && nd.at <= b) || null;
}

const nodeType = (l, i) => { const nd = getNode(l, i); return nd ? nd.type : 'auto'; };

function putNode(l, nd) {
  const list = l.nodes || (l.nodes = []);
  const j = list.findIndex(x => x.at === nd.at);
  if (j >= 0) list[j] = nd; else { list.push(nd); list.sort((p, q) => p.at - q.at); }
  return nd;
}

function dropNode(l, nd) { l.nodes = (l.nodes || []).filter(x => x !== nd); }

// vecteurs : normalisé <-> pixels, bornes, arrondi
const toPx = v => [v[0] * S.W, v[1] * S.H];

const lenPx = v => Math.hypot(v[0] * S.W, v[1] * S.H);

function fromPx(p) {
  let v = [p[0] / S.W, p[1] / S.H];
  const m = Math.max(Math.abs(v[0]), Math.abs(v[1]));
  if (m > 1) v = [v[0] / m, v[1] / m]; // |v| <= 1 sans changer la direction
  return [r4(v[0]), r4(v[1])];
}

const nonZero = v => !!v && lenPx(v) > 1e-6;

// poignée « raisonnable » quand rien n'est calculable : tangente du voisinage, tiers de la distance au voisin
function fallbackHandle(l, i, side) {
  const n = l.points.length, p = toPx(l.points[i]);
  const q = toPx(l.points[side === 'out' ? Math.min(n - 1, i + 1) : Math.max(0, i - 1)]);
  const prev = toPx(l.points[Math.max(0, i - 1)]), next = toPx(l.points[Math.min(n - 1, i + 1)]);
  let t = [next[0] - prev[0], next[1] - prev[1]], tl = Math.hypot(t[0], t[1]);
  const dist = Math.hypot(q[0] - p[0], q[1] - p[1]);
  if (!(tl > 0)) return [0, 0];
  const f = (side === 'out' ? 1 : -1) * dist / 3 / tl;
  return fromPx([t[0] * f, t[1] * f]);
}

// poignées effectives du point i (groupe fusionné compris) : lues dans les segments du serveur ; sans segments, calculées.
// Un côté qui n'existe pas (pas de segment : premier, dernier) vaut null.
function effHandles(l, i, segs) {
  const [a, b] = groupOf(l, i), n = l.points.length;
  let inH = null, outH = null;
  if (segs) {
    const so = segs.find(q => q.from === b), si = segs.find(q => q.to === a);
    if (so) outH = [r4(so.c1[0] - so.p0[0]), r4(so.c1[1] - so.p0[1])];
    if (si) inH = [r4(si.c2[0] - si.p1[0]), r4(si.c2[1] - si.p1[1])];
  } else {
    if (b < n - 1) outH = fallbackHandle(l, i, 'out');
    if (a > 0) inH = fallbackHandle(l, i, 'in');
  }
  return { in: inH, out: outH };
}

// complète les poignées obligatoires manquantes d'un nœud smooth/symmetric (à l'insertion d'un point après le dernier, etc.)
function completeNode(l, nd) {
  const n = l.points.length;
  for (const side of ['in', 'out']) {
    const need = side === 'in' ? nd.at > 0 : nd.at < n - 1;
    if (!need || nd[side]) continue;
    const opp = nd[side === 'in' ? 'out' : 'in'];
    if (nonZero(opp)) {
      const nb = l.points[nd.at + (side === 'out' ? 1 : -1)], p = l.points[nd.at];
      const o = toPx(opp), ol = Math.hypot(o[0], o[1]);
      const L = nd.type === 'symmetric' ? ol : Math.hypot((nb[0] - p[0]) * S.W, (nb[1] - p[1]) * S.H) / 3;
      nd[side] = fromPx([-o[0] / ol * L, -o[1] / ol * L]);
    } else nd[side] = fallbackHandle(l, nd.at, side);
  }
}

// garde les nœuds valides après toute modification des points : sans nœud orphelin ni poignée obligatoire manquante
function normalizeNodes(l) {
  const n = l.points.length;
  if (n < 2) { l.nodes = []; return; }
  l.nodes = (l.nodes || []).filter(nd => nd.at >= 0 && nd.at < n);
  for (const nd of l.nodes) if (nd.type !== 'corner') completeNode(l, nd);
}

// SEUL point d'entrée pour insérer / supprimer un point : renumérote relais, nœuds et jonctions des autres départs
function insertPoint(l, at, p) {
  l.points.splice(at, 0, p);
  l.belays = l.belays.map(b => ({ at: b.at >= at ? b.at + 1 : b.at, type: b.type }));
  if (l.nodes) l.nodes = l.nodes.map(nd => ({ ...nd, at: nd.at >= at ? nd.at + 1 : nd.at }));
  if (l.starts) l.starts = l.starts.map(s => ({ ...s, at: s.at >= at ? s.at + 1 : s.at }));
  normalizeNodes(l);
}

function removePoint(l, i) {
  l.points.splice(i, 1);
  l.belays = l.belays.filter(b => b.at !== i).map(b => ({ at: b.at > i ? b.at - 1 : b.at, type: b.type }));
  if (l.nodes) l.nodes = l.nodes.filter(nd => nd.at !== i).map(nd => ({ ...nd, at: nd.at > i ? nd.at - 1 : nd.at }));
  // autre départ : sa jonction retirée, il rejoint le point suivant (le dernier, au plus) ; plus de tracé : il part avec
  if (l.starts) l.starts = l.starts.map(s => ({ ...s, at: Math.min(s.at > i ? s.at - 1 : s.at, l.points.length - 1) })).filter(s => s.at >= 1);
  normalizeNodes(l);
}

// poignées à dessiner pour le point i : [{ side, v, auto }] (v : décalage normalisé), seulement les côtés qui existent et non nuls
function handlesOf(r, i) {
  const l = r.line, n = l.points.length, nd = getNode(l, i), [a, b] = groupOf(l, i);
  const out = [];
  const src = nd ? { in: nd.in, out: nd.out } : effHandles(l, i, freshSegs(r));
  if (!nd && !freshSegs(r)) return out;
  for (const side of ['in', 'out']) {
    if (side === 'in' ? a === 0 : b === n - 1) continue;
    if (nonZero(src[side])) out.push({ side, v: src[side], auto: !nd });
  }
  return out;
}


// marqueur d'un point selon le type de son nœud : auto = rond, lisse = carré arrondi, symétrique = carré arrondi
// avec point central, angle = losange. s : demi-taille ; attrs : attributs du tracé ; ink : couleur du point central.
function nodeShape(type, cx, cy, s, attrs, ink) {
  if (type === 'smooth' || type === 'symmetric') {
    const q = s * 0.9, shape = sv('rect', { x: cx - q, y: cy - q, width: 2 * q, height: 2 * q, rx: q * 0.38, ...attrs });
    return type === 'smooth' ? [shape] : [shape, sv('circle', { cx, cy, r: q * 0.36, fill: ink, 'pointer-events': 'none' })];
  }
  if (type === 'corner') {
    const q = s * 1.3;
    return [sv('path', { d: `M${cx} ${cy - q}L${cx + q} ${cy}L${cx} ${cy + q}L${cx - q} ${cy}Z`, 'stroke-linejoin': 'round', ...attrs })];
  }
  return [sv('circle', { cx, cy, r: s, ...attrs })];
}

// poignées d'un nœud : trait fin + petit rond (halo clair sous un contour sombre : lisibles sur photo claire et sombre),
// pointillé et atténué pour les poignées auto (effectives, lues dans les segments du serveur). La zone de prise fait
// 20 px de diamètre ; si la poignée est tout près du point, elle est réduite pour ne jamais recouvrir le point.
function handleMarks(r, i, k) {
  const l = r.line, p = l.points[i], cx = p[0] * S.W, cy = p[1] * S.H, out = [];
  for (const hd of handlesOf(r, i)) {
    const hx = cx + hd.v[0] * S.W, hy = cy + hd.v[1] * S.H, len = lenPx(hd.v) * S.view.s; // longueur à l'écran
    const dash = hd.auto ? `${3 * k} ${3 * k}` : null, op = hd.auto ? 0.8 : 1;
    out.push(
      sv('line', { x1: cx, y1: cy, x2: hx, y2: hy, stroke: '#fff', 'stroke-width': 3.4 * k, 'stroke-opacity': 0.75 * op, 'stroke-dasharray': dash, 'pointer-events': 'none' }),
      sv('line', { x1: cx, y1: cy, x2: hx, y2: hy, stroke: '#111', 'stroke-width': 1.3 * k, 'stroke-opacity': op, 'stroke-dasharray': dash, 'pointer-events': 'none' }),
      sv('circle', { cx: hx, cy: hy, r: 6.6 * k, fill: 'none', stroke: '#fff', 'stroke-width': 1.8 * k, 'stroke-opacity': 0.85, 'pointer-events': 'none' }),
      sv('circle', { class: 'hdv', cx: hx, cy: hy, r: 4.8 * k, fill: hd.auto ? 'rgba(255,255,255,.4)' : '#fff', stroke: '#111', 'stroke-width': 2 * k, 'stroke-opacity': op, 'pointer-events': 'none' }));
    const hr = len >= 19 ? 10 : len - 9;
    if (hr >= 3) out.push(sv('circle', { class: 'hd', 'data-handle': hd.side, cx: hx, cy: hy, r: hr * k, fill: 'transparent' }));
  }
  return out;
}


// Pastilles de l'aperçu : leur position vient du serveur (render.placeBadges, le même calcul que le PDF et la page
// web : écartées pour ne pas se recouvrir, trait de rappel vers le pied si elles s'en éloignent). Une position
// enregistrée (line.label) est prioritaire et ne bouge jamais. Affichage seulement : line.label n'est pas modifié.
const badgeScale = () => effScale(photo(), 'badge');

const BADGE_NOMINAL = 0.026; // côté nominal d'une pastille, en part de la largeur de la photo (render.badgeSize)

// numéro long (« 16bis ») : pastille élargie, comme le PDF et la page web (render.badgeWidthFactor)
const badgeWide = r => { const n = [...String(r.num)].length; return n <= 2 ? 1 : 0.36 * n + 0.3; };

// ----- échelle du PDF -----
// Les tracés, cotations, noms et pastilles sont dessinés aux tailles du gabarit (themes/default/typst/topo.typ,
// draw-photo), pour la photo placée seule sur sa page au format du topo : largeur w = min(largeur utile,
// hauteur utile × rapport de la photo). Tout est donc proportionnel à la photo, comme sur le papier.
const MM = 72 / 25.4; // points par millimètre
function pdfGeom() {
  const pg = S.pdfPage || {}, a5 = pg.paper === 'a5', land = pg.orientation === 'landscape';
  const [sh, lg] = a5 ? [148, 210] : [210, 297], k = a5 ? 0.78 : 1, mg = 12 * k;
  const cw = ((land ? lg : sh) - 2 * mg) * MM, ch = ((land ? sh : lg) - 2 * mg - 3) * MM;
  // largeur mesurée par Typst (photo à côté de la liste, sur la page de la liste…), sinon photo seule sur sa page
  const mw = S.pdfW && S.pdfW[S.photoId];
  const w = mw > 0 ? mw : Math.min(cw, (ch - 9 * MM) * S.W / S.H);
  return { k, u: S.W / w, rel: w / cw }; // u : pixels d'image par point du PDF
}

// mesure des photos dans le PDF (/api/photo-widths, typst query sur le brouillon) : au démarrage, puis 3 s après la
// dernière modification ; une seule à la fois, rien si le brouillon n'a pas changé. Échec (Typst absent…) : estimation.
let pdfWTimer = 0, pdfWKey = '', pdfWBusy = false;
function schedulePdfWidths(delay) {
  clearTimeout(pdfWTimer);
  pdfWTimer = setTimeout(measurePdfWidths, delay == null ? 3000 : delay);
}
async function measurePdfWidths() {
  if (noBuild() || !S.photos.length || !S.routes.length) return;
  if (pdfWBusy) return schedulePdfWidths();
  const body = JSON.stringify({ scope: 'sector:' + site + '/' + slug, sector: snapshot().body });
  if (body === pdfWKey) return;
  pdfWBusy = true;
  try {
    const res = await api('/api/photo-widths', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body });
    pdfWKey = body;
    if (JSON.stringify(res.widths || {}) !== JSON.stringify(S.pdfW || {})) { S.pdfW = res.widths || {}; scheduleSvg(); }
  } catch (e) { pdfWKey = body; /* estimation (photo seule sur sa page) */ } finally { pdfWBusy = false; }
}

// police des titres du thème (cotations, noms, numéros) : chargée sous un nom interne, comme sur la page Apparence
function loadTitleFont() {
  const f = S.titleFont;
  if (!f || typeof FontFace === 'undefined') return;
  for (const face of f.faces || []) {
    try {
      const ff = new FontFace('tftitle', 'url("' + face.url + '")', { weight: String(face.weight), style: face.italic ? 'italic' : 'normal' });
      document.fonts.add(ff); // chargée si la page s'en sert
    } catch (e) { /* police de repli */ }
  }
  // la photo n'écrit et ne mesure (titleMetrics) qu'en gras : seule cette graisse est demandée d'avance (400 Ko chacune)
  document.fonts.load('700 16px "tftitle"').then(() => { textCache.clear(); scheduleSvg(); }, () => {});
}

// mesures d'un texte en gras dans la police des titres (largeur, hauteur de capitale), en pixels pour une taille donnée
const textCache = new Map();
let measureCtx = null;
function titleMetrics(text, size) {
  const key = text + '\u0000' + size;
  let m = textCache.get(key);
  if (m) return m;
  if (!measureCtx) measureCtx = document.createElement('canvas').getContext('2d');
  const fam = getComputedStyle(el.ov).getPropertyValue('--font-title') || 'cursive';
  measureCtx.font = '700 ' + size + 'px "tftitle", ' + fam;
  const t = measureCtx.measureText(text), hc = measureCtx.measureText('H');
  m = { w: t.width, cap: hc.actualBoundingBoxAscent || size * 0.72 };
  if (textCache.size > 2000) textCache.clear();
  textCache.set(key, m);
  return m;
}

// pastille d'un départ commun : au pied de la voie commune (celui de la racine, ou sa pastille imposée), à droite
// de celle de la référence ; null pour une autre voie (même règle que render.Lines)
function badgeHint(r) {
  if (r.line.label || !fromAt(r)) return null;
  let root = r;
  for (let i = 0; i < 9 && fromRef(root); i++) root = fromRef(root).ref;
  const f0 = effLine(r).points[0];
  const foot = (root !== r && root.line.label) || f0;
  const same = o => o.line && !o.line.label && fromAt(o) && effLine(o).points[0][0] === f0[0] && effLine(o).points[0][1] === f0[1];
  const n = S.routes.slice(0, S.routes.indexOf(r)).filter(same).length + 1;
  return [foot[0] + n * BADGE_NOMINAL * badgeScale() * 1.08, foot[1]];
}

function badgePlaces(routes) {
  const out = new Map();
  for (const r of routes) {
    const l = r.line, g = layout.get(String(r.id)), hint = badgeHint(r);
    const foot = l.label || hint || l.points[0];
    let pos = foot, moved = false;
    // la réponse du serveur ne vaut que pour le pied actuel (pas pendant qu'on déplace le premier point)
    if (!l.label && g && g.badge_pos && g.badge_foot[0] === foot[0] && g.badge_foot[1] === foot[1]) { pos = g.badge_pos; moved = g.badge_leader; }
    out.set(r.id, { x: pos[0] * S.W, y: pos[1] * S.H, x0: foot[0] * S.W, y0: foot[1] * S.H, moved });
  }
  return out;
}


// ----- rendu SVG -----
let svgQueued = false;
