/* Service worker e-Posyandu (mode tanpa sinyal, AGENTS 1). Hanya menyimpan kerangka halaman pencatatan tanpa sinyal
   dan berkas statis. Data sasaran dan antrean catatan disimpan di IndexedDB oleh posyandu-luring.js, bukan di sini. */
'use strict';
var VERSI = 'e-posyandu-v1';
var HALAMAN = '/rme/posyandu/luring';
var KERANGKA = [HALAMAN, '/static/css/app.css', '/static/js/app.js', '/static/js/theme-init.js',
  '/static/js/posyandu-luring.js', '/static/img/logo-puskesmas.svg'];

function simpan(cache, jalur) {
  return fetch(jalur, { credentials: 'same-origin', cache: 'no-store' })
    .then(function (r) { if (r.ok && !r.redirected) { return cache.put(jalur, r); } return null; })
    .catch(function () { return null; });
}

self.addEventListener('install', function (e) {
  e.waitUntil(caches.open(VERSI)
    .then(function (c) { return Promise.all(KERANGKA.map(function (j) { return simpan(c, j); })); })
    .then(function () { return self.skipWaiting(); }));
});

self.addEventListener('activate', function (e) {
  e.waitUntil(caches.keys()
    .then(function (ks) { return Promise.all(ks.filter(function (k) { return k !== VERSI; }).map(function (k) { return caches.delete(k); })); })
    .then(function () { return self.clients.claim(); }));
});

self.addEventListener('fetch', function (e) {
  var req = e.request;
  if (req.method !== 'GET') { return; }
  var url = new URL(req.url);
  if (url.origin !== self.location.origin) { return; }
  var jalur = url.pathname;
  var kerangka = KERANGKA.indexOf(jalur) >= 0;
  var halamanPosyandu = req.mode === 'navigate' && (jalur === '/rme/posyandu' || jalur.indexOf('/rme/posyandu/') === 0);
  if (!kerangka && !halamanPosyandu) { return; }
  // Jaringan lebih dulu (data selalu terbaru); tanpa sinyal memakai salinan. Halaman e-Posyandu lain yang tidak
  // tersimpan dialihkan ke halaman pencatatan tanpa sinyal.
  e.respondWith(fetch(req).then(function (r) {
    if (kerangka && r.ok && !r.redirected) {
      var salin = r.clone();
      caches.open(VERSI).then(function (c) { return c.put(jalur, salin); });
    }
    return r;
  }).catch(function () {
    return caches.match(kerangka ? jalur : HALAMAN).then(function (r) {
      return r || new Response('Tidak ada sinyal dan halaman belum tersimpan di HP ini.', { status: 503, headers: { 'Content-Type': 'text/plain; charset=utf-8' } });
    });
  }));
});
