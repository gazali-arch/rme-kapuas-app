package rajal_test

import (
	"os"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestKatalogIndera(t *testing.T) {
	c := katalog(t)
	if n := len(c.Indera.Kode); n != 49 {
		t.Errorf("kode registrasi mata dan telinga = %d, mau 49", n)
	}
	if n, m := len(c.KodeInderaTunggal()), len(c.KodeInderaGanda()); n != 71 || m != 4 {
		t.Errorf("isian tunggal %d ganda %d, mau 71 dan 4", n, m)
	}
	// Tidak boleh menduplikasi isian skrining PTM (mt_*): kode isian tidak sama dan tidak ada visus tanpa koreksi atau pinhole.
	for _, x := range c.Indera.Isian {
		for _, m := range c.PTMMata {
			if x.Kode == m.Kode {
				t.Errorf("isian %s sama dengan isian PTM mt_%s", x.Kode, m.Kode)
			}
		}
		if strings.HasPrefix(x.Kode, "visus_ka") || strings.HasPrefix(x.Kode, "visus_ki") || strings.HasPrefix(x.Kode, "pinhole") ||
			strings.HasPrefix(x.Kode, "shadow") || strings.HasPrefix(x.Kode, "berbisik") || strings.HasPrefix(x.Kode, "serumen") || strings.HasPrefix(x.Kode, "omsk") {
			t.Errorf("isian %s sudah ada di skrining PTM", x.Kode)
		}
	}
	// Daftar tajam penglihatan dipakai ulang dari ptm-visus.csv.
	for _, x := range c.Indera.Isian {
		if x.Jenis == "visus" && (len(x.Pilihan) != len(c.PTMVisus) || x.Pilihan[0] != "6/6") {
			t.Errorf("%s: pilihan visus = %v", x.Kode, x.Pilihan)
		}
	}
	// Kode hanya dari Postman 31 dan 32.
	cek := []struct{ kel, label, sistem, kode string }{
		{"tindakan_mata", "Operasi pengangkatan katarak", "http://hl7.org/fhir/sid/icd-9-cm", "13.6"},
		{"tindakan_telinga", "Pemasangan alat bantu dengar", "http://hl7.org/fhir/sid/icd-9-cm", "95.48"},
		{"tindakan_telinga", "Mastoidektomi radikal", "http://hl7.org/fhir/sid/icd-9-cm", "20.42"},
		{"tipe_ka", "Tuli konduktif", "http://snomed.info/sct", "1010236009"},
		{"tipe_ki", "Tuli konduktif", "http://snomed.info/sct", "1010238005"},
		{"ambang_tingkat", "Gangguan dengar berat", "http://snomed.info/sct", "3561000119106"},
		{"fungsi_alat", "Garpu tala", "http://terminology.kemkes.go.id", "TK000136"},
		{"anatomi_alat", "Otoskopi", "http://terminology.kemkes.go.id", "TK000143"},
		{"akhir_pengobatan", "Pengobatan berlanjut", "http://snomed.info/sct", "266714009"},
		{"tatalaksana", "Terapi dengar atau rehabilitasi auditori", "http://snomed.info/sct", "108250004"},
	}
	for _, x := range cek {
		if p, ok := c.KodeInderaDari(x.kel, x.label); !ok || p.Kode != x.kode || p.Sistem != x.sistem {
			t.Errorf("%s/%s = %+v %v, mau %s", x.kel, x.label, p, ok, x.kode)
		}
	}
	// Pilihan tanpa kode resmi tidak ditebak: kode kosong dan ditandai perlu konfirmasi.
	for _, x := range [][2]string{{"tipe_ka", "Tuli sensorineural"}, {"ambang_tingkat", "Tingkat lain"}, {"akhir_pengobatan", "Putus berobat"},
		{"ht_stadium", "Hipertensi stadium 1"}, {"tindakan_mata", "Tindakan lain (tulis pada catatan pemeriksaan)"}} {
		p, ok := c.KodeInderaDari(x[0], x[1])
		if !ok || p.Kode != "" || p.Sistem != "" || !strings.Contains(p.Sumber, "perlu konfirmasi") {
			t.Errorf("%v harus tanpa kode dan perlu konfirmasi: %+v %v", x, p, ok)
		}
	}
	// Kategori rekapitulasi Permenkes 82/2020 bukan kode SATUSEHAT. OMSK dan serumen tidak diulang (ada di PTM).
	for _, x := range c.Indera.Isian {
		if x.Kode == "kasus_telinga" && (contains(x.Pilihan, "Otitis media supuratif kronik") || contains(x.Pilihan, "Sumbatan serumen")) {
			t.Errorf("kasus_telinga menduplikasi OMSK atau serumen PTM: %v", x.Pilihan)
		}
	}
	if p, ok := c.KodeInderaDari("kasus_mata", "Katarak"); !ok || p.Kode != "" || !strings.Contains(p.Sumber, "Permenkes 82/2020") {
		t.Errorf("kasus katarak = %+v %v", p, ok)
	}
}

func contains(l []string, v string) bool {
	for _, x := range l {
		if x == v {
			return true
		}
	}
	return false
}

func TestValidasiIndera(t *testing.T) {
	c := katalog(t)
	p := func(k string) string { return "indera_" + k }
	cek := []struct {
		nama  string
		f     map[string]string
		multi map[string][]string
		galat string
	}{
		{"kosong", map[string]string{}, nil, ""},
		{"lengkap", map[string]string{p("dm"): "Ya", p("dm_obat"): "Ya", p("dm_terkontrol"): "Tidak", p("koreksi_sferis_ka"): "-4,50", p("koreksi_silinder_ka"): "0", p("koreksi_axis_ka"): "180",
			p("visus_koreksi_ka"): "6/9", p("dekat_jaeger_ka"): "Jaeger type 3", p("dekat_add_ka"): "+2.00", p("tio_ka"): "26", p("ambang_ka"): "57,5", p("dx_mata_ka"): "h26.9",
			p("tindakan_mata_waktu"): "2024-08-28T09:00", p("tindakan_mata_ka"): "Operasi pengangkatan katarak", p("gestasi"): "40", p("bbl"): "3000"},
			map[string][]string{p("anatomi_alat"): {"Otoskopi"}}, ""},
		{"pilihan asing", map[string]string{p("tipe_ka"): "Tuli semu"}, nil, p("tipe_ka")},
		{"multi asing", nil, map[string][]string{p("fungsi_alat"): {"Sinar X"}}, p("fungsi_alat")},
		{"visus di luar daftar", map[string]string{p("visus_koreksi_ki"): "6/30"}, nil, p("visus_koreksi_ki")},
		{"sferis huruf", map[string]string{p("koreksi_sferis_ka"): "minus"}, nil, p("koreksi_sferis_ka")},
		{"sferis tiga desimal", map[string]string{p("koreksi_sferis_ka"): "-4,125"}, nil, p("koreksi_sferis_ka")},
		{"sferis kosong sesudah tanda", map[string]string{p("resep_sferis_ki"): "-"}, nil, p("resep_sferis_ki")},
		{"sferis tiga digit", map[string]string{p("resep_sferis_ki"): "100"}, nil, p("resep_sferis_ki")},
		{"axis di atas 180", map[string]string{p("koreksi_axis_ka"): "181"}, nil, p("koreksi_axis_ka")},
		{"axis desimal", map[string]string{p("resep_axis_ki"): "90,5"}, nil, p("resep_axis_ki")},
		{"axis negatif", map[string]string{p("resep_axis_ki"): "-1"}, nil, p("resep_axis_ki")},
		{"tio desimal", map[string]string{p("tio_ki"): "21,5"}, nil, p("tio_ki")},
		{"tio terlalu panjang", map[string]string{p("tio_ki"): "123456"}, nil, p("tio_ki")},
		{"ambang dua desimal", map[string]string{p("ambang_ki"): "57,55"}, nil, p("ambang_ki")},
		{"ambang negatif", map[string]string{p("ambang_ki"): "-5"}, nil, p("ambang_ki")},
		{"ambang di atas batas isian", map[string]string{p("ambang_ki"): "1000"}, nil, p("ambang_ki")},
		{"jam salah", map[string]string{p("tindakan_mata_waktu"): "2024-08-28 09:00"}, nil, p("tindakan_mata_waktu")},
		{"icd tidak dikenal", map[string]string{p("dx_telinga_ki"): "ZZZ9.9"}, nil, p("dx_telinga_ki")},
		{"icd kepanjangan", map[string]string{p("dx_telinga_ka"): "H66.3H66.3H66"}, nil, p("dx_telinga_ka")},
		{"jaeger kepanjangan", map[string]string{p("dekat_jaeger_ka"): strings.Repeat("a", 21)}, nil, p("dekat_jaeger_ka")},
		{"catatan 200 rune", map[string]string{p("anatomi_catatan"): strings.Repeat("é", 200)}, nil, ""},
		{"catatan 201 rune", map[string]string{p("anatomi_catatan"): strings.Repeat("é", 201)}, nil, p("anatomi_catatan")},
		{"rincian DM tanpa DM", map[string]string{p("dm_obat"): "Ya"}, nil, p("dm_obat")},
		{"rincian DM saat DM Tidak", map[string]string{p("dm"): "Tidak", p("dm_terkontrol"): "Ya"}, nil, p("dm_terkontrol")},
		{"stadium tanpa hipertensi", map[string]string{p("ht_stadium"): "Hipertensi stadium 2"}, nil, p("ht_stadium")},
	}
	for _, x := range cek {
		g := c.ValidasiIndera(x.f, x.multi)
		switch {
		case x.galat == "" && len(g) != 0:
			t.Errorf("%s: galat tak terduga %v", x.nama, g)
		case x.galat != "" && g[x.galat] == "":
			t.Errorf("%s: mau galat di %s, dapat %v", x.nama, x.galat, g)
		case x.galat != "" && len(g) != 1:
			t.Errorf("%s: galat lebih dari satu kolom: %v", x.nama, g)
		}
	}
	// Pesan galat berbahasa Indonesia dan menyebut kolomnya.
	g := c.ValidasiIndera(map[string]string{p("koreksi_axis_ka"): "181"}, nil)
	if m := g[p("koreksi_axis_ka")]; !strings.Contains(m, "Lensa uji axis mata kanan") || !strings.Contains(m, "0 sampai 180") {
		t.Errorf("pesan axis = %q", m)
	}
}

func TestPeringatanIndera(t *testing.T) {
	c := katalog(t)
	kode := func(e rajal.Encounter) string {
		var s []string
		for _, w := range c.PeringatanIndera(e) {
			s = append(s, w.Kode)
		}
		return strings.Join(s, ",")
	}
	if got := kode(rajal.Encounter{Fields: map[string]string{}}); got != "" {
		t.Errorf("tanpa isian = %q", got)
	}
	// Isian PTM (mt_) saja tidak memunculkan peringatan registrasi.
	if got := kode(rajal.Encounter{Fields: map[string]string{"mt_visus_ka": "6/6"}}); got != "" {
		t.Errorf("hanya PTM = %q", got)
	}
	e := rajal.Encounter{Fields: map[string]string{"indera_tio_ka": "18"}}
	if got := kode(e); got != "indera-dx" {
		t.Errorf("tanpa diagnosis = %q", got)
	}
	e = rajal.Encounter{Fields: map[string]string{"indera_dx_mata_ka": "H26.9", "indera_dx_telinga_ki": "h66.3"}, Dx: []rajal.Dx{{Kode: "H26.9"}}}
	got := c.PeringatanIndera(e)
	if len(got) != 1 || got[0].Kode != "indera-dx-daftar" || !strings.Contains(got[0].Pesan, "H66.3 (telinga kiri)") || strings.Contains(got[0].Pesan, "H26.9") || got[0].Bagian != "indera" {
		t.Errorf("diagnosis belum di daftar = %+v", got)
	}
	e.Dx = append(e.Dx, rajal.Dx{Kode: "H66.3"})
	if got := kode(e); got != "" {
		t.Errorf("diagnosis lengkap = %q", got)
	}
	e.Fields["indera_kacamata"] = "Ya"
	if got := kode(e); got != "indera-kacamata" {
		t.Errorf("kacamata tanpa ukuran = %q", got)
	}
	e.Fields["indera_resep_sferis_ka"] = "-4,50"
	e.Fields["indera_visus_koreksi_ka"] = "6/9"
	if got := kode(e); got != "indera-visus" {
		t.Errorf("koreksi tanpa visus PTM = %q", got)
	}
	e.Fields["mt_visus_ka"] = "6/60"
	if got := kode(e); got != "" {
		t.Errorf("lengkap = %q", got)
	}
	// Isian ganda saja sudah menandai bagian terisi.
	e2 := rajal.Encounter{Fields: map[string]string{}, Multi: map[string][]string{"indera_kasus_mata": {"Katarak"}}}
	if got := kode(e2); got != "indera-dx" {
		t.Errorf("isian ganda saja = %q", got)
	}
}

func TestSimpanIndera(t *testing.T) {
	_, s := stores(t)
	const vid = "V-0001"
	in := map[string]string{"indera_tio_ka": "18", "indera_dx_mata_ka": "H26.9", "keluhan_utama": "tidak boleh masuk", "mt_visus_ka": "6/6"}
	multi := map[string][]string{"indera_fungsi_alat": {"Garpu tala", "Audiometri"}, "hiv_populasi": {"tidak boleh masuk"}}
	if err := s.Simpan(vid, "indera", in, multi, audit.Sebagai("dokter")); err != nil {
		t.Fatal(err)
	}
	e := s.Get(vid)
	if e.Fields["indera_tio_ka"] != "18" || len(e.Multi["indera_fungsi_alat"]) != 2 || e.Fields["keluhan_utama"] != "" || e.Fields["mt_visus_ka"] != "" || len(e.Multi["hiv_populasi"]) != 0 {
		t.Errorf("simpan indera: %v %v", e.Fields, e.Multi)
	}
	if !rajal.InderaTerisi(e) {
		t.Error("InderaTerisi harus true")
	}
	if rajal.InderaTerisi(rajal.Encounter{Fields: map[string]string{"indera_tio_ka": "  "}}) {
		t.Error("isian spasi saja tidak dihitung terisi")
	}
}

// Bagian ini memakai bilangan bulat saja: tidak ada tipe float di kodenya.
func TestInderaTanpaFloat(t *testing.T) {
	b, err := os.ReadFile("indera.go")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(strings.ToLower(string(b)), "float") || strings.Contains(string(b), "panic(") {
		t.Error("indera.go tidak boleh memakai float atau panic")
	}
}
