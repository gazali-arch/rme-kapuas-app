package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
)

// Penjaga klasifikasi rute laporan (audit F-02, temuan peninjau PR #286). Aturan akses /rme/laporan di main.go
// bawaannya IzinLaporan, sehingga rute daftar per orang yang baru otomatis terbuka bagi dinkes_bidang sampai
// seseorang memasang aturan auth.IzinLaporanOrang. Tes ini mewajibkan setiap rute di bawah /rme/laporan,
// /rme/dasbor, /rme/klaim, dan /rme/kinerja diklasifikasikan eksplisit, lalu memeriksa perilaku sesuai klasifikasi.
// Semua nama tes diawali TestLaporanRute. Cara memakai: docs/catatan-uji-rute-laporan.md.

// awalanRuteDipantau adalah awalan rute yang wajib terklasifikasi.
var awalanRuteDipantau = []string{"/rme/laporan", "/rme/dasbor", "/rme/klaim", "/rme/kinerja"}

// isian membentuk tiga rute (GET, POST, GET .xlsx) formulir isian yang didaftarkan loop di laporan.Routes.
func isian(f string) []string {
	return []string{
		"GET /rme/laporan/" + f,
		"POST /rme/laporan/" + f,
		"GET /rme/laporan/" + f + ".xlsx",
	}
}

// ruteAgregat: rute yang hanya memuat angka agregat atau isian tingkat Puskesmas; dinkes_bidang boleh 200 dan
// keluarannya tidak boleh memuat NIK 16 digit maupun nama pasien.
var ruteAgregat = func() []string {
	r := []string{
		"GET /rme/dasbor",
		"GET /rme/laporan",
		"GET /rme/laporan/pmk",
		"GET /rme/laporan/klaster",
		"GET /rme/laporan/formulir-5",
		"GET /rme/laporan/formulir-5.xlsx",
		"GET /rme/laporan/formulir-10",
		"GET /rme/laporan/formulir-10.xlsx",
		"POST /rme/laporan/formulir-10/isian",
		"GET /rme/laporan/formulir-11",
		"GET /rme/laporan/formulir-11.xlsx",
		"GET /rme/laporan/formulir-13",
		"GET /rme/laporan/formulir-13.xlsx",
		"GET /rme/laporan/formulir-14",
		"GET /rme/laporan/formulir-14.xlsx",
		"GET /rme/laporan/wilayah",
		"GET /rme/laporan/pws",
		"GET /rme/laporan/sarana",
		"GET /rme/laporan/kualitas-data",
		"GET /rme/laporan/posyandu",
		"GET /rme/laporan/jejaring",
		"POST /rme/laporan/sahkan",
	}
	for _, f := range []string{
		"formulir-1", "formulir-2", "formulir-3", "formulir-4", "formulir-6", "formulir-7", "formulir-8",
		"formulir-9", "formulir-17", "formulir-20",
		"klaster/pws-anc", "klaster/pws-bersalin", "klaster/pws-anc-terpadu", "klaster/pws-komplikasi",
		"klaster/pws-pelatihan", "klaster/kb", "klaster/lansia", "klaster/lansia-morbiditas", "klaster/spm-usia-produktif",
	} {
		r = append(r, isian(f)...)
	}
	return r
}()

// rutePerOrang: rute yang memuat data per orang (nama, NIK, alamat, klaim, kinerja perorangan). Setiap rute wajib
// punya aturan izin di cmd/server/main.go yang menolak dinkes_bidang. Boleh adalah akun yang harus lolos;
// Param melengkapi parameter minimal supaya akun yang lolos mendapat 200; Tanpa200 untuk rute yang butuh
// parameter khusus (cukup bukan 403 dan bukan galat server).
type ruteOrang struct {
	Boleh    []string
	Param    string
	Tanpa200 bool
}

var puskesmasBerwenang = []string{"kapus1", "admin1"}

// nakesKinerja: IzinKinerja dipegang tenaga pemeriksa (tiap orang melihat kinerjanya sendiri); kapus, admin, dinkes, loket, GFK ditolak.
var nakesKinerja = []string{"dokter1", "perawat1", "lab1", "apoteker1"}

var rutePerOrang = map[string]ruteOrang{
	"GET /rme/laporan/formulir-15":      {Boleh: puskesmasBerwenang, Param: "?bulan={bulan}"},
	"GET /rme/laporan/formulir-15.xlsx": {Boleh: puskesmasBerwenang, Param: "?bulan={bulan}"},
	"GET /rme/laporan/formulir-19":      {Boleh: puskesmasBerwenang, Param: "?bulan={bulan}"},
	"GET /rme/laporan/formulir-19.xlsx": {Boleh: puskesmasBerwenang, Param: "?bulan={bulan}"},
	"GET /rme/laporan/kunjungan-rumah":  {Boleh: puskesmasBerwenang},
	// Klaim JKN per pasien dan kinerja per nakes memakai izin sendiri (IzinKlaimJKN, IzinKinerja), bukan IzinLaporanOrang.
	"GET /rme/klaim":        {Boleh: puskesmasBerwenang},
	"GET /rme/klaim/cetak":  {Boleh: puskesmasBerwenang, Tanpa200: true},
	"GET /rme/kinerja":      {Boleh: nakesKinerja},
	"GET /rme/kinerja.xlsx": {Boleh: nakesKinerja},
}

// akunDitolakPerOrang adalah akun yang harus 403 di rute per orang, kecuali yang tercantum di Boleh.
var akunDitolakPerOrang = []string{"dinkes1", "dinkes2", "admindinkes1", "kapus1", "admin1", "dokter1", "perawat1", "loket1", "lab1", "apoteker1", "gfk1"}

// ---- pengumpulan rute dari sumber ----

// pemakaianLoopIsian: loop `for _, fi := range h.FormIsian` di laporan/handlers.go membangun pola dari
// "/rme/laporan/"+f. Nilai f tidak dapat dievaluasi statis, jadi dikembangkan dari data berversi yang sama
// dengan yang dipakai main.go (laporan.FormIsianBaku), hanya bila bentuk sumbernya persis seperti yang diketahui.
const (
	rangeIsian  = "h.FormIsian"
	definisiF   = `strings.TrimPrefix(fi.Rute, "/rme/laporan/")`
	berkasIsian = "laporan/handlers.go"
)

func dipantau(path string) bool {
	for _, a := range awalanRuteDipantau {
		// Awalan polos, sama dengan pencocokan auth.Wajib (mis. /rme/dasbor-baru juga dijaga).
		if strings.HasPrefix(path, a) {
			return true
		}
	}
	return false
}

func polaDipantau(p string) bool {
	// Pola ServeMux boleh tanpa metode ("/rme/laporan/x"): seluruh string adalah jalur.
	path := p
	if _, rest, ok := strings.Cut(p, " "); ok {
		path = rest
	}
	return dipantau(path)
}

func berkasModul(t *testing.T) []string {
	t.Helper()
	var berkas []string
	for _, akar := range []string{"../../internal/modules", "."} {
		err := filepath.WalkDir(akar, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if !d.IsDir() && strings.HasSuffix(p, ".go") && !strings.HasSuffix(p, "_test.go") {
				berkas = append(berkas, p)
			}
			return nil
		})
		if err != nil {
			t.Fatalf("telusuri %s: %v", akar, err)
		}
	}
	return berkas
}

// ruteTerdaftarDariSumber mengumpulkan semua pola mux.HandleFunc/Handle yang jatuh di bawah awalanRuteDipantau.
// Pola yang tidak dapat dievaluasi dan memuat potongan literal rute dipantau (atau berada di modul laporan,
// kualitas, pws, klaimjkn, kinerja, posyandu, pustu) membuat tes gagal.
func ruteTerdaftarDariSumber(t *testing.T) map[string]string {
	t.Helper()
	isianBaku, err := laporan.FormIsianBaku(rmekapuas.Assets)
	if err != nil || len(isianBaku) == 0 {
		t.Fatalf("FormIsianBaku: %d formulir, galat %v", len(isianBaku), err)
	}
	hasil := map[string]string{} // pola -> lokasi sumber
	fset := token.NewFileSet()
	for _, berkas := range berkasModul(t) {
		f, err := parser.ParseFile(fset, berkas, nil, 0)
		if err != nil {
			t.Fatalf("baca %s: %v", berkas, err)
		}
		slash := filepath.ToSlash(berkas)
		modulWajib := false
		for _, m := range []string{"modules/laporan/", "modules/kualitas/", "modules/pws/", "modules/klaimjkn/", "modules/kinerja/", "modules/posyandu/", "modules/pustu/", "modules/workspace/"} {
			if strings.Contains(slash, m) {
				modulWajib = true
			}
		}
		// kandidat: nilai f per pemanggilan; kosong berarti tanpa variabel loop.
		var periksa func(c *ast.CallExpr, env map[string][]string)
		periksa = func(c *ast.CallExpr, env map[string][]string) {
			s, ok := c.Fun.(*ast.SelectorExpr)
			if !ok || (s.Sel.Name != "HandleFunc" && s.Sel.Name != "Handle") || len(c.Args) == 0 {
				return
			}
			// Hanya pemanggilan pada receiver bernama mux (atau ServeMux lain) yang relevan.
			var nilai func(e ast.Expr) ([]string, bool)
			nilai = func(e ast.Expr) ([]string, bool) {
				switch x := e.(type) {
				case *ast.BasicLit:
					v, err := strconv.Unquote(x.Value)
					return []string{v}, err == nil && x.Kind == token.STRING
				case *ast.Ident:
					v, ok := env[x.Name]
					return v, ok
				case *ast.ParenExpr:
					return nilai(x.X)
				case *ast.BinaryExpr:
					a, ok1 := nilai(x.X)
					b, ok2 := nilai(x.Y)
					if !ok1 || !ok2 || x.Op != token.ADD {
						return nil, false
					}
					var out []string
					for i := range a {
						for j := range b {
							if len(a) > 1 && len(b) > 1 && i != j {
								continue
							}
							out = append(out, a[i]+b[j])
						}
					}
					return out, true
				}
				return nil, false
			}
			lokasi := fset.Position(c.Pos()).String()
			pola, ok := nilai(c.Args[0])
			if ok {
				for _, p := range pola {
					if polaDipantau(p) {
						hasil[p] = lokasi
					}
				}
				return
			}
			memuat := false
			ast.Inspect(c.Args[0], func(n ast.Node) bool {
				if b, ok := n.(*ast.BasicLit); ok && b.Kind == token.STRING {
					v, _ := strconv.Unquote(b.Value)
					for _, a := range awalanRuteDipantau {
						if strings.Contains(v, a) {
							memuat = true
						}
					}
				}
				return true
			})
			if memuat || modulWajib {
				t.Errorf("pola rute di %s tidak dapat dievaluasi secara statis; perluas ruteTerdaftarDariSumber atau sederhanakan pendaftarannya supaya tidak ada rute yang lolos tanpa klasifikasi", lokasi)
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if rs, ok := n.(*ast.RangeStmt); ok && exprStr(rs.X) == rangeIsian && strings.HasSuffix(slash, berkasIsian) {
				// Pastikan definisi f persis seperti yang diketahui; bila berubah, tes gagal.
				benar := false
				for _, st := range rs.Body.List {
					if as, ok := st.(*ast.AssignStmt); ok && len(as.Lhs) == 1 && exprStr(as.Lhs[0]) == "f" && len(as.Rhs) == 1 && exprStr(as.Rhs[0]) == definisiF {
						benar = true
					}
				}
				if !benar {
					t.Errorf("%s: definisi f di loop %s berubah (harus %s); perbarui ruteTerdaftarDariSumber", fset.Position(rs.Pos()), rangeIsian, definisiF)
					return false
				}
				var nilaiF []string
				for _, fi := range isianBaku {
					nilaiF = append(nilaiF, strings.TrimPrefix(fi.Rute, "/rme/laporan/"))
				}
				ast.Inspect(rs.Body, func(m ast.Node) bool {
					if c, ok := m.(*ast.CallExpr); ok {
						periksa(c, map[string][]string{"f": nilaiF})
					}
					return true
				})
				return false
			}
			if c, ok := n.(*ast.CallExpr); ok {
				periksa(c, nil)
			}
			return true
		})
	}
	return hasil
}

func exprStr(e ast.Expr) string {
	var sb strings.Builder
	var w func(e ast.Expr)
	w = func(e ast.Expr) {
		switch x := e.(type) {
		case *ast.Ident:
			sb.WriteString(x.Name)
		case *ast.SelectorExpr:
			w(x.X)
			sb.WriteString("." + x.Sel.Name)
		case *ast.CallExpr:
			w(x.Fun)
			sb.WriteString("(")
			for i, a := range x.Args {
				if i > 0 {
					sb.WriteString(", ")
				}
				w(a)
			}
			sb.WriteString(")")
		case *ast.BasicLit:
			sb.WriteString(x.Value)
		default:
			sb.WriteString("?")
		}
	}
	w(e)
	return sb.String()
}

// TestLaporanRuteTerklasifikasi: setiap rute terdaftar harus ada di tepat satu daftar tetap, dan sebaliknya.
func TestLaporanRuteTerklasifikasi(t *testing.T) {
	sumber := ruteTerdaftarDariSumber(t)
	if len(sumber) < 30 {
		t.Fatalf("hanya %d rute terbaca; pembacaan sumber rusak", len(sumber))
	}
	agregat := map[string]bool{}
	for _, r := range ruteAgregat {
		if agregat[r] {
			t.Errorf("rute %q dobel di ruteAgregat", r)
		}
		agregat[r] = true
	}
	var urut []string
	for r := range sumber {
		urut = append(urut, r)
	}
	sort.Strings(urut)
	for _, r := range urut {
		_, orang := rutePerOrang[r]
		switch {
		case agregat[r] && orang:
			t.Errorf("rute %q ada di ruteAgregat dan rutePerOrang sekaligus", r)
		case !agregat[r] && !orang:
			t.Errorf("rute baru %q (%s) harus diklasifikasi di ruteAgregat atau rutePerOrang; rute per orang wajib diberi aturan auth.IzinLaporanOrang di main.go", r, sumber[r])
		}
	}
	for r := range agregat {
		if _, ada := sumber[r]; !ada {
			t.Errorf("rute %q ada di ruteAgregat tetapi tidak terdaftar lagi di sumber", r)
		}
	}
	for r := range rutePerOrang {
		if _, ada := sumber[r]; !ada {
			t.Errorf("rute %q ada di rutePerOrang tetapi tidak terdaftar lagi di sumber", r)
		}
	}
	// Rute per orang di bawah /rme/laporan wajib punya aturan IzinLaporanOrang di main.go.
	b, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatal(err)
	}
	main := string(b)
	for r := range rutePerOrang {
		_, path, _ := strings.Cut(r, " ")
		path = strings.TrimSuffix(path, ".xlsx")
		if !strings.HasPrefix(path, "/rme/laporan/") {
			continue
		}
		if !strings.Contains(main, `{Awalan: "`+path+`", Izin: auth.IzinLaporanOrang}`) {
			t.Errorf("rute per orang %q belum punya aturan {Awalan: %q, Izin: auth.IzinLaporanOrang} di main.go", r, path)
		}
	}
}

// TestLaporanRutePerOrang: dinkes_bidang dan peran non-Puskesmas 403, akun berwenang lolos.
func TestLaporanRutePerOrang(t *testing.T) {
	srv := testServer(t)
	siapkanDataLintas(t, srv)
	bulan, _ := bulanLintas()
	klienAkun := map[string]*klien{}
	for _, u := range akunDitolakPerOrang {
		klienAkun[u] = masuk(t, srv, u)
	}
	var urut []string
	for r := range rutePerOrang {
		urut = append(urut, r)
	}
	sort.Strings(urut)
	for _, r := range urut {
		def := rutePerOrang[r]
		metode, path, _ := strings.Cut(r, " ")
		if metode != http.MethodGet {
			t.Errorf("%s: rute per orang non-GET belum didukung tes; tambahkan pemeriksaan", r)
			continue
		}
		path += strings.ReplaceAll(def.Param, "{bulan}", bulan)
		boleh := map[string]bool{}
		for _, u := range def.Boleh {
			boleh[u] = true
			if klienAkun[u] == nil {
				klienAkun[u] = masuk(t, srv, u)
			}
		}
		for _, u := range akunDitolakPerOrang {
			t.Run(u+" "+r, func(t *testing.T) {
				code, body, _ := klienAkun[u].get(t, path, nil)
				if boleh[u] {
					// Tanpa200: rute butuh parameter khusus (mis. /rme/klaim/cetak tanpa jenis => 404); yang dijaga hanya bukan 403 dan bukan 5xx.
					if def.Tanpa200 && code != http.StatusForbidden && code < 500 {
						return
					}
					if code != http.StatusOK {
						t.Fatalf("GET %s = %d, want 200", path, code)
					}
					return
				}
				if code != http.StatusForbidden {
					t.Fatalf("GET %s = %d, want 403", path, code)
				}
				if nik, nama := cekTanpaPasien(body); len(nik)+len(nama) > 0 {
					t.Errorf("respons 403 %s memuat data pasien: %v %v", path, nik, nama)
				}
			})
		}
	}
}

// TestLaporanRuteAgregat: dinkes_bidang mendapat 200 di rute agregat (GET) tanpa NIK 16 digit maupun nama pasien.
func TestLaporanRuteAgregat(t *testing.T) {
	srv := testServer(t)
	siapkanDataLintas(t, srv)
	for u := range akunLintasDinkes {
		k := masuk(t, srv, u)
		for _, r := range ruteAgregat {
			metode, path, _ := strings.Cut(r, " ")
			if metode != http.MethodGet {
				continue // POST agregat hanya diklasifikasi; perubahan data diuji di modul masing-masing
			}
			t.Run(u+" "+r, func(t *testing.T) {
				code, body, _ := k.get(t, path, nil)
				if code != http.StatusOK {
					t.Fatalf("GET %s = %d, want 200", path, code)
				}
				if strings.HasSuffix(path, ".xlsx") {
					body = teksXLSX(t, body)
				}
				nik, nama := cekTanpaPasien(body)
				if len(nik) > 0 || len(nama) > 0 {
					t.Errorf("rute agregat %s memuat data pasien: %s %s; mungkin ini rute per orang yang salah diklasifikasi", path, strings.Join(nik, "; "), strings.Join(nama, "; "))
				}
			})
		}
	}
}
