// Mise en page PDF interactive dans Chromium headless (protocole CDP, sans dépendance).
// Lancé par TestPDFLayoutChromium (pdf_layout_chromium_test.go) ; à la main :
//   BASE=http://127.0.0.1:8080 CHROMIUM=chromium TOPO_DIR=<copie de examples/demo, avec une illustration> WORK=<dossier vide> node pdf_layout_chromium.mjs
// Règle l'illustration du secteur mur-echauffement (six voies) dans le panneau (taille, côté), ouvre « Mise en page PDF… »,
// la glisse sur « Page à part », la ramène avec les voies, puis : largeur (flèches, poignée, curseur), annuler, colonne,
// saut de page « couper ici », « Hors du PDF ». Si SHOTS est défini : captures PNG dans ce dossier.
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
  await P.ev(`window.__topoEditor.showTab('pdf')`);
  // panneau Illustrations : où, taille, côté (mêmes mots que les images des pages)
  const yamlWait = async re => { for (let i = 0; i < 75 && !re.test(readYaml()); i++) await sleep(200); return re.test(readYaml()); };
  const head = () => readYaml().split('routes:')[0];
  const pressed = (scope, cls) => P.ev(`[...document.querySelectorAll('${scope} .${cls} .btn[aria-pressed="true"]')].map(b=>b.dataset.v).join(',')`);
  ok('panneau : avec les voies, curseur à 30 %, à droite', await pressed('#sec-ill', 'f-ill-where') === 'auto' && await P.ev(`!document.querySelector('#sec-ill .f-ill-size')`) &&
    await P.ev(`document.querySelector('#sec-ill .f-ill-wv')?.textContent`) === '30 %' && await pressed('#sec-ill', 'f-ill-side') === 'right');
  await P.ev(`(()=>{const r=document.querySelector('#sec-ill .f-ill-width'); r.value='25'; r.dispatchEvent(new Event('input')); r.dispatchEvent(new Event('change'));})()`);
  ok('curseur du panneau : width 25', await yamlWait(/width: 25\b/), head());
  await P.ev(`document.querySelector('#sec-ill .f-ill-side [data-v="left"]').click()`);
  ok('« À gauche » : side: left', await yamlWait(/side: left/), head());
  await P.ev(`document.querySelector('#sec-ill .f-ill-side [data-v="right"]').click()`);
  ok('« À droite » : clé side retirée', await yamlWait(/^(?![\s\S]*side:)/), head());
  await P.click('#f-pdfblocks');
  const loaded = () => P.waitFor(`!!document.querySelector('.pbpage .pbill') && !document.querySelector('.pbpages.loading')`, 90000);
  await loaded(); await sleep(300);
  ok('mise en page : illustration et voies repérées', await P.ev(`document.querySelectorAll('.pbill').length===1 && document.querySelectorAll('.pbroute').length===6`), await P.ev(`document.querySelector('.pbbody').textContent.length+''`));
  await shot(P, '1-mise-en-page');
  // clic : sélection avec poignées ; les photos ne sont pas sélectionnables
  await P.click('.pbill');
  ok('sélection : poignées aux quatre coins', await P.ev(`document.querySelectorAll('.pbill.sel .pbh').length===4`));
  ok('photos, titre, liste : non déplaçables', await P.ev(`[...document.querySelectorAll('.pbel:not(.pbill)')].every(e=>!e.hasAttribute('tabindex') && e.getAttribute('role')===null)`));
  // glisser sur « Page à part » (bandeau du haut) : page d'illustrations après le secteur
  const [ix, iy] = await P.ev(`(()=>{const f=document.querySelector('.pbill'); f.scrollIntoView({block:'center'}); const b=f.getBoundingClientRect(); return [b.x+b.width/2,b.y+b.height/2];})()`);
  await P.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: ix, y: iy });
  await P.send('Input.dispatchMouseEvent', { type: 'mousePressed', x: ix, y: iy, button: 'left', buttons: 1, clickCount: 1 });
  await P.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: ix + 10, y: iy + 10, button: 'left', buttons: 1 }); await sleep(50);
  ok('glisser : zones d\'accroche (liste, bandeau) et fantôme', await P.ev(`document.querySelectorAll('.listzone').length>=1 && !document.querySelector('.routezone') && document.querySelector('.pbtop').classList.contains('dragging')`));
  const zone = await P.ev(`(()=>{const b=document.querySelector('.pbdock [data-zone="page"]').getBoundingClientRect(); return [b.x+b.width/2,b.y+b.height/2];})()`);
  for (let i = 1; i <= 10; i++) { await P.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: ix + (zone[0] - ix) * i / 10, y: iy + (zone[1] - iy) * i / 10, button: 'left', buttons: 1 }); await sleep(20); }
  await shot(P, '2-glisser');
  await P.send('Input.dispatchMouseEvent', { type: 'mouseReleased', x: zone[0], y: zone[1], button: 'left', buttons: 0, clickCount: 1 });
  await sleep(300); await loaded(); await sleep(300);
  ok('dépôt sur « Page à part » : place page', /place: page/.test(head()) && !/offset|scale|size:/.test(head()), head());
  ok('barre : « Page à part » choisi, sans taille ni côté', await pressed('.pbbar', 'f-ill-where') === 'page' && await P.ev(`!document.querySelector('.pbbar .f-ill-width, .pbbar .f-ill-side')`));
  ok('sélection gardée après rechargement', await P.ev(`!!document.querySelector('.pbill.sel')`));
  await P.click('.pbbar .f-ill-where [data-v="auto"]'); await sleep(300); await loaded(); await sleep(300);
  ok('barre « Avec les voies » : place retirée', !/place:/.test(head()), head());
  await shot(P, '3-avec-les-voies');

  // flèches : largeur −5 % (Petite, 25 -> 20 : personnalisée)
  const wOf = () => +((/width:\s*([0-9]+)/.exec(readYaml()) || [])[1] || 0);
  await P.ev(`document.querySelector('.pbill').focus()`);
  await P.press('ArrowLeft', 0, 'ArrowLeft'); await sleep(200); await loaded(); await sleep(300);
  ok('flèche gauche : largeur 20 %, curseur à jour', wOf() === 20 && await P.ev(`document.querySelector('.pbbar .f-ill-width')?.value`) === '20', String(wOf()));

  // poignée de coin : largeur réduite
  const hd = await P.ev(`(()=>{const h=document.querySelector('.pbill.sel .pbh-se'); h.scrollIntoView({block:'center'}); const b=h.getBoundingClientRect(); const f=document.querySelector('.pbill').getBoundingClientRect(); return [b.x+b.width/2,b.y+b.height/2,f.x+f.width/2,f.y+f.height/2];})()`);
  await P.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: hd[0], y: hd[1] });
  await P.send('Input.dispatchMouseEvent', { type: 'mousePressed', x: hd[0], y: hd[1], button: 'left', buttons: 1, clickCount: 1 });
  const dx = hd[0] - hd[2], dy = hd[1] - hd[3];
  for (let i = 1; i <= 6; i++) { await P.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: hd[2] + dx * (1 - 0.1 * i), y: hd[3] + dy * (1 - 0.1 * i), button: 'left', buttons: 1 }); await sleep(20); }
  await P.send('Input.dispatchMouseEvent', { type: 'mouseReleased', x: hd[2] + dx * 0.4, y: hd[3] + dy * 0.4, button: 'left', buttons: 0, clickCount: 1 });
  await sleep(300); await loaded(); await sleep(300);
  ok('poignée de coin : largeur réduite (10 à 19 %)', wOf() >= 10 && wOf() <= 19, String(wOf()));
  // annuler : la largeur d'avant la poignée revient
  await P.click('.f-pb-undo'); await sleep(300); await loaded(); await sleep(300);
  ok('Annuler : largeur 20 % rétablie', wOf() === 20, String(wOf()));

  // curseur de la barre : 35 %
  await P.ev(`(()=>{const r=document.querySelector('.pbbar .f-ill-width'); r.value='35'; r.dispatchEvent(new Event('input')); r.dispatchEvent(new Event('change'));})()`);
  await sleep(300); await loaded(); await sleep(300);
  ok('curseur : largeur 35 %', wOf() === 35 && await P.ev(`document.querySelector('.pbbar .f-ill-wv')?.textContent`) === '35 %', String(wOf()));
  // curseur sur une colonne (aimant de 42 à 54 %) : clé width retirée, le défaut, dit « colonne »
  await P.ev(`(()=>{const r=document.querySelector('.pbbar .f-ill-width'); r.value='48'; r.dispatchEvent(new Event('input')); r.dispatchEvent(new Event('change'));})()`);
  await sleep(300); await loaded(); await sleep(300);
  ok('curseur à 48 % : une colonne, width retiré', !/width:/.test(head()) && await P.ev(`document.querySelector('.pbbar .f-ill-wv')?.textContent`) === 'colonne', head());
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

  // « Hors du PDF » par la barre
  await P.click('.pbbar .f-ill-where [data-v="none"]');
  await sleep(300); await P.waitFor(`!!document.querySelector('.pbpage') && !document.querySelector('.pbpages.loading') && !document.querySelector('.pbill')`, 90000); await sleep(300);
  ok('« Hors du PDF » : place none, illustration dans le plateau', /place: none/.test(readYaml()) && await P.ev(`document.querySelectorAll('.pbchip').length===1 && document.querySelectorAll('.pbill').length===0`));
  await P.send('Input.dispatchKeyEvent', { type: 'rawKeyDown', key: 'Escape', code: 'Escape', windowsVirtualKeyCode: 27 });
  await P.send('Input.dispatchKeyEvent', { type: 'keyUp', key: 'Escape', code: 'Escape', windowsVirtualKeyCode: 27 });
  await sleep(200);
  ok('Échap ferme la fenêtre', await P.ev(`!document.querySelector('.modal.pb')`));
  // panneau Illustrations : même choix, sans taille ni côté, ni menu ni curseur ; « Voir dans l'aperçu » ouvre la fenêtre avec l'illustration choisie
  ok('panneau Illustrations : « Hors du PDF », sans taille ni côté', await pressed('#sec-ill', 'f-ill-where') === 'none' && await P.ev(`(()=>{const it=document.querySelector('#sec-ill .item'); return !it.querySelector('.f-ill-width, .f-ill-side, select');})()`),
    await P.ev(`document.querySelector('#sec-ill .item')?.textContent||''`));
  await P.ev(`document.querySelector('#sec-ill .f-ill-place').click()`);
  await P.waitFor(`!!document.querySelector('.pbpage') && !document.querySelector('.pbpages.loading')`, 90000); await sleep(300);
  ok('« Voir dans l\'aperçu » : illustration choisie à l\'ouverture', await P.ev(`!!document.querySelector('.pbchip.sel, .pbill.sel') && /Illustration 1/.test(document.querySelector('.pbsel')?.textContent||'')`));
  await P.send('Input.dispatchKeyEvent', { type: 'rawKeyDown', key: 'Escape', code: 'Escape', windowsVirtualKeyCode: 27 });
  await P.send('Input.dispatchKeyEvent', { type: 'keyUp', key: 'Escape', code: 'Escape', windowsVirtualKeyCode: 27 });
  await sleep(200);
  ok('aucune erreur console', P.errs.length === 0, JSON.stringify(P.errs));
  // coins des illustrations : lien du panneau Illustrations vers Apparence, réglage et « Comme les photos »
  const look = await P.ev(`document.querySelector('#sec-ill .f-ill-look a')?.getAttribute('href')||''`);
  ok('panneau Illustrations : lien vers Apparence', /_apparence$|\/_theme$/.test(look), look);
  await P.goto(BASE + look);
  await P.waitFor(`!!document.querySelector('#pdf-illustration_corners')`, 30000);
  ok('Apparence : « Coins des illustrations » carrés par défaut', await P.ev(`document.querySelector('#pdf-illustration_corners').value==='0'`));
  await P.ev(`document.querySelector('#pdf-ill-like-photos').click()`); await sleep(300);
  ok('« Comme les photos » : même rayon que les photos', await P.ev(`document.querySelector('#pdf-illustration_corners').value===document.querySelector('#pdf-corners').value && document.querySelector('#pdf-corners').value!=='0'`),
    await P.ev(`document.querySelector('#pdf-illustration_corners').value+' / '+document.querySelector('#pdf-corners').value`));
  ok('Apparence : aucune erreur console', P.errs.length === 0, JSON.stringify(P.errs));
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
