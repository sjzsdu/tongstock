package desktop

import (
	"fmt"
	"strings"
	"time"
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
}

// Finance reads the finance snapshot of one stock.
func (f *Facade) Finance(code string) (FinanceView, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return FinanceView{}, fmt.Errorf("请输入股票代码")
	}
	up, err := f.upstream()
	if err != nil {
		return FinanceView{}, err
	}
	info, err := up.FetchFinance(code)
	if err != nil {
		return FinanceView{}, fmt.Errorf("获取财务数据失败: %w", err)
	}
	out := FinanceView{
		Code: code, ZongGuBen: info.ZongGuBen, LiuTongGuBen: info.LiuTongGuBen,
		ZongZiChan: info.ZongZiChan, JingZiChan: info.JingZiChan,
		ZhuYingShouRu: info.ZhuYingShouRu, JingLiRun: info.JingLiRun,
		MeiGuJingZiChan: info.MeiGuJingZiChan, GuDongRenShu: info.GuDongRenShu,
	}
	if info.UpdatedDate != 0 {
		// TDX gives the update date as YYYYMMDD; older payloads used a unix
		// stamp. Keep both readable.
		if info.UpdatedDate >= 19000101 {
			out.UpdatedDate = fmt.Sprintf("%d-%02d-%02d",
				info.UpdatedDate/10000, info.UpdatedDate/100%100, info.UpdatedDate%100)
		} else {
			out.UpdatedDate = time.Unix(int64(info.UpdatedDate), 0).Format(dateLayout)
		}
	}
	return out, nil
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

// CompanyContent reads one F10 block of one stock.
func (f *Facade) CompanyContent(code, block string) (string, error) {
	code = strings.TrimSpace(code)
	block = strings.TrimSpace(block)
	if code == "" {
		return "", fmt.Errorf("请输入股票代码")
	}
	if block == "" {
		return "", fmt.Errorf("请选择 F10 栏目")
	}
	up, err := f.upstream()
	if err != nil {
		return "", err
	}
	content, err := up.FetchCompanyBlock(code, block)
	if err != nil {
		return "", fmt.Errorf("获取 F10 内容失败: %w", err)
	}
	return content, nil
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
		return nil, err
	}
	resp, err := up.GetCallAuction(code)
	if err != nil {
		return nil, fmt.Errorf("获取集合竞价数据失败: %w", err)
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
