package pustu

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

func (b bengkel) kirimJSON(t *testing.T, body string, s auth.Session) (int, string) {
	t.Helper()
	w := b.do(t, http.MethodPost, "/rme/pustu/sinkron", strings.NewReader(body), "application/json", s)
	return w.Code, w.Body.String()
}

func (b bengkel) kirimSatu(t *testing.T, item KirimanLuring, s auth.Session) HasilKirim {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"catatan": []KirimanLuring{item}})
	if err != nil {
		t.Fatal(err)
	}
	code, body := b.kirimJSON(t, string(raw), s)
	var resp struct {
		Hasil []HasilKirim `json:"hasil"`
	}
	if code != http.StatusOK {
		t.Fatalf("sinkron = %d: %s", code, body)
	}
	if err := json.Unmarshal([]byte(body), &resp); err != nil || len(resp.Hasil) != 1 {
		t.Fatalf("decode hasil sinkron: %v (%s)", err, body)
	}
	return resp.Hasil[0]
}

func TestLuringHalamanDanServiceWorker(t *testing.T) {
	b := siapkan(t, true)
	sA1 := sesiPustu("puA1", unitA, desaA1)

	w := b.get(t, "/rme/pustu/luring", sA1)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `id="luring"`) || !strings.Contains(w.Body.String(), `data-pengguna="puA1"`) {
		t.Fatalf("halaman luring = %d, tidak memuat id/pengguna", w.Code)
	}

	b.h.Aset = nil
	if w := b.get(t, "/rme/pustu/sw.js", sA1); w.Code != http.StatusNotFound {
		t.Errorf("sw dengan Aset nil = %d, want 404", w.Code)
	}
	b.h.Aset = fstest.MapFS{}
	if w := b.get(t, "/rme/pustu/sw.js", sA1); w.Code != http.StatusInternalServerError {
		t.Errorf("sw tanpa berkas = %d, want 500", w.Code)
	}
	b.h.Aset = rmekapuas.Assets
	wSW := b.get(t, "/rme/pustu/sw.js", sA1)
	if wSW.Code != http.StatusOK || !strings.HasPrefix(wSW.Header().Get("Content-Type"), "text/javascript") || wSW.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("sw sah = %d ct=%q cc=%q", wSW.Code, wSW.Header().Get("Content-Type"), wSW.Header().Get("Cache-Control"))
	}
}

func TestDataLuringPrivasiDanIsolasi(t *testing.T) {
	bNil := siapkan(t, false)
	sA1 := sesiPustu("puA1", unitA, desaA1)
	if w := bNil.get(t, "/rme/pustu/luring/data.json", sA1); w.Code != http.StatusForbidden {
		t.Errorf("dataLuring Rj nil = %d, want 403", w.Code)
	}

	b := siapkan(t, true)
	if w := b.get(t, "/rme/pustu/luring/data.json", sesiPustu("u0", unitA, "")); w.Code != http.StatusForbidden {
		t.Errorf("dataLuring tanpa desa = %d, want 403", w.Code)
	}
	b.tambahWarga(t, "Warga Desa A1", "Pulau Kaladan", "9999000000000101", "AKTIF", "1990-01-01")
	b.tambahWarga(t, "Warga Desa A2", "Mantangai Hilir", "9999000000000102", "AKTIF", "1990-01-01")
	b.tambahWarga(t, "Warga Unit B", "Manusup", "9999000000000103", "AKTIF", "1990-01-01")

	w := b.get(t, "/rme/pustu/luring/data.json", sA1)
	body := w.Body.String()
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("dataLuring sah = %d cc=%q", w.Code, w.Header().Get("Cache-Control"))
	}
	for _, rahasia := range []string{`"nik"`, `"alamat"`, `"telepon"`, `"no_bpjs"`, "Warga Desa A2", "Warga Unit B"} {
		if strings.Contains(body, rahasia) {
			t.Errorf("dataLuring bocor mengandung %q", rahasia)
		}
	}
	var data DataLuring
	if err := json.Unmarshal([]byte(body), &data); err != nil {
		t.Fatalf("decode DataLuring: %v", err)
	}
	if data.Kedaluwarsa.Sub(data.Dibuat) != MasaDaftar || data.Pengguna != sA1.UserID {
		t.Errorf("metadata DataLuring tidak sesuai: dibuat=%v kedaluwarsa=%v pengguna=%q", data.Dibuat, data.Kedaluwarsa, data.Pengguna)
	}
	adaA1 := false
	for _, p := range data.Pasien {
		if p.Nama == "Warga Desa A1" {
			adaA1 = true
		}
	}
	if !adaA1 {
		t.Error("warga Desa A1 tidak muncul di dataLuring")
	}
	for _, l := range data.Layanan {
		if l.Kode == loket.LayananKunjunganRumah {
			t.Error("kunjungan_rumah tidak boleh masuk daftar Layanan luring")
		}
	}
	if !strings.Contains(b.semuaJejak(unitA), "EXPORT_DATA daftar warga luring pustu") {
		t.Error("EXPORT_DATA dataLuring harus dicatat di jejak audit")
	}
}

func TestSinkronValidasiJenisDanBackdate(t *testing.T) {
	bNil := siapkan(t, false)
	sA1 := sesiPustu("puA1", unitA, desaA1)
	if w := bNil.do(t, http.MethodPost, "/rme/pustu/sinkron", strings.NewReader(`{"catatan":[]}`), "application/json", sA1); w.Code != http.StatusForbidden {
		t.Errorf("sinkron Rj nil = %d, want 403", w.Code)
	}

	b := siapkan(t, true)
	if w := b.do(t, http.MethodPost, "/rme/pustu/sinkron", strings.NewReader(`{"catatan":[]}`), "application/json", sesiPustu("u0", unitA, "")); w.Code != http.StatusForbidden {
		t.Errorf("sinkron tanpa desa = %d, want 403", w.Code)
	}
	if w := b.postForm(t, "/rme/pustu/sinkron", url.Values{"catatan": {"x"}}, sA1); w.Code != http.StatusUnsupportedMediaType {
		t.Errorf("sinkron form-urlencoded = %d, want 415", w.Code)
	}
	if code, _ := b.kirimJSON(t, "bukan json", sA1); code != http.StatusBadRequest {
		t.Errorf("sinkron JSON rusak = %d, want 400", code)
	}
	// > 100 catatan -> 400.
	var banyak []KirimanLuring
	for i := 0; i <= maksKirim; i++ {
		banyak = append(banyak, KirimanLuring{ID: fmt.Sprintf("10000000-0000-4000-8000-%012d", i)})
	}
	rawBanyak, err := json.Marshal(map[string]any{"catatan": banyak})
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := b.kirimJSON(t, string(rawBanyak), sA1); code != http.StatusBadRequest {
		t.Errorf("sinkron >100 catatan = %d, want 400", code)
	}
	// Body > 256 KiB -> 400.
	if code, _ := b.kirimJSON(t, `{"catatan":[{"catatan":"`+strings.Repeat("a", maksBodyKirim)+`"}]}`, sA1); code != http.StatusBadRequest {
		t.Errorf("sinkron body besar = %d, want 400", code)
	}
	// Kosong -> 200 dengan hasil [].
	if code, body := b.kirimJSON(t, `{"catatan":[]}`, sA1); code != http.StatusOK || !strings.Contains(body, `"hasil":[]`) {
		t.Errorf("sinkron kosong = %d %s", code, body)
	}

	pBPJS := b.tambahWarga(t, "Warga BPJS Dummy", "Pulau Kaladan", "9999000000000201", "AKTIF", "1985-05-01")
	pUmum := b.tambahWarga(t, "Warga Umum Dummy", "Pulau Kaladan", "9999000000000202", "-", "1988-05-01")
	pLuar := b.tambahWarga(t, "Warga Desa Lain", "Mantangai Hilir", "9999000000000203", "AKTIF", "1990-05-01")

	validKR := func(id, pasien string, waktu time.Time) KirimanLuring {
		return KirimanLuring{
			ID: id, Jenis: JenisRumah, Pasien: pasien, Titik: titA1, Waktu: waktu,
			Alasan: "TINDAK_KADER", Kelompok: []string{"DEWASA"}, Kegiatan: []string{"EDUKASI"},
			Hasil: "BELUM_AKSES", Tindak: "SELESAI", Catatan: "Kunjungan luring",
		}
	}

	// Validasi item ditolak.
	for _, c := range []struct {
		nama string
		item KirimanLuring
	}{
		{"UUID tak sah", validKR("bukan-uuid", pBPJS.ID, b.now.Add(-time.Hour))},
		{"pasien tidak ada", validKR("20000000-0000-4000-8000-000000000001", "P-9999", b.now.Add(-time.Hour))},
		{"pasien desa lain", validKR("20000000-0000-4000-8000-000000000002", pLuar.ID, b.now.Add(-time.Hour))},
		{"titik desa lain", func() KirimanLuring {
			x := validKR("20000000-0000-4000-8000-000000000003", pBPJS.ID, b.now.Add(-time.Hour))
			x.Titik = titA2
			return x
		}()},
		{"titik unit lain", func() KirimanLuring {
			x := validKR("20000000-0000-4000-8000-000000000004", pBPJS.ID, b.now.Add(-time.Hour))
			x.Titik = titB1
			return x
		}()},
		{"waktu nol", validKR("20000000-0000-4000-8000-000000000005", pBPJS.ID, time.Time{})},
		{"waktu masa depan", validKR("20000000-0000-4000-8000-000000000006", pBPJS.ID, b.now.Add(15*time.Minute))},
		{"waktu > 31 hari lalu", validKR("20000000-0000-4000-8000-000000000007", pBPJS.ID, b.now.Add(-MaksMundur-time.Hour))},
		{"catatan terlalu panjang", func() KirimanLuring {
			x := validKR("20000000-0000-4000-8000-000000000008", pBPJS.ID, b.now.Add(-time.Hour))
			x.Catatan = strings.Repeat("c", maksCatatan+1)
			return x
		}()},
		{"KR tidak lengkap", KirimanLuring{ID: "20000000-0000-4000-8000-000000000009", Pasien: pBPJS.ID, Titik: titA1, Waktu: b.now.Add(-time.Hour)}},
		{"KR kode kelompok tak dikenal", func() KirimanLuring {
			x := validKR("20000000-0000-4000-8000-000000000010", pBPJS.ID, b.now.Add(-time.Hour))
			x.Kelompok = []string{"TAK_DIKENAL"}
			return x
		}()},
		{"KR kode kegiatan tak dikenal", func() KirimanLuring {
			x := validKR("20000000-0000-4000-8000-000000000011", pBPJS.ID, b.now.Add(-time.Hour))
			x.Kegiatan = []string{"TAK_DIKENAL"}
			return x
		}()},
		{"kunjungan layanan kunjungan_rumah", KirimanLuring{
			ID: "20000000-0000-4000-8000-000000000012", Jenis: JenisKunjungan, Pasien: pBPJS.ID, Titik: titA1,
			Waktu: b.now.Add(-time.Hour), Layanan: loket.LayananKunjunganRumah, Penjamin: "UMUM",
		}},
		{"kunjungan layanan tak dikenal", KirimanLuring{
			ID: "20000000-0000-4000-8000-000000000013", Jenis: JenisKunjungan, Pasien: pBPJS.ID, Titik: titA1,
			Waktu: b.now.Add(-time.Hour), Layanan: "tidak_ada", Penjamin: "UMUM",
		}},
		{"kunjungan penjamin tak sah", KirimanLuring{
			ID: "20000000-0000-4000-8000-000000000014", Jenis: JenisKunjungan, Pasien: pBPJS.ID, Titik: titA1,
			Waktu: b.now.Add(-time.Hour), Layanan: loket.LayananPengobatan, Penjamin: "ASURANSI",
		}},
		{"kunjungan keluhan terlalu panjang", KirimanLuring{
			ID: "20000000-0000-4000-8000-000000000015", Jenis: JenisKunjungan, Pasien: pBPJS.ID, Titik: titA1,
			Waktu: b.now.Add(-time.Hour), Layanan: loket.LayananPengobatan, Penjamin: "UMUM", Keluhan: strings.Repeat("k", maksCatatan+1),
		}},
		{"kunjungan vital tidak sah", KirimanLuring{
			ID: "20000000-0000-4000-8000-000000000016", Jenis: JenisKunjungan, Pasien: pBPJS.ID, Titik: titA1,
			Waktu: b.now.Add(-time.Hour), Layanan: loket.LayananPengobatan, Penjamin: "UMUM", Vital: map[string]string{"td_sis": "900"},
		}},
		{"kunjungan umur tak cocok", KirimanLuring{
			ID: "20000000-0000-4000-8000-000000000017", Jenis: JenisKunjungan, Pasien: pBPJS.ID, Titik: titA1,
			Waktu: b.now.Add(-time.Hour), Layanan: loket.LayananMTBS, Penjamin: "UMUM",
		}},
	} {
		if h := b.kirimSatu(t, c.item, sA1); h.Status != "ditolak" {
			t.Errorf("%s: status=%q pesan=%q, want ditolak", c.nama, h.Status, h.Pesan)
		}
	}

	// KR valid pasien BPJS dengan UUID huruf besar -> dinormalisasi dan penjamin otomatis BPJS + BACKDATE_ENTRY.
	kemarin := b.now.Add(-24 * time.Hour)
	idUpper := "30000000-0000-4000-8000-0000000000AA"
	hBPJS := b.kirimSatu(t, validKR(idUpper, pBPJS.ID, kemarin), sA1)
	if hBPJS.Status != "tersimpan" {
		t.Fatalf("KR BPJS = %+v", hBPJS)
	}
	vidBPJS := strings.TrimPrefix(hBPJS.Tautan, "/rme/poli/periksa/")
	if row, _ := b.lk.KunjunganByID(vidBPJS); row.K.Penjamin != "BPJS" || row.K.Status != "DIPERIKSA" {
		t.Errorf("kunjungan BPJS = %+v", row.K)
	}
	if hDup := b.kirimSatu(t, validKR(strings.ToLower(idUpper), pBPJS.ID, kemarin), sA1); hDup.Status != "sudah" || hDup.Tautan != hBPJS.Tautan {
		t.Errorf("kiriman ulang huruf kecil = %+v, want sudah", hDup)
	}
	// KR valid pasien non-BPJS -> penjamin otomatis UMUM.
	hUmum := b.kirimSatu(t, validKR("30000000-0000-4000-8000-000000000002", pUmum.ID, b.now.Add(-time.Hour)), sA1)
	if hUmum.Status != "tersimpan" {
		t.Fatalf("KR Umum = %+v", hUmum)
	}
	vidUmum := strings.TrimPrefix(hUmum.Tautan, "/rme/poli/periksa/")
	if row, _ := b.lk.KunjunganByID(vidUmum); row.K.Penjamin != "UMUM" {
		t.Errorf("penjamin KR non-BPJS = %q, want UMUM", row.K.Penjamin)
	}

	// Ketiga cabang Jenis kunjungan: Sakit, CKG, Sehat (+ backdate).
	hSakit := b.kirimSatu(t, KirimanLuring{
		ID: "40000000-0000-4000-8000-000000000001", Jenis: JenisKunjungan, Pasien: pUmum.ID, Titik: titA1,
		Waktu: kemarin, Layanan: loket.LayananPengobatan, Penjamin: "UMUM", Keluhan: "Demam", Vital: map[string]string{"suhu": "38,2"},
	}, sA1)
	hCKG := b.kirimSatu(t, KirimanLuring{
		ID: "40000000-0000-4000-8000-000000000002", Jenis: JenisKunjungan, Pasien: pUmum.ID, Titik: titA1,
		Waktu: b.now.Add(-time.Hour), Layanan: loket.LayananCKG, Penjamin: "UMUM", Vital: map[string]string{"td_sis": "120", "td_dia": "80"},
	}, sA1)
	hSehat := b.kirimSatu(t, KirimanLuring{
		ID: "40000000-0000-4000-8000-000000000003", Jenis: JenisKunjungan, Pasien: pUmum.ID, Titik: titA1,
		Waktu: b.now.Add(-time.Hour), Layanan: loket.LayananSehatLain, Penjamin: "UMUM", Keluhan: "Konseling gizi", Vital: map[string]string{"bb": "62"},
	}, sA1)
	for nama, h := range map[string]HasilKirim{"Sakit": hSakit, "CKG": hCKG, "Sehat": hSehat} {
		if h.Status != "tersimpan" {
			t.Fatalf("kunjungan %s = %+v", nama, h)
		}
	}
	eSakit := b.rj.Get(strings.TrimPrefix(hSakit.Tautan, "/rme/poli/periksa/"))
	if eSakit.Fields["suhu"] != "38,2" || eSakit.Fields["keluhan_utama"] != "Demam" {
		t.Errorf("isian Sakit = %+v", eSakit.Fields)
	}
	eCKG := b.rj.Get(strings.TrimPrefix(hCKG.Tautan, "/rme/poli/periksa/"))
	if eCKG.Fields["td_sis"] != "120" {
		t.Errorf("isian CKG = %+v", eCKG.Fields)
	}
	eSehat := b.rj.Get(strings.TrimPrefix(hSehat.Tautan, "/rme/poli/periksa/"))
	if eSehat.Fields["catatan_sehat"] != "Konseling gizi" || eSehat.Fields["bb"] != "62" {
		t.Errorf("isian Sehat = %+v", eSehat.Fields)
	}

	jejak := b.semuaJejak(unitA)
	for _, want := range []string{"BACKDATE_ENTRY kunjungan rumah pustu", "BACKDATE_ENTRY kunjungan pustu"} {
		if !strings.Contains(jejak, want) {
			t.Errorf("jejak audit tidak memuat %q", want)
		}
	}
}

func TestSinkronIsolasiLintasDesa(t *testing.T) {
	b := siapkan(t, true)
	sA1 := sesiPustu("puA1", unitA, desaA1)
	sA2 := sesiPustu("puA2", unitA, desaA2)
	sB1 := sesiPustu("puB1", unitB, desaB1)

	pA1 := b.tambahWarga(t, "Warga A1 Isolasi", "Pulau Kaladan", "9999000000000301", "AKTIF", "1990-01-01")
	pA2 := b.tambahWarga(t, "Warga A2 Isolasi", "Mantangai Hilir", "9999000000000302", "AKTIF", "1990-01-01")
	pB1 := b.tambahWarga(t, "Warga B1 Isolasi", "Manusup", "9999000000000303", "AKTIF", "1990-01-01")

	const sharedID = "50000000-0000-4000-8000-000000000001"
	hA1 := b.kirimSatu(t, KirimanLuring{
		ID: sharedID, Jenis: JenisRumah, Pasien: pA1.ID, Titik: titA1, Waktu: b.now.Add(-time.Hour),
		Alasan: "TINDAK_KADER", Kelompok: []string{"DEWASA"}, Kegiatan: []string{"EDUKASI"},
		Hasil: "BELUM_AKSES", Tindak: "SELESAI",
	}, sA1)
	if hA1.Status != "tersimpan" {
		t.Fatalf("kiriman awal A1 = %+v", hA1)
	}

	// Unit B mengirim UUID yang sama: tidak boleh mengembalikan tautan milik Unit A.
	hB1 := b.kirimSatu(t, KirimanLuring{
		ID: sharedID, Jenis: JenisRumah, Pasien: pB1.ID, Titik: titB1, Waktu: b.now.Add(-time.Hour),
		Alasan: "TINDAK_KADER", Kelompok: []string{"DEWASA"}, Kegiatan: []string{"EDUKASI"},
		Hasil: "BELUM_AKSES", Tindak: "SELESAI",
	}, sB1)
	if hB1.Status == "sudah" || (hB1.Tautan != "" && hB1.Tautan == hA1.Tautan) {
		t.Errorf("Unit B mendapat tautan milik Unit A: %+v vs %+v", hB1, hA1)
	}

	// Desa A2 dalam unit yang sama mengirim UUID yang sama memakai pasien & titik A2 sendiri:
	// harus tersimpan terpisah tanpa membocorkan tautan Desa A1, dan idempoten per desa.
	t.Run("lintas_desa_unit_sama_uuid_sama", func(t *testing.T) {
		hA2 := b.kirimSatu(t, KirimanLuring{
			ID: sharedID, Jenis: JenisRumah, Pasien: pA2.ID, Titik: titA2, Waktu: b.now.Add(-time.Hour),
			Alasan: "TINDAK_KADER", Kelompok: []string{"DEWASA"}, Kegiatan: []string{"EDUKASI"},
			Hasil: "BELUM_AKSES", Tindak: "SELESAI",
		}, sA2)
		if hA2.Status != "tersimpan" || hA2.Tautan == "" || hA2.Tautan == hA1.Tautan {
			t.Fatalf("kiriman Desa A2 = %+v, want tersimpan dengan tautan berbeda dari A1 (%q)", hA2, hA1.Tautan)
		}
		if hA2Ulang := b.kirimSatu(t, KirimanLuring{
			ID: sharedID, Jenis: JenisRumah, Pasien: pA2.ID, Titik: titA2, Waktu: b.now.Add(-time.Hour),
			Alasan: "TINDAK_KADER", Kelompok: []string{"DEWASA"}, Kegiatan: []string{"EDUKASI"},
			Hasil: "BELUM_AKSES", Tindak: "SELESAI",
		}, sA2); hA2Ulang.Status != "sudah" || hA2Ulang.Tautan != hA2.Tautan {
			t.Errorf("kiriman ulang Desa A2 = %+v, want sudah dengan tautan %q", hA2Ulang, hA2.Tautan)
		}
		if hA1Ulang := b.kirimSatu(t, KirimanLuring{
			ID: sharedID, Jenis: JenisRumah, Pasien: pA1.ID, Titik: titA1, Waktu: b.now.Add(-time.Hour),
			Alasan: "TINDAK_KADER", Kelompok: []string{"DEWASA"}, Kegiatan: []string{"EDUKASI"},
			Hasil: "BELUM_AKSES", Tindak: "SELESAI",
		}, sA1); hA1Ulang.Status != "sudah" || hA1Ulang.Tautan != hA1.Tautan {
			t.Errorf("kiriman ulang Desa A1 = %+v, want sudah dengan tautan %q", hA1Ulang, hA1.Tautan)
		}
	})

	// Probing dari Desa A2 dengan UUID milik Desa A1 memakai pasien atau titik Desa A1:
	// harus langsung ditolak tanpa mengembalikan tautan.
	t.Run("probing_pasien_atau_titik_desa_lain", func(t *testing.T) {
		for _, c := range []struct {
			nama, pasien, titik string
		}{
			{"pasien dan titik A1", pA1.ID, titA1},
			{"pasien A2 dan titik A1", pA2.ID, titA1},
		} {
			h := b.kirimSatu(t, KirimanLuring{
				ID: sharedID, Jenis: JenisRumah, Pasien: c.pasien, Titik: c.titik, Waktu: b.now.Add(-time.Hour),
				Alasan: "TINDAK_KADER", Kelompok: []string{"DEWASA"}, Kegiatan: []string{"EDUKASI"},
				Hasil: "BELUM_AKSES", Tindak: "SELESAI",
			}, sA2)
			if h.Status != "ditolak" || h.Tautan != "" {
				t.Errorf("%s: got %+v, want ditolak tanpa tautan", c.nama, h)
			}
		}
	})
}

func TestKonkurensiPustu(t *testing.T) {
	b := siapkan(t, true)
	sA1 := sesiPustu("puA1", unitA, desaA1)
	kapA := sesi("kapA", "Kapus A", "kapus", unitA, "")
	p := b.tambahWarga(t, "Warga Konkurensi", "Pulau Kaladan", "9999000000000401", "AKTIF", "1990-01-01")

	// 12 kiriman sinkron paralel dengan client_mutation_id identik: tepat 1 tersimpan, 11 sudah.
	const n = 12
	const sameID = "60000000-0000-4000-8000-000000000001"
	hasil := make([]HasilKirim, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			hasil[idx] = b.kirimSatu(t, KirimanLuring{
				ID: sameID, Jenis: JenisRumah, Pasien: p.ID, Titik: titA1, Waktu: b.now.Add(-time.Hour),
				Alasan: "TINDAK_KADER", Kelompok: []string{"DEWASA"}, Kegiatan: []string{"EDUKASI"},
				Hasil: "BELUM_AKSES", Tindak: "SELESAI",
			}, sA1)
		}(i)
	}
	wg.Wait()

	simpan, sudah := 0, 0
	tautan := ""
	for _, h := range hasil {
		switch h.Status {
		case "tersimpan":
			simpan++
		case "sudah":
			sudah++
		default:
			t.Errorf("status tak terduga: %+v", h)
		}
		if tautan == "" {
			tautan = h.Tautan
		} else if h.Tautan != tautan {
			t.Errorf("tautan berbeda pada kiriman paralel: %q vs %q", h.Tautan, tautan)
		}
	}
	if simpan != 1 || sudah != n-1 {
		t.Fatalf("hasil paralel = tersimpan:%d sudah:%d, want 1 dan %d", simpan, sudah, n-1)
	}

	// Akses baca/tulis paralel pada seluruh endpoint utama untuk uji -race.
	var wg2 sync.WaitGroup
	warga := make([]loket.Pasien, 4)
	for i := range warga {
		warga[i] = b.tambahWarga(t, fmt.Sprintf("Warga Paralel %d", i), "Pulau Kaladan", fmt.Sprintf("99990000000005%02d", i), "AKTIF", "1992-01-01")
	}
	for i := 0; i < 4; i++ {
		wg2.Add(4)
		go func(idx int) {
			defer wg2.Done()
			w := b.get(t, "/rme/pustu", sA1)
			if w.Code != http.StatusOK {
				t.Errorf("beranda paralel %d = %d", idx, w.Code)
			}
		}(i)
		go func(idx int) {
			defer wg2.Done()
			_ = b.kirimSatu(t, KirimanLuring{
				ID: fmt.Sprintf("70000000-0000-4000-8000-%012d", idx+1), Jenis: JenisKunjungan, Pasien: warga[idx].ID,
				Titik: titA1, Waktu: b.now.Add(-time.Hour), Layanan: loket.LayananPengobatan, Penjamin: "UMUM",
			}, sA1)
		}(i)
		go func(idx int) {
			defer wg2.Done()
			for _, path := range []string{"/rme/pustu/luring/data.json", "/rme/pustu/mingguan", "/rme/pustu/pws", "/rme/pustu/rekap-kader"} {
				if w := b.get(t, path, sA1); w.Code != http.StatusOK {
					t.Errorf("%s paralel %d = %d", path, idx, w.Code)
				}
			}
		}(i)
		go func(idx int) {
			defer wg2.Done()
			if w := b.get(t, "/rme/laporan/jejaring", kapA); w.Code != http.StatusOK {
				t.Errorf("rekapUnit paralel %d = %d", idx, w.Code)
			}
		}(i)
	}
	wg2.Wait()
}
