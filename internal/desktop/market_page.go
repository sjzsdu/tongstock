package desktop

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// MarketService is what the market snapshot page calls.
type MarketService interface {
	MarketSnapshots(ctx context.Context, status string) ([]MarketSnapshotRow, error)
	BuildSnapshot(ctx context.Context, date string) (SnapshotResult, error)
	FreezeSnapshot(ctx context.Context, id string) (SnapshotResult, error)
	BuildFeatures(ctx context.Context, id string) (ActionResult, error)
}

// PageMarket is the read model id of the market snapshot page.
const PageMarket = "market"

// marketPageData turns the snapshots into the page's table.
func marketPageData(rows []MarketSnapshotRow) PageData {
	p := PageData{
		Title: "市场快照",
		Columns: []PageColumn{
			{"date", "日期"}, {"id", "快照 ID"}, {"universe", "股票池"}, {"status", "状态"},
			{"frozen", "冻结"}, {"coverage", "覆盖率"}, {"ready", "就绪/应有"}, {"scan", "可扫描"},
		},
	}
	for _, row := range rows {
		frozen := "否"
		if row.Frozen {
			frozen = "是"
		}
		scan := "否"
		if row.Scannable {
			scan = "是"
		}
		p.Rows = append(p.Rows, pageRow(map[string]string{
			"date": row.Date, "id": row.ID, "universe": row.Universe, "status": row.Status,
			"frozen": frozen, "coverage": fmt.Sprintf("%.2f%%", row.Coverage),
			"ready": fmt.Sprintf("%d/%d", row.Ready, row.Expected), "scan": scan,
		}))
	}
	if len(rows) == 0 {
		p.Note = "还没有市场快照。填日期（留空用最新日线）后点「构建并冻结」。"
	}
	return p
}

// MarketPage is 市场快照: build, freeze, features, list.
func MarketPage(svc MarketService) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		status := ui.NewSignal("")
		rows := ui.NewAsync(func() string { return strconv.Itoa(revision.Get()) + "|" + status.Peek() }, func(ctx context.Context, key string) ([]MarketSnapshotRow, error) {
			_, st, _ := strings.Cut(key, "|")
			return svc.MarketSnapshots(ctx, st)
		})
		date := ui.NewSignal("")
		snapID := ui.NewSignal("")
		message := ui.NewSignal("")
		errText := ui.NewSignal("")
		running := ui.NewSignal(false)
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		follow := func(result SnapshotResult, err error) {
			running.Set(false)
			if err != nil {
				errText.Set(err.Error())
				return
			}
			errText.Set("")
			message.Set(fmt.Sprintf("快照 %s（%s）%s %s", result.ID, result.Date, result.Status, result.Note))
			refresh()
		}
		build := func() {
			running.Set(true)
			errText.Set("")
			message.Set("正在构建快照…")
			c := ui.Current()
			go func() {
				result, err := svc.BuildSnapshot(context.Background(), date.Peek())
				c.Post(func() { follow(result, err) })
			}()
		}
		freeze := func() {
			running.Set(true)
			c := ui.Current()
			go func() {
				result, err := svc.FreezeSnapshot(context.Background(), snapID.Peek())
				c.Post(func() { follow(result, err) })
			}()
		}
		features := func() {
			running.Set(true)
			c := ui.Current()
			go func() {
				result, err := svc.BuildFeatures(context.Background(), snapID.Peek())
				c.Post(func() {
					running.Set(false)
					if err != nil {
						errText.Set(err.Error())
						return
					}
					errText.Set("")
					message.Set(result.Summary)
					refresh()
				})
			}()
		}

		ui.Column().Style(shellPageStyle).Children(func() {
			pageHead("市场快照", refresh)
			formCard("构建 / 冻结 / 特征", "留空日期时用库内最新日线；只有 ready 的快照会被冻结。", func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
					ui.TextInput(date).Placeholder("2026-12-18").Label("日期")
					ui.TextInput(snapID).Placeholder("快照 ID").Label("快照 ID")
					ui.PrimaryButton("构建并冻结").Disabled(func() bool { return running.Get() }).OnClick(build)
					ui.Button("冻结").Disabled(func() bool { return running.Get() }).OnClick(freeze)
					ui.Button("构建特征").Disabled(func() bool { return running.Get() }).OnClick(features)
				})
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
					ui.Text("状态过滤").Style(shellMutedText)
					ui.TextInput(status).Placeholder("ready / blocked（可空）").Label("状态过滤")
				})
				feedbackLine(message, errText)
			})
			ui.Errored(func(err error, reset func()) {
				ui.Text(err.Error()).Style(shellErrorText)
				ui.Button("重试").OnClick(reset)
			}, func() {
				ui.Loading(func() {
					ui.Text("正在读取市场快照…").Style(shellMutedText)
				}, func() {
					pageTable(marketPageData(nil).Columns, func() []PageRow {
						return marketPageData(rows.Get()).Rows
					}, PageMarket, nil)
					ui.Show(func() bool { return len(rows.Get()) == 0 }, func() {
						noteCard(marketPageData(nil).Note)
					})
				})
			})
		})
	}
}
