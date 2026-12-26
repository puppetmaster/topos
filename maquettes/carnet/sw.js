// Hors ligne : tout est mis en cache à la première visite. Réseau d'abord (la maquette change souvent), cache sinon.
'use strict';
const CACHE = 'carnet-maquette-1';
const FICHIERS = ['./', 'index.html', 'carnet.css', 'carnet.js', 'manifest.webmanifest', 'icon-192.png', 'icon-512.png',
  'polices/Kalam-Bold.woff2', 'polices/Kalam-Regular.woff2', 'polices/OpenSans-Regular.woff2', 'polices/OpenSans-Bold.woff2',
  'demo/topo.json', 'demo/mur-echauffement-main-1600.jpg', 'demo/pilier-vigie-main-1200.jpg'];

self.addEventListener('install', e => e.waitUntil(
  caches.open(CACHE).then(c => c.addAll(FICHIERS)).then(() => self.skipWaiting())));
self.addEventListener('activate', e => e.waitUntil(
  caches.keys().then(ks => Promise.all(ks.filter(k => k.startsWith('carnet-maquette-') && k !== CACHE).map(k => caches.delete(k))))
    .then(() => self.clients.claim())));
self.addEventListener('fetch', e => {
  if (e.request.method !== 'GET' || new URL(e.request.url).origin !== location.origin) return;
  e.respondWith(caches.open(CACHE).then(c => fetch(e.request, { signal: AbortSignal.timeout(3000) })
    .then(r => { if (r.ok) c.put(e.request, r.clone()); return r; })
    .catch(() => c.match(e.request, { ignoreSearch: true }).then(r => r || Response.error()))));
});
