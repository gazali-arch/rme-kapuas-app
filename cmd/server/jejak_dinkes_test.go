package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// tangkapAudit memasang pencatat penangkap pada bungkusAudit dan mengembalikan penunjuknya.
func tangkapAudit(t *testing.T) *audit.Pencatat {
	t.Helper()
	var p audit.Pencatat
	bungkusAudit = func(a audit.Pencatat) audit.Pencatat { p = a; return a }
	t.Cleanup(func() { bungkusAudit = nil })
	return &p
}

// hapusCookieUnit membuang cookie rme-unit dari jar klien (permintaan tanpa cookie pilihan Puskesmas).
func hapusCookieUnit(t *testing.T, srv *httptest.Server, k *klien) {
	t.Helper()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	k.ikuti.Jar.SetCookies(u, []*http.Cookie{{Name: "rme-unit", Value: "", Path: "/", MaxAge: -1}})
}

func pasangCookieUnit(t *testing.T, srv *httptest.Server, k *klien, unit string) {
	t.Helper()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	k.ikuti.Jar.SetCookies(u, []*http.Cookie{{Name: "rme-unit", Value: unit, Path: "/"}})
}

func entriPeran(t *testing.T, p audit.Pencatat, peran string) []audit.Entri {
	t.Helper()
	es, err := p.TerbaruPeran(context.Background(), peran, "", 500)
	if err != nil {
		t.Fatal(err)
	}
	return es
}

// entriTerbaru mengembalikan entri terbaru dengan awalan aksi.
func entriTerbaru(es []audit.Entri, awalan string) (audit.Entri, bool) {
	for _, e := range es {
		if strings.HasPrefix(e.Aksi, awalan) {
			return e, true
		}
	}
	return audit.Entri{}, false
}

// TestJejakFacilityIDUnitYangDibaca: FacilityID jejak ekspor dan VIEW laporan sama dengan unit yang datanya dibaca
// (token pertama target), baik tanpa cookie rme-unit maupun dengan cookie unit lain.
func TestJejakFacilityIDUnitYangDibaca(t *testing.T) {
	pc := tangkapAudit(t)
	srv := testServer(t)
	bulan := time.Now().In(loket.WIB).Format("2006-01")
	kasus := []struct {
		user, peran, cookie, path, aksi string
	}{
		{"kapus1", "kapus", "", "/rme/laporan/formulir-11.xlsx?bulan=" + bulan, "EXPORT_DATA Formulir 11"},
		{"kapus1", "kapus", "", "/rme/laporan/formulir-15?bulan=" + bulan, "VIEW Formulir 15"},
		{"kapus1", "kapus", "", "/rme/laporan/kualitas-data?bulan=" + bulan, "VIEW laporan kualitas data"},
		{"dinkes1", "dinkes_bidang", "", "/rme/laporan/formulir-11.xlsx?bulan=" + bulan + "&lingkup=kab", "EXPORT_DATA Formulir 11"},
		{"dinkes1", "dinkes_bidang", "", "/rme/laporan/kualitas-data?bulan=" + bulan, "VIEW laporan kualitas data"},
		{"dinkes1", "dinkes_bidang", "pkm-palingkau", "/rme/laporan/formulir-11.xlsx?bulan=" + bulan + "&lingkup=kab", "EXPORT_DATA Formulir 11"},
	}
	for _, c := range kasus {
		k := masuk(t, srv, c.user)
		hapusCookieUnit(t, srv, k)
		if c.cookie != "" {
			pasangCookieUnit(t, srv, k, c.cookie)
		}
		if code, _, _ := k.get(t, c.path, nil); code != http.StatusOK {
			t.Errorf("%s GET %s = %d, want 200", c.user, c.path, code)
			continue
		}
		e, ada := entriTerbaru(entriPeran(t, *pc, c.peran), c.aksi)
		if !ada {
			t.Errorf("%s %s: jejak %q tidak ada", c.user, c.path, c.aksi)
			continue
		}
		unit := strings.Fields(e.Target)[0]
		if strings.HasSuffix(c.path, "lingkup=kab") {
			// aksi tingkat kabupaten: tanpa unit tampilan, target tetap menyebut unit yang dibaca
			if e.FacilityID != "" {
				t.Errorf("%s %s: lingkup kab FacilityID=%q, want kosong", c.user, c.path, e.FacilityID)
			}
			continue
		}
		if e.FacilityID == "" || e.FacilityID != unit {
			t.Errorf("%s %s cookie=%q: FacilityID=%q, unit yang dibaca=%q", c.user, c.path, c.cookie, e.FacilityID, unit)
		}
		if c.cookie != "" && unit != c.cookie {
			t.Errorf("%s: unit yang dibaca %q, want cookie sah %q", c.user, unit, c.cookie)
		}
	}
}

// TestJejakDinkesAksiKabupatenTanpaUnit: aksi /dinkes yang tidak membaca satu Puskesmas ber-FacilityID kosong, walau
// permintaan membawa cookie rme-unit; buka kunci untuk unit X ber-FacilityID = X.
func TestJejakDinkesAksiKabupatenTanpaUnit(t *testing.T) {
	pc := tangkapAudit(t)
	srv := testServer(t)
	hari := time.Now().In(loket.WIB).Format("2006-01-02")
	k := masuk(t, srv, "admindinkes1")
	pasangCookieUnit(t, srv, k, "pkm-palingkau")
	for _, p := range []string{"/dinkes", "/dinkes/tutup-buku", "/dinkes/sinkron", "/dinkes/peringatan", "/dinkes/peta-desa", "/dinkes/brankas", "/dinkes/konfigurasi", "/dinkes/sistem", "/dinkes/jejak"} {
		if code, _, _ := k.get(t, p, nil); code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", p, code)
		}
	}
	form := url.Values{"jenis": {"sasaran"}, "kunci": {"jejak_a"}, "mulai": {hari}, "n_nilai": {"15"}, "n_satuan": {"per 1.000"}, "alasan": {"SK Bupati contoh nomor 3"}, "aksi": {"simpan"}}
	if code, _ := k.post(t, "/dinkes/konfigurasi", form, nil); code != http.StatusSeeOther {
		t.Fatalf("POST konfigurasi = %d, want 303", code)
	}
	for _, a := range []string{"VIEW A-Dinkes beranda", "VIEW A-Dinkes tutup buku", "VIEW A-Dinkes sinkronisasi", "VIEW A-Dinkes peringatan dini",
		"VIEW A-Dinkes konfigurasi berversi", "VIEW A-Dinkes kesehatan sistem", "VIEW A-Dinkes jejak", "CREATE konfigurasi berversi"} {
		e, ada := entriTerbaru(entriPeran(t, *pc, "dinkes_bidang"), a)
		switch {
		case !ada:
			t.Errorf("jejak %q tidak ada", a)
		case e.FacilityID != "":
			t.Errorf("%q: FacilityID=%q, want kosong (aksi kabupaten, bukan dari cookie)", a, e.FacilityID)
		}
	}
	// Unit tak dikenal pada DENIED buka kunci oleh bidang non-admin: kosong; unit dikenal: unit itu.
	dk := masuk(t, srv, "dinkes1")
	pasangCookieUnit(t, srv, dk, "pkm-palingkau")
	bk := url.Values{"unit": {"pkm-mantangai"}, "bulan": {time.Now().In(loket.WIB).AddDate(0, -1, 0).Format("2006-01")}, "hari": {"3"}, "alasan": {"koreksi"}}
	if code, _ := dk.post(t, "/dinkes/tutup-buku/buka", bk, nil); code != http.StatusForbidden {
		t.Fatalf("dinkes1 buka kunci = %d, want 403", code)
	}
	if e, ada := entriTerbaru(entriPeran(t, *pc, "dinkes_bidang"), "DENIED UNLOCK_REPORT_PERIOD"); !ada || e.FacilityID != "pkm-mantangai" {
		t.Errorf("DENIED buka kunci: %+v, want FacilityID unit target pkm-mantangai (bukan cookie)", e)
	}
	if e, _ := entriTerbaru(entriPeran(t, *pc, "dinkes_bidang"), "DENIED UNLOCK_REPORT_PERIOD"); e.Target != "pkm-mantangai "+bk.Get("bulan") {
		t.Errorf("DENIED target = %q, want unit dan bulan tervalidasi", e.Target)
	}
	bk.Set("unit", "bukan-unit")
	bk.Set("bulan", "<script>RM-100008</script>")
	if code, _ := dk.post(t, "/dinkes/tutup-buku/buka", bk, nil); code != http.StatusForbidden {
		t.Fatalf("dinkes1 buka kunci unit asing = %d, want 403", code)
	}
	if e, _ := entriTerbaru(entriPeran(t, *pc, "dinkes_bidang"), "DENIED UNLOCK_REPORT_PERIOD"); e.FacilityID != "" {
		t.Errorf("DENIED unit tak dikenal: FacilityID=%q, want kosong", e.FacilityID)
	}
	if e, _ := entriTerbaru(entriPeran(t, *pc, "dinkes_bidang"), "DENIED UNLOCK_REPORT_PERIOD"); e.Target != "unit tidak sah bulan tidak sah" {
		t.Errorf("DENIED target input mentah = %q, want %q", e.Target, "unit tidak sah bulan tidak sah")
	}
}

// TestJejakDinkesLayar: hanya bidang admin yang membuka /dinkes/jejak; entri lintas unit tampil; target ter-escape.
func TestJejakDinkesLayar(t *testing.T) {
	pc := tangkapAudit(t)
	srv := testServer(t)
	bulan := time.Now().In(loket.WIB).Format("2006-01")
	dk := masuk(t, srv, "dinkes1")
	if code, _, _ := dk.get(t, "/rme/laporan/formulir-11.xlsx?bulan="+bulan+"&lingkup=kab", nil); code != http.StatusOK {
		t.Fatalf("ekspor dinkes1 = %d", code)
	}
	// Target jejak berasal dari input: sisipkan target berskrip lewat pencatat yang sama.
	if err := (*pc).Catat(context.Background(), audit.Entri{Username: "dinkes1", Peran: "dinkes_bidang", Aksi: "VIEW A-Dinkes uji", Target: `<script>alert(1)</script>`}); err != nil {
		t.Fatal(err)
	}
	if err := (*pc).Catat(context.Background(), audit.Entri{Username: "dinkes1", Peran: "dinkes_bidang", Aksi: "VIEW A-Dinkes samar", Target: "RM-100008 6203012345678901"}); err != nil {
		t.Fatal(err)
	}
	ad := masuk(t, srv, "admindinkes1")
	code, body, h := ad.get(t, "/dinkes/jejak", nil)
	if strings.Contains(body, "6203012345678901") || strings.Contains(body, "RM-100008") || !strings.Contains(body, audit.Penanda) {
		t.Error("target jejak harus tersamar di layar (deret 8+ digit dan No. RM)")
	}
	if code != http.StatusOK || !strings.Contains(h.Get("Cache-Control"), "no-store") {
		t.Fatalf("admindinkes1 /dinkes/jejak = %d Cache-Control=%q, want 200 no-store", code, h.Get("Cache-Control"))
	}
	for _, mau := range []string{"EXPORT_DATA Formulir 11", "dinkes1", "Kabupaten", "&lt;script&gt;alert(1)&lt;/script&gt;", `href="/dinkes/jejak"`} {
		if !strings.Contains(body, mau) {
			t.Errorf("jejak tidak memuat %q", mau)
		}
	}
	if strings.Contains(body, "<script>alert(1)") {
		t.Error("target tidak di-escape")
	}
	if e, ada := entriTerbaru(entriPeran(t, *pc, "dinkes_bidang"), "VIEW A-Dinkes jejak"); !ada || e.FacilityID != "" {
		t.Errorf("VIEW A-Dinkes jejak = %+v ada=%v, want FacilityID kosong", e, ada)
	}
	// Filter awalan aksi; filter berbahaya tidak dipantulkan mentah.
	_, sar, _ := ad.get(t, "/dinkes/jejak?aksi=EXPORT_DATA", nil)
	if !strings.Contains(sar, "EXPORT_DATA Formulir 11") || strings.Contains(sar, "VIEW A-Dinkes uji") {
		t.Error("filter ?aksi=EXPORT_DATA tidak menyaring")
	}
	_, nakal, _ := ad.get(t, "/dinkes/jejak?aksi="+url.QueryEscape("<script>x</script>"), nil)
	if strings.Contains(nakal, "<script>x") || !strings.Contains(nakal, "Filter aksi tidak dipakai") {
		t.Error("filter berbahaya dipantulkan atau tidak ditolak")
	}
	_, panjang, _ := ad.get(t, "/dinkes/jejak?aksi="+strings.Repeat("A", 41), nil)
	if !strings.Contains(panjang, "Filter aksi tidak dipakai") {
		t.Error("filter 41 karakter harus ditolak")
	}

	// Bidang lain 403 dengan DENIED.
	for _, u := range []string{"dinkes1", "dinkes2"} {
		k := masuk(t, srv, u)
		if code, _, _ := k.get(t, "/dinkes/jejak", nil); code != http.StatusForbidden {
			t.Errorf("%s /dinkes/jejak = %d, want 403", u, code)
		}
	}
	if _, ada := entriTerbaru(entriPeran(t, *pc, "dinkes_bidang"), "DENIED VIEW A-Dinkes jejak"); !ada {
		t.Error("DENIED VIEW A-Dinkes jejak tidak tercatat")
	}
	// Peran Puskesmas 403 (izin Dinkes), tanpa sesi dialihkan.
	for _, u := range []string{"kapus1", "admin1", "dokter1"} {
		if code, _, _ := masuk(t, srv, u).get(t, "/dinkes/jejak", nil); code != http.StatusForbidden {
			t.Errorf("%s /dinkes/jejak = %d, want 403", u, code)
		}
	}
	if code, _, _ := tamu(t, srv).getTahan(t, "/dinkes/jejak"); code != http.StatusSeeOther {
		t.Errorf("tanpa sesi = %d, want 303", code)
	}
}
