package gfk

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func (b bengkel) idUnit() []string {
	ids := make([]string, 0, len(b.lk.Units))
	for _, u := range b.lk.Units {
		ids = append(ids, u.ID)
	}
	return ids
}

func radarUnit(t *testing.T, hasil []apotek.RadarUnit, unit string) apotek.RadarUnit {
	t.Helper()
	for _, x := range hasil {
		if x.Unit == unit {
			return x
		}
	}
	t.Fatalf("unit %s tidak ada pada radar", unit)
	return apotek.RadarUnit{}
}

// Batch yang mendekati ED di satu Puskesmas menambah angka radar Puskesmas itu saja, dan halaman radar tampil.
func TestRadarKedaluwarsaPuskesmas(t *testing.T) {
	b := siapkan(t)
	now := b.lk.Now()
	sebelum, err := b.s.RadarED(b.idUnit(), now)
	if err != nil {
		t.Fatalf("RadarED: %v", err)
	}
	if len(sebelum) != len(b.lk.Units) {
		t.Fatalf("radar memuat %d unit, want %d", len(sebelum), len(b.lk.Units))
	}
	awal := radarUnit(t, sebelum, "pkm-mantangai")
	lain := radarUnit(t, sebelum, "pkm-palingkau")
	oleh := audit.Pelaku{UserID: "u1", Peran: "apoteker_unit", FacilityID: "pkm-mantangai"}
	_, err = b.s.Terima(context.Background(), apotek.PenerimaanStok{Unit: "pkm-mantangai", KFA: b.kfa, Nama: "Obat Uji", Batch: "RADAR1",
		ED: now.AddDate(0, 0, 10), Jumlah: 50, Sumber: "GFK Kabupaten", OlehNama: "Apt"}, oleh)
	if err != nil {
		t.Fatalf("Terima: %v", err)
	}
	sesudah, err := b.s.RadarED(b.idUnit(), now)
	if err != nil {
		t.Fatal(err)
	}
	if got := radarUnit(t, sesudah, "pkm-mantangai"); got.Total() != awal.Total()+1 {
		t.Errorf("total radar Mantangai = %d, want %d", got.Total(), awal.Total()+1)
	}
	if got := radarUnit(t, sesudah, "pkm-palingkau"); got.Total() != lain.Total() {
		t.Errorf("Puskesmas lain berubah: %d, want %d", got.Total(), lain.Total())
	}
	code, body, _ := b.get(t, "/gfk/radar")
	if code != http.StatusOK || !strings.Contains(body, "Radar kedaluwarsa Puskesmas") || !strings.Contains(body, "Mantangai") {
		t.Fatalf("halaman radar = %d", code)
	}
}
