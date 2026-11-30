// Mise en page PDF interactive dans Chromium headless (protocole CDP, sans dépendance).
// Lancé par TestPDFLayoutChromium (pdf_layout_chromium_test.go) ; à la main :
//   BASE=http://127.0.0.1:8080 CHROMIUM=chromium TOPO_DIR=<copie de examples/demo, avec une illustration> WORK=<dossier vide> node pdf_layout_chromium.mjs
// Ouvre « Mise en page PDF… » sur le secteur mur-echauffement (une illustration, six voies), dépose l'illustration « après la voie 2 »
// (glisser à la souris), vérifie le YAML (place, route) et le nouveau cadre, puis : décalage fin (Maj), échelle (poignée),
// double-clic, saut de page « couper ici », flèches, annuler. Si SHOTS est défini : captures PNG dans ce dossier.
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
const shot = async (P, name) => { if (!process.env.SHOTS) return; fs.mkdirSync(process.env.SHOTS, { recursive: true }); const r = await P.send('Page.captureScreenshot', { format: 'png' }); fs.writeFileSync(path.join(process.env.SHOTS, name + '.png'), Buffer.from(r.data, 'base64')); };
let P;
try {
  P = await openTab(1400, 1500);
  await P.goto(BASE + '/edit/site/demo/mur-echauffement');
  await P.waitFor(`!!(window.__topoEditor && document.querySelector('#routes'))`); await sleep(1000);
  await P.ev(`window.__topoEditor.showTab('sector')`);
  await P.click('#f-pdfblocks');
  const loaded = () => P.waitFor(`!!document.querySelector('.pbpage .pbill') && !document.querySelector('.pbpages.loading')`, 90000);
  await loaded(); await sleep(300);
  ok('mise en page : illustration et voies repérées', await P.ev(`document.querySelectorAll('.pbill').length===1 && document.querySelectorAll('.pbroute').length===6`), await P.ev(`document.querySelector('.pbbody').textContent.length+''`));
  const box = () => P.ev(`(()=>{const b=document.querySelector('.pbill').getBoundingClientRect(); return [b.x,b.y,b.width,b.height,document.querySelector('.pbill').closest('.pbpage').dataset.page];})()`);
  const b0 = await box();
  await shot(P, '1-mise-en-page');
  // clic : sélection avec poignées ; les photos ne sont pas sélectionnables
  await P.click('.pbill');
  ok('sélection : poignées aux quatre coins', await P.ev(`document.querySelectorAll('.pbill.sel .pbh').length===4`));
  ok('photos, titre, liste : non déplaçables', await P.ev(`[...document.querySelectorAll('.pbel:not(.pbill)')].every(e=>!e.hasAttribute('tabindex') && e.getAttribute('role')===null)`));
  // glisser : zone de la voie 2 (bas de son cadre)
  const target = await P.ev(`(()=>{const r=document.querySelector('.pbroute[data-route="2"]'); r.scrollIntoView({block:'center'}); const b=r.getBoundingClientRect(); return [b.x+b.width/2, b.bottom];})()`);
  const [ix, iy] = await P.ev(`(()=>{const b=document.querySelector('.pbill').getBoundingClientRect(); return [b.x+b.width/2,b.y+b.height/2];})()`);
  await P.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: ix, y: iy });
  await P.send('Input.dispatchMouseEvent', { type: 'mousePressed', x: ix, y: iy, button: 'left', buttons: 1, clickCount: 1 });
  for (let i = 1; i <= 10; i++) { await P.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: ix + (target[0] - ix) * i / 10, y: iy + (target[1] - 2 - iy) * i / 10, button: 'left', buttons: 1 }); await sleep(20); }
  ok('glisser : zones d\'accroche et fantôme visibles', await P.ev(`document.querySelectorAll('.routezone').length===6 && !!document.querySelector('.pbghost') && document.querySelector('.routezone.on')?.dataset.after==='2' && document.querySelector('.pbtop').classList.contains('dragging')`));
  await shot(P, '2-glisser');
  await P.send('Input.dispatchMouseEvent', { type: 'mouseReleased', x: target[0], y: target[1] - 2, button: 'left', buttons: 0, clickCount: 1 });
  await sleep(300); await loaded(); await sleep(300);
  let y = readYaml();
  ok('dépôt après la voie 2 : place after, route "2"', /place: after/.test(y) && /route: ["']?2["']?[,}\s]/.test(y) && !/offset/.test(y.replace(/offset:\s*\{\s*x: 0,\s*y: 0\s*\}/, '')), y.slice(0, 500));
  const b1 = await box();
  const r2 = await P.ev(`(()=>{const b=document.querySelector('.pbroute[data-route="2"]').getBoundingClientRect(); return [b.x,b.y,b.width,b.height];})()`);
  ok('nouveau cadre : sous la voie 2, dans sa colonne', b1[1] >= r2[1] + r2[3] - 4 && b1[0] >= r2[0] - 4 && b1[0] + b1[2] <= r2[0] + r2[2] + 4, JSON.stringify({ b0, b1, r2 }));
  ok('sélection gardée après rechargement', await P.ev(`!!document.querySelector('.pbill.sel')`));
  await shot(P, '3-apres-la-voie-2');

  // décalage fin : Maj + glisser de 8 px
  const [cx, cy] = await P.ev(`(()=>{const b=document.querySelector('.pbill').getBoundingClientRect(); return [b.x+b.width/2,b.y+b.height/2];})()`);
  const SHIFT = 8;
  await P.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: cx, y: cy, modifiers: SHIFT });
  await P.send('Input.dispatchMouseEvent', { type: 'mousePressed', x: cx, y: cy, button: 'left', buttons: 1, clickCount: 1, modifiers: SHIFT });
  for (let i = 1; i <= 6; i++) { await P.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: cx + 4 * i, y: cy, button: 'left', buttons: 1, modifiers: SHIFT }); await sleep(20); }
  await P.send('Input.dispatchMouseEvent', { type: 'mouseReleased', x: cx + 24, y: cy, button: 'left', buttons: 0, clickCount: 1, modifiers: SHIFT });
  await sleep(300); await loaded(); await sleep(300);
  y = readYaml();
  const ox = +((/offset:\s*\{\s*x:\s*(-?[0-9.]+)/.exec(y) || [])[1] || 0);
  ok('Maj + glisser : décalage fin x > 0, place inchangée', ox > 0 && ox <= 40 && ox * 2 === Math.round(ox * 2) && /place: after/.test(y) && /route: ["']?2/.test(y), y.slice(0, 500));

  // flèches : +1 mm
  await P.ev(`document.querySelector('.pbill').focus()`);
  await P.press('ArrowRight', 0, 'ArrowRight'); await sleep(200); await loaded(); await sleep(300);
  const ox2 = +((/offset:\s*\{\s*x:\s*(-?[0-9.]+)/.exec(readYaml()) || [])[1] || 0);
  ok('flèche droite : +1 mm', Math.abs(ox2 - ox - 1) < 0.01, ox + ' -> ' + ox2);

  // poignée de coin : échelle
  const hd = await P.ev(`(()=>{const h=document.querySelector('.pbill.sel .pbh-se'); h.scrollIntoView({block:'center'}); const b=h.getBoundingClientRect(); const f=document.querySelector('.pbill').getBoundingClientRect(); return [b.x+b.width/2,b.y+b.height/2,f.x+f.width/2,f.y+f.height/2];})()`);
  await P.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: hd[0], y: hd[1] });
  await P.send('Input.dispatchMouseEvent', { type: 'mousePressed', x: hd[0], y: hd[1], button: 'left', buttons: 1, clickCount: 1 });
  const dx = hd[0] - hd[2], dy = hd[1] - hd[3];
  for (let i = 1; i <= 6; i++) { await P.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: hd[2] + dx * (1 - 0.1 * i), y: hd[3] + dy * (1 - 0.1 * i), button: 'left', buttons: 1 }); await sleep(20); }
  await P.send('Input.dispatchMouseEvent', { type: 'mouseReleased', x: hd[2] + dx * 0.4, y: hd[3] + dy * 0.4, button: 'left', buttons: 0, clickCount: 1 });
  await sleep(300); await loaded(); await sleep(300);
  const sc = +((/scale:\s*([0-9.]+)/.exec(readYaml()) || [])[1] || 1);
  ok('poignée de coin : échelle réduite (0,25 à 0,5), au pas de 0,05', sc < 0.5 && sc >= 0.25 && Math.abs(sc * 20 - Math.round(sc * 20)) < 1e-6, String(sc));

  // saut de page : « couper ici » avant la voie 4
  await P.ev(`document.querySelector('.pbroute[data-route="4"]').scrollIntoView({block:'center'})`);
  const rc = await P.ev(`(()=>{const b=document.querySelector('.pbroute[data-route="4"]').getBoundingClientRect(); return [b.x+8,b.y+4];})()`);
  await P.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: rc[0], y: rc[1] });
  await sleep(150);
  await P.ev(`document.querySelector('.pbcut[data-cut="4"]').click()`);
  await sleep(300); await loaded(); await sleep(300);
  ok('« couper ici » : page_breaks ["4"]', /page_breaks:[\s\S]*?["']?4["']?/.test(readYaml()), readYaml().split('routes:')[0]);
  ok('la liste passe sur une page de plus', await P.ev(`document.querySelectorAll('.pbpage').length>=2`));
  await shot(P, '4-saut-de-page');
  await P.ev(`document.querySelector('.pbcut[data-cut="4"]').click()`);
  await sleep(300); await loaded(); await sleep(300);
  ok('« retirer la coupure » : page_breaks vidé', !/page_breaks/.test(readYaml()));

  // double-clic : échelle 1, décalage 0
  await P.ev(`document.querySelector('.pbill').scrollIntoView({block:'center'})`);
  const [dx2, dy2] = await P.ev(`(()=>{const b=document.querySelector('.pbill').getBoundingClientRect(); return [b.x+b.width/2,b.y+b.height/2];})()`);
  await P.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: dx2, y: dy2 });
  for (const n of [1, 2]) { await P.send('Input.dispatchMouseEvent', { type: 'mousePressed', x: dx2, y: dy2, button: 'left', buttons: 1, clickCount: n }); await P.send('Input.dispatchMouseEvent', { type: 'mouseReleased', x: dx2, y: dy2, button: 'left', buttons: 0, clickCount: n }); }
  await sleep(300); await loaded(); await sleep(300);
  y = readYaml();
  ok('double-clic : échelle 1 et décalage 0', !/scale:/.test(y) || /scale: 1\s*$/m.test(y), y.slice(0, 500));
  ok('double-clic : décalage retiré', !/offset:\s*\{\s*x:\s*[1-9]/.test(y) && !/offset:[\s\S]*x: [1-9]/.test(y.split('illustrations:')[1].split('routes:')[0]));

  // annuler : retour à l'état d'avant (décalage / échelle rétablis), puis le bouton « Hors du PDF »
  await P.click('.f-pb-undo'); await sleep(300); await loaded(); await sleep(300);
  ok('Annuler : le double-clic est défait', /offset|scale/.test(readYaml().split('illustrations:')[1].split('routes:')[0]));
  await P.click('.f-pb-none'); await sleep(300); await P.waitFor(`!!document.querySelector('.pbpage') && !document.querySelector('.pbpages.loading') && !document.querySelector('.pbill')`, 90000); await sleep(300);
  ok('« Hors du PDF » : place none, illustration dans le plateau', /place: none/.test(readYaml()) && await P.ev(`document.querySelectorAll('.pbchip').length===1 && document.querySelectorAll('.pbill').length===0`));
  await P.send('Input.dispatchKeyEvent', { type: 'rawKeyDown', key: 'Escape', code: 'Escape', windowsVirtualKeyCode: 27 });
  await P.send('Input.dispatchKeyEvent', { type: 'keyUp', key: 'Escape', code: 'Escape', windowsVirtualKeyCode: 27 });
  await sleep(200);
  ok('Échap ferme la fenêtre', await P.ev(`!document.querySelector('.modal.pb')`));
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
