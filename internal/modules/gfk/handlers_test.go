package gfk

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/manajemen"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/publicportal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

type bengkel struct {
	h   *Handler
	s   *apotek.Store
	lk  *loket.Store
	mux http.Handler
	kfa string
}

func siapkan(t *testing.T) bengkel {
	t.Helper()
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("loket.NewStore: %v", err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	farmasi := apotek.NewStore(rajal.NewStore(lk, cat))
	if farmasi.Param, err = apotek.MuatParameterLPLPO(rmekapuas.Assets); err != nil {
		t.Fatalf("parameter LPLPO: %v", err)
	}
	funcs := publicportal.Funcs(rmekapuas.Assets)
	for _, f := range []map[string]any{loket.Funcs(), rajal.Funcs(), ranap.Funcs(), manajemen.Funcs()} {
		for k, v := range f {
			funcs[k] = v
		}
	}
	funcs["persen"] = laporan.TeksPersen
	funcs["menuAtas"] = workspace.MenuAtas
	funcs["izin"] = workspace.Boleh
	rend, err := web.NewRenderer(rmekapuas.Assets, funcs)
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env = "staging"
	h := New(cfg, rend, farmasi, lk)
	mux := http.NewServeMux()
	h.Routes(mux)
	return bengkel{h: h, s: farmasi, lk: lk, mux: mux, kfa: cat.KFAPaket()[0]}
}

func (b bengkel) get(t *testing.T, path string) (int, string, http.Header) {
	t.Helper()
	w := httptest.NewRecorder()
	b.mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w.Code, w.Body.String(), w.Header()
}

func (b bengkel) post(t *testing.T, path string, f url.Values) (int, string, http.Header) {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(f.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	b.mux.ServeHTTP(w, r)
	return w.Code, w.Body.String(), w.Header()
}

func (b bengkel) stokGFK() int {
	n := 0
	for _, x := range b.s.Stok(apotek.UnitGFK) {
		if x.KFA == b.kfa {
			n += x.Jumlah
		}
	}
	return n
}

func (b bengkel) stokPkm(unit string) int {
	n := 0
	for _, x := range b.s.Stok(unit) {
		if x.KFA == b.kfa {
			n += x.Jumlah
		}
	}
	return n
}

func TestHalamanTerbuka(t *testing.T) {
	b := siapkan(t)
	for _, path := range []string{"/gfk", "/gfk/stok", "/gfk/stok/terima", "/gfk/stok/terima?q=paracetamol", "/gfk/stok/terima?kfa=" + b.kfa,
		"/gfk/lplpo", "/gfk/lplpo?bulan=2000-01", "/gfk/lplpo/pkm-mantangai", "/gfk/sbbk", "/gfk/sbbk?tujuan=pkm-mantangai"} {
		if code, body, _ := b.get(t, path); code != http.StatusOK || strings.Contains(body, "Terjadi gangguan") {
			t.Errorf("GET %s = %d", path, code)
		}
	}
	for _, path := range []string{"/gfk/lplpo/pkm-tidak-ada", "/gfk/sbbk/cetak?nomor=SBBK/GFK/1999/0001", "/gfk/sbbk/cetak"} {
		if code, _, _ := b.get(t, path); code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, code)
		}
	}
	// Rekap LPLPO memuat seluruh Puskesmas.
	_, body, _ := b.get(t, "/gfk/lplpo")
	for _, u := range b.lk.Units {
		if !strings.Contains(body, u.Nama) {
			t.Errorf("rekap LPLPO tidak memuat %s", u.Nama)
		}
	}
}

func TestSBBKAlurHTTP(t *testing.T) {
	b := siapkan(t)
	const tujuan = "pkm-palingkau"
	awalGFK, awalPkm := b.stokGFK(), b.stokPkm(tujuan)
	if awalGFK < 10 {
		t.Fatalf("stok contoh GFK terlalu kecil: %d", awalGFK)
	}
	code, body, h := b.post(t, "/gfk/sbbk", url.Values{"tujuan": {tujuan}, "j_" + b.kfa: {"10"}})
	if code != http.StatusSeeOther || !strings.HasPrefix(h.Get("Location"), "/gfk/sbbk/cetak?nomor=") {
		t.Fatalf("buat SBBK = %d %q %s", code, h.Get("Location"), body)
	}
	if b.stokGFK() != awalGFK-10 || b.stokPkm(tujuan) != awalPkm+10 {
		t.Errorf("stok GFK %d (want %d), Puskesmas %d (want %d)", b.stokGFK(), awalGFK-10, b.stokPkm(tujuan), awalPkm+10)
	}
	code, body, _ = b.get(t, h.Get("Location"))
	if code != http.StatusOK || !strings.Contains(body, "Surat Bukti Barang Keluar") || !strings.Contains(body, "SBBK/GFK/") || !strings.Contains(body, "Puskesmas Palingkau") {
		t.Errorf("cetak SBBK = %d", code)
	}
	_, body, _ = b.get(t, "/gfk/sbbk")
	if !strings.Contains(body, "SBBK/GFK/") {
		t.Error("daftar SBBK harus memuat SBBK baru")
	}
	// Galat: tidak mengubah stok.
	sebelumGFK, sebelumPkm := b.stokGFK(), b.stokPkm(tujuan)
	for nama, f := range map[string]struct {
		form url.Values
		want string
	}{
		"tujuan kosong":    {url.Values{"j_" + b.kfa: {"1"}}, "Pilih Puskesmas tujuan"},
		"tanpa jumlah":     {url.Values{"tujuan": {tujuan}, "j_" + b.kfa: {""}}, "minimal satu obat"},
		"jumlah bukan":     {url.Values{"tujuan": {tujuan}, "j_" + b.kfa: {"abc"}}, "1 sampai 100.000"},
		"jumlah di atas":   {url.Values{"tujuan": {tujuan}, "j_" + b.kfa: {"100001"}}, "1 sampai 100.000"},
		"stok kurang":      {url.Values{"tujuan": {tujuan}, "j_" + b.kfa: {strconv.Itoa(sebelumGFK + 1)}}, "Stok GFK tidak cukup"},
		"puskesmas asing":  {url.Values{"tujuan": {"pkm-gaib"}, "j_" + b.kfa: {"1"}}, "Pilih Puskesmas tujuan"},
		"obat tak dikenal": {url.Values{"tujuan": {tujuan}, "j_00000000": {"1"}}, "Stok GFK tidak cukup"},
	} {
		code, body, _ := b.post(t, "/gfk/sbbk", f.form)
		if code != http.StatusUnprocessableEntity || !strings.Contains(body, f.want) {
			t.Errorf("%s = %d, harus 422 dengan %q", nama, code, f.want)
		}
	}
	if b.stokGFK() != sebelumGFK || b.stokPkm(tujuan) != sebelumPkm {
		t.Error("galat tidak boleh mengubah stok")
	}
}

func TestTerimaDanKoreksiHTTP(t *testing.T) {
	b := siapkan(t)
	ed := b.lk.Now().AddDate(1, 0, 0).Format("2006-01-02")
	awal := b.stokGFK()
	code, _, h := b.post(t, "/gfk/stok/terima", url.Values{"kfa": {b.kfa}, "batch": {"uji-1"}, "ed": {ed}, "jumlah": {"250"}, "sumber": {"Pengadaan BLUD"}, "dokumen": {"FKT-1"}})
	if code != http.StatusSeeOther || h.Get("Location") != "/gfk/stok?ok=terima" || b.stokGFK() != awal+250 {
		t.Fatalf("terima = %d %q stok %d (want %d)", code, h.Get("Location"), b.stokGFK(), awal+250)
	}
	// Kedaluwarsa, batch salah, jumlah di luar batas: ditolak tanpa mengubah stok.
	kemarin := b.lk.Now().AddDate(0, 0, -1).Format("2006-01-02")
	for nama, f := range map[string]url.Values{
		"ED lewat":     {"kfa": {b.kfa}, "batch": {"UJI-2"}, "ed": {kemarin}, "jumlah": {"1"}, "sumber": {"Hibah/program"}},
		"batch salah":  {"kfa": {b.kfa}, "batch": {"!!"}, "ed": {ed}, "jumlah": {"1"}, "sumber": {"Hibah/program"}},
		"jumlah nol":   {"kfa": {b.kfa}, "batch": {"UJI-3"}, "ed": {ed}, "jumlah": {"0"}, "sumber": {"Hibah/program"}},
		"jumlah besar": {"kfa": {b.kfa}, "batch": {"UJI-3"}, "ed": {ed}, "jumlah": {"100001"}, "sumber": {"Hibah/program"}},
		"tanpa sumber": {"kfa": {b.kfa}, "batch": {"UJI-3"}, "ed": {ed}, "jumlah": {"1"}},
		"tanpa obat":   {"kfa": {""}, "batch": {"UJI-3"}, "ed": {ed}, "jumlah": {"1"}, "sumber": {"Hibah/program"}},
	} {
		if code, _, _ := b.post(t, "/gfk/stok/terima", f); code != http.StatusUnprocessableEntity {
			t.Errorf("%s = %d, want 422", nama, code)
		}
	}
	if b.stokGFK() != awal+250 {
		t.Errorf("penolakan mengubah stok: %d", b.stokGFK())
	}
	// Koreksi stok opname pada batch yang baru diterima.
	var id int64
	for _, x := range b.s.Stok(apotek.UnitGFK) {
		if x.Batch == "UJI-1" {
			id = x.ID
		}
	}
	if code, _, _ := b.post(t, "/gfk/stok/"+strconv.FormatInt(id, 10)+"/koreksi", url.Values{"jenis": {"KOREKSI"}, "fisik": {"240"}, "alasan": {"stok opname"}}); code != http.StatusSeeOther || b.stokGFK() != awal+240 {
		t.Errorf("koreksi = %d stok %d (want %d)", code, b.stokGFK(), awal+240)
	}
	if code, body, _ := b.post(t, "/gfk/stok/"+strconv.FormatInt(id, 10)+"/koreksi", url.Values{"jenis": {"KOREKSI"}, "fisik": {"x"}, "alasan": {"stok opname"}}); code != http.StatusUnprocessableEntity || !strings.Contains(body, "Jumlah fisik harus") {
		t.Errorf("koreksi tak sah = %d", code)
	}
	// Radar: batch contoh kedaluwarsa tidak dikirim dan tidak dihitung di ringkasan SBBK.
	if _, body, _ := b.get(t, "/gfk"); !strings.Contains(body, "Radar kedaluwarsa") {
		t.Error("beranda GFK harus memuat radar kedaluwarsa")
	}
}

// Pembukaan halaman GFK tercatat di jejak aktivitas (VIEW); jalur 404 unit asing tidak mencemari jejak.
func TestAuditLihatHalamanGFK(t *testing.T) {
	b := siapkan(t)
	for _, path := range []string{"/gfk", "/gfk/stok", "/gfk/stok/terima", "/gfk/lplpo", "/gfk/lplpo/pkm-mantangai", "/gfk/sbbk"} {
		if code, _, _ := b.get(t, path); code != http.StatusOK {
			t.Fatalf("GET %s = %d", path, code)
		}
	}
	if code, _, _ := b.get(t, "/gfk/lplpo/unit-tidak-ada-uji-audit"); code != http.StatusNotFound {
		t.Fatalf("GET unit asing = %d, want 404", code)
	}
	var semua []string
	for _, a := range b.lk.Jejak("", 100) {
		semua = append(semua, a.Aksi+" "+a.Target)
	}
	jejak := strings.Join(semua, "\n")
	for _, want := range []string{
		"VIEW beranda GFK",
		"VIEW stok pusat GFK",
		"VIEW formulir terima obat GFK",
		"VIEW rekap LPLPO GFK",
		"VIEW LPLPO satu Puskesmas GFK pkm-mantangai",
		"VIEW daftar SBBK GFK",
	} {
		if !strings.Contains(jejak, want) {
			t.Errorf("jejak tidak memuat %q", want)
		}
	}
	if strings.Contains(jejak, "unit-tidak-ada-uji-audit") {
		t.Error("jejak tidak boleh mencatat ID unit yang tidak ada (404)")
	}
}

// Pesan sukses ?ok=1&nomor=... hanya tampil bila SBBK tersebut benar-benar tercatat.
func TestSBBKPesanSuksesTidakDipalsukan(t *testing.T) {
	b := siapkan(t)
	code, body, _ := b.get(t, "/gfk/sbbk?ok=1&nomor=SBBK/PALSU/9999/0001")
	if code != http.StatusOK {
		t.Fatalf("GET palsu = %d", code)
	}
	if strings.Contains(body, "SBBK/PALSU/9999/0001 tersimpan") {
		t.Error("nomor SBBK palsu tidak boleh menampilkan pesan sukses")
	}
	code, _, h := b.post(t, "/gfk/sbbk", url.Values{"tujuan": {"pkm-mantangai"}, "j_" + b.kfa: {"1"}})
	if code != http.StatusSeeOther {
		t.Fatalf("buat SBBK = %d", code)
	}
	u, err := url.Parse(h.Get("Location"))
	if err != nil {
		t.Fatalf("parse redirect: %v", err)
	}
	nomor := u.Query().Get("nomor")
	code, body, _ = b.get(t, "/gfk/sbbk?ok=1&nomor="+url.QueryEscape(nomor))
	if code != http.StatusOK || !strings.Contains(body, "SBBK "+nomor+" tersimpan") {
		t.Errorf("nomor SBBK sah %q harus menampilkan pesan sukses (code=%d)", nomor, code)
	}
}
