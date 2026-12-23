package gfk

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestUXNamaUnitSBBKURLQueryDanBantuan(t *testing.T) {
	b := siapkan(t)
	unit := b.lk.Units[0]
	code, _, h := b.post(t, "/gfk/sbbk", url.Values{"tujuan": {unit.ID}, "j_" + b.kfa: {"1"}})
	if code != http.StatusSeeOther {
		t.Fatalf("buat SBBK = %d", code)
	}
	u, err := url.Parse(h.Get("Location"))
	if err != nil {
		t.Fatalf("parse lokasi: %v", err)
	}
	nomor := u.Query().Get("nomor")
	encoded := url.QueryEscape(nomor)

	// Beranda & daftar SBBK harus menampilkan nama Puskesmas, tautan urlquery, dan tombol bantuan '?'.
	for _, path := range []string{"/gfk", "/gfk/sbbk"} {
		code, body, _ := b.get(t, path)
		if code != http.StatusOK {
			t.Fatalf("GET %s = %d", path, code)
		}
		if !strings.Contains(body, unit.Nama) {
			t.Errorf("%s tidak menampilkan nama Puskesmas %q", path, unit.Nama)
		}
		if !strings.Contains(body, "?nomor="+encoded) {
			t.Errorf("%s tidak memakai urlquery pada tautan nomor SBBK (want %q)", path, encoded)
		}
		if !strings.Contains(body, "Panduan alur kerja GFK") {
			t.Errorf("%s belum memuat panel bantuan kontekstual '?'", path)
		}
	}

	// Halaman cetak SBBK juga memakai urlquery pada tautan PDF.
	code, bodyCetak, _ := b.get(t, "/gfk/sbbk/cetak?nomor="+encoded)
	if code != http.StatusOK || !strings.Contains(bodyCetak, "/gfk/sbbk/pdf?nomor="+encoded) {
		t.Errorf("cetak SBBK tidak memakai urlquery untuk tautan PDF (code=%d)", code)
	}
}

func TestUXFilterDanPencarianStok(t *testing.T) {
	b := siapkan(t)
	now := b.lk.Now()
	totalAwal := len(b.s.Stok(apotek.UnitGFK))
	oleh := audit.Pelaku{UserID: "u-gfk", FacilityID: apotek.UnitGFK, Peran: PeranGFK}
	if _, err := b.s.Terima(context.Background(), apotek.PenerimaanStok{
		Unit: apotek.UnitGFK, KFA: "", Nama: "Salep Khusus Tanpa KFA", Batch: "KFAKOSONG1",
		ED: now.AddDate(0, 0, 20), Jumlah: 12, Sumber: "Lainnya", OlehNama: "GFK", IzinkanTanpaKFA: true,
	}, oleh); err != nil {
		t.Fatalf("Terima tanpa KFA: %v", err)
	}
	// Tambah 1 batch kedaluwarsa untuk menguji filter ed-lewat.
	jamLampau := now.AddDate(0, 0, -40)
	b.s.Now = func() time.Time { return jamLampau }
	if _, err := b.s.Terima(context.Background(), apotek.PenerimaanStok{
		Unit: apotek.UnitGFK, KFA: b.kfa, Nama: "Obat ED Uji", Batch: "EDLEWAT1",
		ED: jamLampau.AddDate(0, 0, 10), Jumlah: 5, Sumber: "Lainnya", OlehNama: "GFK",
	}, oleh); err != nil {
		t.Fatalf("Terima ED lampau: %v", err)
	}
	b.s.Now = b.lk.Now
	wantTotal := strconv.Itoa(totalAwal + 2)

	potongStok := func(html string) string {
		bagian, _, _ := strings.Cut(html, `id="h-mutasi"`)
		return bagian
	}

	// Filter perlu-kfa hanya menampilkan baris tanpa KFA, counter tetap total seluruh stok.
	code, body, _ := b.get(t, "/gfk/stok?filter=perlu-kfa")
	if code != http.StatusOK {
		t.Fatalf("GET filter=perlu-kfa = %d", code)
	}
	stokBody := potongStok(body)
	if !strings.Contains(stokBody, "Salep Khusus Tanpa KFA") || !strings.Contains(stokBody, "Perlu konfirmasi KFA (1)") || !strings.Contains(stokBody, "Semua ("+wantTotal+")") {
		t.Errorf("filter perlu-kfa tidak sesuai atau counter tidak konsisten (want Semua %s)", wantTotal)
	}
	if strings.Contains(stokBody, "EDLEWAT1") {
		t.Error("filter perlu-kfa seharusnya menyembunyikan baris ber-KFA resmi")
	}

	// Filter ed-dekat menampilkan batch ED <= 90 hari.
	code, bodyDekat, _ := b.get(t, "/gfk/stok?filter=ed-dekat")
	stokDekat := potongStok(bodyDekat)
	if code != http.StatusOK || !strings.Contains(stokDekat, "KFAKOSONG1") || !strings.Contains(stokDekat, "ED &le; 90 hari (1)") {
		t.Errorf("filter ed-dekat gagal menampilkan batch ED 20 hari (code=%d)", code)
	}

	// Filter ed-lewat hanya menampilkan batch yang sudah kedaluwarsa.
	code, bodyLewat, _ := b.get(t, "/gfk/stok?filter=ed-lewat")
	stokLewat := potongStok(bodyLewat)
	if code != http.StatusOK || !strings.Contains(stokLewat, "EDLEWAT1") || strings.Contains(stokLewat, "KFAKOSONG1") || !strings.Contains(stokLewat, "Kedaluwarsa (1)") {
		t.Errorf("filter ed-lewat tidak tepat (code=%d)", code)
	}

	// Filter tidak dikenal jatuh kembali ke Semua dan tetap menampilkan kedua batch.
	code, bodyAsal, _ := b.get(t, "/gfk/stok?filter=asal-tidak-sah")
	stokAsal := potongStok(bodyAsal)
	if code != http.StatusOK || !strings.Contains(stokAsal, "KFAKOSONG1") || !strings.Contains(stokAsal, "EDLEWAT1") {
		t.Errorf("filter tidak dikenal seharusnya fallback ke Semua (code=%d)", code)
	}

	// Pencarian q case-insensitive dan kombinasi filter.
	code, bodyCari, _ := b.get(t, "/gfk/stok?filter=perlu-kfa&q=salep+khusus")
	stokCari := potongStok(bodyCari)
	if code != http.StatusOK || !strings.Contains(stokCari, "KFAKOSONG1") || strings.Contains(stokCari, "EDLEWAT1") {
		t.Errorf("pencarian case-insensitive kombinasi filter gagal (code=%d)", code)
	}

	// Metakarakter regex dan payload XSS aman (tidak panic, ter-escape, empty state tenang).
	for _, q := range []string{".*(", "<script>alert(1)</script>"} {
		code, bodyAman, _ := b.get(t, "/gfk/stok?q="+url.QueryEscape(q))
		if code != http.StatusOK || !strings.Contains(bodyAman, "Tidak ada batch obat yang cocok") || !strings.Contains(bodyAman, "Reset filter") {
			t.Errorf("pencarian %q gagal menghasilkan empty state tenang (code=%d)", q, code)
		}
		if strings.Contains(bodyAman, "<script>alert(1)</script>") {
			t.Errorf("payload XSS %q tidak ter-escape", q)
		}
	}
}
