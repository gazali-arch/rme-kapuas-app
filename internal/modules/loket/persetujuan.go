package loket

import "errors"

// Persetujuan administrasi/asuransi pasien JKN yang diambil di Loket saat registrasi (Permenkes 24/2022 Pasal 34 ayat 7:
// tertulis atau elektronik; bila pasien tidak cakap, oleh keluarga terdekat atau ahli waris). Hanya kode baku yang
// disimpan, tanpa teks bebas, sehingga aman masuk jejak audit.

// Dasar persetujuan.
const (
	SetujuPasienTertulis     = "PASIEN_TERTULIS"
	SetujuPasienElektronik   = "PASIEN_ELEKTRONIK"
	SetujuKeluargaTertulis   = "KELUARGA_TERTULIS"
	SetujuKeluargaElektronik = "KELUARGA_ELEKTRONIK"
)

// Persetujuan memuat dasar persetujuan dan, bila diberikan keluarga, hubungan keluarganya. Nilai kosong berarti belum
// dicatat (data lama, kunjungan Umum, atau kunjungan yang tidak didaftarkan lewat formulir Loket).
type Persetujuan struct {
	Dasar    string
	Hubungan string
}

// Pilihan baku untuk formulir dan validasi.
type PilihanSetuju struct{ Kode, Label string }

// HubunganKeluarga adalah hubungan baku menurut Pasal 34 (keluarga terdekat dan ahli waris).
func HubunganKeluarga() []PilihanSetuju {
	return []PilihanSetuju{
		{"SUAMI_ISTRI", "Suami/istri"},
		{"ANAK_DEWASA", "Anak dewasa"},
		{"ORANG_TUA", "Orang tua"},
		{"SAUDARA_KANDUNG", "Saudara kandung"},
		{"AHLI_WARIS", "Ahli waris"},
	}
}

var labelDasar = map[string]string{
	SetujuPasienTertulis:     "Pasien sendiri, tertulis",
	SetujuPasienElektronik:   "Pasien sendiri, elektronik",
	SetujuKeluargaTertulis:   "Keluarga terdekat (pasien tidak cakap), tertulis",
	SetujuKeluargaElektronik: "Keluarga terdekat (pasien tidak cakap), elektronik",
}

// Kosong menyatakan persetujuan belum dicatat.
func (p Persetujuan) Kosong() bool { return p.Dasar == "" && p.Hubungan == "" }

// Keluarga menyatakan persetujuan diberikan keluarga terdekat/ahli waris.
func (p Persetujuan) Keluarga() bool {
	return p.Dasar == SetujuKeluargaTertulis || p.Dasar == SetujuKeluargaElektronik
}

// Validasi memastikan dasar dan hubungan termasuk pilihan baku dan saling cocok.
func (p Persetujuan) Validasi() error {
	if _, ok := labelDasar[p.Dasar]; !ok {
		return errors.New("pilih dasar persetujuan")
	}
	if !p.Keluarga() {
		if p.Hubungan != "" {
			return errors.New("hubungan keluarga hanya untuk persetujuan keluarga")
		}
		return nil
	}
	if p.Hubungan == "" {
		return errors.New("pilih hubungan keluarga")
	}
	if _, ok := hubunganLabel(p.Hubungan); !ok {
		return errors.New("hubungan keluarga tidak dikenal")
	}
	return nil
}

func hubunganLabel(kode string) (string, bool) {
	for _, h := range HubunganKeluarga() {
		if h.Kode == kode {
			return h.Label, true
		}
	}
	return "", false
}

// Label mengembalikan teks untuk layar; "Belum dicatat" bila kosong.
func (p Persetujuan) Label() string {
	if p.Kosong() {
		return "Belum dicatat"
	}
	l, ok := labelDasar[p.Dasar]
	if !ok {
		return "Belum dicatat"
	}
	if h, ok := hubunganLabel(p.Hubungan); ok {
		return l + ", hubungan: " + h
	}
	return l
}

// KodeAudit mengembalikan kode baku untuk jejak audit (tanpa teks bebas).
func (p Persetujuan) KodeAudit() string {
	s := "persetujuan_admin=" + p.Dasar
	if p.Hubungan != "" {
		s += " hubungan=" + p.Hubungan
	}
	return s
}
