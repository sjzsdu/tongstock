package tdx

import (
	"strings"
	"testing"
)

// findTable returns the first table of the sections.
func findTable(t *testing.T, sections []CompanySection) CompanySection {
	t.Helper()
	for _, section := range sections {
		if section.Kind == CompanySectionTable {
			return section
		}
	}
	t.Fatalf("no table in %d sections", len(sections))
	return CompanySection{}
}

func TestParseCompanyTextReadsAGridAsATable(t *testing.T) {
	text := strings.Join([]string{
		"【1.主要财务指标】",
		"┌──────────┬──────┬──────┐",
		"│财务指标   │2026-09-30│2025-12-31│",
		"├──────────┼──────┼──────┤",
		"│审计意见   │未经审计│无保留意见│",
		"│净利润     │ 738910.70│ 403731.09│",
		"└──────────┴──────┴──────┘",
	}, "\n")

	sections := ParseCompanyText(text)
	if len(sections) != 2 {
		t.Fatalf("got %d sections, want 2: %+v", len(sections), sections)
	}
	if sections[0].Kind != CompanySectionHeader || sections[0].Title != "1.主要财务指标" {
		t.Fatalf("first section is %+v, want the heading", sections[0])
	}
	table := findTable(t, sections)
	if len(table.Header) != 3 || table.Header[0] != "财务指标" || table.Header[1] != "2026-09-30" {
		t.Fatalf("header is %v, want the row that names the columns", table.Header)
	}
	if len(table.Rows) != 2 || table.Rows[0][0] != "审计意见" || table.Rows[1][1] != "738910.70" {
		t.Fatalf("rows are %v, want the rows under the header", table.Rows)
	}
}

func TestParseCompanyTextReadsAListingAsPairs(t *testing.T) {
	text := strings.Join([]string{
		"【1.基本资料】",
		"┌───────┬───────────────────────────────┐",
		"│公司名称│中远海运能源运输股份有限公司      │",
		"├───────┼───────────────────────────────┤",
		"│证券简称│中远海能                       │",
		"└───────┴───────────────────────────────┘",
	}, "\n")

	table := findTable(t, ParseCompanyText(text))
	if !table.Pairs {
		t.Fatalf("the listing is not pairs: %+v", table)
	}
	if len(table.Header) != 0 {
		t.Fatalf("the listing has a header %v, want none", table.Header)
	}
	if len(table.Rows) != 2 || table.Rows[0][0] != "公司名称" || table.Rows[1][1] != "中远海能" {
		t.Fatalf("rows are %v, want the labels with their values", table.Rows)
	}
}

func TestParseCompanyTextSplitsTwoPairsOnOneLine(t *testing.T) {
	// TDX puts two labels on one line when the table has the room for
	// it: the listing is read as one pair per line.
	text := strings.Join([]string{
		"┌───────┬───────────┬───────┬───────────┤",
		"│证券简称│中远海能   │证券代码│600026     │",
		"├───────┼───────────┴───────┴───────────┤",
		"│曾用简称│中海发展->中海发展                │",
		"└───────┴────────────────────────────────┘",
	}, "\n")

	table := findTable(t, ParseCompanyText(text))
	if !table.Pairs {
		t.Fatalf("the listing is not pairs: %+v", table)
	}
	want := [][]string{
		{"证券简称", "中远海能"},
		{"证券代码", "600026"},
		{"曾用简称", "中海发展->中海发展"},
	}
	if len(table.Rows) != len(want) {
		t.Fatalf("rows are %v, want %v", table.Rows, want)
	}
	for i, row := range want {
		if len(table.Rows[i]) != 2 || table.Rows[i][0] != row[0] || table.Rows[i][1] != row[1] {
			t.Fatalf("row %d is %v, want %v", i, table.Rows[i], row)
		}
	}
}

func TestParseCompanyTextJoinsAWrappedCell(t *testing.T) {
	// A cell too long for its column wraps into the line below it.
	text := strings.Join([]string{
		"┌─────────┬───────┬───────┐",
		"│加权净资产│14.79 │ 2025  │",
		"├─────────┼───────┼───────┤",
		"│收益率(%)│       │       │",
		"├─────────┼───────┼───────┤",
		"│每股收益   │1.3514 │ 0.8262│",
		"└─────────┴───────┴───────┘",
	}, "\n")

	table := findTable(t, ParseCompanyText(text))
	if len(table.Header) != 3 || table.Header[0] != "加权净资产收益率(%)" {
		t.Fatalf("header is %v, want the wrapped cell joined", table.Header)
	}
	if len(table.Rows) != 1 || table.Rows[0][0] != "每股收益" {
		t.Fatalf("rows are %v, want the row under the header", table.Rows)
	}
}

func TestParseCompanyTextJoinsAWrappedHeader(t *testing.T) {
	// The header of a table wraps as well: the rest of its text is on
	// the line below it.
	text := strings.Join([]string{
		"┌───────────────┬──────────────┬────────┐",
		"│股东名称       │拟变动数量上限│股东身份│",
		"│               │          (股)│        │",
		"├───────────────┼──────────────┼────────┤",
		"│朱迈进         │         25745│董事    │",
		"└───────────────┴──────────────┴────────┘",
	}, "\n")

	table := findTable(t, ParseCompanyText(text))
	if len(table.Header) != 3 || table.Header[1] != "拟变动数量上限(股)" {
		t.Fatalf("header is %v, want the wrapped cell joined", table.Header)
	}
	if len(table.Rows) != 1 || table.Rows[0][0] != "朱迈进" {
		t.Fatalf("rows are %v, want the row under the header", table.Rows)
	}
}

func TestParseCompanyTextReadsAFullWidthRowAsProse(t *testing.T) {
	text := strings.Join([]string{
		"┌─────────┬───────┐",
		"│●最新指标 │2026-09│",
		"├─────────┴───────┤",
		"│●最新公告:2026-12-08 16:59 中远海能发布公告│",
		"└─────────────────┘",
	}, "\n")

	sections := ParseCompanyText(text)
	if len(sections) != 2 {
		t.Fatalf("got %d sections, want 2: %+v", len(sections), sections)
	}
	table := sections[0]
	if table.Kind != CompanySectionTable || len(table.Rows) != 1 {
		t.Fatalf("first section is %+v, want the grid", table)
	}
	if sections[1].Kind != CompanySectionText || !strings.HasPrefix(sections[1].Text, "●最新公告") {
		t.Fatalf("second section is %+v, want the full width row as prose", sections[1])
	}
}

func TestParseCompanyTextReadsAHeadingAndProse(t *testing.T) {
	text := strings.Join([]string{
		"最新提示☆ ◇600026 中远海能 更新日期：2026-12-21◇ 通达信沪深京F10",
		"★本栏包括【1.最新提示】【2.互动问答】",
		"",
		"【1.最新提示】",
		"【主营业务】",
		" 本集团主要从事原油、成品油、液化天然气等散装液体危险货物的海上运输，",
		" 以油轮运输和LNG运输为两大核心主业。",
	}, "\n")

	sections := ParseCompanyText(text)
	if len(sections) != 5 {
		t.Fatalf("got %d sections, want 5: %+v", len(sections), sections)
	}
	if sections[0].Kind != CompanySectionText || !strings.Contains(sections[0].Text, "通达信沪深京F10") {
		t.Fatalf("first section is %+v, want the line of the block", sections[0])
	}
	if sections[1].Kind != CompanySectionText || !strings.Contains(sections[1].Text, "互动问答") {
		t.Fatalf("second section is %+v, want the table of contents", sections[1])
	}
	if sections[2].Kind != CompanySectionHeader || sections[2].Title != "1.最新提示" {
		t.Fatalf("third section is %+v, want the heading", sections[2])
	}
	if sections[3].Kind != CompanySectionHeader || sections[3].Title != "主营业务" {
		t.Fatalf("fourth section is %+v, want the heading", sections[3])
	}
	if sections[4].Kind != CompanySectionText || !strings.Contains(sections[4].Text, "海上运输") {
		t.Fatalf("fifth section is %+v, want the paragraph under the heading", sections[4])
	}
}

func TestParseCompanyTextJoinsAWrappedParagraph(t *testing.T) {
	text := strings.Join([]string{
		"【主营业务】",
		" 本集团主要从事原油、成品油、液化天然气等散装液体危险货物的海上运输，",
		" 以油轮运输和LNG运输为两大核心主业。",
		"",
		"【最新财报】",
	}, "\n")

	sections := ParseCompanyText(text)
	if len(sections) != 3 {
		t.Fatalf("got %d sections, want 3: %+v", len(sections), sections)
	}
	want := "本集团主要从事原油、成品油、液化天然气等散装液体危险货物的海上运输，以油轮运输和LNG运输为两大核心主业。"
	if sections[1].Text != want {
		t.Fatalf("the paragraph is %q, want %q", sections[1].Text, want)
	}
}

func TestParseCompanyTextKeepsASentenceOnItsOwnLine(t *testing.T) {
	// A cell that starts a new sentence starts a new line.
	text := strings.Join([]string{
		"┌──────┬────────────────────────────────┐",
		"│12-10 │问：本次关联光租期限长达20年。  │",
		"│      │答：本次船舶布局采用自建。      │",
		"└──────┴────────────────────────────────┘",
	}, "\n")

	table := findTable(t, ParseCompanyText(text))
	if len(table.Rows) != 1 {
		t.Fatalf("rows are %v, want one", table.Rows)
	}
	if !strings.Contains(table.Rows[0][1], "\n") {
		t.Fatalf("the cell is %q, want the answer on its own line", table.Rows[0][1])
	}
}

func TestParseCompanyTextOfAnEmptyBlockIsEmpty(t *testing.T) {
	if sections := ParseCompanyText(""); len(sections) != 0 {
		t.Fatalf("got %d sections, want none", len(sections))
	}
	if sections := ParseCompanyText("\n\r\n  \n"); len(sections) != 0 {
		t.Fatalf("got %d sections, want none", len(sections))
	}
}
