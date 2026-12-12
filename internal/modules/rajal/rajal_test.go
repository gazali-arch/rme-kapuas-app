package rajal_test

import (
	"errors"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"strings"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

func katalog(t *testing.T) *rajal.Catalog {
	t.Helper()
	c, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	return c
}

func stores(t *testing.T) (*loket.Store, *rajal.Store) {
	t.Helper()
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	return lk, rajal.NewStore(lk, katalog(t))
}

// Konsistensi data klinis: setiap rujukan dalam CSV harus menunjuk data yang ada.
func TestKonsistensiKatalog(t *testing.T) {
	c := katalog(t)
	if len(c.Templates) != 5 {
		t.Errorf("template = %d, want 5", len(c.Templates))
	}
	opsiEdukasi := map[string]bool{}
	for _, e := range rajal.OpsiEdukasi {
		opsiEdukasi[e] = true
	}
	for _, tpl := range c.Templates {
		if _, ok := c.ICD(tpl.Kode); !ok {
			t.Errorf("template %s: kode ICD-10 tidak ada", tpl.Kode)
		}
		if tpl.Sumber == "" || tpl.S == "" || tpl.O == "" || tpl.A == "" || tpl.P == "" || tpl.RujukBila == "" {
			t.Errorf("template %s: ada kolom wajib kosong", tpl.Kode)
		}
		for _, e := range tpl.Edukasi {
			if !opsiEdukasi[e] {
				t.Errorf("template %s: edukasi %q bukan pilihan di formulir", tpl.Kode, e)
			}
		}
		if len(c.Paket(tpl.Kode)) == 0 {
			t.Errorf("template %s: tidak ada paket resep", tpl.Kode)
		}
	}
	for kolom, frasa := range c.Frasa {
		if len(frasa) == 0 {
			t.Errorf("frasa %s kosong", kolom)
		}
	}
	for _, k := range []string{"f_kepala", "f_mata", "f_tht", "f_leher", "f_dada", "f_perut", "f_ekstremitas", "f_kulit"} {
		if c.Normal[k] == "" {
			t.Errorf("teks normal %s tidak ada", k)
		}
	}
}

func TestCariICD(t *testing.T) {
	c := katalog(t)
	tests := []struct {
		q, first string
		tuntas   bool
	}{
		{"hipertensi", "I10", true},
		{"ispa", "J00", false},
		{"gastritis", "K29", true},
		{"K29.7", "K29.7", true},
		{"diabetes melitus tipe 2", "E11", true},
	}
	for _, tc := range tests {
		got := c.CariICD(tc.q, 15)
		if len(got) == 0 {
			t.Errorf("%q: tidak ada hasil", tc.q)
			continue
		}
		if got[0].Kode != tc.first {
			t.Errorf("%q: pertama %s, want %s", tc.q, got[0].Kode, tc.first)
		}
		if tc.tuntas && !got[0].Tuntas {
			t.Errorf("%q: %s harus bertanda 144 FKTP", tc.q, got[0].Kode)
		}
	}
	for _, h := range c.CariICD("ispa", 50) {
		if strings.Contains(strings.ToLower(h.Display), "epispadias") {
			t.Error("pencarian harus per awal kata: 'ispa' tidak boleh cocok dengan 'epispadias'")
		}
	}
	if c.CariICD("a", 10) != nil {
		t.Error("kata cari satu huruf tidak boleh menghasilkan apa pun")
	}
}

func TestCariObat(t *testing.T) {
	c := katalog(t)
	got := c.CariObat("paracetamol 500", 10)
	if len(got) == 0 || got[0].Kode != "92001267" {
		t.Errorf("paracetamol 500: %+v", got)
	}
	if c.CariObat("x", 5) != nil {
		t.Error("pencarian satu huruf harus kosong")
	}
}

func TestValidasiDanIMT(t *testing.T) {
	tests := []struct {
		nama    string
		f       map[string]string
		wantErr []string
	}{
		{"semua wajar", map[string]string{"td_sis": "120", "td_dia": "80", "suhu": "36,8", "nadi": "80", "napas": "18", "tb": "170", "bb": "65"}, nil},
		{"kosong dilewati", map[string]string{}, nil},
		{"bukan angka", map[string]string{"suhu": "abc"}, []string{"suhu"}},
		{"suhu di luar rentang", map[string]string{"suhu": "50"}, []string{"suhu"}},
		{"diastolik lebih tinggi", map[string]string{"td_sis": "80", "td_dia": "120"}, []string{"td_dia"}},
		{"nadi 900", map[string]string{"nadi": "900"}, []string{"nadi"}},
	}
	for _, tc := range tests {
		t.Run(tc.nama, func(t *testing.T) {
			got := rajal.Validasi(tc.f)
			if len(got) != len(tc.wantErr) {
				t.Fatalf("galat = %v, want kunci %v", got, tc.wantErr)
			}
			for _, k := range tc.wantErr {
				if got[k] == "" {
					t.Errorf("kunci %s tidak ada: %v", k, got)
				}
			}
		})
	}
	if got := rajal.IMT(map[string]string{"tb": "170", "bb": "65"}); got != "22.5" {
		t.Errorf("IMT = %q, want 22.5", got)
	}
	if got := rajal.IMT(map[string]string{"tb": "170"}); got != "" {
		t.Errorf("IMT tanpa BB = %q, want kosong", got)
	}
}

func TestPORISPA(t *testing.T) {
	if !rajal.Antibiotik("Amoxicillin Trihydrate 250 mg Kapsul") || rajal.Antibiotik("Paracetamol 500 mg Tablet") {
		t.Error("deteksi antibiotik salah")
	}
	ispa := []rajal.Dx{{Kode: "J00"}}
	if !rajal.ISPANonPneumonia(ispa) {
		t.Error("J00 adalah ISPA non-pneumonia")
	}
	if rajal.ISPANonPneumonia(append(ispa, rajal.Dx{Kode: "J18.9"})) {
		t.Error("ISPA disertai pneumonia (J18) bukan non-pneumonia")
	}
	if rajal.ISPANonPneumonia([]rajal.Dx{{Kode: "I10"}}) {
		t.Error("hipertensi bukan ISPA")
	}
}

func TestKesiapanLunak(t *testing.T) {
	e := rajal.Encounter{Fields: map[string]string{}, Multi: map[string][]string{}}
	w := rajal.Kesiapan(e, loket.Pasien{}, "BPJS")
	kode := map[string]bool{}
	for _, p := range w {
		kode[p.Kode] = true
	}
	for _, want := range []string{"keluhan", "ttv", "dx", "nik", "akhir"} {
		if !kode[want] {
			t.Errorf("peringatan %q harus ada pada pemeriksaan kosong", want)
		}
	}
	e.Fields = map[string]string{"keluhan_utama": "batuk", "td_sis": "120", "prognosis": "Ad bonam (baik)", "cara_keluar": "Pulang"}
	e.Dx = []rajal.Dx{{Kode: "J00"}}
	e.Resep = []rajal.Resep{{Kfa: "92001240", Nama: "Amoxicillin Trihydrate 250 mg Kapsul"}}
	w = rajal.Kesiapan(e, loket.Pasien{NIK: "9999000000000001"}, "UMUM")
	kode = map[string]bool{}
	for _, p := range w {
		kode[p.Kode] = true
	}
	if !kode["por-92001240"] {
		t.Errorf("peringatan antibiotik ISPA harus muncul: %v", w)
	}
	if kode["resep-92001240"] {
		t.Error("resep tanpa dosis bukan lagi peringatan lunak, melainkan syarat wajib (ResepBelumLengkap)")
	}
	if s := rajal.ResepBelumLengkap(e); len(s) != 1 || !strings.Contains(s[0], "dosis dan jumlah belum diisi") {
		t.Errorf("ResepBelumLengkap = %v", s)
	}
	e.Resep[0].Dosis, e.Resep[0].Jumlah = "3 x 1 kapsul", 15
	if s := rajal.ResepBelumLengkap(e); len(s) != 0 {
		t.Errorf("resep lengkap masih dianggap kurang: %v", s)
	}
	e.Resep[0].Jumlah = 0
	if s := rajal.ResepBelumLengkap(e); len(s) != 1 || !strings.Contains(s[0], "jumlah belum diisi") {
		t.Errorf("resep tanpa jumlah = %v", s)
	}
	if kode["keluhan"] || kode["dx"] || kode["nik"] {
		t.Errorf("peringatan yang sudah dipenuhi tidak boleh muncul: %v", w)
	}
}

func TestTemplateDanKunci(t *testing.T) {
	lk, s := stores(t)
	const vid = "V-0002"
	if err := lk.UbahStatus(vid, "DIPERIKSA", audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	if err := s.TerapkanTemplate(vid, "J00", audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	if err := s.TerapkanTemplate(vid, "J00", audit.Sebagai("dokter")); err != nil { // dua kali tidak menggandakan
		t.Fatal(err)
	}
	e := s.Get(vid)
	if len(e.Dx) != 1 || e.Dx[0].Kode != "J00" {
		t.Errorf("diagnosis = %+v", e.Dx)
	}
	if len(e.Resep) != 2 {
		t.Errorf("resep paket ISPA = %d, want 2 (tanpa antibiotik)", len(e.Resep))
	}
	for _, r := range e.Resep {
		if rajal.Antibiotik(r.Nama) {
			t.Errorf("paket ISPA tidak boleh berisi antibiotik: %s", r.Nama)
		}
	}
	if e.Fields["soap_s"] == "" || len(e.Multi["edukasi"]) == 0 {
		t.Error("SOAP dan edukasi harus terisi dari template")
	}
	// Teks yang sudah diisi dokter tidak ditimpa template.
	if err := s.Simpan(vid, "soap", map[string]string{"soap_s": "Catatan dokter"}, nil, audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	if err := s.TerapkanTemplate(vid, "K29.7", audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	if got := s.Get(vid).Fields["soap_s"]; got != "Catatan dokter" {
		t.Errorf("soap_s tertimpa template: %q", got)
	}
	// Isian di luar daftar putih diabaikan.
	if err := s.Simpan(vid, "anamnesis", map[string]string{"keluhan_utama": "batuk", "nama_aneh": "x"}, nil, audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	if _, ada := s.Get(vid).Fields["nama_aneh"]; ada {
		t.Error("isian di luar daftar putih tersimpan")
	}
	if err := s.Simpan(vid, "bagian-palsu", nil, nil, audit.Sebagai("dokter")); err == nil {
		t.Error("bagian tidak dikenal harus ditolak")
	}
	// Selesai: status kunjungan berubah dan semua perubahan berikutnya ditolak.
	if err := s.Selesai(vid, []string{"akhir"}, audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	b, _ := lk.KunjunganByID(vid)
	if b.K.Status != "SELESAI" {
		t.Errorf("status kunjungan = %s, want SELESAI", b.K.Status)
	}
	for nama, err := range map[string]error{
		"simpan":   s.Simpan(vid, "anamnesis", map[string]string{"keluhan_utama": "ubah"}, nil, audit.Sebagai("dokter")),
		"tambahDx": s.TambahDx(vid, "I10", "", audit.Sebagai("dokter")),
		"hapusDx":  s.HapusDx(vid, 0, audit.Sebagai("dokter")),
		"resep":    s.TambahResep(vid, "92001267", audit.Sebagai("dokter")),
		"template": s.TerapkanTemplate(vid, "I10", audit.Sebagai("dokter")),
		"selesai":  s.Selesai(vid, nil, audit.Sebagai("dokter")),
	} {
		if !errors.Is(err, rajal.ErrTerkunci) {
			t.Errorf("%s setelah selesai: err = %v, want ErrTerkunci", nama, err)
		}
	}
	if got := s.Get(vid).Fields["keluhan_utama"]; got != "batuk" {
		t.Errorf("isian berubah setelah terkunci: %q", got)
	}
}

func TestDiagnosisUtamaDanResep(t *testing.T) {
	_, s := stores(t)
	const vid = "V-0003"
	for _, k := range []string{"I10", "E11"} {
		if err := s.TambahDx(vid, k, "", audit.Sebagai("dokter")); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.TambahDx(vid, "I10", "", audit.Sebagai("dokter")); err == nil {
		t.Error("diagnosis ganda harus ditolak")
	}
	if err := s.TambahDx(vid, "ZZZ99", "", audit.Sebagai("dokter")); err == nil {
		t.Error("kode ICD tidak dikenal harus ditolak")
	}
	if err := s.UtamakanDx(vid, 1, audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	if got := s.Get(vid).Dx[0].Kode; got != "E11" {
		t.Errorf("diagnosis utama = %s, want E11", got)
	}
	if err := s.TambahResep(vid, "92001058", audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	if err := s.UbahResep(vid, 0, "1 x 1", "pagi", 1000, audit.Sebagai("dokter")); err == nil {
		t.Error("jumlah 1000 harus ditolak")
	}
	if err := s.UbahResep(vid, 0, "1 x 1", "pagi", 30, audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	if r := s.Get(vid).Resep[0]; r.Dosis != "1 x 1" || r.Jumlah != 30 {
		t.Errorf("resep = %+v", r)
	}
}
