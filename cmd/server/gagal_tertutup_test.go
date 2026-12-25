package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/klaimjkn"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// pencatatSakelar meneruskan ke pencatat asli, kecuali gagal menyala: Catat lalu mengembalikan galat dan tidak menulis.
type pencatatSakelar struct {
	audit.Pencatat
	gagal atomic.Bool
}

func (p *pencatatSakelar) Catat(ctx context.Context, e audit.Entri) error {
	if p.gagal.Load() {
		return errors.New("tabel audit sakit")
	}
	if err := p.Pencatat.Catat(ctx, e); err != nil {
		return fmt.Errorf("pencatat dasar: %w", err)
	}
	return nil
}

// TestEksporDanBacaPerOrangGagalTertutup: bila jejak tidak dapat ditulis, ekspor dan bacaan data per orang
// dijawab 500 tanpa data; setelah jejak pulih perilaku normal dan tiap ekspor tercatat tepat sekali.
func TestEksporDanBacaPerOrangGagalTertutup(t *testing.T) {
	var sakelar *pencatatSakelar
	bungkusAudit = func(p audit.Pencatat) audit.Pencatat { sakelar = &pencatatSakelar{Pencatat: p}; return sakelar }
	t.Cleanup(func() { bungkusAudit = nil })
	srv := testServer(t)
	bulan := time.Now().In(loket.WIB).Format("2006-01")
	kp := masuk(t, srv, "kapus1")

	rute := []string{
		"/rme/laporan/formulir-11.xlsx?bulan=" + bulan,
		"/rme/laporan/formulir-5.xlsx?bulan=" + bulan,
		"/rme/laporan/formulir-10.xlsx?bulan=" + bulan,
		"/rme/laporan/formulir-14.xlsx?bulan=" + bulan,
		"/rme/laporan/formulir-15.xlsx?bulan=" + bulan,
		"/rme/laporan/formulir-19.xlsx?bulan=" + bulan,
		"/rme/laporan/formulir-15?bulan=" + bulan,
		"/rme/laporan/formulir-19?bulan=" + bulan,
		"/rme/laporan/kunjungan-rumah",
	}
	sakelar.gagal.Store(true)
	for _, r := range rute {
		code, body, hx := kp.get(t, r, nil)
		if code != http.StatusInternalServerError || strings.TrimSpace(body) != audit.PesanGagalKeras {
			t.Errorf("%s: jejak gagal => %d %q, want 500 dan hanya pesan galat", r, code, body)
		}
		if hx.Get("Content-Disposition") != "" || strings.Contains(hx.Get("Content-Type"), "spreadsheetml") {
			t.Errorf("%s: header unduhan tidak boleh ada: %v", r, hx)
		}
	}

	// e-Kinerja dibuka tenaga klinis, bukan Kapus.
	dok := masuk(t, srv, "dokter1")
	if code, body, hx := dok.get(t, "/rme/kinerja.xlsx?bulan="+bulan, nil); code != http.StatusInternalServerError ||
		strings.TrimSpace(body) != audit.PesanGagalKeras || hx.Get("Content-Disposition") != "" {
		t.Errorf("kinerja.xlsx: jejak gagal => %d %q, want 500 tanpa data", code, body)
	}

	// Kualitas data tampilan penuh (No. RM per individu) juga gagal-tertutup; Dinkes (agregat) tidak memuat No. RM.
	if code, body, _ := kp.get(t, "/rme/laporan/kualitas-data?bulan="+bulan, nil); code != http.StatusInternalServerError || strings.TrimSpace(body) != audit.PesanGagalKeras {
		t.Errorf("kualitas-data penuh: jejak gagal => %d %q, want 500 tanpa data", code, body)
	}

	sakelar.gagal.Store(false)
	if code, _, _ := kp.get(t, "/rme/laporan/kualitas-data?bulan="+bulan, nil); code != http.StatusOK {
		t.Errorf("kualitas-data penuh: jejak pulih => %d, want 200", code)
	}
	if code, _, hx := dok.get(t, "/rme/kinerja.xlsx?bulan="+bulan, nil); code != http.StatusOK || !strings.Contains(hx.Get("Content-Type"), "spreadsheetml") {
		t.Errorf("kinerja.xlsx: jejak pulih => %d, want 200 xlsx", code)
	}
	sebelum := jumlahEksporJejak(t, srv, "kapus1")
	code, body, hx := kp.get(t, rute[0], nil)
	if code != http.StatusOK || !strings.Contains(hx.Get("Content-Type"), "spreadsheetml") || len(body) == 0 {
		t.Fatalf("jejak pulih => %d %s, want 200 xlsx", code, hx.Get("Content-Type"))
	}
	if sesudah := jumlahEksporJejak(t, srv, "kapus1"); sesudah != sebelum+1 {
		t.Errorf("entri EXPORT_DATA = %d, want %d (tepat sekali)", sesudah, sebelum+1)
	}
	for _, r := range rute[6:9] {
		if code, _, _ := kp.get(t, r, nil); code != http.StatusOK {
			t.Errorf("%s: jejak pulih => %d, want 200", r, code)
		}
	}
}

// TestKlaimJKNGagalTertutup: layar dan cetak klaim JKN per pasien juga berhenti bila jejak gagal.
func TestKlaimJKNGagalTertutup(t *testing.T) {
	var sakelar *pencatatSakelar
	bungkusAudit = func(p audit.Pencatat) audit.Pencatat { sakelar = &pencatatSakelar{Pencatat: p}; return sakelar }
	t.Cleanup(func() { bungkusAudit = nil })
	srv := testServer(t)
	bulan := time.Now().In(loket.WIB).Format("2006-01")
	var klien *klien
	for _, u := range []string{"admin1", "kapus1", "loket1"} {
		k := masuk(t, srv, u)
		if code, _, _ := k.get(t, "/rme/klaim?bulan="+bulan, nil); code == http.StatusOK {
			klien = k
			break
		}
	}
	if klien == nil {
		t.Skip("tidak ada akun contoh dengan izin klaim JKN")
	}
	sakelar.gagal.Store(true)
	for _, r := range []string{"/rme/klaim?bulan=" + bulan, "/rme/klaim/cetak?bulan=" + bulan + "&jenis=" + klaimjkn.DaftarJenis[0].Kode} {
		code, body, _ := klien.get(t, r, nil)
		if code == http.StatusNotFound {
			continue
		}
		if code != http.StatusInternalServerError || strings.TrimSpace(body) != audit.PesanGagalKeras {
			t.Errorf("%s: jejak gagal => %d, want 500 tanpa data", r, code)
		}
	}
}
