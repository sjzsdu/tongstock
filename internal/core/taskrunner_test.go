package core

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestTaskRunnerRunAndWait(t *testing.T) {
	r := NewTaskRunner(context.Background())
	var ran atomic.Bool
	r.Run("once", func(ctx context.Context) { ran.Store(true) })
	r.Wait()
	if !ran.Load() {
		t.Fatal("task did not run")
	}
}

func TestTaskRunnerCancelStopsTask(t *testing.T) {
	r := NewTaskRunner(context.Background())
	done := make(chan struct{})
	r.Run("long", func(ctx context.Context) {
		<-ctx.Done()
		close(done)
	})
	r.Cancel("long")
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("task did not observe cancellation")
	}
	r.Wait()
}

func TestTaskRunnerParentCancellationStopsAll(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	r := NewTaskRunner(ctx)
	done := make(chan struct{}, 2)
	for i := 0; i < 2; i++ {
		r.Run("worker", func(ctx context.Context) {
			<-ctx.Done()
			done <- struct{}{}
		})
	}
	cancel()
	for i := 0; i < 2; i++ {
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("task did not observe parent cancellation")
		}
	}
	r.Wait()
}

func TestTaskRunnerRunPeriodicStopsOnCancel(t *testing.T) {
	r := NewTaskRunner(context.Background())
	var ticks atomic.Int32
	r.RunPeriodic("ticker", 10*time.Millisecond, func(ctx context.Context) { ticks.Add(1) })
	time.Sleep(60 * time.Millisecond)
	r.Cancel("ticker")
	r.Wait()
	got := ticks.Load()
	if got == 0 {
		t.Fatal("periodic task did not fire")
	}
	time.Sleep(30 * time.Millisecond)
	if after := ticks.Load(); after != got {
		t.Fatalf("periodic task kept firing after cancel: %d -> %d", got, after)
	}
}

func TestTaskRunnerRunAfterWaitIsNoop(t *testing.T) {
	r := NewTaskRunner(context.Background())
	var ran atomic.Int32
	r.Run("before", func(ctx context.Context) { ran.Add(1) })
	r.Wait()
	if got := ran.Load(); got != 1 {
		t.Fatalf("tasks run before Wait = %d, want 1", got)
	}
	r.Run("after", func(ctx context.Context) { ran.Add(1) })
	r.Wait()
	if got := ran.Load(); got != 1 {
		t.Fatalf("task started after Wait: %d, want 1", got)
	}
}

// TestTaskRunnerStatusSaysWhatTheTaskIsDoing checks the read-only state of
// a task: it runs, it ends, and the times of both are said.
func TestTaskRunnerStatusSaysWhatTheTaskIsDoing(t *testing.T) {
	r := NewTaskRunner(context.Background())
	release := make(chan struct{})
	started := make(chan struct{})
	r.Run("worker", func(ctx context.Context) {
		close(started)
		<-release
	})
	<-started

	status := r.Status()
	if len(status) != 1 || status[0].Name != "worker" || !status[0].Running {
		t.Fatalf("Status = %+v, want the worker running", status)
	}
	if status[0].StartedAt.IsZero() {
		t.Fatalf("Status = %+v, want the time it started", status)
	}

	close(release)
	r.Wait()
	status = r.Status()
	if status[0].Running {
		t.Fatalf("Status = %+v, want the worker stopped", status)
	}
	if status[0].LastEndedAt.IsZero() {
		t.Fatalf("Status = %+v, want the time it ended", status)
	}
}

// TestTaskRunnerStatusKeepsTheLastError checks that a task says why it
// failed, so that the page can show it.
func TestTaskRunnerStatusKeepsTheLastError(t *testing.T) {
	r := NewTaskRunner(context.Background())
	r.RunE("failing", func(ctx context.Context) error { return errors.New("boom") })
	r.Wait()

	status := r.Status()
	if len(status) != 1 || status[0].LastError != "boom" {
		t.Fatalf("Status = %+v, want the error of the task", status)
	}
}

// waitTaskEnded waits until the task name is not running and has ended at
// least once, and returns its status. It does not shut the runner down, so a
// test can run the same task again afterwards.
func waitTaskEnded(t *testing.T, r *TaskRunner, name string) TaskStatus {
	t.Helper()
	for i := 0; i < 2000; i++ {
		for _, st := range r.Status() {
			if st.Name == name && !st.Running && !st.LastEndedAt.IsZero() {
				return st
			}
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("task %q never ended; Status = %+v", name, r.Status())
	return TaskStatus{}
}

// TestTaskRunnerClearsTheLastErrorWhenTheTaskSucceeds checks that a run that
// succeeds clears the error of the run before it: the page must not keep
// showing a failure that has already been recovered from, and the error it
// shows belongs to the run the end time names.
func TestTaskRunnerClearsTheLastErrorWhenTheTaskSucceeds(t *testing.T) {
	r := NewTaskRunner(context.Background())
	defer r.Wait()

	r.RunE("job", func(ctx context.Context) error { return errors.New("boom") })
	failed := waitTaskEnded(t, r, "job")
	if failed.LastError != "boom" {
		t.Fatalf("Status = %+v, want the failure of the first run", failed)
	}

	r.RunE("job", func(ctx context.Context) error { return nil })
	succeeded := waitTaskEnded(t, r, "job")
	if succeeded.LastError != "" {
		t.Fatalf("Status = %+v, want the error cleared by the successful run", succeeded)
	}
	if succeeded.LastEndedAt.Equal(failed.LastEndedAt) {
		t.Fatalf("the end time did not move: %v", succeeded.LastEndedAt)
	}
}

// TestTaskRunnerTryRunSaysWhenTheTaskWasNotAccepted checks that a closed
// runner refuses the task and says so, so a caller can release what it had
// reserved instead of waiting for a run that will never report.
func TestTaskRunnerTryRunSaysWhenTheTaskWasNotAccepted(t *testing.T) {
	r := NewTaskRunner(context.Background())
	var ran atomic.Bool
	if !r.TryRun(context.Background(), "accepted", func(ctx context.Context) error {
		ran.Store(true)
		return nil
	}) {
		t.Fatal("TryRun refused a task of an open runner")
	}
	r.Wait()
	if !ran.Load() {
		t.Fatal("the accepted task did not run")
	}

	ran.Store(false)
	if r.TryRun(nil, "late", func(ctx context.Context) error {
		ran.Store(true)
		return nil
	}) {
		t.Fatal("TryRun accepted a task after Wait")
	}
	if ran.Load() {
		t.Fatal("a task ran on a closed runner")
	}
}

// TestTaskRunnerStatusIsSafeWhileTasksRun checks that reading the status
// while tasks start and finish does not race.
func TestTaskRunnerStatusIsSafeWhileTasksRun(t *testing.T) {
	r := NewTaskRunner(context.Background())
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
				}
				r.Run("worker", func(ctx context.Context) {})
				_ = r.Status()
			}
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(stop)
	wg.Wait()
	r.Wait()

	if len(r.Status()) == 0 {
		t.Fatal("Status reports no task")
	}
}
