package rajal_test

import (
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

func kodeTB(w []rajal.Peringatan) string {
	var s []string
	for _, x := range w {
		s = append(s, x.Kode)
	}
	return strings.Join(s, ",")
}

func TestDxTB(t *testing.T) {
	if !rajal.DxTB([]rajal.Dx{{Kode: "A15.0"}}) || !rajal.DxTB([]rajal.Dx{{Kode: "J06.9"}, {Kode: "A16.2"}}) || !rajal.DxTB([]rajal.Dx{{Kode: "A19.9"}}) {
		t.Error("A15 sampai A19 adalah tuberkulosis")
	}
	if rajal.DxTB([]rajal.Dx{{Kode: "A09"}, {Kode: "J18.9"}, {Kode: "A20.0"}}) {
		t.Error("kode bukan TB tidak boleh dianggap TB")
	}
}

func TestPeringatanTB(t *testing.T) {
	kosong := rajal.Encounter{Fields: map[string]string{}}
	if got := rajal.PeringatanTB(kosong); len(got) != 0 {
		t.Errorf("tanpa Dx TB dan tanpa isian TB tidak ada peringatan: %q", kodeTB(got))
	}
	e := rajal.Encounter{Fields: map[string]string{}, Dx: []rajal.Dx{{Kode: "A15.0"}}}
	if got := kodeTB(rajal.PeringatanTB(e)); got != "tb-bakteri,tb-hiv,tb-klasifikasi,tb-registrasi,tb-sitb" {
		t.Errorf("Dx TB tanpa isian = %q", got)
	}
	e.Fields = map[string]string{"tb_periksa": "TCM TB", "tb_hasil_tcm": "MTB terdeteksi, rifampisin resistan", "tb_hiv": "Hasil negatif dalam 2 bulan terakhir",
		"tb_klasifikasi": "Terkonfirmasi bakteriologis", "tb_sitb": "ya", "tb_riwayat": "Kambuh", "tb_lokasi": "TB paru"}
	if got := kodeTB(rajal.PeringatanTB(e)); got != "tb-rr" {
		t.Errorf("RR lengkap = %q", got)
	}
	e.Fields["tb_hasil_tcm"] = "MTB terdeteksi, rifampisin indeterminate"
	if got := kodeTB(rajal.PeringatanTB(e)); got != "tb-indet" {
		t.Errorf("indeterminate = %q", got)
	}
	e.Fields["tb_hasil_tcm"] = "MTB terdeteksi, rifampisin sensitif"
	if got := rajal.PeringatanTB(e); len(got) != 0 {
		t.Errorf("sensitif dan lengkap = %q", kodeTB(got))
	}
	// Terduga TB tanpa diagnosis: hanya pemeriksaan bakteriologis yang diingatkan.
	t2 := rajal.Encounter{Fields: map[string]string{"tb_g_batuk2m": "ya"}}
	if got := kodeTB(rajal.PeringatanTB(t2)); got != "tb-bakteri" {
		t.Errorf("terduga TB = %q", got)
	}
}

func TestKodeTB(t *testing.T) {
	c := katalog(t)
	if n := len(c.KodeTB()); n != 22+11 {
		t.Errorf("isian TB = %d", n)
	}
	if n := rajal.GejalaUtamaTB(map[string]string{"tb_g_batuk2m": "ya", "tb_g_dahak": "ya", "tb_g_demam": "ya"}); n != 2 {
		t.Errorf("gejala utama = %d, want 2 (demam bukan gejala utama)", n)
	}
}

func TestPadananSatusehatTB(t *testing.T) {
	c := katalog(t)
	// Setiap pilihan hasil akhir pengobatan di layar punya kode (Tabel 21 lampiran).
	hasil := map[string]string{"Sembuh": "371001000", "Pengobatan lengkap": "182992009", "Pengobatan gagal": "CP000094",
		"Meninggal": "419099009", "Putus obat": "399307001", "Tidak dievaluasi": "CP000096"}
	for _, o := range rajal.OpsiHasilAkhirTB {
		x, ok := c.KodeTBDariPilihan("hasil_akhir_pengobatan", o)
		if !ok || x.Kode != hasil[o] {
			t.Errorf("hasil akhir %q = %+v (ok=%v), want kode %s", o, x, ok, hasil[o])
		}
	}
	riwayat := map[string]string{"Kambuh": "relapse", "Pengobatan setelah gagal": "failure", "Setelah loss to follow up": "loss-to-follow-up",
		"Kasus lain-lain": "other", "Riwayat pengobatan tidak diketahui": "unknown"}
	for o, want := range riwayat {
		if x, ok := c.KodeTBDariPilihan("riwayat_pengobatan_tb", o); !ok || x.Kode != want {
			t.Errorf("riwayat %q = %+v, want %s", o, x, want)
		}
	}
	if x, ok := c.KodeTBDariPilihan("riwayat_pengobatan_tb", rajal.OpsiRiwayatTB[0]); !ok || x.Kode != "new" {
		t.Errorf("kasus baru = %+v", x)
	}
	for o, want := range map[string]string{"TCM TB": "89371-9", "Mikroskopis BTA": "11545-1", "Biakan": "X099388"} {
		if x, ok := c.KodeTBDariPilihan("jenis_pemeriksaan", o); !ok || x.Kode != want {
			t.Errorf("pemeriksaan %q = %+v, want %s", o, x, want)
		}
	}
	// Pilihan yang tidak sama satu lawan satu sengaja tanpa kode.
	for _, o := range []string{"Belum diperiksa", "Dirujuk untuk TCM"} {
		if _, ok := c.KodeTBDariPilihan("jenis_pemeriksaan", o); ok {
			t.Errorf("%q tidak boleh punya kode", o)
		}
	}
	if _, ok := c.KodeTBDariPilihan("hasil_mikroskopis", "Positif"); ok {
		t.Error("BTA Positif di layar tidak membedakan 1+, 2+, 3+; tidak boleh dipetakan")
	}
	for kel, n := range map[string]int{"paduan_oat": 8, "bentuk_oat": 3, "paduan_pengobatan": 76, "riwayat_pengobatan_tb": 10,
		"kriteria_terduga_tb_ro": 12, "jenis_contoh_uji": 9, "hasil_akhir_pengobatan": 6} {
		if got := len(c.KodePilihanTB(kel)); got != n {
			t.Errorf("kelompok %s = %d kode, want %d", kel, got, n)
		}
	}
}

func TestTCMSatusehat(t *testing.T) {
	c := katalog(t)
	cek := map[string][]string{
		"MTB tidak terdeteksi":                     {"88874-3/LA11883-8/NEG"},
		"MTB terdeteksi, rifampisin sensitif":      {"88874-3/LA11882-0/", "89372-7/LA11883-8/X099770"},
		"MTB terdeteksi, rifampisin resistan":      {"88874-3/LA11882-0/", "89372-7/LA11882-0/X099771"},
		"MTB terdeteksi, rifampisin indeterminate": {"88874-3/LA11882-0/", "89372-7/LA11884-6/X099772"},
	}
	for hasil, want := range cek {
		got, ok := c.TCMSatusehat(hasil)
		if !ok || len(got) != len(want) {
			t.Errorf("TCM %q = %d langkah (ok=%v), want %d", hasil, len(got), ok, len(want))
			continue
		}
		for i, g := range got {
			if s := g.KodePengamatan + "/" + g.KodeNilai + "/" + g.KodeInterpretasi; s != want[i] || g.AlasanKosong {
				t.Errorf("TCM %q langkah %d = %s, want %s", hasil, i+1, s, want[i])
			}
		}
	}
	// Pilihan layar yang menggabungkan tiga keadaan tanpa hasil tidak boleh dipetakan ke satu kode.
	if _, ok := c.TCMSatusehat("Tidak ada hasil, error, atau invalid"); ok {
		t.Error("pilihan gabungan tanpa hasil tidak boleh dipetakan")
	}
	// Setiap pilihan layar selain pilihan gabungan punya padanan.
	for _, o := range rajal.OpsiHasilTCM[:4] {
		if _, ok := c.TCMSatusehat(o); !ok {
			t.Errorf("pilihan %q tanpa padanan", o)
		}
	}
	kosong := 0
	for _, x := range c.TBTCM {
		if x.AlasanKosong {
			kosong++
		}
	}
	if kosong != 3 {
		t.Errorf("alasan kosong = %d, want 3 (invalid, error, tidak ada hasil)", kosong)
	}
}
