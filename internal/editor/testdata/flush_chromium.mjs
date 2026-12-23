// Changement de dossier dans l'application de bureau, dans Chromium headless (protocole CDP, sans dépendance).
// Lancé par TestFlushChromium (flush_chromium_test.go) ; à la main (éditeur lancé avec Options.Flushed) :
//   BASE=http://127.0.0.1:8080 CHROMIUM=chromium TOPO_DIR=<copie de examples/demo> WORK=<dossier vide> node flush_chromium.mjs
// La fenêtre appelle croquisFlush() avant d'afficher l'écran de chargement et d'arrêter l'éditeur : une modification
// faite juste avant (pas encore partie : Autosave.DELAY, 1 s de calme ; 1,5 s pour une page de texte) est écrite sur
// le disque quand la promesse se résout, et la fin est signalée à l'éditeur (/api/desktop/flushed).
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
  return { ev, waitFor, goto, errs, close: async () => { try { await fetch(`http://127.0.0.1:${port}/json/close/${tab.id}`); } catch (e) { /* ignoré */ } } };
}

const read = name => fs.readFileSync(path.join(TOPO_DIR, name), 'utf8');
let P;
try {
  P = await openTab();
  const ws = await (await fetch(BASE + '/api/workspace')).json();
  const topo = ws.topos[0].slug;

  // formulaire du topo (Autosave)
  await P.goto(BASE + '/edit/topo/' + topo + '/_infos');
  const sub = `[...document.querySelectorAll('input')].find(i => i.value === 'Falaise de démonstration')`;
  await P.waitFor(`!!${sub}`); await sleep(500);
  await P.ev(`(()=>{const i=${sub}; i.value='Falaise vidée'; i.dispatchEvent(new Event('input',{bubbles:true}));})()`);
  ok('formulaire : modification pas encore écrite (enregistrement automatique différé)', !read('topo.yaml').includes('Falaise vidée'));
  ok('formulaire : croquisFlush() résout vrai', await P.ev('croquisFlush()') === true);
  ok('formulaire : modification écrite sur le disque', read('topo.yaml').includes('Falaise vidée'), read('topo.yaml').slice(0, 200));

  // page de texte (pages.js : enregistrement à part)
  await P.goto(BASE + '/edit/topo/' + topo + '/_pages/intro');
  await P.waitFor(`!!document.querySelector('.pg-main .docta')`); await sleep(500);
  await P.ev(`(()=>{const ta=document.querySelector('.docta'); ta.value += '\\n\\nMot de la dernière seconde.'; ta.dispatchEvent(new Event('input',{bubbles:true}));})()`);
  ok('page : modification pas encore écrite', !read('intro.md').includes('Mot de la dernière seconde.'));
  ok('page : croquisFlush() résout vrai', await P.ev('croquisFlush()') === true);
  ok('page : modification écrite sur le disque', read('intro.md').includes('Mot de la dernière seconde.'), read('intro.md').slice(-120));
  ok('aucune erreur console', P.errs.length === 0, JSON.stringify(P.errs));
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
