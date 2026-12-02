// Tracé d'une voie sur deux photos dans Chromium headless (protocole CDP, sans dépendance).
// Lancé par TestLinesChromium (lines_chromium_test.go) ; à la main :
//   BASE=http://127.0.0.1:8080 CHROMIUM=chromium TOPO_DIR=<copie de examples/demo, avec une seconde photo> WORK=<dossier vide> node lines_chromium.mjs
// Secteur mur-echauffement avec une seconde photo « autre » : la voie 1 (tracée sur « main ») reste choisie quand on
// passe sur « autre », « Tracer aussi sur cette photo », deux clics : le YAML garde line (main) et gagne lines (autre) ;
// la liste montre les deux photos ; retour sur « main » : le tracé d'origine est intact ; Annuler retire le second tracé.
// Puis les photos dans le PDF : « Plusieurs photos » et côtés (YAML) ; avec TYPST, la fenêtre « Mise en page PDF » (each, together, annuler).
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
const flags = ['--headless', '--remote-debugging-port=0', '--user-data-dir=' + profile, '--no-first-run', '--disable-gpu'];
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
    const vk = { Enter: 13, Escape: 27 }[key] || key.toUpperCase().charCodeAt(0);
    const text = key.length === 1 && !(mods & 2) ? key : undefined;
    await send('Input.dispatchKeyEvent', { type: text ? 'keyDown' : 'rawKeyDown', key, code: code || key, modifiers: mods, windowsVirtualKeyCode: vk, text });
    await send('Input.dispatchKeyEvent', { type: 'keyUp', key, code: code || key, modifiers: mods, windowsVirtualKeyCode: vk });
    await sleep(150);
  };
  const goto = async url => { errs.length = 0; await send('Page.navigate', { url }); await sleep(300); };
  return { ev, send, waitFor, click, clickAt, drag, press, goto, errs, center, close: async () => { try { await fetch(`http://127.0.0.1:${port}/json/close/${tab.id}`); } catch (e) { /* ignoré */ } } };
}

const sector = path.join(TOPO_DIR, 'sites/demo/sectors/01-mur-echauffement.yaml');
const readYaml = () => fs.readFileSync(sector, 'utf8');
let P;
try {
  P = await openTab(1400, 1000);
  await P.goto(BASE + '/edit/site/demo/mur-echauffement');
  await P.waitFor(`!!(window.__topoEditor && document.querySelector('#routes'))`); await sleep(1000);
  const E = 'window.__topoEditor';
  const r1 = `${E}.S.routes.find(r=>r.num==='1')`;
  ok('départ : voie 1 tracée sur main seulement', await P.ev(`${r1}.lines.length===1 && ${r1}.lines[0].photo==='main' && ${E}.S.photoId==='main'`));
  const before = await P.ev(`JSON.stringify(${r1}.lines[0].points)`);
  await P.ev(`${E}.selectRoute(${r1}.id)`); await sleep(300);
  await P.ev(`${E}.setPhoto('autre')`); await sleep(800);
  ok('photo « autre » : la voie 1 reste choisie, sans tracé ici', await P.ev(`${E}.S.sel===${r1}.id && ${r1}.line===null && ${E}.S.photoId==='autre'`));
  ok('fiche : « Tracer aussi sur cette photo »', await P.ev(`document.querySelector('#f-draw-route')?.textContent==='Tracer aussi sur cette photo'`), await P.ev(`document.querySelector('#f-draw-route')?.textContent||''`));
  await P.click('#f-draw-route'); await sleep(300);
  const at = async (fx, fy) => { const [x, y] = await P.ev(`(()=>{const b=document.querySelector('#world img').getBoundingClientRect(); return [b.x+b.width*${fx}, b.y+b.height*${fy}];})()`); await P.clickAt(x, y); await sleep(250); };
  await at(0.3, 0.85); await at(0.32, 0.2);
  await P.press('Escape', 0, 'Escape'); await sleep(300);
  ok('deux tracés en mémoire : main puis autre', await P.ev(`${r1}.lines.length===2 && ${r1}.lines[1].photo==='autre' && ${r1}.lines[1].points.length===2`), await P.ev(`JSON.stringify(${r1}.lines)`));
  await P.ev(`${E}.flush()`); await sleep(500);
  const y = readYaml();
  const v1 = y.split('- num: "2"')[0];
  ok('YAML : line sur main, lines sur autre', /line:\s*\n\s*photo: main/.test(v1) && /lines:\s*\n\s*- photo: autre/.test(v1), v1.slice(v1.indexOf('- num: "1"')));
  ok('liste : la voie 1 porte « photos 1, 2 »', await P.ev(`(document.querySelector('#routes [data-id="'+${r1}.id+'"] .tag.photos, #routes li .tag.photos')?.textContent||'').includes('1, 2')`), await P.ev(`[...document.querySelectorAll('#routes .tag')].map(t=>t.textContent).join('|')`));
  await P.ev(`${E}.setPhoto('main')`); await sleep(800);
  ok('retour sur main : tracé d\'origine intact', await P.ev(`JSON.stringify(${r1}.line.points)`) === before);
  await P.ev(`${E}.undo()`); await sleep(300);
  ok('Annuler (Échap compris) : un seul tracé ou deux, jamais le tracé de main perdu', await P.ev(`${r1}.lines.some(l=>l.photo==='main')`));
  // annuler jusqu'à retirer le second tracé
  for (let i = 0; i < 4 && await P.ev(`${r1}.lines.length`) > 1; i++) { await P.ev(`${E}.undo()`); await sleep(200); }
  ok('Annuler : second tracé retiré', await P.ev(`${r1}.lines.length===1 && ${r1}.lines[0].photo==='main'`));
  await P.ev(`${E}.flush()`); await sleep(500);
  ok('YAML : lines retiré', !/lines:/.test(readYaml().split('- num: "2"')[0]));
  // Photos dans le PDF (groupe PDF de l'onglet Secteur) : plusieurs photos et côté de chaque photo
  await P.ev(`${E}.showTab('sector')`); await sleep(300);
  const pick = async (sel, v) => { await P.ev(`(()=>{const s=document.querySelector(${JSON.stringify(sel)}); s.value=${JSON.stringify(v)}; s.dispatchEvent(new Event('change'));})()`); await sleep(200); await P.ev(`${E}.flush()`); await sleep(400); };
  ok('groupe PDF : menu « Plusieurs photos » et un côté par photo', await P.ev(`!!document.querySelector('#f-pdf-photos') && document.querySelectorAll('#f-pdf-photos-box .f-pdf-side').length===2`));
  await pick('#f-pdf-photos', 'each');
  ok('YAML : pdf_photos: each', /^pdf_photos: each$/m.test(readYaml()), readYaml().split('routes:')[0]);
  const mainIdx = await P.ev(`${E}.S.photos.findIndex(p=>p.id==='main')`);
  await pick('#f-pdf-side-' + mainIdx, 'right');
  ok('YAML : pdf_side: right sur main', /id: main[\s\S]*?pdf_side: right/.test(readYaml().split('routes:')[0]), readYaml().split('routes:')[0]);
  if (process.env.TYPST) {
    await P.click('#f-pdfblocks');
    const loaded = () => P.waitFor(`!!document.querySelector('.pbpage') && !document.querySelector('.pbpages.loading')`, 90000);
    const photoPages = () => P.ev(`[...new Set([...document.querySelectorAll('.pbel.pb-photo')].map(e=>e.closest('.pbpage').dataset.page))].length`);
    await loaded(); await sleep(300);
    ok('fenêtre : réglage « each », une page par photo', await P.ev(`document.querySelector('#pb-pdf-photos')?.value==='each'`) && await photoPages() === 2, String(await photoPages()));
    await P.ev(`(()=>{const s=document.querySelector('#pb-pdf-photos'); s.value='together'; s.dispatchEvent(new Event('change'));})()`);
    await sleep(300); await loaded(); await sleep(300);
    ok('fenêtre : « together », les deux photos sur une page', /^pdf_photos: together$/m.test(readYaml()) && await photoPages() === 1 && await P.ev(`document.querySelectorAll('.pbel.pb-photo').length===2`), String(await photoPages()));
    await P.click('.f-pb-undo'); await sleep(300); await loaded(); await sleep(300);
    ok('fenêtre : Annuler revient à « each »', /^pdf_photos: each$/m.test(readYaml()) && await P.ev(`document.querySelector('#pb-pdf-photos').value==='each' && document.querySelector('#f-pdf-photos').value==='each'`));
    await P.press('Escape', 0, 'Escape'); await sleep(200);
  }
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
