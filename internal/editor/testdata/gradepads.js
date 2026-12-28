'use strict';
// Toutes les cotations que peut composer le pavé tactile de l'éditeur, par système (JSON), pour TestGradePads : chaque
// touche est essayée depuis chaque valeur atteinte. « 6a/ » attend sa suite : jamais enregistrée, donc non rendue.
const fs = require('fs');
const path = require('path');
const src = fs.readFileSync(path.join(__dirname, '../web/sector-list.js'), 'utf8');
const code = src.slice(src.indexOf('const GRADE_PADS = {'), src.indexOf('function gradePad(inp)'));
const { GRADE_PADS, gradeKey } = new Function(code + '\nreturn { GRADE_PADS, gradeKey };')();
const out = {};
for (const [name, p] of Object.entries(GRADE_PADS)) {
  const seen = new Set(['']), todo = [''];
  while (todo.length) {
    const v = todo.pop();
    for (const k of p.rows.join(' ').split(' ')) {
      const n = gradeKey(p, v, k);
      if (n !== null && !seen.has(n)) { seen.add(n); todo.push(n); }
    }
  }
  out[name] = [...seen].filter(v => v && !v.endsWith('/'));
}
process.stdout.write(JSON.stringify(out));
