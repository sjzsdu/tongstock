package methodseed

import (
	"context"
	"testing"

	"github.com/sjzsdu/tongstock/internal/methodregistry"
	"github.com/sjzsdu/tongstock/internal/methods"
)

// 「重跑验证」必须真的重跑：证据仍可用的方法也不能被幂等闸门挡下来。
func TestLoadOneForceRevalidateBypassesTheIdempotentSkip(t *testing.T) {
	h := newSeedHarness(t)
	compiled := compileBreakout(t)
	existing := registerSeed(t, h, compiled, true)

	seed := methods.SeedCandidate{Key: "revalidate", Rationale: "重跑验证", Candidate: breakoutCandidate()}
	out := h.service.loadOne(context.Background(), seed, liveSnapshot(), liveSnapshot().Universe, Options{ForceRevalidate: true})
	if out.Status == "skipped_registered" {
		t.Fatalf("an explicit re-validation must not be skipped, got %+v", out)
	}
	if out.MethodID != existing.ID {
		t.Fatalf("the re-validation must land on the same method, got %+v", out)
	}
	if h.evidence.saved != 1 {
		t.Fatalf("the re-validation must run the validation factory, evidence saved=%d", h.evidence.saved)
	}
	after, err := h.registry.Get(context.Background(), existing.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.CurrentVersion <= existing.CurrentVersion {
		t.Fatalf("the re-validation must append a new version: before=%d after=%d", existing.CurrentVersion, after.CurrentVersion)
	}
}

// 只重验指定的方法时，内置种子一个都不跑。
func TestRunWithOnlyCandidatesDoesNotLoadTheBuiltinSeeds(t *testing.T) {
	h := newSeedHarness(t)
	res, err := h.service.Run(context.Background(), Options{
		Candidates:     []*methods.Candidate{breakoutCandidate()},
		OnlyCandidates: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Outcomes) != 1 {
		t.Fatalf("only the candidate must run, got %d outcomes", len(res.Outcomes))
	}
	if res.Outcomes[0].MethodID == "" {
		t.Fatalf("the candidate must be registered, got %+v", res.Outcomes[0])
	}
}

// 批量重验时每个方法落回它自己的 family：重验在同一个方法上追加版本。
func TestRevalidationLandsOnTheSameMethod(t *testing.T) {
	h := newSeedHarness(t)
	compiled := compileBreakout(t)
	existing := registerSeed(t, h, compiled, false)

	res, err := h.service.Run(context.Background(), Options{
		Revalidations:   []Revalidation{{FamilyID: existing.FamilyID, Candidate: breakoutCandidate()}},
		OnlyCandidates:  true,
		ForceRevalidate: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Outcomes) != 1 {
		t.Fatalf("only the re-validated method must run, got %d outcomes", len(res.Outcomes))
	}
	if res.Outcomes[0].MethodID != existing.ID {
		t.Fatalf("the re-validation must land on the same method, got %+v", res.Outcomes[0])
	}
	after, err := h.registry.Get(context.Background(), existing.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.CurrentVersion <= existing.CurrentVersion {
		t.Fatalf("the re-validation must append a new version: before=%d after=%d", existing.CurrentVersion, after.CurrentVersion)
	}
	if after.FamilyID != existing.FamilyID {
		t.Fatalf("the family must not change: %s vs %s", after.FamilyID, existing.FamilyID)
	}
	if after.Status != methodregistry.StatusRejected {
		t.Fatalf("the verdict must come from the real validation, got %s", after.Status)
	}
}
