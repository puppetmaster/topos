'use strict';
// Tests du calcul de la météo (themes/default/web/assets/meteo.js) : lancés par meteo_node_test.go ou
// `node testdata/meteo_test.js`.
const M = require('../../../../themes/default/web/assets/meteo.js');
const assert = require('assert');
const H = 3600e3, near = (a, b, eps, msg) => assert.ok(Math.abs(a - b) <= eps, `${msg} : ${a}, attendu ${b} ± ${eps}`);
const BO = { lat: 47.13, lon: 4.78 };

// ----- soleil : Bourgogne, 29 décembre (midi solaire vers 11 h 43 UTC) et 21 juin -----
const D29 = Date.UTC(2026, 11, 29);
let p = M.sunAt(BO.lat, BO.lon, D29 + 11 * H + 43 * 60e3);
near(p.az, 180, 1.5, 'midi solaire au sud'); near(p.el, 19.6, 0.7, 'hauteur en décembre');
assert.ok(M.sunAt(BO.lat, BO.lon, D29 + 9 * H).az < 180 && M.sunAt(BO.lat, BO.lon, D29 + 15 * H).az > 180, 'matin à l\'est, soir à l\'ouest');
near(M.sunAt(BO.lat, BO.lon, Date.UTC(2026, 5, 21, 11, 43)).el, 66.3, 0.7, 'hauteur en juin');
const rise = D29 + 7 * H + 26 * 60e3, set = D29 + 15 * H + 56 * 60e3;
let win = M.sunWindows(BO.lat, BO.lon, [270], rise, set);
assert.strictEqual(win.length, 1); near(win[0][0], D29 + 11.72 * H, 0.15 * H, 'paroi ouest : soleil dès midi solaire'); near(win[0][1], set, 0.2 * H, 'jusqu\'au coucher');
assert.strictEqual(M.sunWindows(BO.lat, BO.lon, [0], rise, set).length, 0, 'paroi nord en décembre : jamais de soleil');
assert.strictEqual(M.sunWindows(BO.lat, BO.lon, [0], Date.UTC(2026, 5, 21, 4), Date.UTC(2026, 5, 21, 19, 30)).length, 2, 'paroi nord en juin : matin et soir');

// ----- journées types : 8 jours d'heures, temps constant, pluie choisie -----
// rain : { heures avant maintenant: mm }
function days(o) {
  const t0 = D29 - 7 * 24 * H, n = 24 * 13, time = [], c = { ...{ T: 8, hum: 70, wind: 12, prob: 5, code: 2, cloud: 50, rad: 60, amp: 6, rain: {} }, ...o }, now = D29 + 13 * H;
  const h = { temperature_2m: [], relative_humidity_2m: [], precipitation: [], precipitation_probability: [], weather_code: [], wind_speed_10m: [], wind_direction_10m: [], direct_radiation: [], cloud_cover: [] };
  for (let i = 0; i < n; i++) {
    const t = t0 + i * H, ago = (now - t) / H;
    time.push(t / 1000); h.temperature_2m.push(c.T); h.relative_humidity_2m.push(c.hum); h.precipitation.push(c.rain[ago] || 0); h.precipitation_probability.push(c.prob);
    h.weather_code.push(c.storm === -ago ? 95 : c.code); h.wind_speed_10m.push(c.wind); h.wind_direction_10m.push(0); h.direct_radiation.push(c.rad); h.cloud_cover.push(c.cloud);
  }
  const dt = Array.from({ length: 13 }, (_, j) => (t0 + j * 24 * H) / 1000);
  const w = M.parse({ utc_offset_seconds: 0, hourly: { time, ...h }, daily: { time: dt, sunrise: dt.map(t => t + 7.43 * 3600), sunset: dt.map(t => t + 15.93 * 3600),
    temperature_2m_max: dt.map(() => c.T + c.amp / 2), temperature_2m_min: dt.map(() => c.T - c.amp / 2) } });
  const r = M.rate(w, { ...BO, azs: c.azs || [] }), i = w.hours.findIndex(x => x.t === now);
  return { w, r, now, i, x: r.hours[i] };
}
const note = o => days(o).x.note;
const spring = { T: 14, hum: 45, wind: 8 };
assert.ok(note(spring) > 9, 'journée de printemps sèche : ' + note(spring));
// le temps écoulé depuis la pluie compte
let a = days({ rain: { 1: 8 } }), b = days({ rain: { 23: 8 } });
assert.ok(a.x.wet && a.x.note <= 4, '8 mm il y a 1 h : mouillé, ' + a.x.note);
assert.ok(!b.x.wet && b.x.note > 7, '8 mm il y a 23 h : sec, ' + b.x.note);
assert.ok(a.x.dryAt > a.now && a.x.dryAt < a.now + 12 * H, 'heure de séchage annoncée');
// un rocher trempé ne se rattrape pas, même si le reste est parfait
assert.ok(note({ ...spring, rain: { 0: 5 } }) <= 2, 'il pleut'); assert.strictEqual(days({ ...spring, rain: { 0: 5 } }).x.rock, 0);
// sans soleil, le rocher sèche plus lentement
assert.ok(days({ rad: 0, rain: { 2: 8 } }).x.wait > 1.5 * days({ rad: 300, rain: { 2: 8 } }).x.wait, 'temps couvert');
// une paroi nord sèche moins vite qu'une paroi sud
const wait = azs => days({ T: 5, hum: 80, wind: 8, rain: { 3: 12 }, azs }).x.wait;
assert.ok(wait([0]) > 1.8 * wait([180]), `nord ${wait([0])} h, sud ${wait([180])} h`);
// orage dans les heures qui viennent : 0 ; plus tard dans la journée : pas encore
assert.strictEqual(note({ ...spring, storm: 3 }), 0); assert.ok(note({ ...spring, storm: 9 }) > 9);
// canicule, humidité, froid
assert.ok(note({ T: 34, hum: 35, wind: 8, azs: [180] }) < 4.5, 'canicule');
assert.ok(note({ T: 6, hum: 86 }) < note({ T: 6, hum: 60 }), 'air humide');
assert.ok(note({ T: -8, wind: 35 }) < 6, 'froid et vent');
// condensation : air doux et humide sur un rocher resté froid ; pas dès que l'air est humide
const cold = days({ T: 6, hum: 85 });
assert.ok(!cold.x.condense, 'air humide seul : pas de condensation');
cold.w.hours.forEach((o, i) => { if (i < cold.i) o.T = 0; else { o.T = 9; o.hum = 95; } });
assert.ok(M.rate(cold.w, { ...BO, azs: [] }).hours[cold.i].condense, 'redoux humide : condensation');
// toutes les notes entre 0 et 10, sans NaN
for (const o of [{}, spring, { T: -25, wind: 90 }, { T: 45, hum: 5 }, { hum: 100 }, { rain: { 5: 90 } }]) for (const x of days(o).r.hours) for (const k of ['note', 'rock', 'grip', 'comfort', 'sky']) assert.ok(x[k] >= 0 && x[k] <= 10, k + ' ' + x[k]);

// ----- créneau, dernière pluie, ciel -----
b = days({ rain: { 1: 8 } });
const today = b.r.dayOf(b.now), list = M.daylight(b.w, today, b.now), top = M.best(b.w, b.r, list);
assert.ok(list.length === 3 && list[0] === b.i, 'heures de jour restantes : ' + list.length);
assert.ok(top.to <= b.w.days[today].set && top.from >= b.now, 'créneau de jour');
assert.strictEqual(M.best(b.w, b.r, []), null);
// orage le matin, beau ensuite : la journée reste à 0
const o = days({ ...spring, storm: -3 }), all = M.daylight(o.w, o.r.dayOf(o.now), o.now - 5 * H);
assert.ok(o.x.note > 9 && o.r.hours[M.best(o.w, o.r, all).i].storm, 'orage dans la journée');
assert.deepStrictEqual(M.lastRain(b.w, b.r, b.now), { days: 0, mm: 8 });
b = days({ rain: { 72: 8 } }); assert.deepStrictEqual(M.lastRain(b.w, b.r, b.now), { days: 3, mm: 8 });
b = days({}); assert.strictEqual(M.lastRain(b.w, b.r, b.now), null);
assert.strictEqual(M.sky(b.w, [b.i]), 'part');
for (const [o, want] of [[{ cloud: 5 }, 'clear'], [{ cloud: 95 }, 'cloud'], [{ rain: { 0: 2 } }, 'rain'], [{ rain: { 0: 2 }, code: 73 }, 'snow'], [{ code: 45 }, 'fog'], [{ code: 96 }, 'storm']]) { const d = days(o); assert.strictEqual(M.sky(d.w, [d.i]), want); }

// ----- réponses inattendues : rien plutôt qu'une note fausse -----
for (const bad of [null, {}, { error: true }, { hourly: {}, daily: {} }, { hourly: { time: [1, 2] }, daily: { time: [1], sunrise: [1], sunset: [1] } }]) assert.strictEqual(M.parse(bad), null);
assert.ok(M.url('47.13', '4.78').startsWith('https://api.open-meteo.com/v1/forecast?latitude=47.13&longitude=4.78&'));
console.log('meteo.js : ok');
