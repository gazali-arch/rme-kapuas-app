package main

import (
	"bytes"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/xuri/excelize/v2"
)

// TestRawatInapHTTP: pasien UGD dengan rencana rawat inap diterima perawat, seluruh tab tampil, observasi memberi
// zona EWS, instruksi lisan diverifikasi dokter dengan PIN, resume pulang mengunci catatan, dan Formulir 10
// bagian II terisi otomatis. Loket tidak dapat membuka rawat inap.
func TestRawatInapHTTP(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0005", url.Values{"poli": {"UGD|dr. Jaga Contoh"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar UGD gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	dok := masuk(t, srv, "dokter1")
	dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil)
	dok.post(t, "/rme/poli/"+vid+"/dx", url.Values{"kode": {"A09"}}, nil)
	dok.post(t, "/rme/poli/"+vid+"/simpan/anamnesis", url.Values{"keluhan_utama": {"Diare lebih dari 5 kali sejak kemarin"}, "alergi_jenis": {"Tidak ada"}}, nil)
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/simpan/akhir", url.Values{"rtl": {"Rujuk ke rawat inap"}, "prognosis": {"Baik"}}, nil); code >= 400 {
		t.Fatalf("simpan rtl = %d", code)
	}
	if _, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil); !strings.Contains(page, "Buka Rawat Inap untuk menerima pasien") || !strings.Contains(page, `href="/rme/igd?tab=ranap"`) {
		t.Error("layar pemeriksaan harus menautkan ke Rawat Inap setelah rujuk ke rawat inap dipilih")
	}

	if code, _, _ := lk.get(t, "/rme/ranap", nil); code != http.StatusForbidden {
		t.Errorf("loket1 membuka rawat inap = %d, want 403", code)
	}
	pr := masuk(t, srv, "perawat1")
	code, page, _ := pr.get(t, "/rme/ranap", nil)
	if code != http.StatusOK || !strings.Contains(page, "Papan tempat tidur") || !strings.Contains(page, `name="vid" value="`+vid+`"`) {
		t.Fatalf("daftar rawat inap = %d, harus memuat calon %s", code, vid)
	}
	code, page, h = pr.do(t, pr.tahan, http.MethodPost, "/rme/ranap/masuk", url.Values{"vid": {vid}, "bed": {"B-1"}, "dpjp": {"dr. Jaga Contoh"},
		"indikasi": {"Diare dengan dehidrasi"}, "kebidanan": {"1"}}, nil)
	rm := regexp.MustCompile(`^/rme/ranap/(R-\d+)\?`).FindStringSubmatch(h.Get("Location"))
	if code != http.StatusSeeOther || rm == nil {
		t.Fatalf("terima pasien = %d %q: %.300s", code, h.Get("Location"), page)
	}
	rid := rm[1]
	for _, tab := range []string{"masuk", "asesmen", "observasi", "cppt", "persalinan", "pulang"} {
		if code, page, _ := pr.get(t, "/rme/ranap/"+rid+"?tab="+tab, nil); code != http.StatusOK || !strings.Contains(page, "Rawat Inap") {
			t.Errorf("tab %s = %d", tab, code)
		}
	}
	post := func(k *klien, aksi string, v url.Values) {
		t.Helper()
		if code, body := k.post(t, "/rme/ranap/"+rid+"/"+aksi, v, nil); code != http.StatusSeeOther {
			t.Fatalf("%s = %d: %.400s", aksi, code, body)
		}
	}
	post(pr, "persetujuan", url.Values{"penanggung": {"Ibu Pasien"}, "hubungan": {"ORANGTUA"}, "orientasi": {"P1", "P2", "P3"}, "sentralisasi": {"1"}})
	waktu := func(jam int) string {
		return time.Now().In(loket.WIB).Add(time.Duration(jam) * time.Hour).Format("2006-01-02T15:04")
	}
	post(pr, "partograf", url.Values{"waktu": {waktu(-6)}, "djj": {"140"}, "pembukaan": {"4"}, "ketuban": {"J"}, "kontraksi": {"3"}, "durasi": {"20-40"}})
	post(pr, "partograf", url.Values{"waktu": {waktu(-2)}, "djj": {"150"}, "pembukaan": {"6"}, "penurunan": {"3"}})
	post(pr, "catatan", url.Values{"c_cara": {"Spontan"}, "c_penolong": {"Bidan"}, "c_keadaan_ibu": {"Sehat"}, "c_pendamping": {"Suami", "Keluarga"}})
	post(pr, "kala4", url.Values{"jam_ke": {"1"}, "sistolik": {"110"}, "diastolik": {"70"}, "nadi": {"80"}, "kontraksi": {"BAIK"}, "perdarahan": {"60"}})
	post(pr, "bayi", url.Values{"lahir": {waktu(0)}, "jk": {"L"}, "jenis": {"TUNGGAL"}, "keadaan": {"HIDUP"}, "bb": {"3100"}, "pb": {"49"}, "gestasi": {"39"}})
	post(pr, "apgar", url.Values{"idx": {"0"}, "menit": {"1"}, "j_appearance": {"3"}, "j_pulse": {"3"}, "j_grimace": {"3"}, "j_activity": {"3"}, "j_respiration": {"3"}})
	post(pr, "bayi_isian", url.Values{"idx": {"0"}, "b_nama_ayah": {"Budi Contoh"}, "b_nama_bayi": {"Aisyah"}, "b_hb0": {"Diberikan"}})
	post(pr, "shk", url.Values{"idx": {"0"}, "diambil": {waktu(0)}, "status": {"DIAMBIL"}, "p_transfusi": {"Tidak"}})
	post(pr, "nifas", url.Values{"ke": {"KF1"}, "layanan": {"ttv", "vitamin_a"}, "lokhia": {"RUBRA"}})
	if code, body := pr.post(t, "/rme/ranap/"+rid+"/skl", url.Values{"idx": {"0"}, "pin": {"000000"}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("SKL dengan PIN salah = %d: %.200s", code, body)
	}
	post(pr, "skl", url.Values{"idx": {"0"}, "pin": {auth.DemoPIN}})
	_, page, _ = pr.get(t, "/rme/ranap/"+rid+"?tab=persalinan", nil)
	for _, want := range []string{"Partograf WHO", "<svg", "pg-buka", "APGAR 1 menit: 10", "Keterangan Lahir SKL/", "Sampel SHK: Sampel diambil", "Kelengkapan berkas", `id="ps-kala4"`} {
		if !strings.Contains(page, want) {
			t.Errorf("tab persalinan tanpa %q", want)
		}
	}
	if code, page, _ := pr.get(t, "/rme/ranap/"+rid+"/skl/0", nil); code != http.StatusOK || !strings.Contains(page, "KETERANGAN LAHIR") || !strings.Contains(page, "Budi Contoh") || !strings.Contains(page, "Ditandatangani secara elektronik") {
		t.Errorf("halaman Keterangan Lahir = %d", code)
	}
	if code, _, _ := pr.get(t, "/rme/ranap/"+rid+"/skl/5", nil); code != http.StatusNotFound {
		t.Errorf("SKL bayi tidak ada = %d, want 404", code)
	}
	ujiPDFdanVerifikasiSKL(t, srv, pr, rid)
	post(pr, "observasi", url.Values{"rr": {"32"}, "spo2": {"93"}, "o2": {"UDARA"}, "sistolik": {"85"}, "diastolik": {"60"}, "nadi": {"125"}, "suhu": {"38,4"}, "kesadaran": {"1"}, "nyeri": {"2"}})
	post(pr, "penilaian", url.Values{"instr": {"morse"}, "j_riwayat_jatuh": {"2"}, "j_diagnosis_sekunder": {"1"}, "j_alat_bantu": {"1"}, "j_terapi_iv": {"2"}, "j_cara_berjalan": {"1"}, "j_status_mental": {"1"}})
	post(pr, "cppt", url.Values{"profesi": {"PERAWAT"}, "s": {"Lemas"}, "instruksi": {"Infus RL 20 tpm"}, "jenis": {"PO"}, "pemberi": {"dr. Jaga Contoh"}})
	post(pr, "obat", url.Values{"nama": {"Oralit"}, "dosis": {"200 ml"}, "rute": {"oral"}, "frekuensi": {"tiap BAB"}})
	post(pr, "mar", url.Values{"idx": {"0"}, "kode": {"GIV"}})
	_, page, _ = pr.get(t, "/rme/ranap/"+rid+"?tab=observasi", nil)
	if !strings.Contains(page, "zona-merah") || !strings.Contains(page, "38,4") {
		t.Error("observasi harus tampil dengan zona EWS merah")
	}
	_, page, _ = pr.get(t, "/rme/ranap/"+rid+"?tab=asesmen", nil)
	if !strings.Contains(page, "Risiko tinggi") {
		t.Error("penilaian Morse 45 harus berkategori risiko tinggi")
	}
	if !strings.Contains(page, "Diare lebih dari 5 kali sejak kemarin") || !strings.Contains(page, "isian awal") || !strings.Contains(page, `data-mode-bagian="satu"`) || !strings.Contains(page, `id="as-medis"`) {
		t.Error("asesmen harus berbagian lipat dan terisi awal dari pemeriksaan UGD")
	}
	post(pr, "asesmen", url.Values{"a_keluhan_utama": {"Diare lebih dari 5 kali sejak kemarin"}, "a_tujuan_perawatan": {"Dehidrasi teratasi"}})
	if _, page, _ := pr.get(t, "/rme/ranap/"+rid+"?tab=cppt", nil); !strings.Contains(page, "TTV terakhir") || !strings.Contains(page, "TD 85/60 mmHg") {
		t.Error("CPPT harus menyediakan isian TTV terakhir dari observasi")
	}
	post(dok, "dpjp_tambah", url.Values{"dpjp": {"dr. Konsulen Contoh"}})
	if _, page, _ := pr.get(t, "/rme/ranap/"+rid+"?tab=masuk", nil); !strings.Contains(page, "dr. Konsulen Contoh") {
		t.Error("dokter rawat bersama harus tampil")
	}
	if _, page, _ := dok.get(t, "/rme/ranap/"+rid+"?tab=pulang", nil); !strings.Contains(page, "Susun dari catatan") {
		t.Error("resume pulang harus menyediakan isian dari catatan")
	}
	if code, body := pr.post(t, "/rme/ranap/"+rid+"/verifikasi", url.Values{"idx": {"0"}, "pin": {auth.DemoPIN}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "hanya oleh dokter") {
		t.Errorf("perawat memverifikasi instruksi lisan = %d", code)
	}
	if code, _ := dok.post(t, "/rme/ranap/"+rid+"/verifikasi", url.Values{"idx": {"0"}, "pin": {"000000"}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("verifikasi PIN salah = %d", code)
	}
	post(dok, "verifikasi", url.Values{"idx": {"0"}, "pin": {auth.DemoPIN}})
	_, page, _ = pr.get(t, "/rme/ranap", nil)
	if !strings.Contains(page, "/rme/ranap/"+rid) || strings.Contains(page, `name="vid" value="`+vid+`"`) {
		t.Error("pasien harus di papan tempat tidur dan tidak lagi menunggu")
	}
	post(dok, "pulang", url.Values{"cara": {"SEMBUH"}, "kondisi": {"Baik"}, "dx": {"A09"}, "resume": {"Rehidrasi oral, membaik"}, "pin": {auth.DemoPIN}})
	_, page, _ = dok.get(t, "/rme/ranap/"+rid+"?tab=pulang", nil)
	if !strings.Contains(page, "Ditandatangani secara elektronik") || strings.Contains(page, `action="/rme/ranap/`+rid+`/pulang"`) {
		t.Error("resume pulang harus bertanda tangan sah dan formulir pulang hilang")
	}
	if code, _ := pr.post(t, "/rme/ranap/"+rid+"/observasi", url.Values{"rr": {"16"}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("observasi setelah pulang = %d, want 422", code)
	}
	ad := masuk(t, srv, "admin1")
	if code, page, _ := ad.get(t, "/rme/admin/bridging", nil); code != http.StatusOK || !strings.Contains(page, "ENCOUNTER_RANAP") || !strings.Contains(page, rid) || !strings.Contains(page, "peringatan pra-kirim") {
		t.Errorf("antrean SATUSEHAT admin1 = %d, harus memuat pekerjaan %s dari rawat inap yang dipulangkan", code, rid)
	} else if strings.Contains(page, "9999000000000005") || strings.Contains(page, "Dewi Lestari") {
		t.Error("layar sinkronisasi tidak boleh menampilkan identitas pasien")
	}
	if code, _, _ := pr.get(t, "/rme/admin/bridging", nil); code != http.StatusForbidden {
		t.Errorf("perawat1 membuka antrean SATUSEHAT = %d, want 403", code)
	}
	if code, page, _ := pr.get(t, "/rme/ranap/"+rid+"/klaim", nil); code != http.StatusOK || !strings.Contains(page, "Lembar Ringkasan Klaim") || !strings.Contains(page, "Belum lengkap") || !strings.Contains(page, "Penjamin kunjungan asal adalah BPJS/JKN") {
		t.Errorf("halaman klaim = %d", code)
	}
	if code, body := pr.post(t, "/rme/ranap/"+rid+"/klaim", url.Values{"no_sep": {"0123R0010126V000009"}, "nilai": {"x"}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "bilangan bulat rupiah") {
		t.Errorf("nilai klaim tidak sah = %d", code)
	}
	if code, body := pr.post(t, "/rme/ranap/"+rid+"/klaim", url.Values{"no_sep": {"0123R0010126V000009"}, "nilai": {"900000"}, "berkas": {"sep", "kartu"}, "kode": {"E.1", "E.2"}, "qty": {"1", "1"}}, nil); code != http.StatusSeeOther {
		t.Errorf("simpan klaim = %d: %.200s", code, body)
	}
	if _, page, _ := pr.get(t, "/rme/ranap/"+rid+"/klaim?ok=1", nil); !strings.Contains(page, "0123R0010126V000009") || !strings.Contains(page, "Berkas klaim tersimpan") {
		t.Error("klaim tersimpan harus tampil kembali")
	}
	if code, body := pr.post(t, "/rme/ranap/"+rid+"/klaim/siap", url.Values{"pin": {auth.DemoPIN}}, nil); code != http.StatusUnprocessableEntity || !strings.Contains(body, "Lengkapi") {
		t.Errorf("tandai siap tidak lengkap = %d", code)
	}
	if code, _, _ := lk.get(t, "/rme/ranap/"+rid+"/klaim", nil); code != http.StatusForbidden {
		t.Errorf("loket1 membuka klaim = %d, want 403", code)
	}

	bulan := time.Now().In(loket.WIB).Format("2006-01")
	kp := masuk(t, srv, "kapus1")
	if code, page, _ := kp.get(t, "/rme/laporan/formulir-19?bulan="+bulan, nil); code != http.StatusOK || !strings.Contains(page, "Aisyah") || !strings.Contains(page, "Budi Contoh") || !strings.Contains(page, "3100 g / 49 cm") || !strings.Contains(page, "39 minggu") {
		t.Errorf("Formulir 19 kapus = %d, harus memuat bayi Aisyah dengan identitas lengkap", code)
	}
	if code, body, _ := kp.get(t, "/rme/laporan/formulir-19.xlsx?bulan="+bulan, nil); code != http.StatusOK || !strings.Contains(body, "PK") {
		t.Errorf("xlsx Formulir 19 = %d", code)
	}
	_, page19, _ := masuk(t, srv, "admin1").get(t, "/rme/laporan/formulir-19?bulan="+bulan, nil)
	if strings.Contains(page19, "Aisyah") || strings.Contains(page19, "Budi Contoh") || !strings.Contains(page19, "A***") {
		t.Errorf("admin1 harus melihat nama bayi dan orang tua tersamar")
	}
	for _, path := range []string{"/rme/laporan/formulir-19?bulan=" + bulan + "&lingkup=kab", "/rme/laporan/formulir-19.xlsx?bulan=" + bulan + "&lingkup=kab"} {
		if code, body, _ := masuk(t, srv, "dinkes1").get(t, path, nil); code != http.StatusForbidden || strings.Contains(body, "Aisyah") {
			t.Errorf("dinkes1 %s = %d, want 403 tanpa identitas", path, code)
		}
	}
	if code, _, _ := masuk(t, srv, "loket1").get(t, "/rme/laporan/formulir-19", nil); code != http.StatusForbidden {
		t.Errorf("loket1 membuka Formulir 19 = %d, want 403", code)
	}
	code, body, _ := kp.get(t, "/rme/laporan/formulir-10.xlsx?bulan="+bulan, nil)
	wb, err := excelize.OpenReader(bytes.NewReader([]byte(body)))
	if code != http.StatusOK || err != nil {
		t.Fatalf("xlsx Formulir 10 = %d %v", code, err)
	}
	defer func() { _ = wb.Close() }()
	rows, _ := wb.GetRows("Formulir 10")
	nilai := map[string]string{}
	for _, r := range rows[3:] {
		if len(r) >= 3 {
			nilai[r[1]] = r[2]
		}
	}
	for keg, want := range map[string]string{"Jumlah penderita rawat inap": "1",
		"Jumlah ibu hamil, melahirkan, nifas dengan gangguan kesehatan dirawat inap": "1",
		"Jumlah penderita cedera/kecelakaan dirawat inap":                            "0",
		"Jumlah penderita yang keluar sembuh dari rawat inap puskesmas":              "1",
		"Jumlah hari rawat semua penderita rawat inap":                               "1"} {
		if nilai[keg] != want {
			t.Errorf("Formulir 10 %q = %q, want %s", keg, nilai[keg], want)
		}
	}
}

// TestUGDHTTP: halaman UGD, Rawat Inap, dan PONED menampilkan pasien UGD yang belum ditriase; triase merah tersimpan
// dan tampil di antrean; kategori wajib; tab Rawat Inap dan PONED tampil; Rawat Jalan menautkan pasien UGD ke halaman
// ini; Loket tidak dapat membukanya.
func TestUGDHTTP(t *testing.T) {
	srv := testServer(t)
	lk := masuk(t, srv, "loket1")
	_, _, h := lk.do(t, lk.tahan, http.MethodPost, "/rme/loket/daftar/P-0006", url.Values{"poli": {"UGD|dr. Jaga Contoh"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"}}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar UGD gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	if code, _, _ := lk.get(t, "/rme/igd", nil); code != http.StatusForbidden {
		t.Errorf("loket1 membuka UGD = %d, want 403", code)
	}
	pr := masuk(t, srv, "perawat1")
	code, page, _ := pr.get(t, "/rme/igd", nil)
	if code != http.StatusOK || !strings.Contains(page, "Antrean UGD") || !strings.Contains(page, "Belum ditriase") || !strings.Contains(page, `href="/rme/igd/ugd/`+vid+`"`) {
		t.Fatalf("halaman UGD = %d, harus memuat pasien %s belum ditriase", code, vid)
	}
	if code, page, _ := pr.get(t, "/rme/igd/ugd/"+vid, nil); code != http.StatusOK || !strings.Contains(page, "Penilaian ABCDE") || !strings.Contains(page, "data-isi-normal") {
		t.Fatalf("formulir triase = %d", code)
	}
	if code, _ := pr.post(t, "/rme/igd/ugd/"+vid+"/triase", url.Values{"keluhan": {"Sesak"}}, nil); code != http.StatusUnprocessableEntity {
		t.Errorf("triase tanpa kategori = %d, want 422", code)
	}
	if code, body := pr.post(t, "/rme/igd/ugd/"+vid+"/triase", url.Values{"kategori": {"MERAH"}, "keluhan": {"Sesak napas sejak pagi"}, "transportasi": {"KLOTOK"},
		"rujukan": {"YA"}, "asal_rujukan": {"Pustu Contoh"}, "b": {"RR > 32 x/menit, wheezing"}}, nil); code != http.StatusSeeOther {
		t.Fatalf("simpan triase = %d: %.300s", code, body)
	}
	_, page, _ = pr.get(t, "/rme/igd?tab=ugd", nil)
	if !strings.Contains(page, "triase-merah") || !strings.Contains(page, "Triase ulang") || !strings.Contains(page, "Sesak napas sejak pagi") {
		t.Error("antrean UGD harus menampilkan triase merah")
	}
	// Jejak Layanan Saya: triase tercatat atas nama perawat yang menilai, tanpa identitas pasien.
	if code, page, _ := pr.get(t, "/rme/kinerja", nil); code != http.StatusOK || !strings.Contains(page, "Triase UGD") || strings.Contains(page, "Sesak napas") {
		t.Errorf("jejak layanan perawat = %d, harus memuat Triase UGD tanpa isi keluhan", code)
	}
	if _, page, _ := pr.get(t, "/rme/igd/ugd/"+vid, nil); !strings.Contains(page, "Riwayat triase") || !strings.Contains(page, "Pustu Contoh") {
		t.Error("riwayat triase harus tampil")
	}
	for tab, want := range map[string]string{"ranap": "Papan tempat tidur", "poned": "PONED"} {
		if code, page, _ := pr.get(t, "/rme/igd?tab="+tab, nil); code != http.StatusOK || !strings.Contains(page, want) {
			t.Errorf("tab %s = %d", tab, code)
		}
	}
	dok := masuk(t, srv, "dokter1")
	if code, _, hdr := dok.do(t, dok.tahan, http.MethodGet, "/rme/poli?poli=UGD", nil, nil); code != http.StatusSeeOther || hdr.Get("Location") != "/rme/igd?tab=ugd" {
		t.Errorf("poli UGD di Rawat Jalan harus dialihkan ke hub UGD, dapat %d %q", code, hdr.Get("Location"))
	}
	if _, page, _ := dok.get(t, "/rme/poli", nil); strings.Contains(page, "poli=UGD") || strings.Contains(page, `class="btn btn-outline btn-sm" href="/rme/igd"`) {
		t.Error("Rawat Jalan tidak boleh lagi menampilkan pilihan poli UGD atau tombol UGD di kepala halaman")
	}
	if code, _ := dok.post(t, "/rme/poli/"+vid+"/mulai", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("mulai periksa UGD = %d", code)
	}
	if _, page, _ := dok.get(t, "/rme/poli/periksa/"+vid, nil); !strings.Contains(page, `href="/rme/igd/ugd/`+vid+`"`) {
		t.Error("layar pemeriksaan UGD harus menautkan ke triase")
	}
}
