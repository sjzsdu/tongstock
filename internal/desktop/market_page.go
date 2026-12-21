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

// marketStatusChoices are the states a snapshot really takes, as the kernel
// writes them, plus the empty choice that lists them all. "blocked" is not
// one of them: it was the page's own word for a state the kernel never
// stores, so filtering by it found nothing.
var marketStatusChoices = []string{"", "ready", "partial", "failed", "building"}

// marketStatusLabel is the Chinese name of one choice of the status filter.
func marketStatusLabel(status string) string {
	if status == "" {
		return "全部"
	}
	label, _ := deskSnapshotStatus(status)
	return label
}

// marketReasonLimit is how many characters of the reason the column keeps;
// the whole text stays on hover.
const marketReasonLimit = 40

// marketTruncate cuts text to limit characters, marking the cut.
func marketTruncate(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}

// marketIntroLines are what the page says a snapshot is and who makes it:
// the sync builds it, so the page is a place to check, not a daily step.
var marketIntroLines = []string{
	"快照是选股和持仓判断的输入：每次同步完日线，系统会自动按最新交易日构建、封存并算好特征，日常不需要来这里。",
	"「可用（ready）」= 数据覆盖达标，可以跑选股和决策；「封存（frozen）」= 数据不可再改，用于复盘；「可扫描」= 既封存又可用。",
	"这个页面留给排查：状态不是「可用」时，看「未就绪原因」，通常是某些股票缺当日日线。",
}

// marketHelpLines are what the help dialog says each button does and needs.
var marketHelpLines = []string{
	"构建：仅在补算历史某天或排查后重试时用；按所填日期（留空用库内最新日线）生成新快照。",
	"封存：把快照锁住，此后不可再改，只能用于复盘；只有「可用」且未封存的快照能封存。",
	"构建特征：在快照上算特征值；只有「已封存且可用」的快照能构建。同步生成的快照已自动完成。",
}

// marketPageData turns the snapshots into the page's table.
func marketPageData(rows []MarketSnapshotRow) PageData {
	p := PageData{
		Title: "市场快照",
		Columns: []PageColumn{
			{"date", "日期"}, {"id", "快照 ID"}, {"universe", "股票池"}, {"status", "状态"},
			{"seal", "封存/可扫描"}, {"coverage", "覆盖率"}, {"ready", "就绪/应有"},
			{"reason", "未就绪原因"},
		},
	}
	for _, row := range rows {
		p.Rows = append(p.Rows, pageRow(map[string]string{
			"date": row.Date, "id": row.ID, "universe": row.Universe,
			// The state stays the raw enum of the kernel: the cell draws it
			// in Chinese, and the order of the column stays the kernel's.
			"status": row.Status,
			// One column says both flags: sealed, and scannable — which is
			// sealed and ready at once.
			"seal":      deskBoolLabel(row.Frozen) + " / " + deskBoolLabel(row.Scannable),
			"coverage":  fmt.Sprintf("%.2f%%", row.Coverage),
			"ready":     fmt.Sprintf("%d/%d", row.Ready, row.Expected),
			"reason":    row.Reason,
			"sealed":    deskBoolLabel(row.Frozen),
			"scannable": deskBoolLabel(row.Scannable),
		}))
	}
	if len(rows) == 0 {
		p.Note = "还没有市场快照——同步日线后会自动生成；也可以填日期手动构建。"
	}
	return p
}

// marketSnapshotByID is the row of the list with the ID, when it has one.
func marketSnapshotByID(rows []MarketSnapshotRow, id string) (MarketSnapshotRow, bool) {
	for _, row := range rows {
		if row.ID == id {
			return row, true
		}
	}
	return MarketSnapshotRow{}, false
}

// marketToneColor is the colour a value of the tone is written in.
func marketToneColor(tone string) style.Color {
	switch tone {
	case deskToneOK:
		return shell.StatusOK
	case deskToneAttention:
		return shell.StatusAttention
	case deskToneBlocked:
		return shell.StatusBlocked
	default:
		return shell.TextMuted
	}
}

// marketBadge is a short value written as a badge, in the colour of its
// tone: the state of a snapshot, and the coverage that goes with it.
func marketBadge(text, tone string) {
	ui.Text(text).Style(style.Of(
		style.FontSize(shell.FontBody),
		style.TextColor(marketToneColor(tone)),
		style.Background(shell.Surface),
		style.Radius(shell.Radius6),
		style.Padding(shell.Space4, shell.Space8),
	))
}

// marketIntroCard is the card that says what a snapshot is, so that a user
// can read the states without guessing.
func marketIntroCard() {
	SectionCard("这是什么？", "", func() {
		for _, line := range marketIntroLines {
			ui.Text(line).Style(shellBodyText)
		}
	})
}

// marketHelpDialog explains the three actions and what each of them needs.
func marketHelpDialog(open *ui.Signal[bool]) {
	ui.Dialog(open, func(ui.Element) {
		ui.Text("构建与封存说明").Style(shellSectionTitle)
		for _, line := range marketHelpLines {
			ui.Text(line).Style(shellBodyText)
		}
		ui.Row().Style(style.Of(style.Gap(shell.Space8), style.Justify(style.End))).Children(func() {
			ui.Button("知道了").OnClick(func() { open.Set(false) })
		})
	})
}

// MarketPage is 市场快照: build, seal, features, list. The page keeps its
// header and scrolls its body; the three writes ask first, and each button
// that has a precondition is disabled and says why while it does not hold.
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
		showHelp := ui.NewSignal(false)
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
			message.Set(fmt.Sprintf("快照 %s（%s）%s %s", result.ID, result.Date, deskSnapshotStatusLabel(result.Status), result.Note))
			refresh()
		}
		build := func() {
			// The goroutine must not read signals: take what the run needs
			// on the window thread, and let it use the copy alone.
			requestedDate := date.Peek()
			running.Set(true)
			progress.Set("正在构建并封存快照…")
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
			progress.Set("正在封存快照…")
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
		copyID := func() {
			id := strings.TrimSpace(snapID.Get())
			if id == "" {
				return
			}
			ui.Current().Clipboard().SetText(id)
			errText.Set("")
			message.Set("已复制快照 ID：" + id)
		}
		// freezeReason is "" when the chosen snapshot may be sealed: a
		// snapshot is sealed once, and only while it is ready.
		freezeReason := func() string {
			id := strings.TrimSpace(snapID.Get())
			if id == "" {
				return "先在下方列表选中一行"
			}
			row, ok := marketSnapshotByID(rows.Get(), id)
			if !ok {
				return "当前列表里没有这个快照 ID，先选中一行"
			}
			if row.Frozen {
				return "该快照已封存，不能再封存"
			}
			if row.Status != "ready" {
				label, _ := deskSnapshotStatus(row.Status)
				return "只有「可用」的快照能封存，当前是「" + label + "」"
			}
			return ""
		}
		// featuresReason is "" when the chosen snapshot may build features:
		// it must be sealed and ready.
		featuresReason := func() string {
			id := strings.TrimSpace(snapID.Get())
			if id == "" {
				return "先在下方列表选中一行"
			}
			row, ok := marketSnapshotByID(rows.Get(), id)
			if !ok {
				return "当前列表里没有这个快照 ID，先选中一行"
			}
			if row.Status != "ready" {
				label, _ := deskSnapshotStatus(row.Status)
				return "只有「可用」的快照能构建特征，当前是「" + label + "」"
			}
			if !row.Frozen {
				return "先封存该快照，再构建特征"
			}
			return ""
		}

		// The page fills the window, so that the header stays and the
		// body under it is the only thing that scrolls.
		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			PageHeader("市场快照", func() string { return meta.Get() }, func() {
				ui.Button("刷新").OnClick(refresh)
			})
			// The header stays; only the body scrolls, so the page has a
			// way down to its last row in a short window.
			ui.ScrollView().Style(style.Of(
				style.Width(style.Fill),
				style.Grow(1),
				style.MinHeight(0),
				style.Gap(shell.Space12),
			)).Children(func() {
				marketIntroCard()
				ui.Errored(func(err error, reset func()) {
					ErrorState(err, reset)
				}, func() {
					ui.Loading(func() {
						LoadingRows(3)
					}, func() {
						SectionCard("手动构建 / 封存 / 特征", "同步日线后这些步骤会自动完成；下面的按钮只用于补算历史日期或排查后重试。", func() {
							ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8), style.Wrap(true), style.Align(style.Center))).Children(func() {
								ui.TextInput(date).Placeholder("2026-12-18").Label("日期")
								ui.TextInput(snapID).Placeholder("快照 ID").Label("快照 ID")
								ui.PrimaryButton("构建新快照并封存").Disabled(func() bool { return running.Get() }).OnClick(func() {
									confirmBuild.Set(true)
								})
								ui.Button("查看说明").OnClick(func() { showHelp.Set(true) })
							})
							ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8), style.Wrap(true), style.Align(style.Center))).Children(func() {
								ui.Button("封存").Disabled(func() bool {
									return running.Get() || freezeReason() != ""
								}).OnClick(func() { confirmFreeze.Set(true) })
								ui.Button("构建特征").Disabled(func() bool {
									return running.Get() || featuresReason() != ""
								}).OnClick(func() { confirmFeatures.Set(true) })
								ui.Show(func() bool { return strings.TrimSpace(snapID.Get()) != "" }, func() {
									ui.Button("复制快照 ID").OnClick(copyID)
								})
							})
							// Why a disabled action is disabled: the line under
							// the buttons names the missing condition.
							ui.Show(func() bool { return freezeReason() != "" }, func() {
								ui.Text(func() string { return "封存不可用：" + freezeReason() }).Style(shellMutedText)
							})
							ui.Show(func() bool { return featuresReason() != "" }, func() {
								ui.Text(func() string { return "构建特征不可用：" + featuresReason() }).Style(shellMutedText)
							})
							ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8), style.Align(style.Center))).Children(func() {
								ui.Text("状态").Style(shellMutedText)
								ui.SelectNamed(status, marketStatusChoices, marketStatusLabel).Label("状态过滤")
							})
							feedbackLine(message, errText)
							ui.Show(func() bool { return running.Get() }, func() {
								ui.Text(func() string { return progress.Get() }).Style(shellMutedText)
							})
						})
						ui.Watch(func() string {
							return fmt.Sprintf("共 %d 个快照", len(rows.Get()))
						}, func(v, _ string) { meta.Set(v) })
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
			})
			ConfirmDialog(confirmBuild, "构建新快照并封存", "将按所填日期（留空为库内最新日线）构建快照并封存它。", build)
			ConfirmDialog(confirmFreeze, "封存市场快照", "将封存所填 ID 的快照，此后数据不可再改；只有「可用」的快照会被封存。", freeze)
			ConfirmDialog(confirmFeatures, "构建特征", "将基于所填 ID 的快照构建特征；只有「已封存且可用」的快照能做。", features)
			marketHelpDialog(showHelp)
		})
	}
}

// marketCell is the content of a cell of the 市场快照 table: the state in
// Chinese and in the colour of its tone, the coverage in the same tone, the
// two flags of the seal, and the reason a snapshot is not ready — cut to
// fit, with the whole of it on hover.
func marketCell(row PageRow, col PageColumn) {
	switch col.Key {
	case "status":
		label, tone := deskSnapshotStatus(row.Cells["status"])
		marketBadge(label, tone)
		return
	case "coverage":
		_, tone := deskSnapshotStatus(row.Cells["status"])
		marketBadge(row.Cells["coverage"], tone)
		return
	case "seal":
		ui.Text(row.Cells["seal"]).
			Style(deskCellStyle("seal", row.Cells["seal"])).
			Tooltip("封存 " + row.Cells["sealed"] + " · 可扫描 " + row.Cells["scan"])
		return
	case "reason":
		full := strings.TrimSpace(row.Cells["reason"])
		if full == "" {
			ui.Text("—").Style(style.Of(
				style.FontSize(shell.FontBody),
				style.TextColor(shell.TextMuted),
			))
			return
		}
		ui.Text(marketTruncate(full, marketReasonLimit)).
			Style(deskCellStyle("reason", full)).
			Tooltip(full)
		return
	}
	deskCell(deskRow{row: row}, col, "", nil)
}
