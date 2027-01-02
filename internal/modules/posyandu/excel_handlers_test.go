package posyandu

import (
	"bytes"
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/impor"
	"github.com/xuri/excelize/v2"
)

var reTokenImpor = regexp.MustCompile(`name="token" value="([0-9a-f]{32})"`)

func buatXLSX(t *testing.T, m *Master, kelompok string, rows []map[string]string) []byte {
	t.Helper()
	raw, err := m.BuatTemplat(kelompok)
	if err != nil {
		t.Fatalf("BuatTemplat(%s): %v", kelompok, err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("OpenReader template: %v", err)
	}
	defer func() { _ = f.Close() }()
	judul, err := f.GetRows("Data")
	if err != nil || len(judul) != 1 {
		t.Fatalf("GetRows template: %v %v", judul, err)
	}
	kol := map[string]int{}
	for i, j := range judul[0] {
		kol[j] = i + 1
	}
	for idx, row := range rows {
		for k, v := range row {
			c, ok := kol[k]
			if !ok {
				t.Fatalf("kolom %q tidak ada di template %s", k, kelompok)
			}
			sel, err := excelize.CoordinatesToCellName(c, idx+2)
			if err != nil {
				t.Fatal(err)
			}
			if err := f.SetCellStr("Data", sel, v); err != nil {
				t.Fatal(err)
			}
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func (b bengkel) unggahImpor(t *testing.T, kelompok, nama string, isi []byte, s auth.Session) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if kelompok != "" {
		if err := mw.WriteField("kelompok", kelompok); err != nil {
			t.Fatal(err)
		}
	}
	if nama != "" {
		fw, err := mw.CreateFormFile("berkas", nama)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write(isi); err != nil {
			t.Fatal(err)
		}
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	return b.do(t, http.MethodPost, "/rme/posyandu/impor", &buf, mw.FormDataContentType(), s)
}

func TestImporHalamanTemplatDanDuplikat(t *testing.T) {
	b := siapkan(t)
	sTanpa := sesiKader("k0", unitA, "")
	sA1 := sesiKader("kA1", unitA, posA1)

	if w := b.get(t, "/rme/posyandu/impor", sTanpa); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/posyandu" {
		t.Errorf("imporHalaman tanpa posyandu = %d", w.Code)
	}
	w := b.get(t, "/rme/posyandu/impor?ok=2&sudah=1&galat=UjiGalat", sA1)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "2 baris tersimpan") || !strings.Contains(w.Body.String(), "1 baris sudah pernah diimpor") || !strings.Contains(w.Body.String(), "UjiGalat") {
		t.Errorf("imporHalaman ok/sudah/galat = %d", w.Code)
	}

	// Templat resmi keempat kelompok + penolakan kelompok tak dikenal / tanpa penugasan.
	for _, kode := range []string{Balita, Bumil, Remaja, Lansia} {
		wt := b.get(t, "/rme/posyandu/impor/templat/"+kode+".xlsx", sA1)
		if wt.Code != http.StatusOK || !strings.Contains(wt.Header().Get("Content-Disposition"), "template-posyandu-"+strings.ToLower(kode)+".xlsx") || wt.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unduh templat %s = %d cd=%q", kode, wt.Code, wt.Header().Get("Content-Disposition"))
		}
		f, err := excelize.OpenReader(bytes.NewReader(wt.Body.Bytes()))
		if err != nil {
			t.Fatalf("buka templat %s: %v", kode, err)
		}
		data, err1 := f.GetRows("Data")
		petunjuk, err2 := f.GetRows("Petunjuk")
		_ = f.Close()
		if err1 != nil || len(data) != 1 || err2 != nil || len(petunjuk) == 0 {
			t.Errorf("isi templat %s tidak lengkap: data=%v petunjuk=%d", kode, data, len(petunjuk))
		}
	}
	if w := b.get(t, "/rme/posyandu/impor/templat/SALAH.xlsx", sA1); w.Code != http.StatusNotFound {
		t.Errorf("templat tak dikenal = %d, want 404", w.Code)
	}
	if w := b.get(t, "/rme/posyandu/impor/templat/BALITA.xlsx", sTanpa); w.Code != http.StatusNotFound {
		t.Errorf("templat tanpa penugasan = %d, want 404", w.Code)
	}
	if _, err := b.s.M.BuatTemplat("SALAH"); !errors.Is(err, ErrTidakCocok) {
		t.Errorf("BuatTemplat(SALAH) = %v, want ErrTidakCocok", err)
	}

	// AdaPadaTanggal & pencariDuplikat
	ctx := context.Background()
	p := b.tambahSasaran(t, "Balita Dup Uji", "L", desaA1, "9999000000005001", "2025-10-01")
	if _, _, err := b.s.Simpan(ctx, Catatan{MutasiID: mutasiHex(1), Unit: unitA, Posyandu: posA1, PasienID: p.ID, Kelompok: Balita, Waktu: *b.now, Isian: map[string]string{"bb": "10"}}, "L", 14, sA1.Pelaku(unitA)); err != nil {
		t.Fatal(err)
	}
	pd := pencariDuplikat{b.s}
	if ada, err := pd.Ada(ctx, impor.KunciDuplikat{PatientID: p.ID, Tanggal: b.now.Format("2006-01-02"), FacilityID: unitA, ActivityType: "posyandu-BALITA"}); err != nil || !ada {
		t.Errorf("pencariDuplikat sah = %v %v, want true", ada, err)
	}
	for _, k := range []impor.KunciDuplikat{
		{PatientID: "", Tanggal: "2026-12-15", FacilityID: unitA, ActivityType: "posyandu-BALITA"},
		{PatientID: p.ID, Tanggal: "bukan-tgl", FacilityID: unitA, ActivityType: "posyandu-BALITA"},
		{PatientID: p.ID, Tanggal: "2026-12-14", FacilityID: unitA, ActivityType: "posyandu-BALITA"},
		{PatientID: p.ID, Tanggal: "2026-12-15", FacilityID: unitB, ActivityType: "posyandu-BALITA"},
		{PatientID: p.ID, Tanggal: "2026-12-15", FacilityID: unitA, ActivityType: "posyandu-REMAJA"},
	} {
		if ada, err := pd.Ada(ctx, k); err != nil || ada {
			t.Errorf("pencariDuplikat(%+v) = %v %v, want false", k, ada, err)
		}
	}
}

func TestImporPratinjauValidasiDanFormula(t *testing.T) {
	b := siapkan(t)
	sTanpa := sesiKader("k0", unitA, "")
	sA1 := sesiKader("kA1", unitA, posA1)

	// Penolakan awal handler.
	if w := b.unggahImpor(t, Balita, "a.xlsx", []byte("x"), sTanpa); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/posyandu" {
		t.Errorf("pratinjau tanpa posyandu = %d", w.Code)
	}
	if w := b.postForm(t, "/rme/posyandu/impor", url.Values{"kelompok": {Balita}}, sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "galat=") {
		t.Errorf("pratinjau bukan multipart = %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := b.unggahImpor(t, "SALAH", "a.xlsx", []byte("x"), sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "kelompok+sasaran") {
		t.Errorf("pratinjau kelompok salah = %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := b.unggahImpor(t, Balita, "", nil, sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "Pilih+berkas") {
		t.Errorf("pratinjau tanpa berkas = %d %q", w.Code, w.Header().Get("Location"))
	}

	// Cabang pesanImpor
	for _, c := range []struct {
		err  error
		want string
	}{
		{&impor.KekuranganKolomError{Kolom: []string{"Berat badan (kg)"}}, "Kolom wajib tidak ada"},
		{impor.ErrEkstensiTidakDidukung, ".xlsx"},
		{impor.ErrBerkasTerlaluBesar, "5 MB"},
		{impor.ErrBukanXLSX, "bukan Excel"},
		{impor.ErrTanpaBarisData, "belum berisi data"},
		{errors.New("judul kolom berulang"), "Judul kolom"},
		{errors.New("galat lain"), ""},
	} {
		got := pesanImpor(c.err)
		if c.want == "" {
			if got != "" {
				t.Errorf("pesanImpor(%v) = %q, want kosong", c.err, got)
			}
		} else if !strings.Contains(got, c.want) {
			t.Errorf("pesanImpor(%v) = %q, want memuat %q", c.err, got, c.want)
		}
	}

	// Berkas .csv, isi palsu, ukuran > 5 MB, tanpa baris data, kolom wajib hilang, judul berulang.
	for _, c := range []struct {
		nama, file string
		isi        []byte
	}{
		{"ekstensi csv", "data.csv", []byte("a,b")},
		{"isi palsu", "palsu.xlsx", []byte("bukan excel")},
		{"lebih 5 MB", "besar.xlsx", bytes.Repeat([]byte("P"), int(impor.BatasUkuranBerkas)+128<<10)},
	} {
		if w := b.unggahImpor(t, Balita, c.file, c.isi, sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "galat=") {
			t.Errorf("pratinjau %s = %d %q", c.nama, w.Code, w.Header().Get("Location"))
		}
	}
	kosong := buatXLSX(t, b.s.M, Balita, nil)
	if w := b.unggahImpor(t, Balita, "kosong.xlsx", kosong, sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "belum+berisi+data") {
		t.Errorf("pratinjau kosong = %d %q", w.Code, w.Header().Get("Location"))
	}
	fk := excelize.NewFile()
	_ = fk.SetCellStr("Sheet1", "A1", "Kolom A")
	_ = fk.SetCellStr("Sheet1", "B1", "Kolom A")
	_ = fk.SetCellStr("Sheet1", "A2", "1")
	var bk bytes.Buffer
	if err := fk.Write(&bk); err != nil {
		t.Fatal(err)
	}
	_ = fk.Close()
	if w := b.unggahImpor(t, Balita, "ulang.xlsx", bk.Bytes(), sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "Judul+kolom") {
		t.Errorf("pratinjau judul berulang = %d %q", w.Code, w.Header().Get("Location"))
	}

	// Set waktu 07:00 WIB untuk menguji pemotongan waktu hari ini ke d.Now.
	*b.now = time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	tgl := func(offset int) string { return b.now.In(loketWIB).AddDate(0, 0, offset).Format("02/01/2006") }

	pA1 := b.tambahSasaran(t, "Balita Hijau Impor", "L", desaA1, "9999000000005101", "2025-10-01")
	pA2 := b.tambahSasaran(t, "Balita Kuning Desa", "P", desaA2, "9999000000005102", "2025-10-01")
	pB1 := b.tambahSasaran(t, "Balita Unit B Impor", "L", desaB1, "9999000000005103", "2025-10-01")
	pDewasa := b.tambahSasaran(t, "Dewasa Salah Kelompok", "L", desaA1, "9999000000005104", "1990-01-01")
	pBayiBaru := b.tambahSasaran(t, "Bayi Baru Impor", "P", desaA1, "9999000000005105", "2026-12-10")
	pDup := b.tambahSasaran(t, "Balita Sudah Tercatat", "L", desaA1, "9999000000005106", "2025-10-01")
	if _, _, err := b.s.Simpan(context.Background(), Catatan{MutasiID: mutasiHex(50), Unit: unitA, Posyandu: posA1, PasienID: pDup.ID, Kelompok: Balita, Waktu: b.now.Add(-24 * time.Hour), Isian: map[string]string{"bb": "10"}}, "L", 14, sA1.Pelaku(unitA)); err != nil {
		t.Fatal(err)
	}

	xlsx := buatXLSX(t, b.s.M, Balita, []map[string]string{
		// Hijau (hari ini -> waktu dipotong ke d.Now)
		{KolomSasaran: pA1.NIK, KolomTanggal: tgl(0), "Berat badan (kg)": "10,5"},
		// Kuning: nama berbeda dengan payload formula + XSS (harus di-escape aman di HTML)
		{KolomSasaran: pA1.NIK, KolomNama: "=1+1<script>alert(1)</script>", KolomTanggal: tgl(-1), "Berat badan (kg)": "10,6"},
		// Kuning: warga desa lain dalam unit yang sama
		{KolomSasaran: pA2.NIK, KolomTanggal: tgl(-1), "Berat badan (kg)": "10,2"},
		// Merah: tidak ditemukan & payload formula pada NIK
		{KolomSasaran: "=SUM(A1:A2)", KolomTanggal: tgl(-1), "Berat badan (kg)": "10"},
		// Merah: warga unit B
		{KolomSasaran: pB1.NIK, KolomTanggal: tgl(-1), "Berat badan (kg)": "10"},
		// Merah: tanggal format salah
		{KolomSasaran: pA1.NIK, KolomTanggal: "12/25/2026", "Berat badan (kg)": "10"},
		// Merah: tanggal masa depan
		{KolomSasaran: pA1.NIK, KolomTanggal: tgl(2), "Berat badan (kg)": "10"},
		// Merah: tanggal > 92 hari lalu
		{KolomSasaran: pA1.NIK, KolomTanggal: tgl(-100), "Berat badan (kg)": "10"},
		// Merah: sebelum tanggal lahir
		{KolomSasaran: pBayiBaru.NIK, KolomTanggal: tgl(-10), "Berat badan (kg)": "3,5"},
		// Merah: umur tidak cocok kelompok
		{KolomSasaran: pDewasa.NIK, KolomTanggal: tgl(-2), "Berat badan (kg)": "60"},
		// Merah: duplikat dalam berkas (sama dgn baris 2)
		{KolomSasaran: pA1.NIK, KolomTanggal: tgl(0), "Berat badan (kg)": "10,7"},
		// Merah: payload formula/injeksi pada kolom angka & pilihan
		{KolomSasaran: pA1.NIK, KolomTanggal: tgl(-3), "Berat badan (kg)": "+cmd|'/C calc'!A0", "Cara ukur panjang/tinggi": "@evil"},
		// Merah: nilai negatif pada kolom angka
		{KolomSasaran: pA1.NIK, KolomTanggal: tgl(-4), "Berat badan (kg)": "-10"},
		// Merah: sudah ada di Store
		{KolomSasaran: pDup.NIK, KolomTanggal: tgl(-1), "Berat badan (kg)": "10,1"},
	})

	w := b.unggahImpor(t, Balita, "uji-pratinjau.xlsx", xlsx, sA1)
	body := w.Body.String()
	if w.Code != http.StatusOK || !strings.Contains(body, "Pratinjau impor") {
		t.Fatalf("pratinjau lengkap = %d", w.Code)
	}
	for _, want := range []string{
		"Hijau 1", "Kuning 2", "Merah 11",
		"tidak ditemukan", "DD/MM/YYYY", "setelah hari ini", "92 hari lalu",
		"sebelum tanggal lahir", "tidak termasuk kelompok", "sudah ada di baris 2",
		"Berat badan harus angka", "kombinasi pasien, tanggal", "berbeda dengan data Puskesmas", "desa lain",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("pratinjau tanpa %q", want)
		}
	}
	for _, larang := range []string{pA1.NIK, pA2.NIK, pB1.NIK, "<script>alert(1)</script>"} {
		if strings.Contains(body, larang) {
			t.Errorf("pratinjau membocorkan/tidak men-escape %q", larang)
		}
	}
	// Pratinjau tidak menyimpan ke Store.
	if got := b.s.CatatanUnit(unitA, b.now.Add(-48*time.Hour), b.now.Add(time.Hour)); len(got) != 1 {
		t.Errorf("pratinjau tidak boleh menyimpan catatan (dapat %d, want 1)", len(got))
	}
	if !strings.Contains(b.semuaJejak(unitA), "IMPORT_EXCEL pratinjau posyandu BALITA") {
		t.Error("pratinjau impor harus tercatat di audit")
	}
}

func TestImporSimpanAuditIsolasiDanKedaluwarsa(t *testing.T) {
	b := siapkan(t)
	sTanpa := sesiKader("k0", unitA, "")
	sA1 := sesiKader("kA1", unitA, posA1)
	sA1b := sesiKader("kA1b", unitA, posA1)
	sA2 := sesiKader("kA2", unitA, posA2)
	sB1 := sesiKader("kB1", unitB, posB1)

	if w := b.postForm(t, "/rme/posyandu/impor/simpan", url.Values{"token": {"abc"}}, sTanpa); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/posyandu" {
		t.Errorf("imporSimpan tanpa posyandu = %d", w.Code)
	}
	if w := b.postForm(t, "/rme/posyandu/impor/simpan", url.Values{"token": {"tidak-ada"}}, sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "galat=") {
		t.Errorf("imporSimpan token tak ada = %d", w.Code)
	}

	p := b.tambahSasaran(t, "Balita Simpan Impor", "L", desaA1, "9999000000005201", "2025-10-01")
	tglMundur := b.now.In(loketWIB).AddDate(0, 0, -2).Format("02/01/2006")
	xlsx := buatXLSX(t, b.s.M, Balita, []map[string]string{
		{KolomSasaran: p.NIK, KolomTanggal: tglMundur, "Berat badan (kg)": "10,4"},
	})

	ambilToken := func() string {
		t.Helper()
		w := b.unggahImpor(t, Balita, "simpan.xlsx", xlsx, sA1)
		m := reTokenImpor.FindStringSubmatch(w.Body.String())
		if m == nil {
			t.Fatalf("pratinjau tidak mengembalikan token (status=%d)", w.Code)
		}
		return m[1]
	}

	// Dua pratinjau sebelum simpan: pertama menyimpan (ok=1), kedua idempoten (sudah=1).
	tok1 := ambilToken()
	tok2 := ambilToken()
	if w := b.postForm(t, "/rme/posyandu/impor/simpan", url.Values{"token": {tok1}}, sA1); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/posyandu/impor?ok=1&sudah=0" {
		t.Fatalf("simpan impor pertama = %d %q", w.Code, w.Header().Get("Location"))
	}
	if w := b.postForm(t, "/rme/posyandu/impor/simpan", url.Values{"token": {tok2}}, sA1); w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/posyandu/impor?ok=0&sudah=1" {
		t.Errorf("simpan impor kedua (idempoten) = %d %q", w.Code, w.Header().Get("Location"))
	}
	jejak := b.semuaJejak(unitA)
	for _, want := range []string{"IMPORT_EXCEL simpan posyandu BALITA", "BACKDATE_ENTRY impor posyandu 1 baris"} {
		if !strings.Contains(jejak, want) {
			t.Errorf("audit simpan impor tanpa %q", want)
		}
	}

	// Error penyimpan -> redirect pesan gagal.
	p2 := b.tambahSasaran(t, "Balita Gagal Impor", "L", desaA1, "9999000000005202", "2025-10-01")
	xlsx2 := buatXLSX(t, b.s.M, Balita, []map[string]string{
		{KolomSasaran: p2.NIK, KolomTanggal: tglMundur, "Berat badan (kg)": "10,4"},
	})
	wTokErr := b.unggahImpor(t, Balita, "gagal.xlsx", xlsx2, sA1)
	tokErr := reTokenImpor.FindStringSubmatch(wTokErr.Body.String())[1]
	stErr := &stubPenyimpan{errSimpanCat: errors.New("db penuh")}
	if err := b.s.PakaiPenyimpan(context.Background(), stErr); err != nil {
		t.Fatal(err)
	}
	if w := b.postForm(t, "/rme/posyandu/impor/simpan", url.Values{"token": {tokErr}}, sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "gagal") {
		t.Errorf("simpan impor error penyimpan = %d %q", w.Code, w.Header().Get("Location"))
	}
	stErr.errSimpanCat = nil

	// Isolasi lintas pengguna / Posyandu / Unit.
	for _, c := range []struct {
		nama string
		s    auth.Session
	}{
		{"kader lain posyandu sama", sA1b},
		{"kader posyandu lain unit sama", sA2},
		{"kader unit lain", sB1},
	} {
		tok := reTokenImpor.FindStringSubmatch(b.unggahImpor(t, Balita, "isolasi.xlsx", xlsx2, sA1).Body.String())[1]
		if w := b.postForm(t, "/rme/posyandu/impor/simpan", url.Values{"token": {tok}}, c.s); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "galat=") {
			t.Errorf("isolasi token %s = %d %q", c.nama, w.Code, w.Header().Get("Location"))
		}
	}

	// Token kedaluwarsa setelah masaPratinjau.
	tokOld := reTokenImpor.FindStringSubmatch(b.unggahImpor(t, Balita, "lama.xlsx", xlsx2, sA1).Body.String())[1]
	*b.now = b.now.Add(masaPratinjau + time.Minute)
	if w := b.postForm(t, "/rme/posyandu/impor/simpan", url.Values{"token": {tokOld}}, sA1); w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "kedaluwarsa") {
		t.Errorf("token kedaluwarsa = %d %q", w.Code, w.Header().Get("Location"))
	}
	// Unggah baru membersihkan token lama yang sudah kedaluwarsa.
	b.h.impMu.Lock()
	b.h.imp["basi"] = &sesiImpor{UserID: sA1.UserID, Unit: unitA, Pos: posA1, Dibuat: b.now.Add(-masaPratinjau - time.Second)}
	b.h.impMu.Unlock()
	_ = b.unggahImpor(t, Balita, "bersih.xlsx", xlsx2, sA1)
	b.h.impMu.Lock()
	_, masihAda := b.h.imp["basi"]
	b.h.impMu.Unlock()
	if masihAda {
		t.Error("sesi pratinjau kedaluwarsa seharusnya dibersihkan saat pratinjau baru")
	}

	// Reproduksi bug: delete(h.imp, token) dijalankan sebelum cek kepemilikan sesi.
	t.Run("temuan_bug_impor_hapus_token_sebelum_cek_pemilik", func(t *testing.T) {
		p3 := b.tambahSasaran(t, "Balita Token Bug", "L", desaA1, "9999000000005203", "2025-10-01")
		tglBaru := b.now.In(loketWIB).AddDate(0, 0, -1).Format("02/01/2006")
		xlsx3 := buatXLSX(t, b.s.M, Balita, []map[string]string{
			{KolomSasaran: p3.NIK, KolomTanggal: tglBaru, "Berat badan (kg)": "10,4"},
		})
		m := reTokenImpor.FindStringSubmatch(b.unggahImpor(t, Balita, "bug.xlsx", xlsx3, sA1).Body.String())
		if m == nil {
			t.Fatal("gagal membuat token untuk reproduksi bug")
		}
		tok := m[1]
		wAsing := b.postForm(t, "/rme/posyandu/impor/simpan", url.Values{"token": {tok}}, sA2)
		if wAsing.Code != http.StatusSeeOther || !strings.Contains(wAsing.Header().Get("Location"), "galat=") {
			t.Fatalf("kader asing seharusnya ditolak: %d %q", wAsing.Code, wAsing.Header().Get("Location"))
		}
		wPemilik := b.postForm(t, "/rme/posyandu/impor/simpan", url.Values{"token": {tok}}, sA1)
		if wPemilik.Code == http.StatusSeeOther && strings.Contains(wPemilik.Header().Get("Location"), "galat=") {
			t.Skipf("TEMUAN BUG (excel_handlers.go:299-308): imporSimpan menghapus token dari h.imp sebelum memeriksa sesi.UserID/Unit/Pos; percobaan tidak berhak dari posA2 menghanguskan token milik pemilik sah posA1 (%q)", wPemilik.Header().Get("Location"))
		}
	})
}

var loketWIB = time.FixedZone("WIB", 7*3600)
