package rajal_test

import (
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/antropometri"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
)

func TestPenapisanPMTBalita(t *testing.T) {
	normal, kurang, buruk := antropometri.Min2Plus1, antropometri.Min3Min2, antropometri.BawahMin3
	cases := []struct {
		nama                    string
		bulan                   int
		zBBU, zBBPB, zPBU       antropometri.Zona
		adaBBU, adaBBPB, adaPBU bool
		wantHasil, wantTindak   string // potongan teks; kosong berarti tidak ada hasil
	}{
		{"gizi kurang", 24, kurang, kurang, normal, true, true, true, "56 hari", "56 hari"},
		{"gizi kurang tanpa BB/U", 24, normal, kurang, normal, false, true, true, "56 hari", "56 hari"},
		{"BB kurang tanpa wasting", 24, kurang, normal, normal, true, true, true, "28 hari", "28 hari"},
		{"BB sangat kurang dan BB/PB normal", 24, buruk, normal, normal, true, true, true, "28 hari", "28 hari"},
		{"BB kurang belum ada BB/PB", 24, kurang, normal, normal, true, false, true, "28 hari", "Konfirmasi dahulu"},
		{"gizi buruk bukan sasaran", 24, buruk, buruk, normal, true, true, true, "bukan sasaran PMT lokal", "Gizi Buruk"},
		{"normal", 24, normal, normal, normal, true, true, true, "", ""},
		{"stunting saja", 24, normal, normal, kurang, true, true, true, "Stunting tanpa masalah gizi akut", "tata laksana stunting"},
		{"gizi kurang dan stunting", 24, kurang, kurang, kurang, true, true, true, "56 hari", "setelah selesai satu siklus"},
		{"di bawah 6 bulan", 5, kurang, kurang, normal, true, true, true, "", ""},
		{"60 bulan", 60, kurang, kurang, normal, true, true, true, "", ""},
	}
	for _, tc := range cases {
		got := rajal.PenapisanPMTBalita(tc.bulan, tc.zBBU, tc.adaBBU, tc.zBBPB, tc.adaBBPB, tc.zPBU, tc.adaPBU)
		if tc.wantHasil == "" {
			if len(got) != 0 {
				t.Errorf("%s: want tanpa hasil, got %+v", tc.nama, got)
			}
			continue
		}
		if len(got) != 1 || !strings.Contains(got[0].Hasil, tc.wantHasil) || !strings.Contains(strings.ToLower(got[0].TindakLanjut), strings.ToLower(tc.wantTindak)) {
			t.Errorf("%s: got %+v, want hasil %q tindak %q", tc.nama, got, tc.wantHasil, tc.wantTindak)
		}
	}
}

func TestPenapisanPMTIbuHamil(t *testing.T) {
	cases := []struct {
		nama  string
		f     map[string]string
		want  string // potongan hasil; kosong berarti tidak ada
		nilai string
	}{
		{"LiLA 23,4", map[string]string{"lila": "23,4"}, "risiko KEK", "LiLA 23,4 cm"},
		{"LiLA 23,5 batas", map[string]string{"lila": "23,5"}, "", ""},
		{"IMT 17,8 trimester 1", map[string]string{"anc_uk": "10", "tb": "160", "bb": "45,5"}, "Ibu hamil KEK", "IMT 17,8"},
		{"IMT rendah tetapi trimester 2", map[string]string{"anc_uk": "20", "tb": "160", "bb": "45,5"}, "", ""},
		{"IMT 18,5 batas", map[string]string{"anc_uk": "8", "tb": "160", "bb": "47,4"}, "", ""},
		{"KEK dan LiLA", map[string]string{"anc_uk": "8", "tb": "160", "bb": "45", "lila": "22"}, "Ibu hamil KEK", "LiLA 22 cm"},
		{"kosong", map[string]string{}, "", ""},
	}
	for _, tc := range cases {
		got := rajal.PenapisanPMTIbuHamil(tc.f)
		if tc.want == "" {
			if len(got) != 0 {
				t.Errorf("%s: want tanpa hasil, got %+v", tc.nama, got)
			}
			continue
		}
		if len(got) != 1 || !strings.Contains(got[0].Hasil, tc.want) || !strings.Contains(got[0].Nilai, tc.nilai) || !strings.Contains(got[0].Hasil, "120 hari") {
			t.Errorf("%s: got %+v", tc.nama, got)
		}
	}
}
