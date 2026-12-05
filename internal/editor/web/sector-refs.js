'use strict';
/* Éditeur de secteur : images de référence (calques de calage).
   Fragment de la fermeture historique d'editorPage : ces déclarations sont de portée globale (partagées par les
   scripts de l'éditeur, voir DESIGN.md) ; les instructions s'exécutent dans initRefs(), appelée par editorPage()
   dans l'ordre des fichiers. */

const curRef = () => { const p = photo(); return (p && S.refSel != null && p.references.find(r => r.rid === S.refSel)) || null; };

const refG = r => ({ W: S.W, H: S.H, aspect: (r.w && r.h) ? r.w / r.h : 1 });

const refName = (r, i) => r.label || (r.file.split('/').pop() || `Référence ${i + 1}`);


// dessine la référence sous les tracés, dans le même conteneur zoom/pan (la photo)
function applyRef() {
  const r = curRef();
  if (!r || !(S.refVisible || S.refCompare)) { el.ref.style.display = 'none'; return; }
  if (el.ref.dataset.rid !== String(r.rid)) { el.ref.dataset.rid = r.rid; el.ref.src = r.w && r.h ? mediaAt(r.url, 1024, r.w) : r.url; } // calque : 2048 px suffisent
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


function buildRefPanel() {
  const num = (i, label, step, min) => {
    const inp = h('input', { type: 'number', step, min, title: label, oninput: ev => {
      const v = parseFloat(ev.target.value);
      if (!isFinite(v) || (i === 2 && v < 0.02)) return;
      refEdit('t' + i, r => setT(r, i, i === 3 ? Math.round(v * 100) / 100 : Math.round(v * 1e4) / 1e4));
    } });
    el['refT' + i] = inp;
    return h('label', null, label, inp);
  };
  el.refSel = h('select', { title: 'Référence affichée', onchange: ev => { S.refSel = ev.target.value === '' ? null : +ev.target.value; if (S.refSel != null) S.refVisible = true; ev.target.blur(); refChanged(); } });
  el.refLabel = h('input', { type: 'text', placeholder: 'Libellé (facultatif)', oninput: ev => refEdit('label', r => { r.label = ev.target.value; }) });
  el.refOp = h('input', { type: 'range', min: 0, max: 1, step: 0.05, title: 'Opacité ([ et ])', oninput: ev => refEdit('opacity', r => { r.opacity = Math.round(ev.target.value * 100) / 100; }), onchange: ev => ev.target.blur() });
  el.refOpVal = h('span', { class: 'val' });
  el.refShow = h('input', { type: 'checkbox', checked: true, onchange: ev => { S.refVisible = ev.target.checked; ev.target.blur(); refChanged(); } });
  el.refAlign = h('button', { class: 'btn sm', title: 'Caler : glisser pour déplacer la référence (A)', onclick: toggleAlign }, 'Caler');
  el.refCalib = h('button', { class: 'btn sm', title: 'Calage sur 2 points correspondants', onclick: startCalib }, 'Calage 2 points');
  el.refReset = h('button', { class: 'btn sm', title: 'Remettre le calage à l\'identité', onclick: resetRef }, 'Réinitialiser');
  el.refDel = h('button', { class: 'btn sm danger', title: 'Retirer cette référence du secteur (le fichier image est conservé)', onclick: removeRef }, 'Retirer');
  el.refFile = h('input', { type: 'file', accept: 'image/jpeg,image/png', hidden: true, onchange: uploadRef });
  el.refImport = h('button', { class: 'btn sm', onclick: () => { if (!photo()) return toast('Ce secteur n\'a pas de photo', 'warn'); el.refFile.click(); } }, 'Importer une référence');
  el.refBox = h('div', { class: 'refpanel' },
    h('p', { class: 'note', style: { marginTop: 0 } }, 'Une autre image posée sur la photo, à caler pour comparer (touches V, C, A, [ ]).'),
    h('label', null, 'Affichée', el.refSel),
    h('label', { class: 'inline', style: { marginTop: '.75rem' } }, el.refShow, 'Visible (V) · maintenir C : 100 %'),
    h('label', null, 'Libellé', el.refLabel),
    h('label', null, 'Opacité ', el.refOpVal, el.refOp),
    h('div', { class: 'row4' }, num(0, 'Décalage →', 0.001), num(1, 'Décalage ↓', 0.001), num(2, 'Taille', 0.01, 0.02), num(3, 'Rotation °', 0.25)),
    h('div', { class: 'actions' }, el.refAlign, el.refCalib, el.refReset),
    h('div', { class: 'actions' }, el.refImport, el.refDel), el.refFile);
  return el.refBox;
}

function renderRefPanel() {
  const p = photo(), r = curRef(), refs = p ? p.references : [];
  const sig = refs.map(x => x.rid + ':' + refName(x, 0)).join('|') + '#' + S.refSel;
  if (el.refSel.dataset.sig !== sig) {
    el.refSel.replaceChildren(h('option', { value: '' }, 'Aucune'), ...refs.map((x, i) => h('option', { value: x.rid }, refName(x, i))));
    el.refSel.dataset.sig = sig;
  }
  el.refSel.value = S.refSel == null ? '' : String(S.refSel);
  const setVal = (inp, v) => { if (document.activeElement !== inp) inp.value = v; };
  setVal(el.refLabel, r ? r.label : '');
  setVal(el.refOp, r ? r.opacity : 0.5);
  el.refOpVal.textContent = r ? Math.round(r.opacity * 100) + ' %' : '';
  el.refShow.checked = S.refVisible;
  for (let i = 0; i < 4; i++) setVal(el['refT' + i], r ? r.transform[i] : '');
  for (const c of [el.refLabel, el.refOp, el.refShow, el.refAlign, el.refCalib, el.refReset, el.refDel, el.refT0, el.refT1, el.refT2, el.refT3]) c.disabled = !r;
  el.refImport.disabled = !p;
  el.refAlign.classList.toggle('active', S.align);
  el.refCalib.classList.toggle('active', !!S.calib);
}

function needRef() { if (curRef()) return true; toast('Choisissez ou importez d\'abord une image de référence (onglet Secteur › Image de référence)', 'warn'); return false; }

function toggleAlign() {
  if (S.align) { S.align = false; refChanged(); return; }
  if (!needRef()) return;
  S.align = true; S.calib = null; S.refVisible = true; refChanged();
}

function startCalib() {
  if (S.calib) { S.calib = null; refChanged(); return; }
  if (!needRef()) return;
  S.calib = { step: 0, pts: [] }; S.align = false; S.refVisible = true; refChanged();
}

function leaveModes() { S.align = false; S.calib = null; refChanged(); }

function resetRef() { if (!curRef()) return; pushHistory(); S.refKey = null; curRef().transform = RefMath.IDENTITY.slice(); refChanged(); }

function removeRef() {
  const r = curRef(); if (!r) return;
  if (!confirm(`Retirer la référence « ${refName(r, 0)} » de ce secteur ?\nLe fichier image n'est pas supprimé.`)) return;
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
  if (!p || !p.references.length) return toast('Aucune référence pour cette photo : « Importer une référence »', 'warn');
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
  if (!t) { S.calib = { step: 0, pts: [] }; refChanged(); return toast('Calage impossible : les deux points sont confondus', 'err'); }
  pushHistory(); S.refKey = null;
  setTransform(r, t);
  S.calib = null; refChanged();
  toast(`Calage appliqué : échelle ${r.transform[2]}, rotation ${r.transform[3]}°`);
}


async function uploadRef(ev) {
  const f = ev.target.files[0]; ev.target.value = '';
  const p = photo();
  if (!f || !p) return;
  await withUpload('Envoi de la référence', async () => {
    const fd = new FormData();
    fd.append('kind', 'reference'); fd.append('mtime', String(S.mtime)); fd.append('file', f);
    toast('Envoi de ' + f.name + '…');
    const res = await api(API + '/photo', { method: 'POST', body: fd });
    pushHistory(); S.refKey = null;
    const r = { rid: uid++, file: res.file, label: f.name.replace(/\.[^.]+$/, ''), url: res.url, w: res.w, h: res.h, opacity: res.opacity, transform: res.transform.slice() };
    p.references.push(r);
    S.refSel = r.rid; S.refVisible = true;
    refChanged();
    toast('Référence ajoutée');
  });
}


// ----- enregistrement automatique : conflit, rechargement, envoi de photos (l'envoi lui-même : snapshot() et send(), plus haut) -----
// Fichier modifié ailleurs : plus aucun enregistrement tant que l'utilisateur n'a pas choisi (jamais d'écrasement, jamais de boucle).
function showConflict() {
  el.banner.replaceChildren(Autosave.conflictBar('secteur', reloadFromDisk, keepMine));
  updateStatus();
}
