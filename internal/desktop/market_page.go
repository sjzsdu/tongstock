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

// marketStatusChoices are the states the filter of the page holds: all of
// them, and then the two a snapshot has.
var marketStatusChoices = []string{"", "ready", "blocked"}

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

// MarketPage is 市场快照: build, freeze, features, list. The three writes
// ask first; a chosen row fills the snapshot ID; the coverage is written
// in the color of the state of the snapshot.
func MarketPage(svc MarketService) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		status := ui.NewSignal("")
		rows := ui.NewAsync(func() string {
			return strconv.Itoa(revision.Get()) + "|" + status.Get()
		}, func(ctx context.Context, key string) ([]MarketSnapshotRow, error) {
			_, st, _ := strings.Cut(key, "|")
			return svc.MarketSnapshots(ctx, st)
		})
		date := ui.NewSignal("")
		snapID := ui.NewSignal("")
		chosen := ui.NewSet[string]()
		message := ui.NewSignal("")
		errText := ui.NewSignal("")
		progress := ui.NewSignal("")
		running := ui.NewSignal(false)
		confirmBuild := ui.NewSignal(false)
		confirmFreeze := ui.NewSignal(false)
		confirmFeatures := ui.NewSignal(false)
		meta := ui.NewSignal("")
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		follow := func(result SnapshotResult, err error) {
			running.Set(false)
			progress.Set("")
			if err != nil {
				errText.Set(err.Error())
				return
			}
			errText.Set("")
			message.Set(fmt.Sprintf("快照 %s（%s）%s %s", result.ID, result.Date, result.Status, result.Note))
			refresh()
		}
		build := func() {
			// The goroutine must not read signals: take what the run needs
			// on the window thread, and let it use the copy alone.
			requestedDate := date.Peek()
			running.Set(true)
			progress.Set("正在构建并冻结快照…")
			errText.Set("")
			message.Set("")
			c := ui.Current()
			go func() {
				result, err := svc.BuildSnapshot(context.Background(), requestedDate)
				c.Post(func() { follow(result, err) })
			}()
		}
		freeze := func() {
			requestedID := snapID.Peek()
			running.Set(true)
			progress.Set("正在冻结快照…")
			errText.Set("")
			message.Set("")
			c := ui.Current()
			go func() {
				result, err := svc.FreezeSnapshot(context.Background(), requestedID)
				c.Post(func() { follow(result, err) })
			}()
		}
		features := func() {
			requestedID := snapID.Peek()
			running.Set(true)
			progress.Set("正在构建特征…")
			errText.Set("")
			message.Set("")
			c := ui.Current()
			go func() {
				result, err := svc.BuildFeatures(context.Background(), requestedID)
				c.Post(func() {
					running.Set(false)
					progress.Set("")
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
			PageHeader("市场快照", func() string { return meta.Get() }, func() {
				ui.Button("刷新").OnClick(refresh)
			})
			SectionCard("构建 / 冻结 / 特征", "留空日期时用库内最新日线；只有 ready 的快照会被冻结。", func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
					ui.TextInput(date).Placeholder("2026-12-18").Label("日期")
					ui.TextInput(snapID).Placeholder("快照 ID").Label("快照 ID")
					ui.PrimaryButton("构建并冻结").Disabled(func() bool { return running.Get() }).OnClick(func() {
						confirmBuild.Set(true)
					})
					ui.Button("冻结").Disabled(func() bool { return running.Get() }).OnClick(func() {
						confirmFreeze.Set(true)
					})
					ui.Button("构建特征").Disabled(func() bool { return running.Get() }).OnClick(func() {
						confirmFeatures.Set(true)
					})
				})
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
					ui.Text("状态").Style(shellMutedText)
					ui.SelectNamed(status, marketStatusChoices, func(v string) string {
						if v == "" {
							return "全部"
						}
						return v
					}).Label("状态过滤")
				})
				feedbackLine(message, errText)
				ui.Show(func() bool { return running.Get() }, func() {
					ui.Text(func() string { return progress.Get() }).Style(shellMutedText)
				})
			})
			ui.Errored(func(err error, reset func()) {
				ErrorState(err, reset)
			}, func() {
				ui.Watch(func() string {
					return fmt.Sprintf("共 %d 个快照", len(rows.Get()))
				}, func(v, _ string) { meta.Set(v) })
				ui.Loading(func() {
					LoadingRows(3)
				}, func() {
					DeskTable(DeskTableOptions{
						PageID:  PageMarket,
						Columns: marketPageData(nil).Columns,
						Rows:    func() []PageRow { return marketPageData(rows.Get()).Rows },
						Chosen:  chosen,
						OnChosen: func(row PageRow) {
							if id := row.Cells["id"]; id != "" {
								snapID.Set(id)
							}
						},
						Cell:       marketCell,
						EmptyTitle: "没有市场快照",
						EmptyHint:  func() string { return marketPageData(nil).Note },
					})
				})
			})
			ConfirmDialog(confirmBuild, "构建并冻结市场快照", "将按所填日期（留空为库内最新日线）构建快照并冻结它。", build)
			ConfirmDialog(confirmFreeze, "冻结市场快照", "将冻结所填 ID 的快照；只有 ready 的快照会被冻结。", freeze)
			ConfirmDialog(confirmFeatures, "构建特征", "将基于所填 ID 的快照构建特征。", features)
		})
	}
}

// marketCell is the content of a cell of the 市场快照 table: the coverage
// is a badge in the color of the state of the snapshot — green when it is
// ready, red when it is blocked.
func marketCell(row PageRow, col PageColumn) {
	if col.Key == "coverage" {
		deskBadge(row.Cells["coverage"], row.Cells["status"])
		return
	}
	deskCell(deskRow{row: row}, col, "", nil)
}
