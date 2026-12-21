package desktop

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/app/stockdata"
	"github.com/sjzsdu/tongstock/pkg/tdx"
	"github.com/sjzsdu/tongstock/pkg/tdx/protocol"
)

// Where a finance snapshot came from. The detail page shows it so a stale
// local read is never mistaken for a fresh upstream read.
const (
	financeSourceSnapshot = "本地快照"
	financeSourceTDX      = "通达信"
)

// FinanceView is what finance <code> prints, as fields.
type FinanceView struct {
	Code            string  `json:"code"`
	ZongGuBen       float64 `json:"zong_gu_ben"`
	LiuTongGuBen    float64 `json:"liu_tong_gu_ben"`
	ZongZiChan      float64 `json:"zong_zi_chan"`
	JingZiChan      float64 `json:"jing_zi_chan"`
	ZhuYingShouRu   float64 `json:"zhu_ying_shou_ru"`
	JingLiRun       float64 `json:"jing_li_run"`
	MeiGuJingZiChan float64 `json:"mei_gu_jing_zi_chan"`
	GuDongRenShu    float64 `json:"gu_dong_ren_shu"`
	UpdatedDate     string  `json:"updated_date"`
	Source          string  `json:"source"`
	DataDate        string  `json:"data_date"`
}

// StockQuote is the quote half of StockDetail. The detail page can use it
// without paying for a finance read it does not show in the overview.
func (f *Facade) StockQuote(ctx context.Context, code string) (StockDetail, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return StockDetail{}, fmt.Errorf("请输入股票代码")
	}
	result, err := f.engine.StockData.Query(ctx, stockdata.DataRequest{Spec: stockdata.QuoteSpec(code), Mode: f.mode})
	if err != nil {
		return StockDetail{}, err
	}
	out := StockDetail{
		Code: code, DataDate: formatTime(result.Metadata.AsOf),
		Freshness: result.Metadata.Freshness, Reason: result.Metadata.Reason,
	}
	if result.Quote != nil {
		out.Name = result.Quote.Name
		out.Code = result.Quote.Code
		out.Price = result.Quote.Price
		out.LastClose = result.Quote.LastClose
		out.Open = result.Quote.Open
		out.High = result.Quote.High
		out.Low = result.Quote.Low
		out.Volume = result.Quote.Volume
		if out.LastClose > 0 {
			out.ChangePct = (out.Price - out.LastClose) / out.LastClose * 100
		}
	}
	kline, err := f.engine.StockData.Query(ctx, stockdata.DataRequest{
		Spec: stockdata.DayKlineSpec(code), Mode: f.mode,
	})
	if err != nil {
		out.KlineError = err.Error()
	} else {
		out.KlineCount = len(kline.Klines)
		if len(kline.Klines) > 0 {
			out.DataDate = formatTime(kline.Klines[len(kline.Klines)-1].Time)
		}
	}
	return out, nil
}

// Finance reads the finance snapshot of one stock. The unified stockdata
// cache wins: a local snapshot answers without touching TDX. Only a cache
// miss falls back to TDX, and the view says which one answered.
func (f *Facade) Finance(code string) (FinanceView, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return FinanceView{}, fmt.Errorf("请输入股票代码")
	}
	result, err := f.engine.StockData.Query(context.Background(), stockdata.DataRequest{
		Spec: stockdata.FinanceSpec(code), Mode: stockdata.CacheOnly,
	})
	if err == nil && result.Finance != nil {
		out := financeViewFromInfo(code, result.Finance)
		out.Source = financeSourceSnapshot
		out.DataDate = formatTime(result.Metadata.AsOf)
		if out.DataDate == "" {
			out.DataDate = out.UpdatedDate
		}
		return out, nil
	}
	snapshotErr := err
	if snapshotErr == nil {
		snapshotErr = fmt.Errorf("本地没有财务快照")
	}
	up, err := f.upstream()
	if err != nil {
		return FinanceView{}, fmt.Errorf("离线模式：财务数据无法读取（仅显示本地缓存）；本地快照：%v；通达信：%w", snapshotErr, err)
	}
	info, err := up.FetchFinance(code)
	if err != nil {
		return FinanceView{}, fmt.Errorf("获取财务数据失败（通达信）：%w", err)
	}
	out := financeViewFromInfo(code, info)
	out.Source = financeSourceTDX
	return out, nil
}

// financeViewFromInfo maps the protocol record both the cache and TDX use
// into the desktop read model.
func financeViewFromInfo(code string, info *protocol.FinanceInfo) FinanceView {
	out := FinanceView{Code: code}
	if info == nil {
		return out
	}
	out.ZongGuBen = info.ZongGuBen
	out.LiuTongGuBen = info.LiuTongGuBen
	out.ZongZiChan = info.ZongZiChan
	out.JingZiChan = info.JingZiChan
	out.ZhuYingShouRu = info.ZhuYingShouRu
	out.JingLiRun = info.JingLiRun
	out.MeiGuJingZiChan = info.MeiGuJingZiChan
	out.GuDongRenShu = info.GuDongRenShu
	if info.UpdatedDate != 0 {
		// TDX gives the update date as YYYYMMDD; older payloads used a
		// unix stamp. Keep both readable.
		if info.UpdatedDate >= 19000101 {
			out.UpdatedDate = fmt.Sprintf("%d-%02d-%02d",
				info.UpdatedDate/10000, info.UpdatedDate/100%100, info.UpdatedDate%100)
		} else {
			out.UpdatedDate = time.Unix(int64(info.UpdatedDate), 0).Format(dateLayout)
		}
	}
	return out
}

// XdxrRow is one dividend / split record.
type XdxrRow struct {
	Date        string  `json:"date"`
	Category    string  `json:"category"`
	FenHong     float64 `json:"fen_hong"`
	SongZhuanGu float64 `json:"song_zhuan_gu"`
	PeiGu       float64 `json:"pei_gu"`
	PeiGuJia    float64 `json:"pei_gu_jia"`
}

// Xdxr reads the dividend / split history of one stock.
func (f *Facade) Xdxr(code string) ([]XdxrRow, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, fmt.Errorf("请输入股票代码")
	}
	up, err := f.upstream()
	if err != nil {
		return nil, err
	}
	items, err := up.FetchXdXr(code)
	if err != nil {
		return nil, fmt.Errorf("获取除权除息数据失败: %w", err)
	}
	out := make([]XdxrRow, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		out = append(out, XdxrRow{
			Date: item.Date.Format(dateLayout), Category: string(item.Category),
			FenHong: float64(item.FenHong), SongZhuanGu: float64(item.SongZhuanGu),
			PeiGu: float64(item.PeiGu), PeiGuJia: float64(item.PeiGuJia),
		})
	}
	return out, nil
}

// CompanyCategory is one entry of the F10 catalogue.
type CompanyCategory struct {
	Name     string `json:"name"`
	Filename string `json:"filename"`
}

// Company lists the F10 catalogue of one stock.
func (f *Facade) Company(code string) ([]CompanyCategory, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, fmt.Errorf("请输入股票代码")
	}
	up, err := f.upstream()
	if err != nil {
		return nil, err
	}
	cats, err := up.FetchCompanyCategory(code)
	if err != nil {
		return nil, fmt.Errorf("获取 F10 目录失败: %w", err)
	}
	out := make([]CompanyCategory, 0, len(cats))
	for _, cat := range cats {
		out = append(out, CompanyCategory{Name: cat.Name, Filename: cat.Filename})
	}
	return out, nil
}

// CompanySectionKind is what one piece of an F10 block is.
type CompanySectionKind int

const (
	// CompanySectionHeader is a heading of the block.
	CompanySectionHeader CompanySectionKind = iota
	// CompanySectionTable is a table of the block.
	CompanySectionTable
	// CompanySectionText is a line of prose.
	CompanySectionText
)

// CompanySection is one piece of an F10 block.
//
// TDX writes F10 as plain text: a table is a run of lines between box
// drawing characters, and a cell too long for its column wraps into the
// line below it. Read as one string, the columns of a table lose their
// alignment and the reader has to tell where one cell ends and the next
// begins — so the block is parsed into sections before the page shows it.
type CompanySection struct {
	// Kind is what the section is.
	Kind CompanySectionKind
	// Title is the heading of a header section.
	Title string
	// Header names the columns of a table. It is empty for a listing of
	// labels and their values, which TDX writes without a header row.
	Header []string
	// Pairs tells that the rows of a table are labels and their values.
	Pairs bool
	// Rows are the rows of a table.
	Rows [][]string
	// Text is the line of a text section.
	Text string
}

// CompanyContentView is one F10 block: the text as it came, and the
// sections it is made of.
type CompanyContentView struct {
	// Text is the block as TDX wrote it.
	Text string
	// Sections are the pieces of the block.
	Sections []CompanySection
}

// CompanyContent reads one F10 block of one stock.
func (f *Facade) CompanyContent(code, block string) (CompanyContentView, error) {
	code = strings.TrimSpace(code)
	block = strings.TrimSpace(block)
	if code == "" {
		return CompanyContentView{}, fmt.Errorf("请输入股票代码")
	}
	if block == "" {
		return CompanyContentView{}, fmt.Errorf("请选择 F10 栏目")
	}
	up, err := f.upstream()
	if err != nil {
		return CompanyContentView{}, err
	}
	content, err := up.FetchCompanyBlock(code, block)
	if err != nil {
		return CompanyContentView{}, fmt.Errorf("获取 F10 内容失败: %w", err)
	}
	return CompanyContentView{Text: content, Sections: companySections(content)}, nil
}

// companySections maps the sections of a block into the read model of
// the page.
func companySections(content string) []CompanySection {
	parsed := tdx.ParseCompanyText(content)
	out := make([]CompanySection, 0, len(parsed))
	for _, section := range parsed {
		item := CompanySection{
			Title: section.Title, Header: section.Header,
			Pairs: section.Pairs, Rows: section.Rows, Text: section.Text,
		}
		switch section.Kind {
		case tdx.CompanySectionHeader:
			item.Kind = CompanySectionHeader
		case tdx.CompanySectionTable:
			item.Kind = CompanySectionTable
		default:
			item.Kind = CompanySectionText
		}
		out = append(out, item)
	}
	return out
}

// AuctionRow is one call-auction print.
type AuctionRow struct {
	Time      string  `json:"time"`
	Price     float64 `json:"price"`
	Match     int64   `json:"match"`
	Unmatched int64   `json:"unmatched"`
	Side      string  `json:"side"`
}

// Auction reads the call-auction prints of one stock.
func (f *Facade) Auction(code string) ([]AuctionRow, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, fmt.Errorf("请输入股票代码")
	}
	up, err := f.upstream()
	if err != nil {
		return nil, fmt.Errorf("离线模式无法读取集合竞价（通达信不可用）：%w", err)
	}
	resp, err := up.GetCallAuction(code)
	if err != nil {
		return nil, fmt.Errorf("获取集合竞价数据失败（通达信）：%w", err)
	}
	out := make([]AuctionRow, 0, len(resp.List))
	for _, item := range resp.List {
		if item == nil {
			continue
		}
		side := "买"
		if item.Flag < 0 {
			side = "卖"
		}
		out = append(out, AuctionRow{
			Time: item.Time.Format("15:04:05"), Price: item.Price,
			Match: item.Match, Unmatched: item.Unmatched, Side: side,
		})
	}
	return out, nil
}
