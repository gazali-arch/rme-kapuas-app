package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

func totalStokApotekHTML(t *testing.T, body, kfa string) int {
	t.Helper()
	reBaris := regexp.MustCompile(`(?s)<tr data-edit-cepat>(.*?)</tr>`)
	reNum := regexp.MustCompile(`<td class="r num">(\d+)</td>`)
	total := 0
	ketemu := false
	for _, m := range reBaris.FindAllStringSubmatch(body, -1) {
		row := m[1]
		if !strings.Contains(row, "KFA "+kfa+"</span>") {
			continue
		}
		nm := reNum.FindStringSubmatch(row)
		if nm == nil {
			t.Fatalf("kolom jumlah stok tidak ditemukan pada baris KFA %s", kfa)
		}
		n, err := strconv.Atoi(nm[1])
		if err != nil {
			t.Fatalf("konversi jumlah stok %q: %v", nm[1], err)
		}
		total += n
		ketemu = true
	}
	if !ketemu {
		t.Fatalf("baris stok KFA %s tidak ditemukan di /rme/apotek/stok", kfa)
	}
	return total
}

// TestGFKUjiCobaSatuPuskesmasE2E menguji alur penuh uji coba satu Puskesmas (pkm-mantangai) lewat HTTP nyata:
// pendaftaran & resep -> penyerahan apotek -> kirim LPLPO -> persetujuan GFK -> rekap agregat Dinkes (+parse xlsx) ->
// prefill & buat SBBK -> stok masuk Apotek Puskesmas -> koreksi SBBK & efek balik saldo, lengkap dengan RBAC dan Zero Patient Data.
func TestGFKUjiCobaSatuPuskesmasE2E(t *testing.T) {
	srv := testServer(t)
	const (
		unitID       = "pkm-mantangai"
		kfa          = "92001267"
		namaPasien   = "Paulus Dummy"
		nikPasien    = "9999000000000008"
		noRMPasien   = "RM-100008"
		jumlahSetuj  = "45"
		setujuIntVal = 45
	)
	bulan := time.Now().In(loket.WIB).Format("2006-01")

	// 1. Loket daftar pasien dummy -> Dokter resepkan 250 satuan -> Apoteker serahkan obat (agar LPLPO memiliki permintaan > 0).
	lk := masuk(t, srv, "loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{
		"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"},
	}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar pasien dummy gagal: %q", h.Get("Location"))
	}
	vid := m[1]

	dok := masuk(t, srv, "dokter1")
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil); code != http.StatusSeeOther && code != http.StatusOK {
		t.Fatalf("dokter mulai = %d", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/resep", url.Values{"kfa": {kfa}}, nil); code != http.StatusSeeOther {
		t.Fatalf("tambah resep = %d", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/resep/0/ubah", url.Values{
		"dosis": {"3 x 1 tablet"}, "aturan": {"Bila demam"}, "jumlah": {"250"},
	}, nil); code != http.StatusSeeOther {
		t.Fatalf("ubah resep = %d", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{
		"tetap": {"1"}, "pin": {auth.DemoPIN},
	}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesaikan pemeriksaan = %d", code)
	}

	ap := masuk(t, srv, "apoteker1")
	if code, _ := ap.post(t, "/rme/apotek/resep/"+vid+"/serahkan", url.Values{
		"telaah": {"administratif", "farmasetik", "klinis"}, "penerima": {"Pasien sendiri"},
	}, nil); code != http.StatusSeeOther {
		t.Fatalf("serahkan resep = %d", code)
	}

	// 2. Apoteker kirim LPLPO bulan berjalan ke GFK dan tetap ditolak 403 di rute GFK.
	if code, body, _ := ap.get(t, "/rme/apotek/lplpo?bulan="+bulan, nil); code != http.StatusOK || !strings.Contains(body, "Kirim LPLPO ke GFK") {
		t.Fatalf("GET /rme/apotek/lplpo = %d (tombol kirim tidak tampil)", code)
	}
	code, _, h := ap.do(t, ap.tahan, http.MethodPost, "/rme/apotek/lplpo/kirim", url.Values{
		"bulan": {bulan}, "catatan": {"Uji coba satu Puskesmas Mantangai"},
	}, nil)
	if code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "ok=kirim") {
		t.Fatalf("POST kirim LPLPO = %d %q", code, h.Get("Location"))
	}
	if code, body, _ := ap.get(t, "/rme/apotek/lplpo?bulan="+bulan, nil); code != http.StatusOK || !strings.Contains(body, "Diajukan ke GFK") {
		t.Fatalf("status Diajukan ke GFK tidak tampil (code=%d)", code)
	}
	for _, path := range []string{"/gfk/lplpo", "/gfk/sbbk", "/gfk/rekap-pengajuan"} {
		if code, _, _ := ap.getTahan(t, path); code != http.StatusForbidden {
			t.Errorf("apoteker1 GET %s = %d, want 403", path, code)
		}
	}
	for _, path := range []string{"/gfk/sbbk", "/gfk/sbbk/koreksi"} {
		if code, _ := ap.post(t, path, url.Values{}, nil); code != http.StatusForbidden {
			t.Errorf("apoteker1 POST %s = %d, want 403", path, code)
		}
	}

	// 3. GFK meninjau & menyetujui LPLPO (bebas data pasien).
	gk := masuk(t, srv, "gfk1")
	cekBebasDataPasien := func(label, body string) {
		t.Helper()
		for _, terlarang := range []string{namaPasien, nikPasien, noRMPasien, "NIK", "No. RM", "Diagnosis", "SOAP"} {
			if strings.Contains(body, terlarang) {
				t.Errorf("%s memuat %q (melanggar Zero Patient Data)", label, terlarang)
			}
		}
	}
	if code, body, _ := gk.get(t, "/gfk/lplpo?bulan="+bulan, nil); code != http.StatusOK || !strings.Contains(body, "Diajukan") {
		t.Fatalf("gfk1 GET /gfk/lplpo = %d (status Diajukan tidak tampil)", code)
	} else {
		cekBebasDataPasien("/gfk/lplpo", body)
	}
	if code, body, _ := gk.get(t, "/gfk/lplpo/"+unitID+"?bulan="+bulan, nil); code != http.StatusOK || !strings.Contains(body, "Uji coba satu Puskesmas Mantangai") {
		t.Fatalf("gfk1 GET /gfk/lplpo/%s = %d", unitID, code)
	} else {
		cekBebasDataPasien("/gfk/lplpo/"+unitID, body)
	}
	code, _, h = gk.do(t, gk.tahan, http.MethodPost, "/gfk/lplpo/"+unitID+"/setujui", url.Values{
		"bulan": {bulan}, "setuju_" + kfa: {jumlahSetuj}, "catatan_gfk": {"Disetujui untuk pilot"},
	}, nil)
	if code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "ok=setuju") {
		t.Fatalf("gfk1 POST setujui LPLPO = %d %q", code, h.Get("Location"))
	}
	if code, body, _ := gk.get(t, "/gfk/lplpo/"+unitID+"?bulan="+bulan, nil); code != http.StatusOK || !strings.Contains(body, "Disetujui") {
		t.Fatalf("status Disetujui tidak tampil setelah persetujuan (code=%d)", code)
	}

	// 4. Dinkes berbidang membaca rekap agregat (panel tertutup default) & unduh .xlsx; isi workbook diverifikasi; dinkes0 ditolak 403.
	dk := masuk(t, srv, "dinkes1")
	code, bodyRekap, _ := dk.get(t, "/gfk/rekap-pengajuan?bulan="+bulan, nil)
	if code != http.StatusOK {
		t.Fatalf("dinkes1 GET /gfk/rekap-pengajuan = %d, want 200", code)
	}
	if strings.Contains(bodyRekap, "data-lipat-rekap open") {
		t.Error("panel rincian rekap-pengajuan harus tertutup secara default")
	}
	cekBebasDataPasien("/gfk/rekap-pengajuan", bodyRekap)
	code, bodyXLSX, hdrXLSX := dk.get(t, "/gfk/rekap-pengajuan/ekspor.xlsx?bulan="+bulan, nil)
	if code != http.StatusOK || !strings.Contains(hdrXLSX.Get("Content-Type"), "spreadsheetml.sheet") || !strings.HasPrefix(bodyXLSX, "PK\x03\x04") {
		t.Fatalf("dinkes1 ekspor.xlsx gagal: code=%d ct=%q len=%d", code, hdrXLSX.Get("Content-Type"), len(bodyXLSX))
	}
	wb, err := excelize.OpenReader(strings.NewReader(bodyXLSX))
	if err != nil {
		t.Fatalf("parse workbook ekspor.xlsx gagal: %v", err)
	}
	defer func() { _ = wb.Close() }()
	var semuaSel strings.Builder
	ketemuObatSetuju, ketemuUnit := false, false
	for _, sheet := range wb.GetSheetList() {
		rows, rerr := wb.GetRows(sheet)
		if rerr != nil {
			t.Fatalf("baca sheet %s: %v", sheet, rerr)
		}
		for _, row := range rows {
			gab := strings.Join(row, " | ")
			semuaSel.WriteString(gab)
			semuaSel.WriteByte('\n')
			if strings.Contains(gab, kfa) && strings.Contains(gab, jumlahSetuj) {
				ketemuObatSetuju = true
			}
			if strings.Contains(gab, "Mantangai") && strings.Contains(gab, jumlahSetuj) {
				ketemuUnit = true
			}
		}
	}
	if !ketemuObatSetuju {
		t.Errorf("workbook rekap.xlsx tidak memuat KFA %s dengan persetujuan %s", kfa, jumlahSetuj)
	}
	if !ketemuUnit {
		t.Errorf("workbook rekap.xlsx tidak memuat baris Mantangai dengan persetujuan %s", jumlahSetuj)
	}
	cekBebasDataPasien("ekspor.xlsx", semuaSel.String())

	for _, path := range []string{"/gfk/lplpo", "/gfk/sbbk"} {
		if code, _, _ := dk.getTahan(t, path); code != http.StatusForbidden {
			t.Errorf("dinkes1 GET %s = %d, want 403", path, code)
		}
	}
	if code, _ := dk.post(t, "/gfk/sbbk", url.Values{"tujuan": {unitID}}, nil); code != http.StatusForbidden {
		t.Errorf("dinkes1 POST /gfk/sbbk = %d, want 403", code)
	}
	d0 := masuk(t, srv, "dinkes0")
	for _, path := range []string{"/gfk/rekap-pengajuan", "/gfk/rekap-pengajuan/ekspor.xlsx"} {
		if code, _, _ := d0.getTahan(t, path); code != http.StatusForbidden {
			t.Errorf("dinkes0 GET %s = %d, want 403", path, code)
		}
	}

	// 5. Baca saldo awal Apotek -> GFK prefill & buat SBBK -> verifikasi saldo Apotek naik +45.
	code, bodyStokAwal, _ := ap.get(t, "/rme/apotek/stok", nil)
	if code != http.StatusOK {
		t.Fatalf("apoteker1 GET /rme/apotek/stok awal = %d", code)
	}
	saldoAwal := totalStokApotekHTML(t, bodyStokAwal, kfa)

	code, bodySBBK, _ := gk.get(t, "/gfk/sbbk?tujuan="+unitID+"&bulan="+bulan, nil)
	qKFA, qSetuj := regexp.QuoteMeta(kfa), regexp.QuoteMeta(jumlahSetuj)
	rePrefill := regexp.MustCompile(`<input\b[^>]*\sname="j_` + qKFA + `"[^>]*\svalue="` + qSetuj + `"|<input\b[^>]*\svalue="` + qSetuj + `"[^>]*\sname="j_` + qKFA + `"`)
	if code != http.StatusOK || !rePrefill.MatchString(bodySBBK) {
		t.Fatalf("prefill SBBK gagal: code=%d tanpa input j_%s=%s", code, kfa, jumlahSetuj)
	}
	cekBebasDataPasien("/gfk/sbbk", bodySBBK)
	code, _, h = gk.do(t, gk.tahan, http.MethodPost, "/gfk/sbbk", url.Values{
		"tujuan": {unitID}, "j_" + kfa: {jumlahSetuj},
	}, nil)
	if code != http.StatusSeeOther || !strings.HasPrefix(h.Get("Location"), "/gfk/sbbk/cetak?nomor=") {
		t.Fatalf("gfk1 POST /gfk/sbbk = %d %q", code, h.Get("Location"))
	}
	lokasiCetak := h.Get("Location")
	uCetak, err := url.Parse(lokasiCetak)
	if err != nil {
		t.Fatalf("parse lokasi cetak: %v", err)
	}
	nomorSBBK := uCetak.Query().Get("nomor")
	if nomorSBBK == "" {
		t.Fatalf("nomor SBBK kosong dari lokasi %q", lokasiCetak)
	}
	if code, bodyCetakAwal, _ := gk.get(t, lokasiCetak, nil); code != http.StatusOK || !strings.Contains(bodyCetakAwal, nomorSBBK) {
		t.Errorf("cetak SBBK awal gagal: code=%d nomor=%s", code, nomorSBBK)
	} else {
		cekBebasDataPasien("/gfk/sbbk/cetak awal", bodyCetakAwal)
	}
	code, bodyStokMasuk, _ := ap.get(t, "/rme/apotek/stok", nil)
	if code != http.StatusOK || !strings.Contains(bodyStokMasuk, "SBBK "+nomorSBBK) {
		t.Errorf("apoteker1 /rme/apotek/stok belum memuat penerimaan %s (code=%d)", nomorSBBK, code)
	}
	if got := totalStokApotekHTML(t, bodyStokMasuk, kfa); got != saldoAwal+setujuIntVal {
		t.Errorf("saldo Apotek KFA %s setelah SBBK = %d, want %d (awal %d + %d)", kfa, got, saldoAwal+setujuIntVal, saldoAwal, setujuIntVal)
	}

	// 6. Koreksi SBBK: ditolak 403 untuk peran non-GFK, berhasil 303 untuk gfk1, saldo Apotek kembali utuh, koreksi ganda ditolak 422.
	for _, user := range []string{"apoteker1", "pustu1", "dinkes1", "admin1"} {
		k := masuk(t, srv, user)
		if code, _ := k.post(t, "/gfk/sbbk/koreksi", url.Values{"nomor": {nomorSBBK}, "alasan": {"uji tolak peran"}}, nil); code != http.StatusForbidden {
			t.Errorf("%s POST /gfk/sbbk/koreksi = %d, want 403", user, code)
		}
	}
	code, _, h = gk.do(t, gk.tahan, http.MethodPost, "/gfk/sbbk/koreksi", url.Values{
		"nomor": {nomorSBBK}, "alasan": {"uji koreksi E2E satu puskesmas"},
	}, nil)
	if code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "ok=koreksi") {
		t.Fatalf("gfk1 POST /gfk/sbbk/koreksi = %d %q", code, h.Get("Location"))
	}
	nomorKor := ""
	if code, bodyCetakKor, _ := gk.get(t, h.Get("Location"), nil); code != http.StatusOK || !strings.Contains(bodyCetakKor, "SBBK-KOR/GFK/") {
		t.Errorf("cetak koreksi tidak memuat nomor SBBK-KOR/GFK/ (code=%d)", code)
	} else {
		cekBebasDataPasien("/gfk/sbbk/cetak koreksi", bodyCetakKor)
		nomorKor = regexp.MustCompile(`SBBK-KOR/GFK/\d{4}/\d{4}`).FindString(bodyCetakKor)
	}
	code, bodyStokBalik, _ := ap.get(t, "/rme/apotek/stok", nil)
	if code != http.StatusOK {
		t.Fatalf("apoteker1 GET /rme/apotek/stok sesudah koreksi = %d", code)
	}
	if got := totalStokApotekHTML(t, bodyStokBalik, kfa); got != saldoAwal {
		t.Errorf("saldo Apotek KFA %s sesudah koreksi SBBK = %d, want %d (kembali ke saldo awal)", kfa, got, saldoAwal)
	}
	if nomorKor == "" || !strings.Contains(bodyStokBalik, nomorKor) {
		t.Errorf("riwayat mutasi /rme/apotek/stok belum memuat nomor koreksi utuh %q", nomorKor)
	}
	if code, _ := gk.post(t, "/gfk/sbbk/koreksi", url.Values{
		"nomor": {nomorSBBK}, "alasan": {"uji koreksi kedua"},
	}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("koreksi kedua SBBK sama = %d, want 422", code)
	}
}
