package apotek

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Mutasi adalah satu perubahan stok (append-only): keluar resep, masuk, koreksi opname, atau keluar kedaluwarsa.
type Mutasi struct {
	Unit       string
	Waktu      time.Time
	KFA, Nama  string
	Batch      string
	Jumlah     int // positif masuk, negatif keluar
	Jenis      string
	Oleh       string
	Keterangan string
	VID        string
}

// Jenis mutasi.
const (
	JenisKeluarResep = "KELUAR_RESEP"
	JenisMasuk       = "MASUK"
	JenisKoreksi     = "KOREKSI"
	JenisKeluarED    = "KELUAR_ED"
	JenisPindah      = "PINDAH" // perpindahan antarlokasi di dalam Puskesmas (pasangan keluar dan masuk)
	// JenisMasukRetur: obat layak kembali ke batch asal lewat retur rawat inap (retur.go). Mengurangi pemakaian bersih LPLPO.
)

// SumberPenerimaan adalah asal obat yang diterima.
var SumberPenerimaan = []string{"GFK Kabupaten", "Hibah/program", "Pengadaan BLUD", "Lainnya"}

// Galat pengelolaan stok yang boleh ditampilkan.
var (
	ErrBatchFormat   = errors.New("nomor batch 1–30 karakter: huruf, angka, titik, garis miring, atau tanda hubung")
	ErrEDLewat       = errors.New("tanggal kedaluwarsa sudah lewat; obat kedaluwarsa tidak boleh diterima")
	ErrEDBeda        = errors.New("batch ini sudah tercatat dengan tanggal kedaluwarsa berbeda; periksa kembali nomor batch dan ED")
	ErrJumlahTerima  = errors.New("jumlah diterima harus 1 sampai 100.000")
	ErrSumber        = errors.New("pilih sumber penerimaan")
	ErrObat          = errors.New("pilih obat dari katalog")
	ErrAlasan        = errors.New("tulis alasan minimal 5 huruf")
	ErrJumlahFisik   = errors.New("jumlah fisik harus 0 sampai 100.000")
	ErrTanpaUbah     = errors.New("jumlah fisik sama dengan stok tercatat; tidak ada yang diubah")
	ErrBatchTidak    = errors.New("batch tidak ditemukan di Puskesmas ini")
	ErrBelumED       = errors.New("batch belum kedaluwarsa; gunakan koreksi stok opname bila jumlahnya tidak sesuai")
	ErrBatchNamaBeda = errors.New("nomor batch sudah dipakai obat lain tanpa kode KFA; isi kode KFA atau bedakan nomor batch")
	ErrNamaObat      = errors.New("nama obat 1–150 karakter wajib diisi")
	ErrKFAFormat     = errors.New("kode KFA tidak ada di katalog resmi; kosongkan bila perlu konfirmasi")
	ErrBatchBentrok  = errors.New("kombinasi kode KFA dan nomor batch sudah dipakai baris stok lain")
	ErrEditKosong    = errors.New("tidak ada perubahan pada nama obat, kode KFA, maupun jumlah")
	ErrJenisKoreksi  = errors.New("pilih jenis koreksi stok yang sah")
	ErrEDFormat      = errors.New("isi tanggal kedaluwarsa dengan format YYYY-MM-DD")
	ErrBatasJumlah   = errors.New("jumlah stok melebihi batas yang diizinkan (maks. 1.000.000)")
)

var reBatch = regexp.MustCompile(`^[A-Z0-9][A-Z0-9./-]{0,29}$`)

// PenerimaanStok adalah isian penerimaan obat.
type PenerimaanStok struct {
	Unit, KFA, Nama string
	Batch           string
	ED              time.Time
	Jumlah          int
	Sumber, Dokumen string
	OlehNama        string
	// IzinkanTanpaKFA: dipakai impor Excel longgar agar obat yang belum punya kode KFA resmi tetap masuk
	// dengan kode kosong dan ditandai "perlu konfirmasi".
	IzinkanTanpaKFA bool
}

func (s *Store) catatMutasi(m Mutasi) {
	s.mutasi = append(s.mutasi, m)
	if len(s.mutasi) > 5000 {
		s.mutasi = s.mutasi[len(s.mutasi)-5000:]
	}
}

func (s *Store) batch(unit string, id int64) *Batch {
	for _, b := range s.stok[unit] {
		if b.ID == id {
			return b
		}
	}
	return nil
}

// Terima mencatat obat yang diterima. Batch yang sama (obat dan nomor batch) ditambah jumlahnya; ED wajib sama.
func (s *Store) Terima(ctx context.Context, q PenerimaanStok, oleh audit.Pelaku) (Batch, error) {
	q.Batch = strings.ToUpper(strings.TrimSpace(q.Batch))
	q.Dokumen = strings.TrimSpace(q.Dokumen)
	q.Nama = strings.Join(strings.Fields(q.Nama), " ")
	q.KFA = strings.TrimSpace(q.KFA)
	switch {
	case q.Nama == "" || (!q.IzinkanTanpaKFA && q.KFA == ""):
		return Batch{}, ErrObat
	case !reBatch.MatchString(q.Batch):
		return Batch{}, ErrBatchFormat
	case q.ED.IsZero() || hariKe(q.ED) < hariKe(s.Now()):
		return Batch{}, ErrEDLewat
	case q.Jumlah < 1 || q.Jumlah > 100_000:
		return Batch{}, ErrJumlahTerima
	}
	if utf8.RuneCountInString(q.Nama) > 150 {
		q.Nama = string([]rune(q.Nama)[:150])
	}
	sah := false
	for _, x := range SumberPenerimaan {
		sah = sah || x == q.Sumber
	}
	if !sah {
		return Batch{}, ErrSumber
	}
	if utf8.RuneCountInString(q.Dokumen) > 40 {
		q.Dokumen = string([]rune(q.Dokumen)[:40])
	}
	ket := q.Sumber
	if q.Dokumen != "" {
		ket += " · dok. " + q.Dokumen
	}
	y, m, d := q.ED.Date()
	q.ED = time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	s.mu.Lock()
	defer s.mu.Unlock()
	var ada *Batch
	for _, b := range s.stok[q.Unit] {
		if b.KFA == q.KFA && b.Batch == q.Batch && b.Lokasi == LokasiApotek {
			ada = b
		}
	}
	if ada != nil && q.KFA == "" && !strings.EqualFold(ada.Nama, q.Nama) {
		return Batch{}, ErrBatchNamaBeda
	}
	if ada != nil && hariKe(ada.ED) != hariKe(q.ED) {
		return Batch{}, ErrEDBeda
	}
	if ada != nil {
		if _, err := jmlCek(ada.Jumlah + q.Jumlah); err != nil {
			return Batch{}, err
		}
	}
	b := Batch{Unit: q.Unit, KFA: q.KFA, Nama: q.Nama, Batch: q.Batch, ED: q.ED, Jumlah: q.Jumlah}
	if s.simpan != nil {
		id, err := s.simpan.Terima(ctx, b, ket, q.OlehNama)
		if err != nil {
			return Batch{}, fmt.Errorf("simpan penerimaan: %w", err)
		}
		b.ID = id
	} else if ada != nil {
		b.ID = ada.ID
	} else {
		s.nextID++
		b.ID = s.nextID
	}
	if ada != nil {
		ada.Jumlah += q.Jumlah
		b = *ada
	} else {
		cp := b
		s.stok[q.Unit] = append(s.stok[q.Unit], &cp)
	}
	s.catatMutasi(Mutasi{Unit: b.Unit, Waktu: s.Now(), KFA: b.KFA, Nama: b.Nama, Batch: b.Batch, Jumlah: q.Jumlah, Jenis: JenisMasuk, Oleh: q.OlehNama, Keterangan: ket})
	s.rj.Lk.Catat(oleh, "CREATE penerimaan obat", fmt.Sprintf("%s %s +%d", b.KFA, b.Batch, q.Jumlah))
	return b, nil
}

// Koreksi menyetel jumlah satu batch ke jumlah fisik hasil stok opname (jenis KOREKSI), atau ke 0 untuk batch
// kedaluwarsa yang dikeluarkan (jenis KELUAR_ED). Alasan wajib dan selisihnya tercatat sebagai mutasi.
func (s *Store) Koreksi(ctx context.Context, unit string, id int64, fisik int, jenis, alasan, olehNama string, oleh audit.Pelaku) error {
	alasan = strings.Join(strings.Fields(alasan), " ")
	if utf8.RuneCountInString(alasan) < 5 {
		return ErrAlasan
	}
	if utf8.RuneCountInString(alasan) > 200 {
		alasan = string([]rune(alasan)[:200])
	}
	if fisik < 0 || fisik > 100_000 {
		return ErrJumlahFisik
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.batch(unit, id)
	if b == nil || strings.HasPrefix(b.Lokasi, "kirim:") {
		return ErrBatchTidak
	}
	switch jenis {
	case JenisKeluarED:
		if !b.Kedaluwarsa(s.Now()) {
			return ErrBelumED
		}
		fisik = 0
	case JenisKoreksi:
	default:
		return ErrJenisKoreksi
	}
	selisih := fisik - b.Jumlah
	if selisih == 0 {
		return ErrTanpaUbah
	}
	if s.simpan != nil {
		if err := s.simpan.Koreksi(ctx, unit, id, b.Jumlah, fisik, jenis, alasan, olehNama); err != nil {
			return fmt.Errorf("simpan koreksi: %w", err)
		}
	}
	b.Jumlah = fisik
	s.catatMutasi(Mutasi{Unit: b.Unit, Waktu: s.Now(), KFA: b.KFA, Nama: b.Nama, Batch: b.Batch, Jumlah: selisih, Jenis: jenis, Oleh: olehNama, Keterangan: alasan})
	s.rj.Lk.Catat(oleh, "UPDATE stok obat "+jenis, fmt.Sprintf("%s %s %+d", b.KFA, b.Batch, selisih))
	return nil
}

// EditCepat memperbarui nama obat, kode KFA (boleh kosong bila perlu konfirmasi; bila diisi harus ada di katalog resmi),
// dan jumlah fisik satu batch. Perubahan jumlah dicatat sebagai mutasi KOREKSI.
func (s *Store) EditCepat(ctx context.Context, unit string, id int64, nama, kfa string, fisik int, alasan, olehNama string, oleh audit.Pelaku) error {
	nama = strings.Join(strings.Fields(nama), " ")
	kfa = strings.TrimSpace(kfa)
	alasan = strings.Join(strings.Fields(alasan), " ")
	if nama == "" || utf8.RuneCountInString(nama) > 150 {
		return ErrNamaObat
	}
	if kfa != "" {
		if _, ok := s.rj.Cat.Obat(kfa); !ok {
			return ErrKFAFormat
		}
	}
	if fisik < 0 || fisik > 100_000 {
		return ErrJumlahFisik
	}
	if utf8.RuneCountInString(alasan) > 200 {
		alasan = string([]rune(alasan)[:200])
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.batch(unit, id)
	if b == nil || b.Lokasi != LokasiApotek {
		return ErrBatchTidak
	}
	if b.Nama == nama && b.KFA == kfa && b.Jumlah == fisik {
		return ErrEditKosong
	}
	for _, x := range s.stok[unit] {
		if x.ID != id && x.Lokasi == b.Lokasi && x.KFA == kfa && x.Batch == b.Batch {
			return ErrBatchBentrok
		}
	}
	selisih := fisik - b.Jumlah
	if selisih != 0 && utf8.RuneCountInString(alasan) < 5 {
		return ErrAlasan
	}
	if alasan == "" {
		alasan = "Edit cepat identitas obat"
	}
	if s.simpan != nil {
		if err := s.simpan.EditCepat(ctx, unit, id, nama, kfa, b.Jumlah, fisik, alasan, olehNama); err != nil {
			return fmt.Errorf("simpan edit cepat: %w", err)
		}
	}
	b.Nama, b.KFA, b.Jumlah = nama, kfa, fisik
	if selisih != 0 {
		s.catatMutasi(Mutasi{Unit: b.Unit, Waktu: s.Now(), KFA: b.KFA, Nama: b.Nama, Batch: b.Batch, Jumlah: selisih, Jenis: JenisKoreksi, Oleh: olehNama, Keterangan: alasan})
	}
	kfaLog := b.KFA
	if kfaLog == "" {
		kfaLog = "tanpa-kfa"
	}
	s.rj.Lk.Catat(oleh, "UPDATE edit cepat stok", fmt.Sprintf("%s %s %+d", kfaLog, b.Batch, selisih))
	return nil
}

// Mutasi mengembalikan mutasi terbaru Puskesmas (paling baru lebih dulu), dari database bila tersambung.
func (s *Store) Mutasi(ctx context.Context, unit string, batas int) ([]Mutasi, error) {
	s.mu.Lock()
	p := s.simpan
	var out []Mutasi
	if p == nil {
		for i := len(s.mutasi) - 1; i >= 0 && len(out) < batas; i-- {
			if s.mutasi[i].Unit == unit {
				out = append(out, s.mutasi[i])
			}
		}
	}
	s.mu.Unlock()
	if p == nil {
		return out, nil
	}
	m, err := p.MutasiTerbaru(ctx, unit, s.Now().AddDate(0, -3, 0), batas)
	if err != nil {
		return nil, fmt.Errorf("baca mutasi: %w", err)
	}
	return m, nil
}
