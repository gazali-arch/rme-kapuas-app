/* e-Posyandu mode tanpa sinyal (AGENTS 1, 7.3, 11.8).
   - Mendaftarkan service worker agar halaman pencatatan tanpa sinyal tetap terbuka saat sinyal hilang.
   - Menyimpan daftar sasaran (kolom minimum, kedaluwarsa 7 hari) dan antrean catatan di IndexedDB.
   - Mengirim antrean ke /rme/posyandu/sinkron; setiap catatan membawa client_mutation_id (UUID) sehingga kiriman
     ulang tidak menggandakan data. Penilaian dihitung server, bukan di peramban. */
(function () {
  'use strict';
  if ('serviceWorker' in navigator) {
    navigator.serviceWorker.register('/rme/posyandu/sw.js', { scope: '/rme/posyandu/' }).catch(function () { /* sesi berakhir atau peramban lama */ });
  }
  // Keluar: daftar sasaran dihapus dari HP; antrean catatan tetap disimpan sampai terkirim oleh akun pemiliknya.
  // Dijalankan saat formulir keluar dikirim (kotak konfirmasi di tempat atau halaman /rme/keluar).
  document.addEventListener('submit', function (e) {
    var f = e.target;
    if (!f || !f.getAttribute || f.getAttribute('action') !== '/keluar' || !window.indexedDB || f.dataset.bersih === '1') { return; }
    e.preventDefault();
    var sudah = false;
    var lanjut = function () { if (sudah) { return; } sudah = true; f.dataset.bersih = '1'; f.submit(); };
    var req = indexedDB.open('e-posyandu', 1);
    req.onupgradeneeded = function () {
      req.result.createObjectStore('daftar');
      req.result.createObjectStore('antrean', { keyPath: 'id' });
    };
    req.onsuccess = function () {
      try {
        var t = req.result.transaction('daftar', 'readwrite');
        t.objectStore('daftar').clear();
        t.oncomplete = lanjut; t.onerror = lanjut;
      } catch (err) { lanjut(); }
    };
    req.onerror = lanjut;
    setTimeout(lanjut, 1500);
  });
  var akar = document.getElementById('luring');
  if (!akar || !window.indexedDB) {
    if (akar) { tampilPesan('Peramban ini tidak mendukung penyimpanan tanpa sinyal. Pakai halaman biasa saat ada sinyal.'); }
    return;
  }
  var pengguna = akar.getAttribute('data-pengguna');
  var posyandu = akar.getAttribute('data-posyandu');
  var $ = function (id) { return document.getElementById(id); };
  var data = null;   // daftar sasaran terunduh
  var kelompok = ''; // kelompok terpilih
  var sasaran = null;
  var mengirim = false;

  function tampilPesan(teks) {
    var el = document.getElementById('l-pesan');
    if (el) { el.textContent = teks; el.hidden = !teks; }
  }
  function tampilOk(teks) {
    var el = $('l-ok');
    el.textContent = teks; el.hidden = !teks;
  }

  /* ---------- IndexedDB ---------- */
  var dbJanji = new Promise(function (ok, gagal) {
    var req = indexedDB.open('e-posyandu', 1);
    req.onupgradeneeded = function () {
      var db = req.result;
      if (!db.objectStoreNames.contains('daftar')) { db.createObjectStore('daftar'); }
      if (!db.objectStoreNames.contains('antrean')) { db.createObjectStore('antrean', { keyPath: 'id' }); }
    };
    req.onsuccess = function () { ok(req.result); };
    req.onerror = function () { gagal(req.error); };
  });
  function tx(store, mode, kerja) {
    return dbJanji.then(function (db) {
      return new Promise(function (ok, gagal) {
        var t = db.transaction(store, mode);
        var hasil = kerja(t.objectStore(store));
        t.oncomplete = function () { ok(hasil && hasil.result !== undefined ? hasil.result : undefined); };
        t.onerror = function () { gagal(t.error); };
      });
    });
  }
  var kunciDaftar = function () { return pengguna + '|' + posyandu; };
  function bacaDaftar() { return tx('daftar', 'readonly', function (s) { return s.get(kunciDaftar()); }); }
  function simpanDaftar(d) { return tx('daftar', 'readwrite', function (s) { s.put(d, kunciDaftar()); }); }
  function semuaAntrean() {
    return tx('antrean', 'readonly', function (s) { return s.getAll(); }).then(function (xs) {
      return (xs || []).filter(function (x) { return x.oleh === pengguna; })
        .sort(function (a, b) { return a.waktu < b.waktu ? -1 : 1; });
    });
  }
  function simpanAntrean(x) { return tx('antrean', 'readwrite', function (s) { s.put(x); }); }
  function hapusAntrean(id) { return tx('antrean', 'readwrite', function (s) { s.delete(id); }); }

  function uuid() {
    if (window.crypto && crypto.randomUUID) { return crypto.randomUUID(); }
    var b = new Uint8Array(16);
    crypto.getRandomValues(b);
    b[6] = (b[6] & 15) | 64; b[8] = (b[8] & 63) | 128;
    var h = Array.prototype.map.call(b, function (x) { return ('0' + x.toString(16)).slice(-2); }).join('');
    return h.slice(0, 8) + '-' + h.slice(8, 12) + '-' + h.slice(12, 16) + '-' + h.slice(16, 20) + '-' + h.slice(20);
  }
  function tgl(iso) {
    var d = new Date(iso);
    var bln = ['Jan', 'Feb', 'Mar', 'Apr', 'Mei', 'Jun', 'Jul', 'Agu', 'Sep', 'Okt', 'Nov', 'Des'];
    return d.getDate() + ' ' + bln[d.getMonth()] + ' ' + d.getFullYear() + ', ' + ('0' + d.getHours()).slice(-2) + '.' + ('0' + d.getMinutes()).slice(-2);
  }
  function el(tag, kelas, teks) {
    var e = document.createElement(tag);
    if (kelas) { e.className = kelas; }
    if (teks !== undefined) { e.textContent = teks; }
    return e;
  }
  function kosongkan(e) { while (e.firstChild) { e.removeChild(e.firstChild); } }

  /* ---------- Daftar sasaran ---------- */
  function berlaku(d) { return d && new Date(d.kedaluwarsa).getTime() > Date.now(); }
  function tampilDaftar() {
    var st = $('l-status-daftar');
    if (!data) {
      st.textContent = 'Belum ada daftar sasaran di HP ini. Tekan Unduh saat ada sinyal.';
    } else if (!berlaku(data)) {
      st.textContent = 'Daftar sasaran sudah kedaluwarsa (' + tgl(data.kedaluwarsa) + '). Unduh ulang saat ada sinyal.';
    } else {
      st.textContent = data.sasaran.length + ' sasaran ' + data.posyandu + ', diunduh ' + tgl(data.dibuat) + ', berlaku sampai ' + tgl(data.kedaluwarsa) + '.';
    }
    $('l-catat').hidden = !berlaku(data);
    if (berlaku(data)) { tampilKelompok(); }
    tampilKunjungan();
  }
  function tampilKunjungan() {
    var ul = $('l-kr-isi');
    kosongkan(ul);
    var xs = berlaku(data) && data.kunjungan ? data.kunjungan : [];
    xs.forEach(function (k) {
      var li = el('li');
      var p = el('p');
      p.appendChild(el('strong', '', k.nama));
      p.appendChild(el('br'));
      p.appendChild(el('span', 'muted small', k.alamat));
      p.appendChild(el('br'));
      p.appendChild(el('span', 'chip', k.tindakan));
      li.appendChild(p);
      ul.appendChild(li);
    });
    $('l-kr').hidden = xs.length === 0;
  }
  function unduh() {
    tampilPesan(''); tampilOk('');
    fetch('/rme/posyandu/luring/data.json', { credentials: 'same-origin', headers: { 'X-Autosave': '1' } })
      .then(function (r) {
        if (r.status === 401) { throw new Error('Sesi berakhir. Masuk kembali, lalu unduh ulang.'); }
        if (!r.ok) { throw new Error('Daftar belum dapat diunduh. Coba lagi.'); }
        return r.json();
      })
      .then(function (d) {
        if (d.pengguna !== pengguna) { throw new Error('Daftar ini bukan untuk akun yang sedang masuk. Muat ulang halaman.'); }
        data = d;
        return simpanDaftar(d);
      })
      .then(function () { tampilDaftar(); tampilOk('Daftar sasaran tersimpan di HP ini.'); })
      .catch(function (e) { tampilPesan(navigator.onLine === false ? 'Tidak ada sinyal. Unduh daftar saat ada sinyal.' : e.message); });
  }

  function namaKelompok(kode) {
    for (var i = 0; i < data.kelompok.length; i++) { if (data.kelompok[i].kode === kode) { return data.kelompok[i]; } }
    return null;
  }
  function tampilKelompok() {
    var wadah = $('l-kelompok');
    kosongkan(wadah);
    data.kelompok.forEach(function (k) {
      var b = el('button', 'pos-tombol' + (k.kode === kelompok ? ' aktif' : ''));
      b.type = 'button';
      b.appendChild(el('strong', '', k.nama));
      b.addEventListener('click', function () { kelompok = k.kode; tampilKelompok(); tampilSasaran(); $('l-cari').focus(); });
      wadah.appendChild(b);
    });
    $('l-pilih').hidden = !kelompok;
  }
  function tampilSasaran() {
    var q = $('l-cari').value.trim().toLowerCase();
    var ul = $('l-sasaran');
    kosongkan(ul);
    var n = 0;
    data.sasaran.forEach(function (s) {
      if (s.kelompok.indexOf(kelompok) < 0 || (q && s.nama.toLowerCase().indexOf(q) < 0) || n >= 30) { return; }
      n++;
      var li = el('li');
      var p = el('p');
      p.appendChild(el('strong', '', s.nama));
      p.appendChild(el('br'));
      p.appendChild(el('span', 'muted small', (s.jk === 'L' ? 'Laki-laki' : 'Perempuan') + ' · ' + s.umur));
      var b = el('button', 'btn btn-primary btn-sm', 'Catat');
      b.type = 'button';
      b.addEventListener('click', function () { bukaForm(s); });
      li.appendChild(p); li.appendChild(b);
      ul.appendChild(li);
    });
    $('l-kosong').hidden = n > 0;
  }

  /* ---------- Formulir ---------- */
  function bukaForm(s) {
    sasaran = s;
    var k = namaKelompok(kelompok);
    $('l-h-form').textContent = k.nama + ' · ' + s.nama;
    $('l-form-sub').textContent = (s.jk === 'L' ? 'Laki-laki' : 'Perempuan') + ' · ' + s.umur;
    var wadah = $('l-kolom');
    kosongkan(wadah);
    k.isian.forEach(function (x) {
      if (x.jk !== 'semua' && x.jk !== s.jk) { return; }
      var f = el('div', 'field');
      var lab = el('label', 'form-label', x.label + (x.satuan ? ' (' + x.satuan + ')' : '') + (x.wajib ? ' *' : ''));
      lab.htmlFor = 'l-i-' + x.kode;
      f.appendChild(lab);
      var inp;
      if (x.jenis === 'pilihan') {
        inp = el('select', 'form-select');
        inp.appendChild(el('option', '', 'Tidak diisi')).value = '';
        x.pilihan.forEach(function (p) { inp.appendChild(el('option', '', p)).value = p; });
      } else {
        inp = el('input', 'form-input mono input-sedang');
        inp.inputMode = x.jenis === 'bulat' ? 'numeric' : 'decimal';
        inp.autocomplete = 'off';
      }
      inp.id = 'l-i-' + x.kode;
      inp.name = x.kode;
      f.appendChild(inp);
      var err = el('p', 'field-err');
      err.hidden = true;
      err.id = 'l-e-' + x.kode;
      f.appendChild(err);
      wadah.appendChild(f);
    });
    $('l-form').hidden = false;
    $('l-catat').hidden = true;
    $('l-h-form').scrollIntoView();
  }
  function tutupForm() { sasaran = null; $('l-form').hidden = true; $('l-catat').hidden = !berlaku(data); }

  // Pemeriksaan ringan di HP (kolom wajib dan angka); pemeriksaan lengkap tetap di server saat dikirim.
  function angka(v) { return /^\d+([.,]\d)?$/.test(v) ? parseFloat(v.replace(',', '.')) : NaN; }
  function periksa(k, isian) {
    var ok = true;
    k.isian.forEach(function (x) {
      if (x.jk !== 'semua' && x.jk !== sasaran.jk) { return; }
      var e = $('l-e-' + x.kode);
      var v = isian[x.kode] || '';
      var pesan = '';
      if (!v && x.wajib) { pesan = x.label + ' wajib diisi.'; }
      if (v && x.jenis !== 'pilihan') {
        var n = x.jenis === 'bulat' ? (/^\d+$/.test(v) ? parseInt(v, 10) : NaN) : angka(v);
        var min = angka(x.min), maks = angka(x.maks);
        if (isNaN(n) || n < min || n > maks) { pesan = x.label + ' harus angka ' + x.min + '–' + x.maks + ' ' + (x.satuan || '') + '.'; }
      }
      e.textContent = pesan; e.hidden = !pesan;
      var inp = $('l-i-' + x.kode);
      if (pesan) { inp.setAttribute('aria-invalid', 'true'); ok = false; } else { inp.removeAttribute('aria-invalid'); }
    });
    var s = isian.td_sis || '', d = isian.td_dia || '';
    if ((s === '') !== (d === '') && $('l-e-td_dia')) {
      $('l-e-td_dia').textContent = 'Isi tekanan darah sistolik dan diastolik sekaligus, atau kosongkan keduanya.';
      $('l-e-td_dia').hidden = false; ok = false;
    }
    return ok;
  }
  $('l-isian').addEventListener('submit', function (e) {
    e.preventDefault();
    if (!sasaran) { return; }
    var k = namaKelompok(kelompok);
    var isian = {};
    Array.prototype.forEach.call($('l-isian').elements, function (f) {
      if (f.name && f.value.trim()) { isian[f.name] = f.value.trim(); }
    });
    if (!periksa(k, isian)) { return; }
    var x = { id: uuid(), oleh: pengguna, posyandu: posyandu, pasien: sasaran.id, nama: sasaran.nama, kelompok: kelompok,
      waktu: new Date().toISOString(), isian: isian, status: 'menunggu', pesan: '' };
    simpanAntrean(x).then(function () {
      if (navigator.vibrate) { navigator.vibrate(10); }
      tutupForm();
      tampilOk('Catatan ' + x.nama + ' tersimpan di HP. Akan dikirim saat ada sinyal.');
      tampilAntrean();
      kirim();
    }).catch(function () { tampilPesan('Catatan belum tersimpan di HP (memori penuh?). Isian masih di layar.'); });
  });
  $('l-batal').addEventListener('click', tutupForm);
  $('l-cari').addEventListener('input', tampilSasaran);
  $('l-unduh').addEventListener('click', unduh);

  /* ---------- Antrean dan pengiriman ---------- */
  function tampilAntrean() {
    return semuaAntrean().then(function (xs) {
      var ul = $('l-antrean');
      kosongkan(ul);
      var nunggu = 0;
      xs.forEach(function (x) {
        if (x.status !== 'ditolak') { nunggu++; }
        var li = el('li');
        var p = el('p');
        p.appendChild(el('strong', '', x.nama));
        p.appendChild(el('span', 'chip', ' ' + ((data && namaKelompok(x.kelompok)) ? namaKelompok(x.kelompok).nama : x.kelompok)));
        p.appendChild(el('br'));
        p.appendChild(el('span', 'muted small', tgl(x.waktu) + (x.isian.bb ? ' · BB ' + x.isian.bb + ' kg' : '')));
        if (x.pesan) { p.appendChild(el('br')); p.appendChild(el('span', 'small', x.pesan)); }
        li.appendChild(p);
        if (x.status === 'ditolak') {
          var b = el('button', 'btn btn-ghost btn-sm', 'Hapus dari HP');
          b.type = 'button';
          b.addEventListener('click', function () {
            if (window.confirm('Hapus catatan ' + x.nama + ' yang ditolak dari HP ini?')) { hapusAntrean(x.id).then(tampilAntrean); }
          });
          li.appendChild(el('span', 'chip st-no', 'Ditolak'));
          li.appendChild(b);
        } else {
          li.appendChild(el('span', 'chip st-wait', 'Belum terkirim'));
        }
        ul.appendChild(li);
      });
      $('l-status-antrean').textContent = xs.length ? nunggu + ' catatan menunggu dikirim' + (xs.length > nunggu ? ', ' + (xs.length - nunggu) + ' ditolak.' : '.') : 'Antrean kosong. Semua catatan sudah terkirim.';
      $('l-kirim').disabled = nunggu === 0;
      return nunggu;
    });
  }
  function kirim() {
    if (mengirim || navigator.onLine === false) { return; }
    semuaAntrean().then(function (xs) {
      var kirimkan = xs.filter(function (x) { return x.status !== 'ditolak'; }).slice(0, 100);
      if (!kirimkan.length) { return null; }
      mengirim = true;
      var badan = { catatan: kirimkan.map(function (x) { return { id: x.id, pasien: x.pasien, kelompok: x.kelompok, waktu: x.waktu, isian: x.isian }; }) };
      return fetch('/rme/posyandu/sinkron', { method: 'POST', credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json', 'X-Autosave': '1' }, body: JSON.stringify(badan) })
        .then(function (r) {
          if (r.status === 401) { throw new Error('Sesi berakhir. Masuk kembali lalu buka halaman ini; antrean tetap tersimpan.'); }
          if (!r.ok) { throw new Error('Pengiriman belum berhasil. Antrean tetap tersimpan; coba lagi.'); }
          return r.json();
        })
        .then(function (j) {
          var kerja = [], diterima = 0, rujuk = 0;
          (j.hasil || []).forEach(function (h) {
            var x = null;
            kirimkan.forEach(function (y) { if (y.id === h.id) { x = y; } });
            if (!x) { return; }
            if (h.status === 'tersimpan' || h.status === 'sudah') {
              diterima++; if (h.rujuk) { rujuk++; }
              kerja.push(hapusAntrean(x.id));
            } else if (h.status === 'ditolak') {
              x.status = 'ditolak'; x.pesan = h.pesan || 'Ditolak server.';
              kerja.push(simpanAntrean(x));
            }
          });
          return Promise.all(kerja).then(function () {
            if (diterima) {
              tampilOk(diterima + ' catatan terkirim' + (rujuk ? '; ' + rujuk + ' perlu dirujuk ke nakes. Lihat di Tercatat hari ini.' : '.'));
            }
          });
        });
    }).catch(function (e) { tampilPesan(e.message); })
      .then(function () { mengirim = false; return tampilAntrean(); });
  }
  $('l-kirim').addEventListener('click', kirim);
  window.addEventListener('online', kirim);

  bacaDaftar().then(function (d) { data = d || null; tampilDaftar(); return tampilAntrean(); })
    .then(function (n) { if (n) { kirim(); } })
    .catch(function () { tampilPesan('Penyimpanan HP tidak dapat dibuka.'); });
}());
