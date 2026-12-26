package dokumen

import (
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/kop"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// KopSurat adalah bagian data.json yang memuat kop (kunci "kop"). Hanya data surat Puskesmas non-rujukan yang
// menyematkannya: Surat Rujukan (nanti mengikuti format BPJS) dan SBBK (dokumen GFK) tidak punya kop yang dapat diatur.
// Konstruktor Data* mengisi kop bawaan; kirimPDF menggantinya dengan konfigurasi Puskesmas sebelum template dirender.
type KopSurat struct {
	Kop kop.Data `json:"kop"`
}

func (k *KopSurat) pasangKop(d kop.Data) { k.Kop = d }

// berKop dimiliki data surat yang kopnya mengikuti pengaturan Puskesmas.
type berKop interface{ pasangKop(kop.Data) }

// KopBawaan adalah kop tanpa konfigurasi: model Sederhana dari profil Puskesmas.
func KopBawaan(u loket.Unit) KopSurat { return KopSurat{Kop: kop.DataBawaan(u)} }
