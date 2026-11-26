// Parcours de l'éditeur dans Chromium headless (protocole CDP, sans dépendance : WebSocket de Node).
// Lancé par TestEditorPagesChromium (pages_chromium_test.go) ; à la main :
//   BASE=http://127.0.0.1:8080 CHROMIUM=chromium TOPO_DIR=<copie de examples/demo> WORK=<dossier vide> node pages_chromium.mjs
// 1. chaque page de l'éditeur se charge sans erreur ni exception dans la console ;
// 2. parcours scripté sur un secteur : sélection, relais, départ commun, point déplacé, longueur ajoutée,
//    annuler / rétablir, enregistrement automatique (le YAML est réécrit).
// Sortie : une ligne OK/ECHEC par vérification, puis (SHOW_YAML=1) le YAML final, pour comparer deux versions du code.
import fs from 'node:fs';
import path from 'node:path';
import { spawn } from 'node:child_process';

const { BASE, CHROMIUM = 'chromium', TOPO_DIR, WORK } = process.env;
if (!BASE || !TOPO_DIR || !WORK) { console.error('BASE, TOPO_DIR et WORK sont obligatoires'); process.exit(2); }
const sleep = ms => new Promise(r => setTimeout(r, ms));
let failed = 0;
const ok = (name, cond, extra = '') => { console.log((cond ? 'OK    ' : 'ECHEC ') + name + (extra !== '' ? ' : ' + extra : '')); if (!cond) failed++; };

// ----- Chromium -----
const profile = path.join(WORK, 'profile');
fs.mkdirSync(profile, { recursive: true });
const chr = spawn(CHROMIUM, ['--headless', '--remote-debugging-port=0', '--user-data-dir=' + profile, '--no-first-run', '--disable-gpu', 'about:blank'], { stdio: 'ignore' });
const portFile = path.join(profile, 'DevToolsActivePort');
let port = 0;
for (let i = 0; i < 100 && !port; i++) { try { port = +fs.readFileSync(portFile, 'utf8').split('\n')[0]; } catch (e) { await sleep(200); } }
if (!port) { chr.kill(); console.error('Chromium injoignable'); process.exit(2); }

async function openTab(width = 1366, height = 768) {
  const tab = await (await fetch(`http://127.0.0.1:${port}/json/new?about:blank`, { method: 'PUT' })).json();
  const ws = new WebSocket(tab.webSocketDebuggerUrl);
  await new Promise(r => { ws.onopen = r; });
  let id = 0;
  const pend = new Map();
  const errs = [];
  ws.onmessage = m => {
    const d = JSON.parse(m.data);
    if (d.id && pend.has(d.id)) { pend.get(d.id)(d); pend.delete(d.id); }
    else if (d.method === 'Runtime.consoleAPICalled' && ['error', 'warning'].includes(d.params.type)) errs.push('console.' + d.params.type + ' ' + d.params.args.map(a => a.value ?? a.description).join(' '));
    else if (d.method === 'Runtime.exceptionThrown') errs.push('exception ' + (d.params.exceptionDetails.exception?.description || d.params.exceptionDetails.text));
    else if (d.method === 'Log.entryAdded' && d.params.entry.level === 'error') errs.push('log.error ' + d.params.entry.text + ' ' + (d.params.entry.url || ''));
    else if (d.method === 'Page.javascriptDialogOpening') send('Page.handleJavaScriptDialog', { accept: true });
  };
  const send = (method, params = {}) => new Promise((res, rej) => { const i = ++id; pend.set(i, d => d.error ? rej(new Error(method + ' ' + JSON.stringify(d.error))) : res(d.result)); ws.send(JSON.stringify({ id: i, method, params })); });
  const ev = async expr => { const r = await send('Runtime.evaluate', { expression: expr, awaitPromise: true, returnByValue: true }); if (r.exceptionDetails) throw new Error(JSON.stringify(r.exceptionDetails.exception?.description || r.exceptionDetails)); return r.result.value; };
  const waitFor = async (expr, ms = 15000) => { const t = Date.now(); let last; while (Date.now() - t < ms) { try { if (await ev(expr)) return true; } catch (e) { last = e; } await sleep(100); } throw new Error('délai dépassé : ' + expr + (last ? ' ' + last.message : '')); };
  await send('Page.enable'); await send('Runtime.enable'); await send('Log.enable');
  await send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile: false });
  const mouse = (type, x, y) => send('Input.dispatchMouseEvent', { type, x, y, button: 'left', buttons: type === 'mouseReleased' ? 0 : 1, clickCount: 1 });
  const center = async sel => { const r = await ev(`(()=>{const e=document.querySelector(${JSON.stringify(sel)}); if(!e) return null; e.scrollIntoView({block:'center'}); const b=e.getBoundingClientRect(); return [b.x+b.width/2,b.y+b.height/2];})()`); if (!r) throw new Error('introuvable : ' + sel); return r; };
  const clickAt = async (x, y) => { await send('Input.dispatchMouseEvent', { type: 'mouseMoved', x, y }); await mouse('mousePressed', x, y); await mouse('mouseReleased', x, y); await sleep(150); };
  const click = async sel => { const [x, y] = await center(sel); await clickAt(x, y); };
  const drag = async (x0, y0, x1, y1, steps = 8) => {
    await send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: x0, y: y0 }); await mouse('mousePressed', x0, y0);
    for (let i = 1; i <= steps; i++) { await send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: x0 + (x1 - x0) * i / steps, y: y0 + (y1 - y0) * i / steps, button: 'left', buttons: 1 }); await sleep(15); }
    await mouse('mouseReleased', x1, y1); await sleep(200);
  };
  const press = async (key, mods = 0, code) => {
    const vk = { Enter: 13, Escape: 27 }[key] || key.toUpperCase().charCodeAt(0);
    const text = key.length === 1 && !(mods & 2) ? key : undefined;
    await send('Input.dispatchKeyEvent', { type: text ? 'keyDown' : 'rawKeyDown', key, code: code || key, modifiers: mods, windowsVirtualKeyCode: vk, text });
    await send('Input.dispatchKeyEvent', { type: 'keyUp', key, code: code || key, modifiers: mods, windowsVirtualKeyCode: vk });
    await sleep(150);
  };
  const goto = async url => { errs.length = 0; await send('Page.navigate', { url }); await sleep(300); };
  return { ev, waitFor, click, clickAt, drag, press, goto, errs, center, close: async () => { try { await fetch(`http://127.0.0.1:${port}/json/close/${tab.id}`); } catch (e) { /* ignoré */ } } };
}

const sector = path.join(TOPO_DIR, 'sites/demo/sectors/01-mur-echauffement.yaml');
let P;
try {
  P = await openTab();
  const ws = await (await fetch(BASE + '/api/workspace')).json();
  const topo = ws.topos[0].slug;

  // ----- 1. chaque page se charge sans erreur -----
  const pages = [
    ['/edit', 'topos'], ['/edit/sites', 'sites'], ['/edit/topo/' + topo, 'topo'], ['/edit/topo/' + topo + '/_infos', 'topo : informations'],
    ['/edit/topo/' + topo + '/_apparence', 'topo : apparence'], ['/edit/site/demo', 'site'], ['/edit/site/demo/_infos', 'site : informations'],
    ['/edit/site/demo/mur-echauffement', 'secteur 1'], ['/edit/site/demo/pilier-vigie', 'secteur 2'],
    ['/edit/_topo', 'ancienne adresse topo'], ['/edit/mur-echauffement', 'ancienne adresse secteur'],
  ];
  for (const [url, label] of pages) {
    await P.goto(BASE + url);
    let shell = true;
    try { await P.waitFor(`!!document.querySelector('#app .shell, #app #stage')`); } catch (e) { shell = false; }
    await sleep(1200);
    const info = shell ? await P.ev(`JSON.stringify({ path: location.pathname, h1: (document.querySelector('h1')||{}).textContent||'', ctl: document.querySelectorAll('#app button, #app a[href], #app input, #app select, #app textarea').length })`) : '';
    ok('page ' + label + ' (' + url + ')', shell && P.errs.length === 0, shell ? info : 'pas de page : ' + JSON.stringify(P.errs));
    if (P.errs.length) console.log('      ' + JSON.stringify(P.errs));
  }
  // pages d'erreur : l'erreur réseau 404 attendue est ignorée, pas les exceptions
  for (const url of ['/edit/site/nope', '/edit/site/demo/inconnu']) {
    await P.goto(BASE + url);
    await P.waitFor(`document.querySelector('#app').children.length>0`); await sleep(500);
    const bad = P.errs.filter(e => !/Failed to load resource|404/.test(e));
    ok('page d\'erreur ' + url, bad.length === 0, JSON.stringify(bad));
  }

  // ----- 2. parcours scripté -----
  await P.goto(BASE + '/edit/site/demo/mur-echauffement');
  await P.waitFor(`document.querySelectorAll('#routes li').length===6`); await sleep(1200);
  const ptPos = i => P.ev(`(()=>{const e=document.querySelector('#ov [data-pt="${i}"]'); if(!e) return null; const b=e.getBoundingClientRect(); return [b.x+b.width/2,b.y+b.height/2];})()`);
  const orig = fs.readFileSync(sector, 'utf8');

  // la fiche d'une voie remplace la liste : « Toutes les voies » y ramène
  const pick = async n => { if (await P.ev(`!!document.querySelector('#f-back')`)) { await P.click('#f-back'); await sleep(300); } await P.click('#routes li:nth-child(' + n + ')'); await sleep(400); };

  // relais sur la voie 5 (point 2), puis retour à l'outil Sélection
  await pick(5);
  await P.click('[data-tool="belay"]'); await sleep(200);
  const [bx, by] = await ptPos(2);
  await P.clickAt(bx, by); await sleep(500);
  await P.click('[data-tool="select"]'); await sleep(200);
  ok('relais posé sur la voie 5', await P.ev(`document.querySelectorAll('#ov use').length`) > 0);

  // voie 6 : départ commun avec le relais de la voie 5
  await pick(6);
  const hasFrom = await P.ev(`!!document.querySelector('#f-from') && document.querySelector('#f-from').options.length>1`);
  ok('départ commun proposé', hasFrom);
  if (hasFrom) {
    await P.ev(`(()=>{const s=document.querySelector('#f-from'); s.value=s.options[1].value; s.dispatchEvent(new Event('change',{bubbles:true}));})()`); await sleep(600);
    ok('départ commun choisi', await P.ev(`!!document.querySelector('#f-from-note')`));
  }

  // ajouter une longueur à la voie 6
  if (await P.ev(`!document.querySelector('#f-bigwall').open`)) await P.click('#f-bigwall > summary');
  await sleep(200);
  await P.click('#f-pitch-add'); await sleep(600);
  const cards = () => P.ev(`document.querySelectorAll('.bwcard').length`);
  const c1 = await cards();
  ok('longueur ajoutée', c1 >= 1, String(c1));

  // déplacer un point de la voie 1
  await pick(1);
  const p1 = await ptPos(1);
  await P.drag(p1[0], p1[1], p1[0] + 24, p1[1] + 12); await sleep(400);
  const p2 = await ptPos(1);
  ok('point déplacé', !!p2 && Math.abs(p2[0] - p1[0]) > 10, JSON.stringify([p1, p2]));

  // annuler (point, puis longueur, ...) et rétablir
  await P.ev(`document.activeElement && document.activeElement.blur()`);
  await P.press('z', 2, 'KeyZ'); await sleep(300);
  const p3 = await ptPos(1);
  ok('annuler : point revenu', !!p3 && Math.abs(p3[0] - p1[0]) < 3, JSON.stringify(p3));
  await P.press('y', 2, 'KeyY'); await sleep(300);
  const p4 = await ptPos(1);
  ok('rétablir : point redéplacé', !!p4 && Math.abs(p4[0] - p2[0]) < 3, JSON.stringify(p4));

  // enregistrement automatique : le YAML est réécrit avec les trois modifications
  let yaml = orig;
  for (let i = 0; i < 100 && yaml === orig; i++) { await sleep(200); yaml = fs.readFileSync(sector, 'utf8'); }
  await sleep(3500); // les enregistrements de la rafale sont regroupés
  yaml = fs.readFileSync(sector, 'utf8');
  ok('autosave : YAML réécrit', yaml !== orig);
  ok('autosave : point déplacé écrit', !/points: \[\[0\.10, 0\.88\], \[0\.11, 0\.65\]/.test(yaml) && /^\s+name: Première marche/m.test(yaml));
  ok('autosave : relais écrit', /belays:/.test(yaml));
  ok('autosave : départ commun écrit', !hasFrom || /from:/.test(yaml));
  ok('autosave : longueur écrite', /pitches:/.test(yaml));
  ok('parcours : aucune erreur console', P.errs.length === 0, JSON.stringify(P.errs));
  if (process.env.SHOW_YAML) console.log('----- YAML -----\n' + yaml);
} catch (e) {
  ok('exécution', false, e.stack || String(e));
} finally {
  if (P) await P.close();
  chr.kill();
}
process.exit(failed ? 1 : 0);
