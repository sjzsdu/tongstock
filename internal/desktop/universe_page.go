package desktop

import (
	"context"
	"fmt"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// UniverseService is what the securities master page reads.
type UniverseService interface {
	Universe(query string) (UniverseView, error)
}

// PageUniverse is the read model id of the securities master page.
const PageUniverse = "universe"

// UniversePage is 证券主数据: the local master, searchable.
func UniversePage(svc UniverseService, navigate func(string)) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		query := ui.NewSignal("")
		view := ui.NewAsync(func() string {
			return fmt.Sprintf("%d|%s", revision.Get(), query.Peek())
		}, func(ctx context.Context, key string) (UniverseView, error) {
			_, q, _ := strings.Cut(key, "|")
			return svc.Universe(q)
		})
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		ui.Column().Style(shellPageStyle).Children(func() {
			pageHead("证券主数据", refresh)
			formCard("查询", "按代码或名称过滤；留空显示全部（最多 500 行）。", func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
					ui.TextInput(query).Placeholder("600519 / 茅台").Label("查询")
					ui.PrimaryButton("查询").OnClick(refresh)
				})
			})
			ui.Errored(func(err error, reset func()) {
				ui.Text(err.Error()).Style(shellErrorText)
				ui.Button("重试").OnClick(reset)
			}, func() {
				ui.Loading(func() {
					ui.Text("正在读取证券主数据…").Style(shellMutedText)
				}, func() {
					ui.Text(func() string {
						v := view.Get()
						parts := make([]string, 0, len(v.Exchanges))
						for _, exchange := range []string{"sh", "sz", "bj"} {
							if n, ok := v.Exchanges[exchange]; ok {
								parts = append(parts, fmt.Sprintf("%s %d", exchange, n))
							}
						}
						if len(parts) == 0 {
							for exchange, n := range v.Exchanges {
								parts = append(parts, fmt.Sprintf("%s %d", exchange, n))
							}
						}
						return fmt.Sprintf("共 %d 只 · %s · 当前显示 %d 行",
							v.Total, strings.Join(parts, " / "), len(v.Rows))
					}).Style(shellMutedText)
					pageTable(
						[]PageColumn{
							{"code", "代码"}, {"name", "名称"}, {"exchange", "交易所"},
							{"price", "现价"}, {"change", "涨跌幅"}, {"cap", "流通市值"}, {"updated", "更新"},
						},
						func() []PageRow {
							v := view.Get()
							out := make([]PageRow, 0, len(v.Rows))
							for _, row := range v.Rows {
								out = append(out, pageRow(map[string]string{
									"code": row.Code, "name": row.Name, "exchange": row.Exchange,
									"price":  fmt.Sprintf("%.2f", row.Price),
									"change": fmt.Sprintf("%+.2f%%", row.ChangePct),
									"cap":    fmt.Sprintf("%.2f", row.MarketCap), "updated": row.Updated,
								}))
							}
							return out
						}, PageUniverse, navigate)
					ui.Show(func() bool { return view.Get().Note != "" }, func() {
						ui.Column().Style(shellCardStyle).Children(func() {
							ui.Text(func() string { return view.Get().Note }).Style(shellBodyText)
						})
					})
				})
			})
		})
	}
}
