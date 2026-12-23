package loket

import (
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
