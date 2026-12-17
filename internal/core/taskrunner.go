package core

import (
	"context"
	"sync"
	"time"
)

// TaskRunner owns cancellable background work. Every task derives its context
// from the kernel lifecycle, so cancelling the parent (or Engine.Close) stops
// all of them. It is a reusable primitive for the CLI, the HTTP server and the
// upcoming MyGo desktop app; it carries no transport dependency.
type TaskRunner struct {
	ctx     context.Context
	mu      sync.Mutex
	wg      sync.WaitGroup
	nextID  uint64
	closed  bool
	cancels map[string]map[uint64]context.CancelFunc
}

func NewTaskRunner(ctx context.Context) *TaskRunner {
	if ctx == nil {
		ctx = context.Background()
	}
	return &TaskRunner{ctx: ctx, cancels: make(map[string]map[uint64]context.CancelFunc)}
}

// Run starts fn in its own goroutine with a derived, cancellable context.
// Tasks are tracked; Wait blocks until all of them return. Run is a no-op
// after Wait has been called, so shutdown cannot race a late Add on the
// WaitGroup and no task can be started against an already-cancelled lifecycle.
func (r *TaskRunner) Run(name string, fn func(ctx context.Context)) {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return
	}
	taskCtx, cancel := context.WithCancel(r.ctx)
	id := r.nextID
	r.nextID++
	if r.cancels[name] == nil {
		r.cancels[name] = make(map[uint64]context.CancelFunc)
	}
	r.cancels[name][id] = cancel
	r.wg.Add(1)
	r.mu.Unlock()

	go func() {
		defer r.wg.Done()
		defer cancel()
		defer func() {
			r.mu.Lock()
			delete(r.cancels[name], id)
			if len(r.cancels[name]) == 0 {
				delete(r.cancels, name)
			}
			r.mu.Unlock()
		}()
		fn(taskCtx)
	}()
}

// RunPeriodic starts a task that invokes fn on every tick until its context is
// cancelled. The first invocation happens after one interval, matching the
// scheduler loops that previously lived in serverapp.
func (r *TaskRunner) RunPeriodic(name string, interval time.Duration, fn func(ctx context.Context)) {
	r.Run(name, func(ctx context.Context) {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				fn(ctx)
			}
		}
	})
}

// RunPeriodicImmediate is RunPeriodic with the first invocation at start-up
// instead of after one interval. The former server schedulers (automation,
// method-health, paradigm-alert) all ran once on boot; this preserves that
// behaviour on the kernel TaskRunner.
func (r *TaskRunner) RunPeriodicImmediate(name string, interval time.Duration, fn func(ctx context.Context)) {
	r.Run(name, func(ctx context.Context) {
		fn(ctx)
		if ctx.Err() != nil {
			return
		}
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				fn(ctx)
			}
		}
	})
}

// Cancel cancels every running task registered under name.
func (r *TaskRunner) Cancel(name string) {
	r.mu.Lock()
	cancels := make([]context.CancelFunc, 0, len(r.cancels[name]))
	for _, cancel := range r.cancels[name] {
		cancels = append(cancels, cancel)
	}
	r.mu.Unlock()
	for _, cancel := range cancels {
		cancel()
	}
}

// Wait stops the runner from accepting new tasks and blocks until all tasks
// started so far have returned. It is safe to call repeatedly and is the
// shutdown hook used by Engine.Close.
func (r *TaskRunner) Wait() {
	r.mu.Lock()
	r.closed = true
	r.mu.Unlock()
	r.wg.Wait()
}
