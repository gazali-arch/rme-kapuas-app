package apotek

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// Galat koreksi/pembatalan SBBK yang aman ditampilkan.
var (
	ErrSBBKTidak          = errors.New("SBBK tidak ditemukan")
	ErrSBBKSudahDikoreksi = errors.New("SBBK ini sudah pernah dikoreksi dan dibatalkan")
	ErrSBBKKoreksiStok    = errors.New("stok Apotek Puskesmas tujuan sudah berkurang sehingga SBBK tidak dapat dibatalkan penuh; sesuaikan lewat koreksi stok opname")
)

// SBBKKoreksi adalah dokumen jurnal balik (append-only) yang membatalkan satu SBBK tanpa menghapus data.
type SBBKKoreksi struct {
	Nomor     string
	SBBKNomor string
	Asal      string
	Tujuan    string
	Alasan    string
	Oleh      string
	Waktu     time.Time
	Item      []ItemSBBK
}

// Total menjumlahkan seluruh satuan item yang dikembalikan.
func (k SBBKKoreksi) Total() int {
	n := 0
	for _, it := range k.Item {
		n += it.Jumlah
	}
	return n
}

func salinSBBKKoreksi(x SBBKKoreksi) SBBKKoreksi {
	x.Item = append([]ItemSBBK(nil), x.Item...)
	return x
}

func nomorSBBKKoreksi(tahun, urut int) string {
	return fmt.Sprintf("SBBK-KOR/GFK/%d/%04d", tahun, urut)
}

// SBBKKoreksiBySBBK mengembalikan catatan koreksi untuk satu nomor SBBK (dengan fallback DB bila tersedia).
func (s *Store) SBBKKoreksiBySBBK(nomorSBBK string) (SBBKKoreksi, bool) {
	if nomorSBBK == "" {
		return SBBKKoreksi{}, false
	}
	s.mu.Lock()
	if x, ok := s.sbbkKoreksi[nomorSBBK]; ok {
		s.mu.Unlock()
		return salinSBBKKoreksi(*x), true
	}
	pg := s.simpan
	s.mu.Unlock()
	if pg == nil {
		return SBBKKoreksi{}, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	x, ok, err := pg.SBBKKoreksiBySBBK(ctx, nomorSBBK)
	if err != nil {
		log.Printf("apotek: fallback SBBKKoreksiBySBBK %q: %v", nomorSBBK, err) // #nosec G706 -- nilai dikutip (%q)
		return SBBKKoreksi{}, false
	}
	if !ok {
		return SBBKKoreksi{}, false
	}
	return salinSBBKKoreksi(x), true
}

// ErrRegistriSBBK: koreksi ditolak karena registri verifikasi QR tidak dapat diperbarui. Aman diulang.
var ErrRegistriSBBK = errors.New("SBBK belum dikoreksi karena registri verifikasi QR tidak dapat diperbarui; coba lagi")

// PemberitahuSBBKDikoreksi menandai QR SBBK DIBATALKAN di registri verifikasi, dipanggil sebelum koreksi disimpan dan di
// bawah kunci Store (hanya boleh menyentuh registri, bukan Store ini).
type PemberitahuSBBKDikoreksi func(ctx context.Context, nomorSBBK, unitAsal string, waktu time.Time) error

// SetSBBKDikoreksi memasang PemberitahuSBBKDikoreksi. Dipanggil sekali saat server mulai.
func (s *Store) SetSBBKDikoreksi(f PemberitahuSBBKDikoreksi) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sbbkDikoreksi = f
}

// SBBKKoreksiDiMemori mengecek apakah satu SBBK sudah dikoreksi dari cache memori (tanpa memicu kueri DB N+1 pada daftar).
func (s *Store) SBBKKoreksiDiMemori(nomorSBBK string) bool {
	if nomorSBBK == "" {
		return false
	}
	s.mu.Lock()
	_, ok := s.sbbkKoreksi[nomorSBBK]
	s.mu.Unlock()
	return ok
}

// KoreksiSBBK membatalkan satu SBBK dengan membuat dokumen SBBK koreksi (jurnal balik):
// stok Apotek Puskesmas tujuan dipotong kembali dan stok GFK dipulihkan dalam satu transaksi atomik.
func (s *Store) KoreksiSBBK(ctx context.Context, nomorSBBK, alasan, olehNama string, oleh audit.Pelaku) (SBBKKoreksi, error) {
	nomorSBBK = strings.TrimSpace(nomorSBBK)
	alasan = strings.Join(strings.Fields(alasan), " ")
	if utf8.RuneCountInString(alasan) < 5 {
		return SBBKKoreksi{}, ErrAlasan
	}
	if utf8.RuneCountInString(alasan) > 200 {
		alasan = string([]rune(alasan)[:200])
	}
	// Cari SBBK di luar s.mu agar tidak deadlock bila fallback DB dipanggil.
	sb, ok := s.SBBKByNomor(nomorSBBK)
	if !ok {
		return SBBKKoreksi{}, ErrSBBKTidak
	}
	if len(sb.Item) == 0 {
		return SBBKKoreksi{}, ErrSBBKKosong
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sbbkKoreksi == nil {
		s.sbbkKoreksi = map[string]*SBBKKoreksi{}
	}
	if s.sbbkKorUrut == nil {
		s.sbbkKorUrut = map[int]int{}
	}
	if _, sudah := s.sbbkKoreksi[sb.Nomor]; sudah {
		return SBBKKoreksi{}, ErrSBBKSudahDikoreksi
	}

	// Simulasi kecukupan stok tujuan dan kesesuaian ED di GFK serta antar-item duplikat sebelum mutasi apa pun.
	type kunciBatch struct{ kfa, batch string }
	kebutuhanTujuan := map[kunciBatch]int{}
	edPerBatch := map[kunciBatch]int{}
	for _, it := range sb.Item {
		k := kunciBatch{kfa: it.KFA, batch: it.Batch}
		hari := hariKe(it.ED)
		if edAda, ok := edPerBatch[k]; ok && edAda != hari {
			return SBBKKoreksi{}, ErrEDBeda
		}
		edPerBatch[k] = hari
		kebutuhanTujuan[k] += it.Jumlah
		for _, g := range s.stok[sb.Asal] {
			if g.Lokasi == LokasiApotek && g.KFA == it.KFA && g.Batch == it.Batch && hariKe(g.ED) != hari {
				return SBBKKoreksi{}, ErrEDBeda
			}
		}
	}
	for k, butuh := range kebutuhanTujuan {
		b := s.cariBatch(sb.Tujuan, LokasiApotek, k.kfa, k.batch)
		if b == nil || b.Jumlah < butuh {
			return SBBKKoreksi{}, ErrSBBKKoreksiStok
		}
	}

	now := s.Now().Truncate(time.Microsecond)
	kor := SBBKKoreksi{
		SBBKNomor: sb.Nomor,
		Asal:      sb.Asal,
		Tujuan:    sb.Tujuan,
		Alasan:    alasan,
		Oleh:      olehNama,
		Waktu:     now,
		Item:      append([]ItemSBBK(nil), sb.Item...),
	}

	// Registri QR ditandai lebih dulu, sebelum koreksi disimpan: bila registri gagal, koreksi ditolak (gagal-tertutup)
	// sehingga SBBK yang dibatalkan tidak pernah terverifikasi sebagai sah. Bila penyimpanan sesudahnya gagal, registri
	// sudah DIBATALKAN dan koreksi diulang oleh petugas (UbahStatus idempoten).
	if s.sbbkDikoreksi != nil {
		cx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := s.sbbkDikoreksi(cx, sb.Nomor, sb.Asal, now)
		cancel()
		if err != nil {
			log.Printf("registri QR: SBBK %s tidak dapat ditandai dikoreksi: %v", sb.Nomor, err)
			return SBBKKoreksi{}, ErrRegistriSBBK
		}
	}

	asalIDs := make([]int64, len(kor.Item))
	if s.simpan != nil {
		nomor, ids, err := s.simpan.KoreksiSBBK(ctx, salinSBBKKoreksi(kor))
		if err != nil {
			return SBBKKoreksi{}, fmt.Errorf("simpan SBBK koreksi: %w", err)
		}
		kor.Nomor, asalIDs = nomor, ids
	} else {
		tahun := now.In(loket.WIB).Year()
		s.sbbkKorUrut[tahun]++
		kor.Nomor = nomorSBBKKoreksi(tahun, s.sbbkKorUrut[tahun])
	}

	ket := "Koreksi " + kor.Nomor + " batal " + sb.Nomor + " (" + alasan + ")"
	for i, it := range kor.Item {
		dst := s.cariBatch(sb.Tujuan, LokasiApotek, it.KFA, it.Batch)
		if dst != nil {
			dst.Jumlah -= it.Jumlah
		}
		s.catatMutasi(Mutasi{
			Unit: sb.Tujuan, Waktu: now, KFA: it.KFA, Nama: it.Nama, Batch: it.Batch,
			Jumlah: -it.Jumlah, Jenis: JenisKoreksi, Oleh: olehNama, Keterangan: ket,
		})
		gfk := s.cariBatch(sb.Asal, LokasiApotek, it.KFA, it.Batch)
		if gfk != nil {
			gfk.Jumlah += it.Jumlah
		} else {
			id := asalIDs[i]
			if s.simpan == nil {
				s.nextID++
				id = s.nextID
			}
			s.stok[sb.Asal] = append(s.stok[sb.Asal], &Batch{
				ID: id, Unit: sb.Asal, KFA: it.KFA, Nama: it.Nama, Batch: it.Batch, ED: it.ED, Jumlah: it.Jumlah,
			})
		}
		s.catatMutasi(Mutasi{
			Unit: sb.Asal, Waktu: now, KFA: it.KFA, Nama: it.Nama, Batch: it.Batch,
			Jumlah: it.Jumlah, Jenis: JenisKoreksi, Oleh: olehNama, Keterangan: ket,
		})
	}
	cp := salinSBBKKoreksi(kor)
	s.sbbkKoreksi[sb.Nomor] = &cp
	s.rj.Lk.Catat(oleh, "CREATE SBBK koreksi", fmt.Sprintf("%s batal %s %s %d satuan", kor.Nomor, sb.Nomor, sb.Tujuan, kor.Total()))
	return salinSBBKKoreksi(kor), nil
}

// KoreksiSBBK menyimpan jurnal balik SBBK dalam satu transaksi PostgreSQL atomik.
// Baris stok_obat dikunci berurutan asal (GFK) lalu tujuan (Puskesmas), selaras dengan KirimSBBK,
// untuk mencegah deadlock (40P01) saat keduanya berjalan bersamaan.
func (pg *Postgres) KoreksiSBBK(ctx context.Context, kor SBBKKoreksi) (string, []int64, error) {
	nomor, ids, err := pg.koreksiSBBK(ctx, kor)
	return nomor, ids, galatKebuntuan(err)
}

func (pg *Postgres) koreksiSBBK(ctx context.Context, kor SBBKKoreksi) (string, []int64, error) {
	tx, err := pg.Pool.Begin(ctx)
	if err != nil {
		return "", nil, fmt.Errorf("mulai transaksi: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := kueri.New(tx)
	if err := q.KunciNomorSBBKKoreksi(ctx); err != nil {
		return "", nil, fmt.Errorf("kunci nomor SBBK koreksi: %w", err)
	}
	// Batch Puskesmas tujuan dikunci menurut urutan baku (ED lalu ID), sama dengan penyerahan dan penerimaan retur.
	if err := kunciBatchTujuan(ctx, q, kor.Tujuan, kor.Item); err != nil {
		return "", nil, err
	}
	if _, err := q.SBBKKoreksiBySBBK(ctx, kor.SBBKNomor); err == nil {
		return "", nil, ErrSBBKSudahDikoreksi
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return "", nil, fmt.Errorf("cek SBBK koreksi: %w", err)
	}
	tahun := kor.Waktu.In(loket.WIB).Year()
	urut, err := q.NomorSBBKKoreksiBerikut(ctx, int32(tahun)) // #nosec G115 -- tahun kalender
	if err != nil {
		return "", nil, fmt.Errorf("nomor SBBK koreksi: %w", err)
	}
	nomor := nomorSBBKKoreksi(tahun, int(urut))
	ket := "Koreksi " + nomor + " batal " + kor.SBBKNomor + " (" + kor.Alasan + ")"
	asalIDs := make([]int64, len(kor.Item))
	for i, it := range kor.Item {
		j, err := jmlCek(it.Jumlah)
		if err != nil {
			return "", nil, err
		}
		negJ, err := jmlCek(-it.Jumlah)
		if err != nil {
			return "", nil, err
		}
		// Kunci batch asal (GFK) lebih dulu, lalu batch tujuan (Puskesmas) agar urutan kunci selaras dengan KirimSBBK.
		gfk, errGfk := q.CariBatchObat(ctx, kueri.CariBatchObatParams{FacilityID: kor.Asal, Lokasi: LokasiApotek, KfaKode: it.KFA, Batch: it.Batch})
		if errGfk != nil && !errors.Is(errGfk, pgx.ErrNoRows) {
			return "", nil, fmt.Errorf("cari batch GFK: %w", errGfk)
		}
		if errGfk == nil && hariKe(gfk.Ed) != hariKe(it.ED) {
			return "", nil, ErrEDBeda
		}
		dst, err := q.CariBatchObat(ctx, kueri.CariBatchObatParams{FacilityID: kor.Tujuan, Lokasi: LokasiApotek, KfaKode: it.KFA, Batch: it.Batch})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return "", nil, ErrSBBKKoreksiStok
			}
			return "", nil, fmt.Errorf("cari batch tujuan: %w", err)
		}
		if _, err := q.KurangiStokObat(ctx, kueri.KurangiStokObatParams{Jumlah: j, ID: dst.ID, FacilityID: kor.Tujuan, Lokasi: LokasiApotek}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return "", nil, ErrSBBKKoreksiStok
			}
			return "", nil, fmt.Errorf("potong stok tujuan: %w", err)
		}
		if err := q.CatatMutasiStok(ctx, kueri.CatatMutasiStokParams{StokID: dst.ID, FacilityID: kor.Tujuan, Jumlah: negJ, Jenis: JenisKoreksi, Oleh: kor.Oleh, Keterangan: &ket}); err != nil {
			return "", nil, fmt.Errorf("catat mutasi koreksi tujuan: %w", err)
		}
		if errors.Is(errGfk, pgx.ErrNoRows) {
			if asalIDs[i], err = q.TambahStokObat(ctx, kueri.TambahStokObatParams{FacilityID: kor.Asal, KfaKode: it.KFA, Nama: it.Nama, Batch: it.Batch, Ed: it.ED, Jumlah: j, Lokasi: LokasiApotek}); err != nil {
				return "", nil, fmt.Errorf("pulihkan stok GFK: %w", err)
			}
		} else {
			if _, err := jmlCek(int(gfk.Jumlah) + it.Jumlah); err != nil {
				return "", nil, err
			}
			asalIDs[i] = gfk.ID
			if _, err := q.TambahJumlahStok(ctx, kueri.TambahJumlahStokParams{Tambah: j, ID: gfk.ID, FacilityID: kor.Asal}); err != nil {
				return "", nil, fmt.Errorf("tambah stok GFK: %w", err)
			}
		}
		if err := q.CatatMutasiStok(ctx, kueri.CatatMutasiStokParams{StokID: asalIDs[i], FacilityID: kor.Asal, Jumlah: j, Jenis: JenisKoreksi, Oleh: kor.Oleh, Keterangan: &ket}); err != nil {
			return "", nil, fmt.Errorf("catat mutasi koreksi GFK: %w", err)
		}
	}
	isi, err := json.Marshal(kor.Item)
	if err != nil {
		return "", nil, fmt.Errorf("kodekan item SBBK koreksi: %w", err)
	}
	if err := q.SimpanSBBKKoreksi(ctx, kueri.SimpanSBBKKoreksiParams{
		Nomor: nomor, Tahun: int32(tahun), Urut: urut, SbbkNomor: kor.SBBKNomor, // #nosec G115 -- tahun kalender
		Asal: kor.Asal, Tujuan: kor.Tujuan, Alasan: kor.Alasan, DibuatAt: kor.Waktu, Oleh: kor.Oleh, Item: isi,
	}); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "sbbk_koreksi_sbbk_nomor_key" {
			return "", nil, ErrSBBKSudahDikoreksi
		}
		return "", nil, fmt.Errorf("simpan SBBK koreksi: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return "", nil, fmt.Errorf("komit SBBK koreksi: %w", err)
	}
	return nomor, asalIDs, nil
}

// MuatSBBKKoreksi memuat catatan koreksi SBBK sejak waktu tertentu.
func (pg *Postgres) MuatSBBKKoreksi(ctx context.Context, sejak time.Time) ([]SBBKKoreksi, error) {
	rows, err := kueri.New(pg.Pool).SBBKKoreksiSejak(ctx, sejak)
	if err != nil {
		return nil, fmt.Errorf("muat SBBK koreksi: %w", err)
	}
	out := make([]SBBKKoreksi, 0, len(rows))
	for _, r := range rows {
		x := SBBKKoreksi{Nomor: r.Nomor, SBBKNomor: r.SbbkNomor, Asal: r.Asal, Tujuan: r.Tujuan, Alasan: r.Alasan, Oleh: r.Oleh, Waktu: r.DibuatAt}
		if err := json.Unmarshal(r.Item, &x.Item); err != nil {
			return nil, fmt.Errorf("baca item SBBK koreksi %s: %w", r.Nomor, err)
		}
		out = append(out, x)
	}
	return out, nil
}

// SBBKKoreksiBySBBK membaca satu catatan koreksi SBBK langsung dari PostgreSQL.
func (pg *Postgres) SBBKKoreksiBySBBK(ctx context.Context, sbbkNomor string) (SBBKKoreksi, bool, error) {
	r, err := kueri.New(pg.Pool).SBBKKoreksiBySBBK(ctx, sbbkNomor)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return SBBKKoreksi{}, false, nil
		}
		return SBBKKoreksi{}, false, fmt.Errorf("cari SBBK koreksi %s: %w", sbbkNomor, err)
	}
	x := SBBKKoreksi{Nomor: r.Nomor, SBBKNomor: r.SbbkNomor, Asal: r.Asal, Tujuan: r.Tujuan, Alasan: r.Alasan, Oleh: r.Oleh, Waktu: r.DibuatAt}
	if err := json.Unmarshal(r.Item, &x.Item); err != nil {
		return SBBKKoreksi{}, false, fmt.Errorf("baca item SBBK koreksi %s: %w", r.Nomor, err)
	}
	return x, true, nil
}
