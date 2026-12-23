package f10html

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// The figures of the column.
//
// A cell of an F10 table holds a figure and, now and then, the unit it is
// counted in: "235.18万", "4.12亿", "-0.25", "13.32%". The document shows
// the cell as it is written — that is the promise it keeps — and reads the
// figure out of it to draw with. The unit travels with the figure, so
// that a chart never puts yuan on the same axis as percent.

type figure struct {
	// value is the magnitude of the figure, as the cell writes it.
	value float64
	// unit is the unit the cell counts in, "" when it counts in none.
	unit string
}

// figurePattern is a number with the unit that may follow it.
var figurePattern = regexp.MustCompile(`^([-+]?\d[\d,]*(?:\.\d+)?)\s*(万元|亿元|万股|亿股|万|亿|元|股|人|户|倍|天|%)?$`)

// unitPattern finds the unit a label carries: "归母净利(未调整:万)",
// "盈利能力指标(%)", "持股比例(%)".
var unitPattern = regexp.MustCompile(`[\(\:：]\s*(万元|亿元|万股|亿股|万|亿|元|股|人|户|倍|天|%)`)

// parseFigure reads a cell as a figure. What a cell holds that is not a
// figure — "---", "无", "不详" — is not a figure, and the document says
// so instead of guessing at it.
func parseFigure(text string) (figure, bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return figure{}, false
	}
	match := figurePattern.FindStringSubmatch(text)
	if match == nil {
		return figure{}, false
	}
	number := strings.ReplaceAll(match[1], ",", "")
	value, err := strconv.ParseFloat(number, 64)
	if err != nil {
		return figure{}, false
	}
	return figure{value: value, unit: match[2]}, true
}

// figureOf reads a cell as a figure, and falls back to the unit the label
// carries when the cell itself does not name one.
func figureOf(text, label string) (figure, bool) {
	fig, ok := parseFigure(text)
	if !ok {
		return figure{}, false
	}
	if fig.unit == "" {
		fig.unit = unitOf(label)
	}
	return fig, true
}

// unitOf is the unit a label carries, "" when it carries none.
func unitOf(label string) string {
	match := unitPattern.FindStringSubmatch(label)
	if match == nil {
		return ""
	}
	return match[1]
}

// scale is how many base units one of the unit is worth: 10000 for a
// 万, 100000000 for an 亿, 1 for everything else.
func scale(unit string) float64 {
	switch unit {
	case "万", "万股", "万元":
		return 1e4
	case "亿", "亿股", "亿元":
		return 1e8
	default:
		return 1
	}
}

// humanize writes a figure the way a reader of Chinese financial reports
// reads it: 亿 before 万 before the plain number. It is a reading of the
// figure, not another figure — the cell itself is always shown as well.
func humanize(fig figure) string {
	if fig.unit == "%" {
		return strconv.FormatFloat(fig.value, 'f', -1, 64) + "%"
	}
	switch fig.unit {
	case "万", "万股", "万元", "亿", "亿股", "亿元":
		base := fig.value * scale(fig.unit)
		if math.Abs(base) >= 1e8 {
			return trimZero(strconv.FormatFloat(base/1e8, 'f', 2, 64)) + "亿"
		}
		if math.Abs(base) >= 1e4 {
			return trimZero(strconv.FormatFloat(base/1e4, 'f', 2, 64)) + "万"
		}
	}
	return trimZero(strconv.FormatFloat(fig.value, 'f', -1, 64))
}

// trimZero takes the zeros a rounded number ends with: 1.50 becomes 1.5,
// 2.00 becomes 2.
func trimZero(text string) string {
	if !strings.Contains(text, ".") {
		return text
	}
	text = strings.TrimRight(text, "0")
	return strings.TrimSuffix(text, ".")
}

// formatValue writes a number of an axis or a table: grouped by thousands,
// and never in an exponent.
func formatValue(value float64) string {
	if math.Abs(value) >= 1e8 {
		return trimZero(strconv.FormatFloat(value/1e8, 'f', 2, 64)) + "亿"
	}
	if math.Abs(value) >= 1e4 {
		return trimZero(strconv.FormatFloat(value/1e4, 'f', 1, 64)) + "万"
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}

// axisValue writes a number of an axis, shorter than a table cell: the
// axis has room for three or four characters, not for a full number.
//
// The unit of the chart tells what the figure is counted in: a figure of
// 万 is already in 万, and is not made smaller a second time.
func axisValue(value float64, unit string, step float64) string {
	switch unit {
	case "%":
		return trimZero(strconv.FormatFloat(value, 'f', axisDigits(step), 64)) + "%"
	case "万", "万元", "万股", "亿", "亿元", "亿股":
		return groupNumber(value, axisDigits(step))
	}
	abs := math.Abs(value)
	switch {
	case abs == 0:
		return "0"
	case abs >= 1e8:
		return trimZero(strconv.FormatFloat(value/1e8, 'f', axisDigits(step), 64)) + "亿"
	case abs >= 1e4:
		return trimZero(strconv.FormatFloat(value/1e4, 'f', axisDigits(step), 64)) + "万"
	case abs >= 100:
		return strconv.FormatFloat(value, 'f', 0, 64)
	case abs >= 1:
		return trimZero(strconv.FormatFloat(value, 'f', 1, 64))
	default:
		return trimZero(strconv.FormatFloat(value, 'f', 2, 64))
	}
}

// axisDigits is how many decimals a number of an axis carries: as many as
// the step between two of them needs, and no more.
func axisDigits(step float64) int {
	step = math.Abs(step)
	switch {
	case step >= 1:
		return 0
	case step >= 0.1:
		return 1
	case step >= 0.01:
		return 2
	case step >= 0.001:
		return 3
	default:
		return 4
	}
}

// groupNumber writes a number with its thousands apart: 125008.16 becomes
// 125,008.16.
func groupNumber(value float64, digits int) string {
	text := strconv.FormatFloat(value, 'f', digits, 64)
	head, tail := text, ""
	if i := strings.Index(text, "."); i >= 0 {
		head, tail = text[:i], text[i:]
	}
	negative := strings.HasPrefix(head, "-")
	head = strings.TrimPrefix(head, "-")
	var out strings.Builder
	for i, r := range head {
		if i > 0 && (len(head)-i)%3 == 0 {
			out.WriteString(",")
		}
		out.WriteRune(r)
	}
	if negative {
		return "-" + out.String() + tail
	}
	return out.String() + tail
}

// isPercent tells that a unit is a share, which is drawn from zero to a
// hundred and not from zero to the largest of the figures.
func isPercent(unit string) bool {
	return unit == "%"
}

// proseText drops the markers TDX writes around prose: the star of the
// table of contents of a column, and the brackets of the sections it
// lists.
func proseText(text string) string {
	text = strings.TrimSpace(text)
	text = strings.TrimSpace(strings.TrimPrefix(text, "★"))
	text = strings.ReplaceAll(text, "】【", " · ")
	text = strings.ReplaceAll(text, "【", "")
	text = strings.ReplaceAll(text, "】", "")
	return strings.TrimSpace(text)
}

// cellText is the text of a cell of a table. TDX marks the head of a
// table with a symbol, which the name of a column does not need.
func cellText(text string) string {
	text = strings.TrimSpace(text)
	return strings.TrimSpace(strings.TrimPrefix(text, "●"))
}

// periodPattern is a report period: 2026-09-30, 2026-06-30 or 2026年.
var periodPattern = regexp.MustCompile(`^\d{4}(-\d{1,2}(-\d{1,2})?)?$|^\d{4}年`)

// isPeriod tells that a column of a table holds report periods.
func isPeriod(text string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	return periodPattern.MatchString(text)
}

// periodLabel is the period as a short label: 2026-09-30 becomes 26-09,
// so that the periods of a chart fit beside each other.
func periodLabel(text string) string {
	text = strings.TrimSpace(text)
	if match := yearPattern.FindStringSubmatch(text); match != nil {
		return shortYear(match[1]) + "年"
	}
	match := yearMonthPattern.FindStringSubmatch(text)
	if match == nil {
		return text
	}
	year := shortYear(match[1])
	if match[2] == "" {
		return year
	}
	return year + "-" + match[2]
}

// shortYear is a year without its century: 2026 becomes 26.
func shortYear(year string) string {
	if len(year) > 2 {
		return year[2:]
	}
	return year
}

// yearMonthPattern is a report period with its year and its month.
var yearMonthPattern = regexp.MustCompile(`^(\d{4})(?:-(\d{1,2}))?(?:-\d{1,2})?$`)

// yearPattern is a year that names a period on its own.
var yearPattern = regexp.MustCompile(`^(\d{4})年$`)

// signed writes a figure with its sign, so that a reader sees the
// direction of a change at a glance.
func signed(value float64, digits int) string {
	text := strconv.FormatFloat(value, 'f', digits, 64)
	if value > 0 {
		return "+" + text
	}
	return text
}

// kpiCard is one figure of the column as a card: the cell as it is
// written, and the same figure read the way a reader reads it.
func kpiCard(label, value string) string {
	var b strings.Builder
	b.WriteString("<div class=\"kpi\">\n")
	b.WriteString("<div class=\"kpi-label\">")
	b.WriteString(escape(label))
	b.WriteString("</div>\n<div class=\"kpi-value\">")
	b.WriteString(escape(value))
	b.WriteString("</div>")
	if fig, ok := figureOf(value, label); ok && fig.unit != "%" {
		// The reading beside the cell is worth it when the figure is
		// counted in ten thousands or in hundred millions; the same
		// number in another unit is no reading at all.
		if read := humanize(fig); read != value && (strings.HasSuffix(read, "万") || strings.HasSuffix(read, "亿")) {
			b.WriteString("<div class=\"kpi-read\">≈ ")
			b.WriteString(escape(read))
			b.WriteString("</div>")
		}
	}
	b.WriteString("</div>\n")
	return b.String()
}

// summaryLine is one line of a table of two columns, read as a name and
// its value.
func summaryLine(label, value string) string {
	return fmt.Sprintf("%s%s", label, value)
}
