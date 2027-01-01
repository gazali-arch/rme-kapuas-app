package tagihan_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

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

// Trigger database menolak perubahan pada tagihan LUNAS, DELETE, dan total yang tidak sama dengan rincian, apa pun
// yang dikirim aplikasi.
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
	for nama, q := range map[string]string{
		"ubah rincian lunas":  "UPDATE tagihan_ranap SET total = 1, items = '[]', versi = versi + 1 WHERE rawat_id = $1",
		"ubah total lunas":    "UPDATE tagihan_ranap SET total = total + 1, versi = versi + 1 WHERE rawat_id = $1",
		"hapus":               "DELETE FROM tagihan_ranap WHERE rawat_id = $1",
		"kosongkan nomor":     "UPDATE tagihan_ranap SET nomor_kuitansi = '', versi = versi + 1 WHERE rawat_id = $1",
		"ganti penjamin":      "UPDATE tagihan_ranap SET penjamin = 'BPJS', versi = versi + 1 WHERE rawat_id = $1",
		"tanpa naik versi":    "UPDATE tagihan_ranap SET diubah_at = now() WHERE rawat_id = $1",
		"batal tanpa catatan": "UPDATE tagihan_ranap SET status = 'BELUM', metode = '', nomor_kuitansi = '', dibayar_at = NULL, versi = versi + 1 WHERE rawat_id = $1",
		"pindah ke JKN":       "UPDATE tagihan_ranap SET status = 'DITANGGUNG_JKN', versi = versi + 1 WHERE rawat_id = $1",
	} {
		if _, err := pool.Exec(ctx, q, r.ID); err == nil {
			t.Errorf("%s: database menerima perintah yang seharusnya ditolak", nama)
		}
	}
	got, _, _ := pg.Ambil(ctx, r.ID)
	if got.Total != lunas.Total || got.Status != tagihan.StatusLunas || got.NomorKuitansi != lunas.NomorKuitansi {
		t.Errorf("tagihan berubah: %+v", got)
	}
}

// Jalur pembatalan hari yang sama (dipakai PR berikutnya) sudah diizinkan database: bentuk JSON Batal dari Go cocok dengan
// trigger, kuitansi lama pindah ke riwayat, rincian dapat direvisi, dan tagihan ulang mendapat nomor baru.
func TestPostgresTagihanPembatalanHariSama(t *testing.T) {
	pool := poolUji(t)
	kosongkan(t, pool)
	pg := &tagihan.Postgres{Pool: pool}
	e := baru(t, pg)
	r := e.siap(t)
	tg, _ := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	e.atur(time.Now()) // jam dinding: trigger membandingkan dengan now() database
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
	// Revisi rincian lalu tagih ulang: nomor baru, nomor lama tidak dipakai lagi.
	revisi, err := e.ly.TambahManual(ctx, e.u.ID, r.ID, buka.Versi, "E.7", 1, kasir())
	if err != nil {
		t.Fatal(err)
	}
	ulang, err := e.ly.Bayar(ctx, e.u.ID, r.ID, revisi.Versi, tagihan.MetodeQRIS, kasir())
	if err != nil {
		t.Fatal(err)
	}
	if ulang.NomorKuitansi == lunas.NomorKuitansi || ulang.NomorKuitansi == "" || len(ulang.Batal) != 1 || ulang.Total != lunas.Total+800000 {
		t.Errorf("tagih ulang = %+v", ulang)
	}
	// Riwayat batal tidak dapat dihapus lewat jalur mana pun.
	if _, err := pool.Exec(ctx, "UPDATE tagihan_ranap SET batal = '[]', versi = versi + 1 WHERE rawat_id = $1", r.ID); err == nil {
		t.Error("riwayat batal dapat dihapus")
	}
}

// Pembatalan di luar hari pembayaran ditolak database.
func TestPostgresTagihanPembatalanHariLainDitolak(t *testing.T) {
	pool := poolUji(t)
	kosongkan(t, pool)
	pg := &tagihan.Postgres{Pool: pool}
	e := baru(t, pg)
	r := e.siap(t)
	tg, _ := e.ly.Buka(ctx, e.u.ID, r.ID, kasir())
	e.atur(time.Now().Add(-48 * time.Hour)) // dibayar dua hari lalu menurut jam aplikasi
	lunas, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir())
	if err != nil {
		t.Fatal(err)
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
	e.atur(wib(2026, 3, 9, 14))
	lunas, err := e.ly.Bayar(ctx, e.u.ID, r.ID, tg.Versi, tagihan.MetodeTunai, kasir())
	if err != nil || lunas.NomorKuitansi != "KWR/MANTANGAI/2026/03/0001" {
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
