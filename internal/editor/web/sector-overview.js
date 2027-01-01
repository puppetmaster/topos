'use strict';
/* Éditeur de secteur : pied de la vue d'ensemble d'un secteur à zones. Les numéros des voies tracées sur les zooms y sont en
   rangée sous la falaise, chacun relié au pied de sa voie, puis le nom des zones : la même présentation que l'image à
   partager du site (partage.js). Déclarations de portée globale, comme les autres fragments (voir DESIGN.md). */

// zones découpées dans la photo affichée, de gauche à droite : { name, x0, x1, routes } ; [] ailleurs que sur une vue d'ensemble
function overviewZones() {
  const by = new Map();
  for (const p of S.photos) {
    const name = (p.part || '').trim();
    if (!name || !p.zoom || p.zoom.of !== S.photoId) continue;
    const [x, , w] = p.zoom.rect, z = by.get(name);
    if (z) { z.x0 = Math.min(z.x0, x); z.x1 = Math.max(z.x1, x + w); } else by.set(name, { name, x0: x, x1: x + w, routes: new Set() });
  }
  if (!by.size) return [];
  for (const p of sectorParts()) if (by.has(p.name)) by.get(p.name).routes = p.routes;
  return [...by.values()].sort((a, b) => a.x0 - b.x0);
}
// Rangées de numéros sous une photo large de w pixels d'écran : une, ou deux pour 40 voies au plus ; 0 : ils seraient trop
// serrés, les noms des zones suffisent (les numéros reviennent en zoomant, ou en ouvrant une zone). size : leur taille
const numWide = (num, size) => [...String(num)].length * 0.6 * size + 7;
function overviewLines(nums, w) {
  const total = size => nums.reduce((t, n) => t + numWide(n, size), 0);
  for (const lines of nums.length > 40 ? [1] : [1, 2]) for (const size of [13, 12, 11]) if (total(size) / lines <= w * 0.96) return { lines, size };
  return { lines: 0, size: 13 };
}
// place à garder sous la photo dans une zone d'écran w × h (fitView)
function overviewFoot(w, h) {
  if (!photo() || !overviewZones().length) return 0;
  const nums = S.routes.filter(r => derivedLine(r)).map(r => r.num);
  return nums.length ? Math.min([58, 74, 92][overviewLines(nums, w).lines], h * 0.4) : 0;
}

// numéros d'une rangée, chacun sous son pied ; ceux qui se toucheraient forment un groupe centré sur leurs pieds.
// list : [{ x, w }] dans l'ordre ; renvoie les milieux. left, right : bords à ne pas dépasser
function spreadRow(list, left, right) {
  const groups = [], put = g => { g.x = Math.max(left, Math.min(right - g.w, g.mid - g.w / 2)); return g; };
  for (const o of list) {
    let g = put({ list: [o], w: o.w, mid: o.x, x: 0 });
    for (let last; (last = groups[groups.length - 1]) && last.x + last.w > g.x;) {
      groups.pop();
      const l = last.list.concat(g.list);
      g = put({ list: l, w: last.w + g.w, mid: l.reduce((t, q) => t + q.x, 0) / l.length, x: 0 });
    }
    groups.push(g);
  }
  return groups.flatMap(g => { let x = g.x; return g.list.map(o => { x += o.w; return x - o.w / 2; }); });
}

// items : [{ r, x, y, mx, col }], pied et milieu de chaque voie déduite (pixels d'image) ; k : un pixel d'écran. Renvoie les éléments à
// dessiner sous les tracés (under) et dessus (over) ; une voie qui part en pleine paroi garde son numéro à côté d'elle.
// null : pas de pied
function overviewRow(items, k) {
  const zones = S.mode === 'select' || S.mode === 'draw' ? overviewZones() : [];
  if (!zones.length || !items.length) return null;
  const { lines, size } = overviewLines(items.map(o => o.r.num), S.W / k);
  const up = new Set(), put = [], wide = o => ([...String(o.r.num)].length * 7.8 + 4) * k;
  if (lines) for (const o of items) { // en pleine paroi, et sans en toucher un autre (sinon : dans la rangée)
    if (!items.some(n => Math.abs(n.x - o.x) <= S.W * 0.14 && n.y - o.y >= S.H * 0.2) || put.some(n => Math.abs(n.x - o.x) < (wide(n) + wide(o)) / 2 && Math.abs(n.y - o.y) < 15 * k)) continue;
    up.add(o.r.id); put.push(o);
  }
  const zoneOf = o => {
    const away = z => Math.max(z.x0 * S.W - o.x, o.x - z.x1 * S.W, 0) + (z.routes.has(o.r.id) ? 0 : 2 * S.W);
    return zones.reduce((b, z, i) => (away(z) < away(zones[b]) ? i : b), 0);
  };
  const row = !lines ? [] : items.filter(o => !up.has(o.r.id)).map((o, i) => ({ ...o, i, z: zoneOf(o), w: numWide(o.r.num, size) * k, pack: 0 })).sort((a, b) => a.z - b.z || a.x - b.x);
  // départs presque au même endroit : de gauche à droite, comme leurs voies
  row.forEach((o, i) => { o.pack = i && o.z === row[i - 1].z && o.x - row[i - 1].x < 0.012 * S.W ? row[i - 1].pack : i; });
  row.sort((a, b) => a.pack - b.pack || a.mx - b.mx || a.i - b.i);
  const at = new Map(), step = size + 5, y0 = S.H + 30 * k;
  for (let j = 0; j < lines; j++) {
    const l = row.filter((o, i) => i % lines === j);
    spreadRow(l, 0, S.W).forEach((x, i) => at.set(l[i], [x, y0 + j * step * k]));
  }
  const yb = lines ? y0 + ((lines - 1) * step + size / 2 + 5) * k : S.H + 8 * k, threads = [], nums = [], names = [], fade = Math.min(28 * k, S.H * 0.12);
  const open = (node, fn) => { node.addEventListener('pointerdown', ev => { ev.stopPropagation(); ev.preventDefault(); fn(); }); return node; };
  const spans = zones.map(() => null);
  for (const o of row) {
    const [x, y] = at.get(o), end = y - size * 0.75 * k, d = Math.max(4 * k, (end - o.y) * 0.55), s = spans[o.z];
    spans[o.z] = s ? [Math.min(s[0], x - o.w / 2), Math.max(s[1], x + o.w / 2)] : [x - o.w / 2, x + o.w / 2];
    threads.push(sv('path', { class: 'ovthread', d: `M${o.x} ${o.y} C${o.x} ${o.y + d} ${x} ${end - d} ${x} ${end}`, stroke: o.col, 'stroke-width': 1.5 * k }));
    const ttl = sv('title', {}); ttl.textContent = `${o.r.num} ${o.r.name || ''}`.trim();
    nums.push(open(sv('g', { class: 'ovnum', 'data-ovnum': o.r.id },
      sv('rect', { x: x - o.w / 2, y: y - step * k / 2, width: o.w, height: step * k, fill: 'transparent' }),
      sv('text', { x, y: y + size * 0.36 * k, 'font-size': size * k, 'stroke-width': 3 * k }, String(o.r.num)), ttl), () => selectRoute(o.r.id)));
  }
  // sans numéros : chaque zone à sa place sous la photo, avec ses premier et dernier numéros
  if (!lines) zones.forEach((z, i) => { spans[i] = [Math.max(0, z.x0 * S.W), Math.min(S.W, z.x1 * S.W)]; });
  const used = zones.map((z, i) => i).filter(i => spans[i]);
  used.forEach((i, n) => {
    const s = spans[i], a = s[0] + 3 * k, b = s[1] - 3 * k, mid = (a + b) / 2;
    const left = n ? (spans[used[n - 1]][1] + s[0]) / 2 : 0, right = n < used.length - 1 ? (s[1] + spans[used[n + 1]][0]) / 2 : S.W;
    const name = [...zones[i].name], room = 2 * Math.min(mid - left, right - mid) / k - 4;
    const fs = Math.max(10, Math.min(14, room / (0.56 * name.length))), max = Math.max(1, Math.floor(room / (0.56 * fs)));
    const mine = S.routes.filter(r => zones[i].routes.has(r.id)), range = lines || !mine.length ? '' : mine.length > 1 ? `${mine[0].num}–${mine[mine.length - 1].num}` : String(mine[0].num);
    const ttl = sv('title', {}); ttl.textContent = tr('Montrer la zone « {0} »', zones[i].name);
    names.push(open(sv('g', { class: 'ovzone', 'data-ovzone': zones[i].name },
      sv('path', { d: `M${a} ${yb} v${4 * k} H${b} v${-4 * k}`, 'stroke-width': 1.5 * k }),
      sv('rect', { x: a, y: yb, width: Math.max(0, b - a), height: (range ? 44 : 28) * k, fill: 'transparent' }),
      sv('text', { x: mid, y: yb + 21 * k, 'font-size': fs * k }, name.length > max ? name.slice(0, Math.max(1, max - 1)).join('') + '…' : name.join('')),
      range ? sv('text', { class: 'ovrange', x: mid, y: yb + 37 * k, 'font-size': Math.min(12, room / (0.6 * range.length)) * k }, range) : null, ttl), () => choosePart(zones[i].name)));
  });
  // papier sous la falaise, où la photo se fond
  const paper = sv('g', { class: 'ovpaper', 'pointer-events': 'none' },
    sv('linearGradient', { id: 'ovfade', x1: 0, y1: 0, x2: 0, y2: 1 }, sv('stop', { offset: 0, 'stop-opacity': 0 }), sv('stop', { offset: 1, 'stop-opacity': 1 })),
    sv('rect', { x: 0, y: S.H - fade, width: S.W, height: fade, fill: 'url(#ovfade)' }),
    sv('rect', { class: 'ovsheet', x: 0, y: S.H - 0.5 * k, width: S.W, height: yb - S.H + (lines ? 30 : 46) * k }));
  for (const o of put) { // en pleine paroi, par-dessus les tracés
    const t = sv('text', { class: 'ovup', x: o.x, y: o.y + 16 * k, 'font-size': 13 * k, fill: o.col, 'stroke-width': 3 * k });
    t.textContent = o.r.num; nums.push(t);
  }
  return { under: paper, over: sv('g', { class: 'ovfoot' }, ...threads, ...nums, ...names) };
}
