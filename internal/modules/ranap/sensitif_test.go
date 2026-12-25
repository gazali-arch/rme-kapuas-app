package ranap_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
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
)

const unitUji = "pkm-mantangai"

type bengkelSensitif struct {
	mux *http.ServeMux
	s   *ranap.Store
	rid string
}

// siapkanSensitif menyiapkan satu rawat inap yang diagnosis masuknya memuat B20 (HIV), A15.0 (TB), F20.0 (jiwa berat),
// dan J06.9 (tidak sensitif), lalu satu kunjungan lain yang menunggu diterima dengan diagnosis yang sama.
func siapkanSensitif(t *testing.T) bengkelSensitif {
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
	s := ranap.NewStore(rj, master(t))
	u := lk.UnitByID(unitUji)
	oleh := audit.Sebagai("dokter")
	buat := func(pid string) loket.Kunjungan {
		t.Helper()
		k, err := lk.DaftarKunjungan(u, pid, "UGD", "dr. Jaga Contoh", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
		if err != nil {
			t.Fatalf("DaftarKunjungan: %v", err)
		}
		for _, kode := range []string{"B20", "A15.0", "F20.0", "J06.9"} {
			if err := rj.TambahDx(k.ID, kode, "", oleh); err != nil {
				t.Fatalf("TambahDx %s: %v", kode, err)
			}
		}
		if err := rj.Simpan(k.ID, "akhir", map[string]string{"rtl": ranap.RTLRawatInap}, nil, oleh); err != nil {
			t.Fatalf("Simpan rtl: %v", err)
		}
		return k
	}
	diterima := buat("P-0008")
	buat("P-0001") // tetap menunggu diterima
	r, err := s.Masuk(context.Background(), u, diterima.ID, "U-1", "dr. Jaga Contoh", "Observasi", false, "Dr. Uji", oleh)
	if err != nil {
		t.Fatalf("Masuk: %v", err)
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
	mux := http.NewServeMux()
	ranap.New(cfg, rend, s).Routes(mux)
	return bengkelSensitif{mux: mux, s: s, rid: r.ID}
}

func (b bengkelSensitif) do(t *testing.T, peran, method, path string, f url.Values) (int, string) {
	t.Helper()
	var r *http.Request
	if f != nil {
		r = httptest.NewRequest(method, path, strings.NewReader(f.Encode()))
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	} else {
		r = httptest.NewRequest(method, path, nil)
	}
	sess := auth.Session{UserID: "u-" + peran, Nama: "Petugas " + peran, Aktif: auth.Penugasan{Peran: peran, FacilityID: unitUji}}
	r = r.WithContext(auth.WithSession(r.Context(), sess))
	w := httptest.NewRecorder()
	b.mux.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

var kodeSensitif = []string{"B20", "A15", "F20"}

func tanpaKodeSensitif(t *testing.T, nama, body string) {
	t.Helper()
	for _, k := range kodeSensitif {
		if strings.Contains(body, k) {
			t.Errorf("%s memuat kode sensitif %s", nama, k)
		}
	}
	if strings.Contains(body, "HIV") || strings.Contains(strings.ToLower(body), "skizofrenia") || strings.Contains(strings.ToLower(body), "tb lung") {
		t.Errorf("%s memuat nama diagnosis sensitif", nama)
	}
}

// TestRanapDiagnosisSensitifDisamarkan: perawat dan bidan tidak melihat kode atau nama diagnosis HIV/TB/jiwa berat di
// daftar calon, tab Masuk, dan isian awal; diagnosis non-sensitif tetap tampil; dokter melihat apa adanya; data utuh.
func TestRanapDiagnosisSensitifDisamarkan(t *testing.T) {
	b := siapkanSensitif(t)
	halaman := map[string]string{
		"daftar calon": "/rme/igd?tab=ranap",
		"tab masuk":    "/rme/ranap/" + b.rid + "?tab=masuk",
		"tab cppt":     "/rme/ranap/" + b.rid + "?tab=cppt",
		"tab pulang":   "/rme/ranap/" + b.rid + "?tab=pulang",
	}
	for _, peran := range []string{"perawat", "bidan", "dokter_gigi", "nakes_pustu"} {
		for nama, path := range halaman {
			code, body := b.do(t, peran, http.MethodGet, path, nil)
			if code != http.StatusOK && code != http.StatusNotFound {
				t.Fatalf("%s %s = %d", peran, nama, code)
			}
			if code == http.StatusNotFound {
				continue // nakes_pustu: bukan persalinan di titik layanannya
			}
			tanpaKodeSensitif(t, peran+" "+nama, body)
			if nama == "tab masuk" || nama == "daftar calon" {
				if !strings.Contains(body, rajal.TeksDxSensitif) {
					t.Errorf("%s %s: tidak memuat %q", peran, nama, rajal.TeksDxSensitif)
				}
				if !strings.Contains(body, "J06.9") {
					t.Errorf("%s %s: diagnosis non-sensitif J06.9 hilang", peran, nama)
				}
			}
		}
	}
	for nama, path := range halaman {
		code, body := b.do(t, "dokter", http.MethodGet, path, nil)
		if code != http.StatusOK {
			t.Fatalf("dokter %s = %d", nama, code)
		}
		if nama == "tab masuk" || nama == "daftar calon" {
			for _, k := range []string{"B20", "A15.0", "F20.0", "J06.9"} {
				if !strings.Contains(body, k) {
					t.Errorf("dokter %s: kode %s tidak tampil", nama, k)
				}
			}
		}
	}
	// Data tersimpan utuh.
	got, ok := b.s.Get(b.rid)
	if !ok || len(got.DxMasuk) != 4 || got.DxMasuk[0].Kode != "B20" || got.DxMasuk[1].Kode != "A15.0" || got.DxMasuk[2].Kode != "F20.0" {
		t.Errorf("DxMasuk berubah: %+v", got.DxMasuk)
	}
}

// TestRanapPulangDanKlaimTersamar: perawat memulangkan pasien tanpa melihat kode sensitif, tetapi kode itu tetap
// dibawa ke diagnosis pulang tersimpan; resume dan lembar klaim tersamar bagi perawat, apa adanya bagi dokter.
func TestRanapPulangDanKlaimTersamar(t *testing.T) {
	b := siapkanSensitif(t)
	// Bentuk isian awal diagnosis pulang bagi perawat: hanya kode non-sensitif.
	_, form := b.do(t, "perawat", http.MethodGet, "/rme/ranap/"+b.rid+"?tab=pulang", nil)
	if !strings.Contains(form, `value="J06.9"`) {
		t.Errorf("isian awal diagnosis pulang perawat harus hanya J06.9")
	}
	tanpaKodeSensitif(t, "form pulang perawat", form)

	code, body := b.do(t, "perawat", http.MethodPost, "/rme/ranap/"+b.rid+"/pulang", url.Values{
		"cara": {"SEMBUH"}, "kondisi": {"Membaik"}, "resume": {"Dirawat, membaik"}, "dx": {"J06.9"}})
	if code != http.StatusSeeOther {
		t.Fatalf("pulang = %d: %.300s", code, body)
	}
	got, _ := b.s.Get(b.rid)
	if got.Pulang == nil {
		t.Fatal("belum pulang")
	}
	var kode []string
	for _, d := range got.Pulang.Dx {
		kode = append(kode, d.Kode)
	}
	for _, want := range []string{"J06.9", "B20", "A15.0", "F20.0"} {
		if !strings.Contains(strings.Join(kode, ","), want) {
			t.Errorf("diagnosis pulang tersimpan %v tidak memuat %s", kode, want)
		}
	}
	for nama, path := range map[string]string{"resume": "/rme/ranap/" + b.rid + "?tab=pulang", "klaim": "/rme/ranap/" + b.rid + "/klaim"} {
		code, body := b.do(t, "perawat", http.MethodGet, path, nil)
		if code != http.StatusOK {
			t.Fatalf("perawat %s = %d", nama, code)
		}
		tanpaKodeSensitif(t, "perawat "+nama, body)
		if !strings.Contains(body, rajal.TeksDxSensitif) || !strings.Contains(body, "J06.9") {
			t.Errorf("perawat %s: potongan diagnosis tersamar atau J06.9 tidak ada", nama)
		}
		code, body = b.do(t, "dokter", http.MethodGet, path, nil)
		if code != http.StatusOK {
			t.Fatalf("dokter %s = %d", nama, code)
		}
		if !strings.Contains(body, "B20") || !strings.Contains(body, "A15.0") || !strings.Contains(body, "F20.0") {
			t.Errorf("dokter %s: kode sensitif tidak tampil", nama)
		}
	}
}

func TestSamarkanDx(t *testing.T) {
	in := []rajal.Dx{{Kode: "B20", Display: "HIV"}, {Kode: "J06.9", Display: "ISPA"}, {Kode: "A15.0", Display: "TB"}, {Kode: "F20.9", Display: "Skizofrenia"}}
	out := ranap.SamarkanDx(in)
	if len(out) != 4 || out[1] != in[1] {
		t.Fatalf("out = %+v", out)
	}
	for _, i := range []int{0, 2, 3} {
		if out[i].Kode != "" || out[i].Display != rajal.TeksDxSensitif {
			t.Errorf("out[%d] = %+v", i, out[i])
		}
	}
	if in[0].Kode != "B20" {
		t.Error("masukan berubah")
	}
	if ranap.BolehDxSensitif(auth.Session{}, false) || ranap.BolehDxSensitif(auth.Session{Aktif: auth.Penugasan{Peran: "perawat"}}, true) || !ranap.BolehDxSensitif(auth.Session{Aktif: auth.Penugasan{Peran: "dokter"}}, true) {
		t.Error("BolehDxSensitif salah")
	}
}
