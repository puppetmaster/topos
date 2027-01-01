// Recherche du site publié dans Chromium headless (protocole CDP, sans dépendance).
// Lancé par TestRouteIndexChromium (index_chromium_test.go) ; à la main :
//   BASE=http://127.0.0.1:8000/ CHROMIUM=chromium WORK=<dossier vide> node index_chromium.mjs
// Champ de l'en-tête → index des voies ; mots-clés de la description ; fourchette de cotation ; grandes voies,
// avertissements, projets ; état dans l'adresse ; « Effacer les filtres » ; téléphone : la loupe seule.
import fs from 'node:fs';
import path from 'node:path';
import { spawn } from 'node:child_process';

const { BASE, CHROMIUM = 'chromium', WORK } = process.env;
if (!BASE || !WORK) { console.error('BASE et WORK sont obligatoires'); process.exit(2); }
const sleep = ms => new Promise(r => setTimeout(r, ms));
let failed = 0;
const ok = (name, cond, extra = '') => { console.log((cond ? 'OK    ' : 'ECHEC ') + name + (extra !== '' ? ' : ' + extra : '')); if (!cond) failed++; };

const profile = path.join(WORK, 'profile');
fs.mkdirSync(profile, { recursive: true });
// CI : AppArmor interdit le bac à sable de Chromium ; seules les pages du site local du test s'ouvrent.
const flags = ['--headless', '--remote-debugging-port=0', '--user-data-dir=' + profile, '--no-first-run', '--disable-gpu'];
if (process.env.CI) flags.push('--no-sandbox');
const chr = spawn(CHROMIUM, [...flags, 'about:blank'], { stdio: ['ignore', 'ignore', 'pipe'] });
let chrErr = '';
chr.stderr.on('data', d => { if (chrErr.length < 4000) chrErr += d; });
const portFile = path.join(profile, 'DevToolsActivePort');
let port = 0;
for (let i = 0; i < 300 && !port; i++) { try { port = +fs.readFileSync(portFile, 'utf8').split('\n')[0]; } catch (e) { await sleep(200); } }
if (!port) { chr.kill(); console.error('Chromium injoignable\n' + chrErr); process.exit(2); }

async function openTab(width, height, mobile = false) {
  const tab = await (await fetch(`http://127.0.0.1:${port}/json/new?about:blank`, { method: 'PUT' })).json();
  const ws = new WebSocket(tab.webSocketDebuggerUrl);
  await new Promise(r => { ws.onopen = r; });
  let id = 0;
  const pend = new Map();
  const errs = [];
  ws.onmessage = m => {
    const d = JSON.parse(m.data);
    if (d.id && pend.has(d.id)) { pend.get(d.id)(d); pend.delete(d.id); }
    else if (d.method === 'Runtime.consoleAPICalled' && d.params.type === 'error') errs.push('console.error ' + d.params.args.map(a => a.value ?? a.description).join(' '));
    else if (d.method === 'Runtime.exceptionThrown') errs.push('exception ' + (d.params.exceptionDetails.exception?.description || d.params.exceptionDetails.text));
  };
  const send = (method, params = {}) => new Promise((res, rej) => { const i = ++id; pend.set(i, d => d.error ? rej(new Error(method + ' ' + JSON.stringify(d.error))) : res(d.result)); ws.send(JSON.stringify({ id: i, method, params })); });
  const ev = async expr => { const r = await send('Runtime.evaluate', { expression: expr, awaitPromise: true, returnByValue: true }); if (r.exceptionDetails) throw new Error(JSON.stringify(r.exceptionDetails.exception?.description || r.exceptionDetails)); return r.result.value; };
  const waitFor = async (expr, ms = 15000) => { const t = Date.now(); while (Date.now() - t < ms) { try { if (await ev(expr)) return true; } catch (e) { /* navigation */ } await sleep(100); } throw new Error('délai dépassé : ' + expr); };
  await send('Page.enable'); await send('Runtime.enable');
  await send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile });
  const goto = async url => { await send('Page.navigate', { url }); await sleep(200); await waitFor(`document.readyState === 'complete'`); };
  return { ev, send, waitFor, goto, errs, close: async () => { try { await fetch(`http://127.0.0.1:${port}/json/close/${tab.id}`); } catch (e) { /* ignoré */ } } };
}

// noms des voies visibles, dans l'ordre de la liste
const VIS = `[...document.querySelectorAll('.row:not(.is-off)')].map(r => r.dataset.name).join(',')`;
const COUNT = `document.querySelector('[data-count]').textContent`;
const set = (sel, v) => `(() => { const e = document.querySelector('${sel}'); e.value = ${JSON.stringify(v)}; e.dispatchEvent(new Event(e.tagName === 'SELECT' ? 'change' : 'input')); })()`;
const pick = (sel, label) => `(() => { const e = document.querySelector('${sel}'); e.value = [...e.options].find(o => o.textContent === ${JSON.stringify(label)}).value; e.dispatchEvent(new Event('change')); })()`;
const check = sel => `(() => { const e = document.querySelector('${sel}'); e.checked = true; e.dispatchEvent(new Event('change')); })()`;
const reset = `document.querySelector('[data-reset]').click()`;

let P;
try {
  P = await openTab(1280, 900);
  // en-tête : recherche « grise » (description seulement) → index des voies filtré
  await P.goto(BASE + 'index.html');
  await P.ev(`(() => { const f = document.querySelector('[data-nav-search]'); f.elements.q.value = 'grise'; f.requestSubmit(); })()`);
  await P.waitFor(`location.pathname.endsWith('/voies.html') && !!document.querySelector('[data-list]')`);
  await sleep(200);
  ok('en-tête : l\'index s\'ouvre avec la recherche', await P.ev(`location.search === '?q=grise' && document.querySelector('[data-search]').value === 'grise'`), await P.ev(`location.search`));
  ok('mot-clé de la description trouvé', await P.ev(VIS) === 'Dalle', await P.ev(VIS));
  ok('compteur au singulier', await P.ev(COUNT) === '1 voie', await P.ev(COUNT));
  await P.ev(set('[data-search]', ''));
  ok('sans filtre : toutes les voies', await P.ev(VIS) === 'Dalle,Pilier,Projet', await P.ev(VIS));
  ok('compteur au pluriel', await P.ev(COUNT) === '3 voies', await P.ev(COUNT));
  // fourchette : 6a à 6a ; la voie non cotée est écartée
  await P.ev(pick('[data-grade-min]', '6a')); await P.ev(pick('[data-grade-max]', '6a'));
  ok('fourchette de cotation', await P.ev(VIS) === 'Pilier', await P.ev(VIS));
  ok('fourchette écrite dans l\'adresse', await P.ev(`location.search`) === '?gmin=6a&gmax=6a', await P.ev(`location.search`));
  await P.ev(reset);
  await P.ev(check('[data-only-multi]'));
  ok('grandes voies seulement', await P.ev(VIS) === 'Pilier', await P.ev(VIS));
  await P.ev(reset); await P.ev(check('[data-only-warn]'));
  ok('avec un avertissement', await P.ev(VIS) === 'Projet', await P.ev(VIS));
  await P.ev(reset); await P.ev(check('[data-hide-closed]'));
  ok('projets et voies fermées masqués', await P.ev(VIS) === 'Dalle,Pilier', await P.ev(VIS));
  await P.ev(reset);
  ok('« Effacer les filtres » : tout revient, adresse nue', await P.ev(VIS) === 'Dalle,Pilier,Projet' && await P.ev(`location.search`) === '' &&
    await P.ev(`!document.querySelector('[data-hide-closed]').checked && document.querySelector('[data-grade-min]').value === ''`));
  // carnet personnel : fenêtre d'une voie, gardé après rechargement, bilan et filtre de l'index, copie dans un fichier
  const SECTOR = BASE + 'secteurs/a.html';
  const logBox = name => `[...document.querySelectorAll('.route')].find(l => l.querySelector('.route-name').textContent === '${name}').querySelector('.route-log')`;
  const tick = name => `${logBox(name)}.querySelector('input').click()`;
  const logRoute = (name, s, n) => `(() => { ${logBox(name)}.querySelector('button').click(); const f = document.querySelector('[data-log-dialog] form'); f.querySelector('[name=s][value="${s}"]').click(); f.elements.d.value = '2026-06-01'; f.elements.n.value = ${JSON.stringify(n)}; f.requestSubmit(); })()`;
  await P.goto(BASE + 'voies.html');
  ok('carnet vide : ni filtre ni copie', await P.ev(`!document.querySelector('[data-logbook]').hidden && document.querySelector('[data-log-filter-box]').hidden && document.querySelector('[data-log-export]').hidden`));
  await P.goto(SECTOR);
  await P.ev(logRoute('Dalle', 'done', 'À vue <b>!</b>')); await P.ev(logRoute('Projet', 'todo', ''));
  ok('carnet : fenêtre fermée, case cochée', await P.ev(`!document.querySelector('[data-log-dialog]').open && ${logBox('Dalle')}.querySelector('input').checked && !${logBox('Projet')}.querySelector('input').checked && location.pathname.endsWith('/a.html')`));
  await P.goto(SECTOR);
  ok('carnet : gardé après rechargement, note en texte brut', await P.ev(`${logBox('Dalle')}.textContent === '01/06/2026' && ${logBox('Projet')}.textContent === 'À faire' && ${logBox('Dalle')}.closest('.route').querySelector('.route-log-note').textContent === 'À vue <b>!</b>'`), await P.ev(`${logBox('Dalle')}.textContent`));
  await P.ev(tick('Pilier'));
  ok('carnet : un clic sur la case suffit, daté du jour', await P.ev(`${logBox('Pilier')}.textContent === new Date().toLocaleDateString('fr') && !document.querySelector('[data-log-dialog]').open`));
  await P.ev(tick('Pilier'));
  ok('carnet : décochée, retirée', await P.ev(`${logBox('Pilier')}.textContent`) === '');
  await P.ev(tick('Dalle'));
  ok('carnet : décocher une voie qui a une note demande', await P.ev(`document.querySelector('[data-log-dialog]').open && document.querySelector('[data-log-dialog] [name=s][value=""]').checked && ${logBox('Dalle')}.querySelector('input').checked`));
  await P.ev(`document.querySelector('[data-log-cancel]').click()`);
  await P.goto(BASE + 'voies.html');
  ok('carnet : bilan', /Faites : 1 · À faire : 1/.test(await P.ev(`document.querySelector('[data-log-sum]').textContent.replace(/\\s/g, ' ')`)), await P.ev(`document.querySelector('[data-log-sum]').textContent`));
  await P.ev(set('[data-log-filter]', 'done'));
  ok('carnet : filtre « Faites »', await P.ev(VIS) === 'Dalle' && await P.ev(`location.search`) === '?log=done', await P.ev(VIS));
  await P.ev(set('[data-log-filter]', 'new'));
  ok('carnet : filtre « Pas encore »', await P.ev(VIS) === 'Pilier', await P.ev(VIS));
  await P.ev(reset);
  // la copie part dans un fichier, puis revient dans un navigateur vidé
  const copy = await P.ev(`(async () => { let b; const o = URL.createObjectURL; URL.createObjectURL = x => { b = x; return o.call(URL, x); }; document.querySelector('[data-log-export]').click(); URL.createObjectURL = o; return b.text(); })()`);
  const load = txt => `(() => { const t = new DataTransfer(); t.items.add(new File([${JSON.stringify(txt)}], 'c.json')); const i = document.querySelector('[data-log-file]'); i.files = t.files; i.dispatchEvent(new Event('change')); })()`;
  await P.ev(`localStorage.clear()`); await P.goto(BASE + 'voies.html');
  await P.ev(load('{"v":2}')); await sleep(200);
  ok('carnet : autre fichier refusé', await P.ev(`document.querySelector('[data-log-status]').textContent`) === 'Ce fichier n\'est pas un carnet.');
  const o = JSON.parse(copy);
  o.routes['vancienne'] = { s: 'done', d: '2020-05-05', n: '', name: '9 Ancienne', t: 1 };
  o.routes.mauvaise = { s: 'pirate' };
  await P.ev(load(JSON.stringify(o))); await sleep(200);
  ok('carnet : copie reprise', await P.ev(`document.querySelectorAll('.log-mark').length`) === 2, await P.ev(`document.querySelector('[data-log-status]').textContent`));
  ok('carnet : voie disparue du topo gardée', await P.ev(`!document.querySelector('[data-log-lost]').hidden && document.querySelectorAll('[data-log-lost] li').length === 1 && document.querySelector('[data-log-lost] li').textContent.startsWith('9 Ancienne')`));
  await P.goto(SECTOR); await P.ev(logRoute('Dalle', '', ''));
  ok('carnet : voie retirée', await P.ev(`${logBox('Dalle')}.textContent`) === '');
  await P.ev(`localStorage.clear()`);
  // lien partagé : l'état revient de l'adresse
  await P.goto(BASE + 'voies.html?gmin=5c&gv=1&open=1');
  await sleep(200);
  ok('lien partagé : filtres rétablis', await P.ev(VIS) === 'Pilier' &&
    await P.ev(`document.querySelector('[data-grade-min]').selectedOptions[0].textContent === '5c' && document.querySelector('[data-only-multi]').checked && document.querySelector('[data-hide-closed]').checked`), await P.ev(VIS));
  // version « 1955 » proposée en plus : photo d'abord, dessin d'un clic, choix gardé d'une page à l'autre
  const DRAWN = BASE + '1955/secteurs/b.html';
  const views = `[...document.querySelectorAll('.photo-wrap')].map(w => (w.classList.contains('drawn') ? 'dessin' : 'photo') + (w.hidden ? ' caché' : '')).join(',')`;
  await P.goto(DRAWN);
  ok('1955 : la photo d\'abord, bouton montré', await P.ev(views) === 'photo,dessin caché,photo' && await P.ev(`!document.querySelector('[data-photo-switch]').hidden`), await P.ev(views));
  await P.ev(`document.querySelector('[data-view=drawing]').click()`);
  ok('1955 : le dessin à la place de sa photo, la photo sans dessin reste', await P.ev(views) === 'photo caché,dessin,photo', await P.ev(views));
  ok('1955 : tracé noir en tirets, numéro à l\'encre noire', await P.ev(`getComputedStyle(document.querySelector('.drawn .line .stroke')).stroke === 'rgb(17, 17, 17)' && getComputedStyle(document.querySelector('.drawn .line .stroke')).strokeDasharray !== 'none' && getComputedStyle(document.querySelector('.drawn .badge')).borderColor === 'rgb(17, 17, 17)'`));
  await P.goto(DRAWN);
  ok('1955 : choix gardé', await P.ev(views) === 'photo caché,dessin,photo' && await P.ev(`document.querySelector('[data-view=drawing]').getAttribute('aria-pressed')`) === 'true', await P.ev(views));
  await P.ev(`document.querySelector('[data-view=photo]').click()`);
  // image à partager : la carte d'une voie, puis celle de toute la photo ; politique de sécurité du site respectée
  const share = async sel => {
    await P.ev(`document.querySelector('${sel}').click()`);
    await P.waitFor(`!!document.querySelector('.share-dialog[open] .share-view canvas')`);
    const c = await P.ev(`(() => { const c = document.querySelector('.share-view canvas'), x = c.getContext('2d'); return { w: c.width, h: c.height, label: c.getAttribute('aria-label'), foot: [...x.getImageData(4, c.height - 4, 1, 1).data].join(), save: [...document.querySelectorAll('.share-dialog .button:not([hidden])')].length }; })()`);
    await P.ev(`document.querySelector('.share-dialog').close()`);
    return c;
  };
  const one = await share('.route-share'), all = await share('.photo-share');
  const paper = await P.ev(`getComputedStyle(document.body).backgroundColor.match(/\\d+/g).join() + ',255'`);
  ok('partage : la carte d\'une voie', one.w === 1080 && one.h > 700 && one.h <= 1350 && one.foot === paper && one.save >= 2, JSON.stringify(one));
  ok('partage : la carte de la photo', all.w === 1080 && all.h > 700 && all.h <= 1350 && all.label !== one.label, JSON.stringify(all));
  await P.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-color-scheme', value: 'dark' }] });
  const night = await share('.route-share');
  ok('partage : fiche sur papier clair, même en mode sombre', night.foot === paper && await P.ev(`getComputedStyle(document.body).backgroundColor.match(/\\d+/g).join() + ',255' !== '${paper}' && !document.documentElement.getAttribute('style')`), JSON.stringify([night, paper]));
  await P.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-color-scheme', value: 'light' }] });
  await P.waitFor(`!document.querySelector('.share-view canvas')`); // « close » arrive après coup
  ok('partage : la fenêtre fermée ne garde pas l\'image', true);
  ok('1955 : retour à la photo', await P.ev(views) === 'photo,dessin caché,photo', await P.ev(views));
  // vue d'ensemble : chaque sous-secteur nommé sous ses numéros, puis en tête de sa part de la liste
  await P.goto(BASE + 'zones/secteurs/x.html');
  await P.ev(`(() => { const x = CanvasRenderingContext2D.prototype, f = x.fillText; window.drawnText = []; x.fillText = function (s) { window.drawnText.push(s); return f.apply(this, arguments); }; })()`);
  const over = await share('.sector-overview .photo-share'), said = await P.ev(`window.drawnText.filter(s => s === 'Gauche' || s === 'Droite').join()`);
  ok('partage : vue d\'ensemble et ses sous-secteurs', over.w === 1080 && over.foot === paper && said === 'Gauche,Droite,Gauche,Droite', JSON.stringify([over, said]));
  ok('partage : un nom de voie très long reste entier, sur une ligne', await P.ev(`window.drawnText.includes('Un nom de voie bien trop long pour tenir sur une seule ligne de la liste')`), await P.ev(`window.drawnText.join(' | ')`));
  // numéros sous la falaise : chacun une seule fois, et pastilles gardées pour la vue agrandie
  await P.goto(BASE + 'secteurs/a.html');
  await P.goto(BASE + 'zones/secteurs/x.html');
  await P.waitFor(`!!document.querySelector('.part .photo-wrap.rowed + .num-foot')`);
  const nums = await P.ev(`(() => { const f = document.querySelector('.part figure'); return { once: [...f.querySelectorAll('.num-row, .num-own')].map(n => n.textContent).sort().join(), badge: getComputedStyle(f.querySelector('.badge')).display, zones: [...document.querySelectorAll('.sector-overview .num-zone b')].map(n => n.textContent).join() }; })()`);
  ok('photos : numéros en rangée, sous-secteurs nommés', nums.once === '1,2' && nums.badge === 'none' && nums.zones === 'Gauche,Droite', JSON.stringify(nums));
  await P.ev(`document.querySelector('.part .num-row').click()`);
  ok('photos : toucher un numéro met la voie en évidence', await P.ev(`document.querySelector('.part .photo-wrap').classList.contains('has-active') && !!document.querySelector('.part .line.is-active')`));
  await P.ev(`document.querySelector('.part [data-zoom]').click()`);
  ok('photos : pastilles dans la vue agrandie', await P.ev(`getComputedStyle(document.querySelector('.zoom-copy .badge')).display !== 'none' && !document.querySelector('.zoom-copy .num-own')`));
  await P.ev(`history.back()`);
  await P.waitFor(`!document.querySelector('.zoomer')`);
  // ouverte par l'éditeur : l'ancre montre aussitôt l'image demandée ; dans l'application Android, elle lui est remise
  await P.goto(BASE + 'secteurs/a.html');
  await P.goto(BASE + 'zones/secteurs/x.html#partager=voie:3');
  await P.waitFor(`!!document.querySelector('.share-dialog[open] .share-view canvas')`);
  ok('partage : image ouverte par l\'éditeur', await P.ev(`document.querySelector('.share-view canvas').getAttribute('aria-label').startsWith('Trois, 6a')`));
  await P.ev(`document.querySelector('.share-dialog').close()`);
  await P.waitFor(`location.pathname === '/secteurs/a.html'`);
  ok('ordinateur : aucune erreur console', P.errs.length === 0, JSON.stringify(P.errs));
  await P.close();

  // téléphone : la loupe seule dans l'en-tête ; elle ouvre l'index, curseur dans la recherche
  P = await openTab(375, 812, true);
  await P.goto(BASE + 'secteurs/a.html');
  const head = await P.ev(`(() => { const f = document.querySelector('[data-nav-search]'); return { input: getComputedStyle(f.elements.q).display, button: getComputedStyle(f.querySelector('button')).display, overflow: document.documentElement.scrollWidth - innerWidth }; })()`);
  ok('téléphone : loupe seule, sans débordement', head.input === 'none' && head.button !== 'none' && head.overflow <= 1, JSON.stringify(head));
  await P.ev(`document.querySelector('[data-nav-search] button').click()`);
  await P.waitFor(`location.pathname.endsWith('/voies.html') && !!document.querySelector('[data-list]')`);
  await sleep(200);
  ok('téléphone : l\'index s\'ouvre, curseur dans la recherche', await P.ev(`document.activeElement === document.querySelector('[data-search]')`));
  ok('téléphone : aucune erreur console', P.errs.length === 0, JSON.stringify(P.errs));
} catch (e) {
  ok('exécution', false, e.stack || String(e));
} finally {
  if (P) await P.close();
  const gone = new Promise(r => chr.once('exit', r));
  chr.kill();
  await Promise.race([gone, sleep(5000)]);
  await sleep(500);
}
process.exit(failed ? 1 : 0);
