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
  const refs = S.routes.filter(r => r.line && r.line.photo === id);
  const body = refs.length
    ? [h('p', null, `${refs.length} voie${refs.length > 1 ? 's ont' : ' a'} un tracé sur cette photo (${refs.map(r => r.num).join(', ')}).`),
      h('p', null, 'Les tracés seront retirés avec la photo ; les voies restent dans le secteur. L\'image n\'est jamais supprimée. Vous pouvez annuler (Ctrl+Z).')]
    : [h('p', null, 'La photo est retirée du secteur ; l\'image n\'est pas supprimée. Vous pouvez annuler (Ctrl+Z).')];
  const r = await dialog({ title: 'Retirer cette photo ?', body, danger: true, confirm: refs.length ? 'Retirer la photo et les tracés' : 'Retirer la photo' });
  if (!r) return;
  pushHistory();
  for (const rt of refs) rt.line = null;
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
  try { await fn(); } catch (e) {
    if (e.status === 409) AS.setConflict(e.message); else toast(what + ' impossible : ' + e.message, 'err');
  } finally { AS.resume(); }
}

async function uploadReplace(ev) {
  const f = ev.target.files[0]; ev.target.value = '';
  const id = S.replaceId;
  if (!f || !id) return;
  await withUpload('Remplacement de l\'image', async () => {
    const fd = new FormData();
    fd.append('kind', 'replace'); fd.append('photo', id); fd.append('mtime', String(S.mtime)); fd.append('file', f);
    toast('Envoi de ' + f.name + '…');
    const res = await api(API + '/photo', { method: 'POST', body: fd });
    const np = res.photos.find(q => q.id === id), p = S.photos.find(q => q.id === id);
    if (!np || !p) throw new Error('réponse inattendue');
    const old = p.w && p.h ? p.w / p.h : 0, nw = np.w && np.h ? np.w / np.h : 0;
    Object.assign(p, { file: np.file, url: np.url, w: np.w, h: np.h });
    S.mtime = res.mtime;
    if (S.photoId === id) loadPhoto();
    renderPhotosPanel();
    toast('Image remplacée (l\'ancienne est conservée sur le disque)');
    if (old && nw && Math.abs(old - nw) / old > 0.01 && S.routes.some(r => r.line && r.line.photo === id)) {
      toast('Proportions différentes : les tracés sont en coordonnées relatives, vérifiez-les', 'warn');
    }
  });
}


// ----- section Illustrations : images décoratives (légende, crédit, ordre, retrait ; fichiers jamais supprimés) -----
function renderIllPanel() {
  const n = S.illustrations.length;
  const items = S.illustrations.map((il, i) => h('div', { class: 'item', 'data-ill': i, 'data-iid': il.iid },
    h('div', { class: 'itemhead' },
      n > 1 ? sortHandle('l\'illustration ' + (i + 1), 'y') : null,
      h('div', { class: 'thumbbtn static' }, h('img', { src: il.url, alt: '' })),
      h('div', { class: 'iteminfo' }, h('strong', null, `Illustration ${i + 1}`), h('span', { class: 'muted' }, il.w ? `${il.w}×${il.h}` : '')),
      h('div', { class: 'itemtools' },
        h('button', { class: 'btn sm icon f-ill-up', title: 'Monter', 'aria-label': 'Monter l\'illustration ' + (i + 1), disabled: i === 0, onclick: () => moveIll(i, -1) }, '↑'),
        h('button', { class: 'btn sm icon f-ill-down', title: 'Descendre', 'aria-label': 'Descendre l\'illustration ' + (i + 1), disabled: i === n - 1, onclick: () => moveIll(i, 1) }, '↓'),
        h('button', { class: 'btn sm icon danger f-ill-del', title: 'Retirer du secteur (l\'image est conservée)', 'aria-label': 'Retirer l\'illustration ' + (i + 1), onclick: () => removeIll(i) }, '×'))),
    h('input', { type: 'text', class: 'f-ill-caption', placeholder: 'Légende', maxlength: 500, 'aria-label': 'Légende de l\'illustration ' + (i + 1), value: il.caption,
      oninput: ev => field(() => { il.caption = ev.target.value; }) }),
    h('input', { type: 'text', class: 'f-ill-credit', placeholder: 'Crédit', maxlength: 200, 'aria-label': 'Crédit de l\'illustration ' + (i + 1), value: il.credit,
      oninput: ev => field(() => { il.credit = ev.target.value; }) }),
    // emplacement et taille dans le PDF (voir model.IllustrationPlaces) ; « dans la liste » : après une voie (route)
    h('div', { class: 'illpdf' },
      h('label', null, 'PDF ', illSelect(il.route ? 'route' : (il.place || 'auto'), ILL_PLACES, 'Emplacement dans le PDF de l\'illustration ' + (i + 1), v => {
        if (v === 'route') { il.route = il.route || (S.routes[0] ? S.routes[0].num : ''); il.place = 'auto'; } else { il.route = ''; il.place = v; }
        renderIllPanel();
      })),
      il.route ? h('label', null, 'après la voie ', illSelect(il.route, S.routes.map(r => [r.num, r.num + (r.name ? ' – ' + r.name : '')]), 'Voie après laquelle placer l\'illustration ' + (i + 1), v => { il.route = v; })) : null,
      h('label', null, 'taille ', illSelect(il.size || 'l', ILL_SIZES, 'Taille dans le PDF de l\'illustration ' + (i + 1), v => { il.size = v; })),
      // réglages fins : facteur sur la taille, décalage en mm dans l'emplacement (bornés au rendu)
      h('label', null, 'échelle ', illNum(il.scale, 0.25, 1.6, 0.05, 'f-ill-scale', 'Échelle de l\'illustration ' + (i + 1) + ' (0,25 à 1,6)', v => { il.scale = clampNum(v, 0.25, 1.6, 1); })),
      h('label', null, 'décalage x ', illNum(il.ox, -40, 40, 0.5, 'f-ill-ox', 'Décalage horizontal de l\'illustration ' + (i + 1) + ' en mm', v => { il.ox = clampNum(v, -40, 40, 0); }), ' mm'),
      h('label', null, 'y ', illNum(il.oy, -40, 40, 0.5, 'f-ill-oy', 'Décalage vertical de l\'illustration ' + (i + 1) + ' en mm', v => { il.oy = clampNum(v, -40, 40, 0); }), ' mm'))));
  el.illBody.replaceChildren(...items,
    ...(n ? [] : [h('p', { class: 'note' }, 'Aucune illustration. Elles comblent les espaces libres du PDF et s\'affichent sous les voies sur la page web.')]),
    h('div', { class: 'actions' }, h('button', { class: 'btn sm', id: 'f-ill-add', onclick: () => el.illFile.click() }, '+ Illustration')));
}

const ILL_PLACES = [['auto', 'automatique'], ['list', 'à côté de la liste'], ['route', 'dans la liste, après une voie'], ['after', 'à la suite de la liste'], ['page', 'page d\'illustrations'], ['full', 'pleine page'], ['none', 'pas dans le PDF']];
const ILL_SIZES = [['l', 'grande'], ['m', 'moyenne'], ['s', 'petite']];
function illSelect(cur, opts, label, set) {
  return h('select', { 'aria-label': label, onchange: ev => { S.typing = false; field(() => set(ev.target.value)); S.typing = false; } },
    ...opts.map(([v, t]) => h('option', { value: v, selected: v === cur }, t)));
}

function illNum(cur, min, max, step, cls, label, set) {
  return h('input', { type: 'number', class: cls, min, max, step, value: cur, 'aria-label': label, oninput: ev => field(() => set(ev.target.value)) });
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
  await withUpload('Envoi de l\'illustration', async () => {
    const fd = new FormData();
    fd.append('kind', 'illustration'); fd.append('mtime', String(S.mtime)); fd.append('file', f);
    toast('Envoi de ' + f.name + '…');
    const res = await api(API + '/photo', { method: 'POST', body: fd });
    pushHistory();
    S.illustrations.push({ iid: uid++, file: res.file, caption: '', credit: '', place: 'auto', size: 'l', route: '', scale: 1, ox: 0, oy: 0, url: res.url, w: res.w, h: res.h });
    renderIllPanel(); updateStatus();
    toast('Illustration ajoutée');
  });
}


function renderAll() {
  el.sname.value = S.name; el.sdesc.value = S.description; el.sapproach.value = S.approach; el.sorient.value = S.orientation; el.slayout.value = S.pdfLayout || 'auto'; el.spbreaks.value = S.pageBreaks || ''; el.swarn.value = S.warning;
  if (S.warning && !$('#sec-more').open) $('#sec-more').open = true;
  refSync(); syncOverlay(); syncText(); renderPhotosPanel(); renderIllPanel(); syncSectorSel();
  renderList(); renderForm(); renderSvg(); syncMode(); updateStatus();
}

// une phrase d'aide, une seule ligne, selon l'outil
function updateHint() {
  const r = selRoute(), n = r && r.line ? r.line.points.length : 0;
  el.toolbar.classList.toggle('mode', !!(S.align || S.calib));
  let t, long = '';
  if (S.calib) t = CALIB_STEPS[S.calib.step] + ' — Échap : annuler';
  else if (S.align) t = 'Caler : glisser = déplacer · Maj+molette = échelle · Alt+molette ou , . = rotation · Échap : quitter';
  else if (S.mode === 'draw') {
    t = !r ? 'Cliquez le pied d\'une nouvelle voie.' : !n ? `Voie ${r.num} : cliquez le pied.` : n === 1 ? 'Cliquez le point suivant, vers le sommet.'
      : S.extendEnd === 'foot' ? 'Cliquez plus bas pour prolonger le pied.' : S.extendEnd === 'top' ? 'Cliquez plus haut pour prolonger le sommet.' : 'Cliquez pour prolonger · Entrée : terminer.';
    long = !r ? 'Le premier clic crée la voie (ou choisissez dans la liste une voie à tracer), puis montez vers le sommet ; Entrée, double-clic ou « Terminer ».'
      : n >= 2 && !S.extendEnd ? 'Clic au-delà du sommet ou du pied : prolonger le bout le plus proche · clic sur le tracé : insérer un point · Entrée, Échap ou « Terminer ».'
      : S.extendEnd ? 'Échap : quitter.' : 'Du pied vers le sommet ; Entrée, double-clic ou « Terminer » ; Échap avec un seul point : le retirer.';
  }
  else if (S.mode === 'belay') { t = !r ? 'Cliquez une voie, puis un point.' : 'Cliquez un point : relais oui/non.'; long = 'Clic sur un point : relais ou non (type choisi dans la barre) · clic sur le tracé : nouveau point relais.'; }
  else if (S.mode === 'annot') {
    const C = annotC(), a = C.sel != null ? photo().annotations[C.sel] : null, kd = ANNOT_KINDS.find(k => k.id === C.kind) || ANNOT_KINDS[0];
    t = C.draft != null ? 'Cliquez les points suivants · Entrée : terminer.' : a ? 'Glissez l\'annotation ou ses points.' : kd.tip[0].toUpperCase() + kd.tip.slice(1) + '.';
    long = C.draft != null ? 'Entrée ou Échap : terminer · Suppr : retirer le dernier point.' : a ? 'Suppr : la retirer · Échap : désélectionner.' : 'Clic sur une annotation : la choisir.';
  }
  else {
    t = !r ? 'Cliquez une voie pour la choisir.' : S.selPts.length > 1 ? `${S.selPts.length} points : glissez-les ensemble.` : 'Glissez un point pour le déplacer.';
    long = !r ? 'Clic sur un tracé, une pastille ou un nom · Tracer : nouvelle voie.' : S.selPts.length > 1 ? 'Suppr : les retirer · Échap : vider la sélection.'
      : 'Maj+clic sur le tracé : ajouter un point · premier ou dernier point choisi : « Prolonger » dans la barre de la voie · Échap : désélectionner.';
  }
  el.toolHelp.textContent = t; el.toolHelp.title = long ? t + ' ' + long : t;
}


// ----- outils de la photo -----
const cursorOf = { select: 'm-select', draw: 'm-draw', belay: 'm-belay', annot: 'm-annot' };
