package methodseed

import (
	"context"
	"fmt"
	"testing"

	"github.com/sjzsdu/tongstock/internal/methods"
)

// fakePools 是股票池解析器的替身：按池 ID 给出成分股。
type fakePools struct{ pools map[string][]string }

func (f fakePools) Resolve(_ context.Context, poolID, _ string, _ bool) ([]string, error) {
	codes, ok := f.pools[poolID]
	if !ok {
		return nil, fmt.Errorf("未知股票池 %s", poolID)
	}
	return codes, nil
}

// 方法在自己的股票池上回测：池外的股票不参与这次验证。
func TestMethodIsValidatedOnItsOwnPool(t *testing.T) {
	// 池里 5 只（默认池是 6 只）：验证工厂要求股票数至少 5 只才肯跑，
	// 所以池给 5 只就能看出它确实换掉了默认池。
	h := newSeedHarness(t, fakePools{pools: map[string][]string{
		"universe_gem": {"600000", "600001", "600002", "600003", "600004"},
	}})
	candidate := breakoutCandidate()
	candidate.Universe = "universe_gem"
	seed := methods.SeedCandidate{Key: "pooled", Rationale: "池内验证", Candidate: candidate}

	out := h.service.loadOne(context.Background(), seed, liveSnapshot(), liveSnapshot().Universe, Options{})
	if out.Status == "failed" {
		t.Fatalf("the pooled validation failed: %+v", out)
	}
	if out.Universe != "universe_gem" {
		t.Fatalf("the outcome must name the method's pool, got %q", out.Universe)
	}
	if out.UniverseSize != 5 {
		t.Fatalf("only the pool's stocks take part in the validation, got %d", out.UniverseSize)
	}
}

// 池不在目录里（老的、只带标签的方法）：验证退回默认池，并把这件事写进
// Outcome.Note，页面据此如实显示。
func TestUnknownPoolFallsBackToTheDefaultPoolWithANote(t *testing.T) {
	h := newSeedHarness(t, fakePools{pools: map[string][]string{}})
	candidate := breakoutCandidate()
	candidate.Universe = "researched_stocks"
	seed := methods.SeedCandidate{Key: "unknown-pool", Rationale: "旧标签", Candidate: candidate}

	out := h.service.loadOne(context.Background(), seed, liveSnapshot(), liveSnapshot().Universe, Options{})
	if out.Status == "failed" {
		t.Fatalf("an unknown pool must not fail the validation: %+v", out)
	}
	if out.UniverseSize != len(liveSnapshot().Universe) {
		t.Fatalf("the default pool must be used, got %d stocks", out.UniverseSize)
	}
	if out.Note == "" {
		t.Fatal("the outcome must say that the validation ran on the default pool")
	}
}
