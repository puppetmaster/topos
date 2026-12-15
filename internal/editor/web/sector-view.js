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
  placeCtxBar();
  photoResCheck();
}

// ----- résolution de la photo affichée -----
// La photo n'est pas chargée en pleine résolution (voir mediaAt) : le palier suit sa taille à l'écran, zoom compris,
// et monte quand on zoome (sans jamais redescendre pour la même photo : pas de rechargements en va-et-vient). La
// géométrie ne bouge pas : l'image remplit #world, qui garde les dimensions de l'original (p.w × p.h).
// Dimensions inconnues : l'original, dont naturalWidth donne alors la géométrie.
let photoRes = { id: null, tier: 0 }, photoResT = 0;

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
    const im = new Image();
    im.src = src.url;
    const swap = () => { const c = photo(); if (c && c.id === q.id && photoRes.id === q.id && photoRes.tier === src.tier) el.img.src = src.url; };
    (im.decode ? im.decode() : new Promise((ok, ko) => { im.onload = ok; im.onerror = ko; })).then(swap, () => {});
  }, 250);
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
  const ns = Math.max(Z_MIN, Math.min(Z_MAX, v.s * f));
  f = ns / v.s;
  v.tx = cx - (cx - v.tx) * f; v.ty = cy - (cy - v.ty) * f; v.s = ns;
  applyView(); scheduleZoomSvg();
}

function zoomBy(f) { const r = el.stage.getBoundingClientRect(); zoomAt(f, r.width / 2, r.height / 2); }


function setPhoto(id) {
  closeTool(); S.magnet = null; if (AN) { AN.finish(); AN.reset(); }
  S.photoId = id;
  S.refSel = null; S.align = false; S.calib = null;
  // la voie choisie le reste : sur cette photo, r.line est son tracé ici (null si elle n'y est pas encore tracée) ;
  // les nœuds choisis désignaient ceux de l'autre photo
  S.selPt = null; S.hoverPt = null; S.extendEnd = null;
  loadPhoto();
  renderAll();
}

function renderPhotoSel() {
  el.photoSel.replaceChildren(...S.photos.map((q, i) => h('option', { value: q.id, selected: q.id === S.photoId }, q.caption ? `${i + 1}. ${q.caption}` : `Photo ${i + 1} (${q.id})`)));
  el.photoBox.hidden = S.photos.length < 2;
}

function loadPhoto() {
  const p = photo();
  el.empty.hidden = !!p;
  renderPhotoSel();
  if (!p) { photoRes = { id: null, tier: 0 }; el.img.removeAttribute('src'); return; }
  S.W = p.w || 1000; S.H = p.h || 1000;
  sizeWorld();
  fit(); // le zoom d'ajustement choisit la résolution chargée
  const src = photoSrc(p);
  photoRes = { id: p.id, tier: src.tier };
  el.img.onload = () => {
    el.img.onload = null; // une résolution plus fine chargée ensuite ne refait pas l'ajustement
    if (!p.w) { S.W = el.img.naturalWidth; S.H = el.img.naturalHeight; sizeWorld(); applyRef(); }
    fit();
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
  return { key: String(r.id), points: r.line.points, nodes: r.line.nodes || [], label: r.line.label || null, grade: effGrade(r), grade_pos: r.line.grade_pos || null,
    name: r.line.name ? (r.name || '') : '', name_at: r.line.name_at || 0, name_side: r.line.name_side || '', name_size: r.line.name_size || 0,
    belays: r.line.belays, top: r.line.top || '', num: String(r.num), label_hint: badgeHint(r), warn: warned(r), ...pitchInput(r) };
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
  return S.routes.filter(r => r.line && r.line.photo === S.photoId && r.line.points.length >= 2).map(lineItem);
}

// clé d'une ligne pour la courbe : points + nœuds. Les segments reçus (ou calculés localement) ne servent qu'à
// une ligne dont la clé n'a pas changé depuis.
const lineKey = l => JSON.stringify([l.points, l.nodes || []]);

let layoutKeys = new Map(); // id de voie (texte) -> lineKey de la requête dont vient layout

function ensurePaths() {
  // pendant le glisser d'une poignée la courbe est calculée localement (S.local) : aucune requête
  if (S.dragHandle) return;
  if (inflight) { queued = true; return; }
  const lines = layoutItems();
  if (!lines.length) return;
  const text_scale = tscale(photo());
  const sig = JSON.stringify([S.photoId, S.W, S.H, lines, text_scale]);
  if (sig === layoutSig) return;
  const keys = new Map(lines.map(li => [li.key, lineKey(li)]));
  inflight = true;
  api('/api/smooth', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ w: S.W, h: S.H, lines, text_scale }) })
    .then(res => {
      if (S.dragHandle) return; // réponse périmée : un glisser de poignée a commencé entre-temps
      layout = new Map(Object.entries(res)); layoutKeys = keys; layoutSig = sig;
      if (S.local && keys.get(String(S.local.id)) === S.local.key) S.local = null;
    })
    .catch(e => toast('Lissage : ' + e.message, 'err'))
    .finally(() => { inflight = false; renderSvg(); if (queued) { queued = false; ensurePaths(); } });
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
  } catch (e) { toast('Lissage : ' + e.message, 'err'); return null; }
}

function polyD(l) { return 'M' + l.points.map(p => `${p[0] * S.W} ${p[1] * S.H}`).join(' L'); }

const segsD = segs => segs.map((q, i) => (i ? '' : `M${q.p0[0] * S.W} ${q.p0[1] * S.H} `) + `C${q.c1[0] * S.W} ${q.c1[1] * S.H} ${q.c2[0] * S.W} ${q.c2[1] * S.H} ${q.p1[0] * S.W} ${q.p1[1] * S.H}`).join(' ');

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
// du bas reçoit le choix de la voie et Annuler / Rétablir. L'API Fullscreen masque en plus les barres du navigateur et
// d'Android ; elle porte sur toute la page (pas seulement l'éditeur) pour que boîtes de dialogue, menus et messages,
// posés sur le corps de la page, restent visibles. Sans elle (refus, iOS), l'éditeur recouvre seul la fenêtre.
// Sortie : E, le bouton, ou la sortie du plein écran du navigateur (Échap, geste retour).
const fsIco = on => svgIco([sv('path', { d: on ? 'M6 2.5V6H2.5M13.5 6H10V2.5M10 13.5V10h3.5M2.5 10H6v3.5' : 'M2.5 6V2.5H6M10 2.5h3.5V6M13.5 10v3.5H10M6 13.5H2.5V10' })]);

function renderFsBtn() {
  const on = !!S.fs;
  el.fsBtn.setAttribute('aria-pressed', String(on));
  el.fsBtn.title = on ? 'Quitter le plein écran (E)' : 'Plein écran (E) : la photo seule, avec ses outils';
  el.fsBtn.setAttribute('aria-label', on ? 'Quitter le plein écran' : 'Plein écran');
  el.fsBtn.replaceChildren(fsIco(on));
}

function setFullscreen(on) {
  on = !!on;
  if (!!S.fs === on) return;
  S.fs = on; fsChanged = performance.now();
  el.editor.classList.toggle('sfs', on);
  if (!on) setFsSide(false);
  renderFsBtn(); syncFsBar();
  const d = document, root = d.documentElement;
  if (on && !d.fullscreenElement && root.requestFullscreen) root.requestFullscreen({ navigationUI: 'hide' }).catch(() => {});
  if (!on && d.fullscreenElement && d.exitFullscreen) d.exitFullscreen().catch(() => {});
  requestAnimationFrame(() => fit()); // la zone de la photo a changé de taille
}

const toggleFullscreen = () => setFullscreen(!S.fs);

// panneau des voies par-dessus la photo en plein écran (bouton Infos) : fiche de la voie choisie (nom, cotation,
// description…) et onglets du secteur ; la photo reste visible à côté (tablette) ou au-dessus (téléphone)
function setFsSide(on) {
  on = !!on && !!S.fs;
  S.fsSide = on;
  el.editor.classList.toggle('sfs-side', on);
  el.fsInfo.setAttribute('aria-pressed', String(on));
  if (on && S.tab !== 'routes') showTab('routes');
}
const toggleFsSide = () => setFsSide(!S.fsSide);
let fsChanged = -1e9; // instant du dernier passage en plein écran ou retour (réajustements de la photo)

// choix de la voie de la barre du plein écran (rendu avec la liste des voies)
function syncFsBar() {
  if (!S.fs) return;
  const i = S.routes.findIndex(r => r.id === S.sel);
  el.fsRoute.replaceChildren(h('option', { value: '' }, S.routes.length ? 'Voie…' : 'Aucune voie'),
    ...S.routes.map((r, j) => h('option', { value: j, selected: j === i },
      (r.num || '?') + ' · ' + (r.name || '(sans nom)') + (r.line && r.line.points.length ? '' : ' ○'))));
  el.fsPrev.disabled = i <= 0;
  el.fsNext.disabled = !S.routes.length || i >= S.routes.length - 1;
}

// voie précédente (d = -1) ou suivante (+1) de la liste ; sans voie choisie : la première ou la dernière
function stepRoute(d) {
  if (!S.routes.length) return;
  const i = S.routes.findIndex(r => r.id === S.sel);
  const j = i < 0 ? (d > 0 ? 0 : S.routes.length - 1) : Math.max(0, Math.min(S.routes.length - 1, i + d));
  selectRoute(S.routes[j].id);
}

function initView() {
  // Retour (application Android, voir topoBack) : comme Échap, une étape à la fois, du plus passager au plus durable :
  // panneau d'outil, panneau Infos, étalonnage / alignement, tracé en cours, autre outil, nœuds, voie, puis plein écran.
  backHook = () => {
    if (S.tool) { closeTool(true); return true; }
    if (S.fsSide) { setFsSide(false); return true; }
    if (S.calib || S.align) { leaveModes(); return true; }
    if (S.mode === 'draw') { finishDraw(true); return true; }
    if (S.mode !== 'select') { setMode('select'); return true; }
    if (S.buf) { setBuf(''); return true; }
    if (S.selPts.length) { setSelPts([]); S.selPt = null; renderSvg(); updateHint(); return true; }
    if (S.sel != null) { deselect(); return true; }
    if (S.fs) { setFullscreen(false); return true; }
    return false;
  };
  renderFsBtn();
  // sortie par le navigateur (Échap, geste retour) ; entrée : l'écran change de taille après coup, on réajuste la photo
  document.addEventListener('fullscreenchange', () => { if (!document.fullscreenElement && S.fs) setFullscreen(false); else { fsChanged = performance.now(); requestAnimationFrame(() => fit()); } });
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
      S.view.tx -= d; applyView(); scheduleSvg();
      return;
    }
    const r = el.stage.getBoundingClientRect();
    zoomAt(Math.exp(-ev.deltaY * (ev.deltaMode === 1 ? 0.05 : 0.0015)), ev.clientX - r.left, ev.clientY - r.top);
  }, { passive: false });
  // entrée et sortie du plein écran : Android change la taille de l'écran en plusieurs fois ; la photo est réajustée à chacune
  // (sinon elle reste placée pour une taille intermédiaire, hors de la vue : écran noir)
  new ResizeObserver(() => { if (S.needFit || performance.now() - fsChanged < 1500) fit(); else scheduleSvg(); }).observe(el.stage);
  document.addEventListener('visibilitychange', () => { if (!document.hidden && S.needFit) fit(); });
}
