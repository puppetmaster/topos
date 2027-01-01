'use strict';
/* Éditeur de secteur : outils de la photo, actions sur les voies, renumérotation automatique et actions sur les points.
   Fragment de la fermeture historique d'editorPage : ces déclarations sont de portée globale (partagées par les
   scripts de l'éditeur, voir DESIGN.md) ; les instructions s'exécutent dans initTools(), appelée par editorPage()
   dans l'ordre des fichiers. */

function syncMode() {
  const r = selRoute(), n = r && r.line ? r.line.points.length : 0;
  for (const [m, c] of Object.entries(cursorOf)) el.stage.classList.toggle(c, S.mode === m || (m === 'draw' && !!S.startDraw));
  el.finishBtn.disabled = n < 2; el.finishBtn.title = n < 2 ? tr('Posez au moins 2 points (pied, puis sommet)') : tr('Terminer le tracé (Entrée)');
  const t = S.belayPick || S.belayDefault;
  el.belayMenu.replaceChildren(belayIco(t), h('span', null, tr('Type : ') + belayLabel(t) + ' ▾'));
  el.toolExtra.replaceChildren(...(S.mode === 'draw' ? [n ? el.dropPtBtn : null, n >= 2 ? el.finishBtn : null, el.drawMoreBox] : S.mode === 'belay' ? [el.belayMenuBox] : S.mode === 'annot' && photo() ? S.annotOne ? [] : [annotBoxOpen() ? null : annotC().toolbar(), el.annotBoxBtn] : schemaOn() ? schemaExtra() : []).filter(Boolean));
  syncNarrow(); syncAnnotBox(); syncSchema();
  updateHint(); syncField(); syncMini();
}

// La barre de la photo suit le moment : « Nouvelle voie » et « Ajouter » quand aucun outil n'est en cours ; « Terminé »
// (ou « Annuler », tant que rien n'est tracé) dans un outil. La voie choisie : syncCtxBar et syncBelayBox.
let barKey = '';
function syncToolbar() {
  const r = selRoute(), n = r && r.line ? r.line.points.length : 0, busy = !!(S.tool || S.align || S.calib);
  const idle = S.mode === 'select' && !S.startDraw && !busy, again = !!r && n < 2;
  const exit = busy ? '' : S.startDraw || (S.mode === 'draw' && n < 2 && !S.chain) ? tr('Annuler') : S.mode === 'draw' ? (n < 2 ? tr('Arrêter') : '') : S.mode === 'select' ? '' : tr('✓ Terminé');
  const key = [idle, r ? r.id : '', again, exit, !!photo()].join('|');
  if (key === barKey) return;
  barKey = key;
  el.newBtn.hidden = !idle; el.newBtn.disabled = !photo();
  el.newBtn.classList.toggle('primary', !r || again);
  el.newBtn.textContent = again ? tr('Tracer cette voie') : tr('Nouvelle voie');
  el.newBtn.title = again ? tr('Tracer la voie choisie, du pied au sommet (T)') : tr('Tracer une nouvelle voie, du pied au sommet (T)');
  el.addBox.hidden = !idle || !!r;
  // téléphone : la fiche d'abord, « Nouvelle voie » est dans la liste (✕ y revient)
  el.ficheBtn.hidden = !idle || !r; el.ficheBtn.classList.toggle('primary', !again);
  el.newBtn.classList.toggle('late', !!r && !again);
  el.exitBtn.hidden = !exit; el.exitBtn.textContent = exit;
  el.exitBtn.classList.toggle('primary', exit === tr('✓ Terminé'));
  el.exitBtn.title = exit === tr('✓ Terminé') ? tr('Quitter l\'outil et revenir aux voies (Échap)') : tr('Abandonner (Échap)');
}
// « Terminé » / « Annuler » : la même sortie qu'Échap, au doigt
function exitMode() {
  if (S.startDraw) cancelStart(); else if (S.mode === 'draw') finishDraw(true); else setMode('select');
}

// Menu « + Ajouter » : tout ce qui n'est pas une voie à tracer. Une annotation choisie ici ouvre l'outil Annoter, prêt à
// la poser, sans ses autres choix (S.annotLean) : la boîte à outils complète reste à un clic.
function addItems() {
  const has = !!photo(), n = has ? annotList().length : 0;
  const an = (label, icon, kind, key, v) => ({ label, icon: annotIcon(icon), disabled: !has, onclick: () => addAnnot(kind, key, v) });
  return [
    { row: [an(tr('Sentier'), { kind: 'path', style: 'sentier' }, 'path', 'style', 'sentier'), an(tr('Flèche'), { kind: 'path', style: 'fleche' }, 'path', 'style', 'fleche'), an(tr('Texte'), { kind: 'text' }, 'text')] },
    { row: [an(tr('Zone interdite'), { kind: 'zone' }, 'zone', 'fill', 'hachures'), an(tr('Danger'), { kind: 'picto', picto: 'danger' }, 'picto', 'picto', 'danger'), an(tr('Arbre'), { kind: 'picto', picto: 'feuillu' }, 'picto', 'picto', 'feuillu')] },
    { label: tr('Tous les symboles…'), disabled: !has, onclick: () => openAnnot(true) },
    ...(n ? [{ label: tr('Annotations de la photo ({0})', n), note: tr('les choisir, les ranger, les modifier'), onclick: () => { openAnnot(false); if (phone() && !S.fs) setSheet('apercu'); } }] : []),
    '-',
    { label: tr('Photo…'), onclick: () => el.upload.click() },
    { label: tr('Voie sans tracé'), note: tr('à tracer plus tard'), onclick: () => addRoute() },
    ...((S.neighbors || []).some(x => x.routes.length) ? [{ label: tr('Voie d\'un secteur voisin…'), onclick: () => pickBorder() }] : []),
    { label: tr('Dessin de la falaise…'), note: tr('au trait, pour le style « 1955 »'), disabled: !has, onclick: () => setMode('schema') },
  ];
}
function openAnnot(box) {
  S.annotLean = true; S.annotBox = box; S.annotOne = false; S.annotPlace = null;
  if (S.mode === 'annot') syncMode(); else setMode('annot');
}
function addAnnot(kind, key, v) {
  openAnnot(false);
  const C = annotC();
  if (key) C[key] = v;
  delete C.preset[kind]; C.setKind(kind);
  S.annotPlace = annotList().length; // une seule : posée, on revient aux voies (annotAfter)
}
// annotation touchée sur la photo, sans outil : l'outil Annoter s'ouvre sur elle, ses réglages dans le panneau
function editAnnot(i) {
  openAnnot(false); S.annotOne = true; annotC().select(i);
  if (phone() && !S.fs) setSheet('apercu');
}

// après un changement complet des annotations : celle demandée par « Ajouter » est posée, ou celle qu'on modifiait n'est
// plus choisie (clic à côté, supprimée) : retour aux voies. Différé : le contrôleur finit d'abord ce qu'il fait.
function annotAfter() {
  if (S.mode !== 'annot' || !AN || AN.draft != null) return;
  const placed = S.annotPlace != null && annotList().length > S.annotPlace, left = S.annotOne && !AN.sels.length;
  if (!placed && !left) return;
  S.annotPlace = null; S.annotOne = false;
  setTimeout(() => {
    if (S.mode === 'annot') setMode('select');
    if (placed) toast(tr('Ajouté : touchez-le pour le modifier.'));
  });
}

// menu ⋯ de l'outil Tracer : ses réglages, retenus d'une visite à l'autre
function drawItems() {
  const r = selRoute();
  return [
    { label: tr('Aimant'), note: tr('un point posé près d\'un nœud voisin s\'y accroche'), checked: !!S.magnetOn, onclick: () => toggleMagnet() },
    { label: tr('À la chaîne'), note: tr('après chaque tracé, passer à la voie suivante'), checked: !!S.chain, onclick: () => toggleChain() },
    ...(r && r.line ? ['-', { label: tr('Recommencer le tracé'), note: tr('efface celui de cette voie'), onclick: () => restartLine() }] : []),
  ];
}

// ----- boîte à outils flottante de l'outil Annoter (contenu : C.palette, annot.js) -----
// Ouverte, elle remplace les choix de la barre. Ouverte ou fermée et sa place sont retenues sur cet appareil ; sans
// choix fait, elle s'ouvre. Petit écran, où elle cacherait la photo : elle ne s'ouvre qu'à la demande et se referme dès
// qu'un outil est choisi (rien n'est retenu).
const annotBoxSmall = () => el.stage.clientWidth < 640 || el.stage.clientHeight < 420;
function annotBoxOpen() {
  let v = null;
  try { v = localStorage.getItem('topo.edit.annotbox'); } catch (e) { /* stockage indisponible : selon la place */ }
  if (S.annotBox != null) return S.annotBox;
  return !annotBoxSmall() && v !== '0';
}
function toggleAnnotBox(on) { S.annotBox = on; if (!annotBoxSmall()) pref('annotbox', on); syncMode(); }
function syncAnnotBox() {
  const mode = S.mode === 'annot' && !!photo(), on = mode && annotBoxOpen();
  el.annotBoxBtn.setAttribute('aria-pressed', String(on));
  if (mode) { // photo étroite : le bouton remplace les choix de la barre et montre ce que pose le prochain clic
    const nx = annotC().next();
    el.annotBoxBtn.replaceChildren(h('span', { class: 'lb' }, tr('Boîte à outils')), h('span', { class: 'cur' }, annotIcon(nx.icon), nx.label, ' ▾'));
  }
  el.annotBox.hidden = !on;
  if (!on) return;
  const C = annotC();
  if (el.annotBox.ctl !== C) { el.annotBox.ctl = C; el.annotBox.pal = C.palette(); el.annotBox.lastElementChild.replaceWith(el.annotBox.pal.node); } else el.annotBox.pal.sync();
  placeAnnotBox();
}
// la rangée des choix d'Annoter ne tient pas, ou l'annotation est déjà choisie dans « Ajouter » (edit.css)
const syncNarrow = () => el.toolbar.classList.toggle('narrow', !!S.annotLean || el.stage.clientWidth < 640);
// place (pixels, dans le cadre de la photo) : toujours entière à l'écran, quelle que soit la taille de la fenêtre
function placeAnnotBox(p) {
  const b = el.annotBox, w = b.parentElement;
  if (b.hidden || !w) return;
  if (p) b.pos = p;
  if (!b.pos) {
    try { b.pos = JSON.parse(localStorage.getItem('topo.edit.annotboxpos') || 'null'); } catch (e) { /* place par défaut */ }
    if (!Array.isArray(b.pos) || !b.pos.every(Number.isFinite)) b.pos = [8, 8];
  }
  b.style.left = Math.max(0, Math.min(b.pos[0], w.clientWidth - b.offsetWidth)) + 'px';
  b.style.top = Math.max(0, Math.min(b.pos[1], w.clientHeight - b.offsetHeight)) + 'px';
}
function initAnnotBox() {
  const head = el.annotBox.firstElementChild;
  el.annotBox.addEventListener('click', ev => { if (annotBoxSmall() && ev.target.closest('.antool')) { S.annotBox = false; syncMode(); } });
  let d = null;
  head.addEventListener('pointerdown', ev => {
    if (ev.button !== 0 || ev.target.closest('button')) return;
    ev.preventDefault(); head.setPointerCapture(ev.pointerId);
    d = [ev.clientX - el.annotBox.offsetLeft, ev.clientY - el.annotBox.offsetTop];
  });
  head.addEventListener('pointermove', ev => { if (d) placeAnnotBox([ev.clientX - d[0], ev.clientY - d[1]]); });
  const end = () => {
    if (!d) return;
    d = null; el.annotBox.pos = [el.annotBox.offsetLeft, el.annotBox.offsetTop];
    try { localStorage.setItem('topo.edit.annotboxpos', JSON.stringify(el.annotBox.pos)); } catch (e) { /* ignoré */ }
  };
  head.addEventListener('pointerup', end); head.addEventListener('pointercancel', end);
  // la photo passe de grande à petite, ou l'inverse (aperçu PDF ouvert, fenêtre réduite, téléphone tourné) : la boîte
  // reprend l'état de cette taille, au lieu de rester ouverte sur une photo qu'elle cache
  let small = annotBoxSmall();
  new ResizeObserver(() => {
    syncNarrow();
    if (small !== annotBoxSmall()) { small = !small; S.annotBox = null; if (S.mode === 'annot') syncMode(); }
    placeAnnotBox();
  }).observe(el.annotBox.parentElement);
}

// Un seul point posé est un tracé en cours : quand on quitte l'outil Tracer, il est retiré (annulable) ; une voie
// créée par ce tracé (S.drawnNew) disparaît avec lui.
function dropLonePoint() {
  const r = selRoute();
  if (S.mode !== 'draw' || !r || !r.line || r.line.points.length !== 1) return;
  pushHistory();
  if (r.id === S.drawnNew) { S.routes = S.routes.filter(x => x !== r); S.sel = null; S.drawnNew = null; }
  else r.line = null;
  S.selPt = null; renderForm(); renderList();
}

// keep : garder la voie choisie (« Tracer cette voie », « Prolonger »). Sinon l'outil Tracer part d'une voie neuve
// quand la voie choisie est déjà tracée : un clic sur la photo ne prolonge jamais par surprise la voie précédente.
function setMode(m, keep) {
  if (m === S.mode) { if (m !== 'select') setMode('select'); return; }
  closeTool();
  dropLonePoint();
  if (S.mode === 'draw') squashDraw();
  if (S.mode === 'annot' && AN) { AN.finish(); AN.reset(); }
  if (S.mode === 'annot' && S.annotLean) { S.annotLean = false; S.annotBox = null; }
  S.annotOne = false; S.annotPlace = null;
  SCH.sel = null; schemaCancel();
  S.drawnNew = null; S.chainDone = null; S.startDraw = null;
  const r = selRoute();
  if (m === 'draw' && !keep && r && r.line && r.line.points.length >= 2) { S.sel = null; S.selPt = null; S.selPts = []; renderList(); }
  S.mode = m; S.magnet = null; S.hoverPt = null; S.insHover = null; S.lastAdd = null; S.extendEnd = null;
  S.drawMark = m === 'draw' ? S.undo.length : null;
  if (S.align || S.calib) { S.align = false; S.calib = null; refChanged(); }
  syncMode(); renderSvg(); renderForm(); syncGuide();
  // téléphone : tracer demande toute la photo ; sans voie choisie, l'outil Sélection revient à la liste
  if (phone() && m !== 'select') setSheet('ferme'); else if (m === 'select') phoneHome();
  if (m === 'annot') showTab('annots'); else if (S.tab === 'annots') showTab('routes'); // après S.mode : showTab('annots') choisit l'outil
}

// Une séance de l'outil Tracer (de l'entrée à la sortie) est une seule étape d'annulation une fois terminée : Ctrl+Z
// juste après retire tout le tracé (et la voie qu'il a créée). Pendant le tracé, Ctrl+Z et Retour arrière retirent
// les points un à un. S.drawMark : longueur de la pile d'annulation à l'entrée dans l'outil.
function squashDraw() {
  const m = S.drawMark;
  S.drawMark = null;
  if (m == null || S.undo.length <= m + 1) return;
  S.undo.splice(m + 1);
}

// Retour arrière / Suppr pendant le tracé, hors d'un point survolé : retire le dernier point posé (au sommet, ou au pied
// quand on prolonge par le bas) ; le tracé reste en cours. Dernier point d'une voie créée par ce tracé : la voie part avec.
function dropDrawPoint() {
  const r = selRoute(), l = r && r.line;
  if (!l || !l.points.length) return false;
  const i = S.selPt === 0 && l.points.length > 1 ? 0 : l.points.length - 1;
  if (l.points.length === 1) {
    pushHistory();
    if (r.id === S.drawnNew) { S.routes = S.routes.filter(x => x !== r); S.sel = null; S.drawnNew = null; }
    else r.line = null;
    S.selPt = null; S.hoverPt = null;
    renderAll(); syncMode();
    return true;
  }
  deletePoint(i);
  S.selPt = i === 0 ? 0 : l.points.length - 1;
  renderSvg(); syncMode();
  return true;
}

function startDraw(r) {
  if (r && S.sel !== r.id) selectRoute(r.id);
  if (S.mode !== 'draw') setMode('draw', true); else syncMode();
  el.stage.focus && el.stage.focus();
}

// Nom d'une voie neuve : écrit dans le fichier, donc dans la langue du topo (le serveur la traduit : newRouteName de
// /api/topo), non dans celle de l'interface.
const newRouteName = () => (topo && topo.newRouteName) || 'Nouvelle voie';

// Outil Tracer sans voie choisie : le premier clic crée la voie (numéro suivant), dans la même étape d'annulation
// que son premier point. Son nom se saisit à la fin du tracé.
function newDrawnRoute() {
  const nr = mkRoute({ id: uid++, uid: newRouteUID(), num: nextNum(), name: newRouteName(), grade: '', description: '', warning: '', openers: [], status: '', length: 0, pitches: [], band: '?', color: unknownBand().color, text: unknownBand().text, lines: [] });
  applyGrade(nr);
  S.routes.push(nr);
  selectRoute(nr.id);
  S.drawnNew = nr.id;
  return nr;
}

// Numéro « à sa place » d'une voie tracée : si les autres voies de la photo sont numérotées dans l'ordre de leur pied
// (de gauche à droite, ou de droite à gauche), le numéro de la première voie qui la suit dans ce sens ; elle et les
// suivantes se décalent (Renum.planMove). null : pas d'ordre net, voie déjà à sa place, ou doublon.
function placeNum(r) {
  const p = Renum.parse(r.num);
  if (!p || p.suffix || !r.line || !r.line.points.length) return null;
  const foot = r.line.points[0][0];
  const others = [];
  for (const x of S.routes) {
    const q = x !== r && x.line && x.line.photo === r.line.photo && x.line.points.length ? Renum.parse(x.num) : null;
    if (q && !q.suffix) others.push({ x: x.line.points[0][0], b: q.base });
  }
  if (others.length < 2) return null;
  others.sort((a, b) => a.b - b.b);
  let inc = true, dec = true;
  for (let i = 1; i < others.length; i++) { if (others[i].x < others[i - 1].x) inc = false; if (others[i].x > others[i - 1].x) dec = false; }
  if (inc === dec) return null;
  const next = others.find(o => (inc ? o.x > foot : o.x < foot));
  if (!next || next.b >= p.base) return null;
  const num = String(next.b), changes = Renum.planMove(S.routes, r.id, r.num, num);
  return changes ? { num, changes } : null;
}

// Terminer : au moins 2 points ; sinon on reste dans l'outil. force (Échap) : le point seul est retiré.
// Voie créée par le tracé : son nom est prêt à être saisi, et un numéro « à sa place » est proposé.
function finishDraw(force) {
  const r = selRoute(), n = r && r.line ? r.line.points.length : 0;
  if (S.mode !== 'draw') return;
  if (n === 1 && !force) { toast(tr('Posez au moins 2 points : le pied, puis le sommet.'), 'warn'); return; }
  if (S.field && n >= 2) { // mode terrain : la carte demande le nom et la cotation
    setMode('select');
    if (!r.line.join) autoJoin(r, ptKey(r.line.points[n - 1]));
    return;
  }
  const fresh = n >= 2 && r.id === S.drawnNew, ask = n >= 2 && phone() && !S.fs && !r.grade && !r.ext;
  if (S.chain && !force && n >= 2) { if (!r.line.join) autoJoin(r, ptKey(r.line.points[n - 1])); chainNext(r, fresh); return; }
  if (ask) S.ask = r.id; // téléphone : la cotation, sur de grosses touches (renderAsk)
  setMode('select');
  const joined = n >= 2 && !r.line.join && autoJoin(r, ptKey(r.line.points[n - 1])); // fini sur un point d'une autre voie : il la rejoint
  if (phone() && !S.fs) { S.selPts = []; renderSvg(); } // le sommet n'est plus choisi : la barre propose la voie suivante
  if (ask) { setSheet('apercu'); return; }
  if (!fresh) { if (n >= 2 && !joined) toast(tr('Tracé terminé (Ctrl+Z pour le défaire)')); return; }
  focusField($('#f-name'));
  const sug = placeNum(r);
  toast(tr('Voie {0} créée : donnez-lui un nom (Échap pour passer, Ctrl+Z pour la retirer).', r.num), '', !sug ? null : { label: tr('Numéroter {0} (à sa place)', sug.num), onclick: () => takePlaceNum(r) });
}
function takePlaceNum(r) {
  const v = liveRoute(r), s2 = v ? placeNum(v) : null;
  if (!s2) return toast(tr('Le numéro de cette voie n\'est plus à changer.'), 'warn');
  const avant = v.num;
  pushHistory(); S.typing = false; // une étape à part : Ctrl+Z rend les numéros, le tracé reste
  applyNums(s2.changes); v.num = s2.num; refreshNums();
  toast(withCheck(tr('Voie {0} passée en {1} : {2} (Ctrl+Z pour revenir).', avant, v.num, Renum.describe(s2.changes)), s2.changes));
}

// Tracer à la chaîne (S.chain) : le tracé terminé, l'outil Tracer reste actif et passe à la voie suivante de la liste
// qui n'est tracée nulle part (après la voie terminée, puis depuis le début) ; sans elle, le prochain clic crée une
// voie (numéro suivant). Chaque voie tracée est sa propre étape d'annulation. Échap quitte la chaîne. Le compte rendu
// va dans le bandeau de consigne (S.chainDone, updateHint), pas dans un message : posé en haut de la photo, celui-ci
// couvrirait les sommets de la voie suivante. Noms et cotations se remplissent ensuite dans la liste.
function chainNext(r, fresh) {
  squashDraw();
  S.drawMark = S.undo.length; S.drawnNew = null;
  S.selPt = null; S.selPts = []; S.hoverPt = null; S.insHover = null; S.lastAdd = null; S.extendEnd = null; S.magnet = null;
  const i = S.routes.indexOf(r), todo = x => !x.line && !(x.lines && x.lines.length);
  const next = S.routes.slice(i + 1).find(todo) || S.routes.slice(0, Math.max(i, 0)).find(todo) || null;
  S.chainDone = tr('Voie {0} {1}', r.num, fresh ? tr('créée') : tr('tracée'));
  if (next) selectRoute(next.id); else { S.sel = null; renderList(); renderForm(); }
  syncMode(); renderSvg(); syncGuide(); updateStatus();
}

function toggleChain() {
  S.chain = !S.chain;
  try { localStorage.setItem('topo.edit.chain', S.chain ? '1' : '0'); } catch (e) { /* ignoré */ }
  syncMode();
  toast(S.chain ? tr('À la chaîne : après chaque tracé, l\'outil passe à la voie suivante (Échap pour arrêter)') : tr('À la chaîne : désactivé'));
}

function restartLine() {
  const r = selRoute(); if (!r || !r.line) return;
  closeTool(); pushHistory(); r.line = null; S.selPt = null; S.insHover = null;
  renderAll(); toast(tr('Tracé effacé : vous pouvez le refaire (Ctrl+Z pour le retrouver)'));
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
  if (i === last) { l.top = S.belayPick; toast(tr('Relais du sommet : ') + belayLabel(S.belayPick || S.belayDefault)); }
  else if (l.belays.some(b => b.at === i)) { l.belays = l.belays.filter(b => b.at !== i); toast(tr('Relais retiré')); }
  else { l.belays = [...l.belays, { at: i, type: S.belayPick }].sort((a, b) => a.at - b.at); toast(tr('Relais posé : ') + belayLabel(S.belayPick || S.belayDefault)); }
  S.selPt = i; renderSvg(); renderForm(); updateStatus(); updateHint();
}

// « Retirer » de la barre de la voie (au doigt, sans clic droit ni Suppr) : le ou les nœuds sélectionnés ; une voie
// garde au moins 2 points (pour tout effacer : barre au-dessus de la photo, menu ⋯ › Effacer le tracé)
function removeSelPts() {
  const r = selRoute(), l = r && r.line, idx = l ? S.selPts.filter(i => l.points[i]) : [];
  if (!idx.length) return;
  if (l.points.length - idx.length < 2) return toast(tr('Une voie garde au moins 2 points. Pour effacer tout le tracé : menu ⋯ de la voie, à côté de Relais › Effacer le tracé.'), 'warn');
  if (idx.length > 1) deleteSelection(); else deletePoint(idx[0]);
}

// Actions sur le tracé de la voie choisie, sur la photo affichée (simplifier, départ commun, autres départs, positions,
// effacer) : barre au-dessus de la photo (el.traceGrp, syncBelayBox) ; pour une voie d'un secteur voisin, son menu ⋯.
function traceItems(r) {
  const l = r && r.line && r.line.photo === S.photoId ? r.line : null, few = !l || l.points.length < 3;
  // les panneaux d'outil (simplifier, départ commun) s'ouvrent depuis l'outil Sélection
  const sel = fn => () => { if (S.mode !== 'select') setMode('select'); fn(); };
  return [
    { label: tr('Simplifier…'), note: !l ? tr('pas tracée sur cette photo') : few ? tr('au moins 3 points') : tr('moins de points, même courbe'), disabled: few, onclick: sel(openSimplify) },
    { label: tr('Départ commun…'), note: tr('reprendre le début d\'une autre voie'), disabled: !l, onclick: sel(openCommon) },
    { label: tr('+ Autre départ'), note: !l || l.points.length < 2 ? tr('tracez d\'abord la voie') : (l.starts || []).length >= START_MAX ? tr('{0} au plus', START_MAX) : tr('un second pied, qui rejoint la voie'), disabled: !l || l.points.length < 2 || (l.starts || []).length >= START_MAX, onclick: openStart },
    ...(l && (l.starts || []).length ? [{ label: tr('Retirer ') + (l.starts.length > 1 ? tr('les autres départs') : tr('l\'autre départ')), onclick: clearStarts }] : []),
    ...(l && l.join ? [{ label: tr('Ne plus rejoindre la voie {0}', l.join.route), note: tr('le tracé finit sur son propre relais'), onclick: clearJoin }] : []),
    { label: tr('Cotation : position automatique'), note: tr('et les étiquettes des longueurs'), disabled: !l || (!l.grade_pos && !hasPitchPos(l)), onclick: resetGradePos },
    { label: tr('Pastille : retour au pied de la voie'), disabled: !l || !l.label, onclick: resetLabel },
    { label: tr('Effacer le tracé'), danger: true, disabled: !l, onclick: clearLine },
  ];
}

// en tête du menu ⋯ du tracé : l'aimant et, sur téléphone, ce qui n'a pas sa place dans la barre
function barItems() {
  return [
    ...(phone() && !el.ctxActs.hidden && !el.extendBtn.hidden ? [{ label: el.extendBtn.textContent, onclick: () => startExtend(el.extendBtn.dataset.end) }] : []),
    ...(phone() && !el.sharedGrp.hidden ? [{ label: tr('Déplacer ensemble'), note: el.sharedTxt.textContent, checked: el.togetherBtn.getAttribute('aria-pressed') === 'true', onclick: () => toggleTogether() }] : []),
    { label: tr('Aimant'), note: tr('un point posé près d\'un nœud voisin s\'y accroche'), checked: !!S.magnetOn, onclick: () => toggleMagnet() },
  ];
}

// Le menu ⋯ de la voie, en tête de sa fiche (ordinateur, tablette, téléphone) : la voie dans la liste (ajouter après,
// variante, monter, descendre, renuméroter), puis Supprimer. Le tracé : barre au-dessus de la photo. Voie d'un secteur
// voisin (r.ext, fiche réduite) : son tracé seulement.
function routeMenuItems() {
  const r = selRoute(), i = S.routes.findIndex(x => x.id === S.sel), ext = !!(r && r.ext);
  if (ext) return traceItems(r);
  return [
    { label: tr('+ Voie après celle-ci'), note: tr('prend le numéro suivant ; décale les suivantes si besoin'), onclick: () => addRoute() },
    { label: tr('+ Variante de cette voie'), note: tr('numéro à suffixe (23b, 23c…) : les autres numéros ne bougent pas'), disabled: i < 0 || !Renum.parse(S.routes[i].num), onclick: () => addVariant() },
    { label: tr('↑ Monter dans la liste'), disabled: i <= 0, onclick: () => moveRoute(-1) },
    { label: tr('↓ Descendre dans la liste'), disabled: i < 0 || i >= S.routes.length - 1, onclick: () => moveRoute(1) },
    { label: tr('Renuméroter dans l\'ordre de la liste…'), disabled: S.routes.length < 2, onclick: () => renumberInOrder() },
    '-',
    r && r.choice && r.choice.draws > 0
      ? { label: tr('Retirer des voies choisies'), note: tr('la fiche détaillée n\'est plus au PDF'), onclick: () => unchooseRoute(r) }
      : { label: tr('Voie choisie…'), note: tr('fiche détaillée dans le PDF'), onclick: () => chooseRoute(r) },
    { label: tr('Image à partager'), note: tr('la photo, le tracé et la fiche de la voie'), disabled: !(r && r.line && r.line.points.length > 1), onclick: () => shareImage(r) },
    '-',
    { label: tr('Supprimer la voie…'), danger: true, onclick: () => deleteRoute() },
  ];
}

// « Image à partager » : la page web du secteur, construite seule (share_page.go), s'ouvre directement sur l'image de la
// voie r, ou de la photo affichée (r nul). Application Android : dans la même fenêtre, Retour ou Fermer ramène ici.
async function shareImage(r) {
  const p = photo();
  if (!r && !p) return;
  const same = noBuild(), tab = same ? null : window.open('', '_blank'); // ouvert dès le clic, sinon le navigateur le bloque
  if (tab) tab.opener = null;
  toast(tr('Préparation de l\'image…'));
  if (!await flushAll()) { // l'image montre le secteur enregistré
    if (tab) tab.close();
    toast(tr('Image à partager : le secteur n\'est pas encore enregistré.'), 'err');
    return;
  }
  const url = previewURL('/_partage/' + enc(site) + '/' + enc(slug) + previewSectorPath(site, slug)) + '?ui=' + (uiTheme() || (UI_ROOT.hasAttribute('data-dark') ? 'dark' : 'light')) + '#partager=' + (r ? 'voie:' + enc(r.num) : 'photo:' + enc(p.id));
  if (same) location.href = url;
  else if (tab && !tab.closed) tab.location.href = url;
  else window.open(url, '_blank', 'noopener');
}

// « Voie choisie… » : la voie prend une dégaine et sa carte s'ouvre, prête à être remplie (une étape d'annulation)
function chooseRoute(r) {
  if (!r || r.choice) return;
  pushHistory();
  r.choice = { draws: 1, why: '', crux: '', tips: '', frame: null };
  renderList(); renderForm(); renderSvg(); updateStatus();
  const card = $('#f-choice-card');
  if (card) { card.open = true; card.scrollIntoView({ block: 'nearest' }); }
  const why = $('#f-choice-why');
  if (why) why.focus();
}

// « Retirer des voies choisies » : la fiche et ses textes partent ; « Annuler » les rend
function unchooseRoute(r) {
  if (!r || !r.choice) return;
  pushHistory();
  const choice = r.choice;
  r.choice = null;
  const tok = histTop();
  renderList(); renderForm(); renderSvg(); updateStatus();
  toast(tr('Voie {0} retirée des voies choisies.', r.num || r.name || ''), '', { label: tr('Annuler'), onclick: () => {
    const v = liveRoute(r);
    if (v && !v.choice) undoOp(tok, () => { v.choice = choice; }); // autre chose a pu être fait depuis : on ne défait que ce retrait
  } });
}


// ----- autres départs (line.starts) -----
// « + Autre départ » : chaque clic sur la photo pose un point du nouveau départ, de son pied vers la voie ; un clic sur
// un point de la voie (ou tout près) la rejoint et termine ; Entrée rejoint le point de la voie le plus proche du dernier
// point posé ; Échap abandonne. Une seule étape d'annulation. Ses points se déplacent ensuite comme les nœuds (outil
// Sélection), un clic droit en retire un (le départ part avec son dernier point).
const START_MAX = 3; // model.MaxStarts

function openStart() {
  const r = selRoute(), l = r && r.line;
  if (!l || l.photo !== S.photoId || l.points.length < 2) return toast(tr('Tracez d\'abord la voie (2 points au moins)'), 'warn');
  if ((l.starts || []).length >= START_MAX) return toast(START_MAX + tr(' autres départs au plus'), 'warn');
  if (S.mode !== 'select') setMode('select');
  closeTool(); setSelPts([]); S.selPt = null;
  S.startDraw = { rid: r.id, pts: [] };
  syncMode(); renderSvg(); updateHint();
}

function cancelStart() {
  if (!S.startDraw) return false;
  S.startDraw = null; syncMode(); renderSvg(); updateHint();
  return true;
}

// point de jonction possible (indice 1 au moins : le pied principal n'en est pas un) le plus proche de pos ; px : distance
// maximale en pixels d'écran (sans : aucune). -1 s'il n'y en a pas.
function startJoinAt(l, pos, px) {
  let best = -1, bd = px == null ? Infinity : px;
  for (let i = 1; i < l.points.length; i++) {
    const q = l.points[i], d = Math.hypot((q[0] - pos[0]) * S.W, (q[1] - pos[1]) * S.H) * (px == null ? 1 : S.view.s);
    if (d < bd) { bd = d; best = i; }
  }
  return best;
}

function startClick(ev) {
  const sd = S.startDraw, r = route(sd.rid);
  if (!r || !r.line || r !== selRoute()) return cancelStart();
  const [x, y] = toNorm(ev);
  if (x < 0 || x > 1 || y < 0 || y > 1) return;
  const j = sd.pts.length ? startJoinAt(r.line, [x, y], SNAP_PX) : -1;
  if (j >= 1) return joinStart(j);
  sd.pts.push([r4(x), r4(y)]);
  renderSvg(); updateHint();
}

// termine l'autre départ en cours sur le point j de la voie (null : le plus proche du dernier point posé)
function joinStart(j) {
  const sd = S.startDraw, r = sd && route(sd.rid);
  if (!r || !r.line || r !== selRoute()) return cancelStart();
  if (!sd.pts.length) return toast(tr('Cliquez d\'abord le pied de cet autre départ'), 'warn');
  if (j == null) j = startJoinAt(r.line, sd.pts[sd.pts.length - 1]);
  if (j < 1) return toast(tr('La voie n\'a pas de point où le rejoindre'), 'warn');
  pushHistory();
  r.line.starts = [...(r.line.starts || []), { at: j, points: sd.pts }];
  S.startDraw = null;
  syncMode(); renderSvg(); updateStatus(); updateHint();
  toast(tr('Voie {0} : autre départ ajouté (Ctrl+Z pour le retirer)', r.num));
}

// l'autre départ en cours : points posés, reliés en tirets
function startDrawMarks(k) {
  const sd = S.startDraw, r = route(sd.rid);
  if (!r || !r.line || !sd.pts.length) return [];
  const col = r.color || unknownBand().color, ps = sd.pts.map(p => [p[0] * S.W, p[1] * S.H]);
  const d = 'M' + ps.map(p => p.join(' ')).join(' L');
  return [sv('path', { d, fill: 'none', stroke: '#fff', 'stroke-width': 5 * k, 'stroke-linecap': 'round', 'stroke-linejoin': 'round', 'pointer-events': 'none' }),
    sv('path', { d, fill: 'none', stroke: col, 'stroke-width': 2.6 * k, 'stroke-dasharray': `${7 * k} ${5 * k}`, 'stroke-linecap': 'round', 'pointer-events': 'none' }),
    ...ps.map(p => sv('circle', { cx: p[0], cy: p[1], r: 5 * k, fill: '#fff', stroke: col, 'stroke-width': 2.5 * k, 'pointer-events': 'none' }))];
}

function removeStartPoint(sk, j) {
  const r = selRoute(), l = r && r.line, st = l && l.starts && l.starts[sk];
  if (!st || !st.points[j]) return;
  pushHistory();
  l.starts = st.points.length <= 1 ? l.starts.filter((_, i) => i !== sk) : l.starts.map((s, i) => (i === sk ? { ...s, points: s.points.filter((_, q) => q !== j) } : s));
  if (!l.starts.length) delete l.starts;
  renderSvg(); updateStatus();
  toast(st.points.length <= 1 ? tr('Autre départ retiré (Ctrl+Z pour le retrouver)') : tr('Point de l\'autre départ retiré'));
}

function clearStarts() {
  const r = selRoute(), l = r && r.line;
  if (!l || !(l.starts || []).length) return;
  const n = l.starts.length;
  pushHistory(); delete l.starts;
  renderSvg(); updateStatus();
  toast((n > 1 ? tr('Autres départs retirés') : tr('Autre départ retiré')) + tr(' (Ctrl+Z pour les retrouver)'));
}

// ----- actions sur les voies -----
function selectRoute(id, keep) { // keep : la feuille du téléphone reste comme elle est
  const prev = S.sel;
  closeTool(); dropLonePoint(); S.magnet = null; S.insHover = null; S.startDraw = null;
  if (S.tab !== 'routes') showTab('routes');
  S.sel = id; S.selPt = null; S.hoverPt = null; S.pitchSel = null; S.extendEnd = null;
  const r = selRoute();
  // voie pas tracée sur la photo affichée mais sur une autre : on y va (la première où elle l'est)
  const tp = r && !r.line && tracedPhotos(r);
  if (tp && tp.length) { S.photoId = tp[0]; loadPhoto(); }
  renderList(); renderForm(); renderSvg(); syncMode(); syncGuide();
  phoneSel(prev, keep);
}

function deselect() { closeTool(); dropLonePoint(); S.magnet = null; S.startDraw = null; S.insHover = null; S.extendEnd = null; S.sel = null; S.selPt = null; renderList(); renderForm(); renderSvg(); syncMode(); syncGuide(); phoneSel(null); }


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

// La voie r telle qu'elle est maintenant : annuler, rétablir et recharger recréent les voies (mêmes id). À utiliser dans
// tout ce qui agit plus tard (bouton d'un message) ; null si la voie n'existe plus.
const liveRoute = r => S.routes.find(x => x.id === r.id) || null;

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

const CHECK_TEXTS = tr('Vérifiez les textes qui citent des numéros.');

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
  const nr = mkRoute({ id: uid++, uid: newRouteUID(), num: plan ? plan.num : nextNum(), name: newRouteName(), grade: '', description: '', warning: '', openers: [], status: '', length: 0, pitches: [], band: '?', color: unknownBand().color, text: unknownBand().text, lines: [] });
  applyNums(changes);
  applyGrade(nr);
  S.routes.splice(i >= 0 ? i + 1 : S.routes.length, 0, nr);
  const tok = histTop();
  selectRoute(nr.id);
  updateStatus();
  focusField(S.quick ? quickInput(nr.id) : $('#f-name'));
  if (!changes.length) return;
  const alt = plan.alt;
  toast(withCheck(tr('Voie {0} insérée : {1}.', nr.num, Renum.describe(changes)), changes), '', !alt ? null : { label: tr('Plutôt ') + alt, onclick: () => {
    const v = liveRoute(nr);
    if (!v) return toast(tr('La voie insérée n\'existe plus.'), 'warn');
    amend(tok, () => {
      applyNums(changes, true);
      const b = Renum.parse(alt).base, s = Renum.freeVariant(S.routes.filter(r => r !== v), b);
      v.num = s == null ? v.num : Renum.fmt(b, s);
    });
    toast(tr('Voie {0} insérée, les autres numéros sont inchangés.', v.num));
  } });
}

// « + Variante de cette voie » : même base que la voie sélectionnée, premier suffixe libre (23 → 23b, puis 23c…),
// placée après la dernière voie de cette base dans la liste. Une variante ne compte pas : aucun numéro ne bouge.
// Le suffixe se change à la main (« 23bis », « 23' ») sans décalage non plus (Renum.planMove).
function addVariant() {
  const r = selRoute(), p = r && Renum.parse(r.num);
  if (!p) return;
  const s = Renum.freeVariant(S.routes, p.base);
  if (s == null) return toast(tr('Plus de suffixe libre pour cette voie.'), 'warn');
  dropLonePoint();
  pushHistory();
  let at = S.routes.indexOf(r);
  for (let j = at + 1; j < S.routes.length; j++) { const q = Renum.parse(S.routes[j].num); if (q && q.base === p.base && q.suffix) at = j; else break; }
  const nr = mkRoute({ id: uid++, uid: newRouteUID(), num: Renum.fmt(p.base, s), name: newRouteName(), grade: '', description: '', warning: '', openers: [], status: '', length: 0, pitches: [], band: '?', color: unknownBand().color, text: unknownBand().text, lines: [] });
  applyGrade(nr);
  S.routes.splice(at + 1, 0, nr);
  selectRoute(nr.id);
  updateStatus();
  focusField(S.quick ? quickInput(nr.id) : $('#f-name'));
  toast(tr('Variante {0} ajoutée : les autres numéros ne bougent pas.', nr.num));
}

async function deleteRoute() {
  const r = selRoute(); if (!r) return;
  // voies qui partent d'un relais de celle-ci, sur l'une ou l'autre photo
  const depOn = x => S.photos.some(p => withPhoto(p.id, () => x.line && ((x.line.from && (fromRef(x) || {}).ref === r) || (x.line.join && (joinRef(x) || {}).ref === r))));
  const deps = S.routes.filter(x => x !== r && depOn(x));
  const ok = await dialog({ title: tr('Supprimer cette voie ?'), confirm: tr('Supprimer'), danger: true,
    body: [h('p', null, tr('La voie '), h('strong', null, `${r.num} — ${r.name || tr('(sans nom)')}`), undoHint(tr(' et son tracé seront supprimés. Vous pouvez annuler (Ctrl+Z).'))),
      deps.length ? h('p', { class: 'note', id: 'del-from-note' }, tr('{0} {1} {2} leur départ ou leur arrivée commune avec elle : leur tracé propre est conservé, mais n\'est plus relié à la voie supprimée.', deps.length > 1 ? tr('Les voies') : tr('La voie'), deps.map(x => x.num).join(', '), deps.length > 1 ? tr('perdent') : tr('perd'))) : null] });
  if (!ok || selRoute() !== r) return;
  pushHistory();
  // une voie « 11 » sans variante restante : les bases suivantes remontent d'un cran ; supprimer « 11b » ne décale rien
  const changes = Renum.planDelete(S.routes, r);
  S.routes = S.routes.filter(x => x.id !== r.id);
  for (const x of deps) for (const l of x.lines) for (const key of ['from', 'join']) if (l[key] && (l[key].rid === r.id || String(l[key].route) === String(r.num))) l[key] = null; // départ ou arrivée commune détachée, tracé propre conservé
  applyNums(changes);
  deselect(); updateStatus();
  if (!changes.length) return;
  const tok = histTop();
  toast(withCheck(tr('Voie {0} supprimée : {1}.', r.num, Renum.describe(changes)), changes), '', { label: tr('Garder les numéros'), onclick: () => amend(tok, () => applyNums(changes, true)) });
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
  toast(withCheck(tr('Voie {0} passée en {1} : {2}.', avant, now, Renum.describe(changes)), changes), '', { label: tr('Annuler'), onclick: () => undoOp(tok, () => {
    applyNums(changes, true); const v = liveRoute(r); if (v && v.num === now) v.num = avant;
  }) });
}

// Menu ⋯ : « Renuméroter dans l'ordre de la liste… » (toute la liste) ; aperçu avant d'appliquer.
async function renumberInOrder() {
  const changes = Renum.planOrder(S.routes);
  const byId = new Map(S.routes.map(r => [r.id, r]));
  const ok = await dialog({ title: tr('Renuméroter dans l\'ordre de la liste'), wide: true, confirm: changes.length ? tr('Renuméroter') : tr('Fermer'), hideCancel: !changes.length,
    body: changes.length ? [
      h('p', null, undoHint(trn(changes.length, '{0} voie change de numéro. Les numéros commencent à la plus petite base actuelle ; une voie à suffixe (b, bis, \') suit celle qui la précède ; les numéros sans chiffre en tête restent. Vous pouvez annuler (Ctrl+Z).', '{0} voies changent de numéro. Les numéros commencent à la plus petite base actuelle ; une voie à suffixe (b, bis, \') suit celle qui la précède ; les numéros sans chiffre en tête restent. Vous pouvez annuler (Ctrl+Z).', changes.length))),
      h('ul', { class: 'renumlist', id: 'renum-preview' }, changes.map(c => h('li', null,
        h('span', { class: 'was' }, c.avant), ' → ', h('strong', null, c.apres), ' ', h('span', { class: 'nm' }, (byId.get(c.id) || {}).name || tr('(sans nom)')))))]
      : [h('p', null, tr('Aucun changement : les numéros suivent déjà l\'ordre de la liste.'))] });
  if (!ok || !changes.length) return;
  // la liste n'a pas pu changer pendant le dialogue (modal) ; on le vérifie quand même
  if (changes.some(c => (byId.get(c.id) || {}).num !== c.avant)) return toast(tr('La liste a changé : recommencez.'), 'warn');
  pushHistory();
  applyNums(changes);
  refreshNums();
  const tok = histTop();
  toast(withCheck(trn(changes.length, '{0} voie renumérotée.', '{0} voies renumérotées.', changes.length), changes), '', { label: tr('Annuler'), onclick: () => undoOp(tok, () => applyNums(changes, true)) });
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
  toast(withCheck(tr('Voie {0} devenue {1} : {2}.', avant, now, Renum.describe(changes)), changes), '', { label: tr('Garder les numéros'), onclick: () => {
    const v = liveRoute(r);
    if (v) amend(tok, () => { applyNums(changes, true); if (v.num === now) v.num = avant; });
  } });
}

function clearLine() { const r = selRoute(); if (!r) return; closeTool(); pushHistory(); r.line = null; S.selPt = null; renderAll(); toast(tr('Tracé effacé (Ctrl+Z pour le retrouver)')); }

const hasPitchPos = l => !!l.pitch_pos && Object.keys(l.pitch_pos).length > 0;
// cotation et étiquettes des longueurs (grande voie) : retour au placement automatique
function resetGradePos() {
  const r = selRoute();
  if (!r || !r.line || (!r.line.grade_pos && !hasPitchPos(r.line))) return;
  pushHistory(); r.line.grade_pos = null; delete r.line.pitch_pos; renderAll();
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
  const f = r.line.from, fr = fromRef(r), ref = fr ? tr('de la voie ') + fr.ref.num : f.route ? tr('de la voie ') + f.route : tr('d\'une autre voie');
  return tr('Le pied de cette voie est le ') + fromWhere(f) + ' ' + ref + tr(' (départ commun) : il ne se prolonge pas. Choisissez « Au pied » dans la carte Départ de la fiche pour la détacher, ou prolongez par le sommet.');
}

// « Prolonger depuis le pied / le sommet » (bouton sous la photo) : passe en Tracer, les clics prolongent ce bout
function startExtend(end) {
  const r = selRoute(), l = r && r.line;
  if (!l || l.points.length < 2) return;
  if (end === 'foot' && footLocked(r)) return toast(footLockedMsg(r), 'warn');
  if (S.mode !== 'draw') setMode('draw', true);
  S.extendEnd = end;
  syncMode(); renderSvg();
  toast(end === 'foot' ? tr('Cliquez pour prolonger le tracé vers le bas (depuis le pied)') : tr('Cliquez pour prolonger le tracé vers le haut (depuis le sommet)'));
}

async function addPoint(ev, shift, draw) {
  let r = selRoute();
  if (!r && !draw) return toast(tr('Sélectionnez d\'abord une voie'));
  const [x, y] = toNorm(ev);
  if (x < 0 || x > 1 || y < 0 || y > 1) return;
  const created = !r;
  if (created) { pushHistory(); r = newDrawnRoute(); } // Tracer sans voie : le clic crée la voie
  const l = r.line;
  // voie tracée ailleurs seulement : l'outil Tracer lui ajoute un tracé sur cette photo (Maj+clic n'insère que sur un tracé)
  if (!l && !created && r.lines.length) {
    if (!draw) return toast(tr('La voie ') + r.num + tr(' n\'est pas tracée sur cette photo : outil Tracer pour l\'y tracer aussi'), 'warn');
    toast(tr('Voie ') + r.num + tr(' : nouveau tracé sur cette photo (elle reste tracée sur ') + (r.lines.length > 1 ? tr('les autres') : 'l\'autre') + ')');
  }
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
  if (!created) pushHistory();
  const hadLine = !!r.line;
  const line = ensureLine(r);
  line.photo = S.photoId;
  let p = [r4(x), r4(y)];
  let mkey = null;
  if (!shift && magnetActive()) { const m = magnetFind([x, y]); if (m) { p = m.pos; mkey = m.key; } } // aimant : sur le nœud d'une autre voie, au pied comme au sommet
  S.magnet = null; S.insHover = null;
  let at = line.points.length;
  if (shift && !draw && line.points.length >= 2) {
    let best = Infinity;
    for (let i = 0; i < line.points.length - 1; i++) {
      const d = distSeg(x * S.W, y * S.H, line.points[i][0] * S.W, line.points[i][1] * S.H, line.points[i + 1][0] * S.W, line.points[i + 1][1] * S.H);
      if (d < best) { best = d; at = i + 1; }
    }
  }
  if (end === 'foot') { PointMath.prependPoint(line, p, { W: S.W, H: S.H }, normalizeNodes); at = 0; } // pied : tout glisse d'un cran
  else { if (at === line.points.length) line.join = null; insertPoint(line, at, p); } // au-delà d'une arrivée commune : elle n'en est plus une
  if (mkey && line.points.length === 1) autoFrom(r, mkey); // premier point sur une autre voie : la variante en part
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
  toast(idx.length + tr(' points retirés'));
}

// ----- tracé à main levée (stylet) -----
// Outil Tracer, stylet posé hors d'un objet puis glissé : le trait suit la pointe (aperçu en direct), puis, au lever,
// il est simplifié (Douglas-Peucker, tolérance de FREE_TOL pixels à l'écran) en points ordinaires, que l'éditeur lisse
// comme ceux posés au clic. Sans voie choisie, le trait crée la voie (comme un clic) ; sinon il prolonge son sommet.
// Le premier point s'accroche à l'aimant (nœud d'une autre voie). Un simple toucher du stylet pose un point, comme avant.
const FREE_TOL = 3.5; // pixels à l'écran
const FREE_STEP = 2;  // écart minimal entre deux échantillons, pixels à l'écran

// Le trait suit le stylet sans refaire tout le tracé à chaque événement (120 à 240 par seconde, regroupés) :
// une polyline créée au départ, à laquelle chaque image ajoute les seuls nouveaux points (coût constant,
// quelle que soit la longueur du trait).
function freeStart(d) {
  d.type = 'free';
  d.pts = [toNorm(d.ev)];
  d.drawn = 0;
  const r = selRoute();
  el.free.setAttribute('viewBox', `0 0 ${S.W} ${S.H}`);
  d.line = sv('polyline', { fill: 'none', stroke: (r && r.color) || '#ff3b30', 'stroke-width': 3 / S.view.s,
    'stroke-linecap': 'round', 'stroke-linejoin': 'round', opacity: 0.85 });
  el.free.replaceChildren(d.line);
  el.free.removeAttribute('hidden');
  freeDraw(d);
}

function freeMove(d, ev) {
  const evs = ev.getCoalescedEvents ? ev.getCoalescedEvents() : [];
  const rc = el.world.getBoundingClientRect(); // une mesure par événement, pas par point regroupé
  for (const e of evs.length ? evs : [ev]) {
    const p = [(e.clientX - rc.left) / rc.width, (e.clientY - rc.top) / rc.height], q = d.pts[d.pts.length - 1];
    if (Math.hypot((p[0] - q[0]) * S.W, (p[1] - q[1]) * S.H) * S.view.s >= FREE_STEP) d.pts.push([clamp01(p[0]), clamp01(p[1])]);
  }
  if (d.drawn < d.pts.length && !d.queued) {
    d.queued = true;
    requestAnimationFrame(() => { d.queued = false; if (down === d) freeDraw(d); });
  }
}

function freeDraw(d) {
  const list = d.line.points;
  for (; d.drawn < d.pts.length; d.drawn++) {
    const p = el.free.createSVGPoint();
    p.x = d.pts[d.drawn][0] * S.W; p.y = d.pts[d.drawn][1] * S.H;
    list.appendItem(p);
  }
}

function freeCancel() { el.free.setAttribute('hidden', ''); el.free.replaceChildren(); }

// Douglas-Peucker sur des points en pixels de l'image ; eps en pixels de l'image
function simplifyPts(pts, eps) {
  if (pts.length < 3) return pts.slice();
  const keep = new Uint8Array(pts.length); keep[0] = keep[pts.length - 1] = 1;
  const stack = [[0, pts.length - 1]];
  while (stack.length) {
    const [a, b] = stack.pop();
    let best = -1, bd = eps;
    for (let i = a + 1; i < b; i++) {
      const dd = distSeg(pts[i][0], pts[i][1], pts[a][0], pts[a][1], pts[b][0], pts[b][1]);
      if (dd > bd) { bd = dd; best = i; }
    }
    if (best > 0) { keep[best] = 1; stack.push([a, best], [best, b]); }
  }
  return pts.filter((_, i) => keep[i]);
}

function freeFinish(d) {
  freeCancel();
  const hand = S.field || d.ev.pointerType === 'touch';
  if (hand && !fieldStroke(d)) return;
  const px = d.pts.map(p => [p[0] * S.W, p[1] * S.H]);
  const simp = simplifyPts(px, FREE_TOL / S.view.s).map(p => [r4(p[0] / S.W), r4(p[1] / S.H)]);
  if (simp.length < 2) return;
  pushHistory();
  let r = selRoute();
  if (!r) r = newDrawnRoute();
  const line = ensureLine(r);
  line.photo = S.photoId;
  const fresh = !line.points.length, foot = !fresh && S.extendEnd === 'foot';
  // au doigt, un trait qui continue le tracé peut être fait dans l'autre sens : il part du bout le plus proche de la voie
  if (!fresh && hand) { const e = line.points[foot ? 0 : line.points.length - 1], far = p => Math.hypot((p[0] - e[0]) * S.W, (p[1] - e[1]) * S.H); if (far(simp[simp.length - 1]) < far(simp[0])) simp.reverse(); }
  let mkey = null, ekey = null;
  if (fresh && magnetActive()) { const m = magnetFind(simp[0]); if (m) { simp[0] = m.pos; mkey = m.key; } }
  if (magnetActive()) { const m = magnetFind(simp[simp.length - 1]); if (m) { simp[simp.length - 1] = m.pos; ekey = m.key; } } // fin du trait sur une autre voie
  // trait qui repart du sommet : son premier point est ce sommet, pas un doublon
  const last = line.points[foot ? 0 : line.points.length - 1];
  if (last && Math.hypot((last[0] - simp[0][0]) * S.W, (last[1] - simp[0][1]) * S.H) * S.view.s < 12) simp.shift();
  if (!foot) line.join = null; // il continue au-delà de l'arrivée commune, qui ramènerait son dernier point en arrière
  for (const p of simp) insertPoint(line, foot ? 0 : line.points.length, p);
  if (mkey) autoFrom(r, mkey); // trait commencé sur une autre voie : la variante en part
  if (ekey && !foot && !hand) autoJoin(r, ekey); // stylet, trait fini sur une autre voie : la variante la rejoint ; au doigt, un autre trait peut suivre (finishDraw)
  S.selPt = foot ? 0 : line.points.length - 1; S.lastAdd = 0; S.magnet = null; S.insHover = null;
  renderForm(); renderList(); renderSvg(); updateStatus(); syncMode();
  if (S.field) finishDraw();
}
