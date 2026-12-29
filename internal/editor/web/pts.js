'use strict';
/* Prolonger un tracé par le pied — fonctions pures, sans DOM (chargé avant common.js ; testdata/pts_test.js, TestPtsJS).
   Un tracé est { points, belays: [{at, type}], nodes: [{at, type, in, out}], starts: [{at, points}], name_at, … } ; `at` est un indice de point.
   Les champs en coordonnées (label, grade_pos, pitch_pos) et `top` ne dépendent pas des indices : ils ne bougent pas. */
const PointMath = (() => {
  const r4 = v => Math.round(v * 1e4) / 1e4;
  const clamp = (v, a, b) => Math.max(a, Math.min(b, v));

  // Courbe lissée d'un tracé, en pixels : la même que le serveur (internal/geom SmoothNodes ; TestPtsCurveParity les
  // compare). Refaite ici pour recaler le nom dans le geste même, sans attendre une réponse. Segments [p1, c1, c2, p2].
  function curve(l, dim) {
    const px = q => [q[0] * dim.W, q[1] * dim.H], dist = (a, b) => Math.hypot(a[0] - b[0], a[1] - b[1]);
    const nodeAt = new Map();
    for (const nd of l.nodes || []) if (!nodeAt.has(nd.at)) nodeAt.set(nd.at, nd);
    // points consécutifs identiques fusionnés ; le groupe prend le premier nœud défini
    const p = [], nodes = [];
    l.points.forEach((q, i) => {
      const v = px(q);
      if (p.length && dist(p[p.length - 1], v) <= 1e-9 * dim.H) { nodes[p.length - 1] = nodes[p.length - 1] || nodeAt.get(i); return; }
      p.push(v); nodes.push(nodeAt.get(i));
    });
    // poignée imposée (corner sans poignée : nulle), sinon null : tangente automatique
    const handle = (k, side) => { const nd = nodes[k]; return !nd ? null : nd[side] ? px(nd[side]) : nd.type === 'smooth' || nd.type === 'symmetric' ? null : [0, 0]; };
    const ctrl = (from, to, dFrom, dTo, far) => { // Catmull-Rom centripète : contrôle du côté de `from` (far : son autre voisin)
      const a = Math.sqrt(dFrom), b = Math.sqrt(dTo);
      return [0, 1].map(i => (to[i] * dFrom - far[i] * dTo + from[i] * (2 * dFrom + 3 * a * b + dTo)) / (3 * a * (a + b)));
    };
    const mirror = (a, b) => [2 * a[0] - b[0], 2 * a[1] - b[1]], add = (a, b) => [a[0] + b[0], a[1] + b[1]];
    const segs = [];
    for (let i = 0; i < p.length - 1; i++) {
      const p1 = p[i], p2 = p[i + 1], p0 = i ? p[i - 1] : mirror(p1, p2), p3 = p[i + 2] || mirror(p2, p1);
      const d = dist(p1, p2), h1 = handle(i, 'out'), h2 = handle(i + 1, 'in');
      segs.push([p1, h1 ? add(p1, h1) : ctrl(p1, p2, dist(p0, p1), d, p0), h2 ? add(p2, h2) : ctrl(p2, p1, dist(p2, p3), d, p3), p2]);
    }
    return segs;
  }

  function bezAt([a, b, c, d], t) {
    const u = 1 - t, k = [u * u * u, 3 * u * u * t, 3 * u * t * t, t * t * t];
    return [0, 1].map(i => k[0] * a[i] + k[1] * b[i] + k[2] * c[i] + k[3] * d[i]);
  }

  const STEPS = 48; // échantillons par segment, comme geom.Length
  // longueurs cumulées du segment aux paramètres 0, 1/STEPS… 1
  function cumLen(seg) {
    const out = [0];
    for (let i = 1, prev = seg[0]; i <= STEPS; i++) { const q = bezAt(seg, i / STEPS); out.push(out[i - 1] + Math.hypot(q[0] - prev[0], q[1] - prev[1])); prev = q; }
    return out;
  }

  // paramètre du point de seg le plus proche de q (échantillons, puis recherche ternaire)
  function project(seg, q) {
    const d = t => { const m = bezAt(seg, t); return Math.hypot(m[0] - q[0], m[1] - q[1]); };
    let bi = 0;
    for (let i = 1; i <= STEPS; i++) if (d(i / STEPS) < d(bi / STEPS)) bi = i;
    let lo = Math.max(0, (bi - 1) / STEPS), hi = Math.min(1, (bi + 1) / STEPS);
    for (let it = 0; it < 40; it++) { const a = lo + (hi - lo) / 3, b = hi - (hi - lo) / 3; if (d(a) < d(b)) hi = b; else lo = a; }
    return (lo + hi) / 2;
  }

  // Fonction qui, pour une fraction de la longueur de la courbe `before`, donne celle du même endroit sur `after` (la même
  // courbe, prolongée par le pied). Seul l'ancien premier segment change de forme (la tangente du pied) : le point y est
  // projeté ; ailleurs, le segment et le paramètre restent les mêmes.
  function sameSpot(before, after) {
    const cb = before.map(cumLen), ca = after.map(cumLen), sum = cs => cs.reduce((s, c) => s + c[STEPS], 0);
    const Lb = sum(cb), La = sum(ca), shift = after.length - before.length;
    if (!(Lb > 0) || !(La > 0)) return f => f;
    return f => {
      let want = f * Lb, k = 0;
      while (k < before.length - 1 && want > cb[k][STEPS]) want -= cb[k++][STEPS];
      const c = cb[k];
      let i = 1;
      while (i < STEPS && c[i] < want) i++;
      let t = (i - 1 + (c[i] > c[i - 1] ? clamp((want - c[i - 1]) / (c[i] - c[i - 1]), 0, 1) : 0)) / STEPS;
      if (k === 0) t = project(after[shift], bezAt(before[0], t));
      const n = ca[k + shift], j = Math.min(STEPS - 1, Math.floor(t * STEPS));
      return (sum(ca.slice(0, k + shift)) + n[j] + (n[j + 1] - n[j]) * (t * STEPS - j)) / La;
    };
  }

  // Ajoute pt AVANT le premier point : le nouveau pied est l'indice 0, tout le reste glisse d'un cran.
  // - belays[].at et nodes[].at : +1 (le nouveau point est « auto » : pas de nœud) ; l'ancien premier nœud devient
  //   intérieur : `normalize` (normalizeNodes) complète sa poignée `in` manquante, avant le recalage du nom ;
  // - name_at et labels (fractions de la longueur du tracé) : recalés sur la courbe pour que le nom et les étiquettes de
  //   rappel restent au même endroit ; sans dim, laissés tels quels.
  // Renvoie la ligne (modifiée sur place).
  function prependPoint(l, pt, dim, normalize) {
    const moves = dim && l.points.length >= 2 && (l.name_at || (l.labels && l.labels.length)), before = moves ? curve(l, dim) : null;
    l.points.unshift(pt);
    l.belays = (l.belays || []).map(b => ({ ...b, at: b.at + 1 }));
    if (l.nodes) l.nodes = l.nodes.map(nd => ({ ...nd, at: nd.at + 1 }));
    if (l.starts) l.starts = l.starts.map(s => ({ ...s, at: s.at + 1 })); // autres départs : leur jonction aussi
    if (normalize) normalize(l);
    if (before) {
      const f = sameSpot(before, curve(l, dim));
      if (l.name_at) l.name_at = r4(clamp(f(l.name_at), 0.05, 0.95));
      if (l.labels) l.labels = l.labels.map(v => Math.round(clamp(f(v), 0.02, 0.98) * 100) / 100);
    }
    return l;
  }

  // Bout du tracé que prolongerait un clic en pos (normalisé) : 'foot' (premier point) ou 'top' (dernier), le plus proche
  // en pixels ; égalité : le sommet. Moins de 2 points : toujours 'top'.
  function nearestEnd(points, pos, dim) {
    if (points.length < 2) return 'top';
    const f = points[0], t = points[points.length - 1];
    const df = Math.hypot((f[0] - pos[0]) * dim.W, (f[1] - pos[1]) * dim.H), dt = Math.hypot((t[0] - pos[0]) * dim.W, (t[1] - pos[1]) * dim.H);
    return df < dt ? 'foot' : 'top';
  }

  return { prependPoint, nearestEnd, curve };
})();
if (typeof module !== 'undefined') module.exports = PointMath;
