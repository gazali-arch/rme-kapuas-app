package dokumen

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/typst"
)

type auditSakelar struct {
	audit.Pencatat
	gagal atomic.Bool
}

func (a *auditSakelar) Catat(ctx context.Context, e audit.Entri) error {
	if a.gagal.Load() {
		return errors.New("tabel audit sakit")
	}
	if err := a.Pencatat.Catat(ctx, e); err != nil {
		return fmt.Errorf("pencatat dasar: %w", err)
	}
	return nil
}

type sumberLabkesdaMock struct {
	data  map[string]SpesimenLabkesda
	tarif []TarifLabkesda
}

func (m sumberLabkesdaMock) Ambil(kode string) (SpesimenLabkesda, bool) {
	sp, ok := m.data[kode]
	return sp, ok
}

func (m sumberLabkesdaMock) DaftarSelesai() []SpesimenLabkesda {
	out := make([]SpesimenLabkesda, 0, len(m.data))
	for _, sp := range m.data {
		if sp.Status == statusSelesaiLabkesda {
			out = append(out, sp)
		}
	}
	return out
}

func (m sumberLabkesdaMock) DaftarTarif() []TarifLabkesda { return m.tarif }

func siapkanLabkesdaDokumen(t *testing.T) (*loket.Store, *rajal.Store, sumberLabkesdaMock, SpesimenLabkesda, SpesimenLabkesda) {
	t.Helper()
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("loket.NewStore: %v", err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	rj := rajal.NewStore(lk, cat)
	now := time.Date(2026, 12, 26, 3, 0, 0, 0, time.UTC)

	spR := SpesimenLabkesda{
		Kode:      "LAB-2026-0001",
		UnitAsal:  "pkm-mantangai",
		NamaSamar: "B*** S***",
		JK:        "L",
		Umur:      "34 tahun",
		Tes:       []string{"GDS", "AHIV"},
		Status:    statusSelesaiLabkesda,
		Hasil:     map[string]string{"GDS": "118,5", "AHIV": "Reaktif"},
		Catatan:   "catatan internal rahasia 77",
		Dibuat:    now.Add(-time.Hour),
		Riwayat:   []LangkahLabkesda{{Status: statusSelesaiLabkesda, Waktu: now, Oleh: "PJ Labkesda Uji"}},
	}
	spM := SpesimenLabkesda{
		Kode:      "LAB-2026-0002",
		UnitAsal:  unitLabkesda,
		NamaSamar: "S*** A***",
		JK:        "P",
		Umur:      "29 tahun",
		Tes:       []string{"LK-01", "LK-21", "LK-25"},
		Status:    statusSelesaiLabkesda,
		Hasil:     map[string]string{"LK-01": "95 mg/dL", "LK-21": "Reaktif", "LK-25": "Positif"},
		Rujukan:   map[string]string{"LK-01": "70-100"},
		Catatan:   "catatan bebas mandiri 88",
		Dibuat:    now.Add(-time.Hour),
		Mandiri:   true,
		NoRM:      "RM-100008",
		Pengirim:  "dr. Pengirim Contoh",
		Riwayat:   []LangkahLabkesda{{Status: statusSelesaiLabkesda, Waktu: now, Oleh: "PJ Labkesda Uji"}},
	}
	spBelum := SpesimenLabkesda{
		Kode:      "LAB-2026-0003",
		UnitAsal:  unitLabkesda,
		NamaSamar: "A*** B***",
		JK:        "L",
		Umur:      "40 tahun",
		Tes:       []string{"LK-01"},
		Status:    "DIKIRIM",
		Mandiri:   true,
		Dibuat:    now,
	}
	mock := sumberLabkesdaMock{
		data: map[string]SpesimenLabkesda{
			spR.Kode:     spR,
			spM.Kode:     spM,
			spBelum.Kode: spBelum,
		},
		tarif: []TarifLabkesda{
			{Kode: "LK-01", Uraian: "Glukosa darah sewaktu", Sensitif: false},
			{Kode: "LK-21", Uraian: "HBsAg", Sensitif: true},
			{Kode: "LK-25", Uraian: "NAPZA", Sensitif: true},
		},
	}
	return lk, rj, mock, spR, spM
}

func TestDataLabkesdaDanVerifikasiQR(t *testing.T) {
	lk, rj, mock, spR, spM := siapkanLabkesdaDokumen(t)
	now := time.Date(2026, 12, 26, 3, 0, 0, 0, time.UTC)

	dR := DataLabkesda(spR, "Puskesmas Mantangai", rj.Cat, mock.DaftarTarif(), now)
	if dR.Kop.Nama != NamaLabkesda || dR.Kop.Kode != "" {
		t.Errorf("kop rujukan tidak sesuai: %+v", dR.Kop)
	}
	if dR.Pasien.NIK != "—" || dR.No != spR.Kode {
		t.Errorf("identitas rujukan tidak sesuai: pasien=%+v no=%q", dR.Pasien, dR.No)
	}
	if !strings.Contains(dR.Catatan, "Pasal 33") {
		t.Errorf("catatan PDF rujukan sensitif harus memuat Pasal 33: %q", dR.Catatan)
	}
	if s1, s2 := SidikLabkesda(spR), SidikLabkesda(spR); s1 == "" || s1 != s2 {
		t.Error("SidikLabkesda harus tidak kosong dan deterministik")
	}

	dM := DataLabkesda(spM, "Pasien mandiri", rj.Cat, mock.DaftarTarif(), now)
	if dM.Kop.Nama != NamaLabkesda || dM.Kop.Kode != "" || dM.Pasien.NIK != "—" {
		t.Errorf("data mandiri tidak sesuai: kop=%+v nik=%q", dM.Kop, dM.Pasien.NIK)
	}
	if !strings.Contains(dM.Catatan, "Pasal 33") {
		t.Errorf("catatan PDF mandiri sensitif harus memuat Pasal 33: %q", dM.Catatan)
	}

	pen := NewPenanda([]byte("kunci-uji-labkesda-dokumen"))
	pem := &Pemeriksa{Pen: pen, Lk: lk, Rj: rj, Labkesda: mock, Now: func() time.Time { return now }}

	// Verifikasi rujukan 2 lapis.
	kodeR, pinR := pen.Kode(JenisLabkesda, spR.Kode), pen.PIN(JenisLabkesda, spR.Kode)
	infoR, ok := pem.Cari(kodeR)
	if !ok || infoR.Jenis != "Hasil Laboratorium Labkesda" || infoR.Nomor != spR.Kode || infoR.Faskes != NamaLabkesda || infoR.NamaSamar != spR.NamaSamar || !infoR.Ditandatangani || !infoR.SidikSah {
		t.Fatalf("Cari rujukan tidak sesuai: ok=%v info=%+v", ok, infoR)
	}
	if len(infoR.Rincian) != 0 {
		t.Error("lapis pertama tidak boleh memuat rincian hasil")
	}
	detailR, err := pem.BukaRincian(kodeR, pinR)
	if err != nil {
		t.Fatalf("BukaRincian rujukan gagal: %v", err)
	}
	jR, _ := json.Marshal(detailR.Rincian)
	strR := string(jR)
	for _, want := range []string{"118,5", "tidak ditampilkan di verifikasi publik", "sensitif"} {
		if !strings.Contains(strR, want) {
			t.Errorf("rincian QR rujukan kurang %q: %s", want, strR)
		}
	}
	for _, larang := range []string{"Reaktif", "Anti-HIV", "catatan internal rahasia 77"} {
		if strings.Contains(strR, larang) {
			t.Errorf("rincian QR rujukan membocorkan %q: %s", larang, strR)
		}
	}

	// Verifikasi mandiri 2 lapis: LK-01 tampil, LK-21 (HBsAg) & LK-25 (NAPZA) ditahan.
	kodeM, pinM := pen.Kode(JenisLabkesda, spM.Kode), pen.PIN(JenisLabkesda, spM.Kode)
	detailM, err := pem.BukaRincian(kodeM, pinM)
	if err != nil {
		t.Fatalf("BukaRincian mandiri gagal: %v", err)
	}
	jM, _ := json.Marshal(detailM.Rincian)
	strM := string(jM)
	if !strings.Contains(strM, "95 mg/dL") || !strings.Contains(strM, "sensitif") {
		t.Errorf("rincian QR mandiri tidak sesuai: %s", strM)
	}
	for _, larang := range []string{"Reaktif", "Positif", "HBsAg", "NAPZA", "catatan bebas mandiri 88"} {
		if strings.Contains(strM, larang) {
			t.Errorf("rincian QR mandiri membocorkan %q: %s", larang, strM)
		}
	}

	// PIN salah 5x memblokir sementara.
	salah := "0000"
	if pinR == salah {
		salah = "1111"
	}
	for i := range 5 {
		if _, err := pem.BukaRincian(kodeR, salah); !errors.Is(err, ErrPIN) {
			t.Fatalf("percobaan salah %d = %v, want ErrPIN", i+1, err)
		}
	}
	if _, err := pem.BukaRincian(kodeR, pinR); !errors.Is(err, ErrTerblokir) {
		t.Fatalf("setelah 5 salah = %v, want ErrTerblokir", err)
	}
}

func TestLabkesdaPDFKopDanAuditGagalTertutup(t *testing.T) {
	lk, rj, mock, spR, _ := siapkanLabkesdaDokumen(t)
	now := time.Date(2026, 12, 26, 3, 0, 0, 0, time.UTC)

	// Buat skrip fake typst yang mencatat data.json ke file dan menulis %PDF-1.4\n ke output.
	dir := t.TempDir()
	tangkapJSON := filepath.Join(dir, "captured.json")
	fakeTypst := filepath.Join(dir, "fake-typst")
	script := "#!/bin/sh\ncp \"$PWD/data.json\" \"" + tangkapJSON + "\"\nprintf '%%PDF-1.4\\n%%%%fake\\n' > \"$8\"\n"
	if err := os.WriteFile(fakeTypst, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}

	audMem := audit.NewMemori()
	sakelar := &auditSakelar{Pencatat: audMem}
	lk.SetAudit(sakelar)

	pen := NewPenanda([]byte("kunci-uji-labkesda-pdf"))
	pem := &Pemeriksa{Pen: pen, Lk: lk, Rj: rj, Labkesda: mock, Now: func() time.Time { return now }}
	h := &Handler{Mesin: typst.Baru(rmekapuas.Assets, fakeTypst, 1), Pem: pem, Audit: sakelar}
	mux := http.NewServeMux()
	h.Routes(mux)

	buatReq := func(kode, facility string) *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/labkesda/spesimen/"+kode+"/pdf", nil)
		sess := auth.Session{UserID: "u-1", Nama: "Petugas Uji", Aktif: auth.Penugasan{Peran: peranLabkesda, FacilityID: facility}}
		return r.WithContext(auth.WithSession(r.Context(), sess))
	}

	// Non-Labkesda ditolak 403.
	w403 := httptest.NewRecorder()
	mux.ServeHTTP(w403, buatReq(spR.Kode, "pkm-mantangai"))
	if w403.Code != http.StatusForbidden {
		t.Fatalf("non-Labkesda = %d, want 403", w403.Code)
	}

	// Spesimen belum SELESAI -> 404.
	w404 := httptest.NewRecorder()
	mux.ServeHTTP(w404, buatReq("LAB-2026-0003", unitLabkesda))
	if w404.Code != http.StatusNotFound {
		t.Fatalf("belum SELESAI = %d, want 404", w404.Code)
	}

	// Audit gagal-tertutup (PR #319): HTTP 500 tanpa header unduhan maupun %PDF.
	sakelar.gagal.Store(true)
	w500 := httptest.NewRecorder()
	mux.ServeHTTP(w500, buatReq(spR.Kode, unitLabkesda))
	if w500.Code != http.StatusInternalServerError || strings.TrimSpace(w500.Body.String()) != audit.PesanGagalKeras {
		t.Fatalf("audit gagal = %d %q, want 500 PesanGagalKeras", w500.Code, w500.Body.String())
	}
	if w500.Header().Get("Content-Disposition") != "" || w500.Header().Get("Content-Type") == "application/pdf" || strings.HasPrefix(w500.Body.String(), "%PDF") {
		t.Fatal("header atau byte PDF tidak boleh keluar saat audit gagal")
	}

	// Audit pulih: 200 application/pdf, kop tidak tertimpa berKop, dan tepat 1 entri audit.
	sakelar.gagal.Store(false)
	w200 := httptest.NewRecorder()
	mux.ServeHTTP(w200, buatReq(spR.Kode, unitLabkesda))
	if w200.Code != http.StatusOK || w200.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(w200.Body.String(), "%PDF") {
		t.Fatalf("audit pulih = %d %q len=%d, want 200 PDF", w200.Code, w200.Header().Get("Content-Type"), w200.Body.Len())
	}
	rawJSON, err := os.ReadFile(tangkapJSON) // #nosec G304 -- file sementara tes
	if err != nil {
		t.Fatalf("baca captured.json: %v", err)
	}
	var parsed DataHasilLab
	if err := json.Unmarshal(rawJSON, &parsed); err != nil {
		t.Fatalf("parse captured.json: %v", err)
	}
	if parsed.Kop.Nama != NamaLabkesda || parsed.Kop.Kode != "" {
		t.Errorf("kop di data.json tertimpa: %+v", parsed.Kop)
	}
	entri, err := audMem.Terbaru(context.Background(), unitLabkesda, 50)
	if err != nil {
		t.Fatalf("Terbaru: %v", err)
	}
	jml := 0
	for _, e := range entri {
		if e.Aksi == "PRINT_CERT PDF Hasil Labkesda" && e.Target == spR.Kode {
			jml++
		}
		if strings.Contains(e.Aksi, spR.Kode) {
			t.Errorf("kode spesimen tidak perlu duplikat di aksi: %q", e.Aksi)
		}
	}
	if jml != 1 {
		t.Errorf("entri PRINT_CERT PDF Hasil Labkesda|%s = %d, want 1", spR.Kode, jml)
	}
	entriPKM, err := audMem.Terbaru(context.Background(), "pkm-mantangai", 20)
	if err != nil {
		t.Fatalf("Terbaru pkm-mantangai: %v", err)
	}
	adaDenied := false
	for _, e := range entriPKM {
		if e.Aksi == "DENIED GET /labkesda/spesimen/pdf" && e.Target == "bukan petugas Labkesda" {
			adaDenied = true
		}
		if strings.Contains(e.Aksi, spR.Kode) || strings.Contains(e.Target, spR.Kode) {
			t.Errorf("entri DENIED membocorkan kode spesimen: %s|%s", e.Aksi, e.Target)
		}
	}
	if !adaDenied {
		t.Error("entri audit DENIED GET /labkesda/spesimen/pdf tidak ditemukan")
	}
}
