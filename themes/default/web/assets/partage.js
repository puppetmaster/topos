/* partage.js — image à partager d'une voie ou d'une photo de secteur : la photo, les tracés et la fiche de la voie
   comme dans la liste, dessinés par le navigateur (rien n'est envoyé). Tout vient de la page : tracés, fiches, couleurs, polices. */
(function () {
  'use strict';
  /** @type {(s: string, r?: any) => any} */
  var $ = function (s, r) { return (r || document).querySelector(s); };
  var $$ = function (s, r) { return Array.prototype.slice.call((r || document).querySelectorAll(s)); };
  var conf = $('[data-share-image]');
  if (!conf || !window.HTMLCanvasElement || !HTMLCanvasElement.prototype.toBlob || !window.HTMLDialogElement) return;

  var W = 1080, H = 1350, TALL = 1920, PAD = 48, MELT = 200;
  var LISTED = 90; // au-delà, la liste des voies serait illisible : la photo seule
  var L = conf.dataset;
  var css = function (el, name) { return getComputedStyle(el).getPropertyValue(name).trim(); };
  var text = function (el) { return el ? el.textContent.replace(/\s+/g, ' ').trim() : ''; };

  // ----- ce que la page sait -----
  var inkOf = function (el) { return css(el, '--c') || '#111'; };
  // cotation d'une voie : ses deux moitiés quand elle hésite entre deux niveaux (« 6c+/7a »)
  function gradeOf(li) {
    var g = $('.grade', li), hi = g && $('span', g);
    if (!g) return null;
    var all = text(g), end = text(hi), c = inkOf(g), t = css(g, '--t') || '#fff', color = getComputedStyle(g).color;
    return { text: all, lo: all.slice(0, all.length - end.length), hi: end, c: c, t: t, c2: hi ? css(g, '--c2') : '', t2: hi ? css(g, '--t2') || t : t,
      ink: color, ink2: hi ? getComputedStyle(hi).color : color };
  }
  function routeOf(li) {
    return { id: li.dataset.route, num: text($('.route-num', li)), name: text($('.route-name', li)), grade: gradeOf(li), c: inkOf(li), c2: css(li, '--c2'), t: css(li, '--t') || '#fff',
      desc: text($('.route-desc', li)), meta: text($('.route-meta', li)), opener: text($('.route-opener', li)), warn: text($('.route-warn', li)), closed: text($('.closed-tag', li)) };
  }
  var routeLi = function (id) { return $$('.route').filter(function (li) { return li.dataset.route === id; })[0]; };
  // interdictions et avertissements du secteur, tels qu'affichés en tête de page
  var banner = $$('.sector > main .warning li, main > .warning li').map(text);

  // photo affichée (ou dessin 1955, si c'est la vue choisie) : tracés, pieds des voies, pastilles et relais, en fraction de l'image
  function readPhoto(wrap) {
    var svg = $('svg.overlay', wrap), vb = svg.viewBox.baseVal, pos = function (el) {
      return { id: el.dataset.route, x: parseFloat(el.style.left) / 100, y: parseFloat(el.style.top) / 100, c: inkOf(el), text: text(el) };
    };
    var lines = [], feet = {}, ways = {};
    $$('.line[data-route]', svg).forEach(function (g) {
      $$('path.stroke', g).forEach(function (p) {
        var b = p.getBBox(), id = g.dataset.route;
        // pied : le bout le plus bas du tracé
        [0, p.getTotalLength()].forEach(function (at) {
          var q = p.getPointAtLength(at), y = q.y / vb.height;
          if (!feet[id] || y > feet[id].y) feet[id] = { x: q.x / vb.width, y: y };
        });
        // points du tracé, régulièrement espacés : où il s'écarte des autres (branches)
        for (var i = 0, n = 48, all = ways[id] = ways[id] || []; i <= n; i++) {
          var w = p.getPointAtLength(p.getTotalLength() * i / n);
          all.push({ x: w.x / vb.width, y: w.y / vb.height });
        }
        lines.push({ id: id, d: p.getAttribute('d'), c: inkOf(p), halo: css(g, '--h') || '#fff',
          dash: getComputedStyle(p).strokeDasharray !== 'none',
          box: [b.x / vb.width, b.y / vb.height, (b.x + b.width) / vb.width, (b.y + b.height) / vb.height] });
      });
    });
    var fig = wrap.closest('figure'), names = $$('.zone-name', wrap);
    // vue d'ensemble : la place de chaque sous-secteur, de gauche à droite
    var zones = $$('.zone', wrap).map(function (z, i) {
      var x = parseFloat(z.style.left) / 100;
      return { name: names[i] ? text(names[i].firstChild) : '', part: names[i] ? names[i].getAttribute('href').slice(1) : '', x0: x, x1: x + parseFloat(z.style.width) / 100 };
    }).sort(function (a, b) { return a.x0 - b.x0; });
    return { zones: zones, span: null, img: $('img', wrap), vbw: vb.width, vbh: vb.height, lines: lines, feet: feet, ways: ways, badges: $$('.badge[data-route]:not(.recall)', wrap).map(pos),
      relays: $$('.relay[data-route]', wrap).map(pos), credit: fig ? fig.dataset.credit || '' : '' };
  }
  var visible = function (wrap) { return !wrap.hidden && wrap.offsetWidth > 0; };
  // photo d'une voie (li : sa fiche) : celle de son sous-secteur, plus proche, avant la vue d'ensemble
  function wrapOf(li) {
    var all = $$('.photo-wrap').filter(function (w) {
      return visible(w) && $$('.line[data-route]', w).some(function (g) { return g.dataset.route === li.dataset.route; });
    }), part = li.closest('.part');
    return all.filter(function (w) { return part && part.contains(w); })[0] || all.filter(function (w) { return !w.closest('.sector-overview'); })[0] || all[0];
  }

  // la plus petite image du jeu assez grande pour la carte (sinon la plus grande)
  function sourceOf(img, need) {
    var best = null;
    (img.getAttribute('srcset') || '').split(',').forEach(function (part) {
      var m = part.trim().match(/^(\S+)\s+(\d+)w$/);
      if (!m) return;
      var c = { url: m[1], w: +m[2] };
      if (!best || (best.w < need ? c.w > best.w : c.w >= need && c.w < best.w)) best = c;
    });
    return best ? best.url : img.getAttribute('src');
  }
  function load(src) {
    return new Promise(function (ok, no) {
      var im = new Image();
      im.onload = function () { ok(im); };
      im.onerror = function () { no(new Error('image')); };
      im.src = src;
    });
  }

  // cadre (pixels de l'image) qui montre box, au rapport ar ; il ne sort de l'image que si box n'y tient pas autrement
  function frame(box, iw, ih, ar, margin, least) {
    var x0 = box[0] * iw, y0 = box[1] * ih, x1 = box[2] * iw, y1 = box[3] * ih;
    var h = Math.max((y1 - y0) * (1 + 2 * margin), (x1 - x0) * (1 + 2 * margin) / ar, least * ih);
    h = Math.min(h, Math.max(Math.min(ih, iw / ar), (y1 - y0) * 1.06, (x1 - x0) * 1.06 / ar));
    var w = h * ar, cx = (x0 + x1) / 2, cy = (y0 + y1) / 2;
    var fit = function (c, size, max) { return size >= max ? (max - size) / 2 : Math.max(0, Math.min(max - size, c - size / 2)); };
    return { x: fit(cx, w, iw), y: fit(cy, h, ih), w: w, h: h };
  }
  var union = function (list) {
    return list.reduce(function (a, b) { return [Math.min(a[0], b[0]), Math.min(a[1], b[1]), Math.max(a[2], b[2]), Math.max(a[3], b[3])]; }, [1, 1, 0, 0]);
  };

  // ----- dessin -----
  var fonts = { title: 'sans-serif', body: 'sans-serif' };
  function font(ctx, kind, size, weight) { ctx.font = (weight || (kind === 'title' ? 700 : 400)) + ' ' + size + 'px ' + fonts[kind]; }
  // lignes d'un texte, coupées aux mots ; la dernière finit par « … » s'il en manque
  function wrapText(ctx, s, width, max) {
    var out = [], cur = '';
    s.split(' ').forEach(function (w) {
      var next = cur ? cur + ' ' + w : w;
      if (cur && ctx.measureText(next).width > width) { out.push(cur); cur = w; } else cur = next;
    });
    if (cur) out.push(cur);
    if (out.length > max) { out = out.slice(0, max); out[max - 1] += '…'; }
    return out.map(function (l) { return cut(ctx, l, width); });
  }
  function cut(ctx, s, width) {
    if (ctx.measureText(s).width <= width) return s;
    s = s.replace(/…$/, '');
    while (s && ctx.measureText(s + '…').width > width) s = s.slice(0, -1);
    return s.trim() + '…';
  }
  function framed(im, p, only, h) {
    var mine = p.lines.filter(function (l) { return !only || l.id === only; });
    var b = union(mine.map(function (l) { return l.box; }));
    if (p.span) { // bande d'une vue d'ensemble : toute sa largeur
      var bw = (p.span[1] - p.span[0]) * im.naturalWidth, bh = bw * h / W, room = im.naturalHeight - bh;
      return { x: p.span[0] * im.naturalWidth, y: room <= 0 ? room / 2 : Math.max(0, Math.min(room, (b[1] + b[3]) / 2 * im.naturalHeight - bh / 2)), w: bw, h: bh };
    }
    b[3] = Math.min(1, b[3] + (b[3] - b[1]) * (only ? .22 : .16)); // de la place au pied, pour le sentier et le fondu
    return frame(b, im.naturalWidth, im.naturalHeight, W / h, only ? .08 : .07, only ? .4 : .3);
  }
  // hauteur (pixels de la carte) que la photo remplit vraiment dans un cadre haut de h
  function wide(im, p, only, h) {
    var f = framed(im, p, only, h);
    return Math.floor(Math.min(f.h, im.naturalHeight) * W / f.w);
  }
  // vue d'ensemble : ses sous-secteurs côte à côte, sur une bande, ou deux quand le panorama est trop étiré pour la carte
  // (null : pas de sous-secteurs côte à côte). Chaque bande a ses voies et leur sous-secteur (zone).
  function strips(im, p) {
    var zs = p.zones, n = zs.length;
    if (!n || zs.some(function (z, i) { return i && zs[i - 1].x1 - z.x0 > .3 * Math.min(z.x1 - z.x0, zs[i - 1].x1 - zs[i - 1].x0); })) return null;
    var home = {};
    p.badges.forEach(function (b) {
      var parts = $$('.part').filter(function (s) { return $$('.route', s).some(function (li) { return li.dataset.route === b.id; }); }).map(function (s) { return s.id; });
      var away = function (z) { return Math.max(z.x0 - b.x, b.x - z.x1, 0) + (parts.indexOf(z.part) < 0 ? 2 : 0); };
      home[b.id] = zs.reduce(function (best, z, i) { return away(z) < away(zs[best]) ? i : best; }, 0);
    });
    var tall = function (x0, x1) { return im.naturalHeight * W / ((x1 - x0) * im.naturalWidth); };
    var cut = 0, at = 1, best = 620;
    if (tall(0, 1) < 250) for (var i = 1; i < n; i++) {
      var x = (zs[i - 1].x1 + zs[i].x0) / 2, high = Math.max(tall(0, x), tall(x, 1));
      if (high < best) { best = high; cut = i; at = x; }
    }
    return (cut ? [[0, cut, 0, at], [cut, n, at, 1]] : [[0, n, 0, 1]]).map(function (c) {
      var mine = function (o) { return home[o.id] >= c[0] && home[o.id] < c[1]; };
      var q = Object.assign({}, p, { span: [c[2], c[3]], lines: p.lines.filter(mine), badges: p.badges.filter(mine), relays: p.relays.filter(mine), home: home });
      var b = union(q.lines.map(function (l) { return l.box; })), full = tall(c[2], c[3]);
      return { p: q, h: Math.round(Math.min(full, Math.max(560, (b[3] - b[1]) * full * 1.2))) };
    }).filter(function (o) { return o.p.badges.length; });
  }
  // sous-secteurs, sous la rangée de numéros : une accolade sous les leurs (spans), puis leur nom
  function zoneNames(ctx, p, spans, y, fg, muted) {
    var keys = Object.keys(spans).map(Number).sort(function (a, b) { return a - b; });
    ctx.save(); ctx.textAlign = 'center'; ctx.lineWidth = 3; ctx.lineCap = ctx.lineJoin = 'round';
    keys.forEach(function (k, i) {
      var s = spans[k], a = s[0] + 5, b = s[1] - 5, mid = (a + b) / 2, size = 36;
      ctx.strokeStyle = muted; ctx.globalAlpha = .6;
      ctx.beginPath(); ctx.moveTo(a, y); ctx.lineTo(a, y + 8); ctx.lineTo(b, y + 8); ctx.lineTo(b, y); ctx.stroke();
      ctx.globalAlpha = 1;
      // le nom peut dépasser son accolade, jusqu'à mi-chemin des voisines
      var left = i ? (spans[keys[i - 1]][1] + s[0]) / 2 : 20, right = i < keys.length - 1 ? (s[1] + spans[keys[i + 1]][0]) / 2 : W - 20;
      var room = 2 * Math.min(mid - left, right - mid) - 12, name = p.zones[k].name;
      font(ctx, 'title', size);
      while (size > 22 && ctx.measureText(name).width > room) font(ctx, 'title', --size);
      ctx.fillStyle = fg; ctx.fillText(cut(ctx, name, room), mid, y + 48);
    });
    ctx.restore();
  }
  var fineness = function (p) { return Math.max(3.4, Math.min(5.5, 22 / Math.sqrt(p.badges.length || 1))); };
  // voies qui partent du même pied, ou d'une autre voie : leur numéro s'écrit sur leur propre branche, à l'endroit le plus
  // bas où elle est bien à l'écart des autres tracés ; renvoie { id : ce point }
  function branches(p, to) {
    var ids = p.badges.map(function (b) { return b.id; }).filter(function (id, i, all) { return p.ways[id] && all.indexOf(id) === i; });
    var ways = {}, out = {}, put = [], apart = {};
    p.badges.forEach(function (b) { apart[b.id] = 24 + 6 * b.text.length; });
    ids.forEach(function (id) { ways[id] = p.ways[id].map(to); });
    var gap = function (q, way) { return way.reduce(function (m, o) { return Math.min(m, Math.hypot(o.x - q.x, o.y - q.y)); }, 1e9); };
    var tied = function (a, b) { return Math.min(gap(to(p.feet[a]), ways[b]), gap(to(p.feet[b]), ways[a])) < 12; };
    var clear = function (id, q) { // place libre autour de q, sur la voie id ; 0 : sur un autre numéro
      return gap(q, put) < apart[id] ? 0 : Math.min(34, ids.reduce(function (m, o) { return o === id ? m : Math.min(m, gap(q, ways[o])); }, 1e9));
    };
    // familles : voies liées de proche en proche
    var families = [];
    ids.forEach(function (id) {
      var near = families.filter(function (f) { return f.some(function (o) { return tied(id, o); }); });
      families = families.filter(function (f) { return near.indexOf(f) < 0; }).concat([near.reduce(function (a, f) { return a.concat(f); }, [id])]);
    });
    families.forEach(function (f) {
      if (f.length < 2) return;
      // tous à la même hauteur, la plus basse où les voies sont bien écartées : d'une hauteur à l'autre, deux voies de même
      // couleur qui se touchent ou se croisent se confondraient
      var best = null, score = 0;
      ways[f[0]].forEach(function (at) {
        var row = f.map(function (id) { return ways[id].reduce(function (m, q) { return Math.abs(q.y - at.y) < Math.abs(m.y - at.y) ? q : m; }); });
        if (row.some(function (q) { return Math.abs(q.y - at.y) > 14; })) return;
        row = row.map(function (q) { return { x: q.x, y: at.y }; });
        var room = row.reduce(function (m, q, i) {
          return Math.min(m, clear(f[i], q), row.reduce(function (n, o, j) { return j < i && Math.hypot(o.x - q.x, o.y - q.y) < (apart[f[i]] + apart[f[j]]) / 2 - 4 ? 0 : n; }, 34));
        }, 34);
        if (room > score + .01 || (best && room > score - .01 && at.y > best[0].y)) { score = room; best = row; }
      });
      if (score >= 12) { f.forEach(function (id, i) { out[id] = best[i]; put.push(best[i]); }); return; }
      // pas de hauteur commune : chacun à son meilleur endroit
      f.forEach(function (id) {
        var own = null, most = 0;
        ways[id].forEach(function (q) { var c = clear(id, q); if (c > most + .01 || (own && c > most - .01 && q.y > own.y)) { most = c; own = q; } });
        if (most >= 9) { put.push(own); out[id] = own; } // trop serré (vue d'ensemble) : la rangée seule
      });
    });
    // un numéro qui cacherait le relais de sa voie se met juste au-dessus
    p.relays.forEach(function (b) {
      var q = out[b.id], at = to(b);
      if (q && Math.hypot(q.x - at.x, q.y - at.y) < 24 && at.y > 46) out[b.id] = { x: at.x, y: at.y - 26 };
    });
    return out;
  }
  // toutes les voies : leurs numéros en rangée sous la falaise, chacun relié au pied de sa voie par un fil de sa couleur ;
  // une voie qui part en pleine paroi garde le sien à côté d'elle. to(point) : sa place sur la carte ; y : milieu de la rangée
  function numbers(ctx, p, to, y, fg) {
    var size = 27, gap = 13, edge = 26, fine = fineness(p), full = p.span && Object.keys(p.home).length > 40, own = full ? {} : branches(p, to); // full : vue d'ensemble chargée, la rangée seule
    var side = function (o) { return own[o.b.id] ? own[o.b.id].x : o.x; };
    var all = p.badges.map(function (b, i) { var q = to(b); return { b: b, x: q.x, y: q.y, w: 0, rank: i, pack: 0, zone: p.span ? p.home[b.id] : 0 }; }), spans = {};
    var low = function (o) { return full || all.every(function (n) { return Math.abs(n.x - o.x) > W * .14 || n.y - o.y < H * .07; }); };
    var row = all.filter(low).sort(function (a, b) { return a.zone - b.zone || a.x - b.x; }), up = all.filter(function (o) { return row.indexOf(o) < 0; });
    // en pleine paroi, un numéro qui en toucherait un autre descend dans la rangée
    var taken = Object.keys(own).map(function (id) { return own[id]; });
    up = up.filter(function (o) {
      if (own[o.b.id]) return true;
      if (taken.some(function (q) { return Math.abs(q.x - o.x) < 34 && Math.abs(q.y - o.y) < 24; })) { row.push(o); return false; }
      taken.push(o);
      return true;
    });
    row.sort(function (a, b) { return a.zone - b.zone || a.x - b.x; });
    // départs presque au même endroit : l'ordre de leurs branches, de gauche à droite
    row.forEach(function (o, i) { o.pack = i && o.zone === row[i - 1].zone && o.x - row[i - 1].x < 16 ? row[i - 1].pack : i; });
    row.sort(function (a, b) { return a.pack - b.pack || side(a) - side(b) || a.rank - b.rank; });
    var total = function () {
      font(ctx, 'body', size, 700);
      return row.reduce(function (t, o) { o.w = ctx.measureText(o.b.text).width + gap; return t + o.w; }, 0);
    };
    while (total() > W - 2 * edge && size > 11) { size--; gap = Math.max(7, gap - 1); }
    // chacun sous son pied ; ceux qui se touchent forment un groupe, centré sur leurs pieds
    var groups = [];
    row.forEach(function (o) {
      var g = { list: [o], w: o.w, mid: o.x, x: 0 }, last;
      var place = function (k) { k.x = Math.max(edge, Math.min(W - edge - k.w, k.mid - k.w / 2)); };
      place(g);
      while ((last = groups[groups.length - 1]) && last.x + last.w > g.x) {
        groups.pop();
        g = { list: last.list.concat(g.list), w: last.w + g.w, mid: 0, x: 0 };
        g.mid = g.list.reduce(function (t, q) { return t + q.x; }, 0) / g.list.length;
        place(g);
      }
      groups.push(g);
    });
    ctx.save();
    ctx.textAlign = 'center'; ctx.textBaseline = 'middle'; ctx.lineJoin = ctx.lineCap = 'round';
    groups.forEach(function (g) {
      var x = g.x;
      g.list.forEach(function (o) {
        var cx = x + o.w / 2, f = to(p.feet[o.b.id] || o.b), end = y - size * .78, d = Math.max(10, (end - f.y) * .55);
        var had = spans[o.zone] || [x, x];
        spans[o.zone] = [Math.min(had[0], x), Math.max(had[1], x + o.w)];
        x += o.w;
        ctx.strokeStyle = o.b.c; ctx.lineWidth = Math.max(2, fine * .5);
        ctx.beginPath(); ctx.moveTo(f.x, f.y); ctx.bezierCurveTo(f.x, f.y + d, cx, end - d, cx, end); ctx.stroke();
        ctx.fillStyle = fg; ctx.fillText(o.b.text, cx, y);
      });
    });
    font(ctx, 'body', Math.min(size, 21), 700);
    all.forEach(function (o) {
      var at = own[o.b.id] || (up.indexOf(o) < 0 ? null : o);
      if (!at) return;
      var w = ctx.measureText(o.b.text).width / 2 + 6, x = Math.max(w, Math.min(W - w, at.x));
      ctx.strokeStyle = '#fff'; ctx.lineWidth = 7; ctx.strokeText(o.b.text, x, at.y);
      ctx.fillStyle = '#111'; ctx.fillText(o.b.text, x, at.y);
    });
    ctx.restore();
    return spans; // place prise par les numéros de chaque sous-secteur
  }
  // bas de la photo (h : sa hauteur) fondu dans le papier : de plus en plus flou, puis de plus en plus clair, sur `band` pixels
  function melt(ctx, h, band, paper) {
    var cv = ctx.canvas, top = ctx.getTransform().f + h - band, soft = document.createElement('canvas'), small = document.createElement('canvas');
    var s = soft.getContext('2d'), t = small.getContext('2d');
    soft.width = W; soft.height = band;
    // flou par réduction puis agrandissement : le filtre « blur » du canevas manque à certains navigateurs
    small.width = Math.round(W / 18); small.height = Math.round(band / 18);
    t.imageSmoothingQuality = 'high'; t.drawImage(cv, 0, top, W, band, 0, 0, small.width, small.height);
    s.imageSmoothingQuality = 'high'; s.drawImage(small, 0, 0, W, band);
    var veil = s.createLinearGradient(0, 0, 0, band);
    veil.addColorStop(0, 'rgba(0,0,0,0)'); veil.addColorStop(.7, '#000');
    s.globalCompositeOperation = 'destination-in'; s.fillStyle = veil; s.fillRect(0, 0, W, band);
    ctx.drawImage(soft, 0, h - band);
    // papier : un voile opaque en bas, percé en dégradé vers le haut
    s.globalCompositeOperation = 'source-over'; s.clearRect(0, 0, W, band); s.fillStyle = paper; s.fillRect(0, 0, W, band);
    veil = s.createLinearGradient(0, 0, 0, band);
    [0, .02, .1, .26, .5, .74, .9, .98, 1].forEach(function (a, i) { veil.addColorStop(.3 + i * .085, 'rgba(0,0,0,' + a + ')'); });
    s.globalCompositeOperation = 'destination-in'; s.fillStyle = veil; s.fillRect(0, 0, W, band);
    ctx.drawImage(soft, 0, h - band);
  }
  function drawPhoto(ctx, im, p, only, h, paper) {
    var mine = p.lines.filter(function (l) { return !only || l.id === only; }), f = framed(im, p, only, h);
    var k = W / f.w, X = function (v) { return (v * im.naturalWidth - f.x) * k; }, Y = function (v) { return (v * im.naturalHeight - f.y) * k; };
    ctx.save();
    ctx.beginPath(); ctx.rect(0, 0, W, h); ctx.clip();
    ctx.imageSmoothingQuality = 'high';
    ctx.drawImage(im, X(0), Y(0), im.naturalWidth * k, im.naturalHeight * k);
    var sx = im.naturalWidth * k / p.vbw, sy = im.naturalHeight * k / p.vbh;
    var trace = function (l, width) {
      var path = new Path2D();
      path.addPath(new Path2D(l.d), new DOMMatrix([sx, 0, 0, sy, X(0), Y(0)]));
      ctx.lineCap = l.dash ? 'butt' : 'round'; ctx.lineJoin = 'round';
      ctx.setLineDash(l.dash ? [width * 3, width * 2.4] : []);
      ctx.strokeStyle = l.halo; ctx.lineWidth = width * 1.9; ctx.stroke(path);
      ctx.strokeStyle = l.c; ctx.lineWidth = width; ctx.stroke(path);
    };
    if (only) {
      ctx.globalAlpha = .6;
      p.lines.forEach(function (l) { if (l.id !== only) trace(l, 3.5); });
      ctx.globalAlpha = 1;
    }
    ctx.setLineDash([]);
    melt(ctx, h, only ? MELT : Math.round(Math.min(MELT * .6, h * .4)), paper);
    var fine = only ? 9 : fineness(p); // tracés plus fins quand ils sont nombreux
    mine.forEach(function (l) { trace(l, fine); });
    ctx.setLineDash([]);
    p.relays.forEach(function (r) {
      if (only && r.id !== only) return;
      ctx.beginPath(); ctx.arc(X(r.x), Y(r.y), fine * 1.5, 0, 7);
      var li = mine.filter(function (l) { return l.id === r.id; })[0];
      ctx.fillStyle = '#fff'; ctx.fill(); ctx.lineWidth = fine * .75; ctx.strokeStyle = li ? li.c : '#111'; ctx.stroke();
    });
    ctx.restore();
  }

  // adresse du topo, sans protocole : celle du site ouvert ; depuis un aperçu sur l'ordinateur, celle que le topo déclare
  function address() {
    var own = $('meta[property="og:url"]'), sheet = $('link[rel="stylesheet"][href$="assets/style.css"]');
    var up = sheet ? '../'.repeat((sheet.getAttribute('href').match(/\.\.\//g) || []).length) : '';
    var good = [location.href, own ? own.getAttribute('content') : ''].map(function (a) {
      try { return new URL(up || './', a); } catch (e) { return null; }
    }).filter(function (u) { return u && /^https?:$/.test(u.protocol) && !/^(localhost|127\.|\[)/.test(u.hostname); })[0];
    return good ? (good.host + good.pathname).replace(/\/$/, '') : '';
  }

  // ----- la fiche, comme dans la liste des voies : marque, nom, points, cotation (le style vient de la page) -----
  var plain = function (c) { return !c || c === 'transparent' || /^rgba\(.*,\s*0\)$|\/\s*0\)$/.test(c); };
  // couleur d'une variable du thème, résolue (color-mix compris)
  function ink(name) {
    var el = /** @type {any} */ (document.createElement('i'));
    el.style.color = 'var(' + name + ')'; document.body.appendChild(el);
    var c = getComputedStyle(el).color;
    el.remove();
    return c;
  }
  var face = function (el) { var s = getComputedStyle(el); return { style: s.fontStyle, weight: s.fontWeight, family: s.fontFamily }; };
  var set = function (ctx, f, size) { ctx.font = f.style + ' ' + f.weight + ' ' + size + 'px ' + f.family; };
  // fiche toujours sur papier clair, même sur un appareil en mode sombre : le temps de lire la page, ses variables reprennent
  // leur valeur claire (celles des règles :root hors @media) ; rien ne s'affiche entre-temps
  function inLight(read) {
    var root = document.documentElement.style, before = root.cssText;
    Array.prototype.forEach.call(document.styleSheets, function (sheet) {
      var rules;
      try { rules = sheet.cssRules; } catch (e) { return; } // feuille illisible (page ouverte depuis le disque) : couleurs affichées
      Array.prototype.forEach.call(rules, function (r) {
        if (r.selectorText !== ':root') return;
        Array.prototype.forEach.call(r.style, function (n) { if (n.indexOf('--') === 0) root.setProperty(n, r.style.getPropertyValue(n)); });
      });
    });
    try { return read(); } finally { root.cssText = before; }
  }
  // façon de la liste, lue sur une de ses voies
  function looks(li) {
    var num = getComputedStyle($('.route-num', li)), grade = $('.grade', li), g = grade && getComputedStyle(grade);
    var cut = (num.clipPath.match(/polygon\((.*)\)/) || ['', ''])[1].split(',').map(function (p) { return p.trim().split(/\s+/).map(parseFloat); });
    return { name: face($('.route-name', li)), num: face($('.route-num', li)), grade: face(grade || li), cut: cut.length > 2 ? cut : null,
      boxed: !!g && !(plain(g.backgroundColor) && g.backgroundImage === 'none'),
      // coins : en fraction du corps
      round: g ? (parseFloat(g.borderTopLeftRadius) || 0) / parseFloat(g.fontSize) : 0,
      painted: !(plain(num.backgroundColor) && num.backgroundImage === 'none'),
      layout: document.body.dataset.layout };
  }
  function box(ctx, x, y, w, h, radii) { ctx.beginPath(); if (ctx.roundRect) ctx.roundRect(x, y, w, h, radii); else ctx.rect(x, y, w, h); }
  function halves(ctx, c, c2, x, w) {
    if (!c2) return c;
    var g = ctx.createLinearGradient(x, 0, x + w, 0);
    g.addColorStop(.3, c); g.addColorStop(.7, c2);
    return g;
  }
  // écrit s au milieu de (cx, cy), d'après l'encre des lettres : une police manuscrite n'est centrée ni en largeur ni en
  // hauteur dans sa propre case
  function middle(ctx, s, cx, cy) {
    ctx.textAlign = 'left'; ctx.textBaseline = 'alphabetic';
    var m = ctx.measureText(s);
    ctx.fillText(s, cx - (m.actualBoundingBoxRight - m.actualBoundingBoxLeft) / 2, cy + (m.actualBoundingBoxAscent - m.actualBoundingBoxDescent) / 2);
  }
  // numéro : marque peinte du thème, sinon la pastille de la photo
  function mark(ctx, look, r, x, y, w, h) {
    ctx.fillStyle = halves(ctx, r.c, r.c2, x, w);
    if (!look.painted) {
      // pastille carrée, plus large pour un long numéro (« 32bis »)
      set(ctx, look.num, h * .64);
      var wide = Math.min(w, Math.max(h, ctx.measureText(r.num).width + h * .3));
      x += (w - wide) / 2; w = wide;
      box(ctx, x, y, w, h, h * .22); ctx.fill();
      ctx.fillStyle = '#fff'; box(ctx, x + h * .07, y + h * .07, w - h * .14, h - h * .14, h * .16); ctx.fill();
    } else if (look.cut) {
      ctx.beginPath();
      look.cut.forEach(function (p, i) { ctx[i ? 'lineTo' : 'moveTo'](x + p[0] * w / 100, y + p[1] * h / 100); });
      ctx.closePath(); ctx.fill();
    } else ctx.fillRect(x, y, w, h);
    var size = h * .64;
    set(ctx, look.num, size);
    size *= Math.min(1, w * .84 / ctx.measureText(r.num).width);
    set(ctx, look.num, size);
    ctx.fillStyle = look.painted ? r.t : '#111';
    middle(ctx, r.num, x + w / 2, y + h / 2);
  }
  function gradeWidth(ctx, look, g, size) {
    set(ctx, look.grade, size);
    var w = ctx.measureText(g.text).width;
    return look.boxed ? Math.max(size * 2.2, w + size * 1.1) : w;
  }
  // cotation ; right : bord droit, cy : milieu ; slot : largeur commune des cases d'une liste
  function tag(ctx, look, g, right, cy, size, slot) {
    var own = gradeWidth(ctx, look, g, size), w = slot || own, h = size * 1.62, x = right - w, r = Math.min(h / 2, size * look.round);
    if (look.boxed) {
      ctx.fillStyle = halves(ctx, g.c, g.c2, x, w);
      box(ctx, x, cy - h / 2, w, h, look.layout === 'classic' ? [r, r, 0, 0] : r); ctx.fill();
      var room = w - size * .5, full = ctx.measureText(g.text).width;
      if (full > room) { set(ctx, look.grade, size * room / full); full = room; }
      x += (w - full) / 2;
    }
    var digit = ctx.measureText('8'), base = cy + (digit.actualBoundingBoxAscent - digit.actualBoundingBoxDescent) / 2; // milieu des chiffres
    ctx.fillStyle = look.boxed ? g.t : g.ink; ctx.fillText(g.lo, x, base);
    ctx.fillStyle = look.boxed ? g.t2 : g.ink2; ctx.fillText(g.hi, x + ctx.measureText(g.lo).width, base);
    return w;
  }
  // du nom à la cotation : points, ou trait de la couleur du niveau (disposition classique)
  function leader(ctx, look, r, x, xn, right, w, cy, size, muted) {
    if (look.layout === 'classic') {
      var b = Math.max(2, size * .1);
      ctx.fillStyle = halves(ctx, r.c, r.c2, right - w, w || 1); ctx.fillRect(x, cy + size * .81 - b / 2, right - x, b);
    } else if (look.layout === 'trail' || look.layout === 'legend') {
      var s = Math.max(3, Math.round(size * .11));
      ctx.globalAlpha = .7; ctx.fillStyle = muted;
      for (var q = right - w - size * .5 - s; q >= xn + size * .5; q -= s * 2) ctx.fillRect(q, cy + size * .09, s, s);
      ctx.globalAlpha = 1;
    }
  }
  // sentier en pointillé, du pied de la voie (b) à la marque de sa fiche, puis vers la voie suivante (trail)
  function trail(ctx, look, b, mx, my, mh, edge, high, muted) {
    var way = new Path2D(), d = Math.max(70, (my - b.y) * .62);
    way.moveTo(b.x, b.y); way.bezierCurveTo(b.x, b.y + d, mx, my - d, mx, my - 6);
    var tint = function (on, off) {
      var g = ctx.createLinearGradient(0, edge - MELT * .52, 0, edge - MELT * .24);
      g.addColorStop(0, on); g.addColorStop(1, off);
      return g;
    };
    ctx.save(); ctx.lineCap = 'round'; ctx.setLineDash([.1, 17]);
    ctx.strokeStyle = tint('rgba(0,0,0,.55)', 'rgba(0,0,0,0)'); ctx.lineWidth = 13; ctx.stroke(way);
    ctx.strokeStyle = tint('#fff', muted); ctx.lineWidth = 9; ctx.stroke(way);
    if (look.layout === 'trail') {
      ctx.globalAlpha = .65; ctx.strokeStyle = muted; ctx.lineWidth = 8;
      ctx.beginPath(); ctx.moveTo(mx, my + mh + 14); ctx.lineTo(mx, high + 10); ctx.stroke();
    }
    ctx.restore();
  }

  // liste en colonnes de même hauteur, sous-secteur par sous-secteur ; un intertitre ne reste pas seul en bas de colonne
  function columns(groups, cols, lineH) {
    var HEAD = 58, all = [], high = 0;
    groups.forEach(function (g) {
      if (g.name) all.push({ head: g.name, h: HEAD });
      g.list.forEach(function (o) { all.push({ o: o, h: lineH }); });
    });
    var place = function () {
      var col = 0, y = 0;
      all.forEach(function (it, i) {
        if (y && y + it.h + (it.head && all[i + 1] ? all[i + 1].h : 0) > high) { col++; y = 0; }
        it.col = col; it.y = y; y += it.h;
      });
      return col < cols;
    };
    high = Math.max(lineH, all.reduce(function (t, it) { return t + it.h; }, 0) / cols);
    while (all.length && !place()) high += 2;
    // un peu plus haut, si chaque colonne commence alors par un sous-secteur
    var least = high, neat = function () { return all.every(function (it) { return it.head || it.y > 0; }); };
    if (groups.length > 1) {
      while (!neat() && high < least + 3 * lineH) { high += 2; place(); }
      if (!neat()) { high = least; place(); }
    }
    return { items: all, high: all.reduce(function (m, it) { return Math.max(m, it.y + it.h); }, 0) };
  }

  // carte : id = la voie mise en avant ; null = toutes les voies de la photo
  function card(wrap, id) {
    var head = $('.sector-title h1'), own = id ? routeLi(id) : null;
    var site = L.site || '', sector = text(head), part = wrap.closest('.part'), zone = part ? text($('.part-title', part)) : '', shown = [], groups = [], p, r, look, BG, FG, MUTED, WARN;
    inLight(function () {
      p = readPhoto(wrap); r = own ? routeOf(own) : null;
      if (!r) $$('.route').forEach(function (li) {
        if (!p.lines.some(function (l) { return l.id === li.dataset.route; }) || shown.some(function (s) { return s.id === li.dataset.route; })) return;
        var o = routeOf(li), sec = part ? null : li.closest('.part'), last = groups[groups.length - 1];
        shown.push(o);
        if (!last || last.sec !== sec) groups.push(last = { sec: sec, name: sec ? text($('.part-title', sec)) : '', list: [] });
        last.list.push(o);
      });
      look = looks(own || $('.route'));
      BG = ink('--bg'); FG = ink('--fg'); MUTED = ink('--muted'); WARN = ink('--warning');
    });
    fonts.title = getComputedStyle(head).fontFamily;
    fonts.body = getComputedStyle($('body')).fontFamily;
    var words = [sector, site, groups.map(function (g) { return g.name; }).join(' '), r ? [r.name, r.desc, r.opener].join(' ') : shown.map(function (o) { return o.name; }).join(' ')].join(' ');
    var faces = [look.name, look.num, look.grade].map(function (f) { return f.style + ' ' + f.weight + ' 40px ' + f.family; })
      .concat('700 40px ' + fonts.title, '400 40px ' + fonts.body, '700 40px ' + fonts.body, 'italic 700 40px ' + fonts.body);
    return Promise.all([load(sourceOf(p.img, r ? 2400 : 1600)),
      document.fonts ? Promise.all(faces.map(function (f) { return document.fonts.load(f, words); })).catch(function () {}) : null]).then(function (got) {
      var cv = document.createElement('canvas'), ctx = cv.getContext('2d'), inner = W - 2 * PAD;
      cv.width = W;
      var MW = 104, MH = 78, tx = r ? PAD + MW + 34 : PAD, tw = W - PAD - tx, gs = 44;
      var gw = r && r.grade ? gradeWidth(ctx, look, r.grade, gs) + 28 : 0;
      // titre : une ligne si possible, plus petit puis sur deux lignes sinon
      var title = r ? r.name : sector, tface = r ? look.name : { style: 'normal', weight: 700, family: fonts.title }, size = r ? 66 : 76;
      set(ctx, tface, size);
      while (size > 48 && ctx.measureText(title).width > tw - gw) { size -= 3; set(ctx, tface, size); }
      var titles = wrapText(ctx, title, tw - gw, r ? 5 : 2), tl = size * 1.12, air = titles.length > 1 ? 12 : 0;
      font(ctx, 'body', 34);
      var desc = r && r.desc ? wrapText(ctx, r.desc, tw, 4) : [], by = r && (r.meta || r.opener);
      var listed = !r && shown.length > 1 && shown.length <= LISTED, lineH = shown.length > 28 ? 44 : 50, GAP = 36, col = (inner - GAP) / 2, gs2 = 21, nx = 60;
      // cases de cotation de même largeur, celle de la plus longue (« 6c+/7a » écrit un peu plus petit s'il le faut)
      var slot = look.boxed ? Math.min(gs2 * 3.4, shown.reduce(function (m, o) { return o.grade ? Math.max(m, gradeWidth(ctx, look, o.grade, gs2)) : m; }, 0)) : 0;
      // noms entiers, d'une même taille, une ligne par voie : celle où le plus long tient en étant resserré d'un cinquième
      // au plus ; room : place d'un nom, devant sa cotation
      var roomOf = function (o) { return col - nx - (o.grade ? slot || gradeWidth(ctx, look, o.grade, gs2) : 0) - 12; }, nameSize = 28;
      var fits = function () { return shown.every(function (o) { var w = roomOf(o); set(ctx, look.name, nameSize); return ctx.measureText(o.name).width * .8 <= w; }); };
      while (listed && nameSize > 22 && !fits()) nameSize--;
      var list = columns(listed ? groups : [], 2, lineH);
      font(ctx, 'body', 29, 700);
      var alerts = [];
      (r ? [r.closed, r.warn] : []).concat(banner).filter(Boolean).forEach(function (a) { if (alerts.indexOf(a) < 0) alerts.push(a); });
      var warn = alerts.length ? wrapText(ctx, alerts.join(' · '), inner, 3) : [], warnH = warn.length ? warn.length * 38 + 26 : 0;
      var bands = r ? null : strips(got[0], p), UNDER = 92;
      var lead = r ? 40 : bands ? 66 + 56 : 66; // au-dessus du titre ; la rangée de numéros y tient, et les noms des sous-secteurs
      var panel = lead + titles.length * tl + air + (r ? (desc.length ? 10 + desc.length * 48 : 0) + (by ? 58 : 0) + 128 : 46 + (list.high ? 22 + list.high : 0) + 106);
      var photoH = Math.round(H - panel - warnH);
      // photo tout en largeur : la carte raccourcit plutôt que de laisser un vide autour de la photo
      if (bands) photoH = bands.reduce(function (t, b) { return t + b.h + UNDER; }, -UNDER);
      else {
        photoH = Math.max(420, photoH);
        photoH = Math.min(photoH, Math.max(r ? 420 : 180, wide(got[0], p, id, photoH)));
      }
      // longue liste : la carte s'allonge plutôt que de laisser la photo flotter entre deux marges
      while (!bands && photoH + warnH + panel < TALL && framed(got[0], p, id, photoH).w > got[0].naturalWidth + 1) photoH += 10;
      var edge = warnH + photoH, high = cv.height = edge + Math.round(panel);
      ctx.fillStyle = BG; ctx.fillRect(0, 0, W, high);
      // place d'un point de la photo sur la carte ; la photo p, haute de h, commence à top
      var onto = function (p, top, h) {
        var f = framed(got[0], p, id, h), k = W / f.w;
        return function (q) { return { x: (q.x * got[0].naturalWidth - f.x) * k, y: Math.min(top + h - 24, top + (q.y * got[0].naturalHeight - f.y) * k) }; };
      };
      var top = warnH;
      (bands || [{ p: p, h: photoH }]).forEach(function (b) {
        ctx.save(); ctx.translate(0, top); drawPhoto(ctx, got[0], b.p, id, b.h, BG); ctx.restore();
        if (!r) {
          var spans = numbers(ctx, b.p, onto(b.p, top, b.h), top + b.h + 8, FG);
          if (bands) zoneNames(ctx, b.p, spans, top + b.h + 28, FG, MUTED);
        }
        top += b.h + UNDER;
      });
      if (warnH) {
        ctx.fillStyle = WARN; ctx.fillRect(0, 0, W, warnH);
        font(ctx, 'body', 29, 700); ctx.fillStyle = '#fff';
        warn.forEach(function (l, i) { ctx.fillText(l, PAD, 42 + i * 38); });
      }
      var y = edge + lead, mid = y + tl / 2;
      if (r) {
        var foot = p.feet[r.id];
        if (foot) trail(ctx, look, onto(p, warnH, photoH)(foot), PAD + MW / 2, mid - MH / 2, MH, edge, high, MUTED);
        mark(ctx, look, r, PAD, mid - MH / 2, MW, MH);
      }
      set(ctx, tface, size); ctx.fillStyle = FG;
      titles.forEach(function (l, i) { ctx.fillText(l, tx, y + i * tl + tl * .74); });
      var end = tx + ctx.measureText(titles[titles.length - 1]).width;
      y += titles.length * tl;
      if (r) {
        var cy = y - tl / 2;
        leader(ctx, look, r, tx, end, W - PAD, gw ? gw - 28 : 0, cy, gs, MUTED);
        if (r.grade) tag(ctx, look, r.grade, W - PAD, cy, gs);
        y += air + (desc.length ? 10 : 0);
        font(ctx, 'body', 34); ctx.fillStyle = FG; ctx.globalAlpha = .87;
        desc.forEach(function (l) { y += 48; ctx.fillText(l, tx, y - 12); });
        ctx.globalAlpha = 1;
        if (by) {
          y += 58;
          font(ctx, 'body', 30); ctx.fillStyle = MUTED;
          var meta = cut(ctx, r.meta, r.opener ? tw * .55 : tw), mw = meta ? ctx.measureText(meta).width + 30 : 0;
          ctx.fillText(meta, tx, y - 14);
          ctx.font = 'italic 700 30px ' + fonts.body; ctx.fillStyle = FG; ctx.textAlign = 'right';
          ctx.fillText(cut(ctx, r.opener, tw - mw), W - PAD, y - 14); ctx.textAlign = 'left';
        }
        font(ctx, 'title', 32); ctx.fillStyle = FG;
        ctx.fillText(cut(ctx, [zone, sector, site].filter(Boolean).join(', '), tw), tx, high - 76);
      } else {
        y += air + 46;
        font(ctx, 'body', 32); ctx.fillStyle = MUTED;
        ctx.fillText(cut(ctx, [zone, site, shown.length ? shown.length + ' ' + (shown.length > 1 ? L.routes : L.routeOne) : ''].filter(Boolean).join(', '), inner), PAD, y - 12);
        y += 22;
        list.items.forEach(function (it) {
          var x = PAD + it.col * (col + GAP), c = y + it.y + it.h / 2, o = it.o;
          if (!o) {
            font(ctx, 'title', 34); ctx.fillStyle = FG;
            ctx.fillText(cut(ctx, it.head, col), x, c + 14);
            return;
          }
          var w = o.grade ? slot || gradeWidth(ctx, look, o.grade, gs2) : 0, room = roomOf(o);
          set(ctx, look.name, nameSize); ctx.fillStyle = FG;
          var full = ctx.measureText(o.name).width;
          ctx.fillText(o.name, x + nx, c + nameSize * .33, room);
          leader(ctx, look, o, x + nx, x + nx + Math.min(full, room), x + col, w, c, gs2, MUTED);
          mark(ctx, look, o, x, c - 17, 50, 34);
          if (o.grade) tag(ctx, look, o.grade, x + col, c, gs2, slot);
        });
      }
      // adresse du topo et crédit de la photo
      var credit = p.credit ? L.photo + ' : ' + p.credit : '';
      font(ctx, 'body', 25); ctx.fillStyle = MUTED;
      credit = cut(ctx, credit, tw * .55);
      ctx.fillText(cut(ctx, address(), tw - (credit ? ctx.measureText(credit).width + 30 : 0)), tx, high - 36);
      ctx.textAlign = 'right'; ctx.fillText(credit, W - PAD, high - 36); ctx.textAlign = 'left';
      var alt = [title, r && r.grade ? r.grade.text : '', r && r.num ? L.route + ' ' + r.num : '', r ? sector : '', site].filter(Boolean).join(', ');
      return new Promise(function (ok, no) {
        cv.toBlob(function (b) { if (b) ok({ view: cv, blob: b, name: title, alt: alt }); else no(new Error('canvas')); }, 'image/jpeg', .9);
      });
    });
  }

  // ----- fenêtre : l'image, puis partager ou enregistrer -----
  // l'image s'affiche dans son canevas : la politique de sécurité du site refuse les images « blob: »
  var dlg = document.createElement('dialog'), pic = document.createElement('div'), msg = document.createElement('p'), bar = document.createElement('p');
  var mk = function (label, kind) {
    var b = document.createElement('button');
    b.type = 'button'; b.className = 'button' + (kind ? ' ' + kind : ''); b.textContent = label;
    bar.appendChild(b);
    return b;
  };
  dlg.className = 'share-dialog'; pic.className = 'share-view'; dlg.setAttribute('aria-label', L.lTitle);
  msg.setAttribute('role', 'status'); bar.className = 'log-actions';
  var closeB = mk(L.lClose, 'secondary'), saveB = mk(L.lSave, 'secondary'), sendB = mk(L.lShare, '');
  dlg.append(pic, msg, bar);
  document.body.appendChild(dlg);
  var file = null, link = '', turn = 0;
  var drop = function () { if (link) URL.revokeObjectURL(link); link = ''; file = null; pic.textContent = ''; };
  // « close » arrive après coup : si la fenêtre est déjà rouverte, l'image en cours n'est pas la sienne
  dlg.addEventListener('close', function () { if (dlg.open) return; turn++; drop(); });
  dlg.addEventListener('click', function (e) { if (e.target === dlg) dlg.close(); });
  closeB.addEventListener('click', function () { dlg.close(); });
  // application Android : sa WebView n'a ni téléchargement de fichier fabriqué dans la page, ni navigator.share ; elle
  // reçoit l'image (MainActivity, ImageBridge)
  var app = /** @type {any} */ (window).croquisApp;
  function toApp(share) {
    var r = new FileReader(), name = file.name;
    r.onload = function () { app.image(name, String(r.result).split(',')[1], share); };
    r.readAsDataURL(file);
  }
  saveB.addEventListener('click', function () {
    if (app) { toApp(false); return; }
    var a = document.createElement('a');
    a.href = link; a.download = file.name; a.click();
  });
  sendB.addEventListener('click', function () {
    if (app) { toApp(true); return; }
    navigator.share({ files: [file] }).catch(function (e) { if (e && e.name !== 'AbortError') { msg.hidden = false; msg.textContent = L.lError; } });
  });
  function open(wrap, id) {
    var mine = ++turn;
    drop();
    saveB.hidden = sendB.hidden = true; msg.hidden = false; msg.textContent = L.lWait;
    dlg.showModal();
    Promise.resolve().then(function () { return card(wrap, id); }).then(function (out) {
      if (mine !== turn) return; // fermée, ou une autre image demandée entre-temps
      var stem = out.name.normalize('NFD').replace(/[̀-ͯ]/g, '').replace(/[^A-Za-z0-9]+/g, '-').replace(/^-+|-+$/g, '').toLowerCase() || 'croquis';
      file = new File([out.blob], stem + '.jpg', { type: 'image/jpeg' });
      link = URL.createObjectURL(out.blob);
      out.view.setAttribute('role', 'img'); out.view.setAttribute('aria-label', out.alt); pic.appendChild(out.view);
      msg.hidden = true; saveB.hidden = false;
      sendB.hidden = !app && !(navigator.canShare && navigator.canShare({ files: [file] }));
      (sendB.hidden ? saveB : sendB).focus();
    }).catch(function () { if (mine === turn) msg.textContent = L.lError; });
  }

  // ----- boutons -----
  var ICON = '<svg viewBox="0 0 24 24" aria-hidden="true" focusable="false"><circle cx="18" cy="5" r="2.6"/><circle cx="6" cy="12" r="2.6"/><circle cx="18" cy="19" r="2.6"/><path d="M8.3 10.7l7.4-4.3M8.3 13.3l7.4 4.3"/></svg>';
  function button(label, cls) {
    var b = document.createElement('button');
    b.type = 'button'; b.className = cls; b.innerHTML = ICON; b.title = L.lTitle;
    b.setAttribute('aria-label', label);
    return b;
  }
  $$('.route.has-line').forEach(function (li) {
    var foot = $('.route-foot', li), log = $('.route-log', foot), b = button(L.lTitle + ', ' + text($('.route-name', li)), 'route-share');
    b.addEventListener('click', function (e) {
      e.stopPropagation(); // la fiche ne se met pas en évidence
      var w = wrapOf(li);
      if (w) open(w, li.dataset.route);
    });
    if (log) log.insertBefore(b, log.firstChild); else foot.appendChild(b);
  });
  $$('figure.photo').forEach(function (fig) {
    if (!$('.line[data-route]', fig)) return;
    var b = button(L.lTitle, 'photo-share'), s = document.createElement('span');
    s.textContent = L.lTitle; b.appendChild(s);
    b.addEventListener('click', function (e) {
      e.stopPropagation();
      var w = $$('.photo-wrap', fig).filter(visible)[0];
      if (w) open(w, null);
    });
    var after = $$('.photo-wrap', fig).pop();
    after.parentNode.insertBefore(b, after.nextSibling);
  });

  // ouverte par l'éditeur (« Image à partager ») : #partager=voie:<numéro> ou #partager=photo:<identifiant> montre aussitôt
  // l'image ; la fermer ramène à l'éditeur
  var want = location.hash.match(/^#partager=(voie|photo):(.+)$/);
  if (want) {
    var key = '', from;
    try { key = decodeURIComponent(want[2]); } catch (e) { /* ancre abîmée : la page seule */ }
    if (want[1] === 'voie') from = $$('.route.has-line').filter(function (li) { return text($('.route-num', li)) === key; }).map(function (li) { return $('.route-share', li); })[0];
    else from = $$('figure.photo').filter(function (f) { return f.dataset.photo === key; }).map(function (f) { return $('.photo-share', f); })[0];
    if (from) {
      dlg.addEventListener('close', function () { if (history.length > 1) history.back(); else window.close(); }, { once: true });
      from.click();
    } else document.documentElement.removeAttribute('data-partage'); // rien à montrer : la page du secteur réapparaît
  }
})();
