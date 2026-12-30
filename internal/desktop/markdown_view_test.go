package desktop

import (
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// TestTheMarkdownIsDrawnAsWords: the words of an assistant are Markdown,
// and the page draws them as the words they are. The markup is not left
// on the page for the reader to read.
func TestTheMarkdownIsDrawnAsWords(t *testing.T) {
	src := strings.Join([]string{
		"## 今天的自选股",
		"",
		"核心池里有 **3 只**，`600519` 是白酒。",
		"",
		"- 第一点",
		"- 第二点",
	}, "\n")
	tt := ui.NewTester(func() { markdownView(src) }, 520, 320)
	settle(tt)

	texts := tt.Texts()
	joined := strings.Join(texts, "\n")
	if !strings.Contains(joined, "今天的自选股") {
		t.Errorf("标题没有画出来；texts %q", texts)
	}
	if !strings.Contains(joined, "核心池里有 3 只，600519 是白酒。") {
		t.Errorf("段落没有画成一行；texts %q", texts)
	}
	if !strings.Contains(joined, "第一点") || !strings.Contains(joined, "第二点") {
		t.Errorf("列表没有画出来；texts %q", texts)
	}
	for _, markup := range []string{"**", "`", "##"} {
		if strings.Contains(joined, markup) {
			t.Errorf("页面留下了标记 %q；texts %q", markup, texts)
		}
	}
}

// TestTheMarkdownOfATableIsDrawnAsATable: a table the model writes is
// drawn as a table, with its header above its rows.
func TestTheMarkdownOfATableIsDrawnAsATable(t *testing.T) {
	src := strings.Join([]string{
		"| 名称 | 行业 |",
		"| --- | --- |",
		"| 贵州茅台 | 白酒 |",
	}, "\n")
	tt := ui.NewTester(func() { markdownView(src) }, 520, 320)
	settle(tt)

	joined := strings.Join(tt.Texts(), "\n")
	for _, want := range []string{"名称", "行业", "贵州茅台", "白酒"} {
		if !strings.Contains(joined, want) {
			t.Errorf("表格里少了 %q；texts %q", want, tt.Texts())
		}
	}
	if strings.Contains(joined, "|") {
		t.Errorf("表格的竖线留在了页面上；texts %q", tt.Texts())
	}
}
