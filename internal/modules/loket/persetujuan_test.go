package loket_test

import (
	"context"
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

var olehSetuju = audit.Pelaku{UserID: "u-uji", Username: "loket1", Peran: "loket_kasir", FacilityID: "pkm-mantangai"}

func TestPersetujuanJKNWajibUmumTidak(t *testing.T) {
	s := newStore(t)
	u := s.UnitByID("pkm-mantangai")
	// P-0001 BPJS aktif (lihat store_test). JKN tanpa persetujuan ditolak dan tidak membuat kunjungan.
	_, err := s.DaftarKunjunganBerpersetujuan(u, "P-0001", "PTM", "dr. Contoh A", "BPJS", "Sakit", loket.Persetujuan{}, olehSetuju)
	if err == nil || !strings.Contains(err.Error(), "persetujuan") {
		t.Fatalf("JKN tanpa persetujuan: err = %v", err)
	}
	if s.AdaAktif(u, "P-0001", "PTM") {
		t.Fatal("kunjungan terbentuk walau persetujuan kosong")
	}
	// Umum tidak wajib; isian yang terkirim diabaikan dan tidak disimpan.
	k, err := s.DaftarKunjunganBerpersetujuan(u, "P-0002", "UMUM", "dr. Contoh A", "UMUM", "Sakit", loket.Persetujuan{}, olehSetuju)
	if err != nil || !k.Persetujuan.Kosong() {
		t.Fatalf("Umum tanpa persetujuan: %+v, err = %v", k.Persetujuan, err)
	}
	k2, err := s.DaftarKunjunganBerpersetujuan(u, "P-0004", "UMUM", "dr. Contoh A", "UMUM", "Sakit", loket.Persetujuan{Dasar: loket.SetujuPasienTertulis}, olehSetuju)
	if err != nil || !k2.Persetujuan.Kosong() {
		t.Errorf("persetujuan tersimpan pada kunjungan Umum: %+v, err = %v", k2.Persetujuan, err)
	}
	// JKN dengan pilihan sah tersimpan.
	kb, err := s.DaftarKunjunganBerpersetujuan(u, "P-0001", "PTM", "dr. Contoh A", "BPJS", "Sakit", loket.Persetujuan{Dasar: loket.SetujuPasienElektronik}, olehSetuju)
	if err != nil {
		t.Fatal(err)
	}
	row, _ := s.KunjunganByID(kb.ID)
	if row.K.Persetujuan.Dasar != loket.SetujuPasienElektronik || row.K.Persetujuan.Label() != "Pasien sendiri, elektronik" {
		t.Errorf("persetujuan tersimpan = %+v (%s)", row.K.Persetujuan, row.K.Persetujuan.Label())
	}
}

func TestPersetujuanHubunganKeluargaWajib(t *testing.T) {
	tests := []struct {
		nama string
		p    loket.Persetujuan
		ok   bool
	}{
		{"keluarga tertulis tanpa hubungan", loket.Persetujuan{Dasar: loket.SetujuKeluargaTertulis}, false},
		{"keluarga elektronik tanpa hubungan", loket.Persetujuan{Dasar: loket.SetujuKeluargaElektronik}, false},
		{"keluarga dengan hubungan bebas", loket.Persetujuan{Dasar: loket.SetujuKeluargaTertulis, Hubungan: "tetangga sebelah"}, false},
		{"pasien sendiri dengan hubungan", loket.Persetujuan{Dasar: loket.SetujuPasienTertulis, Hubungan: "ORANG_TUA"}, false},
		{"dasar tidak dikenal", loket.Persetujuan{Dasar: "LISAN"}, false},
		{"suami/istri", loket.Persetujuan{Dasar: loket.SetujuKeluargaTertulis, Hubungan: "SUAMI_ISTRI"}, true},
		{"anak dewasa", loket.Persetujuan{Dasar: loket.SetujuKeluargaElektronik, Hubungan: "ANAK_DEWASA"}, true},
		{"orang tua", loket.Persetujuan{Dasar: loket.SetujuKeluargaTertulis, Hubungan: "ORANG_TUA"}, true},
		{"saudara kandung", loket.Persetujuan{Dasar: loket.SetujuKeluargaTertulis, Hubungan: "SAUDARA_KANDUNG"}, true},
		{"ahli waris", loket.Persetujuan{Dasar: loket.SetujuKeluargaElektronik, Hubungan: "AHLI_WARIS"}, true},
		{"pasien sendiri tertulis", loket.Persetujuan{Dasar: loket.SetujuPasienTertulis}, true},
	}
	for _, tc := range tests {
		t.Run(tc.nama, func(t *testing.T) {
			if err := tc.p.Validasi(); (err == nil) != tc.ok {
				t.Errorf("Validasi(%+v) = %v, ok seharusnya %v", tc.p, err, tc.ok)
			}
			s := newStore(t)
			u := s.UnitByID("pkm-mantangai")
			_, err := s.DaftarKunjunganBerpersetujuan(u, "P-0001", "PTM", "dr. Contoh A", "BPJS", "Sakit", tc.p, olehSetuju)
			if (err == nil) != tc.ok {
				t.Errorf("DaftarKunjunganBerpersetujuan err = %v, ok seharusnya %v", err, tc.ok)
			}
		})
	}
}

func TestPersetujuanDataLamaTetapTerbaca(t *testing.T) {
	s := newStore(t)
	m := newMem()
	if err := s.PakaiPenyimpan(context.Background(), m, true); err != nil {
		t.Fatal(err)
	}
	// Kunjungan BPJS lama/seed tidak punya persetujuan.
	var bpjs int
	for id, ku := range m.kunjungan {
		if ku.Penjamin != "BPJS" {
			continue
		}
		bpjs++
		if !ku.Persetujuan.Kosong() || ku.Persetujuan.Label() != "Belum dicatat" {
			t.Errorf("kunjungan lama %s: persetujuan = %+v (%q)", id, ku.Persetujuan, ku.Persetujuan.Label())
		}
	}
	if bpjs == 0 {
		t.Fatal("data contoh tanpa kunjungan BPJS; uji tidak bermakna")
	}
	// Persetujuan baru ikut tersimpan dan terbaca ulang; kunjungan lama tetap kosong.
	u := s.UnitByID("pkm-mantangai")
	k, err := s.DaftarKunjunganBerpersetujuan(u, "P-0001", "PTM", "dr. Contoh A", "BPJS", "Sakit",
		loket.Persetujuan{Dasar: loket.SetujuKeluargaTertulis, Hubungan: "ANAK_DEWASA"}, olehSetuju)
	if err != nil {
		t.Fatal(err)
	}
	s2 := newStore(t)
	if err := s2.PakaiPenyimpan(context.Background(), m, false); err != nil {
		t.Fatal(err)
	}
	row, ok := s2.KunjunganByID(k.ID)
	if !ok || row.K.Persetujuan.Dasar != loket.SetujuKeluargaTertulis || row.K.Persetujuan.Hubungan != "ANAK_DEWASA" {
		t.Fatalf("persetujuan termuat = %+v", row.K.Persetujuan)
	}
	if got := row.K.Persetujuan.Label(); got != "Keluarga terdekat (pasien tidak cakap), tertulis, hubungan: Anak dewasa" {
		t.Errorf("label = %q", got)
	}
}

func TestPersetujuanAuditHanyaKodeBaku(t *testing.T) {
	s := newStore(t)
	u := s.UnitByID("pkm-mantangai")
	// Teks bebas pada hubungan ditolak sehingga tidak pernah sampai ke jejak.
	bebas := "Budi tetangga, KTP-SECRET-123"
	if _, err := s.DaftarKunjunganBerpersetujuan(u, "P-0001", "PTM", "dr. Contoh A", "BPJS", "Sakit",
		loket.Persetujuan{Dasar: loket.SetujuKeluargaTertulis, Hubungan: bebas}, olehSetuju); err == nil {
		t.Fatal("hubungan teks bebas diterima")
	}
	k, err := s.DaftarKunjunganBerpersetujuan(u, "P-0001", "PTM", "dr. Contoh A", "BPJS", "Sakit",
		loket.Persetujuan{Dasar: loket.SetujuKeluargaElektronik, Hubungan: "AHLI_WARIS"}, olehSetuju)
	if err != nil {
		t.Fatal(err)
	}
	var target string
	for _, e := range s.Jejak(u.ID, 200) {
		if e.Aksi == "CREATE kunjungan" && strings.HasPrefix(e.Target, k.ID+" ") {
			target = e.Target
		}
		if strings.Contains(e.Target, "KTP-SECRET") || strings.Contains(e.Target, "tetangga") {
			t.Errorf("teks bebas masuk jejak: %q", e.Target)
		}
	}
	if !strings.Contains(target, "persetujuan_admin=KELUARGA_ELEKTRONIK") || !strings.Contains(target, "hubungan=AHLI_WARIS") {
		t.Errorf("jejak pendaftaran tidak memuat kode baku: %q", target)
	}
}
