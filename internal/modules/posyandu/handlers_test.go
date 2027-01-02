package posyandu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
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
	desaA1 = "Pulau Kaladan"
	kodeA1 = "62.03.09.2005"
	titA1  = "upk-6203092005-03"
	posA1  = "pos-6203092005-01" // Posyandu Anggrek

	desaA2 = "Mantangai Hilir"
	kodeA2 = "62.03.09.2006"
	titA2  = "upk-6203092006-01"
	posA2  = "pos-6203092006-01" // Posyandu Melati

	unitB  = "pkm-lamunti"
	desaB1 = "Manusup"
	posB1  = "pos-6203092001-01"
)

type bengkel struct {
	h   *Handler
	mux *http.ServeMux
	lk  *loket.Store
	rj  *rajal.Store
	s   *Store
	now *time.Time
}

func siapkan(t *testing.T) bengkel {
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

	m, err := MuatMaster(rmekapuas.Assets, cat)
	if err != nil {
		t.Fatalf("MuatMaster: %v", err)
	}
	s := NewStore(m, func() time.Time { return now })
	s.Audit = lk.Catat
	s.Pantau = SumberPantau(lk, rj)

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

	h := New(cfg, rend, lk, s)
	h.Aset = rmekapuas.Assets
	mux := http.NewServeMux()
	h.Routes(mux)
	return bengkel{h: h, mux: mux, lk: lk, rj: rj, s: s, now: &now}
}

func sesiKader(id, unit, pos string) auth.Session {
	p := auth.Penugasan{Peran: "kader_posyandu", FacilityID: unit, Posyandu: pos}
	return auth.Session{UserID: id, Username: id, Nama: "Kader " + id, Penugasan: []auth.Penugasan{p}, Aktif: p}
}

func sesiPeran(id, peran, unit string) auth.Session {
	p := auth.Penugasan{Peran: peran, FacilityID: unit}
	return auth.Session{UserID: id, Username: id, Nama: "Petugas " + id, Penugasan: []auth.Penugasan{p}, Aktif: p}
}

func (b bengkel) do(t *testing.T, method, path string, body io.Reader, ct string, s auth.Session) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, body)
	if ct != "" {
		r.Header.Set("Content-Type", ct)
	}
	r = r.WithContext(auth.WithSession(r.Context(), s))
	w := httptest.NewRecorder()
	b.mux.ServeHTTP(w, r)
	return w
}

func (b bengkel) get(t *testing.T, path string, s auth.Session) *httptest.ResponseRecorder {
	t.Helper()
	return b.do(t, http.MethodGet, path, nil, "", s)
}

func (b bengkel) postForm(t *testing.T, path string, form url.Values, s auth.Session) *httptest.ResponseRecorder {
	t.Helper()
	return b.do(t, http.MethodPost, path, strings.NewReader(form.Encode()), "application/x-www-form-urlencoded", s)
}

func (b bengkel) tambahSasaran(t *testing.T, nama, jk, desa, nik, tglLahir string) loket.Pasien {
	t.Helper()
	var tgl time.Time
	if tglLahir != "" {
		var err error
		tgl, err = time.Parse("2006-01-02", tglLahir)
		if err != nil {
			t.Fatalf("time.Parse(%s): %v", tglLahir, err)
		}
	}
	pel := audit.Pelaku{UserID: "uji-sasaran", Peran: "kader_posyandu", FacilityID: unitA}
	p, err := b.lk.TambahPasien(loket.Pasien{
		Nama: nama, JK: jk, NIK: nik, TglLahir: tgl, TempatLahir: "Mantangai",
		Alamat: "RT 01", Desa: desa, NamaIbu: "Ibu " + nama,
	}, pel)
	if err != nil {
		t.Fatalf("TambahPasien(%s): %v", nama, err)
	}
	return p
}

func (b bengkel) semuaJejak(unit string) string {
	var out []string
	for _, a := range b.lk.Jejak(unit, 500) {
		out = append(out, a.Aksi+" | "+a.Target)
	}
	return strings.Join(out, "\n")
}

// stubPenyimpan mengimplementasikan Penyimpan, PenyimpanKunjungan, dan PenyimpanRekap untuk uji unit jalur muat/simpan/error.
type stubPenyimpan struct {
	mu             sync.Mutex
	catatan        []Catatan
	kunjungan      []KunjunganRumah
	rekap          []RekapMingguan
	errMuatCat     error
	errMuatKR      error
	errMuatRM      error
	errSimpanCat   error
	errSimpanKR    error
	errSimpanRM    error
	duplikatSimpan bool
}

func (st *stubPenyimpan) Simpan(_ context.Context, c Catatan) (bool, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.errSimpanCat != nil {
		return false, st.errSimpanCat
	}
	if st.duplikatSimpan {
		return false, nil
	}
	for _, x := range st.catatan {
		if x.MutasiID == c.MutasiID {
			return false, nil
		}
	}
	st.catatan = append(st.catatan, c)
	return true, nil
}

func (st *stubPenyimpan) MuatSejak(context.Context, time.Time) ([]Catatan, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.errMuatCat != nil {
		return nil, st.errMuatCat
	}
	return append([]Catatan(nil), st.catatan...), nil
}

func (st *stubPenyimpan) SimpanKunjungan(_ context.Context, k KunjunganRumah) (bool, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.errSimpanKR != nil {
		return false, st.errSimpanKR
	}
	if st.duplikatSimpan {
		return false, nil
	}
	for _, x := range st.kunjungan {
		if x.MutasiID == k.MutasiID {
			return false, nil
		}
	}
	st.kunjungan = append(st.kunjungan, k)
	return true, nil
}

func (st *stubPenyimpan) MuatKunjunganSejak(context.Context, time.Time) ([]KunjunganRumah, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.errMuatKR != nil {
		return nil, st.errMuatKR
	}
	return append([]KunjunganRumah(nil), st.kunjungan...), nil
}

func (st *stubPenyimpan) SimpanRekap(_ context.Context, r RekapMingguan) (bool, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.errSimpanRM != nil {
		return false, st.errSimpanRM
	}
	if st.duplikatSimpan {
		return false, nil
	}
	for _, x := range st.rekap {
		if x.MutasiID == r.MutasiID {
			return false, nil
		}
	}
	st.rekap = append(st.rekap, r)
	return true, nil
}

func (st *stubPenyimpan) MuatRekapSejak(context.Context, time.Time) ([]RekapMingguan, error) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if st.errMuatRM != nil {
		return nil, st.errMuatRM
	}
	return append([]RekapMingguan(nil), st.rekap...), nil
}

func uuidUji(n int) string {
	return fmt.Sprintf("10000000-0000-4000-8000-%012d", n)
}

func mutasiHex(n int) string {
	return fmt.Sprintf("%032x", n)
}

func TestHelperDanStorePosyandu(t *testing.T) {
	b := siapkan(t)

	// bulan & labelBulan & awalHari (batas WIB: 15 Des 2026 20:00 UTC = 16 Des 2026 03:00 WIB)
	wibLate := time.Date(2026, 12, 15, 20, 0, 0, 0, time.UTC)
	if got := awalHari(wibLate); got.Format("2006-01-02 15:04") != "2026-12-16 00:00" {
		t.Errorf("awalHari WIB = %v", got)
	}
	awal, akhir, pil := bulan("", wibLate)
	if awal.Format("2006-01") != "2026-12" || akhir.Format("2006-01") != "2027-01" || len(pil) != 12 {
		t.Fatalf("bulan default = %s..%s len=%d", awal, akhir, len(pil))
	}
	if a, _, _ := bulan("2026-03", wibLate); a.Format("2006-01") != "2026-03" {
		t.Errorf("bulan valid = %s, want 2026-03", a.Format("2006-01"))
	}
	for _, bad := range []string{"invalid", "2025-12", "2027-01"} {
		if a, _, _ := bulan(bad, wibLate); a.Format("2006-01") != "2026-12" {
			t.Errorf("bulan(%q) = %s, want fallback 2026-12", bad, a.Format("2006-01"))
		}
	}
	if got := labelBulan(time.Date(2026, 1, 1, 0, 0, 0, 0, loket.WIB)); got != "Januari 2026" {
		t.Errorf("labelBulan = %q", got)
	}

	uA := b.lk.UnitByID(unitA)
	if len(b.h.desaUnit(uA)) == 0 {
		t.Fatal("desaUnit unitA kosong")
	}
	for _, d := range b.h.desaUnit(uA) {
		if d.Puskesmas != uA.Nama {
			t.Errorf("desaUnit bocor: %+v", d)
		}
	}
	if !b.h.diWilayah(uA, loket.Pasien{Desa: desaA1}) || b.h.diWilayah(uA, loket.Pasien{Desa: desaB1}) {
		t.Error("diWilayah salah membedakan desa unit")
	}

	// Master helpers
	m := b.s.M
	if m.NamaKelompok(Balita) != "Balita" || m.NamaKelompok("TIDAK_ADA") != "TIDAK_ADA" {
		t.Errorf("NamaKelompok tidak sesuai")
	}
	if m.TeksHasilKR("DITEMUI") == "DITEMUI" || m.TeksHasilKR("UNKNOWN") != "UNKNOWN" {
		t.Errorf("TeksHasilKR tidak sesuai")
	}
	if m.TeksTindakan(TindakRujukKR) == TindakRujukKR || m.TeksTindakan("UNKNOWN") != "UNKNOWN" {
		t.Errorf("TeksTindakan tidak sesuai")
	}
	if _, ok := m.KelompokByKode("UNKNOWN"); ok {
		t.Error("KelompokByKode seharusnya false untuk kode tak dikenal")
	}

	// tekananDarah kelompok REMAJA (umur 7-17 tahun -> cabang NilaiAmbangSekolah)
	tdNorm := m.Nilai(Remaja, "L", 180, map[string]string{"bb": "50", "tb": "165", "td_sis": "110", "td_dia": "70"})
	tdTinggi := m.Nilai(Remaja, "L", 180, map[string]string{"bb": "50", "tb": "165", "td_sis": "150", "td_dia": "95"})
	cariTD := func(ts []Temuan) (Temuan, bool) {
		for _, x := range ts {
			if x.Pemeriksaan == "Tekanan darah" {
				return x, true
			}
		}
		return Temuan{}, false
	}
	if x, ok := cariTD(tdNorm); !ok || x.Rujuk {
		t.Errorf("TD remaja normal = %+v (ok=%v)", x, ok)
	}
	if x, ok := cariTD(tdTinggi); !ok || !x.Rujuk {
		t.Errorf("TD remaja tinggi = %+v (ok=%v)", x, ok)
	}

	// Store: PakaiPenyimpan memuat catatan, kunjungan rumah, rekap mingguan terurut waktu + jalur error.
	ctx := context.Background()
	errDummy := errors.New("db gagal uji")
	for _, c := range []struct {
		nama string
		st   *stubPenyimpan
	}{
		{"muat catatan gagal", &stubPenyimpan{errMuatCat: errDummy}},
		{"muat kunjungan gagal", &stubPenyimpan{errMuatKR: errDummy}},
		{"muat rekap gagal", &stubPenyimpan{errMuatRM: errDummy}},
	} {
		sErr := NewStore(m, func() time.Time { return *b.now })
		if err := sErr.PakaiPenyimpan(ctx, c.st); !errors.Is(err, errDummy) {
			t.Errorf("%s: got %v, want %v", c.nama, err, errDummy)
		}
	}

	t1 := b.now.Add(-48 * time.Hour)
	t2 := b.now.Add(-24 * time.Hour)
	minggu := AwalMingguRekap(*b.now)
	st := &stubPenyimpan{
		catatan: []Catatan{
			{ID: "PSY-" + mutasiHex(2), MutasiID: mutasiHex(2), Unit: unitA, Posyandu: posA1, PasienID: "P-S1", Kelompok: Balita, Waktu: t2, Isian: map[string]string{"bb": "9,0"}},
			{ID: "PSY-" + mutasiHex(1), MutasiID: mutasiHex(1), Unit: unitA, Posyandu: posA1, PasienID: "P-S1", Kelompok: Balita, Waktu: t1, Isian: map[string]string{"bb": "9,0"}},
		},
		kunjungan: []KunjunganRumah{
			{ID: "PKR-" + mutasiHex(3), MutasiID: mutasiHex(3), Unit: unitA, Posyandu: posA1, PasienID: "P-S1", Kode: TindakAjakKR, Hasil: "TIDAK_DITEMUI", Waktu: t2},
		},
		rekap: []RekapMingguan{
			{ID: "PRM-" + mutasiHex(5), MutasiID: mutasiHex(5), Unit: unitA, Posyandu: posA1, Minggu: minggu, TidakAkses: 4, Waktu: t2},
			{ID: "PRM-" + mutasiHex(4), MutasiID: mutasiHex(4), Unit: unitA, Posyandu: posA1, Minggu: minggu, TidakAkses: 1, Waktu: t1},
		},
	}
	sLoad := NewStore(m, func() time.Time { return *b.now })
	if err := sLoad.PakaiPenyimpan(ctx, st); err != nil {
		t.Fatalf("PakaiPenyimpan valid: %v", err)
	}
	if _, ok := sLoad.ByID("TIDAK-ADA"); ok {
		t.Error("ByID tidak ada seharusnya false")
	}
	if got, ok := sLoad.ByID("PSY-" + mutasiHex(1)); !ok || got.ID != "PSY-"+mutasiHex(1) || got.Rujuk() {
		t.Errorf("ByID valid = %+v ok=%v", got, ok)
	}
	if got := sLoad.Antara(unitA, posA1, t1.Add(-time.Hour), t2.Add(time.Hour)); len(got) != 2 || !got[0].Waktu.Before(got[1].Waktu) {
		t.Errorf("Antara tidak urut waktu: %+v", got)
	}
	if got := sLoad.CatatanUnit(unitA, t1.Add(-time.Hour), t2.Add(time.Hour)); len(got) != 2 {
		t.Errorf("CatatanUnit len = %d, want 2", len(got))
	}
	if got := sLoad.CatatanUnit(unitB, t1.Add(-time.Hour), t2.Add(time.Hour)); len(got) != 0 {
		t.Errorf("CatatanUnit unit lain len = %d, want 0", len(got))
	}
	if rm, ok := sLoad.RekapTerakhir(unitA, posA1, minggu); !ok || rm.TidakAkses != 4 {
		t.Errorf("RekapTerakhir setelah muat = %+v ok=%v", rm, ok)
	}

	// selisih: tetap, turun, tanpa bb
	cTetap, _, err := sLoad.Simpan(ctx, Catatan{MutasiID: mutasiHex(6), Unit: unitA, Posyandu: posA1, PasienID: "P-S1", Kelompok: Balita, Isian: map[string]string{"bb": "9,0"}}, "L", 12, oleh)
	if err != nil || !strings.HasPrefix(cTetap.Selisih, "Tetap dibanding") {
		t.Errorf("selisih tetap = %q err=%v", cTetap.Selisih, err)
	}
	*b.now = b.now.Add(time.Hour)
	cTurun, _, err := sLoad.Simpan(ctx, Catatan{MutasiID: mutasiHex(7), Unit: unitA, Posyandu: posA1, PasienID: "P-S1", Kelompok: Balita, Isian: map[string]string{"bb": "8,5"}}, "L", 12, oleh)
	if err != nil || !strings.HasPrefix(cTurun.Selisih, "Turun 0,5 kg dibanding") {
		t.Errorf("selisih turun = %q err=%v", cTurun.Selisih, err)
	}
	cTanpaBB, _, err := sLoad.Simpan(ctx, Catatan{MutasiID: mutasiHex(8), Unit: unitA, Posyandu: posA1, PasienID: "P-S1", Kelompok: Balita, Isian: map[string]string{}}, "L", 12, oleh)
	if err != nil || cTanpaBB.Selisih != "" {
		t.Errorf("selisih tanpa bb = %q err=%v", cTanpaBB.Selisih, err)
	}

	// Simpan error & duplikat dari penyimpan
	st.errSimpanCat = errDummy
	if _, _, err := sLoad.Simpan(ctx, Catatan{MutasiID: mutasiHex(9), Unit: unitA, Posyandu: posA1, PasienID: "P-S1", Kelompok: Balita, Isian: map[string]string{"bb": "8,5"}}, "L", 12, oleh); !errors.Is(err, errDummy) {
		t.Errorf("Simpan error = %v, want %v", err, errDummy)
	}
	st.errSimpanCat, st.duplikatSimpan = nil, true
	if _, baru, err := sLoad.Simpan(ctx, Catatan{MutasiID: mutasiHex(9), Unit: unitA, Posyandu: posA1, PasienID: "P-S1", Kelompok: Balita, Isian: map[string]string{"bb": "8,5"}}, "L", 12, oleh); err != nil || baru {
		t.Errorf("Simpan duplikat dari penyimpan = baru:%v err:%v", baru, err)
	}
	if _, _, err := sLoad.Simpan(ctx, Catatan{MutasiID: mutasiHex(10), Unit: unitA, Posyandu: posA1, PasienID: "P-S1", Kelompok: "TIDAK_ADA"}, "L", 12, oleh); !errors.Is(err, ErrTidakCocok) {
		t.Errorf("Simpan kelompok tak dikenal = %v, want ErrTidakCocok", err)
	}
}

func TestBerandaStatusPenugasanDanPencarian(t *testing.T) {
	b := siapkan(t)

	for _, c := range []struct {
		nama string
		s    auth.Session
		want string
	}{
		{"tanpa posyandu", sesiKader("k0", unitA, ""), "belum ditugaskan ke Posyandu"},
		{"posyandu unit lain", sesiKader("k1", unitB, posA1), "bukan wilayah kerja"},
		{"posyandu tak ada", sesiKader("k2", unitA, "pos-tidak-ada"), "bukan wilayah kerja"},
	} {
		w := b.get(t, "/rme/posyandu", c.s)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), c.want) {
			t.Errorf("%s: status=%d, harus memuat %q", c.nama, w.Code, c.want)
		}
	}

	sA1 := sesiKader("kA1", unitA, posA1)
	pDesa1 := b.tambahSasaran(t, "Balita Pulau Kaladan", "L", desaA1, "9999000000001001", "2025-10-01")
	pDesa2 := b.tambahSasaran(t, "Balita Mantangai Hilir", "P", desaA2, "9999000000001002", "2025-10-01")
	pUnitB := b.tambahSasaran(t, "Balita Manusup", "L", desaB1, "9999000000001003", "2025-10-01")

	// Catat hari ini di posA1, posA2, unitB, dan kemarin di posA1.
	ctx := context.Background()
	pel := sA1.Pelaku(unitA)
	if _, _, err := b.s.Simpan(ctx, Catatan{MutasiID: mutasiHex(1), Unit: unitA, Posyandu: posA1, PasienID: pDesa1.ID, Kelompok: Balita, Isian: map[string]string{"bb": "10"}}, "L", 14, pel); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.s.Simpan(ctx, Catatan{MutasiID: mutasiHex(2), Unit: unitA, Posyandu: posA2, PasienID: pDesa2.ID, Kelompok: Balita, Isian: map[string]string{"bb": "10"}}, "P", 14, pel); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.s.Simpan(ctx, Catatan{MutasiID: mutasiHex(3), Unit: unitB, Posyandu: posB1, PasienID: pUnitB.ID, Kelompok: Balita, Isian: map[string]string{"bb": "10"}}, "L", 14, pel); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.s.Simpan(ctx, Catatan{MutasiID: mutasiHex(4), Unit: unitA, Posyandu: posA1, PasienID: pDesa2.ID, Kelompok: Balita, Waktu: b.now.Add(-24 * time.Hour), Isian: map[string]string{"bb": "10"}}, "P", 14, pel); err != nil {
		t.Fatal(err)
	}

	w := b.get(t, "/rme/posyandu?kelompok=BALITA&ok=baru&galat=PesanUji", sA1)
	body := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(body, "Sasaran baru tersimpan") || !strings.Contains(body, "PesanUji") {
		t.Errorf("beranda ok/galat = %d", w.Code)
	}
	if !strings.Contains(body, "Balita Pulau Kaladan") || strings.Contains(body, "Balita Mantangai Hilir") || strings.Contains(body, "Balita Manusup") {
		t.Error("daftar hari ini posA1 tidak terisolasi dengan benar")
	}

	panjang := strings.Repeat("x", 200)
	if w := b.get(t, "/rme/posyandu?galat="+panjang, sA1); strings.Contains(w.Body.String(), panjang) {
		t.Error("query galat >= 200 karakter seharusnya diabaikan")
	}

	// Cari by NIK: warga unit sama terlihat, warga unit lain disembunyikan.
	if w := b.get(t, "/rme/posyandu?q="+pDesa1.NIK, sA1); !strings.Contains(w.Body.String(), pDesa1.Nama) {
		t.Error("cari NIK desa sendiri gagal")
	}
	if w := b.get(t, "/rme/posyandu?q="+pDesa2.NIK, sA1); !strings.Contains(w.Body.String(), pDesa2.Nama) {
		t.Error("cari NIK desa lain dalam unit sama gagal")
	}
	if w := b.get(t, "/rme/posyandu?q="+pUnitB.NIK, sA1); strings.Contains(w.Body.String(), pUnitB.Nama) {
		t.Error("cari NIK warga unit lain tidak boleh muncul")
	}

	// Cari by nama + tgl lahir memakai desa Posyandu penugasan otomatis.
	if w := b.get(t, "/rme/posyandu?nama="+url.QueryEscape(pDesa1.Nama)+"&tgl=2025-10-01", sA1); !strings.Contains(w.Body.String(), pDesa1.ID) {
		t.Error("cari nama desa sendiri gagal")
	}
	if w := b.get(t, "/rme/posyandu?nama="+url.QueryEscape(pDesa2.Nama)+"&tgl=2025-10-01", sA1); strings.Contains(w.Body.String(), pDesa2.ID) {
		t.Error("cari nama seharusnya memakai desa Posyandu penugasan")
	}
}

var reMutasiHidden = regexp.MustCompile(`name="client_mutation_id" value="([0-9a-f]{32})"`)

func TestCatatFormSimpanHasilDanIsolasi(t *testing.T) {
	b := siapkan(t)
	sTanpa := sesiKader("k0", unitA, "")
	sA1 := sesiKader("kA1", unitA, posA1)
	sA2 := sesiKader("kA2", unitA, posA2)
	sB1 := sesiKader("kB1", unitB, posB1)

	pKecil := b.tambahSasaran(t, "Bayi Telentang", "L", desaA1, "9999000000001101", "2026-06-01") // < 24 bln
	pBesar := b.tambahSasaran(t, "Balita Berdiri", "P", desaA1, "9999000000001102", "2024-06-01") // >= 24 bln
	pTanpaTgl := b.tambahSasaran(t, "Tanpa Tgl Lahir", "L", desaA1, "9999000000001103", "")
	pUnitB := b.tambahSasaran(t, "Warga Unit B", "L", desaB1, "9999000000001104", "2025-06-01")

	// Penolakan GET form catat
	if w := b.get(t, "/rme/posyandu/catat/BALITA/"+pKecil.ID, sTanpa); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/posyandu" {
		t.Errorf("tanpa posyandu = %d %q", w.Code, w.Header().Get("Location"))
	}
	for _, c := range []struct {
		nama, path, want string
	}{
		{"kelompok salah", "/rme/posyandu/catat/SALAH/" + pKecil.ID, "tidak+ditemukan"},
		{"pasien tak ada", "/rme/posyandu/catat/BALITA/P-TIDAK-ADA", "tidak+ditemukan"},
		{"pasien unit lain", "/rme/posyandu/catat/BALITA/" + pUnitB.ID, "tidak+ditemukan"},
		{"tanpa tgl lahir", "/rme/posyandu/catat/BALITA/" + pTanpaTgl.ID, "Tanggal+lahir"},
		{"kelompok tak cocok umur", "/rme/posyandu/catat/LANSIA/" + pKecil.ID, "tidak+termasuk+kelompok"},
	} {
		w := b.get(t, c.path, sA1)
		if w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), c.want) {
			t.Errorf("%s: got %d %q, want 303 memuat %q", c.nama, w.Code, w.Header().Get("Location"), c.want)
		}
	}

	// Default cara_ukur berdasarkan umur
	if w := b.get(t, "/rme/posyandu/catat/BALITA/"+pKecil.ID, sA1); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `value="Telentang" selected`) {
		t.Errorf("bayi <24 bln seharusnya default Telentang (status=%d)", w.Code)
	}
	wBesar := b.get(t, "/rme/posyandu/catat/BALITA/"+pBesar.ID, sA1)
	if wBesar.Code != http.StatusOK || !strings.Contains(wBesar.Body.String(), `value="Berdiri" selected`) {
		t.Errorf("balita >=24 bln seharusnya default Berdiri (status=%d)", wBesar.Code)
	}
	m := reMutasiHidden.FindStringSubmatch(wBesar.Body.String())
	if m == nil {
		t.Fatal("form catat tidak memuat client_mutation_id")
	}

	// Validasi gagal -> 422 tetap menyimpan isian di form
	if w := b.postForm(t, "/rme/posyandu/catat/BALITA/"+pBesar.ID, url.Values{"client_mutation_id": {m[1]}, "bb": {"99"}, "tb": {"85"}}, sA1); w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), `value="99"`) {
		t.Errorf("bb tidak valid = %d", w.Code)
	}
	// client_mutation_id tidak sah -> 422 pesan aman ErrMutasi
	if w := b.postForm(t, "/rme/posyandu/catat/BALITA/"+pBesar.ID, url.Values{"client_mutation_id": {"rusak"}, "bb": {"11,5"}}, sA1); w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "Formulir tidak lengkap") {
		t.Errorf("mutasi rusak = %d", w.Code)
	}
	// Simpan gagal karena penyimpan error -> 422 pesan aman "gangguan"
	stErr := &stubPenyimpan{errSimpanCat: errors.New("disk penuh")}
	if err := b.s.PakaiPenyimpan(context.Background(), stErr); err != nil {
		t.Fatal(err)
	}
	if w := b.postForm(t, "/rme/posyandu/catat/BALITA/"+pBesar.ID, url.Values{"client_mutation_id": {m[1]}, "bb": {"11,5"}}, sA1); w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "gangguan") {
		t.Errorf("simpan error penyimpan = %d", w.Code)
	}
	stErr.errSimpanCat = nil

	// Simpan sah & kirim ulang idempoten
	form := url.Values{"client_mutation_id": {m[1]}, "bb": {"11,5"}, "tb": {"85"}, "cara_ukur": {"Berdiri"}}
	w := b.postForm(t, "/rme/posyandu/catat/BALITA/"+pBesar.ID, form, sA1)
	lok := w.Header().Get("Location")
	if w.Code != http.StatusSeeOther || !strings.HasPrefix(lok, "/rme/posyandu/hasil/PSY-") {
		t.Fatalf("simpan sah = %d %q", w.Code, lok)
	}
	wUlang := b.postForm(t, "/rme/posyandu/catat/BALITA/"+pBesar.ID, form, sA1)
	if wUlang.Code != http.StatusSeeOther || wUlang.Header().Get("Location") != lok+"?ulang=1" {
		t.Errorf("kirim ulang = %d %q, want %s?ulang=1", wUlang.Code, wUlang.Header().Get("Location"), lok)
	}

	// Hasil: pemilik boleh membuka (termasuk ?ulang=1); lintas Posyandu / Unit / tanpa penugasan / tak ada ditolak.
	wHasil := b.get(t, lok+"?ulang=1", sA1)
	if wHasil.Code != http.StatusOK || !strings.Contains(wHasil.Body.String(), pBesar.Nama) || strings.Contains(wHasil.Body.String(), pBesar.NIK) {
		t.Errorf("halaman hasil pemilik = %d", wHasil.Code)
	}
	for _, c := range []struct {
		nama, path string
		s          auth.Session
	}{
		{"lintas posyandu unit sama", lok, sA2},
		{"lintas puskesmas", lok, sB1},
		{"tanpa penugasan", lok, sTanpa},
		{"id tidak ada", "/rme/posyandu/hasil/PSY-TIDAK-ADA", sA1},
	} {
		w := b.get(t, c.path, c.s)
		if w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "galat=") {
			t.Errorf("hasil %s = %d %q, want 303 ?galat=", c.nama, w.Code, w.Header().Get("Location"))
		}
	}
}

func TestSasaranBaruDanCadangan(t *testing.T) {
	b := siapkan(t)
	sTanpa := sesiKader("k0", unitA, "")
	sA1 := sesiKader("kA1", unitA, posA1)
	sA2 := sesiKader("kA2", unitA, posA2)

	if w := b.get(t, "/rme/posyandu/baru", sTanpa); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/posyandu" {
		t.Errorf("baruForm tanpa posyandu = %d", w.Code)
	}
	if w := b.get(t, "/rme/posyandu/baru?nama=Anak+Uji&nik=9999000000002222&tgl_lahir=2025-05-01", sA1); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Anak Uji") {
		t.Errorf("baruForm prefill = %d", w.Code)
	}

	if w := b.postForm(t, "/rme/posyandu/baru", url.Values{"nama": {"X"}}, sTanpa); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/posyandu" {
		t.Errorf("baruSimpan tanpa posyandu = %d", w.Code)
	}
	// Desa luar unit ditolak 422.
	formLuar := url.Values{
		"nama": {"Warga Luar"}, "jk": {"L"}, "tempat_lahir": {"Kapuas"}, "tgl_lahir": {"2025-05-01"},
		"alamat": {"RT 01"}, "desa": {desaB1}, "nama_ibu": {"Ibu Luar"},
	}
	if w := b.postForm(t, "/rme/posyandu/baru", formLuar, sA1); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("baruSimpan desa luar unit = %d, want 422", w.Code)
	}
	// NIK ganda -> 409 tanpa membocorkan nama pemilik NIK lama.
	lama := b.tambahSasaran(t, "Nama Rahasia Pemilik NIK", "L", desaA1, "9999000000002233", "2025-05-01")
	formGanda := url.Values{
		"nama": {"Duplikat"}, "jk": {"L"}, "nik": {lama.NIK}, "tempat_lahir": {"Mantangai"}, "tgl_lahir": {"2025-05-01"},
		"alamat": {"RT 01"}, "desa": {desaA1}, "nama_ibu": {"Ibu Duplikat"},
	}
	wGanda := b.postForm(t, "/rme/posyandu/baru", formGanda, sA1)
	if wGanda.Code != http.StatusConflict || strings.Contains(wGanda.Body.String(), lama.Nama) {
		t.Errorf("NIK ganda = %d, tidak boleh bocorkan nama lama", wGanda.Code)
	}
	// Simpan sah -> 303 ?ok=baru&q=RM-...
	formSah := url.Values{
		"nama": {"Sasaran Baru Sah"}, "jk": {"P"}, "tempat_lahir": {"Mantangai"}, "tgl_lahir": {"2025-05-01"},
		"alamat": {"RT 01"}, "desa": {desaA1}, "nama_ibu": {"Ibu Baru Sah"},
	}
	wSah := b.postForm(t, "/rme/posyandu/baru", formSah, sA1)
	if wSah.Code != http.StatusSeeOther || !strings.Contains(wSah.Header().Get("Location"), "ok=baru&q=RM-") {
		t.Fatalf("baruSimpan sah = %d %q", wSah.Code, wSah.Header().Get("Location"))
	}

	// Cadangan JSON: tanpa penugasan -> 303; valid -> 200 attachment tanpa NIK, terisolasi per Posyandu, tercatat audit.
	if w := b.get(t, "/rme/posyandu/cadangan.json", sTanpa); w.Code != http.StatusSeeOther {
		t.Errorf("cadangan tanpa posyandu = %d, want 303", w.Code)
	}
	ctx := context.Background()
	p2 := b.tambahSasaran(t, "Balita Pos Lain", "P", desaA2, "9999000000002244", "2025-05-01")
	if _, _, err := b.s.Simpan(ctx, Catatan{MutasiID: mutasiHex(1), Unit: unitA, Posyandu: posA1, PasienID: lama.ID, Kelompok: Balita, Isian: map[string]string{"bb": "10"}}, "L", 19, sA1.Pelaku(unitA)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.s.Simpan(ctx, Catatan{MutasiID: mutasiHex(2), Unit: unitA, Posyandu: posA2, PasienID: p2.ID, Kelompok: Balita, Isian: map[string]string{"bb": "10"}}, "P", 19, sA2.Pelaku(unitA)); err != nil {
		t.Fatal(err)
	}
	wCad := b.get(t, "/rme/posyandu/cadangan.json", sA1)
	if wCad.Code != http.StatusOK || !strings.Contains(wCad.Header().Get("Content-Disposition"), "attachment") || wCad.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("cadangan = %d cd=%q cc=%q", wCad.Code, wCad.Header().Get("Content-Disposition"), wCad.Header().Get("Cache-Control"))
	}
	if strings.Contains(wCad.Body.String(), lama.NIK) || strings.Contains(wCad.Body.String(), p2.Nama) {
		t.Error("cadangan membocorkan NIK atau catatan Posyandu lain")
	}
	var cad Cadangan
	if err := json.Unmarshal(wCad.Body.Bytes(), &cad); err != nil || len(cad.Catatan) != 1 || cad.Catatan[0].Nama != lama.Nama {
		t.Errorf("isi cadangan = %+v err=%v", cad, err)
	}
	if !strings.Contains(b.semuaJejak(unitA), "EXPORT_DATA cadangan posyandu") {
		t.Error("unduh cadangan harus tercatat di audit log")
	}
}

func TestRekapPuskesmasZeroReporting(t *testing.T) {
	b := siapkan(t)
	ctx := context.Background()
	pA := b.tambahSasaran(t, "Balita Rahasia Rekap", "L", desaA1, "9999000000003301", "2025-10-01")
	pB := b.tambahSasaran(t, "Balita Unit B Rekap", "L", desaB1, "9999000000003302", "2025-10-01")

	pelA := audit.Pelaku{UserID: "kA1", Peran: "kader_posyandu", FacilityID: unitA}
	pelB := audit.Pelaku{UserID: "kB1", Peran: "kader_posyandu", FacilityID: unitB}
	// Bulan lalu dan bulan ini untuk uji N/T serta filter ?bulan=.
	lalu := time.Date(2026, 11, 14, 2, 0, 0, 0, time.UTC)
	if _, _, err := b.s.Simpan(ctx, Catatan{MutasiID: mutasiHex(1), Unit: unitA, Posyandu: posA1, PasienID: pA.ID, Kelompok: Balita, Waktu: lalu, Isian: map[string]string{"bb": "9,0"}}, "L", 13, pelA); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.s.Simpan(ctx, Catatan{MutasiID: mutasiHex(2), Unit: unitA, Posyandu: posA1, PasienID: pA.ID, Kelompok: Balita, Isian: map[string]string{"bb": "9,5"}}, "L", 14, pelA); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.s.Simpan(ctx, Catatan{MutasiID: mutasiHex(3), Unit: unitB, Posyandu: posB1, PasienID: pB.ID, Kelompok: Balita, Isian: map[string]string{"bb": "9,5"}}, "L", 14, pelB); err != nil {
		t.Fatal(err)
	}

	kapA := sesiPeran("kapA", "kapus", unitA)
	w := b.get(t, "/rme/laporan/posyandu?bulan=tidak-valid", kapA)
	body := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(body, "Desember 2026") {
		t.Fatalf("rekap bulan invalid fallback = %d", w.Code)
	}
	if !strings.Contains(body, "Posyandu Anggrek") || !strings.Contains(body, "Posyandu Melati") {
		t.Error("rekap unitA harus mencantumkan semua Posyandu termasuk yang nol catatan")
	}
	if strings.Contains(body, pA.Nama) || strings.Contains(body, pA.NIK) || strings.Contains(body, "Psoyandu Tearati") {
		t.Error("rekap unitA membocorkan PII atau Posyandu unit lain")
	}

	wLalu := b.get(t, "/rme/laporan/posyandu?bulan=2026-11", kapA)
	if wLalu.Code != http.StatusOK || !strings.Contains(wLalu.Body.String(), "November 2026") {
		t.Errorf("rekap bulan 2026-11 = %d", wLalu.Code)
	}

	kapB := sesiPeran("kapB", "kapus", unitB)
	wB := b.get(t, "/rme/laporan/posyandu", kapB)
	if wB.Code != http.StatusOK || strings.Contains(wB.Body.String(), "Posyandu Anggrek") {
		t.Errorf("rekap unitB = %d, tidak boleh memuat Posyandu unitA", wB.Code)
	}
}
