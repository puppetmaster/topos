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
console.log('geomap : ok');
