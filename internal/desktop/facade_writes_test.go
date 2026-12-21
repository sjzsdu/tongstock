package desktop

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/sjzsdu/tongstock/internal/dblock"
	"github.com/sjzsdu/tongstock/pkg/storage"
)

// TestTheWriteGivesUpWhenTheDataLockIsHeld checks the lock the CLI
// writers take: a write that cannot take it says that it waited for the
// lock, instead of writing beside the other writer.
func TestTheWriteGivesUpWhenTheDataLockIsHeld(t *testing.T) {
	facade := newCacheOnlyFacade(t, nil)

	// The CLI holds this lock in another process; here the same lock
	// file stands for it.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	held, err := dblock.Acquire(ctx, dblock.DefaultPath(), dblock.Exclusive)
	if err != nil {
		t.Skipf("the data lock is held by another process: %v", err)
	}
	defer held.Release()

	// The wait is over before the write starts, as it is when the lock
	// does not come free in time.
	waited, stop := context.WithCancel(context.Background())
	stop()

	err = facade.withWriteLock(waited, func() error { return nil })
	if err == nil {
		t.Fatal("the write went through without the data lock")
	}
	if !strings.Contains(err.Error(), "等待数据文件锁超时") {
		t.Fatalf("the write does not say that it waited for the data lock: %v", err)
	}
}

// TestTheWatchlistAddTakesACodeOrTheNameOfAStock checks what the add
// form sends: a code in any of the forms it is written in, or the 简称
// of a stock, which the local securities master resolves to the code it
// belongs to. A word that names no stock says so, rather than becoming a
// row named after itself.
func TestTheWatchlistAddTakesACodeOrTheNameOfAStock(t *testing.T) {
	facade := newCacheOnlyFacade(t, func(s *storage.Storage) {
		_, _ = s.DB().Exec(`INSERT INTO stockinfo(code, name, exchange, ipo_date_txt) VALUES
			('600519', '贵州茅台', 'sh', '2001-08-27'),
			('000001', '平安银行', 'sz', '1991-04-03')`)
	})

	stock, err := facade.AddWatchlist("sh600519", "", "核心", "")
	if err != nil {
		t.Fatalf("a stock code was not accepted: %v", err)
	}
	if stock.Code != "600519" || stock.Name != "贵州茅台" {
		t.Fatalf("the add wrote %+v, want 600519 贵州茅台 read from the master", stock)
	}

	stock, err = facade.AddWatchlist("贵州茅台", "", "核心", "")
	if err != nil {
		t.Fatalf("a 简称 was not accepted: %v", err)
	}
	if stock.Code != "600519" {
		t.Fatalf("the 简称 resolved to %q, want 600519", stock.Code)
	}

	if _, err := facade.AddWatchlist("不是一只股票", "", "核心", ""); err == nil {
		t.Fatal("a word naming no stock was written as one")
	} else if !strings.Contains(err.Error(), "未找到") {
		t.Fatalf("the error does not say that no stock was found: %v", err)
	}
}

// TestTheWatchlistGroupsExistBeforeTheirStocks checks the group list
// behind the page: a group exists before a stock is in it, a rename takes
// the stocks with it, a delete moves them to default instead of taking
// them, and default — the fallback — is neither renamed nor deleted.
func TestTheWatchlistGroupsExistBeforeTheirStocks(t *testing.T) {
	facade := newCacheOnlyFacade(t, nil)
	groupsOf := func() []string {
		t.Helper()
		groups, err := facade.WatchlistGroups(context.Background())
		if err != nil {
			t.Fatalf("WatchlistGroups: %v", err)
		}
		return groups
	}
	has := func(groups []string, name string) bool {
		for _, g := range groups {
			if g == name {
				return true
			}
		}
		return false
	}

	if err := facade.AddWatchlistGroup("核心"); err != nil {
		t.Fatalf("AddWatchlistGroup: %v", err)
	}
	groups := groupsOf()
	if len(groups) == 0 || groups[0] != "default" || !has(groups, "核心") {
		t.Fatalf("the groups are %v, want default first and the new group among them", groups)
	}

	if _, err := facade.AddWatchlist("600519", "", "核心", ""); err != nil {
		t.Fatalf("AddWatchlist: %v", err)
	}
	if err := facade.RenameWatchlistGroup("核心", "重点"); err != nil {
		t.Fatalf("RenameWatchlistGroup: %v", err)
	}
	groups = groupsOf()
	if has(groups, "核心") || !has(groups, "重点") {
		t.Fatalf("the rename left the groups at %v, want 重点 in place of 核心", groups)
	}

	moved, err := facade.DeleteWatchlistGroup("重点")
	if err != nil {
		t.Fatalf("DeleteWatchlistGroup: %v", err)
	}
	if moved != 1 {
		t.Fatalf("the delete moved %d stocks, want the one in the group", moved)
	}
	groups = groupsOf()
	if has(groups, "重点") || !has(groups, "default") {
		t.Fatalf("the delete left the groups at %v, want default and no 重点", groups)
	}
	items, err := facade.watchlist.GetAll()
	if err != nil {
		t.Fatalf("GetAll: %v", err)
	}
	if len(items) != 1 || items[0].Group != "default" {
		t.Fatalf("the stocks are %+v, want the one of the deleted group in default", items)
	}

	if err := facade.RenameWatchlistGroup("default", "兜底"); err == nil {
		t.Fatal("the fallback group was renamed out of its name")
	}
	if _, err := facade.DeleteWatchlistGroup("default"); err == nil {
		t.Fatal("the fallback group was deleted")
	}
}
