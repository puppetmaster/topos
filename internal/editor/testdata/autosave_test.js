'use strict';
// Tests de web/autosave.js (Autosave.create : quand écrire, conflits, refus, serveur injoignable, départ) dans le
// bac à sable de jsenv.js : lancés par editorjs_test.go ou `node testdata/autosave_test.js`.
const assert = require('assert');
const { load } = require('./jsenv.js');

const env = load(['common.js', 'autosave.js']);
const Autosave = env.get('Autosave');

// une page factice : son état (key), ce qui est enregistré (saved), les envois reçus
function page(o = {}) {
  const pg = { key: 'v1', problems: [], saved: 'v1', sent: [], fail: null, states: [], conflicts: 0 };
  pg.as = Autosave.create({
    snapshot: () => ({ key: pg.key, problems: pg.problems }),
    saved: () => pg.saved,
    send: async snap => {
      pg.sent.push(snap.key);
      if (pg.fail) { const e = new Error(pg.fail.msg || 'erreur'); e.status = pg.fail.status; throw e; }
      pg.saved = snap.key;
    },
    onState: i => pg.states.push(i.state),
    onConflict: () => pg.conflicts++,
    readOnly: o.readOnly,
  });
  return pg;
}

(async () => {
  // rien de changé : rien n'est envoyé, tout est enregistré
  let pg = page();
  assert.strictEqual(await pg.as.flush(), true);
  assert.deepStrictEqual(pg.sent, []);
  assert.strictEqual(pg.as.hasUnsaved(), false);

  // une modification : touch() la signale (en attente), flush() l'envoie une fois
  pg.key = 'v2';
  assert.strictEqual(pg.as.touch().state, 'pending');
  assert.strictEqual(pg.as.hasUnsaved(), true);
  assert.strictEqual(await pg.as.flush(), true);
  assert.deepStrictEqual(pg.sent, ['v2']);
  assert.strictEqual(pg.as.state.state, 'ok');
  assert.strictEqual(await pg.as.flush(), true);
  assert.deepStrictEqual(pg.sent, ['v2'], 'déjà enregistré : pas de second envoi');

  // une partie impossible à enregistrer : l'état est « bloqué », avec la raison ; flush() n'est pas « tout enregistré »
  pg.problems = ['le tracé de la voie 3 n\'a qu\'un point'];
  assert.strictEqual(pg.as.touch().state, 'blocked');
  assert.strictEqual(pg.as.reason(), 'le tracé de la voie 3 n\'a qu\'un point');
  assert.strictEqual(await pg.as.flush(), false);
  assert.strictEqual(pg.as.leaving(), true, 'au départ : du non enregistrable à signaler');
  pg.problems = [];

  // conflit (409) : plus aucun envoi jusqu'au choix de l'utilisateur, signalé une fois
  pg = page(); pg.key = 'v2'; pg.fail = { status: 409, msg: 'modifié ailleurs' };
  assert.strictEqual(await pg.as.flush(), false);
  assert.strictEqual(pg.as.inConflict(), true);
  assert.strictEqual(pg.conflicts, 1);
  pg.key = 'v3';
  await pg.as.flush();
  assert.deepStrictEqual(pg.sent, ['v2'], 'en conflit : rien ne part');
  assert.strictEqual(pg.as.state.state, 'conflict');
  // « Garder ma version » : l'enregistrement reprend
  pg.fail = null; pg.as.clearConflict();
  assert.strictEqual(await pg.as.flush(), true);
  assert.deepStrictEqual(pg.sent, ['v2', 'v3']);

  // refus du serveur (400) : la même version n'est pas renvoyée en boucle ; une nouvelle version, si
  pg = page(); pg.key = 'v2'; pg.fail = { status: 400, msg: 'cotation inconnue' };
  assert.strictEqual(await pg.as.flush(), false);
  assert.strictEqual(pg.as.reason(), 'cotation inconnue');
  await pg.as.flush(); await pg.as.flush();
  assert.deepStrictEqual(pg.sent, ['v2'], 'version refusée envoyée une seule fois');
  pg.fail = null; pg.key = 'v3';
  assert.strictEqual(await pg.as.flush(), true);
  assert.deepStrictEqual(pg.sent, ['v2', 'v3']);

  // serveur injoignable (500, réseau) : « hors ligne », rien n'est perdu ; flush() réessaie tout de suite
  pg = page(); pg.key = 'v2'; pg.fail = { status: 503 };
  assert.strictEqual(await pg.as.flush(), false);
  assert.strictEqual(pg.as.state.state, 'offline');
  assert.match(pg.as.state.text, /serveur injoignable/);
  assert.strictEqual(pg.as.hasUnsaved(), true);
  pg.fail = null;
  assert.strictEqual(await pg.as.flush(), true);
  assert.deepStrictEqual(pg.sent, ['v2', 'v2']);

  // pause / reprise : rien ne part pendant la pause
  pg = page(); pg.key = 'v2'; pg.as.pause();
  await pg.as.flush();
  assert.deepStrictEqual(pg.sent, []);
  pg.as.resume();
  await pg.as.flush();
  assert.deepStrictEqual(pg.sent, ['v2']);

  // lecture seule : jamais d'envoi, toujours « enregistré »
  pg = page({ readOnly: () => true }); pg.key = 'v2';
  assert.strictEqual(await pg.as.flush(), true);
  assert.deepStrictEqual(pg.sent, []);
  assert.strictEqual(pg.as.hasUnsaved(), false);
  assert.strictEqual(pg.as.touch().state, 'ro');

  // drop : plus aucun avertissement au départ
  pg = page(); pg.key = 'v2'; pg.problems = ['x']; pg.as.drop();
  assert.strictEqual(pg.as.leaving(), false);

  // différences lisibles pour « Garder ma version »
  const d = Autosave.diffFields({ name: 'Mur', grade: '6a', long: 'x'.repeat(80) }, { name: 'Mur', grade: '6b', long: '' },
    { name: 'Nom', grade: 'Cotation', long: 'Description' });
  assert.deepStrictEqual(d.length, 2);
  assert.strictEqual(d[0], 'Cotation : sur le disque « 6a », chez vous « 6b »');
  assert.match(d[1], /^Description : sur le disque « x{57}… », chez vous « \(vide\) »$/);

  console.log('autosave_test.js : ok');
})().catch(e => { console.error(e); process.exit(1); });
