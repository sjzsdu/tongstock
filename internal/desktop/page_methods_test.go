package desktop

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/methods"
)

// The read model of the methods keeps the state of the kernel, so that
// the page writes it in Chinese the way every other state of the desktop
// is written.
func TestTheMethodsPageKeepsTheStateOfTheKernel(t *testing.T) {
	facade := newCacheOnlyFacade(t, seedPages)
	p, err := facade.Page(context.Background(), PageMethods)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Rows) == 0 {
		t.Fatal("the page returned no rows")
	}
	if got := p.Rows[0].Cells["status"]; got != "verified" {
		t.Fatalf("the row keeps the state %q, want the one of the kernel", got)
	}
}

// The filter of the states reads in Chinese: 全部 for every method, and
// the very words the table writes in its state column.
func TestTheStatusFilterReadsInChinese(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", "全部"},
		{"verified", "已验证"},
		{"observing", "观察中"},
		{"rejected", "已拒绝"},
		{"VERIFIED", "已验证"},
	}
	for _, c := range cases {
		if got := methodStatusFilterLabel(c.in); got != c.want {
			t.Errorf("methodStatusFilterLabel(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// The filter of the states offers every state the table can show, and
// nothing else: a choice that is not a state of a method would filter
// away every row.
func TestTheStatusFilterOffersTheStatesOfAMethod(t *testing.T) {
	want := []string{"", "verified", "observing", "rejected"}
	if len(methodStatusChoices) != len(want) {
		t.Fatalf("the filter offers %v, want %v", methodStatusChoices, want)
	}
	for i, choice := range methodStatusChoices {
		if choice != want[i] {
			t.Fatalf("the filter offers %v, want %v", methodStatusChoices, want)
		}
	}
}

// The reason code of the validation factory reads in Chinese, and an
// unknown code is kept as it came.
func TestTheConfidenceReasonReadsInChinese(t *testing.T) {
	cases := []struct{ in, want string }{
		{"oos_sharpe_below_threshold", "样本外夏普低于 0.5"},
		{"oos_max_drawdown_above_threshold", "样本外最大回撤超过 40%"},
		{"insufficient_oos_trades", "样本外交易少于 8 笔，数据不足"},
		{"hard_blocker:ss-trades-abc123", "硬门槛未通过：交易次数过少"},
		{"some_new_code", "some_new_code"},
	}
	for _, c := range cases {
		if got := deskMethodConfidenceReason(c.in); got != c.want {
			t.Errorf("deskMethodConfidenceReason(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

// The example template of a new method is a definition the compiler
// accepts, so that the user can start from a working example.
func TestTheMethodCandidateTemplateCompiles(t *testing.T) {
	var c methods.Candidate
	if err := json.Unmarshal([]byte(methodCandidateTemplate), &c); err != nil {
		t.Fatalf("the template is not valid JSON: %v", err)
	}
	compiled, diags, err := methods.Compile(&c)
	if err != nil {
		t.Fatalf("the template does not compile: %v", err)
	}
	if compiled == nil || !compiled.IsExecutable() {
		t.Fatalf("the template is not executable: %+v", diags)
	}
}

// fakeMethodAdminService is the methods page's service with the write
// path: the seed, the delete of chosen methods and the add of one method.
type fakeMethodAdminService struct {
	fakeActionService

	mu      sync.Mutex
	deleted []string
	addRaw  string
}

func (f *fakeMethodAdminService) DeleteMethod(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleted = append(f.deleted, id)
	return nil
}

func (f *fakeMethodAdminService) AddMethod(raw string) (<-chan SyncProgress, error) {
	f.mu.Lock()
	f.addRaw = raw
	f.mu.Unlock()
	ch := make(chan SyncProgress, 2)
	ch <- SyncProgress{Message: "「均线突破」验证完成，状态：已拒绝；原因见表格「验证结论」列"}
	ch <- SyncProgress{Ended: true}
	close(ch)
	return ch, nil
}

func (f *fakeMethodAdminService) deletedIDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.deleted...)
}

func (f *fakeMethodAdminService) addedRaw() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.addRaw
}

// rejectedMethodsReadModel is the read model of one rejected method, with
// the reason and the out-of-sample figures the evidence carries.
func rejectedMethodsReadModel() PageData {
	return PageData{
		Title:   "我的选股方法",
		Columns: methodColumns,
		Rows: []PageRow{{Cells: map[string]string{
			"id": "m-rej", "name": "均线多头排列", "status": "rejected",
			"reason": "样本外夏普低于 0.5", "desc": "均线多头排列：短中长期均线依次向上。",
			"exit": "跌破 ma10 离场", "trades": "1137", "winrate": "20.9%",
			"return": "-0.10%", "drawdown": "1.17%", "sharpe": "-1.08",
			"universe": "300 只", "window": "2024-04-17 ~ 2025-01-15",
			"version": "1", "health": "", "updated": "2026-12-16",
		}}},
		Note: "「已拒绝」表示该方法在真实数据回测中没有通过验证门槛。",
	}
}

// The page shows why a method was rejected, the figures behind it, the
// detail of the chosen row and removes the chosen method after asking.
func TestTheMethodsPageShowsTheVerdictAndRemovesTheChosenMethod(t *testing.T) {
	svc := &fakeMethodAdminService{fakeActionService: fakeActionService{
		pages: map[string]PageData{PageMethods: rejectedMethodsReadModel()},
	}}
	tt := ui.NewTester(func() { MethodsPage(svc)("") }, 1280, 800)
	settle(tt)

	for _, want := range []string{"已拒绝", "样本外夏普低于 0.5", "1137", "-1.08", "没有通过验证门槛"} {
		if !tt.HasText(want) {
			t.Errorf("the page does not show %q; texts %q", want, tt.Texts())
		}
	}

	if err := tt.Click("均线多头排列"); err != nil {
		t.Fatalf("the page has no row to choose: %v", err)
	}
	settle(tt)
	if !tt.HasText("方法详情") || !tt.HasText("300 只 · 验证区间 2024-04-17 ~ 2025-01-15") {
		t.Fatalf("the detail of the chosen method does not show; texts %q", tt.Texts())
	}

	if err := tt.Click("删除此方法"); err != nil {
		t.Fatalf("the detail has no delete button: %v", err)
	}
	settle(tt)
	if err := tt.Click("确认"); err != nil {
		t.Fatalf("the confirmation has no confirm button: %v", err)
	}
	settleUntil(tt, func() bool { return len(svc.deletedIDs()) > 0 })
	if got := svc.deletedIDs(); len(got) != 1 || got[0] != "m-rej" {
		t.Fatalf("the page deleted %q, want the chosen method", got)
	}
}

// The page adds a custom method: the form sends the pasted definition to
// the service, and the template fills the field with a working example.
func TestTheMethodsPageAddsACustomMethod(t *testing.T) {
	svc := &fakeMethodAdminService{fakeActionService: fakeActionService{
		pages: map[string]PageData{PageMethods: rejectedMethodsReadModel()},
	}}
	tt := ui.NewTester(func() { MethodsPage(svc)("") }, 1280, 800)
	settle(tt)

	if err := tt.Click("新增方法"); err != nil {
		t.Fatalf("the page has no add button: %v", err)
	}
	settle(tt)
	if err := tt.Click("填入示例模板"); err != nil {
		t.Fatalf("the add form has no template button: %v", err)
	}
	settle(tt)
	if err := tt.Click("验证并加入方法库"); err != nil {
		t.Fatalf("the add form has no submit button: %v", err)
	}
	settleUntil(tt, func() bool { return svc.addedRaw() != "" })

	raw := svc.addedRaw()
	if !strings.Contains(raw, `"name"`) || !strings.Contains(raw, `"entry_rule"`) {
		t.Fatalf("the form sent %q, want the candidate definition", raw)
	}
	settleUntil(tt, func() bool { return tt.HasText("验证完成") })
}

// Deleting a method through the facade removes it from the library and
// keeps the audit event; a definition the compiler rejects is refused
// before a task starts.
func TestTheFacadeDeletesAndValidatesCustomMethods(t *testing.T) {
	facade := newCacheOnlyFacade(t, seedPages)
	ctx := context.Background()
	if err := facade.DeleteMethod(ctx, "m1"); err != nil {
		t.Fatalf("DeleteMethod: %v", err)
	}
	p, err := facade.Page(ctx, PageMethods)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Rows) != 0 {
		t.Fatalf("the deleted method is still in the page: %+v", p.Rows)
	}
	if _, err := facade.AddMethod(`{"name":""}`); err == nil {
		t.Fatal("a candidate without a name was accepted")
	}
	if _, err := facade.AddMethod(`not json`); err == nil {
		t.Fatal("a malformed candidate was accepted")
	}
}
