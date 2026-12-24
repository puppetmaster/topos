'use strict';
// Tests de web/choice-zoom.js (fonctions pures) : lancés par choice_zoom_node_test.go ou `node testdata/choice_zoom_test.js`.
// Zone de model.Topo.ChoiceZone / ChoiceBox pour un A4 en paysage (valeurs par défaut du thème) ; cas calculés à la main
// d'après choice-zoom du gabarit (themes/default/typst/topo.typ).
const Z = require('../web/choice-zoom.js');
const assert = require('assert');
const near = (a, b, msg) => assert.ok(Math.abs(a - b) < 0.002, `${msg} : ${a} au lieu de ${b}`);
const rect = (r, x, y, w, h, msg) => { near(r.x, x, msg + ' x'); near(r.y, y, msg + ' y'); near(r.w, w, msg + ' w'); near(r.h, h, msg + ' h'); };

const zone = { half: [94.3944, 88], full: [124.206, 183], half_box: [126.66, 100, 12, 12, 0], full_box: [162.15, 210, 12, 12, 15] };

// photo large, cadre moyen : demi-page, la photo est agrandie jusqu'à la hauteur du cadre ; boîte plus étroite que la photo
const wide = [0.3, 0.2, 0.3, 0.5];
assert.strictEqual(Z.isFull(1, 1.5, wide, zone), false);
rect(Z.view(1.5, wide, zone.half_box, false), 0.2258, 0.1318, 0.4797, 0.5682, 'photo large');

// photo en hauteur, cadre haut : réduite, elle ne couvre que 65 % de la boîte : la fiche passe seule en pleine page
const tall = [0.3, 0.1, 0.4, 0.8];
near(Z.fill(0.75, tall, zone.half, zone.half_box[0]), 0.651, 'part couverte');
assert.strictEqual(Z.isFull(1, 0.75, tall, zone), true);
assert.strictEqual(Z.isFull(3, 1.5, wide, zone), true);
rect(Z.view(0.75, tall, zone.half_box, false), 0, 0, 1, 0.9091, 'photo en hauteur, demi-page');
const p = Z.printed(1, 0.75, tall, zone);
assert.strictEqual(p.full, true);
rect(p.rect, 0.0551, 0.0476, 0.9449, 0.9178, 'photo en hauteur, pleine page');

// cadres aux proportions de la fiche (ceux que tire l'éditeur) : toujours imprimés en entier, sur la photo
for (const aspect of [0.5, 0.75, 1, 1.5, 2.4]) {
  for (const draws of [1, 3]) {
    const z = draws >= 3 ? zone.full : zone.half, ratio = z[0] / z[1];
    for (const [x, y, h] of [[0.1, 0.1, 0.3], [0.5, 0.05, 0.6], [0.02, 0.4, 0.5], [0.3, 0, 0.9]]) {
      const w = h * ratio / aspect;
      if (x + w > 1) continue;
      const f = [x, y, w, h], q = Z.printed(draws, aspect, f, zone).rect;
      const m = `aspect ${aspect}, cadre ${f}, ${draws} dégaines`;
      assert.ok(q.x <= f[0] + 1e-9 && q.y <= f[1] + 1e-9 && q.x + q.w >= f[0] + f[2] - 1e-9 && q.y + q.h >= f[1] + f[3] - 1e-9, 'cadre hors de la zone : ' + m);
      assert.ok(q.x >= -1e-9 && q.y >= -1e-9 && q.x + q.w <= 1 + 1e-9 && q.y + q.h <= 1 + 1e-9, 'zone hors de la photo : ' + m);
    }
  }
}

// sans zone du serveur : rien à montrer
assert.strictEqual(Z.printed(1, 1.5, wide, null), null);
console.log('choice-zoom : ok');
