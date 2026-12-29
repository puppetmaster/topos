'use strict';
// Tests de web/pts.js (fonctions pures) : lancés par pts_node_test.go ou `node testdata/pts_test.js`.
const P = require('../web/pts.js');
const assert = require('assert');
const eq = (a, b, msg) => assert.deepStrictEqual(a, b, msg);
const dim = { W: 1000, H: 1000 };

// décalage des indices
let l = {
  points: [[0.5, 0.9], [0.5, 0.6], [0.5, 0.3], [0.5, 0.1]],
  belays: [{ at: 2, type: 'rappel' }], top: 'arbre', label: [0.5, 0.95], grade_pos: [0.55, 0.4],
  nodes: [{ at: 0, type: 'corner', out: [0, -0.1] }, { at: 2, type: 'smooth', in: [0, 0.05], out: [0, -0.05] }],
};
const same = P.prependPoint(l, [0.5, 0.95], dim);
assert.strictEqual(same, l, 'modifié sur place');
eq(l.points, [[0.5, 0.95], [0.5, 0.9], [0.5, 0.6], [0.5, 0.3], [0.5, 0.1]]);
eq(l.belays, [{ at: 3, type: 'rappel' }]);
eq(l.nodes.map(n => n.at), [1, 3]);
eq(l.nodes[0].type, 'corner');
eq(l.top, 'arbre'); eq(l.label, [0.5, 0.95]); eq(l.grade_pos, [0.55, 0.4]);

// sans belays ni nodes : pas d'erreur, rien n'apparaît de force
l = { points: [[0.2, 0.8], [0.2, 0.2]] };
P.prependPoint(l, [0.2, 0.9]);
eq(l.points.length, 3); eq(l.belays, []); assert.strictEqual(l.nodes, undefined);

// name_at : le nom reste au même endroit (tracé droit 0.8 -> 0.2 = 600 px, ajout de 100 px)
l = { points: [[0.2, 0.8], [0.2, 0.2]], name_at: 0.5 };
P.prependPoint(l, [0.2, 0.9], dim);
eq(l.name_at, 0.5714); // (0.5*600+100)/700
// bornes, et sans dim : inchangé
l = { points: [[0.2, 0.8], [0.2, 0.2]], name_at: 0.93 };
P.prependPoint(l, [0.2, 0.99], dim);
assert.ok(l.name_at <= 0.95);
l = { points: [[0.2, 0.8], [0.2, 0.2]], name_at: 0.4 };
P.prependPoint(l, [0.2, 0.9]);
eq(l.name_at, 0.4);

// tracé courbe : le nom reste au même endroit, même sur l'ancien premier segment, que la tangente du pied déforme
const bez = ([a, b, c, d], t) => [0, 1].map(i => (1 - t) ** 3 * a[i] + 3 * (1 - t) ** 2 * t * b[i] + 3 * (1 - t) * t * t * c[i] + t ** 3 * d[i]);
function pointAt(line, d, f) {
  const q = P.curve(line, d).flatMap((s, k) => Array.from({ length: 401 }, (_, i) => bez(s, i / 400)).slice(k ? 1 : 0));
  const cum = [0];
  for (let i = 1; i < q.length; i++) cum.push(cum[i - 1] + Math.hypot(q[i][0] - q[i - 1][0], q[i][1] - q[i - 1][1]));
  return q[cum.findIndex(c => c >= f * cum[cum.length - 1])];
}
const photo = { W: 3000, H: 2000 };
for (const nodes of [undefined, [{ at: 0, type: 'smooth', out: [0.05, -0.02] }, { at: 2, type: 'corner', in: [-0.03, 0.06] }]])
  for (const at of [0.08, 0.3, 0.62, 0.9]) {
    l = { points: [[0.5, 0.8], [0.3, 0.6], [0.6, 0.45], [0.4, 0.1]], name_at: at, nodes };
    const was = pointAt(l, photo, at);
    P.prependPoint(l, [0.8, 0.85], photo);
    const now = pointAt(l, photo, l.name_at), gap = Math.hypot(now[0] - was[0], now[1] - was[1]);
    // sur le premier segment, la courbe elle-même bouge : on s'en tient au point le plus proche
    assert.ok(gap < (at === 0.08 ? 40 : 2), `name_at ${at} : le nom glisse de ${gap.toFixed(1)} px`);
  }
// étiquettes de rappel : même recalage, 2 décimales
l = { points: [[0.2, 0.8], [0.2, 0.2]], labels: [0.5, 0.75] };
P.prependPoint(l, [0.2, 0.9], dim);
eq(l.labels, [0.57, 0.79]);
// normalize est appelé une fois les indices décalés, avant le recalage
let seen = null;
l = { points: [[0.2, 0.8], [0.2, 0.2]], name_at: 0.5 };
P.prependPoint(l, [0.2, 0.9], dim, x => { seen = x.points.length; });
eq(seen, 3);
// nouveau pied confondu avec l'ancien : rien ne bouge
l = { points: [[0.2, 0.8], [0.4, 0.5], [0.2, 0.2]], name_at: 0.3 };
P.prependPoint(l, [0.2, 0.8], photo);
eq(l.name_at, 0.3);

// bout le plus proche (photo non carrée : pixels, pas normalisé)
const pts = [[0.5, 0.9], [0.5, 0.5], [0.5, 0.1]];
eq(P.nearestEnd(pts, [0.5, 0.97], dim), 'foot');
eq(P.nearestEnd(pts, [0.5, 0.03], dim), 'top');
eq(P.nearestEnd(pts, [0.9, 0.5], dim), 'top'); // égalité : sommet
eq(P.nearestEnd(pts, [0.5, 0.6], dim), 'foot');
eq(P.nearestEnd([[0.5, 0.5]], [0.5, 0.9], dim), 'top');
eq(P.nearestEnd([[0.1, 0.5], [0.9, 0.5]], [0.45, 0.5], { W: 3000, H: 1000 }), 'foot');
console.log('pts_test.js : OK');
