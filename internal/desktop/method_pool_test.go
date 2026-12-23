package desktop

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"
)

// 池的中文名：目录里的池给它的名字，不在目录里的池如实写「未知池」——
// 页面不能编一个池名。
func TestThePoolLabelNeverInventsAName(t *testing.T) {
	cases := map[string]string{
		"universe_usable":   "全市场可交易",
		"universe_main":     "沪深主板",
		"universe_gem":      "创业板",
		"universe_star":     "科创板",
		"universe_beijing":  "北交所",
		"pool:abc":          "自建股票池",
		"researched_stocks": "未知池 researched_stocks",
		"":                  "未限定",
	}
	for id, want := range cases {
		if got := methodUniverseLabel(id); got != want {
			t.Errorf("methodUniverseLabel(%q) = %q, want %q", id, got, want)
		}
	}
}

// 向导第 2 步的股票池选择：列出每个池和它装多少只股票，点一行就选中它。
func TestThePoolPickerListsThePoolsAndPicksOne(t *testing.T) {
	selected := ui.NewSignal("universe_usable")
	// 异步读取要在窗口的上下文里建，所以池列表在挂载时创建。
	tt := ui.NewTester(func() {
		pools := ui.NewAsync(func() int { return 0 }, func(ctx context.Context, _ int) ([]MethodPoolOption, error) {
			return []MethodPoolOption{
				{ID: "universe_usable", Name: "全市场可交易", Size: 5185, SizeKnown: true, Default: true},
				{ID: "pool:abc", Name: "我的自建池", Size: 120, SizeKnown: true, Custom: true},
			}, nil
		})
		methodPoolPicker(pools, selected)
	}, 1280, 800)
	settle(tt)

	for _, want := range []string{"全市场可交易", "5185 只", "我的自建池", "120 只"} {
		if !tt.HasText(want) {
			t.Fatalf("the picker does not show %q; texts %q", want, tt.Texts())
		}
	}
	// 这一行的文字带着选中标记（"  " 或 "✓ "），点它就是选这个池。
	if err := tt.Click("  我的自建池 · 120 只"); err != nil {
		t.Fatalf("the pool cannot be picked: %v", err)
	}
	settle(tt)
	if selected.Get() != "pool:abc" {
		t.Fatalf("the picked pool = %q, want pool:abc", selected.Get())
	}
}

// 选中的池要摊开当前名单的前几只，并写清「当前规模」和「回测规模」：
// 自建池的市值条件不参与历史验证，两个数字本来就可能不一样。
func TestThePoolPickerShowsTheStockListAndTheBacktestSize(t *testing.T) {
	selected := ui.NewSignal("pool:abc")
	tt := ui.NewTester(func() {
		pools := ui.NewAsync(func() int { return 0 }, func(ctx context.Context, _ int) ([]MethodPoolOption, error) {
			return []MethodPoolOption{{
				ID: "pool:abc", Name: "成长潜力50-200", Custom: true,
				Size: 320, SizeKnown: true,
				Preview:      []string{"600519 贵州茅台", "000001 平安银行"},
				BacktestSize: 5221, BacktestSizeKnown: true,
			}}, nil
		})
		methodPoolPicker(pools, selected)
	}, 1280, 800)
	settle(tt)

	for _, want := range []string{
		"成长潜力50-200 · 当前 320 只 / 回测 5221 只",
		"名单前 2 只：600519 贵州茅台、000001 平安银行",
		"市值、价格等当日条件不参与历史验证",
	} {
		if !tt.HasText(want) {
			t.Fatalf("the picker does not show %q; texts %q", want, tt.Texts())
		}
	}
}

// 池的规模读不出来时写「规模未知」，不写 0：0 会被当成「这个池是空的」。
func TestThePoolSizeIsNeverFakedAsZero(t *testing.T) {
	if got := methodPoolSizeText(MethodPoolOption{ID: "universe_gem"}); got != "规模未知" {
		t.Fatalf("an unknown pool size = %q, want 规模未知", got)
	}
	if got := methodPoolSizeText(MethodPoolOption{ID: "universe_gem", Size: 1402, SizeKnown: true}); got != "1402 只" {
		t.Fatalf("a known pool size = %q, want 1402 只", got)
	}
}
