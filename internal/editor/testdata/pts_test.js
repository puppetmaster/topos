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

// name_at : le nom reste au même endroit (polyligne 0.8 -> 0.2 = 600 px, ajout de 100 px)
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

// bout le plus proche (photo non carrée : pixels, pas normalisé)
const pts = [[0.5, 0.9], [0.5, 0.5], [0.5, 0.1]];
eq(P.nearestEnd(pts, [0.5, 0.97], dim), 'foot');
eq(P.nearestEnd(pts, [0.5, 0.03], dim), 'top');
eq(P.nearestEnd(pts, [0.9, 0.5], dim), 'top'); // égalité : sommet
eq(P.nearestEnd(pts, [0.5, 0.6], dim), 'foot');
eq(P.nearestEnd([[0.5, 0.5]], [0.5, 0.9], dim), 'top');
eq(P.nearestEnd([[0.1, 0.5], [0.9, 0.5]], [0.45, 0.5], { W: 3000, H: 1000 }), 'foot');
console.log('pts_test.js : OK');
