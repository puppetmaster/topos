/* Service worker du topo : lecture hors ligne, sans dépendance. Généré par « topo build » :
   VERSION (empreinte du contenu du build) et FILES (fichiers préchargés, relatifs à ce fichier)
   sont remplacés à la publication ; un nouveau build change VERSION, donc le cache. */
'use strict';
const VERSION = '__VERSION__';
const FILES = __FILES__;
const BASE = new URL('./', self.location).href;
// préfixe propre à ce dossier : plusieurs topos peuvent partager une origine (GitHub Pages)
const PREFIX = 'topo:' + new URL(BASE).pathname + ':';
const CACHE = PREFIX + VERSION;

self.addEventListener('install', function (e) {
  e.waitUntil(
    caches.open(CACHE)
      .then(function (c) {
        // cache: 'reload' : contenu frais du serveur, pas celui du cache HTTP du navigateur
        return c.addAll(FILES.map(function (f) { return new Request(new URL(f, BASE), { cache: 'reload' }); }));
      })
      .then(function () { return self.skipWaiting(); })
  );
});

self.addEventListener('activate', function (e) {
  e.waitUntil(
    caches.keys()
      .then(function (ks) {
        return Promise.all(ks.filter(function (k) { return k.indexOf(PREFIX) === 0 && k !== CACHE; })
          .map(function (k) { return caches.delete(k); }));
      })
      .then(function () { return self.clients.claim(); })
  );
});

var esc = function (s) { return s.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'); };

// image absente (variante non préchargée) hors ligne : une autre taille de la même image
function sibling(cache, url) {
  var m = /^(.*\/images\/.+)-\d+\.jpg$/.exec(url.pathname);
  if (!m) return Promise.resolve(null);
  var re = new RegExp('^' + esc(m[1]) + '-\\d+\\.jpg$');
  return cache.keys().then(function (ks) {
    var k = ks.filter(function (r) { return re.test(new URL(r.url).pathname); })[0];
    return k ? cache.match(k) : null;
  });
}

function handle(req, url) {
  return caches.open(CACHE).then(function (cache) {
    return cache.match(req, { ignoreSearch: true }).then(function (hit) {
      if (!hit && url.pathname.slice(-1) === '/') return cache.match(new URL('index.html', url));
      return hit;
    }).then(function (hit) {
      if (hit) return hit;
      return fetch(req).then(function (res) {
        // une image vue en ligne (autre taille) reste disponible ensuite
        if (res.ok && /\/images\/[^/]+\.jpg$/.test(url.pathname)) cache.put(req, res.clone());
        return res;
      }).catch(function () {
        return sibling(cache, url).then(function (alt) {
          if (alt) return alt;
          if (req.mode === 'navigate') return cache.match(new URL('index.html', BASE));
          return Response.error();
        });
      });
    });
  });
}

self.addEventListener('fetch', function (e) {
  var req = e.request;
  if (req.method !== 'GET') return;
  var url = new URL(req.url);
  if (url.origin !== self.location.origin || url.href.indexOf(BASE) !== 0) return;
  e.respondWith(handle(req, url));
});
