package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/klaimjkn"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/labkesda"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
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

// TestLabkesdaGagalTertutup: cetak operasional (hasil, label, kuitansi) dan ekspor rekap .xlsx Labkesda
// wajib berhenti dengan HTTP 500 tanpa data/header unduhan bila penulisan jejak audit gagal.
func TestLabkesdaGagalTertutup(t *testing.T) {
	var sakelar *pencatatSakelar
	bungkusAudit = func(p audit.Pencatat) audit.Pencatat { sakelar = &pencatatSakelar{Pencatat: p}; return sakelar }
	t.Cleanup(func() { bungkusAudit = nil })
	srv := testServer(t)

	lk := tamu(t, srv)
	if code, j := masukPortal(t, lk, "labkesda", "labkesda1", "demo"); code != http.StatusOK || !j.OK {
		t.Fatalf("masuk labkesda1 = %d %+v", code, j)
	}
	_, hm, _ := lk.get(t, "/labkesda/mandiri?q=9999000000000008", nil)
	mp := regexp.MustCompile(`name="pasien"\s+value="([^"]+)"`).FindStringSubmatch(hm)
	if mp == nil {
		t.Fatal("pasien P-0008 tidak ditemukan di /labkesda/mandiri")
	}
	codeMd, _, hMd := lk.do(t, lk.tahan, http.MethodPost, "/labkesda/mandiri/daftar", url.Values{
		"pasien": {mp[1]},
		"tes":    {"LK-01"},
	}, nil)
	kode := regexp.MustCompile(`LAB-\d{4}-\d{4}`).FindString(hMd.Get("Location"))
	if codeMd != http.StatusSeeOther || kode == "" {
		t.Fatalf("daftar mandiri = %d %q", codeMd, hMd.Get("Location"))
	}
	base := "/labkesda/spesimen/" + kode
	if code, _ := lk.post(t, base+"/bayar", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("bayar mandiri = %d", code)
	}
	if code, _ := lk.post(t, base+"/terima", url.Values{"kondisi": {"baik"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("terima mandiri = %d", code)
	}
	if code, _ := lk.post(t, base+"/hasil", url.Values{"n_LK-01": {"95 mg/dL"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("hasil mandiri = %d", code)
	}
	cekAll := url.Values{"pin": {auth.DemoPIN}}
	for _, it := range labkesda.CeklisValidasi {
		cekAll.Set("cek_"+it.Kode, "1")
	}
	if code, _ := lk.post(t, base+"/validasi", cekAll, nil); code != http.StatusSeeOther {
		t.Fatalf("validasi mandiri = %d", code)
	}

	bulan := time.Now().In(loket.WIB).Format("2006-01")
	ruteCetak := []string{
		base + "/cetak",
		base + "/label",
		base + "/kuitansi",
	}
	ruteXLSX := "/labkesda/rekap/ekspor.xlsx?bulan=" + bulan
	semuaRute := append(append([]string(nil), ruteCetak...), ruteXLSX)

	hitungEntri := func() map[string]int {
		t.Helper()
		entri, err := sakelar.Terbaru(context.Background(), labkesda.UnitLabkesda, 200)
		if err != nil {
			t.Fatalf("Terbaru: %v", err)
		}
		m := make(map[string]int, len(entri))
		for _, e := range entri {
			m[e.Aksi+"|"+e.Target]++
		}
		return m
	}
	sebelum := hitungEntri()

	sakelar.gagal.Store(true)
	for _, r := range semuaRute {
		code, body, hx := lk.get(t, r, nil)
		if code != http.StatusInternalServerError || strings.TrimSpace(body) != audit.PesanGagalKeras {
			t.Errorf("%s: jejak gagal => %d %q, want 500 dan hanya pesan galat", r, code, body)
		}
		if hx.Get("Content-Disposition") != "" || strings.Contains(hx.Get("Content-Type"), "spreadsheetml") {
			t.Errorf("%s: header unduhan tidak boleh ada saat jejak gagal: %v", r, hx)
		}
		if strings.Contains(body, kode) || strings.HasPrefix(body, "PK\x03\x04") {
			t.Errorf("%s: body tidak boleh memuat kode spesimen atau biner xlsx saat jejak gagal", r)
		}
	}

	sakelar.gagal.Store(false)
	for _, r := range ruteCetak {
		if code, _, _ := lk.get(t, r, nil); code != http.StatusOK {
			t.Errorf("%s: jejak pulih => %d, want 200", r, code)
		}
	}
	codeX, bodyX, hxX := lk.get(t, ruteXLSX, nil)
	if codeX != http.StatusOK || !strings.Contains(hxX.Get("Content-Type"), "spreadsheetml") || !strings.HasPrefix(bodyX, "PK\x03\x04") {
		t.Errorf("%s: jejak pulih => %d %q len=%d, want 200 xlsx", ruteXLSX, codeX, hxX.Get("Content-Type"), len(bodyX))
	}

	sesudah := hitungEntri()
	wajib := []string{
		"PRINT hasil spesimen|" + kode,
		"PRINT label spesimen|" + kode,
		"PRINT kuitansi lab mandiri|" + kode,
		"EXPORT_DATA rekap Labkesda|" + bulan,
	}
	for _, k := range wajib {
		if got := sesudah[k] - sebelum[k]; got != 1 {
			t.Errorf("entri audit %q bertambah %d, want 1", k, got)
		}
	}
}
