package apotek_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"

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
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/web"
	"github.com/xuri/excelize/v2"
)

var kolomTemplatUji = []string{
	apotek.KolomNamaObat, apotek.KolomKFAObat, apotek.KolomBatch,
	apotek.KolomED, apotek.KolomJumlah, apotek.KolomSumber, apotek.KolomDokumen,
}

func siapkanApotekHTTP(t *testing.T) (*apotek.Handler, *apotek.Store, *loket.Store, http.Handler, string) {
	t.Helper()
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("loket.NewStore: %v", err)
	}
	cat, err := rajal.LoadCatalog(rmekapuas.Assets)
	if err != nil {
		t.Fatalf("LoadCatalog: %v", err)
	}
	s := apotek.NewStore(rajal.NewStore(lk, cat))
	if s.Param, err = apotek.MuatParameterLPLPO(rmekapuas.Assets); err != nil {
		t.Fatalf("parameter LPLPO: %v", err)
	}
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
	return h, s, lk, mux, cat.KFAPaket()[0]
}

func buatXLSXUji(t *testing.T, header []string, baris [][]string) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()
	const sheet = "Data"
	if err := f.SetSheetName("Sheet1", sheet); err != nil {
		t.Fatalf("rename sheet: %v", err)
	}
	for i, h := range header {
		cell, err := excelize.CoordinatesToCellName(i+1, 1)
		if err != nil {
			t.Fatalf("coord header: %v", err)
		}
		if err := f.SetCellStr(sheet, cell, h); err != nil {
			t.Fatalf("set header: %v", err)
		}
	}
	for r, row := range baris {
		for c, val := range row {
			cell, err := excelize.CoordinatesToCellName(c+1, r+2)
			if err != nil {
				t.Fatalf("coord cell: %v", err)
			}
			if err := f.SetCellStr(sheet, cell, val); err != nil {
				t.Fatalf("set cell: %v", err)
			}
		}
	}
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("write xlsx: %v", err)
	}
	return buf.Bytes()
}

func reqMultipart(t *testing.T, path, filename string, data []byte, sess auth.Session) *http.Request {
	t.Helper()
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	part, err := mw.CreateFormFile("berkas", filename)
	if err != nil {
		t.Fatalf("CreateFormFile: %v", err)
	}
	if _, err := io.Copy(part, bytes.NewReader(data)); err != nil {
		t.Fatalf("copy xlsx: %v", err)
	}
	if err := mw.Close(); err != nil {
		t.Fatalf("close multipart: %v", err)
	}
	r := httptest.NewRequest(http.MethodPost, path, &body)
	r.Header.Set("Content-Type", mw.FormDataContentType())
	return r.WithContext(auth.WithSession(r.Context(), sess))
}

var reTokenImpor = regexp.MustCompile(`name="token" value="([a-f0-9]+)"`)

func sesiApoteker(userID, unitID string) auth.Session {
	return auth.Session{
		UserID: userID,
		Nama:   "Apoteker Uji",
		Aktif:  auth.Penugasan{Peran: "apoteker_unit", FacilityID: unitID},
	}
}

func TestBuatTemplatStokValidXLSX(t *testing.T) {
	data, err := apotek.BuatTemplatStok("Puskesmas Uji")
	if err != nil {
		t.Fatalf("BuatTemplatStok: %v", err)
	}
	wb, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("buka template: %v", err)
	}
	defer func() { _ = wb.Close() }()
	rows, err := wb.GetRows("Data")
	if err != nil {
		t.Fatalf("baca sheet Data: %v", err)
	}
	if len(rows) < 2 {
		t.Fatalf("baris sheet Data = %d, ingin >= 2", len(rows))
	}
	if len(rows[0]) != len(kolomTemplatUji) {
		t.Fatalf("jumlah kolom = %d, ingin %d", len(rows[0]), len(kolomTemplatUji))
	}
	for i, want := range kolomTemplatUji {
		if rows[0][i] != want {
			t.Errorf("kolom %d = %q, want %q", i, rows[0][i], want)
		}
	}
}

func TestPratinjauImporStokLonggarDanAudit(t *testing.T) {
	_, s, lk, _, kfa := siapkanApotekHTTP(t)
	now := s.Now()
	edOk := now.AddDate(1, 0, 0).Format("2006-01-02")
	edLalu := now.AddDate(0, 0, -5).Format("2006-01-02")
	unit := auth.DemoPustuUnit
	oleh := audit.Pelaku{UserID: "u-apo-1", FacilityID: unit, Peran: "apoteker_unit"}

	xlsx := buatXLSXUji(t, kolomTemplatUji, [][]string{
		{"Obat Katalog Uji", kfa, "IMPGREEN1", edOk, "50", "GFK Kabupaten", "DOK-1"},
		{"Vitamin Lokal Tanpa KFA", "", "IMPYEL1", edOk, "20", "", ""},
		{"Salep KFA Asing", "99999999", "IMPYEL2", now.AddDate(1, 0, 0).Format("02/01/2006"), "15", "Sumber Asing", ""},
		{"Obat Expired", "", "IMPRED1", edLalu, "10", "Lainnya", ""},
		{"Obat Jumlah Salah", "", "IMPRED2", edOk, "0", "Lainnya", ""},
		{"Obat Batch Salah", "", "BAD BATCH!", edOk, "10", "Lainnya", ""},
		{"Obat Beda Nama Batch Sama", "", "IMPYEL1", edOk, "10", "Lainnya", ""},
	})

	hasil, err := s.PratinjauImporStok(context.Background(), bytes.NewReader(xlsx), "stok-uji.xlsx", unit, "Apoteker Uji", now, oleh)
	if err != nil {
		t.Fatalf("PratinjauImporStok: %v", err)
	}
	if hasil.JumlahHijau != 1 || hasil.JumlahKuning != 2 || hasil.JumlahMerah != 4 || hasil.JumlahSiap != 3 {
		t.Fatalf("ringkasan = hijau:%d kuning:%d merah:%d siap:%d; ingin 1/2/4/3",
			hasil.JumlahHijau, hasil.JumlahKuning, hasil.JumlahMerah, hasil.JumlahSiap)
	}
	if hasil.Baris[1].KFA != "" || !hasil.Baris[1].BolehDiimpor {
		t.Errorf("baris KFA kosong: kfa=%q boleh=%v", hasil.Baris[1].KFA, hasil.Baris[1].BolehDiimpor)
	}
	if hasil.Baris[2].KFA != "" || hasil.Baris[2].Sumber != "Lainnya" {
		t.Errorf("baris KFA asing: kfa=%q sumber=%q; ingin '' dan 'Lainnya'", hasil.Baris[2].KFA, hasil.Baris[2].Sumber)
	}
	if !strings.Contains(strings.Join(hasil.Baris[2].Pesan, " "), "perlu konfirmasi") {
		t.Errorf("pesan baris KFA asing harus menyebut 'perlu konfirmasi': %v", hasil.Baris[2].Pesan)
	}
	if hasil.Baris[3].JumlahTeks != "10" || hasil.Baris[4].JumlahTeks != "0" {
		t.Errorf("JumlahTeks baris merah tidak sesuai sel asli: expired=%q jumlah0=%q", hasil.Baris[3].JumlahTeks, hasil.Baris[4].JumlahTeks)
	}

	// File bukan xlsx wajib ditolak.
	if _, err := s.PratinjauImporStok(context.Background(), strings.NewReader("bukan xlsx"), "uji.txt", unit, "Apoteker Uji", now, oleh); err == nil {
		t.Error("file .txt seharusnya ditolak")
	}

	// Pastikan audit IMPORT_EXCEL tercatat.
	adaAudit := false
	for _, a := range lk.Jejak(unit, 100) {
		if strings.Contains(a.Aksi, "IMPORT_EXCEL") && strings.Contains(a.Aksi, "stok-uji.xlsx") {
			adaAudit = true
		}
	}
	if !adaAudit {
		t.Error("audit IMPORT_EXCEL pratinjau tidak tercatat")
	}
}

func TestTerimaTanpaKFABatchNamaBedaDanEditCepat(t *testing.T) {
	_, s, _, _, kfa := siapkanApotekHTTP(t)
	unit := auth.DemoPustuUnit
	unitLain := "pkm-selat"
	ed := s.Now().AddDate(1, 0, 0)
	oleh := audit.Pelaku{UserID: "u-apo-1", FacilityID: unit, Peran: "apoteker_unit"}

	b1, err := s.Terima(context.Background(), apotek.PenerimaanStok{
		Unit: unit, KFA: "", Nama: "Obat A Lokal", Batch: "TKFA-01", ED: ed, Jumlah: 10, Sumber: "Lainnya",
		OlehNama: "Apoteker", IzinkanTanpaKFA: true,
	}, oleh)
	if err != nil {
		t.Fatalf("Terima tanpa KFA: %v", err)
	}
	if _, err := s.Terima(context.Background(), apotek.PenerimaanStok{
		Unit: unit, KFA: "", Nama: "Obat B Berbeda", Batch: "TKFA-01", ED: ed, Jumlah: 5, Sumber: "Lainnya",
		OlehNama: "Apoteker", IzinkanTanpaKFA: true,
	}, oleh); !errors.Is(err, apotek.ErrBatchNamaBeda) {
		t.Fatalf("terima batch sama beda nama tanpa KFA: err=%v, want ErrBatchNamaBeda", err)
	}

	// Tanpa perubahan wajib ditolak.
	if err := s.EditCepat(context.Background(), unit, b1.ID, "Obat A Lokal", "", 10, "", "Apoteker", oleh); !errors.Is(err, apotek.ErrEditKosong) {
		t.Errorf("edit kosong: err=%v, want ErrEditKosong", err)
	}
	// KFA tidak resmi ditolak.
	if err := s.EditCepat(context.Background(), unit, b1.ID, "Obat A Lokal", "99999999", 10, "", "Apoteker", oleh); !errors.Is(err, apotek.ErrKFAFormat) {
		t.Errorf("KFA asing: err=%v, want ErrKFAFormat", err)
	}
	// Perubahan jumlah tanpa alasan >= 5 huruf ditolak.
	if err := s.EditCepat(context.Background(), unit, b1.ID, "Obat A Lokal", kfa, 12, "abc", "Apoteker", oleh); !errors.Is(err, apotek.ErrAlasan) {
		t.Errorf("alasan pendek: err=%v, want ErrAlasan", err)
	}
	// Isolasi antar-Puskesmas.
	if err := s.EditCepat(context.Background(), unitLain, b1.ID, "Bajakan", "", 10, "", "Apoteker", oleh); !errors.Is(err, apotek.ErrBatchTidak) {
		t.Errorf("edit lintas Puskesmas: err=%v, want ErrBatchTidak", err)
	}

	// Tambahkan batch lain dengan (kfa, "TKFA-01") untuk uji ErrBatchBentrok.
	bResmi, err := s.Terima(context.Background(), apotek.PenerimaanStok{
		Unit: unit, KFA: kfa, Nama: "Obat Bentrok", Batch: "TKFA-01", ED: ed, Jumlah: 10, Sumber: "Lainnya",
		OlehNama: "Apoteker",
	}, oleh)
	if err != nil {
		t.Fatalf("Terima bentrok: %v", err)
	}
	if err := s.EditCepat(context.Background(), unit, b1.ID, "Obat A Resmi", kfa, 10, "", "Apoteker", oleh); !errors.Is(err, apotek.ErrBatchBentrok) {
		t.Errorf("edit bentrok (kfa, batch): err=%v, want ErrBatchBentrok", err)
	}

	// Edit identitas saja (tanpa ubah jumlah) tidak menambah mutasi KOREKSI.
	mutSebelum, err := s.Mutasi(context.Background(), unit, 100)
	if err != nil {
		t.Fatalf("Mutasi awal: %v", err)
	}
	if err := s.EditCepat(context.Background(), unit, b1.ID, "Obat A Revisi", "", 10, "", "Apoteker", oleh); err != nil {
		t.Fatalf("edit identitas saja: %v", err)
	}
	mutSesudah, err := s.Mutasi(context.Background(), unit, 100)
	if err != nil {
		t.Fatalf("Mutasi sesudah identitas: %v", err)
	}
	if len(mutSesudah) != len(mutSebelum) {
		t.Errorf("mutasi bertambah %d padahal jumlah tidak berubah", len(mutSesudah)-len(mutSebelum))
	}

	// Edit jumlah + nama mencatat mutasi KOREKSI.
	if err := s.EditCepat(context.Background(), unit, b1.ID, "Obat A Opname", "", 15, "Hasil hitung fisik rak", "Apoteker", oleh); err != nil {
		t.Fatalf("edit jumlah: %v", err)
	}
	mutAkhir, err := s.Mutasi(context.Background(), unit, 100)
	if err != nil {
		t.Fatalf("Mutasi akhir: %v", err)
	}
	if len(mutAkhir) != len(mutSebelum)+1 || mutAkhir[0].Jenis != apotek.JenisKoreksi || mutAkhir[0].Jumlah != 5 {
		t.Errorf("mutasi akhir tidak sesuai: len=%d (awal %d), top=%+v", len(mutAkhir), len(mutSebelum), mutAkhir[0])
	}

	// Kirim + terima sebagian ke Pustu agar tercipta batch sub-stok desa (bukan LokasiApotek).
	dist, err := s.Kirim(context.Background(), unit, auth.DemoPustuDesa, map[int64]int{bResmi.ID: 4}, "Apoteker", oleh)
	if err != nil {
		t.Fatalf("Kirim ke Pustu: %v", err)
	}
	// Batch transit (kirim:*) tidak boleh diedit dari Apotek.
	for _, x := range s.StokLokasi(unit, "kirim:"+auth.DemoPustuDesa) {
		if err := s.EditCepat(context.Background(), unit, x.ID, "Ubah Transit", "", x.Jumlah, "", "Apoteker", oleh); !errors.Is(err, apotek.ErrBatchTidak) {
			t.Errorf("edit batch transit seharusnya ditolak ErrBatchTidak, got %v", err)
		}
	}
	if err := s.TerimaKiriman(context.Background(), unit, auth.DemoPustuDesa, dist.ID, "Nakes Pustu", audit.Pelaku{
		UserID: "u-pustu", FacilityID: unit, Peran: "nakes_pustu",
	}); err != nil {
		t.Fatalf("TerimaKiriman Pustu: %v", err)
	}
	pustuStok := s.StokLokasi(unit, apotek.LokasiDesa(auth.DemoPustuDesa))
	if len(pustuStok) == 0 {
		t.Fatal("sub-stok desa Pustu kosong setelah TerimaKiriman")
	}
	if err := s.EditCepat(context.Background(), unit, pustuStok[0].ID, "Ubah Pustu", "", pustuStok[0].Jumlah, "", "Apoteker", oleh); !errors.Is(err, apotek.ErrBatchTidak) {
		t.Errorf("edit batch Pustu seharusnya ditolak ErrBatchTidak, got %v", err)
	}
}

func TestHTTPApotekImporDanEditCepatIsolasi(t *testing.T) {
	_, s, lk, mux, kfa := siapkanApotekHTTP(t)
	unitA := lk.Units[0].ID
	unitB := lk.Units[1].ID
	sessA := sesiApoteker("apo-a", unitA)
	sessALainUser := sesiApoteker("apo-a2", unitA)
	sessB := sesiApoteker("apo-b", unitB)

	// 1. Unduh template.
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, "/rme/apotek/stok/template.xlsx", nil)
	mux.ServeHTTP(w, r.WithContext(auth.WithSession(r.Context(), sessA)))
	if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Content-Type"), "spreadsheetml.sheet") {
		t.Fatalf("GET template: status=%d ct=%q", w.Code, w.Header().Get("Content-Type"))
	}

	// 2. Pratinjau impor dengan payload HTML di nama obat untuk cek escaping.
	edOk := s.Now().AddDate(1, 0, 0).Format("2006-01-02")
	xlsx := buatXLSXUji(t, kolomTemplatUji, [][]string{
		{"<script>alert(1)</script> Obat", "", "HTTPA-01", edOk, "25", "Lainnya", ""},
	})
	w = httptest.NewRecorder()
	mux.ServeHTTP(w, reqMultipart(t, "/rme/apotek/stok/impor/pratinjau", "uji.xlsx", xlsx, sessA))
	if w.Code != http.StatusOK {
		t.Fatalf("POST pratinjau: status=%d body=%s", w.Code, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "<script>alert(1)</script>") {
		t.Error("nama obat HTML tidak di-escape pada pratinjau Apotek")
	}
	m := reTokenImpor.FindStringSubmatch(w.Body.String())
	if len(m) != 2 {
		t.Fatalf("token pratinjau tidak ditemukan")
	}
	token := m[1]

	// 3. Simpan dengan user lain / unit lain wajib ditolak.
	for _, tc := range []struct {
		nama string
		sess auth.Session
	}{
		{"user lain", sessALainUser},
		{"unit lain", sessB},
	} {
		wP := httptest.NewRecorder()
		mux.ServeHTTP(wP, reqMultipart(t, "/rme/apotek/stok/impor/pratinjau", "uji.xlsx", xlsx, sessA))
		tk := reTokenImpor.FindStringSubmatch(wP.Body.String())[1]
		wS := httptest.NewRecorder()
		rS := httptest.NewRequest(http.MethodPost, "/rme/apotek/stok/impor/simpan", strings.NewReader(url.Values{"token": {tk}}.Encode()))
		rS.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		mux.ServeHTTP(wS, rS.WithContext(auth.WithSession(rS.Context(), tc.sess)))
		if wS.Code != http.StatusUnprocessableEntity {
			t.Errorf("simpan dengan %s: status=%d, want 422", tc.nama, wS.Code)
		}
	}

	// 4. Simpan sah oleh user A, lalu replay ditolak.
	form := url.Values{"token": {token}}
	w = httptest.NewRecorder()
	r = httptest.NewRequest(http.MethodPost, "/rme/apotek/stok/impor/simpan", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	mux.ServeHTTP(w, r.WithContext(auth.WithSession(r.Context(), sessA)))
	if w.Code != http.StatusSeeOther || !strings.Contains(w.Header().Get("Location"), "/rme/apotek/stok?ok=impor&n=1&gagal=0") {
		t.Fatalf("POST simpan sah: status=%d loc=%q", w.Code, w.Header().Get("Location"))
	}
	w = httptest.NewRecorder()
	r = httptest.NewRequest(http.MethodPost, "/rme/apotek/stok/impor/simpan", strings.NewReader(form.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	mux.ServeHTTP(w, r.WithContext(auth.WithSession(r.Context(), sessA)))
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("replay token simpan: status=%d, want 422", w.Code)
	}

	// 5. Pastikan halaman stok meng-escape HTML & menampilkan chip "Perlu konfirmasi".
	w = httptest.NewRecorder()
	r = httptest.NewRequest(http.MethodGet, "/rme/apotek/stok?ok=impor&n=1&gagal=0", nil)
	mux.ServeHTTP(w, r.WithContext(auth.WithSession(r.Context(), sessA)))
	if w.Code != http.StatusOK {
		t.Fatalf("GET stok: %d", w.Code)
	}
	body := w.Body.String()
	if strings.Contains(body, "<script>alert(1)</script>") {
		t.Error("nama obat HTML tidak di-escape pada halaman stok Apotek")
	}
	if !strings.Contains(body, "Perlu konfirmasi") || !strings.Contains(body, "gfk-edit.js") {
		t.Error("chip 'Perlu konfirmasi' atau skrip gfk-edit.js tidak tampil di apotek_stok.html")
	}

	// 6. Edit cepat sah oleh unit A untuk melengkapi kode KFA.
	var batchID int64
	for _, b := range s.Stok(unitA) {
		if b.Batch == "HTTPA-01" {
			batchID = b.ID
		}
	}
	if batchID == 0 {
		t.Fatal("batch HTTPA-01 tidak tersimpan")
	}
	editForm := url.Values{"nama": {"Obat Konfirmasi"}, "kfa": {kfa}, "fisik": {"25"}, "alasan": {""}}
	// Lintas unit B ditolak 422.
	w = httptest.NewRecorder()
	r = httptest.NewRequest(http.MethodPost, "/rme/apotek/stok/"+strconv.FormatInt(batchID, 10)+"/edit-cepat", strings.NewReader(editForm.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	mux.ServeHTTP(w, r.WithContext(auth.WithSession(r.Context(), sessB)))
	if w.Code != http.StatusUnprocessableEntity {
		t.Errorf("edit cepat lintas unit: status=%d, want 422", w.Code)
	}
	// Sah oleh unit A.
	w = httptest.NewRecorder()
	r = httptest.NewRequest(http.MethodPost, "/rme/apotek/stok/"+strconv.FormatInt(batchID, 10)+"/edit-cepat", strings.NewReader(editForm.Encode()))
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	mux.ServeHTTP(w, r.WithContext(auth.WithSession(r.Context(), sessA)))
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/rme/apotek/stok?ok=edit" {
		t.Fatalf("edit cepat sah: status=%d loc=%q", w.Code, w.Header().Get("Location"))
	}
}
