// Package f10beautify keeps the AI beautification of an F10 column.
//
// A beautification is worth keeping: it cost a call to the model, and the
// reader wants to see it again after the app is closed. The record holds the
// plan, the model which made it, when it was made, and the fingerprint of the
// column it was made from — so that a column which has changed since can be
// told apart from one which has not.
package f10beautify

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/pkg/storage"
)

// Record is one beautification which was kept.
type Record struct {
	// Code is the stock the column belongs to.
	Code string
	// Block is the column of the F10.
	Block string
	// SourceHash is the fingerprint of the column the plan was made from. A
	// column which has changed since gives a different fingerprint, and the
	// plan is then out of date.
	SourceHash string
	// Plan is the beautified plan, as JSON.
	Plan string
	// Model is the model which made the plan.
	Model string
	// CreatedAt is when the plan was kept.
	CreatedAt time.Time
}

// Store keeps the beautifications of the F10 columns.
type Store struct {
	s *storage.Storage
}

// New creates the store.
func New(s *storage.Storage) (*Store, error) {
	if s == nil {
		return nil, fmt.Errorf("storage is not initialized")
	}
	return &Store{s: s}, nil
}

// Save keeps a beautification, replacing the one of the same column.
func (s *Store) Save(rec Record) error {
	code := strings.TrimSpace(rec.Code)
	block := strings.TrimSpace(rec.Block)
	if code == "" || block == "" {
		return fmt.Errorf("code and block are required")
	}
	if rec.CreatedAt.IsZero() {
		rec.CreatedAt = time.Now()
	}
	switch s.s.Dialect() {
	case storage.Postgres:
		_, err := s.s.DB().Exec(`
			INSERT INTO f10_beautify (code, block, source_hash, plan, model, created_at) VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT(code, block) DO UPDATE SET
				source_hash = $3,
				plan = $4,
				model = $5,
				created_at = $6
		`, code, block, rec.SourceHash, rec.Plan, rec.Model, rec.CreatedAt.Unix())
		return err
	case storage.MySQL:
		_, err := s.s.DB().Exec(`
			INSERT INTO f10_beautify (code, block, source_hash, plan, model, created_at) VALUES (?, ?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE
				source_hash = VALUES(source_hash),
				plan = VALUES(plan),
				model = VALUES(model),
				created_at = VALUES(created_at)
		`, code, block, rec.SourceHash, rec.Plan, rec.Model, rec.CreatedAt.Unix())
		return err
	default: // SQLite
		_, err := s.s.DB().Exec(`
			INSERT INTO f10_beautify (code, block, source_hash, plan, model, created_at) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(code, block) DO UPDATE SET
				source_hash = excluded.source_hash,
				plan = excluded.plan,
				model = excluded.model,
				created_at = excluded.created_at
		`, code, block, rec.SourceHash, rec.Plan, rec.Model, rec.CreatedAt.Unix())
		return err
	}
}

// Get reads the beautification of one column. The second result tells
// whether there was one at all.
func (s *Store) Get(code, block string) (Record, bool, error) {
	code = strings.TrimSpace(code)
	block = strings.TrimSpace(block)
	if code == "" || block == "" {
		return Record{}, false, nil
	}
	query := fmt.Sprintf(
		`SELECT code, block, source_hash, plan, model, created_at FROM f10_beautify WHERE code = %s AND block = %s`,
		s.ph(1), s.ph(2))
	var rec Record
	var createdAt int64
	err := s.s.DB().QueryRow(query, code, block).Scan(
		&rec.Code, &rec.Block, &rec.SourceHash, &rec.Plan, &rec.Model, &createdAt)
	if err == sql.ErrNoRows {
		return Record{}, false, nil
	}
	if err != nil {
		return Record{}, false, err
	}
	rec.CreatedAt = time.Unix(createdAt, 0)
	return rec, true, nil
}

// Delete drops the beautification of one column.
func (s *Store) Delete(code, block string) error {
	code = strings.TrimSpace(code)
	block = strings.TrimSpace(block)
	if code == "" || block == "" {
		return nil
	}
	query := fmt.Sprintf(`DELETE FROM f10_beautify WHERE code = %s AND block = %s`, s.ph(1), s.ph(2))
	_, err := s.s.DB().Exec(query, code, block)
	return err
}

// ph is the placeholder of the dialect: ? or $N.
func (s *Store) ph(n int) string {
	if s.s.Dialect() == storage.Postgres {
		return fmt.Sprintf("$%d", n)
	}
	return "?"
}
