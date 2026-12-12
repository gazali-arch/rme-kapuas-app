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

func TestSuccessfulRunClearsErrorAndSetsLastSuccess(t *testing.T) {
	worker := New(nil)
	_ = worker.runTask(context.Background(), scheduledTask{
		name: taskMonthlyPartitions,
		run: func(context.Context) (int64, error) {
			return 0, nil
		},
	})
	firstSuccess := worker.Status().MonthlyPartitions.LastSuccess
	if firstSuccess.IsZero() {
		t.Fatal("LastSuccess tidak dicatat setelah tugas berhasil")
	}

	_ = worker.runTask(context.Background(), scheduledTask{
		name: taskMonthlyPartitions,
		run: func(context.Context) (int64, error) {
			return 2, context.DeadlineExceeded
		},
	})
	failedStatus := worker.Status().MonthlyPartitions
	if failedStatus.LastError == "" {
		t.Fatal("galat tugas tidak dicatat")
	}
	if !failedStatus.LastSuccess.Equal(firstSuccess) {
		t.Fatalf("LastSuccess berubah setelah tugas gagal: got %v, want %v", failedStatus.LastSuccess, firstSuccess)
	}

	_ = worker.runTask(context.Background(), scheduledTask{
		name: taskMonthlyPartitions,
		run: func(context.Context) (int64, error) {
			return 0, nil
		},
	})

	status := worker.Status().MonthlyPartitions
	if status.LastError != "" {
		t.Errorf("galat tidak dikosongkan setelah sukses: %q", status.LastError)
	}
	if status.LastSuccess.IsZero() || status.LastSuccess.Before(failedStatus.LastRun) {
		t.Errorf("waktu sukses terakhir tidak tercatat: %v", status.LastSuccess)
	}
	if status.MissingNextMonthPartitions != 0 {
		t.Errorf("jumlah partisi yang belum tersedia tidak diperbarui: got %d, want 0", status.MissingNextMonthPartitions)
	}
}
