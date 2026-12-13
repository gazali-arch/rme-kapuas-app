package ranap

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Paket klaim non-kapitasi JKN untuk rawat inap tingkat pertama (RITP) dan persalinan (PRD 4.C Tab 6, PMK 3/2023).
// Aplikasi menyusun daftar periksa berkas dari data yang sudah tercatat dan lembar ringkasan untuk dicetak (rincian,
// nilai klaim, SPTJM). Nilai klaim diisi petugas: tarif klaim JKN menurut PMK 3/2023 belum ada di data berversi, jadi
// aplikasi tidak menebaknya. Tarif retribusi Perda hanya ditampilkan sebagai pembanding.

// Jenis klaim.
const (
	KlaimRITP       = "RITP"
	KlaimPersalinan = "PERSALINAN"
)

// ItemKlaim adalah satu baris rincian pembanding tarif Perda.
type ItemKlaim struct {
	Kode string `json:"kode"`
	Qty  int    `json:"qty"`
}

// Klaim adalah berkas klaim satu episode rawat inap.
type Klaim struct {
	RawatID    string          `json:"rawat_id"`
	Unit       string          `json:"facility_id"`
	NoSEP      string          `json:"no_sep,omitempty"`
	NilaiKlaim int             `json:"nilai_klaim_rupiah,omitempty"`
	Item       []ItemKlaim     `json:"item,omitempty"`
	Berkas     map[string]bool `json:"berkas_manual,omitempty"`
	Catatan    string          `json:"catatan,omitempty"`
	Diubah     time.Time       `json:"diubah"`
	Oleh       string          `json:"oleh"`
	Siap       bool            `json:"siap,omitempty"`
	SiapAt     time.Time       `json:"siap_at,omitzero"`
	SiapOleh   *TTD            `json:"siap_oleh,omitempty"`
}

// Batas meterai pada kuitansi kolektif (PRD 8B butir C.2): nilai di atas Rp5.000.000 wajib meterai.
const batasMeterai = 5_000_000

// Galat klaim.
var (
	ErrKlaimSiap         = errors.New("berkas klaim sudah ditandai siap dan terkunci")
	ErrKlaimBelumPulang  = errors.New("klaim hanya dapat disusun setelah pasien dipulangkan")
	ErrKlaimTarif        = errors.New("kode tarif tidak dikenal")
	ErrKlaimBelumLengkap = errors.New("lengkapi nomor SEP, nilai klaim, dan semua berkas sebelum menandai siap")
	ErrKlaimNilai        = errors.New("nilai klaim harus bilangan bulat rupiah antara 1 dan 1.000.000.000")
)

// BerkasManual adalah berkas yang tidak ada di aplikasi dan ditandai petugas bila sudah dilampirkan.
var BerkasManual = []struct{ Kode, Label string }{
	{"sep", "Salinan SEP (Surat Eligibilitas Peserta) dari aplikasi JKN"},
	{"kartu", "Fotokopi kartu peserta JKN atau KTP/KK"},
	{"lab", "Hasil pemeriksaan penunjang (laboratorium dan lainnya) bila dilakukan"},
	{"kuitansi", "Kuitansi kolektif (bermeterai bila nilai di atas Rp5.000.000)"},
	{"sptjm", "SPTJM Kepala Puskesmas"},
}

// JenisKlaim menentukan jenis klaim dari catatan rawat inap.
func JenisKlaim(r Rawat) string {
	if r.Kebidanan {
		return KlaimPersalinan
	}
	return KlaimRITP
}

// BarisKlaim adalah satu butir daftar periksa berkas klaim.
type BarisKlaim struct {
	Label string
	Ok    bool
	Ket   string
	Kode  string // kode berkas manual; kosong bila diperiksa otomatis dari data
}

// DaftarBerkas menyusun daftar periksa berkas klaim dari data tercatat dan tanda manual petugas.
func (s *Store) DaftarBerkas(r Rawat, k Klaim) []BarisKlaim {
	out := []BarisKlaim{
		{Label: "Surat Perintah Rawat dan pemeriksaan asal (UGD/Poli)", Ok: r.AsalVID != "", Ket: r.AsalVID},
		{Label: "Persetujuan dirawat dan orientasi 3P", Ok: r.Persetujuan != nil},
		{Label: "Asesmen awal atau pengkajian keperawatan", Ok: len(r.Asesmen) > 0},
		{Label: "Lembar observasi TTV", Ok: len(r.Observasi) > 0, Ket: fmt.Sprintf("%d observasi", len(r.Observasi))},
		{Label: "CPPT", Ok: len(r.CPPT) > 0, Ket: fmt.Sprintf("%d catatan", len(r.CPPT))},
		{Label: "Instruksi lisan diverifikasi DPJP", Ok: r.InstruksiTertunda() == 0},
		{Label: "Pemberian obat (MAR)", Ok: len(r.Obat) > 0, Ket: fmt.Sprintf("%d obat", len(r.Obat))},
		{Label: "Resume pulang ditandatangani", Ok: r.Pulang != nil && r.Pulang.TTD != nil},
	}
	if b, ok := s.Lk.KunjunganByID(r.AsalVID); ok {
		out = append(out, BarisKlaim{Label: "Penjamin kunjungan asal adalah BPJS/JKN", Ok: b.K.Penjamin == "BPJS", Ket: b.K.Penjamin})
	}
	if p, ok := s.Lk.PasienByID(r.PasienID); ok {
		out = append(out, BarisKlaim{Label: "Kepesertaan JKN pasien aktif", Ok: p.StatusBPJS == "AKTIF", Ket: p.StatusBPJS})
	}
	if JenisKlaim(r) == KlaimPersalinan {
		for _, x := range s.KelengkapanKlaim(r) {
			if x.Nama == "Resume pulang ditandatangani" {
				continue
			}
			out = append(out, BarisKlaim{Label: x.Nama, Ok: x.Ok, Ket: x.Ket})
		}
	}
	for _, m := range BerkasManual {
		ok := k.Berkas[m.Kode]
		if m.Kode == "sep" {
			ok = ok && strings.TrimSpace(k.NoSEP) != ""
		}
		out = append(out, BarisKlaim{Label: m.Label, Ok: ok, Kode: m.Kode})
	}
	return out
}

// Lengkap menyatakan semua butir daftar periksa terpenuhi dan nomor SEP serta nilai klaim terisi.
func Lengkap(b []BarisKlaim, k Klaim) bool {
	if strings.TrimSpace(k.NoSEP) == "" || k.NilaiKlaim <= 0 {
		return false
	}
	for _, x := range b {
		if !x.Ok {
			return false
		}
	}
	return true
}

// BarisBiaya adalah satu baris pembanding tarif Perda.
type BarisBiaya struct {
	Kode, Uraian, Satuan string
	Tarif, Qty, Jumlah   int
}

// UsulanItem mengusulkan rincian pembanding dari lama rawat: administrasi, kamar, dan gizi per hari; kamar bersalin per
// hari untuk kasus kebidanan. Petugas dapat mengganti rincian.
func (s *Store) UsulanItem(r Rawat, now time.Time) []ItemKlaim {
	hari := r.HariRawat(now)
	out := []ItemKlaim{{"E.1", 1}, {"E.2", hari}, {"E.3", hari}}
	if r.Kebidanan {
		out = append(out, ItemKlaim{"E.4", hari})
	}
	return out
}

// Biaya menghitung rincian pembanding dan totalnya (bilangan bulat rupiah).
func (s *Store) Biaya(item []ItemKlaim) ([]BarisBiaya, int) {
	var out []BarisBiaya
	total := 0
	for _, it := range item {
		for _, t := range s.Lk.Tarif {
			if t.Kode == it.Kode {
				j := t.Tarif * it.Qty
				out = append(out, BarisBiaya{Kode: t.Kode, Uraian: t.Uraian, Satuan: t.Satuan, Tarif: t.Tarif, Qty: it.Qty, Jumlah: j})
				total += j
			}
		}
	}
	return out, total
}

// TarifRanap mengembalikan tarif kelompok rawat inap untuk pilihan rincian.
func (s *Store) TarifRanap() []loket.Tarif {
	var out []loket.Tarif
	for _, t := range s.Lk.Tarif {
		if strings.HasPrefix(t.Kode, "E.") {
			out = append(out, t)
		}
	}
	return out
}

// DaftarBerkas tidak mengunci s.mu (hanya memakai s.Lk dan s.M), sehingga aman dipanggil saat s.mu dipegang.

// KlaimDari mengembalikan berkas klaim (kosong bila belum disusun).
func (s *Store) KlaimDari(rawatID string) Klaim {
	s.mu.Lock()
	defer s.mu.Unlock()
	if k, ok := s.klaim[rawatID]; ok {
		cp := *k
		cp.Item = append([]ItemKlaim(nil), k.Item...)
		cp.Berkas = map[string]bool{}
		for a, b := range k.Berkas {
			cp.Berkas[a] = b
		}
		return cp
	}
	return Klaim{RawatID: rawatID, Berkas: map[string]bool{}}
}

func (s *Store) editKlaim(ctx context.Context, rawatID, unit string, oleh audit.Pelaku, aksi string, fn func(r Rawat, k *Klaim, now time.Time) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	asli, ok := s.rawat[rawatID]
	if !ok || asli.Unit != unit {
		return ErrTidakAda
	}
	if asli.Pulang == nil {
		return ErrKlaimBelumPulang
	}
	r, err := salin(asli)
	if err != nil {
		return err
	}
	k := Klaim{RawatID: rawatID, Unit: unit, Berkas: map[string]bool{}}
	if lama, ada := s.klaim[rawatID]; ada {
		k = *lama
		k.Item = append([]ItemKlaim(nil), lama.Item...)
		k.Berkas = map[string]bool{}
		for a, b := range lama.Berkas {
			k.Berkas[a] = b
		}
	}
	if k.Siap {
		return ErrKlaimSiap
	}
	now := s.Lk.Now().Truncate(time.Microsecond)
	if err := fn(r, &k, now); err != nil {
		return err
	}
	k.Diubah = now
	if s.simpan != nil {
		if err := s.simpan.SimpanKlaim(ctx, k); err != nil {
			return fmt.Errorf("berkas klaim belum tersimpan, coba lagi: %w", err)
		}
	}
	s.klaim[rawatID] = &k
	s.Lk.Catat(oleh, aksi, rawatID)
	return nil
}

// IsianKlaim adalah nilai formulir penyusunan klaim.
type IsianKlaim struct {
	NoSEP, Nilai, Catatan string
	Berkas                []string // kode berkas manual yang dicentang
	Kode, Qty             []string // rincian pembanding tarif; baris kosong dilewati
}

// SimpanKlaim menyimpan nomor SEP, nilai klaim, rincian pembanding, dan tanda berkas manual.
func (s *Store) SimpanKlaim(ctx context.Context, rawatID, unit string, in IsianKlaim, nama string, oleh audit.Pelaku) error {
	sep := potong(in.NoSEP, 40)
	nilai := 0
	if v := strings.TrimSpace(strings.ReplaceAll(in.Nilai, ".", "")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 1_000_000_000 {
			return ErrKlaimNilai
		}
		nilai = n
	}
	var item []ItemKlaim
	for i, kode := range in.Kode {
		kode = strings.TrimSpace(kode)
		if kode == "" || i >= len(in.Qty) {
			continue
		}
		ada := false
		for _, t := range s.Lk.Tarif {
			ada = ada || (t.Kode == kode && strings.HasPrefix(kode, "E."))
		}
		q, err := strconv.Atoi(strings.TrimSpace(in.Qty[i]))
		if !ada || err != nil || q < 1 || q > 365 {
			return ErrKlaimTarif
		}
		item = append(item, ItemKlaim{Kode: kode, Qty: q})
	}
	berkas := map[string]bool{}
	for _, b := range in.Berkas {
		sah := false
		for _, m := range BerkasManual {
			sah = sah || m.Kode == b
		}
		if !sah {
			return ErrPilihan
		}
		berkas[b] = true
	}
	return s.editKlaim(ctx, rawatID, unit, oleh, "UPDATE klaim rawat inap", func(r Rawat, k *Klaim, _ time.Time) error {
		k.NoSEP, k.NilaiKlaim, k.Item, k.Berkas, k.Catatan, k.Oleh = sep, nilai, item, berkas, potong(in.Catatan, maksTeks), nama
		return nil
	})
}

// TandaiSiapKlaim mengunci berkas klaim setelah semua butir lengkap; ttd nil bila tanpa PIN (uji unit).
func (s *Store) TandaiSiapKlaim(ctx context.Context, rawatID, unit string, ttd *TTD, nama string, oleh audit.Pelaku) error {
	return s.editKlaim(ctx, rawatID, unit, oleh, "SIGN klaim rawat inap siap", func(r Rawat, k *Klaim, now time.Time) error {
		if !Lengkap(s.DaftarBerkas(r, *k), *k) {
			return ErrKlaimBelumLengkap
		}
		k.Siap, k.SiapAt, k.Oleh = true, now, nama
		if ttd != nil {
			t := *ttd
			t.Waktu = now
			t.Sidik = sidik(struct {
				K Klaim
				R string
			}{*k, r.ID})
			k.SiapOleh = &t
		}
		return nil
	})
}

// Meterai menyatakan nilai klaim di atas batas meterai kuitansi kolektif.
func Meterai(nilai int) bool { return nilai > batasMeterai }
