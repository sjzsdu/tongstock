package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/sjzsdu/tongstock/internal/simtrading"
	"github.com/sjzsdu/tongstock/internal/trading"
	"github.com/sjzsdu/tongstock/pkg/config"
	"github.com/sjzsdu/tongstock/pkg/storage"
	"github.com/spf13/cobra"
)

var (
	simAccountFlag string
	simQtyFlag     int
	simPriceFlag   float64
	simReasonFlag  string
	simJSONFlag    bool
	simNewName     string
	simNewCash     float64
)

var simCmd = &cobra.Command{
	Use:   "sim",
	Short: "模拟炒股（虚拟资金按真实 A 股规则交易）",
	Long: `管理模拟账户并按 A 股规则买卖股票，与真实交易流水完全分离。

示例:
  tongstock sim account create --name 默认账户 --cash 1000000
  tongstock sim account list
  tongstock sim buy 600519 --qty 100 --price 10.00
  tongstock sim sell 600519 --qty 100
  tongstock sim positions
  tongstock sim orders
  tongstock sim perf`,
}

var simAccountCmd = &cobra.Command{
	Use:   "account",
	Short: "管理模拟账户",
	RunE:  func(cmd *cobra.Command, args []string) error { return runSimAccountList(cmd, args) },
}

var simAccountCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "创建模拟账户",
	RunE:  runSimAccountCreate,
}

var simAccountListCmd = &cobra.Command{
	Use:   "list",
	Short: "列出模拟账户",
	RunE:  runSimAccountList,
}

var simAccountResetCmd = &cobra.Command{
	Use:   "reset <account-id>",
	Short: "重置模拟账户（清空持仓、订单、成交与权益曲线）",
	Args:  cobra.ExactArgs(1),
	RunE:  runSimAccountReset,
}

var simBuyCmd = &cobra.Command{
	Use:   "buy <code>",
	Short: "模拟买入",
	Args:  cobra.ExactArgs(1),
	RunE:  func(cmd *cobra.Command, args []string) error { return runSimTrade(cmd, args, trading.OrderBuy) },
}

var simSellCmd = &cobra.Command{
	Use:   "sell <code>",
	Short: "模拟卖出",
	Args:  cobra.ExactArgs(1),
	RunE:  func(cmd *cobra.Command, args []string) error { return runSimTrade(cmd, args, trading.OrderSell) },
}

var simPositionsCmd = &cobra.Command{
	Use:   "positions",
	Short: "查看模拟持仓",
	RunE:  runSimPositions,
}

var simOrdersCmd = &cobra.Command{
	Use:   "orders",
	Short: "查看模拟订单",
	RunE:  runSimOrders,
}

var simPerfCmd = &cobra.Command{
	Use:   "perf",
	Short: "查看模拟账户绩效",
	RunE:  runSimPerf,
}

func init() {
	simAccountCreateCmd.Flags().StringVar(&simNewName, "name", "模拟账户", "账户名称")
	simAccountCreateCmd.Flags().Float64Var(&simNewCash, "cash", 1000000, "初始资金")
	simAccountCmd.AddCommand(simAccountCreateCmd, simAccountListCmd, simAccountResetCmd)

	for _, c := range []*cobra.Command{simBuyCmd, simSellCmd} {
		c.Flags().StringVar(&simAccountFlag, "account", "", "账户 ID（默认取最新账户）")
		c.Flags().IntVar(&simQtyFlag, "qty", 100, "数量")
		c.Flags().Float64Var(&simPriceFlag, "price", 0, "限价（不填按市价成交）")
		c.Flags().StringVar(&simReasonFlag, "reason", "", "下单原因")
	}
	for _, c := range []*cobra.Command{simPositionsCmd, simOrdersCmd, simPerfCmd} {
		c.Flags().StringVar(&simAccountFlag, "account", "", "账户 ID（默认取最新账户）")
		c.Flags().BoolVar(&simJSONFlag, "json", false, "以 JSON 输出")
	}

	simCmd.AddCommand(simAccountCmd, simBuyCmd, simSellCmd, simPositionsCmd, simOrdersCmd, simPerfCmd)
	rootCmd.AddCommand(simCmd)
}

func openSimService() (*simtrading.Service, func(), error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, nil, err
	}
	store, err := storage.New(storage.Config{Driver: cfg.Database.Driver, DSN: cfg.Database.DSN})
	if err != nil {
		return nil, nil, fmt.Errorf("初始化存储失败: %w", err)
	}
	st, err := simtrading.NewStore(store)
	if err != nil {
		_ = store.Close()
		return nil, nil, err
	}
	return simtrading.NewService(st, store), func() { _ = store.Close() }, nil
}

func resolveSimAccount(svc *simtrading.Service, id string) (*simtrading.Account, error) {
	if strings.TrimSpace(id) != "" {
		acc, err := svc.GetAccount(strings.TrimSpace(id))
		if err != nil {
			return nil, err
		}
		if acc == nil {
			return nil, fmt.Errorf("账户不存在: %s", id)
		}
		return acc, nil
	}
	accounts, err := svc.ListAccounts()
	if err != nil {
		return nil, err
	}
	if len(accounts) == 0 {
		return nil, fmt.Errorf("暂无模拟账户，请先运行 tongstock sim account create")
	}
	return &accounts[0], nil
}

func printSimJSON(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func runSimAccountCreate(cmd *cobra.Command, args []string) error {
	svc, cleanup, err := openSimService()
	if err != nil {
		return err
	}
	defer cleanup()
	acc, err := svc.CreateAccount(simNewName, simNewCash)
	if err != nil {
		return err
	}
	if simJSONFlag {
		return printSimJSON(acc)
	}
	fmt.Printf("✓ 已创建模拟账户 %s（%s），初始资金 %.2f\n", acc.ID, acc.Name, acc.InitialCash)
	return nil
}

func runSimAccountList(cmd *cobra.Command, args []string) error {
	svc, cleanup, err := openSimService()
	if err != nil {
		return err
	}
	defer cleanup()
	accounts, err := svc.ListAccounts()
	if err != nil {
		return err
	}
	if simJSONFlag {
		return printSimJSON(accounts)
	}
	if len(accounts) == 0 {
		fmt.Println("暂无模拟账户，使用 tongstock sim account create 创建")
		return nil
	}
	fmt.Printf("模拟账户 %d 个:\n", len(accounts))
	for _, a := range accounts {
		fmt.Printf("  %s %s 现金 %.2f 初始 %.2f\n", a.ID, a.Name, a.Cash, a.InitialCash)
	}
	return nil
}

func runSimAccountReset(cmd *cobra.Command, args []string) error {
	svc, cleanup, err := openSimService()
	if err != nil {
		return err
	}
	defer cleanup()
	if err := svc.ResetAccount(strings.TrimSpace(args[0])); err != nil {
		return err
	}
	fmt.Printf("✓ 已重置模拟账户 %s\n", args[0])
	return nil
}

func runSimTrade(cmd *cobra.Command, args []string, side trading.OrderSide) error {
	svc, cleanup, err := openSimService()
	if err != nil {
		return err
	}
	defer cleanup()
	acc, err := resolveSimAccount(svc, simAccountFlag)
	if err != nil {
		return err
	}
	orderType := trading.OrderMarket
	if simPriceFlag > 0 {
		orderType = trading.OrderLimit
	}
	o, fill, err := svc.PlaceOrder(acc.ID, args[0], "", side, orderType, simQtyFlag, simPriceFlag, simReasonFlag)
	if err != nil {
		if o != nil {
			fmt.Fprintf(os.Stderr, "✗ 订单 %s 被拒绝: %v\n", o.ID, err)
		}
		return err
	}
	if fill != nil {
		fmt.Printf("✓ 已成交 %s %s %d 股 @ %.2f，费用 %.2f\n", sideLabel(side), fill.Code, fill.Quantity, fill.Price, fill.Fee)
		return nil
	}
	fmt.Printf("✓ 已挂单 %s（限价 %.2f），等待价格触发\n", o.ID, o.LimitPrice)
	return nil
}

func sideLabel(side trading.OrderSide) string {
	if side == trading.OrderBuy {
		return "买入"
	}
	return "卖出"
}

func runSimPositions(cmd *cobra.Command, args []string) error {
	svc, cleanup, err := openSimService()
	if err != nil {
		return err
	}
	defer cleanup()
	acc, err := resolveSimAccount(svc, simAccountFlag)
	if err != nil {
		return err
	}
	positions, err := svc.Positions(acc.ID)
	if err != nil {
		return err
	}
	if simJSONFlag {
		return printSimJSON(positions)
	}
	if len(positions) == 0 {
		fmt.Println("暂无持仓")
		return nil
	}
	fmt.Printf("模拟持仓（%s）:\n", acc.Name)
	for _, p := range positions {
		fmt.Printf("  %s %s %d 股 成本 %.2f 现价 %.2f\n", p.Code, p.Name, p.Quantity, p.AverageCost, p.LastPrice)
	}
	return nil
}

func runSimOrders(cmd *cobra.Command, args []string) error {
	svc, cleanup, err := openSimService()
	if err != nil {
		return err
	}
	defer cleanup()
	acc, err := resolveSimAccount(svc, simAccountFlag)
	if err != nil {
		return err
	}
	orders, err := svc.Orders(acc.ID)
	if err != nil {
		return err
	}
	if simJSONFlag {
		return printSimJSON(orders)
	}
	if len(orders) == 0 {
		fmt.Println("暂无订单")
		return nil
	}
	fmt.Printf("模拟订单（%s）:\n", acc.Name)
	for _, o := range orders {
		fmt.Printf("  %s %s %s %s %d 股 限价 %.2f %s %s\n",
			o.CreatedAt.Format("2006-01-02 15:04"), o.ID, o.Side, o.Code, o.Quantity, o.LimitPrice, o.Status, o.RejectReason)
	}
	return nil
}

func runSimPerf(cmd *cobra.Command, args []string) error {
	svc, cleanup, err := openSimService()
	if err != nil {
		return err
	}
	defer cleanup()
	acc, err := resolveSimAccount(svc, simAccountFlag)
	if err != nil {
		return err
	}
	perf, err := svc.Performance(acc.ID)
	if err != nil {
		return err
	}
	if simJSONFlag {
		return printSimJSON(perf)
	}
	fmt.Printf("模拟账户绩效（%s）:\n", acc.Name)
	fmt.Printf("  初始资金 %.2f\n", perf.InitialCash)
	fmt.Printf("  当前现金 %.2f\n", perf.CurrentCash)
	fmt.Printf("  持仓市值 %.2f\n", perf.PositionValue)
	fmt.Printf("  总权益   %.2f\n", perf.TotalEquity)
	fmt.Printf("  收益率   %+.2f%%\n", perf.TotalReturnPct)
	fmt.Printf("  已实现盈亏 %.2f\n", perf.RealizedPnL)
	fmt.Printf("  最大回撤 %.2f%%\n", perf.MaxDrawdownPct)
	fmt.Printf("  胜率     %.2f%%\n", perf.WinRate*100)
	fmt.Printf("  成交笔数 %d\n", perf.FillCount)
	return nil
}
