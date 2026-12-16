package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/app/stockdata"
	"github.com/sjzsdu/tongstock/internal/core"
	"github.com/sjzsdu/tongstock/internal/dblock"
	"github.com/sjzsdu/tongstock/pkg/config"
	"github.com/sjzsdu/tongstock/pkg/tdx"
	"github.com/spf13/cobra"
)

// cliDataLock serializes CLI writers with the desktop app's sync task. It is
// acquired in PersistentPreRunE and released in main, including on errors.
var cliDataLock *dblock.Lock

const cliLockTimeout = 30 * time.Second

func main() {
	err := rootCmd.Execute()
	if cliDataLock != nil {
		cliDataLock.Release()
		cliDataLock = nil
	}
	if err != nil {
		var exitErr *exitCodeError
		if errors.As(err, &exitErr) {
			if exitErr.msg != "" {
				fmt.Fprintln(os.Stderr, exitErr.msg)
			}
			os.Exit(exitErr.code)
		}
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

var rootCmd = &cobra.Command{
	Use:   "tongstock",
	Short: "通达信股票数据查询工具",
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		switch strings.ToLower(strings.TrimSpace(dataConsistency)) {
		case "require_fresh", "allow_stale", "cache_only":
		default:
			return fmt.Errorf("无效的 --consistency: %s", dataConsistency)
		}
		if forceRefresh && dataConsistency == "cache_only" {
			return fmt.Errorf("--refresh 不能与 --consistency=cache_only 同时使用")
		}
		if _, err := config.Load(); err != nil {
			return err
		}
		// The legacy HTTP server is long-lived; holding a write lock for its
		// whole lifetime would block the desktop. P4 removes this transport.
		if cmd.Name() == "serve" || (cmd.Name() == "start" && cmd.Parent() != nil && cmd.Parent().Name() == "server") {
			return nil
		}
		// CLI writes (sync, snapshot builds, decisions) must serialize with
		// the desktop app's sync task on the same SQLite file.
		ctx, cancel := context.WithTimeout(cmd.Context(), cliLockTimeout)
		defer cancel()
		lock, err := dblock.Acquire(ctx, dblock.DefaultPath(), dblock.Exclusive)
		if err != nil {
			return fmt.Errorf("等待数据文件锁超时（桌面端可能正在同步）: %w", err)
		}
		cliDataLock = lock
		return nil
	},
}

var (
	dataConsistency string
	forceRefresh    bool
)

func init() {
	rootCmd.PersistentFlags().StringVar(
		&dataConsistency, "consistency", "require_fresh",
		"数据一致性: require_fresh, allow_stale, cache_only",
	)
	rootCmd.PersistentFlags().BoolVar(&forceRefresh, "refresh", false, "强制从 TDX 刷新后再从数据库读取")
}

func cliDataRequest(spec stockdata.DataSpec) stockdata.DataRequest {
	return stockdata.DataRequest{Spec: spec, Mode: cliConsistencyMode(), ForceRefresh: forceRefresh}
}

func cliConsistencyMode() stockdata.ConsistencyMode {
	switch strings.ToLower(strings.TrimSpace(dataConsistency)) {
	case "allow_stale":
		return stockdata.AllowStale
	case "cache_only":
		return stockdata.CacheOnly
	default:
		return stockdata.RequireFresh
	}
}

// dialService returns the legacy upstream-only service used by commands whose
// data type has not yet migrated to the unified read path. Construction lives
// in the shared kernel; the service still owns its client + storage so existing
// `defer service.Close()` call sites keep working unchanged.
func dialService() (*tdx.Service, error) {
	if cliConsistencyMode() == stockdata.CacheOnly {
		return nil, fmt.Errorf("当前命令仅支持 TDX 上游，cache_only 禁止网络连接；请改用本地 kline/indicator/screen，或显式执行 sync/refresh")
	}
	cfg, err := config.Load()
	if err != nil {
		return nil, err
	}
	return core.NewUpstreamService(cfg)
}

// dialStockData builds the unified stockdata service through the shared
// kernel. The kernel owns storage/executor/provider; the returned cleanup
// closes them all in reverse order.
func dialStockData(ctx context.Context) (*stockdata.Service, func(), error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, nil, err
	}
	mode := cliConsistencyMode()
	opts := []core.Option{core.WithConsistencyMode(mode)}
	if mode != stockdata.CacheOnly {
		// Preserve the CLI's historical single-client, no-redial upstream path.
		opts = append(opts, core.WithExecutorSize(1), core.WithRedial(false))
	}
	engine, err := core.New(ctx, cfg, opts...)
	if err != nil {
		return nil, nil, err
	}
	return engine.StockData, func() { _ = engine.Close() }, nil
}

func cliDataError(err error, spec stockdata.DataSpec) error {
	if err == nil {
		return nil
	}
	if cliConsistencyMode() == stockdata.CacheOnly && stockdata.CodeOf(err) == stockdata.ErrCacheMiss {
		return fmt.Errorf("%w；本地缓存缺少 %s 数据，请显式执行同步（如 tongstock sync daily --codes %s --consistency=require_fresh），或使用 --consistency=require_fresh --refresh 重试",
			err, spec.Code, spec.Code)
	}
	return err
}

func init() {
	rootCmd.AddCommand(quoteCmd)
	rootCmd.AddCommand(codesCmd)
	rootCmd.AddCommand(blockCmd)
	rootCmd.AddCommand(countCmd)
	rootCmd.AddCommand(auctionCmd)
	rootCmd.AddCommand(klineCmd)
	rootCmd.AddCommand(indicatorCmd)
	rootCmd.AddCommand(screenCmd)
	rootCmd.AddCommand(syncCmd)
	rootCmd.AddCommand(qualityCmd)
	rootCmd.AddCommand(archCmd)
	rootCmd.AddCommand(newsCmd)
	rootCmd.AddCommand(topicCmd)
	rootCmd.AddCommand(companyCmd)
	rootCmd.AddCommand(companyContentCmd)
	rootCmd.AddCommand(financeCmd)
	rootCmd.AddCommand(xdxrCmd)
	rootCmd.AddCommand(stockinfoCmd)
}
