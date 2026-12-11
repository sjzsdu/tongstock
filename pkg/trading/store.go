package trading

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/pkg/storage"
)

type TradeAction string

const (
	TradeBuy  TradeAction = "buy"
	TradeSell TradeAction = "sell"
)

const tradeColumns = `id, code, name, action, price, quantity, signal, ktype, reason, created_at`

type Trade struct {
	ID     int64       `json:"id"`
	Code   string      `json:"code"`
	Name   string      `json:"name"`
	Action TradeAction `json:"action"`
	Price  float64     `json:"price"`
	// Quantity 为该笔成交股数；历史记录为 0，表示未知。
	Quantity int `json:"quantity"`
	// QuantityKnown 标记持仓股数是否已知；仅由 GetAllPositions 填充。
	QuantityKnown bool `json:"quantity_known"`
	// AverageCost 为持仓汇总后的买入加权成本，仅由 GetAllPositions 填充，不落库。
	AverageCost float64   `json:"average_cost"`
	Signal      string    `json:"signal"`
	Ktype       string    `json:"ktype"`
	Reason      string    `json:"reason"`
	CreatedAt   time.Time `json:"created_at"`
}

type Store struct {
	s *storage.Storage
}

func New(s *storage.Storage) (*Store, error) {
	return &Store{s: s}, nil
}

func (s *Store) ph(n int) string {
	if s.s.Dialect() == storage.Postgres {
		return fmt.Sprintf("$%d", n)
	}
	return "?"
}

func (s *Store) Create(trade Trade) (int64, error) {
	now := time.Now().Unix()
	switch s.s.Dialect() {
	case storage.Postgres:
		var id int64
		err := s.s.DB().QueryRow(`
			INSERT INTO trades (code, name, action, price, quantity, signal, ktype, reason, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
			RETURNING id
		`, trade.Code, trade.Name, trade.Action, trade.Price, trade.Quantity,
			trade.Signal, trade.Ktype, trade.Reason, now).Scan(&id)
		return id, err
	default:
		result, err := s.s.DB().Exec(`
			INSERT INTO trades (code, name, action, price, quantity, signal, ktype, reason, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		`, trade.Code, trade.Name, trade.Action, trade.Price, trade.Quantity,
			trade.Signal, trade.Ktype, trade.Reason, now)
		if err != nil {
			return 0, err
		}
		return result.LastInsertId()
	}
}

func scanTrade(rows *sql.Rows) (Trade, error) {
	var t Trade
	var createdAt int64
	if err := rows.Scan(&t.ID, &t.Code, &t.Name, &t.Action, &t.Price, &t.Quantity,
		&t.Signal, &t.Ktype, &t.Reason, &createdAt); err != nil {
		return Trade{}, err
	}
	t.CreatedAt = time.Unix(createdAt, 0)
	return t, nil
}

func (s *Store) GetAll() ([]Trade, error) {
	rows, err := s.s.DB().Query(`SELECT ` + tradeColumns + ` FROM trades ORDER BY created_at DESC, id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var trades []Trade
	for rows.Next() {
		t, err := scanTrade(rows)
		if err != nil {
			return nil, err
		}
		trades = append(trades, t)
	}
	return trades, rows.Err()
}

func (s *Store) GetByCode(code string) ([]Trade, error) {
	rows, err := s.s.DB().Query(`SELECT `+tradeColumns+` FROM trades WHERE code = ? ORDER BY created_at DESC, id DESC`, code)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var trades []Trade
	for rows.Next() {
		t, err := scanTrade(rows)
		if err != nil {
			return nil, err
		}
		trades = append(trades, t)
	}
	return trades, rows.Err()
}

func (s *Store) Delete(id int64) error {
	_, err := s.s.DB().Exec(`DELETE FROM trades WHERE id = ?`, id)
	return err
}

func (s *Store) GetLatestByCodes(codes []string) (map[string]Trade, error) {
	if len(codes) == 0 {
		return map[string]Trade{}, nil
	}

	placeholders := make([]string, len(codes))
	args := make([]interface{}, len(codes))
	for i, code := range codes {
		placeholders[i] = s.ph(i + 1)
		args[i] = code
	}

	query := fmt.Sprintf(`SELECT `+tradeColumns+` FROM trades WHERE code IN (%s) ORDER BY created_at DESC, id DESC`,
		strings.Join(placeholders, ","))

	rows, err := s.s.DB().Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	latest := make(map[string]Trade)
	for rows.Next() {
		t, err := scanTrade(rows)
		if err != nil {
			return nil, err
		}
		if _, exists := latest[t.Code]; !exists {
			latest[t.Code] = t
		}
	}
	return latest, rows.Err()
}

func (s *Store) GetCurrentPosition(code string) (*Trade, error) {
	trades, err := s.GetByCode(code)
	if err != nil {
		return nil, err
	}

	position := &Trade{}
	for _, t := range trades {
		if t.Action == TradeBuy {
			*position = t
			break
		} else if t.Action == TradeSell {
			position = &Trade{}
		}
	}

	if position.ID == 0 {
		return nil, nil
	}
	return position, nil
}

// positionAggregate 按代码汇总用户自己的成交记录。
// hasUnknown 标记该代码的买入中含数量未知的历史记录：一旦存在，整个持仓按未知处理，
// 不能把已知部分拼成看似精确的数量与成本。
type positionAggregate struct {
	trade      Trade
	quantity   int
	cost       float64
	hasUnknown bool
}

// GetAllPositions 按代码汇总未平仓持仓：净股数 + 买入加权成本。
// 数量来自 trades 表本身，不引用任何模拟账本；历史数量为 0 的记录保留但标记为未知。
func (s *Store) GetAllPositions() ([]Trade, error) {
	trades, err := s.GetAll()
	if err != nil {
		return nil, err
	}

	// GetAll 按 created_at DESC 返回；按时间正序回放才能正确抵扣买入。
	aggregates := make(map[string]*positionAggregate)
	for i := len(trades) - 1; i >= 0; i-- {
		t := trades[i]
		agg, exists := aggregates[t.Code]
		switch t.Action {
		case TradeBuy:
			if !exists {
				agg = &positionAggregate{trade: t}
				aggregates[t.Code] = agg
			}
			agg.trade = t // 展示用元信息取最近一笔买入
			if t.Quantity <= 0 {
				// 历史记录没有股数：整只持仓按未知处理，已知部分也不能拼出精确值。
				agg.hasUnknown = true
				agg.quantity = 0
				agg.cost = 0
				continue
			}
			if agg.hasUnknown {
				continue
			}
			agg.quantity += t.Quantity
			agg.cost += t.Price * float64(t.Quantity)
		case TradeSell:
			if !exists {
				continue
			}
			if agg.hasUnknown {
				// 数量未知时无法判断卖出是否清仓，保留该持仓并继续标注未知。
				continue
			}
			// 历史卖出无股数时沿用旧口径：视为清仓。
			if t.Quantity <= 0 || t.Quantity >= agg.quantity {
				delete(aggregates, t.Code)
				continue
			}
			if agg.quantity > 0 {
				agg.cost *= float64(agg.quantity-t.Quantity) / float64(agg.quantity)
			}
			agg.quantity -= t.Quantity
		}
	}

	result := make([]Trade, 0, len(aggregates))
	for _, agg := range aggregates {
		trade := agg.trade
		trade.QuantityKnown = !agg.hasUnknown
		trade.Quantity = 0
		trade.AverageCost = 0
		if trade.QuantityKnown && agg.quantity > 0 {
			trade.Quantity = agg.quantity
			trade.AverageCost = agg.cost / float64(agg.quantity)
		}
		result = append(result, trade)
	}
	return result, nil
}
