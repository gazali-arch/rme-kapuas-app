package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/laporan"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

const (
	dxHIVUji      = "B20.0"
	kfaARVUji     = "92000892" // Dolutegravir 50 mg
	namaARVUji    = "Dolutegravir"
	namaLabHIVUji = "Anti-HIV kualitatif (RDT)"
)

// bagian mengambil potongan HTML dari penanda awal sampai penanda akhir pertama sesudahnya. Gagal bila penanda awal
// tidak ada, supaya asersi negatif atas potongan kosong tidak lolos palsu.
func bagian(t *testing.T, page, awal, akhir string) string {
	t.Helper()
	i := strings.Index(page, awal)
	if i < 0 {
		t.Fatalf("penanda %q tidak ada di halaman", awal)
	}
	sisa := page[i:]
	j := strings.Index(sisa, akhir)
	if j < 0 {
		t.Fatalf("penutup %q tidak ada setelah %q", akhir, awal)
	}
	return sisa[:j]
}

// entriRM mengembalikan blok HTML seluruh entri kunjungan pada halaman rekam medis, satu per kunjungan.
func entriRM(page string) []string {
	var out []string
	for _, p := range strings.Split(page, `<li class="card rm-entri`)[1:] {
		if i := strings.Index(p, "</li>\n"); i >= 0 {
			p = p[:i]
		}
		out = append(out, p)
	}
	return out
}

// siapkanKunjunganHIV membuat kunjungan P-0008 yang diperiksa dokter1: diagnosis HIV dan non-HIV, resep ARV dan non-ARV,
// isian hiv_*, serta hasil lab tervalidasi (Anti-HIV sensitif dan GDS biasa). Mengembalikan ID kunjungan.
func siapkanKunjunganHIV(t *testing.T, srv *httptest.Server, poli string) (string, *klien) {
	t.Helper()
	vid := daftarCelah(t, srv, "pkm-mantangai", "P-0008", url.Values{"poli": {poli}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}})
	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	for _, kode := range []string{"J06.9", dxHIVUji} {
		if code, _ := dok.post(t, "/rme/poli/"+vid+"/dx", url.Values{"kode": {kode}}, nil); code != http.StatusSeeOther {
			t.Fatalf("tambah dx %s = %d", kode, code)
		}
	}
	for _, kfa := range []string{kfaARVUji, "92001267"} {
		if code, _ := dok.post(t, "/rme/poli/"+vid+"/resep", url.Values{"kfa": {kfa}}, nil); code != http.StatusSeeOther {
			t.Fatalf("tambah resep %s = %d", kfa, code)
		}
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/hiv", isianHIVUji, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan hiv = %d", code)
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/penunjang", url.Values{"lab": {"AHIV", "GDS"}}, nil); code != http.StatusSeeOther && code != http.StatusOK {
		t.Fatalf("simpan order lab = %d", code)
	}
	lab := masuk(t, srv, "lab1")
	f := url.Values{"aksi": {"validasi"}, "n_AHIV": {"Reaktif"}, "n_GDS": {"110"}, "pin": {auth.DemoPIN}}
	if code, page := lab.post(t, "/rme/lab/"+vid+"/simpan", f, nil); code != http.StatusSeeOther {
		t.Fatalf("validasi lab = %d %.200s", code, page)
	}
	return vid, dok
}

// displayDxHIV membaca teks diagnosis HIV (tanpa kode) dari layar dokter pemeriksa. Dipakai sebagai kata kunci negatif;
// gagal bila kosong supaya asersi negatif tidak lolos palsu.
func displayDxHIV(t *testing.T, page string) string {
	t.Helper()
	m := regexp.MustCompile(`<span class="mono">` + regexp.QuoteMeta(dxHIVUji) + `</span>\s*(?:<span>)?(?:<strong>[^<]*</strong> · )?([^<;]+)`).FindStringSubmatch(page)
	if m == nil || strings.TrimSpace(m[1]) == "" {
		t.Fatal("teks diagnosis HIV tidak ditemukan pada layar dokter pemeriksa")
	}
	return strings.TrimSpace(m[1])
}

// TestHIVRekamMedisDanLayarPeriksa: diagnosis HIV, resep pada kunjungan HIV, dan hasil lab sensitif hanya tampil bagi
// dokter pemeriksa; dokter lain, perawat, dan bidan melihat penyamaran, di rekam medis maupun layar periksa.
func TestHIVRekamMedisDanLayarPeriksa(t *testing.T) {
	srv := testServer(t)
	vid, dok := siapkanKunjunganHIV(t, srv, "UMUM|dr. Contoh A")

	// Dokter pemeriksa: semua tampil.
	_, rm, _ := dok.get(t, "/rme/poli/rm/P-0008", nil)
	ent := entriRM(rm)
	if len(ent) != 1 {
		t.Fatalf("entri rekam medis = %d, want 1", len(ent))
	}
	for _, want := range []string{dxHIVUji, namaARVUji, namaLabHIVUji, "Reaktif", "Glukosa sewaktu"} {
		if !strings.Contains(ent[0], want) {
			t.Errorf("rekam medis dokter pemeriksa tanpa %q", want)
		}
	}
	_, per, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil)
	teksDx := displayDxHIV(t, per)
	for _, want := range []string{namaLabHIVUji, "Reaktif"} {
		if !strings.Contains(bagian(t, per, `id="h-labhasil"`, "</table>"), want) {
			t.Errorf("layar periksa dokter pemeriksa: lab tanpa %q", want)
		}
	}
	if !strings.Contains(bagian(t, per, `id="h-resep"`, "</details>"), namaARVUji) {
		t.Error("layar periksa dokter pemeriksa tanpa resep ARV")
	}

	// Yang tidak berhak.
	lain := map[string]*klien{"dokter lain": masuk(t, srv, "kapus1"), "perawat": masuk(t, srv, "perawat1"), "bidan": masuk(t, srv, "bidan1")}
	sebagaiDokterKedua(t, lain["dokter lain"])
	lain["perawat"].get(t, "/rme/unit?u=pkm-mantangai", nil)
	lain["bidan"].get(t, "/rme/unit?u=pkm-mantangai", nil)
	for nama, k := range lain {
		// Rekam medis.
		code, rm, _ := k.get(t, "/rme/poli/rm/P-0008", nil)
		if code != http.StatusOK {
			t.Fatalf("%s: rekam medis = %d", nama, code)
		}
		ent := entriRM(rm)
		if len(ent) != 1 {
			t.Fatalf("%s: entri rekam medis = %d, want 1", nama, len(ent))
		}
		e := ent[0]
		for _, want := range []string{"Diagnosis sensitif", rajal.TeksLabSensitif, rajal.TeksResepHIV, "J06.9", "Glukosa sewaktu"} {
			if !strings.Contains(e, want) {
				t.Errorf("%s: rekam medis tanpa %q", nama, want)
			}
		}
		for _, bocor := range []string{"B20", teksDx, namaARVUji, namaLabHIVUji, "Reaktif", "HIV"} {
			if strings.Contains(e, bocor) {
				t.Errorf("%s: entri rekam medis memuat %q", nama, bocor)
			}
		}
		// Layar periksa: hanya bagian diagnosis, resep, dan hasil lab yang dinilai.
		code, per, _ := k.get(t, "/rme/poli/periksa/"+vid, nil)
		if code != http.StatusOK {
			t.Fatalf("%s: layar periksa = %d", nama, code)
		}
		dx := bagian(t, per, `<ol class="dx-list">`, "</ol>")
		resep := bagian(t, per, `id="h-resep"`, "</details>")
		lab := bagian(t, per, `id="h-labhasil"`, "</table>")
		if !strings.Contains(dx, "Diagnosis sensitif") || !strings.Contains(dx, "J06.9") || strings.Count(dx, "<li>") != 2 {
			t.Errorf("%s: daftar diagnosis tidak sesuai: %s", nama, dx)
		}
		if !strings.Contains(resep, rajal.TeksResepHIV) || strings.Contains(resep, "resep-row") {
			t.Errorf("%s: bagian resep tidak disamarkan", nama)
		}
		if !strings.Contains(lab, rajal.TeksLabSensitif) || !strings.Contains(lab, "Glukosa sewaktu") {
			t.Errorf("%s: bagian hasil lab tidak sesuai", nama)
		}
		for nm, isi := range map[string]string{"dx": dx, "resep": resep, "lab": lab} {
			for _, bocor := range []string{"B20", teksDx, namaARVUji, namaLabHIVUji, "Reaktif", "HIV"} {
				if strings.Contains(isi, bocor) {
					t.Errorf("%s: bagian %s layar periksa memuat %q", nama, nm, bocor)
				}
			}
		}
	}

	// Data tersimpan tidak berubah: setelah dilihat yang tak berhak, dokter pemeriksa masih melihat semuanya, dan
	// perawat yang menyimpan bagian lain tidak menghapus apa pun.
	lain["perawat"].post(t, "/rme/poli/"+vid+"/simpan/anamnesis", url.Values{"keluhan_utama": {"Batuk"}}, nil)
	_, per, _ = dok.get(t, "/rme/poli/periksa/"+vid, nil)
	if displayDxHIV(t, per) != teksDx || !strings.Contains(bagian(t, per, `id="h-resep"`, "</details>"), namaARVUji) ||
		!strings.Contains(bagian(t, per, `id="h-labhasil"`, "</table>"), "Reaktif") || !punyaBagianHIV(per) {
		t.Error("data HIV, resep, atau lab berubah setelah dilihat pengguna yang tak berhak")
	}
	_, rm, _ = dok.get(t, "/rme/poli/rm/P-0008", nil)
	if e := entriRM(rm)[0]; !strings.Contains(e, dxHIVUji) || !strings.Contains(e, namaARVUji) {
		t.Error("rekam medis dokter pemeriksa berubah setelah dilihat pengguna yang tak berhak")
	}
}

// TestHIVRekamMedisPoliTB: di Poli TB semua pemegang izin periksa berhak, jadi perawat melihat data HIV apa adanya.
func TestHIVRekamMedisPoliTB(t *testing.T) {
	srv := testServer(t)
	vid, _ := siapkanKunjunganHIV(t, srv, "TB|Ns. Contoh H")
	for _, user := range []string{"perawat1", "bidan1"} {
		k := masuk(t, srv, user)
		k.get(t, "/rme/unit?u=pkm-mantangai", nil)
		_, rm, _ := k.get(t, "/rme/poli/rm/P-0008", nil)
		ent := entriRM(rm)
		if len(ent) != 1 {
			t.Fatalf("%s: entri = %d", user, len(ent))
		}
		for _, want := range []string{dxHIVUji, namaARVUji, namaLabHIVUji} {
			if !strings.Contains(ent[0], want) {
				t.Errorf("%s: rekam medis Poli TB tanpa %q", user, want)
			}
		}
		if strings.Contains(ent[0], "Diagnosis sensitif") || strings.Contains(ent[0], rajal.TeksLabSensitif) {
			t.Errorf("%s: Poli TB disamarkan", user)
		}
		_, per, _ := k.get(t, "/rme/poli/periksa/"+vid, nil)
		if !strings.Contains(bagian(t, per, `id="h-labhasil"`, "</table>"), namaLabHIVUji) {
			t.Errorf("%s: layar periksa Poli TB tanpa hasil lab", user)
		}
	}
}

// TestHIVRekamMedisLintasMenyamarkan: rekam medis yang dibuka dari Puskesmas lain menyamarkan data HIV walau yang
// membuka adalah dokter pemeriksa kunjungan itu.
func TestHIVRekamMedisLintasMenyamarkan(t *testing.T) {
	srv := testServer(t)
	_, dok := siapkanKunjunganHIV(t, srv, "UMUM|dr. Contoh A")
	code, _, _ := dok.getTahan(t, "/rme/unit?u=pkm-palingkau")
	if code != http.StatusSeeOther {
		t.Fatalf("pindah unit = %d", code)
	}
	code, rm := dok.post(t, "/rme/poli/rm-lintas", formLintas("P-0008", DasarPasien), nil)
	if code != http.StatusOK {
		t.Fatalf("buka lintas = %d", code)
	}
	ent := entriRM(rm)
	if len(ent) != 1 || !strings.Contains(ent[0], "Diagnosis sensitif") {
		t.Fatalf("entri lintas tidak disamarkan: %d entri", len(ent))
	}
	for _, bocor := range []string{"B20", namaARVUji, namaLabHIVUji, "Reaktif", "HIV"} {
		if strings.Contains(ent[0], bocor) {
			t.Errorf("rekam medis lintas memuat %q", bocor)
		}
	}
	if !strings.Contains(ent[0], rajal.TeksLabSensitif) || !strings.Contains(ent[0], "J06.9") {
		t.Error("rekam medis lintas: lab terbatas atau diagnosis non-HIV tidak tampil")
	}
	// Audit pembukaan lintas tetap tercatat, tanpa entri VIEW data HIV (tidak ada yang ditampilkan).
	_, jejak, _ := masuk(t, srv, "admin1").get(t, "/rme/admin/jejak", nil)
	if strings.Contains(jejak, "VIEW rekam medis") {
		t.Error("pembukaan lintas yang disamarkan tidak boleh dicatat sebagai VIEW data HIV")
	}
}

// TestHIVRekamMedisAuditTanpaIsi: pembukaan rekam medis yang menampilkan data HIV atau lab sensitif kepada yang berhak
// dicatat satu kali (diredam), tanpa isi; yang tak berhak tidak menghasilkan entri.
func TestHIVRekamMedisAuditTanpaIsi(t *testing.T) {
	srv := testServer(t)
	_, dok := siapkanKunjunganHIV(t, srv, "UMUM|dr. Contoh A")
	admin := masuk(t, srv, "admin1")
	hitung := func() (int, string) {
		_, jejak, _ := admin.get(t, "/rme/admin/jejak", nil)
		return strings.Count(jejak, "VIEW rekam medis"), jejak
	}
	if n, _ := hitung(); n != 0 {
		t.Fatalf("entri VIEW rekam medis sebelum dibuka = %d", n)
	}
	lain := masuk(t, srv, "perawat1")
	lain.get(t, "/rme/unit?u=pkm-mantangai", nil)
	lain.get(t, "/rme/poli/rm/P-0008", nil)
	if n, _ := hitung(); n != 0 {
		t.Errorf("perawat (tak berhak) menghasilkan %d entri VIEW rekam medis", n)
	}
	dok.get(t, "/rme/poli/rm/P-0008", nil)
	dok.get(t, "/rme/poli/rm/P-0008", nil)
	n, jejak := hitung()
	if n != 1 {
		t.Errorf("entri VIEW rekam medis dokter pemeriksa = %d, want 1 (muat ulang diredam)", n)
	}
	var baris string
	for _, b := range strings.Split(jejak, "<tr>") {
		if strings.Contains(b, "VIEW rekam medis") {
			baris = b
		}
	}
	for _, want := range []string{"dokter1", "P-0008 bagian sensitif: HIV, lab sensitif"} {
		if !strings.Contains(baris, want) {
			t.Errorf("entri audit tanpa %q: %q", want, baris)
		}
	}
	// Hanya entri VIEW yang dinilai: jejak lain (mis. penambahan diagnosis) bukan bagian perubahan ini.
	for _, bocor := range []string{"B20", namaARVUji, namaLabHIVUji, "Reaktif", "Diagnosis", "J06"} {
		if strings.Contains(baris, bocor) {
			t.Errorf("entri VIEW rekam medis memuat isi %q", bocor)
		}
	}
}

// TestDxHIVSamaDenganLaporan: rajal.DxHIV adalah salinan laporan.DxHIV (siklus impor); keduanya harus sama.
func TestDxHIVSamaDenganLaporan(t *testing.T) {
	for _, kode := range []string{"", "B19", "B19.9", "B20", "B20.0", "B21.1", "B22.7", "B23.8", "B24", "B25", "Z20", "Z21", "Z21.0", "Z22", "A15.0", "J06.9"} {
		dx := []rajal.Dx{{Kode: kode}}
		if rajal.DxHIV(dx) != laporan.DxHIV(dx) {
			t.Errorf("kode %q: rajal.DxHIV = %v, laporan.DxHIV = %v", kode, rajal.DxHIV(dx), laporan.DxHIV(dx))
		}
	}
	if !rajal.DxHIV([]rajal.Dx{{Kode: "J06.9"}, {Kode: "B20.0"}}) || rajal.DxHIV(nil) {
		t.Error("DxHIV salah pada daftar campuran atau kosong")
	}
}

// TestHIVPoCTPustuHasilSensitifTerbatas: nakes Pustu bukan dokter pemeriksa dan bukan petugas Poli TB, jadi hasil PoCT
// Anti-HIV yang ia kerjakan sendiri tampil "terbatas" di layar periksa setelah tervalidasi; hasil non-sensitif tampil.
// Dampak aturan "semua lab bertanda Sensitif" yang menunggu konfirmasi Zali (docs/catatan-akses-hiv.md).
func TestHIVPoCTPustuHasilSensitifTerbatas(t *testing.T) {
	srv := testServer(t)
	pu := masuk(t, srv, "pustu1")
	if code, _, _ := pu.masukCoba(t, "pustu1", "demo"); code != http.StatusOK {
		t.Fatalf("masuk pustu1 = %d", code)
	}
	if code, _ := pu.post(t, "/rme/pustu/daftar", url.Values{"pasien": {"P-0002"}, "titik": {"upk-6203092005-03"}, "penjamin": {"UMUM"}, "layanan": {"pengobatan"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("daftar = %d", code)
	}
	_, page, _ := pu.get(t, "/rme/pustu", nil)
	m := regexp.MustCompile(`/rme/poli/(V-\d+)/mulai`).FindStringSubmatch(page)
	if m == nil {
		t.Fatal("kunjungan tidak tampil")
	}
	vid := m[1]
	pu.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	pu.post(t, "/rme/poli/"+vid+"/simpan/penunjang", url.Values{"lab": {"AHIV", "GDS"}}, nil)
	if code, _ := pu.post(t, "/rme/poli/"+vid+"/poct", url.Values{"poct_AHIV": {"Reaktif"}, "poct_GDS": {"120"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan hasil PoCT = %d", code)
	}
	_, page, _ = pu.get(t, "/rme/poli/periksa/"+vid, nil)
	lab := bagian(t, page, `id="h-labhasil"`, "</table>")
	if !strings.Contains(lab, rajal.TeksLabSensitif) || !strings.Contains(lab, "Glukosa sewaktu") {
		t.Errorf("hasil lab Pustu tidak sesuai: %s", lab)
	}
	for _, bocor := range []string{"Anti-HIV", "Reaktif"} {
		if strings.Contains(lab, bocor) {
			t.Errorf("hasil lab Pustu memuat %q", bocor)
		}
	}
}
