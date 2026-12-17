/* e-Pustu mode tanpa sinyal: kunjungan rumah dan kunjungan baru (AGENTS 1, 7.3, 11.8).
   - Mendaftarkan service worker agar halaman pencatatan tanpa sinyal tetap terbuka saat sinyal hilang.
   - Menyimpan daftar warga desa (nama, jenis kelamin, umur; kedaluwarsa 7 hari) dan antrean kunjungan rumah di IndexedDB.
   - Mengirim antrean ke /rme/pustu/sinkron; setiap catatan membawa client_mutation_id (UUID) sehingga kiriman ulang tidak
     menggandakan data. Validasi lengkap dilakukan server. Tanda tangan PIN dilakukan nakes setelah catatan terkirim. */
(function () {
  'use strict';
  if ('serviceWorker' in navigator) {
    navigator.serviceWorker.register('/rme/pustu/sw.js', { scope: '/rme/pustu/' }).catch(function () { /* sesi berakhir atau peramban lama */ });
  }
  // Keluar: daftar warga dihapus dari HP; antrean catatan tetap disimpan sampai terkirim oleh akun pemiliknya.
  document.addEventListener('submit', function (e) {
    var f = e.target;
    if (!f || !f.getAttribute || f.getAttribute('action') !== '/keluar' || !window.indexedDB || f.dataset.bersih === '1') { return; }
    e.preventDefault();
    var sudah = false;
    var lanjut = function () { if (sudah) { return; } sudah = true; f.dataset.bersih = '1'; f.submit(); };
    var req = indexedDB.open('e-pustu', 1);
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
    if (akar) { var p0 = document.getElementById('l-pesan'); p0.textContent = 'Peramban ini tidak mendukung penyimpanan tanpa sinyal. Pakai halaman biasa saat ada sinyal.'; p0.hidden = false; }
    return;
  }
  var pengguna = akar.getAttribute('data-pengguna');
  var desa = akar.getAttribute('data-desa');
  var $ = function (id) { return document.getElementById(id); };
  var data = null;   // daftar warga terunduh
  var pasien = null; // warga yang sedang dicatat
  var mode = 'rumah'; // 'rumah' atau 'kunjungan'
  var mengirim = false;

  function tampilPesan(teks) { var e = $('l-pesan'); e.textContent = teks; e.hidden = !teks; }
  function tampilOk(teks) { var e = $('l-ok'); e.textContent = teks; e.hidden = !teks; }

  /* ---------- IndexedDB ---------- */
  var dbJanji = new Promise(function (ok, gagal) {
    var req = indexedDB.open('e-pustu', 1);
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
  var kunciDaftar = function () { return pengguna + '|' + desa; };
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
  function opsi(sel, xs, kosong) {
    kosongkan(sel);
    if (kosong) { var o0 = el('option', '', kosong); o0.value = ''; sel.appendChild(o0); }
    xs.forEach(function (x) { var o = el('option', '', x.teks || x.nama); o.value = x.kode || x.id; sel.appendChild(o); });
  }
  function centang(wadah, xs, nama) {
    kosongkan(wadah);
    xs.forEach(function (x, i) {
      var lab = el('label', 'cek');
      var c = el('input'); c.type = 'checkbox'; c.name = nama; c.value = x.kode; c.id = 'l-' + nama + '-' + i;
      lab.appendChild(c); lab.appendChild(document.createTextNode(' ' + x.teks));
      wadah.appendChild(lab);
    });
  }
  function terpilih(nama) {
    return Array.prototype.map.call(document.querySelectorAll('input[name="' + nama + '"]:checked'), function (c) { return c.value; });
  }
  /* ---------- Daftar warga ---------- */
  function berlaku(d) { return d && new Date(d.kedaluwarsa).getTime() > Date.now(); }
  function tampilDaftar() {
    var st = $('l-status-daftar');
    if (!data) {
      st.textContent = 'Belum ada daftar warga di HP ini. Tekan Unduh saat ada sinyal.';
    } else if (!berlaku(data)) {
      st.textContent = 'Daftar warga sudah kedaluwarsa (' + tgl(data.kedaluwarsa) + '). Unduh ulang saat ada sinyal.';
    } else {
      st.textContent = data.pasien.length + ' warga Desa ' + data.desa + ', diunduh ' + tgl(data.dibuat) + ', berlaku sampai ' + tgl(data.kedaluwarsa) + '.';
    }
    $('l-catat').hidden = !berlaku(data);
    if (berlaku(data)) { tampilPasien(); }
  }
  function tampilPasien() {
    var q = $('l-cari').value.trim().toLowerCase();
    var ul = $('l-pasien');
    kosongkan(ul);
    var n = 0;
    data.pasien.forEach(function (s) {
      if ((q && s.nama.toLowerCase().indexOf(q) < 0) || n >= 30) { return; }
      n++;
      var li = el('li');
      var p = el('p');
      p.appendChild(el('strong', '', s.nama));
      p.appendChild(el('br'));
      p.appendChild(el('span', 'muted small', (s.jk === 'L' ? 'Laki-laki' : 'Perempuan') + ' · ' + s.umur));
      var b = el('button', 'btn btn-primary btn-sm', 'Kunjungan rumah');
      b.type = 'button';
      b.addEventListener('click', function () { bukaForm(s, 'rumah'); });
      var b2 = el('button', 'btn btn-outline btn-sm', 'Kunjungan baru');
      b2.type = 'button';
      b2.addEventListener('click', function () { bukaForm(s, 'kunjungan'); });
      li.appendChild(p); li.appendChild(b); li.appendChild(b2);
      ul.appendChild(li);
    });
    $('l-kosong').hidden = n > 0;
  }
  function unduh() {
    tampilPesan(''); tampilOk('');
    fetch('/rme/pustu/luring/data.json', { credentials: 'same-origin', headers: { 'X-Autosave': '1' } })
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
      .then(function () { tampilDaftar(); tampilOk('Daftar warga tersimpan di HP ini.'); })
      .catch(function (e) { tampilPesan(navigator.onLine === false ? 'Tidak ada sinyal. Unduh daftar saat ada sinyal.' : e.message); });
  }

  /* ---------- Formulir ---------- */
  function layananUntuk(s) {
    return data.layanan.filter(function (l) {
      return s.bulan < 0 || ((l.bulan_min < 0 || s.bulan >= l.bulan_min) && (l.bulan_maks < 0 || s.bulan <= l.bulan_maks));
    });
  }
  function bukaForm(s, m) {
    pasien = s; mode = m;
    $('l-h-form').textContent = (m === 'rumah' ? 'Kunjungan rumah · ' : 'Kunjungan baru · ') + s.nama;
    $('l-form-sub').textContent = (s.jk === 'L' ? 'Laki-laki' : 'Perempuan') + ' · ' + s.umur;
    opsi($('l-titik'), data.titik);
    $('l-titik-w').hidden = data.titik.length < 2;
    $('l-rumah-f').hidden = m !== 'rumah';
    $('l-kunj-f').hidden = m !== 'kunjungan';
    $('l-catatan-w').hidden = m !== 'rumah';
    if (m === 'rumah') {
      opsi($('l-alasan'), data.alasan, 'Pilih');
      centang($('l-kelompok'), data.kelompok, 'kelompok');
      centang($('l-kegiatan'), data.kegiatan, 'kegiatan');
      opsi($('l-hasil'), data.hasil, 'Pilih');
      opsi($('l-tindak'), data.tindak, 'Pilih');
      $('l-catatan').value = '';
    } else {
      opsi($('l-layanan'), layananUntuk(s).map(function (l) { return { kode: l.kode, teks: l.nama }; }), 'Pilih');
      $('l-penjamin').value = 'UMUM';
      Array.prototype.forEach.call(document.querySelectorAll('[data-vital]'), function (i) { i.value = ''; });
      $('l-keluhan').value = '';
    }
    $('l-err').hidden = true; $('l-bahaya').hidden = true;
    $('l-form').hidden = false; $('l-catat').hidden = true;
    $('l-h-form').scrollIntoView();
  }
  function tutupForm() { pasien = null; $('l-form').hidden = true; $('l-catat').hidden = !berlaku(data); }
  $('l-hasil').addEventListener('change', function () { $('l-bahaya').hidden = this.value !== 'TANDA_BAHAYA'; });
  $('l-isian').addEventListener('submit', function (e) {
    e.preventDefault();
    if (!pasien) { return; }
    var x = { id: uuid(), jenis: mode, oleh: pengguna, pasien: pasien.id, nama: pasien.nama, titik: $('l-titik').value,
      waktu: new Date().toISOString(), status: 'menunggu', pesan: '' };
    var kurang = [];
    if (mode === 'rumah') {
      x.alasan = $('l-alasan').value; x.kelompok = terpilih('kelompok'); x.kegiatan = terpilih('kegiatan');
      x.hasil = $('l-hasil').value; x.tindak = $('l-tindak').value; x.catatan = $('l-catatan').value.trim();
      if (!x.alasan) { kurang.push('alasan kunjungan'); }
      if (!x.kelompok.length) { kurang.push('kelompok sasaran'); }
      if (!x.kegiatan.length) { kurang.push('kegiatan'); }
      if (!x.hasil) { kurang.push('hasil kunjungan'); }
      if (!x.tindak) { kurang.push('tindak lanjut'); }
    } else {
      x.layanan = $('l-layanan').value; x.penjamin = $('l-penjamin').value; x.keluhan = $('l-keluhan').value.trim(); x.vital = {};
      Array.prototype.forEach.call(document.querySelectorAll('[data-vital]'), function (i) {
        if (i.value.trim()) { x.vital[i.getAttribute('data-vital')] = i.value.trim(); }
      });
      if (!x.layanan) { kurang.push('layanan'); }
    }
    var err = $('l-err');
    if (kurang.length) { err.textContent = 'Lengkapi: ' + kurang.join(', ') + '.'; err.hidden = false; return; }
    err.hidden = true;
    simpanAntrean(x).then(function () {
      if (navigator.vibrate) { navigator.vibrate(10); }
      tutupForm();
      tampilOk('Catatan ' + x.nama + ' tersimpan di HP. Akan dikirim saat ada sinyal.');
      tampilAntrean();
      kirim();
    }).catch(function () { tampilPesan('Catatan belum tersimpan di HP (memori penuh?). Isian masih di layar.'); });
  });
  $('l-batal').addEventListener('click', tutupForm);
  $('l-cari').addEventListener('input', tampilPasien);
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
        if (data) { p.appendChild(el('span', 'chip', ' ' + (x.jenis === 'kunjungan' ? 'Kunjungan baru' : 'Kunjungan rumah'))); }
        p.appendChild(el('br'));
        p.appendChild(el('span', 'muted small', tgl(x.waktu)));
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
      var badan = { catatan: kirimkan.map(function (x) {
        return { id: x.id, jenis: x.jenis || 'rumah', pasien: x.pasien, titik: x.titik, waktu: x.waktu, alasan: x.alasan, kelompok: x.kelompok,
          kegiatan: x.kegiatan, hasil: x.hasil, tindak: x.tindak, catatan: x.catatan, layanan: x.layanan, penjamin: x.penjamin,
          keluhan: x.keluhan, vital: x.vital };
      }) };
      return fetch('/rme/pustu/sinkron', { method: 'POST', credentials: 'same-origin',
        headers: { 'Content-Type': 'application/json', 'X-Autosave': '1' }, body: JSON.stringify(badan) })
        .then(function (r) {
          if (r.status === 401) { throw new Error('Sesi berakhir. Masuk kembali lalu buka halaman ini; antrean tetap tersimpan.'); }
          if (!r.ok) { throw new Error('Pengiriman belum berhasil. Antrean tetap tersimpan; coba lagi.'); }
          return r.json();
        })
        .then(function (j) {
          var kerja = [], diterima = 0;
          (j.hasil || []).forEach(function (h) {
            var x = null;
            kirimkan.forEach(function (y) { if (y.id === h.id) { x = y; } });
            if (!x) { return; }
            if (h.status === 'tersimpan' || h.status === 'sudah') {
              diterima++;
              kerja.push(hapusAntrean(x.id));
            } else if (h.status === 'ditolak') {
              x.status = 'ditolak'; x.pesan = h.pesan || 'Ditolak server.';
              kerja.push(simpanAntrean(x));
            }
          });
          return Promise.all(kerja).then(function () {
            if (diterima) { tampilOk(diterima + ' catatan terkirim. Buka Kunjungan hari ini di Pustu, lengkapi dan periksa isinya, lalu tanda tangani dengan PIN.'); }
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
