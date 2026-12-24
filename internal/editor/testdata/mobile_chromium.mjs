// Téléphone (375 × 812, événements tactiles) dans Chromium headless (protocole CDP, sans dépendance) : tracé d'une
// voie au doigt ; la voie créée ouvre la feuille, le champ Nom y garde le curseur (la souris simulée qui suit le doigt
// ne le lui retire pas) et reste à l'écran quand le clavier virtuel rétrécit la fenêtre (Android : adjustResize).
// Lancé par TestMobileChromium (mobile_chromium_test.go) ; à la main :
//   BASE=http://127.0.0.1:8080 CHROMIUM=chromium TOPO_DIR=<copie de examples/demo> WORK=<dossier vide> node mobile_chromium.mjs
import fs from 'node:fs';
import path from 'node:path';
import { spawn } from 'node:child_process';

const { BASE, CHROMIUM = 'chromium', TOPO_DIR, WORK } = process.env;
if (!BASE || !TOPO_DIR || !WORK) { console.error('BASE, TOPO_DIR et WORK sont obligatoires'); process.exit(2); }
const sleep = ms => new Promise(r => setTimeout(r, ms));
let failed = 0;
const ok = (name, cond, extra = '') => { console.log((cond ? 'OK    ' : 'ECHEC ') + name + (extra !== '' ? ' : ' + extra : '')); if (!cond) failed++; };

const profile = path.join(WORK, 'profile');
fs.mkdirSync(profile, { recursive: true });
const flags = ['--headless', '--remote-debugging-port=0', '--user-data-dir=' + profile, '--no-first-run', '--disable-gpu', '--lang=fr', '--accept-lang=fr'];
if (process.env.CI) flags.push('--no-sandbox');
const chr = spawn(CHROMIUM, [...flags, 'about:blank'], { stdio: ['ignore', 'ignore', 'pipe'] });
let chrErr = '';
chr.stderr.on('data', d => { if (chrErr.length < 4000) chrErr += d; });
let port = 0;
for (let i = 0; i < 100 && !port; i++) { try { port = +fs.readFileSync(path.join(profile, 'DevToolsActivePort'), 'utf8').split('\n')[0]; } catch (e) { await sleep(200); } }
if (!port) { chr.kill(); console.error('Chromium injoignable\n' + chrErr); process.exit(2); }

async function openTab(width, height) {
  const tab = await (await fetch(`http://127.0.0.1:${port}/json/new?about:blank`, { method: 'PUT' })).json();
  const ws = new WebSocket(tab.webSocketDebuggerUrl);
  await new Promise(r => { ws.onopen = r; });
  let id = 0;
  const pend = new Map();
  const errs = [];
  ws.onmessage = m => {
    const d = JSON.parse(m.data);
    if (d.id && pend.has(d.id)) { pend.get(d.id)(d); pend.delete(d.id); }
    else if (d.method === 'Runtime.exceptionThrown') errs.push('exception ' + (d.params.exceptionDetails.exception?.description || d.params.exceptionDetails.text));
    else if (d.method === 'Page.javascriptDialogOpening') send('Page.handleJavaScriptDialog', { accept: true });
  };
  const send = (method, params = {}) => new Promise((res, rej) => { const i = ++id; pend.set(i, d => d.error ? rej(new Error(method + ' ' + JSON.stringify(d.error))) : res(d.result)); ws.send(JSON.stringify({ id: i, method, params })); });
  const ev = async expr => { const r = await send('Runtime.evaluate', { expression: expr, awaitPromise: true, returnByValue: true }); if (r.exceptionDetails) throw new Error(JSON.stringify(r.exceptionDetails.exception?.description || r.exceptionDetails)); return r.result.value; };
  const waitFor = async (expr, ms = 15000) => { const t = Date.now(); let last; while (Date.now() - t < ms) { try { if (await ev(expr)) return true; } catch (e) { last = e; } await sleep(100); } throw new Error('délai dépassé : ' + expr + (last ? ' ' + last.message : '')); };
  await send('Page.enable'); await send('Runtime.enable');
  const metrics = h => send('Emulation.setDeviceMetricsOverride', { width, height: h, deviceScaleFactor: 2, mobile: true });
  await metrics(height);
  await send('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 5 });
  const tap = async (x, y) => {
    await send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y, id: 0 }] }); await sleep(50);
    await send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] }); await sleep(200);
  };
  const goto = async url => { errs.length = 0; await send('Page.navigate', { url }); await sleep(300); };
  return { ev, send, waitFor, tap, goto, metrics, errs, close: async () => { try { await fetch(`http://127.0.0.1:${port}/json/close/${tab.id}`); } catch (e) { /* ignoré */ } } };
}

const E = 'window.__topoEditor';
let P;
try {
  P = await openTab(375, 812);
  await P.goto(BASE + '/edit/site/demo/mur-echauffement');
  await P.waitFor(`!!(window.__topoEditor && document.querySelector('#routes'))`); await sleep(1000);
  ok('téléphone : feuille fermée au départ', await P.ev(`document.querySelector('#f-side').dataset.sheet`) === 'ferme');
  ok('photo : touch-action none (le doigt trace, ne fait pas défiler)', await P.ev(`getComputedStyle(document.querySelector('#stage')).touchAction`) === 'none');
  const n0 = await P.ev(`${E}.S.routes.length`);
  const tool = await P.ev(`(()=>{const b=document.querySelectorAll('.toolbar button')[1].getBoundingClientRect(); return [b.x+b.width/2,b.y+b.height/2];})()`);
  await P.tap(...tool); await sleep(300);
  ok('outil Tracer au doigt', await P.ev(`${E}.S.mode`) === 'draw');
  const img = await P.ev(`(()=>{const b=document.querySelector('#world img').getBoundingClientRect(); return [b.x,b.y,b.width,b.height];})()`);
  const at = (fx, fy) => [img[0] + img[2] * fx, img[1] + img[3] * fy];
  for (const [fx, fy] of [[0.87, 0.9], [0.88, 0.65], [0.89, 0.4], [0.9, 0.15]]) await P.tap(...at(fx, fy));
  const pts = () => P.ev(`(${E}.S.routes.find(r=>r.id===${E}.S.sel)?.line?.points.length)||0`);
  ok('tracé au doigt : 4 points posés', await pts() === 4, String(await pts()));
  await P.tap(...at(0.9, 0.15)); // dernier point retouché : le tracé se termine
  await sleep(900);
  ok('tracé terminé : voie créée', await P.ev(`${E}.S.mode`) === 'select' && await P.ev(`${E}.S.routes.length`) === n0 + 1);
  ok('la feuille s\'ouvre sur la voie neuve', await P.ev(`document.querySelector('#f-side').dataset.sheet`) !== 'ferme');
  ok('le curseur est dans le champ Nom (la souris simulée du doigt ne le lui retire pas)', await P.ev(`document.activeElement && document.activeElement.id`) === 'f-name');
  const vis = () => P.ev(`(()=>{const b=document.querySelector('#f-name').getBoundingClientRect(); return b.width>0 && b.top>=0 && b.bottom<=window.innerHeight;})()`);
  ok('champ Nom à l\'écran', await vis());
  // clavier virtuel : la fenêtre rétrécit (adjustResize)
  await P.metrics(480); await sleep(600);
  ok('clavier : le champ Nom reste à l\'écran', await vis() && await P.ev(`document.activeElement.id`) === 'f-name', await P.ev(`JSON.stringify(document.querySelector('#f-name').getBoundingClientRect())`));
  ok('aucune erreur JS', P.errs.length === 0, JSON.stringify(P.errs));
} catch (e) {
  ok('exécution', false, e.stack || String(e));
} finally {
  if (P) await P.close();
  const gone = new Promise(r => chr.once('exit', r));
  chr.kill();
  await Promise.race([gone, sleep(5000)]);
  await sleep(1500);
}
process.exit(failed ? 1 : 0);
