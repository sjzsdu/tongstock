package simtrading

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/sjzsdu/tongstock/internal/trading"
	"github.com/sjzsdu/tongstock/pkg/stockinfo"
	"github.com/sjzsdu/tongstock/pkg/storage"
	"github.com/sjzsdu/tongstock/pkg/tdx/protocol"
	pkgtrading "github.com/sjzsdu/tongstock/pkg/trading"
)

// Service orchestrates simulated trading.
type Service struct {
	mu      sync.Mutex
	store   *Store
	storage *storage.Storage
	now     func() time.Time
}

// NewService creates a service.
func NewService(st *Store, s *storage.Storage) *Service {
	return &Service{store: st, storage: s, now: time.Now}
}

// CreateAccount creates a simulated account.
func (s *Service) CreateAccount(name string, initialCash float64) (*Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if name == "" {
		name = "模拟账户"
	}
	if initialCash <= 0 {
		initialCash = 1000000
	}
	a := &Account{
		Name:        name,
		InitialCash: initialCash,
		Cash:        initialCash,
		Status:      "active",
		Constraints: trading.DefaultTradingConstraints(),
		CostModel:   trading.DefaultCostModel(),
	}
	if err := s.store.CreateAccount(a); err != nil {
		return nil, err
	}
	pt := EquityPoint{AccountID: a.ID, Date: s.now(), Cash: a.Cash, Value: 0, Total: a.Cash}
	_ = s.appendEquityPoint(&pt)
	return a, nil
}

func (s *Service) ListAccounts() ([]Account, error) {
	return s.store.ListAccounts()
}

// DefaultAccount returns the single default simulated account. When no
// account exists yet, it creates one and imports the legacy trades ledger,
// so the old simulated trades carry over instead of being lost.
func (s *Service) DefaultAccount() (*Account, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.defaultAccountLocked()
}

func (s *Service) defaultAccountLocked() (*Account, error) {
	accs, err := s.store.ListAccounts()
	if err != nil {
		return nil, err
	}
	if len(accs) > 0 {
		// ListAccounts is newest first; the oldest account is the default.
		a := accs[len(accs)-1]
		return &a, nil
	}
	a := &Account{
		Name:        "默认账户",
		InitialCash: 1000000,
		Cash:        1000000,
		Status:      "active",
		Constraints: trading.DefaultTradingConstraints(),
		CostModel:   trading.DefaultCostModel(),
	}
	if err := s.store.CreateAccount(a); err != nil {
		return nil, err
	}
	s.importLegacyTradesLocked(a)
	return a, nil
}

// importLegacyTradesLocked replays the rows of the old trades table into the
// default account, oldest first, as simulated fills.
func (s *Service) importLegacyTradesLocked(acc *Account) {
	if s.storage == nil {
		return
	}
	legacy, err := pkgtrading.New(s.storage)
	if err != nil {
		return
	}
	trades, err := legacy.GetAll()
	if err != nil || len(trades) == 0 {
		return
	}
	imported := 0
	for i := len(trades) - 1; i >= 0; i-- {
		t := trades[i]
		if t.Quantity <= 0 || t.Price <= 0 {
			continue
		}
		side := trading.OrderBuy
		switch t.Action {
		case pkgtrading.TradeBuy:
			acc.Cash -= t.Price * float64(t.Quantity)
		case pkgtrading.TradeSell:
			side = trading.OrderSell
			pos, _ := s.store.GetPosition(acc.ID, t.Code)
			if pos == nil || pos.Quantity < t.Quantity {
				continue
			}
			acc.Cash += t.Price * float64(t.Quantity)
		default:
			continue
		}
		fill := &Fill{AccountID: acc.ID, Code: t.Code, Side: side, Quantity: t.Quantity, Price: t.Price, ExecutedAt: t.CreatedAt}
		if err := s.store.CreateFill(fill); err != nil {
			continue
		}
		s.applyFillToPositions(acc.ID, t.Code, t.Name, side, fill, trading.MarketSnapshot{Date: t.CreatedAt, Close: t.Price})
		imported++
	}
	if imported == 0 {
		return
	}
	_ = s.store.UpdateAccount(acc)
}

// GetAllPositions returns the open positions of the default account in the
// shape the position decision engine and the dashboard read.
func (s *Service) GetAllPositions() ([]pkgtrading.Trade, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	acc, err := s.defaultAccountLocked()
	if err != nil {
		return nil, err
	}
	positions, err := s.store.ListPositions(acc.ID)
	if err != nil {
		return nil, err
	}
	out := make([]pkgtrading.Trade, 0, len(positions))
	for _, p := range positions {
		if p.Quantity <= 0 {
			continue
		}
		id, _ := strconv.ParseInt(p.Code, 10, 64)
		name := p.Name
		if name == "" {
			name = s.nameOf(p.Code)
		}
		out = append(out, pkgtrading.Trade{
			ID: id, Code: p.Code, Name: name, Action: pkgtrading.TradeBuy,
			Price: p.AverageCost, Quantity: p.Quantity, QuantityKnown: true,
			AverageCost: p.AverageCost, CreatedAt: p.BuyDate,
		})
	}
	return out, nil
}

func (s *Service) GetAccount(id string) (*Account, error) {
	return s.store.GetAccount(id)
}

func (s *Service) ResetAccount(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	acc, err := s.store.GetAccount(id)
	if err != nil {
		return err
	}
	if acc == nil {
		return fmt.Errorf("account not found")
	}
	if err := s.store.ResetAccount(id); err != nil {
		return err
	}
	pt := EquityPoint{AccountID: id, Date: s.now(), Cash: acc.InitialCash, Value: 0, Total: acc.InitialCash}
	return s.appendEquityPoint(&pt)
}

// PlaceOrder places an order at the current market price and executes it
// immediately. There are no limit orders.
func (s *Service) PlaceOrder(accountID, code, name string, side trading.OrderSide, qty int, reason string) (*Order, *Fill, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.placeOrder(accountID, code, name, side, qty, reason)
}

// placeOrder is PlaceOrder with the service lock already held.
func (s *Service) placeOrder(accountID, code, name string, side trading.OrderSide, qty int, reason string) (*Order, *Fill, error) {
	acc, err := s.store.GetAccount(accountID)
	if err != nil {
		return nil, nil, err
	}
	if acc == nil {
		return nil, nil, fmt.Errorf("account not found")
	}
	code = strings.TrimSpace(code)
	if !isSixDigit(code) {
		return nil, nil, fmt.Errorf("代码必须为 6 位数字")
	}
	if qty <= 0 {
		return nil, nil, fmt.Errorf("数量必须大于 0")
	}
	if name == "" {
		name = s.nameOf(code)
	}

	snapshot, err := s.loadMarket(code)
	if err != nil {
		return nil, nil, err
	}
	engine := trading.NewExecutionEngine(acc.Constraints, acc.CostModel)
	engine.SetCash(acc.Cash)
	positions, _ := s.store.ListPositions(accountID)
	for _, p := range positions {
		engine.SetPosition(p.Code, p.Quantity, p.BuyDate)
	}

	order := trading.Order{
		ID:            fmt.Sprintf("so-%d", time.Now().UnixNano()),
		StockCode:     code,
		Side:          side,
		Type:          trading.OrderMarket,
		Quantity:      qty,
		SignalPrice:   snapshot.Close,
		SignalDate:    snapshot.Date,
		ExecutionDate: snapshot.Date,
		Reason:        reason,
	}
	result := engine.Execute(order, snapshot)

	o := &Order{
		ID:        order.ID,
		AccountID: accountID,
		Code:      code,
		Side:      side,
		Type:      trading.OrderMarket,
		Quantity:  qty,
		Status:    "pending",
		CreatedAt: s.now(),
	}
	var fill *Fill
	if result.Rejected {
		o.Status = "rejected"
		o.RejectReason = result.RejectMsg
		_ = s.store.CreateOrder(o)
		return o, nil, fmt.Errorf("%s", result.RejectMsg)
	}
	if result.Fill != nil {
		o.Status = string(result.Fill.Status)
		_ = s.store.CreateOrder(o)
		fill = &Fill{
			ID:         result.Fill.ID,
			OrderID:    order.ID,
			AccountID:  accountID,
			Code:       code,
			Side:       side,
			Quantity:   result.Fill.Quantity,
			Price:      result.Fill.Price,
			Fee:        result.Fill.Cost.Total,
			ExecutedAt: result.Fill.ExecutionDate,
		}
		_ = s.store.CreateFill(fill)

		// update positions + account cash
		acc.Cash = engine.Cash()
		s.applyFillToPositions(accountID, code, name, side, fill, snapshot)
		_ = s.store.UpdateAccount(acc)

		// equity point
		pt := s.buildEquityPoint(accountID, acc.Cash)
		_ = s.appendEquityPoint(&pt)
	} else {
		o.Status = "rejected"
		o.RejectReason = "未成交"
		_ = s.store.CreateOrder(o)
		return o, nil, fmt.Errorf("未成交")
	}
	return o, fill, nil
}

func (s *Service) applyFillToPositions(accountID, code, name string, side trading.OrderSide, fill *Fill, snapshot trading.MarketSnapshot) {
	pos, _ := s.store.GetPosition(accountID, code)
	if side == trading.OrderBuy {
		totalQty := fill.Quantity
		totalCost := fill.Price * float64(fill.Quantity)
		buyDate := snapshot.Date
		accrued := fill.Fee
		if pos != nil && pos.Quantity > 0 {
			totalQty = pos.Quantity + fill.Quantity
			totalCost = pos.AverageCost*float64(pos.Quantity) + fill.Price*float64(fill.Quantity)
			accrued = pos.AccruedFees + fill.Fee
			if !pos.BuyDate.IsZero() {
				buyDate = pos.BuyDate
			}
		}
		newPos := &Position{
			AccountID:   accountID,
			Code:        code,
			Name:        name,
			Quantity:    totalQty,
			AverageCost: totalCost / float64(totalQty),
			AccruedFees: accrued,
			BuyDate:     buyDate,
			LastPrice:   snapshot.Close,
			UpdatedAt:   s.now(),
		}
		_ = s.store.UpsertPosition(newPos)
	} else {
		if pos == nil || pos.Quantity <= 0 {
			return
		}
		allocated := 0.0
		if pos.Quantity > 0 {
			allocated = pos.AccruedFees * float64(fill.Quantity) / float64(pos.Quantity)
		}
		remaining := pos.Quantity - fill.Quantity
		if remaining <= 0 {
			_ = s.store.DeletePosition(accountID, code)
		} else {
			pos.Quantity = remaining
			pos.AccruedFees -= allocated
			pos.LastPrice = snapshot.Close
			pos.UpdatedAt = s.now()
			_ = s.store.UpsertPosition(pos)
		}
	}
}

func (s *Service) CancelOrder(orderID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	o, err := s.store.GetOrder(orderID)
	if err != nil {
		return err
	}
	if o == nil {
		return fmt.Errorf("order not found")
	}
	if o.Status != "pending" {
		return fmt.Errorf("order not pending")
	}
	o.Status = "cancelled"
	return s.store.UpdateOrder(o)
}

func (s *Service) Positions(accountID string) ([]Position, error) {
	// refresh last price
	positions, err := s.store.ListPositions(accountID)
	if err != nil {
		return nil, err
	}
	for i := range positions {
		p := &positions[i]
		if snapshot, err := s.loadMarket(p.Code); err == nil && snapshot.Close > 0 {
			// The position is stamped with the time of the price it now
			// carries, so the record says when the figure was taken rather
			// than when the position was opened.
			if p.LastPrice != snapshot.Close {
				p.UpdatedAt = s.now()
			}
			p.LastPrice = snapshot.Close
			if snapshot.PreClose > 0 {
				p.ChangePct = (snapshot.Close - snapshot.PreClose) / snapshot.PreClose * 100
			}
			_ = s.store.UpsertPosition(p)
		}
	}
	return positions, nil
}

// PositionCodes is the codes of the securities an account holds: what a live
// quote refresh has to ask the market about. It reads the positions without
// touching the price of any of them, so a refresh never writes.
func (s *Service) PositionCodes(accountID string) ([]string, error) {
	positions, err := s.store.ListPositions(accountID)
	if err != nil {
		return nil, err
	}
	codes := make([]string, 0, len(positions))
	for _, p := range positions {
		if p.Quantity <= 0 || strings.TrimSpace(p.Code) == "" {
			continue
		}
		codes = append(codes, p.Code)
	}
	return codes, nil
}

func (s *Service) Orders(accountID string) ([]Order, error) {
	return s.store.ListOrders(accountID)
}

func (s *Service) Fills(accountID string) ([]Fill, error) {
	return s.store.ListFills(accountID)
}

func (s *Service) EquityCurve(accountID string) ([]EquityPoint, error) {
	return s.store.ListEquityCurve(accountID)
}

func (s *Service) Performance(accountID string) (*Performance, error) {
	acc, err := s.store.GetAccount(accountID)
	if err != nil {
		return nil, err
	}
	if acc == nil {
		return nil, fmt.Errorf("account not found")
	}
	positions, _ := s.store.ListPositions(accountID)
	fills, _ := s.store.ListFills(accountID)
	curve, _ := s.store.ListEquityCurve(accountID)

	positionValue := 0.0
	for _, p := range positions {
		price := p.LastPrice
		// The market's own price when there is one, so that the equity
		// the page shows is the equity of the price on the same screen
		// and not of the price of the last full sync.
		if live, ok := s.liveQuote(p.Code); ok {
			price = live.Price
		}
		if price <= 0 {
			price = p.AverageCost
		}
		positionValue += price * float64(p.Quantity)
	}
	totalEquity := acc.Cash + positionValue

	// Replay fills in chronological order to compute realized PnL and win rate.
	type pos struct {
		qty     int
		avgCost float64
		fees    float64
	}
	posMap := map[string]*pos{}
	realized := 0.0
	wins, losses := 0, 0
	// fills are newest-first; replay oldest-first
	chron := append([]Fill(nil), fills...)
	for i, j := 0, len(chron)-1; i < j; i, j = i+1, j-1 {
		chron[i], chron[j] = chron[j], chron[i]
	}
	for _, f := range chron {
		p := posMap[f.Code]
		if p == nil {
			p = &pos{}
			posMap[f.Code] = p
		}
		if f.Side == trading.OrderBuy {
			totalQty := p.qty + f.Quantity
			totalCost := p.avgCost*float64(p.qty) + f.Price*float64(f.Quantity)
			if totalQty > 0 {
				p.avgCost = totalCost / float64(totalQty)
			}
			p.qty = totalQty
			p.fees += f.Fee
			continue
		}
		// sell
		if p.qty <= 0 {
			continue
		}
		allocated := 0.0
		if p.qty > 0 {
			allocated = p.fees * float64(f.Quantity) / float64(p.qty)
		}
		tradePnL := (f.Price-p.avgCost)*float64(f.Quantity) - allocated - f.Fee
		realized += tradePnL
		if tradePnL > 0 {
			wins++
		} else {
			losses++
		}
		p.qty -= f.Quantity
		p.fees -= allocated
		if p.qty <= 0 {
			p.qty = 0
			p.avgCost = 0
			p.fees = 0
		}
	}

	maxDD := 0.0
	peak := 0.0
	for _, pt := range curve {
		if pt.Total > peak {
			peak = pt.Total
		}
		if peak > 0 {
			dd := (peak - pt.Total) / peak
			if dd > maxDD {
				maxDD = dd
			}
		}
	}
	winRate := 0.0
	if wins+losses > 0 {
		winRate = float64(wins) / float64(wins+losses)
	}
	totalReturn := 0.0
	if acc.InitialCash > 0 {
		totalReturn = (totalEquity - acc.InitialCash) / acc.InitialCash * 100
	}
	return &Performance{
		InitialCash:    acc.InitialCash,
		CurrentCash:    acc.Cash,
		PositionValue:  positionValue,
		TotalEquity:    totalEquity,
		TotalReturnPct: totalReturn,
		RealizedPnL:    realized,
		MaxDrawdownPct: maxDD * 100,
		WinRate:        winRate,
		FillCount:      len(fills),
	}, nil
}

// appendEquityPoint keeps points in strictly increasing time order even when
// several actions land within the same second.
func (s *Service) appendEquityPoint(pt *EquityPoint) error {
	if curve, err := s.store.ListEquityCurve(pt.AccountID); err == nil && len(curve) > 0 {
		last := curve[len(curve)-1]
		if !pt.Date.After(last.Date) {
			pt.Date = last.Date.Add(time.Second)
		}
	}
	return s.store.AppendEquityPoint(pt)
}

func (s *Service) buildEquityPoint(accountID string, cash float64) EquityPoint {
	positions, _ := s.store.ListPositions(accountID)
	value := 0.0
	for _, p := range positions {
		price := p.LastPrice
		if price <= 0 {
			price = p.AverageCost
		}
		value += price * float64(p.Quantity)
	}
	return EquityPoint{AccountID: accountID, Date: s.now(), Cash: cash, Value: value, Total: cash + value}
}

// liveQuote reads the last quote the market gave for a code from the local
// quote snapshot: the figures the app recorded when it asked the market, with
// the previous close they are measured against. A snapshot without a usable
// quote has no answer — a suspended security comes back with no price, and a
// missing quote is not a price of zero — so the caller falls back to the master.
func (s *Service) liveQuote(code string) (*protocol.QuoteItem, bool) {
	if s.storage == nil || strings.TrimSpace(code) == "" {
		return nil, false
	}
	var payload string
	row := s.storage.DB().QueryRow(`SELECT payload FROM quote_snapshot WHERE code=?`, code)
	if err := row.Scan(&payload); err != nil {
		return nil, false
	}
	var item protocol.QuoteItem
	if err := json.Unmarshal([]byte(payload), &item); err != nil {
		return nil, false
	}
	if item.Price <= 0 {
		return nil, false
	}
	return &item, true
}

// loadMarket reads the market's figures of one security.
//
// The live quote comes first: it is the price of now, written into the local
// snapshot when the app asked the market. The securities master below only
// knows the price of the last full sync, and the daily bar the last of both —
// so a reader that has not refreshed yet still has an answer, but the freshest
// one wins, and the price the simulated trade fills at is the price of the
// market rather than the price of yesterday's sync.
func (s *Service) loadMarket(code string) (trading.MarketSnapshot, error) {
	price := 0.0
	preClose := 0.0
	if live, ok := s.liveQuote(code); ok {
		price = live.Price
		preClose = live.LastClose
	}
	if price <= 0 && s.storage != nil {
		if infoStore, err := stockinfo.New(s.storage); err == nil {
			if info, err := infoStore.GetByCode(code); err == nil && info != nil {
				price = info.Price
				preClose = info.LastClose
			}
		}
	}
	if price <= 0 {
		// fallback to latest daily kline
		row := s.storage.DB().QueryRow(`SELECT close FROM kline_latest WHERE code=? AND ktype=9 ORDER BY date DESC LIMIT 1`, code)
		_ = row.Scan(&price)
	}
	if price <= 0 {
		return trading.MarketSnapshot{}, fmt.Errorf("缺少行情: %s", code)
	}
	if preClose <= 0 {
		preClose = price
	}
	board := boardOf(code)
	limitUp, limitDown := trading.CalculateLimits(preClose, board)
	return trading.MarketSnapshot{
		Date:           s.now(),
		StockCode:      code,
		Open:           price,
		High:           price,
		Low:            price,
		Close:          price,
		ExecutionPrice: price,
		PreClose:       preClose,
		Suspended:      false,
		LimitUp:        limitUp,
		LimitDown:      limitDown,
		Board:          board,
	}, nil
}

func (s *Service) nameOf(code string) string {
	if s.storage == nil {
		return code
	}
	infoStore, err := stockinfo.New(s.storage)
	if err != nil {
		return code
	}
	info, err := infoStore.GetByCode(code)
	if err != nil || info == nil || info.Name == "" {
		return code
	}
	return info.Name
}

func isSixDigit(code string) bool {
	if len(code) != 6 {
		return false
	}
	for _, c := range code {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func boardOf(code string) trading.Board {
	if strings.HasPrefix(code, "30") {
		return trading.BoardChiNext
	}
	if strings.HasPrefix(code, "688") {
		return trading.BoardSTAR
	}
	if strings.HasPrefix(code, "8") || strings.HasPrefix(code, "4") {
		return trading.BoardBJ
	}
	return trading.BoardMain
}
