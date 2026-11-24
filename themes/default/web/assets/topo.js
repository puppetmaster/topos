/* topo.js — vanille, sans dépendance. Fonctionne sans JS : les tracés sont statiques. */
(function () {
  'use strict';
  var $ = function (s, r) { return (r || document).querySelector(s); };
  var $$ = function (s, r) { return Array.prototype.slice.call((r || document).querySelectorAll(s)); };
  var norm = function (s) { return s.normalize('NFD').replace(/[̀-ͯ]/g, '').toLowerCase(); };
  $$('.js-only, [data-chips]').forEach(function (el) { el.hidden = false; });
  var reduce = window.matchMedia && matchMedia('(prefers-reduced-motion: reduce)').matches;

  /* ---------- page secteur : voie <-> tracé ---------- */
  var routes = $$('.route');
  if (routes.length) {
    var wraps = $$('.photo-wrap');
    var pinned = null;

    var clear = function () {
      $$('.is-active').forEach(function (e) { e.classList.remove('is-active'); });
      wraps.forEach(function (w) { w.classList.remove('has-active'); });
    };
    var show = function (id) {
      clear();
      if (!id) return;
      $$('[data-route="' + id + '"]').forEach(function (e) { e.classList.add('is-active'); });
      wraps.forEach(function (w) { if ($('[data-route="' + id + '"]', w)) w.classList.add('has-active'); });
    };
    var pin = function (id) {
      pinned = pinned === id ? null : id;
      show(pinned);
    };
    var revealPhoto = function (id) {
      var t = $('.photo-wrap [data-route="' + id + '"]');
      if (!t) return;
      var w = t.closest('.photo-wrap'), r = w.getBoundingClientRect();
      if (r.top < 60 || r.bottom > window.innerHeight) {
        w.scrollIntoView({ block: 'center', behavior: reduce ? 'auto' : 'smooth' });
      }
    };
    var target = function (e) { return e.target.closest && e.target.closest('[data-route]'); };

    /* ---------- infobulle de voie (amélioration progressive) ---------- */
    var main = $('main') || document.body;
    var seeLabel = main.getAttribute('data-see-in-list') || '';
    var tip = document.createElement('div');
    tip.className = 'route-tip';
    tip.id = 'route-tip';
    tip.setAttribute('role', 'tooltip');
    tip.hidden = true;
    document.body.appendChild(tip);
    var tipId = null, tipTouch = false, tipDesc = null;

    var hideTip = function () {
      if (tipDesc) { tipDesc.removeAttribute('aria-describedby'); tipDesc = null; }
      tipId = null; tipTouch = false;
      tip.classList.remove('is-open', 'is-touch');
      tip.hidden = true;
    };
    // fiche de la liste clonée, sans id ni data-route (rien ne doit réagir dessus)
    var fill = function (id, touch) {
      var li = document.getElementById(id);
      if (!li) return false;
      tip.textContent = '';
      var card = document.createElement('div');
      card.className = li.className.replace(/\b(route|has-line|is-active|is-off)\b/g, '').trim();
      card.style.cssText = li.style.cssText;
      Array.prototype.forEach.call(li.children, function (c) {
        var k = c.cloneNode(true);
        $$('[id]', k).forEach(function (n) { n.removeAttribute('id'); });
        card.appendChild(k);
      });
      tip.style.cssText = li.style.cssText;
      tip.appendChild(card);
      if (touch && seeLabel) {
        var go = document.createElement('a');
        go.className = 'route-tip-go';
        go.href = '#' + id;
        go.textContent = seeLabel + ' ↓';
        tip.appendChild(go);
      }
      return true;
    };
    // x,y : point (pointeur ou doigt) ; r : rectangle d'ancrage (pastille) ; up : préfère au-dessus (doigt)
    var place = function (x, y, r, up) {
      var vw = document.documentElement.clientWidth, vh = window.innerHeight, m = 8;
      var w = tip.offsetWidth, h = tip.offsetHeight, l, t;
      if (r) {
        l = r.left + r.width / 2 - w / 2;
        t = r.bottom + 8;
        if (t + h > vh - m) t = r.top - 8 - h;
      } else if (up) {
        l = x - w / 2;
        t = y - 28 - h;
        if (t < m) t = y + 28;
      } else {
        l = x + 14; t = y + 18;
        if (l + w > vw - m) l = x - 14 - w;
        if (t + h > vh - m) t = y - 12 - h;
      }
      tip.style.left = Math.max(m, Math.min(l, vw - w - m)) + 'px';
      tip.style.top = Math.max(m, Math.min(t, vh - h - m)) + 'px';
    };
    var openTip = function (t, x, y, touch, anchored) {
      var id = t.dataset.route;
      if (t.classList.contains('is-off') || !fill(id, touch)) { hideTip(); return; }
      if (tipDesc) tipDesc.removeAttribute('aria-describedby');
      var wrap = t.closest('.photo-wrap');
      var bt = $('.badge[data-route="' + id + '"]', wrap);
      tipDesc = bt;
      if (bt) bt.setAttribute('aria-describedby', 'route-tip');
      tipId = id; tipTouch = !!touch;
      tip.classList.toggle('is-touch', !!touch);
      tip.hidden = false;
      place(x, y, anchored && bt ? bt.getBoundingClientRect() : null, touch);
      void tip.offsetWidth; // mesurée et placée avant de passer à opacité 1
      tip.classList.add('is-open');
    };
    var closeTip = function () { hideTip(); show(pinned); };
    var goList = function (id) {
      hideTip();
      pinned = id; show(id);
      if (location.hash === '#' + id) {
        var li = document.getElementById(id);
        if (li) li.scrollIntoView({ block: 'start', behavior: reduce ? 'auto' : 'smooth' });
      } else location.hash = id;
    };
    var photoTarget = function (e) {
      var n = e.target.closest && e.target.closest('[data-route]');
      return n && n.closest('.photo-wrap') ? n : null;
    };

    // survol souris : mise en évidence + infobulle (suit le pointeur sur le tracé, ancrée à la pastille)
    document.addEventListener('pointerover', function (e) {
      if (e.pointerType !== 'mouse') return;
      var t = target(e);
      if (!t || t.classList.contains('is-off')) return;
      show(t.dataset.route);
      if (photoTarget(e)) openTip(t, e.clientX, e.clientY, false, t.classList.contains('badge'));
    });
    document.addEventListener('pointermove', function (e) {
      if (e.pointerType !== 'mouse' || !tipId || tipTouch) return;
      var t = photoTarget(e);
      if (t && t.dataset.route === tipId && !t.classList.contains('badge')) place(e.clientX, e.clientY, null, false);
    });
    document.addEventListener('pointerout', function (e) {
      if (e.pointerType !== 'mouse') return;
      var t = target(e);
      if (!t) return;
      var to = e.relatedTarget && e.relatedTarget.closest ? e.relatedTarget.closest('[data-route]') : null;
      if (to && to.dataset.route === t.dataset.route) return; // on reste sur la même voie
      show(pinned);
      hideTip();
    });
    // focus clavier : infobulle ancrée à la pastille ; Échap la ferme
    document.addEventListener('focusin', function (e) {
      var t = target(e);
      if (!t) return;
      show(t.dataset.route);
      var vis = false;
      try { vis = t.matches(':focus-visible'); } catch (x) { vis = false; }
      if (vis && t.classList.contains('badge')) openTip(t, 0, 0, false, true);
    });
    document.addEventListener('focusout', function () {
      // l'infobulle tactile reste ouverte (le focus change au tap) ; sinon retour au repos
      if (tipTouch) show(tipId); else closeTip();
    });
    document.addEventListener('keydown', function (e) { if (e.key === 'Escape' && tipId) closeTip(); });
    window.addEventListener('scroll', function () { if (tipId) closeTip(); }, { passive: true });
    window.addEventListener('resize', function () { if (tipId) closeTip(); });

    // tactile : appui court = infobulle ; appui long = épingle et défile jusqu'à la fiche
    var LONG = 450, SLOP = 10;
    var press = null, mute = 0;
    var cancelPress = function () { if (press) { clearTimeout(press.timer); press = null; } };
    wraps.forEach(function (w) {
      w.addEventListener('contextmenu', function (e) { e.preventDefault(); });
    });
    document.addEventListener('pointerdown', function (e) {
      if (e.pointerType === 'mouse') return;
      mute = 0; // nouvel appui : le clic précédent, s'il devait venir, est passé
      cancelPress();
      var t = photoTarget(e);
      if (!t || t.classList.contains('is-off')) return;
      var me = { t: t, id: t.dataset.route, x: e.clientX, y: e.clientY, pid: e.pointerId, long: false };
      me.timer = setTimeout(function () {
        me.long = true;
        if (navigator.vibrate) navigator.vibrate(10);
        goList(me.id);
      }, LONG);
      press = me;
    });
    document.addEventListener('pointermove', function (e) {
      if (!press || e.pointerId !== press.pid) return;
      if (Math.abs(e.clientX - press.x) > SLOP || Math.abs(e.clientY - press.y) > SLOP) cancelPress();
    });
    document.addEventListener('pointercancel', function (e) { if (e.pointerType !== 'mouse') cancelPress(); });
    document.addEventListener('pointerup', function (e) {
      if (e.pointerType === 'mouse') return;
      var p = press;
      cancelPress();
      if (p) {
        mute = Date.now() + 500; // le clic qui suit (pastille = ancre, ou page déjà défilée) ne doit rien faire
        if (p.long) return;
        show(p.id);
        openTip(p.t, e.clientX, e.clientY, true, false);
        return;
      }
      if (tipId && tipTouch && !e.target.closest('.route-tip')) closeTip(); // dans l'infobulle : fermée au clic, voir plus bas
    });
    tip.addEventListener('click', function (e) {
      var a = e.target.closest && e.target.closest('.route-tip-go');
      e.preventDefault();
      if (a) goList(tipId); else closeTip(); // tap sur l'infobulle hors lien : fermeture
    });
    document.addEventListener('click', function (e) {
      if (Date.now() < mute) { e.preventDefault(); e.stopImmediatePropagation(); }
    }, true);

    // clic / tap : épingle la voie (un second tap la libère)
    document.addEventListener('click', function (e) {
      var t = target(e);
      if (!t) {
        if (pinned && !e.target.closest('.chips') && !e.target.closest('.route-tip')) { pinned = null; clear(); }
        return;
      }
      var id = t.dataset.route;
      if (t.tagName === 'A') { pinned = id; show(id); return; } // l'ancre défile jusqu'à la voie
      if (t.classList.contains('route') && $('.photo-wrap [data-route="' + id + '"]')) {
        pin(id);
        if (pinned) revealPhoto(id);
      }
    });
    // lien direct #voie-12
    var fromHash = function () {
      var id = decodeURIComponent(location.hash.slice(1));
      if (/^voie-/.test(id) && document.getElementById(id)) { pinned = id; show(id); }
    };
    window.addEventListener('hashchange', fromHash);
    fromHash();

    /* filtre par bande de cotation */
    var chips = $$('.chip');
    var active = {};
    var apply = function () {
      var any = Object.keys(active).length > 0;
      routes.forEach(function (r) { r.classList.toggle('is-off', any && !active[r.dataset.band]); });
      wraps.forEach(function (w) {
        w.classList.toggle('is-filtering', any);
        $$('.line, .relay, .badge, .grade-tag, .name-tag', w).forEach(function (e) { e.classList.toggle('is-off', any && !active[e.dataset.band]); });
      });
      if (pinned && any) {
        var p = document.getElementById(pinned);
        if (p && p.classList.contains('is-off')) { pinned = null; clear(); }
      }
    };
    chips.forEach(function (c) {
      // pas de puce pour une bande absente du secteur
      if (!routes.some(function (r) { return r.dataset.band === c.dataset.band; })) { c.remove(); return; }
      c.addEventListener('click', function () {
        var b = c.dataset.band, on = c.getAttribute('aria-pressed') !== 'true';
        c.setAttribute('aria-pressed', on);
        if (on) active[b] = true; else delete active[b];
        apply();
      });
    });
  }

  /* ---------- index des voies : recherche instantanée et tri ---------- */
  var list = $('[data-list]');
  if (list) {
    var rows = $$('.row', list);
    var q = $('[data-search]');
    var sel = $('[data-sort]');
    var count = $('[data-count]');
    var empty = $('[data-empty]');
    var unit = count.textContent.replace(/^\d+\s*/, '');
    rows.forEach(function (r) {
      r.dataset.key = norm([r.dataset.name, r.dataset.num, r.dataset.sector, r.dataset.grade, r.dataset.opener].join(' '));
    });
    var update = function () {
      var terms = norm(q.value).split(/\s+/).filter(Boolean), n = 0;
      rows.forEach(function (r) {
        var ok = terms.every(function (t) { return r.dataset.key.indexOf(t) >= 0; });
        r.classList.toggle('is-off', !ok);
        if (ok) n++;
      });
      count.textContent = n + ' ' + unit;
      empty.hidden = n > 0;
    };
    var cmp = {
      name: function (a, b) { return norm(a.dataset.name).localeCompare(norm(b.dataset.name)); },
      grade: function (a, b) { return (+b.dataset.rank) - (+a.dataset.rank) || cmp.name(a, b); },
      sector: function (a, b) { return a.dataset.sector.localeCompare(b.dataset.sector) || (parseFloat(a.dataset.num) - parseFloat(b.dataset.num)); }
    };
    q.addEventListener('input', update);
    // pas de script en ligne (CSP) : on neutralise ici l'envoi du formulaire de recherche
    if (q.form) q.form.addEventListener('submit', function (e) { e.preventDefault(); });
    if (sel) sel.addEventListener('change', function () {
      rows.slice().sort(cmp[sel.value]).forEach(function (r) { list.appendChild(r); });
    });
    var params = new URLSearchParams(location.search);
    if (params.get('q')) { q.value = params.get('q'); update(); }
  }
})();
