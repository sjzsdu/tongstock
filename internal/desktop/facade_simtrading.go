package desktop

import (
	"context"
	"fmt"

	"github.com/sjzsdu/tongstock/internal/simtrading"
	"github.com/sjzsdu/tongstock/internal/trading"
)

// SimTradingService is what the simulated trading page reads and writes.
type SimTradingService interface {
	SimCreateAccount(ctx context.Context, name string, initialCash float64) (*simtrading.Account, error)
	SimListAccounts(ctx context.Context) ([]simtrading.Account, error)
	SimGetAccount(ctx context.Context, id string) (*simtrading.Account, error)
	SimResetAccount(ctx context.Context, id string) error
	SimPlaceOrder(ctx context.Context, accountID, code, name string, side trading.OrderSide, orderType trading.OrderType, qty int, limitPrice float64, reason string) (*simtrading.Order, *simtrading.Fill, error)
	SimCancelOrder(ctx context.Context, id string) error
	SimPositions(ctx context.Context, accountID string) ([]simtrading.Position, error)
	SimOrders(ctx context.Context, accountID string) ([]simtrading.Order, error)
	SimFills(ctx context.Context, accountID string) ([]simtrading.Fill, error)
	SimEquityCurve(ctx context.Context, accountID string) ([]simtrading.EquityPoint, error)
	SimPerformance(ctx context.Context, accountID string) (*simtrading.Performance, error)
	SimRefreshPending(ctx context.Context, accountID string) (int, int, error)
}

func (f *Facade) SimCreateAccount(ctx context.Context, name string, initialCash float64) (*simtrading.Account, error) {
	if f.sim == nil {
		return nil, fmt.Errorf("模拟交易不可用")
	}
	var out *simtrading.Account
	var err error
	err = f.withWriteLock(ctx, func() error {
		out, err = f.sim.CreateAccount(name, initialCash)
		return err
	})
	return out, err
}

func (f *Facade) SimListAccounts(ctx context.Context) ([]simtrading.Account, error) {
	if f.sim == nil {
		return nil, fmt.Errorf("模拟交易不可用")
	}
	return f.sim.ListAccounts()
}

func (f *Facade) SimGetAccount(ctx context.Context, id string) (*simtrading.Account, error) {
	if f.sim == nil {
		return nil, fmt.Errorf("模拟交易不可用")
	}
	return f.sim.GetAccount(id)
}

func (f *Facade) SimResetAccount(ctx context.Context, id string) error {
	if f.sim == nil {
		return fmt.Errorf("模拟交易不可用")
	}
	return f.withWriteLock(ctx, func() error { return f.sim.ResetAccount(id) })
}

func (f *Facade) SimPlaceOrder(ctx context.Context, accountID, code, name string, side trading.OrderSide, orderType trading.OrderType, qty int, limitPrice float64, reason string) (*simtrading.Order, *simtrading.Fill, error) {
	if f.sim == nil {
		return nil, nil, fmt.Errorf("模拟交易不可用")
	}
	var o *simtrading.Order
	var fill *simtrading.Fill
	var err error
	err = f.withWriteLock(ctx, func() error {
		o, fill, err = f.sim.PlaceOrder(accountID, code, name, side, orderType, qty, limitPrice, reason)
		return err
	})
	return o, fill, err
}

func (f *Facade) SimCancelOrder(ctx context.Context, id string) error {
	if f.sim == nil {
		return fmt.Errorf("模拟交易不可用")
	}
	return f.withWriteLock(ctx, func() error { return f.sim.CancelOrder(id) })
}

func (f *Facade) SimPositions(ctx context.Context, accountID string) ([]simtrading.Position, error) {
	if f.sim == nil {
		return nil, fmt.Errorf("模拟交易不可用")
	}
	return f.sim.Positions(accountID)
}

func (f *Facade) SimOrders(ctx context.Context, accountID string) ([]simtrading.Order, error) {
	if f.sim == nil {
		return nil, fmt.Errorf("模拟交易不可用")
	}
	return f.sim.Orders(accountID)
}

func (f *Facade) SimFills(ctx context.Context, accountID string) ([]simtrading.Fill, error) {
	if f.sim == nil {
		return nil, fmt.Errorf("模拟交易不可用")
	}
	return f.sim.Fills(accountID)
}

func (f *Facade) SimEquityCurve(ctx context.Context, accountID string) ([]simtrading.EquityPoint, error) {
	if f.sim == nil {
		return nil, fmt.Errorf("模拟交易不可用")
	}
	return f.sim.EquityCurve(accountID)
}

func (f *Facade) SimPerformance(ctx context.Context, accountID string) (*simtrading.Performance, error) {
	if f.sim == nil {
		return nil, fmt.Errorf("模拟交易不可用")
	}
	return f.sim.Performance(accountID)
}

func (f *Facade) SimRefreshPending(ctx context.Context, accountID string) (int, int, error) {
	if f.sim == nil {
		return 0, 0, fmt.Errorf("模拟交易不可用")
	}
	var a, b int
	var err error
	err = f.withWriteLock(ctx, func() error {
		a, b, err = f.sim.RefreshPending(accountID)
		return err
	})
	return a, b, err
}
