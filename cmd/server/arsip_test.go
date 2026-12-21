package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/config"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/loket"
	"github.com/gazali-arch/rme-kapuas-app/internal/modules/rajal"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

// TestPostgresRekamMedisArsip: kunjungan di luar jendela memori 90 hari dibaca dari database menurut rentang tahun;
// kunjungan arsip Puskesmas lain tetap tertutup sampai alasan ditulis.
func TestPostgresRekamMedisArsip(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL_UJI")
	if dsn == "" {
		t.Skip("DATABASE_URL_UJI kosong; uji PostgreSQL dilewati")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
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
		if _, err := pool.Exec(context.Background(), `DELETE FROM user_recovery_codes; DELETE FROM user_roles; DELETE FROM users`); err != nil {
			t.Errorf("hapus akun uji: %v", err)
		}
		if err := db.MigrasiTurun(context.Background(), pool, rmekapuas.Assets); err != nil {
			t.Errorf("migrasi turun: %v", err)
		}
	})
	t.Setenv("APP_ENV", "staging")
	cfg := config.Load()
	cfg.Env, cfg.Version, cfg.DemoPassword = "staging", "uji", "demo"
	h, err := newHandler(cfg, hasherUji{}, pool)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	lk, rj := &loket.Postgres{Pool: pool}, &rajal.Postgres{Pool: pool}
	arsip := func(id, unit string, hari int, keluhan string) {
		t.Helper()
		w := time.Now().AddDate(0, 0, -hari).Truncate(time.Microsecond)
		k := loket.Kunjungan{ID: id, PasienID: "P-0001", PoliKode: "UMUM", Nakes: "dr. Contoh A", Penjamin: "UMUM", Jenis: "Sakit",
			Nomor: "U-099", Tanggal: w.In(loket.WIB).Format("2006-01-02"), Daftar: w, Status: "SELESAI"}
		if err := lk.SimpanKunjungan(ctx, k, unit); err != nil {
			t.Fatal(err)
		}
		e := rajal.Encounter{VID: id, Fields: map[string]string{"keluhan_utama": keluhan}, Selesai: true, SelesaiAt: w.Add(time.Hour)}
		if err := rj.SimpanPemeriksaan(ctx, e, w); err != nil {
			t.Fatal(err)
		}
	}
	arsip("V-ARSIP-1", "pkm-mantangai", 400, "Keluhan arsip Mantangai")
	arsip("V-ARSIP-2", "pkm-palingkau", 800, "Keluhan arsip Palingkau")
	arsip("V-ARSIP-3", "pkm-mantangai", 3000, "Keluhan arsip delapan tahun")

	dok := masuk(t, srv, "dokter1")
	dok.get(t, "/rme/unit?u=pkm-mantangai", nil)
	_, page, _ := dok.get(t, "/rme/poli/rm/P-0001?tahun=5", nil)
	for _, want := range []string{"Keluhan arsip Mantangai", "Riwayat 5 tahun terakhir", "1 kunjungan di Puskesmas lain"} {
		if !strings.Contains(page, want) {
			t.Errorf("arsip 5 tahun tanpa %q", want)
		}
	}
	for _, tidak := range []string{"Keluhan arsip Palingkau", "Keluhan arsip delapan tahun"} {
		if strings.Contains(page, tidak) {
			t.Errorf("arsip 5 tahun tidak boleh memuat %q", tidak)
		}
	}
	if _, page, _ := dok.get(t, "/rme/poli/rm/P-0001?tahun=1", nil); strings.Contains(page, "Keluhan arsip Mantangai") {
		t.Error("rentang 1 tahun tidak boleh memuat kunjungan 400 hari lalu")
	}
	if _, page, _ := dok.get(t, "/rme/poli/rm/P-0001?tahun=10", nil); !strings.Contains(page, "Keluhan arsip delapan tahun") {
		t.Error("rentang 10 tahun harus memuat kunjungan 8 tahun lalu")
	}
	code, page := dok.post(t, "/rme/poli/rm-lintas?tahun=5", map[string][]string{"pid": {"P-0001"}, "alasan": {"pasien pindah, perlu riwayat lama"}}, nil)
	if code != http.StatusOK || !strings.Contains(page, "Keluhan arsip Palingkau") {
		t.Errorf("buka arsip Puskesmas lain = %d", code)
	}
}
