package simtrading

import (
	"time"

	"github.com/sjzsdu/tongstock/internal/trading"
)

// Account is one simulated trading account.
type Account struct {
	ID          string                     `json:"id"`
	Name        string                     `json:"name"`
	InitialCash float64                    `json:"initial_cash"`
	Cash        float64                    `json:"cash"`
	Status      string                     `json:"status"` // active / archived
	Constraints trading.TradingConstraints `json:"constraints"`
	CostModel   trading.CostModel          `json:"cost_model"`
	CreatedAt   time.Time                  `json:"created_at"`
	UpdatedAt   time.Time                  `json:"updated_at"`
}

// Position is one open simulated position.
type Position struct {
	AccountID   string    `json:"account_id"`
	Code        string    `json:"code"`
	Name        string    `json:"name"`
	Quantity    int       `json:"quantity"`
	AverageCost float64   `json:"average_cost"`
	AccruedFees float64   `json:"accrued_fees"`
	BuyDate     time.Time `json:"buy_date"`
	LastPrice   float64   `json:"last_price"`
	ChangePct   float64   `json:"change_pct"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// OrderSide aliases trading side for clarity.
type OrderSide = trading.OrderSide

// OrderType aliases trading order type.
type OrderType = trading.OrderType

// Order is one simulated order.
type Order struct {
	ID           string    `json:"id"`
	AccountID    string    `json:"account_id"`
	Code         string    `json:"code"`
	Side         OrderSide `json:"side"`
	Type         OrderType `json:"type"`
	Quantity     int       `json:"quantity"`
	LimitPrice   float64   `json:"limit_price"`
	Status       string    `json:"status"` // pending / filled / partial / rejected / cancelled
	RejectReason string    `json:"reject_reason,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

// Fill is one simulated execution.
type Fill struct {
	ID         string    `json:"id"`
	OrderID    string    `json:"order_id"`
	AccountID  string    `json:"account_id"`
	Code       string    `json:"code"`
	Side       OrderSide `json:"side"`
	Quantity   int       `json:"quantity"`
	Price      float64   `json:"price"`
	Fee        float64   `json:"fee"`
	ExecutedAt time.Time `json:"executed_at"`
}

// EquityPoint is one point on the equity curve.
type EquityPoint struct {
	AccountID string    `json:"account_id"`
	Date      time.Time `json:"date"`
	Cash      float64   `json:"cash"`
	Value     float64   `json:"position_value"`
	Total     float64   `json:"total_equity"`
}

// Performance summarizes an account.
type Performance struct {
	InitialCash    float64 `json:"initial_cash"`
	CurrentCash    float64 `json:"current_cash"`
	PositionValue  float64 `json:"position_value"`
	TotalEquity    float64 `json:"total_equity"`
	TotalReturnPct float64 `json:"total_return_pct"`
	RealizedPnL    float64 `json:"realized_pnl"`
	MaxDrawdownPct float64 `json:"max_drawdown_pct"`
	WinRate        float64 `json:"win_rate"`
	FillCount      int     `json:"fill_count"`
}
