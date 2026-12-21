package dinkes

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/integrations/satusehat"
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

// tutupUji menjawab status tutup buku menurut ID Puskesmas dan mencatat periode serta waktu yang diminta.
type tutupUji struct {
	status     map[string]string
	awal, saat time.Time
}

func (t *tutupUji) StatusPeriode(_ context.Context, u loket.Unit, awal, now time.Time) laporan.Kunci {
	t.awal, t.saat = awal, now
	if s, ok := t.status[u.ID]; ok {
		return laporan.Kunci{Status: s, Oleh: "Petugas Uji", Waktu: now}
	}
	return laporan.Kunci{Status: laporan.StatusDraft}
}

// antreanUji menjawab jumlah antrean per Puskesmas.
type antreanUji map[string]map[string]int

func (a antreanUji) Ringkas(unit string) map[string]int { return a[unit] }

func siapkan(t *testing.T) (*Handler, *loket.Store, http.Handler) {
	t.Helper()
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("loket.NewStore: %v", err)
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
	h := New(cfg, rend, lk)
	mux := http.NewServeMux()
	h.Routes(mux)
	return h, lk, mux
}

func ambil(t *testing.T, mux http.Handler, path string) (int, string) {
	t.Helper()
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w.Code, w.Body.String()
}

// TestBulanDipilih: bulan di dalam jendela dipakai apa adanya; di luar jendela (di bawah, di atas) dan nilai tidak
// sah memakai bulan lalu.
func TestBulanDipilih(t *testing.T) {
	now := time.Date(2027, 3, 15, 10, 0, 0, 0, loket.WIB)
	tests := []struct{ q, want string }{
		{"", "2027-02"},        // bawaan: bulan lalu
		{"2027-03", "2027-03"}, // tepat batas atas (bulan berjalan)
		{"2027-04", "2027-02"}, // di atas batas: bulan depan tidak sah
		{"2027-01", "2027-01"}, // tepat batas bawah jendela
		{"2026-12", "2027-02"}, // di bawah batas jendela
		{"bukan-bulan", "2027-02"},
		{"2027-13", "2027-02"},
	}
	for _, tc := range tests {
		if got := bulanDipilih(tc.q, now).Format("2006-01"); got != tc.want {
			t.Errorf("bulanDipilih(%q) = %s, want %s", tc.q, got, tc.want)
		}
	}
	if p := pilihanBulan(now); len(p) != laporan.JendelaBulan || p[0].Nilai != "2027-03" || p[len(p)-1].Nilai != "2027-01" {
		t.Errorf("pilihanBulan = %+v", p)
	}
}

func TestSusunTutup(t *testing.T) {
	h, lk, _ := siapkan(t)
	awal := time.Date(2027, 2, 1, 0, 0, 0, 0, loket.WIB)
	now := time.Date(2027, 3, 6, 0, 0, 1, 0, loket.WIB)
	if len(lk.Units) == 0 {
		t.Fatal("daftar Puskesmas kosong")
	}
	// Tanpa sumber: semua draf, tidak panik.
	baris, rg := h.susunTutup(context.Background(), awal, now)
	if len(baris) != len(lk.Units) || rg.Draf != len(lk.Units) || rg.Disahkan != 0 || rg.Otomatis != 0 {
		t.Errorf("tanpa sumber: %d baris, %+v", len(baris), rg)
	}
	sumber := &tutupUji{status: map[string]string{
		lk.Units[0].ID: laporan.StatusDisahkan,
		lk.Units[1].ID: laporan.StatusOtomatis,
		lk.Units[2].ID: laporan.StatusOtomatis,
		lk.Units[3].ID: "STATUS_ASING", // status tak dikenal dihitung draf
	}}
	h.Tutup = sumber
	baris, rg = h.susunTutup(context.Background(), awal, now)
	if rg.Disahkan != 1 || rg.Otomatis != 2 || rg.Draf != len(lk.Units)-3 {
		t.Errorf("ringkasan = %+v", rg)
	}
	if baris[3].Status != laporan.StatusDraft {
		t.Errorf("status asing = %q, want draf", baris[3].Status)
	}
	if !sumber.awal.Equal(awal) || !sumber.saat.Equal(now) {
		t.Errorf("sumber menerima awal %v dan saat %v", sumber.awal, sumber.saat)
	}
	if got := baris[0].Batas; !got.Equal(laporan.BatasSahkan(awal)) {
		t.Errorf("batas = %v, want %v", got, laporan.BatasSahkan(awal))
	}
}

func TestSusunSinkron(t *testing.T) {
	h, lk, _ := siapkan(t)
	a, b, c := lk.Units[0].ID, lk.Units[1].ID, lk.Units[2].ID
	h.Antrean = antreanUji{
		a: {satusehat.StatusBerhasil: 4, satusehat.StatusMenunggu: 1},
		b: {satusehat.StatusDeadLetter: 2, satusehat.StatusGagalSementara: 1},
		c: {satusehat.StatusGagalSementara: 3, satusehat.StatusMenungguKonfigurasi: 5},
	}
	baris, total := h.susunSinkron()
	if len(baris) != len(lk.Units) {
		t.Fatalf("baris = %d, want %d (Puskesmas tanpa pekerjaan tetap tercantum)", len(baris), len(lk.Units))
	}
	if baris[0].Unit.ID != b || baris[1].Unit.ID != c {
		t.Errorf("urutan teratas = %s, %s; want %s (perlu perbaikan) lalu %s (gagal sementara terbanyak)", baris[0].Unit.ID, baris[1].Unit.ID, b, c)
	}
	want := BarisSinkron{Menunggu: 1, MenungguKonfigurasi: 5, GagalSementara: 4, Berhasil: 4, DeadLetter: 2, Jumlah: 16}
	total.Unit = loket.Unit{}
	if total != want {
		t.Errorf("jumlah = %+v, want %+v", total, want)
	}
	// Tanpa sumber: semua nol.
	h.Antrean = nil
	if _, nol := h.susunSinkron(); nol.Jumlah != 0 {
		t.Errorf("tanpa sumber jumlah = %d", nol.Jumlah)
	}
}

// TestHalamanDanJejak: ketiga layar terbuka (juga tanpa sumber data), dan setiap pembukaan tercatat dengan peran aktif.
func TestHalamanDanJejak(t *testing.T) {
	h, lk, mux := siapkan(t)
	for _, path := range []string{"/dinkes", "/dinkes/tutup-buku", "/dinkes/tutup-buku?bulan=2020-01", "/dinkes/sinkron"} {
		code, body := ambil(t, mux, path)
		if code != http.StatusOK || strings.Contains(body, "Terjadi gangguan") {
			t.Errorf("GET %s = %d", path, code)
		}
	}
	h.Tutup = &tutupUji{status: map[string]string{lk.Units[0].ID: laporan.StatusDisahkan}}
	code, body := ambil(t, mux, "/dinkes/tutup-buku")
	if code != http.StatusOK || !strings.Contains(body, lk.Units[0].Nama) || !strings.Contains(body, "Disahkan") {
		t.Errorf("tutup buku = %d, harus memuat %q dan status Disahkan", code, lk.Units[0].Nama)
	}
	aksi := map[string]bool{}
	for _, e := range lk.Jejak("", 50) {
		if e.Peran == "dinkes_bidang" {
			aksi[e.Aksi] = true
		}
	}
	for _, want := range []string{"VIEW A-Dinkes beranda", "VIEW A-Dinkes tutup buku", "VIEW A-Dinkes sinkronisasi"} {
		if !aksi[want] {
			t.Errorf("jejak aktivitas tidak memuat %q (peran dinkes_bidang)", want)
		}
	}
}

// TestSinkronTanpaIsiPayload: layar hanya menampilkan jumlah. Identitas pasien di payload antrean tidak boleh bocor.
func TestSinkronTanpaIsiPayload(t *testing.T) {
	h, lk, mux := siapkan(t)
	st := satusehat.NewStore(lk.Now)
	unit := lk.Units[0]
	const nik, nama = "9999000000000001", "Pasien Dummy Rahasia"
	payload := []byte(`{"resourceType":"Bundle","nik":"` + nik + `","nama":"` + nama + `"}`)
	if _, _, err := st.Enqueue(context.Background(), unit.ID, satusehat.JenisEncounterRanap, "uji:1", "RWT-UJI-1", payload, []string{"ID IHS pasien belum tercatat"}); err != nil {
		t.Fatalf("Enqueue: %v", err)
	}
	h.Antrean = st
	h.PengirimTerpasang = func() bool { return false }
	for _, path := range []string{"/dinkes", "/dinkes/sinkron"} {
		code, body := ambil(t, mux, path)
		if code != http.StatusOK {
			t.Fatalf("GET %s = %d", path, code)
		}
		for _, terlarang := range []string{nik, nama, "resourceType", "RWT-UJI-1", "ID IHS pasien belum tercatat"} {
			if strings.Contains(body, terlarang) {
				t.Errorf("%s bocor %q", path, terlarang)
			}
		}
	}
	_, body := ambil(t, mux, "/dinkes/sinkron")
	if !strings.Contains(body, unit.Nama) || !strings.Contains(body, "belum terpasang") {
		t.Error("layar sinkron harus memuat nama Puskesmas dan keterangan pengirim belum terpasang")
	}
}

func TestBerandaRadarKedaluwarsa(t *testing.T) {
	h, lk, mux := siapkan(t)
	if _, body := ambil(t, mux, "/dinkes"); strings.Contains(body, "Obat kedaluwarsa di Puskesmas") {
		t.Fatal("kartu radar tidak boleh tampil tanpa sumber data")
	}
	h.Radar = func(ids []string, _ time.Time) ([]apotek.RadarUnit, error) {
		out := make([]apotek.RadarUnit, 0, len(ids))
		for _, id := range ids {
			out = append(out, apotek.RadarUnit{Unit: id})
		}
		out[0].Kedaluwarsa, out[0].Kritis = 3, 1
		out[1].Kritis = 2
		return out, nil
	}
	code, body := ambil(t, mux, "/dinkes")
	if code != http.StatusOK || !strings.Contains(body, "Obat kedaluwarsa di Puskesmas") || !strings.Contains(body, "3 kedaluwarsa, 1 kritis") || !strings.Contains(body, lk.Units[0].Nama) {
		t.Fatalf("beranda dengan radar = %d", code)
	}
	h.Radar = func([]string, time.Time) ([]apotek.RadarUnit, error) { return nil, apotek.ErrParameterLPLPO }
	if _, body := ambil(t, mux, "/dinkes"); !strings.Contains(body, "parameter LPLPO berversi") {
		t.Error("galat parameter harus dijelaskan, bukan layar kosong")
	}
}
