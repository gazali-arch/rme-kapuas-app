package rajal_test

import (
	"net/url"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

func TestBacaDasarLintasSah(t *testing.T) {
	kasus := []struct {
		nama string
		f    url.Values
		want string
	}{
		{"pasien tertulis", url.Values{"dasar": {rajal.DasarPasien}, "bentuk": {rajal.BentukTertulis}}, "pasien=P-1 dasar=PERSETUJUAN_PASIEN bentuk=TERTULIS"},
		{"pasien elektronik", url.Values{"dasar": {rajal.DasarPasien}, "bentuk": {rajal.BentukElektronik}, "hubungan": {"SUAMI_ISTRI"}}, "pasien=P-1 dasar=PERSETUJUAN_PASIEN bentuk=ELEKTRONIK"},
		{"keluarga", url.Values{"dasar": {rajal.DasarKeluarga}, "bentuk": {"TERTULIS"}, "hubungan": {"AHLI_WARIS"}}, "pasien=P-1 dasar=PERSETUJUAN_KELUARGA bentuk=TERTULIS hubungan=AHLI_WARIS"},
		{"darurat", url.Values{"dasar": {rajal.DasarDarurat}, "catatan": {" kecelakaan  lalu lintas "}, "bentuk": {"TERTULIS"}}, "pasien=P-1 dasar=GAWAT_DARURAT"},
		{"darurat catatan 100", url.Values{"dasar": {rajal.DasarDarurat}, "catatan": {strings.Repeat("é", 100)}}, "pasien=P-1 dasar=GAWAT_DARURAT"},
	}
	for _, k := range kasus {
		d, gal := rajal.BacaDasarLintas(k.f)
		if len(gal) != 0 {
			t.Errorf("%s: galat %v", k.nama, gal)
			continue
		}
		if got := d.Target("P-1"); got != k.want {
			t.Errorf("%s: target = %q, want %q", k.nama, got, k.want)
		}
	}
}

func TestBacaDasarLintasTakSah(t *testing.T) {
	kasus := []struct {
		nama, kolom string
		f           url.Values
	}{
		{"kosong", "dasar", url.Values{}},
		{"alasan lama saja", "dasar", url.Values{"alasan": {"pasien rujukan"}}},
		{"dasar asing", "dasar", url.Values{"dasar": {"asal"}}},
		{"huruf kecil bukan kode baku", "dasar", url.Values{"dasar": {"gawat_darurat"}}},
		{"pasien tanpa bentuk", "bentuk", url.Values{"dasar": {rajal.DasarPasien}}},
		{"bentuk asing", "bentuk", url.Values{"dasar": {rajal.DasarPasien}, "bentuk": {"LISAN"}}},
		{"keluarga tanpa hubungan", "hubungan", url.Values{"dasar": {rajal.DasarKeluarga}, "bentuk": {"TERTULIS"}}},
		{"keluarga hubungan asing", "hubungan", url.Values{"dasar": {rajal.DasarKeluarga}, "bentuk": {"TERTULIS"}, "hubungan": {"TEMAN"}}},
		{"catatan 101", "catatan", url.Values{"dasar": {rajal.DasarDarurat}, "catatan": {strings.Repeat("é", 101)}}},
	}
	for _, k := range kasus {
		_, gal := rajal.BacaDasarLintas(k.f)
		if gal[k.kolom] == "" {
			t.Errorf("%s: tanpa galat kolom %s (got %v)", k.nama, k.kolom, gal)
		}
	}
	_, gal := rajal.BacaDasarLintas(url.Values{"dasar": {rajal.DasarKeluarga}})
	if gal["bentuk"] == "" || gal["hubungan"] == "" || gal["dasar"] != "" {
		t.Errorf("keluarga kosong harus galat bentuk dan hubungan: %v", gal)
	}
}

func TestDasarLintasHubunganBakuPasal34(t *testing.T) {
	want := []string{"SUAMI_ISTRI", "ANAK_DEWASA", "ORANG_TUA", "SAUDARA_KANDUNG", "AHLI_WARIS"}
	if len(rajal.PilihanHubunganLintas) != len(want) {
		t.Fatalf("pilihan hubungan = %d, want %d", len(rajal.PilihanHubunganLintas), len(want))
	}
	for i, w := range want {
		if rajal.PilihanHubunganLintas[i].Kode != w {
			t.Errorf("hubungan[%d] = %s, want %s", i, rajal.PilihanHubunganLintas[i].Kode, w)
		}
	}
}
