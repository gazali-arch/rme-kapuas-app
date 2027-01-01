package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/dokumen"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

// TestPustuAlur: nakes Pustu masuk langsung ke halaman desanya, mendaftarkan pasien di titik layanan, memeriksa
// lewat layar pemeriksaan yang sama, dan hanya membuka kunjungan di desanya. Antrean poli dan UGD Puskesmas
// tertutup bagi nakes Pustu; kunjungan Pustu tidak tampil di Loket Puskesmas.
func TestPustuAlur(t *testing.T) {
	srv := testServer(t)
	pu := tamu(t, srv)
	code, j, _ := pu.masukCoba(t, "pustu1", "demo")
	if code != http.StatusOK || !j.OK || j.Next != "/rme/pustu" {
		t.Fatalf("masuk pustu1 = %d %+v, harus ke /rme/pustu", code, j)
	}
	code, page, _ := pu.get(t, "/rme/pustu", nil)
	if code != http.StatusOK || !strings.Contains(page, "Desa Pulau Kaladan") || !strings.Contains(page, "Pustu Pulau Kaladan") {
		t.Fatalf("halaman Pustu = %d, harus memuat desa dan titik layanan", code)
	}
	if _, page, _ := pu.get(t, "/rme/pustu?q=RM-100002", nil); !strings.Contains(page, "Budi Santoso Dummy") {
		t.Fatal("pencarian pasien dari Pustu tidak menemukan RM-100002")
	}
	if code, _ := pu.post(t, "/rme/pustu/daftar", url.Values{"pasien": {"P-0002"}, "titik": {"upk-6203092005-03"}, "penjamin": {"UMUM"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("daftar kunjungan Pustu = %d", code)
	}
	_, page, _ = pu.get(t, "/rme/pustu", nil)
	m := regexp.MustCompile(`/rme/poli/(V-\d+)/mulai`).FindStringSubmatch(page)
	if m == nil || !strings.Contains(page, "Budi Santoso Dummy") {
		t.Fatal("kunjungan Pustu hari ini tidak tampil")
	}
	vid := m[1]
	if code, _ := pu.post(t, "/rme/poli/"+vid+"/mulai", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("mulai periksa Pustu = %d", code)
	}
	if code, page, _ := pu.get(t, "/rme/poli/periksa/"+vid, nil); code != http.StatusOK || !strings.Contains(page, "Kembali ke Pustu") ||
		!strings.Contains(page, "Pustu mengerjakan pemeriksaan PoCT sendiri") || !strings.Contains(page, `name="lab"`) || strings.Contains(page, `value="TG"`) {
		t.Fatalf("layar periksa Pustu = %d, harus menawarkan pemeriksaan PoCT saja", code)
	}
	pu.post(t, "/rme/poli/"+vid+"/simpan/penunjang", url.Values{"lab": {"GDS"}}, nil)

	// Retribusi pasien umum diterima di Pustu, lalu disetor ke Puskesmas.
	if code, _ := pu.post(t, "/rme/pustu/bayar/"+vid, nil, nil); code != http.StatusSeeOther {
		t.Fatalf("terima retribusi = %d", code)
	}
	if code, page, _ := pu.get(t, "/rme/pustu/kuitansi/"+vid, nil); code != http.StatusOK || !strings.Contains(page, "KW/") || !strings.Contains(page, "Bd. Pustu Contoh") {
		t.Errorf("kuitansi Pustu = %d", code)
	}
	if code, _ := pu.post(t, "/rme/pustu/setor", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("setor = %d", code)
	}
	if _, page, _ := pu.get(t, "/rme/pustu", nil); !strings.Contains(page, "Menunggu diterima kasir") {
		t.Error("setoran harus tampil menunggu diterima kasir")
	}
	if code, _ := pu.post(t, "/rme/poli/"+vid+"/dx", url.Values{"kode": {"J06.9"}}, nil); code >= 400 {
		t.Fatalf("diagnosis dari Pustu = %d", code)
	}
	// Apoteker mengirim obat ke Pustu desa ini; resep Pustu memakai obat yang sama.
	ap := masuk(t, srv, "apoteker1")
	_, page, _ = ap.get(t, "/rme/apotek/distribusi", nil)
	const kfa = "92001267" // Paracetamol 500 mg (paket resep contoh, ada di stok contoh)
	mb := regexp.MustCompile(`(?s)KFA ` + kfa + `</span></td>\s*<td class="mono small">[^<]*</td>.*?name="j_(\d+)"`).FindStringSubmatch(page)
	if mb == nil {
		t.Fatal("halaman distribusi Apotek harus memuat batch Paracetamol yang dapat dikirim")
	}
	batchID := mb[1]
	if code, body := ap.post(t, "/rme/apotek/distribusi", url.Values{"desa": {"62.03.09.2005"}, "j_" + batchID: {"12"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("kirim obat ke Pustu = %d: %.300s", code, body)
	}
	if code, _ := pu.post(t, "/rme/poli/"+vid+"/resep", url.Values{"kfa": {kfa}}, nil); code != http.StatusSeeOther {
		t.Fatalf("resep dari Pustu = %d", code)
	}
	if code, _ := pu.post(t, "/rme/poli/"+vid+"/resep/0/ubah", url.Values{"dosis": {"3 x 1"}, "aturan": {"sesudah makan"}, "jumlah": {"10"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("lengkapi resep Pustu = %d", code)
	}
	if code, _ := pu.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"tetap": {"1"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesaikan pemeriksaan Pustu = %d", code)
	}
	// Kiriman diterima ke sub-stok desa, lalu obat diserahkan dari sub-stok desa.
	_, page, _ = pu.get(t, "/rme/pustu", nil)
	kr := regexp.MustCompile(`/rme/pustu/kiriman/([^/"]+)/terima`).FindStringSubmatch(page)
	if kr == nil {
		t.Fatal("kiriman obat harus tampil di halaman Pustu")
	}
	if code, _ := pu.post(t, "/rme/pustu/kiriman/"+kr[1]+"/terima", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("terima kiriman = %d", code)
	}
	if _, page, _ := pu.get(t, "/rme/pustu", nil); !strings.Contains(page, `href="/rme/pustu/obat/`+vid+`"`) || !strings.Contains(page, "Obat di Pustu Desa Pulau Kaladan") {
		t.Fatal("halaman Pustu harus menawarkan Serahkan obat dan menampilkan sub-stok desa")
	}
	if code, page, _ := pu.get(t, "/rme/pustu/obat/"+vid, nil); code != http.StatusOK || !strings.Contains(page, "sub-stok desa") {
		t.Fatalf("layar serahkan obat Pustu = %d", code)
	}
	if code, _ := pu.post(t, "/rme/pustu/obat/"+vid, url.Values{"penerima": {"Pasien sendiri"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("serahkan obat Pustu = %d", code)
	}
	if _, page, _ := pu.get(t, "/rme/pustu/obat/"+vid, nil); !strings.Contains(page, "Obat sudah diserahkan") {
		t.Error("penyerahan obat Pustu harus tercatat")
	}
	if code, _, _ := ap.get(t, "/rme/apotek/resep/"+vid, nil); code != http.StatusNotFound {
		t.Errorf("Apotek membuka resep Pustu = %d, want 404 (diserahkan dari sub-stok desa)", code)
	}
	if _, page, _ := ap.get(t, "/rme/apotek/distribusi", nil); !strings.Contains(page, "Diterima") {
		t.Error("riwayat distribusi Apotek harus menunjukkan kiriman diterima")
	}
	if _, page, _ := pu.get(t, "/rme/kinerja", nil); !strings.Contains(page, "Kunjungan Sakit") || !strings.Contains(page, "Pustu Pulau Kaladan") {
		t.Error("Jejak Layanan Saya nakes Pustu harus memuat kunjungan yang ditandatangani dan tempat layanannya")
	}

	// Kunjungan gedung Puskesmas tidak dapat dibuka nakes Pustu.
	lk := masuk(t, srv, "loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	g := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if g == nil {
		t.Fatalf("daftar di Loket gagal: %q", h.Get("Location"))
	}
	if code, _, _ := pu.get(t, "/rme/poli/periksa/"+g[1], nil); code != http.StatusNotFound {
		t.Errorf("nakes Pustu membuka kunjungan gedung = %d, want 404", code)
	}
	if code, _ := pu.post(t, "/rme/poli/"+g[1]+"/dx", url.Values{"kode": {"J06.9"}}, nil); code != http.StatusNotFound {
		t.Errorf("nakes Pustu mengubah kunjungan gedung = %d, want 404", code)
	}
	for _, path := range []string{"/rme/poli", "/rme/igd", "/rme/loket", "/rme/apotek"} {
		if code, _, _ := pu.get(t, path, nil); code != http.StatusForbidden {
			t.Errorf("nakes Pustu membuka %s = %d, want 403", path, code)
		}
	}
	if _, page, _ := lk.get(t, "/rme/loket/antrean", nil); strings.Contains(page, vid) {
		t.Error("kunjungan Pustu tidak boleh tampil di antrean Loket Puskesmas")
	}
	_, page, _ = lk.get(t, "/rme/loket/kasir", nil)
	st := regexp.MustCompile(`name="no" value="(ST/[^"]+)"`).FindStringSubmatch(page)
	if st == nil {
		t.Fatal("kasir Puskesmas harus melihat setoran retribusi Pustu")
	}
	if code, _ := lk.post(t, "/rme/loket/kasir/setoran-pustu", url.Values{"no": {st[1]}}, nil); code != http.StatusSeeOther {
		t.Fatalf("kasir menerima setoran = %d", code)
	}
	if _, page, _ := pu.get(t, "/rme/pustu", nil); !strings.Contains(page, "Diterima kasir") {
		t.Error("nakes Pustu harus melihat setoran sudah diterima kasir")
	}
	// Dokter Puskesmas induk tetap boleh membuka kunjungan Pustu (pembinaan jejaring), tetapi tidak membuka halaman Pustu.
	dok := masuk(t, srv, "dokter1")
	if code, _, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil); code != http.StatusOK {
		t.Errorf("dokter membuka kunjungan Pustu = %d, want 200", code)
	}
	if code, _, _ := dok.get(t, "/rme/pustu", nil); code != http.StatusForbidden {
		t.Errorf("dokter membuka halaman Pustu = %d, want 403", code)
	}
}

// TestPustuPasienBaru: nakes Pustu mendaftarkan pasien baru dengan validasi yang sama dengan Loket.
func TestPustuPasienBaru(t *testing.T) {
	srv := testServer(t)
	pu := masuk(t, srv, "pustu1")
	if code, page := pu.post(t, "/rme/pustu/baru", url.Values{"nama": {"A"}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(page, "Nama lengkap wajib") {
		t.Fatalf("pasien baru tidak lengkap = %d", code)
	}
	code, _, h := pu.do(t, pu.tahan, http.MethodPost, "/rme/pustu/baru", url.Values{"nama": {"Warga Pustu Dummy"}, "jk": {"P"},
		"tempat_lahir": {"Mantangai"}, "tgl_lahir": {"2024-05-01"}, "alamat": {"RT 01"}, "desa": {"Pulau Kaladan"}, "nama_ibu": {"Ibu Warga Pustu Dummy"}}, nil)
	if code != http.StatusSeeOther || !strings.HasPrefix(h.Get("Location"), "/rme/pustu?q=RM-") {
		t.Fatalf("simpan pasien baru = %d %q", code, h.Get("Location"))
	}
	if _, page, _ := pu.get(t, h.Get("Location"), nil); !strings.Contains(page, "Warga Pustu Dummy") {
		t.Error("pasien baru harus langsung ditemukan untuk didaftarkan")
	}
}

// TestPustuMasukLewatPortalPustu: menu "Masuk Petugas, Pustu/UPKDK" memakai akun sungguhan yang sama dengan RME,
// lalu langsung ke halaman desa nakes Pustu (sebelumnya masih login simulasi).
func TestPustuMasukLewatPortalPustu(t *testing.T) {
	srv := testServer(t)
	k := tamu(t, srv)
	if code, page, _ := k.get(t, "/login/pustu", nil); code != http.StatusOK || !strings.Contains(page, "pustu1") {
		t.Fatalf("halaman masuk Pustu = %d, harus menyebut akun contoh pustu1", code)
	}
	code, body, _ := k.do(t, k.tahan, http.MethodPost, "/login/pustu", url.Values{"username": {"pustu1"}, "password": {"demo"}, "unit": {"Puskesmas Mantangai"}}, nil)
	if code != http.StatusOK || !strings.Contains(body, `"/rme/pustu"`) {
		t.Fatalf("masuk lewat portal Pustu = %d %s", code, body)
	}
	code, page, _ := k.get(t, "/rme/pustu", nil)
	if code != http.StatusOK || !strings.Contains(page, "Desa Pulau Kaladan") {
		t.Errorf("halaman Pustu setelah masuk = %d", code)
	}
	// Layout e-Pustu khusus HP/tablet (AGENTS 2: mobile_offline.html) dengan indikator koneksi dan menu bawah.
	for _, want := range []string{`class="app m-app"`, `id="koneksi"`, `class="m-nav"`, `href="/login/pustu"`} {
		if !strings.Contains(page, want) {
			t.Errorf("halaman Pustu tanpa %q", want)
		}
	}
	if strings.Contains(page, `id="menubar"`) {
		t.Error("halaman Pustu tidak memakai bilah menu RME")
	}
}

// TestPustuKunjunganSehatDanRekap: Pustu melayani kunjungan sehat (layar Kunjungan Sehat yang sama dengan Puskesmas),
// dan Puskesmas induk melihat rekap per titik layanan.
func TestPustuKunjunganSehatDanRekap(t *testing.T) {
	srv := testServer(t)
	pu := masuk(t, srv, "pustu1")
	if code, _ := pu.post(t, "/rme/pustu/daftar", url.Values{"pasien": {"P-0001"}, "titik": {"upk-6203092005-03"}, "penjamin": {"BPJS"}, "jenis": {"Sehat"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("daftar kunjungan sehat = %d", code)
	}
	_, page, _ := pu.get(t, "/rme/pustu", nil)
	m := regexp.MustCompile(`/rme/poli/(V-\d+)/mulai`).FindStringSubmatch(page)
	if m == nil || !strings.Contains(page, "Sehat") || !strings.Contains(page, "Titik Layanan (Pustu/Polindes/Poskesdes)") {
		t.Fatal("kunjungan sehat dan rekap titik layanan harus tampil di halaman Pustu")
	}
	pu.post(t, "/rme/poli/"+m[1]+"/mulai", nil, nil)
	if code, page, _ := pu.get(t, "/rme/poli/periksa/"+m[1], nil); code != http.StatusOK || !strings.Contains(page, "Kunjungan Sehat") || !strings.Contains(page, "Kembali ke Pustu") {
		t.Errorf("layar kunjungan sehat Pustu = %d", code)
	}
	kp := masuk(t, srv, "kapus1")
	if code, page, _ := kp.get(t, "/rme/laporan/jejaring", nil); code != http.StatusOK || !strings.Contains(page, "Pustu Pulau Kaladan") || !strings.Contains(page, "Polindes") {
		t.Errorf("rekap Pustu untuk Kapus = %d", code)
	}
	if code, _, _ := pu.get(t, "/rme/laporan/jejaring", nil); code != http.StatusForbidden {
		t.Errorf("nakes Pustu membuka rekap Puskesmas = %d, want 403", code)
	}
}

// TestLoncengPemberitahuan: isi lonceng menurut peran aktif (tanpa nama pasien), dan aliran SSE mengirim ringkasan.
func TestLoncengPemberitahuan(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	dok := masuk(t, srv, "dokter1")
	code, body, _ := dok.get(t, "/rme/notifikasi", nil)
	if code != http.StatusOK || !strings.Contains(body, "pasien menunggu di Rawat Jalan") || strings.Contains(body, "Paulus") {
		t.Fatalf("lonceng dokter = %d %s", code, body)
	}
	if _, body, _ := lk.get(t, "/rme/notifikasi", nil); strings.Contains(body, "Rawat Jalan") || !strings.Contains(body, "tagihan belum dibayar") {
		t.Errorf("lonceng loket harus memuat tagihan, bukan antrean klinis: %s", body)
	}
	if _, page, _ := dok.get(t, "/rme/poli", nil); !strings.Contains(page, `data-notif="/rme/notifikasi"`) || strings.Contains(page, "(contoh)\" aria-expanded") {
		t.Error("lonceng di header harus memakai data sungguhan")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/rme/notifikasi/sse", nil)
	req.Header.Set("Accept", "text/event-stream")
	resp, err := dok.ikuti.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type SSE = %q", ct)
	}
	buf := make([]byte, 0, 4096)
	tmp := make([]byte, 1024)
	for !strings.Contains(string(buf), "event: ringkasan") {
		n, err := resp.Body.Read(tmp)
		buf = append(buf, tmp[:n]...)
		if err != nil {
			t.Fatalf("aliran SSE berhenti sebelum ringkasan: %v (%s)", err, buf)
		}
	}
	if !strings.Contains(string(buf), "pasien menunggu") {
		t.Errorf("ringkasan SSE = %s", buf)
	}
}

// TestPustuLayananSiklusHidup: nakes Pustu mendaftarkan pasien menurut layanan siklus hidup (Pedoman Kerja Pustu
// 2024). Layar pemeriksaan menampilkan panduan layanan, dan akhir kunjungan Pustu adalah rujuk ke Puskesmas atau
// pemantauan lanjutan, bukan rujuk ke FKRTL. Umur di luar kelompok layanan ditolak dengan pesan.
func TestPustuLayananSiklusHidup(t *testing.T) {
	srv := testServer(t)
	pu := tamu(t, srv)
	if code, j, _ := pu.masukCoba(t, "pustu1", "demo"); code != http.StatusOK || !j.OK {
		t.Fatalf("masuk pustu1 = %d", code)
	}
	if _, page, _ := pu.get(t, "/rme/pustu?q=RM-100011", nil); !strings.Contains(page, `name="layanan"`) || !strings.Contains(page, "Balita sakit (MTBS)") ||
		!strings.Contains(page, "KIA dan KB") || strings.Contains(page, `name="jenis"`) {
		t.Fatal("formulir pendaftaran Pustu harus memakai pilihan layanan siklus hidup")
	}
	// Balita (30 bulan) tidak dapat didaftarkan ke layanan lansia.
	_, _, h := pu.do(t, pu.tahan, http.MethodPost, "/rme/pustu/daftar", url.Values{"pasien": {"P-0011"}, "titik": {"upk-6203092005-03"}, "penjamin": {"BPJS"}, "layanan": {"lansia"}}, nil)
	if loc := h.Get("Location"); !strings.Contains(loc, "galat=") {
		t.Fatalf("lansia untuk balita harus ditolak, Location %q", loc)
	}
	if _, page, _ := pu.get(t, h.Get("Location"), nil); !strings.Contains(page, "usia 60 tahun ke atas") {
		t.Error("pesan galat harus menyebut kelompok umur layanan")
	}
	if code, _ := pu.post(t, "/rme/pustu/daftar", url.Values{"pasien": {"P-0011"}, "titik": {"upk-6203092005-03"}, "penjamin": {"BPJS"}, "layanan": {"mtbs"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("daftar MTBS = %d", code)
	}
	_, page, _ := pu.get(t, "/rme/pustu", nil)
	m := regexp.MustCompile(`/rme/poli/(V-\d+)/mulai`).FindStringSubmatch(page)
	if m == nil || !strings.Contains(page, "Balita sakit (MTBS)") {
		t.Fatal("kunjungan MTBS hari ini harus tampil dengan nama layanannya")
	}
	vid := m[1]
	if code, _ := pu.post(t, "/rme/poli/"+vid+"/mulai", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("mulai = %d", code)
	}
	_, page, _ = pu.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, "Layanan Pustu: Balita sakit (MTBS).") || !strings.Contains(page, "bagan MTBS") {
		t.Error("layar periksa harus menampilkan panduan layanan MTBS")
	}
	if !strings.Contains(page, ">Rujuk ke Puskesmas<") || !strings.Contains(page, ">Pemantauan lanjutan di Posyandu/kunjungan rumah<") || strings.Contains(page, ">Rujuk ke FKRTL<") {
		t.Error("rencana tindak lanjut Pustu harus rujuk ke Puskesmas atau pemantauan lanjutan")
	}

	// KIA-KB untuk perempuan dewasa memakai layar Kunjungan Sehat dengan pengingat K1.
	if code, _ := pu.post(t, "/rme/pustu/daftar", url.Values{"pasien": {"P-0001"}, "titik": {"upk-6203092005-03"}, "penjamin": {"BPJS"}, "layanan": {"kia_kb"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("daftar KIA-KB = %d", code)
	}
	_, page, _ = pu.get(t, "/rme/pustu", nil)
	ms := regexp.MustCompile(`/rme/poli/(V-\d+)/mulai`).FindAllStringSubmatch(page, -1)
	if len(ms) == 0 {
		t.Fatal("kunjungan KIA-KB tidak tampil")
	}
	kia := ms[len(ms)-1][1]
	pu.post(t, "/rme/poli/"+kia+"/mulai", nil, nil)
	_, page, _ = pu.get(t, "/rme/poli/periksa/"+kia, nil)
	if !strings.Contains(page, "Kunjungan Sehat") || !strings.Contains(page, "Layanan Pustu: KIA dan KB.") || !strings.Contains(page, "rujuk ibu ke dokter Puskesmas") {
		t.Error("layar KIA-KB harus Kunjungan Sehat dengan pengingat rujuk K1")
	}
}

// TestPustuObatPelimpahan: di Pustu, obat di luar daftar pelimpahan wewenang ditolak kecuali sebagai lanjutan resep
// dokter Puskesmas; antibiotik bertanda ketat dan memunculkan peringatan saat menyelesaikan.
func TestPustuObatPelimpahan(t *testing.T) {
	srv := testServer(t)
	pu := tamu(t, srv)
	if code, j, _ := pu.masukCoba(t, "pustu1", "demo"); code != http.StatusOK || !j.OK {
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
	const amlodipine, amoxicillin = "92001058", "92001105"
	if code, body := pu.post(t, "/rme/poli/"+vid+"/resep", url.Values{"kfa": {amlodipine}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "di luar daftar pelimpahan wewenang Pustu") {
		t.Fatalf("amlodipine tanpa lanjutan = %d, want 422", code)
	}
	if _, saran, _ := pu.get(t, "/rme/poli/saran/obat?q=amlodipine&v="+vid, nil); !strings.Contains(saran, "hanya lanjutan resep dokter") || !strings.Contains(saran, `name="lanjutan" value="ya"`) {
		t.Error("saran obat di Pustu harus menandai obat di luar pelimpahan")
	}
	if code, _ := pu.post(t, "/rme/poli/"+vid+"/resep", url.Values{"kfa": {amlodipine}, "lanjutan": {"ya"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("amlodipine sebagai lanjutan resep dokter = %d", code)
	}
	if code, _ := pu.post(t, "/rme/poli/"+vid+"/resep", url.Values{"kfa": {amoxicillin}}, nil); code != http.StatusSeeOther {
		t.Fatalf("amoxicillin (pelimpahan) = %d", code)
	}
	_, page, _ = pu.get(t, "/rme/poli/periksa/"+vid, nil)
	for _, want := range []string{"lanjutan resep dokter", "pelimpahan wewenang", "ketat: evaluasi dokter", "Daftar obat pelimpahan wewenang Pustu"} {
		if !strings.Contains(page, want) {
			t.Errorf("layar periksa Pustu tidak memuat %q", want)
		}
	}
	// Dokter di gedung Puskesmas tidak dibatasi daftar pelimpahan.
	lk := masuk(t, srv, "loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	mg := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if mg == nil {
		t.Fatalf("daftar gedung gagal: %q", h.Get("Location"))
	}
	dok := masuk(t, srv, "dokter1")
	dok.post(t, "/rme/poli/"+mg[1]+"/mulai", nil, nil)
	if code, _ := dok.post(t, "/rme/poli/"+mg[1]+"/resep", url.Values{"kfa": {amlodipine}}, nil); code != http.StatusSeeOther {
		t.Errorf("dokter meresepkan amlodipine di gedung = %d", code)
	}
}

// TestPustuPersalinan: persalinan dicatat di titik layanan dengan formulir PONED yang sama, tanpa tempat tidur dan
// tanpa tab rawat inap; Keterangan Lahir terbit dengan tempat lahir titik layanan; nakes Pustu tidak dapat membuka
// rawat inap di gedung, papan tempat tidur, atau catatan persalinan Puskesmas.
func TestPustuPersalinan(t *testing.T) {
	srv := testServer(t)
	pu := tamu(t, srv)
	if code, j, _ := pu.masukCoba(t, "pustu1", "demo"); code != http.StatusOK || !j.OK {
		t.Fatalf("masuk pustu1 = %d", code)
	}
	if code, _ := pu.post(t, "/rme/pustu/daftar", url.Values{"pasien": {"P-0001"}, "titik": {"upk-6203092005-03"}, "penjamin": {"BPJS"}, "layanan": {"kia_kb"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("daftar KIA-KB = %d", code)
	}
	_, page, _ := pu.get(t, "/rme/pustu", nil)
	m := regexp.MustCompile(`/rme/pustu/persalinan/(V-\d+)"`).FindStringSubmatch(page)
	if m == nil || !strings.Contains(page, "Catat persalinan") {
		t.Fatal("kunjungan KIA dan KB harus menampilkan tombol Catat persalinan")
	}
	vid := m[1]
	_, _, h := pu.do(t, pu.tahan, http.MethodPost, "/rme/pustu/persalinan/"+vid, nil, nil)
	loc := h.Get("Location")
	mr := regexp.MustCompile(`^/rme/ranap/(R-\d+)\?tab=persalinan$`).FindStringSubmatch(loc)
	if mr == nil {
		t.Fatalf("buka persalinan mengarah ke %q", loc)
	}
	rid := mr[1]
	code, page, _ := pu.get(t, loc, nil)
	if code != http.StatusOK || !strings.Contains(page, "Persalinan di titik layanan") || !strings.Contains(page, "Partograf") ||
		strings.Contains(page, "Papan tempat tidur") || strings.Contains(page, "Pindah tempat tidur") || strings.Contains(page, "Kelengkapan berkas persalinan") {
		t.Fatalf("halaman persalinan Pustu = %d", code)
	}
	// Buka kedua kali menuju catatan yang sama.
	if _, _, h2 := pu.do(t, pu.tahan, http.MethodPost, "/rme/pustu/persalinan/"+vid, nil, nil); h2.Get("Location") != loc {
		t.Errorf("buka ganda mengarah ke %q, want %q", h2.Get("Location"), loc)
	}
	// Catat bayi lahir dan terbitkan Keterangan Lahir dengan PIN.
	lahir := time.Now().In(loket.WIB).Add(-2 * time.Hour).Format("2006-01-02T15:04")
	if code, body := pu.post(t, "/rme/ranap/"+rid+"/bayi", url.Values{"lahir": {lahir}, "jk": {"P"}, "jenis": {"TUNGGAL"}, "gestasi": {"39"}, "bb": {"3000"}, "pb": {"49"}, "keadaan": {"HIDUP"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("catat bayi = %d: %.300s", code, body)
	}
	if code, body := pu.post(t, "/rme/ranap/"+rid+"/bayi_isian", url.Values{"idx": {"0"}, "b_nama_ayah": {"Budi Contoh"}, "b_nama_bayi": {"Aisyah"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("isian bayi = %d: %.300s", code, body)
	}
	if code, body := pu.post(t, "/rme/ranap/"+rid+"/skl", url.Values{"idx": {"0"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("terbitkan SKL = %d: %.300s", code, body)
	}
	if code, page, _ := pu.get(t, "/rme/ranap/"+rid+"/skl/0", nil); code != http.StatusOK || !strings.Contains(page, "Pustu") || !strings.Contains(page, "wilayah Puskesmas Mantangai") {
		t.Errorf("SKL Pustu = %d: tempat lahir harus titik layanan dan Puskesmas induk", code)
	}

	// Batas akses nakes Pustu.
	for _, path := range []string{"/rme/igd", "/rme/ranap", "/rme/igd?tab=ranap"} {
		if code, _, _ := pu.getTahan(t, path); code != http.StatusForbidden {
			t.Errorf("nakes Pustu membuka %s = %d, want 403", path, code)
		}
	}
	for _, aksi := range []string{"pulang", "cppt", "pindah"} {
		if code, _ := pu.post(t, "/rme/ranap/"+rid+"/"+aksi, url.Values{"x": {"y"}}, nil); code != http.StatusNotFound {
			t.Errorf("aksi rawat inap %q pada persalinan Pustu = %d, want 404", aksi, code)
		}
	}
	if code, _, _ := pu.getTahan(t, "/rme/ranap/"+rid+"/klaim"); code != http.StatusNotFound {
		t.Errorf("klaim rawat inap untuk persalinan Pustu = %d, want 404", code)
	}
	if code, _ := pu.post(t, "/rme/ranap/masuk", url.Values{"vid": {vid}, "bed": {"B-1"}}, nil); code != http.StatusForbidden {
		t.Errorf("nakes Pustu menerima rawat inap = %d, want 403", code)
	}
	// Persalinan di Pustu tidak tampil di papan Rawat Inap dan PONED Puskesmas.
	bd := masuk(t, srv, "perawat1")
	if _, page, _ := bd.get(t, "/rme/igd?tab=poned", nil); strings.Contains(page, rid) {
		t.Error("persalinan Pustu tidak boleh tampil di daftar PONED gedung")
	}
	if code, _, _ := bd.get(t, "/rme/ranap/"+rid+"?tab=persalinan", nil); code != http.StatusOK {
		t.Errorf("bidan Puskesmas membuka persalinan Pustu = %d", code)
	}
	// Peran tanpa izin tidak dapat membuka catatan.
	if code, _, _ := masuk(t, srv, "loket1").getTahan(t, "/rme/ranap/"+rid); code != http.StatusForbidden {
		t.Errorf("loket membuka catatan persalinan = %d, want 403", code)
	}
}

// TestPustuPoCT: nakes Pustu memesan dan mengerjakan pemeriksaan PoCT sendiri. Pemeriksaan di luar daftar PoCT
// diabaikan, hasil sebagian tersimpan sementara, setelah lengkap hasil tervalidasi atas nama nakes, hasil kualitatif
// positif bertanda abnormal, dan hasil sensitif (HIV) tidak tampil pada verifikasi QR publik lapis kedua.
func TestPustuPoCT(t *testing.T) {
	srv := testServer(t)
	pu := tamu(t, srv)
	if code, j, _ := pu.masukCoba(t, "pustu1", "demo"); code != http.StatusOK || !j.OK {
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
	// TG (trigliserida) bukan PoCT sehingga dibuang dari pesanan.
	if code, _ := pu.post(t, "/rme/poli/"+vid+"/simpan/penunjang", url.Values{"lab": {"MAL", "AHIV", "GDS", "TG"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan pesanan PoCT = %d", code)
	}
	_, page, _ = pu.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, `name="poct_MAL"`) || !strings.Contains(page, `name="poct_AHIV"`) || !strings.Contains(page, `name="poct_GDS"`) || strings.Contains(page, `name="poct_TG"`) {
		t.Fatal("kolom hasil PoCT harus mengikuti pesanan PoCT saja")
	}
	// Nilai tidak sah ditolak; hasil sebagian tersimpan sementara.
	if code, body := pu.post(t, "/rme/poli/"+vid+"/poct", url.Values{"poct_MAL": {"mungkin"}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "tidak sah") {
		t.Errorf("nilai PoCT tidak sah = %d", code)
	}
	if code, _ := pu.post(t, "/rme/poli/"+vid+"/poct", url.Values{"poct_MAL": {"Positif"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan hasil sebagian = %d", code)
	}
	_, page, _ = pu.get(t, "/rme/poli/periksa/"+vid, nil)
	if strings.Contains(page, "Hasil laboratorium <span") || !strings.Contains(page, `<option selected>Positif</option>`) {
		t.Error("hasil sebagian belum tervalidasi tetapi harus tampil kembali di kolom isian")
	}
	if code, _ := pu.post(t, "/rme/poli/"+vid+"/poct", url.Values{"poct_MAL": {"Positif"}, "poct_AHIV": {"Non-reaktif"}, "poct_GDS": {"120"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan hasil lengkap = %d", code)
	}
	_, page, _ = pu.get(t, "/rme/poli/periksa/"+vid, nil)
	for _, want := range []string{"Hasil laboratorium", "Malaria (RDT)", "Abnormal", "Anti-HIV kualitatif (RDT)", "Glukosa sewaktu", "divalidasi Bd. Pustu Contoh"} {
		if !strings.Contains(page, want) {
			t.Errorf("hasil PoCT tervalidasi tidak memuat %q", want)
		}
	}
	if strings.Contains(page, `name="poct_MAL"`) {
		t.Error("setelah tervalidasi kolom isian PoCT tidak boleh tampil lagi")
	}
	if code, _ := pu.post(t, "/rme/poli/"+vid+"/poct", url.Values{"poct_MAL": {"Negatif"}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("ubah hasil tervalidasi = %d, want 422", code)
	}

	// Verifikasi QR publik: hasil sensitif (HIV) tidak tampil, hasil lain tampil dengan catatan.
	an := masuk(t, srv, "lab1")
	_, hal, _ := an.get(t, "/rme/lab/"+vid, nil)
	no := regexp.MustCompile(`LAB/[A-Za-z0-9.\-]+/V-\d+/\d{4}`).FindString(hal)
	if no == "" {
		t.Fatal("hasil PoCT tervalidasi harus punya nomor dokumen lab")
	}
	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env = "staging"
	pen := dokumen.NewPenanda(dokumen.Kunci(cfg, nil))
	kode, pin := pen.Kode(dokumen.JenisLab, no), pen.PIN(dokumen.JenisLab, no)
	_, ver := tamu(t, srv).post(t, "/public/verify-qr/"+kode, url.Values{"pin": {pin}}, nil)
	if !strings.Contains(ver, "Malaria (RDT)") || !strings.Contains(ver, "Glukosa sewaktu") || strings.Contains(ver, "Anti-HIV") || !strings.Contains(ver, "hasil sensitif tidak ditampilkan") {
		t.Error("verifikasi publik harus menyembunyikan hasil sensitif dan memberi catatan")
	}
	// Bukan kunjungan Pustu: nakes Pustu tidak memakai jalur ini; loket tidak berizin.
	if code, _ := masuk(t, srv, "loket1").post(t, "/rme/poli/"+vid+"/poct", url.Values{"poct_MAL": {"Positif"}}, nil); code != http.StatusForbidden {
		t.Errorf("loket mengisi hasil PoCT = %d, want 403", code)
	}
}

// TestPustuMTBS: layanan Balita sakit (MTBS) menampilkan bagan MTBS sesuai kelompok umur; klasifikasi diisi nakes
// (aplikasi tidak menentukan), warna merah memunculkan peringatan rujuk ke Puskesmas; layanan neonatal ditolak untuk
// bayi di atas 28 hari.
func TestPustuMTBS(t *testing.T) {
	srv := testServer(t)
	pu := tamu(t, srv)
	if code, j, _ := pu.masukCoba(t, "pustu1", "demo"); code != http.StatusOK || !j.OK {
		t.Fatalf("masuk pustu1 = %d", code)
	}
	daftar := func(layanan string) string {
		t.Helper()
		if code, _ := pu.post(t, "/rme/pustu/daftar", url.Values{"pasien": {"P-0011"}, "titik": {"upk-6203092005-03"}, "penjamin": {"BPJS"}, "layanan": {layanan}}, nil); code != http.StatusSeeOther {
			t.Fatalf("daftar %s = %d", layanan, code)
		}
		_, page, _ := pu.get(t, "/rme/pustu", nil)
		ms := regexp.MustCompile(`/rme/poli/(V-\d+)/mulai`).FindAllStringSubmatch(page, -1)
		if len(ms) == 0 {
			t.Fatalf("kunjungan %s tidak tampil", layanan)
		}
		vid := ms[len(ms)-1][1]
		pu.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
		return vid
	}
	vid := daftar("mtbs")
	_, page, _ := pu.get(t, "/rme/poli/periksa/"+vid, nil)
	for _, want := range []string{"Bagan MTBS balita sakit (2–59 bulan)", "Batuk dan/atau sukar bernapas", "Masalah telinga", "Buku KIA digunakan"} {
		if !strings.Contains(page, want) {
			t.Errorf("layar MTBS tidak memuat %q", want)
		}
	}
	if strings.Contains(page, "Bagan MTBS bayi muda") || strings.Contains(page, "Ikterus") && strings.Contains(page, `name="mtbs_IKTERUS_ada"`) {
		t.Error("domain bayi muda tidak boleh tampil untuk balita 30 bulan")
	}
	if code, _ := pu.post(t, "/rme/poli/"+vid+"/simpan/mtbs", url.Values{"mtbs_GAWAT_ada": {"ya"}, "mtbs_GAWAT_klas": {"Penyakit sangat berat"}, "mtbs_GAWAT_warna": {"Merah"}, "mtbs_kia": {"ya"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan MTBS = %d", code)
	}
	_, page, _ = pu.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, `value="Penyakit sangat berat"`) || !strings.Contains(page, "<option selected>Merah</option>") {
		t.Error("isian MTBS tersimpan harus tampil kembali")
	}
	if code, body := pu.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusOK || !strings.Contains(body, "Ada klasifikasi MTBS merah") {
		t.Errorf("selesai dengan klasifikasi merah tanpa rujuk = %d, harus memperingatkan", code)
	}

	// Neonatal: balita 30 bulan bukan sasaran KN (0–28 hari).
	vid2 := daftar("bayi_balita")
	_, page, _ = pu.get(t, "/rme/poli/periksa/"+vid2, nil)
	if !strings.Contains(page, "Neonatal (KN)") || !strings.Contains(page, "Pemberian suntikan vitamin K1") {
		t.Fatal("layar bayi dan balita harus memuat bagian neonatal")
	}
	pu.post(t, "/rme/poli/"+vid2+"/simpan/sehat", url.Values{"layanan": {"neonatal"}, "neo_kn": {"KN2"}, "bb": {"12"}, "tb": {"88"}}, map[string]string{"X-Autosave": "1"})
	if code, body := pu.post(t, "/rme/poli/"+vid2+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "hanya untuk bayi usia 0–28 hari") {
		t.Errorf("neonatal untuk balita 30 bulan = %d, want 422", code)
	}
}

// TestPustuPTMLansia: layanan PTM dewasa dan Lansia menampilkan skrining PTM; pengukuran dasar wajib sebelum selesai,
// gula darah wajib untuk umur di atas 40 tahun, dan lansia wajib SKILAS dan AKS lengkap.
func TestPustuPTMLansia(t *testing.T) {
	srv := testServer(t)
	pu := tamu(t, srv)
	if code, j, _ := pu.masukCoba(t, "pustu1", "demo"); code != http.StatusOK || !j.OK {
		t.Fatalf("masuk pustu1 = %d", code)
	}
	daftar := func(pasien, layanan string) string {
		t.Helper()
		if code, _ := pu.post(t, "/rme/pustu/daftar", url.Values{"pasien": {pasien}, "titik": {"upk-6203092005-03"}, "penjamin": {"BPJS"}, "layanan": {layanan}}, nil); code != http.StatusSeeOther {
			t.Fatalf("daftar %s %s = %d", pasien, layanan, code)
		}
		_, page, _ := pu.get(t, "/rme/pustu", nil)
		ms := regexp.MustCompile(`/rme/poli/(V-\d+)/mulai`).FindAllStringSubmatch(page, -1)
		if len(ms) == 0 {
			t.Fatalf("kunjungan %s tidak tampil", layanan)
		}
		vid := ms[len(ms)-1][1]
		pu.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
		return vid
	}
	vid := daftar("P-0001", "ptm")
	_, page, _ := pu.get(t, "/rme/poli/periksa/"+vid, nil)
	for _, want := range []string{"Skrining PTM dewasa", "Lingkar perut (cm)", "Skrining kanker payudara", "Skrining thalasemia"} {
		if !strings.Contains(page, want) {
			t.Errorf("layar PTM tidak memuat %q", want)
		}
	}
	if strings.Contains(page, "Skrining geriatri") {
		t.Error("skrining geriatri hanya untuk lansia")
	}
	if code, body := pu.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "Lingkar perut belum diisi") || strings.Contains(body, "Pilih minimal satu layanan") {
		t.Errorf("selesai PTM tanpa pengukuran = %d, harus 422 dengan syarat pengukuran", code)
	}
	pu.post(t, "/rme/poli/"+vid+"/simpan/sehat", url.Values{"tb": {"160"}, "bb": {"60"}, "td_sis": {"118"}, "td_dia": {"76"}}, nil)
	if code, _ := pu.post(t, "/rme/poli/"+vid+"/simpan/ptm", url.Values{"lp": {"78"}, "gds": {"110"}, "ptm_jiwa": {"Normal"}, "ptm_mata": {"Perlu tindak lanjut"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan ptm = %d", code)
	}
	_, page, _ = pu.get(t, "/rme/poli/periksa/"+vid, nil)
	if !strings.Contains(page, `name="lp" value="78"`) || !strings.Contains(page, "Indeks massa tubuh") || !strings.Contains(page, "<option selected>Perlu tindak lanjut</option>") {
		t.Error("pengukuran dan butir skrining tersimpan harus tampil kembali bersama hasil")
	}
	if code, body := pu.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Errorf("selesai PTM lengkap = %d, want 303: %.200s", code, body)
	}

	// Lansia: SKILAS dan AKS wajib; gula darah wajib karena umur di atas 40 tahun.
	vid2 := daftar("P-0004", "lansia")
	_, page, _ = pu.get(t, "/rme/poli/periksa/"+vid2, nil)
	if !strings.Contains(page, "Skrining PTM dan geriatri lansia") || !strings.Contains(page, "Aktivitas Kehidupan Sehari-hari (AKS)") {
		t.Error("layar lansia harus memuat skrining PTM dan geriatri")
	}
	pu.post(t, "/rme/poli/"+vid2+"/simpan/sehat", url.Values{"tb": {"165"}, "bb": {"62"}, "td_sis": {"120"}, "td_dia": {"80"}}, nil)
	pu.post(t, "/rme/poli/"+vid2+"/simpan/ptm", url.Values{"lp": {"85"}}, nil)
	code, body := pu.post(t, "/rme/poli/"+vid2+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil)
	for _, want := range []string{"Gula darah wajib diperiksa", "SKILAS belum dijawab lengkap", "AKS) belum dinilai lengkap"} {
		if code != http.StatusUnprocessableEntity || !strings.Contains(body, want) {
			t.Errorf("selesai lansia tanpa GDS dan geriatri = %d, tidak memuat %q", code, want)
		}
	}
}

// TestPustuKunjunganRumah: layanan Kunjungan rumah mewajibkan alasan, sasaran, kegiatan, hasil, dan tindak lanjut;
// kunjungan selesai masuk rekap mingguan desa, dan rekap itu hanya untuk peran Pustu.
func TestPustuKunjunganRumah(t *testing.T) {
	srv := testServer(t)
	pu := tamu(t, srv)
	if code, j, _ := pu.masukCoba(t, "pustu1", "demo"); code != http.StatusOK || !j.OK {
		t.Fatalf("masuk pustu1 = %d", code)
	}
	if code, _ := pu.post(t, "/rme/pustu/daftar", url.Values{"pasien": {"P-0004"}, "titik": {"upk-6203092005-03"}, "penjamin": {"BPJS"}, "layanan": {"kunjungan_rumah"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("daftar kunjungan rumah = %d", code)
	}
	_, page, _ := pu.get(t, "/rme/pustu", nil)
	ms := regexp.MustCompile(`/rme/poli/(V-\d+)/mulai`).FindAllStringSubmatch(page, -1)
	if len(ms) == 0 {
		t.Fatal("kunjungan rumah tidak tampil di daftar Pustu")
	}
	vid := ms[len(ms)-1][1]
	pu.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	_, page, _ = pu.get(t, "/rme/poli/periksa/"+vid, nil)
	for _, want := range []string{"Kunjungan rumah", "Alasan kunjungan", "Pengendalian penyakit menular (TBC)", "Pemantauan minum obat"} {
		if !strings.Contains(page, want) {
			t.Errorf("layar kunjungan rumah tidak memuat %q", want)
		}
	}
	if code, body := pu.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "Pilih alasan kunjungan rumah") || strings.Contains(body, "Pilih minimal satu layanan") {
		t.Errorf("selesai tanpa isian = %d, harus 422 dengan syarat kunjungan rumah", code)
	}
	if code, _ := pu.post(t, "/rme/poli/"+vid+"/simpan/rumah", url.Values{"kr_alasan": {"PANTAU_OBAT"}, "kr_kelompok": {"LANSIA"}, "kr_kegiatan": {"EDUKASI", "PANTAU_OBAT"}, "kr_hasil": {"TIDAK_PATUH"}, "kr_tindak": {"RUJUK"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan rumah = %d", code)
	}
	if code, body := pu.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai kunjungan rumah = %d: %.200s", code, body)
	}
	code, page, _ := pu.get(t, "/rme/pustu/mingguan", nil)
	if code != http.StatusOK || !strings.Contains(page, "Rekap mingguan kunjungan rumah") || !strings.Contains(page, "Mengalami masalah kesehatan tetapi tidak patuh berobat") ||
		!strings.Contains(page, "Pemantauan minum obat (hipertensi") {
		t.Fatalf("rekap mingguan = %d, harus memuat kunjungan yang selesai", code)
	}
	if !regexp.MustCompile(`Keluarga berisiko yang dikunjungi Pustu</td><td class="r mono">1<`).MatchString(page) || !regexp.MustCompile(`dirujuk ke Puskesmas atau fasyankes</td><td class="r mono">1<`).MatchString(page) {
		t.Error("rekap mingguan harus menghitung 1 kunjungan dan 1 rujukan")
	}
	adm := masuk(t, srv, "admin1")
	if code, _, _ := adm.get(t, "/rme/pustu/mingguan", nil); code != http.StatusForbidden {
		t.Errorf("rekap mingguan untuk admin = %d, want 403", code)
	}
}

// TestPWSDesa: nakes Pustu melihat ringkasan PWS desanya; Kapus melihat semua desa wilayah kerja; peran lain ditolak.
func TestPWSDesa(t *testing.T) {
	srv := testServer(t)
	pu := tamu(t, srv)
	if code, j, _ := pu.masukCoba(t, "pustu1", "demo"); code != http.StatusOK || !j.OK {
		t.Fatalf("masuk pustu1 = %d", code)
	}
	code, page, _ := pu.get(t, "/rme/pustu/pws", nil)
	if code != http.StatusOK || !strings.Contains(page, "PWS desa") || !strings.Contains(page, "Ibu hamil dengan kunjungan ANC K1") || !strings.Contains(page, "bukan PWS resmi") {
		t.Errorf("PWS desa Pustu = %d", code)
	}
	if code, _, _ := pu.get(t, "/rme/laporan/pws", nil); code != http.StatusForbidden {
		t.Errorf("PWS per desa untuk nakes Pustu = %d, want 403", code)
	}
	kap := masuk(t, srv, "kapus1")
	code, page, _ = kap.get(t, "/rme/laporan/pws", nil)
	if code != http.StatusOK || !strings.Contains(page, "PWS per desa") || !strings.Contains(page, "Desa/kelurahan") || !strings.Contains(page, "SKILAS") {
		t.Errorf("PWS per desa Kapus = %d", code)
	}
}

// TestPustuAksesDanOtorisasi memeriksa redirect login untuk tamu dan penolakan 403 untuk seluruh peran tanpa izin
// pada seluruh rute /rme/pustu* serta /rme/laporan/jejaring.
func TestPustuAksesDanOtorisasi(t *testing.T) {
	srv := testServer(t)
	rutePustu := []struct {
		method, path string
		form         url.Values
	}{
		{http.MethodGet, "/rme/pustu", nil},
		{http.MethodGet, "/rme/pustu/baru", nil},
		{http.MethodPost, "/rme/pustu/baru", url.Values{"nama": {"Uji"}}},
		{http.MethodPost, "/rme/pustu/daftar", url.Values{"pasien": {"P-0001"}}},
		{http.MethodPost, "/rme/pustu/bayar/V-0001", nil},
		{http.MethodGet, "/rme/pustu/kuitansi/V-0001", nil},
		{http.MethodPost, "/rme/pustu/setor", nil},
		{http.MethodGet, "/rme/pustu/obat/V-0001", nil},
		{http.MethodPost, "/rme/pustu/obat/V-0001", url.Values{"penerima": {"Uji"}}},
		{http.MethodPost, "/rme/pustu/kiriman/DO-1/terima", nil},
		{http.MethodPost, "/rme/pustu/persalinan/V-0001", nil},
		{http.MethodGet, "/rme/pustu/mingguan", nil},
		{http.MethodGet, "/rme/pustu/pws", nil},
		{http.MethodGet, "/rme/pustu/luring", nil},
		{http.MethodGet, "/rme/pustu/luring/data.json", nil},
		{http.MethodPost, "/rme/pustu/sinkron", url.Values{"catatan": {"[]"}}},
		{http.MethodGet, "/rme/pustu/sw.js", nil},
		{http.MethodGet, "/rme/pustu/rekap-kader", nil},
	}

	// Tamu belum login -> 303 ke /login/rme?next=...
	anon := tamu(t, srv)
	for _, rt := range append(rutePustu, struct {
		method, path string
		form         url.Values
	}{http.MethodGet, "/rme/laporan/jejaring", nil}) {
		code, _, h := anon.do(t, anon.tahan, rt.method, rt.path, rt.form, nil)
		loc := h.Get("Location")
		if code != http.StatusSeeOther || !strings.HasPrefix(loc, "/login/rme?next=") {
			t.Errorf("tamu %s %s = %d loc=%q, want 303 ke /login/rme", rt.method, rt.path, code, loc)
		}
	}

	// Seluruh peran non-pustu -> 403 pada semua rute /rme/pustu* (labkesda1 diarahkan 303 ke /labkesda untuk GET).
	nonPustu := []string{
		"loket1", "dokter1", "perawat1", "bidan1", "apoteker1", "lab1", "kapus1", "admin1",
		"dinkes1", "admindinkes1", "dinkes0", "gfk1", "labkesda1", "kader1",
	}
	for _, user := range nonPustu {
		k := masuk(t, srv, user)
		for _, rt := range rutePustu {
			code, _, h := k.do(t, k.tahan, rt.method, rt.path, rt.form, nil)
			if user == "labkesda1" && rt.method == http.MethodGet {
				if code != http.StatusSeeOther || h.Get("Location") != "/labkesda" {
					t.Errorf("%s %s %s = %d loc=%q, want 303 ke /labkesda", user, rt.method, rt.path, code, h.Get("Location"))
				}
				continue
			}
			if code != http.StatusForbidden {
				t.Errorf("%s %s %s = %d, want 403", user, rt.method, rt.path, code)
			}
		}
	}

	// /rme/laporan/jejaring: boleh untuk kapus/admin/dinkes berbidang; 403 untuk peran lain (labkesda1: 303 ke /labkesda).
	for _, user := range []string{"kapus1", "admin1", "dinkes1"} {
		k := masuk(t, srv, user)
		if code, _, _ := k.getTahan(t, "/rme/laporan/jejaring"); code != http.StatusOK {
			t.Errorf("%s GET /rme/laporan/jejaring = %d, want 200", user, code)
		}
	}
	for _, user := range []string{"pustu1", "loket1", "dokter1", "perawat1", "apoteker1", "lab1", "kader1", "gfk1", "labkesda1", "dinkes0"} {
		k := masuk(t, srv, user)
		code, _, h := k.getTahan(t, "/rme/laporan/jejaring")
		if user == "labkesda1" {
			if code != http.StatusSeeOther || h.Get("Location") != "/labkesda" {
				t.Errorf("%s GET /rme/laporan/jejaring = %d loc=%q, want 303 ke /labkesda", user, code, h.Get("Location"))
			}
			continue
		}
		if code != http.StatusForbidden {
			t.Errorf("%s GET /rme/laporan/jejaring = %d, want 403", user, code)
		}
	}
}

// TestPustuIsolasiUnitCookieDanKunjunganGedung memastikan manipulasi cookie rme-unit diabaikan untuk pustu1 dan
// kunjungan gedung Puskesmas tidak dapat dibayar, dicetak kuitansinya, diserahkan obatnya, atau dibuka persalinannya.
func TestPustuIsolasiUnitCookieDanKunjunganGedung(t *testing.T) {
	srv := testServer(t)
	pu := masuk(t, srv, "pustu1")

	// Cookie rme-unit ke Puskesmas lain diabaikan oleh server.
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	pu.ikuti.Jar.SetCookies(u, []*http.Cookie{{Name: auth.CookieUnit, Value: "pkm-palingkau", Path: "/"}})
	code, page, _ := pu.get(t, "/rme/pustu", nil)
	if code != http.StatusOK || !strings.Contains(page, "Desa Pulau Kaladan") {
		t.Fatalf("halaman Pustu dengan cookie unit lain = %d, harus tetap Pulau Kaladan", code)
	}
	_, _, hDaftar := pu.do(t, pu.tahan, http.MethodPost, "/rme/pustu/daftar",
		url.Values{"pasien": {"P-0001"}, "titik": {"upk-6203071001-01"}, "penjamin": {"UMUM"}, "layanan": {"pengobatan"}}, nil)
	if loc := hDaftar.Get("Location"); !strings.Contains(loc, "galat=") {
		t.Errorf("daftar titik Palingkau lewat cookie = %q, harus ditolak", loc)
	}

	// Kunjungan gedung Puskesmas oleh Loket.
	lk := masuk(t, srv, "loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0008",
		url.Values{"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar gedung gagal: %q", h.Get("Location"))
	}
	vid := m[1]

	for _, c := range []struct {
		method, path string
		form         url.Values
	}{
		{http.MethodPost, "/rme/pustu/bayar/" + vid, nil},
		{http.MethodGet, "/rme/pustu/kuitansi/" + vid, nil},
		{http.MethodGet, "/rme/pustu/obat/" + vid, nil},
		{http.MethodPost, "/rme/pustu/obat/" + vid, url.Values{"penerima": {"Orang"}}},
	} {
		code, _, hdr := pu.do(t, pu.tahan, c.method, c.path, c.form, nil)
		if code != http.StatusSeeOther || !strings.Contains(hdr.Get("Location"), "galat=") {
			t.Errorf("pustu1 %s %s (kunjungan gedung) = %d %q, want 303 ?galat=", c.method, c.path, code, hdr.Get("Location"))
		}
	}
	if code, _ := pu.post(t, "/rme/pustu/persalinan/"+vid, nil, nil); code != http.StatusNotFound {
		t.Errorf("pustu1 POST persalinan kunjungan gedung = %d, want 404", code)
	}
}

// TestPustuKonkurensiHTTP memeriksa akses HTTP paralel pada rute Pustu serta idempotensi sinkronisasi luring dengan -race.
func TestPustuKonkurensiHTTP(t *testing.T) {
	srv := testServer(t)
	pu := masuk(t, srv, "pustu1")

	code, body, _ := pu.get(t, "/rme/pustu/luring/data.json", nil)
	var data DataLuringUji
	if code != http.StatusOK || json.Unmarshal([]byte(body), &data) != nil || len(data.Titik) == 0 {
		t.Fatalf("data.json = %d %s", code, body)
	}
	if code, _, h := pu.do(t, pu.tahan, http.MethodPost, "/rme/pustu/baru", url.Values{
		"nama": {"Warga Konkurensi HTTP"}, "jk": {"P"}, "nik": {"9999000000000777"},
		"tempat_lahir": {"Mantangai"}, "tgl_lahir": {"1990-05-01"}, "alamat": {"RT 01"},
		"desa": {"Pulau Kaladan"}, "nama_ibu": {"Ibu Warga Konkurensi HTTP"},
	}, nil); code != http.StatusSeeOther {
		t.Fatalf("pasien baru = %d %q", code, h.Get("Location"))
	}
	_, body, _ = pu.get(t, "/rme/pustu/luring/data.json", nil)
	if err := json.Unmarshal([]byte(body), &data); err != nil {
		t.Fatal(err)
	}
	pid := ""
	for _, p := range data.Pasien {
		if p.Nama == "Warga Konkurensi HTTP" {
			pid = p.ID
		}
	}
	if pid == "" {
		t.Fatal("pasien baru tidak ada di data.json")
	}

	raw, err := json.Marshal(map[string]any{"catatan": []map[string]any{{
		"id": "88888888-2222-4333-8444-555555555555", "pasien": pid, "titik": data.Titik[0].ID,
		"waktu":  time.Now().UTC().Add(-time.Hour).Format(time.RFC3339),
		"alasan": "TINDAK_KADER", "kelompok": []string{"DEWASA"}, "kegiatan": []string{"EDUKASI"},
		"hasil": "BELUM_AKSES", "tindak": "SELESAI",
	}}})
	if err != nil {
		t.Fatal(err)
	}

	// 8 kiriman paralel identik: tepat 1 tersimpan, 7 sudah.
	const n = 8
	hasil := make([]HasilUji, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			req, reqErr := http.NewRequest(http.MethodPost, srv.URL+"/rme/pustu/sinkron", strings.NewReader(string(raw)))
			if reqErr != nil {
				t.Errorf("req %d: %v", idx, reqErr)
				return
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-Autosave", "1")
			resp, doErr := pu.tahan.Do(req)
			if doErr != nil {
				t.Errorf("do %d: %v", idx, doErr)
				return
			}
			b, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			var j struct {
				Hasil []HasilUji `json:"hasil"`
			}
			if resp.StatusCode != http.StatusOK || json.Unmarshal(b, &j) != nil || len(j.Hasil) != 1 {
				t.Errorf("sinkron %d = %d %s", idx, resp.StatusCode, b)
				return
			}
			hasil[idx] = j.Hasil[0]
		}(i)
	}
	wg.Wait()

	simpan, sudah := 0, 0
	for _, h := range hasil {
		switch h.Status {
		case "tersimpan":
			simpan++
		case "sudah":
			sudah++
		default:
			t.Errorf("status tak terduga: %+v", h)
		}
	}
	if simpan != 1 || sudah != n-1 {
		t.Fatalf("hasil paralel = tersimpan:%d sudah:%d, want 1 dan %d", simpan, sudah, n-1)
	}

	// Baca paralel seluruh halaman utama Pustu.
	var wgRead sync.WaitGroup
	for _, path := range []string{"/rme/pustu", "/rme/pustu/pws", "/rme/pustu/mingguan", "/rme/pustu/rekap-kader", "/rme/pustu/luring/data.json"} {
		wgRead.Add(1)
		go func(p string) {
			defer wgRead.Done()
			req, reqErr := http.NewRequest(http.MethodGet, srv.URL+p, nil)
			if reqErr != nil {
				t.Errorf("req %s: %v", p, reqErr)
				return
			}
			resp, doErr := pu.ikuti.Do(req)
			if doErr != nil {
				t.Errorf("do %s: %v", p, doErr)
				return
			}
			_, _ = io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Errorf("GET %s paralel = %d", p, resp.StatusCode)
			}
		}(path)
	}
	wgRead.Wait()
}
