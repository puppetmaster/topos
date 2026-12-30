// Barre d'outils et en-tête de l'éditeur de secteur en 1280×800, dans Chromium headless (protocole CDP, sans dépendance).
// Lancé par TestToolbarChromium (toolbar_chromium_test.go) ; à la main :
//   BASE=http://127.0.0.1:8080 CHROMIUM=chromium TOPO_DIR=<copie de examples/demo> WORK=<dossier vide> node toolbar_chromium.mjs
// Juste après un tracé (actions contextuelles visibles), la barre ne déborde pas sur les onglets du panneau : Voies et
// Annotations restent cliquables ; le message « Non enregistré » laisse sa place au fil d'Ariane ; les messages
// éphémères ne recouvrent pas la barre de la voie.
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
// CI (runner GitHub Ubuntu 24.04) : AppArmor interdit le bac à sable de Chromium ; les pages chargées sont celles
// de l'éditeur local du test, seules à s'ouvrir.
const flags = ['--headless', '--remote-debugging-port=0', '--user-data-dir=' + profile, '--no-first-run', '--disable-gpu', '--lang=fr', '--accept-lang=fr'];
if (process.env.CI) flags.push('--no-sandbox');
const chr = spawn(CHROMIUM, [...flags, 'about:blank'], { stdio: ['ignore', 'ignore', 'pipe'] });
let chrErr = '';
chr.stderr.on('data', d => { if (chrErr.length < 4000) chrErr += d; });
const portFile = path.join(profile, 'DevToolsActivePort');
let port = 0;
for (let i = 0; i < 100 && !port; i++) { try { port = +fs.readFileSync(portFile, 'utf8').split('\n')[0]; } catch (e) { await sleep(200); } }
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
    const vk = { Enter: 13, Escape: 27, Backspace: 8 }[key] || key.toUpperCase().charCodeAt(0);
    const text = key.length === 1 && !(mods & 2) ? key : undefined;
    await send('Input.dispatchKeyEvent', { type: text ? 'keyDown' : 'rawKeyDown', key, code: code || key, modifiers: mods, windowsVirtualKeyCode: vk, text });
    await send('Input.dispatchKeyEvent', { type: 'keyUp', key, code: code || key, modifiers: mods, windowsVirtualKeyCode: vk });
    await sleep(150);
  };
  const goto = async url => { errs.length = 0; await send('Page.navigate', { url }); await sleep(300); };
  return { ev, send, waitFor, click, clickAt, drag, press, goto, errs, center, close: async () => { try { await fetch(`http://127.0.0.1:${port}/json/close/${tab.id}`); } catch (e) { /* ignoré */ } } };
}

const E = 'window.__topoEditor';
let P;
try {
  P = await openTab(1280, 800);
  await P.goto(BASE + '/edit/site/demo/mur-echauffement');
  await P.waitFor(`!!(window.__topoEditor && document.querySelector('#routes'))`); await sleep(1000);
  await P.ev(`${E}.deselect()`); await sleep(200);
  await P.press('f'); await sleep(300);
  await P.press('t');
  const at = async (fx, fy) => { const [x, y] = await P.ev(`(()=>{const b=document.querySelector('#world img').getBoundingClientRect(); return [b.x+b.width*${fx}, b.y+b.height*${fy}];})()`); await P.clickAt(x, y); await sleep(250); };
  await at(0.56, 0.9); await at(0.57, 0.65); await at(0.58, 0.4);
  await P.press('Escape', 0, 'Escape'); await sleep(500);
  ok('tracé terminé : actions contextuelles visibles', await P.ev(`!!document.querySelector('.toolbar > .ctxacts:not([hidden])')`));
  const hit = await P.ev(`[...document.querySelectorAll('[role="tab"]')].map(t => { const b = t.getBoundingClientRect(); const e = document.elementFromPoint(b.x + b.width / 2, b.y + b.height / 2); return [t.id, !!e && (e === t || t.contains(e))]; })`);
  ok('1280 : tous les onglets du panneau reçoivent le clic', hit.length >= 2 && hit.every(h => h[1]), JSON.stringify(hit));
  const tb = await P.ev(`(()=>{const t=document.querySelector('.toolbar'), b=t.getBoundingClientRect(); return {right:b.right, kids:[...t.children].filter(c=>c.getClientRects().length).map(c=>c.getBoundingClientRect().right)};})()`);
  ok('1280 : rien de la barre ne dépasse son bord droit', tb.kids.every(r => r <= tb.right + 1), JSON.stringify(tb));
  // chaque bouton de la voie choisie est en vue en entier (ni rogné ni poussé dehors), sommet choisi (le cas le plus large)
  const cut = `(()=>{const R=document.querySelector('.toolbar').getBoundingClientRect(), out=[]; for (const g of document.querySelectorAll('.toolbar > .ctxacts, .toolbar > .tracegrp, .toolbar > .sharedgrp')) { const c=g.getBoundingClientRect(); for (const e of g.querySelectorAll('button')) { if (!e.offsetWidth) continue; const q=e.getBoundingClientRect(); if (q.left < c.left - 1 || q.right > Math.min(c.right, R.right) + 1) out.push(e.id || e.title); } } return out.join();})()`;
  for (const w of [1100, 1280, 1440, 1600, 1700, 1850, 1920, 2200]) {
    await P.send('Emulation.setDeviceMetricsOverride', { width: w, height: 800, deviceScaleFactor: 1, mobile: false }); await sleep(200);
    await P.ev(`${E}.S.selPts = [selRoute().line.points.length - 1]; renderSvg()`); await sleep(200);
    const c = await P.ev(cut);
    ok(w + ' : tous les boutons de la barre de la voie sont en vue', c === '' && await P.ev(`!document.querySelector('#f-extend').hidden && !!document.querySelector('#f-tracemore').offsetWidth`), c);
  }
  await P.send('Emulation.setDeviceMetricsOverride', { width: 1280, height: 800, deviceScaleFactor: 1, mobile: false }); await sleep(200);
  await P.ev(`document.querySelector('[role="tab"]:not([aria-selected="true"])').click()`); await sleep(200);
  // message « Non enregistré » : le fil d'Ariane garde sa largeur
  const crumbs = () => P.ev(`(()=>{const c=document.querySelector('.apphead > .crumbs'); return c ? c.getBoundingClientRect().width : -1;})()`);
  const w0 = await crumbs();
  await P.ev(`setStatus(document.querySelector('.apphead .status'), 'blocked', 'cotation illisible « 9z » (voie 3) ; une raison un peu longue pour le message')`); await sleep(200);
  const w1 = await crumbs();
  ok('message d\'état long : le fil d\'Ariane garde sa largeur', w1 >= Math.min(w0, 300) && w1 > w0 * 0.7, `${w0} → ${w1}`);
  ok('message d\'état long : texte complet en infobulle et pour les lecteurs d\'écran', await P.ev(`(()=>{const s=document.querySelector('.apphead .status'); return /raison un peu longue/.test(s.title) && /raison un peu longue/.test(s.querySelector('.sr').textContent);})()`));
  // toasts : en bas, pas sur la barre d'outils ni sur le fil d'Ariane
  await P.ev(`toast('Un message éphémère')`); await sleep(300);
  const tt = await P.ev(`(()=>{const t=document.querySelector('#toasts').getBoundingClientRect(), tb=document.querySelector('.toolbar').getBoundingClientRect(), hd=document.querySelector('.apphead').getBoundingClientRect(); return {tTop:t.top, tBottom:t.bottom, tbBottom:tb.bottom, hdBottom:hd.bottom, vh:innerHeight};})()`);
  ok('toast : sous la barre d\'outils, jamais sur elle', tt.tTop >= tt.tbBottom, JSON.stringify(tt));
  // historique : après une version, une nouvelle modification rend « Revenir à cette version » sur la dernière version
  await P.ev(`AS.flush()`);
  await P.ev(`api('/api/history/init', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' })`);
  const back = async () => {
    await P.ev(`histDialog()`); await P.waitFor(`document.querySelectorAll('.histlist .histacts').length > 0`);
    const n = await P.ev(`[...document.querySelector('.histlist li').querySelectorAll('button')].filter(b => b.textContent === 'Revenir à cette version').length`);
    await P.press('Escape', 0, 'Escape'); return n;
  };
  ok('historique : rien changé depuis la dernière version, pas de retour proposé', await back() === 0);
  await P.ev(`(async () => { pushHistory(); ${E}.S.routes[0].name = 'Changé'; updateStatus(); await AS.flush(); })()`);
  ok('historique : secteur changé depuis, retour à la dernière version proposé', await back() === 1);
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
