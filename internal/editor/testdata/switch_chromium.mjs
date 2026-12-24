// Menu « Mes topos » (bouton à côté du logo) dans Chromium headless (protocole CDP, sans dépendance).
// Lancé par TestSwitchChromium (switch_chromium_test.go) ; à la main :
//   BASE=http://127.0.0.1:8080 CHROMIUM=chromium TOPO_DIR=<copie de examples/demo> WORK=<dossier vide> node switch_chromium.mjs
// Le topo ouvert est coché ; les autres topos sont des lignes cliquables (titre, dossier abrégé dessous) ; un dossier
// disparu se retire d'un clic ; flèches, Début, Fin et Échap ; Entrée sur un topo l'ouvre (POST /api/switch/open,
// puis la page renvoyée) ; sur téléphone, le menu tient dans l'écran. Fil d'Ariane : le site se choisit dans une
// liste, comme le secteur (même onglet d'un autre site ; depuis un secteur, la page de l'autre site).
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
  await send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile: width < 600 });
  const mouse = (type, x, y, modifiers = 0) => send('Input.dispatchMouseEvent', { type, x, y, button: 'left', buttons: type === 'mouseReleased' ? 0 : 1, clickCount: 1, modifiers });
  const center = async sel => { const r = await ev(`(()=>{const e=document.querySelector(${JSON.stringify(sel)}); if(!e) return null; e.scrollIntoView({block:'center'}); const b=e.getBoundingClientRect(); return [b.x+b.width/2,b.y+b.height/2];})()`); if (!r) throw new Error('introuvable : ' + sel); return r; };
  const clickAt = async (x, y, modifiers = 0) => { await send('Input.dispatchMouseEvent', { type: 'mouseMoved', x, y, modifiers }); await mouse('mousePressed', x, y, modifiers); await mouse('mouseReleased', x, y, modifiers); await sleep(150); };
  const click = async sel => { const [x, y] = await center(sel); await clickAt(x, y); };
  const VK = { Enter: 13, Escape: 27, Backspace: 8, ArrowDown: 40, ArrowUp: 38, Home: 36, End: 35 };
  const press = async key => {
    const text = key.length === 1 ? key : key === 'Enter' ? '\r' : undefined;
    await send('Input.dispatchKeyEvent', { type: text ? 'keyDown' : 'rawKeyDown', key, code: key, windowsVirtualKeyCode: VK[key] || key.toUpperCase().charCodeAt(0), text });
    await send('Input.dispatchKeyEvent', { type: 'keyUp', key, code: key, windowsVirtualKeyCode: VK[key] || key.toUpperCase().charCodeAt(0) });
    await sleep(150);
  };
  const goto = async url => { errs.length = 0; await send('Page.navigate', { url }); await sleep(300); };
  return { ev, send, waitFor, click, clickAt, press, goto, errs, close: async () => { try { await fetch(`http://127.0.0.1:${port}/json/close/${tab.id}`); } catch (e) { /* ignoré */ } } };
}

// lignes du menu ouvert : rôle, coché, libellé, seconde ligne, infobulle ; et l'élément qui a le focus
const MENU = `(()=>{const m=document.querySelector('.placesmenu'); if(!m) return null; const rows=[...m.querySelectorAll('.menuitem')].filter(x=>!x.closest('[hidden]'));
  return {role:m.getAttribute('role'), heading:(m.querySelector('.menutitle')||{}).textContent||'', rows:rows.map(x=>({role:x.getAttribute('role'), checked:x.getAttribute('aria-checked'), label:(x.querySelector('.mlabel')||{}).textContent||'', sub:(x.querySelector('.msub')||{}).textContent||'', title:x.title||'', cls:x.className})),
  focus:document.activeElement && document.activeElement.closest('.placesmenu') ? (document.activeElement.querySelector('.mlabel')||{}).textContent : null};})()`;
const openMenu = async P => { await P.click('.placesbtn'); await P.waitFor(`!!document.querySelector('.placesmenu')`); await sleep(150); return P.ev(MENU); };

let P;
try {
  P = await openTab(1280, 800);
  await P.goto(BASE + '/edit');
  await P.waitFor(`!!document.querySelector('.placesbtn')`);
  await P.ev(`loadPlaces()`); // la liste est lue en tâche de fond au survol ; ici, d'abord
  let m = await openMenu(P);
  ok('menu : rôle menu, titre « Mes topos »', m.role === 'menu' && /Mes topos/.test(m.heading), JSON.stringify([m.role, m.heading]));
  const cur = m.rows.find(r => r.checked === 'true'), other = m.rows.find(r => r.label === 'Falaise du Lointain');
  ok('topo ouvert : coché (menuitemradio), en tête', !!cur && cur === m.rows[0] && cur.role === 'menuitemradio' && cur.label === 'Topo de démonstration', JSON.stringify(m.rows[0]));
  ok('autre topo : ligne cliquable, par son titre', !!other && other.role === 'menuitemradio' && other.checked === 'false' && !/soft/.test(other.cls), JSON.stringify(other));
  ok('autre topo : dossier abrégé dessous, chemin entier en infobulle', !!other && /falaise$/.test(other.sub) && other.sub.length <= 36 && other.title.endsWith('/falaise') && other.title.length > other.sub.length, JSON.stringify(other));
  ok('dossier disparu : replié sous « 1 dossier introuvable »', m.rows.some(r => /1 dossier introuvable/.test(r.label)) && !m.rows.some(r => r.label === 'vieux-topo'), JSON.stringify(m.rows.map(r => r.label)));
  ok('actions sous la liste : nouveau topo, ouvrir un dossier', ['Nouveau topo…', 'Ouvrir un dossier…'].every(l => m.rows.findIndex(r => r.label === l) > m.rows.indexOf(other)), JSON.stringify(m.rows.map(r => r.label)));
  // clavier : le focus est sur la première ligne ; ↓, Fin, Début, Échap
  ok('clavier : focus sur le topo ouvert à l\'ouverture', m.focus === 'Topo de démonstration', String(m.focus));
  await P.press('ArrowDown');
  ok('clavier : ↓ va au topo suivant', (await P.ev(MENU)).focus === 'Falaise du Lointain', String((await P.ev(MENU)).focus));
  await P.press('End');
  const last = m.rows[m.rows.length - 1].label;
  ok('clavier : Fin va à la dernière ligne', (await P.ev(MENU)).focus === last, String((await P.ev(MENU)).focus) + ' / ' + last);
  await P.press('Home');
  ok('clavier : Début revient à la première', (await P.ev(MENU)).focus === 'Topo de démonstration', String((await P.ev(MENU)).focus));
  await P.press('Escape');
  ok('clavier : Échap ferme et rend le focus au bouton', !(await P.ev(MENU)) && await P.ev(`document.activeElement === document.querySelector('.placesbtn')`));
  // dossier disparu : déplier, puis un clic le retire de la liste
  m = await openMenu(P);
  await P.ev(`[...document.querySelectorAll('.placesmenu .menuitem')].find(x=>/dossier introuvable/.test(x.textContent)).click()`); await sleep(150);
  m = await P.ev(MENU);
  const gone = m.rows.find(r => r.label === 'vieux-topo');
  ok('dossier disparu : déplié, barré, « Retirer »', !!gone && /gone/.test(gone.cls), JSON.stringify(gone));
  await P.click('.placesmenu .menuitem.gone');
  await P.waitFor(`fetch('/api/switch').then(r=>r.json()).then(p=>!p.items.some(i=>i.missing))`);
  ok('dossier disparu : retiré de la liste', true);
  // ouverture : Entrée sur le bouton, ↓, Entrée sur l'autre topo
  await P.waitFor(`!document.querySelector('.placesmenu')`);
  await P.ev(`loadPlaces()`);
  await P.ev(`document.querySelector('.placesbtn').focus()`);
  await P.press('Enter');
  await P.waitFor(`!!document.querySelector('.placesmenu')`);
  m = await P.ev(MENU);
  ok('après le retrait : plus de dossier introuvable', !m.rows.some(r => /introuvable/.test(r.label)), JSON.stringify(m.rows.map(r => r.label)));
  await P.press('ArrowDown');
  await P.press('Enter');
  await P.waitFor(`location.search === '?ouvert=falaise'`, 20000);
  ok('Entrée sur « Falaise du Lointain » : le topo s\'ouvre', true);
  ok('aucune exception', P.errs.every(e => !/^exception/.test(e)), JSON.stringify(P.errs));

  // fil d'Ariane : liste des sites, onglet gardé ; depuis un secteur, la page de l'autre site
  await P.goto(BASE + '/edit/site/demo/_infos');
  await P.waitFor(`!!document.querySelector('.crumbs select.sitesel')`);
  const opts = await P.ev(`[...document.querySelector('.crumbs select.sitesel').options].map(o=>o.textContent)`);
  ok('fil d\'Ariane : le site se choisit dans une liste', opts.includes('Falaise de démonstration') && opts.includes('Rocher des Essais'), JSON.stringify(opts));
  await P.ev(`(()=>{const s=document.querySelector('.crumbs select.sitesel'); s.value='rocher'; s.dispatchEvent(new Event('change'));})()`);
  await P.waitFor(`location.pathname === '/edit/site/rocher/_infos'`);
  ok('fil d\'Ariane : un autre site, même onglet', true);
  await P.goto(BASE + '/edit/site/rocher/mur-echauffement');
  await P.waitFor(`!!document.querySelector('.crumbs select.sitesel') && !!document.querySelector('#f-sectorsel')`);
  ok('secteur : l\'icône du site remonte à sa page', await P.ev(`document.querySelector('.crumbs li.lv-site a').getAttribute('href').startsWith('/edit/site/rocher')`));
  await P.ev(`(()=>{const s=document.querySelector('.crumbs select.sitesel'); s.value='demo'; s.dispatchEvent(new Event('change'));})()`);
  await P.waitFor(`location.pathname === '/edit/site/demo'`);
  ok('secteur : la liste des sites ouvre la page de l\'autre site', true);
  ok('aucune exception (fil d\'Ariane)', P.errs.every(e => !/^exception/.test(e)), JSON.stringify(P.errs));
  await P.close(); P = null;

  // téléphone : le menu tient dans l'écran, un clic sur un topo l'ouvre aussi
  P = await openTab(390, 760);
  await P.goto(BASE + '/edit');
  await P.waitFor(`!!document.querySelector('.placesbtn')`);
  await P.ev(`loadPlaces()`);
  await openMenu(P);
  const box = await P.ev(`(()=>{const b=document.querySelector('.placesmenu').getBoundingClientRect(); return {l:b.left, r:b.right, w:innerWidth};})()`);
  ok('téléphone : le menu tient dans la largeur de l\'écran', box.l >= 0 && box.r <= box.w, JSON.stringify(box));
  await P.ev(`[...document.querySelectorAll('.placesmenu .menuitem')].find(x=>/Falaise du Lointain/.test(x.textContent)).scrollIntoView()`);
  await P.click('.placesmenu .menuitem[aria-checked="false"]');
  await P.waitFor(`location.search === '?ouvert=falaise'`, 20000);
  ok('téléphone : un toucher sur un topo l\'ouvre', true);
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
