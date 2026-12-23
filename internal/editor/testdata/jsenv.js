'use strict';
// Chargeur des scripts de l'éditeur pour les tests sous node : chaque fichier de web/ (scripts de page, sans module)
// s'exécute dans un bac à sable (vm) qui imite le navigateur juste assez pour que le chargement passe. Les fonctions
// et constantes de premier niveau se lisent ensuite par leur nom : env.get('slugOf')('Mon topo'), y compris les
// const et let (même portée globale que dans la page). Le DOM est un faux : tout objet, toute fonction, tout appel
// renvoie un autre faux ; on n'y teste que la logique, jamais l'affichage (voir les parcours *_chromium.mjs).
const fs = require('fs');
const path = require('path');
const vm = require('vm');

// faux objet du navigateur : se lit, s'appelle, se construit, se parcourt, vaut '' en texte et 0 en nombre
function fake(name) {
  const fn = function () { return fake(name + '()'); };
  return new Proxy(fn, {
    get(t, k) {
      if (k === Symbol.toPrimitive) return hint => (hint === 'number' ? 0 : '');
      if (k === Symbol.iterator) return function* () { /* vide */ };
      if (k === 'then') return undefined; // pas une promesse
      if (k === 'length') return 0;
      if (k in t && k !== 'name') return t[k];
      if (!(k in store(t))) store(t)[k] = fake(name + '.' + String(k));
      return store(t)[k];
    },
    set(t, k, v) { store(t)[k] = v; return true; },
    apply() { return fake(name + '()'); },
    construct() { return fake('new ' + name); },
  });
}
const stores = new WeakMap();
function store(t) { if (!stores.has(t)) stores.set(t, {}); return stores.get(t); }

// stockage local en mémoire (localStorage, sessionStorage)
function memStorage() {
  const m = new Map();
  return { getItem: k => (m.has(k) ? m.get(k) : null), setItem: (k, v) => m.set(k, String(v)), removeItem: k => m.delete(k), clear: () => m.clear() };
}

// Les scripts de edit.html, dans l'ordre de la page.
function pageScripts() {
  const html = fs.readFileSync(path.join(__dirname, '..', 'web', 'edit.html'), 'utf8');
  return [...html.matchAll(/\/_edit\/([a-z0-9-]+\.js)/g)].map(m => m[1]);
}

// load(files, over) : bac à sable avec ces scripts chargés (par défaut, tous ceux de la page, dans son ordre) ;
// over remplace des objets du navigateur (ex. { navigator: { deviceMemory: 4 }, devicePixelRatio: 2 }).
function load(files, over) {
  const sandbox = {
    console, setTimeout: () => 0, clearTimeout: () => {}, setInterval: () => 0, clearInterval: () => {},
    requestAnimationFrame: () => 0, cancelAnimationFrame: () => {}, queueMicrotask: () => {},
    URL, URLSearchParams, TextEncoder, TextDecoder, Intl, structuredClone,
    localStorage: memStorage(), sessionStorage: memStorage(),
    location: { href: 'http://127.0.0.1/edit', origin: 'http://127.0.0.1', pathname: '/edit', search: '', hash: '', host: '127.0.0.1', protocol: 'http:', reload() {}, assign() {}, replace() {} },
    navigator: { userAgent: 'node', language: 'fr', clipboard: { writeText: async () => {} }, maxTouchPoints: 0 },
    document: fake('document'), history: fake('history'), matchMedia: () => ({ matches: false, addEventListener() {}, addListener() {} }),
    fetch: async () => { throw new Error('réseau indisponible dans les tests'); },
    EventSource: fake('EventSource'), WebSocket: fake('WebSocket'), ResizeObserver: fake('ResizeObserver'), IntersectionObserver: fake('IntersectionObserver'),
    MutationObserver: fake('MutationObserver'), CustomEvent: fake('CustomEvent'), Event: fake('Event'), Image: fake('Image'),
    getComputedStyle: () => fake('style'), getSelection: () => fake('selection'), innerWidth: 1400, innerHeight: 900, devicePixelRatio: 1,
    addEventListener() {}, removeEventListener() {}, dispatchEvent() {}, alert() {}, confirm: () => true, open() {},
    // pour les tests : un faux objet du navigateur (ex. remplacer les éléments d'une page non construite)
    __fake: fake,
  };
  Object.assign(sandbox, over || {});
  sandbox.window = sandbox; sandbox.self = sandbox; sandbox.globalThis = sandbox;
  const ctx = vm.createContext(sandbox);
  const list = files || pageScripts();
  if (!list.includes('i18n.js')) list.unshift('i18n.js'); // tr() et trn(), sans catalogue : le français
  for (const f of list) {
    const src = fs.readFileSync(path.join(__dirname, '..', 'web', f), 'utf8');
    vm.runInContext(src, ctx, { filename: f });
  }
  return {
    ctx,
    // valeur d'un nom de premier niveau (fonction, const, let, var)
    get: name => vm.runInContext(name, ctx),
    // exécute du code dans la page (ex. préparer l'état S)
    run: code => vm.runInContext(code, ctx),
  };
}

module.exports = { load, fake, pageScripts };
