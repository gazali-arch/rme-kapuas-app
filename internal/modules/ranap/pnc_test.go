package ranap_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestIsianPNCDefinisiBersama(t *testing.T) {
	m := master(t)
	if len(m.PNCIsian) != 1 {
		t.Fatalf("bagian isian PNC = %d, want 1", len(m.PNCIsian))
	}
	ada := map[string]bool{}
	for _, f := range m.PNCIsian[0].Field {
		ada[f.Kode] = true
	}
	if len(ada) != 11 {
		t.Errorf("isian PNC di PONED = %d, want 11 (16 isian nifas dikurangi 5 yang sudah punya tempat sendiri)", len(ada))
	}
	for _, kode := range []string{"pnc_tgl_persalinan", "pnc_gravida", "pnc_partus", "pnc_abortus", "pnc_perdarahan_ml"} {
		if ada[kode] {
			t.Errorf("%s sudah tercatat di tempat lain pada PONED, tidak boleh diulang", kode)
		}
	}
	for _, kode := range []string{"pnc_perdarahan", "pnc_perineum", "pnc_infeksi_perineum", "pnc_infeksi_sc", "pnc_payudara", "pnc_kontraksi",
		"pnc_lokhia_bau", "pnc_asi", "pnc_bak", "pnc_bab", "pnc_konseling_bbl"} {
		if !ada[kode] {
			t.Errorf("isian %s tidak ada", kode)
		}
	}
	if m.LabelPNC("pnc_asi") != "Produksi ASI" || m.LabelPNC("tidak_ada") != "tidak_ada" {
		t.Errorf("LabelPNC = %q", m.LabelPNC("pnc_asi"))
	}
}

func TestKunjunganNifasIsianPNC(t *testing.T) {
	s, _, u, r := rawatKebidanan(t)
	ctx, oleh := context.Background(), audit.Sebagai("bidan")
	if err := s.TambahNifas(ctx, r.ID, u.ID, ranap.IsianNifas{Ke: "KF1", Isian: map[string][]string{"n_pnc_payudara": {"Merah"}}}, "Bd. Uji", oleh); err != nil {
		// kunci formulir memakai kode tanpa awalan; kunci berawalan tidak dikenal dan diabaikan
		t.Fatalf("kunci asing harus diabaikan: %v", err)
	}
	if err := s.TambahNifas(ctx, r.ID, u.ID, ranap.IsianNifas{Ke: "KF1", Isian: map[string][]string{"pnc_payudara": {"Merah"}}}, "Bd. Uji", oleh); !errors.Is(err, ranap.ErrPilihan) {
		t.Errorf("pilihan payudara di luar daftar = %v", err)
	}
	in := ranap.IsianNifas{Ke: "KF2", Sistolik: "110", Diastolik: "70", Lokhia: "SEROSA", Isian: map[string][]string{
		"pnc_infeksi_perineum": {"Ya"}, "pnc_lokhia_bau": {"Tidak"}, "pnc_payudara": {"Bengkak"}, "pnc_asi": {"Ada tapi sedikit"},
		"pnc_perineum": {"Luka jahitan baik"}, "pnc_bak": {""}}}
	if err := s.TambahNifas(ctx, r.ID, u.ID, in, "Bd. Uji", oleh); err != nil {
		t.Fatal(err)
	}
	x, _ := s.Get(r.ID)
	var k ranap.KunjunganNifas
	for _, v := range x.Persalinan.Nifas {
		if v.Ke == "KF2" {
			k = v
		}
	}
	if k.Isian["pnc_payudara"] != "Bengkak" || k.Isian["pnc_asi"] != "Ada tapi sedikit" || k.Isian["pnc_perineum"] != "Luka jahitan baik" {
		t.Errorf("isian PNC tidak tersimpan: %v", k.Isian)
	}
	if _, ada := k.Isian["pnc_bak"]; ada {
		t.Error("isian kosong tidak boleh disimpan")
	}
	w := strings.Join(s.M.PeringatanNifas(k), "|")
	if !strings.Contains(w, "infeksi perineum") || !strings.Contains(w, "payudara") || strings.Contains(w, "lokhia berbau") {
		t.Errorf("peringatan nifas = %q", w)
	}
	if w := s.M.PeringatanNifas(ranap.KunjunganNifas{Isian: map[string]string{"pnc_payudara": "Normal", "pnc_bak": "Ya"}}); len(w) != 0 {
		t.Errorf("isian normal tidak boleh diberi peringatan: %v", w)
	}
}
