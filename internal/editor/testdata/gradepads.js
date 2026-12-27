'use strict';
// Toutes les cotations que peut composer le pavé tactile de l'éditeur, par système (JSON), pour TestGradePads.
const fs = require('fs');
const path = require('path');
const src = fs.readFileSync(path.join(__dirname, '../web/sector-list.js'), 'utf8');
const pads = new Function(/const GRADE_PADS = \{[\s\S]*?\n\};/.exec(src)[0] + '\nreturn GRADE_PADS;')();
const out = {};
for (const [name, p] of Object.entries(pads)) {
  out[name] = [];
  for (const b of p.bases) {
    for (const l of ['', ...(!p.abc || p.abc(b) ? p.letters : [])]) {
      for (const m of ['', ...p.mods]) if (!(p.one && l && m)) out[name].push(p.fmt(b, l, m));
    }
  }
}
process.stdout.write(JSON.stringify(out));
