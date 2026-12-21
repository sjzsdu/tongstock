package desktop

import (
	"strings"
	"testing"
)

// The beautification keeps only what the block itself holds: the figures
// come from the block, and what the model writes is checked against it.

const f10BeautifyTestBlock = "【1.最新财报】\n" +
	"┌──────────┬──────┬──────┐\n" +
	"│财务指标   │2026-09-30│2025-12-31│\n" +
	"├──────────┼──────┼──────┤\n" +
	"│每股收益   │ 1.3514│ 0.8262│\n" +
	"│净利润     │738910.70│403731.09│\n" +
	"└──────────┴──────┴──────┘\n" +
	"【2.经营情况】\n" +
	"公司近三年经营稳定，现金流充裕。\n"

func f10BeautifyTestSections() []CompanySection {
	return companySections(f10BeautifyTestBlock)
}

// TestTheBeautifiedFiguresComeFromTheBlock is the promise of the button:
// the numbers on the page are the cells of the block, whatever the model
// answered.
func TestTheBeautifiedFiguresComeFromTheBlock(t *testing.T) {
	raw := `{
		"summary": "最新财报每股收益 1.3514 元。",
		"highlights": [{"section": 1, "row": "每股收益"}],
		"metrics": [{"section": 1, "row": "净利润", "column": 1, "label": "净利润"}],
		"charts": [{"section": 1, "row": "每股收益", "title": "每股收益"}]
	}`
	view, err := parseF10Beautify(raw, f10BeautifyTestBlock, f10BeautifyTestSections())
	if err != nil {
		t.Fatalf("the plan of the block: %v", err)
	}
	if !strings.Contains(view.Summary, "1.3514") {
		t.Errorf("the summary does not hold the figure of the block: %q", view.Summary)
	}
	if len(view.Metrics) != 1 || view.Metrics[0].Value != "738910.70" {
		t.Errorf("the metric is not the cell of the block: %+v", view.Metrics)
	}
	if len(view.Charts) != 1 || len(view.Charts[0].Values) != 2 {
		t.Fatalf("the chart does not hold the figures of the block: %+v", view.Charts)
	}
	if view.Charts[0].Values[0] != 1.3514 || view.Charts[0].Values[1] != 0.8262 {
		t.Errorf("the chart does not hold the figures of the block: %+v", view.Charts[0].Values)
	}
	if view.Charts[0].Categories[0] != "2026-09-30" {
		t.Errorf("the chart does not name the periods of the block: %+v", view.Charts[0].Categories)
	}
	if len(view.Highlights) != 1 || view.Highlights[0].Label != "每股收益" {
		t.Errorf("the highlight is not the row of the block: %+v", view.Highlights)
	}
}

// TestTheSummaryWithAFigureTheBlockDoesNotHoldIsDropped is the other half
// of the promise: the model may not add a figure to the block.
func TestTheSummaryWithAFigureTheBlockDoesNotHoldIsDropped(t *testing.T) {
	raw := `{
		"summary": "最新财报每股收益 1.3514 元，同比增长 35%。",
		"metrics": [{"section": 1, "row": "每股收益", "column": 1, "label": "每股收益"}]
	}`
	view, err := parseF10Beautify(raw, f10BeautifyTestBlock, f10BeautifyTestSections())
	if err != nil {
		t.Fatalf("the plan of the block: %v", err)
	}
	if strings.Contains(view.Summary, "35%") {
		t.Errorf("the summary holds a figure the block does not: %q", view.Summary)
	}
	if !strings.Contains(view.Summary, "1.3514") {
		t.Errorf("the summary lost the clause the block holds: %q", view.Summary)
	}
	if len(view.Warnings) == 0 {
		t.Error("the dropped clause is not reported")
	}
}

// TestWhatTheBlockDoesNotHoldIsDropped is what the model may not make up:
// a row that is not there, a line that is not there, a figure that is not
// there.
func TestWhatTheBlockDoesNotHoldIsDropped(t *testing.T) {
	raw := `{
		"highlights": [
			{"section": 1, "row": "不存在的指标"},
			{"section": 9, "row": "每股收益"},
			{"section": 3, "quote": "公司经营稳定，现金流充裕"}
		],
		"metrics": [{"section": 1, "row": "不存在的指标", "column": 1, "label": "编出来的"}],
		"charts": [{"section": 1, "title": "编出来的", "category_column": 0, "value_column": 9}]
	}`
	_, err := parseF10Beautify(raw, f10BeautifyTestBlock, f10BeautifyTestSections())
	if err == nil {
		t.Fatal("a plan the block does not hold must not pass")
	}
	if !strings.Contains(err.Error(), "核实") {
		t.Errorf("the reason does not say what happened: %v", err)
	}
}

// TestTheHighlightMustBeTheLineOfTheBlock is what a quote has to be: the
// words of the block, word for word.
func TestTheHighlightMustBeTheLineOfTheBlock(t *testing.T) {
	raw := `{"highlights": [{"section": 3, "quote": "公司近三年经营稳定，现金流充裕。"}]}`
	view, err := parseF10Beautify(raw, f10BeautifyTestBlock, f10BeautifyTestSections())
	if err != nil {
		t.Fatalf("the plan of the block: %v", err)
	}
	if len(view.Highlights) != 1 {
		t.Fatalf("the line of the block is not shown: %+v", view.Highlights)
	}
	raw = `{"highlights": [{"section": 3, "quote": "公司业绩高速增长，现金流充裕。"}]}`
	if _, err := parseF10Beautify(raw, f10BeautifyTestBlock, f10BeautifyTestSections()); err == nil {
		t.Fatal("a line the block does not hold must not pass")
	}
}

// TestTheBeautifyPromptCarriesTheBlockAndTheShape is what the model is
// asked: the block itself and the shape of the answer.
func TestTheBeautifyPromptCarriesTheBlockAndTheShape(t *testing.T) {
	prompt := f10BeautifyUserPrompt("600519", "公司概况", f10BeautifyTestBlock, f10BeautifyTestSections())
	for _, want := range []string{"600519", "公司概况", "每股收益", "section 0", "metrics", "charts"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("the prompt does not carry %q", want)
		}
	}
	if !strings.Contains(f10BeautifySystemPrompt, "不得编造") {
		t.Error("the prompt does not forbid what the model may not do")
	}
}

// TestTheBeautifyAnswerInACodeBlockIsRead: a model that wraps its answer
// in a code block still has its answer read.
func TestTheBeautifyAnswerInACodeBlockIsRead(t *testing.T) {
	raw := "好的，这是方案：\n`json\n" + `{"metrics": [{"section": 1, "row": "每股收益", "column": 1, "label": "每股收益"}]}` + "\n`\n"
	view, err := parseF10Beautify(raw, f10BeautifyTestBlock, f10BeautifyTestSections())
	if err != nil {
		t.Fatalf("the plan of the block: %v", err)
	}
	if len(view.Metrics) != 1 {
		t.Errorf("the answer in a code block is not read: %+v", view.Metrics)
	}
}

// TestTheWholeColumnGoesToTheModel is what the reader asked for: the model
// reads the column as it is, not a piece of it. A column cut in the middle
// is a column the plan does not stand for.
func TestTheWholeColumnGoesToTheModel(t *testing.T) {
	long := strings.Repeat("每股收益 1.3514 ", 2000)
	prompt := f10BeautifyUserPrompt("600519", "公司概况", long, nil)
	if !strings.Contains(prompt, long) {
		t.Error("the column was cut before it reached the model")
	}
	if strings.Contains(prompt, "截断") {
		t.Error("the model was told that the column was cut")
	}
}
