'use strict';
/* Éditeur de secteur : glisser une poignée, outils sur le tracé (Simplifier, Départ commun avec…) et type du nœud.
   Fragment de la fermeture historique d'editorPage : ces déclarations sont de portée globale (partagées par les
   scripts de l'éditeur, voir DESIGN.md) ; les instructions s'exécutent dans initHandles(), appelée par editorPage()
   dans l'ordre des fichiers. */

// ----- glisser une poignée -----
// auto : devient lisse, l'autre poignée figée à sa valeur effective (alignée) ; lisse : l'opposée reste alignée et garde sa
// longueur ; symétrique : l'opposée en miroir ; angle : seule la poignée tirée bouge. Alt : indépendante, le nœud devient angle.
// Pendant le glisser la courbe est recalculée localement à partir des segments du serveur (S.local) : pas de requête.
function startHandle(side) {
  const r = selRoute(), i = S.selPt;
  if (!r || !r.line || i == null || !r.line.points[i]) return null;
  const l = r.line, segs = freshSegs(r), nd = getNode(l, i);
  const eff = effHandles(l, i, segs);
  const other = side === 'in' ? 'out' : 'in';
  const base = nd ? { in: nd.in, out: nd.out } : eff;
  return { r, i, side, other, base, otherLen: base[other] ? lenPx(base[other]) : 0, segs: segs ? JSON.parse(JSON.stringify(segs)) : null };
}

function dragHandle(d, ev) {
  const l = d.r.line; if (!l || !l.points[d.i]) return;
  const p = l.points[d.i], [x, y] = toNorm(ev);
  const v = fromPx(toPx([x - p[0], y - p[1]]));
  let nd = getNode(l, d.i);
  if (!nd) nd = putNode(l, { at: d.i, type: 'smooth', in: d.base.in, out: d.base.out }); // auto -> lisse
  if (ev.altKey) nd.type = 'corner';
  nd[d.side] = v;
  const n = l.points.length, hasOther = d.other === 'in' ? d.i > 0 : d.i < n - 1;
  if (hasOther && nd.type === 'symmetric') nd[d.other] = fromPx(toPx(v).map(c => -c));
  else if (hasOther && nd.type === 'smooth') {
    const pv = toPx(v), pl = Math.hypot(pv[0], pv[1]);
    if (pl > 1e-9) nd[d.other] = fromPx(pv.map(c => -c / pl * d.otherLen)); // sinon : direction inchangée
  }
  // courbe locale : seuls les segments voisins du nœud changent (les poignées d'un nœud ne touchent pas l'auto des voisins)
  if (d.segs) {
    const [a, b] = groupOf(l, d.i);
    const so = d.segs.find(q => q.from === b), si = d.segs.find(q => q.to === a);
    if (so) so.c1 = [so.p0[0] + (nd.out ? nd.out[0] : 0), so.p0[1] + (nd.out ? nd.out[1] : 0)];
    if (si) si.c2 = [si.p1[0] + (nd.in ? nd.in[0] : 0), si.p1[1] + (nd.in ? nd.in[1] : 0)];
    S.local = { id: d.r.id, key: lineKey(l), segs: d.segs, d: segsD(d.segs) };
    S.dragHandle = true;
  }
  scheduleSvg(); updateStatus();
}


// ----- outils sur le tracé : Simplifier…, Départ commun avec… -----
// Un panneau (S.tool, el.toolBox en tête de la fiche) montre un aperçu sur la photo (S.tool.preview) avant d'appliquer ;
// Échap annule, Entrée applique, un seul pas d'annulation. Pendant qu'il est ouvert la photo n'est plus modifiable.
const fmt1 = x => x.toLocaleString(LOCALE, { maximumFractionDigits: 1 });

function closeTool(refocus) {
  const t = S.tool; if (!t) return;
  S.tool = null; clearTimeout(t.timer);
  el.toolBox.hidden = true; el.toolBox.replaceChildren();
  renderSvg();
  if (refocus) { const b = $(t.opener); if (b) b.focus(); }
}

// plein écran sans le panneau latéral (masqué) : le panneau de l'outil flotte sur la photo, en haut à gauche ;
// sinon il reste dans l'onglet des voies, au-dessus de la fiche
function placeToolBox() {
  const float = !!(S.fs && !S.fsSide), wrap = el.stage.parentElement;
  el.toolBox.classList.toggle('floating', float);
  if (float && el.toolBox.parentElement !== wrap) wrap.append(el.toolBox);
  else if (!float && el.toolBox.nextSibling !== el.form) el.form.before(el.toolBox);
}

// ouvre le panneau : t = { kind, rid, opener (sélecteur du bouton à refocaliser), apply(), focus (élément) }
function showTool(t, title, ...kids) {
  closeTool();
  showTab('routes');
  S.tool = t; S.magnet = null;
  el.toolBox.setAttribute('aria-label', title);
  el.toolBox.replaceChildren(h('h3', null, title), ...kids);
  el.toolBox.hidden = false;
  placeToolBox();
  if (phone() && !S.fs && sheetStop === 'ferme') setSheet('apercu'); // téléphone : le panneau de l'outil est dans la feuille
  el.tabPanel.routes.scrollTop = 0;
  renderSvg();
  if (t.focus) t.focus.focus();
}

const toolButtons = (apply, label) => h('div', { class: 'actions' }, apply, h('button', { class: 'btn', type: 'button', id: 'f-tool-cancel', onclick: () => closeTool(true) }, tr('Annuler')));


function openSimplify() {
  const r = selRoute(); if (!r || !r.line) return;
  if (S.hideLines) return toast(tr('Tracés masqués (H) : appuyez sur H pour les afficher'), 'warn');
  const l = r.line;
  if (l.points.length < 3) return toast(tr('Il faut au moins 3 points pour simplifier'), 'warn');
  const val = h('span', { class: 'val' }), res = h('p', { class: 'toolres', 'aria-live': 'polite' }, tr('Calcul…'));
  const slider = h('input', { type: 'range', id: 'f-simpl-tol', min: 0.5, max: 30, step: 0.5, value: S.simplifyTol || 3, 'aria-label': tr('Tolérance de simplification, en pixels de la photo'),
    oninput: () => { tool.preview = null; apply.disabled = true; val.textContent = fmt1(+slider.value) + ' px'; clearTimeout(tool.timer); tool.timer = setTimeout(run, 120); } });
  const apply = h('button', { class: 'btn primary', type: 'button', id: 'f-simpl-apply', disabled: true, onclick: () => tool.apply() }, tr('Appliquer'));
  const tool = { kind: 'simplify', rid: r.id, preview: null, opener: '#f-simplify', seq: 0, timer: 0, focus: slider, apply: () => {
    const d = tool.res; if (S.tool !== tool || !d || d.points.length >= l.points.length || r.line !== l) return;
    pushHistory();
    l.points = d.points; l.nodes = d.nodes; l.belays = d.belays; // étiquette, cotation imposée, nom, sommet : inchangés
    if (l.starts) l.starts = l.starts.map((s, k) => ({ ...s, at: d.keep[k] })).filter(s => s.at >= 1); // jonctions gardées par le serveur
    const n0 = tool.n0;
    closeTool(); S.selPt = null;
    renderAll(); toast(tr('Tracé simplifié : {0} → {1} points', n0, d.points.length));
    const b = $('#f-simplify'); if (b) b.focus();
  } };
  tool.n0 = l.points.length;
  async function run() {
    const my = ++tool.seq, t = +slider.value;
    S.simplifyTol = t; val.textContent = fmt1(t) + ' px';
    let d;
    try { d = await jsonPost('/api/simplify', { w: S.W, h: S.H, points: l.points, nodes: l.nodes || [], belays: l.belays, keep: (l.starts || []).map(s => s.at), tolerance: t }); } catch (e) {
      if (S.tool === tool && my === tool.seq) res.textContent = tr('Simplification impossible : ') + e.message;
      return;
    }
    if (S.tool !== tool || my !== tool.seq) return; // périmé
    tool.res = d; tool.preview = { segs: d.segs, points: d.points, nodes: d.nodes };
    const fewer = d.points.length < l.points.length;
    res.textContent = tr('{0} → {1} points, écart max {2} px photo', l.points.length, d.points.length, fmt1(d.max_error)) + (fewer ? '' : tr(' : rien à simplifier à cette tolérance'));
    apply.disabled = !fewer;
    renderSvg();
  }
  showTool(tool, tr('Simplifier le tracé'),
    h('label', null, tr('Tolérance '), val, slider),
    res,
    h('p', { class: 'note' }, tr('Même courbe avec moins de points : l\'écart ne dépasse jamais la tolérance (en pixels de la photo). Extrémités, relais et angles sont conservés ; pastille et cotation ne bougent pas. Aperçu sur la photo : nouveau tracé plein, ancien atténué.')),
    toolButtons(apply));
  val.textContent = fmt1(+slider.value) + ' px';
  run();
}


// Départ commun : reprend le début du tracé de l'autre voie, du pied jusqu'au point de sa courbe le plus proche du pied de
// la voie courante (découpe exacte de Casteljau), puis enchaîne avec le tracé courant (son pied est remplacé par ce point).
// Renvoie { line, nPre, off (écart pied -> point repris, px photo), joint } ou { error }.
function buildCommon(r, o, segsO, segsR) {
  const lo = o.line, lr = r.line, foot = lr.points[0];
  if (lr.points.length >= 2 && !segsR) return { error: tr('Impossible de calculer la courbe de cette voie.') };
  const hit = nearestOnCurve(segsO, foot[0] * S.W, foot[1] * S.H);
  if (!hit) return { error: tr('La voie {0} n\'a pas de tracé exploitable.', o.num) };
  const q = segsO[hit.k], t = hit.t;
  const lerp = (a, b) => [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t];
  const A = lerp(q.p0, q.c1), B = lerp(q.c1, q.c2), C = lerp(q.c2, q.p1), D = lerp(A, B), E = lerp(B, C), P = lerp(D, E);
  const Pr = [r4(P[0]), r4(P[1])];
  const dpx = (a, b) => Math.hypot((a[0] - b[0]) * S.W, (a[1] - b[1]) * S.H);
  if (dpx(Pr, lo.points[0]) < 2) return { error: tr('Le pied de la voie {0} est au plus près du pied de la voie {1} : il n\'y a rien à reprendre.', r.num, o.num) };
  const rel = (a, c) => fromPx(toPx([a[0] - c[0], a[1] - c[1]]));
  // coupe : au point d'une extrémité du segment si on y tombe (< 0,5 px), sinon de Casteljau au milieu du segment
  let e, split = false;
  if (dpx(Pr, q.p0) < 0.5) e = q.from; else if (dpx(Pr, q.p1) < 0.5) e = q.to; else { e = q.from; split = true; }
  const [ga] = groupOf(lo, e), effE = effHandles(lo, e, segsO);
  const prefixPts = lo.points.slice(0, e + 1).map(p => p.slice());
  const prefixNodes = (lo.nodes || []).filter(nd => nd.at < ga).map(nd => ({ ...nd, in: nd.in && nd.in.slice(), out: nd.out && nd.out.slice() }));
  let jIn;
  if (split) {
    const nd0 = getNode(lo, e);
    const nd = nd0 ? { ...nd0, in: nd0.in && nd0.in.slice(), out: null } : { at: e, type: 'smooth', in: effE.in, out: null };
    if (nd.type === 'symmetric') nd.type = 'smooth';
    nd.out = rel(A, q.p0);
    if (e === 0) nd.in = null;
    prefixNodes.push(nd);
    prefixPts.push(Pr);
    jIn = rel(D, Pr);
  } else jIn = effE.in;
  const nPre = prefixPts.length, jIdx = nPre - 1, shift = jIdx; // un point de la voie courante d'indice i >= 1 devient i + shift
  const jOut = lr.points.length >= 2 ? effHandles(lr, 0, segsR).out : null;
  // type du nœud de jonction : lisse si les poignées sont alignées et opposées, angle sinon
  let jt = 'corner';
  if (nonZero(jIn) && nonZero(jOut)) {
    const a = toPx(jIn), b = toPx(jOut), la = Math.hypot(a[0], a[1]), lb = Math.hypot(b[0], b[1]);
    if (a[0] * b[0] + a[1] * b[1] < 0 && Math.abs(a[0] * b[1] - a[1] * b[0]) / (la * lb) <= 0.04) jt = 'smooth';
  } else if (!jOut && nonZero(jIn)) jt = 'smooth';
  const join = { at: jIdx, type: jt, in: nonZero(jIn) || jt === 'smooth' ? jIn : null, out: nonZero(jOut) || (jt === 'smooth' && jOut) ? jOut : null };
  const rNodes = (lr.nodes || []).filter(nd => nd.at >= 1).map(nd => ({ ...nd, in: nd.in && nd.in.slice(), out: nd.out && nd.out.slice(), at: nd.at + shift }));
  const points = [...prefixPts, ...lr.points.slice(1).map(p => p.slice())];
  const belays = lr.belays.map(b => ({ at: b.at === 0 ? jIdx : b.at + shift, type: b.type })).sort((a, b) => a.at - b.at);
  const starts = (lr.starts || []).map(s => ({ at: s.at + shift, points: s.points.map(p => p.slice()) }));
  const line = { ...lr, points, nodes: [...prefixNodes, join, ...rNodes], belays, starts, label: lr.label || foot.slice() };
  return { line, nPre, off: dpx(foot, Pr), joint: jIdx };
}

function openCommon() {
  const r = selRoute(); if (!r || !r.line) return;
  if (S.hideLines) return toast(tr('Tracés masqués (H) : appuyez sur H pour les afficher'), 'warn');
  if (!r.line.points.length) return toast(tr('Posez d\'abord le pied de la voie (un clic sur la photo) : le départ commun part de là'), 'warn');
  const cands = S.routes.filter(o => o.id !== r.id && o.line && o.line.photo === S.photoId && o.line.points.length);
  const msg = h('p', { class: 'toolres', 'aria-live': 'polite' });
  const apply = h('button', { class: 'btn primary', type: 'button', id: 'f-common-apply', disabled: true, onclick: () => tool.apply() }, tr('Appliquer'));
  const sel = h('select', { id: 'f-common-sel', 'aria-label': tr('Voie avec laquelle partager le départ'), onchange: () => compute(+sel.value) },
    h('option', { value: '' }, cands.length ? tr('Choisir une voie…') : tr('Aucune autre voie tracée sur cette photo')),
    cands.map(o => h('option', { value: o.id, disabled: o.line.points.length < 2 }, `${o.num} — ${o.name || tr('(sans nom)')}` + (o.line.points.length < 2 ? tr(' (tracé incomplet)') : ''))));
  const tool = { kind: 'common', rid: r.id, preview: null, opener: '#f-common', seq: 0, timer: 0, focus: sel, apply: () => {
    const c = tool.cand; if (S.tool !== tool || !c || r.line !== tool.line) return;
    pushHistory();
    Object.assign(r.line, { points: c.line.points, nodes: c.line.nodes, belays: c.line.belays, starts: c.line.starts, label: c.line.label });
    closeTool(); S.selPt = null;
    renderAll(); toast(tr('Départ commun appliqué'));
    const b = $('#f-common'); if (b) b.focus();
  } };
  tool.line = r.line;
  async function compute(id) {
    const my = ++tool.seq, o = S.routes.find(x => x.id === id);
    tool.preview = null; tool.cand = null; apply.disabled = true; msg.removeAttribute('role');
    if (!o) { msg.textContent = ''; renderSvg(); return; }
    msg.textContent = tr('Calcul…');
    const segsO = o.line && o.line.points.length >= 2 ? await segsOf(o) : null;
    const segsR = r.line.points.length >= 2 ? await segsOf(r) : null;
    if (S.tool !== tool || my !== tool.seq) return;
    const c = segsO ? buildCommon(r, o, segsO, segsR) : { error: tr('La voie {0} n\'a pas de tracé : rien à reprendre.', o.num) };
    if (c.error) { msg.textContent = c.error; msg.setAttribute('role', 'alert'); renderSvg(); return; }
    let segs;
    try {
      const item = { ...lineItem({ ...r, line: c.line }), key: 'preview' };
      const sm = await api('/api/smooth', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ w: S.W, h: S.H, lines: [item], text_scale: tscale(photo()) }) });
      segs = sm.preview && sm.preview.segs;
    } catch (e) { msg.textContent = tr('Aperçu impossible : ') + e.message; return; }
    if (S.tool !== tool || my !== tool.seq) return;
    tool.cand = c;
    tool.preview = { segs, points: c.line.points, nodes: c.line.nodes, joint: c.joint };
    const n0 = r.line.points.length;
    msg.textContent = tr('{0} de la voie {1}, du pied jusqu\'au point le plus proche du pied de la voie {2} (à {3} px), puis le tracé actuel : {4} → {5} points. Les relais de la voie {6} ne sont pas copiés.', trn(c.nPre, '{0} point repris', '{0} points repris', c.nPre), o.num, r.num, fmt1(c.off), n0, c.line.points.length, o.num);
    apply.disabled = false;
    renderSvg();
  }
  showTool(tool, tr('Départ commun'),
    h('label', null, tr('Partager le départ avec'), sel),
    msg,
    h('p', { class: 'note' }, tr('Le début du tracé de l\'autre voie est repris à l\'identique (découpe exacte de la courbe), puis le tracé de la voie continue depuis ce point ; son pied est remplacé. La pastille reste où elle est.')),
    toolButtons(apply));
  if (!cands.length) msg.textContent = tr('Aucune autre voie n\'a de tracé sur cette photo : rien à reprendre.');
}


// ----- type du nœud -----
// Renvoie le nœud (ou null = auto) qu'il faut écrire pour que le point i prenne ce type SANS changer la forme de la courbe :
// les poignées effectives sont figées (symétrique : longueurs moyennées ; lisse : alignées sur la poignée « out »).
function nodeFor(l, i, type, segs) {
  if (type === 'auto') return null;
  const n = l.points.length, cur = getNode(l, i), eff = effHandles(l, i, segs);
  const needIn = i > 0, needOut = i < n - 1;
  let vin = cur ? cur.in : eff.in, vout = cur ? cur.out : eff.out;
  if (type !== 'corner') {
    if (needIn && !nonZero(vin)) vin = nonZero(eff.in) ? eff.in : fallbackHandle(l, i, 'in');
    if (needOut && !nonZero(vout)) vout = nonZero(eff.out) ? eff.out : fallbackHandle(l, i, 'out');
  }
  if (!needIn) vin = null;
  if (!needOut) vout = null;
  if (type !== 'corner' && vin && vout) {
    const pi = toPx(vin), po = toPx(vout), li = Math.hypot(pi[0], pi[1]), lo = Math.hypot(po[0], po[1]);
    const dir = lo > 0 ? [po[0] / lo, po[1] / lo] : [-pi[0] / li, -pi[1] / li];
    const lin = type === 'symmetric' ? (li + lo) / 2 : li, lout = type === 'symmetric' ? (li + lo) / 2 : lo;
    vin = fromPx([-dir[0] * lin, -dir[1] * lin]); vout = fromPx([dir[0] * lout, dir[1] * lout]);
  }
  if (type === 'corner') { vin = nonZero(vin) ? vin : null; vout = nonZero(vout) ? vout : null; }
  return { at: cur ? cur.at : i, type, in: vin, out: vout };
}

// Applique un type à tous les nœuds idxs (une entrée d'annulation) ; removeHandles : angle sans poignée.
async function setNodeTypes(idxs, type, removeHandles) {
  const r = selRoute();
  if (!r || !r.line || !idxs.length || idxs.some(i => !r.line.points[i])) return toast(tr('Sélectionnez un point de la voie'));
  const l = r.line;
  if (l.points.length < 2) return toast(tr('Un nœud demande au moins deux points'), 'warn');
  if (S.hideLines) return toast(tr('Tracés masqués (H) : appuyez sur H pour les afficher'), 'warn');
  const segs = await segsOf(r);
  if (r.line !== l || selRoute() !== r || JSON.stringify(S.selPts) !== JSON.stringify(idxs)) return; // l'état a changé pendant l'attente du serveur
  const ch = [];
  for (const i of idxs) {
    const cur = getNode(l, i);
    const nd = removeHandles ? { at: cur ? cur.at : i, type: 'corner', in: null, out: null } : nodeFor(l, i, type, segs);
    if (JSON.stringify(nd) !== JSON.stringify(cur)) ch.push({ cur, nd });
  }
  if (!ch.length) return;
  pushHistory();
  for (const c of ch) if (c.cur) dropNode(l, c.cur);
  for (const c of ch) if (c.nd) putNode(l, c.nd);
  renderSvg(); updateStatus(); updateHint();
}

// N : type suivant, à partir du type du premier nœud sélectionné, appliqué à tous
function cycleNodeType(d) {
  const r = selRoute(), idx = S.selPts.slice();
  if (!r || !r.line || !idx.length || !r.line.points[idx[0]]) return toast(tr('Sélectionnez un point de la voie'));
  const t = nodeType(r.line, idx[0]), nt = NODE_TYPES[(NODE_TYPES.indexOf(t) + d + NODE_TYPES.length) % NODE_TYPES.length];
  setNodeTypes(idx, nt).then(() => { if (idx.every(i => nodeType(r.line || {}, i) === nt)) toast((idx.length > 1 ? idx.length + tr(' nœuds : ') : tr('Nœud : ')) + NODE_LABEL[nt].toLowerCase()); });
}

// icônes de la barre (SVG en trait, couleur du texte)
const NODE_ICONS = {
  auto: () => [sv('circle', { cx: 8, cy: 8, r: 4.6 })],
  smooth: () => [sv('rect', { x: 3.4, y: 3.4, width: 9.2, height: 9.2, rx: 3 })],
  symmetric: () => [sv('rect', { x: 3.4, y: 3.4, width: 9.2, height: 9.2, rx: 3 }), sv('circle', { cx: 8, cy: 8, r: 1.6, fill: 'currentColor', stroke: 'none' })],
  corner: () => [sv('path', { d: 'M8 2.6L13.4 8L8 13.4L2.6 8Z', 'stroke-linejoin': 'round' })],
  none: () => [sv('path', { d: 'M2.5 13.5L13.5 2.5' }), sv('circle', { cx: 2.5, cy: 13.5, r: 1.6, fill: 'currentColor' }), sv('circle', { cx: 13.5, cy: 2.5, r: 1.6, fill: 'currentColor' })],
};

const nodeIco = key => sv('svg', { class: 'ico', viewBox: '0 0 16 16', width: 16, height: 16, fill: 'none', stroke: 'currentColor', 'stroke-width': 1.7, 'aria-hidden': 'true' }, ...NODE_ICONS[key]());

function initNodeBar() {
  const hintTxt = { auto: 'tangente automatique', smooth: tr('poignées alignées'), symmetric: tr('poignées alignées et de même longueur'), corner: tr('poignées indépendantes') };
  // un seul bouton : le type actuel (icône et nom), qui ouvre la liste des types (N : type suivant au clavier)
  const types = () => { const r = selRoute(), l = r && r.line; return l ? new Set(S.selPts.filter(i => l.points[i]).map(i => nodeType(l, i))) : new Set(); };
  el.nodeMenu = kebab(tr('Type du nœud'), () => {
    const r = selRoute(), l = r && r.line, ts = types(), idx = S.selPts.slice();
    return [...NODE_TYPES.map(t => ({ label: NODE_LABEL[t], note: hintTxt[t], icon: nodeIco(t), checked: ts.size === 1 && ts.has(t), onclick: () => setNodeTypes(idx, t) })), '-',
      { label: tr('Retirer les poignées'), note: 'angle, segments droits', icon: nodeIco('none'), onclick: () => setNodeTypes(idx, 'corner', true),
        disabled: !l || idx.every(i => { const nd = getNode(l, i); return nd && nd.type === 'corner' && !(nd.in || nd.out); }) }];
  }, { id: 'f-nodetype', cls: 'btn sm ib menubtn', title: tr('Type du ou des nœuds sélectionnés (N : type suivant)') });
  el.nodeCount = h('span', { class: 'sr', 'aria-live': 'polite' }); // lu par les lecteurs d'écran ; le nombre est visible dans l'indication de la barre
  el.nodeBar.replaceChildren(el.nodeCount, el.nodeMenu);
}

// Voie choisie dans la barre d'outils : pastille, nom et cotation ; ses actions sur le tracé (à droite de la barre) en
// outil Sélection seulement (pas pendant un panneau d'outil ni le calage de l'image de référence). Boutons de
// type de nœud : seulement si au moins un nœud de la voie est sélectionné ; ils agissent sur tous les nœuds sélectionnés
// (types différents : état « mixed »). « Prolonger depuis le pied / le sommet » : quand le premier ou le dernier nœud
// est le seul sélectionné.
function syncCtxBar() {
  syncSheetHead();
  const r = selRoute(), l = r && r.line, idx = S.selPts;
  const on = !!(l && l.photo === S.photoId && l.points.length >= 2 && photo() && !S.hideLines && S.mode === 'select' && !S.tool && !S.align && !S.calib);
  el.ctxRoute.hidden = !r || !photo();
  if (r) {
    el.ctxNum.textContent = r.num || '?';
    el.ctxNum.style.background = r.color || unknownBand().color;
    el.ctxNum.style.color = r.text || '#fff';
    el.ctxName.replaceChildren(h('b', null, r.name || tr('(sans nom)')), r.grade ? h('span', { class: 'ctxgrade' }, r.grade) : '');
    el.ctxName.title = (r.num || '?') + ' · ' + (r.name || tr('(sans nom)')) + (r.grade ? ' · ' + r.grade : '');
  }
  el.ctxActs.hidden = !on;
  if (!on) return;
  const nodes = idx.length > 0 && idx.every(i => l.points[i]);
  const endSel = nodes && idx.length === 1 && (idx[0] === 0 || idx[0] === l.points.length - 1) ? (idx[0] === 0 ? 'foot' : 'top') : null;
  el.extendBtn.hidden = !endSel;
  if (endSel) {
    el.extendBtn.dataset.end = endSel;
    el.extendBtn.textContent = endSel === 'foot' ? tr('+ Prolonger le pied') : tr('+ Prolonger le sommet');
    el.extendBtn.title = endSel === 'foot' ? tr('Passer en Tracer : les clics ajoutent des points sous le pied (Échap : quitter)') : tr('Passer en Tracer : les clics ajoutent des points au-dessus du sommet (Échap : quitter)');
    el.extendBtn.setAttribute('aria-pressed', 'false');
  }
  el.nodeBar.hidden = !nodes;
  el.removePtBtn.hidden = !nodes;
  if (nodes) {
    const many = idx.length > 1, lab = many ? tr('Retirer les ') + idx.length + ' points' : tr('Retirer le point');
    el.removePtBtn.setAttribute('aria-label', lab);
    el.removePtBtn.title = lab + tr(' (Suppr, ou clic droit sur un point)');
  }
  if (nodes) {
    const types = new Set(idx.map(i => nodeType(l, i)));
    const one = types.size === 1 ? [...types][0] : null;
    el.nodeMenu.replaceChildren(nodeIco(one || 'auto'), h('span', { class: 'lb' }, one ? NODE_LABEL[one] : tr('Types mêlés')), h('span', { class: 'caret', 'aria-hidden': 'true' }, '▾'));
    el.nodeMenu.setAttribute('aria-label', tr('Type du nœud : ') + (one ? NODE_LABEL[one] : tr('types mêlés')));
    el.nodeCount.textContent = idx.length > 1 ? idx.length + tr(' nœuds sélectionnés') : '';
  }
}

function toggleBelay(i) {
  const r = selRoute();
  if (!r || !r.line || i == null || !r.line.points[i]) return toast(tr('Survolez ou sélectionnez un point de la voie'));
  if (i === r.line.points.length - 1) return toast(tr('Le dernier point est toujours un relais (Maj+B : changer son type)'));
  pushHistory();
  const l = r.line;
  l.belays = l.belays.some(b => b.at === i) ? l.belays.filter(b => b.at !== i) : [...l.belays, { at: i, type: '' }].sort((a, b) => a.at - b.at);
  renderSvg(); updateStatus();
}

// B sur plusieurs nœuds : si tous (hors dernier point, toujours relais) sont déjà des relais, on les retire tous ; sinon on
// en fait des relais de tous. Une seule entrée d'annulation.
function toggleBelaySel() {
  const r = selRoute(); if (!r || !r.line) return;
  const l = r.line, last = l.points.length - 1, idx = S.selPts.filter(i => l.points[i] && i !== last);
  if (!idx.length) return toast(tr('Le dernier point est toujours un relais (Maj+B : changer son type)'));
  const all = idx.every(i => l.belays.some(b => b.at === i));
  pushHistory();
  l.belays = all ? l.belays.filter(b => !idx.includes(b.at)) : [...l.belays, ...idx.filter(i => !l.belays.some(b => b.at === i)).map(i => ({ at: i, type: '' }))].sort((a, b) => a.at - b.at);
  renderSvg(); updateStatus();
  toast(all ? idx.length + tr(' relais retirés') : tr('Relais sur ') + idx.length + tr(' nœuds'));
}

// Maj+B sur plusieurs nœuds : tous les relais sélectionnés prennent le type qui suit celui du premier d'entre eux
function cycleBelaySel() {
  const r = selRoute(); if (!r || !r.line) return;
  const l = r.line, rel = S.selPts.filter(i => l.points[i] && belayAt(l, i) !== null);
  if (!rel.length) return toast(tr('Aucun relais dans la sélection (B : en faire des relais)'));
  const ids = S.belayTypes.map(b => b.id), eff = belayAt(l, rel[0]) || S.belayDefault;
  const next = ids[(ids.indexOf(eff) + 1) % ids.length];
  pushHistory();
  for (const i of rel) setBelayType(l, i, next === S.belayDefault ? '' : next);
  renderSvg(); updateStatus();
  toast(tr('Relais : ') + belayLabel(next));
}

// Maj+B : type de relais suivant (dans l'ordre de la légende) sur le point survolé ou sélectionné ;
// le type par défaut du thème s'écrit « vide », jamais en dur.
function cycleBelay(i) {
  const r = selRoute();
  if (!r || !r.line || i == null || !r.line.points[i]) return toast(tr('Survolez ou sélectionnez un point de la voie'));
  const cur = belayAt(r.line, i);
  if (cur === null) return toast(tr('Ce point n\'est pas un relais (B : en faire un relais)'));
  const ids = S.belayTypes.map(b => b.id);
  const eff = cur || S.belayDefault;
  const next = ids[(ids.indexOf(eff) + 1) % ids.length];
  pushHistory();
  setBelayType(r.line, i, next === S.belayDefault ? '' : next);
  S.selPt = i;
  renderSvg(); updateStatus();
  toast(tr('Relais : ') + belayLabel(next));
}


// ----- pointeur -----
let down = null;
