'use strict';
/* Éditeur de secteur : sections Photos et Illustrations.
   Fragment de la fermeture historique d'editorPage : ces déclarations sont de portée globale (partagées par les
   scripts de l'éditeur, voir DESIGN.md) ; les instructions s'exécutent dans initPhotos(), appelée par editorPage()
   dans l'ordre des fichiers. */

function movePhoto(i, d) { movePhotoTo(i, i + d); }

// déplacement d'une photo (glisser, clavier ou ↑ ↓) ; le panneau est reconstruit, la poignée garde le focus
function movePhotoTo(from, to, keepFocus) {
  if (from === to || from < 0 || to < 0 || from >= S.photos.length || to >= S.photos.length) return;
  pushHistory(); S.photos.splice(to, 0, S.photos.splice(from, 1)[0]);
  const id = S.photos[to].id;
  renderPhotoSel(); renderPhotosPanel(); updateStatus();
  if (keepFocus) { const t = el.photosBody.querySelector(`.thumbitem[data-photo="${CSS.escape(id)}"] .draghandle`); if (t) t.focus(); }
}

async function deletePhoto(id) {
  const p = S.photos.find(q => q.id === id); if (!p) return;
  const refs = S.routes.filter(r => r.lines.some(l => l.photo === id));
  const body = refs.length
    ? [h('p', null, trn(refs.length, '{0} voie a un tracé sur cette photo ({1}).', '{0} voies ont un tracé sur cette photo ({1}).', refs.length, refs.map(r => r.num).join(', '))),
      h('p', null, undoHint(tr('Les tracés seront retirés avec la photo ; les voies restent dans le secteur. L\'image n\'est jamais supprimée. Vous pouvez annuler (Ctrl+Z).')))]
    : [h('p', null, undoHint(tr('La photo est retirée du secteur ; l\'image n\'est pas supprimée. Vous pouvez annuler (Ctrl+Z).')))];
  const r = await dialog({ title: tr('Retirer cette photo ?'), body, danger: true, confirm: refs.length ? tr('Retirer la photo et les tracés') : tr('Retirer la photo') });
  if (!r) return;
  pushHistory();
  for (const rt of refs) rt.lines = rt.lines.filter(l => l.photo !== id);
  S.photos = S.photos.filter(q => q.id !== id);
  S.selPt = null; S.hoverPt = null;
  if (S.photoId === id) { S.photoId = S.photos[0] ? S.photos[0].id : null; S.refSel = null; S.align = false; S.calib = null; loadPhoto(); }
  else renderPhotoSel();
  renderAll();
}

// un envoi qui écrit le fichier du secteur (photo, remplacement) : on enregistre d'abord, l'enregistrement automatique attend
async function withUpload(what, fn) {
  if (!await settle(what)) return;
  AS.pause();
  // S.sending : la relecture périodique (pollExternal) ne prend pas pour une modification d'ailleurs l'écriture en cours
  S.sending = true; S.seq++;
  try { await fn(); } catch (e) {
    if (e.status === 409) AS.setConflict(e.message); else toast(tr('{0} impossible : {1}', what, e.message), 'err');
  } finally { S.sending = false; S.seq++; AS.resume(); }
}

async function uploadReplace(ev) {
  const f = ev.target.files[0]; ev.target.value = '';
  const id = S.replaceId;
  if (!f || !id) return;
  await withUpload(tr('Remplacement de l\'image'), async () => {
    const fd = new FormData();
    fd.append('kind', 'replace'); fd.append('photo', id); fd.append('mtime', String(S.mtime)); fd.append('file', f);
    toast(tr('Envoi de ') + f.name + '…');
    const res = await api(API + '/photo', { method: 'POST', body: fd });
    const np = res.photos.find(q => q.id === id), p = S.photos.find(q => q.id === id);
    if (!np || !p) throw new Error(tr('réponse inattendue'));
    const old = p.w && p.h ? p.w / p.h : 0, nw = np.w && np.h ? np.w / np.h : 0;
    Object.assign(p, { file: np.file, url: np.url, w: np.w, h: np.h });
    S.mtime = res.mtime;
    if (S.photoId === id) loadPhoto();
    renderPhotosPanel();
    toast(tr('Image remplacée (l\'ancienne est conservée sur le disque)'));
    if (old && nw && Math.abs(old - nw) / old > 0.01 && S.routes.some(r => r.lines.some(l => l.photo === id))) {
      toast(tr('Proportions différentes : les tracés sont en coordonnées relatives, vérifiez-les'), 'warn');
    }
  });
}


// ----- section Illustrations : images décoratives (légende, crédit, ordre, retrait ; fichiers jamais supprimés) -----
function renderIllPanel() {
  const n = S.illustrations.length;
  const items = S.illustrations.map((il, i) => h('div', { class: 'item', 'data-ill': i, 'data-iid': il.iid },
    h('div', { class: 'itemhead' },
      n > 1 ? sortHandle('l\'illustration ' + (i + 1), 'y') : null,
      h('div', { class: 'thumbbtn static' }, h('img', { src: mediaAt(il.url, 64, il.w), alt: '', decoding: 'async' })),
      h('div', { class: 'iteminfo' }, h('strong', null, tr('Illustration {0}', i + 1)), h('span', { class: 'muted' }, il.w ? `${il.w}×${il.h}` : '')),
      h('div', { class: 'itemtools' },
        h('button', { class: 'btn sm icon f-ill-up', title: tr('Monter'), 'aria-label': tr('Monter l\'illustration ') + (i + 1), disabled: i === 0, onclick: () => moveIll(i, -1) }, '↑'),
        h('button', { class: 'btn sm icon f-ill-down', title: tr('Descendre'), 'aria-label': tr('Descendre l\'illustration ') + (i + 1), disabled: i === n - 1, onclick: () => moveIll(i, 1) }, '↓'),
        h('button', { class: 'btn sm icon danger f-ill-del', title: tr('Retirer du secteur (l\'image est conservée)'), 'aria-label': tr('Retirer l\'illustration ') + (i + 1), onclick: () => removeIll(i) }, '×'))),
    h('input', { type: 'text', class: 'f-ill-caption', placeholder: tr('Légende'), maxlength: 500, 'aria-label': tr('Légende de l\'illustration ') + (i + 1), value: il.caption,
      oninput: ev => field(() => { il.caption = ev.target.value; }) }),
    h('input', { type: 'text', class: 'f-ill-credit', placeholder: tr('Crédit'), maxlength: 200, 'aria-label': tr('Crédit de l\'illustration ') + (i + 1), value: il.credit,
      oninput: ev => field(() => { il.credit = ev.target.value; }) }),
    // PDF : où, taille, côté (illControls, les mêmes dans l'aperçu « Mise en page PDF ») ; le résultat se voit dans
    // l'aperçu, ouvert avec l'illustration choisie. Déplacée faute de place : dit ici aussi.
    h('div', { class: 'illpdf' },
      ...illControls(il, i + 1, mut => { pushHistory(); mut(); renderIllPanel(); updateStatus(); }),
      noBuild() ? null : h('button', { type: 'button', class: 'btn sm f-ill-place', title: tr('Ouvrir l\'aperçu du PDF avec cette illustration choisie'),
        'aria-label': tr('Voir l\'illustration ') + (i + 1) + tr(' dans l\'aperçu du PDF'), onclick: () => pdfBlocksDialog(i) }, tr('Voir dans l\'aperçu'))),
    illMovedNote(i)));
  // l'arrondi des coins vaut pour tout le topo : il se règle dans Apparence (thème)
  const look = h('p', { class: 'note f-ill-look' }, tr('Coins arrondis des illustrations : pour tout le topo, dans '),
    h('a', { href: CTX.topo ? topoURL(CTX.topo, '_apparence') : '/edit/_theme' }, tr('Apparence')), tr(' (carte « Mise en page du PDF »).'));
  el.illBody.replaceChildren(...items,
    ...(n ? [look] : [h('p', { class: 'note' }, tr('Aucune illustration. Elles comblent les espaces libres du PDF et s\'affichent sous les voies sur la page web.'))]),
    h('div', { class: 'actions' }, h('button', { class: 'btn sm', id: 'f-ill-add', onclick: () => el.illFile.click() }, tr('+ Illustration'))));
}

// met à jour ces lignes sans reconstruire le panneau (une légende en cours de saisie garde le focus)
function syncIllMoved() {
  if (!el.illBody) return;
  for (const it of el.illBody.querySelectorAll('.item[data-ill]')) {
    const old = it.querySelector('.f-ill-moved'), nw = illMovedNote(+it.dataset.ill);
    if (old && nw) old.replaceWith(nw); else if (old) old.remove(); else if (nw) it.append(nw);
  }
}

// illustration i déplacée faute de place dans le dernier aperçu du PDF (repère « displaced ») : une ligne, sinon rien
function illMovedNote(i) {
  const e = PT.d && !PT.busy && (PT.d.displaced || []).find(x => +x.id === i);
  return e ? h('p', { class: 'note warn f-ill-moved' }, tr('Ne tient pas avec la liste : posée ') + (PDFB_GOT_TXT[e.got] || e.got) + '.') : null;
}

function moveIll(i, d) { moveIllTo(i, i + d); }

function moveIllTo(from, to, keepFocus) {
  if (from === to || from < 0 || to < 0 || from >= S.illustrations.length || to >= S.illustrations.length) return;
  pushHistory(); S.illustrations.splice(to, 0, S.illustrations.splice(from, 1)[0]);
  const iid = S.illustrations[to].iid;
  renderIllPanel(); updateStatus();
  if (keepFocus) { const t = el.illBody.querySelector(`.item[data-iid="${iid}"] .draghandle`); if (t) t.focus(); }
}

function removeIll(i) { pushHistory(); S.illustrations.splice(i, 1); renderIllPanel(); updateStatus(); }

async function uploadIllustration(ev) {
  const f = ev.target.files[0]; ev.target.value = '';
  if (!f) return;
  await withUpload(tr('Envoi de l\'illustration'), async () => {
    const fd = new FormData();
    fd.append('kind', 'illustration'); fd.append('mtime', String(S.mtime)); fd.append('file', f);
    toast(tr('Envoi de ') + f.name + '…');
    const res = await api(API + '/photo', { method: 'POST', body: fd });
    pushHistory();
    S.illustrations.push({ iid: uid++, file: res.file, caption: '', credit: '', place: 'auto', route: '', width: res.width || ILL_W_DEF, side: 'right', url: res.url, w: res.w, h: res.h });
    renderIllPanel(); updateStatus();
    toast(tr('Illustration ajoutée'));
  });
}


// ----- groupe PDF : disposition de la page en vignettes, photos multiples, sauts de page -----
// Un seul choix visuel écrit les clés existantes : pdf_layout du secteur (auto | above | split ; compact, ancien, est
// lu comme Automatique) et pdf_side de chaque photo (left | right) ; pdf_photos pour un secteur à plusieurs photos.
const PAGE_CARDS = [
  ['auto', tr('Auto'), tr('topo choisit')],
  ['above', tr('Photo dessus'), tr('voies dessous')],
  ['left', tr('Photo à gauche'), tr('voies à droite')],
  ['right', tr('Photo à droite'), tr('voies à gauche')],
  ['split', tr('Deux pages'), tr('photo, puis voies')],
];
const PHOTOS_CARDS = [
  ['auto', tr('Photo 1 et la liste'), tr('les autres à part')],
  ['together', tr('Côte à côte'), tr('toute la liste dessous')],
  ['each', tr('Une page par photo'), tr('chacune ses voies')],
];

// vignette choisie : '' si les photos ont des côtés différents (réglés photo par photo, « Une page par photo »)
function pageCard() {
  if (S.pdfLayout === 'split' || S.pdfLayout === 'above') return S.pdfLayout;
  const sides = new Set(S.photos.map(p => p.pdf_side || ''));
  if (sides.size > 1) return '';
  const one = [...sides][0];
  return one || 'auto';
}

function setPageCard(k) {
  S.pdfLayout = k === 'above' || k === 'split' ? k : 'auto';
  for (const p of S.photos) p.pdf_side = k === 'left' || k === 'right' ? k : '';
}

// schéma d'une page (ou de deux) : photo en bleu, liste des voies en traits
function pageMini(k) {
  const ph = (f = 3) => h('i', { class: 'mph', style: { flex: f } }), ls = (f = 2) => h('i', { class: 'mls', style: { flex: f } });
  const row = (...k2) => h('i', { class: 'mrow' }, ...k2);
  const page = (cls, ...k2) => h('i', { class: 'mpage ' + cls }, ...k2);
  switch (k) {
  case 'left': return page('mrow', ph(), ls());
  case 'right': return page('mrow', ls(), ph());
  case 'split': return h('i', { class: 'mpair' }, page('mcol', ph()), page('mcol', ls()));
  case 'together': return page('mcol', row(ph(1), ph(1)), ls());
  case 'each': return h('i', { class: 'mpair' }, page('mcol', ph(2), ls(1)), page('mcol', ph(2), ls(1)));
  default: return page('mcol', ph(), ls());
  }
}

function cardGroup(label, cards, cur, idp, onPick) {
  return h('div', { class: 'pcards', role: 'radiogroup', 'aria-label': label },
    ...cards.map(([k, t, sub]) => h('button', { type: 'button', class: 'pcard' + (k === cur ? ' on' : ''), id: idp + k, role: 'radio', 'aria-checked': k === cur ? 'true' : 'false',
      'data-k': k, onclick: () => { if (k !== cur) onPick(k); } }, pageMini(k), h('span', { class: 'pct' }, t), h('span', { class: 'pcs' }, sub))));
}

// Réglages de la mise en page du PDF. apply(mut) applique une modification : champ du formulaire, ou fenêtre « Mise en
// page PDF » (enregistrée puis aperçu recalculé). idp préfixe les identifiants (f- : formulaire, pb- : fenêtre) ;
// breaks : étiquettes des sauts de page (la fenêtre a ses propres boutons « couper ici »).
function pdfLayoutControls(apply, idp = 'f-', breaks = true) {
  const out = [h('p', { class: 'plabel' }, tr('Disposition de la page')),
    cardGroup(tr('Disposition de la page'), PAGE_CARDS, pageCard(), idp + 'page-', k => apply(() => setPageCard(k)))];
  if (S.photos.length >= 2) {
    out.push(h('p', { class: 'plabel' }, tr('Avec ') + S.photos.length + ' photos'),
      cardGroup(tr('Avec plusieurs photos'), PHOTOS_CARDS, S.pdfPhotos || 'auto', idp + 'photos-', k => apply(() => { S.pdfPhotos = k; })));
    // une page par photo : le côté de chaque photo, à part
    if (S.pdfPhotos === 'each') {
      out.push(h('div', { class: 'psides' }, ...S.photos.map((p, i) => h('div', { class: 'pside' },
        h('span', null, tr('Photo ') + (i + 1) + (p.caption ? ' (' + p.caption + ')' : '')),
        ...[['left', tr('à gauche')], ['right', tr('à droite')]].map(([v, t]) => h('button', { type: 'button', class: 'btn sm' + (p.pdf_side === v ? ' on' : ''), id: idp + 'side-' + i + '-' + v,
          'aria-pressed': p.pdf_side === v ? 'true' : 'false', title: p.pdf_side === v ? tr('Laisser la mise en page choisir') : tr('Photo ') + t + tr(' de sa liste de voies'),
          onclick: () => apply(() => { p.pdf_side = p.pdf_side === v ? '' : v; }) }, t))))));
    }
  }
  if (breaks) out.push(breakChips(apply, idp));
  return out;
}

// sauts de page (page_breaks) : une étiquette par voie, « × » le retire ; « Ajouter » en pose un avant une voie
function breakChips(apply, idp) {
  const list = pageBreakList(S.pageBreaks), nums = S.routes.map(r => String(r.num));
  const set = l => { S.pageBreaks = l.sort((a, b) => nums.indexOf(a) - nums.indexOf(b)).join(', '); };
  const add = h('select', { id: idp + 'break-add', 'aria-label': tr('Ajouter un saut de page avant une voie'), onchange: ev => { const v = ev.target.value; if (v) apply(() => set([...list, v])); } },
    h('option', { value: '' }, tr('+ Saut de page avant…')),
    ...S.routes.slice(1).filter(r => !list.includes(String(r.num))).map(r => h('option', { value: r.num }, tr('la voie ') + r.num + (r.name ? ' – ' + r.name : ''))));
  return h('div', { class: 'pbreaks' },
    h('p', { class: 'plabel' }, tr('Sauts de page')),
    h('div', { class: 'pchips' },
      ...list.map(n => h('span', { class: 'pchip', 'data-break': n }, tr('avant la voie ') + n,
        h('button', { type: 'button', class: 'pchipx', 'aria-label': tr('Retirer le saut de page avant la voie ') + n, title: tr('Retirer'), onclick: () => apply(() => set(list.filter(x => x !== n))) }, '×'))),
      add),
    list.length ? null : h('p', { class: 'note' }, tr('Aucun : la liste change de page toute seule. Un saut reste accroché à sa voie.')));
}

function renderPhotoPdf() {
  el.photoPdf.replaceChildren(...pdfLayoutControls(mut => { S.typing = false; field(mut); S.typing = false; renderPhotoPdf(); }));
}

// départ du secteur : champ, message d'erreur et dernière valeur valide, d'après S.foot (rechargement, annulation, saisie)
function syncFoot() {
  const i = el.sfoot.querySelector('input'), err = geoErr(S.foot);
  if (i !== document.activeElement && i.value !== S.foot) { i.value = S.foot; el.sfoot.querySelector('.mount').update(); }
  if (!err) S.footOk = S.foot;
  el.footErr.paint({ foot: err });
}

function renderAll() {
  el.sname.value = S.name; el.sdesc.value = S.description; el.sapproach.value = S.approach; el.swarn.value = S.warning; el.sabbr.value = S.abbr || ''; el.sabbr.placeholder = S.short || ''; syncOrient(); syncFoot();
  refSync(); syncOverlay(); syncText(); syncLineStyle(); renderPhotosPanel(); renderPhotoPdf(); renderPdfThumb(); renderIllPanel(); syncSectorSel();
  renderList(); renderForm(); renderSvg(); syncMode(); updateStatus();
}

// une phrase d'aide, une seule ligne, selon l'outil
// bouton Multi : offert dans l'outil Sélection sur une voie tracée de cette photo ; relâché dès qu'il ne sert plus
function syncMulti() {
  const on = S.mode === 'select' && !!selectableRoute();
  if (!on) S.multi = false;
  el.multiBtn.hidden = !on;
  el.multiBtn.setAttribute('aria-pressed', String(!!S.multi));
  el.stage.classList.toggle('multi', !!S.multi);
}

function updateHint() {
  syncMulti();
  const r = selRoute(), n = r && r.line ? r.line.points.length : 0;
  el.toolbar.classList.toggle('mode', !!(S.align || S.calib));
  el.toolHelp.classList.toggle('mode', !!(S.align || S.calib)); // consigne dans le bandeau sous les outils
  // calage : titre et bouton de sortie dans la barre (Terminer garde le calage, Annuler quitte le calage 2 points)
  el.calBox.hidden = !(S.align || S.calib);
  if (S.align) { el.calTitle.textContent = tr('Calage à la main'); el.calDone.textContent = tr('✓ Terminer'); el.calDone.title = tr('Garder ce calage et revenir à l\'édition (Échap ou A)'); }
  else if (S.calib) { el.calTitle.textContent = tr('Calage sur 2 points · ') + (S.calib.step + 1) + '/4'; el.calDone.textContent = tr('Annuler'); el.calDone.title = tr('Quitter sans caler (Échap)'); }
  let t, long = '';
  const hand = phone(); // au doigt : un trait, ou point par point
  if (S.startDraw) {
    t = S.startDraw.pts.length ? tr('Cliquez le point suivant, ou un point de la voie pour la rejoindre.') : tr('Autre départ : cliquez son pied.');
    long = tr('Du pied de cet autre départ vers la voie ; un clic sur un point de la voie la rejoint · Entrée : rejoindre le point le plus proche · Échap : annuler.');
  }
  else if (S.calib) t = CALIB_STEPS[S.calib.step] + tr(' — Échap : annuler');
  else if (S.align) t = tr('Caler : glisser = déplacer · Maj+molette = échelle · Alt+molette ou , . = rotation · Échap : quitter');
  else if (S.mode === 'draw') {
    t = hand && !n ? tr('Glissez du pied au sommet, ou point par point.') : hand && !S.extendEnd ? tr('Continuez jusqu\'au sommet, puis Terminer.')
      : !r ? tr('Cliquez le pied d\'une nouvelle voie.') : !n ? tr('Voie {0} : cliquez le pied.', r.num) : n === 1 ? tr('Cliquez le point suivant, vers le sommet.')
      : S.extendEnd === 'foot' ? tr('Cliquez plus bas pour prolonger le pied.') : S.extendEnd === 'top' ? tr('Cliquez plus haut pour prolonger le sommet.') : tr('Cliquez pour prolonger · Entrée : terminer.');
    long = !r ? tr('Le premier clic crée la voie (ou choisissez dans la liste une voie à tracer), puis montez vers le sommet ; Entrée, double-clic ou « Terminer ».')
      : n >= 2 && !S.extendEnd ? tr('Clic au-delà du sommet ou du pied : prolonger le bout le plus proche · clic sur le tracé : insérer un point · Entrée, Échap ou « Terminer ».')
      : S.extendEnd ? tr('Échap : quitter.') : tr('Du pied vers le sommet ; Entrée, double-clic ou « Terminer » ; Échap avec un seul point : le retirer.');
    if (S.chain && n < 2) long = tr('À la chaîne : Entrée, double-clic ou « Terminer » passe à la voie suivante sans tracé · Ctrl+Z : défaire le dernier tracé · Échap : arrêter.');
    if (S.chain && S.chainDone && !n) t = S.chainDone + ' · ' + (r ? t : tr('cliquez le pied d\'une nouvelle voie.'));
  }
  else if (S.mode === 'belay') { t = !r ? tr('Cliquez une voie, puis un point.') : tr('Cliquez un point : relais oui/non.'); long = tr('Clic sur un point : relais ou non (type choisi dans la barre) · clic sur le tracé : nouveau point relais.'); }
  else if (S.mode === 'schema') [t, long] = schemaHint();
  else if (S.mode === 'annot') {
    const C = annotC(), n = C.sels.length, kd = ANNOT_KINDS.find(k => k.id === C.kind) || ANNOT_KINDS[0];
    t = C.draft != null ? tr('Cliquez les points suivants · Entrée : terminer.') : n > 1 ? n + tr(' annotations : glissez-les ensemble.') : n ? tr('Glissez l\'annotation ou ses points.') : kd.tip[0].toUpperCase() + kd.tip.slice(1) + '.';
    long = C.draft != null ? tr('Entrée ou Échap : terminer · Suppr : retirer le dernier point.') : n ? tr('Suppr : retirer · flèches : décaler · Ctrl+D : dupliquer · Ctrl+C / Ctrl+V : copier sur une autre photo · Échap : désélectionner.')
      : tr('Clic sur une annotation : la choisir · Maj+clic : en ajouter · Maj+glisser : un cadre · Ctrl+A : toutes · M maintenu : sans aimant.');
  }
  else {
    t = !r ? tr('Cliquez une voie pour la choisir.') : S.selPts.length > 1 ? tr('{0} points : glissez-les ensemble.', S.selPts.length) : tr('Glissez un point pour le déplacer.');
    long = !r ? tr('Clic sur un tracé, une pastille ou un nom · clic sur une annotation : la modifier.') : S.selPts.length > 1 ? tr('Suppr : les retirer · Échap : vider la sélection.')
      : tr('Maj+clic sur le tracé : ajouter un point · premier ou dernier point choisi : « Prolonger » dans la barre de la voie · Échap : désélectionner.');
  }
  el.toolHelp.textContent = t; el.toolHelp.title = long ? t + ' ' + long : t;
  syncToolbar(); syncSheetHead();
}


// ----- outils de la photo -----
const cursorOf = { select: 'm-select', draw: 'm-draw', belay: 'm-belay', annot: 'm-annot', schema: 'm-schema' };

// ----- vue d'ensemble assemblée : un secteur à sous-secteurs sans photo d'ensemble reçoit les photos des zones côte à côte -----
// Le serveur pose les photos à la même hauteur avec une petite marge, ajoute la vue en tête du secteur et fait de chaque photo
// le zoom de son emplacement : cadres des zones et tracés déduits comme avec une vraie photo d'ensemble.
const montageId = () => slug + '-ensemble';

// ce qu'assemblerait la vue (même règle que model.PlanMontage) ; null : vraie vue d'ensemble, ou rien à poser
function montagePlan() {
  const mid = montageId();
  if (S.photos.some(p => !(p.part || '').trim() && !p.zoom && p.id !== mid)) return null;
  const src = S.photos.filter(p => (p.part || '').trim() && (!p.zoom || p.zoom.of === mid));
  return src.length ? { mid, src, needed: src.some(p => !p.zoom) } : null;
}

let montageBusy = false;

// après un enregistrement : une photo de sous-secteur placée nulle part (secteur sans vue d'ensemble) fait (re)faire la vue,
// sauf pendant la saisie d'un nom de sous-secteur (le changement de champ relance)
function maybeMontage() {
  const pl = montagePlan();
  if (!pl || !pl.needed || montageBusy) return;
  const a = document.activeElement;
  if (a && a.classList && a.classList.contains('f-photo-part')) return;
  runMontage();
}

async function runMontage() {
  if (montageBusy) return;
  montageBusy = true;
  try {
    await withUpload(tr('Assemblage de la vue d\'ensemble'), async () => {
      const had = S.photos.some(p => p.id === montageId());
      toast(had ? tr('Recomposition de la vue d\'ensemble…') : tr('Assemblage de la vue d\'ensemble…'));
      const d = await api(API + '/montage', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ mtime: String(S.mtime) }) });
      const keep = S.photoId;
      loadFrom(d);
      S.savedP = structuredClone(payload()); S.savedKey = keyOf(S.savedP); S.undo = []; S.redo = []; S.sel = null; S.selPt = null;
      S.photoId = S.photos.some(p => p.id === keep) ? keep : (S.photos[0] ? S.photos[0].id : null);
      loadPhoto(); renderAll();
      toast(had ? tr('Vue d\'ensemble recomposée') : tr('Vue d\'ensemble assemblée avec les photos des sous-secteurs'));
    });
  } finally { montageBusy = false; }
}

// ----- sous-secteur découpé : un cadre tiré sur une vue d'ensemble devient une photo zoom nommée -----
// Le serveur découpe l'image d'origine (pleine résolution), ajoute la photo (part, zoom) et y déplace les tracés
// qui tiennent dans le cadre ; la vue d'ensemble les retrouve par déduction (derivedLine). « Toute la hauteur »
// (par défaut) fait une bande verticale : le découpage naturel d'une falaise large.
function startZoomFrame(pid) {
  if (S.photoId !== pid) setPhoto(pid);
  freeStage();
  const cover = h('div', { class: 'zoomframe-cover', title: tr('Tirez un cadre sur la zone du sous-secteur (Échap : annuler)') });
  const box = h('div', { class: 'zoomframe-box', hidden: true });
  cover.append(box);
  el.stage.append(cover);
  toast(tr('Tirez un cadre sur la zone du sous-secteur (Échap : annuler)'), 'info');
  let a = null, b = null;
  const sr = () => el.stage.getBoundingClientRect(), wr = () => el.world.getBoundingClientRect();
  const norm = ev => { const r = wr(); return [clamp01((ev.clientX - r.left) / r.width), clamp01((ev.clientY - r.top) / r.height)]; };
  const draw = () => {
    if (!a || !b) return;
    const r = wr(), s = sr();
    const x0 = Math.min(a[0], b[0]), x1 = Math.max(a[0], b[0]), y0 = Math.min(a[1], b[1]), y1 = Math.max(a[1], b[1]);
    Object.assign(box.style, { left: (r.left - s.left + x0 * r.width) + 'px', top: (r.top - s.top + y0 * r.height) + 'px',
      width: ((x1 - x0) * r.width) + 'px', height: ((y1 - y0) * r.height) + 'px' });
    box.hidden = false;
  };
  const end = () => { cover.remove(); document.removeEventListener('keydown', esc, true); };
  const esc = ev => { if (ev.key === 'Escape') { ev.preventDefault(); ev.stopPropagation(); end(); } };
  document.addEventListener('keydown', esc, true);
  cover.addEventListener('pointerdown', ev => { ev.preventDefault(); ev.stopPropagation(); cover.setPointerCapture(ev.pointerId); a = norm(ev); b = a; draw(); });
  cover.addEventListener('pointermove', ev => { ev.stopPropagation(); if (a) { b = norm(ev); draw(); } });
  cover.addEventListener('pointerup', ev => {
    ev.stopPropagation();
    if (!a) return;
    b = norm(ev); end();
    const x0 = Math.min(a[0], b[0]), x1 = Math.max(a[0], b[0]), y0 = Math.min(a[1], b[1]), y1 = Math.max(a[1], b[1]);
    if (x1 - x0 < 0.02) { toast(tr('Cadre trop étroit'), 'warn'); return; }
    askZoom(pid, [x0, y0, x1 - x0, Math.max(y1 - y0, 0.02)]);
  });
}

async function askZoom(pid, rect) {
  let full = true;
  const n = S.routes.filter(r => { const l = (r.lines || []).find(x => x.photo === pid && x.points.length >= 2); return l && l.points.every(q => q[0] >= rect[0] && q[0] <= rect[0] + rect[2]); }).length;
  const res = await dialog({
    title: tr('Créer un sous-secteur'),
    fields: [{ label: tr('Nom du sous-secteur'), placeholder: tr('Nom de la zone'), maxlength: 60 }],
    body: [h('p', null, tr('Une vue zoomée sera découpée dans l\'image d\'origine, de {0} à {1} % de sa largeur.', Math.round(rect[0] * 100), Math.round((rect[0] + rect[2]) * 100))),
      h('label', { class: 'inline' }, h('input', { type: 'checkbox', checked: true, onchange: ev => { full = ev.target.checked; } }), tr('Toute la hauteur de la photo')),
      h('p', { class: 'note' }, n ? tr('Les tracés qui tiennent dans le cadre (jusqu\'à {0}) passent sur le zoom ; la vue d\'ensemble les montre toujours, déduits du zoom.', n) : tr('Les voies tracées ensuite sur le zoom apparaîtront aussi sur la vue d\'ensemble.'))],
    confirm: tr('Créer'),
  });
  if (!res) return;
  const name = (res[0] || '').trim();
  if (!name) { toast(tr('Il faut un nom'), 'warn'); return; }
  const rc = full ? [rect[0], 0, rect[2], 1] : rect;
  await withUpload(tr('Création du sous-secteur'), async () => {
    toast(tr('Découpe de l\'image…'));
    const before = new Set(S.photos.map(p => p.id));
    const d = await api(API + '/zoom', { method: 'POST', headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ mtime: String(S.mtime), photo: pid, rect: rc.map(r4), part: name }) });
    loadFrom(d);
    S.savedP = structuredClone(payload()); S.savedKey = keyOf(S.savedP); S.undo = []; S.redo = []; S.sel = null; S.selPt = null;
    const np = S.photos.find(p => !before.has(p.id));
    S.photoId = np ? np.id : pid;
    loadPhoto(); renderAll();
    toast(tr('Sous-secteur « {0} » créé', name));
  });
}
