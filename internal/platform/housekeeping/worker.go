package housekeeping

import (
	"context"
	"errors"
	"fmt"
	"log"
	"time"

	kueri "github.com/gazali-arch/rme-kapuas-app/internal/db"
	"github.com/gazali-arch/rme-kapuas-app/internal/platform/auth"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	sessionCleanupInterval = 10 * time.Minute
	partitionCheckInterval = 7 * 24 * time.Hour
	partitionMonthsAhead   = int32(3)
)

// Worker periodically removes expired sessions and prepares upcoming encounter partitions.
type Worker struct {
	pool *pgxpool.Pool
}

// New constructs a worker backed by the provided PostgreSQL pool.
func New(pool *pgxpool.Pool) *Worker {
	return &Worker{pool: pool}
}

// Run starts the housekeeping schedule and returns when ctx is cancelled.
func (w *Worker) Run(ctx context.Context) {
	defer func() {
		if recovered := recover(); recovered != nil {
			log.Printf("housekeeping worker panic: %v", recovered)
		}
	}()

	if w.pool == nil {
		log.Printf("housekeeping worker: database pool is nil")
		return
	}

	w.runSessionCleanup(ctx)
	w.runPartitionCheck(ctx)

	sessionTicker := time.NewTicker(sessionCleanupInterval)
	defer sessionTicker.Stop()
	partitionTicker := time.NewTicker(partitionCheckInterval)
	defer partitionTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-sessionTicker.C:
			w.runSessionCleanup(ctx)
		case <-partitionTicker.C:
			w.runPartitionCheck(ctx)
		}
	}
}

func (w *Worker) runOnce(ctx context.Context) error {
	if w.pool == nil {
		return errors.New("database pool is nil")
	}
	if err := w.cleanupExpiredSessions(ctx); err != nil {
		return err
	}
	if err := w.ensureEncounterPartitions(ctx); err != nil {
		return err
	}
	return nil
}

func (w *Worker) runSessionCleanup(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	if err := w.cleanupExpiredSessions(ctx); err != nil {
		log.Printf("housekeeping worker: hapus sesi kedaluwarsa: %v", err)
	}
}

func (w *Worker) runPartitionCheck(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	if err := w.ensureEncounterPartitions(ctx); err != nil {
		log.Printf("housekeeping worker: pastikan partisi encounters: %v", err)
	}
}

func (w *Worker) cleanupExpiredSessions(ctx context.Context) error {
	if err := kueri.New(w.pool).HapusSesiKedaluwarsa(ctx, time.Now().Add(-auth.BatasDiam)); err != nil {
		return fmt.Errorf("hapus sesi kedaluwarsa: %w", err)
	}
	return nil
}

func (w *Worker) ensureEncounterPartitions(ctx context.Context) error {
	if err := kueri.New(w.pool).PastikanPartisiEncounter(ctx, partitionMonthsAhead); err != nil {
		return fmt.Errorf("pastikan partisi encounters: %w", err)
	}
	return nil
}
