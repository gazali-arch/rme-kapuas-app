package labkesda

import (
	"context"
	"maps"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

type perekamLab struct {
	mu      sync.Mutex
	calls   atomic.Int64
	nilai   map[string]string
	delay   time.Duration
	started chan struct{}
	once    sync.Once
}

func (p *perekamLab) TerimaHasilRujukan(_ context.Context, _, _ string, nilai map[string]string, _ string) error {
	p.once.Do(func() {
		if p.started != nil {
			close(p.started)
		}
	})
	if p.delay > 0 {
		time.Sleep(p.delay)
	}
	p.calls.Add(1)
	p.mu.Lock()
	p.nilai = maps.Clone(nilai)
	p.mu.Unlock()
	return nil
}

func ceklisLengkap() map[string]bool {
	m := make(map[string]bool, len(CeklisValidasi))
	for _, it := range CeklisValidasi {
		m[it.Kode] = true
	}
	return m
}

func TestBalapanValidasiDanIsiHasilRujukan(t *testing.T) {
	ctx := context.Background()
	oleh := audit.Pelaku{UserID: "u-lab", Peran: PeranLab, FacilityID: UnitLabkesda}
	for i := range 20 {
		b := siapkan(t)
		rec := &perekamLab{delay: 5 * time.Millisecond, started: make(chan struct{})}
		b.s.Lab = rec
		if _, err := b.s.Terima(ctx, b.kode, "Analis", oleh); err != nil {
			t.Fatal(err)
		}
		if _, err := b.s.IsiHasil(ctx, b.kode, map[string]string{"GDS": "110"}, "", "Analis", oleh); err != nil {
			t.Fatal(err)
		}

		var wg sync.WaitGroup
		var errVal error
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, errVal = b.s.Validasi(ctx, b.kode, "PJ Uji", oleh)
		}()
		go func() {
			defer wg.Done()
			// Tunggu sampai Validasi mulai mengirim ke Puskesmas, lalu coba ubah hasil bersamaan.
			<-rec.started
			_, _ = b.s.IsiHasil(ctx, b.kode, map[string]string{"GDS": "250"}, "timpa", "Analis B", oleh)
		}()
		wg.Wait()

		if errVal != nil {
			t.Fatalf("iter %d Validasi gagal: %v", i, errVal)
		}
		if got := rec.calls.Load(); got != 1 {
			t.Fatalf("iter %d TerimaHasilRujukan terpanggil %d kali, want 1", i, got)
		}
		sp, ok := b.s.Ambil(b.kode)
		if !ok || sp.Status != StatusSelesai {
			t.Fatalf("iter %d status akhir = %q ok=%v, want SELESAI", i, sp.Status, ok)
		}
		rec.mu.Lock()
		terkirim := maps.Clone(rec.nilai)
		rec.mu.Unlock()
		if !maps.Equal(terkirim, sp.Hasil) {
			t.Fatalf("iter %d hasil terkirim %v != sp.Hasil final %v", i, terkirim, sp.Hasil)
		}
	}
}

func TestBalapanValidasiDanIsiHasilMandiri(t *testing.T) {
	ctx := context.Background()
	oleh := audit.Pelaku{UserID: "u-lab", Peran: PeranLab, FacilityID: UnitLabkesda}
	cek := ceklisLengkap()
	for i := range 20 {
		b := siapkan(t)
		pas, _ := b.lk.PasienByID("P-0001")
		spM, err := b.s.Mandiri(ctx, pas, "", []string{"LK-01"}, "Loket", oleh)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := b.s.Bayar(ctx, spM.Kode, "Kasir", oleh); err != nil {
			t.Fatal(err)
		}
		if _, err := b.s.Terima(ctx, spM.Kode, "Analis", oleh); err != nil {
			t.Fatal(err)
		}
		if _, err := b.s.IsiHasilMandiri(ctx, spM.Kode, map[string]string{"LK-01": "95 mg/dL"}, map[string]string{"LK-01": "70-100"}, "awal", "Analis", oleh); err != nil {
			t.Fatal(err)
		}

		var wg sync.WaitGroup
		wg.Add(3)
		go func() {
			defer wg.Done()
			_, _ = b.s.ValidasiTerperiksa(ctx, spM.Kode, cek, "PJ Uji", oleh)
		}()
		go func() {
			defer wg.Done()
			_, _ = b.s.IsiHasilMandiri(ctx, spM.Kode, map[string]string{"LK-01": "130 mg/dL"}, map[string]string{"LK-01": "70-140"}, "ubah", "Analis B", oleh)
		}()
		go func() {
			defer wg.Done()
			_, _ = b.s.AturRujukan(ctx, spM.Kode, map[string]string{"LK-01": "60-110"}, oleh)
		}()
		wg.Wait()

		sp, ok := b.s.Ambil(spM.Kode)
		if !ok {
			t.Fatalf("iter %d spesimen hilang", i)
		}
		if sp.Status != StatusSelesai {
			t.Fatalf("iter %d status akhir = %q, want SELESAI", i, sp.Status)
		}
		// Setelah SELESAI, perubahan hasil/rujukan wajib ditolak.
		if _, err := b.s.IsiHasilMandiri(ctx, spM.Kode, map[string]string{"LK-01": "200 mg/dL"}, nil, "", "Analis", oleh); err != ErrStatus {
			t.Fatalf("iter %d IsiHasilMandiri pasca-SELESAI = %v, want ErrStatus", i, err)
		}
		if _, err := b.s.AturRujukan(ctx, spM.Kode, map[string]string{"LK-01": "0-1"}, oleh); err != ErrStatus {
			t.Fatalf("iter %d AturRujukan pasca-SELESAI = %v, want ErrStatus", i, err)
		}
	}
}
