package apotek_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/manajemen"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/publicportal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

func buatPemakaianLPLPO(t *testing.T, s *apotek.Store, unit, kfa string, jumlahKeluar int) string {
	t.Helper()
	ctx := context.Background()
	now := s.Now()
	ed := now.AddDate(1, 0, 0)
	oleh := audit.Pelaku{UserID: "u-apo", FacilityID: unit, Peran: "apoteker_unit"}
	b, err := s.Terima(ctx, apotek.PenerimaanStok{
		Unit: unit, KFA: kfa, Nama: "Paracetamol Uji", Batch: "LPL-01", ED: ed, Jumlah: 100, Sumber: "GFK Kabupaten", OlehNama: "Apt",
	}, oleh)
	if err != nil {
		t.Fatalf("Terima: %v", err)
	}
	_, err = s.Serahkan(ctx, apotek.Permintaan{
		Unit: unit, VID: "V-LPLPO-1", VisitedAt: now, Resep: []rajal.Resep{{Kfa: kfa, Nama: b.Nama, Jumlah: jumlahKeluar}},
		Telaah: []string{"administratif", "farmasetik", "klinis"}, Penerima: "Penerima Uji", OlehID: "u-apo", Nama: "Apt", Peran: "apoteker_unit",
	}, oleh)
	if err != nil {
		t.Fatalf("Serahkan: %v", err)
	}
	return now.Format("2006-01")
}

func TestPengajuanDanPersetujuanLPLPO(t *testing.T) {
	ctx := context.Background()
	const unit, kfa = "pkm-mantangai", "92004604"
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	s := apotek.NewStore(rajal.NewStore(lk, cat))
	if s.Param, err = apotek.MuatParameterLPLPO(rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	jam := time.Date(2026, 12, 15, 9, 0, 0, 0, loket.WIB)
	s.Now = func() time.Time { return jam }
	bulan := buatPemakaianLPLPO(t, s, unit, kfa, 350)
	olehApo := audit.Pelaku{UserID: "u-apo", FacilityID: unit, Peran: "apoteker_unit"}
	olehGFK := audit.Pelaku{UserID: "u-gfk", FacilityID: apotek.UnitGFK, Peran: "gfk"}

	if _, err := s.AjukanLPLPO(ctx, unit, "2026-11", "", "Apt", olehApo); !errors.Is(err, apotek.ErrLPLPOKosong) {
		t.Errorf("bulan kosong: err=%v, want ErrLPLPOKosong", err)
	}
	if _, err := s.AjukanLPLPO(ctx, unit, "2099-01", "", "Apt", olehApo); !errors.Is(err, apotek.ErrLPLPOBulan) {
		t.Errorf("bulan depan: err=%v, want ErrLPLPOBulan", err)
	}
	if _, err := s.SetujuiLPLPO(ctx, unit, bulan, nil, "", "Petugas GFK", olehGFK); !errors.Is(err, apotek.ErrLPLPOBelumDiajukan) {
		t.Errorf("setujui sebelum diajukan: err=%v, want ErrLPLPOBelumDiajukan", err)
	}

	// Ajukan lalu perbarui saat masih DIAJUKAN.
	p1, err := s.AjukanLPLPO(ctx, unit, bulan, "Catatan awal", "Apt Mantangai", olehApo)
	if err != nil {
		t.Fatalf("AjukanLPLPO 1: %v", err)
	}
	if p1.Status != apotek.StatusLPLPODiajukan || p1.TotalDiminta() <= 0 {
		t.Fatalf("status=%q total=%d", p1.Status, p1.TotalDiminta())
	}
	p2, err := s.AjukanLPLPO(ctx, unit, bulan, "Catatan revisi", "Apt Mantangai", olehApo)
	if err != nil {
		t.Fatalf("AjukanLPLPO 2 (revisi): %v", err)
	}
	if p2.CatatanUnit != "Catatan revisi" {
		t.Errorf("catatan revisi tidak tersimpan: %q", p2.CatatanUnit)
	}

	// Deep copy check: mutasi hasil baca tidak memengaruhi Store.
	p2.Item[0].Diminta = 999999
	baca, ok := s.PengajuanLPLPO(unit, bulan)
	if !ok || baca.Item[0].Diminta == 999999 {
		t.Fatal("PengajuanLPLPO tidak melakukan deep copy")
	}

	// Validasi jumlah disetujui negatif / > 100.000 ditolak.
	if _, err := s.SetujuiLPLPO(ctx, unit, bulan, map[string]int{kfa: -1}, "", "GFK", olehGFK); !errors.Is(err, apotek.ErrLPLPOJumlahSetuju) {
		t.Errorf("jumlah negatif: err=%v, want ErrLPLPOJumlahSetuju", err)
	}

	// Setujui dengan penyesuaian jumlah.
	setuju, err := s.SetujuiLPLPO(ctx, unit, bulan, map[string]int{kfa: 55}, "Stok pusat dibatasi", "Petugas GFK", olehGFK)
	if err != nil {
		t.Fatalf("SetujuiLPLPO: %v", err)
	}
	if setuju.Status != apotek.StatusLPLPODisetujui || setuju.Item[0].Disetujui != 55 {
		t.Fatalf("hasil setuju tidak sesuai: %+v", setuju)
	}

	// Setelah DISETUJUI, pengajuan ulang maupun persetujuan ulang wajib ditolak.
	if _, err := s.AjukanLPLPO(ctx, unit, bulan, "Coba ubah", "Apt", olehApo); !errors.Is(err, apotek.ErrLPLPOSudahDisetujui) {
		t.Errorf("ajukan setelah disetujui: err=%v, want ErrLPLPOSudahDisetujui", err)
	}
	if _, err := s.SetujuiLPLPO(ctx, unit, bulan, map[string]int{kfa: 10}, "", "GFK", olehGFK); !errors.Is(err, apotek.ErrLPLPOSudahDisetujui) {
		t.Errorf("setujui ulang: err=%v, want ErrLPLPOSudahDisetujui", err)
	}

	// Pastikan audit CREATE, UPDATE (revisi), & APPROVE tercatat tanpa data pasien (Jejak memfilter per FacilityID).
	var adaCreate, adaUpdate, adaApprove bool
	for _, a := range lk.Jejak(unit, 100) {
		if a.Aksi == "CREATE pengajuan LPLPO" && a.Target == unit+" "+bulan {
			adaCreate = true
		}
		if a.Aksi == "UPDATE pengajuan LPLPO" && a.Target == unit+" "+bulan {
			adaUpdate = true
		}
	}
	for _, a := range lk.Jejak(apotek.UnitGFK, 100) {
		if a.Aksi == "APPROVE pengajuan LPLPO" && a.Target == unit+" "+bulan {
			adaApprove = true
		}
	}
	if !adaCreate || !adaUpdate || !adaApprove {
		t.Errorf("audit pengajuan/persetujuan tidak lengkap: create=%v update=%v approve=%v", adaCreate, adaUpdate, adaApprove)
	}
}

func TestHTTPApotekLPLPOKirimIsolasi(t *testing.T) {
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	s := apotek.NewStore(rajal.NewStore(lk, cat))
	if s.Param, err = apotek.MuatParameterLPLPO(rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	jam := time.Date(2026, 12, 15, 9, 0, 0, 0, loket.WIB)
	s.Now = func() time.Time { return jam }
	const unitA, unitB, kfa = "pkm-mantangai", "pkm-selat", "92004604"
	bulan := buatPemakaianLPLPO(t, s, unitA, kfa, 350)

	funcs := publicportal.Funcs(rmekapuas.Assets)
	for _, f := range []map[string]any{loket.Funcs(), rajal.Funcs(), ranap.Funcs(), manajemen.Funcs()} {
		for k, v := range f {
			funcs[k] = v
		}
	}
	funcs["persen"] = laporan.TeksPersen
	funcs["menuAtas"] = workspace.MenuAtas
	funcs["izin"] = workspace.Boleh
	rend, err := web.NewRenderer(rmekapuas.Assets, funcs)
	if err != nil {
		t.Fatalf("NewRenderer: %v", err)
	}
	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env = "staging"
	h := apotek.New(cfg, rend, s)
	mux := http.NewServeMux()
	h.Routes(mux)

	sessA := auth.Session{UserID: "u-apo-a", Nama: "Apoteker A", Aktif: auth.Penugasan{Peran: "apoteker_unit", FacilityID: unitA}}
	// Kirim form menyisipkan unit/facility_id palsu; handler wajib memakai unit sesi (unitA).
	form := url.Values{"bulan": {bulan}, "unit": {unitB}, "facility_id": {unitB}, "catatan": {"Kirim unit A"}}
	r := httptest.NewRequest(http.MethodPost, "/rme/apotek/lplpo/kirim", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r.WithContext(auth.WithSession(r.Context(), sessA)))
	if w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "ok=kirim") {
		t.Fatalf("POST kirim LPLPO: code=%d loc=%q", w.Code, w.Header().Get("Location"))
	}
	if _, ok := s.PengajuanLPLPO(unitB, bulan); ok {
		t.Error("pengajuan LPLPO bocor ke unitB dari parameter form")
	}
	if pg, ok := s.PengajuanLPLPO(unitA, bulan); !ok || pg.Status != apotek.StatusLPLPODiajukan {
		t.Fatalf("pengajuan unitA tidak tersimpan: ok=%v pg=%+v", ok, pg)
	}

	// GET halaman LPLPO menampilkan chip "Diajukan ke GFK".
	r = httptest.NewRequest(http.MethodGet, "/rme/apotek/lplpo?bulan="+bulan+"&ok=kirim", nil)
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r.WithContext(auth.WithSession(r.Context(), sessA)))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Diajukan ke GFK") {
		t.Fatalf("GET /rme/apotek/lplpo: code=%d tanpa chip 'Diajukan ke GFK'", w.Code)
	}

	// Setelah disetujui GFK, kirim ulang wajib ditolak 422.
	if _, err := s.SetujuiLPLPO(context.Background(), unitA, bulan, map[string]int{kfa: 40}, "OK GFK", "GFK", audit.Pelaku{UserID: "u-gfk", FacilityID: apotek.UnitGFK, Peran: "gfk"}); err != nil {
		t.Fatalf("SetujuiLPLPO: %v", err)
	}
	r = httptest.NewRequest(http.MethodPost, "/rme/apotek/lplpo/kirim", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, r.WithContext(auth.WithSession(r.Context(), sessA)))
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("kirim ulang setelah DISETUJUI: code=%d, want 422", w.Code)
	}
}

func TestPostgresPengajuanLPLPO(t *testing.T) {
	url := os.Getenv("DATABASE_URL_UJI")
	if url == "" {
		t.Skip("DATABASE_URL_UJI kosong; uji PostgreSQL dilewati")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := db.Buka(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrasi(ctx, pool, rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.MigrasiTurun(context.Background(), pool, rmekapuas.Assets); err != nil {
			t.Errorf("migrasi turun: %v", err)
		}
	})
	pg := &apotek.Postgres{Pool: pool}
	now := time.Now().Truncate(time.Microsecond)
	const unit, bulan = "pkm-mantangai", "2026-12"
	p := apotek.PengajuanLPLPO{
		Unit: unit, Bulan: bulan, Status: apotek.StatusLPLPODiajukan, CatatanUnit: "Awal",
		DiajukanOleh: "Apt Uji", DiajukanAt: now,
		Item: []apotek.ItemPengajuanLPLPO{{KFA: "92001267", Nama: "Paracetamol", Diminta: 80}},
	}
	if err := pg.SimpanPengajuanLPLPO(ctx, p); err != nil {
		t.Fatalf("SimpanPengajuanLPLPO 1: %v", err)
	}
	p.CatatanUnit = "Revisi"
	if err := pg.SimpanPengajuanLPLPO(ctx, p); err != nil {
		t.Fatalf("SimpanPengajuanLPLPO 2: %v", err)
	}
	p.Status = apotek.StatusLPLPODisetujui
	p.CatatanGFK = "OK"
	p.DisetujuiOleh = "Petugas GFK"
	p.DisetujuiAt = now.Add(time.Minute)
	p.Item[0].Disetujui = 60
	if err := pg.SetujuiPengajuanLPLPO(ctx, p); err != nil {
		t.Fatalf("SetujuiPengajuanLPLPO: %v", err)
	}
	if err := pg.SimpanPengajuanLPLPO(ctx, p); !errors.Is(err, apotek.ErrLPLPOSudahDisetujui) {
		t.Errorf("overwrite setelah DISETUJUI: err=%v, want ErrLPLPOSudahDisetujui", err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM lplpo_pengajuan WHERE facility_id = $1 AND bulan = $2`, unit, bulan); err == nil {
		t.Error("DELETE lplpo_pengajuan seharusnya ditolak trigger tolak_hapus()")
	}
	muat, err := pg.MuatPengajuanLPLPO(ctx, now.Add(-time.Hour))
	if err != nil {
		t.Fatalf("MuatPengajuanLPLPO: %v", err)
	}
	if len(muat) != 1 || muat[0].Status != apotek.StatusLPLPODisetujui || muat[0].Item[0].Disetujui != 60 {
		t.Fatalf("hasil muat tidak sesuai: %+v", muat)
	}
}
