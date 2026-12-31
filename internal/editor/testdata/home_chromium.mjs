// Accueil de croquis (sans dossier ouvert) dans Chromium headless (protocole CDP, sans dépendance).
// Lancé par TestHomeChromium (home_chromium_test.go), contre un accueil servi avec un faux GitHub.
// 1. Premier lancement (rien à rouvrir) : trois choix (créer, exemple, topo en ligne), pas de « Vos topos en ligne » ;
//    l'assistant du topo en ligne montre la ligne du service hébergé (croquis-host).
// 2. « Explorer l'exemple » : copie du topo de démonstration dans le dossier des topos, ouverte ; de retour à l'accueil,
//    elle est dans « Récemment ouverts » et les quatre cartes habituelles remplacent les trois choix.
// 3. Compte connecté : « Vos topos en ligne » liste le topo du compte ; un clic le copie dans le dossier des topos.
import fs from 'node:fs';
import path from 'node:path';
import { spawn } from 'node:child_process';

const { BASE, CHROMIUM = 'chromium', TOPOS_ROOT, WORK } = process.env;
if (!BASE || !TOPOS_ROOT || !WORK) { console.error('BASE, TOPOS_ROOT et WORK sont obligatoires'); process.exit(2); }
const sleep = ms => new Promise(r => setTimeout(r, ms));
let failed = 0;
const ok = (name, cond, extra = '') => { console.log((cond ? 'OK    ' : 'ECHEC ') + name + (extra !== '' ? ' : ' + extra : '')); if (!cond) failed++; };

// ----- Chromium -----
const profile = path.join(WORK, 'profile');
fs.mkdirSync(profile, { recursive: true });
// CI (runner GitHub Ubuntu 24.04) : AppArmor interdit le bac à sable de Chromium ; les pages chargées sont celles
// de l'éditeur local du test, seules à s'ouvrir.
const flags = ['--headless', '--remote-debugging-port=0', '--user-data-dir=' + profile, '--no-first-run', '--disable-gpu', '--lang=fr', '--accept-lang=fr'];
if (process.env.CI) flags.push('--no-sandbox');
const chr = spawn(CHROMIUM, [...flags, 'about:blank'], { stdio: ['ignore', 'ignore', 'pipe'] });
let chrErr = '';
chr.stderr.on('data', d => { if (chrErr.length < 4000) chrErr += d; });
const portFile = path.join(profile, 'DevToolsActivePort');
let port = 0;
for (let i = 0; i < 300 && !port; i++) { try { port = +fs.readFileSync(portFile, 'utf8').split('\n')[0]; } catch (e) { await sleep(200); } }
if (!port) { chr.kill(); console.error('Chromium injoignable\n' + chrErr); process.exit(2); }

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
  const mouse = (type, x, y, modifiers = 0) => send('Input.dispatchMouseEvent', { type, x, y, button: 'left', buttons: type === 'mouseReleased' ? 0 : 1, clickCount: 1, modifiers });
  const center = async sel => { const r = await ev(`(()=>{const e=document.querySelector(${JSON.stringify(sel)}); if(!e) return null; e.scrollIntoView({block:'center'}); const b=e.getBoundingClientRect(); return [b.x+b.width/2,b.y+b.height/2];})()`); if (!r) throw new Error('introuvable : ' + sel); return r; };
  const clickAt = async (x, y, modifiers = 0) => { await send('Input.dispatchMouseEvent', { type: 'mouseMoved', x, y, modifiers }); await mouse('mousePressed', x, y, modifiers); await mouse('mouseReleased', x, y, modifiers); await sleep(150); };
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
  const capture = async name => {
    if (!process.env.SCREENSHOTS) return;
    fs.mkdirSync(process.env.SCREENSHOTS, { recursive: true });
    const { data } = await send('Page.captureScreenshot', { format: 'png' });
    fs.writeFileSync(path.join(process.env.SCREENSHOTS, name), Buffer.from(data, 'base64'));
  };
  const goto = async url => { errs.length = 0; await send('Page.navigate', { url }); await sleep(300); };
  return { ev, send, waitFor, click, clickAt, drag, press, goto, errs, center, capture, close: async () => { try { await fetch(`http://127.0.0.1:${port}/json/close/${tab.id}`); } catch (e) { /* ignoré */ } } };
}


const vis = sel => `(()=>{const e=document.querySelector(${JSON.stringify(sel)}); return !!e && e.getClientRects().length>0;})()`;
let P;
try {
  P = await openTab(1280, 900);
  // 1. premier lancement
  await P.goto(BASE + '/');
  await P.waitFor(vis('#first'));
  ok('premier lancement : trois choix', await P.ev(`[...document.querySelectorAll('#first .act')].filter(b=>!b.hidden).map(b=>b.querySelector('strong').textContent).join('|')`) === 'Créer mon premier topo|Explorer l\'exemple|J\'ai déjà un topo en ligne');
  ok('premier lancement : cartes habituelles cachées', !(await P.ev(vis('#acts'))));
  ok('premier lancement : pas de topos en ligne ni de récents', !(await P.ev(vis('#online'))) && !(await P.ev(vis('#recents'))));
  await P.click('#first [data-panel=clone]');
  await P.waitFor(`!!document.querySelector('#panel .orp-hosts')`);
  ok('topo en ligne : choix de l\'hébergeur, avec la ligne du service hébergé', await P.ev(`document.querySelector('#panel .orp-hosted').textContent.includes('croquis-host')`));
  await P.click('#first [data-panel=topo]');
  ok('créer mon premier topo : panneau du titre', await P.ev(`document.querySelector('#panel h3').textContent`) === 'Nouveau topo');
  ok('premier lancement : aucune erreur console', P.errs.length === 0, JSON.stringify(P.errs));

  // 2. l'exemple
  await P.click('#example');
  await P.waitFor(`location.pathname === '/ouvert'`, 30000);
  ok('exemple : copié dans le dossier des topos', fs.existsSync(path.join(TOPOS_ROOT, 'exemple', 'topo.yaml')) && fs.existsSync(path.join(TOPOS_ROOT, 'exemple', 'sites', 'demo', 'images', 'pilier-vigie.jpg')));
  await P.goto(BASE + '/');
  await P.waitFor(vis('#recents'));
  ok('retour : l\'exemple est dans les récents', await P.ev(`document.querySelector('#list').textContent.includes('Topo de démonstration')`));
  ok('retour : les quatre cartes, plus les trois choix', await P.ev(vis('#acts')) && !(await P.ev(vis('#first'))));

  // Entrée dans le titre vaut « Créer »
  await P.click('#acts [data-panel=topo]');
  await P.ev(`(()=>{const i=document.querySelector('#panel input'); i.value='Falaise Entrée'; i.dispatchEvent(new Event('input')); i.focus();})()`);
  for (const type of ['keyDown', 'keyUp']) await P.send('Input.dispatchKeyEvent', { type, key: 'Enter', code: 'Enter', windowsVirtualKeyCode: 13, text: type === 'keyDown' ? '\r' : undefined });
  await P.waitFor(`location.pathname === '/ouvert'`, 30000);
  ok('nouveau topo : créé avec Entrée', fs.existsSync(path.join(TOPOS_ROOT, 'falaise-entree', 'topo.yaml')));

  // thème de l'interface : appliqué tout de suite, gardé d'une page à l'autre ; clair l'emporte sur un système sombre
  const pick = v => P.ev(`(()=>{const s=document.querySelector('footer select.uisel'); s.value=${JSON.stringify(v)}; s.dispatchEvent(new Event('change'));})()`);
  const bg = () => P.ev(`getComputedStyle(document.body).backgroundColor`);
  await P.goto(BASE + '/');
  await P.waitFor(`!!document.querySelector('footer select.uisel')`);
  const light = await bg();
  await pick('topo');
  ok('thème Topo 1955 : appliqué', await bg() === 'rgb(240, 230, 206)', await bg());
  await sleep(300);
  await P.goto(BASE + '/');
  await P.waitFor(`!!document.querySelector('footer select.uisel')`);
  ok('thème Topo 1955 : gardé, police chargée', await bg() === 'rgb(240, 230, 206)' && await P.ev(`document.querySelector('footer select.uisel').value`) === 'topo' && await P.ev(`document.fonts.load('800 20px Besley').then(f => f.length > 0)`));
  await P.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-color-scheme', value: 'dark' }] });
  await pick('light');
  ok('thème clair : même sur un système sombre', await bg() === light, await bg());
  await pick('');
  const dark = await bg();
  ok('thème du système : suit son mode sombre', dark !== light, dark);
  await P.send('Emulation.setEmulatedMedia', { features: [{ name: 'prefers-color-scheme', value: 'light' }] });
  await pick('dark');
  ok('thème sombre : même sur un système clair', await bg() === dark, await bg());
  await pick('');
  await sleep(300);

  // 3. compte connecté
  await fetch(BASE + '/test/login');
  await P.goto(BASE + '/');
  await P.waitFor(`document.querySelectorAll('#onlineList li').length > 0`, 20000);
  ok('compte : vos topos en ligne', await P.ev(vis('#online')) && await P.ev(`document.querySelector('#onlineList').textContent.includes("Falaise d'Été")`));
  ok('compte : bouton Compte connecté', await P.ev(`document.querySelector('#acct').classList.contains('on')`));
  await P.ev(`(()=>{ window.__clone = null; const f = window.fetch; window.fetch = (u, o) => { if (String(u).endsWith('/action/clone')) { window.__clone = JSON.parse(o.body); return Promise.resolve(new Response('{"url":null}', { status: 200, headers: { 'Content-Type': 'application/json' } })); } return f(u, o); }; return true; })()`);
  await P.click('#onlineList .go');
  await P.waitFor(`!!window.__clone`);
  const c = await P.ev(`window.__clone`);
  ok('compte : un clic copie le topo dans le dossier des topos', c.repo === 'grimpeur/falaise-donnees' && c.parent === '', JSON.stringify(c));
  ok('compte : aucune erreur console', P.errs.length === 0, JSON.stringify(P.errs));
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
