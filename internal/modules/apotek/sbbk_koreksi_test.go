package apotek_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/apotek"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

func totalStokKFA(s *apotek.Store, unit, kfa string) int {
	n := 0
	for _, b := range s.Stok(unit) {
		if b.KFA == kfa {
			n += b.Jumlah
		}
	}
	return n
}

func TestSBBKKoreksiBalikStokDanBalapan(t *testing.T) {
	s := store(t)
	ctx := context.Background()
	const tujuan = "pkm-mantangai"
	kfa := s.Katalog().KFAPaket()[0]
	oleh := audit.Pelaku{UserID: "u-gfk", FacilityID: apotek.UnitGFK, Peran: "gfk"}

	gfkAwal := totalStokKFA(s, apotek.UnitGFK, kfa)
	pkmAwal := totalStokKFA(s, tujuan, kfa)

	sb, err := s.KirimSBBK(ctx, apotek.PermintaanSBBK{Asal: apotek.UnitGFK, Tujuan: tujuan, Jumlah: map[string]int{kfa: 120}, OlehNama: "GFK Uji"}, oleh)
	if err != nil {
		t.Fatalf("KirimSBBK: %v", err)
	}
	if totalStokKFA(s, apotek.UnitGFK, kfa) != gfkAwal-120 || totalStokKFA(s, tujuan, kfa) != pkmAwal+120 {
		t.Fatal("stok sesudah SBBK tidak sesuai")
	}

	// Validasi alasan pendek dan SBBK fiktif.
	if _, err := s.KoreksiSBBK(ctx, sb.Nomor, "abc", "GFK Uji", oleh); !errors.Is(err, apotek.ErrAlasan) {
		t.Errorf("alasan pendek = %v, want ErrAlasan", err)
	}
	if _, err := s.KoreksiSBBK(ctx, "SBBK/TIDAK/ADA/0001", "salah tujuan kirim", "GFK Uji", oleh); !errors.Is(err, apotek.ErrSBBKTidak) {
		t.Errorf("nomor palsu = %v, want ErrSBBKTidak", err)
	}

	// Balapan 6 goroutine serentak: tepat 1 berhasil, 5 ErrSBBKSudahDikoreksi.
	const n = 6
	var wg sync.WaitGroup
	var mu sync.Mutex
	mulai := make(chan struct{})
	sukses, sudah := 0, 0
	var nomorKor string
	for range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-mulai
			kor, kerr := s.KoreksiSBBK(ctx, sb.Nomor, "salah pilih puskesmas", "GFK Uji", oleh)
			mu.Lock()
			defer mu.Unlock()
			switch {
			case kerr == nil:
				sukses++
				nomorKor = kor.Nomor
			case errors.Is(kerr, apotek.ErrSBBKSudahDikoreksi):
				sudah++
			default:
				t.Errorf("galat tak terduga: %v", kerr)
			}
		}()
	}
	close(mulai)
	wg.Wait()
	if sukses != 1 || sudah != n-1 {
		t.Fatalf("balapan koreksi SBBK: sukses=%d sudah=%d; want 1 dan %d", sukses, sudah, n-1)
	}
	if nomorKor == "" {
		t.Fatal("nomor koreksi kosong")
	}
	if totalStokKFA(s, apotek.UnitGFK, kfa) != gfkAwal || totalStokKFA(s, tujuan, kfa) != pkmAwal {
		t.Errorf("stok setelah koreksi tidak kembali utuh: gfk=%d (want %d) pkm=%d (want %d)",
			totalStokKFA(s, apotek.UnitGFK, kfa), gfkAwal, totalStokKFA(s, tujuan, kfa), pkmAwal)
	}
	if got, ok := s.SBBKKoreksiBySBBK(sb.Nomor); !ok || got.Nomor != nomorKor {
		t.Errorf("SBBKKoreksiBySBBK tidak menemukan catatan koreksi %q", nomorKor)
	}

	// Kasus stok tujuan sudah berkurang -> ditolak atomik tanpa mengubah stok.
	sb2, err := s.KirimSBBK(ctx, apotek.PermintaanSBBK{Asal: apotek.UnitGFK, Tujuan: tujuan, Jumlah: map[string]int{kfa: 100}, OlehNama: "GFK Uji"}, oleh)
	if err != nil {
		t.Fatalf("KirimSBBK 2: %v", err)
	}
	var batchID int64
	var jmlBatch int
	for _, b := range s.Stok(tujuan) {
		if b.KFA == kfa && b.Batch == sb2.Item[0].Batch {
			batchID, jmlBatch = b.ID, b.Jumlah
		}
	}
	if err := s.Koreksi(ctx, tujuan, batchID, jmlBatch-50, apotek.JenisKoreksi, "dipakai uji stok kurang", "Apt", audit.Pelaku{UserID: "u-apo", FacilityID: tujuan, Peran: "apoteker_unit"}); err != nil {
		t.Fatalf("kurangi stok tujuan: %v", err)
	}
	gfkSebelumGagal := totalStokKFA(s, apotek.UnitGFK, kfa)
	if _, err := s.KoreksiSBBK(ctx, sb2.Nomor, "batal terlambat", "GFK Uji", oleh); !errors.Is(err, apotek.ErrSBBKKoreksiStok) {
		t.Errorf("stok tujuan kurang = %v, want ErrSBBKKoreksiStok", err)
	}
	if totalStokKFA(s, apotek.UnitGFK, kfa) != gfkSebelumGagal {
		t.Error("kegagalan koreksi tidak boleh mengubah stok GFK")
	}
}

func TestPostgresSBBKKoreksi(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL_UJI")
	if dsn == "" {
		t.Skip("DATABASE_URL_UJI kosong; uji PostgreSQL dilewati")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := db.Buka(ctx, dsn)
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
	pg := &apotek.Postgres{Pool: pool}
	now := time.Now().Truncate(time.Microsecond)
	ed := now.AddDate(1, 0, 0)
	const kfa, tujuan = "92001267", "pkm-mantangai"
	idGFK, err := pg.TambahStok(ctx, apotek.Batch{Unit: apotek.UnitGFK, KFA: kfa, Nama: "Paracetamol", Batch: "KOR1", ED: ed, Jumlah: 80})
	if err != nil {
		t.Fatal(err)
	}
	item := []apotek.ItemSBBK{{KFA: kfa, Nama: "Paracetamol", Batch: "KOR1", ED: ed, Jumlah: 30, SumberID: idGFK}}
	sbNomor, _, err := pg.KirimSBBK(ctx, apotek.SBBK{Asal: apotek.UnitGFK, Tujuan: tujuan, Waktu: now, Oleh: "GFK", Item: item})
	if err != nil {
		t.Fatal(err)
	}
	tahun := now.In(loket.WIB).Year()
	kor := apotek.SBBKKoreksi{SBBKNomor: sbNomor, Asal: apotek.UnitGFK, Tujuan: tujuan, Alasan: "salah tujuan kirim", Oleh: "GFK", Waktu: now, Item: item}
	korNomor, _, err := pg.KoreksiSBBK(ctx, kor)
	if err != nil || korNomor != fmt.Sprintf("SBBK-KOR/GFK/%d/0001", tahun) {
		t.Fatalf("KoreksiSBBK = %q %v", korNomor, err)
	}
	// Koreksi ganda wajib ditolak ErrSBBKSudahDikoreksi.
	if _, _, err := pg.KoreksiSBBK(ctx, kor); !errors.Is(err, apotek.ErrSBBKSudahDikoreksi) {
		t.Errorf("koreksi ganda = %v, want ErrSBBKSudahDikoreksi", err)
	}
	// Verifikasi stok GFK kembali 80 dan Puskesmas 0.
	semua, err := pg.MuatStok(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var gfkStok, pkmStok int
	for _, b := range semua {
		if b.Unit == apotek.UnitGFK && b.KFA == kfa {
			gfkStok += b.Jumlah
		}
		if b.Unit == tujuan && b.KFA == kfa {
			pkmStok += b.Jumlah
		}
	}
	if gfkStok != 80 || pkmStok != 0 {
		t.Errorf("stok setelah koreksi PG: gfk=%d pkm=%d, want 80 dan 0", gfkStok, pkmStok)
	}
	// Tabel append-only: UPDATE dan DELETE wajib ditolak trigger.
	if _, err := pool.Exec(ctx, "UPDATE sbbk_koreksi SET alasan = 'ubah'"); err == nil {
		t.Error("sbbk_koreksi tidak boleh diubah")
	}
	if _, err := pool.Exec(ctx, "DELETE FROM sbbk_koreksi"); err == nil {
		t.Error("sbbk_koreksi tidak boleh dihapus")
	}
	// Pembacaan MuatSBBKKoreksi & SBBKKoreksiBySBBK.
	daftar, err := pg.MuatSBBKKoreksi(ctx, now.Add(-time.Hour))
	if err != nil || len(daftar) != 1 || daftar[0].Nomor != korNomor {
		t.Errorf("MuatSBBKKoreksi = %+v %v", daftar, err)
	}
	if x, ok, err := pg.SBBKKoreksiBySBBK(ctx, sbNomor); err != nil || !ok || x.Nomor != korNomor {
		t.Errorf("SBBKKoreksiBySBBK = %+v %v %v", x, ok, err)
	}
}
