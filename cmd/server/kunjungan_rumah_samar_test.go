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

// kunjunganRumahSelesai mendaftarkan P-0004 ke Kunjungan Sehat dan menyelesaikan kunjungan rumah dengan alasan tertentu.
func kunjunganRumahSelesai(t *testing.T, masukLoket, masukPerawat *klien, alasan string, kegiatan []string) {
	t.Helper()
	_, _, h := masukLoket.do(t, masukLoket.tahan, http.MethodPost, "/rme/loket/daftar/P-0004", url.Values{
		"poli": {"SEHAT|Ns. Contoh E"}, "penjamin": {"BPJS"}, "setuju": {"PASIEN_TERTULIS"}, "jenis": {"Sehat"}, "lanjut": {"1"},
	}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	masukPerawat.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	masukPerawat.post(t, "/rme/poli/"+vid+"/simpan/sehat", url.Values{"layanan": {"kunjungan_rumah"}}, nil)
	if code, _ := masukPerawat.post(t, "/rme/poli/"+vid+"/simpan/rumah", url.Values{"kr_alasan": {alasan}, "kr_kelompok": {"LANSIA"}, "kr_kegiatan": kegiatan, "kr_hasil": {"BELUM_AKSES"}, "kr_tindak": {"RUJUK"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan rumah = %d", code)
	}
	if code, body := masukPerawat.post(t, "/rme/poli/"+vid+"/selesai", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusSeeOther {
		t.Fatalf("selesai = %d: %.200s", code, body)
	}
}

// TestKunjunganRumahSamarPerPeran: rekap kunjungan rumah Puskesmas menyamarkan nama dan menyembunyikan No. RM bagi
// peran tanpa izin periksa; baris sensitif (pantau minum obat) memakai 3 karakter awal untuk Kapus.
func TestKunjunganRumahSamarPerPeran(t *testing.T) {
	srv := testServer(t)
	lo, pe := masuk(t, srv, "loket1"), masuk(t, srv, "perawat1")
	kunjunganRumahSelesai(t, lo, pe, "PANTAU_OBAT", []string{"PANTAU_OBAT"})

	penuh := regexp.MustCompile(`P-0004`)
	for _, user := range []string{"kapus1", "admin1"} {
		k := masuk(t, srv, user)
		code, page, _ := k.get(t, "/rme/laporan/kunjungan-rumah", nil)
		if code != http.StatusOK {
			t.Fatalf("%s = %d, want 200", user, code)
		}
		if strings.Contains(page, "Pemantauan minum obat (hipertensi") || !strings.Contains(page, "Pantauan pengobatan") {
			t.Errorf("%s: alasan sensitif harus generik", user)
		}
		if strings.Contains(page, "Ahmad Fauzi") || strings.Contains(page, "9999000000000004") {
			t.Errorf("%s: nama lengkap/NIK tidak boleh tampil", user)
		}
		if penuh.MatchString(page) || regexp.MustCompile(`P-\d{4}</span>`).MatchString(page) {
			t.Errorf("%s: No. RM tidak boleh tampil", user)
		}
		if !regexp.MustCompile(`<td>[^<\s]{3}\*+<br>`).MatchString(page) {
			t.Errorf("%s: nama baris sensitif harus 3 karakter awal lalu bintang", user)
		}
	}
	_, p, _ := masuk(t, srv, "kapus1").get(t, "/rme/laporan/kunjungan-rumah", nil)
	if !strings.Contains(p, "Keluarga berisiko yang dikunjungi</td>") || !regexp.MustCompile(`dikunjungi</td><td class="r mono">1<`).MatchString(p) {
		t.Error("ringkasan jumlah tidak boleh berubah oleh penyamaran")
	}

	// dinkes_bidang: rute per orang ditolak (IzinLaporanOrang); penyamarannya tetap diuji di tingkat paket.
	dk := tamu(t, srv)
	if code, j := masukDinkes(t, dk, "dinkes1", "demo", nil); code != http.StatusOK || !j.OK {
		t.Fatalf("masuk dinkes1 = %d", code)
	}
	code, page, _ := dk.get(t, "/rme/laporan/kunjungan-rumah", nil)
	if code != http.StatusForbidden {
		t.Fatalf("dinkes1 GET kunjungan-rumah = %d, want 403", code)
	}
	for _, dilarang := range []string{"P-0004", "Ahmad Fauzi", "9999000000000004", "Pemantauan minum obat (hipertensi"} {
		if strings.Contains(page, dilarang) {
			t.Errorf("dinkes: respons 403 memuat %q", dilarang)
		}
	}
}

// TestKunjunganRumahBarisBiasaPerPeran: kunjungan rumah tanpa penanda sensitif (alasan pendampingan, pasien tanpa
// riwayat TB/HIV) tampil nama lengkap bagi Kapus dan berinisial bagi Admin; Dinkes ditolak (403); No. RM tersembunyi; tanpa
// sesi tidak ada isi rekap.
func TestKunjunganRumahBarisBiasaPerPeran(t *testing.T) {
	srv := testServer(t)
	kunjunganRumahSelesai(t, masuk(t, srv, "loket1"), masuk(t, srv, "perawat1"), "PENDAMPINGAN", []string{"EDUKASI"})

	_, kp, _ := masuk(t, srv, "kapus1").get(t, "/rme/laporan/kunjungan-rumah", nil)
	if !strings.Contains(kp, "Ahmad Fauzi") || strings.Contains(kp, "P-0004") {
		t.Error("kapus: baris biasa harus bernama lengkap tanpa No. RM")
	}
	if strings.Contains(kp, "Pantauan pengobatan") {
		t.Error("kapus: baris biasa tidak boleh bergaya sensitif")
	}
	_, ap, _ := masuk(t, srv, "admin1").get(t, "/rme/laporan/kunjungan-rumah", nil)
	dk := tamu(t, srv)
	if code, j := masukDinkes(t, dk, "dinkes1", "demo", nil); code != http.StatusOK || !j.OK {
		t.Fatalf("masuk dinkes1 = %d", code)
	}
	dcode, _, _ := dk.get(t, "/rme/laporan/kunjungan-rumah", nil)
	if dcode != http.StatusForbidden {
		t.Errorf("dinkes1 kunjungan-rumah = %d, want 403", dcode)
	}
	for nama, page := range map[string]string{"admin1": ap} {
		if strings.Contains(page, "Ahmad Fauzi") || strings.Contains(page, "P-0004") || !strings.Contains(page, "A*** F***") {
			t.Errorf("%s: baris biasa harus berinisial tanpa No. RM", nama)
		}
	}

	code, page, _ := tamu(t, srv).get(t, "/rme/laporan/kunjungan-rumah", nil)
	if strings.Contains(page, "Ahmad") || strings.Contains(page, "Rekap mingguan kunjungan rumah") || strings.Contains(page, "A*** F***") {
		t.Errorf("tanpa sesi: code %d, isi rekap tidak boleh tampil", code)
	}
}

// daftarP0004 mendaftarkan P-0004 ke poli pada unit (cookie rme-unit; kosong = unit bawaan) dan mengembalikan VID.
func daftarP0004(t *testing.T, lo *klien, poli, unit string) (vid string, hdr map[string]string) {
	t.Helper()
	if unit != "" {
		hdr = map[string]string{"Cookie": "rme-unit=" + unit}
	}
	_, _, h := lo.do(t, lo.tahan, http.MethodPost, "/rme/loket/daftar/P-0004", url.Values{
		"poli": {poli}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"},
	}, hdr)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar P-0004 gagal (unit %q): %q", unit, h.Get("Location"))
	}
	return m[1], hdr
}

// riwayatDx membuat kunjungan lain P-0004 dengan diagnosis tertentu pada unit (kosong = unit bawaan).
func riwayatDx(t *testing.T, srv *httptest.Server, kode, unit string) {
	t.Helper()
	vid, hdr := daftarP0004(t, masuk(t, srv, "loket1"), "UMUM|dr. Contoh A", unit)
	dok := masuk(t, srv, "dokter1")
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, hdr)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/dx", url.Values{"kode": {kode}}, hdr); code != http.StatusSeeOther {
		t.Fatalf("tambah dx %s = %d", kode, code)
	}
}

// halamanKR mengambil rekap kunjungan rumah sebagai kapus1 dan admin1; dinkes1 harus 403 (tidak ada isi untuk diperiksa).
func halamanKR(t *testing.T, srv *httptest.Server) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, user := range []string{"kapus1", "admin1"} {
		code, page, _ := masuk(t, srv, user).get(t, "/rme/laporan/kunjungan-rumah", nil)
		if code != http.StatusOK {
			t.Fatalf("%s = %d", user, code)
		}
		out[user] = page
	}
	dk := tamu(t, srv)
	if code, j := masukDinkes(t, dk, "dinkes1", "demo", nil); code != http.StatusOK || !j.OK {
		t.Fatalf("masuk dinkes1 = %d", code)
	}
	if code, _, _ := dk.get(t, "/rme/laporan/kunjungan-rumah", nil); code != http.StatusForbidden {
		t.Fatalf("dinkes1 = %d, want 403", code)
	}
	return out
}

// periksaSamarRiwayat memastikan baris P-0004 tersamar 3 huruf + bintang (bukan lengkap, bukan inisial).
func periksaSamarRiwayat(t *testing.T, halaman map[string]string) {
	t.Helper()
	samar := regexp.MustCompile(`<td>Ahm\*+<br>`)
	for user, page := range halaman {
		if !samar.MatchString(page) {
			t.Errorf("%s: nama harus 3 huruf awal + bintang", user)
		}
		for _, dilarang := range []string{"Ahmad Fauzi", "A*** F***", "P-0004", "9999000000000004"} {
			if strings.Contains(page, dilarang) {
				t.Errorf("%s: halaman memuat %q", user, dilarang)
			}
		}
	}
}

// TestKunjunganRumahSamarLewatRiwayat: kunjungan rumah tanpa penanda sendiri tetap tersamar bila pasien punya
// kunjungan lain dengan diagnosis HIV atau TB (HIV dan TB lewat riwayat saja).
func TestKunjunganRumahSamarLewatRiwayat(t *testing.T) {
	for nama, kode := range map[string]string{"HIV": hivKode(t), "TB": "A15.0"} {
		t.Run(nama, func(t *testing.T) {
			srv := testServer(t)
			riwayatDx(t, srv, kode, "")
			kunjunganRumahSelesai(t, masuk(t, srv, "loket1"), masuk(t, srv, "perawat1"), "PENDAMPINGAN", []string{"EDUKASI"})
			periksaSamarRiwayat(t, halamanKR(t, srv))
		})
	}
}

// TestKunjunganRumahSamarRiwayatLintasPuskesmas: riwayat HIV hanya di Puskesmas lain tetap menyamarkan baris.
func TestKunjunganRumahSamarRiwayatLintasPuskesmas(t *testing.T) {
	srv := testServer(t)
	riwayatDx(t, srv, hivKode(t), "pkm-palingkau")
	kunjunganRumahSelesai(t, masuk(t, srv, "loket1"), masuk(t, srv, "perawat1"), "PENDAMPINGAN", []string{"EDUKASI"})
	periksaSamarRiwayat(t, halamanKR(t, srv))
}

// TestKunjunganRumahBatalTidakMenyamarkan: kunjungan sensitif (Poli TB) yang dibatalkan tidak menandai pasien.
func TestKunjunganRumahBatalTidakMenyamarkan(t *testing.T) {
	srv := testServer(t)
	lo := masuk(t, srv, "loket1")
	vid, _ := daftarP0004(t, lo, "TB|Ns. Contoh H", "")
	if code, _ := lo.post(t, "/rme/loket/antrean/"+vid+"/status", url.Values{"status": {"BATAL"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("batal = %d", code)
	}
	kunjunganRumahSelesai(t, lo, masuk(t, srv, "perawat1"), "PENDAMPINGAN", []string{"EDUKASI"})
	_, kp, _ := masuk(t, srv, "kapus1").get(t, "/rme/laporan/kunjungan-rumah", nil)
	if !strings.Contains(kp, "Ahmad Fauzi") {
		t.Error("kunjungan batal tidak boleh menyamarkan baris biasa bagi kapus")
	}
}

// hivKode mengembalikan kode ICD-10 HIV yang dikenali laporan.DxHIV (B20.0).
func hivKode(t *testing.T) string {
	t.Helper()
	const kode = "B20.0"
	if !laporan.DxHIV([]rajal.Dx{{Kode: kode}}) {
		t.Fatalf("%s tidak dikenali laporan.DxHIV", kode)
	}
	return kode
}
