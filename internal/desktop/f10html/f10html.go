// Package f10html renders one F10 column as a rich HTML document.
//
// The figures the document shows are the cells of the column, word for
// word: the document never computes a figure the column does not hold.
// What it adds is a way of seeing them — a KPI card, a trend line, a bar,
// a share of the whole — drawn from those same cells.
//
// The document is self-contained: no script, no stylesheet from the
// network, no font from anywhere but the system. It is one string the
// desktop app hands to a web view, and one file a reader can keep.
package f10html

import (
	"fmt"
	"html"
	"strings"
)

// Kind is what one piece of an F10 column is.
type Kind int

const (
	// Header is a heading of the column.
	Header Kind = iota
	// Table is a table of the column.
	Table
	// Text is a line of prose.
	Text
)

// Section is one piece of an F10 column.
//
// The column is TDX's plain text; it is read into sections before it is
// drawn, so that a table keeps its rows and columns and a line of prose
// keeps its own place.
type Section struct {
	// Kind is what the section is.
	Kind Kind
	// Title is the heading of a header section.
	Title string
	// Header names the columns of a table. It is empty for a listing of
	// labels and their values, which TDX writes without a header row.
	Header []string
	// Pairs tells that the rows of a table are labels and their values.
	Pairs bool
	// Rows are the rows of a table.
	Rows [][]string
	// Text is the line of a text section.
	Text string
}

// Highlight is one row or one line of the column the model pointed at.
type Highlight struct {
	// Section is where in the column the row or the line stands.
	Section int
	// Title is the heading of that place.
	Title string
	// Label names the row or the line.
	Label string
	// Values are the cells of the row, as the column holds them.
	Values []string
}

// Metric is one figure of the column, read from it.
type Metric struct {
	// Label names the figure.
	Label string
	// Value is the cell of the column, as it is written there.
	Value string
}

// Chart is one figure of the column, drawn from it.
type Chart struct {
	// Title names the chart.
	Title string
	// Kind is how the chart is drawn: "bar" or "line".
	Kind string
	// Categories are the names of the points, and Values their figures.
	Categories []string
	Values     []float64
	// Labels are the values as the column writes them.
	Labels []string
}

// Plan is what the model chose to show of the column.
type Plan struct {
	// Summary is what the model wrote about the column.
	Summary string
	// Highlights are the rows and the lines it pointed at.
	Highlights []Highlight
	// Metrics are the figures it picked.
	Metrics []Metric
	// Charts are the figures it asked to be drawn.
	Charts []Chart
	// Warnings say what of the plan was dropped and why.
	Warnings []string
}

// Document is one F10 column as a document.
type Document struct {
	// Code is the stock the column belongs to.
	Code string
	// Name is the name of the stock.
	Name string
	// Block is the column itself.
	Block string
	// Sections are the pieces of the column.
	Sections []Section
	// Plan is what the model chose of the column.
	Plan Plan
	// HasPlan tells that the plan was made: without it the document
	// shows the column alone, and says so.
	HasPlan bool
}

// Render turns the document into the HTML of the page.
func Render(doc Document) string {
	var b strings.Builder
	b.WriteString("<!doctype html>\n<html lang=\"zh-CN\">\n<head>\n")
	b.WriteString("<meta charset=\"utf-8\">\n")
	b.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	b.WriteString("<title>")
	b.WriteString(escape(doc.title()))
	b.WriteString("</title>\n<style>\n")
	b.WriteString(styleSheet)
	b.WriteString("\n</style>\n</head>\n<body>\n")
	b.WriteString(renderHeader(doc))
	b.WriteString("<div class=\"doc-body\">\n")
	b.WriteString(renderPlan(doc))
	b.WriteString(renderSectionsBody(doc))
	b.WriteString(renderFooter(doc))
	b.WriteString("</div>\n</body>\n</html>\n")
	return b.String()
}

// title is what the document is called.
func (d Document) title() string {
	switch {
	case d.Code != "" && d.Block != "":
		return d.Code + " " + d.Block + " · F10"
	case d.Block != "":
		return d.Block + " · F10"
	default:
		return "F10"
	}
}

// renderHeader is the head of the document: which column this is, and the
// promise the document keeps — the figures are the column's own.
func renderHeader(doc Document) string {
	var b strings.Builder
	b.WriteString("<header class=\"doc-head\">\n<div class=\"doc-head-inner\">\n")
	b.WriteString("<div class=\"doc-kicker\">TongStock · F10</div>\n")
	b.WriteString("<h1 class=\"doc-title\">")
	b.WriteString(escape(doc.title()))
	b.WriteString("</h1>\n")
	b.WriteString("<div class=\"doc-meta\">")
	meta := []string{}
	if doc.Name != "" {
		meta = append(meta, escape(doc.Name))
	}
	meta = append(meta, fmt.Sprintf("%d 个小节", docHeadingCount(doc)))
	meta = append(meta, "数值与文字均取自 F10 原文")
	b.WriteString(strings.Join(meta, " · "))
	b.WriteString("</div>\n</div>\n</header>\n")
	return b.String()
}

// renderPlan is the part of the document the model chose: its summary, the
// figures it picked, the charts it asked for and the rows it pointed at.
//
// Without a plan the document says so, and shows the column alone: the
// reader is never left looking at an empty page.
func renderPlan(doc Document) string {
	var b strings.Builder
	if !doc.HasPlan {
		b.WriteString("<section class=\"card plan-empty\">\n")
		b.WriteString("<div class=\"plan-empty-title\">这一栏还没有 AI 视角</div>\n")
		b.WriteString("<div class=\"plan-empty-text\">下面按原文把这一栏重新排了一遍：数字卡片、趋势线、条形与占比都来自原文的表格。让 AI 再挑一遍重点，会在这一页最上面加一层解读。</div>\n")
		b.WriteString("</section>\n")
		return b.String()
	}
	b.WriteString("<section class=\"card plan\">\n")
	if strings.TrimSpace(doc.Plan.Summary) != "" {
		b.WriteString("<div class=\"plan-label\">AI 摘要</div>\n")
		b.WriteString("<p class=\"plan-summary\">")
		b.WriteString(escape(doc.Plan.Summary))
		b.WriteString("</p>\n")
	}
	if len(doc.Plan.Metrics) > 0 {
		b.WriteString("<div class=\"plan-label\">AI 挑出的关键指标</div>\n")
		b.WriteString("<div class=\"kpi-grid\">\n")
		for _, metric := range doc.Plan.Metrics {
			b.WriteString(kpiCard(metric.Label, metric.Value))
		}
		b.WriteString("</div>\n")
	}
	if len(doc.Plan.Charts) > 0 {
		b.WriteString("<div class=\"plan-label\">AI 挑出的图表</div>\n")
		b.WriteString("<div class=\"chart-grid\">\n")
		for _, chart := range doc.Plan.Charts {
			b.WriteString(planChart(chart))
		}
		b.WriteString("</div>\n")
	}
	if len(doc.Plan.Highlights) > 0 {
		b.WriteString("<div class=\"plan-label\">AI 点了这些行</div>\n")
		b.WriteString("<ul class=\"plan-highlights\">\n")
		for _, highlight := range doc.Plan.Highlights {
			b.WriteString("<li>")
			if strings.TrimSpace(highlight.Title) != "" {
				b.WriteString("<span class=\"hl-title\">")
				b.WriteString(escape(highlight.Title))
				b.WriteString("</span>")
			}
			b.WriteString("<span class=\"hl-label\">")
			b.WriteString(escape(highlight.Label))
			b.WriteString("</span>")
			if len(highlight.Values) > 0 {
				b.WriteString("<span class=\"hl-values\">")
				b.WriteString(escape(strings.Join(highlight.Values, "　")))
				b.WriteString("</span>")
			}
			b.WriteString("</li>\n")
		}
		b.WriteString("</ul>\n")
	}
	if len(doc.Plan.Warnings) > 0 {
		b.WriteString("<p class=\"plan-warnings\">已丢弃没有核实的部分：")
		b.WriteString(escape(strings.Join(doc.Plan.Warnings, "；")))
		b.WriteString("</p>\n")
	}
	b.WriteString("</section>\n")
	return b.String()
}

// renderSectionsBody is the column as sections: a heading, a table drawn
// with the figures of its own cells, and a line of prose.
func renderSectionsBody(doc Document) string {
	var b strings.Builder
	index := docIndexHeadings(doc)
	b.WriteString("<nav class=\"toc\">\n")
	for i, section := range doc.Sections {
		if section.Kind != Header || index[i] {
			continue
		}
		name, _ := sectionName(section.Title)
		if name == "" {
			continue
		}
		b.WriteString("<a href=\"#sec")
		b.WriteString(fmt.Sprintf("%d", i))
		b.WriteString("\">")
		b.WriteString(escape(name))
		b.WriteString("</a>\n")
	}
	b.WriteString("</nav>\n")
	b.WriteString("<main class=\"sections\">\n")
	// A heading opens a section, and the tables and the lines under it
	// belong to that section until the next heading comes.
	open := false
	heading := ""
	for i, section := range doc.Sections {
		switch section.Kind {
		case Header:
			if index[i] {
				// The column writes its own list of what is in it; the
				// page has a list of its own, and does not write it twice.
				continue
			}
			name, note := sectionName(section.Title)
			if open {
				b.WriteString("</section>\n")
			}
			b.WriteString("<section class=\"sec\" id=\"sec")
			b.WriteString(fmt.Sprintf("%d", i))
			b.WriteString("\">\n")
			b.WriteString("<h2 class=\"sec-title\">")
			b.WriteString(escape(name))
			b.WriteString("</h2>\n")
			if note != "" {
				b.WriteString("<div class=\"sec-note\">")
				b.WriteString(escape(note))
				b.WriteString("</div>\n")
			}
			open = true
			heading = name
		case Text:
			if isTitleLine(section.Text) {
				// The line that names the column and its date belongs to
				// the head of the document.
				continue
			}
			for _, line := range proseLines(section.Text) {
				if isIndexText(line) {
					// The list of the sections belongs to the navigation.
					continue
				}
				b.WriteString("<p class=\"prose\">")
				b.WriteString(escape(line))
				b.WriteString("</p>\n")
			}
		case Table:
			b.WriteString(renderTable(section, i, doc.Plan, heading))
		}
	}
	if open {
		b.WriteString("</section>\n")
	}
	b.WriteString("</main>\n")
	return b.String()
}

// docIndexHeadings are the headings that are the column's own list of its
// sections: TDX writes them before the first section, and the page has a
// navigation of its own.
func docIndexHeadings(doc Document) map[int]bool {
	out := map[int]bool{}
	first := -1
	for i, section := range doc.Sections {
		if section.Kind != Header {
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(section.Title), "1.") {
			first = i
			break
		}
	}
	if first < 0 {
		return out
	}
	for i, section := range doc.Sections {
		if i >= first {
			break
		}
		if section.Kind == Header {
			out[i] = true
		}
	}
	return out
}

// sectionName is the name of a section and the facts that follow it: the
// name is what the page calls it, and the facts (the date it was written
// on, how many rows it holds) are the note under it.
func sectionName(title string) (string, string) {
	title = strings.TrimSpace(title)
	if i := strings.Index(title, " "); i > 0 {
		return title[:i], strings.TrimSpace(title[i+1:])
	}
	return title, ""
}

// proseLines are the paragraphs of a line of prose: TDX writes several of
// them in one line, each of them beginning with a bullet.
func proseLines(text string) []string {
	parts := strings.Split(text, "●")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		line := proseText(part)
		if line == "" {
			continue
		}
		out = append(out, line)
	}
	return out
}

// isIndexLine tells that a heading is the column's own list of its
// sections: TDX writes it with the brackets of the sections it names.
func isIndexLine(title string) bool {
	return strings.Contains(title, "【")
}

// isTitleLine tells that a line of prose names the column itself and the
// day it was written on.
func isTitleLine(text string) bool {
	return strings.Contains(text, "◇") || strings.Contains(text, "更新日期")
}

// isIndexText tells that a line of prose is the column's own list of
// its sections.
func isIndexText(text string) bool {
	return strings.Contains(text, "本栏包括") || strings.Contains(text, "本栏含")
}

// docHeadingCount is the number of the sections the document has.
func docHeadingCount(doc Document) int {
	count := 0
	index := docIndexHeadings(doc)
	for i, section := range doc.Sections {
		if section.Kind == Header && !index[i] && !isIndexLine(section.Title) {
			count++
		}
	}
	return count
}

// renderFooter says where the figures come from.
func renderFooter(doc Document) string {
	return "<footer class=\"doc-foot\">本页由 TongStock 生成：所有数值与文字均取自通达信 F10 原文「" +
		escape(doc.Block) + "」，图表由这些单元格绘制，AI 只负责挑选与命名。</footer>\n"
}

// escape is the text of the document, safe to put in HTML.
func escape(text string) string {
	return html.EscapeString(text)
}
