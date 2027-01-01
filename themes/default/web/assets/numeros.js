/* numeros.js — photos de la page d'un secteur : les numéros des voies en une rangée sous la falaise, chacun relié au pied de sa
   voie ; ceux des voies qui partent ensemble sur leur propre branche ; sous une vue d'ensemble, le nom des sous-secteurs. Chaque
   numéro n'est écrit qu'une fois. Sans ce script, à l'impression et dans la vue agrandie : les pastilles de la photo. */
(function () {
  'use strict';
  /** @type {(s: string, r?: any) => any} */
  var $ = function (s, r) { return (r || document).querySelector(s); };
  var $$ = function (s, r) { return Array.prototype.slice.call((r || document).querySelectorAll(s)); };
  var NS = 'http://www.w3.org/2000/svg';
  var gap = function (q, way) { return way.reduce(function (m, o) { return Math.min(m, Math.hypot(o.x - q.x, o.y - q.y)); }, 1e9); };

  // Voies qui partent du même pied, ou d'une autre voie : où écrire leur numéro, sur leur propre branche ; { id : point }.
  // o.ids ; o.ways : points de chaque tracé ; o.feet : pieds ; o.relays : [{ id, x, y }] ; o.busy : places déjà prises, { x, y, w } ;
  // o.apart(id) : place d'un numéro ; o.unit : échelle des distances (1 sur une image large de 1080). Sert aussi à partage.js.
  function branches(o) {
    var u = o.unit, ways = o.ways, out = {}, put = (o.busy || []).slice(), ROOM = 34 * u;
    var tied = function (a, b) { return Math.min(gap(o.feet[a], ways[b]), gap(o.feet[b], ways[a])) < 12 * u; };
    var clear = function (id, q) { // place libre autour de q, sur la voie id ; 0 : sur un autre numéro
      return put.some(function (n) { return Math.hypot(n.x - q.x, n.y - q.y) < (n.w + o.apart(id)) / 2; }) ? 0 : Math.min(ROOM, o.ids.reduce(function (m, n) { return n === id ? m : Math.min(m, gap(q, ways[n])); }, 1e9));
    };
    // au-dessus de q, la voie touche-t-elle encore une autre de sa famille, avant de s'en écarter ? Son numéro tromperait :
    // on ne saurait pas laquelle des deux il suit après ce point (deux voies peuvent en revanche finir au même relais)
    var crossed = function (id, q, f) {
      var above = ways[id].filter(function (n) { return n.y < q.y; }).sort(function (a, b) { return a.y - b.y; });
      return f.some(function (other) {
        if (other === id) return false;
        var apartOnce = false;
        return above.some(function (n) { var d = gap(n, ways[other]); if (d > 12 * u) apartOnce = true; return apartOnce && d < 5 * u; });
      });
    };
    // familles : voies liées de proche en proche
    var families = [];
    o.ids.forEach(function (id) {
      var near = families.filter(function (f) { return f.some(function (n) { return tied(id, n); }); });
      families = families.filter(function (f) { return near.indexOf(f) < 0; }).concat([near.reduce(function (a, f) { return a.concat(f); }, [id])]);
    });
    families.forEach(function (f) {
      if (f.length < 2) return;
      // tous à la même hauteur, la plus basse où les voies sont bien écartées : d'une hauteur à l'autre, deux voies de même
      // couleur qui se touchent ou se croisent se confondraient
      var best = null, score = 0;
      ways[f[0]].forEach(function (at) {
        var row = f.map(function (id) { return ways[id].reduce(function (m, q) { return Math.abs(q.y - at.y) < Math.abs(m.y - at.y) ? q : m; }); });
        if (row.some(function (q) { return Math.abs(q.y - at.y) > 14 * u; })) return;
        row = row.map(function (q, i) { return { x: q.x, y: at.y, w: o.apart(f[i]) }; });
        var room = row.reduce(function (m, q, i) {
          return Math.min(m, clear(f[i], q), row.reduce(function (n, r, j) { return j < i && Math.hypot(r.x - q.x, r.y - q.y) < (o.apart(f[i]) + o.apart(f[j])) / 2 - 4 * u ? 0 : n; }, ROOM));
        }, ROOM);
        if (room > score + .01 || (best && room > score - .01 && at.y > best[0].y)) { score = room; best = row; }
      });
      if (score >= 12 * u) { f.forEach(function (id, i) { out[id] = best[i]; put.push(best[i]); }); return; }
      // pas de hauteur commune : chacun à son meilleur endroit
      f.forEach(function (id) {
        var own = null, most = 0;
        ways[id].forEach(function (q) { var c = clear(id, q); if (c > 0 && crossed(id, q, f)) c = 0; if (c > most + .01 || (own && c > most - .01 && q.y > own.y)) { most = c; own = q; } });
        if (own && most >= 9 * u) { own = { x: own.x, y: own.y, w: o.apart(id) }; put.push(own); out[id] = own; } // trop serré : la rangée seule
      });
    });
    // un numéro qui cacherait le relais de sa voie se met juste au-dessus
    o.relays.forEach(function (r) {
      var q = out[r.id];
      if (!q || Math.hypot(q.x - r.x, q.y - r.y) > o.lift * .92 || r.y < o.lift * 1.7) return;
      var up = { x: r.x, y: r.y - o.lift }, free = Object.keys(out).every(function (id) { return id === r.id || gap(up, [out[id]]) >= (o.apart(id) + o.apart(r.id)) / 2; });
      if (free) out[r.id] = up;
    });
    return out;
  }
  // milieux des numéros d'une rangée, chacun sous son pied ; ceux qui se toucheraient forment un groupe centré sur leurs pieds
  function spread(list, left, right) {
    var groups = [], put = function (g) { g.x = Math.max(left, Math.min(right - g.w, g.mid - g.w / 2)); return g; };
    list.forEach(function (o) {
      var g = put({ list: [o], w: o.w, mid: o.x, x: 0 }), last;
      while ((last = groups[groups.length - 1]) && last.x + last.w > g.x) {
        groups.pop();
        var all = last.list.concat(g.list);
        g = put({ list: all, w: last.w + g.w, mid: all.reduce(function (t, q) { return t + q.x; }, 0) / all.length, x: 0 });
      }
      groups.push(g);
    });
    groups.forEach(function (g) { var x = g.x; g.list.forEach(function (o) { o.cx = x + o.w / 2; x += o.w; }); });
  }
  /** @type {any} */ (window).croquisNumeros = { branches: branches, spread: spread };

  // ----- photos de la page -----
  var SIZES = [14, 13, 12, 11, 10.5], CROWD = 40; // au-delà, une vue d'ensemble ne montre que ses sous-secteurs
  function undo(wrap) {
    wrap.classList.remove('rowed');
    $$('.num-own', wrap).forEach(function (e) { e.remove(); });
    var foot = wrap.nextElementSibling;
    if (foot && foot.classList.contains('num-foot')) foot.remove();
  }
  function lay(wrap) {
    undo(wrap);
    var W = wrap.clientWidth, H = wrap.clientHeight, svg = $('svg.overlay', wrap);
    if (!W || !H || !svg || wrap.matches('.overlay-none, .overlay-badges')) return; // cachée, ou tracés déjà peints sur la photo
    var vb = svg.viewBox.baseVal, ways = {}, feet = {}, ink = {};
    var at = function (e) { return { id: e.dataset.route, x: parseFloat(e.style.left) / 100 * W, y: parseFloat(e.style.top) / 100 * H }; };
    $$('.line[data-route]', svg).forEach(function (g) {
      var id = g.dataset.route, all = ways[id] = ways[id] || [];
      $$('path.stroke', g).forEach(function (p) {
        var n = 48, len = p.getTotalLength(), c = getComputedStyle(p).stroke;
        if (!ink[id]) ink[id] = /^rgb/.test(c) ? c : getComputedStyle(p).getPropertyValue('--c').trim() || 'var(--muted)';
        for (var i = 0; i <= n; i++) {
          var q = p.getPointAtLength(len * i / n), o = { x: q.x / vb.width * W, y: q.y / vb.height * H };
          all.push(o);
          if (!feet[id] || o.y > feet[id].y) feet[id] = o;
        }
      });
    });
    var all = $$('.badge[data-route]:not(.recall)', wrap).filter(function (b) { return feet[b.dataset.route]; }).map(function (b) {
      var id = b.dataset.route;
      return { id: id, text: b.textContent.trim(), b: b, x: feet[id].x, y: feet[id].y, side: 0, zone: 0, pack: 0, w: 0, cx: 0 };
    });
    if (!all.length) return;
    var names = $$('.zone-name', wrap), zones = $$('.zone', wrap).map(function (z, i) {
      var x = parseFloat(z.style.left) / 100 * W, r = names[i] && $('.zone-range', names[i]);
      return { name: names[i] ? names[i].firstChild.textContent.trim() : '', range: r ? r.textContent : '', href: names[i] ? names[i].getAttribute('href') : '', x0: x, x1: x + parseFloat(z.style.width) / 100 * W };
    }).sort(function (a, b) { return a.x0 - b.x0; });
    var beside = zones.every(function (z, i) { return !i || zones[i - 1].x1 - z.x0 < .3 * (z.x1 - z.x0); }); // côte à côte
    if (!beside) return;
    var apart = {};
    all.forEach(function (o) { apart[o.id] = 11 + 7 * o.text.length; });
    var own = {}, row = [], size = 0;
    if (!zones.length || all.length <= CROWD) {
      var busy = $$('.grade-tag, .pitch-tag', wrap).filter(function (e) { return getComputedStyle(e).visibility !== 'hidden'; }).map(function (e) { var q = at(e); return { x: q.x, y: q.y, w: Math.min(40, e.offsetWidth) }; });
      own = branches({ ids: all.map(function (o) { return o.id; }), ways: ways, feet: feet, relays: $$('.relay[data-route]', wrap).map(at), busy: busy,
        apart: function (id) { return apart[id]; }, unit: .42, lift: 13 });
      // départ en pleine paroi, une autre voie partant plus bas à côté : le numéro reste sous son pied
      var taken = busy.concat(Object.keys(own).map(function (id) { return { x: own[id].x, y: own[id].y, w: apart[id] }; }));
      all.forEach(function (o) {
        if (own[o.id] || !all.some(function (n) { return Math.abs(n.x - o.x) < W * .14 && n.y - o.y > H * .12; })) return;
        var q = { x: o.x, y: o.y + 9 };
        if (taken.some(function (n) { return Math.hypot(n.x - q.x, n.y - q.y) < (n.w + apart[o.id]) / 2; })) return;
        own[o.id] = q; taken.push({ x: q.x, y: q.y, w: apart[o.id] });
      });
      row = all.filter(function (o) { return !own[o.id]; });
      SIZES.forEach(function (s) {
        if (size) return;
        var t = 0;
        row.forEach(function (o) { o.w = o.text.length * .58 * s + (s < 11 ? 3.5 : 5); t += o.w; });
        if (t <= W) size = s;
      });
      if (!size) { if (!zones.length) return; own = {}; row = []; } // une seule rangée, ou les sous-secteurs seuls, ou les pastilles
    }
    row.forEach(function (o) {
      var away = function (z) { return Math.max(z.x0 - o.x, o.x - z.x1, 0); };
      o.zone = zones.reduce(function (b, z, i) { return away(z) < away(zones[b]) ? i : b; }, 0);
      o.side = ways[o.id].reduce(function (t, q) { return t + q.x; }, 0) / ways[o.id].length;
    });
    row.sort(function (a, b) { return a.zone - b.zone || a.x - b.x; });
    row.forEach(function (o, i) { o.pack = i && o.zone === row[i - 1].zone && o.x - row[i - 1].x < 6 ? row[i - 1].pack : i; }); // même départ
    row.sort(function (a, b) { return a.pack - b.pack || a.side - b.side; });
    spread(row, 0, W);

    wrap.classList.add('rowed');
    var foot = document.createElement('div'), lines = /** @type {any} */ (document.createElementNS(NS, 'svg')), TOP = 24, spans = [];
    var high = (row.length ? TOP + size + 8 : 8) + (zones.length ? (row.length ? 32 : 46) : 0);
    foot.className = 'num-foot'; foot.style.height = high + 'px'; foot.style.width = W + 'px';
    lines.setAttribute('class', 'num-threads'); lines.setAttribute('aria-hidden', 'true');
    lines.setAttribute('viewBox', '0 ' + -H + ' ' + W + ' ' + (H + high)); lines.style.top = -H + 'px'; lines.style.height = H + high + 'px';
    foot.appendChild(lines);
    var stroke = function (d, color, from) {
      var p = /** @type {any} */ (document.createElementNS(NS, 'path'));
      p.setAttribute('d', d); p.style.stroke = color;
      if (from) { p.setAttribute('class', 'num-thread'); p.dataset.route = from.dataset.route; p.dataset.band = from.dataset.band; }
      lines.appendChild(p);
    };
    var number = function (o, cls) {
      var a = document.createElement('a'), b = o.b;
      a.className = cls + (b.classList.contains('closed') ? ' closed' : '') + (b.dataset.warn ? ' warned' : '');
      a.href = b.getAttribute('href'); a.textContent = o.text;
      a.dataset.route = o.id; a.dataset.band = b.dataset.band;
      a.setAttribute('aria-label', b.getAttribute('aria-label'));
      return a;
    };
    row.forEach(function (o) {
      var y = o.y - H, end = TOP - 3, d = Math.max(4, (end - y) * .55), s = spans[o.zone], a = number(o, 'num-row');
      spans[o.zone] = s ? [Math.min(s[0], o.cx - o.w / 2), Math.max(s[1], o.cx + o.w / 2)] : [o.cx - o.w / 2, o.cx + o.w / 2];
      stroke('M' + o.x + ' ' + y + 'C' + o.x + ' ' + (y + d) + ' ' + o.cx + ' ' + (end - d) + ' ' + o.cx + ' ' + end, ink[o.id], o.b);
      a.style.left = o.cx + 'px'; a.style.top = TOP + 'px'; a.style.fontSize = size + 'px';
      foot.appendChild(a);
    });
    all.forEach(function (o) {
      if (!own[o.id]) return;
      var a = number(o, 'num-own');
      a.style.left = own[o.id].x / W * 100 + '%'; a.style.top = own[o.id].y / H * 100 + '%';
      wrap.appendChild(a);
    });
    zones.forEach(function (z, i) {
      var s = row.length ? spans[i] : [z.x0, z.x1];
      if (!s) return;
      var x0 = s[0] + 3, x1 = s[1] - 3, y = row.length ? TOP + size + 7 : 8, a = document.createElement('a'), b = document.createElement('b');
      stroke('M' + x0 + ' ' + y + 'v4H' + x1 + 'v-4', 'var(--muted)', null);
      a.className = 'num-zone'; a.href = z.href; b.textContent = z.name; a.appendChild(b);
      b.style.fontSize = Math.max(10.5, Math.min(17, (x1 - x0) / (z.name.length * .52 || 1))) + 'px';
      if (!row.length && z.range) { var r = document.createElement('span'); r.textContent = z.range; a.appendChild(r); }
      a.style.left = (x0 + x1) / 2 + 'px'; a.style.top = y + 7 + 'px';
      foot.appendChild(a);
    });
    wrap.parentNode.insertBefore(foot, wrap.nextSibling);
  }

  var wraps = $$('figure.photo .photo-wrap');
  if (!wraps.length || !window.ResizeObserver || !SVGPathElement.prototype.getTotalLength) return;
  // largeur changée, ou vue montrée (photo / dessin 1955) : on recommence
  var seen = new Map(), watch = new ResizeObserver(function (list) {
    list.forEach(function (e) {
      var w = e.target.clientWidth;
      if (seen.get(e.target) === w) return;
      seen.set(e.target, w);
      lay(e.target);
    });
  });
  var start = function () { wraps.forEach(function (w) { watch.observe(w); }); };
  if (document.fonts && document.fonts.ready) document.fonts.ready.then(start); else start();
})();
