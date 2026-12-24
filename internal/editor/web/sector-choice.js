'use strict';
// ----- voie choisie (model.Choice) : la note en dégaines, les textes de la fiche et le cadre de son zoom -----
// r.choice : { draws, why, crux, tips, frame } ou null ; r.autoFrame : cadre automatique donné par le serveur (lecture
// seule). Le cadre du zoom est sur la photo du tracé principal (r.lines[0]) ; tiré à la souris, « Automatique » le retire.

// nom de chaque note (1 à 3 dégaines), model.ChoiceLabels
const choiceLabel = d => ['', tr('Belle voie'), tr('Très belle voie'), tr('Incontournable')][d];
const CHOICE_FULL = 3; // model.FullPageDraws
const CHOICE_TEXT_MAX = 2000; // model.MaxChoiceText

// une dégaine (même dessin que le PDF et le site) ; on : comptée
function quickdrawSvg(on) {
  return sv('svg', { class: 'qd' + (on ? ' on' : ''), viewBox: '0 0 10 40', 'aria-hidden': 'true' }, [
    sv('rect', { class: 'qd-band', x: 2.9, y: 11, width: 4.4, height: 18, rx: 1.4 }),
    sv('rect', { class: 'qd-end', x: 2.4, y: 11, width: 5.4, height: 3.4, rx: 1.6 }),
    sv('rect', { class: 'qd-end', x: 2.4, y: 25.6, width: 5.4, height: 3.4, rx: 1.6 }),
    sv('g', { class: 'qd-metal' }, [
      sv('path', { d: 'M7.6 1.3C4.8-.4 1.8.6 1.7 4.4V9.6C1.8 13.2 5.6 13.9 8.2 12.5 9.3 11.9 9.5 10.8 9.2 9.9M8.9 9.4 8.3 2.1' }),
      sv('path', { d: 'M7.6 38.7C4.8 40.4 1.8 39.4 1.7 35.6V30.4C1.8 26.8 5.6 26.1 8.2 27.5 9.3 28.1 9.5 29.2 9.2 30.1M8.9 30.6C7 32.8 7.2 35.8 8.3 37.9' })])]);
}
function drawsIcons(n) {
  return h('span', { class: 'draws', 'aria-hidden': 'true' }, [0, 1, 2].map(i => quickdrawSvg(i < n)));
}

// cadre du zoom en vigueur : réglé, sinon automatique ; null sans tracé principal
const choiceFrame = r => (r.choice && r.choice.frame) || r.autoFrame || null;

// la carte « Voie choisie » de la fiche
function choiceCard(r) {
  const c = r.choice;
  const card = h('details', { class: 'card', id: 'f-choice-card', open: c ? true : null },
    h('summary', null, h('span', { class: 'cardtitle' }, tr('Voie choisie')),
      h('span', { class: 'cardsum', id: 'f-choice-sum' }, c ? [drawsIcons(c.draws), ' ', choiceLabel(c.draws)] : tr('non'))));
  const set = fn => { field(fn); renderForm(); };
  const body = h('div', { class: 'cardbody' },
    h('label', { class: 'inline' }, h('input', { type: 'checkbox', id: 'f-choice', checked: !!c, onchange: ev => set(() => {
      r.choice = ev.target.checked ? { draws: 1, why: '', crux: '', tips: '', frame: null } : null;
    }) }), tr('Mettre cette voie en avant (fiche détaillée dans le PDF)')));
  if (c) {
    body.append(
      h('div', { class: 'seg choiceseg', id: 'f-draws', role: 'group', 'aria-label': tr('Note') }, [1, 2, 3].map(d =>
        h('button', { type: 'button', class: 'btn sm', 'aria-pressed': String(c.draws === d), id: 'f-draws-' + d, title: choiceLabel(d),
          onclick: () => set(() => { c.draws = d; }) }, drawsIcons(d), h('span', null, choiceLabel(d))))),
      h('p', { class: 'note', id: 'f-choice-page' }, choicePageNote(r)),
      ...[['why', tr('Pourquoi on l\'aime')], ['crux', tr('Le pas clé')], ['tips', tr('Conseils')]].map(([k, lab]) =>
        h('label', null, lab, h('textarea', { id: 'f-choice-' + k, rows: 3, maxlength: CHOICE_TEXT_MAX, value: c[k] || '',
          oninput: ev => field(() => { c[k] = ev.target.value; }) }))),
      choiceFrameRow(r), h('div', { class: 'choicethumb', id: 'f-choice-thumb' }, choiceThumbKids(r)));
  }
  card.append(body);
  return card;
}

// ce que la fiche imprime de la photo du tracé principal de r (ChoiceZoom.printed) ; null sans tracé ni zone
function choicePrinted(r) {
  const l = r.lines[0], f = choiceFrame(r), p = l && S.photos.find(q => q.id === l.photo);
  if (!r.choice || !f || !p || !(p.w > 0 && p.h > 0) || l.points.length < 2) return null;
  const q = ChoiceZoom.printed(r.choice.draws, p.w / p.h, f, S.choiceZone);
  return q && { p, f, ...q };
}

// la page de la fiche : celle de la note, ou la page entière que prend une demi-page dont le cadre ne tient pas
function choicePageNote(r) {
  if (r.choice.draws >= CHOICE_FULL) return tr('Fiche sur une page entière.');
  const q = choicePrinted(r);
  return q && q.full ? tr('Fiche sur une page entière : le cadre ne tient pas sur une demi-page.') : tr('Fiche sur une demi-page.');
}

// vignette « Zone imprimée » : la photo du tracé, ce que la fiche n'imprime pas assombri, le cadre du zoom en tirets
function choiceThumbKids(r) {
  const q = choicePrinted(r);
  if (!q) return [];
  const { p, f, rect: z } = q, W = p.w, H = p.h;
  const rc = (x, y, w, hh) => `M${x * W} ${y * H}h${w * W}v${hh * H}h${-w * W}z`;
  return [
    h('div', { class: 'k' }, tr('Zone imprimée')),
    h('div', { class: 'thumbbox', style: { aspectRatio: `${W} / ${H}` } },
      h('img', { src: p.url, alt: '', draggable: 'false' }),
      sv('svg', { viewBox: `0 0 ${W} ${H}`, preserveAspectRatio: 'none', 'aria-hidden': 'true' }, [
        sv('path', { class: 'shade', id: 'f-choice-thumb-shade', d: rc(0, 0, 1, 1) + rc(z.x, z.y, z.w, z.h), 'fill-rule': 'evenodd', 'data-rect': z.x.toFixed(4) + ',' + z.y.toFixed(4) + ',' + z.w.toFixed(4) + ',' + z.h.toFixed(4) }),
        sv('rect', { class: 'edge', x: z.x * W, y: z.y * H, width: z.w * W, height: z.h * H }),
        // le tracé (points bruts, sans lissage) : situe la voie dans la zone
        sv('path', { class: 'route', id: 'f-choice-thumb-route', d: 'M' + r.lines[0].points.map(pt => `${pt[0] * W} ${pt[1] * H}`).join(' L') }),
        sv('rect', { class: 'frame', x: f[0] * W, y: f[1] * H, width: f[2] * W, height: f[3] * H })])),
    h('p', { class: 'note' }, tr('Ce que la fiche montre de la photo ; le cadre du zoom est en tirets.'))];
}
// remet la vignette à jour (cadre ou tracé modifié)
function refreshChoiceThumb() {
  const box = document.getElementById('f-choice-thumb'), r = selRoute();
  if (box && r && r.choice) box.replaceChildren(...choiceThumbKids(r));
}

// cadre du zoom : automatique ou réglé ; « Régler sur la photo » le fait tirer sur la photo du tracé
function choiceFrameRow(r) {
  const c = r.choice, l = r.lines[0];
  if (!l || l.points.length < 2) return h('p', { class: 'note', id: 'f-choice-frame' }, tr('Tracez la voie : sa fiche montrera un zoom sur son tracé.'));
  return h('div', { class: 'row', id: 'f-choice-frame' },
    h('span', { class: 'k' }, tr('Zoom')),
    h('span', { class: 'note' }, c.frame ? tr('cadre réglé') : tr('cadre automatique, autour du tracé')),
    h('button', { type: 'button', class: 'btn sm', id: 'f-choice-frame-set', title: tr('Le cadre prend les proportions de la fiche : ce qu\'il entoure est ce que la fiche montre'), onclick: () => startChoiceFrame(r) }, tr('Régler sur la photo')),
    c.frame ? h('button', { type: 'button', class: 'btn sm', id: 'f-choice-frame-auto', onclick: () => { field(() => { c.frame = null; }); renderForm(); } }, tr('Automatique')) : null);
}

// proportions (largeur / hauteur) de la zone nette imprimée du zoom de la fiche de r : le cadre les prend, pour que ce
// qu'il entoure soit ce que la fiche montre ; null : libre (zone inconnue)
function choiceFrameRatio(r) {
  const z = S.choiceZone && (r.choice.draws >= CHOICE_FULL ? S.choiceZone.full : S.choiceZone.half);
  return z && z[0] > 0 && z[1] > 0 ? z[0] / z[1] : null;
}
// le coin b du cadre tiré depuis a, ramené aux proportions ratio (en pixels de la photo) : le cadre contient le tirage,
// réduit au besoin pour rester dans la photo
function fitChoiceFrame(a, b, ratio) {
  if (!ratio) return b;
  const sx = b[0] >= a[0] ? 1 : -1, sy = b[1] >= a[1] ? 1 : -1;
  let w = Math.abs(b[0] - a[0]) * S.W, hh = Math.abs(b[1] - a[1]) * S.H;
  if (w < hh * ratio) w = hh * ratio; else hh = w / ratio;
  const k = Math.min(1, (sx > 0 ? 1 - a[0] : a[0]) * S.W / (w || 1), (sy > 0 ? 1 - a[1] : a[1]) * S.H / (hh || 1));
  return [a[0] + sx * w * k / S.W, a[1] + sy * hh * k / S.H];
}

// tirer le cadre du zoom sur la photo du tracé principal (Échap : annuler)
function startChoiceFrame(r) {
  const pid = r.lines[0].photo;
  if (S.photoId !== pid) setPhoto(pid);
  freeStage();
  const cover = h('div', { class: 'zoomframe-cover', id: 'choice-frame-cover', title: tr('Tirez le cadre du zoom de la fiche (Échap : annuler)') });
  const box = h('div', { class: 'zoomframe-box', hidden: true });
  cover.append(box);
  el.stage.append(cover);
  toast(tr('Tirez le cadre du zoom de la fiche (Échap : annuler)'), 'info');
  let a = null, b = null;
  const ratio = choiceFrameRatio(r);
  const sr = () => el.stage.getBoundingClientRect(), wr = () => el.world.getBoundingClientRect();
  const norm = ev => { const q = wr(); return [clamp01((ev.clientX - q.left) / q.width), clamp01((ev.clientY - q.top) / q.height)]; };
  const draw = () => {
    const q = wr(), s = sr();
    const x0 = Math.min(a[0], b[0]), x1 = Math.max(a[0], b[0]), y0 = Math.min(a[1], b[1]), y1 = Math.max(a[1], b[1]);
    Object.assign(box.style, { left: (q.left - s.left + x0 * q.width) + 'px', top: (q.top - s.top + y0 * q.height) + 'px',
      width: ((x1 - x0) * q.width) + 'px', height: ((y1 - y0) * q.height) + 'px' });
    box.hidden = false;
  };
  const end = () => { cover.remove(); document.removeEventListener('keydown', esc, true); };
  const esc = ev => { if (ev.key === 'Escape') { ev.preventDefault(); ev.stopPropagation(); end(); } };
  document.addEventListener('keydown', esc, true);
  cover.addEventListener('pointerdown', ev => { ev.preventDefault(); ev.stopPropagation(); cover.setPointerCapture(ev.pointerId); a = norm(ev); b = a; draw(); });
  cover.addEventListener('pointermove', ev => { ev.stopPropagation(); if (a) { b = fitChoiceFrame(a, norm(ev), ratio); draw(); } });
  cover.addEventListener('pointerup', ev => {
    ev.stopPropagation();
    if (!a) return;
    b = fitChoiceFrame(a, norm(ev), ratio); end();
    const x0 = Math.min(a[0], b[0]), x1 = Math.max(a[0], b[0]), y0 = Math.min(a[1], b[1]), y1 = Math.max(a[1], b[1]);
    if (x1 - x0 < 0.05 || y1 - y0 < 0.05) { toast(tr('Cadre trop petit'), 'warn'); return; } // model.MinFrameSide
    field(() => { r.choice.frame = [x0, y0, x1 - x0, y1 - y0].map(r4); });
    renderForm();
  });
}

// le cadre du zoom sur la photo (voie choisie sélectionnée, sur la photo de son tracé) : tirets, non cliquable
function choiceFrameSvg(k) {
  const r = selRoute();
  if (!r || !r.choice || !r.lines[0] || r.lines[0].photo !== S.photoId) return null;
  const f = choiceFrame(r);
  if (!f) return null;
  const a = { x: f[0] * S.W, y: f[1] * S.H, width: f[2] * S.W, height: f[3] * S.H, fill: 'none', 'pointer-events': 'none' };
  return sv('g', { class: 'choice-frame', id: 'choice-frame' }, [
    sv('rect', Object.assign({ stroke: 'rgba(0,0,0,.55)', 'stroke-width': 3 * k }, a)),
    sv('rect', Object.assign({ stroke: '#fff', 'stroke-width': 1.5 * k, 'stroke-dasharray': `${6 * k} ${4 * k}` }, a))]);
}
