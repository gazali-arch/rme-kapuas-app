package rajal

import (
	"strings"
)

// Isian rujukan terstruktur pada bagian "Prognosis, tindak lanjut, dan cara keluar", melengkapi "Tujuan rujukan" (teks bebas
// yang dipakai Surat Rujukan). Mengikuti Playbook SATUSEHAT Rujukan Pasien (ServiceRequest dan CarePlan): jenis permintaan
// rujukan, prioritas, kelompok layanan yang dituju, transportasi, dan alasan rujukan. Pilihan dimuat dari
// data/klinis/rujukan-kode-satusehat.csv sehingga tiap pilihan punya kode SATUSEHAT. Rencana rawat (CarePlan.category)
// tidak diisi petugas: diturunkan dari jenis rujukan. Aplikasi hanya mencatat; keputusan merujuk ada pada dokter.

// Kode isian rujukan terstruktur.
const (
	FRujukJenis     = "rujuk_jenis"
	FRujukPrioritas = "rujuk_prioritas"
	FRujukKelompok  = "rujuk_kelompok"
	FRujukTransport = "rujuk_transport"
	FRujukAlasan    = "rujuk_alasan"
)

// maksAlasanRujuk adalah panjang maksimum alasan rujukan (karakter).
const maksAlasanRujuk = 300

// KodeIsianRujukan mengembalikan seluruh isian rujukan terstruktur (daftar putih penyimpanan bagian akhir).
func KodeIsianRujukan() []string {
	return []string{FRujukJenis, FRujukPrioritas, FRujukKelompok, FRujukTransport, FRujukAlasan}
}

// kelompokIsianRujukan memetakan isian ke kelompok kode pada lampiran rujukan.
var kelompokIsianRujukan = map[string]string{FRujukJenis: "jenis_permintaan_rujukan", FRujukPrioritas: "prioritas_rujukan",
	FRujukKelompok: "kelompok_layanan", FRujukTransport: "transportasi_rujukan"}

// labelRujukan adalah teks pilihan yang tampil dan disimpan untuk satu kode lampiran.
func labelRujukan(x KodeRujukan) string {
	if x.Kelompok == "kelompok_layanan" {
		return strings.TrimPrefix(x.Padanan, "Kelompok Layanan ")
	}
	return x.Keterangan
}

// OpsiRujukan mengembalikan pilihan satu isian rujukan menurut urutan lampiran. Kode TK000562 ("Kelompok Layanan" tanpa
// rincian) adalah judul daftar, bukan pilihan.
func (c *Catalog) OpsiRujukan(isian string) []string {
	var out []string
	for _, x := range c.KodeRujukanKelompok(kelompokIsianRujukan[isian]) {
		if x.Kode == "TK000562" {
			continue
		}
		out = append(out, labelRujukan(x))
	}
	return out
}

// KodeRujukanDariPilihan mengembalikan kode SATUSEHAT untuk satu pilihan isian rujukan.
func (c *Catalog) KodeRujukanDariPilihan(isian, pilihan string) (KodeRujukan, bool) {
	for _, x := range c.KodeRujukanKelompok(kelompokIsianRujukan[isian]) {
		if x.Kode != "TK000562" && labelRujukan(x) == pilihan {
			return x, true
		}
	}
	return KodeRujukan{}, false
}

// RencanaRujukan mengembalikan kategori rencana rawat (CarePlan.category) untuk jenis rujukan. "Rujukan Non Medis" tidak
// punya rencana rawat: ok=false.
func (c *Catalog) RencanaRujukan(jenis string) (KodeRujukan, bool) {
	for _, x := range c.KodeRujukanKelompok("kategori_rencana_rujukan") {
		if contains(x.KunciApp, FRujukJenis+"="+jenis) {
			return x, true
		}
	}
	return KodeRujukan{}, false
}

// ValidasiRujukan memeriksa penulisan isian rujukan terstruktur yang terisi (galat per isian).
func (c *Catalog) ValidasiRujukan(f map[string]string) map[string]string {
	out := map[string]string{}
	label := map[string]string{FRujukJenis: "Jenis rujukan", FRujukPrioritas: "Prioritas rujukan", FRujukKelompok: "Kelompok layanan rujukan",
		FRujukTransport: "Transportasi rujukan"}
	for _, k := range []string{FRujukJenis, FRujukPrioritas, FRujukKelompok, FRujukTransport} {
		if v := strings.TrimSpace(f[k]); v != "" && !contains(c.OpsiRujukan(k), v) {
			out[k] = label[k] + ": pilih salah satu dari daftar."
		}
	}
	if len([]rune(strings.TrimSpace(f[FRujukAlasan]))) > maksAlasanRujuk {
		out[FRujukAlasan] = "Alasan rujukan: paling banyak 300 karakter."
	}
	return out
}

// merujuk menyatakan rencana tindak lanjut atau cara keluar adalah rujukan.
func merujuk(f map[string]string) bool {
	return strings.HasPrefix(f["rtl"], "Rujuk") || f["cara_keluar"] == "Rujuk"
}

// PeringatanRujukan memberi peringatan lunak untuk rujukan: kelengkapan untuk SATUSEHAT dan kecocokan jenis rujukan dengan
// rencana tindak lanjut. Hanya berlaku bila pemeriksaan merujuk.
func (c *Catalog) PeringatanRujukan(e Encounter) []Peringatan {
	f := e.Fields
	if !merujuk(f) {
		return nil
	}
	var w []Peringatan
	add := func(k, pesan string) { w = append(w, Peringatan{k, pesan, "akhir"}) }
	galat := c.ValidasiRujukan(f)
	for _, k := range []string{FRujukJenis, FRujukPrioritas, FRujukKelompok, FRujukTransport, FRujukAlasan} {
		if m := galat[k]; m != "" {
			add("rujuk-"+k, m)
		}
	}
	if strings.TrimSpace(f[FRujukJenis]) == "" {
		add("rujuk-jenis", "Rujukan: jenis rujukan belum dipilih (diperlukan untuk SATUSEHAT Rujukan).")
	}
	if strings.TrimSpace(f[FRujukAlasan]) == "" {
		add("rujuk-alasan", "Rujukan: alasan rujukan belum diisi (diperlukan untuk rencana rujukan SATUSEHAT).")
	}
	if f["rtl"] == "Rujuk ke rawat inap" && f[FRujukJenis] != "" && f[FRujukJenis] != "Rujukan Rawat Inap" {
		add("rujuk-jenis-rtl", "Rujukan: rencana tindak lanjut \"Rujuk ke rawat inap\", tetapi jenis rujukan \""+f[FRujukJenis]+"\".")
	}
	return w
}
