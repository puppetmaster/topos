'use strict';
/* Éditeur de secteur : relais typés et nœuds à poignées.
   Fragment de la fermeture historique d'editorPage : ces déclarations sont de portée globale (partagées par les
   scripts de l'éditeur, voir DESIGN.md) ; les instructions s'exécutent dans initNodes(), appelée par editorPage()
   dans l'ordre des fichiers. */

const BELAY_SPRITE = '/_edit/belays.svg#bel-';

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

// « Type de relais » : visible quand le point sélectionné est un relais (ou le dernier point)
function syncBelayBox() {
  const box = el.belayBox;
  if (!box || !box.isConnected) return;
  const r = selRoute(), l = r && r.line;
  const t = l && S.selPt != null && l.points[S.selPt] ? belayAt(l, S.selPt) : null;
  if (t === null) { box.hidden = true; box.dataset.key = ''; return; }
  box.hidden = false;
  const key = [r.id, S.selPt, l.points.length].join(':');
  if (box.dataset.key !== key) {
    box.dataset.key = key;
    const sel = h('select', { id: 'f-belaytype', 'aria-label': 'Type de relais',
      onchange: ev => { field(() => setBelayType(l, S.selPt, ev.target.value)); } },
      h('option', { value: '' }, 'Par défaut du thème (' + belayLabel(S.belayDefault) + ')'),
      S.belayTypes.map(b => h('option', { value: b.id }, b.label)));
    const icon = sv('svg', { class: 'belayicon', width: 22, height: 22, viewBox: '0 0 22 22', 'aria-hidden': 'true' });
    box.replaceChildren(
      h('label', null, 'Type de relais (point ' + (S.selPt + 1) + (S.selPt === l.points.length - 1 ? ', sommet' : '') + ')',
        h('span', { class: 'rangerow' }, icon, sel)),
      h('p', { class: 'note' }, 'B : relais oui/non · Maj+B : type suivant'));
    box._sel = sel; box._icon = icon;
  }
  const cur = t === '' ? '' : t;
  if (box._sel.value !== cur) box._sel.value = cur;
  box._icon.replaceChildren(belaySymbol(t || S.belayDefault, 1, 1, 20));
}


// ----- nœuds à poignées (line.nodes) -----
// line.nodes : [{ at, type: smooth|symmetric|corner, in, out }] ; in / out : décalage [dx, dy] normalisé relatif au
// point (null = absente). Un point sans entrée est « auto » (tangente Catmull-Rom calculée par le serveur).
// Règles du serveur : nœud intérieur smooth/symmetric : in ET out ; premier : out ; dernier : in ; |v| <= 1.
// Les alignements se calculent en PIXELS (S.W, S.H), jamais en normalisé : la photo n'est pas carrée.
const NODE_TYPES = ['auto', 'smooth', 'symmetric', 'corner'];

const NODE_LABEL = { auto: 'Auto', smooth: 'Lisse', symmetric: 'Symétrique', corner: 'Angle' };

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

// SEUL point d'entrée pour insérer / supprimer un point : renumérote relais et nœuds
function insertPoint(l, at, p) {
  l.points.splice(at, 0, p);
  l.belays = l.belays.map(b => ({ at: b.at >= at ? b.at + 1 : b.at, type: b.type }));
  if (l.nodes) l.nodes = l.nodes.map(nd => ({ ...nd, at: nd.at >= at ? nd.at + 1 : nd.at }));
  normalizeNodes(l);
}

function removePoint(l, i) {
  l.points.splice(i, 1);
  l.belays = l.belays.filter(b => b.at !== i).map(b => ({ at: b.at > i ? b.at - 1 : b.at, type: b.type }));
  if (l.nodes) l.nodes = l.nodes.filter(nd => nd.at !== i).map(nd => ({ ...nd, at: nd.at > i ? nd.at - 1 : nd.at }));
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
// La taille dessinée est au minimum celle de 9 px de rayon (~0,8 de la taille normale) : badgeScale().
const badgeScale = () => Math.max(effScale(photo(), 'badge'), 9 / 11);

const BADGE_NOMINAL = 0.026; // côté nominal d'une pastille, en part de la largeur de la photo (render.badgeSize)

// numéro long (« 16bis ») : pastille élargie, comme le PDF et la page web (render.badgeWidthFactor)
const badgeWide = r => { const n = [...String(r.num)].length; return n <= 2 ? 1 : 0.36 * n + 0.3; };

// facteur minimal de taille demandé au serveur pour le placement : la pastille est dessinée à taille d'écran fixe,
// elle occupe donc une part de photo plus grande quand la photo est petite à l'écran (0 : la taille réelle suffit)
function badgeMin() {
  if (!photo() || !S.W || !S.view || !S.view.s) return 0;
  const need = 22 * badgeScale() / (BADGE_NOMINAL * S.W * S.view.s);
  return need <= effScale(photo(), 'badge') ? 0 : Math.min(3, Math.ceil(need * 10) / 10);
}

// pastille d'un départ commun : au pied de la voie commune (celui de la racine, ou sa pastille imposée), à droite
// de celle de la référence ; null pour une autre voie (même règle que render.Lines)
function badgeHint(r) {
  if (r.line.label || !fromOff(r)) return null;
  let root = r;
  for (let i = 0; i < 9 && fromRef(root); i++) root = fromRef(root).ref;
  const f0 = effLine(r).points[0];
  const foot = (root !== r && root.line.label) || f0;
  const same = o => o.line && !o.line.label && fromOff(o) && effLine(o).points[0][0] === f0[0] && effLine(o).points[0][1] === f0[1];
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
