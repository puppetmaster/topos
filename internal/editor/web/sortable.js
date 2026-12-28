'use strict';
/* Ordonner une liste par glisser-déposer, au clavier ou par un menu.
   Chargé après common.js (h, toast) et avant les pages.

   sortable(container, o) :
   - o.itemSel : sélecteur des éléments (enfants directs de container) ;
   - o.handle : sélecteur de la poignée DANS un élément (défaut « .draghandle ») ; null = tout l'élément se glisse
     (un simple clic reste un clic : on ne glisse qu'après 6 px de déplacement) ;
   - o.axis : 'y' (liste, défaut) ou 'x' (vignettes) ;
   - o.key(el) : identifiant stable de l'élément (rend le focus après un déplacement) ;
   - o.label(el) : nom lu par les lecteurs d'écran ;
   - o.onMove(from, to) : applique le déplacement (peut être asynchrone). Un refus (exception) remet l'ordre précédent
     et affiche l'erreur ; en cas de succès, o.undo !== false propose « Annuler » (l'inverse du déplacement) ;
   - o.press : au doigt, un appui long sur l'élément le prend, sans passer par sa poignée ;
   - o.enabled() : faux = poignées inertes (liste filtrée…).
   Clavier : flèches haut / bas (ou gauche / droite) sur la poignée ; Alt + flèche sur un élément sans poignée ;
   Début / Fin vont aux extrémités. Souris, doigt et stylet : événements « pointer ». */
function sortable(container, o) {
  const axis = o.axis || 'y', handleSel = o.handle === undefined ? '.draghandle' : o.handle;
  const items = () => [...container.children].filter(c => c.matches(o.itemSel));
  let drag = null, busy = false;
  const live = (() => { let n = document.getElementById('sortlive'); if (!n) { n = h('div', { id: 'sortlive', class: 'sr', 'aria-live': 'polite', role: 'status' }); document.body.append(n); } return n; })();
  const say = (el, i, n) => { live.textContent = ''; setTimeout(() => { live.textContent = (o.label ? o.label(el) : tr('Élément')) + tr(' : position {0} sur {1}', i + 1, n); }, 30); };
  const on = () => !o.enabled || o.enabled();

  async function apply(from, to, snapshot) {
    if (busy || from === to) return;
    busy = true;
    const el = items()[to];
    try {
      await o.onMove(from, to);
      const list = items();
      if (el) say(el, to, list.length);
      if (o.undo !== false && o.onMove.length >= 2) toast((o.label && el ? o.label(el) + tr(' déplacé') : tr('Ordre modifié')) + ' (position ' + (to + 1) + ')', '', { label: tr('Annuler'), onclick: async () => {
        try { await o.onMove(to, from); } catch (e) { toast(tr('Impossible d\'annuler : ') + e.message, 'err'); }
      } });
    } catch (e) {
      if (snapshot) container.replaceChildren(...snapshot.concat([...container.children].filter(c => !c.matches(o.itemSel))));
      toast(tr('Ordre inchangé : ') + (e && e.message ? e.message : tr('échec')), 'err');
    } finally { busy = false; }
  }
  const focusKey = k => requestAnimationFrame(() => {
    const el = items().find(x => o.key && o.key(x) === k);
    const t = el && (handleSel ? el.querySelector(handleSel) : el);
    if (t) t.focus();
  });

  // ----- souris, doigt, stylet -----
  container.addEventListener('pointerdown', ev => {
    if (busy || !on() || (ev.pointerType === 'mouse' && ev.button !== 0)) return;
    const hd = handleSel ? ev.target.closest(handleSel) : ev.target.closest(o.itemSel);
    if (!hd) { if (o.press && ev.pointerType === 'touch') pressStart(ev); return; }
    const el = hd.closest(o.itemSel);
    if (!el || el.parentNode !== container) return;
    const list = items();
    drag = { el, hd, pid: ev.pointerId, x0: ev.clientX, y0: ev.clientY, from: list.indexOf(el), snapshot: list.slice(), moved: false, handleOnly: !!handleSel, raf: 0 };
    if (handleSel) { ev.preventDefault(); try { hd.setPointerCapture(ev.pointerId); } catch (e) { /* ignoré */ } }
    // déplacer un élément dans le DOM fait perdre la capture du pointeur : on suit donc le glisser sur la fenêtre,
    // sinon un lâcher au-dessus d'une barre voisine (hors de la liste) n'arriverait jamais ici
    window.addEventListener('pointermove', onPointerMove); window.addEventListener('pointerup', end); window.addEventListener('pointercancel', end);
  });
  // o.press : au doigt, un appui long sur l'élément le prend (la poignée est masquée sur téléphone). Le doigt qui bouge
  // avant fait défiler la page, comme partout.
  let press = null;
  function pressStart(ev) {
    const el = ev.target.closest(o.itemSel);
    pressEnd();
    if (!el || el.parentNode !== container || ev.target.closest('button, .menu')) return;
    const { pointerId: pid, clientX: x0, clientY: y0 } = ev;
    const mv = e => { if (e.pointerId === pid && Math.hypot(e.clientX - x0, e.clientY - y0) > 8) pressEnd(); };
    const t = setTimeout(() => {
      pressEnd();
      const list = items();
      drag = { el, hd: el, pid, x0, y0, from: list.indexOf(el), snapshot: list.slice(), moved: true, handleOnly: true, raf: 0 };
      el.classList.add('dragging'); container.classList.add('sorting');
      if (navigator.vibrate) navigator.vibrate(15);
      window.addEventListener('pointermove', onPointerMove); window.addEventListener('pointerup', end); window.addEventListener('pointercancel', end);
    }, 450);
    press = { t, mv };
    window.addEventListener('pointermove', mv); window.addEventListener('pointerup', pressEnd); window.addEventListener('pointercancel', pressEnd);
  }
  function pressEnd() {
    if (!press) return;
    clearTimeout(press.t);
    window.removeEventListener('pointermove', press.mv); window.removeEventListener('pointerup', pressEnd); window.removeEventListener('pointercancel', pressEnd);
    press = null;
  }
  if (o.press) {
    // élément pris : ni défilement, ni menu du lien, ni glisser du navigateur
    container.addEventListener('touchmove', ev => { if (drag && ev.cancelable) ev.preventDefault(); }, { passive: false });
    container.addEventListener('contextmenu', ev => { if (drag || press) ev.preventDefault(); });
    container.addEventListener('dragstart', ev => { if (drag || press) ev.preventDefault(); });
  }
  const scroller = () => { let p = container.parentElement; while (p && p !== document.body) { if (/(auto|scroll)/.test(getComputedStyle(p).overflowY) && p.scrollHeight > p.clientHeight) return p; p = p.parentElement; } return null; };
  function autoscroll(y) {
    const sc = scroller(); if (!sc) return;
    const r = sc.getBoundingClientRect();
    if (y < r.top + 40) sc.scrollTop -= 14; else if (y > r.bottom - 40) sc.scrollTop += 14;
  }
  function onPointerMove(ev) {
    if (!drag || ev.pointerId !== drag.pid) return;
    if (!drag.moved) {
      if (Math.hypot(ev.clientX - drag.x0, ev.clientY - drag.y0) < (drag.handleOnly ? 4 : 6)) return;
      drag.moved = true;
      if (!drag.handleOnly) { try { container.setPointerCapture(ev.pointerId); } catch (e) { /* ignoré */ } }
      drag.el.classList.add('dragging'); container.classList.add('sorting');
    }
    ev.preventDefault();
    autoscroll(ev.clientY);
    const list = items().filter(x => x !== drag.el);
    // élément sous le pointeur (ou le plus proche) ; on passe avant ou après lui selon le côté du centre
    let best = null, bd = Infinity;
    for (const x of list) {
      const r = x.getBoundingClientRect();
      const inside = ev.clientX >= r.left && ev.clientX <= r.right && ev.clientY >= r.top && ev.clientY <= r.bottom;
      const d = inside ? 0 : Math.hypot(Math.max(r.left - ev.clientX, 0, ev.clientX - r.right), Math.max(r.top - ev.clientY, 0, ev.clientY - r.bottom));
      if (d < bd) { bd = d; best = x; }
    }
    if (!best) return;
    const r = best.getBoundingClientRect();
    // une seule colonne (téléphone) : c'est la hauteur qui compte
    const column = list.every(x => Math.abs(x.getBoundingClientRect().left - r.left) < 2);
    const before = axis === 'x' && !column ? ev.clientX < r.left + r.width / 2 : ev.clientY < r.top + r.height / 2;
    const ref = before ? best : best.nextElementSibling;
    if (ref !== drag.el && drag.el.nextElementSibling !== ref) container.insertBefore(drag.el, ref);
  }
  function end(ev) {
    if (!drag || (ev && ev.pointerId !== drag.pid)) return;
    const d = drag; drag = null;
    window.removeEventListener('pointermove', onPointerMove); window.removeEventListener('pointerup', end); window.removeEventListener('pointercancel', end);
    try { d.hd.releasePointerCapture(d.pid); } catch (e) { /* ignoré */ }
    d.el.classList.remove('dragging'); container.classList.remove('sorting');
    if (!d.moved) return;
    // un glisser ne doit pas valider le clic qui suit
    const swallow = e => { e.stopPropagation(); e.preventDefault(); };
    container.addEventListener('click', swallow, { capture: true, once: true });
    setTimeout(() => container.removeEventListener('click', swallow, { capture: true }), 0);
    const to = items().indexOf(d.el);
    if (ev && ev.type === 'pointercancel') { container.replaceChildren(...d.snapshot.concat([...container.children].filter(c => !c.matches(o.itemSel)))); return; }
    if (to !== d.from) { const k = o.key && o.key(d.el); apply(d.from, to, d.snapshot).then(() => k && focusKey(k)); }
  }
  container.addEventListener('lostpointercapture', ev => { if (drag && !drag.moved && ev.pointerId === drag.pid) { drag = null; window.removeEventListener('pointermove', onPointerMove); window.removeEventListener('pointerup', end); window.removeEventListener('pointercancel', end); } });

  // ----- clavier -----
  container.addEventListener('keydown', ev => {
    const hd = handleSel ? ev.target.closest(handleSel) : ev.target.closest(o.itemSel);
    if (!hd || !on() || busy) return;
    const fwd = axis === 'x' ? ['ArrowRight', 'ArrowDown'] : ['ArrowDown'], back = axis === 'x' ? ['ArrowLeft', 'ArrowUp'] : ['ArrowUp'];
    if (!handleSel && !ev.altKey) return;
    if (handleSel && (ev.ctrlKey || ev.metaKey)) return;
    let d = 0, abs = null;
    if (fwd.includes(ev.key)) d = 1; else if (back.includes(ev.key)) d = -1;
    else if (ev.key === 'Home') abs = 0; else if (ev.key === 'End') abs = Infinity;
    else { if (handleSel && (ev.key === 'Enter' || ev.key === ' ')) { ev.preventDefault(); ev.stopPropagation(); } return; }
    ev.preventDefault(); ev.stopPropagation();
    const el = hd.closest(o.itemSel), list = items(), from = list.indexOf(el);
    const to = abs === null ? from + d : Math.min(list.length - 1, abs);
    if (to < 0 || to >= list.length || to === from) return;
    const k = o.key && o.key(el);
    const ref = to > from ? list[to].nextElementSibling : list[to];
    container.insertBefore(el, ref);
    apply(from, to, list).then(() => k && focusKey(k));
  });
}

/* Poignée de déplacement : bouton avec son nom (lu par les lecteurs d'écran) ; les flèches la déplacent. */
const sortHandle = (what, axis) => h('button', { type: 'button', class: 'draghandle', title: tr('Glisser pour déplacer, ou flèches ') + (axis === 'x' ? '← →' : '↑ ↓'),
  'aria-label': tr('Déplacer ') + what + tr(' : glisser, ou flèches ') + (axis === 'x' ? tr('gauche et droite') : tr('haut et bas')), onclick: ev => ev.stopPropagation() },
  sv('svg', { width: 14, height: 18, viewBox: '0 0 14 18', 'aria-hidden': 'true', fill: 'currentColor' },
    ...[3, 9, 15].flatMap(y => [sv('circle', { cx: 4, cy: y, r: 1.6 }), sv('circle', { cx: 10, cy: y, r: 1.6 })])));
