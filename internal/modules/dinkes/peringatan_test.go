package dinkes

import (
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/publicportal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/pws"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/konfigurasi"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

func units(t *testing.T) []loket.Unit {
	t.Helper()
	_, lk, _ := siapkan(t)
	return lk.Units[:3]
}

// TestEvaluasiAmbang: peringatan muncul tepat pada ambang, bukan di bawahnya; penyakit tanpa ambang tidak memicu peringatan;
// ambang kematian terpisah; Puskesmas yang tidak mengisi tidak dihitung sebagai pelapor.
func TestEvaluasiAmbang(t *testing.T) {
	u := units(t)
	ambang := func(kode string) Ambang {
		switch kode {
		case "A":
			return Ambang{Kasus: 5}
		case "B":
			return Ambang{Meninggal: 2}
		case "C":
			return Ambang{Kasus: 3, Meninggal: 1}
		}
		return Ambang{} // D: tanpa ambang
	}
	data := func(k, m int, ada bool, kode string) []laporan.KasusPenyakit {
		return []laporan.KasusPenyakit{{Kode: kode, Nama: "Penyakit " + kode, Kasus: k, Meninggal: m, Ada: ada}}
	}
	tests := []struct {
		nama     string
		kode     string
		k, m     int
		ada      bool
		peringat bool
		status   string
	}{
		{"kasus di bawah ambang", "A", 4, 0, true, false, "normal"},
		{"kasus tepat ambang", "A", 5, 0, true, true, "peringatan"},
		{"kasus di atas ambang", "A", 6, 0, true, true, "peringatan"},
		{"meninggal di bawah ambang", "B", 9, 1, true, false, "normal"},
		{"meninggal tepat ambang", "B", 0, 2, true, true, "peringatan"},
		{"kasus ambang dua syarat: kasus saja", "C", 3, 0, true, true, "peringatan"},
		{"kasus ambang dua syarat: meninggal saja", "C", 2, 1, true, true, "peringatan"},
		{"di bawah kedua syarat", "C", 2, 0, true, false, "normal"},
		{"tanpa ambang ada kasus", "D", 50, 5, true, false, "tanpa_ambang"},
		{"tanpa ambang nihil", "D", 0, 0, true, false, "nihil"},
		{"tidak mengisi", "A", 99, 9, false, false, "nihil"},
	}
	for _, tc := range tests {
		kasus := map[string][]laporan.KasusPenyakit{u[0].ID: data(tc.k, tc.m, tc.ada, tc.kode)}
		baris, notif := Evaluasi(u, kasus, ambang)
		if len(baris) != 1 || baris[0].Status != tc.status || (len(notif) > 0) != tc.peringat {
			t.Errorf("%s: status %q, peringatan %d; want %q, %v", tc.nama, baris[0].Status, len(notif), tc.status, tc.peringat)
		}
		if tc.ada && baris[0].Pelapor != 1 || !tc.ada && baris[0].Pelapor != 0 {
			t.Errorf("%s: pelapor = %d", tc.nama, baris[0].Pelapor)
		}
	}
	// Jumlah kabupaten dari beberapa Puskesmas; peringatan hanya untuk Puskesmas yang mencapai ambang.
	kasus := map[string][]laporan.KasusPenyakit{
		u[0].ID: data(3, 0, true, "A"), u[1].ID: data(5, 1, true, "A"), u[2].ID: data(4, 0, true, "A"),
	}
	baris, notif := Evaluasi(u, kasus, ambang)
	if baris[0].Kasus != 12 || baris[0].Meninggal != 1 || baris[0].Pelapor != 3 || len(notif) != 1 || notif[0].Unit.ID != u[1].ID {
		t.Errorf("agregat = %+v, peringatan = %+v", baris[0], notif)
	}
}

func TestTingkatDanSebaran(t *testing.T) {
	tests := []struct{ n, maks, want int }{
		{0, 10, 0}, {-1, 10, 0}, {5, 0, 0}, {1, 10, 1}, {3, 10, 2}, {5, 10, 2}, {6, 10, 3}, {8, 10, 4}, {10, 10, 4}, {11, 10, 4}, {1, 1, 4},
	}
	for _, tc := range tests {
		if got := Tingkat(tc.n, tc.maks); got != tc.want {
			t.Errorf("Tingkat(%d, %d) = %d, want %d", tc.n, tc.maks, got, tc.want)
		}
	}
	us := []loket.Unit{{ID: "a", Kecamatan: "Kapuas  Timur"}, {ID: "b", Kecamatan: "kapuas timur"}, {ID: "c", Kecamatan: "Selat"}}
	kasus := map[string][]laporan.KasusPenyakit{
		"a": {{Kode: "A", Kasus: 2, Ada: true}, {Kode: "B", Kasus: 5, Ada: true}},
		"b": {{Kode: "A", Kasus: 4, Ada: true}},
		"c": {{Kode: "A", Kasus: 9, Ada: false}}, // tidak mengisi: tidak dihitung
	}
	if s := SebaranKecamatan(us, kasus, ""); s["kapuas timur"] != 11 || s["selat"] != 0 {
		t.Errorf("sebaran semua = %v", s)
	}
	if s := SebaranKecamatan(us, kasus, "A"); s["kapuas timur"] != 6 {
		t.Errorf("sebaran A = %v", s)
	}
}

type pantauUji struct {
	w2 map[string][]laporan.KasusPenyakit
}

func (p pantauUji) KasusW2(u loket.Unit, _ time.Time) []laporan.KasusPenyakit { return p.w2[u.ID] }

func TestHalamanPeringatanDini(t *testing.T) {
	h, lk, mux := siapkan(t)
	w, err := publicportal.LoadWilayah(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	h.Peta = w
	// Tanpa sumber data: halaman tetap terbuka.
	if code, body := ambil(t, mux, "/dinkes/peringatan"); code != http.StatusOK || strings.Contains(body, "Terjadi gangguan") {
		t.Fatalf("tanpa sumber = %d", code)
	}
	kon := konfigurasi.NewStore(lk.Now)
	h.Konfig = kon
	mantangai := lk.UnitByID("pkm-mantangai")
	h.Pantauan = pantauUji{w2: map[string][]laporan.KasusPenyakit{
		mantangai.ID: {{Kode: "A", Nama: "Diare Akut", Kasus: 7, Meninggal: 1, Ada: true}, {Kode: "B", Nama: "Malaria Konfirmasi", Kasus: 2, Ada: true}},
	}}
	_, body := ambil(t, mux, "/dinkes/peringatan")
	if !strings.Contains(body, "Ambang belum ditetapkan") || strings.Contains(body, "kasus mencapai ambang") {
		t.Error("tanpa ambang tidak boleh ada peringatan, harus ada catatan ambang belum ditetapkan")
	}
	if _, err := kon.Tambah(t.Context(), konfigurasi.Masukan{Jenis: "ambang_skdr", Kunci: "skdr_a", BerlakuMulai: "2026-01-01", Nilai: map[string]string{"kasus": "7"},
		Alasan: "Ambang uji dari SK contoh", Oleh: "uji"}); err != nil {
		t.Fatal(err)
	}
	_, body = ambil(t, mux, "/dinkes/peringatan")
	if strings.Contains(body, "SPM Usia Produktif") || strings.Contains(body, "Bulan SPM") {
		t.Error("bagian SPM Usia Produktif sudah dihapus dari halaman GIS")
	}
	for _, want := range []string{"kasus mencapai ambang", "Diare Akut", mantangai.Nama, "Peringatan", "<svg"} {
		if !strings.Contains(body, want) {
			t.Errorf("halaman tidak memuat %q", want)
		}
	}
	// Memfilter penyakit untuk peta dan memuat kecamatan Puskesmas.
	if _, body = ambil(t, mux, "/dinkes/peringatan?penyakit=B"); !strings.Contains(body, "Malaria Konfirmasi") || !strings.Contains(body, mantangai.Kecamatan+": 2 kasus") {
		t.Errorf("peta penyakit B harus memuat %s: 2 kasus", mantangai.Kecamatan)
	}
	// Ambang yang baru berlaku setelah minggu terpilih tidak dipakai.
	h.Konfig = konfigurasi.NewStore(lk.Now)
	if _, err := h.Konfig.Tambah(t.Context(), konfigurasi.Masukan{Jenis: "ambang_skdr", Kunci: "skdr_a", BerlakuMulai: "2099-01-01", Nilai: map[string]string{"kasus": "1"},
		Alasan: "Ambang masa depan contoh", Oleh: "uji"}); err != nil {
		t.Fatal(err)
	}
	if _, body = ambil(t, mux, "/dinkes/peringatan"); strings.Contains(body, "kasus mencapai ambang") {
		t.Error("ambang yang belum berlaku tidak boleh memicu peringatan")
	}
	if a := h.ambangSKDR("A", time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)); a != (Ambang{}) {
		t.Errorf("ambang sebelum berlaku = %+v", a)
	}
}

// Peta dasar OpenStreetMap hanya aktif bila diminta; CSP dilonggarkan hanya untuk host ubin pada respons itu.
func TestPetaDasarOSM(t *testing.T) {
	h, _, mux := siapkan(t)
	w, err := publicportal.LoadWilayah(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	h.Peta = w
	get := func(path string) (*httptest.ResponseRecorder, string) {
		rec := httptest.NewRecorder()
		web.SecurityHeaders(mux).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		return rec, rec.Body.String()
	}
	rec, body := get("/dinkes/peringatan")
	if rec.Code != http.StatusOK || strings.Contains(body, publicportal.UbinHost) || strings.Contains(rec.Header().Get("Content-Security-Policy"), "openstreetmap") {
		t.Fatalf("tanpa dasar OSM: kode %d, tidak boleh memuat ubin", rec.Code)
	}
	if !strings.Contains(body, `class="gis-titik`) {
		t.Error("titik Puskesmas tidak tampil")
	}
	rec, body = get("/dinkes/peringatan?dasar=osm")
	if rec.Code != http.StatusOK || !strings.Contains(body, publicportal.UbinHost+"/") || !strings.Contains(body, "OpenStreetMap</a> contributors") {
		t.Fatalf("dengan dasar OSM: kode %d, harus memuat ubin dan atribusi", rec.Code)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "img-src 'self' data: "+publicportal.UbinHost) || strings.Contains(csp, "unsafe-inline") {
		t.Errorf("CSP = %q", csp)
	}
}

func TestUbinOSMSejajarDanTerbatas(t *testing.T) {
	w, err := publicportal.LoadWilayah(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	u := w.Proj.UbinOSM(w.Levels[0], 40)
	if len(u) == 0 || len(u) > 40 {
		t.Fatalf("jumlah ubin = %d, want 1..40", len(u))
	}
	for _, x := range u {
		if x.W <= 0 || x.H <= 0 || !strings.HasPrefix(x.URL, publicportal.UbinHost+"/") || !strings.HasSuffix(x.URL, ".png") {
			t.Fatalf("ubin tidak sah: %+v", x)
		}
	}
	if len(w.Proj.UbinOSM(w.Levels[0], 0)) != 0 {
		t.Error("batas 0 ubin harus menghasilkan kosong")
	}
}

func TestMuatAturanSKDR(t *testing.T) {
	a, err := MuatAturanSKDR(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]AturanSKDR{}
	for _, x := range a {
		by[x.Kode] = x
		if x.Diverifikasi {
			t.Errorf("aturan %s belum boleh berstatus terverifikasi sebelum Dinkes memeriksa", x.Kode)
		}
	}
	if by["A"].Jenis != "naik" || by["A"].Ambang != 2 || by["L"].Jenis != "kasus" || by["L"].Ambang != 1 {
		t.Errorf("aturan A atau L tidak sesuai: %+v %+v", by["A"], by["L"])
	}
}

// Aturan naik membandingkan dengan minggu sebelumnya; aturan satu kasus memicu pada kasus pertama; Puskesmas yang tidak
// mengisi tidak dievaluasi.
func TestEvaluasiAturanSKDR(t *testing.T) {
	u := units(t)
	aturan := []AturanSKDR{{Kode: "A", Nama: "Diare Akut", Jenis: "naik", Ambang: 2}, {Kode: "L", Nama: "Tersangka Difteri", Jenis: "kasus", Ambang: 1}}
	kini := map[string][]laporan.KasusPenyakit{
		u[0].ID: {{Kode: "A", Kasus: 6, Ada: true}, {Kode: "L", Kasus: 0, Ada: true}},
		u[1].ID: {{Kode: "A", Kasus: 5, Ada: true}, {Kode: "L", Kasus: 1, Ada: true}},
		u[2].ID: {{Kode: "A", Kasus: 9, Ada: false}},
	}
	lalu := map[string][]laporan.KasusPenyakit{
		u[0].ID: {{Kode: "A", Kasus: 3, Ada: true}},
		u[1].ID: {{Kode: "A", Kasus: 3, Ada: true}},
		u[2].ID: {{Kode: "A", Kasus: 1, Ada: true}},
	}
	hasil := EvaluasiAturan(u, kini, lalu, aturan)
	var gotA, gotL []string
	for _, p := range hasil {
		if !p.Usulan {
			t.Errorf("aturan belum diverifikasi harus berstatus usulan: %+v", p)
		}
		if p.Kode == "A" {
			gotA = append(gotA, p.Unit.ID)
		} else {
			gotL = append(gotL, p.Unit.ID)
		}
	}
	// 6 dari 3 = tepat dua kali (memicu); 5 dari 3 kurang dari dua kali; 9 tanpa isian tidak dihitung.
	if len(gotA) != 1 || gotA[0] != u[0].ID {
		t.Errorf("peringatan A = %v, want hanya %s", gotA, u[0].ID)
	}
	if len(gotL) != 1 || gotL[0] != u[1].ID {
		t.Errorf("peringatan L = %v, want hanya %s", gotL, u[1].ID)
	}
}

func TestPerluasLanskap(t *testing.T) {
	w, err := publicportal.LoadWilayah(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	b := w.Levels[0]
	luas := w.Proj.PerluasLanskap(b, 1.6)
	if luas.MinLon > b.MinLon || luas.MaxLon < b.MaxLon || luas.MinLat != b.MinLat || luas.MaxLat != b.MaxLat {
		t.Fatalf("wilayah asal harus tercakup dan lintang tidak berubah: %+v dari %+v", luas, b)
	}
	lebar := (luas.MaxLon - luas.MinLon) / (luas.MaxLat - luas.MinLat)
	if lebar < 0.5 { // dalam derajat; rasio SVG dikoreksi cos lintang, jadi hanya periksa bahwa kanvas melebar
		t.Errorf("kanvas belum melebar: %v", lebar)
	}
	if again := w.Proj.PerluasLanskap(luas, 1.6); again.MaxLon-luas.MaxLon > 1e-6 || luas.MinLon-again.MinLon > 1e-6 {
		t.Errorf("memperluas ulang harus tidak mengubah apa pun: %+v dari %+v", again, luas)
	}
	if n := len(w.Proj.UbinOSM(luas, 64)); n == 0 || n > 64 {
		t.Errorf("ubin kanvas lanskap = %d, want 1..64", n)
	}
}

func TestHalamanPetaDesa(t *testing.T) {
	h, _, mux := siapkan(t)
	w, err := publicportal.LoadWilayah(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	h.Peta = w
	kec := w.Kecamatan[0]
	rec := httptest.NewRecorder()
	web.SecurityHeaders(mux).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dinkes/peta-desa?kec="+kec.Kode, nil))
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "Peta desa") || !strings.Contains(body, html.EscapeString(kec.Desa[0].Nama)) || strings.Contains(body, publicportal.UbinHost) {
		t.Fatalf("peta desa polos = %d, harus memuat nama desa tanpa ubin", rec.Code)
	}
	rec = httptest.NewRecorder()
	web.SecurityHeaders(mux).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dinkes/peta-desa?kec="+kec.Kode+"&dasar=osm", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), publicportal.UbinHost+"/") || !strings.Contains(rec.Header().Get("Content-Security-Policy"), publicportal.UbinHost) {
		t.Fatalf("peta desa OSM = %d, harus memuat ubin dan CSP khusus", rec.Code)
	}
	// Tema warna: tiap tema punya judul sendiri; tema tak dikenal kembali ke penduduk.
	for tema, judul := range map[string]string{"posyandu": "jumlah Posyandu", "upkdk": "unit layanan kesehatan desa", "sekolah": "jumlah sekolah", "bukan-tema": "jumlah penduduk proyeksi"} {
		rec = httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dinkes/peta-desa?kec="+kec.Kode+"&tema="+tema, nil))
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), judul) {
			t.Errorf("tema %q = %d, harus memuat %q", tema, rec.Code, judul)
		}
	}
	// Kode kecamatan tidak dikenal jatuh ke kecamatan pertama, tidak galat.
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dinkes/peta-desa?kec=bukan-kode", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("kode tidak dikenal = %d, want 200", rec.Code)
	}
}

// Tema PWS: angka dari pws.Hitung per desa; angka 1 sampai 4 disamarkan dan tidak pernah dikirim ke layar.
func TestPetaDesaTemaPWS(t *testing.T) {
	h, _, mux := siapkan(t)
	w, err := publicportal.LoadWilayah(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	h.Peta = w
	var kec *publicportal.Kecamatan
	for _, k := range w.Kecamatan {
		if len(k.Desa) >= 2 {
			kec = k
			break
		}
	}
	if kec == nil {
		t.Skip("tidak ada kecamatan dengan dua desa atau lebih")
	}
	besar, kecil := kec.Desa[0], kec.Desa[1]
	url := "/dinkes/peta-desa?kec=" + kec.Kode + "&tema=pws_" + pws.Daftar[0].Kode
	if _, body := ambil(t, mux, url); !strings.Contains(body, "PWS: ") {
		t.Fatal("tema PWS harus tersedia di pilihan")
	}
	h.PWSHitung = func(u loket.Unit, desa []loket.DesaOpsi, _ time.Time) pws.Hasil {
		hs := pws.Hasil{}
		for _, d := range desa {
			n := 0
			switch d.Kode {
			case besar.Kode:
				n = 37
			case kecil.Kode:
				n = 3
			}
			hs.Desa = append(hs.Desa, pws.Desa{Kode: d.Kode, Nama: d.Nama, Baris: []pws.Baris{{Indikator: pws.Daftar[0], Capaian: n}}})
		}
		return hs
	}
	code, body := ambil(t, mux, url)
	if code != http.StatusOK || !strings.Contains(body, html.EscapeString(besar.Nama)+": 37 pasien") {
		t.Fatalf("tema PWS = %d, desa besar harus menampilkan 37", code)
	}
	if !strings.Contains(body, html.EscapeString(kecil.Nama)+": kurang dari 5 pasien") {
		t.Error("angka kecil harus disamarkan")
	}
	if strings.Contains(body, html.EscapeString(kecil.Nama)+": 3 pasien") {
		t.Error("angka asli desa kecil bocor ke layar")
	}
}
