'use strict';
// Réglage du style d'un tracé : épaisseur (facteur), trait (plein, pointillés, tirets) et liseré
// (automatique, aucun, couleur). Même contrôle pour le thème (lines), une photo (line_style) et
// une voie (line.style). get() : style courant ({ width, dash, halo }, champs absents hérités) ;
// set(s) : écrit le nouveau style ; inherit : les champs peuvent être hérités (photo, voie),
// libellé du niveau dont ils héritent (« la photo », « le thème ») ; sinon chaque champ a une valeur.
/**
 * @param {{ idp: string, get: () => any, set: (s: any) => void, inherit?: string, disabled?: () => boolean }} o
 */
function LineStyleCtl({ idp, get, set, inherit = '', disabled = undefined }) {
  const DASHES = [['solid', tr('Plein')], ['dotted', tr('Pointillés')], ['dashed', tr('Tirets')]];
  const r2 = x => Math.round(x * 100) / 100;
  const put = patch => {
    const s = { ...get(), ...patch };
    for (const k of Object.keys(s)) if (s[k] === '' || s[k] == null || (inherit && k === 'width' && s[k] === 1)) delete s[k];
    set(s);
    refresh();
  };
  const wVal = h('span', { class: 'val' });
  const width = h('input', { type: 'range', id: idp + '-width', min: 0.3, max: 3, step: 0.05, 'aria-label': tr('Épaisseur du trait'),
    oninput: ev => put({ width: r2(+ev.target.value) }) });
  const wReset = h('button', { type: 'button', class: 'btn sm icon', id: idp + '-widthr', title: inherit ? tr('Comme ') + inherit : tr('Épaisseur normale'), 'aria-label': inherit ? tr('Épaisseur comme ') + inherit : tr('Épaisseur normale'),
    onclick: () => put({ width: inherit ? null : 1 }) }, '⟲');
  const dashBtns = (inherit ? [['', tr('Hérité')]] : []).concat(DASHES).map(([v, t]) => h('button', { type: 'button', class: 'btn sm', 'data-dash': v,
    title: v === '' ? tr('Comme ') + inherit : t, onclick: () => put({ dash: v }) }, t));
  const dash = h('div', { class: 'seg', id: idp + '-dash', role: 'group', 'aria-label': tr('Trait') }, dashBtns);
  const color = h('input', { type: 'color', id: idp + '-halocolor', 'aria-label': tr('Couleur du liseré'), oninput: ev => put({ halo: ev.target.value.toLowerCase() }) });
  const halo = h('select', { id: idp + '-halo', 'aria-label': tr('Liseré'), onchange: ev => {
    const v = ev.target.value;
    put({ halo: v === '#' ? (color.value || '#ffffff').toLowerCase() : v });
  } }, (inherit ? [['', tr('comme {0}', inherit)]] : []).concat([['auto', tr('automatique (blanc, ou sombre sous une couleur claire)')], ['none', tr('aucun')], ['#', tr('couleur…')]]).map(([v, t]) => h('option', { value: v }, t)));
  function refresh() {
    const s = get() || {}, off = !!(disabled && disabled());
    const w = s.width || 1;
    width.value = w; wVal.textContent = '×' + w.toFixed(2);
    wReset.disabled = off || (inherit ? !s.width : w === 1);
    width.disabled = off;
    for (const b of dashBtns) { b.setAttribute('aria-pressed', String(b.dataset.dash === (s.dash || ''))); b.disabled = off; }
    const hv = s.halo || '';
    halo.value = hv.startsWith('#') ? '#' : hv;
    color.hidden = !hv.startsWith('#');
    if (hv.startsWith('#')) color.value = hv;
    halo.disabled = color.disabled = off;
  }
  refresh();
  const el = h('div', { class: 'linestyle', id: idp },
    h('span', { class: 'k' }, tr('Épaisseur')), h('span', { class: 'rangerow' }, width, wVal, wReset),
    h('span', { class: 'k' }, tr('Trait')), dash,
    h('span', { class: 'k' }, tr('Liseré')), h('span', { class: 'rangerow' }, halo, color));
  return { el, refresh };
}
