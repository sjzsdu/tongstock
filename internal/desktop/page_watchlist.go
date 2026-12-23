package desktop

import (
	"context"
	"fmt"
	"time"

	"github.com/sjzsdu/tongstock/pkg/stockinfo"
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

// watchlistPage is the 自选股 read model: the stocks the user keeps, with
// the figures the local securities master has of them. The master is read
// from the local store, never from the network.
func (f *Facade) watchlistPage(context.Context) (PageData, error) {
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
	dataDate := ""
	missing := 0
	notInMaster := 0
	for _, s := range items {
		info, ok := master[s.Code]
		if !ok {
			// The code may be kept with its market prefix.
			if norm, err := normalizeStockCode(s.Code); err == nil {
				info, ok = master[norm]
			}
		}
		cells := map[string]string{
			"code": s.Code, "name": s.Name, "group": s.Group,
			"note": s.Note, "added": pageDate(s.AddedAt),
			"price": "—", "change": "—", "amount": "—",
			"cap": "—",
		}
		if !ok {
			missing++
			notInMaster++
		} else {
			// A quote of zero is a missing quote, not a price of 0.00.
			// The change is only shown when the price is there.
			if info.Price > 0 {
				cells["price"] = fmt.Sprintf("%.2f", info.Price)
				cells["change"] = fmt.Sprintf("%+.2f%%", info.ChangePct)
			} else {
				missing++
			}
			cells["amount"] = fmt.Sprintf("%.2f", info.Amount)
			cells["cap"] = fmt.Sprintf("%.2f", info.MarketCap)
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
