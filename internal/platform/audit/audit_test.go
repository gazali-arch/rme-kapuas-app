package audit_test

import (
	"context"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestMemori(t *testing.T) {
	ctx := context.Background()
	m := audit.NewMemori()
	m.Batas = 3
	for _, a := range []string{"A", "B", "C", "D"} {
		if err := m.Catat(ctx, audit.Entri{Peran: "dokter", Aksi: a}); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := m.Terbaru(ctx, "", 10)
	if len(got) != 3 || got[0].Aksi != "D" || got[2].Aksi != "B" {
		t.Fatalf("Terbaru = %+v, want D, C, B", got)
	}
	if got[0].Waktu.IsZero() {
		t.Error("waktu harus terisi otomatis")
	}
}

func TestMemoriTerbaruPeran(t *testing.T) {
	m := audit.NewMemori()
	ctx := context.Background()
	dasar := time.Now().Add(-time.Hour)
	for i, a := range []struct{ peran, unit, aksi string }{
		{"dinkes_bidang", "pkm-a", "A1"}, {"dokter", "pkm-a", "D1"}, {"dinkes_bidang", "", "A2"}, {"dinkes_bidang", "pkm-b", "A3"},
	} {
		if err := m.Catat(ctx, audit.Entri{Waktu: dasar.Add(time.Duration(i) * time.Second), Peran: a.peran, FacilityID: a.unit, Aksi: a.aksi}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := m.TerbaruPeran(ctx, "dinkes_bidang", "", 10)
	if err != nil || len(got) != 3 || got[0].Aksi != "A3" || got[1].Aksi != "A2" || got[1].FacilityID != "" || got[2].Aksi != "A1" {
		t.Fatalf("urutan lintas unit: %+v, %v", got, err)
	}
	if got, _ := m.TerbaruPeran(ctx, "dinkes_bidang", "", 2); len(got) != 2 || got[0].Aksi != "A3" {
		t.Errorf("batas 2: %+v", got)
	}
	if got, _ := m.TerbaruPeran(ctx, "dinkes_bidang", "", 0); len(got) != 1 {
		t.Errorf("n=0 dibatasi ke 1: %+v", got)
	}
	if got, _ := m.TerbaruPeran(ctx, "dinkes_bidang", "", 9999); len(got) != 3 {
		t.Errorf("n besar: %+v", got)
	}
	if got, _ := m.TerbaruPeran(ctx, "tidak_ada", "", 5); len(got) != 0 {
		t.Errorf("peran lain: %+v", got)
	}
}

func TestMemoriTerbaruPeranBatasAtas(t *testing.T) {
	m := audit.NewMemori()
	for i := 0; i < audit.BatasTerbaruPeran+20; i++ {
		_ = m.Catat(context.Background(), audit.Entri{Peran: "x", Aksi: "A"})
	}
	if got, _ := m.TerbaruPeran(context.Background(), "x", "", 10000); len(got) != audit.BatasTerbaruPeran {
		t.Errorf("batas atas = %d, want %d", len(got), audit.BatasTerbaruPeran)
	}
}

func TestMemoriTerbaruPeranAwalanDanJendela(t *testing.T) {
	m := audit.NewMemori()
	ctx := context.Background()
	now := time.Now()
	for _, e := range []audit.Entri{
		{Waktu: now.Add(-audit.JendelaPeran - time.Hour), Peran: "p", Aksi: "EXPORT lama"},
		{Waktu: now.Add(-2 * time.Hour), Peran: "p", Aksi: "EXPORT baru"},
		{Waktu: now.Add(-time.Hour), Peran: "p", Aksi: "VIEW x"},
	} {
		if err := m.Catat(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	if got, _ := m.TerbaruPeran(ctx, "p", "", 10); len(got) != 2 {
		t.Errorf("entri di luar 90 hari harus tak ikut: %+v", got)
	}
	got, _ := m.TerbaruPeran(ctx, "p", "EXPORT", 10)
	if len(got) != 1 || got[0].Aksi != "EXPORT baru" {
		t.Errorf("awalan EXPORT: %+v", got)
	}
	if got, _ := m.TerbaruPeran(ctx, "p", "export", 10); len(got) != 0 {
		t.Errorf("awalan membedakan huruf besar/kecil: %+v", got)
	}
}
