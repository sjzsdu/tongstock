package desktop

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/adapter/stockpoolrepo"
	"github.com/sjzsdu/tongstock/pkg/stockinfo"
)

// PoolMember is one stock that matches the conditions of a pool at read
// time, with the figures the local securities master holds.
type PoolMember struct {
	Code         string  `json:"code"`
	Name         string  `json:"name"`
	Exchange     string  `json:"exchange"`
	Price        float64 `json:"price"`
	ChangePct    float64 `json:"change_pct"`
	TurnoverRate float64 `json:"turnover_rate"`
	MarketCap    float64 `json:"market_cap"`
	ST           bool    `json:"st"`
}

// PoolDetail is the read model of the stock pool detail page: the pool, its
// stored conditions, and the stocks they match against the current local
// securities master. The members are computed on every read, so a sync of
// the master changes the list without editing the pool.
type PoolDetail struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Description string       `json:"description"`
	BlockFile   string       `json:"block_file"`
	BlockName   string       `json:"block_name"`
	UpdatedAt   time.Time    `json:"updated_at"`
	FiltersJSON string       `json:"filters_json"`
	Count       int          `json:"count"`
	LiuCap      float64      `json:"liu_cap"` // 流通市值合计（亿元）
	Up          int          `json:"up"`
	Down        int          `json:"down"`
	Flat        int          `json:"flat"`
	NoQuote     int          `json:"no_quote"`
	AvgChange   float64      `json:"avg_change"` // 平均涨跌幅（%，仅计有行情者）
	Members     []PoolMember `json:"members"`
}

// PoolDetail reads one pool by ID: its conditions and the stocks they match
// against the local securities master. An error says the pool was not found.
func (f *Facade) PoolDetail(id string) (PoolDetail, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return PoolDetail{}, fmt.Errorf("缺少股票池 ID")
	}
	pool, err := f.pools.GetByID(id)
	if err != nil {
		return PoolDetail{}, fmt.Errorf("未找到股票池 %s: %w", id, err)
	}
	detail := PoolDetail{
		ID: pool.ID, Name: pool.Name, Description: pool.Description,
		BlockFile: pool.BlockFile, BlockName: pool.BlockName,
		UpdatedAt: pool.UpdatedAt, FiltersJSON: "[]",
	}
	if raw, err := json.Marshal(pool.Filters); err == nil && len(pool.Filters) > 0 {
		detail.FiltersJSON = string(raw)
	}
	var infos []stockinfo.StockInfo
	if f.stockinfo != nil {
		infos, err = f.stockinfo.GetAll()
		if err != nil {
			return PoolDetail{}, fmt.Errorf("读取证券主数据失败: %w", err)
		}
	}
	if pool.BlockFile != "" && pool.BlockName != "" {
		if groups, gerr := f.blockGroups(pool.BlockFile); gerr == nil {
			if codes, ok := groups[pool.BlockName]; ok {
				allowed := make(map[string]bool, len(codes))
				for _, c := range codes {
					allowed[c] = true
				}
				filtered := infos[:0]
				for _, info := range infos {
					if allowed[info.Code] {
						filtered = append(filtered, info)
					}
				}
				infos = filtered
			}
		}
	}
	if f.engine != nil && f.engine.Storage != nil {
		stockpoolrepo.ApplyPricePositions(f.engine.Storage, infos, stockpoolrepo.PricePositionDaysFromFilters(pool.Filters)...)
	}
	matched := stockpoolrepo.FilterInfos(infos, pool.Filters)
	changeTotal := 0.0
	quoted := 0
	for _, info := range matched {
		member := PoolMember{
			Code: info.Code, Name: info.Name, Exchange: info.Exchange,
			Price: info.Price, ChangePct: info.ChangePct,
			TurnoverRate: info.TurnoverRate, MarketCap: info.MarketCap,
			ST: info.StFlag != 0,
		}
		detail.Members = append(detail.Members, member)
		detail.LiuCap += info.MarketCap
		hasQuote := info.Price > 0 || info.ChangePct != 0
		switch {
		case !hasQuote:
			detail.NoQuote++
		case info.ChangePct > 0:
			detail.Up++
		case info.ChangePct < 0:
			detail.Down++
		default:
			detail.Flat++
		}
		if hasQuote {
			changeTotal += info.ChangePct
			quoted++
		}
	}
	if quoted > 0 {
		detail.AvgChange = changeTotal / float64(quoted)
	}
	sort.Slice(detail.Members, func(i, j int) bool {
		// A member with a larger market cap comes first; those without
		// a figure fall to the end, ordered by code.
		if detail.Members[i].MarketCap != detail.Members[j].MarketCap {
			return detail.Members[i].MarketCap > detail.Members[j].MarketCap
		}
		return detail.Members[i].Code < detail.Members[j].Code
	})
	detail.Count = len(detail.Members)
	return detail, nil
}
