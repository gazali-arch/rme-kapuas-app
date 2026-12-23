package rajal

import (
	"net/url"
	"strings"
	"unicode/utf8"
)

// Dasar pembukaan rekam medis lintas Puskesmas (Permenkes 24/2022 Pasal 33-34). Hanya kode baku di bawah ini
// yang diterima dan dicatat di jejak aktivitas; tidak ada teks bebas yang ikut tersimpan.
const (
	DasarPasien   = "PERSETUJUAN_PASIEN"
	DasarKeluarga = "PERSETUJUAN_KELUARGA"
	DasarDarurat  = "GAWAT_DARURAT"

	BentukTertulis   = "TERTULIS"
	BentukElektronik = "ELEKTRONIK"

	// MaksCatatanDarurat adalah batas catatan opsional untuk dasar gawat darurat.
	MaksCatatanDarurat = 100
)

// OpsiLintas adalah satu pilihan baku pada formulir.
type OpsiLintas struct{ Kode, Label string }

// PilihanDasarLintas, PilihanBentukLintas, dan PilihanHubunganLintas adalah daftar pilihan baku formulir.
var (
	PilihanDasarLintas = []OpsiLintas{
		{DasarPasien, "Persetujuan pasien"},
		{DasarKeluarga, "Persetujuan keluarga terdekat (pasien tidak cakap)"},
		{DasarDarurat, "Gawat darurat"},
	}
	PilihanBentukLintas = []OpsiLintas{
		{BentukTertulis, "Tertulis"},
		{BentukElektronik, "Elektronik"},
	}
	// Hubungan keluarga menurut Pasal 34: suami/istri, anak dewasa, orang tua, saudara kandung, atau ahli waris.
	PilihanHubunganLintas = []OpsiLintas{
		{"SUAMI_ISTRI", "Suami/istri"},
		{"ANAK_DEWASA", "Anak dewasa"},
		{"ORANG_TUA", "Orang tua"},
		{"SAUDARA_KANDUNG", "Saudara kandung"},
		{"AHLI_WARIS", "Ahli waris"},
	}
)

func kodeSah(pilihan []OpsiLintas, v string) bool {
	for _, o := range pilihan {
		if o.Kode == v {
			return true
		}
	}
	return false
}

// DasarLintas adalah isian dasar pembukaan. Nilai yang bukan pilihan baku dikosongkan.
type DasarLintas struct {
	Dasar, Bentuk, Hubungan string
	// Catatan hanya untuk gawat darurat, hanya tampil di layar, dan tidak pernah masuk jejak aktivitas.
	Catatan string
}

// BacaDasarLintas membaca dan memeriksa isian formulir. Galat berisi pesan per kolom (kunci: dasar, bentuk,
// hubungan, catatan); isian yang sah tetap dikembalikan agar formulir tidak kosong kembali.
func BacaDasarLintas(f url.Values) (DasarLintas, map[string]string) {
	d := DasarLintas{
		Dasar:    strings.TrimSpace(f.Get("dasar")),
		Bentuk:   strings.TrimSpace(f.Get("bentuk")),
		Hubungan: strings.TrimSpace(f.Get("hubungan")),
		Catatan:  strings.Join(strings.Fields(f.Get("catatan")), " "),
	}
	if !kodeSah(PilihanDasarLintas, d.Dasar) {
		d.Dasar = ""
	}
	if !kodeSah(PilihanBentukLintas, d.Bentuk) {
		d.Bentuk = ""
	}
	if !kodeSah(PilihanHubunganLintas, d.Hubungan) {
		d.Hubungan = ""
	}
	gal := map[string]string{}
	switch d.Dasar {
	case "":
		gal["dasar"] = "Pilih dasar pembukaan: persetujuan pasien, persetujuan keluarga terdekat, atau gawat darurat."
	case DasarPasien, DasarKeluarga:
		if d.Bentuk == "" {
			gal["bentuk"] = "Pilih bentuk persetujuan: tertulis atau elektronik."
		}
		if d.Dasar == DasarKeluarga && d.Hubungan == "" {
			gal["hubungan"] = "Pilih hubungan keluarga dengan pasien."
		}
	case DasarDarurat:
		if utf8.RuneCountInString(d.Catatan) > MaksCatatanDarurat {
			gal["catatan"] = "Catatan paling banyak 100 karakter."
		}
	}
	return d, gal
}

// Target menyusun target jejak aktivitas VIEW_CROSS_FACILITY_RECORD: hanya kode baku, tanpa teks bebas.
// Hanya dipanggil untuk isian yang lolos BacaDasarLintas.
func (d DasarLintas) Target(pasienID string) string {
	t := "pasien=" + pasienID + " dasar=" + d.Dasar
	switch d.Dasar {
	case DasarPasien:
		t += " bentuk=" + d.Bentuk
	case DasarKeluarga:
		t += " bentuk=" + d.Bentuk + " hubungan=" + d.Hubungan
	}
	return t
}

// Label mengembalikan nama dasar untuk ditampilkan; kosong bila dasar tidak sah.
func (d DasarLintas) Label() string {
	for _, o := range PilihanDasarLintas {
		if o.Kode == d.Dasar {
			return o.Label
		}
	}
	return ""
}

// CatatanTampil mengembalikan catatan hanya untuk dasar gawat darurat.
func (d DasarLintas) CatatanTampil() string {
	if d.Dasar == DasarDarurat {
		return d.Catatan
	}
	return ""
}
