package desktop

import (
	"context"
	"strings"
	"testing"

	"github.com/sjzsdu/tongstock/internal/adapter/selectionrepo"
	"github.com/sjzsdu/tongstock/internal/selection"
	"github.com/sjzsdu/tongstock/pkg/storage"
)

// seedSelectionRunWithCandidates writes one finished run with one
// candidate in it, so that the page can be read with a result in it.
func seedSelectionRunWithCandidates(s *storage.Storage) {
	ctx := context.Background()
	_, _ = s.DB().ExecContext(ctx, `INSERT INTO market_snapshot(id,snapshot_date) VALUES('ms-sel-1','2026-12-16')`)
	_, _ = s.DB().ExecContext(ctx, `INSERT INTO feature_snapshot(id,market_snapshot_id,snapshot_date,feature_ids_json) VALUES('fs-sel-1','ms-sel-1','2026-12-16','[]')`)
	runs, err := selectionrepo.New(s)
	if err != nil {
		panic(err)
	}
	_ = runs.Save(ctx, &selection.Run{
		ID: "sel-1", RunHash: "hash-sel-1", SnapshotID: "ms-sel-1", FeatureSnapshotID: "fs-sel-1",
		SnapshotDate: "2026-12-16", Status: "completed",
		Candidates: []selection.Candidate{{
			Rank: 1, Code: "000001", Action: "buy", Score: 88.5, DataDate: "2026-12-16",
		}},
	})
}

// seedSelectionRunWithoutCandidates writes one finished run that kept no
// candidate, so that the page can be read in its empty state.
func seedSelectionRunWithoutCandidates(s *storage.Storage) {
	ctx := context.Background()
	_, _ = s.DB().ExecContext(ctx, `INSERT INTO market_snapshot(id,snapshot_date) VALUES('ms-sel-2','2026-12-16')`)
	_, _ = s.DB().ExecContext(ctx, `INSERT INTO feature_snapshot(id,market_snapshot_id,snapshot_date,feature_ids_json) VALUES('fs-sel-2','ms-sel-2','2026-12-16','[]')`)
	runs, err := selectionrepo.New(s)
	if err != nil {
		panic(err)
	}
	_ = runs.Save(ctx, &selection.Run{
		ID: "sel-2", RunHash: "hash-sel-2", SnapshotID: "ms-sel-2", FeatureSnapshotID: "fs-sel-2",
		SnapshotDate: "2026-12-16", Status: "completed",
	})
}

// The state of the run reads in Chinese under the head of the page, and
// the row keeps the state of the kernel, so that the page can write it
// the way every other state of the desktop is written.
func TestTheSelectionPageWritesTheStateOfTheRunInChinese(t *testing.T) {
	facade := newCacheOnlyFacade(t, seedSelectionRunWithCandidates)
	p, err := facade.Page(context.Background(), PageSelection)
	if err != nil {
		t.Fatal(err)
	}
	if p.Status != "已完成" {
		t.Fatalf("the page shows the state %q, want the Chinese of it", p.Status)
	}
	if len(p.Rows) != 1 {
		t.Fatalf("the page returned %d rows, want 1", len(p.Rows))
	}
	if got := p.Rows[0].Cells["status"]; got != "completed" {
		t.Fatalf("the row keeps the state %q, want the one of the kernel", got)
	}
}

// The table of the results carries the state of the run in its own
// column, so that the page can write it in Chinese.
func TestTheSelectionPageHasAStateColumn(t *testing.T) {
	facade := newCacheOnlyFacade(t, seedSelectionRunWithCandidates)
	p, err := facade.Page(context.Background(), PageSelection)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range p.Columns {
		if c.Key == "status" {
			if c.Label != "状态" {
				t.Fatalf("the state column is named %q, want %q", c.Label, "状态")
			}
			return
		}
	}
	t.Fatalf("the table of the results has no state column; columns %+v", p.Columns)
}

// No candidate is a conclusion, not a failure: the empty state says so.
func TestTheSelectionPageSaysThatNoCandidateIsAConclusion(t *testing.T) {
	facade := newCacheOnlyFacade(t, seedSelectionRunWithoutCandidates)
	p, err := facade.Page(context.Background(), PageSelection)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Note, "没有候选是结论，不是失败") {
		t.Fatalf("the page does not say that no candidate is a conclusion; note %q", p.Note)
	}
	if !strings.Contains(p.Note, "0 个方法通过验证") || !strings.Contains(p.Note, "我的选股方法") {
		t.Fatalf("the page does not say the reason is the method library and what to do next; note %q", p.Note)
	}
	if strings.Contains(p.Note, "sel-") {
		t.Fatalf("the page shows the run id; note %q", p.Note)
	}
}

// seedSelectionRunGatedByWinRate writes a finished run whose methods were
// all turned away by the win-rate gate, so that the empty state can say so.
func seedSelectionRunGatedByWinRate(s *storage.Storage) {
	ctx := context.Background()
	_, _ = s.DB().ExecContext(ctx, `INSERT INTO market_snapshot(id,snapshot_date) VALUES('ms-sel-3','2026-12-16')`)
	_, _ = s.DB().ExecContext(ctx, `INSERT INTO feature_snapshot(id,market_snapshot_id,snapshot_date,feature_ids_json) VALUES('fs-sel-3','ms-sel-3','2026-12-16','[]')`)
	runs, err := selectionrepo.New(s)
	if err != nil {
		panic(err)
	}
	_ = runs.Save(ctx, &selection.Run{
		ID: "sel-3", RunHash: "hash-sel-3", SnapshotID: "ms-sel-3", FeatureSnapshotID: "fs-sel-3",
		SnapshotDate: "2026-12-16", Status: "completed", EligibleMethods: 2,
		Exclusions: []selection.Exclusion{
			{MethodID: "m-low", ReasonCode: "evidence_win_rate_below_floor", Detail: "样本外胜率 47.1% 低于下限 50.0%"},
		},
	})
}

// The empty state says which methods the win-rate gate turned away: an
// empty list must not look like a broken market.
func TestTheSelectionPageSaysWhichMethodsTheWinRateGateTurnedAway(t *testing.T) {
	facade := newCacheOnlyFacade(t, seedSelectionRunGatedByWinRate)
	p, err := facade.Page(context.Background(), PageSelection)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(p.Note, "胜率") || !strings.Contains(p.Note, "1 个方法") {
		t.Fatalf("the page does not say which methods the win-rate gate turned away; note %q", p.Note)
	}
}

// The state of a run reads in Chinese, and a state nobody knows comes
// back as it came, in the muted tone.
func TestTheStateOfARunReadsInChinese(t *testing.T) {
	cases := []struct{ in, wantLabel, wantTone string }{
		{"completed", "已完成", deskToneOK},
		{"ready", "可用", deskToneOK},
		{"running", "运行中", deskToneAttention},
		{"partial", "部分完成", deskToneAttention},
		{"failed", "失败", deskToneBlocked},
		{"COMPLETED", "已完成", deskToneOK},
		{"  completed  ", "已完成", deskToneOK},
		{"odd", "odd", deskToneMuted},
	}
	for _, c := range cases {
		label, tone := deskSelectionStatus(c.in)
		if label != c.wantLabel || tone != c.wantTone {
			t.Errorf("deskSelectionStatus(%q) = (%q, %q), want (%q, %q)", c.in, label, tone, c.wantLabel, c.wantTone)
		}
	}
}
