'use strict';
// Tests de l'état du secteur (web/sector-state.js : payload, snapshot, historique ; web/sector-nodes.js : points)
// dans le bac à sable de jsenv.js : lancés par editorjs_test.go ou `node testdata/sector_state_test.js`.
const assert = require('assert');
const { load } = require('./jsenv.js');
// les valeurs du bac à sable viennent d'un autre « royaume » (Array, Object) : comparées en JSON
const J = x => JSON.parse(JSON.stringify(x));
const eq = (a, b, msg) => assert.deepStrictEqual(J(a), J(b), msg);

// un secteur de deux voies, comme le renvoie GET /api/sector/…
function sector() {
  const env = load();
  env.run(`site = 'demo'; slug = 'mur'; topo = { sites: [], sectors: [], bands: [], text: {} }; WS = { sites: [] };
    data = { mtime: '1', file: '01-mur.yaml', name: 'Mur', description: '', photos: [], illustrations: [], page_breaks: ['3'], routes: [
      { num: '1', name: 'Un', grade: '6a', description: '', openers: ['Moi'], status: '', line: { photo: 'p', points: [[0.1, 0.9], [0.1, 0.5], [0.1, 0.1]], belays: [] }, lines: [], pitches: [] },
      { num: '2', name: 'Deux', grade: '6b', description: '', openers: [], status: '', line: null, lines: [], pitches: [
        { orig: 0, grade: '5c', length: 20 }, { orig: 1, grade: '6a', length: 25 } ] } ] };
    for (const g of ['6a', '6b', '5c']) grades.set(g, { valid: true });
    grades.set('zz', { valid: false });
    initState();
    // page non construite : ses éléments (el) sont de faux éléments, que les rendus peuvent toucher
    Object.setPrototypeOf(el, __fake('el'));`);
  return env;
}

// ce qui s'écrit : le secteur tel qu'il est, positions dans le fichier comprises
let env = sector();
let p = env.get('payload')();
assert.strictEqual(p.name, 'Mur');
eq(p.page_breaks, ['3']);
assert.strictEqual(p.pdf_layout, '', 'auto : clé vide');
eq(p.routes.map(r => [r.orig, r.num, r.grade]), [[0, '1', '6a'], [1, '2', '6b']]);
eq(p.routes[1].pitches.map(x => [x.orig, x.grade, x.length]), [[0, '5c', 20], [1, '6a', 25]]);
// la clé de comparaison ignore les positions (orig), qui changent à chaque enregistrement
const keyOf = env.get('keyOf');
assert.strictEqual(keyOf({ a: 1, orig: 3 }), keyOf({ a: 1, orig: 7 }));
assert.strictEqual(env.get('snapshot')().problems.length, 0);
assert.strictEqual(env.get('snapshot')().key, env.run('S.savedKey'), 'au chargement : tout est enregistré');

// Un tracé réduit à un point (removePoint, qui modifie le tracé sur place) : le dernier tracé enregistré part à sa
// place, jamais le tracé à un point (régression : l'état enregistré partageait les objets de tracé).
env.run(`const l = S.routes[0].lines[0]; removePoint(l, 2); removePoint(l, 1);`);
assert.strictEqual(env.run('S.routes[0].lines[0].points.length'), 1);
let s = env.get('snapshot')();
eq(s.problems, ['le tracé de la voie 1 n\'a qu\'un point (il en faut 2 au moins)']);
assert.strictEqual(s.body.routes[0].line.points.length, 3, 'repli : le dernier tracé enregistré');
assert.strictEqual(s.body.routes[1].name, 'Deux', 'le reste s\'écrit');

// cotation illisible, nom vide, interdiction trop longue : chaque partie garde sa dernière valeur enregistrée
env = sector();
env.run(`S.routes[1].grade = 'zz'; S.name = ' '; S.routes[0].warning = 'x'.repeat(2000); S.routes[0].name = 'Un bis';`);
s = env.get('snapshot')();
assert.strictEqual(s.body.routes[1].grade, '6b');
assert.strictEqual(s.body.name, 'Mur');
assert.strictEqual(s.body.routes[0].warning, '');
assert.strictEqual(s.body.routes[0].name, 'Un bis', 'les autres changements partent');
assert.strictEqual(s.problems.length, 3, JSON.stringify(s.problems));
// cotation en cours de vérification (inconnue du cache) : pas encore écrite non plus
env.run(`S.routes[1].grade = '7c'; S.name = 'Mur'; S.routes[0].warning = '';`);
s = env.get('snapshot')();
eq(s.problems, ['cotation de la voie 2 en cours de vérification']);
// longueur sans cotation : les longueurs enregistrées partent, telles quelles
env = sector();
env.run(`S.routes[1].pitches[0].grade = '';`);
s = env.get('snapshot')();
eq(s.body.routes[1].pitches.map(x => x.grade), ['5c', '6a']);
assert.strictEqual(s.pitchSubst[1], true);

// historique : annuler et rétablir
env = sector();
env.run(`pushHistory(); S.name = 'Nouveau nom'; S.routes[0].grade = '6b';`);
env.run('undo()');
assert.strictEqual(env.run('S.name'), 'Mur');
assert.strictEqual(env.run('S.routes[0].grade'), '6a');
env.run('redo()');
assert.strictEqual(env.run('S.name'), 'Nouveau nom');
assert.strictEqual(env.run('S.undo.length'), 1);
// plafond : 300 étapes
env.run('for (let i = 0; i < 320; i++) pushHistory();');
assert.strictEqual(env.run('S.undo.length'), 300);
assert.strictEqual(env.run('S.redo.length'), 0, 'une nouvelle action vide « rétablir »');
// plafond pendant un tracé commencé au bas de la pile (S.drawMark = 0) : l'état d'avant le tracé reste au fond
env = sector();
env.run(`S.name = 'Avant'; S.drawMark = 0; pushHistory(); S.name = 'Pendant'; for (let i = 0; i < 320; i++) pushHistory();`);
assert.strictEqual(env.run('S.undo.length'), 300);
assert.strictEqual(env.run('S.drawMark'), 0);
assert.strictEqual(JSON.parse(env.run('S.undo[0]')).name, 'Avant', 'l\'état d\'avant le tracé n\'est jamais oublié');
env.run('squashDraw()');
assert.strictEqual(env.run('S.undo.length'), 1, 'la séance de tracé : une seule étape');
env.run('undo()');
assert.strictEqual(env.run('S.name'), 'Avant');

// photo ajoutée : une étape d'annulation ; annuler une modification antérieure ne la retire jamais en silence
{
const pe = sector(); // propre à ce test : la suite, asynchrone, finit après les autres (qui réaffectent env)
pe.run(`api = async () => ({ mtime: '2', photos: [{ id: 'p2', file: 'p2.jpg', url: '/media/p2.jpg', w: 10, h: 10, references: [], annotations: [] }] });
  loadPhoto = () => {}; renderAll = () => {}; toast = () => {};
  globalThis.FormData = class { append() {} };
  pushHistory(); S.name = 'Renommé';
  S.savedP = structuredClone(payload()); S.savedKey = keyOf(S.savedP); // renommage déjà enregistré`);
(async () => {
  await pe.run(`uploadPhotoFile({ name: 'p2.jpg', type: 'image/jpeg' })`);
  eq(pe.run('S.photos.map(p => p.id)'), ['p2']);
  assert.strictEqual(pe.run('S.undo.length'), 2, 'l\'ajout est une étape');
  pe.run('undo()');
  eq(pe.run('S.photos.map(p => p.id)'), [], 'Ctrl+Z : retire la photo ajoutée');
  assert.strictEqual(pe.run('S.name'), 'Renommé', '… et rien d\'autre');
  pe.run('redo()');
  eq(pe.run('S.photos.map(p => p.id)'), ['p2']);
  console.log('sector_state_test.js (photo) : ok');
})().catch(e => { console.error(e); process.exit(1); });
}

// points : insertion et suppression renumérotent relais et nœuds
env = sector();
env.run(`globalThis.L = { points: [[0, 1], [0, 0.5], [0, 0]], belays: [{ at: 1, type: 'relais' }, { at: 2, type: 'chaine' }], nodes: [] };
  insertPoint(L, 1, [0, 0.8]);`);
eq(env.run('L.belays.map(b => b.at)'), [2, 3]);
env.run('removePoint(L, 2)');
eq(env.run('L.belays'), [{ at: 2, type: 'chaine' }], 'le relais du point retiré part avec lui');
assert.strictEqual(env.run('L.points.length'), 3);

// petites fonctions de l'état
const clampNum = env.get('clampNum'), illIsCol = env.get('illIsCol'), pageBreakList = env.get('pageBreakList');
assert.strictEqual(clampNum('12,5', 0, 100, 1), 12, 'virgule : parseFloat s\'arrête à la virgule');
assert.strictEqual(clampNum('150', 0, 100, 1), 100);
assert.strictEqual(clampNum('0.123', 0, 1, 1), 0.12);
assert.strictEqual(clampNum('abc', 0, 1, 7), 7);
assert.strictEqual(illIsCol(0), true, 'absente : une colonne');
assert.strictEqual(illIsCol(48), true, 'aimant de la colonne');
assert.strictEqual(illIsCol(30), false);
assert.strictEqual(illIsCol(60), false);
eq(pageBreakList('3, 7;7  12'), ['3', '7', '12']);
eq(pageBreakList(''), []);
eq(pageBreakList(null), []);


// Sous-secteurs (sectorParts, miroir de model.Sector.Parts) : une voie tracée sur la photo d'une zone y est ; tracée dans
// deux zones, elle est dans les deux ; sans tracé (ou seulement sur la vue d'ensemble), elle suit la voie d'avant ; le nom
// de la photo part dans ce qui s'écrit, sans espaces autour.
{
  const e = load();
  const ln = ph => ({ photo: ph, points: [[0.1, 0.9], [0.1, 0.1]], belays: [] });
  e.run(`site = 'demo'; slug = 'large'; topo = { sites: [], sectors: [], bands: [], text: {} }; WS = { sites: [] };
    data = { mtime: '1', file: '01-large.yaml', name: 'Large', description: '', illustrations: [], page_breaks: [],
      photos: [{ id: 'tout', references: [] }, { id: 'o', part: 'Ouest', references: [] }, { id: 'e1', part: ' Est ', references: [] }, { id: 'e2', part: 'Est', references: [] }],
      routes: [
        { num: '1', name: 'Un', grade: '', description: '', openers: [], status: '', line: ${JSON.stringify(ln('tout'))}, lines: [], pitches: [] },
        { num: '2', name: 'Deux', grade: '', description: '', openers: [], status: '', line: ${JSON.stringify(ln('o'))}, lines: [], pitches: [] },
        { num: '3', name: 'Trois', grade: '', description: '', openers: [], status: '', line: null, lines: [], pitches: [] },
        { num: '4', name: 'Quatre', grade: '', description: '', openers: [], status: '', line: ${JSON.stringify(ln('e1'))}, lines: [${JSON.stringify(ln('o'))}], pitches: [] },
        { num: '5', name: 'Cinq', grade: '', description: '', openers: [], status: '', line: null, lines: [], pitches: [] },
        { num: '6', name: 'Six', grade: '', description: '', openers: [], status: '', line: ${JSON.stringify(ln('e2'))}, lines: [], pitches: [] } ] };
    initState();
    Object.setPrototypeOf(el, __fake('el'));`);
  const parts = e.run(`sectorParts().map(p => ({ name: p.name, photos: p.photos, nums: S.routes.filter(r => p.routes.has(r.id)).map(r => r.num) }))`);
  eq(parts, [{ name: 'Ouest', photos: ['o'], nums: ['1', '2', '3', '4'] }, { name: 'Est', photos: ['e1', 'e2'], nums: ['4', '5', '6'] }]);
  eq(e.get('payload')().photos.map(p => p.part), ['', 'Ouest', 'Est', 'Est']);
  e.run(`for (const p of S.photos) p.part = '';`);
  eq(e.run('sectorParts()'), [], 'aucune photo nommée : pas de sous-secteur');
}

// Tracés déduits (derivedLine) : une voie tracée sur un zoom (photo.zoom) apparaît sur sa vue d'ensemble,
// recalée dans le cadre ; un tracé à la main sur la vue d'ensemble l'emporte ; ailleurs, rien
{
  const e = load();
  e.run(`site = 'demo'; slug = 'mur'; topo = { sites: [], sectors: [], bands: [], text: {} }; WS = { sites: [] };
    data = { mtime: '1', file: '01-mur.yaml', name: 'Mur', description: '', illustrations: [], page_breaks: [], photos: [
        { id: 'g', file: 'g.jpg', part: '' }, { id: 'z', file: 'z.jpg', part: 'Droite', zoom: { of: 'g', rect: [0.5, 0, 0.5, 1] } } ], routes: [
        { num: '1', name: 'Un', grade: '', description: '', openers: [], status: '', line: { photo: 'z', points: [[0, 1], [0.5, 0.2]], belays: [] }, lines: [], pitches: [] },
        { num: '2', name: 'Deux', grade: '', description: '', openers: [], status: '', line: { photo: 'z', points: [[0.2, 1], [0.4, 0]], belays: [] }, lines: [{ photo: 'g', points: [[0.1, 1], [0.1, 0]], belays: [] }], pitches: [] } ] };
    initState();
    Object.setPrototypeOf(el, __fake('el'));`);
  e.run(`S.photoId = 'g';`);
  eq(e.run(`derivedLine(S.routes[0])`), { zoom: 'z', points: [[0.5, 1], [0.75, 0.2]] });
  eq(e.run(`derivedLine(S.routes[1])`), null, 'tracé à la main sur la vue d\'ensemble');
  // pied de la vue d'ensemble : ses zones, et des numéros qui ne se chevauchent pas ni ne sortent de la photo
  eq(e.run(`overviewZones().map(z => [z.name, z.x0, z.x1, z.routes.size])`), [['Droite', 0.5, 1, 2]]);
  eq(e.run(`spreadRow([{ x: 10, w: 20 }, { x: 12, w: 20 }, { x: 80, w: 20 }, { x: 99, w: 20 }], 0, 100)`), [10, 30, 70, 90]);
  eq(e.run(`[[30, 900], [30, 390], [45, 390], [68, 900]].map(([n, w]) => overviewLines(Array(n).fill('12'), w).lines)`), [1, 0, 0, 0], 'trop de voies pour la largeur : les zones seules');
  e.run(`S.photoId = 'z';`);
  eq(e.run(`overviewZones()`), [], 'sur une zone : pas de pied de vue d\'ensemble');
  eq(e.run(`derivedLine(S.routes[0])`), null, 'sur le zoom lui-même : le tracé, pas de déduction');
  eq(e.get('payload')().photos.map(p => p.part), ['', 'Droite']);
}

// Filtre « Voies choisies » et entrée « Voie choisie… » du menu ⋯ : visibleRoutes, chooseRoute, unchooseRoute
{
  const e = sector();
  e.run(`S.routes[0].choice = { draws: 2, why: '', crux: '', tips: '', frame: null }; S.routes[1].choice = { draws: 0 };`);
  eq(e.run(`visibleRoutes().map(r => r.num)`), ['1', '2'], 'sans filtre : toutes');
  e.run(`S.chosen = true`);
  eq(e.run(`visibleRoutes().map(r => r.num)`), ['1'], 'filtre : la seule voie à dégaine');
  e.run(`S.filter = 'deux'`);
  eq(e.run(`visibleRoutes().length`), 0, 'filtre texte combiné : aucune');
  e.run(`S.filter = ''; S.chosen = false`);
  e.run(`S.routes[0].choice = null; S.routes[1].choice = null; S.sel = S.routes[1].id; S.untraced = false`);
  // la fiche d'une voie choisie ne se rend pas dans ce faux DOM (attente sans fin, déjà sur main) :
  // le parcours Chromium (pages_chromium.mjs) la couvre
  e.run(`renderForm = () => {}`);
  const n = e.run(`S.undo.length`);
  e.run(`chooseRoute(S.routes[1])`);
  eq(e.run(`S.routes[1].choice`), { draws: 1, why: '', crux: '', tips: '', frame: null }, 'Voie choisie… : une dégaine');
  assert.strictEqual(e.run(`S.undo.length`), n + 1, 'une étape d\'annulation');
  eq(e.run(`routeMenuItems().some(it => it.label === 'Retirer des voies choisies')`), true, 'choisie : l\'entrée devient « Retirer »');
  e.run(`unchooseRoute(S.routes[1])`);
  assert.strictEqual(e.run(`S.routes[1].choice`), null);
  eq(e.run(`routeMenuItems().some(it => it.label === 'Voie choisie…')`), true);
  e.run(`undo()`);
  assert.strictEqual(e.run(`S.routes[1].choice.draws`), 1, 'Annuler rend la voie choisie');
}

console.log('sector_state_test.js : ok');
