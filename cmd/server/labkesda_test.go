package main

import (
	"encoding/json"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/labkesda"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// kunjunganLab mendaftarkan kunjungan pasien contoh P-0008 di Puskesmas Mantangai dan memesan GDS dan HB.
func kunjunganLab(t *testing.T, k func(user string) *klien) string {
	t.Helper()
	lk := k("loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar gagal: %q", h.Get("Location"))
	}
	dok := k("dokter1")
	dok.post(t, "/rme/poli/"+m[1]+"/mulai", nil, nil)
	if code, _ := dok.post(t, "/rme/poli/"+m[1]+"/simpan/penunjang", url.Values{"lab": {"GDS", "HB"}}, nil); code != http.StatusSeeOther && code != http.StatusOK {
		t.Fatalf("simpan order lab = %d", code)
	}
	return m[1]
}

func rujukKode(t *testing.T, h http.Header) string {
	t.Helper()
	m := regexp.MustCompile(`kode=(LAB-\d{4}-\d{4})`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("rujukan tanpa kode: %q", h.Get("Location"))
	}
	return m[1]
}

// TestLabkesdaAlurSpesimen: rujukan dari lab Puskesmas, penerimaan, pengisian hasil, validasi PJ dengan PIN, dan hasil
// masuk ke kunjungan pengirim sebagai hasil tervalidasi.
func TestLabkesdaAlurSpesimen(t *testing.T) {
	srv := testServer(t)
	vid := kunjunganLab(t, func(u string) *klien { return masuk(t, srv, u) })
	lab := masuk(t, srv, "lab1")

	if _, page, _ := lab.get(t, "/rme/lab/"+vid, nil); !strings.Contains(page, "Rujuk ke Labkesda") {
		t.Error("halaman hasil lab harus menawarkan rujukan ke Labkesda")
	}
	for nama, f := range map[string]url.Values{"tanpa pilihan": {}, "tes asing": {"tes": {"XYZ"}}} {
		if code, _ := lab.post(t, "/rme/lab/"+vid+"/rujuk", f, nil); code != http.StatusUnprocessableEntity {
			t.Errorf("rujuk %s = %d, want 422", nama, code)
		}
	}
	code, _, h := lab.do(t, lab.tahan, http.MethodPost, "/rme/lab/"+vid+"/rujuk", url.Values{"tes": {"GDS", "HB"}}, nil)
	if code != http.StatusSeeOther {
		t.Fatalf("rujuk = %d", code)
	}
	kode := rujukKode(t, h)
	if code, page := lab.post(t, "/rme/lab/"+vid+"/rujuk", url.Values{"tes": {"GDS"}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(page, "sudah dirujuk") {
		t.Errorf("rujuk ganda = %d", code)
	}
	if _, page, _ := lab.get(t, "/rme/lab/rujukan?ok=1&kode="+kode, nil); !strings.Contains(page, kode) || !strings.Contains(page, "Dikirim") {
		t.Error("halaman rujukan Puskesmas harus memuat kode dan status Dikirim")
	}

	// Akses: hanya analis yang bertugas di Labkesda.
	for _, user := range []string{"lab1", "dokter1", "kapus1", "apoteker1", "gfk1", "dinkes1", "loket1"} {
		if code, _, _ := masuk(t, srv, user).get(t, "/labkesda", nil); code != http.StatusForbidden {
			t.Errorf("%s membuka /labkesda = %d, want 403", user, code)
		}
	}
	if code, _, h := tamu(t, srv).getTahan(t, "/labkesda"); code != http.StatusSeeOther || !strings.HasPrefix(h.Get("Location"), "/login/labkesda?next=") {
		t.Errorf("tanpa sesi = %d %q", code, h.Get("Location"))
	}
	lk := tamu(t, srv)
	if code, j := masukPortal(t, lk, "labkesda", "labkesda1", "demo"); code != http.StatusOK || !j.OK {
		t.Fatalf("masuk labkesda1 = %d %+v", code, j)
	}
	// Petugas Labkesda tidak membuka layar RME Puskesmas.
	if code, _, h := lk.getTahan(t, "/rme/lab"); code != http.StatusSeeOther || h.Get("Location") != "/labkesda" {
		t.Errorf("labkesda1 membuka /rme/lab = %d %q, want 303 ke /labkesda", code, h.Get("Location"))
	}
	for _, path := range []string{"/rme/loket/pasien", "/rme/poli", "/rme/apotek"} {
		if code, _, _ := lk.getTahan(t, path); code != http.StatusSeeOther {
			t.Errorf("labkesda1 membuka %s = %d, want 303", path, code)
		}
	}
	if code, _ := lk.post(t, "/rme/lab/"+vid+"/simpan", url.Values{"aksi": {"simpan"}, "n_GDS": {"100"}}, nil); code != http.StatusForbidden {
		t.Errorf("labkesda1 mengisi hasil lab Puskesmas = %d, want 403", code)
	}

	_, page, _ := lk.get(t, "/labkesda", nil)
	if !strings.Contains(page, kode) || !strings.Contains(page, "P*** D***") || strings.Contains(page, "Paulus Dummy") || strings.Contains(page, "9999000000000008") {
		t.Error("daftar Labkesda harus memuat kode dan nama tersamar tanpa identitas lengkap")
	}
	if code, _, h := lk.getTahan(t, "/labkesda/cari?kode="+strings.ToLower(kode)); code != http.StatusSeeOther || h.Get("Location") != "/labkesda/spesimen/"+kode {
		t.Errorf("cari kode huruf kecil = %d %q", code, h.Get("Location"))
	}
	if code, _, h := lk.getTahan(t, "/labkesda/cari?kode=LAB-1999-0001"); code != http.StatusSeeOther || !strings.Contains(h.Get("Location"), "galat=1") {
		t.Errorf("cari kode asing = %d %q", code, h.Get("Location"))
	}
	base := "/labkesda/spesimen/" + kode
	// Sebelum diterima: tidak dapat diisi atau divalidasi.
	if code, _ := lk.post(t, base+"/hasil", url.Values{"n_GDS": {"100"}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("isi hasil sebelum diterima = %d, want 422", code)
	}
	if code, _ := lk.post(t, base+"/validasi", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("validasi sebelum diterima = %d, want 422", code)
	}
	if code, _ := lk.post(t, base+"/terima", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("terima = %d", code)
	}
	if code, _ := lk.post(t, base+"/terima", nil, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("terima dua kali = %d, want 422", code)
	}
	// Hasil sebagian tetap DITERIMA; validasi ditolak.
	if code, _ := lk.post(t, base+"/hasil", url.Values{"n_GDS": {"100"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("isi sebagian = %d", code)
	}
	if code, p := lk.post(t, base+"/validasi", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(p, "Isi semua hasil") {
		t.Errorf("validasi hasil sebagian = %d", code)
	}
	if code, p := lk.post(t, base+"/hasil", url.Values{"n_GDS": {"abc"}, "n_HB": {"14"}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(p, "tidak sah") {
		t.Errorf("nilai tak sah = %d", code)
	}
	if code, _ := lk.post(t, base+"/hasil", url.Values{"n_GDS": {"100"}, "n_HB": {"14"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("isi lengkap = %d", code)
	}
	if _, p, _ := lk.get(t, base, nil); !strings.Contains(p, "Validasi PJ Laboratorium") {
		t.Error("hasil lengkap harus menunggu validasi PJ")
	}
	// Belum divalidasi: hasil belum terlihat di kunjungan Puskesmas.
	if _, p, _ := lab.get(t, "/rme/lab/"+vid, nil); strings.Contains(p, "PJ Labkesda") {
		t.Error("hasil belum boleh masuk ke kunjungan sebelum validasi")
	}
	for _, pin := range []string{"000000", ""} {
		if code, _ := lk.post(t, base+"/validasi", url.Values{"pin": {pin}}, nil); code != http.StatusUnprocessableEntity {
			t.Errorf("validasi PIN %q = %d, want 422", pin, code)
		}
	}
	// Tanpa daftar periksa lengkap, validasi ditolak walau PIN benar.
	if code, p := lk.post(t, base+"/validasi", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(p, "Centang semua butir") {
		t.Fatalf("validasi tanpa daftar periksa = %d", code)
	}
	cek := url.Values{"pin": {auth.DemoPIN}}
	for _, it := range labkesda.CeklisValidasi {
		cek.Set("cek_"+it.Kode, "1")
	}
	if code, _ := lk.post(t, base+"/validasi", cek, nil); code != http.StatusSeeOther {
		t.Fatalf("validasi = %d", code)
	}
	if _, p, _ := lk.get(t, base, nil); !strings.Contains(p, "Selesai") {
		t.Error("spesimen harus Selesai")
	}
	// Terkunci setelah selesai.
	for _, aksi := range []string{"terima", "hasil", "validasi", "tolak"} {
		if code, _ := lk.post(t, base+"/"+aksi, url.Values{"n_GDS": {"90"}, "pin": {auth.DemoPIN}, "alasan": {"alasan panjang"}}, nil); code != http.StatusUnprocessableEntity {
			t.Errorf("%s setelah selesai = %d, want 422", aksi, code)
		}
	}
	// Hasil masuk ke RME Puskesmas pengirim sebagai hasil tervalidasi atas nama PJ Labkesda.
	if _, p, _ := lab.get(t, "/rme/lab/"+vid, nil); !strings.Contains(p, "PJ Labkesda: ATLM Labkesda Contoh") || !strings.Contains(p, "Dikerjakan Labkesda") {
		t.Error("hasil Labkesda harus tampil di kunjungan Puskesmas pengirim")
	}
	if _, p, _ := lab.get(t, "/rme/lab/rujukan", nil); !strings.Contains(p, "Selesai") {
		t.Error("rujukan Puskesmas harus menunjukkan Selesai")
	}
	// Puskesmas lain tidak melihat rujukan ini.
	if code, _, _ := lab.get(t, "/rme/lab/rujukan", nil); code != http.StatusOK {
		t.Errorf("rujukan = %d", code)
	}
}

// TestLabkesdaTolakDanRujukUlang: spesimen ditolak dengan alasan, lalu Puskesmas boleh merujuk ulang.
func TestLabkesdaTolakDanRujukUlang(t *testing.T) {
	srv := testServer(t)
	vid := kunjunganLab(t, func(u string) *klien { return masuk(t, srv, u) })
	lab := masuk(t, srv, "lab1")
	_, _, h := lab.do(t, lab.tahan, http.MethodPost, "/rme/lab/"+vid+"/rujuk", url.Values{"tes": {"GDS"}}, nil)
	kode := rujukKode(t, h)
	lk := tamu(t, srv)
	if code, j := masukPortal(t, lk, "labkesda", "labkesda1", "demo"); code != http.StatusOK || !j.OK {
		t.Fatalf("masuk = %d %+v", code, j)
	}
	base := "/labkesda/spesimen/" + kode
	if code, p := lk.post(t, base+"/tolak", url.Values{"alasan": {"x"}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(p, "minimal 5 huruf") {
		t.Errorf("alasan pendek = %d", code)
	}
	if code, _ := lk.post(t, base+"/tolak", url.Values{"alasan": {"Volume sampel kurang"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("tolak = %d", code)
	}
	if _, p, _ := lk.get(t, base, nil); !strings.Contains(p, "Volume sampel kurang") || !strings.Contains(p, "Ditolak") {
		t.Error("alasan penolakan harus tampil")
	}
	if code, _ := lk.post(t, base+"/terima", nil, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("terima spesimen ditolak = %d, want 422", code)
	}
	code, _, h := lab.do(t, lab.tahan, http.MethodPost, "/rme/lab/"+vid+"/rujuk", url.Values{"tes": {"GDS"}}, nil)
	if code != http.StatusSeeOther || rujukKode(t, h) == kode {
		t.Errorf("rujuk ulang = %d %q, harus kode baru", code, h.Get("Location"))
	}
	if code, _, _ := lk.get(t, "/labkesda/spesimen/LAB-1999-0001", nil); code != http.StatusNotFound {
		t.Errorf("spesimen tak ada = %d, want 404", code)
	}
}

// masukPortal masuk lewat /login/<portal> dan mengembalikan jawabannya.
func masukPortal(t *testing.T, k *klien, portal, user, sandi string) (int, jawabMasuk) {
	t.Helper()
	code, body, _ := k.do(t, k.tahan, http.MethodPost, "/login/"+portal, url.Values{"username": {user}, "password": {sandi}}, nil)
	var j jawabMasuk
	if err := json.Unmarshal([]byte(body), &j); err != nil {
		t.Fatalf("jawaban masuk bukan JSON: %v (%s)", err, body)
	}
	return code, j
}
