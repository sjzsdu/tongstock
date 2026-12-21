package desktop

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"
	"github.com/sjzsdu/tongstock/internal/desktop/shell"
)

// This file draws the distributions of a block's members as donuts. A donut
// is chosen over a bar for a part-to-whole view, but the exact figures stay
// in the legend: a small slice (北交所 0 家, 大盘 8 家) is hard to read as an
// angle, so its count and share are printed next to it, never inferred from
// the picture.

// distPart is one slice of a distribution donut: what it is, how many
// members it holds and the colour of its slice. Colour is decided by the
// caller, because the same task means different things for different
// distributions (see blockDistributionCard).
type distPart struct {
	label string
	count int
	color style.Color
}

// donutSlicePad is the gap between slices, in radians. A small gap keeps
// neighbouring slices readable without breaking thin ones apart.
const donutSlicePad = 0.02

// distShare is a part's share of the whole, 0 when the whole is empty. Never
// divide by a zero total: an empty block has no distribution, only zeros.
func distShare(count, total int) float64 {
	if total <= 0 {
		return 0
	}
	return float64(count) / float64(total)
}

// distPercentText writes a share as a percentage with one decimal, or a dash
// when there is no total to share.
func distPercentText(count, total int) string {
	if total <= 0 {
		return "—"
	}
	return fmt.Sprintf("%.1f%%", distShare(count, total)*100)
}

// donutChart draws the ring of a distribution and puts the total in its
// hole. Mygo has no donut widget, so the slices are paths filled by a Draw
// callback: chart.Pie divides the circle, chart.Sector cuts each wedge, and
// the centre text is shaped once and painted by hand.
func donutChart(parts []distPart, total int) ui.Element {
	const (
		size       = 104
		outerPad   = 2
		innerRatio = 0.62
	)
	area := ui.Box().Style(style.Of(
		style.Width(size),
		style.Height(size),
	)).Label("分布环形图")
	area.Draw(func(p *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		outer := (float32(math.Min(float64(r.W), float64(r.H))) / 2) - outerPad
		inner := outer * innerRatio
		if outer <= 0 {
			return
		}
		values := make([]float64, len(parts))
		for i, part := range parts {
			values[i] = float64(part.count)
		}
		for i, slice := range chart.Pie(values, donutSlicePad) {
			if part := parts[i]; part.count > 0 && slice.End > slice.Start {
				p.FillPath(chart.Sector(cx, cy, inner, outer, slice), part.color)
			}
		}
		// The total sits in the hole; mono keeps it still as data refreshes.
		label := p.ShapeText(fmt.Sprintf("%d", total), style.Of(
			style.FontSize(shell.FontSizeDisplay),
			style.FontWeight(style.Bold),
			style.Font(monoFont),
		), 0)
		p.Text(label, cx-label.Width/2, cy-label.Height/2, shell.Text)
	})
	return area
}

// distLegend is the exact figures of a distribution, one row per part: a
// colour key, the name, the count and the share. Every part is listed, even
// an empty one, so a thin or missing slice is never mistaken for no data.
func distLegend(parts []distPart, total int) {
	ui.Column().Style(style.Of(style.Grow(1), style.Gap(4))).Children(func() {
		for _, part := range parts {
			legendRow(part, total)
		}
	})
}

// legendRow is one labelled row of a distribution legend.
func legendRow(part distPart, total int) {
	ui.Row().Style(style.Of(
		style.Width(style.Fill),
		style.Gap(8),
		style.Align(style.Center),
	)).Children(func() {
		ui.Box().Style(style.Of(
			style.Width(10), style.Height(10),
			style.Radius(3), style.Background(part.color),
		))
		ui.Text(part.label).Style(style.Of(
			style.FontSize(shell.FontSizeMuted),
			style.TextColor(shell.Text),
			style.Grow(1),
		))
		ui.Text(fmt.Sprintf("%d 家", part.count)).Style(style.Of(
			style.FontSize(shell.FontSizeMuted),
			style.TextColor(shell.TextMuted),
			style.Font(monoFont),
		))
		ui.Text(distPercentText(part.count, total)).Style(style.Of(
			style.FontSize(shell.FontSizeMuted),
			style.TextColor(shell.TextMuted),
			style.Font(monoFont),
			style.MinWidth(46),
			style.Justify(style.End),
		))
	})
}

// donutCard is one distribution: its name, the donut on the left and the
// exact figures on the right. It keeps a modest base width and grows into
// the room its row leaves, so the three cards sit side by side on a wide
// window and wrap on a narrow one.
func donutCard(title string, parts []distPart, total int) {
	ui.Column().Style(style.Of(
		shellCardStyle,
		style.Width(280),
		style.MinWidth(240),
		style.Grow(1),
	)).Label("分布-" + title).Children(func() {
		ui.Text(title).Style(shellSectionTitle)
		ui.Row().Style(style.Of(
			style.Width(style.Fill),
			style.Gap(12),
			style.Align(style.Center),
		)).Children(func() {
			donutChart(parts, total)
			distLegend(parts, total)
		})
	})
}
