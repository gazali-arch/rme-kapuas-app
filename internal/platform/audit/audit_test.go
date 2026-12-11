package audit_test

import (
	"context"
	"testing"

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
