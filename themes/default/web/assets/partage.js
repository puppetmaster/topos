/* partage.js — image à partager d'une voie ou d'une photo de secteur : la photo, les tracés et une légende, dessinés par
   le navigateur (rien n'est envoyé). Tout vient de la page : tracés, pastilles, relais, noms, cotations, interdictions. */
(function () {
  'use strict';
  /** @type {(s: string, r?: any) => any} */
  var $ = function (s, r) { return (r || document).querySelector(s); };
  var $$ = function (s, r) { return Array.prototype.slice.call((r || document).querySelectorAll(s)); };
  var conf = $('[data-share-image]');
  if (!conf || !window.HTMLCanvasElement || !HTMLCanvasElement.prototype.toBlob || !window.HTMLDialogElement) return;

  var W = 1080, H = 1350, PAD = 48, DARK = '#201c18', LIGHT = '#fbf7ee', SOFT = '#cfc8b8', ALERT = '#c2261b';
  var LISTED = 26; // au-delà, la liste des voies serait illisible : la photo prend la place
  var L = conf.dataset;
  var css = function (el, name) { return getComputedStyle(el).getPropertyValue(name).trim(); };
  var text = function (el) { return el ? el.textContent.replace(/\s+/g, ' ').trim() : ''; };

  // ----- ce que la page sait -----
  var inkOf = function (el) { return css(el, '--c') || '#111'; };
  // cotation d'une voie : ses deux moitiés quand elle hésite entre deux niveaux (« 5c/6a »)
  function gradeOf(li) {
    var g = $('.grade', li);
    if (!g) return null;
    return { text: text(g), c: inkOf(g), t: css(g, '--t') || '#fff' };
  }
  function routeOf(li) {
    return { id: li.dataset.route, num: text($('.route-num', li)), name: text($('.route-name', li)), grade: gradeOf(li),
      meta: text($('.route-meta', li)), warn: text($('.route-warn', li)), closed: text($('.closed-tag', li)) };
  }
  var routeLi = function (id) { return $$('.route').filter(function (li) { return li.dataset.route === id; })[0]; };
  // interdictions et avertissements du secteur, tels qu'affichés en tête de page
  var banner = $$('.sector > main .warning li, main > .warning li').map(text);

  // photo affichée (ou dessin 1955, si c'est la vue choisie) : tracés, pastilles et relais, en fraction de l'image
  function readPhoto(wrap) {
    var svg = $('svg.overlay', wrap), vb = svg.viewBox.baseVal, pos = function (el) {
      return { id: el.dataset.route, x: parseFloat(el.style.left) / 100, y: parseFloat(el.style.top) / 100, c: inkOf(el), text: text(el) };
    };
    var lines = [];
    $$('.line[data-route]', svg).forEach(function (g) {
      $$('path.stroke', g).forEach(function (p) {
        var b = p.getBBox();
        lines.push({ id: g.dataset.route, d: p.getAttribute('d'), c: inkOf(p), halo: css(g, '--h') || '#fff',
          dash: getComputedStyle(p).strokeDasharray !== 'none',
          box: [b.x / vb.width, b.y / vb.height, (b.x + b.width) / vb.width, (b.y + b.height) / vb.height] });
      });
    });
    var fig = wrap.closest('figure');
    return { img: $('img', wrap), vbw: vb.width, vbh: vb.height, lines: lines, badges: $$('.badge[data-route]:not(.recall)', wrap).map(pos),
      relays: $$('.relay[data-route]', wrap).map(pos), credit: fig ? fig.dataset.credit || '' : '' };
  }
  var visible = function (wrap) { return !wrap.hidden && wrap.offsetWidth > 0; };
  function wrapOf(id) {
    return $$('.photo-wrap').filter(function (w) {
      return visible(w) && $$('.line[data-route]', w).some(function (g) { return g.dataset.route === id; });
    })[0];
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

  // cadre (pixels de l'image) qui montre box, au rapport ar ; il ne sort de l'image que si elle est trop petite pour lui
  function frame(box, iw, ih, ar, margin, least) {
    var x0 = box[0] * iw, y0 = box[1] * ih, x1 = box[2] * iw, y1 = box[3] * ih;
    var h = Math.max((y1 - y0) * (1 + 2 * margin), (x1 - x0) * (1 + 2 * margin) / ar, least * ih);
    h = Math.min(h, Math.max(ih, iw / ar));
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
  // cotation dans sa couleur ; x : bord droit
  function pill(ctx, g, x, y, size) {
    font(ctx, 'title', size);
    var w = ctx.measureText(g.text).width + size * .7, h = size * 1.35;
    ctx.fillStyle = g.c; ctx.fillRect(x - w, y - h / 2, w, h);
    ctx.fillStyle = g.t; ctx.textAlign = 'center'; ctx.textBaseline = 'middle';
    ctx.fillText(g.text, x - w / 2, y + size * .06);
    ctx.textAlign = 'left'; ctx.textBaseline = 'alphabetic';
    return w;
  }
  function framed(im, p, only, h) {
    var mine = p.lines.filter(function (l) { return !only || l.id === only; });
    return frame(union(mine.map(function (l) { return l.box; })), im.naturalWidth, im.naturalHeight, W / h, only ? .1 : .07, only ? .4 : .3);
  }
  // hauteur (pixels de la carte) que la photo remplit vraiment dans un cadre haut de h
  function wide(im, p, only, h) {
    var f = framed(im, p, only, h);
    return Math.floor(Math.min(f.h, im.naturalHeight) * W / f.w);
  }
  function drawPhoto(ctx, im, p, only, h) {
    var mine = p.lines.filter(function (l) { return !only || l.id === only; }), f = framed(im, p, only, h);
    var k = W / f.w, X = function (v) { return (v * im.naturalWidth - f.x) * k; }, Y = function (v) { return (v * im.naturalHeight - f.y) * k; };
    ctx.save();
    ctx.beginPath(); ctx.rect(0, 0, W, h); ctx.clip();
    ctx.fillStyle = DARK; ctx.fillRect(0, 0, W, h);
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
    mine.forEach(function (l) { trace(l, only ? 9 : 5.5); });
    ctx.setLineDash([]);
    p.relays.forEach(function (r) {
      if (only && r.id !== only) return;
      ctx.beginPath(); ctx.arc(X(r.x), Y(r.y), only ? 14 : 8, 0, 7);
      var li = mine.filter(function (l) { return l.id === r.id; })[0];
      ctx.fillStyle = '#fff'; ctx.fill(); ctx.lineWidth = only ? 7 : 4; ctx.strokeStyle = li ? li.c : '#111'; ctx.stroke();
    });
    var r = only ? 32 : 19;
    p.badges.forEach(function (b) {
      if (only && b.id !== only) return;
      // une pastille près du bord reste entière
      var x = Math.max(r + 6, Math.min(W - r - 6, X(b.x))), y = Math.max(r + 6, Math.min(h - r - 6, Y(b.y)));
      ctx.beginPath(); ctx.arc(x, y, r, 0, 7);
      ctx.fillStyle = '#fff'; ctx.fill(); ctx.lineWidth = r * .22; ctx.strokeStyle = b.c; ctx.stroke();
      font(ctx, 'title', b.text.length > 2 ? r * .85 : r * 1.1);
      ctx.fillStyle = '#111'; ctx.textAlign = 'center'; ctx.textBaseline = 'middle'; ctx.fillText(b.text, x, y + r * .08);
      ctx.textAlign = 'left'; ctx.textBaseline = 'alphabetic';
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

  // carte : id = la voie mise en avant ; null = toutes les voies de la photo
  function card(wrap, id) {
    var head = $('.sector-title h1');
    var p = readPhoto(wrap), r = id ? routeOf(routeLi(id)) : null, sector = text(head), site = L.site || '';
    var shown = [];
    if (!r) $$('.route').forEach(function (li) {
      if (p.lines.some(function (l) { return l.id === li.dataset.route; }) && !shown.some(function (s) { return s.id === li.dataset.route; })) shown.push(routeOf(li));
    });
    fonts.title = getComputedStyle(head).fontFamily;
    fonts.body = getComputedStyle($('body')).fontFamily;
    var words = [sector, site, r ? r.name : ''].join(' ');
    return Promise.all([load(sourceOf(p.img, r ? 2400 : 1600)),
      document.fonts ? Promise.all([document.fonts.load('700 40px ' + fonts.title, words), document.fonts.load('400 40px ' + fonts.body, words),
        document.fonts.load('700 40px ' + fonts.body, words)]).catch(function () {}) : null]).then(function (got) {
      var cv = document.createElement('canvas'), ctx = cv.getContext('2d'), inner = W - 2 * PAD;
      cv.width = W;
      var grade = r && r.grade, size = 84, gw = 0;
      if (grade) { font(ctx, 'title', size); gw = ctx.measureText(grade.text).width + size * .7 + 32; }
      // titre : une ligne si possible, plus petit puis sur deux lignes sinon
      var title = r ? r.name : sector;
      font(ctx, 'title', size);
      while (size > 56 && ctx.measureText(title).width > inner - gw) { size -= 4; font(ctx, 'title', size); }
      var titles = wrapText(ctx, title, inner - gw, 2);
      var where = [r && r.num ? L.route + ' ' + r.num : '', r ? sector : '', site].filter(Boolean).join(', ');
      var count = r ? r.meta : p.lines.length ? shown.length + ' ' + (shown.length > 1 ? L.routes : L.routeOne) : '';
      var subs = (r ? [where, count] : [[where, count].filter(Boolean).join(', ')]).filter(Boolean);
      var list = !r && shown.length > 1 && shown.length <= LISTED ? shown : [], rows = Math.ceil(list.length / 2);
      var foot = [address(), p.credit ? L.photo + ' : ' + p.credit : ''];
      font(ctx, 'body', 29, 700);
      var alerts = [];
      (r ? [r.closed, r.warn] : []).concat(banner).filter(Boolean).forEach(function (a) { if (alerts.indexOf(a) < 0) alerts.push(a); });
      var warn = alerts.length ? wrapText(ctx, alerts.join(' · '), inner, 3) : [];
      var lineH = 41, panel = 34 + titles.length * size * 1.08 + 8 + subs.length * 44 + (rows ? 14 + rows * lineH : 0) + (foot[0] || foot[1] ? 58 : 0) + 26;
      var warnH = warn.length ? warn.length * 38 + 26 : 0, photoH = Math.round(H - panel - warnH);
      // photo tout en largeur : la carte raccourcit plutôt que d'encadrer la photo de noir
      photoH = Math.min(photoH, Math.max(420, wide(got[0], p, id, photoH)));
      var high = cv.height = photoH + warnH + Math.round(panel);
      ctx.fillStyle = DARK; ctx.fillRect(0, 0, W, high);
      drawPhoto(ctx, got[0], p, id, photoH);
      if (warnH) {
        ctx.fillStyle = ALERT; ctx.fillRect(0, photoH, W, warnH);
        font(ctx, 'body', 29, 700); ctx.fillStyle = '#fff';
        warn.forEach(function (l, i) { ctx.fillText(l, PAD, photoH + 42 + i * 38); });
      }
      var y = photoH + warnH + 34;
      if (grade) pill(ctx, grade, W - PAD, y + size * .56, 84 * Math.min(1, size / 70));
      font(ctx, 'title', size); ctx.fillStyle = LIGHT;
      titles.forEach(function (l) { y += size * 1.08; ctx.fillText(l, PAD, y - size * .24); });
      y += 8;
      font(ctx, 'body', 33); ctx.fillStyle = LIGHT;
      subs.forEach(function (s) { y += 44; ctx.fillText(cut(ctx, s, inner), PAD, y - 11); });
      if (rows) {
        y += 14;
        var col = (inner - 44) / 2;
        list.forEach(function (o, i) {
          var x = PAD + (i >= rows ? col + 44 : 0), cy = y + (i % rows) * lineH + lineH / 2, w = o.grade ? pill(ctx, o.grade, x + col, cy, 23) : 0;
          ctx.textBaseline = 'middle'; ctx.fillStyle = LIGHT;
          font(ctx, 'body', 25, 700); ctx.textAlign = 'right'; ctx.fillText(o.num, x + 34, cy); ctx.textAlign = 'left';
          font(ctx, 'body', 25); ctx.fillText(cut(ctx, o.name, col - 48 - w - 12), x + 48, cy);
          ctx.textBaseline = 'alphabetic';
        });
      }
      font(ctx, 'body', 25); ctx.fillStyle = SOFT;
      var fw = foot[1] ? Math.min(ctx.measureText(foot[1]).width, inner * .55) : 0;
      if (foot[0]) ctx.fillText(cut(ctx, foot[0], inner - fw - 30), PAD, high - 34);
      if (foot[1]) { ctx.textAlign = 'right'; ctx.fillText(cut(ctx, foot[1], inner * .55), W - PAD, high - 34); }
      return new Promise(function (ok, no) {
        cv.toBlob(function (b) { if (b) ok({ view: cv, blob: b, name: title, alt: [title, grade ? grade.text : '', where].filter(Boolean).join(', ') }); else no(new Error('canvas')); }, 'image/jpeg', .9);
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
  dlg.addEventListener('close', function () { turn++; drop(); });
  dlg.addEventListener('click', function (e) { if (e.target === dlg) dlg.close(); });
  closeB.addEventListener('click', function () { dlg.close(); });
  saveB.addEventListener('click', function () {
    var a = document.createElement('a');
    a.href = link; a.download = file.name; a.click();
  });
  sendB.addEventListener('click', function () {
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
      sendB.hidden = !(navigator.canShare && navigator.canShare({ files: [file] }));
      (sendB.hidden ? saveB : sendB).focus();
    }).catch(function () { if (mine === turn) msg.textContent = L.lError; });
  }

  // ----- boutons -----
  var ICON = '<svg viewBox="0 0 24 24" aria-hidden="true" focusable="false"><path d="M12 15V4M8 7.5 12 3.5l4 4M7 11H5v9.5h14V11h-2"/></svg>';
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
      var w = wrapOf(li.dataset.route);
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
})();
