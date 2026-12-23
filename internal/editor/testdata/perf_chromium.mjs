// Mesure de l'éditeur de secteur en conditions « tablette », dans Chromium headless (protocole CDP, sans dépendance).
// Lancé par TestPerfChromium (perf_chromium_test.go), sur un gros secteur généré (150 voies, 200 annotations,
// photo de 4000×2500) ; à la main :
//   BASE=http://127.0.0.1:8080 CHROMIUM=chromium TOPO_DIR=<topo> WORK=<dossier vide> node perf_chromium.mjs
// 1280×800, DPR 2, tactile, CPU ralenti 4 fois : chargement du secteur, déplacement au doigt, zoom à deux doigts,
// choix de voies dans la liste, stylet. Relève le temps de chargement, les tâches longues (PerformanceObserver
// « longtask », plus de 50 ms) et les images par seconde de chaque geste.
// Seuils : larges (trois fois au moins les mesures d'un portable chargé), pour ne pas trembler sur une CI chargée,
// mais franchis par un vrai ralentissement (calcul quadratique, rendu complet à chaque mouvement…). Les images par
// seconde ne sont qu'affichées : trop sensibles à la charge de la machine.
// Seuil dépassé : PERF_PROFILE=1 affiche les fonctions les plus coûteuses de chaque geste (profil CPU).
import fs from 'node:fs';
import path from 'node:path';
import { spawn } from 'node:child_process';

const { BASE, CHROMIUM = 'chromium', TOPO_DIR, WORK } = process.env;
if (!BASE || !TOPO_DIR || !WORK) { console.error('BASE, TOPO_DIR et WORK sont obligatoires'); process.exit(2); }
const RATE = 4;
const SECTOR = '/edit/site/demo/grand-mur';
const ROUTES = 150;
// Seuils (ms). Mesures de référence (portable, CPU ralenti 4 fois, machine chargée) : chargement 600 à 1100, presque
// aucune tâche longue pendant les déplacements, zoom et stylet ; glisser une étiquette : moins de 10 par mouvement
// (seule la voie touchée est redessinée) ; 100 à 300 par choix de voie.
const MAX_LOAD = 8000;        // navigation → photo affichée et toutes les voies tracées
const MAX_TASK = 1500;        // la plus longue tâche d'un geste
const MAX_TASKS_TOTAL = 6000; // somme des tâches longues d'un geste (CI : jusqu'à 2 500 pour le zoom)
// Glisser une étiquette : moins de 200 ms de tâches longues en tout ; tout redessiner à chaque mouvement (avant le
// rendu gardé par voie) en faisait 2 300 en local et 6 800 en CI.
const MAX_DRAG_TOTAL = 4000;  // glisser une étiquette, 30 mouvements
// Choix de voies : chaque toucher refait la fiche de la voie ; somme plus large.
const MAX_PICK_TOTAL = 15000; // choisir 10 voies, 20 touchers (référence : ~200 ms par toucher)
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
  else if (d.method === 'Runtime.consoleAPICalled' && d.params.type === 'error') errs.push('console.error ' + d.params.args.map(a => a.value ?? a.description).join(' '));
  else if (d.method === 'Page.javascriptDialogOpening') send('Page.handleJavaScriptDialog', { accept: true });
};
const send = (method, params = {}) => new Promise((res, rej) => { const i = ++id; pend.set(i, d => d.error ? rej(new Error(method + ' ' + JSON.stringify(d.error))) : res(d.result)); ws.send(JSON.stringify({ id: i, method, params })); });
const ev = async expr => { const r = await send('Runtime.evaluate', { expression: expr, awaitPromise: true, returnByValue: true }); if (r.exceptionDetails) throw new Error(JSON.stringify(r.exceptionDetails.exception?.description || r.exceptionDetails)); return r.result.value; };
const waitFor = async (expr, ms = 60000) => { const t = Date.now(); let last; while (Date.now() - t < ms) { try { if (await ev(expr)) return true; } catch (e) { last = e; } await sleep(25); } throw new Error('délai dépassé : ' + expr + (last ? ' ' + last.message : '')); };

try {
  await send('Page.enable'); await send('Runtime.enable');
  await send('Emulation.setDeviceMetricsOverride', { width: 1280, height: 800, deviceScaleFactor: 2, mobile: true });
  await send('Emulation.setTouchEmulationEnabled', { enabled: true, maxTouchPoints: 5 });
  // Instruments posés avant tout script de la page : tâches longues, images (requestAnimationFrame).
  await send('Page.addScriptToEvaluateOnNewDocument', { source: `
    window.__lt = []; window.__fr = [];
    new PerformanceObserver(l => { for (const e of l.getEntries()) __lt.push([Math.round(e.startTime), Math.round(e.duration)]); }).observe({ type: 'longtask', buffered: true });
    const loop = t => { __fr.push(t); requestAnimationFrame(loop); }; requestAnimationFrame(loop);
  ` });
  // Premier passage sans ralentissement : caches HTTP et compilation du serveur chauds (polices, sprites, JS), pour
  // ne mesurer ensuite que l'éditeur.
  await send('Page.navigate', { url: BASE + SECTOR });
  await waitFor(`document.querySelectorAll('#routes li[data-id]').length >= ${ROUTES}`);
  await send('Emulation.setCPUThrottlingRate', { rate: RATE });

  // ----- Chargement -----
  const t0 = Date.now();
  await send('Page.navigate', { url: BASE + SECTOR });
  await waitFor(`(()=>{const i=document.querySelector('#world img'); return !!i && i.complete && i.naturalWidth > 0
    && document.querySelectorAll('#routes li[data-id]').length >= ${ROUTES} && document.querySelectorAll('#world path').length >= ${ROUTES}})()`);
  const load = Date.now() - t0;
  const dom = await ev(`document.getElementsByTagName('*').length`);
  console.log(`chargement : ${load} ms (CPU ÷${RATE}), ${dom} nœuds DOM`);
  ok(`chargement du secteur en moins de ${MAX_LOAD} ms`, load < MAX_LOAD, load + ' ms');
  // Fin du chargement : plus de tâche longue pendant 1 s (rendu différé, polices) avant de mesurer les gestes.
  for (let t = Date.now(), n = -1; Date.now() - t < 20000;) { const k = await ev('__lt.length'); if (k === n) break; n = k; await sleep(1000); }

  const touch = (type, pts) => send('Input.dispatchTouchEvent', { type, touchPoints: pts.map((p, i) => ({ x: p[0], y: p[1], id: i, radiusX: 5, radiusY: 5, force: 1 })) });
  // tap : appui de 80 ms ; un touchStart suivi aussitôt d'un touchEnd ne donne pas de clic dans Chromium.
  const tap = async p => { await touch('touchStart', [p]); await sleep(80); await touch('touchEnd', []); };
  const worldTransform = () => ev(`getComputedStyle(document.querySelector('#world')).transform`);
  // freeSpot : point de la photo où le doigt déplace la vue (ni nœud, ni poignée, ni étiquette, qu'il ferait
  // glisser), au plus près du centre ; le secteur est dense, on cherche sur une grille.
  const freeSpot = () => ev(`(()=>{const b=document.querySelector('#stage').getBoundingClientRect(), c=[b.x+b.width/2, b.y+b.height/2], pts=[];
    for (let y=b.y+b.height*.25; y<b.y+b.height*.75; y+=6) for (let x=b.x+b.width*.25; x<b.x+b.width*.75; x+=6) pts.push([x,y]);
    pts.sort((p,q)=>Math.hypot(p[0]-c[0],p[1]-c[1])-Math.hypot(q[0]-c[0],q[1]-c[1]));
    for (const [x,y] of pts) { const e=document.elementFromPoint(x,y); if (e && e.closest('#world') && !e.closest('[data-pt],[data-handle],[data-badge],[data-gtag],[data-pltag],[data-ntag]')) return [x,y]; }
    return null})()`);

  // phase : un geste, mesuré de son début à 400 ms après sa fin (rendu qui suit le dernier événement).
  async function phase(name, fn, maxTotal = MAX_TASKS_TOTAL) {
    await ev('__lt.length = 0; __fr.length = 0; 1');
    if (process.env.PERF_PROFILE) { await send('Profiler.enable'); await send('Profiler.setSamplingInterval', { interval: 200 }); await send('Profiler.start'); }
    const s = Date.now();
    await fn();
    await sleep(400);
    const dur = Date.now() - s;
    const r = await ev(`(()=>{const f=__fr, d=[]; for (let i=1;i<f.length;i++) d.push(f[i]-f[i-1]); d.sort((a,b)=>a-b);
      return {frames: f.length, p95: Math.round(d[Math.floor(d.length*.95)]||0), max: Math.round(d[d.length-1]||0),
        lt: __lt.map(x=>x[1]), ltMax: Math.max(0, ...__lt.map(x=>x[1])), ltTotal: __lt.reduce((a,b)=>a+b[1],0)}})()`);
    console.log(`${name} (${dur} ms) : ${Math.round(r.frames * 1000 / dur)} images/s, écart p95 ${r.p95} max ${r.max} ms, tâches longues ${r.ltTotal} ms ${JSON.stringify(r.lt.slice(0, 10))}`);
    if (process.env.PERF_PROFILE) {
      const { profile: prof } = await send('Profiler.stop');
      const byId = new Map(prof.nodes.map(n => [n.id, n])), self = new Map();
      prof.samples.forEach((sid, i) => { const cf = byId.get(sid).callFrame; const k = (cf.functionName || '(anonyme)') + ' ' + cf.url.replace(/.*\//, '') + ':' + (cf.lineNumber + 1); self.set(k, (self.get(k) || 0) + (prof.timeDeltas[i] || 0)); });
      console.log('   CPU propre : ' + [...self].sort((a, b) => b[1] - a[1]).slice(0, 10).map(([k, us]) => `${k} ${Math.round(us / 1000)} ms`).join(' | '));
    }
    ok(`${name} : aucune tâche de plus de ${MAX_TASK} ms`, r.ltMax <= MAX_TASK, r.ltMax + ' ms');
    ok(`${name} : moins de ${maxTotal} ms de tâches longues`, r.ltTotal <= maxTotal, r.ltTotal + ' ms');
  }

  // ----- Gestes -----
  for (const k of [1, 2, 3]) {
    const p = await freeSpot();
    if (!p) throw new Error('aucun point libre sur la photo pour la déplacer');
    const before = await worldTransform(), dir = k % 2 ? -1 : 1; // aller et retour : la photo reste dans le cadre
    await phase('déplacement au doigt n° ' + k, async () => {
      await touch('touchStart', [p]);
      for (let i = 1; i <= 60; i++) { await touch('touchMove', [[p[0] + dir * i * 5, p[1] + dir * i * 2]]); await sleep(16); }
      await touch('touchEnd', []);
    });
    ok(`déplacement n° ${k} : la photo a suivi le doigt`, (await worldTransform()) !== before, before);
  }
  const z = await freeSpot();
  if (!z) throw new Error('aucun point libre sur la photo pour zoomer');
  const beforeZoom = await worldTransform();
  await phase('zoom à deux doigts', async () => {
    await touch('touchStart', [[z[0] - 50, z[1]], [z[0] + 50, z[1]]]);
    for (let i = 1; i <= 60; i++) { await touch('touchMove', [[z[0] - 50 - i * 4, z[1]], [z[0] + 50 + i * 4, z[1]]]); await sleep(16); }
    await touch('touchEnd', []);
  });
  ok('les deux doigts zooment', (await worldTransform()) !== beforeZoom, beforeZoom);

  // Glisser une étiquette (cotation) : chaque mouvement redessine les tracés ; le geste le plus coûteux, d'où un
  // seuil de somme plus large (mesure de référence : ~100 à 170 ms de tâche par mouvement, CPU ÷4).
  const g = await ev(`(()=>{const b=document.querySelector('#stage').getBoundingClientRect();
    for (const e of document.querySelectorAll('#ov [data-gtag]')) { const r=e.getBoundingClientRect(), x=r.x+r.width/2, y=r.y+r.height/2;
      if (x>b.x+80 && x<b.right-80 && y>b.y+80 && y<b.bottom-80 && document.elementFromPoint(x,y)?.closest('[data-gtag]')===e) return [x, y, +e.dataset.gtag]; }
    return null})()`);
  if (!g) throw new Error('aucune étiquette de cotation à glisser');
  await phase('glisser une étiquette de cotation (30 mouvements)', async () => {
    await touch('touchStart', [[g[0], g[1]]]);
    for (let i = 1; i <= 30; i++) { await touch('touchMove', [[g[0] + i * 2, g[1] - i]]); await sleep(16); }
    await touch('touchEnd', []);
  }, MAX_DRAG_TOTAL);
  ok('l\'étiquette de cotation a suivi le doigt', await ev(`!!route(${g[2]}).line.grade_pos`), g[2]);

  // Choix de voies : toucher une voie de la liste ouvre sa fiche, « ‹ Voies » revient à la liste.
  const picked = [];
  await phase('choix de 10 voies dans la liste', async () => {
    for (let i = 0; i < 10; i++) {
      const n = i * 15;
      const p = await ev(`(()=>{const e=document.querySelectorAll('#routes li[data-id]')[${n}]; e.scrollIntoView({block:'center'}); const b=e.getBoundingClientRect(); return [b.x+b.width/2, b.y+b.height/2, +e.dataset.id]})()`);
      await tap(p);
      // Voie choisie, fiche ouverte, puis une image : rien n'est touché avant le rendu de la fiche.
      await waitFor(`S.sel === ${p[2]} && !!document.querySelector('#f-back')`, 30000);
      await ev('new Promise(r => requestAnimationFrame(() => r(1)))');
      picked.push(p[2]);
      const b = await ev(`(()=>{const b=document.querySelector('#f-back').getBoundingClientRect(); return [b.x+b.width/2, b.y+b.height/2]})()`);
      await tap(b);
      await waitFor(`S.sel == null && !!document.querySelector('#routes li[data-id]')?.offsetParent`, 30000);
    }
  }, MAX_PICK_TOTAL);
  ok('les 10 voies touchées sont choisies tour à tour', picked.length === 10, picked.join(','));
  const q = await freeSpot();
  if (!q) throw new Error('aucun point libre sur la photo pour le stylet');
  await phase('stylet sur la photo (60 points)', async () => {
    const pen = (type, x, y) => send('Input.dispatchMouseEvent', { type, x, y, button: 'left', buttons: type === 'mouseReleased' ? 0 : 1, clickCount: 1, pointerType: 'pen', force: 0.5 });
    await pen('mousePressed', q[0], q[1]);
    for (let i = 1; i <= 60; i++) { await pen('mouseMoved', q[0] + i * 3, q[1] - i * 2); await sleep(16); }
    await pen('mouseReleased', q[0] + 180, q[1] - 120);
  });
  // Rendus gardés d'une image à l'autre (routeMemo, setKids) : une voie non choisie modifiée est bien redessinée, et
  // le dessin reste celui d'un rendu complet.
  const fresh = await ev(`(async()=>{
    const r = S.routes.find(x => x.id !== S.sel && x.line && x.line.photo === S.photoId && x.line.points.length >= 2);
    r.color = '#123456'; renderSvg(); await new Promise(f => requestAnimationFrame(f));
    const colored = document.querySelector('#ov path[data-line="' + r.id + '"]').getAttribute('stroke') === '#123456';
    const kept = document.querySelector('#ov').innerHTML;
    routeMemo.clear(); renderSvg();
    return colored && kept === document.querySelector('#ov').innerHTML;
  })()`);
  ok('rendu gardé : voie modifiée redessinée, dessin identique à un rendu complet', fresh);
  ok('aucune erreur JavaScript', errs.length === 0, errs.slice(0, 5).join(' | '));
} catch (e) {
  console.log('ECHEC exception : ' + (e.stack || e.message));
  failed++;
} finally {
  // Chromium (et ses processus fils) écrit encore dans son profil après kill : attendre sa fin, puis supprimer le
  // profil ici, avec réessais ; sinon le nettoyage de t.TempDir échoue (« directory not empty »).
  const gone = new Promise(r => chr.once('exit', r));
  chr.kill();
  await Promise.race([gone, sleep(5000)]);
  try { fs.rmSync(profile, { recursive: true, force: true, maxRetries: 20, retryDelay: 250 }); } catch (e) { console.log('profil non supprimé : ' + e.message); }
}
console.log(failed ? `\n${failed} échec(s)` : '\ntout est OK');
process.exit(failed ? 1 : 0);
