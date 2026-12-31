'use strict';
/* Éditeur de secteur : images de référence (calques de calage).
   Fragment de la fermeture historique d'editorPage : ces déclarations sont de portée globale (partagées par les
   scripts de l'éditeur, voir DESIGN.md) ; les instructions s'exécutent dans initRefs(), appelée par editorPage()
   dans l'ordre des fichiers. */

const curRef = () => { const p = photo(); return (p && S.refSel != null && p.references.find(r => r.rid === S.refSel)) || null; };

const refG = r => ({ W: S.W, H: S.H, aspect: (r.w && r.h) ? r.w / r.h : 1 });

const refName = (r, i) => r.label || (r.file.split('/').pop() || tr('Référence {0}', i + 1));


// dessine la référence sous les tracés, dans le même conteneur zoom/pan (la photo)
function applyRef() {
  const r = curRef();
  if (!r || !(S.refVisible || S.refCompare)) { el.ref.style.display = 'none'; return; }
  if (el.ref.dataset.rid !== String(r.rid)) { el.ref.dataset.rid = r.rid; el.ref.src = mediaAt(r.url, 1024, r.w); } // calque : 2048 px suffisent (même sans dimensions connues : la géométrie n'en dépend pas)
  const g = refG(r), h2 = g.W / g.aspect, t = r.transform;
  Object.assign(el.ref.style, {
    display: 'block', width: g.W + 'px', height: h2 + 'px',
    transform: `translate(${t[0] * g.W + (t[2] - 1) * g.W / 2}px, ${t[1] * g.H + (t[2] - 1) * h2 / 2}px) rotate(${t[3]}deg) scale(${t[2]})`,
    opacity: S.refCompare ? 1 : r.opacity,
  });
}

// sortie des modes si plus de référence sélectionnée, puis rafraîchissement
function refSync() {
  if (!curRef()) { S.align = false; S.calib = null; }
  el.stage.classList.toggle('aligning', S.align);
  applyRef(); renderRefPanel();
}

function refChanged() { refSync(); renderSvg(); updateHint(); updateStatus(); }

// modification d'une référence ; les modifications successives du même champ (< 0,8 s) forment un seul pas d'historique
function refEdit(key, fn) {
  const r = curRef(); if (!r) return;
  const now = Date.now();
  if (S.refKey !== key || now - S.refT > 800) pushHistory();
  S.refKey = key; S.refT = now;
  fn(r);
  applyRef(); renderRefPanel(); renderSvg(); updateStatus();
}

const setT = (r, i, v) => { const t = r.transform.slice(); t[i] = v; r.transform = t; };

const setTransform = (r, t) => { r.transform = RefMath.round(t); };


// Panneau « Image de référence » (dans le panneau Photos) : sans référence, une phrase et « Importer une image » ; avec,
// le choix de la référence et son œil, puis pour celle choisie l'opacité, les deux façons de la caler et, repliés, les
// réglages au chiffre près (libellé, décalages en % de la photo, taille, rotation)
// réglages précis : [affichage, lecture] ; les décalages, fractions de la photo dans le fichier, s'affichent en %
const REF_PCT = [v => Math.round(v * 1e3) / 10, v => v / 100], REF_SAME = [v => v, v => v];
const REF_UI = [REF_PCT, REF_PCT, REF_SAME, REF_SAME];

function buildRefPanel() {
  const num = (i, label, unit, step, min) => {
    const inp = h('input', { type: 'number', step, min, 'aria-label': label, oninput: ev => {
      const v = REF_UI[i][1](parseFloat(ev.target.value));
      if (!isFinite(v) || (i === 2 && v < 0.02)) return;
      refEdit('t' + i, r => setT(r, i, i === 3 ? Math.round(v * 100) / 100 : Math.round(v * 1e4) / 1e4));
    } });
    el['refT' + i] = inp;
    return h('label', null, label, h('span', { class: 'inbox unitin' }, inp, h('span', { class: 'unit', 'aria-hidden': 'true' }, unit)));
  };
  const pick = (cls, label, id, title, onclick) => h('button', { class: 'btn sm ' + cls, type: 'button', id, title, onclick }, label);
  el.refSel = h('select', { id: 'f-ref-sel', 'aria-label': tr('Image de référence affichée'), onchange: ev => { S.refSel = ev.target.value === '' ? null : +ev.target.value; if (S.refSel != null) S.refVisible = true; ev.target.blur(); refChanged(); } });
  el.refShow = h('button', { class: 'btn sm icon refeye', type: 'button', id: 'f-ref-show', 'aria-pressed': 'true', 'aria-label': tr('Afficher la référence'),
    title: tr('Afficher ou masquer la référence (V) ; maintenir C : à 100 %'), onclick: () => { S.refVisible = !S.refVisible; refChanged(); } },
    svgIco([sv('path', { d: 'M1.5 8s2.4-4.5 6.5-4.5S14.5 8 14.5 8s-2.4 4.5-6.5 4.5S1.5 8 1.5 8z' }), sv('circle', { cx: 8, cy: 8, r: 2 })]));
  el.refLabel = h('input', { type: 'text', id: 'f-ref-label', placeholder: tr('ex. topo de 1998'), oninput: ev => refEdit('label', r => { r.label = ev.target.value; }) });
  el.refOp = h('input', { type: 'range', id: 'f-ref-op', min: 0, max: 1, step: 0.05, 'aria-label': tr('Opacité'), title: tr('Opacité ([ et ])'), oninput: ev => refEdit('opacity', r => { r.opacity = Math.round(ev.target.value * 100) / 100; }), onchange: ev => ev.target.blur() });
  el.refOpVal = h('span', { class: 'val' });
  el.refAlign = pick('', tr('✥ À la main'), 'f-ref-align', tr('Glisser la référence sur la photo ; Maj+molette : taille ; Alt+molette : rotation (A)'), toggleAlign);
  el.refCalib = pick('', tr('⌖ Sur 2 points'), 'f-ref-calib', tr('Cliquer deux points sur la référence et les mêmes sur la photo : croquis la cale'), startCalib);
  el.refReset = pick('icon', svgIco([sv('path', { d: 'M3 8a5 5 0 1 0 1.6-3.7' }), sv('path', { d: 'M3 2.5V5h2.5' })]), 'f-ref-reset', tr('Annuler le calage (position, taille et rotation d\'origine)'), resetRef);
  el.refReset.setAttribute('aria-label', tr('Annuler le calage'));
  el.refDel = h('button', { class: 'linkbtn danger', type: 'button', id: 'f-ref-del', title: tr('Retirer cette référence du secteur (le fichier image est conservé)'), onclick: removeRef }, tr('Retirer'));
  el.refFile = h('input', { type: 'file', accept: 'image/jpeg,image/png', hidden: true, onchange: uploadRef });
  const importRef = () => { if (!photo()) return toast(tr('Ce secteur n\'a pas de photo'), 'warn'); el.refFile.click(); };
  el.refImport = h('button', { class: 'btn sm', type: 'button', id: 'f-ref-import', onclick: importRef }, tr('Importer une image…'));
  el.refMore = h('button', { class: 'linkbtn', type: 'button', id: 'f-ref-add', onclick: importRef }, tr('+ Autre image'));
  el.refInherit = h('button', { class: 'btn sm', type: 'button', id: 'f-ref-inherit', title: tr('Les images de référence de la vue d\'ensemble, recalées sur ce zoom'), onclick: inheritRefs }, tr('Reprendre celle de la vue d\'ensemble'));
  el.refEmpty = h('div', { class: 'refempty' },
    h('p', { class: 'note' }, tr('Une autre image (ancien topo, croquis) posée sur la photo, pour retracer les voies par-dessus. Jamais dans le PDF ni la page web.')),
    h('div', { class: 'refemptybtns' }, el.refInherit, el.refImport));
  el.refHead = h('div', { class: 'refhead' }, el.refSel, el.refShow);
  el.refBody = h('div', { class: 'refbody' },
    h('label', { class: 'refop' }, tr('Opacité'), h('span', { class: 'rangerow' }, el.refOp, el.refOpVal)),
    h('div', { class: 'refcal' }, h('span', { class: 'k', id: 'f-ref-cal-l' }, tr('Caler')),
      h('div', { class: 'refcalbtns', role: 'group', 'aria-labelledby': 'f-ref-cal-l' }, el.refAlign, el.refCalib, el.refReset)),
    h('details', { class: 'refexact' }, h('summary', null, tr('Réglages précis')),
      h('label', null, tr('Libellé'), el.refLabel),
      h('div', { class: 'refgrid' },
        num(0, tr('Décalage →'), '%', 0.1, null), num(1, tr('Décalage ↓'), '%', 0.1, null),
        num(2, tr('Taille'), '×', 0.01, 0.02), num(3, tr('Rotation'), '°', 0.25, null))));
  el.refFoot = h('div', { class: 'reffoot' }, el.refMore, el.refDel);
  el.refBox = h('div', { class: 'refpanel' }, el.refEmpty, el.refHead, el.refBody, el.refFoot,
    el.refKeys = h('p', { class: 'note refkeys' }, h('kbd', null, 'V'), ' afficher · ', h('kbd', null, 'C'), ' maintenu : 100 % · ', h('kbd', null, '['), ' ', h('kbd', null, ']'), tr(' opacité · '), h('kbd', null, 'A'), tr(' caler')),
    el.refFile);
  return el.refBox;
}

function renderRefPanel() {
  const p = photo(), r = curRef(), refs = p ? p.references : [];
  const sig = refs.map(x => x.rid + ':' + refName(x, 0)).join('|') + '#' + S.refSel;
  if (el.refSel.dataset.sig !== sig) {
    el.refSel.replaceChildren(h('option', { value: '' }, tr('Aucune')), ...refs.map((x, i) => h('option', { value: x.rid }, refName(x, i))));
    el.refSel.dataset.sig = sig;
  }
  el.refSel.value = S.refSel == null ? '' : String(S.refSel);
  // sans référence : la phrase et « Importer une image » ; avec : le choix, puis (référence choisie) ses réglages
  el.refEmpty.hidden = refs.length > 0;
  el.refInherit.hidden = refs.length > 0 || !parentRefs(p).length;
  el.refHead.hidden = el.refFoot.hidden = el.refKeys.hidden = !refs.length;
  el.refBody.hidden = !r;
  el.refDel.hidden = el.refShow.hidden = !r;
  el.refImport.disabled = el.refMore.disabled = !p;
  const setVal = (inp, v) => { if (document.activeElement !== inp) inp.value = v; };
  setVal(el.refLabel, r ? r.label : '');
  setVal(el.refOp, r ? r.opacity : 0.5);
  el.refOpVal.textContent = r ? Math.round(r.opacity * 100) + ' %' : '';
  el.refShow.setAttribute('aria-pressed', String(!!S.refVisible));
  for (let i = 0; i < 4; i++) setVal(el['refT' + i], r ? REF_UI[i][0](r.transform[i]) : '');
  el.refReset.disabled = !r || RefMath.IDENTITY.every((v, i) => r.transform[i] === v);
  el.refAlign.setAttribute('aria-pressed', String(!!S.align));
  el.refCalib.setAttribute('aria-pressed', String(!!S.calib));
}

// références de la vue d'ensemble recalées sur un zoom (miroir de model.Zoom.RefIn) : même fichier, même
// opacité, même endroit de la falaise ; [] si la photo n'est pas un zoom ou si aucun calque ne touche son cadre
function parentRefs(p) {
  const of = p && p.zoom && S.photos.find(q => q.id === p.zoom.of);
  if (!of || !of.references.length) return [];
  let W = of.w, H = of.h;
  if (!(W > 0 && H > 0)) { W = 1; H = 1; }
  const [x0, y0, zw, zh] = [p.zoom.rect[0] * W, p.zoom.rect[1] * H, p.zoom.rect[2] * W, p.zoom.rect[3] * H];
  const r4 = v => Math.round(v * 1e4) / 1e4, out = [];
  for (const r of of.references) {
    const t = r.transform, asp = (r.w > 0 && r.h > 0) ? r.w / r.h : 1;
    const rw = t[2] * W, rh = t[2] * W / asp, cx = t[0] * W + rw / 2, cy = t[1] * H + rh / 2, a = t[3] * Math.PI / 180;
    const bw = (Math.abs(rw * Math.cos(a)) + Math.abs(rh * Math.sin(a))) / 2, bh = (Math.abs(rw * Math.sin(a)) + Math.abs(rh * Math.cos(a))) / 2;
    if (cx + bw <= x0 || cx - bw >= x0 + zw || cy + bh <= y0 || cy - bh >= y0 + zh) continue;
    out.push({ ...r, transform: [r4((cx - x0 - rw / 2) / zw), r4((cy - y0 - rh / 2) / zh), r4(t[2] * W / zw), t[3]] });
  }
  return out;
}

// zoom sans référence : reprend celles de la vue d'ensemble (une étape d'annulation)
function inheritRefs() {
  const p = photo(), refs = parentRefs(p).map(r => ({ ...r, rid: uid++ }));
  if (!refs.length) return toast(tr('La vue d\'ensemble n\'a pas de référence sur ce cadre'), 'warn');
  pushHistory(); S.refKey = null;
  p.references.push(...refs);
  S.refSel = refs[0].rid; S.refVisible = true;
  refChanged();
  toast(refs.length > 1 ? tr('{0} références reprises de la vue d\'ensemble', refs.length) : tr('Référence reprise de la vue d\'ensemble'));
}

function needRef() { if (curRef()) return true; toast(tr('Choisissez ou importez d\'abord une image de référence (menu ⋯ › Photos du secteur › Image de référence)'), 'warn'); return false; }

function toggleAlign() {
  if (S.align) { S.align = false; refChanged(); return; }
  if (!needRef()) return;
  S.align = true; S.calib = null; S.refVisible = true; freeStage(); refChanged();
}

function startCalib() {
  if (S.calib) { S.calib = null; refChanged(); return; }
  if (!needRef()) return;
  S.calib = { step: 0, pts: [] }; S.align = false; S.refVisible = true; freeStage(); refChanged();
}

// caler se fait sur la photo : le panneau Photos, posé dessus, se ferme (la consigne est dans la barre du bas)
function freeStage() { if (el.photosPanel && !el.photosPanel.hidden) showPhotos(false); }

function leaveModes() { S.align = false; S.calib = null; refChanged(); }

function resetRef() { if (!curRef()) return; pushHistory(); S.refKey = null; curRef().transform = RefMath.IDENTITY.slice(); refChanged(); }

function removeRef() {
  const r = curRef(); if (!r) return;
  if (!confirm(tr('Retirer la référence « {0} » de ce secteur ?\nLe fichier image n\'est pas supprimé.', refName(r, 0)))) return;
  pushHistory(); S.refKey = null;
  const p = photo(); p.references = p.references.filter(x => x.rid !== r.rid);
  S.refSel = null; refChanged();
}

function stepOpacity(d) {
  const r = curRef(); if (!r) return;
  S.refVisible = true;
  refEdit('opacity', x => { x.opacity = Math.max(0, Math.min(1, Math.round((x.opacity + d) * 100) / 100)); });
}

function toggleRefVisible() {
  const p = photo();
  if (!p || !p.references.length) return toast(tr('Aucune référence pour cette photo : menu ⋯ › Photos du secteur › Image de référence › « Importer une image »'), 'warn');
  if (!curRef()) { S.refSel = p.references[0].rid; S.refVisible = true; } else S.refVisible = !S.refVisible;
  refChanged();
}

function rotateKey(d) {
  const r = curRef(); if (!r) return;
  const piv = S.ptr && S.ptr[0] >= 0 && S.ptr[0] <= 1 && S.ptr[1] >= 0 && S.ptr[1] <= 1 ? S.ptr : [0.5, 0.5];
  refEdit('rot', x => setTransform(x, RefMath.rotateAround(x.transform, refG(x), d, piv)));
}

// marqueurs temporaires du calage 2 points : carrés orange = points de la référence, ronds cyan = points de la photo
function calibMarkers(k) {
  const r = curRef();
  if (!S.calib || !r) return [];
  const g = refG(r), out = [];
  const pos = S.calib.pts.map(pt => pt.ref ? RefMath.toPhoto(r.transform, g, pt.ref) : pt.photo);
  for (let i = 0; i + 1 < pos.length; i += 2) {
    out.push(sv('line', {
      x1: pos[i][0] * S.W, y1: pos[i][1] * S.H, x2: pos[i + 1][0] * S.W, y2: pos[i + 1][1] * S.H,
      stroke: '#fff', 'stroke-width': 2 * k, 'stroke-dasharray': `${6 * k} ${4 * k}`, 'pointer-events': 'none',
    }));
  }
  pos.forEach((p, i) => {
    const isRef = i % 2 === 0, x = p[0] * S.W, y = p[1] * S.H, rr = 9 * k, col = isRef ? '#ff8a00' : '#00c8e0';
    out.push(isRef
      ? sv('rect', { x: x - rr, y: y - rr, width: 2 * rr, height: 2 * rr, fill: 'none', stroke: col, 'stroke-width': 3 * k, 'pointer-events': 'none' })
      : sv('circle', { cx: x, cy: y, r: rr, fill: 'none', stroke: col, 'stroke-width': 3 * k, 'pointer-events': 'none' }));
    out.push(sv('text', {
      x: x + 14 * k, y: y - 14 * k, fill: col, stroke: '#000', 'stroke-width': 3 * k,
      'paint-order': 'stroke', 'font-size': 16 * k, 'pointer-events': 'none',
    }, i < 2 ? 'A' : 'B'));
  });
  return out;
}

function calibClick(ev) {
  const r = curRef(), st = S.calib; if (!r || !st) return;
  const p = toNorm(ev);
  st.pts.push(st.step % 2 === 0 ? { ref: RefMath.toRef(r.transform, refG(r), p) } : { photo: p });
  st.step++;
  if (st.step < 4) { refChanged(); return; }
  const t = RefMath.align(st.pts[0].ref, st.pts[2].ref, st.pts[1].photo, st.pts[3].photo, refG(r));
  if (!t) { S.calib = { step: 0, pts: [] }; refChanged(); return toast(tr('Calage impossible : les deux points sont confondus'), 'err'); }
  pushHistory(); S.refKey = null;
  setTransform(r, t);
  S.calib = null; refChanged();
  toast(tr('Calage appliqué : échelle {0}, rotation {1}°', r.transform[2], r.transform[3]));
}


async function uploadRef(ev) {
  const f = ev.target.files[0]; ev.target.value = '';
  const p = photo();
  if (!f || !p) return;
  await withUpload(tr('Envoi de la référence'), async () => {
    const fd = new FormData();
    fd.append('kind', 'reference'); fd.append('mtime', String(S.mtime)); fd.append('file', f);
    toast(tr('Envoi de ') + f.name + '…');
    const res = await api(API + '/photo', { method: 'POST', body: fd });
    pushHistory(); S.refKey = null;
    const r = { rid: uid++, file: res.file, label: f.name.replace(/\.[^.]+$/, ''), url: res.url, w: res.w, h: res.h, opacity: res.opacity, transform: res.transform.slice() };
    p.references.push(r);
    S.refSel = r.rid; S.refVisible = true;
    refChanged();
    toast(tr('Référence ajoutée'));
  });
}


// ----- enregistrement automatique : conflit, rechargement, envoi de photos (l'envoi lui-même : snapshot() et send(), plus haut) -----
// Fichier modifié ailleurs : plus aucun enregistrement tant que l'utilisateur n'a pas choisi (jamais d'écrasement, jamais de boucle).
function showConflict() {
  el.banner.replaceChildren(Autosave.conflictBar(tr('secteur'), reloadFromDisk, keepMine));
  updateStatus();
}
