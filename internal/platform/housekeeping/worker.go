package housekeeping

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"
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

type taskName string

const (
	taskExpiredSessions   taskName = "expired_sessions"
	taskMonthlyPartitions taskName = "monthly_partitions"
)

// TaskStatus reports the latest run of a housekeeping task.
type TaskStatus struct {
	LastRun                    time.Time
	LastSuccess                time.Time
	LastError                  string
	MissingNextMonthPartitions int64
}

// StatusSnapshot is a concurrency-safe snapshot of the worker's task statuses.
type StatusSnapshot struct {
	ExpiredSessions   TaskStatus
	MonthlyPartitions TaskStatus
}

// Worker periodically removes expired sessions and prepares upcoming partitions.
type Worker struct {
	pool *pgxpool.Pool

	mu     sync.RWMutex
	status StatusSnapshot
}

type scheduledTask struct {
	name taskName
	run  func(context.Context) (int64, error)
}

// New constructs a worker backed by the provided PostgreSQL pool.
func New(pool *pgxpool.Pool) *Worker {
	return &Worker{pool: pool}
}

// Status returns the latest status snapshot. It is safe to call concurrently with Run.
func (w *Worker) Status() StatusSnapshot {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.status
}

// Run starts the housekeeping schedule and returns when ctx is cancelled.
func (w *Worker) Run(ctx context.Context) {
	if w.pool == nil {
		log.Printf("housekeeping worker: database pool is nil")
		return
	}

	sessionTask := w.expiredSessionsTask()
	partitionTask := w.monthlyPartitionsTask()
	// Galat tiap tugas sudah dicatat ke log dan Status(); worker tetap berjalan.
	_ = w.runTasks(ctx, sessionTask, partitionTask)

	sessionTicker := time.NewTicker(sessionCleanupInterval)
	defer sessionTicker.Stop()
	partitionTicker := time.NewTicker(partitionCheckInterval)
	defer partitionTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-sessionTicker.C:
			_ = w.runTasks(ctx, sessionTask)
		case <-partitionTicker.C:
			_ = w.runTasks(ctx, partitionTask)
		}
	}
}

func (w *Worker) runTasks(ctx context.Context, tasks ...scheduledTask) error {
	var result error
	for _, task := range tasks {
		if ctx.Err() != nil {
			return errors.Join(result, ctx.Err())
		}
		result = errors.Join(result, w.runTask(ctx, task))
	}
	return result
}

func (w *Worker) runTask(ctx context.Context, task scheduledTask) error {
	started := time.Now()
	var missing int64
	var runErr error
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				runErr = fmt.Errorf("panic: %v", recovered)
				log.Printf("housekeeping task %s recovered panic: %v", task.name, recovered)
			}
		}()
		missing, runErr = task.run(ctx)
	}()

	if runErr != nil {
		log.Printf("housekeeping task %s failed: %v", task.name, runErr)
	}
	w.mu.Lock()
	status := w.taskStatus(task.name)
	status.LastRun = started
	if runErr != nil {
		status.LastError = runErr.Error()
	} else {
		status.LastError = ""
		status.LastSuccess = started
		if task.name == taskMonthlyPartitions {
			status.MissingNextMonthPartitions = missing
		}
	}
	switch task.name {
	case taskExpiredSessions:
		w.status.ExpiredSessions = status
	case taskMonthlyPartitions:
		w.status.MonthlyPartitions = status
	}
	w.mu.Unlock()
	return runErr
}

func (w *Worker) taskStatus(name taskName) TaskStatus {
	switch name {
	case taskExpiredSessions:
		return w.status.ExpiredSessions
	case taskMonthlyPartitions:
		return w.status.MonthlyPartitions
	}
	return TaskStatus{}
}

func (w *Worker) expiredSessionsTask() scheduledTask {
	return scheduledTask{
		name: taskExpiredSessions,
		run: func(ctx context.Context) (int64, error) {
			if err := kueri.New(w.pool).HapusSesiKedaluwarsa(ctx, time.Now().Add(-auth.BatasDiam)); err != nil {
				return 0, fmt.Errorf("hapus sesi kedaluwarsa: %w", err)
			}
			return 0, nil
		},
	}
}

func (w *Worker) monthlyPartitionsTask() scheduledTask {
	return scheduledTask{
		name: taskMonthlyPartitions,
		run: func(ctx context.Context) (int64, error) {
			q := kueri.New(w.pool)
			if err := q.PastikanPartisiEncounter(ctx, partitionMonthsAhead); err != nil {
				return 0, fmt.Errorf("pastikan partisi encounters: %w", err)
			}
			if err := q.PastikanPartisiAudit(ctx, partitionMonthsAhead); err != nil {
				return 0, fmt.Errorf("pastikan partisi audit_logs: %w", err)
			}
			if err := q.PastikanPartisiOutbox(ctx, partitionMonthsAhead); err != nil {
				return 0, fmt.Errorf("pastikan partisi outbox_jobs: %w", err)
			}
			missing, err := q.CekPartisiBulanDepan(ctx)
			if err != nil {
				return 0, fmt.Errorf("hitung partisi bulan depan yang belum tersedia: %w", err)
			}
			return missing, nil
		},
	}
}

func (w *Worker) runOnce(ctx context.Context) error {
	if w.pool == nil {
		return errors.New("database pool is nil")
	}
	return w.runTasks(ctx,
		scheduledTask{name: taskExpiredSessions, run: w.expiredSessionsTask().run},
		scheduledTask{name: taskMonthlyPartitions, run: w.monthlyPartitionsTask().run},
	)
}
