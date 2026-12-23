package f10html

import (
	"fmt"
	"math"
	"strings"
)

// The charts of the document.
//
// Every chart is an inline SVG the program draws itself: no script, no
// chart library, nothing to download. The figures on it are the cells of
// the column, and every figure is labelled with the cell it stands for,
// so that the picture never says more than the table does.

// The palette of the series: colours far apart from each other, so that
// two lines in one chart are told apart at a glance.
var seriesColors = []string{
	"#1677ff", "#22c55e", "#f59e0b", "#f6465d",
	"#a855f7", "#06b6d4", "#f472b6", "#84cc16",
}

// chartSeries is one line of a chart: a name, the unit it is counted in
// and the figures of the periods.
type chartSeries struct {
	label  string
	unit   string
	values []float64
	// text are the figures as the column writes them, point by point.
	text []string
}

// barItem is one bar of a bar chart: a name, its figure and the cell the
// figure stands for.
type barItem struct {
	label string
	value float64
	text  string
	unit  string
}

// The geometry of the charts.
const (
	chartWidth    = 640.0
	chartHeight   = 240.0
	chartPadLeft  = 58.0
	chartPadRight = 22.0
	chartPadTop   = 14.0
	chartPadBot   = 26.0
	barRowHeight  = 22.0
	barLabelWidth = 170.0
	// barLabelRunes is how many characters of a name a bar chart gives
	// room to: a Chinese name is wide, and a long one is cut.
	barLabelRunes = 13
)

// lineChart draws the figures of a few indicators over the report
// periods, one line each. The lines share one scale, so they may only be
// drawn together when they are counted in the same unit.
func lineChart(periods []string, series []chartSeries, unit string) string {
	if len(periods) < 2 || len(series) == 0 {
		return ""
	}
	low, high := chartRange(series, unit)
	if high == low {
		high = low + 1
	}
	innerWidth := chartWidth - chartPadLeft - chartPadRight
	innerHeight := chartHeight - chartPadTop - chartPadBot
	step := innerWidth / float64(len(periods)-1)
	// y is where a figure stands on the chart.
	y := func(value float64) float64 {
		ratio := (value - low) / (high - low)
		return chartPadTop + innerHeight*(1-ratio)
	}
	// x is where a period stands on the chart.
	x := func(i int) float64 {
		return chartPadLeft + step*float64(i)
	}

	var b strings.Builder
	b.WriteString("<svg viewBox=\"0 0 ")
	b.WriteString(fmt.Sprintf("%g %g", chartWidth, chartHeight))
	b.WriteString("\" role=\"img\">\n")

	// The grid and the scale of the figures.
	for i := 0; i <= 4; i++ {
		value := low + (high-low)*float64(i)/4
		line := y(value)
		b.WriteString(fmt.Sprintf("<line x1=\"%g\" y1=\"%g\" x2=\"%g\" y2=\"%g\" stroke=\"var(--border)\" stroke-width=\"1\"/>\n",
			chartPadLeft, line, chartWidth-chartPadRight, line))
		b.WriteString(fmt.Sprintf("<text x=\"%g\" y=\"%g\" fill=\"var(--faint)\" font-size=\"10\" text-anchor=\"end\" font-family=\"var(--mono)\">%s</text>\n",
			chartPadLeft-8, line+3, escape(axisValue(value, unit, (high-low)/4))))
	}

	// The periods along the bottom. The first and the last sit at the
	// edge of the chart, so they are held by their own side. A chart with
	// many periods keeps a few of them, so that the labels do not
	// collide.
	labelStep := 1
	if len(periods) > 8 {
		labelStep = (len(periods) + 9) / 10
	}
	for i, period := range periods {
		if i != 0 && i != len(periods)-1 && i%labelStep != 0 {
			continue
		}
		anchor := "middle"
		if i == 0 {
			anchor = "start"
		}
		if i == len(periods)-1 {
			anchor = "end"
		}
		b.WriteString(fmt.Sprintf("<text x=\"%g\" y=\"%g\" fill=\"var(--faint)\" font-size=\"10\" text-anchor=\"%s\">%s</text>\n",
			x(i), chartHeight-8, anchor, escape(period)))
	}

	// The lines themselves. A period the column did not fill breaks
	// the line, so that a missing period is never drawn as a fall to
	// zero.
	for s, one := range series {
		color := seriesColors[s%len(seriesColors)]
		for _, run := range figureRuns(one) {
			var points []string
			for _, i := range run {
				points = append(points, fmt.Sprintf("%g,%g", x(i), y(one.values[i])))
			}
			if len(run) > 1 && len(series) == 1 {
				var area strings.Builder
				area.WriteString(fmt.Sprintf("M %g %g ", x(run[0]), chartPadTop+innerHeight))
				for _, i := range run {
					area.WriteString(fmt.Sprintf("L %g %g ", x(i), y(one.values[i])))
				}
				area.WriteString(fmt.Sprintf("L %g %g Z", x(run[len(run)-1]), chartPadTop+innerHeight))
				b.WriteString(fmt.Sprintf("<path d=\"%s\" fill=\"%s\" fill-opacity=\"0.12\"/>\n", area.String(), color))
			}
			if len(run) > 1 {
				b.WriteString(fmt.Sprintf("<polyline points=\"%s\" fill=\"none\" stroke=\"%s\" stroke-width=\"2\" stroke-linejoin=\"round\" stroke-linecap=\"round\"/>\n",
					strings.Join(points, " "), color))
			}
		}
		// The figures themselves, each with the cell it stands for.
		for i, value := range one.values {
			if i >= len(one.text) || one.text[i] == "" {
				continue
			}
			b.WriteString(fmt.Sprintf("<circle cx=\"%g\" cy=\"%g\" r=\"3\" fill=\"%s\"><title>%s %s</title></circle>\n",
				x(i), y(value), color, escape(one.label+" "+one.text[i]), escape(one.text[i])))
		}
	}
	b.WriteString("</svg>\n")
	return b.String()
}

// chartRange is the scale of a chart: from the smallest figure to the
// largest one, and through zero when the figures have both signs.
//
// A period without a figure does not stretch the scale: it is not a
// figure, and the chart must not be drawn as if it were one.
func chartRange(series []chartSeries, unit string) (float64, float64) {
	low, high := math.Inf(1), math.Inf(-1)
	for _, one := range series {
		for i, value := range one.values {
			if i < len(one.text) && one.text[i] == "" {
				continue
			}
			if value < low {
				low = value
			}
			if value > high {
				high = value
			}
		}
	}
	if math.IsInf(low, 1) {
		return 0, 1
	}
	if isPercent(unit) {
		low = math.Max(0, math.Min(low, high))
	} else if low > 0 && low < (high-low)*0.25 {
		// A scale that starts at zero tells the truth about how big the
		// figures are; a scale that starts near the smallest figure
		// flatters them.
		low = 0
	} else if high < 0 {
		high = 0
	}
	return low, high
}

// figureRuns are the runs of a series that hold a figure: a period the
// column did not fill breaks the run.
func figureRuns(one chartSeries) [][]int {
	var out [][]int
	var run []int
	for i := range one.values {
		if i < len(one.text) && one.text[i] != "" {
			run = append(run, i)
			continue
		}
		if len(run) > 0 {
			out = append(out, run)
			run = nil
		}
	}
	if len(run) > 0 {
		out = append(out, run)
	}
	return out
}

// barChart draws the figures of one column as bars, the largest first.
// Every bar carries the cell it stands for, so that the picture says the
// same as the table.
func barChart(items []barItem, unit string) string {
	if len(items) == 0 {
		return ""
	}
	height := barRowHeight*float64(len(items)) + 16
	var b strings.Builder
	b.WriteString(fmt.Sprintf("<svg viewBox=\"0 0 %g %g\" role=\"img\">\n", chartWidth, height))
	largest := 0.0
	for _, item := range items {
		if math.Abs(item.value) > largest {
			largest = math.Abs(item.value)
		}
	}
	if largest == 0 {
		largest = 1
	}
	track := chartWidth - barLabelWidth - 96
	for i, item := range items {
		top := 8 + barRowHeight*float64(i)
		b.WriteString(fmt.Sprintf("<text x=\"0\" y=\"%g\" fill=\"var(--text)\" font-size=\"11\" dominant-baseline=\"middle\">%s</text>\n",
			top+barRowHeight/2, escape(trimLabel(item.label, barLabelRunes))))
		width := math.Abs(item.value) / largest * track
		if width < 1 && item.value != 0 {
			width = 1
		}
		b.WriteString(fmt.Sprintf("<rect x=\"%g\" y=\"%g\" width=\"%g\" height=\"10\" rx=\"3\" fill=\"%s\" opacity=\"0.9\"><title>%s %s</title></rect>\n",
			barLabelWidth, top+4, width, seriesColors[i%len(seriesColors)], escape(item.label+" "+item.text), escape(item.text)))
		b.WriteString(fmt.Sprintf("<text x=\"%g\" y=\"%g\" fill=\"var(--muted)\" font-size=\"11\" dominant-baseline=\"middle\" font-family=\"var(--mono)\">%s</text>\n",
			barLabelWidth+width+8, top+barRowHeight/2, escape(item.text)))
	}
	b.WriteString("</svg>\n")
	return b.String()
}

// stackBar draws the figures that make up a whole as one bar: the share
// of each of them, in the order of the column.
func stackBar(items []barItem) string {
	if len(items) == 0 {
		return ""
	}
	total := 0.0
	for _, item := range items {
		total += math.Abs(item.value)
	}
	if total == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("<svg viewBox=\"0 0 %g 34\" role=\"img\">\n", chartWidth))
	x := 0.0
	for i, item := range items {
		width := math.Abs(item.value) / total * chartWidth
		color := seriesColors[i%len(seriesColors)]
		b.WriteString(fmt.Sprintf("<rect x=\"%g\" y=\"6\" width=\"%g\" height=\"18\" fill=\"%s\"><title>%s %s</title></rect>\n",
			x, math.Max(width-1, 0.5), color, escape(item.label+" "+item.text), escape(item.text)))
		if width > 42 {
			b.WriteString(fmt.Sprintf("<text x=\"%g\" y=\"%g\" fill=\"#fff\" font-size=\"10\" text-anchor=\"middle\" font-family=\"var(--mono)\">%s</text>\n",
				x+width/2, 19.0, escape(item.text)))
		}
		x += width
	}
	b.WriteString("</svg>\n")
	return b.String()
}

// sparkline draws the figures of one row over the periods, small enough
// to sit in a cell of the table.
func sparkline(values []float64, up bool) string {
	if len(values) < 2 {
		return ""
	}
	const width, height = 74.0, 20.0
	low, high := values[0], values[0]
	for _, value := range values {
		if value < low {
			low = value
		}
		if value > high {
			high = value
		}
	}
	if high == low {
		high = low + 1
	}
	step := width / float64(len(values)-1)
	y := func(value float64) float64 {
		ratio := (value - low) / (high - low)
		return 2 + (height-4)*(1-ratio)
	}
	color := "var(--primary)"
	if up {
		color = "var(--up)"
	} else {
		color = "var(--down)"
	}
	var points []string
	for i, value := range values {
		points = append(points, fmt.Sprintf("%g,%g", step*float64(i), y(value)))
	}
	var b strings.Builder
	b.WriteString(fmt.Sprintf("<svg class=\"spark\" viewBox=\"0 0 %g %g\" preserveAspectRatio=\"none\">\n", width, height))
	b.WriteString(fmt.Sprintf("<polyline points=\"%s\" fill=\"none\" stroke=\"%s\" stroke-width=\"1.5\" stroke-linejoin=\"round\" stroke-linecap=\"round\"/>\n",
		strings.Join(points, " "), color))
	b.WriteString("</svg>\n")
	return b.String()
}

// trimLabel shortens a name for a chart, with a dot where it was cut.
func trimLabel(label string, width int) string {
	runes := []rune(label)
	if len(runes) <= width {
		return label
	}
	return string(runes[:width-1]) + "…"
}

// legend is the list of the series of a chart.
func legend(series []chartSeries) string {
	if len(series) < 2 {
		return ""
	}
	var b strings.Builder
	b.WriteString("<div class=\"legend\">")
	for i, one := range series {
		b.WriteString("<span><i style=\"background:")
		b.WriteString(seriesColors[i%len(seriesColors)])
		b.WriteString("\"></i>")
		b.WriteString(escape(one.label))
		b.WriteString("</span>")
	}
	b.WriteString("</div>")
	return b.String()
}
