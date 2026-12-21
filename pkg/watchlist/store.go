package watchlist

import (
	"database/sql"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/pkg/storage"
)

// WatchlistStock 自选股
type WatchlistStock struct {
	Code      string    `json:"code"`
	Name      string    `json:"name,omitempty"`
	Group     string    `json:"group,omitempty"`
	Note      string    `json:"note,omitempty"`
	AddedAt   time.Time `json:"added_at"`
	UpdatedAt time.Time `json:"updated_at,omitempty"`
}

// Store 自选股存储
type Store struct {
	s *storage.Storage
}

// New 创建存储实例
func New(s *storage.Storage) (*Store, error) {
	return &Store{s: s}, nil
}

// GetAll 获取所有自选股
func (s *Store) GetAll() ([]WatchlistStock, error) {
	groupCol := s.quotedColumn("group")
	rows, err := s.s.DB().Query(fmt.Sprintf(`SELECT code, name, %s, note, added_at, updated_at FROM watchlist ORDER BY %s, added_at DESC`, groupCol, groupCol))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var stocks []WatchlistStock
	for rows.Next() {
		var stock WatchlistStock
		var addedAt, updatedAt int64
		if err := rows.Scan(&stock.Code, &stock.Name, &stock.Group, &stock.Note, &addedAt, &updatedAt); err != nil {
			return nil, err
		}
		stock.AddedAt = time.Unix(addedAt, 0)
		stock.UpdatedAt = time.Unix(updatedAt, 0)
		stocks = append(stocks, stock)
	}
	return stocks, rows.Err()
}

// ph 返回占位符 ? 或 $N
func (s *Store) ph(n int) string {
	if s.s.Dialect() == storage.Postgres {
		return fmt.Sprintf("$%d", n)
	}
	return "?"
}

// GetByGroup 按分组获取
func (s *Store) GetByGroup(group string) ([]WatchlistStock, error) {
	groupCol := s.quotedColumn("group")
	query := fmt.Sprintf(`SELECT code, name, %s, note, added_at, updated_at FROM watchlist WHERE %s = %s ORDER BY added_at DESC`, groupCol, groupCol, s.ph(1))
	rows, err := s.s.DB().Query(query, group)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var stocks []WatchlistStock
	for rows.Next() {
		var stock WatchlistStock
		var addedAt, updatedAt int64
		if err := rows.Scan(&stock.Code, &stock.Name, &stock.Group, &stock.Note, &addedAt, &updatedAt); err != nil {
			return nil, err
		}
		stock.AddedAt = time.Unix(addedAt, 0)
		stock.UpdatedAt = time.Unix(updatedAt, 0)
		stocks = append(stocks, stock)
	}
	return stocks, rows.Err()
}

// Groups 返回自选股的分组：watchlist_group 里登记的分组，加上自选股行里仍
// 带着的历史分组（登记表建成之前写入的行）。default 是兜底分组，恒在最前；
// 其余按名称排序，所以新建一个组不会把已有的顺序打乱。
func (s *Store) Groups() ([]string, error) {
	groupCol := s.quotedColumn("group")
	seen := map[string]bool{}
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			return
		}
		seen[name] = true
	}
	read := func(query string, scan func(*sql.Rows) error) error {
		rows, err := s.s.DB().Query(query)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			if err := scan(rows); err != nil {
				return err
			}
		}
		return rows.Err()
	}
	err := read(`SELECT name FROM watchlist_group`, func(rows *sql.Rows) error {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		add(name)
		return nil
	})
	if err != nil {
		return nil, err
	}
	err = read(fmt.Sprintf(`SELECT DISTINCT %s FROM watchlist WHERE %s <> ''`, groupCol, groupCol), func(rows *sql.Rows) error {
		var name string
		if err := rows.Scan(&name); err != nil {
			return err
		}
		add(name)
		return nil
	})
	if err != nil {
		return nil, err
	}
	seen["default"] = true
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i] == "default" {
			return true
		}
		if out[j] == "default" {
			return false
		}
		return out[i] < out[j]
	})
	return out, nil
}

// AddGroup 登记一个新分组：分组先建好，股票随后分进来，所以一个还没有
// 股票的分组也真实存在。已登记的分组保持不动。
func (s *Store) AddGroup(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("group name is required")
	}
	return s.ensureGroup(name)
}

// RenameGroup 重命名分组：登记表与组内的自选股一起改名。新名字已被另一个
// 分组占用时，两个分组合并到新名字下，股票一行不丢。
func (s *Store) RenameGroup(oldName, newName string) error {
	oldName, newName = strings.TrimSpace(oldName), strings.TrimSpace(newName)
	if oldName == "" || newName == "" {
		return fmt.Errorf("group name is required")
	}
	if oldName == newName {
		return nil
	}
	if err := s.ensureGroup(newName); err != nil {
		return err
	}
	groupCol := s.quotedColumn("group")
	query := fmt.Sprintf(`UPDATE watchlist SET %s = %s, updated_at = %s WHERE %s = %s`,
		groupCol, s.ph(1), s.ph(2), groupCol, s.ph(3))
	if _, err := s.s.DB().Exec(query, newName, time.Now().Unix(), oldName); err != nil {
		return err
	}
	if _, err := s.s.DB().Exec(fmt.Sprintf(`DELETE FROM watchlist_group WHERE name = %s`, s.ph(1)), oldName); err != nil {
		return err
	}
	return nil
}

// DeleteGroup 删除分组：分组不再登记，组内的自选股移入 default 而不被删
// 掉，返回移入 default 的股票数。default 是兜底分组，不接受删除。
func (s *Store) DeleteGroup(group string) (int64, error) {
	group = strings.TrimSpace(group)
	if group == "" || group == "default" {
		return 0, fmt.Errorf("refusing to delete group %q", group)
	}
	groupCol := s.quotedColumn("group")
	query := fmt.Sprintf(`UPDATE watchlist SET %s = %s, updated_at = %s WHERE %s = %s`,
		groupCol, s.ph(1), s.ph(2), groupCol, s.ph(3))
	res, err := s.s.DB().Exec(query, "default", time.Now().Unix(), group)
	if err != nil {
		return 0, err
	}
	moved, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}
	if _, err := s.s.DB().Exec(fmt.Sprintf(`DELETE FROM watchlist_group WHERE name = %s`, s.ph(1)), group); err != nil {
		return 0, err
	}
	return moved, nil
}

// ensureGroup 登记一个分组，已登记时什么也不做。
func (s *Store) ensureGroup(name string) error {
	var count int
	query := fmt.Sprintf(`SELECT COUNT(*) FROM watchlist_group WHERE name = %s`, s.ph(1))
	if err := s.s.DB().QueryRow(query, name).Scan(&count); err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	_, err := s.s.DB().Exec(fmt.Sprintf(`INSERT INTO watchlist_group (name, created_at) VALUES (%s, %s)`, s.ph(1), s.ph(2)),
		name, time.Now().Unix())
	return err
}

// Upsert 插入或更新
func (s *Store) Upsert(stock WatchlistStock) error {
	if stock.Code == "" {
		return fmt.Errorf("code is required")
	}
	if stock.Group == "" {
		stock.Group = "default"
	}
	now := time.Now().Unix()
	if stock.AddedAt.IsZero() {
		stock.AddedAt = time.Now()
	}

	groupCol := s.quotedColumn("group")

	switch s.s.Dialect() {
	case storage.Postgres:
		_, err := s.s.DB().Exec(fmt.Sprintf(`
			INSERT INTO watchlist (code, name, %s, note, added_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT(code) DO UPDATE SET
				name = CASE WHEN $2 <> '' THEN $2 ELSE watchlist.name END,
				%s = CASE WHEN $3 <> '' THEN $3 ELSE watchlist.%s END,
				note = CASE WHEN $4 <> '' THEN $4 ELSE watchlist.note END,
				updated_at = $6
		`, groupCol, groupCol, groupCol), stock.Code, stock.Name, stock.Group, stock.Note, stock.AddedAt.Unix(), now)
		if err != nil {
			return err
		}
		return s.ensureGroup(stock.Group)
	case storage.MySQL:
		_, err := s.s.DB().Exec(fmt.Sprintf(`
			INSERT INTO watchlist (code, name, %s, note, added_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)
			ON DUPLICATE KEY UPDATE
				name = CASE WHEN VALUES(name) <> '' THEN VALUES(name) ELSE name END,
				%s = CASE WHEN VALUES(%s) <> '' THEN VALUES(%s) ELSE %s END,
				note = CASE WHEN VALUES(note) <> '' THEN VALUES(note) ELSE note END,
				updated_at = VALUES(updated_at)
		`, groupCol, groupCol, groupCol, groupCol, groupCol), stock.Code, stock.Name, stock.Group, stock.Note, stock.AddedAt.Unix(), now)
		if err != nil {
			return err
		}
		return s.ensureGroup(stock.Group)
	default: // SQLite
		_, err := s.s.DB().Exec(fmt.Sprintf(`
			INSERT INTO watchlist (code, name, %s, note, added_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT(code) DO UPDATE SET
				name = CASE WHEN excluded.name <> '' THEN excluded.name ELSE watchlist.name END,
				%s = CASE WHEN excluded.%s <> '' THEN excluded.%s ELSE watchlist.%s END,
				note = CASE WHEN excluded.note <> '' THEN excluded.note ELSE watchlist.note END,
				updated_at = ?
		`, groupCol, groupCol, groupCol, groupCol, groupCol), stock.Code, stock.Name, stock.Group, stock.Note, stock.AddedAt.Unix(), now, now)
		if err != nil {
			return err
		}
		return s.ensureGroup(stock.Group)
	}
}

// UpdateNote 更新备注
func (s *Store) UpdateNote(code, note string) error {
	query := fmt.Sprintf(`UPDATE watchlist SET note = %s, updated_at = %s WHERE code = %s`, s.ph(1), s.ph(2), s.ph(3))
	_, err := s.s.DB().Exec(query, note, time.Now().Unix(), code)
	return err
}

// UpdateGroup 更新分组
func (s *Store) UpdateGroup(code, group string) error {
	if group == "" {
		group = "default"
	}
	groupCol := s.quotedColumn("group")
	query := fmt.Sprintf(`UPDATE watchlist SET %s = %s, updated_at = %s WHERE code = %s`, groupCol, s.ph(1), s.ph(2), s.ph(3))
	if _, err := s.s.DB().Exec(query, group, time.Now().Unix(), code); err != nil {
		return err
	}
	return s.ensureGroup(group)
}

// Delete 删除
func (s *Store) Delete(code string) error {
	query := fmt.Sprintf(`DELETE FROM watchlist WHERE code = %s`, s.ph(1))
	_, err := s.s.DB().Exec(query, code)
	return err
}

// Exists 检查是否存在
func (s *Store) Exists(code string) (bool, error) {
	var count int
	query := fmt.Sprintf(`SELECT COUNT(*) FROM watchlist WHERE code = %s`, s.ph(1))
	err := s.s.DB().QueryRow(query, code).Scan(&count)
	return count > 0, err
}

// Count 数量
func (s *Store) Count() (int, error) {
	var count int
	err := s.s.DB().QueryRow(`SELECT COUNT(*) FROM watchlist`).Scan(&count)
	return count, err
}

// CountByGroup 按分组统计
func (s *Store) CountByGroup() (map[string]int, error) {
	groupCol := s.quotedColumn("group")
	rows, err := s.s.DB().Query(fmt.Sprintf(`SELECT %s, COUNT(*) FROM watchlist GROUP BY %s`, groupCol, groupCol))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := make(map[string]int)
	for rows.Next() {
		var group string
		var count int
		if err := rows.Scan(&group, &count); err != nil {
			return nil, err
		}
		counts[group] = count
	}
	return counts, nil
}

func (s *Store) quotedColumn(name string) string {
	switch s.s.Dialect() {
	case storage.MySQL:
		return "`" + name + "`"
	case storage.Postgres:
		return `"` + name + `"`
	default: // SQLite
		return `"` + name + `"`
	}
}
