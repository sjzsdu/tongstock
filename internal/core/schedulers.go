package core

// This file holds the background schedulers that used to live in pkg/server.
// WAN-418 removed the HTTP transport; the long-lived process is now the MyGo
// desktop app, so the task bodies are registered on the kernel TaskRunner
// instead of a Gin server. Every loop derives its context from the engine
// lifecycle and is cancelled by Engine.Close.

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/sjzsdu/tongstock/internal/automation"
	"github.com/sjzsdu/tongstock/internal/methodhealth"
	"github.com/sjzsdu/tongstock/pkg/tdx/protocol"
)

// ObservationRefresher is the part of ledger.ObservationService the
// observation scheduler needs. Keeping it as an interface lets tests supply a
// fake without pulling the ledger package into the kernel.
type ObservationRefresher interface {
	Refresh(ctx context.Context, id string, codes []string) (int, int, error)
	Codes(ctx context.Context, id string, codes []string) ([]string, error)
	CorporateRefreshNeeded(ctx context.Context, code string) bool
}

// CorporateActionRefresher refreshes XDXR metadata for one stock. *tdx.Service
// implements it; the scheduler only needs this single operation.
type CorporateActionRefresher interface {
	RefreshXdXrContext(ctx context.Context, code string) ([]*protocol.XdXrItem, error)
}

// AutomationRunner runs one automation batch for a frozen snapshot.
type AutomationRunner interface {
	Run(ctx context.Context, snapshotID string) (*automation.Job, error)
}

// ReadySnapshotLister lists the IDs of frozen/ready market snapshots. The
// former server scheduler iterated all of them; de-dup stays in the
// orchestrator's Claim (key = version:snapshotID).
type ReadySnapshotLister interface {
	ListReadySnapshotIDs(ctx context.Context) ([]string, error)
}

// MethodHealthEvaluator evaluates forward health and, when constructed with
// applyPolicy=true, writes observing/degraded/retired transitions back.
type MethodHealthEvaluator interface {
	Evaluate(ctx context.Context) ([]methodhealth.ForwardHealth, error)
}

// ParadigmAlertScanner evaluates paradigm conditions and refreshes the alert
// cache consumed by native UI views.
type ParadigmAlertScanner interface {
	Scan(ctx context.Context)
}

// ScheduleObservations migrates StartObservationScheduler. The refresh is a
// two-phase operation: publish the local evaluation first, then fetch missing
// corporate actions for the affected codes and re-evaluate.
func (e *Engine) ScheduleObservations(svc ObservationRefresher, upstream CorporateActionRefresher, interval time.Duration) {
	if svc == nil {
		return
	}
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	s := &observationScheduler{svc: svc, upstream: upstream}
	e.Tasks.RunPeriodic("observation", interval, func(ctx context.Context) {
		s.refresh(ctx, "", nil)
	})
}

type observationScheduler struct {
	svc      ObservationRefresher
	upstream CorporateActionRefresher
	mu       sync.Mutex
}

func (s *observationScheduler) refresh(ctx context.Context, id string, codes []string) {
	// The former HTTP handler coalesced overlapping requests. With no HTTP
	// transport the only trigger is the periodic loop, but keep a gate so a
	// future desktop "refresh now" action cannot stack two refreshes.
	if !s.mu.TryLock() {
		return
	}
	defer s.mu.Unlock()

	refreshCtx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	refreshed, failed, err := s.svc.Refresh(refreshCtx, id, codes)
	if err != nil {
		log.Printf("observation local refresh: %v", err)
	} else if failed > 0 {
		log.Printf("observation local refresh: %d refreshed, %d unreadable", refreshed, failed)
	}
	observed, err := s.svc.Codes(refreshCtx, id, codes)
	if err != nil {
		log.Printf("observation: %v", err)
		return
	}
	needed := make([]string, 0, len(observed))
	for _, code := range observed {
		if s.upstream != nil && s.svc.CorporateRefreshNeeded(refreshCtx, code) {
			needed = append(needed, code)
		}
	}
	s.refreshCorporateActions(refreshCtx, needed)

	localCtx, localCancel := context.WithTimeout(ctx, 15*time.Second)
	defer localCancel()
	refreshed, failed, err = s.svc.Refresh(localCtx, id, codes)
	if err != nil {
		log.Printf("observation refresh: %v", err)
	} else if refreshed > 0 || failed > 0 {
		log.Printf("observation: refreshed %d records (%d unreadable)", refreshed, failed)
	}
}

// refreshCorporateActions bounds upstream fetches: a few in flight, each with
// its own timeout, so one slow code cannot starve the rest of the batch.
func (s *observationScheduler) refreshCorporateActions(ctx context.Context, codes []string) {
	if s.upstream == nil {
		return
	}
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for _, code := range codes {
		if ctx.Err() != nil {
			break
		}
		sem <- struct{}{}
		wg.Add(1)
		go func(code string) {
			defer wg.Done()
			defer func() { <-sem }()
			codeCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			if _, err := s.upstream.RefreshXdXrContext(codeCtx, code); err != nil {
				log.Printf("observation corporate sync %s: %v", code, err)
			}
		}(code)
	}
	wg.Wait()
}

// ScheduleAutomation migrates StartAutomationScheduler. The former scheduler
// also ran one batch at startup, so use the immediate variant here.
func (e *Engine) ScheduleAutomation(runner AutomationRunner, snapshots ReadySnapshotLister, interval time.Duration) {
	if runner == nil || snapshots == nil {
		return
	}
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	e.Tasks.RunPeriodicImmediate("automation", interval, func(ctx context.Context) {
		ids, err := snapshots.ListReadySnapshotIDs(ctx)
		if err != nil {
			log.Printf("automation scheduler: 列出 ready 快照失败: %v", err)
			return
		}
		for _, id := range ids {
			if ctx.Err() != nil {
				return
			}
			runCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
			_, runErr := runner.Run(runCtx, id)
			cancel()
			if runErr != nil && ctx.Err() == nil {
				log.Printf("automation scheduler: 快照 %s 运行失败: %v", id, runErr)
			}
		}
	})
}

// ScheduleMethodHealth migrates StartMethodHealthScheduler.
func (e *Engine) ScheduleMethodHealth(evaluator MethodHealthEvaluator, interval time.Duration) {
	if evaluator == nil {
		return
	}
	if interval <= 0 {
		interval = 24 * time.Hour
	}
	e.Tasks.RunPeriodicImmediate("method-health", interval, func(ctx context.Context) {
		runCtx, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		if _, err := evaluator.Evaluate(runCtx); err != nil && runCtx.Err() == nil {
			log.Printf("method health: scheduled evaluation failed: %v", err)
		}
	})
}

// ScheduleParadigmAlerts migrates StartParadigmAlertScanner.
func (e *Engine) ScheduleParadigmAlerts(scanner ParadigmAlertScanner, interval time.Duration) {
	if scanner == nil {
		return
	}
	if interval <= 0 {
		interval = 5 * time.Minute
	}
	e.Tasks.RunPeriodicImmediate("paradigm-alert", interval, func(ctx context.Context) {
		scanner.Scan(ctx)
	})
}
