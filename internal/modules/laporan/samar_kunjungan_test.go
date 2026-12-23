package laporan

import (
	"context"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/pws"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
)

func rekapUjiKR() pws.RekapMinggu {
	return pws.RekapMinggu{Dikunjungi: 2, Baris: []pws.BarisMinggu{
		{Nama: "Sarifah Aminah", NoRM: "RM-01", Alasan: "Pemantauan minum obat (TB, HIV)", AlasanKode: pws.KRAlasanPantauObat, Sensitif: true},
		{Nama: "Budi Santoso", NoRM: "RM-02", Alasan: "Pendampingan rujukan", AlasanKode: "PENDAMPINGAN"},
	}}
}

func rekapPeran(t *testing.T, peran string) pws.RekapMinggu {
	t.Helper()
	h, lk, _ := siapkanHandler(t)
	r := httptest.NewRequest("GET", "/", nil)
	if peran != "" {
		r = r.WithContext(auth.WithSession(context.Background(), auth.Session{Aktif: auth.Penugasan{Peran: peran}}))
	}
	return h.rekapUntukPeran(r, rekapUjiKR(), lk.UnitByID("pkm-mantangai"))
}

func TestRekapKunjunganRumahMenurutPeran(t *testing.T) {
	// Dokter (izin periksa): tidak berubah.
	d := rekapPeran(t, "dokter")
	if d.Baris[0].Nama != "Sarifah Aminah" || d.Baris[0].NoRM != "RM-01" || d.Baris[1].Nama != "Budi Santoso" {
		t.Errorf("dokter harus lengkap: %+v", d.Baris)
	}
	// Kapus: sensitif tersamar awal, biasa lengkap.
	k := rekapPeran(t, "kapus")
	if k.Baris[0].Nama != "Sar***********" || k.Baris[0].NoRM != pws.TeksNoRMDisembunyikan || k.Baris[0].Alasan != pws.TeksAlasanGenerik || k.Baris[1].Nama != "Budi Santoso" {
		t.Errorf("kapus: %+v", k.Baris)
	}
	// Admin, Dinkes, PJ klaster, dan tanpa sesi: tanpa izin identitas, baris biasa berinisial. Asersi tanpa cabang
	// bersyarat; bila matriks izin berubah, tes ini sengaja gagal.
	for _, peran := range []string{"admin_puskesmas", "dinkes_bidang", "pj_klaster", ""} {
		r := rekapPeran(t, peran)
		for _, b := range r.Baris {
			if b.NoRM != pws.TeksNoRMDisembunyikan || strings.Contains(b.Nama, "Aminah") || strings.Contains(b.Alasan, "TB") {
				t.Errorf("%q membocorkan data: %+v", peran, b)
			}
		}
		if r.Baris[0].Nama != "Sar***********" {
			t.Errorf("%q baris sensitif = %q", peran, r.Baris[0].Nama)
		}
		if r.Baris[1].Nama != "B*** S***" {
			t.Errorf("%q baris biasa = %q, want inisial", peran, r.Baris[1].Nama)
		}
	}
}

// pasienRiwayat membuat pasien di unit dan satu kunjungan di poli itu dengan diagnosis tertentu (boleh kosong).
func pasienRiwayat(t *testing.T, lk *loket.Store, rj *rajal.Store, unitID, nik, nama, poli, nakes, dx string) string {
	t.Helper()
	u := lk.UnitByID(unitID)
	p, err := lk.TambahPasien(loket.Pasien{NIK: nik, Nama: nama, Alamat: "Jl. Uji", Desa: h0Desa(lk, lk.UnitByID("pkm-mantangai")), JK: "P", TglLahir: time.Date(1980, 1, 2, 0, 0, 0, 0, time.UTC)}, audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	tambahKunjunganDx(t, lk, rj, u, p.ID, poli, nakes, dx)
	return p.ID
}

func tambahKunjunganDx(t *testing.T, lk *loket.Store, rj *rajal.Store, u loket.Unit, pid, poli, nakes, dx string) {
	t.Helper()
	k, err := lk.DaftarKunjungan(u, pid, poli, nakes, "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	if dx != "" {
		if err := rj.TambahDx(k.ID, dx, "", audit.Sebagai("dokter")); err != nil {
			t.Fatal(err)
		}
	}
}

func rekapDari(pids ...string) pws.RekapMinggu {
	var r pws.RekapMinggu
	for _, id := range pids {
		r.Baris = append(r.Baris, pws.BarisMinggu{PasienID: id, Nama: "Nama " + id, Alasan: "Pendampingan rujukan"})
	}
	return r
}

// TestTandaiRiwayatSensitif: pasien sensitif lewat kunjungan lain (HIV, TB, poli sensitif) tertandai; pasien biasa
// dan tidak; pasien yang riwayat sensitifnya hanya di Puskesmas lain juga tertandai (penyamaran lintas Puskesmas).
func TestTandaiRiwayatSensitif(t *testing.T) {
	h, lk, rj := siapkanHandler(t)
	const unit = "pkm-mantangai"
	hiv := pasienRiwayat(t, lk, rj, unit, "3103000000000001", "Pasien Hiv", "UMUM", "dr. Contoh A", "B20.0")
	tb := pasienRiwayat(t, lk, rj, unit, "3103000000000002", "Pasien Tb", "UMUM", "dr. Contoh A", "A15.0")
	poliTB := pasienRiwayat(t, lk, rj, unit, "3103000000000003", "Pasien Poli", "TB", "Ns. Contoh H", "")
	biasa := pasienRiwayat(t, lk, rj, unit, "3103000000000004", "Pasien Biasa", "UMUM", "dr. Contoh A", "J06.9")
	var lain loket.Unit
	for _, u := range lk.Units {
		if u.ID != unit {
			lain = u
			break
		}
	}
	if lain.ID == "" {
		t.Fatal("butuh unit kedua")
	}
	dilain := pasienRiwayat(t, lk, rj, unit, "3103000000000005", "Pasien Lain", "UMUM", "dr. Contoh A", "J06.9")
	tambahKunjunganDx(t, lk, rj, lain, dilain, "UMUM", "dr. Contoh A", "B20.0")

	// Kunjungan rumah-nya sendiri biasa; sensitivitas hanya dari riwayat.
	rekap := rekapDari(hiv, tb, poliTB, biasa, dilain, hiv)
	asli := append([]pws.BarisMinggu(nil), rekap.Baris...)
	out := h.tandaiRiwayatSensitif(rekap)
	want := []bool{true, true, true, false, true, true}
	for i, b := range out.Baris {
		if b.Sensitif != want[i] {
			t.Errorf("baris %d (%s): Sensitif = %v, want %v", i, b.Nama, b.Sensitif, want[i])
		}
	}
	for i := range asli {
		if rekap.Baris[i].Sensitif {
			t.Error("rekap masukan tidak boleh diubah")
		}
	}
	// Pasien tanpa PasienID tidak ditandai.
	if x := h.tandaiRiwayatSensitif(pws.RekapMinggu{Baris: []pws.BarisMinggu{{Nama: "X"}}}); x.Baris[0].Sensitif {
		t.Error("baris tanpa PasienID tidak boleh sensitif")
	}
}

// TestTandaiRiwayatBatalTidakMenandai: kunjungan sensitif yang dibatalkan tidak menandai; diagnosis pada draf
// (kunjungan belum selesai) ikut menandai (konservatif).
func TestTandaiRiwayatBatalTidakMenandai(t *testing.T) {
	h, lk, rj := siapkanHandler(t)
	u := lk.UnitByID("pkm-mantangai")
	batal := pasienRiwayat(t, lk, rj, u.ID, "3103000000000021", "Pasien Batal", "TB", "Ns. Contoh H", "")
	for _, b := range lk.KunjunganPeriode(u, time.Time{}, lk.Now().Add(time.Hour)) {
		if b.K.PasienID == batal {
			if err := lk.UbahStatus(b.K.ID, "BATAL", audit.Sebagai("loket_kasir")); err != nil {
				t.Fatal(err)
			}
		}
	}
	draf := pasienRiwayat(t, lk, rj, u.ID, "3103000000000022", "Pasien Draf", "UMUM", "dr. Contoh A", "B20.0")
	if e := rj.Get(lk.RiwayatPasien(draf)[0].K.ID); e.Selesai {
		t.Fatal("kunjungan uji seharusnya masih draf")
	}
	out := h.tandaiRiwayatSensitif(rekapDari(batal, draf))
	if out.Baris[0].Sensitif {
		t.Error("kunjungan batal tidak boleh menandai")
	}
	if !out.Baris[1].Sensitif {
		t.Error("diagnosis draf HIV harus menandai (konservatif)")
	}
}

// TestRekapUntukPeranRiwayat: end-to-end lewat rekapUntukPeran; HIV lewat riwayat tersamar, pasien biasa tidak.
func TestRekapUntukPeranRiwayat(t *testing.T) {
	h, lk, rj := siapkanHandler(t)
	u := lk.UnitByID("pkm-mantangai")
	hiv := pasienRiwayat(t, lk, rj, u.ID, "3103000000000011", "Sarifah Aminah", "UMUM", "dr. Contoh A", "B20.0")
	biasa := pasienRiwayat(t, lk, rj, u.ID, "3103000000000012", "Budi Santoso", "UMUM", "dr. Contoh A", "J06.9")
	rekap := pws.RekapMinggu{Baris: []pws.BarisMinggu{
		{PasienID: hiv, VID: "V-1", Nama: "Sarifah Aminah", NoRM: "RM-1", Alasan: "Pendampingan rujukan"},
		{PasienID: biasa, VID: "V-2", Nama: "Budi Santoso", NoRM: "RM-2", Alasan: "Pendampingan rujukan"},
	}}
	r := httptest.NewRequest("GET", "/", nil).WithContext(auth.WithSession(context.Background(), auth.Session{Aktif: auth.Penugasan{Peran: "kapus"}}))
	out := h.rekapUntukPeran(r, rekap, u)
	if out.Baris[0].Nama != "Sar***********" || out.Baris[0].PasienID != "" || out.Baris[0].VID != "" {
		t.Errorf("HIV lewat riwayat harus tersamar: %+v", out.Baris[0])
	}
	if out.Baris[1].Nama != "Budi Santoso" {
		t.Errorf("pasien biasa tidak boleh tersamar bagi Kapus: %+v", out.Baris[1])
	}
	// Peran klinis menerima rekap apa adanya.
	r = httptest.NewRequest("GET", "/", nil).WithContext(auth.WithSession(context.Background(), auth.Session{Aktif: auth.Penugasan{Peran: "dokter"}}))
	if d := h.rekapUntukPeran(r, rekap, u); d.Baris[0].Nama != "Sarifah Aminah" || d.Baris[0].PasienID != hiv {
		t.Errorf("dokter harus lengkap: %+v", d.Baris[0])
	}
}

// TestAlasanKatalogTidakMenyebutPenyakit: hanya PANTAU_OBAT yang menyebut penyakit dan diganti teks generik; teks
// alasan lain aman ditampilkan pada baris sensitif.
func TestAlasanKatalogTidakMenyebutPenyakit(t *testing.T) {
	h, _, _ := siapkanHandler(t)
	for _, a := range h.rj.Cat.KR.Alasan {
		if a.Kode == pws.KRAlasanPantauObat {
			continue
		}
		low := strings.ToLower(a.Teks)
		for _, kata := range []string{"tb", "tbc", "hiv", "jiwa", "tuberkulosis", "obat"} {
			if strings.Contains(" "+low+" ", " "+kata+" ") || strings.Contains(low, "hiv") || strings.Contains(low, "jiwa") {
				t.Errorf("alasan %s menyebut %q: %q", a.Kode, kata, a.Teks)
			}
		}
	}
	r := pws.SamarkanRekap(pws.RekapMinggu{Baris: []pws.BarisMinggu{{Sensitif: true, AlasanKode: pws.KRAlasanPantauObat, Alasan: h.rj.Cat.KR.TeksAlasan(pws.KRAlasanPantauObat)}}}, true)
	if r.Baris[0].Alasan != pws.TeksAlasanGenerik {
		t.Errorf("alasan = %q", r.Baris[0].Alasan)
	}
}
