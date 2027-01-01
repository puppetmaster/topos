// Éditeur de tracé, mode normal et plein écran, dans Chromium headless (protocole CDP, sans dépendance).
// Lancé par TestTraceChromium (trace_chromium_test.go) ; à la main :
//   BASE=http://127.0.0.1:8080 CHROMIUM=chromium TOPO_DIR=<copie de examples/demo> WORK=<dossier vide> node trace_chromium.mjs
// Une seule barre au-dessus de la photo (outils, voie choisie, actions) ; barre du bas commune (‹ voie › dans les deux modes ; Infos, Annuler, Rétablir en plein écran) ; zoom gardé au passage
// en plein écran ; panneau Infos à côté de la photo, voie choisie visible ; Échap dans l'ordre de Retour (Infos, puis
// voie, puis plein écran) ; tracé : Retour arrière retire le dernier point, un seul Ctrl+Z retire tout le tracé terminé.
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
const zoom = () => P.ev(`${E}.S.view.s`);
const box = sel => P.ev(`(()=>{const b=document.querySelector(${JSON.stringify(sel)}).getBoundingClientRect(); return {x:b.x,y:b.y,r:b.right,b:b.bottom,w:b.width,h:b.height};})()`);
const shown = sel => P.ev(`(()=>{const e=document.querySelector(${JSON.stringify(sel)}); return !!e && e.getClientRects().length>0 && getComputedStyle(e).display!=='none';})()`);
// rectangle à l'écran du tracé de la voie choisie (points normalisés × taille × vue)
const selRect = () => P.ev(`(()=>{const S=${E}.S, r=S.routes.find(x=>x.id===S.sel), st=document.querySelector('#stage').getBoundingClientRect();
  const xs=r.line.points.map(p=>st.x+S.view.tx+p[0]*S.W*S.view.s), ys=r.line.points.map(p=>st.y+S.view.ty+p[1]*S.H*S.view.s);
  return {x:Math.min(...xs),r:Math.max(...xs),y:Math.min(...ys),b:Math.max(...ys)};})()`);
const inside = (a, b) => a.x >= b.x - 1 && a.r <= b.r + 1 && a.y >= b.y - 1 && a.b <= b.b + 1;
let P;
try {
  P = await openTab(1400, 900);
  await P.goto(BASE + '/edit/site/demo/mur-echauffement');
  await P.waitFor(`!!(window.__topoEditor && document.querySelector('#routes'))`); await sleep(1000);
  const r3 = `${E}.S.routes.find(r=>r.num==='3')`;
  await P.ev(`${E}.selectRoute(${r3}.id)`); await sleep(300);
  // une seule barre au-dessus de la photo : outils, voie choisie (pastille, nom, cotation), actions du tracé ; la
  // consigne passe dans la barre du bas
  const tb = await box('.toolbar'), sb0 = await box('#stage');
  ok('voie et actions dans la barre d\'outils, une seule ligne au-dessus de la photo', await P.ev(`!!document.querySelector('.toolbar > .ctxroute:not([hidden])') && !!document.querySelector('.toolbar > #f-ctxbar:not([hidden])')`) && tb.b <= sb0.y + 1 && tb.h < 60, JSON.stringify([tb, sb0]));
  ok('barre : nom et cotation de la voie 3', await P.ev(`document.querySelector('.ctxname').textContent`) === 'La fissure5c', await P.ev(`document.querySelector('.ctxname').textContent`));
  ok('barre : pas d\'ancien menu « Tracé » ; menus : type du nœud, Relais de la voie, ⋯ du tracé', await P.ev(`!document.querySelector('#f-ctxmore') && !document.querySelector('.toolbar [aria-haspopup="menu"]:not(.belaymenu):not(#f-nodetype):not(#f-relaymenu):not(#f-tracemore):not(#f-add):not(#f-drawmore)')`));
  // un seul menu ⋯ par voie, en tête de sa fiche : la voie dans la liste, puis son tracé, puis Supprimer
  ok('un seul menu ⋯ de la voie, dans la fiche', await P.ev(`document.querySelectorAll('button[aria-label="Actions de la voie"]').length===1 && !!document.querySelector('#detailview .detailhead #f-routemenu')`));
  await P.click('#f-routemenu'); await sleep(200);
  const menuTxt = await P.ev(`[...document.querySelectorAll('.menu .menutitle, .menu .mlabel')].map(e=>e.textContent).join('|')`);
  ok('menu ⋯ : la voie dans la liste seulement, Supprimer en dernier ; plus rien du tracé',
    /^\+ Voie après celle-ci\|.*Renuméroter.*\|Supprimer la voie…$/.test(menuTxt) && !/Simplifier|Départ commun|Effacer le tracé/.test(menuTxt), menuTxt);
  await P.press('Escape', 0, 'Escape'); await sleep(150);
  ok('consigne au bout de la barre d\'outils', await P.ev(`!!document.querySelector('.toolbar > #f-toolhelp') && document.querySelector('#f-toolhelp').textContent.length > 0`));
  // outils du tracé dans la barre au-dessus de la photo : menu Relais, trois icônes, puis ⋯ (Effacer le tracé en dernier)
  ok('barre : outils du tracé (Relais, ⋯)', await P.ev(`['#f-relaymenu','#f-tracemore'].every(q => { const b = document.querySelector('.toolbar #f-tracegrp ' + q); return !!b && b.getClientRects().length > 0; })`));
  await P.click('#f-tracemore'); await sleep(200);
  const moreTxt = await P.ev(`[...document.querySelectorAll('.menu .menuitem')].map(b=>b.querySelector('.mlabel').textContent).join('|')`);
  ok('barre, menu ⋯ : aimant, simplifier, départs, positions automatiques, puis Effacer le tracé en dernier', /^Aimant\|Simplifier…\|Départ commun…\|\+ Autre départ\|.*Cotation : position automatique/.test(moreTxt) && /\|Effacer le tracé$/.test(moreTxt), moreTxt);
  await P.ev(`[...document.querySelectorAll('.menu .menuitem')].find(b=>b.textContent.startsWith('Simplifier')).click()`); await sleep(400);
  const simpl = await P.ev(`${E}.S.tool && ${E}.S.tool.kind`);
  await P.press('Escape', 0, 'Escape'); await sleep(150);
  ok('Simplifier refermé : le clavier revient au menu ⋯ du tracé', simpl === 'simplify' && await P.ev(`document.activeElement.id`) === 'f-tracemore', await P.ev(`document.activeElement.id`));
  ok('fiche : plus de boîte à outils', await P.ev(`!document.querySelector('#f-toolbox')`));
  ok('fiche : plus d\'onglets', await P.ev(`!document.querySelector('.formtabs, #f-tab-infos')`));
  // mode normal : la liste et ‹ › de la fiche choisissent la voie ; pas de ‹ voie › en double sous la photo, ni Infos
  // ni Annuler (l'en-tête et la colonne les portent)
  ok('normal : pas de choix de la voie dans la barre du bas', !await shown('#f-fsroute') && !await shown('.fsgrp .fsnav'));
  ok('normal : Infos et Annuler du bas masqués', !await shown('#f-fsinfo') && !await shown('.fsgrp .fsonly'));
  // relais : son symbole à la vue ajustée ; en gros plan, un petit point qui ne cache pas le bout du tracé
  const belays = () => P.ev(`({ sym: document.querySelectorAll('#ov use[href*="#bel-"]').length, dot: document.querySelectorAll('#ov .belaydot').length, w: Math.max(0, ...[...document.querySelectorAll('#ov .belaydot')].map(e => e.getBoundingClientRect().width)),
    line: Math.max(...[...document.querySelectorAll('#ov path[data-line]')].map(e => +e.getAttribute('stroke-width'))) * ${E}.S.view.s, z: ${E}.S.view.s })`);
  const b0 = await belays(), stz = await box('#stage');
  for (let i = 0; i < 6; i++) { await P.send('Input.dispatchMouseEvent', { type: 'mouseWheel', x: stz.x + stz.w / 2, y: stz.y + stz.h / 2, deltaX: 0, deltaY: -300 }); await sleep(80); }
  await sleep(400);
  const bz = await belays(); // en gros plan, voie déjà tracée : le relais garde sa forme
  await P.ev(`setMode('belay')`); await sleep(300);
  const b1 = await belays(); // pendant qu'on trace : un petit point
  await P.ev(`setMode('select')`); await sleep(300);
  const b3 = await belays(); // le tracé fini : sa forme revient
  await P.press('f'); await sleep(500);
  const b2 = await belays();
  ok('relais : symbole à la vue ajustée et voie tracée, petit point en gros plan pendant le tracé', b0.sym > 0 && b0.dot === 0 && bz.sym === b0.sym && bz.dot === 0 && b1.sym === 0 && b1.dot === b0.sym && b1.w < 12 && b3.sym === b0.sym && b3.dot === 0 && b2.sym === b0.sym && b2.dot === 0, JSON.stringify([b0, bz, b1, b3, b2]));
  ok('trait : largeur limitée à l\'écran en gros plan, inchangée à la vue ajustée', b1.z > 3 * b0.z && b1.line <= Math.max(7, b0.line) + 0.1 && Math.abs(b2.line - b0.line) < 0.01, [b0, b1, b2].map(b => b.line.toFixed(1) + ' px').join(', '));
  // appareil lent (rendu coûteux) : le tracé est redessiné en cours de geste, sinon tout grossit, pixellisé, jusqu'à la fin
  let drift = 1, layered = false;
  for (let i = 0; i < 20; i++) {
    await P.ev(`svgCost = 30`);
    await P.send('Input.dispatchMouseEvent', { type: 'mouseWheel', x: stz.x + stz.w / 2, y: stz.y + stz.h / 2, deltaX: 0, deltaY: -100 }); await sleep(50);
    const [d, z] = await P.ev(`[${E}.S.view.s / svgScale, document.querySelector('#stage').classList.contains('zooming')]`);
    drift = Math.max(drift, d); layered = layered || z;
  }
  await sleep(600);
  ok('zoom sur appareil lent : tracé redessiné pendant le geste', layered && drift < 2.5 && await P.ev(`${E}.S.view.s === svgScale && !document.querySelector('#stage').classList.contains('zooming')`), 'agrandi au plus ' + drift.toFixed(2) + ' fois');
  await P.press('f'); await sleep(500);
  // zoom de l'utilisateur, puis plein écran : le zoom reste, la voie choisie reste dans la vue
  const st = await box('#stage');
  const [cx, cy] = await P.ev(`(()=>{const S=${E}.S, r=S.routes.find(x=>x.id===S.sel), st=document.querySelector('#stage').getBoundingClientRect(), p=r.line.points[1]; return [st.x+S.view.tx+p[0]*S.W*S.view.s, st.y+S.view.ty+p[1]*S.H*S.view.s];})()`);
  await P.send('Input.dispatchMouseEvent', { type: 'mouseWheel', x: cx, y: cy, deltaX: 0, deltaY: -200 }); await sleep(400);
  const z0 = await zoom();
  ok('zoom avant le plein écran', z0 > 0 && st.w > 0, String(z0));
  await P.press('e'); await sleep(800);
  ok('plein écran : zoom gardé', Math.abs(await zoom() / z0 - 1) < 0.01, `${z0} → ${await zoom()}`);
  ok('plein écran : voie choisie dans la vue', inside(await selRect(), await box('#stage')), JSON.stringify([await selRect(), await box('#stage')]));
  ok('plein écran : Infos, Annuler, Rétablir dans la barre du bas', await shown('#f-fsinfo') && await P.ev(`[...document.querySelectorAll('.fsgrp .fsonly')].every(e=>e.getClientRects().length>0)`));
  ok('plein écran : Annuler en icône, comme l\'en-tête', await P.ev(`!!document.querySelector('.fsgrp .fsonly svg.hico')`));
  // Infos : la fiche courte dans la barre du bas ; Tout : le panneau posé sur la photo. La photo garde sa taille et son
  // zoom, la voie choisie reste dans la partie découverte
  const fs0 = await box('#stage'), zf = await zoom();
  await P.click('#f-fsinfo'); await sleep(400);
  ok('Infos : fiche courte de la voie choisie', await shown('#f-fscard') && await P.ev(`document.querySelector('#f-fsc-grade').value === (${E}.S.routes.find(r=>r.id===${E}.S.sel).grade || '')`));
  ok('Infos : Photos et zoom laissent la place', !await shown('#f-photos') && !await shown('.zoomgrp'));
  ok('Infos : photo de même taille', JSON.stringify(await box('#stage')) === JSON.stringify(fs0));
  await P.click('#f-fsall'); await sleep(800);
  const sb = await box('#stage'), side = await box('#f-side');
  ok('Tout : panneau posé sur la photo, qui garde sa taille et son zoom', side.w > 200 && JSON.stringify(sb) === JSON.stringify(fs0) && Math.abs(await zoom() / zf - 1) < 0.001, JSON.stringify([fs0, sb, side]));
  const sr = await selRect();
  ok('Tout : voie choisie dans la partie découverte', inside(sr, sb) && sr.r <= side.x + 1, JSON.stringify([sr, side]));
  // Échap : d'abord le panneau, puis la fiche courte, puis la voie, puis le plein écran (même ordre que Retour)
  await P.press('Escape', 0, 'Escape'); await sleep(300);
  ok('Échap 1 : panneau fermé, voie gardée, plein écran gardé', await P.ev(`!${E}.S.fsSide && ${E}.S.fsCard && ${E}.S.sel!=null && ${E}.S.fs`));
  await P.press('Escape', 0, 'Escape'); await sleep(300);
  ok('Échap 1 bis : fiche courte fermée', await P.ev(`!${E}.S.fsCard && ${E}.S.sel!=null`) && await shown('#f-photos'));
  await P.press('Escape', 0, 'Escape'); await sleep(300);
  ok('Échap 2 : voie désélectionnée', await P.ev(`${E}.S.sel==null && ${E}.S.fs`));
  ok('sans voie : ni pastille ni actions dans la barre', !await shown('.ctxroute') && !await shown('#f-ctxbar'));
  await P.press('Escape', 0, 'Escape'); await sleep(600);
  ok('Échap 3 : sortie du plein écran', await P.ev(`!${E}.S.fs`));
  // tracé d'une nouvelle voie : 4 points, Retour arrière en retire un, Échap termine, un Ctrl+Z retire la voie
  const n0 = await P.ev(`${E}.S.routes.length`), undo0 = await P.ev(`${E}.S.undo.length`);
  await P.press('f'); await sleep(300); // Ajuster : toute la photo à l'écran
  await P.press('t');
  const at = async (fx, fy) => { const [x, y] = await P.ev(`(()=>{const b=document.querySelector('#world img').getBoundingClientRect(); return [b.x+b.width*${fx}, b.y+b.height*${fy}];})()`); await P.clickAt(x, y); await sleep(250); };
  await at(0.56, 0.9); await at(0.57, 0.65); await at(0.58, 0.4); await at(0.59, 0.15);
  const pts = () => P.ev(`(${E}.S.routes.find(r=>r.id===${E}.S.sel)?.line?.points.length)||0`);
  ok('tracé : 4 points posés, nouvelle voie', await pts() === 4 && await P.ev(`${E}.S.routes.length`) === n0 + 1, String(await pts()));
  await P.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 5, y: 5 }); // hors de tout point
  await P.press('Backspace', 0, 'Backspace');
  ok('Retour arrière : dernier point retiré, tracé en cours', await pts() === 3 && await P.ev(`${E}.S.mode`) === 'draw', String(await pts()));
  await P.press('Escape', 0, 'Escape'); await sleep(300);
  ok('Échap : tracé terminé (3 points gardés)', await P.ev(`${E}.S.mode`) === 'select' && await pts() === 3);
  ok('tracé terminé : une seule étape d\'annulation', await P.ev(`${E}.S.undo.length`) === undo0 + 1, `${undo0} → ${await P.ev(`${E}.S.undo.length`)}`);
  ok('fin du tracé : le curseur est dans le nom de la voie', await P.ev(`document.activeElement && document.activeElement.id==='f-name'`));
  await P.press('z', 2, 'KeyZ'); await sleep(300);
  ok('un Ctrl+Z, curseur dans le nom intact : la voie tracée disparaît', await P.ev(`${E}.S.routes.length`) === n0, String(await P.ev(`${E}.S.routes.length`)));
  // prolonger une voie tracée : Retour arrière pendant le tracé, puis Ctrl+Z rend le tracé d'origine
  await P.ev(`${E}.selectRoute(${r3}.id)`); await sleep(200);
  const orig = await P.ev(`JSON.stringify(${r3}.line.points)`);
  await P.ev(`${E}.setMode('draw', true)`); await sleep(200);
  await at(0.42, 0.05); await at(0.44, 0.02);
  await P.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: 5, y: 5 });
  await P.press('Backspace', 0, 'Backspace');
  await P.press('Escape', 0, 'Escape'); await sleep(200);
  await P.press('z', 2, 'KeyZ'); await sleep(300);
  ok('prolongement annulé d\'un coup : tracé d\'origine', await P.ev(`JSON.stringify(${r3}.line.points)`) === orig);
  // un autre départ : un clic pose son pied, un clic sur un point de la voie la rejoint ; une étape d'annulation
  await P.ev(`${E}.setMode('select'); ${E}.selectRoute(${r3}.id)`); await sleep(200);
  const u0 = await P.ev(`${E}.S.undo.length`);
  await P.ev(`${E}.openStart()`); await sleep(150);
  ok('autre départ : consigne dans le bandeau', /cliquez son pied/.test(await P.ev(`document.querySelector('#f-toolhelp').textContent`)));
  const j1 = await P.ev(`${r3}.line.points[1]`);
  await at(Math.min(0.95, j1[0] + 0.12), 0.97);
  await at(j1[0], j1[1]);
  ok('autre départ : ajouté, il rejoint le point 1', await P.ev(`JSON.stringify((${r3}.line.starts||[]).map(s=>[s.at,s.points.length]))`) === '[[1,1]]', await P.ev(`JSON.stringify(${r3}.line.starts)`));
  ok('autre départ : une étape d\'annulation', await P.ev(`${E}.S.undo.length`) === u0 + 1 && await P.ev(`!${E}.S.startDraw`));
  await P.waitFor(`!!document.querySelector('#ov path.startline') && !!document.querySelector('#ov [data-spt="0:0"]')`);
  ok('autre départ : dessiné, avec son point déplaçable', true);
  const sp = await P.center('#ov circle.spt[data-spt="0:0"]');
  const before = await P.ev(`JSON.stringify(${r3}.line.starts[0].points)`);
  await P.drag(sp[0], sp[1], sp[0] - 30, sp[1] - 10);
  ok('autre départ : son point se déplace', await P.ev(`JSON.stringify(${r3}.line.starts[0].points)`) !== before);
  ok('autre départ : envoyé à l\'enregistrement', await P.ev(`(${E}.payload().routes.find(r=>r.num==='3').line.starts||[]).length`) === 1);
  await P.press('z', 2, 'KeyZ'); await sleep(200); await P.press('z', 2, 'KeyZ'); await sleep(300);
  ok('autre départ : Ctrl+Z le retire', !(await P.ev(`(${r3}.line.starts||[]).length`)));
  // style du tracé (fiche de la voie, « Sur la photo ») : tirets, liseré, épaisseur ; une étape d'annulation par réglage
  await P.ev(`${E}.selectRoute(${r3}.id)`); await sleep(200);
  await P.ev(`(()=>{const d=document.querySelector('#f-onphoto'); if (d && !d.open) d.open = true;})()`); await sleep(300);
  const us = await P.ev(`${E}.S.undo.length`);
  await P.ev(`document.querySelector('#f-ls-dash button[data-dash="dashed"]').click()`); await sleep(200);
  ok('style : tirets enregistrés sur la voie', await P.ev(`JSON.stringify(${E}.payload().routes.find(r=>r.num==='3').line.style)`) === '{"dash":"dashed"}');
  ok('style : tirets dessinés', await P.ev(`!!document.querySelector('#ov [data-line="'+${r3}.id+'"]').getAttribute('stroke-dasharray')`));
  await P.ev(`(()=>{const s=document.querySelector('#f-ls-halo'); s.value='none'; s.dispatchEvent(new Event('change'));})()`); await sleep(200);
  ok('style : sans liseré', await P.ev(`${r3}.line.style.halo`) === 'none');
  ok('style : une étape d\'annulation', await P.ev(`${E}.S.undo.length`) >= us + 1);
  await P.ev(`document.querySelector('#f-ls-dash button[data-dash=""]').click(); (()=>{const s=document.querySelector('#f-ls-halo'); s.value=''; s.dispatchEvent(new Event('change'));})()`); await sleep(200);
  ok('style : « Hérité » partout retire le style', !(await P.ev(`${r3}.line.style`)));
  // à la chaîne : après chaque tracé, l'outil reste actif et passe à la voie suivante sans tracé, puis crée des voies
  await P.ev(`${E}.setMode('select'); ${E}.deselect()`); await sleep(200);
  const [ca, cb] = await P.ev(`(()=>{const ids=[]; for (let i=0;i<2;i++){ ${E}.addRoute(); ids.push(${E}.S.sel); } document.activeElement.blur(); ${E}.deselect(); return ids;})()`);
  await sleep(200);
  await P.press('t'); await sleep(200);
  await P.ev(`document.querySelectorAll('.toast').forEach(t => t.remove())`); // messages de « + Voie » posés sur la barre
  await P.click('#f-drawmore'); await sleep(150);
  await P.ev(`[...document.querySelectorAll('.menu .menuitem')].find(b => /chaîne/.test(b.textContent)).click()`); await sleep(150);
  ok('à la chaîne : case du menu ⋯ de l\'outil Tracer', await P.ev(`${E}.S.chain && drawItems().some(i => /chaîne/.test(i.label) && i.checked)`));
  const nc = await P.ev(`${E}.S.routes.length`), uc = await P.ev(`${E}.S.undo.length`);
  const trace = async fx => { await at(fx, 0.9); await at(fx + 0.01, 0.5); await P.press('Enter', 0, 'Enter'); await sleep(300); };
  await P.ev(`document.querySelectorAll('.toast').forEach(t => t.remove())`); // message de l'interrupteur
  await trace(0.2);
  ok('à la chaîne 1 : voie créée, outil Tracer gardé, voie suivante sans tracé choisie',
    await P.ev(`${E}.S.routes.length`) === nc + 1 && await P.ev(`${E}.S.mode`) === 'draw' && await P.ev(`${E}.S.sel`) === ca, String(await P.ev(`${E}.S.sel`)));
  const help1 = await P.ev(`document.querySelector('#f-toolhelp').textContent`), numA = await P.ev(`${E}.S.routes.find(r=>r.id===${ca}).num`);
  ok('à la chaîne : le bandeau dit la voie créée et celle à tracer', /Voie \S+ créée/.test(help1) && help1.includes('Voie ' + numA), help1);
  ok('à la chaîne : aucun message posé sur la photo', await P.ev(`document.querySelectorAll('.toast').length`) === 0, await P.ev(`[...document.querySelectorAll('.toast')].map(t=>t.textContent).join(' | ')`));
  await trace(0.3);
  ok('à la chaîne 2 : la voie choisie est tracée, la suivante sans tracé est choisie',
    await P.ev(`(${E}.S.routes.find(r=>r.id===${ca}).line?.points.length)||0`) === 2 && await P.ev(`${E}.S.sel`) === cb);
  await trace(0.4);
  ok('à la chaîne 3 : plus de voie sans tracé, le prochain clic créera une voie', await P.ev(`${E}.S.sel`) === null && await P.ev(`${E}.S.mode`) === 'draw');
  ok('à la chaîne : une étape d\'annulation par voie tracée', await P.ev(`${E}.S.undo.length`) === uc + 3, `${uc} → ${await P.ev(`${E}.S.undo.length`)}`);
  await P.press('z', 2, 'KeyZ'); await sleep(300);
  ok('à la chaîne : Ctrl+Z défait le dernier tracé, la chaîne continue',
    !await P.ev(`${E}.S.routes.find(r=>r.id===${cb}).line`) && await P.ev(`${E}.S.mode`) === 'draw');
  await trace(0.45);
  ok('à la chaîne : tracé après Ctrl+Z, toujours une étape par voie', await P.ev(`${E}.S.undo.length`) === uc + 3 && !!await P.ev(`${E}.S.routes.find(r=>r.id===${cb}).line`), String(await P.ev(`${E}.S.undo.length`)));
  await P.press('Escape', 0, 'Escape'); await sleep(200);
  ok('à la chaîne : Échap arrête', await P.ev(`${E}.S.mode`) === 'select');
  await P.ev(`${E}.toggleChain()`);
  // voie choisie : sa dégaine et son nombre de dégaines dans la ligne de la liste
  await P.ev(`${E}.deselect()`); await sleep(200);
  ok('liste : aucune voie marquée « choisie » sans fiche détaillée', await P.ev(`document.querySelectorAll('#routes li .tag.choice').length`) === 0);
  await P.ev(`(${r3}).choice = { draws: 3 }; ${E}.renderAll()`); await sleep(300);
  ok('liste : la voie choisie porte sa dégaine (3 dégaines)', await P.ev(`[...document.querySelectorAll('#routes li .tag.choice')].map(t => t.textContent).join()`) === '◆ 3');
  // nom d'une voie neuve : dans la langue du topo (français), même quand l'interface est en anglais
  await P.ev(`document.cookie = 'croquis-lang=en; path=/'`);
  await P.goto(BASE + '/edit/site/demo/mur-echauffement');
  await P.waitFor(`!!(window.__topoEditor && document.querySelector('#routes'))`); await sleep(800);
  await P.press('f'); await sleep(300);
  await P.press('t');
  await at(0.3, 0.9); await at(0.31, 0.5); await P.press('Enter', 0, 'Enter'); await sleep(300);
  const newName = await P.ev(`(${E}.S.routes.find(r => r.id === ${E}.S.sel) || {}).name`);
  ok('interface anglaise : la voie neuve porte le nom de la langue du topo', newName === 'Nouvelle voie', String(newName));
  await P.ev(`document.cookie = 'croquis-lang=; path=/; max-age=0'`);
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
