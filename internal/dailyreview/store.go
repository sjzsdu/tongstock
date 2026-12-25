package dailyreview

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/sjzsdu/tongstock/pkg/storage"
)

// Store keeps the daily review records in SQLite.
type Store struct {
	store *storage.Storage
}

// NewStore creates the store over the shared database.
func NewStore(s *storage.Storage) (*Store, error) {
	if s == nil || s.DB() == nil {
		return nil, fmt.Errorf("daily review store requires storage")
	}
	return &Store{store: s}, nil
}

// List returns the records, newest trading day first, with their stock count.
func (s *Store) List(ctx context.Context) ([]Record, error) {
	rows, err := s.store.DB().QueryContext(ctx, `
		SELECT r.trade_date, COUNT(s.code), r.updated_at
		FROM daily_review r
		LEFT JOIN daily_review_stock s ON s.trade_date = r.trade_date
		GROUP BY r.trade_date, r.updated_at
		ORDER BY r.trade_date DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Record{}
	for rows.Next() {
		var r Record
		if err := rows.Scan(&r.Date, &r.StockCount, &r.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Get returns the stocks of one record, in the order they were added.
func (s *Store) Get(ctx context.Context, date string) ([]Stock, error) {
	rows, err := s.store.DB().QueryContext(ctx, `
		SELECT trade_date, code, name, added_price, source, note, added_at
		FROM daily_review_stock WHERE trade_date = ?
		ORDER BY added_at ASC, code ASC`, date)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Stock{}
	for rows.Next() {
		var st Stock
		var addedAt int64
		if err := rows.Scan(&st.Date, &st.Code, &st.Name, &st.AddedPrice, &st.Source, &st.Note, &addedAt); err != nil {
			return nil, err
		}
		if addedAt > 0 {
			st.AddedAt = time.Unix(addedAt, 0)
		}
		out = append(out, st)
	}
	return out, rows.Err()
}

// AddStock adds one stock to a record. A stock already in the record is
// kept as it is: added=true says the row was new.
func (s *Store) AddStock(ctx context.Context, date string, stock Stock) (Stock, bool, error) {
	if date == "" || stock.Code == "" {
		return Stock{}, false, fmt.Errorf("record date and stock code are required")
	}
	existing, err := s.Get(ctx, date)
	if err != nil {
		return Stock{}, false, err
	}
	for _, st := range existing {
		if st.Code == stock.Code {
			return st, false, nil
		}
	}
	now := time.Now()
	tx, err := s.store.DB().BeginTx(ctx, nil)
	if err != nil {
		return Stock{}, false, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `
		INSERT OR IGNORE INTO daily_review(trade_date, created_at, updated_at) VALUES (?, ?, ?)`,
		date, now.Unix(), now.Unix()); err != nil {
		return Stock{}, false, err
	}
	stock.Date = date
	if stock.Source == "" {
		stock.Source = SourceManual
	}
	stock.AddedAt = now
	if _, err := tx.ExecContext(ctx, `
		INSERT INTO daily_review_stock(trade_date, code, name, added_price, source, note, added_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		date, stock.Code, stock.Name, stock.AddedPrice, stock.Source, stock.Note, now.Unix()); err != nil {
		return Stock{}, false, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE daily_review SET updated_at = ? WHERE trade_date = ?`, now.Unix(), date); err != nil {
		return Stock{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return Stock{}, false, err
	}
	return stock, true, nil
}

// RemoveStock removes one stock from a record.
func (s *Store) RemoveStock(ctx context.Context, date, code string) error {
	res, err := s.store.DB().ExecContext(ctx, `DELETE FROM daily_review_stock WHERE trade_date = ? AND code = ?`, date, code)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	_, err = s.store.DB().ExecContext(ctx, `UPDATE daily_review SET updated_at = ? WHERE trade_date = ?`, time.Now().Unix(), date)
	return err
}

// Horizons returns the configured forward days.
func (s *Store) Horizons(ctx context.Context) ([]int, error) {
	var spec string
	err := s.store.DB().QueryRowContext(ctx, `SELECT horizons FROM daily_review_config WHERE id = 1`).Scan(&spec)
	if errors.Is(err, sql.ErrNoRows) {
		return ParseHorizons(DefaultHorizons)
	}
	if err != nil {
		return nil, err
	}
	hs, err := ParseHorizons(spec)
	if err != nil {
		return ParseHorizons(DefaultHorizons)
	}
	return hs, nil
}

// SetHorizons stores the configured forward days.
func (s *Store) SetHorizons(ctx context.Context, horizons []int) error {
	spec := FormatHorizons(horizons)
	_, err := s.store.DB().ExecContext(ctx, `
		INSERT INTO daily_review_config(id, horizons, updated_at) VALUES (1, ?, ?)
		ON CONFLICT(id) DO UPDATE SET horizons = excluded.horizons, updated_at = excluded.updated_at`,
		spec, time.Now().Unix())
	return err
}
