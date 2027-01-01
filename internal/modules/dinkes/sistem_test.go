package dinkes

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/housekeeping"
)

func hk(missing int64) housekeeping.StatusSnapshot {
	var s housekeeping.StatusSnapshot
	s.MonthlyPartitions = housekeeping.TaskStatus{LastRun: time.Now(), LastSuccess: time.Now(), MissingNextMonthPartitions: missing}
	s.ExpiredSessions = housekeeping.TaskStatus{LastRun: time.Now(), LastSuccess: time.Now()}
	return s
}

func temuanBagian(t []Temuan, bagian string) Temuan {
	for _, x := range t {
		if x.Bagian == bagian {
			return x
		}
	}
	return Temuan{}
}

func TestNilaiKesehatanDisk(t *testing.T) {
	now := time.Date(2027, 3, 15, 10, 0, 0, 0, loket.WIB)
	tests := []struct {
		bebas float64 // persen
		want  string
	}{
		{50, TingkatBaik},
		{15.01, TingkatBaik},     // tepat di atas ambang perhatian
		{15, TingkatPerhatian},   // tepat di ambang perhatian
		{5.01, TingkatPerhatian}, // tepat di atas ambang kritis
		{5, TingkatKritis},       // tepat di ambang kritis
		{0, TingkatKritis},
	}
	for _, tc := range tests {
		d := DiskInfo{Total: 100_000, Bebas: uint64(tc.bebas * 1000)}
		got := temuanBagian(NilaiKesehatan(MasukanKesehatan{Sekarang: now, DatabaseTersambung: true, Housekeeping: hk(0), Disk: &d}), "Kapasitas disk").Tingkat
		if got != tc.want {
			t.Errorf("disk bebas %.2f%% = %s, want %s", tc.bebas, got, tc.want)
		}
	}
	if got := temuanBagian(NilaiKesehatan(MasukanKesehatan{Sekarang: now}), "Kapasitas disk").Tingkat; got != TingkatPerhatian {
		t.Errorf("disk tak terbaca = %s, want perhatian", got)
	}
	if (DiskInfo{}).PersenBebas() != 0 {
		t.Error("disk kosong harus 0%")
	}
}

func TestNilaiKesehatanBagianLain(t *testing.T) {
	now := time.Date(2027, 3, 15, 10, 0, 0, 0, loket.WIB)
	hariLalu := func(n int) time.Time { return time.Date(2027, 3, 15-n, 0, 0, 0, 0, time.UTC) }
	uji := func(n int, hasil string) []UjiRestore { return []UjiRestore{{DiujiPada: hariLalu(n), Hasil: hasil}} }
	tests := []struct {
		nama, bagian, want string
		in                 MasukanKesehatan
	}{
		{"DLQ", "Antrean pengiriman", TingkatKritis, MasukanKesehatan{DeadLetter: 1, GagalSementara: 5}},
		{"gagal sementara", "Antrean pengiriman", TingkatPerhatian, MasukanKesehatan{GagalSementara: 1}},
		{"antrean bersih", "Antrean pengiriman", TingkatBaik, MasukanKesehatan{}},
		{"partisi kurang", "Pekerja latar dan partisi", TingkatKritis, MasukanKesehatan{DatabaseTersambung: true, Housekeeping: hk(1)}},
		{"partisi lengkap", "Pekerja latar dan partisi", TingkatBaik, MasukanKesehatan{DatabaseTersambung: true, Housekeeping: hk(0)}},
		{"tanpa database", "Pekerja latar dan partisi", TingkatPerhatian, MasukanKesehatan{}},
		{"pekerja belum jalan", "Pekerja latar dan partisi", TingkatPerhatian, MasukanKesehatan{DatabaseTersambung: true}},
		{"restore tanpa catatan", "Uji restore backup", TingkatPerhatian, MasukanKesehatan{}},
		{"restore gagal", "Uji restore backup", TingkatKritis, MasukanKesehatan{Uji: uji(1, HasilRestoreGagal)}},
		{"restore tepat 35 hari", "Uji restore backup", TingkatBaik, MasukanKesehatan{Uji: uji(35, HasilRestoreBerhasil)}},
		{"restore 36 hari", "Uji restore backup", TingkatPerhatian, MasukanKesehatan{Uji: uji(36, HasilRestoreBerhasil)}},
		{"restore hari ini", "Uji restore backup", TingkatBaik, MasukanKesehatan{Uji: uji(0, HasilRestoreBerhasil)}},
		{"query 499.9 ms", "Query lambat", TingkatBaik, MasukanKesehatan{DatabaseTersambung: true, Lambat: []QueryLambat{{RataMS: 499.9}}}},
		{"query 500 ms", "Query lambat", TingkatPerhatian, MasukanKesehatan{DatabaseTersambung: true, Lambat: []QueryLambat{{RataMS: 500}}}},
		{"tanpa pg_stat_statements", "Query lambat", TingkatPerhatian, MasukanKesehatan{DatabaseTersambung: true}},
	}
	for _, tc := range tests {
		tc.in.Sekarang = now
		if got := temuanBagian(NilaiKesehatan(tc.in), tc.bagian).Tingkat; got != tc.want {
			t.Errorf("%s: %s = %q, want %q", tc.nama, tc.bagian, got, tc.want)
		}
	}
	b, p, k := Ringkasan([]Temuan{{Tingkat: TingkatBaik}, {Tingkat: TingkatKritis}, {Tingkat: TingkatPerhatian}, {Tingkat: TingkatKritis}})
	if b != 1 || p != 1 || k != 2 {
		t.Errorf("Ringkasan = %d %d %d", b, p, k)
	}
}

func TestValidasiUji(t *testing.T) {
	now := time.Date(2027, 3, 15, 10, 0, 0, 0, loket.WIB)
	ok := func() UjiRestore { return UjiRestore{Hasil: HasilRestoreBerhasil, Catatan: "backup dipulihkan"} }
	tests := []struct {
		nama, tgl string
		u         UjiRestore
		want      error
	}{
		{"hari ini", "2027-03-15", ok(), nil},
		{"kemarin", "2027-03-14", ok(), nil},
		{"besok", "2027-03-16", ok(), ErrUjiTanggal},
		{"tanggal ngawur", "15-03-2027", ok(), ErrUjiTanggal},
		{"kosong", "", ok(), ErrUjiTanggal},
		{"hasil kosong", "2027-03-15", UjiRestore{Catatan: "backup dipulihkan"}, ErrUjiHasil},
		{"hasil asing", "2027-03-15", UjiRestore{Hasil: "MUNGKIN", Catatan: "backup dipulihkan"}, ErrUjiHasil},
		{"catatan 4 huruf", "2027-03-15", UjiRestore{Hasil: HasilRestoreGagal, Catatan: "abcd"}, ErrUjiCatatan},
		{"catatan 5 huruf", "2027-03-15", UjiRestore{Hasil: HasilRestoreGagal, Catatan: "abcde"}, nil},
	}
	for _, tc := range tests {
		u := tc.u
		if err := validasiUji(&u, tc.tgl, now); !errors.Is(err, tc.want) {
			t.Errorf("%s: %v, want %v", tc.nama, err, tc.want)
		}
	}
	u := ok()
	u.Catatan = strings.Repeat("x", 400)
	if err := validasiUji(&u, "2027-03-15", now); err != nil || len([]rune(u.Catatan)) != 300 {
		t.Errorf("catatan panjang dipotong ke 300: %v %d", err, len([]rune(u.Catatan)))
	}
}

func TestHalamanSistemDanUjiRestore(t *testing.T) {
	h, lk, mux := siapkan(t)
	h.Sistem = &SistemMemori{}
	h.Disk = func(string) (DiskInfo, error) { return DiskInfo{Total: 1000, Bebas: 400}, nil }
	h.Housekeeping = func() housekeeping.StatusSnapshot { return hk(0) }
	h.Antrean = antreanUji{lk.Units[0].ID: {"DEAD_LETTER": 2}}
	code, body := ambil(t, mux, "/dinkes/sistem")
	if code != http.StatusOK || !strings.Contains(body, "Kesehatan Sistem") || !strings.Contains(body, "Ruang bebas 40.0%") || !strings.Contains(body, "Belum ada catatan uji restore") {
		t.Fatalf("GET /dinkes/sistem = %d", code)
	}
	if !strings.Contains(body, "2 pekerjaan ditolak") {
		t.Error("DLQ harus tampil sebagai temuan kritis")
	}
	if code, body := ambil(t, mux, "/dinkes"); code != http.StatusOK || !strings.Contains(body, "Kesehatan sistem") {
		t.Errorf("beranda = %d", code)
	}
	post := func(f url.Values) (int, string) {
		r := httptest.NewRequest(http.MethodPost, "/dinkes/sistem/uji-restore", strings.NewReader(f.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		w := httptest.NewRecorder()
		r = r.WithContext(auth.WithSession(r.Context(), auth.Session{Aktif: auth.Penugasan{Peran: "dinkes_bidang", Bidang: BidangAdmin}}))
		mux.ServeHTTP(w, r)
		return w.Code, w.Body.String()
	}
	hari := lk.Now().In(loket.WIB).Format("2006-01-02")
	besok := lk.Now().In(loket.WIB).AddDate(0, 0, 1).Format("2006-01-02")
	if code, body := post(url.Values{"diuji_pada": {besok}, "hasil": {"BERHASIL"}, "catatan": {"backup dipulihkan"}}); code != http.StatusUnprocessableEntity || !strings.Contains(body, "di masa depan") {
		t.Errorf("tanggal besok = %d", code)
	}
	if code, _ := post(url.Values{"diuji_pada": {hari}, "hasil": {"?"}, "catatan": {"backup dipulihkan"}}); code != http.StatusUnprocessableEntity {
		t.Errorf("hasil asing = %d", code)
	}
	if code, _ := post(url.Values{"diuji_pada": {hari}, "hasil": {"BERHASIL"}, "catatan": {"abc"}}); code != http.StatusUnprocessableEntity {
		t.Errorf("catatan pendek = %d", code)
	}
	if u, _ := h.Sistem.UjiRestoreTerbaru(context.Background(), 5); len(u) != 0 {
		t.Error("isian tak sah tidak boleh tersimpan")
	}
	if code, _ := post(url.Values{"diuji_pada": {hari}, "hasil": {"GAGAL"}, "catatan": {"restore gagal di tabel encounters"}}); code != http.StatusSeeOther {
		t.Fatalf("uji sah = %d", code)
	}
	_, body = ambil(t, mux, "/dinkes/sistem?ok=1")
	if !strings.Contains(body, "restore gagal di tabel encounters") || !strings.Contains(body, "Uji restore terakhir GAGAL") {
		t.Error("catatan dan temuan kritis harus tampil")
	}
	var catat bool
	for _, e := range lk.Jejak("", 50) {
		catat = catat || (e.Aksi == "CREATE uji restore backup" && e.Peran == "dinkes_bidang")
	}
	if !catat {
		t.Error("uji restore harus tercatat di jejak aktivitas")
	}
}

func TestNilaiKesehatanMemori(t *testing.T) {
	now := time.Date(2027, 3, 15, 10, 0, 0, 0, loket.WIB)
	const batas uint64 = 1000 << 20 // 1000 MiB untuk hitung ambang presisi
	tests := []struct {
		nama   string
		inuse  uint64
		batas  uint64
		status string
	}{
		{"di bawah perhatian 69.9%", 699 << 20, batas, TingkatBaik},
		{"tepat perhatian 70.0%", 700 << 20, batas, TingkatPerhatian},
		{"di bawah kritis 84.9%", 849 << 20, batas, TingkatPerhatian},
		{"tepat kritis 85.0%", 850 << 20, batas, TingkatKritis},
		{"penuh 100%", 1000 << 20, batas, TingkatKritis},
		{"batas nol pakai bawaan 3 GiB", 2100 << 20, 0, TingkatBaik},
	}
	for _, tc := range tests {
		m := MemoriInfo{HeapInuse: tc.inuse, BatasByte: tc.batas}
		got := temuanBagian(NilaiKesehatan(MasukanKesehatan{Sekarang: now, Memori: &m}), "Memori aplikasi").Tingkat
		if got != tc.status {
			t.Errorf("%s: tingkat = %q, want %q (%.2f%%)", tc.nama, got, tc.status, m.PersenTerpakai())
		}
	}
	if got := temuanBagian(NilaiKesehatan(MasukanKesehatan{Sekarang: now}), "Memori aplikasi"); got.Bagian != "" {
		t.Errorf("Memori nil tidak boleh menambah temuan, got %+v", got)
	}
	if (MemoriInfo{}).BatasGB() != 3 {
		t.Errorf("batas bawaan = %.1f GB, want 3.0 GB", (MemoriInfo{}).BatasGB())
	}
}

func TestHalamanSistemMemori(t *testing.T) {
	h, _, mux := siapkan(t)
	h.Sistem = &SistemMemori{}
	h.Memori = func() MemoriInfo {
		return MemoriInfo{
			HeapAlloc: 120 << 20,
			HeapInuse: 150 << 20,
			Sys:       220 << 20,
			NumGC:     42,
			Goroutine: 19,
			BatasByte: 3 << 30,
		}
	}
	h.EntriStore = func() []EntriMemori {
		return []EntriMemori{
			{Modul: "Loket — Pasien", Jumlah: 1234},
			{Modul: "Rawat Jalan — Pemeriksaan", Jumlah: 567},
		}
	}
	code, body := ambil(t, mux, "/dinkes/sistem")
	if code != http.StatusOK {
		t.Fatalf("GET /dinkes/sistem = %d", code)
	}
	for _, want := range []string{"Memori aplikasi", "120.0 MB", "150.0 MB", "220.0 MB", "42", "19", "3.0 GB", "Loket — Pasien", "1234", "Rawat Jalan — Pemeriksaan", "567"} {
		if !strings.Contains(body, want) {
			t.Errorf("halaman tidak memuat %q", want)
		}
	}
}
