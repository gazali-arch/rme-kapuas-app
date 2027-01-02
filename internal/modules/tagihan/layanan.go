package tagihan

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/ranap"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
)

// RiwayatSelesai adalah lama tagihan yang sudah diproses tetap tampil di daftar kerja Kasir.
const RiwayatSelesai = 7 * 24 * time.Hour

// Layanan menjalankan aturan tagihan rawat inap di atas Repositori. Catatan rawat inap dibaca dari ranap.Store; tagihan
// disimpan di Repositori (PostgreSQL). Semua metode menerima ID Puskesmas dari sesi server dan menolak rawatan atau
// tagihan milik Puskesmas lain dengan ErrTidakAda.
type Layanan struct {
	Repo   Repositori
	Inap   *ranap.Store
	Lk     *loket.Store
	Aturan *Aturan
	// Penerbit menyusun data tetap dokumen registri QR (KWR) untuk pasien dan Puskesmas tertentu. Dipasang cmd/server
	// (memakai dokumen.Penanda dan dokumen.Samarkan, yang tidak boleh diimpor paket ini). Nil: tanpa registri (hanya uji
	// unit); PostgreSQL menolak pembayaran dan pembatalan tanpanya.
	Penerbit func(u loket.Unit, p loket.Pasien) EfekDokumen
	tarif    map[string]loket.Tarif
}

// NewLayanan membuat Layanan.
func NewLayanan(repo Repositori, inap *ranap.Store, lk *loket.Store, aturan *Aturan) *Layanan {
	t := make(map[string]loket.Tarif, len(lk.Tarif))
	for _, x := range lk.Tarif {
		t[x.Kode] = x
	}
	return &Layanan{Repo: repo, Inap: inap, Lk: lk, Aturan: aturan, tarif: t}
}

func (l *Layanan) cariTarif(kode string) (loket.Tarif, bool) { t, ok := l.tarif[kode]; return t, ok }

// RawatRingkas adalah ringkasan rawatan untuk Kasir: tanpa diagnosis, CPPT, obat, maupun isi klinis lain.
type RawatRingkas struct {
	ID        string
	Bed       string
	Masuk     time.Time
	Pulang    time.Time
	Hari      int
	Kebidanan bool
}

func ringkas(r ranap.Rawat) RawatRingkas {
	x := RawatRingkas{ID: r.ID, Bed: r.Bed, Masuk: r.Masuk, Kebidanan: r.Kebidanan}
	if r.Pulang != nil {
		x.Pulang = r.Pulang.Waktu
		x.Hari = r.HariRawat(r.Pulang.Waktu)
	}
	return x
}

// Baris adalah satu rawatan pada daftar kerja Kasir. T nil bila tagihan belum dibuka.
type Baris struct {
	R RawatRingkas
	P loket.Pasien
	T *Tagihan
	// Masalah berisi alasan tagihan belum dapat dibuka dan perlu tindak lanjut admin (kosong bila tidak ada).
	Masalah string
}

// Daftar memuat daftar kerja Kasir rawat inap.
type Daftar struct {
	Menunggu []Baris // pulang, tagihan belum dibuka atau masih BELUM; terlama lebih dulu
	Selesai  []Baris // LUNAS atau DITANGGUNG_JKN, pulang dalam RiwayatSelesai terakhir
}

// Antrean menyusun daftar kerja Kasir untuk satu Puskesmas.
func (l *Layanan) Antrean(ctx context.Context, unit string) (Daftar, error) {
	now := l.Lk.Now()
	rawat := l.Inap.Daftar(unit, func(r *ranap.Rawat) bool { return r.Pulang != nil && r.TitikLayanan == "" })
	ids := make([]string, 0, len(rawat))
	for _, r := range rawat {
		ids = append(ids, r.ID)
	}
	tagihan, err := l.Repo.Unit(ctx, unit, ids)
	if err != nil {
		return Daftar{}, fmt.Errorf("daftar tagihan: %w", err)
	}
	var d Daftar
	for _, r := range rawat {
		p, _ := l.Lk.PasienByID(r.PasienID)
		b := Baris{R: ringkas(r), P: p}
		if t, ok := tagihan[r.ID]; ok {
			b.T = &t
		} else if !l.Aturan.Berlaku(r.Pulang.Waktu) {
			continue // dipulangkan sebelum mulai berlaku dan belum pernah dibuka: bukan urusan halaman ini
		} else if _, ada := l.Lk.KunjunganByID(r.AsalVID); !ada {
			b.Masalah = ErrAsalTakAda.Error()
		}
		switch {
		case b.T == nil || b.T.Status == StatusBelum:
			d.Menunggu = append(d.Menunggu, b)
		case now.Sub(r.Pulang.Waktu) <= RiwayatSelesai:
			d.Selesai = append(d.Selesai, b)
		}
	}
	sort.Slice(d.Menunggu, func(i, j int) bool { return d.Menunggu[i].R.Pulang.Before(d.Menunggu[j].R.Pulang) })
	sort.Slice(d.Selesai, func(i, j int) bool { return d.Selesai[i].R.Pulang.After(d.Selesai[j].R.Pulang) })
	return d, nil
}

// rawatUnit mengembalikan rawatan milik unit yang layak ditagih (sudah pulang, bukan persalinan di titik layanan Pustu).
// Batas mulai berlaku hanya dipakai saat membuka tagihan baru dan menyusun daftar (rawatan lama tanpa tagihan disembunyikan);
// tagihan yang sudah terbuka tetap tampil di daftar dan dapat diubah dan dibayar walau tanggal mulai berlaku kemudian digeser.
func (l *Layanan) rawatUnit(unit, rawatID string) (ranap.Rawat, error) {
	r, ok := l.Inap.Get(rawatID)
	if !ok || r.Unit != unit || r.TitikLayanan != "" {
		return ranap.Rawat{}, ErrTidakAda
	}
	if r.Pulang == nil {
		return ranap.Rawat{}, ErrBelumPulang
	}
	return r, nil
}

// PenjaminTagihan menentukan penjamin tagihan: BPJS hanya bila kunjungan asal berpenjamin BPJS dan kepesertaan pasien
// aktif; kepesertaan yang tidak aktif (NONAKTIF atau tanpa kartu) diperlakukan sebagai Umum.
func PenjaminTagihan(penjaminKunjungan, statusBPJS string) string {
	if penjaminKunjungan == "BPJS" && statusBPJS == "AKTIF" {
		return PenjaminBPJS
	}
	return PenjaminUmum
}

// penjamin membaca penjamin kunjungan asal dan kepesertaan pasien saat tagihan dibuka (setelah pulang). Hasilnya dibekukan
// pada tagihan, jadi kunjungan asal yang tidak ditemukan ditolak (ErrAsalTakAda) dan tidak diam-diam dianggap Umum.
func (l *Layanan) penjamin(r ranap.Rawat) (string, error) {
	b, ok := l.Lk.KunjunganByID(r.AsalVID)
	if !ok {
		return "", ErrAsalTakAda
	}
	return PenjaminTagihan(b.K.Penjamin, b.P.StatusBPJS), nil
}

func (l *Layanan) obat(r ranap.Rawat) ([]Item, error) {
	return Obat(r, l.Inap.Rj.Cat.PaketObat, l.cariTarif)
}

// Buka membuka tagihan untuk rawatan yang sudah pulang. Idempoten: tagihan yang sudah ada dikembalikan tanpa diubah.
// Pasien BPJS aktif langsung berstatus DITANGGUNG_JKN (tanpa rincian); selain itu rincian awal berisi komponen otomatis
// dan paket obat.
func (l *Layanan) Buka(ctx context.Context, unit, rawatID string, oleh audit.Pelaku) (Tagihan, error) {
	r, err := l.rawatUnit(unit, rawatID)
	if err != nil {
		return Tagihan{}, err
	}
	if t, ada, err := l.Repo.Ambil(ctx, rawatID); err != nil {
		return Tagihan{}, fmt.Errorf("buka tagihan: %w", err)
	} else if ada {
		if t.Unit != unit {
			return Tagihan{}, ErrTidakAda
		}
		return t, nil
	}
	if !l.Aturan.Berlaku(r.Pulang.Waktu) {
		return Tagihan{}, ErrSebelumBerlaku
	}
	penjamin, err := l.penjamin(r)
	if err != nil {
		return Tagihan{}, err
	}
	now := l.Lk.Now()
	baru := Tagihan{RawatID: r.ID, Unit: r.Unit, PasienID: r.PasienID, Penjamin: penjamin, Status: StatusBelum, Dibuka: now}
	if baru.Penjamin == PenjaminBPJS {
		baru.Status = StatusJKN
	} else {
		otomatis, err := l.Aturan.Otomatis(r, l.cariTarif)
		if err != nil {
			return Tagihan{}, fmt.Errorf("hitung komponen otomatis: %w", err)
		}
		obat, err := l.obat(r)
		if err != nil {
			return Tagihan{}, fmt.Errorf("hitung obat: %w", err)
		}
		baru.Items = append(otomatis, obat...)
		baru.Total = HitungTotal(baru.Items)
	}
	t, dibuat, err := l.Repo.Buka(ctx, baru)
	if err != nil {
		return Tagihan{}, fmt.Errorf("buka tagihan: %w", err)
	}
	if t.Unit != unit {
		return Tagihan{}, ErrTidakAda
	}
	if dibuat {
		l.Lk.Catat(oleh, "CREATE tagihan rawat inap", fmt.Sprintf("%s %s %s Rp%d%s", rawatID, t.Penjamin, t.Status, t.Total, ringkasKomponen(t.Items)))
	}
	return t, nil
}

// ubah membungkus Repositori.Ubah; galat sentinel dari fn tetap dapat dicocokkan dengan errors.Is.
func (l *Layanan) ubah(ctx context.Context, rawatID string, fn func(t *Tagihan, beriNomor Penomor) error, efek *EfekDokumen) (Tagihan, error) {
	t, err := l.Repo.Ubah(ctx, rawatID, fn, efek)
	if err != nil {
		return Tagihan{}, fmt.Errorf("ubah tagihan: %w", err)
	}
	return t, nil
}

// errTanpaPerubahan menghentikan Ubah tanpa menulis apa pun.
var errTanpaPerubahan = errors.New("tanpa perubahan")

// Sinkron memperbarui baris berasal OBAT dengan penyerahan Apotek terbaru selama tagihan masih BELUM. Baris OTOMATIS dan
// MANUAL tidak pernah disentuh. Mengembalikan true bila rincian berubah. Tagihan yang sudah final dikembalikan apa adanya.
func (l *Layanan) Sinkron(ctx context.Context, unit, rawatID string, oleh audit.Pelaku) (Tagihan, bool, error) {
	r, err := l.rawatUnit(unit, rawatID)
	if err != nil {
		return Tagihan{}, false, err
	}
	obat, err := l.obat(r)
	if err != nil {
		return Tagihan{}, false, fmt.Errorf("hitung obat: %w", err)
	}
	t, err := l.ubah(ctx, rawatID, func(t *Tagihan, _ Penomor) error {
		if t.Unit != unit {
			return ErrTidakAda
		}
		if t.Status != StatusBelum {
			return errTanpaPerubahan
		}
		items, berubah := SinkronObat(t.Items, obat)
		if !berubah {
			return errTanpaPerubahan
		}
		t.Items, t.Total, t.Diubah = items, HitungTotal(items), l.Lk.Now()
		return nil
	}, nil)
	if errors.Is(err, errTanpaPerubahan) {
		cur, ada, err := l.Repo.Ambil(ctx, rawatID)
		if err != nil {
			return Tagihan{}, false, fmt.Errorf("sinkron tagihan: %w", err)
		}
		if !ada || cur.Unit != unit {
			return Tagihan{}, false, ErrTidakAda
		}
		return cur, false, nil
	}
	if err != nil {
		return Tagihan{}, false, err
	}
	l.Lk.Catat(oleh, "UPDATE rincian tagihan rawat inap", fmt.Sprintf("%s sinkron obat, total Rp%d", rawatID, t.Total))
	return t, true, nil
}

// Ambil membaca tagihan; ada false bila belum dibuka atau milik Puskesmas lain.
func (l *Layanan) Ambil(ctx context.Context, unit, rawatID string) (Tagihan, bool, error) {
	t, ada, err := l.Repo.Ambil(ctx, rawatID)
	if err != nil {
		return Tagihan{}, false, fmt.Errorf("baca tagihan: %w", err)
	}
	if !ada || t.Unit != unit {
		return Tagihan{}, false, nil
	}
	return t, true, nil
}

// Rawatan mengembalikan ringkasan rawatan dan pasiennya untuk tampilan Kasir.
func (l *Layanan) Rawatan(unit, rawatID string) (RawatRingkas, loket.Pasien, error) {
	r, err := l.rawatUnit(unit, rawatID)
	if err != nil {
		return RawatRingkas{}, loket.Pasien{}, err
	}
	p, _ := l.Lk.PasienByID(r.PasienID)
	return ringkas(r), p, nil
}

// ubahBelum menjalankan perubahan rincian atas tagihan BELUM milik unit; versi harus cocok dengan yang dilihat Kasir.
func (l *Layanan) ubahBelum(ctx context.Context, unit, rawatID string, versi int, fn func(t *Tagihan) error) (Tagihan, error) {
	if _, err := l.rawatUnit(unit, rawatID); err != nil {
		return Tagihan{}, err
	}
	return l.ubah(ctx, rawatID, func(t *Tagihan, _ Penomor) error {
		if t.Unit != unit {
			return ErrTidakAda
		}
		if t.Status != StatusBelum {
			return ErrSudahFinal
		}
		if t.Versi != versi {
			return ErrBasi
		}
		sebelum := len(t.Items)
		if err := fn(t); err != nil {
			return err
		}
		// Hanya pertumbuhan yang dibatasi: rincian besar (banyak paket obat) tetap dapat dikurangi Kasir.
		if total := HitungTotal(t.Items); total > maksTotal || (len(t.Items) > maksBaris && len(t.Items) > sebelum) {
			return ErrBanyakBaris
		}
		t.Total, t.Diubah = HitungTotal(t.Items), l.Lk.Now()
		return nil
	}, nil)
}

// TambahManual menambah baris tarif Perda dari kelompok yang diizinkan (aturan tagihan-ranap.csv). Baris manual dengan
// kode yang sama digabung. Ditolak bila masih ada baris otomatis berkode sama: hapus dulu baris otomatisnya.
func (l *Layanan) TambahManual(ctx context.Context, unit, rawatID string, versi int, kode string, qty int, oleh audit.Pelaku) (Tagihan, error) {
	tf, ok := l.cariTarif(kode)
	if !ok || !l.Aturan.KelompokManual[tf.Kelompok] {
		return Tagihan{}, ErrTarifTakDikenal
	}
	if qty < 1 || qty > MaksQtyManual {
		return Tagihan{}, ErrQty
	}
	t, err := l.ubahBelum(ctx, unit, rawatID, versi, func(t *Tagihan) error {
		for i := range t.Items {
			it := &t.Items[i]
			if it.Kode != kode {
				continue
			}
			if it.Asal == AsalOtomatis {
				return ErrKembar
			}
			if it.Asal == AsalManual {
				if it.Qty+qty > MaksQtyManual {
					return ErrQty
				}
				it.Qty += qty
				it.Jumlah = it.Qty * it.Tarif
				return nil
			}
		}
		t.Items = append(t.Items, buatItem(tf, qty, AsalManual))
		return nil
	})
	if err != nil {
		return Tagihan{}, err
	}
	l.Lk.Catat(oleh, "UPDATE rincian tagihan rawat inap", fmt.Sprintf("%s tambah %s x%d, total Rp%d", rawatID, kode, qty, t.Total))
	return t, nil
}

// Hapus membuang satu baris OTOMATIS atau MANUAL. Baris OBAT terkunci: jumlahnya mengikuti penyerahan Apotek.
func (l *Layanan) Hapus(ctx context.Context, unit, rawatID string, versi, idx int, oleh audit.Pelaku) (Tagihan, error) {
	var dibuang Item
	totalSebelum := 0
	t, err := l.ubahBelum(ctx, unit, rawatID, versi, func(t *Tagihan) error {
		if idx < 0 || idx >= len(t.Items) {
			return ErrBarisTakAda
		}
		if t.Items[idx].Asal == AsalObat {
			return ErrBarisTerkunci
		}
		dibuang, totalSebelum = t.Items[idx], t.Total
		t.Items = append(t.Items[:idx:idx], t.Items[idx+1:]...)
		return nil
	})
	if err != nil {
		return Tagihan{}, err
	}
	l.Lk.Catat(oleh, "UPDATE rincian tagihan rawat inap", fmt.Sprintf("%s hapus %s %s x%d Rp%d, total Rp%d menjadi Rp%d", rawatID, dibuang.Asal, dibuang.Kode, dibuang.Qty, dibuang.Jumlah, totalSebelum, t.Total))
	return t, nil
}

// Bayar menerima pembayaran dan memberi nomor kuitansi KWR secara atomik. Rincian obat disinkronkan lebih dulu; bila
// berubah, versi formulir Kasir menjadi usang dan pembayaran ditolak dengan ErrBasi supaya Kasir memeriksa rincian baru.
func (l *Layanan) Bayar(ctx context.Context, unit, rawatID string, versi int, metode string, oleh audit.Pelaku) (Tagihan, error) {
	if metode != MetodeTunai && metode != MetodeQRIS {
		return Tagihan{}, ErrMetode
	}
	r, err := l.rawatUnit(unit, rawatID)
	if err != nil {
		return Tagihan{}, err
	}
	if _, _, err := l.Sinkron(ctx, unit, rawatID, oleh); err != nil {
		return Tagihan{}, err
	}
	obat, err := l.obat(r)
	if err != nil {
		return Tagihan{}, fmt.Errorf("hitung obat: %w", err)
	}
	efek, err := l.efek(unit, r.PasienID) // nama samar dibaca sebelum transaksi tulis dimulai
	if err != nil {
		return Tagihan{}, err
	}
	t, err := l.ubah(ctx, rawatID, func(t *Tagihan, beriNomor Penomor) error {
		if t.Unit != unit {
			return ErrTidakAda
		}
		if t.Status == StatusJKN {
			return ErrBukanUmum
		}
		if t.Status != StatusBelum {
			return ErrSudahFinal
		}
		if t.Versi != versi {
			return ErrBasi
		}
		if _, berubah := SinkronObat(t.Items, obat); berubah {
			return ErrBasi
		}
		if t.Total <= 0 {
			return ErrTotalNol
		}
		now := l.Lk.Now()
		nomor, err := beriNomor(unit, now)
		if err != nil {
			return err
		}
		t.Status, t.Metode, t.NomorKuitansi, t.Dibayar, t.Diubah = StatusLunas, metode, nomor, now, now
		return nil
	}, efek)
	if err != nil {
		return Tagihan{}, err
	}
	l.Lk.Catat(oleh, "UPDATE pembayaran tagihan rawat inap", fmt.Sprintf("%s %s %s Rp%d", rawatID, t.NomorKuitansi, t.Metode, t.Total))
	return t, nil
}

// Tampil mengembalikan rincian dengan uraian yang aman ditampilkan (kode tarif sensitif diganti uraian generik).
func (l *Layanan) Tampil(items []Item) []Item {
	out := make([]Item, len(items))
	for i, it := range items {
		it.Uraian = l.Lk.UraianTampil(it.Kode, it.Uraian)
		out[i] = it
	}
	return out
}

// PilihanManual mengelompokkan tarif yang boleh ditambahkan Kasir, dengan uraian yang aman ditampilkan.
type PilihanManual struct {
	Kelompok string
	Tarif    []loket.Tarif
}

// Manual menyusun pilihan tarif manual menurut kelompok (urutan mengikuti tarif Perda).
func (l *Layanan) Manual() []PilihanManual {
	var out []PilihanManual
	for _, t := range l.Lk.Tarif {
		if !l.Aturan.KelompokManual[t.Kelompok] {
			continue
		}
		if len(out) == 0 || out[len(out)-1].Kelompok != t.Kelompok {
			out = append(out, PilihanManual{Kelompok: t.Kelompok})
		}
		out[len(out)-1].Tarif = append(out[len(out)-1].Tarif, l.Lk.TarifTampil(t))
	}
	return out
}

// SetelahPulang mengembalikan fungsi untuk ranap.Store.SetelahPulang: memanggil sebelumnya (bila ada) lalu membuka tagihan
// pasien yang baru dipulangkan agar penjamin dibekukan saat itu. Setiap langkah punya pemulihan panik sendiri, sehingga
// panik di hook sebelumnya tidak melewatkan pembukaan tagihan dan sebaliknya. Galat hanya dicatat (dengan ID rawatan):
// pemulangan klinis tidak pernah diblokir atau digagalkan tagihan, dan Kasir dapat membuka tagihan kemudian (Buka idempoten).
func (l *Layanan) SetelahPulang(sebelumnya func(ranap.Rawat)) func(ranap.Rawat) {
	return func(x ranap.Rawat) {
		aman := func(langkah string, fn func() error) {
			defer func() {
				if p := recover(); p != nil {
					log.Printf("setelah pulang %s (%s, %s): panik dipulihkan: %v", langkah, x.ID, x.Unit, p)
				}
			}()
			if err := fn(); err != nil {
				log.Printf("setelah pulang %s (%s, %s): %v", langkah, x.ID, x.Unit, err)
			}
		}
		if sebelumnya != nil {
			aman("hook sebelumnya", func() error { sebelumnya(x); return nil })
		}
		aman("buka tagihan rawat inap", func() error {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			// Jejak memuat Puskesmas rawatan agar tampil di jejak Puskesmas itu (AGENTS 3.4).
			_, err := l.Buka(ctx, x.Unit, x.ID, audit.Pelaku{Peran: "sistem", FacilityID: x.Unit})
			if errors.Is(err, ErrSebelumBerlaku) {
				return fmt.Errorf("dilewati, dipulangkan sebelum %s: %w", l.Aturan.MulaiBerlaku.Format("2006-01-02"), err)
			}
			return err
		})
	}
}

// ringkasKomponen meringkas jumlah komponen otomatis dan baris obat untuk jejak (mis. " E.2x7 E.10x2 obat 1").
func ringkasKomponen(items []Item) string {
	out, obat := "", 0
	for _, it := range items {
		switch it.Asal {
		case AsalOtomatis:
			out += fmt.Sprintf(" %sx%d", it.Kode, it.Qty)
		case AsalObat:
			obat++
		}
	}
	if obat > 0 {
		out += fmt.Sprintf(" obat %d", obat)
	}
	return out
}

// efek menyusun data registri QR untuk pasien dan Puskesmas. Membaca loket.Store, jadi dipanggil di luar transaksi tulis.
// Pasien yang tidak ditemukan menolak perubahan (ErrPasienTakAda): baris registri tidak dapat diubah, jadi nama samar kosong
// akan permanen.
func (l *Layanan) efek(unit, pasienID string) (*EfekDokumen, error) {
	if l.Penerbit == nil {
		return nil, nil
	}
	p, ok := l.Lk.PasienByID(pasienID)
	if !ok {
		return nil, ErrPasienTakAda
	}
	e := l.Penerbit(l.Lk.UnitByID(unit), p)
	return &e, nil
}

// BisaBatal menyatakan kuitansi tagihan ini masih dapat dibatalkan Kasir: LUNAS, bernomor, dan dibayar pada hari WIB yang
// sama dengan sekarang. Database tetap memeriksa ulang dengan jam database.
func (l *Layanan) BisaBatal(t Tagihan) bool {
	return t.Status == StatusLunas && t.NomorKuitansi != "" && !t.Dibayar.IsZero() && sehariWIB(t.Dibayar, l.Lk.Now())
}

func sehariWIB(a, b time.Time) bool {
	return a.In(loket.WIB).Format("2006-01-02") == b.In(loket.WIB).Format("2006-01-02")
}

// Batalkan membatalkan kuitansi pada hari pembayaran: kuitansi lama pindah ke riwayat batal, nomor aktif dikosongkan, dan
// rincian tetap sama agar dapat direvisi lalu ditagih ulang dengan nomor baru. Tagihan dan registri QR berubah dalam satu
// transaksi (semua versi cetak dokumen KWR ditandai DIBATALKAN); bila salah satunya gagal, tidak ada yang berubah.
func (l *Layanan) Batalkan(ctx context.Context, unit, rawatID string, versi int, alasan string, oleh audit.Pelaku) (Tagihan, error) {
	alasan = strings.TrimSpace(alasan)
	if n := utf8.RuneCountInString(alasan); n < 10 || n > 200 {
		return Tagihan{}, ErrAlasanBatal
	}
	r, err := l.rawatUnit(unit, rawatID)
	if err != nil {
		return Tagihan{}, err
	}
	efek, err := l.efek(unit, r.PasienID)
	if err != nil {
		return Tagihan{}, err
	}
	if efek != nil {
		efek.AlasanBatal = AlasanKuitansiBatal
	}
	var lama Tagihan
	t, err := l.ubah(ctx, rawatID, func(t *Tagihan, _ Penomor) error {
		if t.Unit != unit {
			return ErrTidakAda
		}
		if t.Status != StatusLunas || t.NomorKuitansi == "" {
			return ErrBukanLunas
		}
		if t.Versi != versi {
			return ErrBasi
		}
		now := l.Lk.Now()
		if !sehariWIB(t.Dibayar, now) {
			return ErrBukanHariBayar
		}
		lama = t.Salin()
		t.Batal = append(t.Batal, Batal{NomorKuitansi: t.NomorKuitansi, Total: t.Total, Metode: t.Metode, Dibayar: t.Dibayar,
			Items: append([]Item(nil), t.Items...), Alasan: alasan, OlehNama: oleh.Username, OlehPeran: oleh.Peran, Waktu: now})
		t.Status, t.Metode, t.NomorKuitansi, t.Dibayar, t.Diubah = StatusBelum, "", "", time.Time{}, now
		return nil
	}, efek)
	if err != nil {
		return Tagihan{}, err
	}
	l.Lk.Catat(oleh, "CANCEL kuitansi tagihan rawat inap", fmt.Sprintf("%s %s %s Rp%d", rawatID, lama.NomorKuitansi, lama.Metode, lama.Total))
	return t, nil
}

// AlasanKuitansiBatal adalah alasan baku di registri QR (sama dengan dokumen.AlasanKuitansiBatal). Alasan bebas petugas hanya
// di riwayat batal tagihan dan jejak aktivitas.
const AlasanKuitansiBatal = "Kuitansi dibatalkan pada hari pembayaran"

// PerNomor membaca tagihan LUNAS menurut nomor kuitansi aktif di Puskesmas itu (verifikasi QR publik setelah PIN).
func (l *Layanan) PerNomor(ctx context.Context, unit, nomor string) (Tagihan, bool, error) {
	t, ada, err := l.Repo.PerNomor(ctx, unit, nomor)
	if err != nil {
		return Tagihan{}, false, fmt.Errorf("baca tagihan menurut nomor: %w", err)
	}
	return t, ada && t.Status == StatusLunas, nil
}

// LunasMemori mengembalikan tagihan LUNAS bila penyimpannya memori (untuk verifikasi QR tanpa registri); selain itu nil.
func (l *Layanan) LunasMemori() []Tagihan {
	if m, ok := l.Repo.(interface{ LunasMemori() []Tagihan }); ok {
		return m.LunasMemori()
	}
	return nil
}

// Penerimaan memenuhi loket.SumberPenerimaan: kas tagihan rawat inap untuk rekap harian. Hanya tagihan LUNAS yang dibayar pada
// rentang itu yang dihitung sebagai kas. Setiap catatan batal berwaktu dalam rentang dihitung sebagai kuitansi batal (satu
// tagihan dapat dibatalkan lebih dari sekali dalam sehari). DITANGGUNG_JKN hanya dihitung sebagai informasi, tanpa rupiah.
func (l *Layanan) Penerimaan(ctx context.Context, unit string, dari, sampai time.Time) (loket.PenerimaanLuar, error) {
	h, err := l.Repo.Hari(ctx, unit, dari, sampai)
	if err != nil {
		return loket.PenerimaanLuar{}, fmt.Errorf("rekap tagihan rawat inap: %w", err)
	}
	out := loket.PenerimaanLuar{Sumber: "Rawat inap", JKN: h.JKN}
	for _, t := range h.Lunas {
		var items []loket.Item
		for _, it := range t.Items {
			items = append(items, loket.Item{Kode: it.Kode, Uraian: l.Lk.UraianTampil(it.Kode, it.Uraian), Satuan: it.Satuan, Tarif: it.Tarif, Qty: it.Qty, Jumlah: it.Jumlah})
		}
		out.Lunas = append(out.Lunas, loket.PenerimaanKuitansi{Nomor: t.NomorKuitansi, Waktu: t.Dibayar, Metode: t.Metode, Total: t.Total, Items: items})
	}
	for _, t := range h.Batal {
		for _, b := range t.Batal {
			if !b.Waktu.Before(dari) && b.Waktu.Before(sampai) {
				out.Batal = append(out.Batal, loket.PenerimaanBatal{Nomor: b.NomorKuitansi, Waktu: b.Waktu, Total: b.Total, Alasan: b.Alasan})
			}
		}
	}
	return out, nil
}

// TerbitkanKWR memastikan dokumen KWR tagihan LUNAS terdaftar di registri sebelum PDF dicetak, di bawah kunci baris tagihan
// (lihat Repositori.PastikanTerdaftar). Mengembalikan tagihan LUNAS yang sedang berlaku; ErrBukanLunas bila sudah dibatalkan.
func (l *Layanan) TerbitkanKWR(ctx context.Context, unit, rawatID string) (Tagihan, error) {
	r, err := l.rawatUnit(unit, rawatID)
	if err != nil {
		return Tagihan{}, err
	}
	efek, err := l.efek(unit, r.PasienID)
	if err != nil {
		return Tagihan{}, err
	}
	t, err := l.Repo.PastikanTerdaftar(ctx, rawatID, efek)
	if err != nil {
		return Tagihan{}, fmt.Errorf("terbitkan KWR: %w", err)
	}
	if t.Unit != unit {
		return Tagihan{}, ErrTidakAda
	}
	return t, nil
}
