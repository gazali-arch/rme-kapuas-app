package audit_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/audit"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

// TestPostgres berjalan hanya bila DATABASE_URL_UJI diisi (CI job migrasi). Database itu dikosongkan.
func TestPostgres(t *testing.T) {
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
	t.Cleanup(pool.Close) // didaftarkan lebih dulu agar berjalan paling akhir, setelah migrasi turun
	if err := db.Migrasi(ctx, pool, rmekapuas.Assets); err != nil {
		t.Fatal(err)
	}
	if err := db.Migrasi(ctx, pool, rmekapuas.Assets); err != nil {
		t.Fatalf("migrasi kedua harus tanpa perubahan: %v", err)
	}
	t.Cleanup(func() {
		if err := db.MigrasiTurun(context.Background(), pool, rmekapuas.Assets); err != nil {
			t.Errorf("migrasi turun: %v", err)
		}
	})

	var nDesa, nPkm int
	if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM desa), (SELECT count(*) FROM wilayah_kerja WHERE berlaku @> current_date)`).Scan(&nDesa, &nPkm); err != nil {
		t.Fatal(err)
	}
	if nDesa != 231 || nPkm != 231 {
		t.Errorf("seed wilayah: desa %d, wilayah kerja %d; seharusnya 231", nDesa, nPkm)
	}

	p := &audit.Postgres{Pool: pool}
	t0 := time.Now()
	for i, a := range []string{"LOGIN", "CREATE pasien", "LOGOUT"} {
		e := audit.Entri{Waktu: t0.Add(time.Duration(i) * time.Second), UserID: "6f1c2a4e-0000-4000-8000-000000000001", Username: "loket.uji",
			FacilityID: "pkm-mantangai", Peran: "loket_kasir", Aksi: a, Target: "uji"}
		if err := p.Catat(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.Catat(ctx, audit.Entri{UserID: "demo-bukan-uuid", FacilityID: "pkm-palingkau", Peran: "dokter", Aksi: "LOGIN"}); err != nil {
		t.Fatalf("ID akun bukan UUID harus tetap tercatat (tanpa user_id): %v", err)
	}
	got, err := p.Terbaru(ctx, "pkm-mantangai", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Aksi != "LOGOUT" || got[1].Aksi != "CREATE pasien" || got[0].Peran != "loket_kasir" ||
		got[0].UserID != "6f1c2a4e-0000-4000-8000-000000000001" || got[0].Username != "loket.uji" || got[0].FacilityID != "pkm-mantangai" {
		t.Fatalf("Terbaru = %+v", got)
	}
	if lain, _ := p.Terbaru(ctx, "pkm-palingkau", 10); len(lain) != 1 || lain[0].Aksi != "LOGIN" || lain[0].UserID != "" {
		t.Errorf("isolasi antar-Puskesmas: Palingkau = %+v", lain)
	}
	for _, q := range []string{`UPDATE audit_logs SET action = 'X'`, `DELETE FROM audit_logs`} {
		_, err := pool.Exec(ctx, q)
		if err == nil || !strings.Contains(err.Error(), "tidak dapat diubah") {
			t.Errorf("%s harus ditolak, galat = %v", q, err)
		}
	}
}
