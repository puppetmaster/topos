'use strict';
// Tests de web/renum.js (fonctions pures) : lancés par renum_node_test.go ou `node testdata/renum_test.js`.
const R = require('../web/renum.js');
const assert = require('assert');
const mk = nums => nums.map((num, i) => ({ id: i + 1, num }));
const apply = (routes, changes) => { const m = new Map(changes.map(c => [c.id, c.apres])); return routes.map(r => (m.has(r.id) ? m.get(r.id) : r.num)); };
const range = (a, b) => Array.from({ length: b - a + 1 }, (_, i) => String(a + i));
const eq = (a, b, msg) => assert.deepStrictEqual(a, b, msg);

// analyse
eq(R.parse('11b'), { base: 11, suffix: 'b' });
eq(R.parse("5'"), { base: 5, suffix: "'" });
eq(R.parse('12bis'), { base: 12, suffix: 'bis' });
eq(R.parse('0'), { base: 0, suffix: '' });
eq(R.parse('A'), null); eq(R.parse('L1'), null); eq(R.parse(''), null); eq(R.parse(null), null);

// données réelles
const DERNIER = mk(range(1, 25));
const ROIS = mk(['1', '2', '4', '5', "5'", '6', '3', '7', '8', '9', '10', '11', '12', '13']);
const TROU = mk([...range(0, 12), '12bis', '13']);

// 1. insertion
let p = R.planInsert(DERNIER, '10');
eq(p.num, '11'); eq(p.changes.length, 15); eq(p.alt, '10b');
eq(apply(DERNIER, p.changes).slice(0, 10), range(1, 10)); eq(apply(DERNIER, p.changes).slice(10), range(12, 26));
eq(R.describe(p.changes), '11 à 25 deviennent 12 à 26');
p = R.planInsert(mk(['1', '2', '5']), '2');         // 3 libre : rien ne bouge
eq(p.num, '3'); eq(p.changes, []); eq(p.alt, null);
p = R.planInsert(mk(['1', '2', '3']), '3');         // dernière : 4 libre
eq(p.num, '4'); eq(p.changes, []);
p = R.planInsert(mk(['1', '2', '3', '3b']), '3');   // 4 libre malgré la variante de 3
eq(p.num, '4'); eq(p.changes, []);
p = R.planInsert(mk(['1', '2', '2b', '3', '3b', '4']), '2b'); // sélection sur une variante : N = 2
eq(p.num, '3'); eq(apply(mk(['1', '2', '2b', '3', '3b', '4']), p.changes), ['1', '2', '2b', '4', '4b', '5']);
eq(p.alt, '2c');
p = R.planInsert(mk(['1', '1b', '2', '3']), '1');   // b pris → c
eq(p.num, '2'); eq(p.alt, '1c');
p = R.planInsert(mk(['0', '1', '2']), '0');         // départ à 0
eq(p.num, '1'); eq(apply(mk(['0', '1', '2']), p.changes), ['0', '2', '3']);
p = R.planInsert(mk(['A', '1', 'L1', '2']), '1');   // sans base préservés
eq(apply(mk(['A', '1', 'L1', '2']), p.changes), ['A', '1', 'L1', '3']);
eq(R.planInsert(mk(['A', '1']), 'A'), null);        // sélection sans base : comportement actuel
eq(R.planInsert(mk(['1']), ''), null);
eq(R.planInsert(mk(['1', '2', '012', '12']), '1'), null); // « 012 » et « 12 » donneraient deux « 13 » : pas de décalage
// liste dans le désordre : décalage par valeur
p = R.planInsert(ROIS, '4');                        // 5 pris (5 et 5')
eq(apply(ROIS, p.changes), ['1', '2', '4', '6', "6'", '7', '3', '8', '9', '10', '11', '12', '13', '14']);
eq(R.conflicts(ROIS, p.changes), false);

// 2. suppression
let rs = mk(['1', '2', '3', '4']);
let ch = R.planDelete(rs, rs[1]);                   // supprimer 2 : 3,4 → 2,3 (la 2 supprimée reste dans la liste d'origine)
eq(ch.map(c => [c.avant, c.apres]), [['3', '2'], ['4', '3']]);
eq(R.describe(ch), '3 à 4 deviennent 2 à 3');
rs = mk(['1', '2', '2b', '3']);
eq(R.planDelete(rs, rs[1]), []);                    // 2b reste : pas de décalage
eq(R.planDelete(rs, rs[2]), []);                    // supprimer une variante : rien
rs = mk(['1', '2', '3']);
eq(R.planDelete(rs, rs[2]), []);                    // dernière : rien à décaler
rs = mk(['0', '1', '2']);
eq(R.planDelete(rs, rs[0]).map(c => c.apres), ['0', '1']); // départ à 0 supprimé : tout −1 (0 libre → 1 devient 0)
rs = mk(['A', '1', '2']);
eq(R.planDelete(rs, rs[0]), []);                    // sans base
rs = mk(['1', '2', '3', '3b', '4']);
eq(R.planDelete(rs, rs[1]).map(c => c.apres), ['2', '2b', '3']);

// 3. déplacement manuel
rs = mk(range(1, 6));                               // la 5 devient 2 : [2,4] +1
ch = R.planMove(rs, 5, '5', '2');
eq(ch.map(c => [c.avant, c.apres]), [['2', '3'], ['3', '4'], ['4', '5']]);
eq(R.describe(ch), '2 à 4 deviennent 3 à 5');
ch = R.planMove(rs, 2, '2', '5');                   // la 2 devient 5 : [3,5] −1
eq(ch.map(c => [c.avant, c.apres]), [['3', '2'], ['4', '3'], ['5', '4']]);
eq(R.planMove(rs, 2, '2', '9'), []);                // libre : rien
eq(R.planMove(rs, 2, '2', 'A'), []);                // sans base : rien
eq(R.planMove(rs, 2, '2', ''), []);
eq(R.planMove(rs, 2, '2', '2b'), []);               // même base
eq(R.planMove(mk(['2', '2b']), 1, '2', '2b'), null); // doublon saisi : on ne touche à rien
rs = mk(['1', '2', '2b', '3', '4']);                // les variantes suivent leur base
ch = R.planMove(rs, 5, '4', '2');
eq(apply(rs, ch), ['1', '3', '3b', '4', '4']);       // la 4 (saisie « 2 ») garde le numéro saisi : appliqué par l'appelant
rs = mk(['1', '2', '2b', '3', '4']); rs[4].num = '2c';
eq(R.conflicts(rs, []), false);
rs = mk(['1', '2', '3', '3b', '4']);                // la 2 devient 4 : [3,4] −1, variantes avec
ch = R.planMove(rs, 2, '2', '4');
eq(ch.map(c => [c.avant, c.apres]), [['3', '2'], ['3b', '2b'], ['4', '3']]);
// variante saisie (ticket 81) : elle ne prend pas de base, rien ne se décale vers le haut
rs = mk(['22', '23', '24', '30']);                  // nouvelle voie (30) nommée 23bis : la 23 reste 23, la 24 reste 24
eq(R.planMove(rs, 4, '30', '23bis'), []);
rs = mk(['22', '23', '24', '25']);                  // la 24 devient 23bis : 25 → 24 (trou refermé)
ch = R.planMove(rs, 3, '24', '23bis');
eq(apply(rs, ch.concat([{ id: 3, avant: '24', apres: '23bis' }])), ['22', '23', '23bis', '24']);
rs = mk(['22', '23', '24', '25']);                  // la 22 devient 24bis : base libérée en dessous, rien ne bouge
eq(R.planMove(rs, 1, '22', "24'"), []);
rs = mk(['22', '23', '24bis', '25', '26']);         // variante orpheline (pas de 24) devenue 23bis : le trou se referme
ch = R.planMove(rs, 3, '24bis', '23bis');
eq(apply(rs, ch.concat([{ id: 3, avant: '24bis', apres: '23bis' }])), ['22', '23', '23bis', '24', '25']);
rs = mk(['22', '23', '24', '24bis', '25']);         // la 24 reste : la 24bis devenue 23bis ne décale rien
eq(R.planMove(rs, 4, '24bis', '23bis'), []);
rs = mk(['22', '23', '23bis', '24']);               // 23bis devient 23ter : même base
eq(R.planMove(rs, 3, '23bis', '23ter'), []);
rs = mk(['1', '2', '3', '3b', '4']);                // variante déplacée, sa base reste occupée : insertion
ch = R.planMove(rs, 4, '3b', '1');
eq(apply(rs, ch).filter((_, i) => i !== 3), ['2', '3', '4', '5']);
{ // jamais de doublon, quel que soit le déplacement (exhaustif sur une liste à variantes)
  const base = ['0', '1', '2', '2b', '3', 'A', '4', '4bis', '5'];
  for (let i = 0; i < base.length; i++) for (const to of ['0', '1', '2', '2b', '3', '4', '5', '6', '9', '3b']) {
    const r0 = mk(base), id = r0[i].id, before = r0[i].num;
    const c = R.planMove(r0, id, before, to);
    if (c === null) continue;
    const after = apply(r0, c.concat([{ id, avant: before, apres: to }]));
    const nums = after.filter(x => x !== '');
    assert.strictEqual(new Set(nums).size, nums.length, `doublon ${before}→${to} : ${after}`);
  }
}

// 4. renumérotation dans l'ordre
ch = R.planOrder(ROIS);
eq(apply(ROIS, ch), ['1', '2', '3', '4', "4'", '5', '6', '7', '8', '9', '10', '11', '12', '13']);
ch = R.planOrder(TROU);
eq(ch, []);                                         // … 12 12bis 13 déjà en ordre
const T2 = mk(['0', '1', '3', '3bis', '4']);
eq(apply(T2, R.planOrder(T2)), ['0', '1', '2', '2bis', '3']);
{ // idempotence
  for (const l of [ROIS, TROU, T2, DERNIER, mk(['7', '3', '3b', 'A', '9', '9b', '1'])]) {
    const once = apply(l, R.planOrder(l));
    const again = R.planOrder(l.map((r, i) => ({ id: r.id, num: once[i] })));
    eq(again, [], 'idempotence');
    eq(new Set(once.filter(Boolean)).size, once.filter(Boolean).length, 'doublon');
  }
}
eq(apply(mk(['5', '2', '3']), R.planOrder(mk(['5', '2', '3']))), ['2', '3', '4']); // commence à la plus petite base
eq(apply(mk(['5b', '5']), R.planOrder(mk(['5b', '5']))), ['5b', '6']);              // variante sans plain avant : nouvelle base
eq(apply(mk(['3', '3b', '9b']), R.planOrder(mk(['3', '3b', '9b']))), ['3', '3b', '4b']); // 3b déjà pris → nouvelle base
eq(apply(mk(['A', 'L1', '']), R.planOrder(mk(['A', 'L1', '']))), ['A', 'L1', '']);
eq(R.planOrder([]), []);

// 6. textes citant des numéros
const c11 = R.planInsert(DERNIER, '10').changes;
for (const t of ['Voir la voie 12 à gauche', 'voies 12, 13 et 14', 'n° 12', 'Les voies 20 à 22', 'comme la 12 à 14', 'Voie 25 ouverte en 1999']) assert.ok(R.citesChanged([t], c11), t);
for (const t of ['', 'Attention aux chutes de pierres', 'voie 3 sympa', 'longueur 30 m', 'ouverte en 1999']) assert.ok(!R.citesChanged([t], c11), t);
assert.ok(!R.citesChanged(['voie 12'], []));
// 5. déplacement dans la liste : la voie prend le numéro de celle qu'elle dépasse
const mv = (nums, from, to) => { const rs = mk(nums); const id = rs[from].id; rs.splice(to, 0, rs.splice(from, 1)[0]); const q = R.planReorder(rs, id, to, to < from); if (!q) return null; return apply(rs, q.changes.concat([{ id, avant: rs[to].num, apres: q.num }])); };
eq(mv(range(1, 25), 14, 10), [...range(1, 10), '11', '12', '13', '14', '15', ...range(16, 25)]); // la 15 monte avant la 11 : 15→11, 11..14→12..15
eq(mv(range(1, 25), 14, 10)[10], '11');
eq(mv(range(1, 5), 0, 3), ['1', '2', '3', '4', '5']);              // la 1 descend après la 4 : 1→4, 2..4→1..3
eq(mv(range(1, 5), 4, 0), ['1', '2', '3', '4', '5']);              // la 5 monte en tête
eq(mv(range(1, 5), 1, 2), ['1', '2', '3', '4', '5']);              // échange de deux voisines
eq(mv(['1', '2', '3', '3b', '4'], 4, 2), ['1', '2', '3', '4', '4b']); // la 4 passe avant la 3 : 3 et 3b → 4 et 4b
eq(mv(['1', '2', '3', '3b', '4'], 3, 1), null);                    // variante déplacée : numéros inchangés
eq(mv(['1', 'A', '3'], 2, 1), null);                               // voisine sans base
eq(mv(ROIS.map(r => r.num), 6, 2), null);                         // Les enfants rois : la 3 remonte avant la 4, numéros déjà dans l'ordre
eq(mv(ROIS.map(r => r.num), 0, 5), ['1', '3', '4', "4'", '5', '6', '2', ...range(7, 13)]); // la 1 descend après la 6 : 1→6, 2..6→1..5 (la 3, plus bas dans la liste, devient 2)
eq(mv(['1', '5', '2', '3'], 3, 1), null);                          // liste pas en ordre à cet endroit : rien

// 7. départ commun : suit la renumérotation par identifiant ; référence supprimée : détaché, tracé propre conservé
{
  const rs = [
    { id: 1, num: '20', line: { points: [[0, 0]] } },
    { id: 2, num: '21', line: { from: { route: '20', belay: 1, rid: 1 }, points: [[0.1, 0.1], [0.2, 0.2]] } },
    { id: 3, num: '22', line: { from: { route: '99', belay: 1 }, points: [[0, 0]] } }, // sans rid : laissé tel quel
  ];
  const ch = R.planInsert(rs, '19').changes;          // insertion après la 19 : 20, 21, 22 décalent d'un cran
  const m = new Map(ch.map(c => [c.id, c.apres]));
  rs.forEach(r => { if (m.has(r.id)) r.num = m.get(r.id); });
  eq(R.followFrom(rs), []);
  eq(rs[1].line.from.route, '21', 'from.route suit le numéro de la référence');
  eq(rs[2].line.from.route, '99');
  const gone = R.followFrom(rs.filter(r => r.id !== 1));
  eq(gone, ['22']);
  eq(rs[1].line.from, null);
  eq(rs[1].line.points.length, 2, 'le tracé propre reste');
}
console.log('ok');
