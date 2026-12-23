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
})();
