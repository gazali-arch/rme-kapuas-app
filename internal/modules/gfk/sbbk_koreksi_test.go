package gfk

import (
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestHTTPSBBKKoreksiDanValidasi(t *testing.T) {
	b := siapkan(t)
	gfkAwal := b.stokGFK()

	code, _, h := b.post(t, "/gfk/sbbk", url.Values{"tujuan": {"pkm-mantangai"}, "j_" + b.kfa: {"15"}})
	if code != http.StatusSeeOther {
		t.Fatalf("buat SBBK = %d", code)
	}
	u, err := url.Parse(h.Get("Location"))
	if err != nil {
		t.Fatalf("parse lokasi: %v", err)
	}
	nomor := u.Query().Get("nomor")

	// Nomor SBBK palsu -> 404.
	if code, _, _ := b.post(t, "/gfk/sbbk/koreksi", url.Values{"nomor": {"SBBK/PALSU/9999/0001"}, "alasan": {"alasan valid"}}); code != http.StatusNotFound {
		t.Errorf("koreksi nomor palsu = %d, want 404", code)
	}
	// Alasan terlalu pendek -> 422, panel tetap terbuka dan alasan tetap terisi.
	if code, body, _ := b.post(t, "/gfk/sbbk/koreksi", url.Values{"nomor": {nomor}, "alasan": {"ab"}}); code != http.StatusUnprocessableEntity ||
		!strings.Contains(body, "minimal 5 huruf") ||
		!strings.Contains(body, `value="ab"`) ||
		!strings.Contains(body, `class="stok-aksi no-print" open`) {
		t.Errorf("koreksi alasan pendek = %d, want 422 dengan alasan ab dan panel open", code)
	}
	// Koreksi sah -> 303 & stok GFK kembali utuh.
	code, _, h = b.post(t, "/gfk/sbbk/koreksi", url.Values{"nomor": {nomor}, "alasan": {"salah pilih puskesmas tujuan"}})
	if code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "ok=koreksi") {
		t.Fatalf("koreksi sah = %d %q", code, h.Get("Location"))
	}
	if b.stokGFK() != gfkAwal {
		t.Errorf("stok GFK setelah koreksi = %d, want %d", b.stokGFK(), gfkAwal)
	}
	// Halaman cetak menampilkan status dikoreksi dan bebas data pasien.
	code, bodyCetak, _ := b.get(t, h.Get("Location"))
	if code != http.StatusOK ||
		!strings.Contains(bodyCetak, "DIBATALKAN / DIKOREKSI") ||
		!strings.Contains(bodyCetak, "telah dikoreksi / dibatalkan") ||
		!strings.Contains(bodyCetak, "SBBK-KOR/GFK/") ||
		!strings.Contains(bodyCetak, "salinan PDF ber-QR menyimpan arsip SBBK asli") {
		t.Errorf("halaman cetak sesudah koreksi tidak sesuai (code=%d)", code)
	}
	for _, terlarang := range []string{"NIK", "No. RM", "Diagnosis", "SOAP"} {
		if strings.Contains(bodyCetak, terlarang) {
			t.Errorf("halaman cetak koreksi memuat %q", terlarang)
		}
	}
	// Daftar SBBK menampilkan chip Dikoreksi.
	code, bodyDaftar, _ := b.get(t, "/gfk/sbbk")
	if code != http.StatusOK || !strings.Contains(bodyDaftar, "Dikoreksi") {
		t.Errorf("daftar SBBK belum menampilkan chip Dikoreksi (code=%d)", code)
	}
	// Koreksi ulang SBBK sama -> 422.
	if code, body, _ := b.post(t, "/gfk/sbbk/koreksi", url.Values{"nomor": {nomor}, "alasan": {"coba koreksi ulang"}}); code != http.StatusUnprocessableEntity || !strings.Contains(body, "sudah pernah dikoreksi") {
		t.Errorf("koreksi ulang = %d, want 422", code)
	}
	// pesanKoreksiSBBK memetakan ErrBatasJumlah ke kalimat ramah pengguna.
	msg := pesanKoreksiSBBK(apotek.ErrBatasJumlah)
	if strings.Contains(msg, "karena gangguan") {
		t.Errorf("pesanKoreksiSBBK(ErrBatasJumlah) tidak boleh pesan umum: %q", msg)
	}
}
