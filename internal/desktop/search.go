package desktop

import (
	"context"
	"fmt"
	"strings"
)

// StockSearcher resolves what the user typed in the search box of the
// sidebar into the code of a stock.
type StockSearcher interface {
	// SearchStock returns the code of the stock the query names, or an
	// error when it names none.
	SearchStock(ctx context.Context, query string) (string, error)
}

// searchStocks resolves the query of the search box with the read models
// the desktop already has: a code is taken as it is, a name is looked up
// in the watchlist.
type searchStocks struct {
	pages PageService
}

// SearchStock resolves the query of the search box.
func (s searchStocks) SearchStock(ctx context.Context, query string) (string, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return "", fmt.Errorf("请输入股票代码或名称")
	}
	if isStockCode(query) {
		return query, nil
	}
	data, err := s.pages.Page(ctx, PageWatchlist)
	if err != nil {
		return "", fmt.Errorf("查找股票失败：%w", err)
	}
	code, ok := matchWatchlistName(data, query)
	if !ok {
		return "", fmt.Errorf("未找到匹配的股票：%s", query)
	}
	return code, nil
}

// isStockCode tells whether the query is the code of a stock: the codes of
// the market are six digits.
func isStockCode(query string) bool {
	if len(query) != 6 {
		return false
	}
	for _, r := range query {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// matchWatchlistName finds the stock of the watchlist the query names: an
// exact name first, then a name that starts with it, when only one does.
func matchWatchlistName(data PageData, query string) (string, bool) {
	lower := strings.ToLower(query)
	prefix := ""
	prefixes := 0
	for _, row := range data.Rows {
		name := strings.TrimSpace(row.Cells["name"])
		code := strings.TrimSpace(row.Cells["code"])
		if name == "" || code == "" {
			continue
		}
		if strings.EqualFold(name, query) {
			return code, true
		}
		if strings.HasPrefix(strings.ToLower(name), lower) {
			prefix = code
			prefixes++
		}
	}
	if prefixes == 1 {
		return prefix, true
	}
	return "", false
}
