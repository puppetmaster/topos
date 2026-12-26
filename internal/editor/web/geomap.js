'use strict';
/* Carte pour choisir un point GPS (position du site, parking, pied de la falaise) — sans bibliothèque.

   GeoMath : projection Web Mercator des tuiles OpenStreetMap (fonctions pures, testées avec node, voir
   geomap_node_test.go). pickOnMap : fenêtre de carte (tuiles de tile.openstreetmap.org, seule origine externe
   admise par la politique de sécurité de l'éditeur, chargées seulement à l'ouverture) ; glisser pour déplacer,
   molette ou boutons pour zoomer, clic pour poser le repère ; au clavier : flèches, + et −, Entrée pose le repère
   au centre. La saisie manuelle reste toujours possible (hors ligne : la carte le dit). */
const GeoMath = (() => {
  const TILE = 256, MINZ = 2, MAXZ = 19;
  const MAXLAT = 85.05112878;
  const clampLat = lat => Math.max(-MAXLAT, Math.min(MAXLAT, lat));
  const size = z => TILE * 2 ** z;
  // point (degrés) -> pixel du monde au zoom z (origine en haut à gauche, x vers l'est, y vers le sud)
  function project(lat, lon, z) {
    const s = Math.sin(clampLat(lat) * Math.PI / 180);
    return { x: (lon + 180) / 360 * size(z), y: (0.5 - Math.log((1 + s) / (1 - s)) / (4 * Math.PI)) * size(z) };
  }
  // pixel du monde -> point (longitude ramenée dans [-180, 180))
  function unproject(x, y, z) {
    const n = Math.PI - 2 * Math.PI * y / size(z);
    let lon = x / size(z) * 360 - 180;
    lon = ((lon + 180) % 360 + 360) % 360 - 180;
    return { lat: 180 / Math.PI * Math.atan(Math.sinh(n)), lon };
  }
  // 5 décimales (environ 1 m), comme l'écriture des champs
  const round5 = v => Math.round(v * 1e5) / 1e5;
  // Tuiles d'une vue w × h centrée sur (lat, lon) au zoom z : [{ x, y, z, ux, left, top }] ; x reboucle autour du globe
  // (ux : colonne dans le monde déplié, qui distingue deux copies d'une tuile), les rangées hors du monde sont omises.
  function tiles(lat, lon, z, w, h) {
    const c = project(lat, lon, z), n = 2 ** z;
    const x0 = c.x - w / 2, y0 = c.y - h / 2;
    const out = [];
    for (let ty = Math.floor(y0 / TILE); ty * TILE < y0 + h; ty++) {
      if (ty < 0 || ty >= n) continue;
      for (let tx = Math.floor(x0 / TILE); tx * TILE < x0 + w; tx++) {
        out.push({ x: ((tx % n) + n) % n, y: ty, z, ux: tx, left: Math.round(tx * TILE - x0), top: Math.round(ty * TILE - y0) });
      }
    }
    return out;
  }
  const tileURL = t => `https://tile.openstreetmap.org/${t.z}/${t.x}/${t.y}.png`;
  // longueur d'une suite de points [lat, lon], en mètres (à plat ; comme model.Trail.Length)
  function length(pts) {
    const rad = Math.PI / 180;
    let sum = 0;
    for (let i = 1; i < pts.length; i++) {
      const [a, b] = pts[i - 1], [c, d] = pts[i];
      const s = Math.sin((c - a) * rad / 2), t = Math.sin((d - b) * rad / 2);
      sum += 2 * 6371008.8 * Math.asin(Math.min(1, Math.sqrt(s * s + Math.cos(a * rad) * Math.cos(c * rad) * t * t)));
    }
    return sum;
  }
  // Douglas-Peucker sans récursion (une trace peut avoir des dizaines de milliers de points), tolérance en mètres
  function thin(pts, tol) {
    const ky = 111195, kx = ky * Math.cos(pts[0][0] * Math.PI / 180);
    const keep = new Uint8Array(pts.length), todo = [[0, pts.length - 1]];
    keep[0] = keep[pts.length - 1] = 1;
    while (todo.length) {
      const [a, b] = todo.pop(), dx = (pts[b][1] - pts[a][1]) * kx, dy = (pts[b][0] - pts[a][0]) * ky, l2 = dx * dx + dy * dy;
      let far = tol, at = -1;
      for (let i = a + 1; i < b; i++) {
        const x = (pts[i][1] - pts[a][1]) * kx, y = (pts[i][0] - pts[a][0]) * ky;
        const u = l2 ? Math.max(0, Math.min(1, (x * dx + y * dy) / l2)) : 0, d = Math.hypot(x - u * dx, y - u * dy);
        if (d > far) { far = d; at = i; }
      }
      if (at > 0) { keep[at] = 1; todo.push([a, at], [at, b]); }
    }
    return pts.filter((_, i) => keep[i]);
  }
  // trace allégée : écarts de 3 m au plus, davantage s'il le faut pour tenir en max points ; 5 décimales
  function simplify(pts, max) {
    if (pts.length < 2) return [];
    let out = thin(pts, 3);
    for (let tol = 6; out.length > max; tol *= 2) out = thin(pts, tol);
    return out.map(p => [round5(p[0]), round5(p[1])]);
  }
  return { length, simplify, TILE, MINZ, MAXZ, project, unproject, round5, tiles, tileURL, clampLat };
})();
if (typeof module !== 'undefined') module.exports = GeoMath;

// Fenêtre de carte. o : { title, point ({ lat, lon } ou null : le point actuel), near ([{ lat, lon, label }] : autres
// points connus, montrés en gris pour se repérer) }. Promesse : { lat, lon } choisi (arrondi à 5 décimales), ou null.
function pickOnMap(o) {
  const near = (o.near || []).filter(p => p && Number.isFinite(p.lat) && Number.isFinite(p.lon));
  const start = o.point || near[0] || null;
  const v = start ? { lat: start.lat, lon: start.lon, z: o.point ? 16 : 14 } : { lat: 46.6, lon: 2.5, z: 5 }; // France entière
  let pick = o.point ? { lat: o.point.lat, lon: o.point.lon } : null;
  let ctl = null, failed = 0, loaded = 0;
  const tilesEl = h('div', { class: 'gm-tiles' });
  const pins = h('div', { class: 'gm-pins' });
  const status = h('p', { class: 'note gm-status', 'aria-live': 'polite' });
  const offline = h('p', { class: 'note gm-off', hidden: true }, tr('Carte indisponible (hors ligne ?) : saisissez les coordonnées à la main.'));
  const zoomBtn = (d, label) => h('button', { class: 'btn sm', type: 'button', 'aria-label': label, onclick: () => zoomAt(v.z + d) }, d > 0 ? '+' : '−');
  const box = h('div', { class: 'gmap', id: 'gmap', tabindex: 0, role: 'application', 'aria-label': tr('Carte : glisser pour déplacer, cliquer pour poser le repère ; au clavier, flèches, + et −, Entrée pose le repère au centre') },
    tilesEl, pins, h('span', { class: 'gm-cross', 'aria-hidden': 'true' }),
    h('div', { class: 'gm-zoom' }, zoomBtn(1, tr('Zoomer')), zoomBtn(-1, tr('Dézoomer'))),
    h('div', { class: 'gm-attr' }, '© ', h('a', { href: 'https://www.openstreetmap.org/copyright', target: '_blank', rel: 'noopener noreferrer' }, tr('contributeurs OpenStreetMap'))));
  const dims = () => ({ w: box.clientWidth || 600, h: box.clientHeight || 380 });
  // pixel de la fenêtre <-> point
  const toPoint = (px, py) => { const { w, h: hh } = dims(), c = GeoMath.project(v.lat, v.lon, v.z); return GeoMath.unproject(c.x - w / 2 + px, c.y - hh / 2 + py, v.z); };
  const toPixel = p => { const { w, h: hh } = dims(), c = GeoMath.project(v.lat, v.lon, v.z), q = GeoMath.project(p.lat, p.lon, v.z); return { x: q.x - c.x + w / 2, y: q.y - c.y + hh / 2 }; };
  const imgs = new Map(); // tuiles gardées d'un rendu à l'autre (pas de rechargement au glisser)
  function render() {
    const { w, h: hh } = dims();
    const want = new Set();
    for (const t of GeoMath.tiles(v.lat, v.lon, v.z, w, hh)) {
      const url = GeoMath.tileURL(t);
      const id = `${t.z}/${t.ux}/${t.y}`;
      want.add(id);
      let img = imgs.get(id);
      if (!img) {
        img = h('img', { src: url, alt: '', draggable: 'false', referrerpolicy: 'origin', class: 'gm-tile' });
        img.addEventListener('load', () => { loaded++; offline.hidden = true; });
        img.addEventListener('error', () => { failed++; if (!loaded && failed >= 2) offline.hidden = false; });
        imgs.set(id, img); tilesEl.append(img);
      }
      img.style.transform = `translate(${t.left}px, ${t.top}px)`;
    }
    for (const [id, img] of imgs) if (!want.has(id)) { img.remove(); imgs.delete(id); }
    pins.replaceChildren(
      ...near.map(p => pin(p, 'gm-near', p.label)),
      pick ? pin(pick, 'gm-pick', tr('Point choisi')) : null);
    status.textContent = pick ? tr('Point choisi : {0}, {1}', GeoMath.round5(pick.lat), GeoMath.round5(pick.lon)) : tr('Cliquez sur la carte pour poser le repère.');
    if (ctl) ctl.sync();
  }
  function pin(p, cls, label) {
    const q = toPixel(p);
    // position par le CSSOM (un attribut style serait refusé par la politique de sécurité)
    const e = h('span', { class: 'gm-pin ' + cls, title: label || '' });
    e.style.transform = `translate(${Math.round(q.x)}px, ${Math.round(q.y)}px)`;
    return e;
  }
  function zoomAt(z, px, py) {
    z = Math.max(GeoMath.MINZ, Math.min(GeoMath.MAXZ, z));
    if (z === v.z) return;
    const { w, h: hh } = dims();
    if (px === undefined) { px = w / 2; py = hh / 2; }
    // le point sous le curseur reste sous le curseur
    const under = toPoint(px, py);
    v.z = z;
    const q = GeoMath.project(under.lat, under.lon, z);
    const c = GeoMath.unproject(q.x - px + w / 2, q.y - py + hh / 2, z);
    v.lat = c.lat; v.lon = c.lon;
    render();
  }
  function panBy(dx, dy) {
    const c = GeoMath.project(v.lat, v.lon, v.z);
    const n = GeoMath.unproject(c.x + dx, Math.max(0, Math.min(GeoMath.TILE * 2 ** v.z, c.y + dy)), v.z);
    v.lat = n.lat; v.lon = n.lon;
    render();
  }
  // souris / doigt : glisser déplace, un clic sans déplacement pose le repère
  let drag = null;
  box.addEventListener('pointerdown', ev => {
    if (ev.button !== 0 || ev.target.closest('button, a')) return;
    drag = { x: ev.clientX, y: ev.clientY, moved: false, id: ev.pointerId };
    box.setPointerCapture(ev.pointerId);
  });
  box.addEventListener('pointermove', ev => {
    if (!drag || ev.pointerId !== drag.id) return;
    const dx = ev.clientX - drag.x, dy = ev.clientY - drag.y;
    if (!drag.moved && Math.hypot(dx, dy) < 4) return;
    drag.moved = true; box.classList.add('dragging');
    drag.x = ev.clientX; drag.y = ev.clientY;
    panBy(-dx, -dy);
  });
  const end = ev => {
    if (!drag || ev.pointerId !== drag.id) return;
    const d = drag; drag = null; box.classList.remove('dragging');
    if (!d.moved && ev.type === 'pointerup') {
      const r = box.getBoundingClientRect();
      pick = toPoint(ev.clientX - r.left, ev.clientY - r.top);
      render();
    }
  };
  box.addEventListener('pointerup', end);
  box.addEventListener('pointercancel', end);
  box.addEventListener('wheel', ev => {
    ev.preventDefault();
    const r = box.getBoundingClientRect();
    zoomAt(v.z + (ev.deltaY < 0 ? 1 : -1), ev.clientX - r.left, ev.clientY - r.top);
  }, { passive: false });
  box.addEventListener('dblclick', ev => { ev.preventDefault(); });
  box.addEventListener('keydown', ev => {
    if (ev.target !== box) return;
    const step = 80;
    const k = { ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step] }[ev.key];
    if (k) { ev.preventDefault(); panBy(k[0], k[1]); }
    else if (ev.key === '+' || ev.key === '=') { ev.preventDefault(); zoomAt(v.z + 1); }
    else if (ev.key === '-') { ev.preventDefault(); zoomAt(v.z - 1); }
    else if (ev.key === 'Enter') { ev.preventDefault(); ev.stopPropagation(); pick = { lat: v.lat, lon: v.lon }; render(); }
  });
  const done = dialog({
    title: o.title || tr('Choisir sur la carte'), confirm: tr('Utiliser ce point'), wide: true,
    body: c => { ctl = c; return [box, status, offline]; },
    valid: () => !!pick,
  });
  // dialog() a posé la fenêtre dans la page : la carte a sa taille (pas de requestAnimationFrame, suspendu en arrière-plan)
  render(); box.focus();
  // fenêtre redimensionnée : tuiles recalculées
  const onResize = () => render();
  window.addEventListener('resize', onResize);
  return done.then(r => { window.removeEventListener('resize', onResize); return r ? { lat: GeoMath.round5(pick.lat), lon: GeoMath.round5(pick.lon) } : null; });
}

// Bouton « Choisir sur la carte… » d'un champ de position : point() renvoie le point actuel (ou null), near() les
// autres points connus, set(p) écrit le point choisi.
function mapButton(o) {
  return h('button', { class: 'btn sm', type: 'button', id: o.id, disabled: !!o.disabled, onclick: async () => {
    const p = await pickOnMap({ title: o.title, point: o.point(), near: o.near ? o.near() : [] });
    if (p) o.set(p);
  } }, tr('Choisir sur la carte…'));
}
