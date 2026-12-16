package core

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/internal/app/stockdata"
	"github.com/sjzsdu/tongstock/pkg/config"
	"github.com/sjzsdu/tongstock/pkg/storage"
	"github.com/sjzsdu/tongstock/pkg/tdx"
)

func TestNewCacheOnlyNeverBuildsNetwork(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cache-only.db")
	seed, err := storage.New(storage.Config{Driver: "sqlite3", DSN: path})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := seed.DB().Exec(`INSERT INTO kline
		(code, ktype, date, open, high, low, close, volume, amount)
		VALUES ('600000', 9, '20260730', 10, 10.2, 9.8, 10.1, 100000, 1010000)`); err != nil {
		t.Fatal(err)
	}
	if err := seed.Close(); err != nil {
		t.Fatal(err)
	}

	cfg := config.DefaultConfig()
	cfg.Database.DSN = path
	factoryCalls := 0
	engine, err := New(context.Background(), cfg,
		WithConsistencyMode(stockdata.CacheOnly),
		WithExecutorFactory(func() (tdx.Executor, error) {
			factoryCalls++
			return nil, errors.New("network factory must not be called")
		}),
	)
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()

	if factoryCalls != 0 {
		t.Fatalf("executor factory calls = %d, want 0", factoryCalls)
	}
	if engine.Executor != nil || engine.Data != nil {
		t.Fatal("cache-only engine must not own an executor or tdx.Service")
	}
	if engine.StockData == nil || engine.Storage == nil {
		t.Fatal("cache-only engine must own storage and the unified service")
	}
	result, err := engine.StockData.Query(context.Background(), stockdata.DataRequest{
		Mode: stockdata.CacheOnly,
		Spec: stockdata.DataSpec{
			Type: stockdata.DataKline, Market: "sh", Code: "600000",
			Granularity: "day", KType: 9,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Klines) != 1 || result.Metadata.SyncStatus != "cache" {
		t.Fatalf("cache-only result = %+v", result)
	}
}

func TestEngineCloseCancelsTasksAndIsIdempotent(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Database.DSN = filepath.Join(t.TempDir(), "kernel.db")
	engine, err := New(context.Background(), cfg, WithConsistencyMode(stockdata.CacheOnly))
	if err != nil {
		t.Fatal(err)
	}
	stopped := make(chan struct{})
	engine.Tasks.Run("observer", func(ctx context.Context) {
		<-ctx.Done()
		close(stopped)
	})

	if err := engine.Close(); err != nil {
		t.Fatalf("first Close() = %v", err)
	}
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("task did not observe shutdown cancellation")
	}
	if err := engine.Close(); err != nil {
		t.Fatalf("second Close() = %v", err)
	}
}

func TestNewRejectsNilConfig(t *testing.T) {
	if _, err := New(context.Background(), nil); err == nil {
		t.Fatal("New(nil config) should fail")
	}
	if _, err := NewUpstreamService(nil); err == nil {
		t.Fatal("NewUpstreamService(nil config) should fail")
	}
}
