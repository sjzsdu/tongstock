package stockinfo

import (
	"context"
	"fmt"

	"github.com/sjzsdu/tongstock/pkg/tdx/protocol"
)

// Source is what a securities-master sync needs from the upstream: the three
// exchange code lists, a quote and a finance snapshot per code. *tdx.Service
// implements it; tests use a fake.
type Source interface {
	FetchCodes(exchange protocol.Exchange) ([]*protocol.CodeItem, error)
	GetQuote(codes ...string) ([]*protocol.QuoteItem, error)
	FetchFinance(code string) (*protocol.FinanceInfo, error)
}

// SyncProgress is one update of a running master sync.
type SyncProgress struct {
	Done    int
	Total   int
	Success int
	Skipped int
	Failed  int
}

// SyncResult is what one master sync wrote.
type SyncResult struct {
	Processed int
	Success   int
	Skipped   int
	Failed    int
}

// SyncAll pulls the SZ/SH/BJ stock lists and refreshes the local master. Codes
// synced within 24 hours are skipped unless force is set. progress may be nil.
//
// It lives here rather than in the CLI because the desktop app runs the same
// sync from its 一键初始化 card: without a securities master the universe is
// empty and every decision page stays blank.
func SyncAll(ctx context.Context, store *Store, src Source, force bool, progress func(SyncProgress)) (SyncResult, error) {
	var res SyncResult
	if store == nil || src == nil {
		return res, fmt.Errorf("证券主数据同步缺少存储或上游")
	}

	stale := map[string]bool{}
	if !force {
		if staleCodes, err := store.GetStale(24 * 60); err == nil {
			for _, code := range staleCodes {
				stale[code] = true
			}
		}
	}

	type target struct {
		exchange string
		code     string
		name     string
	}
	exchanges := []struct {
		name string
		ex   protocol.Exchange
	}{
		{"sz", protocol.ExchangeSZ},
		{"sh", protocol.ExchangeSH},
		{"bj", protocol.ExchangeBJ},
	}

	targets := make([]target, 0, 6000)
	for _, item := range exchanges {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		codes, err := src.FetchCodes(item.ex)
		if err != nil {
			// One exchange being unreachable must not lose the others.
			continue
		}
		for _, code := range codes {
			if code == nil || !IsStockCode(code.Code, item.name) {
				continue
			}
			targets = append(targets, target{exchange: item.name, code: code.Code, name: code.Name})
		}
	}
	if len(targets) == 0 {
		return res, fmt.Errorf("上游没有返回任何股票代码，请检查通达信连接")
	}

	report := func() {
		if progress == nil {
			return
		}
		progress(SyncProgress{
			Done: res.Processed, Total: len(targets),
			Success: res.Success, Skipped: res.Skipped, Failed: res.Failed,
		})
	}
	report()

	for _, item := range targets {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		res.Processed++

		if !force {
			if exists, _ := store.Exists(item.code); exists && !stale[item.code] {
				res.Skipped++
				if res.Processed%100 == 0 {
					report()
				}
				continue
			}
		}

		fullCode := item.exchange + item.code
		quotes, err := src.GetQuote(fullCode)
		if err != nil {
			res.Failed++
			if res.Processed%100 == 0 {
				report()
			}
			continue
		}
		// Finance may be missing for some boards; the quote alone still yields
		// a usable master row.
		finance, _ := src.FetchFinance(fullCode)

		var quote *protocol.QuoteItem
		if len(quotes) > 0 {
			quote = quotes[0]
		}
		info := BuildFromQuoteAndFinance(item.exchange, item.code, item.name, quote, finance)
		if info == nil || info.MarketCap <= 0 {
			res.Failed++
		} else if err := store.Upsert(*info); err != nil {
			res.Failed++
		} else {
			res.Success++
		}
		if res.Processed%100 == 0 {
			report()
		}
	}
	report()
	return res, nil
}

// IsStockCode reports whether the code is an A-share stock (indexes, funds and
// bonds are excluded) on the given exchange.
func IsStockCode(code string, exchange string) bool {
	if len(code) != 6 {
		return false
	}
	switch code[:3] {
	case "000", "001", "002", "003": // 深交所主板、中小板
		return exchange == "sz"
	case "300", "301": // 深交所创业板
		return exchange == "sz"
	case "600", "601", "603", "605": // 上交所主板
		return exchange == "sh"
	case "688", "689": // 上交所科创板
		return exchange == "sh"
	case "800", "801", "802", "803", "804", "805", "806", "807", "808", "809",
		"810", "811", "812", "813", "814", "815", "816", "817", "818", "819",
		"820", "821", "822", "823", "824", "825", "826", "827", "828", "829",
		"830", "831", "832", "833", "834", "835", "836", "837", "838", "839",
		"870", "871", "872", "873", "874", "875", "876", "877", "878", "879": // 北交所
		return exchange == "bj"
	}
	return false
}
