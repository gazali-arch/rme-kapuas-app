package tagihan

import (
	"encoding/csv"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
)

// Aturan memuat kode tarif komponen otomatis dan kelompok tarif manual (data/tarif/tagihan-ranap.csv, berversi) serta
// kalender hari libur nasional (data/tarif/hari-libur.csv). Kode tarif tidak ditulis di kode Go; semuanya harus ada di
// tarif Perda aktif (data/tarif/tarif-puskesmas.csv), bila tidak server menolak start.
type Aturan struct {
	Administrasi, Kamar, Gizi, KamarBersalin, VisiteKerja, VisiteLibur string
	// KelompokManual adalah kelompok tarif Perda yang boleh dipilih Kasir secara manual.
	KelompokManual map[string]bool
	// MulaiBerlaku adalah awal hari (WIB) tagihan rawat inap digital berlaku: hanya rawatan yang dipulangkan pada atau setelah
	// tanggal ini masuk daftar Kasir dan dapat dibuka tagihannya. Rawatan lama tidak muncul sebagai tunggakan saat rilis.
	MulaiBerlaku time.Time
	libur        map[string]string // "MM-DD" atau "YYYY-MM-DD" -> keterangan
}

// Berlaku menyatakan pemulangan pada waktu ini sudah masuk cakupan tagihan rawat inap digital.
func (a *Aturan) Berlaku(pulang time.Time) bool { return !pulang.Before(a.MulaiBerlaku) }

// Libur menyatakan tanggal (WIB) adalah tanggal merah menurut kalender yang dimuat, beserta keterangannya.
func (a *Aturan) Libur(t time.Time) (string, bool) {
	t = t.In(loket.WIB)
	if k, ok := a.libur[t.Format("2006-01-02")]; ok {
		return k, true
	}
	k, ok := a.libur[t.Format("01-02")]
	return k, ok
}

func bacaCSV(fsys fs.FS, nama string) ([]map[string]string, error) {
	f, err := fsys.Open(nama)
	if err != nil {
		return nil, fmt.Errorf("buka %s: %w", nama, err)
	}
	defer func() { _ = f.Close() }()
	rows, err := csv.NewReader(f).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("baca %s: %w", nama, err)
	}
	if len(rows) == 0 {
		return nil, errors.New("berkas kosong: " + nama)
	}
	out := make([]map[string]string, 0, len(rows)-1)
	for _, r := range rows[1:] {
		m := map[string]string{}
		for i, h := range rows[0] {
			if i < len(r) {
				m[h] = strings.TrimSpace(r[i])
			}
		}
		out = append(out, m)
	}
	return out, nil
}

// MuatAturan membaca aturan tagihan rawat inap dan memeriksanya terhadap tarif aktif.
func MuatAturan(fsys fs.FS, tarif []loket.Tarif) (*Aturan, error) {
	ada := make(map[string]loket.Tarif, len(tarif))
	kelompok := map[string]bool{}
	for _, t := range tarif {
		ada[t.Kode] = t
		kelompok[t.Kelompok] = true
	}
	rows, err := bacaCSV(fsys, "data/tarif/tagihan-ranap.csv")
	if err != nil {
		return nil, err
	}
	a := &Aturan{KelompokManual: map[string]bool{}, libur: map[string]string{}}
	tujuan := map[string]*string{"administrasi": &a.Administrasi, "kamar": &a.Kamar, "gizi": &a.Gizi, "kamar_bersalin": &a.KamarBersalin,
		"visite_kerja": &a.VisiteKerja, "visite_libur": &a.VisiteLibur}
	for i, r := range rows {
		switch k := r["komponen"]; {
		case k == "mulai_berlaku":
			d, err := time.ParseInLocation("2006-01-02", r["nilai"], loket.WIB)
			if err != nil || !a.MulaiBerlaku.IsZero() {
				return nil, fmt.Errorf("tagihan-ranap.csv baris %d: mulai_berlaku harus satu tanggal YYYY-MM-DD", i+2)
			}
			a.MulaiBerlaku = d
		case k == "manual_kelompok":
			if !kelompok[r["nilai"]] {
				return nil, fmt.Errorf("tagihan-ranap.csv baris %d: kelompok tarif %q tidak ada di tarif aktif", i+2, r["nilai"])
			}
			a.KelompokManual[r["nilai"]] = true
		case tujuan[k] != nil:
			if _, ok := ada[r["nilai"]]; !ok {
				return nil, fmt.Errorf("tagihan-ranap.csv baris %d: kode tarif %q tidak ada di tarif aktif", i+2, r["nilai"])
			}
			if *tujuan[k] != "" {
				return nil, fmt.Errorf("tagihan-ranap.csv baris %d: komponen %s ganda", i+2, k)
			}
			*tujuan[k] = r["nilai"]
		default:
			return nil, fmt.Errorf("tagihan-ranap.csv baris %d: komponen %q tidak dikenal", i+2, k)
		}
	}
	for nama, kode := range tujuan {
		if *kode == "" {
			return nil, fmt.Errorf("tagihan-ranap.csv: komponen %s tidak ada", nama)
		}
	}
	if a.MulaiBerlaku.IsZero() {
		return nil, errors.New("tagihan-ranap.csv: mulai_berlaku tidak ada")
	}
	if len(a.KelompokManual) == 0 {
		return nil, errors.New("tagihan-ranap.csv: tidak ada kelompok tarif manual")
	}
	libur, err := bacaCSV(fsys, "data/tarif/hari-libur.csv")
	if err != nil {
		return nil, err
	}
	for i, r := range libur {
		t := r["tanggal"]
		if _, err := time.Parse("2006-01-02", t); err != nil {
			if _, err2 := time.Parse("2006-01-02", "2000-"+t); err2 != nil || len(t) != 5 {
				return nil, fmt.Errorf("hari-libur.csv baris %d: tanggal %q bukan MM-DD atau YYYY-MM-DD", i+2, t)
			}
		}
		if r["keterangan"] == "" {
			return nil, fmt.Errorf("hari-libur.csv baris %d: keterangan kosong", i+2)
		}
		a.libur[t] = r["keterangan"]
	}
	return a, nil
}
