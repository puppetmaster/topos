'use strict';
// Tests de web/orient.js (fonctions pures) : lancés par orient_node_test.go ou `node testdata/orient_test.js`.
const O = require('../web/orient.js');
const assert = require('assert');
const eq = (a, b, msg) => assert.deepStrictEqual(a, b, msg);

// mêmes cas que la lecture du site (compass.go)
const cases = require('../../render/site/testdata/orient_cases.json');
for (const [txt, want] of Object.entries(cases)) eq(O.parse(txt), want, JSON.stringify(txt));

// écriture dans l'ordre de la rose, en français
eq(O.format(['se', 's']), 'SE, S');
eq(O.format(['w', 'n', 'sw']), 'N, SO, O');
eq(O.format([]), '');

// clic : ajoute, retire, remplace un texte non reconnu, normalise un texte reconnu
eq(O.toggle('', 's'), 'S');
eq(O.toggle('S', 'se'), 'SE, S');
eq(O.toggle('SE, S', 's'), 'SE');
eq(O.toggle('SE', 'se'), '');
eq(O.toggle('variable', 'n'), 'N');
eq(O.toggle('Sud-Ouest', 'w'), 'SO, O');

// non reconnu
assert.ok(O.unknown('variable'));
assert.ok(!O.unknown(''));
assert.ok(!O.unknown('  '));
assert.ok(!O.unknown('Sud'));
console.log('orient : ok');
