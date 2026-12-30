// Outil Schéma de l'éditeur de secteur (sector-schema.js), dans Chromium headless (protocole CDP, sans dépendance).
// Lancé par TestSchemaChromium (schema_chromium_test.go) ; à la main :
//   BASE=http://127.0.0.1:8080 CHROMIUM=chromium TOPO_DIR=<copie de examples/demo> WORK=<dossier vide> node schema_chromium.mjs
// Ébauche d'après la photo ; traits au doigt ; repasser corrige, prolonger ; retourner ; un point tiré ; mot ; deux doigts
// zooment sans dessiner ; fond Photo, Calque, Dessin seul ; annuler et rétablir ; enregistrement ; téléphone.
import fs from 'node:fs';
import path from 'node:path';
import { spawn } from 'node:child_process';

const { BASE, CHROMIUM = 'chromium', TOPO_DIR, WORK } = process.env;
if (!BASE || !TOPO_DIR || !WORK) { console.error('BASE, TOPO_DIR et WORK sont obligatoires'); process.exit(2); }
const sleep = ms => new Promise(r => setTimeout(r, ms));
let failed = 0;
// waitFile : attend (15 s au plus) que le fichier vérifie pred ; enregistrement différé de l'éditeur. Ne lève pas :
// la vérification qui suit signale l'échec avec le contenu.
const waitFile = async (file, pred, ms = 15000) => {
  for (const t = Date.now(); Date.now() - t < ms; await sleep(100)) { try { if (pred(fs.readFileSync(file, 'utf8'))) return; } catch (e) { /* pas encore écrit */ } }
};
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
  // clickText : bouton (ou élément) de sel au texte exact, attendu s'il n'est pas encore affiché (barre, dialogue
  // reconstruits après un enregistrement)
  const clickText = async (sel, text) => {
    const q = `[...document.querySelectorAll(${JSON.stringify(sel)})].find(b=>b.textContent===${JSON.stringify(text)})`;
    await waitFor(`!!${q}`); await ev(`${q}.click()`); await sleep(150);
  };
  // waitSel : attend qu'un élément de sel soit affiché
  const waitSel = sel => waitFor(`!!document.querySelector(${JSON.stringify(sel)})`);
  const goto = async url => { errs.length = 0; await send('Page.navigate', { url }); await sleep(300); };
  return { ev, send, waitFor, waitSel, clickText, click, clickAt, drag, press, goto, errs, center, close: async () => { try { await fetch(`http://127.0.0.1:${port}/json/close/${tab.id}`); } catch (e) { /* ignoré */ } } };
}

let P;
try {
  P = await openTab(1280, 800);
  await P.send('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 5 });
  const open = async (T, url) => { await T.goto(BASE + url); await T.waitFor('!!(window.__topoEditor && document.querySelector("#routes") && S.W > 1)'); await sleep(600); };
  await open(P, '/edit/site/demo/mur-echauffement');
  const at = (x, y) => P.ev(`(()=>{const b=el.world.getBoundingClientRect();return [b.x+${x}*b.width,b.y+${y}*b.height]})()`);
  const touch = (type, ...pts) => P.send('Input.dispatchTouchEvent', { type, touchPoints: pts.map(([x, y], id) => ({ x, y, id: id + 1 })) });
  const stroke = async pts => {
    let a = await at(...pts[0]);
    await touch('touchStart', a);
    for (const p of pts.slice(1)) { const b = await at(...p); for (let k = 1; k <= 8; k++) await touch('touchMove', [a[0] + (b[0] - a[0]) * k / 8, a[1] + (b[1] - a[1]) * k / 8]); a = b; }
    await touch('touchEnd'); await sleep(200);
  };
  const tap = async (x, y) => { await touch('touchStart', await at(x, y)); await touch('touchEnd'); await sleep(250); };
  const items = async () => JSON.parse(await P.ev('JSON.stringify(schItems())'));
  const tool = id => P.ev(`setSchKind('${id}')`);

  await P.ev("document.querySelector('[data-tool=schema]').click()"); await sleep(400);
  ok('outil ouvert : symboles, carte d\'aide, photo pâlie', await P.ev("!el.schBox.hidden && !el.schCard.hidden && el.stage.classList.contains('sch-trace')"));
  await P.click('#f-sch-propose'); await P.waitFor('!SCH.asking'); await sleep(300);
  const draft = (await items()).length;
  if (draft) { await P.ev('undo()'); await sleep(200); }
  ok('ébauche annulable', (await items()).length === 0, draft + ' éléments');

  await tool('corner'); await stroke([[0.5, 0.2], [0.51, 0.35], [0.5, 0.5]]);
  let it = await items();
  ok('un trait au doigt fait un dièdre, choisi', it.length === 1 && it[0].kind === 'corner' && await P.ev('SCH.sel') === 0, JSON.stringify(it));
  await P.waitFor("!!document.querySelector('.schdraw svg path')");
  ok('le serveur le dessine', true);
  await P.click('#f-sch-flip');
  ok('Retourner', (await items())[0].flip === true);
  const first = (await items())[0].points[0];
  { const a = await at(...first), b = await at(first[0] - 0.05, first[1]); await touch('touchStart', a); for (let k = 1; k <= 5; k++) await touch('touchMove', [a[0] + (b[0] - a[0]) * k / 5, a[1]]); await touch('touchEnd'); await sleep(200); }
  it = await items();
  ok('un point tiré se déplace', it.length === 1 && Math.abs(it[0].points[0][0] - first[0] + 0.05) < 0.01, JSON.stringify(it[0].points[0]));

  await tool('line'); await stroke([[0.2, 0.2], [0.2, 0.4], [0.2, 0.6]]); await stroke([[0.2, 0.3], [0.24, 0.38], [0.2, 0.46]]);
  it = await items();
  ok('repasser remplace la partie longée', it.length === 2 && Math.max(...it[1].points.map(p => p[0])) > 0.225 && Math.abs(it[1].points.at(-1)[1] - 0.6) < 0.02, JSON.stringify(it[1]));
  await stroke([[0.2, 0.6], [0.2, 0.7]]);
  it = await items();
  ok('un trait parti du bout le prolonge', it.length === 2 && it[1].points.at(-1)[1] > 0.68, JSON.stringify(it[1].points.at(-1)));

  await tool('forest'); await stroke([[0, 0.8], [0.3, 0.78], [0.6, 0.8], [1, 0.8], [1, 1], [0, 1], [0, 0.82]]);
  it = await items();
  ok('la forêt est une zone', it.length === 3 && it[2].kind === 'forest' && it[2].points.length >= 4, String(it[2] && it[2].points.length));

  const n = (await items()).length, s0 = await P.ev('S.view.s'), a = await at(0.4, 0.4);
  await touch('touchStart', a); await touch('touchMove', [a[0] + 12, a[1]]); await touch('touchStart', [a[0] + 12, a[1]], [a[0] + 80, a[1]]);
  for (let k = 1; k <= 5; k++) await touch('touchMove', [a[0] - 10 * k, a[1]], [a[0] + 80 + 10 * k, a[1]]);
  await touch('touchEnd'); await sleep(300);
  ok('deux doigts zooment, rien n\'est dessiné', (await items()).length === n && await P.ev('S.view.s') > s0 * 1.2 && !await P.ev('!!SCH.stroke'));
  await P.ev('fit()'); await sleep(300);

  await P.ev('SCH.sel=null'); await tool('word'); await tap(0.6, 0.3);
  await P.waitFor("!!document.querySelector('.modal.dlg input')");
  await P.send('Input.insertText', { text: 'vire' }); await P.press('Enter', 0, 'Enter'); await sleep(300);
  it = await items();
  ok('un toucher pose un mot', it.length === 4 && it[3].text === 'vire' && Math.abs(it[3].at[0] - 0.6) < 0.02, JSON.stringify(it[3]));
  await P.press('Delete', 0, 'Delete'); ok('Suppr le retire', (await items()).length === 3);
  await P.ev('undo()'); await sleep(200); ok('Ctrl+Z le ramène', (await items()).length === 4);
  await P.ev("document.querySelector('[data-schbg=draw]').click()"); await sleep(200);
  ok('Dessin seul : la photo s\'efface', await P.ev("getComputedStyle(document.querySelector('#world > img')).visibility") === 'hidden');
  ok('Dessin seul : liseré blanc, même pour une couleur claire', await P.ev("[...document.querySelectorAll('#ov .schroutes .linehalo')].length > 0 && [...document.querySelectorAll('#ov .schroutes .linehalo')].every(e => getComputedStyle(e).stroke === 'rgb(255, 255, 255)')"));
  await P.ev("setMode('select')"); await sleep(200);
  ok('outil fermé : la photo revient, le dessin s\'en va', await P.ev("getComputedStyle(document.querySelector('#world > img')).visibility === 'visible' && el.schDraw.hidden && el.schBox.hidden"));

  const file = path.join(TOPO_DIR, 'sites', 'demo', 'sectors', '01-mur-echauffement.yaml');
  await waitFile(file, y => y.includes('kind: word') && y.includes('flip: true'));
  const y = fs.readFileSync(file, 'utf8');
  ok('enregistré avec le secteur', y.includes('schema:') && y.includes('kind: forest') && y.includes('text: vire'));
  ok('format du topo relevé', fs.readFileSync(path.join(TOPO_DIR, 'topo.yaml'), 'utf8').includes('format: 12'));
  await open(P, '/edit/site/demo/mur-echauffement');
  ok('relu à l\'identique', (await items()).length === 4);
  ok('aucune erreur console', P.errs.length === 0, JSON.stringify(P.errs));
  await P.close();

  P = await openTab(390, 844);
  await P.send('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 5 });
  await open(P, '/edit/site/demo/mur-echauffement');
  await P.ev("setMode('schema')"); await sleep(500);
  const g = await P.ev("(()=>{const b=el.schBox.getBoundingClientRect(), s=el.stage.getBoundingClientRect(); return {b:[b.left,b.right,b.top,b.height], s:[s.width,s.bottom,s.height], w:innerWidth, sw:document.documentElement.scrollWidth}})()");
  ok('téléphone : symboles en une rangée sous la photo, sans déborder', g.b[1] <= g.w + 1 && g.b[2] >= g.s[1] - 1 && g.b[3] < 110 && g.s[0] > 360 && g.s[2] > 250 && g.sw <= g.w, JSON.stringify(g));
  ok('téléphone : aucune erreur console', P.errs.length === 0, JSON.stringify(P.errs));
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
