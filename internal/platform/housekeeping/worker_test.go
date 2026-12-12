package housekeeping

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
)

func TestPanicDoesNotStopFollowingTask(t *testing.T) {
	worker := New(nil)
	var followingTaskRan atomic.Bool

	_ = worker.runTasks(context.Background(),
		scheduledTask{
			name: taskExpiredSessions,
			run: func(context.Context) (int64, error) {
				panic("dummy task failure")
			},
		},
		scheduledTask{
			name: taskMonthlyPartitions,
			run: func(context.Context) (int64, error) {
				followingTaskRan.Store(true)
				return 1, nil
			},
		},
	)

	if !followingTaskRan.Load() {
		t.Fatal("task berikutnya tidak berjalan setelah panic")
	}
	status := worker.Status()
	if !strings.Contains(status.ExpiredSessions.LastError, "dummy task failure") {
		t.Errorf("galat panic tidak disimpan: %q", status.ExpiredSessions.LastError)
	}
	if status.MonthlyPartitions.LastRun.IsZero() || status.MonthlyPartitions.LastError != "" ||
		status.MonthlyPartitions.MissingNextMonthPartitions != 1 {
		t.Errorf("status task berikutnya tidak tercatat dengan benar: %+v", status.MonthlyPartitions)
	}
}

func TestStatusConcurrentAccess(t *testing.T) {
	worker := New(nil)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; i < 100; i++ {
			_ = worker.runTask(context.Background(), scheduledTask{
				name: taskMonthlyPartitions,
				run: func(context.Context) (int64, error) {
					return 0, nil
				},
			})
		}
	}()
	for i := 0; i < 100; i++ {
		_ = worker.Status()
	}
	<-done
}

func TestStatusRetainsLastErrorAfterSuccessfulRun(t *testing.T) {
	worker := New(nil)
	_ = worker.runTask(context.Background(), scheduledTask{
		name: taskMonthlyPartitions,
		run: func(context.Context) (int64, error) {
			return 2, context.DeadlineExceeded
		},
	})
	lastError := worker.Status().MonthlyPartitions.LastError

	_ = worker.runTask(context.Background(), scheduledTask{
		name: taskMonthlyPartitions,
		run: func(context.Context) (int64, error) {
			return 0, nil
		},
	})

	status := worker.Status().MonthlyPartitions
	if status.LastError != lastError {
		t.Errorf("galat terakhir berubah setelah sukses: got %q, want %q", status.LastError, lastError)
	}
	if status.MissingNextMonthPartitions != 0 {
		t.Errorf("jumlah partisi yang belum tersedia tidak diperbarui: got %d, want 0", status.MissingNextMonthPartitions)
	}
}
