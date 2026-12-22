package desktop

// 「本次用了哪些方法」：把选股页和方法库连起来的那一块。
//
// 它回答一个具体的问题：今天这一轮选股，是哪些方法在起作用，各自命中了
// 多少只。数据全部来自最近一次选股运行的真实记录和本地方法库；页面不
// 自己造方法，也不拿方法库里「在用」的方法冒充本次参与的方法。

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
	"github.com/sjzsdu/tongstock/internal/methodregistry"
)

// SelectionMethodsView 是「本次用了哪些方法」的读模型。
type SelectionMethodsView struct {
	// RunID 是这次运行的编号；RunDate 是它用的行情日。
	RunID   string
	RunDate string
	// ScannedStocks 是这次运行扫描的股票数；Candidates 是它选出的候选数。
	ScannedStocks int
	Candidates    int
	// Methods 是参与这次运行的方法：它们通过了资格检查，并各自命中多少只。
	Methods []SelectionMethodUse
	// Note 是这次运行没有方法参与时的那句话（这是结论，不是故障）。
	Note string
}

// SelectionMethodUse 是一个方法在这次运行里的角色。
type SelectionMethodUse struct {
	ID     string
	Name   string
	Status string
	Hits   int
	Codes  []string
}

// SelectionMethodsService 是选股页上那一块的数据源。
type SelectionMethodsService interface {
	SelectionMethods(ctx context.Context) (SelectionMethodsView, error)
}

// SelectionMethods 读出最近一次选股运行里参与的方法，以及它们各自命中
// 了多少只。
//
// 方法名单按可信度取：
//  1. 运行记录里的 eligible_method_ids —— 本次真正参与了扫描的方法；
//  2. 候选的触发器 —— 命中的方法；旧版本的运行没有记录名单时用它。
//
// 两者都没有时，如实说「这次运行没有记录方法名单」，不用方法库里的状态
// 去推测谁参与了。
func (f *Facade) SelectionMethods(ctx context.Context) (SelectionMethodsView, error) {
	if f.selectionRepo == nil {
		return SelectionMethodsView{}, nil
	}
	runs, err := f.selectionRepo.List(ctx, "", "", 1)
	if err != nil {
		return SelectionMethodsView{}, fmt.Errorf("读取选股运行失败: %w", err)
	}
	if len(runs) == 0 || runs[0] == nil {
		return SelectionMethodsView{Note: "还没有选股运行。跑一次选股，这里就会列出参与这次运行的方法。"}, nil
	}
	run := runs[0]
	view := SelectionMethodsView{
		RunID: run.ID, RunDate: run.SnapshotDate,
		ScannedStocks: run.ScannedStocks, Candidates: run.CandidateCount,
	}
	hits := map[string][]string{}
	names := map[string]string{}
	for _, c := range run.Candidates {
		for _, t := range c.Triggers {
			hits[t.MethodID] = append(hits[t.MethodID], c.Code)
			if t.MethodName != "" {
				names[t.MethodID] = t.MethodName
			}
		}
	}
	ids := append([]string{}, run.EligibleMethodIDs...)
	if len(ids) == 0 {
		for id := range hits {
			ids = append(ids, id)
		}
		sort.Strings(ids)
	}
	cards := map[string]methodregistry.Card{}
	if f.methodRepo != nil {
		if registry, err := methodregistry.New(f.methodRepo); err == nil {
			if list, err := registry.Cards(ctx, methodregistry.Query{Limit: 500}); err == nil {
				for _, card := range list {
					cards[card.ID] = card
				}
			}
		}
	}
	for _, id := range ids {
		use := SelectionMethodUse{ID: id, Hits: len(hits[id]), Codes: hits[id]}
		if card, ok := cards[id]; ok {
			use.Name = card.Name
			use.Status = string(card.Status)
		}
		if use.Name == "" {
			use.Name = names[id]
		}
		if use.Name == "" {
			use.Name = id
		}
		view.Methods = append(view.Methods, use)
	}
	if len(view.Methods) == 0 {
		view.Note = fmt.Sprintf(
			"行情日 %s 的这次选股有 0 个方法通过验证，所以没有候选 —— 原因在方法库，不在行情。去「我的选股方法」载入内置示例方法或重跑验证，再回来运行选股。",
			view.RunDate)
	}
	return view, nil
}

// selectionMethodsCard 是选股页上「本次用了哪些方法」那一块。
//
// 它跟着选股页一起刷新：跑完一次选股，这一块立刻显示新的方法名单。
func selectionMethodsCard(svc SelectionMethodsService, revision *ui.Signal[int], navigate func(string)) {
	view := ui.NewAsync(func() int { return revision.Get() }, func(ctx context.Context, _ int) (*SelectionMethodsView, error) {
		v, err := svc.SelectionMethods(ctx)
		if err != nil {
			return nil, err
		}
		return &v, nil
	})
	ui.Column().Style(shellCardStyle).Children(func() {
		ui.Text("本次用了哪些方法").Style(shellSectionTitle)
		ui.Text("来自最近一次选股运行的真实记录；点方法名打开它自己的页面。").Style(shellMutedText)
		ui.Errored(func(err error, reset func()) {
			ErrorState(err, reset)
		}, func() {
			ui.Loading(func() {
				LoadingRows(2)
			}, func() {
				// 读取放在被跟踪的地方：运行落地后这一块重做一次，
				// 方法名单才是最新的。
				ui.Dynamic(func() {
					v := view.Get()
					if v == nil {
						return
					}
					selectionMethodsList(*v, navigate)
				})
			})
		})
	})
}

// selectionMethodsList 是那一块里的名单：这次运行参与了哪些方法，各自
// 命中了多少只，点名字打开它自己的页面。
func selectionMethodsList(v SelectionMethodsView, navigate func(string)) {
	if v.Note != "" {
		ui.Text(v.Note).Style(shellMutedText)
		if v.RunID != "" && navigate != nil {
			ui.Button("去我的选股方法").OnClick(func() { navigate(shell.RouteMethods) })
		}
		return
	}
	ui.Text(selectionMethodsHeader(v)).Style(shellMutedText)
	if len(v.Methods) == 0 {
		ui.Text("这次运行没有记录参与的方法名单（较早的运行记录里没有这一项）。").Style(shellMutedText)
		return
	}
	for _, m := range v.Methods {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(12), style.Align(style.Center))).Children(func() {
			name := ui.Text(m.Name)
			if navigate != nil && m.ID != "" {
				name.OnClick(func() { navigate(shell.MethodPath(m.ID)) })
				name.Style(style.Of(
					style.FontSize(shell.FontBody),
					style.TextColor(shell.Primary),
					style.Cursor(style.CursorPointer),
				)).Tooltip("打开方法详情")
			} else {
				name.Style(shellBodyText)
			}
			if m.Status != "" {
				label, tone := deskMethodStatus(m.Status)
				actionBadge(label, tone)
			}
			ui.Spacer()
			ui.Text(selectionMethodHitLine(m)).Style(shellMutedText)
		})
	}
}

// selectionMethodsHeader 是那一块的抬头：这次运行的行情日、扫描量、候选
// 数和参与的方法数。
func selectionMethodsHeader(v SelectionMethodsView) string {
	parts := []string{}
	if v.RunDate != "" {
		parts = append(parts, "行情日 "+v.RunDate)
	}
	if v.ScannedStocks > 0 {
		parts = append(parts, fmt.Sprintf("扫描 %d 只", v.ScannedStocks))
	}
	if v.Candidates > 0 {
		parts = append(parts, fmt.Sprintf("%d 个候选", v.Candidates))
	}
	parts = append(parts, fmt.Sprintf("%d 个方法参与", len(v.Methods)))
	return strings.Join(parts, " · ")
}

// selectionMethodHitLine 是每个方法命中那一行。
func selectionMethodHitLine(m SelectionMethodUse) string {
	if m.Hits == 0 {
		return "这次没有命中候选"
	}
	codes := m.Codes
	suffix := ""
	if len(codes) > 5 {
		codes = codes[:5]
		suffix = "…"
	}
	return fmt.Sprintf("命中 %d 只（%s%s）", m.Hits, strings.Join(codes, "、"), suffix)
}
