package ranap_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

func TestKodeKelahiranDariData(t *testing.T) {
	m := master(t)
	want := map[string][2]string{
		"task_akta_lahir":      {"http://snomed.info/sct", "444561001"},
		"jam_lahir":            {"http://loinc.org", "57715-5"},
		"anak_ke":              {"http://snomed.info/sct", "365475008"},
		"lokasi_lahir":         {"http://loinc.org", "72150-6"},
		"penolong":             {"http://terminology.kemkes.go.id/CodeSystem/clinical-term", "OC000013"},
		"pelapor":              {"http://terminology.kemkes.go.id", "pelapor-kelahiran"},
		"task_nomor_transaksi": {"http://sys-ids.kemkes.go.id/task/transaction-number", "TRX-"},
	}
	for v, w := range want {
		k, ok := m.Kelahiran[v]
		if !ok || k.Sistem != w[0] || k.Kode != w[1] {
			t.Errorf("%s = %+v, want %v", v, k, w)
		}
	}
	if m.AwalanTRX() != "TRX-" {
		t.Errorf("awalan TRX = %q", m.AwalanTRX())
	}
}

func TestNamaBayiDraf(t *testing.T) {
	for n, want := range map[string]bool{
		"By. Ny. Sari": true, "by. ny. sari": true, "BY. NY. SARI": true, "  By.  Ny. Sari": true, "Bayi Nyonya Sari": true,
		"bayi nyonya sari": true, "": true, "   ": true, "Aisyah Putri": false, "Bayu Nyoman": false,
		"By Nyoman": false, "By. Nyoman Sari": false, "Bayi Nyoman": false, "Bayi Ny Sari": true, "By. Ny Sari": true, "BY.NY.": true,
		"Bayi Nyonya": true, "by.ny.sari": true, "By": false, "Bayi": false,
	} {
		if got := ranap.NamaBayiDraf(n); got != want {
			t.Errorf("NamaBayiDraf(%q) = %v, want %v", n, got, want)
		}
	}
}

func bayiLengkap() ranap.Bayi {
	return ranap.Bayi{
		Urut: 1, Lahir: time.Date(2026, 3, 10, 8, 20, 0, 0, time.UTC), JK: "L", Keadaan: "HIDUP", AnakKe: 1, BB: 3200, PB: 49,
		Isian: map[string]string{
			"nama_bayi": "Aisyah Putri", "nama_ayah": "Ardianto", "nik_ayah": "9271060312000001", "pelapor_nama": "Ardianto",
			"pelapor_nik": "9271060312000001", "saksi1": "A", "nik_saksi1": "9271060312000002", "saksi2": "B", "nik_saksi2": "9271060312000003",
			"tgl_lapor": "2026-03-10T12:00",
		},
	}
}

func TestSiapKirimKelahiran(t *testing.T) {
	m := master(t)
	now := time.Date(2026, 3, 11, 0, 0, 0, 0, time.UTC)
	b := bayiLengkap()
	if k := m.SiapKirimKelahiran(b, "By. Ny. Sari", now); !k.Siap || k.NamaDraf || len(k.Kurang) != 0 {
		t.Fatalf("data lengkap harus siap: %+v", k)
	}
	// Nama draf pada isian maupun pada register (nama_bayi kosong) ditolak, tanpa peka huruf besar.
	b.Isian["nama_bayi"] = "BY. NY. Sari"
	if k := m.SiapKirimKelahiran(b, "Aisyah", now); k.Siap || !k.NamaDraf {
		t.Errorf("nama isian draf harus ditolak: %+v", k)
	}
	b.Isian["nama_bayi"] = ""
	if k := m.SiapKirimKelahiran(b, "bayi nyonya Sari", now); k.Siap || !k.NamaDraf {
		t.Errorf("nama register draf harus ditolak: %+v", k)
	}
	if k := m.SiapKirimKelahiran(b, "Aisyah Putri", now); !k.Siap {
		t.Errorf("nama register sah harus siap: %+v", k)
	}
	// Kekurangan dilaporkan per kolom; peringatan lunak tidak menghalangi.
	k := m.SiapKirimKelahiran(ranap.Bayi{Keadaan: "HIDUP", Isian: map[string]string{"nama_bayi": "Aisyah", "nik_ayah": "123"}}, "", now)
	kol := map[string]string{}
	for _, g := range k.Kurang {
		kol[g.Kolom] = g.Pesan
	}
	for _, c := range []string{"lahir", "bb", "pb", "anak_ke", "nama_ayah", "pelapor_nik", "tgl_lapor", "saksi1"} {
		if kol[c] == "" {
			t.Errorf("kolom %s tidak dilaporkan: %v", c, k.Kurang)
		}
	}
	if !strings.Contains(kol["nik_ayah"], "16 digit") && !strings.Contains(strings.Join(func() []string {
		var s []string
		for _, g := range k.Kurang {
			s = append(s, g.Pesan)
		}
		return s
	}(), "|"), "16 digit") {
		t.Errorf("NIK pendek tidak ditolak: %v", k.Kurang)
	}
	lama := m.SiapKirimKelahiran(bayiLengkap(), "x", now.AddDate(0, 0, 61))
	if !lama.Siap || !strings.Contains(strings.Join(lama.Peringatan, "|"), "60 hari") {
		t.Errorf("lewat 60 hari harus peringatan lunak: %+v", lama)
	}
	mati := bayiLengkap()
	mati.Keadaan = "MATI"
	if m.SiapKirimKelahiran(mati, "x", now).Siap {
		t.Error("bayi tidak hidup tidak boleh siap")
	}
}

func TestSimpanKelahiranValidasiDanTRX(t *testing.T) {
	s, lk, u, r := rawatKebidanan(t)
	ctx, oleh := context.Background(), audit.Sebagai("bidan")
	lahir := lk.Now().Add(-3 * time.Hour).In(loket.WIB)
	in := ranap.IsianBayi{Lahir: lahir.Format(ranap.FormatWaktu), JK: "P", Jenis: "TUNGGAL", AnakKe: "1", Gestasi: "39", BB: "3200", PB: "49", LK: "34", Keadaan: "HIDUP"}
	if err := s.TambahBayi(ctx, r.ID, u.ID, in, "Bd. Uji", oleh); err != nil {
		t.Fatal(err)
	}
	err := s.SimpanBayi(ctx, r.ID, u.ID, 0, map[string][]string{"pelapor_nik": {"12345"}}, oleh)
	if !errors.Is(err, ranap.ErrNIKKelahiran) || !strings.Contains(err.Error(), "NIK pelapor") {
		t.Errorf("NIK pendek = %v", err)
	}
	err = s.SimpanBayi(ctx, r.ID, u.ID, 0, map[string][]string{"nomor_trx": {"ABC-1"}}, oleh)
	if !errors.Is(err, ranap.ErrNomorTRX) {
		t.Errorf("awalan TRX salah = %v", err)
	}
	// Nama register masih "By. Ny. ...": nomor TRX ditolak sampai bayi diberi nama.
	err = s.SimpanBayi(ctx, r.ID, u.ID, 0, map[string][]string{"nomor_trx": {"TRX-20260310-0001"}}, oleh)
	if !errors.Is(err, ranap.ErrNamaBayiDraf) {
		t.Errorf("TRX dengan nama draf = %v", err)
	}
	err = s.SimpanBayi(ctx, r.ID, u.ID, 0, map[string][]string{"nama_bayi": {"By. Ny. Sari"}, "nomor_trx": {"TRX-20260310-0001"}}, oleh)
	if !errors.Is(err, ranap.ErrNamaBayiDraf) {
		t.Errorf("TRX dengan nama isian draf = %v", err)
	}
	err = s.SimpanBayi(ctx, r.ID, u.ID, 0, map[string][]string{"nama_bayi": {"Aisyah Putri"}, "nomor_trx": {"TRX-20260310-0001"}, "pelapor_nik": {"9271060312000001"}}, oleh)
	if err != nil {
		t.Fatalf("data sah ditolak: %v", err)
	}
	x, _ := s.Get(r.ID)
	if b := x.Persalinan.Bayi[0]; b.Isian["nomor_trx"] != "TRX-20260310-0001" || b.Isian["pelapor_nik"] != "9271060312000001" {
		t.Errorf("isian tidak tersimpan: %v", b.Isian)
	}
}

func TestSimpanBayiNIKHanyaYangBerubah(t *testing.T) {
	s, lk, u, r := rawatKebidanan(t)
	ctx, oleh := context.Background(), audit.Sebagai("bidan")
	lahir := lk.Now().Add(-3 * time.Hour).In(loket.WIB)
	in := ranap.IsianBayi{Lahir: lahir.Format(ranap.FormatWaktu), JK: "P", Jenis: "TUNGGAL", AnakKe: "1", Gestasi: "39", BB: "3200", PB: "49", LK: "34", Keadaan: "HIDUP"}
	if err := s.TambahBayi(ctx, r.ID, u.ID, in, "Bd. Uji", oleh); err != nil {
		t.Fatal(err)
	}
	// Nilai lama teks bebas disimpan lewat jalur data yang sudah ada sebelum aturan 16 digit.
	x, _ := s.Get(r.ID)
	if err := s.SimpanBayi(ctx, r.ID, u.ID, 0, map[string][]string{"nama_ayah": {"Ardi"}}, oleh); err != nil {
		t.Fatal(err)
	}
	_ = x
	if err := s.SimpanBayiIsianMentah(ctx, r.ID, u.ID, 0, "nik_ayah", "62 03 01"); err != nil {
		t.Fatal(err)
	}
	err := s.SimpanBayi(ctx, r.ID, u.ID, 0, map[string][]string{"nik_ayah": {"62 03 01"}, "nama_ayah": {"Ardianto"}}, oleh)
	if err != nil {
		t.Fatalf("nilai lama tak berubah ditolak: %v", err)
	}
	err = s.SimpanBayi(ctx, r.ID, u.ID, 0, map[string][]string{"nik_ayah": {"123"}}, oleh)
	if !errors.Is(err, ranap.ErrNIKKelahiran) {
		t.Errorf("NIK baru tak valid = %v", err)
	}
	// Nama diubah kembali ke draf saat TRX sudah terisi.
	if err := s.SimpanBayi(ctx, r.ID, u.ID, 0, map[string][]string{"nama_bayi": {"Aisyah Putri"}, "nomor_trx": {"TRX-20260310-0001"}}, oleh); err != nil {
		t.Fatal(err)
	}
	err = s.SimpanBayi(ctx, r.ID, u.ID, 0, map[string][]string{"nama_bayi": {"Bayi Ny Sari"}}, oleh)
	if !errors.Is(err, ranap.ErrNamaBayiDraf) {
		t.Errorf("nama kembali draf dengan TRX = %v", err)
	}
}
