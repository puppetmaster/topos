'use strict';
/* Éditeur de secteur : rendu SVG de la photo, nœuds partagés entre voies et aimant.
   Fragment de la fermeture historique d'editorPage : ces déclarations sont de portée globale (partagées par les
   scripts de l'éditeur, voir DESIGN.md) ; les instructions s'exécutent dans initRender(), appelée par editorPage()
   dans l'ordre des fichiers. */

// Liseré d'une voie de couleur hex : blanc pour une couleur foncée, presque noir pour une couleur claire
// (luminance WCAG > 0,45 : jaune, vert pomme, lilas, gris) ; même règle que theme.HaloOn et topo.typ.
// voie fermée : couleur du tracé et de la pastille (render.ClosedColor), et croix rouge à liseré blanc qui barre
// la pastille (x, y : centre ; bwx × bh : pastille ; s : échelle des pastilles), comme le PDF
const CLOSED_COLOR = '#8c8c8c';
function closedCross(x, y, bwx, bh, s) {
  const m = 0.6 * MM * s, x0 = x - bwx / 2 - m, x1 = x + bwx / 2 + m, y0 = y - bh / 2 - m, y1 = y + bh / 2 + m;
  const ln = (stroke, sw) => [[x0, y0, x1, y1], [x0, y1, x1, y0]].map(([a, b, c, d]) => sv('line', { x1: a, y1: b, x2: c, y2: d, stroke, 'stroke-width': sw, 'stroke-linecap': 'round' }));
  return sv('g', { class: 'closedx', 'pointer-events': 'none' }, ...ln('#fff', 2.6 * s), ...ln(WARN_COLOR, 1.3 * s));
}

function haloOf(hex) {
  const m = /^#?([0-9a-f]{6})$/i.exec(hex || '');
  if (!m) return '#fff';
  const n = parseInt(m[1], 16), lin = c => { c /= 255; return c <= 0.03928 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4); };
  const l = 0.2126 * lin(n >> 16) + 0.7152 * lin((n >> 8) & 255) + 0.0722 * lin(n & 255);
  return l > 0.45 ? '#1a1a1a' : '#fff';
}

function scheduleSvg() {
  if (svgQueued) return;
  svgQueued = true;
  requestAnimationFrame(() => {
    svgQueued = false;
    const t0 = performance.now();
    renderSvg();
    svgAt = performance.now();
    svgCost = 0.7 * svgCost + 0.3 * (svgAt - t0);
  });
}

// Outil Tracer, survol (souris, stylet proche de l'écran) : quand seul le pointeur bouge, le trait provisoire
// suit sans refaire tout le rendu (toutes les voies, numéros, cotations : plusieurs ms par image sur un gros
// secteur). provKey résume ce dont dépend le reste du trait ; s'il change, ou sans trait affiché, rendu complet.
function provKey(r, end) {
  const l = r.line, p = l.points[end === 'foot' ? 0 : l.points.length - 1];
  return [r.id, end, end === 'foot' && footLocked(r), l.points.length, p[0], p[1], S.view.s, r.color].join();
}

let provQueued = false;
function provMove() {
  if (provQueued) return;
  provQueued = true;
  requestAnimationFrame(() => {
    provQueued = false;
    if (svgQueued) return; // un rendu complet est déjà prévu pour cette image
    const r = selRoute(), l = r && r.line, ls = el.ov.querySelectorAll('line.prov'), p = S.ptr;
    const inside = p && p[0] >= 0 && p[0] <= 1 && p[1] >= 0 && p[1] <= 1;
    if (!l || !l.points.length || ls.length !== 2 || !inside || S.insHover || S.magnet || S.dragHandle) { scheduleSvg(); return; }
    const end = l.points.length >= 2 && drawEnd(l, p) === 'foot' ? 'foot' : 'top';
    if (ls[0].dataset.key !== provKey(r, end)) { scheduleSvg(); return; }
    const x = String(p[0] * S.W), y = String(p[1] * S.H);
    for (const ln of ls) { ln.setAttribute('x2', x); ln.setAttribute('y2', y); }
  });
}

// Zoom (pincement, molette, curseur) : les tracés suivent la transformation CSS de #world ; renderSvg ne recalcule
// que les épaisseurs (en 1/zoom). Sur un appareil où il coûte plus d'une demi-image (téléphone, gros secteur),
// #world reste une couche composée pendant le geste : le zoom ne fait alors que déplacer des pixels déjà dessinés, sans
// saccade. Agrandis, ces pixels se voient et les poignées grossissent : le tracé est redessiné en cours de geste dès que
// l'échelle a changé de plus d'un quart, au plus un cinquième du temps, puis une fois le geste posé.
let svgCost = 0, zoomSvgT = 0, svgScale = 0, svgAt = 0; // svgScale, svgAt : zoom et heure du dernier rendu
function scheduleZoomSvg() {
  if (svgCost < 8) { scheduleSvg(); return; }
  if (svgQueued) return; // rendu déjà prévu pour l'image suivante, au zoom qu'il trouvera
  const drift = Math.max(S.view.s / svgScale, svgScale / S.view.s);
  clearTimeout(zoomSvgT);
  const redraw = () => { el.stage.classList.remove('zooming'); scheduleSvg(); }; // sans la couche, tout est redessiné net
  if (drift > 1.25 && performance.now() - svgAt > Math.max(100, 5 * svgCost)) { redraw(); return; }
  el.stage.classList.add('zooming');
  zoomSvgT = setTimeout(redraw, 150);
}
// le zoom est fini (animation de la vue) : plus de couche ni de rendu en attente, l'appelant redessine
function endZoomSvg() { clearTimeout(zoomSvgT); el.stage.classList.remove('zooming'); }

// Gros plan : le symbole d'un relais, qui grossit avec la photo, cacherait le bout du tracé qu'on ajuste. Pendant qu'on
// trace (outils Tracer et Relais, poignée tenue), dès qu'on a zoomé et qu'il dépasse BELAY_MAX pixels à l'écran, un point
// noir de taille constante le remplace ; la voie tracée, il reprend sa forme (éditeur seulement).
const BELAY_MAX = 22;
function belayAsDot(bsz) {
  const tracing = S.mode === 'draw' || S.mode === 'belay' || !!S.dragHandle;
  return tracing && bsz * S.view.s > BELAY_MAX && !!stageWH && S.view.s > fitView(stageWH.w, stageWH.h).s * 1.2;
}
const belayDot = (x, y, k) => sv('circle', { class: 'belaydot', cx: x, cy: y, r: 3.5 * k, fill: '#111', stroke: '#fff', 'stroke-width': 1.2 * k, 'pointer-events': 'none' });

// Gros plan : le trait grossirait avec la photo jusqu'à cacher le rocher. Au-delà de LINE_MAX pixels à l'écran (ou de sa
// largeur dans la vue ajustée, si elle est plus grande), il garde sa largeur : facteur à appliquer au trait et à son
// liseré (éditeur seulement ; la vue ajustée reste celle du PDF).
const LINE_MAX = 7;
function lineCap(lw) {
  const fitS = stageWH ? fitView(stageWH.w, stageWH.h).s : 0;
  return Math.min(1, Math.max(LINE_MAX, lw * fitS) / (lw * S.view.s));
}

// calque des annotations de la photo : éditable avec l'outil Annoter ; sans outil ni voie choisie, en toucher une l'ouvre
// (editAnnot) ; sinon inerte. Hors de l'outil, il est gardé tant que
// les annotations, la taille et le zoom ne changent pas : glisser un nœud ou une étiquette ne le refait pas (des
// centaines d'éléments sur une photo très annotée).
let annotsMemo = { key: '', node: null };
function annotsLayer(k) {
  if (S.mode === 'annot') return annotC().layer(S.W, S.H, k);
  const anns = photo().annotations || [];
  if (!anns.length) return null;
  const inert = g => (S.mode === 'select' && S.sel == null ? g.removeAttribute('pointer-events') : g.setAttribute('pointer-events', 'none'));
  const key = JSON.stringify([anns, S.W, S.H, k, fontsKey()]);
  if (annotsMemo.key === key) { inert(annotsMemo.node); return annotsMemo.node; }
  const a = annotLayer(anns, S.W, S.H, k, { pick: true });
  inert(a);
  annotsMemo = { key, node: a };
  return a;
}

// Polices prêtes ou non : les mesures de texte (pastilles, cotations) en dépendent.
const fontsKey = () => (document.fonts ? document.fonts.status : '');

// Rendu par voie gardé d'une image à l'autre (renderSvg) : une voie qui n'est ni choisie ni en aperçu n'est refaite
// que si elle-même, sa géométrie (serveur), sa pastille ou les réglages communs changent. Sur un gros secteur, glisser
// une étiquette ou un nœud ne refait plus que la voie touchée au lieu de toutes (plusieurs milliers d'éléments).
const routeMemo = new Map();

function renderSvg() {
  syncBelayBox(); syncCtxBar();
  const selR = selRoute(), others = selR && selR.line && selR.line.photo === S.photoId ? otherPoints(selR.id) : null; // nœuds des autres voies (partage)
  syncShared(others);
  svgScale = S.view.s;
  if (!photo()) { el.ov.replaceChildren(); return; }
  if (S.hideLines) { // H : seuls les tracés, pastilles et cotations disparaissent ; les annotations restent
    const k = 1 / S.view.s, annots = annotsLayer(k);
    el.ov.replaceChildren(...(annots ? [annots] : []), ...(schemaOn() ? [schemaLayer(k)] : []), ...calibMarkers(k));
    return;
  }
  syncFrom();
  ensurePaths();
  const k = 1 / S.view.s;
  const sel = S.sel;
  const out = [], tags = [], top = [], leaders = [];
  const selSet = new Set(S.selPts), tool = S.tool && S.tool.preview ? S.tool : null;
  // voies des secteurs voisins (S.borders) : dessinées comme les autres, en tirets, sans cotation ni relais
  const routes = S.routes.concat(borders()).filter(r => r.line && r.line.photo === S.photoId && r.line.points.length > 0);
  routes.sort((a, b) => Number(a.id === sel) - Number(b.id === sel));
  // tailles du PDF (draw-photo de topo.typ), en pixels d'image : u = pixels par point
  const P = pdfGeom(), u = P.u, pk = P.k;
  const lw0 = Math.max(1.8, Math.min(2.9 * pk * P.rel, 3.3)) * u, cap = lineCap(lw0);
  const lw = lw0 * cap, ul = u * cap; // épaisseur du trait, et unité de son liseré
  // tracés déduits des zooms (vue d'ensemble) : au style effectif, comme le PDF et la page web (tirets par défaut sur
  // une vue d'ensemble, voir effLineStyle), un peu pâles car non modifiables ici ; un clic choisit la voie, ce qui
  // ouvre le zoom où elle est tracée (selectRoute)
  const ghosts = [], drawn = S.routes.map(r => ({ r, dl: derivedLine(r) })).filter(o => o.dl);
  const colorOf = r => r.status === 'closed' ? CLOSED_COLOR : r.color || unknownBand().color;
  const foot = overviewRow(drawn.map(({ r, dl }) => ({ r, x: dl.points[0][0] * S.W, y: dl.points[0][1] * S.H, mx: dl.points.reduce((t, p) => t + p[0], 0) / dl.points.length, col: colorOf(r) })), k); // numéros sous la falaise
  if (foot) ghosts.push(foot.under);
  for (const { r, dl } of drawn) {
    const d = polyD(dl), col = r.status === 'closed' ? CLOSED_COLOR : r.color || unknownBand().color;
    const ls = effLineStyle({ line: dl, status: r.status }, photo()), lwr = lw * ls.w;
    const dash = r.status === 'closed' || ls.dash === 'dashed' ? `${lwr * 2.6} ${lwr * 2.8}` : ls.dash === 'dotted' ? `0 ${lwr * 2.4}` : null;
    const hc = ls.halo === 'none' ? null : ls.halo === 'auto' ? haloOf(col) : ls.halo;
    const g = sv('g', { class: 'derived', 'data-route': r.id, 'data-dash': ls.dash, opacity: sel != null && r.id !== sel ? 0.3 : 0.85 });
    const to = r.status === 'closed' ? null : fadeOf(effGrade(r)), gid = 'fade-d-' + r.id;
    if (to) g.append(fadeGrad(gid, d, col, to));
    g.append(hc ? sv('path', { d, fill: 'none', stroke: hc, 'stroke-width': lwr + 1.8 * ul * ls.w, 'stroke-dasharray': dash, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'pointer-events': 'none' }) : '',
      sv('path', { d, fill: 'none', stroke: to ? `url(#${gid})` : col, 'stroke-width': lwr, 'stroke-dasharray': dash, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'pointer-events': 'none' }),
      sv('path', { class: 'derived-hit', d, fill: 'none', stroke: 'transparent', 'stroke-width': 14 * k, 'pointer-events': 'stroke', style: 'cursor:pointer' }));
    const [fx, fy] = dl.points[0];
    const t = foot ? '' : sv('text', { x: fx * S.W, y: fy * S.H + 16 * k, 'font-size': 13 * k, 'text-anchor': 'middle', fill: col, stroke: '#fff', 'stroke-width': 3 * k, 'paint-order': 'stroke', 'font-weight': 700, 'pointer-events': 'none' });
    if (t) { t.textContent = r.num; g.append(t); }
    const ttl = sv('title', {}); ttl.textContent = tr('Voie {0} : tracée sur le zoom (cliquer pour l\'y modifier)', r.num); g.append(ttl);
    g.addEventListener('pointerdown', ev => { ev.stopPropagation(); ev.preventDefault(); selectRoute(r.id); });
    ghosts.push(g);
  }
  if (foot) ghosts.push(foot.over);
  const badgeAt = badgePlaces(routes);
  const bsc = badgeScale(), bw = 5.4 * MM * pk * bsc * u;          // côté d'une pastille
  const bsz = 4.4 * MM * pk * bsc * u, dots = belayAsDot(bsz);      // symbole d'un relais ; en gros plan, un point
  const bh = dots ? 7 * k : bsz / 2;                               // demi-côté de ce qui est dessiné
  // tout ce dont dépend le dessin d'une voie, hors la voie elle-même (routeMemo)
  const common = JSON.stringify([k, S.W, S.H, S.photoId, sel != null, lw, ul, bw, bsc, dots, P, S.belayDefault, S.pitchPieces, S.pitchHalo,
    S.warning, S.siteWarning, unknownBand().color, effScale(photo(), 'grade'), fontsKey(), tool && tool.rid, topo.lines || null, (photo() || {}).line_style || null]);
  const seen = new Set();
  for (const r of routes) {
    const l = r.line, isSel = r.id === sel, dim = sel != null && !isSel, lay = layout.get(String(r.id));
    const plabels = (lay && lay.pitch_labels) || []; // grande voie : étiquettes des longueurs à la place de la cotation
    // voie fermée : grise, en tirets, pastille barrée d'une croix rouge (comme le PDF et la page web)
    const closed = r.status === 'closed' && !r.ext;
    const col = closed ? CLOSED_COLOR : r.color || unknownBand().color;
    const own = !!(r.warning || '').trim(); // interdiction propre : liseré rouge entre le halo et le trait
    const ls = effLineStyle(r, photo()), lwr = lw * ls.w; // style du tracé (thème × photo × voie)
    const w = lwr / k, wh = (lwr + (own ? 4.8 : 1.8) * ul * ls.w) / k;
    const haloCol = c => ls.halo === 'none' ? 'none' : ls.halo === 'auto' ? haloOf(c) : ls.halo;
    const previewing = !!(tool && tool.rid === r.id);
    // photo petite (tablette, téléphone) : une voie choisie met les autres presque en retrait, pour que ses pastilles et sa cotation se lisent
    seen.add(r.id);
    const mkey = isSel || previewing ? null : JSON.stringify([r, lay || null, badgeAt.get(r.id), pathOf(r), effGrade(r), badgeRange(r), fadeOf(effGrade(r)), (r.pitches || []).map(p => fadeOf(p.grade))]);
    const memo = mkey && routeMemo.get(r.id);
    if (memo && memo.common === common && memo.key === mkey) { out.push(memo.g); leaders.push(...memo.leaders); tags.push(...memo.tags); continue; }
    const tags0 = tags.length, leaders0 = leaders.length;
    const g = sv('g', { opacity: dim ? 0.4 : previewing ? 0.3 : 1 });
    // grande voie : morceaux colorés par cotation + halo continu (comme le PDF et la page web) ;
    // pg sert aussi aux étiquettes et au surlignage d'une longueur de la voie choisie
    const pgAll = S.pitchPieces ? pitchGeom(r) : null, pg = isSel ? pgAll : null;
    // pointillé de points ronds (dotted, projets), comme le PDF ; tirets (dashed, voies voisines)
    // tirets : les bouts ronds mangent une épaisseur de chaque espace, d'où un espace plus long que le tiret
    const dashed = r.ext ? `${lwr * 2.6} ${lwr * 1.8}` : closed || ls.dash === 'dashed' ? `${lwr * 2.6} ${lwr * 2.8}` : ls.dash === 'dotted' ? `0 ${lwr * 2.4}` : null;
    const pieces = pgAll ? pgAll.filter(x => x && !x.common) : [];
    if (l.points.length >= 2 && pieces.length && S.pitchHalo) {
      const hh = S.pitchHalo;
      g.append(sv('path', { class: 'grandhalo', d: pathOf(r), fill: 'none', stroke: hh.color, 'stroke-opacity': hh.opacity, 'stroke-width': w * hh.width * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'pointer-events': 'none' }));
    }
    // départ commun : la partie commune (dessinée par la référence) en pointillé discret sur la voie choisie
    const fj = isSel && l.from && fromAt(r), ja = isSel && l.join && joinAt(r);
    if (fj || ja) {
      const cs = [...(fj && commonSegs(r, fj.idx) || []), ...(ja && tailSegs(ja.ref, ja.idx) || [])];
      if (cs && cs.length) {
        const cd = segsD(cs);
        g.append(sv('path', { class: 'commonpath', d: cd, fill: 'none', stroke: '#111', 'stroke-opacity': 0.45, 'stroke-width': 4.2 * k, 'stroke-linecap': 'round', 'stroke-dasharray': `0.1 ${7 * k}`, 'pointer-events': 'none' }),
          sv('path', { class: 'commonpath', d: cd, fill: 'none', stroke: '#fff', 'stroke-opacity': 0.95, 'stroke-width': 2.4 * k, 'stroke-linecap': 'round', 'stroke-dasharray': `0.1 ${7 * k}`, 'pointer-events': 'none' }));
      }
    }
    if (pg) {
      const cur = pg.find(x => x && x.pid === S.pitchSel);
      if (cur) g.append(sv('path', { d: cur.d, fill: 'none', stroke: '#fff', 'stroke-opacity': 0.85, 'stroke-width': 17 * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'pointer-events': 'none' }),
        sv('path', { class: 'pitchhl', d: cur.d, fill: 'none', stroke: col, 'stroke-opacity': 0.55, 'stroke-width': 12 * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'pointer-events': 'none' }));
    }
    if (l.points.length >= 2) {
      const d = pathOf(r);
      // autres départs (line.starts) : halos sous celui du tracé, traits par-dessus, à la couleur de la première longueur
      const sds = r.ext ? [] : startDs(r), scol = (!closed && pieces[0] && pieces[0].color) || col;
      for (const sd of sds) g.append(sv('path', { class: 'hit', 'data-route': r.id, d: sd, 'stroke-width': 16 * k, 'stroke-linecap': 'round' }),
        sv('path', { class: 'starthalo', d: sd, fill: 'none', stroke: haloCol(scol), 'stroke-width': wh * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'stroke-dasharray': dashed }));
      g.append(
        sv('path', { class: 'hit', 'data-route': r.id, d, 'stroke-width': 16 * k, 'stroke-linecap': 'round' }),
        sv('path', { class: 'linehalo', d, fill: 'none', stroke: haloCol(col), 'stroke-width': wh * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'stroke-dasharray': dashed }));
      if (own) for (const x of [...sds, d]) g.append(sv('path', { class: 'warnline', d: x, fill: 'none', stroke: WARN_COLOR, 'stroke-width': lwr + 3 * ul * ls.w, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'stroke-dasharray': dashed, 'pointer-events': 'none' }));
      for (const sd of sds) g.append(sv('path', { class: 'startline', 'data-start-line': r.id, d: sd, fill: 'none', stroke: scol, 'stroke-width': w * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'stroke-dasharray': dashed }));
      // longueurs sans morceau (plus de longueurs que de relais, ou l'inverse) : le tracé garde la couleur de la voie
      const covered = pieces.length && pieces.length === belayEnds(l).length;
      // cotation à cheval sur deux niveaux : dégradé du premier, au pied, au second
      const paint = (id, dd, c, grade) => { const to = closed ? null : fadeOf(grade); if (!to || to === c) return c; g.append(fadeGrad(id, dd, c, to)); return `url(#${id})`; };
      g.append(sv('path', { 'data-line': r.id, d, fill: 'none', stroke: covered ? 'none' : paint('fade-' + r.id, d, col, effGrade(r)), 'stroke-width': w * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'stroke-dasharray': dashed }));
      const pg0 = x => (r.pitches.find(p => p.pid === x.pid) || {}).grade; // sans cotation : celle de la voie
      for (const x of pieces) {
        g.append(sv('path', { class: 'pitchseg', d: x.d, fill: 'none', stroke: paint(`fade-${r.id}-${x.pid}`, pg0(x) ? x.d : d, closed ? col : x.color || col, pg0(x) || effGrade(r)), 'stroke-width': w * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'stroke-dasharray': dashed, 'pointer-events': 'none' }));
      }
    }
    // relais : symbole du type (mêmes dessins que la page web et le PDF), dernier point compris ;
    // taille proportionnelle à celle des pastilles. Le relais final prend line.top, à défaut le
    // type d'un relais écrit sur ce point, à défaut le type par défaut du thème.
    const rel = r.ext ? new Map() : relayTypes(l);
    if (!r.ext && joinAt(r)) rel.delete(l.points.length - 1); // arrivée commune : pas de relais à la jonction, la référence continue
    for (const [i, t] of rel) {
      const p = l.points[i]; if (!p) continue;
      // pas de relais (aucun) : rien dans le PDF ni sur le site ; ici, un repère discret sur la voie choisie seulement
      if ((t || S.belayDefault) === 'aucun') {
        if (isSel) g.append(sv('circle', { class: 'nobelay', cx: p[0] * S.W, cy: p[1] * S.H, r: bh * 0.84, fill: 'none', stroke: '#fff', 'stroke-opacity': 0.9, 'stroke-width': dots ? 1.4 * k : 1.4 * u, 'stroke-dasharray': dots ? `${2.4 * k} ${2 * k}` : `${2.4 * u} ${2 * u}`, 'pointer-events': 'none' }));
        continue;
      }
      if (dots) { g.append(belayDot(p[0] * S.W, p[1] * S.H, k)); continue; }
      g.append(belaySymbol(t || S.belayDefault, p[0] * S.W - bsz / 2, p[1] * S.H - bsz / 2, bsz));
    }
    // pastille numérotée : carré blanc arrondi, bord de la couleur de la voie, numéro noir (comme le PDF)
    const bp = badgeAt.get(r.id), bx = bp.x, by = bp.y;
    const nfs = 9.5 * pk * bsc * u, nm = titleMetrics(String(r.num), nfs);
    const bwx = [...String(r.num)].length > 2 ? Math.max(bw, nm.w + 1.6 * MM * pk * bsc * u) : bw;
    // trait de rappel vers le pied : sous toutes les pastilles (celles des autres voies comprises)
    if (bp.moved) leaders.push(sv('g', { opacity: g.getAttribute('opacity') },
      sv('line', { x1: bp.x0, y1: bp.y0, x2: bx, y2: by, stroke: '#fff', 'stroke-width': 2.4 * pk * u, 'stroke-linecap': 'round', 'pointer-events': 'none' }),
      sv('line', { x1: bp.x0, y1: bp.y0, x2: bx, y2: by, stroke: col, 'stroke-width': pk * u, 'stroke-linecap': 'round', 'pointer-events': 'none' })));
    // grande voie à plusieurs tranches de couleur : liseré en dégradé, de la longueur la plus facile (bas) à la plus dure (haut)
    const br = closed ? null : badgeRange(r), gid = 'bgrad-' + r.id;
    g.append(sv('g', { class: 'badge', 'data-badge': r.id },
      br ? sv('linearGradient', { id: gid, x1: 0, y1: 1, x2: 0, y2: 0 }, sv('stop', { offset: 0, 'stop-color': br.easy }), sv('stop', { offset: 1, 'stop-color': br.hard })) : null,
      sv('rect', { x: bx - bwx / 2, y: by - bw / 2, width: bwx, height: bw, rx: 1.2 * MM * pk * bsc * u, fill: '#fff', stroke: br ? `url(#${gid})` : col, 'stroke-width': 1.2 * u }),
      sv('text', { x: bx, y: by + nm.cap / 2, fill: r.ext || closed ? col : '#000', 'font-size': nfs }, String(r.num)),
      closed ? closedCross(bx, by, bwx, bw, pk * bsc * u) : null));
    // étiquettes de rappel (line.labels) : même pastille, posée sur le tracé à la fraction donnée ; position prise sur
    // le trait dessiné (suit le glisser sans attendre le serveur), à défaut celle du serveur
    const lp = g.querySelector('path[data-line]');
    (l.labels || []).forEach((f, i) => {
      let c = lay && lay.recalls && lay.recalls[i] ? [lay.recalls[i][0] * S.W, lay.recalls[i][1] * S.H] : null;
      try { const L = lp && lp.getTotalLength(); if (L > 0) { const q = lp.getPointAtLength(L * f); c = [q.x, q.y]; } } catch (e) { /* position du serveur */ }
      if (!c) return;
      g.append(sv('g', { class: 'badge recall', 'data-badge': r.id, 'data-recall': i },
        sv('rect', { x: c[0] - bwx / 2, y: c[1] - bw / 2, width: bwx, height: bw, rx: 1.2 * MM * pk * bsc * u, fill: '#fff', stroke: br ? `url(#${gid})` : col, 'stroke-width': 1.2 * u }),
        sv('text', { x: c[0], y: c[1] + nm.cap / 2, fill: closed ? col : '#000', 'font-size': nfs }, String(r.num)),
        closed ? closedCross(c[0], c[1], bwx, bw, pk * bsc * u) : null));
    });
    // voie concernée par une interdiction : petit sens interdit accolé à la pastille (à droite, ou à gauche près du bord)
    if (warned(r)) {
      const wd = bw * 0.84, gap = 0.5 * MM * pk * u, wr = wd / 2;
      // côté choisi par le serveur (render.Layout, comme le PDF), à défaut à droite (à gauche près du bord)
      const side = (lay && lay.warn_side) || (bx + bwx / 2 + gap + wd > S.W ? 'l' : 'r');
      const wx = side === 'l' ? bx - bwx / 2 - gap - wr : side === 'r' ? bx + bwx / 2 + gap + wr : bx;
      const wy = side === 't' ? by - bw / 2 - gap - wr : side === 'b' ? by + bw / 2 + gap + wr : by;
      g.append(sv('g', { class: 'wmark', 'data-wmark': r.id, 'pointer-events': 'none' },
        sv('circle', { cx: wx, cy: wy, r: wr, fill: WARN_COLOR, stroke: '#fff', 'stroke-width': 0.7 * u }),
        sv('rect', { x: wx - wd * 0.31, y: wy - wd * 0.1, width: wd * 0.62, height: wd * 0.2, rx: wd * 0.04, fill: '#fff' })));
    }
    // cotation écrite sur le tracé : police des titres en gras, couleur de la voie, halo (comme le PDF) ;
    // centrée sur sa hauteur de capitale, comme le gabarit (top-edge: cap-height)
    const gp = plabels.length || r.ext ? null : gradePosOf(r), gs = Math.max(8, Math.min(13 * pk * P.rel, 13)) * u * effScale(photo(), 'grade');
    if (gp) {
      const fs = gs, gt = effGrade(r) || '?';
      tags.push(sv('g', { class: 'gtag', 'data-gtag': r.id, opacity: dim ? 0.4 : 1 },
        ...gradeText(gt, col, closed ? null : fadeOf(gt), { x: gp[0] * S.W, y: gp[1] * S.H + titleMetrics(gt, fs).cap / 2, 'stroke-width': 0.22 * fs, 'font-size': fs })));
    }
    // étiquettes des longueurs placées par le serveur : « L2 » en petit au-dessus de la cotation de la longueur, à la
    // couleur de cette cotation, halo comme une cotation ; « L2 » seul, un peu plus petit, sans cotation (comme le PDF)
    for (const pl of plabels) {
      // position imposée (pitch_pos) : suivie tout de suite pendant le glisser, sans attendre le serveur
      const fp = l.pitch_pos && l.pitch_pos[pl.pitch], at = fp || [pl.x, pl.y];
      const pc = (!closed && pl.grade && grades.get(pl.grade) && grades.get(pl.grade).color) || col, x = at[0] * S.W, y = at[1] * S.H;
      const pa = { class: 'pltag', 'data-pltag': r.id, 'data-pitch': pl.pitch, opacity: dim ? 0.4 : 1 };
      const t = (txt, fs, by) => sv('text', { x, y: by, fill: pc, stroke: haloOf(pc), 'stroke-width': 0.2 * gs, 'stroke-linejoin': 'round', 'paint-order': 'stroke fill', 'font-size': fs }, txt);
      if (!pl.grade) { const fs = gs * 0.8; tags.push(sv('g', pa, t(pl.text, fs, y + titleMetrics(pl.text, fs).cap / 2))); continue; }
      const c1 = titleMetrics(pl.text, gs * 0.7).cap, c2 = titleMetrics(pl.grade, gs).cap, y0 = y - (c1 + 0.12 * gs + c2) / 2;
      tags.push(sv('g', pa, t(pl.text, gs * 0.7, y0 + c1),
        ...gradeText(pl.grade, pc, closed ? null : fadeOf(pl.grade), { x, y: y0 + c1 + 0.12 * gs + c2, 'stroke-width': 0.2 * gs, 'font-size': gs })));
    }
    // étiquettes « L1 », « L2 »… de la voie choisie (thème sans étiquettes de longueurs), à côté du milieu de chaque morceau
    if (pg && !plabels.length) {
      const fs = Math.max(0.014 * S.W * effScale(photo(), 'grade'), 10 * k);
      for (const x of pg) {
        if (!x || x.common) continue;
        tags.push(sv('g', { class: 'ptag' + (x.pid === S.pitchSel ? ' sel' : ''), 'data-ptag': x.pid },
          sv('text', { x: x.mid[0] + fs * 0.9, y: x.mid[1], fill: '#111', stroke: '#fff', 'stroke-width': 0.2 * fs, 'stroke-linejoin': 'round', 'paint-order': 'stroke fill', 'font-size': x.pid === S.pitchSel ? fs * 1.25 : fs, 'font-weight': 700, 'pointer-events': 'none' }, 'L' + x.n)));
      }
    }
    // nom écrit le long du tracé : textPath sur la ligne de base calculée par le serveur (même chemin que le PDF et la page web :
    // écart borné dans les coudes, lissé, bouts prolongés ; geom.OffsetAlongOpts)
    const ng = l.name && lay;
    if (ng && ng.name_path && r.name) {
      const fs = Math.max(6 * u, 0.0175 * S.W * (ng.name_scale || 1)), pid = 'ename-' + r.id;
      tags.push(sv('g', { class: 'ntag', 'data-ntag': r.id, opacity: dim ? 0.4 : 1 },
        sv('path', { id: pid, d: ng.name_path, fill: 'none', stroke: 'none' }),
        sv('text', {
          fill: col, stroke: haloOf(col), 'stroke-width': 0.22 * fs, 'stroke-linejoin': 'round', 'paint-order': 'stroke fill', 'font-size': fs,
        }, sv('textPath', { href: '#' + pid, startOffset: '50%', 'text-anchor': 'middle' }, r.name))));
    }
    if (isSel) {
      l.points.forEach((p, i) => {
        const cx = p[0] * S.W, cy = p[1] * S.H;
        const active = selSet.has(i), hov = i === S.hoverPt, bel = rel.has(i);
        const nt = nodeType(l, i);
        if (COARSE() && !previewing) g.append(sv('circle', { class: 'pt', 'data-pt': i, cx, cy, r: 22 * k, fill: 'transparent', stroke: 'none' })); // cible large pour le doigt
        if (previewing) { // aperçu en cours : l'ancien tracé garde de petits points atténués, non saisissables
          g.append(sv('circle', { cx, cy, r: 3.4 * k, fill: '#fff', 'fill-opacity': 0.75, stroke: '#111', 'stroke-opacity': 0.55, 'stroke-width': k, 'pointer-events': 'none' }));
          return;
        }
        // nœud partagé avec une autre voie : anneau en pointillé sous le marqueur
        if (others && others.has(ptKey(p))) g.append(sv('circle', { cx, cy, r: 12.5 * k, fill: 'none', stroke: '#fff', 'stroke-width': 1.8 * k, 'stroke-dasharray': `${3 * k} ${2.5 * k}`, 'stroke-opacity': 0.95, 'pointer-events': 'none' }),
          sv('circle', { cx, cy, r: 12.5 * k, fill: 'none', stroke: '#111', 'stroke-width': 0.8 * k, 'stroke-dasharray': `${3 * k} ${2.5 * k}`, 'stroke-opacity': 0.55, 'pointer-events': 'none' }));
        if (bel) {
          // relais : la poignée entoure le symbole (anneau de la voie quand le point est actif ou survolé) ;
          // un nœud non auto y ajoute une petite marque de type, en haut à droite du symbole
          g.append(sv('circle', { class: 'pt', 'data-pt': i, cx, cy, r: bh + 3 * k, fill: 'transparent', stroke: active ? col : hov ? '#fff' : 'none', 'stroke-width': 2.5 * k }));
          if (nt !== 'auto') g.append(...nodeShape(nt, cx + bh, cy - bh, 4.5 * k, { fill: '#fff', stroke: '#111', 'stroke-width': 1.6 * k, 'pointer-events': 'none' }, active ? col : '#111'));
          return;
        }
        const rr = (active || hov ? 8 : 6) * k;
        g.append(...nodeShape(nt, cx, cy, rr, { class: 'pt', 'data-pt': i, fill: active ? col : '#fff', stroke: active ? '#fff' : col, 'stroke-width': 2.5 * k }, active ? '#fff' : col));
      });
      // points des autres départs : glisser = déplacer, clic droit = retirer (le départ part avec son dernier point)
      if (!previewing) (l.starts || []).forEach((st, sk) => st.points.forEach((p, j) => {
        const cx = p[0] * S.W, cy = p[1] * S.H;
        if (COARSE()) g.append(sv('circle', { class: 'spt', 'data-spt': sk + ':' + j, cx, cy, r: 22 * k, fill: 'transparent', stroke: 'none' }));
        g.append(sv('circle', { class: 'spt', 'data-spt': sk + ':' + j, cx, cy, r: 5.5 * k, fill: '#fff', stroke: col, 'stroke-width': 2.5 * k }));
      }));
      // poignées du nœud sélectionné : couche tout au-dessus (même des cotations), prise prioritaire, taille constante à l'écran
      if (!previewing && l.points.length >= 2 && S.selPt != null && l.points[S.selPt]) top.push(...handleMarks(r, S.selPt, k));
      if (previewing) top.push(...previewMarks(tool, col, w, k));
      // outil Tracer : trait provisoire du dernier point jusqu'au pointeur (ou au nœud visé par l'aimant) ;
      // près du tracé existant, un anneau annonce qu'un clic y insérera un point
      if (S.mode === 'draw' && !previewing && l.points.length >= 1 && S.ptr && !S.dragHandle) {
        if (S.insHover) {
          const x = S.insHover[0] * S.W, y = S.insHover[1] * S.H;
          top.push(sv('circle', { cx: x, cy: y, r: 9 * k, fill: 'none', stroke: '#fff', 'stroke-width': 4 * k, 'pointer-events': 'none' }),
            sv('circle', { cx: x, cy: y, r: 9 * k, fill: 'none', stroke: col, 'stroke-width': 2 * k, 'pointer-events': 'none' }));
        } else if (S.ptr[0] >= 0 && S.ptr[0] <= 1 && S.ptr[1] >= 0 && S.ptr[1] <= 1) {
          const lockedFoot = l.points.length >= 2 && drawEnd(l, S.ptr) === 'foot' && footLocked(r); // refusé : trait rouge
          const end = l.points.length >= 2 && drawEnd(l, S.ptr) === 'foot' ? 'foot' : 'top';
          const lp2 = l.points[end === 'foot' ? 0 : l.points.length - 1], tg = S.magnet ? S.magnet.pos : S.ptr;
          // class prov, data-key : provMove (survol) ne déplace que ces deux traits tant que rien d'autre ne change
          const a = { x1: lp2[0] * S.W, y1: lp2[1] * S.H, x2: tg[0] * S.W, y2: tg[1] * S.H, 'stroke-linecap': 'round', 'pointer-events': 'none',
            class: 'prov', 'data-key': provKey(r, end) };
          top.push(sv('line', { ...a, stroke: '#fff', 'stroke-width': (w + 3) * k, 'stroke-opacity': 0.8 }),
            sv('line', { ...a, stroke: lockedFoot ? WARN_COLOR : col, 'stroke-width': w * k, 'stroke-dasharray': `${7 * k} ${6 * k}` }));
        }
      }
    }
    out.push(g);
    if (mkey) routeMemo.set(r.id, { common, key: mkey, g, leaders: leaders.slice(leaders0), tags: tags.slice(tags0) });
    else routeMemo.delete(r.id);
  }
  // tronçon commun avec une voie d'une autre couleur (départ ou arrivée commune) : la voie y repasse en tirets
  // de sa couleur, alternés avec ceux de la référence, au-dessus de tous les tracés (comme le PDF et la page web)
  const colOf = x => (x.status === 'closed' && !x.ext) ? CLOSED_COLOR : x.color || unknownBand().color;
  for (const r of routes) {
    const l = r.line;
    if (r.ext || !l || l.points.length < 2 || !(l.from || l.join)) continue;
    const col = colOf(r), fj = l.from && fromAt(r), ja = l.join && joinAt(r);
    const parts = [fj && colOf(fj.ref) !== col && commonSegs(r, fj.idx), ja && colOf(ja.ref) !== col && tailSegs(ja.ref, ja.idx)];
    const lwr = lw * effLineStyle(r, photo()).w, dim = sel != null && r.id !== sel;
    for (const cs of parts) {
      if (!cs || !cs.length) continue;
      out.push(sv('path', { class: 'sharedline', d: segsD(cs), fill: 'none', stroke: col, 'stroke-width': lwr, 'stroke-linecap': 'butt', 'stroke-linejoin': 'round',
        'stroke-dasharray': `${lwr * 3} ${lwr * 3}`, opacity: dim ? 0.4 : 1, 'pointer-events': 'none' }));
    }
  }
  for (const id of routeMemo.keys()) if (!seen.has(id)) routeMemo.delete(id);
  if (S.magnet) top.push(...magnetMarks(S.magnet, k));
  if (S.startDraw) top.push(...startDrawMarks(k));
  const annots = annotsLayer(k);
  if (S.mode === 'annot') { el.ov.replaceChildren(...leaders, ...out, ...tags, ...(annots ? [annots] : []), ...calibMarkers(k)); return; }
  if (S.mode === 'schema') { el.ov.replaceChildren(sv('g', { class: 'schroutes' }, ...(annots ? [annots] : []), ...leaders, ...out, ...tags), schemaLayer(k)); return; }
  refreshChoiceThumb();
  const cf = choiceFrameSvg(k); // cadre du zoom de la fiche (voie choisie sélectionnée)
  setKids(el.ov, [...(annots ? [annots] : []), ...ghosts, ...(cf ? [cf] : []), ...leaders, ...out, ...tags, ...top, ...calibMarkers(k)]);
}

// Met kids dans parent, dans l'ordre, en laissant en place les éléments déjà au bon endroit (rendus gardés par
// routeMemo, calque des annotations) : retirer puis remettre des milliers d'éléments obligerait le navigateur à
// recalculer leur style et leur mise en page à chaque image.
function setKids(parent, kids) {
  let cur = parent.firstChild;
  for (const k of kids) {
    if (k === cur) { cur = cur.nextSibling; continue; }
    parent.insertBefore(k, cur);
  }
  while (cur) { const n = cur.nextSibling; cur.remove(); cur = n; }
}


// aperçu d'un outil (Simplifier, Départ commun) : nouveau tracé plein par-dessus l'ancien atténué, et ses points
function previewMarks(tool, col, w, k) {
  const pv = tool.preview, out = [];
  if (!pv || !pv.segs || !pv.segs.length) return out;
  const d = segsD(pv.segs);
  out.push(sv('path', { d, fill: 'none', stroke: '#fff', 'stroke-width': (w + 3) * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'pointer-events': 'none' }),
    sv('path', { d, fill: 'none', stroke: col, 'stroke-width': w * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'pointer-events': 'none' }));
  pv.points.forEach((p, i) => {
    const nd = (pv.nodes || []).find(x => x.at === i);
    out.push(...nodeShape(nd ? nd.type : 'auto', p[0] * S.W, p[1] * S.H, 6.5 * k, { fill: '#fff', stroke: col, 'stroke-width': 2.6 * k, 'pointer-events': 'none' }, col));
  });
  if (pv.joint != null && pv.points[pv.joint]) {
    const p = pv.points[pv.joint];
    out.push(sv('circle', { cx: p[0] * S.W, cy: p[1] * S.H, r: 13 * k, fill: 'none', stroke: '#fff', 'stroke-width': 3.4 * k, 'pointer-events': 'none' }),
      sv('circle', { cx: p[0] * S.W, cy: p[1] * S.H, r: 13 * k, fill: 'none', stroke: '#e8590c', 'stroke-width': 2 * k, 'pointer-events': 'none' }));
  }
  return out;
}

// aimant : anneau sur le nœud visé et numéro de la ou des voies qui le portent
function magnetMarks(m, k) {
  const x = m.pos[0] * S.W, y = m.pos[1] * S.H, label = (m.nums.length > 1 ? tr('voies {0}', m.nums.join(', ')) : tr('voie {0}', m.nums.join(', ')));
  return [
    sv('circle', { cx: x, cy: y, r: 11 * k, fill: 'none', stroke: '#111', 'stroke-width': 5 * k, 'stroke-opacity': 0.7, 'pointer-events': 'none' }),
    sv('circle', { cx: x, cy: y, r: 11 * k, fill: 'none', stroke: '#ffd43b', 'stroke-width': 3 * k, 'pointer-events': 'none' }),
    sv('text', { class: 'magnetlabel', x: x + 16 * k, y: y - 16 * k, fill: '#fff', stroke: '#111', 'stroke-width': 3.4 * k, 'stroke-linejoin': 'round', 'paint-order': 'stroke', 'font-size': 13 * k, 'text-anchor': 'start', 'pointer-events': 'none' }, label),
  ];
}


// ----- nœuds partagés entre voies de la même photo, aimant -----
const ptKey = p => p[0] + ',' + p[1]; // positions à 4 décimales : l'égalité de texte est l'égalité des nœuds

// nœuds des autres voies de la photo : position -> [{ r, j }]
function otherPoints(selId) {
  const m = new Map();
  for (const r2 of S.routes) {
    if (r2.id === selId || !r2.line || r2.line.photo !== S.photoId) continue;
    r2.line.points.forEach((q, j) => { const key = ptKey(q), a = m.get(key); if (a) a.push({ r: r2, j }); else m.set(key, [{ r: r2, j }]); });
  }
  return m;
}

// indication « partagé avec … » et bouton « Déplacer ensemble » : visibles si un nœud sélectionné est confondu avec un nœud d'une autre voie
function syncShared(pts) {
  const r = selRoute(), l = r && r.line, nums = [];
  if (l && l.photo === S.photoId && S.selPts.length && photo() && !S.hideLines && !S.tool) {
    const others = pts || otherPoints(r.id), seen = new Set();
    for (const i of S.selPts) for (const o of others.get(ptKey(l.points[i] || [])) || []) if (!seen.has(o.r.id)) { seen.add(o.r.id); nums.push(o.r.num); }
  }
  el.sharedGrp.hidden = !nums.length;
  if (!nums.length) return;
  const txt = (S.selPts.length > 1 ? tr('Partagés avec ') : tr('Partagé avec ')) + nums.join(', ');
  el.sharedTxt.textContent = txt; el.sharedTxt.title = txt;
  el.togetherBtn.setAttribute('aria-pressed', String(S.moveTogether));
  el.togetherBtn.title = txt + '. ' + el.togetherBtn.title.slice(el.togetherBtn.title.indexOf(tr('Déplacer ensemble')));
}

function toggleTogether() { S.moveTogether = !S.moveTogether; syncShared(); toast(S.moveTogether ? tr('Déplacer ensemble : actif') : tr('Déplacer ensemble : cette voie seulement')); }

function toggleMagnet() {
  S.magnetOn = !S.magnetOn; S.magnet = null;
  try { localStorage.setItem('topo.edit.magnet', S.magnetOn ? '1' : '0'); } catch (e) { /* ignoré */ }
  renderSvg(); toast(S.magnetOn ? tr('Aimant actif') : tr('Aimant désactivé'));
}

const MAGNET_PX = 10; // portée de l'aimant, en pixels d'écran

const magnetActive = () => S.magnetOn && !S.noMagnet;

// nœud d'une AUTRE voie de la photo le plus proche de pos (normalisé) à moins de MAGNET_PX pixels d'écran :
// { pos, nums (voies portant un nœud à cette position), key } ou null. skip : Set de « idVoie:indice » à ignorer.
// cotation écrite sur la photo ; à cheval sur deux niveaux, chaque moitié à sa couleur : d'abord les deux liserés, puis
// les deux textes, pour qu'un liseré ne morde pas sur la lettre voisine
function gradeText(txt, col, to, attrs) {
  const i = txt.indexOf('/') + 1;
  if (!to || !i) return [sv('text', { ...attrs, fill: col, stroke: haloOf(col), 'stroke-linejoin': 'round', 'paint-order': 'stroke fill' }, txt)];
  const two = f => sv('text', { ...attrs, 'stroke-linejoin': 'round' }, sv('tspan', f(col), txt.slice(0, i)), sv('tspan', f(to), txt.slice(i)));
  return [two(c => ({ fill: haloOf(c), stroke: haloOf(c) })), two(c => ({ fill: c, stroke: 'none' }))];
}

// cotation à cheval sur deux niveaux (« 8c+/9a ») : couleur du niveau du dessus, null sinon
const fadeOf = g => (g && (grades.get(g) || {}).fade) || null;

// fond d'une pastille pleine (listes, fiche) : la couleur du niveau ; à cheval sur deux niveaux, dégradé d'une couleur à
// l'autre, qui ne commence qu'après le numéro pour qu'il reste lisible
const twoTone = (color, grade, a, b) => { const to = fadeOf(grade); return to ? `linear-gradient(to right, ${color} ${a}%, ${to} ${b}%)` : color; };
const routeBg = r => twoTone(r.color || unknownBand().color, effGrade(r), 50, 100);
const badgeBg = (color, grade) => twoTone(color || unknownBand().color, grade, 25, 75);

// dégradé d'un tracé de chemin d : sa couleur au pied, `to` au sommet, le long d'un seul axe de la photo (même règle
// que render.Fade) ; un quart du tracé garde sa couleur franche à chaque bout
function fadeGrad(id, d, col, to) {
  const n = (d.match(/-?\d*\.?\d+(?:e[-+]?\d+)?/gi) || []).map(Number);
  const [x0, y0] = n, [x1, y1] = n.slice(-2), hor = Math.abs(x1 - x0) > Math.abs(y1 - y0);
  const a = hor ? x0 : y0, b = hor ? x1 : y1, p = a + (b - a) * 0.25, q = b - (b - a) * 0.25;
  return sv('linearGradient', { id, class: 'fade', gradientUnits: 'userSpaceOnUse', x1: hor ? p : 0, y1: hor ? 0 : p, x2: hor ? q : 0, y2: hor ? 0 : q },
    sv('stop', { offset: 0, 'stop-color': col }), sv('stop', { offset: 1, 'stop-color': to }));
}

// couleurs de la longueur la plus facile et de la plus dure d'une grande voie, si elles sont de tranches différentes
// (null sinon) : liseré de sa pastille en dégradé (même règle que render.BadgeRange)
function badgeRange(r) {
  const ps = (r.pitches || []).length >= 2 ? r.pitches.filter(p => p.grade && p.color && p.band && !isNaN(+p.band)) : [];
  if (!ps.length) { const to = (r.pitches || []).length < 2 && fadeOf(effGrade(r)); return to ? { easy: r.color, hard: to } : null; }
  let lo = ps[0], hi = ps[0];
  for (const p of ps) {
    if (+p.band < +lo.band) lo = p;
    if (+p.band > +hi.band) hi = p;
    const f = grades.get(p.grade);
    if (f && f.fade && +f.fade_band > +hi.band) hi = { band: f.fade_band, color: f.fade };
  }
  return lo.band === hi.band ? null : { easy: lo.color, hard: hi.color };
}

function magnetFind(pos, skip) {
  const r = selRoute(); if (!r) return null;
  let best = null, bd = MAGNET_PX / S.view.s;
  for (const r2 of S.routes) {
    if (r2.id === r.id || !r2.line || r2.line.photo !== S.photoId) continue;
    r2.line.points.forEach((q, j) => {
      if (skip && skip.has(r2.id + ':' + j)) return;
      const d = Math.hypot((q[0] - pos[0]) * S.W, (q[1] - pos[1]) * S.H);
      if (d <= bd) { bd = d; best = q; }
    });
  }
  if (!best) return null;
  const nums = [];
  for (const o of otherPoints(r.id).get(ptKey(best)) || []) if (!nums.includes(o.r.num) && !(skip && skip.has(o.r.id + ':' + o.j))) nums.push(o.r.num);
  return { pos: best.slice(), nums, key: ptKey(best) };
}


// ----- liste & formulaire -----
// voie concernée par une interdiction : la sienne, celle du secteur ou celle du site
// sens interdit : seulement la voie qui porte sa propre interdiction ; celle du secteur ou du site a son bandeau
function warned(r) { return !!(r.warning || '').trim(); }
