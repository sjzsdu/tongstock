package desktop

// The read models of the pages that were the CLI's per-stock and market
// commands: finance / xdxr / company / news / indicator / auction / block,
// plus the securities master, the market snapshots and the ops gates. Every
// method delegates to the same service the CLI calls; nothing is recomputed
// here beyond turning the domain structs into rows a list page can show.

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/pkg/stockinfo"
)

// blockFiles are the block files the CLI's `block` command knows.
var blockFiles = []struct {
	File string
	Name string
	Desc string
}{
	{"block.dat", "综合板块", "综合分类"},
	{"block_zs.dat", "指数板块", "主要指数成分股"},
	{"block_fg.dat", "行业板块", "行业分类"},
	{"block_gn.dat", "概念板块", "概念主题"},
}

// BlockFile is one selectable block file.
type BlockFile struct {
	File string `json:"file"`
	Name string `json:"name"`
	Desc string `json:"desc"`
}

// BlockFiles lists the block files.
func BlockFiles() []BlockFile {
	out := make([]BlockFile, 0, len(blockFiles))
	for _, item := range blockFiles {
		out = append(out, BlockFile{File: item.File, Name: item.Name, Desc: item.Desc})
	}
	return out
}

// BlockSummary is one block in the list page: its members plus the
// aggregates computed from the local securities master (market cap,
// advance/decline counts, leading gainer).
type BlockSummary struct {
	Name         string  `json:"name"`
	File         string  `json:"file"`
	Count        int     `json:"count"`
	LiuCap       float64 `json:"liu_cap"`    // 流通市值合计（亿元）
	TotalCap     float64 `json:"total_cap"`  // 总市值合计（亿元）
	Up           int     `json:"up"`         // 上涨家数
	Down         int     `json:"down"`       // 下跌家数
	Flat         int     `json:"flat"`       // 平盘家数
	NoQuote      int     `json:"no_quote"`   // 无行情家数
	AvgChange    float64 `json:"avg_change"` // 平均涨跌幅（%，仅计有行情者）
	LeaderCode   string  `json:"leader_code"`
	LeaderName   string  `json:"leader_name"`
	LeaderChange float64 `json:"leader_change"`
}

// BlockSummaries lists the blocks of one block file, each with the
// aggregates the local master supports. Blocks without a local master
// still list with their member count; the market figures read as zero.
func (f *Facade) BlockSummaries(file string) ([]BlockSummary, error) {
	groups, err := f.blockGroups(file)
	if err != nil {
		return nil, err
	}
	infos := f.stockInfoMap()
	out := make([]BlockSummary, 0, len(groups))
	for name, codes := range groups {
		out = append(out, summarizeBlock(name, file, codes, infos))
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].LiuCap != out[j].LiuCap {
			return out[i].LiuCap > out[j].LiuCap
		}
		return out[i].Count > out[j].Count
	})
	return out, nil
}

// BlockMember is one member of a block, with the figures the local master
// holds. A figure the master does not carry stays at zero; the page writes
// a dash instead of a zero.
type BlockMember struct {
	Code      string  `json:"code"`
	Name      string  `json:"name"`
	Exchange  string  `json:"exchange"`
	Price     float64 `json:"price"`
	ChangePct float64 `json:"change_pct"`
	LiuCap    float64 `json:"liu_cap"`
	TotalCap  float64 `json:"total_cap"`
	ST        bool    `json:"st"`
}

// BlockDetail is the read model of the block detail page: the members with
// their quotes, plus the aggregates the page lays out as distribution cards.
type BlockDetail struct {
	File      string         `json:"file"`
	FileName  string         `json:"file_name"`
	Desc      string         `json:"desc"`
	Name      string         `json:"name"`
	Count     int            `json:"count"`
	LiuCap    float64        `json:"liu_cap"`
	TotalCap  float64        `json:"total_cap"`
	Up        int            `json:"up"`
	Down      int            `json:"down"`
	Flat      int            `json:"flat"`
	NoQuote   int            `json:"no_quote"`
	AvgChange float64        `json:"avg_change"`
	Exchanges map[string]int `json:"exchanges"`
	BigCap    int            `json:"big_cap"`   // ≥500 亿
	MidCap    int            `json:"mid_cap"`   // 100–500 亿
	SmallCap  int            `json:"small_cap"` // <100 亿
	NoCap     int            `json:"no_cap"`    // 市值缺失
	Members   []BlockMember  `json:"members"`
}

// BlockDetail reads one block by name: its members with master figures and
// the aggregates. A name that matches exactly wins; otherwise the first
// block whose name contains the query is used, so a fuzzy entry still opens.
func (f *Facade) BlockDetail(file, name string) (BlockDetail, error) {
	groups, err := f.blockGroups(file)
	if err != nil {
		return BlockDetail{}, err
	}
	name = strings.TrimSpace(name)
	codes, ok := groups[name]
	if !ok {
		for group, list := range groups {
			if strings.Contains(group, name) {
				name, codes, ok = group, list, true
				break
			}
		}
	}
	if !ok {
		return BlockDetail{}, fmt.Errorf("未找到板块: %s", name)
	}
	infos := f.stockInfoMap()
	summary := summarizeBlock(name, file, codes, infos)
	detail := BlockDetail{
		File: file, FileName: blockFileName(file), Desc: blockFileDesc(file),
		Name: summary.Name, Count: summary.Count,
		LiuCap: summary.LiuCap, TotalCap: summary.TotalCap,
		Up: summary.Up, Down: summary.Down, Flat: summary.Flat, NoQuote: summary.NoQuote,
		AvgChange: summary.AvgChange,
		Exchanges: map[string]int{},
	}
	for _, code := range codes {
		member := BlockMember{Code: code, Name: code}
		if info, hit := infos[code]; hit {
			member.Name = info.Name
			member.Exchange = info.Exchange
			member.Price = info.Price
			member.ChangePct = info.ChangePct
			member.LiuCap = info.MarketCap
			member.TotalCap = info.TotalMarketCap
			member.ST = info.StFlag != 0
			detail.Exchanges[info.Exchange]++
			switch {
			case info.MarketCap >= 500:
				detail.BigCap++
			case info.MarketCap >= 100:
				detail.MidCap++
			case info.MarketCap > 0:
				detail.SmallCap++
			default:
				detail.NoCap++
			}
		} else {
			detail.NoCap++
		}
		detail.Members = append(detail.Members, member)
	}
	sort.Slice(detail.Members, func(i, j int) bool {
		// A member with a larger market cap comes first; those without
		// a figure fall to the end, ordered by code.
		if detail.Members[i].LiuCap != detail.Members[j].LiuCap {
			return detail.Members[i].LiuCap > detail.Members[j].LiuCap
		}
		return detail.Members[i].Code < detail.Members[j].Code
	})
	return detail, nil
}

// BlockChoice is one selectable block (a name within one block file).
type BlockChoice struct {
	File     string `json:"file"`
	FileName string `json:"file_name"`
	Name     string `json:"name"`
}

// SearchBlocks returns the blocks whose name matches the query, across every
// block file. An empty query returns every block. The result is sorted by
// file name and then block name, so the caller can show one flat list.
func (f *Facade) SearchBlocks(query string) ([]BlockChoice, error) {
	query = strings.TrimSpace(query)
	var out []BlockChoice
	for _, bf := range BlockFiles() {
		groups, err := f.blockGroups(bf.File)
		if err != nil {
			continue
		}
		for name := range groups {
			if query != "" && !strings.Contains(name, query) && !strings.Contains(bf.Name, query) {
				continue
			}
			out = append(out, BlockChoice{File: bf.File, FileName: bf.Name, Name: name})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].FileName != out[j].FileName {
			return out[i].FileName < out[j].FileName
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// blockGroups reads one block file and groups its stock codes by block name.
func (f *Facade) blockGroups(file string) (map[string][]string, error) {
	file = strings.TrimSpace(file)
	if file == "" {
		file = "block_zs.dat"
	}
	up, err := f.upstream()
	if err != nil {
		return nil, err
	}
	items, err := up.FetchBlock(file)
	if err != nil {
		return nil, fmt.Errorf("获取板块信息失败: %w", err)
	}
	groups := map[string][]string{}
	for _, item := range items {
		if item == nil || !validBlockName(item.BlockName) {
			continue
		}
		groups[item.BlockName] = append(groups[item.BlockName], item.StockCode)
	}
	return groups, nil
}

// summarizeBlock aggregates one block's codes against the local master.
func summarizeBlock(name, file string, codes []string, infos map[string]stockinfo.StockInfo) BlockSummary {
	sum := BlockSummary{Name: name, File: file, Count: len(codes)}
	changeTotal := 0.0
	quoted := 0
	for _, code := range codes {
		info, hit := infos[code]
		if !hit {
			sum.NoQuote++
			continue
		}
		sum.LiuCap += info.MarketCap
		sum.TotalCap += info.TotalMarketCap
		hasQuote := info.Price > 0 || info.ChangePct != 0
		switch {
		case !hasQuote:
			sum.NoQuote++
		case info.ChangePct > 0:
			sum.Up++
		case info.ChangePct < 0:
			sum.Down++
		default:
			sum.Flat++
		}
		if hasQuote {
			changeTotal += info.ChangePct
			quoted++
			if info.ChangePct > sum.LeaderChange || sum.LeaderCode == "" {
				sum.LeaderCode, sum.LeaderName, sum.LeaderChange = code, info.Name, info.ChangePct
			}
		}
	}
	if quoted > 0 {
		sum.AvgChange = changeTotal / float64(quoted)
	}
	return sum
}

// blockFileName / blockFileDesc resolve the display name and the one-line
// description of a block file, "" when the file is unknown.
func blockFileName(file string) string {
	for _, item := range blockFiles {
		if item.File == file {
			return item.Name
		}
	}
	return file
}

func blockFileDesc(file string) string {
	for _, item := range blockFiles {
		if item.File == file {
			return item.Desc
		}
	}
	return ""
}

// validBlockName drops the numeric and blank names the block files carry.
func validBlockName(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	if _, err := strconv.Atoi(name); err == nil {
		return false
	}
	return true
}

// BlockMemberRow is one membership: a block and the stock it holds. The
// File names the block file (口径) the membership came from; it is empty
// where the caller does not need it.
type BlockMemberRow struct {
	Block string `json:"block"`
	Code  string `json:"code"`
	Name  string `json:"name"`
	File  string `json:"file"`
}

// BlocksOfStock lists the blocks one stock belongs to, across all block
// files — the CLI's `block show --code`.
func (f *Facade) BlocksOfStock(code string) ([]BlockMemberRow, error) {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil, fmt.Errorf("请输入股票代码")
	}
	up, err := f.upstream()
	if err != nil {
		return nil, err
	}
	names := f.codeNames()
	var out []BlockMemberRow
	for _, file := range blockFiles {
		items, err := up.FetchBlock(file.File)
		if err != nil {
			continue
		}
		for _, item := range items {
			if item == nil || item.StockCode != code {
				continue
			}
			out = append(out, BlockMemberRow{
				Block: item.BlockName, Code: code, Name: names[code], File: file.File,
			})
		}
	}
	return out, nil
}

// codeNames maps the local securities master's codes to names.
func (f *Facade) codeNames() map[string]string {
	names := make(map[string]string)
	for code, info := range f.stockInfoMap() {
		names[code] = info.Name
	}
	return names
}

// stockInfoMap maps the local master's codes to the full info record; nil
// when the master is unavailable or reads empty.
func (f *Facade) stockInfoMap() map[string]stockinfo.StockInfo {
	if f.stockinfo == nil {
		return nil
	}
	infos, err := f.stockinfo.GetAll()
	if err != nil {
		return nil
	}
	out := make(map[string]stockinfo.StockInfo, len(infos))
	for _, info := range infos {
		out[info.Code] = info
	}
	return out
}

// MarketSnapshotRow is one row of the market snapshot list.
type MarketSnapshotRow struct {
	ID        string  `json:"id"`
	Date      string  `json:"date"`
	Universe  string  `json:"universe"`
	Status    string  `json:"status"`
	Frozen    bool    `json:"frozen"`
	Coverage  float64 `json:"coverage"`
	Ready     int     `json:"ready"`
	Expected  int     `json:"expected"`
	Scannable bool    `json:"scannable"`
	Reason    string  `json:"reason"`
}

// MarketSnapshots lists the market snapshots, newest first.
func (f *Facade) MarketSnapshots(ctx context.Context, status string) ([]MarketSnapshotRow, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	items, err := f.snapshots.ListMarketSnapshots("", "", strings.TrimSpace(status))
	if err != nil {
		return nil, fmt.Errorf("读取市场快照失败: %w", err)
	}
	out := make([]MarketSnapshotRow, 0, len(items))
	for _, item := range items {
		if item == nil {
			continue
		}
		out = append(out, MarketSnapshotRow{
			ID: item.ID, Date: item.SnapshotDate, Universe: item.Universe.Name,
			Status: item.Status, Frozen: item.Frozen,
			Coverage: item.CoveragePct * 100, Ready: item.ReadyKlineCodes,
			Expected: item.ExpectedKlineCodes, Scannable: item.IsReady(),
			Reason: item.ReadinessReason,
		})
	}
	return out, nil
}

// UniverseRow is one security of the local master.
type UniverseRow struct {
	Code      string  `json:"code"`
	Name      string  `json:"name"`
	Exchange  string  `json:"exchange"`
	Price     float64 `json:"price"`
	ChangePct float64 `json:"change_pct"`
	MarketCap float64 `json:"market_cap"`
	Updated   string  `json:"updated"`
}

// UniverseView is the securities master page's read model.
type UniverseView struct {
	// Total is how many securities the master holds.
	Total int `json:"total"`
	// Exchanges is how many securities of the master each exchange has.
	Exchanges map[string]int `json:"exchanges"`
	// Matched is how many securities the filter matched, before the cap.
	Matched int `json:"matched"`
	// Rows are the securities the page shows.
	Rows []UniverseRow `json:"rows"`
	// Note is what the page tells about what it shows.
	Note string `json:"note"`
}

// universeRows caps what one read returns. The filter runs before the
// cap, so a list the user narrowed is never cut short by it, and the
// whole market still fits in one read.
const universeRows = 20000

// Universe lists the securities master, filtered by the exchange and by
// a code or name query.
//
// The exchange and the query are applied while the master is read: the
// master holds every market, and a filter that came after the rows were
// cut would leave every market but the first one empty.
func (f *Facade) Universe(query, exchange string) (UniverseView, error) {
	if f.stockinfo == nil {
		return UniverseView{}, fmt.Errorf("证券主数据不可用")
	}
	infos, err := f.stockinfo.GetAll()
	if err != nil {
		return UniverseView{}, fmt.Errorf("读取证券主数据失败: %w", err)
	}
	query = strings.TrimSpace(query)
	exchange = strings.TrimSpace(exchange)
	out := UniverseView{Total: len(infos), Exchanges: map[string]int{}}
	for _, info := range infos {
		out.Exchanges[info.Exchange]++
		if exchange != "" && info.Exchange != exchange {
			continue
		}
		if query != "" && !strings.Contains(info.Code, query) && !strings.Contains(info.Name, query) {
			continue
		}
		out.Matched++
		if len(out.Rows) >= universeRows {
			continue
		}
		row := UniverseRow{
			Code: info.Code, Name: info.Name, Exchange: info.Exchange,
			Price: info.Price, ChangePct: info.ChangePct, MarketCap: info.MarketCap,
		}
		if info.UpdatedAt > 0 {
			row.Updated = time.Unix(info.UpdatedAt, 0).Format(dateLayout)
		}
		out.Rows = append(out.Rows, row)
	}
	out.Note = universeNote(out, query, exchange)
	return out, nil
}

// universeNote is what the page tells about what it shows: that the
// master is empty, that the filter matched nothing — and why — or that
// the cap cut the list short.
func universeNote(v UniverseView, query, exchange string) string {
	switch {
	case v.Total == 0:
		return "证券主数据为空。回 今日决策 点「一键初始化」，或在同步卡片里执行证券主数据同步。"
	case v.Matched == 0 && exchange != "" && v.Exchanges[exchange] == 0:
		return fmt.Sprintf("本地主数据里还没有%s的证券：同步时没有取到该交易所的代码。", universeExchangeName(exchange))
	case v.Matched == 0 && query != "":
		return fmt.Sprintf("没有匹配 %q 的证券。", query)
	case v.Matched == 0:
		return "没有匹配的证券。"
	case v.Matched > len(v.Rows):
		return fmt.Sprintf("共匹配 %d 只，已显示前 %d 行；用代码或名称缩小范围。", v.Matched, len(v.Rows))
	}
	return ""
}
