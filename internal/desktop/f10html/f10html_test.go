package f10html

import (
	"strings"
	"testing"
)

// The document of a column.
//
// The promise of the document is the promise of the button: the figures
// it shows are the cells of the column, word for word. What it adds is a
// way of seeing them.

// testDocument is a column with a table of figures over the report
// periods, a listing of labels and their values, and a line of prose.
func testDocument() Document {
	return Document{
		Code:  "600519",
		Name:  "贵州茅台",
		Block: "财务分析",
		Sections: []Section{
			{Kind: Header, Title: "1.主要财务指标"},
			{
				Kind:   Table,
				Title:  "1.主要财务指标",
				Header: []string{"财务指标", "2026-09-30", "2025-12-31", "2024-12-31"},
				Rows: [][]string{
					{"归母净利(未调整:万)", "6446742.60", "8232006.71", "8622814.64"},
					{"净利润增长率(%)", "-0.25", "-4.53", "15.38"},
					{"审计意见", "未经审计", "无保留意见", "无保留意见"},
				},
			},
			{Kind: Header, Title: "2.基本资料"},
			{
				Kind:  Table,
				Title: "2.基本资料",
				Pairs: true,
				Rows: [][]string{
					{"证券简称", "贵州茅台"},
					{"总股本(万股)", "125008.16"},
				},
			},
			{Kind: Text, Text: "公司近三年经营稳定，现金流充裕。"},
		},
	}
}

// TestTheDocumentIsOneWholePage is what the page hands to the web view: a
// whole document, with its style and its body.
func TestTheDocumentIsOneWholePage(t *testing.T) {
	html := Render(testDocument())
	for _, want := range []string{
		"<!doctype html>", "<style>", "</style>", "<body>", "</body>", "</html>",
		"<title>600519 财务分析 · F10</title>",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the document does not hold %q", want)
		}
	}
	if strings.Contains(html, "<script") {
		t.Error("the document carries a script; it must work without one")
	}
}

// TestEveryCellOfTheColumnIsInTheDocument is the promise of the figures:
// the cells of the column are in the document, word for word.
func TestEveryCellOfTheColumnIsInTheDocument(t *testing.T) {
	html := Render(testDocument())
	for _, want := range []string{
		"6446742.60", "8232006.71", "8622814.64",
		"-0.25", "-4.53", "15.38",
		"未经审计", "无保留意见",
		"贵州茅台", "125008.16",
		"公司近三年经营稳定，现金流充裕。",
	} {
		if !strings.Contains(html, want) {
			t.Errorf("the document does not show the cell %q", want)
		}
	}
}

// TestTheTextOfTheColumnCannotBreakThePage is the safety of the document:
// the text of a cell is put in it as text, never as markup.
func TestTheTextOfTheColumnCannotBreakThePage(t *testing.T) {
	doc := testDocument()
	doc.Sections[1].Rows[0][0] = "<script>alert(1)</script>"
	html := Render(doc)
	if strings.Contains(html, "<script>alert(1)</script>") {
		t.Error("the text of a cell came into the page as markup")
	}
	if !strings.Contains(html, "&lt;script&gt;") {
		t.Error("the text of the cell is not in the page at all")
	}
}

// TestTheDocumentDrawsTheFiguresOfTheColumn is the visualisation: the
// table of figures over the periods is drawn, and the drawing holds the
// figures of the cells.
func TestTheDocumentDrawsTheFiguresOfTheColumn(t *testing.T) {
	html := Render(testDocument())
	if !strings.Contains(html, "<svg") {
		t.Fatal("the document draws nothing")
	}
	// The line of the trend passes through the figures of the row.
	if !strings.Contains(html, "1.3514") && !strings.Contains(html, "6446742.60") {
		t.Error("the chart does not hold the figures of the column")
	}
	// The periods of the column are the axis of the chart.
	for _, want := range []string{"26-09", "25-12", "24-12"} {
		if !strings.Contains(html, want) {
			t.Errorf("the chart does not name the period %q", want)
		}
	}
}

// TestTheDocumentShowsTheRowsTheModelPicked: a row the model pointed at
// is marked in the table of the document.
func TestTheDocumentShowsTheRowsTheModelPicked(t *testing.T) {
	doc := testDocument()
	doc.HasPlan = true
	doc.Plan = Plan{
		Summary: "盈利能力仍然突出。",
		Highlights: []Highlight{
			{Section: 1, Title: "1.主要财务指标", Label: "净利润增长率(%)", Values: []string{"-0.25", "-4.53"}},
		},
	}
	html := Render(doc)
	if !strings.Contains(html, "class=\"picked\"") {
		t.Error("the row the model pointed at is not marked in the table")
	}
	if !strings.Contains(html, "盈利能力仍然突出。") {
		t.Error("the summary of the model is not in the document")
	}
}

// TestTheDocumentSaysWhenThereIsNoPlan: without a plan the document says
// so, and shows the column alone.
func TestTheDocumentSaysWhenThereIsNoPlan(t *testing.T) {
	html := Render(testDocument())
	if !strings.Contains(html, "这一栏还没有 AI 视角") {
		t.Error("the document does not say that there is no plan yet")
	}
	if !strings.Contains(html, "6446742.60") {
		t.Error("the document shows no column without a plan")
	}
}

// TestTheFigureOfACardIsReadTheWayAReaderReadsIt: a figure of 万 is read
// as 亿 beside the cell it comes from.
func TestTheFigureOfACardIsReadTheWayAReaderReadsIt(t *testing.T) {
	card := kpiCard("归母净利(未调整:万)", "8232006.71")
	if !strings.Contains(card, "8232006.71") {
		t.Errorf("the card does not show the cell: %s", card)
	}
	if !strings.Contains(card, "823.2亿") {
		t.Errorf("the card does not read the figure: %s", card)
	}
}

// TestTheFigureOfACellIsReadAsTheCellWritesIt: the table-driven reading
// of the cells of a column.
func TestTheFigureOfACellIsReadAsTheCellWritesIt(t *testing.T) {
	cases := []struct {
		text  string
		value float64
		unit  string
		ok    bool
	}{
		{"6446742.60", 6446742.60, "", true},
		{"1,234.56", 1234.56, "", true},
		{"-0.25", -0.25, "", true},
		{"4.12亿", 4.12, "亿", true},
		{"235.18万", 235.18, "万", true},
		{"13.32%", 13.32, "%", true},
		{"---", 0, "", false},
		{"无保留意见", 0, "", false},
		{"", 0, "", false},
	}
	for _, c := range cases {
		fig, ok := parseFigure(c.text)
		if ok != c.ok {
			t.Errorf("%q is read as a figure: %v, wanted %v", c.text, ok, c.ok)
			continue
		}
		if !ok {
			continue
		}
		if fig.value != c.value || fig.unit != c.unit {
			t.Errorf("%q is read as %v %q, wanted %v %q", c.text, fig.value, fig.unit, c.value, c.unit)
		}
	}
}

// TestTheUnitOfALabelIsTheUnitOfItsFigures: the unit a label carries is
// the unit of the figures of its row.
func TestTheUnitOfALabelIsTheUnitOfItsFigures(t *testing.T) {
	cases := []struct {
		label string
		unit  string
	}{
		{"归母净利(未调整:万)", "万"},
		{"净利润增长率(%)", "%"},
		{"盈利能力指标(%)", "%"},
		{"投资金额(元)", "元"},
		{"每股收益", ""},
	}
	for _, c := range cases {
		if got := unitOf(c.label); got != c.unit {
			t.Errorf("the unit of %q is %q, wanted %q", c.label, got, c.unit)
		}
	}
}

// TestThePeriodIsNamedShortlyOnAChart: the periods of a chart fit beside
// each other.
func TestThePeriodIsNamedShortlyOnAChart(t *testing.T) {
	cases := []struct {
		text string
		want string
	}{
		{"2026-09-30", "26-09"},
		{"2021-12-31", "21-12"},
		{"2025年", "25年"},
		{"资产负债", "资产负债"},
	}
	for _, c := range cases {
		if got := periodLabel(c.text); got != c.want {
			t.Errorf("the period %q is named %q, wanted %q", c.text, got, c.want)
		}
	}
}

// TestTheFiguresOfATableAreReadFromItsCells: the table of the column is
// read for what it holds — the periods, the figures and the rows that
// name them.
func TestTheFiguresOfATableAreReadFromItsCells(t *testing.T) {
	doc := testDocument()
	info := analyzeTable(doc.Sections[1])
	if len(info.periodCols) != 3 {
		t.Fatalf("the periods of the table are not read: %+v", info.periodCols)
	}
	if len(info.series) != 2 {
		t.Fatalf("the rows of figures are not read: %+v", info.series)
	}
	if info.series[0].label != "归母净利(未调整:万)" || info.series[0].unit != "万" {
		t.Errorf("the first row of figures is not read as it stands: %+v", info.series[0])
	}
	if info.series[0].values[0] != 6446742.60 {
		t.Errorf("the figure of the row is not the cell: %+v", info.series[0].values)
	}
}
