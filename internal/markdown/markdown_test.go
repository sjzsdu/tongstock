package markdown

import (
	"strings"
	"testing"
)

// words is the text of the spans of a block, so that a test can look at
// what a reader would read.
func words(spans []Span) string {
	var b strings.Builder
	for _, s := range spans {
		b.WriteString(s.Text)
	}
	return b.String()
}

func TestParseReadsTheBlocksOfAMarkdown(t *testing.T) {
	src := strings.Join([]string{
		"## 集合竞价怎么看",
		"",
		"今天的**竞价**偏强，`000858` 高开 _2.1%_，还有[一条链接](https://example.com/a)。",
		"",
		"- 第一点",
		"  - 里面的点",
		"- 第二点",
		"",
		"1. 甲",
		"2. 乙",
		"",
		"> 引用的一句话",
		"",
		"```go",
		"fmt.Println(1)",
		"```",
		"",
		"| 名称 | 涨跌 |",
		"| --- | --- |",
		"| 中国平安 | +1.2% |",
		"",
		"---",
		"",
		"~~不看了~~",
	}, "\n")

	blocks := Parse(src)
	if len(blocks) == 0 {
		t.Fatal("Parse returned no blocks")
	}

	kinds := make([]Kind, 0, len(blocks))
	for _, b := range blocks {
		kinds = append(kinds, b.Kind)
	}
	want := []Kind{
		KindHeading, KindParagraph, KindList, KindList,
		KindQuote, KindCode, KindTable, KindRule, KindParagraph,
	}
	if len(kinds) != len(want) {
		t.Fatalf("blocks = %v, want %v", kinds, want)
	}
	for i, kind := range kinds {
		if kind != want[i] {
			t.Fatalf("block %d is %v, want %v", i, kind, want[i])
		}
	}

	head := blocks[0]
	if head.Level != 2 {
		t.Errorf("heading level = %d, want 2", head.Level)
	}
	if got := words(head.Spans); got != "集合竞价怎么看" {
		t.Errorf("heading = %q", got)
	}

	para := blocks[1]
	if got := words(para.Spans); got != "今天的竞价偏强，000858 高开 2.1%，还有一条链接。" {
		t.Errorf("paragraph = %q", got)
	}
	var bold, italic, isCode, link bool
	for _, s := range para.Spans {
		bold = bold || s.Bold
		italic = italic || s.Italic
		isCode = isCode || s.Code
		link = link || s.Link != ""
	}
	if !bold || !italic || !isCode || !link {
		t.Errorf("marks: bold=%v italic=%v code=%v link=%v", bold, italic, isCode, link)
	}

	list := blocks[2]
	if len(list.Items) != 2 {
		t.Fatalf("list items = %d, want 2", len(list.Items))
	}
	if list.Items[0].Marker != "•" {
		t.Errorf("marker = %q, want •", list.Items[0].Marker)
	}
	if len(list.Items[0].Children) != 1 {
		t.Fatalf("nested items = %d, want 1", len(list.Items[0].Children))
	}

	ordered := blocks[3]
	if ordered.Items[1].Marker != "2." {
		t.Errorf("ordered marker = %q, want 2.", ordered.Items[1].Marker)
	}

	code := blocks[5]
	if code.Lang != "go" {
		t.Errorf("code lang = %q, want go", code.Lang)
	}
	if !strings.Contains(code.Code, "fmt.Println(1)") {
		t.Errorf("code = %q", code.Code)
	}

	table := blocks[6]
	if len(table.Rows) != 2 {
		t.Fatalf("table rows = %d, want 2", len(table.Rows))
	}
	if len(table.Rows[0]) != 2 {
		t.Fatalf("header cells = %d, want 2", len(table.Rows[0]))
	}
	if got := words(table.Rows[0][0].Spans); got != "名称" {
		t.Errorf("header cell = %q", got)
	}
	if got := words(table.Rows[1][1].Spans); got != "+1.2%" {
		t.Errorf("body cell = %q", got)
	}

	last := blocks[len(blocks)-1]
	if !last.Spans[0].Strike {
		t.Errorf("strike-through not read: %+v", last.Spans[0])
	}
}

func TestParseOfEmptyTextIsNothing(t *testing.T) {
	if blocks := Parse("   \n  "); blocks != nil {
		t.Fatalf("Parse of blank text = %v, want nothing", blocks)
	}
}
