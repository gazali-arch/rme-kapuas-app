package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/dokumen"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

// registriPalsu menggantikan tabel dokumen_terbit di uji tanpa database. Perilakunya mengikuti SQL: Daftarkan idempoten
// per kode dan status SAH hanya bergeser ke DIBATALKAN/DIGANTI; UbahStatus berlaku untuk semua kode satu dokumen.
type registriPalsu struct {
	mu         sync.Mutex
	baris      map[string]*dokumen.Terdaftar
	gagalTulis bool
	gagalBaca  bool
	gagalUbah  bool
	tulis      int
}

func (r *registriPalsu) Daftarkan(_ context.Context, rg dokumen.Ringkasan, terbit time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.gagalTulis {
		return errors.New("registri palsu: gagal tulis")
	}
	r.tulis++
	if r.baris == nil {
		r.baris = map[string]*dokumen.Terdaftar{}
	}
	if x, ada := r.baris[rg.Info.Kode]; ada {
		if x.Status == dokumen.StatusSah && rg.Status != "" && rg.Status != dokumen.StatusSah {
			x.Status, x.Info.Status = rg.Status, rg.Status
		}
		return nil
	}
	if rg.Status == "" {
		rg.Status = dokumen.StatusSah
	}
	rg.Info.Status = rg.Status
	r.baris[rg.Info.Kode] = &dokumen.Terdaftar{Ringkasan: rg, Terbit: terbit}
	return nil
}

func (r *registriPalsu) CariKode(_ context.Context, kode string) (dokumen.Terdaftar, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.gagalBaca {
		return dokumen.Terdaftar{}, false, errors.New("registri palsu: gagal baca")
	}
	x, ada := r.baris[kode]
	if !ada {
		return dokumen.Terdaftar{}, false, nil
	}
	return *x, true, nil
}

func (r *registriPalsu) UbahStatus(_ context.Context, jenis, nomor, unit, status, alasan string, _ time.Time) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.gagalUbah {
		return 0, errors.New("registri palsu: gagal ubah status")
	}
	var n int64
	for _, x := range r.baris {
		if x.Jenis == jenis && x.Info.Nomor == nomor && x.Unit == unit && x.Status == dokumen.StatusSah {
			x.Status, x.Info.Status, x.Alasan = status, status, alasan
			n++
		}
	}
	return n, nil
}

func (r *registriPalsu) ambil(t *testing.T, kode string) dokumen.Terdaftar {
	t.Helper()
	r.mu.Lock()
	defer r.mu.Unlock()
	x, ada := r.baris[kode]
	if !ada {
		t.Fatalf("registri tidak memuat kode %s", kode)
	}
	return *x
}

func (r *registriPalsu) atur(gagalTulis, gagalBaca, gagalUbah bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gagalTulis, r.gagalBaca, r.gagalUbah = gagalTulis, gagalBaca, gagalUbah
}

func (r *registriPalsu) jumlah() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.baris)
}

func pasangRegistri(t *testing.T) *registriPalsu {
	t.Helper()
	r := &registriPalsu{}
	registriUji = r
	t.Cleanup(func() { registriUji = nil })
	return r
}

// bayarUji membayar kunjungan di kasir dan mengembalikan nomor kuitansi.
func bayarUji(t *testing.T, lk *klien, vid string) string {
	t.Helper()
	if code, b := lk.post(t, "/rme/loket/kasir/"+vid+"/item", url.Values{"kode": {"A.3"}, "qty": {"1"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("tambah rincian = %d %.200s", code, b)
	}
	if code, b := lk.post(t, "/rme/loket/kasir/"+vid+"/bayar", url.Values{"metode": {"Tunai"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("bayar = %d %.200s", code, b)
	}
	_, html, _ := lk.get(t, "/rme/loket/kuitansi/"+vid, nil)
	no := regexp.MustCompile(`KW/MANTANGAI/\d{4}/\d{2}/\d{4}`).FindString(html)
	if no == "" {
		t.Fatal("kuitansi tanpa nomor")
	}
	return no
}

// Cetak kuitansi mendaftarkan ringkasan publik ke registri; pembatalan menandainya DIBATALKAN dan halaman verifikasi
// publik tetap menemukannya (sebelumnya kuitansi batal "tidak ditemukan"). Akses yang ditolak tidak mendaftarkan apa pun.
func TestRegistriQRKuitansiDicetakDanDibatalkan(t *testing.T) {
	typstPalsu(t)
	reg := pasangRegistri(t)
	srv := testServer(t)
	vid, dok := selesaikanUji(t, srv, "P-0009", "J06.9")
	lk := masuk(t, srv, "loket1")
	lk.get(t, "/rme/unit?u=pkm-mantangai", nil)
	no := bayarUji(t, lk, vid)
	pdfPath := "/rme/loket/kuitansi/" + vid + "/pdf"

	// Jalur gagal: peran lain 403 dan lintas Puskesmas 404, tanpa baris registri.
	if code, _, _ := unduhPDF(t, dok, pdfPath); code != http.StatusForbidden {
		t.Errorf("dokter mengunduh kuitansi = %d, want 403", code)
	}
	lk.get(t, "/rme/unit?u=pkm-palingkau", nil)
	if code, _, _ := unduhPDF(t, lk, pdfPath); code != http.StatusNotFound {
		t.Errorf("kuitansi lintas Puskesmas = %d, want 404", code)
	}
	if reg.jumlah() != 0 {
		t.Fatalf("akses yang ditolak mendaftarkan %d baris", reg.jumlah())
	}
	lk.get(t, "/rme/unit?u=pkm-mantangai", nil)

	if code, pdf, _ := unduhPDF(t, lk, pdfPath); code != http.StatusOK || !strings.HasPrefix(pdf, "%PDF") {
		t.Fatalf("PDF kuitansi = %d", code)
	}
	pen := kodePen(t)
	kode := pen.Kode(dokumen.JenisKuitansi, no)
	row := reg.ambil(t, kode)
	if row.Jenis != dokumen.JenisKuitansi || row.Unit != "pkm-mantangai" || row.Info.Nomor != no || row.Status != dokumen.StatusSah ||
		!row.Info.SidikSah || !strings.Contains(row.Info.NamaSamar, "*") {
		t.Errorf("baris registri = %+v", row)
	}
	// Cetak ulang tidak menggandakan baris.
	unduhPDF(t, lk, pdfPath)
	if reg.jumlah() != 1 {
		t.Errorf("setelah cetak ulang ada %d baris, want 1", reg.jumlah())
	}

	tm := tamu(t, srv)
	if _, page, _ := tm.get(t, "/public/verify-qr/"+kode, nil); !strings.Contains(page, "Dokumen sah") {
		t.Error("kuitansi terdaftar harus sah")
	}

	alasan := "Kasir salah memilih rincian tarif Budi Santoso"
	// Registri tidak dapat ditandai: pembatalan ditolak (gagal-tertutup), kuitansi tetap lunas dan tetap sah.
	reg.atur(false, false, true)
	if code, body := lk.post(t, "/rme/loket/kasir/"+vid+"/batal", url.Values{"alasan": {alasan}, "konfirmasi": {"ya"}}, nil); code != http.StatusUnprocessableEntity ||
		!strings.Contains(body, "registri verifikasi QR") {
		t.Fatalf("batal saat registri gagal ubah = %d %.300s", code, body)
	}
	if code, _, _ := unduhPDF(t, lk, pdfPath); code != http.StatusOK {
		t.Errorf("kuitansi setelah pembatalan ditolak = %d, want 200 (masih lunas)", code)
	}
	if got := reg.ambil(t, kode); got.Status != dokumen.StatusSah {
		t.Errorf("status registri setelah pembatalan ditolak = %q, want SAH", got.Status)
	}
	reg.atur(false, false, false)
	if code, body := lk.post(t, "/rme/loket/kasir/"+vid+"/batal", url.Values{"alasan": {alasan}, "konfirmasi": {"ya"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("batalkan kuitansi = %d %.200s", code, body)
	}
	// Registri hanya memuat alasan baku, bukan alasan bebas petugas (bisa memuat nama).
	if got := reg.ambil(t, kode); got.Status != dokumen.StatusDibatalkan || got.Alasan != dokumen.AlasanKuitansiBatal || strings.Contains(got.Alasan, "Budi") {
		t.Errorf("setelah batal: status %q alasan %q", got.Status, got.Alasan)
	}
	code, page, _ := tm.get(t, "/public/verify-qr/"+kode, nil)
	if code != http.StatusOK || !strings.Contains(page, "Dokumen dibatalkan") || strings.Contains(page, "Dokumen sah") {
		t.Errorf("verifikasi kuitansi batal = %d, halaman: %.300s", code, page)
	}
	_, hasil, _ := tm.get(t, "/public/cek-qr?kode="+kode, nil)
	if strings.Contains(hasil, "Dokumen sah") {
		t.Error("cek cepat QR menampilkan kuitansi batal sebagai sah")
	}
}

// Registri gagal ditulis: cetak ditolak (gagal-tertutup) dan tidak ada PDF; setelah pulih, cetak berhasil.
func TestRegistriQRGagalTulisMenolakCetak(t *testing.T) {
	typstPalsu(t)
	reg := pasangRegistri(t)
	srv := testServer(t)
	vid, _ := selesaikanUji(t, srv, "P-0009", "J06.9")
	lk := masuk(t, srv, "loket1")
	lk.get(t, "/rme/unit?u=pkm-mantangai", nil)
	bayarUji(t, lk, vid)
	pdfPath := "/rme/loket/kuitansi/" + vid + "/pdf"

	reg.atur(true, false, false)
	code, body, h := unduhPDF(t, lk, pdfPath)
	if code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "pdf=gagal") || strings.HasPrefix(body, "%PDF") {
		t.Fatalf("cetak saat registri gagal tulis = %d ke %q", code, h.Get("Location"))
	}
	if reg.jumlah() != 0 {
		t.Errorf("registri berisi %d baris setelah tulis gagal", reg.jumlah())
	}
	// Halaman asal menyebut kegagalannya, bukan diam.
	if _, halaman, _ := lk.get(t, h.Get("Location"), nil); !strings.Contains(halaman, "PDF resmi belum berhasil dibuat") {
		t.Errorf("halaman kuitansi tidak menyebut kegagalan cetak: %.300s", halaman)
	}
	reg.atur(false, false, false)
	if code, pdf, _ := unduhPDF(t, lk, pdfPath); code != http.StatusOK || !strings.HasPrefix(pdf, "%PDF") {
		t.Errorf("cetak setelah registri pulih = %d", code)
	}
}

// Registri tidak terbaca: halaman publik menyebut gangguan (503), bukan "tidak ditemukan", termasuk saat PIN dikirim.
func TestRegistriQRGagalBacaBukanTidakDitemukan(t *testing.T) {
	reg := pasangRegistri(t)
	srv := testServer(t)
	kode := kodePen(t).Kode(dokumen.JenisKuitansi, "KW/MANTANGAI/2026/12/0001")
	reg.atur(false, true, false)
	tm := tamu(t, srv)
	code, page, _ := tm.get(t, "/public/verify-qr/"+kode, nil)
	if code != http.StatusServiceUnavailable || !strings.Contains(page, "terganggu") || strings.Contains(page, "tidak ditemukan") {
		t.Errorf("GET verifikasi saat registri gagal baca = %d: %.300s", code, page)
	}
	code, page = tm.post(t, "/public/verify-qr/"+kode, url.Values{"pin": {"1234"}}, nil)
	if code != http.StatusServiceUnavailable || !strings.Contains(page, "terganggu") {
		t.Errorf("POST PIN saat registri gagal baca = %d: %.300s", code, page)
	}
	_, hasil, _ := tm.get(t, "/public/cek-qr?kode="+kode, nil)
	if !strings.Contains(hasil, "terganggu") || strings.Contains(hasil, "Kode tidak ditemukan") {
		t.Errorf("cek cepat saat registri gagal baca: %.300s", hasil)
	}
}

// Dokumen yang hanya ada di registri (di luar jendela memori) tetap terverifikasi; rincian pasca-PIN belum tersedia daring.
func TestRegistriQRDokumenLuarJendela(t *testing.T) {
	reg := pasangRegistri(t)
	srv := testServer(t)
	pen := kodePen(t)
	const no = "KW/MANTANGAI/2026/01/0001"
	kode := pen.Kode(dokumen.JenisKuitansi, no)
	if err := reg.Daftarkan(context.Background(), dokumen.Ringkasan{Jenis: dokumen.JenisKuitansi, Unit: "pkm-mantangai", Info: dokumen.Info{
		Kode: kode, Jenis: "Kuitansi Retribusi", Nomor: no, Faskes: "Puskesmas Mantangai", NamaSamar: "B*** S***", Ditandatangani: true,
		SidikSah: true, Penandatangan: "Kasir Puskesmas Mantangai", Peran: "kasir"}}, time.Now()); err != nil {
		t.Fatal(err)
	}
	tm := tamu(t, srv)
	code, page, _ := tm.get(t, "/public/verify-qr/"+kode, nil)
	if code != http.StatusOK || !strings.Contains(page, "Dokumen sah") || !strings.Contains(page, no) || !strings.Contains(page, "B*** S***") {
		t.Fatalf("verifikasi dokumen di registri = %d: %.400s", code, page)
	}
	_, page = tm.post(t, "/public/verify-qr/"+kode, url.Values{"pin": {"0000"}}, nil)
	if !strings.Contains(page, "PIN tidak sesuai") {
		t.Errorf("PIN salah: %.300s", page)
	}
	_, page = tm.post(t, "/public/verify-qr/"+kode, url.Values{"pin": {pen.PIN(dokumen.JenisKuitansi, no)}}, nil)
	if !strings.Contains(page, "Rincian tidak tersedia daring, hubungi Puskesmas penerbit.") || strings.Contains(page, "Total") {
		t.Errorf("PIN benar untuk dokumen di luar jendela: %.400s", page)
	}
	// Kode lain yang tidak terdaftar tetap tidak ditemukan.
	if code, _, _ := tm.get(t, "/public/verify-qr/"+pen.Kode(dokumen.JenisKuitansi, "KW/LAIN/0001"), nil); code != http.StatusNotFound {
		t.Errorf("kode tidak terdaftar = %d, want 404", code)
	}
}

// SBBK: cetak mendaftarkan, gagal tulis menolak cetak, koreksi menandai DIBATALKAN, dan koreksi ditolak (gagal-tertutup)
// selama registri tidak dapat ditandai. Peran lain tetap 403.
func TestRegistriQRSBBK(t *testing.T) {
	typstPalsu(t)
	reg := pasangRegistri(t)
	srv := testServer(t)
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	gk := masuk(t, srv, "gfk1")
	code, _, h := gk.do(t, gk.tahan, http.MethodPost, "/gfk/sbbk", url.Values{"tujuan": {"pkm-mantangai"}, "j_" + cat.KFAPaket()[0]: {"5"}}, nil)
	if code != http.StatusSeeOther {
		t.Fatalf("buat SBBK = %d", code)
	}
	cetak := h.Get("Location")
	lokasi, err := url.Parse(cetak)
	nomor := ""
	if err == nil {
		nomor = lokasi.Query().Get("nomor")
	}
	if !strings.HasPrefix(nomor, "SBBK/GFK/") {
		t.Fatalf("lokasi cetak %q", cetak)
	}
	pdf := "/gfk/sbbk/pdf?nomor=" + url.QueryEscape(nomor)
	kode := kodePen(t).Kode(dokumen.JenisSBBK, nomor)

	if code, _, _ := unduhPDF(t, masuk(t, srv, "apoteker1"), pdf); code != http.StatusForbidden {
		t.Errorf("apoteker mengunduh SBBK = %d, want 403", code)
	}
	reg.atur(true, false, false)
	if code, _, hh := unduhPDF(t, gk, pdf); code != http.StatusSeeOther || !strings.Contains(hh.Get("Location"), "pdf=gagal") || reg.jumlah() != 0 {
		t.Fatalf("cetak SBBK saat registri gagal tulis = %d ke %q, baris %d", code, hh.Get("Location"), reg.jumlah())
	}
	reg.atur(false, false, false)
	if code, body, _ := unduhPDF(t, gk, pdf); code != http.StatusOK || !strings.HasPrefix(body, "%PDF") {
		t.Fatalf("cetak SBBK = %d", code)
	}
	if row := reg.ambil(t, kode); row.Jenis != dokumen.JenisSBBK || row.Unit != "gfk-kapuas" || row.Info.Nomor != nomor || row.Status != dokumen.StatusSah {
		t.Fatalf("baris SBBK = %+v", row)
	}

	reg.atur(false, false, true)
	if code, body := gk.post(t, "/gfk/sbbk/koreksi", url.Values{"nomor": {nomor}, "alasan": {"Salah tujuan pengiriman"}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "gangguan") {
		t.Fatalf("koreksi saat registri gagal ubah = %d %.200s", code, body)
	}
	if row := reg.ambil(t, kode); row.Status != dokumen.StatusSah {
		t.Errorf("status registri setelah koreksi ditolak = %q", row.Status)
	}
	reg.atur(false, false, false)
	if code, body := gk.post(t, "/gfk/sbbk/koreksi", url.Values{"nomor": {nomor}, "alasan": {"Salah tujuan pengiriman"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("koreksi = %d %.200s", code, body)
	}
	if row := reg.ambil(t, kode); row.Status != dokumen.StatusDibatalkan || row.Alasan != dokumen.AlasanSBBKDikoreksi {
		t.Errorf("status registri setelah koreksi = %q alasan %q", row.Status, row.Alasan)
	}
	if _, page, _ := tamu(t, srv).get(t, "/public/verify-qr/"+kode, nil); !strings.Contains(page, "Dokumen dibatalkan") {
		t.Errorf("verifikasi SBBK terkoreksi: %.300s", page)
	}
}
