package rajal

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestPeredamAudit(t *testing.T) {
	now := time.Date(2025, 1, 1, 8, 0, 0, 0, time.UTC)
	p := &peredamAudit{sekarang: func() time.Time { return now }}
	if !p.perlu("u1|V-1|HIV") {
		t.Fatal("akses pertama harus dicatat")
	}
	if p.perlu("u1|V-1|HIV") {
		t.Error("akses kedua dalam jendela tidak boleh dicatat")
	}
	if !p.perlu("u2|V-1|HIV") {
		t.Error("pelaku lain harus dicatat")
	}
	if !p.perlu("u1|V-1|TB") {
		t.Error("jenis lain harus dicatat")
	}
	now = now.Add(JendelaAuditView - time.Second)
	if p.perlu("u1|V-1|HIV") {
		t.Error("sebelum jendela lewat tidak boleh dicatat")
	}
	now = now.Add(time.Second)
	if !p.perlu("u1|V-1|HIV") {
		t.Error("setelah jendela lewat harus dicatat lagi")
	}
}

func TestPeredamAuditBatasDanKonkuren(t *testing.T) {
	p := &peredamAudit{}
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < batasKunciAuditView; i++ {
				p.perlu(fmt.Sprintf("u%d|V-%d|HIV", g, i))
			}
		}(g)
	}
	wg.Wait()
	if n := len(p.terakhir); n > batasKunciAuditView {
		t.Errorf("ukuran cache %d melebihi batas %d", n, batasKunciAuditView)
	}
}
