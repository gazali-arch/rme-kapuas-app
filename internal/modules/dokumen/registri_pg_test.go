package dokumen

import (
	"context"
	"os"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

// TestPostgresRegistriQR memeriksa tabel dokumen_terbit (migrasi 00067): simpan dan baca ulang, cetak ulang idempoten,
// beberapa kode untuk satu dokumen, perubahan status berdasarkan (jenis, nomor, unit) termasuk nol baris, status aktual
// saat mendaftar, status tidak kembali ke SAH, kolom ringkasan tidak dapat diubah, dan tanpa DELETE/TRUNCATE. Dilewati
// tanpa DATABASE_URL_UJI.
func TestPostgresRegistriQR(t *testing.T) {
	url := os.Getenv("DATABASE_URL_UJI")
	if url == "" {
		t.Skip("DATABASE_URL_UJI kosong; uji PostgreSQL dilewati")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := db.Buka(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrasi(ctx, pool, rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.MigrasiTurun(context.Background(), pool, rmekapuas.Assets); err != nil {
			t.Errorf("migrasi turun: %v", err)
		}
	})
	pg := &Postgres{Pool: pool}
	now := time.Date(2026, 12, 28, 9, 30, 0, 0, time.UTC)
	kodeA, kodeB := "AAAAAAAAAAAAAAAAAAAAAA", "BBBBBBBBBBBBBBBBBBBBBB"
	rg := func(kode string) Ringkasan {
		return Ringkasan{Jenis: JenisKuitansi, Unit: "pkm-mantangai", Info: Info{
			Kode: kode, Jenis: "Kuitansi Retribusi", Nomor: "KW/MANTANGAI/2026/12/0001", Faskes: "Puskesmas Mantangai",
			NamaSamar: "B*** S******", Ditandatangani: true, Penandatangan: "Kasir Puskesmas Mantangai", Peran: "kasir",
			Waktu: now, SidikSah: true}}
	}

	// Simpan dan baca ulang semua kolom ringkasan.
	if err := pg.Daftarkan(ctx, rg(kodeA), now); err != nil {
		t.Fatal(err)
	}
	x, ada, err := pg.CariKode(ctx, kodeA)
	if err != nil || !ada {
		t.Fatalf("CariKode = %v ada=%v", err, ada)
	}
	if x.Jenis != JenisKuitansi || x.Unit != "pkm-mantangai" || x.Status != StatusSah || x.Info.Nomor != "KW/MANTANGAI/2026/12/0001" ||
		x.Info.Jenis != "Kuitansi Retribusi" || x.Info.Faskes != "Puskesmas Mantangai" || x.Info.NamaSamar != "B*** S******" ||
		!x.Info.Ditandatangani || !x.Info.SidikSah || x.Info.Penandatangan != "Kasir Puskesmas Mantangai" || x.Info.Peran != "kasir" ||
		!x.Info.Waktu.Equal(now) || !x.Terbit.Equal(now) || x.Info.Kode != kodeA {
		t.Fatalf("baris = %+v", x)
	}
	if _, ada, err := pg.CariKode(ctx, "ZZZZZZZZZZZZZZZZZZZZZZ"); err != nil || ada {
		t.Errorf("kode tidak terdaftar: ada=%v err=%v", ada, err)
	}

	// Cetak ulang idempoten: satu baris, ringkasan tidak berubah.
	ulang := rg(kodeA)
	ulang.Info.NamaSamar = "X***"
	if err := pg.Daftarkan(ctx, ulang, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM dokumen_terbit WHERE kode = $1", kodeA).Scan(&n); err != nil || n != 1 {
		t.Fatalf("baris setelah cetak ulang = %d err=%v", n, err)
	}
	if y, _, _ := pg.CariKode(ctx, kodeA); y.Info.NamaSamar != "B*** S******" || !y.Terbit.Equal(now) {
		t.Errorf("cetak ulang mengubah ringkasan: %+v", y)
	}

	// Satu dokumen boleh punya lebih dari satu kode (rotasi kunci lalu cetak ulang): bukan UNIQUE (jenis, nomor, unit).
	if err := pg.Daftarkan(ctx, rg(kodeB), now); err != nil {
		t.Fatalf("kode kedua untuk dokumen yang sama: %v", err)
	}

	// UbahStatus berlaku untuk semua kode dokumen itu; nol baris bukan galat; hanya DIBATALKAN/DIGANTI yang boleh.
	if n, err := pg.UbahStatus(ctx, JenisKuitansi, "KW/BELUM/DICETAK", "pkm-mantangai", StatusDibatalkan, "uji", now); err != nil || n != 0 {
		t.Errorf("UbahStatus dokumen belum pernah dicetak = %d, %v; want 0 baris tanpa galat", n, err)
	}
	if _, err := pg.UbahStatus(ctx, JenisKuitansi, "KW/MANTANGAI/2026/12/0001", "pkm-mantangai", StatusSah, "", now); err == nil {
		t.Error("UbahStatus ke SAH harus ditolak")
	}
	if n, err := pg.UbahStatus(ctx, JenisKuitansi, "KW/MANTANGAI/2026/12/0001", "pkm-palingkau", StatusDibatalkan, "unit lain", now); err != nil || n != 0 {
		t.Errorf("UbahStatus unit lain = %d, %v; want 0 baris", n, err)
	}
	if n, err := pg.UbahStatus(ctx, JenisKuitansi, "KW/MANTANGAI/2026/12/0001", "pkm-mantangai", StatusDibatalkan, "Salah rincian", now.Add(time.Minute)); err != nil || n != 2 {
		t.Fatalf("UbahStatus = %d, %v; want 2 baris", n, err)
	}
	for _, k := range []string{kodeA, kodeB} {
		y, _, _ := pg.CariKode(ctx, k)
		if y.Status != StatusDibatalkan || y.Alasan != "Salah rincian" || y.Info.Status != StatusDibatalkan {
			t.Errorf("kode %s: status %q alasan %q", k, y.Status, y.Alasan)
		}
	}
	// Sudah tidak SAH: panggilan kedua tidak mengubah apa pun.
	if n, err := pg.UbahStatus(ctx, JenisKuitansi, "KW/MANTANGAI/2026/12/0001", "pkm-mantangai", StatusDiganti, "lain", now); err != nil || n != 0 {
		t.Errorf("UbahStatus kedua = %d, %v; want 0 baris", n, err)
	}

	// Cetak ulang dokumen yang sudah dibatalkan tidak mengembalikan status ke SAH.
	if err := pg.Daftarkan(ctx, rg(kodeA), now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if y, _, _ := pg.CariKode(ctx, kodeA); y.Status != StatusDibatalkan {
		t.Errorf("cetak ulang mengembalikan status ke %q", y.Status)
	}

	// Pendaftaran memakai status aktual (dikoreksi sebelum pernah dicetak), bukan SAH tetap. Status SAH yang sudah ada
	// bergeser ke DIBATALKAN bila dicetak ulang saat dokumen sudah dibatalkan.
	kodeC := "CCCCCCCCCCCCCCCCCCCCCC"
	sb := Ringkasan{Jenis: JenisSBBK, Unit: "gfk-kapuas", Status: StatusDibatalkan, Alasan: "Salah tujuan", Info: Info{
		Kode: kodeC, Jenis: "Surat Bukti Barang Keluar (SBBK)", Nomor: "SBBK/GFK/2026/0001", Faskes: NamaGFK, NamaSamar: "Tujuan: Puskesmas Palingkau"}}
	if err := pg.Daftarkan(ctx, sb, now); err != nil {
		t.Fatal(err)
	}
	if y, _, _ := pg.CariKode(ctx, kodeC); y.Status != StatusDibatalkan || y.Alasan != "Salah tujuan" || y.Info.Ditandatangani || !y.Info.Waktu.IsZero() {
		t.Errorf("baris SBBK terkoreksi = %+v", y)
	}
	kodeD := "DDDDDDDDDDDDDDDDDDDDDD"
	sah := sb
	sah.Status, sah.Alasan, sah.Info.Kode, sah.Info.Nomor = StatusSah, "", kodeD, "SBBK/GFK/2026/0002"
	if err := pg.Daftarkan(ctx, sah, now); err != nil {
		t.Fatal(err)
	}
	dikoreksi := sah
	dikoreksi.Status, dikoreksi.Alasan = StatusDibatalkan, "Dikoreksi kemudian"
	if err := pg.Daftarkan(ctx, dikoreksi, now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if y, _, _ := pg.CariKode(ctx, kodeD); y.Status != StatusDibatalkan || y.Alasan != "Dikoreksi kemudian" {
		t.Errorf("SAH menjadi DIBATALKAN lewat pendaftaran ulang: %+v", y)
	}
	if err := pg.Daftarkan(ctx, Ringkasan{Jenis: JenisSBBK, Unit: "gfk-kapuas", Status: "BASI", Info: Info{Kode: "EEEEEEEEEEEEEEEEEEEEEE", Nomor: "N"}}, now); err == nil {
		t.Error("status tidak dikenal harus ditolak")
	}

	// Dicetak sebelum ditandatangani, lalu dicetak ulang setelah ditandatangani: tanda tangan dilengkapi sekali, tidak
	// bisa diganti lagi.
	kodeJ := "JJJJJJJJJJJJJJJJJJJJJJ"
	belum := Ringkasan{Jenis: JenisSKL, Unit: "pkm-mantangai", Info: Info{Kode: kodeJ, Jenis: "Keterangan Lahir", Nomor: "SKL/MANTANGAI/2026/0001", Faskes: "Puskesmas Mantangai", NamaSamar: "Bayi dari S***"}}
	if err := pg.Daftarkan(ctx, belum, now); err != nil {
		t.Fatal(err)
	}
	if y, _, _ := pg.CariKode(ctx, kodeJ); y.Info.Ditandatangani || y.Info.SidikSah || y.Info.Penandatangan != "" || !y.Info.Waktu.IsZero() {
		t.Fatalf("SKL belum ditandatangani: %+v", y)
	}
	ttd := belum
	ttd.Info.Ditandatangani, ttd.Info.SidikSah, ttd.Info.Penandatangan, ttd.Info.Peran, ttd.Info.Waktu = true, true, "bd. Contoh A", "bidan", now.Add(time.Hour)
	if err := pg.Daftarkan(ctx, ttd, now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if y, _, _ := pg.CariKode(ctx, kodeJ); !y.Info.Ditandatangani || !y.Info.SidikSah || y.Info.Penandatangan != "bd. Contoh A" || y.Info.Peran != "bidan" || !y.Info.Waktu.Equal(now.Add(time.Hour)) || !y.Terbit.Equal(now) {
		t.Fatalf("SKL setelah ditandatangani: %+v", y)
	}
	lain := ttd
	lain.Info.Penandatangan = "bd. Lain"
	if err := pg.Daftarkan(ctx, lain, now.Add(3*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if y, _, _ := pg.CariKode(ctx, kodeJ); y.Info.Penandatangan != "bd. Contoh A" {
		t.Errorf("tanda tangan diganti oleh cetak ulang: %q", y.Info.Penandatangan)
	}
	if _, err := pool.Exec(ctx, "UPDATE dokumen_terbit SET penandatangan = 'Orang Lain' WHERE kode = $1", kodeJ); err == nil {
		t.Error("UPDATE penandatangan setelah ditandatangani harus ditolak")
	}
	if _, err := pool.Exec(ctx, "UPDATE dokumen_terbit SET alasan_status = 'diubah' WHERE kode = $1", kodeJ); err == nil {
		t.Error("alasan status tidak boleh berubah tanpa status")
	}

	// Batasan skema: kode 22 karakter, jenis dikenal, fasilitas ada.
	for nama, buruk := range map[string]Ringkasan{
		"kode pendek":     {Jenis: JenisKuitansi, Unit: "pkm-mantangai", Info: Info{Kode: "PENDEK", Nomor: "N"}},
		"jenis asing":     {Jenis: "XXX", Unit: "pkm-mantangai", Info: Info{Kode: "FFFFFFFFFFFFFFFFFFFFFF", Nomor: "N"}},
		"fasilitas asing": {Jenis: JenisKuitansi, Unit: "pkm-tidak-ada", Info: Info{Kode: "GGGGGGGGGGGGGGGGGGGGGG", Nomor: "N"}},
		"nomor kosong":    {Jenis: JenisKuitansi, Unit: "pkm-mantangai", Info: Info{Kode: "HHHHHHHHHHHHHHHHHHHHHH"}},
	} {
		if err := pg.Daftarkan(ctx, buruk, now); err == nil {
			t.Errorf("%s harus ditolak", nama)
		}
	}

	// Kolom ringkasan tidak dapat diubah; status tidak kembali ke SAH; tanpa DELETE/TRUNCATE.
	if _, err := pool.Exec(ctx, "UPDATE dokumen_terbit SET nama_samar = 'Nama Asli' WHERE kode = $1", kodeA); err == nil {
		t.Error("UPDATE kolom ringkasan harus ditolak")
	}
	if _, err := pool.Exec(ctx, "UPDATE dokumen_terbit SET nomor = 'X' WHERE kode = $1", kodeA); err == nil {
		t.Error("UPDATE nomor harus ditolak")
	}
	if _, err := pool.Exec(ctx, "UPDATE dokumen_terbit SET status = 'SAH' WHERE kode = $1", kodeA); err == nil {
		t.Error("status tidak boleh kembali ke SAH")
	}
	if _, err := pool.Exec(ctx, "UPDATE dokumen_terbit SET status = 'DIGANTI' WHERE kode = $1", kodeA); err == nil {
		t.Error("status DIBATALKAN tidak boleh berganti ke DIGANTI")
	}
	if _, err := pool.Exec(ctx, "DELETE FROM dokumen_terbit"); err == nil {
		t.Error("DELETE dokumen_terbit harus ditolak")
	}
	if _, err := pool.Exec(ctx, "TRUNCATE dokumen_terbit"); err == nil {
		t.Error("TRUNCATE dokumen_terbit harus ditolak")
	}
}
