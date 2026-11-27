'use strict';
/* Éditeur de secteur : outils de la photo, actions sur les voies, renumérotation automatique et actions sur les points.
   Fragment de la fermeture historique d'editorPage : ces déclarations sont de portée globale (partagées par les
   scripts de l'éditeur, voir DESIGN.md) ; les instructions s'exécutent dans initTools(), appelée par editorPage()
   dans l'ordre des fichiers. */

function syncMode() {
  const r = selRoute(), n = r && r.line ? r.line.points.length : 0;
  for (const t of TOOLS) { const b = el.toolBtns[t.id]; b.setAttribute('aria-pressed', String(S.mode === t.id)); b.disabled = !photo(); }
  for (const [m, c] of Object.entries(cursorOf)) el.stage.classList.toggle(c, S.mode === m);
  el.finishBtn.disabled = n < 2; el.finishBtn.title = n < 2 ? 'Posez au moins 2 points (pied, puis sommet)' : 'Terminer le tracé (Entrée)';
  const t = S.belayPick || S.belayDefault;
  el.belayMenu.replaceChildren(sv('svg', { class: 'belayico', width: 18, height: 18, viewBox: '0 0 22 22', 'aria-hidden': 'true' }, belaySymbol(t, 1, 1, 20)), h('span', null, 'Type : ' + belayLabel(t) + ' ▾'));
  el.toolExtra.replaceChildren(...(S.mode === 'draw' ? [n ? el.restartBtn : null, el.finishBtn] : S.mode === 'belay' ? [el.belayMenuBox] : S.mode === 'annot' && photo() ? [annotC().toolbar()] : []).filter(Boolean));
  updateHint();
}

// Un seul point posé est un tracé en cours : quand on quitte l'outil Tracer, il est retiré (annulable)
function dropLonePoint() {
  const r = selRoute();
  if (S.mode !== 'draw' || !r || !r.line || r.line.points.length !== 1) return;
  pushHistory(); r.line = null; S.selPt = null; renderForm(); renderList();
}

function setMode(m) {
  if (m === S.mode) { if (m !== 'select') setMode('select'); return; }
  closeTool();
  dropLonePoint();
  if (S.mode === 'annot' && AN) { AN.finish(); AN.reset(); }
  S.mode = m; S.magnet = null; S.hoverPt = null; S.insHover = null; S.lastAdd = null; S.extendEnd = null;
  if (S.align || S.calib) { S.align = false; S.calib = null; refChanged(); }
  syncMode(); renderSvg(); renderForm(); syncGuide();
  if (m === 'draw' && !selRoute()) askRoute();
}

// « Quelle voie ? » : l'outil Tracer a besoin d'une voie ; on propose celles qui n'ont pas de tracé, ou une nouvelle
async function askRoute() {
  const free = S.routes.filter(r => !r.line || r.line.points.length < 2);
  const r = await dialog({
    title: 'Quelle voie voulez-vous tracer ?', confirm: 'Nouvelle voie',
    body: ctl => [free.length
      ? h('ul', { class: 'choicelist routepick' }, free.map(x => h('li', null, h('button', { class: 'btn', type: 'button', 'data-pick': x.id, onclick: () => ctl.close({ id: x.id }) },
        h('span', { class: 'pill', style: { background: x.color, color: x.text } }, x.num), h('span', { class: 'nm' }, x.name || '(sans nom)')))))
      : h('p', { class: 'note' }, S.routes.length ? 'Toutes les voies ont déjà un tracé.' : 'Il n\'y a pas encore de voie dans ce secteur.')],
  });
  if (S.mode !== 'draw') return;
  if (!r) { setMode('select'); return; }
  if (r.id != null) { selectRoute(r.id); return; }
  addRoute(true);
}

function startDraw(r) {
  if (r && S.sel !== r.id) selectRoute(r.id);
  if (S.mode !== 'draw') setMode('draw'); else syncMode();
  el.stage.focus && el.stage.focus();
}

// Terminer : au moins 2 points ; sinon on reste dans l'outil. force (Échap) : le point seul est retiré.
function finishDraw(force) {
  const r = selRoute(), n = r && r.line ? r.line.points.length : 0;
  if (S.mode !== 'draw') return;
  if (n === 1 && !force) { toast('Posez au moins 2 points : le pied, puis le sommet.', 'warn'); return; }
  setMode('select');
  if (n >= 2) toast('Tracé terminé');
}

function restartLine() {
  const r = selRoute(); if (!r || !r.line) return;
  closeTool(); pushHistory(); r.line = null; S.selPt = null; S.insHover = null;
  renderAll(); toast('Tracé effacé : vous pouvez le refaire (Ctrl+Z pour le retrouver)');
}

// outil Relais : clic sur un point = relais ou non ; le type posé est choisi dans la barre
function pickBelay(id) {
  S.belayPick = id === S.belayDefault ? '' : id;
  const r = selRoute(), l = r && r.line;
  if (l && S.selPt != null && l.points[S.selPt] && belayAt(l, S.selPt) !== null) { pushHistory(); setBelayType(l, S.selPt, S.belayPick); renderSvg(); updateStatus(); }
  syncMode();
}

function belayClick(i) {
  const r = selRoute(); if (!r || !r.line || !r.line.points[i]) return;
  const l = r.line, last = l.points.length - 1;
  pushHistory();
  if (i === last) { l.top = S.belayPick; toast('Relais du sommet : ' + belayLabel(S.belayPick || S.belayDefault)); }
  else if (l.belays.some(b => b.at === i)) { l.belays = l.belays.filter(b => b.at !== i); toast('Relais retiré'); }
  else { l.belays = [...l.belays, { at: i, type: S.belayPick }].sort((a, b) => a.at - b.at); toast('Relais posé : ' + belayLabel(S.belayPick || S.belayDefault)); }
  S.selPt = i; renderSvg(); renderForm(); updateStatus(); updateHint();
}

// outil Gomme : clic sur un point = le retirer ; jamais toute la voie d'un clic
function eraseClick(i) {
  const r = selRoute(); if (!r || !r.line || !r.line.points[i]) return;
  if (r.line.points.length <= 2) return toast('Une voie garde au moins 2 points. Pour effacer tout le tracé : Outils avancés › Effacer le tracé.', 'warn');
  deletePoint(i);
}

// Outils avancés : rare, rangé dans un menu
function advItems() {
  const r = selRoute(), l = r && r.line, sel = S.selPts.length > 0 && !!l;
  const t = sel ? new Set(S.selPts.map(i => nodeType(l, i))) : new Set();
  return [
    { label: 'Boutons de nœud sous la photo', note: 'type du nœud choisi : auto, lisse, symétrique, angle', checked: S.adv, keep: false, onclick: () => { S.adv = !S.adv; pref('adv', S.adv); renderSvg(); } },
    { label: 'Aimant (s\'accrocher aux autres voies)', checked: S.magnetOn, onclick: toggleMagnet },
    '-',
    ...NODE_TYPES.map(nt => ({ label: 'Nœud : ' + NODE_LABEL[nt].toLowerCase(), disabled: !sel, checked: sel && t.size === 1 && t.has(nt) ? true : false, onclick: () => setNodeTypes(S.selPts.slice(), nt) })),
    { label: 'Retirer les poignées du nœud', disabled: !sel, onclick: () => setNodeTypes(S.selPts.slice(), 'corner', true) },
    '-',
    { label: 'Simplifier le tracé…', disabled: !l || l.points.length < 3, note: !l || l.points.length < 3 ? 'il faut au moins 3 points' : null, onclick: openSimplify },
    { label: 'Départ commun avec une autre voie…', disabled: !l || !l.points.length, onclick: openCommon },
    '-',
    { label: 'Cotation : position automatique', disabled: !l || !l.grade_pos, onclick: resetGradePos },
    { label: 'Pastille : retour au pied de la voie', disabled: !l || !l.label, onclick: resetLabel },
    { label: 'Effacer le tracé', danger: true, disabled: !l, onclick: clearLine },
  ];
}

function nodeMenuItems() {
  const r = selRoute(), l = r && r.line, idx = S.selPts;
  const types = new Set(l ? idx.map(i => nodeType(l, i)) : []);
  return [
    ...NODE_TYPES.map(nt => ({ label: NODE_LABEL[nt], checked: types.size === 1 && types.has(nt), onclick: () => setNodeTypes(S.selPts.slice(), nt) })),
    '-',
    { label: 'Retirer les poignées', onclick: () => setNodeTypes(S.selPts.slice(), 'corner', true) },
  ];
}

const syncAdvButtons = () => {};


// ----- actions sur les voies -----
function selectRoute(id) {
  closeTool(); dropLonePoint(); S.magnet = null; S.insHover = null;
  if (S.tab !== 'routes') showTab('routes');
  S.sel = id; S.selPt = null; S.hoverPt = null; S.pitchSel = null; S.extendEnd = null;
  const r = selRoute();
  if (r && r.line && r.line.photo !== S.photoId && S.photos.some(p => p.id === r.line.photo)) { S.photoId = r.line.photo; loadPhoto(); }
  renderList(); renderForm(); renderSvg(); syncMode(); syncGuide();
}

function deselect() { closeTool(); dropLonePoint(); S.magnet = null; S.insHover = null; S.extendEnd = null; S.sel = null; S.selPt = null; renderList(); renderForm(); renderSvg(); syncMode(); syncGuide(); }


function nextNum() {
  const used = new Set(S.routes.map(r => r.num));
  const ints = S.routes.map(r => parseInt(r.num, 10)).filter(n => !isNaN(n));
  let n = (ints.length ? Math.max(...ints) : 0) + 1;
  while (used.has(String(n))) n++;
  return String(n);
}


// ----- renumérotation automatique (calculs purs : renum.js ; une opération = une étape d'historique) -----
// Applique des changements { id, avant, apres } ; revert : remet « avant » aux voies qui n'ont pas bougé depuis.
function applyNums(changes, revert) {
  const by = new Map(S.routes.map(r => [r.id, r]));
  for (const c of changes) {
    const r = by.get(c.id);
    if (!r) continue;
    if (revert) { if (r.num === c.apres) r.num = c.avant; } else r.num = c.apres;
  }
}

const refreshNums = () => { renderList(); renderForm(); renderSvg(); updateStatus(); };

// Étape d'historique que l'opération vient d'ajouter (pour savoir si rien n'a changé depuis).
const histTop = () => ({ n: S.undo.length, top: S.undo[S.undo.length - 1], redo: S.redo.length });

const histSame = t => t.n === S.undo.length && t.top === S.undo[S.undo.length - 1] && t.redo === S.redo.length;

// Retouche après coup (« Plutôt 10b », « Garder les numéros ») : si rien d'autre n'a été fait, dans la même étape
// d'historique (un seul Ctrl+Z revient à l'état d'origine) ; sinon, en nouvelle étape.
function amend(tok, fn) {
  if (!histSame(tok)) pushHistory();
  fn(); refreshNums();
}

// Annulation d'une opération : Ctrl+Z si c'est toujours la dernière étape, sinon retour des numéros concernés.
function undoOp(tok, fn) {
  if (histSame(tok)) undo(); else { pushHistory(); fn(); refreshNums(); }
}

// Les textes du secteur citent-ils les numéros changés ? (on ne les réécrit jamais)
function citesNums(changes) {
  return Renum.citesChanged([S.description, S.warning, ...S.routes.flatMap(r => [r.description, r.warning])], changes);
}

const CHECK_TEXTS = 'Vérifiez les textes qui citent des numéros.';

const withCheck = (msg, changes) => msg + (citesNums(changes) ? ' ' + CHECK_TEXTS : '');


// « + Voie » : après la voie sélectionnée (de base N), la nouvelle voie prend N+1 ; si N+1 est pris, les bases ≥ N+1
// font +1 (variantes comprises). Rien de sélectionné ou dernière voie de la liste : numéro suivant (max + 1).
// La fiche propose ensuite « Tracer cette voie ».
function addRoute(keepMode) {
  if (keepMode !== true) dropLonePoint();
  pushHistory();
  const i = S.routes.findIndex(r => r.id === S.sel);
  let plan = i >= 0 && i < S.routes.length - 1 ? Renum.planInsert(S.routes, S.routes[i].num) : null;
  if (plan && Renum.conflicts(S.routes, plan.changes)) plan = null; // jamais de doublon : numéro suivant, sans décalage
  const changes = plan ? plan.changes : [];
  const nr = { id: uid++, num: plan ? plan.num : nextNum(), name: 'Nouvelle voie', grade: '', description: '', warning: '', openers: [], status: '', length: 0, pitches: [], band: '?', color: unknownBand().color, text: unknownBand().text, line: null };
  applyNums(changes);
  applyGrade(nr);
  S.routes.splice(i >= 0 ? i + 1 : S.routes.length, 0, nr);
  const tok = histTop();
  selectRoute(nr.id);
  updateStatus();
  const inp = $('#f-name'); if (inp) { inp.focus(); inp.select(); }
  if (!changes.length) return;
  const alt = plan.alt;
  toast(withCheck(`Voie ${nr.num} insérée : ${Renum.describe(changes)}.`, changes), '', !alt ? null : { label: 'Plutôt ' + alt, onclick: () => {
    if (!S.routes.includes(nr)) return toast('La voie insérée n\'existe plus.', 'warn');
    amend(tok, () => {
      applyNums(changes, true);
      const b = Renum.parse(alt).base, s = Renum.freeVariant(S.routes.filter(r => r !== nr), b);
      nr.num = s == null ? nr.num : Renum.fmt(b, s);
    });
    toast(`Voie ${nr.num} insérée, les autres numéros sont inchangés.`);
  } });
}

async function deleteRoute() {
  const r = selRoute(); if (!r) return;
  const deps = S.routes.filter(x => x !== r && x.line && x.line.from && (fromRef(x) || {}).ref === r); // voies qui partent d'un relais de celle-ci
  const ok = await dialog({ title: 'Supprimer cette voie ?', confirm: 'Supprimer', danger: true,
    body: [h('p', null, 'La voie ', h('strong', null, `${r.num} — ${r.name || '(sans nom)'}`), ' et son tracé seront supprimés. Vous pouvez annuler (Ctrl+Z).'),
      deps.length ? h('p', { class: 'note', id: 'del-from-note' }, `${deps.length > 1 ? 'Les voies' : 'La voie'} ${deps.map(x => x.num).join(', ')} ${deps.length > 1 ? 'perdent' : 'perd'} leur départ commun avec elle : leur tracé propre est conservé, mais ne part plus de la voie supprimée.`) : null] });
  if (!ok || selRoute() !== r) return;
  pushHistory();
  // une voie « 11 » sans variante restante : les bases suivantes remontent d'un cran ; supprimer « 11b » ne décale rien
  const changes = Renum.planDelete(S.routes, r);
  S.routes = S.routes.filter(x => x.id !== r.id);
  for (const x of deps) if (x.line) x.line.from = null; // départ commun détaché, tracé propre conservé
  applyNums(changes);
  deselect(); updateStatus();
  if (!changes.length) return;
  const tok = histTop();
  toast(withCheck(`Voie ${r.num} supprimée : ${Renum.describe(changes)}.`, changes), '', { label: 'Garder les numéros', onclick: () => amend(tok, () => applyNums(changes, true)) });
}

// Numéro saisi à la main (validé : Entrée ou sortie du champ), `avant` : numéro d'avant la saisie. Vers une base déjà
// prise : c'est un déplacement (B < A : les bases B…A−1 font +1 ; B > A : A+1…B font −1). Le numéro saisi est gardé tel quel.
function numTyped(r, avant) {
  if (r.num === avant || !S.routes.includes(r)) return;
  const changes = Renum.planMove(S.routes, r.id, avant, r.num);
  if (!changes || !changes.length) return;
  applyNums(changes);
  S.typing = false;
  const tok = histTop(), now = r.num;
  renderList(); renderSvg(); updateStatus();
  toast(withCheck(`Voie ${avant} passée en ${now} : ${Renum.describe(changes)}.`, changes), '', { label: 'Annuler', onclick: () => undoOp(tok, () => {
    applyNums(changes, true); if (r.num === now) r.num = avant;
  }) });
}

// Menu ⋯ : « Renuméroter dans l'ordre de la liste… » (toute la liste) ; aperçu avant d'appliquer.
async function renumberInOrder() {
  const changes = Renum.planOrder(S.routes);
  const byId = new Map(S.routes.map(r => [r.id, r]));
  const ok = await dialog({ title: 'Renuméroter dans l\'ordre de la liste', wide: true, confirm: changes.length ? 'Renuméroter' : 'Fermer', hideCancel: !changes.length,
    body: changes.length ? [
      h('p', null, `${changes.length} voie${changes.length > 1 ? 's changent' : ' change'} de numéro. Les numéros commencent à la plus petite base actuelle ; une voie à suffixe (b, bis, ') suit celle qui la précède ; les numéros sans chiffre en tête restent. Vous pouvez annuler (Ctrl+Z).`),
      h('ul', { class: 'renumlist', id: 'renum-preview' }, changes.map(c => h('li', null,
        h('span', { class: 'was' }, c.avant), ' → ', h('strong', null, c.apres), ' ', h('span', { class: 'nm' }, (byId.get(c.id) || {}).name || '(sans nom)'))))]
      : [h('p', null, 'Aucun changement : les numéros suivent déjà l\'ordre de la liste.')] });
  if (!ok || !changes.length) return;
  // la liste n'a pas pu changer pendant le dialogue (modal) ; on le vérifie quand même
  if (changes.some(c => (byId.get(c.id) || {}).num !== c.avant)) return toast('La liste a changé : recommencez.', 'warn');
  pushHistory();
  applyNums(changes);
  refreshNums();
  const tok = histTop();
  toast(withCheck(`${changes.length} voie${changes.length > 1 ? 's renumérotées' : ' renumérotée'}.`, changes), '', { label: 'Annuler', onclick: () => undoOp(tok, () => applyNums(changes, true)) });
}

function moveRoute(d) {
  const i = S.routes.findIndex(r => r.id === S.sel);
  moveRouteTo(i, i + d);
}

// glisser-déposer, flèches sur la poignée, ↑↓ du menu : la voie `from` passe à la place `to` et prend le numéro de
// la voie qu'elle dépasse, les autres se décalent (Renum.planReorder) ; une seule étape (Ctrl+Z annule tout),
// « Garder les numéros » ne garde que le nouvel ordre.
function moveRouteTo(from, to) {
  if (from === to || from < 0 || to < 0 || from >= S.routes.length || to >= S.routes.length) return;
  pushHistory();
  const r = S.routes[from];
  S.routes.splice(to, 0, S.routes.splice(from, 1)[0]);
  const plan = Renum.planReorder(S.routes, r.id, to, to < from);
  const avant = r.num;
  if (plan) { applyNums(plan.changes); r.num = plan.num; }
  renderList(); renderForm(); renderSvg(); updateStatus();
  if (!plan) return;
  const tok = histTop(), now = r.num, changes = plan.changes;
  toast(withCheck(`Voie ${avant} devenue ${now} : ${Renum.describe(changes)}.`, changes), '', { label: 'Garder les numéros', onclick: () => {
    if (!S.routes.includes(r)) return;
    amend(tok, () => { applyNums(changes, true); if (r.num === now) r.num = avant; });
  } });
}

function clearLine() { const r = selRoute(); if (!r) return; closeTool(); pushHistory(); r.line = null; S.selPt = null; renderAll(); toast('Tracé effacé (Ctrl+Z pour le retrouver)'); }

function resetGradePos() {
  const r = selRoute();
  if (!r || !r.line || !r.line.grade_pos) return;
  pushHistory(); r.line.grade_pos = null; renderAll();
}

function resetLabel() { const r = selRoute(); if (!r || !r.line) return; pushHistory(); r.line.label = null; renderAll(); }


// ----- actions sur les points -----
function ensureLine(r) {
  if (!r.line) r.line = { photo: S.photoId, points: [], belays: [], nodes: [], top: '', label: null, grade_pos: null };
  if (!r.line.nodes) r.line.nodes = [];
  return r.line;
}

// Outil Tracer : un clic ajoute un point au bout du tracé le plus proche du clic (le sommet, ou le pied) ; sur le tracé
// existant (à moins de 14 px), il en insère un SANS déformer la courbe (de Casteljau sur le segment le plus proche, le
// nouveau nœud est lisse). Outil Sélection, Maj+clic : même insertion ; loin de la courbe, elle se fait sur le segment de
// polyligne le plus proche (donc aussi près du premier et du dernier segment).
const SNAP_PX = 14; // distance écran max à la courbe pour l'insertion sans déformation

// bout que prolonge le prochain clic de l'outil Tracer en pos : 'foot' ou 'top'. « Prolonger depuis le pied / le sommet »
// (S.extendEnd) l'impose ; sinon le bout le plus proche du pointeur.
function drawEnd(l, pos) {
  if (l.points.length >= 2 && S.extendEnd) return S.extendEnd;
  return PointMath.nearestEnd(l.points, pos, { W: S.W, H: S.H });
}

// un départ commun fixe le premier point de la voie au relais de sa référence : on ne le prolonge pas par le pied
function footLocked(r) { return !!(r.line && r.line.from); }

function footLockedMsg(r) {
  const f = r.line.from, fr = fromRef(r), ref = fr ? 'de la voie ' + fr.ref.num : f.route ? 'de la voie ' + f.route : 'd\'une autre voie';
  return 'Le pied de cette voie est le relais ' + f.belay + ' ' + ref + ' (départ commun) : il ne se prolonge pas. Choisissez « Aucun » dans Départ commun pour la détacher, ou prolongez par le sommet.';
}

// « Prolonger depuis le pied / le sommet » (bouton sous la photo) : passe en Tracer, les clics prolongent ce bout
function startExtend(end) {
  const r = selRoute(), l = r && r.line;
  if (!l || l.points.length < 2) return;
  if (end === 'foot' && footLocked(r)) return toast(footLockedMsg(r), 'warn');
  if (S.mode !== 'draw') setMode('draw');
  S.extendEnd = end;
  syncMode(); renderSvg();
  toast(end === 'foot' ? 'Cliquez pour prolonger le tracé vers le bas (depuis le pied)' : 'Cliquez pour prolonger le tracé vers le haut (depuis le sommet)');
}

async function addPoint(ev, shift, draw) {
  const r = selRoute();
  if (!r) return toast('Sélectionnez d\'abord une voie');
  const [x, y] = toNorm(ev);
  if (x < 0 || x > 1 || y < 0 || y > 1) return;
  const l = r.line;
  if (l && l.points.length && l.photo !== S.photoId) return toast('Le tracé de cette voie est sur une autre photo', 'warn');
  const end = draw && l && l.points.length >= 2 ? drawEnd(l, [x, y]) : 'top';
  // double-clic : le second clic tombe sur le premier point, on ne pose pas de doublon (l'appelant termine)
  if (draw && l && l.points.length) {
    const lp = l.points[end === 'foot' ? 0 : l.points.length - 1], px = Math.hypot((lp[0] - x) * S.W, (lp[1] - y) * S.H) * S.view.s;
    if (px < 5 && S.lastAdd && Date.now() - S.lastAdd < 600) return 'dbl';
  }
  if ((shift || draw) && l && l.points.length >= 2) {
    const segs = await segsOf(r);
    if (r.line !== l || selRoute() !== r) return; // la voie a changé pendant l'attente
    const hit = segs && nearestOnCurve(segs, x * S.W, y * S.H);
    if (hit && hit.dist * S.view.s <= SNAP_PX) { insertOnCurve(r, segs, hit); return hit; }
  }
  if (end === 'foot' && footLocked(r)) return toast(footLockedMsg(r), 'warn');
  pushHistory();
  const hadLine = !!r.line;
  const line = ensureLine(r);
  line.photo = S.photoId;
  let p = [r4(x), r4(y)];
  if (!shift && magnetActive()) { const m = magnetFind([x, y]); if (m) p = m.pos; } // aimant : sur le nœud d'une autre voie, au pied comme au sommet
  S.magnet = null; S.insHover = null;
  let at = line.points.length;
  if (shift && !draw && line.points.length >= 2) {
    let best = Infinity;
    for (let i = 0; i < line.points.length - 1; i++) {
      const d = distSeg(x * S.W, y * S.H, line.points[i][0] * S.W, line.points[i][1] * S.H, line.points[i + 1][0] * S.W, line.points[i + 1][1] * S.H);
      if (d < best) { best = d; at = i + 1; }
    }
  }
  if (end === 'foot') { PointMath.prependPoint(line, p, { W: S.W, H: S.H }); normalizeNodes(line); at = 0; } // pied : tout glisse d'un cran
  else insertPoint(line, at, p);
  S.selPt = at; S.lastAdd = Date.now();
  if (!hadLine || line.points.length <= 2) renderForm(); // la voie vient d'avoir un tracé : sa fiche s'en ressent
  renderList(); renderSvg(); updateStatus(); syncMode();
}

function distSeg(px, py, ax, ay, bx, by) {
  const dx = bx - ax, dy = by - ay, L = dx * dx + dy * dy;
  const t = L ? Math.max(0, Math.min(1, ((px - ax) * dx + (py - ay) * dy) / L)) : 0;
  return Math.hypot(px - (ax + t * dx), py - (ay + t * dy));
}

// point de la courbe (segments effectifs, normalisés) le plus proche de (px, py) en pixels : { k, t, dist (px image) }
function nearestOnCurve(segs, px, py) {
  const at = (q, t) => {
    const u = 1 - t, a = u * u * u, b = 3 * u * u * t, c = 3 * u * t * t, d = t * t * t;
    return [(a * q.p0[0] + b * q.c1[0] + c * q.c2[0] + d * q.p1[0]) * S.W, (a * q.p0[1] + b * q.c1[1] + c * q.c2[1] + d * q.p1[1]) * S.H];
  };
  const dist = (q, t) => { const m = at(q, t); return Math.hypot(m[0] - px, m[1] - py); };
  let best = null;
  segs.forEach((q, k) => {
    const N = 48;
    let bt = 0, bd = Infinity;
    for (let j = 0; j <= N; j++) { const d = dist(q, j / N); if (d < bd) { bd = d; bt = j / N; } }
    let lo = Math.max(0, bt - 1 / N), hi = Math.min(1, bt + 1 / N); // affinage par recherche ternaire
    for (let it = 0; it < 30; it++) {
      const m1 = lo + (hi - lo) / 3, m2 = hi - (hi - lo) / 3;
      if (dist(q, m1) < dist(q, m2)) hi = m2; else lo = m1;
    }
    const t = (lo + hi) / 2, d = dist(q, t);
    if (!best || d < best.dist) best = { k, t, dist: d };
  });
  return best;
}

// Insertion sans déformation : de Casteljau coupe le segment en deux Bézier qui reproduisent exactement la courbe.
// Le nouveau nœud est lisse ; les deux voisins reçoivent, côté du nouveau point, la poignée de leur demi-segment
// (un voisin auto devient lisse avec ses poignées figées ; symétrique devient lisse, longueurs différentes ; angle reste angle).
function insertOnCurve(r, segs, hit) {
  const l = r.line, q = segs[hit.k], t = hit.t;
  const lerp = (a, b) => [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t];
  const A = lerp(q.p0, q.c1), B = lerp(q.c1, q.c2), C = lerp(q.c2, q.p1), D = lerp(A, B), E = lerp(B, C), P = lerp(D, E);
  const Pr = [r4(P[0]), r4(P[1])];
  const rel = (a, o) => [a[0] - o[0], a[1] - o[1]];
  const effFrom = effHandles(l, q.from, segs), effTo = effHandles(l, q.to, segs); // avant renumérotation
  pushHistory();
  insertPoint(l, q.to, Pr);
  putNode(l, { at: q.to, type: 'smooth', in: fromPx(toPx(rel(D, Pr))), out: fromPx(toPx(rel(E, Pr))) });
  const retarget = (idx, side, v, eff) => {
    let nd = getNode(l, idx);
    if (!nd) nd = putNode(l, { at: idx, type: 'smooth', in: eff.in, out: eff.out }); // auto -> lisse, poignées figées
    else if (nd.type === 'symmetric') nd.type = 'smooth';
    nd[side] = nonZero(v) || nd.type !== 'corner' ? fromPx(toPx(v)) : null;
  };
  retarget(q.from, 'out', rel(A, q.p0), effFrom);
  retarget(q.to + 1, 'in', rel(C, q.p1), effTo);
  normalizeNodes(l);
  S.selPt = q.to;
  renderList(); renderSvg(); updateStatus(); updateHint();
}

// Retire le point i de la voie sélectionnée (clic droit, Suppr) : relais et nœuds renumérotés ; les voisins gardent leurs poignées
function deletePoint(i) {
  const r = selRoute();
  if (!r || !r.line || i == null || !r.line.points[i]) return;
  pushHistory();
  removePoint(r.line, i);
  if (!r.line.points.length) { r.line = null; renderForm(); }
  S.selPt = null; S.hoverPt = null;
  renderList(); renderSvg(); updateStatus(); updateHint();
}

// Retire plusieurs points d'un coup (Suppr sur une sélection) : une seule entrée d'annulation, relais et nœuds renumérotés
function deleteSelection() {
  const r = selRoute(), idx = S.selPts.slice().filter(i => r && r.line && r.line.points[i]);
  if (!r || !idx.length) return;
  pushHistory();
  for (const i of idx.sort((a, b) => b - a)) removePoint(r.line, i);
  if (!r.line.points.length) { r.line = null; renderForm(); }
  S.selPt = null; S.hoverPt = null;
  renderList(); renderSvg(); updateStatus(); updateHint();
  toast(idx.length + ' points retirés');
}
