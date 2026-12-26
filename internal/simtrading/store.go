package simtrading

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/sjzsdu/tongstock/internal/trading"
	"github.com/sjzsdu/tongstock/pkg/storage"
)

// Store persists simulated trading data in SQLite.
type Store struct {
	s *storage.Storage
}

// NewStore wraps a storage connection.
func NewStore(s *storage.Storage) (*Store, error) {
	if s == nil || s.DB() == nil {
		return nil, fmt.Errorf("storage is required")
	}
	return &Store{s: s}, nil
}

func (st *Store) db() *sql.DB { return st.s.DB() }

// --- accounts ---

func (st *Store) CreateAccount(a *Account) error {
	if a.ID == "" {
		a.ID = fmt.Sprintf("sa-%d", time.Now().UnixNano())
	}
	if a.CreatedAt.IsZero() {
		a.CreatedAt = time.Now()
	}
	a.UpdatedAt = time.Now()
	if a.Status == "" {
		a.Status = "active"
	}
	cj, _ := json.Marshal(a.Constraints)
	costj, _ := json.Marshal(a.CostModel)
	_, err := st.db().Exec(`INSERT INTO sim_account
		(id,name,initial_cash,cash,status,constraints_json,cost_model_json,created_at,updated_at)
		VALUES (?,?,?,?,?,?,?,?,?)`,
		a.ID, a.Name, a.InitialCash, a.Cash, a.Status, string(cj), string(costj),
		a.CreatedAt.Unix(), a.UpdatedAt.Unix())
	return err
}

func (st *Store) GetAccount(id string) (*Account, error) {
	row := st.db().QueryRow(`SELECT id,name,initial_cash,cash,status,constraints_json,cost_model_json,created_at,updated_at
		FROM sim_account WHERE id=?`, id)
	return scanAccount(row)
}

func (st *Store) ListAccounts() ([]Account, error) {
	rows, err := st.db().Query(`SELECT id,name,initial_cash,cash,status,constraints_json,cost_model_json,created_at,updated_at
		FROM sim_account ORDER BY created_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Account{}
	for rows.Next() {
		a, err := scanAccountRows(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *a)
	}
	return out, rows.Err()
}

func (st *Store) UpdateAccount(a *Account) error {
	a.UpdatedAt = time.Now()
	cj, _ := json.Marshal(a.Constraints)
	costj, _ := json.Marshal(a.CostModel)
	_, err := st.db().Exec(`UPDATE sim_account SET name=?,initial_cash=?,cash=?,status=?,constraints_json=?,cost_model_json=?,updated_at=? WHERE id=?`,
		a.Name, a.InitialCash, a.Cash, a.Status, string(cj), string(costj), a.UpdatedAt.Unix(), a.ID)
	return err
}

func (st *Store) ResetAccount(id string) error {
	tx, err := st.db().Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, q := range []string{
		`DELETE FROM sim_position WHERE account_id=?`,
		`DELETE FROM sim_order WHERE account_id=?`,
		`DELETE FROM sim_fill WHERE account_id=?`,
		`DELETE FROM sim_equity_point WHERE account_id=?`,
	} {
		if _, err := tx.Exec(q, id); err != nil {
			return err
		}
	}
	// reset cash to initial
	if _, err := tx.Exec(`UPDATE sim_account SET cash=initial_cash,updated_at=? WHERE id=?`, time.Now().Unix(), id); err != nil {
		return err
	}
	return tx.Commit()
}

func (st *Store) DeleteAccount(id string) error {
	_, err := st.db().Exec(`DELETE FROM sim_account WHERE id=?`, id)
	return err
}

// --- positions ---

func (st *Store) ListPositions(accountID string) ([]Position, error) {
	rows, err := st.db().Query(`SELECT account_id,code,name,quantity,avg_cost,accrued_fees,buy_date,last_price,updated_at
		FROM sim_position WHERE account_id=?`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Position{}
	for rows.Next() {
		var p Position
		var buyDate, updatedAt int64
		if err := rows.Scan(&p.AccountID, &p.Code, &p.Name, &p.Quantity, &p.AverageCost, &p.AccruedFees, &buyDate, &p.LastPrice, &updatedAt); err != nil {
			return nil, err
		}
		p.BuyDate = time.Unix(buyDate, 0)
		p.UpdatedAt = time.Unix(updatedAt, 0)
		out = append(out, p)
	}
	return out, rows.Err()
}

func (st *Store) GetPosition(accountID, code string) (*Position, error) {
	row := st.db().QueryRow(`SELECT account_id,code,name,quantity,avg_cost,accrued_fees,buy_date,last_price,updated_at
		FROM sim_position WHERE account_id=? AND code=?`, accountID, code)
	var p Position
	var buyDate, updatedAt int64
	if err := row.Scan(&p.AccountID, &p.Code, &p.Name, &p.Quantity, &p.AverageCost, &p.AccruedFees, &buyDate, &p.LastPrice, &updatedAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	p.BuyDate = time.Unix(buyDate, 0)
	p.UpdatedAt = time.Unix(updatedAt, 0)
	return &p, nil
}

func (st *Store) UpsertPosition(p *Position) error {
	if p.UpdatedAt.IsZero() {
		p.UpdatedAt = time.Now()
	}
	_, err := st.db().Exec(`INSERT INTO sim_position
		(account_id,code,name,quantity,avg_cost,accrued_fees,buy_date,last_price,updated_at)
		VALUES (?,?,?,?,?,?,?,?,?)
		ON CONFLICT(account_id,code) DO UPDATE SET
		name=excluded.name,quantity=excluded.quantity,avg_cost=excluded.avg_cost,
		accrued_fees=excluded.accrued_fees,buy_date=excluded.buy_date,
		last_price=excluded.last_price,updated_at=excluded.updated_at`,
		p.AccountID, p.Code, p.Name, p.Quantity, p.AverageCost, p.AccruedFees, p.BuyDate.Unix(), p.LastPrice, p.UpdatedAt.Unix())
	return err
}

func (st *Store) DeletePosition(accountID, code string) error {
	_, err := st.db().Exec(`DELETE FROM sim_position WHERE account_id=? AND code=?`, accountID, code)
	return err
}

func (st *Store) DeletePositionsByAccount(accountID string) error {
	_, err := st.db().Exec(`DELETE FROM sim_position WHERE account_id=?`, accountID)
	return err
}

// --- orders ---

func (st *Store) CreateOrder(o *Order) error {
	if o.ID == "" {
		o.ID = fmt.Sprintf("so-%d", time.Now().UnixNano())
	}
	if o.CreatedAt.IsZero() {
		o.CreatedAt = time.Now()
	}
	_, err := st.db().Exec(`INSERT INTO sim_order
		(id,account_id,code,side,type,quantity,limit_price,status,reject_reason,created_at)
		VALUES (?,?,?,?,?,?,?,?,?,?)`,
		o.ID, o.AccountID, o.Code, string(o.Side), string(o.Type), o.Quantity, o.LimitPrice, o.Status, o.RejectReason, o.CreatedAt.Unix())
	return err
}

func (st *Store) UpdateOrder(o *Order) error {
	_, err := st.db().Exec(`UPDATE sim_order SET status=?,reject_reason=? WHERE id=?`, o.Status, o.RejectReason, o.ID)
	return err
}

func (st *Store) ListOrders(accountID string) ([]Order, error) {
	rows, err := st.db().Query(`SELECT id,account_id,code,side,type,quantity,limit_price,status,reject_reason,created_at
		FROM sim_order WHERE account_id=? ORDER BY created_at DESC`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Order{}
	for rows.Next() {
		var o Order
		var side, typ, created string
		var createdAt int64
		// scan into temporaries for enums
		var sideStr, typeStr string
		if err := rows.Scan(&o.ID, &o.AccountID, &o.Code, &sideStr, &typeStr, &o.Quantity, &o.LimitPrice, &o.Status, &o.RejectReason, &createdAt); err != nil {
			return nil, err
		}
		o.Side = OrderSide(sideStr)
		o.Type = OrderType(typeStr)
		o.CreatedAt = time.Unix(createdAt, 0)
		_ = side
		_ = typ
		_ = created
		out = append(out, o)
	}
	return out, rows.Err()
}

func (st *Store) GetOrder(id string) (*Order, error) {
	row := st.db().QueryRow(`SELECT id,account_id,code,side,type,quantity,limit_price,status,reject_reason,created_at
		FROM sim_order WHERE id=?`, id)
	var o Order
	var sideStr, typeStr string
	var createdAt int64
	if err := row.Scan(&o.ID, &o.AccountID, &o.Code, &sideStr, &typeStr, &o.Quantity, &o.LimitPrice, &o.Status, &o.RejectReason, &createdAt); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	o.Side = OrderSide(sideStr)
	o.Type = OrderType(typeStr)
	o.CreatedAt = time.Unix(createdAt, 0)
	return &o, nil
}

// --- fills ---

func (st *Store) CreateFill(f *Fill) error {
	if f.ID == "" {
		f.ID = fmt.Sprintf("sf-%d", time.Now().UnixNano())
	}
	if f.ExecutedAt.IsZero() {
		f.ExecutedAt = time.Now()
	}
	_, err := st.db().Exec(`INSERT INTO sim_fill
		(id,order_id,account_id,code,side,quantity,price,fee,executed_at)
		VALUES (?,?,?,?,?,?,?,?,?)`,
		f.ID, f.OrderID, f.AccountID, f.Code, string(f.Side), f.Quantity, f.Price, f.Fee, f.ExecutedAt.Unix())
	return err
}

func (st *Store) ListFills(accountID string) ([]Fill, error) {
	rows, err := st.db().Query(`SELECT id,order_id,account_id,code,side,quantity,price,fee,executed_at
		FROM sim_fill WHERE account_id=? ORDER BY executed_at DESC`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Fill{}
	for rows.Next() {
		var f Fill
		var sideStr string
		var executedAt int64
		if err := rows.Scan(&f.ID, &f.OrderID, &f.AccountID, &f.Code, &sideStr, &f.Quantity, &f.Price, &f.Fee, &executedAt); err != nil {
			return nil, err
		}
		f.Side = OrderSide(sideStr)
		f.ExecutedAt = time.Unix(executedAt, 0)
		out = append(out, f)
	}
	return out, rows.Err()
}

// --- equity ---

func (st *Store) AppendEquityPoint(p *EquityPoint) error {
	if p.Date.IsZero() {
		p.Date = time.Now()
	}
	_, err := st.db().Exec(`INSERT INTO sim_equity_point (account_id,date,cash,value,total)
		VALUES (?,?,?,?,?)
		ON CONFLICT(account_id,date) DO UPDATE SET cash=excluded.cash,value=excluded.value,total=excluded.total`,
		p.AccountID, p.Date.Unix(), p.Cash, p.Value, p.Total)
	return err
}

func (st *Store) ListEquityCurve(accountID string) ([]EquityPoint, error) {
	rows, err := st.db().Query(`SELECT account_id,date,cash,value,total
		FROM sim_equity_point WHERE account_id=? ORDER BY date ASC`, accountID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []EquityPoint{}
	for rows.Next() {
		var p EquityPoint
		var date int64
		if err := rows.Scan(&p.AccountID, &date, &p.Cash, &p.Value, &p.Total); err != nil {
			return nil, err
		}
		p.Date = time.Unix(date, 0)
		out = append(out, p)
	}
	return out, rows.Err()
}

// --- helpers ---

func scanAccount(row *sql.Row) (*Account, error) {
	var a Account
	var cj, costj string
	var created, updated int64
	if err := row.Scan(&a.ID, &a.Name, &a.InitialCash, &a.Cash, &a.Status, &cj, &costj, &created, &updated); err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("account not found")
		}
		return nil, err
	}
	_ = json.Unmarshal([]byte(cj), &a.Constraints)
	_ = json.Unmarshal([]byte(costj), &a.CostModel)
	a.CreatedAt = time.Unix(created, 0)
	a.UpdatedAt = time.Unix(updated, 0)
	return &a, nil
}

func scanAccountRows(rows *sql.Rows) (*Account, error) {
	var a Account
	var cj, costj string
	var created, updated int64
	if err := rows.Scan(&a.ID, &a.Name, &a.InitialCash, &a.Cash, &a.Status, &cj, &costj, &created, &updated); err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(cj), &a.Constraints)
	_ = json.Unmarshal([]byte(costj), &a.CostModel)
	a.CreatedAt = time.Unix(created, 0)
	a.UpdatedAt = time.Unix(updated, 0)
	return &a, nil
}

// keep trading import used
var _ = trading.DefaultCostModel
