package posyandu

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

func TestKunjunganRumahAlurDanIsolasi(t *testing.T) {
	b := siapkan(t)
	ctx := context.Background()
	sTanpa := sesiKader("k0", unitA, "")
	sA1 := sesiKader("kA1", unitA, posA1)
	sA2 := sesiKader("kA2", unitA, posA2)
	sB1 := sesiKader("kB1", unitB, posB1)

	// alamatSingkat
	for _, c := range []struct {
		p    loket.Pasien
		want string
	}{
		{loket.Pasien{Alamat: "RT 01", Desa: desaA1}, "RT 01, Desa Pulau Kaladan"},
		{loket.Pasien{Desa: desaA1}, "Desa Pulau Kaladan"},
		{loket.Pasien{Alamat: "RT 02"}, "RT 02"},
		{loket.Pasien{}, ""},
	} {
		if got := alamatSingkat(c.p); got != c.want {
			t.Errorf("alamatSingkat(%+v) = %q, want %q", c.p, got, c.want)
		}
	}

	// Siapkan sasaran: KR-RUJUK, KR-AJAK, KR-PANTAU, dan terlayani.
	pRujuk := b.tambahSasaran(t, "Balita Rujuk KR", "L", desaA1, "9999000000004001", "2025-12-01")
	pTerlayaniA := b.tambahSasaran(t, "Balita Terlayani A", "L", desaA1, "9999000000004002", "2025-12-01")
	pTerlayaniB := b.tambahSasaran(t, "Balita Terlayani B", "L", desaA1, "9999000000004003", "2025-12-01")
	pAjak := b.tambahSasaran(t, "Balita Ajak KR", "L", desaA1, "9999000000004004", "2025-12-01")
	pPantau := b.tambahSasaran(t, "Warga Pantau Pustu", "P", desaA1, "9999000000004005", "1990-01-01")
	pPantauBelum := b.tambahSasaran(t, "Warga Pantau Belum Selesai", "P", desaA1, "9999000000004006", "1990-01-01")
	pPantauLain := b.tambahSasaran(t, "Warga Pantau RTL Lain", "P", desaA1, "9999000000004007", "1990-01-01")
	pPantauDesa2 := b.tambahSasaran(t, "Warga Pantau Desa Lain", "P", desaA2, "9999000000004008", "1990-01-01")
	pUnitB := b.tambahSasaran(t, "Balita Unit B KR", "L", desaB1, "9999000000004009", "2025-12-01")

	rujuk := map[string]string{"bb": "5,5", "tb": "65", "cara_ukur": "Telentang"}
	normal := map[string]string{"bb": "9,6", "tb": "75,7", "cara_ukur": "Telentang"}
	kemarin := b.now.Add(-24 * time.Hour)
	bulanLalu := time.Date(2026, 11, 20, 2, 0, 0, 0, time.UTC)

	pelA := sA1.Pelaku(unitA)
	for i, x := range []struct {
		pid   string
		waktu time.Time
		isian map[string]string
	}{
		{pRujuk.ID, kemarin, rujuk},
		{pTerlayaniA.ID, kemarin, rujuk},
		{pTerlayaniB.ID, kemarin, rujuk},
		{pAjak.ID, bulanLalu, normal},
	} {
		if _, _, err := b.s.Simpan(ctx, Catatan{MutasiID: mutasiHex(10 + i), Unit: unitA, Posyandu: posA1, PasienID: x.pid, Kelompok: Balita, Waktu: x.waktu, Isian: x.isian}, "L", 12, pelA); err != nil {
			t.Fatal(err)
		}
	}

	// Kunjungan di Unit A menutup KR-RUJUK; kunjungan di Unit B tidak dianggap terlayani oleh Unit A.
	pelPustuA := audit.Pelaku{UserID: "puA", Peran: "nakes_pustu", FacilityID: unitA}
	pelPustuB := audit.Pelaku{UserID: "puB", Peran: "nakes_pustu", FacilityID: unitB}
	if _, err := b.lk.DaftarLayananJejaring(b.lk.UnitByID(unitA), kodeA1, pTerlayaniA.ID, titA1, "Bd. Uji", "UMUM", loket.LayananPengobatan, pelPustuA); err != nil {
		t.Fatal(err)
	}
	if _, err := b.lk.DaftarLayananJejaring(b.lk.UnitByID(unitB), "62.03.09.2001", pTerlayaniB.ID, "upk-6203092001-01", "Bd. Uji", "UMUM", loket.LayananPengobatan, pelPustuB); err != nil {
		t.Fatal(err)
	}

	// SumberPantau: hanya kunjungan Pustu selesai dengan RTLPemantauanLanjutan di desa Posyandu.
	catatPustu := func(kodeDesa, pid, tit, rtl string, selesai bool) {
		t.Helper()
		k, err := b.lk.DaftarLayananJejaring(b.lk.UnitByID(unitA), kodeDesa, pid, tit, "Bd. Uji", "UMUM", loket.LayananPengobatan, pelPustuA)
		if err != nil {
			t.Fatal(err)
		}
		if err := b.rj.Simpan(k.ID, "akhir", map[string]string{"rtl": rtl}, nil, pelPustuA); err != nil {
			t.Fatal(err)
		}
		if selesai {
			if err := b.lk.UbahStatus(k.ID, "DIPERIKSA", pelPustuA); err != nil {
				t.Fatal(err)
			}
			if err := b.rj.Selesai(k.ID, nil, pelPustuA); err != nil {
				t.Fatal(err)
			}
		}
	}
	catatPustu(kodeA1, pPantau.ID, titA1, rajal.RTLPemantauanLanjutan, true)
	catatPustu(kodeA1, pPantauBelum.ID, titA1, rajal.RTLPemantauanLanjutan, false)
	catatPustu(kodeA1, pPantauLain.ID, titA1, "Pulang dengan obat", true)
	catatPustu(kodeA2, pPantauDesa2.ID, titA2, rajal.RTLPemantauanLanjutan, true)
	// Posyandu tak dikenal -> nil
	if got := b.s.Pantau(unitA, "pos-tidak-ada", *b.now); got != nil {
		t.Errorf("SumberPantau pos tak ada = %+v, want nil", got)
	}

	// GET tanpa penugasan -> 303
	if w := b.get(t, "/rme/posyandu/kunjungan", sTanpa); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/posyandu" {
		t.Errorf("kunjungan tanpa posyandu = %d", w.Code)
	}

	w := b.get(t, "/rme/posyandu/kunjungan?ok=1&galat=UjiPesan", sA1)
	body := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(body, "Hasil kunjungan rumah tersimpan") || !strings.Contains(body, "UjiPesan") {
		t.Fatalf("GET kunjungan = %d", w.Code)
	}
	// Urutan prioritas: KR-RUJUK sebelum KR-PANTAU sebelum KR-AJAK.
	idxRujuk := strings.Index(body, pRujuk.Nama)
	idxPantau := strings.Index(body, pPantau.Nama)
	idxAjak := strings.Index(body, pAjak.Nama)
	if idxRujuk < 0 || idxPantau < 0 || idxAjak < 0 || idxRujuk >= idxPantau || idxPantau >= idxAjak {
		t.Errorf("urutan prioritas kunjungan rumah salah: rujuk=%d pantau=%d ajak=%d", idxRujuk, idxPantau, idxAjak)
	}
	if !strings.Contains(body, pTerlayaniB.Nama) {
		t.Error("pasien yang hanya berkunjung ke unit B seharusnya tetap di daftar unit A")
	}
	for _, tidak := range []string{pTerlayaniA.Nama, pPantauBelum.Nama, pPantauLain.Nama, pPantauDesa2.Nama, pRujuk.NIK, "Berat badan kurang", "Tuberkulosis"} {
		if strings.Contains(body, tidak) {
			t.Errorf("daftar kunjungan memuat %q yang tidak boleh tampil", tidak)
		}
	}
	if !strings.Contains(b.semuaJejak(unitA), "VIEW daftar kunjungan rumah posyandu") {
		t.Error("VIEW daftar kunjungan rumah harus tercatat di audit")
	}

	// POST validasi & isolasi
	for _, c := range []struct {
		nama, pid string
		form      url.Values
		s         auth.Session
		wantLoc   string
	}{
		{"tanpa posyandu", pRujuk.ID, url.Values{"client_mutation_id": {uuidUji(1)}, "kode": {TindakRujukKR}, "hasil": {"DITEMUI"}}, sTanpa, "/rme/posyandu"},
		{"pasien tidak ada", "P-NOPE", url.Values{"client_mutation_id": {uuidUji(2)}, "kode": {TindakRujukKR}, "hasil": {"DITEMUI"}}, sA1, "galat="},
		{"pasien unit lain", pUnitB.ID, url.Values{"client_mutation_id": {uuidUji(3)}, "kode": {TindakRujukKR}, "hasil": {"DITEMUI"}}, sA1, "galat="},
		{"mutasi tidak sah", pRujuk.ID, url.Values{"client_mutation_id": {"rusak"}, "kode": {TindakRujukKR}, "hasil": {"DITEMUI"}}, sA1, "galat="},
		{"hasil tidak sah", pRujuk.ID, url.Values{"client_mutation_id": {uuidUji(4)}, "kode": {TindakRujukKR}, "hasil": {"DIAGNOSIS"}}, sA1, "galat="},
		{"bukan di daftar", pTerlayaniA.ID, url.Values{"client_mutation_id": {uuidUji(5)}, "kode": {TindakRujukKR}, "hasil": {"DITEMUI"}}, sA1, "galat="},
		{"lintas posyandu unit sama", pRujuk.ID, url.Values{"client_mutation_id": {uuidUji(6)}, "kode": {TindakRujukKR}, "hasil": {"DITEMUI"}}, sA2, "galat="},
	} {
		w := b.postForm(t, "/rme/posyandu/kunjungan/"+c.pid, c.form, c.s)
		if w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), c.wantLoc) {
			t.Errorf("POST kunjungan %s = %d %q, want memuat %q", c.nama, w.Code, w.Header().Get("Location"), c.wantLoc)
		}
	}

	// Simpan TIDAK_DITEMUI -> tetap di daftar; kirim ulang -> idempoten; simpan PINDAH -> menutup.
	idTidak := uuidUji(20)
	if w := b.postForm(t, "/rme/posyandu/kunjungan/"+pRujuk.ID, url.Values{"client_mutation_id": {idTidak}, "kode": {TindakRujukKR}, "hasil": {"TIDAK_DITEMUI"}}, sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "ok=1") {
		t.Fatalf("simpan TIDAK_DITEMUI = %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := b.postForm(t, "/rme/posyandu/kunjungan/"+pRujuk.ID, url.Values{"client_mutation_id": {idTidak}, "kode": {TindakRujukKR}, "hasil": {"TIDAK_DITEMUI"}}, sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "ok=1") {
		t.Errorf("kiriman ulang TIDAK_DITEMUI = %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := b.postForm(t, "/rme/posyandu/kunjungan/"+pRujuk.ID, url.Values{"client_mutation_id": {uuidUji(21)}, "kode": {TindakRujukKR}, "hasil": {"PINDAH"}}, sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "ok=1") {
		t.Fatalf("simpan PINDAH = %d %q", w.Code, w.Header().Get("Location"))
	}
	if strings.Contains(b.get(t, "/rme/posyandu/kunjungan", sA1).Body.String(), pRujuk.Nama) {
		t.Error("sasaran PINDAH seharusnya keluar dari daftar")
	}

	// Error penyimpan kunjungan rumah -> redirect dengan pesan gangguan.
	stErr := &stubPenyimpan{errSimpanKR: errors.New("db mati")}
	if err := b.s.PakaiPenyimpan(ctx, stErr); err != nil {
		t.Fatal(err)
	}
	if w := b.postForm(t, "/rme/posyandu/kunjungan/"+pAjak.ID, url.Values{"client_mutation_id": {uuidUji(22)}, "kode": {TindakAjakKR}, "hasil": {"DITEMUI"}}, sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "gangguan") {
		t.Errorf("simpan KR error penyimpan = %d %q", w.Code, w.Header().Get("Location"))
	}
	stErr.errSimpanKR = nil

	// Isolasi client_mutation_id kunjungan rumah lintas Posyandu/Unit.
	t.Run("isolasi_mutasi_kunjungan_lintas_posyandu", func(t *testing.T) {
		sharedID := uuidUji(99)
		w1 := b.postForm(t, "/rme/posyandu/kunjungan/"+pAjak.ID, url.Values{"client_mutation_id": {sharedID}, "kode": {TindakAjakKR}, "hasil": {"DITEMUI"}}, sA1)
		if w1.Code != http.StatusSeeOther || !strings.Contains(w1.Header().Get("Location"), "ok=1") {
			t.Fatalf("simpan awal posA1 = %d %q", w1.Code, w1.Header().Get("Location"))
		}
		// Kiriman ulang sah oleh posA1 dengan sharedID (walau tindak lanjut sudah ditutup) tetap idempoten.
		w1Ulang := b.postForm(t, "/rme/posyandu/kunjungan/"+pAjak.ID, url.Values{"client_mutation_id": {sharedID}, "kode": {TindakAjakKR}, "hasil": {"DITEMUI"}}, sA1)
		if w1Ulang.Code != http.StatusSeeOther || !strings.Contains(w1Ulang.Header().Get("Location"), "ok=1") {
			t.Errorf("kiriman ulang sah posA1 = %d %q, want ok=1", w1Ulang.Code, w1Ulang.Header().Get("Location"))
		}
		// Kader posA2 mengirim sharedID untuk pasien yang tidak ada di daftar posA2 -> ErrBukanDaftar.
		w2 := b.postForm(t, "/rme/posyandu/kunjungan/"+pAjak.ID, url.Values{"client_mutation_id": {sharedID}, "kode": {TindakAjakKR}, "hasil": {"DITEMUI"}}, sA2)
		if w2.Code != http.StatusSeeOther || !strings.Contains(w2.Header().Get("Location"), "galat=") || strings.Contains(w2.Header().Get("Location"), "ok=1") {
			t.Errorf("posA2 luar daftar dengan sharedID = %d %q, want 303 ?galat=", w2.Code, w2.Header().Get("Location"))
		}
		// Siapkan sasaran yang ada di daftar posA2, lalu kirim sharedID milik posA1 -> ErrMutasi netral.
		pA2Rujuk := b.tambahSasaran(t, "Balita Pos A2 Daftar KR", "L", desaA2, "9999000000004010", "2025-12-01")
		if _, _, err := b.s.Simpan(ctx, Catatan{MutasiID: mutasiHex(199), Unit: unitA, Posyandu: posA2, PasienID: pA2Rujuk.ID, Kelompok: Balita, Waktu: kemarin, Isian: rujuk}, "L", 12, sA2.Pelaku(unitA)); err != nil {
			t.Fatal(err)
		}
		w2Daftar := b.postForm(t, "/rme/posyandu/kunjungan/"+pA2Rujuk.ID, url.Values{"client_mutation_id": {sharedID}, "kode": {TindakRujukKR}, "hasil": {"DITEMUI"}}, sA2)
		loc2, _ := url.QueryUnescape(w2Daftar.Header().Get("Location"))
		if w2Daftar.Code != http.StatusSeeOther || !strings.Contains(loc2, "galat=") || strings.Contains(loc2, "ok=1") {
			t.Errorf("posA2 di daftar dengan sharedID bentrok = %d %q, want 303 ?galat=", w2Daftar.Code, loc2)
		}
		if !strings.Contains(loc2, "Formulir tidak lengkap") {
			t.Errorf("pesan galat bentrok kunjungan tidak netral: %q", loc2)
		}
		if len(b.s.DaftarTindakLanjut(unitA, posA2, *b.now, b.h.terlayani(b.lk.UnitByID(unitA)))) == 0 {
			t.Error("sasaran posA2 seharusnya tetap terbuka di daftar")
		}
		// Kader unit B mengirim sharedID -> ditolak.
		wB := b.postForm(t, "/rme/posyandu/kunjungan/"+pAjak.ID, url.Values{"client_mutation_id": {sharedID}, "kode": {TindakAjakKR}, "hasil": {"DITEMUI"}}, sB1)
		if wB.Code != http.StatusSeeOther || !strings.Contains(wB.Header().Get("Location"), "galat=") || strings.Contains(wB.Header().Get("Location"), "ok=1") {
			t.Errorf("posB1 dengan sharedID = %d %q, want 303 ?galat=", wB.Code, wB.Header().Get("Location"))
		}
	})
}

func TestRekapMingguanAlurDanIsolasi(t *testing.T) {
	b := siapkan(t)
	sTanpa := sesiKader("k0", unitA, "")
	sA1 := sesiKader("kA1", unitA, posA1)
	sA2 := sesiKader("kA2", unitA, posA2)

	// LabelMinggu & PilihanMingguRekap
	ini := AwalMingguRekap(*b.now)
	if got := LabelMinggu(ini); got != "14/12/2026 – 20/12/2026" {
		t.Errorf("LabelMinggu = %q", got)
	}
	awal, pil := PilihanMingguRekap(ini.AddDate(0, 0, -14).Format("2006-01-02"), *b.now)
	if len(pil) != JendelaRekap || !awal.Equal(ini.AddDate(0, 0, -14)) {
		t.Errorf("PilihanMingguRekap valid = %v len=%d", awal, len(pil))
	}
	if fallback, _ := PilihanMingguRekap("2020-01-06", *b.now); !fallback.Equal(ini) {
		t.Errorf("PilihanMingguRekap terlalu lama = %v, want %v", fallback, ini)
	}
	if fallback, _ := PilihanMingguRekap("bukan-tanggal", *b.now); !fallback.Equal(ini) {
		t.Errorf("PilihanMingguRekap rusak = %v, want %v", fallback, ini)
	}

	// GET tanpa penugasan -> 303
	if w := b.get(t, "/rme/posyandu/rekap-mingguan", sTanpa); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/posyandu" {
		t.Errorf("rekapMingguan tanpa posyandu = %d", w.Code)
	}
	if w := b.get(t, "/rme/posyandu/rekap-mingguan?ok=1&galat=PesanRM", sA1); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "Rekap mingguan tersimpan") || !strings.Contains(w.Body.String(), "PesanRM") {
		t.Errorf("GET rekap-mingguan = %d", w.Code)
	}

	mingguStr := ini.Format("2006-01-02")
	for _, c := range []struct {
		nama string
		form url.Values
		s    auth.Session
		want string
	}{
		{"tanpa posyandu", url.Values{"minggu": {mingguStr}}, sTanpa, "/rme/posyandu"},
		{"tanggal rusak", url.Values{"client_mutation_id": {uuidUji(31)}, "minggu": {"rusak"}, "tidak_akses": {"0"}, "tidak_patuh": {"0"}, "tanda_bahaya": {"0"}, "gejala_tb_malaria": {"0"}}, sA1, "galat="},
		{"bukan Senin", url.Values{"client_mutation_id": {uuidUji(32)}, "minggu": {ini.AddDate(0, 0, 1).Format("2006-01-02")}, "tidak_akses": {"0"}, "tidak_patuh": {"0"}, "tanda_bahaya": {"0"}, "gejala_tb_malaria": {"0"}}, sA1, "galat="},
		{"minggu terlalu lama", url.Values{"client_mutation_id": {uuidUji(33)}, "minggu": {ini.AddDate(0, 0, -7*JendelaRekap).Format("2006-01-02")}, "tidak_akses": {"0"}, "tidak_patuh": {"0"}, "tanda_bahaya": {"0"}, "gejala_tb_malaria": {"0"}}, sA1, "galat="},
		{"jumlah bukan angka", url.Values{"client_mutation_id": {uuidUji(34)}, "minggu": {mingguStr}, "tidak_akses": {"abc"}, "tidak_patuh": {"0"}, "tanda_bahaya": {"0"}, "gejala_tb_malaria": {"0"}}, sA1, "galat="},
		{"jumlah negatif", url.Values{"client_mutation_id": {uuidUji(35)}, "minggu": {mingguStr}, "tidak_akses": {"-1"}, "tidak_patuh": {"0"}, "tanda_bahaya": {"0"}, "gejala_tb_malaria": {"0"}}, sA1, "galat="},
		{"jumlah > 999", url.Values{"client_mutation_id": {uuidUji(36)}, "minggu": {mingguStr}, "tidak_akses": {"0"}, "tidak_patuh": {"0"}, "tanda_bahaya": {"1000"}, "gejala_tb_malaria": {"0"}}, sA1, "galat="},
		{"mutasi rusak", url.Values{"client_mutation_id": {"rusak"}, "minggu": {mingguStr}, "tidak_akses": {"0"}, "tidak_patuh": {"0"}, "tanda_bahaya": {"0"}, "gejala_tb_malaria": {"0"}}, sA1, "galat="},
	} {
		w := b.postForm(t, "/rme/posyandu/rekap-mingguan", c.form, c.s)
		if w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), c.want) {
			t.Errorf("POST rekap %s = %d %q, want memuat %q", c.nama, w.Code, w.Header().Get("Location"), c.want)
		}
	}

	// Simpan sah, kirim ulang idempoten, koreksi angka terbaru, dan isolasi antar Posyandu.
	idRM := uuidUji(40)
	formSah := url.Values{
		"client_mutation_id": {idRM}, "minggu": {mingguStr},
		"tidak_akses": {"2"}, "tidak_patuh": {"1"}, "tanda_bahaya": {"0"}, "gejala_tb_malaria": {"3"},
	}
	if w := b.postForm(t, "/rme/posyandu/rekap-mingguan", formSah, sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "ok=1") {
		t.Fatalf("simpan rekap sah = %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := b.postForm(t, "/rme/posyandu/rekap-mingguan", formSah, sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "ok=1") {
		t.Errorf("kirim ulang rekap = %d %q", w.Code, w.Header().Get("Location"))
	}
	*b.now = b.now.Add(time.Hour)
	formKoreksi := url.Values{
		"client_mutation_id": {uuidUji(41)}, "minggu": {mingguStr},
		"tidak_akses": {"5"}, "tidak_patuh": {"1"}, "tanda_bahaya": {"0"}, "gejala_tb_malaria": {"2"},
	}
	if w := b.postForm(t, "/rme/posyandu/rekap-mingguan", formKoreksi, sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "ok=1") {
		t.Fatalf("koreksi rekap = %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := b.get(t, "/rme/posyandu/rekap-mingguan?minggu="+mingguStr, sA1); !strings.Contains(w.Body.String(), "Sudah dilapor") || !strings.Contains(w.Body.String(), `value="5"`) {
		t.Error("rekap terbaru posA1 tidak tampil")
	}
	if w := b.get(t, "/rme/posyandu/rekap-mingguan?minggu="+mingguStr, sA2); strings.Contains(w.Body.String(), "Sudah dilapor") {
		t.Error("rekap posA1 bocor ke posA2")
	}

	// Error penyimpan -> redirect pesan gangguan.
	stErr := &stubPenyimpan{errSimpanRM: errors.New("db mati")}
	if err := b.s.PakaiPenyimpan(context.Background(), stErr); err != nil {
		t.Fatal(err)
	}
	formErr := url.Values{
		"client_mutation_id": {uuidUji(42)}, "minggu": {mingguStr},
		"tidak_akses": {"1"}, "tidak_patuh": {"0"}, "tanda_bahaya": {"0"}, "gejala_tb_malaria": {"0"},
	}
	if w := b.postForm(t, "/rme/posyandu/rekap-mingguan", formErr, sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "gangguan") {
		t.Errorf("simpan rekap error penyimpan = %d %q", w.Code, w.Header().Get("Location"))
	}
	stErr.errSimpanRM = nil

	// Isolasi client_mutation_id rekap mingguan lintas Posyandu/Unit dan validasi minggu sebelum lookup mutasi.
	t.Run("isolasi_mutasi_rekap_lintas_posyandu", func(t *testing.T) {
		sB1 := sesiKader("kB1", unitB, posB1)
		sharedID := uuidUji(98)
		w1 := b.postForm(t, "/rme/posyandu/rekap-mingguan", url.Values{
			"client_mutation_id": {sharedID}, "minggu": {mingguStr},
			"tidak_akses": {"7"}, "tidak_patuh": {"0"}, "tanda_bahaya": {"0"}, "gejala_tb_malaria": {"0"},
		}, sA1)
		if w1.Code != http.StatusSeeOther || !strings.Contains(w1.Header().Get("Location"), "ok=1") {
			t.Fatalf("simpan rekap posA1 = %d %q", w1.Code, w1.Header().Get("Location"))
		}
		// Kiriman ulang sah oleh pemilik posA1 tetap idempoten.
		w1Ulang := b.postForm(t, "/rme/posyandu/rekap-mingguan", url.Values{
			"client_mutation_id": {sharedID}, "minggu": {mingguStr},
			"tidak_akses": {"7"}, "tidak_patuh": {"0"}, "tanda_bahaya": {"0"}, "gejala_tb_malaria": {"0"},
		}, sA1)
		if w1Ulang.Code != http.StatusSeeOther || !strings.Contains(w1Ulang.Header().Get("Location"), "ok=1") {
			t.Errorf("kiriman ulang sah posA1 = %d %q, want ok=1", w1Ulang.Code, w1Ulang.Header().Get("Location"))
		}
		// posA2 dan unitB dengan sharedID ditolak aman dengan pesan netral.
		for _, c := range []struct {
			nama string
			s    auth.Session
		}{
			{"posA2", sA2},
			{"unitB", sB1},
		} {
			w := b.postForm(t, "/rme/posyandu/rekap-mingguan", url.Values{
				"client_mutation_id": {sharedID}, "minggu": {mingguStr},
				"tidak_akses": {"9"}, "tidak_patuh": {"0"}, "tanda_bahaya": {"0"}, "gejala_tb_malaria": {"0"},
			}, c.s)
			loc, _ := url.QueryUnescape(w.Header().Get("Location"))
			if w.Code != http.StatusSeeOther || !strings.Contains(loc, "galat=") || strings.Contains(loc, "ok=1") {
				t.Errorf("%s dengan sharedID = %d %q, want 303 ?galat=", c.nama, w.Code, loc)
			}
			if !strings.Contains(loc, "Formulir tidak lengkap") {
				t.Errorf("%s pesan galat bentrok rekap tidak netral: %q", c.nama, loc)
			}
			if _, ada := b.s.RekapTerakhir(c.s.Aktif.FacilityID, c.s.Aktif.Posyandu, ini); ada {
				t.Errorf("%s seharusnya tidak menyimpan rekap bentrok", c.nama)
			}
		}
		// Minggu tidak sah tetap mengembalikan ErrMingguRekap walau sharedID sudah ada.
		mingguLama := ini.AddDate(0, 0, -7*JendelaRekap).Format("2006-01-02")
		for _, c := range []struct {
			nama string
			s    auth.Session
		}{
			{"posA1", sA1},
			{"posA2", sA2},
		} {
			w := b.postForm(t, "/rme/posyandu/rekap-mingguan", url.Values{
				"client_mutation_id": {sharedID}, "minggu": {mingguLama},
				"tidak_akses": {"0"}, "tidak_patuh": {"0"}, "tanda_bahaya": {"0"}, "gejala_tb_malaria": {"0"},
			}, c.s)
			loc, _ := url.QueryUnescape(w.Header().Get("Location"))
			if w.Code != http.StatusSeeOther || !strings.Contains(loc, "empat minggu terakhir") {
				t.Errorf("%s minggu tidak sah dengan sharedID = %d %q, want ErrMingguRekap", c.nama, w.Code, loc)
			}
		}
	})
}
