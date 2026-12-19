package desktop

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/sjzsdu/tongstock/pkg/stockinfo"
	"github.com/sjzsdu/tongstock/pkg/trading"
)

// TradeInput is what the holdings page submits for one trade.
type TradeInput struct {
	Code     string  `json:"code"`
	Name     string  `json:"name"`
	Action   string  `json:"action"`
	Price    float64 `json:"price"`
	Quantity int     `json:"quantity"`
	Reason   string  `json:"reason"`
}

// Holding is one open position aggregated from the trade ledger.
type Holding struct {
	Code          string  `json:"code"`
	Name          string  `json:"name"`
	Quantity      int     `json:"quantity"`
	QuantityKnown bool    `json:"quantity_known"`
	AverageCost   float64 `json:"average_cost"`
	CurrentPrice  float64 `json:"current_price"`
	PriceKnown    bool    `json:"price_known"`
	UnrealizedPnL float64 `json:"unrealized_pnl"`
	PnLPct        float64 `json:"pnl_pct"`
}

// HoldingsService is what the holdings and trading page reads and writes.
type HoldingsService interface {
	Holdings(ctx context.Context) ([]Holding, error)
	Trades(ctx context.Context) ([]trading.Trade, error)
	RecordTrade(ctx context.Context, in TradeInput) error
	DeleteTrade(ctx context.Context, id int64) error
}

// Holdings returns the open positions, with the current price taken from
// the local securities master. A missing price leaves PriceKnown false so
// the view can show "—".
func (f *Facade) Holdings(ctx context.Context) ([]Holding, error) {
	positions, err := f.holdings.GetAllPositions()
	if err != nil {
		return nil, fmt.Errorf("读取持仓失败: %w", err)
	}
	out := make([]Holding, 0, len(positions))
	for _, p := range positions {
		h := Holding{
			Code:          p.Code,
			Name:          strings.TrimSpace(p.Name),
			Quantity:      p.Quantity,
			QuantityKnown: p.QuantityKnown,
			AverageCost:   p.AverageCost,
		}
		if h.Name == "" {
			h.Name = f.nameOf(p.Code)
		}
		if f.stockinfo != nil {
			if info, err := f.stockinfo.GetByCode(p.Code); err == nil && info != nil && info.Price > 0 {
				h.CurrentPrice = info.Price
				h.PriceKnown = true
			}
		}
		if h.PriceKnown && h.QuantityKnown && h.Quantity > 0 && h.AverageCost > 0 {
			h.UnrealizedPnL = (h.CurrentPrice - h.AverageCost) * float64(h.Quantity)
			h.PnLPct = (h.CurrentPrice - h.AverageCost) / h.AverageCost * 100
		}
		out = append(out, h)
	}
	return out, nil
}

// Trades returns the trade ledger, newest first.
func (f *Facade) Trades(ctx context.Context) ([]trading.Trade, error) {
	trades, err := f.holdings.GetAll()
	if err != nil {
		return nil, fmt.Errorf("读取交易流水失败: %w", err)
	}
	return trades, nil
}

// RecordTrade validates and writes one trade under the write lock.
func (f *Facade) RecordTrade(ctx context.Context, in TradeInput) error {
	code := strings.TrimSpace(in.Code)
	if !regexp.MustCompile(`^\d{6}$`).MatchString(code) {
		return fmt.Errorf("代码必须为 6 位数字")
	}
	if in.Quantity <= 0 {
		return fmt.Errorf("数量必须大于 0")
	}
	if in.Price <= 0 {
		return fmt.Errorf("价格必须大于 0")
	}
	action := trading.TradeAction(strings.ToLower(strings.TrimSpace(in.Action)))
	if action != trading.TradeBuy && action != trading.TradeSell {
		return fmt.Errorf("交易方向必须为买入或卖出")
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = f.nameOf(code)
	}
	trade := trading.Trade{
		Code: code, Name: name, Action: action,
		Price: in.Price, Quantity: in.Quantity,
		Reason: strings.TrimSpace(in.Reason),
	}
	err := f.withWriteLock(ctx, func() error {
		_, err := f.holdings.Create(trade)
		return err
	})
	if err != nil {
		return fmt.Errorf("记录交易失败: %w", err)
	}
	return nil
}

// DeleteTrade removes one trade under the write lock.
func (f *Facade) DeleteTrade(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("缺少交易记录 ID")
	}
	err := f.withWriteLock(ctx, func() error {
		return f.holdings.Delete(id)
	})
	if err != nil {
		return fmt.Errorf("删除交易记录失败: %w", err)
	}
	return nil
}

// HoldingsService interface satisfaction for stockinfo import alias.
var _ = stockinfo.Store{}
var _ = trading.Trade{}
