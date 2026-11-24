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

    // survol / focus (souris et clavier) : mise en évidence temporaire
    document.addEventListener('pointerover', function (e) {
      if (e.pointerType !== 'mouse') return;
      var t = target(e);
      if (t && !t.classList.contains('is-off')) show(t.dataset.route);
    });
    document.addEventListener('pointerout', function (e) {
      if (e.pointerType !== 'mouse') return;
      if (target(e)) show(pinned);
    });
    document.addEventListener('focusin', function (e) {
      var t = target(e);
      if (t) show(t.dataset.route);
    });
    document.addEventListener('focusout', function () { show(pinned); });

    // clic / tap : épingle la voie (un second tap la libère)
    document.addEventListener('click', function (e) {
      var t = target(e);
      if (!t) {
        if (pinned && !e.target.closest('.chips')) { pinned = null; clear(); }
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
