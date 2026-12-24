// Tracé d'une voie sur deux photos dans Chromium headless (protocole CDP, sans dépendance).
// Lancé par TestLinesChromium (lines_chromium_test.go) ; à la main :
//   BASE=http://127.0.0.1:8080 CHROMIUM=chromium TOPO_DIR=<copie de examples/demo, avec une seconde photo> WORK=<dossier vide> node lines_chromium.mjs
// Secteur mur-echauffement avec une seconde photo « autre » : la voie 1 (tracée sur « main ») reste choisie quand on
// passe sur « autre », « Tracer aussi sur cette photo », deux clics : le YAML garde line (main) et gagne lines (autre) ;
// la liste montre les deux photos ; retour sur « main » : le tracé d'origine est intact ; Annuler retire le second tracé.
// Puis la mise en page du PDF : vignettes de disposition et des photos, côté par photo, sauts de page (YAML) ; avec
// TYPST, la fenêtre « Mise en page PDF » (each, together, annuler). Avant elle, l'orientation du secteur par sa rose des vents.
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
  // Voie choisie : carte cochée, note 3 (page entière), texte, cadre tiré sur la photo ; YAML choice ; décochée : retirée
  const v1yaml = () => readYaml().split('- num: "2"')[0];
  await P.ev(`document.querySelector('#f-choice-card').open=true`); await sleep(100);
  await P.click('#f-choice'); await sleep(300);
  ok('voie choisie : note 1 par défaut, demi-page', await P.ev(`${r1}.choice?.draws===1 && /demi-page/.test(document.querySelector('#f-choice-page').textContent)`), await P.ev(`JSON.stringify(${r1}.choice)`));
  await P.click('#f-draws-3'); await sleep(300);
  ok('voie choisie : 3 dégaines, page entière, résumé', await P.ev(`${r1}.choice.draws===3 && /page entière/.test(document.querySelector('#f-choice-page').textContent) && document.querySelectorAll('#f-choice-sum .qd.on').length===3`));
  await P.ev(`(()=>{const t=document.querySelector('#f-choice-why'); t.value='Une **belle** ligne'; t.dispatchEvent(new Event('input',{bubbles:true}));})()`); await sleep(200);
  ok('cadre automatique dessiné sur la photo', await P.ev(`!!document.querySelector('#choice-frame')`));
  // vignette « Zone imprimée » : photo, zone assombrie autour, cadre en tirets ; suit le cadre et la note
  const thumb = () => P.ev(`(()=>{const s=document.querySelector('#f-choice-thumb-shade'); return s ? s.dataset.rect : null;})()`);
  const t3 = await thumb();
  ok('vignette de la zone imprimée (page entière)', !!t3 && !!await P.ev(`!!document.querySelector('#f-choice-thumb .frame') && !!document.querySelector('#f-choice-thumb-route') && !!document.querySelector('#f-choice-thumb img')`), t3);
  await P.click('#f-draws-1'); await sleep(300);
  const t1 = await thumb();
  ok('vignette : change avec la note (demi-page)', !!t1 && t1 !== t3, t1 + ' / ' + t3);
  await P.click('#f-draws-3'); await sleep(300);
  await P.click('#f-choice-frame-set'); await sleep(200);
  const [fx0, fy0] = await P.ev(`(()=>{const b=document.querySelector('#world img').getBoundingClientRect(); return [b.x+b.width*0.2, b.y+b.height*0.15];})()`);
  const [fx1, fy1] = await P.ev(`(()=>{const b=document.querySelector('#world img').getBoundingClientRect(); return [b.x+b.width*0.5, b.y+b.height*0.9];})()`);
  await P.drag(fx0, fy0, fx1, fy1); await sleep(300);
  const fr = await P.ev(`JSON.stringify(${r1}.choice.frame)`);
  // le cadre garde son coin de départ et prend les proportions de la zone nette imprimée (page entière : /api choice_zone.full)
  ok('cadre tiré : coin de départ gardé, proportions de la fiche', await P.ev(`(f=>{const s=${E}.S, z=s.choiceZone.full, W=s.W, H=s.H; return !!f && Math.abs(f[0]-0.2)<0.01 && Math.abs(f[1]-0.15)<0.01 && Math.abs((f[2]*W)/(f[3]*H) - z[0]/z[1]) < 0.02 && f[0]+f[2]<=1.0001 && f[1]+f[3]<=1.0001 && f[2]>0.2;})(${r1}.choice.frame)`), fr);
  ok('vignette : suit le cadre tiré', await thumb() !== t3);
  await P.ev(`${E}.flush()`); await sleep(500);
  ok('YAML : choice (draws 3, why, frame)', /choice:\s*\n\s*draws: 3\s*\n\s*why: Une \*\*belle\*\* ligne\s*\n\s*frame: \[/.test(v1yaml()), v1yaml().slice(v1yaml().indexOf('- num: "1"')));
  await P.click('#f-choice'); await sleep(300);
  await P.ev(`${E}.flush()`); await sleep(500);
  ok('décochée : choice retiré du YAML', await P.ev(`${r1}.choice===null`) && !/choice:/.test(v1yaml()));
  await P.ev(`${E}.showTab('infos')`); await sleep(300);
  // Orientation : saisie une seule fois, par la rose des vents (souris, clavier) ; le résultat en texte à côté, pas de champ
  const orient = () => (readYaml().split('routes:')[0].match(/^orientation: (.*)$/m) || [])[1] || '';
  const onDirs = () => P.ev(`[...document.querySelectorAll('#f-orient-rose .ow[aria-checked="true"]')].map(w=>w.dataset.dir).join(',')`);
  const note = () => P.ev(`document.querySelector('#f-orient-note').textContent`);
  ok('orientation : rose de 8 directions, aucune cochée, pas de champ texte en double', await P.ev(`document.querySelectorAll('#f-orient-rose .ow[role="checkbox"]').length===8 && !document.querySelector('#f-orientation, datalist#orientations') && document.querySelector('#f-orient-clear').hidden`) && await onDirs() === '');
  await P.click('#f-orient-rose .ow[data-dir="s"]');
  await P.ev(`${E}.flush()`); await sleep(400);
  ok('clic sur Sud : « S » écrit à côté, YAML orientation: S', await note() === 'S · Sud' && orient() === 'S' && await onDirs() === 's', orient());
  await P.ev(`document.querySelector('#f-orient-rose .ow[data-dir="se"]').focus()`); await P.press(' ', 0, 'Space');
  await P.ev(`${E}.flush()`); await sleep(400);
  ok('Espace sur Sud-Est : « SE, S », en clair à côté', orient() === 'SE, S' && await onDirs() === 'se,s' && await note() === 'SE, S · Sud-Est / Sud', await note());
  await P.click('#f-orient-rose .ow[data-dir="s"]');
  ok('second clic sur Sud : retiré', await P.ev(`${E}.S.orientation==='SE'`) && await onDirs() === 'se');
  // texte libre d'un ancien fichier : montré tel quel avec un avertissement ; un clic sur une direction le remplace
  await P.ev(`(()=>{ ${E}.S.orientation='variable'; ${E}.renderAll(); })()`); await sleep(200);
  ok('texte non reconnu : rose vide, avertissement qui le cite, « Effacer » visible', await onDirs() === '' && await P.ev(`document.querySelector('#f-orient-note').classList.contains('warn') && document.querySelector('#f-orient-note').textContent.includes('« variable »') && !document.querySelector('#f-orient-clear').hidden`));
  await P.click('#f-orient-rose .ow[data-dir="sw"]');
  ok('clic sur Sud-Ouest : le texte libre est remplacé', await P.ev(`${E}.S.orientation==='SO'`) && await onDirs() === 'sw');
  await P.ev(`${E}.undo()`); await sleep(300);
  ok('Annuler : orientation précédente rétablie dans la rose', await P.ev(`${E}.S.orientation`) !== 'SO', await P.ev(`${E}.S.orientation`));
  await P.click('#f-orient-clear'); await sleep(200);
  await P.ev(`${E}.flush()`); await sleep(400);
  ok('« Effacer » : orientation retirée du YAML, bouton masqué', orient() === '' && await onDirs() === '' && await P.ev(`document.querySelector('#f-orient-clear').hidden`));
  // Mise en page du PDF (onglet PDF) : vignettes de disposition, photos multiples, sauts de page
  await P.ev(`${E}.showTab('pdf')`); await sleep(300);
  const press1 = async sel => { await P.ev(`document.querySelector(${JSON.stringify(sel)}).click()`); await sleep(200); await P.ev(`${E}.flush()`); await sleep(400); };
  const head = () => readYaml().split('routes:')[0];
  const checked = sel => P.ev(`document.querySelector(${JSON.stringify(sel)})?.getAttribute('aria-checked')==='true'`);
  ok('groupe PDF : vignettes (5 dispositions, 3 pour les photos), Auto choisie', await P.ev(`document.querySelectorAll('#f-pdf-layout .pcard').length===8`) && await checked('#f-page-auto'));
  const shot = async name => { if (!process.env.SHOTS) return; fs.mkdirSync(process.env.SHOTS, { recursive: true }); const c = await P.ev(`(()=>{const g=document.querySelector('#tp-pdf'); g.scrollIntoView(); const b=g.getBoundingClientRect(); return {x:b.x,y:b.y,width:b.width,height:Math.min(b.height,900),scale:1};})()`); const r = await P.send('Page.captureScreenshot', { format: 'png', clip: c }); fs.writeFileSync(path.join(process.env.SHOTS, name + '.png'), Buffer.from(r.data, 'base64')); };
  await shot('groupe-pdf');
  await press1('#f-page-right');
  ok('« Photo à droite » : pdf_side: right sur les deux photos', (head().match(/pdf_side: right/g) || []).length === 2 && !/pdf_layout/.test(head()) && await checked('#f-page-right'), head());
  await press1('#f-page-above');
  ok('« Photo dessus » : pdf_layout: above, côtés retirés', /^pdf_layout: above$/m.test(head()) && !/pdf_side/.test(head()), head());
  await press1('#f-page-auto');
  ok('« Auto » : pdf_layout retiré', !/pdf_layout|pdf_side/.test(head()), head());
  await press1('#f-photos-each');
  ok('« Une page par photo » : pdf_photos: each, un côté par photo', /^pdf_photos: each$/m.test(head()) && await P.ev(`document.querySelectorAll('#f-pdf-layout .pside').length===2`), head());
  const mainIdx = await P.ev(`${E}.S.photos.findIndex(p=>p.id==='main')`);
  await press1('#f-side-' + mainIdx + '-right');
  ok('côté de la photo main : à droite, aucune vignette de disposition choisie', /id: main[\s\S]*?pdf_side: right/.test(head()) && (head().match(/pdf_side/g) || []).length === 1 && await P.ev(`!document.querySelector('#f-pdf-layout .pcards .pcard.on[id^="f-page-"]')`), head());
  await P.ev(`(()=>{const s=document.querySelector('#f-break-add'); s.value='3'; s.dispatchEvent(new Event('change'));})()`); await sleep(200); await P.ev(`${E}.flush()`); await sleep(400);
  await shot('groupe-pdf-each');
  ok('saut de page : étiquette « avant la voie 3 », page_breaks', /page_breaks:[\s\S]*?["']?3["']?/.test(head()) && await P.ev(`!!document.querySelector('#f-pdf-layout .pchip[data-break="3"]')`), head());
  await press1('#f-pdf-layout .pchip[data-break="3"] .pchipx');
  ok('« × » retire le saut de page', !/page_breaks/.test(head()));
  if (process.env.TYPST) {
    // aperçu en tête du groupe PDF : recalculé après l'enregistrement, une image par page (une page par photo ici)
    await P.waitFor(`document.querySelectorAll('#f-pdf-thumb .pthpages img').length===2 && !document.querySelector('#f-pdfblocks.busy')`, 90000).catch(() => {});
    ok('aperçu du groupe PDF : deux pages en vignettes', await P.ev(`document.querySelectorAll('#f-pdf-thumb .pthpages img').length===2 && /2 pages/.test(document.querySelector('#f-pdf-thumb .pthlabel').textContent)`),
      await P.ev(`document.querySelector('#f-pdf-thumb').textContent`));
    await shot('groupe-pdf-apercu');
    await press1('#f-photos-together');
    await P.waitFor(`document.querySelectorAll('#f-pdf-thumb .pthpages img').length===1 && !document.querySelector('#f-pdfblocks.busy')`, 90000).catch(() => {});
    ok('aperçu du groupe PDF : « Côte à côte » recalculé (une page)', await P.ev(`document.querySelectorAll('#f-pdf-thumb .pthpages img').length===1`), await P.ev(`document.querySelector('#f-pdf-thumb').textContent`));
    await press1('#f-photos-each');
    await P.click('#f-pdfblocks');
    const loaded = () => P.waitFor(`!!document.querySelector('.pbpage') && !document.querySelector('.pbpages.loading')`, 90000);
    const photoPages = () => P.ev(`[...new Set([...document.querySelectorAll('.pbel.pb-photo')].map(e=>e.closest('.pbpage').dataset.page))].length`);
    await loaded(); await sleep(300);
    ok('fenêtre : « Une page par photo », une page par photo', await checked('#pb-photos-each') && await photoPages() === 2, String(await photoPages()));
    await P.ev(`document.querySelector('#pb-photos-together').click()`);
    await sleep(300); await loaded(); await sleep(300);
    ok('fenêtre : « Côte à côte », les deux photos sur une page', /^pdf_photos: together$/m.test(readYaml()) && await photoPages() === 1 && await P.ev(`document.querySelectorAll('.pbel.pb-photo').length===2`), String(await photoPages()));
    await P.click('.f-pb-undo'); await sleep(300); await loaded(); await sleep(300);
    ok('fenêtre : Annuler revient à « Une page par photo »', /^pdf_photos: each$/m.test(readYaml()) && await checked('#pb-photos-each') && await checked('#f-photos-each'));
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
