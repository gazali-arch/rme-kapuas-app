package gfk

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

func TestGFKAlurPengajuanPersetujuanLPLPODanPrefillSBBK(t *testing.T) {
	b := siapkan(t)
	ctx := context.Background()
	unit := "pkm-mantangai"
	now := b.s.Now()
	bulan := now.Format("2006-01")
	olehApo := audit.Pelaku{UserID: "u-apo", FacilityID: unit, Peran: "apoteker_unit"}

	// Siapkan stok dan pemakaian resep di Puskesmas agar LPLPO memiliki Permintaan > 0.
	if _, err := b.s.Terima(ctx, apotek.PenerimaanStok{
		Unit: unit, KFA: b.kfa, Nama: "Obat Uji", Batch: "LPLGFK-1", ED: now.AddDate(1, 0, 0), Jumlah: 100, Sumber: "GFK Kabupaten", OlehNama: "Apt",
	}, olehApo); err != nil {
		t.Fatalf("Terima: %v", err)
	}
	if _, err := b.s.Serahkan(ctx, apotek.Permintaan{
		Unit: unit, VID: "V-LPLGFK-1", VisitedAt: now, Resep: []rajal.Resep{{Kfa: b.kfa, Nama: "Obat Uji", Jumlah: 350}},
		Telaah: []string{"administratif", "farmasetik", "klinis"}, Penerima: "Pasien Rahasia", OlehID: "u-apo", Nama: "Apt", Peran: "apoteker_unit",
	}, olehApo); err != nil {
		t.Fatalf("Serahkan: %v", err)
	}

	// 1. Apoteker Puskesmas mengirim LPLPO.
	pg, err := b.s.AjukanLPLPO(ctx, unit, bulan, "Mohon diprioritaskan", "Apt Mantangai", olehApo)
	if err != nil {
		t.Fatalf("AjukanLPLPO: %v", err)
	}
	if pg.Status != apotek.StatusLPLPODiajukan {
		t.Fatalf("status = %q", pg.Status)
	}

	// 2. GFK melihat status "Diajukan" di rekap & unit detail, tanpa data pasien.
	code, body, _ := b.get(t, "/gfk/lplpo?bulan="+bulan)
	if code != http.StatusOK || !strings.Contains(body, "Diajukan") {
		t.Fatalf("GET /gfk/lplpo: code=%d tanpa label Diajukan", code)
	}
	if strings.Contains(body, "Pasien Rahasia") {
		t.Error("data pasien bocor di rekap LPLPO GFK")
	}
	code, body, _ = b.get(t, "/gfk/lplpo/"+unit+"?bulan="+bulan)
	if code != http.StatusOK || !strings.Contains(body, "Setujui LPLPO") || !strings.Contains(body, "Mohon diprioritaskan") {
		t.Fatalf("GET /gfk/lplpo/%s: code=%d form persetujuan tidak tampil", unit, code)
	}

	// 3. Unit tidak dikenal -> 404.
	if code, _, _ = b.post(t, "/gfk/lplpo/pkm-fiktif/setujui", url.Values{"bulan": {bulan}}); code != http.StatusNotFound {
		t.Errorf("setujui unit fiktif: code=%d, want 404", code)
	}

	// 4. GFK menyetujui dengan penyesuaian jumlah 42.
	code, _, hdr := b.post(t, "/gfk/lplpo/"+unit+"/setujui", url.Values{
		"bulan": {bulan}, "setuju_" + b.kfa: {"42"}, "catatan_gfk": {"Disesuaikan stok pusat"},
	})
	if code != http.StatusSeeOther || !strings.Contains(hdr.Get("Location"), "ok=setuju") {
		t.Fatalf("POST setujui: code=%d loc=%q", code, hdr.Get("Location"))
	}

	// 5. Halaman unit detail menampilkan "Disetujui" dan tautan SBBK berprefill.
	code, body, _ = b.get(t, "/gfk/lplpo/"+unit+"?bulan="+bulan+"&ok=setuju")
	if code != http.StatusOK || !strings.Contains(body, "Buat SBBK sesuai persetujuan") || !strings.Contains(body, "Disesuaikan stok pusat") {
		t.Fatalf("GET unit setelah setujui: code=%d tanpa tautan SBBK prefill", code)
	}

	// 6. Halaman SBBK dengan ?tujuan=<unit>&bulan=<bulan> mengisi otomatis jumlah 42.
	code, body, _ = b.get(t, "/gfk/sbbk?tujuan="+unit+"&bulan="+bulan)
	if code != http.StatusOK || !strings.Contains(body, `name="j_`+b.kfa+`" inputmode="numeric" value="42"`) {
		t.Fatalf("GET /gfk/sbbk prefill gagal: code=%d tidak menemukan value=\"42\" untuk %s", code, b.kfa)
	}
	if strings.Contains(body, "Pasien Rahasia") {
		t.Error("data pasien bocor di halaman SBBK GFK")
	}

	// 7. Pastikan endpoint persetujuan terlindung izin GFK (403 untuk apoteker_unit).
	authSvc, err := auth.NewService(auth.NewMemUsers(), auth.Argon2id{}, 30*time.Minute)
	if err != nil {
		t.Fatalf("auth.NewService: %v", err)
	}
	sessNonGFK, err := authSvc.Sessions.Create(auth.User{
		ID: "u-apo-non", Username: "apo-non", Nama: "Bukan GFK", Aktif: true,
		Penugasan: []auth.Penugasan{{Peran: "apoteker_unit", FacilityID: unit}},
	})
	if err != nil {
		t.Fatalf("Sessions.Create: %v", err)
	}
	authMux := authSvc.Wajib(b.mux, Awalan, []auth.Aturan{{Awalan: Awalan, Izin: auth.IzinGFK}})
	r := httptest.NewRequest(http.MethodPost, "/gfk/lplpo/"+unit+"/setujui", strings.NewReader("bulan="+bulan))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.AddCookie(&http.Cookie{Name: auth.CookieSesi, Value: sessNonGFK.ID})
	w := httptest.NewRecorder()
	authMux.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Errorf("POST setujui oleh apoteker_unit: status=%d, want 403", w.Code)
	}
}
