package ranap_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestKartuBayiFisikPerOrgan(t *testing.T) {
	m := master(t)
	var fisik []ranap.FieldIsian
	for _, b := range m.BayiIsian {
		if b.Kode == "neo_fisik" {
			fisik = b.Field
		}
	}
	if len(fisik) != 8 {
		t.Fatalf("isian fisik per organ = %d, want 8 (definisi bersama Kunjungan Sehat)", len(fisik))
	}
	for _, f := range fisik {
		if !strings.HasPrefix(f.Kode, "neo_f_") || f.Jenis != "pilihan" || len(f.Pilihan) != 3 {
			t.Errorf("isian fisik %+v tidak sesuai", f)
		}
	}
	// Isian neonatus lain sudah punya tempat sendiri di kartu bayi, jadi tidak boleh muncul ganda.
	for _, b := range m.BayiIsian {
		for _, f := range b.Field {
			if strings.HasPrefix(f.Kode, "neo_") && !strings.HasPrefix(f.Kode, "neo_f_") {
				t.Errorf("isian %s muncul ganda di kartu bayi", f.Kode)
			}
		}
	}

	s, lk, u, r := rawatKebidanan(t)
	ctx, oleh := context.Background(), audit.Sebagai("bidan")
	lahir := lk.Now().Add(-50 * time.Hour).In(loket.WIB)
	in := ranap.IsianBayi{Lahir: lahir.Format(ranap.FormatWaktu), JK: "L", Jenis: "TUNGGAL", AnakKe: "1", Gestasi: "39", BB: "3200", PB: "49", LK: "34", Keadaan: "HIDUP"}
	if err := s.TambahBayi(ctx, r.ID, u.ID, in, "Bd. Uji", oleh); err != nil {
		t.Fatal(err)
	}
	if err := s.SimpanBayi(ctx, r.ID, u.ID, 0, map[string][]string{"neo_f_kulit": {"Pucat"}}, oleh); !errors.Is(err, ranap.ErrPilihan) {
		t.Errorf("pilihan di luar daftar = %v", err)
	}
	if err := s.SimpanBayi(ctx, r.ID, u.ID, 0, map[string][]string{"neo_f_kulit": {"Tidak normal"}, "neo_f_anus": {"Tidak normal"}, "neo_f_mata": {"Normal"}}, oleh); err != nil {
		t.Fatal(err)
	}
	x, _ := s.Get(r.ID)
	b := x.Persalinan.Bayi[0]
	if b.Isian["neo_f_kulit"] != "Tidak normal" || b.Isian["neo_f_mata"] != "Normal" {
		t.Errorf("isian fisik tidak tersimpan: %v", b.Isian)
	}
	var ada string
	for _, w := range m.PeringatanBayi(b, lk.Now()) {
		if strings.Contains(w, "Pemeriksaan fisik tidak normal") {
			ada = w
		}
	}
	if !strings.Contains(ada, "kulit, lubang anus") {
		t.Errorf("peringatan fisik = %q", ada)
	}
	if err := s.SimpanBayi(ctx, r.ID, u.ID, 0, map[string][]string{"neo_f_kulit": {"Normal"}, "neo_f_anus": {"Normal"}}, oleh); err != nil {
		t.Fatal(err)
	}
	x, _ = s.Get(r.ID)
	for _, w := range m.PeringatanBayi(x.Persalinan.Bayi[0], lk.Now()) {
		if strings.Contains(w, "Pemeriksaan fisik tidak normal") {
			t.Errorf("semua normal tetapi masih diberi peringatan: %q", w)
		}
	}
}
