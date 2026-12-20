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

// BlockRow is one block with its member count.
type BlockRow struct {
	Name    string `json:"name"`
	Type    uint16 `json:"type"`
	Count   int    `json:"count"`
	Example string `json:"example"`
}

// Blocks lists the blocks of one block file. An empty file means the index
// blocks the CLI defaults to.
func (f *Facade) Blocks(file string) ([]BlockRow, error) {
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
	type stat struct {
		typ   uint16
		codes []string
	}
	stats := map[string]*stat{}
	for _, item := range items {
		if item == nil || !validBlockName(item.BlockName) {
			continue
		}
		s, ok := stats[item.BlockName]
		if !ok {
			s = &stat{typ: item.BlockType}
			stats[item.BlockName] = s
		}
		s.codes = append(s.codes, item.StockCode)
	}
	out := make([]BlockRow, 0, len(stats))
	for name, s := range stats {
		example := strings.Join(s.codes, ", ")
		if len(s.codes) > 3 {
			example = strings.Join(s.codes[:3], ", ") + "..."
		}
		out = append(out, BlockRow{Name: name, Type: s.typ, Count: len(s.codes), Example: example})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Count > out[j].Count })
	return out, nil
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

// BlockMemberRow is one member of one block.
type BlockMemberRow struct {
	Block string `json:"block"`
	Code  string `json:"code"`
	Name  string `json:"name"`
}

// BlockMembers lists the members of the blocks whose name contains the
// query, with the names resolved from the local securities master.
func (f *Facade) BlockMembers(file, query string) ([]BlockMemberRow, error) {
	file = strings.TrimSpace(file)
	if file == "" {
		file = "block_zs.dat"
	}
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, fmt.Errorf("请输入板块名称")
	}
	up, err := f.upstream()
	if err != nil {
		return nil, err
	}
	items, err := up.FetchBlock(file)
	if err != nil {
		return nil, fmt.Errorf("获取板块信息失败: %w", err)
	}
	names := f.codeNames()
	var out []BlockMemberRow
	for _, item := range items {
		if item == nil || !validBlockName(item.BlockName) {
			continue
		}
		if !strings.Contains(item.BlockName, query) {
			continue
		}
		out = append(out, BlockMemberRow{
			Block: item.BlockName, Code: item.StockCode, Name: names[item.StockCode],
		})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("未找到板块: %s", query)
	}
	return out, nil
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
			out = append(out, BlockMemberRow{Block: item.BlockName, Code: code})
		}
	}
	return out, nil
}

// codeNames maps the local securities master's codes to names.
func (f *Facade) codeNames() map[string]string {
	if f.stockinfo == nil {
		return nil
	}
	infos, err := f.stockinfo.GetAll()
	if err != nil {
		return nil
	}
	names := make(map[string]string, len(infos))
	for _, info := range infos {
		names[info.Code] = info.Name
	}
	return names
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

// latestFrozenReady returns the newest frozen ready snapshot, the one the
// decision engines run on.
func (f *Facade) latestFrozenReady() (string, error) {
	items, err := f.snapshots.ListMarketSnapshots("", "", "ready")
	if err != nil {
		return "", err
	}
	for _, item := range items {
		if item != nil && item.Frozen {
			return item.ID, nil
		}
	}
	return "", fmt.Errorf("没有 frozen + ready 的市场快照；先构建并冻结快照")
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
