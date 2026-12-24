// Éditeur de secteur quand le serveur ne répond plus, dans Chromium headless (protocole CDP, sans dépendance).
// Lancé par TestNetworkChromium (network_chromium_test.go) ; à la main :
//   BASE=http://127.0.0.1:8080 CHROMIUM=chromium TOPO_DIR=<copie de examples/demo> WORK=<dossier vide> node network_chromium.mjs
// Réseau coupé (Network.emulateNetworkConditions, hors ligne : fetch échoue comme serveur éteint) : le lissage ne boucle
// pas (délai croissant) et ne répète pas son message, un bandeau unique le dit ; une cotation saisie pendant la coupure
// est vérifiée, puis enregistrée au retour du réseau.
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
// CI (runner GitHub Ubuntu 24.04) : AppArmor interdit le bac à sable de Chromium ; seules les pages de l'éditeur
// local du test s'ouvrent.
const flags = ['--headless', '--remote-debugging-port=0', '--user-data-dir=' + profile, '--no-first-run', '--disable-gpu', '--lang=fr', '--accept-lang=fr'];
if (process.env.CI) flags.push('--no-sandbox');
const chr = spawn(CHROMIUM, [...flags, 'about:blank'], { stdio: ['ignore', 'ignore', 'pipe'] });
let chrErr = '';
chr.stderr.on('data', d => { if (chrErr.length < 4000) chrErr += d; });
const portFile = path.join(profile, 'DevToolsActivePort');
let port = 0;
for (let i = 0; i < 100 && !port; i++) { try { port = +fs.readFileSync(portFile, 'utf8').split('\n')[0]; } catch (e) { await sleep(200); } }
if (!port) { chr.kill(); console.error('Chromium injoignable\n' + chrErr); process.exit(2); }

async function openTab() {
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
  };
  const send = (method, params = {}) => new Promise((res, rej) => { const i = ++id; pend.set(i, d => d.error ? rej(new Error(method + ' ' + JSON.stringify(d.error))) : res(d.result)); ws.send(JSON.stringify({ id: i, method, params })); });
  const ev = async expr => { const r = await send('Runtime.evaluate', { expression: expr, awaitPromise: true, returnByValue: true }); if (r.exceptionDetails) throw new Error(JSON.stringify(r.exceptionDetails.exception?.description || r.exceptionDetails)); return r.result.value; };
  const waitFor = async (expr, ms = 15000) => { const t = Date.now(); let last; while (Date.now() - t < ms) { try { if (await ev(expr)) return true; } catch (e) { last = e; } await sleep(100); } throw new Error('délai dépassé : ' + expr + (last ? ' ' + last.message : '')); };
  await send('Page.enable'); await send('Runtime.enable'); await send('Log.enable');
  const goto = async url => { errs.length = 0; await send('Page.navigate', { url }); await sleep(300); };
  return { ev, send, waitFor, goto, errs, close: async () => { try { await fetch(`http://127.0.0.1:${port}/json/close/${tab.id}`); } catch (e) { /* ignoré */ } } };
}

const yaml = () => fs.readFileSync(path.join(TOPO_DIR, 'sites/demo/sectors/01-mur-echauffement.yaml'), 'utf8');
const E = 'window.__topoEditor';
let P;
try {
  P = await openTab();
  await P.goto(BASE + '/edit/site/demo/mur-echauffement');
  await P.waitFor(`!!(window.__topoEditor && document.querySelector('#routes'))`); await sleep(1000);
  const r3 = `${E}.S.routes.find(r=>r.num==='3')`;
  await P.ev(`${E}.selectRoute(${r3}.id)`); await sleep(400);
  ok('voie 3 cotée 5c dans les données', /grade: 5c/.test(yaml()));
  // compte des requêtes de lissage et de cotation
  await P.ev(`(()=>{ window.__n = { smooth: 0, grade: 0 }; const f = window.fetch; window.fetch = (u, o) => { const s = String(u); if (s.endsWith('/smooth')) window.__n.smooth++; if (s.includes('/grade?')) window.__n.grade++; return f(u, o); }; })()`);
  await P.send('Network.enable');
  await P.send('Network.emulateNetworkConditions', { offline: true, latency: 0, downloadThroughput: -1, uploadThroughput: -1 });
  // la cotation change, donc le lissage est redemandé : le serveur ne répond pas
  await P.ev(`(()=>{const i=document.querySelector('#f-grade'); i.value='6b'; i.dispatchEvent(new Event('input',{bubbles:true}));})()`);
  await sleep(4500);
  const n = await P.ev('window.__n');
  ok('coupure : lissage relancé avec un délai croissant (pas de boucle)', n.smooth <= 5, JSON.stringify(n));
  ok('coupure : au plus un message identique à l\'écran', await P.ev(`document.querySelectorAll('.toast').length`) <= 2, String(await P.ev(`document.querySelectorAll('.toast').length`)));
  ok('coupure : un seul bandeau « serveur injoignable »', await P.ev(`document.querySelectorAll('#netbanner').length`) === 1);
  const probs = await P.ev(`JSON.stringify(${E}.snapshot().problems)`);
  ok('coupure : la cotation saisie est dite non vérifiée, pas « en cours de vérification »', /serveur injoignable/.test(probs) && !/en cours de vérification/.test(probs), probs);
  // retour du serveur
  await P.send('Network.emulateNetworkConditions', { offline: false, latency: 0, downloadThroughput: -1, uploadThroughput: -1 });
  await P.waitFor(`${E}.grades.get('6b') !== undefined && !document.querySelector('#netbanner')`, 20000);
  ok('retour du réseau : cotation vérifiée, bandeau retiré', true);
  await sleep(300);
  const n2 = await P.ev('window.__n');
  await sleep(2500);
  ok('retour du réseau : plus de requête de lissage répétée', (await P.ev('window.__n')).smooth - n2.smooth <= 1);
  ok('retour du réseau : cotation enregistrée', await P.ev(`${E}.flush().then(()=>true)`) === true && /grade: 6b/.test(yaml()), '');
  ok('aucune exception', P.errs.every(e => !/^exception/.test(e)), JSON.stringify(P.errs));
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
