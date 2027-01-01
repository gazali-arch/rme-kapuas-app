package tagihan_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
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
		})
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
	buka, err := pg.Ubah(ctx, r.ID, batalkan)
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
	})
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
	})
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
	})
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
	if _, err := pg.Ubah(ctx, "R-TIDAK-ADA", func(*tagihan.Tagihan, tagihan.Penomor) error { return nil }); !errors.Is(err, tagihan.ErrTidakAda) {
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
	}); err != nil {
		t.Fatal(err)
	}
	for _, varian := range []string{"KWR/MANTANGAI/2027/03/00001", "KWR/MANTANGAI/2027/03/000001", "KWR/MANTANGAI/2027/03/0001"} {
		_, err := pg.Ubah(ctx, r.ID, func(t *tagihan.Tagihan, _ tagihan.Penomor) error {
			t.Status, t.Metode, t.NomorKuitansi = tagihan.StatusLunas, tagihan.MetodeTunai, varian
			return nil
		})
		var pe *pgconn.PgError
		if !errors.As(err, &pe) || pe.Code != "42501" {
			t.Errorf("nomor %s (varian nomor yang sudah dibatalkan): err = %v, want SQLSTATE 42501", varian, err)
		}
	}
	// Kontrol positif: nomor baku berikutnya dari penghitung tetap diterima.
	tg2, _, _ := e.ly.Ambil(ctx, e.u.ID, r.ID)
	ulang, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg2.Versi, tagihan.MetodeTunai, kasir())
	if err != nil || ulang.NomorKuitansi != "KWR/MANTANGAI/2027/03/0002" {
		t.Errorf("tagih ulang = %q err %v, want KWR/MANTANGAI/2027/03/0002", ulang.NomorKuitansi, err)
	}
}
