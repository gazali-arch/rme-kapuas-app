package dokumen

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

func rujukanHIVUji() (loket.Unit, loket.Baris, rajal.Encounter, time.Time) {
	now := time.Date(2026, 12, 15, 2, 0, 0, 0, time.UTC)
	b := loket.Baris{K: loket.Kunjungan{ID: "V-0010", Daftar: now, Penjamin: "UMUM", PoliKode: "UMUM"},
		P: loket.Pasien{Nama: "Pasien Dummy", JK: "L"}}
	e := rajal.Encounter{PemeriksaID: "u-1", Fields: map[string]string{"rtl": "Rujuk ke FKRTL", "tujuan_rujuk": "RSUD", "tindakan": "Edukasi"},
		Dx:    []rajal.Dx{{Kode: "J06.9", Display: "ISPA"}, {Kode: "B20.0", Display: "HIV disease resulting in mycobacterial infection"}},
		Resep: []rajal.Resep{{Kfa: "92000892", Nama: "Dolutegravir 50 mg"}, {Kfa: "92001267", Nama: "Paracetamol 500 mg"}}}
	return loket.Unit{ID: "pkm-mantangai", Nama: "Puskesmas Mantangai", Kode: "P6203"}, b, e, now
}

// Data yang dikirim ke Typst bagi yang tak berhak tidak memuat kode B20, nama diagnosis HIV, atau nama obat; bagi yang
// berhak lengkap.
func TestDataRujukanHIV(t *testing.T) {
	u, b, e, now := rujukanHIVUji()
	lengkap, err := json.Marshal(DataRujukanUntuk(u, b, e, now, true))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"B20.0", "mycobacterial", "Dolutegravir", "Paracetamol", "J06.9", "Edukasi"} {
		if !strings.Contains(string(lengkap), want) {
			t.Errorf("rujukan lengkap tanpa %q: %s", want, lengkap)
		}
	}
	d := DataRujukanUntuk(u, b, e, now, false)
	samar, err := json.Marshal(d)
	if err != nil {
		t.Fatal(err)
	}
	for _, larang := range []string{"B20", "mycobacterial", "HIV", "Dolutegravir", "Paracetamol", "92000892"} {
		if strings.Contains(string(samar), larang) {
			t.Errorf("rujukan tersamar memuat %q: %s", larang, samar)
		}
	}
	if len(d.Diagnosa) != 2 || d.Diagnosa[0] != "J06.9 ISPA" || d.Diagnosa[1] != rajal.TeksDxSensitif {
		t.Errorf("diagnosa tersamar = %v", d.Diagnosa)
	}
	if !strings.Contains(d.Diberikan, rajal.TeksResepHIV) || !strings.Contains(d.Diberikan, "Edukasi") {
		t.Errorf("diberikan = %q", d.Diberikan)
	}
	if string(lengkap) == string(samar) {
		t.Error("data lengkap dan tersamar sama")
	}
	// Data asli tidak berubah.
	if e.Dx[1].Kode != "B20.0" || e.Resep[0].Nama != "Dolutegravir 50 mg" {
		t.Error("penyamaran mengubah data asli")
	}
	// DataRujukan (tanpa penyamaran) sama dengan versi berhak.
	if got, _ := json.Marshal(DataRujukan(u, b, e, now)); string(got) != string(lengkap) {
		t.Error("DataRujukan berbeda dari DataRujukanUntuk(true)")
	}
}

// Kunjungan non-HIV tetap lengkap bagi siapa pun, dan verifikasi publik (rincianRujukan) tidak memuat diagnosis atau obat.
func TestDataRujukanNonHIVDanVerifikasi(t *testing.T) {
	u, b, e, now := rujukanHIVUji()
	e.Dx = e.Dx[:1]
	e.Resep = e.Resep[1:]
	d := DataRujukanUntuk(u, b, e, now, false)
	if len(d.Diagnosa) != 1 || d.Diagnosa[0] != "J06.9 ISPA" || !strings.Contains(d.Diberikan, "Paracetamol 500 mg") {
		t.Errorf("non-HIV tersamar: %+v", d)
	}
	e2 := e
	e2.Dx = []rajal.Dx{{Kode: "B20.0", Display: "HIV"}}
	e2.Resep = []rajal.Resep{{Nama: "Dolutegravir 50 mg"}}
	for _, p := range rincianRujukan(temuanRujukan{B: b, E: e2, U: u}, now) {
		if strings.Contains(p.Nilai+p.Label, "B20") || strings.Contains(p.Nilai+p.Label, "Dolutegravir") {
			t.Errorf("verifikasi publik memuat data klinis: %+v", p)
		}
	}
}

// Hak ditentukan sesi pengunduh: dokter pemeriksa dan petugas Poli TB lolos; perawat, dokter lain, dan tanpa sesi tidak.
func TestBolehHIVRujukan(t *testing.T) {
	_, b, e, _ := rujukanHIVUji()
	sess := func(peran, uid string) auth.Session {
		return auth.Session{UserID: uid, Aktif: auth.Penugasan{Peran: peran}}
	}
	cases := []struct {
		nama string
		s    auth.Session
		ada  bool
		want bool
	}{
		{"dokter pemeriksa", sess("dokter", "u-1"), true, true},
		{"dokter lain", sess("dokter", "u-2"), true, false},
		{"perawat", sess("perawat", "u-3"), true, false},
		{"tanpa sesi", auth.Session{}, false, false},
	}
	for _, c := range cases {
		if got := rajal.BolehHIV(c.s, c.ada, b, e); got != c.want {
			t.Errorf("%s: BolehHIV = %v, want %v", c.nama, got, c.want)
		}
	}
	tb := b
	tb.K.PoliKode = rajal.PoliTB
	if !rajal.BolehHIV(sess("perawat", "u-3"), true, tb, e) {
		t.Error("petugas Poli TB harus lolos")
	}
}
