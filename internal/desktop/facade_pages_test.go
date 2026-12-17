package desktop

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/internal/adapter/methodregistryrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/paradigmrepo"
	"github.com/sjzsdu/tongstock/internal/adapter/selectionrepo"
	"github.com/sjzsdu/tongstock/internal/methodregistry"
	"github.com/sjzsdu/tongstock/internal/paradigms"
	"github.com/sjzsdu/tongstock/internal/selection"
	"github.com/sjzsdu/tongstock/pkg/storage"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
)

// seedPages writes one row into every repository behind the migrated pages,
// using the same repositories the CLI and the old Web UI use.
func seedPages(s *storage.Storage) {
	ctx := context.Background()
	now := time.Date(2026, 12, 16, 15, 0, 0, 0, time.Local)

	methods, err := methodregistryrepo.New(s)
	if err != nil {
		panic(err)
	}
	_ = methods.Save(ctx, &methodregistry.Method{
		ID: "m1", FamilyID: "f1", VariantID: "v1", Name: "均线突破",
		Status: methodregistry.StatusVerified, Market: "A", Universe: "all",
		CurrentVersion: 1, CreatedAt: now, UpdatedAt: now,
	}, methodregistry.AuditEvent{})

	// Selection runs have foreign keys to the market/feature snapshots.
	_, _ = s.DB().ExecContext(ctx, `INSERT INTO market_snapshot(id,snapshot_date) VALUES('ms-1','2026-12-16')`)
	_, _ = s.DB().ExecContext(ctx, `INSERT INTO feature_snapshot(id,market_snapshot_id,snapshot_date,feature_ids_json) VALUES('fs-1','ms-1','2026-12-16','[]')`)
	runs, err := selectionrepo.New(s)
	if err != nil {
		panic(err)
	}
	_ = runs.Save(ctx, &selection.Run{
		ID: "sel-1", RunHash: "hash-1", SnapshotID: "ms-1", FeatureSnapshotID: "fs-1",
		SnapshotDate: "2026-12-16", Status: "ready",
		Candidates: []selection.Candidate{{
			Rank: 1, Code: "000001", Action: "buy", Score: 88.5, DataDate: "2026-12-16",
		}},
	})

	wl, err := watchlist.New(s)
	if err != nil {
		panic(err)
	}
	_ = wl.Upsert(watchlist.WatchlistStock{Code: "000001", Name: "平安银行", Group: "银行", AddedAt: now})

	ps, err := paradigmrepo.NewSQLiteRepository(s)
	if err != nil {
		panic(err)
	}
	_ = ps.Save(&paradigms.Paradigm{
		ID: "p1", Name: "放量突破", Side: "buy", ReviewStatus: "verified",
		Validation: paradigms.ValidationSummary{ReliabilityLabel: "high"},
		CreatedAt:  now, UpdatedAt: now,
	})

	// stockpool.Store.Upsert overwrites updated_at with time.Now(), so seed the
	// row directly at a fixed instant to keep the DataDate assertion independent
	// of the day this test runs. GetAll decodes it with time.Unix in time.Local,
	// the same zone pageDate formats in.
	fixed := time.Date(2026, 12, 16, 12, 0, 0, 0, time.Local).Unix()
	_, _ = s.DB().ExecContext(ctx, `INSERT INTO stockpool(id,name,description,filters,created_at,updated_at) VALUES(?,?,?,?,?,?)`,
		"pool-1", "银行池", "银行股", "[]", fixed, fixed)
}

func seedPagesAndKlines(s *storage.Storage) {
	seedOneStock(s)
	seedPages(s)
}

func pageHasCell(p PageData, want string) bool {
	for _, row := range p.Rows {
		for _, v := range row.Cells {
			if strings.Contains(v, want) {
				return true
			}
		}
	}
	return false
}

func TestFacadePagesReturnSeededRows(t *testing.T) {
	facade := newCacheOnlyFacade(t, seedPagesAndKlines)
	ctx := context.Background()
	cases := []struct {
		id, wantCell, wantDate string
	}{
		{PageMethods, "均线突破", "2026-12-16"},
		{PageWatchlist, "平安银行", ""},
		{PageParadigms, "放量突破", "2026-12-16"},
		{PageSelection, "000001", "2026-12-16"},
		{PageBlocks, "银行池", "2026-12-16"},
		{PageSettings, "TDX 主机", ""},
	}
	for _, tc := range cases {
		t.Run(tc.id, func(t *testing.T) {
			p, err := facade.Page(ctx, tc.id)
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Rows) == 0 {
				t.Fatalf("%s returned no rows", tc.id)
			}
			if !pageHasCell(p, tc.wantCell) {
				t.Fatalf("%s missing %q; rows %+v", tc.id, tc.wantCell, p.Rows)
			}
			if tc.wantDate != "" && p.DataDate != tc.wantDate {
				t.Fatalf("%s DataDate = %q, want %q", tc.id, p.DataDate, tc.wantDate)
			}
		})
	}
}

func TestFacadePagesEmptyStateNotes(t *testing.T) {
	facade := newCacheOnlyFacade(t, nil)
	ctx := context.Background()
	for _, id := range []string{PageMethods, PageWatchlist, PageParadigms, PageSelection, PageBlocks} {
		p, err := facade.Page(ctx, id)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		if len(p.Rows) != 0 {
			t.Fatalf("%s: expected empty rows, got %d", id, len(p.Rows))
		}
		if strings.TrimSpace(p.Note) == "" {
			t.Fatalf("%s: empty state has no explanatory note", id)
		}
	}
}

func TestFacadePageUnknownID(t *testing.T) {
	facade := newCacheOnlyFacade(t, nil)
	if _, err := facade.Page(context.Background(), "not-a-page"); err == nil {
		t.Fatal("unknown page id must error")
	}
}

func TestFacadeDailyKlinesReadsSeededCache(t *testing.T) {
	facade := newCacheOnlyFacade(t, seedOneStock)
	series, err := facade.DailyKlines(context.Background(), "000001")
	if err != nil {
		t.Fatal(err)
	}
	if len(series.Points) != 2 {
		t.Fatalf("points = %d, want 2", len(series.Points))
	}
	if series.DataDate != "2026-12-16" {
		t.Fatalf("DataDate = %q, want 2026-12-16", series.DataDate)
	}
	if series.Points[1].Close != 12.3 {
		t.Fatalf("last close = %v, want 12.3", series.Points[1].Close)
	}
}

func TestFacadeDailyKlinesRejectsEmptyCode(t *testing.T) {
	facade := newCacheOnlyFacade(t, nil)
	if _, err := facade.DailyKlines(context.Background(), "  "); err == nil {
		t.Fatal("empty code must error")
	}
}
