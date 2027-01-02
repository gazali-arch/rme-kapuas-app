package posyandu

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

func (b bengkel) kirimJSON(t *testing.T, body string, s auth.Session) (int, string) {
	t.Helper()
	w := b.do(t, http.MethodPost, "/rme/posyandu/sinkron", strings.NewReader(body), "application/json", s)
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
	b := siapkan(t)
	sTanpa := sesiKader("k0", unitA, "")
	sA1 := sesiKader("kA1", unitA, posA1)

	w := b.get(t, "/rme/posyandu/luring", sA1)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `id="luring"`) || !strings.Contains(w.Body.String(), `data-pengguna="kA1"`) || !strings.Contains(w.Body.String(), `data-idle-ms="0"`) {
		t.Fatalf("halaman luring valid = %d", w.Code)
	}
	if w := b.get(t, "/rme/posyandu/luring", sTanpa); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "belum ditugaskan ke Posyandu") {
		t.Errorf("halaman luring tanpa penugasan = %d", w.Code)
	}

	b.h.Aset = nil
	if w := b.get(t, "/rme/posyandu/sw.js", sA1); w.Code != http.StatusNotFound {
		t.Errorf("sw Aset nil = %d, want 404", w.Code)
	}
	b.h.Aset = fstest.MapFS{}
	if w := b.get(t, "/rme/posyandu/sw.js", sA1); w.Code != http.StatusInternalServerError {
		t.Errorf("sw tanpa berkas = %d, want 500", w.Code)
	}
	b.h.Aset = rmekapuas.Assets
	wSW := b.get(t, "/rme/posyandu/sw.js", sA1)
	if wSW.Code != http.StatusOK || !strings.HasPrefix(wSW.Header().Get("Content-Type"), "text/javascript") || wSW.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("sw sah = %d ct=%q cc=%q", wSW.Code, wSW.Header().Get("Content-Type"), wSW.Header().Get("Cache-Control"))
	}
}

func TestDataLuringPrivasiDanIsolasi(t *testing.T) {
	b := siapkan(t)
	sTanpa := sesiKader("k0", unitA, "")
	sSalah := sesiKader("kX", unitB, posA1)
	sA1 := sesiKader("kA1", unitA, posA1)

	if w := b.get(t, "/rme/posyandu/luring/data.json", sTanpa); w.Code != http.StatusForbidden {
		t.Errorf("dataLuring tanpa posyandu = %d, want 403", w.Code)
	}
	if w := b.get(t, "/rme/posyandu/luring/data.json", sSalah); w.Code != http.StatusForbidden {
		t.Errorf("dataLuring posyandu unit lain = %d, want 403", w.Code)
	}

	pDesa1 := b.tambahSasaran(t, "Balita Desa Sendiri", "L", desaA1, "9999000000006001", "2025-12-01")
	pDesa2Pernah := b.tambahSasaran(t, "Balita Desa Lain Pernah", "P", desaA2, "9999000000006002", "2025-12-01")
	pDesa2Belum := b.tambahSasaran(t, "Balita Desa Lain Belum", "P", desaA2, "9999000000006003", "2025-12-01")
	pUnitB := b.tambahSasaran(t, "Balita Unit B Luring", "L", desaB1, "9999000000006004", "2025-12-01")
	pDewasaL := b.tambahSasaran(t, "Dewasa Laki Tidak Cocok", "L", desaA1, "9999000000006005", "1996-01-01")
	pTanpaTgl := b.tambahSasaran(t, "Warga Tanpa Tgl Lahir", "P", desaA1, "9999000000006006", "")

	// Catat pDesa1 (rujuk -> masuk kunjungan rumah) dan pDesa2Pernah di posA1.
	ctx := context.Background()
	pel := sA1.Pelaku(unitA)
	if _, _, err := b.s.Simpan(ctx, Catatan{MutasiID: mutasiHex(60), Unit: unitA, Posyandu: posA1, PasienID: pDesa1.ID, Kelompok: Balita, Waktu: b.now.Add(-24 * time.Hour), Isian: map[string]string{"bb": "5,5", "tb": "65", "cara_ukur": "Telentang"}}, "L", 12, pel); err != nil {
		t.Fatal(err)
	}
	if _, _, err := b.s.Simpan(ctx, Catatan{MutasiID: mutasiHex(61), Unit: unitA, Posyandu: posA1, PasienID: pDesa2Pernah.ID, Kelompok: Balita, Waktu: b.now.Add(-48 * time.Hour), Isian: map[string]string{"bb": "10"}}, "P", 12, pel); err != nil {
		t.Fatal(err)
	}

	w := b.get(t, "/rme/posyandu/luring/data.json", sA1)
	body := w.Body.String()
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("dataLuring sah = %d cc=%q", w.Code, w.Header().Get("Cache-Control"))
	}
	var data DataLuring
	if err := json.Unmarshal([]byte(body), &data); err != nil {
		t.Fatalf("decode DataLuring: %v", err)
	}
	if data.PosyanduID != posA1 || data.Pengguna != sA1.UserID || data.Kedaluwarsa.Sub(data.Dibuat) != MasaDaftar {
		t.Errorf("metadata DataLuring = %+v", data)
	}
	if len(data.Kelompok) != 4 {
		t.Errorf("jumlah kelompok DataLuring = %d, want 4", len(data.Kelompok))
	}

	ada := map[string]bool{}
	for _, s := range data.Sasaran {
		ada[s.Nama] = true
	}
	for _, want := range []string{pDesa1.Nama, pDesa2Pernah.Nama} {
		if !ada[want] {
			t.Errorf("dataLuring seharusnya memuat %q", want)
		}
	}
	for _, larang := range []string{pDesa2Belum.Nama, pUnitB.Nama, pDewasaL.Nama, pTanpaTgl.Nama} {
		if ada[larang] {
			t.Errorf("dataLuring tidak boleh memuat %q", larang)
		}
	}

	// Privasi PII: kolom minimum saja, tanpa NIK/telepon/no_bpjs/diagnosis.
	for _, rahasia := range []string{pDesa1.NIK, pDesa2Pernah.NIK, `"nik"`, `"telepon"`, `"no_bpjs"`, "Perlu dirujuk", "Berat badan kurang", "Tuberkulosis"} {
		if strings.Contains(body, rahasia) {
			t.Errorf("dataLuring bocor memuat %q", rahasia)
		}
	}
	var rawMap struct {
		Sasaran   []map[string]any `json:"sasaran"`
		Kunjungan []map[string]any `json:"kunjungan"`
	}
	if err := json.Unmarshal([]byte(body), &rawMap); err != nil {
		t.Fatal(err)
	}
	for _, s := range rawMap.Sasaran {
		for k := range s {
			if k != "id" && k != "nama" && k != "jk" && k != "umur" && k != "kelompok" {
				t.Errorf("sasaran luring memuat kolom berlebih %q", k)
			}
		}
	}
	for _, kr := range rawMap.Kunjungan {
		for k := range kr {
			if k != "nama" && k != "alamat" && k != "tindakan" {
				t.Errorf("kunjungan luring memuat kolom berlebih %q", k)
			}
		}
	}
	if len(data.Kunjungan) != 1 || data.Kunjungan[0].Nama != pDesa1.Nama {
		t.Errorf("daftar kunjungan luring = %+v", data.Kunjungan)
	}
	if !strings.Contains(b.semuaJejak(unitA), "EXPORT_DATA daftar sasaran luring posyandu") {
		t.Error("EXPORT_DATA dataLuring harus tercatat di audit")
	}
}

func TestSinkronValidasiIdempotensiDanBackdate(t *testing.T) {
	b := siapkan(t)
	sTanpa := sesiKader("k0", unitA, "")
	sA1 := sesiKader("kA1", unitA, posA1)

	if w := b.do(t, http.MethodPost, "/rme/posyandu/sinkron", strings.NewReader(`{"catatan":[]}`), "application/json", sTanpa); w.Code != http.StatusForbidden {
		t.Errorf("sinkron tanpa posyandu = %d, want 403", w.Code)
	}
	if w := b.postForm(t, "/rme/posyandu/sinkron", url.Values{"catatan": {"[]"}}, sA1); w.Code != http.StatusUnsupportedMediaType {
		t.Errorf("sinkron form-urlencoded = %d, want 415", w.Code)
	}
	if code, _ := b.kirimJSON(t, "bukan json", sA1); code != http.StatusBadRequest {
		t.Errorf("sinkron JSON rusak = %d, want 400", code)
	}
	banyak := make([]KirimanLuring, maksKirim+1)
	for i := range banyak {
		banyak[i] = KirimanLuring{ID: uuidUji(i + 1)}
	}
	rawBanyak, err := json.Marshal(map[string]any{"catatan": banyak})
	if err != nil {
		t.Fatal(err)
	}
	if code, _ := b.kirimJSON(t, string(rawBanyak), sA1); code != http.StatusBadRequest {
		t.Errorf("sinkron >100 item = %d, want 400", code)
	}
	if code, _ := b.kirimJSON(t, `{"catatan":[{"kelompok":"`+strings.Repeat("a", maksBodyKirim)+`"}]}`, sA1); code != http.StatusBadRequest {
		t.Errorf("sinkron body >256KiB = %d, want 400", code)
	}
	if code, body := b.kirimJSON(t, `{"catatan":[]}`, sA1); code != http.StatusOK || !strings.Contains(body, `"hasil":[]`) {
		t.Errorf("sinkron kosong = %d %s", code, body)
	}

	pA := b.tambahSasaran(t, "Balita Sinkron A", "L", desaA1, "9999000000006101", "2025-12-01")
	pB := b.tambahSasaran(t, "Balita Sinkron B", "L", desaB1, "9999000000006102", "2025-12-01")
	pTanpaTgl := b.tambahSasaran(t, "Tanpa Tgl Sinkron", "L", desaA1, "9999000000006103", "")

	for _, c := range []struct {
		nama string
		item KirimanLuring
	}{
		{"UUID tak sah", KirimanLuring{ID: "rusak", Pasien: pA.ID, Kelompok: Balita, Waktu: b.now.Add(-time.Hour), Isian: map[string]string{"bb": "10"}}},
		{"kelompok tak ada", KirimanLuring{ID: uuidUji(201), Pasien: pA.ID, Kelompok: "SALAH", Waktu: b.now.Add(-time.Hour), Isian: map[string]string{"bb": "10"}}},
		{"pasien tak ada", KirimanLuring{ID: uuidUji(202), Pasien: "P-NOPE", Kelompok: Balita, Waktu: b.now.Add(-time.Hour), Isian: map[string]string{"bb": "10"}}},
		{"pasien unit lain", KirimanLuring{ID: uuidUji(203), Pasien: pB.ID, Kelompok: Balita, Waktu: b.now.Add(-time.Hour), Isian: map[string]string{"bb": "10"}}},
		{"waktu nol", KirimanLuring{ID: uuidUji(204), Pasien: pA.ID, Kelompok: Balita, Isian: map[string]string{"bb": "10"}}},
		{"waktu masa depan", KirimanLuring{ID: uuidUji(205), Pasien: pA.ID, Kelompok: Balita, Waktu: b.now.Add(maksMaju + time.Minute), Isian: map[string]string{"bb": "10"}}},
		{"waktu > 31 hari", KirimanLuring{ID: uuidUji(206), Pasien: pA.ID, Kelompok: Balita, Waktu: b.now.Add(-MaksMundur - time.Hour), Isian: map[string]string{"bb": "10"}}},
		{"kelompok tak cocok umur", KirimanLuring{ID: uuidUji(207), Pasien: pA.ID, Kelompok: Lansia, Waktu: b.now.Add(-time.Hour), Isian: map[string]string{"bb": "50"}}},
		{"pasien tanpa tgl lahir", KirimanLuring{ID: uuidUji(208), Pasien: pTanpaTgl.ID, Kelompok: Balita, Waktu: b.now.Add(-time.Hour), Isian: map[string]string{"bb": "10"}}},
		{"isian tidak valid", KirimanLuring{ID: uuidUji(209), Pasien: pA.ID, Kelompok: Balita, Waktu: b.now.Add(-time.Hour), Isian: map[string]string{"bb": "99"}}},
	} {
		if h := b.kirimSatu(t, c.item, sA1); h.Status != "ditolak" {
			t.Errorf("%s: got %+v, want ditolak", c.nama, h)
		}
	}

	// UUID huruf besar dinormalisasi, idempoten, dan catatan kemarin mencatat BACKDATE_ENTRY.
	idUpper := "30000000-0000-4000-8000-0000000000AB"
	itemBackdate := KirimanLuring{
		ID: idUpper, Pasien: pA.ID, Kelompok: Balita, Waktu: b.now.Add(-48 * time.Hour),
		Isian: map[string]string{"bb": "8,0", "tb": "75", "cara_ukur": "Telentang"},
	}
	h1 := b.kirimSatu(t, itemBackdate, sA1)
	if h1.Status != "tersimpan" || !h1.Rujuk || h1.ID != strings.ToLower(idUpper) || !strings.HasPrefix(h1.Hasil, "/rme/posyandu/hasil/PSY-") {
		t.Fatalf("sinkron backdate = %+v", h1)
	}
	itemBackdate.ID = strings.ToLower(idUpper)
	h2 := b.kirimSatu(t, itemBackdate, sA1)
	if h2.Status != "sudah" || h2.Hasil != h1.Hasil || h2.Rujuk != h1.Rujuk {
		t.Errorf("kirim ulang luring = %+v, want sudah %+v", h2, h1)
	}
	if !strings.Contains(b.semuaJejak(unitA), "BACKDATE_ENTRY catatan posyandu") {
		t.Error("catatan luring bertanggal kemarin harus mencatat BACKDATE_ENTRY")
	}

	// Error penyimpan -> status "gagal" (bukan "ditolak", agar tetap disimpan di antrean HP).
	stErr := &stubPenyimpan{errSimpanCat: errors.New("db mati")}
	if err := b.s.PakaiPenyimpan(context.Background(), stErr); err != nil {
		t.Fatal(err)
	}
	hGagal := b.kirimSatu(t, KirimanLuring{
		ID: uuidUji(220), Pasien: pA.ID, Kelompok: Balita, Waktu: b.now.Add(-time.Hour),
		Isian: map[string]string{"bb": "10"},
	}, sA1)
	if hGagal.Status != "gagal" {
		t.Errorf("sinkron error penyimpan = %+v, want gagal", hGagal)
	}
}

func TestSinkronIsolasiLintasPosyandu(t *testing.T) {
	b := siapkan(t)
	sA1 := sesiKader("kA1", unitA, posA1)
	sA2 := sesiKader("kA2", unitA, posA2)
	sB1 := sesiKader("kB1", unitB, posB1)

	pA1 := b.tambahSasaran(t, "Balita Pos A1 Rujuk", "L", desaA1, "9999000000006201", "2025-12-01")
	pA2 := b.tambahSasaran(t, "Balita Pos A2 Normal", "L", desaA2, "9999000000006202", "2025-12-01")
	pB1 := b.tambahSasaran(t, "Balita Unit B Normal", "L", desaB1, "9999000000006203", "2025-12-01")

	// Probing pasien unit B oleh kader unit A -> ditolak.
	if h := b.kirimSatu(t, KirimanLuring{
		ID: uuidUji(301), Pasien: pB1.ID, Kelompok: Balita, Waktu: b.now.Add(-time.Hour),
		Isian: map[string]string{"bb": "10"},
	}, sA1); h.Status != "ditolak" {
		t.Errorf("probing pasien unit B = %+v, want ditolak", h)
	}

	// Isolasi client_mutation_id lintas Posyandu dan lintas Puskesmas: tolak aman dengan pesan netral.
	t.Run("tolak_mutasi_lintas_posyandu_dan_unit", func(t *testing.T) {
		sharedID := "50000000-0000-4000-8000-000000000099"
		hA1 := b.kirimSatu(t, KirimanLuring{
			ID: sharedID, Pasien: pA1.ID, Kelompok: Balita, Waktu: b.now.Add(-time.Hour),
			Isian: map[string]string{"bb": "5,5", "tb": "65", "cara_ukur": "Telentang"}, // Rujuk == true
		}, sA1)
		if hA1.Status != "tersimpan" || !hA1.Rujuk {
			t.Fatalf("simpan awal posA1 = %+v", hA1)
		}
		for _, c := range []struct {
			nama   string
			pasien string
			s      auth.Session
		}{
			{"posA2", pA2.ID, sA2},
			{"unitB", pB1.ID, sB1},
		} {
			h := b.kirimSatu(t, KirimanLuring{
				ID: sharedID, Pasien: c.pasien, Kelompok: Balita, Waktu: b.now.Add(-time.Hour),
				Isian: map[string]string{"bb": "10,0", "tb": "76", "cara_ukur": "Telentang"},
			}, c.s)
			if h.Status != "ditolak" || h.Rujuk || h.Hasil != "" {
				t.Errorf("%s menerima respons tidak terisolasi: %+v", c.nama, h)
			}
			low := strings.ToLower(h.Pesan)
			for _, bocor := range []string{posA1, unitA, "posyandu lain", "unit lain", "puskesmas lain"} {
				if strings.Contains(low, strings.ToLower(bocor)) {
					t.Errorf("%s pesan galat tidak netral (memuat %q): %q", c.nama, bocor, h.Pesan)
				}
			}
			if got := b.s.Antara(c.s.Aktif.FacilityID, c.s.Aktif.Posyandu, b.now.Add(-24*time.Hour), b.now.Add(time.Hour)); len(got) != 0 {
				t.Errorf("%s seharusnya tidak menyimpan catatan bentrok: %+v", c.nama, got)
			}
		}
		// Kiriman ulang sah oleh pemilik posA1 tetap idempoten.
		hA1Ulang := b.kirimSatu(t, KirimanLuring{
			ID: sharedID, Pasien: pA1.ID, Kelompok: Balita, Waktu: b.now.Add(-time.Hour),
			Isian: map[string]string{"bb": "5,5", "tb": "65", "cara_ukur": "Telentang"},
		}, sA1)
		if hA1Ulang.Status != "sudah" || !hA1Ulang.Rujuk || hA1Ulang.Hasil != hA1.Hasil {
			t.Errorf("kiriman ulang sah posA1 = %+v, want sudah dengan tautan %q", hA1Ulang, hA1.Hasil)
		}
	})
}

func TestKonkurensiPosyandu(t *testing.T) {
	b := siapkan(t)
	sA1 := sesiKader("kA1", unitA, posA1)
	kapA := sesiPeran("kapA", "kapus", unitA)
	p := b.tambahSasaran(t, "Balita Konkurensi", "L", desaA1, "9999000000006301", "2025-12-01")

	// 12 kiriman paralel identik: tepat 1 tersimpan, 11 sudah, semua mengembalikan tautan hasil sama.
	const n = 12
	const sameID = "60000000-0000-4000-8000-000000000001"
	hasil := make([]HasilKirim, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			hasil[idx] = b.kirimSatu(t, KirimanLuring{
				ID: sameID, Pasien: p.ID, Kelompok: Balita, Waktu: b.now.Add(-time.Hour),
				Isian: map[string]string{"bb": "10,0", "tb": "76", "cara_ukur": "Telentang"},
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
			tautan = h.Hasil
		} else if h.Hasil != tautan {
			t.Errorf("tautan berbeda pada kiriman paralel: %q vs %q", h.Hasil, tautan)
		}
	}
	if simpan != 1 || sudah != n-1 {
		t.Fatalf("hasil paralel = tersimpan:%d sudah:%d, want 1 dan %d", simpan, sudah, n-1)
	}

	// Siapkan berkas Excel untuk uji unggah+simpan paralel.
	tgl := b.now.In(loketWIB).AddDate(0, 0, -2).Format("02/01/2006")
	xlsx := buatXLSX(t, b.s.M, Balita, []map[string]string{
		{KolomSasaran: p.NIK, KolomTanggal: tgl, "Berat badan (kg)": "10,2"},
	})
	mingguStr := AwalMingguRekap(*b.now).Format("2006-01-02")

	var wg2 sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg2.Add(5)
		go func(idx int) {
			defer wg2.Done()
			for _, path := range []string{"/rme/posyandu", "/rme/posyandu/luring/data.json", "/rme/posyandu/cadangan.json", "/rme/posyandu/kunjungan", "/rme/posyandu/rekap-mingguan"} {
				if w := b.get(t, path, sA1); w.Code != http.StatusOK {
					t.Errorf("GET %s paralel %d = %d", path, idx, w.Code)
				}
			}
		}(i)
		go func(idx int) {
			defer wg2.Done()
			if w := b.get(t, "/rme/laporan/posyandu", kapA); w.Code != http.StatusOK {
				t.Errorf("rekap paralel %d = %d", idx, w.Code)
			}
		}(i)
		go func(idx int) {
			defer wg2.Done()
			_ = b.kirimSatu(t, KirimanLuring{
				ID: fmt.Sprintf("70000000-0000-4000-8000-%012d", idx+1), Pasien: p.ID, Kelompok: Balita,
				Waktu: b.now.Add(-time.Duration(idx+1) * time.Minute), Isian: map[string]string{"bb": "10,1"},
			}, sA1)
		}(i)
		go func(idx int) {
			defer wg2.Done()
			w := b.postForm(t, "/rme/posyandu/rekap-mingguan", url.Values{
				"client_mutation_id": {fmt.Sprintf("71000000-0000-4000-8000-%012d", idx+1)}, "minggu": {mingguStr},
				"tidak_akses": {"1"}, "tidak_patuh": {"0"}, "tanda_bahaya": {"0"}, "gejala_tb_malaria": {"0"},
			}, sA1)
			if w.Code != http.StatusSeeOther {
				t.Errorf("rekap-mingguan paralel %d = %d", idx, w.Code)
			}
		}(i)
		go func(idx int) {
			defer wg2.Done()
			w := b.unggahImpor(t, Balita, "paralel.xlsx", xlsx, sA1)
			if w.Code != http.StatusOK {
				t.Errorf("unggah impor paralel %d = %d", idx, w.Code)
				return
			}
			if m := reTokenImpor.FindStringSubmatch(w.Body.String()); m != nil {
				if ws := b.postForm(t, "/rme/posyandu/impor/simpan", url.Values{"token": {m[1]}}, sA1); ws.Code != http.StatusSeeOther {
					t.Errorf("simpan impor paralel %d = %d", idx, ws.Code)
				}
			}
		}(i)
	}
	wg2.Wait()
}
