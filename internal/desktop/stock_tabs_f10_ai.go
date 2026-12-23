package desktop

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// The AI beautification of an F10 column, as the page shows it.
//
// Every column keeps a state of its own: beautifying one column does not
// disturb another, and the plan of a column stays where it was left.
// The plan is kept on the disk as well, so that the reader finds it again
// after the app is closed — and so that a column which has changed since can
// be told apart from one which has not.

// What the beautification of a column is doing.
const (
	f10BeautyIdle    = ""
	f10BeautyRunning = "running"
	f10BeautyDone    = "done"
	f10BeautyFailed  = "failed"
)

// Which face of a column the reader is looking at.
const (
	// f10ViewSource is the column as TDX wrote it.
	f10ViewSource = 0
	// f10ViewBeauty is the beautified face of the column.
	f10ViewBeauty = 1
)

// f10BeautyState is the state of the beautification of one column.
type f10BeautyState struct {
	mu     sync.Mutex
	status string
	view   F10BeautifyView
	err    string
	// sourceHash is the fingerprint of the column the plan was made from:
	// the plan is out of date when the column no longer has that
	// fingerprint.
	sourceHash string
	// model is the model which made the plan.
	model string
	// version tells the plans apart. A second beautification of the same
	// column is a new plan, and the page draws it again.
	version int
	// rev wakes the page when the state changes.
	rev *ui.Signal[int]
}

// companyBeautyStates keeps the state of every F10 column.
type companyBeautyStates struct {
	mu     sync.Mutex
	blocks map[string]*f10BeautyState
}

// of is the state of a column: the same one every time, so that the plan of
// a column stays where it was left.
func (c *companyBeautyStates) of(block string) *f10BeautyState {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.blocks == nil {
		c.blocks = map[string]*f10BeautyState{}
	}
	state, ok := c.blocks[block]
	if !ok {
		state = &f10BeautyState{rev: ui.NewSignal(0)}
		c.blocks[block] = state
	}
	return state
}

// companyViewModes keeps which face every F10 column is showing: each
// column has a face of its own, so that one column does not turn the other.
type companyViewModes struct {
	mu      sync.Mutex
	signals map[string]*ui.Signal[int]
}

// of is the face of a column: the same one every time, so that the column
// comes back to the face it was left in.
func (c *companyViewModes) of(block string) *ui.Signal[int] {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.signals == nil {
		c.signals = map[string]*ui.Signal[int]{}
	}
	sig, ok := c.signals[block]
	if !ok {
		sig = ui.NewSignal(f10ViewSource)
		c.signals[block] = sig
	}
	return sig
}

// f10BeautySnapshot is what the page shows of the beautification.
type f10BeautySnapshot struct {
	Status string
	View   F10BeautifyView
	Err    string
	// SourceHash is the fingerprint of the column the plan was made from.
	SourceHash string
	// Model is the model which made the plan.
	Model string
	// Version tells the plans apart.
	Version int
}

// peek is the state of the column without following it: the page reads it
// where it does not wait for a change — in a body that is made again when
// something else changes.
func (s *f10BeautyState) peek() f10BeautySnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return f10BeautySnapshot{
		Status:     s.status,
		View:       s.view,
		Err:        s.err,
		SourceHash: s.sourceHash,
		Model:      s.model,
		Version:    s.version,
	}
}

// snapshot reads the state of the column and wakes the page when it changes.
func (s *f10BeautyState) snapshot() f10BeautySnapshot {
	s.rev.Get()
	s.mu.Lock()
	defer s.mu.Unlock()
	return f10BeautySnapshot{
		Status:     s.status,
		View:       s.view,
		Err:        s.err,
		SourceHash: s.sourceHash,
		Model:      s.model,
		Version:    s.version,
	}
}

// begin marks the beautification of the column as running.
func (s *f10BeautyState) begin() {
	s.mu.Lock()
	s.status, s.err = f10BeautyRunning, ""
	s.mu.Unlock()
	s.rev.Set(s.rev.Peek() + 1)
}

// finish keeps the plan of the column, or the reason there is none.
func (s *f10BeautyState) finish(result F10BeautifyResult, err error) {
	s.mu.Lock()
	s.status, s.view, s.err = f10BeautyDone, result.View, ""
	s.sourceHash, s.model = result.SourceHash, result.Model
	s.version++
	if err != nil {
		s.status, s.view, s.err = f10BeautyFailed, F10BeautifyView{}, err.Error()
	}
	s.mu.Unlock()
	s.rev.Set(s.rev.Peek() + 1)
}

// f10BeautifyLive is what this round of the beautification of the column
// that is showing is doing.
func f10BeautifyLive(data *stockTabData) f10BeautySnapshot {
	block := strings.TrimSpace(data.company.Get().Block)
	if block == "" {
		return f10BeautySnapshot{}
	}
	return data.sources.companyBeauty.of(block).snapshot()
}

// f10BeautifyLivePeek is the state of the column that is showing, read
// without following it.
func f10BeautifyLivePeek(data *stockTabData) f10BeautySnapshot {
	block := strings.TrimSpace(data.company.Peek().Block)
	if block == "" {
		return f10BeautySnapshot{}
	}
	return data.sources.companyBeauty.of(block).peek()
}

// f10BeautifyPlanPeek is the plan the page shows, read without following
// it: the page follows the plan where it watches for it, and reads the
// plan itself where it draws it.
func f10BeautifyPlanPeek(data *stockTabData) (F10BeautifyView, string, bool) {
	live := f10BeautifyLivePeek(data)
	if live.Status == f10BeautyDone {
		return live.View, live.SourceHash, true
	}
	saved := data.company.Peek().Saved
	if saved.Saved {
		return saved.Result.View, saved.Result.SourceHash, true
	}
	return F10BeautifyView{}, "", false
}

// f10BeautifyStored is the plan which was kept for the column that is
// showing: the reader finds it again after the app is closed.
func f10BeautifyStored(data *stockTabData) F10BeautifySaved {
	return data.company.Get().Saved
}

// f10BeautifyPlan is the plan the page shows: this round first, the plan
// which was kept when this round has none yet.
func f10BeautifyPlan(data *stockTabData) (F10BeautifyView, string, bool) {
	live := f10BeautifyLive(data)
	if live.Status == f10BeautyDone {
		return live.View, live.SourceHash, true
	}
	saved := f10BeautifyStored(data)
	if saved.Saved {
		return saved.Result.View, saved.Result.SourceHash, true
	}
	return F10BeautifyView{}, "", false
}

// f10BeautifyHasPlan tells whether there is a plan to look at.
func f10BeautifyHasPlan(data *stockTabData) bool {
	_, _, ok := f10BeautifyPlan(data)
	return ok
}

// f10BeautifyStatus is what the beautification of the column that is
// showing is doing.
func f10BeautifyStatus(data *stockTabData) string {
	live := f10BeautifyLive(data)
	if live.Status == f10BeautyRunning || live.Status == f10BeautyFailed {
		return live.Status
	}
	if f10BeautifyHasPlan(data) {
		return f10BeautyDone
	}
	return f10BeautyIdle
}

// f10BeautifyError is why the beautification of the column that is showing
// did not work.
func f10BeautifyError(data *stockTabData) string {
	return f10BeautifyLive(data).Err
}

// f10BeautifyStale tells that the plan on the page no longer matches the
// column: the F10 column has changed since the plan was made, and the plan
// therefore says something the column no longer says.
func f10BeautifyStale(data *stockTabData) bool {
	_, hash, ok := f10BeautifyPlan(data)
	if !ok || hash == "" {
		return false
	}
	return hash != f10SourceHash(data.company.Get().Content.Text)
}

// f10BeautifyVersion tells the plans apart, so that the page draws the new
// one: a plan which is the same state as the one before it would otherwise
// stay on the screen as it was.
func f10BeautifyVersion(data *stockTabData) string {
	block := strings.TrimSpace(data.company.Get().Block)
	if block == "" {
		return ""
	}
	live := data.sources.companyBeauty.of(block).snapshot()
	if live.Status == f10BeautyDone {
		return fmt.Sprintf("live|%d", live.Version)
	}
	saved := data.company.Get().Saved
	if saved.Saved {
		return fmt.Sprintf("saved|%d", saved.CreatedAt.UnixNano())
	}
	return ""
}

// f10ViewMode is the face of the column that is showing.
func f10ViewMode(data *stockTabData) int {
	block := strings.TrimSpace(data.company.Get().Block)
	if block == "" {
		return f10ViewSource
	}
	return data.sources.companyView.of(block).Get()
}

// f10ViewSwitch is the switch between the column itself and its beautified
// face.
func f10ViewSwitch(data *stockTabData, block string) {
	ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(10), style.Align(style.Center))).Children(func() {
		ui.Segmented(data.sources.companyView.of(block), "源数据", "美化后")
		ui.Spacer()
		ui.Show(func() bool { return f10BeautifyStale(data) }, func() {
			ui.Text("F10 原文已更新，保存的美化结果已经过期").Style(shellMutedText)
		})
		ui.Show(func() bool { return !f10BeautifyStale(data) && f10BeautifyHasPlan(data) }, func() {
			ui.Text("美化结果已保存到本地").Style(shellMutedText)
		})
	})
}

// f10BeautifyButton is the button that asks for the beautification of the
// column that is showing.
func f10BeautifyButton(data *stockTabData) {
	ui.Button(func() string { return f10BeautifyLabel(data) }).
		Disabled(func() bool { return f10BeautifyStatus(data) == f10BeautyRunning }).
		OnClick(func() { f10BeautifyRun(data) })
}

// f10BeautifyLabel is what the button says.
func f10BeautifyLabel(data *stockTabData) string {
	switch f10BeautifyStatus(data) {
	case f10BeautyRunning:
		return "AI 正在美化…"
	case f10BeautyDone:
		if f10BeautifyStale(data) {
			return "重新美化（原文已更新）"
		}
		return "重新美化"
	default:
		return "AI美化"
	}
}

// f10BeautifyRun asks the model for a plan of the column that is showing,
// and keeps what the check let through.
func f10BeautifyRun(data *stockTabData) {
	block := strings.TrimSpace(data.company.Get().Block)
	if block == "" || f10BeautifyStatus(data) == f10BeautyRunning {
		return
	}
	state := data.sources.companyBeauty.of(block)
	if data.beautifier == nil {
		state.finish(F10BeautifyResult{}, errors.New("这个窗口没有 AI 能力，无法美化"))
		return
	}
	// The model reads the column as the page has it: the plan therefore
	// belongs to what the reader sees.
	content := data.company.Peek().Content
	if strings.TrimSpace(content.Text) == "" {
		state.finish(F10BeautifyResult{}, errors.New("这个栏目没有读到原文，无法美化"))
		return
	}
	state.begin()
	// 读者要的是美化后的那一面：把这一面翻给他看。
	data.sources.companyView.of(block).Set(f10ViewBeauty)
	code := data.sources.code
	beautifier := data.beautifier
	c := ui.Current()
	go func() {
		result, err := beautifier.F10Beautify(context.Background(), code, block, content)
		c.Post(func() { state.finish(result, err) })
	}()
}

// f10BeautifyPanel is the beautified face of the column: the document of
// the column, with the plan of the model in it when there is one.
//
// Each state has its own condition, so that the page follows the state as
// it changes: a condition that stays true would keep the old text.
func f10BeautifyPanel(data *stockTabData) {
	ui.Show(func() bool { return f10BeautifyStatus(data) == f10BeautyRunning }, func() {
		ui.Column().Style(shellCardStyle).Children(func() {
			ui.Text("AI 正在读这个栏目并排出更好读的版面…").Style(shellBodyText)
		})
	})
	ui.Show(func() bool { return f10BeautifyStatus(data) == f10BeautyFailed }, func() {
		ui.Column().Style(shellCardStyle).Children(func() {
			ui.Text("AI 美化没有完成").Style(shellSectionTitle)
			ui.Text(func() string { return f10BeautifyError(data) }).Style(shellErrorText)
			ui.Text("原文仍在另一面，页面不会用没有核实过的内容替换它。").Style(shellMutedText)
		})
	})
	ui.Show(func() bool { return f10BeautifyStale(data) }, func() {
		ui.Column().Style(shellCardStyle).Children(func() {
			ui.Text("F10 原文已经更新").Style(shellSectionTitle)
			ui.Text("这份美化对应的是更新前的原文，已经和现在的原文对不上。重新美化之后，方案会与现在的原文一致。").Style(shellBodyText)
			ui.Button("重新美化这一栏").OnClick(func() { f10BeautifyRun(data) })
		})
	})
	// 这一栏本身：原文的表格被重新排过，数字卡片、趋势线与占比都来自
	// 原文的单元格。AI 的方案在它上面，不在它里面。
	f10HTMLView(data)
}

// f10BeautifyCard is the plan of the column: what the model chose, with
// every figure read from the block itself.
func f10BeautifyCard(view F10BeautifyView) {
	ui.Column().Style(style.Of(shellCardStyle, style.Gap(12))).Children(func() {
		ui.Row().Style(style.Of(style.Width(style.Fill), style.Align(style.Center), style.Gap(8))).Children(func() {
			ui.Text("AI 美化").Style(shellSectionTitle)
			ui.Spacer()
			ui.Text("数值与文字均取自原文，AI 只负责挑选与命名").Style(shellMutedText)
		})
		if strings.TrimSpace(view.Summary) != "" {
			ui.Text(view.Summary).Style(shellBodyText)
		}
		if len(view.Highlights) > 0 {
			ui.Text("要点").Style(shellSectionTitle)
			ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(6))).Children(func() {
				for _, highlight := range view.Highlights {
					ui.Column().Style(style.Of(
						style.Width(style.Fill),
						style.Gap(2),
					)).Children(func() {
						ui.Text(func() string { return highlight.Title + " · " + highlight.Label }).Style(style.Of(
							style.FontSize(shell.FontLabel),
							style.TextColor(shell.TextMuted),
						))
						if len(highlight.Values) > 0 {
							ui.Text(func() string { return strings.Join(highlight.Values, "    ") }).Style(shellMonoText)
						}
					})
				}
			})
		}
		if len(view.Metrics) > 0 {
			ui.Text("关键指标").Style(shellSectionTitle)
			ui.Row().Style(style.Of(style.Width(style.Fill), style.Gap(8), style.Wrap(true))).Children(func() {
				for _, metric := range view.Metrics {
					miniStat(metric.Label, metric.Value)
				}
			})
		}
		for _, chart := range view.Charts {
			f10BeautifyChartCard(chart)
		}
		if len(view.Warnings) > 0 {
			ui.Text("已丢弃没有核实的部分：" + strings.Join(view.Warnings, "；")).Style(shellMutedText)
		}
	})
}

// f10BeautifyChartCard draws the figures of a column as bars. The values
// are the cells of the block, and every bar is labelled with the figure it
// stands for, so the picture never says more than the table does.
func f10BeautifyChartCard(chart F10BeautifyChart) {
	points := f10ChartPoints(chart)
	if len(points) == 0 {
		return
	}
	ui.Column().Style(style.Of(style.Width(style.Fill), style.Gap(6))).Children(func() {
		ui.Text(chart.Title).Style(shellSectionTitle)
		for _, point := range points {
			ui.Row().Style(style.Of(
				style.Width(style.Fill), style.Gap(10), style.Align(style.Center),
			)).Children(func() {
				ui.Text(point.category).Style(style.Of(
					style.Width(140),
					style.FontSize(shell.FontLabel),
					style.TextColor(shell.TextMuted),
				))
				ui.Column().Style(style.Of(
					style.Grow(1), style.Height(10),
					style.Background(shell.Border), style.Radius(4),
				)).Children(func() {
					ui.Column().Style(style.Of(
						style.Height(10),
						style.Width(style.Percent(point.ratio*100)),
						style.Background(shell.Primary),
						style.Radius(4),
					))
				})
				ui.Text(point.label).Style(shellMonoText)
			})
		}
	})
}

// f10ChartPoint is one bar of a chart: the name of the point, the figure it
// stands for, and its share of the largest figure of the chart.
type f10ChartPoint struct {
	category string
	label    string
	value    float64
	ratio    float32
}

// f10ChartPoints are the bars of a chart, each as long as its share of the
// largest figure of the chart.
func f10ChartPoints(chart F10BeautifyChart) []f10ChartPoint {
	if len(chart.Values) == 0 {
		return nil
	}
	largest := 0.0
	for _, value := range chart.Values {
		if math.Abs(value) > largest {
			largest = math.Abs(value)
		}
	}
	out := make([]f10ChartPoint, 0, len(chart.Values))
	for i, value := range chart.Values {
		category := ""
		label := ""
		if i < len(chart.Categories) {
			category = chart.Categories[i]
		}
		if i < len(chart.Labels) {
			label = chart.Labels[i]
		}
		point := f10ChartPoint{category: category, label: label, value: value}
		if largest > 0 {
			point.ratio = float32(math.Abs(value) / largest)
		}
		out = append(out, point)
	}
	return out
}
