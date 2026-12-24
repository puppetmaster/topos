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

// ----- couvertures (cover-editor.js) : tracés à main levée -----
const simplify = fn('coverSimplify'), pathD = fn('coverPathD');
const line = Array.from({ length: 20 }, (_, i) => [i / 20, 0.5]);
eq(simplify(line, 0.002, 0.7), [[0, 0.5], [0.95, 0.5]], 'trait droit : deux points');
const zig = [[0, 0], [0.25, 0.2], [0.5, 0], [0.75, 0.2], [1, 0]];
eq(simplify(zig, 0.002, 1), zig, 'zigzag : tous ses coins');
eq(simplify([[0, 0], [0.5, 0.0005], [1, 0]], 0.002, 1), [[0, 0], [1, 0]], 'écart sous la tolérance : retiré');
// les distances tiennent compte du format de la page (x multiplié par largeur / hauteur)
assert.strictEqual(simplify([[0, 0], [0.5, 0.0015], [1, 0]], 0.001, 1).length, 3);
// courbe de Catmull-Rom : passe par chaque point, mêmes cubiques que le PDF
assert.strictEqual(pathD([[0, 0], [60, 30]]), 'M0 0 C10 5 50 25 60 30');
assert.match(pathD([[0, 0], [10, 10], [20, 0]]), /^M0 0 C.* 10 10 C.* 20 0$/);
const k = fn('coverAx');
assert.deepStrictEqual([k('left'), k('center'), k('right'), k(undefined)], [0, 0.5, 1, 0.5]);

// alignement : boîte d'une forme, décalage vers une référence (la page, ou la boîte de la sélection)
const box = fn('coverShapeBox'), delta = fn('coverAlignDelta');
eq(box({ kind: 'rect', x: 0.1, y: 0.2, w: 0.3, h: 0.4 }), [0.1, 0.2, 0.4, 0.6000000000000001]);
eq(box({ kind: 'path', points: [[0.5, 0.1], [0.2, 0.3], [0.4, 0.9]] }), [0.2, 0.1, 0.5, 0.9]);
const b = [0.1, 0.2, 0.3, 0.4], page = [0, 0, 1, 1];
eq(delta(b, page, 'hcenter').map(v => +v.toFixed(6)), [0.3, 0]);
eq(delta(b, page, 'vcenter').map(v => +v.toFixed(6)), [0, 0.2]);
eq(delta(b, page, 'left'), [-0.1, 0]);
eq(delta(b, page, 'right').map(v => +v.toFixed(6)), [0.7, 0]);
eq(delta(b, [0.05, 0.1, 0.5, 0.9], 'top').map(v => +v.toFixed(6)), [0, -0.1]);
eq(delta(b, [0.05, 0.1, 0.5, 0.9], 'bottom').map(v => +v.toFixed(6)), [0, 0.5]);

// ----- adresses (common.js) : un « % » mal formé ne lève jamais -----
assert.strictEqual(fn('safeDecode')('Mur%20est'), 'Mur est');
assert.strictEqual(fn('safeDecode')('%E0'), '%E0', 'mal formé : tel quel');


// ----- paliers des images (common.js) : pas de 4096 sur un appareil d'au plus 4 Go -----
{
  const at = over => load(['common.js'], { devicePixelRatio: 2, ...over }).get('mediaAt');
  const tablet = at({ navigator: { deviceMemory: 4 } }), pc = at({ navigator: { deviceMemory: 8 } }), unknown = at({ navigator: {} });
  assert.strictEqual(tablet('/media/a.jpg', 3000), '/media/a.jpg?w=2048', 'tablette 4 Go : plafond 2048');
  assert.strictEqual(at({ navigator: { deviceMemory: 2 } })('/media/a.jpg', 3000), '/media/a.jpg?w=2048', '2 Go');
  assert.strictEqual(tablet('/media/a.jpg', 3000, 1800), '/media/a.jpg', 'original plus petit que le plafond');
  assert.strictEqual(tablet('/media/a.jpg', 3000, 3400), '/media/a.jpg?w=2048', 'original plus grand : réduit');
  assert.strictEqual(tablet('/media/a.jpg', 400), '/media/a.jpg?w=1024', 'paliers inférieurs inchangés');
  assert.strictEqual(pc('/media/a.jpg', 3000), '/media/a.jpg?w=4096', 'ordinateur : 4096');
  assert.strictEqual(unknown('/media/a.jpg', 3000), '/media/a.jpg?w=4096', 'mémoire inconnue (WebKit) : 4096');
}

// ----- noms de secteur : confirmation de suppression et doublons (manage.js) -----
{
  const sameName = fn('sameName');
  assert.ok(sameName("Mur d'échauffement", 'Mur d’échauffement'), 'apostrophe typographique');
  assert.ok(sameName('  Mur   d\'échauffement ', "mur d'echauffement"), 'espaces, casse, accents');
  assert.ok(sameName('E\u0301cho', '\u00c9cho'), 'NFC');
  assert.ok(!sameName('Grand mur', 'Grand mur 2'));
  assert.ok(!sameName('', 'x'));
}

console.log('helpers_test.js : ok');
