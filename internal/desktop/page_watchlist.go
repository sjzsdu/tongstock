package desktop

import (
	"context"
	"fmt"
	"time"

	"github.com/sjzsdu/tongstock/pkg/stockinfo"
	"github.com/sjzsdu/tongstock/pkg/watchlist"
)

// watchlistColumns are the columns of the 自选股 table: the ones the user
// keeps, and the figures of the local securities master. The unit of a
// figure lives in its header, so the cell holds the number alone and
// never wraps. The master keeps the industry of a stock as a bare code
// with no name behind it, so the table shows no industry column at all:
// a code like "33" tells a reader nothing.
var watchlistColumns = []PageColumn{
	{"code", "代码"}, {"name", "名称"}, {"group", "分组"}, {"note", "备注"},
	{"price", "现价"}, {"change", "涨跌幅"},
	{"amount", "成交额（万元）"}, {"cap", "流通市值（亿元）"},
	{"added", "加入时间"}, {"op", "操作"},
}

// watchlistPage is the 自选股 read model: the stocks the user keeps, with the
// figures the local securities master has of them, and — where a live quote has
// been recorded — the figures the market last gave. Neither is read from the
// network: the quote is what the page's own refresh wrote into the local
// snapshot, so the rows are a store read like any other.
func (f *Facade) watchlistPage(ctx context.Context) (PageData, error) {
	items, err := f.watchlist.GetAll()
	if err != nil {
		return PageData{}, fmt.Errorf("读取自选股失败: %w", err)
	}
	master, err := f.stockMaster()
	if err != nil {
		return PageData{}, fmt.Errorf("读取证券主数据失败: %w", err)
	}
	p := PageData{
		Title:   "自选股",
		Columns: watchlistColumns,
	}
	// The groups the user manages: the same read as the rows, so the
	// filter and the list of groups never disagree.
	p.Groups, err = f.watchlist.Groups()
	if err != nil {
		return PageData{}, fmt.Errorf("读取自选股分组失败: %w", err)
	}
	// The quotes the last refresh recorded: the market's own figures, so a
	// page that stays open shows the price of now rather than the price of
	// the last full sync.
	quotes := f.watchlistQuotes(ctx, watchlistCodes(items))
	dataDate := ""
	missing := 0
	notInMaster := 0
	for _, s := range items {
		// The code may be kept with its market prefix; the master and the
		// quote snapshot both key on the bare one.
		norm, _ := normalizeStockCode(s.Code)
		info, inMaster := master[s.Code]
		if !inMaster && norm != "" {
			info, inMaster = master[norm]
		}
		cells := map[string]string{
			"code": s.Code, "name": s.Name, "group": s.Group,
			"note": s.Note, "added": pageDate(s.AddedAt),
			"price": "—", "change": "—", "amount": "—",
			"cap": "—",
		}
		// The live quote is the market's answer and stands over the master,
		// whose figures the last full sync wrote. A quote of zero is a
		// missing quote, not a price of 0.00, so the master's figures stand
		// in then.
		if quote := quotes[norm].Quote; quote != nil && quote.Price > 0 {
			cells["price"] = fmt.Sprintf("%.2f", quote.Price)
			change := 0.0
			if quote.LastClose > 0 {
				change = (quote.Price - quote.LastClose) / quote.LastClose * 100
			}
			cells["change"] = fmt.Sprintf("%+.2f%%", change)
			cells["amount"] = fmt.Sprintf("%.2f", quote.Amount)
			// The cap follows the price: the shares come from the master,
			// the price from the market.
			switch cap, ok := marketCapOf(info, quote.Price); {
			case ok:
				cells["cap"] = fmt.Sprintf("%.2f", cap)
			case info.MarketCap > 0:
				cells["cap"] = fmt.Sprintf("%.2f", info.MarketCap)
			}
			if d := pageDate(quotes[norm].AsOf); d > dataDate {
				dataDate = d
			}
		} else if inMaster {
			// A quote of zero is a missing quote, not a price of 0.00: the
			// other figures the master has are still shown.
			if info.Price > 0 {
				cells["price"] = fmt.Sprintf("%.2f", info.Price)
				cells["change"] = fmt.Sprintf("%+.2f%%", info.ChangePct)
			}
			cells["amount"] = fmt.Sprintf("%.2f", info.Amount)
			cells["cap"] = fmt.Sprintf("%.2f", info.MarketCap)
		}
		if cells["price"] == "—" {
			missing++
			if !inMaster {
				notInMaster++
			}
		}
		p.Rows = append(p.Rows, pageRow(cells))
	}
	// The date of the data is the newest update of the master itself.
	for _, info := range master {
		if d := pageDate(time.Unix(info.UpdatedAt, 0)); d > dataDate {
			dataDate = d
		}
	}
	p.DataDate = dataDate
	switch {
	case len(p.Rows) == 0:
		p.Note = "自选股为空。用页面上方的「添加自选股」添加第一只。"
	case missing > 0:
		why := "本地证券主数据中的现价无效"
		if notInMaster > 0 {
			why = fmt.Sprintf("其中 %d 只自选股不在本地证券主数据中", notInMaster)
		}
		p.Note = fmt.Sprintf("%d 只缺少行情（%s），现价与涨跌幅显示 —。", missing, why)
	}
	return p, nil
}

// watchlistCodes is the bare codes of the rows, in their order, for the one
// read of the quote snapshot the page makes.
func watchlistCodes(items []watchlist.WatchlistStock) []string {
	codes := make([]string, 0, len(items))
	for _, item := range items {
		if code, err := normalizeStockCode(item.Code); err == nil {
			codes = append(codes, code)
		}
	}
	return codes
}

// marketCapOf is the float market cap of a stock at price, in 亿元: the shares
// come from the master, the price from the market, so the cap moves with the
// price instead of keeping the cap of the last sync. A master without the
// shares has no answer.
func marketCapOf(info stockinfo.StockInfo, price float64) (float64, bool) {
	if info.LiuTongGuBen <= 0 || price <= 0 {
		return 0, false
	}
	return info.LiuTongGuBen * price / 10000, true
}

// stockMaster is the local securities master, by code: the prices and the
// figures the pages show, without a network call. A master that is not
// there yields no figures, and the pages say so.
func (f *Facade) stockMaster() (map[string]stockinfo.StockInfo, error) {
	out := map[string]stockinfo.StockInfo{}
	if f.stockinfo == nil {
		return out, nil
	}
	list, err := f.stockinfo.GetAll()
	if err != nil {
		return nil, err
	}
	for _, info := range list {
		out[info.Code] = info
	}
	return out, nil
}
