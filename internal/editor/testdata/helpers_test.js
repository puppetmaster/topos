'use strict';
// Tests des petites fonctions de l'éditeur (coordonnées, tailles, noms, réglages des illustrations) dans le bac à
// sable de jsenv.js : lancés par editorjs_test.go ou `node testdata/helpers_test.js`.
const assert = require('assert');
const { load } = require('./jsenv.js');

const env = load();
const J = x => JSON.parse(JSON.stringify(x));
const eq = (a, b, msg) => assert.deepStrictEqual(J(a), J(b), msg);
const fn = name => env.get(name);

// ----- coordonnées (topo.js) -----
const parseCoord = fn('parseCoord'), parseGeo = fn('parseGeo');
assert.strictEqual(parseCoord(' 47.0987 '), 47.0987);
assert.strictEqual(parseCoord('4,7763'), 4.7763, 'virgule décimale');
assert.strictEqual(parseCoord('-0.5'), -0.5);
assert.ok(Number.isNaN(parseCoord('47.1.2')));
assert.ok(Number.isNaN(parseCoord('N47')));
// séparateurs : virgule, point-virgule, espace ; virgule décimale ; degrés et parenthèses ignorés
for (const s of ['47.0987, 4.7763', '47.0987;4.7763', '47.0987 4.7763', '47,0987 4,7763', '(47.0987°, 4.7763°)', '[47.0987,4.7763]']) {
  eq(parseGeo(s), { lat: 47.0987, lon: 4.7763 }, s);
}
assert.strictEqual(parseGeo(''), null);
assert.strictEqual(parseGeo('  '), null);
assert.match(parseGeo('47.0987').err, /Format attendu/);
assert.match(parseGeo('abc, def').err, /Format attendu/);
assert.match(parseGeo('95, 4').err, /Latitude/);
assert.match(parseGeo('47, 200').err, /Longitude/);
assert.strictEqual(fn('geoErr')('47, 4'), '');
assert.match(fn('geoErr')('47'), /Format/);
eq(fn('geoBody')('47, 4'), { lat: 47, lon: 4 });
assert.strictEqual(fn('geoBody')('x'), null);
assert.strictEqual(fn('geoText')({ lat: 47.1, lon: 4.2 }), '47.1, 4.2');
assert.strictEqual(fn('geoText')(null), '');
assert.strictEqual(fn('osmLinkURL')(47.1, 4.2), 'https://www.openstreetmap.org/?mlat=47.10000&mlon=4.20000#map=16/47.10000/4.20000');

// ----- tailles de fichiers : envoi d'image (Ko, Mo binaires), publication (ko, Mo décimaux, virgule) -----
const fmtSize = fn('fmtSize'), pubSize = fn('pubSize');
assert.strictEqual(fmtSize(100), '1 Ko', 'jamais 0 Ko');
assert.strictEqual(fmtSize(300 * 1024), '300 Ko');
assert.strictEqual(fmtSize(3.5 * 1024 * 1024), '3.5 Mo');
assert.strictEqual(pubSize(10), '1 ko');
assert.strictEqual(pubSize(450e3), '450 ko');
assert.strictEqual(pubSize(23.9e6), '23,9 Mo');

// ----- noms et libellés (common.js, library.js) -----
const slugOf = fn('slugOf');
assert.strictEqual(slugOf('Les topos du PNCC'), 'les-topos-du-pncc');
assert.strictEqual(slugOf('Combe à la Vieille'), 'combe-a-la-vieille', 'accents retirés');
assert.strictEqual(slugOf('  --Écho !! '), 'echo');
assert.strictEqual(slugOf('???'), 'topo', 'rien de lisible : « topo »');
assert.strictEqual(fn('plural')(1, 'voie', 'voies'), '1 voie');
assert.strictEqual(fn('plural')(2, 'voie', 'voies'), '2 voies');
assert.strictEqual(fn('plural')(0, 'voie', 'voies'), '0 voie');
assert.strictEqual(fn('statsLine')('2 secteurs', '', null, '10 voies'), '2 secteurs · 10 voies');
assert.strictEqual(fn('joinNames')(['A', 'B']), 'A, B');
assert.strictEqual(fn('histDate')('pas une date'), '');
assert.match(fn('histDate')('2026-12-15T21:05:00Z'), /15\/12\/2026/);
assert.strictEqual(fn('pubDate')(''), '');

// ----- illustrations des secteurs (pdf-blocks.js) : largeur, texte de l'emplacement -----
const pdfbW = fn('pdfbW'), pdfbWhere = fn('pdfbWhere');
assert.strictEqual(pdfbW(5), 10, 'au moins 10 %');
assert.strictEqual(pdfbW(120), 100, 'au plus 100 %');
assert.strictEqual(pdfbW(33.4), 33);
assert.strictEqual(pdfbWhere({ place: 'auto', width: 0, side: 'right' }), 'avec les voies · largeur colonne · à droite');
assert.strictEqual(pdfbWhere({ place: 'auto', width: 60, side: 'left' }), 'avec les voies · largeur 60 % · à gauche');
assert.strictEqual(pdfbWhere({ place: 'page', width: 60 }), 'page à part');
assert.strictEqual(pdfbWhere({ place: 'none' }), 'hors du PDF');
assert.strictEqual(fn('pdfbWantTxt')('route', { route: '12' }), 'après la voie 12');
assert.strictEqual(fn('pdfbWantTxt')('list', {}), 'avec la liste');

console.log('helpers_test.js : ok');
