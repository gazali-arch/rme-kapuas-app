package main

import (
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
)

// TestRMPustuBatasDesa: nakes Pustu tidak melihat rincian kunjungan Puskesmas induk, juga lewat rute lintas;
// dokter Puskesmas tetap melihat; kunjungan di titik layanan desa Pustu itu sendiri tetap terbuka.
func TestRMPustuBatasDesa(t *testing.T) {
	srv := testServer(t)
	loket := masuk(t, srv, "loket1")
	_, _, h := loket.do(t, loket.tahan, http.MethodPost, "/rme/loket/daftar/P-0008", url.Values{
		"poli": {"UMUM|dr. Contoh A"}, "penjamin": {"UMUM"}, "jenis": {"Sakit"}, "lanjut": {"1"},
	}, nil)
	m := regexp.MustCompile(`^/rme/loket/tiket/(V-\d+)$`).FindStringSubmatch(h.Get("Location"))
	if m == nil {
		t.Fatalf("daftar kunjungan Puskesmas gagal: %q", h.Get("Location"))
	}
	vid := m[1]
	const keluhan = "Nyeri ulu hati rahasia puskesmas"
	auto := map[string]string{"X-Autosave": "1"}
	dokter := masuk(t, srv, "dokter1")
	if code, _ := dokter.post(t, "/rme/poli/"+vid+"/mulai", nil, nil); code != http.StatusSeeOther {
		t.Fatalf("mulai = %d", code)
	}
	if code, _ := dokter.post(t, "/rme/poli/"+vid+"/simpan/anamnesis", url.Values{"keluhan_utama": {keluhan}}, auto); code != http.StatusOK {
		t.Fatalf("simpan anamnesis = %d", code)
	}
	if code, _ := dokter.post(t, "/rme/poli/"+vid+"/dx", url.Values{"kode": {"K30"}}, nil); code >= 400 {
		t.Fatalf("diagnosis = %d", code)
	}

	if code, page, _ := dokter.get(t, "/rme/poli/rm/P-0008", nil); code != http.StatusOK || !strings.Contains(page, keluhan) {
		t.Fatalf("dokter harus melihat rincian: %d", code)
	}

	pu := masuk(t, srv, "pustu1")
	code, page, _ := pu.get(t, "/rme/poli/rm/P-0008", nil)
	if code != http.StatusOK {
		t.Fatalf("rekam medis oleh Pustu = %d", code)
	}
	if strings.Contains(page, keluhan) || strings.Contains(page, "K30") {
		t.Error("nakes Pustu melihat rincian kunjungan di luar desanya")
	}
	code, page = pu.post(t, "/rme/poli/rm-lintas", url.Values{"pid": {"P-0008"}, "alasan": {"ingin melihat riwayat pasien"}}, nil)
	if strings.Contains(page, keluhan) || strings.Contains(page, "K30") {
		t.Errorf("rute lintas (%d) membuka rincian untuk nakes Pustu", code)
	}
}
