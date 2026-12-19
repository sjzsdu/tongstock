package methodresearchrepo

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/sjzsdu/tongstock/internal/methodresearch"
	"github.com/sjzsdu/tongstock/pkg/storage"
)

// Summary is one row of the research history. It carries only the columns the
// history list shows, so a list read never loads the full result JSON.
type Summary struct {
	ID         string                `json:"id"`
	FamilyID   string                `json:"family_id"`
	Status     methodresearch.Status `json:"status"`
	MethodName string                `json:"method_name"`
	CreatedAt  time.Time             `json:"created_at"`
}

type SQLiteRepository struct{ db *sql.DB }

func New(store *storage.Storage) (*SQLiteRepository, error) {
	if store == nil || store.DB() == nil {
		return nil, fmt.Errorf("method research storage is required")
	}
	return &SQLiteRepository{db: store.DB()}, nil
}

func (r *SQLiteRepository) Save(ctx context.Context, result *methodresearch.ResearchResult) error {
	if result == nil || result.ResearchID == "" || result.FamilyID == "" || result.ResultHash == "" {
		return fmt.Errorf("complete method research result is required")
	}
	b, err := json.Marshal(result)
	if err != nil {
		return err
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO method_research_artifact(research_id,family_id,result_hash,status,method_name,result_json,created_at_ns) VALUES(?,?,?,?,?,?,?)`, result.ResearchID, result.FamilyID, result.ResultHash, result.Status, result.MethodName, string(b), result.CreatedAt.UnixNano())
	if err != nil {
		return fmt.Errorf("save method research artifact: %w", err)
	}
	for _, s := range result.Sources {
		sb, _ := json.Marshal(s)
		if _, err = tx.ExecContext(ctx, `INSERT INTO method_source_evidence(research_id,source_id,source_url,content_hash,tier,source_json,retrieved_at_ns) VALUES(?,?,?,?,?,?,?)`, result.ResearchID, s.ID, s.URL, s.ContentHash, s.Tier, string(sb), s.RetrievedAt.UnixNano()); err != nil {
			return fmt.Errorf("save source evidence %s: %w", s.ID, err)
		}
	}
	for _, job := range result.ValidationJobs {
		if job.JobID == "" || job.FamilyID != result.FamilyID || job.MethodHash == "" || job.Status != "queued" {
			return fmt.Errorf("invalid validation handoff for variant %s", job.VariantID)
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO method_validation_queue(job_id,research_id,family_id,variant_id,method_hash,scope,stock_code,status,created_at_ns) VALUES(?,?,?,?,?,?,?,?,?)`, job.JobID, result.ResearchID, job.FamilyID, job.VariantID, job.MethodHash, job.Scope, job.StockCode, job.Status, result.CreatedAt.UnixNano()); err != nil {
			return fmt.Errorf("enqueue method validation %s: %w", job.JobID, err)
		}
	}
	return tx.Commit()
}

func (r *SQLiteRepository) Get(ctx context.Context, id string) (*methodresearch.ResearchResult, error) {
	var raw string
	if err := r.db.QueryRowContext(ctx, `SELECT result_json FROM method_research_artifact WHERE research_id=?`, id).Scan(&raw); err != nil {
		return nil, err
	}
	var result methodresearch.ResearchResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return nil, err
	}
	if got := result.ComputeHash(); got != result.ResultHash {
		return nil, fmt.Errorf("method research integrity mismatch: stored=%s computed=%s", result.ResultHash, got)
	}
	return &result, nil
}

// List returns the newest research results first, at most limit of them. A
// limit of zero or less returns every saved result. It reads the columns the
// history list shows only; the full result stays in Get.
func (r *SQLiteRepository) List(ctx context.Context, limit int) ([]Summary, error) {
	query := `SELECT research_id,family_id,status,method_name,created_at_ns
		FROM method_research_artifact
		ORDER BY created_at_ns DESC, research_id DESC`
	var args []any
	if limit > 0 {
		query += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list method research artifacts: %w", err)
	}
	defer rows.Close()
	var out []Summary
	for rows.Next() {
		var (
			summary Summary
			created int64
		)
		if err := rows.Scan(&summary.ID, &summary.FamilyID, &summary.Status, &summary.MethodName, &created); err != nil {
			return nil, fmt.Errorf("read method research artifact: %w", err)
		}
		summary.CreatedAt = time.Unix(0, created).UTC()
		out = append(out, summary)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read method research artifacts: %w", err)
	}
	return out, nil
}

var _ methodresearch.Repository = (*SQLiteRepository)(nil)
