package desktop

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// BlockService is what the block page reads.
type BlockService interface {
	Blocks(file string) ([]BlockRow, error)
	BlockMembers(file, query string) ([]BlockMemberRow, error)
	BlocksOfStock(code string) ([]BlockMemberRow, error)
}

// blockBrowserMode is what the block page shows: the list of blocks, the
// members of a named block, or the blocks of one stock.
const (
	blockModeList = iota
	blockModeMembers
	blockModeOwnership
)

// blockColumns are the columns of the 板块 table. The TDX block record's
// type field is a uniform internal code (2 for nearly every block), so it
// says nothing the file tab does not already say; showing it as a bare "2"
// only confuses. It is left out and example takes the freed width.
var blockColumns = []PageColumn{
	{"name", "板块"}, {"count", "成分股数"}, {"example", "示例代码"},
}

// blockMemberColumns are the columns of the 成分股 table.
var blockMemberColumns = []PageColumn{
	{"block", "板块"}, {"code", "代码"}, {"name", "名称"},
}

// BlocksPage is 板块: files, blocks, members and ownership. A block row
// opens its members, and a member opens the stock it names.
func BlocksPage(svc BlockService) shell.Page {
	return func(string) {
		files := BlockFiles()
		fileLabels := make([]string, 0, len(files))
		fileValues := make([]string, 0, len(files))
		for _, file := range files {
			fileLabels = append(fileLabels, file.Name)
			fileValues = append(fileValues, file.File)
		}
		fileIndex := ui.NewSignal(0)
		file := func() string {
			i := fileIndex.Get()
			if i < 0 || i >= len(fileValues) {
				return fileValues[0]
			}
			return fileValues[i]
		}
		mode := ui.NewSignal(blockModeList)
		queryInput := ui.NewSignal("")
		codeInput := ui.NewSignal("")
		query := ui.NewSignal("")
		code := ui.NewSignal("")
		revision := ui.NewSignal(0)
		meta := ui.NewSignal("")
		blocks := ui.NewAsync(func() string {
			return fmt.Sprintf("%d|%s|%d", revision.Get(), file(), mode.Get())
		}, func(ctx context.Context, key string) ([]BlockRow, error) {
			parts := strings.Split(key, "|")
			if len(parts) < 3 || parts[2] != "0" {
				return nil, nil
			}
			return svc.Blocks(parts[1])
		})
		members := ui.NewAsync(func() string {
			return fmt.Sprintf("%d|%s|%d|%s|%s", revision.Get(), file(), mode.Get(), query.Get(), code.Get())
		}, func(ctx context.Context, key string) ([]BlockMemberRow, error) {
			parts := strings.Split(key, "|")
			if len(parts) < 5 {
				return nil, nil
			}
			switch parts[2] {
			case "1":
				return svc.BlockMembers(parts[1], parts[3])
			case "2":
				return svc.BlocksOfStock(parts[4])
			default:
				return nil, nil
			}
		})
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		// openBlock shows the members of the block whose name it is: a
		// click on a block row is enough to see them.
		openBlock := func(name string) {
			if name == "" {
				return
			}
			query.Set(name)
			mode.Set(blockModeMembers)
			refresh()
		}
		// back returns to the list of blocks.
		back := func() {
			mode.Set(blockModeList)
			refresh()
		}

		// The header stays put while the body scrolls: the member list
		// of a big block is far taller than a short window.
		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			PageHeader("板块", func() string { return meta.Get() }, func() {
				ui.Show(func() bool { return mode.Get() != blockModeList }, func() {
					ui.Button("返回板块列表").OnClick(back)
				})
				ui.Button("刷新").OnClick(refresh)
			})
			ui.ScrollView().Style(style.Of(
				style.Width(style.Fill),
				style.Grow(1),
				style.MinHeight(0),
				style.Gap(16),
			)).Children(func() {
				OfflineBanner(svc)
				SectionCard("板块文件与查询", "板块文件决定分类口径；成分查询支持模糊名称。", func() {
					ui.Tabs(fileIndex, fileLabels...)
					// Input labels are visible text, not Element.Label: mygo's
					// Label is for assistive technology only, so a field that
					// calls Label alone looks unlabelled on screen. Each field
					// grows to share the row, so the hints are readable.
					ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12))).Children(func() {
						blockField("板块名称", "输入板块名，如 银行 / 半导体", queryInput)
						blockField("股票代码", "输入 6 位代码，如 600519", codeInput)
					})
					ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
						ui.PrimaryButton("列出板块").OnClick(func() {
							mode.Set(blockModeList)
							refresh()
						})
						ui.Button("查询成分股").OnClick(func() {
							query.Set(queryInput.Peek())
							mode.Set(blockModeMembers)
							refresh()
						})
						ui.Button("查股票归属").OnClick(func() {
							code.Set(codeInput.Peek())
							mode.Set(blockModeOwnership)
							refresh()
						})
					})
				})
				ui.Errored(func(err error, reset func()) {
					ErrorState(err, reset)
				}, func() {
					ui.Watch(func() string {
						return blockMetaText(mode.Get(), file(), blocks.Get(), members.Get())
					}, func(v, _ string) { meta.Set(v) })
					ui.Loading(func() {
						LoadingRows(3)
					}, func() {
						ui.Column().Style(style.Of(style.Width(style.Fill), style.MinHeight(260))).Children(func() {
							ui.Show(func() bool { return mode.Get() == blockModeList }, func() {
								DeskTable(DeskTableOptions{
									PageID:     PageBlocks,
									Columns:    blockColumns,
									Rows:       func() []PageRow { return blockPageRows(blocks.Get()) },
									DrillKey:   "name",
									OnActivate: func(row PageRow) { openBlock(row.Cells["name"]) },
									FillHeight: true,
									EmptyTitle: "没有板块",
									EmptyHint:  func() string { return "这个板块文件里没有板块；换一个文件看看。" },
								})
							})
							ui.Show(func() bool { return mode.Get() != blockModeList }, func() {
								DeskTable(DeskTableOptions{
									PageID:     PageBlocksMembers,
									Columns:    blockMemberColumns,
									Rows:       func() []PageRow { return blockMemberPageRows(members.Get()) },
									Cell:       blockMemberCell,
									FillHeight: true,
									EmptyTitle: "没有成分股",
									EmptyHint:  func() string { return "没有匹配的板块或股票。" },
								})
							})
						})
					})
				})
			})
		})
	}
}

// blockField is one labelled input of the query card. The label is drawn as
// text so the user can see it, and Placeholder spells out an example value.
// A signal label is kept for assistive technology and for the UI tester.
func blockField(label, hint string, value *ui.Signal[string]) {
	ui.Column().Style(style.Of(style.Grow(1), style.MinWidth(0), style.Gap(4))).Children(func() {
		ui.Text(label).Style(style.Of(
			style.FontSize(shell.FontSizeMuted),
			style.TextColor(shell.TextMuted),
		))
		ui.TextInput(value).Placeholder(hint).Label(label).Style(style.Width(style.Fill))
	})
}

// blockMetaText is what the head of the page says: what it shows now.
func blockMetaText(mode int, file string, blocks []BlockRow, members []BlockMemberRow) string {
	switch mode {
	case blockModeMembers:
		return fmt.Sprintf("文件 %s · 成分股 %d 行", file, len(members))
	case blockModeOwnership:
		return fmt.Sprintf("股票归属 %d 行", len(members))
	default:
		return fmt.Sprintf("文件 %s · %d 个板块", file, len(blocks))
	}
}

// blockPageRows are the rows of the 板块 table.
func blockPageRows(rows []BlockRow) []PageRow {
	out := make([]PageRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, pageRow(map[string]string{
			"name":  row.Name,
			"count": fmt.Sprintf("%d", row.Count), "example": row.Example,
		}))
	}
	return out
}

// blockMemberPageRows are the rows of the 成分股 table.
func blockMemberPageRows(rows []BlockMemberRow) []PageRow {
	out := make([]PageRow, 0, len(rows))
	for _, row := range rows {
		out = append(out, pageRow(map[string]string{
			"block": row.Block, "code": row.Code, "name": row.Name,
		}))
	}
	return out
}

// blockMemberCell is the content of a cell of the 成分股 table: the code of
// a member is a link to the stock it names, so that the row opens it.
func blockMemberCell(row PageRow, col PageColumn) {
	if col.Key == "code" {
		code := row.Cells["code"]
		if code != "" {
			ui.Link(code, shell.StockPath(code))
			return
		}
	}
	deskCell(deskRow{row: row}, col, "", nil)
}
