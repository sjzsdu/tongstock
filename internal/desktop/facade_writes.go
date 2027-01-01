package desktop

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/dblock"
	"github.com/sjzsdu/tongstock/pkg/stockpool"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
)

// normalizeStockCode accepts 600519 / sh600519 / 600519.SH and returns the
// six-digit code, the same normalisation `watchlist add` applies.
func normalizeStockCode(raw string) (string, error) {
	code := strings.TrimSpace(raw)
	if code == "" {
		return "", fmt.Errorf("代码为空")
	}
	if idx := strings.IndexAny(code, ".~/"); idx > 0 {
		code = code[:idx]
	}
	lower := strings.ToLower(code)
	for _, prefix := range []string{"sh", "sz", "bj"} {
		if strings.HasPrefix(lower, prefix) && len(code) == len(prefix)+6 {
			code = code[len(prefix):]
			break
		}
	}
	if matched, _ := regexp.MatchString(`^\d{6}$`, code); !matched {
		return "", fmt.Errorf("无法识别的股票代码 %q（支持 600519 / sh600519 / 600519.SH）", raw)
	}
	return code, nil
}

// nameOf reads the name of a code from the local securities master.
func (f *Facade) nameOf(code string) string {
	if f.stockinfo == nil {
		return code
	}
	info, err := f.stockinfo.GetByCode(code)
	if err != nil || info == nil || strings.TrimSpace(info.Name) == "" {
		return code
	}
	return strings.TrimSpace(info.Name)
}

// resolveWatchlistCode accepts what the add form takes: a stock code in
// any of the forms it is written in, or the 简称 of a stock, which the
// local securities master resolves to the code it belongs to. A name that
// several stocks carry resolves to the one whose name it is exactly.
func (f *Facade) resolveWatchlistCode(raw string) (string, error) {
	if code, err := normalizeStockCode(raw); err == nil {
		return code, nil
	}
	query := strings.TrimSpace(raw)
	if query == "" {
		return "", fmt.Errorf("代码为空")
	}
	if f.stockinfo != nil {
		if hits, err := f.SearchStocks(context.Background(), query); err == nil && len(hits) > 0 {
			for _, hit := range hits {
				if strings.EqualFold(hit.Name, query) {
					return hit.Code, nil
				}
			}
			return hits[0].Code, nil
		}
	}
	return "", fmt.Errorf("未找到 %q：既不是股票代码（支持 600519 / sh600519 / 600519.SH），本地证券主数据中也没有这个简称", raw)
}

// AddWatchlist adds or updates one stock of the watchlist. The first
// argument is a code or the 简称 of a stock; the name is read from the
// securities master when the caller leaves it out.
func (f *Facade) AddWatchlist(code, name, group, note string) (watchlist.WatchlistStock, error) {
	normalized, err := f.resolveWatchlistCode(code)
	if err != nil {
		return watchlist.WatchlistStock{}, err
	}
	if strings.TrimSpace(name) == "" {
		name = f.nameOf(normalized)
	}
	if strings.TrimSpace(group) == "" {
		group = "default"
	}
	stock := watchlist.WatchlistStock{
		Code: normalized, Name: strings.TrimSpace(name),
		Group: strings.TrimSpace(group), Note: strings.TrimSpace(note),
	}
	if err := f.withWriteLock(context.Background(), func() error {
		return f.watchlist.Upsert(stock)
	}); err != nil {
		return watchlist.WatchlistStock{}, fmt.Errorf("写入自选股失败: %w", err)
	}
	return stock, nil
}

// RemoveWatchlist removes one stock from the watchlist.
func (f *Facade) RemoveWatchlist(code string) error {
	normalized, err := normalizeStockCode(code)
	if err != nil {
		return err
	}
	exists, err := f.watchlist.Exists(normalized)
	if err != nil {
		return fmt.Errorf("查询自选股失败: %w", err)
	}
	if !exists {
		return fmt.Errorf("%s 不在自选股中", normalized)
	}
	if err := f.withWriteLock(context.Background(), func() error {
		return f.watchlist.Delete(normalized)
	}); err != nil {
		return fmt.Errorf("移除自选股失败: %w", err)
	}
	return nil
}

// UpdateWatchlistNote changes the note of one watchlist stock.
func (f *Facade) UpdateWatchlistNote(code, note string) error {
	normalized, err := normalizeStockCode(code)
	if err != nil {
		return err
	}
	if err := f.withWriteLock(context.Background(), func() error {
		return f.watchlist.UpdateNote(normalized, strings.TrimSpace(note))
	}); err != nil {
		return fmt.Errorf("更新备注失败: %w", err)
	}
	return nil
}

// UpdateWatchlistGroup changes the group of one watchlist stock.
func (f *Facade) UpdateWatchlistGroup(code, group string) error {
	normalized, err := normalizeStockCode(code)
	if err != nil {
		return err
	}
	if strings.TrimSpace(group) == "" {
		return fmt.Errorf("分组不能为空")
	}
	if err := f.withWriteLock(context.Background(), func() error {
		return f.watchlist.UpdateGroup(normalized, strings.TrimSpace(group))
	}); err != nil {
		return fmt.Errorf("更新分组失败: %w", err)
	}
	return nil
}

// WatchlistGroups lists the groups of the watchlist: the ones registered
// on their own, plus the ones the rows still carry, with default first.
func (f *Facade) WatchlistGroups(context.Context) ([]string, error) {
	groups, err := f.watchlist.Groups()
	if err != nil {
		return nil, fmt.Errorf("读取自选股分组失败: %w", err)
	}
	return groups, nil
}

// AddWatchlistGroup creates a group, so a group exists before any stock
// is put in it.
func (f *Facade) AddWatchlistGroup(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("分组名称不能为空")
	}
	if err := f.withWriteLock(context.Background(), func() error {
		return f.watchlist.AddGroup(name)
	}); err != nil {
		return fmt.Errorf("新建分组失败: %w", err)
	}
	return nil
}

// RenameWatchlistGroup renames a group and the stocks in it. A name
// another group already holds merges the two.
func (f *Facade) RenameWatchlistGroup(oldName, newName string) error {
	oldName, newName = strings.TrimSpace(oldName), strings.TrimSpace(newName)
	if oldName == "" || newName == "" {
		return fmt.Errorf("分组名称不能为空")
	}
	if oldName == "default" {
		return fmt.Errorf("default 是兜底分组，不能重命名")
	}
	if err := f.withWriteLock(context.Background(), func() error {
		return f.watchlist.RenameGroup(oldName, newName)
	}); err != nil {
		return fmt.Errorf("重命名分组失败: %w", err)
	}
	return nil
}

// DeleteWatchlistGroup deletes a group: its stocks move to default rather
// than going with it, and the count of them comes back so the page can
// say what the delete did. default cannot be deleted.
func (f *Facade) DeleteWatchlistGroup(name string) (int, error) {
	name = strings.TrimSpace(name)
	if name == "" || name == "default" {
		return 0, fmt.Errorf("default 是兜底分组，不能删除")
	}
	var moved int64
	if err := f.withWriteLock(context.Background(), func() error {
		var err error
		moved, err = f.watchlist.DeleteGroup(name)
		return err
	}); err != nil {
		return 0, fmt.Errorf("删除分组失败: %w", err)
	}
	return int(moved), nil
}

// PoolInput is what the pool page submits. Filters is the JSON array of
// filter conditions, empty for a pool without conditions.
type PoolInput struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	BlockFile   string `json:"block_file"`
	BlockName   string `json:"block_name"`
	Filters     string `json:"filters"`
}

// SavePool creates or updates a stock pool.
func (f *Facade) SavePool(in PoolInput) (stockpool.StockPool, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" {
		return stockpool.StockPool{}, fmt.Errorf("请填写股票池名称")
	}
	pool := stockpool.StockPool{
		ID: strings.TrimSpace(in.ID), Name: name,
		Description: strings.TrimSpace(in.Description),
		BlockFile:   strings.TrimSpace(in.BlockFile),
		BlockName:   strings.TrimSpace(in.BlockName),
	}
	if raw := strings.TrimSpace(in.Filters); raw != "" {
		if err := json.Unmarshal([]byte(raw), &pool.Filters); err != nil {
			return stockpool.StockPool{}, fmt.Errorf("筛选条件不是合法的 JSON: %w", err)
		}
	}
	if pool.ID == "" {
		pool.ID = fmt.Sprintf("pool-%d", time.Now().UnixNano())
		pool.CreatedAt = time.Now()
	} else if existing, err := f.pools.GetByID(pool.ID); err == nil && existing != nil {
		pool.CreatedAt = existing.CreatedAt
	}
	if err := f.withWriteLock(context.Background(), func() error {
		return f.pools.Upsert(pool)
	}); err != nil {
		return stockpool.StockPool{}, fmt.Errorf("保存股票池失败: %w", err)
	}
	return pool, nil
}

// DeletePool removes a stock pool.
func (f *Facade) DeletePool(id string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return fmt.Errorf("缺少股票池 ID")
	}
	if err := f.withWriteLock(context.Background(), func() error {
		return f.pools.Delete(id)
	}); err != nil {
		return fmt.Errorf("删除股票池失败: %w", err)
	}
	return nil
}

// withWriteLockResult runs fn under the same exclusive lock as
// withWriteLock and returns what fn returns. It is the form of the lock
// for the writes that have a result.
func withWriteLockResult[T any](f *Facade, ctx context.Context, fn func(context.Context) (T, error)) (T, error) {
	var out T
	if err := f.withWriteLock(ctx, func() error {
		var inner error
		out, inner = fn(ctx)
		return inner
	}); err != nil {
		var zero T
		return zero, err
	}
	return out, nil
}

// withWriteLock takes the same exclusive lock as the CLI writers for the
// duration of one action.
func (f *Facade) withWriteLock(ctx context.Context, fn func() error) error {
	lockCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	lock, err := dblock.Acquire(lockCtx, dblock.DefaultPath(), dblock.Exclusive)
	if err != nil {
		return fmt.Errorf("等待数据文件锁超时（另一进程可能正在写入）: %w", err)
	}
	defer lock.Release()
	return fn()
}
