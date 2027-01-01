'use strict';
/* Éditeur de secteur : outil Schéma, le dessin au trait de la falaise (style « 1955 » seulement ; la photo n'est
   pas modifiée, et tous les autres styles la montrent). On choisit un symbole, on suit la forme sur la photo ;
   le serveur dessine (/api/schema, même calcul que le PDF). Le schéma est une donnée de la photo (photo.schema) :
   enregistrement, annuler et rétablir comme le reste. Globales partagées par les scripts de l'éditeur, voir DESIGN.md. */

const SCH_STAR = (x, y, r) => `M${x - r} ${y}h${2 * r}M${x - r / 2} ${y - r * 0.86}l${r} ${r * 1.72}M${x + r / 2} ${y - r * 0.86}l${-r} ${r * 1.72}`;
// closed : zone fermée ; flip : symbole à deux côtés ; tip : ce qu'on fait sur la photo ; ico : dessin sur 40 × 40
const SCH_KINDS = [
  { id: 'crest', label: tr('Crête'), tip: tr('Suivez la crête, ou le bord d\'un pilier.'), ico: [['M3 27C8 12 13 11 18 16S28 8 37 21']] },
  { id: 'forest', label: tr('Forêt'), closed: true, tip: tr('Faites le tour des arbres ; la zone se referme toute seule.'), ico: [['M5 30c-3-5 0-9 3-9-1-6 4-9 8-7 2-5 10-5 12 0 5-1 8 3 6 8 3 2 2 7-1 8z'], [SCH_STAR(14, 22, 3) + SCH_STAR(24, 20, 3) + SCH_STAR(28, 26, 2.6) + SCH_STAR(19, 27, 2.6), 1.5]] },
  { id: 'clearing', label: tr('Clairière'), closed: true, tip: tr('Faites le tour du rocher entouré d\'arbres : il reste blanc.'), ico: [['M9 25c-2-7 4-13 11-13s12 5 11 11-7 8-12 8-9-2-10-6z'], [SCH_STAR(5, 9, 3) + SCH_STAR(35, 10, 3) + SCH_STAR(5, 34, 3) + SCH_STAR(35, 34, 3) + SCH_STAR(20, 5, 2.6), 1.5]] },
  { id: 'line', label: tr('Trait'), tip: tr('Suivez une ligne du rocher : arête, bord de dalle, strate.'), ico: [['M12 5c4 9-3 14 3 30M26 8c3 8 0 13 2 24']] },
  { id: 'ledge', label: tr('Vire'), flip: true, tip: tr('Suivez la vire d\'un bout à l\'autre.'), ico: [['M3 17l33-4v7L3 25zM7 24l5-7M13 23l5-7M19 22l5-7M25 21l5-7M31 20l4-6', 1.7]] },
  { id: 'corner', label: tr('Dièdre'), flip: true, tip: tr('Suivez le fond du dièdre, de haut en bas.'), ico: [['M22 4c-3 11 3 20-2 32'], ['M21 7l-8 2M21 12l-8 2M21 17l-8 2M22 22l-8 2M22 27l-8 2M21 32l-8 2', 1.6]] },
  { id: 'overhang', label: tr('Surplomb'), flip: true, tip: tr('Suivez le bord du surplomb.'), ico: [['M4 15c10-5 22-5 32 0'], ['M7 17l-2 8M12 16l-2 8M17 15l-2 8M22 15l-2 8M27 15l-2 8M32 16l-2 8', 1.7]] },
  { id: 'cave', label: tr('Grotte'), flip: true, tip: tr('Suivez le haut de la grotte ou de l\'arche, d\'un pied à l\'autre.'), ico: [['M6 30C6 14 15 7 21 7s14 7 14 23C31 18 26 14 21 14S10 18 6 30z', 2, true], ['M13 21v8M17 17v12M21 16v13M25 17v12M29 21v8', 1.5]] },
  { id: 'crack', label: tr('Fissure'), tip: tr('Suivez la fissure.'), ico: [['M19 4l-4 9 6 5-5 8 4 10M24 5l-4 8 6 5-5 8 4 9', 1.6]] },
  { id: 'block', label: tr('Bloc'), closed: true, flip: true, tip: tr('Faites le tour du bloc ; il se referme tout seul.'), ico: [['M8 28l3-14 13-4 9 8-2 13-14 3zM11 14l11 6 11-2M22 20l-5 14']] },
  { id: 'word', label: tr('Mot'), tip: tr('Touchez l\'endroit où écrire : vire, dalle, grande arche…'), ico: [], text: 'abc' },
];
const schKind = id => SCH_KINDS.find(k => k.id === id) || SCH_KINDS[0];
const SCH_MAX_PTS = 160, SCH_WORD_MAX = 60, SCH_HANDLES = 36; // au-delà : pas de poignées, on repasse sur le trait
const SCH_BGS = [['photo', tr('Photo'), tr('La photo telle quelle, le dessin par-dessus')], ['trace', tr('Calque'), tr('La photo pâlie, comme sous un papier calque')], ['draw', tr('Dessin seul'), tr('Ce que montrent le PDF et la page web avec le style « 1955 »')]];

// état de l'outil : symbole choisi, élément choisi (indice), geste en cours, fond
const SCH = { kind: 'crest', sel: null, stroke: null, bg: 'trace', key: '', busy: false, drawn: '' };

const schItems = () => { const p = photo(); return (p && p.schema) || []; };
const schShared = () => { const p = photo(); return (p && p.schema_from) || null; };
const schemaOn = () => S.mode === 'schema' && !!photo();
const schPx = p => [p[0] * S.W, p[1] * S.H];

// ----- géométrie -----
// Douglas-Peucker sur des points en pixels d'image
function schSimplify(pts, tol) {
  if (pts.length < 3) return pts.slice();
  const keep = new Set([0, pts.length - 1]), st = [[0, pts.length - 1]];
  while (st.length) {
    const [a, b] = st.pop(), [ax, ay] = pts[a], [bx, by] = pts[b], d = Math.hypot(bx - ax, by - ay);
    let m = -1, at = -1;
    for (let i = a + 1; i < b; i++) {
      const e = d < 1e-6 ? Math.hypot(pts[i][0] - ax, pts[i][1] - ay) : Math.abs((bx - ax) * (ay - pts[i][1]) - (ax - pts[i][0]) * (by - ay)) / d;
      if (e > m) { m = e; at = i; }
    }
    if (m > tol) { keep.add(at); st.push([a, at], [at, b]); }
  }
  return [...keep].sort((x, y) => x - y).map(i => pts[i]);
}
// points normalisés d'un trait (pixels d'image) : simplifié à l'échelle de l'écran, au plus SCH_MAX_PTS points
function schPoints(px, closed) {
  let tol = 1.6 / S.view.s, out;
  do { out = schSimplify(px, tol); tol *= 1.5; } while (out.length > SCH_MAX_PTS);
  out = out.map(([x, y]) => [r4(clamp01(x / S.W)), r4(clamp01(y / S.H))]);
  if (closed && out.length > 3) { const a = schPx(out[0]), b = schPx(out[out.length - 1]); if (Math.hypot(a[0] - b[0], a[1] - b[1]) < 6 / S.view.s) out.pop(); }
  return out;
}
const schClosed = it => !!schKind(it.kind).closed;
// chemin SVG d'un élément (cible du doigt, surlignage) : la courbe du serveur, sans son tremblé
function schPath(it) {
  const p = it.points.map(schPx);
  if (it.kind === 'block') return 'M' + p.map(q => q.join(' ')).join('L') + 'Z';
  if (!schClosed(it)) return p.length > 1 ? annotD(annotSmooth(p)) : '';
  const n = p.length, segs = annotSmooth([p[n - 2], p[n - 1], ...p, p[0], p[1], p[2 % n]]);
  return segs.length > 5 ? annotD(segs.slice(2, -2)) + 'Z' : '';
}
const schLen = p => p.reduce((s, q, i) => (i ? s + Math.hypot(q[0] - p[i - 1][0], q[1] - p[i - 1][1]) : 0), 0);

// point du contour de it le plus proche de q (pixels) : { d, i (segment), t, q }
function schNearest(it, q) {
  const p = it.points.map(schPx), n = p.length, m = schClosed(it) ? n : n - 1;
  let best = { d: Infinity };
  for (let i = 0; i < m; i++) {
    const a = p[i], b = p[(i + 1) % n], dx = b[0] - a[0], dy = b[1] - a[1], l2 = dx * dx + dy * dy;
    const t = l2 ? Math.max(0, Math.min(1, ((q[0] - a[0]) * dx + (q[1] - a[1]) * dy) / l2)) : 0, c = [a[0] + dx * t, a[1] + dy * t];
    const d = Math.hypot(q[0] - c[0], q[1] - c[1]);
    if (d < best.d) best = { d, i, t, q: c };
  }
  return best;
}

// Repasser : un trait qui part d'un élément du même symbole et y revient en remplace la partie qu'il longe ; un trait qui
// part d'un de ses bouts le prolonge. Renvoie l'indice de l'élément retouché, -1 si le trait est un nouvel élément.
function schReshape(px, kind) {
  const near = 16 / S.view.s, a = px[0], b = px[px.length - 1], items = schItems();
  const order = items.map((_, i) => i).sort((x, y) => Number(y === SCH.sel) - Number(x === SCH.sel));
  for (const i of order) {
    const it = items[i];
    if (it.kind !== kind || !it.points || it.points.length < 2) continue;
    const na = schNearest(it, a);
    if (na.d > near) continue;
    const nb = schNearest(it, b), p = it.points.map(schPx), n = p.length;
    if (nb.d <= near && schLen(px) > 3 * near) {
      const pos = x => x.i + x.t, rev = pos(na) > pos(nb), lo = rev ? nb : na, hi = rev ? na : nb, mid = rev ? px.slice().reverse() : px;
      let out;
      if (!schClosed(it)) out = [...p.slice(0, lo.i + 1), ...mid, ...p.slice(hi.i + 1)];
      else { // zone : on garde le plus long des deux côtés
        const inner = [lo.q, ...p.slice(lo.i + 1, hi.i + 1), hi.q], outer = [hi.q, ...p.slice(hi.i + 1), ...p.slice(0, lo.i + 1), lo.q];
        out = schLen(inner) <= schLen(outer) ? [...p.slice(0, lo.i + 1), ...mid, ...p.slice(hi.i + 1)] : [...p.slice(lo.i + 1, hi.i + 1), ...mid.slice().reverse()];
      }
      it.points = schPoints(out, schClosed(it));
      return i;
    }
    if (schClosed(it)) continue;
    const e0 = Math.hypot(a[0] - p[0][0], a[1] - p[0][1]), e1 = Math.hypot(a[0] - p[n - 1][0], a[1] - p[n - 1][1]);
    if (Math.min(e0, e1) > near) continue;
    it.points = schPoints(e0 < e1 ? [...px.slice().reverse(), ...p.slice(1)] : [...p.slice(0, -1), ...px], false);
    return i;
  }
  return -1;
}

// ----- dessin du serveur -----
// sentiers sans libellé de la photo : ils font partie du dessin (render.drawnTrail)
const schTrails = () => (photo().annotations || []).filter(a => a.kind === 'path' && (!a.style || a.style === 'sentier') && !(a.text || '').trim() && (a.points || []).length > 1).map(a => a.points);
function schemaDraw() {
  const p = photo();
  if (!schemaOn()) return;
  const body = JSON.stringify({ w: S.W, h: S.H, items: schItems().map(schClean), trails: schTrails() }), key = p.id + body;
  if (key === SCH.key || SCH.busy) return;
  SCH.busy = true;
  api('/api/schema', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body }).then(res => {
    SCH.key = key;
    if (!schemaOn() || photo().id !== p.id) return;
    const doc = new DOMParser().parseFromString(res.svg, 'image/svg+xml').documentElement;
    el.schDraw.replaceChildren(document.importNode(doc, true));
    netDown('schema', false);
  }, e => {
    if (e && e.status) { SCH.key = key; toast(tr('Dessin du schéma : ') + e.message, 'err'); } else { netDown('schema', true); setTimeout(schemaDraw, 3000); }
  }).finally(() => { SCH.busy = false; schemaLive(); if (SCH.key !== key || schemaOn()) setTimeout(schemaDraw, 0); });
}
// l'élément telle que l'attend le serveur
const schClean = it => (it.kind === 'word' ? { kind: 'word', at: it.at, text: it.text, ...(it.size && it.size !== 1 ? { size: it.size } : {}), ...(it.rotate ? { rotate: it.rotate } : {}) }
  : { kind: it.kind, points: it.points, ...(it.flip ? { flip: true } : {}) });
// ce qui s'enregistre avec la photo ; rien pour un dessin qui vient d'un autre secteur (il s'y modifie)
const schemaPayload = p => (p.schema_from ? {} : { schema: (p.schema || []).map(schClean) });

function schemaChanged() { renderSvg(); schemaDraw(); syncSchema(); updateStatus(); }

// ----- calque d'édition, au-dessus des tracés -----
function schemaLayer(k) {
  const items = schItems(), out = [];
  items.forEach((it, i) => {
    const sel = i === SCH.sel;
    if (it.kind === 'word') {
      const fs = 0.0131 * S.W * (it.size || 1), [x, y] = schPx(it.at);
      out.push(sv('text', { class: 'schword', 'data-sch': i, x, y, 'font-size': fs, 'stroke-width': 0.28 * fs, transform: it.rotate ? `rotate(${it.rotate} ${x} ${y})` : null }, it.text));
      if (sel) { const w = Math.max(1, it.text.length) * fs * 0.62; out.push(sv('rect', { class: 'schselbox', x: x - w / 2 - 6 * k, y: y - fs * 0.75 - 4 * k, width: w + 12 * k, height: fs * 1.5 + 8 * k, rx: 6 * k, 'stroke-width': 2 * k })); }
      return;
    }
    const d = schPath(it);
    if (sel) out.push(sv('path', { class: 'schsel', d, 'stroke-width': 9 * k }));
    out.push(sv('path', { class: 'schhit', 'data-sch': i, d, 'stroke-width': 20 * k }));
    if (sel && it.points.length <= SCH_HANDLES) it.points.forEach((p, j) => out.push(sv('circle', { class: 'schpt', 'data-schpt': j, cx: p[0] * S.W, cy: p[1] * S.H, r: (COARSE() ? 8 : 6) * k, 'stroke-width': 2.5 * k })));
  });
  const live = el.schLive = sv('g', { class: 'schlive' });
  schemaLive(k);
  return sv('g', { class: 'schlayer' + (schShared() ? ' ro' : '') }, ...out, live);
}
// trait en cours (ou pas encore dessiné par le serveur), sans refaire le reste
function schemaLive(k = 1 / S.view.s) {
  if (!el.schLive) return;
  const st = SCH.stroke, kids = [];
  if (st && st.px && st.px.length > 1) kids.push(sv('path', { d: 'M' + st.px.map(q => q[0].toFixed(1) + ' ' + q[1].toFixed(1)).join('L') + (schKind(SCH.kind).closed ? 'Z' : ''), 'stroke-width': 2.6 * k }));
  else if (SCH.wait && SCH.busy) kids.push(sv('path', { d: SCH.wait, 'stroke-width': 2.2 * k }));
  el.schLive.replaceChildren(...kids);
}

// ----- pointeur (sector-pointer.js) -----
const schXY = ev => { const [x, y] = toNorm(ev); return [x * S.W, y * S.H]; };
function schemaDown(ev) {
  if (schShared()) { SCH.stroke = null; return; }
  const t = ev.target.closest ? ev.target : ev.target.parentNode, pt = t.closest('[data-schpt]'), hit = t.closest('[data-sch]');
  const i = hit ? +hit.dataset.sch : null, it = i != null ? schItems()[i] : null;
  SCH.wait = '';
  SCH.stroke = { x: ev.clientX, y: ev.clientY, touch: ev.pointerType === 'touch', hit: i, px: null, from: schXY(ev),
    pt: pt ? +pt.dataset.schpt : null, word: it && it.kind === 'word' && i === SCH.sel ? it.at.slice() : null };
}
function schemaMove(ev) {
  const g = SCH.stroke;
  if (!g) return;
  if (!g.moved && Math.hypot(ev.clientX - g.x, ev.clientY - g.y) < (g.touch ? 7 : 3)) return;
  const q = schXY(ev);
  if (!g.moved) {
    g.moved = true;
    if (g.pt != null || g.word) pushHistory();
    else if (SCH.kind !== 'word') g.px = [g.from];
  }
  const it = schItems()[SCH.sel];
  if (g.pt != null) { if (it) { it.points[g.pt] = [r4(clamp01(q[0] / S.W)), r4(clamp01(q[1] / S.H))]; scheduleSvg(); dragStatus(); } return; }
  if (g.word) { if (it) { it.at = [r4(clamp01(g.word[0] + (q[0] - g.from[0]) / S.W)), r4(clamp01(g.word[1] + (q[1] - g.from[1]) / S.H))]; scheduleSvg(); dragStatus(); } return; }
  if (!g.px) return;
  // tous les points du stylet, pas un par image
  const evs = ev.getCoalescedEvents ? ev.getCoalescedEvents() : [];
  for (const e of evs.length ? evs : [ev]) { const c = schXY(e), l = g.px[g.px.length - 1]; if (Math.hypot(c[0] - l[0], c[1] - l[1]) * S.view.s >= 1.5) g.px.push(c); }
  schemaLive();
}
function schemaUp() {
  const g = SCH.stroke;
  SCH.stroke = null;
  if (!g) { if (schShared()) toast(tr('Ce dessin se modifie dans le secteur « {0} »', schShared().name)); return; }
  if (g.pt != null || g.word) { if (g.moved) schemaChanged(); return; }
  if (!g.moved) { // toucher : choisir, ou écrire un mot
    if (SCH.kind === 'word' && g.hit == null) { schemaWord(g.from); return; }
    SCH.sel = g.hit;
    if (g.hit != null) SCH.kind = schItems()[g.hit].kind;
    renderSvg(); syncSchema(); updateHint();
    return;
  }
  if (!g.px) { schemaLive(); return; }
  const kd = schKind(SCH.kind);
  if (schLen(g.px) * S.view.s < 14) { schemaLive(); return; } // trait trop court : un faux mouvement
  if (schItems().length >= 500) { toast(tr('Schéma complet : {0} éléments au plus', 500), 'warn'); schemaLive(); return; }
  pushHistory();
  let i = schReshape(g.px, SCH.kind);
  if (i < 0) {
    const points = schPoints(g.px, !!kd.closed);
    if (points.length < (kd.closed ? 3 : 2)) { undoLast(); schemaLive(); return; }
    const p = photo();
    if (!p.schema) p.schema = [];
    i = p.schema.push({ kind: SCH.kind, points }) - 1;
  }
  SCH.sel = i; SCH.wait = schPath(schItems()[i]);
  schemaChanged(); updateHint();
}
// le dernier pas d'historique n'a rien changé : il ne compte pas
const undoLast = () => { S.undo.pop(); updateStatus(); };
function schemaCancel() { if (SCH.stroke) { SCH.stroke = null; schemaLive(); } }

async function schemaWord(at, it) {
  // au doigt, la souris simulée suit le toucher : elle retirerait le curseur du champ, ou fermerait la fenêtre (focusField)
  if (at && lastPointer === 'touch') { await new Promise(r => setTimeout(r, 350)); if (!schemaOn()) return; }
  const r = await dialog({ title: it ? tr('Modifier le mot') : tr('Écrire un mot sur le dessin'), confirm: it ? tr('Modifier') : tr('Poser'), fields: [{ label: tr('Mot'), value: it ? it.text : '', maxlength: SCH_WORD_MAX, placeholder: tr('ex. vire, dalle, grande arche') }], valid: v => !!v[0].trim() });
  if (!r || !schemaOn()) return;
  pushHistory();
  if (it) it.text = r[0].trim();
  else { const p = photo(); if (!p.schema) p.schema = []; SCH.sel = p.schema.push({ kind: 'word', at: [r4(clamp01(at[0] / S.W)), r4(clamp01(at[1] / S.H))], text: r[0].trim() }) - 1; }
  schemaChanged();
}

// ----- actions sur l'élément choisi -----
function schemaFlip() { const it = schItems()[SCH.sel]; if (!it || !schKind(it.kind).flip) return; pushHistory(); it.flip = !it.flip; schemaChanged(); }
function schemaDelete() { if (SCH.sel == null || schShared()) return; pushHistory(); schItems().splice(SCH.sel, 1); SCH.sel = null; schemaChanged(); updateHint(); }
function schemaSize(f) { const it = schItems()[SCH.sel]; if (!it || it.kind !== 'word') return; pushHistory(); it.size = Math.round(Math.max(0.4, Math.min(4, (it.size || 1) * f)) * 100) / 100; schemaChanged(); }
async function schemaClear() {
  if (!schItems().length || !(await dialog({ title: tr('Effacer tout le dessin ?'), confirm: tr('Effacer'), danger: true, body: [h('p', null, tr('Les symboles, la forêt et les mots de cette photo partent ; les voies restent. Annuler (Ctrl+Z) les ramène.'))] }))) return;
  pushHistory(); photo().schema = []; SCH.sel = null; schemaChanged();
}
// ébauche d'après la photo : forêt et crête, ajoutées au dessin (celles d'une ébauche précédente sont remplacées si rien
// d'autre n'est dessiné)
async function schemaPropose() {
  const p = photo(); if (!p || schShared() || SCH.asking) return;
  SCH.asking = true; syncSchema();
  try {
    const res = await api(API + '/schema/propose', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ photo: p.id }) });
    if (!schemaOn() || photo().id !== p.id) return;
    if (!res.items.length) { toast(tr('Rien de net sur cette photo : dessinez la forêt et la crête à la main'), 'warn'); return; }
    pushHistory();
    p.schema = [...res.items, ...schItems().filter(it => !['forest', 'clearing', 'crest'].includes(it.kind))];
    SCH.sel = null; SCH.kind = 'forest';
    schemaChanged(); updateHint();
    toast(tr('Ébauche posée : repassez là où c\'est faux'));
  } catch (e) { toast(tr('Ébauche : ') + e.message, 'err'); } finally { SCH.asking = false; syncSchema(); }
}

// ----- palette et barre -----
const schIcon = kd => sv('svg', { class: 'schico', viewBox: '0 0 40 40', 'aria-hidden': 'true', focusable: 'false' },
  ...kd.ico.map(([d, w, full]) => sv('path', { d, fill: full ? '#111' : 'none', stroke: '#111', 'stroke-width': w || 2, 'stroke-linecap': 'round', 'stroke-linejoin': 'round' })),
  kd.text ? sv('text', { x: 20, y: 25, 'text-anchor': 'middle', 'font-size': 14, 'font-weight': 700, fill: '#111' }, kd.text) : null);
function setSchKind(id) { SCH.kind = id; if (SCH.sel != null && (schItems()[SCH.sel] || {}).kind !== id) SCH.sel = null; renderSvg(); syncSchema(); updateHint(); }
function setSchBg(b) { SCH.bg = b; syncSchema(); }

function buildSchema() {
  el.schBtns = {};
  el.schBox = h('div', { class: 'schbox', role: 'toolbar', 'aria-label': tr('Symboles du schéma'), hidden: true }, SCH_KINDS.map(kd => el.schBtns[kd.id] = h('button', { class: 'schtool', type: 'button', 'data-schkind': kd.id, 'aria-pressed': 'false', title: kd.label + ' : ' + kd.tip, onclick: () => setSchKind(kd.id) }, schIcon(kd), h('span', null, kd.label))));
  el.schBgs = {};
  el.schSeg = h('div', { class: 'schseg', role: 'group', 'aria-label': tr('Fond du dessin') }, SCH_BGS.map(([id, label, tip]) => el.schBgs[id] = h('button', { class: 'btn sm', type: 'button', 'data-schbg': id, title: tip, onclick: () => setSchBg(id) }, label)));
  const act = (id, label, title, fn, cls = '') => h('button', { class: 'btn sm' + cls, type: 'button', id, title, onclick: fn }, label);
  el.schFlip = act('f-sch-flip', tr('Retourner'), tr('Mettre les barbes, les hachures ou l\'ombre de l\'autre côté'), schemaFlip);
  el.schEdit = act('f-sch-word', tr('Modifier'), tr('Changer le mot'), () => schemaWord(null, schItems()[SCH.sel]));
  el.schLess = act('f-sch-less', 'A−', tr('Mot plus petit'), () => schemaSize(1 / 1.15));
  el.schMore = act('f-sch-more', 'A+', tr('Mot plus grand'), () => schemaSize(1.15));
  el.schDel = act('f-sch-del', tr('Supprimer'), tr('Retirer cet élément du dessin (Suppr)'), schemaDelete, ' danger');
  el.schActs = h('div', { class: 'schacts', role: 'group', 'aria-label': tr('Élément choisi'), hidden: true }, el.schFlip, el.schEdit, el.schLess, el.schMore, el.schDel);
  el.schTxt = h('p', null);
  el.schAuto = act('f-sch-propose', tr('Proposer la forêt et la crête'), tr('Ébauche d\'après la photo, à corriger'), schemaPropose, ' primary');
  el.schClear = act('f-sch-clear', tr('Tout effacer'), tr('Effacer tout le dessin de cette photo'), schemaClear);
  el.schLink = h('a', { class: 'btn sm primary', hidden: true });
  el.schCard = h('div', { class: 'schcard', role: 'status', hidden: true }, el.schTxt, h('div', { class: 'row' }, el.schAuto, el.schLink));
  el.schDraw = h('div', { class: 'schdraw', 'aria-hidden': 'true', hidden: true });
}

// montre ou cache ce qui appartient à l'outil ; appelé par syncMode et après chaque changement
function syncSchema() {
  const on = schemaOn(), wrap = el.stage.parentElement, sh = on ? schShared() : null, n = on ? schItems().length : 0;
  wrap.classList.toggle('sch', on);
  el.schBox.hidden = !on; el.schDraw.hidden = !on;
  for (const [id] of SCH_BGS) { el.stage.classList.toggle('sch-' + id, on && SCH.bg === id); el.schBgs[id].setAttribute('aria-pressed', String(SCH.bg === id)); }
  if (!on) { el.schActs.hidden = el.schCard.hidden = true; SCH.stroke = null; return; }
  if (SCH.sel != null && !schItems()[SCH.sel]) SCH.sel = null;
  for (const kd of SCH_KINDS) { el.schBtns[kd.id].setAttribute('aria-pressed', String(SCH.kind === kd.id)); el.schBtns[kd.id].disabled = !!sh; }
  const it = schItems()[SCH.sel], word = !!it && it.kind === 'word';
  el.schActs.hidden = !it || !!sh;
  if (it) { el.schFlip.hidden = !schKind(it.kind).flip; el.schEdit.hidden = el.schLess.hidden = el.schMore.hidden = !word; }
  el.schClear.disabled = !n || !!sh; if (el.schAuto2) el.schAuto2.disabled = !!sh || !!SCH.asking;
  // photo sans dessin, ou dessin d'un autre secteur : ce qu'on peut faire
  el.schCard.hidden = !!it || !(sh || !n) || !!SCH.stroke;
  el.schAuto.hidden = !!sh; el.schLink.hidden = !sh;
  el.schAuto.disabled = !!SCH.asking; el.schAuto.textContent = SCH.asking ? tr('Étude de la photo…') : tr('Proposer la forêt et la crête');
  if (sh) {
    el.schTxt.textContent = tr('Même photo que le secteur « {0} » : le dessin est commun, il se modifie là-bas.', sh.name);
    el.schLink.textContent = tr('Ouvrir « {0} »', sh.name); el.schLink.href = '/edit/site/' + enc(sh.site) + '/' + enc(sh.sector) + topoQ();
    el.schLink.onclick = ev => { if (!guardLeave(el.schLink.href)) ev.preventDefault(); };
  } else el.schTxt.textContent = tr('Dessinez la falaise comme dans un vieux topo. Votre photo n\'est pas modifiée : le dessin ne se montre qu\'avec le style « 1955 » (Apparence).');
  schemaDraw();
}
const schemaExtra = () => [el.schSeg, el.schAuto2 || (el.schAuto2 = h('button', { class: 'btn sm', type: 'button', id: 'f-sch-again', title: tr('Refaire l\'ébauche de la forêt et de la crête d\'après la photo'), onclick: schemaPropose }, tr('Ébauche'))), el.schClear];

function schemaHint() {
  const it = schItems()[SCH.sel], kd = schKind(SCH.kind);
  if (schShared()) return [tr('Dessin commun avec le secteur « {0} ».', schShared().name), ''];
  if (it && it.kind === 'word') return [tr('Glissez le mot pour le déplacer.'), tr('Suppr : retirer · Échap : désélectionner.')];
  if (it) return [tr('Repassez sur le trait pour le corriger, ou tirez ses points.'), tr('Un trait qui part de l\'élément et y revient remplace la partie longée ; parti d\'un bout, il le prolonge · Suppr : retirer · Échap : désélectionner.')];
  return [kd.tip, tr('Glissez pour dessiner, touchez un élément pour le choisir ; deux doigts : zoomer et déplacer.')];
}
function schemaKey(ev) {
  if ((ev.key === 'Delete' || ev.key === 'Backspace') && SCH.sel != null) { ev.preventDefault(); schemaDelete(); return true; }
  if (ev.key === 'Escape' && SCH.sel != null) { ev.preventDefault(); SCH.sel = null; renderSvg(); syncSchema(); updateHint(); return true; }
  return false;
}
