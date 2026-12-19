package methodresearchrepo

import (
	"context"
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/internal/methodresearch"
	"github.com/sjzsdu/tongstock/pkg/storage"
)

func TestSQLiteRepositoryPersistsSourceEvidenceSeparately(t *testing.T) {
	store, err := storage.New(storage.Config{Driver: "sqlite3", DSN: filepath.Join(t.TempDir(), "source-evidence.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	repo, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	result := &methodresearch.ResearchResult{
		ResearchID: "real-source-case", FamilyID: "method-family-turtle", Input: methodresearch.ResearchInput{Kind: methodresearch.InputURL, Value: "https://www.turtletrader.com/rules/"},
		MethodName: "海龟交易法", Status: methodresearch.StatusComplete, CreatedAt: time.Date(2026, 8, 2, 0, 0, 0, 0, time.UTC),
		Sources:        []methodresearch.SourceDocument{{ID: "rules", URL: "https://www.turtletrader.com/rules/", Title: "The Original Turtle Trading Rules", Publisher: "TurtleTrader", RetrievedAt: time.Date(2026, 8, 2, 0, 0, 0, 0, time.UTC), Tier: methodresearch.TierSecondary, ContentHash: fmt.Sprintf("%x", sha256.Sum256([]byte("System One uses a twenty-day breakout.")))}},
		ValidationJobs: []methodresearch.ValidationHandoff{{JobID: "real-source-case:system-1", FamilyID: "method-family-turtle", VariantID: "system-1", MethodHash: "method-content-hash", Scope: "universe_all", Status: "queued"}},
	}
	result.ResultHash = result.ComputeHash()
	if err := repo.Save(context.Background(), result); err != nil {
		t.Fatal(err)
	}
	loaded, err := repo.Get(context.Background(), result.ResearchID)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.ResultHash != result.ResultHash || len(loaded.Sources) != 1 {
		t.Fatalf("loaded=%+v", loaded)
	}
	var count int
	if err := store.DB().QueryRow(`SELECT COUNT(*) FROM method_source_evidence WHERE research_id=?`, result.ResearchID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("source evidence rows=%d", count)
	}
	if err := store.DB().QueryRow(`SELECT COUNT(*) FROM method_validation_queue WHERE research_id=? AND status='queued'`, result.ResearchID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("validation queue rows=%d", count)
	}
}

func TestSQLiteRepositoryListReturnsNewestFirst(t *testing.T) {
	store, err := storage.New(storage.Config{Driver: "sqlite3", DSN: filepath.Join(t.TempDir(), "history.db")})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	repo, err := New(store)
	if err != nil {
		t.Fatal(err)
	}
	// Saved out of order on purpose: the list orders by created_at, not by
	// insertion. Each result carries a distinct name so its hash differs.
	saved := []struct {
		id     string
		name   string
		status methodresearch.Status
		at     time.Time
	}{
		{"research-middle", "中期方法", methodresearch.StatusConflict, time.Date(2026, 8, 3, 0, 0, 0, 0, time.UTC)},
		{"research-newest", "最新方法", methodresearch.StatusComplete, time.Date(2026, 8, 5, 0, 0, 0, 0, time.UTC)},
		{"research-oldest", "最早方法", methodresearch.StatusInsufficient, time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)},
	}
	for _, row := range saved {
		result := &methodresearch.ResearchResult{
			ResearchID: row.id, FamilyID: "method-family-" + row.id, Input: methodresearch.ResearchInput{Kind: methodresearch.InputName, Value: row.name},
			MethodName: row.name, Status: row.status, CreatedAt: row.at,
		}
		result.ResultHash = result.ComputeHash()
		if err := repo.Save(context.Background(), result); err != nil {
			t.Fatal(err)
		}
	}

	list, err := repo.List(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"research-newest", "research-middle", "research-oldest"}
	if len(list) != len(want) {
		t.Fatalf("list=%+v", list)
	}
	for i, id := range want {
		if list[i].ID != id {
			t.Fatalf("list[%d]=%s, want %s (full %+v)", i, list[i].ID, id, list)
		}
	}
	if list[0].Status != methodresearch.StatusComplete || list[0].MethodName != "最新方法" || list[0].FamilyID != "method-family-research-newest" {
		t.Fatalf("summary fields=%+v", list[0])
	}
	if !list[0].CreatedAt.Equal(saved[1].at) {
		t.Fatalf("created at=%v, want %v", list[0].CreatedAt, saved[1].at)
	}

	limited, err := repo.List(context.Background(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(limited) != 1 || limited[0].ID != "research-newest" {
		t.Fatalf("limited list=%+v", limited)
	}
}
