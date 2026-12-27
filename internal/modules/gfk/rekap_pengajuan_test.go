package gfk

import (
	"bytes"
	"context"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/ekspor"
	"github.com/xuri/excelize/v2"
)

func buatPengajuanUji(t *testing.T, b bengkel, unit, bulan string, keluar int, setujui map[string]int) int {
	t.Helper()
	ctx := context.Background()
	now := b.lk.Now()
	ed := now.AddDate(1, 0, 0)
	olehApo := audit.Pelaku{UserID: "u-apo", FacilityID: unit, Peran: "apoteker_unit"}
	if _, err := b.s.Terima(ctx, apotek.PenerimaanStok{
		Unit: unit, KFA: b.kfa, Nama: "Obat Rekap Uji", Batch: "RKP-" + unit[max(0, len(unit)-4):], ED: ed, Jumlah: 100, Sumber: "GFK Kabupaten", OlehNama: "Apt",
	}, olehApo); err != nil {
		t.Fatalf("Terima %s: %v", unit, err)
	}
	if _, err := b.s.Serahkan(ctx, apotek.Permintaan{
		Unit: unit, VID: "V-RKP-" + unit, VisitedAt: now, Resep: []rajal.Resep{{Kfa: b.kfa, Nama: "Obat Rekap Uji", Jumlah: keluar}},
		Telaah: []string{"administratif", "farmasetik", "klinis"}, Penerima: "Penerima", OlehID: "u-apo", Nama: "Apt", Peran: "apoteker_unit",
	}, olehApo); err != nil {
		t.Fatalf("Serahkan %s: %v", unit, err)
	}
	pg, err := b.s.AjukanLPLPO(ctx, unit, bulan, "Catatan uji", "Apt "+unit, olehApo)
	if err != nil {
		t.Fatalf("AjukanLPLPO %s: %v", unit, err)
	}
	if setujui != nil {
		olehGFK := audit.Pelaku{UserID: "u-gfk", FacilityID: apotek.UnitGFK, Peran: "gfk"}
		if _, err := b.s.SetujuiLPLPO(ctx, unit, bulan, setujui, "OK", "Petugas GFK", olehGFK); err != nil {
			t.Fatalf("SetujuiLPLPO %s: %v", unit, err)
		}
	}
	return pg.TotalDiminta()
}

func TestRekapPengajuanHideShowDanAgregasi(t *testing.T) {
	b := siapkan(t)
	jam := time.Date(2026, 12, 15, 9, 0, 0, 0, b.lk.Now().Location())
	b.lk.Now = func() time.Time { return jam }
	b.s.Now = func() time.Time { return jam }
	bulan := jam.Format("2006-01")

	stokGFK := b.stokGFK()
	// Tiga Puskesmas: satu DISETUJUI (stokGFK+50), satu DIAJUKAN (dimintaUnit1), satu DISETUJUI dengan nilai 0.
	setuju0 := stokGFK + 50
	buatPengajuanUji(t, b, b.lk.Units[0].ID, bulan, 350, map[string]int{b.kfa: setuju0})
	dimintaUnit1 := buatPengajuanUji(t, b, b.lk.Units[1].ID, bulan, 200, nil)
	buatPengajuanUji(t, b, b.lk.Units[2].ID, bulan, 150, map[string]int{b.kfa: 0})
	wantKebutuhan := setuju0 + dimintaUnit1
	wantKurang := wantKebutuhan - stokGFK

	// Default: baris nol disembunyikan, kedua panel <details> tertutup.
	code, body, _ := b.get(t, "/gfk/rekap-pengajuan?bulan="+bulan)
	if code != http.StatusOK {
		t.Fatalf("GET rekap-pengajuan = %d", code)
	}
	for _, want := range []string{"Ringkasan agregat kebutuhan obat kabupaten", "Tampilkan baris nol", "Kurang " + strconv.Itoa(wantKurang), "data-lipat-rekap"} {
		if !strings.Contains(body, want) {
			t.Errorf("respons default kurang %q", want)
		}
	}
	if strings.Contains(body, "data-lipat-rekap open") {
		t.Error("panel rincian seharusnya tertutup secara default (hide/show)")
	}
	for _, terlarang := range []string{"NIK", "No. RM", "Diagnosis", "SOAP"} {
		if strings.Contains(body, terlarang) {
			t.Errorf("halaman rekap memuat %q (melanggar Zero Patient Data)", terlarang)
		}
	}

	// Saat ?tampil=semua&buka=semua: baris nol ikut tampil dan panel terbuka.
	code, bodySemua, _ := b.get(t, "/gfk/rekap-pengajuan?bulan="+bulan+"&tampil=semua&buka=semua")
	if code != http.StatusOK {
		t.Fatalf("GET tampil=semua = %d", code)
	}
	if !strings.Contains(bodySemua, "Sembunyikan baris nol") || !strings.Contains(bodySemua, "data-lipat-rekap open") {
		t.Error("mode tampil=semua&buka=semua tidak membuka panel dan toggle sembunyikan")
	}
	rekapNol := b.h.hitungRekapPengajuan(bulan, jam, false)
	rekapSemua := b.h.hitungRekapPengajuan(bulan, jam, true)
	if len(rekapNol.Obat) != 1 {
		t.Errorf("default sembunyikan nol: len=%d, want 1", len(rekapNol.Obat))
	}
	if rekapNol.JmlDisetujui != 2 || rekapNol.JmlDiajukan != 1 || rekapNol.JmlBelum != len(b.lk.Units)-3 {
		t.Errorf("status unit salah: disetujui=%d diajukan=%d belum=%d", rekapNol.JmlDisetujui, rekapNol.JmlDiajukan, rekapNol.JmlBelum)
	}
	if rekapNol.Obat[0].Kebutuhan != wantKebutuhan || rekapNol.Obat[0].KurangGFK != wantKurang {
		t.Errorf("kebutuhan=%d kurang=%d, want %d dan %d", rekapNol.Obat[0].Kebutuhan, rekapNol.Obat[0].KurangGFK, wantKebutuhan, wantKurang)
	}
	if rekapNol.TotalDisetujui != setuju0 {
		t.Errorf("TotalDisetujui=%d, want %d", rekapNol.TotalDisetujui, setuju0)
	}
	if len(rekapSemua.Obat) <= len(rekapNol.Obat) {
		t.Errorf("tampil=semua harus menyertakan baris nol: semua=%d <= non-nol=%d", len(rekapSemua.Obat), len(rekapNol.Obat))
	}

	// Kasus khusus: semua pengajuan DISETUJUI dengan nilai 0 tidak boleh jatuh kembali ke TotalDiminta.
	b2 := siapkan(t)
	b2.lk.Now = func() time.Time { return jam }
	b2.s.Now = func() time.Time { return jam }
	buatPengajuanUji(t, b2, b2.lk.Units[0].ID, bulan, 350, map[string]int{b2.kfa: 0})
	rkNol := b2.h.hitungRekapPengajuan(bulan, jam, false)
	if len(rkNol.Obat) != 1 || rkNol.Obat[0].Kebutuhan != 0 || rkNol.Obat[0].KurangGFK != 0 {
		t.Errorf("DISETUJUI=0 tidak boleh jatuh ke diminta: %+v", rkNol.Obat)
	}
}

func TestRekapPengajuanXLSXDanAmanSel(t *testing.T) {
	b := siapkan(t)
	jam := time.Date(2026, 12, 15, 9, 0, 0, 0, b.lk.Now().Location())
	b.lk.Now = func() time.Time { return jam }
	b.s.Now = func() time.Time { return jam }
	bulan := jam.Format("2006-01")
	buatPengajuanUji(t, b, b.lk.Units[0].ID, bulan, 350, map[string]int{b.kfa: 120})

	// Cek amanSel untuk formula injection termasuk spasi ASCII dan LF.
	for _, in := range []string{"=SUM(A1)", "+1+1", "-2", "@cmd", " =1+1", "\t=1", "\n=1", "\r=1"} {
		if got := ekspor.Aman(in); !strings.HasPrefix(got, "'") {
			t.Errorf("ekspor.Aman(%q) = %q, harus diawali kutip tunggal", in, got)
		}
	}
	if got := ekspor.Aman("Paracetamol 500 mg"); got != "Paracetamol 500 mg" {
		t.Errorf("amanSel teks biasa berubah: %q", got)
	}

	// Cek endpoint XLSX & isi workbook (zero reporting: baris nol tetap ada).
	code, body, hdr := b.get(t, "/gfk/rekap-pengajuan/ekspor.xlsx?bulan="+bulan)
	if code != http.StatusOK {
		t.Fatalf("GET ekspor.xlsx = %d", code)
	}
	if ct := hdr.Get("Content-Type"); !strings.Contains(ct, "spreadsheetml.sheet") {
		t.Errorf("Content-Type = %q", ct)
	}
	if cc := hdr.Get("Cache-Control"); cc != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", cc)
	}
	f, err := excelize.OpenReader(bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatalf("buka xlsx: %v", err)
	}
	defer func() { _ = f.Close() }()
	rowsObat, err := f.GetRows("Ringkasan Obat")
	if err != nil {
		t.Fatalf("GetRows Ringkasan Obat: %v", err)
	}
	rekapSemua := b.h.hitungRekapPengajuan(bulan, jam, true)
	if len(rowsObat) != len(rekapSemua.Obat)+1 {
		t.Errorf("jumlah baris Ringkasan Obat = %d, want %d (zero reporting)", len(rowsObat), len(rekapSemua.Obat)+1)
	}
	rowsUnit, err := f.GetRows("Status Puskesmas")
	if err != nil {
		t.Fatalf("GetRows Status Puskesmas: %v", err)
	}
	if len(rowsUnit) != len(b.lk.Units)+1 {
		t.Errorf("jumlah baris Status Puskesmas = %d, want %d", len(rowsUnit), len(b.lk.Units)+1)
	}
}
