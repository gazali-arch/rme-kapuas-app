package apotek

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// SBBK (Surat Bukti Barang Keluar, PRD 3.4): obat keluar dari GFK Kabupaten dan langsung menambah stok Apotek
// Puskesmas tujuan. Pemotongan stok GFK memakai FEFO dan berlangsung dalam satu transaksi dengan penambahan stok
// Puskesmas. SBBK tidak memuat data pasien.

// UnitGFK adalah ID unit stok Gudang Farmasi Kabupaten.
const UnitGFK = "gfk-kapuas"

// JenisKeluarSBBK adalah mutasi keluar dari GFK karena SBBK.
const JenisKeluarSBBK = "KELUAR_SBBK"

// Galat SBBK yang boleh ditampilkan.
var (
	ErrSBBKTujuan = errors.New("pilih Puskesmas tujuan")
	ErrSBBKKosong = errors.New("isi jumlah minimal satu obat")
	ErrSBBKJumlah = errors.New("jumlah tiap obat harus 1 sampai 100.000")
	ErrSBBKStok   = errors.New("stok GFK tidak cukup")
)

// ItemSBBK adalah satu batch yang dikirim.
type ItemSBBK struct {
	KFA      string    `json:"kfa"`
	Nama     string    `json:"nama"`
	Batch    string    `json:"batch"`
	ED       time.Time `json:"ed"`
	Jumlah   int       `json:"jumlah"`
	SumberID int64     `json:"sumber_id"`
}

// SBBK adalah satu surat bukti barang keluar.
type SBBK struct {
	Nomor, Asal, Tujuan, Oleh string
	Waktu                     time.Time
	Item                      []ItemSBBK
}

// Total menjumlahkan satuan seluruh item.
func (b SBBK) Total() int {
	n := 0
	for _, i := range b.Item {
		n += i.Jumlah
	}
	return n
}

// PermintaanSBBK adalah isian pembuatan SBBK: jumlah per obat (kode KFA).
type PermintaanSBBK struct {
	Asal, Tujuan string
	Jumlah       map[string]int
	OlehNama     string
}

// Katalog mengembalikan katalog obat yang dipakai Store (untuk formulir penerimaan dan pencarian obat).
func (s *Store) Katalog() *rajal.Catalog { return s.rj.Cat }

func salinSBBK(x SBBK) SBBK {
	x.Item = append([]ItemSBBK(nil), x.Item...)
	return x
}

// SBBKTerbaru mengembalikan SBBK yang dimuat di memori (terbaru lebih dulu). Bila tujuan tidak kosong, hanya SBBK
// ke Puskesmas itu.
func (s *Store) SBBKTerbaru(tujuan string, batas int) []SBBK {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []SBBK
	for i := len(s.sbbk) - 1; i >= 0 && len(out) < batas; i-- {
		if tujuan == "" || s.sbbk[i].Tujuan == tujuan {
			out = append(out, salinSBBK(*s.sbbk[i]))
		}
	}
	return out
}

// SBBKByNomor mengembalikan satu SBBK menurut nomornya. Bila tidak ada di memori (misalnya lebih dari 90 hari
// setelah server dimulai ulang) dan PostgreSQL tersambung, fallback membaca langsung dari database.
func (s *Store) SBBKByNomor(nomor string) (SBBK, bool) {
	if nomor == "" {
		return SBBK{}, false
	}
	s.mu.Lock()
	for _, x := range s.sbbk {
		if x.Nomor == nomor {
			s.mu.Unlock()
			return salinSBBK(*x), true
		}
	}
	pg := s.simpan
	s.mu.Unlock()
	if pg == nil {
		return SBBK{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	x, ok, err := pg.SBBKByNomor(ctx, nomor)
	if err != nil {
		log.Printf("apotek: fallback SBBKByNomor %q: %v", nomor, err) // #nosec G706 -- nilai dikutip (%q)
		return SBBK{}, false
	}
	if !ok {
		return SBBK{}, false
	}
	return salinSBBK(x), true
}

// KirimSBBK memotong stok Apotek GFK (FEFO, batch kedaluwarsa tidak dipakai) dan menambah stok Apotek Puskesmas
// tujuan. Semua perubahan tersimpan bersama atau tidak sama sekali.
func (s *Store) KirimSBBK(ctx context.Context, q PermintaanSBBK, oleh audit.Pelaku) (SBBK, error) {
	tujuanAda := false
	for _, u := range s.rj.Lk.Units {
		tujuanAda = tujuanAda || u.ID == q.Tujuan
	}
	if !tujuanAda || q.Tujuan == q.Asal {
		return SBBK{}, ErrSBBKTujuan
	}
	kfa := make([]string, 0, len(q.Jumlah))
	for k, n := range q.Jumlah {
		if n == 0 {
			continue
		}
		if strings.TrimSpace(k) == "" {
			return SBBK{}, ErrObat
		}
		if n < 0 || n > 100_000 {
			return SBBK{}, ErrSBBKJumlah
		}
		kfa = append(kfa, k)
	}
	if len(kfa) == 0 {
		return SBBK{}, ErrSBBKKosong
	}
	sort.Strings(kfa)

	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.Now().Truncate(time.Microsecond)
	asal := s.salinStok(q.Asal, LokasiApotek)
	sb := SBBK{Asal: q.Asal, Tujuan: q.Tujuan, Waktu: now, Oleh: q.OlehNama}
	for _, k := range kfa {
		alok, kurang := FEFO(asal, k, q.Jumlah[k], now)
		nama := k
		for _, b := range asal {
			if b.KFA == k {
				nama = b.Nama
			}
		}
		if kurang > 0 {
			return SBBK{}, fmt.Errorf("%w: %s kurang %d", ErrSBBKStok, nama, kurang)
		}
		for _, a := range alok {
			it := ItemSBBK{KFA: k, Nama: nama, Batch: a.Batch, ED: a.ED, Jumlah: a.Jumlah, SumberID: a.BatchID}
			for _, t := range s.stok[q.Tujuan] {
				if t.Lokasi == LokasiApotek && t.KFA == k && t.Batch == a.Batch && hariKe(t.ED) != hariKe(a.ED) {
					return SBBK{}, ErrEDBeda
				}
			}
			sb.Item = append(sb.Item, it)
		}
	}

	tujuanID := make([]int64, len(sb.Item))
	if s.simpan != nil {
		nomor, ids, err := s.simpan.KirimSBBK(ctx, sb)
		if err != nil {
			return SBBK{}, fmt.Errorf("simpan SBBK: %w", err)
		}
		sb.Nomor, tujuanID = nomor, ids
	} else {
		tahun := now.In(loket.WIB).Year()
		s.sbbkUrut[tahun]++
		sb.Nomor = nomorSBBK(tahun, s.sbbkUrut[tahun])
	}
	ket := "SBBK " + sb.Nomor
	for i, it := range sb.Item {
		if b := s.batch(q.Asal, it.SumberID); b != nil {
			b.Jumlah -= it.Jumlah
		}
		s.catatMutasi(Mutasi{Unit: q.Asal, Waktu: now, KFA: it.KFA, Nama: it.Nama, Batch: it.Batch, Jumlah: -it.Jumlah, Jenis: JenisKeluarSBBK, Oleh: q.OlehNama, Keterangan: ket + " ke " + q.Tujuan})
		var ada *Batch
		for _, t := range s.stok[q.Tujuan] {
			if t.Lokasi == LokasiApotek && t.KFA == it.KFA && t.Batch == it.Batch {
				ada = t
			}
		}
		if ada != nil {
			ada.Jumlah += it.Jumlah
		} else {
			id := tujuanID[i]
			if s.simpan == nil {
				s.nextID++
				id = s.nextID
			}
			s.stok[q.Tujuan] = append(s.stok[q.Tujuan], &Batch{ID: id, Unit: q.Tujuan, KFA: it.KFA, Nama: it.Nama, Batch: it.Batch, ED: it.ED, Jumlah: it.Jumlah})
		}
		s.catatMutasi(Mutasi{Unit: q.Tujuan, Waktu: now, KFA: it.KFA, Nama: it.Nama, Batch: it.Batch, Jumlah: it.Jumlah, Jenis: JenisMasuk, Oleh: q.OlehNama, Keterangan: ket + " dari " + q.Asal})
	}
	cp := salinSBBK(sb)
	s.sbbk = append(s.sbbk, &cp)
	s.rj.Lk.Catat(oleh, "CREATE SBBK", fmt.Sprintf("%s ke %s %d satuan", sb.Nomor, q.Tujuan, sb.Total()))
	return salinSBBK(sb), nil
}

func nomorSBBK(tahun, urut int) string { return fmt.Sprintf("SBBK/GFK/%d/%04d", tahun, urut) }

// KirimSBBK menyimpan SBBK dalam satu transaksi: kunci nomor, potong stok asal, tambah stok tujuan, catat mutasi, dan
// simpan surat. Mengembalikan nomor dan ID batch tujuan untuk tiap item.
func (pg *Postgres) KirimSBBK(ctx context.Context, sb SBBK) (string, []int64, error) {
	nomor, ids, err := pg.kirimSBBK(ctx, sb)
	return nomor, ids, galatKebuntuan(err)
}

func (pg *Postgres) kirimSBBK(ctx context.Context, sb SBBK) (string, []int64, error) {
	tx, err := pg.Pool.Begin(ctx)
	if err != nil {
		return "", nil, fmt.Errorf("mulai transaksi: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := kueri.New(tx)
	if err := q.KunciNomorSBBK(ctx); err != nil {
		return "", nil, fmt.Errorf("kunci nomor SBBK: %w", err)
	}
	// Batch Puskesmas tujuan yang sudah ada dikunci menurut urutan baku (ED lalu ID), sama dengan penyerahan dan penerimaan retur.
	if err := kunciBatchTujuan(ctx, q, sb.Tujuan, sb.Item); err != nil {
		return "", nil, err
	}
	tahun := sb.Waktu.In(loket.WIB).Year()
	urut, err := q.NomorSBBKBerikut(ctx, int32(tahun)) // #nosec G115 -- tahun kalender
	if err != nil {
		return "", nil, fmt.Errorf("nomor SBBK: %w", err)
	}
	nomor := nomorSBBK(tahun, int(urut))
	ket := "SBBK " + nomor
	ids := make([]int64, len(sb.Item))
	for i, it := range sb.Item {
		j, err := jmlCek(it.Jumlah)
		if err != nil {
			return "", nil, err
		}
		src, err := q.CariBatchObat(ctx, kueri.CariBatchObatParams{FacilityID: sb.Asal, Lokasi: LokasiApotek, KfaKode: it.KFA, Batch: it.Batch})
		if err != nil || src.ID != it.SumberID {
			return "", nil, ErrStokBerubah
		}
		if _, err := q.KurangiStokObat(ctx, kueri.KurangiStokObatParams{Jumlah: j, ID: src.ID, FacilityID: sb.Asal, Lokasi: LokasiApotek}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return "", nil, ErrStokBerubah
			}
			return "", nil, fmt.Errorf("potong stok GFK: %w", err)
		}
		keluar := ket + " ke " + sb.Tujuan
		if err := q.CatatMutasiStok(ctx, kueri.CatatMutasiStokParams{StokID: src.ID, FacilityID: sb.Asal, Jumlah: -j, Jenis: JenisKeluarSBBK, Oleh: sb.Oleh, Keterangan: &keluar}); err != nil {
			return "", nil, fmt.Errorf("catat mutasi keluar: %w", err)
		}
		dst, err := q.CariBatchObat(ctx, kueri.CariBatchObatParams{FacilityID: sb.Tujuan, Lokasi: LokasiApotek, KfaKode: it.KFA, Batch: it.Batch})
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			if ids[i], err = q.TambahStokObat(ctx, kueri.TambahStokObatParams{FacilityID: sb.Tujuan, KfaKode: it.KFA, Nama: it.Nama, Batch: it.Batch, Ed: it.ED, Jumlah: j, Lokasi: LokasiApotek}); err != nil {
				return "", nil, fmt.Errorf("tambah stok tujuan: %w", err)
			}
		case err != nil:
			return "", nil, fmt.Errorf("cari batch tujuan: %w", err)
		default:
			if hariKe(dst.Ed) != hariKe(it.ED) {
				return "", nil, ErrEDBeda
			}
			if _, err := jmlCek(int(dst.Jumlah) + it.Jumlah); err != nil {
				return "", nil, err
			}
			ids[i] = dst.ID
			if _, err := q.TambahJumlahStok(ctx, kueri.TambahJumlahStokParams{Tambah: j, ID: dst.ID, FacilityID: sb.Tujuan}); err != nil {
				return "", nil, fmt.Errorf("tambah jumlah stok tujuan: %w", err)
			}
		}
		masuk := ket + " dari " + sb.Asal
		if err := q.CatatMutasiStok(ctx, kueri.CatatMutasiStokParams{StokID: ids[i], FacilityID: sb.Tujuan, Jumlah: j, Jenis: JenisMasuk, Oleh: sb.Oleh, Keterangan: &masuk}); err != nil {
			return "", nil, fmt.Errorf("catat mutasi masuk: %w", err)
		}
	}
	isi, err := json.Marshal(sb.Item)
	if err != nil {
		return "", nil, fmt.Errorf("kodekan item SBBK: %w", err)
	}
	if err := q.SimpanSBBK(ctx, kueri.SimpanSBBKParams{Nomor: nomor, Tahun: int32(tahun), Urut: urut, Asal: sb.Asal, Tujuan: sb.Tujuan, DibuatAt: sb.Waktu, Oleh: sb.Oleh, Item: isi}); err != nil { // #nosec G115 -- tahun kalender
		return "", nil, fmt.Errorf("simpan SBBK: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", nil, fmt.Errorf("simpan SBBK: %w", err)
	}
	return nomor, ids, nil
}

// MuatSBBK memuat SBBK sejak waktu tertentu (terlama lebih dulu).
func (pg *Postgres) MuatSBBK(ctx context.Context, sejak time.Time) ([]SBBK, error) {
	rows, err := kueri.New(pg.Pool).SBBKSejak(ctx, sejak)
	if err != nil {
		return nil, fmt.Errorf("muat SBBK: %w", err)
	}
	out := make([]SBBK, 0, len(rows))
	for i := len(rows) - 1; i >= 0; i-- {
		r := rows[i]
		x := SBBK{Nomor: r.Nomor, Asal: r.Asal, Tujuan: r.Tujuan, Waktu: r.DibuatAt, Oleh: r.Oleh}
		if err := json.Unmarshal(r.Item, &x.Item); err != nil {
			return nil, fmt.Errorf("baca item SBBK %s: %w", r.Nomor, err)
		}
		out = append(out, x)
	}
	return out, nil
}

// SBBKByNomor membaca satu SBBK langsung dari PostgreSQL (termasuk yang lebih lama dari jendela muat 90 hari).
func (pg *Postgres) SBBKByNomor(ctx context.Context, nomor string) (SBBK, bool, error) {
	r, err := kueri.New(pg.Pool).SBBKByNomor(ctx, nomor)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SBBK{}, false, nil
		}
		return SBBK{}, false, fmt.Errorf("cari SBBK %s: %w", nomor, err)
	}
	x := SBBK{Nomor: r.Nomor, Asal: r.Asal, Tujuan: r.Tujuan, Waktu: r.DibuatAt, Oleh: r.Oleh}
	if err := json.Unmarshal(r.Item, &x.Item); err != nil {
		return SBBK{}, false, fmt.Errorf("baca item SBBK %s: %w", r.Nomor, err)
	}
	return x, true, nil
}
