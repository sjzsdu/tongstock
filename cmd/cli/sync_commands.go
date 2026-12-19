package main

import (
	"fmt"
	"github.com/sjzsdu/tongstock/pkg/config"
	"github.com/sjzsdu/tongstock/pkg/param"
	"github.com/sjzsdu/tongstock/pkg/stockinfo"
	"github.com/sjzsdu/tongstock/pkg/storage"
	"github.com/sjzsdu/tongstock/pkg/tdx"
	"github.com/spf13/cobra"
	"strings"
)

var syncCmd = &cobra.Command{
	Use:   "sync",
	Short: "同步本地行情数据",
}

var (
	syncCodes       string
	syncMode        string
	syncConcurrency int
)

var syncDailyCmd = &cobra.Command{
	Use:   "daily",
	Short: "同步指定代码的日K数据",
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := param.AutoInit(); err != nil {
			return err
		}
		codes := splitCodes(syncCodes)
		if len(codes) == 0 {
			return fmt.Errorf("请通过 --codes 指定股票代码")
		}
		svc, err := dialService()
		if err != nil {
			return fmt.Errorf("连接服务器失败: %w", err)
		}
		defer svc.Close()

		result := svc.SyncDailyKlines(codes, tdx.SyncMode(syncMode), syncConcurrency)
		fmt.Printf("同步完成: 总数 %d, 成功 %d, 失败 %d\n", result.Total, result.Success, result.Failed)
		for _, item := range result.Results {
			if item.Status == "ok" {
				last := ""
				rows := 0
				if item.State != nil {
					last = item.State.LastDate
					rows = item.State.RowCount
				}
				fmt.Printf("OK %s rows=%d last=%s\n", item.Code, rows, last)
			} else {
				fmt.Printf("FAIL %s %s\n", item.Code, item.Error)
			}
		}
		if result.Failed > 0 {
			return fmt.Errorf("部分股票同步失败")
		}
		return nil
	},
}

func init() {
	syncCmd.AddCommand(syncDailyCmd)
	syncCmd.AddCommand(syncAllCmd)
	syncDailyCmd.Flags().StringVar(&syncCodes, "codes", "", "股票代码列表，逗号/空格分隔")
	syncDailyCmd.Flags().StringVar(&syncMode, "mode", "auto", "同步模式: auto/full/incremental")
	syncDailyCmd.Flags().IntVar(&syncConcurrency, "concurrency", 3, "并发数")
	syncAllCmd.Flags().StringVar(&syncMode, "mode", "auto", "同步模式: auto/full/incremental")
	syncAllCmd.Flags().IntVar(&syncConcurrency, "concurrency", 8, "并发数")
}

// syncAllCmd 同步全市场日线：代码表来自本地 stockinfo。
// 决策链路（市场快照 / 选股 / 持仓判断）要求当日覆盖率达到阈值，逐只敲代码
// 不现实，所以需要一条按证券主数据展开的全市场同步命令。
var syncAllCmd = &cobra.Command{
	Use:   "all",
	Short: "同步全市场日K数据（代码表来自本地 stockinfo）",
	Long: `按本地证券主数据（stockinfo）同步全部股票的最新日线。

示例:
  tongstock stockinfo sync    # 先补齐证券主数据
  tongstock sync all          # 再同步全市场日线
  tongstock sync all --concurrency 8`,
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		store, err := storage.New(storage.Config{Driver: cfg.Database.Driver, DSN: cfg.Database.DSN})
		if err != nil {
			return fmt.Errorf("连接数据库失败: %w", err)
		}
		defer store.Close()

		infoStore, err := stockinfo.New(store)
		if err != nil {
			return fmt.Errorf("初始化 stockinfo 存储失败: %w", err)
		}
		infos, err := infoStore.GetAll()
		if err != nil {
			return fmt.Errorf("读取证券主数据失败: %w", err)
		}
		if len(infos) == 0 {
			return fmt.Errorf("本地还没有证券主数据，请先运行 tongstock stockinfo sync")
		}

		seen := make(map[string]bool, len(infos))
		codes := make([]string, 0, len(infos))
		for _, info := range infos {
			if info.Code == "" || seen[info.Code] {
				continue
			}
			seen[info.Code] = true
			codes = append(codes, info.Code)
		}

		svc, err := dialService()
		if err != nil {
			return fmt.Errorf("连接服务器失败: %w", err)
		}
		defer svc.Close()

		fmt.Printf("同步 %d 只股票的日线（并发 %d）...\n", len(codes), syncConcurrency)
		result := svc.SyncDailyKlines(codes, tdx.SyncMode(syncMode), syncConcurrency)
		fmt.Printf("同步完成: 总数 %d, 成功 %d, 失败 %d\n", result.Total, result.Success, result.Failed)
		for _, item := range result.Results {
			if item.Status != "ok" {
				fmt.Printf("FAIL %s %s\n", item.Code, item.Error)
			}
		}
		if result.Failed > 0 {
			return fmt.Errorf("有 %d 只股票同步失败，可重新运行补齐", result.Failed)
		}
		return nil
	},
}

func splitCodes(raw string) []string {
	seen := map[string]bool{}
	var codes []string
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' || r == '\t' }) {
		code := strings.TrimSpace(part)
		if code == "" || seen[code] {
			continue
		}
		seen[code] = true
		codes = append(codes, code)
	}
	return codes
}

// Indicator command and screen command
