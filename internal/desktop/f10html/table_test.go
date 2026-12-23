package f10html

import (
	"regexp"
	"strings"
	"testing"
)

// The names of the charts of a document: what a reader reads first on a
// card, and the only thing that tells one chart from the next.
var chartTitlePattern = regexp.MustCompile("<div class=\"chart-title\">(.*?)</div>")

// chartTitles are the names of the charts of a document.
func chartTitles(html string) []string {
	matches := chartTitlePattern.FindAllStringSubmatch(html, -1)
	out := make([]string, 0, len(matches))
	for _, match := range matches {
		name := strings.TrimSpace(match[1])
		name = strings.ReplaceAll(name, "<span class=\"chart-unit\">单位：", "")
		name = strings.ReplaceAll(name, "</span>", "")
		out = append(out, name)
	}
	return out
}

// TestAChartIsNamedAfterItsIndicators: a chart is named after the
// indicators it draws, not after the section it stands under. The
// section is named on the page already, and a chart that repeats it says
// nothing of its own.
func TestAChartIsNamedAfterItsIndicators(t *testing.T) {
	html := Render(testDocument())
	titles := chartTitles(html)
	if len(titles) == 0 {
		t.Fatal("the document draws no chart")
	}
	for _, title := range titles {
		if strings.Contains(title, "主要财务指标") {
			t.Errorf("the chart is named after the section: %q", title)
		}
	}
	found := false
	for _, title := range titles {
		if strings.Contains(title, "归母净利(未调整:万)") {
			found = true
		}
	}
	if !found {
		t.Errorf("no chart is named after the indicator it draws: %v", titles)
	}
}

// TestTheChartsCarryNoBoilerplate: a note that says the same thing on
// every chart of every document is noise, and is taken away.
func TestTheChartsCarryNoBoilerplate(t *testing.T) {
	html := Render(testDocument())
	for _, noise := range []string{
		"按报告期排列",
		"数据取自原文表格",
		"按数值从大到小排列",
		"AI 挑选，数据取自原文",
	} {
		if strings.Contains(html, noise) {
			t.Errorf("the document still carries the note %q", noise)
		}
	}
}

// TestTheUnitOfAChartIsSaidOnce: a chart names the unit it is counted in
// once, and the labels of its indicators do not say it again.
func TestTheUnitOfAChartIsSaidOnce(t *testing.T) {
	doc := Document{
		Code: "601688", Name: "华泰证券", Block: "最新提示",
		Sections: []Section{
			{Kind: Header, Title: "最新提醒"},
			{
				Kind:   Table,
				Header: []string{"最新主要指标", "2026-09-30", "2026-06-30"},
				Rows: [][]string{
					{"每股收益(元)", "1.6000", "1.2500"},
					{"每股经营现金流(元)", "1.8000", "1.4000"},
				},
			},
		},
	}
	titles := chartTitles(Render(doc))
	if len(titles) != 1 {
		t.Fatalf("the document draws %d charts, wanted one: %v", len(titles), titles)
	}
	if titles[0] != "每股收益、每股经营现金流（元）" {
		t.Errorf("the chart is named %q", titles[0])
	}
}

// TestAUnitWrittenTwoWaysIsOneUnit: a table that writes 万 in one row
// and 万元 in another holds one unit, and the chart says so once.
func TestAUnitWrittenTwoWaysIsOneUnit(t *testing.T) {
	doc := Document{
		Code: "601688", Name: "华泰证券", Block: "最新提示",
		Sections: []Section{
			{Kind: Header, Title: "最新财报"},
			{
				Kind:   Table,
				Header: []string{"最新主要指标", "2026-09-30", "2026-06-30"},
				Rows: [][]string{
					{"营业收入(万元)", "3174776.26", "2365799.27"},
					{"归属母公司净利润(万)", "1504079.75", "1169153.90"},
				},
			},
		},
	}
	titles := chartTitles(Render(doc))
	if len(titles) != 1 {
		t.Fatalf("the document draws %d charts, wanted one: %v", len(titles), titles)
	}
	if titles[0] != "营业收入、归属母公司净利润（万元）" {
		t.Errorf("the chart is named %q", titles[0])
	}
}

// TestATableThatKeepsItsPeriodsInItsFirstColumnIsDrawnAsATrend: a table
// of the shareholder numbers over the days holds its periods in its first
// column, and is read the other way round.
func TestATableThatKeepsItsPeriodsInItsFirstColumnIsDrawnAsATrend(t *testing.T) {
	doc := Document{
		Code: "601688", Name: "华泰证券", Block: "最新提示",
		Sections: []Section{
			{Kind: Header, Title: "7.融资融券"},
			{
				Kind:   Table,
				Header: []string{"交易日期", "融资余额(万元)", "融资融券余额(万元)"},
				Rows: [][]string{
					{"2026-12-22", "613500.40", "614898.29"},
					{"2026-12-21", "614729.12", "616191.62"},
					{"2026-12-18", "615047.77", "616510.35"},
				},
			},
		},
	}
	html := Render(doc)
	titles := chartTitles(html)
	if len(titles) != 1 {
		t.Fatalf("the document draws %d charts, wanted one: %v", len(titles), titles)
	}
	for _, want := range []string{"融资余额", "融资融券余额", "（万元）"} {
		if !strings.Contains(titles[0], want) {
			t.Errorf("the chart is named %q, wanted it to name %q", titles[0], want)
		}
	}
	// The periods of the table are the axis of the chart.
	if !strings.Contains(html, "26-12") {
		t.Error("the chart does not name the periods of the table")
	}
}

// TestAPeriodWithoutAFigureBreaksTheLine: a period the column did not
// fill is not a figure, and is never drawn as a fall to zero.
func TestAPeriodWithoutAFigureBreaksTheLine(t *testing.T) {
	one := chartSeries{
		label:  "归母净利(调整后:万)",
		values: []float64{0, 8622814.64, 7473407.16},
		text:   []string{"", "8622814.64", "7473407.16"},
	}
	runs := figureRuns(one)
	if len(runs) != 1 {
		t.Fatalf("the line is drawn in %d runs, wanted one: %v", len(runs), runs)
	}
	if len(runs[0]) != 2 || runs[0][0] != 1 {
		t.Errorf("the line runs over %v, wanted the two periods that hold a figure", runs[0])
	}
}

// TestIndicatorsOfAnotherSizeGetAChartOfTheirOwn: an indicator whose
// figures are far below another's would lie flat on the bottom of the
// chart, so it is drawn on a scale of its own.
func TestIndicatorsOfAnotherSizeGetAChartOfTheirOwn(t *testing.T) {
	doc := Document{
		Code: "601688", Name: "华泰证券", Block: "最新提示",
		Sections: []Section{
			{Kind: Header, Title: "最新提醒"},
			{
				Kind:   Table,
				Header: []string{"最新主要指标", "2026-09-30", "2026-06-30"},
				Rows: [][]string{
					{"总股本(万股)", "902686.38", "902686.38"},
					{"实际流通A股(万股)", "730675.81", "730675.81"},
					{"限售流通A股(万股)", "106.00", "149.85"},
				},
			},
		},
	}
	titles := chartTitles(Render(doc))
	if len(titles) != 2 {
		t.Fatalf("the document draws %d charts, wanted two: %v", len(titles), titles)
	}
	if titles[0] != "总股本、实际流通A股（万股）" {
		t.Errorf("the first chart is named %q", titles[0])
	}
	if titles[1] != "限售流通A股（万股）" {
		t.Errorf("the second chart is named %q", titles[1])
	}
}
