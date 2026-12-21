package desktop

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The AI beautification of an F10 column.
//
// The model never supplies a value. It picks the rows and the columns worth
// showing, names them, and says what a chart should plot; every number the
// page shows is read from the F10 block again. What the model writes in
// prose is kept only when every number in it occurs in the block, and every
// line it points at must occur in the block word for word. The promise the
// button makes — the information is faithful — is therefore a property the
// program checks, not a hope about the model.

// F10BeautifyView is the plan for one F10 column, checked against it.
type F10BeautifyView struct {
	// Block is the column the plan is for.
	Block string `json:"block"`
	// Summary is what the model wrote about the column. It holds only the
	// sentences whose every number occurs in the column.
	Summary string `json:"summary"`
	// Highlights are the rows and the lines of the column the model
	// pointed at, with the values they hold.
	Highlights []F10BeautifyHighlight `json:"highlights"`
	// Metrics are the figures the page shows as they are.
	Metrics []F10BeautifyMetric `json:"metrics"`
	// Charts are the figures the page draws.
	Charts []F10BeautifyChart `json:"charts"`
	// Warnings say what of the plan was dropped and why.
	Warnings []string `json:"warnings"`
}

// F10BeautifyHighlight is one row or one line of the column the model
// pointed at, with the values it holds.
type F10BeautifyHighlight struct {
	// Section is the section of the block the row or the line is in.
	Section int `json:"section"`
	// Title is the title of that section.
	Title string `json:"title"`
	// Label names the row or the line.
	Label string `json:"label"`
	// Values are the cells of the row, as the block holds them.
	Values []string `json:"values"`
}

// F10BeautifyMetric is one figure of the column, read from it.
type F10BeautifyMetric struct {
	// Label names the figure.
	Label string `json:"label"`
	// Value is the cell of the block, as it is written there.
	Value string `json:"value"`
}

// F10BeautifyChart is one figure of the column, drawn from it.
type F10BeautifyChart struct {
	// Title names the chart.
	Title string `json:"title"`
	// Kind is how the chart is drawn: "bar" or "line".
	Kind string `json:"kind"`
	// Categories are the names of the points, and Values their figures.
	Categories []string  `json:"categories"`
	Values     []float64 `json:"values"`
	// Labels are the values as the block writes them, so that the chart
	// shows the same figures as the table.
	Labels []string `json:"labels"`
}

// The plan the model answers, before it is checked against the block.
type f10BeautifySpec struct {
	Summary    string             `json:"summary"`
	Highlights []f10HighlightSpec `json:"highlights"`
	Metrics    []f10MetricSpec    `json:"metrics"`
	Charts     []f10ChartSpec     `json:"charts"`
}

type f10HighlightSpec struct {
	Section int    `json:"section"`
	Row     string `json:"row"`
	Quote   string `json:"quote"`
}

type f10MetricSpec struct {
	Section int    `json:"section"`
	Row     string `json:"row"`
	Column  int    `json:"column"`
	Label   string `json:"label"`
}

type f10ChartSpec struct {
	Section int    `json:"section"`
	Row     string `json:"row"`
	Column  int    `json:"column"`
	Title   string `json:"title"`
}

// f10BeautifySystemPrompt tells the model what it may and may not do.
const f10BeautifySystemPrompt = `你是证券 F10 资料的版面助手。你要为一个 F10 栏目给出更好读的展示方案。

铁律：
1. 不得编造原文没有的信息。你不提供任何数值——所有数值由程序从原文取回。
2. 你只做三件事：挑选值得突出的行和列、给它们起名字、建议画什么图。
3. 引用原文时必须逐字复制原文里的行名或整行，不得改写、不得拼接。
4. 你写的说明里出现的每个数字都必须能在原文里找到；含未知数字的句子会被丢弃。
5. 只输出一个 JSON 对象，不要 Markdown 代码块，不要任何解释文字。`

// f10BeautifySchema is the shape of the answer the model gives.
const f10BeautifySchema = `{
  "summary": "一两句话说明这个栏目讲什么；其中的数字必须都在原文里",
  "highlights": [
    {"section": 1, "row": "表格里的行名，逐字复制"},
    {"section": 2, "quote": "正文里的一整行，逐字复制"}
  ],
  "metrics": [
    {"section": 1, "row": "每股收益", "column": 1, "label": "每股收益"}
  ],
  "charts": [
    {"section": 1, "row": "每股收益", "title": "每股收益"},
    {"section": 1, "column": 1, "title": "净利润"}
  ]
}`

// f10BeautifyUserPrompt is what the model is asked: the structure of the
// column, the column itself, and the shape of the answer.
func f10BeautifyUserPrompt(code, block string, source string, sections []CompanySection) string {
	var b strings.Builder
	fmt.Fprintf(&b, "股票：%s\n栏目：%s\n\n", code, block)
	b.WriteString("【栏目结构】\n")
	titles := f10SectionTitles(sections)
	for i, section := range sections {
		switch section.Kind {
		case CompanySectionTable:
			fmt.Fprintf(&b, "section %d：表格「%s」\n", i, titles[i])
			if len(section.Header) > 0 {
				fmt.Fprintf(&b, "  列：%s\n", strings.Join(section.Header, " | "))
			}
			labels := f10RowLabels(section)
			if len(labels) > 0 {
				fmt.Fprintf(&b, "  行名：%s\n", strings.Join(labels, " / "))
			}
		case CompanySectionText:
			fmt.Fprintf(&b, "section %d：正文「%s」\n", i, titles[i])
		default:
			fmt.Fprintf(&b, "section %d：标题「%s」\n", i, titles[i])
		}
	}
	b.WriteString("\n【原文】\n")
	// 原文整份给模型，不按长度截断：栏目里的每一行、每一个数字都要在
	// 模型的眼前，方案才谈得上是针对这个栏目排的。
	b.WriteString(source)
	b.WriteString("\n【原文到此结束，它是这个栏目的完整内容】")
	b.WriteString("\n\n【输出格式】\n")
	b.WriteString(f10BeautifySchema)
	return b.String()
}

// f10SectionTitles are the names of the sections of a block: a table or
// a line of prose takes the name of the heading it stands under, so that
// the model and the reader call it what the block calls it.
func f10SectionTitles(sections []CompanySection) []string {
	out := make([]string, len(sections))
	title := ""
	for i, section := range sections {
		if section.Kind == CompanySectionHeader {
			title = section.Title
			out[i] = section.Title
			continue
		}
		out[i] = title
	}
	return out
}

// f10RowLabels are the names of the rows of a table: the first cell of
// every row, as the block writes it.
func f10RowLabels(section CompanySection) []string {
	out := make([]string, 0, len(section.Rows))
	for _, row := range section.Rows {
		if len(row) == 0 {
			continue
		}
		label := strings.TrimSpace(row[0])
		if label == "" {
			continue
		}
		out = append(out, label)
	}
	return out
}

// parseF10Beautify reads the answer of the model and checks it against the
// column. What cannot be checked is dropped, and the plan says what was.
func parseF10Beautify(raw, source string, sections []CompanySection) (F10BeautifyView, error) {
	spec, err := decodeF10BeautifySpec(raw)
	if err != nil {
		return F10BeautifyView{}, err
	}
	numbers := f10SourceNumbers(source)
	view := F10BeautifyView{}
	summary, dropped := f10VerifiedText(spec.Summary, numbers)
	view.Summary = summary
	if dropped > 0 {
		view.Warnings = append(view.Warnings, fmt.Sprintf("摘要里有 %d 句带原文没有的数字，未显示", dropped))
	}
	titles := f10SectionTitles(sections)
	for _, item := range spec.Highlights {
		highlight, ok := f10VerifiedHighlight(item, sections)
		if !ok {
			view.Warnings = append(view.Warnings, "要点不在原文里，未显示")
			continue
		}
		highlight.Title = titles[highlight.Section]
		view.Highlights = append(view.Highlights, highlight)
	}
	for _, item := range spec.Metrics {
		metric, ok := f10VerifiedMetric(item, sections, numbers)
		if !ok {
			view.Warnings = append(view.Warnings, "指标不在原文里，未显示")
			continue
		}
		view.Metrics = append(view.Metrics, metric)
	}
	for _, item := range spec.Charts {
		chart, ok := f10VerifiedChart(item, sections, numbers)
		if !ok {
			view.Warnings = append(view.Warnings, "图表取不到原文里的数据，未显示")
			continue
		}
		view.Charts = append(view.Charts, chart)
	}
	if view.Summary == "" && len(view.Highlights) == 0 && len(view.Metrics) == 0 && len(view.Charts) == 0 {
		return F10BeautifyView{}, fmt.Errorf("AI 的方案没有一条能在原文里核实")
	}
	return view, nil
}

// decodeF10BeautifySpec reads the JSON of the answer, whether it stands
// alone or comes wrapped in a code block.
func decodeF10BeautifySpec(raw string) (f10BeautifySpec, error) {
	text := strings.TrimSpace(raw)
	if start := strings.Index(text, "{"); start >= 0 {
		if end := strings.LastIndex(text, "}"); end > start {
			text = text[start : end+1]
		}
	}
	var spec f10BeautifySpec
	if err := json.Unmarshal([]byte(text), &spec); err != nil {
		return f10BeautifySpec{}, fmt.Errorf("AI 的方案不是可读的 JSON：%w", err)
	}
	return spec, nil
}

// f10VerifiedText keeps the sentences of a text whose every number occurs
// in the source. A sentence with a number the source does not hold is left
// out: the model may not add a figure to the column. It also says how many
// of them were left out.
func f10VerifiedText(text string, numbers map[string]bool) (string, int) {
	text = strings.TrimSpace(text)
	if text == "" {
		return "", 0
	}
	parts := f10Sentences(text)
	kept := make([]string, 0, len(parts))
	dropped := 0
	for _, part := range parts {
		if f10UnknownNumbers(part, numbers) == nil {
			kept = append(kept, part)
			continue
		}
		dropped++
	}
	return strings.Join(kept, "\n"), dropped
}

// f10Sentences splits a text into the sentences and the clauses it is
// made of, so that a clause the block does not hold is dropped without
// taking the rest of the sentence with it.
func f10Sentences(text string) []string {
	fields := strings.FieldsFunc(text, func(r rune) bool {
		switch r {
		case '\n', '。', '；', ';', '，', ',':
			return true
		}
		return false
	})
	out := make([]string, 0, len(fields))
	for _, field := range fields {
		field = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(field), "，"))
		if field != "" {
			out = append(out, field)
		}
	}
	return out
}

// f10VerifiedHighlight reads the row or the line the model pointed at out
// of the block. A row is found by its name, a line by its words: neither
// can be invented.
func f10VerifiedHighlight(item f10HighlightSpec, sections []CompanySection) (F10BeautifyHighlight, bool) {
	if item.Section < 0 || item.Section >= len(sections) {
		return F10BeautifyHighlight{}, false
	}
	section := sections[item.Section]
	row := strings.TrimSpace(item.Row)
	quote := strings.TrimSpace(item.Quote)
	switch {
	case row != "":
		if section.Kind != CompanySectionTable {
			return F10BeautifyHighlight{}, false
		}
		for _, cells := range section.Rows {
			if len(cells) == 0 || strings.TrimSpace(cells[0]) != row {
				continue
			}
			return F10BeautifyHighlight{
				Section: item.Section, Title: section.Title, Label: row,
				Values: append([]string(nil), cells[1:]...),
			}, true
		}
		return F10BeautifyHighlight{}, false
	case quote != "":
		if section.Kind != CompanySectionText {
			return F10BeautifyHighlight{}, false
		}
		if !strings.Contains(section.Text, quote) {
			return F10BeautifyHighlight{}, false
		}
		return F10BeautifyHighlight{
			Section: item.Section, Title: section.Title, Label: quote,
		}, true
	}
	return F10BeautifyHighlight{}, false
}

// f10VerifiedMetric reads the figure the model pointed at out of the
// block: the value is the cell of the block, never what the model wrote.
func f10VerifiedMetric(item f10MetricSpec, sections []CompanySection, numbers map[string]bool) (F10BeautifyMetric, bool) {
	if item.Section < 0 || item.Section >= len(sections) {
		return F10BeautifyMetric{}, false
	}
	section := sections[item.Section]
	if section.Kind != CompanySectionTable {
		return F10BeautifyMetric{}, false
	}
	row := strings.TrimSpace(item.Row)
	for _, cells := range section.Rows {
		if len(cells) == 0 || strings.TrimSpace(cells[0]) != row {
			continue
		}
		if item.Column < 0 || item.Column >= len(cells) {
			return F10BeautifyMetric{}, false
		}
		value := strings.TrimSpace(cells[item.Column])
		if value == "" {
			return F10BeautifyMetric{}, false
		}
		label := strings.TrimSpace(item.Label)
		if label == "" || f10UnknownNumbers(label, numbers) != nil {
			label = row
		}
		return F10BeautifyMetric{Label: label, Value: value}, true
	}
	return F10BeautifyMetric{}, false
}

// f10VerifiedChart reads the points of a chart out of the block: the
// figures are the cells of the block, and a cell that is not a number is
// left out of the chart rather than guessed at.
//
// A chart is one row of the table across its columns — an indicator over
// the report periods — or one column of the table across its rows.
func f10VerifiedChart(item f10ChartSpec, sections []CompanySection, numbers map[string]bool) (F10BeautifyChart, bool) {
	if item.Section < 0 || item.Section >= len(sections) {
		return F10BeautifyChart{}, false
	}
	section := sections[item.Section]
	if section.Kind != CompanySectionTable {
		return F10BeautifyChart{}, false
	}
	chart := F10BeautifyChart{Title: strings.TrimSpace(item.Title), Kind: "bar"}
	if chart.Title == "" || f10UnknownNumbers(chart.Title, numbers) != nil {
		chart.Title = "指标"
	}
	row := strings.TrimSpace(item.Row)
	switch {
	case row != "":
		for _, cells := range section.Rows {
			if len(cells) == 0 || strings.TrimSpace(cells[0]) != row {
				continue
			}
			for i, cell := range cells[1:] {
				label := strings.TrimSpace(cell)
				value, ok := f10ParseNumber(label)
				if !ok {
					continue
				}
				chart.Categories = append(chart.Categories, f10ColumnName(section, i+1))
				chart.Values = append(chart.Values, value)
				chart.Labels = append(chart.Labels, label)
			}
			break
		}
	case item.Column > 0:
		for _, cells := range section.Rows {
			if len(cells) == 0 || item.Column >= len(cells) {
				continue
			}
			label := strings.TrimSpace(cells[item.Column])
			value, ok := f10ParseNumber(label)
			if !ok {
				continue
			}
			chart.Categories = append(chart.Categories, strings.TrimSpace(cells[0]))
			chart.Values = append(chart.Values, value)
			chart.Labels = append(chart.Labels, label)
		}
	}
	if len(chart.Values) == 0 {
		return F10BeautifyChart{}, false
	}
	return chart, true
}

// f10ColumnName is the name of a column of a table: the header names it
// when the table has a header row, and its place names it otherwise.
func f10ColumnName(section CompanySection, index int) string {
	if index < len(section.Header) {
		return strings.TrimSpace(section.Header[index])
	}
	return fmt.Sprintf("列%d", index+1)
}

// f10ParseNumber reads a cell as a figure: what a cell holds that is not a
// number is not a figure.
func f10ParseNumber(text string) (float64, bool) {
	text = strings.TrimSpace(text)
	text = strings.ReplaceAll(text, ",", "")
	text = strings.ReplaceAll(text, " ", "")
	if text == "" {
		return 0, false
	}
	value, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return 0, false
	}
	return value, true
}

// The numbers of the source, so that what the model writes can be checked
// against them.
var (
	f10NumberPattern = regexp.MustCompile(`[-+]?\d[\d,]*(?:\.\d+)?%?`)
	f10DatePattern   = regexp.MustCompile(`\d{4}-\d{1,2}-\d{1,2}`)
)

// f10SourceNumbers are the figures the source holds, by how they compare.
func f10SourceNumbers(source string) map[string]bool {
	out := map[string]bool{}
	for _, token := range f10NumberPattern.FindAllString(f10StripDates(source), -1) {
		if key := f10NumberKey(token); key != "" {
			out[key] = true
		}
	}
	return out
}

// f10UnknownNumbers are the figures of a text the source does not hold.
func f10UnknownNumbers(text string, numbers map[string]bool) []string {
	var out []string
	seen := map[string]bool{}
	for _, token := range f10NumberPattern.FindAllString(f10StripDates(text), -1) {
		key := f10NumberKey(token)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		if !numbers[key] {
			out = append(out, token)
		}
	}
	return out
}

// f10NumberKey is how two figures are compared: the value without its
// thousands separators, and a percentage kept apart from a plain number.
func f10NumberKey(token string) string {
	percent := strings.HasSuffix(token, "%")
	token = strings.TrimSuffix(token, "%")
	token = strings.ReplaceAll(token, ",", "")
	value, err := strconv.ParseFloat(token, 64)
	if err != nil {
		return ""
	}
	if percent {
		return fmt.Sprintf("%%:%.10g", value)
	}
	return fmt.Sprintf("%.10g", value)
}

// f10StripDates removes the dates from a text, so that the day of a date
// is not read as a figure of its own.
func f10StripDates(text string) string {
	return f10DatePattern.ReplaceAllString(text, " ")
}

// F10BeautifyResult is one beautification: the plan, and the fingerprint of
// the column the plan was made from.
//
// The fingerprint is what tells a plan which is still true of the column
// from one which is not: the F10 column of a stock changes when the company
// reports again, and a plan made from the old text then says something the
// column no longer says.
type F10BeautifyResult struct {
	// View is the checked plan.
	View F10BeautifyView
	// SourceHash is the fingerprint of the column the plan was made from.
	SourceHash string
	// Model is the model which made the plan.
	Model string
}

// F10BeautifySaved is a beautification which was kept, so that the reader
// finds it again after the app is closed.
type F10BeautifySaved struct {
	// Result is the plan and the fingerprint of the column it was made from.
	Result F10BeautifyResult
	// CreatedAt is when the plan was kept.
	CreatedAt time.Time
	// Saved tells whether there was anything saved at all.
	Saved bool
}

// Stale tells whether the column has changed since the plan was made: the
// plan was made from another text, so it no longer says what the column says.
func (s F10BeautifySaved) Stale(currentHash string) bool {
	if !s.Saved || s.Result.SourceHash == "" {
		return false
	}
	return s.Result.SourceHash != currentHash
}

// f10SourceHash is the fingerprint of a column: the same text gives the same
// fingerprint, and a changed text gives another one.
func f10SourceHash(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])[:16]
}

// f10BeautifyPlanJSON is the plan as it is kept on disk.
func f10BeautifyPlanJSON(view F10BeautifyView) (string, error) {
	raw, err := json.Marshal(view)
	if err != nil {
		return "", fmt.Errorf("方案无法保存：%w", err)
	}
	return string(raw), nil
}

// f10BeautifyPlanFromJSON is the plan as it is read back from the disk.
func f10BeautifyPlanFromJSON(raw string) (F10BeautifyView, error) {
	var view F10BeautifyView
	if err := json.Unmarshal([]byte(raw), &view); err != nil {
		return F10BeautifyView{}, fmt.Errorf("保存的方案无法读取：%w", err)
	}
	return view, nil
}
