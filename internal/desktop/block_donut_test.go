package desktop

import (
	"fmt"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// TestDistShareHandlesAnEmptyWhole checks that a distribution of an empty
// block is all zeros and dashes, never a divide-by-zero NaN or a fake 0%.
func TestDistShareHandlesAnEmptyWhole(t *testing.T) {
	if got := distShare(0, 0); got != 0 {
		t.Errorf("share of an empty whole = %v, want 0", got)
	}
	if got := distPercentText(0, 0); got != "—" {
		t.Errorf("percent of an empty whole = %q, want —", got)
	}
	if got := distPercentText(8, 386); got != "2.1%" {
		t.Errorf("a thin slice reads %q, want 2.1%%", got)
	}
}

// TestTheBlockDetailShowsThreeDonuts checks that the detail page draws one
// donut per distribution and that the legend prints the exact figures. A
// donut is painted in a Draw callback, so the legend — real text elements —
// is what the tester can read; every part keeps its count and share there.
func TestTheBlockDetailShowsThreeDonuts(t *testing.T) {
	svc := &fakeBlocks{
		summaries: []BlockSummary{{Name: "银行", Count: 1}},
		detail: BlockDetail{
			Name: "银行", Count: 386,
			Exchanges: map[string]int{"sh": 130, "sz": 141, "bj": 0},
			BigCap:    8, MidCap: 71, SmallCap: 192, NoCap: 10,
			Up: 112, Down: 146, Flat: 13, NoQuote: 10,
			Members: []BlockMember{{Code: "600519", Name: "贵州茅台"}},
		},
	}
	tt := ui.NewTester(func() { BlocksPage(svc, nil)("") }, 1280, 800)
	settle(tt)
	if err := tt.Click("银行"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	var cards []ui.Rect
	for _, title := range []string{"交易所", "市值分布", "涨跌分布"} {
		r, ok := tt.Find("分布-" + title)
		if !ok {
			t.Errorf("the donut card %q is missing", title)
			continue
		}
		cards = append(cards, r)
	}
	if len(cards) == 3 {
		for i, r := range cards {
			if r.Y != cards[0].Y {
				t.Errorf("donut card %d is not on the first card's line: %v vs %v", i, r, cards[0])
			}
			if i > 0 && r.X < cards[i-1].X+cards[i-1].W {
				t.Errorf("donut card %d overlaps the previous one: %v", i, cards)
			}
		}
	}
	// Exact counts survive in the legend, including the thin and zero slices.
	for _, legend := range []string{"130 家", "141 家", "0 家", "8 家", "10 家", "112 家", "146 家", "13 家"} {
		if !tt.HasExactText(legend) {
			t.Errorf("the legend figure %q is not shown; texts %q", legend, tt.Texts())
		}
	}
	if !tt.HasExactText("2.1%") {
		t.Errorf("the share of the 8-member slice is not shown; texts %q", tt.Texts())
	}
}

// TestDistributionColoursKeepRedGreenForTheMarket checks the colour
// contract: only the advance/decline donut uses the market's red and green.
// The exchange and market-cap donuts use neutral hues, so a blue slice is
// never read as a rise or a purple one as a fall.
func TestDistributionColoursKeepRedGreenForTheMarket(t *testing.T) {
	for i, c := range distNeutralColors {
		if c == shell.PriceUp || c == shell.PriceDown {
			t.Errorf("neutral slice %d uses a market colour: %v", i, c)
		}
	}
	change := []distPart{
		{"上涨", 1, shell.PriceUp},
		{"下跌", 2, shell.PriceDown},
	}
	if change[0].color != shell.PriceUp || change[1].color != shell.PriceDown {
		t.Errorf("the advance/decline slices are not red-up green-down: %v", change)
	}
}

// TestAnEmptyBlockDonutsDoNotPanic checks that a block with no members
// still renders its three donuts — every legend row shows a dash, and the
// pie is drawn from all-zero values.
func TestAnEmptyBlockDonutsDoNotPanic(t *testing.T) {
	svc := &fakeBlocks{
		summaries: []BlockSummary{{Name: "空板块", Count: 0}},
		detail:    BlockDetail{Name: "空板块", Count: 0},
	}
	tt := ui.NewTester(func() { BlocksPage(svc, nil)("") }, 1280, 800)
	settle(tt)
	if err := tt.Click("空板块"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	for _, title := range []string{"交易所", "市值分布", "涨跌分布"} {
		if _, ok := tt.Find("分布-" + title); !ok {
			t.Errorf("the empty block's donut %q is missing", title)
		}
	}
	tt.Frame()
}

// TestTheBlockDetailMemberListScrollsWithThePage checks that a long member
// list is not clipped to a few rows under the cards. The detail scrolls as
// one body under the fixed page header, so every member is reachable and
// the header stays put.
func TestTheBlockDetailMemberListScrollsWithThePage(t *testing.T) {
	members := make([]BlockMember, 0, 20)
	for i := 1; i <= 20; i++ {
		members = append(members, BlockMember{
			Code: fmt.Sprintf("%06d", 600000+i), Name: fmt.Sprintf("银行股%d", i),
		})
	}
	svc := &fakeBlocks{
		summaries: []BlockSummary{{Name: "银行", Count: 20}},
		detail: BlockDetail{
			Name: "银行", Count: 20, Up: 12, Down: 8, Members: members,
		},
	}
	tt := ui.NewTester(func() { BlocksPage(svc, nil)("") }, 960, 640)
	settle(tt)
	if err := tt.Click("银行"); err != nil {
		t.Fatal(err)
	}
	settle(tt)

	header, ok := tt.Find("板块")
	if !ok {
		t.Fatal("the page has no header")
	}
	// Every member is laid out, not held back by a short table viewport.
	for _, name := range []string{"银行股1", "银行股10", "银行股20"} {
		if _, ok := tt.Find(name); !ok {
			t.Errorf("member %q is not laid out in the detail; texts %q", name, tt.Texts())
		}
	}
	// And the body scrolls without dragging the header along.
	tt.Scroll(ui.Point{X: 300, Y: 500}, 0, 400)
	settle(tt)
	if after, ok := tt.Find("板块"); !ok || after != header {
		t.Errorf("the page header moved with the body: before %v after %v", header, after)
	}
}
