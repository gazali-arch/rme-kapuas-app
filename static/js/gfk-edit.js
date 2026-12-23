/* Edit cepat stok obat dengan klik 2x pada sel/baris bertanda [data-edit-cepat] (bebas skrip inline CSP). */
(function () {
  document.addEventListener('dblclick', function (e) {
    var baris = e.target.closest ? e.target.closest('[data-edit-cepat]') : null;
    if (!baris) return;
    if (e.target.closest('input, select, textarea, button, a, summary')) return;
    var details = baris.querySelector('details.stok-aksi');
    if (!details) return;
    details.open = true;
    var input = details.querySelector('[data-edit-fokus]') || details.querySelector('input[name="nama"]');
    if (input) {
      input.focus();
      if (input.select) input.select();
    }
  });
  document.addEventListener('keydown', function (e) {
    if (e.key !== 'Escape') return;
    var details = e.target.closest ? e.target.closest('details.stok-aksi[open]') : null;
    if (details) details.open = false;
  });
  document.addEventListener('click', function (e) {
    var tombol = e.target.closest ? e.target.closest('[data-toggle-rekap]') : null;
    if (!tombol) return;
    var panel = document.querySelectorAll('details[data-lipat-rekap]');
    if (!panel.length) return;
    e.preventDefault();
    var mode = tombol.getAttribute('data-toggle-rekap');
    var buka = mode === 'buka';
    for (var i = 0; i < panel.length; i++) {
      panel[i].open = buka;
    }
    tombol.setAttribute('data-toggle-rekap', buka ? 'tutup' : 'buka');
    tombol.textContent = buka ? 'Sembunyikan semua rincian' : 'Tampilkan semua rincian';
  });
})();
