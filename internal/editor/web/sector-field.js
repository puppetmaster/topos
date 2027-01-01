'use strict';
/* Éditeur de secteur : mode terrain, au pied de la falaise avec un téléphone. La photo sur tout l'écran et une seule
   carte en bas, qui ne montre que l'étape en cours : prendre la photo, glisser le doigt du pied au sommet, nommer et
   coter la voie, passer à la suivante. Ni format ni état à part : ce sont la photo, les voies, l'historique et
   l'enregistrement de l'éditeur, qu'on retrouve tels quels à la maison.
   Déclarations de portée globale, comme les autres scripts de l'éditeur (voir DESIGN.md) ; initField() est appelée
   par initStart(). S.field : mode ouvert (S.fs l'est aussi : mise en page du plein écran, sans l'API du navigateur, qui
   se fermerait à l'ouverture de l'appareil photo). */

const FIELD_MIN = 32;  // trait plus court (pixels d'écran) : toucher raté ou début d'un zoom à deux doigts
const FIELD_HASH = '#terrain'; // adresse d'un secteur créé depuis un téléphone : il s'ouvre dans ce mode
// Téléphone, tablette en hauteur : un seul bouton « plein écran », sur la photo. Il ouvre le mode terrain, d'où « Tous les
// outils » passe au plein écran complet (« Terrain » en revient) ; il rouvre ensuite celui des deux qui a servi en dernier.
const fieldFit = () => matchMedia('(max-width: 900px) and (pointer: coarse)').matches;
const FIELD_PREF = 'croquis-plein-ecran';
function fieldPref(v) {
  try { if (v === undefined) return localStorage.getItem(FIELD_PREF); localStorage.setItem(FIELD_PREF, v); } catch (e) { /* stockage indisponible */ }
  return null;
}
function fieldTools() { fieldPref('outils'); setFullscreen(true); }
function fieldOpen() { // la voie choisie le reste
  const r = selRoute();
  setField(true);
  if (r) fieldPick(r);
}
function fieldGuide() { fieldPref('terrain'); fieldOpen(); }

let fieldQueued = false, fieldKey = '';

const fieldCamIco = () => svgIco([sv('path', { d: 'M2 5.5h2.6L6 3.5h4l1.4 2H14v7.5H2z' }), sv('circle', { cx: 8, cy: 9, r: 2.4 })]);

// étape : 'photo' (aucune photo), 'ready' (le prochain trait crée une voie), 'draw' (il trace la voie choisie),
// 'points' (tracé point par point en cours), 'route' (voie tracée : son nom, sa cotation)
function fieldStep() {
  if (!photo()) return 'photo';
  const r = selRoute(), n = r && r.line ? r.line.points.length : 0;
  if (!r) return 'ready';
  if (S.mode === 'draw' && n) return 'points';
  return n >= 2 || r.ext ? 'route' : 'draw';
}

function setField(on) {
  on = !!on;
  if (!!S.field === on) return;
  if (on) {
    if (S.fs) setFullscreen(false);
    showPhotos(false);
    if (S.hideLines) toggleHideLines();
    if (S.mode !== 'select') setMode('select');
    setSheet('ferme');
    S.fieldStatus = el.status.nextSibling; S.fieldStatusBox = el.status.parentNode;
    el.fieldStatus.append(el.status);
  } else {
    if (S.mode !== 'select') setMode('select');
    if (S.fieldStatusBox) S.fieldStatusBox.insertBefore(el.status, S.fieldStatus);
  }
  S.field = S.fs = on;
  el.editor.classList.toggle('sfs', on); el.editor.classList.toggle('field', on);
  el.fieldHead.hidden = el.fieldCard.hidden = !on;
  fieldKey = '';
  if (on) { el.fieldTitle.textContent = S.name; if (S.sel != null) deselect(); renderField(); }
  placeTitle(); placeToolbar(); applySheet();
  if (!on) phoneHome();
}

// Retour et Échap : une étape en arrière (tracé en cours, voie choisie), puis le mode se ferme
function fieldBack() {
  if (fieldStep() === 'points') { fieldDropLine(); return true; }
  if (S.sel != null) { fieldNext(); return true; }
  setField(false);
  return true;
}

// l'état a changé (updateStatus, syncMode) : la carte se refait une seule fois, après tous les changements en cours
function syncField() {
  if (!S.field || fieldQueued) return;
  fieldQueued = true;
  queueMicrotask(() => { fieldQueued = false; if (S.field) renderField(); });
}

// prêt pour la voie suivante : aucune voie choisie, le prochain trait en crée une
function fieldNext() { if (S.sel != null) deselect(); if (S.mode !== 'draw') setMode('draw'); }

function fieldPick(r) {
  if (S.mode !== 'select') setMode('select');
  selectRoute(r.id); // peut changer de photo : celle où la voie est tracée
  if (!r.line) setMode('draw', true);
}

// tracé point par point abandonné : la voie qu'il a créée part avec
function fieldDropLine() {
  const r = selRoute(), fresh = r && r.id === S.drawnNew;
  pushHistory();
  if (fresh) { S.routes = S.routes.filter(x => x !== r); S.sel = null; } else if (r) r.line = null;
  S.drawnNew = null; S.selPt = null;
  renderAll(); updateStatus(); syncMode();
}

function fieldRedraw() { restartLine(); setMode('draw', true); }

// Trait au doigt terminé, avant d'en faire un tracé. Trop court : ignoré. Fait du haut vers le bas : retourné (une voie
// se lit du pied au sommet : départ, relais et numéro en dépendent).
function fieldStroke(d) {
  const a = d.pts[0], b = d.pts[d.pts.length - 1];
  const far = Math.max(...d.pts.map(p => Math.hypot((p[0] - a[0]) * S.W, (p[1] - a[1]) * S.H))) * S.view.s;
  if (far < FIELD_MIN) { toast(tr('Trait trop court : glissez le doigt du pied au sommet.'), 'warn'); return false; }
  const r = selRoute();
  if (!(r && r.line && r.line.points.length) && (b[1] - a[1]) * S.H * S.view.s > FIELD_MIN) d.pts.reverse();
  return true;
}

// un deuxième doigt arrive juste après le premier : c'est un zoom, pas un trait
function fieldPinch() {
  if (!down || down.type !== 'free') return;
  const far = Math.max(0, ...down.pts.map(p => Math.hypot((p[0] - down.pts[0][0]) * S.W, (p[1] - down.pts[0][1]) * S.H))) * S.view.s;
  if (far < FIELD_MIN) { freeCancel(); down = null; }
}

function fieldRouteCard(r) {
  if (r.ext) return [h('p', { class: 'fieldhint' }, tr('Voie d\'un secteur voisin : elle se règle dans son secteur.')), h('div', { class: 'fieldbtns' }, h('button', { class: 'btn primary', type: 'button', onclick: fieldNext }, tr('Voie suivante')))];
  const { pill, name, grade } = routeInputs(r, 'f-field-');
  return [
    h('div', { class: 'fieldroute' }, pill, name, grade),
    gradePad(grade),
    h('div', { class: 'fieldbtns' },
      h('button', { class: 'btn', type: 'button', id: 'f-field-redraw', onclick: fieldRedraw }, tr('Refaire')),
      h('button', { class: 'btn danger icon', type: 'button', id: 'f-field-del', title: tr('Supprimer'), 'aria-label': tr('Supprimer'), onclick: async () => { await deleteRoute(); if (S.field && S.sel == null) fieldNext(); } }, svgIco([sv('path', { d: 'M3 4.5h10M6.5 4.5V3h3v1.5M4.5 4.5l.7 8.5h5.6l.7-8.5' })])),
      h('button', { class: 'btn primary grow1', type: 'button', id: 'f-field-next', onclick: fieldNext }, tr('Voie suivante')))];
}
// Numéro, nom et cotation d'une voie qu'on vient de tracer : carte du mode terrain, question de l'écran normal (renderAsk)
function routeInputs(r, idp) {
  const pill = h('span', { class: 'pill', style: { background: routeBg(r), color: r.text } }, r.num || '?');
  const name = h('input', { type: 'text', id: idp + 'name', 'aria-label': tr('Nom de la voie'), placeholder: tr('Nom (peut attendre)'), autocomplete: 'off', enterkeyhint: 'done',
    value: r.name === newRouteName() ? '' : r.name, oninput: ev => field(() => { r.name = ev.target.value.trim() || newRouteName(); }),
    onkeydown: ev => { if (ev.key === 'Enter') { ev.preventDefault(); ev.target.blur(); } } });
  const paint = () => { pill.style.background = routeBg(r); pill.style.color = r.text; };
  const grade = h('input', { type: 'text', id: idp + 'grade', 'aria-label': tr('Cotation'), placeholder: tr('Cotation'), autocomplete: 'off', autocapitalize: 'none', enterkeyhint: 'done', value: r.grade,
    oninput: async () => { await quickGrade(r, grade); paint(); grade.classList.toggle('bad', gradeState(r.grade) === 'bad'); },
    onkeydown: ev => { if (ev.key === 'Enter') { ev.preventDefault(); ev.target.blur(); } } });
  grade.classList.toggle('bad', gradeState(r.grade) === 'bad');
  return { pill, name, grade };
}

// Téléphone, écran normal : le tracé d'une voie sans cotation vient d'être terminé (finishDraw). Sa cotation sur de grosses
// touches, son nom si on le connaît, puis la voie suivante. S.ask : la voie dont on demande la cotation.
function renderAsk(r) {
  const old = el.form.querySelector('.askcard');
  if (old && old.dataset.id === String(r.id) && old.contains(document.activeElement)) return; // saisie en cours
  if (old && old.dataset.key === askKey(r)) return;
  const { name, grade } = routeInputs(r, 'f-ask-'), sug = placeNum(r);
  const card = h('div', { class: 'askcard', 'data-id': r.id }, h('h2', null, tr('Voie {0} tracée. Sa cotation ?', r.num)), grade, gradePad(grade),
    h('label', null, tr('Nom, si vous le connaissez'), name),
    sug ? h('button', { class: 'linkbtn', type: 'button', id: 'f-ask-num', onclick: () => takePlaceNum(r) }, tr('Numéroter {0} (à sa place)', sug.num)) : null,
    h('div', { class: 'askbtns' }, h('button', { class: 'btn', type: 'button', id: 'f-ask-done', onclick: () => setSheet('ferme') }, tr('Terminé')),
      h('button', { class: 'btn primary', type: 'button', id: 'f-ask-next', onclick: () => { S.ask = null; setMode('draw'); } }, tr('Voie suivante'))));
  card.addEventListener('input', () => { card.dataset.key = askKey(r); }); // ses propres changements ne la refont pas
  card.dataset.key = askKey(r);
  el.sheetSlot.replaceChildren(); el.form.replaceChildren(card);
}
const askKey = r => [r.num, r.name, r.grade].join('|');

// voies de la photo, et celles qu'il reste à tracer : les toucher les rouvre
function fieldChips() {
  const list = S.routes.filter(r => r.line || untraced(r));
  return !list.length ? null : h('div', { class: 'fieldchips', role: 'group', 'aria-label': tr('Voies') }, list.map(r =>
    h('button', { type: 'button', class: 'fieldchip' + (r.line ? '' : ' todo'), 'data-id': r.id, onclick: () => fieldPick(r) },
      h('span', { class: 'pill', style: { background: routeBg(r), color: r.text } }, r.num || '?'), r.name === newRouteName() ? tr('sans nom') : r.name || tr('sans nom'), r.line ? null : h('small', null, tr('à tracer')))));
}

function fieldPhotos() {
  const i = S.photos.findIndex(p => p.id === S.photoId), n = S.photos.length;
  const go = d => () => { setPhoto(S.photos[i + d].id); };
  return h('div', { class: 'fieldbtns' },
    n > 1 ? h('span', { class: 'fieldnav' },
      h('button', { class: 'btn icon', type: 'button', disabled: i <= 0, 'aria-label': tr('Photo précédente'), onclick: go(-1) }, '‹'),
      h('span', null, tr('Photo {0} / {1}', i + 1, n)),
      h('button', { class: 'btn icon', type: 'button', disabled: i >= n - 1, 'aria-label': tr('Photo suivante'), onclick: go(1) }, '›')) : null,
    h('button', { class: 'btn ib', type: 'button', id: 'f-field-cam', onclick: () => el.fieldCam.click() }, fieldCamIco(), tr('Autre photo')),
    h('button', { class: 'btn', type: 'button', onclick: () => el.upload.click() }, tr('Galerie')));
}

function renderField() {
  let step = fieldStep();
  // outil au repos (photo ajoutée, voie supprimée, annulation…) : prêt à tracer
  if ((step === 'ready' || step === 'draw') && S.mode !== 'draw') { setMode('draw', step === 'draw'); step = fieldStep(); }
  el.fieldUndo.disabled = !S.undo.length;
  const r = selRoute(), a = document.activeElement;
  const base = [step, S.photoId, S.sel, S.photos.length].join('|');
  // saisie en cours dans la carte : elle reste en place ; sinon elle suit tout changement (annulation comprise)
  const gi = /** @type {HTMLInputElement | null} */ (el.fieldCard.querySelector('#f-field-grade'));
  if (fieldKey.startsWith(base + '|') && gi && r && gi.value === r.grade + '/') return; // « 6a/ » attend sa suite (gradePad)
  if (fieldKey.startsWith(base + '|') && a instanceof HTMLInputElement && el.fieldCard.contains(a)) return;
  const key = base + '|' + (step === 'route' ? JSON.stringify([r.num, r.name, r.grade, routeBg(r)]) : step === 'points' ? r.line.points.length : S.routes.map(x => [x.id, x.num, x.name, routeBg(x), !!x.line].join()).join(';'));
  if (key === fieldKey) return;
  fieldKey = key;
  const hint = t => h('p', { class: 'fieldhint' }, t);
  el.fieldCard.replaceChildren(...[].concat(
    step === 'photo' ? [h('p', { class: 'fieldtitle' }, tr('D\'abord, une photo du secteur')), hint(tr('De face, avec le pied des voies et leur sommet.')),
      h('div', { class: 'fieldbtns' },
        h('button', { class: 'btn primary ib grow1', type: 'button', id: 'f-field-cam', onclick: () => el.fieldCam.click() }, fieldCamIco(), tr('Prendre une photo')),
        h('button', { class: 'btn', type: 'button', onclick: () => el.upload.click() }, tr('Galerie')))]
      : step === 'ready' ? [h('p', { class: 'fieldtitle' }, tr('Glissez le doigt le long de la voie')), hint(tr('Du pied au sommet, d\'un seul trait. Deux doigts : zoomer et déplacer la photo.')), fieldChips(), fieldPhotos()]
        : step === 'draw' ? [h('p', { class: 'fieldtitle' }, h('span', { class: 'pill', style: { background: routeBg(r), color: r.text } }, r.num || '?'), ' ', r.name === newRouteName() ? tr('Tracez cette voie') : r.name), hint(tr('Glissez le doigt du pied au sommet, d\'un seul trait.')),
          h('div', { class: 'fieldbtns' }, h('button', { class: 'btn', type: 'button', id: 'f-field-cancel', onclick: fieldNext }, tr('Une autre voie')))]
          : step === 'points' ? [h('p', { class: 'fieldtitle' }, trn(r.line.points.length, '{0} point posé', '{0} points posés', r.line.points.length)), hint(tr('Touchez la photo pour poser la suite, jusqu\'au sommet.')),
            h('div', { class: 'fieldbtns' },
              h('button', { class: 'btn', type: 'button', id: 'f-field-drop', onclick: fieldDropLine }, tr('Abandonner')),
              h('button', { class: 'btn primary grow1', type: 'button', id: 'f-field-done', disabled: r.line.points.length < 2, onclick: () => finishDraw() }, tr('Terminer le tracé')))]
            : fieldRouteCard(r)).filter(Boolean));
}

function initField() {
  el.fieldStatus = h('span', { class: 'fieldstatus' });
  el.fieldTitle = h('strong', { class: 'fieldname' });
  el.fieldUndo = h('button', { class: 'btn icon', type: 'button', id: 'f-field-undo', title: tr('Annuler'), 'aria-label': tr('Annuler'), onclick: () => undo() },
    svgIco([sv('path', { d: 'M6 3L2.5 6.5 6 10M2.5 6.5H10a3.5 3.5 0 0 1 0 7H7' })]));
  el.fieldHead = h('div', { class: 'fieldhead', id: 'f-fieldhead', hidden: true }, el.fieldTitle, el.fieldStatus, el.fieldUndo,
    h('button', { class: 'btn', type: 'button', id: 'f-field-tools', title: tr('Garder le plein écran, avec tous les outils : relais, annotations, retouches'), onclick: fieldTools }, tr('Tous les outils')),
    h('button', { class: 'btn icon', type: 'button', id: 'f-field-quit', title: tr('Quitter le plein écran'), 'aria-label': tr('Quitter le plein écran'), onclick: () => setField(false) }, fsIco(true)));
  el.fieldCard = h('section', { class: 'fieldcard', id: 'f-fieldcard', 'aria-label': tr('Mode terrain'), hidden: true });
  // capture : l'appareil photo s'ouvre directement (le sélecteur de fichiers, là où il n'y en a pas)
  el.fieldCam = h('input', { type: 'file', id: 'f-field-file', accept: 'image/jpeg,image/png', capture: 'environment', hidden: true,
    onchange: ev => { const f = ev.target.files[0]; ev.target.value = ''; uploadPhotoFile(f); } });
  const col = el.stage.closest('.stagecol');
  col.prepend(el.fieldHead); col.append(el.fieldCard, el.fieldCam);
  el.fieldBtn = h('button', { class: 'btn fieldbtn', type: 'button', id: 'f-field', title: tr('Mode terrain : photo, tracé au doigt, nom et cotation, pas à pas'), onclick: fieldGuide }, tr('Terrain'));
  el.fsBtn.before(el.fieldBtn); // sur la photo, à côté de la sortie du plein écran
  if (location.hash === FIELD_HASH) { history.replaceState(history.state, '', location.pathname + location.search); setField(true); }
}
