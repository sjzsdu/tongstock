package desktop

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"
)

// errScreenFailed is the failure of the screen in the tests.
var errScreenFailed = errors.New("屏幕读取失败")

// fakeScreenCall is one call of the batch screen.
type fakeScreenCall struct {
	codes  []string
	period string
	kinds  []string
}

// fakeScreener is the batch screen of the 信号筛选 page: it records what
// it was asked and answers with the rows it was given.
type fakeScreener struct {
	mu    sync.Mutex
	calls []fakeScreenCall
	// rows are the rows of the screen, by the signal asked for; the
	// rows of a multi-signal screen are keyed by the signals joined
	// with a plus.
	rows map[string][]ScreenRow
	// err is the failure of the screen, by the signal asked for.
	err map[string]error
}

func (f *fakeScreener) Screen(_ context.Context, codes []string, period, kind string) ([]ScreenRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fakeScreenCall{codes: codes, period: period, kinds: []string{kind}})
	if err := f.err[kind]; err != nil {
		return nil, err
	}
	return f.rows[kind], nil
}

func (f *fakeScreener) ScreenMulti(_ context.Context, codes []string, period string, kinds []string) ([]ScreenRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, fakeScreenCall{codes: codes, period: period, kinds: kinds})
	key := strings.Join(kinds, "+")
	if err := f.err[key]; err != nil {
		return nil, err
	}
	return f.rows[key], nil
}

// screenCalls are the calls the screen was asked for so far.
func (f *fakeScreener) screenCalls() []fakeScreenCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]fakeScreenCall(nil), f.calls...)
}

// settleUntil lays out and paints the tester until cond holds, or gives
// up after a few rounds: the screen runs in a goroutine of its own, and
// its answer reaches the window a frame later.
func settleUntil(tt *ui.Tester, cond func() bool) {
	for i := 0; i < 20 && !cond(); i++ {
		settle(tt)
	}
}

// The screen card screens the codes by the signals the user picked: the
// signals reach the service, and the period and the codes keep their
// value.
func TestTheScreenCardScreensByTheSignalsTheUserPicked(t *testing.T) {
	svc := &fakeScreener{
		rows: map[string][]ScreenRow{
			"golden_cross+overbought": {{Code: "600519", Date: "2026-12-18", Close: 1452}},
		},
	}
	tt := ui.NewTester(func() { screenCard(svc) }, 1280, 800)
	settle(tt)

	if err := tt.Focus("股票代码"); err != nil {
		t.Fatalf("the card has no code field: %v", err)
	}
	tt.Type("600519,000001")
	if err := tt.Click("金叉"); err != nil {
		t.Fatalf("the card has no 金叉 checkbox: %v", err)
	}
	if err := tt.Click("超买"); err != nil {
		t.Fatalf("the card has no 超买 checkbox: %v", err)
	}
	if err := tt.Click("筛选"); err != nil {
		t.Fatalf("the card has no 筛选 button: %v", err)
	}
	settleUntil(tt, func() bool { return tt.HasText("筛选完成") })

	calls := svc.screenCalls()
	if len(calls) != 1 {
		t.Fatalf("the screen was asked %d times, want 1", len(calls))
	}
	if len(calls[0].kinds) != 2 || calls[0].kinds[0] != "golden_cross" || calls[0].kinds[1] != "overbought" {
		t.Fatalf("the screen was asked for %v, want the two picked signals", calls[0].kinds)
	}
	if calls[0].period != "day" {
		t.Fatalf("the screen was asked for the period %q, want %q", calls[0].period, "day")
	}
	if len(calls[0].codes) != 2 {
		t.Fatalf("the screen was asked for %v, want the two codes", calls[0].codes)
	}
	if !tt.HasText("筛选完成：1 只") {
		t.Errorf("the card does not say how many stocks it kept; texts %q", tt.Texts())
	}
	if !tt.HasText("600519") {
		t.Errorf("the card does not show the stock it kept; texts %q", tt.Texts())
	}
}

// The card says that several signals mean that the stock must satisfy all
// of them.
func TestTheScreenCardSaysWhatSeveralSignalsMean(t *testing.T) {
	svc := &fakeScreener{rows: map[string][]ScreenRow{}}
	tt := ui.NewTester(func() { screenCard(svc) }, 1280, 800)
	settle(tt)

	if !tt.HasText("多选表示同时满足") {
		t.Fatalf("the card does not say what several signals mean; texts %q", tt.Texts())
	}
}

// A failure of the screen is told to the user, with the reason.
func TestTheScreenCardSaysWhyTheScreenFailed(t *testing.T) {
	svc := &fakeScreener{
		rows: map[string][]ScreenRow{},
		err:  map[string]error{"golden_cross+overbought": errScreenFailed},
	}
	tt := ui.NewTester(func() { screenCard(svc) }, 1280, 800)
	settle(tt)

	if err := tt.Focus("股票代码"); err != nil {
		t.Fatalf("the card has no code field: %v", err)
	}
	tt.Type("600519")
	if err := tt.Click("金叉"); err != nil {
		t.Fatalf("the card has no 金叉 checkbox: %v", err)
	}
	if err := tt.Click("超买"); err != nil {
		t.Fatalf("the card has no 超买 checkbox: %v", err)
	}
	if err := tt.Click("筛选"); err != nil {
		t.Fatalf("the card has no 筛选 button: %v", err)
	}
	settleUntil(tt, func() bool { return tt.HasText("筛选失败") })

	if !tt.HasText("筛选失败：" + errScreenFailed.Error()) {
		t.Fatalf("the card does not say why the screen failed; texts %q", tt.Texts())
	}
}

// One signal keeps the behaviour of the single screen: the service is
// asked for that signal alone.
func TestTheScreenCardAsksForOneSignalAlone(t *testing.T) {
	svc := &fakeScreener{
		rows: map[string][]ScreenRow{"golden_cross": {{Code: "600519"}}},
	}
	tt := ui.NewTester(func() { screenCard(svc) }, 1280, 800)
	settle(tt)

	if err := tt.Focus("股票代码"); err != nil {
		t.Fatalf("the card has no code field: %v", err)
	}
	tt.Type("600519")
	if err := tt.Click("金叉"); err != nil {
		t.Fatalf("the card has no 金叉 checkbox: %v", err)
	}
	if err := tt.Click("筛选"); err != nil {
		t.Fatalf("the card has no 筛选 button: %v", err)
	}
	settleUntil(tt, func() bool { return len(svc.screenCalls()) > 0 })

	calls := svc.screenCalls()
	if len(calls) != 1 {
		t.Fatalf("the screen was asked %d times, want 1", len(calls))
	}
	if len(calls[0].kinds) != 1 || calls[0].kinds[0] != "golden_cross" {
		t.Fatalf("the screen was asked for %v, want the one picked signal", calls[0].kinds)
	}
}

// Without a signal the card asks for every stock.
func TestTheScreenCardAsksForEveryStockWithoutASignal(t *testing.T) {
	svc := &fakeScreener{rows: map[string][]ScreenRow{"": {{Code: "600519"}}}}
	tt := ui.NewTester(func() { screenCard(svc) }, 1280, 800)
	settle(tt)

	if err := tt.Focus("股票代码"); err != nil {
		t.Fatalf("the card has no code field: %v", err)
	}
	tt.Type("600519")
	if err := tt.Click("筛选"); err != nil {
		t.Fatalf("the card has no 筛选 button: %v", err)
	}
	settleUntil(tt, func() bool { return len(svc.screenCalls()) > 0 })

	calls := svc.screenCalls()
	if len(calls) != 1 {
		t.Fatalf("the screen was asked %d times, want 1", len(calls))
	}
	if len(calls[0].kinds) != 0 {
		t.Fatalf("the screen was asked for %v, want no signal", calls[0].kinds)
	}
}

// The card asks for the codes it was given, and keeps them when the user
// picks a signal afterwards.
func TestTheScreenCardKeepsTheCodesWhenTheSignalsChange(t *testing.T) {
	svc := &fakeScreener{rows: map[string][]ScreenRow{}}
	tt := ui.NewTester(func() { screenCard(svc) }, 1280, 800)
	settle(tt)

	if err := tt.Focus("股票代码"); err != nil {
		t.Fatalf("the card has no code field: %v", err)
	}
	tt.Type("600519,000001")
	if err := tt.Click("金叉"); err != nil {
		t.Fatalf("the card has no 金叉 checkbox: %v", err)
	}
	if err := tt.Click("死叉"); err != nil {
		t.Fatalf("the card has no 死叉 checkbox: %v", err)
	}
	if err := tt.Click("筛选"); err != nil {
		t.Fatalf("the card has no 筛选 button: %v", err)
	}
	settleUntil(tt, func() bool { return len(svc.screenCalls()) > 0 })

	calls := svc.screenCalls()
	if len(calls) != 1 {
		t.Fatalf("the screen was asked %d times, want 1", len(calls))
	}
	if len(calls[0].codes) != 2 {
		t.Fatalf("the screen was asked for %v, want the two codes", calls[0].codes)
	}
	if calls[0].period != "day" {
		t.Fatalf("picking the signals changed the period to %q", calls[0].period)
	}
}
