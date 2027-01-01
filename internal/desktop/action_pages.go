package desktop

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// ActionService is what the decision pages call besides reading their list:
// the two one-shot runs of the daily chain and the method seed.
type ActionService interface {
	ListPageService
	RunSelection(ctx context.Context) (ActionResult, error)
	RunPositionDecision(ctx context.Context) (ActionResult, error)
	SeedMethods() (<-chan SyncProgress, error)
}

// MountActionPages mounts the two pages whose list is driven by an action:
// 信号筛选 (run selection) and 我的选股方法 (load the built-in methods). They
// replace the read-only list pages mounted before. The detail page of one
// method is mounted here too: 查看详情 and a click on a row both go there.
func MountActionPages(sh *shell.Shell, svc ActionService) {
	sh.Register(shell.RouteSelection, SelectionPageWithNavigate(svc, sh.Navigate))
	sh.Register(shell.RouteMethods, MethodsPageWithNavigate(svc, sh.Navigate))
	sh.Register(shell.RouteMethodDetail, MethodDetailPage(svc, sh.Navigate))
}

// actionCard is the card above a list: the button that runs one action and
// the line that says what it is doing. Its explanation shows behind the "!"
// beside the title.
func actionCard(title, hint, button string, running *ui.Signal[bool], result *ui.Signal[string], run func()) {
	ui.Column().Style(shellCardStyle).Children(func() {
		cardTitleRow(title, hint, nil)
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center))).Children(func() {
			ui.PrimaryButton(func() string {
				if running.Get() {
					return "运行中…"
				}
				return button
			}).Disabled(func() bool { return running.Get() }).OnClick(run)
		})
		ui.Show(func() bool { return result.Get() != "" }, func() {
			ui.Text(func() string { return result.Get() }).Style(shellMutedText)
		})
	})
}

// selectionCell is the content of a cell of the table of 选股结果: the
// state of the run that produced the row, in Chinese and in the colour
// of its tone, and the action of the candidate (hold, watch, reduce,
// exit) as a badge in the colour of that action. The other cells keep
// the click that opens the stock of the row.
func selectionCell(navigate func(string)) func(PageRow, PageColumn) {
	return func(row PageRow, col PageColumn) {
		switch col.Key {
		case "status":
			label, tone := deskSelectionStatus(row.Cells["status"])
			actionBadge(label, tone)
			return
		case "action":
			actionBadge(deskCandidateActionLabel(row.Cells["action"]), deskCandidateActionTone(row.Cells["action"]))
			return
		}
		deskCell(deskRow{row: row}, col, "code", func(r PageRow) {
			openStock(navigate, r.Cells["code"])
		})
	}
}

// signalScreenCell is the content of a cell of the code screen: the close
// price is coloured by its rise or fall against the previous close (red
// for up, green for down, as the Chinese market reads it); the other
// cells keep the click that opens the stock of the row.
func signalScreenCell(navigate func(string)) func(PageRow, PageColumn) {
	return func(row PageRow, col PageColumn) {
		if col.Key == "close" {
			value := row.Cells["close"]
			cell := ui.Text(value)
			if code := row.Cells["code"]; code != "" && navigate != nil {
				cell.OnClick(func() { openStock(navigate, code) })
				cell.Style(style.Cursor(style.CursorPointer))
			}
			color := shell.PriceFlat
			if prev := strings.TrimSpace(row.Cells["_prev"]); prev != "" && prev != "—" {
				if number, ok := parseCellNumber(value); ok {
					if p, ok2 := parseCellNumber(prev); ok2 {
						switch {
						case number > p:
							color = shell.PriceUp
						case number < p:
							color = shell.PriceDown
						}
					}
				}
			}
			cell.Style(style.Of(
				style.FontSize(shell.FontBody),
				style.TextColor(color),
				style.Font(monoFont),
			))
			return
		}
		deskCell(deskRow{row: row}, col, "code", func(r PageRow) {
			openStock(navigate, r.Cells["code"])
		})
	}
}

// ScreenAddService is the write path of the 信号筛选 results: add the
// codes of one screen to the newest trading day's 每日复盘 record or to
// 自选股. *Facade implements it.
type ScreenAddService interface {
	AddHitsToReview(ctx context.Context, codes []string, note string) (ScreenAddResult, error)
	AddHitsToWatchlist(ctx context.Context, codes []string, note string) (ScreenAddResult, error)
}

// screenAddMessageColor is the colour of the line under the results of a
// screen: a failure is red, a result or a progress line is muted.
func screenAddMessageColor(message string) style.Color {
	if strings.HasPrefix(message, "添加失败") {
		return shell.StatusBlocked
	}
	return shell.TextMuted
}

// selectionResultsCard is the card of 选股结果: the candidates of the
// newest run, with the day they come from, a button that copies their
// codes, a button that adds them to 每日复盘 and 自选股, and a click on a
// row that opens the stock. The card reads its data inside its own error
// and loading boundaries, so a failed read shows the retry instead of an
// empty table.
func selectionResultsCard(data *ui.Async[PageData], navigate func(string), addSvc ScreenAddService) {
	adding := ui.NewSignal(false)
	addResult := ui.NewSignal("")
	addCandidates := func(target addTarget) {
		if adding.Peek() || addSvc == nil {
			return
		}
		codes := make([]string, 0, len(data.Get().Rows))
		for _, r := range data.Get().Rows {
			if code := r.Cells["code"]; code != "" {
				codes = append(codes, code)
			}
		}
		if len(codes) == 0 {
			return
		}
		// The source is known here: the candidates come from the newest
		// full-market selection run.
		note := "全市场选股"
		if d := data.Get().DataDate; d != "" {
			note = "全市场选股（" + d + "）"
		}
		adding.Set(true)
		switch target {
		case addToReview:
			addResult.Set("正在添加到复盘…")
		case addToWatchlist:
			addResult.Set("正在添加到自选…")
		}
		c := currentContext()
		go func() {
			var out ScreenAddResult
			var err error
			switch target {
			case addToReview:
				out, err = addSvc.AddHitsToReview(context.Background(), codes, note)
			case addToWatchlist:
				out, err = addSvc.AddHitsToWatchlist(context.Background(), codes, note)
			}
			post := func() {
				adding.Set(false)
				if err != nil {
					addResult.Set("添加失败：" + err.Error())
					return
				}
				addResult.Set(out.Message)
			}
			if c != nil {
				c.Post(post)
			} else {
				post()
			}
		}()
	}
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Errored(func(err error, reset func()) {
			ErrorState(err, reset)
		}, func() {
			ui.Loading(func() {
				LoadingRows(3)
			}, func() {
				ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8), style.Align(style.Center), style.Wrap(true))).Children(func() {
					ui.Text("选股结果").Style(shellSectionTitle)
					ui.Show(func() bool { return data.Get().DataDate != "" }, func() {
						ui.Text(func() string { return "行情日 " + data.Get().DataDate }).Style(shellMutedText)
					})
					ui.Spacer()
					ui.Button("复制候选代码").Disabled(func() bool { return len(data.Get().Rows) == 0 }).OnClick(func() {
						codes := make([]string, 0, len(data.Get().Rows))
						for _, r := range data.Get().Rows {
							if code := r.Cells["code"]; code != "" {
								codes = append(codes, code)
							}
						}
						ui.Current().Clipboard().SetText(strings.Join(codes, ","))
					})
					if addSvc != nil {
						ui.PrimaryButton("加复盘").
							Disabled(func() bool { return adding.Get() || len(data.Get().Rows) == 0 }).
							OnClick(func() { addCandidates(addToReview) })
						ui.PrimaryButton("加自选").
							Disabled(func() bool { return adding.Get() || len(data.Get().Rows) == 0 }).
							OnClick(func() { addCandidates(addToWatchlist) })
					}
				})
				ui.Show(func() bool { return addResult.Get() != "" }, func() {
					ui.Text(func() string { return addResult.Get() }).Style(style.Of(
						style.FontSize(shell.FontBody),
						style.TextColor(func() style.Color { return screenAddMessageColor(addResult.Get()) }),
					))
				})
				deskTableArea(func() {
					deskTableOf(data, DeskTableOptions{
						PageID:     PageSelection,
						Rows:       func() []PageRow { return data.Get().Rows },
						Cell:       selectionCell(navigate),
						EmptyTitle: "没有候选",
						EmptyHint:  func() string { return selectionEmptyHint(data) },
					})
				})
			})
		})
	})
}

// selectionEmptyHint is what the table of the results says when it is
// empty: the note of the read model, which says that no candidate is a
// conclusion and not a failure.
func selectionEmptyHint(data *ui.Async[PageData]) string {
	d := data.Get()
	if len(d.Rows) == 0 {
		return d.Note
	}
	return ""
}

// ScreenService is the batch signal screen the 信号筛选 page offers when the
// service supports it.
type ScreenService interface {
	Screen(ctx context.Context, codes []string, period, kind string) ([]ScreenRow, error)
	// ScreenMulti screens the codes by several signals at once: the
	// stocks that satisfy every one of them.
	ScreenMulti(ctx context.Context, codes []string, period string, kinds []string) ([]ScreenRow, error)
}

// SelectionPage is 信号筛选: run the selection on the newest frozen snapshot,
// then show the candidates of the newest run.
func SelectionPage(svc ActionService) shell.Page {
	return SelectionPageWithNavigate(svc, nil)
}

// SelectionPageWithNavigate is 信号筛选 with the way to open the detail page
// of one stock or one method. The page holds two jobs that read differently,
// and each is a tab of its own under the fixed header:
//
//   - 按代码筛选: check the codes the user typed by the technical signals
//     they picked. It never scans the whole market, and it is the tab the
//     page opens on when the service supports it.
//   - 全市场选股: run the selection on the newest frozen snapshot, read the
//     candidates of the newest run, and see the methods that took part; a
//     method name opens the page of that method.
//
// Each tab scrolls on its own, so a short window still reaches the last card.
func SelectionPageWithNavigate(svc ActionService, navigate func(string)) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		data := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (PageData, error) {
			return svc.Page(ctx, PageSelection)
		})
		running := ui.NewSignal(false)
		result := ui.NewSignal("")
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		run := func() {
			running.Set(true)
			result.Set("正在运行选股…")
			c := ui.Current()
			go func() {
				out, err := svc.RunSelection(context.Background())
				c.Post(func() {
					running.Set(false)
					if err != nil {
						result.Set("选股失败：" + err.Error())
						return
					}
					result.Set(out.Summary + "　" + out.Detail)
					refresh()
				})
			}()
		}

		screener, hasScreen := svc.(ScreenService)
		addSvc, _ := svc.(ScreenAddService)
		methodSvc, hasMethods := svc.(SelectionMethodsService)
		// The code screen keeps its state out here: switching tabs makes
		// the panel again, and what the user typed must stay as it was.
		screen := newSignalScreenState(addSvc)

		selectPanel := func() {
			ui.ScrollView().Style(signalScrollStyle).Children(func() {
				actionCard("运行选股", "运行前自动准备最新行情；然后用「我的选股方法」里通过验证的方法，在各自选定的股票池里选股（没指定池的方法用默认池「全市场可交易」）。方法库里没有通过验证的方法时，不会选出股票。", "运行选股", running, result, run)
				selectionResultsCard(data, navigate, addSvc)
				if hasMethods {
					selectionMethodsCard(methodSvc, revision, navigate)
				}
			})
		}

		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			followData(refresh)
			PageHeader("信号筛选", func() string {
				return "输入代码或选一个股票池，按技术信号批量检查个股；或运行全市场选股并查看候选。"
			})
			OfflineBanner(svc)
			if !hasScreen {
				// Without the batch screen the page has one job only: no
				// tab strip over a single panel.
				selectPanel()
				return
			}
			tab := ui.NewSignal(0)
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8), style.Align(style.Center), style.Wrap(true))).Children(func() {
				ui.Tabs(tab, "按代码筛选", "全市场选股")
				ui.Spacer()
				ui.Text(func() string {
					if tab.Get() == 0 {
						return "只检查你输入的代码或选的股票池，不发全市场请求。"
					}
					return "用「我的选股方法」里通过验证的方法，在各自的股票池里选股，或查看最近一次结果。"
				}).Style(shellMutedText)
			})
			ui.TabPanels(tab,
				func() {
					ui.ScrollView().Style(signalScrollStyle).Children(func() {
						screen.formCard(screener)
						screen.resultsCard(navigate)
					})
				},
				selectPanel,
			)
		})
	}
}

// The signals the batch screen filters by, as the kernel names them.
// The user reads the Chinese the shared word table gives them.
const (
	signalGoldenCross = "golden_cross"
	signalDeathCross  = "death_cross"
	signalOverbought  = "overbought"
	signalOversold    = "oversold"
	signalBreakUpper  = "break_upper"
	signalBreakLower  = "break_lower"
	signalBullAlign   = "bull_align"
	signalBearAlign   = "bear_align"
)

// signalScreenKeys are the signals the code screen may filter by, in the
// order they are shown. They are the kernel's names; the page shows the
// Chinese the shared word table gives them.
var signalScreenKeys = []string{
	"golden_cross", "macd_golden_cross", "kdj_golden_cross", "ma_golden_cross",
	"death_cross", "macd_death_cross", "kdj_death_cross", "ma_death_cross",
	"overbought", "rsi_overbought", "kdj_overbought",
	"oversold", "rsi_oversold", "kdj_oversold",
	"break_upper", "break_lower", "bull_align", "bear_align",
}

// screenPeriodChoices are the periods the batch screen checks, as the
// kernel names them.
var screenPeriodChoices = []string{"day", "week", "month"}

// ScreenPoolService is the stock-pool side of the code screen: the pool
// list the selector shows, and the member codes of one pool on the latest
// trade date. *Facade implements it.
type ScreenPoolService interface {
	MethodPoolService
	ScreenPoolCodes(ctx context.Context, poolID string) ([]string, error)
}

// screenPoolManual is the pool choice of the code screen: screen only the
// codes typed in the input.
const screenPoolManual = ""

// signalScrollStyle is the scroll area of one tab of 信号筛选: the panel
// fills what the header and the tab strip leave, and its cards follow each
// other with the gap of a page.
var signalScrollStyle = style.Of(
	style.Width(style.Fill),
	style.Grow(1),
	style.MinHeight(0),
	style.Gap(16),
)

// signalFormHint is what the form of the code screen explains: what it
// checks, how the codes are read, what the signals mean and how they
// combine. It shows behind the "!" beside the title of the card.
const signalFormHint = "检查你输入的代码，或一个股票池里的全部股票；全市场选股请切到「全市场选股」。" +
	"代码用逗号或空格分隔；选股票池时，筛选池里的全部股票，不用输入代码；不选信号时，返回每只股票的最新指标。" +
	"多选信号表示同时满足。" +
	"金叉：MACD 的 DIF 上穿 DEA、KDJ 的 K 上穿 D，或短期均线上穿长期均线；死叉：反过来，短期线下穿长期线。" +
	"超买：RSI 高于 80 或 KDJ 的 J 高于 100，短期涨得过热；超卖：RSI 低于 20 或 KDJ 的 J 低于 0，短期跌得过冷。" +
	"信号都按最新一根 K 线判断。"

// signalScreenColumns are the columns of the table of the code screen,
// in order: the signal that hit comes right after the code, and the error
// of a code that could not be read keeps its own column.
var signalScreenColumns = []PageColumn{
	{"code", "代码"}, {"name", "简称"}, {"signals", "信号"}, {"date", "日期"}, {"close", "收盘"},
	{"ma5", "MA5"}, {"ma20", "MA20"}, {"dif", "DIF"}, {"err", "错误"},
}

// screenPeriodLabel is the Chinese name of one choice of the period
// filter: the screen reads a period as a span of time, not as a chart.
func screenPeriodLabel(period string) string {
	switch deskEnumKey(period) {
	case "day":
		return "日"
	case "week":
		return "周"
	case "month":
		return "月"
	}
	return deskPeriodLabel(period)
}

// screenCard is the batch signal screen: a code list, a signal filter and
// the latest bar of each stock that has it.
func screenCard(svc ScreenService) {
	screenCardWithNavigate(svc, nil)
}

// screenCardWithNavigate is screenCard with the way to open the detail
// page of a hit: its row opens the stock.
func screenCardWithNavigate(svc ScreenService, navigate func(string)) {
	addSvc, _ := svc.(ScreenAddService)
	screen := newSignalScreenState(addSvc)
	screen.formCard(svc)
	screen.resultsCard(navigate)
}

// signalScreenState holds what the user typed in the code screen and what
// the last run returned. The page keeps it outside the tab panel, so a
// look at the other tab does not lose the codes, the signals or the rows.
type signalScreenState struct {
	codes *ui.Signal[string]
	// pool 是这次筛选的股票池：screenPoolManual = 只筛选输入框里的代码。
	pool   *ui.Signal[string]
	period *ui.Signal[string]
	// checks are the signals the user picked, keyed by the kernel's name.
	checks    map[string]*ui.Signal[bool]
	revision  *ui.Signal[int]
	running   *ui.Signal[bool]
	ran       *ui.Signal[bool]
	message   *ui.Signal[string]
	adding    *ui.Signal[bool]
	addResult *ui.Signal[string]
	addSvc    ScreenAddService
	rows      []ScreenRow
}

func newSignalScreenState(addSvc ScreenAddService) *signalScreenState {
	s := &signalScreenState{
		codes:     ui.NewSignal(""),
		pool:      ui.NewSignal(screenPoolManual),
		period:    ui.NewSignal("day"),
		checks:    make(map[string]*ui.Signal[bool], len(signalScreenKeys)),
		revision:  ui.NewSignal(0),
		running:   ui.NewSignal(false),
		ran:       ui.NewSignal(false),
		message:   ui.NewSignal(""),
		adding:    ui.NewSignal(false),
		addResult: ui.NewSignal(""),
		addSvc:    addSvc,
	}
	for _, key := range signalScreenKeys {
		s.checks[key] = ui.NewSignal(false)
	}
	return s
}

// selectedSignals are the signals the user picked, in the order of the
// table, as the kernel names them.
func (s *signalScreenState) selectedSignals() []string {
	var out []string
	for _, key := range signalScreenKeys {
		if s.checks[key] != nil && s.checks[key].Get() {
			out = append(out, key)
		}
	}
	return out
}

// run checks the stocks of the chosen pool, or the codes the user typed by
// the signals they picked. A chosen pool wins over the typed codes.
func (s *signalScreenState) run(svc ScreenService) {
	// The window's thread reads the inputs and hands the goroutine a
	// snapshot of them: MyGo's signals are not safe to read from another
	// goroutine.
	list := splitCodes(s.codes.Peek())
	poolID := strings.TrimSpace(s.pool.Peek())
	if len(list) == 0 && poolID == screenPoolManual {
		s.message.Set("请先输入股票代码，或选一个股票池")
		return
	}
	period := s.period.Peek()
	signals := s.selectedSignals()
	s.running.Set(true)
	s.message.Set("正在筛选…")
	c := ui.Current()
	go func() {
		codes := list
		if poolID != screenPoolManual {
			poolSvc, ok := svc.(ScreenPoolService)
			if !ok {
				c.Post(func() {
					s.running.Set(false)
					s.message.Set("筛选失败：当前服务不支持按股票池筛选")
				})
				return
			}
			members, err := poolSvc.ScreenPoolCodes(context.Background(), poolID)
			if err != nil {
				c.Post(func() {
					s.running.Set(false)
					s.rows = nil
					s.ran.Set(false)
					s.revision.Update(func(n int) int { return n + 1 })
					s.message.Set("筛选失败：读取股票池失败：" + err.Error())
				})
				return
			}
			codes = members
			if len(codes) == 0 {
				c.Post(func() {
					s.running.Set(false)
					s.rows = nil
					s.ran.Set(true)
					s.revision.Update(func(n int) int { return n + 1 })
					s.message.Set("筛选完成：这个股票池今天没有成分股")
				})
				return
			}
		}
		rows, err := svc.ScreenMulti(context.Background(), codes, period, signals)
		c.Post(func() {
			s.running.Set(false)
			if err != nil {
				// A failed run clears the old rows: they are not the
				// answer to what the user just asked.
				s.rows = nil
				s.ran.Set(false)
				s.revision.Update(func(n int) int { return n + 1 })
				s.message.Set("筛选失败：" + err.Error())
				return
			}
			s.rows = rows
			s.ran.Set(true)
			s.revision.Update(func(n int) int { return n + 1 })
			if poolID != screenPoolManual {
				s.message.Set(fmt.Sprintf("筛选完成：池内 %d 只股票，命中 %d 只", len(codes), len(rows)))
				return
			}
			s.message.Set(fmt.Sprintf("筛选完成：%d 只", len(rows)))
		})
	}()
}

// hitCount is how many codes the screen kept: the ones that carry no
// error, so that a code that could not be read is not counted as a hit.
func (s *signalScreenState) hitCount() int {
	_ = s.revision.Get()
	n := 0
	for _, r := range s.rows {
		if r.Err == "" {
			n++
		}
	}
	return n
}

// copyHits puts the codes the screen kept on the clipboard: the ones that
// carry no error, so that a code that could not be read is not passed on
// as a hit.
func (s *signalScreenState) copyHits() {
	ui.Current().Clipboard().SetText(strings.Join(s.hitCodes(), ","))
}

// clear empties the form and the table, so the next screen starts clean.
func (s *signalScreenState) clear() {
	s.codes.Set("")
	s.pool.Set(screenPoolManual)
	for _, key := range signalScreenKeys {
		if s.checks[key] != nil {
			s.checks[key].Set(false)
		}
	}
	s.rows = nil
	s.ran.Set(false)
	s.message.Set("")
	s.revision.Update(func(n int) int { return n + 1 })
}

// formCard is the form of the code screen: the codes, the period, the
// signals and the button that runs the screen.
func (s *signalScreenState) formCard(svc ScreenService) {
	ui.Column().Style(shellCardStyle).Children(func() {
		cardTitleRow("批量检查代码或股票池", signalFormHint, nil)
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
			if poolSvc, ok := svc.(ScreenPoolService); ok {
				s.poolPicker(poolSvc)
			} else {
				ui.TextInput(s.codes).Placeholder("600519,000001").Label("股票代码").Style(style.Width(320))
				ui.SelectNamed(s.period, screenPeriodChoices, screenPeriodLabel).Label("周期")
			}
			ui.PrimaryButton("筛选").Disabled(func() bool { return s.running.Get() }).OnClick(func() { s.run(svc) })
			ui.Button("清空").Disabled(func() bool { return s.running.Get() }).OnClick(s.clear)
		})
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true), style.Align(style.Center))).Children(func() {
			ui.Text("技术信号").Style(shellBodyText)
			for _, key := range signalScreenKeys {
				ui.Checkbox(s.checks[key], deskSignalLabel(key))
			}
			ui.Text("多选表示同时满足").Style(shellMutedText)
		})
		ui.Show(func() bool { return s.message.Get() != "" }, func() {
			ui.Text(func() string { return s.message.Get() }).Style(style.Of(
				style.FontSize(shell.FontBody),
				style.TextColor(func() style.Color { return signalMessageColor(s.message.Get()) }),
			))
		})
	})
}

// poolPicker is the stock-pool selector of the code screen: a drop-down of
// the built-in pools and the user's own pools, each with its size. The
// list is read asynchronously, so the selector is made again once it
// arrives.
func (s *signalScreenState) poolPicker(svc ScreenPoolService) {
	pools := ui.NewAsync(func() int { return 0 }, func(ctx context.Context, _ int) ([]MethodPoolOption, error) {
		return svc.MethodPools(ctx)
	})
	ui.Loading(func() {
		LoadingRows(1)
	}, func() {
		ui.Dynamic(func() {
			list := pools.Get()
			if list == nil {
				return
			}
			ids := make([]string, 0, len(list)+1)
			byID := make(map[string]MethodPoolOption, len(list))
			ids = append(ids, screenPoolManual)
			for _, p := range list {
				ids = append(ids, p.ID)
				byID[p.ID] = p
			}
			ui.SelectNamed(s.pool, func() []string { return ids }, func(id string) string {
				if id == screenPoolManual {
					return "手动输入代码"
				}
				if p, ok := byID[id]; ok {
					// 按代码筛选用的是池当前的全部成分股，所以只写当前规模；
					// 回测池的口径只在方法向导里解释。
					return methodPoolOptionLabel(p) + " · " + methodPoolCurrentSizeText(p)
				}
				return id
			}).Label("股票池")
		})
	})
}

// signalMessageColor is the colour of the line under the form of the code
// screen: a failure is red, a result or a progress line is muted.
func signalMessageColor(message string) style.Color {
	if strings.HasPrefix(message, "筛选失败") || strings.HasPrefix(message, "请先") {
		return shell.StatusBlocked
	}
	return shell.TextMuted
}

// tableRows are the rows of the table of the code screen: the signals a
// row carries and its latest bar, with a dash where the code could not be
// read.
func (s *signalScreenState) tableRows() []PageRow {
	_ = s.revision.Get()
	out := make([]PageRow, 0, len(s.rows))
	for _, row := range s.rows {
		cells := map[string]string{
			"code": row.Code, "name": row.Name, "signals": orDash(row.Signals), "err": row.Err,
			"date": "—", "close": "—", "ma5": "—", "ma20": "—", "dif": "—", "_prev": "",
		}
		if row.Err == "" {
			cells["date"] = orDash(row.Date)
			cells["close"] = fmt.Sprintf("%.2f", row.Close)
			cells["ma5"] = fmt.Sprintf("%.2f", row.MA5)
			cells["ma20"] = fmt.Sprintf("%.2f", row.MA20)
			cells["dif"] = fmt.Sprintf("%.3f", row.DIF)
			if row.PrevClose > 0 {
				cells["_prev"] = fmt.Sprintf("%.2f", row.PrevClose)
			}
		}
		out = append(out, pageRow(cells))
	}
	return out
}

// hitCodes are the codes of the rows that carry no error: a code that
// could not be read must never be passed on to the review or watchlist.
func (s *signalScreenState) hitCodes() []string {
	_ = s.revision.Get()
	out := make([]string, 0, len(s.rows))
	for _, r := range s.rows {
		if r.Err == "" {
			out = append(out, r.Code)
		}
	}
	return out
}

// sourceNote is the automatic note of the code screen: what the user
// screened and the period they used, so the review and the watchlist say
// where the stock came from.
func (s *signalScreenState) sourceNote() string {
	note := "按代码筛选"
	labels := make([]string, 0, 4)
	for _, signal := range s.selectedSignals() {
		labels = append(labels, deskSignalLabel(signal))
	}
	if len(labels) > 0 {
		note += "：" + strings.Join(labels, "+")
	}
	if period := screenPeriodLabel(s.period.Peek()); period != "" {
		note += "（" + period + "线）"
	}
	return note
}

// addHits adds the codes of the screen to the newest trading day's 每日复盘
// record and to 自选股, and shows what the write did under the table. The
// note is read on the window thread and passed on as the source.
func (s *signalScreenState) addHits(target addTarget) {
	if s.adding.Peek() || s.addSvc == nil {
		return
	}
	codes := s.hitCodes()
	if len(codes) == 0 {
		return
	}
	note := s.sourceNote()
	s.adding.Set(true)
	switch target {
	case addToReview:
		s.addResult.Set("正在添加到复盘…")
	case addToWatchlist:
		s.addResult.Set("正在添加到自选…")
	}
	c := currentContext()
	go func() {
		var out ScreenAddResult
		var err error
		switch target {
		case addToReview:
			out, err = s.addSvc.AddHitsToReview(context.Background(), codes, note)
		case addToWatchlist:
			out, err = s.addSvc.AddHitsToWatchlist(context.Background(), codes, note)
		}
		post := func() {
			s.adding.Set(false)
			if err != nil {
				s.addResult.Set("添加失败：" + err.Error())
				return
			}
			s.addResult.Set(out.Message)
		}
		if c != nil {
			c.Post(post)
		} else {
			post()
		}
	}()
}

// resultsCard is the table of the code screen: the hits, a button that
// copies their codes, a button that adds them to 每日复盘 and 自选股, and
// a click on a row that opens the stock. Before the first run the empty
// state says what to do; after it, the empty state says that no hit is a
// conclusion.
func (s *signalScreenState) resultsCard(navigate func(string)) {
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8), style.Align(style.Center), style.Wrap(true))).Children(func() {
			ui.Text("筛选结果").Style(shellSectionTitle)
			ui.Show(func() bool { return s.ran.Get() }, func() {
				ui.Text(func() string { return fmt.Sprintf("命中 %d 只", s.hitCount()) }).Style(shellMutedText)
			})
			ui.Spacer()
			ui.Button("复制命中代码").Disabled(func() bool { return s.hitCount() == 0 }).OnClick(s.copyHits)
			if s.addSvc != nil {
				ui.PrimaryButton("加复盘").
					Disabled(func() bool { return s.adding.Get() || s.hitCount() == 0 }).
					OnClick(func() { s.addHits(addToReview) })
				ui.PrimaryButton("加自选").
					Disabled(func() bool { return s.adding.Get() || s.hitCount() == 0 }).
					OnClick(func() { s.addHits(addToWatchlist) })
			}
		})
		ui.Show(func() bool { return s.addResult.Get() != "" }, func() {
			ui.Text(func() string { return s.addResult.Get() }).Style(style.Of(
				style.FontSize(shell.FontBody),
				style.TextColor(func() style.Color { return screenAddMessageColor(s.addResult.Get()) }),
			))
		})
		deskTableArea(func() {
			DeskTable(DeskTableOptions{
				PageID:  PageSelection,
				Columns: signalScreenColumns,
				Rows:    s.tableRows,
				Cell:    signalScreenCell(navigate),
				OnActivate: func(row PageRow) {
					openStock(navigate, row.Cells["code"])
				},
				EmptyTitle: "没有筛选结果",
				EmptyHint: func() string {
					if s.ran.Get() {
						return "这次筛选没有命中的股票。可以去掉部分信号、增加代码或换一个股票池，或换一个周期再试。"
					}
					return "输入股票代码，或选一个股票池，选择技术信号后点「筛选」。"
				},
			})
		})
	})
}

// splitCodes splits the text of a code input.
func splitCodes(raw string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ' ' || r == '\n' || r == '\t' || r == ';'
	}) {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}

// MethodAdminService is the write path of 我的选股方法 when the service
// supports it: add one custom method and delete the chosen methods.
// *Facade implements it.
type MethodAdminService interface {
	AddMethod(candidateJSON string) (<-chan SyncProgress, error)
	DeleteMethod(ctx context.Context, id string) error
}

// methodCandidateTemplate is a valid definition of the method compiler, so
// that a new method can be made by changing the rules of a working example.
const methodCandidateTemplate = `{
  "name": "我的新高放量策略",
  "description": "收盘价创 20 日新高、成交量高于 20 日均量且站上 10 日线时入场；跌破 10 日线离场。",
  "source_kind": "structured",
  "universe": "universe_usable",
  "feature_deps": ["close", "ma10", "prevhigh20", "volume", "volma20"],
  "position_mode": "pct_equity",
  "position_pct": 0.1,
  "holding_min_days": 3,
  "holding_max_days": 20,
  "stop_loss_pct": -0.07,
  "take_profit_pct": 0.2,
  "entry_rule": {
    "type": "and",
    "children": [
      {"type": "compare", "op": "gt", "left": {"type": "indicator", "indicator": "close"}, "right": {"type": "indicator", "indicator": "prevhigh20"}},
      {"type": "compare", "op": "gt", "left": {"type": "indicator", "indicator": "volume"}, "right": {"type": "indicator", "indicator": "volma20"}},
      {"type": "compare", "op": "gt", "left": {"type": "indicator", "indicator": "close"}, "right": {"type": "indicator", "indicator": "ma10"}}
    ]
  },
  "exit_rule": {"type": "compare", "op": "lt", "left": {"type": "indicator", "indicator": "close"}, "right": {"type": "indicator", "indicator": "ma10"}}
}`

// MethodsPage is 我的选股方法: the method library.
//
// The page has two sections. The first holds the methods that take part in
// today's selection, each as a card that says what it buys, what it sells
// and what it selected today. The second holds the experiments — the
// methods that did not pass validation — folded away, because a validation
// experiment is not an asset of the user. Clicking a method opens its own
// detail page, so the reader can stay on one method and come back.
func MethodsPage(svc ActionService) shell.Page {
	return MethodsPageWithNavigate(svc, nil)
}

// MethodsPageWithNavigate is the method library with the way to open the
// detail page of one method.
func MethodsPageWithNavigate(svc ActionService, navigate func(string)) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		data := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (MethodLibraryView, error) {
			library, ok := svc.(MethodLibraryService)
			if !ok {
				return MethodLibraryView{}, fmt.Errorf("当前服务不支持方法库视图")
			}
			return library.MethodLibrary(ctx)
		})
		running := ui.NewSignal(false)
		result := ui.NewSignal("")
		experimentsOpen := ui.NewSignal(false)
		statusFilter := ui.NewSignal("")
		chosen := ui.NewSet[string]()
		confirmDelete := ui.NewSignal(false)
		confirmRemoveOne := ui.NewSignal(false)
		pendingDeleteID := ui.NewSignal("")
		pendingDeleteName := ui.NewSignal("")
		wizardOpen := ui.NewSignal(false)
		busy := ui.NewSignal(false)
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }
		editForm := newMethodEditForm(svc, refresh)
		admin, _ := svc.(MethodAdminService)
		writer, _ := svc.(MethodWriter)

		// revalidateIDs 用当前真实数据重跑这些方法的验证，产出新的证据。
		// 卡片、表格行和批量选择都走这一条路，口径不会分叉。
		revalidateIDs := func(ids []string, clearChosen bool) {
			if writer == nil || busy.Peek() || len(ids) == 0 {
				return
			}
			busy.Set(true)
			result.Set("正在重跑验证…")
			c := ui.Current()
			go func() {
				failed := 0
				var firstErr error
				for _, id := range ids {
					ch, err := writer.RevalidateMethod(context.Background(), id)
					if err != nil {
						failed++
						if firstErr == nil {
							firstErr = err
						}
						continue
					}
					for p := range ch {
						if p.Err != "" {
							failed++
							if firstErr == nil {
								firstErr = errors.New(p.Err)
							}
						}
					}
				}
				c.Post(func() {
					busy.Set(false)
					if failed > 0 {
						result.Set(fmt.Sprintf("重跑失败 %d 个：%v", failed, firstErr))
						return
					}
					result.Set(fmt.Sprintf("已重跑 %d 个方法，结论见下方表格", len(ids)))
					if clearChosen {
						chosen.Clear()
					}
					refresh()
				})
			}()
		}

		// revalidateSelected 重跑选中的方法。
		revalidateSelected := func() {
			ids := make([]string, 0, chosen.PeekLen())
			for _, key := range chosen.PeekKeys() {
				if id := strings.TrimSpace(key); id != "" {
					ids = append(ids, id)
				}
			}
			revalidateIDs(ids, true)
		}

		// removeOne 删除一个方法：先问，再删，审计记录保留。
		removeOne := func() {
			id := strings.TrimSpace(pendingDeleteID.Peek())
			pendingDeleteID.Set("")
			if id == "" || writer == nil || busy.Peek() {
				return
			}
			busy.Set(true)
			result.Set("正在删除方法…")
			c := ui.Current()
			go func() {
				err := writer.DeleteMethod(context.Background(), id)
				c.Post(func() {
					busy.Set(false)
					if err != nil {
						result.Set("删除失败：" + err.Error())
						return
					}
					result.Set("已删除该方法，审计记录保留")
					refresh()
				})
			}()
		}

		// actions 是每个方法上的三个操作：重新验证、编辑、删除。
		actions := methodRowActions{
			Revalidate: func(item MethodSummary) { revalidateIDs([]string{item.ID}, false) },
			Edit: func(item MethodSummary) {
				if !editForm.Load(item) {
					result.Set("这个方法没有保存可执行的规则，无法编辑；可以重跑验证，或删除后重建。")
				}
			},
			Delete: func(item MethodSummary) {
				pendingDeleteID.Set(item.ID)
				pendingDeleteName.Set(item.Name)
				confirmRemoveOne.Set(true)
			},
			Busy: func() bool { return busy.Get() },
		}

		run := func() {
			ch, err := svc.SeedMethods()
			if err != nil {
				result.Set("载入失败：" + err.Error())
				return
			}
			running.Set(true)
			result.Set("正在载入内置示例方法…")
			c := ui.Current()
			go func() {
				for p := range ch {
					update := p
					c.Post(func() {
						if update.Message != "" {
							result.Set(update.Message)
						}
						if update.Ended {
							running.Set(false)
							if update.Err != "" {
								result.Set("载入失败：" + update.Err)
								return
							}
							refresh()
						}
					})
				}
			}()
		}

		deleteSelected := func() {
			if admin == nil || busy.Peek() {
				return
			}
			ids := make([]string, 0, chosen.PeekLen())
			for _, key := range chosen.PeekKeys() {
				if id := strings.TrimSpace(key); id != "" {
					ids = append(ids, id)
				}
			}
			if len(ids) == 0 {
				return
			}
			busy.Set(true)
			result.Set("正在删除方法…")
			c := ui.Current()
			go func() {
				failed := 0
				var firstErr error
				for _, id := range ids {
					if err := admin.DeleteMethod(context.Background(), id); err != nil {
						failed++
						if firstErr == nil {
							firstErr = err
						}
					}
				}
				c.Post(func() {
					busy.Set(false)
					if failed > 0 {
						result.Set(fmt.Sprintf("删除失败 %d 个：%s", failed, firstErr.Error()))
					} else {
						result.Set(fmt.Sprintf("已删除 %d 个方法", len(ids)))
					}
					chosen.Clear()
					refresh()
				})
			}()
		}

		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			followData(refresh)
			PageHeader("我的选股方法", func() string {
				return methodLibraryNote
			}, func() {
				ui.PrimaryButton("新增方法").
					Disabled(func() bool { return busy.Get() }).
					OnClick(func() { wizardOpen.Set(true) })
			})
			ui.ScrollView().Style(style.Of(style.Width(style.Fill), style.Grow(1), style.MinHeight(0))).Children(func() {
				ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(16))).Children(func() {
					OfflineBanner(svc)
					// 载入内置示例方法只在冷启动时占页面：库里一个方法都没有的
					// 时候，它是把第一批方法装进来的路；库读不出来的时候也留着
					// 它，用户恰恰需要这条路。已经有方法时它不再出现，重装入口
					// 在「今日决策」的空态里。
					seedCard := func() {
						actionCard("载入内置示例方法",
							"逐个编译并在真实数据上回测，按验证工厂的结论注册。未通过验证的方法不会参与选股，原因见实验区。",
							"载入内置方法", running, result, run)
					}
					ui.Errored(func(err error, reset func()) {
						ErrorState(err, reset)
						seedCard()
					}, func() {
						ui.Loading(func() {
							LoadingRows(3)
						}, func() {
							ui.Dynamic(func() {
								if data.Get().Counts.Total == 0 {
									seedCard()
								}
							})
							// 方法库的数据读在一个被跟踪的地方：mygo 的
							// async 只在被跟踪的计算里才会订阅，数据落地
							// 时这里重做一次，页面才从「还没有方法」变成
							// 真的有卡片。
							methodLibrarySummaryCard(func() MethodLibraryView { return data.Get() }, statusFilter)
							ui.Show(func() bool { return result.Get() != "" }, func() {
								ui.Text(func() string { return result.Get() }).Style(shellMutedText)
							})
							ui.Dynamic(func() {
								view := data.Get()
								methodActiveSection(view, navigate, statusFilter.Get(), actions)
								methodExperimentsSection(view, experimentsOpen, chosen, navigate, statusFilter.Get(), func() {
									// 选中之后的动作放在表格下面，做成一条操作栏：
									// 先选行，再在表格末尾决定拿这些行做什么。
									ui.Row().Style(style.Of(
										style.Width(style.Fill),
										style.Gap(shell.Space8),
										style.Align(style.Center),
										style.Padding(shell.Space8, shell.Space12),
										style.Background(shell.Surface),
										style.BorderColor(shell.Border),
										style.BorderWidth(1),
										style.Radius(shell.Radius8),
									)).Children(func() {
										ui.Text(func() string { return fmt.Sprintf("已选中 %d 个", chosen.Len()) }).Style(shellMutedText)
										ui.Spacer()
										ui.Button(func() string { return fmt.Sprintf("删除选中 (%d)", chosen.Len()) }).
											Disabled(func() bool { return admin == nil || busy.Get() || chosen.Len() == 0 }).
											OnClick(func() { confirmDelete.Set(true) })
										ui.Button("重跑验证").
											Disabled(func() bool { return writer == nil || busy.Get() || chosen.Len() == 0 }).
											OnClick(revalidateSelected)
										ui.Button("清除选择").
											Disabled(func() bool { return chosen.Len() == 0 }).
											OnClick(func() { chosen.Clear() })
									})
								}, actions)
							})
						})
					})
				})
			})
			// Adding a method happens in the wizard: the user fills the
			// rules in, the compiler checks them, and the real backtest
			// decides whether the method goes into the library.
			MethodWizardDialog(svc, wizardOpen, refresh)
			// 编辑是一个带规则的表单：改完存为新版本并重新验证。
			editForm.Mount()
			ConfirmDialog(confirmDelete, "删除选中的方法", "将删除选中的方法，删除后不可恢复；删除记录仍保留审计。", deleteSelected)
			confirmDialogOf(confirmRemoveOne, "删除这个方法", func() string {
				if name := pendingDeleteName.Get(); name != "" {
					return "将删除「" + name + "」及其版本记录，删除后不可恢复；审计记录仍会保留。"
				}
				return "将删除该方法及其版本记录，删除后不可恢复；审计记录仍会保留。"
			}, removeOne)
		})
	}
}

// methodStatusChoices are the states a method may be filtered by, as
// the kernel names them: the empty one is every method.
var methodStatusChoices = []string{"", "verified", "observing", "degraded", "rejected", "draft", "retired"}

// methodStatusFilterLabel is the Chinese name of one choice of the
// status filter: the very words the table writes in its status column,
// so that the filter and the table never say different things about the
// same method.
func methodStatusFilterLabel(status string) string {
	if strings.TrimSpace(status) == "" {
		return "全部"
	}
	label, _ := deskMethodStatus(status)
	return label
}

// actionBadge is a short value written as a badge, in the colour of the
// tone it carries: a state of the desktop always looks the same way.
func actionBadge(text, tone string) {
	ui.Text(text).Style(style.Of(
		style.FontSize(shell.FontBody),
		style.TextColor(actionToneColor(tone)),
		style.Background(shell.Surface),
		style.Radius(shell.Radius6),
		style.Padding(shell.Space4, shell.Space8),
	))
}

// actionToneColor is the colour a value of the tone is written in: the
// tokens of the shell, so that a state says the same thing wherever it
// shows.
func actionToneColor(tone string) style.Color {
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

// PositionRunner is the sell-side run the 持仓卖出 page offers when the
// service supports it.
type PositionRunner interface {
	RunPositionDecision(ctx context.Context) (ActionResult, error)
}

// positionActionCard is the run card of 持仓卖出.
func positionActionCard(runner PositionRunner, refresh func()) {
	running := ui.NewSignal(false)
	result := ui.NewSignal("")
	run := func() {
		running.Set(true)
		result.Set("正在运行持仓判断…")
		c := ui.Current()
		go func() {
			out, err := runner.RunPositionDecision(context.Background())
			c.Post(func() {
				running.Set(false)
				if err != nil {
					result.Set("持仓判断失败：" + err.Error())
					return
				}
				result.Set(out.Summary + "　" + out.Detail)
				if refresh != nil {
					refresh()
				}
			})
		}()
	}
	actionCard("运行持仓判断", "基于真实持仓与最新行情生成不可变卖出决策。", "运行持仓判断", running, result, run)
}

func mustFloat(s string) float64 { v, _ := strconv.ParseFloat(s, 64); return v }
