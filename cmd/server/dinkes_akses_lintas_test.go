package main

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/dinkes"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/klaimjkn"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/xuri/excelize/v2"
)

// Tes penjaga akses lintas peran ke ruang kerja A-Dinkes dan laporan kabupaten (hasil audit keamanan).
// Semua nama tes diawali TestDinkesAksesLintas supaya dapat dijalankan dengan -run 'DinkesAksesLintas'.

// ruteDinkesTetap adalah daftar tetap rute /dinkes menurut internal/modules/dinkes/handlers.go (Routes).
// Rute baru di Routes yang belum ada di sini membuat TestDinkesAksesLintasDaftarRute gagal.
var ruteDinkesTetap = []string{
	"GET /dinkes",
	"GET /dinkes/tutup-buku",
	"GET /dinkes/sinkron",
	"POST /dinkes/tutup-buku/buka",
	"POST /dinkes/tutup-buku/tutup-kembali",
	"GET /dinkes/peringatan",
	"GET /dinkes/peta-desa",
	"GET /dinkes/brankas",
	"POST /dinkes/brankas",
	"GET /dinkes/brankas/{id}/unduh",
	"POST /dinkes/brankas/{id}/batal",
	"GET /dinkes/konfigurasi",
	"POST /dinkes/konfigurasi",
	"GET /dinkes/jejak",
	"GET /dinkes/sistem",
	"POST /dinkes/sistem/uji-restore",
}

// akunLintasNonDinkes adalah peran Puskesmas, Pustu, kader, GFK, dan Labkesda: semuanya harus 403 di /dinkes.
var akunLintasNonDinkes = []string{"kapus1", "admin1", "dokter1", "perawat1", "loket1", "apoteker1", "lab1", "pustu1", "gfk1", "labkesda1", "kader1"}

// akunLintasDinkes adalah semua bidang peran dinkes_bidang.
var akunLintasDinkes = map[string]string{"dinkes1": "perencanaan", "dinkes2": "kepegawaian", "admindinkes1": "admin"}

var (
	reTabel = regexp.MustCompile(`(?s)<table.*?</table>`)
	reNIK16 = regexp.MustCompile(`\b\d{16}\b`)
	// Nama lengkap pasien contoh (internal/modules/loket/ops.go) dan data yang dibuat helper di bawah.
	namaPasienLintas = []string{
		"Siti Aminah Dummy", "Budi Santoso Dummy", "Rina Marlina Dummy", "Ahmad Fauzi Dummy", "Dewi Lestari Dummy",
		"Yohanes Dummy", "Norhayati Dummy", "Paulus Dummy", "Marlina Dummy", "Hendra Dummy", "Aisyah Balita Dummy",
		"Zainuddin Rahmadani", "Budi Contoh Wibowo",
	}
)

// ruteDariSumber membaca pola rute dari mux.HandleFunc di handlers.go dengan go/parser. Hanya ekspresi
// "METODE "+Awalan+"/jalur" yang dikenali; bentuk lain membuat tes gagal supaya tidak ada rute yang terlewat.
func ruteDariSumber(t *testing.T) []string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "../../internal/modules/dinkes/handlers.go", nil, 0)
	if err != nil {
		t.Fatalf("baca handlers.go: %v", err)
	}
	var nilai func(e ast.Expr) (string, bool)
	nilai = func(e ast.Expr) (string, bool) {
		switch x := e.(type) {
		case *ast.BasicLit:
			s, err := strconv.Unquote(x.Value)
			return s, err == nil
		case *ast.Ident:
			if x.Name == "Awalan" {
				return dinkes.Awalan, true
			}
		case *ast.BinaryExpr:
			a, ok1 := nilai(x.X)
			b, ok2 := nilai(x.Y)
			return a + b, ok1 && ok2 && x.Op == token.ADD
		}
		return "", false
	}
	var rute []string
	ast.Inspect(f, func(n ast.Node) bool {
		fd, ok := n.(*ast.FuncDecl)
		if !ok || fd.Name.Name != "Routes" {
			return true
		}
		ast.Inspect(fd, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if s, ok := c.Fun.(*ast.SelectorExpr); ok && (s.Sel.Name == "HandleFunc" || s.Sel.Name == "Handle") && len(c.Args) > 0 {
				p, ok := nilai(c.Args[0])
				if !ok {
					t.Errorf("pola rute di %s tidak dapat dievaluasi; perluas ruteDariSumber", fset.Position(c.Pos()))
					return true
				}
				rute = append(rute, p)
			}
			return true
		})
		return false
	})
	return rute
}

// TestDinkesAksesLintasDaftarRute: daftar tetap harus sama persis dengan rute di Routes.
func TestDinkesAksesLintasDaftarRute(t *testing.T) {
	sumber := ruteDariSumber(t)
	if len(sumber) == 0 {
		t.Fatal("tidak ada rute terbaca dari Routes")
	}
	ada := map[string]bool{}
	for _, r := range ruteDinkesTetap {
		ada[r] = true
	}
	src := map[string]bool{}
	for _, r := range sumber {
		src[r] = true
		if !ada[r] {
			t.Errorf("rute baru %q di dinkes.Routes belum ada di ruteDinkesTetap: tambahkan dan pastikan tes akses mencakupnya", r)
		}
	}
	for _, r := range ruteDinkesTetap {
		if !src[r] {
			t.Errorf("rute %q ada di ruteDinkesTetap tetapi tidak lagi ada di dinkes.Routes", r)
		}
	}
}

// ruteKonkret mengganti {id} dengan nilai uji.
func ruteKonkret(r string) (metode, path string) {
	metode, path, _ = strings.Cut(r, " ")
	return metode, strings.ReplaceAll(path, "{id}", "uji-id")
}

// TestDinkesAksesLintasMatriks: setiap rute /dinkes (GET dan POST): tanpa sesi 303 ke /login/dinkes, semua peran
// non-Dinkes 403, dinkes_bidang GET 200 (rute ber-{id} memakai id yang tidak ada: 404 atau 400, bukan 403/500).
func TestDinkesAksesLintasMatriks(t *testing.T) {
	srv := testServer(t)
	kuki := map[string]*klien{}
	for _, u := range akunLintasNonDinkes {
		kuki[u] = masuk(t, srv, u)
	}
	for u := range akunLintasDinkes {
		kuki[u] = masuk(t, srv, u)
	}
	for _, rute := range ruteDinkesTetap {
		metode, path := ruteKonkret(rute)
		var form url.Values
		if metode == http.MethodPost {
			form = url.Values{"x": {"1"}}
		}
		code, _, h := tamu(t, srv).do(t, tamu(t, srv).tahan, metode, path, form, nil)
		if code != http.StatusSeeOther || !strings.HasPrefix(h.Get("Location"), "/login/dinkes") {
			t.Errorf("tanpa sesi %s = %d %q, want 303 ke /login/dinkes", rute, code, h.Get("Location"))
		}
		for _, u := range akunLintasNonDinkes {
			k := kuki[u]
			code, _, _ := k.do(t, k.tahan, metode, path, form, nil)
			if code != http.StatusForbidden {
				t.Errorf("%s %s = %d, want 403", u, rute, code)
			}
		}
		if metode != http.MethodGet {
			continue
		}
		for u, bidang := range akunLintasDinkes {
			k := kuki[u]
			code, body, _ := k.get(t, path, nil)
			if path == "/dinkes/jejak" && bidang != "admin" {
				// Jejak A-Dinkes hanya untuk bidang admin; diuji rinci di jejak_dinkes_test.go.
				if code != http.StatusForbidden {
					t.Errorf("%s (%s) %s = %d, want 403", u, bidang, rute, code)
				}
				continue
			}
			if strings.Contains(path, "uji-id") {
				if code != http.StatusNotFound && code != http.StatusBadRequest && code != http.StatusUnprocessableEntity {
					t.Errorf("%s (%s) %s = %d, want 404/400/422 untuk id tidak ada", u, bidang, rute, code)
				}
				continue
			}
			if code != http.StatusOK || strings.Contains(body, "Terjadi gangguan") {
				t.Errorf("%s (%s) %s = %d, want 200", u, bidang, rute, code)
			}
		}
	}
}

// bulanLintas menghitung bulan berjalan (WIB) dan bulan sebelumnya dari satu pembacaan jam, supaya satu tes
// tidak memakai dua bulan berbeda bila berjalan melewati pergantian bulan.
func bulanLintas() (bulan, lalu string) {
	now := time.Now().In(loket.WIB)
	return now.Format("2006-01"), now.AddDate(0, -1, 0).Format("2006-01")
}

// ---- data pasien contoh ----

func daftarLintas(t *testing.T, srv *httptest.Server, unitMasuk, pid string, form url.Values) string {
	t.Helper()
	lk := masuk(t, srv, "loket1")
	if unitMasuk != "" {
		lk.get(t, "/rme/unit?u="+unitMasuk, nil)
	}
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/"+pid, form, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar %s gagal: %q", pid, h.Get("Location"))
	}
	return m[1]
}

// siapkanDataLintas membuat kunjungan rumah selesai (Ahmad Fauzi Dummy), kematian (Paulus Dummy), dan persalinan
// dengan bayi (ibu Dewi Lestari Dummy) supaya laporan benar-benar memuat identitas yang harus tersamar.
func siapkanDataLintas(t *testing.T, srv *httptest.Server) {
	t.Helper()
	// Kunjungan rumah.
	vid := daftarLintas(t, srv, "", "P-0004", url.Values{"poli": {"SEHAT|Ns. Contoh E"}, "penjamin": {"BPJS"}, "setuju": {"PASIEN_TERTULIS"}, "jenis": {"Sehat"}, "lanjut": {"1"}})
	p := masuk(t, srv, "perawat1")
	p.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	p.post(t, "/rme/poli/"+vid+"/simpan/sehat", url.Values{"layanan": {"kunjungan_rumah"}}, nil)
	if code, _ := p.post(t, "/rme/poli/"+vid+"/simpan/rumah", url.Values{"kr_alasan": {"TINDAK_KADER"}, "kr_kelompok": {"LANSIA"}, "kr_kegiatan": {"EDUKASI"}, "kr_hasil": {"BELUM_AKSES"}, "kr_tindak": {"RUJUK"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan kunjungan rumah = %d", code)
	}
	if code, body := p.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai kunjungan rumah = %d: %.200s", code, body)
	}
	// Kematian (Formulir 15).
	vid = daftarLintas(t, srv, "", "P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	dok := masuk(t, srv, "dokter1")
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	dok.post(t, "/rme/poli/"+vid+"/dx", url.Values{"kode": {"I21.9"}}, nil)
	dok.post(t, "/rme/poli/"+vid+"/simpan/akhir", url.Values{"prognosis": {"Buruk"}, "cara_keluar": {"Meninggal"}}, nil)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai kematian = %d", code)
	}
	// Persalinan dan bayi (Formulir 19).
	vid = daftarLintas(t, srv, "", "P-0005", url.Values{"poli": {"UGD|dr. Jaga Contoh"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	dok.post(t, "/rme/poli/"+vid+"/dx", url.Values{"kode": {"O80"}}, nil)
	dok.post(t, "/rme/poli/"+vid+"/simpan/akhir", url.Values{"rtl": {"Rujuk ke rawat inap"}, "prognosis": {"Baik"}}, nil)
	code, page, h := p.do(t, p.tahan, http.MethodPost, "/rme/ranap/masuk", url.Values{"vid": {vid}, "bed": {"B-1"}, "dpjp": {"dr. Jaga Contoh"}, "indikasi": {"Persalinan"}, "kebidanan": {"1"}}, nil)
	rm := regexp.MustCompile(`^/rme/ranap/(R-\d+)\?`).FindStringSubmatch(h.Get("Location"))
	if code != http.StatusSeeOther || rm == nil {
		t.Fatalf("terima pasien rawat inap = %d %q: %.200s", code, h.Get("Location"), page)
	}
	rid := rm[1]
	lahir := time.Now().In(loket.WIB).Format("2006-01-02T15:04")
	// Urutan penting: bayi harus ada sebelum isian bayi.
	langkah := []struct {
		aksi string
		isi  url.Values
	}{
		{"catatan", url.Values{"c_cara": {"Spontan"}, "c_penolong": {"Bidan"}, "c_keadaan_ibu": {"Sehat"}}},
		{"bayi", url.Values{"lahir": {lahir}, "jk": {"L"}, "jenis": {"TUNGGAL"}, "keadaan": {"HIDUP"}, "bb": {"3100"}, "pb": {"49"}, "gestasi": {"39"}}},
		{"bayi_isian", url.Values{"idx": {"0"}, "b_nama_ayah": {"Budi Contoh Wibowo"}, "b_nama_bayi": {"Zainuddin Rahmadani"}}},
	}
	for _, l := range langkah {
		if code, body := p.post(t, "/rme/ranap/"+rid+"/"+l.aksi, l.isi, nil); code != http.StatusSeeOther {
			t.Fatalf("ranap %s = %d: %.300s", l.aksi, code, body)
		}
	}
}

// teksXLSX mengumpulkan seluruh teks sel dari semua lembar.
func teksXLSX(t *testing.T, body string) string {
	t.Helper()
	wb, err := excelize.OpenReader(bytes.NewReader([]byte(body)))
	if err != nil {
		t.Fatalf("buka xlsx: %v", err)
	}
	defer func() { _ = wb.Close() }()
	var sb strings.Builder
	for _, s := range wb.GetSheetList() {
		rows, err := wb.GetRows(s)
		if err != nil {
			t.Fatalf("baca lembar %s: %v", s, err)
		}
		for _, r := range rows {
			sb.WriteString(strings.Join(r, "\t"))
			sb.WriteByte('\n')
		}
	}
	return sb.String()
}

// cekTanpaPasien melaporkan NIK 16 digit utuh (nik) dan nama lengkap pasien contoh (nama) di keluaran.
func cekTanpaPasien(keluaran string) (nik, nama []string) {
	if m := reNIK16.FindString(keluaran); m != "" {
		nik = append(nik, "NIK 16 digit utuh "+m)
	}
	for _, n := range namaPasienLintas {
		if strings.Contains(keluaran, n) {
			nama = append(nama, "nama lengkap "+n)
		}
	}
	return nik, nama
}

// TestDinkesAksesLintasTanpaDataPasien: halaman /dinkes/* dan laporan kabupaten untuk dinkes_bidang tidak memuat NIK
// utuh maupun nama lengkap pasien. Kapus dipakai sebagai kontrol positif: data memang ada dan tampil utuh untuknya.
func TestDinkesAksesLintasTanpaDataPasien(t *testing.T) {
	srv := testServer(t)
	siapkanDataLintas(t, srv)
	bulan, _ := bulanLintas()

	// Kontrol positif: tanpa ini bukti "tidak memuat" bisa kosong karena datanya memang tidak ada.
	kp := masuk(t, srv, "kapus1")
	for path, want := range map[string]string{
		"/rme/laporan/formulir-15?bulan=" + bulan: "Paulus Dummy",
		"/rme/laporan/formulir-19?bulan=" + bulan: "Zainuddin Rahmadani",
	} {
		if code, page, _ := kp.get(t, path, nil); code != http.StatusOK || !strings.Contains(page, want) {
			t.Fatalf("kontrol: kapus1 %s = %d, harus memuat %q (data uji tidak terbentuk)", path, code, want)
		}
	}
	// Formulir 15 memuat NIK; Formulir 19 tidak punya kolom NIK (hanya NKK), jadi kontrolnya nama bayi dan orangtua.
	// Kontrol yang sama berlaku untuk sel xlsx supaya pemeriksaan xlsx dinkes bermakna.
	kontrolSel := map[string][]string{
		"formulir-15": {"Paulus Dummy"},
		"formulir-19": {"Zainuddin Rahmadani", "Dewi Lestari Dummy", "Budi Contoh Wibowo"},
	}
	for f, wants := range kontrolSel {
		path := "/rme/laporan/" + f + "?bulan=" + bulan
		_, page, _ := kp.get(t, path, nil)
		code, raw, _ := kp.get(t, "/rme/laporan/"+f+".xlsx?bulan="+bulan, nil)
		if code != http.StatusOK {
			t.Fatalf("kontrol: kapus1 %s.xlsx = %d", f, code)
		}
		sel := teksXLSX(t, raw)
		for _, want := range wants {
			if !strings.Contains(page, want) || !strings.Contains(sel, want) {
				t.Fatalf("kontrol: %s kapus1 (HTML dan sel xlsx) harus memuat %q", f, want)
			}
		}
		if f == "formulir-15" && (!reNIK16.MatchString(page) || !reNIK16.MatchString(sel)) {
			t.Fatalf("kontrol: Formulir 15 kapus1 (HTML dan sel xlsx) harus memuat NIK utuh")
		}
	}
	// Kunjungan rumah: baris data harus ada untuk kapus1, dalam bentuk lengkap atau berawalan 3 huruf (baris sensitif
	// Kapus disamarkan sejak #264), sehingga tes ini tidak bergantung pada isi penyamaran.
	code, kr, _ := kp.get(t, "/rme/laporan/kunjungan-rumah", nil)
	if code != http.StatusOK || !strings.Contains(kr, "<tr") || (!strings.Contains(kr, "Ahmad Fauzi Dummy") && !strings.Contains(kr, "Ahm")) {
		t.Fatalf("kontrol: kapus1 kunjungan-rumah = %d, harus memuat baris dengan nama contoh (lengkap atau berawalan Ahm)", code)
	}
	if !strings.Contains(kr, "Ahmad Fauzi Dummy") {
		t.Log("kontrol: kapus1 melihat nama kunjungan rumah dalam bentuk tersamar")
	}

	// Daftar per orang ditolak untuk Dinkes (keputusan Zali butir 24): 403 di GET dan .xlsx, tanpa isi data.
	laporanOrang := []string{
		"/rme/laporan/formulir-15?bulan=" + bulan,
		"/rme/laporan/formulir-15?bulan=" + bulan + "&lingkup=kab",
		"/rme/laporan/formulir-19?bulan=" + bulan,
		"/rme/laporan/formulir-19?bulan=" + bulan + "&lingkup=kab",
		"/rme/laporan/formulir-15.xlsx?bulan=" + bulan,
		"/rme/laporan/formulir-15.xlsx?bulan=" + bulan + "&lingkup=kab",
		"/rme/laporan/formulir-19.xlsx?bulan=" + bulan,
		"/rme/laporan/formulir-19.xlsx?bulan=" + bulan + "&lingkup=kab",
		"/rme/laporan/kunjungan-rumah",
	}
	// Rute agregat tetap 200 dan tidak memuat NIK atau nama pasien.
	laporan := []string{
		"/rme/laporan/formulir-11?bulan=" + bulan + "&lingkup=kab",
		"/rme/laporan/formulir-11.xlsx?bulan=" + bulan + "&lingkup=kab",
		"/rme/laporan/formulir-14?bulan=" + bulan + "&lingkup=kab",
		"/rme/laporan/kualitas-data",
		"/rme/laporan/pws",
		"/rme/laporan/wilayah?lingkup=kab",
	}
	var halDinkes []string
	for _, r := range ruteDinkesTetap {
		if m, p := ruteKonkret(r); m == http.MethodGet && !strings.Contains(p, "uji-id") {
			halDinkes = append(halDinkes, p)
		}
	}
	for user := range akunLintasDinkes {
		k := masuk(t, srv, user)
		for _, path := range laporanOrang {
			t.Run(user+" ditolak "+path, func(t *testing.T) {
				code, body, _ := k.get(t, path, nil)
				if code != http.StatusForbidden {
					t.Fatalf("GET %s = %d, want 403", path, code)
				}
				if nik, nama := cekTanpaPasien(body); len(nik)+len(nama) > 0 {
					t.Errorf("respons 403 %s memuat data pasien", path)
				}
			})
		}
		for _, path := range append(append([]string{}, halDinkes...), laporan...) {
			if path == "/dinkes/jejak" && akunLintasDinkes[user] != "admin" {
				continue // 403 bagi bidang selain admin (jejak_dinkes_test.go)
			}
			t.Run(user+" "+path, func(t *testing.T) {
				code, body, _ := k.get(t, path, nil)
				if code != http.StatusOK {
					t.Fatalf("GET %s = %d, want 200", path, code)
				}
				if strings.Contains(path, ".xlsx") {
					body = teksXLSX(t, body)
				}
				nik, nama := cekTanpaPasien(body)
				if len(nik) > 0 {
					t.Errorf("%s memuat %s", path, strings.Join(nik, "; "))
				}
				if len(nama) > 0 {
					t.Errorf("%s memuat %s", path, strings.Join(nama, "; "))
				}
			})
		}
	}
}

// TestDinkesAksesLintasKlaim: /rme/klaim dan /rme/klaim/cetak 403 untuk dinkes_bidang; keluaran Kapus tanpa kolom diagnosis.
func TestDinkesAksesLintasKlaim(t *testing.T) {
	srv := testServer(t)
	siapkanDataLintas(t, srv) // memuat diagnosis I21.9 dan O80 di data; tidak boleh muncul di klaim
	for user := range akunLintasDinkes {
		k := masuk(t, srv, user)
		for _, path := range []string{"/rme/klaim", "/rme/klaim/cetak", "/rme/klaim/cetak?jenis=anc"} {
			if code, _, _ := k.get(t, path, nil); code != http.StatusForbidden {
				t.Errorf("%s GET %s = %d, want 403", user, path, code)
			}
		}
	}
	kp := masuk(t, srv, "kapus1")
	code, page, _ := kp.get(t, "/rme/klaim", nil)
	if code != http.StatusOK {
		t.Fatalf("kapus1 /rme/klaim = %d", code)
	}
	// Menu samping memuat kata "Diagnosa" (tautan master), jadi periksa tabel klaim saja.
	cekTabel := func(path, page string) {
		tabel := reTabel.FindAllString(page, -1)
		if len(tabel) == 0 {
			t.Errorf("%s tidak memuat tabel klaim", path)
		}
		for _, tb := range tabel {
			for _, terlarang := range []string{"Diagnosis", "Diagnosa", "ICD", "I21.9", "O80"} {
				if strings.Contains(tb, terlarang) {
					t.Errorf("%s: tabel klaim memuat %q", path, terlarang)
				}
			}
		}
	}
	cekTabel("/rme/klaim", page)
	for _, j := range klaimjkn.DaftarJenis {
		path := "/rme/klaim/cetak?jenis=" + url.QueryEscape(j.Kode)
		code, page, _ := kp.get(t, path, nil)
		if code != http.StatusOK {
			t.Errorf("kapus1 %s = %d, want 200", path, code)
			continue
		}
		cekTabel(path, page)
		for _, user := range []string{"dinkes1", "dinkes2", "admindinkes1"} {
			if code, _, _ := masuk(t, srv, user).get(t, path, nil); code != http.StatusForbidden {
				t.Errorf("%s GET %s = %d, want 403", user, path, code)
			}
		}
	}
}

// TestDinkesAksesLintasHanyaBaca: dinkes_bidang tidak dapat mengesahkan atau mengisi laporan Puskesmas.
func TestDinkesAksesLintasHanyaBaca(t *testing.T) {
	srv := testServer(t)
	bulan, lalu := bulanLintas()
	posts := map[string]url.Values{
		"/rme/laporan/sahkan":                     {"bulan": {lalu}, "pin": {auth.DemoPIN}},
		"/rme/laporan/formulir-17":                {"periode": {"2026-W01"}},
		"/rme/laporan/formulir-10/isian":          {"bulan": {bulan}, "b_I.7": {"1"}},
		"/rme/laporan/sahkan?lingkup=kab":         {"bulan": {lalu}},
		"/rme/laporan/formulir-17?bulan=" + bulan: {"periode": {"x"}},
	}
	for user := range akunLintasDinkes {
		k := masuk(t, srv, user)
		for path, f := range posts {
			if code, _ := k.post(t, path, f, nil); code != http.StatusForbidden {
				t.Errorf("%s POST %s = %d, want 403", user, path, code)
			}
		}
	}
}

// jumlahEksporJejak menghitung entri EXPORT_DATA oleh pelaku di layar jejak admin.
func jumlahEksporJejak(t *testing.T, srv *httptest.Server, pelaku string) int {
	t.Helper()
	_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	// Jejak berupa satu tabel HTML: tiap baris memuat pelaku, peran, lalu aksi.
	re := regexp.MustCompile(`>` + regexp.QuoteMeta(pelaku) + `</td><td[^>]*>[^<]*</td><td[^>]*>EXPORT_DATA`)
	return len(re.FindAllString(jejak, -1))
}

// jumlahEksporPeran menghitung entri EXPORT_DATA oleh pelaku pada jejak peran dinkes_bidang. Ekspor lingkup kabupaten
// ber-FacilityID kosong sehingga tidak tampil di /rme/admin/jejak Puskesmas; tempatnya /dinkes/jejak.
func jumlahEksporPeran(t *testing.T, pc audit.Pencatat, pelaku string) int {
	t.Helper()
	n := 0
	for _, e := range entriPeran(t, pc, "dinkes_bidang") {
		if e.Username == pelaku && strings.HasPrefix(e.Aksi, "EXPORT_DATA") {
			n++
		}
	}
	return n
}

// TestDinkesAksesLintasHeaderDanAudit: /dinkes/* dan ekspor xlsx berheader Cache-Control no-store; ekspor xlsx F11
// dan F13 oleh dinkes1 menambah entri audit EXPORT_DATA.
func TestDinkesAksesLintasHeaderDanAudit(t *testing.T) {
	pc := tangkapAudit(t)
	srv := testServer(t)
	bulan, _ := bulanLintas()
	dk := masuk(t, srv, "dinkes1")
	for _, r := range ruteDinkesTetap {
		m, p := ruteKonkret(r)
		if m != http.MethodGet || strings.Contains(p, "uji-id") || p == "/dinkes/jejak" {
			continue // jejak khusus admin; dinkes1 (perencanaan) 403
		}
		code, _, h := dk.get(t, p, nil)
		if code != http.StatusOK || !strings.Contains(h.Get("Cache-Control"), "no-store") {
			t.Errorf("GET %s = %d Cache-Control=%q, want 200 dan no-store", p, code, h.Get("Cache-Control"))
		}
	}
	for _, f := range []string{"formulir-11", "formulir-13"} {
		sebelum := jumlahEksporPeran(t, *pc, "dinkes1")
		path := "/rme/laporan/" + f + ".xlsx?bulan=" + bulan + "&lingkup=kab"
		code, _, h := dk.get(t, path, nil)
		if code != http.StatusOK || !strings.Contains(h.Get("Cache-Control"), "no-store") || !strings.Contains(h.Get("Content-Type"), "spreadsheetml") {
			t.Errorf("GET %s = %d Cache-Control=%q Content-Type=%q", path, code, h.Get("Cache-Control"), h.Get("Content-Type"))
		}
		if sesudah := jumlahEksporPeran(t, *pc, "dinkes1"); sesudah != sebelum+1 {
			t.Errorf("ekspor %s oleh dinkes1: entri EXPORT_DATA %d -> %d, want +1", f, sebelum, sesudah)
		}
	}
}

// TestDinkesAksesLintasParameterNakal: parameter berbahaya tidak menyebabkan 5xx dan tidak dipantulkan mentah.
func TestDinkesAksesLintasParameterNakal(t *testing.T) {
	srv := testServer(t)
	dk := masuk(t, srv, "dinkes1")
	const skrip = "<script>alert(1)</script>"
	nilai := map[string]string{
		"skrip":   skrip,
		"lintas":  "../../etc/passwd",
		"panjang": strings.Repeat("a", 10*1024),
		"asing":   "tidak-dikenal",
	}
	// Setiap parameter yang dibaca handler /dinkes, ditambah bulan dan lingkup pada laporan.
	rute := map[string][]string{
		"/dinkes/tutup-buku":           {"bulan", "ok"},
		"/dinkes/peringatan":           {"minggu", "penyakit", "dasar"},
		"/dinkes/peta-desa":            {"tema", "kec", "dasar", "bulan"},
		"/dinkes/brankas":              {"kategori", "ok"},
		"/dinkes/konfigurasi":          {"jenis", "kunci", "ok"},
		"/dinkes/sistem":               {"ok"},
		"/dinkes/sinkron":              {"bulan"},
		"/dinkes":                      {"bulan"},
		"/rme/laporan/formulir-15":     {"bulan", "lingkup"},
		"/rme/laporan/formulir-19":     {"bulan", "lingkup"},
		"/rme/laporan/wilayah":         {"bulan", "lingkup"},
		"/rme/laporan/pws":             {"bulan"},
		"/rme/laporan/kunjungan-rumah": {"minggu", "bulan"},
		"/rme/laporan/kualitas-data":   {"bulan"},
	}
	var kunci []string
	for p := range rute {
		kunci = append(kunci, p)
	}
	sort.Strings(kunci)
	cek := func(path string) {
		code, body, _ := dk.get(t, path, nil)
		ringkas := path
		if len(ringkas) > 120 {
			ringkas = ringkas[:120] + "..."
		}
		if code >= 500 || strings.Contains(body, "Terjadi gangguan") {
			t.Errorf("GET %s = %d, tidak boleh 5xx", ringkas, code)
		}
		if strings.Contains(body, skrip) {
			t.Errorf("GET %s memantulkan <script> mentah", ringkas)
		}
	}
	for _, p := range kunci {
		for _, par := range rute[p] {
			for _, v := range nilai {
				cek(p + "?" + par + "=" + url.QueryEscape(v))
			}
		}
	}
	// POST buka kunci oleh admin Dinkes (bidang berwenang) dengan unit, hari, dan alasan nakal.
	adm := masuk(t, srv, "admindinkes1")
	for _, par := range []string{"unit", "hari", "alasan"} {
		for _, v := range nilai {
			f := url.Values{"unit": {"puskesmas-uji"}, "bulan": {"2026-01"}, "hari": {"3"}, "alasan": {"uji"}}
			f.Set(par, v)
			for _, path := range []string{"/dinkes/tutup-buku/buka", "/dinkes/tutup-buku/tutup-kembali"} {
				code, body := adm.post(t, path, f, nil)
				if code >= 500 || strings.Contains(body, skrip) || strings.Contains(body, "Terjadi gangguan") {
					t.Errorf("POST %s %s=%.30q = %d, tidak boleh 5xx atau memantulkan skrip", path, par, v, code)
				}
			}
		}
	}
	// Id brankas berisi "../" (dikodekan supaya tidak dirapikan mux) dan id dengan skrip.
	for _, id := range []string{"..%2F", "..%2F..%2Fetc%2Fpasswd", url.PathEscape(skrip), strings.Repeat("a", 10*1024)} {
		for _, suf := range []string{"/unduh"} {
			code, body, _ := dk.get(t, "/dinkes/brankas/"+id+suf, nil)
			if code >= 500 || strings.Contains(body, skrip) {
				t.Errorf("GET brankas id %.30q = %d, tidak boleh 5xx atau memantulkan skrip", id, code)
			}
		}
		code, body := dk.post(t, "/dinkes/brankas/"+id+"/batal", url.Values{"alasan": {skrip}}, nil)
		if code >= 500 || strings.Contains(body, skrip) {
			t.Errorf("POST batal brankas id %.30q = %d, tidak boleh 5xx atau memantulkan skrip", id, code)
		}
	}
}
