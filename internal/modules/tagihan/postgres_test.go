package tagihan_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/dokumen"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/tagihan"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

// poolUji membuka database uji (DATABASE_URL_UJI), memigrasikannya, dan menurunkannya lagi saat uji selesai.
func poolUji(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL_UJI")
	if url == "" {
		t.Skip("DATABASE_URL_UJI kosong; uji PostgreSQL dilewati")
	}
	c, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	t.Cleanup(cancel)
	pool, err := db.Buka(c, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrasi(c, pool, rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.MigrasiTurun(context.Background(), pool, rmekapuas.Assets); err != nil {
			t.Errorf("migrasi turun: %v", err)
		}
	})
	return pool
}

// kosongkan mengosongkan tabel tagihan antarskenario (tabel tanpa DELETE; hanya uji sebagai pemilik yang boleh).
func kosongkan(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	for _, tabel := range []string{"tagihan_ranap", "nomor_kuitansi_ranap"} {
		for _, q := range []string{
			"ALTER TABLE " + tabel + " DISABLE TRIGGER USER",
			"TRUNCATE " + tabel,
			"ALTER TABLE " + tabel + " ENABLE TRIGGER USER",
		} {
			if _, err := pool.Exec(context.Background(), q); err != nil {
				t.Fatalf("%s: %v", q, err)
			}
		}
	}
	// Registri QR KWR (tanpa DELETE di produksi): nomor sama dipakai ulang antarskenario uji.
	for _, q := range []string{
		"ALTER TABLE dokumen_terbit DISABLE TRIGGER USER",
		"DELETE FROM dokumen_terbit WHERE jenis = 'KWR'",
		"ALTER TABLE dokumen_terbit ENABLE TRIGGER USER",
	} {
		if _, err := pool.Exec(context.Background(), q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

// TestPostgresTagihanSkenario menjalankan seluruh skenario layanan terhadap PostgreSQL sungguhan, termasuk balapan
// pembayaran dan penomoran kuitansi atomik (AGENTS 4.1).
func TestPostgresTagihanSkenario(t *testing.T) {
	pool := poolUji(t)
	for _, s := range semuaSkenario {
		t.Run(s.nama, func(t *testing.T) {
			kosongkan(t, pool)
			s.fn(t, &tagihan.Postgres{Pool: pool})
		})
	}
}

// Tagihan dibuka oleh hook pemulangan langsung di PostgreSQL, dan pemulangan tetap sukses walau database menolak.
func TestPostgresTagihanDibukaOlehHookPulang(t *testing.T) {
	pool := poolUji(t)
	kosongkan(t, pool)
	pg := &tagihan.Postgres{Pool: pool}
	e := baru(t, pg)
	e.inap.SetelahPulang = e.ly.SetelahPulang(nil)
	r := e.rawatan(t, "P-0008", "UMUM", false)
	e.pulang(t, r.ID, wib(2027, 3, 2, 10))
	tg, ada, err := pg.Ambil(ctx, r.ID)
	if err != nil || !ada || tg.Status != tagihan.StatusBelum || tg.Unit != e.u.ID || tg.Penjamin != tagihan.PenjaminUmum || tg.Total == 0 {
		t.Fatalf("tagihan di database = %+v ada %v err %v", tg, ada, err)
	}
}

// Trigger database menolak perubahan pada tagihan LUNAS, DELETE, dan total yang tidak sama dengan rincian, apa pun
// yang dikirim aplikasi. Kasus bertanda [trigger] hanya ditolak trigger, bukan CHECK tabel.
func TestPostgresTagihanDatabaseMenjagaRincian(t *testing.T) {
	pool := poolUji(t)
	kosongkan(t, pool)
	pg := &tagihan.Postgres{Pool: pool}
	e := baru(t, pg)
	r := e.siap(t)
	tg, err := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	if err != nil {
		t.Fatal(err)
	}
	lunas, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir())
	if err != nil {
		t.Fatal(err)
	}
	// Trigger BEFORE berjalan lebih dulu daripada CHECK tabel, jadi setiap perubahan pada tagihan LUNAS ditolak trigger:
	// insufficient_privilege (42501), atau check_violation (23514) bila rincian dan total tidak konsisten.
	const ditolakTrigger, ditolakKonsisten = "42501", "23514"
	for nama, c := range map[string]struct{ q, kode string }{
		"ubah rincian lunas":  {"UPDATE tagihan_ranap SET total = 0, items = '[]', versi = versi + 1 WHERE rawat_id = $1", ditolakTrigger},
		"ubah total lunas":    {"UPDATE tagihan_ranap SET total = total + 1, versi = versi + 1 WHERE rawat_id = $1", ditolakKonsisten},
		"ganti metode lunas":  {"UPDATE tagihan_ranap SET metode = 'QRIS (simulasi)', versi = versi + 1 WHERE rawat_id = $1", ditolakTrigger},
		"ganti nomor lunas":   {"UPDATE tagihan_ranap SET nomor_kuitansi = 'KWR/MANTANGAI/2027/03/0099', versi = versi + 1 WHERE rawat_id = $1", ditolakTrigger},
		"kosongkan nomor":     {"UPDATE tagihan_ranap SET nomor_kuitansi = '', versi = versi + 1 WHERE rawat_id = $1", ditolakTrigger},
		"geser waktu bayar":   {"UPDATE tagihan_ranap SET dibayar_at = now() + interval '1 day', versi = versi + 1 WHERE rawat_id = $1", ditolakTrigger},
		"hapus":               {"DELETE FROM tagihan_ranap WHERE rawat_id = $1", ditolakTrigger},
		"tanpa naik versi":    {"UPDATE tagihan_ranap SET diubah_at = now() WHERE rawat_id = $1", ditolakTrigger},
		"batal tanpa catatan": {"UPDATE tagihan_ranap SET status = 'BELUM', metode = '', nomor_kuitansi = '', dibayar_at = NULL, versi = versi + 1 WHERE rawat_id = $1", ditolakTrigger},
		"ganti penjamin":      {"UPDATE tagihan_ranap SET penjamin = 'BPJS', versi = versi + 1 WHERE rawat_id = $1", ditolakTrigger},
		"pindah ke JKN":       {"UPDATE tagihan_ranap SET status = 'DITANGGUNG_JKN', versi = versi + 1 WHERE rawat_id = $1", ditolakTrigger},
	} {
		_, err := pool.Exec(ctx, c.q, r.ID)
		var pe *pgconn.PgError
		if !errors.As(err, &pe) {
			t.Errorf("%s: database menerima perintah yang seharusnya ditolak (err = %v)", nama, err)
			continue
		}
		if pe.Code != c.kode {
			t.Errorf("%s: SQLSTATE %s (%s), want %s", nama, pe.Code, pe.Message, c.kode)
		}
	}
	got, _, _ := pg.Ambil(ctx, r.ID)
	if got.Total != lunas.Total || got.Status != tagihan.StatusLunas || got.NomorKuitansi != lunas.NomorKuitansi || !got.Dibayar.Equal(lunas.Dibayar) {
		t.Errorf("tagihan berubah: %+v", got)
	}
}

// Nomor kuitansi wajib berasal dari penghitung dan waktu bayar adalah jam database, apa pun yang dikirim aplikasi.
func TestPostgresTagihanNomorDariPenghitungDanWaktuDatabase(t *testing.T) {
	pool := poolUji(t)
	kosongkan(t, pool)
	pg := &tagihan.Postgres{Pool: pool}
	e := baru(t, pg)
	r := e.siap(t)
	if _, err := e.ly.Buka(ctx, e.u.ID, r.ID, kasir()); err != nil {
		t.Fatal(err)
	}
	bayar := func(nomor func(tagihan.Penomor, *tagihan.Tagihan) (string, error)) error {
		_, err := pg.Ubah(ctx, r.ID, func(t *tagihan.Tagihan, beriNomor tagihan.Penomor) error {
			no, err := nomor(beriNomor, t)
			if err != nil {
				return err
			}
			t.Status, t.Metode, t.NomorKuitansi, t.Dibayar = tagihan.StatusLunas, tagihan.MetodeTunai, no, time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)
			return nil
		}, e.efekUji(r.ID))
		if err != nil {
			return fmt.Errorf("ubah tagihan: %w", err)
		}
		return nil
	}
	waktu := wib(2027, 3, 8, 14)
	// Nomor rekaan yang tidak pernah dikeluarkan penghitung.
	if err := bayar(func(_ tagihan.Penomor, t *tagihan.Tagihan) (string, error) {
		return tagihan.FormatNomor(t.Unit, waktu, 5), nil
	}); err == nil {
		t.Error("nomor yang tidak berasal dari penghitung diterima")
	}
	// Nomor Puskesmas lain.
	if err := bayar(func(b tagihan.Penomor, t *tagihan.Tagihan) (string, error) {
		no, err := b(t.Unit, waktu)
		return "KWR/BARIMBA" + no[len("KWR/MANTANGAI"):], err
	}); err == nil {
		t.Error("nomor Puskesmas lain diterima")
	}
	// Nomor sah dari penghitung diterima; waktu bayar 2000-01-01 kiriman aplikasi ditimpa jam database.
	if err := bayar(func(b tagihan.Penomor, t *tagihan.Tagihan) (string, error) { return b(t.Unit, waktu) }); err != nil {
		t.Fatalf("nomor sah ditolak: %v", err)
	}
	got, _, _ := pg.Ambil(ctx, r.ID)
	if got.Status != tagihan.StatusLunas || time.Since(got.Dibayar) > time.Minute || got.Dibayar.Year() < 2027 {
		t.Errorf("tagihan = status %s dibayar %v, want LUNAS dengan waktu jam database", got.Status, got.Dibayar)
	}
	// Penolakan di atas tidak menghabiskan nomor: nomor pertama bulan itu terpakai oleh pembayaran yang sah.
	if got.NomorKuitansi != "KWR/MANTANGAI/2027/03/0001" {
		t.Errorf("nomor = %q, want KWR/MANTANGAI/2027/03/0001", got.NomorKuitansi)
	}
}

// Jalur pembatalan hari yang sama (dipakai PR berikutnya) sudah diizinkan database: bentuk JSON Batal dari Go cocok dengan
// trigger, kuitansi lama pindah ke riwayat, rincian dapat direvisi, dan tagih ulang mendapat nomor baru. Nomor yang pernah
// dibatalkan tidak dapat dipakai lagi.
func TestPostgresTagihanPembatalanHariSama(t *testing.T) {
	pool := poolUji(t)
	kosongkan(t, pool)
	pg := &tagihan.Postgres{Pool: pool}
	e := baru(t, pg)
	r := e.siap(t)
	tg, _ := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	lunas, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir())
	if err != nil {
		t.Fatal(err)
	}

	batalkan := func(t *tagihan.Tagihan, _ tagihan.Penomor) error {
		t.Batal = append(t.Batal, tagihan.Batal{NomorKuitansi: t.NomorKuitansi, Total: t.Total, Metode: t.Metode, Dibayar: t.Dibayar,
			Items: append([]tagihan.Item(nil), t.Items...), Alasan: "Salah hitung hari rawat", OlehNama: "kasir", OlehPeran: "loket_kasir", Waktu: time.Now()})
		t.Status, t.Metode, t.NomorKuitansi, t.Dibayar = tagihan.StatusBelum, "", "", time.Time{}
		return nil
	}
	buka, err := pg.Ubah(ctx, r.ID, batalkan, e.efekUji(r.ID))
	if err != nil {
		t.Fatalf("pembatalan hari yang sama ditolak database: %v", err)
	}
	if buka.Status != tagihan.StatusBelum || buka.NomorKuitansi != "" || len(buka.Batal) != 1 || buka.Batal[0].NomorKuitansi != lunas.NomorKuitansi || buka.Total != lunas.Total {
		t.Fatalf("setelah batal = %+v", buka)
	}
	// Nomor lama dipakai lagi lewat penghitung yang sama ditolak; nomor baru dari penghitung diterima.
	_, err = pg.Ubah(ctx, r.ID, func(t *tagihan.Tagihan, _ tagihan.Penomor) error {
		t.Status, t.Metode, t.NomorKuitansi = tagihan.StatusLunas, tagihan.MetodeTunai, lunas.NomorKuitansi
		return nil
	}, e.efekUji(r.ID))
	if err == nil {
		t.Error("nomor yang pernah dibatalkan dipakai lagi")
	}
	revisi, err := e.ly.TambahManual(ctx, e.u.ID, r.ID, buka.Versi, "E.7", 1, kasir())
	if err != nil {
		t.Fatal(err)
	}
	ulang, err := e.ly.Bayar(ctx, e.u.ID, r.ID, revisi.Versi, tagihan.MetodeQRIS, kasir())
	if err != nil {
		t.Fatal(err)
	}
	if ulang.NomorKuitansi != "KWR/MANTANGAI/2027/03/0002" || len(ulang.Batal) != 1 || ulang.Total != lunas.Total+800000 {
		t.Errorf("tagih ulang = %+v", ulang)
	}
	// Riwayat batal tidak dapat dihapus lewat jalur mana pun.
	if _, err := pool.Exec(ctx, "UPDATE tagihan_ranap SET batal = '[]', versi = versi + 1 WHERE rawat_id = $1", r.ID); err == nil {
		t.Error("riwayat batal dapat dihapus")
	}
}

// Pembatalan di luar hari pembayaran (menurut WIB) ditolak database.
func TestPostgresTagihanPembatalanHariLainDitolak(t *testing.T) {
	pool := poolUji(t)
	kosongkan(t, pool)
	pg := &tagihan.Postgres{Pool: pool}
	e := baru(t, pg)
	r := e.siap(t)
	tg, _ := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	lunas, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir())
	if err != nil {
		t.Fatal(err)
	}
	// Geser waktu bayar ke dua hari lalu dengan trigger dimatikan (hanya di uji ini, sebagai pemilik tabel).
	for _, q := range []string{
		"ALTER TABLE tagihan_ranap DISABLE TRIGGER tagihan_ranap_jaga_ubah",
		"UPDATE tagihan_ranap SET dibayar_at = now() - interval '2 days' WHERE rawat_id = '" + r.ID + "'",
		"ALTER TABLE tagihan_ranap ENABLE TRIGGER tagihan_ranap_jaga_ubah",
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	_, err = pg.Ubah(ctx, r.ID, func(t *tagihan.Tagihan, _ tagihan.Penomor) error {
		t.Batal = append(t.Batal, tagihan.Batal{NomorKuitansi: t.NomorKuitansi, Total: t.Total, Metode: t.Metode, Dibayar: t.Dibayar, Alasan: "Terlambat", Waktu: time.Now()})
		t.Status, t.Metode, t.NomorKuitansi, t.Dibayar = tagihan.StatusBelum, "", "", time.Time{}
		return nil
	}, e.efekUji(r.ID))
	if err == nil {
		t.Fatal("database menerima pembatalan kuitansi di hari lain")
	}
	got, _, _ := pg.Ambil(ctx, r.ID)
	if got.Status != tagihan.StatusLunas || got.NomorKuitansi != lunas.NomorKuitansi {
		t.Errorf("tagihan berubah setelah penolakan: %+v", got)
	}
}

// Galat di tengah Ubah membatalkan seluruh perubahan, termasuk penghitung nomor: nomor berikutnya tidak melompat.
func TestPostgresTagihanGalatMembatalkanNomor(t *testing.T) {
	pool := poolUji(t)
	kosongkan(t, pool)
	pg := &tagihan.Postgres{Pool: pool}
	e := baru(t, pg)
	r := e.siap(t)
	tg, _ := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	boom := errors.New("gagal setelah nomor diambil")
	_, err := pg.Ubah(ctx, r.ID, func(t *tagihan.Tagihan, beriNomor tagihan.Penomor) error {
		if _, err := beriNomor(t.Unit, e.sekarang()); err != nil {
			return err
		}
		return boom
	}, nil)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	e.atur(wib(2027, 3, 8, 14))
	lunas, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir())
	if err != nil || lunas.NomorKuitansi != "KWR/MANTANGAI/2027/03/0001" {
		t.Errorf("nomor = %q err %v, want 0001 (nomor yang dibatalkan dikembalikan)", lunas.NomorKuitansi, err)
	}
}

// Daftar per unit menyaring facility_id: Puskesmas lain tidak pernah menerima tagihan unit ini.
func TestPostgresTagihanUnitMenyaring(t *testing.T) {
	pool := poolUji(t)
	kosongkan(t, pool)
	pg := &tagihan.Postgres{Pool: pool}
	e := baru(t, pg)
	r := e.siap(t)
	if _, err := e.ly.Buka(ctx, e.u.ID, r.ID, kasir()); err != nil {
		t.Fatal(err)
	}
	if m, err := pg.Unit(ctx, "pkm-barimba", []string{r.ID}); err != nil || len(m) != 0 {
		t.Errorf("unit lain = %v err %v", m, err)
	}
	if m, err := pg.Unit(ctx, e.u.ID, []string{r.ID}); err != nil || len(m) != 1 {
		t.Errorf("unit sendiri = %v err %v", m, err)
	}
	if m, err := pg.Unit(ctx, e.u.ID, nil); err != nil || len(m) != 0 {
		t.Errorf("tanpa ID = %v err %v", m, err)
	}
	if _, err := pg.Ubah(ctx, "R-TIDAK-ADA", func(*tagihan.Tagihan, tagihan.Penomor) error { return nil }, nil); !errors.Is(err, tagihan.ErrTidakAda) {
		t.Errorf("Ubah tagihan tidak ada: err = %v", err)
	}
}

// Nomor berlapis nol ("00001") tidak menyaru sebagai nomor lain: pemeriksaan batal dan indeks unik membandingkan teks, jadi
// trigger mewajibkan bentuk baku persis.
func TestPostgresTagihanNomorBerlapisNolDitolak(t *testing.T) {
	pool := poolUji(t)
	kosongkan(t, pool)
	pg := &tagihan.Postgres{Pool: pool}
	e := baru(t, pg)
	r := e.siap(t)
	tg, _ := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	lunas, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir())
	if err != nil || lunas.NomorKuitansi != "KWR/MANTANGAI/2027/03/0001" {
		t.Fatalf("lunas = %+v err %v", lunas, err)
	}
	if _, err := pg.Ubah(ctx, r.ID, func(t *tagihan.Tagihan, _ tagihan.Penomor) error {
		t.Batal = append(t.Batal, tagihan.Batal{NomorKuitansi: t.NomorKuitansi, Total: t.Total, Metode: t.Metode, Dibayar: t.Dibayar, Alasan: "Uji batal", Waktu: time.Now()})
		t.Status, t.Metode, t.NomorKuitansi, t.Dibayar = tagihan.StatusBelum, "", "", time.Time{}
		return nil
	}, e.efekUji(r.ID)); err != nil {
		t.Fatal(err)
	}
	for _, varian := range []string{"KWR/MANTANGAI/2027/03/00001", "KWR/MANTANGAI/2027/03/000001", "KWR/MANTANGAI/2027/03/0001"} {
		_, err := pg.Ubah(ctx, r.ID, func(t *tagihan.Tagihan, _ tagihan.Penomor) error {
			t.Status, t.Metode, t.NomorKuitansi = tagihan.StatusLunas, tagihan.MetodeTunai, varian
			return nil
		}, e.efekUji(r.ID))
		if !errors.Is(err, tagihan.ErrDitolakDatabase) { // SQLSTATE 42501 dari trigger, dipetakan repositori
			t.Errorf("nomor %s (varian nomor yang sudah dibatalkan): err = %v, want ErrDitolakDatabase", varian, err)
		}
	}
	// Kontrol positif: nomor baku berikutnya dari penghitung tetap diterima.
	tg2, _, _ := e.ly.Ambil(ctx, e.u.ID, r.ID)
	ulang, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg2.Versi, tagihan.MetodeTunai, kasir())
	if err != nil || ulang.NomorKuitansi != "KWR/MANTANGAI/2027/03/0002" {
		t.Errorf("tagih ulang = %q err %v, want KWR/MANTANGAI/2027/03/0002", ulang.NomorKuitansi, err)
	}
}

// ---------- KWR: registri QR di transaksi yang sama ----------

type barisRegistri struct {
	Kode, Jenis, Nomor, Unit, Judul, Faskes, NamaSamar, Penandatangan, Peran, Status, Alasan string
	KunciVersi                                                                               int16
}

func barisKWR(t *testing.T, pool *pgxpool.Pool, nomor string) []barisRegistri {
	t.Helper()
	rows, err := pool.Query(ctx, `SELECT kode, jenis, nomor, facility_id, judul, faskes, nama_samar, penandatangan, peran, status, alasan_status, kunci_versi
	                                FROM dokumen_terbit WHERE jenis = 'KWR' AND nomor = $1 ORDER BY kode`, nomor)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []barisRegistri
	for rows.Next() {
		var b barisRegistri
		if err := rows.Scan(&b.Kode, &b.Jenis, &b.Nomor, &b.Unit, &b.Judul, &b.Faskes, &b.NamaSamar, &b.Penandatangan, &b.Peran, &b.Status, &b.Alasan, &b.KunciVersi); err != nil {
			t.Fatal(err)
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// Bayar mendaftarkan KWR di transaksi yang sama; isinya bebas PII; batal menandai SEMUA versi cetak (rotasi kunci HMAC)
// DIBATALKAN dengan alasan baku; kesalahan pada registri membatalkan seluruh perubahan dan nomor tidak hangus.
func TestPostgresKWRRegistriAtomik(t *testing.T) {
	pool := poolUji(t)
	kosongkan(t, pool)
	pg := &tagihan.Postgres{Pool: pool}
	pen := dokumen.NewPenanda([]byte("kunci-uji-kuitansi-ranap-32-byte"))
	e := baru(t, pg)
	e.ly.Penerbit = dokumen.PenerbitKuitansiRanap(pen)
	r := e.siap(t)
	pasien, _ := e.lk.PasienByID(r.PasienID)
	tg, _ := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	e.atur(time.Now())

	// Registri gagal (kode bukan 22 karakter melanggar CHECK): pembayaran batal seluruhnya, nomor tidak hangus.
	asli := e.ly.Penerbit
	e.ly.Penerbit = func(u loket.Unit, p loket.Pasien) tagihan.EfekDokumen {
		ef := asli(u, p)
		ef.Kode = func(string) string { return "pendek" }
		return ef
	}
	if _, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir()); !errors.Is(err, tagihan.ErrRegistri) {
		t.Fatalf("bayar dengan registri gagal: err = %v, want ErrRegistri", err)
	}
	if got, _, _ := pg.Ambil(ctx, r.ID); got.Status != tagihan.StatusBelum || got.NomorKuitansi != "" || got.Versi != tg.Versi {
		t.Fatalf("tagihan berubah walau registri gagal: %+v", got)
	}
	// Tanpa Penerbit sama sekali: PostgreSQL menolak (gagal-tertutup), bukan mengabaikan registri.
	e.ly.Penerbit = nil
	if _, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir()); !errors.Is(err, tagihan.ErrDokumenWajib) {
		t.Fatalf("bayar tanpa Penerbit: err = %v, want ErrDokumenWajib", err)
	}
	e.ly.Penerbit = asli
	lunas, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir())
	if err != nil || lunas.NomorKuitansi != e.nomor(1) {
		t.Fatalf("bayar sah = %+v err %v, want nomor %s (tidak hangus)", lunas, err, e.nomor(1))
	}

	baris := barisKWR(t, pool, lunas.NomorKuitansi)
	if len(baris) != 1 {
		t.Fatalf("baris registri = %+v, want satu", baris)
	}
	b := baris[0]
	if b.Kode != pen.Kode(dokumen.JenisKuitansiRanap, lunas.NomorKuitansi) || b.Unit != e.u.ID || b.Status != "SAH" || b.Judul != "Kuitansi Retribusi Rawat Inap" ||
		b.Faskes != e.u.Nama || b.Peran != "kasir" || b.KunciVersi != 1 || b.NamaSamar != dokumen.Samarkan(pasien.Nama) {
		t.Errorf("baris registri = %+v", b)
	}
	// Bebas PII: seluruh teks baris tidak memuat nama lengkap, NIK, ID pasien, atau uraian rincian.
	var teks string
	if err := pool.QueryRow(ctx, "SELECT row_to_json(d)::text FROM dokumen_terbit d WHERE kode = $1", b.Kode).Scan(&teks); err != nil {
		t.Fatal(err)
	}
	for _, larang := range []string{pasien.Nama, pasien.NIK, pasien.ID, "Administrasi", "Rp "} {
		if larang != "" && strings.Contains(teks, larang) {
			t.Errorf("registri memuat %q: %s", larang, teks)
		}
	}

	// Rotasi kunci HMAC: versi cetak lain untuk nomor yang sama (kode berbeda). Pembatalan harus menandai SEMUA baris.
	if _, err := pool.Exec(ctx, `INSERT INTO dokumen_terbit (kode, jenis, nomor, facility_id, judul, faskes, terbit_at, sidik_sah, kunci_versi)
	                              VALUES ('ROTASIROTASIROTASIROTA', 'KWR', $1, $2, 'Kuitansi Retribusi Rawat Inap', 'F', now(), true, 2)`, lunas.NomorKuitansi, e.u.ID); err != nil {
		t.Fatal(err)
	}
	// Penjaga 00070: pembatalan dengan efek yang salah sasaran (jenis lain) meninggalkan baris SAH, jadi seluruh transaksi ditolak.
	salah := e.efekUji(r.ID)
	salah.Jenis = "KWT"
	if _, err := pg.Ubah(ctx, r.ID, func(t *tagihan.Tagihan, _ tagihan.Penomor) error {
		t.Batal = append(t.Batal, tagihan.Batal{NomorKuitansi: t.NomorKuitansi, Total: t.Total, Metode: t.Metode, Dibayar: t.Dibayar, Alasan: "Uji penjaga", Waktu: time.Now()})
		t.Status, t.Metode, t.NomorKuitansi, t.Dibayar = tagihan.StatusBelum, "", "", time.Time{}
		return nil
	}, salah); err == nil {
		t.Error("pembatalan yang meninggalkan KWR SAH diterima (penjaga dokumen yatim tidak bekerja)")
	} else if pe := new(pgconn.PgError); !errors.As(err, &pe) || pe.Code != "23000" {
		t.Errorf("err = %v, want SQLSTATE 23000 (integrity_constraint_violation) dari penjaga 00070", err)
	}
	if got, _, _ := pg.Ambil(ctx, r.ID); got.Status != tagihan.StatusLunas || got.NomorKuitansi != lunas.NomorKuitansi {
		t.Fatalf("tagihan berubah walau penjaga menolak: %+v", got)
	}

	e.atur(time.Now())
	if _, err := e.ly.Batalkan(ctx, e.u.ID, r.ID, lunas.Versi, "Salah hitung hari rawat", kasir()); err != nil {
		t.Fatal(err)
	}
	for _, b := range barisKWR(t, pool, lunas.NomorKuitansi) {
		if b.Status != "DIBATALKAN" || b.Alasan != dokumen.AlasanKuitansiBatal || strings.Contains(b.Alasan, "Salah hitung") {
			t.Errorf("baris %s setelah batal = status %s alasan %q, want DIBATALKAN dengan alasan baku", b.Kode, b.Status, b.Alasan)
		}
	}
	// Bayar ulang: baris baru untuk nomor baru; baris lama tetap DIBATALKAN.
	tg2, _, _ := e.ly.Ambil(ctx, e.u.ID, r.ID)
	lunas2, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg2.Versi, tagihan.MetodeQRIS, kasir())
	if err != nil || lunas2.NomorKuitansi != e.nomor(2) {
		t.Fatalf("bayar ulang = %+v err %v", lunas2, err)
	}
	if b2 := barisKWR(t, pool, lunas2.NomorKuitansi); len(b2) != 1 || b2[0].Status != "SAH" {
		t.Errorf("baris nomor baru = %+v", b2)
	}
	for _, b := range barisKWR(t, pool, lunas.NomorKuitansi) {
		if b.Status != "DIBATALKAN" {
			t.Errorf("baris lama %s = %s setelah bayar ulang", b.Kode, b.Status)
		}
	}
}

// Verifikasi KWR terhadap registri PostgreSQL nyata: sah dengan rincian, batal, dan bayar ulang.
func TestPostgresKWRVerifikasi(t *testing.T) {
	pool := poolUji(t)
	kosongkan(t, pool)
	skenarioVerifikasi(t, &tagihan.Postgres{Pool: pool}, &dokumen.Postgres{Pool: pool})
}

// Rekap kas dan verifikasi memakai indeks sebagai pencarian biasa; pastikan kueri rekap tidak memindai tagihan Puskesmas lain.
func TestPostgresRekapTerisolasiPerPuskesmas(t *testing.T) {
	pool := poolUji(t)
	kosongkan(t, pool)
	pg := &tagihan.Postgres{Pool: pool}
	e := baru(t, pg)
	lunas := e.bayarSiap(t, pg, e.siap(t).ID)
	dari := time.Now().Add(-time.Hour)
	sampai := time.Now().Add(time.Hour)
	if h, err := pg.Hari(ctx, "pkm-barimba", dari, sampai); err != nil || len(h.Lunas) != 0 || len(h.Batal) != 0 || h.JKN != 0 {
		t.Errorf("unit lain = %+v err %v", h, err)
	}
	if h, err := pg.Hari(ctx, e.u.ID, dari, sampai); err != nil || len(h.Lunas) != 1 || h.Lunas[0].NomorKuitansi != lunas.NomorKuitansi {
		t.Errorf("unit sendiri = %+v err %v", h, err)
	}
	if _, ada, err := pg.PerNomor(ctx, "pkm-barimba", lunas.NomorKuitansi); err != nil || ada {
		t.Errorf("PerNomor lintas unit: ada %v err %v", ada, err)
	}
	if _, ada, err := pg.PerNomor(ctx, e.u.ID, ""); err != nil || ada {
		t.Errorf("PerNomor kosong: ada %v err %v", ada, err)
	}
}
