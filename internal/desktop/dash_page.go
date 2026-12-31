package desktop

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/dashboard"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// DashboardService is what the 决策 pages and the settings page read: the
// dashboard read model of the day, the position decisions of the last run
// and the key-value table of the settings. *Facade implements it; headless
// tests use an in-memory fake.
type DashboardService interface {
	Today(ctx context.Context) (*dashboard.Today, error)
	SellQueue(ctx context.Context) (SellQueue, error)
	Page(ctx context.Context, id string) (PageData, error)
}

// MountDashboardPages mounts the 决策 pages and the settings page of the
// shell: 今日决策 (the shell's default route), 持仓卖出 and 配置. The
// candidates of 今日决策 drill into the detail page of a stock.
func MountDashboardPages(sh *shell.Shell, svc DashboardService, sync SyncService) {
	sh.Register(shell.RouteToday, todayPage(svc, sync, sh.Navigate, sh.Refresh))
	positions := SellQueuePage(svc)
	if runner, ok := svc.(PositionRunner); ok {
		positions = sellQueuePage(svc, runner)
	}
	sh.Register(shell.RoutePositions, positions)
	sh.Register(shell.RouteSettings, ListPage(svc, PageSettings, nil))
}

// TodayPage is the page the shell opens on: the three summary cards (方法
// 健康 / 持仓概览 / 选股概览), the card that says why the list is empty,
// the table of the candidates, the sync card and the work log
// (desktop-shell spec §3).
func TodayPage(svc DashboardService, sync SyncService, navigate func(string)) shell.Page {
	return todayPage(svc, sync, navigate, nil)
}

// todayPage is TodayPage plus the callback that refreshes the shell's own
// data date: a full-market sync moves the watermark, and the top bar has to
// follow it without a restart.
func todayPage(svc DashboardService, sync SyncService, navigate func(string), refreshShell func()) shell.Page {
	return func(string) {
		codes := ui.NewSignal("")
		task := ui.NewSignal("")
		running := ui.NewSignal(false)
		revision := ui.NewSignal(0)
		// exclusionsOpen is opened by the 「查看排除原因」 of the conclusion,
		// so that the action really takes the user where it says.
		exclusionsOpen := ui.NewSignal(false)
		// candPage is the page of 今日候选 the user is looking at; a new
		// day or a new selection run always starts back at page one.
		candPage := ui.NewSignal(0)
		ui.Watch(func() int { return revision.Get() }, func(_, _ int) { candPage.Set(0) })

		// follow keeps the line of one background task: its progress while
		// it runs, and what it did when it ends. The page (and the shell)
		// reads the day again when it ends.
		follow := func(prefix string, ch <-chan SyncProgress, err error) {
			if err != nil {
				task.Set(prefix + err.Error())
				return
			}
			running.Set(true)
			c := ui.Current()
			go func() {
				for p := range ch {
					msg := p.Message
					if p.Err != "" && p.Err != "canceled" {
						msg += "（" + p.Err + "）"
					}
					update := p
					c.Post(func() {
						task.Set(fmt.Sprintf("%s%d/%d %s", prefix, update.Done, update.Total, msg))
						if update.Ended {
							running.Set(false)
							revision.Update(func(n int) int { return n + 1 })
							if refreshShell != nil {
								refreshShell()
							}
						}
					})
				}
			}()
		}

		// startSync runs the sync task and keeps its progress line. The
		// shell's backend watches the same tracked sync, so the dot beside
		// 今日决策 in the sidebar follows it.
		startSync := func() {
			ch, err := sync.Start(syncCodes(codes))
			follow("同步：", ch, err)
		}

		// startAll is the one-click bootstrap: securities master → full
		// market daily bars → today's frozen snapshot. A database without a
		// securities master renders every decision page empty, and the
		// per-code sync box cannot fix that.
		startAll := func() {
			bulk, ok := sync.(BulkSyncService)
			if !ok {
				task.Set("当前内核不支持一键初始化")
				return
			}
			ch, err := bulk.StartAll()
			follow("同步：", ch, err)
		}

		today := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (*dashboard.Today, error) {
			return svc.Today(ctx)
		})
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		actionSvc := todayActionService(svc)
		posRunner := todayPositionRunner(svc)
		buyer := newCandidateBuyer(svc)
		adder := newCandidateAdder(svc)
		// The AI reading of the day: the page asks what the day means.
		// Without a model there is no button.
		interpreter, _ := svc.(AIInterpretService)

		// seedMethods loads the built-in example methods: it backtests them
		// on the real tables, so it is a long task that runs in the
		// background and says what it did on the line of the task.
		seedMethods := func() {
			if actionSvc == nil {
				return
			}
			ch, err := actionSvc.SeedMethods()
			follow("载入方法：", ch, err)
		}

		// runSelection runs the daily selection on the newest frozen ready
		// snapshot; the page reads the day again when it ends.
		runSelection := func() {
			if actionSvc == nil {
				return
			}
			running.Set(true)
			task.Set("选股：正在运行…")
			c := ui.Current()
			go func() {
				out, err := actionSvc.RunSelection(context.Background())
				c.Post(func() {
					running.Set(false)
					if err != nil {
						task.Set("选股失败：" + err.Error())
						return
					}
					task.Set("选股完成：" + out.Summary)
					refresh()
				})
			}()
		}

		// runPositionDecision runs the sell-side decision on the same
		// snapshot, for the holdings the user already has.
		runPositionDecision := func() {
			if posRunner == nil {
				return
			}
			running.Set(true)
			task.Set("持仓判断：正在运行…")
			c := ui.Current()
			go func() {
				out, err := posRunner.RunPositionDecision(context.Background())
				c.Post(func() {
					running.Set(false)
					if err != nil {
						task.Set("持仓判断失败：" + err.Error())
						return
					}
					task.Set("持仓判断完成：" + out.Summary)
					refresh()
				})
			}()
		}

		handlers := todayHandlers{
			sync:                sync,
			startSync:           startSync,
			startAll:            startAll,
			navigate:            navigate,
			seedMethods:         seedMethods,
			runSelection:        runSelection,
			runPositionDecision: runPositionDecision,
			openExclusions:      func() { exclusionsOpen.Set(true) },
			// The AI reading of the day: the page asks what the day
			// means. Without a model there is no button.
			interpreter: interpreter,
			reads:       &aiReadStates{},
		}
		// The block that names the methods of the last run: the candidates
		// on this page come from those methods, and a name opens the page
		// of that method.
		if methodSvc, ok := svc.(SelectionMethodsService); ok {
			handlers.selectionMethods = func() {
				selectionMethodsCard(methodSvc, revision, navigate)
			}
		}

		// The page fills the window: the header with its actions stays
		// and the body under it is the only thing that scrolls, so that
		// a window of 960×640 still reaches the last card.
		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			followData(refresh)
			PageHeader("今日决策", nil)
			ui.ScrollView().Style(style.Of(
				style.Width(style.Fill),
				style.Grow(1),
				style.MinHeight(0),
				style.Gap(16),
			)).Children(func() {
				OfflineBanner(svc)
				ui.Errored(func(err error, reset func()) {
					ErrorState(err, reset)
				}, func() {
					ui.Loading(func() {
						LoadingRows(3)
					}, func() {
						todayBody(today.Get, handlers, task, codes, running, exclusionsOpen, buyer, adder, candPage)
					})
				})
			})
			if buyer != nil {
				buyer.dialog()
			}
		})
	}
}

// todayBody is what the today page shows under its header: the state of
// the day, what the user has to do, the candidates, the run's details and the
// data tools. It takes the read model as a function, so that the page
// follows the day as it is read again.
func todayBody(today func() *dashboard.Today, h todayHandlers, task *ui.Signal[string],
	codes *ui.Signal[string], running *ui.Signal[bool], exclusionsOpen *ui.Signal[bool], buyer *candidateBuyer, adder *candidateAdder, candPage *ui.Signal[int]) {
	ui.Show(func() bool { return today() != nil }, func() {
		todayBrief(today, h, task)
		aiInterpretButton(h.interpreter, aiReadRequest{
			Tab:      "今日决策",
			Label:    "解读今天的决策",
			Title:    func() string { return "解读 · 今日决策" },
			Navigate: h.navigate,
			Subject: func() string {
				return todaySubject(today())
			},
			Instruction: func() string {
				return "今天该做什么？候选和持仓里最该注意什么，为什么？"
			},
		}, h.reads)
		todayTodo(today, h)
		todayCandidates(today, h.navigate, buyer, adder, candPage)
		if h.selectionMethods != nil {
			h.selectionMethods()
		}
	})
	todayRunDetails(today)
	todayExclusions(today, exclusionsOpen)
	todayDataTools(today, h, codes, running)
}

// syncCodes splits the text of the sync input into the codes to sync.
func syncCodes(codes *ui.Signal[string]) []string {
	return strings.FieldsFunc(codes.Peek(), func(r rune) bool {
		return r == ',' || r == ' ' || r == '\n' || r == '\t'
	})
}

// todayHandlers 是今日决策页上各个动作的入口：内核算出来的下一步、同步、
// 运行与跳转都从这里来，页面只负责把它们画出来。
type todayHandlers struct {
	sync                SyncService
	startSync           func()
	startAll            func()
	navigate            func(string)
	seedMethods         func()
	runSelection        func()
	runPositionDecision func()
	openExclusions      func()
	// selectionMethods 是「本次用了哪些方法」那一块；服务不支持读它时
	// 它是 nil，页面不画这一块。
	selectionMethods func()
	// interpreter 是页面请 AI 解读今日决策的入口；没有模型时它是 nil，
	// 页面就不画那个按钮。
	interpreter AIInterpretService
	// reads 保存这一天的解读。
	reads *aiReadStates
}

// todayActionService 是页面上那些一次性动作的服务：内核没有它们时，页面只读。
func todayActionService(svc DashboardService) ActionService {
	if a, ok := svc.(ActionService); ok {
		return a
	}
	return nil
}

// todayPositionRunner 是持仓判断的服务：内核没有它时，页面不提供重跑。
func todayPositionRunner(svc DashboardService) PositionRunner {
	if p, ok := svc.(PositionRunner); ok {
		return p
	}
	return nil
}

// 概览与现状的语气：ok 绿、attention 黄、blocked 红、neutral 灰。
// neutral 是「今天确实没有事要做」，它不是故障，所以它不穿红。
const (
	todayToneOK        = "ok"
	todayToneAttention = "attention"
	todayToneBlocked   = "blocked"
	todayToneNeutral   = "neutral"
)

// todayToneColor 是一个语气的颜色。
func todayToneColor(tone string) style.Color {
	switch tone {
	case todayToneOK:
		return shell.StatusOK
	case todayToneAttention:
		return shell.StatusAttention
	case todayToneBlocked:
		return shell.StatusBlocked
	default:
		return shell.TextMuted
	}
}

// todayToneLabel 是一个语气的名字：首屏那一枚徽标上的字。
func todayToneLabel(tone string) string {
	switch tone {
	case todayToneOK:
		return "正常"
	case todayToneAttention:
		return "待处理"
	case todayToneBlocked:
		return "未就绪"
	default:
		return "无待办"
	}
}

// todayBrief 是首屏那块概览：今天是什么状态、下一步做什么，再把数据、
// 方法、候选与持仓的数字摆成一行。打开软件第一眼看到的就是它，用户不必先
// 看懂几个指标块，才知道今天该做什么。
func todayBrief(today func() *dashboard.Today, h todayHandlers, task *ui.Signal[string]) {
	ui.Column().Style(style.Of(
		style.Width(style.Fill),
		style.Background(shell.Surface),
		style.BorderColor(shell.Border),
		style.BorderWidth(1),
		style.Radius(shell.Radius12),
		style.Padding(shell.Space16),
		style.Gap(shell.Space12),
	)).Children(func() {
		ui.Row().Style(style.Of(
			style.Width(style.Fill),
			style.Gap(shell.Space12),
			style.Align(style.Center),
			style.Wrap(true),
		)).Children(func() {
			ui.Text(func() string { return todayToneLabel(today().Brief.Tone) }).Style(style.Of(
				style.FontSize(shell.FontSizeMuted),
				style.FontWeight(style.Bold),
				style.TextColor(style.Hex("#0b1220")),
				style.Background(func() style.Color { return todayToneColor(today().Brief.Tone) }),
				style.Radius(999),
				style.Padding(2, 8),
			))
			ui.Text(func() string { return todayBriefTitle(today()) }).Style(style.Of(
				style.FontSize(20),
				style.FontWeight(style.Bold),
				style.TextColor(shell.Text),
			))
		})
		ui.Text(func() string { return todayBriefDetail(today()) }).Style(shellMutedText)
		ui.Show(func() bool { return len(today().Brief.Actions) > 0 }, func() {
			ui.Row().Style(style.Of(style.Gap(shell.Space8), style.Align(style.Center), style.Wrap(true))).Children(func() {
				todayActionButtons(today, h)
			})
		})
		ui.Show(func() bool { return task.Get() != "" }, func() {
			ui.Text(task.Get).Style(shellMutedText)
		})
		todayStatusChips(today)
	})
}

// todayBriefTitle 是概览的标题：读模型给了就用它的，没有（旧的读模型）就
// 退回空榜状态的那一句，首屏不留白。
func todayBriefTitle(t *dashboard.Today) string {
	if t == nil {
		return ""
	}
	if t.Brief.Title != "" {
		return t.Brief.Title
	}
	return t.Empty.Title
}

// todayBriefDetail 是概览的依据：它站在哪一天的数据上、为什么。
func todayBriefDetail(t *dashboard.Today) string {
	if t == nil {
		return ""
	}
	if t.Brief.Detail != "" {
		return t.Brief.Detail
	}
	return t.Empty.Message
}

// todaySecondaryKinds 是概览带上的次行动：内核可能给其中任意几个，页面按
// 固定顺序摆出来，主行动永远只有一个。
var todaySecondaryKinds = []string{
	dashboard.ActionSeedMethods,
	dashboard.ActionRunSelection,
	dashboard.ActionViewExclusions,
	dashboard.ActionResearch,
}

// todayActionButtons 是内核算出来的下一步：主行动一个，次行动若干。
// 每一种行动在桌面端都有自己的去处，页面只把内核的措辞摆出来。
func todayActionButtons(today func() *dashboard.Today, h todayHandlers) {
	ui.Show(func() bool { return todayPrimaryAction(today()) != nil }, func() {
		ui.PrimaryButton(func() string {
			a := todayPrimaryAction(today())
			if a == nil {
				return ""
			}
			return a.Label
		}).OnClick(func() { todayRunAction(todayPrimaryAction(today()), h) })
	})
	for _, kind := range todaySecondaryKinds {
		ui.Show(func() bool {
			a := todayActionOfKind(today(), kind)
			return a != nil && !a.Primary
		}, func() {
			ui.Button(func() string {
				a := todayActionOfKind(today(), kind)
				if a == nil {
					return ""
				}
				return a.Label
			}).OnClick(func() { todayRunAction(todayActionOfKind(today(), kind), h) })
		})
	}
}

// todayPrimaryAction 是内核标为主行动的那一步。
func todayPrimaryAction(t *dashboard.Today) *dashboard.Action {
	if t == nil {
		return nil
	}
	for i := range t.Brief.Actions {
		if t.Brief.Actions[i].Primary {
			return &t.Brief.Actions[i]
		}
	}
	return nil
}

// todayActionOfKind 是内核给的某一步，没有就是没有。
func todayActionOfKind(t *dashboard.Today, kind string) *dashboard.Action {
	if t == nil {
		return nil
	}
	for i := range t.Brief.Actions {
		if t.Brief.Actions[i].Kind == kind {
			return &t.Brief.Actions[i]
		}
	}
	return nil
}

// todayRunAction 是内核的下一步在桌面端的去处：同步、载入方法、跑选股、
// 看排除原因或去研究。内核只说做什么，桌面端决定怎么做。
func todayRunAction(a *dashboard.Action, h todayHandlers) {
	if a == nil {
		return
	}
	switch a.Kind {
	case dashboard.ActionSync:
		h.startAll()
	case dashboard.ActionSeedMethods:
		h.seedMethods()
	case dashboard.ActionRunSelection:
		h.runSelection()
	case dashboard.ActionViewExclusions:
		h.openExclusions()
	case dashboard.ActionResearch:
		if h.navigate != nil {
			h.navigate(shell.RouteResearch)
		}
	}
}

// todayStatusChips 是概览下面的一行现状：数据、方法、候选与持仓。
// 每个数字带着它自己的颜色，坏了就是坏了，不再用绿色装成正常。
func todayStatusChips(today func() *dashboard.Today) {
	ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(shell.Space20),
		style.Align(style.Center),
		style.Wrap(true),
	)).Children(func() {
		todayChip("数据", func() string { return todayDataValue(today()) }, func() string { return todayDataTone(today()) })
		todayChip("方法", func() string { return todayMethodValue(today()) }, func() string { return todayMethodTone(today()) })
		todayChip("候选", func() string { return todayCandidateValue(today()) }, func() string { return todayCandidateTone(today()) })
		todayChip("持仓", func() string { return todayPositionValue(today()) }, func() string { return todayPositionTone(today()) })
	})
}

// todayChip 是一个现状：状态点、名字与它的值。
func todayChip(label string, value func() string, tone func() string) {
	ui.Row().Style(style.Of(style.Gap(shell.Space4), style.Align(style.Center))).Children(func() {
		ui.Text("●").Style(style.Of(
			style.FontSize(shell.FontSizeMuted),
			style.TextColor(func() style.Color { return todayToneColor(tone()) }),
		))
		ui.Text(label).Style(shellMutedText)
		ui.Text(value).Style(style.Of(
			style.FontSize(shell.FontBody),
			style.FontWeight(style.Bold),
			style.TextColor(shell.Text),
		))
	})
}

// todayDataValue 是数据现状的值：决策站在哪一天的数据上。
func todayDataValue(t *dashboard.Today) string {
	if t == nil || t.Data.LatestSnapshotDate == "" {
		return "无快照"
	}
	if t.Data.Intraday && t.Data.LatestKlineDate != "" &&
		t.Data.LatestKlineDate != t.Data.LatestSnapshotDate {
		return t.Data.LatestKlineDate + "（基于 " + t.Data.LatestSnapshotDate + " 收盘）"
	}
	return t.Data.LatestSnapshotDate
}

// todayDataTone 是数据现状的颜色：新鲜是绿的，落后是黄的，没有快照是红的。
func todayDataTone(t *dashboard.Today) string {
	if t == nil || t.Data.LatestSnapshotID == "" {
		return todayToneBlocked
	}
	if !t.Data.Fresh {
		return todayToneAttention
	}
	return todayToneOK
}

// todayMethodValue 是方法现状的值：验证了几个、观察了几个。
func todayMethodValue(t *dashboard.Today) string {
	if t == nil {
		return "0 验证 · 0 观察"
	}
	return fmt.Sprintf("%d 验证 · %d 观察", t.Methods.Verified, t.Methods.Observing)
}

// todayMethodTone 是方法现状的颜色：一个能用的方法都没有，是红的。
func todayMethodTone(t *dashboard.Today) string {
	if t == nil {
		return todayToneBlocked
	}
	switch {
	case t.Methods.Verified > 0:
		return todayToneOK
	case t.Methods.Observing > 0:
		return todayToneAttention
	default:
		return todayToneBlocked
	}
}

// todayCandidateValue 是今日候选的值。
func todayCandidateValue(t *dashboard.Today) string {
	if t == nil || t.Selection == nil {
		return "未跑选股"
	}
	return fmt.Sprintf("%d 个", t.Selection.CandidateCount)
}

// todayCandidateTone 是候选现状的颜色：没有候选不是故障，是没有事要做。
func todayCandidateTone(t *dashboard.Today) string {
	if t == nil || t.Selection == nil {
		return todayToneAttention
	}
	if t.Selection.CandidateCount > 0 {
		return todayToneOK
	}
	return todayToneNeutral
}

// todayPositionValue 是持仓现状的值。
func todayPositionValue(t *dashboard.Today) string {
	if t == nil {
		return "0 只"
	}
	return fmt.Sprintf("%d 只", t.Positions.HoldingCount)
}

// todayPositionTone 是持仓现状的颜色：有要处理的卖出就是黄的。
func todayPositionTone(t *dashboard.Today) string {
	if t != nil && t.Positions.UrgentActions > 0 {
		return todayToneAttention
	}
	return todayToneNeutral
}

// todayTodo 是「今日待办」：只有真的有事要用户动手时才有这一块。
// 没有事的时候它整个不出现，页面上不留空卡片。
func todayTodo(today func() *dashboard.Today, h todayHandlers) {
	ui.Show(func() bool { return today().Positions.UrgentActions > 0 }, func() {
		ui.Column().Style(shellCardStyle).Children(func() {
			ui.Text("今日待办").Style(shellSectionTitle)
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12), style.Align(style.Center), style.Wrap(true))).Children(func() {
				ui.Text(func() string {
					t := today()
					return fmt.Sprintf("持仓里有 %d 只需要减仓或退出，最近一次判断在 %s",
						t.Positions.UrgentActions, orDash(t.Positions.LatestRunDate))
				}).Style(shellBodyText)
				ui.Spacer()
				ui.PrimaryButton("查看卖出队列").OnClick(func() {
					if h.navigate != nil {
						h.navigate(shell.RoutePositions)
					}
				})
			})
		})
	})
}

// todayCandidateColumns are the columns of the candidate table, in order.
// The table of the page and the test of it share this one list.
var todayCandidateColumns = []PageColumn{
	{"rank", "排名"},
	{"code", "代码"},
	{"action", "动作"},
	{"score", "得分"},
	{"buy_window", "买入窗口"},
	{"position_cap", "仓位上限"},
	{"date", "数据日期"},
	{"op", "操作"},
}

// todayCandidatePageSize 是今日候选每页显示的行数。候选在 dashboard 读模型里
// 全量返回，页面按页渲染，避免一次铺开上百行。
const todayCandidatePageSize = 20

// candidatePageRange 是一页候选在完整列表中的区间和页号信息。
type candidatePageRange struct {
	start int // 起始下标（含）
	end   int // 结束下标（不含）
	index int // 当前页，从 0 开始
	count int // 总页数
}

// candidatePageRangeOf 算出 total 条候选在第 page 页的区间；页号越界时回到
// 最后一页，这样候选变少或刷新后不会停在一页空白上。
func candidatePageRangeOf(total, page, size int) candidatePageRange {
	if size <= 0 {
		size = todayCandidatePageSize
	}
	pages := (total + size - 1) / size
	if pages < 1 {
		pages = 1
	}
	index := page
	if index < 0 {
		index = 0
	}
	if index >= pages {
		index = pages - 1
	}
	start := index * size
	end := start + size
	if end > total {
		end = total
	}
	return candidatePageRange{start: start, end: end, index: index, count: pages}
}

// todayCandidateHint says how the selection and the buttons of 今日候选 work;
// it shows behind the help mark of the card.
const todayCandidateHint = "点代码打开个股详情；点其他列选中行，按住 Cmd 可多选；每行可单独加入复盘和自选，选中的行可一次批量加入；候选超过 20 个时分页展示，跨页选择会保留。"

// addToReviewCardOptions is one card of the stocks a selection picked: its
// title, its table and the adder that writes them to 每日复盘 and 自选股.
type addToReviewCardOptions struct {
	// PageID is the read model of the table: the narrow window hides the
	// column that page hides.
	PageID string
	// Title is the line above the table: the list and how many it holds.
	Title func() string
	// Hint is the help text behind the ? beside the title.
	Hint string
	// Columns and Rows are the table.
	Columns []PageColumn
	Rows    func() []PageRow
	// Cell makes the content of a cell.
	Cell func(row PageRow, col PageColumn)
	// HeaderExtra adds the buttons of the page to the header row.
	HeaderExtra func()
	// Footer adds controls below the table, e.g. pagination for a long list.
	Footer func()
	// Adder writes the chosen rows; nil hides the add buttons.
	Adder *candidateAdder
	// Note is the source note of the codes the adder writes.
	Note func() string
}

// addToReviewCard draws the card of a list of selected stocks: the title with
// a help mark, the buttons that add the chosen rows to 每日复盘 and 自选股, the
// line of the last write and the table under them. 今日候选 and 今天选出了什么
// share it, so both lists add stocks to the same two places the same way.
func addToReviewCard(opts addToReviewCardOptions) {
	adder := opts.Adder
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12), style.Align(style.Center), style.Wrap(true))).Children(func() {
			ui.Text(opts.Title()).Style(shellSectionTitle)
			if adder != nil && opts.Hint != "" {
				helpMark(opts.Hint)
			}
			ui.Spacer()
			if opts.HeaderExtra != nil {
				opts.HeaderExtra()
			}
			if adder != nil {
				ui.Button("清除选择").
					Disabled(func() bool { return adder.adding.Get() || adder.chosen.Len() == 0 }).
					OnClick(adder.clear)
				ui.PrimaryButton(func() string {
					return fmt.Sprintf("批量加复盘 (%d)", adder.chosen.Len())
				}).
					Disabled(func() bool { return adder.adding.Get() || adder.chosen.Len() == 0 }).
					OnClick(func() {
						if opts.Note == nil {
							adder.addChosenNote(addToReview, "")
							return
						}
						adder.addChosenNote(addToReview, opts.Note())
					})
				ui.PrimaryButton(func() string {
					return fmt.Sprintf("批量加自选 (%d)", adder.chosen.Len())
				}).
					Disabled(func() bool { return adder.adding.Get() || adder.chosen.Len() == 0 }).
					OnClick(func() {
						if opts.Note == nil {
							adder.addChosenNote(addToWatchlist, "")
							return
						}
						adder.addChosenNote(addToWatchlist, opts.Note())
					})
			}
		})
		if adder != nil {
			ui.Show(func() bool { return adder.message.Get() != "" }, func() {
				ui.Text(func() string { return adder.message.Get() }).Style(style.Of(
					style.FontSize(shell.FontBody),
					style.TextColor(func() style.Color { return screenAddMessageColor(adder.message.Get()) }),
				))
			})
		}
		var chosen *ui.Set[string]
		if adder != nil {
			chosen = adder.chosen
		}
		// The table keeps an area of its own: in the scroll view of the
		// page a short table would otherwise collapse to the height of
		// its rows (desktop-shell spec §3).
		deskTableArea(func() {
			DeskTable(DeskTableOptions{
				PageID:  opts.PageID,
				Columns: opts.Columns,
				Rows:    opts.Rows,
				Chosen:  chosen,
				RowKey:  func(r PageRow) string { return r.Cells["code"] },
				Cell:    opts.Cell,
			})
		})
		if opts.Footer != nil {
			opts.Footer()
		}
	})
}

// todayCandidates is the table of the candidates of the day: the title with
// the count, the buttons of the batch add, then one row per candidate on the
// current page. A click on the code opens the detail page of the stock; the
// other cells choose the row, and the chosen rows are added to 每日复盘 and
// 自选股 in one batch. Each row can be added on its own too.
func todayCandidates(today func() *dashboard.Today, navigate func(string), buyer *candidateBuyer, adder *candidateAdder, page *ui.Signal[int]) {
	candidateCount := func() int {
		t := today()
		if t == nil || t.Selection == nil {
			return 0
		}
		return len(t.Selection.Candidates)
	}
	pageRange := func() candidatePageRange {
		return candidatePageRangeOf(candidateCount(), page.Get(), todayCandidatePageSize)
	}
	ui.Show(func() bool {
		t := today()
		return t != nil && t.Selection != nil && len(t.Selection.Candidates) > 0
	}, func() {
		addToReviewCard(addToReviewCardOptions{
			PageID:  PageSelection,
			Hint:    todayCandidateHint,
			Adder:   adder,
			Note:    func() string { return todayCandidateNote(today()) },
			Columns: todayCandidateColumns,
			Title: func() string {
				t := today()
				if t == nil || t.Selection == nil {
					return "今日候选"
				}
				return fmt.Sprintf("今日候选 · %d 个（%d 个可买入）",
					t.Selection.CandidateCount, t.Selection.BuyCount)
			},
			HeaderExtra: func() {
				ui.Button("复制候选代码").OnClick(func() {
					t := today()
					if t == nil || t.Selection == nil {
						return
					}
					codes := make([]string, 0, len(t.Selection.Candidates))
					for _, c := range t.Selection.Candidates {
						codes = append(codes, c.Code)
					}
					ui.Current().Clipboard().SetText(strings.Join(codes, ","))
				})
			},
			Rows: func() []PageRow {
				t := today()
				if t == nil || t.Selection == nil {
					return nil
				}
				r := pageRange()
				out := make([]PageRow, 0, r.end-r.start)
				for _, c := range t.Selection.Candidates[r.start:r.end] {
					positionCap := "—"
					if c.PositionCapPct > 0 {
						positionCap = fmt.Sprintf("%.0f%%", c.PositionCapPct)
					}
					out = append(out, pageRow(map[string]string{
						"rank":         fmt.Sprintf("#%d", c.Rank),
						"code":         c.Code,
						"action":       c.Action,
						"score":        fmt.Sprintf("%.1f", c.Score),
						"buy_window":   orDash(c.BuyWindow),
						"position_cap": positionCap,
						"date":         c.DataDate,
					}))
				}
				return out
			},
			// The action is the kernel's word in the cell and the user's
			// word on the screen (desk_labels.go). The code cell opens the
			// stock on a plain click; the other cells choose the row, so
			// the batch add can act on them.
			Cell: func(row PageRow, col PageColumn) {
				code := row.Cells["code"]
				if col.Key == "action" {
					actionBadge(deskCandidateActionLabel(row.Cells["action"]), deskCandidateActionTone(row.Cells["action"]))
					return
				}
				if col.Key == "op" {
					if buyer != nil && row.Cells["action"] == "buy" {
						ui.Button("买入").Label("买入 " + code).OnClick(func() {
							buyer.start(today(), code)
						})
					}
					if adder != nil {
						ui.Button("加复盘").Label("加复盘 " + code).
							Disabled(func() bool { return adder.adding.Get() }).
							OnClick(func() { adder.addCode(today(), code) })
						ui.Button("加自选").Label("加自选 " + code).
							Disabled(func() bool { return adder.adding.Get() }).
							OnClick(func() { adder.addCodeToWatchlist(today(), code) })
					}
					if (buyer == nil || row.Cells["action"] != "buy") && adder == nil {
						ui.Text("—")
					}
					return
				}
				if col.Key == "code" && code != "" {
					// ObserveInput hears the press without taking it, so a
					// plain click opens the stock while the table still
					// chooses the row; a Cmd-click only chooses.
					cell := deskCell(deskRow{row: row}, col, "", nil)
					cell.Style(style.Cursor(style.CursorPointer))
					cell.ObserveInput(func(ev ui.InputEvent) {
						if ev.Kind == ui.InputPointerDown && ev.Button == 0 && ev.Clicks == 1 && ev.Mods == 0 {
							openStock(navigate, code)
						}
					})
					return
				}
				deskCell(deskRow{row: row}, col, "", nil)
			},
			Footer: func() {
				ui.Show(func() bool { return pageRange().count > 1 }, func() {
					ui.Row().Style(style.Of(
						style.Width(style.Fill), style.Gap(8), style.Align(style.Center),
					)).Children(func() {
						ui.Text(func() string {
							r := pageRange()
							return fmt.Sprintf("第 %d / %d 页 · 共 %d 个候选（显示第 %d–%d 个）",
								r.index+1, r.count, candidateCount(), r.start+1, r.end)
						}).Style(shellMutedText)
						ui.Spacer()
						ui.Button("上一页").
							Disabled(func() bool { return pageRange().index == 0 }).
							OnClick(func() { page.Set(pageRange().index - 1) })
						ui.Button("下一页").
							Disabled(func() bool {
								r := pageRange()
								return r.index+1 >= r.count
							}).
							OnClick(func() { page.Set(pageRange().index + 1) })
					})
				})
			},
		})
	})
}

// todayCandidateNote is the automatic source note of a candidate added from
// 今日候选: the list it comes from and the data date.
func todayCandidateNote(t *dashboard.Today) string {
	date := ""
	if t != nil && t.Selection != nil {
		date = strings.TrimSpace(t.Selection.SnapshotDate)
		if date == "" && len(t.Selection.Candidates) > 0 {
			date = strings.TrimSpace(t.Selection.Candidates[0].DataDate)
		}
	}
	if date == "" {
		return "今日候选"
	}
	return "今日候选（" + date + "）"
}

// candidateAdder adds the stocks of a selection (今日候选, 今天选出了什么) to
// the newest trading day's 每日复盘 record and to 自选股: one stock from its
// row, or the chosen rows in one batch. It owns the chosen rows and the line
// that says what the write did. It is nil when the service cannot add them.
type candidateAdder struct {
	svc     ScreenAddService
	chosen  *ui.Set[string]
	adding  *ui.Signal[bool]
	message *ui.Signal[string]
}

func newCandidateAdder(svc any) *candidateAdder {
	addSvc, ok := svc.(ScreenAddService)
	if !ok {
		return nil
	}
	return &candidateAdder{
		svc:     addSvc,
		chosen:  ui.NewSet[string](),
		adding:  ui.NewSignal(false),
		message: ui.NewSignal(""),
	}
}

// clear empties the chosen rows.
func (a *candidateAdder) clear() {
	if a == nil {
		return
	}
	a.chosen.Clear()
}

// addTarget is where the codes of a candidate add go.
type addTarget int

const (
	addToReview addTarget = iota
	addToWatchlist
)

// add writes the codes in the background and says what the write did on the
// line under the header. Codes chosen for a batch are cleared when the write
// starts, so the next batch starts clean.
func (a *candidateAdder) add(target addTarget, codes []string, note string, clearChosen bool) {
	if a == nil || a.adding.Peek() || len(codes) == 0 {
		return
	}
	a.adding.Set(true)
	switch target {
	case addToReview:
		a.message.Set("正在添加到复盘…")
	case addToWatchlist:
		a.message.Set("正在添加到自选…")
	}
	if clearChosen {
		a.chosen.Clear()
	}
	c := currentContext()
	go func() {
		var out ScreenAddResult
		var err error
		switch target {
		case addToReview:
			out, err = a.svc.AddHitsToReview(context.Background(), codes, note)
		case addToWatchlist:
			out, err = a.svc.AddHitsToWatchlist(context.Background(), codes, note)
		}
		post := func() {
			a.adding.Set(false)
			if err != nil {
				a.message.Set("添加失败：" + err.Error())
				return
			}
			a.message.Set(out.Message)
		}
		if c != nil {
			c.Post(post)
		} else {
			post()
		}
	}()
}

// addCode adds the one candidate of a row.
func (a *candidateAdder) addCode(t *dashboard.Today, code string) {
	if a == nil || strings.TrimSpace(code) == "" {
		return
	}
	a.add(addToReview, []string{code}, todayCandidateNote(t), false)
}

// addCodeToWatchlist adds the one candidate of a row to 自选股 only.
func (a *candidateAdder) addCodeToWatchlist(t *dashboard.Today, code string) {
	if a == nil || strings.TrimSpace(code) == "" {
		return
	}
	a.add(addToWatchlist, []string{code}, todayCandidateNote(t), false)
}

// addChosenNote adds every chosen row in one write, with the source note of
// the page that called it.
func (a *candidateAdder) addChosenNote(target addTarget, note string) {
	if a == nil {
		return
	}
	codes := make([]string, 0, a.chosen.PeekLen())
	for _, key := range a.chosen.PeekKeys() {
		if code := strings.TrimSpace(key); code != "" {
			codes = append(codes, code)
		}
	}
	sort.Strings(codes)
	a.add(target, codes, note, true)
}

// addChosen adds the chosen rows of 今日候选 to 复盘.
func (a *candidateAdder) addChosen(t *dashboard.Today) {
	a.addChosenNote(addToReview, todayCandidateNote(t))
}

// addChosenToWatchlist adds the chosen rows of 今日候选 to 自选股.
func (a *candidateAdder) addChosenToWatchlist(t *dashboard.Today) {
	a.addChosenNote(addToWatchlist, todayCandidateNote(t))
}

// candidateBuyer records a buy trade for one candidate of 今日决策: it owns
// the dialog and the write, so the table only has the button that opens it.
// It is nil when the service cannot record trades.
type candidateBuyer struct {
	svc            HoldingsService
	code, name     *ui.Signal[string]
	qty            *ui.Signal[string]
	reason         *ui.Signal[string]
	open, busy     *ui.Signal[bool]
	message, error *ui.Signal[string]
}

func newCandidateBuyer(svc any) *candidateBuyer {
	hs, ok := svc.(HoldingsService)
	if !ok {
		return nil
	}
	return &candidateBuyer{
		svc:  hs,
		code: ui.NewSignal(""), name: ui.NewSignal(""),
		qty: ui.NewSignal(""), reason: ui.NewSignal(""),
		open: ui.NewSignal(false), busy: ui.NewSignal(false),
		message: ui.NewSignal(""), error: ui.NewSignal(""),
	}
}

// start opens the dialog for one candidate; the trade uses the current price.
func (b *candidateBuyer) start(t *dashboard.Today, code string) {
	if b == nil || t == nil || t.Selection == nil {
		return
	}
	b.code.Set(code)
	b.name.Set("")
	b.qty.Set("100")
	b.reason.Set("")
	b.message.Set("")
	b.error.Set("")
	b.open.Set(true)
}

// submit writes the buy in the background: the window never waits on the
// write lock, and the dialog closes only when the write landed.
func (b *candidateBuyer) submit() {
	if b == nil || b.busy.Peek() {
		return
	}
	qty, err := strconv.Atoi(strings.TrimSpace(b.qty.Peek()))
	if err != nil || qty <= 0 {
		b.error.Set("数量必须是正整数")
		return
	}
	in := TradeInput{
		Code: strings.TrimSpace(b.code.Peek()), Name: strings.TrimSpace(b.name.Peek()),
		Action: "buy", Quantity: qty,
		Reason: strings.TrimSpace(b.reason.Peek()),
	}
	b.busy.Set(true)
	b.message.Set("正在写入成交…")
	b.error.Set("")
	c := ui.Current()
	svc := b.svc
	go func() {
		writeErr := svc.RecordTrade(context.Background(), in)
		c.Post(func() {
			b.busy.Set(false)
			b.message.Set("")
			if writeErr != nil {
				b.error.Set("记录买入成交失败：" + writeErr.Error())
				return
			}
			b.error.Set("")
			b.open.Set(false)
		})
	}()
}

// dialog is the form of one buy: the code of the candidate, the price, the
// quantity and an optional reason.
func (b *candidateBuyer) dialog() {
	FormDialog(b.open, "记录买入成交", "按当前价成交；写入模拟账户后，持仓随之汇总。", func() {
		ui.Text(func() string {
			name := strings.TrimSpace(b.name.Peek())
			if name == "" {
				return b.code.Peek()
			}
			return b.code.Peek() + " " + name
		}).Style(style.Of(style.FontWeight(style.Bold), style.TextColor(shell.Text)))
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12), style.Wrap(true), style.Align(style.Center))).Children(func() {
			ui.TextInput(b.qty).Placeholder("数量").Label("数量")
			ui.TextInput(b.reason).Placeholder("原因（可选）").Label("原因")
		})
		feedbackLine(b.message, b.error)
	}, func() {
		FormDialogFoot(func() {
			ui.Button("取消").Disabled(func() bool { return b.busy.Get() }).OnClick(func() {
				b.message.Set("")
				b.error.Set("")
				b.open.Set(false)
			})
			ui.PrimaryButton(func() string {
				if b.busy.Get() {
					return "记录中…"
				}
				return "记录"
			}).Disabled(func() bool { return b.busy.Get() }).OnClick(b.submit)
		})
	})
}

// todayRunDetails is the work log of the day: every line says how many
// stocks were scanned and why the others were left out, with the number
// and the saying apart. It is closed when the page opens: the log is the
// detail of a day the user asks for, not its summary.
func todayRunDetails(today func() *dashboard.Today) {
	open := ui.NewSignal(false)
	ui.Show(func() bool {
		t := today()
		return t != nil && t.WorkLog.Available && len(t.WorkLog.Lines) > 0
	}, func() {
		collapsibleCard("运行记录", "上一次选股扫了多少只、各因为什么被排除。", open, func() {
			ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8))).Children(func() {
				ui.For(func() []dashboard.WorkLogLine { return today().WorkLog.Lines },
					func(l dashboard.WorkLogLine) string { return l.Key },
					func(l dashboard.WorkLogLine) {
						ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12), style.Align(style.Center))).Children(func() {
							ui.Text(l.Label).Style(style.Of(
								style.Width(120),
								style.FontSize(shell.FontBody),
								style.TextColor(shell.Text),
							))
							ui.Text(strconv.Itoa(l.Value)).Style(style.Of(
								style.FontSize(shell.FontBody),
								style.Font(monoFont),
								style.TextColor(todayLogToneColor(l.Tone)),
							))
							ui.Text(l.Detail).Style(shellMutedText)
						})
					})
			})
		})
	})
}

// todayLogToneColor is the colour of a number of the work log: a positive
// count is green, a warning one is amber.
func todayLogToneColor(tone string) style.Color {
	switch tone {
	case "positive":
		return shell.StatusOK
	case "warning":
		return shell.StatusAttention
	default:
		return shell.Text
	}
}

// todayExclusionCount is one reason and how many stocks it left out.
type todayExclusionCount struct {
	key   string
	label string
	count int
}

// todayExclusionCounts are the reasons of this run, most first.
func todayExclusionCounts(t *dashboard.Today) []todayExclusionCount {
	if t == nil || t.Selection == nil {
		return nil
	}
	out := make([]todayExclusionCount, 0, len(t.Selection.ExclusionCounts))
	for code, count := range t.Selection.ExclusionCounts {
		out = append(out, todayExclusionCount{key: code, label: deskExclusionReasonLabel(code), count: count})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].count != out[j].count {
			return out[i].count > out[j].count
		}
		return out[i].key < out[j].key
	})
	return out
}

// todayLine is one line of a list: its key and its text.
type todayLine struct {
	key  string
	text string
}

// todayExclusionSamples are a few of the stocks that were left out, with the
// reason and what the kernel said about it.
func todayExclusionSamples(t *dashboard.Today) []todayLine {
	if t == nil || t.Selection == nil {
		return nil
	}
	out := make([]todayLine, 0, len(t.Selection.SampleExclusions))
	for i, x := range t.Selection.SampleExclusions {
		out = append(out, todayLine{
			key: strconv.Itoa(i),
			text: fmt.Sprintf("%s %s：%s", orDash(x.Code),
				deskExclusionReasonLabel(x.ReasonCode), x.Detail),
		})
	}
	return out
}

// todayExclusions is what the run left out: how many per reason and a few
// samples. The 「查看排除原因」 of the conclusion opens this card, so that
// the action really takes the user where it says.
func todayExclusions(today func() *dashboard.Today, open *ui.Signal[bool]) {
	ui.Show(func() bool {
		t := today()
		return t != nil && t.Selection != nil && len(t.Selection.ExclusionCounts) > 0
	}, func() {
		collapsibleCard("排除原因", "没有进候选的股票，各因为什么被排除。", open, func() {
			ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8))).Children(func() {
				ui.For(func() []todayExclusionCount { return todayExclusionCounts(today()) },
					func(e todayExclusionCount) string { return e.key },
					func(e todayExclusionCount) {
						ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12), style.Align(style.Center))).Children(func() {
							ui.Text(e.label).Style(style.Of(
								style.Width(180),
								style.FontSize(shell.FontBody),
								style.TextColor(shell.Text),
							))
							ui.Text(strconv.Itoa(e.count)).Style(style.Of(
								style.FontSize(shell.FontBody),
								style.Font(monoFont),
								style.TextColor(shell.Text),
							))
						})
					})
				ui.Show(func() bool { return len(todayExclusionSamples(today())) > 0 }, func() {
					ui.Text("样本").Style(shellBodyText)
					ui.For(func() []todayLine { return todayExclusionSamples(today()) },
						func(l todayLine) string { return l.key },
						func(l todayLine) {
							ui.Text(l.text).Style(shellMutedText)
						})
				})
			})
		})
	})
}

// todayDataTools is the data and the tools: syncing the quotes, loading the
// example methods, running the selection and the sell-side decision by hand.
// It is closed when the page opens: daily work does not need it, and a day
// that needs it says so in the conclusion above.
func todayDataTools(today func() *dashboard.Today, h todayHandlers, codes *ui.Signal[string], running *ui.Signal[bool]) {
	open := ui.NewSignal(false)
	collapsibleCard("数据与工具", "同步行情、载入示例方法、手动重跑选股与持仓判断。", open, func() {
		ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12))).Children(func() {
			ui.Text("同步数据").Style(shellBodyText)
			ui.Text("同步日线后会自动更新今日快照；首次使用请点「一键初始化」：证券主数据 → 全市场日线 → 今日快照。").Style(shellMutedText)
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space8), style.Align(style.Center), style.Wrap(true))).Children(func() {
				ui.TextInput(codes).Placeholder("000001,600519").Label("同步代码输入")
				ui.PrimaryButton("同步数据").Disabled(func() bool { return running.Get() }).OnClick(h.startSync)
				ui.PrimaryButton("一键初始化").Disabled(func() bool { return running.Get() }).OnClick(h.startAll)
				ui.Button("取消同步").Disabled(func() bool { return !running.Get() }).OnClick(func() {
					if h.sync != nil {
						h.sync.Cancel()
					}
				})
			})
			ui.Text("手动运行").Style(shellBodyText)
			todayRunRow("运行选股", "在最新 frozen + ready 快照上运行全部可信方法。", "运行选股", h.runSelection)
			todayRunRow("运行持仓判断", "基于真实持仓与最新 frozen 快照生成不可变卖出决策。", "运行持仓判断", h.runPositionDecision)
		})
	})
}

// todayRunRow is one run the user starts by hand: what it is, the button
// that starts it, and where it says what it did.
func todayRunRow(title, hint, button string, run func()) {
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(shell.Space12), style.Align(style.Center), style.Wrap(true))).Children(func() {
		ui.Text(title).Style(shellBodyText)
		helpMark(hint)
		ui.Spacer()
		ui.PrimaryButton(button).OnClick(run)
	})
}

// SellQueuePage is the 持仓卖出 page: the meta line of the last decision
// run, then one card per decision. The confirmation of a decision asks
// the kernel to record the trade (desktop-shell spec §3, states.md).
func SellQueuePage(svc DashboardService) shell.Page {
	return sellQueuePage(svc, nil)
}

// sellQueuePage is SellQueuePage with the optional run card: when the
// service runs the decision itself, the page offers the button that starts
// it.
func sellQueuePage(svc DashboardService, runner PositionRunner) shell.Page {
	return func(string) {
		revision := ui.NewSignal(0)
		queue := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (SellQueue, error) {
			return svc.SellQueue(ctx)
		})
		refresh := func() { revision.Update(func(n int) int { return n + 1 }) }

		// The page fills the window: the header with its actions stays
		// and the decisions under it scroll, so that a short window
		// reaches the last one.
		ui.Column().Style(style.Of(shellPageStyle, style.Grow(1), style.MinHeight(0))).Children(func() {
			followData(refresh)
			PageHeader("持仓卖出", nil)
			ui.ScrollView().Style(style.Of(
				style.Width(style.Fill),
				style.Grow(1),
				style.MinHeight(0),
				style.Gap(16),
			)).Children(func() {
				OfflineBanner(svc)
				if runner != nil {
					positionActionCard(runner, refresh)
				}
				ui.Errored(func(err error, reset func()) {
					ErrorState(err, reset)
				}, func() {
					ui.Loading(func() {
						LoadingRows(3)
					}, func() {
						sellQueueMeta(queue)
						ui.Show(func() bool { return len(queue.Get().Decisions) == 0 }, func() {
							EmptyState("暂无持仓决策", sellQueueEmptyNote(queue.Get()), nil)
						})
						ui.Show(func() bool { return len(queue.Get().Decisions) > 0 }, func() {
							// The queue keeps an area of its own: in the
							// scroll view of the page a queue of one
							// decision would otherwise have no height
							// (desktop-shell spec §3).
							ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.MinHeight(300))).Children(func() {
								ui.For(func() []SellDecision { return sortedSellDecisions(queue.Get().Decisions) },
									func(d SellDecision) string { return sellDecisionKey(d) },
									func(d SellDecision) {
										sellDecisionCard(d, refresh, svc)
									})
							})
						})
					})
				})
			})
		})
	}
}

// sellQueueMeta is the line of the run's meta facts: which run, which
// snapshot, which engine, how many decisions.
func sellQueueMeta(queue *ui.Async[SellQueue]) {
	ui.Text(func() string {
		q := queue.Get()
		created := "未知"
		if !q.CreatedAt.IsZero() {
			created = q.CreatedAt.Format(dateLayout)
		}
		return fmt.Sprintf("决策运行 %s · 行情日 %s · 引擎 %s · 决策 %d 条 · %s",
			q.ID, q.SnapshotDate, q.EngineVersion, len(q.Decisions), created)
	}).Style(shellMutedText)
}

// sellQueueEmptyNote is the hint of the empty state of the sell queue: the
// note of the read model, or the way out when it has none.
func sellQueueEmptyNote(q SellQueue) string {
	if strings.TrimSpace(q.Note) != "" {
		return q.Note
	}
	return "执行 `tongstock position decide` 后在这里展示。"
}

// sellDecisionCard is one decision of the queue: the action it names as
// a badge in the colour of that action's status, its numbers in the
// color of the market (涨红跌绿, ADR-0001), the ids it rests on and the
// partitions of its reasoning.
func sellDecisionCard(d SellDecision, refresh func(), svc any) {
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Align(style.Center), style.Wrap(true))).Children(func() {
			// The action is a state of the position, so it shows as a
			// badge in the colour of that state, in the Chinese the user
			// reads (desk_labels.go).
			actionBadge(deskActionLabel(d.Action), deskActionTone(d.Action))
			ui.Show(func() bool { return d.Inferred }, func() {
				ui.Text("（推断）").Style(shellMutedText)
			})
			ui.Text(d.Code).Style(shellMonoText)
			ui.Text(d.Name).Style(shellBodyText)
			ui.Show(func() bool { return strings.TrimSpace(d.Priority) != "" }, func() {
				ui.Text("优先级 " + deskPriorityLabel(d.Priority)).Style(shellMutedText)
			})
			ui.Spacer()
			sellTradeAction(d, refresh, svc)
		})
		ui.Text(func() string {
			return fmt.Sprintf("数量 %d · 成本 %.2f · 现价 %.2f · 收益 %+.2f%%", d.Quantity, d.Cost, d.CurrentPrice, d.ReturnPct)
		}).Style(style.Of(
			style.FontSize(shell.FontBody),
			style.TextColor(func() style.Color {
				switch {
				case d.ReturnPct > 0:
					return shell.PriceUp
				case d.ReturnPct < 0:
					return shell.PriceDown
				default:
					return shell.PriceFlat
				}
			}),
			style.Font(monoFont),
		))
		ui.Text(func() string {
			return fmt.Sprintf("时限 %s · 价格时间 %s · 可执行 %s",
				d.Deadline, d.PriceTime, deskBoolLabel(d.Executable))
		}).Style(shellMutedText)
		sellDecisionBasisLine(d)
		sellDecisionLine("约束", func() string { return d.Constraint })
		sellDecisionJoinedLine("事实", func() []string {
			parts := make([]string, 0, len(d.Facts))
			for _, fact := range d.Facts {
				parts = append(parts, fact.Detail)
			}
			return parts
		})
		sellDecisionJoinedLine("反证", func() []string { return d.CounterEvidence })
		ui.Show(func() bool { return d.Explanation != "" }, func() {
			ui.Text(func() string { return d.Explanation }).Style(shellMutedText)
		})
	})
}

// sellTradeAction is what the user may do with a decision. Only a
// decision to reduce or exit that the run says is executable has a trade
// behind it; everything else has nothing to record, and the page says so
// instead of offering one (desktop-shell spec §3).
func sellTradeAction(d SellDecision, refresh func(), svc any) {
	key := deskEnumKey(d.Action)
	if !d.Executable || (key != "reduce" && key != "exit") {
		ui.Button("暂不操作").Disabled(true)
		return
	}
	open := ui.NewSignal(false)
	qtySig := ui.NewSignal(strconv.Itoa(d.Quantity))
	message := ui.NewSignal("")
	failure := ui.NewSignal("")
	recording := ui.NewSignal(false)

	// record takes the values the user typed on the window thread,
	// then writes in the background: the confirmation never waits on
	// the write lock.
	record := func() {
		if recording.Peek() {
			return
		}
		qty, err := strconv.Atoi(strings.TrimSpace(qtySig.Peek()))
		if err != nil || qty <= 0 {
			failure.Set("数量必须是正整数")
			return
		}
		hs, ok := svc.(HoldingsService)
		if !ok {
			failure.Set("内核不可用，无法记录成交")
			return
		}
		in := TradeInput{
			Code: d.Code, Name: d.Name, Action: "sell",
			Quantity: qty, Reason: "持仓卖出决策",
		}
		recording.Set(true)
		message.Set("正在写入成交…")
		failure.Set("")
		c := ui.Current()
		go func() {
			writeErr := hs.RecordTrade(context.Background(), in)
			c.Post(func() {
				recording.Set(false)
				message.Set("")
				if writeErr != nil {
					failure.Set("记录卖出成交失败：" + writeErr.Error())
					return
				}
				failure.Set("")
				open.Set(false)
				if refresh != nil {
					refresh()
				}
			})
		}()
	}

	// The decision got here only as one the run says may be executed:
	// what it says 可执行 是 is the line of facts under the card.
	ui.Button("记录卖出成交").OnClick(func() { open.Set(true) })
	ui.Dialog(open, func(panel ui.Element) {
		ui.Text("记录卖出成交").Style(shellSectionTitle)
		ui.Text(func() string { return fmt.Sprintf("按当前价 %.2f 成交", d.CurrentPrice) }).Style(shellMutedText)
		ui.TextInput(qtySig).Label("数量")
		ui.Show(func() bool { return message.Get() != "" }, func() {
			ui.Text(func() string { return message.Get() }).Style(shellMutedText)
		})
		ui.Show(func() bool { return failure.Get() != "" }, func() {
			ui.Text(func() string { return failure.Get() }).Style(shellErrorText)
		})
		ui.Row().Style(style.Of(style.Gap(8), style.Justify(style.End))).Children(func() {
			ui.Button("取消").OnClick(func() { open.Set(false) })
			ui.Button("确认").Disabled(func() bool { return recording.Get() }).OnClick(record)
		})
	})
}

// deskIDWidth is how many characters of an id a page shows: the rest is
// in the tooltip of the text.
const deskIDWidth = 8

// deskShortID is an id as a page shows it: its first deskIDWidth
// characters. The whole id is the tooltip of the text, so nothing of it
// is lost.
func deskShortID(id string) string {
	runes := []rune(strings.TrimSpace(id))
	if len(runes) <= deskIDWidth {
		return string(runes)
	}
	return string(runes[:deskIDWidth])
}

// sellDecisionBasis is one id a decision rests on: what it names in the
// run and the id itself.
type sellDecisionBasis struct{ label, id string }

// sellDecisionBases lists the ids a decision rests on: the ones it has,
// in the order the run writes them.
func sellDecisionBases(d SellDecision) []sellDecisionBasis {
	all := []sellDecisionBasis{
		{"行情基准", d.SnapshotID},
		{"方法", d.MethodID},
		{"版本", d.MethodVersionID},
		{"选股", d.SelectionRunID},
	}
	out := make([]sellDecisionBasis, 0, len(all))
	for _, basis := range all {
		if strings.TrimSpace(basis.id) != "" {
			out = append(out, basis)
		}
	}
	return out
}

// sellDecisionBasisLine is the line of the ids a decision rests on: the
// first few characters of each, the whole one where the pointer rests,
// and one button that copies them all.
func sellDecisionBasisLine(d SellDecision) {
	bases := sellDecisionBases(d)
	ui.Show(func() bool { return len(bases) > 0 }, func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Align(style.Center), style.Wrap(true))).Children(func() {
			ui.Text("依据").Style(shellMutedText)
			for _, basis := range bases {
				ui.Text(basis.label).Style(shellMutedText)
				ui.Text(deskShortID(basis.id)).Style(shellMonoText).Tooltip(basis.id)
			}
			ui.Button("复制").OnClick(func() {
				lines := make([]string, 0, len(bases))
				for _, basis := range bases {
					lines = append(lines, basis.label+" "+basis.id)
				}
				ui.Current().Clipboard().SetText(strings.Join(lines, "\n"))
			})
		})
	})
}

// sellDecisionLine is one partition of a decision card, shown only when
// the read model has content for it.
func sellDecisionLine(label string, content func() string) {
	ui.Show(func() bool { return strings.TrimSpace(content()) != "" }, func() {
		ui.Text(func() string { return label + ": " + content() }).Style(shellMutedText)
	})
}

// sellDecisionJoinedLine is one partition whose lines the read model gives
// as a list.
func sellDecisionJoinedLine(label string, parts func() []string) {
	ui.Show(func() bool { return len(parts()) > 0 }, func() {
		ui.Text(func() string { return label + ": " + strings.Join(parts(), "；") }).Style(shellMutedText)
	})
}

// sortedSellDecisions orders decisions by action then priority.
func sortedSellDecisions(in []SellDecision) []SellDecision {
	out := append([]SellDecision(nil), in...)
	// simple stable-ish sort by action then priority
	for i := 1; i < len(out); i++ {
		for j := i; j > 0; j-- {
			if sellDecisionLess(out[j-1], out[j]) {
				break
			}
			out[j-1], out[j] = out[j], out[j-1]
		}
	}
	return out
}

func sellDecisionLess(a, b SellDecision) bool {
	if a.Action != b.Action {
		return a.Action < b.Action
	}
	return a.Priority < b.Priority
}

// collapsibleCard is a card whose body the user opens and closes: the
// title says which group of the page it is, and the button says what
// clicking it does, so that two groups of one page are never named the
// same way. A page that opens on one group keeps the others closed.
func collapsibleCard(title, hint string, open *ui.Signal[bool], body func()) {
	ui.Column().Style(shellCardStyle).Children(func() {
		cardTitleRow(title, hint, func() {
			ui.Button(func() string {
				if open.Get() {
					return "收起" + title
				}
				return "展开" + title
			}).OnClick(func() { open.Set(!open.Peek()) })
		})
		ui.Show(func() bool { return open.Get() }, func() {
			ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(8))).Children(body)
		})
	})
}

// deskTableArea is one table of a page in an area of its own: the height
// keeps a short table from collapsing to the height of its rows in the
// scroll view of the page (desktop-shell spec §3).
func deskTableArea(body func()) {
	ui.Column().Style(style.Of(style.Width(style.Fill), style.MinHeight(300))).Children(body)
}
