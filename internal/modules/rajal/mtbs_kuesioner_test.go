package rajal_test

import (
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

func TestKuesionerMTBS(t *testing.T) {
	c := katalog(t)
	tanya := map[string]int{}
	obs := map[string]string{}
	for _, kel := range []string{rajal.KelompokMTBM, rajal.KelompokMTBS} {
		for _, d := range c.DomainKelompok(kel) {
			tanya[d.Kode] = len(d.Pertanyaan)
			obs[d.Kode] = d.KodeObservasi
		}
	}
	for dom, n := range map[string]int{"DIARE_M": 1, "BB_MINUM": 1, "BATUK": 1, "DIARE_S": 1, "DEMAM": 2, "CAMPAK": 1, "TUMBUH": 1, "GAWAT": 0} {
		if tanya[dom] != n {
			t.Errorf("pertanyaan %s = %d, want %d", dom, tanya[dom], n)
		}
	}
	for dom, want := range map[string]string{"GAWAT": "OC000089", "BATUK": "OC000091", "INFEKSI": "OC000126", "HIV_S": "254387007", "TUMBUH": ""} {
		if obs[dom] != want {
			t.Errorf("kode observasi %s = %q, want %q", dom, obs[dom], want)
		}
	}
	kode := "," + strings.Join(c.KodeMTBS(), ",") + ","
	for _, want := range []string{"mtbs_DEMAM_malaria", "mtbs_BB_MINUM_ibu_hiv", "mtbs_BATUK_keluhan"} {
		if !strings.Contains(kode, ","+want+",") {
			t.Errorf("daftar putih MTBS tidak memuat %s", want)
		}
	}
	// Kode klasifikasi dari contoh Postman.
	for k, want := range map[string]string{"GAWAT_2": "OV000137", "BATUK_3": "OV000288", "ANEMIA_3": "860635002", "BB_MINUM_2": "OV000204"} {
		if p := c.PadananSatusehatMTBS(k); len(p) != 1 || p[0].Kode != want {
			t.Errorf("padanan %s = %+v, want %s", k, p, want)
		}
	}

	peringatan := func(f map[string]string) string {
		var s []string
		for _, w := range c.PeringatanMTBS(rajal.Encounter{Fields: f}, rajal.KelompokMTBS, true) {
			s = append(s, w.Kode)
		}
		return strings.Join(s, ",")
	}
	dasar := map[string]string{"mtbs_DEMAM_ada": "ya", "mtbs_DEMAM_klas": "Demam Mungkin Bukan Malaria", "mtbs_DEMAM_warna": "Hijau"}
	got := peringatan(dasar)
	if !strings.Contains(got, "mtbs-tanya-DEMAM-keluhan") || !strings.Contains(got, "mtbs-tanya-DEMAM-malaria") {
		t.Errorf("pertanyaan demam belum dijawab = %q", got)
	}
	dasar["mtbs_DEMAM_keluhan"], dasar["mtbs_DEMAM_malaria"] = "ya", "tidak"
	if got := peringatan(dasar); strings.Contains(got, "mtbs-tanya-") {
		t.Errorf("pertanyaan sudah dijawab = %q", got)
	}
	// Bagian yang tidak diperiksa tidak meminta jawaban pertanyaan.
	dasar["mtbs_BATUK_ada"] = "tidak"
	if got := peringatan(dasar); strings.Contains(got, "mtbs-tanya-BATUK") {
		t.Errorf("bagian tidak diperiksa = %q", got)
	}
}
