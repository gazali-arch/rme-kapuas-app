package rajal

import (
	"fmt"
	"io/fs"
	"strconv"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Kunjungan rumah khusus oleh nakes Pustu bersama kader (Pedoman Kerja Pustu 2024, Bab C.7 hlm. 374–380). Kunjungan
// dicatat sebagai kunjungan layanan "Kunjungan rumah" di titik layanan desa dan memakai layar Kunjungan Sehat. Pilihan
// alasan, kelompok sasaran, kegiatan, hasil, dan tindak lanjut berasal dari pedoman (data/klinis/kunjungan-rumah.csv).

// PilihanKR adalah satu pilihan isian kunjungan rumah.
type PilihanKR struct {
	Kode, Teks, Sumber string
	Halaman            int
}

// KatalogKR berisi pilihan isian kunjungan rumah per jenis.
type KatalogKR struct {
	Alasan, Kelompok, Kegiatan, Hasil, Tindak []PilihanKR
}

// Kode hasil dan tindak lanjut kunjungan rumah yang dipakai logika.
const (
	KRHasilTandaBahaya = "TANDA_BAHAYA"
	KRTindakRujuk      = "RUJUK"
	KRKegiatanEdukasi  = "EDUKASI"
)

func loadKR(fsys fs.FS) (KatalogKR, error) {
	rows, err := readCSV(fsys, "data/klinis/kunjungan-rumah.csv")
	if err != nil {
		return KatalogKR{}, err
	}
	var k KatalogKR
	ada := map[string]bool{}
	for _, r := range rows {
		hal, errHal := strconv.Atoi(r["halaman"])
		p := PilihanKR{Kode: r["kode"], Teks: r["teks"], Sumber: r["sumber"], Halaman: hal}
		kunci := r["jenis"] + "/" + p.Kode
		if errHal != nil || p.Kode == "" || p.Teks == "" || ada[kunci] {
			return KatalogKR{}, fmt.Errorf("kunjungan-rumah.csv: baris %q tidak valid", kunci)
		}
		ada[kunci] = true
		switch r["jenis"] {
		case "alasan":
			k.Alasan = append(k.Alasan, p)
		case "kelompok":
			k.Kelompok = append(k.Kelompok, p)
		case "kegiatan":
			k.Kegiatan = append(k.Kegiatan, p)
		case "hasil":
			k.Hasil = append(k.Hasil, p)
		case "tindak":
			k.Tindak = append(k.Tindak, p)
		default:
			return KatalogKR{}, fmt.Errorf("kunjungan-rumah.csv: jenis %q tidak dikenal", r["jenis"])
		}
	}
	if len(k.Alasan) == 0 || len(k.Kelompok) == 0 || len(k.Kegiatan) == 0 || len(k.Hasil) == 0 || len(k.Tindak) == 0 {
		return KatalogKR{}, fmt.Errorf("kunjungan-rumah.csv: setiap jenis harus punya pilihan")
	}
	return k, nil
}

// Teks mengembalikan teks pilihan menurut kode; kode itu sendiri bila tidak ditemukan.
func teksKR(daftar []PilihanKR, kode string) string {
	for _, p := range daftar {
		if p.Kode == kode {
			return p.Teks
		}
	}
	return kode
}

// TeksAlasan, TeksHasil, dan TeksTindak menerjemahkan kode isian kunjungan rumah untuk tampilan dan rekap.
func (k KatalogKR) TeksAlasan(kode string) string { return teksKR(k.Alasan, kode) }
func (k KatalogKR) TeksHasil(kode string) string  { return teksKR(k.Hasil, kode) }
func (k KatalogKR) TeksTindak(kode string) string { return teksKR(k.Tindak, kode) }

// Punya menyatakan kode ada pada daftar pilihan.
func (k KatalogKR) Punya(daftar []PilihanKR, kode string) bool {
	for _, p := range daftar {
		if p.Kode == kode {
			return true
		}
	}
	return false
}

// LayananKunjunganRumah menyatakan kunjungan memakai layanan kunjungan rumah di Pustu.
func LayananKunjunganRumah(k loket.Kunjungan) bool { return k.Layanan == loket.LayananKunjunganRumah }

// SubLayananKR adalah nilai sub-layanan Kunjungan Sehat untuk kunjungan rumah oleh nakes Puskesmas (gedung).
const SubLayananKR = "kunjungan_rumah"

// KRAktif menyatakan bagian kunjungan rumah dipakai: layanan Kunjungan rumah di Pustu, atau sub-layanan "Kunjungan
// rumah" yang dicentang pada Kunjungan Sehat.
func KRAktif(k loket.Kunjungan, e Encounter) bool {
	return LayananKunjunganRumah(k) || contains(e.Multi["layanan"], SubLayananKR)
}

// SyaratSelesaiKR mengembalikan alasan kunjungan rumah belum boleh diselesaikan.
func (c *Catalog) SyaratSelesaiKR(e Encounter) []string {
	var out []string
	k := c.KR
	if !k.Punya(k.Alasan, e.Fields["kr_alasan"]) {
		out = append(out, "Pilih alasan kunjungan rumah.")
	}
	if len(e.Multi["kr_kelompok"]) == 0 {
		out = append(out, "Pilih minimal satu kelompok sasaran yang dikunjungi.")
	}
	if len(e.Multi["kr_kegiatan"]) == 0 {
		out = append(out, "Pilih minimal satu kegiatan yang dilakukan.")
	}
	if !k.Punya(k.Hasil, e.Fields["kr_hasil"]) {
		out = append(out, "Pilih hasil kunjungan rumah.")
	}
	if !k.Punya(k.Tindak, e.Fields["kr_tindak"]) {
		out = append(out, "Pilih tindak lanjut.")
	}
	return out
}
