package pws_test

import (
	"strings"
	"testing"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/pws"
)

func rekapUji() pws.RekapMinggu {
	return pws.RekapMinggu{Dikunjungi: 3, Baris: []pws.BarisMinggu{
		{VID: "V-1", PasienID: "P-1", Nama: "Sarifah Aminah", NoRM: "RM-01", Alasan: "Pemantauan minum obat (hipertensi, diabetes, TB, gangguan jiwa, HIV) pada yang tidak patuh", AlasanKode: pws.KRAlasanPantauObat, Sensitif: true},
		{Nama: "Budi Santoso", NoRM: "RM-02", Alasan: "Pendampingan rujukan", AlasanKode: "PENDAMPINGAN"},
		{Nama: "Al", NoRM: "RM-03", Alasan: "Pemantauan minum obat (TB)", AlasanKode: pws.KRAlasanPantauObat, Sensitif: true},
		{Nama: "Rina Sari", NoRM: "RM-04", Alasan: "Tindak lanjut kader", AlasanKode: "TINDAK_KADER", Sensitif: true},
	}}
}

func TestSamarkanRekapKapus(t *testing.T) {
	asli := rekapUji()
	r := pws.SamarkanRekap(asli, true)
	if r.Dikunjungi != 3 || len(r.Baris) != 4 {
		t.Fatalf("ringkasan/jumlah baris berubah: %+v", r)
	}
	if r.Baris[0].Nama != "Sar***********" || r.Baris[0].Alasan != pws.TeksAlasanGenerik {
		t.Errorf("baris sensitif = %+v", r.Baris[0])
	}
	if r.Baris[1].Nama != "Budi Santoso" || r.Baris[1].Alasan != "Pendampingan rujukan" {
		t.Errorf("baris biasa Kapus harus lengkap: %+v", r.Baris[1])
	}
	if r.Baris[2].Nama != "A*" {
		t.Errorf("nama pendek harus tetap tertutup: %q", r.Baris[2].Nama)
	}
	if r.Baris[3].Nama != "Rin******" || r.Baris[3].Alasan != "Tindak lanjut kader" {
		t.Errorf("baris sensitif non-obat: %+v", r.Baris[3])
	}
	for i, b := range r.Baris {
		if b.NoRM != pws.TeksNoRMDisembunyikan || b.AlasanKode != "" || b.VID != "" || b.PasienID != "" {
			t.Errorf("baris %d: NoRM/kode tidak disembunyikan: %+v", i, b)
		}
	}
	if asli.Baris[0].Nama != "Sarifah Aminah" || asli.Baris[0].NoRM != "RM-01" || asli.Baris[0].PasienID != "P-1" || asli.Baris[0].VID != "V-1" {
		t.Error("rekap asli tidak boleh berubah")
	}
}

func TestSamarkanRekapTanpaIdentitas(t *testing.T) {
	r := pws.SamarkanRekap(rekapUji(), false)
	if r.Baris[1].Nama != "B*** S***" {
		t.Errorf("baris biasa tanpa identitas = %q, want penyamaran lama", r.Baris[1].Nama)
	}
	if r.Baris[0].Nama != "Sar***********" {
		t.Errorf("baris sensitif = %q", r.Baris[0].Nama)
	}
	for _, b := range r.Baris {
		if strings.Contains(b.Alasan, "HIV") || strings.Contains(b.Alasan, "jiwa") {
			t.Errorf("alasan menyebut penyakit: %q", b.Alasan)
		}
	}
}
