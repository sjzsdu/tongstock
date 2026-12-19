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

// BlocksPage is 板块: files, blocks, members and ownership.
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
		query := ui.NewSignal("")
		code := ui.NewSignal("")
		revision := ui.NewSignal(0)
		blocks := ui.NewAsync(func() string {
			return fmt.Sprintf("%d|%s|%d|%s", revision.Get(), file(), mode.Get(), query.Peek())
		}, func(ctx context.Context, key string) ([]BlockRow, error) {
			parts := strings.Split(key, "|")
			if len(parts) < 3 || parts[2] != "0" {
				return nil, nil
			}
			return svc.Blocks(parts[1])
		})
		members := ui.NewAsync(func() string {
			return fmt.Sprintf("%d|%s|%d|%s|%s", revision.Get(), file(), mode.Get(), query.Peek(), code.Peek())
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

		ui.Column().Style(shellPageStyle).Children(func() {
			pageHead("板块", refresh)
			formCard("板块文件与查询", "板块文件决定分类口径；成分查询支持模糊名称。", func() {
				ui.Tabs(fileIndex, fileLabels...)
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
					ui.TextInput(query).Placeholder("银行 / 半导体").Label("板块名称")
					ui.TextInput(code).Placeholder("600519").Label("股票代码")
				})
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
					ui.PrimaryButton("列出板块").OnClick(func() { mode.Set(blockModeList); refresh() })
					ui.Button("查询成分股").OnClick(func() { mode.Set(blockModeMembers); refresh() })
					ui.Button("查股票归属").OnClick(func() { mode.Set(blockModeOwnership); refresh() })
				})
			})
			ui.Errored(func(err error, reset func()) {
				ui.Text(err.Error()).Style(shellErrorText)
				ui.Button("重试").OnClick(reset)
			}, func() {
				ui.Loading(func() {
					ui.Text("正在读取板块…").Style(shellMutedText)
				}, func() {
					ui.Show(func() bool { return mode.Get() == blockModeList }, func() {
						ui.Text(func() string {
							return fmt.Sprintf("文件 %s · %d 个板块", file(), len(blocks.Get()))
						}).Style(shellMutedText)
						pageTable(
							[]PageColumn{{"name", "板块"}, {"type", "类型"}, {"count", "成分股数"}, {"example", "示例代码"}},
							func() []PageRow {
								out := make([]PageRow, 0, len(blocks.Get()))
								for _, row := range blocks.Get() {
									out = append(out, pageRow(map[string]string{
										"name": row.Name, "type": fmt.Sprintf("%d", row.Type),
										"count": fmt.Sprintf("%d", row.Count), "example": row.Example,
									}))
								}
								return out
							}, "", nil)
					})
					ui.Show(func() bool { return mode.Get() != blockModeList }, func() {
						pageTable(
							[]PageColumn{{"block", "板块"}, {"code", "代码"}, {"name", "名称"}},
							func() []PageRow {
								out := make([]PageRow, 0, len(members.Get()))
								for _, row := range members.Get() {
									out = append(out, pageRow(map[string]string{
										"block": row.Block, "code": row.Code, "name": row.Name,
									}))
								}
								return out
							}, "", nil)
						ui.Show(func() bool { return len(members.Get()) == 0 }, func() {
							noteCard("没有匹配的板块或股票。")
						})
					})
				})
			})
		})
	}
}
