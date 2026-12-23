package f10html

import (
	"fmt"
	"math"
	"strings"
)

// The tables of the column.
//
// A table of F10 is a grid of cells, and the document reads it twice: once
// as a table, so that every cell stands for itself, and once as a figure
// the charts can draw. The figures of a chart are the cells of the table —
// never a number the column does not hold.

// tableInfo is what a table of the column can show.
type tableInfo struct {
	// header names the columns of the table.
	header []string
	// rows are the rows of the table.
	rows [][]string
	// width is the number of columns the table has.
	width int
	// labelCol names the column that gives a row its name.
	labelCol int
	// periodCols are the columns that hold report periods.
	periodCols []int
	// periodRows holds the report periods of a table that keeps them in
	// its first column, row by row.
	periodRows []string
	// series are the rows that hold figures over the periods.
	series []seriesRow
	// valueCol is the one column that holds figures worth ranking.
	valueCol int
	// composition tells that the figures of that column make up a whole.
	composition bool
}

// seriesRow is one row of a table that holds figures over the periods.
type seriesRow struct {
	// row is where the row stands in the table.
	row int
	// label names the row.
	label string
	// unit is the unit the figures are counted in.
	unit string
	// values are the figures, by the period column they stand in.
	values []float64
	// text are the cells the figures were read from.
	text []string
}

// has tells that the row holds a figure in the column.
func (s seriesRow) has(col int) bool {
	return col >= 0 && col < len(s.values)
}

// analyzeTable reads a table of the column and says what it holds.
func analyzeTable(section Section) tableInfo {
	info := tableInfo{
		header:   section.Header,
		rows:     section.Rows,
		labelCol: 0,
		valueCol: -1,
	}
	info.width = len(section.Header)
	for _, row := range section.Rows {
		if len(row) > info.width {
			info.width = len(row)
		}
	}
	if info.width == 0 {
		return info
	}
	// The columns that hold report periods.
	for col := 1; col < info.width; col++ {
		if isPeriod(columnName(section.Header, col)) {
			info.periodCols = append(info.periodCols, col)
		}
	}
	if len(info.periodCols) >= 2 {
		info.series = tableSeries(section, info)
		mergeUnits(info.series)
		info.valueCol = -1
		return info
	}
	// A table may keep its report periods in its first column instead of
	// in its header row: the shareholder numbers over the days, the
	// margin balances over the dates. Such a table is read the other way
	// round and is drawn as a trend, not as a ranking.
	if tablePeriodColumn(section, info) {
		info.periodRows = tablePeriods(section)
		info.series = columnSeries(section, info)
		mergeUnits(info.series)
		info.valueCol = -1
		return info
	}
	// Otherwise the column with the most figures is the one worth ranking.
	info.valueCol = tableValueColumn(section, info)
	if info.valueCol >= 0 {
		info.composition = tableComposition(section, info)
	}
	return info
}

// tableSeries are the rows of a table that hold figures over the periods.
func tableSeries(section Section, info tableInfo) []seriesRow {
	unit := unitOf(columnName(section.Header, 0))
	out := make([]seriesRow, 0, len(section.Rows))
	for i, cells := range section.Rows {
		if len(cells) == 0 {
			continue
		}
		label := cellText(cells[0])
		rowUnit := unitOf(label)
		if rowUnit == "" {
			rowUnit = unit
		}
		row := seriesRow{row: i, label: label, unit: rowUnit}
		figures := 0
		for _, col := range info.periodCols {
			text := ""
			if col < len(cells) {
				text = cellText(cells[col])
			}
			fig, ok := figureOf(text, label)
			if !ok {
				row.values = append(row.values, 0)
				row.text = append(row.text, "")
				continue
			}
			figures++
			row.values = append(row.values, fig.value)
			row.text = append(row.text, text)
		}
		if figures == 0 {
			continue
		}
		out = append(out, row)
	}
	return out
}

// tablePeriodColumn tells that the first column of a table holds the
// report periods and the columns beside it the indicators: a table of the
// shareholder numbers over the days, of the margin balances over the
// dates. Such a table is drawn as a trend, not as a ranking.
func tablePeriodColumn(section Section, info tableInfo) bool {
	if info.width < 2 || len(section.Rows) < 2 {
		return false
	}
	periods, rows := 0, 0
	for _, cells := range section.Rows {
		if len(cells) == 0 {
			continue
		}
		rows++
		if isPeriod(cellText(cells[0])) {
			periods++
		}
	}
	// Most of the rows have to be periods: a column that only looks like
	// one is not a timeline.
	if periods < 2 || periods*2 < rows {
		return false
	}
	// The columns beside it have to hold figures, or there is nothing to
	// draw.
	figures := 0
	for col := 1; col < info.width; col++ {
		for _, cells := range section.Rows {
			if col >= len(cells) {
				continue
			}
			if _, ok := parseFigure(cellText(cells[col])); ok {
				figures++
				break
			}
		}
	}
	return figures >= 2
}

// tablePeriods are the report periods a table keeps in its first column.
func tablePeriods(section Section) []string {
	out := make([]string, 0, len(section.Rows))
	for _, cells := range section.Rows {
		if len(cells) == 0 {
			continue
		}
		out = append(out, periodLabel(cellText(cells[0])))
	}
	return out
}

// columnSeries are the indicators of a table whose first column holds the
// report periods: one series for every column beside it.
//
// The row of the series is -1: a series that runs down a column belongs
// to no row of the grid, and the grid does not draw a trend for it.
func columnSeries(section Section, info tableInfo) []seriesRow {
	out := make([]seriesRow, 0, info.width-1)
	for col := 1; col < info.width; col++ {
		label := cellText(columnName(info.header, col))
		row := seriesRow{row: -1, label: label, unit: unitOf(label)}
		figures := 0
		for _, cells := range section.Rows {
			text := ""
			if col < len(cells) {
				text = cellText(cells[col])
			}
			fig, ok := figureOf(text, label)
			if !ok {
				row.values = append(row.values, 0)
				row.text = append(row.text, "")
				continue
			}
			figures++
			row.values = append(row.values, fig.value)
			row.text = append(row.text, text)
		}
		if figures == 0 {
			continue
		}
		out = append(out, row)
	}
	return out
}

// mergeUnits folds the unit 万 into 万元 when a table holds both: the
// column writes one of them with one character and the other with two.
// A row that counts shares is left alone — 万股 is not 万元.
func mergeUnits(series []seriesRow) {
	hasYuan := false
	for _, row := range series {
		if row.unit == "万元" {
			hasYuan = true
			break
		}
	}
	if !hasYuan {
		return
	}
	for i := range series {
		if series[i].unit != "万" {
			continue
		}
		if strings.Contains(series[i].label, "股") {
			continue
		}
		series[i].unit = "万元"
	}
}

// periodLabels are the report periods of a table, in the order the table
// holds them.
func (info tableInfo) periodLabels() []string {
	if len(info.periodRows) > 0 {
		return info.periodRows
	}
	out := make([]string, 0, len(info.periodCols))
	for _, col := range info.periodCols {
		out = append(out, periodLabel(columnName(info.header, col)))
	}
	return out
}

// tableValueColumn is the column of a table whose figures are worth
// ranking: the one with the most figures in it, and — among those — the
// one whose name says what it holds.
func tableValueColumn(section Section, info tableInfo) int {
	best, bestCount := -1, 0
	bestScore := -1
	for col := 1; col < info.width; col++ {
		count := 0
		for _, cells := range section.Rows {
			if col < len(cells) {
				if _, ok := parseFigure(cellText(cells[col])); ok {
					count++
				}
			}
		}
		if count == 0 {
			continue
		}
		score := count
		switch {
		case strings.Contains(columnName(section.Header, col), "比例"),
			strings.Contains(columnName(section.Header, col), "占比"):
			score += 100
		case strings.Contains(columnName(section.Header, col), "数量"),
			strings.Contains(columnName(section.Header, col), "股数"),
			strings.Contains(columnName(section.Header, col), "人数"),
			strings.Contains(columnName(section.Header, col), "金额"),
			strings.Contains(columnName(section.Header, col), "市值"):
			score += 50
		}
		if score > bestScore {
			best, bestScore, bestCount = col, score, count
		}
	}
	if best < 0 {
		return -1
	}
	// A column of figures is worth ranking when most of its rows hold
	// one; a column that holds a figure now and then is not.
	if bestCount*2 < len(section.Rows) {
		return -1
	}
	return best
}

// tableComposition tells that the figures of a column make up a whole:
// the shares of a shareholder list, the parts of a balance.
func tableComposition(section Section, info tableInfo) bool {
	total := 0.0
	count := 0
	for _, cells := range section.Rows {
		if info.valueCol >= len(cells) {
			continue
		}
		fig, ok := parseFigure(cellText(cells[info.valueCol]))
		if !ok {
			continue
		}
		total += fig.value
		count++
	}
	if count < 3 {
		return false
	}
	return math.Abs(total-100) <= math.Max(2, 0.05*total)
}

// columnName is the name of a column of a table: the header names it when
// the table has a header row, and its place names it otherwise.
func columnName(header []string, index int) string {
	if index < len(header) {
		return strings.TrimSpace(header[index])
	}
	return fmt.Sprintf("列%d", index+1)
}

// renderTable draws one table of the column: a listing of labels and
// their values, or a grid of figures.
//
// The heading is the one the table stands under: a chart of the table is
// named after it, so that the reader knows what the figures are about.
func renderTable(section Section, index int, plan Plan, heading string) string {
	if len(section.Rows) == 0 {
		return ""
	}
	if section.Pairs {
		return renderPairs(section, index, plan)
	}
	return renderGrid(section, index, plan, heading)
}

// renderPairs draws a listing of labels and their values: the figures
// among them as cards, and all of them as a list.
func renderPairs(section Section, index int, plan Plan) string {
	type pair struct {
		label string
		value string
	}
	pairs := make([]pair, 0, len(section.Rows))
	for _, cells := range section.Rows {
		if len(cells) == 0 {
			continue
		}
		item := pair{label: proseText(cellText(cells[0]))}
		if len(cells) > 1 {
			item.value = proseText(cellText(cells[1]))
		}
		pairs = append(pairs, item)
	}
	if len(pairs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("<div class=\"table-wrap\"><div class=\"defs\">")
	for _, item := range pairs {
		// A value that runs long is prose, not a figure: it takes the
		// whole row and reads as prose.
		wide := len([]rune(item.value)) > 40
		b.WriteString("<div class=\"row")
		if wide {
			b.WriteString(" wide")
		}
		b.WriteString("\"><div class=\"k\">")
		b.WriteString(escape(item.label))
		b.WriteString("</div><div class=\"v")
		if wide {
			b.WriteString(" text")
		}
		b.WriteString("\">")
		b.WriteString(escape(item.value))
		b.WriteString("</div></div>")
	}
	b.WriteString("</div></div>")
	// The figures of the listing, as cards: they are the numbers a reader
	// looks for first.
	cards := make([]Metric, 0, 8)
	for _, item := range pairs {
		if len(cards) >= 8 {
			break
		}
		if isCodeLabel(item.label) {
			// A code is a name, not a figure: it is no card.
			continue
		}
		if _, ok := parseFigure(item.value); !ok {
			continue
		}
		cards = append(cards, Metric{Label: item.label, Value: item.value})
	}
	if len(cards) > 0 {
		b.WriteString("<div class=\"chart-grid\" style=\"margin-top:12px\">")
		for _, card := range cards {
			b.WriteString("<div class=\"chart-card\">")
			b.WriteString(kpiCard(card.Label, card.Value))
			b.WriteString("</div>")
		}
		b.WriteString("</div>")
	}
	return b.String()
}

// isCodeLabel tells that a label names a code rather than a figure: a
// code is a name, and a card of it says nothing.
func isCodeLabel(label string) bool {
	for _, word := range []string{"代码", "编号", "证号", "邮编", "电话"} {
		if strings.Contains(label, word) {
			return true
		}
	}
	return false
}

// renderGrid draws a grid of figures: the figures as charts, and every
// cell of the grid as a table.
func renderGrid(section Section, index int, plan Plan, heading string) string {
	info := analyzeTable(section)
	picked := pickedLabels(index, plan)
	var b strings.Builder
	if len(info.series) > 0 {
		b.WriteString(renderSeriesCharts(info, heading, picked))
	} else if info.valueCol >= 0 {
		b.WriteString(renderValueChart(section, info, heading))
	}
	b.WriteString(renderGridTable(info, picked))
	return b.String()
}

// renderSeriesCharts draws the figures of a table that holds report
// periods: one chart for the indicators that share a unit, so that no
// chart ever puts yuan on the same axis as percent.
func renderSeriesCharts(info tableInfo, heading string, picked map[string]bool) string {
	periods := info.periodLabels()
	// The columns run from the newest to the oldest; a chart reads from
	// the oldest to the newest.
	periods = reversed(periods)

	groups := map[string][]chartSeries{}
	for _, row := range info.series {
		values := make([]float64, 0, len(row.values))
		text := make([]string, 0, len(row.text))
		for i := len(row.values) - 1; i >= 0; i-- {
			values = append(values, row.values[i])
			text = append(text, row.text[i])
		}
		one := chartSeries{label: row.label, unit: row.unit, values: values, text: text}
		groups[row.unit] = append(groups[row.unit], one)
	}
	units := make([]string, 0, len(groups))
	for unit := range groups {
		units = append(units, unit)
	}
	// The unit with the most indicators first: it is the one the reader
	// came for.
	sortStringsByLen(units, func(unit string) int { return len(groups[unit]) })

	var b strings.Builder
	b.WriteString("<div class=\"chart-grid\" style=\"margin-bottom:12px\">")
	drawn := 0
	for _, unit := range units {
		all := groups[unit]
		if len(all) == 0 {
			continue
		}
		series := pickSeries(all, picked, 6)
		// Indicators whose figures are of another size get a chart of
		// their own: on one scale they would lie flat on the bottom.
		clusters := magnitudeClusters(series)
		note := ""
		if len(all) > len(series) {
			// The chart does not hold every indicator of the table: the
			// reader is told where the rest of them are.
			note = fmt.Sprintf("另有 %d 项见下表", len(all)-len(series))
		}
		for i, cluster := range clusters {
			if drawn >= 6 {
				break
			}
			svg := lineChart(periods, cluster, unit)
			if svg == "" {
				continue
			}
			b.WriteString("<div class=\"chart-card\">")
			b.WriteString("<div class=\"chart-title\">")
			b.WriteString(escape(chartTitle(cluster, unit, heading)))
			b.WriteString("</div>")
			if i == 0 && note != "" {
				b.WriteString("<div class=\"chart-note\">")
				b.WriteString(escape(note))
				b.WriteString("</div>")
			}
			b.WriteString(svg)
			b.WriteString(legend(cluster))
			b.WriteString("</div>")
			drawn++
		}
	}
	b.WriteString("</div>")
	return b.String()
}

// magnitudeClusters are the groups of indicators that may share one
// scale. An indicator whose figures are far smaller than another's would
// lie flat on the bottom of the chart, so it is drawn on its own.
func magnitudeClusters(series []chartSeries) [][]chartSeries {
	if len(series) < 2 {
		return [][]chartSeries{series}
	}
	// The figures of the whole group set the scale of the chart: an
	// indicator that is far below them is drawn on a scale of its own.
	peak := 0.0
	for _, one := range series {
		if size := seriesPeak(one); size > peak {
			peak = size
		}
	}
	big, small := make([]chartSeries, 0, len(series)), make([]chartSeries, 0, len(series))
	for _, one := range series {
		if seriesPeak(one) < peak/6 {
			small = append(small, one)
			continue
		}
		big = append(big, one)
	}
	out := make([][]chartSeries, 0, 2)
	if len(big) > 0 {
		out = append(out, big)
	}
	if len(small) > 0 {
		out = append(out, magnitudeClusters(small)...)
	}
	return out
}

// seriesPeak is how far the figures of a series reach.
func seriesPeak(one chartSeries) float64 {
	peak := 0.0
	for i, value := range one.values {
		if i < len(one.text) && one.text[i] == "" {
			continue
		}
		if math.Abs(value) > peak {
			peak = math.Abs(value)
		}
	}
	return peak
}

// pickSeries are the indicators a chart draws: the ones the model pointed
// at first, then the ones with the most figures and the widest spread.
func pickSeries(all []chartSeries, picked map[string]bool, limit int) []chartSeries {
	scored := make([]chartSeries, len(all))
	copy(scored, all)
	sortSeries(scored, func(one chartSeries) int {
		score := seriesFigures(one) * 10
		if picked[one.label] {
			score += 100000
		}
		score += int(math.Abs(seriesSpread(one)))
		return score
	})
	if len(scored) > limit {
		scored = scored[:limit]
	}
	return scored
}

// seriesFigures are the figures a series holds.
func seriesFigures(one chartSeries) int {
	count := 0
	for _, text := range one.text {
		if text != "" {
			count++
		}
	}
	return count
}

// seriesSpread is how far the figures of a series reach.
func seriesSpread(one chartSeries) float64 {
	if len(one.values) == 0 {
		return 0
	}
	low, high := one.values[0], one.values[0]
	for _, value := range one.values {
		if value < low {
			low = value
		}
		if value > high {
			high = value
		}
	}
	return high - low
}

// sortSeries orders the series of a chart, the one with the higher score
// first.
func sortSeries(items []chartSeries, score func(chartSeries) int) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && score(items[j]) > score(items[j-1]); j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
}

// chartTitle is the name of a chart: the names of the indicators it
// draws, and the unit they are counted in.
//
// Every word of it comes from the column. A chart is named after what it
// holds, never after the section it stands under — the section is named
// on the page already, and a chart that repeats it says nothing of its
// own.
func chartTitle(series []chartSeries, unit string, heading string) string {
	if len(series) == 0 {
		return heading
	}
	names := make([]string, 0, len(series))
	for _, one := range series {
		names = append(names, trimUnitSuffix(one.label, unit))
	}
	title := strings.Join(names, "、")
	if unit == "" {
		// The names of the indicators say nothing of what they measure:
		// the section they stand under names it.
		if heading != "" {
			return heading + " · " + title
		}
		return title
	}
	if len(names) > 3 {
		title = strings.Join(names[:3], "、") + fmt.Sprintf(" 等 %d 项", len(names))
	}
	if !namesShowUnit(names, unit) {
		title += "（" + unit + "）"
	}
	return title
}

// namesShowUnit tells that the names still name the unit themselves: a
// label like "归母净利(未调整:万)" says 万 in the middle of itself, and
// the unit need not be said twice.
func namesShowUnit(names []string, unit string) bool {
	for _, name := range names {
		for _, open := range []string{"(", "（", ":", "："} {
			if strings.Contains(name, open+unit+")") {
				return true
			}
		}
	}
	return false
}

// trimUnitSuffix takes the unit off the end of a name: "每股收益(元)"
// becomes "每股收益", so that a chart can say the unit once for all the
// indicators it draws.
func trimUnitSuffix(label, unit string) string {
	if unit == "" {
		return label
	}
	for _, suffix := range []string{"(" + unit + ")", "（" + unit + "）"} {
		if strings.HasSuffix(label, suffix) {
			return strings.TrimSpace(strings.TrimSuffix(label, suffix))
		}
	}
	// A column that writes one unit with one character and another with
	// two means the same unit twice.
	if unit == "万元" && strings.HasSuffix(label, "(万)") {
		return strings.TrimSpace(strings.TrimSuffix(label, "(万)"))
	}
	if unit == "万" && strings.HasSuffix(label, "(万元)") {
		return strings.TrimSpace(strings.TrimSuffix(label, "(万元)"))
	}
	return label
}

// valueChartTitle is the name of a bar chart: the column of the table it
// draws. The section it stands under is named on the page already.
func valueChartTitle(heading string, info tableInfo) string {
	name := cellText(columnName(info.header, info.valueCol))
	// A column without a name of its own, or one that names a period
	// only, is named by the section instead.
	if name == "" || len([]rune(name)) < 3 {
		return heading
	}
	return name
}

// renderValueChart draws the figures of the one column of a table that
// holds figures worth ranking.
func renderValueChart(section Section, info tableInfo, heading string) string {
	unit := unitOf(columnName(info.header, info.valueCol))
	type entry struct {
		label string
		fig   figure
	}
	entries := make([]entry, 0, len(section.Rows))
	for _, cells := range section.Rows {
		if len(cells) == 0 {
			continue
		}
		label := cellText(cells[0])
		if info.valueCol >= len(cells) {
			continue
		}
		text := cellText(cells[info.valueCol])
		fig, ok := parseFigure(text)
		if !ok {
			continue
		}
		entries = append(entries, entry{label: label, fig: fig})
	}
	if len(entries) == 0 {
		return ""
	}
	// The largest first, so that the bar chart reads as a ranking.
	sortEntries(entries, func(a, b entry) bool { return math.Abs(a.fig.value) > math.Abs(b.fig.value) })
	items := make([]barItem, 0, len(entries))
	for _, item := range entries {
		items = append(items, barItem{
			label: item.label, value: item.fig.value,
			text: item.fig.text(), unit: unit,
		})
	}
	var b strings.Builder
	b.WriteString("<div class=\"chart-grid\" style=\"margin-bottom:12px\">")
	title := valueChartTitle(heading, info)
	b.WriteString("<div class=\"chart-card\">")
	b.WriteString("<div class=\"chart-title\">")
	b.WriteString(escape(title))
	if unit != "" && !strings.Contains(title, unit) {
		b.WriteString("<span class=\"chart-unit\">单位：")
		b.WriteString(escape(unit))
		b.WriteString("</span>")
	}
	b.WriteString("</div>")
	if info.composition {
		parts := items
		if len(parts) > 10 {
			parts = parts[:10]
		}
		b.WriteString(stackBar(parts))
		b.WriteString(stackLegend(parts))
	} else {
		shown := items
		if len(shown) > 12 {
			shown = shown[:12]
		}
		b.WriteString(barChart(shown, unit))
	}
	b.WriteString("</div>")
	b.WriteString("</div>")
	return b.String()
}

// text is the cell a figure stands for, as the column writes it.
func (f figure) text() string {
	if f.unit == "" {
		return trimZero(fmt.Sprintf("%g", f.value))
	}
	return trimZero(fmt.Sprintf("%g", f.value)) + f.unit
}

// stackLegend is the list of the parts of a whole.
func stackLegend(items []barItem) string {
	if len(items) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString("<div class=\"legend\">")
	for i, item := range items {
		b.WriteString("<span><i style=\"background:")
		b.WriteString(seriesColors[i%len(seriesColors)])
		b.WriteString("\"></i>")
		b.WriteString(escape(trimLabel(item.label, 16)))
		b.WriteString(" ")
		b.WriteString(escape(item.text))
		b.WriteString("</span>")
	}
	b.WriteString("</div>")
	return b.String()
}

// renderGridTable draws every cell of a grid: the name of the row, the
// trend of the row, and the figures with the bar that shows how big they
// are beside the others of the row.
func renderGridTable(info tableInfo, picked map[string]bool) string {
	if len(info.rows) == 0 {
		return ""
	}
	limit := 12
	visible := info.rows
	rest := 0
	if len(visible) > limit {
		rest = len(visible) - limit
		visible = visible[:limit]
	}
	var b strings.Builder
	b.WriteString("<div class=\"table-wrap\">")
	b.WriteString("<table>")
	if len(info.header) > 0 {
		b.WriteString("<thead><tr>")
		for col := 0; col < info.width; col++ {
			b.WriteString("<th")
			if col > 0 {
				b.WriteString(" class=\"num\"")
			}
			b.WriteString(">")
			b.WriteString(escape(cellText(columnName(info.header, col))))
			b.WriteString("</th>")
		}
		b.WriteString("</tr></thead>")
	}
	b.WriteString("<tbody>")
	for i, cells := range visible {
		b.WriteString(renderGridRow(info, i, cells, picked))
	}
	b.WriteString("</tbody></table></div>")
	if rest > 0 {
		b.WriteString("<details class=\"more\"><summary>展开其余 ")
		b.WriteString(fmt.Sprintf("%d", rest))
		b.WriteString(" 行</summary><div class=\"table-wrap\"><table><tbody>")
		for i, cells := range info.rows[limit:] {
			b.WriteString(renderGridRow(info, i+limit, cells, picked))
		}
		b.WriteString("</tbody></table></div></details>")
	}
	return b.String()
}

// renderGridRow draws one row of a grid.
func renderGridRow(info tableInfo, index int, cells []string, picked map[string]bool) string {
	label := ""
	if len(cells) > 0 {
		label = cellText(cells[0])
	}
	var b strings.Builder
	b.WriteString("<tr")
	if picked[label] {
		b.WriteString(" class=\"picked\"")
	}
	b.WriteString(">")
	// The name of the row, and the trend of it when the row holds
	// figures over the periods.
	b.WriteString("<td class=\"label\">")
	b.WriteString(escape(label))
	if spark := rowSpark(info, index); spark != "" {
		b.WriteString(spark)
	}
	b.WriteString("</td>")
	for col := 1; col < info.width; col++ {
		text := ""
		if col < len(cells) {
			text = cellText(cells[col])
		}
		b.WriteString("<td class=\"num\">")
		if text == "" {
			b.WriteString("<span class=\"empty\">—</span>")
		} else if fig, ok := parseFigure(text); ok {
			b.WriteString("<div class=\"cell\">")
			b.WriteString(cellBar(info, index, col, fig))
			b.WriteString("<span>")
			b.WriteString(escape(text))
			b.WriteString("</span>")
			b.WriteString("</div>")
			b.WriteString(cellDelta(info, index, col, fig))
		} else {
			b.WriteString(escape(text))
		}
		b.WriteString("</td>")
	}
	b.WriteString("</tr>")
	return b.String()
}

// rowSpark is the trend of a row of figures, drawn small in the cell of
// its name.
func rowSpark(info tableInfo, index int) string {
	if len(info.periodCols) < 2 {
		return ""
	}
	for _, row := range info.series {
		if row.row != index {
			continue
		}
		values := make([]float64, 0, len(row.values))
		for i := len(row.values) - 1; i >= 0; i-- {
			if row.text[i] == "" {
				continue
			}
			values = append(values, row.values[i])
		}
		if len(values) < 2 {
			return ""
		}
		return sparkline(values, values[len(values)-1] >= values[0])
	}
	return ""
}

// cellBar is the bar that shows how big a figure is beside the others of
// its row.
func cellBar(info tableInfo, rowIndex, col int, fig figure) string {
	largest := 0.0
	for _, row := range info.series {
		if row.row != rowIndex {
			continue
		}
		for _, value := range row.values {
			if math.Abs(value) > largest {
				largest = math.Abs(value)
			}
		}
	}
	if largest == 0 {
		return ""
	}
	ratio := math.Abs(fig.value) / largest * 100
	if ratio > 100 {
		ratio = 100
	}
	down := ""
	if fig.value < 0 {
		down = " down"
	}
	return "<span class=\"bar" + down + "\" style=\"width:" +
		fmt.Sprintf("%.1f", ratio) + "%\"></span>"
}

// cellDelta is the change of a figure against the period before it: the
// direction a reader looks for first.
func cellDelta(info tableInfo, rowIndex, col int, fig figure) string {
	if len(info.periodCols) < 2 {
		return ""
	}
	// The columns run from the newest to the oldest, so the period
	// before a column is the one after it.
	position := -1
	for i, c := range info.periodCols {
		if c == col {
			position = i
			break
		}
	}
	if position < 0 || position+1 >= len(info.periodCols) {
		return ""
	}
	for _, row := range info.series {
		if row.row != rowIndex {
			continue
		}
		if !row.has(position) || !row.has(position+1) {
			return ""
		}
		current, previous := row.values[position], row.values[position+1]
		if row.text[position] == "" || row.text[position+1] == "" {
			return ""
		}
		change := current - previous
		if change == 0 {
			// Nothing changed: there is nothing to say about it.
			return ""
		}
		class := "flat"
		if change > 0 {
			class = "up"
		} else if change < 0 {
			class = "down"
		}
		if isPercent(row.unit) {
			return "<span class=\"delta " + class + "\">" + escape(signed(change, 2)) + "pp</span>"
		}
		if previous == 0 {
			return ""
		}
		percent := change / math.Abs(previous) * 100
		return "<span class=\"delta " + class + "\">" + escape(signed(percent, 1)) + "%</span>"
	}
	return ""
}

// planChart draws a chart the model asked for: the figures it picked,
// with the cells they came from.
func planChart(chart Chart) string {
	if len(chart.Values) == 0 {
		return ""
	}
	items := make([]barItem, 0, len(chart.Values))
	for i, value := range chart.Values {
		item := barItem{value: value}
		if i < len(chart.Categories) {
			item.label = chart.Categories[i]
		}
		if i < len(chart.Labels) {
			item.text = chart.Labels[i]
		}
		if item.text == "" {
			item.text = trimZero(fmt.Sprintf("%g", value))
		}
		items = append(items, item)
	}
	var b strings.Builder
	b.WriteString("<div class=\"chart-card\">")
	b.WriteString("<div class=\"chart-title\">")
	b.WriteString(escape(chart.Title))
	b.WriteString("</div>")
	b.WriteString(barChart(items, ""))
	b.WriteString("</div>")
	return b.String()
}

// pickedLabels are the rows of a table the model pointed at.
func pickedLabels(index int, plan Plan) map[string]bool {
	out := map[string]bool{}
	for _, highlight := range plan.Highlights {
		if highlight.Section == index {
			out[strings.TrimSpace(highlight.Label)] = true
		}
	}
	return out
}

// reversed turns a list the other way round.
func reversed[T any](items []T) []T {
	out := make([]T, len(items))
	for i, item := range items {
		out[len(items)-1-i] = item
	}
	return out
}

// sortStringsByLen orders the strings by how many the key says they
// stand for, the largest first.
func sortStringsByLen(items []string, key func(string) int) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && key(items[j]) > key(items[j-1]); j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
}

// sortEntries orders the figures of a column, the largest first.
func sortEntries[T any](items []T, less func(a, b T) bool) {
	for i := 1; i < len(items); i++ {
		for j := i; j > 0 && less(items[j], items[j-1]); j-- {
			items[j], items[j-1] = items[j-1], items[j]
		}
	}
}
