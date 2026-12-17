package background

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/sjzsdu/tongstock/internal/app/stockdata"
	"github.com/sjzsdu/tongstock/internal/core"
	"github.com/sjzsdu/tongstock/pkg/config"
)

// news-sync 之前挂在 serverapp 生命周期上；删掉 serverapp 后必须确认它仍被
// 装配到内核 TaskRunner（否则财经资讯只会在手动触发时更新）。
func TestStartKeepsNewsSync(t *testing.T) {
	cfg := config.DefaultConfig()
	cfg.Database.DSN = filepath.Join(t.TempDir(), "background.db")
	engine, err := core.New(context.Background(), cfg, core.WithConsistencyMode(stockdata.CacheOnly))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = engine.Close() }()

	services, err := Start(engine)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if services.News == nil {
		t.Fatal("news-sync service must stay wired after removing serverapp")
	}
	if services.Observations == nil || services.Automation == nil || services.MethodHealth == nil || services.ParadigmAlerts == nil {
		t.Fatalf("missing migrated domain service: %+v", services)
	}
}
