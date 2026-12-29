/* meteo.js — météo du jour et note des conditions de grimpe (option `weather:` de topo.yaml), sans dépendance.
   Le navigateur du visiteur interroge Open-Meteo ; le site reste statique. Sans réseau, le bloc n'apparaît pas.

   La note (0 à 10) reprend la méthode de DryBeta, quatre critères :
     rocher 35 % (séchage), adhérence 30 % (température du rocher, humidité), confort 20 % (ressenti, vent, soleil),
     temps 15 % (risque de pluie, amplitude du jour).
   Trois différences : le séchage est suivi heure par heure, plus lent sans soleil (une pluie d'il y a 23 h ne compte pas
   comme une d'il y a 1 h) ; le critère le plus mauvais plafonne la note (un rocher trempé ne se rattrape pas) ; la condensation compare la
   température du rocher au point de rosée. Orage : note 0. Tout cela est une estimation. */
(function () {
  'use strict';
  var RAD = Math.PI / 180, H = 3600e3;
  var clamp = function (v, a, b) { return Math.max(a, Math.min(b, v)); };
  var ten = function (v) { return clamp(v, 0, 10); };
  // interpolation par paliers : pts = [[x, y], …], x croissants
  var steps = function (v, pts) {
    if (v <= pts[0][0]) return pts[0][1];
    for (var i = 1; i < pts.length; i++) {
      var a = pts[i - 1], b = pts[i];
      if (v <= b[0]) return a[1] + (b[1] - a[1]) * (v - a[0]) / (b[0] - a[0]);
    }
    return pts[pts.length - 1][1];
  };

  // ----- soleil -----
  // position du soleil (degrés ; azimut depuis le nord, sens horaire) à l'instant ms (UTC)
  function sunAt(lat, lon, ms) {
    var d = new Date(ms), n = Math.floor((ms - Date.UTC(d.getUTCFullYear(), 0, 1)) / 864e5) + 1;
    var g = 2 * Math.PI * (n - 1) / 365, b = 2 * Math.PI * (n - 81) / 364;
    var dec = (0.396372 - 22.91327 * Math.cos(g) + 4.02543 * Math.sin(g) - 0.387205 * Math.cos(2 * g) + 0.051967 * Math.sin(2 * g)
      - 0.154527 * Math.cos(3 * g) + 0.084798 * Math.sin(3 * g)) * RAD;
    var eq = 9.87 * Math.sin(2 * b) - 7.53 * Math.cos(b) - 1.5 * Math.sin(b);
    var ha = (((d.getUTCHours() * 60 + d.getUTCMinutes() + eq) / 4 + lon - 180 + 540) % 360 - 180) * RAD, la = lat * RAD;
    var s = Math.sin(la) * Math.sin(dec) + Math.cos(la) * Math.cos(dec) * Math.cos(ha), el = Math.asin(clamp(s, -1, 1));
    var az = Math.acos(clamp((Math.sin(dec) - Math.sin(la) * s) / (Math.cos(la) * Math.cos(el)), -1, 1)) / RAD;
    return { el: el / RAD, az: ha > 0 ? 360 - az : az };
  }
  var angle = function (a, b) { var d = Math.abs(a - b) % 360; return d > 180 ? 360 - d : d; };
  // la paroi (azs : ses orientations) est-elle face au soleil ?
  var facing = function (p, azs) { return p.el > 0 && azs.some(function (a) { return angle(p.az, a) < 90; }); };
  // créneaux [début, fin] de soleil sur la paroi entre deux instants, à 5 minutes près
  function sunWindows(lat, lon, azs, from, to) {
    var out = [], cur = null, STEP = 300e3;
    for (var t = from; t <= to; t += STEP) {
      if (facing(sunAt(lat, lon, t), azs)) { if (cur) cur[1] = t; else out.push(cur = [t, t]); } else cur = null;
    }
    return out.filter(function (w) { return w[1] - w[0] >= 900e3; });
  }

  // ----- météo -----
  var FIELDS = { T: 'temperature_2m', hum: 'relative_humidity_2m', rain: 'precipitation', prob: 'precipitation_probability', code: 'weather_code',
    wind: 'wind_speed_10m', dir: 'wind_direction_10m', rad: 'direct_radiation', cloud: 'cloud_cover' };
  function url(lat, lon) {
    return 'https://api.open-meteo.com/v1/forecast?latitude=' + lat + '&longitude=' + lon + '&hourly='
      + Object.keys(FIELDS).map(function (k) { return FIELDS[k]; }).join(',')
      + '&daily=sunrise,sunset,temperature_2m_max,temperature_2m_min&past_days=7&forecast_days=6&timezone=auto&timeformat=unixtime';
  }
  // réponse d'Open-Meteo → { off, hours, days } ; null si elle n'a pas la forme attendue
  function parse(d) {
    var h = d && d.hourly, y = d && d.daily;
    if (!h || !y || !Array.isArray(h.time) || !Array.isArray(y.time) || !Array.isArray(y.sunrise) || !Array.isArray(y.sunset)) return null;
    var num = function (a, i) { var v = Array.isArray(a) ? a[i] : null; return typeof v === 'number' && isFinite(v) ? v : null; };
    var hours = h.time.map(function (t, i) {
      var o = { t: t * 1000 };
      Object.keys(FIELDS).forEach(function (k) { o[k] = num(h[FIELDS[k]], i); });
      return o;
    });
    while (hours.length && hours[hours.length - 1].T === null) hours.pop();
    if (hours.length < 24 || hours.some(function (o) { return o.T === null || o.hum === null || o.wind === null; })) return null;
    return { off: (num([d.utc_offset_seconds], 0) || 0) * 1000, hours: hours, days: y.time.map(function (t, i) {
      return { t: t * 1000, rise: y.sunrise[i] * 1000, set: y.sunset[i] * 1000, max: num(y.temperature_2m_max, i), min: num(y.temperature_2m_min, i) };
    }) };
  }

  // ----- note -----
  function dewPoint(T, hum) {
    var g = Math.log(clamp(hum, 1, 100) / 100) + 17.625 * T / (243.04 + T);
    return 243.04 * g / (17.625 - g);
  }
  // une paroi au sud sèche 3,6 fois plus vite qu'une au nord ; orientation inconnue : comme à l'est ou à l'ouest
  function kOrient(azs) {
    if (!azs.length) return 1.15;
    return azs.reduce(function (s, a) { return s + 1.15 + 0.65 * Math.cos((a - 180) * RAD); }, 0) / azs.length;
  }
  var K_ROCK = 1.3, K_SLOPE = 1.25; // calcaire (retient l'eau : hypothèse prudente), paroi verticale
  var SOAKED = 20;                  // mm : au-delà, l'eau ruisselle
  var SHADE = 0.4;                  // part du séchage qui reste la nuit ou par temps couvert (soleil : 200 W/m² et plus)
  var DRY = 0.1;                    // mm restants : sec
  function windChill(T, v) {
    if (T >= 10 || v <= 4.8) return T;
    var f = Math.pow(v, 0.16);
    return 13.12 + 0.6215 * T - 11.37 * f + 0.3965 * T * f;
  }

  // place : { lat, lon, azs } ; w : parse(…). Renvoie la note de chaque heure (rate) et ce qui l'explique.
  function rate(w, place) {
    var hs = w.hours, kO = kOrient(place.azs), left = 0;
    var water = hs.map(function (o) { // eau restant sur le rocher à la fin de chaque heure (mm)
      var evap = Math.max(0.05, 0.15 * (o.T - dewPoint(o.T, o.hum)) * (1 + o.wind / 10)) * (SHADE + (1 - SHADE) * Math.min(1, (o.rad || 0) / 200));
      left = Math.max(0, Math.min(SOAKED, left + (o.rain || 0)) - evap * kO * K_SLOPE / K_ROCK);
      return left;
    });
    var dryAt = new Array(hs.length), next = null; // instant où le rocher sera sec (null : pas avant la fin des prévisions)
    for (var i = hs.length - 1; i >= 0; i--) { if (water[i] <= DRY) next = hs[i].t; dryAt[i] = next; }
    var suns = w.days.map(function (d) {
      var wins = place.azs.length ? sunWindows(place.lat, place.lon, place.azs, d.rise, d.set) : [];
      // heures de vrai soleil, nuages déduits ; orientation inconnue : la moitié du jour
      var sum = 0;
      hs.forEach(function (o) {
        var mid = o.t + H / 2, on = place.azs.length ? wins.some(function (x) { return mid >= x[0] && mid <= x[1]; }) : mid >= d.rise && mid <= d.set;
        if (on) sum += (1 - (o.cloud || 0) / 100) * (place.azs.length ? 1 : 0.5);
      });
      return { wins: wins, hours: sum };
    });
    var dayOf = function (t) { for (var j = w.days.length - 1; j > 0; j--) if (t >= w.days[j].t) return j; return 0; };
    var out = hs.map(function (o, i) {
      var j = dayOf(o.t), day = w.days[j];
      var wait = dryAt[i] === null ? 99 : (dryAt[i] - o.t) / H, raining = (o.rain || 0) > 0.1;
      var rock = raining ? 0 : 10 * Math.exp(-wait / 8);
      // le rocher suit l'air avec quelques heures de retard, et chauffe au soleil
      var from = Math.max(0, i - 5), mean = 0;
      for (var k = from; k <= i; k++) mean += hs[k].T / (i - from + 1);
      var p = sunAt(place.lat, place.lon, o.t), face = 0;
      place.azs.forEach(function (a) { if (p.el > 0) face = Math.max(face, Math.cos(angle(p.az, a) * RAD)); });
      var warm = Math.min(10, (o.rad || 0) * 0.01 * Math.max(0, face)), tRock = mean + warm;
      var condense = tRock <= dewPoint(o.T, o.hum);
      var fT = 10 * Math.exp(-Math.pow(tRock - 13, 2) / (2 * Math.pow(tRock < 13 ? 12 : 8, 2))), fH = ten((90 - o.hum) / 4);
      if (condense) { fT = Math.min(fT, 2); fH = Math.min(fH, 2); }
      var grip = raining ? 0.5 : Math.sqrt(fT * fH);
      var felt = windChill(o.T, o.wind);
      var cT = felt < -10 ? 0 : steps(felt, [[-10, 1], [0, 5], [10, 9], [10.01, 10], [22, 10], [30, 6], [38, 2], [40, 1]]);
      var cW = steps(o.wind, [[10, 10], [25, 8], [40, 5], [60, 2], [80, 0]]);
      var s = suns[j].hours, cold = ten(s / 6 * 10), hot = ten(10 - s * 1.5), m = clamp((o.T - 15) / 10, 0, 1); // bienvenu au froid, gênant au chaud
      var comfort = cT * 0.4 + cW * 0.35 + (cold * (1 - m) + hot * m) * 0.25;
      var prob = 0, storm = false; // dans les quatre heures qui viennent
      for (k = i; k < Math.min(hs.length, i + 5); k++) { prob = Math.max(prob, hs[k].prob || 0); if (hs[k].code >= 95) storm = true; }
      var amp = day.max === null || day.min === null ? 8 : day.max - day.min;
      var sky = ten(10 - prob / 10) * 0.6 + steps(amp, [[8, 10], [12, 5], [15, 3], [20, 0]]) * 0.4;
      var note = rock * 0.35 + grip * 0.3 + comfort * 0.2 + sky * 0.15;
      note = Math.min(note, Math.min(rock, grip, comfort, sky) + 2);
      var wet = raining || wait > 1;
      if (wet) note = Math.min(note, wait > 4 || raining ? 2 : 4);
      if (storm) note = 0;
      return { t: o.t, note: ten(note), rock: rock, grip: grip, comfort: comfort, sky: sky, wet: wet, raining: raining, storm: storm, wait: wait, dryAt: dryAt[i],
        condense: condense, felt: felt, prob: prob };
    });
    return { hours: out, water: water, suns: suns, dayOf: dayOf };
  }

  // heures de jour du jour j, à partir de l'heure en cours
  function daylight(w, j, now) {
    var d = w.days[j], out = [];
    w.hours.forEach(function (o, i) { if (o.t + H / 2 >= d.rise && o.t + H / 2 < d.set && o.t + H > now) out.push(i); });
    return out;
  }
  // meilleur moment parmi ces heures : { i, from, to } (créneau d'un seul tenant à une demi-note près) ; null sans heure.
  // Un orage parmi elles l'emporte sur tout : c'est lui qu'on montre (note 0), même si le reste de la journée est beau.
  function best(w, r, list) {
    if (!list.length) return null;
    var bolt = list.filter(function (i) { return w.hours[i].code >= 95; })[0];
    var top = bolt !== undefined ? bolt : list.reduce(function (a, b) { return r.hours[b].note > r.hours[a].note + 1e-9 ? b : a; });
    var near = function (i) { return list.indexOf(i) >= 0 && r.hours[i].note >= r.hours[top].note - 0.5 && r.hours[i].wet === r.hours[top].wet; };
    var a = top, b = top;
    while (near(a - 1)) a--;
    while (near(b + 1)) b++;
    return { i: top, from: w.hours[a].t, to: Math.min(w.hours[b].t + H, w.days[r.dayOf(w.hours[b].t)].set) };
  }
  // dernière pluie avant l'instant now : { days (0 : aujourd'hui), mm (ce jour-là) } ; null : aucune dans les données
  function lastRain(w, r, now) {
    var today = r.dayOf(now);
    for (var j = today; j >= 0; j--) {
      var mm = 0;
      w.hours.forEach(function (o) { if (o.t <= now && r.dayOf(o.t) === j) mm += o.rain || 0; });
      if (mm >= 0.5) return { days: today - j, mm: mm };
    }
    return null;
  }
  // ciel d'une liste d'heures : clear, part, cloud, fog, rain, snow, storm
  function sky(w, list) {
    var mm = 0, cloud = 0, snow = 0, fog = 0, storm = false;
    list.forEach(function (i) {
      var o = w.hours[i], c = o.code || 0;
      mm += o.rain || 0; cloud += (o.cloud || 0) / list.length;
      if (c >= 95) storm = true;
      if ((c >= 71 && c <= 77) || c === 85 || c === 86) snow++;
      if (c === 45 || c === 48) fog++;
    });
    if (storm) return 'storm';
    if (mm >= (list.length > 1 ? 0.5 : 0.1)) return snow ? 'snow' : 'rain';
    if (fog > list.length / 2) return 'fog';
    return cloud < 30 ? 'clear' : cloud < 80 ? 'part' : 'cloud';
  }

  /* global module */
  if (typeof module !== 'undefined') { // tests (node)
    module.exports = { sunAt: sunAt, sunWindows: sunWindows, parse: parse, rate: rate, daylight: daylight, best: best, lastRain: lastRain, sky: sky, dewPoint: dewPoint, url: url };
    return;
  }

  // ----- affichage -----
  var box = /** @type {HTMLElement | null} */ (document.querySelector('[data-weather]'));
  if (!box || !window.fetch) return;
  var lat = box.dataset.lat || '', lon = box.dataset.lon || '';
  var place = { lat: +lat, lon: +lon, azs: (box.dataset.az || '').split(' ').filter(Boolean).map(Number) };
  var L = {};
  try { L = JSON.parse(box.dataset.labels || '{}'); } catch (e) { return; }
  var lang = document.documentElement.lang || 'fr';
  // texte de l'interface : {0}, {1} remplacés ; un nombre ne se sépare pas de son unité
  /** @param {string} k @param {...(string | number)} a */
  var tr = function (k, ...a) {
    return (L[k] || '').replace(/\{(\d)\}/g, function (_, i) { return String(a[+i]); }).replace(/(\d) (?=(?:mm|km\/h|%|h)(?![a-z]))/g, '$1 ');
  };
  /** @param {string} tag @param {string} cls @param {...(Node | string | null)} kids */
  var el = function (tag, cls, ...kids) {
    var e = document.createElement(tag);
    if (cls) e.className = cls;
    kids.forEach(function (c) { if (c !== null && c !== '') e.append(c); });
    return e;
  };
  /** @param {string} tag @param {Record<string, string | number>} attrs @param {...Node | string} kids */
  var svg = function (tag, attrs, ...kids) {
    var e = document.createElementNS('http://www.w3.org/2000/svg', tag);
    Object.keys(attrs).forEach(function (k) { e.setAttribute(k, String(attrs[k])); });
    e.append(...kids);
    return e;
  };
  /** @type {Record<string, [string, Record<string, string | number>][]>} */
  var ICONS = (function () {
    /** @returns {any[]} */
    var sun = function (x, y, r) {
      var d = '';
      for (var i = 0; i < 8; i++) { var c = Math.cos(i * Math.PI / 4), s = Math.sin(i * Math.PI / 4); d += 'M' + (x + c * (r + 4)).toFixed(1) + ' ' + (y + s * (r + 4)).toFixed(1) + 'L' + (x + c * (r + 9)).toFixed(1) + ' ' + (y + s * (r + 9)).toFixed(1); }
      return [['circle', { cx: x, cy: y, r: r, 'class': 'wi-sun' }], ['path', { d: d, 'class': 'wi-ray' }]];
    };
    /** @returns {any[]} */
    var cloud = function (y) { return [['path', { transform: 'translate(0 ' + y + ')', d: 'M17 50h31a10.5 10.5 0 0 0 1-21 15 15 0 0 0-29-2 11.8 11.800 0 0 0-3 23z', 'class': 'wi-cloud' }]]; };
    return { clear: sun(32, 32, 12), part: sun(23, 23, 9).concat(cloud(4)), cloud: cloud(0), rain: cloud(-10).concat([['path', { d: 'M22 48l-3 9M33 48l-3 9M44 48l-3 9', 'class': 'wi-rain' }]]),
      snow: cloud(-10).concat([['path', { d: 'M21 50v.1M33 50v.1M45 50v.1M27 58v.1M39 58v.1', 'class': 'wi-snow' }]]), fog: cloud(-10).concat([['path', { d: 'M14 49h36M20 57h28', 'class': 'wi-fog' }]]),
      storm: cloud(-10).concat([['path', { d: 'M35 42l-9 11h7l-4 9', 'class': 'wi-bolt' }]]) };
  })();
  var icon = function (k) {
    var s = svg('svg', { viewBox: '0 0 64 64', 'class': 'wi', 'aria-hidden': 'true', focusable: 'false' });
    ICONS[k].forEach(function (x) { s.append(svg(x[0], x[1])); });
    return s;
  };
  var quality = function (n) { return n >= 6 ? 'good' : n >= 4 ? 'fair' : 'bad'; };
  var round = function (n) { return Math.round(n); };
  var deg = function (n) { return round(n) + '°'; };
  var mm = function (n) { return n < 1 ? '< 1' : String(round(n)); };

  var show = function (w, at) {
    var now = Date.now(), r = rate(w, place), today = r.dayOf(now);
    // heure locale de la falaise ; en français « 14 h », « 16 h 50 »
    var hour = function (t) {
      var d = new Date(Math.round(t / 300e3) * 300e3 + w.off), m = d.getUTCMinutes();
      if (lang === 'fr') return d.getUTCHours() + ' h' + (m ? ' ' + (m < 10 ? '0' : '') + m : '');
      return d.toLocaleTimeString(lang, { timeZone: 'UTC', hour: 'numeric', minute: '2-digit' });
    };
    var date = function (t, o) { o.timeZone = 'UTC'; return new Date(t + w.off).toLocaleDateString(lang, o); };
    var list = daylight(w, today, now), day = today;
    if (!list.length && w.days[today + 1]) { day = today + 1; list = daylight(w, day, now); } // la nuit tombée : demain
    var top = best(w, r, list);
    if (!top) return;
    var x = r.hours[top.i], o = w.hours[top.i], later = day !== today, cur = later ? top.i : list[0], state = r.hours[cur];
    var verdict = x.storm ? tr('storm') : x.wet ? tr('wet') : tr(x.note >= 8 ? 'great' : x.note >= 6 ? 'good' : x.note >= 4 ? 'fair' : 'bad');
    var said = function (n) { return tr('note', round(n)); }; // pour un lecteur d'écran
    var badge = function (n) { var e = el('span', 'wx-note wx-' + quality(n), String(round(n))); e.setAttribute('aria-hidden', 'true'); return e; };
    var windText = function (h) { return tr('wind', round(h.wind)) + (h.dir === null ? '' : ' (' + (L.points || '').split(' ')[Math.round(h.dir / 45) % 8] + ')'); };
    var part = function (cls) { return function (k) { return el('span', cls, k); }; };

    // ----- replié : la note, un mot, le temps et le meilleur moment ; sur un secteur, les heures de soleil -----
    var facts = [deg(w.hours[cur].T) + ', ' + tr('sky_' + sky(w, [cur]))];
    if (state.wet && !x.wet && state.dryAt !== null) facts.push(tr('dry_at', hour(state.dryAt)));
    else if (x.wet && !x.raining && x.dryAt !== null) facts.push(tr(x.dryAt < w.days[day].set ? 'dry_at' : 'wet_long', hour(x.dryAt)));
    else if (x.note >= 4 && list.length > 1) facts.push(tr('best', hour(top.from), hour(top.to)));
    var line = el('p', 'wx-k wx-facts'); line.append(...facts.map(part('')));
    var d = w.days[day], wins = r.suns[day].wins, sector = place.azs.length > 0 && box.dataset.mode === 'sector';
    var range = wins.map(function (v) { return tr('range', hour(v[0]), hour(v[1])); }).join(tr('and'));
    var head = el('p', 'wx-big', (later ? tr('tomorrow') + ' ' : '') + verdict, el('span', 'sr-only', ' (' + said(x.note) + ')'));
    var root = el('details', 'wx-in', el('summary', '', badge(x.note), el('div', 'wx-sum', head, line, sector ? el('p', 'wx-k', wins.length ? tr('sun', range) : tr('shade')) : null)));

    // ----- déplié : barre du soleil, quatre critères, courbe du jour, jours suivants -----
    var more = el('div', 'wx-cols');
    if (sector && wins.length) {
      var X = function (t) { return 4 + (t - d.rise) / (d.set - d.rise) * 332; };
      var bar = svg('svg', { viewBox: '0 0 340 32', 'class': 'wx-sun', 'aria-hidden': 'true', focusable: 'false' }, svg('rect', { x: 4, y: 18, width: 332, height: 10, rx: 5, 'class': 'ws-day' }));
      wins.forEach(function (v) { bar.append(svg('rect', { x: X(v[0]).toFixed(1), y: 18, width: (X(v[1]) - X(v[0])).toFixed(1), height: 10, rx: 5, 'class': 'ws-lit' })); });
      if (now > d.rise && now < d.set) bar.append(svg('path', { d: 'M' + X(now).toFixed(1) + ' 15v16', 'class': 'ws-now' }), svg('text', { x: clamp(X(now), 90, 250).toFixed(1), y: 11, 'text-anchor': 'middle' }, hour(now)));
      bar.append(svg('text', { x: 4, y: 11, 'class': 'ws-end' }, hour(d.rise)), svg('text', { x: 336, y: 11, 'text-anchor': 'end', 'class': 'ws-end' }, hour(d.set)));
      more.append(el('div', 'wx-wall', bar, el('p', 'wx-k wx-cap', tr('sun_hint'))));
    }
    var last = lastRain(w, r, now);
    var rainText = !last ? tr('rain_none') : last.days === 0 ? tr('rain_today', mm(last.mm)) : last.days === 1 ? tr('rain_yesterday', mm(last.mm)) : tr('rain_days', last.days, mm(last.mm));
    var crit = el('dl', 'wx-crit');
    [['rock', x.rock, rainText], ['grip', x.grip, x.condense ? tr('condense') : tr('hum', round(o.hum))],
      ['comfort', x.comfort, (round(x.felt) === round(o.T) ? '' : tr('felt', deg(x.felt)) + ', ') + windText(o)],
      ['sky', x.sky, x.prob >= 20 ? tr('prob', round(x.prob)) : tr('no_rain')]].forEach(function (c) {
      var fill = el('i', 'wx-' + quality(c[1])); fill.style.width = clamp(c[1] * 10, 3, 100) + '%';
      var track = el('span', 'wx-bar', fill); track.setAttribute('aria-hidden', 'true');
      crit.append(el('div', '', el('dt', '', tr(c[0])), el('dd', '', track, el('span', 'sr-only', said(c[1]) + ', '), el('span', 'wx-k', c[2]))));
    });
    more.append(crit);

    var all = w.hours.filter(function (h) { return h.t >= d.rise - H && h.t <= d.set + H; });
    var temps = all.map(function (h) { return h.T; }), lo = Math.min.apply(null, temps), hi = Math.max.apply(null, temps), wide = Math.max(4, hi - lo);
    var cx = function (t) { return 18 + (t - all[0].t) / (all[all.length - 1].t - all[0].t) * 304; }, cy = function (T) { return 58 - (T - lo) / wide * 34; };
    var curve = svg('svg', { viewBox: '0 0 340 86', 'class': 'wx-curve', role: 'img', 'aria-label': tr('curve') });
    if (x.note >= 4) curve.append(svg('rect', { x: cx(top.from).toFixed(1), y: 2, width: Math.max(4, cx(top.to) - cx(top.from)).toFixed(1), height: 66, rx: 6, 'class': 'wc-best' }));
    all.forEach(function (h) { if (h.rain >= 0.1) { var hh = clamp(h.rain * 10, 3, 44); curve.append(svg('rect', { x: (cx(h.t) - 5).toFixed(1), y: (68 - hh).toFixed(1), width: 10, height: hh.toFixed(1), rx: 2, 'class': 'wc-rain' })); } });
    curve.append(svg('path', { d: all.map(function (h, i) { return (i ? 'L' : 'M') + cx(h.t).toFixed(1) + ' ' + cy(h.T).toFixed(1); }).join(''), 'class': 'wc-temp' }));
    var gap = Math.max(3, Math.ceil(all.length / 5));
    for (var i = 1; i < all.length; i += gap) curve.append(svg('circle', { cx: cx(all[i].t).toFixed(1), cy: cy(all[i].T).toFixed(1), r: 3.5, 'class': 'wc-dot' }),
      svg('text', { x: cx(all[i].t).toFixed(1), y: (cy(all[i].T) - 8).toFixed(1), 'text-anchor': 'middle', 'class': 'wc-t' }, deg(all[i].T)),
      svg('text', { x: cx(all[i].t).toFixed(1), y: 82, 'text-anchor': 'middle', 'class': 'wc-h' }, hour(all[i].t)));
    more.append(curve);

    var next = el('ul', 'wx-days');
    for (var j = day + 1; j < Math.min(w.days.length, day + 6); j++) {
      var hs = daylight(w, j, now), t = best(w, r, hs);
      if (!t) continue;
      var n = r.hours[t.i].note, look = sky(w, hs), when = { t: w.days[j].t + 12 * H };
      next.append(el('li', '', el('span', 'wx-day', date(when.t, { weekday: 'short' })), icon(look), el('span', 'sr-only', tr('sky_' + look) + ', '),
        el('span', '', deg(Math.max.apply(null, hs.map(function (k) { return w.hours[k].T; })))), badge(n), el('span', 'sr-only', said(n))));
    }
    var link = document.createElement('a'); link.href = 'https://open-meteo.com/'; link.rel = 'noopener noreferrer'; link.textContent = 'Open-Meteo';
    more.append(next, el('p', 'wx-k wx-cap wx-src', link, ', ' + tr('received', hour(at)) + ' ' + tr('estimate')));
    root.append(more);
    box.replaceChildren(root);
    box.hidden = false;
  };

  // une réponse sert une demi-heure à toutes les pages de la falaise
  var KEY = 'croquis:meteo:' + lat + ',' + lon, kept = null;
  try { kept = JSON.parse(sessionStorage.getItem(KEY) || 'null'); } catch (e) { /* stockage indisponible */ }
  if (kept && kept.v === 1 && Date.now() - kept.at < 1800e3 && Date.now() >= kept.at) { var old = parse(kept.data); if (old) { show(old, kept.at); return; } }
  var stop = new AbortController(), timer = setTimeout(function () { stop.abort(); }, 15e3);
  fetch(url(lat, lon), { signal: stop.signal, credentials: 'omit', referrerPolicy: 'no-referrer' }).then(function (res) { return res.ok ? res.json() : null; }).then(function (data) {
    var w = parse(data), at = Date.now();
    if (!w) return;
    try { sessionStorage.setItem(KEY, JSON.stringify({ v: 1, at: at, data: data })); } catch (e) { /* plein ou indisponible */ }
    show(w, at);
  }).catch(function () { /* hors ligne ou service injoignable : pas de bloc */ }).then(function () { clearTimeout(timer); });
})();
