package ranap

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"
)

// KodeKelahiran adalah satu kode SATUSEHAT Data Kelahiran (Postman 49, playbook Data Kelahiran).
type KodeKelahiran struct {
	Variabel, Resource, Sistem, Kode, Tampilan, Sumber string
}

// variabelKelahiran adalah variabel wajib pada data/poned/kelahiran-satusehat.csv.
var variabelKelahiran = []string{"jam_lahir", "berat_lahir", "panjang_lahir", "lokasi_lahir", "penolong", "anak_ke", "ayah",
	"pelapor", "tgl_lapor", "saksi", "task_akta_lahir", "task_nomor_transaksi"}

// awalanTRXDasar dipakai bila data berversi tidak memuat awalan (tidak terjadi setelah muatKelahiran lolos).
const awalanTRXDasar = "TRX-"

// batasLaporHari adalah batas pelaporan kelahiran: 60 hari sejak kelahiran (UU 24/2013, dinyatakan di playbook).
const batasLaporHari = 60

var (
	// ErrNamaBayiDraf menolak data kelahiran bila nama bayi masih nama draf pendaftaran (AGENTS 8B.G.1).
	ErrNamaBayiDraf = errors.New("nama bayi masih draf (By. Ny. atau Bayi Nyonya); isi nama sebenarnya sebelum data kelahiran ditetapkan atau dikirim ke SATUSEHAT")
	ErrNIKKelahiran = errors.New("NIK harus 16 digit angka")
	ErrNomorTRX     = errors.New(`nomor transaksi harus berawalan "TRX-"`)
)

func (m *Master) muatKelahiran(fsys fs.FS) error {
	rows, err := bacaCSV(fsys, "data/poned/kelahiran-satusehat.csv", 7)
	if err != nil {
		return err
	}
	m.Kelahiran = map[string]KodeKelahiran{}
	for i, r := range rows {
		if r[1] == "" || r[3] == "" || r[4] == "" {
			return fmt.Errorf("kelahiran-satusehat.csv baris %d tidak valid", i+2)
		}
		if _, ada := m.Kelahiran[r[1]]; ada {
			return fmt.Errorf("kelahiran-satusehat.csv baris %d: variabel %s ganda", i+2, r[1])
		}
		m.Kelahiran[r[1]] = KodeKelahiran{Variabel: r[1], Resource: r[2], Sistem: r[3], Kode: r[4], Tampilan: r[5], Sumber: r[6]}
	}
	for _, v := range variabelKelahiran {
		if _, ok := m.Kelahiran[v]; !ok {
			return fmt.Errorf("kelahiran-satusehat.csv: variabel %s tidak ada", v)
		}
	}
	return nil
}

// AwalanTRX mengembalikan awalan nomor transaksi Task akta lahir dari data berversi.
func (m *Master) AwalanTRX() string {
	if k, ok := m.Kelahiran["task_nomor_transaksi"]; ok {
		return k.Kode
	}
	return awalanTRXDasar
}

// NamaBayiDraf menyatakan nama masih berupa draf pendaftaran ("By. Ny. ...", "Bayi Nyonya ...", "Baby Ibu ..."),
// tidak peka huruf besar, titik, atau spasi ganda. Draf berarti kata pertama by/bayi/baby/bayinya diikuti kata
// ny/nyonya/ibu/mrs. Nama kosong juga dianggap draf karena belum ada nama untuk dikirim.
func NamaBayiDraf(nama string) bool {
	kata := strings.Fields(strings.ToLower(strings.ReplaceAll(nama, ".", " ")))
	if len(kata) == 0 {
		return true
	}
	if len(kata) < 2 {
		return false
	}
	switch kata[0] {
	case "by", "bayi", "bayinya", "baby":
	default:
		return false
	}
	switch kata[1] {
	case "ny", "nyonya", "ibu", "mrs":
		return true
	}
	return false
}

// nikSah menyatakan NIK 16 digit angka.
func nikSah(s string) bool {
	if len(s) != 16 {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// GalatKolom adalah galat satu isian (kode isian bayi) dengan pesan Indonesia.
type GalatKolom struct{ Kolom, Pesan string }

// ValidasiKelahiran memeriksa format isian Data Kelahiran (NIK 16 digit, awalan nomor TRX). Hasilnya galat per kolom.
func (m *Master) ValidasiKelahiran(isi map[string]string) []GalatKolom {
	var out []GalatKolom
	for _, k := range []string{"nik_ayah", "nik_saksi1", "nik_saksi2", "pelapor_nik"} {
		if v := isi[k]; v != "" && !nikSah(v) {
			out = append(out, GalatKolom{k, ErrNIKKelahiran.Error()})
		}
	}
	if v := isi["nomor_trx"]; v != "" && !strings.HasPrefix(v, m.AwalanTRX()) {
		out = append(out, GalatKolom{"nomor_trx", ErrNomorTRX.Error()})
	}
	return out
}

// KesiapanKelahiran adalah hasil pemeriksaan kesiapan kirim satu bayi. Kurang menghalangi; Peringatan bersifat lunak.
type KesiapanKelahiran struct {
	Siap       bool
	NamaDraf   bool
	Kurang     []GalatKolom
	Peringatan []string
}

// SiapKirimKelahiran menilai apakah data kelahiran bayi siap dikirim ke SATUSEHAT (outbox belum ada, jadi hanya penilaian).
// namaPasien adalah nama pasien bayi di register; isian "Diberi nama" (nama_bayi) diutamakan bila terisi.
// Nama draf menjadikan data tidak siap (AGENTS 8B.G.1). now dipakai untuk peringatan batas lapor 60 hari.
func (m *Master) SiapKirimKelahiran(b Bayi, namaPasien string, now time.Time) KesiapanKelahiran {
	var k KesiapanKelahiran
	kurang := func(kolom, pesan string) { k.Kurang = append(k.Kurang, GalatKolom{kolom, pesan}) }
	nama := strings.TrimSpace(b.Isian["nama_bayi"])
	if nama == "" {
		nama = namaPasien
	}
	if NamaBayiDraf(nama) {
		k.NamaDraf = true
		kurang("nama_bayi", ErrNamaBayiDraf.Error())
	}
	if !b.Hidup() {
		kurang("keadaan", "data kelahiran SATUSEHAT hanya untuk bayi lahir hidup")
	}
	if b.Lahir.IsZero() {
		kurang("lahir", "isi waktu lahir")
	}
	if b.BB <= 0 {
		kurang("bb", "isi berat lahir")
	}
	if b.PB <= 0 {
		kurang("pb", "isi panjang lahir")
	}
	if b.AnakKe <= 0 {
		kurang("anak_ke", "isi anak ke berapa")
	}
	for _, c := range []struct{ kode, label string }{
		{"nama_ayah", "nama ayah"}, {"nik_ayah", "NIK ayah"}, {"pelapor_nama", "nama pelapor"}, {"pelapor_nik", "NIK pelapor"},
		{"saksi1", "saksi I"}, {"nik_saksi1", "NIK saksi I"}, {"saksi2", "saksi II"}, {"nik_saksi2", "NIK saksi II"},
		{"tgl_lapor", "tanggal lapor kelahiran"},
	} {
		if b.Isian[c.kode] == "" {
			kurang(c.kode, "isi "+c.label)
		}
	}
	k.Kurang = append(k.Kurang, m.ValidasiKelahiran(b.Isian)...)
	k.Siap = len(k.Kurang) == 0

	if b.SKL == nil {
		k.Peringatan = append(k.Peringatan, "Keterangan Lahir belum diterbitkan; dokumennya ikut dikirim ke SATUSEHAT")
	}
	if b.Isian["dok_buku_nikah"] == "" {
		k.Peringatan = append(k.Peringatan, "Status buku nikah belum dicatat")
	}
	if b.Isian["dok_surat_kuasa"] == "" {
		k.Peringatan = append(k.Peringatan, "Status surat kuasa pelapor belum dicatat")
	}
	if !b.Lahir.IsZero() && now.Sub(b.Lahir) > batasLaporHari*24*time.Hour && b.Isian["nomor_trx"] == "" {
		k.Peringatan = append(k.Peringatan, fmt.Sprintf("Kelahiran sudah lebih dari %d hari; pelaporan akta melewati batas", batasLaporHari))
	}
	return k
}

// labelBayi mengembalikan label isian bayi untuk pesan galat (kode itu sendiri bila tidak ditemukan).
func (m *Master) labelBayi(kode string) string {
	for _, b := range m.BayiIsian {
		for _, f := range b.Field {
			if f.Kode == kode {
				return f.Label
			}
		}
	}
	return kode
}

// galatKelahiran memilih galat sentinel menurut kolom.
func galatKelahiran(kolom string) error {
	if kolom == "nomor_trx" {
		return ErrNomorTRX
	}
	return ErrNIKKelahiran
}
