package desktop

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// BlockService is what the block page reads: the list of blocks with their
// aggregates, the detail of one block, and the blocks one stock belongs to.
type BlockService interface {
	BlockSummaries(file string) ([]BlockSummary, error)
	BlockDetail(file, name string) (BlockDetail, error)
	BlocksOfStock(code string) ([]BlockMemberRow, error)
}

// blockView is what the page shows: the list of blocks, the detail of one
// block, or the blocks one chosen stock belongs to.
const (
	blockViewList = iota
	blockViewDetail
	blockViewOwned
)

// blockListColumns are the columns of the 板块 list table.
var blockListColumns = []PageColumn{
	{"name", "板块"}, {"count", "成分股"},
	{"liu", "流通市值（亿）"}, {"total", "总市值（亿）"},
	{"avg", "平均涨跌"}, {"ud", "上涨 / 下跌"},
	{"leader", "领涨股"},
}

// blockMemberColumns are the columns of the 成分股 table in the detail page.
var blockMemberColumns = []PageColumn{
	{"code", "代码"}, {"name", "名称"}, {"exchange", "交易所"},
	{"price", "现价"}, {"change", "涨跌幅"},
	{"liu", "流通市值（亿）"}, {"total", "总市值（亿）"},
}

// blockOwnedColumns are the columns of the 归属 table in the stock lookup.
var blockOwnedColumns = []PageColumn{
	{"block", "板块"}, {"file", "口径"}, {"code", "代码"},
}

// blockSearchDebounce waits for the last keystroke before the list reads the
// master again: typing fast reads it once, not once per key.
const blockSearchDebounce = 150 * time.Millisecond

// blockListKey is what the list read is keyed by: the revision, the block
// file in force, and the search query.
type blockListKey struct {
	revision int
	file     string
	query    string
}

// blockDetailKey is what the detail read is keyed by.
type blockDetailKey struct {
	revision int
	file     string
	name     string
}

// BlocksPage is 板块: browse blocks by category, open a block for its
// members and distribution, or look up the blocks one stock belongs to. A
// block row opens its detail; a member row opens the stock it names.
func BlocksPage(svc BlockService, navigate func(string)) shell.Page {
	return func(string) {
		files := BlockFiles()
		fileLabels := make([]string, 0, len(files))
		fileValues := make([]string, 0, len(files))
		for _, file := range files {
			fileLabels = append(fileLabels, file.Name)
			fileValues = append(fileValues, file.File)
		}
		fileIndex := ui.NewSignal(0)
		view := ui.NewSignal(blockViewList)
		revision := ui.NewSignal(0)

		typed := ui.NewSignal("")
		query := ui.NewSignal("")
		detailName := ui.NewSignal("")
		ownedTyped := ui.NewSignal("")
		ownedCode := ui.NewSignal("")
		meta := ui.NewSignal("")

		currentFile := func() string {
			i := fileIndex.Get()
			if i < 0 || i >= len(fileValues) {
				return fileValues[0]
			}
			return fileValues[i]
		}

		summaries := ui.NewAsync(func() blockListKey {
			return blockListKey{revision.Get(), currentFile(), query.Get()}
		}, func(ctx context.Context, key blockListKey) ([]BlockSummary, error) {
			return svc.BlockSummaries(key.file)
		})

		detail := ui.NewAsync(func() blockDetailKey {
			return blockDetailKey{revision.Get(), currentFile(), detailName.Get()}
		}, func(ctx context.Context, key blockDetailKey) (BlockDetail, error) {
			if key.name == "" {
				return BlockDetail{}, nil
			}
			return svc.BlockDetail(key.file, key.name)
		})

		owned := ui.NewAsync(func() string {
			return fmt.Sprintf("%d|%s", revision.Get(), ownedCode.Get())
		}, func(ctx context.Context, key string) ([]BlockMemberRow, error) {
			parts := strings.Split(key, "|")
			if len(parts) < 2 || parts[1] == "" {
				return nil, nil
			}
			return svc.BlocksOfStock(parts[1])
		})

		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		// openDetail shows the detail of the block whose name it is.
		openDetail := func(name, file string) {
			if strings.TrimSpace(name) == "" {
				return
			}
			detailName.Set(name)
			if file != "" {
				for i, v := range fileValues {
					if v == file {
						fileIndex.Set(i)
						break
					}
				}
			}
			view.Set(blockViewDetail)
			refresh()
		}
		// backToList returns to the block list.
		backToList := func() {
			view.Set(blockViewList)
			refresh()
		}
		// openOwned switches to the stock lookup view.
		openOwned := func() {
			ownedCode.Set(strings.TrimSpace(ownedTyped.Peek()))
			view.Set(blockViewOwned)
			refresh()
		}

		// The list searches as the user types: the watcher waits for the
		// last key before the read runs.
		ctx := currentContext()
		var timer *time.Timer
		schedule := func(value string) {
			if timer != nil {
				timer.Stop()
			}
			value = strings.TrimSpace(value)
			if value == "" {
				if query.Peek() != "" {
					query.Set("")
				}
				return
			}
			timer = time.AfterFunc(blockSearchDebounce, func() {
				if ctx == nil {
					query.Set(value)
					return
				}
				ctx.Post(func() { query.Set(value) })
			})
		}

		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			PageHeader("板块", func() string { return meta.Get() }, func() {
				ui.Show(func() bool { return view.Get() != blockViewList }, func() {
					ui.Button("返回板块列表").OnClick(backToList)
				})
				ui.Button("刷新").Tooltip("重新读取板块归属与本地主数据统计。").OnClick(refresh)
			})
			ui.Column().Style(style.Of(
				style.Width(style.Fill),
				style.Grow(1),
				style.MinHeight(0),
				style.Gap(16),
			)).Children(func() {
				OfflineBanner(svc)

				// ---- list view -------------------------------------------------
				ui.Show(func() bool { return view.Get() == blockViewList }, func() {
					SectionCardTip("浏览板块",
						"按口径浏览板块；列表统计来自本地证券主数据（市值、涨跌幅、领涨股）。"+
							"点击一行查看板块详情与成分股分布；点击领涨股可直达个股。",
						func() {
							ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
								ui.Tabs(fileIndex, fileLabels...)
								ui.SearchField(typed).
									Placeholder("板块名称，如 银行 / 半导体 / 锂电池").
									OnSubmit(func() { query.Set(strings.TrimSpace(typed.Peek())) }).
									Label("搜索板块").
									Style(style.Grow(1), style.MinWidth(200))
								ui.Button("查股票归属").
									Tooltip("输入股票代码，查看它属于哪些板块。").
									OnClick(func() { view.Set(blockViewOwned) })
							})
						})

					ui.Watch(func() string { return typed.Get() }, func(value, _ string) { schedule(value) })

					ui.Errored(func(err error, reset func()) { ErrorState(err, reset) }, func() {
						ui.Watch(func() string {
							return blockListMeta(currentFile(), query.Get(), summaries.Get())
						}, func(v, _ string) { meta.Set(v) })
						ui.Loading(func() { LoadingRows(3) }, func() {
							summaryRows := func() []PageRow { return blockSummaryRows(summaries.Get(), query.Get()) }
							summaryActivate := func(row PageRow) { openDetail(row.Cells["name"], row.Cells["file"]) }
							DeskTable(DeskTableOptions{
								PageID:     PageBlockList,
								Columns:    blockListColumns,
								Rows:       summaryRows,
								DrillKey:   "name",
								OnActivate: summaryActivate,
								Cell:       blockSummaryCell(summaryActivate),
								FillHeight: true,
								EmptyTitle: "没有板块",
								EmptyHint: func() string {
									return "这个口径下没有板块；换一个口径，或检查板块数据是否已同步。"
								},
							})
						})
					})
				})

				// ---- detail view ----------------------------------------------
				ui.Show(func() bool { return view.Get() == blockViewDetail }, func() {
					ui.Errored(func(err error, reset func()) { ErrorState(err, reset) }, func() {
						ui.Watch(func() string {
							d := detail.Get()
							return fmt.Sprintf("%s · %s · 成分股 %d 只", d.FileName, d.Desc, d.Count)
						}, func(v, _ string) { meta.Set(v) })
						ui.Loading(func() { LoadingRows(3) }, func() {
							getDetail := detail.Get
							// The cards and distribution rebuild when the detail
							// lands: their figures are formatted once, so the
							// reactive boundary re-runs them on the async change.
							ui.Dynamic(func() {
								blockDetailCards(getDetail)
								blockDistributionCard(getDetail)
								blockDetailNote(getDetail)
							})
							ui.Column().Style(style.Of(
								style.Width(style.Fill),
								style.Grow(1),
								style.MinHeight(260),
							)).Children(func() {
								DeskTable(DeskTableOptions{
									PageID:     PageBlocksMembers,
									Columns:    blockMemberColumns,
									Rows:       func() []PageRow { return blockMemberRows(getDetail().Members) },
									OnActivate: func(row PageRow) { openStock(navigate, row.Cells["code"]) },
									FillHeight: true,
									EmptyTitle: "没有成分股",
									EmptyHint:  func() string { return "这个板块下没有读到成分股。" },
								})
							})
						})
					})
				})

				// ---- ownership lookup view -------------------------------------
				ui.Show(func() bool { return view.Get() == blockViewOwned }, func() {
					SectionCard("查股票归属", "输入 6 位股票代码，查看它在各口径下归属的板块；点击板块可进入其详情。", func() {
						ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
							ui.SearchField(ownedTyped).
								Placeholder("输入 6 位代码，如 600519").
								OnSubmit(openOwned).
								Label("股票代码").
								Style(style.Grow(1), style.MinWidth(200))
							ui.PrimaryButton("查询").OnClick(openOwned)
						})
					})
					ui.Errored(func(err error, reset func()) { ErrorState(err, reset) }, func() {
						ui.Loading(func() { LoadingRows(3) }, func() {
							ui.Watch(func() string { return fmt.Sprintf("归属 %d 个板块", len(owned.Get())) }, func(v, _ string) { meta.Set(v) })
							ui.Column().Style(style.Of(
								style.Width(style.Fill),
								style.Grow(1),
								style.MinHeight(260),
							)).Children(func() {
								DeskTable(DeskTableOptions{
									PageID:  PageBlocksMembers,
									Columns: blockOwnedColumns,
									Rows:    func() []PageRow { return blockOwnedRows(owned.Get()) },
									Cell: func(row PageRow, col PageColumn) {
										if col.Key == "block" {
											name := row.Cells["block"]
											if name != "" {
												ui.Text(name).Style(style.Of(
													style.FontSize(shell.FontBody),
													style.TextColor(shell.Text),
													style.Cursor(style.CursorPointer),
												)).OnClick(func() { openDetail(name, row.Cells["fileRaw"]) })
												return
											}
										}
										deskCell(deskRow{row: row}, col, "", nil)
									},
									FillHeight: true,
									EmptyTitle: "没有归属板块",
									EmptyHint: func() string {
										if ownedCode.Get() == "" {
											return "输入股票代码后查询归属。"
										}
										return fmt.Sprintf("本地主数据或板块归属中没有 %s 的记录。", ownedCode.Get())
									},
								})
							})
						})
					})
				})
			})
		})
	}
}

// ---- list rows ------------------------------------------------------------

// blockSummaryRows are the rows of the list table, filtered by the query the
// user typed: a match on the block name or on a leader code.
func blockSummaryRows(rows []BlockSummary, query string) []PageRow {
	query = strings.TrimSpace(query)
	out := make([]PageRow, 0, len(rows))
	for _, s := range rows {
		if query != "" && !strings.Contains(s.Name, query) && !strings.Contains(s.LeaderCode, query) {
			continue
		}
		leaderName, leaderChange := "—", ""
		if s.LeaderCode != "" {
			leaderName = s.LeaderName
			leaderChange = formatChange(s.LeaderChange, true)
		}
		out = append(out, pageRow(map[string]string{
			"name":         s.Name,
			"file":         s.File,
			"count":        fmt.Sprintf("%d", s.Count),
			"liu":          formatCap(s.LiuCap),
			"total":        formatCap(s.TotalCap),
			"avg":          formatChange(s.AvgChange, s.Up+s.Down+s.Flat > 0),
			"ud":           fmt.Sprintf("%d / %d", s.Up, s.Down),
			"leader":       leaderName,
			"leaderCode":   s.LeaderCode,
			"leaderName":   leaderName,
			"leaderChange": leaderChange,
		}))
	}
	return out
}

// blockSummaryCell renders the leader cell: the leader name links to the
// stock it names, the change rides beside it in the movement colour. Other
// cells keep the row's drill-down to the block detail.
func blockSummaryCell(activate func(PageRow)) func(PageRow, PageColumn) {
	return func(row PageRow, col PageColumn) {
		if col.Key == "leader" {
			leaderCode := row.Cells["leaderCode"]
			if leaderCode != "" {
				ui.Row().Style(style.Of(style.Gap(6), style.Align(style.Center))).Children(func() {
					ui.Link(row.Cells["leaderName"], shell.StockPath(leaderCode))
					ui.Text(row.Cells["leaderChange"]).Style(style.Of(
						style.FontSize(shell.FontBody),
						style.Font(monoFont),
						style.TextColor(deskChangeColor(row.Cells["leaderChange"])),
					))
				})
				return
			}
			ui.Text("—").Style(shellMutedText)
			return
		}
		deskCell(deskRow{row: row}, col, "name", activate)
	}
}

// ---- detail rows ----------------------------------------------------------

// blockMemberRows are the rows of the detail member table.
func blockMemberRows(members []BlockMember) []PageRow {
	out := make([]PageRow, 0, len(members))
	for _, m := range members {
		price, change := "—", "—"
		hasQuote := m.Price > 0 || m.ChangePct != 0
		if m.Price > 0 {
			price = fmt.Sprintf("%.2f", m.Price)
		}
		if hasQuote {
			change = formatChange(m.ChangePct, true)
		}
		out = append(out, pageRow(map[string]string{
			"code":     m.Code,
			"name":     memberName(m),
			"exchange": universeExchangeName(m.Exchange),
			"price":    price,
			"change":   change,
			"liu":      formatCap(m.LiuCap),
			"total":    formatCap(m.TotalCap),
		}))
	}
	return out
}

// memberName writes the ST mark beside the name when the master flags it.
func memberName(m BlockMember) string {
	if m.ST {
		return m.Name + "（ST）"
	}
	return m.Name
}

// blockOwnedRows are the rows of the stock lookup table. file holds the
// display name of the 口径; fileRaw keeps the original block file for the
// drill-back to the detail, which matches by file name.
func blockOwnedRows(rows []BlockMemberRow) []PageRow {
	out := make([]PageRow, 0, len(rows))
	for _, r := range rows {
		out = append(out, pageRow(map[string]string{
			"block":   r.Block,
			"file":    blockFileName(r.File),
			"fileRaw": r.File,
			"code":    r.Code,
		}))
	}
	return out
}

// ---- detail cards ---------------------------------------------------------

// blockDetailCards lays the overview tiles of the detail page out in a
// wrapping row: member count, market caps, average change, advance/decline.
func blockDetailCards(get func() BlockDetail) {
	d := get()
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Wrap(true))).Children(func() {
		StatTile("成分股", fmt.Sprintf("%d 只", d.Count), nil)
		StatTile("流通市值合计", formatCap(d.LiuCap), nil)
		StatTile("总市值合计", formatCap(d.TotalCap), nil)
		StatTile("平均涨跌", formatChange(d.AvgChange, d.Up+d.Down+d.Flat > 0), func() string { return changeTone(d.AvgChange) })
		StatTile("上涨 / 下跌", fmt.Sprintf("%d / %d", d.Up, d.Down), nil)
	})
}

// blockDistributionCard lays the three distributions the master supports:
// exchange, market-cap band and advance/decline. Each row is a labelled
// bar whose share of the whole it fills, with the count at the end.
func blockDistributionCard(get func() BlockDetail) {
	d := get()
	SectionCard("成分股分布", "", func() {
		total := d.Count
		distBar("交易所", "上海", d.Exchanges["sh"], total, shell.PriceUp)
		distBar("交易所", "深圳", d.Exchanges["sz"], total, shell.PriceUp)
		distBar("交易所", "北交所", d.Exchanges["bj"], total, shell.PriceUp)

		distBar("市值", "大盘 ≥500 亿", d.BigCap, total, shell.StatusOK)
		distBar("市值", "中盘 100–500 亿", d.MidCap, total, shell.PriceUp)
		distBar("市值", "小盘 <100 亿", d.SmallCap, total, shell.PriceDown)
		if d.NoCap > 0 {
			distBar("市值", "市值缺失", d.NoCap, total, shell.TextMuted)
		}

		distBar("涨跌", "上涨", d.Up, total, shell.PriceUp)
		distBar("涨跌", "下跌", d.Down, total, shell.PriceDown)
		distBar("涨跌", "平盘", d.Flat, total, shell.PriceFlat)
		if d.NoQuote > 0 {
			distBar("涨跌", "无行情", d.NoQuote, total, shell.TextMuted)
		}
	})
}

// distBar is one row of a distribution: a group label, a share bar and the
// member count. The bar fills its share of the track; an empty group still
// draws the track so the rows line up.
func distBar(group, label string, count, total int, color style.Color) {
	share := float32(0)
	if total > 0 {
		share = float32(count) / float32(total)
	}
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
		ui.Text(label).Style(style.Of(
			style.FontSize(shell.FontBody),
			style.TextColor(shell.Text),
			style.MinWidth(110),
		))
		ui.Row().Style(style.Of(style.Grow(1), style.Height(6), style.Radius(3), style.Background(shell.Border))).Children(func() {
			if count > 0 {
				ui.Row().Style(style.Of(
					style.Width(style.Percent(share*100)),
					style.Height(style.Fill),
					style.Radius(3),
					style.Background(color),
				))
			}
		})
		ui.Text(fmt.Sprintf("%d 家", count)).Style(style.Of(
			style.FontSize(shell.FontBody),
			style.TextColor(shell.TextMuted),
			style.Font(monoFont),
			style.MinWidth(56),
			style.Justify(style.End),
		))
	})
}

// blockDetailNote is the line under the member table: where the block comes
// from and what the missing figures mean.
func blockDetailNote(get func() BlockDetail) {
	d := get()
	if d.Name == "" {
		return
	}
	noteCard(fmt.Sprintf("口径：%s（%s）。成分股归属来自本地板块文件；市值与行情来自本地证券主数据，缺失项以「—」显示，不记为 0。",
		d.FileName, d.Desc))
}

// ---- formatting ------------------------------------------------------------

// formatCap writes a market cap in 亿元, or a dash when the master has none.
func formatCap(v float64) string {
	if v <= 0 {
		return "—"
	}
	return fmt.Sprintf("%.2f", v)
}

// formatChange writes a percent change with its sign, or a dash without a
// quote.
func formatChange(v float64, hasQuote bool) string {
	if !hasQuote {
		return "—"
	}
	return fmt.Sprintf("%+.2f%%", v)
}

// changeTone maps an average change to the tile tone the colour helper knows.
// A decline keeps the neutral colour: the blocked tone is a warning red,
// which the A-share reading reserves for rises, not falls.
func changeTone(v float64) string {
	if v > 0 {
		return "ok"
	}
	return ""
}

// blockListMeta is the head line of the list: how many blocks and members the
// filter shows.
func blockListMeta(file, query string, rows []BlockSummary) string {
	blocks := len(rows)
	members := 0
	for _, r := range rows {
		members += r.Count
	}
	parts := []string{fmt.Sprintf("%s · %d 个板块 · %d 只成分股", blockFileName(file), blocks, members)}
	if strings.TrimSpace(query) != "" {
		parts = append(parts, fmt.Sprintf("筛选 %q", query))
	}
	return strings.Join(parts, " · ")
}
