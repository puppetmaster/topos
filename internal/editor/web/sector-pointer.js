'use strict';
/* Éditeur de secteur : pointeur (souris, tactile), glisser des nœuds et clavier.
   Fragment de la fermeture historique d'editorPage : ces déclarations sont de portée globale (partagées par les
   scripts de l'éditeur, voir DESIGN.md) ; les instructions s'exécutent dans initPointer(), appelée par editorPage()
   dans l'ordre des fichiers. */

// Écran tactile : un doigt = comme la souris (toucher = sélectionner ou poser un point, glisser un point, glisser le fond =
// déplacer la vue) ; deux doigts = pincer pour zoomer ET déplacer la vue. Le geste à deux doigts n'écrit jamais rien.
let lastTouch = false;

const coarseMQ = matchMedia('(pointer: coarse)');
const COARSE = () => lastTouch || coarseMQ.matches;

const tpts = new Map();

let gest = null;

const stageXY = (x, y) => { const r = el.stage.getBoundingClientRect(); return [x - r.left, y - r.top]; };

const gestState = () => { const [a, b] = [...tpts.values()]; const [ax, ay] = stageXY(a.x, a.y), [bx, by] = stageXY(b.x, b.y); return { d: Math.max(1, Math.hypot(ax - bx, ay - by)), cx: (ax + bx) / 2, cy: (ay + by) / 2 }; };

const endTouch = ev => {
  if (ev.pointerType !== 'touch' || !tpts.has(ev.pointerId)) return;
  const wasGesture = !!gest;
  tpts.delete(ev.pointerId);
  if (wasGesture) { if (tpts.size < 2) gest = null; down = null; el.stage.classList.remove('panning'); ev.stopImmediatePropagation(); }
};

const panning = () => S.space;

// ----- stylet -----
// Dès qu'un stylet touche la photo (S.pen), il édite et les doigts ne font plus que naviguer : un doigt déplace la vue,
// deux zooment ; la paume posée sur l'écran n'ajoute ni ne déplace jamais de point. Tant que le stylet touche l'écran
// ou le survole (moins d'une demi-seconde), les contacts de la paume sont ignorés tout à fait. Le bouton « Doigts » de la
// barre du bas rend l'édition au doigt (S.fingerEdit). Gomme du stylet : retire le nœud touché ; bouton latéral :
// comme le clic droit (retire le nœud visé). Un appui long du stylet ou du doigt ne retire rien.
let penId = null, penSeen = -1e9, lastDown = { type: 'mouse', button: 0 };
const penNear = () => penId != null || performance.now() - penSeen < 500;
const fingerPans = ev => ev.pointerType === 'touch' && S.pen && !S.fingerEdit;

function setPen(on) {
  S.pen = on;
  el.penBtn.hidden = !on;
  el.penBtn.setAttribute('aria-pressed', String(!!S.fingerEdit));
  el.penBtn.lastChild.textContent = S.fingerEdit ? tr('Doigts : édition') : tr('Doigts : vue');
  el.penBtn.title = S.fingerEdit ? tr('Les doigts éditent aussi la photo (toucher : revenir aux doigts qui ne font que déplacer et zoomer)')
    : tr('Stylet : il édite, les doigts déplacent et zooment seulement (toucher : éditer aussi au doigt)');
}

// filtre posé avant tous les autres écouteurs de la photo (phase de capture)
function penFilter(ev) {
  if (ev.pointerType === 'pen') {
    penSeen = performance.now();
    if (ev.type === 'pointerdown') {
      penId = ev.pointerId; lastDown = { type: 'pen', button: ev.button };
      if (!S.pen) { setPen(true); toast(tr('Stylet : il édite la photo, les doigts la déplacent et la zooment')); }
      if (ev.button === 5 || (ev.buttons & 32)) { // gomme
        ev.stopImmediatePropagation(); ev.preventDefault();
        const pt = ev.target.closest && ev.target.closest('[data-pt]');
        if (pt && S.mode !== 'annot') deletePoint(+pt.dataset.pt);
      }
    } else if ((ev.type === 'pointerup' || ev.type === 'pointercancel') && ev.pointerId === penId) penId = null;
    return;
  }
  if (ev.type === 'pointerdown') lastDown = { type: ev.pointerType, button: ev.button };
  if (ev.pointerType !== 'touch' || !S.pen || !penNear()) return;
  // paume : ignorée ; un doigt déjà posé qui se lève est seulement oublié (jamais traité comme la fin d'un geste du stylet)
  if (ev.type === 'pointerup' || ev.type === 'pointercancel') { tpts.delete(ev.pointerId); if (tpts.size < 2) gest = null; }
  ev.stopImmediatePropagation(); ev.preventDefault();
}

// voie sélectionnée dont les nœuds sont sélectionnables (visibles, sur la photo affichée)
function selectableRoute() {
  const r = selRoute();
  return r && r.line && r.line.photo === S.photoId && r.line.points.length && !S.hideLines && !S.align && !S.calib ? r : null;
}

// ----- glisser des nœuds -----
// Un nœud sélectionné entraîne tous les nœuds sélectionnés (bornés ensemble dans la photo, sans déformer le groupe). Les
// nœuds confondus des autres voies de la photo suivent (« Déplacer ensemble », sauf Alt). Un seul nœud déplacé : aimant.
function startPtDrag(d, ev) {
  const r = selRoute(); if (!r || !r.line) return null;
  const l = r.line;
  const idxs = S.selPts.includes(d.idx) ? S.selPts.slice() : [d.idx];
  const orig = idxs.map(i => l.points[i].slice());
  const solo = d.ev.altKey || ev.altKey; // Alt : cette voie seulement
  const partners = [];
  if (S.moveTogether && !solo) {
    const others = otherPoints(r.id);
    idxs.forEach((i, kk) => { for (const o of others.get(ptKey(l.points[i])) || []) partners.push({ line: o.r.line, j: o.j, kk, id: o.r.id }); });
  }
  return { r, l, idxs, orig, partners, skip: new Set(partners.map(p => p.id + ':' + p.j)), p0: toNorm(d.ev) };
}

// Pendant un glisser, l'état de la page (enregistrement, aperçu) relit tout le secteur : cinq fois par seconde suffisent,
// et une dernière fois au relâchement (endPointer).
let statusT = 0;
function dragStatus() { if (!statusT) statusT = setTimeout(() => { statusT = 0; updateStatus(); }, 200); }
function endDragStatus() { if (statusT) { clearTimeout(statusT); statusT = 0; updateStatus(); } }

function dragPoints(g, ev) {
  if (!g || !g.l || g.r !== selRoute() || g.r.line !== g.l) return;
  const [x, y] = toNorm(ev);
  let dx, dy;
  if (g.idxs.length === 1) {
    // un seul nœud : posé sous le pointeur, borné à la photo, accroché par l'aimant
    let t = [clamp01(x), clamp01(y)];
    S.magnet = null;
    if (magnetActive()) { const m = magnetFind(t, g.skip); if (m) { t = m.pos; S.magnet = m; } }
    dx = t[0] - g.orig[0][0]; dy = t[1] - g.orig[0][1];
  } else {
    // groupe : même décalage pour tous, borné pour que tous restent dans la photo
    const xs = g.orig.map(p => p[0]), ys = g.orig.map(p => p[1]);
    dx = Math.max(-Math.min(...xs), Math.min(1 - Math.max(...xs), x - g.p0[0]));
    dy = Math.max(-Math.min(...ys), Math.min(1 - Math.max(...ys), y - g.p0[1]));
  }
  dx = r4(dx); dy = r4(dy);
  const at = kk => [r4(g.orig[kk][0] + dx), r4(g.orig[kk][1] + dy)];
  g.idxs.forEach((i, kk) => { g.l.points[i] = at(kk); });
  for (const p of g.partners) if (p.line && p.line.points[p.j]) p.line.points[p.j] = at(p.kk);
  scheduleSvg(); dragStatus();
}

// rectangle de sélection (Ctrl + glisser sur le fond) : tracé dans la zone de la photo, sélectionne au relâchement
function drawSelRect(d, ev) {
  const sr = el.stage.getBoundingClientRect();
  const x0 = Math.min(d.x, ev.clientX) - sr.left, y0 = Math.min(d.y, ev.clientY) - sr.top;
  Object.assign(el.selRect.style, { left: x0 + 'px', top: y0 + 'px', width: Math.abs(ev.clientX - d.x) + 'px', height: Math.abs(ev.clientY - d.y) + 'px' });
  el.selRect.hidden = false;
}

function endSelRect(d, ev) {
  el.selRect.hidden = true;
  const r = selectableRoute(); if (!r) return;
  const wr = el.world.getBoundingClientRect();
  const nx = cx => (cx - wr.left) / wr.width, ny = cy => (cy - wr.top) / wr.height;
  const x0 = Math.min(nx(d.x), nx(ev.clientX)), x1 = Math.max(nx(d.x), nx(ev.clientX)), y0 = Math.min(ny(d.y), ny(ev.clientY)), y1 = Math.max(ny(d.y), ny(ev.clientY));
  const inside = r.line.points.map((p, i) => (p[0] >= x0 && p[0] <= x1 && p[1] >= y0 && p[1] <= y1 ? i : -1)).filter(i => i >= 0);
  setSelPts(d.add ? [...S.selPts, ...inside] : inside);
  renderSvg(); updateHint();
}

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
  endDragStatus();
  if (S.mode === 'schema' && !down) { if (SCH.stroke || schShared()) schemaUp(); return; }
  if (S.mode === 'annot' && AN && AN.up()) { down = null; return; }
  el.stage.classList.remove('panning');
  const d = down; down = null;
  if (!d) return;
  if (d.block) return;
  if (d.type === 'noop') return;
  // autre départ en cours (« + Autre départ ») : un clic pose un point, ou rejoint la voie sur un de ses points
  if (S.startDraw && !d.moved && d.type !== 'handle') {
    if (d.type === 'pt' && d.idx >= 1) joinStart(d.idx); else startClick(d.ev);
    return;
  }
  if (d.type === 'rect') {
    if (d.moved) { endSelRect(d, ev); return; }
    // Ctrl + clic sans glisser : sur le tracé d'une autre voie, la sélectionne ; ailleurs, vide la sélection de nœuds
    const t0 = d.target.closest ? d.target : d.target.parentNode, hit0 = t0.closest('[data-route]');
    if (hit0 && +hit0.dataset.route !== S.sel) { selectRoute(+hit0.dataset.route); return; }
    if (hit0 && +hit0.dataset.route === S.sel) pickPitchAt(d); // grande voie : le morceau cliqué sélectionne sa longueur
    if (!S.multi) setSelPts([]); // Multi : un toucher à côté d'un nœud ne défait pas la sélection en cours
    S.magnet = null; renderSvg(); updateHint();
    return;
  }
  if (d.type === 'pt') {
    if (!d.moved && d.reduce) setSelPts([d.idx]);
    // premier point glissé (aimant) sur un point d'une autre voie : la voie en part (départ commun, variante)
    const rr = selRoute();
    if (d.moved && d.idx === 0 && S.magnet && rr && rr.line && !rr.line.from) autoFrom(rr, S.magnet.key);
    else if (d.moved && S.magnet && rr && rr.line && !rr.line.join && d.idx === rr.line.points.length - 1 && autoJoin(rr, S.magnet.key)) { /* dernier point sur une autre voie : la variante la rejoint */ }
    else if (d.moved && d.idx > 0 && S.magnet && rr) adoptFrom(rr, d.idx, S.magnet.key); // ou un point de la voie d'origine amené sur le pied d'une variante
    S.magnet = null; renderSvg(); updateHint();
    // outil Tracer : cliquer le dernier point (le second clic d'un double-clic) termine le tracé
    const r = selRoute();
    if (!d.moved && S.mode === 'draw' && r && r.line && r.line.points.length >= 2 && d.idx === r.line.points.length - 1) finishDraw();
    return;
  }
  if (d.type === 'handle') { S.dragHandle = false; renderSvg(); updateHint(); return; }
  if (d.type === 'spt') { renderSvg(); return; }
  if (d.type === 'badge' || d.type === 'gtag' || d.type === 'pltag' || d.type === 'ntag') {
    if (!d.moved) selectRoute(d.id); else { renderForm(); renderSvg(); }
    return;
  }
  if (d.type === 'align') return;
  if (d.type === 'calib') { if (!d.moved) calibClick(d.ev); return; }
  if (d.type === 'belay-pt') { if (!d.moved) belayClick(d.idx); return; }
  if (d.type === 'pick') { if (!d.moved) selectRoute(d.id); return; }
  if (d.type === 'free') { // stylet, outil Tracer : trait à main levée ; un simple toucher pose un point, comme un clic
    if (d.moved) { freeFinish(d); return; }
    freeCancel(); d.type = 'bg';
    if (d.end) { finishDraw(); return; } // toucher le bout du tracé : terminé
  }
  if (d.type === 'pan' || d.moved) return;
  // clic sur le fond ou sur un tracé
  const t = d.target.closest ? d.target : d.target.parentNode;
  const hit = t.closest('[data-route]'), hitId = hit ? +hit.dataset.route : null;
  if (S.hideLines && S.mode !== 'select') return toast(tr('Tracés masqués (H) : appuyez sur H pour les afficher'), 'warn');
  switch (S.mode) {
    case 'draw': {
      if (S.hideLines) return toast(tr('Tracés masqués (H) : appuyez sur H pour les afficher'), 'warn');
      addPoint(d.ev, false, true).then(res => { if (res === 'dbl') finishDraw(); });
      return;
    }
    case 'belay': {
      if (S.sel == null || (hitId != null && hitId !== S.sel)) { if (hitId != null) selectRoute(hitId); return; }
      const r = selRoute();
      if (hitId == null || !r || !r.line || r.line.points.length < 2) return;
      const [x, y] = toNorm(d.ev);
      segsOf(r).then(segs => {
        if (!segs || selRoute() !== r) return;
        const h2 = nearestOnCurve(segs, x * S.W, y * S.H);
        if (!h2 || h2.dist * S.view.s > SNAP_PX) return;
        insertOnCurve(r, segs, h2);
        const at = S.selPt;
        if (at != null && at < r.line.points.length - 1) { r.line.belays = [...r.line.belays, { at, type: S.belayPick }].sort((a, b) => a.at - b.at); }
        renderSvg(); renderForm(); updateStatus(); toast(tr('Point relais posé'));
      });
      return;
    }
    default: {
      // outil Sélection : jamais d'ajout de point par un simple clic
      if (hitId != null) { if (hitId !== S.sel) selectRoute(hitId); else if (d.shift) shiftInsert(d); else pickPitchAt(d); return; }
      if (d.shift && S.sel != null) { shiftInsert(d); return; }
      if (S.selPts.length) { setSelPts([]); S.magnet = null; renderSvg(); updateHint(); return; }
      if (S.sel != null) { deselect(); return; }
      const an = t.closest('[data-an]');
      if (an) editAnnot(+an.dataset.an);
    }
  }
};

// Maj+clic (outil Sélection) : insère un point sur la voie choisie
function shiftInsert(d) {
  if (S.hideLines) return toast(tr('Tracés masqués (H) : appuyez sur H pour les afficher'), 'warn');
  if (S.sel == null) return;
  addPoint(d.ev, true, false);
}


// ----- clavier -----
function setBuf(b) {
  S.buf = b;
  clearTimeout(S.bufTimer);
  el.bufbox.hidden = !b;
  el.bufbox.textContent = '→ ' + b;
  if (b) S.bufTimer = setTimeout(() => setBuf(''), 3000);
}

const endCompare = () => { if (S.refCompare) { S.refCompare = false; applyRef(); } };

// M maintenu : sans aimant (Ctrl est pris par la sélection multiple, Alt par « cette voie seulement », Maj par l'insertion)
function setNoMagnet(v) { if (S.noMagnet === v) return; S.noMagnet = v; if (v && S.magnet) { S.magnet = null; renderSvg(); } }


// ----- images de référence (calques de calage) -----
const CALIB_STEPS = [
  tr('Calage 2 points (1/4) : cliquez le point A sur la RÉFÉRENCE'),
  tr('Calage 2 points (2/4) : cliquez le MÊME point A sur la PHOTO'),
  tr('Calage 2 points (3/4) : cliquez le point B sur la RÉFÉRENCE'),
  tr('Calage 2 points (4/4) : cliquez le MÊME point B sur la PHOTO'),
];

function initPointer() {
  // aperçu du tracé à main levée : au-dessus des tracés, dans le même repère que la photo
  el.free = document.createElementNS(SVGNS, 'svg'); el.free.id = 'free'; el.free.setAttribute('aria-hidden', 'true'); el.free.setAttribute('hidden', '');
  el.world.append(el.free);
  for (const t of ['pointerdown', 'pointermove', 'pointerup', 'pointercancel']) el.stage.addEventListener(t, penFilter, true);
  el.stage.addEventListener('pointerdown', ev => {
    lastTouch = ev.pointerType === 'touch' || ev.pointerType === 'pen';
    if (ev.pointerType !== 'touch') return;
    tpts.set(ev.pointerId, { x: ev.clientX, y: ev.clientY });
    if (tpts.size === 1) return;
    fieldPinch();
    // un point ou une étiquette déjà en cours de déplacement garde la main (le 2e doigt est ignoré)
    if (down && down.moved && down.type !== 'pan' && down.type !== 'bg') { ev.stopImmediatePropagation(); return; }
    schemaCancel(); // un second doigt : on zoome, le trait commencé ne compte pas
    if (down) { if (down.type === 'free') freeCancel(); el.stage.classList.remove('panning'); down = null; }
    try { el.stage.setPointerCapture(ev.pointerId); } catch (e) { /* ignoré */ }
    if (tpts.size === 2) { gest = { ...gestState(), v0: { ...S.view } }; }
    ev.stopImmediatePropagation(); ev.preventDefault();
  }, true);
  el.stage.addEventListener('pointermove', ev => {
    if (ev.pointerType !== 'touch' || !tpts.has(ev.pointerId)) return;
    tpts.set(ev.pointerId, { x: ev.clientX, y: ev.clientY });
    if (!gest || tpts.size < 2) return;
    const n = gestState(), v = S.view, k0 = gest.v0;
    const ns = Math.max(Z_MIN, Math.min(Z_MAX, k0.s * n.d / gest.d)), f = ns / k0.s;
    v.s = ns; v.tx = n.cx - (gest.cx - k0.tx) * f; v.ty = n.cy - (gest.cy - k0.ty) * f;
    applyView(); scheduleZoomSvg();
    ev.stopImmediatePropagation(); ev.preventDefault();
  }, true);
  el.stage.addEventListener('pointerup', endTouch, true);
  el.stage.addEventListener('pointercancel', endTouch, true);
  el.stage.addEventListener('contextmenu', ev => {
    ev.preventDefault();
    if (S.align || S.calib || S.tool) return;
    if (ev.ctrlKey && ev.button === 0) return; // Ctrl + clic (macOS) : sélection multiple, pas un clic droit
    if (lastDown.type === 'touch' || (lastDown.type === 'pen' && lastDown.button !== 2)) return; // appui long : ne retire rien (bouton latéral du stylet : si)
    const spt = ev.target.closest && ev.target.closest('[data-spt]');
    if (spt) { const [sk, sj] = spt.dataset.spt.split(':').map(Number); removeStartPoint(sk, sj); return; }
    const pt = ev.target.closest && ev.target.closest('[data-pt]');
    if (pt) deletePoint(+pt.dataset.pt);
  });
  el.stage.addEventListener('pointerdown', ev => {
    if (!photo()) return;
    if (ev.button === 2) return;
    el.stage.setPointerCapture(ev.pointerId);
    // alt : Alt (ou Ctrl / Cmd) change de voie quand on clique sur un tracé ; Ctrl / Cmd sert en plus à la sélection multiple
    down = { x: ev.clientX, y: ev.clientY, moved: false, target: ev.target, shift: ev.shiftKey, alt: ev.altKey || ev.ctrlKey || ev.metaKey, ctrl: ev.ctrlKey || ev.metaKey || !!S.multi, type: 'bg', ev }; // Multi : Ctrl sans clavier
    if (ev.button === 1 || (ev.button === 0 && panning()) || fingerPans(ev)) { // stylet en service : le doigt déplace la vue
      ev.preventDefault();
      stopViewAnim(); down.type = 'pan'; down.tx = S.view.tx; down.ty = S.view.ty;
      el.stage.classList.add('panning');
      return;
    }
    if (ev.button !== 0) { down = null; return; }
    if (S.tool) { down.block = true; return; } // un panneau d'outil est ouvert : la photo ne se modifie plus (glisser = déplacer la vue)
    if (S.calib) { down.type = 'calib'; return; } // le clic est traité au relâchement
    if (S.align && curRef()) { down.type = 'align'; down.t0 = curRef().transform.slice(); down.p0 = toNorm(ev); return; }
    if (S.mode === 'schema') { down = null; schemaDown(ev); return; } // outil Schéma (sector-schema.js)
    if (S.mode === 'annot') { down = null; annotC().down(ev); return; } // outil Annoter : les voies ne se modifient pas
    const t = ev.target.closest ? ev.target : ev.target.parentNode;
    const pt = t.closest('[data-pt]'), hd = t.closest('[data-handle]'), spt = t.closest('[data-spt]');
    let bd = t.closest('[data-badge]'), gt = t.closest('[data-gtag]') || t.closest('[data-pltag]'), nt = t.closest('[data-ntag]');
    const m = S.mode;
    // outil Tracer, une voie en cours : les étiquettes (numéro, nom, cotation) des autres voies, souvent juste à côté
    // du tracé, ne changent plus de voie par accident : le clic (ou le trait du stylet) vaut comme sur la photo.
    // Alt / Ctrl + clic, la liste ou le sélecteur du plein écran changent de voie.
    if (m === 'draw' && S.sel != null && !down.alt) {
      const lab = nt || bd || gt;
      if (lab && +(nt ? nt.dataset.ntag : bd ? bd.dataset.badge : gt.dataset.gtag || gt.dataset.pltag) !== S.sel) bd = gt = nt = null;
    }
    const finger = m === 'draw' && !S.startDraw && (ev.pointerType === 'touch' || S.field);
    if (finger) bd = gt = nt = null; // un trait au doigt peut partir du pied d'une autre voie
    const ln = finger && pt && selRoute() && selRoute().line;
    if (ln && !S.hideLines && +pt.dataset.pt === (S.extendEnd === 'foot' ? 0 : ln.points.length - 1)) { down.end = true; freeStart(down); return; } // du bout du tracé : on le continue
    if (hd && m !== 'belay') { down.type = 'handle'; down.h = startHandle(hd.dataset.handle); if (!down.h) down = null; }
    else if ((nt || bd || gt) && m !== 'select') { down.type = 'pick'; down.id = +(nt ? nt.dataset.ntag : bd ? bd.dataset.badge : gt.dataset.gtag || gt.dataset.pltag); }
    else if (nt) { down.type = 'ntag'; down.id = +nt.dataset.ntag; }
    else if (spt && m === 'select' && !S.startDraw) { down.type = 'spt'; [down.sk, down.sj] = spt.dataset.spt.split(':').map(Number); } // point d'un autre départ
    else if (pt && m === 'belay') { down.type = 'belay-pt'; down.idx = +pt.dataset.pt; }
    else if (pt) {
      // Ctrl / Cmd + clic : ajoute le nœud à la sélection ou l'en retire (puis, s'il en fait partie, glisser déplace le groupe).
      // Clic simple sur un nœud non sélectionné : sélection unique. Sur un nœud déjà sélectionné : la sélection est gardée
      // (pour glisser le groupe) et se réduit à ce nœud au relâchement si l'on n'a pas glissé.
      down.type = 'pt'; down.idx = +pt.dataset.pt;
      if (down.ctrl) {
        const had = S.selPts.includes(down.idx);
        setSelPts(had ? S.selPts.filter(i => i !== down.idx) : [...S.selPts, down.idx]);
        if (had) down.type = 'noop';
      } else if (!S.selPts.includes(down.idx)) setSelPts([down.idx]);
      else if (S.selPts.length > 1) down.reduce = true;
      renderSvg(); updateHint();
    }
    else if (bd) { down.type = bd.dataset.recall != null ? 'recall' : 'badge'; down.id = +bd.dataset.badge; down.idx = +bd.dataset.recall; }
    else if (gt && gt.dataset.pltag) { down.type = 'pltag'; down.id = +gt.dataset.pltag; down.pitch = +gt.dataset.pitch; } // étiquette d'une longueur
    else if (gt) { down.type = 'gtag'; down.id = +gt.dataset.gtag; }
    else if (down.ctrl && m === 'select' && selectableRoute()) { down.type = 'rect'; down.add = ev.shiftKey || !!S.multi; } // Ctrl + glisser sur le fond (ou Multi) : rectangle de sélection
    else if (m === 'draw' && !S.startDraw && (ev.pointerType === 'pen' || finger) && !S.hideLines) freeStart(down); // stylet, doigt : glisser trace à main levée (sector-tools.js)
  });
  el.stage.addEventListener('pointermove', ev => {
    S.ptr = photo() ? toNorm(ev) : null;
    if (S.mode === 'schema' && photo() && !down) { schemaMove(ev); return; }
    if (S.mode === 'annot' && photo() && (!down || down.type !== 'pan') && annotC().move(ev)) return;
    if (!down) {
      const pt = ev.target.closest && ev.target.closest('[data-pt]');
      const i = pt ? +pt.dataset.pt : null;
      // aimant : anneau sur le nœud d'une autre voie qu'un clic accrocherait (outil Tracer ; pas sur un objet existant, ni Maj / Ctrl / Alt)
      let m = null, ins = null;
      const free = S.ptr && selRoute() && S.mode === 'draw' && !S.tool && !S.hideLines && !S.align && !S.calib && !ev.shiftKey && !ev.ctrlKey && !ev.metaKey && !ev.altKey
        && !(ev.target.closest && ev.target.closest('[data-pt],[data-handle],[data-badge],[data-gtag],[data-pltag],[data-ntag]')) && S.ptr[0] >= 0 && S.ptr[0] <= 1 && S.ptr[1] >= 0 && S.ptr[1] <= 1;
      if (free && magnetActive()) m = magnetFind(S.ptr);
      // près du tracé existant : un clic y insérera un point
      if (free && !m) {
        const r = selRoute(), segs = r.line && r.line.points.length >= 2 ? freshSegs(r) : null, hit = segs && nearestOnCurve(segs, S.ptr[0] * S.W, S.ptr[1] * S.H);
        if (hit && hit.dist * S.view.s <= SNAP_PX) {
          const q = segs[hit.k], u = 1 - hit.t, a = u * u * u, b2 = 3 * u * u * hit.t, c = 3 * u * hit.t * hit.t, d = hit.t * hit.t * hit.t;
          ins = [a * q.p0[0] + b2 * q.c1[0] + c * q.c2[0] + d * q.p1[0], a * q.p0[1] + b2 * q.c1[1] + c * q.c2[1] + d * q.p1[1]];
        }
      }
      const mk = m ? m.key : null, was = S.magnet ? S.magnet.key : null;
      if (mk !== was) S.magnet = m;
      const insChanged = (ins ? ins.join() : '') !== (S.insHover ? S.insHover.join() : '');
      S.insHover = ins;
      if (i !== S.hoverPt || mk !== was || insChanged) { S.hoverPt = i; if (S.mode === 'draw') scheduleSvg(); else renderSvg(); }
      else if (S.mode === 'draw' && selRoute()) provMove(); // seul le pointeur a bougé : le trait provisoire suit (sector-render.js)
      return;
    }
    const dx = ev.clientX - down.x, dy = ev.clientY - down.y;
    if (!down.moved && Math.hypot(dx, dy) > (!down.ev ? 3 : down.ev.pointerType === 'touch' ? 9 : down.ev.pointerType === 'pen' ? 5 : 3)) {
      down.moved = true;
      if (down.type === 'pt' || down.type === 'spt' || down.type === 'badge' || down.type === 'recall' || down.type === 'gtag' || down.type === 'pltag' || down.type === 'ntag' || down.type === 'align' || down.type === 'handle') { pushHistory(); S.refKey = null; }
      if (down.type === 'pt') down.drag = startPtDrag(down, ev);
    }
    if (!down.moved) return;
    // glisser sur le fond (ou un tracé) déplace la vue ; un simple clic sans
    // bouger ajoute toujours un point (traité au relâchement)
    if (down.type === 'bg') {
      stopViewAnim(); down.type = 'pan'; down.tx = S.view.tx; down.ty = S.view.ty;
      el.stage.classList.add('panning');
    }
    if (down.type === 'pan') {
      S.view.tx = down.tx + dx; S.view.ty = down.ty + dy; applyView();
    } else if (down.type === 'align') {
      const r = curRef(); if (!r) return;
      const [x, y] = toNorm(ev);
      r.transform = [r4(down.t0[0] + x - down.p0[0]), r4(down.t0[1] + y - down.p0[1]), down.t0[2], down.t0[3]];
      applyRef(); renderRefPanel(); dragStatus();
    } else if (down.type === 'handle') {
      dragHandle(down.h, ev);
    } else if (down.type === 'pt') {
      dragPoints(down.drag, ev);
    } else if (down.type === 'spt') {
      const r = selRoute(), st = r && r.line && r.line.starts && r.line.starts[down.sk];
      if (!st || !st.points[down.sj]) return;
      const [x, y] = toNorm(ev);
      st.points[down.sj] = [r4(clamp01(x)), r4(clamp01(y))];
      scheduleSvg(); dragStatus();
    } else if (down.type === 'free') {
      freeMove(down, ev);
    } else if (down.type === 'rect') {
      drawSelRect(down, ev);
    } else if (down.type === 'badge') {
      const r = route(down.id); if (!r || !r.line) return;
      const [x, y] = toNorm(ev);
      r.line.label = [r4(clamp01(x)), r4(clamp01(y))];
      scheduleSvg(); dragStatus();
    } else if (down.type === 'recall') { // étiquette de rappel : glisse le long du tracé
      const r = route(down.id); if (!r || !r.line || !r.line.labels) return;
      const f = fractionOnLine(r, toNorm(ev));
      if (f != null) { r.line.labels[down.idx] = Math.round(Math.max(0.02, Math.min(0.98, f)) * 100) / 100; scheduleSvg(); dragStatus(); if (el.recallPaint && S.sel === r.id && $('#f-recalls')) el.recallPaint(); }
    } else if (down.type === 'ntag') {
      const r = route(down.id); if (!r || !r.line) return;
      const f = fractionOnLine(r, toNorm(ev));
      if (f != null) { r.line.name_at = r4(Math.max(0.05, Math.min(0.95, f))); scheduleSvg(); dragStatus(); syncNameAt(r); }
    } else if (down.type === 'gtag') {
      const r = route(down.id); if (!r || !r.line) return;
      const [x, y] = toNorm(ev);
      r.line.grade_pos = [r4(clamp01(x)), r4(clamp01(y))];
      scheduleSvg(); dragStatus();
    } else if (down.type === 'pltag') {
      const r = route(down.id); if (!r || !r.line) return;
      const [x, y] = toNorm(ev);
      r.line.pitch_pos = { ...(r.line.pitch_pos || {}), [down.pitch]: [r4(clamp01(x)), r4(clamp01(y))] };
      scheduleSvg(); dragStatus();
    }
  });
  el.stage.addEventListener('pointerup', endPointer);
  el.stage.addEventListener('pointercancel', () => { if (S.dragHandle) { S.dragHandle = false; renderSvg(); } down = null; freeCancel(); schemaCancel(); S.magnet = null; el.selRect.hidden = true; el.stage.classList.remove('panning'); });
  el.stage.addEventListener('pointerleave', () => { if ((S.hoverPt != null || S.magnet) && !down) { S.hoverPt = null; S.magnet = null; renderSvg(); } });
  document.addEventListener('keyup', ev => {
    if (ev.code === 'Space') { S.space = false; el.stage.classList.remove('pan'); }
    if (ev.key === 'c' || ev.key === 'C') endCompare();
    if (ev.key === 'm' || ev.key === 'M') setNoMagnet(false);
  });
  window.addEventListener('blur', () => { S.space = false; el.stage.classList.remove('pan'); endCompare(); setNoMagnet(false); });
  document.addEventListener('keydown', ev => {
    if ($('.modal.dlg')) return; // une boîte de dialogue est ouverte : elle gère ses touches
    const mod = ev.ctrlKey || ev.metaKey;
    const k = ev.key;
    if (mod && (k === 's' || k === 'S')) { ev.preventDefault(); AS.flush(); return; } // Ctrl+S : enregistrer tout de suite
    if (S.tool) { // un panneau d'outil est ouvert : Échap annule, Entrée applique (depuis le curseur), les autres raccourcis sont inactifs
      if (k === 'Escape') { ev.preventDefault(); closeTool(true); }
      else if (k === 'Enter' && (ev.target === document.body || (ev.target.type === 'range'))) { ev.preventDefault(); S.tool.apply(); }
      return;
    }
    // nom de la voie pas encore modifié (il reçoit le curseur à la fin d'un tracé) : Ctrl+Z annule dans l'éditeur (le tracé)
    if (isTyping(ev.target) && mod && !ev.altKey && (k === 'z' || k === 'Z') && !S.typing && ev.target === $('#f-name')) { ev.preventDefault(); ev.target.blur(); ev.shiftKey ? redo() : undo(); return; }
    if (isTyping(ev.target)) { if (k === 'Escape') ev.target.blur(); return; }
    // outil Annoter : Ctrl+D dupliquer, Ctrl+C / Ctrl+V copier et coller (d'une photo à l'autre), Ctrl+A tout choisir
    if (mod && S.mode === 'annot' && photo() && annotC().modKey(ev)) return;
    if (mod && !ev.shiftKey && !ev.altKey && (k === 'a' || k === 'A')) { // Ctrl+A : tous les nœuds de la voie sélectionnée
      const r = selRoute();
      if (!r || !r.line || !r.line.points.length) return;
      ev.preventDefault();
      if (S.hideLines) return toast(tr('Tracés masqués (H) : appuyez sur H pour les afficher'), 'warn');
      if (!selectableRoute()) return;
      setSelPts(r.line.points.map((_, i) => i)); renderSvg(); updateHint();
      return;
    }
    if (mod && (k === 'z' || k === 'Z')) { ev.preventDefault(); ev.shiftKey ? redo() : undo(); return; }
    if (mod && (k === 'y' || k === 'Y')) { ev.preventDefault(); redo(); return; }
    // [ et ] : sur clavier AZERTY ils s'obtiennent avec AltGr (Ctrl+Alt)
    if ((k === '[' || k === ']') && !ev.metaKey && !(ev.ctrlKey && !ev.altKey)) { ev.preventDefault(); stepOpacity(k === ']' ? 0.1 : -0.1); return; }
    if (mod || ev.altKey) return;
    if (S.mode === 'schema' && photo() && schemaKey(ev)) return;
    if (S.mode === 'annot' && photo() && annotC().key(ev)) return;
    if ((k === 'm' || k === 'M') && !ev.repeat) { setNoMagnet(true); return; }
    if (ev.code === 'Space') { ev.preventDefault(); S.space = true; el.stage.classList.add('pan'); return; }
    if (k === '/') { ev.preventDefault(); if (S.sel != null) deselect(); showTab('routes'); el.filter.hidden = el.listTools.hidden = false; el.filter.focus(); el.filter.select(); return; }
    if (k === 'Escape') { if (stepBack()) ev.preventDefault(); return; } // même ordre que Retour (sector-view.js)
    if (k === 'Enter') {
      if (S.startDraw) { joinStart(null); return; }
      if (S.buf) {
        const q = S.buf.toLowerCase();
        const r = S.routes.find(x => String(x.num).toLowerCase() === q);
        setBuf('');
        if (r) selectRoute(r.id); else toast(tr('Pas de voie numéro ') + q);
      } else if (S.mode === 'draw') finishDraw();
      return;
    }
    if (k === 'Backspace' && S.buf) { ev.preventDefault(); setBuf(S.buf.slice(0, -1)); return; }
    if (S.hideLines && (k === 'Delete' || k === 'Backspace' || k === 'b' || k === 'B' || k === 'g' || k === 'G' || k === 'n' || k === 'N')) {
      ev.preventDefault(); return toast(tr('Tracés masqués (H) : appuyez sur H pour les afficher'), 'warn');
    }
    if (k === 'Delete' || k === 'Backspace') {
      ev.preventDefault();
      if (S.mode === 'draw' && S.hoverPt == null && S.selPts.length <= 1) { dropDrawPoint(); return; }
      if (S.selPts.length > 1) deleteSelection(); else deletePoint(S.hoverPt != null ? S.hoverPt : S.selPt);
      return;
    }
    if (k === 'ArrowDown' || k === 'ArrowUp') {
      ev.preventDefault();
      stepRoute(k === 'ArrowDown' ? 1 : -1);
      return;
    }
    if (/^[0-9]$/.test(k) || (S.buf && /^[a-zA-Z'’]$/.test(k))) { setBuf(S.buf + k); return; }
    // outils de la photo : S Sélection, T Tracer, R Relais, D Annoter, K Schéma (G, N, B, M, V, C, A, H, F, P étaient déjà pris ; E : plein écran)
    const goTool = { s: 'select', t: 'draw', r: 'belay', d: 'annot', k: 'schema' }[k.toLowerCase()];
    if (goTool && k.length === 1 && photo()) { if (S.mode !== goTool) setMode(goTool); return; }
    if (k === 'v' || k === 'V') { toggleRefVisible(); return; }
    if (k === 'h' || k === 'H') { toggleHideLines(); return; }
    if (k === 'a' || k === 'A') { toggleAlign(); return; }
    if ((k === 'c' || k === 'C') && curRef()) { if (!S.refCompare) { S.refCompare = true; applyRef(); } return; }
    if (S.align && (k === ',' || k === '.')) { rotateKey(k === '.' ? 0.25 : -0.25); return; }
    if (k === 'g' || k === 'G') { resetGradePos(); return; }
    if (k === 'b' || k === 'B') {
      if (S.selPts.length > 1) { if (ev.shiftKey) cycleBelaySel(); else toggleBelaySel(); return; }
      const i = S.hoverPt != null ? S.hoverPt : S.selPt; if (ev.shiftKey) cycleBelay(i); else toggleBelay(i); return;
    }
    if (k === 'n' || k === 'N') { cycleNodeType(ev.shiftKey ? -1 : 1); return; }
    if (k === 'f' || k === 'F') { fit(); return; }
    if (k === 'e' || k === 'E') { toggleFullscreen(); return; }
    if (k === '+' || k === '=') { zoomBy(1.3); return; }
    if (k === '-') { zoomBy(1 / 1.3); return; }
  });
}
