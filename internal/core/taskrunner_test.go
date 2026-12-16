package core

import (
	"context"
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
