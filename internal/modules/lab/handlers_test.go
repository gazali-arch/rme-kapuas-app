package lab_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/lab"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/publicportal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/workspace"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
)

const (
	unitA  = "pkm-mantangai"
	unitB  = "pkm-palingkau"
	desaA1 = "62.03.09.2005"
	titA1  = "upk-6203092005-03"
)

type bengkel struct {
	h   *lab.Handler
	mux *http.ServeMux
	lk  *loket.Store
	rj  *rajal.Store
	s   *lab.Store
	now *time.Time
}

func siapkanBengkel(t *testing.T) bengkel {
	t.Helper()
	now := time.Date(2026, 12, 15, 2, 0, 0, 0, time.UTC) // 09:00 WIB
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("loket.NewStore: %v", err)
	}
	lk.Now = func() time.Time { return now }
	lk.SetAudit(audit.NewMemori())

	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("rajal.LoadCatalog: %v", err)
	}
	rj := rajal.NewStore(lk, cat)
	s := lab.NewStore(rj)

	funcs := publicportal.Funcs(rmekapuas.Assets)
	for _, f := range []map[string]any{loket.Funcs(), rajal.Funcs(), ranap.Funcs()} {
		for k, v := range f {
			funcs[k] = v
		}
	}
	funcs["persen"] = laporan.TeksPersen
	funcs["menuAtas"] = workspace.MenuAtas
	funcs["izin"] = workspace.Boleh
	rend, err := web.NewRenderer(rmekapuas.Assets, funcs)
	if err != nil {
		t.Fatalf("web.NewRenderer: %v", err)
	}

	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env = "staging"
	cfg.Version = "uji"

	h := lab.New(cfg, rend, s)
	mux := http.NewServeMux()
	h.Routes(mux)
	return bengkel{h: h, mux: mux, lk: lk, rj: rj, s: s, now: &now}
}

func sesiLab(id, unit string) auth.Session {
	p := auth.Penugasan{Peran: lab.PeranLab, FacilityID: unit}
	return auth.Session{UserID: id, Username: id, Nama: "ATLM " + id, Penugasan: []auth.Penugasan{p}, Aktif: p}
}

type stubPIN struct {
	mu    sync.Mutex
	err   error
	valid string
}

func (p *stubPIN) CekPIN(_ auth.Session, _ audit.Pelaku, pin string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.err != nil {
		return p.err
	}
	if strings.TrimSpace(pin) == "" {
		return auth.ErrPINKosong
	}
	if pin != p.valid {
		return auth.ErrPINSalah
	}
	return nil
}

type stubPenyimpanLab struct {
	mu        sync.Mutex
	muat      []lab.Hasil
	tersimpan []lab.Hasil
	errMuat   error
	errSimpan error
}

func (st *stubPenyimpanLab) Simpan(_ context.Context, h lab.Hasil, _ time.Time) error {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.errSimpan != nil {
		return st.errSimpan
	}
	st.tersimpan = append(st.tersimpan, h)
	return nil
}

func (st *stubPenyimpanLab) Muat(context.Context, time.Time) ([]lab.Hasil, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.errMuat != nil {
		return nil, st.errMuat
	}
	return append([]lab.Hasil(nil), st.muat...), nil
}

func (b bengkel) buatOrder(t *testing.T, unit, pasienID string, order ...string) loket.Baris {
	t.Helper()
	pelLok := audit.Pelaku{UserID: "lok-uji", Peran: "loket_kasir", FacilityID: unit}
	k, err := b.lk.DaftarKunjungan(b.lk.UnitByID(unit), pasienID, "UMUM", "dr. Contoh A", "UMUM", "Sakit", pelLok)
	if err != nil {
		t.Fatalf("DaftarKunjungan(%s, %s): %v", unit, pasienID, err)
	}
	if len(order) > 0 {
		pelDok := audit.Pelaku{UserID: "dok-uji", Peran: "dokter", FacilityID: unit}
		if err := b.rj.Simpan(k.ID, "penunjang", nil, map[string][]string{"lab": order}, pelDok); err != nil {
			t.Fatalf("rj.Simpan penunjang: %v", err)
		}
	}
	row, ok := b.lk.KunjunganByID(k.ID)
	if !ok {
		t.Fatalf("kunjungan %s tidak ditemukan", k.ID)
	}
	return row
}

func (b bengkel) buatOrderPustu(t *testing.T, unit, desa, tit, pasienID string, order ...string) loket.Baris {
	t.Helper()
	pel := audit.Pelaku{UserID: "pu-uji", Peran: "nakes_pustu", FacilityID: unit}
	k, err := b.lk.DaftarLayananJejaring(b.lk.UnitByID(unit), desa, pasienID, tit, "Bd. Uji", "UMUM", loket.LayananPengobatan, pel)
	if err != nil {
		t.Fatalf("DaftarLayananJejaring: %v", err)
	}
	if len(order) > 0 {
		if err := b.rj.Simpan(k.ID, "penunjang", nil, map[string][]string{"lab": order}, pel); err != nil {
			t.Fatalf("rj.Simpan penunjang pustu: %v", err)
		}
	}
	row, ok := b.lk.KunjunganByID(k.ID)
	if !ok {
		t.Fatalf("kunjungan pustu %s tidak ditemukan", k.ID)
	}
	return row
}

func (b bengkel) do(t *testing.T, method, path string, body io.Reader, ct string, s *auth.Session) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, body)
	if ct != "" {
		r.Header.Set("Content-Type", ct)
	}
	if s != nil {
		r = r.WithContext(auth.WithSession(r.Context(), *s))
	}
	w := httptest.NewRecorder()
	b.mux.ServeHTTP(w, r)
	return w
}

func (b bengkel) get(t *testing.T, path string, s auth.Session) *httptest.ResponseRecorder {
	t.Helper()
	return b.do(t, http.MethodGet, path, nil, "", &s)
}

func (b bengkel) postForm(t *testing.T, path string, form url.Values, s *auth.Session) *httptest.ResponseRecorder {
	t.Helper()
	return b.do(t, http.MethodPost, path, strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", s)
}

func (b bengkel) semuaJejak(unit string) string {
	var out []string
	for _, a := range b.lk.Jejak(unit, 500) {
		out = append(out, a.Aksi+" | "+a.Target)
	}
	return strings.Join(out, "\n")
}

func TestWorklistUrutanStatusKritisDanIsolasiUnit(t *testing.T) {
	b := siapkanBengkel(t)
	sA := sesiLab("labA", unitA)
	sB := sesiLab("labB", unitB)

	// Worklist kosong.
	if w := b.get(t, "/rme/lab", sA); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Belum ada permintaan laboratorium hari ini") {
		t.Fatalf("worklist kosong = %d", w.Code)
	}

	// Kunjungan tanpa order, kunjungan kemarin, dan kunjungan unit lain tidak boleh tampil di worklist unitA.
	tanpaOrder := b.buatOrder(t, unitA, "P-0001")
	asal := *b.now
	*b.now = asal.Add(-24 * time.Hour)
	kemarin := b.buatOrder(t, unitA, "P-0002", "GDS")
	*b.now = asal
	milikB := b.buatOrder(t, unitB, "P-0003", "GDS")

	// 4 kunjungan hari ini di unitA dengan seluruh status worklist.
	rowBelum := b.buatOrder(t, unitA, "P-0004", "GDS", "HB")
	rowSebagian := b.buatOrder(t, unitA, "P-0005", "GDS", "HB")
	rowLengkap := b.buatOrder(t, unitA, "P-0006", "GDS", "HB")
	rowValid := b.buatOrder(t, unitA, "P-0007", "GDS")

	ctx := context.Background()
	pelA := sA.Pelaku(unitA)
	if _, err := b.s.Isi(ctx, rowSebagian, unitA, map[string]string{"GDS": "100"}, "", sA.Nama, pelA); err != nil {
		t.Fatal(err)
	}
	if _, err := b.s.Isi(ctx, rowLengkap, unitA, map[string]string{"GDS": "45", "HB": "13"}, "", sA.Nama, pelA); err != nil {
		t.Fatal(err)
	}
	if _, err := b.s.Isi(ctx, rowValid, unitA, map[string]string{"GDS": "95"}, "", sA.Nama, pelA); err != nil {
		t.Fatal(err)
	}
	if _, err := b.s.Validasi(ctx, rowValid, sA.Nama, pelA); err != nil {
		t.Fatal(err)
	}

	wA := b.get(t, "/rme/lab", sA)
	bodyA := wA.Body.String()
	if wA.Code != http.StatusOK {
		t.Fatalf("worklist unitA = %d", wA.Code)
	}
	for _, want := range []string{rowBelum.K.ID, rowSebagian.K.ID, rowLengkap.K.ID, rowValid.K.ID, "Terisi", "Siap validasi", "Nilai kritis", `class="prio"`, "Tervalidasi"} {
		if !strings.Contains(bodyA, want) {
			t.Errorf("worklist unitA tanpa %q", want)
		}
	}
	for _, larang := range []string{tanpaOrder.K.ID, kemarin.K.ID, milikB.K.ID} {
		if strings.Contains(bodyA, larang) {
			t.Errorf("worklist unitA memuat kunjungan yang tidak seharusnya: %q", larang)
		}
	}
	if !strings.Contains(bodyA, `menunggu <span class="num">3</span> · tervalidasi <span class="num">1</span>`) {
		t.Error("hitungan menunggu/tervalidasi pada worklist tidak sesuai (want 3 dan 1)")
	}
	// Baris tervalidasi harus berada paling akhir setelah yang menunggu.
	if idxValid, idxBelum := strings.Index(bodyA, rowValid.K.ID), strings.Index(bodyA, rowBelum.K.ID); idxValid < 0 || idxBelum < 0 || idxValid < idxBelum {
		t.Errorf("urutan worklist salah: belum=%d valid=%d", idxBelum, idxValid)
	}

	// Isolasi worklist unitB.
	wB := b.get(t, "/rme/lab", sB)
	bodyB := wB.Body.String()
	if wB.Code != http.StatusOK || !strings.Contains(bodyB, milikB.K.ID) || strings.Contains(bodyB, rowBelum.K.ID) {
		t.Errorf("isolasi worklist unitB gagal (status=%d)", wB.Code)
	}
}

func TestHasilDanSimpanAlurPINValidasiDanBatas(t *testing.T) {
	b := siapkanBengkel(t)
	sA := sesiLab("labA", unitA)
	sB := sesiLab("labB", unitB)

	tanpaOrder := b.buatOrder(t, unitA, "P-0001")
	rowA := b.buatOrder(t, unitA, "P-0008", "GDS", "HB")
	rowB := b.buatOrder(t, unitB, "P-0003", "GDS")

	// 404 pada kunjungan tak ada, tanpa order, dan unit lain.
	for _, vid := range []string{"V-TIDAK-ADA", tanpaOrder.K.ID, rowB.K.ID} {
		if w := b.get(t, "/rme/lab/"+vid, sA); w.Code != http.StatusNotFound || !strings.Contains(w.Body.String(), "tidak ditemukan pada Puskesmas ini") {
			t.Errorf("GET /rme/lab/%s = %d, want 404", vid, w.Code)
		}
		if w := b.postForm(t, "/rme/lab/"+vid+"/simpan", url.Values{"aksi": {"simpan"}, "n_GDS": {"100"}}, &sA); w.Code != http.StatusNotFound {
			t.Errorf("POST /rme/lab/%s/simpan = %d, want 404", vid, w.Code)
		}
	}

	// GET hasil sah dengan banner ?ok=simpan, ?pdf=tidak, ?pdf=gagal, dan abaikan ?pdf=lain.
	if w := b.get(t, "/rme/lab/"+rowA.K.ID+"?ok=simpan&pdf=tidak", sA); w.Code != http.StatusOK ||
		!strings.Contains(w.Body.String(), "Hasil tersimpan") ||
		!strings.Contains(w.Body.String(), "Typst belum terpasang") {
		t.Errorf("GET hasil ok/pdf=tidak = %d", w.Code)
	}
	if w := b.get(t, "/rme/lab/"+rowA.K.ID+"?pdf=gagal", sA); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "belum berhasil dibuat") {
		t.Errorf("GET hasil pdf=gagal = %d", w.Code)
	}
	if w := b.get(t, "/rme/lab/"+rowA.K.ID+"?pdf=lain", sA); w.Code != http.StatusOK || strings.Contains(w.Body.String(), "PDF resmi") {
		t.Errorf("GET hasil pdf=lain seharusnya diabaikan (status=%d)", w.Code)
	}
	_ = sB

	// Body > (16 << 10) -> 400.
	oversize := strings.Repeat("a", (16<<10)+100)
	if w := b.do(t, http.MethodPost, "/rme/lab/"+rowA.K.ID+"/simpan", strings.NewReader("catatan="+oversize), "application/x-www-form-urlencoded", &sA); w.Code != http.StatusBadRequest {
		t.Errorf("body melebihi batas = %d, want 400", w.Code)
	}

	// Nilai tidak sah -> 422 mempertahankan input.
	if w := b.postForm(t, "/rme/lab/"+rowA.K.ID+"/simpan", url.Values{"aksi": {"simpan"}, "n_GDS": {"abc"}}, &sA); w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), `value="abc"`) {
		t.Errorf("nilai tidak sah = %d, want 422 dengan value abc", w.Code)
	}

	// Simpan sebagian dengan catatan > 500 rune multi-byte UTF-8 -> dipotong 500 rune.
	catatanPanjang := strings.Repeat("é", 520)
	wSimpan := b.postForm(t, "/rme/lab/"+rowA.K.ID+"/simpan", url.Values{"aksi": {"simpan"}, "n_GDS": {"105"}, "catatan": {catatanPanjang}}, &sA)
	if wSimpan.Code != http.StatusSeeOther || wSimpan.Header().Get("Location") != "/rme/lab/"+rowA.K.ID+"?ok=simpan" {
		t.Fatalf("simpan sebagian = %d %q", wSimpan.Code, wSimpan.Header().Get("Location"))
	}
	if h, ok := b.s.Hasil(rowA.K.ID); !ok || utf8.RuneCountInString(h.Catatan) != 500 {
		t.Errorf("catatan tidak dipotong tepat 500 rune: ok=%v len=%d", ok, utf8.RuneCountInString(h.Catatan))
	}
	if !strings.Contains(b.semuaJejak(unitA), "UPDATE hasil lab") {
		t.Error("UPDATE hasil lab tidak tercatat di audit")
	}

	// Fallback olehNama saat tanpa sesi dan h.PIN == nil.
	rowNoSess := b.buatOrder(t, unitA, "P-0008", "GDS")
	if w := b.postForm(t, "/rme/lab/"+rowNoSess.K.ID+"/simpan", url.Values{"aksi": {"simpan"}, "n_GDS": {"99"}}, nil); w.Code != http.StatusSeeOther {
		t.Fatalf("simpan tanpa sesi (PIN nil) = %d", w.Code)
	}
	if h, _ := b.s.Hasil(rowNoSess.K.ID); h.DiisiOleh != lab.PeranLab {
		t.Errorf("DiisiOleh tanpa sesi = %q, want %q", h.DiisiOleh, lab.PeranLab)
	}

	// Validasi dengan h.PIN != nil.
	pin := &stubPIN{valid: "246810"}
	b.h.PIN = pin

	// Tanpa sesi -> 422 ErrTanpaSesi.
	if w := b.postForm(t, "/rme/lab/"+rowA.K.ID+"/simpan", url.Values{"aksi": {"validasi"}, "n_GDS": {"105"}, "n_HB": {"13"}, "pin": {"246810"}}, nil); w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "Sesi petugas tidak ditemukan") {
		t.Errorf("validasi tanpa sesi = %d", w.Code)
	}

	// Seluruh cabang error PIN -> 422 pesan aman.
	for _, c := range []struct {
		nama string
		err  error
		pin  string
		want string
	}{
		{"PIN kosong", nil, "", "Isi PIN tanda tangan"},
		{"PIN belum ada", auth.ErrPINBelumAda, "111111", "PIN"},
		{"PIN salah", nil, "000000", "PIN"},
		{"PIN diblokir", auth.ErrPINDiblokir, "111111", "PIN"},
		{"error internal", errors.New("rahasia-internal"), "111111", "gangguan"},
	} {
		pin.err = c.err
		w := b.postForm(t, "/rme/lab/"+rowA.K.ID+"/simpan", url.Values{"aksi": {"validasi"}, "n_GDS": {"105"}, "n_HB": {"13"}, "pin": {c.pin}}, &sA)
		if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), c.want) || strings.Contains(w.Body.String(), "rahasia-internal") {
			t.Errorf("validasi %s = %d, want 422 memuat %q tanpa rahasia internal", c.nama, w.Code, c.want)
		}
	}
	pin.err = nil

	// PIN benar tetapi belum lengkap -> simpan draf lalu 422 ErrBelumLengkap.
	if w := b.postForm(t, "/rme/lab/"+rowA.K.ID+"/simpan", url.Values{"aksi": {"validasi"}, "n_GDS": {"110"}, "pin": {"246810"}}, &sA); w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "Isi semua hasil pemeriksaan") {
		t.Errorf("validasi belum lengkap = %d", w.Code)
	}
	if h, _ := b.s.Hasil(rowA.K.ID); h.Valid {
		t.Error("hasil belum lengkap tidak boleh terkunci")
	}

	// Error penyimpan saat Isi dan saat Validasi -> 422 pesan gangguan.
	st := &stubPenyimpanLab{errSimpan: errors.New("db penuh")}
	if err := b.s.PakaiPenyimpan(context.Background(), st); err != nil {
		t.Fatal(err)
	}
	if w := b.postForm(t, "/rme/lab/"+rowA.K.ID+"/simpan", url.Values{"aksi": {"simpan"}, "n_GDS": {"110"}}, &sA); w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "gangguan") {
		t.Errorf("simpan saat penyimpan gagal = %d", w.Code)
	}
	st.errSimpan = nil

	// Validasi sah -> 303 & terkunci.
	wOK := b.postForm(t, "/rme/lab/"+rowA.K.ID+"/simpan", url.Values{"aksi": {"validasi"}, "n_GDS": {"110"}, "n_HB": {"13"}, "pin": {"246810"}}, &sA)
	if wOK.Code != http.StatusSeeOther || wOK.Header().Get("Location") != "/rme/lab/"+rowA.K.ID {
		t.Fatalf("validasi sah = %d %q", wOK.Code, wOK.Header().Get("Location"))
	}
	if h, _ := b.s.Hasil(rowA.K.ID); !h.Valid || h.ValidOlehID != sA.UserID || h.ValidOleh != sA.Nama {
		t.Errorf("hasil setelah validasi = %+v", h)
	}
	if w := b.get(t, "/rme/lab/"+rowA.K.ID, sA); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), lab.NomorDokumen(b.lk.UnitByID(unitA), rowA)) {
		t.Errorf("halaman hasil tervalidasi seharusnya menampilkan NomorDokumen (status=%d)", w.Code)
	}
	if !strings.Contains(b.semuaJejak(unitA), "SIGN hasil lab") {
		t.Error("SIGN hasil lab tidak tercatat di audit")
	}

	// Ubah & validasi ulang setelah terkunci -> 422 lab.ErrTervalidasi.
	for _, aksi := range []string{"simpan", "validasi"} {
		if w := b.postForm(t, "/rme/lab/"+rowA.K.ID+"/simpan", url.Values{"aksi": {aksi}, "n_GDS": {"200"}, "n_HB": {"14"}, "pin": {"246810"}}, &sA); w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "terkunci") {
			t.Errorf("%s sesudah terkunci = %d, want 422 terkunci", aksi, w.Code)
		}
	}
}

func TestPoCTHasilPeriodeTervalidasiDanNomorDokumen(t *testing.T) {
	b := siapkanBengkel(t)
	ctx := context.Background()
	pel := audit.Pelaku{UserID: "pu-1", Peran: "nakes_pustu", FacilityID: unitA}

	// PakaiPenyimpan memuat data & meneruskan error Muat.
	errMuat := errors.New("gagal baca db")
	if err := b.s.PakaiPenyimpan(ctx, &stubPenyimpanLab{errMuat: errMuat}); !errors.Is(err, errMuat) {
		t.Errorf("PakaiPenyimpan error muat = %v, want %v", err, errMuat)
	}
	st := &stubPenyimpanLab{muat: []lab.Hasil{{VID: "V-PRELOAD", Unit: unitA, Valid: false}}}
	if err := b.s.PakaiPenyimpan(ctx, st); err != nil {
		t.Fatalf("PakaiPenyimpan valid: %v", err)
	}
	if b.s.JumlahEntri() != 1 {
		t.Errorf("JumlahEntri setelah muat = %d, want 1", b.s.JumlahEntri())
	}

	// IsiPoCT: gedung -> ErrBukanPoCT; non-PoCT (TG) -> ErrBukanPoCT; tanpa order -> ErrTanpaOrder.
	rowGedung := b.buatOrder(t, unitA, "P-0001", "GDS")
	if _, err := b.s.IsiPoCT(ctx, rowGedung, unitA, map[string]string{"GDS": "95"}, "Nakes", pel); !errors.Is(err, lab.ErrBukanPoCT) {
		t.Errorf("IsiPoCT kunjungan gedung = %v, want ErrBukanPoCT", err)
	}
	rowNonPoCT := b.buatOrderPustu(t, unitA, desaA1, titA1, "P-0002", "TG")
	if _, err := b.s.IsiPoCT(ctx, rowNonPoCT, unitA, map[string]string{"TG": "120"}, "Nakes", pel); !errors.Is(err, lab.ErrBukanPoCT) {
		t.Errorf("IsiPoCT tes non-PoCT = %v, want ErrBukanPoCT", err)
	}
	rowTanpaOrder := b.buatOrderPustu(t, unitA, desaA1, titA1, "P-0004")
	if _, err := b.s.IsiPoCT(ctx, rowTanpaOrder, unitA, map[string]string{"GDS": "95"}, "Nakes", pel); !errors.Is(err, lab.ErrTanpaOrder) {
		t.Errorf("IsiPoCT tanpa order = %v, want ErrTanpaOrder", err)
	}

	// IsiPoCT sebagian -> (false, nil), lengkap -> (true, nil) langsung tervalidasi.
	rowPoCT := b.buatOrderPustu(t, unitA, desaA1, titA1, "P-0008", "GDS", "HB")
	if selesai, err := b.s.IsiPoCT(ctx, rowPoCT, unitA, map[string]string{"GDS": "98"}, "Bd. Pustu", pel); err != nil || selesai {
		t.Fatalf("IsiPoCT sebagian = %v %v, want false nil", selesai, err)
	}
	if np := b.s.NilaiPoCT(rowPoCT.K.ID); np["GDS"] != "98" || np["HB"] != "" {
		t.Errorf("NilaiPoCT sebagian = %+v", np)
	}
	if selesai, err := b.s.IsiPoCT(ctx, rowPoCT, unitA, map[string]string{"GDS": "98", "HB": "13,2"}, "Bd. Pustu", pel); err != nil || !selesai {
		t.Fatalf("IsiPoCT lengkap = %v %v, want true nil", selesai, err)
	}
	if h, ok := b.s.Hasil(rowPoCT.K.ID); !ok || !h.Valid {
		t.Errorf("IsiPoCT lengkap seharusnya terkunci: %+v", h)
	}
	if _, err := b.s.IsiPoCT(ctx, rowPoCT, unitA, map[string]string{"GDS": "150", "HB": "14"}, "Bd. Pustu", pel); !errors.Is(err, lab.ErrTervalidasi) {
		t.Errorf("IsiPoCT ubah setelah terkunci = %v, want ErrTervalidasi", err)
	}

	// HasilPeriode & Tervalidasi: hanya hasil valid pada unit dan rentang [sejak, sampai).
	rowB := b.buatOrder(t, unitB, "P-0003", "GDS")
	if _, err := b.s.Isi(ctx, rowB, unitB, map[string]string{"GDS": "90"}, "", "ATLM B", audit.Pelaku{UserID: "labB", Peran: lab.PeranLab, FacilityID: unitB}); err != nil {
		t.Fatal(err)
	}
	if _, err := b.s.Validasi(ctx, rowB, "ATLM B", audit.Pelaku{UserID: "labB", Peran: lab.PeranLab, FacilityID: unitB}); err != nil {
		t.Fatal(err)
	}
	if tv := b.s.Tervalidasi(); len(tv) != 2 {
		t.Errorf("Tervalidasi len = %d, want 2", len(tv))
	}
	if hp := b.s.HasilPeriode(unitA, b.now.Add(-time.Hour), b.now.Add(time.Hour)); len(hp) != 1 || hp[0].VID != rowPoCT.K.ID {
		t.Errorf("HasilPeriode unitA = %+v, want hanya %s", hp, rowPoCT.K.ID)
	}
	if hp := b.s.HasilPeriode(unitA, b.now.Add(time.Hour), b.now.Add(2*time.Hour)); len(hp) != 0 {
		t.Errorf("HasilPeriode di luar rentang = %+v, want kosong", hp)
	}

	// lab.NomorDokumen: Kode vs fallback ID dan batas tahun WIB (31 Des 2026 20:00 UTC = 1 Jan 2027 WIB).
	rowWIB := loket.Baris{K: loket.Kunjungan{ID: "V-WIB", Daftar: time.Date(2026, 12, 31, 20, 0, 0, 0, time.UTC)}}
	if got := lab.NomorDokumen(loket.Unit{ID: "pkm-x", Kode: "1060295"}, rowWIB); got != "LAB/1060295/V-WIB/2027" {
		t.Errorf("lab.NomorDokumen dengan Kode & WIB = %q", got)
	}
	if got := lab.NomorDokumen(loket.Unit{ID: "pkm-x"}, rowWIB); got != "LAB/pkm-x/V-WIB/2027" {
		t.Errorf("lab.NomorDokumen fallback ID = %q", got)
	}
	if msg := (lab.ErrNilai{Nama: "GDS"}).Error(); !strings.Contains(msg, "GDS") {
		t.Errorf("lab.ErrNilai.Error() = %q", msg)
	}
}

func TestTerimaHasilRujukan(t *testing.T) {
	b := siapkanBengkel(t)
	ctx := context.Background()
	pelA := audit.Pelaku{UserID: "labA", Peran: lab.PeranLab, FacilityID: unitA}

	if err := b.s.TerimaHasilRujukan(ctx, "V-TIDAK-ADA", "LK-001", map[string]string{"GDS": "100"}, "PJ"); !errors.Is(err, lab.ErrRujukanTidakSesuai) {
		t.Errorf("rujukan kunjungan tak ada = %v, want ErrRujukanTidakSesuai", err)
	}

	row := b.buatOrder(t, unitA, "P-0008", "GDS", "HB")
	// Nilai tidak cocok dengan order pada kunjungan tanpa draf -> lab.ErrRujukanTidakSesuai.
	if err := b.s.TerimaHasilRujukan(ctx, row.K.ID, "LK-001", map[string]string{"KOL": "180"}, "PJ Labkesda"); !errors.Is(err, lab.ErrRujukanTidakSesuai) {
		t.Errorf("rujukan tanpa kode cocok = %v, want ErrRujukanTidakSesuai", err)
	}
	// Nilai tidak sah -> lab.ErrNilai.
	if err := b.s.TerimaHasilRujukan(ctx, row.K.ID, "LK-001", map[string]string{"GDS": "bukan-angka"}, "PJ Labkesda"); !errors.As(err, new(lab.ErrNilai)) {
		t.Errorf("rujukan nilai tak sah = %v, want ErrNilai", err)
	}
	// Error lab.Penyimpan.Simpan diteruskan.
	errDB := errors.New("db rujukan mati")
	st := &stubPenyimpanLab{errSimpan: errDB}
	if err := b.s.PakaiPenyimpan(ctx, st); err != nil {
		t.Fatal(err)
	}
	if err := b.s.TerimaHasilRujukan(ctx, row.K.ID, "LK-001", map[string]string{"GDS": "100"}, "PJ Labkesda"); !errors.Is(err, errDB) {
		t.Errorf("rujukan error penyimpan = %v, want %v", err, errDB)
	}
	st.errSimpan = nil

	// Rujukan sah -> Valid=true, idempoten untuk kode sama, lab.ErrTervalidasi untuk kode beda.
	if err := b.s.TerimaHasilRujukan(ctx, row.K.ID, "LK-001", map[string]string{"GDS": "100", "HB": "13,5"}, "PJ Labkesda"); err != nil {
		t.Fatalf("TerimaHasilRujukan sah: %v", err)
	}
	h, ok := b.s.Hasil(row.K.ID)
	if !ok || !h.Valid || h.DiisiOleh != "Labkesda Kabupaten Kapuas" || h.ValidOleh != "PJ Labkesda" || len(h.Item) != 2 {
		t.Errorf("hasil rujukan = %+v ok=%v", h, ok)
	}
	if err := b.s.TerimaHasilRujukan(ctx, row.K.ID, "LK-001", map[string]string{"GDS": "200"}, "PJ Lain"); err != nil {
		t.Errorf("rujukan ulang kode sama seharusnya idempoten: %v", err)
	}
	if err := b.s.TerimaHasilRujukan(ctx, row.K.ID, "LK-002", map[string]string{"GDS": "200"}, "PJ Lain"); !errors.Is(err, lab.ErrTervalidasi) {
		t.Errorf("rujukan kode beda sesudah valid = %v, want ErrTervalidasi", err)
	}

	// lab.Hasil yang sudah divalidasi Puskesmas tidak ditimpa.
	rowPkm := b.buatOrder(t, unitA, "P-0008", "GDS")
	if _, err := b.s.Isi(ctx, rowPkm, unitA, map[string]string{"GDS": "90"}, "", "ATLM", pelA); err != nil {
		t.Fatal(err)
	}
	if _, err := b.s.Validasi(ctx, rowPkm, "ATLM", pelA); err != nil {
		t.Fatal(err)
	}
	if err := b.s.TerimaHasilRujukan(ctx, rowPkm.K.ID, "LK-003", map[string]string{"GDS": "200"}, "PJ Labkesda"); !errors.Is(err, lab.ErrTervalidasi) {
		t.Errorf("rujukan pada hasil valid Puskesmas = %v, want ErrTervalidasi", err)
	}

	// Regresi #1: galat validasi maupun penyimpan tidak merusak draf dan slice Hasil() terisolasi.
	t.Run("rujukan_galat_tidak_merusak_draf", func(t *testing.T) {
		rowDraf := b.buatOrder(t, unitA, "P-0008", "GDS", "HB")
		sebelum, err := b.s.Isi(ctx, rowDraf, unitA, map[string]string{"GDS": "90", "HB": "12,0"}, "", "ATLM", pelA)
		if err != nil {
			t.Fatal(err)
		}
		gdsAwal, _ := sebelum.Nilai("GDS")
		hbAwal, _ := sebelum.Nilai("HB")
		order := b.s.Order(rowDraf.K.ID)
		if len(order) < 2 {
			t.Fatalf("order kurang dari 2: %+v", order)
		}
		pertama, kedua := order[0].Kode, order[1].Kode
		nilaiPertama := "150"
		if pertama == "HB" {
			nilaiPertama = "15,0"
		}
		err = b.s.TerimaHasilRujukan(ctx, rowDraf.K.ID, "LK-ERR1", map[string]string{pertama: nilaiPertama, kedua: "abc"}, "PJ Labkesda")
		if !errors.As(err, new(lab.ErrNilai)) {
			t.Fatalf("diharapkan ErrNilai, dapat %v", err)
		}
		after, ok := b.s.Hasil(rowDraf.K.ID)
		if !ok || after.Valid || after.Catatan != sebelum.Catatan {
			t.Fatalf("draf setelah ErrNilai = %+v ok=%v, want tetap !Valid dan catatan %q", after, ok, sebelum.Catatan)
		}
		if itGDS, _ := after.Nilai("GDS"); itGDS.Nilai != gdsAwal.Nilai {
			t.Errorf("nilai GDS berubah setelah ErrNilai = %q, want %q", itGDS.Nilai, gdsAwal.Nilai)
		}
		if itHB, _ := after.Nilai("HB"); itHB.Nilai != hbAwal.Nilai {
			t.Errorf("nilai HB berubah setelah ErrNilai = %q, want %q", itHB.Nilai, hbAwal.Nilai)
		}

		// Galat Penyimpan.Simpan tidak memodifikasi draf di memori.
		st.errSimpan = errDB
		err = b.s.TerimaHasilRujukan(ctx, rowDraf.K.ID, "LK-ERR2", map[string]string{"GDS": "150", "HB": "14,0"}, "PJ Labkesda")
		st.errSimpan = nil
		if !errors.Is(err, errDB) {
			t.Fatalf("diharapkan %v, dapat %v", errDB, err)
		}
		after, ok = b.s.Hasil(rowDraf.K.ID)
		if !ok || after.Valid || after.Catatan != sebelum.Catatan {
			t.Fatalf("draf setelah galat simpan = %+v ok=%v, want tetap !Valid dan catatan %q", after, ok, sebelum.Catatan)
		}
		if itGDS, _ := after.Nilai("GDS"); itGDS.Nilai != gdsAwal.Nilai {
			t.Errorf("nilai GDS berubah setelah galat simpan = %q, want %q", itGDS.Nilai, gdsAwal.Nilai)
		}
		if itHB, _ := after.Nilai("HB"); itHB.Nilai != hbAwal.Nilai {
			t.Errorf("nilai HB berubah setelah galat simpan = %q, want %q", itHB.Nilai, hbAwal.Nilai)
		}

		// Mutasi slice Item pada salinan yang dikembalikan Hasil() tidak mengubah state Store.
		salinan, _ := b.s.Hasil(rowDraf.K.ID)
		kodeAwal := salinan.Item[0].Kode
		nilaiAwal := salinan.Item[0].Nilai
		salinan.Item[0].Nilai = "DIRUSAK"
		segar, _ := b.s.Hasil(rowDraf.K.ID)
		if it, _ := segar.Nilai(kodeAwal); it.Nilai != nilaiAwal {
			t.Errorf("mutasi slice eksternal merusak state Store: %s = %q, want %q", kodeAwal, it.Nilai, nilaiAwal)
		}
	})

	// Regresi #2: draf Puskesmas tidak terkunci Valid=true bila Labkesda mengirim 0 item cocok.
	t.Run("rujukan_tanpa_item_cocok_tidak_mengunci_draf", func(t *testing.T) {
		rowDraf := b.buatOrder(t, unitA, "P-0008", "HB", "GDS")
		sebelum, err := b.s.Isi(ctx, rowDraf, unitA, map[string]string{"HB": "12,0"}, "", "ATLM", pelA)
		if err != nil {
			t.Fatal(err)
		}
		hbAwal, _ := sebelum.Nilai("HB")
		err = b.s.TerimaHasilRujukan(ctx, rowDraf.K.ID, "LK-KOSONG", map[string]string{"KOL": "180"}, "PJ Labkesda")
		if !errors.Is(err, lab.ErrRujukanTidakSesuai) {
			t.Fatalf("rujukan 0 item cocok = %v, want ErrRujukanTidakSesuai", err)
		}
		after, ok := b.s.Hasil(rowDraf.K.ID)
		if !ok || after.Valid || after.Catatan != sebelum.Catatan {
			t.Fatalf("draf setelah rujukan 0 item cocok = %+v ok=%v, want tetap !Valid dan catatan %q", after, ok, sebelum.Catatan)
		}
		if itHB, _ := after.Nilai("HB"); itHB.Nilai != hbAwal.Nilai {
			t.Errorf("nilai HB berubah = %q, want %q", itHB.Nilai, hbAwal.Nilai)
		}
	})

	// Regresi #3: audit SIGN hasil lab rujukan menyertakan FacilityID Puskesmas pengirim.
	t.Run("rujukan_jejak_menyertakan_facility_id", func(t *testing.T) {
		if !strings.Contains(b.semuaJejak(unitA), "SIGN hasil lab rujukan") {
			t.Fatalf("jejak unit %s tidak memuat SIGN hasil lab rujukan", unitA)
		}
	})
}

func TestKonkurensiLab(t *testing.T) {
	b := siapkanBengkel(t)
	sA := sesiLab("labA", unitA)
	b.h.PIN = &stubPIN{valid: "246810"}

	rowUtama := b.buatOrder(t, unitA, "P-0008", "GDS")
	// 8 goroutine paralel validasi kunjungan yang sama: tepat 1 303, 7 422.
	const n = 8
	codes := make([]int, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			w := b.postForm(t, "/rme/lab/"+rowUtama.K.ID+"/simpan", url.Values{
				"aksi": {"validasi"}, "n_GDS": {"102"}, "pin": {"246810"},
			}, &sA)
			codes[idx] = w.Code
		}(i)
	}
	wg.Wait()

	ok, tolak := 0, 0
	for _, c := range codes {
		switch c {
		case http.StatusSeeOther:
			ok++
		case http.StatusUnprocessableEntity:
			tolak++
		default:
			t.Errorf("kode status tak terduga pada validasi paralel: %d", c)
		}
	}
	if ok != 1 || tolak != n-1 {
		t.Fatalf("hasil validasi paralel = 303:%d 422:%d, want 1 dan %d", ok, tolak, n-1)
	}

	// Baca/tulis paralel pada kunjungan berbeda untuk uji -race.
	lain := make([]loket.Baris, 4)
	for i := range lain {
		lain[i] = b.buatOrder(t, unitA, "P-0008", "GDS")
	}
	sejak, sampai := b.now.Add(-time.Hour), b.now.Add(time.Hour)
	var wg2 sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg2.Add(3)
		go func(idx int) {
			defer wg2.Done()
			if w := b.get(t, "/rme/lab", sA); w.Code != http.StatusOK {
				t.Errorf("worklist paralel %d = %d", idx, w.Code)
			}
			if w := b.get(t, "/rme/lab/"+rowUtama.K.ID, sA); w.Code != http.StatusOK {
				t.Errorf("hasil paralel %d = %d", idx, w.Code)
			}
		}(i)
		go func() {
			defer wg2.Done()
			_ = b.s.HasilPeriode(unitA, sejak, sampai)
			_ = b.s.Tervalidasi()
			_ = b.s.JumlahEntri()
		}()
		go func(idx int) {
			defer wg2.Done()
			w := b.postForm(t, "/rme/lab/"+lain[idx].K.ID+"/simpan", url.Values{
				"aksi": {"simpan"}, "n_GDS": {fmt.Sprintf("%d", 90+idx)},
			}, &sA)
			if w.Code != http.StatusSeeOther {
				t.Errorf("simpan paralel %d = %d", idx, w.Code)
			}
		}(i)
	}
	wg2.Wait()

	// Pembacaan Hasil() paralel dengan TerimaHasilRujukan() pada kunjungan berdraf.
	ctx := context.Background()
	pelA := audit.Pelaku{UserID: "labA", Peran: lab.PeranLab, FacilityID: unitA}
	rujukan := make([]loket.Baris, 4)
	for i := range rujukan {
		rujukan[i] = b.buatOrder(t, unitA, "P-0008", "GDS", "HB")
		if _, err := b.s.Isi(ctx, rujukan[i], unitA, map[string]string{"GDS": "90", "HB": "12,0"}, "", "ATLM", pelA); err != nil {
			t.Fatal(err)
		}
	}
	var wg3 sync.WaitGroup
	for i := range rujukan {
		wg3.Add(2)
		go func(idx int) {
			defer wg3.Done()
			for j := 0; j < 20; j++ {
				if h, ok := b.s.Hasil(rujukan[idx].K.ID); ok {
					for _, it := range h.Item {
						_ = it.Kode + it.Nilai + it.Tanda
					}
				}
			}
		}(i)
		go func(idx int) {
			defer wg3.Done()
			err := b.s.TerimaHasilRujukan(ctx, rujukan[idx].K.ID, fmt.Sprintf("LK-RACE-%d", idx), map[string]string{"GDS": "125", "HB": "13,8"}, "PJ Labkesda")
			if err != nil {
				t.Errorf("TerimaHasilRujukan paralel %d: %v", idx, err)
			}
		}(i)
	}
	wg3.Wait()
}
