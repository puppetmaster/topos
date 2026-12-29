'use strict';
/* Cartes de l'éditeur : choisir un point GPS (position du site, parking, pied de la falaise), tracer le sentier
   d'approche — sans bibliothèque.

   GeoMath : projection Web Mercator des tuiles OpenStreetMap et calculs sur les traces (fonctions pures, testées avec
   node, voir geomap_node_test.go). mapView : la carte elle-même (tuiles de tile.openstreetmap.org, seule origine externe
   admise par la politique de sécurité de l'éditeur, chargées seulement à l'ouverture) et ses gestes, au doigt, au stylet
   et à la souris. pickOnMap : le point visé est au centre, on déplace la carte dessous (le doigt ne le cache jamais).
   drawTrailOnMap : le sentier se dessine d'un trait ou point par point, puis se corrige. La saisie manuelle reste
   toujours possible (hors ligne : la carte le dit). */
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
  // mètres par pixel de la carte, à cette latitude et à ce zoom
  const metersPerPixel = (lat, z) => 40075016.686 * Math.cos(lat * Math.PI / 180) / size(z);
  // vue { lat, lon, z } qui montre tous les points [lat, lon] dans w × h, avec une marge ; un seul point : zoom maxZ
  function fit(pts, w, h, margin, maxZ) {
    const q = pts.map(p => project(p[0], p[1], 0)), xs = q.map(p => p.x), ys = q.map(p => p.y);
    const x0 = Math.min(...xs), x1 = Math.max(...xs), y0 = Math.min(...ys), y1 = Math.max(...ys);
    const k = Math.min(Math.max(40, w - 2 * margin) / Math.max(x1 - x0, 1e-9), Math.max(40, h - 2 * margin) / Math.max(y1 - y0, 1e-9));
    return { ...unproject((x0 + x1) / 2, (y0 + y1) / 2, 0), z: Math.max(MINZ, Math.min(maxZ, Math.log2(k))) };
  }
  // Ajoute un trait (ou un seul point) au sentier, par le bout le plus proche de son début (dist : distance entre deux
  // points, en pixels) ; near : à cette distance, le début du trait repart du bout même. Renvoie une nouvelle liste.
  function join(trail, stroke, dist, near) {
    if (!trail.length || !stroke.length) return trail.concat(stroke);
    const a = dist(trail[0], stroke[0]), b = dist(trail[trail.length - 1], stroke[0]), atStart = trail.length > 1 && a < b;
    const add = stroke.length > 1 && Math.min(a, b) <= near ? stroke.slice(1) : stroke;
    return atStart ? add.slice().reverse().concat(trail) : trail.concat(add);
  }
  return { length, simplify, thin, metersPerPixel, fit, join, TILE, MINZ, MAXZ, project, unproject, round5, tiles, tileURL, clampLat };
})();
if (typeof module !== 'undefined') module.exports = GeoMath;

// ----- la carte -----
const GM_MAXV = 20; // dernier zoom : les tuiles du zoom 19, agrandies
const GM_TAP = { mouse: 4, touch: 10, pen: 10 }; // déplacement (px) au-delà duquel un appui n'est plus un clic

// Carte à gestes : un doigt déplace, deux doigts zooment, molette, boutons, flèches et + −. o :
// { view ({ lat, lon, z }), label, paint() (couche au-dessus de la carte, à chaque mouvement), centerZoom (la molette garde le
//   centre), tap(point, px, type), grab(px, type) (rend { move(px), up(moved), cancel() } pour prendre le geste à la carte,
//   sinon null), moving(on), key(ev) (rend true si la touche a servi) }.
function mapView(o) {
  const v = o.view;
  let failed = 0, loaded = 0;
  /** @type {{ z: number, ax: number, ay: number, el: any, imgs: Map<string, any> }[]} */
  let layers = []; // la dernière est la couche courante ; dessous, l'ancien zoom reste visible le temps du chargement
  const tilesEl = h('div', { class: 'gm-tiles' }), over = h('div', { class: 'gm-over' });
  const world = h('div', { class: 'gm-world' }, tilesEl, over);
  const offline = h('p', { class: 'note gm-off', hidden: true }, tr('Carte indisponible (hors ligne ?) : saisissez les coordonnées à la main.'));
  const zoomBtn = (d, label) => h('button', { class: 'btn', type: 'button', 'aria-label': label, title: label, onclick: () => zoomTo(Math.round(v.z) + d) }, d > 0 ? '+' : '−');
  const box = h('div', { class: 'gmap', id: 'gmap', tabindex: 0, role: 'application', 'aria-label': o.label }, world,
    h('div', { class: 'gm-zoom' }, zoomBtn(1, tr('Zoomer')), zoomBtn(-1, tr('Dézoomer'))),
    h('div', { class: 'gm-attr' }, '© ', h('a', { href: 'https://www.openstreetmap.org/copyright', target: '_blank', rel: 'noopener noreferrer' }, tr('contributeurs OpenStreetMap'))));
  const dims = () => ({ w: box.clientWidth || 600, h: box.clientHeight || 380 });
  // pixel de la fenêtre <-> point
  const toPoint = (px, py) => { const { w, h: hh } = dims(), c = GeoMath.project(v.lat, v.lon, v.z); return GeoMath.unproject(c.x - w / 2 + px, c.y - hh / 2 + py, v.z); };
  const toPixel = p => { const { w, h: hh } = dims(), c = GeoMath.project(v.lat, v.lon, v.z), q = GeoMath.project(p.lat, p.lon, v.z); return { x: q.x - c.x + w / 2, y: q.y - c.y + hh / 2 }; };

  function dropUnder() { for (const l of layers.slice(0, -1)) l.el.remove(); layers = layers.slice(-1); }
  function render() {
    const { w, h: hh } = dims(), z = Math.max(GeoMath.MINZ, Math.min(GeoMath.MAXZ, Math.round(v.z))), k = 2 ** (v.z - z);
    let cur = layers[layers.length - 1];
    if (!cur || cur.z !== z) {
      dropUnder(); // jamais plus de deux couches
      const c = GeoMath.project(v.lat, v.lon, z);
      // origine de la couche près de la vue : les positions restent petites, donc nettes
      cur = { z, ax: Math.round(c.x), ay: Math.round(c.y), el: h('div', { class: 'gm-layer' }), imgs: new Map() };
      tilesEl.append(cur.el); layers.push(cur);
    }
    const layer = cur, want = new Set(), c = GeoMath.project(v.lat, v.lon, z);
    for (const t of GeoMath.tiles(v.lat, v.lon, z, w / k, hh / k)) {
      const id = t.ux + '/' + t.y;
      want.add(id);
      if (layer.imgs.has(id)) continue;
      const img = h('img', { src: GeoMath.tileURL(t), alt: '', draggable: 'false', referrerpolicy: 'origin', class: 'gm-tile' });
      const ready = () => { img.dataset.ready = '1'; if (layer === layers[layers.length - 1] && [...layer.imgs.values()].every(i => i.dataset.ready)) dropUnder(); };
      img.addEventListener('load', () => { loaded++; offline.hidden = true; ready(); });
      img.addEventListener('error', () => { failed++; if (!loaded && failed >= 2) offline.hidden = false; ready(); });
      // position par le CSSOM (un attribut style serait refusé par la politique de sécurité)
      img.style.transform = `translate(${t.ux * GeoMath.TILE - layer.ax}px, ${t.y * GeoMath.TILE - layer.ay}px)`;
      layer.imgs.set(id, img); layer.el.append(img);
    }
    for (const [id, img] of layer.imgs) if (!want.has(id)) { img.remove(); layer.imgs.delete(id); }
    // un déplacement ne touche qu'à la couche, pas à chaque tuile
    for (const l of layers) {
      const s = 2 ** (v.z - l.z), q = l === layer ? c : GeoMath.project(v.lat, v.lon, l.z);
      l.el.style.transform = `translate(${w / 2 - (q.x - l.ax) * s}px, ${hh / 2 - (q.y - l.ay) * s}px) scale(${s})`;
    }
    o.paint();
  }
  // le point sous (px, py) y reste
  function zoomTo(z, px, py) {
    z = Math.max(GeoMath.MINZ, Math.min(GM_MAXV, z));
    if (z === v.z) return;
    const { w, h: hh } = dims();
    if (px === undefined) { px = w / 2; py = hh / 2; }
    const under = toPoint(px, py), q = GeoMath.project(under.lat, under.lon, z);
    Object.assign(v, GeoMath.unproject(q.x - px + w / 2, q.y - py + hh / 2, z), { z });
    render();
  }
  function panBy(dx, dy) {
    const c = GeoMath.project(v.lat, v.lon, v.z);
    Object.assign(v, GeoMath.unproject(c.x + dx, Math.max(0, Math.min(GeoMath.TILE * 2 ** v.z, c.y + dy)), v.z));
    render();
  }
  // centre la carte sur p ; le mouvement se voit, la position, elle, est acquise tout de suite
  function centerOn(p) {
    const q = toPixel(p), { w, h: hh } = dims(), dx = q.x - w / 2, dy = q.y - hh / 2;
    v.lat = p.lat; v.lon = p.lon; render();
    if (world.animate && !matchMedia('(prefers-reduced-motion: reduce)').matches) world.animate([{ transform: `translate(${dx}px, ${dy}px)` }, { transform: 'none' }], { duration: 180, easing: 'ease-out' });
  }

  // ----- gestes -----
  const downs = new Map(); // pointeurs posés : id -> { x, y }
  let one = null;   // geste à un pointeur : { id, x, y, type, moved, side, grab }
  let pinch = null; // geste à deux doigts : { d, x, y }
  const at = ev => { const r = box.getBoundingClientRect(); return { x: ev.clientX - r.left - box.clientLeft, y: ev.clientY - r.top - box.clientTop }; };
  const moving = on => { box.classList.toggle('dragging', on); if (o.moving) o.moving(on); };
  const twoOf = () => { const [a, b] = [...downs.values()]; return { d: Math.max(1, Math.hypot(a.x - b.x, a.y - b.y)), x: (a.x + b.x) / 2, y: (a.y + b.y) / 2 }; };
  box.addEventListener('pointerdown', ev => {
    if (ev.target.closest('button, a') || (ev.button !== 0 && ev.pointerType === 'touch')) return;
    if (ev.pointerType === 'touch' && one && one.type === 'pen') return; // la paume posée pendant qu'on écrit au stylet
    if (ev.pointerType === 'pen' && one && one.type === 'touch') { if (one.grab) one.grab.cancel(); one = null; pinch = null; downs.clear(); }
    const p = at(ev);
    downs.set(ev.pointerId, p);
    try { box.setPointerCapture(ev.pointerId); } catch (e) { /* pointeur déjà relevé */ }
    if (downs.size === 2) { // deuxième doigt : le trait commencé s'annule, la carte zoome
      if (one && one.grab) one.grab.cancel();
      one = null; pinch = twoOf(); moving(true);
    } else if (downs.size === 1) one = { id: ev.pointerId, ...p, type: ev.pointerType || 'mouse', moved: false, side: ev.button !== 0,
      grab: o.grab && ev.button === 0 ? o.grab(p, ev.pointerType || 'mouse') : null }; // side : autre bouton, il déplace toujours la carte
  });
  box.addEventListener('pointermove', ev => {
    if (!downs.has(ev.pointerId)) return;
    const p = at(ev);
    downs.set(ev.pointerId, p);
    if (pinch && downs.size >= 2) {
      const n = twoOf(), px = pinch.x, py = pinch.y, z = Math.max(GeoMath.MINZ, Math.min(GM_MAXV, v.z + Math.log2(n.d / pinch.d)));
      pinch = n;
      zoomTo(z, px, py); panBy(px - n.x, py - n.y);
      return;
    }
    if (!one || one.id !== ev.pointerId) return;
    const dx = p.x - one.x, dy = p.y - one.y;
    if (!one.moved && Math.hypot(dx, dy) < (GM_TAP[one.type] || 4)) return;
    if (!one.moved) { one.moved = true; if (!one.grab) moving(true); }
    // le stylet et les écrans rapides regroupent leurs positions : toutes comptent pour un trait
    if (one.grab) { for (const e of ev.getCoalescedEvents ? ev.getCoalescedEvents() : []) one.grab.move(at(e)); one.grab.move(p); return; }
    one.x = p.x; one.y = p.y;
    panBy(-dx, -dy);
  });
  const end = ev => {
    if (!downs.delete(ev.pointerId)) return;
    if (pinch) {
      if (downs.size >= 2) { pinch = twoOf(); return; }
      pinch = null;
      // le doigt qui reste continue de déplacer la carte, sans tracer
      const rest = [...downs.entries()][0];
      if (rest) one = { id: rest[0], ...rest[1], type: 'touch', moved: true, grab: null }; else moving(false);
      return;
    }
    if (!one || one.id !== ev.pointerId) return;
    const d = one; one = null;
    if (d.moved && !d.grab) moving(false);
    if (ev.type !== 'pointerup') { if (d.grab) d.grab.cancel(); return; }
    if (d.grab) d.grab.up(d.moved);
    if (!d.moved && !d.side) o.tap(toPoint(d.x, d.y), d, d.type);
  };
  box.addEventListener('pointerup', end);
  box.addEventListener('pointercancel', end);
  box.addEventListener('wheel', ev => {
    ev.preventDefault();
    const p = at(ev), z = Math.round(v.z) + (ev.deltaY < 0 ? 1 : -1);
    if (o.centerZoom) zoomTo(z); else zoomTo(z, p.x, p.y);
  }, { passive: false });
  box.addEventListener('dblclick', ev => { ev.preventDefault(); });
  box.addEventListener('contextmenu', ev => { ev.preventDefault(); }); // appui long
  box.addEventListener('keydown', ev => {
    if (ev.target !== box) return;
    const step = 80;
    const k = { ArrowLeft: [-step, 0], ArrowRight: [step, 0], ArrowUp: [0, -step], ArrowDown: [0, step] }[ev.key];
    if (k) { ev.preventDefault(); panBy(k[0], k[1]); if (o.moving) o.moving(false); }
    else if (ev.key === '+' || ev.key === '=') { ev.preventDefault(); zoomTo(Math.round(v.z) + 1); }
    else if (ev.key === '-') { ev.preventDefault(); zoomTo(Math.round(v.z) - 1); }
    else if (o.key(ev)) { ev.preventDefault(); ev.stopPropagation(); }
  });
  function pin(p, cls, label) {
    const q = toPixel(p), e = h('span', { class: 'gm-pin ' + cls, title: label || '' }, label && cls === 'gm-near' ? h('span', { class: 'gm-lab' }, label) : null);
    e.style.transform = `translate(${Math.round(q.x)}px, ${Math.round(q.y)}px)`;
    return e;
  }
  // une fois la fenêtre dans la page (pas de requestAnimationFrame, suspendu en arrière-plan) ; rend la fin de l'écoute
  function open() {
    render(); box.focus();
    const ro = new ResizeObserver(() => render()); // plein écran, rotation, clavier
    ro.observe(box);
    return () => ro.disconnect();
  }
  return { box, over, world, offline, view: v, dims, toPoint, toPixel, render, centerOn, pin, open };
}
const gmKnown = near => (near || []).filter(p => p && Number.isFinite(p.lat) && Number.isFinite(p.lon));
const GM_FRANCE = { lat: 46.6, lon: 2.5, z: 5 };

// ----- choisir un point -----
const GM_AIMZ = 12; // en dessous, un pixel fait plus de 25 m : on ne vise pas encore
// o : { title, point ({ lat, lon } ou null : le point actuel), near ([{ lat, lon, label }] : autres points connus, montrés en
// gris pour se repérer) }. Le repère reste au centre, la carte glisse dessous ; un appui y amène l'endroit touché.
// Promesse : { lat, lon } choisi (arrondi à 5 décimales), ou null.
function pickOnMap(o) {
  const near = gmKnown(o.near), start = o.point || near[0] || null;
  let aimed = !!o.point, ctl = null; // aimed : un point est visé (l'actuel, ou après un premier geste)
  const status = h('p', { class: 'note gm-status', 'aria-live': 'polite' });
  const aim = h('span', { class: 'gm-aim', 'aria-hidden': 'true' });
  const ready = () => aimed && m.view.z >= GM_AIMZ;
  const m = mapView({
    view: start ? { lat: start.lat, lon: start.lon, z: o.point ? 16 : 14 } : { ...GM_FRANCE }, centerZoom: true,
    label: tr('Carte : le repère reste au centre, glissez la carte dessous ou touchez l\'endroit voulu ; au clavier, flèches, + et −, Entrée choisit le centre'),
    paint() {
      m.over.replaceChildren(...near.map(p => m.pin(p, 'gm-near', p.label)));
      aim.classList.toggle('gm-pick', ready());
      status.textContent = ready() ? tr('Point choisi : {0}, {1}', GeoMath.round5(m.view.lat), GeoMath.round5(m.view.lon))
        : m.view.z < GM_AIMZ ? tr('Zoomez sur l\'endroit : deux doigts, molette ou bouton +.') : tr('Glissez la carte pour amener l\'endroit sous le repère, ou touchez-le.');
      if (ctl) ctl.sync();
    },
    moving(on) { aimed = true; m.box.classList.toggle('aiming', on); m.render(); },
    tap(p) { aimed = true; m.centerOn(p); },
    key(ev) { if (ev.key !== 'Enter') return false; aimed = true; m.render(); return true; },
  });
  m.box.append(aim);
  const done = dialog({ title: o.title || tr('Choisir sur la carte'), confirm: tr('Utiliser ce point'), wide: true, cls: 'mapdlg',
    body: c => { ctl = c; return [m.box, status, m.offline]; }, valid: ready });
  const close = m.open();
  return done.then(r => { close(); return r ? { lat: GeoMath.round5(m.view.lat), lon: GeoMath.round5(m.view.lon) } : null; });
}

// ----- tracer le sentier -----
const GM_SNAP = 26; // accroche (px) aux bouts du sentier et aux points connus
// o : { title, trail ([[lat, lon]] : le sentier actuel), near, max }. Deux outils : Dessiner (un trait, ou des appuis successifs
// pour des lignes droites) et Corriger (un doigt déplace la carte ; un point se glisse, un appui sur la ligne en ajoute un).
// Au stylet, l'outil Dessiner laisse les doigts à la carte. Promesse : la liste des points, ou null.
function drawTrailOnMap(o) {
  const near = gmKnown(o.near);
  let pts = o.trail.slice(), stroke = null, mode = pts.length ? 'edit' : 'draw', sel = -1, pen = false, ctl = null, handles = [];
  const past = [];
  const keep = () => { past.push(pts.slice()); if (past.length > 100) past.shift(); };
  const LL = p => ({ lat: p[0], lon: p[1] }), pair = p => [GeoMath.round5(p.lat), GeoMath.round5(p.lon)];
  const px = p => m.toPixel(LL(p)), gap = (p, q) => { const a = px(p), b = px(q); return Math.hypot(a.x - b.x, a.y - b.y); };
  // un point connu (parking, pied) tout près : le sentier y commence ou y finit exactement
  const snap = p => { const n = near.map(q => pair(q)).find(q => gap(p, q) <= GM_SNAP); return n || p; };
  const NS = 'http://www.w3.org/2000/svg';
  const s = (tag, attrs) => { const e = document.createElementNS(NS, tag); for (const k of Object.keys(attrs)) e.setAttribute(k, attrs[k]); return e; };
  const svg = s('svg', { class: 'gm-trail', 'aria-hidden': 'true' });
  const status = h('p', { class: 'note gm-status', 'aria-live': 'polite' });
  const tool = (id, label) => h('button', { class: 'btn', type: 'button', id: 'gm-' + id, onclick: () => { mode = id; sel = -1; m.render(); } }, label);
  const drawBtn = tool('draw', tr('Dessiner')), editBtn = tool('edit', tr('Corriger'));
  const undoBtn = h('button', { class: 'btn', type: 'button', id: 'gm-undo', title: tr('Annuler le geste'), 'aria-label': tr('Annuler le geste'), onclick: () => undo() }, icon('undo'));
  const delBtn = h('button', { class: 'btn', type: 'button', id: 'gm-del', onclick: () => removeSel() }, tr('Retirer le point'));
  const clearBtn = h('button', { class: 'btn', type: 'button', id: 'gm-clear', onclick: () => { keep(); pts = []; sel = -1; mode = 'draw'; m.render(); } }, tr('Tout effacer'));
  const tools = h('div', { class: 'gm-tools' }, h('span', { class: 'gm-modes', role: 'group', 'aria-label': tr('Outil') }, drawBtn, editBtn), undoBtn, delBtn, clearBtn);

  function undo() { if (!past.length) return; pts = past.pop(); sel = -1; m.render(); }
  function removeSel() { if (sel < 0) return; keep(); pts = pts.filter((_, i) => i !== sel); sel = -1; m.render(); }
  function add(line) {
    keep();
    line[0] = pts.length ? line[0] : snap(line[0]);
    line[line.length - 1] = snap(line[line.length - 1]);
    pts = GeoMath.join(pts, line, gap, GM_SNAP).filter((p, i, l) => !i || p[0] !== l[i - 1][0] || p[1] !== l[i - 1][1]);
    if (pts.length > o.max) pts = GeoMath.simplify(pts, o.max);
    m.render();
  }
  // poignées : jamais collées l'une à l'autre (elles se prendraient au hasard) ; en zoomant, les autres apparaissent
  function pickHandles() {
    const out = []; let last = null;
    pts.forEach((p, i) => {
      const q = px(p), edge = i === 0 || i === pts.length - 1 || i === sel;
      if (edge || !last || Math.hypot(q.x - last.x, q.y - last.y) >= 24) { out.push({ i, ...q }); last = q; }
    });
    return out;
  }
  function hitHandle(p, type) {
    let best = -1, bd = type === 'mouse' ? 12 : 24;
    for (const q of handles) { const d = Math.hypot(q.x - p.x, q.y - p.y); if (d < bd || (d === bd && best < 0)) { bd = d; best = q.i; } }
    return best;
  }
  // segment sous p : indice du point qui le précède et endroit exact, ou null
  function hitLine(p, type) {
    let best = null, bd = type === 'mouse' ? 9 : 18;
    for (let i = 1; i < pts.length; i++) {
      const a = px(pts[i - 1]), b = px(pts[i]), dx = b.x - a.x, dy = b.y - a.y, l2 = dx * dx + dy * dy;
      const u = l2 ? Math.max(0, Math.min(1, ((p.x - a.x) * dx + (p.y - a.y) * dy) / l2)) : 0, x = a.x + u * dx, y = a.y + u * dy, d = Math.hypot(p.x - x, p.y - y);
      if (d < bd) { bd = d; best = { i: i - 1, p: pair(m.toPoint(x, y)) }; }
    }
    return best;
  }
  function paint() {
    const { w, h: hh } = m.dims();
    svg.setAttribute('viewBox', `0 0 ${w} ${hh}`);
    const line = list => list.map(p => { const q = px(p); return q.x.toFixed(1) + ',' + q.y.toFixed(1); }).join(' ');
    const kids = [];
    if (pts.length > 1) for (const c of ['gt-halo', 'gt-line']) kids.push(s('polyline', { class: c, points: line(pts) }));
    if (stroke) for (const c of ['gt-halo', 'gt-line gt-new']) kids.push(s('polyline', { class: c, points: line(stroke) }));
    handles = mode === 'edit' ? pickHandles() : [];
    for (const q of handles) kids.push(s('circle', { class: 'gt-pt' + (q.i === sel ? ' on' : ''), cx: q.x.toFixed(1), cy: q.y.toFixed(1), r: q.i === sel ? 9 : 6, 'data-i': q.i }));
    if (pts.length) { // départ en vert, arrivée en rouge
      const ends = pts.length > 1 ? [['gt-start', pts[0]], ['gt-end', pts[pts.length - 1]]] : [['gt-start', pts[0]]];
      for (const [c, p] of ends) { const q = px(p); kids.push(s('circle', { class: c, cx: q.x.toFixed(1), cy: q.y.toFixed(1), r: 5 })); }
    }
    svg.replaceChildren(...kids);
    m.over.replaceChildren(...near.map(p => m.pin(p, 'gm-near', p.label)), svg);
    m.box.classList.toggle('drawing', mode === 'draw');
    drawBtn.setAttribute('aria-pressed', String(mode === 'draw')); editBtn.setAttribute('aria-pressed', String(mode === 'edit'));
    editBtn.disabled = !pts.length; undoBtn.disabled = !past.length; clearBtn.disabled = !pts.length; delBtn.hidden = sel < 0; clearBtn.hidden = sel >= 0; // jamais les deux : la barre garde sa hauteur, la carte ne saute pas
   
    const len = pts.length > 1 ? tr('{0}, {1} points.', fmtDist(GeoMath.length(pts)), pts.length) + ' ' : '';
    status.textContent = len + (mode === 'edit' ? tr('Glissez un point pour le déplacer, touchez la ligne pour en ajouter un.')
      : m.view.z < GM_AIMZ ? tr('Zoomez sur l\'endroit : deux doigts, molette ou bouton +.')
        : matchMedia('(pointer: coarse)').matches ? tr('Suivez le sentier d\'un trait, ou touchez-le point par point. Deux doigts déplacent la carte.')
          : tr('Suivez le sentier d\'un trait, ou cliquez point par point. Bouton droit maintenu : déplacer la carte.'));
    if (ctl) ctl.sync();
  }
  const all = o.trail.concat(near.map(pair));
  const m = mapView({
    view: { ...GM_FRANCE }, paint,
    label: tr('Carte du sentier : dessinez-le d\'un trait ou point par point ; au clavier, flèches, + et −, Entrée ajoute un point au centre, Ctrl+Z annule'),
    grab(p, type) {
      if (type === 'pen') pen = true;
      if (mode === 'draw') {
        if (type === 'touch' && pen) return null; // au stylet : les doigts gardent la carte
        if (m.view.z < GM_AIMZ) return null;      // de trop loin, on cherche encore l'endroit
        const line = [pair(m.toPoint(p.x, p.y))];
        return {
          move(q) { line.push(pair(m.toPoint(q.x, q.y))); stroke = line; m.render(); },
          up(moved) { stroke = null; if (moved && line.length > 1) add(GeoMath.thin(line, Math.max(1, 1.5 * GeoMath.metersPerPixel(m.view.lat, m.view.z)))); },
          cancel() { stroke = null; m.render(); },
        };
      }
      const i = hitHandle(p, type);
      if (i < 0) return null;
      const a = px(pts[i]), off = { x: a.x - p.x, y: a.y - p.y }, before = pts.slice(); // l'écart au doigt reste : le point ne saute pas
      let moved = false;
      return {
        move(q) { if (!moved) { keep(); moved = true; } sel = i; pts = pts.slice(); pts[i] = pair(m.toPoint(q.x + off.x, q.y + off.y)); m.render(); },
        up() { if (moved && (i === 0 || i === pts.length - 1)) { pts[i] = snap(pts[i]); m.render(); } },
        cancel() { if (moved) { past.pop(); pts = before; m.render(); } },
      };
    },
    tap(p, q, type) {
      if (mode === 'draw') { if (m.view.z >= GM_AIMZ) add([pair(p)]); else m.centerOn(p); return; }
      const i = hitHandle(q, type);
      if (i >= 0) { sel = sel === i ? -1 : i; m.render(); return; }
      const l = pts.length < o.max ? hitLine(q, type) : null;
      if (l) { keep(); pts = [...pts.slice(0, l.i + 1), l.p, ...pts.slice(l.i + 1)]; sel = l.i + 1; } else sel = -1;
      m.render();
    },
    key(ev) {
      if (ev.key === 'Enter' && mode === 'draw') { add([pair(m.view)]); return true; }
      if ((ev.key === 'Delete' || ev.key === 'Backspace') && sel >= 0) { removeSel(); return true; }
      if ((ev.ctrlKey || ev.metaKey) && ev.key.toLowerCase() === 'z') { undo(); return true; }
      return false;
    },
  });
  m.box.append(h('span', { class: 'gm-cross', 'aria-hidden': 'true' }));
  const done = dialog({ title: o.title || tr('Sentier d\'approche'), confirm: tr('Utiliser ce sentier'), wide: true, cls: 'mapdlg', sticky: true,
    body: c => { ctl = c; return [tools, m.box, status, m.offline]; }, valid: () => pts.length !== 1 });
  if (all.length) { const { w, h: hh } = m.dims(); Object.assign(m.view, GeoMath.fit(all, w, hh, 48, 16)); }
  const close = m.open();
  return done.then(r => { close(); return r ? pts : null; });
}

// Bouton « Choisir sur la carte… » d'un champ de position : point() renvoie le point actuel (ou null), near() les
// autres points connus, set(p) écrit le point choisi.
function mapButton(o) {
  return h('button', { class: 'btn sm', type: 'button', id: o.id, disabled: !!o.disabled, onclick: async () => {
    const p = await pickOnMap({ title: o.title, point: o.point(), near: o.near ? o.near() : [] });
    if (p) o.set(p);
  } }, tr('Choisir sur la carte…'));
}
