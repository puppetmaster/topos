'use strict';
/* Éditeur de secteur : état partagé (S), enregistrement automatique et historique annuler / rétablir.
   Fragment de la fermeture historique d'editorPage : ces déclarations sont de portée globale (partagées par les
   scripts de l'éditeur, voir DESIGN.md) ; les instructions s'exécutent dans initState(), appelée par editorPage()
   dans l'ordre des fichiers. */

// le secteur ouvert (renseignés par editorPage, edit.js) et son contenu tel que le serveur l'a donné
let site, slug, API, data;
const siteName = () => (siteOf(site) || { name: site }).name;
const titleOf = dirty => setTitle(dirty, S.name, siteName());

let S, AS, guardLeave, app;

// ----- état -----
let uid = 1;

// Tracés d'une voie : r.lines les garde tous (un par photo, le principal d'abord, comme line puis lines dans le YAML).
// r.line est le tracé de la photo affichée (S.photoId), null si la voie n'y est pas tracée : le code qui travaille sur
// la photo affichée n'a pas à connaître les autres. L'écrire remplace (ou ajoute) le tracé de sa photo ; null retire
// celui de la photo affichée. Les autres photos : r.lines, ou withPhoto().
const RouteProto = {
  get line() { return (this.lines || []).find(l => l.photo === S.photoId) || null; },
  set line(v) {
    const ls = this.lines || (this.lines = []);
    if (v == null) { const i = ls.findIndex(l => l.photo === S.photoId); if (i >= 0) ls.splice(i, 1); return; }
    if (!v.photo) v.photo = S.photoId;
    const i = ls.findIndex(l => l.photo === v.photo);
    if (i >= 0) ls[i] = v; else ls.push(v);
  },
};
// voie de l'éditeur : prototype RouteProto ; un champ « line » (objet littéral, voie du serveur) passe dans lines
// identifiant caché d'une voie neuve (model.Route.ID) ; les autres ont le leur, donné par le serveur
const newRouteUID = () => 'v' + Array.from(crypto.getRandomValues(new Uint8Array(11)), x => 'abcdefghijklmnopqrstuvwxyz234567'[x & 31]).join('');
function mkRoute(o) {
  const own = Object.prototype.hasOwnProperty.call(o, 'line') ? o.line : undefined;
  if (own !== undefined) delete o.line;
  Object.setPrototypeOf(o, RouteProto);
  if (!Array.isArray(o.lines)) o.lines = [];
  if (own) o.lines.unshift(own);
  return o;
}
// photos sur lesquelles la voie est tracée (au moins 2 points), dans l'ordre des photos du secteur
const tracedPhotos = r => S.photos.filter(p => (r.lines || []).some(l => l.photo === p.id && l.points.length >= 2)).map(p => p.id);

// Tracé déduit (miroir de model.Sector.DerivedLine) : une voie pas tracée sur la photo affichée, mais sur un zoom
// découpé dans celle-ci (photo.zoom.of), y a son tracé reporté par calcul (points seulement) ; null sinon.
function derivedLine(r) {
  if (r.line) return null;
  for (const p of S.photos) {
    const z = p.zoom;
    if (!z || z.of !== S.photoId) continue;
    const l = (r.lines || []).find(x => x.photo === p.id && x.points.length >= 2);
    if (l) { const [x, y, w, hh] = z.rect; return { zoom: p.id, style: l.style, points: l.points.map(q => [x + q[0] * w, y + q[1] * hh]) }; }
  }
  return null;
}

// Sous-secteurs (miroir de model.Sector.Parts) : une photo nommée (part) est la vue d'une zone ; une voie est dans
// chaque zone dont une photo porte son tracé, sinon elle suit la voie qui la précède (la première zone en tête).
// Renvoie [{ name, photos: [id], routes: Set(id) }] dans l'ordre des photos ; [] si aucune photo n'est nommée.
function sectorParts() {
  const parts = [], byName = new Map(), byPhoto = new Map();
  for (const p of S.photos) {
    const n = (p.part || '').trim();
    if (!n) continue;
    if (!byName.has(n)) { byName.set(n, parts.length); parts.push({ name: n, photos: [], routes: new Set() }); }
    parts[byName.get(n)].photos.push(p.id);
    byPhoto.set(p.id, byName.get(n));
  }
  if (!parts.length) return parts;
  let last = 0;
  for (const r of S.routes) {
    const on = [...new Set(tracedPhotos(r).filter(id => byPhoto.has(id)).map(id => byPhoto.get(id)))];
    if (on.length) last = Math.max(...on); else on.push(last);
    for (const n of on) parts[n].routes.add(r.id);
  }
  return parts;
}
// exécute fn avec la photo pid comme photo affichée (r.line désigne alors les tracés de pid), sans rien redessiner
function withPhoto(pid, fn) {
  const old = S.photoId; S.photoId = pid;
  try { return fn(); } finally { S.photoId = old; }
}

const setSelPts = arr => { S.selPts = [...new Set(arr)].sort((a, b) => a - b); };

const pref = (k, v) => { try { localStorage.setItem('topo.edit.' + k, v ? '1' : '0'); } catch (e) { /* ignoré */ } };

const WARN_MAX = 200, WARN_COLOR = '#b3001b';

const grades = new Map(); // cotation -> {band,color,text}
const gradesLate = new Set(); // cotations dont la vérification a échoué faute de réseau (relancée : sector-list.js)

// dernière géométrie calculée par le serveur pour la photo affichée : id de voie -> {d, grade_pos}
let layout = new Map(), layoutSig = '';

let inflight = false, queued = false;

// annotations libres de la photo courante (outil Annoter) : contrôleur partagé (annot.js)
let AN = null;
const annotList = () => { const p = photo(); if (!p.annotations) p.annotations = []; return p.annotations; };
const annotAsk = async (title, value) => { const r = await dialog({ title, confirm: tr('Poser'), fields: [{ label: tr('Texte'), value, maxlength: ANNOT_TEXT_MAX }], valid: v => !!v[0].trim() }); return r ? r[0] : null; };
const annotPanelSync = () => { if (el.annotPanel && AN) { const one = S.annotOne && AN.sels.length === 1; el.annotPanel.replaceChildren(one ? AN.card(() => { S.annotOne = false; syncMode(); annotPanelSync(); }) : AN.panel()); el.panelTitle.annots.previousElementSibling.hidden = one; el.panelTitle.annots.textContent = one ? AN.kindOf() : tr('Annotations'); } };
// police d'un texte d'annotation arrivée (annot.js) : redessiner, sans rien marquer comme modifié
document.addEventListener('annot-font', () => { if (S && photo()) renderSvg(); });
const annotC = () => AN || (AN = annotController({
  list: annotList,
  commit: () => pushHistory(),
  changed: full => { renderSvg(); if (full) { syncMode(); annotPanelSync(); annotAfter(); } else updateHint(); AS.touch(); },
  norm: ev => toNorm(ev),
  ask: annotAsk,
  // aimant : nœuds des voies de la photo (M maintenu : suspendu, comme pour les tracés)
  snapPts: () => S.hideLines ? [] : S.routes.concat(borders()).flatMap(r => (r.line ? r.line.points : [])),
  noSnap: () => !!S.noMagnet,
  routes: { hidden: () => !!S.hideLines, toggle: () => { toggleHideLines(); annotPanelSync(); } },
}));


// les références reçues du serveur reçoivent un identifiant local (rid) ; S.refOrig garde leur position dans le YAML
function wrapPhotos(photos) {
  return photos.map(p => ({
    ...p,
    references: (p.references || []).map((r, i) => {
      const rid = uid++;
      S.refOrig.set(rid, i);
      return { rid, file: r.file, label: r.label || '', url: r.url, w: r.w, h: r.h, opacity: r.opacity, transform: r.transform.slice() };
    }),
  }));
}

const wrapPitches = (pitches, orig) => (pitches || []).map(pi => {
  const pid = uid++;
  if (orig) orig.set(pid, pi.orig);
  if (pi.color) grades.set(pi.grade, { band: pi.band, color: pi.color, text: pi.text, rank: pi.rank, fade: pi.fade, fade_band: pi.fade_band });
  return { pid, grade: pi.grade, length: pi.length || 0, bolts: pi.bolts || 0, name: pi.name || '', description: pi.description || '', band: pi.band, color: pi.color, text: pi.text };
});

function loadFrom(d) {
  S.name = d.name; S.description = d.description; S.mtime = d.mtime; S.file = d.file;
  HIST.path = d.path || ''; HIST.beforeRestore = () => AS.flush(); // historique : ce secteur, enregistré d'abord
  S.approach = d.approach || ''; S.orientation = d.orientation || ''; S.pdfLayout = d.pdf_layout || 'auto'; S.pdfPhotos = d.pdf_photos || 'auto';
  S.pageBreaks = (d.page_breaks || []).join(', '); // « Sauts de page avant les voies » : numéros séparés par des virgules
  S.foot = S.footOk = geoText(d.foot); S.near = [{ ...d.site_parking, label: tr('Parking') }, { ...d.site_foot, label: tr('Pied de la falaise') }];
  S.warning = d.warning || ''; S.siteWarning = d.site_warning || '';
  S.choiceZone = d.choice_zone || null; // zone nette imprimée du zoom des fiches (mm), pour les proportions du cadre
  S.illOrig = new Map(); S.pitchOrig = new Map();
  S.illustrations = d.illustrations.map((il, i) => { const iid = uid++; S.illOrig.set(iid, i); return { iid, file: il.file, caption: il.caption || '', credit: il.credit || '', place: il.place || 'auto', route: il.route || '', width: il.width || 0, side: il.side === 'left' ? 'left' : 'right', url: il.url, w: il.w, h: il.h }; });
  S.refOrig = new Map(); S.photos = wrapPhotos(d.photos);
  S.refSel = null; S.align = false; S.calib = null;
  S.origById = new Map();
  S.routes = d.routes.map((r, i) => {
    const id = uid++;
    S.origById.set(id, i);
    if (r.grade) grades.set(r.grade, { rank: (grades.get(r.grade) || {}).rank, band: r.band, color: r.color, text: r.text, fade: r.fade, fade_band: r.fade_band }); // grande voie sans cotation : la couleur vient des longueurs
    return mkRoute({ id, num: r.num, name: r.name, grade: r.grade, description: r.description, warning: r.warning || '', openers: r.openers, status: r.status, length: r.length, pitches: wrapPitches(r.pitches, S.pitchOrig), band: r.band, color: r.color, text: r.text,
      lines: [r.line, ...(r.lines || [])].filter(Boolean), choice: r.choice || null, autoFrame: r.auto_frame || null });
  });
  linkFrom();
  S.abbr = d.abbr || ''; S.short = d.short || '?'; S.neighbors = d.neighbors || [];
  S.borders = (d.borders || []).map(mkBorder);
}

// ----- voies des secteurs voisins (borders) -----
// Objets voie (mkRoute) gardés à part dans S.borders : les outils de tracé les trouvent par route(id), mais ni la
// liste, ni la numérotation, ni l'enregistrement des voies ne les voient. ext : { sector, route, sectorName } ; num :
// le numéro de la pastille, préfixé de l'abréviation du secteur voisin (« M4 »).
function mkBorder(b) {
  if (b.grade && b.color) grades.set(b.grade, { rank: (grades.get(b.grade) || {}).rank, band: b.band, color: b.color, text: b.text, fade: b.fade, fade_band: b.fade_band });
  return mkRoute({ id: uid++, num: b.num || b.route, name: b.name || '', grade: b.grade || '', description: '', warning: '', openers: [], status: '', length: 0, pitches: [],
    band: b.band, color: b.color, text: b.text, ext: { sector: b.sector, route: b.route, sectorName: b.sector_name || b.sector }, lines: b.line ? [b.line] : [] });
}
const borders = () => S.borders || [];

// départ et arrivée commune : on retient aussi l'identifiant (interne) de la voie de référence, pour suivre ses
// changements de numéro
function linkFrom() {
  for (const r of S.routes) {
    for (const l of r.lines) {
      for (const f of [l.from, l.join]) if (f) { const ref = S.routes.find(x => String(x.num) === String(f.route)); if (ref) f.rid = ref.id; }
    }
  }
}


const photoPayload = p => ({
  id: p.id,
  caption: p.caption || '', credit: p.credit || '', no_title: !!p.no_title, part: (p.part || '').trim(),
  overlay: p.overlay || '',
  pdf_side: p.pdf_side || '',
  text_scale: tscale(p),
  line_style: p.line_style || {},
  annotations: annotClean(p.annotations),
  ...schemaPayload(p),
  references: p.references.map(r => ({
    orig: S.refOrig.has(r.rid) ? S.refOrig.get(r.rid) : -1,
    file: r.file, label: r.label, opacity: r.opacity, transform: r.transform,
  })),
});

// nombre borné (valeur vide ou illisible : def) ; 2 décimales
const clampNum = (v, lo, hi, def) => { const x = parseFloat(v); return Number.isFinite(x) ? Math.round(Math.min(hi, Math.max(lo, x)) * 100) / 100 : def; };
// largeur voulue d'une illustration dans le PDF, en % de la largeur utile (model.IllustrationWidth*)
// 0 (ILL_W_DEF, clé absente) : la largeur d'une colonne de la liste ; ILL_W_COL : cette largeur, environ, en % de la
// page (point de départ des flèches et des poignées) ; le gabarit aimante à la colonne une largeur de 42 à 54 %
const ILL_W_MIN = 10, ILL_W_MAX = 100, ILL_W_DEF = 0, ILL_W_COL = 49;
const illIsCol = w => !w || (w > ILL_W_COL * 0.85 && w < ILL_W_COL * 1.12);
const illWidthPct = il => il.width || ILL_W_COL;
// « 3, 7 » -> ["3", "7"] (doublons et vides écartés ; le serveur vérifie les numéros)
const pageBreakList = t => [...new Set(String(t || '').split(/[\s,;]+/).filter(Boolean))];

const payload = () => (syncFrom(), {
  name: S.name, description: S.description, approach: S.approach, orientation: S.orientation, foot: geoBody(geoErr(S.foot) ? S.footOk : S.foot), pdf_layout: S.pdfLayout === 'auto' ? '' : S.pdfLayout, pdf_photos: S.pdfPhotos === 'auto' ? '' : S.pdfPhotos, page_breaks: pageBreakList(S.pageBreaks), warning: S.warning,
  routes: S.routes.map(r => ({
    orig: S.origById.has(r.id) ? S.origById.get(r.id) : -1,
    uid: r.uid || '', num: r.num, name: r.name, grade: r.grade, description: r.description, warning: r.warning || '', openers: r.openers,
    status: r.status, length: r.length || 0, line: r.lines[0] || null, lines: r.lines.slice(1),
    // voie choisie : toujours envoyée (draws 0 : retirée) ; le cadre réglé, sinon aucun (automatique)
    choice: r.choice ? { draws: r.choice.draws, why: r.choice.why || '', crux: r.choice.crux || '', tips: r.choice.tips || '', frame: r.choice.frame || null } : { draws: 0 },
    pitches: (r.pitches || []).map(pi => ({ orig: S.pitchOrig.has(pi.pid) ? S.pitchOrig.get(pi.pid) : -1, grade: pi.grade, length: pi.length || 0, bolts: pi.bolts || 0, name: pi.name || '', description: pi.description || '' })),
  })),
  abbr: S.abbr || '',
  borders: borders().map(b => ({ sector: b.ext.sector, route: b.ext.route, line: b.lines[0] || null })),
  photos: S.photos.map(photoPayload),
  photo_order: S.photos.map(p => p.id),
  illustrations: S.illustrations.map(il => ({ orig: S.illOrig.has(il.iid) ? S.illOrig.get(il.iid) : -1, file: il.file, caption: il.caption, credit: il.credit, place: il.place || 'auto', route: il.place === 'auto' ? il.route || '' : '', width: il.width ? clampNum(il.width, ILL_W_MIN, ILL_W_MAX, ILL_W_COL) : 0, side: il.side === 'left' ? 'left' : '' })),
});

// facteurs de taille du texte de la photo (1 par défaut), arrondis comme le serveur
const r2 = x => Math.round(x * 100) / 100;

const tscale = p => { const t = p.text_scale || {}; return { grade: r2(t.grade || 1), name: r2(t.name || 1), badge: r2(t.badge || 1) }; };

// facteurs effectifs : thème (topo.text) × photo
const effScale = (p, k) => ((topo.text && topo.text[k]) || 1) * (p ? tscale(p)[k] : 1);

// vue d'ensemble (miroir de model.Sector.IsOverview) : une autre photo du secteur en est un zoom
const isOverview = id => S.photos.some(x => x.zoom && x.zoom.of === id && x.zoom.rect);

// style effectif d'un tracé (render.EffLineStyle) : épaisseur = thème (topo.lines) × photo
// (line_style) × tracé (line.style) ; trait et liseré du niveau le plus précis ; sur une vue
// d'ensemble, tirets sauf trait choisi sur la photo ou le tracé ; un projet sans trait choisi
// sur son tracé reste en pointillés
function effLineStyle(r, p) {
  let w = 1, dash = 'solid', halo = 'auto';
  const own = r.line && r.line.style, ov = !!(p && isOverview(p.id));
  for (const [i, s] of [topo.lines, p && p.line_style, own].entries()) {
    if (i === 1 && ov) dash = 'dashed'; // vue d'ensemble : tirets, sauf trait choisi sur la photo ou le tracé
    if (!s) continue;
    w *= s.width || 1;
    if (s.dash) dash = s.dash;
    if (s.halo) halo = s.halo;
  }
  if (r.status === 'project' && !(own && own.dash)) dash = 'dotted';
  return { w: Math.max(0.3, Math.min(3, w)), dash, halo };
}

// ----- enregistrement automatique : ce qui s'écrit, et quand (voir autosave.js) -----
// clé de comparaison : ce qui serait écrit, sans les positions dans le fichier (orig), qui changent à chaque enregistrement
const keyOf = p => JSON.stringify(p, (k, v) => (k === 'orig' ? undefined : v));

const gradeState = g => { g = (g || '').trim(); if (!g) return 'ok'; const c = grades.get(g); return !c ? 'checking' : c.valid === false ? 'bad' : 'ok'; };

// L'état courant, où les parties qui ne peuvent pas s'enregistrer maintenant (tracé à un seul point, cotation illisible,
// texte trop long…) gardent leur dernière valeur enregistrée : le reste s'écrit, jamais un état invalide.
function snapshot() {
  const full = payload(), probs = [], sv = S.savedP, pitchSubst = [];
  const savedRoute = r => (r.orig >= 0 && sv.routes[r.orig]) || null;
  const routes = full.routes.map((r, i) => {
    let out = r; const sr = savedRoute(r), lab = tr('voie {0}', r.num);
    const fix = (patch, why) => { out = { ...out, ...patch }; probs.push(why); };
    if ([r.line, ...r.lines].some(l => l && l.points.length === 1)) fix({ line: sr ? sr.line : null, lines: sr ? sr.lines : [] }, tr('le tracé de la ') + lab + tr(' n\'a qu\'un point (il en faut 2 au moins)'));
    const gs = gradeState(r.grade);
    if (gs !== 'ok') fix({ grade: sr ? sr.grade : '' }, gs === 'bad' ? tr('cotation illisible « {0} » ({1})', r.grade, lab) : gradesLate.has(r.grade.trim()) ? tr('cotation non vérifiée : serveur injoignable ({0})', lab) : tr('cotation de la ') + lab + tr(' en cours de vérification'));
    if ((r.warning || '').length > WARN_MAX) fix({ warning: sr ? sr.warning : '' }, tr('interdiction trop longue ({0} : {1} signes au plus)', lab, WARN_MAX));
    if (r.pitches.some(pi => !pi.grade.trim() || gradeState(pi.grade) !== 'ok')) {
      pitchSubst[i] = true;
      fix({ pitches: sr ? sr.pitches.map((pi, j) => ({ ...pi, orig: j })) : [] }, tr('cotation illisible dans une longueur (') + lab + ')');
    }
    return out;
  });
  // voie voisine à un seul point : son dernier tracé enregistré (ou rien)
  const borderList = full.borders.map(b => (b.line && b.line.points.length < 2
    ? ((sv.borders || []).find(x => x.sector === b.sector && x.route === b.route) || { ...b, line: null }) : b));
  const body = { ...full, routes, borders: borderList };
  if (!full.name.trim()) { body.name = sv.name; probs.push(tr('le nom du secteur est vide')); }
  if (full.warning.length > WARN_MAX) { body.warning = sv.warning; probs.push(tr('interdiction du secteur trop longue ({0} signes au plus)', WARN_MAX)); }
  return {
    key: keyOf(body), body, problems: probs, pitchSubst,
    // l'état tel qu'envoyé : l'utilisateur continue à modifier pendant la requête, les positions dans le fichier s'en déduisent
    ids: S.routes.map(r => r.id), pitchIds: S.routes.map(r => (r.pitches || []).map(pi => pi.pid)),
    illIds: S.illustrations.map(il => il.iid), refIds: S.photos.map(p => p.references.map(rf => rf.rid)),
  };
}

async function send(snap, o) {
  S.sending = true; S.seq++;
  try {
    const body = JSON.stringify({ mtime: S.mtime, ...snap.body });
    const res = await api(API, { method: 'POST', headers: { 'Content-Type': 'application/json' }, keepalive: Autosave.keepalive(o, body), body });
    S.origById = new Map();
    res.routes.forEach((sr, i) => {
      const id = snap.ids[i]; if (id == null) return;
      S.origById.set(id, i);
      grades.set(sr.grade, { rank: (grades.get(sr.grade) || {}).rank, band: sr.band, color: sr.color, text: sr.text, fade: sr.fade, fade_band: sr.fade_band, valid: true });
      const cr = route(id);
      if (cr) Object.assign(cr, { band: sr.band, color: sr.color, text: sr.text });
      if (snap.pitchSubst[i]) return; // longueurs non écrites : leurs positions dans le fichier n'ont pas changé
      snap.pitchIds[i].forEach((pid, j) => {
        S.pitchOrig.set(pid, j);
        const pi = cr && cr.pitches.find(x => x.pid === pid), sp = sr.pitches[j];
        if (pi && sp) Object.assign(pi, { band: sp.band, color: sp.color, text: sp.text });
      });
    });
    S.illOrig = new Map(snap.illIds.map((iid, i) => [iid, i]));
    S.refOrig = new Map(); snap.refIds.forEach(rids => rids.forEach((rid, i) => S.refOrig.set(rid, i)));
    for (const ts of topo.sectors) if (ts.site === site && ts.slug === slug) ts.name = res.name;
    const sts = mySite(), sec = sts && sts.sectors.find(x => x.slug === slug); if (sec) sec.name = res.name;
    S.mtime = res.mtime;
    // une copie : payload() reprend les objets de tracé eux-mêmes, que l'édition modifie sur place (removePoint…) ; le
    // dernier état enregistré, qui sert de repli à snapshot(), ne doit pas les suivre
    S.savedP = structuredClone(snap.body); S.savedKey = snap.key;
    if (el.banner) el.banner.replaceChildren();
    if (res.issues && res.issues.length) toast(tr('Attention : ') + res.issues.slice(0, 3).join(' ; '), 'warn');
    renderList(); renderSvg();
    pdfThumbSchedule(); // l'aperçu du PDF montre le secteur enregistré
    setTimeout(maybeMontage, 0); // sous-secteurs sans vue d'ensemble : la vue assemblée se (re)fait
  } finally { S.sending = false; S.seq++; }
}


// bande « ? » : couleurs de repli des voies sans cotation connue (fournies par le thème)
const unknownBand = () => topo.bands.find(b => b.key === '?') || { color: '#cccccc', text: '#000000' };


const route = id => S.routes.find(r => r.id === id) || borders().find(r => r.id === id) || null;

const selRoute = () => route(S.sel);

const photo = () => S.photos.find(p => p.id === S.photoId) || null;


// ----- historique -----
const snap = () => JSON.stringify({ name: S.name, description: S.description, approach: S.approach, orientation: S.orientation, foot: S.foot, footOk: S.footOk, pdfLayout: S.pdfLayout, pdfPhotos: S.pdfPhotos, pageBreaks: S.pageBreaks, warning: S.warning, routes: S.routes, borders: borders(), abbr: S.abbr, sel: S.sel, photos: S.photos, illustrations: S.illustrations });

function restore(js) {
  const d = JSON.parse(js);
  S.name = d.name; S.description = d.description; S.approach = d.approach; S.orientation = d.orientation; S.foot = d.foot || ''; S.footOk = d.footOk || ''; S.pdfLayout = d.pdfLayout || 'auto'; S.pdfPhotos = d.pdfPhotos || 'auto'; S.pageBreaks = d.pageBreaks || ''; S.warning = d.warning || ''; S.routes = d.routes.map(mkRoute); S.borders = (d.borders || []).map(mkRoute); S.abbr = d.abbr || ''; S.illustrations = d.illustrations;
  // le fichier image d'une photo (remplacement) n'est pas annulable : on garde l'actuel
  S.photos = d.photos.map(rp => { const cur = S.photos.find(q => q.id === rp.id); return cur ? { ...rp, file: cur.file, url: cur.url, w: cur.w, h: cur.h } : rp; });
  S.refKey = null;
  S.sel = route(d.sel) ? d.sel : null;
  if (!S.routes.some(r => (r.pitches || []).some(p => p.pid === S.pitchSel))) S.pitchSel = null;
  S.selPt = null; S.hoverPt = null; S.magnet = null; closeTool(); if (AN) AN.reset();
  if (!photo()) { S.photoId = S.photos[0] ? S.photos[0].id : null; S.refSel = null; S.align = false; S.calib = null; loadPhoto(); } else renderPhotoSel();
  renderAll();
  annotPanelSync(); syncSchema();
}

function pushHistory() {
  S.undo.push(snap());
  if (S.undo.length > 300) {
    // tracé en cours depuis le bas de la pile : on garde l'état d'avant le tracé (S.undo[0]) et on oublie le plus ancien
    // point posé, sans quoi la séance réduite par squashDraw ramènerait à un tracé à moitié fait
    if (S.drawMark === 0) S.undo.splice(1, 1);
    else { S.undo.shift(); if (S.drawMark) S.drawMark--; }
  }
  S.redo = [];
  updateStatus();
}

function undo() {
  if (!S.undo.length) return toast(tr('Rien à annuler'));
  S.redo.push(snap()); restore(S.undo.pop());
  if (S.drawMark != null && S.drawMark > S.undo.length) S.drawMark = S.undo.length; // à la chaîne : tracé précédent défait
}

function redo() {
  if (!S.redo.length) return toast(tr('Rien à rétablir'));
  S.undo.push(snap()); restore(S.redo.pop());
}

function initState() {
  S = {
    site, slug, mtime: data.mtime, name: '', description: '', approach: '', orientation: '', foot: '', footOk: '', near: [], warning: '', siteWarning: '', photos: data.photos, illustrations: [], routes: [], file: data.file, choiceZone: null,
    photoId: null, sel: null, selPts: [], hoverPt: null,
    magnetOn: true, noMagnet: false, magnet: null, moveTogether: true, tool: null, chain: false, chainDone: null, startDraw: null,
    // outil de la photo : select (défaut) | draw (Tracer) | belay (Relais) | annot (Annoter) | schema (Schéma) ; belayPick : type posé par l'outil Relais ('' = défaut du thème)
    mode: 'select', belayPick: '', adv: false, more: false, insHover: null, extendEnd: null, lastAdd: null, sending: false, seq: 0,
    view: { s: 1, tx: 0, ty: 0 }, undo: [], redo: [], origById: new Map(), savedP: null, savedKey: '',
    // références : sélection et affichage = interface seulement ; opacité, calage, ajout/retrait = données (historique, enregistrement)
    refOrig: new Map(), illOrig: new Map(), pitchOrig: new Map(), pitchSel: null, bw: new Map(), refSel: null, refVisible: true, refCompare: false, align: false, calib: null, refKey: null, refT: 0, ptr: null,
    belayDefault: data.belay_default || 'relais', pitchPieces: data.pitch_pieces !== false, pitchHalo: data.pitch_halo || null, belayTypes: (data.belay_types || []).map(b => ({ ...b, label: tr(b.label) })), pdfPage: data.pdf_page || {}, titleFont: data.title_font || null,
    hideLines: false, drawnNew: null, drawMark: null, local: null, dragHandle: false, filter: '', part: '', tab: 'routes', buf: '', bufTimer: 0, space: false, typing: false, W: 1, H: 1,
  };
  // S.selPts : indices (triés) des nœuds sélectionnés de la voie sélectionnée. S.selPt (un seul nœud, ou null s'il y en a 0
  // ou plusieurs) reste l'interface historique : l'écrire remplace la sélection par ce seul nœud.
  Object.defineProperty(S, 'selPt', {
    get() { return this.selPts.length === 1 ? this.selPts[0] : null; },
    set(v) { this.selPts = v == null ? [] : [v]; },
  });
  try { S.magnetOn = localStorage.getItem('topo.edit.magnet') !== '0'; } catch (e) { /* stockage indisponible : actif */ }
  try { S.chain = localStorage.getItem('topo.edit.chain') === '1'; } catch (e) { /* stockage indisponible : désactivé */ }
  try { S.onphoto = localStorage.getItem('topo.edit.onphoto') === '1'; S.quick = localStorage.getItem('topo.edit.quick') === '1'; } catch (e) { /* stockage indisponible : repliés */ }
  loadFrom(data);
  S.savedP = structuredClone(payload()); S.savedKey = keyOf(S.savedP); // copie : voir send()
  AS = Autosave.create({
    snapshot, saved: () => S.savedKey, send,
    onState: i => { if (el.status) { setStatus(el.status, i.state, i.text); titleOf(i.state !== 'ok'); } },
    onConflict: () => showConflict(),
  });
  guardLeave = Autosave.guardFor(AS, tr('de ce secteur'));
  S.photoId = (() => {
    const first = S.routes.map(r => r.lines.find(l => S.photos.some(p => p.id === l.photo))).find(Boolean);
    return first ? first.photo : (S.photos[0] && S.photos[0].id) || null;
  })();

  // ----- DOM -----
  app = $('#app');
}
