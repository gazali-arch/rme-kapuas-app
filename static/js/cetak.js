// Halaman cetak thermal: tombol Cetak membuka dialog cetak peramban. Pada kiosk, Chrome dijalankan dengan
// --kiosk-printing sehingga langsung tercetak tanpa dialog (AGENTS 1).
document.addEventListener('click', function (e) {
  var t = e.target.closest ? e.target.closest('[data-print]') : null;
  if (t) { e.preventDefault(); window.print(); }
});
