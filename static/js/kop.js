// Pratinjau kop surat di Administrasi Puskesmas: memperbarui kartu model saat isian berubah. Tanpa JavaScript halaman
// tetap berfungsi (pratinjau menampilkan isian tersimpan). Teks diisi lewat textContent, tidak pernah sebagai HTML.
(function () {
  var f = document.getElementById('kop-form');
  if (!f) { return; }
  var ASET = { kabupaten: '/static/img/lambang-kabupaten-kapuas.png', puskesmas: '/static/img/logo-puskesmas.svg' };
  var tersimpan = f.getAttribute('data-logo') || '';
  var baru = '';

  function nilai(n) { var e = f.elements[n]; return e ? String(e.value).trim() : ''; }
  function sumber(pilihan) {
    if (pilihan === 'unggah') {
      var hapus = f.elements.hapus_logo;
      return baru || (hapus && hapus.checked ? '' : tersimpan);
    }
    return ASET[pilihan] || '';
  }
  function teks(nama) {
    if (nama === 'kontak') {
      var k = [];
      if (nilai('telepon')) { k.push('Telp. ' + nilai('telepon')); }
      if (nilai('email')) { k.push('Email: ' + nilai('email')); }
      if (nilai('situs')) { k.push(nilai('situs')); }
      return k.join('  \u00b7  ');
    }
    if (nama === 'kode') {
      var cb = f.elements.tampil_kode;
      var kode = f.getAttribute('data-kode') || '';
      return cb && cb.checked && kode ? 'Kode Puskesmas ' + kode : '';
    }
    return nilai(nama);
  }
  function perbarui() {
    var el = f.querySelectorAll('[data-kop]');
    for (var i = 0; i < el.length; i++) {
      var t = teks(el[i].getAttribute('data-kop'));
      if (el[i].hasAttribute('data-up')) { t = t.toUpperCase(); }
      el[i].textContent = t;
      el[i].hidden = t === '';
    }
    var gambar = f.querySelectorAll('[data-kop-logo]');
    for (var j = 0; j < gambar.length; j++) {
      var s = sumber(nilai('logo_' + gambar[j].getAttribute('data-kop-logo')));
      if (s) { gambar[j].setAttribute('src', s); } else { gambar[j].removeAttribute('src'); }
      gambar[j].hidden = s === '';
    }
    var kartu = f.querySelectorAll('.kop-model-kartu');
    for (var m = 0; m < kartu.length; m++) {
      var r = kartu[m].querySelector('input[type="radio"]');
      kartu[m].classList.toggle('dipilih', !!(r && r.checked));
    }
  }

  var berkas = f.elements.logo;
  if (berkas) {
    berkas.addEventListener('change', function () {
      baru = '';
      var b = berkas.files && berkas.files[0];
      if (!b || !/^image\/(png|jpeg)$/.test(b.type)) { perbarui(); return; }
      var rd = new FileReader();
      rd.onload = function () { baru = String(rd.result); perbarui(); };
      rd.readAsDataURL(b);
    });
  }
  f.addEventListener('input', perbarui);
  f.addEventListener('change', perbarui);
  perbarui();
})();
