package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/pkg/config"
	"github.com/sjzsdu/tongstock/pkg/stockinfo"
	"github.com/sjzsdu/tongstock/pkg/storage"
	"github.com/spf13/cobra"
)

var (
	stockinfoJSON     bool
	stockinfoExchange string
	stockinfoForce    bool
)

// stockinfoCmd 获取个股基础信息
var stockinfoCmd = &cobra.Command{
	Use:   "stockinfo [code]",
	Short: "查看个股基础信息（来自本地 stockinfo 库）",
	Long: `获取指定股票的基础信息，包括价格、市值、财务指标等。

示例:
  tongstock stockinfo 000001
  tongstock stockinfo 600519 --json
  tongstock stockinfo --exchange sh  # 列出上交所所有股票
  tongstock stockinfo sync           # 从 TDX 同步数据`,
	Args: cobra.MaximumNArgs(1),
	RunE: runStockinfo,
}

func init() {
	stockinfoCmd.Flags().BoolVar(&stockinfoJSON, "json", false, "以 JSON 输出")
	stockinfoCmd.Flags().StringVar(&stockinfoExchange, "exchange", "", "按交易所筛选 (sh/sz/bj)")
	stockinfoCmd.AddCommand(stockinfoSyncCmd)
}

func runStockinfo(cmd *cobra.Command, args []string) error {
	code := ""
	if len(args) > 0 {
		code = strings.TrimSpace(args[0])
	}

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

	// 列出所有股票
	if code == "" && stockinfoExchange == "" {
		infos, err := infoStore.GetAll()
		if err != nil {
			return fmt.Errorf("获取股票列表失败: %w", err)
		}

		if stockinfoJSON {
			enc := json.NewEncoder(os.Stdout)
			return enc.Encode(map[string]interface{}{
				"total": len(infos),
				"infos": infos,
			})
		}

		fmt.Printf("股票列表 (共 %d 只):\n", len(infos))
		for i, info := range infos {
			if i >= 50 {
				fmt.Printf("  ... 仅显示前 50 只\n")
				break
			}
			fmt.Printf("  %s %s  价格: %.2f  涨跌: %s%%\n", cyan(info.Code), info.Name, info.Price,
				changeStyle(info.ChangePct, fmt.Sprintf("%+.2f", info.ChangePct)))
		}
		return nil
	}

	// 按交易所筛选
	if stockinfoExchange != "" {
		infos, err := infoStore.GetByExchange(stockinfoExchange)
		if err != nil {
			return fmt.Errorf("获取 %s 交易所股票失败: %w", stockinfoExchange, err)
		}

		if stockinfoJSON {
			enc := json.NewEncoder(os.Stdout)
			return enc.Encode(map[string]interface{}{
				"exchange": stockinfoExchange,
				"total":    len(infos),
				"infos":    infos,
			})
		}

		fmt.Printf("%s 交易所股票 (共 %d 只):\n", strings.ToUpper(stockinfoExchange), len(infos))
		for i, info := range infos {
			if i >= 50 {
				fmt.Printf("  ... 仅显示前 50 只\n")
				break
			}
			fmt.Printf("  %s %s  价格: %.2f  涨跌: %s%%\n", cyan(info.Code), info.Name, info.Price,
				changeStyle(info.ChangePct, fmt.Sprintf("%+.2f", info.ChangePct)))
		}
		return nil
	}

	// 查询单只股票
	info, err := infoStore.GetByCode(code)
	if err != nil {
		return fmt.Errorf("获取 %s 信息失败: %w\n提示: 请先运行 tongstock stockinfo sync 同步数据", code, err)
	}

	if stockinfoJSON {
		enc := json.NewEncoder(os.Stdout)
		return enc.Encode(info)
	}

	fmt.Printf("%s\n", bold(fmt.Sprintf("股票基础信息 (%s %s):", info.Code, info.Name)))
	fmt.Printf("  交易所:     %s\n", info.Exchange)
	fmt.Printf("  价格:       %.2f\n", info.Price)
	fmt.Printf("  涨跌幅:     %s%%\n", changeStyle(info.ChangePct, fmt.Sprintf("%+.2f", info.ChangePct)))
	fmt.Printf("  成交量:     %.0f 手\n", info.Volume)
	fmt.Printf("  成交额:     %.2f 万元\n", info.Amount)
	fmt.Printf("  换手率:     %.2f%%\n", info.TurnoverRate)
	fmt.Printf("  流通股本:   %.2f 万股\n", info.LiuTongGuBen)
	fmt.Printf("  总股本:     %.2f 万股\n", info.ZongGuBen)
	fmt.Printf("  流通市值:   %.2f 亿元\n", info.MarketCap)
	fmt.Printf("  总市值:     %.2f 亿元\n", info.TotalMarketCap)
	fmt.Printf("  净资产:     %.2f 万元\n", info.JingZiChan)
	fmt.Printf("  净利润:     %.2f 万元\n", info.JingLiRun)
	fmt.Printf("  每股净资产: %.2f 元\n", info.MeiGuJingZiChan)
	if info.StFlag != 0 {
		fmt.Printf("  ST 标记:    是\n")
	}
	return nil
}

// stockinfoSyncCmd 从 TDX 同步股票基础信息
var stockinfoSyncCmd = &cobra.Command{
	Use:   "sync",
	Short: "从 TDX 同步股票基础信息到本地数据库",
	Long: `从通达信服务器拉取最新的股票行情和财务数据，写入本地 stockinfo 库。

示例:
  tongstock stockinfo sync           # 同步所有交易所
  tongstock stockinfo sync --force   # 强制全量同步（忽略24小时新鲜窗口）`,
	RunE: runStockinfoSync,
}

func init() {
	stockinfoSyncCmd.Flags().BoolVar(&stockinfoForce, "force", false, "强制全量同步")
}

func runStockinfoSync(cmd *cobra.Command, args []string) error {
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

	svc, err := dialService()
	if err != nil {
		return err
	}

	startTime := time.Now()
	result, err := stockinfo.SyncAll(cmd.Context(), infoStore, svc, stockinfoForce, func(p stockinfo.SyncProgress) {
		if p.Done%100 == 0 {
			fmt.Printf("  已处理 %d 只 (成功: %d, 跳过: %d, 失败: %d)\n", p.Done, p.Success, p.Skipped, p.Failed)
		}
	})
	if err != nil {
		return fmt.Errorf("同步证券主数据失败: %w", err)
	}

	elapsed := time.Since(startTime)
	fmt.Printf("\n同步完成! 耗时: %s\n", elapsed.Round(time.Second))
	fmt.Printf("  总处理: %d 只\n", result.Processed)
	fmt.Printf("  成功:   %d 只\n", result.Success)
	fmt.Printf("  跳过:   %d 只 (数据新鲜)\n", result.Skipped)
	fmt.Printf("  失败:   %d 只\n", result.Failed)

	return nil
}
