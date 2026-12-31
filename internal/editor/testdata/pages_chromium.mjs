// Parcours de l'éditeur dans Chromium headless (protocole CDP, sans dépendance : WebSocket de Node).
// Lancé par TestEditorPagesChromium (pages_chromium_test.go) ; à la main :
//   BASE=http://127.0.0.1:8080 CHROMIUM=chromium TOPO_DIR=<copie de examples/demo> WORK=<dossier vide> node pages_chromium.mjs
// 1. chaque page de l'éditeur se charge sans erreur ni exception dans la console ;
// 2. parcours scripté sur un secteur : sélection, relais, départ commun, point déplacé, longueur ajoutée,
//    annuler / rétablir, enregistrement automatique (le YAML est réécrit) ;
// 3. prolonger un tracé : point ajouté au pied (indices décalés, annulable), au sommet, refus au pied d'une voie à départ commun,
//    bouton « Prolonger depuis le pied », Maj+clic près du premier et du dernier segment.
// 4. l'outil Tracer crée la voie : sans dialogue, numéro suivant, nom prêt à saisir, « Numéroter N (à sa place) »,
//    annulation, point seul + Échap sans voie fantôme ;
// 5. saisie rapide dans la liste : nom, Entrée (voie suivante, nouvelle voie), annulation.
// 6. « Choisir sur la carte… » (page du site) : tuiles interceptées (aucun accès réseau), repère, parking enregistré.
// 7. onglet « Pages » d'un site : pleine largeur, enregistrement automatique, Ctrl+S, conflit sans perte de texte,
//    changement de page, ordre, plein écran, aperçu PDF de la page seule, suppression ; onglet « Pages » du topo :
//    l'introduction en tête, comme une page. Éditeur visuel (frappes réelles, boutons) puis mode avancé (Markdown).
// 8. site en construction : case de la fiche du site (draft dans site.yaml).
// Sortie : une ligne OK/ECHEC par vérification, puis (SHOW_YAML=1) le YAML final, pour comparer deux versions du code.
import fs from 'node:fs';
import path from 'node:path';
import { spawn } from 'node:child_process';

const { BASE, CHROMIUM = 'chromium', TOPO_DIR, WORK } = process.env;
if (!BASE || !TOPO_DIR || !WORK) { console.error('BASE, TOPO_DIR et WORK sont obligatoires'); process.exit(2); }
// PNG 1 × 1 gris : tuile de carte de remplacement
const PNG1 = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAAAAAA6fptVAAAACklEQVR4nGO4BwAAzgDNh4GmLwAAAABJRU5ErkJggg==';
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
    // tuiles de la carte (tile.openstreetmap.org) : interceptées, jamais demandées au réseau
    else if (d.method === 'Fetch.requestPaused') { tiles.push(d.params.request.url); send('Fetch.fulfillRequest', { requestId: d.params.requestId, responseCode: 200, responseHeaders: [{ name: 'Content-Type', value: 'image/png' }], body: PNG1 }); }
  };
  const tiles = [];
  const send = (method, params = {}) => new Promise((res, rej) => { const i = ++id; pend.set(i, d => d.error ? rej(new Error(method + ' ' + JSON.stringify(d.error))) : res(d.result)); ws.send(JSON.stringify({ id: i, method, params })); });
  const ev = async expr => { const r = await send('Runtime.evaluate', { expression: expr, awaitPromise: true, returnByValue: true }); if (r.exceptionDetails) throw new Error(JSON.stringify(r.exceptionDetails.exception?.description || r.exceptionDetails)); return r.result.value; };
  const waitFor = async (expr, ms = 15000) => { const t = Date.now(); let last; while (Date.now() - t < ms) { try { if (await ev(expr)) return true; } catch (e) { last = e; } await sleep(100); } throw new Error('délai dépassé : ' + expr + (last ? ' ' + last.message : '')); };
  await send('Page.enable'); await send('Runtime.enable'); await send('Log.enable');
  // requêtes en cours (fetch), pour settle()
  await send('Page.addScriptToEvaluateOnNewDocument', { source: `(() => { window.__inflight = 0; const f = window.fetch;
    window.fetch = function () { window.__inflight++; const r = f.apply(this, arguments); const done = () => { window.__inflight--; }; r.then(done, done); return r; }; })()` });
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
    const vk = { Enter: 13, Escape: 27, Backspace: 8, Tab: 9, ArrowUp: 38, ArrowDown: 40, ArrowLeft: 37, ArrowRight: 39 }[key] || key.toUpperCase().charCodeAt(0);
    const text = key === 'Enter' && !mods ? '\r' : key.length === 1 && !(mods & 2) ? key : undefined;
    await send('Input.dispatchKeyEvent', { type: text ? 'keyDown' : 'rawKeyDown', key, code: code || key, modifiers: mods, windowsVirtualKeyCode: vk, text });
    await send('Input.dispatchKeyEvent', { type: 'keyUp', key, code: code || key, modifiers: mods, windowsVirtualKeyCode: vk });
    await sleep(150);
  };
  // page au repos : aucune requête en cours, rien en attente d'enregistrement (indicateur d'état), et ce pendant
  // `quiet` ms ; remplace les pauses fixes qui couvraient le délai d'enregistrement automatique (~1 s) et les chargements
  const settle = async (quiet = 250, ms = 15000) => {
    const busy = `(window.__inflight || 0) > 0 || !!document.querySelector('.status.dirty, .status.busy') || document.readyState !== 'complete'`;
    const t = Date.now(); let calm = 0;
    await sleep(50);
    while (Date.now() - t < ms) {
      let b = true; try { b = await ev(busy); } catch (e) { /* navigation en cours */ }
      if (b) calm = 0; else if (!calm) calm = Date.now(); else if (Date.now() - calm >= quiet) return;
      await sleep(50);
    }
    throw new Error('page jamais au repos (' + ms + ' ms) : ' + await ev(`(document.querySelector('.status') || {}).textContent`));
  };
  const goto = async url => { errs.length = 0; await send('Page.navigate', { url }); await sleep(300); };
  return { tiles, ev, send, waitFor, settle, click, clickAt, drag, press, goto, errs, center, close: async () => { try { await fetch(`http://127.0.0.1:${port}/json/close/${tab.id}`); } catch (e) { /* ignoré */ } } };
}

const sector = path.join(TOPO_DIR, 'sites/demo/sectors/01-mur-echauffement.yaml');
let P;
try {
  P = await openTab();
  const ws = await (await fetch(BASE + '/api/workspace')).json();
  const topo = ws.topos[0].slug;

  // ----- 1. chaque page se charge sans erreur -----
  const pages = [
    ['/edit', 'topos'], ['/edit/sites', 'sites'], ['/edit/topo/' + topo, 'topo'], ['/edit/topo/' + topo + '/_infos', 'topo : informations'],
    ['/edit/topo/' + topo + '/_apparence', 'topo : apparence'], ['/edit/topo/' + topo + '/_pages', 'topo : pages'], ['/edit/site/demo/_pages', 'site : pages'], ['/edit/site/demo', 'site'], ['/edit/site/demo/_infos', 'site : informations'],
    ['/edit/site/demo/mur-echauffement', 'secteur 1'], ['/edit/site/demo/pilier-vigie', 'secteur 2'],
    ['/edit/_topo', 'ancienne adresse topo'], ['/edit/mur-echauffement', 'ancienne adresse secteur'],
  ];
  for (const [url, label] of pages) {
    await P.goto(BASE + url);
    let shell = true;
    try { await P.waitFor(`!!document.querySelector('#app .shell, #app #stage')`); } catch (e) { shell = false; }
    await P.settle();
    const info = shell ? await P.ev(`JSON.stringify({ path: location.pathname, h1: (document.querySelector('h1')||{}).textContent||'', ctl: document.querySelectorAll('#app button, #app a[href], #app input, #app select, #app textarea').length })`) : '';
    ok('page ' + label + ' (' + url + ')', shell && P.errs.length === 0, shell ? info : 'pas de page : ' + JSON.stringify(P.errs));
    if (P.errs.length) console.log('      ' + JSON.stringify(P.errs));
  }
  // pages d'erreur : l'erreur réseau 404 attendue est ignorée, pas les exceptions
  for (const url of ['/edit/site/nope', '/edit/site/demo/inconnu']) {
    await P.goto(BASE + url);
    await P.waitFor(`document.querySelector('#app').children.length>0`); await sleep(500);
    const bad = P.errs.filter(e => !/Failed to load resource|404/.test(e));
    ok('page d\'erreur ' + url, bad.length === 0, JSON.stringify(bad));
  }

  // ----- 2. parcours scripté -----
  await P.goto(BASE + '/edit/site/demo/mur-echauffement');
  await P.waitFor(`document.querySelectorAll('#routes li').length===6`); await P.settle();
  const ptPos = i => P.ev(`(()=>{const e=document.querySelector('#ov [data-pt="${i}"]'); if(!e) return null; const b=e.getBoundingClientRect(); return [b.x+b.width/2,b.y+b.height/2];})()`);
  const orig = fs.readFileSync(sector, 'utf8');

  // la fiche d'une voie remplace la liste : « Toutes les voies » y ramène
  // ouvre un menu et touche une de ses lignes
  const menuPick = async (btn, label) => { await P.click(btn); await sleep(150); await P.ev(`[...document.querySelectorAll('.menu .menuitem')].find(b => b.querySelector('.mlabel').textContent === ${JSON.stringify(label)}).click()`); };
  const pick = async n => { if (await P.ev(`!!document.querySelector('#f-back')`)) { await P.click('#f-back'); await sleep(300); } await P.click('#routes li:nth-child(' + n + ')'); await sleep(400); };

  // relais sur la voie 5 (point 2), puis retour à l'outil Sélection
  await pick(5);
  await P.ev(`setMode('belay')`); await sleep(200);
  const [bx, by] = await ptPos(2);
  await P.clickAt(bx, by); await sleep(500);
  ok('outil Relais : menu « Relais de la voie » masqué (le menu Type suffit)', await P.ev(`(()=>{const b=document.querySelector('#f-relaymenu'); return !!b && b.getClientRects().length===0 && !!document.querySelector('.toolbar .belaymenu')?.getClientRects().length;})()`));
  await P.ev(`setMode('select')`); await sleep(200);
  ok('menu « Relais de la voie » : texte à côté de l\'icône', await P.ev(`document.querySelector('#f-relaymenu .lb')?.textContent`) === 'Relais');
  ok('relais posé sur la voie 5', await P.ev(`document.querySelectorAll('#ov use').length`) > 0);
  // relais de la voie : menu Relais de la barre, qui les liste tous sans choisir de point (intermédiaire puis sommet)
  ok('barre : bouton Relais visible', await P.ev(`(()=>{const b=document.querySelector('.toolbar #f-relaymenu'); return !!b && b.getClientRects().length>0 && /relais/i.test(b.getAttribute('aria-label'));})()`));
  await P.ev(`document.querySelector('#f-relaymenu').click()`); await sleep(200);
  const relTxt = await P.ev(`[...document.querySelectorAll('.menu .menuitem.belayrow')].map(b=>b.textContent).join('|') + ' #menus=' + document.querySelectorAll('.menu').length`);
  ok('menu Relais : Relais 1 puis Sommet', /^▸?Relais 1[^|]*\|▸?Sommet[^|]* #/.test(relTxt), relTxt);
  await P.press('Escape', 0, 'Escape'); await sleep(150);
  // relais choisi sur la photo : le bouton le nomme, son groupe s'ouvre ; changer son type
  await P.clickAt(bx, by); await sleep(300);
  ok('relais choisi : nommé sur le bouton Relais', await P.ev(`/Relais 1 :/.test(document.querySelector('#f-relaymenu').getAttribute('aria-label'))`));
  await P.ev(`document.querySelector('#f-relaymenu').click()`); await sleep(200);
  const bt = await P.ev(`(()=>{const g=document.querySelector('.menu .menugroup:not([hidden])'); const b=[...g.querySelectorAll('.menuitem')][1]; b.click(); return S.belayTypes[0].id;})()`); await sleep(200);
  ok('relais : type changé depuis le menu Relais', await P.ev(`(()=>{const r=S.routes.find(x=>x.id===S.sel), l=r.line; return l.belays.some(b=>b.at===2 && b.type===${JSON.stringify(bt)});})()`));

  // voie 6 : départ commun avec le relais de la voie 5
  await pick(6);
  ok('carte Départ hors de « Grande voie »', await P.ev(`!!document.querySelector('#f-startcard') && !document.querySelector('#f-bigwall #f-startcard')`));
  await P.ev(`document.querySelector('#f-startcard').open = true`); await sleep(100);
  await P.click('#f-start-other'); await P.settle();
  const hasFrom = await P.ev(`(()=>{const s=document.querySelector('#f-from-route'); if(!s) return !!document.querySelector('#f-from'); const o=[...s.options].find(o=>/^5 ·/.test(o.textContent)); if(!o) return false; s.value=o.value; s.dispatchEvent(new Event('change',{bubbles:true})); return true;})()`); await P.settle();
  ok('départ commun proposé', hasFrom);
  if (hasFrom) {
    await P.ev(`(()=>{const s=document.querySelector('#f-from'); const o=[...s.options].find(o=>/^relais/.test(o.textContent)); if(o){s.value=o.value; s.dispatchEvent(new Event('change',{bubbles:true}));}})()`); await P.settle();
    ok('départ commun choisi', await P.ev(`!!document.querySelector('#f-from-note') && /voie 5 · relais 1/.test(document.querySelector('#f-start-sum').textContent)`));
  }

  // ajouter une longueur à la voie 6
  if (await P.ev(`!document.querySelector('#f-bigwall').open`)) await P.click('#f-bigwall > summary');
  await sleep(200);
  await P.click('#f-pitch-add'); await P.settle();
  const gw = await P.ev(`(() => { const i = document.querySelector('.f-pitch-grade'), w = Math.round(i.getBoundingClientRect().width), v = i.value; i.value = '6c+/7a'; const r = [w, i.scrollWidth, i.clientWidth]; i.value = v; return r; })()`);
  ok('grande voie : la case de cotation d\'une longueur garde la place de « 6c+/7a »', gw[0] > 0 && gw[1] <= gw[2], gw.join());
  const cards = () => P.ev(`document.querySelectorAll('.bwcard').length`);
  const c1 = await cards();
  ok('longueur ajoutée', c1 >= 1, String(c1));

  // déplacer un point de la voie 1
  await pick(1);
  const p1 = await ptPos(1);
  await P.drag(p1[0], p1[1], p1[0] + 24, p1[1] + 12); await sleep(400);
  const p2 = await ptPos(1);
  ok('point déplacé', !!p2 && Math.abs(p2[0] - p1[0]) > 10, JSON.stringify([p1, p2]));

  // annuler (point, puis longueur, ...) et rétablir
  await P.ev(`document.activeElement && document.activeElement.blur()`);
  await P.press('z', 2, 'KeyZ'); await sleep(300);
  const p3 = await ptPos(1);
  ok('annuler : point revenu', !!p3 && Math.abs(p3[0] - p1[0]) < 3, JSON.stringify(p3));
  await P.press('y', 2, 'KeyY'); await sleep(300);
  const p4 = await ptPos(1);
  ok('rétablir : point redéplacé', !!p4 && Math.abs(p4[0] - p2[0]) < 3, JSON.stringify(p4));

  // enregistrement automatique : le YAML est réécrit avec les trois modifications
  let yaml = orig;
  for (let i = 0; i < 100 && yaml === orig; i++) { await sleep(200); yaml = fs.readFileSync(sector, 'utf8'); }
  await P.settle();
  yaml = fs.readFileSync(sector, 'utf8');
  ok('autosave : YAML réécrit', yaml !== orig);
  ok('autosave : point déplacé écrit', !/points: \[\[0\.10, 0\.88\], \[0\.11, 0\.65\]/.test(yaml) && /^\s+name: Première marche/m.test(yaml));
  ok('autosave : relais écrit', /belays:/.test(yaml));
  ok('autosave : départ commun écrit', !hasFrom || /from:/.test(yaml));
  ok('autosave : longueur écrite', /pitches:/.test(yaml));

  // ----- 3. prolonger un tracé : au pied, au sommet, au milieu -----
  // le YAML d'une voie : points, relais (at) et nœuds (at), relus dans le fichier enregistré
  const routeYaml = (y, num) => { const m = y.match(new RegExp('\\n  - num: "' + num + '"[\\s\\S]*?(?=\\n  - num: |$)')); return m ? m[0] : ''; };
  const ptsOf = blk => { const m = blk.match(/points: (\[\[.*\]\])/); return m ? JSON.parse(m[1]) : null; };
  // relais : `belays: [2, {at: 5, type: rappel}]` ; nœuds : `nodes: [{at: 1, ...}]`
  const ats = blk => { const m = blk.match(/belays: \[(.*)\]/); return m ? [...m[1].matchAll(/\{at: (\d+)|(?:^|, )(\d+)(?=,|$)/g)].map(x => +(x[1] ?? x[2])) : []; };
  const nodeAts = blk => [...(blk.split('nodes:')[1] || '').matchAll(/\{at: (\d+)/g)].map(m => +m[1]);
  // les nombres sont réécrits sans zéro final (0.70 -> 0.7) : on compare les valeurs, pas le texte
  const norm = y => y.replace(/-?\d+\.\d+/g, n => String(+n));
  // attend que le fichier change pour la voie num (autosave), puis rend son bloc
  const waitRoute = async (num, before) => { let y; for (let i = 0; i < 80; i++) { await sleep(200); y = routeYaml(fs.readFileSync(sector, 'utf8'), num); if (norm(y) !== norm(before)) break; } await sleep(300); return routeYaml(fs.readFileSync(sector, 'utf8'), num); };
  const undo = async () => { await P.ev(`document.activeElement && document.activeElement.blur()`); await P.press('z', 2, 'KeyZ'); await sleep(300); };
  const toastTxt = () => P.ev(`[...document.querySelectorAll('.toast')].map(t=>t.textContent).join(' | ')`);
  const nPts = num => P.ev(`S.routes.find(r=>r.num==='${num}').line.points.length`);

  // un nœud lisse (touche N) sur le point 1 de la voie 5 : il doit glisser lui aussi
  await pick(5);
  await P.ev(`setMode('select')`); await sleep(200);
  const n1 = await ptPos(1);
  await P.clickAt(n1[0], n1[1]); await sleep(300);
  await P.press('n'); await sleep(300);
  await P.settle();
  const base5 = routeYaml(fs.readFileSync(sector, 'utf8'), '5'), pts5 = ptsOf(base5);
  ok('voie 5 : relais sur le point 2 avant le test', pts5 && pts5.length === 4 && ats(base5).includes(2) && nodeAts(base5).join() === '1', JSON.stringify([ats(base5), nodeAts(base5)]));

  // pied : outil Tracer, clic sous le pied (loin de la courbe) -> nouveau premier point, relais décalés
  await pick(5);
  await P.ev('startDraw(selRoute())'); await sleep(200); // le bouton Tracer partirait d'une voie neuve
  const f0 = await ptPos(0);
  // (de côté : sous le pied se trouve la pastille, qui prendrait le clic)
  await P.send('Input.dispatchMouseEvent', { type: 'mouseMoved', x: f0[0] + 30, y: f0[1] + 12 }); await sleep(400);
  const ghost = await P.ev(`(()=>{const l=[...document.querySelectorAll('#ov line')].find(x=>x.getAttribute('stroke-dasharray')); const r=S.routes.find(r=>r.num==='5').line.points[0]; return l ? Math.hypot(l.getAttribute('x1')-r[0]*S.W, l.getAttribute('y1')-r[1]*S.H) : null;})()`);
  ok('pied : le trait provisoire part du pied', ghost !== null && ghost < 1, String(ghost));
  await P.clickAt(f0[0] + 30, f0[1] + 12); await sleep(400);
  let b = await waitRoute('5', base5), np = ptsOf(b);
  ok('pied : 5 points, nouveau premier point sous l\'ancien pied', np && np.length === 5 && np[1][0] === pts5[0][0] && np[1][1] === pts5[0][1] && np[0][1] > pts5[0][1], JSON.stringify(np));
  ok('pied : relais décalé (at 2 -> 3)', ats(b).includes(3) && !ats(b).includes(2), JSON.stringify(ats(b)));
  ok('pied : nœud décalé (at 1 -> 2)', nodeAts(b).join() === '2', JSON.stringify(nodeAts(b)));
  ok('pied : le nouveau point est sélectionné', await P.ev(`S.selPt === 0`));
  const base5b = b;

  // annuler : YAML d'origine
  await undo();
  b = await waitRoute('5', base5b);
  ok('pied : annuler rend le YAML d\'origine', norm(b) === norm(base5), norm(b) === norm(base5) ? '' : JSON.stringify([base5, b]));
  await P.press('y', 2, 'KeyY'); // rétablir puis ré-annuler : l'historique tient
  b = await waitRoute('5', base5);
  ok('pied : rétablir', ptsOf(b) && ptsOf(b).length === 5 && ats(b).includes(3));
  await undo();
  b = await waitRoute('5', base5b);
  ok('pied : ré-annuler', norm(b) === norm(base5));

  // le nom écrit sur le tracé reste au même endroit (mesuré sur le chemin affiché, calculé par le serveur)
  const nameSpot = () => P.ev(`(()=>{const r=selRoute(), p=[...document.querySelectorAll('#ov path[data-line]')].find(e=>e.dataset.line===String(r.id)), q=p.getPointAtLength(p.getTotalLength()*r.line.name_at); return [q.x,q.y,p.getTotalLength()];})()`);
  await P.ev(`(()=>{const l=selRoute().line; l.name=true; l.name_at=0.6; scheduleSvg();})()`); await sleep(300); await P.settle();
  const nm0 = await nameSpot();
  await P.clickAt(f0[0] + 30, f0[1] + 12); await sleep(300); await P.settle();
  const nm1 = await nameSpot(), slip = Math.hypot(nm1[0] - nm0[0], nm1[1] - nm0[1]);
  ok('pied : le nom ne glisse pas', await nPts('5') === 5 && slip < nm0[2] * 0.002, slip.toFixed(2) + ' px');
  await undo(); await P.ev(`(()=>{const l=selRoute().line; l.name=false; delete l.name_at; scheduleSvg(); updateStatus();})()`);
  await waitRoute('5', base5b);

  // sommet : clic au-dessus du dernier point -> 5 points, relais intact
  const t0 = await ptPos(3);
  await P.clickAt(t0[0] + 4, t0[1] - 26); await sleep(400);
  b = await waitRoute('5', base5); np = ptsOf(b);
  ok('sommet : 5 points, ancien sommet gardé', np && np.length === 5 && np[3][0] === pts5[3][0] && np[3][1] === pts5[3][1] && np[4][1] < pts5[3][1], JSON.stringify(np));
  ok('sommet : relais non décalé', ats(b).includes(2) && !ats(b).includes(3), JSON.stringify(ats(b)));
  const bTop = b;
  await undo();
  b = await waitRoute('5', bTop);
  ok('sommet : annuler rend le YAML d\'origine', norm(b) === norm(base5));

  // bouton « Prolonger depuis le pied » : nœud du pied sélectionné (outil Sélection)
  await P.ev(`setMode('select')`); await sleep(200);
  const f1 = await ptPos(0);
  await P.clickAt(f1[0], f1[1]); await sleep(300);
  const btn = await P.ev(`(()=>{const b=document.querySelector('#f-extend'); return b && !b.hidden ? b.textContent : null;})()`);
  ok('bouton : « Prolonger depuis le pied » proposé sur le premier nœud', !!btn && /pied/.test(btn), String(btn));
  await P.click('#f-extend'); await sleep(300);
  ok('bouton : passe en Tracer depuis le pied', await P.ev(`S.mode==='draw' && S.extendEnd==='foot'`));
  await P.press('Escape'); await sleep(200);
  ok('bouton : Échap quitte le mode', await P.ev(`S.mode==='select' && S.extendEnd===null`));
  await P.clickAt(f1[0], f1[1]); await sleep(300); // nœud déjà choisi : on se replace au sommet
  const t1 = await ptPos(3);
  await P.clickAt(t1[0], t1[1]); await sleep(300);
  const btn2 = await P.ev(`(()=>{const b=document.querySelector('#f-extend'); return b && !b.hidden ? b.textContent : null;})()`);
  ok('bouton : « Prolonger depuis le sommet » sur le dernier nœud', !!btn2 && /sommet/.test(btn2), String(btn2));
  const mid = await ptPos(1);
  await P.clickAt(mid[0], mid[1]); await sleep(300);
  ok('bouton : absent sur un nœud intérieur', await P.ev(`document.querySelector('#f-extend').hidden`));

  // Maj+clic au milieu, près du premier puis du dernier segment (outil Sélection)
  const q = [await ptPos(0), await ptPos(1), await ptPos(2), await ptPos(3)];
  const on = (a, c, t) => [a[0] + (c[0] - a[0]) * t, a[1] + (c[1] - a[1]) * t];
  const m0 = on(q[0], q[1], 0.18);
  await P.clickAt(m0[0], m0[1], 8); await sleep(500);
  ok('Maj+clic près du pied : point inséré en 2e position', await nPts('5') === 5 && await P.ev(`S.selPt === 1`));
  await undo();
  const q2 = [await ptPos(0), await ptPos(1), await ptPos(2), await ptPos(3)];
  const m1 = on(q2[2], q2[3], 0.82);
  await P.clickAt(m1[0], m1[1], 8); await sleep(500);
  ok('Maj+clic près du sommet : point inséré avant le dernier', await nPts('5') === 5 && await P.ev(`S.selPt === 3`));
  await undo();
  ok('Maj+clic : annulé', await nPts('5') === 4);

  // voie 6 (départ commun avec la voie 5) : pied refusé, sommet permis
  await pick(6);
  const hasFrom6 = await P.ev(`!!S.routes.find(r=>r.num==='6').line.from`);
  ok('voie 6 : départ commun présent', hasFrom6);
  await P.ev('startDraw(selRoute())'); await sleep(200);
  const n6 = await nPts('6'), f6 = await ptPos(0);
  await P.clickAt(f6[0] - 30, f6[1] + 12); await sleep(400);
  ok('voie 6 : pied refusé, tracé inchangé', await nPts('6') === n6 && (await P.ev(`S.undo.length`)) >= 0);
  // le message peut arriver après les 400 ms (CI lente, -race) : on l'attend, sans en faire un échec
  try { await P.waitFor(`[...document.querySelectorAll('.toast')].some(t=>/départ commun/.test(t.textContent))`, 5000); } catch (e) { /* vérifié ci-dessous */ }
  const tt = await toastTxt();
  ok('voie 6 : message clair (départ commun, « Au pied »)', /départ commun/.test(tt) && /Au pied/.test(tt), tt);
  const t6 = await ptPos(n6 - 1);
  await P.clickAt(t6[0], t6[1] - 24); await sleep(400);
  ok('voie 6 : le sommet se prolonge', await nPts('6') === n6 + 1, String(await nPts('6')));
  await undo();
  await P.ev(`setMode('select')`); await sleep(200);

  // ----- 4. l'outil Tracer crée la voie -----
  // voie 6 (tracée) choisie : le bouton Tracer part d'une voie neuve, sans dialogue
  await P.ev(`setMode('draw')`); await sleep(200);
  ok('Tracer : la voie tracée n\'est plus choisie', await P.ev(`S.mode==='draw' && S.sel==null && !document.querySelector('dialog[open]')`));
  const nRoutes = await P.ev(`S.routes.length`), maxNum = await P.ev(`Math.max(...S.routes.map(r=>parseInt(r.num,10)).filter(n=>!isNaN(n)))`);
  // entre les pieds des deux premières voies de la photo (de gauche à droite)
  const spot = await P.ev(`(()=>{const fs=S.routes.filter(r=>r.line&&r.line.photo===S.photoId&&r.line.points.length>=2).map(r=>({x:r.line.points[0][0],n:parseInt(r.num,10)})).sort((a,b)=>a.x-b.x);
    const x=(fs[0].x+fs[1].x)/2, b=el.stage.getBoundingClientRect(), v=S.view, at=y=>[b.left+v.tx+x*S.W*v.s, b.top+v.ty+y*S.H*v.s];
    return {foot:at(0.8), top:at(0.3), right:fs[1].n};})()`);
  await P.clickAt(spot.foot[0], spot.foot[1]); await sleep(300);
  ok('Tracer : le premier clic crée la voie', await P.ev(`S.routes.length`) === nRoutes + 1 && await P.ev(`selRoute() && selRoute().num===String(${maxNum + 1}) && selRoute().line.points.length===1`));
  await P.clickAt(spot.top[0], spot.top[1]); await sleep(300);
  await P.press('Enter'); await sleep(300);
  ok('Terminer : nom prêt à saisir', await P.ev(`S.mode==='select' && document.activeElement && document.activeElement.id==='f-name' && selRoute().line.points.length===2`));
  const sugTxt = await toastTxt();
  ok('Terminer : numéro à sa place proposé', sugTxt.includes('Numéroter ' + spot.right), sugTxt);
  await P.ev(`[...document.querySelectorAll('.toast button')].find(b=>/Numéroter/.test(b.textContent)).click()`); await sleep(300);
  ok('numéro à sa place appliqué', await P.ev(`selRoute().num===String(${spot.right}) && new Set(S.routes.map(r=>r.num)).size===S.routes.length`));
  await undo();
  ok('annuler : numéros rendus, tracé gardé', await P.ev(`S.routes.length`) === nRoutes + 1 && await P.ev(`Math.max(...S.routes.map(r=>parseInt(r.num,10)).filter(n=>!isNaN(n)))`) === maxNum + 1);
  await undo(); await undo(); // sommet, puis pied (la voie est créée avec son premier point)
  ok('annuler : voie créée retirée, numéros rendus', await P.ev(`S.routes.length`) === nRoutes && await P.ev(`Math.max(...S.routes.map(r=>parseInt(r.num,10)).filter(n=>!isNaN(n)))`) === maxNum);
  // un seul point puis Échap : la voie créée disparaît
  await P.ev(`setMode('draw')`); await sleep(200);
  await P.clickAt(spot.foot[0], spot.foot[1]); await sleep(300);
  await P.press('Escape'); await sleep(300);
  ok('Échap après un point : pas de voie fantôme', await P.ev(`S.routes.length`) === nRoutes && await P.ev(`S.mode==='select'`));

  // ----- 5. saisie rapide dans la liste -----
  await P.ev(`toggleQuick()`); await sleep(300);
  ok('saisie rapide : liste éditable, curseur dans la liste', await P.ev(`S.quick && !document.querySelector('#listview').hidden && document.activeElement.classList.contains('qname')`));
  const nQ = await P.ev(`S.routes.length`);
  await P.click('#routes li:nth-child(2) .qname'); await sleep(200);
  await P.ev(`document.activeElement.select()`);
  await P.send('Input.insertText', { text: 'Nom rapide' }); await sleep(200);
  ok('saisie rapide : nom écrit, ligne gardée', await P.ev(`S.routes[1].name==='Nom rapide' && document.activeElement.classList.contains('qname') && selRoute()===S.routes[1]`));
  await P.press('Enter'); await sleep(200);
  ok('Entrée : même champ, voie suivante', await P.ev(`document.activeElement.classList.contains('qname') && document.activeElement.closest('li').dataset.id===String(S.routes[2].id)`));
  await P.click('#routes li:last-child .qgrade'); await sleep(200);
  await P.press('Enter'); await sleep(400);
  ok('Entrée sur la dernière voie : nouvelle voie, curseur sur son nom', await P.ev(`S.routes.length`) === nQ + 1 && await P.ev(`document.activeElement.classList.contains('qname') && document.activeElement.closest('li').dataset.id===String(S.routes[S.routes.length-1].id)`));
  await undo(); await undo();
  ok('saisie rapide : annuler rend la liste', await P.ev(`S.routes.length`) === nQ && await P.ev(`S.routes[1].name!=='Nom rapide' && document.querySelectorAll('#routes .qname')[1].value===S.routes[1].name`));
  // l'annulation recrée les voies sans reconstruire les lignes : ce qu'on tape ensuite va bien dans la voie affichée
  const g0 = await P.ev(`S.routes[1].grade`);
  await P.click('#routes li:nth-child(2) .qname'); await sleep(200);
  await P.ev(`document.activeElement.select()`);
  await P.send('Input.insertText', { text: 'Après annulation' }); await sleep(200);
  await P.click('#routes li:nth-child(2) .qgrade'); await sleep(200);
  await P.ev(`document.activeElement.select()`);
  await P.send('Input.insertText', { text: '7c' }); await sleep(500);
  ok('saisie rapide après une annulation : nom et cotation gardés', await P.ev(`S.routes[1].name==='Après annulation' && S.routes[1].grade==='7c' && selRoute()===S.routes[1]`), await P.ev(`S.routes[1].name+' '+S.routes[1].grade`));
  await undo(); await undo();
  ok('saisie rapide après une annulation : s\'annule aussi', await P.ev(`S.routes[1].name!=='Après annulation' && S.routes[1].grade`) === g0, await P.ev(`S.routes[1].name+' '+S.routes[1].grade`));
  await P.ev(`toggleQuick()`); await sleep(300);
  ok('saisie rapide quittée : fiche de la voie choisie', await P.ev(`!S.quick && (S.sel==null ? !document.querySelector('#listview').hidden : document.querySelector('#listview').hidden && !document.querySelector('#detailview').hidden)`));

  // ----- 5 bis. zones : barre d'onglets au-dessus de la photo (renommer, supprimer), report d'un tracé de zoom -----
  ok('zones : pas de barre sans zone', await P.ev(`document.querySelector('#f-zones').hidden`));
  await P.ev(`field(() => { S.photos[0].part = 'Essai'; }); renderAll()`); await sleep(300);
  ok('zones : une photo nommée fait un onglet, avec son nombre de voies', await P.ev(`!document.querySelector('#f-zones').hidden && [...document.querySelectorAll('#f-zones .ztab[data-zone]')].map(b => b.dataset.zone).join('|') === '|Essai'`),
    await P.ev(`[...document.querySelectorAll('#f-zones .ztab')].map(b => b.textContent).join('|')`));
  await P.ev(`choosePart('Essai')`); await sleep(100);
  await P.ev(`document.querySelector('#f-zones .ztab[data-zone="Essai"]').dispatchEvent(new MouseEvent('dblclick', { bubbles: true }))`); await sleep(200);
  ok('zones : double-clic, l\'onglet devient un champ', await P.ev(`document.activeElement && document.activeElement.classList.contains('zname')`));
  await P.ev(`document.activeElement.select()`);
  await P.send('Input.insertText', { text: 'Pilier' }); await P.press('Enter', 0, 'Enter'); await sleep(300);
  ok('zones : renommée, sur toutes ses photos', await P.ev(`S.photos[0].part === 'Pilier' && !!document.querySelector('#f-zones .ztab[data-zone="Pilier"]')`), await P.ev(`S.photos[0].part`));
  await undo();
  ok('zones : renommage annulé', await P.ev(`S.photos[0].part === 'Essai'`), await P.ev(`S.photos[0].part`));
  ok('zones : renommage annulé, l\'onglet reste celui de la photo affichée', await P.ev(`S.part === 'Essai' && document.querySelector('#f-zones .zt.on .ztab').dataset.zone === 'Essai'`), await P.ev(`S.part`));
  const dz = P.ev(`deleteZone('Essai')`); await sleep(300);
  ok('zones : supprimer demande confirmation', await P.ev(`!!document.querySelector('.modal.dlg')`));
  await P.ev(`[...document.querySelectorAll('.modal.dlg button')].find(b => b.textContent === 'Supprimer la zone').click()`); await dz; await sleep(300);
  ok('zones : une photo qui n\'est pas un zoom reste, sans nom ; plus de barre', await P.ev(`!S.photos[0].part && document.querySelector('#f-zones').hidden`));
  await undo(); await undo();
  await P.ev(`field(() => { S.photos[0].part = ''; }); renderAll()`); await sleep(200);
  ok('zones : tracé d\'un zoom reporté sur la vue d\'ensemble', await P.ev(`(() => { const o = lineFromZoom({ photo: 'z', points: [[0, 0], [1, 0.5]], label: [0.5, 0.5], nodes: [{ at: 0, type: 'corner', out: [0.1, 0.2] }], labels: [0.5] }, [0.2, 0.1, 0.5, 0.8], 'o');
    const near = (a, b) => Math.abs(a - b) < 1e-9;
    return o.photo === 'o' && near(o.points[1][0], 0.7) && near(o.points[1][1], 0.5) && near(o.label[0], 0.45) && near(o.nodes[0].out[1], 0.16) && o.labels[0] === 0.5; })()`));

  // ----- 6. filtre « À tracer », voie retenue (#voie-N, onglet), topo autonome ouvert directement -----
  await P.ev(`selectRoute(S.routes[0].id)`); await P.click('#f-back'); await sleep(200);
  await P.ev(`setMode('draw')`); await sleep(200);
  await P.clickAt(spot.foot[0], spot.foot[1]); await sleep(300);
  await P.clickAt(spot.top[0], spot.top[1]); await sleep(300);
  await P.press('Enter'); await sleep(300);
  await P.ev(`document.activeElement.blur()`);
  await P.ev(`selectRoute(S.routes[S.routes.length-1].id); S.routes[S.routes.length-1].line=null; renderAll()`); await sleep(200);
  await P.click('#f-back'); await sleep(200);
  ok('« À tracer (1) » affiché', await P.ev(`!document.querySelector('#f-todo').hidden && document.querySelector('#f-todo').textContent.includes('(1)')`));
  await P.click('#f-todo'); await sleep(200);
  ok('« À tracer » : seule la voie sans tracé', await P.ev(`document.querySelectorAll('#routes li').length===1 && document.querySelector('#routes li').dataset.id===String(S.routes[S.routes.length-1].id)`));
  await P.click('#f-todo'); await sleep(200);
  // voies choisies : le menu ⋯ de la voie 1 propose « Voie choisie… » ; la carte s'ouvre ; le filtre n'en garde que la voie ;
  // « Retirer des voies choisies » la rend ; état vide si un autre filtre l'exclut
  await P.ev(`selectRoute(S.routes[0].id)`); await sleep(200);
  ok('voies choisies : bouton absent tant qu\'aucune voie n\'est choisie', await P.ev(`document.querySelector('#f-chosen').hidden`));
  await P.ev(`document.querySelector('#f-routemenu').click()`); await sleep(200);
  await P.ev(`[...document.querySelectorAll('.menu .menuitem')].find(b => b.textContent.startsWith('Voie choisie…')).click()`); await sleep(300);
  ok('« Voie choisie… » : voie choisie (1 dégaine), carte ouverte', await P.ev(`S.routes[0].choice?.draws===1 && document.querySelector('#f-choice-card').open && document.querySelector('#f-choice').checked`));
  await P.ev(`document.querySelector('#f-back').click()`); await sleep(200);
  ok('« ◆ Voies choisies (1) » affiché', await P.ev(`!document.querySelector('#f-chosen').hidden && document.querySelector('#f-chosen').textContent.includes('(1)')`));
  await P.click('#f-chosen'); await sleep(200);
  ok('filtre « Voies choisies » : seule la voie choisie, compteur', await P.ev(`document.querySelectorAll('#routes li').length===1 && document.querySelector('#routes li').dataset.id===String(S.routes[0].id) && /voies? choisies?/.test(document.querySelector('.listcount').textContent) && document.querySelector('#f-chosen').getAttribute('aria-pressed')==='true'`));
  await P.ev(`S.filter='zzzz'; renderList()`); await sleep(200);
  ok('filtre « Voies choisies » : état vide clair', await P.ev(`!document.querySelector('.listempty').hidden && /choisie/.test(document.querySelector('.listempty').textContent)`));
  await P.ev(`S.filter=''; renderList()`); await sleep(200);
  await P.ev(`selectRoute(S.routes[0].id)`); await sleep(200);
  await P.ev(`document.querySelector('#f-routemenu').click()`); await sleep(200);
  await P.ev(`[...document.querySelectorAll('.menu .menuitem')].find(b => b.textContent.startsWith('Retirer des voies choisies')).click()`); await sleep(300);
  ok('« Retirer des voies choisies » : choix retiré, filtre effacé, bouton masqué', await P.ev(`S.routes[0].choice===null && !S.chosen && document.querySelector('#f-chosen').hidden`));
  await P.ev(`[...document.querySelectorAll('.toast .toastbtn')].find(b => b.textContent==='Annuler').click()`); await sleep(300);
  ok('Annuler : la voie est de nouveau choisie', await P.ev(`S.routes[0].choice?.draws===1`));
  await P.ev(`undo()`); await sleep(200);
  ok('Annuler encore : plus de voie choisie', await P.ev(`S.routes[0].choice===null`));
  await P.ev(`document.querySelector('#f-back').click()`); await sleep(200);
  await undo(); await undo(); await undo();
  await P.ev(`selectRoute(S.routes.find(r=>r.num==='3').id)`); await sleep(200);
  ok('voie choisie dans l\'adresse', await P.ev(`location.hash==='#voie-3'`), await P.ev(`location.hash`));
  await P.ev(`AS.flush()`); await P.settle();
  await P.goto(BASE + '/edit/site/demo/mur-echauffement#voie-4');
  await P.waitFor(`!!(window.__topoEditor && document.querySelector('#routes'))`); await P.settle();
  ok('#voie-4 : rouvre la voie 4', await P.ev(`!!selRoute() && selRoute().num==='4' && !document.querySelector('#detailview').hidden`));
  await P.goto(BASE + '/edit/site/demo/mur-echauffement');
  await P.waitFor(`!!(window.__topoEditor && document.querySelector('#routes'))`); await P.settle();
  ok('onglet : la dernière voie choisie revient', await P.ev(`!!selRoute() && selRoute().num==='4' && location.hash==='#voie-4'`));
  // plus d'outil Gomme : « Retirer » de la barre de la voie retire le nœud choisi (jamais sous 2 points)
  ok('barre : plus de rangée d\'outils ; « Nouvelle voie » et « Ajouter »', await P.ev(`!document.querySelector('.toolbar [data-tool]') && !!document.querySelector('.toolbar #f-new') && !!document.querySelector('.toolbar #f-add')`));
  const n4 = await P.ev(`selRoute().line.points.length`);
  await P.ev(`S.selPts=[1]; renderSvg()`); await sleep(200);
  ok('« Retirer » visible avec un nœud choisi', await P.ev(`!document.querySelector('#f-removept').hidden && !document.querySelector('#f-ctxbar').hidden`));
  // type du nœud : un seul bouton (le type actuel), qui ouvre la liste
  await P.click('#f-nodetype'); await sleep(200);
  ok('type du nœud : menu des 4 types et « Retirer les poignées »', await P.ev(`[...document.querySelectorAll('.menu .mlabel')].map(e=>e.textContent).join('|')`) === 'Auto|Lisse|Symétrique|Angle|Retirer les poignées');
  await P.ev(`[...document.querySelectorAll('.menu .menuitem')].find(b=>b.querySelector('.mlabel').textContent==='Angle').click()`); await sleep(200);
  ok('type du nœud : Angle appliqué, bouton à jour', await P.ev(`nodeType(selRoute().line, 1)==='corner' && document.querySelector('#f-nodetype .lb').textContent==='Angle'`));
  await undo(); await P.ev(`S.selPts=[1]; renderSvg()`); await sleep(200);
  await P.click('#f-removept'); await sleep(300);
  ok('« Retirer » : un point de moins', await P.ev(`selRoute().line.points.length`) === n4 - 1);
  await undo();
  ok('« Retirer » : annulable', await P.ev(`selRoute().line.points.length`) === n4);
  await P.ev(`deselect()`); await sleep(200);
  await P.goto(BASE + '/edit');
  await P.waitFor(`location.pathname!=='/edit' && !!document.querySelector('#app .shell')`); await P.settle();
  ok('topo autonome : /edit ouvre le topo, fil sans « Topos »', await P.ev(`location.pathname==='/edit/topo/${topo}' && ![...document.querySelectorAll('.crumbs a')].some(a=>a.getAttribute('href')==='/edit')`));
  // ----- 7. fiche de la voie (ligne cotation, longueur, statut ; cartes repliables), onglet Secteur en deux groupes, cartes du site, fil d'Ariane sur téléphone -----
  const loadSector = async hash => {
    await P.goto(BASE + '/edit/site/demo/mur-echauffement' + (hash || ''));
    await P.waitFor(`!!(window.__topoEditor && document.querySelector('#routes'))`); await P.settle();
  };
  await P.goto(BASE + '/edit/site/demo/mur-echauffement');
  await P.ev(`localStorage.removeItem('topo.edit.onphoto')`);
  await loadSector('#voie-2');
  ok('fiche : cotation, longueur et statut sur une ligne, plus de repli « Plus »', await P.ev(`(() => { const m = document.querySelector('#detailview .metarow'); return !!m && ['#f-grade','#f-length','#f-status'].every(q => !!m.querySelector(q)) && !document.querySelector('#f-data'); })()`));
  ok('fiche : interdiction vide = un lien, remplie = le champ', await P.ev(`(() => { const r = S.routes.find(x => x.id === S.sel); return r.warning ? !!document.querySelector('#f-warning') : !!document.querySelector('#f-warn-add') && !document.querySelector('#f-warning'); })()`));
  if (await P.ev(`!!document.querySelector('#f-warn-add')`)) {
    await P.click('#f-warn-add'); await sleep(100);
    ok('« + Interdiction » : ouvre le champ, curseur dedans', await P.ev(`document.activeElement && document.activeElement.id === 'f-warning' && !document.querySelector('#f-warn-add')`));
  }
  ok('fiche : numéro et nom en titre, voie précédente et suivante', await P.ev(`!!document.querySelector('#detailview .titlerow #f-num') && !!document.querySelector('#detailview .titlerow #f-name') && !!document.querySelector('#f-prev') && !!document.querySelector('#f-next') && !document.querySelector('.detailtitle')`));
  ok('fiche : plus de « Plus d\'options »', await P.ev(`!document.querySelector('#f-more')`));
  ok('fiche : sur une page, sans boîte à outils', await P.ev(`!document.querySelector('#f-tab-infos') && !document.querySelector('#f-toolbox')`));
  ok('fiche : « Sur la photo » replié, sans contenu construit', await P.ev(`(() => { const d = document.querySelector('#f-onphoto'); return !!d && !d.open && !document.querySelector('#f-nameon'); })()`));
  await P.click('#f-onphoto > summary'); await sleep(300);
  ok('« Sur la photo » : nom le long du tracé, côté, position, taille', await P.ev(`['#f-nameon','#f-nameside','#f-nameat','#f-namesize','#f-namesizer'].every(q => !!document.querySelector('#f-onphoto ' + q))`));
  ok('« Sur la photo » : réglages du nom cachés tant que l\'interrupteur est éteint', await P.ev(`(() => { const on = document.querySelector('#f-nameon').checked; return document.querySelector('#f-onphoto .nameopts').hidden === !on; })()`));
  if (!(await P.ev(`document.querySelector('#f-nameon').checked`))) { await P.click('#f-nameon'); await sleep(100); }
  ok('« Sur la photo » : interrupteur allumé, réglages visibles', await P.ev(`!document.querySelector('#f-onphoto .nameopts').hidden && !!S.routes.find(x => x.id === S.sel).line.name`));
  await P.click('#f-nameside [data-side="right"]'); await P.settle();
  ok('« Sur la photo » : côté choisi par bouton, résumé à jour', await P.ev(`(() => { const l = S.routes.find(x => x.id === S.sel).line; return l.name_side === 'right' && document.querySelector('#f-nameside [data-side="right"]').getAttribute('aria-pressed') === 'true' && document.querySelector('#f-onphoto-sum').textContent === 'nom à droite'; })()`));
  ok('« Sur la photo » : état mémorisé', await P.ev(`localStorage.getItem('topo.edit.onphoto')==='1'`));
  await P.click('#f-recall-add'); await P.settle();
  ok('rappel : « + Étiquette sur le tracé » pose une pastille au milieu du tracé', await P.ev(`(() => { const r = S.routes.find(x => x.id === S.sel); return JSON.stringify(r.line.labels) === '[0.5]' && !!document.querySelector('#ov [data-recall="0"][data-badge="' + r.id + '"]') && /2 étiquettes/.test(document.querySelector('#f-onphoto-sum').textContent); })()`));
  await P.click('[data-recall-row="0"] .btn'); await P.settle();
  ok('rappel : × le retire', await P.ev(`(() => { const r = S.routes.find(x => x.id === S.sel); return !r.line.labels && !document.querySelector('#ov [data-recall]'); })()`));
  // voies voisines : « + Voie d'un secteur voisin… », secteur et voie, « Ajouter et tracer » ; fiche à part, retrait
  await P.ev(`deselect()`); await P.settle();
  ok('voisines : rien sous la liste tant qu\'il n\'y en a pas', await P.ev(`document.querySelector('#f-borders').hidden`));
  if (await P.ev(`S.sel != null`)) { await P.click('#f-back'); await sleep(200); }
  await menuPick('#f-add', 'Voie d\'un secteur voisin…'); await sleep(100);
  ok('voisines : choix ouvert par « Ajouter »', await P.ev(`!document.querySelector('#f-borders').hidden && !!document.querySelector('#f-border-route')`));
  await P.ev(`(() => { const s = document.querySelector('#f-border-route'); s.value = s.options[1].value; s.dispatchEvent(new Event('change')); })()`);
  await P.click('#f-border-add'); await P.settle();
  ok('voisines : ajoutée, choisie, outil Tracer, hors de la liste des voies', await P.ev(`(() => { const r = selRoute(); return !!r && !!r.ext && S.mode === 'draw' && !S.routes.includes(r) && /^P/.test(r.num) && !!document.querySelector('#f-border-open') && !document.querySelector('#f-num'); })()`));
  await P.click('#f-border-del'); await P.settle();
  ok('voisines : « Retirer de ce secteur »', await P.ev(`!borders().length && !selRoute()`));
  await loadSector('#voie-2');
  ok('« Sur la photo » : rouvert au rechargement', await P.ev(`document.querySelector('#f-onphoto').open && !!document.querySelector('#f-nameon')`));
  await P.click('#f-onphoto > summary'); await sleep(200);
  ok('« Sur la photo » : refermé, état oublié', await P.ev(`!document.querySelector('#f-onphoto').open && localStorage.getItem('topo.edit.onphoto')==='0'`));
  // panneaux Infos, PDF et Photos, ouverts depuis le menu ⋯ de l'en-tête
  ok('colonne : plus d\'onglets, la liste seule', await P.ev(`!document.querySelector('#f-side [role=tab]') && [...document.querySelectorAll('#f-side .tabpanel')].filter(t => !t.hidden).map(t => t.id).join() === 'tp-routes'`));
  await menuPick('.morebtn', 'Infos du secteur'); await sleep(300);
  ok('onglet Infos : nom, approche, orientation, description, interdiction, rien d\'autre', await P.ev(`(() => { const p = document.querySelector('#tp-infos'); return ['#f-sname','#f-approach','#f-orient-rose','#f-sdesc','#f-swarn'].every(q => !!p.querySelector(q)) && !p.querySelector('#f-pdf-layout, #sec-ill, .thumbs, #sec-ref, #sec-display') && !document.querySelector('#sec-up, #sec-del, #sec-more'); })()`));
  ok('onglet Infos : lien vers la page du site pour gérer les secteurs', await P.ev(`(() => { const a = document.querySelector('#f-secmgmt a'); return !!a && a.getAttribute('href') === '/edit/site/demo'; })()`));
  await menuPick('.morebtn', 'Mise en page du PDF'); await sleep(300);
  ok('onglet PDF : aperçu, mise en page, illustrations', await P.ev(`(() => { const p = document.querySelector('#tp-pdf'); return !p.hidden && !!p.querySelector('#f-pdf-thumb') && !!p.querySelector('#f-pdf-layout') && !!p.querySelector('#sec-ill'); })()`));
  ok('Photos : panneau fermé, compteur sur le bouton', await P.ev(`document.querySelector('#f-photos-panel').hidden && document.querySelector('#f-photos').getAttribute('aria-expanded') === 'false' && el.secCount.photos.textContent === String(S.photos.length)`));
  await menuPick('.morebtn', 'Photos du secteur'); await sleep(200);
  ok('Photos : vignettes, ajout, réglages, affichage sur la photo, image de référence', await P.ev(`(() => { const g = document.querySelector('#f-photos-panel'); return !g.hidden && !!g.querySelector('#f-photo-add') && !!g.querySelector('.photoopts') && !!g.querySelector('#sec-display') && !!g.querySelector('[id^="f-ts-"]') && !!g.querySelector('#sec-ref'); })()`));
  ok('Image de référence : sans référence, une phrase et « Importer une image » seulement', await P.ev(`(() => { const v = s => { const e = document.querySelector(s); return !!e && e.getClientRects().length > 0; }; document.querySelector('#sec-ref').open = true; return photo().references.length > 0 || (v('#f-ref-import') && !v('#f-ref-sel') && !v('#f-ref-op') && !v('#f-ref-align') && !v('#f-ref-del')); })()`));
  ok('Image de référence : un zoom reprend celle de la vue d\'ensemble, recalée sur son cadre (miroir de Zoom.RefIn)', await P.ev(`(() => {
    const p0 = photo(), keep = p0.references;
    p0.references = [{ rid: -1, file: 'x.jpg', label: 'x', url: '', w: 200, h: 100, opacity: 0.5, transform: [0, 0, 1, 0] }];
    const got = parentRefs({ id: 'zz', zoom: { of: p0.id, rect: [0.25, 0, 0.5, 1] }, references: [] });
    const out = parentRefs({ id: 'zz', zoom: { of: p0.id, rect: [0.25, 0.9, 0.5, 0.1] }, references: [] }); // calque 2:1 sur photo plus haute : hors cadre si la photo est carrée ou plus haute
    p0.references = keep;
    const hiOK = p0.h / p0.w <= 0.5 || out.length === 0;
    return got.length === 1 && JSON.stringify(got[0].transform) === '[-0.5,0,2,0]' && got[0].file === 'x.jpg' && hiOK && !document.querySelector('#f-ref-inherit').getClientRects().length;
  })()`));
  ok('calage : bouton de sortie dans la barre d\'outils, caché hors calage', await P.ev(`!!document.querySelector('.toolbar #f-cal-done') && document.querySelector('.calbox').hidden`));
  await P.press('Escape', 0, 'Escape'); await sleep(200);
  ok('Photos : Échap ferme le panneau', await P.ev(`document.querySelector('#f-photos-panel').hidden && document.querySelector('#f-photos').getAttribute('aria-expanded') === 'false'`));
  // page du site : « Tracer (k) » ouvre le secteur sur la première voie sans tracé
  await P.ev(`AS.flush()`); await P.settle();
  fs.appendFileSync(sector, '  - num: "7"\n    name: Sans tracé\n    grade: 5a\n');
  await P.goto(BASE + '/edit/site/demo');
  await P.waitFor(`!!document.querySelector('.cardwrap[data-slug="mur-echauffement"]')`); await P.settle();
  const trace = await P.ev(`(async () => { const a = document.querySelector('.cardwrap[data-slug="mur-echauffement"] a.f-trace'); const s = (await (await fetch('/api/topo')).json()).sectors.find(x => x.slug === 'mur-echauffement'); return a ? JSON.stringify([a.textContent, a.getAttribute('href'), 'Tracer (' + (s.routes - s.drawn) + ')']) : null; })()`);
  ok('site : « Tracer (k) » vers la première voie sans tracé', trace !== null && JSON.parse(trace)[0] === JSON.parse(trace)[2] && JSON.parse(trace)[1].endsWith('/mur-echauffement#voie-7'), String(trace));
  ok('site : pas de « Tracer » sur un secteur entièrement tracé', await P.ev(`!document.querySelector('.cardwrap[data-slug="pilier-vigie"] .f-trace')`));
  ok('site : cartes plus grandes', await P.ev(`document.querySelector('.cardwrap').getBoundingClientRect().width >= 280`));
  await P.click('.cardwrap[data-slug="mur-echauffement"] a.f-trace');
  await P.waitFor(`!!(window.__topoEditor && document.querySelector('#routes'))`); await P.settle();
  ok('« Tracer » : le secteur s\'ouvre sur la voie 7', await P.ev(`!!selRoute() && selRoute().num==='7' && !document.querySelector('#detailview').hidden`));
  // Carte « Choisir sur la carte… » (page du site) : tuiles OpenStreetMap seulement à l'ouverture, centrée sur la position du
  // site (repère gris), clic = repère, « Utiliser ce point » remplit le parking, enregistré dans site.yaml ; Échap annule.
  await P.send('Fetch.enable', { patterns: [{ urlPattern: 'https://tile.openstreetmap.org/*' }] });
  await P.goto(BASE + '/edit/site/demo/_infos');
  await P.waitFor(`!!document.querySelector('#map-parking')`); await P.settle();
  ok('carte : aucune tuile avant l\'ouverture', P.tiles.length === 0, String(P.tiles.length));
  await P.click('#more-site-more summary'); await sleep(200); // « Position, accès, panorama… » (replié)
  await P.click('#map-parking');
  await P.waitFor(`!!document.querySelector('#gmap .gm-tile')`); await sleep(400);
  ok('carte : tuiles d\'OpenStreetMap au zoom 14, repère gris de la position du site', P.tiles.length > 0 && P.tiles.every(u => /^https:\/\/tile\.openstreetmap\.org\/14\/\d+\/\d+\.png$/.test(u)) &&
    await P.ev(`document.querySelectorAll('#gmap .gm-near').length===1 && !document.querySelector('#gmap .gm-pick')`), P.tiles.slice(0, 2).join(' '));
  ok('carte : « Utiliser ce point » inactif sans repère', await P.ev(`[...document.querySelectorAll('.dlgactions .btn')].pop().disabled`));
  const [mx, my] = await P.center('#gmap');
  await P.clickAt(mx + 40, my - 30); await sleep(200);
  const picked = await P.ev(`document.querySelector('.gm-status').textContent`);
  ok('carte : un clic amène l\'endroit sous le repère, au nord-est de la position du site', await P.ev(`!!document.querySelector('#gmap .gm-pick')`) && /Point choisi : 45\.00\d*, 5\.00\d*/.test(picked), picked);
  const pt = picked.replace('Point choisi : ', '');
  const [plat, plon] = pt.split(', ').map(Number);
  ok('carte : point au nord-est (lat > 45, lon > 5)', plat > 45 && plon > 5, pt);
  await P.press('+', 0, 'Equal'); await sleep(200);
  ok('carte : + au clavier zoome (tuiles au zoom 15)', P.tiles.some(u => u.includes('/15/')));
  await P.click('.dlgactions .btn.primary'); await sleep(300);
  ok('carte : le champ Parking reçoit le point', await P.ev(`document.querySelector('input[aria-label="Parking"]').value`) === pt, await P.ev(`document.querySelector('input[aria-label="Parking"]').value`));
  await P.ev(`document.dispatchEvent(new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true }))`); await P.settle();
  const siteY = fs.readFileSync(path.join(TOPO_DIR, 'sites/demo/site.yaml'), 'utf8');
  ok('carte : parking enregistré dans site.yaml', new RegExp('parking:[\\s\\S]*lat: ' + plat).test(siteY), siteY.split('\n').filter(l => /parking|lat|lon/.test(l)).join(' | '));
  await P.click('#map-foot'); await P.waitFor(`!!document.querySelector('#gmap')`); await sleep(300);
  ok('carte du pied : repères gris du site et du parking', await P.ev(`document.querySelectorAll('#gmap .gm-near').length===2`));
  await P.press('Escape', 0, 'Escape'); await sleep(200);
  ok('carte : Échap ferme sans rien changer', await P.ev(`!document.querySelector('#gmap') && document.querySelector('input[aria-label="Pied de la falaise"]').value===''`));
  // au doigt : glisser déplace la carte sous le repère, deux doigts zooment
  const touch = (type, pts) => P.send('Input.dispatchTouchEvent', { type, touchPoints: pts.map(([x, y], id) => ({ x, y, id })) });
  const swipe = async list => { await touch('touchStart', [list[0]]); for (const q of list.slice(1)) { await touch('touchMove', [q]); await sleep(20); } await touch('touchEnd', []); await sleep(250); };
  const where = async () => (await P.ev(`document.querySelector('.gm-status').textContent`)).replace(/^[^:]*: /, '').split(', ').map(Number);
  await P.click('#map-foot'); await P.waitFor(`!!document.querySelector('#gmap')`); await sleep(300);
  const [cx, cy] = await P.center('#gmap');
  await swipe([[cx + 60, cy], [cx + 30, cy], [cx, cy], [cx - 60, cy]]);
  const w1 = await where();
  ok('carte au doigt : glisser vers la gauche vise plus à l\'est', w1[1] > 5.005 && Math.abs(w1[0] - 45) < 0.0002, w1.join());
  await touch('touchStart', [[cx - 40, cy], [cx + 40, cy]]);
  for (const d of [60, 90, 120, 160]) { await touch('touchMove', [[cx - d, cy], [cx + d, cy]]); await sleep(20); }
  await touch('touchEnd', []); await sleep(300);
  const w2 = await where();
  ok('carte au doigt : écarter deux doigts zoome de deux crans, le point visé ne bouge pas', P.tiles.some(u => u.includes('/16/')) && Math.hypot(w2[0] - w1[0], w2[1] - w1[1]) < 0.0002, JSON.stringify([w1, w2]));
  await P.press('Escape', 0, 'Escape'); await sleep(200);
  // sentier tracé sur la carte : un trait au doigt, un point ajouté au bout, un point déplacé, un geste annulé
  const trailSt = () => P.ev(`document.querySelector('.gm-status').textContent`);
  await P.click('#f-trail-map'); await P.waitFor(`!!document.querySelector('#gmap .gm-trail')`); await sleep(300);
  const ppx = await P.ev(`(() => { const b = document.querySelector('#gmap').getBoundingClientRect(), t = [...document.querySelectorAll('#gmap .gm-near')].find(e => e.title === 'Parking').getBoundingClientRect(); return [t.x, t.y, b.x, b.y, b.right, b.bottom]; })()`);
  const [kx, ky] = ppx, sx = kx > (ppx[2] + ppx[4]) / 2 ? -1 : 1, sy = ky > (ppx[3] + ppx[5]) / 2 ? -1 : 1;
  await swipe([[kx + 8 * sx, ky + 5 * sy], [kx + 40 * sx, ky + 20 * sy], [kx + 80 * sx, ky + 20 * sy], [kx + 120 * sx, ky + 70 * sy]]);
  ok('sentier au doigt : un trait donne une ligne mesurée', /^\d.* points\. /.test(await trailSt()), await trailSt());
  await touch('touchStart', [[kx + 130 * sx, ky + 100 * sy]]); await touch('touchEnd', []); await sleep(250);
  const n2 = await P.ev(`document.querySelector('#gmap .gt-line').getAttribute('points').split(' ').length`);
  await P.click('#gm-edit'); await sleep(200);
  const hd = await P.ev(`(() => { const c = [...document.querySelectorAll('#gmap .gt-pt')].pop().getBoundingClientRect(); return [c.x + c.width / 2, c.y + c.height / 2]; })()`);
  const lenBefore = await trailSt();
  await swipe([hd, [hd[0], hd[1] + 12 * sy], [hd[0], hd[1] + 40 * sy]]);
  ok('sentier : le dernier point se déplace au doigt', await trailSt() !== lenBefore && await P.ev(`!document.querySelector('#gm-del').hidden`), await trailSt());
  await P.click('#gm-undo'); await sleep(200);
  ok('sentier : annuler remet le point', await trailSt() === lenBefore);
  // au stylet : le stylet trace, puis le doigt seul déplace la carte sans tracer
  await P.click('#gm-draw'); await sleep(150);
  const penEv = (type, x, y) => P.send('Input.dispatchMouseEvent', { type, x, y, button: 'left', buttons: type === 'mouseReleased' ? 0 : 1, clickCount: 1, pointerType: 'pen' });
  await penEv('mousePressed', hd[0], hd[1]); for (const d of [15, 30, 45]) await penEv('mouseMoved', hd[0] + d * sx, hd[1]); await penEv('mouseReleased', hd[0] + 45 * sx, hd[1]); await sleep(200);
  const lenPen = await trailSt(), lineAt = () => P.ev(`document.querySelector('#gmap .gt-line').getAttribute('points').split(',')[0]`), lx0 = await lineAt();
  await swipe([[hd[0], hd[1]], [hd[0] + 20, hd[1]], [hd[0] + 50, hd[1]]]);
  ok('sentier au stylet : le stylet trace, le doigt déplace la carte', lenPen !== lenBefore && await trailSt() === lenPen && Math.abs(await lineAt() - lx0 - 50) < 2, JSON.stringify([lenBefore, lenPen, lx0, await lineAt()]));
  await P.click('#gm-undo'); await sleep(150);
  await P.click('.dlgactions .btn.primary'); await P.waitFor(`!document.querySelector('#gmap')`);
  await P.ev(`document.dispatchEvent(new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true }))`); await P.settle();
  const trY = (fs.readFileSync(path.join(TOPO_DIR, 'sites/demo/site.yaml'), 'utf8').match(/trail: (.*)/) || [])[1] || '';
  ok('sentier : enregistré, départ accroché au parking', trY.startsWith(`[[${plat.toFixed(5)}, ${plon.toFixed(5)}]`) && trY.split('], [').length === n2, trY);
  await P.send('Fetch.disable');
  // boîte à outils de l'éditeur du panorama : un clic choisit l'outil, le suivant pose
  await P.ev(`window.__pano = null, annotPanoramaDialog('/_edit/pictos.svg', []).then(r => { window.__pano = r; }), 0`);
  await P.waitFor(`!!document.querySelector('.anpal [data-tool="picto:sapin"]')`);
  await P.ev(`(() => { const im = document.querySelector('.anstage img'); im.style.height = '300px'; })()`);
  await P.click('.anpal [data-tool="picto:sapin"]'); await P.click('.anstage');
  ok('panorama : la boîte à outils pose un sapin', await P.ev(`document.querySelectorAll('.annotdlg .anitem').length === 1 && document.querySelector('.anpal .antool[aria-pressed="true"]').dataset.tool === 'picto:sapin'`));
  await P.ev(`document.querySelector('.annotdlg .dlgactions .primary').click()`);
  await P.waitFor(`!!window.__pano`);
  ok('panorama : OK rend l\'annotation', await P.ev(`window.__pano.length === 1 && window.__pano[0].picto === 'sapin'`));
  // Sentier d'approche importé d'un GPX (allégé dans la page), puis départ d'un secteur : saisie, erreur, annulation
  await P.ev(`(() => { const pts = Array.from({ length: 2000 }, (_, i) => '<trkpt lat="' + (45 + i * 1e-6) + '" lon="5.0"><ele>3</ele></trkpt>').join('');
    const dt = new DataTransfer(); dt.items.add(new File(['<gpx xmlns="http://www.topografix.com/GPX/1/1"><trk><trkseg>' + pts + '</trkseg></trk></gpx>'], 'a.gpx'));
    const f = document.querySelector('#f-trail-file'); f.files = dt.files; f.dispatchEvent(new Event('change')); })()`);
  await P.waitFor(`!!document.querySelector('#f-trail-del')`); await P.settle();
  ok('sentier : trace droite de 2000 points réduite à 2, longueur affichée', await P.ev(`document.querySelector('#f-trail-state').textContent`) === 'Sentier : 220 m, 2 points.', await P.ev(`document.querySelector('#f-trail-state').textContent`));
  await P.ev(`document.dispatchEvent(new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true }))`); await P.settle();
  ok('sentier : écrit dans site.yaml', /trail: \[\[45\.00000, 5\.00000\], \[45\.00200, 5\.00000\]\]/.test(fs.readFileSync(path.join(TOPO_DIR, 'sites/demo/site.yaml'), 'utf8')));
  await P.goto(BASE + '/edit/site/demo/pilier-vigie');
  await P.waitFor(`!!(window.__topoEditor && document.querySelector('#routes'))`); await P.settle();
  const foot = v => P.ev(`(() => { const i = el.sfoot.querySelector('input'); i.value = '${v}'; i.dispatchEvent(new Event('input')); i.dispatchEvent(new Event('change')); return JSON.stringify([S.foot, payload().foot, el.sfoot.querySelector('.fielderr').hidden]); })()`);
  ok('départ du secteur : valeur normalisée', await foot('45,001 5,002') === '["45.001, 5.002",{"lat":45.001,"lon":5.002},true]');
  ok('départ du secteur : saisie invalide signalée, dernière valeur valide gardée', await foot('45.0') === '["45.0",{"lat":45.001,"lon":5.002},false]');
  await P.ev(`(() => { S.typing = false; })()`); // séance de saisie suivante : un autre point d'annulation
  await foot('');
  ok('départ du secteur : champ vidé, retiré', await P.ev(`payload().foot === null`));
  await P.ev(`(() => { S.typing = false; undo(); })()`);
  ok('départ du secteur : annuler revient en arrière', await P.ev(`el.sfoot.querySelector('input').value === S.foot && S.foot !== ''`));
  await P.settle();
  // Onglet « Pages » d'un site : liste, page en pleine largeur, enregistrement automatique et Ctrl+S, conflit sans perte
  // de texte, aperçu PDF de la page seule, deuxième page, ordre, suppression
  const pg = await P.ev(`jsonPost('/api/site/demo/pages', { title: 'Histoire' }).then(r => r.slug)`);
  await P.goto(BASE + '/edit/site/demo/_infos');
  await P.waitFor(`!!document.querySelector('.tabnav a[href$="/_pages"]')`); await sleep(300);
  ok('fiche du site : les pages ont leur onglet, pas de carte en double', await P.ev(`!document.querySelector('#open-pages') && !document.querySelector('.pg-sum')`));
  await P.click('.tabnav a[href$="/_pages"]');
  await P.waitFor(`!!document.querySelector('.pg-main .docvis')`); await sleep(400);
  ok('onglet Pages : la page s\'ouvre en pleine largeur, adresse de la page', await P.ev(`location.pathname === '/edit/site/demo/_pages/${pg}' && document.querySelector('.pg-item.on a').textContent === 'Histoire' && !document.querySelector('.modal')`));
  const pageFile = path.join(TOPO_DIR, 'sites/demo/pages', pg + '.md');
  // Mode visuel (par défaut) : vraies frappes (Input.insertText, Retour arrière), boutons de mise en forme ; le fichier
  // reste du Markdown
  ok('mode visuel par défaut', await P.ev(`!document.querySelector('.docdesk').hidden && document.querySelector('.docsplit').hidden`));
  await P.waitFor(`document.querySelector('.docvis').contentEditable === 'true'`);
  const caretEnd = () => P.ev(`(()=>{const v=document.querySelector('.docvis'); v.focus(); const last=v.lastElementChild; const r=document.createRange(); r.selectNodeContents(last); r.collapse(false); getSelection().removeAllRanges(); getSelection().addRange(r);})()`);
  const typeVis = async t => { await P.send('Input.insertText', { text: t }); await sleep(100); };
  const tool = label => P.ev(`(()=>{const b=[...document.querySelectorAll('.doctools-vis button')].find(b=>b.getAttribute('aria-label').startsWith(${JSON.stringify(label)})); b.dispatchEvent(new MouseEvent('mousedown',{bubbles:true,cancelable:true})); b.click();})()`);
  await caretEnd(); await typeVis('Les débutz');
  await P.press('Backspace', 0, 'Backspace'); await typeVis('s');
  await tool('Titre de partie');
  await P.press('Enter', 0, 'Enter'); await typeVis('Un texte ');
  await tool('Gras'); await typeVis('fort'); await tool('Gras'); await typeVis(' puis normal.');
  await P.press('Enter', 0, 'Enter'); await tool('Liste à puces'); await typeVis('premier'); await P.press('Enter', 0, 'Enter'); await typeVis('second');
  // alignement : sortie de la liste (Entrée deux fois), paragraphe aligné à droite ; Entrée garde l'alignement
  await P.press('Enter', 0, 'Enter'); await P.press('Enter', 0, 'Enter');
  // les mises en forme rares sont dans le menu ⋯ de la barre (la sélection du texte y est gardée)
  const openMore = () => P.ev(`(()=>{const k=[...document.querySelectorAll('.doctools-vis button')].find(b=>b.getAttribute('aria-label')==='Autres mises en forme'); k.dispatchEvent(new MouseEvent('mousedown',{bubbles:true,cancelable:true})); k.click();})()`);
  const menuTool = async label => { await openMore(); await P.ev(`[...document.querySelectorAll('.menu .menuitem')].find(b=>b.querySelector('.mlabel').textContent===${JSON.stringify(label)}).click()`); };
  await typeVis('Signé : le club'); await menuTool('Aligner à droite');
  await P.press('Enter', 0, 'Enter'); await typeVis('Bouilland, 2026');
  await P.settle();
  const visMd = fs.readFileSync(pageFile, 'utf8');
  ok('mode visuel : aligné à droite, en un seul passage « ::: right »', /::: right\nSigné : le club\n\nBouilland, 2026\n:::/.test(visMd) &&
    await (async () => { await openMore(); const on = await P.ev(`[...document.querySelectorAll('.menu .menuitem')].find(b=>b.querySelector('.mlabel').textContent==='Aligner à droite').getAttribute('aria-checked') === 'true'`); await P.press('Escape', 0, 'Escape'); return on; })(), visMd);
  ok('mode visuel : titre, gras, liste et Retour arrière donnent du Markdown', /^## Les débuts$/m.test(visMd) && visMd.includes('Un texte **fort** puis normal.') && /^- premier\n- second$/m.test(visMd), visMd);
  // image envoyée depuis l'éditeur visuel (bouton Image…, fenêtre de choix, envoi d'un fichier) : rangée dans le dossier
  // du site, montrée dans le texte, citée par un chemin relatif au site
  const upl = path.join(WORK, 'Photo du mur.jpg');
  const demoImg = fs.readdirSync(path.join(TOPO_DIR, 'sites/demo/images')).find(f => /\.jpe?g$/i.test(f));
  fs.copyFileSync(path.join(TOPO_DIR, 'sites/demo/images', demoImg), upl);
  await caretEnd(); await tool('Insérer une image');
  await P.waitFor(`!!document.querySelector('.modal input[type=file]')`); await sleep(200);
  const doc = await P.send('DOM.getDocument', { depth: -1 });
  const fileNode = await P.send('DOM.querySelector', { nodeId: doc.root.nodeId, selector: '.modal input[type=file]' });
  await P.send('DOM.setFileInputFiles', { nodeId: fileNode.nodeId, files: [upl] });
  await P.waitFor(`!!document.querySelector('.docvis .docimg img')`, 15000).catch(() => {});
  await P.settle();
  const withImg = fs.readFileSync(pageFile, 'utf8');
  ok('image envoyée depuis l\'éditeur : dans le dossier du site, montrée, citée en images/…', fs.existsSync(path.join(TOPO_DIR, 'sites/demo/images/photo-du-mur.jpg')) &&
    await P.ev(`!!document.querySelector('.docvis .docimg img[src]')`) && withImg.includes('![Légende de la photo](images/photo-du-mur.jpg)'), withImg.slice(-120) + ' | ' + await P.ev(`document.querySelector('.modal .note.warn')?.textContent || ''`));
  // image choisie : sa barre remplace celle du texte (taille, position, légende, monter) ; le réglage s'écrit {moyenne droite}
  await P.ev(`[...document.querySelectorAll('.docvis .docimg')].pop().focus()`); await sleep(150);
  ok('image choisie : sa barre à la place de celle du texte', await P.ev(`!document.querySelector('.docimgbar').hidden && document.querySelector('.doctools-vis').hidden && [...document.querySelectorAll('.docvis .docimg')].pop().classList.contains('sel')`));
  const figBtn = label => P.ev(`(()=>{const b=[...document.querySelectorAll('.docimgbar button')].find(b=>b.getAttribute('aria-label').startsWith(${JSON.stringify(label)})); b.click();})()`);
  await figBtn('La moitié'); await figBtn('À droite'); await figBtn('Monter');
  await P.ev(`(()=>{const i=document.querySelector('.docimgcap'); i.value='Le mur au printemps'; i.dispatchEvent(new Event('input',{bubbles:true}));})()`);
  await P.settle();
  const figMd = fs.readFileSync(pageFile, 'utf8');
  ok('image : moyenne, à droite, montée d\'un bloc, légende ; écrite {moyenne droite}', figMd.includes('![Le mur au printemps](images/photo-du-mur.jpg){moyenne droite}') &&
    figMd.indexOf('{moyenne droite}') < figMd.indexOf('Bouilland, 2026') &&
    await P.ev(`[...document.querySelectorAll('.docvis .docimg')].pop().className === 'docimg fig-medium fig-right sel'`), figMd.slice(-200));
  await P.ev(`document.querySelector('.docvis').focus()`); await sleep(150);
  ok('retour au texte : la barre de texte revient', await P.ev(`document.querySelector('.docimgbar').hidden && !document.querySelector('.doctools-vis').hidden`));
  // mode avancé : les symboles, l'aperçu à côté ; le choix se garde
  await P.ev(`document.querySelector('.docmode').click()`); await sleep(500);
  ok('mode avancé : le Markdown et l\'aperçu', await P.ev(`document.querySelector('.docdesk').hidden && !document.querySelector('.docsplit').hidden && document.querySelector('.docta').value.includes('**fort**') && document.querySelector('.docmode').getAttribute('aria-pressed') === 'true'`));
  await sleep(600);
  ok('mode avancé : l\'aperçu montre le passage aligné', await P.ev(`!!document.querySelector('.docprev .md-align-right')`));
  await P.ev(`(()=>{const ta=document.querySelector('.docta'); ta.value=''; ta.dispatchEvent(new Event('input',{bubbles:true}));})()`); await P.settle();
  const typeInPage = t => P.ev(`(()=>{const ta=document.querySelector('.docta'); ta.value += ${JSON.stringify(t)}; ta.dispatchEvent(new Event('input',{bubbles:true}));})()`);
  await typeInPage('## Les débuts\n\nPremier jet.');
  await P.settle();
  ok('page : enregistrée toute seule, aperçu à jour', fs.readFileSync(pageFile, 'utf8').includes('Premier jet.') && await P.ev(`[...document.querySelectorAll('.docprev h2')].some(e => e.textContent === 'Les débuts')`), fs.readFileSync(pageFile, 'utf8'));
  await typeInPage(' Deuxième phrase.');
  const prevented = await P.ev(`(()=>{const e=new KeyboardEvent('keydown',{key:'s',ctrlKey:true,bubbles:true,cancelable:true}); document.querySelector('.docta').dispatchEvent(e); return e.defaultPrevented;})()`);
  // « tout de suite » : avant l'enregistrement automatique (Autosave.DELAY, 1 s de calme) ; fichier surveillé jusqu'à
  // 950 ms au lieu d'une pause fixe de 700 ms (trop juste sur un runner chargé)
  await waitFile(pageFile, t => t.includes('Deuxième phrase.'), 950);
  ok('page : Ctrl+S enregistre tout de suite (sans la fenêtre du navigateur)', prevented && fs.readFileSync(pageFile, 'utf8').includes('Deuxième phrase.'));
  ok('page : titres et nombre de mots', await P.ev(`/[0-9]+ mots/.test(document.querySelector('.docwords').textContent)`));
  await sleep(1100); // date de fichier distincte
  fs.appendFileSync(pageFile, '\nAjout ailleurs.\n');
  await typeInPage(' MON TEXTE');
  await P.settle();
  ok('page : conflit signalé par un bandeau', await P.ev(`!document.querySelector('.pageconflict').hidden && !!document.querySelector('#page-keep-mine')`));
  // changer de page pendant le conflit : demande avant de perdre le texte
  const pg2 = await P.ev(`jsonPost('/api/site/demo/pages', { title: 'Conseils' }).then(r => r.slug)`);
  await P.ev(`document.querySelector('#page-keep-mine').click()`); await P.settle();
  ok('page : « Garder ma version » enregistre et retire le bandeau', fs.readFileSync(pageFile, 'utf8').includes('MON TEXTE') && await P.ev(`document.querySelector('.pageconflict').hidden`));
  await P.goto(BASE + '/edit/site/demo/_pages/' + pg2);
  await P.waitFor(`!!document.querySelector('.pg-main .docta')`); await sleep(400);
  ok('adresse directe d\'une page : elle s\'ouvre, deux pages listées', await P.ev(`document.querySelector('.pg-title-in').value === 'Conseils' && document.querySelectorAll('.pg-item').length === 2`));
  await P.ev(`(()=>{const i=document.querySelector('.pg-title-in'); i.value='Conseils aux grimpeurs'; i.dispatchEvent(new Event('input',{bubbles:true}));})()`);
  await typeInPage('Grimpez prudemment.');
  await P.ev(`[...document.querySelectorAll('.pg-item a')].find(a => a.textContent === 'Histoire').click()`);
  await P.waitFor(`document.querySelector('.pg-title-in').value === 'Histoire'`); await sleep(400);
  ok('changer de page enregistre la précédente (titre compris)', /Conseils aux grimpeurs/.test(fs.readFileSync(path.join(TOPO_DIR, 'sites/demo/site.yaml'), 'utf8')) &&
    fs.readFileSync(path.join(TOPO_DIR, 'sites/demo/pages', pg2 + '.md'), 'utf8').includes('Grimpez prudemment.') && await P.ev(`[...document.querySelectorAll('.pg-item a')].some(a => a.textContent === 'Conseils aux grimpeurs')`));
  // ordre : poignée au clavier (flèche haut sur la seconde page)
  await P.ev(`document.querySelectorAll('.pg-item .draghandle')[1].focus()`); await P.press('ArrowUp', 0, 'ArrowUp'); await P.settle();
  ok('ordre des pages : la seconde passe en tête (site.yaml)', /pages:\s*\n\s*- title: Conseils aux grimpeurs/.test(fs.readFileSync(path.join(TOPO_DIR, 'sites/demo/site.yaml'), 'utf8')), fs.readFileSync(path.join(TOPO_DIR, 'sites/demo/site.yaml'), 'utf8').split('pages:')[1] || '');
  await P.ev(`document.querySelector('.doctools .docfsbtn').click()`); await sleep(200);
  ok('plein écran, puis Échap en sort', await P.ev(`document.querySelector('.doced').classList.contains('docfs')`) &&
    await (async () => { await P.ev(`document.querySelector('.docta').focus()`); await P.press('Escape', 0, 'Escape'); await sleep(200); return P.ev(`!document.querySelector('.doced').classList.contains('docfs')`); })());
  if (process.env.TYPST) {
    await P.ev(`if (!PV.isOpen()) PV.toggle()`);
    await P.waitFor(`document.querySelectorAll('.pvpages img').length > 0 || !document.querySelector('.pverr').hidden`, 90000).catch(() => {});
    ok('aperçu PDF : la page seule', await P.ev(`document.querySelectorAll('.pvpages img').length > 0 && document.querySelector('.pverr').hidden`), await P.ev(`document.querySelector('.pverr').textContent`));
    await P.ev(`if (PV.isOpen()) PV.toggle()`);
  }
  await P.ev(`[...document.querySelectorAll('.pg-item')].find(li => li.querySelector('a').textContent === 'Histoire').querySelector('.kebab, button[aria-haspopup]').click()`); await sleep(200);
  await P.ev(`[...document.querySelectorAll('.menu button, .menu [role=menuitem]')].find(b => /Supprimer/.test(b.textContent)).click()`); await sleep(300);
  await P.ev(`[...document.querySelectorAll('.modal.dlg .btn')].find(b => b.textContent === 'Supprimer').click()`); await P.settle();
  ok('supprimer une page : retirée de la liste et de site.yaml', await P.ev(`document.querySelectorAll('.pg-item').length === 1`) && !/title: Histoire/.test(fs.readFileSync(path.join(TOPO_DIR, 'sites/demo/site.yaml'), 'utf8')));
  // Onglet « Pages » du topo : l'introduction est une page comme les autres, en tête, suivie des pages des sites
  await P.goto(BASE + '/edit/topo/' + topo + '/_infos');
  await P.waitFor(`!!document.querySelector('#open-intro')`); await sleep(300);
  await P.click('#open-intro');
  await P.waitFor(`!!document.querySelector('.pg-main .docta')`); await sleep(400);
  ok('topo › Pages : l\'introduction s\'ouvre en tête, puis les pages du site', await P.ev(`location.pathname.endsWith('/_pages/intro') && document.querySelector('.pg-item.on').dataset.key === 'intro' &&
    document.querySelectorAll('.pg-item')[0].dataset.key === 'intro' && [...document.querySelectorAll('.pg-item')].some(li => li.dataset.key.startsWith('demo/')) && !document.querySelector('.pg-intro .kebab')`));
  const introFile = () => { const m = fs.readFileSync(path.join(TOPO_DIR, 'topo.yaml'), 'utf8').match(/^intro: (.+)$/m); return m ? fs.readFileSync(path.join(TOPO_DIR, m[1].trim()), 'utf8') : ''; };
  await typeInPage('\n\nUn mot de l\'introduction.');
  await P.settle();
  ok('introduction : enregistrée toute seule (comme une page)', introFile().includes('Un mot de l\'introduction.'), introFile().slice(-80));
  await P.ev(`[...document.querySelectorAll('.pg-item a')].find(a => a.closest('.pg-item').dataset.key.startsWith('demo/')).click()`);
  await P.waitFor(`!!document.querySelector('.pg-title-in')`); await sleep(400);
  ok('topo › Pages : on passe de l\'introduction à une page de site', await P.ev(`location.pathname.includes('/_pages/demo/') && document.querySelector('.pg-item.on').dataset.key.startsWith('demo/')`));
  if (process.env.TYPST) {
    await P.ev(`[...document.querySelectorAll('.pg-item a')].find(a => a.closest('.pg-item').dataset.key === 'intro').click()`);
    await P.waitFor(`!!document.querySelector('.docta') && !document.querySelector('.pg-title-in')`); await sleep(300);
    await typeInPage(' BROUILLON-INTRO');
    await P.ev(`if (!PV.isOpen()) PV.toggle()`);
    await P.waitFor(`document.querySelectorAll('.pvpages img').length > 0 || !document.querySelector('.pverr').hidden`, 90000).catch(() => {});
    ok('aperçu PDF de l\'introduction (premières pages)', await P.ev(`document.querySelectorAll('.pvpages img').length > 0 && document.querySelector('.pverr').hidden`), await P.ev(`document.querySelector('.pverr').textContent`));
    await P.ev(`if (PV.isOpen()) PV.toggle()`);
    await P.settle();
  }
  await P.goto(BASE + '/edit/site/demo/_infos');
  await P.waitFor(`!!document.querySelector('#site-draft')`); await sleep(400);
  // Description du site : même éditeur que les pages (mode du dernier choix : on repasse en visuel), enregistrée
  // dans site.yaml avec la fiche ; l'ouverture de la fiche ne fait pas sauter la page jusqu'à l'éditeur
  ok('description du site : éditeur de pages, page non défilée à l\'ouverture', await P.ev(`!!document.querySelector('.sitedesc .doced') && document.querySelector('.pagescroll').scrollTop === 0`));
  if (await P.ev(`document.querySelector('.sitedesc .docmode').getAttribute('aria-pressed') === 'true'`)) { await P.ev(`document.querySelector('.sitedesc .docmode').click()`); await P.settle(); }
  await P.waitFor(`document.querySelector('.sitedesc .docvis').contentEditable === 'true'`);
  await P.ev(`(()=>{const v=document.querySelector('.sitedesc .docvis'); v.focus(); const r=document.createRange(); r.selectNodeContents(v.lastElementChild); r.collapse(false); getSelection().removeAllRanges(); getSelection().addRange(r);})()`);
  await P.press('Enter', 0, 'Enter'); await P.send('Input.insertText', { text: 'Rocher ' });
  await P.ev(`(()=>{const b=[...document.querySelectorAll('.sitedesc .doctools-vis button')].find(b=>b.getAttribute('aria-label').startsWith('Gras')); b.dispatchEvent(new MouseEvent('mousedown',{bubbles:true,cancelable:true})); b.click();})()`);
  await P.send('Input.insertText', { text: 'rugueux' });
  await P.ev(`document.dispatchEvent(new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true }))`); await P.settle();
  ok('description du site : écrite en visuel, enregistrée en Markdown', /description: \|[\s\S]*Rocher \*\*rugueux\*\*/.test(fs.readFileSync(path.join(TOPO_DIR, 'sites/demo/site.yaml'), 'utf8')),
    fs.readFileSync(path.join(TOPO_DIR, 'sites/demo/site.yaml'), 'utf8').split('approach:')[0]);
  // Site en construction : la case de la fiche écrit draft: true dans site.yaml, la décocher retire la clé
  const siteYaml = () => fs.readFileSync(path.join(TOPO_DIR, 'sites/demo/site.yaml'), 'utf8');
  const saveSite = async () => { await P.ev(`document.dispatchEvent(new KeyboardEvent('keydown', { key: 's', ctrlKey: true, bubbles: true }))`); await P.settle(); };
  await P.ev(`document.querySelector('#site-draft').click()`); await saveSite();
  ok('site en construction : draft: true écrit', /^draft: true$/m.test(siteYaml()) && await P.ev(`document.querySelector('.draftfield .note').classList.contains('warn')`), siteYaml().split('\n').slice(0, 3).join(' | '));
  await P.ev(`document.querySelector('#site-draft').click()`); await saveSite();
  ok('site en construction : décochée, clé retirée', !/draft:/.test(siteYaml()));
  // Grande voie : l'étiquette d'une longueur se glisse comme une cotation, enregistrée dans pitch_pos (ticket 79) ;
  // G (cotation : position automatique) la remet en place
  const pilier = path.join(TOPO_DIR, 'sites/demo/sectors/02-pilier-vigie.yaml');
  // cotation à cheval sur deux niveaux (6c/7a) : tracé et liseré en dégradé ; même cotation sur une longueur de la
  // grande voie 1 : son morceau aussi, et c'est elle qui donne la cotation de la voie dans la liste
  const pilierAvant = fs.readFileSync(pilier, 'utf8');
  fs.writeFileSync(pilier, pilierAvant.replace('grade: 6c\n', 'grade: 6c/7a\n').replace('{grade: 6a,', '{grade: 6c/7a,'));
  await P.goto(BASE + '/edit/site/demo/pilier-vigie');
  await P.waitFor(`!!(window.__topoEditor && document.querySelector('#routes'))`); await P.settle();
  const fade = JSON.parse(await P.ev(`JSON.stringify((() => {
    const id = n => __topoEditor.S.routes.find(r => r.num === n).id, st = q => (document.querySelector(q) || { getAttribute() {} }).getAttribute('stroke') || '';
    const stops = u => [...document.querySelectorAll((u.match(/#[\\w-]+/) || ['#x'])[0] + ' stop')].map(x => x.getAttribute('stop-color'));
    return { line: stops(st('path[data-line="' + id('3') + '"]')), badge: stops(st('[data-badge="' + id('3') + '"] rect')), plain: st('path[data-line="' + id('2') + '"]'),
      text: [...document.querySelectorAll('[data-gtag="' + id('3') + '"] text:last-child tspan')].map(x => x.textContent + x.getAttribute('fill')),
      pieces: [...document.querySelectorAll('.pitchseg')].map(x => x.getAttribute('stroke').startsWith('url(')), list: document.querySelector('#routes').textContent };
  })())`));
  ok('6c/7a : tracé et liseré en dégradé, voie simple unie', fade.line.length === 2 && fade.line[0] !== fade.line[1] && String(fade.badge) === String(fade.line) && /^#/.test(fade.plain), JSON.stringify(fade));
  ok('6c/7a : chaque moitié écrite dans sa couleur', String(fade.text) === '6c/' + fade.line[0] + ',7a' + fade.line[1], String(fade.text));
  ok('longueur 6c/7a : seul son morceau est en dégradé, la voie est 6c/7a dans la liste', String(fade.pieces) === 'false,true,false' && (fade.list.match(/6c\/7a/g) || []).length === 2, JSON.stringify(fade));
  const pills = JSON.parse(await P.ev(`JSON.stringify(['2', '3'].map(n => getComputedStyle(document.querySelector('#routes li[data-id="' + __topoEditor.S.routes.find(r => r.num === n).id + '"] .pill')).backgroundImage))`));
  ok('6c/7a dans la liste : pastille en dégradé, voie simple unie', pills[0] === 'none' && /^linear-gradient/.test(pills[1]), JSON.stringify(pills));
  fs.writeFileSync(pilier, pilierAvant);
  await P.goto(BASE + '/edit/site/demo/pilier-vigie');
  await P.waitFor(`!!(window.__topoEditor && document.querySelector('#routes'))`); await P.settle();
  await P.ev(`__topoEditor.setMode('select')`);
  // pastille de la grande voie 1 (5b, 6a, 5c : deux tranches) : liseré en dégradé ; la voie 2 (5a) : couleur unie
  const bstroke = n => P.ev(`(document.querySelector('[data-badge="' + __topoEditor.S.routes.find(r => r.num === '${n}').id + '"] rect') || {}).getAttribute?.('stroke')`);
  const [bs1, bs2] = [await bstroke('1'), await bstroke('2')];
  ok('pastille de grande voie : liseré en dégradé', /^url\(#bgrad-/.test(bs1 || '') && /^#/.test(bs2 || '') && await P.ev(`document.querySelectorAll('linearGradient[id^="bgrad-"] stop').length`) === 2, bs1 + ' ' + bs2);
  const l2 = `[data-pltag][data-pitch="2"]`;
  await P.waitFor(`!!document.querySelector('${l2}')`);
  const [lx, ly] = await P.center(l2);
  await P.drag(lx, ly, lx + 40, ly + 25); await sleep(300);
  const [mx2, my2] = await P.center(l2);
  await P.ev(`__topoEditor.flush()`); await P.settle();
  const pyaml = fs.readFileSync(pilier, 'utf8');
  ok('grande voie : étiquette L2 glissée et enregistrée (pitch_pos)', Math.abs(mx2 - lx - 40) < 4 && Math.abs(my2 - ly - 25) < 4 && /pitch_pos: \{2: \[/.test(pyaml),
    JSON.stringify([lx, ly, mx2, my2]) + ' ' + (pyaml.match(/pitch_pos.*/) || [''])[0]);
  await P.ev(`__topoEditor.selectRoute(__topoEditor.S.routes.find(r => r.num === '1').id)`); await sleep(200);
  await P.ev(`document.activeElement && document.activeElement.blur()`);
  await P.press('g', 0, 'KeyG'); await sleep(300);
  await P.ev(`__topoEditor.flush()`); await P.settle();
  ok('grande voie : G remet l\'étiquette L2 à sa place automatique', !/pitch_pos/.test(fs.readFileSync(pilier, 'utf8')));
  // Variante (ticket 81) : « + Variante de cette voie » sur la 2 donne 2b, placée après elle ; aucun autre numéro ne bouge
  await P.ev(`__topoEditor.selectRoute(__topoEditor.S.routes.find(r => r.num === '2').id)`); await sleep(200);
  await P.ev(`document.querySelector('#f-routemenu').click()`); await sleep(200);
  await P.ev(`[...document.querySelectorAll('.menu .menuitem')].find(b => b.textContent.startsWith('+ Variante')).click()`); await sleep(200);
  await P.ev(`__topoEditor.flush()`); await P.settle();
  const vnums = await P.ev(`__topoEditor.S.routes.map(r => r.num).join(',')`);
  ok('variante : 2b après la 2, numéros inchangés', vnums === '1,2,2b,3,4' && /num: "?2b"?$/m.test(fs.readFileSync(pilier, 'utf8')), vnums);
  // Variante tracée depuis un point de la voie d'origine : premier clic sur le point 1 de la voie 2 (aimant) → départ
  // commun from: {route: "2", point: 1} ; un point ajouté avant lui sur la voie 2 : l'indice suit (point 2)
  const scr2 = (x, y) => P.ev(`(()=>{const S=__topoEditor.S, st=document.querySelector('#stage').getBoundingClientRect(); return [st.x+S.view.tx+${x}*S.W*S.view.s, st.y+S.view.ty+${y}*S.H*S.view.s];})()`);
  await P.ev(`__topoEditor.setMode('draw')`); await sleep(100);
  for (const [x, y] of [[0.462, 0.702], [0.55, 0.40]]) { const [sx, sy] = await scr2(x, y); await P.clickAt(sx, sy); await sleep(250); }
  await P.ev(`__topoEditor.setMode('select')`);
  await P.ev(`__topoEditor.flush()`); await P.settle();
  const vfrom = await P.ev(`JSON.stringify(__topoEditor.S.routes.find(r => r.num === '2b').line.from)`);
  ok('variante : tracée depuis le point 1 de la voie 2 (départ commun)', /"route":"2","point":1/.test(vfrom) && /from: \{route: "2", point: 1\}/.test(fs.readFileSync(pilier, 'utf8')), vfrom);
  await P.ev(`(()=>{const r=__topoEditor.S.routes.find(r => r.num === '2'); r.line.points.splice(1, 0, [0.455, 0.80]); r.line.belays = []; })()`);
  await P.ev(`__topoEditor.flush()`); await P.settle();
  ok('variante : l\'indice du point de départ suit un point ajouté avant lui', /from: \{route: "2", point: 2\}/.test(fs.readFileSync(pilier, 'utf8')),
    (fs.readFileSync(pilier, 'utf8').match(/from:.*/) || [''])[0]);
  // voie existante transformée en variante : son premier point glissé sur le point 1 de la voie 3 (aimant) → elle en part
  await P.ev(`__topoEditor.selectRoute(__topoEditor.S.routes.find(r => r.num === '4').id)`); await P.ev(`__topoEditor.setMode('select')`); await sleep(200);
  { const [ax, ay] = await scr2(0.82, 0.92), [bx, by] = await scr2(0.652, 0.682); await P.drag(ax, ay, bx, by); await sleep(300); }
  await P.ev(`__topoEditor.flush()`); await P.settle();
  const v4 = await P.ev(`JSON.stringify(__topoEditor.S.routes.find(r => r.num === '4').line.from)`);
  ok('variante : premier point d\'une voie existante glissé sur la voie 3 → départ commun', /from: \{route: "3", point: 1\}/.test(fs.readFileSync(pilier, 'utf8')), v4);
  // l'inverse : un point de la voie d'origine (point 1 de la voie 1) amené sur le pied de la voie 2 → la 2 en part
  await P.ev(`__topoEditor.selectRoute(__topoEditor.S.routes.find(r => r.num === '1').id)`); await sleep(200);
  { const [ax, ay] = await scr2(0.21, 0.76), [bx, by] = await scr2(0.452, 0.918); await P.drag(ax, ay, bx, by); await sleep(300); }
  await P.ev(`__topoEditor.flush()`); await P.settle();
  ok('variante : point de la voie d\'origine glissé sur le pied d\'une voie → départ commun', /from: \{route: "1", point: 1\}/.test(fs.readFileSync(pilier, 'utf8')),
    await P.ev(`JSON.stringify(__topoEditor.S.routes.find(r => r.num === '2').line.from)`));
  // Annuler / rétablir (Autosave.history) sur les trois pages de formulaire : modifier, Annuler, Rétablir, Annuler
  const undoRedo = async (name, url, ready, edit, value) => {
    await P.goto(BASE + url);
    await P.waitFor(ready); await P.settle();
    const un = `document.querySelector('button[title="Annuler (Ctrl+Z)"]')`, re = `document.querySelector('button[title="Rétablir (Ctrl+Maj+Z)"]')`;
    const v0 = await P.ev(value);
    await P.ev(edit);
    const v1 = await P.ev(value);
    await P.waitFor(`!${un}.disabled`);
    await P.ev(`${un}.click()`);
    const v2 = await P.ev(value);
    await P.waitFor(`!${re}.disabled`);
    await P.ev(`${re}.click()`);
    const v3 = await P.ev(value);
    await P.ev(`${un}.click()`);
    const v4 = await P.ev(value);
    await P.settle();
    ok(name + ' : annuler / rétablir', v1 !== v0 && v2 === v0 && v3 === v1 && v4 === v0, JSON.stringify([v0, v1, v2, v3, v4]));
  };
  await undoRedo('fiche du site', '/edit/site/demo/_infos', `!!document.querySelector('#site-draft')`,
    `document.querySelector('#site-draft').click()`, `document.querySelector('#site-draft').checked`);
  const topoTitle = `[...document.querySelectorAll('label.fld')].find(l => l.querySelector('.lbl').textContent === 'Titre').querySelector('input')`;
  await undoRedo('informations du topo', '/edit/topo/' + topo + '/_infos', `!!document.querySelector('#open-intro')`,
    `(() => { const i = ${topoTitle}; i.value += ' bis'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`, `${topoTitle}.value`);
  await undoRedo('apparence', '/edit/topo/' + topo + '/_apparence', `!!document.querySelector('#pitch-labels')`,
    `document.querySelector('#pitch-labels').click()`, `document.querySelector('#pitch-labels').checked`);
  // Changer la langue principale (retirée des langues publiées en plus) : une seule étape, un Annuler rend les deux
  await P.goto(BASE + '/edit/topo/' + topo + '/_infos'); await P.waitFor(`!!document.querySelector('#open-intro')`); await P.settle();
  const langVal = `(() => { const s = [...document.querySelectorAll('label.fld')].find(l => l.querySelector('.lbl').textContent === 'Langue').querySelector('select'); return s.value + '+' + [...document.querySelectorAll('#fld-langs input')].filter(i => i.checked).length; })()`;
  if (await P.ev(langVal) === 'fr+0') { await P.click('#fld-langs input'); await sleep(300); }
  const l0 = await P.ev(langVal);
  await P.ev(`(() => { const s = [...document.querySelectorAll('label.fld')].find(l => l.querySelector('.lbl').textContent === 'Langue').querySelector('select'); s.value = 'en'; s.dispatchEvent(new Event('change', { bubbles: true })); })()`); await sleep(300);
  const l1 = await P.ev(langVal);
  await P.ev(`document.querySelector('button[title="Annuler (Ctrl+Z)"]').click()`); await sleep(300);
  ok('langue principale : un seul Annuler rend la langue et les langues publiées', l0 === 'fr+1' && l1 === 'en+0' && await P.ev(langVal) === l0, JSON.stringify([l0, l1, await P.ev(langVal)]));
  await P.settle();

  // Boutons des messages, après une autre modification annulée (l'annulation recrée les voies) : ils agissent sur la
  // voie affichée, et seulement sur ce qu'ils annoncent
  await P.goto(BASE + '/edit/site/demo/mur-echauffement');
  await P.waitFor(`!!(window.__topoEditor && document.querySelector('#routes'))`); await P.settle();
  const nums = `S.routes.map(r => r.num).join()`, nums0 = await P.ev(nums), undos0 = await P.ev(`S.undo.length`);
  const toastBtn = async t => { await P.ev(`[...document.querySelectorAll('.toast .toastbtn')].filter(b => b.textContent === ${JSON.stringify(t)}).pop().click()`); await sleep(300); };
  const rename = async v => { await P.ev(`(() => { const i = document.querySelector('#f-name'); i.focus(); i.value = ${JSON.stringify(v)}; i.dispatchEvent(new Event('input', { bubbles: true })); i.blur(); S.typing = false; })()`); await sleep(200); };
  const undoAll = async () => { for (let i = 0; i < 20 && await P.ev(`S.undo.length`) > undos0; i++) await undo(); await P.ev(`document.querySelectorAll('.toast').forEach(t => t.remove())`); };
  await P.ev(`selectRoute(S.routes[3].id)`); await sleep(200);
  await P.ev(`(() => { const i = document.querySelector('#f-num'); i.focus(); i.value = '2'; i.dispatchEvent(new Event('input', { bubbles: true })); i.dispatchEvent(new Event('change', { bubbles: true })); i.blur(); })()`); await sleep(300);
  const nums1 = await P.ev(nums);
  await rename('Autre nom'); await undo(); await toastBtn('Annuler');
  ok('message « Voie 4 passée en 2 » : Annuler rend tous les numéros', nums1 !== nums0 && await P.ev(nums) === nums0, [nums0, nums1, await P.ev(nums)].join(' / '));
  await undoAll();
  await P.ev(`selectRoute(S.routes[3].id); moveRoute(-1)`); await sleep(300);
  await rename('Autre nom'); await undo(); await toastBtn('Garder les numéros');
  ok('message « Voie 4 devenue 3 » : Garder les numéros agit encore', await P.ev(`[...S.routes].map(r => r.num).slice(0, 4).join()`) === '1,2,4,3', await P.ev(nums));
  await undoAll();
  await P.ev(`selectRoute(S.routes[0].id); chooseRoute(selRoute())`); await sleep(200);
  await P.ev(`selRoute().choice.why = 'Pour la vue'; unchooseRoute(selRoute())`); await sleep(200);
  await rename('Autre nom'); await toastBtn('Annuler');
  ok('message « retirée des voies choisies » : Annuler ne défait que ce retrait', await P.ev(`S.routes[0].choice?.why === 'Pour la vue' && S.routes[0].name === 'Autre nom'`), await P.ev(`JSON.stringify([S.routes[0].choice, S.routes[0].name])`));
  await undoAll();
  await P.ev(`selectRoute(S.routes[0].id); addPitch(selRoute()); addPitch(selRoute())`); await sleep(300);
  const nBelays = await P.ev(`selRoute().line.belays.length`);
  await rename('Autre nom'); await undo(); await toastBtn('Ajouter le relais'); await sleep(500);
  ok('message « placez son relais » : Ajouter le relais agit encore', await P.ev(`selRoute().line.belays.length`) === nBelays + 1);
  await undoAll();
  ok('messages : tout annulé', await P.ev(nums) === nums0);
  await P.ev(`AS.flush()`); await P.settle();

  // Erreur de champ (Autosave.fieldErrors) : titre du topo vidé, message et champ marqué ; Annuler les retire
  await P.goto(BASE + '/edit/topo/' + topo + '/_infos'); await P.waitFor(`!!document.querySelector('#open-intro')`); await P.settle();
  const titleErr = `(() => { const i = ${topoTitle}, e = i.closest('label').parentElement.querySelector('.fielderr'); return JSON.stringify([e.hidden, e.textContent, i.classList.contains('bad')]); })()`;
  await P.ev(`(() => { const i = ${topoTitle}; i.value = ''; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
  const errOn = await P.ev(titleErr);
  await P.ev(`document.querySelector('button[title="Annuler (Ctrl+Z)"]').click()`);
  const errOff = await P.ev(titleErr);
  await P.settle();
  ok('erreur de champ : affichée puis retirée par Annuler', errOn === JSON.stringify([false, 'Le titre est obligatoire.', true]) && errOff === JSON.stringify([true, '', false]), errOn + ' ' + errOff);
  // Fichier changé ailleurs : bandeau, « Recharger » (sauf le site, rechargé tout seul sans modification en cours),
  // puis « Garder ma version » après une modification : la version de la page est écrite
  const conflictFlow = async (name, url, ready, files, edit, mine, autoReload) => {
    const read = () => files.map(f => fs.existsSync(f) ? fs.readFileSync(f, 'utf8') : '').join('\n');
    const poll = `window.dispatchEvent(new Event('focus'))`, bar = `!!document.querySelector('#conflict-reload')`;
    await P.goto(BASE + url); await P.waitFor(ready); await P.settle();
    await sleep(1100); // date de fichier distincte
    fs.appendFileSync(files[0], '# changé ailleurs 1\n');
    await P.ev(poll);
    if (autoReload) await P.waitFor(`[...document.querySelectorAll('.toast')].some(t => /modifié ailleurs/.test(t.textContent))`);
    else { await P.waitFor(bar); await P.ev(`document.querySelector('#conflict-reload').click()`); await P.waitFor(`!${bar}`); }
    await P.settle();
    const kept = read().includes('# changé ailleurs 1');
    await sleep(1100);
    fs.appendFileSync(files[0], '# changé ailleurs 2\n');
    await P.ev(edit);
    await P.ev(poll);
    await P.waitFor(bar);
    const keep = `[...document.querySelectorAll('.modal .btn')].find(b => b.textContent === 'Remplacer par ma version')`;
    await P.ev(`document.querySelector('#conflict-keep').click()`);
    await P.waitFor(`!!${keep}`); await P.ev(`${keep}.click()`);
    await P.waitFor(`!${bar}`);
    let ok2 = false;
    for (let i = 0; i < 75 && !ok2; i++) { await sleep(200); ok2 = mine.test(read()); }
    await P.settle();
    ok(name + ' : conflit, rechargement, « Garder ma version »', kept && ok2, read().slice(0, 200));
  };
  await conflictFlow('informations du topo', '/edit/topo/' + topo + '/_infos', `!!document.querySelector('#open-intro')`, [path.join(TOPO_DIR, 'topo.yaml')],
    `(() => { const i = ${topoTitle}; i.value += ' MIEN'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`, /^title: .*MIEN$/m);
  await conflictFlow('fiche du site', '/edit/site/demo/_infos', `!!document.querySelector('#site-draft')`, [path.join(TOPO_DIR, 'sites/demo/site.yaml')],
    `document.querySelector('#site-draft').click()`, /^draft: true$/m, true);
  await conflictFlow('apparence', '/edit/topo/' + topo + '/_apparence', `!!document.querySelector('#pitch-labels')`, [path.join(TOPO_DIR, 'topo.yaml'), path.join(TOPO_DIR, 'theme/theme.yaml')],
    `document.querySelector('#pitch-labels').click()`, /labels: false/);
  // téléphone : le nom du secteur du fil d'Ariane reste lisible, sans débordement horizontal
  await P.send('Emulation.setDeviceMetricsOverride', { width: 375, height: 812, deviceScaleFactor: 1, mobile: false });
  await P.goto(BASE + '/edit/site/demo/mur-echauffement');
  await P.waitFor(`!!(window.__topoEditor && document.querySelector('#routes'))`); await P.settle();
  const crumb = await P.ev(`(() => { const s = document.querySelector('.crumb select'); const r = s.getBoundingClientRect(); const cv = document.createElement('canvas').getContext('2d'); cv.font = getComputedStyle(s).font; return JSON.stringify({ sw: document.documentElement.scrollWidth, iw: innerWidth, right: r.right, room: r.width - 40, need: cv.measureText(s.options[s.selectedIndex].textContent).width }); })()`);
  const cr = JSON.parse(crumb);
  ok('téléphone : pas de débordement horizontal', cr.sw === cr.iw, crumb);
  ok('téléphone : nom du secteur entier dans le fil d\'Ariane', cr.right <= cr.iw && cr.need <= cr.room, crumb);
  await P.send('Emulation.setDeviceMetricsOverride', { width: 1366, height: 768, deviceScaleFactor: 1, mobile: false });
  ok('parcours : aucune erreur console', P.errs.length === 0, JSON.stringify(P.errs));
  if (process.env.SHOW_YAML) console.log('----- YAML -----\n' + yaml);
} catch (e) {
  ok('exécution', false, e.stack || String(e));
} finally {
  if (P) await P.close();
  // laisser Chromium finir d'écrire son profil : sinon le nettoyage du dossier temporaire du test échoue (« directory not empty »)
  const gone = new Promise(r => chr.once('exit', r));
  chr.kill();
  await Promise.race([gone, sleep(5000)]);
  await sleep(1500);
}
process.exit(failed ? 1 : 0);
