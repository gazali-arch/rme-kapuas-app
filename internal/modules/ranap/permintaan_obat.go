package ranap

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Permintaan obat rawat inap (resep ke Apotek). Dokter menulis permintaan dengan obat dari katalog Fornas (kode KFA);
// Apotek menyerahkannya (memotong stok FEFO) lewat modul apotek, lalu menandainya DISERAHKAN di sini. Daftar Obat/MAR
// yang sudah ada (pemberian oleh perawat) tidak berubah.

// Status permintaan obat.
const (
	ObatMenunggu   = "MENUNGGU"
	ObatDiserahkan = "DISERAHKAN"
	ObatBatal      = "BATAL"
)

// maksItemPermintaan membatasi jumlah obat dalam satu permintaan; maksPermintaan membatasi jumlah permintaan per rawat.
const (
	MaksItemPermintaan = 8
	maksPermintaan     = 200
	maksJumlahObat     = 999
)

// Galat permintaan obat yang aman ditampilkan.
var (
	ErrPermintaanKosong  = errors.New("isi paling sedikit satu obat")
	ErrObatTidakDikenal  = errors.New("obat tidak ditemukan di katalog Fornas; tulis kode KFA atau nama lengkap")
	ErrObatKembar        = errors.New("nama obat cocok dengan lebih dari satu sediaan; tulis kode KFA")
	ErrJumlahObat        = errors.New("jumlah obat harus bilangan bulat 1 sampai 999")
	ErrPermintaanTidak   = errors.New("permintaan obat tidak ditemukan")
	ErrPermintaanSelesai = errors.New("permintaan obat sudah diserahkan atau dibatalkan")
	ErrIsianObat         = errors.New("isian obat tidak lengkap")
	ErrPermintaanBanyak  = errors.New("terlalu banyak permintaan obat pada rawat inap ini")
)

// PermintaanObat adalah satu resep rawat inap.
type PermintaanObat struct {
	ID        string        `json:"id"` // O1, O2, ... per rawat inap
	Waktu     time.Time     `json:"waktu"`
	Oleh      string        `json:"oleh"`
	OlehPeran string        `json:"oleh_peran"`
	Item      []rajal.Resep `json:"item"`
	Catatan   string        `json:"catatan,omitempty"`
	Status    string        `json:"status"`
	Serah     *SerahObat    `json:"serah,omitempty"`
	Batal     *BatalObat    `json:"batal,omitempty"`
}

// SerahObat mencatat penyerahan oleh Apotek.
type SerahObat struct {
	Waktu    time.Time `json:"waktu"`
	Oleh     string    `json:"oleh"`
	Penerima string    `json:"penerima"`
	// Kurang memuat nama obat yang stoknya tidak mencukupi saat diserahkan (kosong bila lengkap). Dokter perlu menulis
	// permintaan baru untuk sisanya.
	Kurang []string `json:"kurang,omitempty"`
}

// BatalObat mencatat pembatalan permintaan.
type BatalObat struct {
	Waktu  time.Time `json:"waktu"`
	Oleh   string    `json:"oleh"`
	Alasan string    `json:"alasan"`
}

// KunciSerah adalah kunci penyerahan Apotek untuk satu permintaan (pengganti ID kunjungan pada penyerahan rawat jalan).
func KunciSerah(rid, id string) string { return rid + "/" + id }

// IsianObat adalah satu baris isian permintaan: Obat berisi kode KFA atau nama lengkap Fornas.
type IsianObat struct {
	Obat, Dosis, Aturan, Jumlah string
}

// cariObat menemukan satu obat katalog dari kode KFA atau nama lengkap (tanpa membedakan huruf besar).
func (s *Store) cariObat(isian string) (rajal.Obat, error) {
	isian = strings.TrimSpace(isian)
	if isian == "" {
		return rajal.Obat{}, ErrObatTidakDikenal
	}
	if o, ok := s.Rj.Cat.Obat(isian); ok {
		return o, nil
	}
	var cocok []rajal.Obat
	for _, o := range s.Rj.Cat.CariObat(isian, 20) {
		if strings.EqualFold(o.Nama, isian) {
			cocok = append(cocok, o)
		}
	}
	switch len(cocok) {
	case 0:
		return rajal.Obat{}, ErrObatTidakDikenal
	case 1:
		return cocok[0], nil
	}
	return rajal.Obat{}, ErrObatKembar
}

func (s *Store) susunItem(in []IsianObat) ([]rajal.Resep, error) {
	var out []rajal.Resep
	for i, x := range in {
		if strings.TrimSpace(x.Obat) == "" && strings.TrimSpace(x.Dosis) == "" && strings.TrimSpace(x.Aturan) == "" && strings.TrimSpace(x.Jumlah) == "" {
			continue // baris kosong dilewati
		}
		if len(out) >= MaksItemPermintaan {
			return nil, fmt.Errorf("paling banyak %d obat per permintaan: %w", MaksItemPermintaan, ErrIsianObat)
		}
		o, err := s.cariObat(x.Obat)
		if err != nil {
			return nil, fmt.Errorf("baris %d: %w", i+1, err)
		}
		dosis, aturan := potong(x.Dosis, maksBaris), potong(x.Aturan, maksBaris)
		if dosis == "" || aturan == "" {
			return nil, fmt.Errorf("baris %d: dosis dan aturan pakai wajib diisi: %w", i+1, ErrIsianObat)
		}
		n, err := strconv.Atoi(strings.TrimSpace(x.Jumlah))
		if err != nil || n < 1 || n > maksJumlahObat {
			return nil, fmt.Errorf("baris %d: %w", i+1, ErrJumlahObat)
		}
		out = append(out, rajal.Resep{Kfa: o.Kode, Nama: o.Nama, Bentuk: o.Bentuk, Dosis: dosis, Aturan: aturan, Jumlah: n})
	}
	if len(out) == 0 {
		return nil, ErrPermintaanKosong
	}
	return out, nil
}

// BuatPermintaanObat menyimpan satu permintaan obat dari dokter dan mengembalikan ID-nya. Hanya rawat inap yang masih
// aktif (edit menolak yang sudah pulang).
func (s *Store) BuatPermintaanObat(ctx context.Context, id, unit string, in []IsianObat, catatan, nama, peran string, oleh audit.Pelaku) (string, error) {
	item, err := s.susunItem(in)
	if err != nil {
		return "", err
	}
	var idBaru string
	err = s.edit(ctx, id, unit, oleh, "CREATE rawat inap permintaan obat", func(r *Rawat, now time.Time) error {
		if len(r.PermintaanObat) >= maksPermintaan {
			return ErrPermintaanBanyak
		}
		idBaru = "O" + strconv.Itoa(len(r.PermintaanObat)+1)
		r.PermintaanObat = append(r.PermintaanObat, PermintaanObat{ID: idBaru, Waktu: now, Oleh: nama, OlehPeran: peran, Item: item,
			Catatan: potong(catatan, maksBaris), Status: ObatMenunggu})
		return nil
	})
	if err != nil {
		return "", err
	}
	return idBaru, nil
}

func cariPermintaan(r *Rawat, pid string) (*PermintaanObat, error) {
	for i := range r.PermintaanObat {
		if r.PermintaanObat[i].ID == pid {
			return &r.PermintaanObat[i], nil
		}
	}
	return nil, ErrPermintaanTidak
}

// BatalkanPermintaanObat membatalkan permintaan yang masih menunggu Apotek.
func (s *Store) BatalkanPermintaanObat(ctx context.Context, id, unit, pid, alasan, nama string, oleh audit.Pelaku) error {
	alasan = potong(alasan, maksBaris)
	if alasan == "" {
		return ErrWajib
	}
	// Apotek sudah memotong stok tetapi penandaan belum selesai: permintaan tidak boleh dibatalkan.
	if s.CekSerah != nil && s.CekSerah(KunciSerah(id, pid)) {
		return ErrPermintaanSelesai
	}
	return s.edit(ctx, id, unit, oleh, "CANCEL rawat inap permintaan obat", func(r *Rawat, now time.Time) error {
		p, err := cariPermintaan(r, pid)
		if err != nil {
			return err
		}
		if p.Status != ObatMenunggu {
			return ErrPermintaanSelesai
		}
		p.Status, p.Batal = ObatBatal, &BatalObat{Waktu: now, Oleh: nama, Alasan: alasan}
		return nil
	})
}

// TandaiObatDiserahkan menandai permintaan DISERAHKAN setelah Apotek memotong stok. Idempotensi ada di pemanggil:
// permintaan yang sudah DISERAHKAN mengembalikan ErrPermintaanSelesai.
func (s *Store) TandaiObatDiserahkan(ctx context.Context, id, unit, pid, penerima, nama string, kurang []string, oleh audit.Pelaku) error {
	return s.edit(ctx, id, unit, oleh, "DISPENSE rawat inap permintaan obat", func(r *Rawat, now time.Time) error {
		p, err := cariPermintaan(r, pid)
		if err != nil {
			return err
		}
		if p.Status != ObatMenunggu {
			return ErrPermintaanSelesai
		}
		p.Status, p.Serah = ObatDiserahkan, &SerahObat{Waktu: now, Oleh: nama, Penerima: potong(penerima, maksBaris), Kurang: kurang}
		return nil
	})
}

// batalkanSisaPermintaan membatalkan permintaan yang belum diserahkan saat pasien dipulangkan (dipanggil di dalam edit).
func batalkanSisaPermintaan(r *Rawat, now time.Time, nama string) {
	for i := range r.PermintaanObat {
		if p := &r.PermintaanObat[i]; p.Status == ObatMenunggu {
			p.Status, p.Batal = ObatBatal, &BatalObat{Waktu: now, Oleh: nama, Alasan: "Pasien dipulangkan sebelum obat diserahkan"}
		}
	}
}

// AntreanObat adalah satu permintaan obat rawat inap beserta rawat inap asalnya, untuk antrean Apotek.
type AntreanObat struct {
	RawatID  string
	PasienID string
	Bed      string
	DPJP     string
	Alergi   string // isian alergi dari asesmen awal (kosong bila belum diisi)
	Q        PermintaanObat
}

// PermintaanObatUnit mengembalikan permintaan obat pada Puskesmas ini: semua yang MENUNGGU, dan yang DISERAHKAN sejak
// batas waktu (mis. awal hari). Yang dibatalkan tidak ditampilkan. Urutan: menunggu dulu, lalu yang paling lama.
func (s *Store) PermintaanObatUnit(unit string, diserahkanSejak time.Time) []AntreanObat {
	var out []AntreanObat
	for _, r := range s.Daftar(unit, func(r *Rawat) bool { return len(r.PermintaanObat) > 0 }) {
		alergi := alergiAsesmen(r.Asesmen)
		for _, q := range r.PermintaanObat {
			if q.Status == ObatMenunggu || (q.Status == ObatDiserahkan && q.Serah != nil && !q.Serah.Waktu.Before(diserahkanSejak)) {
				out = append(out, AntreanObat{RawatID: r.ID, PasienID: r.PasienID, Bed: r.Bed, DPJP: r.DPJP, Alergi: alergi, Q: q})
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if (out[i].Q.Status == ObatMenunggu) != (out[j].Q.Status == ObatMenunggu) {
			return out[i].Q.Status == ObatMenunggu
		}
		return out[i].Q.Waktu.Before(out[j].Q.Waktu)
	})
	return out
}

// CariPermintaanObat mengembalikan satu permintaan beserta rawat inapnya, hanya bila rawat inap itu milik unit.
func (s *Store) CariPermintaanObat(unit, rid, pid string) (AntreanObat, bool) {
	r, ok := s.Get(rid)
	if !ok || r.Unit != unit {
		return AntreanObat{}, false
	}
	for _, q := range r.PermintaanObat {
		if q.ID == pid {
			return AntreanObat{RawatID: r.ID, PasienID: r.PasienID, Bed: r.Bed, DPJP: r.DPJP, Alergi: alergiAsesmen(r.Asesmen), Q: q}, true
		}
	}
	return AntreanObat{}, false
}

// alergiAsesmen mengambil isian alergi dari asesmen awal (kunci berakhiran "alergi"), dengan urutan kunci yang tetap.
func alergiAsesmen(as map[string]string) string {
	kunci := make([]string, 0, len(as))
	for k := range as {
		kunci = append(kunci, k)
	}
	sort.Strings(kunci)
	for _, k := range kunci {
		if strings.HasSuffix(k, "alergi") && strings.TrimSpace(as[k]) != "" {
			return strings.TrimSpace(as[k])
		}
	}
	return ""
}
