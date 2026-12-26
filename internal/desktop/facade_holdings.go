package desktop

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/sjzsdu/tongstock/internal/trading"
)

// TradeInput is what 今日决策 and 持仓卖出 submit for one trade. All trades go
// to the default simulated account; there is no separate real ledger.
type TradeInput struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Action   string `json:"action"`
	Quantity int    `json:"quantity"`
	Reason   string `json:"reason"`
}

// HoldingsService is what the decision pages use to record a trade.
type HoldingsService interface {
	RecordTrade(ctx context.Context, in TradeInput) error
}

// RecordTrade places a market order in the default simulated account under
// the write lock. The latest market price is used, so the A-share rules
// (T+1, price limits, fees) apply.
func (f *Facade) RecordTrade(ctx context.Context, in TradeInput) error {
	code := strings.TrimSpace(in.Code)
	if !regexp.MustCompile(`^\d{6}$`).MatchString(code) {
		return fmt.Errorf("代码必须为 6 位数字")
	}
	if in.Quantity <= 0 {
		return fmt.Errorf("数量必须大于 0")
	}
	side := trading.OrderBuy
	switch strings.ToLower(strings.TrimSpace(in.Action)) {
	case "buy":
		side = trading.OrderBuy
	case "sell":
		side = trading.OrderSell
	default:
		return fmt.Errorf("交易方向必须为买入或卖出")
	}
	if f.sim == nil {
		return fmt.Errorf("模拟交易不可用")
	}
	name := strings.TrimSpace(in.Name)
	reason := strings.TrimSpace(in.Reason)
	err := f.withWriteLock(ctx, func() error {
		acc, err := f.sim.DefaultAccount()
		if err != nil {
			return err
		}
		_, _, err = f.sim.PlaceOrder(acc.ID, code, name, side, in.Quantity, reason)
		return err
	})
	if err != nil {
		return fmt.Errorf("记录交易失败: %w", err)
	}
	return nil
}
