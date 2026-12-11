package loket_test

import (
	"context"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"os"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

// TestPostgresPenyimpan menyimpan pasien darurat, kunjungan, dan pembayaran ke PostgreSQL lalu memuatnya ulang.
func TestPostgresPenyimpan(t *testing.T) {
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
	pg := &loket.Postgres{Pool: pool}
	csvTarif := newStore(t).Tarif
	s := newStore(t)
	if err := s.PakaiPenyimpan(ctx, pg, true); err != nil {
		t.Fatal(err)
	}
	if len(s.Tarif) != len(csvTarif) || len(s.Tarif) != 144 {
		t.Fatalf("tarif dari database = %d baris, CSV = %d", len(s.Tarif), len(csvTarif))
	}
	for i := range csvTarif {
		if s.Tarif[i] != csvTarif[i] {
			t.Errorf("tarif baris %d: database %+v, CSV %+v", i+1, s.Tarif[i], csvTarif[i])
		}
	}
	u := s.UnitByID("pkm-mantangai")
	// Pasien darurat: tanpa NIK, jenis kelamin, dan tanggal lahir.
	p, err := s.TambahPasien(loket.Pasien{Nama: "Tanpa Identitas Dummy", UmurPerkiraan: 40, Darurat: true, StatusBPJS: "-"}, audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	k, err := s.DaftarKunjungan(u, p.ID, "UMUM", "dr. Contoh A", "UMUM", "Sakit", audit.Sebagai("loket_kasir"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.TambahItem(k.ID, "A.1", 1, audit.Sebagai("loket_kasir")); err != nil {
		t.Fatal(err)
	}
	if err := s.Bayar(u, k.ID, "Tunai", audit.Sebagai("loket_kasir")); err != nil {
		t.Fatal(err)
	}
	if err := s.UbahStatus(k.ID, "BATAL", audit.Sebagai("loket_kasir")); err != nil {
		t.Fatal(err)
	}
	asli, _ := s.KunjunganByID(k.ID)

	s2 := newStore(t)
	if err := s2.PakaiPenyimpan(ctx, pg, true); err != nil {
		t.Fatal(err)
	}
	p2, ok := s2.PasienByID(p.ID)
	if !ok || p2.Nama != p.Nama || p2.UmurPerkiraan != 40 || !p2.Darurat || p2.JK != "" || !p2.TglLahir.IsZero() {
		t.Fatalf("pasien darurat termuat = %+v", p2)
	}
	b, ok := s2.KunjunganByID(k.ID)
	if !ok {
		t.Fatal("kunjungan tidak termuat")
	}
	if b.K.Status != "BATAL" || b.K.Nomor != asli.K.Nomor || b.K.Bayar.Total != asli.K.Bayar.Total ||
		b.K.Bayar.NoKuitansi != asli.K.Bayar.NoKuitansi || len(b.K.Bayar.Items) != len(asli.K.Bayar.Items) ||
		!b.K.Daftar.Equal(asli.K.Daftar) {
		t.Errorf("kunjungan termuat berbeda:\n got %+v\nwant %+v", b.K, asli.K)
	}
	if b.K.Bayar.Dibayar.IsZero() {
		t.Error("waktu bayar hilang")
	}
	if s2.UnitKunjungan(k.ID) != "pkm-mantangai" {
		t.Errorf("unit kunjungan = %q", s2.UnitKunjungan(k.ID))
	}
}
