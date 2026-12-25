package labkesda

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

func (b bengkel) post(path string, form url.Values, sess *auth.Session) (int, string) {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if sess != nil {
		r = r.WithContext(auth.WithSession(r.Context(), *sess))
	}
	w := httptest.NewRecorder()
	b.mux.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

type mockPenerimaHasil struct {
	panggil atomic.Int32
}

func (m *mockPenerimaHasil) TerimaHasilRujukan(_ context.Context, _, _ string, _ map[string]string, _ string) error {
	m.panggil.Add(1)
	return nil
}

type gagalUbahPenyimpan struct{}

func (gagalUbahPenyimpan) Baru(_ context.Context, _ Spesimen) (string, error) { return "", ErrBerubah }
func (gagalUbahPenyimpan) Ubah(_ context.Context, _ Spesimen, _ string) error { return ErrBerubah }
func (gagalUbahPenyimpan) Muat(_ context.Context, _ time.Time) ([]Spesimen, error) {
	return nil, nil
}

func TestIsiHasilMandiriAtomikDanRetensi422(t *testing.T) {
	b := siapkan(t)
	ctx := context.Background()
	lab := sesi(PeranLab, UnitLabkesda)
	oleh := audit.Pelaku{UserID: "u-lab", Peran: PeranLab, FacilityID: UnitLabkesda}
	pas, ok := b.lk.PasienByID("P-0001")
	if !ok {
		t.Fatal("pasien contoh tidak ada")
	}

	// 1. Retensi form mandiri saat 422 (tanpa tes).
	code, body := b.post("/labkesda/mandiri/daftar", url.Values{
		"pasien": {pas.ID}, "pengirim": {`dr. "Uji" <A&B>`},
	}, lab)
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("mandiri tanpa tes = %d, want 422", code)
	}
	wantPengirim := `value="dr. &#34;Uji&#34; &lt;A&amp;B&gt;"`
	if !strings.Contains(body, wantPengirim) {
		t.Errorf("422 mandiri tidak mempertahankan pengirim ter-escape: kurang %q", wantPengirim)
	}

	// 2. Retensi checkbox tes saat pasien tidak ditemukan (422).
	code, body = b.post("/labkesda/mandiri/daftar", url.Values{
		"pasien": {"P-TIDAK-ADA"}, "tes": {"LK-01"}, "pengirim": {"dr. Uji"},
	}, lab)
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("mandiri pasien tidak ada = %d, want 422", code)
	}
	if !strings.Contains(body, "Pilih pasien yang terdaftar lebih dulu") {
		t.Errorf("pesan pasien tidak ada kurang: status=%d", code)
	}

	// 3. Daftarkan spesimen mandiri -> bayar -> terima (termasuk uji 422 kondisi).
	sp, err := b.s.Mandiri(ctx, pas, "dr. Uji", []string{"LK-01", "LK-21"}, "Loket", oleh)
	if err != nil {
		t.Fatalf("Mandiri: %v", err)
	}
	// Terima sebelum bayar -> 422 dengan pesan retribusi belum dibayar (formulir terima sengaja belum tampil sebelum lunas).
	code, body = b.post("/labkesda/spesimen/"+sp.Kode+"/terima", url.Values{"kondisi": {"Hemolisis ringan"}}, lab)
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, "belum dibayar") {
		t.Errorf("422 terima sebelum bayar salah (code=%d)", code)
	}
	if _, err := b.s.Bayar(ctx, sp.Kode, "Kasir", oleh); err != nil {
		t.Fatalf("Bayar: %v", err)
	}
	// Simulasikan gagal 422 saat formulir terima aktif (mis. ErrBerubah) -> KondisiGagal tetap dipertahankan.
	b.s.simpan = gagalUbahPenyimpan{}
	code, body = b.post("/labkesda/spesimen/"+sp.Kode+"/terima", url.Values{"kondisi": {"Hemolisis <ringan>"}}, lab)
	b.s.simpan = nil
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, `value="Hemolisis &lt;ringan&gt;"`) {
		t.Errorf("422 terima tidak mempertahankan kondisi ter-escape (code=%d)", code)
	}
	if _, err := b.s.TerimaKondisi(ctx, sp.Kode, "Baik", "Analis", oleh); err != nil {
		t.Fatalf("TerimaKondisi: %v", err)
	}

	// 4. Tolak alasan terlalu pendek -> 422 membuka details dan mempertahankan alasan ter-escape.
	code, body = b.post("/labkesda/spesimen/"+sp.Kode+"/tolak", url.Values{"alasan": {`<x>`}}, lab)
	if code != http.StatusUnprocessableEntity || !strings.Contains(body, `<details class="stok-aksi" open>`) || !strings.Contains(body, `value="&lt;x&gt;"`) {
		t.Errorf("422 tolak tidak membuka panel atau kehilangan alasan (code=%d)", code)
	}

	// 5. Simpan hasil + nilai rujukan tidak sah (> 40 huruf) -> ATOMIK: hasil tidak tersimpan & status tetap DITERIMA, seluruh input dipertahankan.
	rujPanjang := strings.Repeat("9", 41)
	code, body = b.post("/labkesda/spesimen/"+sp.Kode+"/hasil", url.Values{
		"n_LK-01": {"95 mg/dL"}, "n_LK-21": {"Non reaktif"},
		"r_LK-01": {rujPanjang}, "r_LK-21": {"Non reaktif"},
		"catatan": {"Catatan <uji>"},
	}, lab)
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("hasil+rujukan panjang = %d, want 422", code)
	}
	cur, ok := b.s.Ambil(sp.Kode)
	if !ok || cur.Status != StatusDiterima || len(cur.Hasil) != 0 || len(cur.Rujukan) != 0 || cur.Catatan != "" {
		t.Fatalf("simpan mandiri harus atomik saat 422; dapat status=%s hasil=%+v rujukan=%+v catatan=%q", cur.Status, cur.Hasil, cur.Rujukan, cur.Catatan)
	}
	for _, want := range []string{`value="95 mg/dL"`, `value="Non reaktif"`, `value="` + rujPanjang + `"`, `value="Catatan &lt;uji&gt;"`} {
		if !strings.Contains(body, want) {
			t.Errorf("422 hasil mandiri tidak mempertahankan %q", want)
		}
	}

	// 6. Simpan sah -> DIPERIKSA; validasi kurang ceklis -> 422 mempertahankan ceklis yang sudah dicentang (tanpa PIN).
	if code, _ := b.post("/labkesda/spesimen/"+sp.Kode+"/hasil", url.Values{
		"n_LK-01": {"95 mg/dL"}, "n_LK-21": {"Non reaktif"},
		"r_LK-01": {"70-139 mg/dL"}, "r_LK-21": {"Non reaktif"},
		"catatan": {"Catatan sah"},
	}, lab); code != http.StatusSeeOther {
		t.Fatalf("simpan hasil mandiri sah = %d, want 303", code)
	}
	code, body = b.post("/labkesda/spesimen/"+sp.Kode+"/validasi", url.Values{
		"cek_pra1": {"1"}, "cek_ana1": {"1"}, "pin": {"654321"},
	}, lab)
	if code != http.StatusUnprocessableEntity {
		t.Fatalf("validasi kurang ceklis = %d, want 422", code)
	}
	if !strings.Contains(body, `name="cek_pra1" value="1" checked`) || !strings.Contains(body, `name="cek_ana1" value="1" checked`) {
		t.Error("422 validasi tidak mempertahankan checkbox ceklis yang sudah dicentang")
	}
	if strings.Contains(body, "654321") {
		t.Error("PIN tanda tangan tidak boleh pernah dipantulkan ke HTML respons")
	}
}

func TestAudit404BersihDanSensitifRujukan(t *testing.T) {
	b := siapkan(t)
	lab := sesi(PeranLab, UnitLabkesda)

	// 1. Kode 404 tidak boleh tercatat di audit_logs.
	if code, _ := b.get("/labkesda/spesimen/LAB-1999-9999", lab); code != http.StatusNotFound {
		t.Fatalf("spesimen fiktif = %d, want 404", code)
	}
	if strings.Contains(b.jejak(), "LAB-1999-9999") {
		t.Error("kode spesimen 404 tidak boleh dicatat ke audit_logs")
	}

	// 2. Rujukan Puskesmas berisi pemeriksaan sensitif (AHIV) menampilkan peringatan Pasal 33 UU PDP.
	unit := b.lk.UnitByID("pkm-mantangai")
	pel := audit.Pelaku{UserID: "u-dok", Peran: "dokter", FacilityID: unit.ID}
	k, err := b.lk.DaftarKunjungan(unit, "P-0002", "UMUM", "dr. Contoh A", "UMUM", "Sakit", pel)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.s.rj.Simpan(k.ID, "penunjang", nil, map[string][]string{"lab": {"AHIV"}}, pel); err != nil {
		t.Fatal(err)
	}
	sp, err := b.s.Rujuk(context.Background(), unit.ID, k.ID, []string{"AHIV"}, "Analis", pel)
	if err != nil {
		t.Fatalf("Rujuk AHIV: %v", err)
	}
	code, body := b.get("/labkesda/spesimen/"+sp.Kode, lab)
	if code != http.StatusOK || !strings.Contains(body, "Pasal 33 UU PDP") {
		t.Errorf("spesimen rujukan AHIV harus memuat peringatan sensitif Pasal 33 UU PDP (code=%d)", code)
	}
}

func TestBalapanRujukBayarTerimaDanValidasi(t *testing.T) {
	b := siapkan(t)
	ctx := context.Background()
	unit := b.lk.UnitByID("pkm-mantangai")
	pel := audit.Pelaku{UserID: "u-lab", Peran: PeranLab, FacilityID: UnitLabkesda}
	pelPkm := audit.Pelaku{UserID: "u-pkm", Peran: "dokter", FacilityID: unit.ID}

	// 1. Balapan Rujuk ganda pada kunjungan & tes yang sama: tepat 1 berhasil.
	k, err := b.lk.DaftarKunjungan(unit, "P-0003", "UMUM", "dr. Contoh A", "UMUM", "Sakit", pelPkm)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.s.rj.Simpan(k.ID, "penunjang", nil, map[string][]string{"lab": {"GDS"}}, pelPkm); err != nil {
		t.Fatal(err)
	}
	const n = 6
	ujiBalapan := func(nama string, fn func() error, wantErr error) {
		t.Helper()
		var wg sync.WaitGroup
		var sukses, gagal atomic.Int32
		mulai := make(chan struct{})
		for range n {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-mulai
				err := fn()
				switch {
				case err == nil:
					sukses.Add(1)
				case errors.Is(err, wantErr):
					gagal.Add(1)
				default:
					t.Errorf("%s galat tak terduga: %v", nama, err)
				}
			}()
		}
		close(mulai)
		wg.Wait()
		if sukses.Load() != 1 || gagal.Load() != n-1 {
			t.Errorf("%s balapan: sukses=%d gagal=%d; want 1 dan %d", nama, sukses.Load(), gagal.Load(), n-1)
		}
	}

	ujiBalapan("Rujuk", func() error {
		_, err := b.s.Rujuk(ctx, unit.ID, k.ID, []string{"GDS"}, "Analis", pelPkm)
		return err
	}, ErrSudahDirujuk)

	// 2. Balapan Bayar & TerimaKondisi pada spesimen mandiri.
	pas, _ := b.lk.PasienByID("P-0001")
	spM, err := b.s.Mandiri(ctx, pas, "", []string{"LK-01"}, "Loket", pel)
	if err != nil {
		t.Fatal(err)
	}
	ujiBalapan("Bayar", func() error {
		_, err := b.s.Bayar(ctx, spM.Kode, "Kasir", pel)
		return err
	}, ErrSudahBayar)
	ujiBalapan("TerimaKondisi", func() error {
		_, err := b.s.TerimaKondisi(ctx, spM.Kode, "Baik", "Analis", pel)
		return err
	}, ErrStatus)

	// 3. Balapan Validasi pada rujukan Puskesmas: TerimaHasilRujukan dipanggil tepat 1 kali.
	mockLab := &mockPenerimaHasil{}
	b.s.Lab = mockLab
	if _, err := b.s.Terima(ctx, b.kode, "Analis", pel); err != nil {
		t.Fatal(err)
	}
	if _, err := b.s.IsiHasil(ctx, b.kode, map[string]string{"GDS": "100"}, "", "Analis", pel); err != nil {
		t.Fatal(err)
	}
	ujiBalapan("Validasi", func() error {
		_, err := b.s.Validasi(ctx, b.kode, "PJ", pel)
		return err
	}, ErrStatus)
	if got := mockLab.panggil.Load(); got != 1 {
		t.Errorf("TerimaHasilRujukan dipanggil %d kali, want tepat 1 kali", got)
	}
	_ = loket.WIB
}
