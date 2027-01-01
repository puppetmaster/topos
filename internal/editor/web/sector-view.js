'use strict';
/* Éditeur de secteur : statut, vue (zoom / panoramique) et géométrie calculée par le serveur (lissage, cotations, pastilles).
   Fragment de la fermeture historique d'editorPage : ces déclarations sont de portée globale (partagées par les
   scripts de l'éditeur, voir DESIGN.md) ; les instructions s'exécutent dans initView(), appelée par editorPage()
   dans l'ordre des fichiers. */


// field : modification d'un champ de formulaire (un seul point d'historique par séance de saisie)
function field(fn) {
  if (!S.typing) { pushHistory(); S.typing = true; }
  fn();
  renderList(); renderSvg(); updateStatus();
}


// ----- vue (zoom / pan) -----
function applyView() {
  const v = S.view;
  el.world.style.transform = `translate(${v.tx}px, ${v.ty}px) scale(${v.s})`;
  el.zoom.textContent = Math.round(v.s * 100) + '%';
  if (el.zoomRange && +el.zoomRange.value !== zToV(v.s)) el.zoomRange.value = zToV(v.s);
  photoResCheck();
  syncMini();
}

// ----- résolution de la photo affichée -----
// La photo n'est pas chargée en pleine résolution (voir mediaAt) : le palier suit sa taille à l'écran, zoom compris,
// et monte quand on zoome (sans jamais redescendre pour la même photo : pas de rechargements en va-et-vient). La
// géométrie ne bouge pas : l'image remplit #world, qui garde les dimensions de l'original (p.w × p.h).
// Dimensions inconnues : l'original, dont naturalWidth donne alors la géométrie.
// Mémoire : une seule image de préchargement à la fois, vidée (src retiré) dès qu'elle a servi ou qu'elle est
// dépassée (autre photo, palier plus fin) ; sans cela, chaque palier décodé restait tenu jusqu'au ramasse-miettes,
// et sur tablette Android plusieurs photos de 45 Mo faisaient couper le moteur de la page.
let photoRes = { id: null, tier: 0 }, photoResT = 0, photoPre = null;

function dropPreload() {
  if (!photoPre) return;
  photoPre.onload = photoPre.onerror = null;
  photoPre.removeAttribute('src'); // abandonne le chargement et libère l'image décodée
  photoPre = null;
}

function photoSrc(p) {
  if (!(p.w && p.h)) return { url: p.url, tier: Infinity };
  const url = mediaAt(p.url, S.W * (S.view.s || 0), p.w);
  return { url, tier: url === p.url ? Infinity : mediaTier(S.W * (S.view.s || 0)) };
}

function photoResCheck() {
  const p = photo();
  if (!p || photoRes.id !== p.id || photoSrc(p).tier <= photoRes.tier) return;
  clearTimeout(photoResT);
  photoResT = setTimeout(() => { // une fois le zoom posé
    const q = photo(); // relue : la liste des photos peut avoir été rechargée entre-temps
    if (!q || q.id !== photoRes.id) return;
    const src = photoSrc(q);
    if (src.tier <= photoRes.tier) return;
    photoRes.tier = src.tier;
    // préchargée et décodée hors de la page, puis échangée d'un coup : pas d'image vide pendant le chargement
    dropPreload();
    const im = photoPre = new Image();
    im.src = src.url;
    const swap = () => {
      if (photoPre !== im) return; // dépassée entre-temps (et déjà vidée)
      const c = photo();
      if (c && c.id === q.id && photoRes.id === q.id && photoRes.tier === src.tier) {
        // la préchargée n'est vidée qu'une fois la page servie : l'image reste dans le cache mémoire jusque-là
        el.img.addEventListener('load', () => { if (photoPre === im) dropPreload(); }, { once: true });
        el.img.src = src.url;
      } else dropPreload();
    };
    (im.decode ? im.decode() : new Promise((ok, ko) => { im.onload = ok; im.onerror = ko; })).then(swap, () => { if (photoPre === im) dropPreload(); });
  }, 250);
}

// home : vue de départ (homeView) plutôt que la photo entière ; « Ajuster » montre toujours tout
function fit(home) {
  const r = el.stage.getBoundingClientRect();
  // Zone encore sans taille (onglet en arrière-plan, panneau masqué) : on
  // réessaiera dès qu'elle en aura une, sinon le zoom resterait à 0 %.
  if (!(r.width > 0 && r.height > 0 && S.W > 0 && S.H > 0)) { S.needFit = true; return; }
  S.needFit = false;
  stopViewAnim();
  stageWH = { w: r.width, h: r.height, c: sheetCover() };
  autoView = null;
  S.view = { ...(home === true ? homeView(r.width, r.height) : fitView(r.width, r.height)) }; // copie : le zoom la modifie sur place, autoView reste
  applyView(); renderSvg();
}

// vue « tout voir » pour une zone w × h, dont la feuille du téléphone couvre les c derniers pixels
function fitView(w, h, c = sheetCover()) {
  h = Math.max(80, h - c);
  h -= overviewFoot(w, h); // vue d'ensemble : les numéros et les zones, sous la photo
  const s = Math.min(w / S.W, h / S.H) * 0.97;
  return { s, tx: (w - S.W * s) / 2, ty: (h - S.H * s) / 2 };
}

// ----- téléphone : la photo en grand -----
// Une photo en largeur ne prend qu'un quart d'un écran de téléphone. Sans voie choisie, elle est entière en haut et la
// liste des voies remplit le reste (phoneHome) ; une voie choisie, la photo prend toute la hauteur, la voie au milieu
// (tallView), et une vignette (syncMini) montre où l'on est. Une vue déplacée ou zoomée à la main n'est jamais remplacée :
// autoView est la dernière vue posée ainsi.
let autoView = null;
const TALL_MAX = 4.5; // au plus : la photo fait 4,5 fois la largeur de l'écran (panorama)
function tallView(w, h, c = sheetCover()) {
  const f = fitView(w, h, c), hh = Math.max(80, h - c), s = Math.min(hh / S.H, TALL_MAX * w / S.W);
  if (s < f.s * 1.15) return f; // photo en hauteur : entière, elle remplit déjà l'écran
  const xs = selRoute().line.points.map(p => p[0]), mid = (Math.min(...xs) + Math.max(...xs)) / 2 * S.W * s;
  const wide = S.W * s;
  return { s, tx: wide <= w ? (w - wide) / 2 : Math.min(0, Math.max(w - wide, w / 2 - mid)), ty: (hh - S.H * s) / 2 };
}
const selDrawnHere = () => { const r = selRoute(), l = r && r.line; return !!l && l.photo === S.photoId && l.points.length > 0; };
// vue de départ : la photo entière ou, sur téléphone, en hauteur autour de la voie choisie
function homeView(w, h) {
  if (!phone() || S.fs || S.field || !selDrawnHere()) return fitView(w, h);
  return (autoView = tallView(w, h));
}
const phoneNormal = () => phone() && !S.fs && !S.field && S.mode === 'select' && !!photo();
// aucune voie choisie : la feuille fermée s'ouvre sur la liste, sous la photo entière
const hasHome = () => phoneNormal() && S.sel == null && S.routes.length > 0;
function phoneHome() { if (hasHome() && sheetStop === 'ferme') setSheet('apercu'); }
// le choix d'une voie a changé (prev : la précédente) ; keep : la feuille reste comme elle est (rechargement)
function phoneSel(prev, keep) {
  if (!phoneNormal()) return;
  if (S.sel == null) { if (sheetStop === 'ferme') setSheet('apercu'); else { applySheet(); reframe(true); } return; }
  // choisie dans la liste ou sur la photo entière : la feuille se ferme, place au tracé ; pas encore tracée : sa fiche
  // reste ouverte sur « Tracer cette voie » ; ‹ et › de la fiche la gardent ouverte ; saisie rapide : la liste reste
  if (prev == null && !keep && !S.quick && selDrawnHere()) setSheet('ferme');
  else applySheet();
  reframe(true);
}

// Vignette de la photo entière, avec le cadre de ce qui est à l'écran : dès que la photo dépasse nettement l'écran d'un
// téléphone. La toucher ou y glisser déplace la vue. Pendant un tracé elle s'efface : on peut poser un point dessous.
function syncMini() {
  const m = el.mini; if (!m) return;
  const v = S.view, w = stageWH ? stageWH.w : 0, hh = stageWH ? stageWH.h : 0, p = photo();
  const on = phone() && !!p && !S.field && !S.fsSide && S.mode === 'select' && (S.fs || sheetStop === 'ferme') && !!v && w > 0 && (S.W * v.s > w * 1.35 || S.H * v.s > hh * 1.35);
  m.hidden = !on;
  if (!on) return;
  const src = mediaAt(p.url, 160, p.w);
  if (el.miniImg.getAttribute('src') !== src) el.miniImg.src = src;
  m.style.aspectRatio = S.W + ' / ' + S.H;
  const pc = x => Math.max(0, Math.min(1, x)), x0 = pc(-v.tx / (S.W * v.s)), x1 = pc((w - v.tx) / (S.W * v.s)), y0 = pc(-v.ty / (S.H * v.s)), y1 = pc((hh - v.ty) / (S.H * v.s));
  Object.assign(el.miniBox.style, { left: x0 * 100 + '%', width: (x1 - x0) * 100 + '%', top: y0 * 100 + '%', height: (y1 - y0) * 100 + '%' });
}
function miniMove(ev) {
  const b = el.mini.getBoundingClientRect(), v = S.view, k = (t, size, img) => (img <= size ? (size - img) / 2 : Math.min(0, Math.max(size - img, t)));
  stopViewAnim();
  v.tx = k(stageWH.w / 2 - (ev.clientX - b.left) / b.width * S.W * v.s, stageWH.w, S.W * v.s);
  v.ty = k(stageWH.h / 2 - (ev.clientY - b.top) / b.height * S.H * v.s, stageWH.h, S.H * v.s);
  applyView(); scheduleSvg();
}
function buildMini() {
  // sans nom accessible : la photo se déplace déjà au doigt et au clavier, la vignette n'ajoute rien à lire
  el.miniImg = h('img', { alt: '', draggable: false });
  el.miniBox = h('span', { class: 'minibox' });
  el.mini = h('div', { class: 'minimap', id: 'f-mini', 'aria-hidden': 'true', hidden: true, onpointerdown: ev => {
    ev.preventDefault(); ev.stopPropagation(); el.mini.setPointerCapture(ev.pointerId); miniMove(ev);
  }, onpointermove: ev => { if (el.mini.hasPointerCapture(ev.pointerId)) miniMove(ev); } }, el.miniImg, el.miniBox);
  return el.mini;
}

const nearFit = (v, w, h, c) => { const f = fitView(w, h, c); return Math.abs(v.s / f.s - 1) < 0.01 && Math.abs(v.tx - f.tx) < 2 && Math.abs(v.ty - f.ty) < 2; };

// ----- recadrage quand la zone de la photo change de taille -----
// Plein écran, panneau Infos, rotation, glissière du panneau : une photo vue en entier le reste (à la nouvelle taille) ;
// une photo zoomée garde son zoom et son centre, et la voie choisie reste dans la vue (keepSelVisible). Le passage est
// animé (animateView), sauf si l'utilisateur préfère moins d'animations. Android change la taille de l'écran en
// plusieurs fois à l'entrée du plein écran : chaque étape repart de la cible de la précédente.
let stageWH = null, viewAnim = null; // stageWH : taille de la zone et, en c, hauteur que la feuille du téléphone en couvre

// sel : la voie choisie a changé (téléphone, phoneSel) ; la photo entière ou en hauteur passe à la vue de départ
function reframe(sel) {
  const r = el.stage.getBoundingClientRect(), c = sheetCover();
  if (!(r.width > 0 && r.height > 0)) return;
  if (S.needFit || !stageWH || !(S.W > 0)) { fit(true); return; }
  placeToasts();
  const old = stageWH;
  if (sel !== true && Math.abs(old.w - r.width) < 0.5 && Math.abs(old.h - r.height) < 0.5 && old.c === c) { scheduleSvg(); return; }
  stageWH = { w: r.width, h: r.height, c };
  const v = viewAnim ? viewAnim.to : S.view, wasAuto = !!autoView && sameView(autoView, v), wasFit = viewAnim ? viewAnim.fit : nearFit(v, old.w, old.h, old.c);
  if (wasAuto || (wasFit && sel === true)) {
    autoView = null;
    const to = selDrawnHere() ? (autoView = tallView(r.width, r.height)) : fitView(r.width, r.height);
    if (sameView(to, v)) { if (!viewAnim) { S.view = { ...to }; applyView(); scheduleSvg(); } } else animateView(to, !autoView);
    return;
  }
  const to = wasFit ? fitView(r.width, r.height)
    : keepSelVisible({ s: v.s, tx: v.tx + (r.width - old.w) / 2, ty: v.ty + (r.height - old.h) / 2 }, r.width, Math.max(80, r.height - c));
  animateView(to, wasFit);
}

// décale la vue v (zone w × h) juste assez pour que le tracé de la voie choisie y soit en entier (marge 32 px) ;
// trop grand pour la zone : centré
function keepSelVisible(v, w, hh) {
  const r = selRoute(), l = r && r.line;
  if (!l || l.photo !== S.photoId || !l.points.length) return v;
  let x0 = Infinity, y0 = Infinity, x1 = -Infinity, y1 = -Infinity;
  for (const [x, y] of l.points) { x0 = Math.min(x0, x); x1 = Math.max(x1, x); y0 = Math.min(y0, y); y1 = Math.max(y1, y); }
  const m = 32, axis = (a, b, t, size) => {
    const lo = a + t, hi = b + t;
    if (hi - lo > size - 2 * m) return t + size / 2 - (lo + hi) / 2;
    if (lo < m) return t + m - lo;
    if (hi > size - m) return t + size - m - hi;
    return t;
  };
  return { s: v.s, tx: axis(x0 * S.W * v.s, x1 * S.W * v.s, v.tx, w), ty: axis(y0 * S.H * v.s, y1 * S.H * v.s, v.ty, hh) };
}

function stopViewAnim() { if (viewAnim) { cancelAnimationFrame(viewAnim.raf); viewAnim = null; } }

// passe de la vue actuelle à « to » en 220 ms (le tracé suit à chaque image) ; fit : « to » est la vue « tout voir »
function animateView(to, fit) {
  stopViewAnim();
  if (document.hidden || matchMedia('(prefers-reduced-motion: reduce)').matches) { S.view = { ...to }; applyView(); renderSvg(); return; }
  const from = { ...S.view }, t0 = performance.now(), D = 220;
  const a = viewAnim = { to, fit, raf: 0 };
  const step = now => {
    if (viewAnim !== a) return;
    const k = Math.min(1, (now - t0) / D), e = 1 - Math.pow(1 - k, 3);
    // échelle interpolée en logarithme : le zoom paraît régulier
    const s = from.s * Math.pow(to.s / from.s, e);
    S.view = { s, tx: from.tx + (to.tx - from.tx) * e, ty: from.ty + (to.ty - from.ty) * e };
    applyView();
    if (k < 1) { scheduleZoomSvg(); a.raf = requestAnimationFrame(step); } // appareil lent : le tracé déjà dessiné suit, sans être refait à chaque image
    else { viewAnim = null; S.view = { ...to }; applyView(); endZoomSvg(); renderSvg(); }
  };
  a.raf = requestAnimationFrame(step);
}

function zoomAt(f, cx, cy) {
  stopViewAnim();
  const v = S.view;
  const ns = Math.max(Z_MIN, Math.min(Z_MAX, v.s * f));
  f = ns / v.s;
  v.tx = cx - (cx - v.tx) * f; v.ty = cy - (cy - v.ty) * f; v.s = ns;
  applyView(); scheduleZoomSvg();
}

function zoomBy(f) { const r = el.stage.getBoundingClientRect(); zoomAt(f, r.width / 2, r.height / 2); }


function setPhoto(id) {
  closeTool(); S.magnet = null; if (AN) { AN.finish(); AN.reset(); }
  SCH.sel = null; schemaCancel(); el.schDraw.replaceChildren(); SCH.key = '';
  S.photoId = id;
  S.refSel = null; S.align = false; S.calib = null;
  // la voie choisie le reste : sur cette photo, r.line est son tracé ici (null si elle n'y est pas encore tracée) ;
  // les nœuds choisis désignaient ceux de l'autre photo
  S.selPt = null; S.hoverPt = null; S.extendEnd = null;
  loadPhoto();
  renderAll();
  annotPanelSync(); syncSchema();
}

function renderPhotoSel() {
  el.photoSel.replaceChildren(...S.photos.map((q, i) => h('option', { value: q.id, selected: q.id === S.photoId }, (q.part ? `${i + 1}. ${q.part}` : q.caption ? `${i + 1}. ${q.caption}` : tr('Photo {0} ({1})', i + 1, q.id)) + (q.part && q.caption ? ' — ' + q.caption : ''))));
  el.photoBox.hidden = S.photos.length < 2;
}

function loadPhoto() {
  const p = photo();
  followPhotoZone(); // l'onglet de zone suit la photo affichée
  el.empty.hidden = !!p;
  el.zoomGrp.hidden = !p; // sans photo, rien à zoomer
  renderPhotoSel();
  clearTimeout(photoResT); dropPreload(); // le palier en cours de l'ancienne photo ne sert plus
  if (!p) { photoRes = { id: null, tier: 0 }; el.img.removeAttribute('src'); return; }
  S.W = p.w || 1000; S.H = p.h || 1000;
  sizeWorld();
  fit(true); // le zoom d'ajustement choisit la résolution chargée
  const src = photoSrc(p);
  photoRes = { id: p.id, tier: src.tier };
  el.img.onload = () => {
    el.img.onload = null; // une résolution plus fine chargée ensuite ne refait pas l'ajustement
    if (!p.w) { S.W = el.img.naturalWidth; S.H = el.img.naturalHeight; sizeWorld(); applyRef(); }
    fit(true);
  };
  el.img.src = src.url;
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
// une ligne telle que l'attend /api/smooth (points, nœuds, relais : tout ce qui change la courbe ou la cotation)
function lineItem(r) {
  return { key: String(r.id), points: r.line.points, starts: r.ext ? [] : startPaths(r.line), nodes: r.line.nodes || [], label: r.line.label || null, labels: r.line.labels || [], grade: effGrade(r), grade_pos: r.line.grade_pos || null, pitch_pos: r.line.pitch_pos || null,
    name: r.line.name ? (r.name || '') : '', name_at: r.line.name_at || 0, name_side: r.line.name_side || '', name_size: r.line.name_size || 0,
    belays: r.line.belays, top: r.line.top || '', num: String(r.num), label_hint: badgeHint(r), joined: !!joinAt(r), warn: warned(r), ...pitchInput(r),
    ...(r.ext ? { border: true, grade: '', name: '', belays: [], warn: false, label_hint: null } : {}) };
}

// grande voie (thème à étiquettes de longueurs) : cotations des longueurs de son tracé propre, comme render.Lines ;
// le serveur place alors « L1 6a »… à la place de la cotation de la voie
function pitchInput(r) {
  const ps = r.pitches || [];
  if (!S.pitchPieces || ps.length < 2) return {};
  const first = Math.min(fromOff(r), ps.length);
  return { pitch_grades: ps.slice(first).map(pi => (pi.grade || '').trim()), pitch_first: first };
}

function layoutItems() {
  return S.routes.concat(borders()).filter(r => r.line && r.line.photo === S.photoId && r.line.points.length >= 2).map(lineItem);
}

// clé d'une ligne pour la courbe : points + nœuds. Les segments reçus (ou calculés localement) ne servent qu'à
// une ligne dont la clé n'a pas changé depuis.
const lineKey = l => JSON.stringify([l.points, l.nodes || []]);

let layoutKeys = new Map(); // id de voie (texte) -> lineKey de la requête dont vient layout
let layoutStartKeys = new Map(); // id de voie (texte) -> autres départs (JSON) de la requête dont vient layout

// Autres départs d'un tracé (line.starts) : chacun de son pied à sa jonction comprise, comme model.Start.Path ;
// les départs dont la jonction n'existe pas (tracé en cours de modification) sont laissés de côté.
function startPaths(l) {
  return (l.starts || []).filter(s => s.at >= 1 && s.at < l.points.length && s.points.length).map(s => [...s.points, l.points[s.at]]);
}

// chemins SVG des autres départs de r : ceux du serveur (lissés comme le PDF) s'ils sont à jour, sinon des polylignes
function startDs(r) {
  const l = r.line, ps = startPaths(l);
  if (!ps.length) return [];
  const g = layout.get(String(r.id));
  if (g && g.starts && g.starts.length === ps.length && layoutStartKeys.get(String(r.id)) === JSON.stringify(ps)) return g.starts;
  return ps.map(p => 'M' + p.map(q => `${q[0] * S.W} ${q[1] * S.H}`).join(' L'));
}

// Lissage impossible : une erreur du serveur (réponse HTTP) se dit une fois par signature ; une coupure du réseau
// (serveur injoignable) n'est dite que par le bandeau persistant, et la requête repart avec un délai croissant
// (1 s, 2 s… 30 s). Sans cela, chaque échec relançait aussitôt la requête (renderSvg → ensurePaths) : des centaines de
// requêtes et de messages par seconde.
let failSig = '', failDelay = 0, failTimer = 0;
function smoothFailed(e, sig) {
  failSig = sig;
  failDelay = Math.min(30000, failDelay ? failDelay * 2 : 1000);
  if (e && e.status) toast(tr('Lissage : ') + e.message, 'err');
  else netDown('smooth', true);
  clearTimeout(failTimer);
  failTimer = setTimeout(() => { failSig = ''; ensurePaths(); }, failDelay);
}

function ensurePaths() {
  // pendant le glisser d'une poignée la courbe est calculée localement (S.local) : aucune requête
  if (S.dragHandle) return;
  if (inflight) { queued = true; return; }
  const lines = layoutItems();
  if (!lines.length) { netDown('smooth', false); return; }
  const text_scale = tscale(photo());
  const sig = JSON.stringify([S.photoId, S.W, S.H, lines, text_scale]);
  if (sig === layoutSig || sig === failSig) return; // à jour, ou échec en cours de nouvel essai (délai croissant)
  const keys = new Map(lines.map(li => [li.key, lineKey(li)])), skeys = new Map(lines.map(li => [li.key, JSON.stringify(li.starts || [])]));
  inflight = true;
  api('/api/smooth', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ w: S.W, h: S.H, lines, text_scale }) })
    .then(res => {
      if (S.dragHandle) return; // réponse périmée : un glisser de poignée a commencé entre-temps
      layout = new Map(Object.entries(res)); layoutKeys = keys; layoutStartKeys = skeys; layoutSig = sig;
      failSig = ''; failDelay = 0; netDown('smooth', false);
      if (S.local && keys.get(String(S.local.id)) === S.local.key) S.local = null;
    })
    .catch(e => smoothFailed(e, sig))
    .finally(() => { inflight = false; scheduleSvg(); /* avec le mouvement en cours, s'il y en a un : un seul rendu par image */ if (queued) { queued = false; ensurePaths(); } });
}

// segments de Bézier effectifs d'une voie, seulement s'ils correspondent à son état actuel (sinon null)
function freshSegs(r) {
  const l = r.line;
  if (!l || l.points.length < 2) return null;
  const key = lineKey(l);
  if (S.local && S.local.id === r.id && S.local.key === key) return S.local.segs;
  const g = layout.get(String(r.id));
  return g && g.segs && layoutKeys.get(String(r.id)) === key ? g.segs : null;
}

// idem, en les demandant au serveur si besoin ; null si la voie a changé pendant l'attente ou en cas d'échec
async function segsOf(r) {
  const f = freshSegs(r);
  if (f) return f;
  const l = r.line;
  if (!l || l.points.length < 2) return null;
  const key = lineKey(l), item = lineItem(r);
  try {
    const res = await api('/api/smooth', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ w: S.W, h: S.H, lines: [item], text_scale: tscale(photo()) }) });
    const g = res[item.key];
    return g && r.line === l && lineKey(l) === key ? g.segs : null;
  } catch (e) { toast(tr('Lissage : ') + e.message, 'err'); return null; }
}

function polyD(l) { return 'M' + l.points.map(p => `${p[0] * S.W} ${p[1] * S.H}`).join(' L'); }

// un saut entre deux segments (partie commune de départ puis d'arrivée) reprend par un M
const segsD = segs => segs.map((q, i) => (i && q.p0[0] === segs[i - 1].p1[0] && q.p0[1] === segs[i - 1].p1[1] ? '' : `M${q.p0[0] * S.W} ${q.p0[1] * S.H} `) + `C${q.c1[0] * S.W} ${q.c1[1] * S.H} ${q.c2[0] * S.W} ${q.c2[1] * S.H} ${q.p1[0] * S.W} ${q.p1[1] * S.H}`).join(' ');

function pathOf(r) {
  const l = r.line;
  if (l.points.length < 2) return '';
  if (S.local && S.local.id === r.id && S.local.key === lineKey(l)) return S.local.d;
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


// ----- relais typés -----
// line.belays : [{ at, type }] (type vide : défaut du thème) ; line.top : type du relais final.

// ----- plein écran -----
// La photo et ses outils seuls, sur tout l'écran : l'en-tête, le guide et la colonne des voies disparaissent ; la barre
// du bas (la même qu'en mode normal, avec le choix de la voie) reçoit en plus Infos et Annuler / Rétablir. L'API Fullscreen masque en plus les barres du navigateur et
// d'Android ; elle porte sur toute la page (pas seulement l'éditeur) pour que boîtes de dialogue, menus et messages,
// posés sur le corps de la page, restent visibles. Sans elle (refus, iOS), l'éditeur recouvre seul la fenêtre.
// Sortie : E, le bouton, ou la sortie du plein écran du navigateur (Échap, geste retour).
const fsIco = on => svgIco([sv('path', { d: on ? 'M6 2.5V6H2.5M13.5 6H10V2.5M10 13.5V10h3.5M2.5 10H6v3.5' : 'M2.5 6V2.5H6M10 2.5h3.5V6M13.5 10v3.5H10M6 13.5H2.5V10' })]);

function renderFsBtn() {
  const on = !!S.fs;
  el.fsBtn.setAttribute('aria-pressed', String(on));
  el.fsBtn.title = on ? tr('Quitter le plein écran (E)') : tr('Plein écran (E) : la photo seule, avec ses outils');
  el.fsBtn.setAttribute('aria-label', on ? tr('Quitter le plein écran') : tr('Plein écran'));
  el.fsBtn.replaceChildren(fsIco(on));
}

function setFullscreen(on) {
  on = !!on;
  if (S.field) setField(false);
  if (!!S.fs === on) return;
  S.fs = on;
  el.editor.classList.toggle('sfs', on);
  if (!on) { setFsSide(false); setFsCard(false); }
  renderFsBtn(); syncFsBar(); placeToolBox(); placeTitle(); placeToolbar(); applySheet();
  if (!on) phoneHome();
  const d = document, root = d.documentElement;
  if (on && !d.fullscreenElement && root.requestFullscreen) root.requestFullscreen({ navigationUI: 'hide' }).catch(() => {});
  if (!on && d.fullscreenElement && d.exitFullscreen) d.exitFullscreen().catch(() => {});
  // la zone de la photo change de taille : ResizeObserver › reframe
}

const toggleFullscreen = () => { if (!S.fs && fieldFit() && fieldPref() !== 'outils') fieldOpen(); else setFullscreen(!S.fs); };

// Plein écran : la photo ne change jamais de taille pour montrer les infos de la voie.
// - Infos (S.fsCard) : la fiche courte (nom, cotation, longueur, statut) prend la place de Photos et du zoom dans la
//   barre du bas, à hauteur égale.
// - Tout (S.fsSide) : le panneau complet (fiche, onglets du secteur) se pose par-dessus la photo, flottant à droite
//   sur grand écran, en volet sous la photo sur téléphone et tablette en hauteur. La vue glisse (sans zoomer) pour que
//   la voie choisie reste dans la partie découverte.
function setFsSide(on) {
  on = !!on && !!S.fs;
  S.fsSide = on;
  el.editor.classList.toggle('sfs-side', on);
  el.fsAll.setAttribute('aria-pressed', String(on));
  const st = el.stage.getBoundingClientRect();
  if (on) {
    if (S.tab !== 'routes') showTab('routes');
    el.side.classList.remove('collapsed'); // feuille du mode normal repliée sur téléphone : son contenu masqué
    S.fsFit = !!S.view && S.W > 0 && nearFit(S.view, st.width, st.height); // photo vue en entier : elle le redevient
    fsAuto = null;
    fsVoletPlace(true);
    requestAnimationFrame(() => fsKeepSel());
  } else if (S.fsFit && S.view && S.W > 0 && st.width > 0) {
    S.fsFit = false;
    if (fsUntouched(viewAnim ? viewAnim.to : S.view, st)) animateView(fitView(st.width, st.height), true);
  }
  placeToolBox(); syncMini();
}
const toggleFsSide = () => setFsSide(!S.fsSide);

function setFsCard(on) {
  on = !!on && !!S.fs;
  S.fsCard = on;
  el.editor.classList.toggle('sfs-card', on);
  el.fsInfo.setAttribute('aria-pressed', String(on));
  if (on) syncFsCard();
}
const toggleFsCard = () => setFsCard(!S.fsCard);

// volet : sous la barre d'outils et au-dessus de celle du bas (hauteurs fixes en plein écran). Téléphone et tablette en
// hauteur : il prend d'abord la place vide sous la photo (sinon un tiers de la zone), la poignée le règle.
const narrowMQ = matchMedia('(max-width: 900px)'), fsNarrow = () => narrowMQ.matches;
let fsVoletH = 0; // hauteur du volet choisie à la poignée (0 : celle de départ)
function fsVoletPlace(reset) {
  if (!S.fsSide) return;
  const m = el.main.style, top = el.toolbar.offsetHeight, bot = el.bar.offsetHeight;
  m.setProperty('--fsv-top', top + 'px'); m.setProperty('--fsv-bot', bot + 'px');
  if (!fsNarrow()) return;
  const zone = el.main.clientHeight - top - bot;
  if (reset || !fsVoletH) {
    const img = el.world.querySelector('img'), st = el.stage.getBoundingClientRect();
    const below = img ? st.bottom - Math.min(st.bottom, img.getBoundingClientRect().bottom) : 0;
    fsVoletH = below >= 180 ? below - 4 : zone / 3; // la place libre sous la photo, si elle suffit
  }
  fsVoletH = Math.round(Math.min(Math.max(fsVoletH, 120), zone - 60));
  m.setProperty('--fsv-h', fsVoletH + 'px');
}

// la voie choisie dans la partie de la photo que le volet ne couvre pas
let fsAuto = null; // dernière vue posée par fsKeepSel
const sameView = (a, b) => !!a && !!b && Math.abs(a.s / b.s - 1) < 0.01 && Math.abs(a.tx - b.tx) < 2 && Math.abs(a.ty - b.ty) < 2;
// vue que l'utilisateur n'a pas touchée depuis l'ouverture du volet : entière, ou celle que fsKeepSel a posée
const fsUntouched = (v, st) => nearFit(v, st.width, st.height) || sameView(fsAuto, v);
function fsKeepSel() {
  if (!S.fsSide || !S.view || !(S.W > 0)) return;
  const st = el.stage.getBoundingClientRect(), sd = el.side.getBoundingClientRect();
  if (!(st.width > 0 && sd.width > 0)) return;
  const w = fsNarrow() ? st.width : sd.left - st.left, hh = fsNarrow() ? sd.top - st.top : st.height;
  if (w < 120 || hh < 120) return; // volet presque plein écran : la photo ne fuit pas sous la barre
  // photo vue en entier à l'ouverture : on part de cette vue, pour y revenir dès que la voie y est découverte ; la vue
  // déplacée ou zoomée à la main depuis (ni entière ni celle qu'on a posée) : on part d'elle
  const v = viewAnim ? viewAnim.to : S.view;
  if (S.fsFit && !fsUntouched(v, st)) S.fsFit = false;
  const to = keepSelVisible(S.fsFit ? fitView(st.width, st.height) : v, w, hh);
  fsAuto = to;
  if (Math.abs(to.tx - v.tx) > 0.5 || Math.abs(to.ty - v.ty) > 0.5 || Math.abs(to.s / v.s - 1) > 0.001) animateView(to, false);
}

// poignée du volet : glisser pour le régler en hauteur ; un toucher sans glisser le déplie ou le rabat
function fsGripDown(ev) {
  if (!fsNarrow()) return;
  ev.preventDefault();
  const y0 = ev.clientY, h0 = fsVoletH, g = ev.currentTarget;
  let moved = false;
  g.setPointerCapture(ev.pointerId);
  const move = e => { if (Math.abs(e.clientY - y0) > 4) moved = true; fsVoletH = h0 + y0 - e.clientY; fsVoletPlace(); };
  const up = () => {
    g.removeEventListener('pointermove', move); g.removeEventListener('pointerup', up); g.removeEventListener('pointercancel', up);
    if (!moved) { const zone = el.main.clientHeight - el.toolbar.offsetHeight - el.bar.offsetHeight; fsVoletH = h0 < zone * 0.6 ? zone : 0; fsVoletPlace(!fsVoletH); }
    fsKeepSel();
  };
  g.addEventListener('pointermove', move); g.addEventListener('pointerup', up); g.addEventListener('pointercancel', up);
}

// fiche courte : les champs suivent la voie choisie (sauf celui où l'on écrit)
function syncFsCard() {
  if (!el.fsCard || !S.fsCard) return;
  const r = selRoute(), off = !r || !!r.ext, a = document.activeElement, c = el.fsCardIn;
  for (const k of ['name', 'grade', 'length', 'status']) c[k].disabled = off;
  el.fsCard.classList.toggle('none', !r);
  const set = (inp, v) => { if (inp !== a) inp.value = v; };
  set(c.name, r ? r.name || '' : ''); set(c.grade, r ? r.grade || '' : '');
  set(c.length, r && r.length ? r.length : ''); set(c.status, r ? r.status || '' : '');
  c.grade.classList.toggle('bad', !!r && gradeState(r.grade) === 'bad');
  const two = r && !r.ext && fadeOf(effGrade(r)); // à cheval sur deux niveaux : liseré en dégradé, sous un bord transparent
  c.grade.style.borderLeftColor = two ? 'transparent' : r && !r.ext ? r.color || '' : '';
  c.grade.style.background = two ? `linear-gradient(var(--surface), var(--surface)) padding-box, linear-gradient(to top, ${r.color}, ${two}) border-box` : '';
}

// saisie dans la fiche courte : la voie change, et la fiche du panneau (s'il est ouvert) montre la même valeur
function fsCardEdit(k, v) {
  const r = selRoute(); if (!r || r.ext) return;
  if (k === 'grade') quickGrade(r, el.fsCardIn.grade).then(syncFsCard);
  else field(() => { r[k] = k === 'length' ? parseInt(v, 10) || 0 : v; });
  const f = $({ name: '#f-name', grade: '#f-grade', length: '#f-length', status: '#f-status' }[k]);
  if (f && f !== document.activeElement) f.value = k === 'length' ? (r.length || '') : r[k] || '';
}

// choix de la voie de la barre du bas, dans les deux modes (rendu avec la liste des voies)
function syncFsBar() {
  const i = S.routes.findIndex(r => r.id === S.sel);
  el.fsRoute.replaceChildren(h('option', { value: '' }, S.routes.length ? tr('Voie…') : tr('Aucune voie')),
    ...S.routes.map((r, j) => h('option', { value: j, selected: j === i },
      (r.num || '?') + ' · ' + (r.name || tr('(sans nom)')) + (r.line && r.line.points.length ? '' : ' ○'))));
  el.fsPrev.disabled = i <= 0;
  el.fsNext.disabled = !S.routes.length || i >= S.routes.length - 1;
  syncFsCard();
  // autre voie choisie, volet ouvert : elle glisse dans la partie découverte
  if (S.fsSide && S.fsShownSel !== S.sel) requestAnimationFrame(() => fsKeepSel());
  S.fsShownSel = S.sel;
}

// voie précédente (d = -1) ou suivante (+1) de la liste ; sans voie choisie : la première ou la dernière
function stepRoute(d) {
  if (!S.routes.length) return;
  const i = S.routes.findIndex(r => r.id === S.sel);
  const j = i < 0 ? (d > 0 ? 0 : S.routes.length - 1) : Math.max(0, Math.min(S.routes.length - 1, i + d));
  selectRoute(S.routes[j].id);
}

// Échap et Retour (application Android, voir topoBack) : une étape à la fois, du plus passager au plus durable :
// panneau d'outil, panneau complet (Tout), fiche courte (Infos), étalonnage / alignement, tracé en cours, saisie d'un numéro, autre outil, nœuds,
// voie, puis plein écran. false : rien à refermer (Retour quitte alors la page).
function stepBack() {
  if (S.field && !S.tool) return fieldBack();
  if (S.startDraw) { cancelStart(); return true; } // autre départ en cours : abandonné
  if (S.tool) { closeTool(true); return true; }
  if (S.fsSide) { setFsSide(false); return true; }
  if (S.fsCard) { setFsCard(false); return true; }
  if (el.photosPanel && !el.photosPanel.hidden) { showPhotos(false); return true; } // panneau Photos ouvert sur la photo
  if (S.calib || S.align) { leaveModes(); return true; }
  if (S.mode === 'draw') { finishDraw(true); return true; }
  if (S.buf) { setBuf(''); return true; }
  if (S.mode !== 'select') { setMode('select'); return true; }
  if (S.selPts.length) { setSelPts([]); S.selPt = null; renderSvg(); updateHint(); return true; }
  // téléphone : la feuille se referme d'abord ; sans voie choisie, la liste sous la photo est le point de départ
  if (phone() && !S.fs && sheetStop !== 'ferme' && !(hasHome() && sheetStop === 'apercu')) { setSheet(hasHome() ? 'apercu' : 'ferme'); return true; }
  if (S.sel != null) { deselect(); return true; }
  if (S.fs) { setFullscreen(false); return true; }
  return false;
}

function initView() {
  backHook = stepBack;
  initAnnotBox();
  renderFsBtn();
  // sortie par le navigateur (Échap, geste retour) ; entrée : l'écran change de taille après coup, on réajuste la photo
  document.addEventListener('fullscreenchange', () => { if (!document.fullscreenElement && S.fs && !S.field) setFullscreen(false); });
  document.addEventListener('focusout', () => { S.typing = false; });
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
    if (ev.shiftKey || (!ev.ctrlKey && Math.abs(ev.deltaX) > Math.abs(ev.deltaY))) {
      // Maj+molette, ou balayage horizontal du pavé tactile : défilement horizontal
      const d = (ev.deltaY || ev.deltaX) * (ev.deltaMode === 1 ? 16 : 1);
      stopViewAnim(); S.view.tx -= d; applyView(); scheduleSvg();
      return;
    }
    const r = el.stage.getBoundingClientRect();
    zoomAt(Math.exp(-ev.deltaY * (ev.deltaMode === 1 ? 0.05 : 0.0015)), ev.clientX - r.left, ev.clientY - r.top);
  }, { passive: false });
  // plein écran, panneau Infos, rotation de l'écran… : la vue se recadre (reframe)
  new ResizeObserver(() => reframe()).observe(el.stage);
  window.addEventListener('resize', () => fsVoletPlace());
  document.addEventListener('visibilitychange', () => { if (!document.hidden && S.needFit) fit(true); });
}
