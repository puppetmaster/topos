'use strict';
/* Prolonger un tracé par le pied — fonctions pures, sans DOM (chargé avant common.js ; testdata/pts_test.js, TestPtsJS).
   Un tracé est { points, belays: [{at, type}], nodes: [{at, type, in, out}], starts: [{at, points}], name_at, … } ; `at` est un indice de point.
   Les champs en coordonnées (label, grade_pos, pitch_pos) et `top` ne dépendent pas des indices : ils ne bougent pas. */
const PointMath = (() => {
  const r4 = v => Math.round(v * 1e4) / 1e4;
  const clamp = (v, a, b) => Math.max(a, Math.min(b, v));

  // longueur en pixels de la polyligne des points (dim : { W, H }, la photo n'est pas carrée)
  function polyLen(pts, dim) {
    let s = 0;
    for (let i = 1; i < pts.length; i++) s += Math.hypot((pts[i][0] - pts[i - 1][0]) * dim.W, (pts[i][1] - pts[i - 1][1]) * dim.H);
    return s;
  }

  // Ajoute pt AVANT le premier point : le nouveau pied est l'indice 0, tout le reste glisse d'un cran.
  // - belays[].at et nodes[].at : +1 (le nouveau point est « auto » : pas de nœud) ; l'ancien premier nœud devient
  //   intérieur : l'appelant normalise les nœuds (poignée `in` manquante), voir normalizeNodes ;
  // - name_at (fraction de la longueur du tracé) : recalé sur la polyligne pour que le nom reste au même endroit
  //   (approximation : longueurs de polyligne, pas de courbe) ; sans dim, laissé tel quel.
  // Renvoie la ligne (modifiée sur place).
  function prependPoint(l, pt, dim) {
    if (l.name_at && dim && l.points.length >= 2) {
      const L = polyLen(l.points, dim), d = Math.hypot((l.points[0][0] - pt[0]) * dim.W, (l.points[0][1] - pt[1]) * dim.H);
      if (L > 0 && d > 0) l.name_at = r4(clamp((l.name_at * L + d) / (L + d), 0.05, 0.95));
    }
    // étiquettes de rappel (fractions du tracé) : même recalage
    if (l.labels && l.labels.length && dim && l.points.length >= 2) {
      const L = polyLen(l.points, dim), d = Math.hypot((l.points[0][0] - pt[0]) * dim.W, (l.points[0][1] - pt[1]) * dim.H);
      if (L > 0 && d > 0) l.labels = l.labels.map(f => Math.round(clamp((f * L + d) / (L + d), 0.02, 0.98) * 100) / 100);
    }
    l.points.unshift(pt);
    l.belays = (l.belays || []).map(b => ({ ...b, at: b.at + 1 }));
    if (l.nodes) l.nodes = l.nodes.map(nd => ({ ...nd, at: nd.at + 1 }));
    if (l.starts) l.starts = l.starts.map(s => ({ ...s, at: s.at + 1 })); // autres départs : leur jonction aussi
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

  return { prependPoint, nearestEnd, polyLen };
})();
if (typeof module !== 'undefined') module.exports = PointMath;
