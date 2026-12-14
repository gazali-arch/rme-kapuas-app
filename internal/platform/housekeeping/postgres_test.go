package housekeeping

import (
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"testing"
	"time"

	rmekapuas "github.com/gazali-arch/rme-kapuas-app"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/db"
)

func TestPostgresHousekeeping(t *testing.T) {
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
	username := fmt.Sprintf("housekeeping-test-%d", time.Now().UnixNano())
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM users WHERE username = $1`, username); err != nil {
			t.Errorf("hapus akun dummy: %v", err)
		}
		if err := db.MigrasiTurun(context.Background(), pool, rmekapuas.Assets); err != nil {
			t.Errorf("migrasi turun: %v", err)
		}
	})

	userID := ""
	if err := pool.QueryRow(ctx, `INSERT INTO users (username, nama_lengkap, password_hash)
		VALUES ($1, 'Housekeeping Test', 'dummy-test-only') RETURNING id`, username).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	expiredHash := fmt.Sprintf("%x", sha256.Sum256([]byte(username+"-expired")))
	activeHash := fmt.Sprintf("%x", sha256.Sum256([]byte(username+"-active")))
	now := time.Now()
	for _, row := range []struct {
		idHash   string
		lastSeen time.Time
	}{
		{idHash: expiredHash, lastSeen: now.Add(-time.Hour)},
		{idHash: activeHash, lastSeen: now},
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO sesi (id_hash, user_id, data, dibuat, terakhir)
			VALUES ($1, $2, '{}'::jsonb, $3, $4)`, row.idHash, userID, row.lastSeen, row.lastSeen); err != nil {
			t.Fatal(err)
		}
	}

	// Partisi outbox dua bulan ke depan dihapus (masih kosong) agar terbukti dibuat ulang oleh pekerja.
	var outboxNanti string
	if err := pool.QueryRow(ctx, `SELECT 'outbox_jobs_' || to_char(
		(date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta') + interval '2 month')::date, 'YYYY_MM')`).Scan(&outboxNanti); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DROP TABLE IF EXISTS `+outboxNanti); err != nil { // #nosec G202 -- nama dari to_char tanggal, bukan masukan pengguna
		t.Fatal(err)
	}

	worker := New(pool)
	if err := worker.runOnce(ctx); err != nil {
		t.Fatal(err)
	}
	status := worker.Status()
	if status.ExpiredSessions.LastRun.IsZero() || status.ExpiredSessions.LastSuccess.IsZero() ||
		status.ExpiredSessions.LastError != "" {
		t.Errorf("status pembersihan sesi tidak tercatat dengan benar: %+v", status.ExpiredSessions)
	}
	if status.MonthlyPartitions.LastRun.IsZero() || status.MonthlyPartitions.LastSuccess.IsZero() ||
		status.MonthlyPartitions.LastError != "" {
		t.Errorf("status partisi tidak tercatat dengan benar: %+v", status.MonthlyPartitions)
	}
	var adaOutbox bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass($1) IS NOT NULL`, outboxNanti).Scan(&adaOutbox); err != nil {
		t.Fatal(err)
	}
	if !adaOutbox {
		t.Errorf("partisi %s tidak dibuat ulang oleh pekerja housekeeping", outboxNanti)
	}
	if status.MonthlyPartitions.MissingNextMonthPartitions != 0 {
		t.Errorf("partisi bulan depan yang belum tersedia: %d", status.MonthlyPartitions.MissingNextMonthPartitions)
	}

	var expiredExists, activeExists bool
	if err := pool.QueryRow(ctx, `SELECT
		EXISTS (SELECT 1 FROM sesi WHERE id_hash = $1),
		EXISTS (SELECT 1 FROM sesi WHERE id_hash = $2)`, expiredHash, activeHash).Scan(&expiredExists, &activeExists); err != nil {
		t.Fatal(err)
	}
	if expiredExists || !activeExists {
		t.Errorf("sesi kedaluwarsa masih ada=%t, sesi aktif ada=%t; want false, true", expiredExists, activeExists)
	}

	var missingPartitions int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM generate_series(0, 3) AS offsets(month_offset)
		WHERE to_regclass('encounters_' || to_char(
			(date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta') + make_interval(months => month_offset))::date,
			'YYYY_MM')) IS NULL OR to_regclass('audit_logs_' || to_char(
			(date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta') + make_interval(months => month_offset))::date,
			'YYYY_MM')) IS NULL OR to_regclass('outbox_jobs_' || to_char(
			(date_trunc('month', now() AT TIME ZONE 'Asia/Jakarta') + make_interval(months => month_offset))::date,
			'YYYY_MM')) IS NULL`).Scan(&missingPartitions); err != nil {
		t.Fatal(err)
	}
	if missingPartitions != 0 {
		t.Errorf("partisi encounters/audit_logs/outbox_jobs yang belum tersedia dalam horizon 3 bulan: %d", missingPartitions)
	}

	cancelled, stop := context.WithCancel(context.Background())
	stop()
	done := make(chan struct{})
	go func() {
		New(pool).Run(cancelled)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("worker tidak berhenti setelah context dibatalkan")
	}
}
