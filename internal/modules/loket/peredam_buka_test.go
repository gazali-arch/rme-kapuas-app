package loket

import (
	"fmt"
	"testing"
	"time"
)

func TestPeredamBukaJendela(t *testing.T) {
	var p peredamBuka
	t0 := time.Date(2025, 1, 1, 8, 0, 0, 0, time.UTC)
	if !p.perlu("a", t0) {
		t.Fatal("pembukaan pertama harus dicatat")
	}
	if p.perlu("a", t0.Add(JendelaAuditBuka-time.Second)) {
		t.Error("dalam jendela harus diredam")
	}
	if !p.perlu("b", t0.Add(time.Second)) {
		t.Error("kunci lain harus dicatat")
	}
	if !p.perlu("a", t0.Add(JendelaAuditBuka)) {
		t.Error("setelah jendela harus dicatat lagi")
	}
}

func TestPeredamBukaLepasDanPenuh(t *testing.T) {
	var p peredamBuka
	now := time.Date(2026, 12, 23, 8, 0, 0, 0, time.UTC)
	if !p.perlu("a", now) || p.perlu("a", now) {
		t.Fatal("pembukaan kedua dalam jendela harus diredam")
	}
	p.lepas("a")
	if !p.perlu("a", now) {
		t.Error("setelah lepas (gagal tulis), pembukaan berikutnya harus dicatat")
	}
	for i := 0; i < batasKunciAuditBuka; i++ {
		p.perlu(fmt.Sprintf("k%d", i), now)
	}
	if !p.perlu("baru", now) {
		t.Error("kunci baru saat peta penuh harus tetap dicatat")
	}
	if len(p.terakhir) > batasKunciAuditBuka {
		t.Errorf("peredam melewati batas: %d", len(p.terakhir))
	}
}
