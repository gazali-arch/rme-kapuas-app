package gfk

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/xuri/excelize/v2"
)

var reTokenGFK = regexp.MustCompile(`name="token" value="([a-f0-9]+)"`)

func buatXLSXGFK(t *testing.T, baris [][]string) []byte {
	t.Helper()
	header := []string{
		apotek.KolomNamaObat, apotek.KolomKFAObat, apotek.KolomBatch,
		apotek.KolomED, apotek.KolomJumlah, apotek.KolomSumber, apotek.KolomDokumen,
	}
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

func reqMultipartGFK(t *testing.T, path, filename string, data []byte) *http.Request {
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
	return r
}

func TestGFKImporExcelEditCepatDanSBBKFilter(t *testing.T) {
	b := siapkan(t)
	edOk := b.s.Now().AddDate(1, 0, 0).Format("2006-01-02")

	// 1. Unduh template.
	code, _, hdr := b.get(t, "/gfk/stok/template.xlsx")
	if code != http.StatusOK || !strings.Contains(hdr.Get("Content-Type"), "spreadsheetml.sheet") {
		t.Fatalf("GET template GFK: code=%d ct=%q", code, hdr.Get("Content-Type"))
	}

	// 2. Halaman impor tidak memantulkan parameter ?galat=.
	code, body, _ := b.get(t, "/gfk/stok/impor?galat=PesanPalsu123")
	if code != http.StatusOK {
		t.Fatalf("GET impor GFK: %d", code)
	}
	if strings.Contains(body, "PesanPalsu123") {
		t.Error("halaman impor GFK masih memantulkan query ?galat=")
	}

	// 3. Pratinjau impor obat tanpa KFA (kuning) + simpan.
	xlsx := buatXLSXGFK(t, [][]string{
		{"Sirup Uji GFK Tanpa KFA", "", "GFKIMP-01", edOk, "40", "GFK Kabupaten", "SP-99"},
	})
	w := httptest.NewRecorder()
	b.mux.ServeHTTP(w, reqMultipartGFK(t, "/gfk/stok/impor/pratinjau", "gfk.xlsx", xlsx))
	if w.Code != http.StatusOK {
		t.Fatalf("POST pratinjau GFK: %d %s", w.Code, w.Body.String())
	}
	m := reTokenGFK.FindStringSubmatch(w.Body.String())
	if len(m) != 2 {
		t.Fatal("token pratinjau GFK tidak ditemukan")
	}
	code, _, hdr = b.post(t, "/gfk/stok/impor/simpan", url.Values{"token": {m[1]}})
	if code != http.StatusSeeOther || !strings.Contains(hdr.Get("Location"), "/gfk/stok?ok=impor&n=1&gagal=0") {
		t.Fatalf("POST simpan GFK: code=%d loc=%q", code, hdr.Get("Location"))
	}

	// 4. Pastikan halaman stok menandai "Perlu konfirmasi" & tidak ada data pasien.
	code, body, _ = b.get(t, "/gfk/stok?ok=impor&n=1&gagal=0")
	if code != http.StatusOK {
		t.Fatalf("GET stok GFK: %d", code)
	}
	if !strings.Contains(body, "Sirup Uji GFK Tanpa KFA") || !strings.Contains(body, "Perlu konfirmasi") {
		t.Error("obat impor tanpa KFA atau chip 'Perlu konfirmasi' tidak tampil di gfk_stok.html")
	}
	for _, larang := range []string{"NIK", "No. RM", "diagnosis"} {
		if strings.Contains(strings.ToLower(body), strings.ToLower(larang)) {
			t.Errorf("terdeteksi kata sensitif pasien %q di halaman stok GFK", larang)
		}
	}

	// 5. Obat tanpa KFA resmi tidak boleh muncul sebagai input SBBK (j_).
	code, body, _ = b.get(t, "/gfk/sbbk")
	if code != http.StatusOK {
		t.Fatalf("GET sbbk GFK: %d", code)
	}
	if strings.Contains(body, "Sirup Uji GFK Tanpa KFA") || strings.Contains(body, `name="j_"`) {
		t.Error("obat tanpa KFA resmi seharusnya tidak masuk daftar kirim SBBK")
	}
	// Bypass langsung POST /gfk/sbbk dengan j_=1 wajib ditolak 422.
	code, _, _ = b.post(t, "/gfk/sbbk", url.Values{"tujuan": {b.lk.Units[0].ID}, "j_": {"1"}})
	if code != http.StatusUnprocessableEntity {
		t.Errorf("POST /gfk/sbbk dengan j_=1 seharusnya ditolak 422, got %d", code)
	}

	// 6. Konfirmasi kode KFA lewat edit cepat, lalu obat muncul di SBBK.
	var id int64
	for _, x := range b.s.Stok(apotek.UnitGFK) {
		if x.Batch == "GFKIMP-01" {
			id = x.ID
		}
	}
	if id == 0 {
		t.Fatal("batch GFKIMP-01 tidak ditemukan")
	}
	code, _, hdr = b.post(t, "/gfk/stok/"+strconv.FormatInt(id, 10)+"/edit-cepat", url.Values{
		"nama": {"Sirup Uji Resmi"}, "kfa": {b.kfa}, "fisik": {"45"}, "alasan": {"Hitung fisik setelah impor"},
	})
	if code != http.StatusSeeOther || hdr.Get("Location") != "/gfk/stok?ok=edit" {
		t.Fatalf("POST edit-cepat GFK: code=%d loc=%q", code, hdr.Get("Location"))
	}
	// Pastikan audit IMPORT_EXCEL dan UPDATE edit cepat tercatat.
	adaImpor, adaEdit := false, false
	for _, a := range b.lk.Jejak("", 200) {
		if strings.Contains(a.Aksi, "IMPORT_EXCEL simpan stok GFK") {
			adaImpor = true
		}
		if strings.Contains(a.Aksi, "UPDATE edit cepat stok") {
			adaEdit = true
		}
	}
	if !adaImpor || !adaEdit {
		t.Errorf("audit tidak lengkap: impor=%v edit=%v", adaImpor, adaEdit)
	}

	// 7. Pastikan rute baru berada di bawah /gfk sehingga middleware auth menolak peran non-GFK dengan 403.
	authSvc, err := auth.NewService(auth.NewMemUsers(), auth.Argon2id{}, 30*time.Minute)
	if err != nil {
		t.Fatalf("auth.NewService: %v", err)
	}
	sessNonGFK, err := authSvc.Sessions.Create(auth.User{
		ID: "u-non-gfk", Username: "apo-uji", Nama: "Bukan GFK", Aktif: true,
		Penugasan: []auth.Penugasan{{Peran: "apoteker_unit", FacilityID: b.lk.Units[0].ID}},
	})
	if err != nil {
		t.Fatalf("Sessions.Create: %v", err)
	}
	authMux := authSvc.Wajib(b.mux, Awalan, []auth.Aturan{{Awalan: Awalan, Izin: auth.IzinGFK}})
	for _, tc := range []struct {
		method, path string
	}{
		{http.MethodGet, "/gfk/stok/template.xlsx"},
		{http.MethodGet, "/gfk/stok/impor"},
		{http.MethodPost, "/gfk/stok/impor/pratinjau"},
		{http.MethodPost, "/gfk/stok/impor/simpan"},
		{http.MethodPost, "/gfk/stok/1/edit-cepat"},
	} {
		r := httptest.NewRequest(tc.method, tc.path, nil)
		r.AddCookie(&http.Cookie{Name: auth.CookieSesi, Value: sessNonGFK.ID})
		w := httptest.NewRecorder()
		authMux.ServeHTTP(w, r)
		if w.Code != http.StatusForbidden {
			t.Errorf("%s %s oleh apoteker_unit: status=%d, want 403", tc.method, tc.path, w.Code)
		}
	}
}
