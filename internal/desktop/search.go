package desktop

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/pkg/stockinfo"
)

// StockSearcher resolves what the user typed in the search box of the
// sidebar into the code of a stock.
type StockSearcher interface {
	// SearchStock returns the code of the stock the query names, or an
	// error when it names none.
	SearchStock(ctx context.Context, query string) (string, error)
}

// StockSuggestion is one stock the local search offers.
type StockSuggestion struct {
	Code     string
	Name     string
	Exchange string
}

// stockMasterSearcher is the local securities master's search. The facade
// implements it; tests can use a fixed in-memory list.
type stockMasterSearcher interface {
	SearchStocks(ctx context.Context, query string) ([]StockSuggestion, error)
}

// searchStocks resolves the query of the search box with the read models
// the desktop already has: the local securities master first, then the
// watchlist as a fallback.
type searchStocks struct {
	pages  PageService
	stocks stockMasterSearcher
}

// SearchStock resolves the query of the search box into the code of a
// stock.
//
// It returns an error only when it finds nothing: 未找到 is what the search
// box says beside itself. When the query names several stocks it opens the
// command palette with the same query and returns "" with no error — the
// palette is the choice, so a red message beside the box would be a second
// answer to the same search.
func (s searchStocks) SearchStock(ctx context.Context, query string) (string, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return "", fmt.Errorf("请输入股票代码或名称")
	}
	if isStockCode(q) {
		return q, nil
	}

	matches, err := s.stockSuggestions(ctx, q)
	if err != nil || len(matches) == 0 {
		return "", fmt.Errorf("未找到匹配的股票：%s", q)
	}
	if len(matches) == 1 {
		return matches[0].Code, nil
	}
	shell.OpenPalette(q)
	return "", nil
}

// stockSuggestions is the full local search: the securities master first,
// with the watchlist as the fallback when the master is empty or cannot be
// read.
func (s searchStocks) stockSuggestions(ctx context.Context, query string) ([]StockSuggestion, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, nil
	}
	if s.stocks != nil {
		if matches, err := s.stocks.SearchStocks(ctx, q); err == nil && len(matches) > 0 {
			return matches, nil
		}
	}
	if s.pages != nil {
		data, err := s.pages.Page(ctx, PageWatchlist)
		if err == nil {
			return watchlistSuggestions(data, q), nil
		}
	}
	return nil, fmt.Errorf("未找到匹配的股票：%s", q)
}

// searchOf is the search shared by the sidebar and the chart page: the
// securities master when the service has one, the watchlist as a fallback.
// Both entries must resolve a name the same way; wiring only one of them
// makes a stock in the master look missing from the other.
func searchOf(svc any) searchStocks {
	search := searchStocks{}
	if pages, ok := svc.(PageService); ok {
		search.pages = pages
	}
	if stocks, ok := svc.(stockMasterSearcher); ok {
		search.stocks = stocks
	}
	return search
}

// SearchStocks reads the local securities master and ranks its matches.
// This is the search the sidebar and the command palette share.
func (f *Facade) SearchStocks(_ context.Context, query string) ([]StockSuggestion, error) {
	if f == nil || f.stockinfo == nil {
		return nil, fmt.Errorf("证券主数据不可用")
	}
	infos, err := f.stockinfo.GetAll()
	if err != nil {
		return nil, fmt.Errorf("读取证券主数据失败：%w", err)
	}
	items := make([]StockSuggestion, 0, len(infos))
	for _, info := range infos {
		items = append(items, StockSuggestion{
			Code:     strings.TrimSpace(info.Code),
			Name:     strings.TrimSpace(info.Name),
			Exchange: strings.TrimSpace(info.Exchange),
		})
	}
	return rankSuggestions(items, query), nil
}

// SearchStocks exposes the same local search through the shell backend, so
// the shell can offer it in the command palette without importing the
// desktop kernel.
func (b *ShellBackend) SearchStocks(ctx context.Context, query string) ([]shell.StockResult, error) {
	if b == nil || b.facade == nil {
		return nil, fmt.Errorf("证券主数据不可用")
	}
	suggestions, err := searchStocks{stocks: b.facade, pages: b.facade}.stockSuggestions(ctx, query)
	if err != nil {
		return nil, err
	}
	out := make([]shell.StockResult, 0, len(suggestions))
	for _, item := range suggestions {
		out = append(out, shell.StockResult{
			Code: item.Code,
			Name: item.Name,
			Meta: item.Exchange,
		})
	}
	return out, nil
}

// rankSuggestions sorts matches in four tiers: code exact, name exact,
// name prefix, name contains. Ties keep the master's own order, and only
// the first eight suggestions are returned.
func rankSuggestions(items []StockSuggestion, query string) []StockSuggestion {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil
	}
	lower := strings.ToLower(q)
	type ranked struct {
		item  StockSuggestion
		tier  int
		order int
	}
	matches := make([]ranked, 0, len(items))
	for i, item := range items {
		code := strings.TrimSpace(item.Code)
		name := strings.TrimSpace(item.Name)
		if code == "" || name == "" {
			continue
		}
		tier := 0
		switch {
		case code == q:
			tier = 0
		case strings.EqualFold(name, q):
			tier = 1
		case strings.HasPrefix(strings.ToLower(name), lower):
			tier = 2
		case strings.Contains(strings.ToLower(name), lower):
			tier = 3
		default:
			continue
		}
		matches = append(matches, ranked{item: item, tier: tier, order: i})
	}
	sort.SliceStable(matches, func(i, j int) bool {
		if matches[i].tier != matches[j].tier {
			return matches[i].tier < matches[j].tier
		}
		return matches[i].order < matches[j].order
	})
	if len(matches) > maxStockSuggestions {
		matches = matches[:maxStockSuggestions]
	}
	out := make([]StockSuggestion, 0, len(matches))
	for _, match := range matches {
		out = append(out, match.item)
	}
	return out
}

const maxStockSuggestions = 8

// watchlistSuggestions turns the watchlist page into stock suggestions:
// the fallback when the securities master has no answer.
func watchlistSuggestions(data PageData, query string) []StockSuggestion {
	items := make([]StockSuggestion, 0, len(data.Rows))
	for _, row := range data.Rows {
		items = append(items, StockSuggestion{
			Code: strings.TrimSpace(row.Cells["code"]),
			Name: strings.TrimSpace(row.Cells["name"]),
		})
	}
	return rankSuggestions(items, query)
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

// matchWatchlistName keeps the old watchlist helper used by callers that
// only accept one code.
func matchWatchlistName(data PageData, query string) (string, bool) {
	matches := watchlistSuggestions(data, query)
	if len(matches) != 1 {
		return "", false
	}
	return matches[0].Code, true
}

// stockInfoNames is kept for callers that want the master's names as a
// simple map.
func stockInfoNames(infos []stockinfo.StockInfo) map[string]string {
	out := make(map[string]string, len(infos))
	for _, info := range infos {
		out[strings.TrimSpace(info.Code)] = strings.TrimSpace(info.Name)
	}
	return out
}
