package desktop

import (
	"strings"
	"testing"

	"github.com/sjzsdu/tongstock/internal/desktop/f10html"
)

// The document of an F10 column.
//
// The page shows the document of the column in a web view inside the
// window. The document is made of the cells of the column and the plan of
// the model, and the host keeps it so that the same column does not make
// it twice.

// TestTheDocumentCarriesTheColumnAndThePlan is what the document is made
// of: the pieces of the column and the plan of the model.
func TestTheDocumentCarriesTheColumnAndThePlan(t *testing.T) {
	content := CompanyContentView{
		Text: "【1.基本资料】\n",
		Sections: []CompanySection{
			{Kind: CompanySectionHeader, Title: "1.基本资料"},
			{
				Kind:   CompanySectionTable,
				Header: []string{"财务指标", "2026-09-30", "2025-12-31"},
				Rows:   [][]string{{"每股收益", "1.3514", "0.8262"}},
			},
		},
	}
	plan := F10BeautifyView{
		Block:   "财务分析",
		Summary: "每股收益 1.3514 元。",
		Metrics: []F10BeautifyMetric{{Label: "每股收益", Value: "1.3514"}},
		Highlights: []F10BeautifyHighlight{
			{Section: 1, Title: "1.基本资料", Label: "每股收益", Values: []string{"1.3514", "0.8262"}},
		},
		Charts: []F10BeautifyChart{
			{Title: "每股收益", Kind: "bar", Categories: []string{"2026-09-30"}, Values: []float64{1.3514}, Labels: []string{"1.3514"}},
		},
		Warnings: []string{"摘要里有 1 句带原文没有的数字，未显示"},
	}
	doc := F10HTMLDocument("600519", "贵州茅台", "财务分析", content, plan, true)
	if doc.Code != "600519" || doc.Name != "贵州茅台" || doc.Block != "财务分析" {
		t.Fatalf("the document does not name the column: %+v", doc)
	}
	if len(doc.Sections) != 2 {
		t.Fatalf("the pieces of the column are not in the document: %+v", doc.Sections)
	}
	if doc.Sections[0].Kind != f10html.Header || doc.Sections[1].Kind != f10html.Table {
		t.Errorf("the pieces of the column are not read as they are: %+v", doc.Sections)
	}
	if doc.Sections[1].Rows[0][1] != "1.3514" {
		t.Errorf("the cells of the column are not in the document: %+v", doc.Sections[1].Rows)
	}
	if doc.Plan.Summary != plan.Summary || len(doc.Plan.Metrics) != 1 {
		t.Errorf("the plan of the model is not in the document: %+v", doc.Plan)
	}
	if len(doc.Plan.Highlights) != 1 || doc.Plan.Highlights[0].Label != "每股收益" {
		t.Errorf("the rows the model pointed at are not in the document: %+v", doc.Plan.Highlights)
	}
	if len(doc.Plan.Charts) != 1 || doc.Plan.Charts[0].Values[0] != 1.3514 {
		t.Errorf("the charts of the model are not in the document: %+v", doc.Plan.Charts)
	}
	if len(doc.Plan.Warnings) != 1 {
		t.Errorf("the warnings of the model are not in the document: %+v", doc.Plan.Warnings)
	}
}

// TestTheDocumentIsMadeOfTheCellsOfTheColumn is the promise of the
// document: the figures it shows are the cells of the column.
func TestTheDocumentIsMadeOfTheCellsOfTheColumn(t *testing.T) {
	content := CompanyContentView{
		Sections: []CompanySection{
			{
				Kind:   CompanySectionTable,
				Header: []string{"财务指标", "2026-09-30", "2025-12-31"},
				Rows:   [][]string{{"每股收益", "1.3514", "0.8262"}},
			},
		},
	}
	doc := F10HTMLDocument("600519", "", "财务分析", content, F10BeautifyView{}, false)
	html := f10html.Render(doc)
	for _, want := range []string{"1.3514", "0.8262", "每股收益"} {
		if !strings.Contains(html, want) {
			t.Errorf("the document does not show the cell %q", want)
		}
	}
	if !strings.Contains(html, "这一栏还没有 AI 视角") {
		t.Error("the document does not say that there is no plan yet")
	}
}

// TestTheHostKeepsTheDocumentOfAColumn: the same column gives the
// document that was made, and another column gives another one.
func TestTheHostKeepsTheDocumentOfAColumn(t *testing.T) {
	host := &f10HTMLHost{}
	made := 0
	build := func() string {
		made++
		return "document"
	}
	if got := host.document("a", build); got != "document" {
		t.Fatalf("the document of the column is not made: %q", got)
	}
	if got := host.document("a", build); got != "document" || made != 1 {
		t.Errorf("the document of a column is made twice: %q, made %d times", got, made)
	}
	if got := host.document("b", build); got != "document" || made != 2 {
		t.Errorf("the document of another column is not made: %q, made %d times", got, made)
	}
}

// TestTheHostSaysWhenThereIsNoWindow: a window that cannot make a web
// view leaves the page to draw the column the old way.
func TestTheHostSaysWhenThereIsNoWindow(t *testing.T) {
	host := &f10HTMLHost{}
	if host.show("a", "document") {
		t.Error("the host puts a document on a page that does not exist")
	}
	if host.ensure() != nil {
		t.Error("the host makes a web view without a window")
	}
}
