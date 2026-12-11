// Menerapkan tema tersimpan sebelum halaman digambar (mencegah kilatan tema).
(function () {
  try {
    var t = localStorage.getItem('rme-theme');
    if (t === 'light' || t === 'mixed' || t === 'dark') {
      document.documentElement.setAttribute('data-theme', t);
    }
    var d = localStorage.getItem('rme-density');
    if (d === 'padat' || d === 'nyaman') { document.documentElement.setAttribute('data-density', d); }
  } catch (e) { /* penyimpanan tidak tersedia */ }
  document.documentElement.classList.add('js');
})();
