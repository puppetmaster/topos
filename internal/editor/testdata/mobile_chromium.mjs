// Téléphone (375 × 812, événements tactiles) dans Chromium headless (protocole CDP, sans dépendance) : tracé d'une
// voie au doigt ; la voie créée ouvre la feuille, le champ Nom y garde le curseur (la souris simulée qui suit le doigt
// ne le lui retire pas) et reste à l'écran quand le clavier virtuel rétrécit la fenêtre (Android : adjustResize).
// Lancé par TestMobileChromium (mobile_chromium_test.go) ; à la main :
//   BASE=http://127.0.0.1:8080 CHROMIUM=chromium TOPO_DIR=<copie de examples/demo> WORK=<dossier vide> node mobile_chromium.mjs
import fs from 'node:fs';
import path from 'node:path';
import { spawn } from 'node:child_process';

const { BASE, CHROMIUM = 'chromium', TOPO_DIR, WORK } = process.env;
if (!BASE || !TOPO_DIR || !WORK) { console.error('BASE, TOPO_DIR et WORK sont obligatoires'); process.exit(2); }
const sleep = ms => new Promise(r => setTimeout(r, ms));
let failed = 0;
const ok = (name, cond, extra = '') => { console.log((cond ? 'OK    ' : 'ECHEC ') + name + (extra !== '' ? ' : ' + extra : '')); if (!cond) failed++; };

const profile = path.join(WORK, 'profile');
fs.mkdirSync(profile, { recursive: true });
const flags = ['--headless', '--remote-debugging-port=0', '--user-data-dir=' + profile, '--no-first-run', '--disable-gpu', '--lang=fr', '--accept-lang=fr'];
if (process.env.CI) flags.push('--no-sandbox');
const chr = spawn(CHROMIUM, [...flags, 'about:blank'], { stdio: ['ignore', 'ignore', 'pipe'] });
let chrErr = '';
chr.stderr.on('data', d => { if (chrErr.length < 4000) chrErr += d; });
let port = 0;
for (let i = 0; i < 300 && !port; i++) { try { port = +fs.readFileSync(path.join(profile, 'DevToolsActivePort'), 'utf8').split('\n')[0]; } catch (e) { await sleep(200); } }
if (!port) { chr.kill(); console.error('Chromium injoignable\n' + chrErr); process.exit(2); }

async function openTab(width, height) {
  const tab = await (await fetch(`http://127.0.0.1:${port}/json/new?about:blank`, { method: 'PUT' })).json();
  const ws = new WebSocket(tab.webSocketDebuggerUrl);
  await new Promise(r => { ws.onopen = r; });
  let id = 0;
  const pend = new Map();
  const errs = [];
  ws.onmessage = m => {
    const d = JSON.parse(m.data);
    if (d.id && pend.has(d.id)) { pend.get(d.id)(d); pend.delete(d.id); }
    else if (d.method === 'Runtime.exceptionThrown') errs.push('exception ' + (d.params.exceptionDetails.exception?.description || d.params.exceptionDetails.text));
    else if (d.method === 'Page.javascriptDialogOpening') send('Page.handleJavaScriptDialog', { accept: true });
  };
  const send = (method, params = {}) => new Promise((res, rej) => { const i = ++id; pend.set(i, d => d.error ? rej(new Error(method + ' ' + JSON.stringify(d.error))) : res(d.result)); ws.send(JSON.stringify({ id: i, method, params })); });
  const ev = async expr => { const r = await send('Runtime.evaluate', { expression: expr, awaitPromise: true, returnByValue: true }); if (r.exceptionDetails) throw new Error(JSON.stringify(r.exceptionDetails.exception?.description || r.exceptionDetails)); return r.result.value; };
  const waitFor = async (expr, ms = 15000) => { const t = Date.now(); let last; while (Date.now() - t < ms) { try { if (await ev(expr)) return true; } catch (e) { last = e; } await sleep(100); } throw new Error('délai dépassé : ' + expr + (last ? ' ' + last.message : '')); };
  await send('Page.enable'); await send('Runtime.enable');
  const metrics = h => send('Emulation.setDeviceMetricsOverride', { width, height: h, deviceScaleFactor: 2, mobile: true });
  await metrics(height);
  await send('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 5 });
  const tap = async (x, y) => {
    await send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y, id: 0 }] }); await sleep(50);
    await send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] }); await sleep(200);
  };
  const goto = async url => { errs.length = 0; await send('Page.navigate', { url }); await sleep(300); };
  return { ev, send, waitFor, tap, goto, metrics, errs, close: async () => { try { await fetch(`http://127.0.0.1:${port}/json/close/${tab.id}`); } catch (e) { /* ignoré */ } } };
}

const E = 'window.__topoEditor';
let P;
try {
  P = await openTab(375, 812);
  await P.goto(BASE + '/edit/site/demo/mur-echauffement');
  await P.waitFor(`!!(window.__topoEditor && document.querySelector('#routes'))`); await sleep(1000);
  const sheetAt = () => P.ev(`document.querySelector('#f-side').dataset.sheet`);
  // vue : part de la photo à l'écran, et bords du cadre par rapport à la zone de la photo que la feuille ne couvre pas
  const look = () => P.ev(`(()=>{const i=document.querySelector('#world img').getBoundingClientRect(), s=document.querySelector('#stage').getBoundingClientRect(), f=document.querySelector('#f-side').getBoundingClientRect(), m=document.querySelector('#f-mini');
    return { w: i.width/s.width, top: i.top-s.top, under: i.bottom-f.top, h: i.height/s.height, mini: m.offsetWidth>0, sel: ${E}.S.sel }; })()`);
  let lk = await look();
  ok('téléphone, aucune voie choisie : photo entière, liste des voies dessous', await sheetAt() === 'apercu' && lk.sel === null && lk.w <= 1 && lk.top >= 0 && lk.under <= 0 && !lk.mini && await P.ev(`document.querySelector('#routes li').getBoundingClientRect().bottom < innerHeight`), JSON.stringify(lk));
  const mid = sel => P.ev(`(()=>{const b=document.querySelector(${JSON.stringify(sel)}).getBoundingClientRect(); return [b.x+b.width/2,b.y+b.height/2];})()`);
  await P.tap(...await mid('#routes li:nth-child(2) .nm')); await sleep(600);
  lk = await look();
  ok('voie choisie dans la liste : photo en hauteur, vignette, feuille fermée', await sheetAt() === 'ferme' && lk.sel !== null && lk.w > 1.3 && lk.h > 0.9 && lk.mini, JSON.stringify(lk));
  ok('barre d\'outils : tout tient à l\'écran', await P.ev(`[...document.querySelectorAll('.toolbar button')].filter(b=>b.offsetWidth).every(b=>{const r=b.getBoundingClientRect(); return r.left>=0 && r.right<=innerWidth && document.elementFromPoint(r.x+r.width/2,r.y+r.height/2)?.closest('button')===b;})`));
  const tx0 = await P.ev(`${E}.S.view.tx`);
  await P.tap(...await P.ev(`(()=>{const b=document.querySelector('#f-mini').getBoundingClientRect(); return [b.right-4,b.y+b.height/2];})()`));
  ok('vignette touchée : la vue se déplace, la voie reste choisie', await P.ev(`${E}.S.view.tx`) < tx0 && (await look()).sel === lk.sel, tx0 + ' → ' + await P.ev(`${E}.S.view.tx`));
  // zoomée à la main, la vue garde son échelle au changement de voie ; la voie suivante y est amenée
  await P.ev(`zoomBy(1.8)`); await sleep(300);
  const zs = await P.ev(`${E}.S.view.s`);
  await P.tap(...await mid('#f-sheet-next')); await sleep(600);
  ok('zoom fait à la main gardé d\'une voie à l\'autre', Math.abs(await P.ev(`${E}.S.view.s`) / zs - 1) < 0.01 && await P.ev(`${E}.S.sel`) !== lk.sel);
  await P.ev(`document.querySelector('#f-fit').click()`); await sleep(300);
  ok('Ajuster : photo entière', (await look()).w <= 1);
  ok('en-tête : retour, secteur, annuler et ⋯ sur une ligne', await P.ev(`(()=>{const v=[...document.querySelectorAll('.apphead button, .apphead a')].filter(b=>b.offsetWidth).map(b=>b.getBoundingClientRect()); return v.length===3 && v.every(b=>Math.abs(b.y+b.height/2-v[0].y-v[0].height/2)<4) && document.querySelector('.crumb select').offsetWidth>80 && document.querySelector('.appbar').offsetHeight<70;})()`));
  await P.tap(...await mid('.morebtn')); await sleep(300);
  ok('⋯ : Rétablir, Aperçu et Publier y sont', await P.ev(`(()=>{const t=[...document.querySelectorAll('.menu .menuitem, .menu button')].map(b=>b.textContent).join('|'); return /Rétablir/.test(t) && /Aperçu/.test(t) && /Publier/.test(t);})()`));
  await P.ev(`document.dispatchEvent(new KeyboardEvent('keydown',{key:'Escape',bubbles:true}))`); await P.ev(`document.querySelector('.menu') && document.body.dispatchEvent(new PointerEvent('pointerdown',{bubbles:true}))`); await sleep(200);
  await P.tap(...await mid('#f-fiche')); await sleep(600);
  ok('fiche : l\'essentiel, le reste replié', await P.ev(`(()=>{const m=document.querySelector('#f-more'); return !m.open && document.querySelector('#f-length').offsetWidth>0 && !document.querySelector('#f-status').checkVisibility() && m.contains(document.querySelector('#f-bigwall')) && m.contains(document.querySelector('#f-onphoto'));})()`));
  ok('fiche : le nom et le numéro une seule fois, dans l\'en-tête de la feuille', await P.ev(`(()=>{const n=document.querySelector('#f-name'), g=document.querySelector('#f-grade').getBoundingClientRect(); return n.closest('.sheethead') && n.offsetWidth>60 && document.querySelector('#f-sheet-title').offsetWidth===0 && document.querySelector('.detailhead').offsetWidth===0 && document.querySelector('#f-routemenu').offsetWidth>0 && g.bottom<innerHeight-100;})()`));
  await P.ev(`setSheet('apercu')`); await sleep(400);
  await P.ev(`toast('Essai')`);
  ok('message : sur la photo, pas sur la fiche', await P.ev(`(()=>{const t=document.querySelector('#toasts .toast:last-child').getBoundingClientRect(), s=document.querySelector('#stage').getBoundingClientRect(), f=document.querySelector('#f-side').getBoundingClientRect(); return t.top>=s.top && t.bottom<=f.top;})()`));
  await P.tap(...await mid('#f-sheet-back')); await sleep(500);
  ok('fiche : ‹ la referme, la voie reste choisie', await sheetAt() === 'ferme' && await P.ev(`${E}.S.sel`) !== null);
  await P.tap(...await mid('#f-sheet-back')); await sleep(600);
  lk = await look();
  ok('✕ : retour à la liste et à la photo entière', lk.sel === null && lk.w <= 1 && await sheetAt() === 'apercu', JSON.stringify(lk));
  ok('photo : touch-action none (le doigt trace, ne fait pas défiler)', await P.ev(`getComputedStyle(document.querySelector('#stage')).touchAction`) === 'none');
  const n0 = await P.ev(`${E}.S.routes.length`);
  ok('barre de la photo dans la feuille : « Nouvelle voie » et « Ajouter » seulement', await P.ev(`[...document.querySelectorAll('.sidegrip .toolbar button')].filter(b=>b.offsetWidth).map(b=>b.id).join()`) === 'f-new,f-add');
  await P.tap(...await mid('#f-new')); await sleep(300);
  ok('outil Tracer au doigt', await P.ev(`${E}.S.mode`) === 'draw');
  ok('Tracer : la feuille laisse toute la photo', await sheetAt() === 'ferme');
  const img = await P.ev(`(()=>{const b=document.querySelector('#world img').getBoundingClientRect(); return [b.x,b.y,b.width,b.height];})()`);
  const at = (fx, fy) => [img[0] + img[2] * fx, img[1] + img[3] * fy];
  for (const [fx, fy] of [[0.87, 0.9], [0.88, 0.65], [0.89, 0.4], [0.9, 0.15]]) await P.tap(...at(fx, fy));
  const pts = () => P.ev(`(${E}.S.routes.find(r=>r.id===${E}.S.sel)?.line?.points.length)||0`);
  ok('tracé au doigt : 4 points posés', await pts() === 4, String(await pts()));
  await P.tap(...at(0.9, 0.15)); // dernier point retouché : le tracé se termine
  await sleep(900);
  ok('tracé terminé : voie créée', await P.ev(`${E}.S.mode`) === 'select' && await P.ev(`${E}.S.routes.length`) === n0 + 1);
  ok('la feuille s\'ouvre sur la voie neuve', await P.ev(`document.querySelector('#f-side').dataset.sheet`) !== 'ferme');
  const inView = q => P.ev(`(()=>{const b=document.querySelector('${q}').getBoundingClientRect(); return b.width>0 && b.top>=0 && b.left>=0 && b.right<=innerWidth && b.bottom<=innerHeight;})()`);
  const cur = () => P.ev(`(()=>{const r=${E}.S.routes.find(r=>r.id===${E}.S.sel); return r ? {grade:r.grade,name:r.name,num:r.num,n:r.line?r.line.points.length:0} : null;})()`);
  ok('après le tracé : la cotation est demandée, tout à l\'écran', await inView('.askcard h2') && await inView('.askcard [data-key="9"]') && await inView('#f-ask-name') && await inView('#f-ask-next'));
  await P.tap(...await mid('.askcard [data-key="6"]')); await P.tap(...await mid('.askcard [data-key="a"]')); await sleep(300);
  ok('question : cotation donnée par les touches', (await cur()).grade === '6a' && await P.ev(`!!document.querySelector('.askcard [data-key="a"]')`), JSON.stringify(await cur()));
  await P.tap(...await mid('#f-ask-name')); await sleep(500);
  // clavier virtuel : la fenêtre rétrécit (adjustResize)
  await P.metrics(480); await sleep(600);
  ok('clavier : le champ Nom reste à l\'écran', await inView('#f-ask-name') && await P.ev(`document.activeElement.id`) === 'f-ask-name', await P.ev(`JSON.stringify(document.querySelector('#f-ask-name').getBoundingClientRect())`));
  await P.send('Input.insertText', { text: 'Au doigt' });
  await P.metrics(812); await sleep(400);
  ok('question : nom enregistré, saisie gardée', (await cur()).name === 'Au doigt');
  await P.ev(`document.activeElement.blur()`); await sleep(200);
  await P.tap(...await mid('#f-ask-next')); await sleep(500);
  ok('« Voie suivante » : prêt à tracer, la voie faite est gardée', await P.ev(`${E}.S.mode`) === 'draw' && await cur() === null && await P.ev(`${E}.S.routes.at(-1).name`) === 'Au doigt');
  // d'un trait, du pied au sommet ; un second trait, tiré du haut vers le bas, prolonge le sommet ; deux doigts zooment
  const tch = (type, l) => P.send('Input.dispatchTouchEvent', { type, touchPoints: l.map(([x, y], i) => ({ x, y, id: i })) });
  const box = () => P.ev(`(()=>{const b=document.querySelector('#world img').getBoundingClientRect(); return [b.x,b.y,b.width,b.height];})()`);
  const slide = async (x0, y0, x1, y1) => {
    const b = await box(), p = t => [b[0] + b[2] * (x0 + (x1 - x0) * t + 0.02 * Math.sin(t * 6)), b[1] + b[3] * (y0 + (y1 - y0) * t)];
    await tch('touchStart', [p(0)]);
    for (let i = 1; i <= 15; i++) { await tch('touchMove', [p(i / 15)]); await sleep(10); }
    await tch('touchEnd', []); await sleep(400);
  };
  const n1 = await P.ev(`${E}.S.routes.length`);
  await slide(0.6, 0.9, 0.62, 0.5);
  const t1 = await cur();
  ok('trait au doigt : la voie naît, l\'outil reste ouvert', t1 && t1.n >= 2 && await P.ev(`${E}.S.routes.length`) === n1 + 1 && await P.ev(`${E}.S.mode`) === 'draw', JSON.stringify(t1));
  await slide(0.6, 0.15, 0.62, 0.45);
  ok('second trait, tiré vers le bas : il prolonge le sommet', await P.ev(`(()=>{const p=${E}.S.routes.find(r=>r.id===${E}.S.sel).line.points; return p.length>${t1.n} && p[0][1]>0.85 && p.at(-1)[1]<0.2 && p.every((q,i)=>!i||q[1]<=p[i-1][1]+0.02);})()`));
  const t2 = await cur();
  await P.tap(...await mid('#f-finish')); await sleep(600);
  await P.tap(...await mid('#f-ask-done')); await sleep(500);
  ok('« Terminé » : la photo, la voie choisie', await sheetAt() === 'ferme' && (await cur()).n === t2.n);
  await P.tap(...await mid('#f-sheet-back')); await sleep(600);
  // annotation : posée une fois, on revient aux voies ; la toucher ouvre ses réglages
  await P.ev(`addAnnot('picto','picto','danger')`); await sleep(500);
  const spot = async () => { const b = await box(); return [b[0] + b[2] * 0.3, b[1] + b[3] * 0.4]; };
  await P.tap(...await spot()); await sleep(600);
  ok('annotation posée : retour aux voies', await P.ev(`${E}.S.mode`) === 'select' && await P.ev(`photo().annotations.length`) === 1 && await sheetAt() === 'apercu');
  await P.tap(...await spot()); await sleep(600);
  ok('annotation touchée : son réglage, Supprimer, Terminé', await inView('#f-an-del') && await inView('#f-exit') && !await P.ev(`document.querySelector('.anmore').open`));
  await P.tap(...await mid('#f-an-del')); await sleep(600);
  ok('annotation supprimée : retour aux voies', await P.ev(`${E}.S.mode`) === 'select' && await P.ev(`photo().annotations.length`) === 0);
  // premier trait arrêté sur un point d'une autre voie, puis un second : le tracé finit en haut, sans revenir sur ce point
  const J = await P.ev(`(()=>{for(const r of ${E}.S.routes){const p=r.line&&!r.line.from&&!r.line.join?r.line.points:[]; for(let i=1;i<p.length-1;i++) if(p[i][1]>0.35&&p[i][1]<0.7&&p[i][0]>0.1&&p[i][0]<0.9) return {num:r.num,p:p[i]};} return null;})()`);
  await P.tap(...await mid('#f-new')); await sleep(500);
  await slide(J.p[0] - 0.05, 0.92, J.p[0] + 0.0056, J.p[1]);
  const onPoint = await P.ev(`(()=>{const q=${E}.S.routes.find(r=>r.id===${E}.S.sel).line.points.at(-1); return q[0]===${J.p[0]}&&q[1]===${J.p[1]};})()`);
  await slide(J.p[0], J.p[1] - 0.04, J.p[0] - 0.03, 0.1);
  const up = () => P.ev(`(()=>{const l=${E}.S.routes.find(r=>r.id===${E}.S.sel).line, p=l.points; return !l.join && p.at(-1)[1]<0.15 && p.every((q,i)=>!i||q[1]<=p[i-1][1]+0.02);})()`);
  ok('second trait après un point d\'une autre voie : le tracé ne revient pas en arrière', onPoint && await up(), JSON.stringify({ J, onPoint }));
  await P.tap(...await mid('#f-finish')); await sleep(600); await P.tap(...await mid('#f-ask-done')); await sleep(500);
  ok('terminé : le sommet est resté en haut', await up());
  await P.ev(`undo()`); await P.ev(`undo()`); await sleep(300);
  // trait qui finit sur ce point : la voie y rejoint l'autre, une fois « Terminer » touché
  await P.ev(`${E}.S.sel!=null&&deselect()`); await P.ev(`setMode('draw')`); await sleep(400);
  await slide(J.p[0] - 0.05, 0.92, J.p[0] + 0.0056, J.p[1]);
  await P.tap(...await mid('#f-finish')); await sleep(600);
  ok('trait fini sur un point d\'une autre voie : arrivée commune', await P.ev(`(()=>{const j=${E}.S.routes.find(r=>r.id===${E}.S.sel).line.join; return !!j && String(j.route)===${JSON.stringify(String(J.num))};})()`));
  await P.tap(...await mid('#f-ask-done')); await sleep(400); await P.ev(`undo()`); await sleep(300);
  // petit écran : les menus de la feuille s'ouvrent vers le haut, devant l'en-tête ; les photos ne sont pas sous la feuille
  await P.ev(`${E}.S.sel!=null&&deselect()`); await P.metrics(640); await P.ev(`setSheet('apercu')`); await sleep(600);
  const topmost = q => P.ev(`[...document.querySelectorAll('${q}')].filter(b=>b.offsetWidth).map(b=>{const r=b.getBoundingClientRect(), t=document.elementFromPoint(r.x+r.width/2,r.y+r.height/2); return b.contains(t)?'':b.textContent;}).filter(Boolean).join()`);
  await P.tap(...await mid('#f-add')); await sleep(300);
  ok('petit écran, « + Ajouter » : toutes ses lignes se touchent', await P.ev(`document.querySelectorAll('.menu .menuitem').length`) >= 9 && await topmost('.menu .menuitem') === '', await topmost('.menu .menuitem'));
  await P.ev(`document.dispatchEvent(new KeyboardEvent('keydown',{key:'Escape',bubbles:true}))`); await sleep(200);
  await P.tap(...await mid('.morebtn')); await sleep(300);
  ok('petit écran, ⋯ : devant la feuille', await topmost('.menu .menuitem:first-child') === '');
  await P.ev(`[...document.querySelectorAll('.menu .menuitem')].find(b=>b.textContent.startsWith('Photos du secteur')).click()`); await sleep(600);
  ok('Photos du secteur : la feuille se baisse, le panneau est devant', await sheetAt() === 'ferme' && await inView('#f-photos-close') && await topmost('#f-photos-close, #f-photos-panel .thumbs') === '');
  await P.tap(...await mid('#f-photos-close')); await sleep(500);
  ok('photos refermées : la liste revient', await sheetAt() === 'apercu' && await P.ev(`document.querySelector('#f-photos-panel').hidden && document.activeElement.classList.contains('morebtn')`));
  await P.metrics(812); await sleep(400);
  await P.ev(`${E}.selectRoute(${E}.S.routes.at(-1).id)`); await P.ev(`${E}.flush()`); await sleep(400); // la voie choisie se retrouve au rechargement

  // ----- page du site : cartes sur une ligne ; un appui long en déplace une -----
  await P.goto(BASE + '/edit/site/demo');
  await P.waitFor(`document.querySelectorAll('.cardwrap[data-slug]').length > 1`); await sleep(500);
  const order = () => P.ev(`[...document.querySelectorAll('.cardwrap[data-slug]')].map(c=>c.dataset.slug).join()`);
  const card = n => P.ev(`(()=>{const b=document.querySelectorAll('.cardwrap[data-slug]')[${n}].getBoundingClientRect(); return [b.x+60,b.y+b.height/2,b.height];})()`);
  const o0 = await order(), c0 = await card(0), c1 = await card(1);
  ok('cartes : une par ligne, basses', c0[2] < 150 && Math.abs(c0[0] - c1[0]) < 1, JSON.stringify([c0, c1]));
  const press = async hold => {
    await P.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x: c0[0], y: c0[1], id: 0 }] }); await sleep(hold);
    for (let i = 1; i <= 8; i++) { await P.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: [{ x: c0[0], y: c0[1] + (c1[1] + 20 - c0[1]) * i / 8, id: 0 }] }); await sleep(20); }
    await P.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] }); await sleep(1200);
  };
  await press(30);
  ok('carte : glisser sans attendre fait défiler, ne déplace rien', await order() === o0);
  await P.ev(`document.querySelector('.pagescroll').scrollTop = 0`); await sleep(200);
  await press(700);
  const o1 = await order();
  ok('carte : appui long puis glisser la déplace, sans ouvrir la page', o1 !== o0 && o1.split(',')[1] === o0.split(',')[0] && await P.ev(`location.pathname`) === '/edit/site/demo', o0 + ' → ' + o1);

  // ----- mode terrain (sector-field.js) -----
  await P.goto(BASE + '/edit/site/demo/mur-echauffement');
  await P.waitFor(`!!(window.__topoEditor && document.querySelector('#f-field'))`); await sleep(1000);
  const tapOn = async sel => { const b = await P.ev(`(()=>{const b=document.querySelector(${JSON.stringify(sel)}).getBoundingClientRect(); return [b.x+b.width/2,b.y+b.height/2,b.width];})()`); await P.tap(b[0], b[1]); await sleep(350); return b[2] > 0; };
  const touch = (type, list) => P.send('Input.dispatchTouchEvent', { type, touchPoints: list.map(([x, y], i) => ({ x, y, id: i })) });
  const photoBox = () => P.ev(`(()=>{const b=document.querySelector('#world img').getBoundingClientRect(); return [b.x,b.y,b.width,b.height];})()`);
  const swipe = async (x0, y0, x1, y1) => {
    const b = await photoBox(), p = f => [b[0] + b[2] * (x0 + (x1 - x0) * f), b[1] + b[3] * (y0 + (y1 - y0) * f)];
    await touch('touchStart', [p(0)]);
    for (let i = 1; i <= 15; i++) { await touch('touchMove', [p(i / 15)]); await sleep(10); }
    await touch('touchEnd', []); await sleep(500);
  };
  const sel = () => P.ev(`(()=>{const S=${E}.S, r=S.routes.find(x=>x.id===S.sel); return r ? { num:r.num, name:r.name, grade:r.grade, pts:r.line ? r.line.points : [] } : null;})()`);
  const count = () => P.ev(`${E}.S.routes.length`);
  const m0 = await count();
  const sel0 = await P.ev(`${E}.S.sel`);
  ok('terrain : pas de second bouton hors du plein écran', await P.ev(`document.querySelector('#f-field').offsetWidth`) === 0);
  ok('terrain : le bouton plein écran ouvre le mode', await tapOn('#f-fs') && await P.ev(`${E}.S.field && !document.querySelector('#f-fieldcard').hidden`));
  ok('terrain : la voie choisie avant le reste', sel0 != null && await P.ev(`${E}.S.sel`) === sel0, String(sel0));
  await tapOn('#f-field-next');
  ok('terrain : la photo garde plus de la moitié de l\'écran', await P.ev(`document.querySelector('#stage').clientHeight`) > 812 / 2);
  await swipe(0.93, 0.15, 0.94, 0.88); // du haut vers le bas
  let r = await sel();
  ok('terrain : un trait crée une voie, du pied au sommet', await count() === m0 + 1 && r && r.pts.length >= 2 && r.pts[0][1] > 0.8 && r.pts[r.pts.length - 1][1] < 0.2, JSON.stringify(r));
  const chip = t => P.ev(`(()=>{const b=[...document.querySelectorAll('#f-fieldcard .gchip')].find(x=>x.textContent===${JSON.stringify(t)}); b.click(); return true;})()`);
  await chip('6'); await chip('b'); await sleep(500);
  await P.ev(`(()=>{const i=document.querySelector('#f-field-name'); i.focus(); i.value='Voie du terrain'; i.dispatchEvent(new Event('input',{bubbles:true})); i.blur(); return true;})()`); await sleep(200);
  r = await sel();
  ok('terrain : nom et cotation', r.name === 'Voie du terrain' && r.grade === '6b', JSON.stringify([r.name, r.grade]));
  const key = k => tapOn(`#f-fieldcard .gchip[data-key="${k}"]`), shown = () => P.ev(`document.querySelector('#f-field-grade').value`);
  await key('/');
  ok('pavé : « 6b/ » montré, pas encore enregistré', await shown() === '6b/' && (await sel()).grade === '6b', await shown() + ' ' + (await sel()).grade);
  await key('c');
  ok('pavé : cotation double', (await sel()).grade === '6b/c' && await shown() === '6b/c', (await sel()).grade);
  await key('<');
  ok('pavé : effacer revient en arrière', (await sel()).grade === '6b' && await shown() === '6b', (await sel()).grade);
  await tapOn('#f-field-next');
  ok('terrain : prêt pour la voie suivante', await sel() === null && await P.ev(`${E}.S.mode`) === 'draw');
  // deux doigts, le premier ayant un peu bougé : un zoom, jamais un trait
  const b = await photoBox(), q = [b[0] + b[2] / 2, b[1] + b[3] / 2], z0 = await P.ev(`${E}.S.view.s`);
  await touch('touchStart', [q]); await touch('touchMove', [[q[0] + 7, q[1] + 7]]);
  await touch('touchStart', [[q[0] + 7, q[1] + 7], [q[0] + 60, q[1] + 60]]);
  for (let d = 70; d <= 130; d += 10) await touch('touchMove', [[q[0] + 7, q[1] + 7], [q[0] + d, q[1] + d]]);
  await touch('touchEnd', []); await sleep(400);
  ok('terrain : deux doigts zooment sans tracer', await P.ev(`${E}.S.view.s`) > z0 * 1.3 && await count() === m0 + 1);
  // point par point, puis abandon : la voie créée part avec
  for (const y of [0.55, 0.5]) { const c = await photoBox(); await P.tap(c[0] + c[2] * 0.5, c[1] + c[3] * y); await sleep(350); }
  ok('terrain : tracé point par point', await count() === m0 + 2 && (await sel()).pts.length === 2);
  await tapOn('#f-field-drop');
  ok('terrain : tracé abandonné', await count() === m0 + 1 && await sel() === null);
  // photo de téléphone, enregistrée couchée avec la mention EXIF « à tourner » : elle arrive droite
  const jpg = path.join(WORK, 'couchee.jpg');
  const flat = Buffer.from(await P.ev(`(()=>{const c=document.createElement('canvas'); c.width=80; c.height=60; c.getContext('2d').fillRect(0,0,80,60); return c.toDataURL('image/jpeg').split(',')[1];})()`), 'base64');
  const exif = Buffer.from('ffe10022457869660000' + '49492a0008000000' + '0100' + '120103000100000006000000' + '00000000', 'hex');
  fs.writeFileSync(jpg, Buffer.concat([flat.subarray(0, 2), exif, flat.subarray(2)]));
  const { root } = await P.send('DOM.getDocument'), { nodeId } = await P.send('DOM.querySelector', { nodeId: root.nodeId, selector: '#f-field-file' });
  const np = await P.ev(`${E}.S.photos.length`);
  await P.send('DOM.setFileInputFiles', { nodeId, files: [jpg] });
  await P.waitFor(`${E}.S.photos.length === ${np + 1}`); await sleep(500);
  ok('terrain : photo du téléphone redressée', await P.ev(`(()=>{const p=${E}.S.photos.at(-1); return p.w===60 && p.h===80;})()`));
  ok('terrain : le mode reste ouvert après la photo', await P.ev(`${E}.S.field`) === true);
  // « Tous les outils » : plein écran complet, voie gardée ; « Terrain » en revient ; le bouton rouvre le dernier des deux
  const fsMode = () => P.ev(`(()=>{const S=${E}.S; return (S.field?'terrain':S.fs?'outils':'normal')+' '+S.sel;})()`);
  await P.ev(`${E}.selectRoute(${E}.S.routes[0].id)`); await sleep(200);
  const s0 = await P.ev(`${E}.S.sel`);
  await tapOn('#f-field-tools'); await sleep(400);
  ok('terrain : tous les outils, voie gardée', await fsMode() === 'outils ' + s0 && await P.ev(`document.querySelector('.toolbar').offsetHeight > 0`), await fsMode());
  await tapOn('#f-fs'); await sleep(400); await tapOn('#f-fs'); await sleep(400);
  ok('plein écran : rouvre tous les outils', await fsMode() === 'outils ' + s0, await fsMode());
  await tapOn('#f-field'); await sleep(400);
  ok('terrain : retour depuis tous les outils, voie gardée', await fsMode() === 'terrain ' + s0, await fsMode());
  await P.ev(`${E}.S.sel=null`);
  await tapOn('#f-field-quit'); await P.ev(`${E}.flush()`); await sleep(500);
  ok('terrain : retour à l\'éditeur complet', await P.ev(`!${E}.S.field && ${E}.S.mode === 'select' && !document.querySelector('.editor').classList.contains('sfs') && !!document.querySelector('.apphead .status, .appbar [class*=status]')`));
  const files = fs.readdirSync(path.join(TOPO_DIR, 'sites', 'demo', 'sectors')).map(f => fs.readFileSync(path.join(TOPO_DIR, 'sites', 'demo', 'sectors', f), 'utf8')).join('\n');
  ok('terrain : voie enregistrée dans le fichier', /name: Voie du terrain\n\s+grade: 6b/.test(files));
  // écran normal, outil Tracer : deux doigts zooment, le premier ayant un peu bougé. En dernier : après ce geste, le
  // navigateur de test n'envoie plus les glissés du doigt à la page suivante
  await tapOn('#f-new');
  const zb = await photoBox(), zq = [zb[0] + zb[2] / 2, zb[1] + zb[3] / 2], z1 = await P.ev(`${E}.S.view.s`), nz = await count();
  await touch('touchStart', [zq]); await touch('touchMove', [[zq[0] + 7, zq[1] + 7]]);
  await touch('touchStart', [[zq[0] + 7, zq[1] + 7], [zq[0] + 60, zq[1] + 60]]);
  for (let d = 70; d <= 130; d += 10) await touch('touchMove', [[zq[0] + 7, zq[1] + 7], [zq[0] + d, zq[1] + d]]);
  await touch('touchEnd', []); await sleep(400);
  ok('Tracer : deux doigts zooment sans tracer', await P.ev(`${E}.S.mode`) === 'draw' && await P.ev(`${E}.S.view.s`) > z1 * 1.3 && await count() === nz);
  ok('aucune erreur JS', P.errs.length === 0, JSON.stringify(P.errs));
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
