// Écrans de l'éditeur dans Chromium headless (protocole CDP, sans dépendance).
// Lancé par TestScreensChromium (screens_chromium_test.go) ; à la main :
//   BASE=http://127.0.0.1:8080 CHROMIUM=chromium TOPO_DIR=<copie de examples/demo> WORK=<dossier vide> node screens_chromium.mjs
// 1. Téléphone (375 et 320 × 812) : chaque écran principal (topo, Informations, Pages, Apparence, site, secteur, fiche d'une
//    voie) s'ouvre sans erreur, ne déborde pas sur le côté, et son en-tête tient sur une ligne ; secteur : la photo prend
//    l'écran, le panneau est une feuille à trois crans (fermé, aperçu, complet). Tablette : panneau à glissière.
// 2. Ordinateur : Apparence (style, taille des textes, rotation automatique : theme/theme.yaml), fenêtre Publier,
//    assistant « Ouvrir depuis un compte en ligne » (sans connexion : écran d'adresse), sans erreur console.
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
  const capture = async name => {
    if (!process.env.SCREENSHOTS) return;
    fs.mkdirSync(process.env.SCREENSHOTS, { recursive: true });
    const { data } = await send('Page.captureScreenshot', { format: 'png' });
    fs.writeFileSync(path.join(process.env.SCREENSHOTS, name), Buffer.from(data, 'base64'));
  };
  const goto = async url => { errs.length = 0; await send('Page.navigate', { url }); await sleep(300); };
  return { ev, send, waitFor, click, clickAt, drag, press, goto, errs, center, capture, close: async () => { try { await fetch(`http://127.0.0.1:${port}/json/close/${tab.id}`); } catch (e) { /* ignoré */ } } };
}

const themeFile = () => { for (const d of ['theme', 'look']) { const f = path.join(TOPO_DIR, d, 'theme.yaml'); if (fs.existsSync(f)) return fs.readFileSync(f, 'utf8'); } return ''; };
const until = async (fn, ms = 15000) => { const t = Date.now(); while (Date.now() - t < ms) { if (fn()) return true; await sleep(200); } return fn(); };
let P;
try {
  // ----- 1. téléphone -----
  const screens = [
    ['topo', '/edit/topo/demo', '.sitecards .card'],
    ['Informations', '/edit/topo/demo/_infos', 'input'],
    ['Pages', '/edit/topo/demo/_pages', '.docvis, .docta'],
    ['Apparence', '/edit/topo/demo/_apparence', '#pdf-portrait'],
    ['site', '/edit/site/demo', '.cards .card'],
    ['secteur', '/edit/site/demo/mur-echauffement', '#routes'],
    ['fiche d\'une voie', '/edit/site/demo/mur-echauffement#voie-1', '.titlerow'],
  ];
  // état d'enregistrement : libellé court écrit dès 480 px ; en dessous, pastille seule (texte complet dans title)
  // pour que l'en-tête reste sur une ligne
  const statusProbe = `(() => {
    const s = document.querySelector('.status'), hd = document.querySelector('.apphead');
    const result = kind => {
      setStatus(s, kind);
      const short = s.querySelector('.ss');
      const ys = [...hd.children].filter(e => e.offsetWidth > 0 && e.offsetHeight > 10 && !e.matches('nav.crumbs')).map(e => { const b = e.getBoundingClientRect(); return Math.round(b.top + b.height / 2); });
      return { label: short.textContent, visible: getComputedStyle(short).display !== 'none', full: s.title,
        oneRow: Math.max(...ys) - Math.min(...ys) <= 8, overflow: document.documentElement.scrollWidth - innerWidth };
    };
    return { dirty: result('dirty'), busy: result('saving') };
  })()`;
  const statusOK = (c, visible) => ['dirty', 'busy'].every(k => c[k].visible === visible && c[k].oneRow && c[k].overflow <= 1) &&
    c.dirty.label === 'À enregistrer' && c.busy.label === 'Envoi…' && c.dirty.full === 'Modifications non enregistrées';
  for (const width of [375, 320]) {
  P = await openTab(width, 812);
  const phoneErrs = [];
  for (const [name, url, sel] of screens) {
    await P.goto(BASE + url);
    await P.waitFor(`!!document.querySelector(${JSON.stringify(sel)})`, 20000).catch(() => {});
    await sleep(500);
    const r = await P.ev(`(()=>{
      const sw = document.documentElement.scrollWidth, w = innerWidth;
      const hd = document.querySelector('.apphead');
      // en-tête : ses boutons sur une seule ligne (centres à quelques pixels près) ; le fil d'Ariane, lui, a la sienne
      const controls = hd ? [...hd.children].filter(e => e.offsetWidth > 0 && e.offsetHeight > 10 && !e.matches('nav.crumbs')).map(e => {
        const b = e.getBoundingClientRect();
        return { tag: e.tagName, class: e.className, y: Math.round(b.top + b.height / 2), x: Math.round(b.left), w: Math.round(b.width) };
      }) : [];
      const ys = controls.map(e => e.y);
      const oneRow = ys.length > 0 && Math.max(...ys) - Math.min(...ys) <= 8;
      return { found: !!document.querySelector(${JSON.stringify(sel)}), overflow: sw - w, oneRow, controls };
    })()`);
    ok(`téléphone ${width}px, ${name} : affiché, sans débordement, en-tête sur une ligne`, r.found && r.overflow <= 1 && r.oneRow, JSON.stringify(r));
    if (width === 320 && name === 'Informations') await P.capture('mobile-header-320.png');
    phoneErrs.push(...P.errs.map(e => name + ' : ' + e));
  }
  const phoneStatus = await P.ev(statusProbe);
  await P.ev(`setStatus(document.querySelector('.status'), 'dirty')`);
  await P.capture(`status-unsaved-${width}.png`);
  ok(`téléphone ${width}px : modifications en attente et envoi signalés, en-tête sur une ligne`, statusOK(phoneStatus, false), JSON.stringify(phoneStatus));
  const notice = await P.ev(`(() => {
    toast('Secteur mis à jour : modifié ailleurs', 'info');
    const box = document.querySelector('#toasts');
    return box.getAttribute('aria-live') === 'polite' && box.textContent.includes('modifié ailleurs') &&
      box.firstElementChild.classList.contains('info');
  })()`);
  await P.capture(`status-remote-update-${width}.png`);
  ok(`téléphone ${width}px : mise à jour distante annoncée dans un message informatif`, notice);
  ok(`téléphone ${width}px : aucune erreur console`, phoneErrs.length === 0, JSON.stringify(phoneErrs));
  // feuille du téléphone (fiche de la voie 1 ouverte) : la photo d'abord, le panneau à trois crans par-dessus
  const sheet = `(() => { const s = document.querySelector('#f-side'), m = document.querySelector('.main').getBoundingClientRect(), b = s.getBoundingClientRect();
    return { stop: s.dataset.sheet, h: Math.round(b.height), mh: Math.round(m.height), top: Math.round(b.top), stageBottom: Math.round(document.querySelector('.stagebar').getBoundingClientRect().bottom),
      stage: Math.round(document.querySelector('.stagewrap').getBoundingClientRect().height), tabs: getComputedStyle(s.querySelector('.tablist')).display !== 'none',
      title: document.querySelector('#f-sheet-title').textContent, expanded: document.querySelector('#f-sheet-title').getAttribute('aria-expanded'),
      voieRow: [...document.querySelectorAll('.fsgrp .fsnav')].some(e => e.offsetWidth > 0), toggle: document.querySelector('#f-side-toggle').offsetWidth > 0 }; })()`;
  const settle = () => sleep(450); // les crans s'animent en .2 s
  let sh = await P.ev(sheet);
  await P.capture(`mobile-sheet-closed-${width}.png`);
  ok(`téléphone ${width}px, feuille fermée : la photo prend l'écran, la voie choisie entre ‹ et ›`, sh.stop === 'ferme' && sh.h < 100 && !sh.tabs && sh.stageBottom <= sh.top + 1 &&
    sh.title.startsWith('1') && sh.title.includes('Première marche') && sh.expanded === 'false' && !sh.voieRow && !sh.toggle, JSON.stringify(sh));
  const photoH = sh.stage;
  await P.click('#f-sheet-title'); await settle();
  sh = await P.ev(sheet);
  await P.capture(`mobile-sheet-preview-${width}.png`);
  ok(`téléphone ${width}px, toucher la voie : aperçu (moitié de l'écran), photo recouverte sans être redimensionnée`, sh.stop === 'apercu' && Math.abs(sh.h - sh.mh / 2) < 30 && sh.tabs && sh.expanded === 'true' && Math.abs(sh.stage - photoH) <= 2, JSON.stringify(sh));
  await P.click('.sidegrip .gripbar'); await settle();
  sh = await P.ev(sheet);
  await P.capture(`mobile-sheet-full-${width}.png`);
  ok(`téléphone ${width}px, toucher la poignée : feuille complète`, sh.stop === 'complet' && sh.h > sh.mh * 0.85, JSON.stringify(sh));
  ok(`téléphone ${width}px, feuille complète : un seul menu ⋯ de la voie, en tête de la fiche, sans ‹ › en double`, await P.ev(`document.querySelectorAll('button[aria-label="Actions de la voie"]').length===1 && document.querySelector('#f-routemenu').offsetWidth > 0 && document.querySelector('#f-prev').offsetWidth === 0`));
  // tirer la poignée vers le bas, relâcher près du milieu : cran « aperçu »
  const [gx, gy] = await P.center('.sidegrip .gripbar');
  await P.drag(gx, gy, gx, gy + (sh.h - sh.mh / 2) - 20); await settle();
  sh = await P.ev(sheet);
  ok(`téléphone ${width}px, poignée tirée puis relâchée : va au cran le plus proche (aperçu)`, sh.stop === 'apercu', JSON.stringify(sh));
  await P.click('#f-sheet-next'); await sleep(300);
  ok(`téléphone ${width}px, › de la feuille : voie suivante`, (await P.ev(sheet)).title.includes('Petit fil') && await P.ev(`location.hash`) === '#voie-2');
  await P.ev(`document.activeElement.blur()`);
  await P.press('Escape'); await settle();
  sh = await P.ev(sheet);
  ok(`téléphone ${width}px, Échap (Retour) : la feuille se referme d'abord, la voie reste choisie`, sh.stop === 'ferme' && !sh.tabs && await P.ev(`__topoEditor.S.sel != null`), JSON.stringify(sh));
  await P.close();
  }
  P = await openTab(800, 1000);
  await P.goto(BASE + '/edit/site/demo/mur-echauffement');
  await P.waitFor(`!!document.querySelector('#routes')`, 20000);
  await sleep(500);
  const tabletStatus = await P.ev(statusProbe);
  ok('tablette : modifications en attente et envoi nommés dans l\'en-tête', statusOK(tabletStatus, true), JSON.stringify(tabletStatus));
  // tablette : le panneau sous la photo, réglé par sa glissière ; le bouton le replie ou le rouvre
  const panelBefore = await P.ev(`document.querySelector('.stagewrap').getBoundingClientRect().height`);
  await P.click('#f-side-toggle');
  ok('tablette, panneau replié : contenu masqué et photo agrandie', await P.ev(`(() => {
    const b = document.querySelector('#f-side-toggle'), s = document.querySelector('#f-side');
    return b.getAttribute('aria-expanded') === 'false' && b.getAttribute('aria-controls') === 'f-side' && s.classList.contains('collapsed') &&
      getComputedStyle(s.querySelector('.tablist')).display === 'none' && document.querySelector('.stagewrap').getBoundingClientRect().height > ${panelBefore} &&
      document.querySelector('.sheethead').offsetWidth === 0;
  })()`));
  await P.click('#f-side-toggle');
  ok('tablette, panneau déplié : navigation rétablie', await P.ev(`(() => {
    const b = document.querySelector('#f-side-toggle'), s = document.querySelector('#f-side');
    return b.getAttribute('aria-expanded') === 'true' && !s.classList.contains('collapsed') && getComputedStyle(s.querySelector('.tablist')).display !== 'none';
  })()`));
  await P.close();

  // ----- 2. ordinateur -----
  if (!process.env.MOBILE_ONLY) {
  P = await openTab(1400, 1000);
  await P.goto(BASE + '/edit/topo/demo/_apparence');
  await P.waitFor(`!!document.querySelector('#pdf-portrait')`, 20000);
  await sleep(500);
  // style « Sobre », taille des textes 90 %, rotation automatique décochée : tout s'écrit dans le thème du topo
  await P.ev(`[...document.querySelectorAll('.choices.bases .choice')].find(b => /Sobre/.test(b.textContent)).click()`);
  const saved = () => P.waitFor(`/Enregistré/.test(document.querySelector('.apphead .status')?.title || document.querySelector('.apphead .status')?.textContent || 'Enregistré')`, 15000).catch(() => {});
  ok('Apparence : style Sobre enregistré (base: sobre)', await until(() => /base: sobre/.test(themeFile())), themeFile());
  await saved(); await sleep(600);
  await P.ev(`(()=>{const r=document.querySelector('#pdf-scale'); r.value='0.9'; r.dispatchEvent(new Event('input',{bubbles:true})); r.dispatchEvent(new Event('change',{bubbles:true}));})()`);
  ok('Apparence : taille des textes 90 % (scale: 0.9)', await until(() => /scale: 0\.9/.test(themeFile())), themeFile());
  await saved(); await sleep(600);
  await P.ev(`document.querySelector('#pdf-portrait').click()`);
  ok('Apparence : rotation automatique décochée (portrait: [])', await until(() => /portrait: \[\]/.test(themeFile())), themeFile());
  await saved(); await sleep(600);
  await P.ev(`document.querySelector('#pdf-portrait').click()`);
  ok('Apparence : recochée, la clé disparaît', await until(() => !/portrait:/.test(themeFile())), themeFile());

  // secteur : « Saisie rapide » lisible une fois activée, nombre de tracés à jour, zoom caché sans photo ; plein écran
  // sur téléphone : toute la barre du bas tient dans l'écran
  await P.goto(BASE + '/edit/site/demo/mur-echauffement');
  await P.waitFor(`!!window.__topoEditor && !!document.querySelector('.f-photo-used')`, 20000);
  await P.ev(`document.querySelector('#f-quick').click()`); await sleep(200);
  ok('Saisie rapide activée : texte lisible (couleur du texte courant)', await P.ev(`getComputedStyle(document.querySelector('#f-quick')).color === getComputedStyle(document.body).color`));
  await P.ev(`document.querySelector('#f-quick').click()`);
  const used = () => P.ev(`document.querySelector('.f-photo-used').textContent`);
  const used0 = await used();
  await P.ev(`(()=>{const E=window.__topoEditor; E.selectRoute(E.S.routes[0].id); pushHistory(); E.S.routes[0].line = null; updateStatus();})()`);
  const used1 = await used();
  await P.ev(`window.__topoEditor.undo()`);
  ok('panneau Photos : nombre de tracés à jour', used0 === '6 tracés' && used1 === '5 tracés' && await used() === '6 tracés', used0 + ' → ' + used1);
  ok('zoom affiché avec une photo, caché sans', await P.ev(`(()=>{const S=window.__topoEditor.S, id=S.photoId, z=()=>document.querySelector('.zoomgrp').offsetWidth>0; const a=z(); S.photoId='aucune'; loadPhoto(); const b=z(); S.photoId=id; loadPhoto(); return a && !b;})()`));
  for (const w of [390, 320]) {
    await P.send('Emulation.setDeviceMetricsOverride', { width: w, height: 812, deviceScaleFactor: 1, mobile: true });
    await P.send('Emulation.setTouchEmulationEnabled', { enabled: true });
    await P.goto(BASE + '/edit/site/demo/mur-echauffement#voie-1');
    await P.waitFor(`!!window.__topoEditor && !!document.querySelector('.stagewrap button')`, 20000); await sleep(300);
    await P.ev(`[...document.querySelectorAll('.stagewrap button')].find(b => /plein écran/i.test(b.title + b.getAttribute('aria-label'))).click()`); await sleep(400);
    // sur téléphone, le plein écran s'ouvre en mode terrain (ou sur le dernier des deux qui a servi) : la barre complète
    // est derrière « Tous les outils »
    if (await P.ev(`!!window.__topoEditor.S.field`)) { await P.ev(`document.querySelector('#f-field-tools').click()`); await sleep(400); }
    ok(`téléphone ${w}px, plein écran : tous les outils`, await P.ev(`!window.__topoEditor.S.field && window.__topoEditor.S.fs && document.querySelector('.stagebar').offsetHeight > 0`));
    const out = await P.ev(`[...document.querySelectorAll('.stagebar button, .stagebar select')].filter(e => e.offsetWidth && (e.getBoundingClientRect().right > innerWidth + 1 || e.getBoundingClientRect().left < 0)).map(e => e.title)`);
    ok(`téléphone ${w}px, plein écran : barre du bas entière à l'écran`, await P.ev(`document.querySelector('.editor').classList.contains('sfs')`) && out.length === 0, JSON.stringify(out));
    await P.capture(`plein-ecran-${w}.png`);
    // Infos : la fiche courte remplace la première rangée, Tout pose le panneau sur la photo ; la photo ne bouge pas
    const stage = () => P.ev(`JSON.stringify(document.querySelector('#stage').getBoundingClientRect())`);
    const st0 = await stage();
    await P.ev(`document.querySelector('#f-fsinfo').click()`); await sleep(300);
    const outC = await P.ev(`[...document.querySelectorAll('.stagebar button, .stagebar select, .stagebar input')].filter(e => e.offsetWidth && (e.getBoundingClientRect().right > innerWidth + 1 || e.getBoundingClientRect().left < 0)).map(e => e.title || e.id)`);
    ok(`téléphone ${w}px, Infos : fiche courte entière à l'écran, photo inchangée`, await P.ev(`document.querySelector('#f-fsc-grade').offsetWidth > 0 && document.querySelector('#f-fsall').offsetWidth > 0`) && outC.length === 0 && await stage() === st0, JSON.stringify(outC));
    await P.ev(`document.querySelector('#f-fsall').click()`); await sleep(500);
    ok(`téléphone ${w}px, Tout : panneau posé sur la photo, rempli, photo inchangée`, await stage() === st0 && await P.ev(`(()=>{const s=document.querySelector('#f-side').getBoundingClientRect(), b=document.querySelector('.stagebar').getBoundingClientRect(); return s.height > 150 && Math.abs(s.bottom - b.top) < 2 && document.querySelector('#f-side .tablist').offsetHeight > 0 && document.querySelector('#f-name') && document.querySelector('#f-name').offsetWidth > 0;})()`));
    await P.capture(`plein-ecran-infos-${w}.png`);
    await P.goto('about:blank');
  }
  await P.send('Emulation.setTouchEmulationEnabled', { enabled: false });
  await P.send('Emulation.setDeviceMetricsOverride', { width: 1400, height: 1000, deviceScaleFactor: 1, mobile: false });
  await P.goto(BASE + '/edit/topo/demo/_apparence');
  await P.waitFor(`!!document.querySelector('#pdf-portrait')`, 20000); await sleep(300);

  // Publier : la fenêtre s'ouvre (sans compte : se connecter), Échap la ferme
  await P.ev(`document.querySelector('.pubbtn').click()`);
  await P.waitFor(`!!document.querySelector('.modal.pub .pubbody') && document.querySelector('.modal.pub .pubbody').textContent.length > 20`, 15000);
  ok('Publier : la fenêtre s\'ouvre et propose un hébergeur', await P.ev(`/GitHub|Codeberg|hébergeur/i.test(document.querySelector('.modal.pub').textContent)`), await P.ev(`document.querySelector('.modal.pub').textContent.slice(0, 200)`));
  ok('Publier sans compte : PDF et site en fichiers', await P.ev(`/PDF complet/.test(document.querySelector('.modal.pub .puboffline').textContent) && /Télécharger le site/.test(document.querySelector('.modal.pub .puboffline').textContent)`));
  await P.press('Escape'); await sleep(200);
  ok('Publier : Échap ferme la fenêtre', await P.ev(`!document.querySelector('.modal.pub')`));

  // Télécharger le site, sans compte : construit puis téléchargé (archive zip), écran « Site prêt »
  await P.ev(`document.querySelector('.pubbtn').click()`);
  await P.waitFor(`!!document.querySelector('.modal.pub .puboffline')`, 15000);
  await P.ev(`[...document.querySelectorAll('.modal.pub .puboffline button')].find(b => /site/.test(b.textContent)).click()`);
  await P.waitFor(`!document.querySelector('.modal.pub') && !!document.querySelector('.modal.dlg [aria-label="Télécharger le site"]')`, 5000);
  await P.ev(`(() => { const c = document.querySelector('.modal.dlg .dlgcheck input'); if (c.checked) c.click(); document.querySelector('.modal.dlg .dlgactions .primary').click(); })()`);
  await P.waitFor(`!!document.querySelector('.modal.dlg [aria-label="Site prêt"]')`, 60000);
  ok('site : archive prête et téléchargeable', await P.ev(`fetch('/api/site.zip').then(r => r.ok && r.headers.get('Content-Type') === 'application/zip')`));
  await P.ev(`document.querySelector('.modal.dlg .dlgactions .primary').click()`); await sleep(200);

  // Pour l'imprimerie : papier dans une liste, dos calculé (son champ n'apparaît que si l'imprimeur a donné sa valeur),
  // une valeur illisible bloque le bouton
  await P.ev(`(printDialog(), 0)`); // sans attendre sa promesse (résolue à la fermeture)
  await P.waitFor(`!!document.querySelector('.modal.dlg[class] [aria-label="Fichiers pour l\\'imprimerie"]')`, 5000);
  ok('imprimerie : papier en liste (couché mat 115 g par défaut), dos calculé', await P.ev(`(() => {
    const sel = document.querySelector('.modal.dlg select[aria-label="Papier des pages intérieures"]');
    const sp = document.querySelector('.modal.dlg [aria-label="Épaisseur du dos en mm"]');
    return !!sel && sel.value === '0.1' && sp.closest('label').hidden && !document.querySelector('.modal.dlg .dlgactions .primary').disabled;
  })()`));
  await P.ev(`(() => { const c = [...document.querySelectorAll('.modal.dlg .dlgcheck input')].find(i => /imprimeur m/.test(i.parentElement.textContent)); c.click();
    const i = document.querySelector('.modal.dlg [aria-label="Épaisseur du dos en mm"]'); i.value = 'abc'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
  ok('imprimerie : épaisseur de l\'imprimeur illisible, bouton bloqué', await P.ev(`document.querySelector('.modal.dlg .dlgactions .primary').disabled`));
  await P.ev(`(() => { const i = document.querySelector('.modal.dlg [aria-label="Épaisseur du dos en mm"]'); i.value = '8,4'; i.dispatchEvent(new Event('input', { bubbles: true })); })()`);
  ok('imprimerie : « 8,4 » accepté', await P.ev(`!document.querySelector('.modal.dlg .dlgactions .primary').disabled`));
  await P.ev(`(() => { const s = document.querySelector('.modal.dlg select[aria-label="Papier des pages intérieures"]'); s.value = 'other'; s.dispatchEvent(new Event('change', { bubbles: true })); })()`);
  ok('imprimerie : « Autre papier » demande l\'épaisseur d\'une feuille', await P.ev(`!document.querySelector('.modal.dlg [aria-label="Épaisseur d\\'une feuille en mm"]').closest('label').hidden`));
  await P.press('Escape'); await sleep(200);
  ok('imprimerie : Échap ferme la fenêtre', await P.ev(`!document.querySelector('.modal.dlg')`));

  // Couverture composée : la fenêtre montre les textes, « + Texte » en ajoute un, les polices arrivent (thème d'abord)
  await P.ev(`(coverEditor({ title: 'Couverture', aspect: 210 / 297, design: { texts: [{ text: 'Mon topo', x: 0.5, y: 0.2, size: 8 }] } }), 0)`);
  await P.waitFor(`!!document.querySelector('.modal.coved .cvpage .cvtext')`, 5000);
  ok('couverture : le texte est posé', await P.ev(`document.querySelectorAll('.modal.coved .cvtext').length === 1 && document.querySelector('.modal.coved .cvtext').textContent === 'Mon topo'`));
  await P.ev(`document.querySelector('.cvtoolbar [aria-label="Texte"]').click()`);
  ok('couverture : l\'outil Texte en ajoute un, sélectionné', await P.ev(`document.querySelectorAll('.modal.coved .cvtext').length === 2 && !!document.querySelector('.modal.coved .cvtext.sel')`));
  ok('couverture : polices du thème proposées', await P.ev(`[...document.querySelectorAll('#cvfonts option')].some(o => o.value === 'Kalam')`));
  // dessin : un rectangle tracé avec son outil est choisi (poignées), « Annuler » le retire, « Rétablir » le remet
  await P.ev(`(() => {
    document.querySelector('.cvtoolbar [aria-label="Rectangle ou bandeau"]').click();
    const pg = document.querySelector('.cvstage .cvpage'), r = pg.getBoundingClientRect();
    const at = (x, y) => ({ bubbles: true, clientX: r.left + x * r.width, clientY: r.top + y * r.height, pointerId: 1 });
    pg.dispatchEvent(new PointerEvent('pointerdown', at(0.1, 0.6)));
    window.dispatchEvent(new PointerEvent('pointermove', at(0.8, 0.75)));
    window.dispatchEvent(new PointerEvent('pointerup', at(0.8, 0.75)));
  })()`);
  ok('couverture : rectangle dessiné, choisi, outil Sélection repris', await P.ev(`document.querySelectorAll('.cvstage .cvshapes rect').length === 1 && document.querySelectorAll('.cvknob').length === 4 && document.querySelector('.cvstage').dataset.tool === 'select'`));
  await P.ev(`document.querySelector('.modal.coved [aria-label="Annuler le dernier geste"]').click()`);
  ok('couverture : Annuler retire le rectangle', await P.ev(`document.querySelectorAll('.cvstage .cvshapes rect').length === 0`));
  await P.ev(`document.querySelector('.modal.coved [aria-label="Rétablir le geste annulé"]').click()`);
  ok('couverture : Rétablir le remet', await P.ev(`document.querySelectorAll('.cvstage .cvshapes rect').length === 1`));
  // alignement : deux éléments choisis (Maj + clic), alignés à gauche ; puis un seul, centré sur la page
  await P.ev(`(() => {
    const t = document.querySelectorAll('.cvstage .cvtext'), sh = document.querySelector('.cvstage .cvshapes rect');
    t[0].dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, pointerId: 1 })); window.dispatchEvent(new PointerEvent('pointerup', { pointerId: 1 }));
    document.querySelector('.cvstage .cvshapes rect').dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, shiftKey: true, pointerId: 1 }));
    window.dispatchEvent(new PointerEvent('pointerup', { pointerId: 1 }));
  })()`);
  ok('couverture : Maj + clic choisit deux éléments', await P.ev(`/2 éléments choisis/.test(document.querySelector('.cvpanel').textContent)`));
  await P.ev(`document.querySelector('.cvpanel [aria-label="Aligner à gauche"]').click()`);
  ok('couverture : alignés à gauche', await P.ev(`(() => { const a = document.querySelector('.cvstage .cvtext').getBoundingClientRect().left, b = document.querySelector('.cvstage .cvshapes rect').getBoundingClientRect().left; return Math.abs(a - b) < 1.5; })()`),
    await P.ev(`[document.querySelector('.cvstage .cvtext').getBoundingClientRect().left, document.querySelector('.cvstage .cvshapes rect').getBoundingClientRect().left]`));
  await P.ev(`(() => { const pg = document.querySelector('.cvstage .cvpage'); pg.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, pointerId: 1 })); window.dispatchEvent(new PointerEvent('pointerup', { pointerId: 1 })); })()`);
  await P.ev(`(() => { const r = document.querySelector('.cvstage .cvshapes rect'); r.dispatchEvent(new PointerEvent('pointerdown', { bubbles: true, pointerId: 1 })); window.dispatchEvent(new PointerEvent('pointerup', { pointerId: 1 })); })()`);
  await P.ev(`document.querySelector('.cvpanel [aria-label="Centrer horizontalement sur la page"]').click()`);
  ok('couverture : un élément centré sur la page', await P.ev(`(() => { const p = document.querySelector('.cvstage .cvpage').getBoundingClientRect(), r = document.querySelector('.cvstage .cvshapes rect').getBoundingClientRect(); return Math.abs((r.left + r.width / 2) - (p.left + p.width / 2)) < 1.5; })()`));
  await P.press('Escape'); await sleep(200);
  ok('couverture : Échap ferme sans enregistrer', await P.ev(`!document.querySelector('.modal.coved')`));

  // assistant : sans compte connecté (configuration du test vide), il mène à une adresse de dépôt ou à « Mon propre serveur »
  await P.ev(`cloneDialog({}, () => {})`);
  await P.waitFor(`!!document.querySelector('.modal [aria-label="Ouvrir depuis un compte en ligne"] button')`, 15000);
  await sleep(300);
  const other = await P.ev(`(()=>{const b=[...document.querySelectorAll('.modal button')].find(b => /Mon propre serveur/.test(b.textContent)); if (b) b.click(); return !!b;})()`);
  await sleep(300);
  ok('assistant : un champ d\'adresse (dépôt ou hébergeur)' + (other ? ' après « Mon propre serveur »' : ''), await P.ev(`!!document.querySelector('.modal input[type=text], .modal input[type=url], .modal input:not([type])')`),
    await P.ev(`document.querySelector('.modal').textContent.slice(0, 200)`));
  await P.press('Escape'); await sleep(200);
  ok('assistant : Échap ferme la fenêtre', await P.ev(`!document.querySelector('[aria-label="Ouvrir depuis un compte en ligne"]')`));

  // bouton Compte de l'en-tête : « Compte » sans compte ; la fenêtre propose les trois hébergeurs en cartes
  const hasAcct = await P.ev(`(() => { const b = document.querySelector('.apphead .acctbtn'); return b && !b.hidden; })()`);
  if (hasAcct) {
    ok('compte : « Compte » sans compte', await P.ev(`document.querySelector('.apphead .acctbtn .lb').textContent === 'Compte' && !document.querySelector('.apphead .acctbtn').classList.contains('on')`));
    await P.ev(`document.querySelector('.apphead .acctbtn').click()`);
    await P.waitFor(`document.querySelectorAll('.modal [aria-label="Compte"] .orp-host').length === 3`, 15000);
    ok('compte : trois cartes (GitHub, Codeberg, Mon propre serveur)', await P.ev(`[...document.querySelectorAll('.modal .orp-host strong')].map(e => e.textContent).join('|')`) === 'GitHub|Codeberg|Mon propre serveur');
    await P.press('Escape'); await sleep(200);
    // Codeberg (réponses simulées) : l'attente dure tant que l'accord n'est pas donné, puis la fenêtre montre le compte ; un échec est dit
    await P.ev(`(() => { const f = window.fetch, js = o => Promise.resolve(new Response(JSON.stringify(o), { headers: { 'Content-Type': 'application/json' } }));
      window.__fetch0 = f; window.__open0 = window.open; window.open = () => null; window.__gh = { available: true };
      window.fetch = (u, o) => String(u).endsWith('/forge/probe') ? js({ name: 'Codeberg', url: 'https://codeberg.org', oauth: true, pages: true }) : String(u).endsWith('/oauth/start') ? js({ url: 'about:blank' }) : String(u).endsWith('/api/github') ? js(window.__gh) : f(u, o); })()`);
    const codeberg = async () => {
      await P.ev(`[...document.querySelectorAll('.modal .orp-host')].find(b => /Codeberg/.test(b.textContent)).click()`);
      await P.waitFor(`[...document.querySelectorAll('.modal button')].some(b => b.textContent === 'Se connecter à Codeberg')`, 5000);
      await P.ev(`[...document.querySelectorAll('.modal button')].find(b => b.textContent === 'Se connecter à Codeberg').click()`);
    };
    await P.ev(`document.querySelector('.apphead .acctbtn').click()`);
    await P.waitFor(`document.querySelectorAll('.modal .orp-host').length === 3`, 15000);
    await codeberg(); await sleep(4700); // deux lectures du compte sans réponse
    ok('compte, Codeberg : l\'attente continue', /En attente/.test(await P.ev(`document.querySelector('.modal').textContent`)));
    await P.ev(`window.__gh = { available: true, login: { state: 'error', error: 'refus' } }`); await sleep(2500);
    ok('compte, Codeberg : l\'échec est dit, avec le choix de l\'hébergeur', await P.ev(`document.querySelector('.modal').textContent.includes('abouti (refus)') && document.querySelectorAll('.modal .orp-host').length === 3`));
    await P.ev(`window.__gh = { available: true }`);
    // application Android : la page « Authorize » de GitHub, sans code ; le code reste proposé
    await P.press('Escape'); await sleep(200);
    await P.ev(`window.__gh = { available: true, login: { state: 'pending', web: true, verification_uri: 'https://github.com/login/oauth/authorize?x', expires: '2099-01-01T00:00:00Z' } }`);
    await P.ev(`document.querySelector('.apphead .acctbtn').click()`);
    await P.waitFor(`[...document.querySelectorAll('.modal button')].some(b => b.textContent === 'Rouvrir la page')`, 5000);
    ok('compte, application Android : accord dans le navigateur, code en secours', await P.ev(`!document.querySelector('.modal .orp-code') && document.querySelector('.modal').textContent.includes('Se connecter avec un code')`));
    await P.press('Escape'); await sleep(200);
    await P.ev(`window.__gh = { available: true }; document.querySelector('.apphead .acctbtn').click()`);
    await P.waitFor(`document.querySelectorAll('.modal .orp-host').length === 3`, 5000);
    await codeberg(); await P.ev(`window.__gh = { available: true, account: { login: 'grimpeuse', forge: 'Codeberg', kind: 'forgejo' } }`); await sleep(2500);
    ok('compte, Codeberg : le compte connecté s\'affiche seul', await P.ev(`/Connecté à Codeberg/.test(document.querySelector('.modal').textContent)`));
    await P.press('Escape'); await sleep(200);
    await P.ev(`window.fetch = window.__fetch0; window.open = window.__open0; accountRefresh()`); await sleep(200);
    // compte connecté (réponse simulée dans la page : aucun vrai compte) : identifiant dans l'en-tête, fenêtre du compte
    await P.ev(`(() => { const f = window.fetch; window.__fetch0 = f; window.fetch = (u, o) => String(u).endsWith('/api/github') ? Promise.resolve(new Response(JSON.stringify({ available: true, account: { login: 'grimpeuse', forge: 'GitHub', kind: 'github' } }), { headers: { 'Content-Type': 'application/json' } })) : f(u, o); })()`);
    await P.ev(`accountRefresh()`); await sleep(200);
    ok('compte : identifiant et pastille verte dans l\'en-tête', await P.ev(`document.querySelector('.apphead .acctbtn .lb').textContent === 'grimpeuse' && document.querySelector('.apphead .acctbtn').classList.contains('on')`));
    await P.ev(`document.querySelector('.apphead .acctbtn').click()`);
    await P.waitFor(`!!document.querySelector('.modal [aria-label="Compte"] .orp-who')`, 15000);
    ok('compte : « Connecté à GitHub : grimpeuse »', /Connecté à GitHub : grimpeuse/.test(await P.ev(`document.querySelector('.modal .orp-who').textContent`)));
    await P.ev(`[...document.querySelectorAll('.modal button')].find(b => b.textContent === 'Se déconnecter').click()`); await sleep(200);
    ok('compte : déconnexion confirmée d\'abord, rien n\'est supprimé en ligne', /Rien n'est supprimé en ligne/.test(await P.ev(`document.querySelector('.modal').textContent`)));
    await P.ev(`[...document.querySelectorAll('.modal button')].find(b => b.textContent === 'Annuler').click()`); await sleep(200);
    ok('compte : Annuler revient au compte', await P.ev(`!!document.querySelector('.modal .orp-who')`));
    await P.press('Escape'); await sleep(200);
    await P.ev(`window.fetch = window.__fetch0; accountRefresh()`); await sleep(200);
  }
  ok('ordinateur : aucune erreur console', P.errs.length === 0, JSON.stringify(P.errs));
  }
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
