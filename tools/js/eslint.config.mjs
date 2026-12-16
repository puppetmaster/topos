// Lint du JavaScript de topo (éditeur, site publié, service worker, tests navigateur).
// Les scripts de l'éditeur partagent une portée globale (chargés dans l'ordre de edit.html) :
// leurs déclarations de premier niveau sont relevées ici et déclarées comme globales.
import fs from 'node:fs';
import path from 'node:path';
import js from '@eslint/js';
import globals from 'globals';

// chemins relatifs à la racine du dépôt : lancé par « task js » depuis la racine (eslint -c tools/js/eslint.config.mjs)
const EDITOR = 'internal/editor/web';
const shared = {};
for (const f of fs.readdirSync(EDITOR).filter(f => f.endsWith('.js'))) {
  const src = fs.readFileSync(path.join(EDITOR, f), 'utf8');
  for (const m of src.matchAll(/^(?:async\s+)?(?:function\*?|const|let|var|class)\s+([A-Za-z_$][\w$]*)/gm)) shared[m[1]] = 'writable';
  // const { a, b } = … / let a, b; au premier niveau
  for (const m of src.matchAll(/^(?:const|let|var)\s+([A-Za-z_$][\w$]*(?:\s*(?:=[^,;]*)?,\s*[A-Za-z_$][\w$]*)+)/gm)) {
    for (const n of m[1].split(',')) { const id = n.trim().split(/\s|=/)[0]; if (id) shared[id] = 'writable'; }
  }
}

const rules = {
  ...js.configs.recommended.rules,
  'no-unused-vars': ['error', { vars: 'local', args: 'none', caughtErrors: 'none' }],
  'no-empty': ['error', { allowEmptyCatch: true }],
  eqeqeq: ['error', 'smart'],
  'no-var': 'error',
  'prefer-const': ['error', { destructuring: 'all' }],
  'no-implied-eval': 'error',
  'no-new-func': 'error',
  'no-eval': 'error',
};

export default [
  { ignores: ['**/node_modules/**', '**/build/**', 'dist/**', 'examples/**', 'misc/**'] },
  {
    files: [`${EDITOR}/*.js`],
    // module : export CommonJS des fonctions pures (pts.js, renum.js, align.js) pour les tests Node
    languageOptions: { ecmaVersion: 2024, sourceType: 'script', globals: { ...globals.browser, ...shared, module: 'readonly' } },
    // affectations d'un fichier à l'autre (portée partagée) : prefer-const et no-unassigned-vars n'ont pas la vue d'ensemble
    rules: { ...rules, 'no-redeclare': ['error', { builtinGlobals: false }], 'prefer-const': 'off', 'no-unassigned-vars': 'off' },
  },
  {
    // site publié : style ES5 (var) volontaire, comme le service worker
    files: ['themes/**/web/assets/*.js'],
    languageOptions: { ecmaVersion: 2024, sourceType: 'script', globals: globals.browser },
    rules: { ...rules, 'no-var': 'off' },
  },
  {
    files: ['internal/render/site/sw.js'],
    // __FILES__ : liste remplacée par « croquis build »
    languageOptions: { ecmaVersion: 2024, sourceType: 'script', globals: { ...globals.serviceworker, __FILES__: 'readonly' } },
    rules: { ...rules, 'no-var': 'off' },
  },
  {
    files: ['**/*.mjs', 'eslint.config.mjs'],
    languageOptions: { ecmaVersion: 2024, sourceType: 'module', globals: globals.node },
    rules,
  },
];
