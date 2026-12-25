package rajal_test

import (
	"strings"
	"testing"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestAlergiObatTercatat(t *testing.T) {
	for _, tc := range []struct {
		ket  string
		f    map[string]string
		want string
	}{
		{"kosong", map[string]string{}, ""},
		{"tidak ada", map[string]string{"alergi_jenis": "Tidak ada"}, ""},
		{"makanan saja", map[string]string{"alergi_jenis": "Makanan", "alergi_ket": "udang"}, ""},
		{"obat dengan zat", map[string]string{"alergi_jenis": "Obat", "alergi_ket": "Amoxicillin"}, "Amoxicillin"},
		{"obat tanpa zat", map[string]string{"alergi_jenis": "Obat"}, "zat belum dirinci"},
		{"gigi", map[string]string{"gigi_alergi_obat": "Tidak Ada"}, ""},
		{"gigi ada", map[string]string{"gigi_alergi_obat": "ibuprofen"}, "ibuprofen"},
	} {
		if got := rajal.AlergiObatTercatat(tc.f); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.ket, got, tc.want)
		}
	}
}

func TestKataAlergiCocok(t *testing.T) {
	const amox = "Amoxicillin Trihydrate 250 mg Tablet"
	for _, tc := range []struct {
		ket, alergi, obat string
		want              string
	}{
		{"nama sama, huruf besar beda", "AMOXICILLIN", amox, "amoxicillin"},
		{"di antara kata lain", "Alergi obat: amoxicillin, gatal", amox, "amoxicillin"},
		{"kata pendek diabaikan", "mg", amox, ""},
		{"tiga huruf diabaikan", "tab", amox, ""},
		{"kata umum diabaikan", "obat tablet", amox, ""},
		{"tidak ada kaitan", "parasetamol", amox, ""},
		// Tidak ada silang kelas: penisilin tidak dianggap amoksisilin (tanpa sumber resmi di repo referensi).
		{"tanpa silang kelas", "penisilin", amox, ""},
		{"zat belum dirinci", "zat belum dirinci", "Zat Contoh Tablet", ""},
	} {
		if got := strings.Join(rajal.KataAlergiCocok(tc.alergi, tc.obat), ","); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.ket, got, tc.want)
		}
	}
}

func TestPeringatanAlergiObat(t *testing.T) {
	resep := []rajal.Resep{{Kfa: "92000284", Nama: "Amoxicillin Trihydrate 250 mg Tablet"}, {Kfa: "92001267", Nama: "Paracetamol 500 mg Tablet"}}
	if w := rajal.PeringatanAlergiObat(resep, ""); len(w) != 0 {
		t.Errorf("tanpa alergi: %v", w)
	}
	if w := rajal.PeringatanAlergiObat(nil, "amoxicillin"); len(w) != 0 {
		t.Errorf("tanpa resep: %v", w)
	}
	w := rajal.PeringatanAlergiObat(resep, "ibuprofen")
	if len(w) != 1 || w[0].Pesan != "Pasien punya catatan alergi obat: ibuprofen. Periksa kembali." || w[0].Bagian != "resep" {
		t.Errorf("umum: %+v", w)
	}
	w = rajal.PeringatanAlergiObat(resep, "Amoxicillin")
	if len(w) != 2 || !strings.HasPrefix(w[1].Kode, "alergi-cocok-") || !strings.Contains(w[1].Pesan, "Amoxicillin Trihydrate") {
		t.Fatalf("cocok: %+v", w)
	}
	for _, p := range w { // yang tersimpan sebagai peringatan diabaikan hanya kode: tanpa teks alergi
		if strings.Contains(strings.ToLower(p.Kode), "amoxicillin") {
			t.Errorf("kode memuat teks alergi: %q", p.Kode)
		}
	}
}

// Peringatan alergi tidak memblokir selesai, dan audit tidak memuat teks alergi.
func TestAlergiTidakMemblokirDanTidakBocorKeAudit(t *testing.T) {
	lk, s := stores(t)
	k, err := lk.DaftarKunjungan(lk.UnitByID("pkm-mantangai"), "P-0008", "UMUM", "dr. Contoh A", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	dok := audit.Pelaku{Peran: "dokter", UserID: "u-1", Username: "u-1", FacilityID: "pkm-mantangai"}
	if err := lk.UbahStatus(k.ID, "DIPERIKSA", dok); err != nil {
		t.Fatal(err)
	}
	const rahasia = "Amoxicillin"
	if err := s.Simpan(k.ID, "anamnesis", map[string]string{"alergi_jenis": "Obat", "alergi_ket": rahasia}, nil, dok); err != nil {
		t.Fatal(err)
	}
	if err := s.TambahResep(k.ID, "92000284", dok); err != nil {
		t.Fatalf("simpan resep tidak boleh terblokir: %v", err)
	}
	if got := s.AlergiObatPasien(k.ID, s.Get(k.ID)); got != rahasia {
		t.Fatalf("AlergiObatPasien = %q", got)
	}
	w := rajal.PeringatanAlergiObat(s.Get(k.ID).Resep, s.AlergiObatPasien(k.ID, s.Get(k.ID)))
	var kode []string
	for _, p := range w {
		kode = append(kode, p.Kode)
	}
	if err := s.UbahResep(k.ID, 0, "3 x 1", "sesudah makan", 10, dok); err != nil {
		t.Fatal(err)
	}
	if err := s.SelesaiTTD(k.ID, kode, dok, nil); err != nil {
		t.Fatalf("selesai dengan peringatan alergi: %v", err)
	}
	for _, a := range lk.Jejak("pkm-mantangai", 500) {
		if strings.Contains(strings.ToLower(a.Aksi+a.Target+a.Username+a.UserID), "amoxicillin") {
			t.Errorf("audit memuat teks alergi: %+v", a)
		}
	}
	if d := s.Get(k.ID).Diabaikan; len(d) != 2 || strings.Contains(strings.ToLower(strings.Join(d, "|")), "amoxicillin") {
		t.Errorf("Diabaikan = %v", d)
	}
}

// Riwayat pasien: alergi obat dari kunjungan sebelumnya dipakai bila pemeriksaan ini belum mencatat.
func TestAlergiObatDariRiwayat(t *testing.T) {
	lk, s := stores(t)
	u := lk.UnitByID("pkm-mantangai")
	dok := audit.Pelaku{Peran: "dokter", UserID: "u-1", Username: "u-1", FacilityID: "pkm-mantangai"}
	k1, err := lk.DaftarKunjungan(u, "P-0008", "UMUM", "dr. Contoh A", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Simpan(k1.ID, "anamnesis", map[string]string{"alergi_jenis": "Obat", "alergi_ket": "sulfa"}, nil, dok); err != nil {
		t.Fatal(err)
	}
	k2, err := lk.DaftarKunjungan(u, "P-0008", "UMUM", "dr. Contoh A", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	if got := s.AlergiObatPasien(k2.ID, s.Get(k2.ID)); got != "sulfa" {
		t.Errorf("dari riwayat = %q, want sulfa", got)
	}
	if err := s.Simpan(k2.ID, "anamnesis", map[string]string{"alergi_jenis": "Obat", "alergi_ket": "kodein"}, nil, dok); err != nil {
		t.Fatal(err)
	}
	if got := s.AlergiObatPasien(k2.ID, s.Get(k2.ID)); got != "kodein" {
		t.Errorf("pemeriksaan ini harus diutamakan: %q", got)
	}
}

// Tebus luar: tanda tersimpan, audit tanpa KFA, tidak masuk usulan tagihan obat; selesai tidak terblokir.
func TestTebusLuarStoreDanTagihan(t *testing.T) {
	lk, err := loket.NewStore(rmekapuas.Assets)
	if err != nil {
		t.Fatal(err)
	}
	s := rajal.NewStore(lk, katalog(t))
	k, err := lk.DaftarKunjungan(lk.UnitByID("pkm-mantangai"), "P-0008", "UMUM", "dr. Contoh A", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	dok := audit.Pelaku{Peran: "dokter", UserID: "u-1", Username: "u-1", FacilityID: "pkm-mantangai"}
	if err := lk.UbahStatus(k.ID, "DIPERIKSA", dok); err != nil {
		t.Fatal(err)
	}
	const kfa = "92001267"
	if err := s.TambahResep(k.ID, kfa, dok); err != nil {
		t.Fatal(err)
	}
	if err := s.UbahResep(k.ID, 0, "3 x 1", "bila demam", 10, dok); err != nil {
		t.Fatal(err)
	}
	if err := s.TebusLuarJaga(k.ID, 5, true, dok, nil); err == nil {
		t.Error("indeks di luar jumlah harus galat")
	}
	if err := s.TebusLuarJaga(k.ID, 0, true, dok, nil); err != nil {
		t.Fatal(err)
	}
	if !s.Get(k.ID).Resep[0].TebusLuar {
		t.Fatal("tanda tebus luar tidak tersimpan")
	}
	if len(rajal.ResepBelumLengkap(s.Get(k.ID))) != 0 {
		t.Error("tebus luar tidak boleh membuat resep dianggap belum lengkap")
	}
	if err := s.SelesaiTTD(k.ID, nil, dok, nil); err != nil {
		t.Fatalf("selesai dengan resep tebus luar: %v", err)
	}
	us, _ := s.UsulanTagihan(k.ID)
	for _, u := range us {
		if u.Asal == "Resep" {
			t.Errorf("usulan obat untuk resep tebus luar: %+v", u)
		}
	}
	var ada bool
	for _, a := range lk.Jejak("pkm-mantangai", 500) {
		if a.Aksi == "UPDATE resep tebus luar" && a.Target == k.ID {
			ada = true
		}
		if strings.Contains(a.Aksi+a.Target, kfa) {
			t.Errorf("audit memuat KFA: %+v", a)
		}
	}
	if !ada {
		t.Error("audit tebus luar tidak tercatat")
	}
	if err := s.TebusLuarJaga(k.ID, 0, false, dok, nil); err == nil {
		t.Error("setelah selesai harus terkunci")
	}
}

// Satu baris tebus luar tidak menghapus tagihan obat baris lain.
func TestTagihanHanyaObatDariStok(t *testing.T) {
	r := []rajal.Resep{{Kfa: "a", Nama: "A", TebusLuar: true}, {Kfa: "b", Nama: "B"}}
	got := rajal.ResepDitagih(r)
	if len(got) != 1 || got[0].Kfa != "b" {
		t.Errorf("ResepDitagih = %+v", got)
	}
	if len(rajal.ResepDitagih([]rajal.Resep{{Kfa: "a", TebusLuar: true}})) != 0 {
		t.Error("semua tebus luar: tidak ada yang ditagih")
	}
}

// Penjagaan HIV berlaku pula bagi tanda tebus luar.
func TestTebusLuarJagaHIV(t *testing.T) {
	_, s := stores(t)
	const vid = "V-0001"
	dok := pelakuUji("dokter", "u-1")
	if err := s.TambahDx(vid, "B20.0", "", dok); err != nil {
		t.Fatal(err)
	}
	if err := s.TambahResep(vid, "92001267", dok); err != nil {
		t.Fatal(err)
	}
	tolak := rajal.IzinHIV(func(rajal.Encounter) bool { return false })
	for _, idx := range []int{0, 99} {
		if err := s.TebusLuarJaga(vid, idx, true, pelakuUji("perawat", "u-p"), tolak); err == nil || err.Error() != rajal.ErrHIVTertutup.Error() {
			t.Errorf("idx %d: %v, want ErrHIVTertutup", idx, err)
		}
	}
	if s.Get(vid).Resep[0].TebusLuar {
		t.Error("data berubah walau ditolak")
	}
}
