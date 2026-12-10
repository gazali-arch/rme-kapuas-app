// Menerapkan tema tersimpan sebelum halaman digambar (mencegah kilatan tema).
(function () {
  try {
    var t = localStorage.getItem('rme-theme');
    if (t === 'light' || t === 'mixed' || t === 'dark') {
      document.documentElement.setAttribute('data-theme', t);
    }
  } catch (e) { /* penyimpanan tidak tersedia */ }
})();
