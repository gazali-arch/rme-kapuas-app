package laporan

import (
	"context"
	"strconv"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// TestMasterSarana: master UPKDK, Posyandu, dan sekolah termuat dengan kode desa; kelompok jenjang sekolah dari data.
func TestMasterSarana(t *testing.T) {
	s, err := MuatSarana(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	n := map[string]int{}
	for _, x := range s.Item {
		n[x.Jenis]++
		if x.KodeDesa == "" {
			t.Errorf("%s tanpa kode desa", x.ID)
		}
	}
	if n["upkdk"] != 295 || n["posyandu"] != 398 || n["sekolah"] != 1350 {
		t.Errorf("jumlah = %v, want 295 UPKDK, 398 Posyandu, 1350 sekolah", n)
	}
	var semua []string
	for _, x := range s.Item {
		semua = append(semua, x.KodeDesa)
	}
	pustu, _ := s.Hitung("upkdk:Pustu", semua)
	ukbm, _ := s.Hitung("upkdk:Poskesdes,Polindes", semua)
	if pustu != 123 || ukbm != 172 {
		t.Errorf("Pustu %d, Poskesdes+Polindes %d; want 123, 172", pustu, ukbm)
	}
	if !SumberSah("sekolah:sd") || SumberSah("puskesmas") {
		t.Error("SumberSah")
	}
}

// TestFormulirDariMaster: Formulir 1 membaca jumlah Pustu dan SD dari master; Formulir 20 menampilkan BIAS per sekolah
// dengan persen total (hasil L+P dibagi sasaran L+P).
func TestFormulirDariMaster(t *testing.T) {
	h, lk, _ := siapkanHandler(t)
	var err error
	if h.Sarana, err = MuatSarana(rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	if h.FormIsian, err = FormIsianBaku(rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	h.Isian = NewStoreIsian()
	u := lk.UnitByID("pkm-mantangai")
	var kode []string
	for _, d := range h.rj.Lk.Desa {
		if d.Puskesmas == u.Nama {
			kode = append(kode, d.Kode)
		}
	}
	pustu, _ := h.Sarana.Hitung("upkdk:Pustu", kode)
	sd, _ := h.Sarana.Hitung("sekolah:sd", kode)
	f1, _ := h.cariFormIsian("formulir-1")
	for _, x := range h.SusunIsian(f1, SatuUnit(u), "2026") {
		if x.Kunci == "III.E.1.a" && x.Teks != strconv.Itoa(pustu) || x.Kunci == "III.E.7.a" && x.Teks != strconv.Itoa(sd) {
			t.Errorf("%s = %q (Pustu %d, SD %d)", x.Kunci, x.Teks, pustu, sd)
		}
	}
	f20, _ := h.cariFormIsian("formulir-20")
	var b BarisIsian
	for _, x := range f20.Baris {
		if x.Kunci == "3.a" {
			b = x
		}
	}
	sek := h.Sarana.Daftar("sekolah:sd", kode)
	if b.Jenis != "daftar" || len(sek) == 0 {
		t.Fatalf("3.a jenis %q, %d sekolah", b.Jenis, len(sek))
	}
	oleh := audit.Sebagai("kapus")
	for kol, v := range map[int]int{0: 10, 1: 10, 2: 9, 3: 6} { // sasaran L, P; DT hasil L, P
		v := v
		if err := h.Isian.Simpan(context.Background(), u.ID, f20.Kode, "2026", kunciSel(b, kol, sek[0].ID), Nilai{Baru: &v}, oleh); err != nil {
			t.Fatal(err)
		}
	}
	for _, x := range h.SusunIsian(f20, SatuUnit(u), "2026") {
		if x.Kunci != "3.a" {
			continue
		}
		if len(x.Desa) != len(sek) {
			t.Fatalf("baris sekolah = %d, want %d", len(x.Desa), len(sek))
		}
		s := x.Desa[0].Sel
		if s[4].Teks() != "90,0" || s[5].Teks() != "60,0" || s[6].Teks() != "75,0" {
			t.Errorf("DT %% L/P/T = %s/%s/%s, want 90,0/60,0/75,0", s[4].Teks(), s[5].Teks(), s[6].Teks())
		}
	}
}
