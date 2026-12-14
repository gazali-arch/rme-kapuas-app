package notifikasi

import (
	"context"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

func TestHitungMenyaringNolDanMendahulukanPenting(t *testing.T) {
	l := Baru()
	l.Tambah(func(context.Context, auth.Session, string) []Butir {
		return []Butir{{Teks: "biasa", Jumlah: 2}, {Teks: "nol", Jumlah: 0}}
	})
	l.Tambah(func(context.Context, auth.Session, string) []Butir { panic("sumber rusak") })
	l.Tambah(func(context.Context, auth.Session, string) []Butir {
		return []Butir{{Teks: "penting", Jumlah: 1, Penting: true}}
	})
	r := l.Hitung(context.Background(), auth.Session{}, "pkm-uji")
	if r.Total != 3 || len(r.Butir) != 2 || r.Butir[0].Teks != "penting" || r.Butir[1].Teks != "biasa" {
		t.Errorf("ringkasan = %+v", r)
	}
}
