// Outil Annoter de l'éditeur de secteur, dans Chromium headless (protocole CDP, sans dépendance).
// Lancé par TestAnnotChromium (annot_chromium_test.go) ; à la main :
//   BASE=http://127.0.0.1:8080 CHROMIUM=chromium TOPO_DIR=<copie de examples/demo> WORK=<dossier vide> node annot_chromium.mjs
// Onglet Annotations ouvert avec l'outil ; liste (plus haute en tête) ; Maj+clic et cadre (Maj+glisser) pour choisir
// plusieurs annotations ; groupe déplacé d'un geste ; Ctrl+D, Ctrl+C / Ctrl+V (d'une photo à l'autre) ; verrou
// (enregistré, plus choisissable sur la photo) ; masquer ; masquer les voies ; aimant sur un nœud de voie ; Ctrl+Z.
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

const E = 'window.__topoEditor';

const PH = `${E}.S.photos.find(p=>p.id===${E}.S.photoId)`;
const AL = `(${PH}.annotations||[])`;
// point normalisé → coordonnées d'écran
const scr = (x, y) => P.ev(`(()=>{const S=${E}.S, st=document.querySelector('#stage').getBoundingClientRect(); return [st.x+S.view.tx+${x}*S.W*S.view.s, st.y+S.view.ty+${y}*S.H*S.view.s];})()`);
const at = async (x, y, mods = 0) => { const [sx, sy] = await scr(x, y); await P.clickAt(sx, sy, mods); };
const dragN = async (x0, y0, x1, y1, mods = 0) => {
  const [a, b] = await scr(x0, y0), [c, d] = await scr(x1, y1);
  await P.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: a, y: b, modifiers: mods });
  await P.send('Input.dispatchMouseEvent', { type: 'mousePressed', x: a, y: b, button: 'left', buttons: 1, clickCount: 1, modifiers: mods });
  for (let i = 1; i <= 8; i++) { await P.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: a + (c - a) * i / 8, y: b + (d - b) * i / 8, button: 'left', buttons: 1, modifiers: mods }); await sleep(15); }
  await P.send('Input.dispatchMouseEvent', { type: 'mouseReleased', x: c, y: d, button: 'left', buttons: 0, clickCount: 1, modifiers: mods }); await sleep(250);
};
// Échap sans sélection quitte l'outil : seulement s'il y a quelque chose à désélectionner
const desel = async () => { if (await P.ev('AN.sels.length')) await P.press('Escape', 0, 'Escape'); };
const sels = () => P.ev('JSON.stringify(AN.sels.slice().sort((a,b)=>a-b))');
let P;
try {
  P = await openTab(1400, 900);
  // sprite des pictos bloqué : un picto se prend même sans son symbole chargé (CI lente : clics passés au travers)
  await P.send('Network.enable'); await P.send('Network.setBlockedURLs', { urls: ['*pictos.svg*'] });
  await P.goto(BASE + '/edit/site/demo/mur-echauffement');
  await P.waitFor(`!!(window.__topoEditor && document.querySelector('#routes'))`); await sleep(1000);
  await P.ev(`${E}.setMode('annot')`); await sleep(300);
  // boîte à outils flottante : ouverte avec l'outil, à la place des choix de la barre
  const tb = () => P.ev(`(()=>{const b=document.querySelector('.annotbox').getBoundingClientRect(), w=document.querySelector('.stagewrap').getBoundingClientRect(); return {x:b.x-w.x, y:b.y-w.y, w:b.width, h:b.height, in:b.left>=w.left&&b.top>=w.top&&b.right<=w.right+1&&b.bottom<=w.bottom+1};})()`);
  ok('boîte à outils : ouverte, choix de la barre retirés', await P.ev(`!document.querySelector('.annotbox').hidden && !document.querySelector('.toolbar .annotbar')`));
  ok('boîte à outils : 7 traits, texte, 3 zones, 16 panneaux et 12 dessins, 8 relais', await P.ev(`['path:','text','zone:','picto:','belay:'].map(k=>document.querySelectorAll('.annotbox [data-tool^="'+k+'"]').length).join()`) === '7,1,3,28,8');
  const pressed = () => P.ev(`[...document.querySelectorAll('.annotbox [aria-pressed="true"]')].map(b=>b.dataset.tool||b.dataset.name).join()`);
  const tool = async t => { await P.click(`.annotbox [data-tool="${t}"]`); await sleep(120); };
  await tool('picto:danger');
  ok('boîte à outils : un seul outil enfoncé', await pressed() === 'picto:danger', await pressed());
  await at(0.7, 0.2);
  await tool('picto:eau'); await at(0.8, 0.2);
  ok('boîte à outils : choisir un autre picto ne change pas celui qu\'on vient de poser', await P.ev(`${AL}.map(a=>a.picto).join()`) === 'danger,eau', await P.ev(`JSON.stringify(${AL})`));
  await tool('zone:teinte'); await at(0.6, 0.6); await at(0.7, 0.6); await at(0.7, 0.7);
  await P.clickText('.annotbox .anfoot button', 'Terminer'); await sleep(150);
  ok('boîte à outils : zone teintée, terminée par son bouton', await P.ev(`${AL}.at(-1).fill`) === 'teinte' && await P.ev(`${AL}.at(-1).points.length`) === 3 && await P.ev('AN.draft') === null);
  await tool('path:fleche'); await at(0.5, 0.8); await at(0.6, 0.8); await P.press('Enter', 0, 'Enter');
  ok('boîte à outils : flèche', await P.ev(`${AL}.at(-1).style`) === 'fleche');
  // terrain et linkup : posés, dessinés, le linkup accroché aux nœuds de deux voies
  await tool('picto:sapin'); await at(0.9, 0.7);
  ok('boîte à outils : sapin', await P.ev(`${AL}.at(-1).picto`) === 'sapin' && await P.ev(`!!document.querySelector('#ov use[href="/_edit/pictos.svg#pic-sapin"]')`));
  const [na, nz] = await P.ev(`['4','5'].map(n=>${E}.S.routes.find(r=>r.num===n).line.points[1])`);
  await tool('path:linkup'); await at(na[0] + 0.004, na[1] + 0.004); await at(nz[0] + 0.004, nz[1] - 0.004); await P.press('Enter', 0, 'Enter');
  const lk = await P.ev(`${AL}.at(-1)`), near = (p, q) => Math.hypot(p[0] - q[0], p[1] - q[1]) < 1e-3;
  ok('boîte à outils : linkup accroché aux deux voies, points ronds', lk.style === 'linkup' && lk.points.length === 2 && near(lk.points[0], na) && near(lk.points[1], nz) && await P.ev(`!!document.querySelector('#ov path[stroke="#8e24aa"][stroke-dasharray^="0.1 "]')`), JSON.stringify([lk, na, nz]));
  const drag = async (dx, dy) => {
    const [x, y] = await P.ev(`(()=>{const r=document.querySelector('.annotboxhead strong').getBoundingClientRect(); return [r.x+10, r.y+r.height/2];})()`);
    await P.send('Input.dispatchMouseEvent', { type: 'mousePressed', x, y, button: 'left', buttons: 1, clickCount: 1 });
    for (let i = 1; i <= 5; i++) await P.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: x + dx * i / 5, y: y + dy * i / 5, button: 'left', buttons: 1 });
    await P.send('Input.dispatchMouseEvent', { type: 'mouseReleased', x: x + dx, y: y + dy, button: 'left', buttons: 0, clickCount: 1 }); await sleep(150);
  };
  const n4 = await P.ev(`${AL}.length`), p0 = await tb();
  await drag(120, 40);
  const p1 = await tb();
  ok('boîte à outils : glissée par son titre, rien de posé', Math.abs(p1.x - p0.x - 120) < 2 && Math.abs(p1.y - p0.y - 40) < 2 && await P.ev(`${AL}.length`) === n4, JSON.stringify([p0, p1]));
  await drag(3000, 3000);
  ok('boîte à outils : ne sort jamais de la photo', (await tb()).in, JSON.stringify(await tb()));
  await P.ev(`${E}.setMode('select')`); await sleep(150);
  ok('boîte à outils : fermée hors de l\'outil Annoter', await P.ev(`document.querySelector('.annotbox').hidden`));
  await P.ev(`${E}.setMode('annot')`); await sleep(150);
  // photo réduite pendant que la boîte est ouverte : elle se ferme, puis revient avec la place
  await P.send('Emulation.setDeviceMetricsOverride', { width: 800, height: 700, deviceScaleFactor: 1, mobile: false }); await sleep(400);
  const shut = await P.ev(`document.querySelector('.annotbox').hidden && !!document.querySelector('.toolbar .annotbar')`);
  await P.send('Emulation.setDeviceMetricsOverride', { width: 1400, height: 900, deviceScaleFactor: 1, mobile: false }); await sleep(400);
  ok('boîte à outils : fermée quand la photo devient petite, rouverte ensuite', shut && await P.ev(`!document.querySelector('.annotbox').hidden`));
  // fermée : la barre reprend ses choix (la suite du parcours passe par elle)
  await P.click('.annotboxhead button'); await sleep(150);
  ok('boîte à outils fermée : la barre reprend ses choix, réglage retenu', await P.ev(`document.querySelector('.annotbox').hidden && !!document.querySelector('.toolbar .annotbar') && localStorage.getItem('topo.edit.annotbox')==='0'`));
  await P.ev(`(()=>{${AL}.length = 0; AN.reset(); AN.fill = 'hachures'; AN.style = 'sentier'; AN.picto = 'interdit'; AN.setKind('path');})()`); await sleep(150);
  ok('outil Annoter : onglet Annotations ouvert', await P.ev(`${E}.S.tab`) === 'annots' && await P.ev(`!!document.querySelector('#f-annots .annotpanel')`));
  // quatre annotations posées à la souris : deux pictos, un texte (boîte « Texte »), un chemin
  await P.click('.annotbar .seg button:nth-child(3)'); await sleep(150);
  await at(0.15, 0.2); await P.press('Escape', 0, 'Escape');
  await at(0.25, 0.2); await P.press('Escape', 0, 'Escape');
  await P.click('.annotbar .seg button:nth-child(1)'); await sleep(150);
  await at(0.1, 0.9); await at(0.3, 0.85); await at(0.45, 0.92); await P.press('Enter', 0, 'Enter');
  ok('trois annotations posées', await P.ev(`${AL}.length`) === 3, String(await P.ev(`${AL}.length`)));
  ok('liste : trois lignes, la dernière posée en tête', await P.ev(`document.querySelectorAll('#f-annots .anitem').length`) === 3 && (await P.ev(`document.querySelector('#f-annots .anitem .anlabel').textContent`)).startsWith('Sentier'));
  ok('menu Ajouter : annotations de la photo comptées', await P.ev(`addItems().some(i => i.label === 'Annotations de la photo (3)')`));
  // Maj+clic : les deux pictos
  await desel();
  await at(0.15, 0.2); await at(0.25, 0.2, 8);
  ok('Maj+clic : deux pictos choisis', await sels() === '[0,1]', await sels());
  // le groupe suit le pointeur
  const before = await P.ev(`JSON.stringify(${AL}.slice(0,2).map(a=>a.at))`);
  await dragN(0.15, 0.2, 0.2, 0.3);
  const moved = await P.ev(`${AL}.slice(0,2).map(a=>a.at)`);
  ok('glisser : les deux pictos déplacés ensemble', Math.abs(moved[0][0] - 0.2) < 0.01 && Math.abs(moved[1][0] - 0.3) < 0.01 && Math.abs(moved[1][1] - 0.3) < 0.01, before + ' → ' + JSON.stringify(moved));
  // Ctrl+D : copies décalées, choisies
  await P.press('d', 2, 'KeyD'); await sleep(200);
  ok('Ctrl+D : deux copies ajoutées et choisies', await P.ev(`${AL}.length`) === 5 && await sels() === '[3,4]', await sels());
  await P.press('z', 2, 'KeyZ'); await sleep(300);
  ok('Ctrl+Z : copies retirées, outil Annoter gardé', await P.ev(`${AL}.length`) === 3 && await P.ev(`${E}.S.mode`) === 'annot');
  // cadre : Maj+glisser sur le fond, autour des pictos
  await desel();
  await dragN(0.1, 0.1, 0.4, 0.4, 8);
  ok('Maj+glisser : cadre autour des deux pictos', await sels() === '[0,1]', await sels());
  // copier, changer de photo, coller
  await P.press('c', 2, 'KeyC');
  const other = await P.ev(`${E}.S.photos.length > 1`);
  if (other) {
    await P.ev(`${E}.setPhoto(${E}.S.photos.find(p=>p.id!==${E}.S.photoId).id)`); await sleep(800);
    await P.ev(`${E}.setMode('annot')`); await sleep(200);
    const n0 = await P.ev(`${AL}.length`);
    await P.press('v', 2, 'KeyV'); await sleep(300);
    ok('Ctrl+V sur une autre photo : deux annotations collées, au même endroit', await P.ev(`${AL}.length`) === n0 + 2 && Math.abs(await P.ev(`${AL}[${n0}].at[0]`) - 0.2) < 0.01);
    await P.press('z', 2, 'KeyZ'); await sleep(300);
    await P.ev(`${E}.setPhoto(${E}.S.photos[0].id)`); await sleep(800);
    await P.ev(`${E}.setMode('annot')`); await sleep(200);
  } else {
    await P.press('v', 2, 'KeyV'); await sleep(300);
    ok('Ctrl+V sur la même photo : copies décalées', await P.ev(`${AL}.length`) === 5 && Math.abs(await P.ev(`${AL}[3].at[0]`) - 0.22) < 0.01);
    await P.press('z', 2, 'KeyZ'); await sleep(300);
  }
  // verrou : se choisit dans la liste mais plus sur la photo ; enregistré
  await desel();
  const lockBtn = `[...document.querySelectorAll('#f-annots .anitem')].at(-1).querySelectorAll('.anicon')[1]`;
  await P.ev(`${lockBtn}.click()`); await sleep(200);
  ok('verrou : posé sur le premier picto', await P.ev(`${AL}[0].locked === true`));
  await at(0.2, 0.3);
  ok('verrou : un clic sur la photo ne le choisit plus', !(await sels()).includes('0'), await sels());
  // masquer : n'est plus dessiné
  await desel();
  const hideBtn = `[...document.querySelectorAll('#f-annots .anitem')].at(-2).querySelectorAll('.anicon')[0]`;
  const marks0 = await P.ev(`document.querySelectorAll('#ov [data-an]').length`);
  await P.ev(`${hideBtn}.click()`); await sleep(200);
  ok('masquer : le second picto n\'est plus dessiné', await P.ev(`document.querySelectorAll('#ov [data-an="1"]').length`) === 0 && marks0 > 0);
  await P.ev(`${hideBtn}.click()`); await sleep(200);
  // masquer les voies
  await P.click('#f-annots .anhead .btn'); await sleep(200);
  ok('masquer les voies depuis le panneau', await P.ev(`${E}.S.hideLines`) === true);
  // les voies seulement : les annotations restent dessinées (ticket 80), dans l'outil Annoter comme en Sélection
  const annNow = () => P.ev(`document.querySelectorAll('#ov [data-an]').length`);
  const tracesNow = () => P.ev(`document.querySelectorAll('#ov [data-badge], #ov [data-gtag]').length`);
  const keptAnnot = await annNow(), noTrace = await tracesNow();
  await P.ev(`${E}.setMode('select')`); await sleep(200);
  const keptSelect = await P.ev(`document.querySelectorAll('#ov .annots').length`);
  await P.ev(`${E}.setMode('annot')`); await sleep(200);
  ok('voies masquées : annotations toujours dessinées, tracés non', keptAnnot === marks0 && noTrace === 0 && keptSelect === 1, JSON.stringify([keptAnnot, marks0, noTrace, keptSelect]));
  await P.click('#f-annots .anhead .btn'); await sleep(200);
  // aimant : un picto lâché près d'un nœud de voie s'y accroche
  const node = await P.ev(`${E}.S.routes.find(r=>r.num==='3').line.points[1]`);
  await P.click('.annotbar .seg button:nth-child(3)'); await sleep(150);
  await at(node[0] + 0.004, node[1] + 0.004);
  const last = await P.ev(`${AL}.at(-1).at`);
  ok('aimant : picto posé sur le nœud de la voie 3', Math.abs(last[0] - node[0]) < 1e-3 && Math.abs(last[1] - node[1]) < 1e-3, JSON.stringify([node, last]));
  // relais posé hors des voies ; couleur d'un chemin au nuancier ; zone teintée
  await desel();
  await P.click('.annotbar .seg button:nth-child(4)'); await sleep(150);
  await P.ev(`(()=>{const s=document.querySelector('.annotbar select'); s.value='arbre'; s.dispatchEvent(new Event('change'));})()`);
  await at(0.6, 0.1);
  ok('relais posé : arbre', await P.ev(`JSON.stringify(${AL}.at(-1))`) === JSON.stringify({ kind: 'belay', belay: 'arbre', at: [0.6, 0.1], size: 1 }), await P.ev(`JSON.stringify(${AL}.at(-1))`));
  ok('relais dessiné par le symbole des relais', await P.ev(`!!document.querySelector('#ov use[href="#bel-arbre"]')`));
  const pathIdx = await P.ev(`${AL}.findIndex(a=>a.kind==='path')`);
  await P.ev(`AN.select(${pathIdx})`); await sleep(150);
  await P.click('#f-annots .answatch[title="vert"]'); await sleep(150);
  ok('nuancier : chemin vert', await P.ev(`${AL}[${pathIdx}].color`) === '#2e7d32');
  await P.ev(`(()=>{const s=[...document.querySelectorAll('#f-annots .anprops select')][0]; s.value='double'; s.dispatchEvent(new Event('change'));})()`); await sleep(150);
  ok('double flèche : deux pointes', await P.ev(`${AL}[${pathIdx}].style`) === 'double' && await P.ev(`document.querySelectorAll('#ov path[fill="#2e7d32"]').length`) === 2);
  // texte : plusieurs lignes, police du thème (liste /api/fonts), italique, alignement, trait de rappel déplacé
  await desel();
  await P.ev(`${PH}.annotations.push({kind:'text', at:[0.5,0.5], text:'Accès', size:1})`);
  const ti = await P.ev(`${AL}.length - 1`);
  await P.ev(`AN.select(${ti})`); await sleep(200);
  await P.ev(`(()=>{const t=document.querySelector('#f-annots .antext'); t.focus(); t.value='Descente\\npar le sentier'; t.dispatchEvent(new Event('input', {bubbles:true}));})()`);
  await P.waitFor(`document.querySelectorAll('#anfonts option').length > 0`);
  ok('liste des polices : celles du thème', await P.ev(`[...document.querySelectorAll('#anfonts option')].some(o=>o.value==='Open Sans' && o.textContent==='thème')`));
  await P.ev(`(()=>{const f=document.querySelector('#f-annots .anprops input[list="anfonts"]'); f.value='Open Sans'; f.dispatchEvent(new Event('change'));})()`); await sleep(200);
  await P.click('#f-annots .anprops button[title="Italique"]'); await sleep(150);
  await P.click('#f-annots .anprops button[title="Gras"]'); await sleep(150);
  await P.ev(`(()=>{const s=document.querySelector('#f-annots .anprops select[aria-label="Fond du texte"]'); s.value='contour'; s.dispatchEvent(new Event('change'));})()`); await sleep(150);
  await P.ev(`(()=>{const c=document.querySelector('#f-annots .anck input'); c.click();})()`); await sleep(200);
  const tx = await P.ev(`JSON.stringify(${AL}[${ti}])`);
  ok('texte : deux lignes, police, italique, sans gras, contour, trait de rappel', /"text":"Descente\\npar le sentier"/.test(tx) && /"font":"Open Sans"/.test(tx) && /"italic":true/.test(tx) && /"weight":"regular"/.test(tx) && /"bg":"contour"/.test(tx) && /"leader":\[0\.56,0\.58\]/.test(tx), tx);
  ok('texte dessiné sur deux lignes, police posée', await P.ev(`[...document.querySelectorAll('#ov g[data-an="${ti}"] text')].map(t=>t.textContent).join('|')`) === 'Descente|par le sentier'
    && (await P.ev(`document.querySelector('#ov g[data-an="${ti}"] text').style.fontFamily`)).includes('Open Sans'));
  await dragN(0.56, 0.58, 0.7, 0.75);
  const ld = await P.ev(`${AL}[${ti}].leader`);
  ok('poignée du trait de rappel déplacée', Math.abs(ld[0] - 0.7) < 0.01 && Math.abs(ld[1] - 0.75) < 0.01, JSON.stringify(ld));
  // enregistrement : verrou écrit dans le YAML
  const secYml = path.join(TOPO_DIR, 'sites', 'demo', 'sectors', '01-mur-echauffement.yaml');
  await P.press('s', 2, 'KeyS');
  await waitFile(secYml, t => /locked: true/.test(t) && /leader:/.test(t) && /style: double/.test(t));
  const yml = fs.readFileSync(secYml, 'utf8');
  ok('YAML : locked: true écrit', /locked: true/.test(yml));
  ok('YAML : texte enrichi écrit', /font: Open Sans/.test(yml) && /italic: true/.test(yml) && /bg: contour/.test(yml) && /leader: \[0\.7, 0\.75\]/.test(yml), yml.slice(yml.indexOf('Descente') - 40, yml.indexOf('Descente') + 260));
  ok('YAML : relais, couleur et style écrits', /kind: belay\n\s+belay: arbre/.test(yml) && /style: double/.test(yml) && /color: '#2e7d32'/.test(yml), yml.slice(yml.indexOf('annotations')));
  // styles enregistrés : le texte choisi devient « Avertissement », partagé par le topo ; un nouveau texte le reçoit
  await P.ev(`AN.select(${ti})`); await sleep(200);
  await P.clickText('#f-annots .anprops button', 'Enregistrer…');
  await P.waitSel('.modal.dlg input');
  await P.ev(`(()=>{const i=document.querySelector('.modal.dlg input'); i.value='Avertissement'; i.dispatchEvent(new Event('input'));})()`);
  await P.click('.modal.dlg .btn.primary');
  await waitFile(path.join(TOPO_DIR, 'topo.yaml'), t => /annot_styles/.test(t));
  // le fichier est écrit avant que la page ait reçu la réponse (style retenu, choisi pour la suite) : on attend son message
  await P.waitFor(`document.body.textContent.includes('Style « Avertissement » enregistré')`);
  const topoYml = fs.readFileSync(path.join(TOPO_DIR, 'topo.yaml'), 'utf8');
  ok('topo.yaml : style enregistré', /annot_styles:\n\s+- \{name: Avertissement, kind: text, font: Open Sans, weight: regular, italic: true, bg: contour\}/.test(topoYml), topoYml);
  await desel();
  await P.ev(`AN.setKind('text')`); await sleep(200);
  await P.waitFor(`document.querySelector('.annotbar select[aria-label^="Style enregistré"]')?.value==='Avertissement'`).catch(() => {});
  ok('barre : style enregistré proposé et choisi', await P.ev(`(()=>{const s=document.querySelector('.annotbar select[aria-label^="Style enregistré"]'); return !!s && s.value==='Avertissement';})()`));
  const n0 = await P.ev(`${AL}.length`);
  await at(0.2, 0.2);
  await P.waitSel('.modal.dlg input');
  await P.ev(`(()=>{const i=document.querySelector('.modal.dlg input'); i.value='Prudence'; i.dispatchEvent(new Event('input'));})()`);
  await P.click('.modal.dlg .btn.primary'); await sleep(300);
  const nt = await P.ev(`JSON.stringify(${AL}[${n0}])`);
  ok('nouveau texte au style enregistré', /"text":"Prudence"/.test(nt) && /"font":"Open Sans"/.test(nt) && /"bg":"contour"/.test(nt) && /"italic":true/.test(nt) && !/leader/.test(nt), nt);
  // le style enregistré est aussi dans la boîte à outils
  await desel(); await P.click('#f-annotbox'); await sleep(150);
  ok('boîte à outils : style enregistré, choisi', await pressed() === 'Avertissement', await pressed());
  await tool('text');
  ok('boîte à outils : « Texte » rend le texte ordinaire', await pressed() === 'text' && await P.ev(`!AN.preset.text`));
  await P.click('.annotbox .antool.wide'); await P.click('.annotboxhead button'); await sleep(150);
  // petit écran : elle cacherait la photo, elle se referme dès l'outil choisi, sans changer le réglage retenu
  await P.send('Emulation.setDeviceMetricsOverride', { width: 390, height: 844, deviceScaleFactor: 1, mobile: false }); await sleep(400);
  ok('téléphone : barre d\'Annoter sans débordement, bouton de la boîte à l\'écran, avec l\'outil choisi', await P.ev(`(()=>{const b=document.querySelector('#f-annotbox'), r=b.getBoundingClientRect(); return document.documentElement.scrollWidth===innerWidth && r.width>40 && r.right<=innerWidth && b.innerText.includes(AN.next().label);})()`), await P.ev(`document.documentElement.scrollWidth+' '+document.querySelector('#f-annotbox').innerText`));
  await P.click('#f-annotbox'); await sleep(150);
  const small0 = await P.ev(`!document.querySelector('.annotbox').hidden`);
  await tool('belay:chaine');
  ok('boîte à outils, petit écran : refermée dès l\'outil choisi', small0 && await P.ev(`document.querySelector('.annotbox').hidden && AN.kind==='belay' && AN.belay==='chaine' && localStorage.getItem('topo.edit.annotbox')==='0'`));
  await P.send('Emulation.setDeviceMetricsOverride', { width: 1400, height: 900, deviceScaleFactor: 1, mobile: false }); await sleep(400);
  // tablette en portrait : tous les boutons de l'en-tête à l'écran
  await P.send('Emulation.setDeviceMetricsOverride', { width: 768, height: 1024, deviceScaleFactor: 1, mobile: false }); await sleep(400);
  ok('tablette : en-tête sans débordement', await P.ev(`document.documentElement.scrollWidth===innerWidth && [...document.querySelectorAll('header button')].every(b=>!b.offsetWidth || b.getBoundingClientRect().right<=innerWidth)`), await P.ev(`document.documentElement.scrollWidth`));
  await P.send('Emulation.setDeviceMetricsOverride', { width: 1400, height: 900, deviceScaleFactor: 1, mobile: false }); await sleep(400);
  await P.ev(`(()=>{AN.preset.text='Avertissement'; AN.setKind('text');})()`); await sleep(150);
  // oublier : la clé quitte topo.yaml
  await P.clickText('.annotbar button', 'Oublier');
  await waitFile(path.join(TOPO_DIR, 'topo.yaml'), t => !/annot_styles/.test(t));
  ok('style oublié', !/annot_styles/.test(fs.readFileSync(path.join(TOPO_DIR, 'topo.yaml'), 'utf8')) && !(await P.ev(`!!document.querySelector('.annotbar select[aria-label^="Style enregistré"]')`)));
  // relais : posé au type de la barre, puis le type choisi dans la barre change le relais posé (choisi), pas seulement le prochain
  await desel();
  await P.ev(`AN.setKind('belay')`); await sleep(200);
  const pickBar = v => P.ev(`(()=>{const s=document.querySelector('.annotbar select'); s.value=${JSON.stringify(v)}; s.dispatchEvent(new Event('change',{bubbles:true})); return s.getAttribute('aria-label');})()`);
  ok('barre Relais : prochain relais', await pickBar('arbre') === 'Prochain relais');
  const nb = await P.ev(`${AL}.length`);
  await at(0.6, 0.3); await sleep(200);
  ok('relais posé au type de la barre, choisi', await P.ev(`${AL}[${nb}]?.belay`) === 'arbre' && await sels() === `[${nb}]`, await P.ev(`JSON.stringify(${AL}[${nb}])`));
  ok('barre : type du relais choisi', await P.ev(`document.querySelector('.annotbar select').getAttribute('aria-label')`) === 'Type du relais choisi');
  await pickBar('moulinette'); await sleep(200);
  ok('barre : le relais choisi change de type', await P.ev(`${AL}[${nb}].belay`) === 'moulinette' && await P.ev(`document.querySelector('#f-annots .anprops select[aria-label="Type de relais"]').value`) === 'moulinette',
    await P.ev(`JSON.stringify(${AL}[${nb}])`));
  await P.press('z', 2, 'KeyZ'); await sleep(300);
  ok('Ctrl+Z : type du relais rétabli', await P.ev(`${AL}[${nb}]?.belay`) === 'arbre', await P.ev(`JSON.stringify(${AL}[${nb}])`));
  await desel();
  await pickBar('rappel'); await sleep(200);
  ok('sans sélection : seul le prochain relais change', await P.ev(`${AL}[${nb}]?.belay`) === 'arbre' && await P.ev('AN.belay') === 'rappel');
  // Texte : la fenêtre s'ouvre pendant l'appui sur la photo ; le curseur doit rester dans son champ
  await desel(); await P.click('.annotbar .seg button:nth-child(2)'); await sleep(150);
  const nText = await P.ev(`${AL}.length`);
  await at(0.8, 0.5); await sleep(300);
  await P.send('Input.insertText', { text: 'Casque !' }); await P.press('Enter', 0, 'Enter'); await sleep(300);
  ok('Texte : on tape dès l\'ouverture de la fenêtre, Entrée pose', await P.ev(`${AL}[${nText}]?.text`) === 'Casque !', await P.ev(`document.activeElement.tagName + ' ' + ${AL}.length`));
  // sans outil : « Ajouter » ouvre l'outil prêt à poser ; toucher une annotation l'ouvre ; « Terminé » en sort
  await P.ev(`${E}.setMode('select'); ${E}.deselect()`); await sleep(200);
  await P.ev(`addItems()[1].row[1].onclick()`); await sleep(200);
  ok('Ajouter › Danger : outil prêt, sans la boîte à outils', await P.ev(`S.mode==='annot' && AN.kind==='picto' && AN.picto==='danger' && document.querySelector('.annotbox').hidden && !document.querySelector('#f-exit').hidden`));
  await P.click('#f-exit'); await sleep(200);
  ok('Terminé : retour aux voies', await P.ev(`S.mode==='select' && S.tab==='routes' && !document.querySelector('#f-new').hidden`));
  const freeAn = await P.ev(`(()=>{ for (const e of document.querySelectorAll('#ov .annots [data-an]')) { const b=e.getBoundingClientRect(), x=b.x+b.width/2, y=b.y+b.height/2, t=document.elementFromPoint(x,y); const h=t && t.closest('[data-an]'); if (h) return [x, y, +h.dataset.an]; } return null; })()`);
  ok('annotations : une est touchable sans outil', !!freeAn);
  if (freeAn) { await P.clickAt(freeAn[0], freeAn[1]); await sleep(300);
    ok('annotation touchée : l\'outil s\'ouvre sur elle', await P.ev(`S.mode==='annot' && AN.sel===${freeAn[2]}`)); }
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
