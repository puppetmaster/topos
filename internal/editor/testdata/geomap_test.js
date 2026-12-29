'use strict';
// Tests de GeoMath (web/geomap.js, fonctions pures) : lancés par geomap_node_test.go ou `node testdata/geomap_test.js`.
global.h = () => null; // geomap.js déclare aussi la fenêtre (DOM), jamais appelée ici
const G = require('../web/geomap.js');
const assert = require('assert');
const near = (a, b, eps, msg) => assert.ok(Math.abs(a - b) <= eps, `${msg} : ${a} ≠ ${b}`);

// zoom 0 : le monde fait 256 px ; (0, 0) au centre
let p = G.project(0, 0, 0);
near(p.x, 128, 1e-9, 'x équateur'); near(p.y, 128, 1e-9, 'y équateur');
// tuile connue : Bouilland (47.15, 4.78) au zoom 15 -> tuile x 16819, y 11505 (formule OSM, asinh(tan(lat)))
p = G.project(47.15, 4.78, 15);
assert.strictEqual(Math.floor(p.x / 256), 16819);
assert.strictEqual(Math.floor(p.y / 256), 11505);
// aller-retour
for (const [lat, lon, z] of [[47.0987, 4.7763, 16], [-33.9, 151.2, 12], [64.1, -21.9, 5], [0, 179.99, 3]]) {
  const q = G.project(lat, lon, z), b = G.unproject(q.x, q.y, z);
  near(b.lat, lat, 1e-9, 'lat'); near(b.lon, lon, 1e-9, 'lon');
}
// longitude rebouclée, latitude bornée
near(G.unproject(256 * 1.25, 128, 0).lon, -90, 1e-9, 'lon rebouclée');
assert.ok(Number.isFinite(G.project(90, 0, 3).y));
assert.strictEqual(G.round5(47.098765432), 47.09877);

// tuiles d'une vue 600 × 380 : couvrent la vue, pas de rangée hors du monde, x rebouclé
let ts = G.tiles(47.15, 4.78, 15, 600, 380);
assert.ok(ts.length >= 6 && ts.length <= 12, 'nombre de tuiles ' + ts.length);
assert.ok(ts.some(t => t.left <= 0 && t.top <= 0), 'coin haut-gauche couvert');
assert.ok(ts.some(t => t.left + 256 >= 600 && t.top + 256 >= 380), 'coin bas-droit couvert');
ts = G.tiles(80, 179.9, 2, 600, 600);
assert.ok(ts.every(t => t.y >= 0 && t.y < 4 && t.x >= 0 && t.x < 4), 'tuiles dans le monde');
assert.ok(new Set(ts.map(t => t.z + '/' + t.ux + '/' + t.y)).size === ts.length, 'clés uniques');
assert.strictEqual(G.tileURL({ z: 15, x: 16819, y: 11649 }), 'https://tile.openstreetmap.org/15/16819/11649.png');

// vue qui montre tous les points, marges comprises
const box = [[47.09, 4.77], [47.10, 4.79], [47.095, 4.76]], f = G.fit(box, 360, 600, 40, 17), fc = G.project(f.lat, f.lon, f.z);
for (const [la, lo] of box) { const q = G.project(la, lo, f.z); assert.ok(Math.abs(q.x - fc.x) <= 140 + 1e-6 && Math.abs(q.y - fc.y) <= 260 + 1e-6, 'point hors de la vue'); }
assert.strictEqual(G.fit([[47, 4]], 360, 600, 40, 16).z, 16);
near(G.metersPerPixel(0, 0), 156543.03, 0.01, 'mètres par pixel');

// un trait prolonge le sentier par le bout le plus proche
const D = (a, b) => Math.hypot(a[0] - b[0], a[1] - b[1]), tr0 = [[0, 0], [0, 10]];
assert.deepStrictEqual(G.join([], [[1, 1], [2, 2]], D, 1), [[1, 1], [2, 2]]);
assert.deepStrictEqual(G.join(tr0, [[0, 10.5], [0, 20]], D, 1), [[0, 0], [0, 10], [0, 20]], 'repart du bout');
assert.deepStrictEqual(G.join(tr0, [[0, 14], [0, 20]], D, 1), [[0, 0], [0, 10], [0, 14], [0, 20]], 'trop loin pour accrocher');
assert.deepStrictEqual(G.join(tr0, [[0, -0.5], [0, -9]], D, 1), [[0, -9], [0, 0], [0, 10]], 'par le départ, retourné');
assert.deepStrictEqual(G.join(tr0, [[0, 11]], D, 5), [[0, 0], [0, 10], [0, 11]], 'un point seul s\'ajoute toujours');
assert.deepStrictEqual(tr0, [[0, 0], [0, 10]], 'liste d\'origine intacte');
console.log('geomap : ok');
