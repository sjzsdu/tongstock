package core

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/internal/app/stockdata"
	"github.com/sjzsdu/tongstock/internal/automation"
	"github.com/sjzsdu/tongstock/internal/methodhealth"
	"github.com/sjzsdu/tongstock/pkg/config"
)

func testEngine(t *testing.T) *Engine {
	t.Helper()
	cfg := config.DefaultConfig()
	cfg.Database.DSN = filepath.Join(t.TempDir(), "schedulers.db")
	engine, err := New(context.Background(), cfg, WithConsistencyMode(stockdata.CacheOnly))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = engine.Close() })
	return engine
}

func waitSignal(t *testing.T, ch <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-ch:
	case <-time.After(2 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

type fakeObservations struct{ refreshed chan struct{} }

func (f *fakeObservations) Refresh(context.Context, string, []string) (int, int, error) {
	select {
	case f.refreshed <- struct{}{}:
	default:
	}
	return 1, 0, nil
}
func (f *fakeObservations) Codes(context.Context, string, []string) ([]string, error) {
	return nil, nil
}
func (f *fakeObservations) CorporateRefreshNeeded(context.Context, string) bool { return false }

type fakeAutomation struct{ ran chan string }

func (f *fakeAutomation) Run(_ context.Context, id string) (*automation.Job, error) {
	select {
	case f.ran <- id:
	default:
	}
	return &automation.Job{}, nil
}

type fakeSnapshots struct{}

func (fakeSnapshots) ListReadySnapshotIDs(context.Context) ([]string, error) {
	return []string{"snap-1"}, nil
}

type fakeHealth struct{ ran chan struct{} }

func (f *fakeHealth) Evaluate(context.Context) ([]methodhealth.ForwardHealth, error) {
	select {
	case f.ran <- struct{}{}:
	default:
	}
	return nil, nil
}

type fakeScanner struct{ ran chan struct{} }

func (f *fakeScanner) Scan(context.Context) {
	select {
	case f.ran <- struct{}{}:
	default:
	}
}

func TestScheduleObservationRunsOnTick(t *testing.T) {
	engine := testEngine(t)
	obs := &fakeObservations{refreshed: make(chan struct{}, 1)}
	engine.ScheduleObservations(obs, nil, 10*time.Millisecond)
	waitSignal(t, obs.refreshed, "observation refresh")
}

func TestScheduleAutomationRunsImmediately(t *testing.T) {
	engine := testEngine(t)
	runner := &fakeAutomation{ran: make(chan string, 1)}
	engine.ScheduleAutomation(runner, fakeSnapshots{}, time.Hour)
	select {
	case id := <-runner.ran:
		if id != "snap-1" {
			t.Fatalf("automation ran for %q, want snap-1", id)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("automation scheduler did not run at startup")
	}
}

func TestScheduleMethodHealthRunsImmediately(t *testing.T) {
	engine := testEngine(t)
	health := &fakeHealth{ran: make(chan struct{}, 1)}
	engine.ScheduleMethodHealth(health, time.Hour)
	waitSignal(t, health.ran, "method-health evaluation")
}

func TestScheduleParadigmAlertsRunsImmediately(t *testing.T) {
	engine := testEngine(t)
	scanner := &fakeScanner{ran: make(chan struct{}, 1)}
	engine.ScheduleParadigmAlerts(scanner, time.Hour)
	waitSignal(t, scanner.ran, "paradigm alert scan")
}

func TestRunPeriodicImmediateTicksAndStops(t *testing.T) {
	runner := NewTaskRunner(context.Background())
	calls := make(chan struct{}, 8)
	runner.RunPeriodicImmediate("ticker", 10*time.Millisecond, func(context.Context) {
		select {
		case calls <- struct{}{}:
		default:
		}
	})
	waitSignal(t, calls, "first immediate tick")
	waitSignal(t, calls, "second periodic tick")
	runner.Cancel("ticker")
	runner.Wait()
	select {
	case <-calls:
		t.Fatal("task kept running after Cancel+Wait")
	default:
	}
}

// 原 pkg/server 的 TestParadigmAlertScannerStopsOnContextCancellation 迁移后
// 由内核生命周期负责：Engine.Close 必须停掉调度任务。
func TestScheduleParadigmAlertsStopsOnEngineClose(t *testing.T) {
	engine := testEngine(t)
	scanner := &fakeScanner{ran: make(chan struct{}, 8)}
	engine.ScheduleParadigmAlerts(scanner, 10*time.Millisecond)
	waitSignal(t, scanner.ran, "first paradigm alert scan")

	if err := engine.Close(); err != nil {
		t.Fatalf("engine close: %v", err)
	}
	// 排空取消前可能已入队的 tick，然后确认不再有新的调用。
	time.Sleep(30 * time.Millisecond)
	for len(scanner.ran) > 0 {
		<-scanner.ran
	}
	time.Sleep(50 * time.Millisecond)
	if len(scanner.ran) != 0 {
		t.Fatal("paradigm alert scanner kept running after engine close")
	}
}
