package core

import (
	"context"
	"sort"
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
	// states holds what Status reports: what each task is doing now and
	// what it did the last time it ran.
	states map[string]*taskState
}

// taskState is what the runner remembers about one task name: how many
// instances of it run now, when the newest one started, when the last one
// ended and the error it failed with.
type taskState struct {
	running     int
	startedAt   time.Time
	lastEndedAt time.Time
	lastError   string
}

// TaskStatus is the read-only state of one background task: its name,
// whether it runs now, when it started, when it last ended and the error
// it failed with the last time.
type TaskStatus struct {
	Name        string    `json:"name"`
	Running     bool      `json:"running"`
	StartedAt   time.Time `json:"started_at"`
	LastEndedAt time.Time `json:"last_ended_at"`
	LastError   string    `json:"last_error"`
}

func NewTaskRunner(ctx context.Context) *TaskRunner {
	if ctx == nil {
		ctx = context.Background()
	}
	return &TaskRunner{
		ctx:     ctx,
		cancels: make(map[string]map[uint64]context.CancelFunc),
		states:  make(map[string]*taskState),
	}
}

// Run starts fn in its own goroutine with a derived, cancellable context.
// Tasks are tracked; Wait blocks until all of them return. Run is a no-op
// after Wait has been called, so shutdown cannot race a late Add on the
// WaitGroup and no task can be started against an already-cancelled lifecycle.
func (r *TaskRunner) Run(name string, fn func(ctx context.Context)) {
	r.run(name, func(ctx context.Context) error {
		fn(ctx)
		return nil
	})
}

// RunE is Run for a task that reports what went wrong: the error is kept as
// the task's last error, which Status shows. It is how a task says why it
// failed without the runner having to guess.
func (r *TaskRunner) RunE(name string, fn func(ctx context.Context) error) {
	r.run(name, fn)
}

// run is Run for a task body that may fail. It tracks the task, so that
// Status can say what it is doing and what it last failed with.
func (r *TaskRunner) run(name string, fn func(ctx context.Context) error) {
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
	st := r.state(name)
	st.running++
	st.startedAt = time.Now()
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
			st := r.state(name)
			if st.running > 0 {
				st.running--
			}
			st.lastEndedAt = time.Now()
			r.mu.Unlock()
		}()
		if err := fn(taskCtx); err != nil {
			r.mu.Lock()
			r.state(name).lastError = err.Error()
			r.mu.Unlock()
		}
	}()
}

// state is the state of the task name; the caller holds the lock.
func (r *TaskRunner) state(name string) *taskState {
	st := r.states[name]
	if st == nil {
		st = &taskState{}
		r.states[name] = st
	}
	return st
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
				r.noteEnded(name)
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
		r.noteEnded(name)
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
				r.noteEnded(name)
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

// Status is the read-only state of every task the runner knows: the task
// name, whether it runs now, when it started, when it last ended and the
// error it failed with the last time. It is safe to call while tasks start
// and finish.
func (r *TaskRunner) Status() []TaskStatus {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]TaskStatus, 0, len(r.states))
	for name, st := range r.states {
		out = append(out, TaskStatus{
			Name:        name,
			Running:     st.running > 0,
			StartedAt:   st.startedAt,
			LastEndedAt: st.lastEndedAt,
			LastError:   st.lastError,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// noteEnded records that a unit of work of the task name ended now: the
// last tick of a periodic task, for instance.
func (r *TaskRunner) noteEnded(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.state(name).lastEndedAt = time.Now()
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
